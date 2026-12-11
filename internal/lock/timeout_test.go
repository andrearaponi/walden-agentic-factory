package lock

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

type helperSpec struct {
	Factory    string   `json:"factory"`
	Resource   string   `json:"resource"`
	RunTimeout int      `json:"run_timeout"`
	Cwd        string   `json:"cwd"`
	Command    []string `json:"command"`
	Setpgid    bool     `json:"-"`
}

// TestLockHelperProcess is invoked as a real OS subprocess by R5.AC5, R5.AC6,
// and R5.AC7 tests so OS signals (SIGTERM, SIGHUP, SIGKILL) hit a real Execute.
func TestLockHelperProcess(t *testing.T) {
	raw := os.Getenv("GO_LOCK_HELPER_SPEC")
	if raw == "" {
		return
	}
	var spec helperSpec
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		os.Exit(2)
	}
	code := Execute(Options{
		Factory:    spec.Factory,
		Resource:   spec.Resource,
		RunTimeout: time.Duration(spec.RunTimeout) * time.Second, // clock-bound
		Cwd:        spec.Cwd,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Notify:     func(string, string) {},
		Command:    spec.Command,
	})
	os.Exit(code)
}

func startLockHelper(t *testing.T, spec helperSpec) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestLockHelperProcess$")
	if spec.Setpgid {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
	cmd.Env = append(os.Environ(),
		"GO_LOCK_HELPER_SPEC="+string(payload),
		"OTEL_EXPORTER_OTLP_ENDPOINT=",
		"OTEL_SDK_DISABLED=true",
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func driveClockUntilDone(t *testing.T, clk *clocktest.Clock, doneCh <-chan int, step time.Duration, maxSteps int) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second) // clock-bound
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	steps := 0
	for {
		select {
		case code := <-doneCh:
			return code
		case <-tick.C:
			if time.Now().After(deadline) {
				t.Fatalf("timed out driving fake clock (steps=%d, asked=%v)", steps, clk.Asked())
			}
			if steps < maxSteps {
				clk.Advance(step)
				steps++
			}
		}
	}
}

