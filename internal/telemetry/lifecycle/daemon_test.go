package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

func TestLifecycle_R2_AC4_DaemonSampleIntervalSchedule(t *testing.T) {
	// Subtest 1: --sample-interval 1s across 3.5s on injected clock -> 4 samples spaced >= 1s.
	t.Run("sample_interval_1s", func(t *testing.T) {
		e := newLCTestEnv(t)
		curTime := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
		endTime := curTime.Add(3500 * time.Millisecond)
		var mu sync.Mutex
		var sampleTimes []time.Time

		ctx, cancel := context.WithCancel(context.Background())
		var logBuf bytes.Buffer
		err := RunLoop(ctx, e.factory, LoopOptions{
			Interval:       500 * time.Millisecond,
			SampleInterval: 1 * time.Second, // clock-bound
			Now: func() time.Time {
				mu.Lock()
				defer mu.Unlock()
				return curTime
			},
			After: func(d time.Duration) <-chan time.Time {
				mu.Lock()
				curTime = curTime.Add(d)
				tNow := curTime
				mu.Unlock()
				if tNow.After(endTime) {
					cancel()
				}
				ch := make(chan time.Time, 1)
				ch <- tNow
				return ch
			},
			Zone: time.UTC,
			Log:  &logBuf,
			Sample: func(context.Context) error {
				mu.Lock()
				sampleTimes = append(sampleTimes, curTime)
				mu.Unlock()
				return nil
			},
			Export:        func(context.Context) error { return nil },
			TelemetryOpts: e.opts(),
		})
		if err != nil {
			t.Fatalf("RunLoop err: %v", err)
		}
		if len(sampleTimes) < 3 || len(sampleTimes) > 4 {
			t.Fatalf("expected 3-4 samples across 3.5s with 1s interval, got %d: %v", len(sampleTimes), sampleTimes)
		}
		for i := 1; i < len(sampleTimes); i++ {
			if diff := sampleTimes[i].Sub(sampleTimes[i-1]); diff < time.Second { // clock-bound
				t.Fatalf("samples %d and %d spaced by %v < 1s", i-1, i, diff)
			}
		}
	})

	// Subtest 2: default 60s sample interval across 3s -> only 1 initial sample.
	t.Run("default_60s_interval", func(t *testing.T) {
		e := newLCTestEnv(t)
		curTime := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
		endTime := curTime.Add(3 * time.Second) // clock-bound
		var mu sync.Mutex
		samples := 0

		ctx, cancel := context.WithCancel(context.Background())
		var logBuf bytes.Buffer
		err := RunLoop(ctx, e.factory, LoopOptions{
			Interval: 1 * time.Second, // clock-bound
			Now: func() time.Time {
				mu.Lock()
				defer mu.Unlock()
				return curTime
			},
			After: func(d time.Duration) <-chan time.Time {
				mu.Lock()
				curTime = curTime.Add(d)
				tNow := curTime
				mu.Unlock()
				if !tNow.Before(endTime) {
					cancel()
				}
				ch := make(chan time.Time, 1)
				ch <- tNow
				return ch
			},
			Zone: time.UTC,
			Log:  &logBuf,
			Sample: func(context.Context) error {
				mu.Lock()
				samples++
				mu.Unlock()
				return nil
			},
			Export:        func(context.Context) error { return nil },
			TelemetryOpts: e.opts(),
		})
		if err != nil {
			t.Fatalf("RunLoop err: %v", err)
		}
		if samples != 1 {
			t.Fatalf("expected 1 initial sample over 3s with default 60s interval, got %d", samples)
		}
	})
}

