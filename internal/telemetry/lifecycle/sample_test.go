package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

func (e *lcTestEnv) setLockDir(lockDir string) {
	e.t.Helper()
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	envText := fmt.Sprintf("ROUND=%s\nLOCK_DIR=%s\n", e.roundName, lockDir)
	if err := os.WriteFile(filepath.Join(e.factory, "factory.env"), []byte(envText), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *lcTestEnv) sampleOpts(fh *herdrtest.Fake, diskFree float64) LiveSampleOptions {
	if fh == nil {
		fh = &herdrtest.Fake{}
	}
	return LiveSampleOptions{
		LookupEnv: func(k string) (string, bool) {
			v, ok := e.env[k]
			return v, ok
		},
		Now:  func() time.Time { return e.now },
		Zone: time.UTC,
		StatusOpts: &status.Options{
			Herdr:    fh,
			HerdrEnv: true,
			DiskFree: func(string) (float64, error) { return diskFree, nil },
		},
	}
}

func createHeldLock(t *testing.T, lockDir, resource, factoryRealDir, ownerLine string) {
	t.Helper()
	dir := filepath.Join(lockDir, resource+".lock")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "owner"), []byte(ownerLine+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if factoryRealDir != "" {
		if err := os.WriteFile(filepath.Join(dir, "root"), []byte(factoryRealDir+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func createDirtyLock(t *testing.T, lockDir, resource string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(lockDir, resource+".dirty"), []byte("dirty "+resource+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLifecycle_R2_AC1_LiveSampleProducesLiveGaugesAndAttention(t *testing.T) {
	e := newLCTestEnv(t)
	lockDir := filepath.Join(e.root, "locks")
	e.setLockDir(lockDir)
	ownerTime := e.now.Add(-45 * time.Second).UTC().Format("2006-01-02T15:04:05Z") // clock-bound
	createHeldLock(t, lockDir, "db", e.realFactory, "t-impl "+ownerTime+" 12345")
	createDirtyLock(t, lockDir, "cache")

	fh := &herdrtest.Fake{
		List: []herdr.Agent{{Name: "t-spec", Status: "working"}},
	}

	n, dis, err := RunSample(context.Background(), e.factory, e.sampleOpts(fh, 55.25))
	if err != nil || dis || n == 0 {
		t.Fatalf("RunSample = (%d, %v, %v)", n, dis, err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	metrics := e.collector.Metrics()
	for _, name := range []string{
		"factory.agents", "factory.lock.held_seconds", "factory.disk.free_gb",
		"factory.disk.min_free_gb", "factory.attention.count",
	} {
		if len(gaugePoints(t, metrics, name)) == 0 {
			t.Fatalf("missing live gauge %s", name)
		}
	}
	if len(logsByEvent(e.collector.Logs(), "factory.attention")) == 0 {
		t.Fatalf("expected factory.attention log for dirty resource")
	}
}

func TestLifecycle_R2_AC3_SingleExportPassNoStatusOrHerdr(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)

	// Finding 0.11: set HERDR_ENV=1 and prepend stub herdr script in PATH recording invocations to sentinel file.
	stubBin := filepath.Join(e.root, "stubbin")
	sentinel := filepath.Join(e.root, "herdr-called")
	if err := os.MkdirAll(stubBin, 0o755); err != nil {
		t.Fatal(err)
	}
	stubScript := fmt.Sprintf("#!/bin/sh\necho called >> %q\nexit 0\n", sentinel)
	if err := os.WriteFile(filepath.Join(stubBin, "herdr"), []byte(stubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("PATH", stubBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatalf("ExportPass invoked herdr!")
	}
	metrics := e.collector.Metrics()
	for _, live := range []string{
		"factory.agents", "factory.lock.held_seconds", "factory.disk.free_gb",
		"factory.disk.min_free_gb", "factory.attention.count",
	} {
		if len(gaugePoints(t, metrics, live)) != 0 {
			t.Fatalf("ExportPass must not emit live gauge %s", live)
		}
	}
	// Positive contrast: event-log records WERE exported.
	if len(spansByName(e.collector.Spans(), "item.phase")) != 2 || len(gaugePoints(t, metrics, "factory.items")) == 0 {
		t.Fatalf("positive contrast failed: event-log records missing")
	}
}

func TestLifecycle_R2_AC6_StatusFailureAnd60sTimeoutNoLiveRecords(t *testing.T) {
	// Case 1: StatusRead returns error.
	t.Run("error", func(t *testing.T) {
		e := newLCTestEnv(t)
		opts := e.sampleOpts(nil, 50)
		opts.StatusRead = func(context.Context, string, status.Options) (*status.Result, error) {
			return nil, errors.New("boom")
		}
		if _, _, err := RunSample(context.Background(), e.factory, opts); err == nil {
			t.Fatal("expected error")
		}
		if _, err := os.Stat(filepath.Join(e.factory, "state", "telemetry", "events.jsonl")); !os.IsNotExist(err) {
			t.Fatalf("failed sample must not write events.jsonl")
		}
	})

	// Case 2: invalid FACTORY_LOW_DISK_GB.
	t.Run("invalid_low_disk", func(t *testing.T) {
		e := newLCTestEnv(t)
		e.env["FACTORY_LOW_DISK_GB"] = "abc"
		if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err == nil {
			t.Fatal("expected error on invalid FACTORY_LOW_DISK_GB")
		}
		if _, err := os.Stat(filepath.Join(e.factory, "state", "telemetry", "events.jsonl")); !os.IsNotExist(err) {
			t.Fatalf("failed sample must not write events.jsonl")
		}
	})

	// Case 3: hanging StatusRead canceled at 60s on injected After.
	t.Run("timeout_60s", func(t *testing.T) {
		e := newLCTestEnv(t)
		canceled := make(chan struct{})
		fire := make(chan time.Time, 1)
		opts := e.sampleOpts(nil, 50)
		opts.After = func(d time.Duration) <-chan time.Time {
			if d >= 60*time.Second { // clock-bound
				fire <- e.now.Add(d)
			}
			return fire
		}
		opts.StatusRead = func(ctx context.Context, _ string, _ status.Options) (*status.Result, error) {
			<-ctx.Done()
			close(canceled)
			return nil, ctx.Err()
		}
		_, _, err := RunSample(context.Background(), e.factory, opts)
		if err == nil || !strings.Contains(err.Error(), "no answer in 60 s") {
			t.Fatalf("expected 60s timeout error, got %v", err)
		}
		select {
		case <-canceled:
		case <-time.After(2 * time.Second): // clock-bound
			t.Fatal("hanging StatusRead context was not canceled")
		}
		if _, err := os.Stat(filepath.Join(e.factory, "state", "telemetry", "events.jsonl")); !os.IsNotExist(err) {
			t.Fatalf("timed-out sample must not write events.jsonl")
		}
	})
}

func TestLifecycle_R2_AC7_StatusFailureDoesNotBlockEventLogExport(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)
	e.appendEvent("2026-12-04T09:21:00.000Z", "wf-orch", "question.asked", strPtr("A"), nil, map[string]any{"number": 1, "audience": "operator", "blocking": true, "question": "q"}, "")
	e.appendEvent("2026-12-04T09:22:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{"number": 1, "answer": "a", "by": "operator"}, "")
	e.addReviewRound("2026-12-04T09:23:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "major", "owner": "t-spec", "place": "d:1", "title": "f"},
	}, nil)
	e.appendEvent("2026-12-04T09:24:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "s", "source": "x"}, "")

	opts := e.sampleOpts(nil, 50)
	opts.StatusRead = func(context.Context, string, status.Options) (*status.Result, error) {
		return nil, errors.New("status broken")
	}
	if _, _, err := RunSample(context.Background(), e.factory, opts); err == nil {
		t.Fatal("expected sample error")
	}
	if err := e.export(false); err != nil {
		t.Fatalf("event-log export should still succeed: %v", err)
	}
	if len(spansByName(e.collector.Spans(), "item.phase")) != 2 ||
		len(logsByEvent(e.collector.Logs(), "operator.question")) != 1 ||
		len(logsByEvent(e.collector.Logs(), "operator.decision")) != 1 ||
		len(logsByEvent(e.collector.Logs(), "review.finding.opened")) != 1 ||
		len(logsByEvent(e.collector.Logs(), "retro.signal")) != 1 ||
		len(gaugePoints(t, e.collector.Metrics(), "factory.items")) == 0 {
		t.Fatalf("missing event-log records after failed sample")
	}
}

func TestLifecycle_R3_AC2_AgentsGaugeAndZeroClose(t *testing.T) {
	e := newLCTestEnv(t)
	e.setLockDir(filepath.Join(e.root, "locks"))
	// Finding 1.5: include a roleless agent in team.tsv verifying agent.role is omitted when empty.
	if err := os.WriteFile(filepath.Join(e.factory, "team.tsv"), []byte("t-spec\tspec\tpi\nt-impl\timplementer\tpi\nt-rev\treviewer\tpi\nt-norole\t\tpi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(e.factory, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.factory, "state", "panes.tsv"), []byte("t-spec\tp-1\t100\nt-impl\tp-2\t101\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fh := &herdrtest.Fake{
		List: []herdr.Agent{
			{Name: "t-spec", PaneID: "p-1", Status: "working"},
			{Name: "t-impl", PaneID: "p-2", Status: "idle"},
		},
	}
	// t-rev and t-norole not running -> "not running"

	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(fh, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	pts1 := gaugePoints(t, e.collector.Metrics(), "factory.agents")
	want1 := map[string]int64{
		"t-spec|spec|working":        1,
		"t-impl|implementer|idle":    1,
		"t-rev|reviewer|not running": 1,
		"t-norole||not running":      1,
	}
	if len(pts1) != 4 {
		t.Fatalf("sample 1 got %d agent points, want 4", len(pts1))
	}
	for _, pt := range pts1 {
		if pt.Attrs["agent.name"] == "t-norole" {
			if _, hasRole := pt.Attrs["agent.role"]; hasRole {
				t.Fatalf("roleless agent must omit agent.role, got %+v", pt.Attrs)
			}
		}
		k := pt.Attrs["agent.name"] + "|" + pt.Attrs["agent.role"] + "|" + pt.Attrs["agent.status"]
		if w, ok := want1[k]; !ok || pt.AsInt == nil || *pt.AsInt != w {
			t.Fatalf("unexpected sample 1 agent point %q = %v", k, pt.AsInt)
		}
	}

	// Switch t-spec working -> idle: next sample zero-closes working once and emits idle=1.
	e.collector.Reset()
	fh.List = []herdr.Agent{
		{Name: "t-spec", PaneID: "p-1", Status: "idle"},
		{Name: "t-impl", PaneID: "p-2", Status: "idle"},
	}
	e.now = e.now.Add(time.Minute) // clock-bound
	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(fh, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	pts2 := gaugePoints(t, e.collector.Metrics(), "factory.agents")
	got2 := map[string]int64{}
	for _, pt := range pts2 {
		k := pt.Attrs["agent.name"] + "|" + pt.Attrs["agent.role"] + "|" + pt.Attrs["agent.status"]
		got2[k] = *pt.AsInt
	}
	if got2["t-spec|spec|working"] != 0 || got2["t-spec|spec|idle"] != 1 {
		t.Fatalf("sample 2 agent points = %+v, want working=0 and idle=1", got2)
	}

	// Finding 1.5: Sample 3 MUST NOT repeat the disappeared t-spec|working 0 point!
	e.collector.Reset()
	e.now = e.now.Add(time.Minute) // clock-bound
	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(fh, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	for _, pt := range gaugePoints(t, e.collector.Metrics(), "factory.agents") {
		if pt.Attrs["agent.name"] == "t-spec" && pt.Attrs["agent.status"] == "working" {
			t.Fatalf("disappeared agent status working must not repeat on sample 3: %+v", pt)
		}
	}
}

func TestLifecycle_R3_AC5_LockHeldSecondsAsDouble(t *testing.T) {
	e := newLCTestEnv(t)
	lockDir := filepath.Join(e.root, "locks")
	e.setLockDir(lockDir)
	since := e.now.Add(-120 * time.Second).UTC().Format("2006-01-02T15:04:05Z") // clock-bound
	createHeldLock(t, lockDir, "x", e.realFactory, "12345 "+since+" "+e.realFactory)
	// Finding 1.5: second held lock owned by "another factory".
	createHeldLock(t, lockDir, "y", "", "99999 "+since+" /other/factory")

	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	pts := gaugePoints(t, e.collector.Metrics(), "factory.lock.held_seconds")
	if len(pts) != 2 {
		t.Fatalf("got %d lock points, want 2", len(pts))
	}
	byRes := map[string]gaugePoint{}
	for _, pt := range pts {
		byRes[pt.Attrs["lock.resource"]] = pt
	}
	if byRes["x"].Attrs["lock.held_by"] != "this factory" || byRes["x"].AsDouble == nil || *byRes["x"].AsDouble != 120.0 || byRes["x"].AsInt != nil {
		t.Fatalf("lock x = %+v", byRes["x"])
	}
	if byRes["y"].Attrs["lock.held_by"] != "another factory" || byRes["y"].AsDouble == nil || *byRes["y"].AsDouble != 120.0 {
		t.Fatalf("lock y = %+v, want another factory", byRes["y"])
	}
}

func TestLifecycle_R3_AC6_UnparsableLockOwnerSkipped(t *testing.T) {
	e := newLCTestEnv(t)
	lockDir := filepath.Join(e.root, "locks")
	e.setLockDir(lockDir)
	createHeldLock(t, lockDir, "bad", e.realFactory, "unsigned")

	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(gaugePoints(t, e.collector.Metrics(), "factory.lock.held_seconds")) != 0 {
		t.Fatalf("unparsable owner must produce no factory.lock.held_seconds point")
	}
	if len(gaugePoints(t, e.collector.Metrics(), "factory.disk.free_gb")) != 1 {
		t.Fatalf("other live gauges must still export")
	}
}

func TestLifecycle_R3_AC7_DiskFreeGB(t *testing.T) {
	e := newLCTestEnv(t)
	e.setLockDir(filepath.Join(e.root, "locks"))
	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 42.5)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	pts := gaugePoints(t, e.collector.Metrics(), "factory.disk.free_gb")
	if len(pts) != 1 || pts[0].AsDouble == nil || *pts[0].AsDouble != 42.5 {
		t.Fatalf("disk.free_gb = %+v, want 42.5", pts)
	}
	// Finding 1.6: whole-number disk.free_gb (50.0) still marshals as asDouble, not asInt.
	e.collector.Reset()
	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50.0)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	pts2 := gaugePoints(t, e.collector.Metrics(), "factory.disk.free_gb")
	if len(pts2) != 1 || pts2[0].AsDouble == nil || *pts2[0].AsDouble != 50.0 || pts2[0].AsInt != nil {
		t.Fatalf("whole-number disk.free_gb must be asDouble 50.0, got %+v", pts2)
	}
}

func TestLifecycle_R3_AC8_AttentionCount(t *testing.T) {
	e := newLCTestEnv(t)
	lockDir := filepath.Join(e.root, "locks")
	e.setLockDir(lockDir)
	createDirtyLock(t, lockDir, "res1")
	e.env["FACTORY_LOW_DISK_GB"] = "100"

	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	pts1 := gaugePoints(t, e.collector.Metrics(), "factory.attention.count")
	if len(pts1) != 1 || pts1[0].AsInt == nil || *pts1[0].AsInt != 2 {
		t.Fatalf("with dirty+low disk attention.count = %+v, want 2", pts1)
	}

	// Clear dirty lock and raise disk above limit -> 0.
	_ = os.Remove(filepath.Join(lockDir, "res1.dirty"))
	e.env["FACTORY_LOW_DISK_GB"] = "20"
	e.collector.Reset()
	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	pts2 := gaugePoints(t, e.collector.Metrics(), "factory.attention.count")
	if len(pts2) != 1 || pts2[0].AsInt == nil || *pts2[0].AsInt != 0 {
		t.Fatalf("clean attention.count = %+v, want 0", pts2)
	}
}

func TestLifecycle_R3_AC9_AllEightGaugeUnits(t *testing.T) {
	e := newLCTestEnv(t)
	lockDir := filepath.Join(e.root, "locks")
	e.setLockDir(lockDir)
	since := e.now.Add(-30 * time.Second).UTC().Format("2006-01-02T15:04:05Z") // clock-bound
	createHeldLock(t, lockDir, "db", e.realFactory, "t-impl "+since+" 123")
	setupPhaseSequence(e)

	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	wantUnits := map[string]string{
		"factory.items":                  "{item}",
		"factory.agents":                 "{agent}",
		"factory.questions.blocking":     "{question}",
		"factory.questions.non_blocking": "{question}",
		"factory.lock.held_seconds":      "s",
		"factory.disk.free_gb":           "GBy",
		"factory.disk.min_free_gb":       "GBy",
		"factory.attention.count":        "{line}",
	}
	metrics := e.collector.Metrics()
	for name, wantUnit := range wantUnits {
		pts := gaugePoints(t, metrics, name)
		if len(pts) == 0 {
			t.Fatalf("missing metric %s", name)
		}
		if pts[0].Unit != wantUnit {
			t.Fatalf("%s unit = %q, want %q", name, pts[0].Unit, wantUnit)
		}
	}
}

func TestLifecycle_R3_AC10_ExactEventAndSampleTimestamps(t *testing.T) {
	e := newLCTestEnv(t)
	e.setLockDir(filepath.Join(e.root, "locks"))
	// Sub-second sample clock with non-zero nanoseconds to verify exact json.Number formatting.
	e.now = time.Date(2026, 12, 4, 12, 34, 56, 789123456, time.UTC)
	wantSampleNano := uint64(e.now.UnixNano())
	tOpen := "2026-12-04T09:00:00.123Z"
	e.openLog(tOpen)

	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	metrics := e.collector.Metrics()
	for _, evMetric := range []string{"factory.questions.blocking", "factory.questions.non_blocking"} {
		pts := gaugePoints(t, metrics, evMetric)
		if len(pts) != 1 || pts[0].TimeNano != mustNano(t, tOpen) {
			t.Fatalf("%s ts = %+v, want %d", evMetric, pts, mustNano(t, tOpen))
		}
	}
	for _, liveMetric := range []string{"factory.agents", "factory.disk.free_gb", "factory.disk.min_free_gb", "factory.attention.count"} {
		pts := gaugePoints(t, metrics, liveMetric)
		if len(pts) == 0 {
			t.Fatalf("missing %s", liveMetric)
		}
		for _, pt := range pts {
			if pt.TimeNano != wantSampleNano {
				t.Fatalf("%s ts = %d, want exact sample nano %d", liveMetric, pt.TimeNano, wantSampleNano)
			}
		}
	}
}

func TestLifecycle_R3_AC11_ZeroClosingItemsCrossCycleAndLock(t *testing.T) {
	e := newLCTestEnv(t)
	lockDir := filepath.Join(e.root, "locks")
	e.setLockDir(lockDir)

	// Cycle 1: A in spec, held lock x.
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-spec", "requirements")
	since := e.now.Add(-60 * time.Second).UTC().Format("2006-01-02T15:04:05Z") // clock-bound
	createHeldLock(t, lockDir, "x", e.realFactory, "t-impl "+since+" 123")
	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}

	// Cycle 2: A moves spec -> review at t1, then a note at t2 (no second zero-close!); lock x released.
	e.collector.Reset()
	t1 := "2026-12-04T09:05:00.000Z"
	t2 := "2026-12-04T09:06:00.000Z"
	e.assignItem(t1, "A", "t-rev", "review")
	e.appendEvent(t2, "t-rev", "note", strPtr("A"), nil, map[string]any{"section": "review"}, "ok")
	_ = os.RemoveAll(filepath.Join(lockDir, "x.lock"))
	e.now = e.now.Add(time.Minute) // clock-bound
	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	itemPts := gaugePoints(t, e.collector.Metrics(), "factory.items")
	specZeroCount := 0
	for _, pt := range itemPts {
		if pt.Attrs["factory.item.phase"] == "spec" && pt.AsInt != nil && *pt.AsInt == 0 {
			if pt.TimeNano != mustNano(t, t1) {
				t.Fatalf("spec=0 at wrong time %d, want %d", pt.TimeNano, mustNano(t, t1))
			}
			specZeroCount++
		}
	}
	if specZeroCount != 1 {
		t.Fatalf("expected exactly 1 cross-cycle spec=0 point, got %d (%+v)", specZeroCount, itemPts)
	}
	lockPts := gaugePoints(t, e.collector.Metrics(), "factory.lock.held_seconds")
	if len(lockPts) != 1 || lockPts[0].AsDouble == nil || *lockPts[0].AsDouble != 0.0 || lockPts[0].AsInt != nil {
		t.Fatalf("released lock must emit asDouble 0.0 once, got %+v", lockPts)
	}

	// Cycle 3: another sample -> lock x zero-closing MUST NOT repeat.
	e.collector.Reset()
	e.now = e.now.Add(time.Minute) // clock-bound
	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(gaugePoints(t, e.collector.Metrics(), "factory.lock.held_seconds")) != 0 {
		t.Fatalf("released lock zero-closing must not repeat on subsequent sample")
	}

	// Finding 1.6: unknown metric name persisted in live_points is ignored (MetricUnits guard).
	stateDir := filepath.Join(e.factory, "state", "telemetry")
	if err := UpdateLifecycle(stateDir, func(s *LifecycleState) {
		s.LivePoints = append(s.LivePoints, GaugeKey{Metric: "factory.unknown.metric", Attrs: map[string]string{}})
	}); err != nil {
		t.Fatal(err)
	}
	e.collector.Reset()
	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(gaugePoints(t, e.collector.Metrics(), "factory.unknown.metric")) != 0 {
		t.Fatalf("unknown metric in live_points must not emit a unitless zero-close point")
	}
}

func TestLifecycle_R3_AC12_DiskMinFreeGBEnvAndDefault(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  bool
		val  string
		want int64
	}{
		{"set_35", true, "35", 35},
		{"unset", false, "", 20},
		{"empty", true, "", 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newLCTestEnv(t)
			e.setLockDir(filepath.Join(e.root, "locks"))
			if tc.set {
				e.env["FACTORY_LOW_DISK_GB"] = tc.val
			} else {
				delete(e.env, "FACTORY_LOW_DISK_GB")
			}
			if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
				t.Fatal(err)
			}
			if err := e.export(false); err != nil {
				t.Fatal(err)
			}
			pts := gaugePoints(t, e.collector.Metrics(), "factory.disk.min_free_gb")
			if len(pts) != 1 || pts[0].AsInt == nil || *pts[0].AsInt != tc.want || pts[0].Unit != "GBy" {
				t.Fatalf("disk.min_free_gb = %+v, want %d GBy", pts, tc.want)
			}
		})
	}
}

func TestLifecycle_R8_AC1_NewAttentionLogWarnRoundTrace(t *testing.T) {
	e := newLCTestEnv(t)
	lockDir := filepath.Join(e.root, "locks")
	e.setLockDir(lockDir)
	createDirtyLock(t, lockDir, "res-a")

	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	logs := logsByEvent(e.collector.Logs(), "factory.attention")
	if len(logs) != 1 || logs[0]["severityText"] != "WARN" || logs[0]["traceId"] != e.traceID("") {
		t.Fatalf("attention logs = %+v", logs)
	}
	if logBodyStr(logs[0]) != "attention" {
		t.Fatalf("attention body = %q, want attention", logBodyStr(logs[0]))
	}
}

func TestLifecycle_R8_AC2_AttentionDeduplicatedUntilClearedAndReturned(t *testing.T) {
	e := newLCTestEnv(t)
	lockDir := filepath.Join(e.root, "locks")
	e.setLockDir(lockDir)
	createDirtyLock(t, lockDir, "res-a")

	runCount := func() int {
		e.collector.Reset()
		if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
			t.Fatal(err)
		}
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		return len(logsByEvent(e.collector.Logs(), "factory.attention"))
	}
	if got := runCount(); got != 1 {
		t.Fatalf("sample 1 (dirty) = %d, want 1", got)
	}
	if got := runCount(); got != 0 {
		t.Fatalf("sample 2 (still dirty) = %d, want 0", got)
	}
	_ = os.Remove(filepath.Join(lockDir, "res-a.dirty"))
	if got := runCount(); got != 0 {
		t.Fatalf("sample 3 (cleared) = %d, want 0", got)
	}
	createDirtyLock(t, lockDir, "res-a")
	if got := runCount(); got != 1 {
		t.Fatalf("sample 4 (dirty again) = %d, want 1", got)
	}
}

func TestLifecycle_R8_AC3_AttentionTextContentOnlyInFull(t *testing.T) {
	run := func(capture string) (string, string) {
		e := newLCTestEnv(t)
		e.env["FACTORY_OTEL_CAPTURE"] = capture
		lockDir := filepath.Join(e.root, "locks")
		e.setLockDir(lockDir)
		createDirtyLock(t, lockDir, "ATT_MARKER_RES")
		if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
			t.Fatal(err)
		}
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		txt, _ := attrStr(logsByEvent(e.collector.Logs(), "factory.attention")[0], "factory.attention.text")
		return txt, allDecodedBodies(e.collector)
	}
	txtFull, _ := run("full")
	if !strings.Contains(txtFull, "ATT_MARKER_RES") {
		t.Fatalf("full attention text missing marker: %q", txtFull)
	}
	txtMeta, bodyMeta := run("metadata")
	if txtMeta != "" || strings.Contains(bodyMeta, "ATT_MARKER_RES") {
		t.Fatalf("metadata leaked attention text")
	}
}

func TestLifecycle_R9_AC4_ThreeLockConcurrencyAndZeroLostUpdates(t *testing.T) {
	// (a) Two concurrent RunSample goroutines serialized on sample.lock -> 1 Attention log.
	t.Run("concurrent_samples", func(t *testing.T) {
		e := newLCTestEnv(t)
		lockDir := filepath.Join(e.root, "locks")
		e.setLockDir(lockDir)
		createDirtyLock(t, lockDir, "shared-res")

		inStatus := make(chan struct{}, 2)
		releaseStatus := make(chan struct{})
		var once sync.Once
		opts := e.sampleOpts(nil, 50)
		opts.StatusRead = func(ctx context.Context, dir string, sOpts status.Options) (*status.Result, error) {
			inStatus <- struct{}{}
			<-releaseStatus
			return status.Read(ctx, dir, sOpts)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		errs := make(chan error, 2)
		for i := 0; i < 2; i++ {
			go func() {
				defer wg.Done()
				_, _, err := RunSample(context.Background(), e.factory, opts)
				errs <- err
			}()
		}
		<-inStatus
		once.Do(func() { close(releaseStatus) })
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("RunSample err: %v", err)
			}
		}
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		if got := len(logsByEvent(e.collector.Logs(), "factory.attention")); got != 1 {
			t.Fatalf("concurrent RunSample emitted %d attention logs, want 1", got)
		}
	})

	// (b) Two concurrent ExportPass goroutines serialized on export.lock via Collector.SetBlock -> each event once.
	t.Run("concurrent_exports", func(t *testing.T) {
		e := newLCTestEnv(t)
		e.openLog("2026-12-04T09:00:00.000Z")
		e.appendEvent("2026-12-04T09:01:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "once", "source": "s"}, "")
		started := make(chan struct{}, 1)
		release := make(chan struct{})
		e.collector.SetBlock(started, release)

		var wg sync.WaitGroup
		wg.Add(2)
		errs := make(chan error, 2)
		for i := 0; i < 2; i++ {
			go func() {
				defer wg.Done()
				errs <- e.export(false)
			}()
		}
		<-started
		close(release)
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("ExportPass err: %v", err)
			}
		}
		if got := len(logsByEvent(e.collector.Logs(), "retro.signal")); got != 1 {
			t.Fatalf("concurrent ExportPass emitted %d signal logs, want 1", got)
		}
	})

	// (c) Concurrent RunSample + ExportPass: ExportPass does NOT stall behind blocked status.Read,
	//     and final lifecycle.json preserves BOTH LastSeq AND LivePoints/Attention (zero lost updates).
	t.Run("concurrent_sample_and_export_zero_lost_updates", func(t *testing.T) {
		e := newLCTestEnv(t)
		lockDir := filepath.Join(e.root, "locks")
		e.setLockDir(lockDir)
		createDirtyLock(t, lockDir, "res-concurrent")
		e.openLog("2026-12-04T09:00:00.000Z")
		e.addItem("2026-12-04T09:00:01.000Z", "A")
		e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-spec", "requirements")

		sampleEntered := make(chan struct{})
		sampleRelease := make(chan struct{})
		sOpts := e.sampleOpts(nil, 50)
		sOpts.StatusRead = func(ctx context.Context, dir string, stOpts status.Options) (*status.Result, error) {
			close(sampleEntered)
			<-sampleRelease
			return status.Read(ctx, dir, stOpts)
		}

		sampleDone := make(chan error, 1)
		go func() {
			_, _, err := RunSample(context.Background(), e.factory, sOpts)
			sampleDone <- err
		}()
		<-sampleEntered

		// While RunSample is blocked in status.Read (holding sample.lock), ExportPass MUST complete immediately!
		if err := e.export(false); err != nil {
			t.Fatalf("ExportPass stalled or failed while RunSample held sample.lock: %v", err)
		}
		close(sampleRelease)
		if err := <-sampleDone; err != nil {
			t.Fatalf("RunSample failed: %v", err)
		}

		st, err := LoadLifecycle(filepath.Join(e.factory, "state", "telemetry"), false)
		if err != nil {
			t.Fatal(err)
		}
		if st.LastSeq != 3 || len(st.LivePoints) == 0 || len(st.Attention) == 0 {
			t.Fatalf("lost update on lifecycle.json: %+v", st)
		}
	})
}

func TestLifecycle_R9_AC5_MissingEmptyUnreadableAndCorruptEventsLog(t *testing.T) {
	// 1. Missing board/events.jsonl: RunSample + ExportPass succeed and export live gauges.
	t.Run("missing", func(t *testing.T) {
		e := newLCTestEnv(t)
		e.setLockDir(filepath.Join(e.root, "locks"))
		if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
			t.Fatal(err)
		}
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		if len(gaugePoints(t, e.collector.Metrics(), "factory.disk.free_gb")) != 1 {
			t.Fatalf("expected live gauges exported when events.jsonl missing")
		}
	})

	// 2. Empty board/events.jsonl
	t.Run("empty", func(t *testing.T) {
		e := newLCTestEnv(t)
		e.setLockDir(filepath.Join(e.root, "locks"))
		if err := os.WriteFile(e.eventsPath(), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
			t.Fatal(err)
		}
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		if len(gaugePoints(t, e.collector.Metrics(), "factory.disk.free_gb")) != 1 {
			t.Fatalf("expected live gauges exported when events.jsonl empty")
		}
	})

	// 3. In-place seq gap + inserted not-json + trailing cut line: valid events AND live gauges export cleanly, log unchanged.
	t.Run("seq_gap_and_corrupt_cut", func(t *testing.T) {
		e := newLCTestEnv(t)
		e.setLockDir(filepath.Join(e.root, "locks"))
		e.openLog("2026-12-04T09:00:00.000Z")
		e.appendRawLine("not json\n")
		e.seq++ // simulate in-place missing seq 2 -> next event is seq 3
		e.appendEvent("2026-12-04T09:02:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "survived", "source": "s"}, "")
		e.appendRawLine(`{"seq":4,"at":"2026-12-04T09:03:00.000Z","type":"sig`) // trailing cut

		before, _ := os.ReadFile(e.eventsPath())
		if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
			t.Fatal(err)
		}
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		if len(logsByEvent(e.collector.Logs(), "retro.signal")) != 1 {
			t.Fatalf("expected valid signal after seq gap + corrupt line to export")
		}
		if len(gaugePoints(t, e.collector.Metrics(), "factory.disk.free_gb")) != 1 {
			t.Fatalf("expected live gauges exported")
		}
		after, _ := os.ReadFile(e.eventsPath())
		if !bytes.Equal(before, after) {
			t.Fatalf("board/events.jsonl was modified")
		}
	})

	// 4. Unreadable board/events.jsonl (directory + non-root 0o000): pre-written spool gauges + ExportPass succeed cleanly.
	t.Run("unreadable_dir_and_0000", func(t *testing.T) {
		e := newLCTestEnv(t)
		if err := os.MkdirAll(e.eventsPath(), 0o755); err != nil {
			t.Fatal(err)
		}
		stateDir := filepath.Join(e.factory, "state", "telemetry")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		spoolLine := `{"v":1,"kind":"metric","name":"factory.disk.free_gb","time":1767225600,"value":33.5,"unit":"GBy","attrs":{}}` + "\n"
		if err := os.WriteFile(filepath.Join(stateDir, "events.jsonl"), []byte(spoolLine), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := e.export(false); err != nil {
			t.Fatalf("ExportPass should tolerate EISDIR board/events.jsonl: %v", err)
		}
		if len(gaugePoints(t, e.collector.Metrics(), "factory.disk.free_gb")) != 1 {
			t.Fatalf("expected pre-written spool gauge exported")
		}

		if os.Geteuid() != 0 {
			_ = os.Remove(e.eventsPath())
			if err := os.WriteFile(e.eventsPath(), []byte("{}\n"), 0o000); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(e.eventsPath(), 0o644) })
			if err := e.export(false); err != nil {
				t.Fatalf("ExportPass should tolerate 0o000 board/events.jsonl: %v", err)
			}
		}
	})
}

func TestLifecycle_R12_AC3_EventsLogUntouchedAndNoPhasesJSONL(t *testing.T) {
	e := newLCTestEnv(t)
	e.setLockDir(filepath.Join(e.root, "locks"))
	setupPhaseSequence(e)

	fixedTime := time.Date(2025, 10, 1, 8, 0, 0, 0, time.UTC)
	if err := os.Chtimes(e.eventsPath(), fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}
	beforeBytes, err := os.ReadFile(e.eventsPath())
	if err != nil {
		t.Fatal(err)
	}
	beforeInfo, err := os.Stat(e.eventsPath())
	if err != nil {
		t.Fatal(err)
	}

	// Run both live sample and export cycles (normal + final).
	if _, _, err := RunSample(context.Background(), e.factory, e.sampleOpts(nil, 50)); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}

	afterBytes, err := os.ReadFile(e.eventsPath())
	if err != nil {
		t.Fatal(err)
	}
	afterInfo, err := os.Stat(e.eventsPath())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeBytes, afterBytes) || !beforeInfo.ModTime().Equal(afterInfo.ModTime()) {
		t.Fatalf("board/events.jsonl changed")
	}
	if _, err := os.Stat(filepath.Join(e.factory, "state", "telemetry", "phases.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry/phases.jsonl must never be created")
	}
}
