// Package status computes a factory round's read-only status reading (format 1
// JSON and plain text), evaluates Attention checks, reads optional telemetry lag,
// and executes product checks/*.status.sh with strict bounds.
package status

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

const (
	defaultCheckSeconds = 10
	defaultLowDiskGB    = 20
	defaultLockStaleMin = 15
	herdrTimeout        = 10 * time.Second
	roundsInARow        = 3
	quietCommitMinutes  = 15
	lastEventsLimit     = 5
)

// Data is the format 1 public JSON contract of factory status --json.
type Data struct {
	Format      int        `json:"format"`
	Factory     string     `json:"factory"`
	Round       string     `json:"round"`
	At          string     `json:"at"`
	Herdr       bool       `json:"herdr"`
	PausedSince *string    `json:"paused_since"`
	Agents      []Agent    `json:"agents"`
	Items       []Item     `json:"items"`
	Waiting     Waiting    `json:"waiting"`
	Resources   []Resource `json:"resources"`
	DiskFreeGB  float64    `json:"disk_free_gb"`
	Events      []Event    `json:"events"`
	Attention   []string   `json:"attention"`

	// Health is the section of the text and of the page, and ResourcesUnknown
	// says that Resources is empty because the locks could not be listed.
	// Neither is part of format 1.
	Health           []HealthEntry `json:"-"`
	ResourcesUnknown bool          `json:"-"`

	// Progress is the part of the page, or nil without Options.Progress.
	Progress *Progress `json:"-"`
}

// Agent describes one team agent from team.tsv paired with Herdr state.
type Agent struct {
	Name        string `json:"name"`
	Role        string `json:"role"`
	Status      string `json:"status"`
	TakenByPane string `json:"taken_by_pane,omitempty"`

	// Cause says why the worker is refused, ShortCause says it without its name
	// and address, and Word is what Core reports for it. None is part of format
	// 1, and all are empty for every other worker.
	Cause      string `json:"-"`
	ShortCause string `json:"-"`
	Word       string `json:"-"`

	condition herdr.Condition
	ready     bool
}

// busy says that a refused worker may still be working. Core can report a word
// for another program at the address of a lost or replaced one.
func (a Agent) busy() bool {
	running := a.condition.State == herdr.Kept || a.condition.State == herdr.Unverified && !a.condition.Finished
	return running && (a.Word == "working" || a.Word == "unknown")
}

// Item describes one work item folded from board/events.jsonl.
type Item struct {
	Item       string `json:"item"`
	Feature    string `json:"feature"`
	Worktree   string `json:"worktree"`
	Phase      string `json:"phase"`
	Step       string `json:"step"`
	Open       bool   `json:"open"`
	Over       bool   `json:"over"`
	Holder     string `json:"holder"`
	WaitingFor string `json:"waiting_for"`

	// Progress is what Progress adds to the row of the item, or nil.
	Progress *ItemProgress `json:"-"`
}

// Waiting groups open questions into blocking and non-blocking lists.
type Waiting struct {
	Blocking    []Question `json:"blocking"`
	NonBlocking []Question `json:"non_blocking"`
}

// Question describes one open question.
type Question struct {
	Number   *string `json:"number"`
	Asked    *string `json:"asked"`
	Item     *string `json:"item"`
	Audience *string `json:"audience"`
	Text     string  `json:"text"`
}

// Resource describes one held or dirty exclusive-resource lock.
type Resource struct {
	Name  string  `json:"name"`
	State string  `json:"state"`
	By    string  `json:"by,omitempty"`
	Owner string  `json:"owner,omitempty"`
	Mark  *string `json:"mark,omitempty"`
}

// Event describes one entry in the last status-log events.
type Event struct {
	At   *string `json:"at"`
	Text string  `json:"text"`
}

