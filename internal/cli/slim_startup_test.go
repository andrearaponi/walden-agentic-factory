package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Every command, including the live retry, goes through the recipe's guarded
// environment. Start and finish separately so the test can drive the pipe.
type startupRecipe struct {
	*compiledCore
	helper, evidence string
}

func (s startupRecipe) start(label string, want int, action string, args ...string) func() result {
	t := s.t
	t.Helper()
	limit := 30 * time.Second // clock-bound
	if action == "launch" {
		limit = 5 * time.Minute // clock-bound
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	cmd := exec.CommandContext(ctx, s.helper, append([]string{action, "--scratch", s.rt.Root}, args...)...)
	// exec runs the CLI in a subshell. Stop the private group on timeout,
	// not just its shell, and always reap the command before fixture cleanup.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second // clock-bound
	var out, warn strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &warn
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	})
	return func() result {
		t.Helper()
		err := cmd.Wait()
		defer cancel()
		r := result{cmd.ProcessState.ExitCode(), out.String(), warn.String()}
		write(t, filepath.Join(s.evidence, label+".txt"), fmt.Sprintf("exit=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr))
		if ctx.Err() != nil || r.code != want || (err != nil && want == 0) {
			t.Fatalf("%s: %v (exit %d, want %d)\n%s\n%s", label, err, r.code, want, r.stdout, r.stderr)
		}
		return r
	}
}

func (s startupRecipe) agents(want int, args ...string) func() result {
	return s.start(args[0], want, "exec", append([]string{"--", "bin/factory", "agents"}, args...)...)
}

func (s startupRecipe) absent(paths ...string) {
	s.t.Helper()
	for _, path := range paths {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			s.t.Fatalf("expected no %s: %v", filepath.Base(path), err)
		}
	}
}

// Count attempts, not just successful starts. A team subscription would
// mean the watcher started despite the failed batch.
func (s startupRecipe) startupCalls() (string, int) {
	t := s.t
	t.Helper()
	var steps []string
	var pid int
	for _, q := range s.rt.Calls(t) {
		if q.Team || q.Identity || q.PID < 2 {
			t.Fatalf("unexpected connector: %+v", q)
		}
		switch q.Method {
		case "events.subscribe":
			pid = q.PID
		case "terminal.run":
		case "hello", "terminal.get", "terminal.list":
			continue
		default:
			t.Fatalf("unexpected %s", q.Method)
		}
		steps = append(steps, q.Method)
	}
	trace := strings.Join(steps, ", ")
	if trace != "events.subscribe, terminal.run, events.subscribe, terminal.run" {
		t.Fatalf("wrong startup sequence: %s", trace)
	}
	return trace, pid
}

func (s startupRecipe) checkRecovery(r *roundpkg.Register, a, b string) result {
	t := s.t
	t.Helper()
	regPath := filepath.Join(s.dir, "state", "terminals.json")
	fakePath := filepath.Join(s.rt.State, "state.json")
	reg, fake := readFile(t, regPath), readFile(t, fakePath)
	var state struct {
		ID        string
		Terminals map[string]struct {
			Name, Address, State string
			Labels               map[string]string
			Status               struct{ State string }
		}
	}
	if err := json.Unmarshal([]byte(fake), &state); err != nil || state.ID != r.CoreID || len(state.Terminals) != 2 {
		t.Fatalf("expected two terminals on the selected Core: %v", err)
	}
	list := s.agents(0, "list")()
	for name, status := range map[string]string{a: "idle", b: "working"} {
		l := r.Members[name]
		rec := state.Terminals[l.Address]
		if rec.Address != l.Address || rec.Name != name || rec.State != "live" || rec.Status.State != status ||
			rec.Labels["factory.launch"] != l.ID || rec.Labels["factory.round"] != r.RoundID {
			t.Fatalf("wrong %s registration for %s at %s", l.Phase, name, l.Address)
		}
		if !slices.ContainsFunc(strings.Split(list.stdout, "\n"), func(line string) bool {
			fields := strings.Fields(line)
			return len(fields) >= 5 && fields[0] == name && fields[3] == l.Address && strings.Contains(line, status)
		}) {
			t.Fatalf("missing %s at %s: %s", name, l.Address, list.stdout)
		}
	}
	retry := s.agents(1, "add", b)()
	if !strings.Contains(retry.stderr, b+" is already running in "+r.Members[b].Address) ||
		reg != readFile(t, regPath) || fake != readFile(t, fakePath) {
		t.Fatalf("retry did not preserve live launches: %s", retry.stderr)
	}
	s.startupCalls()
	calls := readFile(t, filepath.Join(s.rt.State, "calls.jsonl"))
	if !strings.HasSuffix(calls, "\n") {
		t.Fatal("truncated call log")
	}
	write(t, filepath.Join(s.evidence, "terminals.json"), reg)
	write(t, filepath.Join(s.evidence, "state.json"), fake)
	write(t, filepath.Join(s.evidence, "calls.jsonl"), calls)
	return retry
}

