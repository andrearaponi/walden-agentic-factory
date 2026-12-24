package agents

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func writeSentinelFactoryBinary(t *testing.T, factoryDir, sh string) string {
	t.Helper()
	marker := filepath.Join(factoryDir, "telemetry-invoked.log")
	binPath := filepath.Join(factoryDir, "bin", "factory")
	mustMkdirAll(t, filepath.Dir(binPath))
	body := "#!" + sh + "\nprintf '%s\\n' \"$*\" >> '" + marker + "'\nexit 99\n"
	if err := os.WriteFile(binPath, []byte(body), 0o755); err != nil {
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

func validateSpoolWithGo(t *testing.T, factoryDir string, exportOnce bool) (logs []string) {
	t.Helper()
	spoolPath := filepath.Join(factoryDir, "state", "telemetry", "events.jsonl")
	data, err := os.ReadFile(spoolPath)
	if err != nil {
		t.Fatalf("read spool %s: %v", spoolPath, err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	parsed := 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if _, ok := telemetry.ParseLine([]byte(line)); !ok {
			t.Fatalf("telemetry.ParseLine rejected line %d: %q", i+1, line)
		}
		parsed++
	}
	if parsed == 0 {
		t.Fatalf("empty spool at %s", spoolPath)
	}
	if !exportOnce {
		return nil
	}

	col := telemetrytest.NewCollector(t)
	env := map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":    col.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION": "none",
		"OTEL_SDK_DISABLED":              "",
		"FACTORY_OTEL_CAPTURE":           "full",
	}
	err = telemetry.ExportPass(context.Background(), factoryDir, false, telemetry.Options{
		LookupEnv: func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		},
		Sources: []telemetry.Source{},
	})
	if err != nil {
		t.Fatalf("telemetry.ExportPass failed: %v", err)
	}
	for _, req := range col.Requests() {
		if req.Path == "/v1/logs" {
			logs = append(logs, string(req.RawBody))
		}
	}
	return logs
}

func isServeLockHeld(stateDir string) bool {
	f, err := os.OpenFile(filepath.Join(stateDir, "serve.lock"), os.O_RDONLY, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		return false
	}
	return errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)
}

func isolateServeEnv(t *testing.T, fakeHerdrDir string) {
	t.Helper()
	scratch := t.TempDir()
	home := filepath.Join(scratch, "home")
	claude := filepath.Join(scratch, "claude")
	xdg := filepath.Join(scratch, "xdg")
	lockDir := filepath.Join(scratch, "locks")
	for _, d := range []string{home, claude, xdg, lockDir} {
		mustMkdirAll(t, d)
	}
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("XDG_STATE_HOME", xdg)
	t.Setenv("LOCK_DIR", lockDir)
	t.Setenv("HERDR_PANE_ID", "")
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	t.Setenv("no_proxy", "127.0.0.1,localhost")
	t.Setenv("PATH", fakeHerdrDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestAgents_R6_AC1_DisabledTelemetryNoStateWithServe(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}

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
			// Only inert agent executables; no telemetry program can be found.
			bin := t.TempDir()
			for _, name := range []string{"pi", "claude"} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 97\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin)
			if tc.envFile != "" {
				fx.writeEnv(t, tc.envFile)
			}
			if tc.setEP {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tc.epVal)
			} else {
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

			marker := filepath.Join(fx.dir, "serve-invoked.log")
			binPath := filepath.Join(fx.dir, "bin", "factory")
			mustMkdirAll(t, filepath.Dir(binPath))
			body := "#!" + sh + "\nprintf '%s\\n' \"$*\" >> '" + marker + "'\nprintf 'serve: started (pid 1111)\\n'\n"
			if err := os.WriteFile(binPath, []byte(body), 0o755); err != nil {
				t.Fatal(err)
			}

			fx.writeTeam(t,
				"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
					"#off t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")

			var upOut, upErr bytes.Buffer
			if err := Up(context.Background(), fx.opts(&upOut, &upErr), false); err != nil {
				t.Fatalf("Up: %v", err)
			}
			if upErr.Len() != 0 {
				t.Fatalf("unexpected Up stderr: %q", upErr.String())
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
			data, err := os.ReadFile(marker)
			if err != nil {
				t.Fatalf("expected bin/factory serve --detach to be invoked: %v", err)
			}
			absDir, _ := filepath.Abs(fx.dir)
			want := "serve --detach --factory " + absDir + "\n"
			if string(data) != want {
				t.Fatalf("invocations = %q, want %q", string(data), want)
			}
		})
	}

	t.Run("real_binary_serve_disabled", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		t.Setenv("OTEL_SDK_DISABLED", "")
		rt := herdrtest.Install(t)
		rt.Seed(t)
		fakeHerdr := rt.Bin
		isolateServeEnv(t, fakeHerdr)

		binPath := filepath.Join(fx.dir, "bin", "factory")
		mustMkdirAll(t, filepath.Dir(binPath))
		build := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build cmd/factory: %v\n%s", err, out)
		}
		t.Cleanup(func() {
			stop := exec.Command(binPath, "serve", "--stop", "--factory", fx.dir)
			_, _ = stop.CombinedOutput()
		})

		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		var out, errBuf bytes.Buffer
		if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
			t.Fatalf("Up: %v (stderr=%s)", err, errBuf.String())
		}
		if errBuf.Len() != 0 {
			t.Fatalf("unexpected stderr: %q", errBuf.String())
		}
		if !strings.Contains(out.String(), "serve: started (pid ") {
			t.Fatalf("expected serve: started line on stdout, got:\n%s", out.String())
		}
		if !isServeLockHeld(filepath.Join(fx.dir, "state")) {
			t.Fatal("state/serve.lock not held after real binary Up")
		}
		if _, err := os.Stat(filepath.Join(fx.dir, "state", "telemetry")); err == nil {
			t.Fatal("disabled telemetry must not create state/telemetry/ with real serve")
		}
	})
}

