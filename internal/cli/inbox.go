package cli

// factory inbox: what is new for the caller. It reads the log, appends nothing
// and writes no file outside state/cursors/.

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/wait"
)

var inboxCommand = Command{
	Path:  []string{"inbox"},
	Usage: "inbox [--since <seq>] [--factory <folder>]",
	Help:  "Print what is new for you, and remember it as shown.",
	Flags: func(fs *flag.FlagSet) {
		options(fs, "since", "print again what is for you after this seq, and remember nothing")
	},
	Run: command(inbox),
}

// reader resolves who reads, and refuses a factory folder that cannot hold a
// cursor.
func (c *Context) reader() error {
	if err := c.resolveActor(); err != nil {
		return err
	}
	if info, err := os.Stat(filepath.Join(c.Factory, "state")); err != nil || !info.IsDir() {
		return Refuse("%s has no folder state/", c.Factory)
	}
	return nil
}

// store is the cursor files of the factory folder.
func (c *Context) store() *cursors.Store {
	return &cursors.Store{Dir: filepath.Join(c.Factory, "state", "cursors"),
		BeforeLock: c.Env.LockHooks.BeforeLock, AfterLock: c.Env.LockHooks.AfterLock}
}

// zone is the zone of the times that wait and inbox print.
func (c *Context) zone() *time.Location {
	if c.Env.Zone != nil {
		return c.Env.Zone
	}
	return time.UTC
}

// closingLine is the closing line of a review round.
func closingLine(board.Event) string { return "" }

// readError is the refusal of a log that has a line that is not an event.
func readError(err error) error { return RefuseNext("factory log verify", "%v", err) }

// cursorError is the refusal of a cursor that cannot be one of this log.
func cursorError(actor string, last int64, why string) error {
	return RefuseNext("factory inbox --since 0",
		"factory: %s; the last seq of the log is %d. Remove state/cursors/%s to read from the start", why, last, actor)
}

// checkCursor refuses a cursor that cannot be read, or that is past the log.
func checkCursor(actor string, cursor int64, err error, events []board.Event) error {
	var last int64
	if n := len(events); n > 0 {
		last = events[n-1].Seq
	}
	if err != nil {
		return cursorError(actor, last, err.Error())
	}
	if cursor > last {
		return cursorError(actor, last, "state/cursors/"+actor+" holds "+strconv.FormatInt(cursor, 10))
	}
	return nil
}

// fresh are the events after a seq for which no prompt was delivered.
func fresh(events []board.Event, after int64, prompted map[int64]bool) []board.Event {
	var out []board.Event
	for _, e := range events {
		if e.Seq > after && !prompted[e.Seq] {
			out = append(out, e)
		}
	}
	return out
}

// printEvents writes the range, the line of each event and how to read their
// scopes.
func printEvents(w io.Writer, events []board.Event, after, last int64, zone *time.Location) {
	fmt.Fprintf(w, "events #%d..#%d\n", after+1, last)
	for _, e := range events {
		for _, line := range wait.Lines(e, zone, closingLine) {
			fmt.Fprintln(w, line)
		}
	}
	if show := wait.ShowLine(events); show != "" {
		fmt.Fprintln(w, show)
	}
}

func inbox(c *Context) error {
	var since int64
	again := c.given("since")
	if again {
		n, err := strconv.ParseInt(c.option("since"), 10, 64)
		if err != nil || n < 0 {
			return Wrong("--since is a seq, 0 or more, not %q", c.option("since"))
		}
		since = n
	}
	if err := c.reader(); err != nil {
		return err
	}
	name, role := c.actor.name, c.actor.role

	if again { // no lock and no file written
		events, _, err := c.state()
		if err != nil {
			return readError(err)
		}
		printInbox(c, fresh(wait.For(events, name, role), since, nil), since, events)
		return nil
	}

	locked, err := c.store().Lock(name, 0, nil)
	if err != nil {
		return Refuse("%v", err)
	}
	defer locked.Unlock()
	cursor, cursorErr := locked.Cursor()
	events, _, err := c.state()
	if err != nil {
		return readError(err)
	}
	if err := checkCursor(name, cursor, cursorErr, events); err != nil {
		return err
	}
	prompted, err := locked.Prompted()
	if err != nil {
		return Refuse("%v", err)
	}
	printInbox(c, fresh(wait.For(events, name, role), cursor, prompted), cursor, events)
	if n := len(events); n > 0 {
		cursor = events[n-1].Seq
	}
	if err := locked.SetCursor(cursor); err != nil {
		return Refuse("%v", err)
	}
	return nil
}

// printInbox prints what an inbox found.
func printInbox(c *Context, found []board.Event, after int64, events []board.Event) {
	if len(found) == 0 {
		fmt.Fprintln(c.Env.Stdout, "nothing new")
		return
	}
	printEvents(c.Env.Stdout, found, after, events[len(events)-1].Seq, c.zone())
}
