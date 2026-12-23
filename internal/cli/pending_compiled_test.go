package cli

// factory pending with the compiled CLI: waits that are processes of their own,
// and the documented order for coming back. Core is the fake one and nothing
// leaves loopback.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// child is a command that the test started, and alone may signal.
type child struct {
	t    *testing.T
	cmd  *exec.Cmd
	out  buffer
	done chan struct{}
}

// startChild starts a command and ends it, within a limit, when the test does.
func startChild(t *testing.T, cmd *exec.Cmd) *child {
	t.Helper()
	k := &child{t: t, cmd: cmd, done: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = &k.out, &k.out
	cmd.WaitDelay = 10 * time.Second // clock-bound
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = cmd.Wait()
		close(k.done)
	}()
	t.Cleanup(func() {
		select {
		case <-k.done:
			return
		default:
		}
		_ = cmd.Process.Kill()
		k.ended()
	})
	return k
}

func (k *child) ended() {
	k.t.Helper()
	select {
	case <-k.done:
	case <-time.After(20 * time.Second): // clock-bound
		k.t.Fatalf("%v did not end:\n%s", k.cmd.Args, k.out.String())
	}
}

// waitLine is the line of pending on the wait of an actor.
func waitLine(out, actor string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "wait of "+actor+": ") {
			return l
		}
	}
	return ""
}

// sees returns once pending, read by an agent, names the process of a wait
// that the test started.
func (c *compiledCore) sees(reader, actor string, k *child) string {
	c.t.Helper()
	want := "wait of " + actor + ": runs, process " + strconv.Itoa(k.cmd.Process.Pid) + "."
	var line string
	until(c.t, want, func() bool {
		line = waitLine(c.run(reader, 0, "pending"), actor)
		return strings.HasPrefix(line, want)
	})
	return line
}

func TestPendingProcess(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	c := compiledRound(t, buildServeBinary(t))
	const none = "wait of assistant: none runs"
	mark := filepath.Join(c.dir, "state", "cursors", "assistant.wait")
	read := func() string { return waitLine(c.run("", 0, "pending"), "assistant") }

	if line := read(); line != none {
		t.Fatalf("before any wait: %q", line)
	}
	killed := startChild(t, c.command("", "wait", "--limit", "600"))
	line := c.sees("", "assistant", killed)
	if pid := strconv.Itoa(killed.cmd.Process.Pid); !strings.HasSuffix(line, "kill "+pid+".") {
		t.Fatalf("no command for %s: %q", pid, line)
	}
	if err := killed.cmd.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	killed.ended()
	if _, err := os.Stat(mark); err != nil {
		t.Fatalf("the killed wait left no mark: %v", err)
	}
	if line := read(); line != none {
		t.Errorf("after SIGKILL: %q", line)
	}

	limited := startChild(t, c.command("", "wait", "--limit", "4"))
	c.sees("", "assistant", limited)
	limited.ended()
	if code := limited.cmd.ProcessState.ExitCode(); code != 0 ||
		!bytes.Contains([]byte(limited.out.String()), []byte("nothing new after 4 s")) {
		t.Fatalf("the wait at its limit: %d\n%s", code, limited.out.String())
	}
	if line := read(); line != none {
		t.Errorf("after the limit: %q", line)
	}
}
