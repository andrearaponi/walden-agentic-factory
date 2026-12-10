package lock

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

func makeTestFactory(t *testing.T, lockDir string) string {
	t.Helper()
	dir := t.TempDir()
	var env strings.Builder
	if lockDir != "" {
		env.WriteString("LOCK_DIR=\"" + lockDir + "\"\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte(env.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func makeGitRepo(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "a.txt")
	runGit("commit", "-q", "-m", "init")
	head, err := git.Head(dir)
	if err != nil {
		t.Fatal(err)
	}
	return head
}

func commitGitFile(t *testing.T, dir, filename, content string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("add", filename)
	runGit("commit", "-q", "-m", "update "+filename)
	head, err := git.Head(dir)
	if err != nil {
		t.Fatal(err)
	}
	return head
}

func TestLock_R2_AC1_LockDirResolution(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	// 1. factory.env LOCK_DIR overrides process-env LOCK_DIR (absolute path).
	envLockDir := filepath.Join(t.TempDir(), "env-locks")
	cfgLockDir := filepath.Join(t.TempDir(), "cfg-locks")
	t.Setenv("LOCK_DIR", envLockDir)
	fac := makeTestFactory(t, cfgLockDir)

	var out, errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "plain",
		Command:  []string{"sh", "-c", `printf '%s' "$LOCK_STATE"`},
		Stdout:   &out,
		Stderr:   &errOut,
		Cwd:      fac,
	})
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	wantState := filepath.Join(cfgLockDir, "plain.lock", "state")
	if out.String() != wantState {
		t.Fatalf("LOCK_STATE = %q, want %q", out.String(), wantState)
	}
	if _, err := os.Stat(envLockDir); !os.IsNotExist(err) {
		t.Fatalf("process-env LOCK_DIR should not have been created: %s", envLockDir)
	}

	// 2. factory.env LOCK_DIR with leading "~/" expands to $HOME.
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	facTilde := makeTestFactory(t, "~/custom-locks")
	out.Reset()
	errOut.Reset()
	code = Execute(Options{
		Factory:  facTilde,
		Resource: "tilde",
		Command:  []string{"sh", "-c", `printf '%s' "$LOCK_STATE"`},
		Stdout:   &out,
		Stderr:   &errOut,
		Cwd:      facTilde,
	})
	if code != 0 {
		t.Fatalf("tilde code=%d stderr=%q", code, errOut.String())
	}
	wantTilde := filepath.Join(fakeHome, "custom-locks", "tilde.lock", "state")
	if out.String() != wantTilde {
		t.Fatalf("tilde LOCK_STATE = %q, want %q", out.String(), wantTilde)
	}

	// 3. Empty LOCK_DIR falls back to $XDG_STATE_HOME/agentic-factory/locks.
	xdg := filepath.Join(t.TempDir(), "xdg")
	t.Setenv("XDG_STATE_HOME", xdg)
	facXDG := makeTestFactory(t, "")
	out.Reset()
	errOut.Reset()
	code = Execute(Options{
		Factory:  facXDG,
		Resource: "xdg",
		Command:  []string{"sh", "-c", `printf '%s' "$LOCK_STATE"`},
		Stdout:   &out,
		Stderr:   &errOut,
		Cwd:      facXDG,
	})
	if code != 0 {
		t.Fatalf("xdg code=%d stderr=%q", code, errOut.String())
	}
	wantXDG := filepath.Join(xdg, "agentic-factory", "locks", "xdg.lock", "state")
	if out.String() != wantXDG {
		t.Fatalf("xdg LOCK_STATE = %q, want %q", out.String(), wantXDG)
	}

	// 4. Empty LOCK_DIR and empty XDG_STATE_HOME falls back to $HOME/.local/state/agentic-factory/locks.
	t.Setenv("XDG_STATE_HOME", "")
	facHome := makeTestFactory(t, "")
	out.Reset()
	errOut.Reset()
	code = Execute(Options{
		Factory:  facHome,
		Resource: "home",
		Command:  []string{"sh", "-c", `printf '%s' "$LOCK_STATE"`},
		Stdout:   &out,
		Stderr:   &errOut,
		Cwd:      facHome,
	})
	if code != 0 {
		t.Fatalf("home code=%d stderr=%q", code, errOut.String())
	}
	wantHome := filepath.Join(fakeHome, ".local", "state", "agentic-factory", "locks", "home.lock", "state")
	if out.String() != wantHome {
		t.Fatalf("home LOCK_STATE = %q, want %q", out.String(), wantHome)
	}
}

