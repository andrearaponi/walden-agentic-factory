package serve

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
)

// TestServeLifecycleHelperProcess is a subprocess helper for real-process flock
// and signal tests. It is a no-op unless GO_WANT_SERVE_LOCK_HELPER=1 is set.
func TestServeLifecycleHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_SERVE_LOCK_HELPER") != "1" {
		return
	}
	stateDir := os.Getenv("SERVE_HELPER_STATE_DIR")
	mode := os.Getenv("SERVE_HELPER_MODE")
	readyFile := os.Getenv("SERVE_HELPER_READY_FILE")
	if stateDir == "" {
		os.Exit(2)
	}
	f, err := tryLockServe(stateDir, true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "helper lock failed: %v\n", err)
		os.Exit(3)
	}
	defer releaseFlock(f)

	if os.Getenv("SERVE_HELPER_WRITE_PID") == "1" {
		if err := WriteAtomic(stateDir, servePIDFile, []byte(fmt.Sprintf("%d\n", os.Getpid()))); err != nil {
			fmt.Fprintf(os.Stderr, "helper write pid failed: %v\n", err)
			os.Exit(4)
		}
	}

	sigCh := make(chan os.Signal, 4)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	if readyFile != "" {
		_ = WriteAtomic(filepath.Dir(readyFile), filepath.Base(readyFile), []byte(fmt.Sprintf("%d\n", os.Getpid())))
	}

	switch mode {
	case "ignore-sigterm":
		for {
			<-sigCh
		}
	case "hold-forever":
		select {}
	default:
		<-sigCh
		os.Exit(0)
	}
}

func startLockHolder(t *testing.T, stateDir, mode string, writePID bool) (*exec.Cmd, int) {
	t.Helper()
	readyFile := filepath.Join(t.TempDir(), "ready")
	cmd := exec.Command(os.Args[0], "-test.run=^TestServeLifecycleHelperProcess$")
	env := append(os.Environ(),
		"GO_WANT_SERVE_LOCK_HELPER=1",
		"SERVE_HELPER_STATE_DIR="+stateDir,
		"SERVE_HELPER_MODE="+mode,
		"SERVE_HELPER_READY_FILE="+readyFile,
	)
	if writePID {
		env = append(env, "SERVE_HELPER_WRITE_PID=1")
	}
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		t.Fatalf("start lock holder: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	t.Cleanup(func() {
		_ = syscall.Kill(cmd.Process.Pid, syscall.SIGKILL)
		select {
		case <-done:
		case <-time.After(2 * time.Second): // clock-bound
		}
	})

	deadline := time.Now().Add(5 * time.Second) // clock-bound
	for time.Now().Before(deadline) {
		if _, err := os.Stat(readyFile); err == nil {
			return cmd, cmd.Process.Pid
		}
		select {
		case err := <-done:
			t.Fatalf("lock holder exited early: %v", err)
		default:
		}
		<-time.After(10 * time.Millisecond)
	}
	t.Fatalf("lock holder did not become ready")
	return nil, 0
}

func waitForPIDGone(t *testing.T, pid int, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		<-time.After(10 * time.Millisecond)
	}
	t.Fatalf("pid %d still alive after %v", pid, limit)
}

