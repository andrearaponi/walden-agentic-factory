package cli

// factory approve: phase approval checks, with the reviewer's round 0 read from
// board/events.jsonl via internal/round, and Walden approval in each worktree
// of the item. It commits nothing.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/checks"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/walden"
)

// maxSummary is the most of what Walden printed that an approval keeps.
const maxSummary = 1024

func init() {
	register(Command{
		Path:    []string{"approve"},
		Usage:   "approve <item> <phase> [--feature <feature>] [--by operator] [--factory <folder>]",
		Help:    "Approve the requirements, the design or the tasks of an item, after the reviewer has read them.",
		Args:    [2]int{2, 2},
		Roles:   []string{assistant, specRole},
		Example: `factory approve A design`,
		ByRole: map[string]RoleExample{
			specRole: {Usage: "approve <item> <phase> [--feature <feature>]", Call: `factory approve A design`},
		},
		Order: 200,
		Flags: func(fs *flag.FlagSet) {
			options(fs,
				"feature", "the Walden feature (default: the item's feature)",
				"by", "operator, when you carry the operator's word",
			)
		},
		Run: command(approve),
	})
}

// approval is one call of factory approve.
type approval struct {
	c         *Context
	item      *board.Item
	feature   string
	phase, by string
	worktrees []worktree
	heads     map[string]string
	realDir   string

	telWorktree *string
	telCommit   *string
}

func approve(c *Context) (retErr error) {
	id, phase := c.arg(0), c.arg(1)
	if err := phaseArgument(phase); err != nil {
		return err
	}
	if c.given("feature") && !checks.ValidFeatureName(c.option("feature")) {
		return Wrong("feature %q is not a valid feature name", c.option("feature"))
	}
	by, err := c.decider()
	if err != nil {
		return err
	}

	// Telemetry arming: steps 1-3 rejected invalid CLI arguments before this point.
	nowFn := c.Env.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	start := nowFn()
	var (
		telItem     string
		telFeature  string
		telWorktree string
		telCommit   string
	)
	if c.given("feature") {
		telFeature = c.option("feature")
	}
	defer func() {
		var bad wrongCall
		if errors.As(retErr, &bad) {
			return
		}
		exitCode := 0
		status := "ok"
		outcome := "approved"
		reason := ""
		if retErr != nil {
			status = "error"
			var cannot unchecked
			if errors.As(retErr, &cannot) {
				exitCode = 2
				outcome = "unchecked"
			} else {
				exitCode = 1
				outcome = "refused"
				reason = approveReason(retErr.Error())
			}
		}
		attrs := map[string]any{
			"walden.phase":    phase,
			"exit_code":       exitCode,
			"approve.outcome": outcome,
			"walden.feature":  telFeature,
			"approve.reason":  reason,
			"worktree":        telWorktree,
			"commit_sha":      telCommit,
		}
		checks.EmitSpan(c.Factory, checks.Span{
			Name:   "walden.approve",
			Start:  start,
			End:    nowFn(),
			Status: status,
			Item:   telItem,
			Attrs:  attrs,
		}, c.Env.Stderr)
	}()

	if err := c.caller("approve"); err != nil {
		return err
	}
	if c.given("by") && c.actor.name != assistant {
		return Refuse("factory approve: only the assistant may pass --by")
	}

	folder, err := roundpkg.Open(c.Factory)
	if err != nil {
		return Refuse("factory approve: %v", err)
	}
	snap, err := folder.ReadLog()
	if err != nil {
		return Refuse("factory approve: %v", err)
	}
	if err := snap.RequireClean(); err != nil {
		return RefuseNext("factory log verify", "%v", err)
	}
	state := snap.State

	s, err := c.scope(state, id, "")
	if err != nil {
		return err
	}
	telItem = s.item.ID
	if telFeature == "" && s.item.Feature != "" {
		telFeature = s.item.Feature
	}

	if c.actor.name != assistant {
		if s.item.Step == nil {
			return Refuse("factory approve: item %s has no open step: only the agent holding it may approve", id)
		}
		if s.item.Step.Holder != c.actor.name {
			return Refuse("factory approve: %s holds %s, and you are %s", s.item.Step.Holder, id, c.actor.name)
		}
	}

	feature := s.item.Feature
	if c.given("feature") {
		feature = c.option("feature")
	}
	if feature == "" {
		return Refuse("factory approve: item %s has no Walden feature: pass --feature <feature>", id)
	}
	if !checks.ValidFeatureName(feature) {
		return Refuse("factory approve: item %s has invalid Walden feature %q", id, feature)
	}
	telFeature = feature

	a := &approval{
		c:           c,
		item:        s.item,
		feature:     feature,
		phase:       phase,
		by:          by,
		realDir:     folder.RealDir,
		telWorktree: &telWorktree,
		telCommit:   &telCommit,
	}
	if a.worktrees, err = c.worktrees(s); err != nil {
		return err
	}
	for _, w := range a.worktrees {
		if err := a.ownWorktree(w); err != nil {
			return err
		}
	}
	if a.heads, err = c.heads(s, ""); err != nil {
		return err
	}
	a.setDefaultTelWorktree()

	c.again = fmt.Sprintf("factory approve %s %s", id, phase)
	if c.given("feature") {
		c.again += " --feature " + feature
	}
	if c.given("by") {
		c.again += " --by " + by
	}

	if a.done() {
		if c.actor.name == assistant {
			if err := a.answerQuestions(state); err != nil {
				return err
			}
		}
		a.printConfirmation()
		return nil
	}

	round, err := a.readByTheReviewer()
	if err != nil {
		return err
	}
	text, err := a.walden()
	if err != nil {
		return err
	}
	e, err := event("approval", id, map[string]any{"feature": a.feature, "phase": phase, "commits": a.heads,
		"walden": text}, "")
	if err != nil {
		return err
	}
	if round != nil {
		e.Ref = &round.Seq
	}
	if _, err := c.append(e); err != nil {
		return err
	}
	if c.actor.name == assistant {
		if err := a.answerQuestions(state); err != nil {
			return err
		}
		if err := a.promptOrchestrator(); err != nil {
			return err
		}
	}
	a.printConfirmation()
	return nil
}

