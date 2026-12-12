package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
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
		case <-time.After(5 * time.Second): // clock-bound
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
	limit := time.After(5 * time.Second) // clock-bound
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
	case <-time.After(5 * time.Second): // clock-bound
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
	w.advance(60 * time.Second) // clock-bound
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
			case <-time.After(5 * time.Second): // clock-bound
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

func TestWait_R3_AC2_AssistantWakesOnVerifyDone(t *testing.T) {
	f := waiting(t)
	w := f.start(noPane)
	w.goesOn()

	f.assigned("", "wf-implementer", "verify", "")
	f.put("wf-implementer", "step.blocked", "", map[string]any{"step": "verify", "reason": "lock dirty"}, "")
	f.put("wf-implementer", "step.paused", "", map[string]any{"step": "verify"}, "handover")
	w.advance(tick)
	w.goesOn()

	hash := "66fed9d0123456789012345678901234567890ab"
	doneEv := f.put("wf-implementer", "step.done", "", map[string]any{
		"step":    "verify",
		"commits": map[string]any{"walden-factory": hash},
	}, "all 19 features green")
	w.clock.Advance(tick)
	r := w.result()
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("assistant wait: exit %d, stdout=%q, stderr=%q", r.code, r.stdout, r.stderr)
	}
	wantLine := fmt.Sprintf("#%d 12:00 wf-implementer step.done verify verify walden-factory=66fed9d\n", doneEv.Seq)
	if !strings.Contains(r.stdout, wantLine) {
		t.Errorf("stdout missing %q:\n%s", wantLine, r.stdout)
	}
	if !strings.Contains(r.stdout, "factory show --step verify\n") {
		t.Errorf("stdout missing %q:\n%s", "factory show --step verify", r.stdout)
	}
}

func TestWait_R3_AC3_NotForActor(t *testing.T) {
	f := waiting(t)
	w := f.start(pOrch)
	f.note()
	f.put("wf-spec", "signal", "", map[string]any{"fact": "f", "source": "s"}, "")
	w.advance(10 * time.Minute) // clock-bound
	w.goesOn()
	w.advance(50 * time.Minute) // clock-bound
	w.result().want(t, 0, "nothing new after 3600 s\n"+allWorking, "")
}

func TestWait_R3_AC4_Limit(t *testing.T) {
	f := waiting(t)
	w := f.start(pSpec, "--limit", "60")
	w.advance(60*time.Second - tick) // clock-bound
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
	w.advance(3599 * time.Second) // clock-bound
	w.goesOn()
	w.clock.Advance(time.Second) // clock-bound
	w.result().want(t, 0, "nothing new after 3600 s\n", "")

	w = f.start(pSpec, "--limit", "86400")
	w.advance(86399 * time.Second) // clock-bound
	w.goesOn()
	w.clock.Advance(time.Second) // clock-bound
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

// paneOf is the pane of an agent of the fixture.
var paneOf = map[string]string{orch: pOrch, "wf-spec": pSpec, "wf-implementer": pImpl, "wf-reviewer": pRev, "wf-tester": pTester}

// listening returns once the running wait waits for a change of an agent.
func (f *fixture) listening(name string) {
	f.t.Helper()
	until(f.t, "a call that waits on "+name, func() bool { return f.herdr.Blocked(name) })
}

// becomes changes the status of an agent during a wait, and returns once the
// wait has that answer.
func (f *fixture) becomes(w *running, name, status string, change int64) {
	f.t.Helper()
	f.listening(name)
	f.herdr.Set(name, status, change, paneOf[name])
	until(f.t, "the wait to take the change of "+name, func() bool { return w.ended() || f.herdr.Blocked(name) })
}

// statuses is the line of the statuses of a wait of the orchestrator, every
// agent working but those named.
func statuses(other ...string) string {
	line := "agents:"
	for _, name := range []string{"wf-spec", "wf-implementer", "wf-reviewer", "wf-tester"} {
		status := "working"
		for i := 0; i+1 < len(other); i += 2 {
			if other[i] == name {
				status = other[i+1]
			}
		}
		line += " " + name + "=" + status
	}
	return line + "\n"
}

// reportsOf are the report lines of an output.
func reportsOf(output string) []string {
	var out []string
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "agent ") || strings.HasPrefix(line, "question ") {
			out = append(out, line)
		}
	}
	return out
}

// quiet runs a wait to its limit and expects no report. It changes nothing of
// the clock but those seconds.
func (f *fixture) quiet(pane string, args ...string) {
	f.t.Helper()
	w := f.start(pane, append([]string{"--limit", "3600"}, args...)...)
	w.goesOn()
	w.advance(3600*time.Second - tick) // clock-bound
	w.goesOn()
	w.clock.Advance(tick)
	r := w.result()
	if r.code != 0 || !strings.HasPrefix(r.stdout, "nothing new after 3600 s\n") || len(reportsOf(r.stdout)) != 0 {
		f.t.Fatalf("a quiet wait: %d %q %q", r.code, r.stdout, r.stderr)
	}
}

// clockTime is a time of the day of the tests of the watch.
func clockTime(hour, minute int) time.Time {
	return time.Date(2026, 12, 7, hour, minute, 0, 0, time.UTC)
}

// assignedAt assigns a step of an item at a time.
func (f *fixture) assignedAt(when time.Time, item, to, step string) {
	f.t.Helper()
	f.putAt(when, orch, "item.assigned", item, map[string]any{"to": to, "step": step}, "")
}

// held is a fixture in which wf-spec holds the step design of A, assigned at
// 20:41, and is idle at change number 300; the clock stands at 20:50.
func held(t *testing.T) *fixture {
	t.Helper()
	f := waiting(t)
	f.assignedAt(clockTime(20, 41), "A", "wf-spec", "design")
	f.herdr.Set("wf-spec", "idle", 300, pSpec)
	f.clock = clocktest.New(clockTime(20, 50))
	return f
}

const stalled = "agent wf-spec: free for 20 min, holds A design since 20:41"