// Rendering a lifecycle diagnostic itself never needs the agent CLI, hc or
// a telemetry executable. Live preflight has its own inert executables.
func TestAgents_R6_AC2_LocalEmissionWithEmptyPath(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("PATH", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	emitLifecycle(fx.dir, Options{}, "start", "INFO", "t-spec", &Row{Role: "spec", Kind: "pi"}, "t2")
	records := readSpoolLines(t, fx.dir)
	if len(records) != 1 || records[0]["attrs"].(map[string]any)["agent.pane"] != "t2" {
		t.Fatalf("local lifecycle: %+v", records)
	}
	validateSpoolWithGo(t, fx.dir, false)
}

func TestAgents_R6_AC2_StartLifecycleSpoolRecords(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	// Only inert agent executables; no telemetry program can be found.
	bin := t.TempDir()
	for _, name := range []string{"pi", "claude"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 97\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)

	var httpHits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
	marker := writeSentinelFactoryBinary(t, fx.dir, sh)

	clk := clocktest.New(time.Date(2026, 12, 10, 15, 30, 0, 123456000, time.UTC))
	fx.writeTeam(t,
		"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
			"t-spec\tspec\tclaude\tall\t--append-system-prompt-file {role_file}\n"+
			"#off t-impl\timplementer\tpi\tall\t--append-system-prompt {role_file}\n")

	opts := fx.opts(&bytes.Buffer{}, &bytes.Buffer{})
	opts.Now = clk.Now
	opts.After = clk.After
	opts.StartServe = func(ctx context.Context, factoryDir string) (string, string) {
		return "serve: started (pid 99999)\n", ""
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
		t.Fatalf("expected 0 bin/factory telemetry calls, got: %s", string(data))
	}

	reg := registered(t, fx.dir)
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
			attrs["agent.pane"] != reg.Members[want.name].Address {
			t.Errorf("rec[%d] attrs = %+v, want %+v pane=%s", i, attrs, want, reg.Members[want.name].Address)
		}
	}

	// Validate via internal/telemetry.ParseLine AND ExportPass.
	exportedLogs := validateSpoolWithGo(t, fx.dir, true)
	if len(exportedLogs) == 0 || !strings.Contains(strings.Join(exportedLogs, "\n"), "agent.lifecycle") {
		t.Fatalf("telemetry.ExportPass did not export agent.lifecycle logs: %v", exportedLogs)
	}
}

