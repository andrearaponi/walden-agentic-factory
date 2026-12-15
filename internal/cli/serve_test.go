package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

func serveScrubEnv(t *testing.T) {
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

func serveChildEnv(extra ...string) []string {
	drop := map[string]bool{
		"HERDR_PANE_ID":                       true,
		"HERDR_ENV":                           true,
		"OTEL_EXPORTER_OTLP_ENDPOINT":         true,
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT":  true,
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":    true,
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": true,
		"OTEL_EXPORTER_OTLP_HEADERS":          true,
		"OTEL_SDK_DISABLED":                   true,
		"FACTORY_OTEL_CAPTURE":                true,
		"FACTORY_NOTIFY_SILENT":               true,
		"HTTP_PROXY":                          true,
		"HTTPS_PROXY":                         true,
		"ALL_PROXY":                           true,
		"http_proxy":                          true,
		"https_proxy":                         true,
		"all_proxy":                           true,
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "NO_PROXY=127.0.0.1,localhost")
	env = append(env, extra...)
	return env
}

func buildServeBinary(t *testing.T) string {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), "factory")
	cmd := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build cmd/factory: %v\n%s", err, out)
	}
	return binPath
}

func newServeCLIFactory(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"state", "board"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	team := "wf-orchestrator\torchestrator\tpi\nwf-spec\tspec\tpi\n"
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(team), 0o644); err != nil {
		t.Fatal(err)
	}
	openEv := `{"seq":1,"at":"2026-12-11T20:00:00.000Z","actor":"assistant","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"wf-cli-test","version":"0.6.0"},"text":""}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(openEv), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

type serveSafeBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *serveSafeBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *serveSafeBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func serveWaitUntil(t *testing.T, cond func() bool, desc string) {
	t.Helper()
	deadline := time.After(10 * time.Second) // clock-bound
	for !cond() {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for %s", desc)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func readFirstLine(t *testing.T, r io.Reader) string {
	t.Helper()
	ch := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		line, err := bufio.NewReader(r).ReadString('\n')
		if err != nil {
			errCh <- err
			return
		}
		ch <- line
	}()
	select {
	case line := <-ch:
		return strings.TrimSpace(line)
	case err := <-errCh:
		t.Fatalf("failed reading startup line: %v", err)
		return ""
	case <-time.After(10 * time.Second): // clock-bound
		t.Fatalf("timed out reading startup line")
		return ""
	}
}

func TestServeCLI_R1_AC1_StartLockPIDAndTelemetryStatus(t *testing.T) {
	serveScrubEnv(t)
	bin := buildServeBinary(t)
	dir := newServeCLIFactory(t)
	col := telemetrytest.NewCollector(t)

	cmd := exec.Command(bin, "serve", "--factory", dir)
	cmd.Env = serveChildEnv("OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderrBuf serveSafeBuf
	cmd.Stderr = &stderrBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start factory serve: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})

	line := readFirstLine(t, stdout)
	childPID := cmd.Process.Pid
	wantLine := fmt.Sprintf("serve: running (pid %d)", childPID)
	if line != wantLine {
		t.Fatalf("startup line = %q, want %q (stderr=%q)", line, wantLine, stderrBuf.String())
	}

	stateDir := filepath.Join(dir, "state")
	if got := serve.ReadServePID(stateDir); got != childPID {
		t.Fatalf("state/serve.pid = %d, want %d", got, childPID)
	}
	if lk, err := serve.AcquireLock(dir); err == nil {
		lk.Release()
		t.Fatalf("expected state/serve.lock to be held")
	}

	// Check ReadPID before ProbeDaemon so we never contend with RunLoop startup (finding 1.1).
	telDir := filepath.Join(stateDir, "telemetry")
	serveWaitUntil(t, func() bool {
		return telemetry.ReadPID(telDir) == childPID && telemetry.ProbeDaemon(telDir)
	}, "factory serve telemetry daemon.pid and daemon.lock")

	statusCmd := exec.Command(bin, "telemetry", "status", "--factory", dir)
	statusCmd.Env = serveChildEnv("OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL)
	statusOut, err := statusCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("factory telemetry status failed: %v\n%s", err, statusOut)
	}
	wantStatus := fmt.Sprintf("daemon: running (pid %d)", childPID)
	if !strings.Contains(string(statusOut), wantStatus) {
		t.Fatalf("telemetry status missing %q:\n%s", wantStatus, statusOut)
	}

	// Still running until signaled.
	if err := syscall.Kill(childPID, 0); err != nil {
		t.Fatalf("factory serve exited prematurely: %v", err)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("signal SIGTERM: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("factory serve wait after SIGTERM: %v (stderr=%q)", err, stderrBuf.String())
	}
}

func TestServeCLI_R1_AC2_SecondServeRefused(t *testing.T) {
	serveScrubEnv(t)
	bin := buildServeBinary(t)
	dir := newServeCLIFactory(t)
	col := telemetrytest.NewCollector(t)

	// Start first factory serve with telemetry enabled (holds both serve.lock and daemon.lock).
	first := exec.Command(bin, "serve", "--factory", dir)
	first.Env = serveChildEnv("OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL)
	stdout, err := first.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var firstStderr serveSafeBuf
	first.Stderr = &firstStderr
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if first.Process != nil {
			_ = first.Process.Kill()
			_ = first.Wait()
		}
	})
	_ = readFirstLine(t, stdout)
	firstPID := first.Process.Pid
	telDir := filepath.Join(dir, "state", "telemetry")
	serveWaitUntil(t, func() bool {
		return telemetry.ReadPID(telDir) == firstPID && telemetry.ProbeDaemon(telDir)
	}, fmt.Sprintf("first serve holds daemon.pid/daemon.lock (stderr=%q)", firstStderr.String()))

	// Second factory serve must report R1.AC2 (already running + kill <pid>), NOT R2.AC2.
	second := exec.Command(bin, "serve", "--factory", dir)
	second.Env = serveChildEnv("OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL)
	var out2, err2 bytes.Buffer
	second.Stdout, second.Stderr = &out2, &err2
	runErr := second.Run()
	var exitErr *exec.ExitError
	if !errors.As(runErr, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("second serve exit=%v, want 1 (stdout=%q stderr=%q)", runErr, out2.String(), err2.String())
	}
	wantKill := fmt.Sprintf("kill %d", firstPID)
	if !strings.Contains(err2.String(), strconv.Itoa(firstPID)) || !strings.Contains(err2.String(), wantKill) {
		t.Fatalf("second serve stderr missing PID/%q: %q", wantKill, err2.String())
	}
	if serve.ReadServePID(filepath.Join(dir, "state")) != firstPID {
		t.Fatalf("state/serve.pid was altered by second serve")
	}
	if err := syscall.Kill(firstPID, 0); err != nil {
		t.Fatalf("first serve was disturbed: %v", err)
	}

	// With missing/unreadable state/serve.pid, third serve reports "unknown" and "kill <pid>".
	pidPath := filepath.Join(dir, "state", "serve.pid")
	if err := os.Remove(pidPath); err != nil {
		t.Fatal(err)
	}
	third := exec.Command(bin, "serve", "--factory", dir)
	third.Env = serveChildEnv("OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL)
	var err3 bytes.Buffer
	third.Stderr = &err3
	runErr3 := third.Run()
	if !errors.As(runErr3, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("third serve exit=%v, want 1 (stderr=%q)", runErr3, err3.String())
	}
	if !strings.Contains(err3.String(), "unknown") || !strings.Contains(err3.String(), "kill <pid>") {
		t.Fatalf("third serve stderr missing unknown / kill <pid>: %q", err3.String())
	}
	if err := syscall.Kill(firstPID, 0); err != nil {
		t.Fatalf("first serve was disturbed on third check: %v", err)
	}

	if err := first.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := first.Wait(); err != nil {
		t.Fatalf("first serve stop failed: %v", err)
	}
}

func TestServeCLI_R2_AC2_StandaloneDaemonRefused(t *testing.T) {
	serveScrubEnv(t)
	bin := buildServeBinary(t)
	dir := newServeCLIFactory(t)
	col := telemetrytest.NewCollector(t)

	// Start a standalone telemetry daemon holding state/telemetry/daemon.lock.
	daemon := exec.Command(bin, "telemetry", "daemon", "--foreground", "--factory", dir)
	daemon.Env = serveChildEnv("OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL)
	if err := daemon.Start(); err != nil {
		t.Fatalf("start standalone daemon: %v", err)
	}
	t.Cleanup(func() {
		if daemon.Process != nil {
			_ = daemon.Process.Kill()
			_ = daemon.Wait()
		}
	})
	daemonPID := daemon.Process.Pid
	telDir := filepath.Join(dir, "state", "telemetry")
	serveWaitUntil(t, func() bool {
		return telemetry.ReadPID(telDir) == daemonPID && telemetry.ProbeDaemon(telDir)
	}, "standalone telemetry daemon pid and lock")

	// 1. Compiled factory serve must exit 1 (not 0 or 2), empty stdout, name daemonPID + factory telemetry stop,
	// leave serve.pid absent and serve.lock unlocked, and leave standalone daemon undisturbed.
	srv := exec.Command(bin, "serve", "--factory", dir)
	srv.Env = serveChildEnv("OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL)
	var outBuf, errBuf bytes.Buffer
	srv.Stdout, srv.Stderr = &outBuf, &errBuf
	runErr := srv.Run()
	var exitErr *exec.ExitError
	if !errors.As(runErr, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("compiled serve exit=%v, want 1 (stdout=%q stderr=%q)", runErr, outBuf.String(), errBuf.String())
	}
	if outBuf.Len() != 0 {
		t.Fatalf("compiled serve refusal wrote stdout: %q", outBuf.String())
	}
	if !strings.Contains(errBuf.String(), strconv.Itoa(daemonPID)) || !strings.Contains(errBuf.String(), "factory telemetry stop") {
		t.Fatalf("compiled serve stderr missing daemon PID or stop hint: %q", errBuf.String())
	}
	if _, statErr := os.Stat(filepath.Join(dir, "state", "serve.pid")); !os.IsNotExist(statErr) {
		t.Fatalf("state/serve.pid must be absent after daemon refusal, err=%v", statErr)
	}
	slk, lockErr := serve.AcquireLock(dir)
	if lockErr != nil {
		t.Fatalf("state/serve.lock must be unlocked after daemon refusal: %v", lockErr)
	}
	slk.Release()
	if err := syscall.Kill(daemonPID, 0); err != nil || !telemetry.ProbeDaemon(telDir) {
		t.Fatalf("standalone daemon was disturbed: killErr=%v probe=%v", err, telemetry.ProbeDaemon(telDir))
	}

	// 2. Unreadable/missing daemon.pid via cli.Main("serve") -> exit 1, empty stdout, naming "unknown" + "factory telemetry stop".
	if err := os.Remove(filepath.Join(telDir, "daemon.pid")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	var cliOut, cliErr bytes.Buffer
	code := Main(Env{
		Args:    []string{"serve", "--factory", dir},
		Stdout:  &cliOut,
		Stderr:  &cliErr,
		Exe:     filepath.Join(dir, "bin", "factory"),
		Signals: make(chan os.Signal, 1),
	})
	if code != 1 {
		t.Fatalf("cli.Main serve exit=%d, want 1 (stderr=%q)", code, cliErr.String())
	}
	if cliOut.Len() != 0 {
		t.Fatalf("cli.Main serve refusal wrote stdout: %q", cliOut.String())
	}
	if !strings.Contains(cliErr.String(), "unknown") || !strings.Contains(cliErr.String(), "factory telemetry stop") {
		t.Fatalf("cli.Main stderr missing unknown / factory telemetry stop: %q", cliErr.String())
	}
	if _, statErr := os.Stat(filepath.Join(dir, "state", "serve.pid")); !os.IsNotExist(statErr) {
		t.Fatalf("state/serve.pid must be absent after cli.Main refusal")
	}
	if err := syscall.Kill(daemonPID, 0); err != nil {
		t.Fatalf("standalone daemon disturbed after cli.Main check: %v", err)
	}

	if err := daemon.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = daemon.Wait()
}

func writeFakeHerdr(t *testing.T, binDir string) {
	t.Helper()
	script := `#!/bin/sh