// Options controls a status reading and provides test seams.
type Options struct {
	Audience      string                               // "", "operator", or "assistant"
	Now           func() time.Time                     // nil: time.Now
	After         func(time.Duration) <-chan time.Time // nil: time.After
	Zone          *time.Location                       // nil: view.MachineZone()
	Projection    *herdr.Projection                    // supplied by serve instead of a live list
	Herdr         herdr.Client                         // nil: lazy hc connect
	DiskFree      func(dir string) (float64, error)    // nil: statfs bytes/1e9
	CheckSeconds  int                                  // <= 0: default 10 (from FACTORY_CHECK_SECONDS)
	LowDiskGB     int                                  // < 0: default 20; 0: disabled; > 0: threshold (FACTORY_LOW_DISK_GB)
	LockStaleMin  int                                  // < 0: default 15; 0: disabled; > 0: threshold (FACTORY_LOCK_STALE_MIN)
	WithTelemetry bool                                 // true for text mode, false for --json
	Progress      bool                                 // the part of the page, which reads task documents and lock files
}

// DefaultOptions returns Options initialized with the default limits.
func DefaultOptions() Options {
	return Options{
		CheckSeconds: defaultCheckSeconds,
		LowDiskGB:    defaultLowDiskGB,
		LockStaleMin: defaultLockStaleMin,
	}
}

// Result is the output of Read: format 1 Data plus optional plain-text sections.
type Result struct {
	Data      *Data
	Pending   *PendingAssistant // non-nil only when Audience == "assistant"
	Serve     string            // empty when WithTelemetry is false
	Telemetry string            // empty when disabled or WithTelemetry is false
}

// ParseEnvLimits validates and parses FACTORY_CHECK_SECONDS, FACTORY_LOW_DISK_GB,
// and FACTORY_LOCK_STALE_MIN.
func ParseEnvLimits(getenv func(string) string) (checkSec, lowDiskGB, lockStaleMin int, err error) {
	checkSec = defaultCheckSeconds
	if raw := getenv("FACTORY_CHECK_SECONDS"); raw != "" {
		n, ok := parseNonNegInt(raw)
		if !ok || n < 1 {
			return 0, 0, 0, fmt.Errorf("FACTORY_CHECK_SECONDS must be a positive integer, got %q", raw)
		}
		checkSec = n
	}
	lowDiskGB = defaultLowDiskGB
	if raw := getenv("FACTORY_LOW_DISK_GB"); raw != "" {
		n, ok := parseNonNegInt(raw)
		if !ok {
			return 0, 0, 0, fmt.Errorf("FACTORY_LOW_DISK_GB must be a non-negative integer, got %q", raw)
		}
		lowDiskGB = n
	}
	lockStaleMin = defaultLockStaleMin
	if raw := getenv("FACTORY_LOCK_STALE_MIN"); raw != "" {
		n, ok := parseNonNegInt(raw)
		if !ok {
			return 0, 0, 0, fmt.Errorf("FACTORY_LOCK_STALE_MIN must be a non-negative integer, got %q", raw)
		}
		lockStaleMin = n
	}
	return checkSec, lowDiskGB, lockStaleMin, nil
}