func TestLock_R2_AC2_AtomicExclusion(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	markerDir := filepath.Join(t.TempDir(), "active")
	overlapFile := filepath.Join(t.TempDir(), "overlap")

	const workers = 6
	alive := make(map[int]bool, workers)
	for i := 0; i < workers; i++ {
		alive[50000+i] = true
	}
	var aliveMu sync.RWMutex
	pidAlive := func(pid int) bool {
		aliveMu.RLock()
		defer aliveMu.RUnlock()
		return alive[pid]
	}

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			var out, errOut bytes.Buffer
			code := Execute(Options{
				Factory:  fac,
				Resource: "excl",
				Poll:     time.Second, // clock-bound
				After: func(time.Duration) <-chan time.Time {
					return time.After(5 * time.Millisecond)
				},
				PID:      50000 + id,
				PIDAlive: pidAlive,
				Cwd:      fac,
				Stdout:   &out,
				Stderr:   &errOut,
				Command: []string{"sh", "-c",
					`if ! mkdir "$1" 2>/dev/null; then echo overlap > "$2"; exit 9; fi; rmdir "$1"`,
					"sh", markerDir, overlapFile},
			})
			if code != 0 {
				t.Errorf("worker %d exited %d, stderr=%q", id, code, errOut.String())
			}
		}(i)
	}
	wg.Wait()

	if _, err := os.Stat(overlapFile); err == nil {
		t.Fatal("overlap marker was created: two commands held lock simultaneously")
	}
	if _, err := os.Stat(filepath.Join(lockDir, "excl.lock")); !os.IsNotExist(err) {
		t.Fatalf("lock directory left behind after all workers finished")
	}
}

