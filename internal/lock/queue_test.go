package lock

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
)

type fakeWatcher struct {
	ch     chan struct{}
	closed bool
	mu     sync.Mutex
}

func newFakeWatcher() *fakeWatcher {
	return &fakeWatcher{ch: make(chan struct{}, 1)}
}

func (f *fakeWatcher) Events() <-chan struct{} { return f.ch }
func (f *fakeWatcher) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}
func (f *fakeWatcher) Trigger() {
	select {
	case f.ch <- struct{}{}:
	default:
	}
}

type nilWatcher struct{}

func (nilWatcher) Events() <-chan struct{} { return nil }
func (nilWatcher) Close() error            { return nil }

// syncBuffer is a thread-safe bytes.Buffer that notifies on writes.
type syncBuffer struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	notify chan struct{}
}

func newSyncBuffer() *syncBuffer {
	return &syncBuffer{notify: make(chan struct{}, 1)}
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	n, err := s.buf.Write(p)
	s.mu.Unlock()
	select {
	case s.notify <- struct{}{}:
	default:
	}
	return n, err
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func waitForCondition(t *testing.T, timeout time.Duration, desc string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for !fn() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", desc)
		}
		<-tick.C
	}
}

func seedHeldLock(t *testing.T, lockDir, res string, pid int, fac string) string {
	t.Helper()
	lp := filepath.Join(lockDir, res+".lock")
	if err := os.MkdirAll(filepath.Join(lp, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	owner := fmt.Sprintf("%d 2026-12-10T12:00:00Z %s sleep\n", pid, fac)
	if err := os.WriteFile(filepath.Join(lp, "owner"), []byte(owner), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lp, "root"), []byte(fac+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return lp
}

func TestLock_R4_AC1_QueueJoin(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	absFac, _ := filepath.Abs(fac)
	seedHeldLock(t, lockDir, "qjoin", 60001, absFac)

	// Pre-populate turn 3 so newcomer gets turn 4 (largest + 1, no leading zeros).
	qDir := filepath.Join(lockDir, "qjoin.queue")
	if err := os.MkdirAll(qDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qDir, "3"), []byte("60002 "+absFac+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	sigCh := make(chan os.Signal, 1)
	doneCh := make(chan int, 1)
	go func() {
		doneCh <- Execute(Options{
			Factory:  fac,
			Resource: "qjoin",
			Poll:     30 * time.Second, // clock-bound
			Now:      clk.Now,
			After:    clk.After,
			Signals:  sigCh,
			Watch:    func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
			PID:      60003,
			PIDAlive: func(p int) bool { return p == 60001 || p == 60002 || p == 60003 },
			Cwd:      fac,
			Command:  []string{"true"},
		})
	}()

	clk.BlockUntil(1)

	turnFile := filepath.Join(qDir, "4")
	mineFile := filepath.Join(lockDir, ".qjoin.queue.60003")
	want := fmt.Sprintf("60003 %s\n", absFac)
	if got := readFileString(turnFile); got != want {
		t.Errorf("turn file = %q, want %q", got, want)
	}
	if got := readFileString(mineFile); got != want {
		t.Errorf("mine file = %q, want %q", got, want)
	}
	// Verify they are hard links to the same inode.
	fi1, err1 := os.Stat(turnFile)
	fi2, err2 := os.Stat(mineFile)
	if err1 != nil || err2 != nil || !os.SameFile(fi1, fi2) {
		t.Errorf("turn and mine are not hard-linked: err1=%v err2=%v", err1, err2)
	}

	sigCh <- syscall.SIGTERM
	if code := <-doneCh; code != 143 {
		t.Fatalf("signal exit = %d, want 143", code)
	}
}

func TestLock_R4_AC2_QueueLeaveOnAllExits(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	assertQueueEmpty := func(t *testing.T, lockDir, res string, pid int) {
		t.Helper()
		mine := filepath.Join(lockDir, fmt.Sprintf(".%s.queue.%d", res, pid))
		if fileExists(mine) {
			t.Errorf("mine file still exists: %s", mine)
		}
		entries, _ := os.ReadDir(filepath.Join(lockDir, res+".queue"))
		if len(entries) != 0 {
			t.Errorf("queue dir not empty: %d entries left", len(entries))
		}
	}

	// 1. Acquire path.
	t.Run("acquire", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		lp := seedHeldLock(t, lockDir, "leave-acq", 61001, fac)
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		fw := newFakeWatcher()
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "leave-acq",
				Poll:     30 * time.Second, // clock-bound
				Now:      clk.Now,
				After:    clk.After,
				Watch:    func(...string) (DirWatcher, error) { return fw, nil },
				PID:      61002,
				PIDAlive: func(p int) bool { return p == 61001 || p == 61002 },
				Cwd:      fac,
				Command:  []string{"true"},
			})
		}()
		clk.BlockUntil(1)
		_ = os.RemoveAll(lp)
		fw.Trigger()
		if code := <-doneCh; code != 0 {
			t.Fatalf("code=%d, want 0", code)
		}
		assertQueueEmpty(t, lockDir, "leave-acq", 61002)
	})

	// 2. Timeout 75 path.
	t.Run("timeout", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		seedHeldLock(t, lockDir, "leave-to", 61011, fac)
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "leave-to",
				Timeout:  1 * time.Second,  // clock-bound
				Poll:     30 * time.Second, // clock-bound
				Now:      clk.Now,
				After:    clk.After,
				Watch:    func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
				PID:      61012,
				PIDAlive: func(p int) bool { return p == 61011 || p == 61012 },
				Cwd:      fac,
				Command:  []string{"true"},
			})
		}()
		clk.BlockUntil(1)
		clk.Advance(1 * time.Second) // clock-bound
		if code := <-doneCh; code != 75 {
			t.Fatalf("code=%d, want 75", code)
		}
		assertQueueEmpty(t, lockDir, "leave-to", 61012)
	})

	// 3. Dirty 76 path.
	t.Run("dirty", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		seedHeldLock(t, lockDir, "leave-dirty", 61021, fac)
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		fw := newFakeWatcher()
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "leave-dirty",
				Poll:     30 * time.Second, // clock-bound
				Now:      clk.Now,
				After:    clk.After,
				Watch:    func(...string) (DirWatcher, error) { return fw, nil },
				PID:      61022,
				PIDAlive: func(p int) bool { return p == 61021 || p == 61022 },
				Cwd:      fac,
				Command:  []string{"true"},
			})
		}()
		clk.BlockUntil(1)
		_ = os.WriteFile(filepath.Join(lockDir, "leave-dirty.dirty"), []byte("dirty\n"), 0o644)
		fw.Trigger()
		if code := <-doneCh; code != 76 {
			t.Fatalf("code=%d, want 76", code)
		}
		assertQueueEmpty(t, lockDir, "leave-dirty", 61022)
	})

	// 4. Signal paths (SIGHUP->129, SIGINT->130, SIGTERM->143).
	for _, tc := range []struct {
		name string
		sig  os.Signal
		want int
	}{
		{"SIGHUP", syscall.SIGHUP, 129},
		{"SIGINT", syscall.SIGINT, 130},
		{"SIGTERM", syscall.SIGTERM, 143},
	} {
		t.Run("signal-"+tc.name, func(t *testing.T) {
			lockDir := t.TempDir()
			fac := makeTestFactory(t, lockDir)
			seedHeldLock(t, lockDir, "leave-sig", 61031, fac)
			clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
			sigCh := make(chan os.Signal, 1)
			doneCh := make(chan int, 1)
			go func() {
				doneCh <- Execute(Options{
					Factory:  fac,
					Resource: "leave-sig",
					Poll:     30 * time.Second, // clock-bound
					Now:      clk.Now,
					After:    clk.After,
					Signals:  sigCh,
					Watch:    func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
					PID:      61032,
					PIDAlive: func(p int) bool { return p == 61031 || p == 61032 },
					Cwd:      fac,
					Command:  []string{"true"},
				})
			}()
			clk.BlockUntil(1)
			sigCh <- tc.sig
			if code := <-doneCh; code != tc.want {
				t.Fatalf("%s: code=%d, want %d", tc.name, code, tc.want)
			}
			assertQueueEmpty(t, lockDir, "leave-sig", 61032)
		})
	}
}

