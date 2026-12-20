package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
)

type coreProcess struct {
	cmd       *exec.Cmd
	out, warn serveSafeBuf
	done      chan struct{}
}

func (c *compiledCore) startProcess(args ...string) *coreProcess {
	t := c.t
	t.Helper()
	p := &coreProcess{cmd: c.command("", args...), done: make(chan struct{})}
	p.cmd.Stdout, p.cmd.Stderr = &p.out, &p.warn
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = p.cmd.Wait()
		close(p.done)
	}()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.done
	})
	return p
}

func (p *coreProcess) checkExit(t *testing.T, code int, output, warning string) {
	t.Helper()
	select {
	case <-p.done:
	case <-time.After(10 * time.Second): // clock-bound
		t.Fatalf("hung %v: %s %s", p.cmd.Args, p.out.String(), p.warn.String())
	}
	if p.cmd.ProcessState.ExitCode() != code || !strings.Contains(p.out.String(), output) || p.warn.String() != "" && warning == "" ||
		warning != "" && strings.Count(p.warn.String(), warning) != 1 {
		t.Fatalf("%v: %v, stdout=%q stderr=%q", p.cmd.Args, p.cmd.ProcessState, p.out.String(), p.warn.String())
	}
}

func (c *compiledCore) gate(name string) func() {
	c.t.Helper()
	path := filepath.Join(c.rt.State, "hold."+name)
	write(c.t, path, "")
	return func() {
		c.t.Helper()
		if err := os.Remove(path); err != nil {
			c.t.Fatal(err)
		}
	}
}

func (c *compiledCore) reached(name string) {
	c.t.Helper()
	until(c.t, "connector barrier "+name, func() bool {
		_, err := os.Stat(filepath.Join(c.rt.State, "waiting."+name))
		return err == nil
	})
}