if [ "$1" = "agent" ] && [ "$2" = "get" ]; then
  name="$3"
  printf '{"result":{"agent":{"name":"%s","pane_id":"w1:p1","agent_status":"working","state_change_seq":1}}}\n' "$name"
  exit 0
fi
if [ "$1" = "agent" ] && [ "$2" = "wait" ]; then
  if [ -n "$FAKE_HERDR_PID_FILE" ]; then
    printf '%d\n' "$$" > "${FAKE_HERDR_PID_FILE}.tmp" && mv "${FAKE_HERDR_PID_FILE}.tmp" "$FAKE_HERDR_PID_FILE"
  fi
  exec sleep 60
fi
printf '{"result":{"agents":[]}}\n'
exit 0
`
	p := filepath.Join(binDir, "herdr")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake herdr: %v", err)
	}
}

func readPIDFile(path string) int {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

func TestServeCLI_R1_AC4_RealProcessShutdown(t *testing.T) {
	serveScrubEnv(t)
	bin := buildServeBinary(t)
	fakeBin := t.TempDir()
	writeFakeHerdr(t, fakeBin)

	for _, sigCase := range []struct {
		name string
		sig  syscall.Signal
	}{
		{name: "SIGTERM", sig: syscall.SIGTERM},
		{name: "SIGINT", sig: syscall.SIGINT},
	} {
		// Order A: block in-flight /v1/logs export, wait for BOTH <-logStarted AND fake herdr PID file,
		// send signal, wait for fake herdr PID to exit (ESRCH), THEN close Release -> verify committed export.
		t.Run(sigCase.name+"_orderA_inflight_export", func(t *testing.T) {
			dir := newServeCLIFactory(t)
			// Append a signal event so lifecycle emits a /v1/logs batch advancing lifecycle.json last_seq,
			// AND seed state/telemetry/events.jsonl so cursors.json advances too!
			sigEv := `{"seq":2,"at":"2026-12-11T20:01:00.000Z","actor":"wf-orchestrator","type":"signal","item":null,"ref":null,"data":{"fact":"shutdown test","source":"test"},"text":""}` + "\n"
			f, err := os.OpenFile(filepath.Join(dir, "board", "events.jsonl"), os.O_WRONLY|os.O_APPEND, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = f.WriteString(sigEv)
			_ = f.Close()

			telDir := filepath.Join(dir, "state", "telemetry")
			if err := os.MkdirAll(telDir, 0o755); err != nil {
				t.Fatal(err)
			}
			spoolLine := `{"signal":"log","name":"operator.notify","time_ns":1765483260000000000,"body":"hello","severity":"INFO","attrs":{"notify.channel":"bell"}}` + "\n"
			if err := os.WriteFile(filepath.Join(telDir, "events.jsonl"), []byte(spoolLine), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("wf-spec\tw1:p1\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			col := telemetrytest.NewCollector(t)
			logStarted := make(chan struct{}, 1)
			release := make(chan struct{})
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			t.Cleanup(unblock)

			col.SetOnRequest(func(rec telemetrytest.RecordedRequest) {
				if strings.HasSuffix(rec.Path, "/v1/logs") {
					select {
					case logStarted <- struct{}{}:
					default:
					}
					<-release
				}
			})

			pidFile := filepath.Join(t.TempDir(), "herdr-wait.pid")
			cmd := exec.Command(bin, "serve", "--factory", dir)
			cmd.Env = serveChildEnv(
				"PATH="+fakeBin+":"+os.Getenv("PATH"),
				"FAKE_HERDR_PID_FILE="+pidFile,
				"OTEL_EXPORTER_OTLP_ENDPOINT="+col.URL,
			)
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			var stderrBuf serveSafeBuf
			cmd.Stderr = &stderrBuf
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				unblock()
				if cmd.Process != nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
				if p := readPIDFile(pidFile); p > 0 {
					_ = syscall.Kill(p, syscall.SIGKILL)
				}
			})

			_ = readFirstLine(t, stdout)

			// Wait for BOTH <-logStarted AND fake herdr PID file before signaling (finding 0.9).
			select {
			case <-logStarted:
			case <-time.After(10 * time.Second): // clock-bound
				t.Fatalf("timed out waiting for in-flight /v1/logs request (stderr=%q)", stderrBuf.String())
			}
			var herdrPID int
			serveWaitUntil(t, func() bool {
				herdrPID = readPIDFile(pidFile)
				return herdrPID > 0
			}, "fake herdr agent wait PID file")

			// Send signal while /v1/logs is still blocked!
			if err := cmd.Process.Signal(sigCase.sig); err != nil {
				t.Fatalf("send %s: %v", sigCase.name, err)
			}

			// Wait for fake herdr child PID to exit (ESRCH) BEFORE closing Release (proving signal received while HTTP blocked).
			serveWaitUntil(t, func() bool {
				return errors.Is(syscall.Kill(herdrPID, 0), syscall.ESRCH)
			}, "fake herdr child ESRCH before closing collector Release")

			// Now allow the in-flight export batch to finish cleanly.
			unblock()
			if err := cmd.Wait(); err != nil {
				t.Fatalf("serve exit after %s: %v (stderr=%q)", sigCase.name, err, stderrBuf.String())
			}

			// Assert in-flight cycle committed cleanly without premature final roots (finding 0.1).
			rawCursors, err := os.ReadFile(filepath.Join(telDir, "cursors.json"))
			if err != nil {
				t.Fatalf("read cursors.json: %v", err)
			}
			var cursors struct {
				Sources map[string]struct {
					Offset int64 `json:"offset"`
				} `json:"sources"`
				Tree struct {
					RootsSent bool `json:"roots_sent"`
					Final     bool `json:"final"`
				} `json:"tree"`
			}
			if err := json.Unmarshal(rawCursors, &cursors); err != nil {
				t.Fatalf("unmarshal cursors.json: %v", err)
			}
			if cursors.Sources["events.jsonl"].Offset <= 0 {
				t.Fatalf("expected cursors.json events.jsonl offset > 0 after committed export, got %s", string(rawCursors))
			}
			if cursors.Tree.RootsSent || cursors.Tree.Final {
				t.Fatalf("premature final roots emitted on shutdown: %s", string(rawCursors))
			}

			rawLC, err := os.ReadFile(filepath.Join(telDir, "lifecycle.json"))
			if err != nil {
				t.Fatalf("read lifecycle.json: %v", err)
			}
			var lc struct {
				LastSeq int64 `json:"last_seq"`
			}
			if err := json.Unmarshal(rawLC, &lc); err != nil || lc.LastSeq < 2 {
				t.Fatalf("expected lifecycle.json last_seq >= 2 after committed export, got %s (err=%v)", string(rawLC), err)
			}

			rawLast, err := os.ReadFile(filepath.Join(telDir, "last.json"))
			if err != nil {
				t.Fatalf("read last.json: %v", err)
			}
			var last struct {
				OK bool `json:"ok"`
			}
			if err := json.Unmarshal(rawLast, &last); err != nil || !last.OK {
				t.Fatalf("expected last.json ok==true, got %s (err=%v)", string(rawLast), err)
			}
			for _, sp := range col.Spans() {
				name, _ := sp["name"].(string)
				if name == "factory.round" || name == "factory.item" {
					t.Fatalf("unexpected premature root span %q at collector", name)
				}
			}

			// Valid serve-watch.json, both PID files removed, both locks unlocked.
			rawWatch, err := os.ReadFile(filepath.Join(dir, "state", "serve-watch.json"))
			if err != nil {
				t.Fatalf("read serve-watch.json: %v", err)
			}
			if _, err := serve.ReadWatchState(rawWatch); err != nil {
				t.Fatalf("invalid serve-watch.json: %v", err)
			}
			for _, pidP := range []string{
				filepath.Join(dir, "state", "serve.pid"),
				filepath.Join(telDir, "daemon.pid"),
			} {
				if _, statErr := os.Stat(pidP); !os.IsNotExist(statErr) {
					t.Fatalf("PID file %s still exists after shutdown", pidP)
				}
			}
			slk, lockErr := serve.AcquireLock(dir)
			if lockErr != nil {
				t.Fatalf("serve.lock still locked after shutdown: %v", lockErr)
			}
			slk.Release()
			if telemetry.ProbeDaemon(telDir) {
				t.Fatalf("daemon.lock still locked after shutdown")
			}
		})

		// Order B: unblocked collector, send signal immediately after reading startup line from stdout.
		t.Run(sigCase.name+"_orderB_immediate_signal", func(t *testing.T) {
			dir := newServeCLIFactory(t)
			if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("wf-spec\tw1:p1\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			col := telemetrytest.NewCollector(t)
			pidFile := filepath.Join(t.TempDir(), "herdr-wait-b.pid")

			cmd := exec.Command(bin, "serve", "--factory", dir)
			cmd.Env = serveChildEnv(
				"PATH="+fakeBin+":"+os.Getenv("PATH"),
				"FAKE_HERDR_PID_FILE="+pidFile,
				"OTEL_EXPORTER_OTLP_ENDPOINT="+col.URL,
			)
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			var stderrBuf serveSafeBuf
			cmd.Stderr = &stderrBuf
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if cmd.Process != nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
				if p := readPIDFile(pidFile); p > 0 {
					_ = syscall.Kill(p, syscall.SIGKILL)
				}
			})

			_ = readFirstLine(t, stdout)
			if err := cmd.Process.Signal(sigCase.sig); err != nil {
				t.Fatalf("send immediate %s: %v", sigCase.name, err)
			}
			if err := cmd.Wait(); err != nil {
				t.Fatalf("serve exit after immediate %s: %v (stderr=%q)", sigCase.name, err, stderrBuf.String())
			}

			if p := readPIDFile(pidFile); p > 0 {
				serveWaitUntil(t, func() bool {
					return errors.Is(syscall.Kill(p, 0), syscall.ESRCH)
				}, "fake herdr child ESRCH in order B")
			}
			rawWatch, err := os.ReadFile(filepath.Join(dir, "state", "serve-watch.json"))
			if err != nil {
				t.Fatalf("read serve-watch.json: %v", err)
			}
			if _, err := serve.ReadWatchState(rawWatch); err != nil {
				t.Fatalf("invalid serve-watch.json: %v", err)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "state", "serve.pid")); !os.IsNotExist(statErr) {
				t.Fatalf("serve.pid still exists after immediate %s", sigCase.name)
			}
			slk, lockErr := serve.AcquireLock(dir)
			if lockErr != nil {
				t.Fatalf("serve.lock still locked after immediate %s: %v", sigCase.name, lockErr)
			}
			slk.Release()
			if telemetry.ProbeDaemon(filepath.Join(dir, "state", "telemetry")) {
				t.Fatalf("daemon.lock still locked after immediate %s", sigCase.name)
			}
		})
	}
}

func TestServeCLI_R1_AC5_CallerAndStateRefusals(t *testing.T) {
	serveScrubEnv(t)

	// 1. Agent's pane (wf-spec) -> exit 1 naming wf-spec, zero files touched.
	t.Run("agent_pane", func(t *testing.T) {
		dir := newServeCLIFactory(t)
		if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("wf-spec\tw1:p1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		before := snapshotTree(t, dir)
		t.Setenv("HERDR_PANE_ID", "w1:p1")

		var out, errOut bytes.Buffer
		code := Main(Env{
			Args:    []string{"serve", "--factory", dir},
			Stdout:  &out,
			Stderr:  &errOut,
			Exe:     filepath.Join(dir, "bin", "factory"),
			Herdr:   &herdrtest.Fake{},
			Signals: make(chan os.Signal, 1),
		})
		if code != 1 || !strings.Contains(errOut.String(), "wf-spec") {
			t.Fatalf("agent pane: code=%d stderr=%q, want 1 naming wf-spec", code, errOut.String())
		}
		if !reflect.DeepEqual(before, snapshotTree(t, dir)) {
			t.Fatalf("agent pane refusal modified factory folder")
		}
	})

	// 2. Foreign pane -> exit 1 naming state/panes.tsv, zero files touched.
	t.Run("foreign_pane", func(t *testing.T) {
		dir := newServeCLIFactory(t)
		before := snapshotTree(t, dir)
		t.Setenv("HERDR_PANE_ID", "w9:p9")

		fk := &herdrtest.Fake{
			List: []herdr.Agent{{Name: "other-agent", PaneID: "w9:p9", Status: "idle"}},
		}
		var out, errOut bytes.Buffer
		code := Main(Env{
			Args:    []string{"serve", "--factory", dir},
			Stdout:  &out,
			Stderr:  &errOut,
			Exe:     filepath.Join(dir, "bin", "factory"),
			Herdr:   fk,
			Signals: make(chan os.Signal, 1),
		})
		if code != 1 || !strings.Contains(errOut.String(), "state/panes.tsv") {
			t.Fatalf("foreign pane: code=%d stderr=%q, want 1 naming state/panes.tsv", code, errOut.String())
		}
		if !reflect.DeepEqual(before, snapshotTree(t, dir)) {
			t.Fatalf("foreign pane refusal modified factory folder")
		}
	})

	// 3. Missing state/ directory -> exit 1 naming state/, zero files touched.
	t.Run("missing_state_dir", func(t *testing.T) {
		dir := t.TempDir()
		before := snapshotTree(t, dir)
		t.Setenv("HERDR_PANE_ID", "")

		var out, errOut bytes.Buffer
		code := Main(Env{
			Args:    []string{"serve", "--factory", dir},
			Stdout:  &out,
			Stderr:  &errOut,
			Exe:     filepath.Join(dir, "bin", "factory"),
			Herdr:   &herdrtest.Fake{},
			Signals: make(chan os.Signal, 1),
		})
		if code != 1 || !strings.Contains(errOut.String(), "state/") {
			t.Fatalf("missing state/: code=%d stderr=%q, want 1 naming state/", code, errOut.String())
		}
		if !reflect.DeepEqual(before, snapshotTree(t, dir)) {
			t.Fatalf("missing state/ refusal modified factory folder")
		}
	})
}

func TestServeCLI_R1_AC6_HelpFlag(t *testing.T) {
	serveScrubEnv(t)
	dir := t.TempDir()
	before := snapshotTree(t, dir)

	var out, errOut bytes.Buffer
	code := Main(Env{
		Args:   []string{"serve", "--help"},
		Stdout: &out,
		Stderr: &errOut,
		Exe:    filepath.Join(dir, "bin", "factory"),
	})
	if code != 0 || errOut.Len() != 0 {
		t.Fatalf("serve --help: code=%d stderr=%q", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "usage: factory serve") {
		t.Fatalf("serve --help missing usage prefix:\n%s", out.String())
	}
	if !reflect.DeepEqual(before, snapshotTree(t, dir)) {
		t.Fatalf("serve --help modified factory folder")
	}
}

func TestServeCLI_R1_AC7_InvalidFlagsFloatClampAndWiring(t *testing.T) {
	serveScrubEnv(t)

	// Part A: invalid flags and extra positional argument exit 2 with usage on stderr, touching no file.
	t.Run("invalid_flags_exit_2", func(t *testing.T) {
		dir := t.TempDir()
		before := snapshotTree(t, dir)

		cases := [][]string{
			{"serve", "--interval", "0"},
			{"serve", "--interval", "nan"},
			{"serve", "--interval", "inf"},
			{"serve", "--sample-interval", "-1"},
			{"serve", "--stall", "0"},
			{"serve", "--question-age", "1441"},
			{"serve", "--merge-age", "0"},
			{"serve", "--unknown"},
			{"serve", "extra"},
		}
		for _, argv := range cases {
			var out, errOut bytes.Buffer
			code := Main(Env{
				Args:   argv,
				Stdout: &out,
				Stderr: &errOut,
				Exe:    filepath.Join(dir, "bin", "factory"),
			})
			if code != 2 || !strings.Contains(errOut.String(), "usage: factory serve") {
				t.Errorf("%v: code=%d stderr=%q, want exit 2 with usage", argv, code, errOut.String())
			}
		}
		if !reflect.DeepEqual(before, snapshotTree(t, dir)) {
			t.Fatalf("invalid flags modified factory folder")
		}
	})

	// Part B: all 4 float clamps (finding 0.12).
	t.Run("float_clamps", func(t *testing.T) {
		cmd, _, _ := lookup([]string{"serve"})
		if cmd == nil {
			t.Fatal("serve command not registered")
		}
		parse := func(argv ...string) serve.Config {
			t.Helper()
			fs := newFlagSet()
			fs.String("factory", "", "")
			cmd.Flags(fs)
			if _, err := parse(fs, argv); err != nil {
				t.Fatalf("parse %v: %v", argv, err)
			}
			cfg, err := parseServeConfig(&Context{Factory: "/tmp/f", Flags: fs})
			if err != nil {
				t.Fatalf("parseServeConfig %v: %v", argv, err)
			}
			return cfg
		}

		if got := parse("--interval", "1e-12").Interval; got != time.Nanosecond {
			t.Fatalf("--interval 1e-12 = %v, want 1ns", got)
		}
		if got := parse("--sample-interval", "1e-12").SampleInterval; got != time.Nanosecond {
			t.Fatalf("--sample-interval 1e-12 = %v, want 1ns", got)
		}
		if got := parse("--interval", "1e30").Interval; got != time.Duration(math.MaxInt64) {
			t.Fatalf("--interval 1e30 = %v, want MaxInt64", got)
		}
		if got := parse("--sample-interval", "1e30").SampleInterval; got != time.Duration(math.MaxInt64) {
			t.Fatalf("--sample-interval 1e30 = %v, want MaxInt64", got)
		}
	})

	// Part C: custom thresholds (--stall 2 --question-age 5 --merge-age 10 --interval 7 --sample-interval 25)
	// and Env seams (Now, After, Zone, Herdr, Notify, Signals) reach serve.Run through cli.Main (findings 0.12, 1.2).
	t.Run("cli_flags_and_env_seams_reach_serve_run", func(t *testing.T) {
		serveScrubEnv(t)
		dir := newServeCLIFactory(t)
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

		t0 := time.Date(2026, 12, 11, 19, 41, 0, 0, time.UTC)
		// Fixed zone guaranteed to differ from both UTC and view.MachineZone().
		_, localOff := t0.In(view.MachineZone()).Zone()
		zone := time.FixedZone("IST", 5*3600+30*60)
		if localOff == 5*3600+30*60 {
			zone = time.FixedZone("AST", -4*3600)
		}
		wantClock := t0.In(zone).Format("15:04")

		events := []board.Event{
			{Seq: 1, At: t0.Format("2006-01-02T15:04:05.000Z"), Actor: "assistant", Type: "log.opened", Data: json.RawMessage(`{"format":1,"round":"wf-wire","version":"0.6.0"}`)},
			{Seq: 2, At: t0.Format("2006-01-02T15:04:05.000Z"), Actor: "wf-orchestrator", Type: "item.added", Item: strPtrCLI("A"), Data: json.RawMessage(`{"title":"t","kind":"feature","worktrees":[{"repo":"walden-factory","path":"wt/walden-factory/a","branch":"a","base":"origin/main"}],"source":"s"}`)},
			{Seq: 3, At: t0.Format("2006-01-02T15:04:05.000Z"), Actor: "wf-orchestrator", Type: "item.assigned", Item: strPtrCLI("A"), Data: json.RawMessage(`{"to":"wf-spec","step":"design"}`)},
			{Seq: 4, At: t0.Format("2006-01-02T15:04:05.000Z"), Actor: "wf-orchestrator", Type: "question.asked", Item: strPtrCLI("A"), Data: json.RawMessage(`{"audience":"operator","blocking":true,"question":"q","number":1}`)},
			{Seq: 5, At: t0.Format("2006-01-02T15:04:05.000Z"), Actor: "wf-orchestrator", Type: "item.added", Item: strPtrCLI("B"), Data: json.RawMessage(`{"title":"t2","kind":"feature","worktrees":[{"repo":"walden-factory","path":"wt/walden-factory/b","branch":"b","base":"origin/main"}],"source":"s"}`)},
			{Seq: 6, At: t0.Format("2006-01-02T15:04:05.000Z"), Actor: "wf-orchestrator", Type: "merge.requested", Item: strPtrCLI("B"), Data: json.RawMessage(`{"repo":"walden-factory","branch":"b","commit":"1111111","against":"2222222"}`)},
		}
		var rawLog bytes.Buffer
		for _, e := range events {
			line, _ := json.Marshal(e)
			rawLog.Write(line)
			rawLog.WriteByte('\n')
		}
		if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), rawLog.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("wf-spec\tw1:p1\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		clk := clocktest.New(t0)
		fk := &herdrtest.Fake{}
		fk.Set("wf-spec", "idle", 1, "w1:p1")
		sigCh := make(chan os.Signal, 1)

		var (
			mu     sync.Mutex
			alerts []string
		)
		notifyRec := func(title, body string) {
			mu.Lock()
			alerts = append(alerts, title+" | "+body)
			mu.Unlock()
		}
		snapshotAlerts := func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), alerts...)
		}
		countMetrics := func() int {
			n := 0
			for _, r := range col.Requests() {
				if strings.HasSuffix(r.Path, "/v1/metrics") {
					n++
				}
			}
			return n
		}

		var out, errOut bytes.Buffer
		done := make(chan int, 1)
		go func() {
			done <- Main(Env{
				Args: []string{
					"serve", "--factory", dir,
					"--stall", "2", "--question-age", "5", "--merge-age", "10",
					"--interval", "7", "--sample-interval", "25",
				},
				Stdout:  &out,
				Stderr:  &errOut,
				Exe:     filepath.Join(dir, "bin", "factory"),
				Now:     clk.Now,
				After:   clk.After,
				Zone:    zone,
				Herdr:   fk,
				Notify:  notifyRec,
				Signals: sigCh,
			})
		}()

		if !fk.Waiting("wf-spec") {
			t.Fatalf("wf-spec did not reach blocked AgentWait")
		}
		// Prove custom --interval 7 (not default 5s) reached lifecycle.RunLoop!
		serveWaitUntil(t, func() bool {
			return clk.Count(7*time.Second) >= 1 && clk.Count(200*time.Millisecond) >= 1 && countMetrics() >= 1 // clock-bound
		}, "custom --interval 7s timer and initial live sample")
		if got := clk.Count(5 * time.Second); got != 0 { // clock-bound
			t.Fatalf("unexpected default 5s timer calls (%d); --interval 7 was ignored", got)
		}

		// Record initial idle observation + prove custom --sample-interval 25s (below default 60s) fires!
		beforeWatch := clk.Count(200 * time.Millisecond)
		metricsBefore := countMetrics()
		clk.Advance(25 * time.Second) // clock-bound
		serveWaitUntil(t, func() bool {
			return countMetrics() > metricsBefore && clk.Count(200*time.Millisecond) > beforeWatch
		}, "custom --sample-interval 25s live sample")

		// At +2m25s total: stall (2m) fires; question (5m) and merge (10m) have NOT fired.
		beforeWatch = clk.Count(200 * time.Millisecond)
		clk.Advance(2 * time.Minute) // clock-bound
		serveWaitUntil(t, func() bool {
			return len(snapshotAlerts()) == 1 && clk.Count(200*time.Millisecond) > beforeWatch
		}, "stall alert at 2m")

		// At +5m25s total (+3m more): blocking question (5m) fires; merge (10m) has NOT fired.
		beforeWatch = clk.Count(200 * time.Millisecond)
		clk.Advance(3 * time.Minute) // clock-bound
		serveWaitUntil(t, func() bool {
			return len(snapshotAlerts()) == 2 && clk.Count(200*time.Millisecond) > beforeWatch
		}, "question alert at 5m")

		// At +10m25s total (+5m more): merge request (10m) fires.
		clk.Advance(5 * time.Minute) // clock-bound
		serveWaitUntil(t, func() bool { return len(snapshotAlerts()) == 3 }, "merge alert at 10m")

		sigCh <- syscall.SIGTERM
		select {
		case code := <-done:
			if code != 0 {
				t.Fatalf("cli.Main serve exit=%d, want 0 (stderr=%q)", code, errOut.String())
			}
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatalf("timed out waiting for cli.Main serve exit")
		}

		got := snapshotAlerts()
		if len(got) != 3 {
			t.Fatalf("got %d alerts, want 3: %v", len(got), got)
		}
		// Per-index order checks kill swapped --question-age/--merge-age and ignored Env.Zone (finding 1.2).
		if !strings.Contains(got[0], "wf-spec") || !strings.Contains(got[0], wantClock) {
			t.Fatalf("alerts[0] = %q, want stall naming wf-spec and local time %s", got[0], wantClock)
		}
		if !strings.Contains(got[1], "Blocking question 1") || !strings.Contains(got[1], "5 min") {
			t.Fatalf("alerts[1] = %q, want Blocking question 1 at 5 min", got[1])
		}
		if !strings.Contains(got[2], "Merge request waiting: B (walden-factory)") || !strings.Contains(got[2], "10 min") {
			t.Fatalf("alerts[2] = %q, want Merge request waiting: B (walden-factory) at 10 min", got[2])
		}
	})
}

func snapshotDirEntries(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if info.IsDir() {
			snap[rel] = "dir"
		} else {
			raw, _ := os.ReadFile(path)
			snap[rel] = fmt.Sprintf("file:%d:%s", len(raw), string(raw))
		}
		return nil
	})
	return snap
}

func isolatedServeChildEnv(t *testing.T, fakeBin string, extra ...string) []string {
	t.Helper()
	scratch := t.TempDir()
	home := filepath.Join(scratch, "home")
	claude := filepath.Join(scratch, "claude")
	xdg := filepath.Join(scratch, "xdg")
	lockDir := filepath.Join(scratch, "locks")
	for _, d := range []string{home, claude, xdg, lockDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	base := []string{
		"HOME=" + home,
		"CLAUDE_CONFIG_DIR=" + claude,
		"XDG_STATE_HOME=" + xdg,
		"LOCK_DIR=" + lockDir,
		"PATH=" + fakeBin + ":" + os.Getenv("PATH"),
	}
	base = append(base, extra...)
	return serveChildEnv(base...)
}

func writeFakeHerdrForDetach(t *testing.T, logPath, waitPIDFile string) string {
	t.Helper()
	binDir := t.TempDir()
	script := filepath.Join(binDir, "herdr")
	body := fmt.Sprintf(`#!/bin/sh