func launchStartupRecipe(t *testing.T) (startupRecipe, string, func()) {
	t.Helper()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "private startup scratch")
	rt := &herdrtest.Runtime{Root: root, Bin: filepath.Join(root, "fake-bin"), State: filepath.Join(root, "fake-core")}
	s := startupRecipe{
		compiledCore: &compiledCore{t: t, dir: filepath.Join(root, "round"), rt: rt},
		helper:       filepath.Join(repo, ".agents/skills/verify-factory/scripts/verify-factory.sh"), evidence: t.TempDir(),
	}
	prefix := fmt.Sprintf("vf%08x", crc32.ChecksumIEEE([]byte(base)))
	cleanup := func() {
		t.Helper()
		clean := s.start("cleanup", 0, "cleanup", "--evidence", s.evidence)()
		if !strings.Contains(clean.stdout, "cleanup: ok") || !strings.Contains(clean.stdout, "no test instance survives") {
			t.Fatalf("cleanup: %s", clean.stdout)
		}
		s.absent(root)
	}
	t.Cleanup(func() {
		if _, err := os.Stat(root); err == nil {
			cleanup()
		}
	})
	s.start("launch", 0, "launch", "--worktree", repo, "--prefix", prefix)()
	doctor := s.start("doctor", 0, "doctor")()
	if !strings.Contains(doctor.stdout, "doctor=OK\n") {
		t.Fatalf("doctor: %s %s", doctor.stdout, doctor.stderr)
	}
	meta := readFile(t, filepath.Join(root, "build.meta"))
	write(t, filepath.Join(s.evidence, "build.meta"), meta)
	var identity []string
	for _, pattern := range []string{`GIT_HEAD=[0-9a-f]{40,64}`, `GIT_DIRTY=[0-9]+`, `SOURCE_SHA256=[0-9a-f]{64}`, `BINARY_SHA256=[0-9a-f]{64}`} {
		line := regexp.MustCompile(`(?m)^` + pattern + `$`).FindString(meta)
		if line == "" || !strings.Contains(doctor.stdout, strings.ToLower(line)+"\n") {
			t.Fatalf("unverified build field %s", pattern)
		}
		identity = append(identity, line)
	}
	return s, prefix, func() {
		cleanup()
		for _, file := range []string{"build.meta", "doctor.txt", "up.txt", "list.txt", "add.txt", "terminals.json", "state.json", "calls.jsonl"} {
			if readFile(t, filepath.Join(s.evidence, file)) == "" {
				t.Fatalf("empty evidence: %s", file)
			}
		}
		t.Logf("%s doctor=OK", strings.Join(identity, " "))
	}
}

