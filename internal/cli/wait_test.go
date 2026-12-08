package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// tick is the time between two checks of the log by a wait.
const tick = 200 * time.Millisecond

// buffer is an output that a test reads while the command still writes it.
type buffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// running is a call that runs beside the test.
type running struct {
	t              *testing.T
	clock          *clocktest.Clock
	stdout, stderr *buffer
	signals        chan os.Signal
	done           chan struct{}
	code           int
}

// launch starts a call beside the test and returns at once.
func (f *fixture) launch(pane string, args ...string) *running {
	f.t.Helper()
	if f.clock == nil {
		f.clock = clocktest.New(fixtureNow)
	}
	f.t.Setenv("HERDR_PANE_ID", pane)
	f.t.Setenv("PATH", f.path)
	r := &running{t: f.t, clock: f.clock, stdout: &buffer{}, stderr: &buffer{},
		signals: make(chan os.Signal, 1), done: make(chan struct{})}
	env := f.env(args, r.stdout, r.stderr)
	env.Signals = r.signals
	go func() {
		r.code = Main(env)
		close(r.done)
	}()
	f.t.Cleanup(func() {
		select {
		case <-r.done:
			return
		default:
		}
		r.signals <- syscall.SIGTERM
		select {
		case <-r.done:
		case <-time.After(5 * time.Second): // NFR4 bound
			f.t.Error("a call did not end")
		}
	})
	return r
}

// start starts a wait and returns once it waits on its clock, or has ended.
func (f *fixture) start(pane string, args ...string) *running {
	f.t.Helper()
	if f.clock == nil {
		f.clock = clocktest.New(fixtureNow)
	}
	before := f.clock.Count(tick)
	r := f.launch(pane, append([]string{"wait"}, args...)...)
	r.ticked(before)
	return r
}

// until returns once ok holds, checking again until then for a bounded time.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	limit := time.After(5 * time.Second) // NFR4 bound
	for !ok() {
		select {
		case <-limit:
			t.Fatalf("waited in vain for %s", what)
		case <-time.After(time.Millisecond):
		}
	}
}

func (r *running) ended() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

// ticked returns once the wait has armed its next check of the log more than
// before times, or has ended.
func (r *running) ticked(before int) {
	r.t.Helper()
	until(r.t, "the wait to look again", func() bool { return r.ended() || r.clock.Count(tick) > before })
}

// advance moves the clock, by one check of the log or more, and returns once
// the wait has acted on it.
func (r *running) advance(d time.Duration) {
	r.t.Helper()
	before := r.clock.Count(tick)
	r.clock.Advance(d)
	r.ticked(before)
}

func (r *running) goesOn() {
	r.t.Helper()
	if r.ended() {
		r.t.Fatalf("the call ended with %d:\n%s%s", r.code, r.stdout, r.stderr)
	}
}

func (r *running) result() result {
	r.t.Helper()
	select {
	case <-r.done:
	case <-time.After(5 * time.Second): // NFR4 bound
		r.t.Fatalf("the call did not end:\n%s%s", r.stdout, r.stderr)
	}
	return result{r.code, r.stdout.String(), r.stderr.String()}
}

// waiting is a fixture with item A in which every agent works.
func waiting(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.zone = time.UTC
	f.addItem("A", "event-log", "event-log", "walden-factory")
	for name, pane := range map[string]string{orch: pOrch, "wf-spec": pSpec, "wf-implementer": pImpl,
		"wf-reviewer": pRev, "wf-tester": pTester} {
		f.herdr.Set(name, "working", 100, pane)
	}
	return f
}

// allWorking is the line of the statuses of a wait of the orchestrator when
// every agent works.
const allWorking = "agents: wf-spec=working wf-implementer=working wf-reviewer=working wf-tester=working\n"

const doneLine = "#4 12:00 wf-spec step.done A design\n"

