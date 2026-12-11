package lock

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func setupTelemetryFactory(t *testing.T, lockDir string, items ...struct{ id, repo, relPath string }) string {
	t.Helper()
	fac := makeTestFactory(t, lockDir)
	if err := os.MkdirAll(filepath.Join(fac, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fac, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	var lines []string
	openData, _ := json.Marshal(map[string]any{"format": 1, "round": "wf-r7", "version": "0.6.0"})
	openEv, _ := json.Marshal(board.Event{
		Seq: 1, At: "2026-12-10T10:00:00.000Z", Actor: "factory", Type: "log.opened", Data: openData,
	})
	lines = append(lines, string(openEv))
	for i, it := range items {
		id := it.id
		data, _ := json.Marshal(map[string]any{
			"title":   "Title " + id,
			"kind":    "feature",
			"feature": "feat-" + strings.ToLower(id),
			"source":  "plan",
			"worktrees": []any{map[string]any{
				"repo": it.repo, "path": it.relPath, "branch": "b", "base": "origin/main",
			}},
		})
		ev, _ := json.Marshal(board.Event{
			Seq: int64(i + 2), At: "2026-12-10T10:01:00.000Z", Actor: "wf-orch", Type: "item.added", Item: &id, Data: data,
		})
		lines = append(lines, string(ev))
	}
	if err := os.WriteFile(filepath.Join(fac, "board", "events.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return fac
}

func readSpoolRecords(t *testing.T, fac string) []map[string]any {
	t.Helper()
	p := filepath.Join(fac, "state", "telemetry", "events.jsonl")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read spool %s: %v", p, err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	out := make([]map[string]any, 0, len(lines))
	for i, l := range lines {
		if l == "" {
			continue
		}
		var obj map[string]any
		dec := json.NewDecoder(strings.NewReader(l))
		dec.UseNumber()
		if err := dec.Decode(&obj); err != nil {
			t.Fatalf("spool line %d invalid JSON: %v\n%s", i+1, err, l)
		}
		out = append(out, obj)
	}
	return out
}

func validateSpoolWithPython(t *testing.T, fac string, exportOnce bool) (traces, logs, metrics []string) {
	t.Helper()
	repoRoot := filepath.Join("..", "..")
	scriptsDir := filepath.Join(repoRoot, "scripts")
	spoolPath := filepath.Join(fac, "state", "telemetry", "events.jsonl")

	// 1. Validate every line with telemetry_record.py#parse_line.
	if fileExists(filepath.Join(scriptsDir, "telemetry_record.py")) {
		pyCode := "import sys; sys.path.insert(0, sys.argv[1]); import telemetry_record\n" +
			"lines = [l for l in open(sys.argv[2], 'rb').read().splitlines() if l]\n" +
			"assert len(lines) > 0, 'empty spool'\n" +
			"for i, l in enumerate(lines):\n" +
			"    r = telemetry_record.parse_line(l)\n" +
			"    assert r is not None, f'line {i+1} rejected: {l!r}'\n" +
			"print('PARSED', len(lines))\n"
		cmd := exec.Command("python3", "-B", "-c", pyCode, scriptsDir, spoolPath)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("telemetry_record.py#parse_line failed: %v\n%s", err, out)
		}
	}

	if !exportOnce || !fileExists(filepath.Join(scriptsDir, "telemetry.py")) {
		return nil, nil, nil
	}

	// 2. Copy telemetry*.py into fac/bin/ and run python3 -B fac/bin/telemetry.py --once
	// against an offline httptest.NewServer mock OTLP collector.
	binDir := filepath.Join(fac, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(scriptsDir, "telemetry*.py"))
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range matches {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(binDir, filepath.Base(src)), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		switch r.URL.Path {
		case "/v1/traces":
			traces = append(traces, string(body))
		case "/v1/logs":
			logs = append(logs, string(body))
		case "/v1/metrics":
			metrics = append(metrics, string(body))
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()

	cmd := exec.Command("python3", "-B", filepath.Join(binDir, "telemetry.py"), "--once")
	cmd.Env = append(os.Environ(),
		"PYTHONDONTWRITEBYTECODE=1",
		"OTEL_EXPORTER_OTLP_ENDPOINT="+srv.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION=none",
		"OTEL_SDK_DISABLED=",
		"FACTORY_OTEL_CAPTURE=full",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("telemetry.py --once failed: %v\n%s", err, out)
	}
	return traces, logs, metrics
}

func TestLock_R7_AC1_DisabledTelemetryNoOp(t *testing.T) {
	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	// Non-empty factory.env endpoint to test env overrides.
	if err := os.WriteFile(filepath.Join(fac, "factory.env"),
		[]byte("LOCK_DIR=\""+lockDir+"\"\nOTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeHook(t, fac, "dpost", "post", "return 1\n")

	cases := []struct {
		name     string
		endpoint string
		disabled string
		unsetEP  bool
	}{
		{"empty-env-override", "", "", false},
		{"sdk-disabled-true", "http://127.0.0.1:4318", "TrUe", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tc.endpoint)
			t.Setenv("OTEL_SDK_DISABLED", tc.disabled)
			Execute(Options{Factory: fac, Resource: "plain", Cwd: fac, Command: []string{"true"}})
			Execute(Options{Factory: fac, Resource: "dpost", Cwd: fac, Notify: func(string, string) {}, Command: []string{"true"}})
			Execute(Options{Factory: fac, Resource: "dpost", Mode: ModeClear, PIDAlive: func(int) bool { return false }, Cwd: fac})
			if fileExists(filepath.Join(fac, "state", "telemetry")) {
				t.Fatalf("%s: state/telemetry was created while disabled", tc.name)
			}
		})
	}

	// Unset endpoint with no factory.env endpoint.
	fac2 := makeTestFactory(t, t.TempDir())
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	_ = os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	t.Setenv("OTEL_SDK_DISABLED", "")
	_ = os.Unsetenv("OTEL_SDK_DISABLED")
	Execute(Options{Factory: fac2, Resource: "plain", Cwd: fac2, Command: []string{"true"}})
	if fileExists(filepath.Join(fac2, "state", "telemetry")) {
		t.Fatal("unset endpoint created state/telemetry")
	}
}

func TestLock_R7_AC2_LockRunSpanAllOutcomesAndExporterContract(t *testing.T) {
	lockDir := t.TempDir()
	fac := setupTelemetryFactory(t, lockDir, struct{ id, repo, relPath string }{"F", "app", "wt/app/feat-f"})
	wtItem := filepath.Join(fac, "wt", "app", "feat-f")
	wtInteg := filepath.Join(fac, "wt", "app", "_integration")
	headItem := makeGitRepo(t, wtItem)
	_ = makeGitRepo(t, wtInteg)
	if err := os.WriteFile(filepath.Join(fac, "state", "panes.tsv"), []byte("wf-impl\tw1:p2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// 1. completed (exit 0) in item worktree with pane, with wait_ms + hold_ms checked via clocktest.
	baseTime := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	clk := clocktest.New(baseTime)
	lp := seedHeldLock(t, lockDir, "ok-res", 73001, fac)
	fw := newFakeWatcher()
	doneCh := make(chan int, 1)
	go func() {
		doneCh <- Execute(Options{
			Factory:  fac,
			Resource: "ok-res",
			Poll:     30 * time.Second, // clock-bound
			Now:      clk.Now,
			After:    clk.After,
			Watch:    func(...string) (DirWatcher, error) { return fw, nil },
			PID:      73002,
			PIDAlive: func(p int) bool { return p == 73001 || p == 73002 },
			Cwd:      wtItem,
			PaneID:   "w1:p2",
			Command:  []string{"sh", "-c", "echo ok"},
		})
	}()
	clk.BlockUntil(1)
	clk.Advance(250 * time.Millisecond)
	head2 := commitGitFile(t, wtItem, "b.txt", "second\n")
	if head2 == headItem {
		t.Fatalf("expected second commit to differ from %s", headItem)
	}
	_ = os.RemoveAll(lp)
	fw.Trigger()
	if code := <-doneCh; code != 0 {
		t.Fatalf("ok-res code=%d", code)
	}

	// 2. failed (exit 7) in _integration (item must be omitted!).
	Execute(Options{Factory: fac, Resource: "fail7", Cwd: wtInteg, Command: []string{"sh", "-c", "exit 7"}})

	// 3. failed (pre-hook 70) outside git.
	writeHook(t, fac, "pref70", "pre", "false\n")
	Execute(Options{Factory: fac, Resource: "pref70", Cwd: t.TempDir(), Command: []string{"true"}})

	// 4. command exiting 75 itself -> outcome "failed" (NOT wait_timeout) with hold_ms present.
	Execute(Options{Factory: fac, Resource: "cmd75", Cwd: fac, Command: []string{"sh", "-c", "exit 75"}})

	// 5. command exiting 76 itself -> outcome "failed" (NOT dirty) with hold_ms present.
	Execute(Options{Factory: fac, Resource: "cmd76", Cwd: fac, Command: []string{"sh", "-c", "exit 76"}})

	// 6. wait_timeout (exit 75 without lock -> no hold_ms).
	seedHeldLock(t, lockDir, "wto75", 73010, fac)
	clkW := clocktest.New(baseTime)
	doneW := make(chan int, 1)
	go func() {
		doneW <- Execute(Options{
			Factory: fac, Resource: "wto75", Timeout: 1 * time.Second, Poll: 30 * time.Second, // clock-bound
			Now: clkW.Now, After: clkW.After, Watch: func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
			PID: 73011, PIDAlive: func(p int) bool { return p == 73010 || p == 73011 },
			Cwd: wtItem, Command: []string{"true"},
		})
	}()
	clkW.BlockUntil(1)
	head3 := commitGitFile(t, wtItem, "c.txt", "third\n")
	if head3 == head2 {
		t.Fatalf("expected third commit to differ from %s", head2)
	}
	clkW.Advance(1 * time.Second) // clock-bound
	<-doneW

	// 7. dirty (exit 76 without lock -> no hold_ms, dirty=true).
	_ = os.WriteFile(filepath.Join(lockDir, "d76.dirty"), []byte("dirty\n"), 0o644)
	Execute(Options{Factory: fac, Resource: "d76", Cwd: fac, Command: []string{"true"}})

	// 8. run_timeout (exit 124 -> timed_out=true, outcome=run_timeout).
	clkRT := clocktest.New(baseTime)
	rtReady := filepath.Join(t.TempDir(), "rt-r7-ready")
	doneRT := make(chan int, 1)
	go func() {
		doneRT <- Execute(Options{
			Factory: fac, Resource: "rt124", RunTimeout: 1 * time.Second, // clock-bound
			Now: clkRT.Now, After: clkRT.After, Cwd: fac,
			Command: []string{"sh", "-c", `touch "$1"; exec sleep 60`, "sh", rtReady},
		})
	}()
	waitForCondition(t, 5*time.Second, "rt-r7-ready", func() bool { return fileExists(rtReady) }) // clock-bound
	clkRT.BlockUntil(1)
	driveClockUntilDone(t, clkRT, doneRT, 1*time.Second, 20) // clock-bound

	// 9. interrupted in wait (SIGTERM -> exit 143, no hold_ms).
	seedHeldLock(t, lockDir, "sigw", 73020, fac)
	clkSW := clocktest.New(baseTime)
	sigW := make(chan os.Signal, 1)
	doneSW := make(chan int, 1)
	go func() {
		doneSW <- Execute(Options{
			Factory: fac, Resource: "sigw", Poll: 30 * time.Second, // clock-bound
			Now: clkSW.Now, After: clkSW.After, Signals: sigW,
			Watch: func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
			PID:   73021, PIDAlive: func(p int) bool { return p == 73020 || p == 73021 },
			Cwd: fac, Command: []string{"true"},
		})
	}()
	clkSW.BlockUntil(1)
	sigW <- syscall.SIGTERM
	<-doneSW

	// 10. interrupted in hold (SIGTERM -> exit 143, hold_ms present).
	sigH := make(chan os.Signal, 1)
	holdReady := filepath.Join(t.TempDir(), "hold-r7-ready")
	doneSH := make(chan int, 1)
	go func() {
		doneSH <- Execute(Options{
			Factory: fac, Resource: "sigh", Signals: sigH, Cwd: fac,
			Command: []string{"sh", "-c", `touch "$1"; exec sleep 60`, "sh", holdReady},
		})
	}()
	waitForCondition(t, 5*time.Second, "hold-r7-ready", func() bool { return fileExists(holdReady) }) // clock-bound
	sigH <- syscall.SIGTERM
	<-doneSH

	// Inspect all lock.run spans.
	recs := readSpoolRecords(t, fac)
	byRes := make(map[string]map[string]any)
	runCount := 0
	for _, r := range recs {
		if r["kind"] == "span" && r["name"] == "lock.run" {
			runCount++
			attrs := r["attrs"].(map[string]any)
			byRes[attrs["lock.resource"].(string)] = r
		}
	}
	if runCount != 10 {
		t.Fatalf("got %d lock.run spans, want 10", runCount)
	}

	wantOutcomes := map[string]struct {
		exit     int64
		status   string
		outcome  string
		hasHold  bool
		timedOut bool
		dirty    bool
	}{
		"ok-res": {0, "ok", "completed", true, false, false},
		"fail7":  {7, "error", "failed", true, false, false},
		"pref70": {70, "error", "failed", true, false, false},
		"cmd75":  {75, "error", "failed", true, false, false},
		"cmd76":  {76, "error", "failed", true, false, false},
		"wto75":  {75, "error", "wait_timeout", false, false, false},
		"d76":    {76, "error", "dirty", false, false, true},
		"rt124":  {124, "error", "run_timeout", true, true, false},
		"sigw":   {143, "error", "interrupted", false, false, false},
		"sigh":   {143, "error", "interrupted", true, false, false},
	}
	for res, w := range wantOutcomes {
		r, ok := byRes[res]
		if !ok {
			t.Fatalf("missing lock.run span for %s", res)
		}
		attrs := r["attrs"].(map[string]any)
		gotExit, _ := attrs["exit_code"].(json.Number).Int64()
		if gotExit != w.exit || r["status"] != w.status || attrs["lock.outcome"] != w.outcome ||
			attrs["timed_out"] != w.timedOut || attrs["dirty"] != w.dirty {
			t.Errorf("%s: got exit=%d status=%v outcome=%v timed_out=%v dirty=%v, want %+v",
				res, gotExit, r["status"], attrs["lock.outcome"], attrs["timed_out"], attrs["dirty"], w)
		}
		_, hasHold := attrs["hold_ms"]
		if hasHold != w.hasHold {
			t.Errorf("%s: hasHold=%v, want %v", res, hasHold, w.hasHold)
		}
		if w.hasHold {
			startF, _ := strconv.ParseFloat(string(r["start"].(json.Number)), 64)
			endF, _ := strconv.ParseFloat(string(r["end"].(json.Number)), 64)
			waitMS, _ := attrs["wait_ms"].(json.Number).Int64()
			holdMS, _ := attrs["hold_ms"].(json.Number).Int64()
			durMS := (endF - startF) * 1000
			if math.Abs(float64(waitMS+holdMS)-durMS) > 2.0 {
				t.Errorf("%s: wait_ms(%d)+hold_ms(%d) differs from duration %.3fms by >2ms", res, waitMS, holdMS, durMS)
			}
		}
		content := r["content"].(map[string]any)
		if content["command"] == "" {
			t.Errorf("%s: empty content.command", res)
		}
	}

	// Verify item, factory.item.id, agent.name, worktree, commit_sha on ok-res (acquisition HEAD head2)
	// vs wto75 (call-start HEAD head2, before head3) vs fail7 (_integration) vs pref70 (no git).
	okRec := byRes["ok-res"]
	okAttrs := okRec["attrs"].(map[string]any)
	if okRec["item"] != "F" || okAttrs["factory.item.id"] != "F" || okAttrs["agent.name"] != "wf-impl" || okAttrs["commit_sha"] != head2 {
		t.Errorf("ok-res attribution wrong: item=%v attrs=%+v (want commit_sha=%s, not %s)", okRec["item"], okAttrs, head2, headItem)
	}
	wtoAttrs := byRes["wto75"]["attrs"].(map[string]any)
	if wtoAttrs["commit_sha"] != head2 {
		t.Errorf("wto75 commit_sha=%v, want call-start HEAD %s (not %s)", wtoAttrs["commit_sha"], head2, head3)
	}
	fail7Rec := byRes["fail7"]
	if _, hasItem := fail7Rec["item"]; hasItem {
		t.Errorf("_integration span should omit item: %+v", fail7Rec)
	}
	pref70Attrs := byRes["pref70"]["attrs"].(map[string]any)
	if _, hasWT := pref70Attrs["worktree"]; hasWT {
		t.Errorf("outside-git span should omit worktree: %+v", pref70Attrs)
	}

	// Contract check: telemetry_record.py + telemetry.py --once -> derived histograms!
	traces, _, metrics := validateSpoolWithPython(t, fac, true)
	joinedTraces := strings.Join(traces, "\n")
	joinedMetrics := strings.Join(metrics, "\n")
	if !strings.Contains(joinedTraces, `"lock.run"`) {
		t.Errorf("telemetry.py --once did not export lock.run trace")
	}
	if !strings.Contains(joinedMetrics, `"factory.lock.wait.duration"`) || !strings.Contains(joinedMetrics, `"factory.lock.held.duration"`) {
		t.Errorf("telemetry.py --once did not derive lock histograms:\n%s", joinedMetrics)
	}
}

func TestLock_R7_AC3_ContentionHolderAttribution(t *testing.T) {
	lockDir := t.TempDir()
	facA := setupTelemetryFactory(t, lockDir, struct{ id, repo, relPath string }{"A", "app", "wt/app/feat-a"})
	facB := setupTelemetryFactory(t, lockDir)
	wtA := filepath.Join(facA, "wt", "app", "feat-a")
	_ = makeGitRepo(t, wtA)
	if err := os.WriteFile(filepath.Join(facA, "state", "panes.tsv"), []byte("wf-holder\tw2:p1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// 1. Same-factory holder with pane + head -> lock.contended=true, lock.holder.agent & item, no other_factory.
	lpSame := seedHeldLock(t, lockDir, "samefac", 74001, facA)
	_ = os.WriteFile(filepath.Join(lpSame, "pane"), []byte("w2:p1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(lpSame, "head"), []byte(wtA+"\nabc123\n"), 0o644)
	clk1 := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	done1 := make(chan int, 1)
	go func() {
		done1 <- Execute(Options{
			Factory: facA, Resource: "samefac", Timeout: 1 * time.Second, Poll: 30 * time.Second, // clock-bound
			Now: clk1.Now, After: clk1.After, Watch: func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
			PID: 74002, PIDAlive: func(p int) bool { return p == 74001 || p == 74002 },
			Cwd: facA, Command: []string{"true"},
		})
	}()
	clk1.BlockUntil(1)
	clk1.Advance(1 * time.Second) // clock-bound
	<-done1

	// 2. Other-factory holder -> lock.contended=true, lock.holder.other_factory=true, no agent/item.
	lpOther := seedHeldLock(t, lockDir, "otherfac", 74011, facB)
	_ = os.WriteFile(filepath.Join(lpOther, "pane"), []byte("w2:p1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(lpOther, "head"), []byte(wtA+"\nabc123\n"), 0o644)
	clk2 := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	done2 := make(chan int, 1)
	go func() {
		done2 <- Execute(Options{
			Factory: facA, Resource: "otherfac", Timeout: 1 * time.Second, Poll: 30 * time.Second, // clock-bound
			Now: clk2.Now, After: clk2.After, Watch: func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
			PID: 74012, PIDAlive: func(p int) bool { return p == 74011 || p == 74012 },
			Cwd: facA, Command: []string{"true"},
		})
	}()
	clk2.BlockUntil(1)
	clk2.Advance(1 * time.Second) // clock-bound
	<-done2

	// 3. Unsigned lock (no root) -> lock.contended=true, ALL lock.holder.* omitted (finding 0.9!).
	lpUnsigned := filepath.Join(lockDir, "unsigned-c.lock")
	if err := os.MkdirAll(lpUnsigned, 0o755); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(lpUnsigned)
	clk3 := clocktest.New(info.ModTime().Add(10 * time.Second)) // clock-bound
	done3 := make(chan int, 1)
	go func() {
		done3 <- Execute(Options{
			Factory: facA, Resource: "unsigned-c", Timeout: 1 * time.Second, Poll: 30 * time.Second, // clock-bound
			Now: clk3.Now, After: clk3.After, Watch: func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
			PID: 74022, PIDAlive: func(p int) bool { return p == 74022 },
			Cwd: facA, Command: []string{"true"},
		})
	}()
	clk3.BlockUntil(1)
	clk3.Advance(1 * time.Second) // clock-bound
	<-done3

	recs := readSpoolRecords(t, facA)
	byRes := map[string]map[string]any{}
	for _, r := range recs {
		attrs := r["attrs"].(map[string]any)
		byRes[attrs["lock.resource"].(string)] = attrs
	}

	same := byRes["samefac"]
	if same["lock.contended"] != true || same["lock.holder.agent"] != "wf-holder" || same["lock.holder.item"] != "A" {
		t.Errorf("samefac attrs = %+v", same)
	}
	if _, hasOther := same["lock.holder.other_factory"]; hasOther {
		t.Errorf("samefac must not have other_factory: %+v", same)
	}

	other := byRes["otherfac"]
	if other["lock.contended"] != true || other["lock.holder.other_factory"] != true {
		t.Errorf("otherfac attrs = %+v", other)
	}
	if _, hasA := other["lock.holder.agent"]; hasA {
		t.Errorf("otherfac must omit lock.holder.agent: %+v", other)
	}
	if _, hasI := other["lock.holder.item"]; hasI {
		t.Errorf("otherfac must omit lock.holder.item: %+v", other)
	}

	uns := byRes["unsigned-c"]
	if uns["lock.contended"] != true {
		t.Errorf("unsigned-c should be contended: %+v", uns)
	}
	for _, k := range []string{"lock.holder.other_factory", "lock.holder.agent", "lock.holder.item"} {
		if _, exists := uns[k]; exists {
			t.Errorf("unsigned lock must omit %s: %+v", k, uns)
		}
	}
}

func TestLock_R7_AC4_UncontendedCallsOmitHolder(t *testing.T) {
	lockDir := t.TempDir()
	fac := setupTelemetryFactory(t, lockDir)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// 1. Free lock.
	Execute(Options{Factory: fac, Resource: "u-free", Cwd: fac, Command: []string{"true"}})

	// 2. Dirty lock.
	_ = os.WriteFile(filepath.Join(lockDir, "u-dirty.dirty"), []byte("dirty\n"), 0o644)
	Execute(Options{Factory: fac, Resource: "u-dirty", Cwd: fac, Command: []string{"true"}})

	// 3. Stale dead lock.
	lpDead := seedHeldLock(t, lockDir, "u-stale", 75001, fac)
	_ = os.Remove(filepath.Join(lpDead, "post-owed"))
	Execute(Options{Factory: fac, Resource: "u-stale", Cwd: fac, PIDAlive: func(int) bool { return false }, Command: []string{"true"}})

	// 4. Free lock behind live queue entry (no .lock dir exists).
	qDir := filepath.Join(lockDir, "u-queue.queue")
	_ = os.MkdirAll(qDir, 0o755)
	_ = os.WriteFile(filepath.Join(qDir, "1"), []byte("75010 "+fac+"\n"), 0o644)
	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	done := make(chan int, 1)
	go func() {
		done <- Execute(Options{
			Factory: fac, Resource: "u-queue", Timeout: 1 * time.Second, Poll: 30 * time.Second, // clock-bound
			Now: clk.Now, After: clk.After, Watch: func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
			PID: 75011, PIDAlive: func(p int) bool { return p == 75010 || p == 75011 },
			Cwd: fac, Command: []string{"true"},
		})
	}()
	clk.BlockUntil(1)
	clk.Advance(1 * time.Second) // clock-bound
	<-done

	recs := readSpoolRecords(t, fac)
	if len(recs) != 4 {
		t.Fatalf("got %d records, want 4", len(recs))
	}
	for _, r := range recs {
		attrs := r["attrs"].(map[string]any)
		if attrs["lock.contended"] != false {
			t.Errorf("%v: lock.contended = %v, want false", attrs["lock.resource"], attrs["lock.contended"])
		}
		for _, k := range []string{"lock.holder.other_factory", "lock.holder.agent", "lock.holder.item"} {
			if _, exists := attrs[k]; exists {
				t.Errorf("%v: unexpected %s", attrs["lock.resource"], k)
			}
		}
	}
}

func TestLock_R7_AC5_RecoverAndClearEmitNoSpan(t *testing.T) {
	lockDir := t.TempDir()
	fac := setupTelemetryFactory(t, lockDir)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	writeHook(t, fac, "nospan", "post", "true\n")
	lp := seedDeadPostOwed(t, lockDir, "nospan", fac, 76001)
	_ = os.WriteFile(filepath.Join(lp, "state", "x"), []byte("1"), 0o644)
	_ = os.WriteFile(filepath.Join(lockDir, "nospan.dirty"), []byte("dirty\n"), 0o644)

	if code := Execute(Options{Factory: fac, Resource: "nospan", Mode: ModeRecover, PIDAlive: func(int) bool { return false }, Cwd: fac}); code != 0 {
		t.Fatalf("--recover code=%d", code)
	}
	seedDeadPostOwed(t, lockDir, "nospan2", fac, 76002)
	if code := Execute(Options{Factory: fac, Resource: "nospan2", Mode: ModeClear, PIDAlive: func(int) bool { return false }, Cwd: fac}); code != 0 {
		t.Fatalf("--clear code=%d", code)
	}

	recs := readSpoolRecords(t, fac)
	for _, r := range recs {
		if r["kind"] == "span" && r["name"] == "lock.run" {
			t.Fatalf("--recover/--clear must not emit lock.run span: %+v", r)
		}
	}
}

func TestLock_R7_AC6_IncidentSpoolLogs(t *testing.T) {
	lockDir := t.TempDir()
	fac := setupTelemetryFactory(t, lockDir, struct{ id, repo, relPath string }{"F", "app", "wt/app/feat-f"})
	wtItem := filepath.Join(fac, "wt", "app", "feat-f")
	_ = makeGitRepo(t, wtItem)

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// 1. timed-out (run mode in item worktree -> WARN, matching span_id + item "F").
	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	ready := filepath.Join(t.TempDir(), "i6-ready")
	done := make(chan int, 1)
	go func() {
		done <- Execute(Options{
			Factory: fac, Resource: "i6-to", RunTimeout: 1 * time.Second, // clock-bound
			Now: clk.Now, After: clk.After, Cwd: wtItem,
			Command: []string{"sh", "-c", `touch "$1"; exec sleep 60`, "sh", ready},
		})
	}()
	waitForCondition(t, 5*time.Second, "i6-ready", func() bool { return fileExists(ready) }) // clock-bound
	clk.BlockUntil(1)
	driveClockUntilDone(t, clk, done, 1*time.Second, 20) // clock-bound

	// 2. dirty (run mode in item worktree -> WARN, matching span_id + item "F"),
	// 3. recover-failed (--recover -> WARN, no span_id, no item),
	// 4. recovered (--recover -> INFO, no span_id, no item).
	failFlag := filepath.Join(t.TempDir(), "i6-fail")
	_ = os.WriteFile(failFlag, []byte("1"), 0o644)
	writeHook(t, fac, "i6-rec", "pre", `echo ok > "$LOCK_STATE/x"`+"\n")
	writeHook(t, fac, "i6-rec", "post", `if [ -e "`+failFlag+`" ]; then return 2; fi; true`+"\n")
	Execute(Options{Factory: fac, Resource: "i6-rec", PID: 77101, Cwd: wtItem, Notify: func(string, string) {}, Command: []string{"true"}})
	deadH := func(p int) bool { return p != 77101 && round.ProcessAlive(p) }
	Execute(Options{Factory: fac, Resource: "i6-rec", Mode: ModeRecover, PIDAlive: deadH, Cwd: wtItem})
	_ = os.Remove(failFlag)
	Execute(Options{Factory: fac, Resource: "i6-rec", Mode: ModeRecover, PIDAlive: deadH, Cwd: wtItem})

	// 5. cleared (--clear -> INFO, no span_id, no item).
	seedDeadPostOwed(t, lockDir, "i6-clr", fac, 77102)
	Execute(Options{Factory: fac, Resource: "i6-clr", Mode: ModeClear, PIDAlive: func(int) bool { return false }, Cwd: wtItem})

	incLines := strings.Split(strings.TrimSpace(readFileString(filepath.Join(lockDir, "incidents.log"))), "\n")
	recs := readSpoolRecords(t, fac)

	spanByRes := map[string]string{}
	var logs []map[string]any
	for _, r := range recs {
		attrs := r["attrs"].(map[string]any)
		if r["kind"] == "span" && r["name"] == "lock.run" {
			spanByRes[attrs["lock.resource"].(string)] = r["span_id"].(string)
		} else if r["kind"] == "log" && attrs["event.name"] == "lock.incident" {
			logs = append(logs, r)
		}
	}
	if len(logs) != len(incLines) || len(logs) != 5 {
		t.Fatalf("got %d lock.incident logs vs %d incidents.log lines (want 5)", len(logs), len(incLines))
	}

	want := []struct {
		kind    string
		sev     string
		runMode bool
		res     string
	}{
		{"timed-out", "WARN", true, "i6-to"},
		{"dirty", "WARN", true, "i6-rec"},
		{"recover-failed", "WARN", false, "i6-rec"},
		{"recovered", "INFO", false, "i6-rec"},
		{"cleared", "INFO", false, "i6-clr"},
	}
	for i, w := range want {
		l := logs[i]
		attrs := l["attrs"].(map[string]any)
		content := l["content"].(map[string]any)
		if attrs["lock.incident"] != w.kind || l["severity"] != w.sev || l["body"] != "" || content["lock.incident.detail"] == "" {
			t.Errorf("log[%d] mismatch: %+v", i, l)
		}
		if w.runMode {
			if l["span_id"] != spanByRes[w.res] || l["item"] != "F" || attrs["factory.item.id"] != "F" {
				t.Errorf("log[%d] run-mode link wrong: span_id=%v want=%v item=%v", i, l["span_id"], spanByRes[w.res], l["item"])
			}
		} else {
			if _, hasSID := l["span_id"]; hasSID {
				t.Errorf("log[%d] recover/clear must omit span_id: %+v", i, l)
			}
			if _, hasItem := l["item"]; hasItem {
				t.Errorf("log[%d] recover/clear must omit item: %+v", i, l)
			}
		}
	}

	// Validate with telemetry_record.py and telemetry.py --once.
	_, exportedLogs, _ := validateSpoolWithPython(t, fac, true)
	if !strings.Contains(strings.Join(exportedLogs, "\n"), `"lock.incident"`) {
		t.Errorf("telemetry.py --once did not export lock.incident logs")
	}
}

func TestLock_R7_AC7_ConcurrentSpoolAppendsNoHTTP(t *testing.T) {
	lockDir := t.TempDir()
	fac := setupTelemetryFactory(t, lockDir)

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
	t.Setenv("OTEL_SDK_DISABLED", "")

	// 8 concurrent goroutines on distinct per-worker resources r0..r7, 25 calls each, 3 KB command -> 200 whole JSON lines, 0 HTTP requests.
	const workers = 8
	const perWorker = 25
	bigArg := strings.Repeat("a", 3072)

	var wg sync.WaitGroup
	for g := 0; g < workers; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			res := fmt.Sprintf("r%d", id)
			for i := 0; i < perWorker; i++ {
				code := Execute(Options{
					Factory:  fac,
					Resource: res,
					Cwd:      fac,
					Command:  []string{"true", bigArg},
				})
				if code != 0 {
					t.Errorf("worker %d iter %d: code=%d", id, i, code)
				}
			}
		}(g)
	}
	wg.Wait()

	if hits.Load() != 0 {
		t.Fatalf("factory lock sent %d HTTP requests (want 0)", hits.Load())
	}
	recs := readSpoolRecords(t, fac)
	if len(recs) != workers*perWorker {
		t.Fatalf("got %d spool records, want %d", len(recs), workers*perWorker)
	}
}

func TestLock_R7_AC8_TelemetryWriteErrorIsolation(t *testing.T) {
	lockDir := t.TempDir()
	fac := setupTelemetryFactory(t, lockDir)
	// Replace state/telemetry with a regular file so spool append fails.
	if err := os.WriteFile(filepath.Join(fac, "state", "telemetry"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	var out, errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "plain",
		Cwd:      fac,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", "echo cmd-out; exit 7"},
	})
	if code != 7 {
		t.Fatalf("code = %d, want 7", code)
	}
	if out.String() != "cmd-out\n" {
		t.Fatalf("stdout = %q, want cmd-out\\n", out.String())
	}
	if !strings.Contains(errOut.String(), "state/telemetry") {
		t.Fatalf("stderr missing state/telemetry warning: %q", errOut.String())
	}
}

type emitHelperSpec struct {
	Factory  string `json:"factory"`
	Resource string `json:"resource"`
	Signal   int    `json:"signal"`
}

// TestLockEmitSignalHelperProcess runs Execute with real OS signal handling
// (Options.Signals == nil) and sends a real OS signal to itself inside
// BeforeEmit so R7.AC9 exercises real OS signal masking during lock.run emission.
func TestLockEmitSignalHelperProcess(t *testing.T) {
	raw := os.Getenv("GO_LOCK_EMIT_HELPER_SPEC")
	if raw == "" {
		return
	}
	var spec emitHelperSpec
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		os.Exit(2)
	}
	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	go func() {
		clk.BlockUntil(1)
		clk.Advance(1 * time.Second) // clock-bound
	}()
	code := Execute(Options{
		Factory:  spec.Factory,
		Resource: spec.Resource,
		Timeout:  1 * time.Second,  // clock-bound
		Poll:     30 * time.Second, // clock-bound
		Now:      clk.Now,
		After:    clk.After,
		Watch:    func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
		PID:      79002,
		PIDAlive: func(p int) bool { return p == 79001 || p == 79002 },
		Cwd:      spec.Factory,
		BeforeEmit: func() {
			_ = syscall.Kill(os.Getpid(), syscall.Signal(spec.Signal))
			<-time.After(30 * time.Millisecond)
		},
		Command: []string{"true"},
	})
	os.Exit(code)
}

func TestLock_R7_AC9_SignalDuringFinalSpanEmit(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		sig  syscall.Signal
	}{
		{"SIGTERM", syscall.SIGTERM},
		{"SIGHUP", syscall.SIGHUP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lockDir := t.TempDir()
			fac := setupTelemetryFactory(t, lockDir)
			seedHeldLock(t, lockDir, "midemit", 79001, fac)

			payload, err := json.Marshal(emitHelperSpec{
				Factory:  fac,
				Resource: "midemit",
				Signal:   int(tc.sig),
			})
			if err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command(exe, "-test.run=^TestLockEmitSignalHelperProcess$")
			cmd.Env = append(os.Environ(),
				"GO_LOCK_EMIT_HELPER_SPEC="+string(payload),
				"OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318",
				"OTEL_SDK_DISABLED=",
			)
			out, err := cmd.CombinedOutput()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 75 {
				t.Fatalf("real %s during BeforeEmit: err=%v, output=%q", tc.name, err, out)
			}

			recs := readSpoolRecords(t, fac)
			if len(recs) != 1 {
				t.Fatalf("got %d lock.run lines, want 1", len(recs))
			}
			attrs := recs[0]["attrs"].(map[string]any)
			gotExit, _ := attrs["exit_code"].(json.Number).Int64()
			if gotExit != 75 || attrs["lock.outcome"] != "wait_timeout" {
				t.Fatalf("unexpected span after mid-emit %s: %+v", tc.name, recs[0])
			}
		})
	}
}

type coSignalHelperSpec struct {
	Factory     string   `json:"factory"`
	Resource    string   `json:"resource"`
	RunTimeoutS int      `json:"run_timeout_s"`
	SendSignal  bool     `json:"send_signal"`
	Signal      int      `json:"signal"`
	DelayMS     int      `json:"delay_ms"`
	Command     []string `json:"command"`
}

type triggerWriter struct {
	once sync.Once
	fn   func()
}

func (w *triggerWriter) Write(p []byte) (int, error) {
	if len(p) > 0 && w.fn != nil {
		w.once.Do(w.fn)
	}
	return len(p), nil
}

// TestLockCoSignalHelperProcess runs Execute with real OS signal handling
// (Options.Signals == nil) and schedules a delayed OS signal to itself from
// Options.Stdout so command termination (waitCh / done) wins select before
// os/signal delivers the co-delivered signal.
func TestLockCoSignalHelperProcess(t *testing.T) {
	raw := os.Getenv("GO_LOCK_COSIG_HELPER_SPEC")
	if raw == "" {
		return
	}
	var spec coSignalHelperSpec
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		os.Exit(2)
	}
	var stdout io.Writer = io.Discard
	if spec.SendSignal {
		delay := time.Duration(spec.DelayMS) * time.Millisecond
		sig := syscall.Signal(spec.Signal)
		stdout = &triggerWriter{
			fn: func() {
				time.AfterFunc(delay, func() {
					_ = syscall.Kill(os.Getpid(), sig)
				})
			},
		}
	}
	code := Execute(Options{
		Factory:    spec.Factory,
		Resource:   spec.Resource,
		RunTimeout: time.Duration(spec.RunTimeoutS) * time.Second, // clock-bound
		After: func(d time.Duration) <-chan time.Time {
			if d == time.Second { // clock-bound
				return time.After(10 * time.Millisecond)
			}
			return time.After(d)
		},
		Stdout:  stdout,
		Cwd:     spec.Factory,
		Command: spec.Command,
	})
	os.Exit(code)
}

func TestLock_R7_AC9_CoDeliveredSignalRace(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	type testCase struct {
		name        string
		hooks       bool
		runTimeoutS int
		sendSignal  bool
		sig         syscall.Signal
		wantExit    int
		wantOutcome string
		spawnChild  bool
	}
	cases := []testCase{
		{
			name:        "plain-no-rt",
			sendSignal:  true,
			sig:         syscall.SIGTERM,
			wantExit:    143,
			wantOutcome: "interrupted",
		},
		{
			name:        "plain-no-rt-SIGHUP",
			sendSignal:  true,
			sig:         syscall.SIGHUP,
			wantExit:    129,
			wantOutcome: "interrupted",
		},
		{
			name:        "plain-rt",
			runTimeoutS: 30,
			sendSignal:  true,
			sig:         syscall.SIGTERM,
			wantExit:    143,
			wantOutcome: "interrupted",
			spawnChild:  true,
		},
		{
			name:        "hooks-no-rt",
			hooks:       true,
			sendSignal:  true,
			sig:         syscall.SIGTERM,
			wantExit:    143,
			wantOutcome: "interrupted",
		},
		{
			name:        "hooks-rt",
			hooks:       true,
			runTimeoutS: 30,
			sendSignal:  true,
			sig:         syscall.SIGTERM,
			wantExit:    143,
			wantOutcome: "interrupted",
			spawnChild:  true,
		},
		{
			name:        "plain-no-rt-cmd-only",
			sendSignal:  false,
			sig:         syscall.SIGTERM,
			wantExit:    143,
			wantOutcome: "failed",
		},
		{
			name:        "hooks-no-rt-cmd-only",
			hooks:       true,
			sendSignal:  false,
			sig:         syscall.SIGTERM,
			wantExit:    143,
			wantOutcome: "failed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lockDir := t.TempDir()
			fac := setupTelemetryFactory(t, lockDir)
			res := "cosig-" + tc.name
			postFile := filepath.Join(t.TempDir(), "post-result")
			childPIDFile := filepath.Join(t.TempDir(), "child.pid")

			t.Cleanup(func() {
				if p, err := strconv.Atoi(strings.TrimSpace(readFileString(childPIDFile))); err == nil && p > 0 {
					_ = syscall.Kill(p, syscall.SIGKILL)
				}
			})

			if tc.hooks {
				if tc.spawnChild {
					writeHook(t, fac, res, "post", `p=$(cat "`+childPIDFile+`" 2>/dev/null || true); if [ -n "$p" ] && kill -0 "$p" 2>/dev/null; then echo ALIVE > "`+postFile+`"; else echo DEAD > "`+postFile+`"; fi`+"\n")
				} else {
					writeHook(t, fac, res, "post", `echo ran > "`+postFile+`"`+"\n")
				}
			}

			killFlag := "-TERM"
			if tc.sig == syscall.SIGHUP {
				killFlag = "-HUP"
			}
			var command []string
			if tc.spawnChild {
				command = []string{"sh", "-c", `sleep 300 </dev/null >/dev/null 2>&1 & echo $! > "$1"; printf x; kill ` + killFlag + ` $$`, "sh", childPIDFile}
			} else {
				command = []string{"sh", "-c", `printf x; kill ` + killFlag + ` $$`}
			}

			payload, err := json.Marshal(coSignalHelperSpec{
				Factory:     fac,
				Resource:    res,
				RunTimeoutS: tc.runTimeoutS,
				SendSignal:  tc.sendSignal,
				Signal:      int(tc.sig),
				DelayMS:     5,
				Command:     command,
			})
			if err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command(exe, "-test.run=^TestLockCoSignalHelperProcess$")
			cmd.Env = append(os.Environ(),
				"GO_LOCK_COSIG_HELPER_SPEC="+string(payload),
				"OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318",
				"OTEL_SDK_DISABLED=",
			)
			out, err := cmd.CombinedOutput()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != tc.wantExit {
				t.Fatalf("%s: exit err=%v (want code %d), output=%q", tc.name, err, tc.wantExit, out)
			}

			if fileExists(filepath.Join(lockDir, res+".lock")) {
				t.Fatalf("%s: lock directory left behind", tc.name)
			}
			if tc.hooks {
				gotPost := strings.TrimSpace(readFileString(postFile))
				wantPost := "ran"
				if tc.spawnChild {
					wantPost = "DEAD"
				}
				if gotPost != wantPost {
					t.Fatalf("%s: post hook saw %q, want %q", tc.name, gotPost, wantPost)
				}
			}
			if tc.spawnChild {
				childPID, err := strconv.Atoi(strings.TrimSpace(readFileString(childPIDFile)))
				if err != nil || childPID <= 0 {
					t.Fatalf("%s: child pid not recorded: %q", tc.name, readFileString(childPIDFile))
				}
				if round.ProcessAlive(childPID) {
					t.Fatalf("%s: background child %d still alive after co-delivered signal", tc.name, childPID)
				}
			}

			recs := readSpoolRecords(t, fac)
			if len(recs) != 1 {
				t.Fatalf("%s: got %d lock.run lines, want 1", tc.name, len(recs))
			}
			attrs := recs[0]["attrs"].(map[string]any)
			gotExit, _ := attrs["exit_code"].(json.Number).Int64()
			if int(gotExit) != tc.wantExit || attrs["lock.outcome"] != tc.wantOutcome {
				t.Fatalf("%s: got exit_code=%d lock.outcome=%v, want exit_code=%d lock.outcome=%s",
					tc.name, gotExit, attrs["lock.outcome"], tc.wantExit, tc.wantOutcome)
			}
		})
	}
}
