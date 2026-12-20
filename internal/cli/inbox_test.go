package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

// putAt appends an event with a time of the test's choice.
func (f *fixture) putAt(at time.Time, actor, typ, item string, data map[string]any, text string) board.Event {
	f.t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		f.t.Fatal(err)
	}
	e := board.Event{Actor: actor, Type: typ, Data: raw, Text: text}
	if item != "" {
		e.Item = &item
	}
	log, err := eventlog.Open(f.dir, func() time.Time { return at }, "0.4.0")
	if err != nil {
		f.t.Fatal(err)
	}
	written, err := log.Append(e, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return written
}

// note appends an event that is for nobody.
func (f *fixture) note() board.Event {
	f.t.Helper()
	return f.put("wf-spec", "note", "", map[string]any{}, "")
}

// done appends a step.done of A by wf-spec, assigning it first, and returns the
// step.done, which is an event for the orchestrator.
func (f *fixture) done() board.Event {
	f.t.Helper()
	f.assigned("A", "wf-spec", "design", "")
	return f.put("wf-spec", "step.done", "A", map[string]any{"step": "design"}, "")
}

// nine is a log of 9 events of which 4 and 7 are for the orchestrator.
func nine(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.zone = time.UTC
	f.addItem("A", "event-log", "event-log", "walden-factory") // 1 log.opened, 2 item.added
	f.done()                                                   // 3 assigned, 4 done
	f.note()
	f.done() // 6 assigned, 7 done
	f.note()
	f.note()
	if f.seq() != 9 {
		t.Fatalf("the log has %d events", f.seq())
	}
	return f
}

const orch = "wf-orchestrator"

func (f *fixture) cursorFile(actor string) string { return f.at("state", "cursors", actor) }

func (f *fixture) bytesOf(path string) string {
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "(no file)"
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return string(content)
}

func (f *fixture) setCursor(actor, content string) { f.write(f.cursorFile(actor), content) }

const (
	line4 = "#4 12:00 wf-spec step.done A design\n"
	line7 = "#7 12:00 wf-spec step.done A design\n"
)

func TestWait_R1_AC1_Inbox(t *testing.T) {
	f := nine(t)
	r := f.run(pOrch, "inbox")
	r.want(t, 0, "events #1..#9\n"+line4+line7+"factory show A\n", "")
	if got := f.bytesOf(f.cursorFile(orch)); got != "9\n" {
		t.Errorf("the cursor holds %q", got)
	}
}

func TestWait_R1_AC2_CursorsFolder(t *testing.T) {
	f := nine(t)
	if _, err := os.Stat(f.at("state", "cursors")); !os.IsNotExist(err) {
		t.Fatalf("state/cursors is there before: %v", err)
	}
	f.ok(pOrch, "inbox")
	if got := f.bytesOf(f.cursorFile(orch)); got != "9\n" {
		t.Errorf("the cursor holds %q", got)
	}
}

func TestWait_R1_AC3_ThreeInboxes(t *testing.T) {
	f := nine(t)
	if r := f.ok(pOrch, "inbox"); !strings.Contains(r.stdout, line4+line7) {
		t.Errorf("first: %q", r.stdout)
	}
	f.ok(pOrch, "inbox").want(t, 0, "nothing new\n", "")
	f.done() // 10, 11
	f.ok(pOrch, "inbox").want(t, 0, "events #10..#11\n#11 12:00 wf-spec step.done A design\nfactory show A\n", "")
}

func TestWait_R1_AC6_BadCursor(t *testing.T) {
	f := nine(t)
	f.done()
	f.note() // the last seq is 12
	for _, content := range []string{"abc", "40\n"} {
		f.setCursor(orch, content)
		r := f.refused(pOrch, args("inbox"), "state/cursors/wf-orchestrator", "12")
		if r.stdout != "" {
			t.Errorf("%q: stdout %q", content, r.stdout)
		}
		if got := f.bytesOf(f.cursorFile(orch)); got != content {
			t.Errorf("the cursor file changed to %q", got)
		}
	}
}