func TestSlimStartupDisconnectRecovery(t *testing.T) {
	s, prefix, finishRecipe := launchStartupRecipe(t)
	a, b := prefix+"-orchestrator", prefix+"-spec"
	rt := s.rt
	state := filepath.Join(s.dir, "state")
	pidFile := filepath.Join(state, "serve.pid")
	s.absent(pidFile, filepath.Join(state, "terminals.json"), filepath.Join(rt.State, "state.json"), filepath.Join(rt.State, "calls.jsonl"))
	teamPath := filepath.Join(s.dir, "team.tsv")
	team := readFile(t, teamPath)
	role := " --append-system-prompt {role_file}"
	row := b + "\tspec\tpi\tnone\t--name {name} --model stub/model"
	if !strings.Contains(team, "\n"+row+role+"\n"+prefix+"-implementer\t") {
		t.Fatal("expected enabled spec and later implementer")
	}
	write(t, teamPath, strings.Replace(team, row+role+"\n", row+"\n", 1))
	write(t, filepath.Join(rt.State, "pause-name"), b)
	release := s.gate("before-run")
	finish := s.agents(1, "up")
	t.Cleanup(func() { _ = os.Remove(filepath.Join(rt.State, "hold.before-run")) })
	s.reached("before-run")
	before := s.reg()
	if len(before.Members) != 2 || before.Members[a].Phase != roundpkg.Ready || before.Members[b].Phase != roundpkg.Reserved || before.Members[b].Address != "" {
		t.Fatal("expected ready first worker and reserved second worker")
	}
	write(t, filepath.Join(rt.State, "initial-status"), "working")
	release()
	until(t, "second binding", func() bool { return s.reg().Members[b].Phase == roundpkg.Bound })
	bound := s.reg()
	trace, pid := s.startupCalls()
	marker := filepath.Join(rt.State, fmt.Sprintf("client.%d", pid))
	if _, err := os.Stat(marker); err != nil || syscall.Kill(pid, 0) != nil {
		t.Fatal("second subscription not live before stream failure")
	}
	write(t, filepath.Join(rt.State, "fail-stream"), "")
	up := finish()
	r := s.reg()
	if len(r.Members) != 2 || r.RoundID != before.RoundID || r.Members[a] != before.Members[a] ||
		r.Members[b].ID != before.Members[b].ID || r.Members[b] != bound.Members[b] || r.Members[b].Phase != roundpkg.Bound {
		t.Fatal("lost partial registration")
	}
	_, cause, ok := strings.Cut(up.stderr, "could not start "+b+" in "+r.Members[b].Address+": ")
	if !ok || !strings.HasPrefix(cause, "hc: connection closed") || strings.Contains(cause, "180") {
		t.Fatalf("expected pipe EOF, not readiness timeout: %s", up.stderr)
	}
	// The fake exits on fail-stream by itself. This is hygiene, not proof
	// of Session.Close (covered by TestSlimStartupSessionClose).
	s.absent(marker, pidFile, filepath.Join(rt.State, "watch.pid"))
	s.checkBridges()
	s.startupCalls()
	// The two recovery commands below legitimately need new connections.
	// Before those, no hello may follow the second run.
	runs := 0
	for _, q := range rt.Calls(t) {
		if q.Method == "terminal.run" {
			runs++
		}
		if runs == 2 && q.Method == "hello" {
			t.Fatal("reconnected after second run")
		}
	}
	retry := s.checkRecovery(r, a, b)
	s.absent(pidFile, filepath.Join(rt.State, "watch.pid"))
	s.checkBridges()
	finishRecipe()
	t.Logf("agents up exit=%d: %s", up.code, strings.TrimSpace(up.stderr))
	t.Logf("agents add %s exit=%d: %s", b, retry.code, strings.TrimSpace(retry.stderr))
	t.Logf("register: %s %s %s, %s %s %s; startup: %s", a, r.Members[a].Address, r.Members[a].Phase, b, r.Members[b].Address, r.Members[b].Phase, trace)
}
