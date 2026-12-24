// Package starttest proves on the compiled commands who may start a team or a
// service, and with which telemetry choice. Every round is private, every
// collector listens on the loopback, and the runtime on the PATH is the fake
// one of herdrtest.
package starttest

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func TestMain(m *testing.M) {
	code := herdrtest.RunIsolated(m)
	telemetrytest.RemoveProgram()
	os.Exit(code)
}

const (
	commandLimit = 60 * time.Second // clock-bound
	waitLimit    = 20 * time.Second // clock-bound
	poll         = 20 * time.Millisecond
)

// The rows of the team that each round has.
const (
	orchestrator = "torchestrator"
	implementer  = "timplementer"
	tester       = "ttester" // kept for later: agents add starts it
)

const team = orchestrator + "\torchestrator\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n" +
	implementer + "\timplementer\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n" +
	"#off " + tester + "\ttester\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n"

// The arguments of a service that samples and exports fast.
var detached = []string{"serve", "--detach", "--interval", "0.1", "--sample-interval", "0.1"}

// factory is a round that init made, with the compiled command linked into it.
type factory struct {
	t                  *testing.T
	program            *telemetrytest.Program
	root, repo         string
	dir, bin           string
	rt                 *herdrtest.Runtime
	base               []string // the environment of the assistant
	plan, env, teamTSV []byte   // what init left, with the team of the test
	// registries ends the processes of each round of the test, by its folder.
	registries map[string]*telemetrytest.Children
}

type result struct {
	code        int
	out, errOut string
}

func newFactory(t *testing.T) *factory {
	t.Helper()
	runtime := herdrtest.Install(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	f := &factory{t: t, program: telemetrytest.BuildProgram(t), root: root, repo: repo, rt: runtime}
	f.base = []string{
		"HOME=" + home, "XDG_STATE_HOME=" + home, "CLAUDE_CONFIG_DIR=" + filepath.Join(home, "claude"),
		"PATH=" + runtime.Bin + ":/usr/bin:/bin",
		"HC_SOCKET=" + filepath.Join(runtime.State, "endpoint"), "HC_SESSION=" + filepath.Base(runtime.Root),
		"FACTORY_NOTIFY_SILENT=1", "NO_PROXY=127.0.0.1,localhost", "TMPDIR=" + os.TempDir(), "LC_ALL=C",
	}
	f.at(f.newRound("round"))
	return f
}

// initCommand runs init of the build, outside a round.
func (f *factory) initCommand(args ...string) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), commandLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.program.Path, append([]string{"init"}, args...)...)
	cmd.Dir, cmd.Env = f.root, f.base
	if out, err := cmd.CombinedOutput(); err != nil {
		f.t.Fatalf("init %v: %v\n%s", args, err, out)
	}
}

// newRound makes a round with init and returns its folder.
func (f *factory) newRound(name string, extra ...string) string {
	f.t.Helper()
	dir := filepath.Join(f.root, name)
	if len(extra) == 0 {
		extra = []string{"--skill", f.repo}
	}
	f.initCommand(append([]string{dir, "--name", name, "--prefix", "t"}, extra...)...)
	return dir
}

// at makes a round that init made the one of the test.
func (f *factory) at(dir string) {
	f.t.Helper()
	f.dir, f.bin = dir, filepath.Join(dir, "bin", "factory")
	// init copied the program: the round links the build instead.
	if err := os.Remove(f.bin); err != nil {
		f.t.Fatal(err)
	}
	f.program.Install(f.t, dir)
	f.write("team.tsv", team)
	f.appendEnv(`LOCK_DIR="`+filepath.Join(f.root, "locks")+`"`, `OTEL_EXPORTER_OTLP_COMPRESSION="none"`)
	f.env, f.plan, f.teamTSV = f.read("factory.env"), f.read("PLAN.md"), []byte(team)
	// Every round ends what runs in it, whatever the test meant to start: a
	// refusal that does not happen leaves a service behind.
	f.children()
}

// back returns to a round that the test has already made its own.
func (f *factory) back(dir string) {
	f.dir, f.bin = dir, filepath.Join(dir, "bin", "factory")
}

// reset puts back what init wrote, empties state/ and the fake runtime.
func (f *factory) reset() {
	f.t.Helper()
	f.write("factory.env", string(f.env))
	f.write("team.tsv", string(f.teamTSV))
	if err := os.RemoveAll(filepath.Join(f.dir, "PLAN.md")); err != nil {
		f.t.Fatal(err)
	}
	f.write("PLAN.md", string(f.plan))
	for _, name := range []string{"telemetry", "telemetry-choice", "terminals.json", "closed", "serve.log", "serve.lock"} {
		if err := os.RemoveAll(filepath.Join(f.dir, "state", name)); err != nil {
			f.t.Fatal(err)
		}
	}
	f.seed()
}