func TestWait_R1_AC9_RangeLine(t *testing.T) {
	f := nine(t)
	f.setCursor(orch, "3\n")
	r := f.ok(pOrch, "inbox")
	if first, _, _ := strings.Cut(r.stdout, "\n"); first != "events #4..#9" {
		t.Errorf("the first line is %q", first)
	}
}

// everyType appends one event of every type, by several actors, and returns the
// seq of each by a name.
func everyType(t *testing.T, f *fixture) map[string]int64 {
	t.Helper()
	seq := map[string]int64{}
	put := func(name, actor, typ, item string, data map[string]any) {
		t.Helper()
		var ref []int64
		switch typ {
		case "approval":
			ref = []int64{seq["review.round"]}
		case "item.dropped":
			ref = []int64{seq["decision"]}
		}
		seq[name] = f.put(actor, typ, item, data, "", ref...).Seq
	}
	hash, tree := strings.Repeat("a", 40), strings.Repeat("b", 40)
	commits := map[string]any{"walden-factory": hash}
	f.addItem("A", "event-log", "event-log", "walden-factory")
	f.addItem("B", "factory-commands", "factory-commands", "walden-factory")
	put("assigned.spec", orch, "item.assigned", "A", map[string]any{"to": "wf-spec", "step": "design"})
	put("assigned.orchestrator", "assistant", "item.assigned", "B", map[string]any{"to": orch, "step": "preparation"})
	put("step.blocked", "wf-spec", "step.blocked", "A", map[string]any{"step": "design", "reason": "x"})
	put("step.paused", "wf-spec", "step.paused", "A", map[string]any{"step": "design"})
	put("step.done", "wf-spec", "step.done", "A", map[string]any{"step": "design"})
	put("note", "wf-spec", "note", "A", map[string]any{})
	put("assigned.reviewer", orch, "item.assigned", "A", map[string]any{"to": "wf-reviewer", "step": "round0", "on": "design"})
	put("review.round", "wf-reviewer", "review.round", "A", map[string]any{"round": 0, "on": "design", "commits": commits,
		"findings": []any{
			map[string]any{"severity": "minor", "owner": "wf-spec", "place": "x", "title": "one", "detail": "d"},
			map[string]any{"severity": "minor", "owner": "wf-spec", "place": "x", "title": "two", "detail": "d"}}})
	put("finding.closed", "wf-reviewer", "finding.closed", "A", map[string]any{"finding": "0.1"})
	put("finding.left", orch, "finding.left", "A", map[string]any{"finding": "0.2", "reason": "x"})
	put("question.asked", orch, "question.asked", "A", map[string]any{"audience": "operator", "blocking": true, "question": "q?"})
	put("question.asked.spec", "wf-spec", "question.asked", "", map[string]any{"audience": "assistant", "blocking": false, "question": "p?"})
	put("answered.1", "assistant", "question.answered", "", map[string]any{"number": 1, "answer": "yes", "by": "operator"})
	put("answered.2", "assistant", "question.answered", "", map[string]any{"number": 2, "answer": "no", "by": "assistant"})
	put("decision", "assistant", "decision", "", map[string]any{"decision": "d", "by": "operator"})
	put("approval", "assistant", "approval", "A", map[string]any{"feature": "event-log", "phase": "design", "commits": commits, "walden": "approved"})
	put("merge.requested", orch, "merge.requested", "A", map[string]any{"repo": "walden-factory", "branch": "event-log", "commit": hash, "against": hash, "tree": tree})
	put("merge.done", "assistant", "merge.done", "A", map[string]any{"repo": "walden-factory", "commit": hash, "tree": tree, "as_predicted": true})
	put("lock.run", orch, "lock.run", "", map[string]any{"resource": "r", "waited_ms": 1, "held_ms": 1, "exit": 0})
	put("lock.incident", orch, "lock.incident", "", map[string]any{"resource": "r", "incident": "x"})
	for _, typ := range []string{"delivery.preflight", "delivery.pushed", "delivery.opened", "delivery.ci", "delivery.merged"} {
		put(typ, "assistant", typ, "", map[string]any{"head": hash})
	}
	put("agent.started", "assistant", "agent.started", "", map[string]any{"name": "wf-x", "role": "spec", "cli": "claude", "model": "m", "pane": "p"})
	put("agent.stopped", "assistant", "agent.stopped", "", map[string]any{"name": "wf-x"})
	put("signal", "wf-reviewer", "signal", "A", map[string]any{"fact": "f", "source": "s"})
	put("item.dropped", orch, "item.dropped", "B", map[string]any{})
	put("round.hold", "assistant", "round.hold", "", map[string]any{})
	put("round.resume", "assistant", "round.resume", "", map[string]any{})
	put("round.closed", "assistant", "round.closed", "", map[string]any{})
	return seq
}