func readIntFile(t *testing.T, path string, limit time.Duration) int {
	t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(path)
		if err == nil {
			s := strings.TrimSpace(string(raw))
			if v, perr := strconv.Atoi(s); perr == nil && v > 0 {
				return v
			}
		}
		<-time.After(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for positive pid in %s", path)
	return 0
}

func emptyLookup(string) (string, bool) { return "", false }

func TestServe_R1_AC10_StartDetachedFailuresAndChildCleanup(t *testing.T) {
	t.Run("missing_state_dir", func(t *testing.T) {
		dir := t.TempDir()
		out, err := StartDetached(context.Background(), StartOptions{
			Config:    Config{Factory: dir},
			LookupEnv: emptyLookup,
		})
		if err == nil || !strings.Contains(err.Error(), "state/") {
			t.Fatalf("expected state/ error, got out=%q err=%v", out, err)
		}
		if out != "" {
			t.Fatalf("expected empty stdout, got %q", out)
		}
		if _, serr := os.Stat(filepath.Join(dir, "state")); !errors.Is(serr, os.ErrNotExist) {
			t.Fatalf("state/ must not be created: %v", serr)
		}
	})

	t.Run("eacces_serve_lock", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root bypasses chmod 0000")
		}
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		lockPath := filepath.Join(stateDir, serveLockFile)
		if err := os.WriteFile(lockPath, nil, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(lockPath, 0o644) })

		out, err := StartDetached(context.Background(), StartOptions{
			Config:    Config{Factory: dir},
			LookupEnv: emptyLookup,
		})
		if err == nil {
			t.Fatalf("expected permission error, got out=%q", out)
		}
		if out != "" {
			t.Fatalf("expected empty stdout, got %q", out)
		}
	})

	t.Run("daemon_lock_conflict", func(t *testing.T) {
		dir := t.TempDir()
		telDir := filepath.Join(dir, "state", "telemetry")
		if err := os.MkdirAll(telDir, 0o755); err != nil {
			t.Fatal(err)
		}
		lk, err := lifecycle.TryLockDaemon(telDir, true)
		if err != nil {
			t.Fatalf("lock daemon: %v", err)
		}
		defer func() {
			_ = syscall.Flock(int(lk.Fd()), syscall.LOCK_UN)
			_ = lk.Close()
		}()
		if err := lifecycle.WritePID(telDir, 424242); err != nil {
			t.Fatal(err)
		}
		lookup := func(k string) (string, bool) {
			if k == "OTEL_EXPORTER_OTLP_ENDPOINT" {
				return "http://127.0.0.1:4318", true
			}
			return "", false
		}
		out, err := StartDetached(context.Background(), StartOptions{
			Config:    Config{Factory: dir},
			LookupEnv: lookup,
		})
		var daemonErr *DaemonRunningError
		if !errors.As(err, &daemonErr) {
			t.Fatalf("expected DaemonRunningError, got out=%q err=%v", out, err)
		}
		if out != "" {
			t.Fatalf("expected empty stdout, got %q", out)
		}
		if !strings.Contains(err.Error(), "424242") || !strings.Contains(err.Error(), "factory telemetry stop") {
			t.Fatalf("unexpected error: %v", err)
		}
		if ProbeServe(filepath.Join(dir, "state")) {
			t.Fatalf("serve.lock must remain unlocked")
		}
		if ReadServePID(filepath.Join(dir, "state")) != 0 {
			t.Fatalf("serve.pid must remain absent")
		}
	})

	t.Run("failing_child_and_zero_subminute_argv_omission", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		argvFile := filepath.Join(dir, "child.argv")
		script := filepath.Join(dir, "fail-child.sh")
		body := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$@\" > %q\necho 'child failed early' >&2\nexit 1\n", argvFile)
		if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}

		out, err := StartDetached(context.Background(), StartOptions{
			Config: Config{
				Factory:        dir,
				Interval:       0,
				SampleInterval: -1 * time.Second, // clock-bound
				Stall:          0,
				QuestionAge:    30 * time.Second, // clock-bound
				MergeAge:       59 * time.Second, // clock-bound
			},
			LookupEnv:    emptyLookup,
			Executable:   script,
			StartTimeout: 2 * time.Second, // clock-bound
			PollInterval: 10 * time.Millisecond,
		})
		if err == nil || !strings.Contains(err.Error(), "state/serve.log") {
			t.Fatalf("expected state/serve.log error, got out=%q err=%v", out, err)
		}
		if out != "" {
			t.Fatalf("expected empty stdout, got %q", out)
		}
		if ProbeServe(stateDir) || ReadServePID(stateDir) != 0 {
			t.Fatalf("serve.lock/serve.pid must be clean after failed start")
		}

		rawArgv, rerr := os.ReadFile(argvFile)
		if rerr != nil {
			t.Fatalf("read child argv: %v", rerr)
		}
		lines := strings.Fields(string(rawArgv))
		absDir, _ := filepath.Abs(dir)
		want := []string{"serve", "--factory", absDir}
		if strings.Join(lines, "\n") != strings.Join(want, "\n") {
			t.Fatalf("zero/sub-minute config fields must be omitted from argv:\ngot:  %q\nwant: %q", lines, want)
		}

		// Positive / >= 1m config fields are forwarded accurately.
		gotPos := buildDetachedArgs(absDir, Config{
			Factory:        dir,
			Interval:       2 * time.Second,  // clock-bound
			SampleInterval: 15 * time.Second, // clock-bound
			Stall:          5 * time.Minute,  // clock-bound
			QuestionAge:    10 * time.Minute, // clock-bound
			MergeAge:       20 * time.Minute, // clock-bound
		})
		wantPos := []string{
			"serve", "--factory", absDir,
			"--interval", "2",
			"--sample-interval", "15",
			"--stall", "5",
			"--question-age", "10",
			"--merge-age", "20",
		}
		if strings.Join(gotPos, "\n") != strings.Join(wantPos, "\n") {
			t.Fatalf("positive args mismatch:\ngot:  %q\nwant: %q", gotPos, wantPos)
		}

		logRaw, lerr := os.ReadFile(filepath.Join(stateDir, serveLogFile))
		if lerr != nil || !strings.Contains(string(logRaw), "child failed early") {
			t.Fatalf("expected child stderr in state/serve.log, got %q err=%v", string(logRaw), lerr)
		}
	})

	t.Run("hanging_child_and_grandchild_killed_by_pgid", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		childPIDFile := filepath.Join(dir, "child.pid")
		grandPIDFile := filepath.Join(dir, "grand.pid")
		script := filepath.Join(dir, "hang-child.sh")
		body := fmt.Sprintf(`#!/bin/sh
trap '' TERM
printf '%%d\n' "$$" > %q.tmp && mv %q.tmp %q
sh -c 'trap "" TERM; printf "%%d\n" "$$" > %q.tmp && mv %q.tmp %q; exec sleep 60' &
exec sleep 60
`, childPIDFile, childPIDFile, childPIDFile, grandPIDFile, grandPIDFile, grandPIDFile)
		if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}

		out, err := StartDetached(context.Background(), StartOptions{
			Config:       Config{Factory: dir},
			LookupEnv:    emptyLookup,
			Executable:   script,
			StartTimeout: 400 * time.Millisecond,
			ReapGrace:    50 * time.Millisecond,
			PollInterval: 5 * time.Millisecond,
		})
		if err == nil || !strings.Contains(err.Error(), "state/serve.log") {
			t.Fatalf("expected state/serve.log error, got out=%q err=%v", out, err)
		}
		if out != "" {
			t.Fatalf("expected empty stdout, got %q", out)
		}
		childPID := readIntFile(t, childPIDFile, time.Second) // clock-bound
		grandPID := readIntFile(t, grandPIDFile, time.Second) // clock-bound
		t.Cleanup(func() {
			_ = syscall.Kill(childPID, syscall.SIGKILL)
			_ = syscall.Kill(grandPID, syscall.SIGKILL)
		})
		waitForPIDGone(t, childPID, 2*time.Second) // clock-bound
		waitForPIDGone(t, grandPID, 2*time.Second) // clock-bound
		if ProbeServe(stateDir) || ReadServePID(stateDir) != 0 {
			t.Fatalf("serve.lock/serve.pid must be clean after hanging start")
		}
	})

	t.Run("telemetry_enabled_unready_daemon_timeout_and_cleanup", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		readyFile := filepath.Join(t.TempDir(), "ready")
		t.Setenv("GO_WANT_SERVE_LOCK_HELPER", "1")
		t.Setenv("SERVE_HELPER_STATE_DIR", stateDir)
		t.Setenv("SERVE_HELPER_WRITE_PID", "1")
		t.Setenv("SERVE_HELPER_MODE", "normal")
		t.Setenv("SERVE_HELPER_READY_FILE", readyFile)

		wrapper := filepath.Join(dir, "serve-only-helper.sh")
		body := fmt.Sprintf("#!/bin/sh\nexec %q -test.run='^TestServeLifecycleHelperProcess$'\n", os.Args[0])
		if err := os.WriteFile(wrapper, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if raw, rerr := os.ReadFile(readyFile); rerr == nil {
				if pid, perr := strconv.Atoi(strings.TrimSpace(string(raw))); perr == nil && pid > 0 {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			}
		})
		lookup := func(k string) (string, bool) {
			if k == "OTEL_EXPORTER_OTLP_ENDPOINT" {
				return "http://127.0.0.1:4318", true
			}
			return "", false
		}

		out, err := StartDetached(context.Background(), StartOptions{
			Config:       Config{Factory: dir},
			LookupEnv:    lookup,
			Executable:   wrapper,
			StartTimeout: 500 * time.Millisecond,
			ReapGrace:    100 * time.Millisecond,
			PollInterval: 5 * time.Millisecond,
		})
		if err == nil || !strings.Contains(err.Error(), "state/serve.log") {
			t.Fatalf("expected state/serve.log error when daemon.lock is never acquired, got out=%q err=%v", out, err)
		}
		if out != "" {
			t.Fatalf("expected empty stdout, got %q", out)
		}
		rawPID, rerr := os.ReadFile(readyFile)
		if rerr != nil {
			t.Fatalf("helper did not acquire serve.lock before StartTimeout: %v", rerr)
		}
		childPID, perr := strconv.Atoi(strings.TrimSpace(string(rawPID)))
		if perr != nil || childPID <= 0 {
			t.Fatalf("invalid helper pid in %s: %q (%v)", readyFile, string(rawPID), perr)
		}

		waitForPIDGone(t, childPID, 2*time.Second) // clock-bound
		if ProbeServe(stateDir) {
			t.Fatalf("serve.lock must be unlocked after unready telemetry timeout")
		}
		if _, serr := os.Stat(filepath.Join(stateDir, servePIDFile)); !errors.Is(serr, os.ErrNotExist) {
			t.Fatalf("serve.pid must be removed after unready telemetry timeout: %v", serr)
		}
	})
}

