package wait

// The loop of a wait. It holds no rule of its own: For says which events are
// for the actor, Watch what to report, and the cursor files serialize what a
// wait shows.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/watch"
)

// Deps is what a wait gets from outside.
type Deps struct {
	Now            func() time.Time
	After          func(time.Duration) <-chan time.Time
	Herdr          herdr.Client
	Register       *round.Register
	Store          *cursors.Store
	Log            *eventlog.Log
	Closing        func(board.Event) string // the closing line of a review round
	Stdout, Stderr io.Writer
	Signals        <-chan os.Signal
	Zone           *time.Location // of every local time that a wait prints
}

const (
	logEvery  = 200 * time.Millisecond // between two checks of the log
	probeEach = 10 * time.Second       // between two probes of the orchestrator's wait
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
	c Config
	d Deps

	feed     *herdr.Feed
	watch    *Watch            // nil for an actor that watches no agent
	statuses map[string]string // what to print of each watched agent
	stopped  map[string]bool   // the agents that this wait asks nothing more about

	// For the assistant: whether the orchestrator had a wait running at the
	// last probe, nil before one, and when to probe again.
	orchWaits *bool
	nextProbe time.Time

	prompted map[int64]bool // as read under the lock the last time
	events   []board.Event  // the log as read the last time
	state    *board.State
	log      eventlog.Poller
	resumed  int64
	empty    bool // no candidates for this revision and cursor
	emptyAt  int64
}

