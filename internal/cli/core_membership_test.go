package cli

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// Read the service's own sample. A standalone status command would open
// another connection and could hide a missing creation on the team stream.
func (c *compiledCore) sampled(name, word string) {
	c.t.Helper()
	dir := filepath.Join(c.dir, "state", "telemetry")
	serveWaitUntil(c.t, func() bool {
		state, err := lifecycle.LoadLifecycle(dir, false)
		if err != nil {
			return false
		}
		for _, point := range state.LivePoints {
			if point.Metric == "factory.agents" && point.Attrs["agent.name"] == name {
				return point.Attrs["agent.status"] == word
			}
		}
		return false
	}, name+"="+word+" in the service sample")
}

func TestCoreLiveMembershipOrders(t *testing.T) {
	exe := buildServeBinary(t)
	for _, order := range []string{"creation", "registration"} {
		t.Run(order, func(t *testing.T) {
			c := compiledRound(t, exe)
			col := telemetrytest.NewCollector(t)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
			telemetrytest.Yes(t, c.dir, col.URL, "metadata")
			// No fallback prompt: only an explicit marker changes idle to done.
			write(t, filepath.Join(c.dir, "team.tsv"), "wf-orch\torchestrator\tpi\tnone\t--append-system-prompt {role_file}\n"+
				"wf-spec\tspec\tpi\tnone\t--append-system-prompt {role_file}\n"+
				"#off wf-tester\ttester\tpi\tnone\t--append-system-prompt {role_file}\n")
			watch := c.startProcess("serve", "--interval", "0.2", "--sample-interval", "0.04")
			pid := watch.cmd.Process.Pid
			until(t, "foreground serve", func() bool { return strings.Contains(watch.out.String(), "serve: running") })
			c.checkWatchLock("serve", pid)
			if len(c.rt.Calls(t)) != 0 {
				t.Fatal("service contacted Core before registration")
			}
			for _, stage := range []struct {
				target, peer string
				args         []string
			}{
				{"wf-spec", "wf-orch", []string{"agents", "up"}},
				{"wf-tester", "wf-spec", []string{"agents", "add", "tester"}},
			} {
				write(t, filepath.Join(c.rt.State, "pause-name"), stage.target)
				create := c.gate("before-run")
				launcher := c.startProcess(stage.args...)
				c.reached("before-run")
				c.sampled(stage.peer, "idle")
				pending := c.reg().Members[stage.target]
				if pending.Phase != roundpkg.Reserved || pending.Address != "" {
					t.Fatalf("missing pre-launch reservation: %+v", pending)
				}
				var deliver func()
				if order == "creation" {
					// The registry cannot bind the address until the run
					// reply is released. A later report for the peer proves
					// serve has already consumed the new worker's creation.
					bind := c.gate("terminal.run")
					create()
					c.reached("terminal.run")
					c.run("", 0, "agents", "send", stage.peer, "--text", "Progress marker")
					c.sampled(stage.peer, "done")
					if c.reg().Members[stage.target] != pending {
						t.Fatal("publication crossed the held run reply")
					}
					bind()
				} else {
					// Block only the team stream, not the launch's private
					// readiness subscription. Up/add must finish independently.
					deliver = c.gate("team-events")
					c.reached("team-events")
					create()
				}
				expected := "started"
				if stage.args[1] == "up" {
					expected = fmt.Sprintf("serve: already running (pid %d)", pid)
				}
				launcher.checkExit(t, 0, expected, "")
				c.checkWatchLock("serve", pid)
				ready := c.reg().Members[stage.target]
				if ready.ID != pending.ID || ready.Phase != roundpkg.Ready || ready.Address == "" {
					t.Fatalf("not ready: %+v", ready)
				}
				if deliver != nil {
					c.sampled(stage.target, "?")
					deliver()
				}
				c.sampled(stage.target, "idle")
			}
			before := readFile(t, filepath.Join(c.dir, "state", "terminals.json"))
			if err := watch.cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			watch.checkExit(t, 0, "serve: running", "")
			c.checkWatchLock("serve", 0)
			c.checkBridges()
			state := filepath.Join(c.dir, "state")
			if readFile(t, filepath.Join(state, "terminals.json")) != before {
				t.Fatal("service shutdown changed the register")
			}
			w, err := serve.ReadWatchState([]byte(readFile(t, filepath.Join(state, "serve-watch.json"))))
			if err != nil || len(w.Agents) != 3 {
				t.Fatalf("persisted watch: %+v %v", w, err)
			}
			for name, launch := range c.reg().Members {
				a := w.Agents[name]
				if a == nil || a.Observation == nil || a.Observation.LaunchID != launch.ID || !a.Observation.Free() {
					t.Fatalf("lost %s: %+v", name, a)
				}
			}
			streams, runs, readiness := 0, 0, 0
			for _, q := range c.rt.Calls(t) {
				switch q.Method {
				case "events.subscribe":
					if q.Team {
						streams++
					} else {
						readiness++
					}
				case "terminal.run":
					runs++
				}
			}
			if streams != 1 || readiness != 3 || runs != 3 || len(col.Requests()) == 0 {
				t.Fatalf("team=%d readiness=%d launches=%d exports=%d", streams, readiness, runs, len(col.Requests()))
			}
		})
	}
}