func TestLock_R4_AC3_FIFOOrderAndMonotonicTurns(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	// Part 1: Three waiters with --poll 5, 2, 1 run strictly in arrival order W1, W2, W3,
	// and a late arrival W4 arriving after W1 leaves (while W2, W3 wait) runs after W3.
	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	lp := seedHeldLock(t, lockDir, "fifo", 62000, fac)
	orderFile := filepath.Join(t.TempDir(), "order.txt")
	w1Started := filepath.Join(t.TempDir(), "w1-started")
	w1Go := filepath.Join(t.TempDir(), "w1-go")

	alive := map[int]bool{62000: true, 62001: true, 62002: true, 62003: true, 62004: true}
	var aliveMu sync.RWMutex
	pidAlive := func(p int) bool {
		aliveMu.RLock()
		defer aliveMu.RUnlock()
		return alive[p]
	}

	var wg sync.WaitGroup
	startWaiter := func(pid int, poll time.Duration, label string, cmd []string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code := Execute(Options{
				Factory:  fac,
				Resource: "fifo",
				Poll:     poll,
				PID:      pid,
				PIDAlive: pidAlive,
				Cwd:      fac,
				Command:  cmd,
			})
			if code != 0 {
				t.Errorf("waiter %s exited %d", label, code)
			}
		}()
	}

	// Queue W1 (--poll 5), W2 (--poll 2), W3 (--poll 1) in order, waiting for each turn file.
	startWaiter(62001, 5*time.Second, "W1", []string{"sh", "-c", // clock-bound
		`echo W1 >> "$1"; touch "$2"; while [ ! -e "$3" ]; do :; done`, "sh", orderFile, w1Started, w1Go})
	waitForCondition(t, 5*time.Second, "W1 turn 1", func() bool { // clock-bound
		return fileExists(filepath.Join(lockDir, "fifo.queue", "1"))
	})

	startWaiter(62002, 2*time.Second, "W2", []string{"sh", "-c", `echo W2 >> "$1"`, "sh", orderFile}) // clock-bound
	waitForCondition(t, 5*time.Second, "W2 turn 2", func() bool {                                     // clock-bound
		return fileExists(filepath.Join(lockDir, "fifo.queue", "2"))
	})

	startWaiter(62003, 1*time.Second, "W3", []string{"sh", "-c", `echo W3 >> "$1"`, "sh", orderFile}) // clock-bound
	waitForCondition(t, 5*time.Second, "W3 turn 3", func() bool {                                     // clock-bound
		return fileExists(filepath.Join(lockDir, "fifo.queue", "3"))
	})

	// Release initial holder -> W1 takes lock and vacates turn 1.
	_ = os.RemoveAll(lp)
	waitForCondition(t, 5*time.Second, "W1 started", func() bool { return fileExists(w1Started) }) // clock-bound

	// Late arrival W4 must get turn 4 (not vacated turn 1) and run after W3.
	startWaiter(62004, 1*time.Second, "W4", []string{"sh", "-c", `echo W4 >> "$1"`, "sh", orderFile}) // clock-bound
	waitForCondition(t, 5*time.Second, "W4 turn 4", func() bool {                                     // clock-bound
		return fileExists(filepath.Join(lockDir, "fifo.queue", "4"))
	})
	if fileExists(filepath.Join(lockDir, "fifo.queue", "1")) {
		t.Fatal("W4 reused vacated turn 1 instead of monotonic turn 4")
	}

	_ = os.WriteFile(w1Go, []byte("go"), 0o644)
	wg.Wait()

	gotOrder := strings.Fields(readFileString(orderFile))
	if strings.Join(gotOrder, " ") != "W1 W2 W3 W4" {
		t.Fatalf("FIFO order = %v, want [W1 W2 W3 W4]", gotOrder)
	}
	if entries, _ := os.ReadDir(filepath.Join(lockDir, "fifo.queue")); len(entries) != 0 {
		t.Fatalf("queue not empty after FIFO run: %d left", len(entries))
	}

	// Part 2: Re-acquiring chain goes behind an existing waiter -> chain waiter chain.
	chainOrder := filepath.Join(t.TempDir(), "chain.txt")
	c1Started := filepath.Join(t.TempDir(), "c1-started")
	c1Go := filepath.Join(t.TempDir(), "c1-go")
	chainAlive := func(p int) bool { return p == 62010 || p == 62011 }

	var wg2 sync.WaitGroup
	wg2.Add(1)
	go func() {
		defer wg2.Done()
		Execute(Options{
			Factory: fac, Resource: "chain", Poll: 5 * time.Second, PID: 62010, PIDAlive: chainAlive, Cwd: fac, // clock-bound
			Command: []string{"sh", "-c", `echo chain >> "$1"; touch "$2"; while [ ! -e "$3" ]; do :; done`, "sh", chainOrder, c1Started, c1Go},
		})
		// Immediately re-request after release: must go behind waiting caller.
		Execute(Options{
			Factory: fac, Resource: "chain", Poll: 5 * time.Second, PID: 62010, PIDAlive: chainAlive, Cwd: fac, // clock-bound
			Command: []string{"sh", "-c", `echo chain >> "$1"`, "sh", chainOrder},
		})
	}()

	waitForCondition(t, 5*time.Second, "chain1 started", func() bool { return fileExists(c1Started) }) // clock-bound
	wg2.Add(1)
	go func() {
		defer wg2.Done()
		Execute(Options{
			Factory: fac, Resource: "chain", Poll: 5 * time.Second, PID: 62011, PIDAlive: chainAlive, Cwd: fac, // clock-bound
			Command: []string{"sh", "-c", `echo waiter >> "$1"`, "sh", chainOrder},
		})
	}()
	waitForCondition(t, 5*time.Second, "waiter turn 1", func() bool { // clock-bound
		return fileExists(filepath.Join(lockDir, "chain.queue", "1"))
	})
	_ = os.WriteFile(c1Go, []byte("go"), 0o644)
	wg2.Wait()

	gotChain := strings.Fields(readFileString(chainOrder))
	if strings.Join(gotChain, " ") != "chain waiter chain" {
		t.Fatalf("chain order = %v, want [chain waiter chain]", gotChain)
	}

	// Part 3: Free resource with dead-only queue runs immediately without waiting.
	qFree := filepath.Join(lockDir, "freeq.queue")
	if err := os.MkdirAll(qFree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qFree, "1"), []byte("99999 "+fac+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	code := Execute(Options{
		Factory:  fac,
		Resource: "freeq",
		Poll:     30 * time.Second, // clock-bound
		Now:      clk.Now,
		After:    clk.After,
		PID:      62020,
		PIDAlive: func(p int) bool { return p == 62020 },
		Cwd:      fac,
		Command:  []string{"true"},
	})
	if code != 0 {
		t.Fatalf("free resource with dead queue exited %d", code)
	}
	if len(clk.Asked()) != 0 {
		t.Fatalf("free resource should not wait, asked timers: %v", clk.Asked())
	}
}