func (a *approval) setDefaultTelWorktree() {
	if len(a.worktrees) == 0 {
		return
	}
	lowest := a.worktrees[0]
	for _, w := range a.worktrees[1:] {
		if w.repo < lowest.repo {
			lowest = w
		}
	}
	a.setTelWorktree(lowest)
}

func (a *approval) setTelWorktree(w worktree) {
	resolved := w.dir
	if realPath, err := filepath.EvalSymlinks(w.dir); err == nil {
		resolved = realPath
	}
	*a.telWorktree = resolved
	*a.telCommit = a.heads[w.repo]
}

func (a *approval) printConfirmation() {
	fmt.Fprintf(a.c.Env.Stdout, "approved %s (%s, %s); nothing was committed\n", a.item.ID, a.feature, a.phase)
}

func approveReason(msg string) string {
	first, _, _ := strings.Cut(msg, "\n")
	for _, prefix := range []string{"factory approve: ", "factory: ", "REFUSED "} {
		if rest, ok := strings.CutPrefix(first, prefix); ok {
			first = rest
			break
		}
	}
	return strings.TrimSpace(first)
}

// ownWorktree checks that a worktree of the item is wt/<repo>/<name> of this
// factory, on real paths, and not one of the factory's own.
func (a *approval) ownWorktree(w worktree) error {
	own := func(name string) error {
		if strings.HasPrefix(name, "_") {
			return Refuse("factory approve: %s is not the worktree of an item: no specification is approved there", w.path)
		}
		return nil
	}
	if err := own(path.Base(w.path)); err != nil {
		return err
	}
	factory := a.realDir
	if factory == "" {
		var err error
		factory, err = filepath.EvalSymlinks(a.c.Factory)
		if err != nil {
			return err
		}
	}
	if isWorktree(w.dir) {
		real, err := filepath.EvalSymlinks(w.dir)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(factory, real)
		parts := strings.Split(filepath.ToSlash(relative), "/")
		if err == nil && len(parts) == 3 && parts[0] == "wt" && parts[1] == w.repo {
			return own(parts[2])
		}
	}
	return Refuse("factory approve: %s is not a worktree wt/%s/<name> of this factory", w.path, w.repo)
}