// reportsAt expects a running wait to end with these reports when the clock
// reaches a time, and not one check before.
func reportsAt(w *running, when time.Time, reports ...string) {
	w.t.Helper()
	w.advance(when.Sub(w.clock.Now()) - tick)
	w.goesOn()
	w.clock.Advance(tick)
	r := w.result()
	if r.code != 0 || !reflect.DeepEqual(reportsOf(r.stdout), reports) {
		w.t.Fatalf("at %s: exit %d, %q %q\nwant %q", when.Format("15:04"), r.code, r.stdout, r.stderr, reports)
	}
}

func TestWait_R4_AC1_Blocked(t *testing.T) {
	f := waiting(t)
	w := f.start(pOrch)
	w.goesOn()
	f.becomes(w, "wf-spec", "blocked", 101)
	w.result().want(t, 0, "agent wf-spec: blocked\n"+statuses("wf-spec", "blocked"), "")
	if got := f.bytesOf(f.cursorFile(orch)); got != "2\n" {
		t.Errorf("the cursor holds %q", got)
	}
}

func TestWait_R4_AC2_Gone(t *testing.T) {
	gone := "agent wf-reviewer: gone\n" + statuses("wf-reviewer", "gone")
	t.Run("not found during a wait", func(t *testing.T) {
		f := waiting(t)
		w := f.start(pOrch)
		f.listening("wf-reviewer")
		f.herdr.NotFound("wf-reviewer")
		w.result().want(t, 0, gone, "")
	})
	t.Run("not found at the start", func(t *testing.T) {
		f := waiting(t)
		f.herdr.NotFound("wf-reviewer")
		f.launch(pOrch, "wait").result().want(t, 0, gone, "")
	})
	t.Run("in another pane", func(t *testing.T) {
		f := waiting(t)
		f.herdr.Set("wf-reviewer", "working", 100, "w9:p9")
		f.launch(pOrch, "wait").result().want(t, 0, gone, "")
	})
	t.Run("moved during a wait", func(t *testing.T) {
		f := waiting(t)
		w := f.start(pOrch)
		f.listening("wf-reviewer")
		f.herdr.Set("wf-reviewer", "idle", 101, "w9:p9")
		w.result().want(t, 0, gone, "")
	})
}

func TestWait_R4_AC3_Stall(t *testing.T) {
	zone := time.FixedZone("test", 5*3600+45*60)
	assigned := time.Date(2026, 12, 7, 14, 56, 0, 0, time.UTC)
	if _, offset := assigned.In(time.Local).Zone(); offset == 5*3600+45*60 {
		t.Fatal("positive control: time.Local is at +05:45, so this check cannot tell the zones apart")
	}
	f := waiting(t)
	f.zone = zone
	f.assignedAt(assigned, "A", "wf-spec", "design")
	f.herdr.Set("wf-spec", "idle", 300, pSpec)
	f.clock = clocktest.New(clockTime(15, 0))
	w := f.start(pOrch)
	reportsAt(w, clockTime(15, 20), stalled)
}

func TestWait_R4_AC4_NoOpenStep(t *testing.T) {
	f := held(t)
	f.herdr.Set("wf-implementer", "idle", 301, pImpl)
	f.put("wf-spec", "step.blocked", "A", map[string]any{"step": "design", "reason": "x"}, "")
	f.ok(pOrch, "inbox")
	f.quiet(pOrch)
}

func TestWait_R4_AC5_Wait(t *testing.T) {
	f := held(t)
	w := f.start(pOrch)
	w.advance(15 * time.Minute) // clock-bound
	f.becomes(w, "wf-spec", "working", 301)
	w.advance(time.Minute) // clock-bound
	f.becomes(w, "wf-spec", "idle", 302)
	reportsAt(w, clockTime(21, 26), stalled)
}

func TestWait_R4_AC6_OncePerChange(t *testing.T) {
	t.Run("blocked", func(t *testing.T) {
		f := waiting(t)
		f.herdr.Set("wf-spec", "blocked", 410, pSpec)
		first := f.launch(pOrch, "wait").result()
		if !reflect.DeepEqual(reportsOf(first.stdout), []string{"agent wf-spec: blocked"}) {
			t.Fatalf("%q", first.stdout)
		}
		f.quiet(pOrch)
		f.herdr.Set("wf-spec", "blocked", 412, pSpec)
		third := f.launch(pOrch, "wait").result()
		if !reflect.DeepEqual(reportsOf(third.stdout), []string{"agent wf-spec: blocked"}) {
			t.Fatalf("%q", third.stdout)
		}
	})
	t.Run("stalled", func(t *testing.T) {
		f := held(t)
		reportsAt(f.start(pOrch), clockTime(21, 10), stalled)
		f.clock.Advance(time.Minute) // clock-bound
		f.quiet(pOrch)
	})
}

func TestWait_R4_AC7_StallOption(t *testing.T) {
	f := held(t)
	reportsAt(f.start(pOrch, "--stall", "2"), clockTime(20, 52),
		"agent wf-spec: free for 2 min, holds A design since 20:41")
	for _, bad := range []string{"0", "1441", "x"} {
		f.wrong(pOrch, []string{"wait", "--stall", bad}, "--stall", "usage: factory wait")
	}
	f.wrong(pSpec, args("wait --stall 3"), "--stall", "usage: factory wait")
}

func TestWait_R4_AC8_TwoCalls(t *testing.T) {
	f := waiting(t)
	f.write(f.at("state", "panes.tsv"), "wf-orchestrator\tw1:p1\tw1:t1\nwf-spec\tw1:p2\tw1:t1\n"+
		"wf-implementer\tw1:p3\tw1:t1\nwf-reviewer\tw1:p4\tw1:t1\n")
	w := f.start(pOrch)
	names := []string{"wf-spec", "wf-implementer", "wf-reviewer"}
	for _, name := range names {
		f.listening(name)
	}
	for range [59]int{} {
		w.advance(time.Minute) // clock-bound
	}
	w.goesOn()
	w.clock.Advance(time.Minute) // clock-bound
	w.result()
	for _, name := range names {
		calls := f.herdr.About(name)
		if len(calls) != 2 || calls[0].Method != "agent get" || calls[1].Method != "agent wait" {
			t.Errorf("%s: %v", name, calls)
		}
		want := []string{name, "idle", "blocked", "done", "unknown"}
		if len(calls) == 2 && !reflect.DeepEqual(calls[1].Args, want) {
			t.Errorf("%s waits for %v", name, calls[1].Args)
		}
	}
	if all := f.herdr.Calls(); len(all) != 6 {
		t.Errorf("calls %v", all)
	}
}

