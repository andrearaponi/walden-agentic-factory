package cli

// factory pending: what is still open for the caller. It reads the files of the
// round, appends nothing and writes nothing.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
	"github.com/andrearaponi/walden-agentic-factory/internal/wait"
)

func init() {
	register(Command{
		Path:      []string{"pending"},
		Usage:     "pending [--factory <folder>]",
		Help:      "Print what is still open for you. It changes nothing.",
		Roles:     []string{anyone},
		Example:   `factory pending`,
		Order:     445,
		HelpOrder: 245,
		Run:       command(pending),
	})
}

// report is the text of pending, complete before its first byte is printed.
type report struct{ lines []string }

// add keeps one line. Text of the log is shown with a visible sign in place of
// each character that could move or erase what is on a terminal.
func (r *report) add(format string, args ...any) {
	r.lines = append(r.lines, visible(fmt.Sprintf(format, args...)))
}

func visible(line string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || c == '\u2028' || c == '\u2029' {
			return unicode.ReplacementChar
		}
		return c
	}, line)
}

func (r *report) printTo(w io.Writer) {
	fmt.Fprintln(w, strings.Join(r.lines, "\n"))
}

// reading is what one call of pending works from.
type reading struct {
	c       *Context
	events  []board.Event
	state   *board.State
	now     time.Time
	resumed *time.Time // the last resume of the round
	seen    map[string]*shownTo
	unknown []string // the agents whose files do not say what they were shown
}

// shownTo is what an agent was shown, as its files say.
type shownTo struct {
	cursor   int64
	prompted map[int64]bool
	unknown  string // why it cannot be said, and empty when it can
}

func pending(c *Context) error {
	if err := c.reader(); err != nil {
		return err
	}
	events, state, err := c.state()
	if err != nil {
		return readError(err)
	}
	p := &reading{c: c, events: events, state: state, now: c.Env.Now()}
	if at, ok := roundpkg.LastResumeTime(events, state); ok {
		p.resumed = &at
	}

	var r report
	p.waits(&r)
	switch {
	case roundpkg.Closed(c.Factory, state):
		r.add("the round is closed: no move is listed")
	case state.Status == "held":
		r.add("the round is held: no move is listed until it resumes")
	default:
		moves, err := wait.Moves(events)
		if err != nil {
			return readError(err)
		}
		p.open(&r, moves)
		p.settled(&r, moves)
		switch c.actor.role {
		case wait.Orchestrator:
			p.handOffs(&r, moves)
		case wait.Assistant:
			p.handOffs(&r, moves)
			p.newForOrchestrator(&r)
		}
		for _, agent := range p.unknown {
			r.add("unknown what was shown to %s: %s", agent, p.seen[agent].unknown)
		}
		p.notListed(&r)
	}
	r.printTo(c.Env.Stdout)
	return nil
}

// event adds the lines of an event as an inbox prints it.
func (p *reading) event(r *report, e board.Event) {
	for _, line := range wait.Lines(e, p.c.zone(), view.ClosingLine) {
		r.add("  %s", line)
	}
}

// age is how long ago an event was recorded, and how long after the last resume
// of the round when it is older than that.
func (p *reading) age(e board.Event) string {
	at, ok := roundpkg.ParseTime(e.At)
	if !ok {
		return "an unknown time"
	}
	minutes := func(since time.Time) string {
		return status.AgeWords(int(max(p.now.Sub(since), 0) / time.Minute))
	}
	age := minutes(at)
	if p.resumed != nil && at.Before(*p.resumed) {
		age += " (" + minutes(*p.resumed) + " since resume)"
	}
	return age
}

// open lists the open moves of the caller.
func (p *reading) open(r *report, moves []wait.Move) {
	var asked []board.Event
	for _, m := range moves {
		if m.Settled != nil || !m.For(p.c.actor.name, p.c.actor.role) {
			continue
		}
		if len(asked) == 0 {
			r.add("== Open for %s", p.c.actor.name)
		}
		asked = append(asked, m.Asked)
		p.event(r, m.Asked)
		r.add("    open for %s", p.age(m.Asked))
		switch m.Kind {
		case wait.Merge:
			r.add("    last requested commit %.7s", m.Commit)
		case wait.FollowItem:
			for _, q := range p.state.Questions {
				if q.Item == m.Item && q.Blocking && q.Answered == "" {
					r.add("    blocking question %d for %s has no answer", q.Number, q.Audience)
				}
			}
		}
	}
	if len(asked) == 0 {
		r.add("no open move found")
		return
	}
	if show := wait.ShowLine(asked); show != "" {
		r.add("  %s", show)
	}
}

