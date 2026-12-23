package status

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

const repeatsHash = "1111111111111111111111111111111111111111"

// repeatsLog is a log that a test writes by hand, event by event.
type repeatsLog struct {
	*factoryBuilder
	rounds map[string]int
}

func newRepeatsLog(t *testing.T) *repeatsLog {
	f := newFactory(t, "t-orch\torchestrator\n")
	f.openLog("2026-12-09T10:00:00.000Z", "repeats")
	return &repeatsLog{f, map[string]int{}}
}

func (l *repeatsLog) put(typ, item string, data map[string]any) int64 {
	var id *string
	if item != "" {
		id = &item
	}
	return l.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", typ, id, data, "")
}

func (l *repeatsLog) item(id string) {
	l.addItem("2026-12-09T10:02:00.000Z", id, id, "feature", id,
		map[string]any{"repo": "app", "path": "wt/app/" + id, "branch": id, "base": "origin/main"})
}

// round is one review round of an item. Its findings are numbered as the
// command numbers them, and each is given as its severity and its title.
func (l *repeatsLog) round(item string, closes []string, findings ...[2]string) {
	l.rounds[item]++
	n := l.rounds[item]
	l.put("item.assigned", item, map[string]any{"to": "t-rev", "step": "review", "on": "code"})
	list := []any{}
	counts := map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0}
	for i, one := range findings {
		list = append(list, map[string]any{"id": fmt.Sprintf("%d.%d", n, i+1), "severity": one[0],
			"owner": "t-impl", "place": "a.go:1", "title": one[1], "detail": "d"})
		counts[one[0]]++
	}
	data := map[string]any{"round": n, "on": "code", "commits": map[string]string{"app": repeatsHash},
		"findings": list, "counts": counts}
	if len(closes) > 0 {
		data["closes"] = closes
	}
	l.put("review.round", item, data)
}