// printed are the seq values of the lines of events of an output.
func printed(output string) []int64 {
	var seqs []int64
	for _, line := range strings.Split(output, "\n") {
		if rest, found := strings.CutPrefix(line, "#"); found {
			n, _, _ := strings.Cut(rest, " ")
			if seq, err := strconv.ParseInt(n, 10, 64); err == nil {
				seqs = append(seqs, seq)
			}
		}
	}
	return seqs
}

func TestWait_R2_AC1_Inbox(t *testing.T) {
	f := newFixture(t)
	f.zone = time.UTC
	seq := everyType(t, f)
	for _, c := range []struct {
		pane string
		want []string
	}{
		{pOrch, []string{"assigned.orchestrator", "step.blocked", "step.paused", "step.done", "review.round",
			"answered.1", "answered.2", "decision", "approval", "merge.done", "round.hold", "round.resume", "round.closed"}},
		{pSpec, []string{"assigned.spec", "answered.2"}},
		{pRev, []string{"assigned.reviewer"}},
		{noPane, []string{"question.asked", "question.asked.spec", "merge.requested"}},
	} {
		var want []int64
		for _, name := range c.want {
			if seq[name] == 0 {
				t.Fatalf("no event %s", name)
			}
			want = append(want, seq[name])
		}
		r := f.ok(c.pane, "inbox")
		if got := printed(r.stdout); !equal(got, want) {
			t.Errorf("pane %q gets %v, want %v\n%s", c.pane, got, want, r.stdout)
		}
	}
}

func TestWait_R2_AC1_InboxVerify(t *testing.T) {
	f := newFixture(t)
	f.zone = time.UTC
	hash, tree := strings.Repeat("a", 40), strings.Repeat("b", 40)
	f.addItem("A", "event-log", "event-log", "walden-factory")
	f.assigned("", "wf-implementer", "integration", "")
	intDone := f.put("wf-implementer", "step.done", "", map[string]any{"step": "integration"}, "").Seq
	f.assigned("", "wf-tester", "test", "")
	testDone := f.put("wf-tester", "step.done", "", map[string]any{"step": "test"}, "").Seq
	f.assigned("", "wf-implementer", "verify", "")
	verifyBlocked := f.put("wf-implementer", "step.blocked", "", map[string]any{"step": "verify", "reason": "lock dirty"}, "").Seq
	verifyPaused := f.put("wf-implementer", "step.paused", "", map[string]any{"step": "verify"}, "").Seq
	verifyDone := f.put("wf-implementer", "step.done", "", map[string]any{"step": "verify"}, "").Seq
	qAsked := f.put(orch, "question.asked", "A", map[string]any{"audience": "operator", "blocking": true, "question": "q?"}, "").Seq
	mergeReq := f.put(orch, "merge.requested", "A", map[string]any{
		"repo": "walden-factory", "branch": "event-log", "commit": hash, "against": hash, "tree": tree,
	}, "").Seq

	for _, c := range []struct {
		pane string
		want []int64
	}{
		{pOrch, []int64{intDone, testDone, verifyBlocked, verifyPaused, verifyDone}},
		{noPane, []int64{verifyDone, qAsked, mergeReq}},
		{pSpec, nil},
		{pRev, nil},
	} {
		r := f.ok(c.pane, "inbox")
		if got := printed(r.stdout); !equal(got, c.want) {
			t.Errorf("pane %q gets %v, want %v\n%s", c.pane, got, c.want, r.stdout)
		}
	}
}