// shown reads what an agent was shown, once. It takes no lock. The prompt
// record comes first and the cursor second: a wait moves its cursor before it
// drops the records behind it, so this order misses nothing that was shown.
func (p *reading) shown(agent string) *shownTo {
	if s, ok := p.seen[agent]; ok {
		return s
	}
	s := &shownTo{}
	if p.seen == nil {
		p.seen = map[string]*shownTo{}
	}
	p.seen[agent] = s
	defer func() {
		if s.unknown != "" {
			p.unknown = append(p.unknown, agent)
		}
	}()

	store := p.c.store()
	var err error
	if s.prompted, err = store.PeekPrompted(agent); err != nil {
		s.unknown = cause("state/cursors/"+agent+".prompted", err)
		return s
	}
	if s.cursor, err = store.PeekCursor(agent); err != nil {
		s.unknown = cause("state/cursors/"+agent, err)
		return s
	}
	if s.cursor > wait.LastSeq(p.events) {
		// An event can be recorded and shown after the log was read. The log is
		// read once more, only to judge the cursor.
		events, _, err := (&eventlog.Log{Dir: p.c.Factory}).Read()
		if err != nil || s.cursor > wait.LastSeq(events) {
			s.unknown = fmt.Sprintf("state/cursors/%s holds %d, past the last event of the log", agent, s.cursor)
		}
	}
	return s
}

// cause says why a file does not tell what was shown.
func cause(file string, err error) string {
	var at *fs.PathError
	if errors.As(err, &at) {
		return file + ": " + at.Err.Error()
	}
	return err.Error()
}

// fresh are the events that are new for an agent with a role. It
// says false when the files of the agent cannot say.
func (p *reading) fresh(agent, role string) ([]board.Event, bool) {
	s := p.shown(agent)
	if s.unknown != "" {
		return nil, false
	}
	return wait.Fresh(wait.For(p.events, agent, role), s.cursor, s.prompted), true
}

func has(events []board.Event, seq int64) bool {
	return slices.ContainsFunc(events, func(e board.Event) bool { return e.Seq == seq })
}

// settledShown is the most settled events that are listed.
const settledShown = 5

// settled lists the new events of the caller that asked it for a move that is
// settled, each with the event that settled it.
func (p *reading) settled(r *report, moves []wait.Move) {
	name, role := p.c.actor.name, p.c.actor.role
	fresh, ok := p.fresh(name, role)
	if !ok {
		return
	}
	var past []wait.Move
	for _, m := range moves {
		if m.Settled != nil && m.For(name, role) && has(fresh, m.Asked.Seq) {
			past = append(past, m)
		}
	}
	if len(past) == 0 {
		return
	}
	r.add("== Settled before you saw them")
	if others := len(past) - settledShown; others > 0 {
		r.add("  %d others, older than these, are not listed", others)
		past = past[others:]
	}
	for _, m := range past {
		p.event(r, m.Asked)
		for i, line := range wait.Lines(*m.Settled, p.c.zone(), view.ClosingLine) {
			if i == 0 {
				line = "settled by " + line
			}
			r.add("    %s", line)
		}
	}
}

// handOffs lists the open steps whose holder was not shown the assignment and
// has recorded nothing in that scope since.
func (p *reading) handOffs(r *report, moves []wait.Move) {
	listed := false
	for _, m := range moves {
		if m.Settled != nil || m.Kind != wait.Work {
			continue
		}
		holder := m.Owner
		fresh, ok := p.fresh(holder, "")
		if !ok || !has(fresh, m.Asked.Seq) || p.wroteSince(holder, m.Asked) {
			continue
		}
		if !listed {
			r.add("== Hand-offs with no confirmed arrival")
			listed = true
		}
		p.event(r, m.Asked)
		r.add("    %s. The text may have arrived. To check: factory agents read %s, or the factory inbox of %s itself",
			p.age(m.Asked), holder, holder)
	}
}