func TestLock_R5_AC1_RunTimeoutFastExitAndEmptyStdin(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)

	// 1. Empty stdin under --run-timeout (Case A: no hooks).
	var out, errOut bytes.Buffer
	code := Execute(Options{
		Factory:    fac,
		Resource:   "rt-stdin-a",
		RunTimeout: 10 * time.Second, // clock-bound
		Cwd:        fac,
		Stdin:      strings.NewReader("must-not-read\n"),
		Stdout:     &out,
		Stderr:     &errOut,
		Command:    []string{"sh", "-c", `read -r x || true; echo "[$x]"`},
	})
	if code != 0 || out.String() != "[]\n" {
		t.Fatalf("Case A stdin: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}

	// 2. Empty stdin under --run-timeout (Case B: with hooks).
	writeHook(t, fac, "rt-stdin-b", "pre", "true\n")
	writeHook(t, fac, "rt-stdin-b", "post", "true\n")
	out.Reset()
	errOut.Reset()
	code = Execute(Options{
		Factory:    fac,
		Resource:   "rt-stdin-b",
		RunTimeout: 10 * time.Second, // clock-bound
		Cwd:        fac,
		Stdin:      strings.NewReader("must-not-read\n"),
		Stdout:     &out,
		Stderr:     &errOut,
		Command:    []string{"sh", "-c", `read -r x || true; echo "[$x]"`},
	})
	if code != 0 || out.String() != "[]\n" {
		t.Fatalf("Case B stdin: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}

	// 3. Fast exit preserves exit status 7.
	code = Execute(Options{
		Factory:    fac,
		Resource:   "rt-fast7",
		RunTimeout: 10 * time.Second, // clock-bound
		Cwd:        fac,
		Command:    []string{"sh", "-c", "exit 7"},
	})
	if code != 7 {
		t.Fatalf("fast exit code=%d, want 7", code)
	}

	// 4. Command spawns background child and exits before limit while post hook fails:
	// group was removed on fast exit, so --recover succeeds while background child still runs.
	bgPIDFile := filepath.Join(t.TempDir(), "bg.pid")
	postFailFlag := filepath.Join(t.TempDir(), "fail-once")
	if err := os.WriteFile(postFailFlag, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeHook(t, fac, "rt-bg", "pre", `echo saved > "$LOCK_STATE/data"`+"\n")
	writeHook(t, fac, "rt-bg", "post", `if [ -e "`+postFailFlag+`" ]; then rm -f "`+postFailFlag+`"; return 1; fi; true`+"\n")

	errOut.Reset()
	code = Execute(Options{
		Factory:    fac,
		Resource:   "rt-bg",
		RunTimeout: 10 * time.Second, // clock-bound
		PID:        99101,
		Cwd:        fac,
		Notify:     func(string, string) {},
		Stderr:     &errOut,
		Command:    []string{"sh", "-c", `sleep 60 </dev/null >/dev/null 2>&1 & echo $! > "$1"`, "sh", bgPIDFile},
	})
	if code != 0 {
		t.Fatalf("rt-bg run code=%d stderr=%q", code, errOut.String())
	}
	bgPID, err := strconv.Atoi(strings.TrimSpace(readFileString(bgPIDFile)))
	if err != nil || bgPID <= 0 {
		t.Fatalf("bad bgPID %q: %v", readFileString(bgPIDFile), err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(bgPID, syscall.SIGKILL)
	})
	if !round.ProcessAlive(bgPID) {
		t.Fatalf("background child %d should still be alive after fast exit", bgPID)
	}
	if fileExists(filepath.Join(lockDir, "rt-bg.lock", "group")) {
		t.Fatal("group file still exists after fast exit")
	}

	// --recover must succeed while background child still runs (real PGIDAlive checks group)!
	errOut.Reset()
	code = Execute(Options{
		Factory:  fac,
		Resource: "rt-bg",
		Mode:     ModeRecover,
		PIDAlive: func(p int) bool { return p != 99101 && round.ProcessAlive(p) },
		Cwd:      fac,
		Stderr:   &errOut,
	})
	if code != 0 {
		t.Fatalf("--recover while bg child runs: code=%d stderr=%q", code, errOut.String())
	}
	if !round.ProcessAlive(bgPID) {
		t.Fatal("background child was unexpectedly killed")
	}
}

func TestLock_R5_AC2_RunTimeoutKillsProcessGroup(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	// Subtest 1: command spawning a sleeping child + real bash post hook observing child dead.
	t.Run("child-spawning", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		childPIDFile := filepath.Join(t.TempDir(), "child.pid")
		postSaw := filepath.Join(t.TempDir(), "post-saw")

		writeHook(t, fac, "rt-child", "post", `
cpid=$(cat "`+childPIDFile+`" 2>/dev/null || true)
if [ -n "$cpid" ] && kill -0 "$cpid" 2>/dev/null; then
  echo ALIVE > "`+postSaw+`"
else
  echo DEAD > "`+postSaw+`"
fi
`)
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		errBuf := newSyncBuffer()
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:    fac,
				Resource:   "rt-child",
				RunTimeout: 1 * time.Second, // clock-bound
				Now:        clk.Now,
				After:      clk.After,
				Cwd:        fac,
				Stderr:     errBuf,
				Command:    []string{"sh", "-c", `sleep 300 </dev/null >/dev/null 2>&1 & echo $! > "$1"; wait`, "sh", childPIDFile},
			})
		}()

		waitForCondition(t, 5*time.Second, "child pid written", func() bool { // clock-bound
			return strings.TrimSpace(readFileString(childPIDFile)) != ""
		})
		clk.BlockUntil(1)
		code := driveClockUntilDone(t, clk, doneCh, 1*time.Second, 20) // clock-bound
		if code != 124 {
			t.Fatalf("code=%d, want 124 (stderr=%q)", code, errBuf.String())
		}
		if strings.TrimSpace(readFileString(postSaw)) != "DEAD" {
			t.Fatalf("post hook saw child %q, want DEAD", readFileString(postSaw))
		}
		if !strings.Contains(errBuf.String(), "exceeded --run-timeout 1s; stopping its processes (group ") {
			t.Errorf("stderr missing timeout notice: %q", errBuf.String())
		}
		if !strings.Contains(readFileString(filepath.Join(lockDir, "incidents.log")), "\trt-child\ttimed-out\t") {
			t.Errorf("incidents.log missing timed-out entry")
		}
		if fileExists(filepath.Join(lockDir, "rt-child.lock")) {
			t.Fatal("lock left behind after run timeout")
		}
	})

	// Subtest 2: SIGSTOP-stopped command woken by SIGCONT and killed cleanly before SIGKILL grace.
	t.Run("sigstop-command", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		pidFile := filepath.Join(t.TempDir(), "stopped.pid")
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		errBuf := newSyncBuffer()
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:    fac,
				Resource:   "rt-stop",
				RunTimeout: 1 * time.Second, // clock-bound
				Now:        clk.Now,
				After:      clk.After,
				Cwd:        fac,
				Stderr:     errBuf,
				Command:    []string{"sh", "-c", `echo $$ > "$1"; kill -STOP $$`, "sh", pidFile},
			})
		}()

		var stoppedPID int
		waitForCondition(t, 5*time.Second, "sigstop stopped", func() bool { // clock-bound
			p, err := strconv.Atoi(strings.TrimSpace(readFileString(pidFile)))
			if err != nil || p <= 0 {
				return false
			}
			stoppedPID = p
			out, err := exec.Command("ps", "-o", "state=", "-p", strconv.Itoa(p)).Output()
			return err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "T")
		})
		t.Cleanup(func() {
			if stoppedPID > 0 {
				_ = syscall.Kill(-stoppedPID, syscall.SIGKILL)
				_ = syscall.Kill(stoppedPID, syscall.SIGKILL)
			}
		})
		clk.BlockUntil(1)
		// Fire run-timeout once; then pace grace steps at 25ms so SIGTERM+SIGCONT
		// reaps the stopped process well before 5 grace polls, while omitting SIGCONT
		// exhausts all 5 grace polls (>= 6 timer asks).
		clk.Advance(1 * time.Second)                 // clock-bound
		deadline := time.Now().Add(10 * time.Second) // clock-bound
		tick := time.NewTicker(25 * time.Millisecond)
		defer tick.Stop()
		var code int
		steps := 0
	waitStop:
		for {
			select {
			case code = <-doneCh:
				break waitStop
			case <-tick.C:
				if time.Now().After(deadline) {
					t.Fatalf("timed out waiting for sigstop-command (asked=%v)", clk.Asked())
				}
				if steps < 20 {
					clk.Advance(1 * time.Second) // clock-bound
					steps++
				}
			}
		}
		if code != 124 {
			t.Fatalf("code=%d, want 124 (stderr=%q)", code, errBuf.String())
		}
		if got := len(clk.Asked()); got >= 6 {
			t.Fatalf("expected SIGCONT to wake stopped command before 5s SIGKILL grace (< 6 timer asks), got %d (%v)", got, clk.Asked())
		}
		if fileExists(filepath.Join(lockDir, "rt-stop.lock")) {
			t.Fatal("lock left behind after SIGSTOP timeout")
		}
	})

	// Subtest 3: SIGTERM-ignoring child escalated to SIGKILL after 5s grace on fake clock (zero wall sleeps).
	t.Run("sigterm-ignoring", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		childPIDFile := filepath.Join(t.TempDir(), "ign.pid")
		postSaw := filepath.Join(t.TempDir(), "ign-post-saw")

		writeHook(t, fac, "rt-ign", "post", `
cpid=$(cat "`+childPIDFile+`" 2>/dev/null || true)
if [ -n "$cpid" ] && kill -0 "$cpid" 2>/dev/null; then
  echo ALIVE > "`+postSaw+`"
else
  echo DEAD > "`+postSaw+`"
fi
`)
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		errBuf := newSyncBuffer()
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:    fac,
				Resource:   "rt-ign",
				RunTimeout: 1 * time.Second, // clock-bound
				Now:        clk.Now,
				After:      clk.After,
				Cwd:        fac,
				Stderr:     errBuf,
				Command:    []string{"sh", "-c", `trap '' TERM; echo $$ > "$1"; exec sleep 300`, "sh", childPIDFile},
			})
		}()

		waitForCondition(t, 5*time.Second, "ign pid written", func() bool { // clock-bound
			return strings.TrimSpace(readFileString(childPIDFile)) != ""
		})
		clk.BlockUntil(1)
		code := driveClockUntilDone(t, clk, doneCh, 1*time.Second, 25) // clock-bound
		if code != 124 {
			t.Fatalf("code=%d, want 124 (stderr=%q)", code, errBuf.String())
		}
		if strings.TrimSpace(readFileString(postSaw)) != "DEAD" {
			t.Fatalf("post hook saw SIGTERM-ignoring child %q, want DEAD", readFileString(postSaw))
		}
		// Must have polled at least 5 grace steps (plus 1 run-timeout timer = >= 6 calls).
		if got := len(clk.Asked()); got < 6 {
			t.Errorf("expected >= 6 timer asks (1 run-timeout + 5 grace), got %d (%v)", got, clk.Asked())
		}
		if !strings.Contains(readFileString(filepath.Join(lockDir, "incidents.log")), "\trt-ign\ttimed-out\t") {
			t.Errorf("incidents.log missing rt-ign timed-out entry")
		}
	})
}

