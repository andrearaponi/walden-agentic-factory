package wait

// The loop of a wait. It holds no rule of its own: For says which events are
// for the actor, and the cursor files serialize what it shows.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

// Deps is what a wait gets from outside.
type Deps struct {
	Now            func() time.Time
	After          func(time.Duration) <-chan time.Time
	Herdr          herdr.Client
	Store          *cursors.Store
	Log            *eventlog.Log
	Closing        func(board.Event) string // the closing line of a review round
	Panes          map[string]string        // the pane of each agent of state/panes.tsv
	Stdout, Stderr io.Writer
	Signals        <-chan os.Signal
	Zone           *time.Location // of every local time that a wait prints
}

const (
	logEvery  = 200 * time.Millisecond // between two checks of the log
	readLimit = 10 * time.Second       // for the first reading of an agent
)

// RunningError is the refusal of a second wait of an actor.
type RunningError struct {
	Actor string
	PID   int
}

func (e *RunningError) Error() string {
	return fmt.Sprintf("factory wait: a wait of %s already runs, as process %d. To stop it without moving its cursor: kill %d",
		e.Actor, e.PID, e.PID)
}

// LogError is the refusal of a log with a line that is not an event.
type LogError struct{ Err error }

func (e *LogError) Error() string { return e.Err.Error() }

// Stopped is the end of a wait that a signal stopped, with its exit status.
type Stopped int

func (s Stopped) Error() string { return fmt.Sprintf("stopped with status %d", int(s)) }

func stoppedBy(signal os.Signal) Stopped {
	if signal == syscall.SIGINT {
		return 130
	}
	return 143
}

type waiter struct {
	c        Config
	d        Deps
	statuses map[string]string // what Herdr said of each watched agent
	prompted map[int64]bool    // as read under the lock the last time

	events []board.Event // the log as read the last time
	state  *board.State
	seen   os.FileInfo
}

