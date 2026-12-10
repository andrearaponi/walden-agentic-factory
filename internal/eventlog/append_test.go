package eventlog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

func TestEventLog_R1_AC1_OneEventPerLine(t *testing.T) {
	dir := factory(t)
	l := open(t, dir, clockAt(noon))
	for _, text := range []string{"one", "two\nlines", "three"} {
		appended(t, l, aNote(text))
	}
	got := lines(t, dir)
	if len(got) != 4 {
		t.Fatalf("%d lines: %q", len(got), got)
	}
	for _, line := range got {
		var object map[string]any
		if err := json.Unmarshal([]byte(line), &object); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
	}
}

// keysOf reads the keys of one JSON object in the order they are written.
func keysOf(t *testing.T, line string) []string {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(line))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key.(string))
	}
	return keys
}

func TestEventLog_R1_AC2_EightKeysInOrder(t *testing.T) {
	dir := factory(t)
	l := open(t, dir, clockAt(noon))
	appended(t, l, anItem("A"))
	appended(t, l, caller("item.assigned", "A", `{"to":"wf-spec","step":"design"}`))
	appended(t, l, aNote("n"))
	want := []string{"seq", "at", "actor", "type", "item", "ref", "data", "text"}
	for _, line := range lines(t, dir) {
		if got := keysOf(t, line); !reflect.DeepEqual(got, want) {
			t.Errorf("keys %q of %s", got, line)
		}
	}
	for name, change := range map[string][2]string{
		"a ninth key":   {`"text":"n"`, `"text":"n","more":1`},
		"a missing key": {`"ref":null,"data":{},"text":"n"`, `"data":{},"text":"n"`},
	} {
		content := logBytes(t, dir)
		write(t, logPath(dir), strings.Replace(content, change[0], change[1], 1))
		if report := Verify(dir); len(report.Problems) != 1 || report.Problems[0].Line != 4 {
			t.Errorf("%s: problems %v", name, report.Problems)
		}
		write(t, logPath(dir), content)
	}
}

func TestEventLog_R1_AC3_SeqCountsFromOne(t *testing.T) {
	dir := factory(t)
	for i := 0; i < 50; i++ {
		appended(t, open(t, dir, clockAt(noon)), aNote("n"))
	}
	got := lines(t, dir)
	if len(got) != 51 {
		t.Fatalf("%d lines", len(got))
	}
	for i, line := range got {
		if seq := decode(t, line).Seq; seq != int64(i+1) {
			t.Fatalf("line %d has seq %d", i+1, seq)
		}
	}
}

func TestEventLog_R1_AC4_TimeInUTCWithMilliseconds(t *testing.T) {
	dir := factory(t)
	zone := time.FixedZone("UTC+1", 1*60*60)
	l := open(t, dir, clockAt(time.Date(2026, 12, 7, 9, 3, 41, 207_999_000, zone)))
	out := appended(t, l, aNote("n"))
	const want = "2026-12-07T08:03:41.207Z"
	if out.At != want || decode(t, lines(t, dir)[1]).At != want {
		t.Fatalf("returned %q, written %q, want %q", out.At, decode(t, lines(t, dir)[1]).At, want)
	}
}

func TestEventLog_R1_AC5_TimeNeverGoesBack(t *testing.T) {
	dir := factory(t)
	times := []time.Time{noon, time.Date(2026, 12, 7, 11, 59, 0, 0, time.UTC)}
	l := open(t, dir, func() time.Time {
		now := times[0]
		times = times[1:]
		return now
	})
	first, second := appended(t, l, aNote("one")), appended(t, l, aNote("two"))
	got := lines(t, dir)
	if first.At != "2026-12-07T12:00:00.000Z" || second.At != first.At || decode(t, got[2]).At != first.At {
		t.Fatalf("first %q, second %q", first.At, second.At)
	}
}