// seed publishes terminals in the fake runtime and drops its events: their
// numbers start again, and an old higher one would hide the new ones.
func (f *factory) seed(records ...herdr.Terminal) {
	f.t.Helper()
	if err := os.Remove(filepath.Join(f.rt.State, "events.jsonl")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		f.t.Fatal(err)
	}
	f.rt.Seed(f.t, records...)
}

func (f *factory) read(name string) []byte {
	f.t.Helper()
	content, err := os.ReadFile(filepath.Join(f.dir, name))
	if err != nil {
		f.t.Fatal(err)
	}
	return content
}

func (f *factory) write(name, content string) {
	f.t.Helper()
	path := filepath.Join(f.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *factory) appendEnv(lines ...string) {
	f.t.Helper()
	f.write("factory.env", string(f.read("factory.env"))+strings.Join(lines, "\n")+"\n")
}

// planWith returns the plan of init with line in place of its Telemetry line.
// An empty line removes it.
func (f *factory) planWith(line string) string {
	f.t.Helper()
	var out []string
	found := false
	for _, have := range strings.Split(string(f.plan), "\n") {
		if strings.HasPrefix(have, round.TelemetryLabel) {
			found = true
			if line == "" {
				continue
			}
			have = line
		}
		out = append(out, have)
	}
	if !found {
		f.t.Fatal("the plan has no Telemetry line")
	}
	return strings.Join(out, "\n")
}

func (f *factory) answer(line string) {
	f.t.Helper()
	f.write("PLAN.md", f.planWith(line))
}

func yesLine(collector, capture string) string {
	return round.TelemetryLabel + " on, " + collector + ", " + capture
}

func (f *factory) yes(collector, capture string) {
	f.t.Helper()
	telemetrytest.Yes(f.t, f.dir, collector, capture)
}

func endpointLine(collector string) string {
	return `OTEL_EXPORTER_OTLP_ENDPOINT="` + collector + `"`
}

func captureLine(capture string) string { return `FACTORY_OTEL_CAPTURE="` + capture + `"` }

func endpointEnv(collector string) string { return "OTEL_EXPORTER_OTLP_ENDPOINT=" + collector }

// store writes the file of the active choice, as a start leaves it.
func (f *factory) store(parts round.StoredParts) {
	f.t.Helper()
	content, err := parts.Encode()
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(filepath.Join("state", round.ChoiceDir, round.ChoiceFile), string(content))
}

// chosen is a choice that is on and that a start took from factory.env, where
// a yes to metadata writes no line for the capture mode.
func chosen(collector, capture string) *round.Choice {
	captureSource := round.SourceDefault
	if capture == round.CaptureFull {
		captureSource = round.SourceFile
	}
	return &round.Choice{On: true, Collector: collector, Capture: capture,
		Sources: round.ChoiceSources{On: round.SourceFile, Collector: round.SourceFile, Capture: captureSource}}
}

// children ends on every way out what runs in the round: its services and
// telemetry daemons. at registers it before any command of the round.
func (f *factory) children() {
	f.t.Helper()
	registry := telemetrytest.NewChildren(f.bin, f.dir, filepath.Join(f.rt.Bin, "hc"))
	if f.registries == nil {
		f.registries = map[string]*telemetrytest.Children{}
	}
	f.registries[f.dir] = registry
	registry.Register(f.t)
}

// launch starts a command of the round through what ends its processes, so
// that nothing starts once that has begun.
func (f *factory) launch(cmd *exec.Cmd) <-chan struct{} {
	f.t.Helper()
	done, err := f.registries[f.dir].Start(cmd)
	if err != nil {
		f.t.Fatal(err)
	}
	return done
}

// run runs one command of the round with the environment of the assistant and
// what extra adds to it.
func (f *factory) run(extra []string, args ...string) result {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), commandLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.bin, args...)
	cmd.Dir, cmd.Env = f.dir, append(append([]string{}, f.base...), extra...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	<-f.launch(cmd)
	code := cmd.ProcessState.ExitCode()
	if code < 0 {
		f.t.Fatalf("%v: %v\n%s%s", args, cmd.ProcessState, out.String(), errOut.String())
	}
	return result{code, out.String(), errOut.String()}
}

func (f *factory) ok(extra []string, args ...string) result {
	f.t.Helper()
	got := f.run(extra, args...)
	if got.code != 0 {
		f.t.Fatalf("%v: exit %d, %q %q", args, got.code, got.out, got.errOut)
	}
	return got
}

