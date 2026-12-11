package agents

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

func repoScriptsDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Clean(filepath.Join(wd, "..", "..", "scripts"))
	if _, err := os.Stat(filepath.Join(dir, "telemetry.py")); err != nil {
		t.Fatalf("scripts/telemetry.py not found at %s: %v", dir, err)
	}
	return dir
}

func copyTelemetryScripts(t *testing.T, factoryDir string) string {
	t.Helper()
	scriptsDir := repoScriptsDir(t)
	binDir := filepath.Join(factoryDir, "bin")
	mustMkdirAll(t, binDir)
	matches, err := filepath.Glob(filepath.Join(scriptsDir, "telemetry*.py"))
	if err != nil || len(matches) == 0 {
		t.Fatalf("glob telemetry*.py in %s: %v (%d)", scriptsDir, err, len(matches))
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
	return binDir
}

func writeSentinelTelemetryScript(t *testing.T, factoryDir string) string {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(factoryDir, "telemetry-invoked.log")
	scriptPath := filepath.Join(factoryDir, "bin", "telemetry.py")
	mustMkdirAll(t, filepath.Dir(scriptPath))
	body := "#!" + sh + "\nprintf '%s\\n' \"$*\" >> '" + marker + "'\n"
	if err := os.WriteFile(scriptPath, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return marker
}

func readSpoolLines(t *testing.T, factoryDir string) []map[string]any {
	t.Helper()
	path := filepath.Join(factoryDir, "state", "telemetry", "events.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read spool %s: %v", path, err)
	}
	var out []map[string]any
	for _, raw := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if raw == "" {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber()
		var obj map[string]any
		if err := dec.Decode(&obj); err != nil {
			t.Fatalf("decode spool line %q: %v", raw, err)
		}
		out = append(out, obj)
	}
	return out
}

func validateSpoolWithPython(t *testing.T, factoryDir string, exportOnce bool) (logs []string) {
	t.Helper()
	scriptsDir := repoScriptsDir(t)
	spoolPath := filepath.Join(factoryDir, "state", "telemetry", "events.jsonl")

	// 1. Validate every line through scripts/telemetry_record.py#parse_line.
	pyCode := `import sys
sys.dont_write_bytecode = True
sys.path.insert(0, sys.argv[1])
import telemetry_record
with open(sys.argv[2], "rb") as fh:
    lines = [l for l in fh if l.strip()]
assert lines, "empty spool"
for i, line in enumerate(lines, 1):
    rec = telemetry_record.parse_line(line)
    assert rec is not None, f"parse_line rejected line {i}: {line!r}"
`
	cmd := exec.Command("python3", "-B", "-c", pyCode, scriptsDir, spoolPath)
	cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("telemetry_record.py#parse_line failed: %v\n%s", err, out)
	}
	if !exportOnce {
		return nil
	}

	// 2. Copy telemetry*.py into factoryDir/bin and export via --once to an offline httptest server.
	binDir := copyTelemetryScripts(t, factoryDir)
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/v1/logs" {
			mu.Lock()
			logs = append(logs, string(body))
			mu.Unlock()
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()

	exp := exec.Command("python3", "-B", filepath.Join(binDir, "telemetry.py"), "--once")
	exp.Env = append(os.Environ(),
		"PYTHONDONTWRITEBYTECODE=1",
		"OTEL_EXPORTER_OTLP_ENDPOINT="+srv.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION=none",
		"OTEL_SDK_DISABLED=",
		"FACTORY_OTEL_CAPTURE=full",
	)
	if out, err := exp.CombinedOutput(); err != nil {
		t.Fatalf("telemetry.py --once failed: %v\n%s", err, out)
	}
	return logs
}