func TestLock_R4_AC4_DeadAndOwnPIDEviction(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	qDir := filepath.Join(lockDir, "evict.queue")
	if err := os.MkdirAll(qDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Turn 1: dead PID (with its .queue.<pid> file); Turn 2: caller's own recycled PID.
	if err := os.WriteFile(filepath.Join(qDir, "1"), []byte("77001 "+fac+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadMine := filepath.Join(lockDir, ".evict.queue.77001")
	if err := os.WriteFile(deadMine, []byte("77001 "+fac+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qDir, "2"), []byte("77002 "+fac+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	code := Execute(Options{
		Factory:  fac,
		Resource: "evict",
		Poll:     30 * time.Second, // clock-bound
		Now:      clk.Now,
		After:    clk.After,
		PID:      77002,
		PIDAlive: func(p int) bool { return p == 77002 },
		Cwd:      fac,
		Command:  []string{"true"},
	})
	if code != 0 {
		t.Fatalf("code=%d, want 0", code)
	}
	if len(clk.Asked()) != 0 {
		t.Fatalf("caller waited instead of evicting dead/own entries: timers=%v", clk.Asked())
	}
	if fileExists(filepath.Join(qDir, "1")) || fileExists(filepath.Join(qDir, "2")) || fileExists(deadMine) {
		t.Fatal("stale queue files were not removed")
	}
}

func TestLock_R4_AC5_ExternalTurnDeletionSelfHeal(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	// Case 1: Turn file deleted while slot remains free -> re-linked at same slot (1).
	t.Run("same-slot", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		lp := seedHeldLock(t, lockDir, "heal1", 63001, fac)
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		fw := newFakeWatcher()

		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "heal1",
				Poll:     30 * time.Second, // clock-bound
				Now:      clk.Now,
				After:    clk.After,
				Watch:    func(...string) (DirWatcher, error) { return fw, nil },
				PID:      63002,
				PIDAlive: func(p int) bool { return p == 63001 || p == 63002 },
				Cwd:      fac,
				Command:  []string{"true"},
			})
		}()

		clk.BlockUntil(1)
		turn1 := filepath.Join(lockDir, "heal1.queue", "1")
		if !fileExists(turn1) {
			t.Fatal("expected turn 1")
		}
		_ = os.Remove(turn1)
		fw.Trigger()
		clk.BlockUntil(2)
		if !strings.HasPrefix(readFileString(turn1), "63002 ") {
			t.Fatalf("turn 1 was not self-healed at same slot: %q", readFileString(turn1))
		}
		_ = os.RemoveAll(lp)
		fw.Trigger()
		if code := <-doneCh; code != 0 {
			t.Fatalf("code=%d, want 0", code)
		}
	})

	// Case 2: Turn file deleted and newcomer took slot 1 -> re-links at back (slot 2) and reports 1 call ahead.
	t.Run("slot-taken", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		seedHeldLock(t, lockDir, "heal2", 63011, fac)
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		fw := newFakeWatcher()
		errBuf := newSyncBuffer()
		sigCh := make(chan os.Signal, 1)

		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "heal2",
				Poll:     30 * time.Second, // clock-bound
				Now:      clk.Now,
				After:    clk.After,
				Signals:  sigCh,
				Watch:    func(...string) (DirWatcher, error) { return fw, nil },
				PID:      63012,
				PIDAlive: func(p int) bool { return p == 63011 || p == 63012 || p == 63013 },
				Cwd:      fac,
				Stderr:   errBuf,
				Command:  []string{"true"},
			})
		}()

		clk.BlockUntil(1)
		turn1 := filepath.Join(lockDir, "heal2.queue", "1")
		turn2 := filepath.Join(lockDir, "heal2.queue", "2")
		_ = os.Remove(turn1)
		_ = os.WriteFile(turn1, []byte("63013 "+fac+"\n"), 0o644)
		fw.Trigger()
		clk.BlockUntil(2)

		if !strings.HasPrefix(readFileString(turn2), "63012 ") {
			t.Fatalf("expected re-link at slot 2, got %q", readFileString(turn2))
		}
		if !strings.Contains(errBuf.String(), "1 call waits before this one") {
			t.Fatalf("stderr did not report updated count ahead: %q", errBuf.String())
		}
		sigCh <- syscall.SIGTERM
		<-doneCh
	})
}