func parseNonNegInt(raw string) (int, bool) {
	if raw == "" {
		return 0, false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// Read computes a read-only status reading for the factory folder at dir.
func Read(ctx context.Context, dir string, opts Options) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	afterFn := opts.After
	if afterFn == nil {
		afterFn = time.After
	}
	zone := opts.Zone
	if zone == nil {
		zone = view.MachineZone()
	}
	diskFreeFn := opts.DiskFree
	if diskFreeFn == nil {
		diskFreeFn = statfsFreeGB
	}
	checkSec := opts.CheckSeconds
	if checkSec <= 0 {
		checkSec = defaultCheckSeconds
	}
	lowDiskGB := opts.LowDiskGB
	if lowDiskGB < 0 {
		lowDiskGB = defaultLowDiskGB
	}
	lockStaleMin := opts.LockStaleMin
	if lockStaleMin < 0 {
		lockStaleMin = defaultLockStaleMin
	}

	f, err := round.Open(dir)
	if err != nil {
		return nil, err
	}
	snap, err := f.ReadLog()
	if err != nil {
		return nil, err
	}
	team, err := f.Team()
	if err != nil {
		return nil, err
	}

	now := nowFn()
	at := now.In(zone).Format("2006-01-02 15:04")

	data := &Data{
		Format:    1,
		Factory:   f.Dir,
		Round:     f.Round(snap.State),
		At:        at,
		Agents:    make([]Agent, 0, len(team)),
		Items:     make([]Item, 0, len(snap.State.Items)),
		Waiting:   Waiting{Blocking: make([]Question, 0), NonBlocking: make([]Question, 0)},
		Resources: make([]Resource, 0),
		Events:    make([]Event, 0),
		Attention: make([]string, 0),
	}

	// Report corrupt or cut log lines under Attention while still folding valid lines.
	if len(snap.Report.Problems) > 0 {
		first := snap.Report.Problems[0]
		if len(snap.Report.Problems) == 1 {
			data.Attention = append(data.Attention, fmt.Sprintf(
				"board/events.jsonl: line %d is not a valid event (%v): run factory log verify",
				first.Line, first.Err))
		} else {
			data.Attention = append(data.Attention, fmt.Sprintf(
				"board/events.jsonl: %d invalid line(s), starting at line %d (%v): run factory log verify",
				len(snap.Report.Problems), first.Line, first.Err))
		}
	}
	if snap.Report.Cut > 0 {
		data.Attention = append(data.Attention, fmt.Sprintf(
			"board/events.jsonl ends with %d cut byte(s) without a newline: run factory log verify",
			snap.Report.Cut))
	}

	if err := data.coreAgents(ctx, f, team, opts, afterFn); err != nil {
		return nil, err
	}
	idle := data.Herdr
	for _, a := range data.Agents {
		if a.Cause != "" {
			idle = idle && !a.busy()
		} else if a.Status == "working" || a.Status == "?" || a.Status == "unknown" {
			idle = false
		}
	}

	// Paused state.
	if pausedAt, ok := round.PausedSince(snap.Events, snap.State); ok {
		s := pausedAt.In(zone).Format("2006-01-02 15:04")
		data.PausedSince = &s
	}

	// Items and item-level Attention checks.
	openItems := 0
	for _, it := range snap.State.Items {
		holder := ""
		if it.Step != nil {
			holder = it.Step.Holder
		}
		isOpen := round.IsOpen(it.Phase)
		if isOpen {
			openItems++
		}
		data.Items = append(data.Items, Item{
			Item:       it.ID,
			Feature:    round.FeatureLabel(it),
			Worktree:   round.WorktreeName(it),
			Phase:      round.PhaseLabel(it),
			Step:       it.Phase,
			Open:       isOpen,
			Over:       round.IsOver(it.Phase),
			Holder:     holder,
			WaitingFor: round.WaitingFor(snap.Events, snap.State, it),
		})

		if round.IsReviewed(it.Phase) {
			data.Attention = append(data.Attention, movedAfterReview(f.Dir, it)...)
		}
		if !round.IsOver(it.Phase) {
			if line := repeatsLine(it); line != "" {
				data.Attention = append(data.Attention, line)
			}
		}
		if isOpen {
			if streak := round.FailingStreak(it); streak >= roundsInARow {
				data.Attention = append(data.Attention, fmt.Sprintf(
					"%s: the last %d rounds each found a blocker or a major: check what the fixes assume before another fix",
					it.ID, streak))
			}
			if data.PausedSince == nil && it.Phase != "queued" {
				data.Attention = append(data.Attention, quietCommits(f.Dir, snap.Events, snap.State, it, now, zone)...)
			}
		}
	}

	// Open questions ordered highest number first.
	allBlocking := 0
	for i := len(snap.State.Questions) - 1; i >= 0; i-- {
		q := snap.State.Questions[i]
		if q.Answered != "" {
			continue
		}
		if q.Blocking {
			allBlocking++
		}
		if opts.Audience != "" && q.Audience != opts.Audience {
			continue
		}
		numStr := strconv.Itoa(q.Number)
		askedStr := formatLocalTime(q.Asked, zone)
		audStr := q.Audience
		var itemPtr *string
		if q.Item != "" {
			v := q.Item
			itemPtr = &v
		}
		entry := Question{
			Number:   &numStr,
			Asked:    &askedStr,
			Item:     itemPtr,
			Audience: &audStr,
			Text:     round.QuestionText(q),
		}
		if q.Blocking {
			data.Waiting.Blocking = append(data.Waiting.Blocking, entry)
		} else {
			data.Waiting.NonBlocking = append(data.Waiting.NonBlocking, entry)
		}
	}

	// Exclusive resources (locks).
	lockDir := f.LockDir()
	locks, err := round.ReadLocks(lockDir, f.Dir, f.RealDir)
	if err != nil {
		data.ResourcesUnknown = true
		reason := err
		var path *fs.PathError
		if errors.As(err, &path) {
			reason = path.Err
		}
		data.Attention = append(data.Attention, fmt.Sprintf(
			"the lock folder %s cannot be listed (%v): the state of the exclusive resources is unknown", lockDir, reason))
	} else {
		for _, lk := range locks {
			if lk.State == "dirty" {
				mark := lk.Mark
				data.Resources = append(data.Resources, Resource{
					Name:  lk.Name,
					State: "dirty",
					Mark:  &mark,
				})
				data.Attention = append(data.Attention, fmt.Sprintf(
					"%s was left dirty: nobody can use it until `bin/factory lock %s --recover`, or `--clear` after its shared state was put back by hand",
					lk.Name, lk.Name))
				continue
			}
			data.Resources = append(data.Resources, Resource{
				Name:  lk.Name,
				State: "held",
				By:    lk.By,
				Owner: lk.Owner,
			})
			if msg := movedUnderLock(lockDir, f.RealDir, lk.Name); msg != "" {
				data.Attention = append(data.Attention, msg)
			}
			if msg := heldTooLong(lk.Name, lk.Owner, now, lockStaleMin); msg != "" {
				data.Attention = append(data.Attention, msg)
			}
		}
	}

	// Disk free space.
	freeGB, err := diskFreeFn(f.Dir)
	if err != nil {
		return nil, err
	}
	data.DiskFreeGB = math.Round(freeGB*10) / 10
	if lowDiskGB > 0 && freeGB < float64(lowDiskGB) {
		data.Attention = append(data.Attention, fmt.Sprintf(
			"only %.0f GB free on disk: builds fail when it fills up", freeGB))
	}

	// Last 5 status-log events.
	statusEvs := round.StatusEvents(snap.Events)
	if len(statusEvs) > lastEventsLimit {
		statusEvs = statusEvs[len(statusEvs)-lastEventsLimit:]
	}
	for _, e := range statusEvs {
		atStr := formatLocalTime(e.At, zone)
		data.Events = append(data.Events, Event{
			At:   &atStr,
			Text: e.Actor + ": " + round.EventSummary(e),
		})
	}

	// Optional read-only serve and telemetry lines (text mode only).
	serveLine := ""
	telemetry := ""
	if opts.WithTelemetry {
		serveLine = readServeLine(f.Dir)
		if f.TelemetryEnabled() {
			telemetry = readTelemetryLine(f.Dir, zone)
		}
	}

	// Pending and Attention must agree even if close lands during this read.
	closed := round.Closed(f.Dir, snap.State)
	atRest := closed || data.PausedSince != nil
	for _, a := range data.Agents {
		if a.Cause == "" {
			continue
		}
		line := a.Name + ": " + a.Cause
		if !atRest {
			line += ". " + herdr.NextStep(a.Name, a.condition, a.ready)
		}
		data.Attention = append(data.Attention, line)
	}
	var fact, advice string
	switch {
	case data.PausedSince != nil:
		fact = "the factory is paused since " + *data.PausedSince
		advice = `: to resume it, see "Stopping and resuming" in references/running.md`
	case idle && openItems > 0 && allBlocking > 0:
		fact = fmt.Sprintf("nobody is working and %d blocking question(s) wait on the operator", allBlocking)
	case idle && openItems > 0:
		waits := "nothing waits on the operator"
		advice = ": the orchestrator may have stopped, prompt it"
		var actions []string
		for _, a := range data.Agents {
			if atRest || a.Cause == "" {
				continue
			}
			if action := herdr.PersonAction(a.Name, a.condition); action != "" {
				actions = append(actions, action)
			}
			// A refused orchestrator takes no prompt.
			if a.Role == "orchestrator" {
				advice = ""
			}
		}
		if len(actions) > 0 {
			waits = "a person has to " + strings.Join(actions, " and ")
		}
		fact = fmt.Sprintf("nobody is working, %d item(s) are open and %s", openItems, waits)
	}
	if fact != "" {
		if closed {
			data.Attention = append(data.Attention, "round closed: "+fact)
		} else {
			data.Attention = append(data.Attention, fact+advice)
		}
	}

	// Factory checks (checks/*.status.sh).
	checkLines, err := runChecks(ctx, f.Dir, checkSec)
	if err != nil {
		return nil, err
	}
	data.Attention = append(data.Attention, checkLines...)

	data.Health = HealthLines(healthFacts(snap, closed, now))

	// The part Progress of the page, from the same reading.
	if opts.Progress {
		var items []*ItemProgress
		data.Progress, items = progressFacts(progressInput{data: data, snap: snap,
			files: readProgressFiles(f, snap, lockDir, locks), closed: closed, now: now, zone: zone})
		for i, item := range items {
			data.Items[i].Progress = item
		}
	}

	// Optional pending hand-off view for the assistant (plain text only).
	var pending *PendingAssistant
	if opts.Audience == "assistant" {
		pending = buildPendingAssistant(closed, snap.Events, snap.State, now, zone)
	}

	return &Result{
		Data:      data,
		Pending:   pending,
		Serve:     serveLine,
		Telemetry: telemetry,
	}, nil
}

// repeatsLine names the open findings of an item that go back to an earlier one.
// It holds ids and relations and no title, and it gives no order, so it reads
// the same in every state of the round.
func repeatsLine(it *board.Item) string {
	var names []string
	for _, r := range round.OpenRepeats(it) {
		names = append(names, fmt.Sprintf("%s (%s: %s)", r.ID, r.Relation, r.Of))
	}
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf("%s: open findings go back to an earlier one: %s", it.ID, strings.Join(names, ", "))
}

// FormatJSON encodes Data as indented format 1 JSON without HTML escaping.
func FormatJSON(w io.Writer, data *Data) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(data)
}