func TestWait_R4_AC9_SpellAcrossWaits(t *testing.T) {
	for change, due := range map[int64]time.Time{300: clockTime(21, 10), 302: clockTime(21, 13)} {
		t.Run(strconv.FormatInt(change, 10), func(t *testing.T) {
			f := held(t)
			first := f.start(pOrch)
			first.advance(3 * time.Minute) // clock-bound
			f.putAt(clockTime(20, 53), "assistant", "decision", "", map[string]any{"decision": "d", "by": "operator"}, "")
			first.clock.Advance(tick)
			if r := first.result(); r.code != 0 || len(reportsOf(r.stdout)) != 0 {
				t.Fatalf("the first wait: %q %q", r.stdout, r.stderr)
			}
			f.clock = clocktest.New(clockTime(20, 53))
			f.herdr.Set("wf-spec", "idle", change, pSpec)
			reportsAt(f.start(pOrch), due, stalled)
		})
	}
}

func TestWait_R4_AC10_TwoSteps(t *testing.T) {
	f := waiting(t)
	f.addItem("B", "factory-commands", "factory-commands", "walden-factory")
	f.addItem("C", "board-views", "board-views", "walden-factory")
	f.assignedAt(clockTime(20, 30), "B", "wf-spec", "design")
	f.assignedAt(clockTime(20, 40), "C", "wf-spec", "requirements")
	f.herdr.Set("wf-spec", "idle", 300, pSpec)
	f.clock = clocktest.New(clockTime(20, 50))
	reportsAt(f.start(pOrch), clockTime(21, 10),
		"agent wf-spec: free for 20 min, holds B design since 20:30",
		"agent wf-spec: free for 20 min, holds C requirements since 20:40")
}

func TestWait_R4_AC11_Unknown(t *testing.T) {
	// For 25 minutes it is past the limit of a stall: a measure kept while the
	// status is unknown would be reported then.
	for name, c := range map[string]struct {
		unknown time.Duration
		due     time.Time
	}{
		"for less than the limit": {10 * time.Minute, clockTime(21, 35)}, // clock-bound
		"for more than the limit": {25 * time.Minute, clockTime(21, 50)}, // clock-bound
	} {
		t.Run(name, func(t *testing.T) {
			f := held(t)
			w := f.start(pOrch)
			w.advance(15 * time.Minute) // clock-bound
			f.becomes(w, "wf-spec", "unknown", 301)
			w.advance(c.unknown)
			w.goesOn()
			f.becomes(w, "wf-spec", "idle", 302)
			reportsAt(w, c.due, stalled)
		})
	}
}

func TestWait_R4_AC12_BadWatchState(t *testing.T) {
	f := waiting(t)
	f.herdr.Set("wf-spec", "blocked", 410, pSpec)
	f.launch(pOrch, "wait").result()
	f.write(f.at("state", "cursors", orch+".watch"), "{{")
	r := f.launch(pOrch, "wait").result()
	if r.code != 0 || !reflect.DeepEqual(reportsOf(r.stdout), []string{"agent wf-spec: blocked"}) {
		t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
	}
	if !strings.Contains(r.stderr, "state/cursors/wf-orchestrator.watch") {
		t.Errorf("the warning: %q", r.stderr)
	}
	f.herdr.Set("wf-spec", "working", 411, pSpec)
	w := f.start(pOrch, "--limit", "60")
	w.advance(time.Minute) // clock-bound
	if r := w.result(); r.stderr != "" {
		t.Errorf("the next wait: %q", r.stderr)
	}
}

func TestWait_R4_AC13_GoneOncePerPlace(t *testing.T) {
	f := waiting(t)
	gone := []string{"agent wf-reviewer: gone"}
	reported := func() {
		t.Helper()
		if r := f.launch(pOrch, "wait").result(); !reflect.DeepEqual(reportsOf(r.stdout), gone) {
			t.Fatalf("%q %q", r.stdout, r.stderr)
		}
	}
	calls := func(want ...string) {
		t.Helper()
		var got []string
		for _, c := range f.herdr.About("wf-reviewer") {
			got = append(got, c.Method)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("calls about wf-reviewer: %v, want %v", got, want)
		}
		f.forget()
	}

	f.herdr.NotFound("wf-reviewer")
	reported()
	f.forget()
	f.herdr.NotFound("wf-reviewer")
	f.quiet(pOrch)
	calls("agent get")

	// Found in its pane again, then gone again: a new report.
	f.herdr.Set("wf-reviewer", "working", 101, pRev)
	f.quiet(pOrch)
	f.herdr.NotFound("wf-reviewer")
	reported()

	// Not found while a call waits for it: asked no more in that wait.
	f.herdr.Set("wf-reviewer", "working", 102, pRev)
	f.quiet(pOrch)
	f.forget()
	f.herdr.Set("wf-reviewer", "working", 102, pRev)
	w := f.start(pOrch)
	f.listening("wf-reviewer")
	f.herdr.NotFound("wf-reviewer")
	if r := w.result(); !reflect.DeepEqual(reportsOf(r.stdout), gone) {
		t.Fatalf("%q %q", r.stdout, r.stderr)
	}
	calls("agent get", "agent wait")

	// In another pane: once for each pane.
	f.herdr.Set("wf-reviewer", "working", 500, "w9:p9")
	reported()
	f.herdr.Set("wf-reviewer", "working", 503, "w9:p9")
	f.quiet(pOrch)
	f.herdr.Set("wf-reviewer", "working", 504, "w9:p10")
	reported()
}

