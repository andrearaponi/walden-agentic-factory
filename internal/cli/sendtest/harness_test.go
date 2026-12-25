// Package sendtest proves on the compiled commands what may send to a
// collector. Every round is private, every collector listens on the loopback,
// and the runtime on the PATH is the fake one of herdrtest.
//
// The states of the records before and after a close are in the sibling folder
// sendstatetest, which links this file: together they are too long for one
// package.
package sendtest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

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

// factory is a round that init made, with the compiled command linked into it.
type factory struct {
	t    *testing.T
	root string
	dir  string
	bin  string
	rt   *herdrtest.Runtime
	// base is the environment of the assistant, without telemetry settings.
	base []string
	// plan and env are what init left in PLAN.md and factory.env, with the
	// private lock folder and no compression.
	plan, env []byte
	// registries ends the processes of each round of the test, by its folder.
	registries map[string]*telemetrytest.Children
}

type result struct {
	code        int
	out, errOut string
}

func newFactory(t *testing.T) *factory {
	t.Helper()
	program := telemetrytest.BuildProgram(t)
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
	f := &factory{t: t, root: root, dir: filepath.Join(root, "round"), rt: runtime}
	f.base = []string{
		"HOME=" + home, "XDG_STATE_HOME=" + home, "CLAUDE_CONFIG_DIR=" + filepath.Join(home, "claude"),
		"PATH=" + runtime.Bin + ":/usr/bin:/bin",
		"HC_SOCKET=" + filepath.Join(runtime.State, "endpoint"), "HC_SESSION=sendtest",
		"FACTORY_NOTIFY_SILENT=1", "NO_PROXY=127.0.0.1,localhost", "TMPDIR=" + os.TempDir(), "LC_ALL=C",
	}

	ctx, cancel := context.WithTimeout(context.Background(), commandLimit)
	defer cancel()
	init := exec.CommandContext(ctx, program.Path, "init", f.dir, "--skill", repo, "--name", "r2", "--prefix", "t")
	init.Dir, init.Env = root, f.base
	if out, err := init.CombinedOutput(); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	// init copied the program: the round links the build instead.
	f.bin = filepath.Join(f.dir, "bin", "factory")
	if err := os.Remove(f.bin); err != nil {
		t.Fatal(err)
	}
	program.Install(t, f.dir)

	f.appendEnv(`LOCK_DIR="`+filepath.Join(root, "locks")+`"`, `OTEL_EXPORTER_OTLP_COMPRESSION="none"`)
	f.env = f.read("factory.env")
	f.plan = f.read("PLAN.md")
	// Whatever a test means to start, what runs in the round ends with it: a
	// refusal that does not happen leaves a daemon or a service behind.
	f.children()
	return f
}

