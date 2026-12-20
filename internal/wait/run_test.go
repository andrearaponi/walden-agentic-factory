package wait

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

const (
	testOrch = "wf-orchestrator"
	testSpec = "wf-spec"
)

type runFixture struct {
	dir     string
	log     *eventlog.Log
	store   *cursors.Store
	clock   *clocktest.Clock
	team    *herdrtest.Team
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

	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte("wf-spec\tspec\tpi\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return &runFixture{
		dir:     dir,
		log:     log,
		store:   store,
		clock:   clocktest.New(start),
		team:    herdrtest.RegisterTeam(t, dir, nil),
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

func (f *runFixture) deps() Deps {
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
		Herdr:    f.team.Core,
		Store:    f.store,
		Log:      f.log,
		Closing:  func(board.Event) string { return "" },
		Register: f.team.Register,
		Stdout:   &f.stdout,
		Stderr:   &f.stderr,
		Signals:  f.signals,
		Zone:     time.UTC,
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
	for _, status := range []string{"blocked", "error", "gone"} {
		f := newRunFixture(t, at(20, 0))
		rec := f.team.Records[testSpec]
		rec.Status = status
		if status == "gone" {
			rec.State = "finished"
		}
		f.team.Core.Set(rec)
		if err := Run(context.Background(), f.config(), f.deps()); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(f.stdout.String(), "agent wf-spec: "+status+"\n") || len(f.team.Core.Calls()) != 2 {
			t.Fatalf("status %s: %s %v", status, f.stdout.String(), f.team.Core.Calls())
		}
	}
}

func TestWait_R4_AC15_TransitionOnBothSidesOfDeadlineArming(t *testing.T) {
	for _, early := range []bool{false, true} {
		f := newRunFixture(t, at(20, 0))
		cfg := f.config()
		cfg.Stall = 11 * time.Second // clock-bound
		armed, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		f.afterFn = func(d time.Duration) {
			if d == cfg.Stall && f.clock.Count(logEvery) > 0 {
				once.Do(func() { close(armed); <-release })
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- Run(ctx, cfg, f.deps()) }()
		select {
		case <-armed:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("no stall timer")
		}
		f.clock.Advance(3 * time.Second) // clock-bound
		if !early {
			close(release)
			waitTickCount(t, f.clock, f.tickCh, 2)
		}
		f.team.Core.Report("t1", "done", 4)
		if early {
			close(release)
		}
		waitTickCount(t, f.clock, f.tickCh, 3)
		f.clock.Advance(8 * time.Second) // clock-bound
		waitTickCount(t, f.clock, f.tickCh, 4)
		select {
		case err := <-done:
			t.Fatalf("old deadline ended wait: %v %s", err, f.stdout.String())
		default:
		}
		f.clock.Advance(3 * time.Second) // clock-bound
		if err := waitResult(t, done); err != nil || !strings.Contains(f.stdout.String(), "holds A design") {
			t.Fatalf("second deadline: %v %s", err, f.stdout.String())
		}
	}
}

func TestWait_R6_AC1_StreamCancellationNoDeadlock(t *testing.T) {
	for _, mode := range []string{"bad log", "signal in print lock", "cancel before timer", "cancel after timer"} {
		t.Run(mode, func(t *testing.T) {
			base := runtime.NumGoroutine()
			f := newRunFixture(t, at(20, 0))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			d := f.deps()
			cfg := f.config()
			entered := make(chan struct{}, 4)
			f.store.BeforeLock = func(string) { entered <- struct{}{} }
			var release *cursors.Locked
			if mode == "cancel before timer" {
				f.afterFn = func(delay time.Duration) {
					if delay == cfg.Stall {
						cancel()
					}
				}
			}
			done := make(chan error, 1)
			go func() { done <- Run(ctx, cfg, d) }()
			if mode != "cancel before timer" {
				waitTickCount(t, f.clock, f.tickCh, 2)
			}
			switch mode {
			case "bad log":
				if err := os.WriteFile(filepath.Join(f.dir, "board", "events.jsonl"), []byte("not an event\n"), 0600); err != nil {
					t.Fatal(err)
				}
				f.clock.Advance(logEvery)
			case "signal in print lock":
				held, err := f.store.Lock(testOrch, -1, nil)
				if err != nil {
					t.Fatal(err)
				}
				release = held
				f.team.Core.Report("t1", "blocked", 4)
				select {
				case <-entered: // wait reached its final print lock
				case <-time.After(5 * time.Second): // clock-bound
					held.Unlock()
					t.Fatal("wait did not reach cursor lock")
				}
				f.signals <- syscall.SIGTERM
			case "cancel after timer":
				cancel()
			}
			err := waitResult(t, done)
			var logErr *LogError
			if mode == "bad log" && !errors.As(err, &logErr) || mode == "signal in print lock" && err != Stopped(143) || strings.HasPrefix(mode, "cancel") && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if f.stdout.Len() != 0 {
				t.Fatal("a stopped wait printed events")
			}
			if release != nil {
				release.Unlock()
			}
			assertNoGoroutineLeak(t, base)
		})
	}
}