func equal(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestWait_R8_AC1_Inbox(t *testing.T) {
	f := newFixture(t)
	f.zone = time.UTC
	f.addItem("A", "event-log", "event-log", "walden-factory")
	f.addItem("B", "factory-commands", "factory-commands", "walden-factory")
	f.assigned("A", "wf-spec", "design", "")
	f.assigned("B", "wf-spec", "requirements", "")
	f.put("assistant", "item.assigned", "A", map[string]any{"to": "wf-spec", "step": "tasks"}, "")
	deadlines := 0
	f.after = func(d time.Duration) <-chan time.Time {
		deadlines++
		if d != herdrLimit || deadlines > 1 {
			t.Error("inbox armed a wait timer")
		}
		return nil
	}
	r := f.ok(pSpec, "inbox")
	if got := printed(r.stdout); !equal(got, []int64{4, 5, 6}) {
		t.Errorf("printed %v\n%s", got, r.stdout)
	}
}

func TestWait_R8_AC2_NothingNew(t *testing.T) {
	f := nine(t)
	f.ok(pOrch, "inbox")
	f.ok(pOrch, "inbox").want(t, 0, "nothing new\n", "")
	// An actor with nothing for it still moves its cursor over what it read.
	f.ok(pImpl, "inbox").want(t, 0, "nothing new\n", "")
	if got := f.bytesOf(f.cursorFile("wf-implementer")); got != "9\n" {
		t.Errorf("the cursor holds %q", got)
	}
}

func TestWait_R8_AC3_NoHerdr(t *testing.T) {
	f := nine(t)
	f.put(orch, "question.asked", "", map[string]any{"audience": "operator", "blocking": true, "question": "q?"}, "")
	f.report("wf-spec", "blocked", 410)
	f.clock = clocktest.New(fixtureNow.Add(time.Hour)) // clock-bound

	f.ok(pOrch, "inbox").want(t, 0, "events #1..#10\n"+line4+line7+"factory show A\n", "")
	if calls := f.herdr.Calls(); len(calls) != 2 || calls[1].Method != "terminal.get" || calls[1].Address != pOrch {
		t.Errorf("the orchestrator's inbox called %v", calls)
	}
	// An external assistant opens no connection at all.
	f.herdr.ResetCalls()
	f.ok(noPane, "inbox").want(t, 0,
		"events #1..#10\n#10 12:00 wf-orchestrator question.asked - question 1 for operator blocking\n    q?\n", "")
	if calls := f.herdr.Calls(); len(calls) != 0 {
		t.Errorf("the assistant's inbox called %v", calls)
	}
}

func TestWait_R8_AC4_Since(t *testing.T) {
	f := nine(t)
	f.setCursor(orch, "3\n")
	first := f.ok(pOrch, "inbox")
	if !strings.HasPrefix(first.stdout, "events #4..#9\n") {
		t.Fatalf("%q", first.stdout)
	}
	f.write(f.at("state", "cursors", orch+".watch"), `{"agents":{}}`)
	f.write(f.at("state", "cursors", orch+".prompted"), "11\n")
	f.done() // 10, 11: the second is delivered by a prompt
	age(t, f.at("state"))
	before := snapshot(t, f.at("state", "cursors"))
	r := f.ok(pOrch, "inbox", "--since", "3")
	if got := printed(r.stdout); !equal(got, []int64{4, 7, 11}) {
		t.Errorf("--since 3 printed %v\n%s", got, r.stdout)
	}
	if first, _, _ := strings.Cut(r.stdout, "\n"); first != "events #4..#11" {
		t.Errorf("the first line is %q", first)
	}
	if after := snapshot(t, f.at("state", "cursors")); after != before {
		t.Errorf("state/cursors changed:\n%s\nwas:\n%s", after, before)
	}
	f.ok(pOrch, "inbox", "--since", "11").want(t, 0, "nothing new\n", "")
	for _, since := range []string{"-1", "x", ""} {
		f.wrong(pOrch, []string{"inbox", "--since", since}, "--since", "usage: factory inbox")
	}
}

func TestWait_R9_AC1_Inbox(t *testing.T) {
	f := newFixture(t)
	f.zone = time.FixedZone("test", 3600)
	f.addItem("A", "event-log", "event-log", "walden-factory") // 1, 2
	for f.seq() < 12 {
		f.note()
	}
	f.assigned("A", "wf-spec", "design", "") // 13
	f.putAt(time.Date(2026, 12, 7, 19, 41, 5, 0, time.UTC), "wf-spec", "step.done", "A", map[string]any{"step": "design",
		"commits": map[string]any{"walden-factory": "66fed9d0123456789012345678901234567890ab"}}, "")
	f.ok(pOrch, "inbox").want(t, 0,
		"events #1..#14\n#14 20:41 wf-spec step.done A design walden-factory=66fed9d\nfactory show A\n", "")
}

func TestWait_R9_AC3_ShowLine(t *testing.T) {
	f := newFixture(t)
	f.zone = time.UTC
	f.addItem("A", "event-log", "event-log", "walden-factory")
	f.addItem("B", "factory-commands", "factory-commands", "walden-factory")
	for _, item := range []string{"B", "A", "B"} {
		f.assigned(item, "wf-spec", "design", "")
		f.put("wf-spec", "step.done", item, map[string]any{"step": "design"}, "")
	}
	f.put(orch, "item.assigned", "", map[string]any{"to": "wf-tester", "step": "test"}, "")
	f.put("wf-tester", "step.done", "", map[string]any{"step": "test"}, "")
	f.put("assistant", "decision", "", map[string]any{"decision": "d", "by": "operator"}, "")
	r := f.ok(pOrch, "inbox")
	if !strings.HasSuffix(r.stdout, "    d\nfactory show B; factory show A; factory show --step test\n") {
		t.Errorf("%q", r.stdout)
	}
}

func TestWait_R9_AC3_ShowLineVerify(t *testing.T) {
	f := newFixture(t)
	f.zone = time.UTC
	f.addItem("A", "event-log", "event-log", "walden-factory")
	f.addItem("B", "factory-commands", "factory-commands", "walden-factory")
	for _, item := range []string{"B", "A", "B"} {
		f.assigned(item, "wf-spec", "design", "")
		f.put("wf-spec", "step.done", item, map[string]any{"step": "design"}, "")
	}
	f.put(orch, "item.assigned", "", map[string]any{"to": "wf-tester", "step": "test"}, "")
	f.put("wf-tester", "step.done", "", map[string]any{"step": "test"}, "")
	f.put(orch, "item.assigned", "", map[string]any{"to": "wf-implementer", "step": "verify"}, "")
	f.put("wf-implementer", "step.done", "", map[string]any{"step": "verify"}, "")
	f.put("assistant", "decision", "", map[string]any{"decision": "d", "by": "operator"}, "")
	r := f.ok(pOrch, "inbox")
	want := "    d\nfactory show B; factory show A; factory show --step test; factory show --step verify\n"
	if !strings.HasSuffix(r.stdout, want) {
		t.Errorf("got %q, want suffix %q", r.stdout, want)
	}
}

// zoneOffset is the offset of a zone at a time, in seconds.
func zoneOffset(at time.Time, zone *time.Location) int {
	_, offset := at.In(zone).Zone()
	return offset
}

// atForZone makes this test binary, started again with a TZ, say the offset of
// its time.Local and do nothing else.
const atForZone = "WAIT_ZONE_AT"

func TestWait_R9_AC1_MachineZone(t *testing.T) {
	at := time.Date(2026, 12, 7, 19, 41, 5, 0, time.UTC)
	if os.Getenv(atForZone) != "" {
		fmt.Printf("offset=%d\n", zoneOffset(at, time.Local))
		return
	}
	machine := view.MachineZone()
	var tz string
	for _, name := range []string{"Asia/Tokyo", "America/New_York"} {
		zone, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		if zoneOffset(at, zone) != zoneOffset(at, machine) {
			tz = name
			break
		}
	}

	// The positive control: a process started with that TZ has a time.Local at
	// another offset, so a command on time.Local would print another hour.
	child := exec.Command(os.Args[0], "-test.run=^TestWait_R9_AC1_MachineZone$")
	child.Env = append(os.Environ(), "TZ="+tz, atForZone+"=1")
	out, err := child.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var offset int
	if _, err := fmt.Sscanf(string(out), "offset=%d", &offset); err != nil || offset == zoneOffset(at, machine) {
		t.Fatalf("positive control with TZ=%q: %q, the machine is at %d", tz, out, zoneOffset(at, machine))
	}

	f := newFixture(t)
	f.addItem("A", "event-log", "event-log", "walden-factory")
	f.assigned("A", "wf-spec", "design", "")
	f.putAt(at, "wf-spec", "step.done", "A", map[string]any{"step": "design"}, "")
	s := processes(t, f)
	want := " " + at.In(machine).Format("15:04") + " wf-spec step.done A design\n"
	// A wait and then an inbox, each with the event new for it.
	for _, name := range []string{"wait", "inbox"} {
		cmd := s.command(pOrch, name)
		cmd.Env = append(cmd.Env, "TZ="+tz)
		p := s.start(cmd)
		if code := p.status(); code != 0 {
			t.Fatalf("%s: %d %q", name, code, p.stderr.String())
		}
		if got := p.stdout.String(); !strings.Contains(got, want) {
			t.Fatalf("%s with TZ=%s: %q, want a line with %q", name, tz, got, want)
		}
		if err := os.Remove(f.cursorFile(orch)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWait_R9_AC1_ReviewRound(t *testing.T) {
	f := newFixture(t)
	f.zone = time.UTC
	dir := f.itemA()
	f.assigned("A", "wf-reviewer", "review", "code")
	content := round(1, f.head(dir), finding("major", "One"))
	content["on"] = "code"
	closing := lastLine(f.ok(pRev, submit(f.roundFile(content), "A")...).stdout)
	if !strings.HasPrefix(closing, "DONE A review @ walden-factory=") {
		t.Fatalf("the closing line that submit printed: %q", closing)
	}
	want := " wf-reviewer review.round A " + closing + "\n"
	if got := f.ok(pOrch, "inbox").stdout; !strings.Contains(got, want) {
		t.Fatalf("inbox: %q, want a line with %q", got, want)
	}
	// The same event, new again, for a wait, which no agent gives a report.
	for name := range paneOf {
		f.report(name, "working", 100)
	}
	if err := os.Remove(f.cursorFile(orch)); err != nil {
		t.Fatal(err)
	}
	if r := f.launch(pOrch, "wait").result(); r.code != 0 || !strings.Contains(r.stdout, want) {
		t.Fatalf("wait: %d %q %q, want a line with %q", r.code, r.stdout, r.stderr, want)
	}
}
