// Package startordertest shows on the compiled commands that a start which has
// not succeeded adds nothing. Its cases run side by side, in at most eight
// rounds that are used again: each case puts back what init wrote, empties the
// round and the fake runtime, and ends what it started. The program of a round
// is the one under ../starttest/testdata/held, or a copy of the source built
// from it, never the test binary.
package startordertest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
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
	commandLimit = 60 * time.Second       // clock-bound
	waitLimit    = 20 * time.Second       // clock-bound
	quiet        = 400 * time.Millisecond // several export intervals, clock-bound
	poll         = 10 * time.Millisecond  // clock-bound
	lanes        = 8
)

const heldProgram = "./internal/cli/starttest/testdata/held"

// The rows of the team that each round has.
const (
	orchestrator = "torchestrator"
	implementer  = "timplementer"
	tester       = "ttester"
)

const team = orchestrator + "\torchestrator\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n" +
	implementer + "\timplementer\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n" +
	"#off " + tester + "\ttester\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n"

// The capture modes, and the environment that gives a start each choice. The
// yes of a round and its factory.env name full.
const (
	full     = "full"
	metadata = "metadata"
	off      = "off"
)

func at(choice string) []string {
	if choice == off {
		return []string{"OTEL_SDK_DISABLED=true"}
	}
	return []string{"FACTORY_OTEL_CAPTURE=" + choice}
}

// The starts that the cases use.
var (
	serveArgs      = []string{"serve", "--detach", "--interval", "0.1", "--sample-interval", "0.1"}
	foregroundArgs = []string{"serve", "--interval", "0.1", "--sample-interval", "0.1"}
	addArgs        = []string{"agents", "add", tester}
	upArgs         = []string{"agents", "up"}
	daemonArgs     = []string{"telemetry", "daemon", "--foreground", "--interval", "0.1", "--sample-interval", "0.1"}
)

// rig is one round, used by one case at a time.
type rig struct {
	t         *testing.T // of the case
	root, dir string
	bin       string
	rt        *herdrtest.Runtime
	base      []string          // the environment of the assistant
	clean     map[string][]byte // the files of the round as init left them
	registry  *telemetrytest.Children
	col       *telemetrytest.Collector
	marker    int
	product   string // of the case, which its first close makes
}

type result struct {
	code        int
	out, errOut string
}

