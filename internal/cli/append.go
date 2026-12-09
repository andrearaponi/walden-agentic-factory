package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	skill "github.com/andrearaponi/walden-agentic-factory"
	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// appender is the one method of eventlog.Log that the commands write with.
type appender interface {
	Append(board.Event, func(board.Event, *board.State) error) (board.Event, error)
}

// roundLog opens the log of the factory folder when it is written to, so that a
// command that only reads never needs it.
type roundLog struct {
	dir string
	now func() time.Time
}

func (l roundLog) Append(e board.Event, followUp func(board.Event, *board.State) error) (board.Event, error) {
	log, err := eventlog.Open(l.dir, l.now, skill.Version())
	if err != nil {
		return board.Event{}, err
	}
	return log.Append(e, followUp)
}

// event builds an event from what a command gives: an empty item is none.
func event(typ, item string, data map[string]any, text string) (board.Event, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return board.Event{}, err
	}
	e := board.Event{Type: typ, Data: raw, Text: text}
	if item != "" {
		e.Item = &item
	}
	return e, nil
}

// append writes one event in the name of the caller, through the checks and the
// lock of the log, then the views, and returns the event as written. A view
// that cannot be written is a warning of the call: the event is in the log.
func (c *Context) append(e board.Event) (board.Event, error) {
	e.Actor = c.actor.name
	var (
		seen    board.Event // the event that the views got
		viewErr error
	)
	written, err := c.log.Append(e, func(w board.Event, s *board.State) error {
		seen, viewErr = w, c.views(w, s)
		return viewErr
	})
	switch {
	case viewErr != nil:
		c.warnings = append(c.warnings, fmt.Sprintf("factory: event %d: %v", seen.Seq, viewErr))
		written = seen
	case err != nil:
		return board.Event{}, err
	}
	c.written = append(c.written, written)
	return written, nil
}

// write builds an event and appends it.
func (c *Context) write(typ, item string, data map[string]any, text string) (board.Event, error) {
	e, err := event(typ, item, data, text)
	if err != nil {
		return board.Event{}, err
	}
	return c.append(e)
}

// state reads the log and folds it.
func (c *Context) state() ([]board.Event, *board.State, error) {
	events, _, err := (&eventlog.Log{Dir: c.Factory}).Read()
	if err != nil {
		return nil, nil, err
	}
	state, err := board.Fold(events)
	return events, state, err
}

// known returns the item of an id, or nil. For an item that the log has, a
// refusal of the call sends the caller to read it.
func (c *Context) known(state *board.State, id string) *board.Item {
	for _, item := range state.Items {
		if item.ID == id {
			c.show = "factory show " + id
			return item
		}
	}
	return nil
}

// command makes the Run of a command of the agents: every refusal ends with the
// command to run instead, and one that comes after a write says what was
// written and how to finish.
func command(run func(*Context) error) func(*Context) error {
	return func(c *Context) error {
		if absolute, err := filepath.Abs(c.Factory); err == nil {
			c.Factory = absolute
		}
		err := run(c)
		var (
			bad    wrongCall
			cannot unchecked
			next   *refusalNext
			status exitStatus
		)
		if err == nil || errors.As(err, &bad) || errors.As(err, &cannot) || errors.As(err, &status) {
			return err
		}
		if !errors.As(err, &next) {
			instead := c.show
			if instead == "" {
				instead = c.help()
			}
			next = &refusalNext{message: err.Error(), next: instead}
		}
		if len(c.written) > 0 && c.again != "" {
			var done []string
			for _, e := range c.written {
				done = append(done, fmt.Sprintf("%s at seq %d", e.Type, e.Seq))
			}
			next = &refusalNext{next: c.again, message: fmt.Sprintf("%s\nalready written: %s\nrun the same command again: %s",
				next.message, strings.Join(done, ", "), c.again)}
		}
		return next
	}
}