func TestLock_R5_AC3_SignalsDuringWait(t *testing.T) {
	for _, telMode := range []struct {
		name     string
		endpoint string
		disabled string
	}{
		{"telemetry-off", "", "true"},
		{"telemetry-on", "http://127.0.0.1:4318", ""},
	} {
		t.Run(telMode.name, func(t *testing.T) {
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", telMode.endpoint)
			t.Setenv("OTEL_SDK_DISABLED", telMode.disabled)
			for _, tc := range []struct {
				name string
				sig  os.Signal
				want int
			}{
				{"SIGHUP", syscall.SIGHUP, 129},
				{"SIGINT", syscall.SIGINT, 130},
				{"SIGTERM", syscall.SIGTERM, 143},
			} {
				lockDir := t.TempDir()
				fac := makeTestFactory(t, lockDir)
				seedHeldLock(t, lockDir, "wsig", 72001, fac)
				marker := filepath.Join(t.TempDir(), "ran")
				clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
				sigCh := make(chan os.Signal, 1)
				doneCh := make(chan int, 1)
				go func() {
					doneCh <- Execute(Options{
						Factory:  fac,
						Resource: "wsig",
						Poll:     30 * time.Second, // clock-bound
						Now:      clk.Now,
						After:    clk.After,
						Signals:  sigCh,
						Watch:    func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
						PID:      72002,
						PIDAlive: func(p int) bool { return p == 72001 || p == 72002 },
						Cwd:      fac,
						Command:  []string{"sh", "-c", `touch "$1"`, "sh", marker},
					})
				}()
				clk.BlockUntil(1)
				sigCh <- tc.sig
				if code := <-doneCh; code != tc.want {
					t.Errorf("%s/%s: code=%d, want %d", telMode.name, tc.name, code, tc.want)
				}
				if fileExists(marker) {
					t.Errorf("%s/%s: command ran despite signal in wait", telMode.name, tc.name)
				}
				if entries, _ := os.ReadDir(filepath.Join(lockDir, "wsig.queue")); len(entries) != 0 {
					t.Errorf("%s/%s: queue not cleaned up", telMode.name, tc.name)
				}
			}
		})
	}
}

