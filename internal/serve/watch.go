package serve

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

const watchStateVersion = 1

// WatchThresholds holds the age limits used by WatchState.Due.
type WatchThresholds struct {
	Stall       time.Duration
	QuestionAge time.Duration
	MergeAge    time.Duration
}

// Obs is one status observation of a watched agent from Herdr.
type Obs struct {
	Agent  string
	Status string // idle, done, working, blocked, unknown, gone
	Change int64
}

// MergeKey uniquely identifies one open merge request occurrence.
type MergeKey struct {
	Item            string `json:"item"`
	Repo            string `json:"repo"`
	FirstRequestSeq int64  `json:"first_request_seq"`
}

// OpenMerge represents one currently open merge request derived from board/events.jsonl.
type OpenMerge struct {
	Item            string
	Repo            string
	FirstRequestSeq int64
	At              time.Time
}

// Key returns the deduplication key for m.
func (m OpenMerge) Key() MergeKey {
	return MergeKey{
		Item:            m.Item,
		Repo:            m.Repo,
		FirstRequestSeq: m.FirstRequestSeq,
	}
}

// AlertKind identifies the category of a due operator alert.
type AlertKind string

const (
	AlertStall    AlertKind = "stall"
	AlertQuestion AlertKind = "question"
	AlertMerge    AlertKind = "merge"
)

// Alert is one due condition ready to be delivered via internal/notify.
type Alert struct {
	Kind     AlertKind
	Agent    string
	Scope    string
	Step     string
	Seq      int64
	Assigned time.Time
	Question int
	Audience string
	Item     string
	Repo     string
	Minutes  int
}

// Spell tracks one free spell of a watched agent.
type Spell struct {
	Changes  []int64             `json:"changes"`
	Steps    map[int64]time.Time `json:"steps"`
	Reported map[int64]bool      `json:"reported"`
}

func (s *Spell) init() {
	if s.Steps == nil {
		s.Steps = make(map[int64]time.Time)
	}
	if s.Reported == nil {
		s.Reported = make(map[int64]bool)
	}
}

func (s *Spell) took(change int64) bool {
	for _, c := range s.Changes {
		if c == change {
			return true
		}
	}
	return false
}

// AgentWatch holds per-agent status and free-spell tracking state.
type AgentWatch struct {
	Last  string `json:"last"`
	Spell *Spell `json:"spell,omitempty"`

	seen bool // runtime-only: must observe live Herdr status before alerting
}

// WatchState holds persisted deduplication, free-spell, and resume-floor state.
type WatchState struct {
	Agents    map[string]*AgentWatch
	Questions map[int]bool
	Merges    map[MergeKey]bool
	Resumed   int64
	Floor     time.Time
}

type watchStateDisk struct {
	Version   int                    `json:"version"`
	Agents    map[string]*AgentWatch `json:"agents"`
	Questions []int                  `json:"questions"`
	Merges    []MergeKey             `json:"merges"`
	Resumed   int64                  `json:"resumed"`
	Floor     time.Time              `json:"floor"`
}

// NewWatchState returns an initialized empty WatchState.
func NewWatchState() *WatchState {
	return &WatchState{
		Agents:    make(map[string]*AgentWatch),
		Questions: make(map[int]bool),
		Merges:    make(map[MergeKey]bool),
	}
}

func validAgentStatus(s string) bool {
	switch s {
	case "", "idle", "done", "working", "blocked", "unknown", "gone":
		return true
	default:
		return false
	}
}