func TestWait_R1_AC4_Unchanged(t *testing.T) {
	f := waiting(t)
	f.setCursor(orch, "2\n")
	w := f.start(pOrch)
	w.goesOn()
	w.signals <- syscall.SIGTERM
	w.result().want(t, 143, "", "")
	if got := f.bytesOf(f.cursorFile(orch)); got != "2\n" {
		t.Errorf("the cursor holds %q", got)
	}
	f.done()
	f.ok(pOrch, "inbox").want(t, 0, "events #3..#4\n"+doneLine+"factory show A\n", "")

	// A wait that is refused leaves it too.
	f.setCursor(orch, "40\n")
	f.refused(pOrch, args("wait"), "state/cursors/wf-orchestrator", "4")
	if got := f.bytesOf(f.cursorFile(orch)); got != "40\n" {
		t.Errorf("the cursor holds %q", got)
	}
}

func TestWait_R1_AC5_InboxDuringWait(t *testing.T) {
	f := waiting(t)
	w := f.start(pOrch, "--limit", "60")
	f.done()
	f.ok(pOrch, "inbox").want(t, 0, "events #1..#4\n"+doneLine+"factory show A\n", "")
	w.advance(tick)
	w.goesOn()
	w.advance(60 * time.Second) // NFR4 bound
	w.result().want(t, 0, "nothing new after 60 s\n"+allWorking, "")
}

// hold takes the lock of an actor as another call would.
func hold(t *testing.T, path string) (release func()) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("%s is not free: %v", path, err)
	}
	t.Cleanup(func() { file.Close() })
	return func() { file.Close() }
}

func (f *fixture) lockFile(actor string) string { return f.at("state", "cursors", actor+".lock") }

func TestWait_R1_AC8_Wait(t *testing.T) {
	for _, command := range []string{"inbox", "wait"} {
		t.Run(command, func(t *testing.T) {
			f := waiting(t)
			f.done()
			release := hold(t, f.lockFile(orch))
			before, after := make(chan string, 4), make(chan string, 4)
			f.lockHooks = LockHooks{BeforeLock: func(a string) { before <- a }, AfterLock: func(a string) { after <- a }}
			call := f.launch(pOrch, command)
			select {
			case <-before:
			case <-time.After(5 * time.Second): // NFR4 bound
				t.Fatal("the call did not reach its lock")
			}
			select {
			case <-after:
				t.Fatal("the call passed a lock that the test holds")
			case <-time.After(200 * time.Millisecond):
			}
			call.goesOn()
			if out := call.stdout.String(); out != "" {
				t.Fatalf("printed %q", out)
			}
			release()
			r := call.result()
			if r.code != 0 || strings.Count(r.stdout, doneLine) != 1 {
				t.Fatalf("exit %d, %q %q", r.code, r.stdout, r.stderr)
			}
			if got := f.bytesOf(f.cursorFile(orch)); got != "4\n" {
				t.Errorf("the cursor holds %q", got)
			}
		})
	}
	t.Run("not held while a wait waits", func(t *testing.T) {
		f := waiting(t)
		w := f.start(pOrch)
		w.goesOn()
		hold(t, f.lockFile(orch))()
	})
}

func TestWait_R3_AC1_StartWithEvents(t *testing.T) {
	f := waiting(t)
	f.write(f.at("state", "panes.tsv"), "wf-orchestrator\tw1:p1\tw1:t1\nwf-spec\tw1:p2\tw1:t1\n"+
		"wf-implementer\tw1:p3\tw1:t1\nwf-reviewer\tw1:p4\tw1:t1\n")
	f.done()
	f.done()
	f.clock = clocktest.New(fixtureNow)
	r := f.launch(pOrch, "wait").result()
	r.want(t, 0, "events #1..#6\n"+doneLine+"#6 12:00 wf-spec step.done A design\nfactory show A\n"+
		"agents: wf-spec=working wf-implementer=working wf-reviewer=working\n", "")
	calls := func() (got []string) {
		for _, c := range f.herdr.Calls() {
			got = append(got, c.Method+" "+strings.Join(c.Args, " "))
		}
		sort.Strings(got)
		return got
	}
	want := []string{"agent get wf-implementer", "agent get wf-reviewer", "agent get wf-spec"}
	if got := calls(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls %v", got)
	}

	// The assistant, from a pane without a row.
	f.put(orch, "question.asked", "", map[string]any{"audience": "assistant", "blocking": false, "question": "a?"}, "")
	f.put(orch, "question.asked", "", map[string]any{"audience": "assistant", "blocking": false, "question": "b?"}, "")
	f.herdr = &herdrtest.Fake{}
	for name, pane := range map[string]string{orch: pOrch, "wf-spec": pSpec, "wf-implementer": pImpl, "wf-reviewer": pRev} {
		f.herdr.Set(name, "working", 100, pane)
	}
	r = f.launch("w9:p9", "wait").result()
	if r.code != 0 || !equal(printed(r.stdout), []int64{7, 8}) {
		t.Errorf("the assistant: %d %q %q", r.code, r.stdout, r.stderr)
	}
	want = []string{"agent get wf-implementer", "agent get wf-orchestrator", "agent get wf-reviewer",
		"agent get wf-spec", "agent list "}
	if got := calls(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls %v", got)
	}
}