func TestLock_R5_AC4_SignalsDuringHold(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	// 1. SIGTERM (143), SIGINT (143), and SIGHUP (129) during --run-timeout 60 with hooks + sleeping child.
	for _, tc := range []struct {
		name string
		sig  os.Signal
		want int
	}{
		{"rt-SIGTERM", syscall.SIGTERM, 143},
		{"rt-SIGINT", syscall.SIGINT, 143},
		{"rt-SIGHUP", syscall.SIGHUP, 129},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lockDir := t.TempDir()
			fac := makeTestFactory(t, lockDir)
			childPIDFile := filepath.Join(t.TempDir(), "child.pid")
			postSaw := filepath.Join(t.TempDir(), "post-saw")
			writeHook(t, fac, "hsig", "post", `
cpid=$(cat "`+childPIDFile+`" 2>/dev/null || true)
if [ -n "$cpid" ] && kill -0 "$cpid" 2>/dev/null; then echo ALIVE > "`+postSaw+`"; else echo DEAD > "`+postSaw+`"; fi
`)
			clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
			sigCh := make(chan os.Signal, 1)
			doneCh := make(chan int, 1)
			go func() {
				doneCh <- Execute(Options{
					Factory:    fac,
					Resource:   "hsig",
					RunTimeout: 60 * time.Second, // clock-bound
					Now:        clk.Now,
					After:      clk.After,
					Signals:    sigCh,
					Cwd:        fac,
					Command:    []string{"sh", "-c", `sleep 300 </dev/null >/dev/null 2>&1 & echo $! > "$1"; wait`, "sh", childPIDFile},
				})
			}()
			waitForCondition(t, 5*time.Second, "child pid", func() bool { return strings.TrimSpace(readFileString(childPIDFile)) != "" }) // clock-bound
			clk.BlockUntil(1)
			sigCh <- tc.sig
			code := driveClockUntilDone(t, clk, doneCh, 1*time.Second, 20) // clock-bound
			if code != tc.want {
				t.Fatalf("code=%d, want %d", code, tc.want)
			}
			if strings.TrimSpace(readFileString(postSaw)) != "DEAD" {
				t.Fatalf("post saw %q, want DEAD", readFileString(postSaw))
			}
			if fileExists(filepath.Join(lockDir, "hsig.lock")) {
				t.Fatal("lock left behind")
			}
		})
	}

	// 2. SIGTERM arriving during the post-timeout kill window of a SIGTERM-ignoring child.
	t.Run("post-timeout-window", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		childPIDFile := filepath.Join(t.TempDir(), "ign2.pid")
		postSaw := filepath.Join(t.TempDir(), "ign2-saw")
		writeHook(t, fac, "hsig-win", "post", `
cpid=$(cat "`+childPIDFile+`" 2>/dev/null || true)
if [ -n "$cpid" ] && kill -0 "$cpid" 2>/dev/null; then echo ALIVE > "`+postSaw+`"; else echo DEAD > "`+postSaw+`"; fi
`)
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		sigCh := make(chan os.Signal, 1)
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:    fac,
				Resource:   "hsig-win",
				RunTimeout: 1 * time.Second, // clock-bound
				Now:        clk.Now,
				After:      clk.After,
				Signals:    sigCh,
				Cwd:        fac,
				Command:    []string{"sh", "-c", `trap '' TERM; echo $$ > "$1"; exec sleep 300`, "sh", childPIDFile},
			})
		}()
		waitForCondition(t, 5*time.Second, "ign2 pid", func() bool { return strings.TrimSpace(readFileString(childPIDFile)) != "" }) // clock-bound
		clk.BlockUntil(1)
		// Fire run-timeout: timed-out file is written and endGroup enters 5s grace window.
		clk.Advance(1 * time.Second)                                       // clock-bound
		waitForCondition(t, 5*time.Second, "timed-out file", func() bool { // clock-bound
			return fileExists(filepath.Join(lockDir, "hsig-win.lock", "timed-out"))
		})
		clk.BlockUntil(1)
		// Send SIGTERM during the post-timeout kill window!
		sigCh <- syscall.SIGTERM
		code := driveClockUntilDone(t, clk, doneCh, 1*time.Second, 20) // clock-bound
		if code != 143 {
			t.Fatalf("code=%d, want 143", code)
		}
		if strings.TrimSpace(readFileString(postSaw)) != "DEAD" {
			t.Fatalf("post saw %q, want DEAD", readFileString(postSaw))
		}
		if fileExists(filepath.Join(lockDir, "hsig-win.lock")) {
			t.Fatal("lock left behind")
		}
	})

	// 3. SIGTERM arriving during $PRE skips command and runs $POST.
	t.Run("during-pre", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		preReady := filepath.Join(t.TempDir(), "pre-ready")
		preGo := filepath.Join(t.TempDir(), "pre-go")
		cmdMarker := filepath.Join(t.TempDir(), "cmd-ran")
		postMarker := filepath.Join(t.TempDir(), "post-ran")

		writeHook(t, fac, "hsig-pre", "pre", `touch "`+preReady+`"; while [ ! -e "`+preGo+`" ]; do :; done`+"\n")
		writeHook(t, fac, "hsig-pre", "post", `echo ran > "`+postMarker+`"`+"\n")
		sigCh := make(chan os.Signal, 1)
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "hsig-pre",
				Signals:  sigCh,
				Cwd:      fac,
				Command:  []string{"sh", "-c", `touch "$1"`, "sh", cmdMarker},
			})
		}()
		waitForCondition(t, 5*time.Second, "pre ready", func() bool { return fileExists(preReady) }) // clock-bound
		sigCh <- syscall.SIGTERM
		_ = os.WriteFile(preGo, []byte("go"), 0o644)
		if code := <-doneCh; code != 143 {
			t.Fatalf("during-pre code=%d, want 143", code)
		}
		if fileExists(cmdMarker) {
			t.Fatal("command ran despite SIGTERM during pre hook")
		}
		if !fileExists(postMarker) {
			t.Fatal("post hook did not run after SIGTERM during pre hook")
		}
		if fileExists(filepath.Join(lockDir, "hsig-pre.lock")) {
			t.Fatal("lock left behind")
		}
	})

	// 4. --run-timeout == 0 with hooks (cmd_pid path: SIGTERM and SIGINT both -> 143 and terminate background job) and without hooks (Case A).
	for _, tc := range []struct {
		name string
		sig  os.Signal
		want int
	}{
		{"no-rt-with-hooks-SIGTERM", syscall.SIGTERM, 143},
		{"no-rt-with-hooks-SIGINT", syscall.SIGINT, 143},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lockDir := t.TempDir()
			fac := makeTestFactory(t, lockDir)
			cmdPIDFile := filepath.Join(t.TempDir(), "cmd.pid")
			postMarker := filepath.Join(t.TempDir(), "post-ran")
			writeHook(t, fac, "nort", "post", `echo ran > "`+postMarker+`"`+"\n")
			sigCh := make(chan os.Signal, 1)
			doneCh := make(chan int, 1)
			go func() {
				doneCh <- Execute(Options{
					Factory:  fac,
					Resource: "nort",
					Signals:  sigCh,
					Cwd:      fac,
					Command:  []string{"sh", "-c", `echo $$ > "$1"; exec sleep 60`, "sh", cmdPIDFile},
				})
			}()
			waitForCondition(t, 5*time.Second, "cmd pid", func() bool { return strings.TrimSpace(readFileString(cmdPIDFile)) != "" }) // clock-bound
			cmdPID, _ := strconv.Atoi(strings.TrimSpace(readFileString(cmdPIDFile)))
			t.Cleanup(func() {
				if cmdPID > 0 {
					_ = syscall.Kill(cmdPID, syscall.SIGKILL)
				}
			})
			sigCh <- tc.sig
			var code int
			select {
			case code = <-doneCh:
			case <-time.After(5 * time.Second): // clock-bound
				t.Fatalf("%s: Execute hung waiting for child %d to terminate", tc.name, cmdPID)
			}
			if code != tc.want {
				t.Fatalf("%s: code=%d, want %d", tc.name, code, tc.want)
			}
			if !fileExists(postMarker) {
				t.Fatal("post hook did not run")
			}
			if fileExists(filepath.Join(lockDir, "nort.lock")) {
				t.Fatal("lock left behind")
			}
		})
	}

	// 5. Case A (no hooks) with --run-timeout > 0 interrupted by SIGTERM (143).
	t.Run("rt-no-hooks-SIGTERM", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		childPIDFile := filepath.Join(t.TempDir(), "plain-child.pid")
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		sigCh := make(chan os.Signal, 1)
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:    fac,
				Resource:   "rt-plain-sig",
				RunTimeout: 60 * time.Second, // clock-bound
				Now:        clk.Now,
				After:      clk.After,
				Signals:    sigCh,
				Cwd:        fac,
				Command:    []string{"sh", "-c", `sleep 300 </dev/null >/dev/null 2>&1 & echo $! > "$1"; wait`, "sh", childPIDFile},
			})
		}()
		waitForCondition(t, 5*time.Second, "plain child pid", func() bool { return strings.TrimSpace(readFileString(childPIDFile)) != "" }) // clock-bound
		childPID, _ := strconv.Atoi(strings.TrimSpace(readFileString(childPIDFile)))
		t.Cleanup(func() {
			if childPID > 0 {
				_ = syscall.Kill(childPID, syscall.SIGKILL)
			}
		})
		clk.BlockUntil(1)
		sigCh <- syscall.SIGTERM
		code := driveClockUntilDone(t, clk, doneCh, 1*time.Second, 20) // clock-bound
		if code != 143 {
			t.Fatalf("rt-no-hooks-SIGTERM: code=%d, want 143", code)
		}
		if round.ProcessAlive(childPID) {
			t.Fatalf("child %d still alive after Case A --run-timeout SIGTERM", childPID)
		}
		if fileExists(filepath.Join(lockDir, "rt-plain-sig.lock")) {
			t.Fatal("lock left behind")
		}
	})

	t.Run("no-rt-no-hooks", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		cmdReady := filepath.Join(t.TempDir(), "cmd-ready2")
		sigCh := make(chan os.Signal, 1)
		doneCh := make(chan int, 1)
		go func() {
			doneCh <- Execute(Options{
				Factory:  fac,
				Resource: "nort-plain",
				Signals:  sigCh,
				Cwd:      fac,
				Command:  []string{"sh", "-c", `touch "$1"; exec sleep 60`, "sh", cmdReady},
			})
		}()
		waitForCondition(t, 5*time.Second, "cmd ready2", func() bool { return fileExists(cmdReady) }) // clock-bound
		sigCh <- syscall.SIGHUP
		if code := <-doneCh; code != 129 {
			t.Fatalf("no-rt-no-hooks code=%d, want 129", code)
		}
		if fileExists(filepath.Join(lockDir, "nort-plain.lock")) {
			t.Fatal("lock left behind")
		}
	})
}