func TestAgents_R6_AC1_DisabledTelemetryIsNoOp(t *testing.T) {
	cases := []struct {
		name     string
		envFile  string
		setEP    bool
		epVal    string
		disabled string
	}{
		{"endpoint unset", "", false, "", ""},
		{"empty env overrides factory.env", "OTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n", true, "", ""},
		{"OTEL_SDK_DISABLED=TRUE", "OTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n", false, "", "TRUE"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newTestFixture(t)
			t.Setenv("HERDR_ENV", "1")
			if tc.envFile != "" {
				fx.writeEnv(t, tc.envFile)
			}
			if tc.setEP {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tc.epVal)
			} else {
				// Ensure unset (not just empty) when testing factory.env fallback with SDK disabled or unset.
				prev, had := os.LookupEnv("OTEL_EXPORTER_OTLP_ENDPOINT")
				_ = os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
				t.Cleanup(func() {
					if had {
						_ = os.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", prev)
					} else {
						_ = os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
					}
				})
			}
			t.Setenv("OTEL_SDK_DISABLED", tc.disabled)

			marker := writeSentinelTelemetryScript(t, fx.dir)
			fx.writeTeam(t,
				"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
					"#off t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")

			if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
				t.Fatalf("Up: %v", err)
			}
			if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-spec", "", false); err != nil {
				t.Fatalf("Add: %v", err)
			}
			if err := List(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{})); err != nil {
				t.Fatalf("List: %v", err)
			}
			if err := Kinds(&bytes.Buffer{}, true); err != nil {
				t.Fatalf("Kinds: %v", err)
			}
			if err := Remove(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-spec", false); err != nil {
				t.Fatalf("Remove: %v", err)
			}

			if _, err := os.Stat(filepath.Join(fx.dir, "state", "telemetry")); err == nil {
				t.Fatal("disabled telemetry must not create state/telemetry/")
			}
			if _, err := os.Stat(marker); err == nil {
				data, _ := os.ReadFile(marker)
				t.Fatalf("disabled telemetry invoked bin/telemetry.py: %s", string(data))
			}
		})
	}
}

func TestAgents_R6_AC2_StartLifecycleSpoolRecords(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")

	var httpHits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
	marker := writeSentinelTelemetryScript(t, fx.dir)

	clk := clocktest.New(time.Date(2026, 12, 10, 15, 30, 0, 123456000, time.UTC))
	fx.writeTeam(t,
		"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
			"t-spec\tspec\tclaude\tall\t--append-system-prompt-file {role_file}\n"+
			"#off t-impl\timplementer\tpi\tall\t--append-system-prompt {role_file}\n")

	opts := fx.opts(&bytes.Buffer{}, &bytes.Buffer{})
	opts.Now = clk.Now
	opts.After = clk.After
	opts.StartDaemon = func(ctx context.Context, factoryDir string) (string, string) {
		return "telemetry: daemon started (pid 99999)\n", ""
	}

	if err := Up(context.Background(), opts, false); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if err := Add(context.Background(), opts, "t-impl", "", false); err != nil {
		t.Fatalf("Add: %v", err)
	}

	if httpHits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests during Up/Add, got %d", httpHits.Load())
	}
	if _, err := os.Stat(marker); err == nil {
		data, _ := os.ReadFile(marker)
		t.Fatalf("expected 0 bin/telemetry.py --emit calls, got: %s", string(data))
	}

	panes, err := LoadPanes(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	recs := readSpoolLines(t, fx.dir)
	if len(recs) != 3 {
		t.Fatalf("expected 3 spool records, got %d: %+v", len(recs), recs)
	}

	wantRows := []struct{ name, role, kind string }{
		{"t-orch", "orchestrator", "pi"},
		{"t-spec", "spec", "claude"},
		{"t-impl", "implementer", "pi"},
	}
	wantTime := fmt.Sprintf("%d.%06d", clk.Now().Unix(), clk.Now().Nanosecond()/1000)
	for i, want := range wantRows {
		rec := recs[i]
		if rec["v"].(json.Number).String() != "1" || rec["kind"] != "log" || rec["severity"] != "INFO" || rec["body"] != "" {
			t.Errorf("rec[%d] header unexpected: %+v", i, rec)
		}
		if rec["time"].(json.Number).String() != wantTime {
			t.Errorf("rec[%d] time = %v, want %s", i, rec["time"], wantTime)
		}
		if _, hasItem := rec["item"]; hasItem {
			t.Errorf("rec[%d] must omit item: %+v", i, rec)
		}
		attrs := rec["attrs"].(map[string]any)
		if _, hasItemID := attrs["factory.item.id"]; hasItemID {
			t.Errorf("rec[%d] must omit factory.item.id: %+v", i, attrs)
		}
		if attrs["event.name"] != "agent.lifecycle" ||
			attrs["agent.action"] != "start" ||
			attrs["agent.name"] != want.name ||
			attrs["agent.role"] != want.role ||
			attrs["agent.kind"] != want.kind ||
			attrs["agent.pane"] != panes[want.name].Pane {
			t.Errorf("rec[%d] attrs = %+v, want %+v pane=%s", i, attrs, want, panes[want.name].Pane)
		}
	}

	// Validate via Python telemetry_record.py#parse_line AND telemetry.py --once.
	exportedLogs := validateSpoolWithPython(t, fx.dir, true)
	if len(exportedLogs) == 0 || !strings.Contains(strings.Join(exportedLogs, "\n"), "agent.lifecycle") {
		t.Fatalf("telemetry.py --once did not export agent.lifecycle logs: %v", exportedLogs)
	}
}

