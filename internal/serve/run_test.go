package serve_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/agents"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

func scrubServeEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"HERDR_PANE_ID",
		"HERDR_ENV",
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_SDK_DISABLED",
		"FACTORY_OTEL_CAPTURE",
		"FACTORY_NOTIFY_SILENT",
		"HTTP_PROXY",
		"HTTPS_PROXY",
		"ALL_PROXY",
		"http_proxy",
		"https_proxy",
		"all_proxy",
	} {
		t.Setenv(k, "")
	}
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
}

type safeBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type recordedAlert struct {
	title string
	body  string
}

type failingDesktop struct {
	osaCalls        atomic.Int32
	notifySendCalls atomic.Int32
}

func (d *failingDesktop) OSAScript(context.Context, string, string) error {
	d.osaCalls.Add(1)
	return errors.New("osascript unavailable")
}

func (d *failingDesktop) NotifySend(context.Context, string, string) error {
	d.notifySendCalls.Add(1)
	return errors.New("notify-send unavailable")
}

type serveHarness struct {
	t       *testing.T
	dir     string
	clk     *clocktest.Clock
	herdr   *herdrtest.Fake
	stdout  *safeBuf
	stderr  *safeBuf
	sigCh   chan os.Signal
	doneCh  chan error
	readyCh chan struct{}

	mu             sync.Mutex
	cond           *sync.Cond
	loops          int64
	watchTimers    int64
	doneAll        chan struct{}
	cancelPrev     chan struct{}
	needTick       bool
	timerConsumed  int64
	consumedAtLoop int64
	alerts         []recordedAlert
	stopped        bool
}

func newScratchFactory(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"state", "board"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Minimal team.tsv so round.Open succeeds when telemetry live sampling runs.
	team := "wf-orchestrator\torchestrator\tpi\nwf-spec\tspec\tpi\nwf-rev\treviewer\tpi\nwf-impl2\timplementer\tpi\n"
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(team), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writePanesFile(t *testing.T, factoryDir string, rows ...string) {
	t.Helper()
	content := strings.Join(rows, "\n")
	if content != "" {
		content += "\n"
	}
	if err := serve.WriteAtomic(filepath.Join(factoryDir, "state"), "panes.tsv", []byte(content)); err != nil {
		t.Fatalf("write panes.tsv: %v", err)
	}
}

func startHarness(t *testing.T, dir string, clk *clocktest.Clock, cfg serve.Config, deps serve.Deps, captureAlerts bool) *serveHarness {
	t.Helper()
	h := &serveHarness{
		t:       t,
		dir:     dir,
		clk:     clk,
		stdout:  &safeBuf{},
		stderr:  &safeBuf{},
		sigCh:   make(chan os.Signal, 2),
		doneCh:  make(chan error, 1),
		readyCh: make(chan struct{}),
		doneAll: make(chan struct{}),
	}
	h.cond = sync.NewCond(&h.mu)

	if deps.Herdr == nil {
		h.herdr = &herdrtest.Fake{}
		deps.Herdr = h.herdr
	} else if f, ok := deps.Herdr.(*herdrtest.Fake); ok {
		h.herdr = f
	}
	cfg.Factory = dir
	if cfg.LogInterval <= 0 {
		cfg.LogInterval = 200 * time.Millisecond
	}
	deps.Now = clk.Now
	logInt := cfg.LogInterval
	deps.After = func(d time.Duration) <-chan time.Time {
		if d > logInt {
			return clk.After(d)
		}
		h.mu.Lock()
		if h.cancelPrev != nil {
			close(h.cancelPrev)
		}
		cancel := make(chan struct{})
		h.cancelPrev = cancel
		loopAtRegister := h.loops
		var src <-chan time.Time
		if h.needTick {
			src = clk.After(0)
		} else {
			src = clk.After(d)
		}
		h.watchTimers++
		h.cond.Broadcast()
		h.mu.Unlock()

		out := make(chan time.Time)
		go func() {
			select {
			case ts := <-src:
				select {
				case out <- ts:
					h.mu.Lock()
					h.needTick = false
					h.timerConsumed++
					h.consumedAtLoop = loopAtRegister
					h.cond.Broadcast()
					h.mu.Unlock()
				case <-cancel:
				case <-h.doneAll:
				}
			case <-cancel:
			case <-h.doneAll:
			}
		}()
		return out
	}
	if deps.Zone == nil {
		deps.Zone = time.UTC
	}
	deps.Stdout = h.stdout
	deps.Stderr = h.stderr
	deps.Signals = h.sigCh
	if captureAlerts && deps.Notify == nil {
		deps.Notify = func(title, body string) {
			h.mu.Lock()
			h.alerts = append(h.alerts, recordedAlert{title: title, body: body})
			h.mu.Unlock()
		}
	}
	deps.OnReady = func() {
		close(h.readyCh)
	}
	deps.OnLoop = func() {
		h.mu.Lock()
		h.loops++
		h.cond.Broadcast()
		h.mu.Unlock()
	}

	go func() {
		h.doneCh <- serve.Run(context.Background(), cfg, deps)
	}()

	select {
	case <-h.readyCh:
	case err := <-h.doneCh:
		t.Fatalf("serve.Run exited before ready: %v (stderr=%q)", err, h.stderr.String())
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatalf("timed out waiting for serve.Run ready")
	}

	t.Cleanup(func() {
		if !h.stopped {
			_ = h.stop()
		}
	})
	return h
}

func (h *serveHarness) waitLoops(min int64) {
	h.t.Helper()
	deadline := time.After(5 * time.Second) // clock-bound
	done := make(chan struct{})
	go func() {
		h.mu.Lock()
		for h.loops < min {
			h.cond.Wait()
		}
		h.mu.Unlock()
		close(done)
	}()
	select {
	case <-done:
	case <-deadline:
		h.t.Fatalf("timed out waiting for loop count >= %d", min)
	}
}

func (h *serveHarness) loopCount() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.loops
}

func (h *serveHarness) waitWatchParked() {
	h.t.Helper()
	deadline := time.After(5 * time.Second) // clock-bound
	done := make(chan struct{})
	go func() {
		h.mu.Lock()
		for h.loops < 1 || h.watchTimers < h.loops {
			h.cond.Wait()
		}
		h.mu.Unlock()
		close(done)
	}()
	select {
	case <-done:
	case <-deadline:
		h.t.Fatalf("timed out waiting for watch loop timer to park (loops=%d watchTimers=%d)", h.loopCount(), h.watchTimerCount())
	}
}

func (h *serveHarness) watchTimerCount() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.watchTimers
}

func (h *serveHarness) tick(d time.Duration) {
	h.t.Helper()
	h.waitWatchParked()
	h.mu.Lock()
	h.needTick = true
	wantConsumed := h.timerConsumed + 1
	h.mu.Unlock()
	h.clk.Advance(d)

	deadline := time.After(5 * time.Second) // clock-bound
	done := make(chan struct{})
	go func() {
		h.mu.Lock()
		for h.timerConsumed < wantConsumed || h.loops <= h.consumedAtLoop {
			h.cond.Wait()
		}
		h.mu.Unlock()
		close(done)
	}()
	select {
	case <-done:
	case <-deadline:
		h.mu.Lock()
		tc, cal, lp := h.timerConsumed, h.consumedAtLoop, h.loops
		h.mu.Unlock()
		h.t.Fatalf("timed out in tick(%v): timerConsumed=%d (want %d), loops=%d (want > %d)", d, tc, wantConsumed, lp, cal)
	}
}

func (h *serveHarness) waitForAgent(name string) {
	h.t.Helper()
	if !h.herdr.Waiting(name) {
		h.t.Fatalf("agent %q did not reach blocked AgentWait", name)
	}
	// Let the initial answer propagate through one full loop iteration.
	h.tick(200 * time.Millisecond)
}

func (h *serveHarness) getAlerts() []recordedAlert {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]recordedAlert(nil), h.alerts...)
}

func (h *serveHarness) waitUntil(cond func() bool, desc string) {
	h.t.Helper()
	deadline := time.After(5 * time.Second) // clock-bound
	for !cond() {
		select {
		case <-deadline:
			h.t.Fatalf("timed out waiting for %s", desc)
		case <-time.After(time.Millisecond):
		}
	}
}

func (h *serveHarness) stop() error {
	h.t.Helper()
	if h.stopped {
		return nil
	}
	h.stopped = true
	h.sigCh <- syscall.SIGTERM
	select {
	case err := <-h.doneCh:
		close(h.doneAll)
		return err
	case <-time.After(5 * time.Second): // clock-bound
		close(h.doneAll)
		h.t.Fatalf("timed out waiting for serve.Run shutdown")
		return nil
	}
}

// nonLocalZone returns a fixed zone guaranteed to differ from both UTC and view.MachineZone() at ref.
func nonLocalZone(ref time.Time) *time.Location {
	_, localOff := ref.In(view.MachineZone()).Zone()
	if localOff != 5*3600+30*60 {
		return time.FixedZone("IST", 5*3600+30*60)
	}
	return time.FixedZone("AST", -4*3600)
}

type scriptedHerdr struct {
	*herdrtest.Fake
	getFn  func(ctx context.Context, name string) (herdr.Agent, error)
	waitFn func(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error)
}

func (s *scriptedHerdr) AgentGet(ctx context.Context, name string) (herdr.Agent, error) {
	if s.getFn != nil {
		return s.getFn(ctx, name)
	}
	return s.Fake.AgentGet(ctx, name)
}

func (s *scriptedHerdr) AgentWait(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
	if s.waitFn != nil {
		return s.waitFn(ctx, name, until, timeout)
	}
	return s.Fake.AgentWait(ctx, name, until, timeout)
}