if [ -n %q ]; then
  printf '%%s\n' "$*" >> %q
fi
if [ "$1" = "agent" ] && [ "$2" = "list" ]; then
  printf '{"result":{"agents":[]}}\n'
  exit 0
fi
if [ "$1" = "agent" ] && [ "$2" = "get" ]; then
  printf '{"result":{"agent":{"name":"%%s","pane_id":"w1:p1","agent_status":"working","state_change_seq":1}}}\n' "$3"
  exit 0
fi
if [ "$1" = "agent" ] && [ "$2" = "wait" ]; then
  if [ -n %q ]; then
    printf '%%d\n' "$$" > %q.tmp && mv %q.tmp %q
  fi
  exec sleep 60
fi
printf '{"result":{"agents":[]}}\n'
exit 0
`, logPath, logPath, waitPIDFile, waitPIDFile, waitPIDFile, waitPIDFile)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return binDir
}

func parseServeLinePID(t *testing.T, line, prefix string) int {
	t.Helper()
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, prefix) || !strings.HasSuffix(trimmed, ")") {
		t.Fatalf("unexpected line %q, want prefix %q and trailing ')'", line, prefix)
	}
	numStr := strings.TrimSuffix(strings.TrimPrefix(trimmed, prefix), ")")
	pid, err := strconv.Atoi(numStr)
	if err != nil || pid <= 0 {
		t.Fatalf("invalid pid in %q: %v", line, err)
	}
	return pid
}

func TestServeCLI_R1_AC5_CallerAndStateRefusalsAllModes(t *testing.T) {
	serveScrubEnv(t)

	t.Run("agent_pane_refused_all_modes", func(t *testing.T) {
		dir := newServeCLIFactory(t)
		if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("wf-spec\tw1:p2\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		before := snapshotDirEntries(t, dir)
		t.Setenv("HERDR_PANE_ID", "w1:p2")

		for _, args := range [][]string{
			{"serve", "--factory", dir},
			{"serve", "--detach", "--factory", dir},
			{"serve", "--stop", "--factory", dir},
		} {
			var out, errOut bytes.Buffer
			code := Main(Env{
				Args:   args,
				Stdout: &out,
				Stderr: &errOut,
				Exe:    filepath.Join(dir, "bin", "factory"),
				Herdr:  &herdrtest.Fake{},
			})
			if code != 1 {
				t.Fatalf("args=%v exit=%d, want 1 (stdout=%q stderr=%q)", args, code, out.String(), errOut.String())
			}
			if out.Len() != 0 {
				t.Fatalf("args=%v expected empty stdout, got %q", args, out.String())
			}
			if !strings.Contains(errOut.String(), "wf-spec") {
				t.Fatalf("args=%v stderr=%q, want mention of wf-spec", args, errOut.String())
			}
			if after := snapshotDirEntries(t, dir); !reflect.DeepEqual(before, after) {
				t.Fatalf("args=%v modified factory files", args)
			}
		}
	})

	t.Run("foreign_pane_refused_all_modes", func(t *testing.T) {
		dir := newServeCLIFactory(t)
		if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("wf-spec\tw1:p2\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		before := snapshotDirEntries(t, dir)
		t.Setenv("HERDR_PANE_ID", "w9:p9")
		fk := &herdrtest.Fake{
			List: []herdr.Agent{{Name: "other-agent", PaneID: "w9:p9", Status: "working"}},
		}

		for _, args := range [][]string{
			{"serve", "--factory", dir},
			{"serve", "--detach", "--factory", dir},
			{"serve", "--stop", "--factory", dir},
		} {
			var out, errOut bytes.Buffer
			code := Main(Env{
				Args:   args,
				Stdout: &out,
				Stderr: &errOut,
				Exe:    filepath.Join(dir, "bin", "factory"),
				Herdr:  fk,
			})
			if code != 1 {
				t.Fatalf("args=%v exit=%d, want 1 (stdout=%q stderr=%q)", args, code, out.String(), errOut.String())
			}
			if out.Len() != 0 {
				t.Fatalf("args=%v expected empty stdout, got %q", args, out.String())
			}
			if !strings.Contains(errOut.String(), "state/panes.tsv") {
				t.Fatalf("args=%v stderr=%q, want mention of state/panes.tsv", args, errOut.String())
			}
			if after := snapshotDirEntries(t, dir); !reflect.DeepEqual(before, after) {
				t.Fatalf("args=%v modified factory files", args)
			}
		}
	})

	t.Run("missing_state_dir_refused_foreground_and_detach", func(t *testing.T) {
		dir := t.TempDir()
		before := snapshotDirEntries(t, dir)

		for _, args := range [][]string{
			{"serve", "--factory", dir},
			{"serve", "--detach", "--factory", dir},
		} {
			var out, errOut bytes.Buffer
			code := Main(Env{
				Args:   args,
				Stdout: &out,
				Stderr: &errOut,
				Exe:    filepath.Join(dir, "bin", "factory"),
				Herdr:  &herdrtest.Fake{},
			})
			if code != 1 {
				t.Fatalf("args=%v exit=%d, want 1 (stdout=%q stderr=%q)", args, code, out.String(), errOut.String())
			}
			if out.Len() != 0 {
				t.Fatalf("args=%v expected empty stdout, got %q", args, out.String())
			}
			if !strings.Contains(errOut.String(), "state/") {
				t.Fatalf("args=%v stderr=%q, want mention of state/", args, errOut.String())
			}
			if after := snapshotDirEntries(t, dir); !reflect.DeepEqual(before, after) {
				t.Fatalf("args=%v modified factory files", args)
			}
		}
	})
}

func TestServeCLI_R1_AC7_StopFlagConflicts(t *testing.T) {
	serveScrubEnv(t)
	dir := newServeCLIFactory(t)
	before := snapshotDirEntries(t, dir)

	cases := [][]string{
		{"serve", "--stop", "--detach", "--factory", dir},
		{"serve", "--stop", "--interval", "1", "--factory", dir},
		{"serve", "--stop", "--sample-interval", "10", "--factory", dir},
		{"serve", "--stop", "--stall", "10", "--factory", dir},
		{"serve", "--stop", "--question-age", "10", "--factory", dir},
		{"serve", "--stop", "--merge-age", "10", "--factory", dir},
	}
	for _, args := range cases {
		var out, errOut bytes.Buffer
		code := Main(Env{
			Args:   args,
			Stdout: &out,
			Stderr: &errOut,
			Exe:    filepath.Join(dir, "bin", "factory"),
			Herdr:  &herdrtest.Fake{},
		})
		if code != 2 {
			t.Fatalf("args=%v exit=%d, want 2 (stdout=%q stderr=%q)", args, code, out.String(), errOut.String())
		}
		if out.Len() != 0 {
			t.Fatalf("args=%v expected empty stdout, got %q", args, out.String())
		}
		if !strings.Contains(errOut.String(), "usage: factory serve") {
			t.Fatalf("args=%v stderr=%q, want usage", args, errOut.String())
		}
		if after := snapshotDirEntries(t, dir); !reflect.DeepEqual(before, after) {
			t.Fatalf("args=%v touched factory files", args)
		}
	}
}

func TestServeCLI_R1_AC8_DetachAndStopRealProcess(t *testing.T) {
	serveScrubEnv(t)
	bin := buildServeBinary(t)

	t.Run("telemetry_disabled_detach_stop_and_restart", func(t *testing.T) {
		dir := newServeCLIFactory(t)
		stateDir := filepath.Join(dir, "state")
		fakeBin := writeFakeHerdrForDetach(t, "", "")
		env := isolatedServeChildEnv(t, fakeBin)

		runCmd := func(args ...string) (string, string, error) {
			cmd := exec.Command(bin, args...)
			cmd.Env = env
			var out, errOut bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &errOut
			err := cmd.Run()
			return out.String(), errOut.String(), err
		}

		stdout, stderr, err := runCmd("serve", "--detach", "--factory", dir)
		if err != nil {
			t.Fatalf("serve --detach failed: %v (stdout=%q stderr=%q)", err, stdout, stderr)
		}
		pid1 := parseServeLinePID(t, stdout, "serve: started (pid ")
		t.Cleanup(func() {
			_ = syscall.Kill(pid1, syscall.SIGKILL)
		})

		pgid, gerr := syscall.Getpgid(pid1)
		if gerr != nil || pgid != pid1 {
			t.Fatalf("detached pid %d not in own session/pgid: pgid=%d err=%v", pid1, pgid, gerr)
		}
		if !serve.ProbeServe(stateDir) {
			t.Fatalf("state/serve.lock not held by pid %d", pid1)
		}
		if got := serve.ReadServePID(stateDir); got != pid1 {
			t.Fatalf("state/serve.pid=%d, want %d", got, pid1)
		}
		wantLog := fmt.Sprintf("serve: running (pid %d)", pid1)
		serveWaitUntil(t, func() bool {
			logRaw, lerr := os.ReadFile(filepath.Join(stateDir, "serve.log"))
			return lerr == nil && strings.Contains(string(logRaw), wantLog)
		}, "state/serve.log startup line")
		if _, terr := os.Stat(filepath.Join(stateDir, "telemetry")); !errors.Is(terr, os.ErrNotExist) {
			t.Fatalf("state/telemetry must remain absent when disabled: %v", terr)
		}

		stopOut, stopErr, err := runCmd("serve", "--stop", "--factory", dir)
		if err != nil {
			t.Fatalf("serve --stop failed: %v (stdout=%q stderr=%q)", err, stopOut, stopErr)
		}
		wantStop := fmt.Sprintf("serve: stopped (pid %d)\n", pid1)
		if stopOut != wantStop {
			t.Fatalf("stop stdout=%q, want %q", stopOut, wantStop)
		}
		if serve.ProbeServe(stateDir) {
			t.Fatalf("serve.lock still held after --stop")
		}
		if _, perr := os.Stat(filepath.Join(stateDir, "serve.pid")); !errors.Is(perr, os.ErrNotExist) {
			t.Fatalf("serve.pid still exists after --stop: %v", perr)
		}
		if _, terr := os.Stat(filepath.Join(stateDir, "telemetry")); !errors.Is(terr, os.ErrNotExist) {
			t.Fatalf("state/telemetry must remain absent after --stop: %v", terr)
		}

		// Restart after clean stop proves tryLockServe unlocks before spawning child.
		stdout2, stderr2, err := runCmd("serve", "--detach", "--factory", dir)
		if err != nil {
			t.Fatalf("second serve --detach failed: %v (stdout=%q stderr=%q)", err, stdout2, stderr2)
		}
		pid2 := parseServeLinePID(t, stdout2, "serve: started (pid ")
		t.Cleanup(func() {
			_ = syscall.Kill(pid2, syscall.SIGKILL)
		})
		if pid2 == pid1 {
			t.Fatalf("expected new pid on restart, got same pid %d", pid2)
		}
		if !serve.ProbeServe(stateDir) {
			t.Fatalf("serve.lock not held after restart")
		}
		if out2, err2, sErr := runCmd("serve", "--stop", "--factory", dir); sErr != nil {
			t.Fatalf("second serve --stop failed: %v (stdout=%q stderr=%q)", sErr, out2, err2)
		}
	})

	t.Run("telemetry_enabled_inflight_export_stop", func(t *testing.T) {
		dir := newServeCLIFactory(t)
		stateDir := filepath.Join(dir, "state")
		telDir := filepath.Join(stateDir, "telemetry")
		if err := os.MkdirAll(telDir, 0o755); err != nil {
			t.Fatal(err)
		}
		sigEv := `{"seq":2,"at":"2026-12-11T20:01:00.000Z","actor":"wf-orchestrator","type":"signal","item":null,"ref":null,"data":{"fact":"detach stop test","source":"test"},"text":""}` + "\n"
		ef, err := os.OpenFile(filepath.Join(dir, "board", "events.jsonl"), os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = ef.WriteString(sigEv)
		_ = ef.Close()

		spoolLine := `{"v":1,"kind":"log","time":1765483260.0,"body":"hello","severity":"INFO","attrs":{"event.name":"operator.notify","notify.channel":"bell"}}` + "\n"
		if err := os.WriteFile(filepath.Join(telDir, "events.jsonl"), []byte(spoolLine), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stateDir, "panes.tsv"), []byte("wf-spec\tw1:p1\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		col := telemetrytest.NewCollector(t)
		logStarted := make(chan struct{}, 1)
		release := make(chan struct{})
		var releaseOnce sync.Once
		unblock := func() { releaseOnce.Do(func() { close(release) }) }
		t.Cleanup(unblock)

		col.SetOnRequest(func(rec telemetrytest.RecordedRequest) {
			if strings.HasSuffix(rec.Path, "/v1/logs") {
				select {
				case logStarted <- struct{}{}:
				default:
				}
				<-release
			}
		})

		waitPIDFile := filepath.Join(t.TempDir(), "herdr-wait.pid")
		fakeBin := writeFakeHerdrForDetach(t, "", waitPIDFile)
		env := isolatedServeChildEnv(t, fakeBin, "OTEL_EXPORTER_OTLP_ENDPOINT="+col.URL)

		startCmd := exec.Command(bin, "serve", "--detach", "--factory", dir)
		startCmd.Env = env
		var startOut, startErr bytes.Buffer
		startCmd.Stdout = &startOut
		startCmd.Stderr = &startErr
		if err := startCmd.Run(); err != nil {
			t.Fatalf("serve --detach (enabled) failed: %v (stdout=%q stderr=%q)", err, startOut.String(), startErr.String())
		}
		pid := parseServeLinePID(t, startOut.String(), "serve: started (pid ")
		t.Cleanup(func() {
			unblock()
			_ = syscall.Kill(pid, syscall.SIGKILL)
			if p := readPIDFile(waitPIDFile); p > 0 {
				_ = syscall.Kill(p, syscall.SIGKILL)
			}
		})

		if !serve.ProbeServe(stateDir) || serve.ReadServePID(stateDir) != pid {
			t.Fatalf("serve.lock/pid mismatch for pid %d", pid)
		}
		if !telemetry.ProbeDaemon(telDir) || telemetry.ReadPID(telDir) != pid {
			t.Fatalf("daemon.lock/pid mismatch for pid %d (got pid=%d)", pid, telemetry.ReadPID(telDir))
		}

		select {
		case <-logStarted:
		case <-time.After(10 * time.Second): // clock-bound
			t.Fatalf("timed out waiting for in-flight /v1/logs request")
		}
		var herdrPID int
		serveWaitUntil(t, func() bool {
			herdrPID = readPIDFile(waitPIDFile)
			return herdrPID > 0
		}, "fake herdr wait pid")

		stopDone := make(chan struct{})
		var (
			stopOut, stopErr bytes.Buffer
			stopRunErr       error
		)
		go func() {
			defer close(stopDone)
			cmd := exec.Command(bin, "serve", "--stop", "--factory", dir)
			cmd.Env = env
			cmd.Stdout = &stopOut
			cmd.Stderr = &stopErr
			stopRunErr = cmd.Run()
		}()

		// SIGTERM from serve --stop kills fake herdr child while /v1/logs is still held.
		serveWaitUntil(t, func() bool {
			return errors.Is(syscall.Kill(herdrPID, 0), syscall.ESRCH)
		}, "fake herdr child exit while /v1/logs held")

		// serve --stop must still be waiting for the in-flight export to finish.
		select {
		case <-stopDone:
			t.Fatalf("serve --stop returned while in-flight /v1/logs was still blocked (out=%q err=%q)", stopOut.String(), stopErr.String())
		default:
		}

		unblock()
		select {
		case <-stopDone:
		case <-time.After(10 * time.Second): // clock-bound
			t.Fatalf("serve --stop did not finish after unblocking collector")
		}
		if stopRunErr != nil {
			t.Fatalf("serve --stop failed: %v (stdout=%q stderr=%q)", stopRunErr, stopOut.String(), stopErr.String())
		}
		wantStop := fmt.Sprintf("serve: stopped (pid %d)\n", pid)
		if stopOut.String() != wantStop {
			t.Fatalf("stop stdout=%q, want %q", stopOut.String(), wantStop)
		}
		if serve.ProbeServe(stateDir) || telemetry.ProbeDaemon(telDir) {
			t.Fatalf("locks still held after --stop")
		}
		if _, err := os.Stat(filepath.Join(stateDir, "serve.pid")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("serve.pid still exists: %v", err)
		}
		if _, err := os.Stat(filepath.Join(telDir, "daemon.pid")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("daemon.pid still exists: %v", err)
		}
		for _, sp := range col.Spans() {
			name, _ := sp["name"].(string)
			if name == "factory.round" || name == "factory.item" {
				t.Fatalf("unexpected premature root span %q on --stop", name)
			}
		}
	})

	t.Run("assistant_pane_herdr_pane_id_stripped", func(t *testing.T) {
		dir := newServeCLIFactory(t)
		herdrLog := filepath.Join(t.TempDir(), "herdr.log")
		fakeBin := writeFakeHerdrForDetach(t, herdrLog, "")
		env := isolatedServeChildEnv(t, fakeBin, "HERDR_PANE_ID=w1:p0")

		cmd := exec.Command(bin, "serve", "--detach", "--factory", dir)
		cmd.Env = env
		var out, errOut bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errOut
		if err := cmd.Run(); err != nil {
			t.Fatalf("serve --detach from assistant pane failed: %v (stdout=%q stderr=%q)", err, out.String(), errOut.String())
		}
		pid := parseServeLinePID(t, out.String(), "serve: started (pid ")
		t.Cleanup(func() {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		})

		rawLog, err := os.ReadFile(herdrLog)
		if err != nil {
			t.Fatalf("read herdr log: %v", err)
		}
		listCalls := 0
		for _, line := range strings.Split(strings.TrimSpace(string(rawLog)), "\n") {
			if strings.HasPrefix(line, "agent list") {
				listCalls++
			}
		}
		if listCalls != 1 {
			t.Fatalf("expected exactly 1 'agent list' call (parent caller check only), got %d:\n%s", listCalls, string(rawLog))
		}

		stopCmd := exec.Command(bin, "serve", "--stop", "--factory", dir)
		stopCmd.Env = isolatedServeChildEnv(t, fakeBin)
		if sout, serr := stopCmd.CombinedOutput(); serr != nil {
			t.Fatalf("serve --stop failed: %v\n%s", serr, sout)
		}
	})
}

func TestServeCLI_R1_AC9_DetachIdempotent(t *testing.T) {
	serveScrubEnv(t)
	bin := buildServeBinary(t)
	dir := newServeCLIFactory(t)
	stateDir := filepath.Join(dir, "state")
	fakeBin := writeFakeHerdrForDetach(t, "", "")
	env := isolatedServeChildEnv(t, fakeBin)

	runCmd := func(args ...string) (string, string, error) {
		cmd := exec.Command(bin, args...)
		cmd.Env = env
		var out, errOut bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errOut
		err := cmd.Run()
		return out.String(), errOut.String(), err
	}

	out1, err1, err := runCmd("serve", "--detach", "--factory", dir)
	if err != nil {
		t.Fatalf("first serve --detach failed: %v (stdout=%q stderr=%q)", err, out1, err1)
	}
	pid := parseServeLinePID(t, out1, "serve: started (pid ")
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	})

	out2, err2, err := runCmd("serve", "--detach", "--factory", dir)
	if err != nil {
		t.Fatalf("second serve --detach failed: %v (stdout=%q stderr=%q)", err, out2, err2)
	}
	want2 := fmt.Sprintf("serve: already running (pid %d)\n", pid)
	if out2 != want2 {
		t.Fatalf("second stdout=%q, want %q", out2, want2)
	}
	if serve.ReadServePID(stateDir) != pid {
		t.Fatalf("serve.pid changed: got %d, want %d", serve.ReadServePID(stateDir), pid)
	}

	if err := os.Remove(filepath.Join(stateDir, "serve.pid")); err != nil {
		t.Fatal(err)
	}
	out3, err3, err := runCmd("serve", "--detach", "--factory", dir)
	if err != nil {
		t.Fatalf("third serve --detach (missing pid) failed: %v (stdout=%q stderr=%q)", err, out3, err3)
	}
	if out3 != "serve: already running (pid unknown)\n" {
		t.Fatalf("third stdout=%q, want %q", out3, "serve: already running (pid unknown)\n")
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("original serve pid %d not alive: %v", pid, err)
	}

	// Restore serve.pid and stop cleanly.
	if err := serve.WriteAtomic(stateDir, "serve.pid", []byte(fmt.Sprintf("%d\n", pid))); err != nil {
		t.Fatal(err)
	}
	if sout, serr, err := runCmd("serve", "--stop", "--factory", dir); err != nil {
		t.Fatalf("serve --stop failed: %v (stdout=%q stderr=%q)", err, sout, serr)
	}
}

func TestServeCLI_R1_AC10_DetachDaemonConflict(t *testing.T) {
	serveScrubEnv(t)
	bin := buildServeBinary(t)
	dir := newServeCLIFactory(t)
	stateDir := filepath.Join(dir, "state")
	telDir := filepath.Join(stateDir, "telemetry")
	col := telemetrytest.NewCollector(t)
	fakeBin := writeFakeHerdrForDetach(t, "", "")
	env := isolatedServeChildEnv(t, fakeBin, "OTEL_EXPORTER_OTLP_ENDPOINT="+col.URL)

	runCmd := func(args ...string) (string, string, error) {
		cmd := exec.Command(bin, args...)
		cmd.Env = env
		var out, errOut bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errOut
		err := cmd.Run()
		return out.String(), errOut.String(), err
	}

	dOut, dErr, err := runCmd("telemetry", "daemon", "--factory", dir)
	if err != nil {
		t.Fatalf("telemetry daemon start failed: %v (stdout=%q stderr=%q)", err, dOut, dErr)
	}
	daemonPID := telemetry.ReadPID(telDir)
	if daemonPID <= 0 {
		t.Fatalf("expected positive daemon pid, got %d", daemonPID)
	}
	t.Cleanup(func() {
		_, _, _ = runCmd("telemetry", "stop", "--factory", dir)
		_ = syscall.Kill(daemonPID, syscall.SIGKILL)
	})

	sOut, sErr, err := runCmd("serve", "--detach", "--factory", dir)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("expected exit 1 on daemon conflict, got err=%v stdout=%q stderr=%q", err, sOut, sErr)
	}
	if sOut != "" {
		t.Fatalf("expected empty stdout, got %q", sOut)
	}
	if !strings.Contains(sErr, strconv.Itoa(daemonPID)) || !strings.Contains(sErr, "factory telemetry stop") {
		t.Fatalf("stderr=%q, want daemon pid %d and 'factory telemetry stop'", sErr, daemonPID)
	}
	if serve.ProbeServe(stateDir) || serve.ReadServePID(stateDir) != 0 {
		t.Fatalf("serve.lock/pid must remain clean after conflict")
	}
	if !telemetry.ProbeDaemon(telDir) {
		t.Fatalf("standalone daemon was disturbed")
	}
}

func TestServeCLI_R1_AC12_StopNotRunningCLI(t *testing.T) {
	serveScrubEnv(t)
	bin := buildServeBinary(t)
	fakeBin := writeFakeHerdrForDetach(t, "", "")
	env := isolatedServeChildEnv(t, fakeBin)

	runStop := func(dir string) (string, string, error) {
		cmd := exec.Command(bin, "serve", "--stop", "--factory", dir)
		cmd.Env = env
		var out, errOut bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errOut
		err := cmd.Run()
		return out.String(), errOut.String(), err
	}

	// Folder without state/
	noStateDir := t.TempDir()
	out, errOut, err := runStop(noStateDir)
	if err != nil {
		t.Fatalf("serve --stop without state/ failed: %v (stderr=%q)", err, errOut)
	}
	if out != "serve: not running\n" {
		t.Fatalf("stdout=%q, want %q", out, "serve: not running\n")
	}
	if _, serr := os.Stat(filepath.Join(noStateDir, "state")); !errors.Is(serr, os.ErrNotExist) {
		t.Fatalf("state/ must not be created: %v", serr)
	}

	// Folder with state/ and stale serve.pid
	staleDir := newServeCLIFactory(t)
	stateDir := filepath.Join(staleDir, "state")
	if err := os.WriteFile(filepath.Join(stateDir, "serve.pid"), []byte("999999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out2, errOut2, err := runStop(staleDir)
	if err != nil {
		t.Fatalf("serve --stop with stale pid failed: %v (stderr=%q)", err, errOut2)
	}
	if out2 != "serve: not running\n" {
		t.Fatalf("stdout=%q, want %q", out2, "serve: not running\n")
	}
	if _, perr := os.Stat(filepath.Join(stateDir, "serve.pid")); !errors.Is(perr, os.ErrNotExist) {
		t.Fatalf("stale serve.pid must be removed: %v", perr)
	}
	if _, lerr := os.Stat(filepath.Join(stateDir, "serve.lock")); !errors.Is(lerr, os.ErrNotExist) {
		t.Fatalf("serve.lock must not be created: %v", lerr)
	}
	if _, terr := os.Stat(filepath.Join(stateDir, "telemetry")); !errors.Is(terr, os.ErrNotExist) {
		t.Fatalf("state/telemetry must not be created: %v", terr)
	}
}

func TestServeCLI_R1_AC13_StopUnreadablePIDCLI(t *testing.T) {
	serveScrubEnv(t)
	dir := newServeCLIFactory(t)
	stateDir := filepath.Join(dir, "state")

	lk, err := serve.AcquireLock(dir)
	if err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	defer lk.Release()

	if err := os.Remove(filepath.Join(stateDir, "serve.pid")); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	code := Main(Env{
		Args:   []string{"serve", "--stop", "--factory", dir},
		Stdout: &out,
		Stderr: &errOut,
		Exe:    filepath.Join(dir, "bin", "factory"),
		Herdr:  &herdrtest.Fake{},
	})
	if code != 1 {
		t.Fatalf("exit=%d, want 1 (stdout=%q stderr=%q)", code, out.String(), errOut.String())
	}
	if out.Len() != 0 {
		t.Fatalf("expected empty stdout, got %q", out.String())
	}
	if !strings.Contains(errOut.String(), "unknown") {
		t.Fatalf("stderr=%q, want mention of unknown pid", errOut.String())
	}
}

func TestServeCLI_R3_AC13_StartupRaceRealProcess(t *testing.T) {
	serveScrubEnv(t)
	bin := buildServeBinary(t)

	dir := newServeCLIFactory(t)
	if err := os.MkdirAll(filepath.Join(dir, "roles"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"orchestrator", "spec", "tester"} {
		if err := os.WriteFile(filepath.Join(dir, "roles", role+".md"), []byte("# "+role+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	team := strings.Join([]string{
		"wf-orchestrator\torchestrator\tpi",
		"wf-spec\tspec\tpi",
		"#off wf-tester\ttester\tpi",
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(team), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("AGENT_PREFIX=wf-\nTAB_LABEL=wf-cli-race\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bin, filepath.Join(dir, "bin", "factory")); err != nil {
		t.Fatal(err)
	}

	fakeBin := t.TempDir()
	fakeState := t.TempDir()
	callLog := filepath.Join(t.TempDir(), "herdr-calls.log")
	isolatedHome := t.TempDir()

	fakeHerdrScript := `#!/bin/sh