func statfsFreeGB(dir string) (float64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, fmt.Errorf("cannot read disk space for %s: %w", dir, err)
	}
	freeBytes := float64(uint64(st.Bavail)) * float64(uint64(st.Bsize))
	return freeBytes / 1e9, nil
}

func movedAfterReview(factoryDir string, it *board.Item) []string {
	verdict := round.LastVerdict(it)
	if verdict == nil {
		return nil
	}
	wts := append([]board.Worktree(nil), it.Worktrees...)
	sort.Slice(wts, func(i, j int) bool { return wts[i].Repo < wts[j].Repo })
	var out []string
	for _, wt := range wts {
		wtPath := resolveWorktreePath(factoryDir, wt.Path)
		info, err := os.Stat(wtPath)
		// A worktree that is not there says nothing. One that cannot be
		// looked at does.
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || err == nil && !info.IsDir() {
			continue
		}
		var head string
		if err == nil {
			head, err = headOf(wtPath, info)
		}
		if err != nil {
			out = append(out, fmt.Sprintf(
				"%s: the HEAD of %s cannot be read: its last review cannot be compared with that repository",
				it.ID, wt.Repo))
			continue
		}
		seen, ok := verdict.Commits[wt.Repo]
		if !ok || seen == "" {
			out = append(out, fmt.Sprintf("%s: the last review names no commit of %s", it.ID, wt.Repo))
			continue
		}
		if !commitsMatch(head, seen) {
			out = append(out, fmt.Sprintf(
				"%s: %s is at %s, the last review saw %s: the reviewer has to read the delta",
				it.ID, wt.Repo, short7(head), short7(seen)))
		}
	}
	return out
}

