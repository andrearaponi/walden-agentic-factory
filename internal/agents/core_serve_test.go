package agents_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/agents"
	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func handoffRound(t *testing.T, exe, endpoint string) (*round.Folder, *herdrtest.Core) {
	t.Helper()
	dir := t.TempDir()
	for path, body := range map[string]string{
		"factory.env":   "ROUND=handoff\nOTEL_EXPORTER_OTLP_ENDPOINT=" + endpoint + "\nLOCK_DIR=" + filepath.Join(dir, "locks") + "\n",
		"team.tsv":      "wf-spec\tspec\tpi\tnone\t--append-system-prompt {role_file}\n",
		"roles/spec.md": "wait for work", "bin/factory": exe, "bin/pi": "#!/bin/sh\nexit 97\n",
	} {
		name := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", filepath.Join(dir, "bin"))
	t.Setenv("HC_SESSION", "test-handoff")
	t.Setenv("HC_SOCKET", filepath.Join(dir, "private.sock"))
	t.Setenv("HC_TERMINAL_SOCKET", os.Getenv("HC_SOCKET"))
	t.Setenv("HC_TERMINAL_ID", "t8")
	t.Setenv(herdr.LaunchEnv, "")
	t.Setenv("OTEL_SERVICE_NAME", "handoff-service")
	folder, err := round.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return folder, herdrtest.NewCore("one", herdr.Terminal{Address: "t8", Name: "shell", PID: 80, State: "live", Program: "/bin/sh"})
}

func TestCoreUpServeHandoff(t *testing.T) {
	if dir := os.Getenv("TEST_WAF_SERVE_CHILD_DIR"); dir != "" {
		// The child owns real service and daemon locks but never a live Core.
		err := serve.Run(context.Background(), serve.Config{Factory: dir}, serve.Deps{Herdr: herdrtest.NewCore("one"), Stdout: os.Stdout, Stderr: os.Stderr})
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	for _, mode := range []string{"enabled", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			endpoint := ""
			if mode == "enabled" {
				endpoint = telemetrytest.NewCollector(t).URL
			}
			// Record the child's actual environment before TestMain isolates it.
			const child = `#!/bin/sh
printf '%s\n' "${HC_TERMINAL_ID+set}|${HC_TERMINAL_SOCKET+set}|${FACTORY_LAUNCH_ID+set}|$HC_SOCKET|$HC_SESSION|$OTEL_SERVICE_NAME|$*" >> "$TEST_WAF_SERVE_CHILD_DIR/child"
exec "$TEST_WAF_HELPER_BIN" -test.run='^TestCoreUpServeHandoff$'
`
			f, core := handoffRound(t, child, endpoint)
			if mode == "enabled" {
				telemetrytest.Yes(t, f.Dir, endpoint, "metadata")
			}
			t.Setenv("TEST_WAF_HELPER_BIN", os.Args[0])
			t.Setenv("TEST_WAF_SERVE_CHILD_DIR", f.Dir)
			state := filepath.Join(f.Dir, "state")
			t.Cleanup(func() {
				if serve.ProbeServe(state) {
					_, _ = serve.Stop(context.Background(), f.Dir, serve.StopOptions{})
				}
			})
			command := func(action string) (int, string, string) {
				var out, stderr bytes.Buffer
				code := cli.Main(cli.Env{Args: []string{"serve", action, "--factory", f.Dir}, Exe: filepath.Join(f.Dir, "bin", "factory"), Herdr: core, Stdout: &out, Stderr: &stderr})
				return code, out.String(), stderr.String()
			}
			var out, stderr bytes.Buffer
			calls := 0
			opts := agents.Options{Factory: f.Dir, Herdr: core, Stdout: &out, Stderr: &stderr, StartServe: func(_ context.Context, dir string) (string, string) {
				calls++
				if dir != f.Dir || !strings.Contains(out.String(), "TERMINAL") || !strings.Contains(out.String(), "idle") {
					t.Fatal("handoff preceded the list")
				}
				lk, err := f.LockLaunches()
				if err != nil {
					t.Fatal("handoff under lifecycle lock", err)
				}
				lk.Close()
				code, text, why := command("--detach")
				if code != 0 {
					t.Fatalf("detach: %d %s", code, why)
				}
				return text, why
			}}
			if err := agents.Up(context.Background(), opts, false); err != nil {
				t.Fatal(err)
			}
			pid := serve.ReadServePID(state)
			if calls != 1 || stderr.Len() != 0 || !strings.HasSuffix(out.String(), fmt.Sprintf("serve: started (pid %d)\n", pid)) || pid <= 1 || !serve.ProbeServe(state) {
				t.Fatalf("handoff %d: %s %s", pid, out.String(), stderr.String())
			}
			if running := telemetry.ProbeDaemon(filepath.Join(state, "telemetry")); running != (mode == "enabled") {
				t.Fatalf("telemetry daemon=%v", running)
			}
			if code, text, why := command("--detach"); code != 0 || why != "" || text != fmt.Sprintf("serve: already running (pid %d)\n", pid) {
				t.Fatalf("reuse: %d %q %s", code, text, why)
			}
			record, err := os.ReadFile(filepath.Join(f.Dir, "child"))
			want := "|||" + os.Getenv("HC_SOCKET") + "|test-handoff|handoff-service|serve --factory " + f.Dir + " "
			if err != nil || strings.Count(string(record), "\n") != 1 || !strings.HasPrefix(string(record), want) {
				t.Fatalf("detached selection or identity: %q %v", record, err)
			}
			if os.Getenv("HC_TERMINAL_ID") != "t8" {
				t.Fatal("changed parent environment")
			}
			if code, _, why := command("--stop"); code != 0 || serve.ProbeServe(state) {
				t.Fatalf("stop: %d %s", code, why)
			}
			if child, err := os.FindProcess(pid); err == nil {
				_, _ = child.Wait()
			}
			reg, err := f.Terminals()
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("HC_TERMINAL_ID", reg.Members["wf-spec"].Address)
			t.Setenv(herdr.LaunchEnv, reg.Members["wf-spec"].ID)
			if code, _, why := command("--detach"); code != 1 || !strings.Contains(why, "only the assistant") || serve.ProbeServe(state) {
				t.Fatalf("stripped worker identity before permission check: %d %q", code, why)
			}
		})
	}
	t.Run("real launch timeout is nonfatal", func(t *testing.T) {
		const hang = `#!/bin/sh
printf '%s\n' "$*" > "$4/args"
exec 3< "$4/hold"
`
		f, core := handoffRound(t, hang, "")
		if err := syscall.Mkfifo(filepath.Join(f.Dir, "hold"), 0600); err != nil {
			t.Fatal(err)
		}
		clk := clocktest.New(time.Unix(100, 0))
		var out, stderr bytes.Buffer
		opts := agents.Options{Factory: f.Dir, Herdr: core, Now: clk.Now, After: clk.After, Stdout: &out, Stderr: &stderr}
		done := make(chan error, 1)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() { done <- agents.Up(ctx, opts, false) }()
		deadline := time.After(5 * time.Second) // clock-bound
		for {
			args, _ := os.ReadFile(filepath.Join(f.Dir, "args"))
			if string(args) == "serve --detach --factory "+f.Dir+"\n" && clk.Count(30*time.Second) == 1 { // clock-bound
				break
			}
			select {
			case err := <-done:
				t.Fatalf("early exit: %v %s", err, stderr.String())
			case <-deadline:
				t.Fatal("no serve handoff")
			case <-time.After(time.Millisecond):
			}
		}
		clk.Advance(30 * time.Second) // clock-bound
		if err := <-done; err != nil || !strings.Contains(stderr.String(), "no answer in 30 s") || !strings.Contains(out.String(), "idle") {
			t.Fatalf("timeout: %v %s %s", err, out.String(), stderr.String())
		}
		reg, err := f.Terminals()
		if err != nil || reg == nil || reg.Members["wf-spec"].Phase != round.Ready {
			t.Fatal("lost the team after timeout")
		}
	})
}