func TestLock_R4_AC6_FolderWatchHandOver(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	// Benchmark-checklist: 5 alternating lock-release + .dirty wakeups under --poll 30,
	// real OS Watch and real time.After, synchronized on queue/1 + stderr "waiting 30s".
	var releaseDurs []time.Duration
	var dirtyDurs []time.Duration

	for i := 0; i < 5; i++ {
		// Release hand-over run.
		{
			lockDir := t.TempDir()
			fac := makeTestFactory(t, lockDir)
			res := fmt.Sprintf("watch-rel-%d", i)
			lp := seedHeldLock(t, lockDir, res, 64001, fac)
			errBuf := newSyncBuffer()
			doneCh := make(chan int, 1)
			go func() {
				doneCh <- Execute(Options{
					Factory:  fac,
					Resource: res,
					Poll:     30 * time.Second, // clock-bound
					PID:      64002,
					PIDAlive: func(p int) bool { return p == 64001 || p == 64002 },
					Cwd:      fac,
					Stderr:   errBuf,
					Command:  []string{"true"},
				})
			}()
			waitForCondition(t, 5*time.Second, "parked release waiter", func() bool { // clock-bound
				return fileExists(filepath.Join(lockDir, res+".queue", "1")) &&
					strings.Contains(errBuf.String(), "waiting 30s")
			})
			start := time.Now()
			_ = os.RemoveAll(lp)
			code := <-doneCh
			elapsed := time.Since(start)
			if code != 0 {
				t.Fatalf("release run %d: code=%d stderr=%q", i, code, errBuf.String())
			}
			if elapsed >= 1*time.Second { // clock-bound
				t.Fatalf("release run %d took %v (want < 1s under --poll 30)", i, elapsed)
			}
			releaseDurs = append(releaseDurs, elapsed)
		}

		// Dirty-creation wakeup run.
		{
			lockDir := t.TempDir()
			fac := makeTestFactory(t, lockDir)
			res := fmt.Sprintf("watch-dirty-%d", i)
			seedHeldLock(t, lockDir, res, 64011, fac)
			errBuf := newSyncBuffer()
			doneCh := make(chan int, 1)
			go func() {
				doneCh <- Execute(Options{
					Factory:  fac,
					Resource: res,
					Poll:     30 * time.Second, // clock-bound
					PID:      64012,
					PIDAlive: func(p int) bool { return p == 64011 || p == 64012 },
					Cwd:      fac,
					Stderr:   errBuf,
					Command:  []string{"true"},
				})
			}()
			waitForCondition(t, 5*time.Second, "parked dirty waiter", func() bool { // clock-bound
				return fileExists(filepath.Join(lockDir, res+".queue", "1")) &&
					strings.Contains(errBuf.String(), "waiting 30s")
			})
			tmp := filepath.Join(lockDir, "."+res+".dirty.tmp")
			_ = os.WriteFile(tmp, []byte("2026-12-10T12:00:00Z dirty\n"), 0o644)
			start := time.Now()
			_ = os.Link(tmp, filepath.Join(lockDir, res+".dirty"))
			_ = os.Remove(tmp)
			code := <-doneCh
			elapsed := time.Since(start)
			if code != 76 {
				t.Fatalf("dirty run %d: code=%d stderr=%q", i, code, errBuf.String())
			}
			if elapsed >= 1*time.Second { // clock-bound
				t.Fatalf("dirty run %d took %v (want < 1s under --poll 30)", i, elapsed)
			}
			dirtyDurs = append(dirtyDurs, elapsed)
		}
	}

	sort.Slice(releaseDurs, func(i, j int) bool { return releaseDurs[i] < releaseDurs[j] })
	sort.Slice(dirtyDurs, func(i, j int) bool { return dirtyDurs[i] < dirtyDurs[j] })
	t.Logf("R4.AC6 release hand-over (n=5, --poll 30): median=%v range=[%v..%v]", releaseDurs[2], releaseDurs[0], releaseDurs[4])
	t.Logf("R4.AC6 dirty wakeup (n=5, --poll 30): median=%v range=[%v..%v]", dirtyDurs[2], dirtyDurs[0], dirtyDurs[4])

	// Control 1: no-op watcher does NOT wake before the next clock tick.
	{
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		lp := seedHeldLock(t, lockDir, "noop-ctrl", 64021, fac)
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "noop-ctrl",
				Poll:     30 * time.Second, // clock-bound
				Now:      clk.Now,
				After:    clk.After,
				Watch:    func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
				PID:      64022,
				PIDAlive: func(p int) bool { return p == 64021 || p == 64022 },
				Cwd:      fac,
				Command:  []string{"true"},
			})
		}()
		clk.BlockUntil(1)
		_ = os.RemoveAll(lp)
		select {
		case code := <-doneCh:
			t.Fatalf("no-op watcher woke up early with code %d before clock tick", code)
		case <-time.After(30 * time.Millisecond):
		}
		clk.Advance(30 * time.Second) // clock-bound
		if code := <-doneCh; code != 0 {
			t.Fatalf("no-op watcher control exited %d after poll tick", code)
		}
	}

	// Control 2: turn-2 waiter with real OS watcher does NOT steal free lock while turn 1 is live.
	{
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		lp := seedHeldLock(t, lockDir, "turn2-ctrl", 64031, fac)
		qDir := filepath.Join(lockDir, "turn2-ctrl.queue")
		if err := os.MkdirAll(qDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(qDir, "1"), []byte("64032 "+fac+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		errBuf := newSyncBuffer()
		sigCh := make(chan os.Signal, 1)
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "turn2-ctrl",
				Poll:     30 * time.Second, // clock-bound
				Signals:  sigCh,
				PID:      64033,
				PIDAlive: func(p int) bool { return p == 64031 || p == 64032 || p == 64033 },
				Cwd:      fac,
				Stderr:   errBuf,
				Command:  []string{"true"},
			})
		}()
		waitForCondition(t, 5*time.Second, "turn 2 parked", func() bool { // clock-bound
			return fileExists(filepath.Join(qDir, "2")) && strings.Contains(errBuf.String(), "waiting 30s")
		})
		// Release the lock: OS watcher wakes turn 2 immediately, but turn 2 must NOT steal from live turn 1!
		_ = os.RemoveAll(lp)
		waitForCondition(t, 5*time.Second, "turn 2 reports free lock", func() bool { // clock-bound
			return strings.Contains(errBuf.String(), "is free; 1 call waits before this one; the first is 64032")
		})
		if dirExists(lp) {
			t.Fatal("turn-2 waiter stole lock while turn 1 was live")
		}
		sigCh <- syscall.SIGTERM
		if code := <-doneCh; code != 143 {
			t.Fatalf("turn-2 signal exit = %d, want 143", code)
		}
	}
}