func TestAgents_R6_AC3_StartFailedSpoolRecord(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")

	clk := clocktest.New(time.Date(2026, 12, 10, 15, 31, 0, 0, time.UTC))
	fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
	fx.fake.InitialStatus = "blocked"

	opts := fx.opts(&bytes.Buffer{}, &bytes.Buffer{})
	opts.Now = clk.Now
	opts.After = clk.After

	if err := Up(context.Background(), opts, false); err == nil {
		t.Fatal("expected Up failure")
	}
	reg := registered(t, fx.dir)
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
		attrs["agent.pane"] != reg.Members["t-spec"].Address {
		t.Fatalf("attrs unexpected: %+v", attrs)
	}
	if _, hasItemID := attrs["factory.item.id"]; hasItemID {
		t.Fatalf("must omit factory.item.id: %+v", attrs)
	}
	validateSpoolWithGo(t, fx.dir, false)
}

func TestAgents_R6_AC4_RemoveLifecycleSpoolRecord(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")

	clk := clocktest.New(time.Date(2026, 12, 10, 15, 32, 0, 500000000, time.UTC))
	fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
	fx.fake = herdrtest.RegisterTeam(t, fx.dir, map[string]string{"t-spec": "t7"}).Core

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
		attrs["agent.pane"] != "t7" {
		t.Fatalf("attrs unexpected: %+v", attrs)
	}
	for _, forbidden := range []string{"agent.role", "agent.kind", "factory.item.id"} {
		if _, exists := attrs[forbidden]; exists {
			t.Errorf("remove record must omit %s: %+v", forbidden, attrs)
		}
	}
	validateSpoolWithGo(t, fx.dir, false)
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
	fx.fake.Set(herdr.Terminal{Address: "t1", Name: "t-orch", State: "live", Status: "working"})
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

func TestAgents_R6_AC7_UpStartsServeBothModes(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		endpoint string
		stubOut  string
	}{
		{"disabled_started", "", "serve: started (pid 4242)"},
		{"disabled_already_running", "", "serve: already running (pid 4242)"},
		{"enabled_started", "http://127.0.0.1:1", "serve: started (pid 4242)"},
		{"enabled_already_running", "http://127.0.0.1:1", "serve: already running (pid 4242)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newTestFixture(t)
			t.Setenv("HERDR_ENV", "1")
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tc.endpoint)
			t.Setenv("OTEL_SDK_DISABLED", "")
			fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")

			envCheckFile := filepath.Join(fx.dir, "serve-env.txt")
			binPath := filepath.Join(fx.dir, "bin", "factory")
			mustMkdirAll(t, filepath.Dir(binPath))
			body := "#!" + sh + "\n" +
				"printf 'args=%s HC_SESSION=%s\\n' \"$*\" \"$HC_SESSION\" > '" + envCheckFile + "'\n" +
				"printf '" + tc.stubOut + "\\n'\n"
			if err := os.WriteFile(binPath, []byte(body), 0o755); err != nil {
				t.Fatal(err)
			}

			var out, errBuf bytes.Buffer
			if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
				t.Fatalf("Up: %v", err)
			}
			if errBuf.Len() != 0 {
				t.Fatalf("unexpected stderr: %q", errBuf.String())
			}
			if !strings.HasSuffix(out.String(), tc.stubOut+"\n") {
				t.Fatalf("Up stdout missing serve output:\n%s", out.String())
			}
			envGot, err := os.ReadFile(envCheckFile)
			if err != nil {
				t.Fatalf("read serve env check: %v", err)
			}
			absDir, _ := filepath.Abs(fx.dir)
			wantEnv := fmt.Sprintf("args=serve --detach --factory %s HC_SESSION=%s\n", absDir, os.Getenv("HC_SESSION"))
			if string(envGot) != wantEnv {
				t.Fatalf("serve env = %q, want %q", string(envGot), wantEnv)
			}
		})
	}
}

