package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// Use the same stateful connector across the service and close processes.
// TestMain installs a private guard first, including in the service child.
func closeFixtureCore(t *testing.T, root string) herdr.Client {
	t.Helper()
	bin := filepath.Join(root, "fake-bin")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HC_SOCKET", filepath.Join(root, "fake-core", "endpoint"))
	t.Setenv("HC_SESSION", filepath.Base(root))
	t.Setenv("LOCK_DIR", filepath.Join(root, "locks"))
	if p, err := exec.LookPath("hc"); err != nil || p != filepath.Join(bin, "hc") {
		t.Fatal("missing scratch connector")
	}
	c, err := herdr.FindCore()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCoreCloseOnlyStopsWatcher(t *testing.T) {
	if root := os.Getenv("TEST_WAF_CLOSE_WATCH_ROOT"); root != "" {
		code := Main(Env{Args: []string{"serve", "--factory", filepath.Join(root, "round")}, Herdr: closeFixtureCore(t, root), Now: time.Now, Stdout: os.Stdout, Stderr: os.Stderr})
		if code != 0 {
			t.Fatalf("serve: exit %d", code)
		}
		return
	}
	for _, mode := range []string{"disabled", "enabled"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute) // clock-bound
			defer cancel()
			base, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			root := filepath.Join(base, "scratch")
			dir := filepath.Join(root, "round")
			state := filepath.Join(dir, "state")
			repo, err := filepath.Abs("../..")
			if err != nil {
				t.Fatal(err)
			}
			helper := filepath.Join(repo, ".agents/skills/verify-factory/scripts/verify-factory.sh")
			fixture := func(action string, args ...string) {
				t.Helper()
				cmd := exec.CommandContext(ctx, helper, append([]string{action, "--scratch", root}, args...)...)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %s %v", action, out, err)
				}
			}
			fixture("launch", "--worktree", repo, "--prefix", "vf15")
			defer fixture("cleanup")
			fixture("doctor")
			// The team starts before the collector of the test exists: the yes
			// names a loopback collector of the set-up.
			var consented string
			if mode == "enabled" {
				consented = telemetrytest.NewCollector(t).URL
				telemetrytest.Yes(t, dir, consented, "metadata")
			}
			client := closeFixtureCore(t, root)
			run := func(args ...string) string {
				t.Helper()
				code, out, stderr := runCLI(t, Env{Args: args, Exe: filepath.Join(dir, "bin", "factory"), Herdr: client, Now: time.Now})
				if code != 0 || stderr != "" {
					t.Fatalf("%s: %d %s %s", args, code, out, stderr)
				}
				return out
			}
			_, checkout := cliMakeBareAndClone(t)
			wt := filepath.Join(dir, "wt", "repo", "done")
			if err := os.MkdirAll(filepath.Dir(wt), 0700); err != nil {
				t.Fatal(err)
			}
			cliGit(t, checkout, "worktree", "add", "-b", "done", wt, "origin/main")
			write(t, filepath.Join(dir, "board", "events.jsonl"), opened(1))
			if out := run("close"); !strings.Contains(out, "1 worktree(s) can go") {
				t.Fatal(out)
			}
			if err := os.Remove(filepath.Join(state, "closed")); err != nil {
				t.Fatal(err)
			}
			if out := run("agents", "add", "vf15-spec"); !strings.Contains(out, "started") {
				t.Fatal(out)
			}
			if mode == "enabled" {
				col := telemetrytest.NewCollector(t)
				env := filepath.Join(dir, "factory.env")
				write(t, env, readFile(t, env)+"\nOTEL_EXPORTER_OTLP_ENDPOINT="+col.URL+"\nOTEL_EXPORTER_OTLP_COMPRESSION=none\n")
				write(t, env, readFile(t, env)+"OTEL_EXPORTER_OTLP_ENDPOINT="+consented+"\n")
			}
			before := snapshot(t, filepath.Join(dir, "board"))
			register := readFile(t, filepath.Join(state, "terminals.json"))
			core := filepath.Join(root, "fake-core")
			write(t, filepath.Join(core, "hold.events"), "")
			var childLog bytes.Buffer
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCoreCloseOnlyStopsWatcher$")
			child.Env = append(os.Environ(), "TEST_WAF_CLOSE_WATCH_ROOT="+root)
			child.Stdout = &childLog
			child.Stderr = &childLog
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if child.ProcessState == nil {
					_ = child.Process.Kill()
					_ = child.Wait()
				}
			}()
			until(t, "watcher subscription", func() bool {
				_, err := os.Stat(filepath.Join(core, "waiting.events"))
				return err == nil && serve.ReadServePID(state) == child.Process.Pid && serve.ProbeServe(state)
			})
			if telemetry.ProbeDaemon(filepath.Join(state, "telemetry")) != (mode == "enabled") {
				t.Fatalf("wrong daemon state before close")
			}
			calls := filepath.Join(core, "calls.jsonl")
			type call struct {
				Method string
				PID    int
			}
			readCalls := func() []call {
				t.Helper()
				var records []call
				for _, line := range strings.Split(strings.TrimSpace(readFile(t, calls)), "\n") {
					var q call
					if err := json.Unmarshal([]byte(line), &q); err != nil {
						t.Fatal(err)
					}
					records = append(records, q)
				}
				return records
			}
			initial := readCalls()
			watchPID := initial[len(initial)-1].PID
			if initial[len(initial)-1].Method != "events.subscribe" || watchPID <= 1 {
				t.Fatalf("no watch: %+v", initial)
			}
			out := run("close", "--remove-merged")
			if !strings.Contains(out, "nothing was removed") || !strings.Contains(out, "vf15-spec") {
				t.Fatal(out)
			}
			if err := child.Wait(); err != nil {
				t.Fatalf("service exit: %v %s", err, childLog.String())
			}
			if serve.ProbeServe(state) || serve.ReadServePID(state) != 0 || telemetry.ProbeDaemon(filepath.Join(state, "telemetry")) || !errors.Is(syscall.Kill(watchPID, 0), syscall.ESRCH) {
				t.Fatal("service lock, PID or subscription survived close")
			}
			var methods []string
			for _, q := range readCalls()[len(initial):] {
				methods = append(methods, q.Method)
			}
			if !reflect.DeepEqual(methods, []string{"hello", "terminal.list"}) {
				t.Fatalf("close must only inspect: %v", methods)
			}
			if _, err := os.Stat(wt); err != nil || readFile(t, filepath.Join(state, "terminals.json")) != register || snapshot(t, filepath.Join(dir, "board")) != before {
				t.Fatal("close changed the team, worktree or board")
			}
			if got := run("agents", "read", "vf15-spec"); got != "fixture screen\n" {
				t.Fatalf("worker no longer inspectable: %q", got)
			}
			if mode == "disabled" {
				if _, err := os.Stat(filepath.Join(state, "telemetry")); !os.IsNotExist(err) {
					t.Fatal("disabled close wrote telemetry")
				}
			}
		})
	}
}