// reset puts back what init wrote and empties state/.
func (f *factory) reset() {
	f.t.Helper()
	f.write("factory.env", string(f.env))
	f.write("PLAN.md", string(f.plan))
	for _, name := range []string{"telemetry", "telemetry-choice", "terminals.json", "closed"} {
		if err := os.RemoveAll(filepath.Join(f.dir, "state", name)); err != nil {
			f.t.Fatal(err)
		}
	}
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

// dropEnv removes the lines of one setting from factory.env.
func (f *factory) dropEnv(name string) {
	f.t.Helper()
	var kept []string
	for _, line := range strings.Split(string(f.read("factory.env")), "\n") {
		if !strings.HasPrefix(line, name+"=") {
			kept = append(kept, line)
		}
	}
	f.write("factory.env", strings.Join(kept, "\n"))
}

// telemetryLine replaces the Telemetry line of the plan. An empty line removes
// it.
func (f *factory) telemetryLine(line string) {
	f.t.Helper()
	var out []string
	found := false
	for _, have := range strings.Split(string(f.read("PLAN.md")), "\n") {
		if strings.HasPrefix(have, "- **Telemetry:**") {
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
	f.write("PLAN.md", strings.Join(out, "\n"))
}

func (f *factory) yes(collector, capture string) {
	f.t.Helper()
	telemetrytest.Yes(f.t, f.dir, collector, capture)
}

func on(collector, capture string) *round.Choice {
	return &round.Choice{On: true, Collector: collector, Capture: capture}
}

func off() *round.Choice { return &round.Choice{} }

// store writes the file of the active choice, as a start leaves it.
func (f *factory) store(parts round.StoredParts) {
	f.t.Helper()
	content, err := parts.Encode()
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(filepath.Join("state", round.ChoiceDir, round.ChoiceFile), string(content))
}

func (f *factory) confirm(choice *round.Choice) {
	f.t.Helper()
	f.store(round.StoredParts{Confirmed: choice})
}

func (f *factory) unstore() {
	f.t.Helper()
	if err := os.RemoveAll(filepath.Join(f.dir, "state", round.ChoiceDir)); err != nil {
		f.t.Fatal(err)
	}
}

const launchID = "0123456789abcdef0123456789abcdef"

// register writes the registrations with one launch that has launchID.
func (f *factory) register() {
	f.t.Helper()
	f.saveRegister(func(register *round.Register) {
		register.Members["wf-impl"] = round.Launch{ID: launchID, Role: "implementer", Kind: "pi", Program: "/bin/sh", Phase: round.Reserved}
	})
}

func (f *factory) saveRegister(edit func(*round.Register)) {
	f.t.Helper()
	if err := os.RemoveAll(filepath.Join(f.dir, "state", "terminals.json")); err != nil {
		f.t.Fatal(err)
	}
	folder := &round.Folder{Dir: f.dir, RealDir: f.dir}
	lock, err := folder.LockLaunches()
	if err != nil {
		f.t.Fatal(err)
	}
	defer lock.Close()
	register, err := lock.Load("core-sendtest")
	if err != nil {
		f.t.Fatal(err)
	}
	edit(register)
	if err := lock.Save(register); err != nil {
		f.t.Fatal(err)
	}
}

// worker is the environment of a worker's command of the registered launch,
// with what else it has.
func worker(extra ...string) []string {
	return append([]string{round.LaunchEnv + "=" + launchID}, extra...)
}

func endpointEnv(collector string) string { return "OTEL_EXPORTER_OTLP_ENDPOINT=" + collector }

func (f *factory) environment(extra []string) []string {
	return append(append([]string{}, f.base...), extra...)
}

// children ends on every way out what runs in the round: its services and
// telemetry daemons. newFactory registers it before any command of the round.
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
	cmd.Dir, cmd.Env = f.dir, f.environment(extra)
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
	if got.code != 0 || got.errOut != "" {
		f.t.Fatalf("%v: exit %d, %q %q", args, got.code, got.out, got.errOut)
	}
	return got
}

// record leaves one record with the marker in the spool. It is the
// notification of an assistant whose shell names the collector.
func (f *factory) record(collector, marker string) {
	f.t.Helper()
	// Only the notifications are counted: a service or a daemon that runs adds
	// its samples to the spool at any moment.
	notices := func() int { return strings.Count(f.spool(), `"operator.notify"`) }
	before := notices()
	f.ok([]string{endpointEnv(collector)}, "notify", "title", marker)
	if got := notices(); got != before+1 {
		f.t.Fatalf("the notification left %d records", got-before)
	}
}

func (f *factory) spool() string {
	content, err := os.ReadFile(filepath.Join(f.dir, "state", "telemetry", "events.jsonl"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		f.t.Fatal(err)
	}
	return string(content)
}

func (f *factory) records() int { return strings.Count(f.spool(), "\n") }

func mustContain(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("%q is missing in:\n%s", part, text)
		}
	}
}

// pending leaves a record with the marker at the end of the spool.
func (f *factory) pending(marker string) {
	f.t.Helper()
	line := fmt.Sprintf(`{"v":1,"kind":"log","time":%d,"body":"test","severity":"INFO","attrs":{"event.name":"operator.notify"},"content":{"notify.body":%q}}`,
		time.Now().Unix(), marker)
	f.write(filepath.Join("state", "telemetry", "events.jsonl"), f.spool()+line+"\n")
}

// closeRound closes the round with the command, in the environment of extra.
func (f *factory) closeRound(extra []string) result {
	f.t.Helper()
	product := filepath.Join(f.root, "product")
	if err := os.MkdirAll(filepath.Join(product, "factory"), 0o700); err != nil {
		f.t.Fatal(err)
	}
	got := f.run(extra, "close", "--product", product)
	if got.code != 0 || !round.Closed(f.dir, nil) {
		f.t.Fatalf("close: %+v", got)
	}
	return got
}

// telemetryBytes is the content of every file below state/telemetry/.
func (f *factory) telemetryBytes() string {
	f.t.Helper()
	var all strings.Builder
	dir := filepath.Join(f.dir, "state", "telemetry")
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		all.WriteString(strings.TrimPrefix(path, dir) + " " + strconv.Itoa(len(content)) + "\n" + string(content))
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return "no state/telemetry"
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return all.String()
}

// sentText is what a collector received after its first skip requests:
// headers and bodies.
func sentText(collector *telemetrytest.Collector, skip int) string {
	var all strings.Builder
	for _, request := range collector.Requests()[skip:] {
		for name, values := range request.Headers {
			all.WriteString(name + ": " + strings.Join(values, ",") + "\n")
		}
		all.WriteString(request.Path + " " + string(request.RawBody) + "\n")
	}
	return all.String()
}

func requests(collector *telemetrytest.Collector) int { return len(collector.Requests()) }

// waitFor waits for a condition with a limit, and reports whether it held.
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

func (f *factory) start(extra []string, args ...string) *child {
	f.t.Helper()
	c := &child{cmd: exec.Command(f.bin, args...)}
	c.cmd.Dir, c.cmd.Env = f.dir, f.environment(extra)
	c.cmd.Stdout, c.cmd.Stderr = &c.output, &c.output
	c.cmd.WaitDelay = waitLimit
	c.done = f.launch(c.cmd)
	f.t.Cleanup(func() { c.end(f.t) })
	return c
}

func (c *child) ended() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// end interrupts a child that still runs, then kills it, and waits for it.
func (c *child) end(t *testing.T) {
	t.Helper()
	if c.ended() {
		return
	}
	_ = c.cmd.Process.Signal(syscall.SIGINT)
	select {
	case <-c.done:
		return
	case <-time.After(waitLimit):
	}
	_ = c.cmd.Process.Kill()
	select {
	case <-c.done:
		t.Errorf("a child did not end at its interrupt")
	case <-time.After(waitLimit):
		t.Errorf("a child did not end")
	}
}