// ReadWatchState strictly decodes and validates a version-1 state/serve-watch.json payload.
func ReadWatchState(raw []byte) (*WatchState, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	var disk watchStateDisk
	if err := dec.Decode(&disk); err != nil {
		return nil, err
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("unexpected trailing JSON data")
		}
		return nil, err
	}

	if disk.Version != watchStateVersion {
		return nil, fmt.Errorf("unsupported version %d (want %d)", disk.Version, watchStateVersion)
	}
	if disk.Resumed < 0 {
		return nil, fmt.Errorf("negative resumed seq %d", disk.Resumed)
	}

	w := NewWatchState()
	w.Resumed = disk.Resumed
	w.Floor = disk.Floor

	for name, a := range disk.Agents {
		if name == "" || a == nil {
			return nil, errors.New("invalid agent entry")
		}
		if !validAgentStatus(a.Last) {
			return nil, fmt.Errorf("invalid status %q for agent %q", a.Last, name)
		}
		if a.Spell != nil {
			a.Spell.init()
			for seq := range a.Spell.Steps {
				if seq <= 0 {
					return nil, fmt.Errorf("non-positive step seq %d for agent %q", seq, name)
				}
			}
			for seq := range a.Spell.Reported {
				if seq <= 0 {
					return nil, fmt.Errorf("non-positive reported seq %d for agent %q", seq, name)
				}
			}
		}
		a.seen = false
		w.Agents[name] = a
	}

	for _, q := range disk.Questions {
		if q <= 0 {
			return nil, fmt.Errorf("non-positive question number %d", q)
		}
		w.Questions[q] = true
	}

	for _, m := range disk.Merges {
		if m.Item == "" || m.Repo == "" || m.FirstRequestSeq <= 0 {
			return nil, fmt.Errorf("invalid merge entry %+v", m)
		}
		w.Merges[m] = true
	}

	return w, nil
}