// done says whether the log has the approval of this feature, phase, and commits.
func (a *approval) done() bool {
	for _, earlier := range a.item.Approvals {
		if earlier.Feature != a.feature || earlier.Phase != a.phase || len(earlier.Commits) != len(a.heads) {
			continue
		}
		same := true
		for repo, head := range a.heads {
			same = same && earlier.Commits[repo] == head
		}
		if same {
			return true
		}
	}
	return false
}

// documents are those that the reviewer must have read: the phase, and the
// phases it rests on.
func documents(phase string) []string {
	var all []string
	for _, name := range board.Phases() {
		all = append(all, name+".md")
		if name == phase {
			break
		}
	}
	return all
}

var frontMatterLine = regexp.MustCompile(`^---[ \t\r\f\v]*$`)

// body is a document without its front matter, line by line. A front matter
// that never closes is treated as document body.
func body(content []byte) string {
	lines := strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
	if frontMatterLine.MatchString(lines[0]) {
		for i := 1; i < len(lines); i++ {
			if frontMatterLine.MatchString(lines[i]) {
				return strings.Join(lines[i+1:], "\n")
			}
		}
	}
	return strings.Join(lines, "\n")
}

// readByTheReviewer returns the round 0 that the approval rests on, after the
// checks of it and of the text. Requirements may have no round 0, in which case
// requirements.md must still exist on disk in every worktree of the item.
func (a *approval) readByTheReviewer() (*board.Round, error) {
	var round *board.Round
	for i := range a.item.Rounds {
		if r := &a.item.Rounds[i]; r.Round == 0 && r.On == a.phase {
			round = r
		}
	}
	id := a.item.ID
	if round == nil {
		if a.phase == "requirements" {
			file := path.Join(".walden", "specs", a.feature, "requirements.md")
			for _, w := range a.worktrees {
				if _, err := os.Stat(filepath.Join(w.dir, filepath.FromSlash(file))); errors.Is(err, fs.ErrNotExist) {
					a.setTelWorktree(w)
					return nil, Refuse("factory approve: %s has no %s", w.path, file)
				} else if err != nil {
					a.setTelWorktree(w)
					return nil, err
				}
			}
			return nil, nil
		}
		return nil, Refuse("factory approve: item %s has no round 0 of the %s: the reviewer has not read that phase", id, a.phase)
	}
	if n := round.Counts; n.Blocker > 0 || n.Major > 0 {
		return nil, Refuse("factory approve: the last round 0 of the %s of %s found %d blocker and %d major",
			a.phase, id, n.Blocker, n.Major)
	}
	read := map[string]string{}
	for _, w := range a.worktrees {
		named := round.Commits[w.repo]
		if named == "" {
			a.setTelWorktree(w)
			return nil, Refuse("factory approve: %s: the last round 0 of the %s of %s names no commit of it", w.repo, a.phase, id)
		}
		full, err := git.Resolve(w.dir, named)
		if errors.Is(err, git.ErrNotFound) {
			a.setTelWorktree(w)
			return nil, Refuse("factory approve: %s: it has no commit %s, which round 0 names", w.repo, named)
		}
		if err != nil {
			a.setTelWorktree(w)
			return nil, err
		}
		read[w.repo] = full
	}

	// Every text is committed before any is compared with what round 0 read.
	now := map[string]string{}
	for _, w := range a.worktrees {
		for _, name := range documents(a.phase) {
			file := path.Join(".walden", "specs", a.feature, name)
			content, err := os.ReadFile(filepath.Join(w.dir, filepath.FromSlash(file)))
			if errors.Is(err, fs.ErrNotExist) {
				a.setTelWorktree(w)
				return nil, Refuse("factory approve: %s has no %s", w.path, file)
			}
			if err != nil {
				a.setTelWorktree(w)
				return nil, err
			}
			head, err := git.Show(w.dir, a.heads[w.repo], file)
			if errors.Is(err, git.ErrNotFound) {
				a.setTelWorktree(w)
				return nil, Refuse("factory approve: %s of %s is not committed: the reviewer reads a commit", file, w.path)
			}
			if err != nil {
				a.setTelWorktree(w)
				return nil, err
			}
			now[w.path+" "+file] = body(content)
			if body(head) != body(content) {
				a.setTelWorktree(w)
				return nil, Refuse("factory approve: %s of %s has text that is not committed: the reviewer reads a commit", file, w.path)
			}
		}
	}
	for _, w := range a.worktrees {
		for _, name := range documents(a.phase) {
			file := path.Join(".walden", "specs", a.feature, name)
			then, err := git.Show(w.dir, read[w.repo], file)
			if err != nil && !errors.Is(err, git.ErrNotFound) {
				a.setTelWorktree(w)
				return nil, err
			}
			if err != nil || body(then) != now[w.path+" "+file] {
				a.setTelWorktree(w)
				return nil, Refuse("factory approve: %s of %s changed after round 0 read it: the reviewer reads what changed",
					file, w.path)
			}
		}
	}
	return round, nil
}

