package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

type compiledCore struct {
	t        *testing.T
	dir, bin string
	rt       *herdrtest.Runtime
}

func compiledRound(t *testing.T, exe string) *compiledCore {
	t.Helper()
	rt := herdrtest.Install(t)
	dir, _ := makeCloseFactory(t, "compiled", strings.TrimSpace(opened(1)))
	folder, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	dir = folder
	bin := filepath.Join(dir, "bin", "factory")
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, data, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "roles"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"spec", "orchestrator", "implementer", "reviewer", "tester"} {
		write(t, filepath.Join(dir, "roles", role+".md"), "wait for work")
	}
	write(t, filepath.Join(dir, "team.tsv"), "wf-orch\torchestrator\tpi\tnone\t--append-system-prompt {role_file}\nwf-spec\tspec\tclaude\tnone\t--name {name}\n#off wf-impl\timplementer\tpi\tnone\t--append-system-prompt {role_file}\n")
	env := filepath.Join(dir, "factory.env")
	write(t, env, readFile(t, env)+"AGENT_PREFIX=wf-\n")
	c := &compiledCore{t, dir, bin, rt}
	t.Cleanup(func() {
		if serve.ProbeServe(filepath.Join(dir, "state")) {
			_, err := serve.Stop(context.Background(), dir, serve.StopOptions{})
			if err != nil {
				t.Error(err)
			}
		}
	})
	return c
}
func (c *compiledCore) reg() *roundpkg.Register {
	c.t.Helper()
	f, err := roundpkg.Open(c.dir)
	if err != nil {
		c.t.Fatal(err)
	}
	r, err := f.Terminals()
	if err != nil || r == nil {
		c.t.Fatal("missing register", err)
	}
	return r
}
func (c *compiledCore) command(actor string, args ...string) *exec.Cmd {
	c.t.Helper()
	cmd := exec.Command(c.bin, args...)
	cmd.Dir = c.dir
	cmd.Env = append(os.Environ(), "HERDR_ENV=1", "HERDR_PANE_ID=unrelated", "HERDR_WORKSPACE_ID=foreign")
	if actor != "" {
		l, ok := c.reg().Members[actor]
		if !ok {
			c.t.Fatal("unknown actor", actor)
		}
		cmd.Env = append(cmd.Env, c.rt.Caller(l)...)
	}
	return cmd
}
func (c *compiledCore) run(actor string, want int, args ...string) string {
	c.t.Helper()
	cmd := c.command(actor, args...)
	var out, warn bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &warn
	err := cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want || want == 0 && warn.Len() > 0 {
		c.t.Fatalf("%v: %v %s %s", args, err, out.String(), warn.String())
	}
	return out.String() + warn.String()
}
func TestCoreCompiledTeamLifecycle(t *testing.T) {
	exe := buildServeBinary(t)
	for _, mode := range []string{"shell", "ordinary"} {
		t.Run(mode, func(t *testing.T) {
			c := compiledRound(t, exe)
			state := filepath.Join(c.dir, "state")
			col := telemetrytest.NewCollector(t)
			enabled := mode == "ordinary"
			if enabled {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
				t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
				telemetrytest.Yes(t, c.dir, col.URL, "metadata")
				c.rt.Seed(t, herdr.Terminal{Address: "t8", Name: "shell", Program: "/bin/sh", State: "live", CWD: c.dir, PID: 22, CreatedMS: 5, Status: "idle"})
				t.Setenv("HC_TERMINAL_SOCKET", os.Getenv("HC_SOCKET"))
				t.Setenv("HC_TERMINAL_ID", "t8")
				if out := c.run("", 0, "serve", "--detach"); !strings.Contains(out, "serve: started") {
					t.Fatal(out)
				}
			}
			beforePID := serve.ReadServePID(state)
			marker := filepath.Join(c.rt.State, "hold.terminal.send")
			write(t, marker, "")
			launch := c.command("", "agents", "up")
			var output bytes.Buffer
			launch.Stdout = &output
			launch.Stderr = &output
			if err := launch.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if launch.ProcessState == nil {
					_ = launch.Process.Kill()
					_ = launch.Wait()
				}
			}()
			until(t, "role fallback reply barrier", func() bool { _, err := os.Stat(filepath.Join(c.rt.State, "waiting.terminal.send")); return err == nil })
			r := c.reg()
			if r.Members["wf-spec"].Phase != roundpkg.Bound || r.Members["wf-orch"].Phase != roundpkg.Ready {
				t.Fatalf("publication order: %v", r.Members)
			}
			if err := os.Remove(marker); err != nil {
				t.Fatal(err)
			}
			if err := launch.Wait(); err != nil {
				t.Fatal(err, output.String())
			}
			pid := serve.ReadServePID(state)
			status := "started"
			if enabled {
				status = "already running"
			}
			if pid < 2 || !serve.ProbeServe(state) || enabled && pid != beforePID || !strings.HasSuffix(output.String(), fmt.Sprintf("serve: %s (pid %d)\n", status, pid)) || strings.Index(output.String(), "TERMINAL") < 0 || strings.Index(output.String(), "TERMINAL") > strings.Index(output.String(), "serve:") {
				t.Fatalf("launch: %s", output.String())
			}
			if enabled {
				client, err := herdr.FindCore()
				if err != nil {
					t.Fatal(err)
				}
				s, err := client.Open(context.Background(), herdr.OpenOptions{CoreID: r.CoreID})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := s.Kill(context.Background(), "t8"); err != nil {
					t.Fatal(err)
				}
				s.Close()
				t.Setenv("HC_TERMINAL_ID", "")
				t.Setenv("HC_TERMINAL_SOCKET", "")
			}
			until(t, "one detached subscription", func() bool {
				for _, q := range c.rt.Calls(t) {
					if q.Team {
						return true
					}
				}
				return false
			})
			if got := c.run("", 0, "agents", "read", "spec"); got != "fixture screen\n" {
				t.Fatal(got)
			}
			c.run("wf-spec", 1, "serve", "--stop")
			c.run("wf-spec", 0, "note", "--text", "available")
			if !strings.Contains(readFile(t, filepath.Join(c.dir, "board", "events.jsonl")), `"actor":"wf-spec"`) {
				t.Fatal("worker became assistant")
			}
			c.run("", 0, "agents", "add", "impl")
			team := filepath.Join(c.dir, "team.tsv")
			old := readFile(t, team)
			reject := filepath.Join(c.rt.State, "fail.terminal.run")
			write(t, reject, "name_taken")
			c.run("", 1, "agents", "add", "other", "--like", "impl")
			if readFile(t, team) != old {
				t.Fatal("failed add published row")
			}
			if err := os.Remove(reject); err != nil {
				t.Fatal(err)
			}
			c.run("", 0, "agents", "remove", "impl")
			before := readFile(t, filepath.Join(state, "terminals.json"))
			c.run("", 0, "close")
			if serve.ProbeServe(state) || telemetry.ProbeDaemon(filepath.Join(state, "telemetry")) || readFile(t, filepath.Join(state, "terminals.json")) != before {
				t.Fatal("close changed the team or missed service")
			}
			c.run("", 0, "agents", "send", "orch", "--text", "Resume")
			count := 0
			for _, q := range c.rt.Calls(t) {
				if q.Team {
					count++
					if q.Identity {
						t.Fatal("watcher inherited worker identity")
					}
				}
				if q.Method == "terminal.send" && !q.Literal {
					t.Fatal("wrapped or forced delivery")
				}
			}
			if count != 1 {
				t.Fatalf("%d team subscriptions", count)
			}
			_, err := os.Stat(filepath.Join(state, "telemetry"))
			if enabled && (err != nil || len(col.Requests()) == 0) || !enabled && (!os.IsNotExist(err) || len(col.Requests()) != 0) {
				t.Fatalf("wrong telemetry mode: %v", err)
			}
		})
	}
	t.Run("failed detach", func(t *testing.T) {
		c := compiledRound(t, exe)
		if err := os.Remove(c.bin); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(exe, "agents", "up", "--factory", c.dir).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "serve did not start") || len(c.reg().Members) != 2 {
			t.Fatalf("failed detach: %v %s", err, out)
		}
	})
}

