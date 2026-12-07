package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// verify runs factory log verify on a log.
func verify(t *testing.T, log string) result {
	t.Helper()
	return call(factoryWith(t, log), "log", "verify")
}

// reports checks a failure: exit 1, nothing on standard output, and one problem
// line per entry, each holding all the words of its entry.
func reports(t *testing.T, r result, want ...[]string) {
	t.Helper()
	got := problems(r.stderr)
	if r.code != 1 || r.stdout != "" || len(got) != len(want) {
		t.Fatalf("exit %d, stdout %q, %d problem lines, want %d:\n%s", r.code, r.stdout, len(got), len(want), r.stderr)
	}
	for i, words := range want {
		for _, word := range words {
			if !strings.Contains(got[i], word) {
				t.Errorf("problem %d = %q, want it to name %q", i+1, got[i], word)
			}
		}
	}
}

func TestEventLog_R9_AC1_ASoundLog(t *testing.T) {
	verify(t, validLog(12)).want(t, 0, "log: 12 events, last seq 12\n", "")
}

func TestEventLog_R9_AC2_OneLineForEachBadLine(t *testing.T) {
	done := line(7, "step.done", `{"step":"test"}`)
	reports(t, verify(t, opened(1)+note(2)+note(5)+note(4)+note(5)+note(6)+done+note(8)),
		[]string{"line 3:", "seq"}, []string{"line 7:", "test"})

	twice := strings.Replace(note(3), `"text":""`, `"text":"","text":""`, 1)
	swapped := strings.Replace(note(4), `"seq":4,"at":"2026-12-07T08:00:00.000Z"`, `"at":"2026-12-07T08:00:00.000Z","seq":4`, 1)
	reports(t, verify(t, opened(1)+
		strings.Replace(note(2), `"seq"`, `"SEQ"`, 1)+
		twice+
		swapped+
		strings.Replace(note(5), `"text":""`, "\"text\":\"\xff\"", 1)+
		strings.Replace(note(6), `"data":{}`, `"data":null`, 1)+
		strings.Replace(note(7), `"text":""`, `"text":null`, 1)+
		note(8)),
		[]string{"line 2:", "SEQ"}, []string{"line 3:", "text"}, []string{"line 4:", "at"},
		[]string{"line 5:", "UTF-8"}, []string{"line 6:", "data"}, []string{"line 7:", "text"})

	// An earlier time, a ninth key, a missing key, a kind of value, no JSON,
	// data over the limit.
	reports(t, verify(t, opened(1)+
		strings.Replace(note(2), "08:00:00", "07:59:59", 1)+
		strings.Replace(note(3), `"text":""`, `"text":"","more":1`, 1)+
		strings.Replace(note(4), `,"text":""`, ``, 1)+
		strings.Replace(note(5), `"item":null`, `"item":7`, 1)+
		strings.Replace(note(6), `"ref":null`, `"ref":"1"`, 1)+
		strings.Replace(note(7), `}`+"\n", `} {}`+"\n", 1)+
		"\n"+
		strings.Replace(note(9), `"data":{}`, `"data":{"section":"log","section":"log"}`, 1)+
		note(10)+
		line(11, "signal", `{"fact":"`+strings.Repeat("a", 70000)+`","source":"s"}`)),
		[]string{"line 2:", "at"}, []string{"line 3:", "more"}, []string{"line 4:", "text"},
		[]string{"line 5:", "item"}, []string{"line 6:", "ref"}, []string{"line 7:"}, []string{"line 8:"},
		[]string{"line 9:", "twice"}, []string{"line 11:", "data", "65536"})

	// The first event is a log.opened, and no other (R5.AC17): each of these
	// two logs has one wrong line.
	reports(t, verify(t, note(1)+note(2)+note(3)), []string{"line 1:", "log.opened"})
	reports(t, verify(t, opened(1)+note(2)+note(3)+opened(4)), []string{"line 4:", "log.opened"})
}

func TestEventLog_R9_AC3_ACutLine(t *testing.T) {
	log := validLog(4) + note(5)[:30]
	dir := factoryWith(t, log)
	r := call(dir, "log", "verify")
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "30 bytes") ||
		!strings.Contains(r.stderr, "the next append removes") {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	content, err := os.ReadFile(filepath.Join(dir, "board", "events.jsonl"))
	if err != nil || string(content) != log {
		t.Fatalf("the log changed: %v", err)
	}
	// A log that holds only a cut line is not an empty log.
	if r := verify(t, note(1)[:30]); r.code != 1 || !strings.Contains(r.stderr, "30 bytes") {
		t.Fatalf("only a cut line: exit %d, stderr %q", r.code, r.stderr)
	}
}

func TestEventLog_R9_AC4_NoEvents(t *testing.T) {
	dir := factoryWith(t, "")
	call(dir, "log", "verify").want(t, 0, "log: no events\n", "")
	if err := os.Remove(filepath.Join(dir, "board", "events.jsonl")); err != nil {
		t.Fatal(err)
	}
	call(dir, "log", "verify").want(t, 0, "log: no events\n", "")

	// A folder without board/ is not a factory folder.
	r := call(t.TempDir(), "log", "verify")
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "board/") {
		t.Fatalf("no board/: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

func TestEventLog_R9_AC5_VerifyChangesNothing(t *testing.T) {
	for name, log := range map[string]string{
		"valid":   validLog(3),
		"invalid": opened(1) + "{}\n",
		"cut":     validLog(3) + note(4)[:30],
	} {
		t.Run(name, func(t *testing.T) {
			dir := factoryWith(t, log)
			write(t, filepath.Join(dir, "factory.env"), "ROUND=\"wf-test\"\n")
			write(t, filepath.Join(dir, "state", "events.lock"), "")
			age(t, dir)
			before := snapshot(t, dir)
			call(dir, "log", "verify")
			if after := snapshot(t, dir); after != before {
				t.Fatalf("verify changed the folder:\n%s\n%s", before, after)
			}
		})
	}
}

func TestEventLog_R9_AC6_TheRemedyEndsTheOutput(t *testing.T) {
	words := []string{
		"the assistant", "note by assistant that keeps its seq", "never removes a line",
		"line 1 is always corrected into a log.opened", "factory log verify",
	}
	for name, log := range map[string]string{
		"a bad line":         opened(1) + "{}\n" + note(3),
		"a bad line and cut": opened(1) + "{}\n" + note(3) + note(4)[:30],
	} {
		last := lastLine(verify(t, log).stderr)
		for _, word := range words {
			if !strings.Contains(last, word) {
				t.Errorf("%s: last line %q does not say %q", name, last, word)
			}
		}
	}
	if r := verify(t, validLog(3)+note(4)[:30]); strings.Contains(r.stderr, "assistant") {
		t.Errorf("a log that is only cut: stderr %q", r.stderr)
	}
}