// MarshalWatchState encodes w deterministically as version-1 JSON.
func MarshalWatchState(w *WatchState) ([]byte, error) {
	if w == nil {
		w = NewWatchState()
	}
	questions := make([]int, 0, len(w.Questions))
	for q, ok := range w.Questions {
		if ok && q > 0 {
			questions = append(questions, q)
		}
	}
	sort.Ints(questions)

	merges := make([]MergeKey, 0, len(w.Merges))
	for m, ok := range w.Merges {
		if ok {
			merges = append(merges, m)
		}
	}
	sort.Slice(merges, func(i, j int) bool {
		if merges[i].Item != merges[j].Item {
			return merges[i].Item < merges[j].Item
		}
		if merges[i].Repo != merges[j].Repo {
			return merges[i].Repo < merges[j].Repo
		}
		return merges[i].FirstRequestSeq < merges[j].FirstRequestSeq
	})

	agents := make(map[string]*AgentWatch, len(w.Agents))
	for name, a := range w.Agents {
		if a != nil {
			agents[name] = a
		}
	}

	disk := watchStateDisk{
		Version:   watchStateVersion,
		Agents:    agents,
		Questions: questions,
		Merges:    merges,
		Resumed:   w.Resumed,
		Floor:     w.Floor,
	}
	data, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func (w *WatchState) agent(name string) *AgentWatch {
	a := w.Agents[name]
	if a == nil {
		a = &AgentWatch{}
		w.Agents[name] = a
	}
	return a
}

// Observe records one live Herdr observation for o.Agent.
// inSession is true when this process already received an earlier observation for o.Agent.
func (w *WatchState) Observe(o Obs, inSession bool, now time.Time) {
	_ = now
	a := w.agent(o.Agent)
	switch {
	case o.Status != "idle" && o.Status != "done":
		a.Spell = nil
	case a.Spell != nil && a.Spell.took(o.Change):
		// Same change number (e.g. after restart): keep existing spell.
	case a.Spell != nil && inSession && a.Last == "done" && o.Status == "idle":
		// done -> idle keeps the same free spell.
		a.Spell.Changes = append(a.Spell.Changes, o.Change)
	default:
		// New free spell (including idle -> done).
		a.Spell = &Spell{Changes: []int64{o.Change}}
		a.Spell.init()
	}
	a.Last = o.Status
	a.seen = true
}

// Lose clears runtime liveness for an agent that is no longer watched or whose Herdr watch failed.
func (w *WatchState) Lose(name string) {
	w.agent(name).seen = false
}

// LastResumeSeq returns the highest Seq of any round.resume event in events, or 0 if none.
func LastResumeSeq(events []board.Event) int64 {
	var last int64
	for _, e := range events {
		if e.Type == "round.resume" && e.Seq > last {
			last = e.Seq
		}
	}
	return last
}

// Log updates the resume floor whenever a new round.resume moves the round back to open.
func (w *WatchState) Log(state *board.State, lastResume int64, now time.Time) {
	if state == nil || lastResume <= w.Resumed || state.Status != "open" {
		return
	}
	w.Resumed = lastResume
	w.Floor = now
	for _, a := range w.Agents {
		if a == nil || a.Spell == nil {
			continue
		}
		for seq := range a.Spell.Steps {
			a.Spell.Steps[seq] = now
		}
	}
}

// OpenMerges derives all currently open merge requests from events and folded board state.
func OpenMerges(events []board.Event, state *board.State) []OpenMerge {
	if state == nil {
		return nil
	}
	lastAssigned := make(map[string]int64)
	for _, e := range events {
		if e.Type == "item.assigned" && e.Item != nil {
			if e.Seq > lastAssigned[*e.Item] {
				lastAssigned[*e.Item] = e.Seq
			}
		}
	}

	var out []OpenMerge
	for _, item := range state.Items {
		if item == nil || item.Dropped {
			continue
		}
		cutoff := lastAssigned[item.ID]
		byRepo := make(map[string]OpenMerge)
		for _, m := range item.Merges {
			if m.Seq <= cutoff {
				continue
			}
			if m.Done {
				delete(byRepo, m.Repo)
				continue
			}
			if _, exists := byRepo[m.Repo]; !exists {
				byRepo[m.Repo] = OpenMerge{
					Item:            item.ID,
					Repo:            m.Repo,
					FirstRequestSeq: m.Seq,
					At:              parseEventTime(m.At),
				}
			}
		}
		if len(byRepo) == 0 {
			continue
		}
		itemMerges := make([]OpenMerge, 0, len(byRepo))
		for _, om := range byRepo {
			itemMerges = append(itemMerges, om)
		}
		sort.Slice(itemMerges, func(i, j int) bool {
			if itemMerges[i].FirstRequestSeq != itemMerges[j].FirstRequestSeq {
				return itemMerges[i].FirstRequestSeq < itemMerges[j].FirstRequestSeq
			}
			return itemMerges[i].Repo < itemMerges[j].Repo
		})
		out = append(out, itemMerges...)
	}
	return out
}

func parseEventTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

type heldStep struct {
	scope string
	step  *board.Step
}

func openWorkingSteps(state *board.State, agent string) []heldStep {
	var out []heldStep
	add := func(scope string, step *board.Step) {
		if step != nil && step.Holder == agent && step.Status == "working" {
			out = append(out, heldStep{scope: scope, step: step})
		}
	}
	for _, item := range state.Items {
		if item == nil || item.Dropped {
			continue
		}
		add(item.ID, item.Step)
	}
	for name, track := range state.RoundSteps {
		if track == nil {
			continue
		}
		add(name, track.Step)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].step.Seq < out[j].step.Seq
	})
	return out
}

func (w *WatchState) floorTime(t time.Time) time.Time {
	if !w.Floor.IsZero() && t.Before(w.Floor) {
		return w.Floor
	}
	return t
}