func TestAgents_R6_AC7_RealBinaryGoServe(t *testing.T) {
	builtBin := filepath.Join(t.TempDir(), "factory")
	build := exec.Command("go", "build", "-o", builtBin, "../../cmd/factory")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/factory: %v\n%s", err, out)
	}
	binBytes, err := os.ReadFile(builtBin)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("telemetry_disabled", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		t.Setenv("OTEL_SDK_DISABLED", "")
		rt := herdrtest.Install(t)
		rt.Seed(t)
		fakeHerdr := rt.Bin
		isolateServeEnv(t, fakeHerdr)

		binPath := filepath.Join(fx.dir, "bin", "factory")
		mustMkdirAll(t, filepath.Dir(binPath))
		if err := os.WriteFile(binPath, binBytes, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			stop := exec.Command(binPath, "serve", "--stop", "--factory", fx.dir)
			_, _ = stop.CombinedOutput()
		})

		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		var out, errBuf bytes.Buffer
		if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
			t.Fatalf("Up: %v (stderr=%s)", err, errBuf.String())
		}
		if !strings.Contains(out.String(), "serve: started (pid ") {
			t.Fatalf("expected serve: started line on stdout, got:\nstdout=%s\nstderr=%s", out.String(), errBuf.String())
		}
		if !isServeLockHeld(filepath.Join(fx.dir, "state")) {
			t.Fatal("state/serve.lock not held in disabled mode")
		}
		if _, err := os.Stat(filepath.Join(fx.dir, "state", "telemetry")); err == nil {
			t.Fatal("state/telemetry/ must stay absent in disabled mode")
		}
	})

	t.Run("telemetry_enabled", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		rt := herdrtest.Install(t)
		rt.Seed(t)
		fakeHerdr := rt.Bin
		isolateServeEnv(t, fakeHerdr)

		col := telemetrytest.NewCollector(t)
		receivedLog := make(chan string, 4)
		col.SetOnRequest(func(req telemetrytest.RecordedRequest) {
			if req.Path == "/v1/logs" && strings.Contains(string(req.RawBody), "agent.lifecycle") {
				select {
				case receivedLog <- string(req.RawBody):
				default:
				}
			}
		})

		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
		t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
		t.Setenv("OTEL_SDK_DISABLED", "")
		t.Setenv("FACTORY_OTEL_CAPTURE", "full")
		telemetrytest.Yes(t, fx.dir, col.URL, "full")

		binPath := filepath.Join(fx.dir, "bin", "factory")
		mustMkdirAll(t, filepath.Dir(binPath))
		if err := os.WriteFile(binPath, binBytes, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			stop := exec.Command(binPath, "serve", "--stop", "--factory", fx.dir)
			_, _ = stop.CombinedOutput()
		})

		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		var out, errBuf bytes.Buffer
		if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
			t.Fatalf("Up: %v (stderr=%s)", err, errBuf.String())
		}
		if !strings.Contains(out.String(), "serve: started (pid ") {
			t.Fatalf("expected real serve started line on stdout, got:\nstdout=%s\nstderr=%s", out.String(), errBuf.String())
		}
		if !isServeLockHeld(filepath.Join(fx.dir, "state")) {
			t.Fatal("state/serve.lock not held in enabled mode")
		}

		select {
		case payload := <-receivedLog:
			if !strings.Contains(payload, "t-orch") {
				t.Fatalf("exported log missing agent name t-orch: %s", payload)
			}
		case <-time.After(15 * time.Second): // clock-bound
			t.Fatal("timed out waiting for real Go factory serve to export /v1/logs")
		}
	})
}

func TestAgents_R6_AC8_OnlyLiveUpStartsServe(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		endpoint string
	}{
		{"telemetry_disabled", ""},
		{"telemetry_enabled", "http://127.0.0.1:1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newTestFixture(t)
			t.Setenv("HERDR_ENV", "1")
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tc.endpoint)
			t.Setenv("OTEL_SDK_DISABLED", "")
			marker := writeSentinelFactoryBinary(t, fx.dir, sh)
			fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")

			// up --dry-run (R3.AC2), list, kinds, add --dry-run, live add, refused up, remove, failed up.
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

			// A failed launch never starts the service.
			fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
			fx.fake.InitialStatus = "blocked"
			if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err == nil {
				t.Fatal("expected failed Up")
			}

			if _, err := os.Stat(marker); err == nil {
				data, _ := os.ReadFile(marker)
				t.Fatalf("serve must not be invoked by non-Up or failed Up calls: %s", string(data))
			}
		})
	}
}

