package cli

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

func marshalEvent(t *testing.T, seq int64, at, actor, typ string, item *string, data map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(board.Event{
		Seq: seq, At: at, Actor: actor, Type: typ, Item: item, Data: raw,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func strPtrCLI(s string) *string { return &s }

func makeStatusFactory(t *testing.T, roundName, team string) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"board", "state", "bin"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(team), 0o644); err != nil {
		t.Fatal(err)
	}
	locks := filepath.Join(t.TempDir(), "locks")
	if err := os.MkdirAll(locks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("ROUND=\""+roundName+"\"\nLOCK_DIR=\""+locks+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runCLI(t *testing.T, env Env) (code int, stdout, stderr string) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	env.Stdout = &outBuf
	env.Stderr = &errBuf
	if env.Stdin == nil {
		env.Stdin = strings.NewReader("")
	}
	if env.Now == nil {
		env.Now = func() time.Time { return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) }
	}
	if env.Zone == nil {
		env.Zone = time.UTC
	}
	code = Main(env)
	return code, outBuf.String(), errBuf.String()
}

func TestStatus_R1_AC7_FactoryFlag(t *testing.T) {
	parent := t.TempDir()
	other := filepath.Join(parent, "relative", "other")
	for _, sub := range []string{"board", "state", "checks"} {
		if err := os.MkdirAll(filepath.Join(other, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	locks := filepath.Join(t.TempDir(), "locks")
	_ = os.MkdirAll(locks, 0o755)
	_ = os.WriteFile(filepath.Join(other, "team.tsv"), []byte("o-orch\torchestrator\tpi\n"), 0o644)
	_ = os.WriteFile(filepath.Join(other, "factory.env"), []byte("ROUND=\"other-round\"\nLOCK_DIR=\""+locks+"\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(other, "checks", "own.status.sh"), []byte("echo \"from $(pwd -P)\"\n"), 0o755)
	logLines := marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{
		"format": 1, "round": "other-round", "version": "0.5.0",
	}) + "\n" +
		marshalEvent(t, 2, "2026-12-09T09:01:00.000Z", "o-orch", "item.added", strPtrCLI("X"), map[string]any{
			"title": "Other", "kind": "feature", "feature": "f-x", "source": "plan",
			"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/f-x", "branch": "f-x", "base": "origin/main"}},
		}) + "\n"
	_ = os.WriteFile(filepath.Join(other, "board", "events.jsonl"), []byte(logLines), 0o644)

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })
	if err := os.Chdir(parent); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_ENV", "")

	code, stdout, stderr := runCLI(t, Env{
		Args: []string{"status", "--json", "--factory", filepath.Join("relative", "other")},
		Exe:  filepath.Join(t.TempDir(), "bin", "factory"),
	})
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	var got status.Data
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("bad JSON: %v\n%s", err, stdout)
	}
	realOther, err := filepath.EvalSymlinks(other)
	if err != nil {
		t.Fatal(err)
	}
	if got.Factory != realOther {
		t.Errorf("factory = %q, want %q", got.Factory, realOther)
	}
	if got.Round != "other-round" || len(got.Agents) != 1 || got.Agents[0].Name != "o-orch" || len(got.Items) != 1 || got.Items[0].Item != "X" {
		t.Errorf("unexpected data = %+v", got)
	}
	joined := strings.Join(got.Attention, "\n")
	if !strings.Contains(joined, "own: from "+realOther) {
		t.Errorf("check did not run in other folder:\n%s", joined)
	}
}

