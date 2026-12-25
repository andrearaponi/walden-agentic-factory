package starttest

// What the tests of the start of a service and of two starts share: the held
// program and what a test asks about a round. restarttest, the sibling
// package, uses this file and harness_test.go through links.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

const (
	// quiet is how long a test waits for a request that must not come. A
	// service that sends does it every 0.1 s.
	quiet = 600 * time.Millisecond // clock-bound
	// activeFile is the file of the active choice.
	activeFile = "state/" + round.ChoiceDir + "/" + round.ChoiceFile
)

// The service in the foreground, sampling and exporting as fast as detached.
var foreground = []string{"serve", "--interval", "0.1", "--sample-interval", "0.1"}

// holdable makes the program of the round the one that can be held.
func (f *factory) holdable() {
	f.t.Helper()
	held := telemetrytest.BuildPackage(f.t, "./internal/cli/starttest/testdata/held")
	if err := os.Remove(f.bin); err != nil {
		f.t.Fatal(err)
	}
	held.Install(f.t, f.dir)
}

// point is one hold of a command at a point of its start.
type point struct {
	f   *factory
	dir string
	env []string // what the held command has beside the rest
}

func (f *factory) holdAt(p round.StartPoint) *point {
	f.t.Helper()
	dir, err := os.MkdirTemp(f.root, "hold-")
	if err != nil {
		f.t.Fatal(err)
	}
	return &point{f: f, dir: dir, env: []string{"HOLD_DIR=" + dir, "HOLD_POINT=" + string(p)}}
}

// reached waits until a process of the command stands at the point, and returns
// its process ID.
func (h *point) reached(c *child) int {
	h.f.t.Helper()
	pid := 0
	if !waitFor(func() bool {
		content, err := os.ReadFile(filepath.Join(h.dir, "waiting"))
		pid, _ = strconv.Atoi(strings.TrimSpace(string(content)))
		return err == nil && pid > 0 || c.ended()
	}) || pid == 0 {
		h.f.t.Fatalf("%v did not come to the point: %s\n%s", c.cmd.Args[1:], c.text(), h.f.log())
	}
	return pid
}

func (h *point) release() {
	h.f.t.Helper()
	if err := os.WriteFile(filepath.Join(h.dir, "release"), nil, 0o600); err != nil {
		h.f.t.Fatal(err)
	}
}

// startHeld starts a command that stands at the point, and returns when it does.
func (f *factory) startHeld(p round.StartPoint, extra, args []string) (*point, *child, int) {
	f.t.Helper()
	h := f.holdAt(p)
	c := f.startWith(append(append([]string{}, extra...), h.env...), args...)
	// Registered after the start, so that it runs before the end of the child.
	f.t.Cleanup(h.release)
	return h, c, h.reached(c)
}

func (c *child) ended() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// text is the output of a command that has ended.
func (c *child) text() string {
	if !c.ended() {
		return "(the command still runs)"
	}
	return c.output.String()
}

// exit waits for the command and checks its exit status and the parts of its
// output.
func (f *factory) exit(c *child, code int, parts ...string) {
	f.t.Helper()
	select {
	case <-c.done:
	case <-time.After(waitLimit):
		f.t.Fatalf("%v did not end\n%s", c.cmd.Args[1:], f.log())
	}
	got, output := c.cmd.ProcessState.ExitCode(), c.output.String()
	if got != code {
		f.t.Fatalf("%v: exit %d, not %d: %s\n%s", c.cmd.Args[1:], got, code, output, f.log())
	}
	for _, part := range parts {
		if !strings.Contains(output, part) {
			f.t.Fatalf("%v: %q does not hold %q", c.cmd.Args[1:], output, part)
		}
	}
}

// fails runs a command that must end with exit 1 and every part on standard
// error.
func (f *factory) fails(extra, args []string, parts ...string) result {
	f.t.Helper()
	got := f.run(extra, args...)
	if got.code != 1 {
		f.t.Fatalf("%v with %v: exit %d, %q %q", args, extra, got.code, got.out, got.errOut)
	}
	for _, part := range parts {
		if !strings.Contains(got.errOut, part) {
			f.t.Fatalf("%v with %v: %q does not hold %q", args, extra, got.errOut, part)
		}
	}
	return got
}

// log is the log of the service, for a message.
func (f *factory) log() string {
	content, _ := os.ReadFile(filepath.Join(f.dir, "state", "serve.log"))
	if len(content) > 2000 {
		content = content[len(content)-2000:]
	}
	return string(content)
}