// wroteSince says whether an agent recorded an event in the scope of an
// assignment after it. An item and a round step of the same name are two
// scopes.
func (p *reading) wroteSince(agent string, assignment board.Event) bool {
	scope := wait.Scope(assignment)
	return slices.ContainsFunc(p.events, func(e board.Event) bool {
		return e.Seq > assignment.Seq && e.Actor == agent &&
			(e.Item == nil) == (assignment.Item == nil) && wait.Scope(e) == scope
	})
}

// orchestrator is the first agent of team.tsv with that role, ready or not,
// and empty when there is none.
func (p *reading) orchestrator() (string, error) {
	team, err := p.c.team()
	for _, m := range team {
		if m.role == wait.Orchestrator {
			return m.name, err
		}
	}
	return "", err
}

const noOrchestrator = "team.tsv has no agent with that role"

// newForOrchestrator counts the events that the orchestrator has not been
// shown.
func (p *reading) newForOrchestrator(r *report) {
	name, err := p.orchestrator()
	switch {
	case err != nil:
		r.add("events new for the orchestrator: unknown, %s", cause("team.tsv", err))
		return
	case name == "":
		r.add("events new for the orchestrator: %s", noOrchestrator)
		return
	}
	fresh, ok := p.fresh(name, wait.Orchestrator)
	switch {
	case !ok:
	case len(fresh) == 0:
		r.add("events new for %s: none", name)
	default:
		r.add("events new for %s: %d, the oldest #%d, %s", name, len(fresh), fresh[0].Seq, p.age(fresh[0]))
	}
}

// waits says whether a wait of the caller runs, and for the assistant whether
// one of the orchestrator does. A worker is told nothing of waits.
func (p *reading) waits(r *report) {
	switch p.c.actor.role {
	case wait.Orchestrator:
		p.wait(r, p.c.actor.name, true)
	case wait.Assistant:
		p.wait(r, p.c.actor.name, true)
		switch name, err := p.orchestrator(); {
		case err != nil:
			r.add("wait of the orchestrator: unknown: %s", cause("team.tsv", err))
		case name == "":
			r.add("wait of the orchestrator: unknown: %s", noOrchestrator)
		default:
			p.wait(r, name, false)
		}
	}
}

// wait adds the line on the wait of an actor. Only the caller is given the
// command that ends its own, and only when the mark holds a process ID. Each
// unknown line names the one file that it is about.
func (p *reading) wait(r *report, actor string, own bool) {
	store := p.c.store()
	pid, running, err := store.Look(actor)
	mark := "state/cursors/" + actor + ".wait"
	var word *strconv.NumError
	switch {
	case errors.Is(err, cursors.ErrBusy):
		r.add("wait of %s: unknown: another command holds state/cursors/%s.lock, a prompt on its way does so for up to 10 seconds, read again",
			actor, actor)
	case errors.As(err, &word) || err == nil && running && pid <= 1:
		r.add("wait of %s: unknown: %s is held, with no process ID in it", actor, mark)
	case err != nil:
		var at *fs.PathError
		if errors.As(err, &at) {
			if file, relErr := filepath.Rel(p.c.Factory, at.Path); relErr == nil {
				err = errors.New(file + ": " + at.Err.Error())
			}
		}
		r.add("wait of %s: unknown: %v", actor, err)
	case !running:
		r.add("wait of %s: none runs", actor)
	default:
		line := fmt.Sprintf("wait of %s: runs, process %d. This does not show that a chat will be woken.", actor, pid)
		if own {
			line += fmt.Sprintf(" To end it without moving its cursor: kill %d.", pid)
		}
		r.add("%s", line)
	}
}

// notListed says what the open moves do not cover, and where to read it.
func (p *reading) notListed(r *report) {
	r.add("Not in this list:")
	r.add("  answers and decisions: the Decisions of board/STATUS.md")
	switch p.c.actor.role {
	case wait.Orchestrator:
		r.add("  reports about agents: factory status")
		r.add("  items that are still queued: factory status and the Queue of PLAN.md")
	case wait.Assistant:
		r.add("  reports about agents: factory status")
		r.add("  the first round step after the last merge, and the close of the round after the delivery: factory status")
		r.add("  failures that the manual test gives only in its text: board/outcome.md")
	}
}