// headOf is the HEAD of the worktree in a folder. Git goes up from a folder
// without its link to a repository that holds it, so the top folder that it
// names has to be that folder.
func headOf(dir string, info os.FileInfo) (string, error) {
	top, err := git.TopLevel(dir)
	if err != nil {
		return "", err
	}
	found, err := os.Stat(top)
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, found) {
		return "", fmt.Errorf("%s is not the top folder of a worktree", dir)
	}
	return git.Head(dir)
}

func quietCommits(factoryDir string, events []board.Event, state *board.State, it *board.Item, now time.Time, zone *time.Location) []string {
	lastAt, ok := round.LastItemEventTime(events, state, it.ID)
	if !ok {
		return nil
	}
	wts := append([]board.Worktree(nil), it.Worktrees...)
	sort.Slice(wts, func(i, j int) bool { return wts[i].Repo < wts[j].Repo })
	var out []string
	for _, wt := range wts {
		wtPath := resolveWorktreePath(factoryDir, wt.Path)
		info, err := os.Stat(wtPath)
		if err != nil || !info.IsDir() {
			continue
		}
		shortHash, commitAt, err := git.HeadCommit(wtPath)
		if err != nil {
			continue
		}
		if !commitAt.After(lastAt) {
			continue
		}
		minutes := int(now.Sub(commitAt) / time.Minute)
		if minutes >= quietCommitMinutes {
			out = append(out, fmt.Sprintf(
				"%s: %s is at %s, committed at %s, and no line of the item's board follows it after %d minutes: read the terminal of its holder, and hand the next step out",
				it.ID, wt.Repo, shortHash, commitAt.In(zone).Format("15:04"), minutes))
		}
	}
	return out
}