func TestAgents_R6_AC3_StartFailedSpoolRecord(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")

	clk := clocktest.New(time.Date(2026, 12, 10, 15, 31, 0, 0, time.UTC))
	fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
	fx.fake.StartFunc = func(name, kind, paneID string, timeout time.Duration, extraArgs []string) error {
		return errors.New("boom")
	}

	opts := fx.opts(&bytes.Buffer{}, &bytes.Buffer{})
	opts.Now = clk.Now
	opts.After = clk.After

	done := make(chan error, 1)
	go func() { done <- Up(context.Background(), opts, false) }()
	for i := 0; i < 3; i++ {
		clk.BlockUntil(1)
		clk.Advance(3 * time.Second) // clock-bound
	}
	if err := <-done; err == nil {
		t.Fatal("expected Up failure")
	}

	panes, _ := LoadPanes(fx.dir)
	recs := readSpoolLines(t, fx.dir)
	if len(recs) != 1 {
		t.Fatalf("expected 1 start-failed record, got %d: %+v", len(recs), recs)
	}
	rec := recs[0]
	if rec["severity"] != "ERROR" {
		t.Fatalf("severity = %v, want ERROR", rec["severity"])
	}
	if _, hasItem := rec["item"]; hasItem {
		t.Fatalf("must omit item: %+v", rec)
	}
	attrs := rec["attrs"].(map[string]any)
	if attrs["event.name"] != "agent.lifecycle" ||
		attrs["agent.action"] != "start-failed" ||
		attrs["agent.name"] != "t-spec" ||
		attrs["agent.role"] != "spec" ||
		attrs["agent.kind"] != "pi" ||
		attrs["agent.pane"] != panes["t-spec"].Pane {
		t.Fatalf("attrs unexpected: %+v", attrs)
	}
	if _, hasItemID := attrs["factory.item.id"]; hasItemID {
		t.Fatalf("must omit factory.item.id: %+v", attrs)
	}
	validateSpoolWithPython(t, fx.dir, false)
}

func TestAgents_R6_AC4_RemoveLifecycleSpoolRecord(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")

	clk := clocktest.New(time.Date(2026, 12, 10, 15, 32, 0, 500000000, time.UTC))
	fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
	if err := SavePanes(fx.dir, map[string]PaneRecord{"t-spec": {Pane: "p7", Tab: "t1"}}); err != nil {
		t.Fatal(err)
	}
	fx.fake.List = []herdr.Agent{{Name: "t-spec", PaneID: "p7", Status: "idle"}}

	opts := fx.opts(&bytes.Buffer{}, &bytes.Buffer{})
	opts.Now = clk.Now
	if err := Remove(context.Background(), opts, "t-spec", false); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	recs := readSpoolLines(t, fx.dir)
	if len(recs) != 1 {
		t.Fatalf("expected 1 remove record, got %d", len(recs))
	}
	rec := recs[0]
	if rec["severity"] != "INFO" {
		t.Fatalf("severity = %v, want INFO", rec["severity"])
	}
	if _, hasItem := rec["item"]; hasItem {
		t.Fatalf("must omit item: %+v", rec)
	}
	attrs := rec["attrs"].(map[string]any)
	if attrs["event.name"] != "agent.lifecycle" ||
		attrs["agent.action"] != "remove" ||
		attrs["agent.name"] != "t-spec" ||
		attrs["agent.pane"] != "p7" {
		t.Fatalf("attrs unexpected: %+v", attrs)
	}
	for _, forbidden := range []string{"agent.role", "agent.kind", "factory.item.id"} {
		if _, exists := attrs[forbidden]; exists {
			t.Errorf("remove record must omit %s: %+v", forbidden, attrs)
		}
	}
	validateSpoolWithPython(t, fx.dir, false)
}

