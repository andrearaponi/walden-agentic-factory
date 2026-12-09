package cursors

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	return &Store{Dir: filepath.Join(t.TempDir(), "cursors")}
}

func lock(t *testing.T, s *Store, actor string) *Locked {
	t.Helper()
	l, err := s.Lock(actor, 0, nil)
	if err != nil {
		t.Fatalf("Lock: %v", err)
	}
	t.Cleanup(l.Unlock)
	return l
}

func content(t *testing.T, s *Store, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.Dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func write(t *testing.T, s *Store, name, text string) {
	t.Helper()
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// free says whether a non-blocking flock of the test's own open succeeds.
func free(t *testing.T, path string) bool {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
}

func TestWait_R1_AC7_NeverLower(t *testing.T) {
	s := newStore(t)
	write(t, s, "wf-orchestrator", "12\n")
	write(t, s, "wf-orchestrator.prompted", "11\n13\n15\n")
	l := lock(t, s, "wf-orchestrator")

	if err := l.SetCursor(10); err != nil {
		t.Fatal(err)
	}
	if got := content(t, s, "wf-orchestrator"); got != "12\n" {
		t.Errorf("cursor after SetCursor(10) = %q, want \"12\\n\"", got)
	}
	if err := l.SetCursor(14); err != nil {
		t.Fatal(err)
	}
	if got := content(t, s, "wf-orchestrator"); got != "14\n" {
		t.Errorf("cursor after SetCursor(14) = %q, want \"14\\n\"", got)
	}
	// The records that the cursor passed are pruned, the others stay.
	prompted, err := l.Prompted()
	if err != nil || len(prompted) != 1 || !prompted[15] {
		t.Errorf("Prompted = %v, %v; want only 15", prompted, err)
	}
	if err := l.AddPrompted(17); err != nil {
		t.Fatal(err)
	}
	if got := content(t, s, "wf-orchestrator.prompted"); got != "15\n17\n" {
		t.Errorf("prompted = %q", got)
	}
	if n, err := s.PeekCursor("wf-orchestrator"); err != nil || n != 14 {
		t.Errorf("PeekCursor = %d, %v", n, err)
	}
	if n, err := s.PeekCursor("wf-spec"); err != nil || n != 0 {
		t.Errorf("PeekCursor without a file = %d, %v", n, err)
	}
	for _, bad := range []string{"abc\n", "12", "", "-1\n", "+1\n", " 1\n", "1\n2\n", "99999999999999999999\n"} {
		write(t, s, "wf-orchestrator", bad)
		if _, err := l.Cursor(); err == nil {
			t.Errorf("Cursor accepted %q", bad)
		}
		if err := l.SetCursor(20); err == nil {
			t.Errorf("SetCursor wrote over %q", bad)
		}
	}
}

func TestWait_R1_AC8_LockHooks(t *testing.T) {
	s := newStore(t)
	first := lock(t, s, "wf-orchestrator")

	before, after := make(chan string, 1), make(chan string, 1)
	second := &Store{Dir: s.Dir,
		BeforeLock: func(actor string) { before <- actor },
		AfterLock:  func(actor string) { after <- actor }}
	got := make(chan *Locked, 1)
	go func() {
		l, err := second.Lock("wf-orchestrator", 0, nil)
		if err != nil {
			t.Error(err)
		}
		got <- l
	}()
	if actor := <-before; actor != "wf-orchestrator" {
		t.Errorf("BeforeLock(%q)", actor)
	}
	select {
	case <-after:
		t.Fatal("the lock was taken while it was held")
	case <-time.After(200 * time.Millisecond):
	}
	first.Unlock()
	if actor := <-after; actor != "wf-orchestrator" {
		t.Errorf("AfterLock(%q)", actor)
	}
	(<-got).Unlock()
}

func TestWait_R7_AC7_LockedAfterUnlock(t *testing.T) {
	s := newStore(t)
	l := lock(t, s, "wf-orchestrator")
	l.Unlock()
	l.Unlock() // a second call does nothing

	calls := map[string]func() error{
		"Cursor":      func() error { _, err := l.Cursor(); return err },
		"SetCursor":   func() error { return l.SetCursor(3) },
		"Prompted":    func() error { _, err := l.Prompted(); return err },
		"AddPrompted": func() error { return l.AddPrompted(3) },
		"Running":     func() error { _, _, err := l.Running(); return err },
		"MarkRunning": func() error { _, err := l.MarkRunning(); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, ErrUnlocked) {
			t.Errorf("%s after Unlock: %v", name, err)
		}
	}
	for _, name := range []string{"wf-orchestrator", "wf-orchestrator.prompted", "wf-orchestrator.wait"} {
		if _, err := os.Stat(filepath.Join(s.Dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s was touched: %v", name, err)
		}
	}
	if !free(t, filepath.Join(s.Dir, "wf-orchestrator.wait")) {
		t.Error("wf-orchestrator.wait is held")
	}

	// The mark, taken while the lock is held, stays until it is released.
	again := lock(t, s, "wf-orchestrator")
	if _, running, err := again.Running(); err != nil || running {
		t.Fatalf("Running before a mark = %v, %v", running, err)
	}
	mark, err := again.MarkRunning()
	if err != nil {
		t.Fatal(err)
	}
	pid, running, err := again.Running()
	if err != nil || !running || pid != os.Getpid() {
		t.Errorf("Running = %d, %v, %v", pid, running, err)
	}
	again.Unlock()
	if free(t, filepath.Join(s.Dir, "wf-orchestrator.wait")) {
		t.Error("the mark went with the lock")
	}
	mark.Release()
	mark.Release()
	if !free(t, filepath.Join(s.Dir, "wf-orchestrator.wait")) {
		t.Error("the mark stayed after Release")
	}
}

func TestWait_R7_AC9_LockLimit(t *testing.T) {
	s := newStore(t)
	held := lock(t, s, "wf-orchestrator")
	clock := clocktest.New(time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC))

	if _, err := s.Lock("wf-orchestrator", -1, clock.After); !errors.Is(err, ErrBusy) {
		t.Errorf("a try of a busy lock: %v", err)
	}
	if asked := clock.Asked(); len(asked) != 0 {
		t.Errorf("a try asked the clock: %v", asked)
	}

	result := make(chan error, 1)
	go func() {
		_, err := s.Lock("wf-orchestrator", 10*time.Second, clock.After) // clock-bound
		result <- err
	}()
	clock.BlockUntil(1)
	if asked := clock.Asked(); asked[0] != 10*time.Second { // clock-bound
		t.Errorf("asked %v", asked)
	}
	select {
	case err := <-result:
		t.Fatalf("returned before the limit: %v", err)
	default:
	}
	clock.Advance(10 * time.Second) // clock-bound
	if err := <-result; err == nil {
		t.Fatal("took a lock that was held")
	}

	// The abandoned call gives the lock back as soon as it gets it.
	held.Unlock()
	deadline := time.Now().Add(5 * time.Second) // clock-bound
	for {
		l, err := s.Lock("wf-orchestrator", -1, nil)
		if err == nil {
			l.Unlock()
			break
		}
		if !errors.Is(err, ErrBusy) || time.Now().After(deadline) {
			t.Fatalf("the abandoned lock was not released: %v", err)
		}
	}

	// A folder that cannot hold files is an error of its own.
	plain := newStore(t)
	if err := os.WriteFile(plain.Dir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := plain.Lock("wf-orchestrator", 10*time.Second, clock.After); err == nil || errors.Is(err, ErrBusy) { // clock-bound
		t.Errorf("Lock under a plain file: %v", err)
	}
}

func TestWait_R7_AC9_FreeLockAsksNoClock(t *testing.T) {
	s := newStore(t)
	l, err := s.Lock("wf-orchestrator", 10*time.Second, func(d time.Duration) <-chan time.Time { // clock-bound
		t.Errorf("a free lock asked the clock for %v", d)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	l.Unlock()
}
