package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func isolateDaemonCLIEnv(t *testing.T) {
	t.Helper()
	clearTelemetryEnv(t)
	for _, k := range []string{
		"HERDR_ENV",
		"FACTORY_LOW_DISK_GB",
		"FACTORY_CHECK_SECONDS",
		"FACTORY_LOCK_STALE_MIN",
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY",
		"http_proxy", "https_proxy", "all_proxy",
	} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	t.Setenv("NO_PROXY", "127.0.0.1")
}

func makeDaemonFactory(t *testing.T, lockDir string) string {
	t.Helper()
	isolateDaemonCLIEnv(t)
	root := t.TempDir()
	factory := filepath.Join(root, "factory")
	if err := os.MkdirAll(filepath.Join(factory, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	if lockDir == "" {
		lockDir = filepath.Join(root, "locks")
	}
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(factory, "team.tsv"), []byte("t-spec\tspec\tpi\nt-impl\timplementer\tpi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envText := fmt.Sprintf("ROUND=daemon-round\nLOCK_DIR=%s\n", lockDir)
	if err := os.WriteFile(filepath.Join(factory, "factory.env"), []byte(envText), 0o644); err != nil {
		t.Fatal(err)
	}
	eventsJSONL := strings.Join([]string{
		`{"seq":1,"at":"2026-12-04T09:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"daemon-round","version":"0.6.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-04T09:01:00.000Z","actor":"t-spec","type":"signal","item":null,"ref":null,"data":{"fact":"sig1","source":"s"},"text":""}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(factory, "board", "events.jsonl"), []byte(eventsJSONL), 0o644); err != nil {
		t.Fatal(err)
	}
	return factory
}

func snapshotDir(dir string) (string, bool) {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return "", false
	}
	var lines []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			lines = append(lines, "D:"+rel)
			return nil
		}
		raw, _ := os.ReadFile(p)
		lines = append(lines, fmt.Sprintf("F:%s:%d:%s", rel, len(raw), string(raw)))
		return nil
	})
	return strings.Join(lines, "\n"), true
}

func buildDaemonTestBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "factory")
	cmd := exec.Command("go", "build", "-o", bin, "../../cmd/factory")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/factory: %v\n%s", err, string(out))
	}
	return bin
}

func runBinCmd(t *testing.T, bin string, envExtra []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"NO_PROXY=127.0.0.1",
	}
	env = append(env, envExtra...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %v: %v", args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func waitUntil(t *testing.T, timeout time.Duration, check func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return true
		}
		<-time.After(15 * time.Millisecond)
	}
	return check()
}

func TestTelemetryDaemon_R1_AC1_DisabledLeavesStateUntouchedWithEnabledContrast(t *testing.T) {
	for _, tc := range []struct {
		name     string
		preExist bool
		disabled string
	}{
		{"unset_absent", false, ""},
		{"unset_preexist", true, ""},
		{"sdk_disabled_absent", false, "true"},
		{"sdk_disabled_preexist", true, "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			factory := makeDaemonFactory(t, "")
			col := telemetrytest.NewCollector(t)
			if tc.disabled == "true" {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
				t.Setenv("OTEL_SDK_DISABLED", "true")
			}
			stateDir := filepath.Join(factory, "state", "telemetry")
			if tc.preExist {
				if err := os.MkdirAll(stateDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(stateDir, "keep"), []byte("unchanged\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			beforeSnap, beforeExists := snapshotDir(stateDir)

			// Direct lifecycle calls
			if _, dis, err := lifecycle.RunSample(context.Background(), factory, lifecycle.LiveSampleOptions{}); err != nil || !dis {
				t.Fatalf("RunSample disabled = (%v, %v)", dis, err)
			}
			if out, err := lifecycle.StartDaemon(context.Background(), factory, lifecycle.StartOptions{}); err != nil || out != "" {
				t.Fatalf("StartDaemon disabled = (%q, %v)", out, err)
			}
			// CLI calls: sample, daemon, daemon --foreground
			for _, args := range [][]string{
				{"telemetry", "sample", "--factory", factory},
				{"telemetry", "daemon", "--factory", factory},
				{"telemetry", "daemon", "--foreground", "--factory", factory},
			} {
				code, stdout, stderr := runCLI(args, "", nil, time.UTC, nil)
				if code != 0 || stdout != "" {
					t.Fatalf("disabled %v -> code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
				}
			}

			afterSnap, afterExists := snapshotDir(stateDir)
			if beforeExists != afterExists || beforeSnap != afterSnap {
				t.Fatalf("state/telemetry/ modified while disabled:\nbefore=%q\nafter=%q", beforeSnap, afterSnap)
			}
			if len(col.Requests()) != 0 {
				t.Fatalf("disabled sent %d collector requests, want 0", len(col.Requests()))
			}
		})
	}

	// Enabled contrast: same factory writes state/telemetry/ when endpoint is set.
	factory := makeDaemonFactory(t, "")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
	code, stdout, stderr := runCLI([]string{"telemetry", "sample", "--factory", factory}, "", nil, time.UTC, nil)
	if code != 0 || !strings.Contains(stdout, "telemetry: sample taken") {
		t.Fatalf("enabled contrast sample failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(factory, "state", "telemetry", "events.jsonl")); err != nil {
		t.Fatalf("enabled contrast did not create state/telemetry/events.jsonl: %v", err)
	}
}

func TestTelemetryDaemon_R1_AC4_DisabledExitsZeroEmptyStdout(t *testing.T) {
	for _, sdkDisabled := range []string{"", "true"} {
		t.Run("sdk_disabled_"+sdkDisabled, func(t *testing.T) {
			factory := makeDaemonFactory(t, "")
			col := telemetrytest.NewCollector(t)
			if sdkDisabled == "true" {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
				t.Setenv("OTEL_SDK_DISABLED", "true")
			}
			for _, args := range [][]string{
				{"telemetry", "sample", "--factory", factory},
				{"telemetry", "daemon", "--factory", factory},
				{"telemetry", "daemon", "--foreground", "--factory", factory},
			} {
				code, stdout, stderr := runCLI(args, "", nil, time.UTC, nil)
				if code != 0 || stdout != "" {
					t.Fatalf("disabled %v -> code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
				}
			}
		})
	}
}

func TestTelemetryDaemon_R2_AC2_StandaloneSampleZeroHTTPThenExportDelivers(t *testing.T) {
	factory := makeDaemonFactory(t, "")
	col := telemetrytest.NewCollector(t)
	telemetrytest.Yes(t, factory, col.URL, "metadata")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")

	code, stdout, stderr := runCLI([]string{"telemetry", "sample", "--factory", factory}, "", nil, time.UTC, nil)
	if code != 0 {
		t.Fatalf("telemetry sample exit=%d stderr=%q", code, stderr)
	}
	if !regexp.MustCompile(`^telemetry: sample taken \(\d+ records\)\n$`).MatchString(stdout) {
		t.Fatalf("unexpected sample stdout: %q", stdout)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("standalone sample sent %d HTTP requests, want 0", len(col.Requests()))
	}
	spoolRaw, err := os.ReadFile(filepath.Join(factory, "state", "telemetry", "events.jsonl"))
	if err != nil || len(spoolRaw) == 0 {
		t.Fatalf("sample did not write events.jsonl: err=%v", err)
	}

	// Subsequent export delivers the live records to collector.
	code, _, stderr = runCLI([]string{"telemetry", "export", "--factory", factory}, "", nil, time.UTC, nil)
	if code != 0 {
		t.Fatalf("telemetry export exit=%d stderr=%q", code, stderr)
	}
	foundDisk := false
	for _, m := range col.Metrics() {
		if m["name"] == "factory.disk.free_gb" {
			foundDisk = true
		}
	}
	if !foundDisk {
		t.Fatalf("export after standalone sample did not deliver live metrics")
	}
}

func TestTelemetryDaemon_R2_AC5_InvalidSampleIntervalExits2(t *testing.T) {
	factory := makeDaemonFactory(t, "")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

	for _, args := range [][]string{
		{"telemetry", "export", "--sample-interval", "1", "--factory", factory},
		{"telemetry", "sample", "--sample-interval", "1", "--factory", factory},
		{"telemetry", "daemon", "--sample-interval", "0", "--factory", factory},
		{"telemetry", "daemon", "--sample-interval", "-1", "--factory", factory},
		{"telemetry", "daemon", "--sample-interval", "nan", "--factory", factory},
		{"telemetry", "daemon", "--sample-interval", "inf", "--factory", factory},
	} {
		code, _, stderr := runCLI(args, "", nil, time.UTC, nil)
		if code != 2 || !strings.Contains(stderr, "usage:") {
			t.Fatalf("args %v -> code=%d stderr=%q, want 2 + usage", args, code, stderr)
		}
	}
	if telemetry.ProbeDaemon(filepath.Join(factory, "state", "telemetry")) {
		t.Fatalf("invalid flags must not start a daemon")
	}
}

func TestTelemetryDaemon_R2_AC8_SampleFailureExits1SingleLineNoStackTrace(t *testing.T) {
	// 1. Invalid FACTORY_LOW_DISK_GB
	t.Run("invalid_low_disk", func(t *testing.T) {
		factory := makeDaemonFactory(t, "")
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
		t.Setenv("FACTORY_LOW_DISK_GB", "abc")
		code, stdout, stderr := runCLI([]string{"telemetry", "sample", "--factory", factory}, "", nil, time.UTC, nil)
		checkSampleFailure(t, code, stdout, stderr)
	})

	// 2. Missing team.tsv
	t.Run("missing_team", func(t *testing.T) {
		factory := makeDaemonFactory(t, "")
		_ = os.Remove(filepath.Join(factory, "team.tsv"))
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
		code, stdout, stderr := runCLI([]string{"telemetry", "sample", "--factory", factory}, "", nil, time.UTC, nil)
		checkSampleFailure(t, code, stdout, stderr)
	})

	// 3. Hanging status.Read timed out at 60s via cli.Main without firing queryHerdr's 10s timer (finding 0.11).
	t.Run("hanging_60s_timeout", func(t *testing.T) {
		factory := makeDaemonFactory(t, "")
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
		t.Setenv("HERDR_ENV", "1")
		fh := herdrtest.NewCore("one")
		fh.Before = func(ctx context.Context, _ herdrtest.Request) error { <-ctx.Done(); return ctx.Err() }

		var stdout, stderr bytes.Buffer
		env := cli.Env{
			Args:   []string{"telemetry", "sample", "--factory", factory},
			Stdout: &stdout,
			Stderr: &stderr,
			Stdin:  strings.NewReader(""),
			Herdr:  fh,
			Zone:   time.UTC,
			After: func(d time.Duration) <-chan time.Time {
				ch := make(chan time.Time, 1)
				if d >= 60*time.Second { // clock-bound
					ch <- time.Now()
				}
				return ch
			},
		}
		code := cli.Main(env)
		checkSampleFailure(t, code, stdout.String(), stderr.String())
	})
}

func checkSampleFailure(t *testing.T, code int, stdout, stderr string) {
	t.Helper()
	if code != 1 {
		t.Fatalf("exit=%d, want 1 (stdout=%q stderr=%q)", code, stdout, stderr)
	}
	if stdout != "" {
		t.Fatalf("expected empty stdout on failure, got %q", stdout)
	}
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "factory status") || strings.Contains(stderr, "goroutine") {
		t.Fatalf("stderr must be 1 line naming factory status without stack trace, got %q", stderr)
	}
}

func TestTelemetryDaemon_R20_AC1_DisabledDaemonStartNoOp(t *testing.T) {
	for _, sdkDisabled := range []string{"", "true"} {
		t.Run("sdk_disabled_"+sdkDisabled, func(t *testing.T) {
			factory := makeDaemonFactory(t, "")
			col := telemetrytest.NewCollector(t)
			if sdkDisabled == "true" {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
				t.Setenv("OTEL_SDK_DISABLED", "true")
			}
			for _, args := range [][]string{
				{"telemetry", "daemon", "--factory", factory},
				{"telemetry", "daemon", "--foreground", "--factory", factory},
			} {
				code, stdout, stderr := runCLI(args, "", nil, time.UTC, nil)
				if code != 0 || stdout != "" {
					t.Fatalf("%v -> code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
				}
			}
			if _, err := os.Stat(filepath.Join(factory, "state", "telemetry")); !os.IsNotExist(err) {
				t.Fatalf("disabled daemon created state/telemetry/")
			}
		})
	}
}

func TestTelemetryDaemon_R20_AC2_RealDaemonStartLockPIDAndAppendedEvents(t *testing.T) {
	bin := buildDaemonTestBinary(t)

	// Subtest 1 (Finding 1.4): --interval 0.05 with long --sample-interval 60 proves --interval is forwarded
	// (if --interval were hardcoded to 60, appended event would never arrive within 3s!).
	t.Run("interval_forwarded", func(t *testing.T) {
		factory := makeDaemonFactory(t, "")
		telemetrytest.NewChildren(bin, factory, "").Register(t)
		col := telemetrytest.NewCollector(t)
		telemetrytest.Yes(t, factory, col.URL, "metadata")
		env := []string{
			"OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL,
			"OTEL_EXPORTER_OTLP_COMPRESSION=none",
		}
		code, stdout, stderr := runBinCmd(t, bin, env, "telemetry", "daemon", "--interval", "0.05", "--sample-interval", "60", "--factory", factory)
		if code != 0 {
			t.Fatalf("daemon start exit=%d stderr=%q", code, stderr)
		}
		t.Cleanup(func() {
			_, _, _ = runBinCmd(t, bin, env, "telemetry", "stop", "--factory", factory)
		})
		m := regexp.MustCompile(`^telemetry: daemon started \(pid (\d+)\)\n$`).FindStringSubmatch(stdout)
		if m == nil {
			t.Fatalf("unexpected start stdout: %q", stdout)
		}
		pid, _ := strconv.Atoi(m[1])
		stateDir := filepath.Join(factory, "state", "telemetry")
		if !telemetry.ProbeDaemon(stateDir) || telemetry.ReadPID(stateDir) != pid {
			t.Fatalf("daemon.lock held=%v pid=%d want %d", telemetry.ProbeDaemon(stateDir), telemetry.ReadPID(stateDir), pid)
		}
		// Wait for initial seq 2 export first, then append seq 3 and verify fast delivery via --interval 0.05.
		if !waitUntil(t, 3*time.Second, func() bool { // clock-bound
			return len(col.Logs()) >= 1
		}) {
			t.Fatal("initial signal never exported")
		}
		newLine := `{"seq":3,"at":"2026-12-04T09:02:00.000Z","actor":"t-impl","type":"signal","item":null,"ref":null,"data":{"fact":"from-daemon","source":"s2"},"text":""}` + "\n"
		f, err := os.OpenFile(filepath.Join(factory, "board", "events.jsonl"), os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.WriteString(newLine)
		_ = f.Close()
		if !waitUntil(t, 3*time.Second, func() bool { // clock-bound
			sigs := 0
			for _, lg := range col.Logs() {
				if am := telemetrytest.AttrMap(lg["attributes"]); am["event.name"]["stringValue"] == "retro.signal" {
					sigs++
				}
			}
			return sigs >= 2
		}) {
			t.Fatalf("appended signal did not arrive promptly via --interval 0.05 (logs=%d)", len(col.Logs()))
		}
	})

	// Subtest 2: --sample-interval 0.2 proves --sample-interval forwarding via >= 2 live samples.
	t.Run("sample_interval_forwarded", func(t *testing.T) {
		factory := makeDaemonFactory(t, "")
		telemetrytest.NewChildren(bin, factory, "").Register(t)
		col := telemetrytest.NewCollector(t)
		telemetrytest.Yes(t, factory, col.URL, "metadata")
		env := []string{
			"OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL,
			"OTEL_EXPORTER_OTLP_COMPRESSION=none",
		}
		code, _, stderr := runBinCmd(t, bin, env, "telemetry", "daemon", "--interval", "0.05", "--sample-interval", "0.2", "--factory", factory)
		if code != 0 {
			t.Fatalf("daemon start exit=%d stderr=%q", code, stderr)
		}
		t.Cleanup(func() {
			_, _, _ = runBinCmd(t, bin, env, "telemetry", "stop", "--factory", factory)
		})
		if !waitUntil(t, 3*time.Second, func() bool { // clock-bound
			diskPts := 0
			for _, mm := range col.Metrics() {
				if mm["name"] == "factory.disk.free_gb" {
					diskPts++
				}
			}
			return diskPts >= 2
		}) {
			t.Fatalf("repeated live samples did not arrive via --sample-interval 0.2")
		}
	})
}

func TestTelemetryDaemon_R20_AC3_SingleInstanceAndConcurrentStartRace(t *testing.T) {
	bin := buildDaemonTestBinary(t)
	factory := makeDaemonFactory(t, "")
	col := telemetrytest.NewCollector(t)
	telemetrytest.Yes(t, factory, col.URL, "metadata")
	env := []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION=none",
	}
	t.Cleanup(func() {
		_, _, _ = runBinCmd(t, bin, env, "telemetry", "stop", "--factory", factory)
	})

	// Launch two starts concurrently to exercise the lock race (ErrDaemonAlreadyRunning -> exit 0 in --foreground).
	var wg sync.WaitGroup
	wg.Add(2)
	outs := make([]string, 2)
	codes := make([]int, 2)
	errs := make([]string, 2)
	for i := 0; i < 2; i++ {
		go func(idx int) {
			defer wg.Done()
			codes[idx], outs[idx], errs[idx] = runBinCmd(t, bin, env, "telemetry", "daemon", "--interval", "0.1", "--factory", factory)
		}(i)
	}
	wg.Wait()
	for i := 0; i < 2; i++ {
		if codes[i] != 0 {
			t.Fatalf("concurrent start[%d] exit=%d stdout=%q stderr=%q", i, codes[i], outs[i], errs[i])
		}
	}

	stateDir := filepath.Join(factory, "state", "telemetry")
	pid := telemetry.ReadPID(stateDir)
	if pid <= 0 || !telemetry.ProbeDaemon(stateDir) {
		t.Fatalf("expected running daemon after concurrent start")
	}

	// Subsequent start reports the running daemon PID and exits 0.
	code, stdout, stderr := runBinCmd(t, bin, env, "telemetry", "daemon", "--factory", factory)
	want := fmt.Sprintf("telemetry: a daemon runs (pid %d)\n", pid)
	if code != 0 || stdout != want {
		t.Fatalf("second start code=%d stdout=%q stderr=%q, want %q", code, stdout, stderr, want)
	}

	// Finding 1.4: held daemon.lock with missing/unreadable daemon.pid prints "pid unknown".
	fUnk := makeDaemonFactory(t, "")
	telemetrytest.Yes(t, fUnk, col.URL, "metadata")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	unkState := filepath.Join(fUnk, "state", "telemetry")
	lk, err := lifecycle.TryLockDaemon(unkState, true)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lk.Close() }()
	codeU, stdoutU, stderrU := runCLI([]string{"telemetry", "daemon", "--factory", fUnk}, "", nil, time.UTC, nil)
	if codeU != 0 || stdoutU != "telemetry: a daemon runs (pid unknown)\n" {
		t.Fatalf("unknown pid start -> code=%d stdout=%q stderr=%q", codeU, stdoutU, stderrU)
	}
}

func TestTelemetryDaemon_R20_AC4_StalePIDOverwritten(t *testing.T) {
	bin := buildDaemonTestBinary(t)
	factory := makeDaemonFactory(t, "")
	telemetrytest.NewChildren(bin, factory, "").Register(t)
	col := telemetrytest.NewCollector(t)
	telemetrytest.Yes(t, factory, col.URL, "metadata")
	env := []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION=none",
	}
	stateDir := filepath.Join(factory, "state", "telemetry")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "daemon.pid"), []byte("999999\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runBinCmd(t, bin, env, "telemetry", "daemon", "--interval", "0.1", "--factory", factory)
	if code != 0 {
		t.Fatalf("daemon start with stale pid exit=%d stderr=%q", code, stderr)
	}
	t.Cleanup(func() {
		_, _, _ = runBinCmd(t, bin, env, "telemetry", "stop", "--factory", factory)
	})

	newPID := telemetry.ReadPID(stateDir)
	if newPID <= 0 || newPID == 999999 {
		t.Fatalf("stale pid not overwritten: got %d (stdout=%q)", newPID, stdout)
	}
}

// Helper test invoked as a subprocess by TestTelemetryDaemon_R20_AC6_RealProcessStopAndLock
// to hold daemon.lock while ignoring SIGTERM so SIGKILL escalation is proven portably.
func TestTelemetryDaemon_HelperIgnoreTerm(t *testing.T) {
	if os.Getenv("TEST_DAEMON_IGNORE_TERM") != "1" {
		return
	}
	stateDir := os.Getenv("TEST_DAEMON_STATE_DIR")
	readyFile := os.Getenv("TEST_DAEMON_READY_FILE")
	sigCh := make(chan os.Signal, 4)
	signal.Notify(sigCh, syscall.SIGTERM)

	lk, err := lifecycle.TryLockDaemon(stateDir, true)
	if err != nil {
		os.Exit(2)
	}
	defer func() { _ = lk.Close() }()
	if err := lifecycle.WritePID(stateDir, os.Getpid()); err != nil {
		os.Exit(3)
	}
	_ = os.WriteFile(readyFile, []byte("ready\n"), 0o644)
	// Ignore SIGTERM forever until SIGKILL arrives (bounded safety timeout).
	for {
		select {
		case <-sigCh:
		case <-time.After(30 * time.Second): // clock-bound
			return
		}
	}
}

func TestTelemetryDaemon_R20_AC6_RealProcessStopAndLock(t *testing.T) {
	// Subtest 1: real compiled binary blocked mid-export on Collector.SetBlock(started, release).
	// Real `factory telemetry stop` sends SIGTERM, waits while release is open, then after release closes,
	// in-flight export finishes advancing lifecycle.json/cursors.json, zero final roots emitted, lock released, pid removed.
	t.Run("sigterm_finishes_inflight_no_final_roots", func(t *testing.T) {
		bin := buildDaemonTestBinary(t)
		factory := makeDaemonFactory(t, "")
		telemetrytest.NewChildren(bin, factory, "").Register(t)
		col := telemetrytest.NewCollector(t)
		telemetrytest.Yes(t, factory, col.URL, "metadata")
		started := make(chan struct{}, 1)
		release := make(chan struct{})
		col.SetBlock(started, release)

		env := []string{
			"OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL,
			"OTEL_EXPORTER_OTLP_COMPRESSION=none",
			"OTEL_EXPORTER_OTLP_TIMEOUT=5000",
		}
		code, stdout, stderr := runBinCmd(t, bin, env, "telemetry", "daemon", "--interval", "0.05", "--sample-interval", "60", "--factory", factory)
		if code != 0 {
			t.Fatalf("daemon start exit=%d stderr=%q", code, stderr)
		}
		m := regexp.MustCompile(`pid (\d+)`).FindStringSubmatch(stdout)
		if m == nil {
			t.Fatalf("bad start stdout: %q", stdout)
		}
		pidStr := m[1]
		t.Cleanup(func() {
			select {
			case <-release:
			default:
				close(release)
			}
			_, _, _ = runBinCmd(t, bin, env, "telemetry", "stop", "--factory", factory)
		})

		// Wait until daemon is blocked mid-HTTP-POST inside ExportPass.
		select {
		case <-started:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("daemon never reached blocked collector request")
		}

		type stopRes struct {
			code   int
			stdout string
			stderr string
		}
		stopDone := make(chan stopRes, 1)
		go func() {
			c, o, e := runBinCmd(t, bin, env, "telemetry", "stop", "--factory", factory)
			stopDone <- stopRes{code: c, stdout: o, stderr: e}
		}()

		// While release is open, telemetry stop MUST NOT return early (proving SIGTERM waits for in-flight pass).
		select {
		case res := <-stopDone:
			t.Fatalf("telemetry stop returned early while collector was still blocked: %+v", res)
		case <-time.After(150 * time.Millisecond): // clock-bound
		}

		// Unblock collector: daemon finishes the in-flight pass cleanly, does NOT run --final roots, and exits.
		close(release)
		var res stopRes
		select {
		case res = <-stopDone:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("telemetry stop did not return after collector unblocked")
		}
		wantOut := fmt.Sprintf("telemetry: daemon stopped (pid %s)\n", pidStr)
		if res.code != 0 || res.stdout != wantOut {
			t.Fatalf("stop = %+v, want exit 0 + %q", res, wantOut)
		}

		stateDir := filepath.Join(factory, "state", "telemetry")
		if telemetry.ProbeDaemon(stateDir) {
			t.Fatalf("daemon.lock still held after stop")
		}
		if _, err := os.Stat(filepath.Join(stateDir, "daemon.pid")); !os.IsNotExist(err) {
			t.Fatalf("daemon.pid still present after stop")
		}

		// Verify in-flight pass completed and persisted lifecycle.json LastSeq == 2 and cursors.json!
		st, err := lifecycle.LoadLifecycle(stateDir, false)
		if err != nil || st.LastSeq != 2 {
			t.Fatalf("expected lifecycle.json LastSeq=2 after graceful stop, got %+v err=%v", st, err)
		}
		if _, err := os.Stat(filepath.Join(stateDir, "cursors.json")); err != nil {
			t.Fatalf("expected cursors.json persisted after graceful stop: %v", err)
		}

		// Verify ZERO premature final roots (factory.round / factory.item).
		for _, sp := range col.Spans() {
			if sp["name"] == "factory.round" || sp["name"] == "factory.item" {
				t.Fatalf("plain stop emitted premature final root span %v", sp["name"])
			}
		}
	})

	// Subtest 2: SIGTERM-ignoring holder escalated to SIGKILL using fast injectable Grace/KillGrace + Timeout=50ms.
	t.Run("sigkill_escalation_fast", func(t *testing.T) {
		factory := makeDaemonFactory(t, "")
		stateDir := filepath.Join(factory, "state", "telemetry")
		readyFile := filepath.Join(t.TempDir(), "ready")

		cmd := exec.Command(os.Args[0], "-test.run=^TestTelemetryDaemon_HelperIgnoreTerm$")
		cmd.Env = append(os.Environ(),
			"TEST_DAEMON_IGNORE_TERM=1",
			"TEST_DAEMON_STATE_DIR="+stateDir,
			"TEST_DAEMON_READY_FILE="+readyFile,
		)
		if err := cmd.Start(); err != nil {
			t.Fatalf("start helper: %v", err)
		}
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})

		if !waitUntil(t, 3*time.Second, func() bool { // clock-bound
			_, err := os.Stat(readyFile)
			return err == nil
		}) {
			t.Fatal("helper did not acquire daemon.lock in time")
		}

		t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "50")
		out, err := lifecycle.StopDaemon(context.Background(), factory, lifecycle.StopOptions{
			Grace:        50 * time.Millisecond,
			KillGrace:    500 * time.Millisecond,
			PollInterval: 5 * time.Millisecond,
		})
		_ = cmd.Wait()
		if err != nil {
			t.Fatalf("StopDaemon SIGKILL escalation err: %v", err)
		}
		want := fmt.Sprintf("telemetry: daemon stopped (pid %d)\n", cmd.Process.Pid)
		if out != want {
			t.Fatalf("StopDaemon stdout = %q, want %q", out, want)
		}
		if telemetry.ProbeDaemon(stateDir) {
			t.Fatalf("daemon.lock still held after SIGKILL")
		}
		if _, err := os.Stat(filepath.Join(stateDir, "daemon.pid")); !os.IsNotExist(err) {
			t.Fatalf("daemon.pid still exists after SIGKILL")
		}
	})
}

func TestTelemetryDaemon_R20_AC7_StopWhenNoDaemonRuns(t *testing.T) {
	// 1. No state/telemetry/ (disabled and enabled) -> leaves absent, prints "telemetry: no daemon runs", exit 0.
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("absent_enabled_%v", enabled), func(t *testing.T) {
			factory := makeDaemonFactory(t, "")
			if enabled {
				col := telemetrytest.NewCollector(t)
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
			}
			code, stdout, stderr := runCLI([]string{"telemetry", "stop", "--factory", factory}, "", nil, time.UTC, nil)
			if code != 0 || stdout != "telemetry: no daemon runs\n" {
				t.Fatalf("stop absent -> code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if _, err := os.Stat(filepath.Join(factory, "state", "telemetry")); !os.IsNotExist(err) {
				t.Fatalf("stop must not create state/telemetry/")
			}
		})
	}

	// 2. Stale daemon.pid with unlocked daemon.lock -> removes daemon.pid, exit 0.
	factory := makeDaemonFactory(t, "")
	stateDir := filepath.Join(factory, "state", "telemetry")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "daemon.pid"), []byte("888888\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "daemon.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runCLI([]string{"telemetry", "stop", "--factory", factory}, "", nil, time.UTC, nil)
	if code != 0 || stdout != "telemetry: no daemon runs\n" {
		t.Fatalf("stop stale -> code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "daemon.pid")); !os.IsNotExist(err) {
		t.Fatalf("stale daemon.pid was not removed")
	}

	// 3. Finding 1.4: stale daemon.pid with ABSENT daemon.lock -> removes daemon.pid and exits 0.
	fNoLock := makeDaemonFactory(t, "")
	noLockState := filepath.Join(fNoLock, "state", "telemetry")
	if err := os.MkdirAll(noLockState, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(noLockState, "daemon.pid"), []byte("777777\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI([]string{"telemetry", "stop", "--factory", fNoLock}, "", nil, time.UTC, nil)
	if code != 0 || stdout != "telemetry: no daemon runs\n" {
		t.Fatalf("stop stale without lock -> code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(noLockState, "daemon.pid")); !os.IsNotExist(err) {
		t.Fatalf("stale daemon.pid without daemon.lock was not removed")
	}
}

func TestTelemetryDaemon_R20_AC8_StatusReportsRunningAndStoppedReadOnly(t *testing.T) {
	bin := buildDaemonTestBinary(t)
	factory := makeDaemonFactory(t, "")
	telemetrytest.NewChildren(bin, factory, "").Register(t)
	col := telemetrytest.NewCollector(t)
	telemetrytest.Yes(t, factory, col.URL, "metadata")
	env := []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION=none",
	}

	code, _, stderr := runBinCmd(t, bin, env, "telemetry", "daemon", "--interval", "60", "--sample-interval", "60", "--factory", factory)
	if code != 0 {
		t.Fatalf("daemon start exit=%d stderr=%q", code, stderr)
	}
	t.Cleanup(func() {
		_, _, _ = runBinCmd(t, bin, env, "telemetry", "stop", "--factory", factory)
	})
	stateDir := filepath.Join(factory, "state", "telemetry")
	pid := telemetry.ReadPID(stateDir)
	// Wait for initial tick to finish writing both last.json and "export ok" in daemon.log so stateDir is steady (Finding 2.1).
	if !waitUntil(t, 3*time.Second, func() bool { // clock-bound
		if _, err := os.Stat(filepath.Join(stateDir, "last.json")); err != nil {
			return false
		}
		rawLog, err := os.ReadFile(filepath.Join(stateDir, "daemon.log"))
		return err == nil && strings.Contains(string(rawLog), "export ok")
	}) {
		t.Fatal("initial tick did not finish writing last.json and daemon.log export ok")
	}

	beforeRunSnap, beforeRunExists := snapshotDir(stateDir)
	code, statusRunning, stderr := runBinCmd(t, bin, env, "telemetry", "status", "--factory", factory)
	wantRunning := fmt.Sprintf("daemon: running (pid %d)", pid)
	if code != 0 || !strings.Contains(statusRunning, wantRunning) {
		t.Fatalf("status while running = (code=%d out=%q err=%q), want %q", code, statusRunning, stderr, wantRunning)
	}
	afterRunSnap, afterRunExists := snapshotDir(stateDir)
	if beforeRunExists != afterRunExists || beforeRunSnap != afterRunSnap {
		t.Fatalf("telemetry status while running modified state/telemetry/")
	}

	code, _, stderr = runBinCmd(t, bin, env, "telemetry", "stop", "--factory", factory)
	if code != 0 {
		t.Fatalf("stop exit=%d stderr=%q", code, stderr)
	}

	beforeSnap, beforeExists := snapshotDir(stateDir)
	code, statusStopped, stderr := runBinCmd(t, bin, env, "telemetry", "status", "--factory", factory)
	if code != 0 || !strings.Contains(statusStopped, "daemon: not running") {
		t.Fatalf("status after stop = (code=%d out=%q err=%q)", code, statusStopped, stderr)
	}
	afterSnap, afterExists := snapshotDir(stateDir)
	if beforeExists != afterExists || beforeSnap != afterSnap {
		t.Fatalf("telemetry status modified state/telemetry/")
	}
}

func TestTelemetryDaemon_R20_AC9_InvalidDaemonFlagsAndModesExit2(t *testing.T) {
	factory := makeDaemonFactory(t, "")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

	for _, args := range [][]string{
		{"telemetry", "daemon", "--interval", "0", "--factory", factory},
		{"telemetry", "daemon", "--interval", "-1", "--factory", factory},
		{"telemetry", "daemon", "--interval", "nan", "--factory", factory},
		{"telemetry", "daemon", "--interval", "inf", "--factory", factory},
		{"telemetry", "daemon", "--sample-interval", "0", "--factory", factory},
		{"telemetry", "daemon", "stop", "--factory", factory},
		{"telemetry", "stop", "--interval", "1", "--factory", factory},
		{"telemetry", "stop", "--sample-interval", "1", "--factory", factory},
	} {
		code, _, stderr := runCLI(args, "", nil, time.UTC, nil)
		if code != 2 || !strings.Contains(stderr, "usage:") {
			t.Fatalf("args %v -> code=%d stderr=%q, want 2 + usage", args, code, stderr)
		}
	}

	// Overflow-clamp safety: --interval 1e20 parses cleanly without negative int64 wrap (test with disabled foreground -> exit 0).
	t.Setenv("OTEL_SDK_DISABLED", "true")
	code, _, stderr := runCLI([]string{"telemetry", "daemon", "--foreground", "--interval", "1e20", "--sample-interval", "1e20", "--factory", factory}, "", nil, time.UTC, nil)
	if code != 0 {
		t.Fatalf("1e20 duration clamp failed: code=%d stderr=%q", code, stderr)
	}
	// Finding 1.1: stderr must never leak raw local factory or home paths when state/telemetry lock/log open fails.
	if os.Geteuid() != 0 {
		secretRoot := t.TempDir()
		secretFactory := filepath.Join(secretRoot, "secret-factory-name")
		if err := os.MkdirAll(filepath.Join(secretFactory, "state", "telemetry"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(secretFactory, "team.tsv"), []byte("t-spec\tspec\tpi\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(secretFactory, "factory.env"), []byte("ROUND=r1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		telemetrytest.Yes(t, secretFactory, col.URL, "metadata")
		stateDir := filepath.Join(secretFactory, "state", "telemetry")
		if err := os.Chmod(stateDir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(stateDir, 0o755) })
		t.Setenv("OTEL_SDK_DISABLED", "")
		_ = os.Unsetenv("OTEL_SDK_DISABLED")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

		home := os.Getenv("HOME")
		for _, args := range [][]string{
			{"telemetry", "daemon", "--factory", secretFactory},
			{"telemetry", "daemon", "--foreground", "--factory", secretFactory},
			{"telemetry", "sample", "--factory", secretFactory},
		} {
			c, _, errOut := runCLI(args, "", nil, time.UTC, nil)
			if c != 1 {
				t.Fatalf("unwritable state %v -> exit=%d, want 1 (stderr=%q)", args, c, errOut)
			}
			if strings.Contains(errOut, "secret-factory-name") || (home != "" && strings.Contains(errOut, home)) {
				t.Fatalf("stderr leaked local path for %v: %q", args, errOut)
			}
		}

		// Also verify telemetry stop with unreadable 0o000 daemon.lock does not leak local path.
		_ = os.Chmod(stateDir, 0o755)
		lockPath := filepath.Join(stateDir, "daemon.lock")
		if err := os.WriteFile(lockPath, nil, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(lockPath, 0o644) })
		c, _, errOut := runCLI([]string{"telemetry", "stop", "--factory", secretFactory}, "", nil, time.UTC, nil)
		if c != 1 {
			t.Fatalf("unreadable daemon.lock stop -> exit=%d, want 1 (stderr=%q)", c, errOut)
		}
		if strings.Contains(errOut, "secret-factory-name") || (home != "" && strings.Contains(errOut, home)) {
			t.Fatalf("stderr leaked local path for stop: %q", errOut)
		}
	}
	_ = json.Marshal
}

func TestLifecycle_EndToEnd_Binary(t *testing.T) {
	bin := buildDaemonTestBinary(t)
	root := t.TempDir()
	lockDir := filepath.Join(root, "locks")
	factory := filepath.Join(root, "factory")
	if err := os.MkdirAll(filepath.Join(factory, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(factory, "team.tsv"), []byte("t-spec\tspec\tpi\nt-rev\treviewer\tpi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(factory, "factory.env"), []byte(fmt.Sprintf("ROUND=e2e-round\nLOCK_DIR=%s\n", lockDir)), 0o644); err != nil {
		t.Fatal(err)
	}

	telemetrytest.NewChildren(bin, factory, "").Register(t)

	// 1. Disabled no-op: telemetry sample, daemon, daemon --foreground leave state/telemetry/ absent with empty stdout.
	for _, args := range [][]string{
		{"telemetry", "sample", "--factory", factory},
		{"telemetry", "daemon", "--factory", factory},
		{"telemetry", "daemon", "--foreground", "--factory", factory},
	} {
		code, stdout, stderr := runBinCmd(t, bin, nil, args...)
		if code != 0 || stdout != "" {
			t.Fatalf("disabled %v -> code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
	stateDir := filepath.Join(factory, "state", "telemetry")
	if _, err := os.Stat(stateDir); !os.IsNotExist(err) {
		t.Fatalf("disabled commands created state/telemetry/")
	}

	// 2. Enable via factory.env, create a dirty resource, start daemon, append full round events.
	col := telemetrytest.NewCollector(t)
	envText := fmt.Sprintf("ROUND=e2e-round\nLOCK_DIR=%s\nOTEL_EXPORTER_OTLP_ENDPOINT=%s\nOTEL_EXPORTER_OTLP_COMPRESSION=none\n", lockDir, col.URL)
	if err := os.WriteFile(filepath.Join(factory, "factory.env"), []byte(envText), 0o644); err != nil {
		t.Fatal(err)
	}
	telemetrytest.Yes(t, factory, col.URL, "metadata")
	if err := os.WriteFile(filepath.Join(lockDir, "suite.dirty"), []byte("dirty suite\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runBinCmd(t, bin, nil, "telemetry", "daemon", "--interval", "0.1", "--sample-interval", "60", "--factory", factory)
	if code != 0 || !strings.Contains(stdout, "telemetry: daemon started (pid ") {
		t.Fatalf("daemon start -> code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	t.Cleanup(func() {
		_, _, _ = runBinCmd(t, bin, nil, "telemetry", "stop", "--factory", factory)
	})
	pid := telemetry.ReadPID(stateDir)

	eventsText := strings.Join([]string{
		`{"seq":1,"at":"2026-12-04T09:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"e2e-round","version":"0.6.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-04T09:00:01.000Z","actor":"wf-orch","type":"item.added","item":"A","ref":null,"data":{"title":"Item A","kind":"feature","feature":"fa","source":"plan","worktrees":[{"repo":"r","path":"wt/r/a","branch":"fa","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-04T09:01:00.000Z","actor":"wf-orch","type":"item.assigned","item":"A","ref":null,"data":{"to":"t-spec","step":"requirements"},"text":""}`,
		`{"seq":4,"at":"2026-12-04T09:02:00.000Z","actor":"wf-orch","type":"item.assigned","item":"A","ref":null,"data":{"to":"t-rev","step":"round0"},"text":""}`,
		`{"seq":5,"at":"2026-12-04T09:03:00.000Z","actor":"wf-orch","type":"question.asked","item":"A","ref":null,"data":{"number":1,"audience":"operator","blocking":true,"question":"q1"},"text":""}`,
		`{"seq":6,"at":"2026-12-04T09:04:00.000Z","actor":"assistant","type":"question.answered","item":null,"ref":null,"data":{"number":1,"answer":"yes","by":"operator"},"text":""}`,
		`{"seq":7,"at":"2026-12-04T09:05:00.000Z","actor":"t-rev","type":"review.round","item":"A","ref":null,"data":{"round":0,"on":"design","commits":{"r":"abcdef1"},"findings":[{"id":"0.1","severity":"major","owner":"t-spec","place":"d:1","title":"f1"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":8,"at":"2026-12-04T09:06:00.000Z","actor":"t-spec","type":"signal","item":null,"ref":null,"data":{"fact":"sig","source":"s"},"text":""}`,
	}, "\n") + "\n"
	eventsPath := filepath.Join(factory, "board", "events.jsonl")
	if err := os.WriteFile(eventsPath, []byte(eventsText), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Wait for live gauges, event gauges, item.phase spans, R14-enriched board logs, and factory.attention log.
	ready := waitUntil(t, 5*time.Second, func() bool { // clock-bound
		spans := col.Spans()
		logs := col.Logs()
		metrics := col.Metrics()
		hasPhaseSpan := false
		for _, sp := range spans {
			if sp["name"] == "item.phase" {
				hasPhaseSpan = true
			}
		}
		evNames := map[string]bool{}
		for _, lg := range logs {
			if am := telemetrytest.AttrMap(lg["attributes"]); am["event.name"] != nil {
				if s, ok := am["event.name"]["stringValue"].(string); ok {
					evNames[s] = true
				}
			}
		}
		mNames := map[string]bool{}
		for _, m := range metrics {
			if s, ok := m["name"].(string); ok {
				mNames[s] = true
			}
		}
		return hasPhaseSpan &&
			evNames["operator.question"] && evNames["operator.decision"] &&
			evNames["review.finding.opened"] && evNames["retro.signal"] && evNames["factory.attention"] &&
			mNames["factory.agents"] && mNames["factory.disk.free_gb"] && mNames["factory.disk.min_free_gb"] &&
			mNames["factory.attention.count"] && mNames["factory.items"] && mNames["factory.questions.blocking"]
	})
	if !ready {
		t.Fatalf("E2E signals did not arrive in time (spans=%d logs=%d metrics=%d)", len(col.Spans()), len(col.Logs()), len(col.Metrics()))
	}

	// Verify R14 enrichment on review.finding.opened (item.id=A, item.phase=round_0, non-empty spanId).
	foundR14 := false
	for _, lg := range col.Logs() {
		am := telemetrytest.AttrMap(lg["attributes"])
		if am["event.name"]["stringValue"] == "review.finding.opened" {
			if am["factory.item.id"]["stringValue"] == "A" && am["factory.item.phase"]["stringValue"] == "round_0" && lg["spanId"] != "" {
				foundR14 = true
			}
		}
	}
	if !foundR14 {
		t.Fatalf("review.finding.opened missing R14 enrichment")
	}

	// Verify zero phases.jsonl created and board/events.jsonl byte-identical.
	if _, err := os.Stat(filepath.Join(stateDir, "phases.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("phases.jsonl must never be created")
	}
	afterEvents, _ := os.ReadFile(eventsPath)
	if string(afterEvents) != eventsText {
		t.Fatalf("board/events.jsonl was modified")
	}

	// 4. Status while running, clean stop (zero final roots), status after stop.
	code, stRunning, stderr := runBinCmd(t, bin, nil, "telemetry", "status", "--factory", factory)
	if code != 0 || !strings.Contains(stRunning, fmt.Sprintf("daemon: running (pid %d)", pid)) {
		t.Fatalf("status running -> code=%d stdout=%q stderr=%q", code, stRunning, stderr)
	}
	code, stopOut, stderr := runBinCmd(t, bin, nil, "telemetry", "stop", "--factory", factory)
	if code != 0 || stopOut != fmt.Sprintf("telemetry: daemon stopped (pid %d)\n", pid) {
		t.Fatalf("stop -> code=%d stdout=%q stderr=%q", code, stopOut, stderr)
	}
	for _, sp := range col.Spans() {
		if sp["name"] == "factory.round" || sp["name"] == "factory.item" {
			t.Fatalf("plain stop emitted premature final root %v", sp["name"])
		}
	}
	code, stStopped, stderr := runBinCmd(t, bin, nil, "telemetry", "status", "--factory", factory)
	if code != 0 || !strings.Contains(stStopped, "daemon: not running") {
		t.Fatalf("status stopped -> code=%d stdout=%q stderr=%q", code, stStopped, stderr)
	}
}