func TestLock_R2_AC3_JournalAndStatus(t *testing.T) {
	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	// Minimal team.tsv and board/events.jsonl so status.Read works.
	if err := os.WriteFile(filepath.Join(fac, "team.tsv"), []byte("wf-impl\timplementer\tpi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fac, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	openData, _ := json.Marshal(map[string]any{"format": 1, "round": "wf-r7", "version": "0.6.0"})
	openEv, _ := json.Marshal(board.Event{Seq: 1, At: "2026-12-10T10:00:00.000Z", Actor: "factory", Type: "log.opened", Data: openData})
	if err := os.WriteFile(filepath.Join(fac, "board", "events.jsonl"), append(openEv, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	wtDir := filepath.Join(fac, "wt", "app", "feat-a")
	wantHead := makeGitRepo(t, wtDir)
	wantTop, err := git.TopLevel(wtDir)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// Sync files so the test inspects the held lock with status.Read before the command exits.
	readyFile := filepath.Join(t.TempDir(), "ready")
	releaseFile := filepath.Join(t.TempDir(), "release")
	inspectOut := filepath.Join(t.TempDir(), "inspect.txt")

	doneCh := make(chan int, 1)
	var errOut bytes.Buffer
	go func() {
		code := Execute(Options{
			Factory:  fac,
			Resource: "journal",
			Cwd:      wtDir,
			PaneID:   "w1:p2",
			Stderr:   &errOut,
			Command: []string{"sh", "-c",
				`{
					echo "PANE=$(cat "$LOCK_STATE/../pane")"
					echo "OWNER=$(cat "$LOCK_STATE/../owner")"
					echo "ROOT=$(cat "$LOCK_STATE/../root")"
					echo "HEAD=$(tr '\n' '|' < "$LOCK_STATE/../head")"
					test -d "$LOCK_STATE" && echo "STATE_DIR=yes"
				} > "$1"
				touch "$2"
				while [ ! -e "$3" ]; do :; done`,
				"sh", inspectOut, readyFile, releaseFile},
		})
		doneCh <- code
	}()

	// Wait for command to signal ready.
	deadline := time.Now().Add(5 * time.Second) // clock-bound
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for !fileExists(readyFile) {
		if time.Now().After(deadline) {
			_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
			t.Fatal("timed out waiting for journal command to start")
		}
		<-tick.C
	}

	// Verify round.ReadLocks and status.Read see the active lock as held by this factory.
	absFac, _ := filepath.Abs(fac)
	realFac, _ := filepath.EvalSymlinks(absFac)
	locks, err := round.ReadLocks(lockDir, absFac, realFac)
	if err != nil {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		t.Fatalf("ReadLocks: %v", err)
	}
	if len(locks) != 1 || locks[0].Name != "journal" || locks[0].State != "held" || locks[0].By != "this factory" {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		t.Fatalf("ReadLocks = %+v", locks)
	}
	st, err := status.Read(context.Background(), fac, status.Options{Herdr: &herdrtest.Fake{}})
	if err != nil {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		t.Fatalf("status.Read: %v", err)
	}
	if len(st.Data.Resources) != 1 || st.Data.Resources[0].Name != "journal" || st.Data.Resources[0].By != "this factory" {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		t.Fatalf("status.Read Resources = %+v", st.Data.Resources)
	}

	_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
	if code := <-doneCh; code != 0 {
		t.Fatalf("journal command exited %d, stderr=%q", code, errOut.String())
	}

	raw, err := os.ReadFile(inspectOut)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if !strings.Contains(got, "PANE=w1:p2\n") {
		t.Errorf("missing pane in journal:\n%s", got)
	}
	if !strings.Contains(got, "ROOT="+absFac+"\n") {
		t.Errorf("missing root in journal:\n%s", got)
	}
	if !strings.Contains(got, "HEAD="+wantTop+"|"+wantHead+"|\n") {
		t.Errorf("bad head in journal:\n%s\nwant %s|%s|", got, wantTop, wantHead)
	}
	if !strings.Contains(got, "STATE_DIR=yes\n") {
		t.Errorf("missing state/ dir:\n%s", got)
	}

	// Outside git and with telemetry disabled: neither head nor pane may be written.
	t.Setenv("OTEL_SDK_DISABLED", "true")
	nonGitDir := t.TempDir()
	var out bytes.Buffer
	errOut.Reset()
	code := Execute(Options{
		Factory:  fac,
		Resource: "nogit",
		Cwd:      nonGitDir,
		PaneID:   "w1:p2",
		Stdout:   &out,
		Stderr:   &errOut,
		Command: []string{"sh", "-c", `
if [ -e "$LOCK_STATE/../head" ]; then echo HAS_HEAD; else echo NO_HEAD; fi
if [ -e "$LOCK_STATE/../pane" ]; then echo HAS_PANE; else echo NO_PANE; fi
`},
	})
	if code != 0 || strings.TrimSpace(out.String()) != "NO_HEAD\nNO_PANE" {
		t.Fatalf("outside git / telemetry disabled: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
}

func TestLock_R2_AC4_NoHooksExitAndStdout(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	t.Setenv("LOCK_STATE", "/stale/inherited/state")

	// 1. Exact exit status 7, stdout isolated, stderr released, lock removed, LOCK_STATE overridden.
	var out, errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "plain",
		Cwd:      fac,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", `printf 'out|%s\n' "$LOCK_STATE"; exit 7`},
	})
	wantState := filepath.Join(lockDir, "plain.lock", "state")
	if code != 7 {
		t.Fatalf("code = %d, want 7", code)
	}
	if out.String() != "out|"+wantState+"\n" {
		t.Fatalf("stdout = %q, want %q", out.String(), "out|"+wantState+"\n")
	}
	if !strings.Contains(errOut.String(), "with-lock: plain released") {
		t.Fatalf("stderr = %q, want released notice", errOut.String())
	}
	if fileExists(filepath.Join(lockDir, "plain.lock")) {
		t.Fatal("plain.lock still exists after exit")
	}

	// 2. Signal-terminated command maps to 128 + sig (SIGKILL -> 137).
	out.Reset()
	errOut.Reset()
	code = Execute(Options{
		Factory:  fac,
		Resource: "sigkill",
		Cwd:      fac,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", "kill -KILL $$"},
	})
	if code != 137 {
		t.Fatalf("signal-killed command code = %d, want 137", code)
	}

	// 3. Missing command maps to 127.
	out.Reset()
	errOut.Reset()
	code = Execute(Options{
		Factory:  fac,
		Resource: "notfound",
		Cwd:      fac,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"/no/such/binary-factory-lock-test"},
	})
	if code != 127 {
		t.Fatalf("missing binary code = %d, want 127 (stderr=%q)", code, errOut.String())
	}

	// 4. Non-executable file maps to 126.
	nonExec := filepath.Join(t.TempDir(), "noexec")
	if err := os.WriteFile(nonExec, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	code = Execute(Options{
		Factory:  fac,
		Resource: "noexec",
		Cwd:      fac,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{nonExec},
	})
	if code != 126 {
		t.Fatalf("non-executable code = %d, want 126 (stderr=%q)", code, errOut.String())
	}
}

func TestLock_R2_AC5_StaleLockTakeover(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	deadAlive := func(int) bool { return false }

	// 1. Dead holder with root present (no post-owed): taken over cleanly.
	lockPath := filepath.Join(lockDir, "stale.lock")
	if err := os.MkdirAll(lockPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockPath, "owner"), []byte("999999 2026-12-10T00:00:00Z /tmp cmd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockPath, "root"), []byte(fac+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "stale",
		Cwd:      fac,
		PIDAlive: deadAlive,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", "echo ran"},
	})
	if code != 0 || strings.TrimSpace(out.String()) != "ran" {
		t.Fatalf("stale takeover: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "removing the stale lock of a dead process") {
		t.Errorf("stderr missing stale notice: %q", errOut.String())
	}
	if fileExists(filepath.Join(lockDir, "stale.dirty")) {
		t.Fatal("stale takeover created dirty file")
	}

	// 2. Dead pre-journal lock (root absent, no post-owed): notes older with-lock.
	legacyPath := filepath.Join(lockDir, "legacy.lock")
	if err := os.MkdirAll(legacyPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyPath, "owner"), []byte("999998 2026-12-10T00:00:00Z /tmp cmd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	code = Execute(Options{
		Factory:  fac,
		Resource: "legacy",
		Cwd:      fac,
		PIDAlive: deadAlive,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", "echo legacy-ok"},
	})
	if code != 0 || strings.TrimSpace(out.String()) != "legacy-ok" {
		t.Fatalf("legacy takeover: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "older with-lock") {
		t.Errorf("stderr missing older with-lock notice: %q", errOut.String())
	}
	if fileExists(filepath.Join(lockDir, "legacy.dirty")) {
		t.Fatal("legacy takeover created dirty file")
	}
}

func TestLock_R2_AC6_UnsignedLockOlderThanMinute(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	lockPath := filepath.Join(lockDir, "unsigned-old.lock")
	if err := os.MkdirAll(lockPath, 0o755); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	clk := clocktest.New(info.ModTime().Add(61 * time.Second)) // clock-bound

	var out, errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "unsigned-old",
		Cwd:      fac,
		Now:      clk.Now,
		After:    clk.After,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", "echo took-over"},
	})
	if code != 0 || strings.TrimSpace(out.String()) != "took-over" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "removing an unsigned lock older than a minute") {
		t.Errorf("stderr missing unsigned-lock notice: %q", errOut.String())
	}
}

func TestLock_R2_AC7_UnsignedLockWithinMinute(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	lockPath := filepath.Join(lockDir, "unsigned-new.lock")
	if err := os.MkdirAll(lockPath, 0o755); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	clk := clocktest.New(info.ModTime().Add(30 * time.Second)) // clock-bound

	doneCh := make(chan int, 1)
	var errOut bytes.Buffer
	go func() {
		doneCh <- Execute(Options{
			Factory:  fac,
			Resource: "unsigned-new",
			Cwd:      fac,
			Timeout:  1 * time.Second,  // clock-bound
			Poll:     30 * time.Second, // clock-bound
			Now:      clk.Now,
			After:    clk.After,
			Stderr:   &errOut,
			Command:  []string{"sh", "-c", "echo should-not-run"},
		})
	}()

	clk.BlockUntil(1)
	clk.Advance(1 * time.Second) // clock-bound
	code := <-doneCh
	if code != 75 {
		t.Fatalf("code = %d, want 75 (stderr=%q)", code, errOut.String())
	}
	if !dirExists(lockPath) {
		t.Fatal("unsigned lock <= 60s was removed")
	}
}