func TestAgents_R6_AC5_ReadOnlyDryRunAndRefusalsWriteZeroSpool(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")

	_ = List(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}))
	_ = Kinds(&bytes.Buffer{}, true)
	_ = Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
	_ = Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", "", true)
	// Refusals:
	_ = Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-missing", "", false)
	_ = Remove(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", false)
	fx.fake.AddStranger("t-orch", "working")
	_ = Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false)

	if _, err := os.Stat(filepath.Join(fx.dir, "state", "telemetry")); err == nil {
		t.Fatal("read-only, dry-run, and refused commands must not create state/telemetry/")
	}
}

func TestAgents_R6_AC6_SpoolWriteFailurePreservesStdoutAndExit(t *testing.T) {
	runPair := func(t *testing.T, enabled bool) (addOut, remOut, addErr, remErr string) {
		t.Helper()
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		if enabled {
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
		} else {
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		}
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		mustWriteFile(t, filepath.Join(fx.dir, "state", "telemetry"), "blocking regular file\n")

		var aOut, aErr, rOut, rErr bytes.Buffer
		if err := Add(context.Background(), fx.opts(&aOut, &aErr), "t-orch", "", false); err != nil {
			t.Fatalf("enabled=%v Add failed: %v", enabled, err)
		}
		if err := Remove(context.Background(), fx.opts(&rOut, &rErr), "t-orch", false); err != nil {
			t.Fatalf("enabled=%v Remove failed: %v", enabled, err)
		}
		return aOut.String(), rOut.String(), aErr.String(), rErr.String()
	}

	disAddOut, disRemOut, _, _ := runPair(t, false)
	enAddOut, enRemOut, enAddErr, enRemErr := runPair(t, true)

	if enAddOut != disAddOut {
		t.Fatalf("Add stdout changed on spool error:\ngot:  %q\nwant: %q", enAddOut, disAddOut)
	}
	if enRemOut != disRemOut {
		t.Fatalf("Remove stdout changed on spool error:\ngot:  %q\nwant: %q", enRemOut, disRemOut)
	}
	for name, stderr := range map[string]string{"add": enAddErr, "remove": enRemErr} {
		lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
		if len(lines) != 1 || !strings.Contains(lines[0], "state/telemetry") {
			t.Errorf("%s stderr = %q, want 1 line naming state/telemetry", name, stderr)
		}
		if strings.Contains(stderr, "Traceback") || strings.Contains(stderr, "goroutine") {
			t.Errorf("%s stderr contains stack trace: %q", name, stderr)
		}
	}
}

