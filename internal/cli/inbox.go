package cli

// factory inbox: what is new for the caller. It reads the log, appends nothing
// and writes no file outside state/cursors/.

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
	"github.com/andrearaponi/walden-agentic-factory/internal/wait"
)

func init() {
	register(Command{
		Path:      []string{"inbox"},
		Usage:     "inbox [--since <seq>] [--factory <folder>]",
		Help:      "Print what is new for you, and remember it as shown.",
		Roles:     []string{anyone},
		Example:   `factory inbox`,
		Order:     440,
		HelpOrder: 240,
		Flags: func(fs *flag.FlagSet) {
			options(fs, "since", "print again what is for you after this seq, and remember nothing")
		},
		Run: command(inbox),
	})
}

// reader resolves who reads, and refuses a factory folder that cannot hold a
// cursor.
func (c *Context) reader() error {
	if err := c.resolveActor(""); err != nil {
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

// zone is the zone of the local times that a wait and an inbox print: that of
// the machine, as the views have it.
func (c *Context) zone() *time.Location {
	if c.Env.Zone != nil {
		return c.Env.Zone
	}
	return view.MachineZone()
}

// readError is the refusal of a log that has a line that is not an event.
func readError(err error) error { return RefuseNext("factory log verify", "%v", err) }

// cursorError is the refusal of a cursor that cannot be one of this log.
func cursorError(err error) error { return RefuseNext("factory inbox --since 0", "%v", err) }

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
		printInbox(c, wait.Fresh(wait.For(events, name, role), since, nil), since, events)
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
	if err := wait.CheckCursor(name, cursor, cursorErr, events); err != nil {
		return cursorError(err)
	}
	prompted, err := locked.Prompted()
	if err != nil {
		return Refuse("%v", err)
	}
	printInbox(c, wait.Fresh(wait.For(events, name, role), cursor, prompted), cursor, events)
	if err := locked.SetCursor(wait.LastSeq(events)); err != nil {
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
	wait.Print(c.Env.Stdout, found, after, wait.LastSeq(events), c.zone(), view.ClosingLine)
}