// forget starts a fake Herdr anew, with every agent working, so that the calls
// of one wait can be counted.
func (f *fixture) forget() {
	f.herdr = &herdrtest.Fake{}
	for name, pane := range paneOf {
		f.herdr.Set(name, "working", 100, pane)
	}
}

func TestWait_R4_AC14_DoneToIdle(t *testing.T) {
	f := held(t)
	f.herdr.Set("wf-spec", "done", 300, pSpec)
	w := f.start(pOrch)
	w.advance(10 * time.Minute) // clock-bound
	f.becomes(w, "wf-spec", "idle", 301)
	reportsAt(w, clockTime(21, 10), stalled)
	f.quiet(pOrch)
}

func TestWait_R4_AC15_IdleToDone(t *testing.T) {
	f := held(t)
	w := f.start(pOrch)
	w.advance(10 * time.Minute) // clock-bound
	f.becomes(w, "wf-spec", "done", 302)
	reportsAt(w, clockTime(21, 20), stalled)
}

// questions asks n questions at a time: the last one blocks.
func (f *fixture) questions(when time.Time, n int) {
	f.t.Helper()
	for i := 1; i <= n; i++ {
		f.putAt(when, orch, "question.asked", "", map[string]any{"audience": "operator", "blocking": i == n, "question": "q?"}, "")
	}
}

func TestWait_R6_AC2_DueReports(t *testing.T) {
	t.Run("the orchestrator", func(t *testing.T) {
		f := waiting(t)
		w := f.start(pOrch)
		f.listening("wf-reviewer")
		f.done()
		f.herdr.Set("wf-reviewer", "blocked", 101, pRev)
		w.result().want(t, 0, "events #1..#4\n"+doneLine+"factory show A\nagent wf-reviewer: blocked\n"+
			statuses("wf-reviewer", "blocked"), "")
		f.quiet(pOrch)
	})
	t.Run("the assistant", func(t *testing.T) {
		f := waiting(t)
		f.questions(clockTime(20, 0), 4)
		f.ok(noPane, "inbox")
		f.putAt(clockTime(20, 31), orch, "question.asked", "", map[string]any{"audience": "operator", "blocking": false, "question": "new?"}, "")
		f.clock = clocktest.New(clockTime(20, 31))
		r := f.launch(noPane, "wait").result()
		if r.code != 0 || !strings.Contains(r.stdout, "question 5 for operator\n    new?\n") ||
			!reflect.DeepEqual(reportsOf(r.stdout), []string{"question 4: open for 31 min, for operator"}) {
			t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
		}
	})
}

func TestWait_R6_AC3_StatusLine(t *testing.T) {
	f := waiting(t)
	f.herdr.Set("wf-reviewer", "idle", 101, pRev)
	f.herdr.Set("wf-tester", "unknown", 102, pTester)
	f.herdr.Fail("wf-implementer")
	w := f.start(pOrch, "--limit", "60")
	w.advance(time.Minute) // clock-bound
	r := w.result()
	want := "nothing new after 60 s\nagents: wf-spec=working wf-implementer=not asked wf-reviewer=idle wf-tester=unknown\n"
	if r.code != 0 || r.stdout != want {
		t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
	}
}

func TestWait_R9_AC4_Order(t *testing.T) {
	f := waiting(t)
	f.done()
	f.herdr.Set("wf-spec", "blocked", 101, pSpec)
	f.launch(pOrch, "wait").result().want(t, 0,
		"events #1..#4\n"+doneLine+"factory show A\nagent wf-spec: blocked\n"+statuses("wf-spec", "blocked"), "")
}