func TestLock_R4_AC7_PacedStderrMessages(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	lp := seedHeldLock(t, lockDir, "pace", 65001, fac)
	qDir := filepath.Join(lockDir, "pace.queue")
	if err := os.MkdirAll(qDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qDir, "1"), []byte("65002 "+fac+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qDir, "2"), []byte("65003 "+fac+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	fw := newFakeWatcher()
	sigCh := make(chan os.Signal, 1)
	errBuf := newSyncBuffer()

	var holderLiveMu sync.RWMutex
	holderLive := true
	orphanGroupLive := false

	doneCh := make(chan int, 1)
	go func() {
		doneCh <- Execute(Options{
			Factory:  fac,
			Resource: "pace",
			Poll:     30 * time.Second, // clock-bound
			Now:      clk.Now,
			After:    clk.After,
			Signals:  sigCh,
			Watch:    func(...string) (DirWatcher, error) { return fw, nil },
			PID:      65004,
			PIDAlive: func(p int) bool {
				holderLiveMu.RLock()
				defer holderLiveMu.RUnlock()
				if p == 65001 {
					return holderLive
				}
				return p == 65002 || p == 65003 || p == 65004
			},
			PGIDAlive: func(g int) bool {
				holderLiveMu.RLock()
				defer holderLiveMu.RUnlock()
				return orphanGroupLive && g == 77777
			},
			Cwd:     fac,
			Stderr:  errBuf,
			Command: []string{"true"},
		})
	}()

	// Initial line: held with 2 calls ahead.
	clk.BlockUntil(1)
	lines := func() []string {
		s := strings.TrimSpace(errBuf.String())
		if s == "" {
			return nil
		}
		return strings.Split(s, "\n")
	}
	if got := lines(); len(got) != 1 || !strings.Contains(got[0], "; 2 calls wait before this one; waiting 30s") {
		t.Fatalf("initial line = %v", got)
	}

	// Trigger multiple watch events with no state change and no time elapsed -> must NOT spam stderr.
	fw.Trigger()
	clk.BlockUntil(2)
	fw.Trigger()
	clk.BlockUntil(3)
	if got := lines(); len(got) != 1 {
		t.Fatalf("spammed stderr on unchanged watch wakeups: %v", got)
	}

	// Transition 1: orphan process group holds lock while turn 2 disappears (1 call ahead).
	_ = os.WriteFile(filepath.Join(lp, "group"), []byte("77777\n"), 0o644)
	_ = os.Remove(filepath.Join(qDir, "2"))
	holderLiveMu.Lock()
	holderLive = false
	orphanGroupLive = true
	holderLiveMu.Unlock()
	fw.Trigger()
	clk.BlockUntil(4)
	if got := lines(); len(got) != 2 || !strings.Contains(got[1], "held by process group 77777 of a holder that is gone") || !strings.Contains(got[1], "; 1 call waits before this one;") {
		t.Fatalf("orphan group transition line = %v", got)
	}

	// Transition 2: lock removed -> free behind live turn 1.
	_ = os.RemoveAll(lp)
	fw.Trigger()
	clk.BlockUntil(5)
	wantFirst := filepath.Join(qDir, "1")
	if got := lines(); len(got) != 3 || !strings.Contains(got[2], "with-lock: pace is free; 1 call waits before this one; the first is 65002 "+fac+" ("+wantFirst+"); waiting 30s") {
		t.Fatalf("free transition line = %v", got)
	}

	// Repeated watch wakeups in same free state do not spam; advancing 30s prints once more.
	fw.Trigger()
	clk.BlockUntil(6)
	if got := lines(); len(got) != 3 {
		t.Fatalf("spammed stderr in free state: %v", got)
	}
	clk.Advance(30 * time.Second) // clock-bound
	clk.BlockUntil(1)
	if got := lines(); len(got) != 4 {
		t.Fatalf("expected 1 more line after poll interval, got %d: %v", len(got), got)
	}

	sigCh <- syscall.SIGTERM
	<-doneCh
}

func TestLock_R4_AC8_WaitTimeoutExactness(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	// 1. Behind live holder with --timeout 1 --poll 30.
	t.Run("held", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		seedHeldLock(t, lockDir, "wto", 66001, fac)
		marker := filepath.Join(t.TempDir(), "ran")
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		var errOut bytes.Buffer

		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "wto",
				Timeout:  1 * time.Second,  // clock-bound
				Poll:     30 * time.Second, // clock-bound
				Now:      clk.Now,
				After:    clk.After,
				Watch:    func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
				PID:      66002,
				PIDAlive: func(p int) bool { return p == 66001 || p == 66002 },
				Cwd:      fac,
				Stderr:   &errOut,
				Command:  []string{"sh", "-c", `touch "$1"`, "sh", marker},
			})
		}()

		clk.BlockUntil(1)
		// Timer requested must be capped at 1s (not 30s).
		if asked := clk.Asked(); len(asked) != 1 || asked[0] != 1*time.Second { // clock-bound
			t.Fatalf("asked timers = %v, want [1s]", asked)
		}
		clk.Advance(1 * time.Second) // clock-bound
		code := <-doneCh
		if code != 75 {
			t.Fatalf("code = %d, want 75", code)
		}
		if fileExists(marker) {
			t.Fatal("command ran despite wait timeout")
		}
		re := regexp.MustCompile(`(?m)^with-lock: wto is still held after 1s \(`)
		if !re.MatchString(errOut.String()) {
			t.Fatalf("stderr did not match LOCK_BUSY pattern: %q", errOut.String())
		}
	})

	// 2. Behind stopped first waiter on a free lock.
	t.Run("free-behind-waiter", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		qDir := filepath.Join(lockDir, "wtofree.queue")
		if err := os.MkdirAll(qDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(qDir, "1"), []byte("66011 "+fac+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		var errOut bytes.Buffer

		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "wtofree",
				Timeout:  2 * time.Second,  // clock-bound
				Poll:     30 * time.Second, // clock-bound
				Now:      clk.Now,
				After:    clk.After,
				Watch:    func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
				PID:      66012,
				PIDAlive: func(p int) bool { return p == 66011 || p == 66012 },
				Cwd:      fac,
				Stderr:   &errOut,
				Command:  []string{"true"},
			})
		}()

		clk.BlockUntil(1)
		clk.Advance(2 * time.Second) // clock-bound
		if code := <-doneCh; code != 75 {
			t.Fatalf("code = %d, want 75", code)
		}
		wantSub := "with-lock: wtofree is still held after 2s (1 call waits before this one; the first is 66011 " + fac + " (" + filepath.Join(qDir, "1") + "))"
		if !strings.Contains(errOut.String(), wantSub) {
			t.Fatalf("stderr = %q\nwant substring %q", errOut.String(), wantSub)
		}
	})
}

func TestLock_R4_AC9_AcquireBeforeTimeout(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	lp := seedHeldLock(t, lockDir, "acq-before", 67001, fac)
	marker := filepath.Join(t.TempDir(), "ran")
	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))

	doneCh := make(chan int, 1)
	go func() {
		doneCh <- Execute(Options{
			Factory:  fac,
			Resource: "acq-before",
			Timeout:  3 * time.Second, // clock-bound
			Poll:     1 * time.Second, // clock-bound
			Now:      clk.Now,
			After:    clk.After,
			Watch:    func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
			PID:      67002,
			PIDAlive: func(p int) bool { return p == 67001 || p == 67002 },
			Cwd:      fac,
			Command:  []string{"sh", "-c", `echo ok > "$1"`, "sh", marker},
		})
	}()

	clk.BlockUntil(1)
	clk.Advance(1 * time.Second) // clock-bound
	clk.BlockUntil(1)
	// Holder releases before 3s timeout; next 1s tick acquires.
	_ = os.RemoveAll(lp)
	clk.Advance(1 * time.Second) // clock-bound

	if code := <-doneCh; code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
	if strings.TrimSpace(readFileString(marker)) != "ok" {
		t.Fatalf("marker = %q, want ok", readFileString(marker))
	}
}