func TestServe_R3_AC1_StalledAgentNotification(t *testing.T) {
	scrubServeEnv(t)

	// Part 1: default --stall 45 with non-local, non-UTC timezone formatting (finding 1.2).
	t.Run("default_45m_and_round_step", func(t *testing.T) {
		dir := newScratchFactory(t)
		tAssign := time.Date(2026, 12, 11, 19, 41, 0, 0, time.UTC)
		zone := nonLocalZone(tAssign)
		wantClock := tAssign.In(zone).Format("15:04")
		eb := newEventBuilder(t, tAssign)
		eb.addItem(tAssign, "A", "walden-factory")
		eb.assign(tAssign, "A", "wf-spec", "design")
		eb.assign(tAssign, "", "wf-tester", "test")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1", "wf-tester\tw1:p2")

		clk := clocktest.New(tAssign)
		fk := &herdrtest.Fake{}
		fk.Set("wf-spec", "idle", 10, "w1:p1")
		fk.Set("wf-tester", "idle", 20, "w1:p2")

		h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{Herdr: fk, Zone: zone}, true)
		h.waitForAgent("wf-spec")
		h.waitForAgent("wf-tester")

		// At 44m (already advanced 400ms during waitForAgent): still 0 alerts.
		h.tick(43 * time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 0 {
			t.Fatalf("expected 0 alerts before 45m, got %+v", alerts)
		}

		// Cross 45m threshold.
		h.tick(2 * time.Minute) // clock-bound
		alerts := h.getAlerts()
		if len(alerts) != 2 {
			t.Fatalf("expected 2 alerts (item A design + round step test), got %+v", alerts)
		}
		var sawItem, sawRound bool
		for _, a := range alerts {
			text := a.title + " | " + a.body
			if strings.Contains(text, "wf-spec") && strings.Contains(text, "A") &&
				strings.Contains(text, "design") && strings.Contains(text, wantClock) &&
				strings.Contains(text, "45 min") {
				sawItem = true
			}
			if strings.Contains(text, "wf-tester") && strings.Contains(text, "test") &&
				strings.Contains(text, wantClock) && strings.Contains(text, "45 min") {
				sawRound = true
			}
		}
		if !sawItem || !sawRound {
			t.Fatalf("missing expected item/round stall alerts: %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	// Part 2: custom --stall 2 fires at 2 minutes.
	t.Run("custom_stall_2m", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 41, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-spec", "idle", 10, "w1:p1")

		h := startHarness(t, dir, clk, serve.Config{Stall: 2 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitForAgent("wf-spec")
		h.tick(time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 0 {
			t.Fatalf("expected 0 alerts at 1m, got %+v", alerts)
		}
		h.tick(time.Minute) // clock-bound
		alerts := h.getAlerts()
		if len(alerts) != 1 || !strings.Contains(alerts[0].body, "2 min") {
			t.Fatalf("expected 1 alert at 2m, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}

func TestServe_R3_AC4_AtMostOncePerFreeSpellAndAcrossRestart(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "A", "walden-factory")
	eb.assign(t0, "A", "wf-spec", "design")
	eb.writeLog(dir)
	writePanesFile(t, dir, "wf-spec\tw1:p1")

	clk := clocktest.New(t0)
	fk := &herdrtest.Fake{}
	fk.Set("wf-spec", "done", 300, "w1:p1")

	h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{Herdr: fk}, true)
	h.waitForAgent("wf-spec")

	h.tick(45 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 1 {
		t.Fatalf("expected 1 alert at 45m, got %+v", h.getAlerts())
	}

	// +90m: no repeat.
	h.tick(90 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 1 {
		t.Fatalf("expected no repeat after +90m, got %+v", h.getAlerts())
	}

	// done (300) -> idle (301) keeps the same free spell: no repeat.
	fk.Set("wf-spec", "idle", 301, "w1:p1")
	h.waitForAgent("wf-spec")
	h.tick(90 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 1 {
		t.Fatalf("done->idle must keep free spell without repeat, got %+v", h.getAlerts())
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop 1: %v", err)
	}

	// Restart with wf-spec still idle at 301: 0 additional notifications.
	h2 := startHarness(t, dir, clk, serve.Config{}, serve.Deps{Herdr: fk}, true)
	h2.waitForAgent("wf-spec")
	h2.tick(90 * time.Minute) // clock-bound
	if len(h2.getAlerts()) != 0 {
		t.Fatalf("restart with same spell must not re-notify, got %+v", h2.getAlerts())
	}
	if err := h2.stop(); err != nil {
		t.Fatalf("stop 2: %v", err)
	}
}

func TestServe_R3_AC5_NewFreeSpellAndReassignmentRenotify(t *testing.T) {
	scrubServeEnv(t)

	t.Run("idle_to_done_starts_new_spell", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-spec", "done", 300, "w1:p1")

		h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{Herdr: fk}, true)
		h.waitForAgent("wf-spec")
		h.tick(45 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("expected 1st alert, got %+v", h.getAlerts())
		}

		fk.Set("wf-spec", "idle", 301, "w1:p1")
		h.waitForAgent("wf-spec")
		// idle (301) -> done (302) starts a new free spell!
		fk.Set("wf-spec", "done", 302, "w1:p1")
		h.waitForAgent("wf-spec")

		h.tick(45 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 2 {
			t.Fatalf("idle->done must deliver 2nd alert after --stall, got %+v", h.getAlerts())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("new_step_assignment_notifies", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-spec", "idle", 10, "w1:p1")

		h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{Herdr: fk}, true)
		h.waitForAgent("wf-spec")
		h.tick(45 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("expected 1st alert for design, got %+v", h.getAlerts())
		}

		// Close A design and assign A tasks to wf-spec.
		eb.stepDone(clk.Now(), "wf-spec", "A", "design")
		eb.assign(clk.Now(), "A", "wf-spec", "tasks")
		eb.writeLog(dir)
		h.tick(time.Second) // clock-bound

		h.tick(45 * time.Minute) // clock-bound
		alerts := h.getAlerts()
		if len(alerts) != 2 || !strings.Contains(alerts[1].title+alerts[1].body, "tasks") {
			t.Fatalf("expected 2nd alert naming tasks, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}

func TestServe_R3_AC7_NoPollingExactTwoHerdrCallsPerAgent(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.writeLog(dir)
	writePanesFile(t, dir, "wf-a\tw1:p1", "wf-b\tw1:p2", "wf-c\tw1:p3")

	clk := clocktest.New(t0)
	fk := &herdrtest.Fake{}
	fk.Set("wf-a", "working", 1, "w1:p1")
	fk.Set("wf-b", "working", 1, "w1:p2")
	fk.Set("wf-c", "working", 1, "w1:p3")

	h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{Herdr: fk}, true)
	h.waitForAgent("wf-a")
	h.waitForAgent("wf-b")
	h.waitForAgent("wf-c")

	for i := 0; i < 6; i++ {
		h.tick(10 * time.Minute) // clock-bound
	}

	calls := fk.Calls()
	if len(calls) != 6 {
		t.Fatalf("expected exactly 6 Herdr calls (1 get + 1 wait per agent), got %d: %+v", len(calls), calls)
	}
	for _, c := range calls {
		if c.Method == "agent list" {
			t.Fatalf("unexpected agent list call: %+v", calls)
		}
	}
	for _, name := range []string{"wf-a", "wf-b", "wf-c"} {
		about := fk.About(name)
		if len(about) != 2 || about[0].Method != "agent get" || about[1].Method != "agent wait" {
			t.Fatalf("calls for %s = %+v, want [agent get, agent wait]", name, about)
		}
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
}

func TestServe_R3_AC8_DynamicPanesAddStartsWatching(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "B", "walden-factory")
	eb.assign(t0, "B", "wf-impl2", "implementation")
	eb.writeLog(dir)
	writePanesFile(t, dir, "wf-spec\tw1:p1")

	clk := clocktest.New(t0)
	fk := &herdrtest.Fake{}
	fk.Set("wf-spec", "working", 1, "w1:p1")
	fk.Set("wf-impl2", "idle", 5, "w1:p2")

	h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
	h.waitForAgent("wf-spec")
	if len(fk.About("wf-impl2")) != 0 {
		t.Fatalf("wf-impl2 should not be watched before panes.tsv append")
	}

	// Dynamically append wf-impl2 to state/panes.tsv.
	writePanesFile(t, dir, "wf-spec\tw1:p1", "wf-impl2\tw1:p2")
	h.tick(200 * time.Millisecond)
	h.waitForAgent("wf-impl2")

	// Fast startup: already-live agent takes exact 1 AgentGet + 1 AgentWait (0 retries, 0 agent list).
	about := fk.About("wf-impl2")
	if len(about) != 2 || about[0].Method != "agent get" || about[1].Method != "agent wait" {
		t.Fatalf("expected exact 1 agent get + 1 agent wait for fast startup, got %+v", about)
	}
	for _, c := range fk.Calls() {
		if c.Method == "agent list" {
			t.Fatalf("unexpected agent list call during fast startup: %+v", c)
		}
	}

	h.tick(10 * time.Minute) // clock-bound
	alerts := h.getAlerts()
	if len(alerts) != 1 || !strings.Contains(alerts[0].title, "wf-impl2") {
		t.Fatalf("expected stall alert for dynamically added wf-impl2, got %+v", alerts)
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
}

func TestServe_R3_AC9_DynamicPanesRemoveAndPaneChange(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "B", "walden-factory")
	eb.assign(t0, "B", "wf-impl2", "implementation")
	eb.writeLog(dir)
	writePanesFile(t, dir, "wf-impl2\tw1:p2")

	clk := clocktest.New(t0)
	fk := &herdrtest.Fake{}
	fk.Set("wf-impl2", "idle", 5, "w1:p2")

	h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
	h.waitForAgent("wf-impl2")

	// Remove wf-impl2 from panes.tsv: AgentWait must cancel cleanly and 0 alerts may fire.
	writePanesFile(t, dir)
	h.tick(200 * time.Millisecond)
	if fk.Blocked("wf-impl2") {
		t.Fatalf("wf-impl2 AgentWait should be canceled after removal from panes.tsv")
	}
	h.tick(30 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 0 {
		t.Fatalf("removed agent must produce 0 alerts, got %+v", h.getAlerts())
	}

	// Finding 0.6: agent stops on pane A (moved pane), then panes.tsv updates directly to pane B -> re-watched.
	fk.Set("wf-impl2", "idle", 6, "w1:p9")
	writePanesFile(t, dir, "wf-impl2\tw1:p2") // mismatch with Herdr's w1:p9 -> agentStopped["wf-impl2"]="w1:p2"
	beforeMove := h.loopCount()
	h.tick(200 * time.Millisecond)
	h.waitLoops(beforeMove + 2)

	// Now panes.tsv updates to w1:p9 -> agentStopped cleared, re-watched, and alerts after --stall.
	writePanesFile(t, dir, "wf-impl2\tw1:p9")
	h.tick(200 * time.Millisecond)
	h.waitForAgent("wf-impl2")
	h.tick(10 * time.Minute) // clock-bound
	alerts := h.getAlerts()
	if len(alerts) != 1 || !strings.Contains(alerts[0].title, "wf-impl2") {
		t.Fatalf("expected alert after pane update to w1:p9, got %+v", alerts)
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
}

func TestServe_R3_AC10_HerdrMissingAndPerAgentFailureIsolation(t *testing.T) {
	scrubServeEnv(t)

	t.Run("herdr_not_installed", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.askQuestion(t0, 1, "A", "operator", true)
		eb.mergeRequested(t0, "A", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{Err: exec.ErrNotFound}

		h := startHarness(t, dir, clk, serve.Config{Stall: 5 * time.Minute, QuestionAge: 10 * time.Minute, MergeAge: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitUntil(func() bool {
			return strings.Contains(strings.ToLower(h.stderr.String()), "herdr")
		}, "herdr not-installed warning")
		h.tick(200 * time.Millisecond)
		callsAfterFail := len(fk.Calls())
		if callsAfterFail == 0 {
			t.Fatalf("expected at least 1 initial Herdr call before ErrNotFound")
		}

		// Advance past stall & R4 limits across multiple ticks.
		h.tick(10 * time.Minute) // clock-bound
		h.tick(10 * time.Minute) // clock-bound
		if got := len(fk.Calls()); got != callsAfterFail {
			t.Fatalf("expected no further Herdr calls after ErrNotFound (%d -> %d)", callsAfterFail, got)
		}
		if !strings.Contains(strings.ToLower(h.stderr.String()), "herdr") {
			t.Fatalf("stderr missing Herdr warning: %q", h.stderr.String())
		}
		alerts := h.getAlerts()
		if len(alerts) != 2 {
			t.Fatalf("expected 2 R4 alerts (question + merge) and 0 stall alerts, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("per_agent_failure_keeps_other_agent_and_r4", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.addItem(t0, "C", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.assign(t0, "C", "wf-rev", "review")
		eb.askQuestion(t0, 1, "A", "operator", true)
		eb.mergeRequested(t0, "C", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1", "wf-rev\tw1:p2")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		// Start wf-spec healthy (so it gets an active spell), then fail wf-spec before --stall to prove watch.Lose!
		fk.Set("wf-spec", "idle", 1, "w1:p1")
		fk.Set("wf-rev", "idle", 2, "w1:p2")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute, QuestionAge: 10 * time.Minute, MergeAge: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitForAgent("wf-spec")
		h.waitForAgent("wf-rev")

		fk.Fail("wf-spec")
		h.waitUntil(func() bool {
			return strings.Contains(h.stderr.String(), "wf-spec")
		}, "wf-spec failure warning")
		h.tick(200 * time.Millisecond)
		specCallsAfterFail := len(fk.About("wf-spec"))

		// Advance past 10m across multiple ticks: wf-spec must produce 0 alerts and 0 further calls.
		h.tick(10 * time.Minute) // clock-bound
		h.tick(10 * time.Minute) // clock-bound

		if got := len(fk.About("wf-spec")); got != specCallsAfterFail {
			t.Fatalf("wf-spec received further Herdr calls after failure (%d -> %d)", specCallsAfterFail, got)
		}
		stderr := h.stderr.String()
		if !strings.Contains(strings.ToLower(stderr), "herdr") || !strings.Contains(stderr, "wf-spec") {
			t.Fatalf("stderr should warn naming herdr and wf-spec: %q", stderr)
		}
		alerts := h.getAlerts()
		if len(alerts) != 3 {
			t.Fatalf("expected 3 alerts (wf-rev stall + question + merge, 0 for wf-spec), got %+v", alerts)
		}
		for _, a := range alerts {
			if strings.Contains(a.title+a.body, "wf-spec") {
				t.Fatalf("failed agent wf-spec must not emit stall alert (missing watch.Lose?): %+v", alerts)
			}
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("moved_pane_no_hot_loop", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-spec", "working", 1, "w1:p1")

		h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{Herdr: fk}, true)
		h.waitForAgent("wf-spec")

		// Move agent to another pane -> watchAgent exits immediately without hot-looping.
		fk.Set("wf-spec", "idle", 2, "w1:p99")
		h.waitUntil(func() bool { return !fk.Blocked("wf-spec") }, "wf-spec watchAgent exit after pane move")
		h.tick(200 * time.Millisecond)
		callsAfterMove := len(fk.About("wf-spec"))
		for i := 0; i < 5; i++ {
			h.tick(time.Minute) // clock-bound
		}
		if got := len(fk.About("wf-spec")); got != callsAfterMove {
			t.Fatalf("moved pane busy-spun Herdr calls (%d -> %d)", callsAfterMove, got)
		}
		if h.stderr.String() != "" {
			t.Fatalf("moved pane should not warn on stderr: %q", h.stderr.String())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	// Finding 1.3: ErrTimeout retries silently without extra AgentGet and delivers stall alert.
	t.Run("err_timeout_retries_silently", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		var getCalls, waitCalls atomic.Int32
		idleReturned := make(chan struct{})
		stub := &scriptedHerdr{
			Fake: &herdrtest.Fake{},
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				getCalls.Add(1)
				return herdr.Agent{Name: name, PaneID: "w1:p1", Status: "working", Change: 1}, nil
			},
			waitFn: func(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
				n := waitCalls.Add(1)
				if n == 1 {
					return herdr.Agent{}, herdr.ErrTimeout
				}
				if n == 2 {
					close(idleReturned)
					return herdr.Agent{Name: name, PaneID: "w1:p1", Status: "idle", Change: 2}, nil
				}
				<-ctx.Done()
				return herdr.Agent{}, ctx.Err()
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 5 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		select {
		case <-idleReturned:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("timed out waiting for AgentWait retry after ErrTimeout")
		}
		h.waitUntil(func() bool { return waitCalls.Load() >= 3 }, "watchAgent parked on 3rd wait")
		h.tick(200 * time.Millisecond)
		h.tick(5 * time.Minute) // clock-bound

		if got := getCalls.Load(); got != 1 {
			t.Fatalf("expected 1 AgentGet call total across ErrTimeout retry, got %d", got)
		}
		if h.stderr.String() != "" {
			t.Fatalf("ErrTimeout must not warn on stderr: %q", h.stderr.String())
		}
		if alerts := h.getAlerts(); len(alerts) != 1 || !strings.Contains(alerts[0].title, "wf-spec") {
			t.Fatalf("expected stall alert after ErrTimeout retry, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	// Finding 1.3: ErrNotFound clears spell silently (0 warnings, 0 stall alerts, 0 further calls).
	t.Run("err_not_found_clears_spell_silently", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		var totalCalls atomic.Int32
		waitDone := make(chan struct{})
		stub := &scriptedHerdr{
			Fake: &herdrtest.Fake{},
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				totalCalls.Add(1)
				return herdr.Agent{Name: name, PaneID: "w1:p1", Status: "idle", Change: 1}, nil
			},
			waitFn: func(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
				totalCalls.Add(1)
				close(waitDone)
				return herdr.Agent{}, herdr.ErrNotFound
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 5 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		select {
		case <-waitDone:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("timed out waiting for AgentWait ErrNotFound")
		}
		h.tick(200 * time.Millisecond)
		callsAfter := totalCalls.Load()
		h.tick(10 * time.Minute) // clock-bound
		h.tick(10 * time.Minute) // clock-bound

		if h.stderr.String() != "" {
			t.Fatalf("ErrNotFound must not warn on stderr: %q", h.stderr.String())
		}
		if len(h.getAlerts()) != 0 {
			t.Fatalf("ErrNotFound must clear spell with 0 stall alerts, got %+v", h.getAlerts())
		}
		if got := totalCalls.Load(); got != callsAfter {
			t.Fatalf("expected 0 further Herdr calls after ErrNotFound (%d -> %d)", callsAfter, got)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	// Finding 1.3: AgentWait error clarified by AgentGet returning moved pane exits cleanly without warning or hot loop.
	t.Run("agent_wait_error_clarified_by_moved_pane", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		var getCalls, waitCalls atomic.Int32
		clarified := make(chan struct{})
		stub := &scriptedHerdr{
			Fake: &herdrtest.Fake{},
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				n := getCalls.Add(1)
				if n == 1 {
					return herdr.Agent{Name: name, PaneID: "w1:p1", Status: "working", Change: 1}, nil
				}
				if n == 2 {
					close(clarified)
				}
				return herdr.Agent{Name: name, PaneID: "w1:p99", Status: "idle", Change: 2}, nil
			},
			waitFn: func(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
				waitCalls.Add(1)
				return herdr.Agent{}, errors.New("wait aborted because pane moved")
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 5 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		select {
		case <-clarified:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("timed out waiting for clarifying AgentGet after AgentWait error")
		}
		h.tick(200 * time.Millisecond)
		for i := 0; i < 4; i++ {
			h.tick(2 * time.Minute) // clock-bound
		}

		if h.stderr.String() != "" {
			t.Fatalf("moved pane after AgentWait error must not warn on stderr: %q", h.stderr.String())
		}
		if got := waitCalls.Load(); got != 1 {
			t.Fatalf("watchAgent must exit after 1 AgentWait on clarified moved pane, got %d wait calls", got)
		}
		if got := getCalls.Load(); got != 2 {
			t.Fatalf("expected 2 AgentGet calls (initial + clarifying), got %d", got)
		}
		if len(h.getAlerts()) != 0 {
			t.Fatalf("moved pane must produce 0 stall alerts, got %+v", h.getAlerts())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}

func TestServe_R3_AC12_RoundResumeRestartsStallInServeRun(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "A", "walden-factory")
	eb.assign(t0, "A", "wf-spec", "design")
	eb.writeLog(dir)
	writePanesFile(t, dir, "wf-spec\tw1:p1")

	clk := clocktest.New(t0)
	fk := &herdrtest.Fake{}
	fk.Set("wf-spec", "idle", 1, "w1:p1")

	h := startHarness(t, dir, clk, serve.Config{Stall: 45 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
	h.waitForAgent("wf-spec")

	// Hold round at +5m, wait 90m while held -> 0 alerts.
	h.tick(5 * time.Minute) // clock-bound
	eb.hold(clk.Now())
	eb.writeLog(dir)
	h.tick(90 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 0 {
		t.Fatalf("expected 0 alerts while held, got %+v", h.getAlerts())
	}

	// Resume round -> serve.Run must call watch.Log(state, LastResumeSeq(events), now).
	eb.resume(clk.Now())
	eb.writeLog(dir)
	h.tick(time.Second) // clock-bound
	if len(h.getAlerts()) != 0 {
		t.Fatalf("expected 0 alerts immediately on resume, got %+v", h.getAlerts())
	}

	// At resume+44m: still 0 alerts.
	h.tick(44 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 0 {
		t.Fatalf("expected 0 alerts at resume+44m, got %+v", h.getAlerts())
	}

	// Clean restart at resume+44m: persisted Resumed/Floor must NOT shift forward!
	if err := h.stop(); err != nil {
		t.Fatalf("stop 1: %v", err)
	}
	h2 := startHarness(t, dir, clk, serve.Config{Stall: 45 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
	h2.waitForAgent("wf-spec")

	// Advance remaining 1m -> alert fires right at resume+45m.
	h2.tick(time.Minute) // clock-bound
	alerts := h2.getAlerts()
	if len(alerts) != 1 || !strings.Contains(alerts[0].title, "wf-spec") {
		t.Fatalf("expected 1 stall alert at resume+45m, got %+v", alerts)
	}
	if err := h2.stop(); err != nil {
		t.Fatalf("stop 2: %v", err)
	}
}

func TestServe_R4_AC1_BlockingQuestionNotification(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "A", "walden-factory")
	eb.askQuestion(t0, 1, "A", "operator", true)
	eb.askQuestion(t0, 2, "", "assistant", true)
	eb.writeLog(dir)

	clk := clocktest.New(t0)
	h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{}, true)
	h.tick(29 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 0 {
		t.Fatalf("expected 0 alerts at 29m, got %+v", h.getAlerts())
	}
	h.tick(time.Minute) // clock-bound
	alerts := h.getAlerts()
	if len(alerts) != 2 {
		t.Fatalf("expected 2 blocking question alerts at 30m, got %+v", alerts)
	}
	q1 := alerts[0].title + " | " + alerts[0].body
	if !strings.Contains(q1, "1") || !strings.Contains(q1, "operator") || !strings.Contains(q1, "A") || !strings.Contains(q1, "30 min") {
		t.Fatalf("question 1 text mismatch: %q", q1)
	}
	q2 := alerts[1].title + " | " + alerts[1].body
	if !strings.Contains(q2, "2") || !strings.Contains(q2, "assistant") || strings.Contains(q2, "item ") || !strings.Contains(q2, "30 min") {
		t.Fatalf("round-level question 2 text mismatch: %q", q2)
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}

	// Custom --question-age 5 fires at 5m.
	dir2 := newScratchFactory(t)
	eb2 := newEventBuilder(t, t0)
	eb2.askQuestion(t0, 1, "", "operator", true)
	eb2.writeLog(dir2)
	clk2 := clocktest.New(t0)
	h2 := startHarness(t, dir2, clk2, serve.Config{QuestionAge: 5 * time.Minute}, serve.Deps{}, true) // clock-bound
	h2.tick(4 * time.Minute)                                                                          // clock-bound
	if len(h2.getAlerts()) != 0 {
		t.Fatalf("expected 0 alerts at 4m, got %+v", h2.getAlerts())
	}
	h2.tick(time.Minute) // clock-bound
	if alerts2 := h2.getAlerts(); len(alerts2) != 1 || !strings.Contains(alerts2[0].body, "5 min") {
		t.Fatalf("expected 1 alert at 5m, got %+v", alerts2)
	}
	if err := h2.stop(); err != nil {
		t.Fatalf("stop 2: %v", err)
	}
}

func TestServe_R4_AC3_BlockingQuestionAtMostOnceAcrossRestart(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "A", "walden-factory")
	eb.askQuestion(t0, 1, "A", "operator", true)
	eb.writeLog(dir)

	clk := clocktest.New(t0)
	h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{}, true)
	h.tick(30 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 1 {
		t.Fatalf("expected 1 alert at 30m, got %+v", h.getAlerts())
	}
	h.tick(90 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 1 {
		t.Fatalf("expected no repeat after +90m, got %+v", h.getAlerts())
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop 1: %v", err)
	}

	h2 := startHarness(t, dir, clk, serve.Config{}, serve.Deps{}, true)
	h2.tick(90 * time.Minute) // clock-bound
	if len(h2.getAlerts()) != 0 {
		t.Fatalf("restart must not re-notify same question, got %+v", h2.getAlerts())
	}
	if err := h2.stop(); err != nil {
		t.Fatalf("stop 2: %v", err)
	}
}

func TestServe_R4_AC4_OpenMergeRequestNotification(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "B", "walden-factory")
	eb.addItemRepos(t0, "M", "walden-factory", "walden")
	eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
	eb.mergeRequested(t0, "M", "walden-factory", "1111111", "2222222")
	eb.mergeRequested(t0, "M", "walden", "3333333", "4444444")
	eb.writeLog(dir)

	clk := clocktest.New(t0)
	h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{}, true)
	h.tick(29 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 0 {
		t.Fatalf("expected 0 alerts at 29m, got %+v", h.getAlerts())
	}
	h.tick(time.Minute) // clock-bound
	alerts := h.getAlerts()
	if len(alerts) != 3 {
		t.Fatalf("expected 3 merge alerts (B/wf, M/wf, M/walden), got %+v", alerts)
	}
	joined := ""
	for _, a := range alerts {
		joined += a.title + " | " + a.body + "\n"
	}
	for _, want := range []string{"B (walden-factory)", "M (walden-factory)", "M (walden)", "30 min"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("alerts missing %q:\n%s", want, joined)
		}
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop 1: %v", err)
	}

	// Custom --merge-age 10 fires at 10m.
	dir2 := newScratchFactory(t)
	eb2 := newEventBuilder(t, t0)
	eb2.addItem(t0, "B", "walden-factory")
	eb2.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
	eb2.writeLog(dir2)
	clk2 := clocktest.New(t0)
	h2 := startHarness(t, dir2, clk2, serve.Config{MergeAge: 10 * time.Minute}, serve.Deps{}, true) // clock-bound
	h2.tick(9 * time.Minute)                                                                        // clock-bound
	if len(h2.getAlerts()) != 0 {
		t.Fatalf("expected 0 alerts at 9m, got %+v", h2.getAlerts())
	}
	h2.tick(time.Minute) // clock-bound
	if alerts2 := h2.getAlerts(); len(alerts2) != 1 || !strings.Contains(alerts2[0].body, "10 min") {
		t.Fatalf("expected 1 alert at 10m, got %+v", alerts2)
	}
	if err := h2.stop(); err != nil {
		t.Fatalf("stop 2: %v", err)
	}
}

func TestServe_R4_AC6_MergeRequestRecheckAndRestartAtMostOnce(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "B", "walden-factory")
	eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
	eb.writeLog(dir)

	clk := clocktest.New(t0)
	h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{}, true)
	h.tick(30 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 1 {
		t.Fatalf("expected 1 merge alert, got %+v", h.getAlerts())
	}

	// Append re-checked merge.requested against newer integration head.
	eb.mergeRequested(clk.Now(), "B", "walden-factory", "1111111", "9999999")
	eb.writeLog(dir)
	h.tick(45 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 1 {
		t.Fatalf("re-checked merge.requested must not re-notify, got %+v", h.getAlerts())
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop 1: %v", err)
	}

	h2 := startHarness(t, dir, clk, serve.Config{}, serve.Deps{}, true)
	h2.tick(45 * time.Minute) // clock-bound
	if len(h2.getAlerts()) != 0 {
		t.Fatalf("restart must not re-notify same open merge request, got %+v", h2.getAlerts())
	}
	if err := h2.stop(); err != nil {
		t.Fatalf("stop 2: %v", err)
	}
}

func TestServe_R4_AC8_EventLogWatchIndependentOfHerdrAndCursors(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "B", "walden-factory")
	eb.askQuestion(t0, 1, "B", "operator", true)
	eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
	eb.writeLog(dir)
	// No state/panes.tsv and no state/cursors/.

	clk := clocktest.New(t0)
	fk := &herdrtest.Fake{}
	h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{Herdr: fk}, true)
	h.tick(30 * time.Minute) // clock-bound

	if len(fk.Calls()) != 0 {
		t.Fatalf("expected 0 Herdr calls, got %+v", fk.Calls())
	}
	if _, err := os.Stat(filepath.Join(dir, "state", "cursors")); !os.IsNotExist(err) {
		t.Fatalf("state/cursors must remain absent, stat err=%v", err)
	}
	if alerts := h.getAlerts(); len(alerts) != 2 {
		t.Fatalf("expected 2 R4 alerts without Herdr/panes/cursors, got %+v", alerts)
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
}

func TestServe_R4_AC10_RoundResumeRestartsQuestionAndMergeInServeRun(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "B", "walden-factory")
	eb.askQuestion(t0, 1, "B", "operator", true)
	eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
	eb.writeLog(dir)

	clk := clocktest.New(t0)
	h := startHarness(t, dir, clk, serve.Config{QuestionAge: 30 * time.Minute, MergeAge: 30 * time.Minute}, serve.Deps{}, true) // clock-bound
	h.tick(5 * time.Minute)                                                                                                     // clock-bound

	eb.hold(clk.Now())
	eb.writeLog(dir)
	h.tick(90 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 0 {
		t.Fatalf("expected 0 alerts during hold, got %+v", h.getAlerts())
	}

	eb.resume(clk.Now())
	eb.writeLog(dir)
	h.tick(time.Second) // clock-bound
	if len(h.getAlerts()) != 0 {
		t.Fatalf("expected 0 alerts immediately at resume, got %+v", h.getAlerts())
	}

	h.tick(29 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 0 {
		t.Fatalf("expected 0 alerts at resume+29m, got %+v", h.getAlerts())
	}

	// Clean restart at resume+29m: persisted Resumed/Floor must stay anchored at resumeObserved.
	if err := h.stop(); err != nil {
		t.Fatalf("stop 1: %v", err)
	}
	h2 := startHarness(t, dir, clk, serve.Config{QuestionAge: 30 * time.Minute, MergeAge: 30 * time.Minute}, serve.Deps{}, true) // clock-bound
	h2.tick(time.Minute)                                                                                                         // clock-bound
	if alerts := h2.getAlerts(); len(alerts) != 2 {
		t.Fatalf("expected both question and merge alerts at resume+30m, got %+v", alerts)
	}
	if err := h2.stop(); err != nil {
		t.Fatalf("stop 2: %v", err)
	}
}

func TestServe_R5_AC1_AtomicWatchStatePersistence(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "B", "walden-factory")
	eb.askQuestion(t0, 1, "B", "operator", true)
	eb.writeLog(dir)

	clk := clocktest.New(t0)
	h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{}, true)
	h.tick(30 * time.Minute) // clock-bound
	if len(h.getAlerts()) != 1 {
		t.Fatalf("expected 1 alert, got %+v", h.getAlerts())
	}

	raw, err := os.ReadFile(filepath.Join(dir, "state", "serve-watch.json"))
	if err != nil {
		t.Fatalf("read serve-watch.json: %v", err)
	}
	w, err := serve.ReadWatchState(raw)
	if err != nil {
		t.Fatalf("ReadWatchState failed: %v", err)
	}
	if !w.Questions[1] {
		t.Fatalf("question 1 not recorded in serve-watch.json: %s", string(raw))
	}

	entries, err := os.ReadDir(filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp.") {
			t.Fatalf("leftover temp file in state/: %s", e.Name())
		}
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
}

func TestServe_R5_AC2_CorruptWatchStateRecovery(t *testing.T) {
	scrubServeEnv(t)

	for _, tc := range []struct {
		name string
		raw  string
	}{
		{name: "malformed_json", raw: "{{"},
		{name: "invalid_schema", raw: `{"version":99}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := newScratchFactory(t)
			t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
			eb := newEventBuilder(t, t0)
			eb.addItem(t0, "B", "walden-factory")
			eb.askQuestion(t0, 1, "B", "operator", true)
			eb.writeLog(dir)
			if err := os.WriteFile(filepath.Join(dir, "state", "serve-watch.json"), []byte(tc.raw), 0o644); err != nil {
				t.Fatal(err)
			}

			clk := clocktest.New(t0)
			h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{}, true)
			if !strings.Contains(h.stderr.String(), "state/serve-watch.json") {
				t.Fatalf("expected warning naming state/serve-watch.json, got %q", h.stderr.String())
			}
			h.tick(30 * time.Minute) // clock-bound
			if len(h.getAlerts()) != 1 {
				t.Fatalf("expected due alert after recovery, got %+v", h.getAlerts())
			}
			if err := h.stop(); err != nil {
				t.Fatalf("stop 1: %v", err)
			}

			// File must now be valid and subsequent restart emits zero warnings.
			raw, err := os.ReadFile(filepath.Join(dir, "state", "serve-watch.json"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := serve.ReadWatchState(raw); err != nil {
				t.Fatalf("overwritten serve-watch.json invalid: %v", err)
			}

			h2 := startHarness(t, dir, clk, serve.Config{}, serve.Deps{}, true)
			h2.tick(200 * time.Millisecond)
			if h2.stderr.String() != "" {
				t.Fatalf("expected zero warnings on clean restart, got %q", h2.stderr.String())
			}
			if err := h2.stop(); err != nil {
				t.Fatalf("stop 2: %v", err)
			}
		})
	}

	// Finding 1.4: strict ReadWatchState schema validation rejects all invalid shapes.
	t.Run("strict_schema_rejections", func(t *testing.T) {
		badPayloads := []struct {
			name string
			raw  string
		}{
			{name: "unknown_field", raw: `{"version":1,"extra":true}`},
			{name: "trailing_json", raw: `{"version":1}{}`},
			{name: "invalid_agent_status", raw: `{"version":1,"agents":{"wf-spec":{"last":"bogus"}}}`},
			{name: "negative_resumed", raw: `{"version":1,"resumed":-1}`},
			{name: "non_positive_step_seq", raw: `{"version":1,"agents":{"wf-spec":{"last":"idle","spell":{"changes":[1],"steps":{"0":"2026-12-11T20:00:00Z"},"reported":{}}}}}`},
			{name: "non_positive_reported_seq", raw: `{"version":1,"agents":{"wf-spec":{"last":"idle","spell":{"changes":[1],"steps":{},"reported":{"0":true}}}}}`},
			{name: "non_positive_question", raw: `{"version":1,"questions":[0]}`},
			{name: "merge_empty_item", raw: `{"version":1,"merges":[{"item":"","repo":"walden-factory","first_request_seq":1}]}`},
			{name: "merge_empty_repo", raw: `{"version":1,"merges":[{"item":"B","repo":"","first_request_seq":1}]}`},
			{name: "merge_non_positive_seq", raw: `{"version":1,"merges":[{"item":"B","repo":"walden-factory","first_request_seq":0}]}`},
		}
		for _, tc := range badPayloads {
			if _, err := serve.ReadWatchState([]byte(tc.raw)); err == nil {
				t.Errorf("%s: ReadWatchState unexpectedly accepted %s", tc.name, tc.raw)
			}
		}
	})
}

func TestServe_R5_AC3_LogResilience(t *testing.T) {
	scrubServeEnv(t)

	t.Run("missing_then_cut_then_valid", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		clk := clocktest.New(t0)

		// Start before board/events.jsonl exists.
		h := startHarness(t, dir, clk, serve.Config{MergeAge: 10 * time.Minute}, serve.Deps{}, true) // clock-bound
		h.tick(time.Minute)                                                                          // clock-bound
		if h.stderr.String() != "" {
			t.Fatalf("missing log should not warn: %q", h.stderr.String())
		}

		// Write a cut trailing line (no newline): ignored without warning.
		logPath := filepath.Join(dir, "board", "events.jsonl")
		if err := os.WriteFile(logPath, []byte(`{"seq":1,"type":"log.opened"`), 0o644); err != nil {
			t.Fatal(err)
		}
		h.tick(time.Minute) // clock-bound
		if h.stderr.String() != "" {
			t.Fatalf("cut trailing line should not warn: %q", h.stderr.String())
		}

		// Replace with valid log containing a merge request.
		eb := newEventBuilder(t, clk.Now())
		eb.addItem(clk.Now(), "B", "walden-factory")
		eb.mergeRequested(clk.Now(), "B", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)
		h.tick(10 * time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 1 || !strings.Contains(alerts[0].title, "B") {
			t.Fatalf("expected merge alert after valid log written, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("corrupt_warns_once_then_repairs", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		logPath := filepath.Join(dir, "board", "events.jsonl")
		if err := os.WriteFile(logPath, []byte("not-json-at-all\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{MergeAge: 10 * time.Minute}, serve.Deps{}, true) // clock-bound
		h.tick(time.Minute)                                                                          // clock-bound
		h.tick(time.Minute)                                                                          // clock-bound
		h.tick(time.Minute)                                                                          // clock-bound

		stderr := h.stderr.String()
		warns := strings.Count(stderr, "factory serve: warning:")
		if warns != 1 || !strings.Contains(stderr, "board/events.jsonl") {
			t.Fatalf("expected exactly 1 fault warning naming board/events.jsonl, got %d in %q", warns, stderr)
		}

		// Repair log -> R4 resumes and delivers merge alert.
		eb := newEventBuilder(t, clk.Now())
		eb.addItem(clk.Now(), "B", "walden-factory")
		eb.mergeRequested(clk.Now(), "B", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)
		h.tick(10 * time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 1 {
			t.Fatalf("expected 1 alert after repair, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	// Finding 1.5: corrupt a previously valid log (logLoaded==true), then repair to the EXACT same size and ModTime as logInfo.
	t.Run("valid_then_corrupt_then_same_size_same_mtime_repair", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "B", "walden-factory")
		eb.askQuestion(t0, 1, "B", "operator", false) // non-blocking initially ("blocking":false -> 16 bytes)
		eb.writeLog(dir)

		logPath := filepath.Join(dir, "board", "events.jsonl")
		origBytes, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		fixedMtime := time.Date(2026, 12, 11, 20, 1, 0, 0, time.UTC)
		if err := os.Chtimes(logPath, fixedMtime, fixedMtime); err != nil {
			t.Fatal(err)
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{QuestionAge: 10 * time.Minute}, serve.Deps{}, true) // clock-bound
		h.tick(200 * time.Millisecond)                                                                  // logLoaded is now true, logInfo caches (len(origBytes), fixedMtime)

		// Corrupt with a different size so pollLog reads it, sets logFault=true, keeping logInfo=(len(origBytes), fixedMtime).
		if err := os.WriteFile(logPath, []byte("not-json\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		h.tick(200 * time.Millisecond)
		if !strings.Contains(h.stderr.String(), "board/events.jsonl") {
			t.Fatalf("expected fault warning on corrupt log, got %q", h.stderr.String())
		}

		// Repair with blocking=true padded by 1 space so len(repairedBytes) == len(origBytes) AND ModTime == fixedMtime!
		repairedBytes := bytes.Replace(origBytes, []byte(`"blocking":false`), []byte(`"blocking":true `), 1)
		if len(repairedBytes) != len(origBytes) || bytes.Equal(repairedBytes, origBytes) {
			t.Fatalf("failed constructing same-size repaired log (orig=%d rep=%d)", len(origBytes), len(repairedBytes))
		}
		if err := os.WriteFile(logPath, repairedBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(logPath, fixedMtime, fixedMtime); err != nil {
			t.Fatal(err)
		}
		h.tick(10 * time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 1 || !strings.Contains(alerts[0].title, "Blocking question 1") {
			t.Fatalf("pollLog failed to bypass stat cache during logFault on same-size/same-mtime repair: %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}

type fileSnap struct {
	data  []byte
	mtime time.Time
}

func snapFile(t *testing.T, p string) fileSnap {
	t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return fileSnap{data: data, mtime: info.ModTime()}
}

func TestServe_R5_AC4_NeverModifiesBoardOrCursors(t *testing.T) {
	scrubServeEnv(t)

	for _, enabled := range []bool{false, true} {
		name := "disabled"
		if enabled {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			scrubServeEnv(t)
			dir := newScratchFactory(t)
			t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
			eb := newEventBuilder(t, t0)
			eb.addItem(t0, "B", "walden-factory")
			eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
			eb.writeLog(dir)

			statusPath := filepath.Join(dir, "board", "STATUS.md")
			if err := os.WriteFile(statusPath, []byte("# STATUS\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			cursorPath := filepath.Join(dir, "state", "cursors", "wf-orchestrator.cursor")
			if err := os.MkdirAll(filepath.Dir(cursorPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(cursorPath, []byte("2\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			if enabled {
				col := telemetrytest.NewCollector(t)
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
			}

			logPath := filepath.Join(dir, "board", "events.jsonl")
			beforeLog := snapFile(t, logPath)
			beforeStatus := snapFile(t, statusPath)
			beforeCursor := snapFile(t, cursorPath)

			clk := clocktest.New(t0)
			h := startHarness(t, dir, clk, serve.Config{MergeAge: 10 * time.Minute}, serve.Deps{}, true) // clock-bound
			h.tick(10 * time.Minute)                                                                     // clock-bound
			if len(h.getAlerts()) != 1 {
				t.Fatalf("expected 1 merge alert, got %+v", h.getAlerts())
			}
			if err := h.stop(); err != nil {
				t.Fatalf("stop: %v", err)
			}

			if !reflect.DeepEqual(beforeLog, snapFile(t, logPath)) {
				t.Fatalf("board/events.jsonl was modified")
			}
			if !reflect.DeepEqual(beforeStatus, snapFile(t, statusPath)) {
				t.Fatalf("board/STATUS.md was modified")
			}
			if !reflect.DeepEqual(beforeCursor, snapFile(t, cursorPath)) {
				t.Fatalf("state/cursors/wf-orchestrator.cursor was modified")
			}
		})
	}
}

func TestServe_R5_AC5_NotifierFailureAndSilentMode(t *testing.T) {
	// Run 1: FACTORY_NOTIFY_SILENT unset + HERDR_ENV=1 + failing Herdr & Desktop with real notify.Send (Deps.Notify == nil).
	t.Run("non_silent_failing_notifiers", func(t *testing.T) {
		scrubServeEnv(t)
		t.Setenv("HERDR_ENV", "1")
		if err := os.Unsetenv("FACTORY_NOTIFY_SILENT"); err != nil {
			t.Fatal(err)
		}

		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "B", "walden-factory")
		eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{Err: errors.New("herdr notify failed")}
		desk := &failingDesktop{}

		// captureAlerts=false -> Deps.Notify == nil -> uses real notify.Send!
		h := startHarness(t, dir, clk, serve.Config{MergeAge: 10 * time.Minute}, serve.Deps{Herdr: fk, Desktop: desk}, false) // clock-bound
		h.tick(10 * time.Minute)                                                                                              // clock-bound

		if got := desk.osaCalls.Load(); got != 1 {
			t.Fatalf("expected OSAScript called once, got %d", got)
		}
		if got := desk.notifySendCalls.Load(); got != 1 {
			t.Fatalf("expected NotifySend called once, got %d", got)
		}
		herdrNotifyCalls := 0
		for _, c := range fk.Calls() {
			if c.Method == "notification show" {
				herdrNotifyCalls++
			}
		}
		if herdrNotifyCalls != 1 {
			t.Fatalf("expected Herdr NotifySound called once, got %d (calls=%+v)", herdrNotifyCalls, fk.Calls())
		}

		logPath := filepath.Join(dir, "state", "notifications.log")
		raw, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("read notifications.log: %v", err)
		}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(lines) != 1 || !strings.Contains(lines[0], "B") || !strings.Contains(lines[0], "walden-factory") {
			t.Fatalf("unexpected notifications.log: %q", string(raw))
		}

		// Advance another --merge-age: serve stays alive and adds 0 lines.
		h.tick(10 * time.Minute) // clock-bound
		raw2, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw2) != string(raw) {
			t.Fatalf("duplicate notification written after failure:\nbefore: %q\nafter: %q", string(raw), string(raw2))
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	// Run 2: FACTORY_NOTIFY_SILENT=1 with real notify.Send -> 0 external calls, 1 log line, no repeat.
	t.Run("silent_mode", func(t *testing.T) {
		scrubServeEnv(t)
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("FACTORY_NOTIFY_SILENT", "1")

		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "B", "walden-factory")
		eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{Err: errors.New("herdr notify failed")}
		desk := &failingDesktop{}

		h := startHarness(t, dir, clk, serve.Config{MergeAge: 10 * time.Minute}, serve.Deps{Herdr: fk, Desktop: desk}, false) // clock-bound
		h.tick(10 * time.Minute)                                                                                              // clock-bound

		if desk.osaCalls.Load() != 0 || desk.notifySendCalls.Load() != 0 || len(fk.Calls()) != 0 {
			t.Fatalf("silent mode must make 0 external calls: osa=%d notify-send=%d herdr=%+v",
				desk.osaCalls.Load(), desk.notifySendCalls.Load(), fk.Calls())
		}
		logPath := filepath.Join(dir, "state", "notifications.log")
		raw, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("read notifications.log: %v", err)
		}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(lines) != 1 || !strings.Contains(lines[0], "B") || !strings.Contains(lines[0], "walden-factory") {
			t.Fatalf("unexpected notifications.log: %q", string(raw))
		}

		h.tick(10 * time.Minute) // clock-bound
		raw2, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw2) != string(raw) {
			t.Fatalf("duplicate notification written in silent mode: %q", string(raw2))
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}

func countSignalReqs(col *telemetrytest.Collector, pathSuffix string) int {
	n := 0
	for _, r := range col.Requests() {
		if strings.HasSuffix(r.Path, pathSuffix) {
			n++
		}
	}
	return n
}

func readDaemonLog(factoryDir string) string {
	raw, err := os.ReadFile(filepath.Join(factoryDir, "state", "telemetry", "daemon.log"))
	if err != nil {
		return ""
	}
	return string(raw)
}

func TestServe_R2_AC1_TelemetryLoopIntegration(t *testing.T) {
	scrubServeEnv(t)

	dir := newScratchFactory(t)
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "A", "walden-factory")
	eb.signal(t0, "initial signal")
	eb.writeLog(dir)

	// Non-default intervals (7s export, 25s sample) to prove Config.Interval and Config.SampleInterval are wired (finding 1.2).
	clk := clocktest.New(t0)
	h := startHarness(t, dir, clk, serve.Config{
		Interval:       7 * time.Second,  // clock-bound
		SampleInterval: 25 * time.Second, // clock-bound
	}, serve.Deps{}, true)

	telDir := filepath.Join(dir, "state", "telemetry")
	h.waitUntil(func() bool {
		return telemetry.ReadPID(telDir) == os.Getpid() &&
			telemetry.ProbeDaemon(telDir) &&
			countSignalReqs(col, "/v1/metrics") >= 1 &&
			countSignalReqs(col, "/v1/logs") >= 1 &&
			strings.Contains(readDaemonLog(dir), "export ok") &&
			clk.Count(7*time.Second) >= 1 // clock-bound
	}, "initial daemon pid, lock, sample, and export")

	var statusBuf bytes.Buffer
	if err := telemetry.FormatStatus(&statusBuf, dir, telemetry.Options{}); err != nil {
		t.Fatalf("FormatStatus: %v", err)
	}
	wantStatus := fmt.Sprintf("daemon: running (pid %d)", os.Getpid())
	if !strings.Contains(statusBuf.String(), wantStatus) {
		t.Fatalf("telemetry status missing %q:\n%s", wantStatus, statusBuf.String())
	}

	logsBefore := len(col.Logs())
	metricsBefore := countSignalReqs(col, "/v1/metrics")

	// Append a new event: at +5s (default interval) it must NOT have exported yet; at +7s it exports.
	eb.signal(clk.Now().Add(7*time.Second), "second signal") // clock-bound
	eb.writeLog(dir)
	clk.Advance(5 * time.Second) // clock-bound
	h.tick(200 * time.Millisecond)
	if len(col.Logs()) != logsBefore {
		t.Fatalf("exported early at 5.2s instead of custom --interval 7s (logs %d -> %d)", logsBefore, len(col.Logs()))
	}
	clk.Advance(2 * time.Second) // clock-bound
	h.waitUntil(func() bool {
		return len(col.Logs()) > logsBefore && clk.Count(7*time.Second) >= 2 // clock-bound
	}, "periodic custom --interval 7s export of appended event")

	// Advance remaining 18s (total ~25.2s, well below default 60s) -> custom --sample-interval 25s fires!
	clk.Advance(18 * time.Second) // clock-bound
	h.waitUntil(func() bool {
		return countSignalReqs(col, "/v1/metrics") > metricsBefore
	}, "periodic custom --sample-interval 25s live sample")

	if err := h.stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if telemetry.ProbeDaemon(telDir) {
		t.Fatalf("daemon.lock should be unlocked after stop")
	}
	if _, err := os.Stat(filepath.Join(telDir, "daemon.pid")); !os.IsNotExist(err) {
		t.Fatalf("daemon.pid should be removed after stop, stat err=%v", err)
	}

	// Finding 1.1: hammer telemetry.ProbeDaemon during serve.Run startup (5 trials) -> must survive without dying.
	t.Run("startup_survives_concurrent_probe_daemon", func(t *testing.T) {
		for trial := 0; trial < 5; trial++ {
			tDir := newScratchFactory(t)
			tCol := telemetrytest.NewCollector(t)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tCol.URL)
			tTelDir := filepath.Join(tDir, "state", "telemetry")
			if err := os.MkdirAll(tTelDir, 0o755); err != nil {
				t.Fatal(err)
			}
			stopHammer := make(chan struct{})
			hammerDone := make(chan struct{})
			go func() {
				defer close(hammerDone)
				for {
					select {
					case <-stopHammer:
						return
					default:
						_ = telemetry.ProbeDaemon(tTelDir)
					}
				}
			}()
			tClk := clocktest.New(t0)
			th := startHarness(t, tDir, tClk, serve.Config{}, serve.Deps{}, true)
			close(stopHammer)
			<-hammerDone
			if got := telemetry.ReadPID(tTelDir); got != os.Getpid() {
				t.Fatalf("trial %d: daemon.pid = %d after startup ready, want %d", trial, got, os.Getpid())
			}
			if err := th.stop(); err != nil {
				t.Fatalf("trial %d stop: %v", trial, err)
			}
		}
	})
}

func TestServe_R2_AC2_DaemonExclusionAndRunLoopErrors(t *testing.T) {
	t.Run("external_daemon_lock_known_and_unknown_pid", func(t *testing.T) {
		scrubServeEnv(t)
		dir := newScratchFactory(t)
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

		telDir := filepath.Join(dir, "state", "telemetry")
		daemonLk, err := lifecycle.TryLockDaemon(telDir, true)
		if err != nil {
			t.Fatalf("TryLockDaemon: %v", err)
		}
		defer func() {
			_ = syscall.Flock(int(daemonLk.Fd()), syscall.LOCK_UN)
			_ = daemonLk.Close()
		}()
		if err := lifecycle.WritePID(telDir, 42424); err != nil {
			t.Fatal(err)
		}

		// Case 1: readable daemon.pid.
		err = serve.Run(context.Background(), serve.Config{Factory: dir}, serve.Deps{
			Signals: make(chan os.Signal, 1),
		})
		var derr *serve.DaemonRunningError
		if !errors.As(err, &derr) || derr.PID != 42424 {
			t.Fatalf("expected *DaemonRunningError(42424), got %v", err)
		}
		if !strings.Contains(err.Error(), "42424") || !strings.Contains(err.Error(), "factory telemetry stop") {
			t.Fatalf("error missing PID or stop command: %q", err.Error())
		}
		if _, statErr := os.Stat(filepath.Join(dir, "state", "serve.pid")); !os.IsNotExist(statErr) {
			t.Fatalf("serve.pid must be absent after daemon refusal, stat err=%v", statErr)
		}
		// serve.lock must be unlocked, while daemon.lock stays held.
		slk, lockErr := serve.AcquireLock(dir)
		if lockErr != nil {
			t.Fatalf("serve.lock should be unlocked after refusal: %v", lockErr)
		}
		slk.Release()
		if !telemetry.ProbeDaemon(telDir) {
			t.Fatalf("standalone daemon lock should remain held")
		}

		// Case 2: missing/unreadable daemon.pid -> names "unknown".
		_ = os.Remove(filepath.Join(telDir, "daemon.pid"))
		err = serve.Run(context.Background(), serve.Config{Factory: dir}, serve.Deps{
			Signals: make(chan os.Signal, 1),
		})
		if !errors.As(err, &derr) || derr.PID != 0 {
			t.Fatalf("expected *DaemonRunningError(0), got %v", err)
		}
		if !strings.Contains(err.Error(), "unknown") || !strings.Contains(err.Error(), "factory telemetry stop") {
			t.Fatalf("error missing 'unknown' or stop command: %q", err.Error())
		}
	})

	t.Run("simultaneous_race_err_daemon_already_running", func(t *testing.T) {
		scrubServeEnv(t)
		dir := newScratchFactory(t)
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

		err := serve.Run(context.Background(), serve.Config{Factory: dir}, serve.Deps{
			Signals: make(chan os.Signal, 1),
			Herdr:   &herdrtest.Fake{},
			RunTelemetry: func(context.Context, string, lifecycle.LoopOptions) error {
				return lifecycle.ErrDaemonAlreadyRunning
			},
		})
		var derr *serve.DaemonRunningError
		if !errors.As(err, &derr) {
			t.Fatalf("expected *DaemonRunningError on race, got %v", err)
		}
		if _, statErr := os.Stat(filepath.Join(dir, "state", "serve.pid")); !os.IsNotExist(statErr) {
			t.Fatalf("serve.pid must be absent after race refusal")
		}
		if _, statErr := os.Stat(filepath.Join(dir, "state", "serve-watch.json")); !os.IsNotExist(statErr) {
			t.Fatalf("serve-watch.json must not be persisted on startup refusal")
		}
		slk, lockErr := serve.AcquireLock(dir)
		if lockErr != nil {
			t.Fatalf("serve.lock must be released after race refusal: %v", lockErr)
		}
		slk.Release()
	})

	t.Run("unexpected_runloop_error_warns_and_keeps_watches_alive", func(t *testing.T) {
		scrubServeEnv(t)
		dir := newScratchFactory(t)
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "B", "walden-factory")
		eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{MergeAge: 10 * time.Minute}, serve.Deps{ // clock-bound
			RunTelemetry: func(context.Context, string, lifecycle.LoopOptions) error {
				return errors.New("unwritable state/telemetry")
			},
		}, true)

		h.waitUntil(func() bool {
			return strings.Contains(h.stderr.String(), "telemetry loop stopped")
		}, "unexpected RunLoop error warning")

		// Watches stay alive and deliver due alert, then shut down cleanly without deadlock.
		h.tick(10 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("expected merge alert despite RunLoop error, got %+v", h.getAlerts())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("clean shutdown after RunLoop error failed: %v", err)
		}
	})
}

func TestServe_R2_AC3_TelemetryDisabledNoTouch(t *testing.T) {
	col := telemetrytest.NewCollector(t)

	for _, tc := range []struct {
		name       string
		factoryEnv string
		disableSDK bool
	}{
		{name: "endpoint_unset", factoryEnv: "", disableSDK: false},
		{name: "sdk_disabled_true", factoryEnv: "OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL + "\n", disableSDK: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scrubServeEnv(t)
			col.Reset()
			if err := os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT"); err != nil {
				t.Fatal(err)
			}
			if tc.disableSDK {
				t.Setenv("OTEL_SDK_DISABLED", "true")
			} else {
				if err := os.Unsetenv("OTEL_SDK_DISABLED"); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("FACTORY_NOTIFY_SILENT", "1")

			dir := newScratchFactory(t)
			if tc.factoryEnv != "" {
				if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte(tc.factoryEnv), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
			eb := newEventBuilder(t, t0)
			eb.addItem(t0, "B", "walden-factory")
			eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
			eb.writeLog(dir)

			clk := clocktest.New(t0)
			// captureAlerts=false -> real notify.Send (Deps.Notify == nil), exercising spool.EmitLog too!
			h := startHarness(t, dir, clk, serve.Config{MergeAge: 10 * time.Minute}, serve.Deps{}, false) // clock-bound
			h.tick(10 * time.Minute)                                                                      // clock-bound
			if err := h.stop(); err != nil {
				t.Fatalf("stop: %v", err)
			}

			if _, err := os.Stat(filepath.Join(dir, "state", "telemetry")); !os.IsNotExist(err) {
				t.Fatalf("state/telemetry must remain absent when disabled, stat err=%v", err)
			}
			if reqs := col.Requests(); len(reqs) != 0 {
				t.Fatalf("expected 0 collector HTTP requests when disabled, got %d", len(reqs))
			}
			raw, err := os.ReadFile(filepath.Join(dir, "state", "notifications.log"))
			if err != nil || !strings.Contains(string(raw), "B") {
				t.Fatalf("expected watch alert in state/notifications.log, err=%v raw=%q", err, string(raw))
			}
		})
	}
}

func TestServe_R2_AC4_TelemetryExportAndSampleFailureResilience(t *testing.T) {
	t.Run("collector_503_then_200", func(t *testing.T) {
		scrubServeEnv(t)
		col := telemetrytest.NewCollector(t)
		// Enough 503s to fail initial export attempts across signals.
		col.SetStatuses(503, 503, 503, 503, 503, 503, 503, 503, 503, 503)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "B", "walden-factory")
		eb.signal(t0, "pending signal during 503")
		eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{
			Interval:       5 * time.Second,  // clock-bound
			SampleInterval: 60 * time.Second, // clock-bound
			MergeAge:       10 * time.Minute, // clock-bound
		}, serve.Deps{}, true)

		h.waitUntil(func() bool {
			return strings.Contains(readDaemonLog(dir), "export failed:") && clk.Count(5*time.Second) >= 1 // clock-bound
		}, "export failed in daemon.log during 503")

		// While collector returns 503, watch notification STILL fires on time at 10m!
		h.tick(10 * time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 1 || !strings.Contains(alerts[0].title, "B") {
			t.Fatalf("expected merge alert on time during 503, got %+v", alerts)
		}

		// Switch collector to 200 -> pending telemetry records delivered on next interval.
		h.waitUntil(func() bool { return clk.Count(5*time.Second) >= 2 }, "RunLoop parked after 10m tick") // clock-bound
		col.SetStatuses(200)
		clk.Advance(5 * time.Second) // clock-bound
		h.waitUntil(func() bool {
			return strings.Contains(readDaemonLog(dir), "export ok") && len(col.Logs()) > 0
		}, "export ok and pending logs delivered after 200")

		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("failing_live_sample_then_recovery", func(t *testing.T) {
		scrubServeEnv(t)
		col := telemetrytest.NewCollector(t)

		var lowDisk atomic.Value
		lowDisk.Store("abc") // invalid FACTORY_LOW_DISK_GB causes RunSample to fail!
		lookup := func(k string) (string, bool) {
			switch k {
			case "OTEL_EXPORTER_OTLP_ENDPOINT":
				return col.URL, true
			case "FACTORY_LOW_DISK_GB":
				return lowDisk.Load().(string), true
			default:
				return "", false
			}
		}

		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "B", "walden-factory")
		eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{
			Interval:       5 * time.Second,  // clock-bound
			SampleInterval: 60 * time.Second, // clock-bound
			MergeAge:       10 * time.Minute, // clock-bound
		}, serve.Deps{LookupEnv: lookup}, true)

		h.waitUntil(func() bool {
			return strings.Contains(readDaemonLog(dir), "sample failed:") && clk.Count(5*time.Second) >= 1 // clock-bound
		}, "sample failed in daemon.log")

		// Watch alert fires on time even while live sampling fails.
		h.tick(10 * time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 1 || !strings.Contains(alerts[0].title, "B") {
			t.Fatalf("expected merge alert on time during sample failure, got %+v", alerts)
		}

		// Recover FACTORY_LOW_DISK_GB -> next sample tick logs "sample ok" and delivers metrics.
		h.waitUntil(func() bool { return clk.Count(5*time.Second) >= 2 }, "RunLoop parked after 10m tick") // clock-bound
		lowDisk.Store("1")
		metricsBefore := countSignalReqs(col, "/v1/metrics")
		clk.Advance(60 * time.Second) // clock-bound
		h.waitUntil(func() bool {
			return strings.Contains(readDaemonLog(dir), "sample ok") &&
				countSignalReqs(col, "/v1/metrics") > metricsBefore
		}, "sample ok and recovered metrics after fixing FACTORY_LOW_DISK_GB")

		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}

type serveRecordingHerdr struct {
	herdr.Client
	mu           sync.Mutex
	calls        []herdrtest.Call
	notFoundCh   map[string]chan struct{}
	notFoundOnce map[string]bool
}

func newServeRecordingHerdr(inner herdr.Client, barrierAgents ...string) *serveRecordingHerdr {
	m := make(map[string]chan struct{}, len(barrierAgents))
	for _, name := range barrierAgents {
		m[name] = make(chan struct{})
	}
	return &serveRecordingHerdr{
		Client:       inner,
		notFoundCh:   m,
		notFoundOnce: make(map[string]bool),
	}
}

func (r *serveRecordingHerdr) record(method string, args ...string) {
	r.mu.Lock()
	r.calls = append(r.calls, herdrtest.Call{Method: method, Args: append([]string(nil), args...)})
	r.mu.Unlock()
}

func (r *serveRecordingHerdr) Agents(ctx context.Context) ([]herdr.Agent, error) {
	r.record("agent list")
	return r.Client.Agents(ctx)
}

func (r *serveRecordingHerdr) AgentGet(ctx context.Context, name string) (herdr.Agent, error) {
	r.record("agent get", name)
	a, err := r.Client.AgentGet(ctx, name)
	if errors.Is(err, herdr.ErrNotFound) {
		r.mu.Lock()
		if ch, ok := r.notFoundCh[name]; ok && !r.notFoundOnce[name] {
			r.notFoundOnce[name] = true
			close(ch)
		}
		r.mu.Unlock()
	}
	return a, err
}

func (r *serveRecordingHerdr) AgentWait(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
	r.record("agent wait", append([]string{name}, until...)...)
	return r.Client.AgentWait(ctx, name, until, timeout)
}

func (r *serveRecordingHerdr) about(name string) []herdrtest.Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []herdrtest.Call
	for _, c := range r.calls {
		if (c.Method == "agent get" || c.Method == "agent wait") && len(c.Args) > 0 && c.Args[0] == name {
			out = append(out, c)
		}
	}
	return out
}

func (r *serveRecordingHerdr) getCount(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.calls {
		if c.Method == "agent get" && len(c.Args) > 0 && c.Args[0] == name {
			n++
		}
	}
	return n
}

func (r *serveRecordingHerdr) listCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.calls {
		if c.Method == "agent list" {
			n++
		}
	}
	return n
}

func (h *serveHarness) tickAndHandleAnswer(d time.Duration) {
	h.t.Helper()
	before := h.loopCount()
	h.tick(d)
	h.waitLoops(before + 2)
	h.waitWatchParked()
}

func isPersistedGone(dir, agent string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "state", "serve-watch.json"))
	if err != nil {
		return false
	}
	ws, err := serve.ReadWatchState(raw)
	if err != nil {
		return false
	}
	ag := ws.Agents[agent]
	return ag != nil && ag.Last == "gone" && ag.Spell == nil
}

func waitUntilPersistedGone(t *testing.T, dir, agent string) {
	t.Helper()
	path := filepath.Join(dir, "state", "serve-watch.json")
	deadline := time.After(500 * time.Millisecond)
	var lastErr error
	var lastAg *serve.AgentWatch
	for {
		raw, err := os.ReadFile(path)
		if err == nil {
			ws, parseErr := serve.ReadWatchState(raw)
			if parseErr == nil {
				if ag := ws.Agents[agent]; ag != nil && ag.Last == "gone" && ag.Spell == nil {
					return
				} else {
					lastAg = ag
				}
			} else {
				lastErr = parseErr
			}
		} else {
			lastErr = err
		}
		select {
		case <-deadline:
			t.Fatalf("expected persisted last=gone with spell=nil for %s before stop (lastAg=%+v, lastErr=%v)", agent, lastAg, lastErr)
		case <-time.After(2 * time.Millisecond):
		}
	}
}

func seedPersistedWatchState(t *testing.T, dir string, ws *serve.WatchState) {
	t.Helper()
	data, err := serve.MarshalWatchState(ws)
	if err != nil {
		t.Fatalf("marshal seed watch state: %v", err)
	}
	if err := serve.WriteAtomic(filepath.Join(dir, "state"), "serve-watch.json", data); err != nil {
		t.Fatalf("write seed watch state: %v", err)
	}
}

func TestServe_R3_AC10_EmptyResponseDuringStartup(t *testing.T) {
	scrubServeEnv(t)

	t.Run("empty_response_on_first_get", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.addItem(t0, "C", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.assign(t0, "C", "wf-rev", "review")
		eb.askQuestion(t0, 1, "A", "operator", true)
		eb.mergeRequested(t0, "C", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1", "wf-rev\tw1:p2")

		fk := &herdrtest.Fake{}
		fk.Set("wf-rev", "idle", 1, "w1:p2")
		var specGets atomic.Int32
		stub := &scriptedHerdr{
			Fake: fk,
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				if name == "wf-spec" {
					specGets.Add(1)
					return herdr.Agent{}, errors.New("herdr agent get: EmptyResponse")
				}
				return fk.AgentGet(ctx, name)
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute, QuestionAge: 10 * time.Minute, MergeAge: 10 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		h.waitUntil(func() bool {
			return strings.Contains(h.stderr.String(), "wf-spec") && strings.Contains(h.stderr.String(), "EmptyResponse")
		}, "EmptyResponse warning for wf-spec")
		if !fk.Waiting("wf-rev") {
			t.Fatal("wf-rev did not reach AgentWait")
		}
		h.tick(200 * time.Millisecond)
		getsAfter := specGets.Load()
		if getsAfter != 1 {
			t.Fatalf("expected 1 AgentGet for wf-spec before stopping, got %d", getsAfter)
		}

		h.tick(10 * time.Minute) // clock-bound
		h.tick(10 * time.Minute) // clock-bound

		if got := specGets.Load(); got != getsAfter {
			t.Fatalf("wf-spec received further Herdr calls after EmptyResponse (%d -> %d)", getsAfter, got)
		}
		if strings.Count(h.stderr.String(), "wf-spec") != 1 {
			t.Fatalf("expected exactly 1 warning for wf-spec, got %q", h.stderr.String())
		}
		alerts := h.getAlerts()
		if len(alerts) != 3 {
			t.Fatalf("expected 3 alerts (wf-rev stall + question + merge), got %+v", alerts)
		}
		for _, a := range alerts {
			if strings.Contains(a.title+a.body, "wf-spec") {
				t.Fatalf("unexpected stall alert for failed wf-spec: %+v", alerts)
			}
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("empty_response_after_not_found_retry", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.addItem(t0, "C", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.assign(t0, "C", "wf-rev", "review")
		eb.askQuestion(t0, 1, "A", "operator", true)
		eb.mergeRequested(t0, "C", "walden-factory", "1111111", "2222222")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-rev\tw1:p2")

		fk := &herdrtest.Fake{}
		fk.Set("wf-rev", "idle", 1, "w1:p2")
		var testerGets atomic.Int32
		stub := &scriptedHerdr{
			Fake: fk,
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				if name == "wf-tester" {
					n := testerGets.Add(1)
					if n == 1 {
						return herdr.Agent{}, herdr.ErrNotFound
					}
					return herdr.Agent{}, errors.New("herdr agent get: EmptyResponse")
				}
				return fk.AgentGet(ctx, name)
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute, QuestionAge: 10 * time.Minute, MergeAge: 10 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		if !fk.Waiting("wf-rev") {
			t.Fatal("wf-rev did not reach AgentWait")
		}
		h.tick(200 * time.Millisecond)

		// Append wf-tester and wait for Run to handle its initial ErrNotFound into pendingStartup.
		writePanesFile(t, dir, "wf-rev\tw1:p2", "wf-tester\tw1:p5")
		h.tickAndHandleAnswer(200 * time.Millisecond)
		if got := testerGets.Load(); got != 1 {
			t.Fatalf("expected 1 initial AgentGet for wf-tester, got %d", got)
		}

		// Advance 250ms to trigger the retry AgentGet which returns EmptyResponse.
		h.tickAndHandleAnswer(250 * time.Millisecond)
		h.waitUntil(func() bool {
			return strings.Contains(h.stderr.String(), "wf-tester") && strings.Contains(h.stderr.String(), "EmptyResponse")
		}, "EmptyResponse warning after ErrNotFound retry")
		h.tick(500 * time.Millisecond)
		getsAfter := testerGets.Load()
		if getsAfter != 2 {
			t.Fatalf("expected 2 AgentGet calls (1 ErrNotFound + 1 EmptyResponse), got %d", getsAfter)
		}

		// Verify pendingStartup was cleared (no tight loop after EmptyResponse).
		h.waitWatchParked()
		loopsBefore := h.loopCount()
		time.Sleep(50 * time.Millisecond)
		loopsDelta := h.loopCount() - loopsBefore
		if loopsDelta > 2 {
			t.Fatalf("loop spun after EmptyResponse following ErrNotFound retry: %d loops in 50ms", loopsDelta)
		}

		h.tick(10 * time.Minute) // clock-bound
		h.tick(10 * time.Minute) // clock-bound

		if got := testerGets.Load(); got != getsAfter {
			t.Fatalf("wf-tester received further Herdr calls after EmptyResponse (%d -> %d)", getsAfter, got)
		}
		if strings.Count(h.stderr.String(), "wf-tester") != 1 {
			t.Fatalf("expected exactly 1 warning for wf-tester, got %q", h.stderr.String())
		}
		alerts := h.getAlerts()
		if len(alerts) != 3 {
			t.Fatalf("expected 3 alerts (wf-rev stall + question + merge), got %+v", alerts)
		}
		for _, a := range alerts {
			if strings.Contains(a.title+a.body, "wf-tester") {
				t.Fatalf("unexpected stall alert for failed wf-tester: %+v", alerts)
			}
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	// Finding 0.14: notInstalled(ans.err) while pendingStartup is non-empty must clear pendingStartup so no tight loop occurs.
	t.Run("not_installed_after_not_found_retry_stays_idle", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.askQuestion(t0, 1, "A", "operator", true)
		eb.mergeRequested(t0, "A", "walden-factory", "1111111", "2222222")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		var testerGets, specGets atomic.Int32
		stub := &scriptedHerdr{
			Fake: &herdrtest.Fake{},
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				if name == "wf-tester" {
					n := testerGets.Add(1)
					if n == 1 {
						return herdr.Agent{}, herdr.ErrNotFound
					}
					return herdr.Agent{}, exec.ErrNotFound
				}
				specGets.Add(1)
				return herdr.Agent{}, herdr.ErrNotFound
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute, QuestionAge: 10 * time.Minute, MergeAge: 10 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		h.waitLoops(2)
		h.waitWatchParked()

		// Append wf-tester and wait for Run to handle its initial ErrNotFound into pendingStartup.
		writePanesFile(t, dir, "wf-spec\tw1:p1", "wf-tester\tw1:p5")
		h.tickAndHandleAnswer(200 * time.Millisecond)

		// Advance 250ms: wf-tester retry returns exec.ErrNotFound while wf-spec is in pendingStartup.
		h.tickAndHandleAnswer(250 * time.Millisecond)
		h.waitUntil(func() bool {
			return strings.Contains(strings.ToLower(h.stderr.String()), "herdr")
		}, "herdr not available warning")
		// Advance past wf-spec's scheduled retry time and verify main loop stays idle.
		h.tick(time.Second) // clock-bound
		h.waitWatchParked()
		loopsBefore := h.loopCount()
		time.Sleep(50 * time.Millisecond)
		loopsDelta := h.loopCount() - loopsBefore
		if loopsDelta > 2 {
			t.Fatalf("loop spun after exec.ErrNotFound while pendingStartup existed: %d loops in 50ms", loopsDelta)
		}

		callsAfter := testerGets.Load() + specGets.Load()
		h.tick(10 * time.Minute) // clock-bound
		if got := testerGets.Load() + specGets.Load(); got != callsAfter {
			t.Fatalf("expected 0 further Herdr calls after exec.ErrNotFound (%d -> %d)", callsAfter, got)
		}
		if alerts := h.getAlerts(); len(alerts) != 2 {
			t.Fatalf("expected 2 R4 alerts after exec.ErrNotFound, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}

func TestServe_R3_AC13_AgentsUpAndAddStartupRace(t *testing.T) {
	scrubServeEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("HERDR_WORKSPACE_ID", "ws-1")
	t.Setenv("FACTORY_NOTIFY_SILENT", "1")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	dir := newScratchFactory(t)
	if err := os.MkdirAll(filepath.Join(dir, "roles"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"orchestrator", "spec", "reviewer", "tester"} {
		if err := os.WriteFile(filepath.Join(dir, "roles", role+".md"), []byte("# "+role+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	team := strings.Join([]string{
		"wf-orchestrator\torchestrator\tpi",
		"wf-spec\tspec\tpi",
		"#off wf-rev\treviewer\tpi",
		"#off wf-tester\ttester\tpi",
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(team), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("AGENT_PREFIX=wf-\nTAB_LABEL=wf-s-test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "A", "walden-factory")
	eb.addItem(t0, "B", "walden-factory")
	eb.addItem(t0, "C", "walden-factory")
	eb.assign(t0, "A", "wf-orchestrator", "requirements")
	eb.assign(t0, "B", "wf-spec", "design")
	eb.assign(t0, "C", "wf-rev", "review")
	eb.assign(t0, "", "wf-tester", "test")
	eb.askQuestion(t0, 1, "A", "operator", true)
	eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
	eb.fold()
	eb.writeLog(dir)

	// Pre-existing unaffected agent wf-rev in 3-column state/panes.tsv AND fk.List so agents.Up preserves it.
	writePanesFile(t, dir, "wf-rev\tw1:p99\tt99")

	fk := &herdrtest.Fake{}
	fk.Set("wf-rev", "idle", 1, "w1:p99")
	fk.List = []herdr.Agent{{Name: "wf-rev", PaneID: "w1:p99", Status: "idle", Change: 1}}

	serveClient := newServeRecordingHerdr(fk, "wf-orchestrator", "wf-spec", "wf-tester")
	allowStart := map[string]chan struct{}{
		"wf-orchestrator": make(chan struct{}),
		"wf-spec":         make(chan struct{}),
	}
	releaseTester := make(chan struct{})
	var listMu sync.Mutex
	fk.StartFunc = func(name, kind, paneID string, timeout time.Duration, extraArgs []string) error {
		if ch, ok := serveClient.notFoundCh[name]; ok {
			select {
			case <-ch:
			case <-time.After(5 * time.Second): // clock-bound
				return fmt.Errorf("barrier timed out waiting for initial ErrNotFound on %s", name)
			}
		}
		if ch, ok := allowStart[name]; ok {
			select {
			case <-ch:
			case <-time.After(5 * time.Second): // clock-bound
				return fmt.Errorf("timed out waiting for allowStart on %s", name)
			}
		}
		if name == "wf-tester" {
			select {
			case <-releaseTester:
			case <-time.After(5 * time.Second): // clock-bound
				return errors.New("timed out waiting for releaseTester barrier")
			}
		}
		fk.Set(name, "idle", 1, paneID)
		listMu.Lock()
		fk.List = append(fk.List, herdr.Agent{Name: name, PaneID: paneID, Status: "idle", Change: 1})
		listMu.Unlock()
		return nil
	}

	clk := clocktest.New(t0)
	// Real notify.Send (captureAlerts=false, FACTORY_NOTIFY_SILENT=1) writes to state/notifications.log.
	h := startHarness(t, dir, clk, serve.Config{
		Stall:       10 * time.Minute, // clock-bound
		QuestionAge: 10 * time.Minute, // clock-bound
		MergeAge:    10 * time.Minute, // clock-bound
	}, serve.Deps{Herdr: serveClient}, false)

	if !fk.Waiting("wf-rev") {
		t.Fatal("pre-existing wf-rev did not reach AgentWait")
	}
	h.tick(200 * time.Millisecond)

	agentsOpts := agents.Options{
		Factory:    dir,
		Stdout:     &bytes.Buffer{},
		Stderr:     &bytes.Buffer{},
		Now:        clk.Now,
		After:      clk.After,
		Herdr:      fk,
		StartServe: func(context.Context, string) (string, string) { return "", "" },
	}

	waitPanesHas := func(name string) {
		h.waitUntil(func() bool {
			raw, err := os.ReadFile(filepath.Join(dir, "state", "panes.tsv"))
			return err == nil && strings.Contains(string(raw), name+"\t")
		}, "state/panes.tsv row for "+name)
	}

	// Step 1: Run real agents.Up (sequential writes to panes.tsv before AgentStart) while serve runs.
	upErrCh := make(chan error, 1)
	go func() {
		upErrCh <- agents.Up(context.Background(), agentsOpts, false)
	}()

	for _, name := range []string{"wf-orchestrator", "wf-spec"} {
		waitPanesHas(name)
		before := h.loopCount()
		h.tick(200 * time.Millisecond)
		select {
		case <-serveClient.notFoundCh[name]:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatalf("timed out waiting for serve initial ErrNotFound on %s", name)
		}
		h.waitLoops(before + 2)
		h.waitWatchParked()
		close(allowStart[name])
	}
	select {
	case err := <-upErrCh:
		if err != nil {
			t.Fatalf("agents.Up failed: %v", err)
		}
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("timed out waiting for agents.Up")
	}

	// Advance clock past initial 250ms backoff so wf-orchestrator and wf-spec retry and become live.
	h.tick(500 * time.Millisecond)
	for _, name := range []string{"wf-orchestrator", "wf-spec"} {
		h.waitUntil(func() bool {
			return fk.Blocked(name) || isPersistedGone(dir, name)
		}, name+" enter AgentWait or persisted gone")
		if !fk.Blocked(name) {
			t.Errorf("agent %s did not retry AgentGet after initial ErrNotFound (gets=%d)", name, serveClient.getCount(name))
		}
	}
	h.tick(200 * time.Millisecond)

	// Advance 8m (wf-rev, question #1, and merge B at ~8m < 10m; 0 alerts so far).
	h.tick(8 * time.Minute) // clock-bound
	if raw, err := os.ReadFile(filepath.Join(dir, "state", "notifications.log")); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		t.Fatalf("expected 0 alerts before 10m, got:\n%s", string(raw))
	}

	// Step 2: Run real agents.Add("tester") with a 2-minute late start inside the default 3-minute window.
	addErrCh := make(chan error, 1)
	go func() {
		addErrCh <- agents.Add(context.Background(), agentsOpts, "tester", "", false)
	}()
	waitPanesHas("wf-tester")
	beforeTester := h.loopCount()
	h.tick(200 * time.Millisecond)
	select {
	case <-serveClient.notFoundCh["wf-tester"]:
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("timed out waiting for serve initial ErrNotFound on wf-tester")
	}
	h.waitLoops(beforeTester + 2)
	h.waitWatchParked()

	// Hold wf-tester start for 2 minutes of injected clock retries inside default 3-minute window.
	// Synchronize each spawning tick so zero pre-release ErrNotFound goroutines remain in flight at release.
	for i := 0; i < 24; i++ {
		if isPersistedGone(dir, "wf-tester") {
			h.tick(5 * time.Second) // clock-bound
		} else {
			h.tickAndHandleAnswer(5 * time.Second) // clock-bound
		}
	}

	// During wf-tester's 2-minute startup retries, due R4 alerts and unaffected wf-rev alert must fire on time!
	notifPath := filepath.Join(dir, "state", "notifications.log")
	midRaw, err := os.ReadFile(notifPath)
	if err != nil {
		t.Fatalf("expected notifications.log during wf-tester startup retries: %v", err)
	}
	midLog := string(midRaw)
	for _, want := range []string{"Blocking question 1", "Merge request waiting: B", "Stalled agent: wf-rev"} {
		if !strings.Contains(midLog, want) {
			t.Errorf("expected %q to fire on time during wf-tester retries, got:\n%s", want, midLog)
		}
	}

	// Release wf-tester start at 2 minutes (inside default 3-minute window).
	close(releaseTester)
	select {
	case err := <-addErrCh:
		if err != nil {
			t.Fatalf("agents.Add(tester) failed: %v", err)
		}
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("timed out waiting for agents.Add(tester)")
	}

	// Advance 5s so wf-tester's next scheduled retry runs now that it is live in fake Herdr.
	h.tick(5 * time.Second) // clock-bound
	h.waitUntil(func() bool {
		return fk.Blocked("wf-tester") || isPersistedGone(dir, "wf-tester")
	}, "wf-tester enter AgentWait or persisted gone")
	if !fk.Blocked("wf-tester") {
		t.Errorf("wf-tester did not reach AgentWait after 2m late start (gets=%d)", serveClient.getCount("wf-tester"))
	}
	h.tick(200 * time.Millisecond)

	testerGetsOnceLive := serveClient.getCount("wf-tester")
	if serveClient.listCount() != 0 {
		t.Fatalf("serve must make 0 agent list calls, got %d", serveClient.listCount())
	}
	if h.stderr.String() != "" {
		t.Fatalf("expected 0 stderr warnings during startup retries, got %q", h.stderr.String())
	}

	// Before wf-tester's --stall (9m): 0 alerts for wf-tester.
	h.tick(9 * time.Minute) // clock-bound
	beforeRaw, _ := os.ReadFile(notifPath)
	if strings.Contains(string(beforeRaw), "wf-tester") {
		t.Fatalf("unexpected early notification for wf-tester before --stall:\n%s", string(beforeRaw))
	}

	// At wf-tester's --stall (+1m = 10m): exact 1 stall alert for each started agent!
	h.tick(time.Minute) // clock-bound
	afterRaw, err := os.ReadFile(notifPath)
	if err != nil {
		t.Fatalf("read notifications.log: %v", err)
	}
	afterLog := string(afterRaw)
	for _, name := range []string{"wf-orchestrator", "wf-spec", "wf-tester"} {
		want := "Stalled agent: " + name
		if got := strings.Count(afterLog, want); got != 1 {
			t.Fatalf("missing expected stall alert for %s (count=%d) in state/notifications.log:\n%s", name, got, afterLog)
		}
	}
	if got := serveClient.getCount("wf-tester"); got != testerGetsOnceLive {
		t.Fatalf("expected 0 AgentGet polling after wf-tester became live (%d -> %d)", testerGetsOnceLive, got)
	}

	// No duplicate alerts over +30m or across restart.
	h.tick(30 * time.Minute) // clock-bound
	dupRaw, _ := os.ReadFile(notifPath)
	if string(dupRaw) != afterLog {
		t.Fatalf("unexpected duplicate notifications after +30m:\nbefore:\n%s\nafter:\n%s", afterLog, string(dupRaw))
	}
	if err := h.stop(); err != nil {
		t.Fatalf("stop 1: %v", err)
	}

	h2 := startHarness(t, dir, clk, serve.Config{
		Stall:       10 * time.Minute, // clock-bound
		QuestionAge: 10 * time.Minute, // clock-bound
		MergeAge:    10 * time.Minute, // clock-bound
	}, serve.Deps{Herdr: serveClient}, false)
	for _, name := range []string{"wf-orchestrator", "wf-spec", "wf-rev", "wf-tester"} {
		if !fk.Waiting(name) {
			t.Fatalf("after restart, %s did not reach AgentWait", name)
		}
	}
	h2.tick(200 * time.Millisecond)
	h2.tick(30 * time.Minute) // clock-bound
	restartRaw, _ := os.ReadFile(notifPath)
	if string(restartRaw) != afterLog {
		t.Fatalf("unexpected duplicate notifications across restart:\nbefore:\n%s\nafter:\n%s", afterLog, string(restartRaw))
	}
	if err := h2.stop(); err != nil {
		t.Fatalf("stop 2: %v", err)
	}
}

func TestServe_R3_AC14_StartupWindowExpiry(t *testing.T) {
	scrubServeEnv(t)

	t.Run("default_3m_window_backoff_and_seeded_spell_cleared", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		assignSeq := eb.assign(t0, "A", "wf-ghost", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-ghost\tw1:p7")

		// Seed a prior persisted Spell for wf-ghost in state/serve-watch.json.
		seed := serve.NewWatchState()
		seed.Agents["wf-ghost"] = &serve.AgentWatch{
			Last: "idle",
			Spell: &serve.Spell{
				Changes:  []int64{1},
				Steps:    map[int64]time.Time{assignSeq: t0.Add(-5 * time.Minute)}, // clock-bound
				Reported: map[int64]bool{},
			},
		}
		seedPersistedWatchState(t, dir, seed)

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.NotFound("wf-ghost")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitLoops(2)
		h.waitWatchParked()
		if got := len(fk.About("wf-ghost")); got != 1 {
			t.Fatalf("expected 1 initial AgentGet for wf-ghost, got %d", got)
		}

		// Verify 250ms -> 500ms backoff doubling.
		h.tickAndHandleAnswer(250 * time.Millisecond)
		if got := len(fk.About("wf-ghost")); got != 2 {
			t.Fatalf("expected 2 AgentGet calls at +250ms, got %d", got)
		}

		// At +500ms total (250ms after 2nd attempt), next retry is at +750ms (500ms backoff): must NOT retry yet.
		h.tick(250 * time.Millisecond)
		h.waitWatchParked()
		if got := len(fk.About("wf-ghost")); got != 2 {
			t.Fatalf("expected backoff doubling to 500ms (still 2 calls at +500ms), got %d calls", got)
		}

		// At +750ms total, 3rd attempt fires.
		h.tickAndHandleAnswer(250 * time.Millisecond)
		if got := len(fk.About("wf-ghost")); got != 3 {
			t.Fatalf("expected 3 AgentGet calls at +750ms, got %d", got)
		}

		// Step across the full default 3-minute window at 250ms increments, synchronizing each
		// scheduled retry with Run handling its ErrNotFound answer so no goroutine lags behind ticks.
		elapsed := 750 * time.Millisecond
		nextRetry := 1750 * time.Millisecond
		backoff := time.Second // clock-bound
		stepTo := func(target time.Duration) {
			for elapsed < target {
				elapsed += 250 * time.Millisecond
				if elapsed >= nextRetry && !isPersistedGone(dir, "wf-ghost") {
					h.tickAndHandleAnswer(250 * time.Millisecond)
					backoff *= 2
					if backoff > 5*time.Second { // clock-bound
						backoff = 5 * time.Second // clock-bound
					}
					nextRetry = elapsed + backoff
				} else {
					h.tick(250 * time.Millisecond)
				}
			}
			h.waitWatchParked()
		}

		// Finding 1.2: prove retries continue right up to the 3-minute boundary (2m49s -> 2m55s -> 2m59s) and stop at 3m.
		stepTo(2*time.Minute + 49*time.Second) // clock-bound
		callsAt2m49s := len(fk.About("wf-ghost"))
		stepTo(2*time.Minute + 54*time.Second) // clock-bound
		callsAt2m54s := len(fk.About("wf-ghost"))
		stepTo(2*time.Minute + 55*time.Second) // clock-bound
		callsAt2m55s := len(fk.About("wf-ghost"))
		if callsAt2m55s <= callsAt2m49s {
			t.Fatalf("expected retries to continue past 2m49s up to 2m55s (at 2m49s=%d, at 2m55s=%d)", callsAt2m49s, callsAt2m55s)
		}
		stepTo(2*time.Minute + 59*time.Second) // clock-bound
		callsAt2m59s := len(fk.About("wf-ghost"))
		if callsAt2m59s <= callsAt2m54s {
			t.Fatalf("expected retries to continue past 2m54s up to 2m59s (at 2m54s=%d, at 2m59s=%d)", callsAt2m54s, callsAt2m59s)
		}
		stepTo(3*time.Minute + 5*time.Second) // clock-bound

		// Read state/serve-watch.json BEFORE h.stop() (bounded wait) to verify immediate persistence of gone + cleared spell.
		waitUntilPersistedGone(t, dir, "wf-ghost")
		h.waitWatchParked()

		callsAt3m := len(fk.About("wf-ghost"))
		if callsAt3m > 60 {
			t.Fatalf("expected bounded exponential AgentGet count <= 60 over 3m, got %d", callsAt3m)
		}
		for _, c := range fk.Calls() {
			if c.Method == "agent list" {
				t.Fatalf("unexpected agent list call during startup expiry: %+v", c)
			}
		}
		if h.stderr.String() != "" {
			t.Fatalf("expected 0 stderr warnings on startup expiry, got %q", h.stderr.String())
		}

		// Expose wf-ghost as idle after expiry and advance +60m: 0 further calls and 0 alerts.
		fk.Set("wf-ghost", "idle", 1, "w1:p7")
		for i := 0; i < 6; i++ {
			h.tick(10 * time.Minute) // clock-bound
		}
		if got := len(fk.About("wf-ghost")); got != callsAt3m {
			t.Fatalf("expected 0 further Herdr calls after startup expiry (%d -> %d)", callsAt3m, got)
		}
		if alerts := h.getAlerts(); len(alerts) != 0 {
			t.Fatalf("expected 0 stall alerts after startup expiry, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("unreadable_panes_stays_idle", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-ghost\tw1:p7")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.NotFound("wf-ghost")

		h := startHarness(t, dir, clk, serve.Config{}, serve.Deps{Herdr: fk}, true)
		h.waitLoops(2)
		h.waitWatchParked()

		// Replace state/panes.tsv with a directory (root-safe unreadable error on ReadFile).
		panesPath := filepath.Join(dir, "state", "panes.tsv")
		if err := os.Remove(panesPath); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(panesPath, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(panesPath) })

		// Advance clock past ps.nextAt (250ms) so ps.nextAt <= now while panes.tsv is unreadable.
		h.tick(500 * time.Millisecond)
		before := h.loopCount()
		time.Sleep(50 * time.Millisecond)
		after := h.loopCount()
		if after-before > 5 {
			t.Fatalf("unreadable state/panes.tsv caused hot spin: %d loops in 50ms", after-before)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}

func TestServe_R3_AC15_RemovalAndPaneChangeDuringStartup(t *testing.T) {
	scrubServeEnv(t)

	t.Run("removal_cancels_pending_startup", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.NotFound("wf-tester")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitLoops(2)
		h.waitWatchParked()

		// Remove wf-tester before startup window expires.
		writePanesFile(t, dir)
		h.tick(200 * time.Millisecond)
		// Finding 1.3: advance past ps.nextAt (250ms) and assert loop stays idle (pendingStartup was deleted).
		h.tick(500 * time.Millisecond)
		h.waitWatchParked()
		loopsBefore := h.loopCount()
		time.Sleep(50 * time.Millisecond)
		if loopsDelta := h.loopCount() - loopsBefore; loopsDelta > 2 {
			t.Fatalf("loop spun after removal during startup: %d loops in 50ms", loopsDelta)
		}
		callsAfterRemove := len(fk.About("wf-tester"))

		// Expose wf-tester as idle on w1:p5 and advance past --stall: 0 further calls, 0 alerts.
		fk.Set("wf-tester", "idle", 1, "w1:p5")
		h.tick(20 * time.Minute) // clock-bound
		if got := len(fk.About("wf-tester")); got != callsAfterRemove {
			t.Fatalf("expected 0 further Herdr calls after removal during startup (%d -> %d)", callsAfterRemove, got)
		}
		if alerts := h.getAlerts(); len(alerts) != 0 {
			t.Fatalf("expected 0 alerts after removal during startup, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("direct_pane_change_during_pending_startup_clears_seeded_spell", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		assignSeq := eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		// Seed a prior persisted Spell with Reported[assignSeq]=true for state_change_seq 1.
		seed := serve.NewWatchState()
		seed.Agents["wf-tester"] = &serve.AgentWatch{
			Last: "idle",
			Spell: &serve.Spell{
				Changes:  []int64{1},
				Steps:    map[int64]time.Time{assignSeq: t0.Add(-20 * time.Minute)}, // clock-bound
				Reported: map[int64]bool{assignSeq: true},
			},
		}
		seedPersistedWatchState(t, dir, seed)

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.NotFound("wf-tester")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitLoops(2)
		h.waitWatchParked()

		// Direct pane change w1:p5 -> w1:p6 while wf-tester is in pendingStartup, starting at state_change_seq 1.
		fk.Set("wf-tester", "idle", 1, "w1:p6")
		writePanesFile(t, dir, "wf-tester\tw1:p6")
		h.tick(200 * time.Millisecond)
		h.waitForAgent("wf-tester")

		h.tick(9 * time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 0 {
			t.Fatalf("expected 0 alerts before --stall on new pane w1:p6, got %+v", alerts)
		}
		h.tick(time.Minute) // clock-bound
		alerts := h.getAlerts()
		if len(alerts) != 1 || !strings.Contains(alerts[0].title, "wf-tester") {
			t.Fatalf("expected 1 alert at --stall after direct pane change during pendingStartup, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	// Finding 1.4: direct pane change on an active runner clears prior Spell reusing state_change_seq 1.
	t.Run("direct_pane_change_active_runner_clears_spell", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-tester", "idle", 1, "w1:p5")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitForAgent("wf-tester")
		h.tick(10 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("expected 1 initial alert on w1:p5, got %+v", h.getAlerts())
		}

		// Direct pane change w1:p5 -> w1:p6 (no observed absence) reusing state_change_seq 1.
		fk.Set("wf-tester", "idle", 1, "w1:p6")
		writePanesFile(t, dir, "wf-tester\tw1:p6")
		h.tick(200 * time.Millisecond)
		h.waitForAgent("wf-tester")

		h.tick(9 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("unexpected alert before --stall on new pane w1:p6, got %+v", h.getAlerts())
		}
		h.tick(time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 2 {
			t.Fatalf("expected 2nd alert at --stall after direct pane change on active runner, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	// Finding 1.4: direct pane change on an R3.AC10-stopped row clears prior Spell reusing state_change_seq 1.
	t.Run("direct_pane_change_r3_ac10_stopped_clears_spell", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		fk := &herdrtest.Fake{}
		fk.Set("wf-tester", "idle", 1, "w1:p5")
		var mode atomic.Int32 // 0=normal, 1=EmptyResponse
		firstWaitStarted := make(chan struct{})
		var firstWaitOnce sync.Once
		waitErrCh := make(chan struct{})
		stub := &scriptedHerdr{
			Fake: fk,
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				if mode.Load() == 1 {
					return herdr.Agent{}, errors.New("herdr agent get: EmptyResponse")
				}
				return fk.AgentGet(ctx, name)
			},
			waitFn: func(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
				if mode.Load() == 0 && !firstWaitOnceDone(firstWaitStarted) {
					firstWaitOnce.Do(func() { close(firstWaitStarted) })
					select {
					case <-waitErrCh:
						return herdr.Agent{}, errors.New("herdr agent wait: EmptyResponse")
					case <-ctx.Done():
						return herdr.Agent{}, ctx.Err()
					}
				}
				return fk.AgentWait(ctx, name, until, timeout)
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		select {
		case <-firstWaitStarted:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("timed out waiting for initial AgentWait")
		}
		h.tick(200 * time.Millisecond)
		h.tick(10 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("expected 1 initial alert before R3.AC10 stop, got %+v", h.getAlerts())
		}

		// Trigger R3.AC10 stop leaving agentStopped["wf-tester"]="w1:p5" and Spell non-nil.
		mode.Store(1)
		close(waitErrCh)
		h.waitUntil(func() bool { return strings.Contains(h.stderr.String(), "EmptyResponse") }, "EmptyResponse warning")
		h.tick(200 * time.Millisecond)
		h.waitWatchParked()

		// Direct pane change w1:p5 -> w1:p6 (no observed absence) reusing state_change_seq 1.
		fk.Set("wf-tester", "idle", 1, "w1:p6")
		mode.Store(0)
		writePanesFile(t, dir, "wf-tester\tw1:p6")
		h.tick(200 * time.Millisecond)
		if !fk.Waiting("wf-tester") {
			t.Fatal("wf-tester did not reach AgentWait on w1:p6")
		}
		h.tick(200 * time.Millisecond)

		h.tick(9 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("unexpected alert before --stall on w1:p6, got %+v", h.getAlerts())
		}
		h.tick(time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 2 {
			t.Fatalf("expected 2nd alert at --stall after direct pane change on R3.AC10-stopped row, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}

func firstWaitOnceDone(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestServe_R3_AC16_PostLiveNotFoundAndPaneMismatch(t *testing.T) {
	scrubServeEnv(t)

	assertPersistedGone := waitUntilPersistedGone

	t.Run("a_direct_live_agent_wait_not_found", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		var calls atomic.Int32
		waitReturned := make(chan struct{})
		stub := &scriptedHerdr{
			Fake: &herdrtest.Fake{},
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				calls.Add(1)
				return herdr.Agent{Name: name, PaneID: "w1:p1", Status: "idle", Change: 1}, nil
			},
			waitFn: func(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
				calls.Add(1)
				close(waitReturned)
				return herdr.Agent{}, herdr.ErrNotFound
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 5 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		select {
		case <-waitReturned:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("timed out waiting for AgentWait ErrNotFound")
		}
		assertPersistedGone(t, dir, "wf-spec")
		h.waitWatchParked()
		callsAfter := calls.Load()
		if callsAfter != 2 {
			t.Fatalf("expected exact 2 calls (1 get + 1 wait), got %d", callsAfter)
		}

		h.tick(10 * time.Minute) // clock-bound
		if got := calls.Load(); got != callsAfter {
			t.Fatalf("expected 0 retries after post-live AgentWait ErrNotFound (%d -> %d)", callsAfter, got)
		}
		if h.stderr.String() != "" {
			t.Fatalf("expected 0 stderr warnings, got %q", h.stderr.String())
		}
		if len(h.getAlerts()) != 0 {
			t.Fatalf("expected 0 alerts, got %+v", h.getAlerts())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("b_post_retry_agent_wait_not_found", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		var getCalls, waitCalls atomic.Int32
		waitReturned := make(chan struct{})
		stub := &scriptedHerdr{
			Fake: &herdrtest.Fake{},
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				if getCalls.Add(1) == 1 {
					return herdr.Agent{}, herdr.ErrNotFound
				}
				return herdr.Agent{Name: name, PaneID: "w1:p5", Status: "idle", Change: 1}, nil
			},
			waitFn: func(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
				waitCalls.Add(1)
				close(waitReturned)
				return herdr.Agent{}, herdr.ErrNotFound
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 5 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		h.waitLoops(2)
		h.waitWatchParked()
		h.tick(250 * time.Millisecond)

		select {
		case <-waitReturned:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("timed out waiting for post-retry AgentWait ErrNotFound")
		}
		assertPersistedGone(t, dir, "wf-tester")
		h.waitWatchParked()
		getsAfter := getCalls.Load()

		h.tick(10 * time.Minute) // clock-bound
		if got := getCalls.Load(); got != getsAfter {
			t.Fatalf("post-retry AgentWait ErrNotFound must not re-enter startup retries (%d -> %d)", getsAfter, got)
		}
		if h.stderr.String() != "" {
			t.Fatalf("expected 0 stderr warnings, got %q", h.stderr.String())
		}
		if len(h.getAlerts()) != 0 {
			t.Fatalf("expected 0 alerts, got %+v", h.getAlerts())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("c_clarifying_agent_get_not_found", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		var getCalls, waitCalls atomic.Int32
		clarified := make(chan struct{})
		stub := &scriptedHerdr{
			Fake: &herdrtest.Fake{},
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				if getCalls.Add(1) == 1 {
					return herdr.Agent{Name: name, PaneID: "w1:p1", Status: "idle", Change: 1}, nil
				}
				close(clarified)
				return herdr.Agent{}, herdr.ErrNotFound
			},
			waitFn: func(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
				waitCalls.Add(1)
				return herdr.Agent{}, errors.New("herdr wait stream closed")
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 5 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		select {
		case <-clarified:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("timed out waiting for clarifying AgentGet")
		}
		assertPersistedGone(t, dir, "wf-spec")
		h.waitWatchParked()
		getsAfter := getCalls.Load()

		h.tick(10 * time.Minute) // clock-bound
		if got := getCalls.Load(); got != getsAfter {
			t.Fatalf("clarifying AgentGet ErrNotFound must not retry (%d -> %d)", getsAfter, got)
		}
		if h.stderr.String() != "" {
			t.Fatalf("expected 0 stderr warnings, got %q", h.stderr.String())
		}
		if len(h.getAlerts()) != 0 {
			t.Fatalf("expected 0 alerts, got %+v", h.getAlerts())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("d_initial_get_pane_mismatch", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p2")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-spec", "idle", 1, "w1:p9")

		h := startHarness(t, dir, clk, serve.Config{Stall: 5 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitLoops(2)
		h.waitWatchParked()
		assertPersistedGone(t, dir, "wf-spec")

		h.tick(10 * time.Minute) // clock-bound
		if got := len(fk.About("wf-spec")); got != 1 {
			t.Fatalf("expected exact 1 call on initial pane mismatch, got %d", got)
		}
		if h.stderr.String() != "" {
			t.Fatalf("expected 0 stderr warnings, got %q", h.stderr.String())
		}
		if len(h.getAlerts()) != 0 {
			t.Fatalf("expected 0 alerts, got %+v", h.getAlerts())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("d_active_wait_pane_mismatch", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p2")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-spec", "idle", 1, "w1:p2")

		h := startHarness(t, dir, clk, serve.Config{Stall: 5 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitForAgent("wf-spec")

		fk.Set("wf-spec", "working", 2, "w1:p9")
		h.waitUntil(func() bool { return !fk.Blocked("wf-spec") }, "AgentWait exit on pane mismatch")
		assertPersistedGone(t, dir, "wf-spec")
		h.waitWatchParked()
		callsAfter := len(fk.About("wf-spec"))

		h.tick(10 * time.Minute) // clock-bound
		if got := len(fk.About("wf-spec")); got != callsAfter {
			t.Fatalf("expected 0 further calls after active wait pane mismatch (%d -> %d)", callsAfter, got)
		}
		if h.stderr.String() != "" {
			t.Fatalf("expected 0 stderr warnings, got %q", h.stderr.String())
		}
		if len(h.getAlerts()) != 0 {
			t.Fatalf("expected 0 alerts, got %+v", h.getAlerts())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	// Finding 1.3: pane mismatch on a retry AgentGet after an initial ErrNotFound clears pendingStartup (no hot spin).
	t.Run("e_retry_get_pane_mismatch_clears_pending_startup", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p2")

		var getCalls atomic.Int32
		stub := &scriptedHerdr{
			Fake: &herdrtest.Fake{},
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				if getCalls.Add(1) == 1 {
					return herdr.Agent{}, herdr.ErrNotFound
				}
				return herdr.Agent{Name: name, PaneID: "w1:p9", Status: "idle", Change: 1}, nil
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 5 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		h.waitLoops(2)
		h.waitWatchParked()

		// Retry AgentGet at +250ms returns mismatched pane w1:p9.
		h.tickAndHandleAnswer(250 * time.Millisecond)
		assertPersistedGone(t, dir, "wf-tester")
		callsAfter := getCalls.Load()
		if callsAfter != 2 {
			t.Fatalf("expected 2 AgentGet calls (1 ErrNotFound + 1 pane mismatch), got %d", callsAfter)
		}

		// Advance past old retry backoff and verify main loop stays idle (pendingStartup was deleted).
		h.tick(time.Second) // clock-bound
		h.waitWatchParked()
		loopsBefore := h.loopCount()
		time.Sleep(50 * time.Millisecond)
		if loopsDelta := h.loopCount() - loopsBefore; loopsDelta > 2 {
			t.Fatalf("loop spun after pane mismatch following ErrNotFound retry: %d loops in 50ms", loopsDelta)
		}

		h.tick(10 * time.Minute) // clock-bound
		if got := getCalls.Load(); got != callsAfter {
			t.Fatalf("expected 0 further calls after retry pane mismatch (%d -> %d)", callsAfter, got)
		}
		if h.stderr.String() != "" {
			t.Fatalf("expected 0 stderr warnings, got %q", h.stderr.String())
		}
		if len(h.getAlerts()) != 0 {
			t.Fatalf("expected 0 alerts, got %+v", h.getAlerts())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}

func TestServe_R3_AC17_PaneIDReuseAfterObservedRemoval(t *testing.T) {
	scrubServeEnv(t)

	t.Run("a_watched_prior_free_short", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-tester", "idle", 1, "w1:p5")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitForAgent("wf-tester")
		h.tick(6 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 0 {
			t.Fatalf("expected 0 alerts at 6m, got %+v", h.getAlerts())
		}

		// Observed absence from state/panes.tsv.
		writePanesFile(t, dir)
		h.tick(200 * time.Millisecond)
		h.tick(10 * time.Minute) // clock-bound

		// Re-add wf-tester on same pane w1:p5 with delayed start reusing state_change_seq 1.
		fk.NotFound("wf-tester")
		beforeReadd := len(fk.About("wf-tester"))
		writePanesFile(t, dir, "wf-tester\tw1:p5")
		h.tickAndHandleAnswer(200 * time.Millisecond)
		if len(fk.About("wf-tester")) <= beforeReadd {
			t.Fatalf("expected delayed ErrNotFound after re-add")
		}
		fk.Set("wf-tester", "idle", 1, "w1:p5")
		h.tick(250 * time.Millisecond)
		h.waitForAgent("wf-tester")

		if alerts := h.getAlerts(); len(alerts) != 0 {
			t.Fatalf("subcase (a): stale spell caused immediate alert after re-add: %+v", alerts)
		}
		h.tick(9 * time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 0 {
			t.Fatalf("subcase (a): stale spell caused early alert before --stall: %+v", alerts)
		}
		h.tick(time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 1 || !strings.Contains(alerts[0].title, "wf-tester") {
			t.Fatalf("subcase (a): expected 1 alert at --stall after re-add, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("b_watched_prior_notified", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-tester", "idle", 1, "w1:p5")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitForAgent("wf-tester")
		h.tick(10 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("expected 1 initial alert, got %+v", h.getAlerts())
		}

		// Observed absence from state/panes.tsv.
		writePanesFile(t, dir)
		h.tick(200 * time.Millisecond)

		// Re-add wf-tester on same pane w1:p5 with delayed start reusing state_change_seq 1.
		fk.NotFound("wf-tester")
		beforeReadd := len(fk.About("wf-tester"))
		writePanesFile(t, dir, "wf-tester\tw1:p5")
		h.tickAndHandleAnswer(200 * time.Millisecond)
		if len(fk.About("wf-tester")) <= beforeReadd {
			t.Fatalf("expected delayed ErrNotFound after re-add")
		}
		fk.Set("wf-tester", "idle", 1, "w1:p5")
		h.tick(250 * time.Millisecond)
		h.waitForAgent("wf-tester")

		h.tick(9 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("subcase (b): unexpected alert before --stall, got %+v", h.getAlerts())
		}
		h.tick(time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 2 {
			t.Fatalf("subcase (b): stale spell suppressed new alert after re-add (total=%d): %+v", len(alerts), alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("c_r3_ac10_stopped_removal", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		fk := &herdrtest.Fake{}
		fk.Set("wf-tester", "idle", 1, "w1:p5")
		var mode atomic.Int32 // 0=normal, 1=EmptyResponse on wait+get, 2=NotFound once then normal
		firstWaitStarted := make(chan struct{})
		var firstWaitOnce sync.Once
		waitErrCh := make(chan struct{})
		var nfSent atomic.Bool
		stub := &scriptedHerdr{
			Fake: fk,
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				switch mode.Load() {
				case 1:
					return herdr.Agent{}, errors.New("herdr agent get: EmptyResponse")
				case 2:
					if !nfSent.Swap(true) {
						return herdr.Agent{}, herdr.ErrNotFound
					}
					return fk.AgentGet(ctx, name)
				default:
					return fk.AgentGet(ctx, name)
				}
			},
			waitFn: func(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
				if mode.Load() == 0 {
					firstWaitOnce.Do(func() { close(firstWaitStarted) })
					select {
					case <-waitErrCh:
						return herdr.Agent{}, errors.New("herdr agent wait: EmptyResponse")
					case <-ctx.Done():
						return herdr.Agent{}, ctx.Err()
					}
				}
				return fk.AgentWait(ctx, name, until, timeout)
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		select {
		case <-firstWaitStarted:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("timed out waiting for initial AgentWait in subcase (c)")
		}
		h.tick(200 * time.Millisecond)
		// Reach initial alert at 10m (so Spell.Reported[seq]=true).
		h.tick(10 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("expected 1 initial alert before R3.AC10 stop, got %+v", h.getAlerts())
		}

		// Trigger R3.AC10 EmptyResponse stop (watch.Lose leaves Spell non-nil).
		mode.Store(1)
		close(waitErrCh)
		h.waitUntil(func() bool { return strings.Contains(h.stderr.String(), "EmptyResponse") }, "R3.AC10 EmptyResponse warning")
		h.tick(200 * time.Millisecond)

		// Observed absence from state/panes.tsv must clear Spell for the R3.AC10-stopped row!
		writePanesFile(t, dir)
		h.tick(200 * time.Millisecond)

		// Re-add wf-tester on same pane w1:p5 with delayed start (1 ErrNotFound then idle at state_change_seq 1).
		mode.Store(2)
		writePanesFile(t, dir, "wf-tester\tw1:p5")
		h.tickAndHandleAnswer(200 * time.Millisecond)
		if !nfSent.Load() {
			t.Fatal("expected delayed ErrNotFound on re-add")
		}
		h.tick(250 * time.Millisecond)
		if !fk.Waiting("wf-tester") {
			t.Fatal("wf-tester did not reach AgentWait after re-add")
		}
		h.tick(200 * time.Millisecond)

		h.tick(9 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("subcase (c): unexpected alert before --stall, got %+v", h.getAlerts())
		}
		h.tick(time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 2 {
			t.Fatalf("subcase (c): stale spell suppressed new alert after R3.AC10 removal and re-add (total=%d): %+v", len(alerts), alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("d_after_r3_ac14_expiry", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.NotFound("wf-tester")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitLoops(2)
		h.waitWatchParked()
		h.tick(4 * time.Minute) // clock-bound
		waitUntilPersistedGone(t, dir, "wf-tester")
		h.waitWatchParked()

		// Observed absence, then re-add on w1:p5 with delayed start.
		writePanesFile(t, dir)
		h.tick(200 * time.Millisecond)
		writePanesFile(t, dir, "wf-tester\tw1:p5")
		beforeReadd := len(fk.About("wf-tester"))
		h.tickAndHandleAnswer(200 * time.Millisecond)
		if len(fk.About("wf-tester")) <= beforeReadd {
			t.Fatal("expected fresh ErrNotFound after re-add")
		}

		fk.Set("wf-tester", "idle", 1, "w1:p5")
		h.tick(250 * time.Millisecond)
		h.waitForAgent("wf-tester")

		h.tick(9 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 0 {
			t.Fatalf("subcase (d): unexpected early alert, got %+v", h.getAlerts())
		}
		h.tick(time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 1 || !strings.Contains(alerts[0].title, "wf-tester") {
			t.Fatalf("subcase (d): expected 1 alert at --stall, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("e_different_agent_reuses_pane", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.addItem(t0, "B", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.assign(t0, "B", "wf-impl2", "implementation")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-tester", "idle", 1, "w1:p5")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitForAgent("wf-tester")

		writePanesFile(t, dir)
		h.tick(200 * time.Millisecond)

		fk.NotFound("wf-impl2")
		writePanesFile(t, dir, "wf-impl2\tw1:p5")
		h.tickAndHandleAnswer(200 * time.Millisecond)
		if len(fk.About("wf-impl2")) != 1 {
			t.Fatalf("expected 1 initial ErrNotFound for wf-impl2, got %d", len(fk.About("wf-impl2")))
		}

		fk.Set("wf-impl2", "idle", 1, "w1:p5")
		h.tick(250 * time.Millisecond)
		h.waitForAgent("wf-impl2")

		h.tick(9 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 0 {
			t.Fatalf("subcase (e): unexpected early alert, got %+v", h.getAlerts())
		}
		h.tick(time.Minute) // clock-bound
		if alerts := h.getAlerts(); len(alerts) != 1 || !strings.Contains(alerts[0].title, "wf-impl2") {
			t.Fatalf("subcase (e): expected 1 alert for wf-impl2 at --stall, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("r3_ac4_retained_row_restart_keeps_spell", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-tester\tw1:p5")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-tester", "idle", 1, "w1:p5")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitForAgent("wf-tester")
		h.tick(10 * time.Minute) // clock-bound
		if len(h.getAlerts()) != 1 {
			t.Fatalf("expected 1 alert before restart, got %+v", h.getAlerts())
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop 1: %v", err)
		}

		h2 := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h2.waitForAgent("wf-tester")
		h2.tick(30 * time.Minute) // clock-bound
		if alerts := h2.getAlerts(); len(alerts) != 0 {
			t.Fatalf("R3.AC4 violated: retained row across restart re-notified: %+v", alerts)
		}
		if err := h2.stop(); err != nil {
			t.Fatalf("stop 2: %v", err)
		}
	})
}

func TestServe_R3_AC18_StoppedRowPersistsAcrossPanesRewrite(t *testing.T) {
	scrubServeEnv(t)

	t.Run("stopped_by_r3_ac10_empty_response", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.addItem(t0, "B", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		fk := &herdrtest.Fake{}
		fk.Set("wf-tester", "idle", 1, "w1:p5")
		var specCalls atomic.Int32
		stub := &scriptedHerdr{
			Fake: fk,
			getFn: func(ctx context.Context, name string) (herdr.Agent, error) {
				if name == "wf-spec" {
					specCalls.Add(1)
					return herdr.Agent{}, errors.New("herdr agent get: EmptyResponse")
				}
				return fk.AgentGet(ctx, name)
			},
		}

		clk := clocktest.New(t0)
		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: stub}, true) // clock-bound
		h.waitUntil(func() bool { return strings.Contains(h.stderr.String(), "wf-spec") }, "wf-spec EmptyResponse warning")
		h.tick(200 * time.Millisecond)
		callsBeforeRewrite := specCalls.Load()

		// Rewrite panes.tsv keeping wf-spec\tw1:p1 and appending wf-tester\tw1:p5.
		writePanesFile(t, dir, "wf-spec\tw1:p1", "wf-tester\tw1:p5")
		h.tick(200 * time.Millisecond)
		if !fk.Waiting("wf-tester") {
			t.Fatal("wf-tester did not enter AgentWait")
		}
		h.tick(200 * time.Millisecond)
		h.tick(10 * time.Minute) // clock-bound

		if got := specCalls.Load(); got != callsBeforeRewrite {
			t.Fatalf("stopped wf-spec received extra Herdr calls after panes.tsv rewrite (%d -> %d)", callsBeforeRewrite, got)
		}
		alerts := h.getAlerts()
		if len(alerts) != 1 || !strings.Contains(alerts[0].title, "wf-tester") {
			t.Fatalf("expected 1 alert for wf-tester only, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("stopped_by_r3_ac14_startup_expiry", func(t *testing.T) {
		dir := newScratchFactory(t)
		t0 := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.addItem(t0, "B", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		eb.assign(t0, "", "wf-tester", "test")
		eb.fold()
		eb.writeLog(dir)
		writePanesFile(t, dir, "wf-spec\tw1:p1")

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.NotFound("wf-spec")
		fk.Set("wf-tester", "idle", 1, "w1:p5")

		h := startHarness(t, dir, clk, serve.Config{Stall: 10 * time.Minute}, serve.Deps{Herdr: fk}, true) // clock-bound
		h.waitLoops(2)
		h.waitWatchParked()
		h.tick(4 * time.Minute) // clock-bound
		waitUntilPersistedGone(t, dir, "wf-spec")
		h.waitWatchParked()
		callsBeforeRewrite := len(fk.About("wf-spec"))

		// Expose wf-spec as idle, then rewrite panes.tsv keeping wf-spec\tw1:p1 and appending wf-tester\tw1:p5.
		fk.Set("wf-spec", "idle", 1, "w1:p1")
		writePanesFile(t, dir, "wf-spec\tw1:p1", "wf-tester\tw1:p5")
		h.tick(200 * time.Millisecond)
		h.waitForAgent("wf-tester")
		h.tick(10 * time.Minute) // clock-bound

		if got := len(fk.About("wf-spec")); got != callsBeforeRewrite {
			t.Fatalf("expired wf-spec received extra Herdr calls after panes.tsv rewrite (%d -> %d)", callsBeforeRewrite, got)
		}
		alerts := h.getAlerts()
		if len(alerts) != 1 || !strings.Contains(alerts[0].title, "wf-tester") {
			t.Fatalf("expected 1 alert for wf-tester only, got %+v", alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})
}