func TestEventLog_R1_AC6_NothingGivenIsWrittenEmpty(t *testing.T) {
	dir := factory(t)
	appended(t, open(t, dir, clockAt(noon)), board.Event{Actor: "wf-test", Type: "note"})
	const want = `{"seq":2,"at":"2026-12-07T12:00:00.000Z","actor":"wf-test","type":"note","item":null,"ref":null,"data":{},"text":""}`
	if got := lines(t, dir)[1]; got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// skillVersion reads metadata.version from SKILL.md with a reader of its own.
func skillVersion(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile("../../SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	_, metadata, _ := strings.Cut(string(content), "\nmetadata:\n")
	_, value, found := strings.Cut(metadata, "  version: \"")
	if !found {
		t.Fatal("no version in the metadata of SKILL.md")
	}
	version, _, _ := strings.Cut(value, "\"")
	return version
}

func TestEventLog_R1_AC7_TheLogOpensItself(t *testing.T) {
	dir := factory(t)
	write(t, filepath.Join(dir, "factory.env"), "ROUND=\"wf-test\"\n")
	version := skillVersion(t)
	l, err := Open(dir, clockAt(noon), version)
	if err != nil {
		t.Fatal(err)
	}
	appended(t, l, aNote("n"))
	got := lines(t, dir)
	want := `{"seq":1,"at":"2026-12-07T12:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,` +
		`"data":{"format":1,"round":"wf-test","version":"` + version + `"},"text":""}`
	if len(got) != 2 || got[0] != want || decode(t, got[1]).Seq != 2 || decode(t, got[1]).Type != "note" {
		t.Fatalf("lines %q, want first %s", got, want)
	}

	// A log of only a cut line has no line: it is opened, then repaired.
	for name, content := range map[string]string{"empty": "", "cut": strings.Repeat("~", 30)} {
		dir := factory(t)
		write(t, logPath(dir), content)
		appended(t, open(t, dir, clockAt(noon)), aNote("n"))
		var types []string
		for _, line := range lines(t, dir) {
			types = append(types, decode(t, line).Type)
		}
		want := []string{"log.opened", "note"}
		if name == "cut" {
			want = []string{"log.opened", "log.repaired", "note"}
			if data := string(decode(t, lines(t, dir)[1]).Data); data != `{"removed_bytes":30}` {
				t.Errorf("data of the repair: %s", data)
			}
		}
		if !reflect.DeepEqual(types, want) {
			t.Errorf("%s log: %q, want %q", name, types, want)
		}
	}
}

func TestEventLog_R1_AC8_CompleteLinesNeverChange(t *testing.T) {
	dir := factory(t)
	l := open(t, dir, clockAt(noon))
	requests := []board.Event{
		aNote("one"), caller("item.renamed", "", ""), anItem("A"), anItem("A"), caller("step.done", "A", `{"step":"design"}`),
		caller("log.opened", "", `{"format":1,"round":"r","version":"v"}`), aNote("two"),
		caller("log.repaired", "", `{"removed_bytes":1}`), caller("item.assigned", "A", `{"to":"wf-spec","step":"design"}`),
		caller("step.done", "A", `{"step":"design"}`), aNote(strings.Repeat("a", 65537)),
	}
	accepted := 0
	for i, request := range requests {
		if i%3 == 2 { // a writer died in the middle of a line
			write(t, logPath(dir), logBytes(t, dir)+`{"seq":`)
		}
		before := logBytes(t, dir)
		complete := before[:strings.LastIndex(before, "\n")+1]
		if _, err := l.Append(request, nil); err == nil {
			accepted++
		} else if logBytes(t, dir) != before {
			t.Fatalf("request %d was refused (%v) and the log changed", i, err)
		}
		if after := logBytes(t, dir); !strings.HasPrefix(after, complete) {
			t.Fatalf("request %d changed a complete line:\n%q\n%q", i, complete, after)
		}
	}
	if accepted != 5 {
		t.Fatalf("%d requests accepted, want 5", accepted)
	}
}

func TestEventLog_R1_AC9_TheRoundOfFactoryEnv(t *testing.T) {
	for _, c := range []struct{ env, want string }{
		{"ROUND='wf-x'\n", "wf-x"},
		{"  ROUND=\"wf-x\"  # the round\n", "wf-x"},
		{"ROUND=wf-y # c\n", "wf-y"},
		{"ROUND=\"$HOME\"\n", "$HOME"},
		{"ROUND=\"\"\n", "r7"},
		{"-", "r7"}, // no factory.env
		// The last line counts; other keys and comments do not.
		{"ROUND=a\n# ROUND=b\nMY_ROUND=c\n\tROUND=\"wf-t\"\n", "wf-t"},
		{"LOCK_DIR=x\n", "r7"},
		{"ROUND=wf-y#c\n", "wf-y"},
	} {
		dir := filepath.Join(t.TempDir(), "r7")
		for _, sub := range []string{"board", "state"} {
			if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if c.env != "-" {
			write(t, filepath.Join(dir, "factory.env"), c.env)
		}
		l := open(t, dir, clockAt(noon))
		if l.Round != c.want {
			t.Errorf("%q: round %q, want %q", c.env, l.Round, c.want)
		}
		appended(t, l, aNote("n"))
		want := `{"format":1,"round":"` + c.want + `","version":"9.9.9"}`
		if got := string(decode(t, lines(t, dir)[0]).Data); got != want {
			t.Errorf("%q: log.opened %s, want %s", c.env, got, want)
		}
	}
}

// hold takes the lock of a factory folder on a descriptor of the test, as
// another process would, and returns what releases it.
func hold(t *testing.T, dir string) (release func()) {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(dir, "state", "events.lock"), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	return func() { file.Close() }
}

func TestEventLog_R2_AC1_AnAppendWaitsForTheLock(t *testing.T) {
	dir := factory(t)
	appended(t, open(t, dir, clockAt(noon)), aNote("first"))
	before := logBytes(t, dir)
	release := hold(t, dir)

	l := open(t, dir, clockAt(noon))
	asking, got := make(chan struct{}), make(chan struct{})
	l.hooks = hooks{beforeLock: func() { close(asking) }, afterLock: func() { close(got) }}
	done := make(chan error, 1)
	go func() {
		_, err := l.Append(aNote("second"), nil)
		done <- err
	}()
	<-asking
	select {
	case <-got:
		t.Fatal("the append took a lock that was held")
	case err := <-done:
		t.Fatalf("the append returned while the lock was held: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	if logBytes(t, dir) != before {
		t.Fatal("the log grew while the lock was held")
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second): // clock-bound
		t.Fatal("the append did not end after the lock was released")
	}
	if len(lines(t, dir)) != 3 {
		t.Fatalf("lines %q", lines(t, dir))
	}
}

// recorder is a file system that notes what is done to the files.
type recorder struct {
	osFiles
	calls []string
}

type recorded struct {
	file
	name string
	r    *recorder
}

func (r *recorder) open(name string, flag int, perm os.FileMode) (file, error) {
	f, err := r.osFiles.open(name, flag, perm)
	if err != nil {
		return nil, err
	}
	return recorded{f, filepath.Base(name), r}, nil
}

func (f recorded) note(call string) { f.r.calls = append(f.r.calls, call+" "+f.name) }

func (f recorded) Write(p []byte) (int, error) { f.note("write"); return f.file.Write(p) }
func (f recorded) Truncate(n int64) error      { f.note("truncate"); return f.file.Truncate(n) }
func (f recorded) Sync() error                 { f.note("sync"); return f.file.Sync() }
func (f recorded) Close() error                { f.note("close"); return f.file.Close() }

func TestEventLog_R2_AC2_OneWriteSyncedUnderTheLock(t *testing.T) {
	dir := factory(t)
	l := open(t, dir, clockAt(noon))
	record := func(e board.Event) (board.Event, []string) {
		r := &recorder{}
		l.fs = r
		out := appended(t, l, e)
		return out, r.calls
	}
	// The first append creates the log: its folder is synced too.
	_, calls := record(aNote("one"))
	want := []string{"write events.jsonl", "sync events.jsonl", "close events.jsonl",
		"sync board", "close board", "close events.lock"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls %q, want %q", calls, want)
	}
	out, calls := record(aNote("two"))
	want = []string{"write events.jsonl", "sync events.jsonl", "close events.jsonl", "close events.lock"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls %q, want %q", calls, want)
	}
	got := lines(t, dir)
	last := decode(t, got[len(got)-1])
	if out.Seq != 3 || last.Seq != 3 || last.Text != "two" || out.Text != "two" || out.At != last.At ||
		string(out.Data) != string(last.Data) {
		t.Fatalf("returned %+v, last line %+v", out, last)
	}
}

// TestHelperAppend is the child process of R2.AC3: it appends when the test
// that started it closes its standard input.
func TestHelperAppend(t *testing.T) {
	dir := os.Getenv("EVENTLOG_APPEND_IN")
	if dir == "" {
		t.Skip("a child process of R2.AC3")
	}
	if _, err := io.ReadAll(os.Stdin); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 25; i++ {
		appended(t, open(t, dir, time.Now), aNote("from a child"))
	}
}

func TestEventLog_R2_AC3_ConcurrentProcesses(t *testing.T) {
	dir := factory(t)
	limit, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // clock-bound
	defer cancel()
	var children []*exec.Cmd
	var gates []io.Closer
	outputs := make([]strings.Builder, 8)
	for i := range outputs {
		child := exec.CommandContext(limit, os.Args[0], "-test.run=^TestHelperAppend$")
		child.Env = append(os.Environ(), "EVENTLOG_APPEND_IN="+dir)
		child.Stdout, child.Stderr = &outputs[i], &outputs[i]
		gate, err := child.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		children, gates = append(children, child), append(gates, gate)
	}
	for _, gate := range gates {
		gate.Close()
	}
	for i, child := range children {
		if err := child.Wait(); err != nil {
			t.Fatalf("child %d: %v\n%s", i, err, outputs[i].String())
		}
	}
	got := lines(t, dir)
	if len(got) != 201 {
		t.Fatalf("%d lines, want 201", len(got))
	}
	for i, line := range got {
		if seq := decode(t, line).Seq; seq != int64(i+1) {
			t.Fatalf("line %d has seq %d", i+1, seq)
		}
	}
	if report := Verify(dir); len(report.Problems) != 0 || report.Cut != 0 || report.LastSeq != 201 {
		t.Fatalf("report %+v", report)
	}
}

func TestEventLog_R2_AC4_ARefusalChangesNothing(t *testing.T) {
	dir := factory(t)
	l := open(t, dir, clockAt(noon))
	appended(t, l, anItem("A"))
	for name, tail := range map[string]string{"": "", "with a cut line": `{"seq":`} {
		content := logBytes(t, dir) + tail
		write(t, logPath(dir), content)
		for _, c := range []struct {
			request board.Event
			field   string
		}{
			{caller("step.done", "A", `{}`), "data.step"},
			{caller("step.done", "A", `{"step":"design"}`), "data.step"},
			// Only the binary writes these two (R4.AC9).
			{caller("log.opened", "", `{"format":1,"round":"r","version":"v"}`), "type"},
			{caller("log.repaired", "", `{"removed_bytes":1}`), "type"},
		} {
			out, err := l.Append(c.request, nil)
			var refusal *board.Error
			if !errors.As(err, &refusal) || refusal.Field != c.field || !strings.Contains(err.Error(), c.field) {
				t.Fatalf("%s %s: error %v, want one of %s", name, c.request.Type, err, c.field)
			}
			if out.Seq != 0 || logBytes(t, dir) != content {
				t.Fatalf("%s %s: seq %d, log %q", name, c.request.Type, out.Seq, logBytes(t, dir))
			}
		}
	}
}

// lockIsFree says whether the lock of a factory folder can be taken now.
func lockIsFree(t *testing.T, dir string) bool {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(dir, "state", "events.lock"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil && !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatal(err)
	}
	return err == nil
}

func TestEventLog_R2_AC5_TheFollowUpRunsUnderTheLock(t *testing.T) {
	dir := factory(t)
	ran := 0
	out, err := open(t, dir, clockAt(noon)).Append(anItem("A"), func(e board.Event, s *board.State) error {
		ran++
		if lockIsFree(t, dir) {
			t.Error("the lock is free during the follow-up")
		}
		if e.Seq != 2 || e.Type != "item.added" || s.LastSeq != 2 || len(s.Items) != 1 || s.Items[0].ID != "A" {
			t.Errorf("event %+v, state %+v", e, s)
		}
		if len(lines(t, dir)) != 2 {
			t.Error("the event was not written before the follow-up")
		}
		return nil
	})
	if err != nil || ran != 1 || out.Seq != 2 || !lockIsFree(t, dir) {
		t.Fatalf("error %v, ran %d, seq %d", err, ran, out.Seq)
	}
}

func TestEventLog_R2_AC6_AFailedFollowUpKeepsTheEvent(t *testing.T) {
	dir := factory(t)
	failure := errors.New("the view could not be written")
	out, err := open(t, dir, clockAt(noon)).Append(aNote("kept"), func(board.Event, *board.State) error { return failure })
	got := lines(t, dir)
	if !errors.Is(err, failure) || len(got) != 2 || decode(t, got[1]).Text != "kept" {
		t.Fatalf("error %v, lines %q", err, got)
	}
	// The event is returned with the error: it is written.
	if out.Seq != 2 || !lockIsFree(t, dir) {
		t.Fatalf("seq %d", out.Seq)
	}
}

func TestEventLog_R2_AC7_NoBoardOrState(t *testing.T) {
	for _, missing := range []string{"state", "board"} {
		dir := factory(t)
		if err := os.Remove(filepath.Join(dir, missing)); err != nil {
			t.Fatal(err)
		}
		_, err := open(t, dir, clockAt(noon)).Append(aNote("n"), nil)
		if err == nil || !strings.Contains(err.Error(), missing+"/") {
			t.Fatalf("error %v, want one that names %s/", err, missing)
		}
		if exists(logPath(dir)) || exists(filepath.Join(dir, "state", "events.lock")) || exists(filepath.Join(dir, missing)) {
			t.Fatalf("without %s/: something was created", missing)
		}
	}
}

func TestEventLog_R2_AC8_ABadLineRefusesEveryAppend(t *testing.T) {
	dir := factory(t)
	content := openedLine + "{\"seq\": 2}\n" + noteLine(3)
	write(t, logPath(dir), content)
	// The clock is not earlier than the lines written by hand.
	l := open(t, dir, clockAt(noon))
	_, err := l.Append(aNote("n"), nil)
	if err == nil {
		t.Fatal("appended to a log with a bad line")
	}
	for _, words := range []string{
		"line 2", "factory log verify", "the assistant", "note by assistant that keeps its seq",
		"line 1 is always corrected into a log.opened",
	} {
		if !strings.Contains(err.Error(), words) {
			t.Errorf("error %q does not say %q", err, words)
		}
	}
	if logBytes(t, dir) != content {
		t.Fatal("the log changed")
	}
	if _, _, err := l.Read(); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("Read: %v", err)
	}

	// What the remedy says: a note that keeps the seq, at the time of the line before.
	write(t, logPath(dir), openedLine+
		`{"seq":2,"at":"2026-12-07T08:00:00.000Z","actor":"assistant","type":"note","item":null,"ref":null,"data":{},"text":"the line held {\"seq\": 2}"}`+"\n"+
		noteLine(3))
	if report := Verify(dir); len(report.Problems) != 0 || report.Cut != 0 {
		t.Fatalf("report %+v", report)
	}
	if out := appended(t, l, aNote("n")); out.Seq != 4 {
		t.Fatalf("seq %d", out.Seq)
	}
}

func TestEventLog_R3_AC2_TheCutLineIsRemoved(t *testing.T) {
	dir := factory(t)
	four := openedLine + noteLine(2) + noteLine(3) + noteLine(4)
	cut := strings.Repeat("~", 30)
	write(t, logPath(dir), four+cut)
	appended(t, open(t, dir, clockAt(noon)), aNote("n"))
	got := logBytes(t, dir)
	if !strings.HasPrefix(got, four) || strings.Contains(got, "~") {
		t.Fatalf("log %q", got)
	}
	if report := Verify(dir); len(report.Problems) != 0 || report.Cut != 0 {
		t.Fatalf("report %+v", report)
	}
}

func TestEventLog_R3_AC3_TheRepairIsRecorded(t *testing.T) {
	dir := factory(t)
	write(t, logPath(dir), openedLine+noteLine(2)+noteLine(3)+noteLine(4)+strings.Repeat("~", 30))
	appended(t, open(t, dir, clockAt(noon)), aNote("after"))
	got := lines(t, dir)
	if len(got) != 6 {
		t.Fatalf("lines %q", got)
	}
	repair, after := decode(t, got[4]), decode(t, got[5])
	if repair.Seq != 5 || repair.Type != "log.repaired" || repair.Actor != "factory" ||
		string(repair.Data) != `{"removed_bytes":30}` {
		t.Errorf("repair %+v", repair)
	}
	if after.Seq != 6 || after.Type != "note" || after.Text != "after" {
		t.Errorf("event %+v", after)
	}
}

func TestEventLog_R7_AC1_TheFollowUpGetsTheStateOfTheLog(t *testing.T) {
	dir := factory(t)
	l := open(t, dir, clockAt(noon))
	round := int64(7) // the seq that the review round of these requests gets
	design := caller("approval", "A", `{"feature":"f","phase":"design","commits":{"r":"0123abc"},"walden":"ok"}`)
	design.Ref = &round
	requests := []board.Event{
		anItem("A"), anItem("B"), caller("item.assigned", "A", `{"to":"wf-spec","step":"design"}`),
		caller("step.done", "A", `{"step":"design","commits":{"r":"0123abc"}}`),
		caller("item.assigned", "A", `{"to":"wf-reviewer","step":"round0"}`),
		caller("review.round", "A", `{"round":0,"on":"design","commits":{"r":"0123abc"},"findings":[{"severity":"nit","owner":"wf-spec","place":"p","title":"t"}]}`),
		design,
		caller("finding.closed", "A", `{"finding":"0.1"}`),
		caller("question.asked", "A", `{"audience":"operator","blocking":true,"question":"q","options":["a","b"]}`),
		caller("question.answered", "", `{"number":1,"answer":"a","by":"operator"}`),
		caller("decision", "", `{"decision":"d","by":"assistant"}`),
		caller("merge.requested", "A", `{"repo":"r","branch":"b","commit":"0123abc","against":"4567def"}`),
		caller("merge.done", "A", `{"repo":"r","commit":"0123abc","tree":"0123456789012345678901234567890123456789","as_predicted":true}`),
		caller("item.assigned", "", `{"to":"wf-tester","step":"test"}`),
		caller("step.paused", "", `{"step":"test"}`),
		caller("round.hold", "", ""), caller("round.resume", "", ""),
		aNote("n"), caller("signal", "", `{"fact":"f","source":"s"}`), caller("round.closed", "", ""),
	}
	if len(requests) != 20 {
		t.Fatalf("%d requests", len(requests))
	}
	for i, request := range requests {
		followed := false
		_, err := l.Append(request, func(_ board.Event, given *board.State) error {
			followed = true
			read, _ := readState(t, dir)
			if !reflect.DeepEqual(given, read) {
				t.Errorf("request %d: the follow-up got %+v, the log gives %+v", i, given, read)
			}
			return nil
		})
		if err != nil || !followed {
			t.Fatalf("request %d (%s): %v", i, request.Type, err)
		}
	}
}