// calls counts the calls of the fake runtime with one method, or all of them.
func (f *factory) calls(method string) int {
	f.t.Helper()
	n := 0
	for _, call := range f.rt.Calls(f.t) {
		if method == "" || call.Method == method {
			n++
		}
	}
	return n
}

func (f *factory) launches() int { return f.calls("terminal.run") }

func (f *factory) exists(name string) bool {
	_, err := os.Lstat(filepath.Join(f.dir, name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		f.t.Fatal(err)
	}
	return err == nil
}

// bytes is the content of every file of the round folder.
func (f *factory) bytes() string {
	f.t.Helper()
	var all strings.Builder
	err := filepath.WalkDir(f.dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || path == f.bin {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		all.WriteString(path + "\x00" + string(content) + "\x00")
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return all.String()
}

// refused runs a start that must not happen: exit 1 with every part, no launch,
// no service and no registration.
func (f *factory) refused(what string, extra, args []string, parts ...string) {
	f.t.Helper()
	launches := f.launches()
	got := f.run(extra, args...)
	if got.code != 1 {
		f.t.Fatalf("%s, %v: exit %d, %q %q", what, args, got.code, got.out, got.errOut)
	}
	for _, part := range parts {
		if !strings.Contains(got.errOut, part) {
			f.t.Fatalf("%s, %v: %q does not hold %q", what, args, got.errOut, part)
		}
	}
	if f.launches() != launches || f.exists("state/terminals.json") || f.exists("state/serve.lock") {
		f.t.Fatalf("%s, %v: %d launches, registrations %v, service %v",
			what, args, f.launches()-launches, f.exists("state/terminals.json"), f.exists("state/serve.lock"))
	}
}

// starts is every command that starts a team or a service, and the previews of
// a team.
func starts() [][]string {
	return [][]string{
		{"agents", "up"}, {"agents", "add", tester},
		{"agents", "up", "--dry-run"}, {"agents", "add", tester, "--dry-run"},
		{"serve"}, detached,
	}
}

// stop ends the service that a start left.
func (f *factory) stop() {
	f.t.Helper()
	f.ok(nil, "serve", "--stop")
}

// register writes the registrations of a ready team and publishes their
// terminals, with one ordinary terminal beside them for the assistant.
func (f *factory) register() *herdrtest.Team {
	f.t.Helper()
	registered := herdrtest.RegisterTeam(f.t, f.dir, map[string]string{orchestrator: "t1", implementer: "t2"})
	records := []herdr.Terminal{{Address: assistantTerminal, Name: "shell", CWD: f.root, Program: "/bin/sh", PID: 900, CreatedMS: 100, State: "live", Status: "idle"}}
	for _, record := range registered.Records {
		records = append(records, record)
	}
	f.seed(records...)
	return registered
}

const assistantTerminal = "t9"

// inTerminal is the environment of the assistant in an ordinary terminal.
func (f *factory) inTerminal() []string {
	return []string{"HC_TERMINAL_SOCKET=" + filepath.Join(f.rt.State, "endpoint"), "HC_TERMINAL_ID=" + assistantTerminal}
}

// as is the environment of a worker of the registered team.
func (f *factory) as(registered *herdrtest.Team, name string) []string {
	launch, ok := registered.Register.Members[name]
	if !ok {
		f.t.Fatalf("no worker %s", name)
	}
	return f.rt.Caller(launch)
}

func waitFor(condition func() bool) bool {
	deadline := time.Now().Add(waitLimit)
	for !condition() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(poll)
	}
	return true
}

// child is a command that runs beside the test. The test ends it by its handle.
type child struct {
	cmd    *exec.Cmd
	output bytes.Buffer
	done   <-chan struct{}
}

func (f *factory) start(args ...string) *child {
	f.t.Helper()
	return f.startWith(nil, args...)
}

// startWith is start with what extra adds to the environment of the assistant.
func (f *factory) startWith(extra []string, args ...string) *child {
	f.t.Helper()
	c := &child{cmd: exec.Command(f.bin, args...)}
	c.cmd.Dir, c.cmd.Env = f.dir, append(append([]string{}, f.base...), extra...)
	c.cmd.Stdout, c.cmd.Stderr = &c.output, &c.output
	c.cmd.WaitDelay = waitLimit
	c.done = f.launch(c.cmd)
	f.t.Cleanup(func() { c.end() })
	return c
}

// end interrupts a child that still runs, then kills it, and waits for it.
func (c *child) end() {
	select {
	case <-c.done:
		return
	default:
	}
	_ = c.cmd.Process.Signal(syscall.SIGINT)
	select {
	case <-c.done:
		return
	case <-time.After(waitLimit):
	}
	_ = c.cmd.Process.Kill()
	<-c.done
}
