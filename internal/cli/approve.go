package cli

// factory approve: the checks of scripts/approve.sh, with the reviewer's round 0
// read from the log, and then Walden's approval in each worktree of the item. It
// commits nothing.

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
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/walden"
)

// maxSummary is the most of what Walden printed that an approval keeps.
const maxSummary = 1024

var approveCommand = Command{
	Path:  []string{"approve"},
	Usage: "approve <item> <phase> [--by operator] [--factory <folder>]",
	Help:  "Approve the requirements, the design or the tasks of an item, after the reviewer has read them.",
	Args:  [2]int{2, 2},
	Flags: func(fs *flag.FlagSet) { options(fs, "by", "operator, when you carry the operator's word") },
	Run:   command(approve),
}

// approval is one call of factory approve.
type approval struct {
	c         *Context
	item      *board.Item
	phase, by string
	worktrees []worktree
	heads     map[string]string
}

func approve(c *Context) error {
	id, phase := c.arg(0), c.arg(1)
	if err := phaseArgument(phase); err != nil {
		return err
	}
	by, err := c.decider()
	if err != nil {
		return err
	}
	if err := c.caller("approve"); err != nil {
		return err
	}
	_, state, err := c.state()
	if err != nil {
		return err
	}
	s, err := c.scope(state, id, "")
	if err != nil {
		return err
	}
	if !featureForm.MatchString(s.item.Feature) {
		return Refuse("factory approve: item %s has no Walden feature, so it has no phase to approve", id)
	}
	a := &approval{c: c, item: s.item, phase: phase, by: by}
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
	c.again = fmt.Sprintf("factory approve %s %s", id, phase)
	if c.given("by") {
		c.again += " --by " + by
	}

	if a.done() {
		return a.answerQuestions(state)
	}
	round, err := a.readByTheReviewer()
	if err != nil {
		return err
	}
	text, err := a.walden()
	if err != nil {
		return err
	}
	e, err := event("approval", id, map[string]any{"feature": a.item.Feature, "phase": phase, "commits": a.heads,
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
	if err := a.answerQuestions(state); err != nil {
		return err
	}
	return a.promptOrchestrator()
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
	factory, err := filepath.EvalSymlinks(a.c.Factory)
	if err != nil {
		return err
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

// done says whether the log has the approval of these very commits.
func (a *approval) done() bool {
	for _, earlier := range a.item.Approvals {
		if earlier.Phase != a.phase || len(earlier.Commits) != len(a.heads) {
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

// body is a document without its front matter, line by line, as
// scripts/approve.sh reads it. A front matter that never closes is none.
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
// checks of it and of the text. The requirements may have none.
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
			return nil, Refuse("factory approve: %s: the last round 0 of the %s of %s names no commit of it", w.repo, a.phase, id)
		}
		full, err := git.Resolve(w.dir, named)
		if errors.Is(err, git.ErrNotFound) {
			return nil, Refuse("factory approve: %s: it has no commit %s, which round 0 names", w.repo, named)
		}
		if err != nil {
			return nil, err
		}
		read[w.repo] = full
	}

	// Every text is committed before any is compared with what round 0 read.
	now := map[string]string{}
	for _, w := range a.worktrees {
		for _, name := range documents(a.phase) {
			file := path.Join(".walden", "specs", a.item.Feature, name)
			content, err := os.ReadFile(filepath.Join(w.dir, filepath.FromSlash(file)))
			if errors.Is(err, fs.ErrNotExist) {
				return nil, Refuse("factory approve: %s has no %s", w.path, file)
			}
			if err != nil {
				return nil, err
			}
			head, err := git.Show(w.dir, a.heads[w.repo], file)
			if errors.Is(err, git.ErrNotFound) {
				return nil, Refuse("factory approve: %s of %s is not committed: the reviewer reads a commit", file, w.path)
			}
			if err != nil {
				return nil, err
			}
			now[w.path+" "+file] = body(content)
			if body(head) != body(content) {
				return nil, Refuse("factory approve: %s of %s has text that is not committed: the reviewer reads a commit", file, w.path)
			}
		}
	}
	for _, w := range a.worktrees {
		for _, name := range documents(a.phase) {
			file := path.Join(".walden", "specs", a.item.Feature, name)
			then, err := git.Show(w.dir, read[w.repo], file)
			if err != nil && !errors.Is(err, git.ErrNotFound) {
				return nil, err
			}
			if err != nil || body(then) != now[w.path+" "+file] {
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
			return a.c.Env.Walden.Status(ctx, w.dir, a.item.Feature)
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
		out, err := a.c.Env.Walden.Approve(context.Background(), w.dir, a.item.Feature, a.phase)
		if err != nil {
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