func TestAgents_R6_AC7_UpStartsTelemetryDaemon(t *testing.T) {
	t.Run("stub daemon verifies HERDR_ENV=1 and forwards stdout verbatim", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")

		sh, err := exec.LookPath("sh")
		if err != nil {
			t.Fatal(err)
		}
		envCheckFile := filepath.Join(fx.dir, "daemon-env.txt")
		scriptPath := filepath.Join(fx.dir, "bin", "telemetry.py")
		mustMkdirAll(t, filepath.Dir(scriptPath))
		body := "#!" + sh + "\n" +
			"printf 'args=%s HERDR_ENV=%s\\n' \"$*\" \"$HERDR_ENV\" > '" + envCheckFile + "'\n" +
			"printf 'telemetry: daemon started (pid 4242)\\n'\n"
		if err := os.WriteFile(scriptPath, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
			t.Fatalf("Up: %v", err)
		}
		if errBuf.Len() != 0 {
			t.Fatalf("unexpected stderr: %q", errBuf.String())
		}
		if !strings.HasSuffix(out.String(), "telemetry: daemon started (pid 4242)\n") {
			t.Fatalf("Up stdout missing daemon output:\n%s", out.String())
		}
		envGot, err := os.ReadFile(envCheckFile)
		if err != nil {
			t.Fatalf("read daemon env check: %v", err)
		}
		if string(envGot) != "args=--daemon HERDR_ENV=1\n" {
			t.Fatalf("daemon env = %q, want 'args=--daemon HERDR_ENV=1\\n'", string(envGot))
		}
	})

	t.Run("real scripts/telemetry.py --daemon exports spool and stops cleanly", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("PYTHONDONTWRITEBYTECODE", "1")

		receivedLog := make(chan string, 4)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if r.URL.Path == "/v1/logs" && strings.Contains(string(body), "agent.lifecycle") {
				select {
				case receivedLog <- string(body):
				default:
				}
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
		}))
		defer srv.Close()

		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
		t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
		t.Setenv("FACTORY_OTEL_CAPTURE", "full")

		// Copy scripts/telemetry*.py into <tempFactory>/bin/ (Finding 0.6) so ROOT resolves to fx.dir.
		binDir := copyTelemetryScripts(t, fx.dir)
		t.Cleanup(func() {
			stop := exec.Command("python3", "-B", filepath.Join(binDir, "telemetry.py"), "--stop")
			stop.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
			_, _ = stop.CombinedOutput()
		})

		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		var out, errBuf bytes.Buffer
		if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
			t.Fatalf("Up: %v (stderr=%s)", err, errBuf.String())
		}
		if !strings.Contains(out.String(), "telemetry: daemon started (pid ") {
			t.Fatalf("expected real daemon started line on stdout, got:\nstdout=%s\nstderr=%s", out.String(), errBuf.String())
		}

		select {
		case payload := <-receivedLog:
			if !strings.Contains(payload, "t-orch") {
				t.Fatalf("exported log missing agent name t-orch: %s", payload)
			}
		case <-time.After(15 * time.Second): // clock-bound
			t.Fatal("timed out waiting for real telemetry daemon to export /v1/logs")
		}
	})
}

func TestAgents_R6_AC8_OnlyLiveUpStartsDaemon(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	marker := writeSentinelTelemetryScript(t, fx.dir)
	fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")

	// up --dry-run, list, kinds, add --dry-run, live add, remove, refused up, failed up.
	_ = Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
	_ = List(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}))
	_ = Kinds(&bytes.Buffer{}, true)
	_ = Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", "", true)
	if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", "", false); err != nil {
		t.Fatalf("Add: %v", err)
	}
	// Refused up (already running).
	_ = Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false)
	if err := Remove(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", false); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	// Failed up (4 failed start attempts).
	fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
	clk := clocktest.New(time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC))
	fx.fake.StartFunc = func(name, kind, paneID string, timeout time.Duration, extraArgs []string) error {
		return errors.New("fail")
	}
	opts := fx.opts(&bytes.Buffer{}, &bytes.Buffer{})
	opts.Now = clk.Now
	opts.After = clk.After
	done := make(chan error, 1)
	go func() { done <- Up(context.Background(), opts, false) }()
	for i := 0; i < 3; i++ {
		clk.BlockUntil(1)
		clk.Advance(3 * time.Second) // clock-bound
	}
	if err := <-done; err == nil {
		t.Fatal("expected failed Up")
	}

	if _, err := os.Stat(marker); err == nil {
		data, _ := os.ReadFile(marker)
		t.Fatalf("daemon must not be invoked by non-Up or failed Up calls: %s", string(data))
	}
}