func TestLifecycle_R2_AC9_DaemonSurvivesSampleFailureAndRecovers(t *testing.T) {
	e := newLCTestEnv(t)
	e.setLockDir(filepath.Join(e.root, "locks"))

	curTime := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	sampleAttempts := 0
	var logBuf bytes.Buffer

	ctx, cancel := context.WithCancel(context.Background())
	sOpts := e.sampleOpts(nil, 44.5)
	sOpts.After = time.After
	sOpts.Now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curTime
	}
	sOpts.StatusRead = func(sctx context.Context, dir string, stOpts status.Options) (*status.Result, error) {
		mu.Lock()
		sampleAttempts++
		n := sampleAttempts
		mu.Unlock()
		if n == 1 {
			return nil, errors.New("temporary failure")
		}
		return status.Read(sctx, dir, stOpts)
	}

	err := RunLoop(ctx, e.factory, LoopOptions{
		Interval:       1 * time.Second, // clock-bound
		SampleInterval: 1 * time.Second, // clock-bound
		Now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return curTime
		},
		After: func(d time.Duration) <-chan time.Time {
			mu.Lock()
			curTime = curTime.Add(d)
			tNow := curTime
			mu.Unlock()
			ch := make(chan time.Time, 1)
			ch <- tNow
			return ch
		},
		Zone:          time.UTC,
		Log:           &logBuf,
		TelemetryOpts: e.opts(),
		SampleOpts:    sOpts,
		OnTick: func() {
			mu.Lock()
			n := sampleAttempts
			mu.Unlock()
			if n >= 2 {
				cancel()
			}
		},
	})
	if err != nil {
		t.Fatalf("RunLoop err: %v", err)
	}
	if len(gaugePoints(t, e.collector.Metrics(), "factory.agents")) == 0 ||
		len(gaugePoints(t, e.collector.Metrics(), "factory.disk.free_gb")) == 0 {
		t.Fatalf("expected tick 2 live gauges delivered after tick 1 failure")
	}
	logStr := logBuf.String()
	if !strings.Contains(logStr, "sample failed:") || !strings.Contains(logStr, "sample ok") {
		t.Fatalf("expected failure and recovery transitions in log, got:\n%s", logStr)
	}
}

func TestLifecycle_R20_AC5_DaemonLogsTransitionsAndRetries503To200(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent("2026-12-04T09:01:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "retry-me", "source": "s"}, "")
	e.collector.SetStatuses(503, 503, 200, 200, 200)

	curTime := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	ticks := 0
	ctx, cancel := context.WithCancel(context.Background())

	err := RunLoop(ctx, e.factory, LoopOptions{
		Interval:       1 * time.Second,  // clock-bound
		SampleInterval: 60 * time.Second, // clock-bound
		Now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return curTime
		},
		After: func(d time.Duration) <-chan time.Time {
			mu.Lock()
			curTime = curTime.Add(d)
			tNow := curTime
			mu.Unlock()
			ch := make(chan time.Time, 1)
			ch <- tNow
			return ch
		},
		Zone:          time.UTC,
		Sample:        func(context.Context) error { return nil },
		TelemetryOpts: e.opts(),
		OnTick: func() {
			mu.Lock()
			ticks++
			n := ticks
			mu.Unlock()
			if n >= 3 {
				cancel()
			}
		},
	})
	if err != nil {
		t.Fatalf("RunLoop err: %v", err)
	}
	// Collector records all attempts (2x 503 + 1x 200), and lifecycle.json LastSeq advances only after 200.
	if len(logsByEvent(e.collector.Logs(), "retro.signal")) != 3 {
		t.Fatalf("expected 3 retro.signal attempts (2x 503 + 1x 200), got %d", len(logsByEvent(e.collector.Logs(), "retro.signal")))
	}
	st, err := LoadLifecycle(filepath.Join(e.factory, "state", "telemetry"), false)
	if err != nil || st.LastSeq != 2 {
		t.Fatalf("expected LastSeq=2 after 200 retry, got %+v err=%v", st, err)
	}
	rawLog, err := os.ReadFile(filepath.Join(e.factory, "state", "telemetry", "daemon.log"))
	if err != nil {
		t.Fatal(err)
	}
	logText := string(rawLog)
	if strings.Count(logText, "export failed:") != 1 || strings.Count(logText, "export ok") != 1 {
		t.Fatalf("expected export failed once and export ok once in daemon.log, got:\n%s", logText)
	}
}