s="$FAKE_HERDR_STATE"
caller="${FAKE_HERDR_CALLER:-unknown}"
if [ -n "${FAKE_HERDR_LOG:-}" ]; then
  printf '%s %s\n' "$caller" "$*" >> "$FAKE_HERDR_LOG"
fi

if [ "$1" = "agent" ] && [ "$2" = "list" ]; then
  printf '{"result":{"agents":['
  first=1
  for lf in "$s"/*.live; do
    [ -f "$lf" ] || continue
    aname=$(basename "$lf" .live)
    apane=$(cat "$lf")
    if [ "$first" -eq 0 ]; then
      printf ','
    fi
    first=0
    printf '{"name":"%s","pane_id":"%s","agent_status":"idle","state_change_seq":1}' "$aname" "$apane"
  done
  printf ']}}\n'
  exit 0
fi

if [ "$1" = "tab" ] && [ "$2" = "create" ]; then
  printf '1\n' > "$s/pane.seq"
  printf 'w1:p1\n' > "$s/panes.list"
  printf '{"result":{"tab":{"tab_id":"t1"},"root_pane":{"pane_id":"w1:p1"}}}\n'
  exit 0
fi

if [ "$1" = "pane" ] && [ "$2" = "layout" ]; then
  printf '{"result":{"layout":{"panes":['
  first=1
  if [ -f "$s/panes.list" ]; then
    while IFS= read -r pid; do
      [ -n "$pid" ] || continue
      if [ "$first" -eq 0 ]; then
        printf ','
      fi
      first=0
      printf '{"pane_id":"%s","rect":{"width":240,"height":60}}' "$pid"
    done < "$s/panes.list"
  fi
  printf ']}}}\n'
  exit 0
fi

if [ "$1" = "pane" ] && [ "$2" = "split" ]; then
  seq=1
  if [ -f "$s/pane.seq" ]; then
    seq=$(cat "$s/pane.seq")
  fi
  seq=$((seq + 1))
  printf '%d\n' "$seq" > "$s/pane.seq"
  newpane="w1:p$seq"
  printf '%s\n' "$newpane" >> "$s/panes.list"
  printf '{"result":{"pane":{"pane_id":"%s"}}}\n' "$newpane"
  exit 0
fi

if [ "$1" = "agent" ] && [ "$2" = "get" ]; then
  name="$3"
  if [ -f "$s/$name.live" ]; then
    pane=$(cat "$s/$name.live")
    printf '{"result":{"agent":{"name":"%s","pane_id":"%s","agent_status":"idle","state_change_seq":1}}}\n' "$name" "$pane"
    exit 0
  fi
  printf '1\n' > "$s/$name.notfound.tmp" && mv "$s/$name.notfound.tmp" "$s/$name.notfound"
  printf '{"error":{"code":"agent_not_found"}}\n' >&2
  exit 1
fi

if [ "$1" = "agent" ] && [ "$2" = "start" ]; then
  name="$3"
  shift 3
  pane=""
  while [ "$#" -gt 0 ]; do
    if [ "$1" = "--pane" ] && [ "$#" -ge 2 ]; then
      pane="$2"
      shift 2
      continue
    fi
    shift
  done
  i=0
  while [ ! -f "$s/$name.notfound" ] && [ "$i" -lt 400 ]; do
    sleep 0.02
    i=$((i + 1))
  done
  if [ ! -f "$s/$name.notfound" ]; then
    printf 'barrier timed out waiting for %s.notfound\n' "$name" >&2
    exit 1
  fi
  printf '%s\n' "$pane" > "$s/$name.live.tmp" && mv "$s/$name.live.tmp" "$s/$name.live"
  exit 0
fi

if [ "$1" = "agent" ] && [ "$2" = "wait" ]; then
  name="$3"
  printf '%d\n' "$$" > "$s/$name.waitpid.tmp" && mv "$s/$name.waitpid.tmp" "$s/$name.waitpid"
  exec sleep 60
fi

if [ "$1" = "agent" ] && [ "$2" = "prompt" ]; then
  exit 0
fi

printf '{"result":{}}\n'
exit 0
`
	if err := os.WriteFile(filepath.Join(fakeBin, "herdr"), []byte(fakeHerdrScript), 0o755); err != nil {
		t.Fatalf("write fake herdr: %v", err)
	}

	baseEnv := func(caller string, extra ...string) []string {
		args := []string{
			"PATH=" + fakeBin + ":" + os.Getenv("PATH"),
			"HOME=" + isolatedHome,
			"CLAUDE_CONFIG_DIR=",
			"FAKE_HERDR_STATE=" + fakeState,
			"FAKE_HERDR_LOG=" + callLog,
			"FAKE_HERDR_CALLER=" + caller,
			"OTEL_SDK_DISABLED=true",
			"FACTORY_NOTIFY_SILENT=1",
		}
		args = append(args, extra...)
		return serveChildEnv(args...)
	}

	// Start real compiled bin/factory serve.
	serveCmd := exec.Command(bin, "serve", "--factory", dir)
	serveCmd.Env = baseEnv("serve")
	serveStdout, err := serveCmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var serveStderr serveSafeBuf
	serveCmd.Stderr = &serveStderr
	if err := serveCmd.Start(); err != nil {
		t.Fatalf("start serve: %v", err)
	}
	wantAgents := []string{"wf-orchestrator", "wf-spec", "wf-tester"}
	t.Cleanup(func() {
		if serveCmd.Process != nil {
			_ = serveCmd.Process.Kill()
			_ = serveCmd.Wait()
		}
		for _, name := range wantAgents {
			if p := readPIDFile(filepath.Join(fakeState, name+".waitpid")); p > 0 {
				_ = syscall.Kill(p, syscall.SIGKILL)
			}
		}
	})

	startLine := readFirstLine(t, serveStdout)
	if !strings.HasPrefix(startLine, "serve: running (pid ") {
		t.Fatalf("unexpected serve startup line: %q (stderr=%q)", startLine, serveStderr.String())
	}

	// Run real bin/factory agents up with FAKE_HERDR_CALLER=agents.
	upCmd := exec.Command(bin, "agents", "up", "--factory", dir)
	upCmd.Env = baseEnv("agents", "HERDR_ENV=1", "HERDR_WORKSPACE_ID=ws-1")
	if out, err := upCmd.CombinedOutput(); err != nil {
		t.Fatalf("agents up failed: %v\noutput:\n%s\nserve stderr:\n%s", err, string(out), serveStderr.String())
	}

	// Run real bin/factory agents add tester with FAKE_HERDR_CALLER=agents.
	addCmd := exec.Command(bin, "agents", "add", "tester", "--factory", dir)
	addCmd.Env = baseEnv("agents", "HERDR_ENV=1", "HERDR_WORKSPACE_ID=ws-1")
	if out, err := addCmd.CombinedOutput(); err != nil {
		t.Fatalf("agents add tester failed: %v\noutput:\n%s\nserve stderr:\n%s", err, string(out), serveStderr.String())
	}

	// Wait for every started agent (including wf-tester) to reach herdr agent wait.
	waitPIDs := make(map[string]int, len(wantAgents))
	for _, name := range wantAgents {
		wpPath := filepath.Join(fakeState, name+".waitpid")
		serveWaitUntil(t, func() bool {
			p := readPIDFile(wpPath)
			if p > 0 {
				waitPIDs[name] = p
				return true
			}
			return false
		}, "fake herdr agent wait PID for "+name)
	}

	// Send SIGTERM to serve and verify clean exit 0.
	if err := serveCmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM to serve: %v", err)
	}
	if err := serveCmd.Wait(); err != nil {
		t.Fatalf("serve exit after SIGTERM: %v (stderr=%q)", err, serveStderr.String())
	}

	// Verify zero surviving fake herdr child processes.
	for _, name := range wantAgents {
		pid := waitPIDs[name]
		serveWaitUntil(t, func() bool {
			return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
		}, fmt.Sprintf("fake herdr child %s (pid %d) ESRCH", name, pid))
	}

	// Verify zero Herdr warnings on serve stderr.
	if got := serveStderr.String(); got != "" {
		t.Fatalf("expected empty serve stderr, got %q", got)
	}

	// Inspect tagged fake herdr call log.
	logRaw, err := os.ReadFile(callLog)
	if err != nil {
		t.Fatalf("read herdr call log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(logRaw)), "\n")
	serveGets := make(map[string]int)
	serveWaits := make(map[string]int)
	for _, line := range lines {
		if strings.HasPrefix(line, "serve agent list") {
			t.Fatalf("unexpected serve agent list call in log:\n%s", string(logRaw))
		}
		fields := strings.Fields(line)
		if len(fields) >= 4 && fields[0] == "serve" && fields[1] == "agent" {
			switch fields[2] {
			case "get":
				serveGets[fields[3]]++
			case "wait":
				serveWaits[fields[3]]++
			}
		}
	}
	for _, name := range wantAgents {
		if _, err := os.Stat(filepath.Join(fakeState, name+".notfound")); err != nil {
			t.Fatalf("agent %s did not hit initial agent_not_found barrier: %v", name, err)
		}
		if serveGets[name] < 2 {
			t.Fatalf("expected >= 2 serve agent get calls (notfound + live) for %s, got %d\nlog:\n%s", name, serveGets[name], string(logRaw))
		}
		if serveWaits[name] < 1 {
			t.Fatalf("expected >= 1 serve agent wait call for %s, got %d\nlog:\n%s", name, serveWaits[name], string(logRaw))
		}
	}

	// Verify state/serve-watch.json records last: "idle" and non-nil spell for every started agent including wf-tester.
	rawWatch, err := os.ReadFile(filepath.Join(dir, "state", "serve-watch.json"))
	if err != nil {
		t.Fatalf("read state/serve-watch.json: %v", err)
	}
	ws, err := serve.ReadWatchState(rawWatch)
	if err != nil {
		t.Fatalf("parse state/serve-watch.json: %v\nraw=%s", err, string(rawWatch))
	}
	for _, name := range wantAgents {
		ag := ws.Agents[name]
		if ag == nil || ag.Last != "idle" || ag.Spell == nil {
			t.Fatalf("expected last=idle and non-nil spell for %s in serve-watch.json, got %+v\nraw=%s", name, ag, string(rawWatch))
		}
	}
}