func TestAgents_R6_AC9_DaemonFailureIsolationAndTimeoutKill(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("missing bin/telemetry.py", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")

		var out, errBuf bytes.Buffer
		if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
			t.Fatalf("Up must exit 0: %v", err)
		}
		want := "agents: the telemetry daemon did not start (no bin/telemetry.py): bin/telemetry.py --daemon starts it\n"
		if errBuf.String() != want {
			t.Fatalf("stderr = %q, want %q", errBuf.String(), want)
		}
		if len(fx.fake.List) != 1 {
			t.Fatalf("team should still be started: %+v", fx.fake.List)
		}
	})

	t.Run("failing script with stderr message", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		scriptPath := filepath.Join(fx.dir, "bin", "telemetry.py")
		mustMkdirAll(t, filepath.Dir(scriptPath))
		if err := os.WriteFile(scriptPath, []byte("#!"+sh+"\necho 'first line' >&2\necho '  bad   config  ' >&2\nexit 3\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
			t.Fatalf("Up must exit 0: %v", err)
		}
		want := "agents: the telemetry daemon did not start (bad config): bin/telemetry.py --daemon starts it\n"
		if errBuf.String() != want {
			t.Fatalf("stderr = %q, want %q", errBuf.String(), want)
		}
	})

	t.Run("failing script with empty stderr", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		scriptPath := filepath.Join(fx.dir, "bin", "telemetry.py")
		mustMkdirAll(t, filepath.Dir(scriptPath))
		if err := os.WriteFile(scriptPath, []byte("#!"+sh+"\nexit 7\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
			t.Fatalf("Up must exit 0: %v", err)
		}
		want := "agents: the telemetry daemon did not start (exit 7): bin/telemetry.py --daemon starts it\n"
		if errBuf.String() != want {
			t.Fatalf("stderr = %q, want %q", errBuf.String(), want)
		}
	})

	t.Run("hanging child-spawning script killed at 30s on fake clock", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")

		fifoPath := filepath.Join(fx.dir, "child.fifo")
		if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
			t.Fatalf("Mkfifo: %v", err)
		}
		scriptPath := filepath.Join(fx.dir, "bin", "telemetry.py")
		mustMkdirAll(t, filepath.Dir(scriptPath))
		// Spawn a background child in the same process group, send its PID over the FIFO, then wait forever.
		body := "#!" + sh + "\n" +
			"sleep 300 &\n" +
			"child=$!\n" +
			"printf '%s\\n' \"$child\" > '" + fifoPath + "'\n" +
			"wait\n"
		if err := os.WriteFile(scriptPath, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}

		clk := clocktest.New(time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC))
		var out, errBuf bytes.Buffer
		opts := fx.opts(&out, &errBuf)
		opts.Now = clk.Now
		opts.After = clk.After

		// Open FIFO reader goroutine so the script never blocks on open.
		pidCh := make(chan int, 1)
		go func() {
			f, err := os.Open(fifoPath)
			if err != nil {
				return
			}
			defer f.Close()
			sc := bufio.NewScanner(f)
			if sc.Scan() {
				if pid, err := strconv.Atoi(strings.TrimSpace(sc.Text())); err == nil {
					pidCh <- pid
				}
			}
		}()

		done := make(chan error, 1)
		go func() { done <- Up(context.Background(), opts, false) }()

		var childPID int
		select {
		case childPID = <-pidCh:
		case <-time.After(10 * time.Second): // clock-bound
			t.Fatal("timed out waiting for hanging script to spawn child")
		}

		clk.BlockUntil(1)
		clk.Advance(30 * time.Second) // clock-bound

		if err := <-done; err != nil {
			t.Fatalf("Up must exit 0 after daemon timeout: %v", err)
		}
		want := "agents: the telemetry daemon did not start (no answer in 30 s): bin/telemetry.py --daemon starts it\n"
		if errBuf.String() != want {
			t.Fatalf("stderr = %q, want %q", errBuf.String(), want)
		}

		// Confirm child process group was killed (ESRCH).
		deadline := time.After(5 * time.Second) // clock-bound
		for {
			err := syscall.Kill(childPID, 0)
			if errors.Is(err, syscall.ESRCH) {
				break
			}
			select {
			case <-deadline:
				_ = syscall.Kill(childPID, syscall.SIGKILL)
				t.Fatalf("child pid %d still alive after process-group SIGKILL (err=%v)", childPID, err)
			case <-time.After(10 * time.Millisecond):
			}
		}
	})
}