// walden approves the phase in each worktree where Walden does not say that it
// is approved and fresh, and returns what an approval records. The status of
// every worktree is read before the first approval.
func (a *approval) walden() (string, error) {
	statuses := make([]walden.Document, len(a.worktrees))
	name := a.phase + ".md"
	for i, w := range a.worktrees {
		documents, err := within(a.c, waldenLimit, func(ctx context.Context) ([]walden.Document, error) {
			return a.c.Env.Walden.Status(ctx, w.dir, a.feature)
		})
		found := false
		for _, d := range documents {
			if d.Name == name {
				statuses[i], found = d, true
			}
		}
		if err == nil && !found {
			err = fmt.Errorf("walden status lists no %s", name)
		}
		if err != nil {
			a.setTelWorktree(w)
			return "", unchecked(fmt.Sprintf("approve: could not check %s: %v", w.path, err))
		}
	}

	var (
		lines    []string
		approved []string
	)
	for i, w := range a.worktrees {
		if d := statuses[i]; d.Status == "approved" && d.Fresh {
			lines = append(lines, fmt.Sprintf("%s: walden status: approved_at %s, approved_fingerprint %s",
				w.repo, d.ApprovedAt, d.ApprovedFingerprint))
			approved = append(approved, w.path)
			continue
		}
		// No time limit: Walden must not be stopped while it writes.
		out, err := a.c.Env.Walden.Approve(context.Background(), w.dir, a.feature, a.phase)
		if err != nil {
			a.setTelWorktree(w)
			where := "none"
			if len(approved) > 0 {
				where = strings.Join(approved, ", ")
			}
			return "", Refuse("factory approve: Walden did not approve in %s: %v\nApproved so far: %s.\n"+
				"Fix what Walden says, then run again: %s", w.path, err, where, a.c.again)
		}
		lines = append(lines, w.repo+": "+cut(strings.TrimSpace(out), maxSummary))
		approved = append(approved, w.path)
	}
	return strings.Join(lines, "\n"), nil
}

// cut shortens a text to a number of bytes, between two characters.
func cut(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}

// answerQuestions answers the open questions that ask for this approval.
func (a *approval) answerQuestions(state *board.State) error {
	if a.feature != a.item.Feature {
		return nil
	}
	for _, q := range state.Questions {
		if q.Item != a.item.ID || q.Answered != "" || q.Question != approvalQuestion(a.item.ID, a.phase) {
			continue
		}
		data := map[string]any{"number": q.Number, "answer": "approved", "by": a.by}
		if _, err := a.c.write("question.answered", "", data, ""); err != nil {
			return err
		}
	}
	return nil
}

func (a *approval) promptOrchestrator() error {
	team, err := a.c.team()
	if err != nil {
		return err
	}
	for _, m := range team {
		if m.role == orchestrator {
			a.c.deliver(m.name, fmt.Sprintf("factory: the %s of %s is approved. Read it with: factory show %s",
				a.phase, a.item.ID, a.item.ID))
			break
		}
	}
	return nil
}
