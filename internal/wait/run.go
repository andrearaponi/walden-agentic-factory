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
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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
	probeEach = 10 * time.Second       // between two probes of the orchestrator's wait
	readLimit = 10 * time.Second       // for the first reading of an agent
	// A call that waits for an agent ends with its wait. Its own time limit,
	// past that of the wait, ends the child of a wait that was killed.
	afterTheWait = time.Minute
)

// every is the statuses of Herdr.
var every = []string{"idle", "working", "blocked", "done", "unknown"}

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

	watch    *Watch            // nil for an actor that watches no agent
	statuses map[string]string // what to print of each watched agent
	herdrSaw map[string]string // the status that Herdr last gave it
	stopped  map[string]bool   // the agents that this wait asks nothing more about
	answers  chan answer       // what the calls that wait for a change say
	calls    sync.WaitGroup

	// For the assistant: whether the orchestrator had a wait running at the
	// last probe, nil before one, and when to probe again.
	orchWaits *bool
	nextProbe time.Time

	prompted map[int64]bool // as read under the lock the last time
	events   []board.Event  // the log as read the last time
	state    *board.State
	seen     os.FileInfo
}

// Run waits until something concerns the actor, prints it and returns. It
// returns nil after a print, Stopped after a signal, and otherwise the refusal.
func Run(ctx context.Context, c Config, d Deps) error {
	w := &waiter{c: c, d: d, statuses: map[string]string{}, herdrSaw: map[string]string{}, stopped: map[string]bool{}, answers: make(chan answer)}
	start := d.Now()
	limit := d.After(c.Limit)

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
		w.calls.Wait()
	}()

	if c.Role == Orchestrator || c.Role == Assistant {
		w.readWatch()
		if err := w.readAgents(ctx); err != nil {
			return w.end(err)
		}
	}

	var (
		tick, deadline <-chan time.Time
		armed          time.Time // what deadline waits for
		following      bool
		ack            chan struct{}
	)
	for {
		now := d.Now()
		passed := !now.Before(start.Add(c.Limit))
		if err := w.look(); err != nil {
			return err
		}
		w.probe(now)
		due, next := w.due(now)
		cursor, err := d.Store.PeekCursor(c.Actor)
		if passed || len(due) > 0 || err != nil || len(Fresh(For(w.events, c.Actor, c.Role), cursor, w.prompted)) > 0 {
			done, err := w.print(passed)
			if done || err != nil {
				return w.end(err)
			}
		}
		if !following {
			following = true
			w.follow(ctx)
		}
		if !next.IsZero() && !next.Equal(armed) {
			armed, deadline = next, d.After(next.Sub(now))
		}
		if tick == nil {
			tick = d.After(logEvery)
		}
		if ack != nil {
			close(ack)
			ack = nil
		}
		select {
		case <-tick:
			tick = nil
		case <-deadline:
			deadline = nil
		case <-limit:
			limit = nil
		case a := <-w.answers:
			// Without a first reading, this is the first answer about it.
			w.take(a, w.herdrSaw[a.name] != "")
			ack = a.done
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
	var resumed int64
	for _, e := range w.events {
		if e.Type == "round.resume" {
			resumed = e.Seq
		}
	}
	w.watch.Log(w.state, resumed, now)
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
	due, _ := w.due(w.d.Now())
	if len(found) == 0 && len(due) == 0 && !passed {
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

// answer is what Herdr said of an agent, and when.
type answer struct {
	name  string
	agent herdr.Agent
	err   error
	at    time.Time
	done  chan struct{} // closed by Run after handling this answer and arming deadlines
}

// notInstalled says that there is no herdr to run.
func notInstalled(err error) bool {
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist)
}

// take gives the watch an answer. inWait says that this wait had one before
// about the same agent.
func (w *waiter) take(a answer, inWait bool) {
	if a.name == w.c.Orchestrator { // what the last probe found is old now
		w.orchWaits, w.nextProbe = nil, time.Time{}
	}
	o := Obs{Agent: a.name, Status: a.agent.Status, Change: a.agent.Change}
	switch {
	case errors.Is(a.err, herdr.ErrNotFound):
		// Herdr answers this at once: asking again would run it back to back.
		w.stopped[a.name] = true
		o = Obs{Agent: a.name, Status: statusGone}
	case a.err != nil:
		w.stopped[a.name] = true
		w.watch.Lose(a.name)
		w.warn("Herdr failed for %s, so this wait asks nothing more about it: %v", a.name, a.err)
		return
	case a.agent.PaneID != w.d.Panes[a.name]:
		o.Status, o.Place = statusGone, a.agent.PaneID
	}
	w.statuses[a.name], w.herdrSaw[a.name] = o.Status, a.agent.Status
	w.watch.Observe(o, inWait, a.at)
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
			results <- answer{name: name, agent: agent, err: err, at: w.d.Now()}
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
	var missing error
	for _, name := range w.c.Watched {
		a, answered := got[name]
		switch {
		case !answered:
		case notInstalled(a.err):
			missing = a.err
		default:
			w.take(a, false)
		}
	}
	if missing != nil {
		for _, name := range w.c.Watched {
			w.stopped[name] = true
		}
		w.warn("Herdr is not installed, so this wait does not watch %s: %v", strings.Join(w.c.Watched, ", "), missing)
	}
	return nil
}

// follow waits for the changes of each agent that is still asked about.
func (w *waiter) follow(ctx context.Context) {
	for _, name := range w.c.Watched {
		if w.stopped[name] {
			continue
		}
		w.calls.Add(1)
		go func(name, pane, last string) {
			defer w.calls.Done()
			w.changes(ctx, name, pane, last)
		}(name, w.d.Panes[name], w.herdrSaw[name])
	}
}

// changes calls Herdr to wait for each next status of an agent, and sends the
// answers to the loop, until the wait ends or the agent cannot be asked about.
func (w *waiter) changes(ctx context.Context, name, pane, last string) {
	for {
		var until []string
		for _, status := range every {
			if status != last {
				until = append(until, status)
			}
		}
		agent, err := w.d.Herdr.AgentWait(ctx, name, until, w.c.Limit+afterTheWait)
		if ctx.Err() != nil || errors.Is(err, herdr.ErrTimeout) {
			return
		}
		if err != nil && !errors.Is(err, herdr.ErrNotFound) {
			// One more call tells a gone agent from a Herdr that fails.
			got, again := w.d.Herdr.AgentGet(ctx, name)
			switch {
			case errors.Is(again, herdr.ErrNotFound):
				err = again
			case again == nil && got.PaneID != pane:
				agent, err = got, nil
			}
			if ctx.Err() != nil {
				return
			}
		}
		var done chan struct{}
		if err == nil {
			done = make(chan struct{})
		}
		select {
		case w.answers <- answer{name: name, agent: agent, err: err, at: w.d.Now(), done: done}:
		case <-ctx.Done():
			return
		}
		if err != nil {
			return
		}
		select {
		case <-done:
			if ctx.Err() != nil {
				return
			}
		case <-ctx.Done():
			return
		}
		last = agent.Status
	}
}