func TestCoreHelpAndRuntimeBoundary(t *testing.T) {
	for _, c := range commands {
		out := runHelpArgs(t, append(strings.Fields(commandName(c)), "--help")...)
		for _, obsolete := range []string{"pane", "tab create", "herdr agent", "HERDR_"} {
			if strings.Contains(out, obsolete) {
				t.Errorf("obsolete help for %s: %s", commandName(c), out)
			}
		}
	}
	for _, cmd := range [][]string{{"--help"}, {"agents", "--help"}, {"help", "assistant"}, {"help", "orchestrator"}} {
		out := runHelpArgs(t, cmd...)
		if !strings.Contains(out, "agents read") || !strings.Contains(out, "agents send") || strings.Contains(out, "pane") {
			t.Fatalf("help %v: %s", cmd, out)
		}
	}
	cmd := exec.Command("go", "list", "-deps", "-json", "../../cmd/factory")
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	boundary := false
	for d.More() {
		var pkg struct {
			ImportPath, Dir string
			GoFiles         []string
			Standard        bool
		}
		if err := d.Decode(&pkg); err != nil {
			t.Fatal(err)
		}
		if pkg.Standard {
			continue
		}
		if strings.Contains(pkg.ImportPath, "herdrtest") || !strings.HasPrefix(pkg.ImportPath, "github.com/andrearaponi/walden-agentic-factory") {
			t.Fatalf("unexpected dependency %s", pkg.ImportPath)
		}
		for _, file := range pkg.GoFiles {
			source := readFile(t, filepath.Join(pkg.Dir, file))
			if strings.Contains(source, `LookPath("herdr")`) || strings.Contains(source, `Command("herdr"`) || strings.Contains(source, `Getenv("HERDR_`) {
				t.Fatalf("legacy runtime: %s", file)
			}
			if strings.Contains(source, `LookPath("hc")`) {
				if !strings.HasSuffix(pkg.ImportPath, "/internal/herdr") {
					t.Fatal("Core lookup outside internal/herdr")
				}
				boundary = true
			}
		}
	}
	if !boundary {
		t.Fatal("no production Core boundary")
	}
}