// Run waits until something concerns the actor, prints it and returns. It
// returns nil after a print, Stopped after a signal, and otherwise the refusal.
func Run(ctx context.Context, c Config, d Deps) error {
	w := &waiter{c: c, d: d, statuses: map[string]string{}}
	start := d.Now()
	limit := d.After(c.Limit)

	mark, err := w.begin()
	if err != nil {
		return err
	}
	defer mark.Release()

	if c.Role == Orchestrator || c.Role == Assistant {
		if err := w.readAgents(ctx); err != nil {
			return err
		}
	}

	var tick <-chan time.Time
	for {
		passed := !d.Now().Before(start.Add(c.Limit))
		if err := w.look(); err != nil {
			return err
		}
		cursor, err := d.Store.PeekCursor(c.Actor)
		if passed || err != nil || len(Fresh(For(w.events, c.Actor, c.Role), cursor, w.prompted)) > 0 {
			done, err := w.print(passed)
			if done || err != nil {
				return err
			}
		}
		if tick == nil {
			tick = d.After(logEvery)
		}
		select {
		case <-tick:
			tick = nil
		case <-limit:
			limit = nil
		case signal := <-d.Signals:
			return stoppedBy(signal)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// lock takes the lock of the actor, unless a signal comes first.
func (w *waiter) lock() (*cursors.Locked, error) {
	type answer struct {
		locked *cursors.Locked
		err    error
	}
	got := make(chan answer)
	gaveUp := make(chan struct{})
	go func() {
		locked, err := w.d.Store.Lock(w.c.Actor, 0, nil)
		select {
		case got <- answer{locked, err}:
		case <-gaveUp:
			if locked != nil {
				locked.Unlock()
			}
		}
	}()
	select {
	case a := <-got:
		return a.locked, a.err
	case signal := <-w.d.Signals:
		close(gaveUp)
		return nil, stoppedBy(signal)
	}
}

// begin marks the wait as running, under the lock of the actor, and refuses a
// second wait and a cursor that is wrong.
func (w *waiter) begin() (*cursors.Mark, error) {
	locked, err := w.lock()
	if err != nil {
		return nil, err
	}
	defer locked.Unlock()
	pid, running, err := locked.Running()
	if err != nil {
		return nil, err
	}
	if running {
		return nil, &RunningError{Actor: w.c.Actor, PID: pid}
	}
	mark, err := locked.MarkRunning()
	if err != nil {
		return nil, err
	}
	cursor, cursorErr := locked.Cursor()
	err = w.look()
	if err == nil {
		err = CheckCursor(w.c.Actor, cursor, cursorErr, w.events)
	}
	if err == nil {
		// No prompt is delivered to this actor while its wait runs, but by a
		// sender that could not take the lock: so the set is kept.
		w.prompted, err = locked.Prompted()
	}
	if err != nil {
		mark.Release()
		return nil, err
	}
	return mark, nil
}

// look reads and folds the log, when it changed since the last read.
func (w *waiter) look() error {
	info, err := os.Stat(filepath.Join(w.d.Log.Dir, "board", "events.jsonl"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if w.state != nil && sameFile(w.seen, info) {
		return nil
	}
	if err := w.read(); err != nil {
		return err
	}
	w.seen = info
	return nil
}

func sameFile(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (w *waiter) read() error {
	events, _, err := w.d.Log.Read()
	if err != nil {
		return &LogError{err}
	}
	state, err := board.Fold(events)
	if err != nil {
		return &LogError{err}
	}
	w.events, w.state = events, state
	return nil
}

// print shows what there is under the lock of the actor, and moves its cursor.
// It says false when there is nothing to show yet.
func (w *waiter) print(passed bool) (bool, error) {
	locked, err := w.lock()
	if err != nil {
		return false, err
	}
	defer locked.Unlock()
	cursor, cursorErr := locked.Cursor()
	if err := w.read(); err != nil {
		return false, err
	}
	if err := CheckCursor(w.c.Actor, cursor, cursorErr, w.events); err != nil {
		return false, err
	}
	if w.prompted, err = locked.Prompted(); err != nil {
		return false, err
	}
	found := Fresh(For(w.events, w.c.Actor, w.c.Role), cursor, w.prompted)
	if len(found) == 0 && !passed {
		return false, nil
	}

	var out bytes.Buffer
	if len(found) > 0 {
		Print(&out, found, cursor, LastSeq(w.events), w.d.Zone, w.d.Closing)
	} else {
		fmt.Fprintf(&out, "nothing new after %d s\n", int(w.c.Limit/time.Second))
	}
	if line := w.statusLine(); line != "" {
		fmt.Fprintln(&out, line)
	}
	if _, err := w.d.Stdout.Write(out.Bytes()); err != nil {
		return false, err
	}
	return true, locked.SetCursor(LastSeq(w.events))
}

// statusLine gives each watched agent with what Herdr said of it in this wait.
func (w *waiter) statusLine() string {
	if len(w.c.Watched) == 0 {
		return ""
	}
	parts := make([]string, 0, len(w.c.Watched))
	for _, name := range w.c.Watched {
		status := w.statuses[name]
		if status == "" {
			status = "not asked"
		}
		parts = append(parts, name+"="+status)
	}
	return "agents: " + strings.Join(parts, " ")
}

type answer struct {
	name  string
	agent herdr.Agent
	err   error
}

// notInstalled says that there is no herdr to run.
func notInstalled(err error) bool {
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist)
}

// readAgents reads each watched agent once, all at the same time.
func (w *waiter) readAgents(ctx context.Context) error {
	if len(w.c.Watched) == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan answer, len(w.c.Watched))
	for _, name := range w.c.Watched {
		go func(name string) {
			agent, err := w.d.Herdr.AgentGet(ctx, name)
			results <- answer{name, agent, err}
		}(name)
	}
	late := w.d.After(readLimit)
	got := map[string]answer{}
	var stopped error
	for left := len(w.c.Watched); left > 0; {
		select {
		case a := <-results:
			left--
			if ctx.Err() == nil {
				got[a.name] = a
			}
		case <-late: // no answer by now: the calls end with their context
			cancel()
		case signal := <-w.d.Signals:
			stopped = stoppedBy(signal)
			cancel()
		}
	}
	if stopped != nil {
		return stopped
	}
	for _, name := range w.c.Watched {
		a, answered := got[name]
		if !answered {
			continue
		}
		if a.err == nil {
			w.statuses[name] = a.agent.Status
		}
	}
	return nil
}