func TestServe_R1_AC11_StopSIGTERMAndSIGKILLEscalation(t *testing.T) {
	lookup50 := func(k string) (string, bool) {
		if k == "OTEL_EXPORTER_OTLP_TIMEOUT" {
			return "50", true
		}
		return "", false
	}

	t.Run("sigterm_clean_exit", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		_, pid := startLockHolder(t, stateDir, "normal", true)

		out, err := Stop(context.Background(), dir, StopOptions{
			LookupEnv:    lookup50,
			Grace:        50 * time.Millisecond,
			KillGrace:    500 * time.Millisecond,
			PollInterval: 5 * time.Millisecond,
		})
		if err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		want := fmt.Sprintf("serve: stopped (pid %d)\n", pid)
		if out != want {
			t.Fatalf("got %q, want %q", out, want)
		}
		if ProbeServe(stateDir) {
			t.Fatalf("serve.lock still held after Stop")
		}
		if _, err := os.Stat(filepath.Join(stateDir, servePIDFile)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("serve.pid must be removed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(stateDir, "telemetry")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("state/telemetry must not be created when disabled: %v", err)
		}
	})

	t.Run("sigkill_escalation_on_sigterm_ignore", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		_, pid := startLockHolder(t, stateDir, "ignore-sigterm", true)

		out, err := Stop(context.Background(), dir, StopOptions{
			LookupEnv:    lookup50,
			Grace:        50 * time.Millisecond,
			KillGrace:    500 * time.Millisecond,
			PollInterval: 5 * time.Millisecond,
		})
		if err != nil {
			t.Fatalf("Stop SIGKILL escalation failed: %v", err)
		}
		want := fmt.Sprintf("serve: stopped (pid %d)\n", pid)
		if out != want {
			t.Fatalf("got %q, want %q", out, want)
		}
		if ProbeServe(stateDir) {
			t.Fatalf("serve.lock still held after SIGKILL Stop")
		}
		if _, err := os.Stat(filepath.Join(stateDir, servePIDFile)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("serve.pid must be removed: %v", err)
		}
		waitForPIDGone(t, pid, 2*time.Second) // clock-bound
	})
}

