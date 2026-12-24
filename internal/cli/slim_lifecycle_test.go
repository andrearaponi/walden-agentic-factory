package cli

import (
	"encoding/json"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/boundedexec/exectest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func TestSlimLifecycleCloseGate(t *testing.T) {
	exectest.Environment(t, "http://127.0.0.1:1")
	dir, product := makeCloseFactory(t, "close-gate")
	telemetrytest.Yes(t, dir, "http://127.0.0.1:1", "metadata")
	state := filepath.Join(dir, "state")
	if err := os.Rename(filepath.Join(state, "origin"), filepath.Join(state, "saved-origin")); err != nil {
		t.Fatal(err)
	}
	tel := filepath.Join(state, "telemetry")
	if err := os.MkdirAll(tel, 0700); err != nil {
		t.Fatal(err)
	}
	lock, err := os.Create(filepath.Join(tel, "daemon.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	receipt := filepath.Join(dir, "calls")
	t.Setenv("PROBE_RECEIPT", receipt)
	if err := os.WriteFile(filepath.Join(dir, "bin", "factory"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> \"$PROBE_RECEIPT\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	closed := filepath.Join(state, "closed")
	for _, want := range []int{1, 2, 0} {
		args := []string{"close", "--factory", dir}
		switch want {
		case 2:
			args = append(args, "--everything")
		case 0:
			args = append(args, "--product", product)
		}
		code, out, warn := runCLI(t, Env{Args: args, Herdr: herdrtest.NewCore("one")})
		if code != want {
			t.Fatalf("%v: exit %d: %s", args, code, warn)
		}
		if want == 0 {
			if out == "" || warn != "" || readFile(t, closed) == "" || readFile(t, receipt) != "telemetry\nstop\ntelemetry\nexport\n--final\n" {
				t.Fatalf("control: %q %q", out, warn)
			}
			continue
		}
		if out != "" || warn == "" {
			t.Fatalf("refusal %d: %q %q", want, out, warn)
		}
		for _, path := range []string{closed, receipt} {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("exit %d: unexpected %s: %v", want, path, err)
			}
		}
	}
}

func TestSlimLifecycleRound(t *testing.T) {
	for _, mode := range []string{"off", "loopback"} {
		for _, start := range []string{"fresh", "reuse"} {
			t.Run(mode+"-"+start, func(t *testing.T) { lifecycleRound(t, mode == "loopback", start == "reuse") })
		}
	}
}

func lifecycleRound(t *testing.T, enabled, reuse bool) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "private lifecycle scratch")
	prefix := fmt.Sprintf("lc%08x", crc32.ChecksumIEEE([]byte(base)))
	evidence := t.TempDir()
	if parent := os.Getenv("SLIM_LIFECYCLE_EVIDENCE"); parent != "" {
		if !filepath.IsAbs(parent) {
			t.Fatal("expected absolute evidence directory")
		}
		evidence, err = os.MkdirTemp(parent, prefix+"-")
		if err != nil {
			t.Fatal(err)
		}
	}
	rt := &herdrtest.Runtime{Root: root, Bin: filepath.Join(root, "fake-bin"), State: filepath.Join(root, "fake-core")}
	s := startupRecipe{compiledCore: &compiledCore{t: t, dir: filepath.Join(root, "round"), rt: rt}, helper: filepath.Join(repo, ".agents/skills/verify-factory/scripts/verify-factory.sh"), evidence: evidence}
	var commands strings.Builder
	run := func(label, action string, args ...string) result {
		t.Helper()
		fmt.Fprintf(&commands, "%s: %s --scratch %q %q\n", label, action, root, args)
		write(t, filepath.Join(evidence, "commands.txt"), commands.String())
		return s.start(label, 0, action, args...)()
	}
	cleanup := func() {
		clean := run("cleanup", "cleanup", "--evidence", evidence)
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
	var col *telemetrytest.Collector
	var flags []string
	endpoint := ""
	if enabled {
		col = telemetrytest.NewCollector(t)
		endpoint = col.URL
		flags = []string{"--allow-loopback-otel"}
	}
	exectest.Environment(t, endpoint)
	run("launch", "launch", "--worktree", repo, "--prefix", prefix)
	if enabled {
		telemetrytest.Yes(t, s.dir, endpoint, "metadata")
	}
	doctor := func(label string) string {
		t.Helper()
		r := run(label, "doctor", flags...)
		if !strings.Contains(r.stdout, "doctor=OK\n") {
			t.Fatalf("doctor: %s %s", r.stdout, r.stderr)
		}
		return r.stdout
	}
	initial := doctor("doctor")
	meta := readFile(t, filepath.Join(root, "build.meta"))
	write(t, filepath.Join(evidence, "build.meta"), meta)
	for _, pattern := range []string{`GIT_HEAD=[0-9a-f]{40,64}`, `GIT_DIRTY=[0-9]+`, `SOURCE_SHA256=[0-9a-f]{64}`, `BINARY_SHA256=[0-9a-f]{64}`} {
		line := regexp.MustCompile(`(?m)^` + pattern + `$`).FindString(meta)
		if line == "" || !strings.Contains(initial, strings.ToLower(line)+"\n") {
			t.Fatalf("unverified build %s", pattern)
		}
		t.Log(line)
	}
	state := filepath.Join(s.dir, "state")
	tel := filepath.Join(state, "telemetry")
	regPath := filepath.Join(state, "terminals.json")
	fakePath := filepath.Join(rt.State, "state.json")
	pidPath := filepath.Join(state, "serve.pid")
	closed := filepath.Join(state, "closed")
	s.absent(regPath, pidPath, closed, filepath.Join(tel, "daemon.pid"))
	if !strings.Contains(initial, "serve_state=not_running\n") || serve.ProbeServe(state) || telemetry.ProbeDaemon(tel) {
		t.Fatal("service already running")
	}
	cli := func(label string, args ...string) string {
		t.Helper()
		argv := append([]string{}, flags...)
		argv = append(argv, "--", "bin/factory")
		r := run(label, "exec", append(argv, args...)...)
		if r.stderr != "" {
			t.Fatalf("%s: %s", label, r.stderr)
		}
		return r.stdout
	}
	var previous int
	outcome := "started"
	if reuse {
		text := cli("detach", "serve", "--detach")
		previous = serve.ReadServePID(state)
		if previous <= 1 || text != fmt.Sprintf("serve: started (pid %d)\n", previous) || !serve.ProbeServe(state) {
			t.Fatalf("prior detach: %q", text)
		}
		outcome = "already running"
	}
	up := cli("up", "agents", "up")
	pid := serve.ReadServePID(state)
	if pid <= 1 || reuse && previous != pid || !serve.ProbeServe(state) || telemetry.ProbeDaemon(tel) != enabled || enabled && telemetry.ReadPID(tel) != pid {
		t.Fatalf("prior=%d PID=%d locks or daemon mismatch", previous, pid)
	}
	if !enabled {
		s.absent(tel)
	}
	running := doctor("running")
	if !strings.Contains(running, fmt.Sprintf("serve_state=running\nserve_pid=%d\n", pid)) {
		t.Fatalf("wrong service: %s", running)
	}
	list := cli("list", "agents", "list")
	line := fmt.Sprintf("serve: %s (pid %d)\n", outcome, pid)
	if strings.Count(up, "serve:") != 1 || !strings.HasSuffix(up, list+line) {
		t.Fatalf("handoff %q, want roster %q then %q", up, list, line)
	}
	reg, fake := checkLifecycleTeam(t, s, prefix, list, regPath, fakePath)
	write(t, filepath.Join(evidence, "terminals.json"), reg)
	write(t, filepath.Join(evidence, "state.json"), fake)
	countRoots := func() int {
		n := 0
		for _, span := range col.Spans() {
			if span["name"] == "factory.round" {
				n++
			}
		}
		return n
	}
	if enabled && countRoots() != 0 {
		t.Fatal("final root before close")
	}
	cli("close", "close")
	var logs, roots int
	if enabled {
		for _, record := range col.Logs() {
			if telemetrytest.AttrMap(record["attributes"])["event.name"]["stringValue"] == "round.closed" {
				logs++
			}
		}
		roots = countRoots()
		if logs != 1 || roots != 1 {
			t.Fatalf("round.closed=%d factory.round=%d", logs, roots)
		}
		col.Server.Close()
	} else {
		s.absent(tel)
	}
	s.absent(pidPath, filepath.Join(tel, "daemon.pid"))
	if serve.ProbeServe(state) || telemetry.ProbeDaemon(tel) {
		t.Fatal("lock still held")
	}
	until := time.Now().Add(5 * time.Second) // clock-bound
	for !exectest.Exited(pid) {
		if time.Now().After(until) {
			t.Fatalf("watcher %d survived close", pid)
		}
		time.Sleep(10 * time.Millisecond) // clock-bound
	}
	if reg != readFile(t, regPath) || fake != readFile(t, fakePath) {
		t.Fatal("close changed registrations or fake terminals")
	}
	write(t, filepath.Join(evidence, "closed"), readFile(t, closed))
	write(t, filepath.Join(evidence, "calls.jsonl"), readFile(t, filepath.Join(rt.State, "calls.jsonl")))
	summary := fmt.Sprintf("%s doctor=OK %s workers=4 closed=true locks=free prior_roots=0 round.closed=%d factory.round=%d", prefix, strings.TrimSpace(line), logs, roots)
	write(t, filepath.Join(evidence, "observations.txt"), summary+"\n")
	cleanup()
	for _, file := range []string{"build.meta", "commands.txt", "doctor.txt", "running.txt", "up.txt", "list.txt", "close.txt", "terminals.json", "state.json", "calls.jsonl", "closed", "observations.txt", "cleanup.txt"} {
		if readFile(t, filepath.Join(evidence, file)) == "" {
			t.Fatalf("missing evidence: %s", file)
		}
	}
	t.Log(summary, "cleanup=OK")
}

func checkLifecycleTeam(t *testing.T, s startupRecipe, prefix, list, regPath, fakePath string) (string, string) {
	t.Helper()
	reg := s.reg()
	fake := readFile(t, fakePath)
	var state struct {
		ID        string
		Terminals map[string]struct {
			Name, Address, State string
			Labels               map[string]string
		}
	}
	if err := json.Unmarshal([]byte(fake), &state); err != nil || state.ID != reg.CoreID || len(state.Terminals) != 4 || len(reg.Members) != 4 {
		t.Fatalf("expected four registered terminals: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(list, "\n"), "\n")
	if len(lines) != 6 || !strings.Contains(lines[0], "TERMINAL") || strings.Join(strings.Fields(lines[5]), " ") != prefix+"-tester tester pi - off" {
		t.Fatalf("roster %q", list)
	}
	for i, role := range []string{"orchestrator", "spec", "implementer", "reviewer"} {
		name := prefix + "-" + role
		l := reg.Members[name]
		rec := state.Terminals[l.Address]
		if l.Phase != roundpkg.Ready || l.ID == "" || rec.Name != name || rec.Address != l.Address || rec.State != "live" || rec.Labels["factory.launch"] != l.ID || rec.Labels["factory.round"] != reg.RoundID || strings.Join(strings.Fields(lines[i+1]), " ") != name+" "+role+" pi "+l.Address+" idle" {
			t.Fatalf("%s registration or roster mismatch: %s", name, list)
		}
	}
	return readFile(t, regPath), fake
}