func (l *repeatsLog) read(t *testing.T) *Result {
	t.Helper()
	res, err := Read(context.Background(), l.dir, testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// lines are the attention lines of this feature and of three failing rounds.
func (l *repeatsLog) lines(t *testing.T) []string {
	t.Helper()
	var lines []string
	for _, line := range l.read(t).Data.Attention {
		if strings.Contains(line, "go back to an earlier one") || strings.Contains(line, "rounds each found") {
			lines = append(lines, line)
		}
	}
	return lines
}

func (l *repeatsLog) wantLines(t *testing.T, when string, want ...string) {
	t.Helper()
	if got := l.lines(t); !slices.Equal(got, want) {
		t.Errorf("%s:\ngot:  %q\nwant: %q", when, got, want)
	}
}

func major(title string) [2]string { return [2]string{"major", title} }
func minor(title string) [2]string { return [2]string{"minor", title} }

func TestRepeatsR2AC1(t *testing.T) {
	l := newRepeatsLog(t)
	for _, id := range []string{"A", "B", "C", "D", "E"} {
		l.item(id)
	}
	// A: still open and made by the correction, a minor among them.
	l.round("A", nil, major("the total is wrong"))
	l.round("A", []string{"1.1"}, major("still open: 1.1 the total is still wrong"), minor("made by its correction: 1.1 a crash"))
	// B: returned after a clean round.
	l.round("B", nil, major("a wrong date"))
	l.round("B", []string{"1.1"})
	l.round("B", nil, major("returned: 1.1 the date again"))
	// C: a repeat that was carried on.
	l.round("C", nil, major("the total is wrong"))
	l.round("C", []string{"1.1"}, major("still open: 1.1 the total"))
	l.round("C", []string{"2.1"}, major("not corrected yet: 2.1 the total"))
	// D and E: a short and a long title give lines of the same length.
	l.round("D", nil, major("a defect"))
	l.round("D", []string{"1.1"}, major("still open: 1.1 short"))
	l.round("E", nil, major("a defect"))
	l.round("E", []string{"1.1"}, major("still open: 1.1 "+strings.Repeat("x", 60000)))
	want := []string{
		"A: open findings go back to an earlier one: 2.1 (still open: 1.1), 2.2 (made by its correction: 1.1)",
		"B: open findings go back to an earlier one: 3.1 (returned: 1.1)",
		"C: open findings go back to an earlier one: 3.1 (still open: 1.1)",
		"D: open findings go back to an earlier one: 2.1 (still open: 1.1)",
		"E: open findings go back to an earlier one: 2.1 (still open: 1.1)",
	}
	// C has had three failing rounds, and the line on them stands next to it.
	want = slices.Insert(want, 3, "C: the last 3 rounds each found a blocker or a major: check what the fixes assume before another fix")
	l.wantLines(t, "after the rounds", want...)

	res := l.read(t)
	var text, encoded bytes.Buffer
	if err := FormatText(&text, res); err != nil {
		t.Fatal(err)
	}
	if err := FormatJSON(&encoded, res.Data); err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Attention []string `json:"attention"`
	}
	if err := json.Unmarshal(encoded.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	for _, line := range want {
		if !strings.Contains(text.String(), "\n  ! "+line+"\n") {
			t.Errorf("the text does not have %q", line)
		}
		if !slices.Contains(decoded.Attention, line) {
			t.Errorf("the JSON does not have %q", line)
		}
	}

	// A diagnosis and a correction that are handed out take nothing away.
	for _, step := range []string{"reproduction", "fixes"} {
		l.put("item.assigned", "A", map[string]any{"to": "t-impl", "step": step})
		l.wantLines(t, "after "+step+" was assigned", want...)
	}
	l.put("round.hold", "", map[string]any{})
	l.wantLines(t, "in a held round", want...)
	l.put("round.resume", "", map[string]any{})
	l.put("round.closed", "", map[string]any{})
	l.wantLines(t, "in a closed round", want...)

	// It goes when the repeat is closed, and when it is left.
	left := newRepeatsLog(t)
	left.item("A")
	left.round("A", nil, major("the total"))
	left.round("A", []string{"1.1"}, major("still open: 1.1"), minor("returned: 1.1"))
	left.round("A", []string{"2.1"})
	left.wantLines(t, "with one repeat closed",
		"A: open findings go back to an earlier one: 2.2 (returned: 1.1)")
	left.put("finding.left", "A", map[string]any{"finding": "2.2", "reason": "r"})
	left.wantLines(t, "with the other left")
}

func TestRepeatsR2AC2(t *testing.T) {
	l := newRepeatsLog(t)
	for _, id := range []string{"A", "B", "C", "D"} {
		l.item(id)
	}
	// One failing round, two with different defects, and a first finding that
	// is carried on.
	l.round("A", nil, major("the total"))
	l.round("B", nil, major("the total"))
	l.round("B", []string{"1.1"}, major("the date"))
	l.round("C", nil, major("the total"))
	l.round("C", []string{"1.1"}, major("not corrected yet: 1.1 the total"))
	l.wantLines(t, "with no repeat")

	l.round("D", nil, major("the total"))
	l.round("D", []string{"1.1"}, major("still open: 1.1 the total"))
	l.wantLines(t, "before the round that closes it",
		"D: open findings go back to an earlier one: 2.1 (still open: 1.1)")
	l.round("D", []string{"2.1"})
	l.wantLines(t, "after it")

	// The line on three failing rounds keeps its words.
	l.round("A", []string{"1.1"}, major("a second defect"))
	l.round("A", []string{"2.1"}, major("a third defect"))
	l.wantLines(t, "after three failing rounds",
		"A: the last 3 rounds each found a blocker or a major: check what the fixes assume before another fix")
}

func TestRepeatsR2AC3(t *testing.T) {
	l := newRepeatsLog(t)
	for _, id := range []string{"A", "B"} {
		l.item(id)
		l.round(id, nil, major("the total"))
		l.round(id, []string{"1.1"}, major("still open: 1.1"))
		l.round(id, []string{"2.1"}, major("still open: 2.1"))
	}
	repeat := func(id string) string {
		return id + ": open findings go back to an earlier one: 3.1 (still open: 2.1)"
	}
	failing := func(id string) string {
		return id + ": the last 3 rounds each found a blocker or a major: check what the fixes assume before another fix"
	}
	l.wantLines(t, "before the merge request", repeat("A"), failing("A"), repeat("B"), failing("B"))

	// A ready item loses the line on failing rounds and keeps this one.
	l.put("merge.requested", "A", map[string]any{"repo": "app", "branch": "A", "commit": repeatsHash, "against": repeatsHash})
	l.wantLines(t, "ready", repeat("A"), repeat("B"), failing("B"))
	l.put("merge.done", "A", map[string]any{"repo": "app", "commit": repeatsHash, "tree": repeatsHash, "as_predicted": true})
	l.wantLines(t, "integrated", repeat("A"), repeat("B"), failing("B"))

	// A dropped item and a delivered one have none.
	decision := l.put("decision", "B", map[string]any{"decision": "drop it", "by": "operator"})
	l.seq++
	item := "B"
	raw, err := json.Marshal(board.Event{Seq: l.seq, At: "2026-12-09T10:02:00.000Z", Actor: "t-orch", Type: "item.dropped",
		Item: &item, Ref: &decision, Data: json.RawMessage("{}")})
	if err != nil {
		t.Fatal(err)
	}
	l.events = append(l.events, string(raw))
	l.flushLog()
	l.wantLines(t, "with B dropped", repeat("A"))
	l.put("delivery.merged", "", map[string]any{"head": repeatsHash})
	l.wantLines(t, "with A delivered")
}