func (c *compiledCore) checkWatchLock(command string, want int) {
	t := c.t
	t.Helper()
	state := filepath.Join(c.dir, "state")
	if command == "serve" {
		if serve.ProbeServe(state) != (want != 0) || serve.ReadServePID(state) != want {
			t.Fatalf("wrong serve lock or pid, want %d", want)
		}
		return
	}
	store := cursors.Store{Dir: filepath.Join(state, "cursors")}
	lock, err := store.Lock("assistant", -1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Unlock()
	if pid, active, err := lock.Running(); err != nil || pid != want || active != (want != 0) {
		t.Fatalf("wait mark: pid=%d active=%t err=%v, want pid=%d", pid, active, err, want)
	}
}

func (c *compiledCore) checkBridges() {
	c.t.Helper()
	for _, q := range c.rt.Calls(c.t) {
		if q.PID < 2 || !errors.Is(syscall.Kill(q.PID, 0), syscall.ESRCH) {
			c.t.Fatalf("connector survived: %+v", q)
		}
	}
}

func (c *compiledCore) questionLog() string {
	return opened(1) + marshalEvent(c.t, 2, "2026-12-07T08:01:00.000Z", "wf-orch", "question.asked", nil, map[string]any{
		"number": 1, "audience": "assistant", "blocking": true, "question": "Proceed?",
	}) + "\n"
}

// Park the actual board consumer inside a read. The nonblocking open can
// only succeed once the reader is there. Keep a regular file in place for
// any later check, and unblock that one read only after the pipe fills.
func (c *compiledCore) parkBoard() func() {
	t := c.t
	t.Helper()
	path := filepath.Join(c.dir, "board", "events.jsonl")
	if err := syscall.Mkfifo(path+".pipe", 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".pipe", path); err != nil {
		t.Fatal(err)
	}
	var writer *os.File
	until(t, "waiting log reader", func() bool {
		var err error
		writer, err = os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err != nil && !errors.Is(err, syscall.ENXIO) {
			t.Fatal(err)
		}
		return err == nil
	})
	t.Cleanup(func() { _ = writer.Close() })
	write(t, path+".new", c.questionLog())
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if _, err := writer.WriteString(c.questionLog()); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCoreProcessShutdownOrders(t *testing.T) {
	exe := buildServeBinary(t)
	for _, tc := range []struct {
		command, phase, end string
	}{
		{"wait", "hello", "board"},
		{"wait", "partial", "limit"},
		{"wait", "events", "interrupt"},
		{"wait", "pressure", "terminate"},
		{"wait", "exit-first", "terminate"},
		{"serve", "hello", "terminate"},
		{"serve", "partial", "interrupt"},
		{"serve", "events", "terminate"},
		{"serve", "pressure", "interrupt"},
		{"serve", "exit-first", "interrupt"},
	} {
		t.Run(tc.command+"/"+tc.phase+"/"+tc.end, func(t *testing.T) {
			c := compiledRound(t, exe)
			c.rt.SeedTeam(t, herdrtest.RegisterTeam(t, c.dir, nil), "idle")
			reg := filepath.Join(c.dir, "state", "terminals.json")
			records := filepath.Join(c.rt.State, "state.json")
			state := func() map[string]any {
				var data map[string]any
				if err := json.Unmarshal([]byte(readFile(t, records)), &data); err != nil {
					t.Fatal(err)
				}
				return data
			}
			before, terminals := readFile(t, reg), state()
			first := tc.phase
			if first == "pressure" || first == "exit-first" {
				first = "events"
			}
			release := c.gate(first)
			args := []string{tc.command}
			if tc.end == "limit" {
				args = append(args, "--limit", "1")
			}
			p := c.startProcess(args...)
			c.reached(first)
			pid := p.cmd.Process.Pid
			c.checkWatchLock(tc.command, pid)
			q := c.rt.Calls(t)
			if len(q) != 1 && len(q) != 2 || q[0].Method != "hello" || (first == "hello") != (len(q) == 1) ||
				len(q) == 2 && (!q[1].Team || q[1].PID != q[0].PID) {
				t.Fatalf("unexpected connector calls %+v", q)
			}
			child := q[0].PID
			if child < 2 || syscall.Kill(child, 0) != nil {
				t.Fatalf("missing live connector %d", child)
			}
			gone := func() bool { return errors.Is(syscall.Kill(child, 0), syscall.ESRCH) }
			code, output, warning := 0, "", ""
			var unpark func()
			if tc.phase == "exit-first" {
				write(t, filepath.Join(c.rt.State, "fail-stream"), "")
				release()
				warning = "Herdr Core watch stopped"
				until(t, "connector reaped and watch suspended before signal", func() bool {
					return gone() && strings.Contains(p.warn.String(), warning)
				})
				c.checkWatchLock(tc.command, pid)
			} else if tc.phase == "pressure" {
				unpark = c.parkBoard()
				c.gate("pressure")
				release()
				c.reached("pressure")
			}
			switch tc.end {
			case "board":
				path := filepath.Join(c.dir, "board", "events.jsonl")
				write(t, path+".new", c.questionLog())
				if err := os.Rename(path+".new", path); err != nil {
					t.Fatal(err)
				}
				output = "question.asked"
			case "limit":
				output = "nothing new after 1 s"
			default:
				sig := syscall.SIGTERM
				if tc.end == "interrupt" {
					sig = syscall.SIGINT
				}
				if tc.command == "wait" {
					code = 128 + int(sig)
					if unpark != nil {
						// The question makes the waiter try to print. With
						// the cursor locked, only the signal can release it.
						store := cursors.Store{Dir: filepath.Join(c.dir, "state", "cursors")}
						lock, err := store.Lock("assistant", -1, nil)
						if err != nil {
							t.Fatal(err)
						}
						defer lock.Unlock()
						unpark()
						unpark = lock.Unlock
					}
				}
				if err := p.cmd.Process.Signal(sig); err != nil {
					t.Fatal(err)
				}
				if unpark != nil {
					until(t, "connector gone during blocked handoff", gone)
					unpark()
				}
			}
			if tc.command == "serve" {
				output = fmt.Sprintf("serve: running (pid %d)", pid)
			}
			p.checkExit(t, code, output, warning)
			c.checkWatchLock(tc.command, 0)
			c.checkBridges()
			if len(c.rt.Calls(t)) != len(q) || readFile(t, reg) != before || !reflect.DeepEqual(state(), terminals) {
				t.Fatal("watch reconnected or changed the team")
			}
			// The connector may have been killed inside its barrier.
			if first == "hello" {
				release()
			}
			c.run("", 0, "agents", "send", "orch", "--text", "Resume")
			c.checkBridges()
		})
	}
}
