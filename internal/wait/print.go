package wait

import (
	"fmt"
	"io"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// Fresh are the events after a seq for which no prompt was delivered.
func Fresh(events []board.Event, after int64, prompted map[int64]bool) []board.Event {
	var out []board.Event
	for _, e := range events {
		if e.Seq > after && !prompted[e.Seq] {
			out = append(out, e)
		}
	}
	return out
}

// Print writes the range that was read, after one seq and up to another, the
// lines of the events and how to read their scopes.
func Print(w io.Writer, events []board.Event, after, last int64, zone *time.Location, closing func(board.Event) string) {
	fmt.Fprintf(w, "events #%d..#%d\n", after+1, last)
	for _, e := range events {
		for _, line := range Lines(e, zone, closing) {
			fmt.Fprintln(w, line)
		}
	}
	if show := ShowLine(events); show != "" {
		fmt.Fprintln(w, show)
	}
}

// LastSeq is the seq of the last event, 0 without one.
func LastSeq(events []board.Event) int64 {
	if len(events) == 0 {
		return 0
	}
	return events[len(events)-1].Seq
}

// CursorError is the refusal of a cursor that cannot be one of the log.
type CursorError struct {
	Actor string
	Last  int64 // the last seq of the log
	Why   string
}

func (e *CursorError) Error() string {
	return fmt.Sprintf("factory: %s; the last seq of the log is %d. Remove state/cursors/%s to read from the start",
		e.Why, e.Last, e.Actor)
}

// CheckCursor refuses a cursor that could not be read, or that is past the log.
func CheckCursor(actor string, cursor int64, err error, events []board.Event) error {
	last := LastSeq(events)
	switch {
	case err != nil:
		return &CursorError{Actor: actor, Last: last, Why: err.Error()}
	case cursor > last:
		return &CursorError{Actor: actor, Last: last, Why: fmt.Sprintf("state/cursors/%s holds %d", actor, cursor)}
	}
	return nil
}