func TestLifecycle_RunLoopDisabledAndSigtermDuringSample(t *testing.T) {
	// 1. Disabled RunLoop returns nil without creating state/telemetry/.
	eDis := newLCTestEnv(t)
	delete(eDis.env, "OTEL_EXPORTER_OTLP_ENDPOINT")
	if err := RunLoop(context.Background(), eDis.factory, LoopOptions{TelemetryOpts: eDis.opts()}); err != nil {
		t.Fatalf("disabled RunLoop err: %v", err)
	}
	if _, err := os.Stat(filepath.Join(eDis.factory, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("disabled RunLoop must not create state/telemetry/")
	}

	// 2. When daemon.lock is held, RunLoop returns ErrDaemonAlreadyRunning (protecting factory serve contract).
	eLock := newLCTestEnv(t)
	stateDir := filepath.Join(eLock.factory, "state", "telemetry")
	held, err := TryLockDaemon(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseFlock(held)
	if err := RunLoop(context.Background(), eLock.factory, LoopOptions{TelemetryOpts: eLock.opts()}); !errors.Is(err, ErrDaemonAlreadyRunning) {
		t.Fatalf("RunLoop with held daemon.lock = %v, want ErrDaemonAlreadyRunning", err)
	}

	// 3. SIGTERM (ctx cancel) during blocked Sample logs zero errors and runs zero Export.
	eSig := newLCTestEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	inSample := make(chan struct{})
	exportCalled := false
	var logBuf bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- RunLoop(ctx, eSig.factory, LoopOptions{
			Log: &logBuf,
			Sample: func(sctx context.Context) error {
				close(inSample)
				<-sctx.Done()
				return sctx.Err()
			},
			Export: func(context.Context) error {
				exportCalled = true
				return nil
			},
			TelemetryOpts: eSig.opts(),
		})
	}()
	<-inSample
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("RunLoop after ctx cancel during Sample err: %v", err)
	}
	if exportCalled {
		t.Fatalf("Export must NOT be launched after ctx canceled during Sample")
	}
	if strings.Contains(logBuf.String(), "sample failed") {
		t.Fatalf("ctx cancel during Sample must not log sample failed: %q", logBuf.String())
	}

	// 4. Finding 1.6: permanently-blocked Export has exportCtx canceled after shutdownGrace on ctx.Done().
	eGrace := newLCTestEnv(t)
	eGrace.env["OTEL_EXPORTER_OTLP_TIMEOUT"] = "10"
	gCtx, gCancel := context.WithCancel(context.Background())
	inExport := make(chan struct{})
	exportCanceled := make(chan struct{})
	graceFired := make(chan time.Time, 1)
	gDone := make(chan error, 1)
	go func() {
		gDone <- RunLoop(gCtx, eGrace.factory, LoopOptions{
			Log:    &bytes.Buffer{},
			Sample: func(context.Context) error { return nil },
			After: func(d time.Duration) <-chan time.Time {
				graceFired <- time.Now().Add(d)
				return graceFired
			},
			Export: func(ectx context.Context) error {
				close(inExport)
				<-ectx.Done()
				close(exportCanceled)
				return ectx.Err()
			},
			TelemetryOpts: eGrace.opts(),
		})
	}()
	<-inExport
	gCancel()
	select {
	case <-exportCanceled:
	case <-time.After(2 * time.Second): // clock-bound
		t.Fatal("exportCtx was not canceled after shutdownGrace")
	}
	if err := <-gDone; err != nil {
		t.Fatalf("RunLoop after grace cancel err: %v", err)
	}
}

func TestLifecycle_StopDaemonErrorIfLockStaysHeld(t *testing.T) {
	// Sub-case A (Finding 1.6): daemon.lock held without a readable daemon.pid returns unknown-pid error.
	eNoPID := newLCTestEnv(t)
	noPIDState := filepath.Join(eNoPID.factory, "state", "telemetry")
	heldNoPID, err := TryLockDaemon(noPIDState, true)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseFlock(heldNoPID)
	if _, err := StopDaemon(context.Background(), eNoPID.factory, StopOptions{TelemetryOpts: eNoPID.opts()}); err == nil || !strings.Contains(err.Error(), "pid is unknown") {
		t.Fatalf("expected unknown pid error, got %v", err)
	}

	e := newLCTestEnv(t)
	// Fast timeout (1ms) so StopDaemon never waits default 10s!
	e.env["OTEL_EXPORTER_OTLP_TIMEOUT"] = "1"
	stateDir := filepath.Join(e.factory, "state", "telemetry")

	// Hold daemon.lock in-process.
	held, err := TryLockDaemon(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseFlock(held)

	// Write a just-exited short-lived child PID (NEVER os.Getpid(), which would SIGKILL go test!).
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	deadPID := cmd.Process.Pid
	if err := WritePID(stateDir, deadPID); err != nil {
		t.Fatal(err)
	}

	_, err = StopDaemon(context.Background(), e.factory, StopOptions{
		Grace:         5 * time.Millisecond,
		KillGrace:     5 * time.Millisecond,
		PollInterval:  1 * time.Millisecond,
		TelemetryOpts: e.opts(),
	})
	if err == nil || !strings.Contains(err.Error(), "did not stop") {
		t.Fatalf("expected 'did not stop' error, got %v", err)
	}
	// daemon.pid MUST remain intact when stop fails!
	if _, statErr := os.Stat(filepath.Join(stateDir, "daemon.pid")); statErr != nil {
		t.Fatalf("daemon.pid must remain intact on failed stop: %v", statErr)
	}
}