func TestAgents_R6_AC9_ServeFailureIsolationAndTimeoutKill(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}

	for _, mode := range []struct {
		name     string
		endpoint string
	}{
		{"telemetry_disabled", ""},
		{"telemetry_enabled", "http://127.0.0.1:1"},
	} {
		t.Run(mode.name, func(t *testing.T) {
			t.Run("missing bin/factory", func(t *testing.T) {
				fx := newTestFixture(t)
				t.Setenv("HERDR_ENV", "1")
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", mode.endpoint)
				t.Setenv("OTEL_SDK_DISABLED", "")
				fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")

				var out, errBuf bytes.Buffer
				if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
					t.Fatalf("Up must exit 0: %v", err)
				}
				want := "agents: factory serve did not start (no bin/factory): bin/factory serve --detach starts it\n"
				if errBuf.String() != want {
					t.Fatalf("stderr = %q, want %q", errBuf.String(), want)
				}
				if len(registered(t, fx.dir).Members) != 1 {
					t.Fatalf("team should still be started: %+v", registered(t, fx.dir).Members)
				}
			})

			t.Run("failing binary with stderr message", func(t *testing.T) {
				fx := newTestFixture(t)
				t.Setenv("HERDR_ENV", "1")
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", mode.endpoint)
				t.Setenv("OTEL_SDK_DISABLED", "")
				fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
				binPath := filepath.Join(fx.dir, "bin", "factory")
				mustMkdirAll(t, filepath.Dir(binPath))
				if err := os.WriteFile(binPath, []byte("#!"+sh+"\necho 'first line' >&2\necho '  bad   config  ' >&2\nexit 3\n"), 0o755); err != nil {
					t.Fatal(err)
				}

				var out, errBuf bytes.Buffer
				if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
					t.Fatalf("Up must exit 0: %v", err)
				}
				want := "agents: factory serve did not start (bad config): bin/factory serve --detach starts it\n"
				if errBuf.String() != want {
					t.Fatalf("stderr = %q, want %q", errBuf.String(), want)
				}
			})

			t.Run("failing binary with empty stderr", func(t *testing.T) {
				fx := newTestFixture(t)
				t.Setenv("HERDR_ENV", "1")
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", mode.endpoint)
				t.Setenv("OTEL_SDK_DISABLED", "")
				fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
				binPath := filepath.Join(fx.dir, "bin", "factory")
				mustMkdirAll(t, filepath.Dir(binPath))
				if err := os.WriteFile(binPath, []byte("#!"+sh+"\nexit 7\n"), 0o755); err != nil {
					t.Fatal(err)
				}

				var out, errBuf bytes.Buffer
				if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
					t.Fatalf("Up must exit 0: %v", err)
				}
				want := "agents: factory serve did not start (exit 7): bin/factory serve --detach starts it\n"
				if errBuf.String() != want {
					t.Fatalf("stderr = %q, want %q", errBuf.String(), want)
				}
			})

			t.Run("hanging child-spawning binary killed at 30s on fake clock", func(t *testing.T) {
				fx := newTestFixture(t)
				t.Setenv("HERDR_ENV", "1")
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", mode.endpoint)
				t.Setenv("OTEL_SDK_DISABLED", "")
				fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")

				fifoPath := filepath.Join(fx.dir, "child.fifo")
				if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
					t.Fatalf("Mkfifo: %v", err)
				}
				binPath := filepath.Join(fx.dir, "bin", "factory")
				mustMkdirAll(t, filepath.Dir(binPath))
				body := "#!" + sh + "\n" +
					"sleep 300 &\n" +
					"child=$!\n" +
					"printf '%s\\n' \"$child\" > '" + fifoPath + "'\n" +
					"wait\n"
				if err := os.WriteFile(binPath, []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}

				clk := clocktest.New(time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC))
				var out, errBuf bytes.Buffer
				opts := fx.opts(&out, &errBuf)
				opts.Now = clk.Now
				// Core startup already armed other timers. The child can report
				// its PID before osStartServe registers its own deadline.
				const serveLimit = 30 * time.Second // clock-bound
				armed := make(chan struct{})
				opts.After = func(d time.Duration) <-chan time.Time {
					timer := clk.After(d)
					if d == serveLimit {
						close(armed)
					}
					return timer
				}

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

				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second) // clock-bound
				defer cancel()
				done := make(chan error, 1)
				go func() { done <- Up(ctx, opts, false) }()

				var childPID int
				select {
				case childPID = <-pidCh:
				case <-ctx.Done():
					t.Fatal("timed out waiting for hanging binary to spawn child")
				}
				select {
				case <-armed:
				case <-ctx.Done():
					t.Fatalf("serve timeout not armed; timers: %v", clk.Asked())
				}
				clk.Advance(serveLimit)

				if err := <-done; err != nil {
					t.Fatalf("Up must exit 0 after serve timeout: %v", err)
				}
				want := "agents: factory serve did not start (no answer in 30 s): bin/factory serve --detach starts it\n"
				if errBuf.String() != want {
					t.Fatalf("stderr = %q, want %q", errBuf.String(), want)
				}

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
		})
	}
}
