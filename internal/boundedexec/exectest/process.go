package exectest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/boundedexec"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
)

const bound = 8 * time.Second // clock-bound

type After = func(time.Duration) <-chan time.Time
type Call func(context.Context, string, After) (stdout, why string)

func Environment(t *testing.T, endpoint string) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", endpoint)
	t.Setenv("OTEL_SDK_DISABLED", "false")
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "500")
	t.Setenv("FACTORY_OTEL_CAPTURE", "metadata")
	t.Setenv("PROBE_RECEIPT", "")
}

func Python(t *testing.T) string {
	path, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func Cases(t *testing.T, limit time.Duration, capture bool, call Call) {
	Environment(t, "")
	t.Run("writers-started", func(t *testing.T) { checkWriters(t, capture, true) })
	t.Run("writers-start-failed", func(t *testing.T) { checkWriters(t, capture, false) })
	for _, scenario := range []string{"stdout-0", "stderr-0", "stdout-7", "stderr-7", "timeout", "cancel", "prefix-65536-0", "prefix-65537-0", "prefix-65536-7", "prefix-65537-7"} {
		t.Run(scenario, func(t *testing.T) {
			out, why := Drive(t, Python(t), t.TempDir(), scenario, limit, call)
			var wantOut, wantWhy string
			switch {
			case scenario == "timeout":
				wantWhy = fmt.Sprintf("no answer in %g s", limit.Seconds())
			case scenario == "cancel":
				wantWhy = "context canceled"
			case strings.HasPrefix(scenario, "prefix-"):
				if strings.HasSuffix(scenario, "-7") {
					wantWhy = "last"
				} else if capture {
					wantOut = strings.Repeat("a", 65535) + "z"
				}
			case strings.HasSuffix(scenario, "-7"):
				wantWhy = "status 7"
				if capture {
					wantWhy = "exit 7"
				}
			}
			if out != wantOut || why != wantWhy {
				t.Fatalf("stdout %d bytes, reason %q; want %d bytes, %q", len(out), why, len(wantOut), wantWhy)
			}
		})
	}
}

// Inspect the actual parent handles, not process-wide descriptor counts.
// A bounded drain can hide a leaked writer even when every byte is correct.
func checkWriters(t *testing.T, capture, start bool) {
	program := filepath.Join(t.TempDir(), "helper")
	if start {
		if err := os.WriteFile(program, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(program)
	check := func(name string, w io.Writer) {
		f, ok := w.(*os.File)
		if !ok || f == nil {
			t.Errorf("missing %s pipe writer", name)
		} else if _, err := f.Stat(); !errors.Is(err, os.ErrClosed) {
			t.Errorf("parent %s writer not closed: Stat returned %v", name, err)
			_ = f.Close()
		}
	}
	checkParent := func() {
		check("stderr", cmd.Stderr)
		if capture {
			check("stdout", cmd.Stdout)
		}
	}
	armed := false
	after := func(d time.Duration) <-chan time.Time {
		armed = true
		checkParent() // Start succeeded; the timer must not precede close.
		return time.After(d)
	}
	r := boundedexec.Run(context.Background(), cmd, after, bound, boundedexec.StdoutMode(capture))
	if start {
		if !armed || r.Outcome != boundedexec.Completed || r.Err != nil {
			t.Fatalf("expected successful start and wait, armed=%t result=%+v", armed, r)
		}
	} else {
		if armed || r.Outcome != boundedexec.StartFailed || !errors.Is(r.Err, os.ErrNotExist) {
			t.Fatalf("expected failed start, armed=%t result=%+v", armed, r)
		}
		checkParent()
	}
}

type probe string

func (p probe) path(name string) string { return filepath.Join(string(p), name) }
func (p probe) touch(t *testing.T, name string) {
	if err := os.WriteFile(p.path(name), nil, 0600); err != nil {
		t.Error(err)
	}
}
func (p probe) pid(role string) int {
	data, _ := os.ReadFile(p.path(role))
	n, _ := strconv.Atoi(string(data))
	return n
}
func (p probe) locked(role string) bool {
	f, err := os.Open(p.path(role + ".lock"))
	if err != nil {
		return false
	}
	defer f.Close()
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == syscall.EWOULDBLOCK
}
func (p probe) stopped(role string) bool {
	if p.locked(role) {
		return false
	}
	return Exited(p.pid(role))
}

// Exited accepts a zombie: reaping an orphan belongs to its new parent.
func Exited(pid int) bool {
	if pid <= 1 {
		return false
	}
	if syscall.Kill(pid, 0) == syscall.ESRCH {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	state, _ := exec.CommandContext(ctx, "/bin/ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return strings.HasPrefix(strings.TrimSpace(string(state)), "Z")
}
func await(t *testing.T, what string, ok func() bool) {
	t.Helper()
	end := time.Now().Add(bound)
	for !ok() {
		if time.Now().After(end) {
			t.Fatal("waiting for", what)
		}
		time.Sleep(5 * time.Millisecond) // clock-bound
	}
}

// Drive gates both exit and interruption on the actual process group and the
// adapter's own timer. The control belongs to the test, not the helper.
func Drive(t *testing.T, python, dir, scenario string, limit time.Duration, call Call) (string, string) {
	t.Helper()
	p := probe(t.TempDir())
	script, err := filepath.Abs("../boundedexec/exectest/testdata/helper.py")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROBE_PYTHON", python)
	t.Setenv("PROBE_SCRIPT", script)
	t.Setenv("PROBE_DIR", string(p))
	t.Setenv("PROBE_CASE", scenario)
	program := filepath.Join(dir, "bin", "factory")
	if err := os.MkdirAll(filepath.Dir(program), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, []byte("#!/bin/sh\nexec \"$PROBE_PYTHON\" -IB \"$PROBE_SCRIPT\" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	interrupt := scenario == "timeout" || scenario == "cancel"
	roles := []string{"direct", "child"}
	survivors := []string{"child"}
	ctx, cancel := context.WithCancel(context.Background())
	var control *exec.Cmd
	if interrupt {
		roles = append(roles, "escaped", "control")
		survivors = []string{"escaped", "control"}
		control = exec.Command(python, "-IB", script, "control")
		control.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := control.Start(); err != nil {
			cancel()
			t.Fatal(err)
		}
	}
	done := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		p.touch(t, "release")
		p.touch(t, "exit")
		if control != nil {
			waited := make(chan error, 1)
			go func() { waited <- control.Wait() }()
			select {
			case err := <-waited:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(bound):
				_ = control.Process.Kill()
				<-waited
				t.Error("control stuck")
			}
		}
		select {
		case <-done:
		case <-time.After(bound):
			t.Error("adapter stuck")
		}
		for _, role := range roles {
			if p.pid(role) > 1 {
				await(t, role+" cleanup", func() bool { return p.stopped(role) })
			}
		}
	})
	clk := clocktest.New(time.Unix(100, 0))
	armed := make(chan struct{}, 1)
	after := func(d time.Duration) <-chan time.Time {
		ch := clk.After(d)
		if d == limit {
			select {
			case armed <- struct{}{}:
			default:
			}
		}
		return ch
	}
	var pid atomic.Int64
	var out, why string
	go func() {
		defer close(done)
		out, why = call(ctx, dir, after)
		// The child cannot exit by design until its positive PID is published.
		if id := int(pid.Load()); id > 1 {
			var status syscall.WaitStatus
			if n, err := syscall.Wait4(id, &status, syscall.WNOHANG, nil); err != syscall.ECHILD {
				t.Errorf("Wait4(%d) = %d, %v; want ECHILD", id, n, err)
			}
		} else {
			t.Error("returned before release")
		}
	}()
	select {
	case <-armed:
	case <-done:
		t.Fatalf("early result: %q %q", out, why)
	case <-time.After(bound):
		t.Fatalf("no %s timer", limit)
	}
	await(t, "process locks", func() bool {
		for _, role := range roles {
			if p.pid(role) <= 1 || !p.locked(role) {
				return false
			}
		}
		return true
	})
	direct := p.pid("direct")
	pid.Store(int64(direct))
	seen := map[int]bool{}
	for _, role := range roles {
		id := p.pid(role)
		pg, err := syscall.Getpgid(id)
		want := id
		if role == "child" {
			want = direct
		}
		if seen[id] || err != nil || pg != want || pg == syscall.Getpgrp() {
			t.Fatalf("%s pid %d pgid %d: %v", role, id, pg, err)
		}
		seen[id] = true
	}
	switch scenario {
	case "timeout":
		clk.Advance(limit - time.Nanosecond) // clock-bound
		for _, role := range roles {
			if !p.locked(role) {
				t.Fatal(role, "exited early")
			}
		}
		select {
		case <-done:
			t.Fatal("early timeout")
		default:
		}
		clk.Advance(time.Nanosecond) // clock-bound
	case "cancel":
		cancel()
	default:
		p.touch(t, "exit")
	}
	select {
	case <-done:
	case <-time.After(bound):
		t.Fatal("call did not return with inherited writers open")
	}
	await(t, "direct exit", func() bool { return p.stopped("direct") })
	if interrupt {
		await(t, "group kill", func() bool { return p.stopped("child") })
	}
	p.touch(t, "ping")
	for _, role := range survivors {
		await(t, role+" response", func() bool { _, err := os.Stat(p.path(role + ".pong")); return err == nil })
		if !p.locked(role) {
			t.Fatal(role, "lock lost")
		}
	}
	return out, why
}
