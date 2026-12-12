package wait

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

const (
	testOrch = "wf-orchestrator"
	testSpec = "wf-spec"
	paneSpec = "w1:p2"
)

type hookHerdr struct {
	*herdrtest.Fake
	mu          sync.Mutex
	waitCalls   map[string]int
	onAgentWait func(callNum int, name string, until []string)
}

func newHookHerdr(f *herdrtest.Fake, onAgentWait func(callNum int, name string, until []string)) *hookHerdr {
	return &hookHerdr{Fake: f, waitCalls: map[string]int{}, onAgentWait: onAgentWait}
}

func (h *hookHerdr) AgentWait(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
	h.mu.Lock()
	h.waitCalls[name]++
	n := h.waitCalls[name]
	h.mu.Unlock()
	if h.onAgentWait != nil {
		h.onAgentWait(n, name, until)
	}
	return h.Fake.AgentWait(ctx, name, until, timeout)
}

type runFixture struct {
	dir     string
	log     *eventlog.Log
	store   *cursors.Store
	clock   *clocktest.Clock
	fake    *herdrtest.Fake
	signals chan os.Signal
	stdout  bytes.Buffer
	stderr  bytes.Buffer
	tickCh  chan struct{}
	afterFn func(time.Duration)
}

// newRunFixture prepares a factory folder with item A's design step assigned to
// wf-spec at 19:41Z and the orchestrator's cursor already past the setup events.
func newRunFixture(t *testing.T, start time.Time) *runFixture {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"board", "state"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	assignedAt := time.Date(2026, 12, 7, 19, 41, 0, 0, time.UTC)
	log := &eventlog.Log{
		Dir:     dir,
		Round:   "test",
		Version: "0.7.0",
		Now:     func() time.Time { return assignedAt },
	}
	itemA := "A"
	if _, err := log.Append(board.Event{
		Type:  "item.added",
		Actor: testOrch,
		Item:  &itemA,
		Data:  json.RawMessage(`{"title":"Item A","kind":"feature","feature":"feat-a","worktrees":[{"repo":"repo","path":"wt/repo/feat-a","branch":"feat-a","base":"origin/main"}],"source":"test"}`),
	}, nil); err != nil {
		t.Fatal(err)
	}
	ev, err := log.Append(board.Event{
		Type:  "item.assigned",
		Actor: testOrch,
		Item:  &itemA,
		Data:  json.RawMessage(`{"to":"wf-spec","step":"design"}`),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	store := &cursors.Store{Dir: filepath.Join(dir, "state", "cursors")}
	locked, err := store.Lock(testOrch, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := locked.SetCursor(ev.Seq); err != nil {
		locked.Unlock()
		t.Fatal(err)
	}
	locked.Unlock()

	return &runFixture{
		dir:     dir,
		log:     log,
		store:   store,
		clock:   clocktest.New(start),
		fake:    &herdrtest.Fake{},
		signals: make(chan os.Signal, 2),
		tickCh:  make(chan struct{}, 64),
	}
}

func (f *runFixture) config() Config {
	return Config{
		Actor:        testOrch,
		Role:         Orchestrator,
		Watched:      []string{testSpec},
		Orchestrator: testOrch,
		Limit:        time.Hour,        // clock-bound
		Stall:        20 * time.Minute, // clock-bound
	}
}

func (f *runFixture) deps(h herdr.Client) Deps {
	if h == nil {
		h = f.fake
	}
	return Deps{
		Now: f.clock.Now,
		After: func(d time.Duration) <-chan time.Time {
			ch := f.clock.After(d)
			if f.afterFn != nil {
				f.afterFn(d)
			}
			if d == logEvery {
				select {
				case f.tickCh <- struct{}{}:
				default:
				}
			}
			return ch
		},
		Herdr:   h,
		Store:   f.store,
		Log:     f.log,
		Closing: func(board.Event) string { return "" },
		Panes:   map[string]string{testSpec: paneSpec},
		Stdout:  &f.stdout,
		Stderr:  &f.stderr,
		Signals: f.signals,
		Zone:    time.UTC,
	}
}

func waitTickCount(t *testing.T, clock *clocktest.Clock, tickCh <-chan struct{}, want int) {
	t.Helper()
	limit := time.After(5 * time.Second) // clock-bound
	for clock.Count(logEvery) < want {
		select {
		case <-tickCh:
		case <-limit:
			t.Fatalf("timed out waiting for tick count %d (got %d)", want, clock.Count(logEvery))
		}
	}
}

func waitResult(t *testing.T, errCh <-chan error) error {
	t.Helper()
	select {
	case err := <-errCh:
		return err
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("wait.Run did not return within 5s")
		return nil
	}
}

func countAgentWaits(fake *herdrtest.Fake, name string) int {
	n := 0
	for _, c := range fake.About(name) {
		if c.Method == "agent wait" {
			n++
		}
	}
	return n
}

func assertNoGoroutineLeak(t *testing.T, base int) {
	t.Helper()
	limit := time.After(5 * time.Second) // clock-bound
	for runtime.NumGoroutine() > base {
		select {
		case <-limit:
			t.Fatalf("goroutine leak: have %d goroutines, want <= %d", runtime.NumGoroutine(), base)
		default:
			runtime.Gosched()
		}
	}
}

func TestWait_R4_AC1_NoSpuriousWaitAfterBlocked(t *testing.T) {
	t.Run("blocked", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		f := newRunFixture(t, at(20, 50))
		f.fake.Set(testSpec, "working", 300, paneSpec)

		errCh := make(chan error, 1)
		go func() { errCh <- Run(ctx, f.config(), f.deps(nil)) }()

		if !f.fake.Waiting(testSpec) {
			t.Fatal("wf-spec did not enter AgentWait")
		}
		f.fake.Set(testSpec, "blocked", 301, paneSpec)

		if err := waitResult(t, errCh); err != nil {
			t.Fatalf("Run error = %v, want nil", err)
		}
		if got := f.stdout.String(); !strings.Contains(got, "agent wf-spec: blocked\n") {
			t.Errorf("stdout = %q, want blocked report", got)
		}
		if got := countAgentWaits(f.fake, testSpec); got != 1 {
			t.Errorf("agent wait calls for %s = %d, want 1 (calls: %+v)", testSpec, got, f.fake.About(testSpec))
		}
	})

	t.Run("moved_pane_gone", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		f := newRunFixture(t, at(20, 50))
		f.fake.Set(testSpec, "working", 300, paneSpec)

		errCh := make(chan error, 1)
		go func() { errCh <- Run(ctx, f.config(), f.deps(nil)) }()

		if !f.fake.Waiting(testSpec) {
			t.Fatal("wf-spec did not enter AgentWait")
		}
		f.fake.Set(testSpec, "idle", 301, "w1:p99")

		if err := waitResult(t, errCh); err != nil {
			t.Fatalf("Run error = %v, want nil", err)
		}
		if got := f.stdout.String(); !strings.Contains(got, "agent wf-spec: gone\n") {
			t.Errorf("stdout = %q, want gone report", got)
		}
		if got := countAgentWaits(f.fake, testSpec); got != 1 {
			t.Errorf("agent wait calls for %s = %d, want 1 (calls: %+v)", testSpec, got, f.fake.About(testSpec))
		}
	})
}

func TestWait_R4_AC15_HandshakeBeforeNextAgentWait(t *testing.T) {
	const wantReport = "agent wf-spec: free for 20 min, holds A design since 19:41\n"

	t.Run("deadline_before_tick_at_startup", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		f := newRunFixture(t, at(20, 50))
		f.fake.Set(testSpec, "idle", 300, paneSpec)

		errCh := make(chan error, 1)
		go func() { errCh <- Run(ctx, f.config(), f.deps(nil)) }()

		if !f.fake.Waiting(testSpec) {
			t.Fatal("wf-spec did not enter AgentWait")
		}
		waitTickCount(t, f.clock, f.tickCh, 1)

		asked := f.clock.Asked()
		wantPrefix := []time.Duration{
			time.Hour,        // clock-bound
			10 * time.Second, // clock-bound
			20 * time.Minute, // clock-bound
			logEvery,
		}
		if len(asked) < len(wantPrefix) || !reflect.DeepEqual(asked[:len(wantPrefix)], wantPrefix) {
			t.Fatalf("clock.Asked() = %v, want prefix %v (deadline 20m before tick 200ms)", asked, wantPrefix)
		}

		f.clock.Advance(20 * time.Minute) // clock-bound
		if err := waitResult(t, errCh); err != nil {
			t.Fatalf("Run error = %v, want nil", err)
		}
		if got := f.stdout.String(); !strings.Contains(got, wantReport) {
			t.Errorf("stdout = %q, want %q", got, wantReport)
		}
	})

	t.Run("R4_AC15_idle_to_done", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		f := newRunFixture(t, at(20, 50))
		f.fake.Set(testSpec, "idle", 300, paneSpec)
		enteredCall2 := make(chan int, 1)
		h := newHookHerdr(f.fake, func(callNum int, name string, _ []string) {
			if name == testSpec && callNum == 2 {
				enteredCall2 <- f.clock.Count(20 * time.Minute) // clock-bound
			}
		})

		errCh := make(chan error, 1)
		go func() { errCh <- Run(ctx, f.config(), f.deps(h)) }()

		if !f.fake.Waiting(testSpec) {
			t.Fatal("wf-spec did not enter AgentWait #1")
		}
		waitTickCount(t, f.clock, f.tickCh, 1)

		// Advance 10 min to 21:00 so idle -> done shifts the stall deadline from 21:10 to 21:20.
		f.clock.Advance(10 * time.Minute) // clock-bound
		waitTickCount(t, f.clock, f.tickCh, 2)

		f.fake.Set(testSpec, "done", 302, paneSpec)

		var after20mAtCall2 int
		select {
		case after20mAtCall2 = <-enteredCall2:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("wf-spec did not enter AgentWait #2")
		}
		if after20mAtCall2 != 2 {
			t.Fatalf("at entry to AgentWait #2: Deps.After(20m) count = %d, want 2 (asked: %v)", after20mAtCall2, f.clock.Asked())
		}

		// Advancing immediately on entry to AgentWait #2 fires the stall report at 21:20, not before.
		beforeTick := f.clock.Count(logEvery)
		f.clock.Advance(20*time.Minute - logEvery) // clock-bound
		waitTickCount(t, f.clock, f.tickCh, beforeTick+1)
		select {
		case err := <-errCh:
			t.Fatalf("wait returned early at %v: err=%v stdout=%q", f.clock.Now(), err, f.stdout.String())
		default:
		}
		f.clock.Advance(logEvery)
		if err := waitResult(t, errCh); err != nil {
			t.Fatalf("Run error = %v, want nil", err)
		}
		if !f.clock.Now().Equal(at(21, 20)) {
			t.Errorf("report time = %v, want 21:20", f.clock.Now())
		}
		if got := f.stdout.String(); !strings.Contains(got, wantReport) {
			t.Errorf("stdout = %q, want %q", got, wantReport)
		}
	})

	for _, tc := range []struct {
		name   string
		status string
	}{
		{name: "R4_AC5_working_to_idle", status: "working"},
		{name: "R4_AC11_unknown_to_idle", status: "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			f := newRunFixture(t, at(20, 50))
			f.fake.Set(testSpec, tc.status, 300, paneSpec)
			enteredCall2 := make(chan int, 1)
			h := newHookHerdr(f.fake, func(callNum int, name string, _ []string) {
				if name == testSpec && callNum == 2 {
					enteredCall2 <- f.clock.Count(20 * time.Minute) // clock-bound
				}
			})

			errCh := make(chan error, 1)
			go func() { errCh <- Run(ctx, f.config(), f.deps(h)) }()

			if !f.fake.Waiting(testSpec) {
				t.Fatal("wf-spec did not enter AgentWait #1")
			}
			waitTickCount(t, f.clock, f.tickCh, 1)

			f.fake.Set(testSpec, "idle", 301, paneSpec)

			var after20mAtCall2 int
			select {
			case after20mAtCall2 = <-enteredCall2:
			case <-time.After(5 * time.Second): // clock-bound
				t.Fatal("wf-spec did not enter AgentWait #2")
			}
			if after20mAtCall2 != 1 {
				t.Fatalf("at entry to AgentWait #2: Deps.After(20m) count = %d, want 1 (asked: %v)", after20mAtCall2, f.clock.Asked())
			}

			beforeTick := f.clock.Count(logEvery)
			f.clock.Advance(20*time.Minute - logEvery) // clock-bound
			waitTickCount(t, f.clock, f.tickCh, beforeTick+1)
			select {
			case err := <-errCh:
				t.Fatalf("wait returned early at %v: err=%v stdout=%q", f.clock.Now(), err, f.stdout.String())
			default:
			}
			f.clock.Advance(logEvery)
			if err := waitResult(t, errCh); err != nil {
				t.Fatalf("Run error = %v, want nil", err)
			}
			if !f.clock.Now().Equal(at(21, 10)) {
				t.Errorf("report time = %v, want 21:10", f.clock.Now())
			}
			if got := f.stdout.String(); !strings.Contains(got, wantReport) {
				t.Errorf("stdout = %q, want %q", got, wantReport)
			}
		})
	}

	t.Run("R4_AC14_no_first_answer", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		f := newRunFixture(t, at(20, 53))
		f.fake.Set(testSpec, "idle", 305, paneSpec)
		f.fake.Hang(testSpec)
		readLimitArmed := make(chan struct{}, 1)
		f.afterFn = func(d time.Duration) {
			if d == readLimit {
				select {
				case readLimitArmed <- struct{}{}:
				default:
				}
			}
		}
		enteredCall2 := make(chan int, 1)
		h := newHookHerdr(f.fake, func(callNum int, name string, _ []string) {
			if name == testSpec && callNum == 2 {
				enteredCall2 <- f.clock.Count(20 * time.Minute) // clock-bound
			}
		})

		errCh := make(chan error, 1)
		go func() { errCh <- Run(ctx, f.config(), f.deps(h)) }()

		select {
		case <-readLimitArmed:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("readAgents did not arm 10s readLimit")
		}
		f.clock.Advance(10 * time.Second) // clock-bound

		var after20mAtCall2 int
		select {
		case after20mAtCall2 = <-enteredCall2:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("wf-spec did not enter AgentWait #2")
		}
		if after20mAtCall2 != 1 {
			t.Fatalf("at entry to AgentWait #2: Deps.After(20m) count = %d, want 1 (asked: %v)", after20mAtCall2, f.clock.Asked())
		}

		beforeTick := f.clock.Count(logEvery)
		f.clock.Advance(20*time.Minute - logEvery) // clock-bound
		waitTickCount(t, f.clock, f.tickCh, beforeTick+1)
		select {
		case err := <-errCh:
			t.Fatalf("wait returned early at %v: err=%v stdout=%q", f.clock.Now(), err, f.stdout.String())
		default:
		}
		f.clock.Advance(logEvery)
		if err := waitResult(t, errCh); err != nil {
			t.Fatalf("Run error = %v, want nil", err)
		}
		wantAt := at(21, 13).Add(10 * time.Second) // clock-bound
		if !f.clock.Now().Equal(wantAt) {
			t.Errorf("report time = %v, want %v", f.clock.Now(), wantAt)
		}
		if got := f.stdout.String(); !strings.Contains(got, wantReport) {
			t.Errorf("stdout = %q, want %q", got, wantReport)
		}
	})
}

