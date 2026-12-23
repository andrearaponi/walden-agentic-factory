package cli

// factory pending: what is still open for the caller. It reads the files of the
// round, appends nothing and writes nothing.

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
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