func TestWait_R3_AC2_Within200ms(t *testing.T) {
	f := waiting(t)
	w := f.start(pOrch)
	w.goesOn()
	f.done()
	w.clock.Advance(tick)
	w.result().want(t, 0, "events #1..#4\n"+doneLine+"factory show A\n"+allWorking, "")
}

func TestWait_R3_AC3_NotForActor(t *testing.T) {
	f := waiting(t)
	w := f.start(pOrch)
	f.note()
	f.put("wf-spec", "signal", "", map[string]any{"fact": "f", "source": "s"}, "")
	w.advance(10 * time.Minute) // NFR4 bound
	w.goesOn()
	w.advance(50 * time.Minute) // NFR4 bound
	w.result().want(t, 0, "nothing new after 3600 s\n"+allWorking, "")
}

func TestWait_R3_AC4_Limit(t *testing.T) {
	f := waiting(t)
	w := f.start(pSpec, "--limit", "60")
	w.advance(60*time.Second - tick) // NFR4 bound
	w.goesOn()
	w.clock.Advance(tick)
	w.result().want(t, 0, "nothing new after 60 s\n", "")
	if got := f.bytesOf(f.cursorFile("wf-spec")); got != "2\n" {
		t.Errorf("the cursor holds %q", got)
	}
	if calls := f.herdr.Calls(); len(calls) != 0 {
		t.Errorf("a wait of a spec agent called %v", calls)
	}
}

func TestWait_R3_AC5_LimitOption(t *testing.T) {
	f := waiting(t)
	w := f.start(pSpec)
	w.advance(3599 * time.Second) // NFR4 bound
	w.goesOn()
	w.clock.Advance(time.Second) // NFR4 bound
	w.result().want(t, 0, "nothing new after 3600 s\n", "")

	w = f.start(pSpec, "--limit", "86400")
	w.advance(86399 * time.Second) // NFR4 bound
	w.goesOn()
	w.clock.Advance(time.Second) // NFR4 bound
	w.result().want(t, 0, "nothing new after 86400 s\n", "")

	for _, bad := range []string{"0", "86401", "-5", "1m", ""} {
		f.wrong(pSpec, []string{"wait", "--limit", bad}, "--limit", "usage: factory wait")
	}
}

func TestWait_R3_AC6_CutLine(t *testing.T) {
	f := waiting(t)
	f.assigned("A", "wf-spec", "design", "")
	before := f.logBytes()
	f.put("wf-spec", "step.done", "A", map[string]any{"step": "design"}, "")
	whole := f.logBytes()
	f.write(f.at("board", "events.jsonl"), whole[:len(before)+30])

	w := f.start(pOrch)
	w.advance(tick)
	w.goesOn()
	f.write(f.at("board", "events.jsonl"), whole)
	w.clock.Advance(tick)
	w.result().want(t, 0, "events #1..#4\n"+doneLine+"factory show A\n"+allWorking, "")
}

func TestWait_R6_AC4_Signals(t *testing.T) {
	for signal, status := range map[os.Signal]int{syscall.SIGTERM: 143, syscall.SIGINT: 130} {
		f := waiting(t)
		w := f.start(pOrch)
		w.signals <- signal
		w.result().want(t, status, "", "")
	}
}