func movedUnderLock(lockDir, realFactoryDir, name string) string {
	root, worktree, commit, pid, ok := round.ReadLockHead(lockDir, name)
	if !ok || root == "" || commit == "" {
		return ""
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		realRoot = root
	}
	if realRoot != realFactoryDir {
		return ""
	}
	if !round.ProcessAlive(pid) {
		return ""
	}
	head, err := git.Head(worktree)
	if err != nil || commitsMatch(head, commit) {
		return ""
	}
	realWT, err := filepath.EvalSymlinks(worktree)
	if err != nil {
		realWT = worktree
	}
	shown, relErr := filepath.Rel(realFactoryDir, realWT)
	if relErr != nil || strings.HasPrefix(shown, "..") {
		shown = worktree
	}
	return fmt.Sprintf(
		"%s moved from %s to %s while a command holds %s there: what the command reports is about a tree that changed under it. Run it again when it ends",
		shown, short7(commit), short7(head), name)
}

func heldTooLong(name, owner string, now time.Time, staleMin int) string {
	if staleMin <= 0 {
		return ""
	}
	parts := strings.Fields(owner)
	if len(parts) < 2 {
		return ""
	}
	var since time.Time
	parsed := false
	for _, layout := range []string{"2006-01-02T15:04:05Z", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, parts[1], time.UTC); err == nil {
			since = t
			parsed = true
			break
		}
	}
	if !parsed {
		return ""
	}
	diff := now.UTC().Sub(since)
	if diff < 0 {
		return ""
	}
	minutes := int(diff / time.Minute)
	if minutes >= staleMin {
		return fmt.Sprintf("%s has been held for %d minutes (pid %s): check whether the command is hung",
			name, minutes, parts[0])
	}
	return ""
}

func resolveWorktreePath(factoryDir, wtPath string) string {
	if filepath.IsAbs(wtPath) {
		return wtPath
	}
	return filepath.Join(factoryDir, wtPath)
}

func commitsMatch(head, seen string) bool {
	h := strings.ToLower(strings.TrimSpace(head))
	s := strings.ToLower(strings.TrimSpace(seen))
	if h == "" || s == "" {
		return false
	}
	return strings.HasPrefix(h, s) || strings.HasPrefix(s, h)
}

func short7(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

func formatLocalTime(at string, zone *time.Location) string {
	if t, ok := round.ParseTime(at); ok {
		return t.In(zone).Format("2006-01-02 15:04")
	}
	return at
}