// locked reports whether a process holds the lock of a file of the round.
func (f *factory) locked(name string) bool {
	f.t.Helper()
	file, err := os.OpenFile(filepath.Join(f.dir, name), os.O_RDWR, 0)
	if os.IsNotExist(err) {
		return false
	}
	if err != nil {
		f.t.Fatal(err)
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return true
	}
	_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	return false
}

func (f *factory) serves() bool { return f.locked("state/serve.lock") }

func (f *factory) exports() bool { return f.locked("state/telemetry/daemon.lock") }

// published reports whether a daemon has written its process ID, which it does
// once it has its lock. A look at that lock before this can take it from under
// the one try of the daemon.
func (f *factory) published(c *child) bool {
	content, err := os.ReadFile(filepath.Join(f.dir, "state", "telemetry", "daemon.pid"))
	return err == nil && strings.TrimSpace(string(content)) == strconv.Itoa(c.cmd.Process.Pid)
}

// servicePID waits for the service that has published its process ID.
func (f *factory) servicePID() int {
	f.t.Helper()
	pid := 0
	if !waitFor(func() bool {
		pid = round.ServicePID(filepath.Join(f.dir, "state"))
		return pid > 0 && f.serves()
	}) {
		f.t.Fatalf("no service\n%s", f.log())
	}
	return pid
}

// noService waits until nothing holds the lock of the service.
func (f *factory) noService() {
	f.t.Helper()
	if !waitFor(func() bool { return !f.serves() }) || f.exists("state/serve.pid") {
		f.t.Fatalf("a service is left\n%s", f.log())
	}
}

// active is the file of the active choice, or "" when there is none.
func (f *factory) active() string {
	content, err := os.ReadFile(filepath.Join(f.dir, activeFile))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return string(content)
}

// confirmed checks that the stored choice is one that a start confirmed: on to
// the collector with the capture mode, with nothing beside it.
func (f *factory) confirmed(collector, capture string) {
	f.t.Helper()
	got := round.ReadActiveChoice(f.dir).Parts
	want := round.Choice{On: true, Collector: collector, Capture: capture}
	if got.Confirmed == nil || !got.Confirmed.Same(want) || got.Tentative != nil || got.Limit != nil {
		f.t.Fatalf("the stored choice is not the confirmed %s: %s", want.Text(), f.active())
	}
}

// allow records a yes to the capture mode and the line of the collector.
func (f *factory) allow(collector, capture string) {
	f.t.Helper()
	f.yes(collector, capture)
	f.appendEnv(endpointLine(collector))
}

// sends waits for a request beyond the ones that the collector has.
func (f *factory) sends(col *telemetrytest.Collector) {
	f.t.Helper()
	before := len(col.Requests())
	if !waitFor(func() bool { return len(col.Requests()) > before }) {
		f.t.Fatalf("no request\n%s", f.log())
	}
}

// records is the size of the spool.
func (f *factory) records() int64 {
	info, err := os.Stat(filepath.Join(f.dir, "state", "telemetry", "events.jsonl"))
	if err != nil {
		return 0
	}
	return info.Size()
}

// silent checks that new records come and that no request comes for them.
func (f *factory) silent(col *telemetrytest.Collector) {
	f.t.Helper()
	requests, spool := len(col.Requests()), f.records()
	if !waitFor(func() bool { return f.records() > spool }) {
		f.t.Fatalf("no new record\n%s", f.log())
	}
	time.Sleep(quiet)
	if got := len(col.Requests()); got != requests {
		f.t.Fatalf("%d requests where none may come\n%s", got-requests, f.log())
	}
}

func (f *factory) lines(text string) int {
	content, err := os.ReadFile(filepath.Join(f.dir, "state", "serve.log"))
	if err != nil {
		return 0
	}
	return strings.Count(string(content), text)
}

// unsent puts every record of the spool back among the ones to send.
func (f *factory) unsent() {
	f.t.Helper()
	if f.records() == 0 {
		f.t.Fatal("no record to send")
	}
	if err := os.Remove(filepath.Join(f.dir, "state", "telemetry", "cursors.json")); err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
}

// worker is the environment of one worker of the team that up started.
func (f *factory) worker() []string {
	f.t.Helper()
	folder, err := round.Open(f.dir)
	if err != nil {
		f.t.Fatal(err)
	}
	register, err := folder.Terminals()
	if err != nil {
		f.t.Fatal(err)
	}
	launch, ok := register.Members[implementer]
	if !ok {
		f.t.Fatalf("no worker %s", implementer)
	}
	return f.rt.Caller(launch)
}

// The environment of a shell that names the choice of a service, so that an
// edit of factory.env stops no sample of it.
func shell(collector, capture string) []string {
	return []string{endpointEnv(collector), "FACTORY_OTEL_CAPTURE=" + capture, "OTEL_SDK_DISABLED=false"}
}