// Run waits until something concerns the actor, prints it and returns. It
// returns nil after a print, Stopped after a signal, and otherwise the refusal.
func Run(ctx context.Context, c Config, d Deps) error {
	w := &waiter{c: c, d: d, statuses: map[string]string{}, stopped: map[string]bool{}}
	start := d.Now()
	limit := d.After(c.Limit)

	w.log.Dir = d.Log.Dir
	defer w.log.Close()
	mark, err := w.begin()
	if err != nil {
		return err
	}
	defer mark.Release()

	// Every end of a wait goes through this: the calls to Herdr are cancelled,
	// and their processes are gone before the mark is released.
	ctx, cancel := context.WithCancel(ctx)
	defer func() {
		cancel()
		if w.feed != nil {
			w.feed.Close()
		}
	}()

	if c.Role == Orchestrator || c.Role == Assistant {
		w.readWatch()
		if len(c.Watched) > 0 && d.Register != nil {
			w.feed = herdr.Follow(ctx, herdr.Default(d.Herdr), d.Register, d.Now, d.After)
		}
	}

	var (
		tick, deadline <-chan time.Time
		armed          time.Time // what deadline waits for
	)
	for {
		now := d.Now()
		passed := !now.Before(start.Add(c.Limit))
		if err := w.look(false); err != nil {
			return err
		}
		w.probe(now)
		due, next := w.due(now)
		cursor, err := d.Store.PeekCursor(c.Actor)
		if passed || len(due) > 0 || err != nil || w.hasCandidates(cursor) {
			done, err := w.print(passed)
			if done || err != nil {
				return w.end(err)
			}
		}
		if !next.IsZero() && !next.Equal(armed) {
			armed, deadline = next, d.After(next.Sub(now))
		}
		if tick == nil {
			tick = d.After(logEvery)
		}
		select {
		case <-tick:
			tick = nil
		case <-deadline:
			deadline = nil
		case <-limit:
			limit = nil
		case u, ok := <-w.feed.Updates():
			w.update(u, ok)
			tick = nil // The board is rechecked after every update, including heartbeats.
		case signal := <-d.Signals:
			return w.end(stoppedBy(signal))
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// end keeps the watch state of a wait that a signal stopped. A print keeps its
// own, and a refusal keeps nothing.
func (w *waiter) end(err error) error {
	var stopped Stopped
	if errors.As(err, &stopped) {
		w.writeWatch()
	}
	return err
}

func (w *waiter) warn(format string, a ...any) {
	fmt.Fprintf(w.d.Stderr, "factory: warning: "+format+"\n", a...)
}

func (w *waiter) readWatch() {
	content, err := w.d.Store.ReadWatch(w.c.Actor)
	if err == nil {
		w.watch, err = ReadWatch(content)
	}
	if err != nil {
		w.watch = NewWatch()
		w.warn("state/cursors/%s.watch cannot be read, so this wait starts from an empty watch state: %v", w.c.Actor, err)
	}
	// A mark of a launch that is no longer registered has nothing to stop.
	for name, launch := range w.watch.Kept {
		if w.d.Register != nil && w.d.Register.Members[name].ID != launch {
			delete(w.watch.Kept, name)
		}
	}
}

func (w *waiter) writeWatch() {
	if w.watch == nil {
		return
	}
	content, err := json.Marshal(w.watch)
	if err == nil {
		err = w.d.Store.WriteWatch(w.c.Actor, content)
	}
	if err != nil {
		w.warn("the watch state is not kept: %v", err)
	}
}

// due is the reports due now, and the time of the next one.
func (w *waiter) due(now time.Time) ([]Report, time.Time) {
	if w.watch == nil {
		return nil, time.Time{}
	}
	if w.feed != nil {
		if err := w.feed.Err(); err != nil {
			w.suspend(err)
		}
	}
	w.watch.Log(w.state, w.resumed, now)
	return w.watch.Due(w.state, w.c, w.orchWaits, now)
}

// probe looks, for the assistant, whether the orchestrator has a wait running.
// A busy lock skips this probe: the assistant's wait never waits for it.
func (w *waiter) probe(now time.Time) {
	if w.c.Role != Assistant || w.c.Orchestrator == "" || now.Before(w.nextProbe) {
		return
	}
	w.nextProbe = now.Add(probeEach)
	locked, err := w.d.Store.Lock(w.c.Orchestrator, -1, nil)
	if err != nil {
		return
	}
	defer locked.Unlock()
	if _, running, err := locked.Running(); err == nil {
		w.orchWaits = &running
	}
}

// lock takes the lock of the actor, unless a signal comes first.
func (w *waiter) lock() (*cursors.Locked, error) {
	type taken struct {
		locked *cursors.Locked
		err    error
	}
	got := make(chan taken)
	gaveUp := make(chan struct{})
	go func() {
		locked, err := w.d.Store.Lock(w.c.Actor, 0, nil)
		select {
		case got <- taken{locked, err}:
		case <-gaveUp:
			if locked != nil {
				locked.Unlock()
			}
		}
	}()
	select {
	case t := <-got:
		return t.locked, t.err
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
	err = w.look(false)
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

func (w *waiter) look(force bool) error {
	snap, changed, err := w.log.Poll(force)
	if err != nil {
		return &LogError{err}
	}
	if changed {
		w.events, w.state, w.empty = snap.Events, snap.State, false
		if w.c.Role == Assistant || w.c.Role == Orchestrator {
			w.resumed = watch.LastResumeSeq(w.events)
		}
	}
	return nil
}

// A concurrent prompt can only remove candidates. A positive result always
// goes through print, which rechecks all three inputs under the actor lock.
func (w *waiter) hasCandidates(cursor int64) bool {
	if !w.empty || w.emptyAt != cursor {
		w.empty = len(Fresh(For(w.events, w.c.Actor, w.c.Role), cursor, w.prompted)) == 0
		w.emptyAt = cursor
	}
	return !w.empty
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
	if err := w.look(true); err != nil {
		return false, err
	}
	if err := CheckCursor(w.c.Actor, cursor, cursorErr, w.events); err != nil {
		return false, err
	}
	if w.prompted, err = locked.Prompted(); err != nil {
		return false, err
	}
	found := Fresh(For(w.events, w.c.Actor, w.c.Role), cursor, w.prompted)
	due, _ := w.due(w.d.Now())
	if len(found) == 0 && len(due) == 0 && !passed {
		w.empty, w.emptyAt = true, cursor
		return false, nil
	}

	var out bytes.Buffer
	if len(found) > 0 {
		Print(&out, found, cursor, LastSeq(w.events), w.d.Zone, w.d.Closing)
	}
	for _, r := range due {
		fmt.Fprintln(&out, ReportLine(r, w.d.Zone))
	}
	if len(found) == 0 && len(due) == 0 {
		fmt.Fprintf(&out, "nothing new after %d s\n", int(w.c.Limit/time.Second))
	}
	if line := w.statusLine(); line != "" {
		fmt.Fprintln(&out, line)
	}
	if _, err := w.d.Stdout.Write(out.Bytes()); err != nil {
		return false, err
	}
	if err := locked.SetCursor(LastSeq(w.events)); err != nil {
		return false, err
	}
	if w.watch != nil {
		w.watch.Made(due)
		w.writeWatch()
	}
	return true, nil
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

// Process one update per iteration so that even a busy connector cannot
// starve the board, a signal or a deadline. There is no next poll to schedule.
func (w *waiter) update(u herdr.Update, ok bool) {
	changed, err := w.feed.Apply(u, ok, w.d.Register)
	if err != nil {
		w.suspend(err)
		return
	}
	if !changed {
		return
	}
	view, err := w.feed.View(w.d.Register)
	if err != nil {
		w.suspend(err)
		return
	}
	for _, name := range w.c.Watched {
		word, valid := w.observe(name, view)
		if !valid && !w.stopped[name] {
			w.stopped[name] = true
			w.warn("Herdr Core: cannot verify %s; suspending its watch", name)
		}
		if name == w.c.Orchestrator && word != w.statuses[name] {
			w.orchWaits, w.nextProbe = nil, time.Time{}
		}
		w.statuses[name] = word
	}
}

// observe takes one worker of a view into the watch. It returns what to print
// of the worker, and false for one that cannot be verified.
func (w *waiter) observe(name string, view herdr.Projection) (string, bool) {
	m, c := view.Member(name), view.Condition(name)
	switch c.State {
	case herdr.Kept:
		// A wait watches ready launches only, so the step is that of a ready one.
		detail := herdr.Cause(name, m.Address, c) + ". " + herdr.NextStep(name, c, true)
		// The assistant is warned once about a worker and goes on. A kept
		// orchestrator is a report, which ends the wait.
		if w.watch.Keep(name, m.LaunchID, detail) && w.c.Role == Assistant && name != w.c.Orchestrator {
			w.warn("Herdr Core: %s is kept: %s", name, detail)
			w.watch.Told(name)
		}
		return ReportKept, true
	case herdr.Lost, herdr.Replaced:
		// The registered program has ended, as after an exit.
		m.Presence = herdr.Absent
	}
	return w.watch.ObserveMember(name, m)
}

func (w *waiter) suspend(err error) {
	w.feed.Close()
	w.feed = nil
	w.warn("Herdr Core watch stopped for %s: %v", strings.Join(w.c.Watched, ", "), err)
	for _, name := range w.c.Watched {
		w.watch.Lose(name)
		delete(w.statuses, name)
	}
}