func TestLock_R5_AC4_HookShellWaitLoopPreservesStatus(t *testing.T) {
	t.Run("reap-with-signal-not-127", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		postMarker := filepath.Join(t.TempDir(), "post-ran")
		// Simulate bash receiving SIGTERM at the exact instant wait reaps the
		// child with status 143: the first wait call reaps the child and sets
		// _wl_sig=143, causing the loop to call wait again on the already-reaped
		// PID (which returns 127). The hook shell must preserve 143, not 127.
		writeHook(t, fac, "wloop1", "pre", `
_test_wait_calls=0
wait() {
  _test_wait_calls=$((_test_wait_calls + 1))
  if [ "$_test_wait_calls" -eq 1 ]; then
    _test_rc=0
    builtin wait "$@" || _test_rc=$?
    builtin wait
    _wl_sig=143
    return "$_test_rc"
  fi
  builtin wait "$@"
}
`)
		writeHook(t, fac, "wloop1", "post", `echo ran > "`+postMarker+`"`+"\n")
		code := Execute(Options{
			Factory:  fac,
			Resource: "wloop1",
			Cwd:      fac,
			Command:  []string{"sh", "-c", "kill -TERM $$"},
		})
		if code != 143 {
			t.Fatalf("reap-with-signal-not-127: code=%d, want 143", code)
		}
		if !fileExists(postMarker) {
			t.Fatal("post hook did not run")
		}
		if fileExists(filepath.Join(lockDir, "wloop1.lock")) {
			t.Fatal("lock left behind")
		}
	})

	t.Run("double-signal-after-reap", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		writeHook(t, fac, "wloop2", "pre", `
_test_wait_calls=0
wait() {
  _test_wait_calls=$((_test_wait_calls + 1))
  if [ "$_test_wait_calls" -eq 1 ]; then
    _test_rc=0
    builtin wait "$@" || _test_rc=$?
    builtin wait
    _wl_sig=143
    return "$_test_rc"
  fi
  if [ "$_test_wait_calls" -eq 2 ]; then
    _test_rc=0
    builtin wait "$@" || _test_rc=$?
    _wl_sig=129
    return "$_test_rc"
  fi
  builtin wait "$@"
}
`)
		writeHook(t, fac, "wloop2", "post", ":\n")
		code := Execute(Options{
			Factory:  fac,
			Resource: "wloop2",
			Cwd:      fac,
			Command:  []string{"sh", "-c", "kill -TERM $$"},
		})
		if code != 143 {
			t.Fatalf("double-signal-after-reap: code=%d, want 143", code)
		}
	})

	t.Run("real-127-without-signal", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		writeHook(t, fac, "wloop3", "post", ":\n")
		code := Execute(Options{
			Factory:  fac,
			Resource: "wloop3",
			Cwd:      fac,
			Command:  []string{"sh", "-c", "exit 127"},
		})
		if code != 127 {
			t.Fatalf("real-127-without-signal: code=%d, want 127", code)
		}
	})

	t.Run("interrupted-wait-then-real-exit", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		writeHook(t, fac, "wloop4", "pre", `
_test_wait_calls=0
wait() {
  _test_wait_calls=$((_test_wait_calls + 1))
  if [ "$_test_wait_calls" -eq 1 ]; then
    _wl_sig=143
    return 143
  fi
  builtin wait "$@"
}
`)
		writeHook(t, fac, "wloop4", "post", ":\n")
		code := Execute(Options{
			Factory:  fac,
			Resource: "wloop4",
			Cwd:      fac,
			Command:  []string{"sh", "-c", "exit 7"},
		})
		if code != 7 {
			t.Fatalf("interrupted-wait-then-real-exit: code=%d, want 7", code)
		}
	})
}