// newRig makes a round with init. It runs in the test itself, before any case:
// the fake runtime sets the environment of the process.
func newRig(t *testing.T, program *telemetrytest.Program) *rig {
	t.Helper()
	fake := herdrtest.Install(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	r := &rig{t: t, root: root, dir: filepath.Join(root, "round"), rt: fake}
	r.base = []string{
		"HOME=" + home, "XDG_STATE_HOME=" + home, "CLAUDE_CONFIG_DIR=" + filepath.Join(home, "claude"),
		"PATH=" + fake.Bin + ":/usr/bin:/bin",
		"HC_SOCKET=" + filepath.Join(fake.State, "endpoint"), "HC_SESSION=" + filepath.Base(fake.Root),
		"FACTORY_NOTIFY_SILENT=1", "NO_PROXY=127.0.0.1,localhost", "TMPDIR=" + os.TempDir(), "LC_ALL=C",
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandLimit)
	defer cancel()
	initRound := exec.CommandContext(ctx, program.Path, "init", r.dir, "--skill", repo, "--name", "order", "--prefix", "t")
	initRound.Dir, initRound.Env = root, r.base
	if out, err := initRound.CombinedOutput(); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	// init copied the program: the round links the build instead.
	r.bin = filepath.Join(r.dir, "bin", "factory")
	if err := os.Remove(r.bin); err != nil {
		t.Fatal(err)
	}
	program.Install(t, r.dir)
	r.write("team.tsv", team)
	r.appendEnv(`LOCK_DIR="`+filepath.Join(root, "locks")+`"`, `OTEL_EXPORTER_OTLP_COMPRESSION="none"`)
	r.clean = r.files()
	return r
}

// files is the content of every file of the round, without bin/.
func (r *rig) files() map[string][]byte {
	r.t.Helper()
	all := map[string][]byte{}
	err := filepath.WalkDir(r.dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			if entry != nil && entry.IsDir() && path == filepath.Join(r.dir, "bin") {
				return fs.SkipDir
			}
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(r.dir, path)
		all[name] = content
		return err
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return all
}

// reset puts the round and the fake runtime back to what they were.
func (r *rig) reset() {
	r.t.Helper()
	// state/ is emptied, with what a case left in place of its files.
	entries, err := os.ReadDir(filepath.Join(r.dir, "state"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.t.Fatal(err)
	}
	for _, entry := range entries {
		if _, ok := r.clean[filepath.Join("state", entry.Name())]; !ok {
			if err := os.RemoveAll(filepath.Join(r.dir, "state", entry.Name())); err != nil {
				r.t.Fatal(err)
			}
		}
	}
	now := r.files()
	for name := range now {
		if _, ok := r.clean[name]; !ok {
			if err := os.Remove(filepath.Join(r.dir, name)); err != nil {
				r.t.Fatal(err)
			}
		}
	}
	for name, content := range r.clean {
		if have, ok := now[name]; !ok || !bytes.Equal(have, content) {
			r.write(name, string(content))
		}
	}
	for _, pattern := range []string{"events.jsonl", "calls.jsonl", "pause-name", "initial-status", "hold.*", "waiting.*", "fail*", "watch.pid"} {
		paths, err := filepath.Glob(filepath.Join(r.rt.State, pattern))
		if err != nil {
			r.t.Fatal(err)
		}
		for _, path := range paths {
			if err := os.Remove(path); err != nil {
				r.t.Fatal(err)
			}
		}
	}
	r.seed()
}

// enter gives the rig to a case: a clean round with the yes to full and the
// line of a collector of its own, and what ends the processes of the case.
func (r *rig) enter(t *testing.T) {
	t.Helper()
	r.t, r.product = t, ""
	r.reset()
	r.col = telemetrytest.NewCollector(t)
	telemetrytest.Yes(t, r.dir, r.col.URL, full)
	r.appendEnv(`OTEL_EXPORTER_OTLP_ENDPOINT="` + r.col.URL + `"`)
	// Registered last, so it runs first: the processes end before the
	// collector does.
	r.registry = telemetrytest.NewChildren(r.bin, r.dir, filepath.Join(r.rt.Bin, "hc"))
	r.registry.Register(t)
}

// scene is one case.
type scene struct {
	name string
	run  func(r *rig)
}

// play runs the scenes in as many rounds as there are processors, eight at most.
func play(t *testing.T, program *telemetrytest.Program, scenes []scene) {
	t.Helper()
	rigs := make([]*rig, min(lanes, runtime.GOMAXPROCS(0), len(scenes)))
	for i := range rigs {
		rigs[i] = newRig(t, program)
	}
	queue := make(chan scene)
	var all sync.WaitGroup
	for _, r := range rigs {
		all.Add(1)
		go func() {
			defer all.Done()
			for next := range queue {
				t.Run(next.name, func(t *testing.T) {
					r.enter(t)
					next.run(r)
				})
			}
		}()
	}
	for _, next := range scenes {
		queue <- next
	}
	close(queue)
	all.Wait()
}

func (r *rig) read(name string) []byte {
	r.t.Helper()
	content, err := os.ReadFile(filepath.Join(r.dir, name))
	if err != nil {
		r.t.Fatal(err)
	}
	return content
}

func (r *rig) write(name, content string) {
	r.t.Helper()
	path := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) appendEnv(lines ...string) {
	r.t.Helper()
	r.write("factory.env", string(r.read("factory.env"))+strings.Join(lines, "\n")+"\n")
}

// seed publishes terminals in the fake runtime and drops its events.
func (r *rig) seed(records ...herdr.Terminal) {
	r.t.Helper()
	if err := os.Remove(filepath.Join(r.rt.State, "events.jsonl")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.t.Fatal(err)
	}
	r.rt.Seed(r.t, records...)
}

// child is a command that runs beside the case.
type child struct {
	cmd    *exec.Cmd
	output bytes.Buffer
	done   <-chan struct{}
}

func (r *rig) command(env []string, args []string) *exec.Cmd {
	cmd := exec.Command(r.bin, args...)
	cmd.Dir, cmd.Env = r.dir, append(append([]string{}, r.base...), env...)
	cmd.WaitDelay = waitLimit
	return cmd
}

// run runs one command of the round and waits for it.
func (r *rig) run(env []string, args ...string) result {
	r.t.Helper()
	cmd := r.command(env, args)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	done, err := r.registry.Start(cmd)
	if err != nil {
		r.t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(commandLimit):
		_ = cmd.Process.Kill()
		<-done
		r.t.Fatalf("%v did not end: %q %q", args, out.String(), errOut.String())
	}
	code := cmd.ProcessState.ExitCode()
	if code < 0 {
		r.t.Fatalf("%v: %v\n%s%s", args, cmd.ProcessState, out.String(), errOut.String())
	}
	return result{code, out.String(), errOut.String()}
}

// exits runs a command that must end with the status, with every part in what
// it wrote.
func (r *rig) exits(code int, env, args []string, parts ...string) result {
	r.t.Helper()
	got := r.run(env, args...)
	if got.code != code {
		r.t.Fatalf("%v: exit %d, not %d: %q %q\n%s", args, got.code, code, got.out, got.errOut, r.log())
	}
	for _, part := range parts {
		if !strings.Contains(got.out+got.errOut, part) {
			r.t.Fatalf("%v: %q %q does not hold %q", args, got.out, got.errOut, part)
		}
	}
	return got
}

// start starts a command beside the case, which ends it by its handle.
func (r *rig) start(env []string, args ...string) *child {
	r.t.Helper()
	c := &child{cmd: r.command(env, args)}
	c.cmd.Stdout, c.cmd.Stderr = &c.output, &c.output
	done, err := r.registry.Start(c.cmd)
	if err != nil {
		r.t.Fatal(err)
	}
	c.done = done
	r.t.Cleanup(c.end)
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

// text is what an ended child wrote.
func (c *child) text() string {
	if !c.ended() {
		return "(still running)"
	}
	return c.output.String()
}

// end interrupts a child that still runs, then kills it, and waits for it.
func (c *child) end() {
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
	<-c.done
}

// kill ends a child at once, as a crash does.
func (r *rig) kill(c *child) {
	r.t.Helper()
	if err := c.cmd.Process.Kill(); err != nil {
		r.t.Fatal(err)
	}
	<-c.done
}

// finish waits for a child that must end with the status.
func (r *rig) finish(c *child, code int, parts ...string) string {
	r.t.Helper()
	select {
	case <-c.done:
	case <-time.After(waitLimit):
		r.t.Fatalf("%v did not end\n%s", c.cmd.Args[1:], r.log())
	}
	got, output := c.cmd.ProcessState.ExitCode(), c.output.String()
	if got != code {
		r.t.Fatalf("%v: exit %d, not %d: %s\n%s", c.cmd.Args[1:], got, code, output, r.log())
	}
	for _, part := range parts {
		if !strings.Contains(output, part) {
			r.t.Fatalf("%v: %q does not hold %q", c.cmd.Args[1:], output, part)
		}
	}
	return output
}

func (r *rig) wait(what string, condition func() bool) {
	r.t.Helper()
	deadline := time.Now().Add(waitLimit)
	for !condition() {
		if time.Now().After(deadline) {
			r.t.Fatalf("%s: not in time\n%s", what, r.log())
		}
		time.Sleep(poll)
	}
}

// point is a place where a command is held until the case lets it go.
type point struct {
	r   *rig
	dir string
}

// holdAt returns a hold at one point of a start or of a close, and the
// environment that gives it to a command. The command passes the point skip
// times before it is held.
func (r *rig) holdAt(p round.StartPoint, skip int) (*point, []string) {
	r.t.Helper()
	return r.holdAs("HOLD", p, skip)
}

// holdAs is holdAt for a later hold of the same command: HOLD2 or HOLD3.
func (r *rig) holdAs(name string, p round.StartPoint, skip int) (*point, []string) {
	r.t.Helper()
	dir, err := os.MkdirTemp(r.root, "hold-")
	if err != nil {
		r.t.Fatal(err)
	}
	h := &point{r: r, dir: dir}
	r.t.Cleanup(h.release)
	return h, []string{name + "_DIR=" + dir, name + "_POINT=" + string(p), fmt.Sprintf("%s_SKIP=%d", name, skip)}
}

// reached waits until a process of the command c is held.
func (h *point) reached(c *child) {
	h.r.t.Helper()
	waiting := filepath.Join(h.dir, "waiting")
	h.r.wait("the hold", func() bool {
		content, err := os.ReadFile(waiting)
		return err == nil && strings.HasSuffix(string(content), "\n") || c.ended()
	})
	if c.ended() {
		h.r.t.Fatalf("%v ended before its hold: %d %s", c.cmd.Args[1:], c.cmd.ProcessState.ExitCode(), c.text())
	}
}

func (h *point) release() {
	if err := os.WriteFile(filepath.Join(h.dir, "release"), nil, 0o600); err != nil && !errors.Is(err, fs.ErrNotExist) {
		h.r.t.Error(err)
	}
}

// held starts a command and waits until it is held at the point.
func (r *rig) held(p round.StartPoint, env []string, args ...string) (*point, *child) {
	r.t.Helper()
	h, hold := r.holdAt(p, 0)
	c := r.start(append(append([]string{}, env...), hold...), args...)
	h.reached(c)
	return h, c
}

// atCore starts a command and waits until Core holds its launch of the worker.
// The returned function lets the launch go on.
func (r *rig) atCore(worker string, env []string, args ...string) (*child, func()) {
	r.t.Helper()
	hold := filepath.Join(r.rt.State, "hold.before-run")
	for path, content := range map[string]string{filepath.Join(r.rt.State, "pause-name"): worker, hold: ""} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			r.t.Fatal(err)
		}
	}
	release := func() {
		if err := os.Remove(hold); err != nil && !errors.Is(err, fs.ErrNotExist) {
			r.t.Error(err)
		}
	}
	r.t.Cleanup(release)
	c := r.start(env, args...)
	r.wait("the launch", func() bool {
		_, err := os.Stat(filepath.Join(r.rt.State, "waiting.before-run"))
		return err == nil || c.ended()
	})
	if c.ended() {
		r.t.Fatalf("%v ended before its launch: %s", args, c.text())
	}
	return c, release
}

// reject makes Core reject the next launch: nothing is created.
func (r *rig) reject() {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.rt.State, "fail.terminal.run"), []byte("name_taken"), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// launches counts the launches that Core was asked for.
func (r *rig) launches() int {
	r.t.Helper()
	n := 0
	for _, call := range r.rt.Calls(r.t) {
		if call.Method == "terminal.run" {
			n++
		}
	}
	return n
}

func (r *rig) log() string {
	content, _ := os.ReadFile(filepath.Join(r.dir, "state", "serve.log"))
	if len(content) > 2000 {
		content = content[len(content)-2000:]
	}
	return string(content)
}

// published reports whether a daemon has written its process ID, which it does
// once it has its lock. A look at that lock before this can take it from under
// the one try of the daemon, which then ends without a word.
func (r *rig) published(c *child) bool {
	content, err := os.ReadFile(filepath.Join(r.dir, "state", "telemetry", "daemon.pid"))
	return err == nil && strings.TrimSpace(string(content)) == strconv.Itoa(c.cmd.Process.Pid)
}

// locked reports whether a process holds the lock of a file of the round.
func (r *rig) locked(name string) bool {
	r.t.Helper()
	file, err := os.OpenFile(filepath.Join(r.dir, name), os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		// A process that is being started may hold a copy of the file, so
		// closing it does not let the lock go.
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		return false
	}
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return true
	}
	r.t.Fatal(err)
	return false
}

func (r *rig) serves() bool { return r.locked("state/serve.lock") }

// servicePID waits for the service that has published its process ID.
func (r *rig) servicePID() int {
	r.t.Helper()
	pid := 0
	r.wait("a service", func() bool {
		pid = round.ServicePID(filepath.Join(r.dir, "state"))
		return pid > 0 && r.serves()
	})
	return pid
}

func (r *rig) noService() {
	r.t.Helper()
	r.wait("no service", func() bool { return !r.serves() })
}

func (r *rig) stop() {
	r.t.Helper()
	r.exits(0, nil, []string{"serve", "--stop"})
	r.noService()
}

// The choice that the collector of the case has at a capture mode, as a start
// takes it from the environment and factory.env.
func (r *rig) choice(capture string) round.Choice {
	if capture == off {
		return round.Choice{}
	}
	return round.Choice{On: true, Collector: r.col.URL, Capture: capture}
}

// stored writes the confirmed choice of an earlier start: off, or a mode.
func (r *rig) stored(capture string) {
	r.t.Helper()
	choice := r.choice(capture)
	content, err := round.StoredParts{Confirmed: &choice}.Encode()
	if err != nil {
		r.t.Fatal(err)
	}
	r.write(filepath.Join("state", round.ChoiceDir, round.ChoiceFile), string(content))
}

func (r *rig) parts() round.StoredParts { return round.ReadActiveChoice(r.dir).Parts }

// record is the stored choice as one word for each part that is there.
func (r *rig) record() string {
	r.t.Helper()
	active := round.ReadActiveChoice(r.dir)
	if active.State == round.ChoiceUnreadable {
		return "unreadable"
	}
	word := func(c *round.Choice) string {
		switch {
		case c == nil:
			return "none"
		case !c.On:
			return off
		case c.Collector != r.col.URL:
			return "elsewhere"
		}
		return c.Capture
	}
	got := word(active.Parts.Confirmed)
	if t := active.Parts.Tentative; t != nil {
		got += " tentative=" + word(&t.Choice)
	}
	if l := active.Parts.Limit; l != nil {
		got += " limit=" + word(l)
	}
	return got
}

func (r *rig) is(record string) {
	r.t.Helper()
	if got := r.record(); got != record {
		r.t.Fatalf("the stored choice: %q, not %q\n%s", got, record, r.log())
	}
}

// bytes is the file of the stored choice as it is, or "" without one.
func (r *rig) bytes() string {
	content, err := os.ReadFile(filepath.Join(r.dir, "state", round.ChoiceDir, round.ChoiceFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.t.Fatal(err)
	}
	return string(content)
}

// pending leaves one record with a new marker in the spool.
func (r *rig) pending() string {
	r.t.Helper()
	r.marker++
	marker := fmt.Sprintf("MARKER-%d-END", r.marker)
	// The body goes out at both capture modes, the content only at full.
	line, err := json.Marshal(map[string]any{"v": 1, "kind": "log", "time": time.Now().Unix(), "body": record(marker),
		"severity": "INFO", "attrs": map[string]any{"event.name": "operator.notify"}, "content": map[string]any{"notify.body": marker}})
	if err != nil {
		r.t.Fatal(err)
	}
	spool := filepath.Join(r.dir, "state", "telemetry", "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(spool), 0o700); err != nil {
		r.t.Fatal(err)
	}
	file, err := os.OpenFile(spool, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		r.t.Fatal(err)
	}
	_, err = file.Write(append(line, '\n'))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		r.t.Fatal(err)
	}
	return marker
}

// record is the part of the record of a marker that goes out without its
// content.
func record(marker string) string { return "RECORD-OF-" + marker[len("MARKER-"):] }

// arrived says what of the record of the marker the collector got in the
// requests after the first from of them. "others" is requests without it.
func (r *rig) arrived(marker string, from int) string {
	requests := r.col.Requests()[from:]
	got := "nothing"
	for _, request := range requests {
		switch {
		case bytes.Contains(request.RawBody, []byte(marker)) && !bytes.Contains(request.RawBody, []byte(record(marker))):
			return "content alone"
		case bytes.Contains(request.RawBody, []byte(marker)):
			return full
		case bytes.Contains(request.RawBody, []byte(record(marker))):
			got = metadata
		case got == "nothing":
			got = "others"
		}
	}
	return got
}

// sends runs one sender with a new record in the spool and says what came of
// it: refused, off (exit 0 and no request), metadata, or full.
func (r *rig) sends(env []string, args ...string) string {
	r.t.Helper()
	marker := r.pending()
	before := len(r.col.Requests())
	got := r.run(env, args...)
	arrived := r.arrived(marker, before)
	switch {
	case got.code == 0 && arrived == "nothing":
		return off
	case got.code == 0:
		return arrived
	case got.code == 1 && arrived == "nothing":
		return "refused"
	}
	r.t.Fatalf("%v: exit %d with %s, %q", args, got.code, arrived, got.errOut)
	return ""
}

// typed types telemetry export at full and at metadata.
func (r *rig) typed() string {
	r.t.Helper()
	export := []string{"telemetry", "export"}
	return "full:" + r.sends(at(full), export...) + " metadata:" + r.sends(at(metadata), export...)
}

func (r *rig) exportsAre(want string) {
	r.t.Helper()
	if got := r.typed(); got != want {
		r.t.Fatalf("typed exports: %q, not %q; stored %q\n%s", got, want, r.record(), r.log())
	}
}

// What the typed exports give under each choice that counts.
const (
	countsFull     = "full:full metadata:metadata"
	countsMetadata = "full:refused metadata:metadata"
	countsOff      = "full:refused metadata:refused"
)

// silent observes, with no command typed, that new records come and that
// nothing sends them: no request over several export intervals, and no service.
func (r *rig) silent() {
	r.t.Helper()
	before := len(r.col.Requests())
	r.pending()
	time.Sleep(quiet)
	if got := len(r.col.Requests()); got != before {
		r.t.Fatalf("%d requests where none may come\n%s", got-before, r.log())
	}
	if r.serves() {
		r.t.Fatalf("a service holds its lock\n%s", r.log())
	}
}

// delivers waits until a new record arrives without a command, and says at
// which capture mode.
func (r *rig) delivers() string {
	r.t.Helper()
	before := len(r.col.Requests())
	marker := r.pending()
	r.wait("a new record", func() bool {
		got := r.arrived(marker, before)
		return got == full || got == metadata
	})
	return r.arrived(marker, before)
}

// closeRound runs close, which must close the round.
func (r *rig) closeRound(env []string) result {
	r.t.Helper()
	got := r.exits(0, env, r.closeArgs())
	if !round.Closed(r.dir, nil) {
		r.t.Fatalf("the round is not closed: %q %q", got.out, got.errOut)
	}
	return got
}

func (r *rig) closeArgs() []string {
	r.t.Helper()
	if r.product == "" {
		product, err := os.MkdirTemp(r.root, "product-")
		if err != nil {
			r.t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(product, "factory"), 0o700); err != nil {
			r.t.Fatal(err)
		}
		r.product = product
	}
	return []string{"close", "--product", r.product}
}

func (r *rig) reopen() {
	r.t.Helper()
	if err := os.Remove(filepath.Join(r.dir, "state", "closed")); err != nil {
		r.t.Fatal(err)
	}
}

// event appends round.closed to the log of the round.
func (r *rig) event() {
	r.t.Helper()
	// init writes no log: its first event opens it.
	content, err := os.ReadFile(filepath.Join(r.dir, "board", "events.jsonl"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.t.Fatal(err)
	}
	log := string(content)
	add := func(actor, kind, data string) {
		log += fmt.Sprintf(`{"seq":%d,"at":"2026-01-01T00:00:01.000Z","actor":%q,"type":%q,"item":null,"ref":null,"data":%s,"text":""}`,
			strings.Count(log, "\n")+1, actor, kind, data) + "\n"
	}
	if log == "" {
		add("factory", "log.opened", `{"format":1,"round":"order","version":"0.10.0"}`)
	}
	add("assistant", "round.closed", "{}")
	r.write(filepath.Join("board", "events.jsonl"), log)
	folder, err := round.Open(r.dir)
	if err != nil {
		r.t.Fatal(err)
	}
	if snapshot, err := folder.ReadLog(); err != nil || !round.Closed("", snapshot.State) {
		r.t.Fatalf("the log does not close the round: %v\n%s", err, log)
	}
}

// remove ends the worker that add launched.
func (r *rig) remove(worker string) {
	r.t.Helper()
	r.exits(0, nil, []string{"agents", "remove", worker})
}