func TestWait_R6_AC1_HandshakeCancelNoDeadlock(t *testing.T) {
	t.Run("log_error_before_ack", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		base := runtime.NumGoroutine()
		f := newRunFixture(t, at(20, 50))
		f.fake.Set(testSpec, "working", 300, paneSpec)

		errCh := make(chan error, 1)
		go func() { errCh <- Run(ctx, f.config(), f.deps(nil)) }()

		if !f.fake.Waiting(testSpec) {
			t.Fatal("wf-spec did not enter AgentWait #1")
		}
		waitTickCount(t, f.clock, f.tickCh, 1)

		// Corrupt board/events.jsonl before a non-terminal status change so w.look() fails before close(ack).
		logPath := filepath.Join(f.dir, "board", "events.jsonl")
		file, err := os.OpenFile(logPath, os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.WriteString("not-valid-json\n"); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}

		f.fake.Set(testSpec, "idle", 301, paneSpec)

		err = waitResult(t, errCh)
		var logErr *LogError
		if !errors.As(err, &logErr) {
			t.Fatalf("Run error = %T (%v), want *LogError", err, err)
		}
		if got := countAgentWaits(f.fake, testSpec); got != 1 {
			t.Errorf("agent wait calls for %s = %d, want 1", testSpec, got)
		}
		assertNoGoroutineLeak(t, base)
	})

	t.Run("sigterm_in_print_lock_before_ack", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		base := runtime.NumGoroutine()
		f := newRunFixture(t, at(20, 50))
		f.fake.Set(testSpec, "working", 300, paneSpec)

		beforeLock := make(chan string, 4)
		afterLock := make(chan string, 4)
		f.store.BeforeLock = func(actor string) { beforeLock <- actor }
		f.store.AfterLock = func(actor string) { afterLock <- actor }

		errCh := make(chan error, 1)
		go func() { errCh <- Run(ctx, f.config(), f.deps(nil)) }()

		if !f.fake.Waiting(testSpec) {
			t.Fatal("wf-spec did not enter AgentWait #1")
		}
		waitTickCount(t, f.clock, f.tickCh, 1)
		// Drain the AfterLock from begin().
		select {
		case <-afterLock:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("begin() did not fire AfterLock")
		}

		// Hold wf-orchestrator.lock so w.print() -> w.lock() blocks before close(ack).
		lockFile, err := os.OpenFile(f.store.LockFile(testOrch), os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
			lockFile.Close()
			t.Fatal(err)
		}
		released := false
		release := func() {
			if !released {
				released = true
				lockFile.Close()
			}
		}
		defer release()

		// Trigger a due blocked report while the lock is held.
		f.fake.Set(testSpec, "blocked", 301, paneSpec)
		select {
		case <-beforeLock:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("w.print() did not reach Store.BeforeLock")
		}

		f.signals <- syscall.SIGTERM

		err = waitResult(t, errCh)
		if err != Stopped(143) {
			t.Fatalf("Run error = %v, want Stopped(143)", err)
		}
		if got := countAgentWaits(f.fake, testSpec); got != 1 {
			t.Errorf("agent wait calls for %s = %d, want 1", testSpec, got)
		}

		// Release the held lock so w.lock()'s abandoned goroutine unlocks and exits cleanly.
		release()
		select {
		case <-afterLock:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("abandoned w.lock() goroutine did not exit after lock release")
		}
		assertNoGoroutineLeak(t, base)
	})

	t.Run("ctx_cancel_in_after20m_before_ack", func(t *testing.T) {
		base := runtime.NumGoroutine()
		f := newRunFixture(t, at(20, 50))
		f.fake.Set(testSpec, "working", 300, paneSpec)

		ctx, cancel := context.WithCancel(context.Background())
		f.afterFn = func(d time.Duration) {
			if d == 20*time.Minute { // clock-bound
				cancel()
			}
		}

		errCh := make(chan error, 1)
		go func() { errCh <- Run(ctx, f.config(), f.deps(nil)) }()

		if !f.fake.Waiting(testSpec) {
			cancel()
			t.Fatal("wf-spec did not enter AgentWait #1")
		}
		waitTickCount(t, f.clock, f.tickCh, 1)

		f.fake.Set(testSpec, "idle", 301, paneSpec)

		err := waitResult(t, errCh)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v, want context.Canceled", err)
		}
		if got := countAgentWaits(f.fake, testSpec); got != 1 {
			t.Fatalf("agent wait calls for %s = %d, want 1 (spurious AgentWait #2)", testSpec, got)
		}
		assertNoGoroutineLeak(t, base)
	})

	t.Run("both_done_and_ctx_ready_before_select", func(t *testing.T) {
		// Pin GOMAXPROCS(1) so cancel() and close(a.done) both complete before
		// changes() enters select on done / ctx.Done(), ensuring both cases are
		// simultaneously ready and killing any omission of the ctx.Err() guard
		// on case <-done:.
		prev := runtime.GOMAXPROCS(1)
		defer runtime.GOMAXPROCS(prev)
		base := runtime.NumGoroutine()

		for i := 0; i < 50; i++ {
			clock := clocktest.New(at(20, 50))
			fake := &herdrtest.Fake{}
			fake.Set(testSpec, "idle", 301, paneSpec)

			w := &waiter{
				c:       Config{Limit: time.Hour}, // clock-bound
				d:       Deps{Now: clock.Now, Herdr: fake},
				answers: make(chan answer),
			}
			ctx, cancel := context.WithCancel(context.Background())
			exited := make(chan struct{})
			go func() {
				defer close(exited)
				w.changes(ctx, testSpec, paneSpec, "working")
			}()

			// Let changes() run AgentWait #1 and block sending on w.answers,
			// then receive a and close both ctx and a.done before yielding.
			runtime.Gosched()
			var a answer
			select {
			case a = <-w.answers:
			case <-time.After(5 * time.Second): // clock-bound
				cancel()
				t.Fatalf("iter %d: changes() did not send answer", i)
			}
			if a.done == nil {
				cancel()
				t.Fatalf("iter %d: answer.done is nil", i)
			}
			cancel()
			close(a.done)

			select {
			case <-exited:
			case <-time.After(5 * time.Second): // clock-bound
				t.Fatalf("iter %d: changes() did not exit", i)
			}
			if got := countAgentWaits(fake, testSpec); got != 1 {
				t.Fatalf("iter %d: agent wait calls for %s = %d, want 1 (missing ctx.Err() guard on case <-done)", i, testSpec, got)
			}
		}
		assertNoGoroutineLeak(t, base)
	})
}