func TestLock_R5_AC5_SignalMaskingDuringPostHook(t *testing.T) {
	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	shared := filepath.Join(t.TempDir(), "shared")
	if err := os.WriteFile(shared, []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	postReady := filepath.Join(t.TempDir(), "post-ready")
	postGo := filepath.Join(t.TempDir(), "post-go")

	writeHook(t, fac, "slowpost", "pre", `cp "`+shared+`" "$LOCK_STATE/orig"`+"\n")
	writeHook(t, fac, "slowpost", "post", `
sh -c 'touch "$1"; while [ ! -e "$2" ]; do :; done; cp "$3" "$4"' sh "`+postReady+`" "`+postGo+`" "$LOCK_STATE/orig" "`+shared+`"
`)

	cmd := startLockHelper(t, helperSpec{
		Factory:  fac,
		Resource: "slowpost",
		Cwd:      fac,
		Command:  []string{"sh", "-c", `echo branch > "$1"`, "sh", shared},
		Setpgid:  true,
	})
	t.Cleanup(func() {
		_ = os.WriteFile(postGo, []byte("go"), 0o644)
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	waitForCondition(t, 5*time.Second, "post hook started", func() bool { return fileExists(postReady) }) // clock-bound

	// Send real SIGTERM and SIGHUP to the whole process group (Go wrapper, bash hook shell, and $POST child).
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGHUP)
	// Give the kernel a short moment to deliver signals, then let post hook complete.
	<-time.After(50 * time.Millisecond)
	_ = os.WriteFile(postGo, []byte("go"), 0o644)

	if err := cmd.Wait(); err != nil {
		t.Fatalf("helper failed after signals during post hook: %v", err)
	}
	if strings.TrimSpace(readFileString(shared)) != "main" {
		t.Fatalf("shared state not restored: %q", readFileString(shared))
	}
	if fileExists(filepath.Join(lockDir, "slowpost.lock")) || fileExists(filepath.Join(lockDir, "slowpost.dirty")) {
		t.Fatal("lock or dirty remains after post hook finished")
	}
}

func TestLock_R5_AC6_OrphanedGroupHoldsLock(t *testing.T) {
	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	readyFile := filepath.Join(t.TempDir(), "orphan-ready")

	cmd := startLockHelper(t, helperSpec{
		Factory:    fac,
		Resource:   "orphan6",
		RunTimeout: 60,
		Cwd:        fac,
		Command:    []string{"sh", "-c", `sleep 300 </dev/null >/dev/null 2>&1 & touch "$1"; wait`, "sh", readyFile},
	})
	waitForCondition(t, 5*time.Second, "orphan6 ready", func() bool { // clock-bound
		return fileExists(readyFile) && strings.TrimSpace(readFileString(filepath.Join(lockDir, "orphan6.lock", "group"))) != ""
	})
	pgid, err := strconv.Atoi(strings.TrimSpace(readFileString(filepath.Join(lockDir, "orphan6.lock", "group"))))
	if err != nil || pgid <= 0 {
		t.Fatalf("bad pgid: %v", err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	})

	// Kill the holder wrapper with SIGKILL and reap it while its command's child runs.
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if !round.ProcessGroupAlive(pgid) {
		t.Fatalf("expected orphaned group %d to still be alive", pgid)
	}

	// Waiter sees dead holder + live group -> waits and exits 75 (NOT 76), naming process group <pgid>.
	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	var errOut bytes.Buffer
	doneCh := make(chan int, 1)
	go func() {
		doneCh <- Execute(Options{
			Factory:  fac,
			Resource: "orphan6",
			Timeout:  1 * time.Second,  // clock-bound
			Poll:     30 * time.Second, // clock-bound
			Now:      clk.Now,
			After:    clk.After,
			Watch:    func(...string) (DirWatcher, error) { return nilWatcher{}, nil },
			Cwd:      fac,
			Stderr:   &errOut,
			Command:  []string{"true"},
		})
	}()
	clk.BlockUntil(1)
	clk.Advance(1 * time.Second) // clock-bound
	if code := <-doneCh; code != 75 {
		t.Fatalf("waiter behind orphan group: code=%d, want 75 (stderr=%q)", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "process group "+strconv.Itoa(pgid)) {
		t.Errorf("stderr did not name process group %d: %q", pgid, errOut.String())
	}
	if fileExists(filepath.Join(lockDir, "orphan6.dirty")) {
		t.Fatal("orphan group must not be marked dirty while alive")
	}

	// --clear and --recover both refuse with exit 1 leaving owner intact.
	errOut.Reset()
	if code := Execute(Options{Factory: fac, Resource: "orphan6", Mode: ModeClear, Cwd: fac, Stderr: &errOut}); code != 1 {
		t.Fatalf("--clear behind orphan group: code=%d, want 1 (stderr=%q)", code, errOut.String())
	}
	if !fileExists(filepath.Join(lockDir, "orphan6.lock", "owner")) {
		t.Fatal("owner removed by refused --clear")
	}
	// Even if a dirty file exists, --recover refuses while group runs.
	_ = os.WriteFile(filepath.Join(lockDir, "orphan6.dirty"), []byte("dirty\n"), 0o644)
	errOut.Reset()
	if code := Execute(Options{Factory: fac, Resource: "orphan6", Mode: ModeRecover, Cwd: fac, Stderr: &errOut}); code != 1 {
		t.Fatalf("--recover behind orphan group: code=%d, want 1 (stderr=%q)", code, errOut.String())
	}
}

func TestLock_R5_AC7_OrphanedGroupReleaseOrDirty(t *testing.T) {
	// Case 1: resource without hooks -> once orphan group dies, next call takes over (exit 0).
	t.Run("no-hooks-takeover", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		readyFile := filepath.Join(t.TempDir(), "o7a-ready")
		cmd := startLockHelper(t, helperSpec{
			Factory:    fac,
			Resource:   "orphan7a",
			RunTimeout: 60,
			Cwd:        fac,
			Command:    []string{"sh", "-c", `sleep 300 </dev/null >/dev/null 2>&1 & touch "$1"; wait`, "sh", readyFile},
		})
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
		waitForCondition(t, 5*time.Second, "o7a ready", func() bool { // clock-bound
			return fileExists(readyFile) && strings.TrimSpace(readFileString(filepath.Join(lockDir, "orphan7a.lock", "group"))) != ""
		})
		pgid, _ := strconv.Atoi(strings.TrimSpace(readFileString(filepath.Join(lockDir, "orphan7a.lock", "group"))))
		t.Cleanup(func() {
			if pgid > 0 {
				_ = syscall.Kill(-pgid, syscall.SIGKILL)
			}
		})
		_ = cmd.Process.Kill()
		_ = cmd.Wait()

		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		waitForCondition(t, 5*time.Second, "o7a group dead", func() bool { return !round.ProcessGroupAlive(pgid) }) // clock-bound

		var out bytes.Buffer
		code := Execute(Options{
			Factory:  fac,
			Resource: "orphan7a",
			Cwd:      fac,
			Stdout:   &out,
			Command:  []string{"sh", "-c", "echo recovered-plain"},
		})
		if code != 0 || strings.TrimSpace(out.String()) != "recovered-plain" {
			t.Fatalf("after orphan group died (no hooks): code=%d stdout=%q", code, out.String())
		}
	})

	// Case 2: resource with hooks (post-owed) -> once orphan group dies, next call marks dirty and exits 76.
	t.Run("post-owed-dirty", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		writeHook(t, fac, "orphan7b", "pre", `echo state > "$LOCK_STATE/s"`+"\n")
		writeHook(t, fac, "orphan7b", "post", "true\n")
		readyFile := filepath.Join(t.TempDir(), "o7b-ready")
		cmd := startLockHelper(t, helperSpec{
			Factory:    fac,
			Resource:   "orphan7b",
			RunTimeout: 60,
			Cwd:        fac,
			Command:    []string{"sh", "-c", `sleep 300 </dev/null >/dev/null 2>&1 & touch "$1"; wait`, "sh", readyFile},
		})
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
		waitForCondition(t, 5*time.Second, "o7b ready", func() bool { // clock-bound
			return fileExists(readyFile) && strings.TrimSpace(readFileString(filepath.Join(lockDir, "orphan7b.lock", "group"))) != ""
		})
		pgid, _ := strconv.Atoi(strings.TrimSpace(readFileString(filepath.Join(lockDir, "orphan7b.lock", "group"))))
		t.Cleanup(func() {
			if pgid > 0 {
				_ = syscall.Kill(-pgid, syscall.SIGKILL)
			}
		})
		_ = cmd.Process.Kill()
		_ = cmd.Wait()

		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		waitForCondition(t, 5*time.Second, "o7b group dead", func() bool { return !round.ProcessGroupAlive(pgid) }) // clock-bound

		var errOut bytes.Buffer
		code := Execute(Options{
			Factory:  fac,
			Resource: "orphan7b",
			Cwd:      fac,
			Notify:   func(string, string) {},
			Stderr:   &errOut,
			Command:  []string{"true"},
		})
		if code != 76 || !fileExists(filepath.Join(lockDir, "orphan7b.dirty")) {
			t.Fatalf("after orphan group died (post-owed): code=%d dirty=%v stderr=%q", code, fileExists(filepath.Join(lockDir, "orphan7b.dirty")), errOut.String())
		}
	})
}

func TestLock_R6_AC3_AllFiveIncidents(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)

	// 1. timed-out
	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	ready := filepath.Join(t.TempDir(), "to-ready")
	doneCh := make(chan int, 1)
	go func() {
		doneCh <- Execute(Options{
			Factory:    fac,
			Resource:   "inc-to",
			RunTimeout: 1 * time.Second, // clock-bound
			Now:        clk.Now,
			After:      clk.After,
			Cwd:        fac,
			Command:    []string{"sh", "-c", `touch "$1"; exec sleep 60`, "sh", ready},
		})
	}()
	waitForCondition(t, 5*time.Second, "to-ready", func() bool { return fileExists(ready) }) // clock-bound
	clk.BlockUntil(1)
	if code := driveClockUntilDone(t, clk, doneCh, 1*time.Second, 20); code != 124 { // clock-bound
		t.Fatalf("timeout code=%d, want 124", code)
	}

	// 2. dirty (post-hook failure), 3. recover-failed, 4. recovered
	failToggle := filepath.Join(t.TempDir(), "fail-post")
	_ = os.WriteFile(failToggle, []byte("1"), 0o644)
	writeHook(t, fac, "inc-rec", "pre", `echo ok > "$LOCK_STATE/x"`+"\n")
	writeHook(t, fac, "inc-rec", "post", `if [ -e "`+failToggle+`" ]; then return 2; fi; true`+"\n")

	Execute(Options{Factory: fac, Resource: "inc-rec", PID: 99102, Cwd: fac, Notify: func(string, string) {}, Command: []string{"true"}})
	deadHolder := func(p int) bool { return p != 99102 && round.ProcessAlive(p) }
	if code := Execute(Options{Factory: fac, Resource: "inc-rec", Mode: ModeRecover, PIDAlive: deadHolder, Cwd: fac}); code != 1 {
		t.Fatalf("recover-failed code=%d, want 1", code)
	}
	_ = os.Remove(failToggle)
	if code := Execute(Options{Factory: fac, Resource: "inc-rec", Mode: ModeRecover, PIDAlive: deadHolder, Cwd: fac}); code != 0 {
		t.Fatalf("recovered code=%d, want 0", code)
	}

	// 5. cleared
	seedDeadPostOwed(t, lockDir, "inc-clr", fac, 99888)
	if code := Execute(Options{Factory: fac, Resource: "inc-clr", Mode: ModeClear, Cwd: fac, PIDAlive: func(int) bool { return false }}); code != 0 {
		t.Fatalf("clear code=%d, want 0", code)
	}

	raw := readFileString(filepath.Join(lockDir, "incidents.log"))
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d incident lines, want 5:\n%s", len(lines), raw)
	}
	wantKinds := []string{"timed-out", "dirty", "recover-failed", "recovered", "cleared"}
	tsRe := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`)
	for i, line := range lines {
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			t.Fatalf("line %d does not have 4 TAB fields: %q", i+1, line)
		}
		if !tsRe.MatchString(fields[0]) {
			t.Errorf("line %d bad UTC timestamp: %q", i+1, fields[0])
		}
		if fields[2] != wantKinds[i] {
			t.Errorf("line %d kind = %q, want %q (line=%q)", i+1, fields[2], wantKinds[i], line)
		}
		if fields[3] == "" {
			t.Errorf("line %d empty detail: %q", i+1, line)
		}
	}
}