func TestWait_R7_AC1_SecondWait(t *testing.T) {
	f := waiting(t)
	w := f.start(pOrch)
	pid := strconv.Itoa(os.Getpid())
	r := f.run(pOrch, "wait")
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "process "+pid) || !strings.Contains(r.stderr, "kill "+pid) {
		t.Fatalf("the second wait: %d %q %q", r.code, r.stdout, r.stderr)
	}
	w.goesOn()
	f.done()
	w.clock.Advance(tick)
	if r := w.result(); r.code != 0 || !strings.Contains(r.stdout, doneLine) {
		t.Fatalf("the first wait: %d %q %q", r.code, r.stdout, r.stderr)
	}
	// Once it has ended, another starts.
	f.start(pOrch).goesOn()
}

// appendRaw adds bytes to the log as no command would.
func (f *fixture) appendRaw(line string) { f.write(f.at("board", "events.jsonl"), f.logBytes()+line) }

func TestWait_R10_AC1_BadLine(t *testing.T) {
	f := waiting(t) // lines 1 and 2
	f.setCursor(orch, "1\n")
	good := f.logBytes()

	f.appendRaw(`{"seq": 3}` + "\n")
	f.refused(pOrch, args("inbox"), "line 3", "factory log verify")
	f.refused(pOrch, args("wait"), "line 3", "factory log verify")

	f.write(f.at("board", "events.jsonl"), good)
	w := f.start(pOrch)
	f.appendRaw(`{"seq": 3}` + "\n")
	w.clock.Advance(tick)
	r := w.result()
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "line 3") || !strings.Contains(r.stderr, "factory log verify") {
		t.Fatalf("a running wait: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if got := f.bytesOf(f.cursorFile(orch)); got != "1\n" {
		t.Errorf("the cursor holds %q", got)
	}
}

func TestWait_R10_AC2_ForeignPane(t *testing.T) {
	f := waiting(t)
	f.herdr.List = []herdr.Agent{{Name: "wf4-reviewer", PaneID: "w9:p9"}}
	for _, command := range []string{"wait", "inbox"} {
		f.refused("w9:p9", args(command), "wf4-reviewer", "state/panes.tsv")
	}
	if _, err := os.Stat(f.at("state", "cursors")); !os.IsNotExist(err) {
		t.Errorf("state/cursors: %v", err)
	}
}

func TestWait_R10_AC3_NoState(t *testing.T) {
	f := waiting(t)
	if err := os.RemoveAll(f.at("state")); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, f.dir)
	for _, command := range []string{"inbox", "wait"} {
		f.refused(noPane, args(command), "state/")
	}
	if after := snapshot(t, f.dir); after != before {
		t.Errorf("the factory folder changed:\n%s", after)
	}
}

func TestWait_R10_AC5_Help(t *testing.T) {
	f := waiting(t)
	for _, command := range []string{"wait", "inbox"} {
		r := f.ok(pOrch, command, "--help")
		if !strings.HasPrefix(r.stdout, "usage: factory "+command) {
			t.Errorf("%s --help: %q", command, r.stdout)
		}
	}
	f.wrong(pOrch, args("wait --limitt 5"), "usage: factory wait")
	f.wrong(pOrch, args("wait extra"), "usage: factory wait")
	f.wrong(pOrch, args("inbox extra"), "usage: factory inbox")
	f.wrong(pOrch, args("inbox --limit 5"), "usage: factory inbox")
	if _, err := os.Stat(f.at("state", "cursors")); !os.IsNotExist(err) {
		t.Errorf("state/cursors: %v", err)
	}
}

func TestWait_NFR4_Reader(t *testing.T) {
	f := waiting(t)
	f.done()
	age(t, f.dir)
	outside := func() string {
		var kept []string
		for _, line := range strings.Split(snapshot(t, f.dir), "\n") {
			if !strings.Contains(line, f.at("state", "cursors")) {
				kept = append(kept, line)
			}
		}
		return strings.Join(kept, "\n")
	}
	before := outside()
	f.ok(pOrch, "inbox")
	f.setCursor(orch, "0\n")
	if r := f.launch(pOrch, "wait").result(); r.code != 0 || !strings.Contains(r.stdout, doneLine) {
		t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
	}
	if after := outside(); after != before {
		t.Errorf("a file outside state/cursors changed:\n%s\nwas:\n%s", after, before)
	}
}