func TestServe_R1_AC12_StopNotRunningNoCreate(t *testing.T) {
	t.Run("probe_serve_read_only_no_create", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if ProbeServe(stateDir) {
			t.Fatalf("ProbeServe must return false when state/ is missing")
		}
		if _, err := os.Stat(stateDir); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("ProbeServe must not create state/: %v", err)
		}

		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if ProbeServe(stateDir) {
			t.Fatalf("ProbeServe must return false when state/serve.lock is absent")
		}
		if _, err := os.Stat(filepath.Join(stateDir, serveLockFile)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("ProbeServe must not create state/serve.lock: %v", err)
		}
	})

	t.Run("missing_state_dir", func(t *testing.T) {
		dir := t.TempDir()
		out, err := Stop(context.Background(), dir, StopOptions{LookupEnv: emptyLookup})
		if err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		if out != "serve: not running\n" {
			t.Fatalf("got %q, want %q", out, "serve: not running\n")
		}
		if _, err := os.Stat(filepath.Join(dir, "state")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("state/ must not be created: %v", err)
		}
	})

	t.Run("unlocked_lock_file_disabled_and_enabled", func(t *testing.T) {
		for _, enabled := range []bool{false, true} {
			dir := t.TempDir()
			stateDir := filepath.Join(dir, "state")
			if err := os.MkdirAll(stateDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(stateDir, serveLockFile), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(stateDir, servePIDFile), []byte("999999\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			lookup := emptyLookup
			if enabled {
				lookup = func(k string) (string, bool) {
					if k == "OTEL_EXPORTER_OTLP_ENDPOINT" {
						return "http://127.0.0.1:4318", true
					}
					return "", false
				}
			}
			out, err := Stop(context.Background(), dir, StopOptions{LookupEnv: lookup})
			if err != nil {
				t.Fatalf("enabled=%v Stop failed: %v", enabled, err)
			}
			if out != "serve: not running\n" {
				t.Fatalf("enabled=%v got %q", enabled, out)
			}
			if _, err := os.Stat(filepath.Join(stateDir, servePIDFile)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("enabled=%v stale serve.pid must be removed when serve.lock is unlocked: %v", enabled, err)
			}
			if _, err := os.Stat(filepath.Join(stateDir, "telemetry")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("enabled=%v state/telemetry must not be created: %v", enabled, err)
			}
		}
	})

	t.Run("stale_pid_removed_without_lock", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stateDir, servePIDFile), []byte("999999\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := Stop(context.Background(), dir, StopOptions{LookupEnv: emptyLookup})
		if err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		if out != "serve: not running\n" {
			t.Fatalf("got %q", out)
		}
		if _, err := os.Stat(filepath.Join(stateDir, servePIDFile)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("stale serve.pid must be removed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(stateDir, serveLockFile)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("serve.lock must not be created: %v", err)
		}
		if _, err := os.Stat(filepath.Join(stateDir, "telemetry")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("state/telemetry must not be created: %v", err)
		}
	})
}

func TestServe_R1_AC13_StopUnreadablePIDAndStuckLock(t *testing.T) {
	t.Run("missing_pid", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		startLockHolder(t, stateDir, "hold-forever", false)

		out, err := Stop(context.Background(), dir, StopOptions{LookupEnv: emptyLookup})
		if err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Fatalf("expected unknown pid error, got out=%q err=%v", out, err)
		}
		if out != "" {
			t.Fatalf("expected empty stdout, got %q", out)
		}
	})

	t.Run("malformed_pid_preserved", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		startLockHolder(t, stateDir, "hold-forever", false)
		pidPath := filepath.Join(stateDir, servePIDFile)
		if err := os.WriteFile(pidPath, []byte("not-a-pid\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		out, err := Stop(context.Background(), dir, StopOptions{LookupEnv: emptyLookup})
		if err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Fatalf("expected unknown pid error, got out=%q err=%v", out, err)
		}
		if out != "" {
			t.Fatalf("expected empty stdout, got %q", out)
		}
		got, rerr := os.ReadFile(pidPath)
		if rerr != nil || string(got) != "not-a-pid\n" {
			t.Fatalf("malformed serve.pid must be preserved, got %q err=%v", string(got), rerr)
		}
	})

	t.Run("stuck_lock_past_kill_grace_on_injected_clock", func(t *testing.T) {
		dir := t.TempDir()
		stateDir := filepath.Join(dir, "state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		startLockHolder(t, stateDir, "hold-forever", false)

		// Obtain a guaranteed-reaped dead PID so signalPID returns ESRCH without touching any live process.
		deadCmd := exec.Command("sh", "-c", "exit 0")
		if err := deadCmd.Run(); err != nil {
			t.Fatalf("run dead cmd: %v", err)
		}
		deadPID := deadCmd.Process.Pid
		pidContent := fmt.Sprintf("%d\n", deadPID)
		pidPath := filepath.Join(stateDir, servePIDFile)
		if err := os.WriteFile(pidPath, []byte(pidContent), 0o644); err != nil {
			t.Fatal(err)
		}

		clk := clocktest.New(time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC))
		done := make(chan struct{})
		var (
			out string
			err error
		)
		go func() {
			defer close(done)
			out, err = Stop(context.Background(), dir, StopOptions{
				Now:          clk.Now,
				After:        clk.After,
				LookupEnv:    emptyLookup,
				Grace:        5 * time.Second, // clock-bound
				KillGrace:    5 * time.Second, // clock-bound
				PollInterval: 5 * time.Second, // clock-bound
			})
		}()

		// termWait = 10s (default OTLP timeout) + 5s grace = 15s (3 polls of 5s),
		// then killGrace = 5s (1 poll of 5s).
		for i := 0; i < 4; i++ {
			clk.BlockUntil(1)
			clk.Advance(5 * time.Second) // clock-bound
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second): // clock-bound
			t.Fatalf("Stop did not finish on injected clock")
		}
		if err == nil || !strings.Contains(err.Error(), "did not stop") || !strings.Contains(err.Error(), strconv.Itoa(deadPID)) {
			t.Fatalf("expected did not stop error naming %d, got out=%q err=%v", deadPID, out, err)
		}
		if out != "" {
			t.Fatalf("expected empty stdout, got %q", out)
		}
		got, rerr := os.ReadFile(pidPath)
		if rerr != nil || string(got) != pidContent {
			t.Fatalf("serve.pid must be preserved on stuck lock, got %q err=%v", string(got), rerr)
		}
	})
}