// recorder writes a herdr that only records that it was run.
func recorder(t *testing.T, sh, path, record string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!"+sh+"\necho \"$@\" >> '"+record+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestWait_R10_AC4_HerdrFails(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	for name, missing := range map[string]func(f *fixture) (appears string){
		"not on PATH": func(f *fixture) string {
			f.herdrNil = true
			return filepath.Join(f.path, "herdr")
		},
		"a path that names nothing": func(f *fixture) string {
			f.herdrPath = f.at("no-herdr")
			return f.herdrPath
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := waiting(t)
			path := missing(f)
			record := f.at("record")
			warned := func(w *running) {
				t.Helper()
				w.goesOn()
				if got := w.stderr.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "Herdr") ||
					!strings.Contains(got, "wf-spec") {
					t.Fatalf("the warning: %q", got)
				}
				// The program appears after the warning: a wait that still
				// asked would run it.
				recorder(t, sh, path, record)
				w.advance(time.Second) // clock-bound
			}
			asked := func() {
				t.Helper()
				if got := f.bytesOf(record); got != "(no file)" {
					t.Fatalf("herdr was run: %q", got)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			w := f.start(pOrch)
			warned(w)
			f.done()
			w.clock.Advance(tick)
			r := w.result()
			if r.code != 0 || !strings.Contains(r.stdout, doneLine) ||
				!strings.Contains(r.stdout, "wf-spec=not asked wf-implementer=not asked") {
				t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
			}
			asked()
			w = f.start(pOrch, "--limit", "60")
			warned(w)
			w.advance(time.Minute) // clock-bound
			if r := w.result(); r.code != 0 || !strings.HasPrefix(r.stdout, "nothing new after 60 s\n") {
				t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
			}
			asked()
		})
	}
	t.Run("a failing call", func(t *testing.T) {
		f := waiting(t)
		f.herdr.Fail("wf-spec")
		w := f.start(pOrch)
		w.goesOn()
		if got := w.stderr.String(); !strings.Contains(got, "Herdr") || !strings.Contains(got, "wf-spec") {
			t.Fatalf("the warning: %q", got)
		}
		f.becomes(w, "wf-reviewer", "blocked", 101)
		if r := w.result(); !reflect.DeepEqual(reportsOf(r.stdout), []string{"agent wf-reviewer: blocked"}) {
			t.Fatalf("%q %q", r.stdout, r.stderr)
		}
		if calls := f.herdr.About("wf-spec"); len(calls) != 1 {
			t.Errorf("calls about wf-spec: %v", calls)
		}
	})
	t.Run("a call that fails while it waits", func(t *testing.T) {
		f := waiting(t)
		w := f.start(pOrch, "--limit", "60")
		f.listening("wf-spec")
		f.herdr.Fail("wf-spec")
		until(t, "the warning", func() bool { return strings.Contains(w.stderr.String(), "wf-spec") })
		w.advance(time.Minute) // clock-bound
		if r := w.result(); r.code != 0 || strings.Count(r.stderr, "\n") != 1 || !strings.Contains(r.stderr, "Herdr") {
			t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
		}
		var got []string
		for _, c := range f.herdr.About("wf-spec") {
			got = append(got, c.Method)
		}
		if want := []string{"agent get", "agent wait", "agent get"}; !reflect.DeepEqual(got, want) {
			t.Errorf("calls about wf-spec: %v", got)
		}
	})
}

const noWait = "agent wf-orchestrator: free for 45 min with no wait running"

// asked is a fixture whose question 4, blocking, was asked at 20:00 and already
// shown to the assistant; the clock stands there.
func asked(t *testing.T) *fixture {
	t.Helper()
	f := waiting(t)
	f.questions(clockTime(20, 0), 4)
	f.ok(noPane, "inbox")
	f.clock = clocktest.New(clockTime(20, 0))
	return f
}

func TestWait_R5_AC1_Stall45(t *testing.T) {
	f := held(t)
	reportsAt(f.start(noPane), clockTime(21, 35), "agent wf-spec: free for 45 min, holds A design since 20:41")
}

func TestWait_R5_AC2_OrchestratorNoWait(t *testing.T) {
	idle := func() *fixture {
		f := waiting(t)
		f.herdr.Set(orch, "idle", 200, pOrch)
		f.clock = clocktest.New(clockTime(20, 0))
		return f
	}
	t.Run("no wait of its own", func(t *testing.T) {
		f := idle()
		reportsAt(f.start(noPane), clockTime(20, 45), noWait)
	})
	t.Run("its wait runs", func(t *testing.T) {
		f := idle()
		its := f.start(pOrch, "--limit", "86400")
		mine := f.start(noPane, "--limit", "3600")
		for range [59]int{} {
			before := f.clock.Count(tick)
			f.clock.Advance(time.Minute) // clock-bound
			until(t, "both waits to look again", func() bool { return mine.ended() || f.clock.Count(tick) >= before+2 })
			mine.goesOn()
		}
		f.clock.Advance(time.Minute) // clock-bound
		r := mine.result()
		if r.code != 0 || len(reportsOf(r.stdout)) != 0 || !strings.HasPrefix(r.stdout, "nothing new after 3600 s\n") {
			t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
		}
		its.goesOn()
	})
	t.Run("measured from the end of its wait", func(t *testing.T) {
		f := idle()
		its := f.start(pOrch, "--limit", "86400")
		mine := f.start(noPane)
		// Ended with the clock still: the assistant has probed only at 20:00,
		// when the wait ran.
		its.signals <- syscall.SIGTERM
		its.result()
		mine.advance(10 * time.Minute) // clock-bound
		reportsAt(mine, clockTime(20, 55), noWait)
	})
}

func TestWait_R5_AC3_Question(t *testing.T) {
	f := asked(t)
	reportsAt(f.start(noPane), clockTime(20, 30), "question 4: open for 30 min, for operator")
}

func TestWait_R5_AC4_Once(t *testing.T) {
	t.Run("a question", func(t *testing.T) {
		f := asked(t)
		reportsAt(f.start(noPane), clockTime(20, 30), "question 4: open for 30 min, for operator")
		f.quiet(noPane)
	})
	t.Run("no wait running", func(t *testing.T) {
		f := waiting(t)
		f.herdr.Set(orch, "idle", 200, pOrch)
		f.clock = clocktest.New(clockTime(20, 0))
		reportsAt(f.start(noPane), clockTime(20, 45), noWait)
		f.quiet(noPane)
	})
}

func TestWait_R5_AC5_Options(t *testing.T) {
	f := asked(t)
	f.assignedAt(clockTime(20, 0), "A", "wf-spec", "design")
	f.herdr.Set("wf-spec", "idle", 300, pSpec)
	reportsAt(f.start(noPane, "--stall", "3", "--question-age", "10"), clockTime(20, 3),
		"agent wf-spec: free for 3 min, holds A design since 20:00")
	reportsAt(f.start(noPane, "--stall", "3", "--question-age", "10"), clockTime(20, 10),
		"question 4: open for 10 min, for operator")
	for _, bad := range [][]string{{"--question-age", "0"}, {"--question-age", "1441"}, {"--stall", "1441"}} {
		f.wrong(noPane, append([]string{"wait"}, bad...), bad[0], "usage: factory wait")
	}
	f.wrong(pOrch, args("wait --question-age 10"), "--question-age", "usage: factory wait")
	f.wrong(pSpec, args("wait --question-age 10"), "--question-age", "usage: factory wait")
}

func TestWait_R5_AC6_NoBlockedNoGone(t *testing.T) {
	f := waiting(t)
	f.herdr.Set("wf-spec", "blocked", 410, pSpec)
	f.herdr.NotFound("wf-reviewer")
	f.quiet(noPane)
}

func TestWait_R5_AC7_Held(t *testing.T) {
	f := asked(t)
	f.assignedAt(clockTime(20, 0), "A", "wf-spec", "design")
	f.herdr.Set("wf-spec", "idle", 300, pSpec)
	f.herdr.Set(orch, "idle", 200, pOrch)
	f.putAt(clockTime(20, 0), "assistant", "round.hold", "", map[string]any{}, "")
	f.ok(pOrch, "inbox")
	f.quiet(noPane)
	f.quiet(pOrch)
	w := f.start(pOrch)
	f.becomes(w, "wf-spec", "blocked", 301)
	if r := w.result(); !reflect.DeepEqual(reportsOf(r.stdout), []string{"agent wf-spec: blocked"}) {
		t.Fatalf("held, blocked: %q %q", r.stdout, r.stderr)
	}
}

// holdAndResume holds the round for an hour, from 21:00, with no wait running,
// and shows both events to the actor of a pane.
func holdAndResume(f *fixture, pane string) {
	f.t.Helper()
	f.putAt(clockTime(21, 0), "assistant", "round.hold", "", map[string]any{}, "")
	f.putAt(clockTime(22, 0), "assistant", "round.resume", "", map[string]any{}, "")
	f.ok(pane, "inbox")
	f.clock = clocktest.New(clockTime(22, 0))
}

func TestWait_R5_AC8_Resume(t *testing.T) {
	t.Run("a stalled holder", func(t *testing.T) {
		f := held(t)
		first := f.start(pOrch)
		first.advance(5 * time.Minute) // clock-bound
		first.signals <- syscall.SIGTERM
		first.result()
		holdAndResume(f, pOrch)
		reportsAt(f.start(pOrch), clockTime(22, 20), stalled)
	})
	t.Run("a question", func(t *testing.T) {
		f := asked(t)
		first := f.start(noPane)
		first.advance(5 * time.Minute) // clock-bound
		first.signals <- syscall.SIGTERM
		first.result()
		holdAndResume(f, noPane)
		reportsAt(f.start(noPane), clockTime(22, 30), "question 4: open for 150 min, for operator")
	})
}

// What follows needs real processes: the binary of this tree, and a herdr that
// is a script. The script names every program by its absolute path, so it runs
// under any PATH.

type scripted struct {
	f       *fixture
	herdr   string // the script, in bin/ of the factory folder
	binary  string
	pids    string // "<pid> <agent>" of each `agent wait`, which then sleeps
	prompts string // the arguments of every `agent prompt`
	sh, ps  string
	path    string // the PATH of the binary
	seen    []int  // every child that waited, to leave none behind
}

func programs(t *testing.T, names ...string) []string {
	t.Helper()
	out := make([]string, len(names))
	for i, name := range names {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if out[i], err = filepath.Abs(path); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// newScripted writes the herdr of a fixture. It must be made before the first call
// of the fixture, which narrows the PATH of the test.
func newScripted(f *fixture) *scripted {
	f.t.Helper()
	p := programs(f.t, "sh", "sleep", "cat", "ps")
	sh, sleep, cat := p[0], p[1], p[2]
	s := &scripted{f: f, herdr: f.at("bin", "herdr"), binary: f.at("bin", "factory"),
		pids: f.at("pids"), prompts: f.at("prompts"), sh: sh, ps: p[3]}
	s.path = strings.Join([]string{f.at("bin"), filepath.Dir(f.git), filepath.Dir(sh)}, string(os.PathListSeparator))

	var panes, list []string
	for _, name := range []string{orch, "wf-spec", "wf-implementer", "wf-reviewer", "wf-tester"} {
		panes = append(panes, fmt.Sprintf("%s) pane=%s ;;", name, paneOf[name]))
		list = append(list, fmt.Sprintf(`{"agent":"claude","agent_status":"working","name":%q,"pane_id":%q}`, name, paneOf[name]))
	}
	listed := f.write(f.at("agents.json"),
		`{"id":"cli:agent:list","result":{"agents":[`+strings.Join(list, ",")+`],"type":"agent_list"}}`+"\n")
	body := "#!" + sh + `
case "$1 $2" in
"agent get")
	case "$3" in ` + strings.Join(panes, " ") + ` esac
	printf '{"id":"cli:agent:get","result":{"agent":{"agent":"claude","agent_status":"working","name":"%s","pane_id":"%s","state_change_seq":100},"type":"agent_info"}}\n' "$3" "$pane" ;;
"agent wait")
	echo "$$ $3" >> '` + s.pids + `'
	exec '` + sleep + `' 600 ;;
"agent prompt")
	echo "$@" >> '` + s.prompts + `'
	echo '{"id":"cli:agent:prompt","result":{"type":"ok"}}' ;;
"agent list")
	'` + cat + `' '` + listed + `' ;;
*) exit 1 ;;
esac
`
	if err := os.WriteFile(s.herdr, []byte(body), 0o755); err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() {
		// A killed wait leaves its children, by design.
		for pid := range s.recorded() {
			s.seen = append(s.seen, pid)
		}
		for _, pid := range s.seen {
			if s.sleeps(pid) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	return s
}

// recorded are the processes that wait for an agent, with its name.
func (s *scripted) recorded() map[int]string {
	content, _ := os.ReadFile(s.pids)
	out := map[int]string{}
	for _, line := range strings.SplitAfter(string(content), "\n") {
		var pid int
		var name string
		if _, err := fmt.Sscanf(line, "%d %s\n", &pid, &name); err == nil && strings.HasSuffix(line, "\n") {
			out[pid] = name
		}
	}
	return out
}

func (s *scripted) sleeps(pid int) bool {
	out, err := exec.Command(s.ps, "-o", "comm=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && filepath.Base(strings.TrimSpace(string(out))) == "sleep"
}

// waitingOn is the positive control before every oracle of the end of a
// process: one process for each agent, and each of them runs sleep.
func (s *scripted) waitingOn() map[int]string {
	s.f.t.Helper()
	var got map[int]string
	until(s.f.t, "one sleeping child for each watched agent", func() bool {
		got = s.recorded()
		names := map[string]bool{}
		for pid, name := range got {
			if !s.sleeps(pid) {
				return false
			}
			names[name] = true
		}
		return len(got) == 4 && len(names) == 4
	})
	for pid := range got {
		s.seen = append(s.seen, pid)
	}
	return got
}

// ended expects every process to be gone, and forgets them.
func (s *scripted) ended(pids map[int]string) {
	s.f.t.Helper()
	for pid, name := range pids {
		if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
			s.f.t.Errorf("the child %d for %s lives on: %v", pid, name, err)
		}
	}
	if err := os.Remove(s.pids); err != nil {
		s.f.t.Fatal(err)
	}
}

// command is a call of the built binary from a pane, with an environment built
// whole.
func (s *scripted) command(pane string, args ...string) *exec.Cmd {
	cmd := exec.Command(s.binary, args...)
	cmd.Dir = s.f.dir
	cmd.Env = []string{"PATH=" + s.path, "HERDR_PANE_ID=" + pane, "HOME=" + s.f.dir}
	return cmd
}

// process is a started command and its end.
type process struct {
	t              *testing.T
	cmd            *exec.Cmd
	stdout, stderr bytes.Buffer
	done           chan error
}

func (s *scripted) start(cmd *exec.Cmd) *process {
	s.f.t.Helper()
	p := &process{t: s.f.t, cmd: cmd, done: make(chan error, 1)}
	if cmd.Stdout == nil {
		cmd.Stdout = &p.stdout
	}
	cmd.Stderr = &p.stderr
	if err := cmd.Start(); err != nil {
		s.f.t.Fatal(err)
	}
	go func() { p.done <- cmd.Wait() }()
	s.f.t.Cleanup(func() { _ = cmd.Process.Kill() })
	return p
}

// status is the exit status of a process, -1 after a signal.
func (p *process) status() int {
	p.t.Helper()
	select {
	case <-p.done:
	case <-time.After(5 * time.Second): // clock-bound
		p.t.Fatalf("the process did not end: %q %q", p.stdout.String(), p.stderr.String())
	}
	return p.cmd.ProcessState.ExitCode()
}

// binaryWait starts the orchestrator's wait of the built binary and returns once
// it waits on every agent.
func (s *scripted) binaryWait() (*process, map[int]string) {
	s.f.t.Helper()
	p := s.start(s.command(pOrch, "wait"))
	return p, s.waitingOn()
}

// processes is a fixture with the built binary and the script.
func processes(t *testing.T, f *fixture) *scripted {
	t.Helper()
	s := newScripted(f)
	build(t, s.binary)
	return s
}

func TestWait_R6_AC1_HerdrChildren(t *testing.T) {
	f := waiting(t)
	s := newScripted(f)
	f.herdrPath = s.herdr

	t.Run("for an event", func(t *testing.T) {
		s.f.t = t
		w := f.start(pOrch)
		pids := s.waitingOn()
		f.done()
		w.clock.Advance(tick)
		if r := w.result(); r.code != 0 || !strings.Contains(r.stdout, doneLine) {
			t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
		}
		s.ended(pids)
	})
	t.Run("at the limit", func(t *testing.T) {
		s.f.t = t
		w := f.start(pOrch, "--limit", "60")
		pids := s.waitingOn()
		w.advance(time.Minute) // clock-bound
		if r := w.result(); r.code != 0 || !strings.HasPrefix(r.stdout, "nothing new after 60 s\n") {
			t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
		}
		s.ended(pids)
	})
	t.Run("by a refusal", func(t *testing.T) {
		s.f.t = t
		w := f.start(pOrch)
		pids := s.waitingOn()
		f.appendRaw("not an event\n")
		w.clock.Advance(tick)
		if r := w.result(); r.code != 1 {
			t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
		}
		s.ended(pids)
	})
}

func TestWait_R6_AC1_Sigterm(t *testing.T) {
	s := processes(t, waiting(t))
	p, pids := s.binaryWait()
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if code := p.status(); code != 143 {
		t.Fatalf("%d %q", code, p.stderr.String())
	}
	s.ended(pids)
}

func TestWait_R6_AC4_Binary(t *testing.T) {
	s := processes(t, waiting(t))
	for _, c := range []struct {
		signal syscall.Signal
		code   int
	}{{syscall.SIGTERM, 143}, {syscall.SIGINT, 130}} {
		p, pids := s.binaryWait()
		if err := p.cmd.Process.Signal(c.signal); err != nil {
			t.Fatal(err)
		}
		if code := p.status(); code != c.code {
			t.Fatalf("%v: %d %q, want %d", c.signal, code, p.stderr.String(), c.code)
		}
		s.ended(pids)
	}
}

// kill ends a process as nothing can catch.
func kill(p *process) {
	p.t.Helper()
	if err := p.cmd.Process.Kill(); err != nil {
		p.t.Fatal(err)
	}
	p.status()
}

func TestWait_R7_AC2_Sigkill(t *testing.T) {
	f := waiting(t)
	s := processes(t, f)
	p, _ := s.binaryWait()
	// The positive control: its mark is held now.
	f.refused(pOrch, []string{"wait"}, strconv.Itoa(p.cmd.Process.Pid), "kill ")
	kill(p)
	w := f.start(pOrch)
	w.goesOn()
	w.signals <- syscall.SIGTERM
	w.result().want(t, 143, "", "")
}

func TestWait_R7_AC4_AfterKill(t *testing.T) {
	f := asking(t)
	s := processes(t, f)
	p, _ := s.binaryWait()
	kill(p)
	f.ok(noPane, answerThree...).want(t, 0, "", "")
	if n := promptsTo(f, orch); n != 1 {
		t.Fatalf("%d prompts after the kill", n)
	}
}

// hasOpen returns once a process has a file open, on a system that lists the
// open files of a process under /proc, and at once on any other. It only makes
// the kill below likely to find the wait in its lock: that a wait marks itself
// under the lock is proven in process.
func hasOpen(t *testing.T, pid int, file string) {
	t.Helper()
	folder := fmt.Sprintf("/proc/%d/fd", pid)
	if _, err := os.Stat(folder); err != nil {
		return
	}
	real, err := filepath.EvalSymlinks(file)
	if err != nil {
		t.Fatal(err)
	}
	until(t, "the process to open "+file, func() bool {
		entries, _ := os.ReadDir(folder)
		for _, e := range entries {
			if target, err := os.Readlink(filepath.Join(folder, e.Name())); err == nil && target == real {
				return true
			}
		}
		return false
	})
}

func TestWait_R7_AC7_KilledBeforeRelease(t *testing.T) {
	f := asking(t)
	s := processes(t, f)
	release := hold(t, f.lockFile(orch))
	p := s.start(s.command(pOrch, "wait"))
	hasOpen(t, p.cmd.Process.Pid, f.lockFile(orch))
	kill(p)
	release()
	f.ok(noPane, answerThree...).want(t, 0, "", "")
	if n := promptsTo(f, orch); n != 1 {
		t.Fatalf("%d prompts", n)
	}
	f.showsNothing(pOrch)
}

func TestWait_R3_AC7_Background(t *testing.T) {
	f := waiting(t)
	s := processes(t, f)
	f.done()
	f.putAt(fixtureNow, "assistant", "decision", "", map[string]any{"decision": "d", "by": "operator"}, "")

	file, err := os.Create(f.at("out"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	// Only a shell can start a program with no standard input at all.
	closed := s.command(pOrch)
	closed.Path = s.sh
	closed.Args = []string{s.sh, "-c", `exec "$0" wait <&-`, s.binary}
	closed.Stdout = file
	first := s.start(closed)
	if code := first.status(); code != 0 {
		t.Fatalf("no standard input: %d %q", code, first.stderr.String())
	}
	toFile := f.bytesOf(f.at("out"))

	if err := os.Remove(f.cursorFile(orch)); err != nil {
		t.Fatal(err)
	}
	open := s.command(pOrch, "wait")
	stdin, err := open.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	second := s.start(open)
	if code := second.status(); code != 0 {
		t.Fatalf("an open pipe: %d %q", code, second.stderr.String())
	}
	if got := second.stdout.String(); got != toFile || !strings.Contains(got, "step.done") || !strings.Contains(got, "decision") {
		t.Fatalf("to a file %q\nto a pipe %q", toFile, got)
	}
}

func TestWait_EndToEnd_Orchestrator(t *testing.T) {
	f := asking(t)
	s := processes(t, f)

	out, err := os.Create(f.at("out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	background := s.command(pOrch)
	background.Path = s.sh
	background.Args = []string{s.sh, "-c", `exec "$0" wait <&-`, s.binary}
	background.Stdout = out
	w := s.start(background)
	pids := s.waitingOn()

	answer := s.start(s.command(noPane, answerThree...))
	if code := answer.status(); code != 0 {
		t.Fatalf("answer: %d %q", code, answer.stderr.String())
	}
	if code := w.status(); code != 0 {
		t.Fatalf("wait: %d %q", code, w.stderr.String())
	}
	if got := f.bytesOf(f.at("out")); !strings.Contains(got, " assistant question.answered - question 3 by assistant\n    yes\n") {
		t.Fatalf("the wait printed %q", got)
	}
	if got := f.bytesOf(s.prompts); got != "(no file)" {
		t.Fatalf("a prompt to a waiting agent: %q", got)
	}
	s.ended(pids)

	inbox := s.start(s.command(pOrch, "inbox"))
	if code := inbox.status(); code != 0 || !strings.HasPrefix(inbox.stdout.String(), "nothing new") {
		t.Fatalf("inbox: %d %q %q", code, inbox.stdout.String(), inbox.stderr.String())
	}
}

func TestWait_Help_WaitAndInbox(t *testing.T) {
	f := newFixture(t)
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester", "assistant"} {
		names, _, example := listed(t, f, role)
		for _, name := range []string{"inbox", "wait"} {
			if !contains(names, name) || !strings.HasPrefix(example[name], "factory "+name) {
				t.Errorf("help %s: no %s with an example: %v", role, name, names)
			}
		}
	}
}

func TestWait_R6_AC3_NoAnswerInTime(t *testing.T) {
	f := waiting(t)
	f.herdr.Hang("wf-spec")
	f.clock = clocktest.New(fixtureNow)
	w := f.launch(pOrch, "wait")
	until(t, "the limit of the first reading", func() bool {
		return f.clock.Count(10*time.Second) == 1 // clock-bound
	})
	w.goesOn()
	f.done()
	f.clock.Advance(10 * time.Second) // clock-bound
	r := w.result()
	if r.code != 0 || !strings.Contains(r.stdout, doneLine) || !strings.Contains(r.stdout, " wf-spec=not asked ") {
		t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
	}
}

func TestWait_R1_AC5_TakenAtThePrint(t *testing.T) {
	f := waiting(t)
	reached := make(chan string, 4)
	f.lockHooks = LockHooks{BeforeLock: func(a string) { reached <- a }}
	w := f.start(pOrch, "--limit", "60")
	release := hold(t, f.lockFile(orch))
	f.done()
	before := f.clock.Count(tick)
	f.clock.Advance(tick)
	select {
	case <-reached:
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("the wait did not go to print the event")
	}
	// Another reader of the same actor takes the event first.
	f.setCursor(orch, strconv.FormatInt(f.seq(), 10)+"\n")
	release()
	w.ticked(before)
	w.goesOn()
	w.advance(time.Minute - tick) // clock-bound
	w.result().want(t, 0, "nothing new after 60 s\n"+allWorking, "")
}

func TestWait_R4_AC14_NoFirstAnswer(t *testing.T) {
	f := held(t)
	f.herdr.Set("wf-spec", "done", 300, pSpec)
	first := f.start(pOrch)
	first.advance(3 * time.Minute) // clock-bound
	first.signals <- syscall.SIGTERM
	first.result()

	// It worked and stopped again between the two waits, and the second one has
	// no first reading of it: only the call that waits for a change answers.
	f.herdr.Set("wf-spec", "idle", 305, pSpec)
	f.herdr.Hang("wf-spec")
	f.clock = clocktest.New(clockTime(20, 53))
	w := f.launch(pOrch, "wait")
	until(t, "the limit of the first reading", func() bool {
		return f.clock.Count(10*time.Second) == 1 // clock-bound
	})
	f.clock.Advance(10 * time.Second) // clock-bound
	w.ticked(0)
	f.listening("wf-spec")
	reportsAt(w, clockTime(21, 13).Add(10*time.Second), stalled) // clock-bound
}