// Due evaluates stalled holders, open blocking questions, and open merge requests at now.
// Returns alerts due at now and the earliest future deadline across pending conditions.
func (w *WatchState) Due(state *board.State, openMerges []OpenMerge, cfg WatchThresholds, now time.Time) (due []Alert, next time.Time) {
	if state == nil || state.Status != "open" {
		return nil, time.Time{}
	}

	reached := func(start time.Time, limit time.Duration) bool {
		at := start.Add(limit)
		if !now.Before(at) {
			return true
		}
		if next.IsZero() || at.Before(next) {
			next = at
		}
		return false
	}

	// 1. Stalled holders
	agentNames := make([]string, 0, len(w.Agents))
	for name := range w.Agents {
		agentNames = append(agentNames, name)
	}
	sort.Strings(agentNames)

	for _, name := range agentNames {
		a := w.Agents[name]
		if a == nil || !a.seen || a.Spell == nil {
			continue
		}
		a.Spell.init()
		steps := openWorkingSteps(state, name)
		active := make(map[int64]bool, len(steps))
		for _, h := range steps {
			active[h.step.Seq] = true
		}
		for seq := range a.Spell.Steps {
			if !active[seq] {
				delete(a.Spell.Steps, seq)
			}
		}
		for _, h := range steps {
			start, ok := a.Spell.Steps[h.step.Seq]
			if !ok || start.IsZero() {
				start = w.floorTime(now)
				a.Spell.Steps[h.step.Seq] = start
			} else {
				start = w.floorTime(start)
			}
			if a.Spell.Reported[h.step.Seq] {
				continue
			}
			if reached(start, cfg.Stall) {
				mins := int(now.Sub(start) / time.Minute)
				due = append(due, Alert{
					Kind:     AlertStall,
					Agent:    name,
					Scope:    h.scope,
					Step:     h.step.Step,
					Seq:      h.step.Seq,
					Assigned: parseEventTime(h.step.At),
					Minutes:  mins,
				})
			}
		}
	}

	// 2. Open blocking questions
	for _, q := range state.Questions {
		if q == nil || q.Answered != "" || !q.Blocking || w.Questions[q.Number] {
			continue
		}
		asked := parseEventTime(q.Asked)
		if asked.IsZero() {
			continue
		}
		start := w.floorTime(asked)
		if reached(start, cfg.QuestionAge) {
			mins := int(now.Sub(start) / time.Minute)
			due = append(due, Alert{
				Kind:     AlertQuestion,
				Question: q.Number,
				Audience: q.Audience,
				Item:     q.Item,
				Minutes:  mins,
			})
		}
	}

	// 3. Open merge requests
	for _, m := range openMerges {
		if m.At.IsZero() || w.Merges[m.Key()] {
			continue
		}
		start := w.floorTime(m.At)
		if reached(start, cfg.MergeAge) {
			mins := int(now.Sub(start) / time.Minute)
			due = append(due, Alert{
				Kind:    AlertMerge,
				Item:    m.Item,
				Repo:    m.Repo,
				Seq:     m.FirstRequestSeq,
				Minutes: mins,
			})
		}
	}

	return due, next
}

// MarkNotified records that alert a has been delivered so it will not repeat.
func (w *WatchState) MarkNotified(a Alert) {
	switch a.Kind {
	case AlertStall:
		if ag := w.Agents[a.Agent]; ag != nil && ag.Spell != nil {
			ag.Spell.init()
			ag.Spell.Reported[a.Seq] = true
		}
	case AlertQuestion:
		w.Questions[a.Question] = true
	case AlertMerge:
		w.Merges[MergeKey{
			Item:            a.Item,
			Repo:            a.Repo,
			FirstRequestSeq: a.Seq,
		}] = true
	}
}

// AlertMessage formats the operator notification title and body for a in zone.
func AlertMessage(a Alert, zone *time.Location) (title, body string) {
	if zone == nil {
		zone = view.MachineZone()
	}
	switch a.Kind {
	case AlertStall:
		title = fmt.Sprintf("Stalled agent: %s (%s %s)", a.Agent, a.Scope, a.Step)
		body = fmt.Sprintf("agent %s: free for %d min, holds %s %s since %s",
			a.Agent, a.Minutes, a.Scope, a.Step, a.Assigned.In(zone).Format("15:04"))
	case AlertQuestion:
		if a.Item != "" {
			title = fmt.Sprintf("Blocking question %d (%s, %s)", a.Question, a.Item, a.Audience)
			body = fmt.Sprintf("question %d for %s (item %s): open for %d min",
				a.Question, a.Audience, a.Item, a.Minutes)
		} else {
			title = fmt.Sprintf("Blocking question %d (%s)", a.Question, a.Audience)
			body = fmt.Sprintf("question %d for %s: open for %d min",
				a.Question, a.Audience, a.Minutes)
		}
	case AlertMerge:
		title = fmt.Sprintf("Merge request waiting: %s (%s)", a.Item, a.Repo)
		body = fmt.Sprintf("merge request for %s (%s): waiting for %d min",
			a.Item, a.Repo, a.Minutes)
	}
	return title, body
}