func TestStatus_CLI_WiringAndRefusals(t *testing.T) {
	dir := makeStatusFactory(t, "cli-wire", "t-orch\torchestrator\tpi\n")
	_ = os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("t-orch\tw1:p1\n"), 0o644)
	logLines := marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{
		"format": 1, "round": "cli-wire", "version": "0.5.0",
	}) + "\n" +
		marshalEvent(t, 2, "2026-12-09T09:01:00.000Z", "t-orch", "question.asked", nil, map[string]any{
			"number": 1, "audience": "operator", "blocking": true, "question": "For op?",
		}) + "\n" +
		marshalEvent(t, 3, "2026-12-09T09:02:00.000Z", "t-orch", "question.asked", nil, map[string]any{
			"number": 2, "audience": "assistant", "blocking": true, "question": "For asst?",
		}) + "\n"
	_ = os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(logLines), 0o644)

	t.Run("--for, HERDR_ENV=1, and FACTORY_LOW_DISK_GB=1000000000", func(t *testing.T) {
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("FACTORY_LOW_DISK_GB", "1000000000")
		t.Setenv("FACTORY_LOCK_STALE_MIN", "0")
		fake := &herdrtest.Fake{List: []herdr.Agent{{Name: "t-orch", PaneID: "w1:p1", Status: "working"}}}

		code, stdout, stderr := runCLI(t, Env{
			Args:  []string{"status", "--json", "--for", "assistant", "--factory", dir},
			Exe:   filepath.Join(dir, "bin", "factory"),
			Herdr: fake,
		})
		if code != 0 || stderr != "" {
			t.Fatalf("code=%d stderr=%q", code, stderr)
		}
		var got status.Data
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatal(err)
		}
		if !got.Herdr || len(got.Agents) != 1 || got.Agents[0].Status != "working" {
			t.Fatalf("HERDR_ENV=1 not wired: herdr=%v agents=%+v", got.Herdr, got.Agents)
		}
		if len(got.Waiting.Blocking) != 1 || *got.Waiting.Blocking[0].Audience != "assistant" {
			t.Fatalf("--for assistant not wired: blocking=%+v", got.Waiting.Blocking)
		}
		if !strings.Contains(strings.Join(got.Attention, "\n"), "GB free on disk: builds fail when it fills up") {
			t.Fatalf("FACTORY_LOW_DISK_GB=1000000000 not wired: att=%v", got.Attention)
		}

		// Verify --for operator works too.
		code, stdout, stderr = runCLI(t, Env{
			Args:  []string{"status", "--json", "--for", "operator", "--factory", dir},
			Exe:   filepath.Join(dir, "bin", "factory"),
			Herdr: fake,
		})
		if code != 0 || stderr != "" {
			t.Fatalf("code=%d stderr=%q", code, stderr)
		}
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Waiting.Blocking) != 1 || *got.Waiting.Blocking[0].Audience != "operator" {
			t.Fatalf("--for operator not wired: blocking=%+v", got.Waiting.Blocking)
		}
	})

	t.Run("FACTORY_LOCK_STALE_MIN, telemetry text vs json, and FACTORY_CHECK_SECONDS", func(t *testing.T) {
		dirWire := makeStatusFactory(t, "wire-env", "t-orch\torchestrator\tpi\n")
		// Extract LOCK_DIR from factory.env and place a lock held for 20 minutes before 2026-12-09T10:00:00Z.
		envBytes, err := os.ReadFile(filepath.Join(dirWire, "factory.env"))
		if err != nil {
			t.Fatal(err)
		}
		var lockDir string
		for _, line := range strings.Split(string(envBytes), "\n") {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "LOCK_DIR="); ok {
				lockDir = strings.Trim(rest, `"'`)
			}
		}
		if err := os.MkdirAll(filepath.Join(lockDir, "suite.lock"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(lockDir, "suite.lock", "owner"), []byte("999 2026-12-09T09:40:00Z "+dirWire+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		t.Setenv("HERDR_ENV", "")
		t.Setenv("FACTORY_LOW_DISK_GB", "0")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
		t.Setenv("OTEL_SDK_DISABLED", "")

		// Default FACTORY_LOCK_STALE_MIN (15): 20-min lock raises stale warning; text mode prints telemetry:.
		t.Setenv("FACTORY_LOCK_STALE_MIN", "")
		code, textOut, stderr := runCLI(t, Env{
			Args: []string{"status", "--factory", dirWire},
			Exe:  filepath.Join(dirWire, "bin", "factory"),
		})
		if code != 0 || stderr != "" {
			t.Fatalf("text status: code=%d stderr=%q", code, stderr)
		}
		if !strings.Contains(textOut, "suite has been held for 20 minutes (pid 999)") {
			t.Errorf("default stale lock warning missing:\n%s", textOut)
		}
		if !strings.Contains(textOut, "telemetry: 0 bytes not exported") {
			t.Errorf("text mode missing telemetry line when OTEL_EXPORTER_OTLP_ENDPOINT is set:\n%s", textOut)
		}

		// FACTORY_LOCK_STALE_MIN=0 disables stale warning; --json omits telemetry:.
		t.Setenv("FACTORY_LOCK_STALE_MIN", "0")
		code, jsonOut, stderr := runCLI(t, Env{
			Args: []string{"status", "--json", "--factory", dirWire},
			Exe:  filepath.Join(dirWire, "bin", "factory"),
		})
		if code != 0 || stderr != "" {
			t.Fatalf("json status: code=%d stderr=%q", code, stderr)
		}
		if strings.Contains(jsonOut, "suite has been held") {
			t.Errorf("FACTORY_LOCK_STALE_MIN=0 did not disable stale lock warning:\n%s", jsonOut)
		}
		if strings.Contains(jsonOut, "telemetry") {
			t.Errorf("--json must not emit telemetry:\n%s", jsonOut)
		}

		// FACTORY_CHECK_SECONDS=1 stops a slow check well before default 10s.
		if err := os.MkdirAll(filepath.Join(dirWire, "checks"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dirWire, "checks", "slow.status.sh"), []byte("sleep 10\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("FACTORY_CHECK_SECONDS", "1")
		start := time.Now()
		code, checkJSON, stderr := runCLI(t, Env{
			Args: []string{"status", "--json", "--factory", dirWire},
			Exe:  filepath.Join(dirWire, "bin", "factory"),
		})
		elapsed := time.Since(start)
		if code != 0 || stderr != "" {
			t.Fatalf("FACTORY_CHECK_SECONDS=1: code=%d stderr=%q", code, stderr)
		}
		if !strings.Contains(checkJSON, "slow: this check of the factory took more than 1 seconds and was stopped") {
			t.Errorf("FACTORY_CHECK_SECONDS=1 not wired:\n%s", checkJSON)
		}
		if elapsed >= 5*time.Second { // clock-bound
			t.Errorf("FACTORY_CHECK_SECONDS=1 took %v, expected < 5s", elapsed)
		}
	})

	t.Run("R1.AC4 missing team.tsv exits 1 with empty stdout", func(t *testing.T) {
		plain := t.TempDir()
		for _, args := range [][]string{
			{"status", "--factory", plain},
			{"status", "--json", "--factory", plain},
		} {
			code, stdout, stderr := runCLI(t, Env{Args: args, Exe: filepath.Join(dir, "bin", "factory")})
			if code != 1 || stdout != "" || !strings.Contains(stderr, plain) || !strings.Contains(stderr, "team.tsv") {
				t.Errorf("%v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
			}
		}
	})

	t.Run("R1.AC6 unreadable events.jsonl exits 1 with empty stdout", func(t *testing.T) {
		badDir := makeStatusFactory(t, "bad-log", "t-orch\torchestrator\n")
		if err := os.Mkdir(filepath.Join(badDir, "board", "events.jsonl"), 0o755); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := runCLI(t, Env{
			Args: []string{"status", "--factory", badDir},
			Exe:  filepath.Join(badDir, "bin", "factory"),
		})
		if code != 1 || stdout != "" || !strings.Contains(stderr, "board/events.jsonl") {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})
}

func TestStatus_R4_AC3_InvalidForFlag(t *testing.T) {
	dir := makeStatusFactory(t, "r4", "t-orch\torchestrator\n")
	for _, args := range [][]string{
		{"status", "--for", "nobody", "--factory", dir},
		{"status", "--for"},
	} {
		code, stdout, stderr := runCLI(t, Env{Args: args, Exe: filepath.Join(dir, "bin", "factory")})
		if code != 2 || stdout != "" || !strings.Contains(stderr, "usage: factory status") {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}

func TestStatus_R5_AC7_InvalidEnvLimits(t *testing.T) {
	dir := makeStatusFactory(t, "r5", "t-orch\torchestrator\n")
	for _, tc := range []struct{ key, val string }{
		{"FACTORY_LOW_DISK_GB", "abc"},
		{"FACTORY_LOCK_STALE_MIN", "-1"},
		{"FACTORY_CHECK_SECONDS", "0"},
	} {
		t.Run(tc.key+"="+tc.val, func(t *testing.T) {
			t.Setenv(tc.key, tc.val)
			code, stdout, stderr := runCLI(t, Env{
				Args: []string{"status", "--factory", dir},
				Exe:  filepath.Join(dir, "bin", "factory"),
			})
			if code != 1 || stdout != "" || !strings.Contains(stderr, tc.key) {
				t.Fatalf("code=%d stdout=%q stderr=%q, want exit 1 naming %s", code, stdout, stderr, tc.key)
			}
		})
	}
}

func TestStatus_R11_AC1_HelpFlags(t *testing.T) {
	dir := makeStatusFactory(t, "r11", "t-orch\torchestrator\n")
	beforeInfo, err := os.Stat(filepath.Join(dir, "team.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"status", "--help"},
		{"status", "-h"},
		{"view", "--help"},
		{"view", "-h"},
	} {
		code, stdout, stderr := runCLI(t, Env{Args: args, Exe: filepath.Join(dir, "bin", "factory")})
		if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "usage: factory "+args[0]) {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
	afterInfo, err := os.Stat(filepath.Join(dir, "team.tsv"))
	if err != nil || !beforeInfo.ModTime().Equal(afterInfo.ModTime()) {
		t.Error("help flag modified factory folder")
	}
}

func TestStatus_R11_AC2_HelpAndAccess(t *testing.T) {
	f := newFixture(t)

	// factory --help lists status and view.
	code, stdout, stderr := runCLI(t, Env{Args: []string{"--help"}, Exe: f.at("bin", "factory")})
	if code != 0 || stderr != "" || !strings.Contains(stdout, "status") || !strings.Contains(stdout, "view") {
		t.Fatalf("factory --help: code=%d stderr=%q stdout:\n%s", code, stderr, stdout)
	}

	// factory help <role> for all 6 roles lists status and view with valid examples.
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester", "assistant"} {
		names, _, ex := listed(t, f, role)
		if !contains(names, "status") || !contains(names, "view") {
			t.Errorf("role %s missing status/view: %v", role, names)
		}
		if ex["status"] != "factory status" || ex["view"] != "factory view" {
			t.Errorf("role %s examples: status=%q view=%q", role, ex["status"], ex["view"])
		}
	}

	// Any caller (agent pane, foreign pane, no pane) may run factory status.
	t.Setenv("HERDR_ENV", "")
	for _, pane := range []string{pSpec, "w9:p9", ""} {
		t.Setenv("HERDR_PANE_ID", pane)
		code, stdout, stderr := runCLI(t, Env{
			Args: []string{"status", "--json", "--factory", f.dir},
			Exe:  f.at("bin", "factory"),
		})
		if code != 0 || stderr != "" || !strings.Contains(stdout, `"format": 1`) {
			t.Errorf("pane %q: code=%d stderr=%q stdout=%q", pane, code, stderr, stdout)
		}
	}
}

func buildFactoryBinary(t *testing.T, dest string) string {
	t.Helper()
	cmd := exec.Command("go", "build", "-o", dest, "github.com/andrearaponi/walden-agentic-factory/cmd/factory")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build factory: %v\n%s", err, out)
	}
	return dest
}

func treeChecksums(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	out := make(map[string][32]byte)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out[rel] = sha256.Sum256(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestStatus_R7_AC7_SignalKillsCheckGroup(t *testing.T) {
	dir := makeStatusFactory(t, "sig-status", "t-orch\torchestrator\tpi\n")
	bin := buildFactoryBinary(t, filepath.Join(t.TempDir(), "factory"))
	pidFile := filepath.Join(dir, "slow.pid")
	if err := os.MkdirAll(filepath.Join(dir, "checks"), 0o755); err != nil {
		t.Fatal(err)
	}
	checkScript := "sleep 120 &\necho $! > \"" + pidFile + "\"\nwait\n"
	if err := os.WriteFile(filepath.Join(dir, "checks", "slow.status.sh"), []byte(checkScript), 0o755); err != nil {
		t.Fatal(err)
	}

	var outBuf, errBuf bytes.Buffer
	cmd := exec.Command(bin, "status", "--factory", dir)
	cmd.Env = append(os.Environ(), "HERDR_ENV=", "FACTORY_CHECK_SECONDS=30")
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start factory status: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		if raw, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && pid > 0 {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})

	// Wait for the check's child process PID to appear and confirm liveness.
	var childPID int
	deadline := time.Now().Add(5 * time.Second) // clock-bound
	for time.Now().Before(deadline) {
		if raw, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && pid > 0 {
				childPID = pid
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if childPID <= 0 {
		t.Fatalf("child pid did not appear; stderr=%q", errBuf.String())
	}
	if err := syscall.Kill(childPID, 0); err != nil {
		t.Fatalf("child pid %d not alive before SIGTERM: %v", childPID, err)
	}

	// Send SIGTERM to factory status and enforce a bounded wait so broken SIGKILL fails fast.
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM: %v", err)
	}
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-waitCh:
	case <-time.After(10 * time.Second): // clock-bound
		_ = cmd.Process.Kill()
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		<-waitCh
		t.Fatalf("factory status did not exit within 10s after SIGTERM (check process group not killed)")
	}
	var exitErr *exec.ExitError
	if !errors.As(waitErr, &exitErr) || exitErr.ExitCode() != 128+int(syscall.SIGTERM) {
		t.Fatalf("waitErr = %v (want exit code %d), stdout=%q stderr=%q",
			waitErr, 128+int(syscall.SIGTERM), outBuf.String(), errBuf.String())
	}
	if outBuf.Len() != 0 {
		t.Errorf("expected empty stdout on SIGTERM, got %q", outBuf.String())
	}

	// Verify child process was killed with the check's process group.
	killDeadline := time.Now().Add(3 * time.Second) // clock-bound
	for time.Now().Before(killDeadline) {
		if err := syscall.Kill(childPID, 0); err != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := syscall.Kill(childPID, 0); err == nil {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		t.Fatalf("child pid %d survived SIGTERM to factory status", childPID)
	}
}

func TestStatus_EndToEnd_Binary(t *testing.T) {
	dir := makeStatusFactory(t, "e2e-round", "t-orch\torchestrator\tpi\n")
	bin := buildFactoryBinary(t, filepath.Join(dir, "bin", "factory"))
	if err := os.MkdirAll(filepath.Join(dir, "checks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "checks", "custom.status.sh"), []byte("echo 'custom check alert'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	logLines := marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{
		"format": 1, "round": "e2e-round", "version": "0.5.0",
	}) + "\n" +
		marshalEvent(t, 2, "2026-12-09T09:01:00.000Z", "t-orch", "item.added", strPtrCLI("A"), map[string]any{
			"title": "Status E2E", "kind": "feature", "feature": "factory-status", "source": "plan",
			"worktrees": []any{map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-status", "branch": "factory-status", "base": "origin/main"}},
		}) + "\n" +
		marshalEvent(t, 3, "2026-12-09T09:02:00.000Z", "t-orch", "question.asked", strPtrCLI("A"), map[string]any{
			"number": 1, "audience": "operator", "blocking": true, "question": "Proceed with E2E?",
		}) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(logLines), 0o644); err != nil {
		t.Fatal(err)
	}
	// Conflicting STATUS.md must be ignored.
	if err := os.WriteFile(filepath.Join(dir, "board", "STATUS.md"), []byte("# Status — wrong\n| 1 | Z | bogus | ready | nobody | — |\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	before := treeChecksums(t, dir)

	// 1. factory status --json
	cmdJSON := exec.Command(bin, "status", "--json")
	cmdJSON.Env = append(os.Environ(), "HERDR_ENV=", "OTEL_EXPORTER_OTLP_ENDPOINT=")
	outJSON, err := cmdJSON.Output()
	if err != nil {
		t.Fatalf("factory status --json: %v", err)
	}
	var got status.Data
	if err := json.Unmarshal(outJSON, &got); err != nil {
		t.Fatalf("bad JSON: %v\n%s", err, outJSON)
	}
	if got.Format != 1 || got.Round != "e2e-round" || len(got.Items) != 1 || got.Items[0].Item != "A" ||
		len(got.Waiting.Blocking) != 1 || !strings.Contains(strings.Join(got.Attention, "\n"), "custom: custom check alert") {
		t.Fatalf("unexpected status --json: %+v", got)
	}

	// 2. factory status (text)
	cmdText := exec.Command(bin, "status")
	cmdText.Env = append(os.Environ(), "HERDR_ENV=", "OTEL_EXPORTER_OTLP_ENDPOINT=")
	outText, err := cmdText.Output()
	if err != nil {
		t.Fatalf("factory status: %v", err)
	}
	for _, want := range []string{"== Agents", "== Items (1, 1 open)", "Proceed with E2E?", "  ! custom: custom check alert"} {
		if !strings.Contains(string(outText), want) {
			t.Errorf("text output missing %q:\n%s", want, outText)
		}
	}

	// 3. factory view --port 0
	cmdView := exec.Command(bin, "view", "--port", "0")
	cmdView.Env = append(os.Environ(), "HERDR_ENV=", "OTEL_EXPORTER_OTLP_ENDPOINT=")
	stdoutPipe, err := cmdView.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var viewErr bytes.Buffer
	cmdView.Stderr = &viewErr
	if err := cmdView.Start(); err != nil {
		t.Fatalf("start factory view: %v", err)
	}
	t.Cleanup(func() {
		if cmdView.Process != nil {
			_ = cmdView.Process.Kill()
		}
	})

	lineCh := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdoutPipe).ReadString('\n')
		lineCh <- line
	}()
	var listenLine string
	select {
	case listenLine = <-lineCh:
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatalf("factory view did not print address; stderr=%q", viewErr.String())
	}
	m := viewURLRe.FindStringSubmatch(listenLine)
	if len(m) != 2 {
		t.Fatalf("unexpected view line: %q", listenLine)
	}
	baseURL := m[1]
	addr := strings.TrimSuffix(strings.TrimPrefix(baseURL, "http://"), "/")

	respHTML, err := http.Get(baseURL)
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	htmlBody, _ := io.ReadAll(respHTML.Body)
	respHTML.Body.Close()
	if respHTML.StatusCode != http.StatusOK || !strings.Contains(string(htmlBody), "e2e-round") ||
		!strings.Contains(string(htmlBody), "Proceed with E2E?") || respHTML.Header.Get("Content-Security-Policy") == "" {
		t.Fatalf("GET / unexpected: code=%d csp=%q", respHTML.StatusCode, respHTML.Header.Get("Content-Security-Policy"))
	}

	respJSON, err := http.Get(baseURL + "status.json")
	if err != nil {
		t.Fatalf("GET /status.json: %v", err)
	}
	jsonBody, _ := io.ReadAll(respJSON.Body)
	respJSON.Body.Close()
	if respJSON.StatusCode != http.StatusOK || !strings.Contains(string(jsonBody), `"format": 1`) {
		t.Fatalf("GET /status.json unexpected: code=%d body=%s", respJSON.StatusCode, jsonBody)
	}

	// Raw TCP HEAD / returns 0 body bytes and matching Content-Length.
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fmt.Fprintf(conn, "HEAD / HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", addr)
	rawHead, _ := io.ReadAll(conn)
	conn.Close()
	headPart, bodyPart, ok := strings.Cut(string(rawHead), "\r\n\r\n")
	if !ok || !strings.HasPrefix(headPart, "HTTP/1.1 200 OK") || len(bodyPart) != 0 ||
		!strings.Contains(headPart, fmt.Sprintf("Content-Length: %d", len(htmlBody))) {
		t.Fatalf("HEAD / unexpected:\n%s\nbodyLen=%d", headPart, len(bodyPart))
	}

	// Raw TCP GET /../factory.env returns 404.
	conn2, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fmt.Fprintf(conn2, "GET /../factory.env HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", addr)
	raw404, _ := io.ReadAll(conn2)
	conn2.Close()
	if !strings.HasPrefix(string(raw404), "HTTP/1.1 404 Not Found") {
		t.Fatalf("GET /../factory.env unexpected:\n%s", raw404)
	}

	// Clean SIGTERM shutdown frees port and exits 0.
	if err := cmdView.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmdView.Wait(); err != nil {
		t.Fatalf("factory view SIGTERM exit = %v, stderr=%q", err, viewErr.String())
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("port %s not freed after SIGTERM: %v", addr, err)
	}
	ln.Close()

	// Verify zero files in the factory folder changed.
	after := treeChecksums(t, dir)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("factory folder modified during E2E:\nbefore=%v\nafter=%v", before, after)
	}
}

func TestStatus_R4_AC7_JSONFormat1UnchangedWithServe(t *testing.T) {
	wantKeys := []string{
		"agents",
		"at",
		"attention",
		"disk_free_gb",
		"events",
		"factory",
		"format",
		"herdr",
		"items",
		"paused_since",
		"resources",
		"round",
		"waiting",
	}

	for _, telEnabled := range []bool{false, true} {
		for _, lockHeld := range []bool{false, true} {
			name := fmt.Sprintf("tel=%v_lock=%v", telEnabled, lockHeld)
			t.Run(name, func(t *testing.T) {
				dir := makeStatusFactory(t, "json-serve", "t-orch\torchestrator\tpi\n")
				t.Setenv("HERDR_ENV", "")
				t.Setenv("FACTORY_LOW_DISK_GB", "0")
				if telEnabled {
					t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
				} else {
					t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
				}
				t.Setenv("OTEL_SDK_DISABLED", "")

				stateDir := filepath.Join(dir, "state")
				if err := os.MkdirAll(stateDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if lockHeld {
					lk, err := os.OpenFile(filepath.Join(stateDir, "serve.lock"), os.O_RDWR|os.O_CREATE, 0o644)
					if err != nil {
						t.Fatal(err)
					}
					if err := syscall.Flock(int(lk.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
						_ = lk.Close()
						t.Fatal(err)
					}
					t.Cleanup(func() {
						_ = syscall.Flock(int(lk.Fd()), syscall.LOCK_UN)
						_ = lk.Close()
					})
					if err := os.WriteFile(filepath.Join(stateDir, "serve.pid"), []byte("12345\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}

				code, stdout, stderr := runCLI(t, Env{
					Args: []string{"status", "--json", "--factory", dir},
					Exe:  filepath.Join(dir, "bin", "factory"),
				})
				if code != 0 || stderr != "" {
					t.Fatalf("status --json: code=%d stderr=%q", code, stderr)
				}

				var doc map[string]any
				if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
					t.Fatalf("invalid json: %v\n%s", err, stdout)
				}
				if doc["format"] != float64(1) {
					t.Fatalf("format=%v, want 1", doc["format"])
				}
				if _, hasServe := doc["serve"]; hasServe {
					t.Fatalf("unexpected top-level serve key in --json")
				}
				if _, hasTel := doc["telemetry"]; hasTel {
					t.Fatalf("unexpected top-level telemetry key in --json")
				}
				keys := make([]string, 0, len(doc))
				for k := range doc {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				if !reflect.DeepEqual(keys, wantKeys) {
					t.Fatalf("top-level keys mismatch:\ngot:  %v\nwant: %v", keys, wantKeys)
				}
			})
		}
	}
}
