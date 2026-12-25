package round

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// progressLog writes a log by hand, one minute for each event from 09:00, and
// folds it, so that a test uses only events that the board takes.
type progressLog struct {
	t      *testing.T
	events []board.Event
}

func newProgressLog(t *testing.T) *progressLog {
	l := &progressLog{t: t}
	l.add("log.opened", "", map[string]any{"format": 1, "round": "demo", "version": "0.5.0"})
	return l
}

func (l *progressLog) add(typ, item string, data map[string]any) int64 {
	l.t.Helper()
	return l.addRef(typ, item, data, nil)
}

func (l *progressLog) addRef(typ, item string, data map[string]any, ref *int64) int64 {
	l.t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		l.t.Fatal(err)
	}
	seq := int64(len(l.events) + 1)
	e := board.Event{Seq: seq, At: fmt.Sprintf("2026-12-07T%02d:%02d:00.000Z", 9+seq/60, seq%60),
		Actor: "demo-orch", Type: typ, Data: raw, Ref: ref}
	if item != "" {
		e.Item = &item
	}
	l.events = append(l.events, e)
	if _, err := board.Fold(l.events); err != nil {
		l.t.Fatalf("event %d %s: %v", seq, typ, err)
	}
	return seq
}

func (l *progressLog) item(id string) {
	l.add("item.added", id, map[string]any{"title": "Item " + id, "kind": "feature", "source": "plan",
		"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/" + id, "branch": "b", "base": "origin/main"}}})
}

func (l *progressLog) assign(item, step, holder string) {
	l.add("item.assigned", item, map[string]any{"to": holder, "step": step})
}

func (l *progressLog) done(item, step string) {
	l.add("step.done", item, map[string]any{"step": step})
}

// review gives an item a review step and closes it with a round that found one
// finding of the severity, or nothing.
func (l *progressLog) review(item string, round int, severity string) {
	step, on := "review", "code"
	if round == 0 {
		step, on = "round0", "design"
	}
	l.assign(item, step, "demo-reviewer")
	findings := []any{}
	counts := map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0}
	if severity != "" {
		counts[severity] = 1
		state, err := board.Fold(l.events)
		if err != nil {
			l.t.Fatal(err)
		}
		n := 1
		for _, it := range state.Items {
			for _, f := range it.Findings {
				if it.ID == item && f.Round == round {
					n++
				}
			}
		}
		findings = append(findings, map[string]any{"id": fmt.Sprintf("%d.%d", round, n),
			"severity": severity, "owner": "demo-impl", "place": "a.go", "title": "a finding", "detail": "d"})
	}
	l.add("review.round", item, map[string]any{"round": round, "on": on, "commits": map[string]string{"app": "1111111"},
		"findings": findings, "counts": counts})
}

func (l *progressLog) drop(item string) {
	ref := l.add("decision", item, map[string]any{"decision": "drop it", "by": "operator"})
	l.addRef("item.dropped", item, map[string]any{}, &ref)
}

// check reads the corrections of item A, and tries the invariant of the second
// row after every event of the log: with no code review there is none after one.
func (l *progressLog) check(afterRound0, afterReview, beforeReview int) {
	l.t.Helper()
	got := CorrectionsByItem(l.events)["A"]
	if got.AfterRound0 != afterRound0 || got.AfterCodeReview != afterReview || got.BeforeReview != beforeReview {
		l.t.Errorf("corrections = %d after round 0, %d after code review, %d before any review; want %d, %d, %d",
			got.AfterRound0, got.AfterCodeReview, got.BeforeReview, afterRound0, afterReview, beforeReview)
	}
	for n := 1; n <= len(l.events); n++ {
		state, err := board.Fold(l.events[:n])
		if err != nil {
			l.t.Fatal(err)
		}
		c := CorrectionsByItem(l.events[:n])
		for _, it := range state.Items {
			if LastVerdict(it) == nil && c[it.ID].AfterCodeReview != 0 {
				l.t.Errorf("after event %d item %s has no code review and %d corrections after one",
					n, it.ID, c[it.ID].AfterCodeReview)
			}
		}
	}
}

func TestHealthR2AC1Count(t *testing.T) {
	start := func() *progressLog {
		l := newProgressLog(t)
		l.item("A")
		return l
	}

	// A round 0 with a major, fixes, a code review with a blocker, fixes, a
	// review, fixes.
	l := start()
	l.review("A", 0, "major")
	l.assign("A", "fixes", "demo-spec")
	l.done("A", "fixes")
	l.assign("A", "implementation", "demo-impl")
	l.done("A", "implementation")
	l.review("A", 1, "blocker")
	l.assign("A", "fixes", "demo-impl")
	l.done("A", "fixes")
	l.review("A", 2, "major")
	l.assign("A", "fixes", "demo-impl")
	l.done("A", "fixes")
	l.check(1, 2, 0)
	if got := CorrectionsByItem(l.events)["A"].LastClosed; got != l.events[len(l.events)-1].Seq {
		t.Errorf("last closed fixes = %d, want the last event %d", got, l.events[len(l.events)-1].Seq)
	}

	// A second holder of an open fixes adds none, also after a block.
	l = start()
	l.review("A", 1, "major")
	l.assign("A", "fixes", "demo-impl")
	l.add("step.blocked", "A", map[string]any{"step": "fixes", "reason": "a reason"})
	l.assign("A", "fixes", "demo-spec")
	l.check(0, 1, 0)

	// An assignment of another step ends the open one, so the next counts.
	l = start()
	l.review("A", 1, "major")
	l.assign("A", "fixes", "demo-impl")
	l.assign("A", "implementation", "demo-impl")
	l.assign("A", "fixes", "demo-impl")
	l.check(0, 2, 0)

	// A drop ends it too: nothing follows it in the item's log.
	l = start()
	l.review("A", 0, "major")
	l.assign("A", "fixes", "demo-spec")
	l.drop("A")
	if got := CorrectionsByItem(l.events)["A"]; got.AfterRound0 != 1 || got.LastClosed != 0 {
		t.Errorf("dropped item: %+v, want one after round 0 and none closed", got)
	}

	// Fixes before any review are in neither number.
	l = start()
	l.assign("A", "fixes", "demo-impl")
	l.done("A", "fixes")
	l.check(0, 0, 1)

	// The group is that of the last review before the first assignment, also
	// when a review comes while the correction is open.
	l = start()
	l.review("A", 0, "major")
	l.assign("A", "fixes", "demo-spec")
	l.done("A", "fixes")
	l.review("A", 1, "")
	l.review("A", 0, "")
	l.assign("A", "fixes", "demo-spec")
	l.check(2, 0, 0)
}

// reviewed gives a ready item: a clean code review and a merge request.
func (l *progressLog) ready(item string, repos ...string) {
	l.review(item, 1, "")
	for _, repo := range repos {
		l.request(item, repo)
	}
}

func (l *progressLog) request(item, repo string) {
	l.add("merge.requested", item, map[string]any{"repo": repo, "branch": "b", "commit": "1111111", "against": "2222222"})
}

func (l *progressLog) merged(item, repo string) {
	l.add("merge.done", item, map[string]any{"repo": repo, "commit": "1111111",
		"tree": strings.Repeat("3", 40), "as_predicted": true})
}

// closeRound hands a round step out and closes it: integration by a review when
// reviewed is set, and by its holder otherwise.
func (l *progressLog) closeRound(step string, reviewed bool) {
	l.assign("", step, "demo-impl")
	if !reviewed {
		l.done("", step)
		return
	}
	l.add("review.round", "", map[string]any{"round": 1, "on": "code", "commits": map[string]string{"app": "1111111"},
		"findings": []any{}, "counts": map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0}})
}

func (l *progressLog) state() *board.State {
	l.t.Helper()
	state, err := board.Fold(l.events)
	if err != nil {
		l.t.Fatal(err)
	}
	return state
}

// after is the move after a round step in the log as it is after n events: the
// seq of the event that made it due, or 0 when there is none.
func (l *progressLog) after(n int) int64 {
	l.t.Helper()
	state, err := board.Fold(l.events[:n])
	if err != nil {
		l.t.Fatal(err)
	}
	for _, m := range Moves(l.events[:n], state) {
		if m.Kind == MoveAfterRoundStep {
			if m.Owner != "assistant" || m.At != l.events[m.Seq-1].At {
				l.t.Errorf("after event %d: %+v, want the assistant and the time of event %d", n, m, m.Seq)
			}
			return m.Seq
		}
	}
	return 0
}

// seqs holds, after every event from the first on, the due event of the move.
// want has one entry for each event: the seq, or 0 for no move.
func (l *progressLog) seqs(name string, first int, want ...int64) {
	l.t.Helper()
	if len(want) != len(l.events)-first+1 {
		l.t.Fatalf("%s: %d events from %d, %d expected values", name, len(l.events)-first+1, first, len(want))
	}
	for i, w := range want {
		if got := l.after(first + i); got != w {
			l.t.Errorf("%s: after event %d the move is due from %d, want %d", name, first+i, got, w)
		}
	}
}

func TestHealthR3AC8Moves(t *testing.T) {
	// Two logs with equal states: the delivery before verify was closed, and
	// after it.
	delivered := func(before bool) *progressLog {
		l := newProgressLog(t)
		l.item("A") // 2
		l.ready("A", "app")
		l.merged("A", "app")
		l.assign("", "verify", "demo-tester") // 7
		delivery := func() { l.add("delivery.merged", "", map[string]any{"head": "4444444"}) }
		if before {
			delivery()
			l.done("", "verify")
			l.add("note", "", map[string]any{})
		} else {
			l.add("note", "", map[string]any{})
			l.done("", "verify")
			delivery()
		}
		return l
	}
	// Both closings get the seq 9 when the delivery and the note change places.
	first, second := delivered(true), delivered(false)
	a, err := json.Marshal(first.state())
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(second.state())
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatalf("the two logs have different states:\n%s\n%s", a, b)
	}
	first.seqs("delivery before the closing", 7, 0, 0, 9, 9)
	second.seqs("delivery after the closing", 7, 0, 0, 9, 0)

	// integration closed by a review and by its holder, with every item
	// integrated or dropped. Notes leave the move where it was.
	for _, reviewed := range []bool{true, false} {
		l := newProgressLog(t)
		l.item("A") // 2
		l.item("B") // 3
		l.drop("B") // 4, 5
		l.ready("A", "app")
		l.merged("A", "app")                  // 9
		l.closeRound("integration", reviewed) // 10, 11
		l.add("note", "", map[string]any{})   // 12
		l.assign("", "test", "demo-tester")   // 13
		l.done("", "test")                    // 14
		l.seqs("integration closed", 11, 11, 11, 0, 14)
	}

	// The last item merged after integration was closed, and dropped instead.
	for _, drop := range []bool{false, true} {
		l := newProgressLog(t)
		l.item("A")                                  // 2
		l.assign("A", "implementation", "demo-impl") // 3
		l.closeRound("integration", false)           // 4, 5
		if drop {
			l.drop("A") // 6, 7
			l.seqs("the last item dropped", 5, 0, 0, 7)
			continue
		}
		l.ready("A", "app")  // 6, 7, 8
		l.merged("A", "app") // 9
		l.seqs("the last item merged", 5, 0, 0, 0, 0, 9)
	}

	// A merged item that is back for a correction, merged again, and then
	// dropped: the drop does not start the age again.
	l := newProgressLog(t)
	l.item("A") // 2
	l.ready("A", "app")
	l.merged("A", "app")                // 6
	l.closeRound("integration", false)  // 7, 8
	l.assign("A", "fixes", "demo-impl") // 9
	l.done("A", "fixes")                // 10
	l.ready("A", "app")                 // 11, 12, 13
	l.merged("A", "app")                // 14
	l.drop("A")                         // 15, 16
	l.seqs("back for a correction", 8, 8, 0, 0, 0, 0, 0, 14, 14, 14)

	// A second repository with an open request, and a queued item.
	l = newProgressLog(t)
	l.item("A")                        // 2
	l.ready("A", "app", "api")         // 3, 4, 5, 6
	l.closeRound("integration", false) // 7, 8
	l.merged("A", "app")               // 9
	l.merged("A", "api")               // 10
	l.item("Q")                        // 11
	l.drop("Q")                        // 12, 13
	l.seqs("two repositories", 8, 0, 0, 10, 0, 0, 13)

	// A request from before a new assignment does not count, and one made again
	// counts from that second request: the merge in one repository settles the
	// item, although the other one was requested once.
	l = newProgressLog(t)
	l.item("A")                         // 2
	l.ready("A", "app", "api")          // 3, 4, 5, 6
	l.assign("A", "fixes", "demo-impl") // 7
	l.done("A", "fixes")                // 8
	l.ready("A", "app")                 // 9, 10, 11
	l.closeRound("integration", false)  // 12, 13
	l.merged("A", "app")                // 14
	l.seqs("requested again", 13, 0, 14)
	var merges []int64
	for _, m := range Moves(l.events[:11], stateOf(t, l.events[:11])) {
		if m.Kind == MoveMerge {
			merges = append(merges, m.Seq)
		}
	}
	if len(merges) != 1 || merges[0] != 11 {
		t.Errorf("open merges are due from %v, want the second request, event 11", merges)
	}

	// An item merged after a delivery, with no new round step, has none.
	l = newProgressLog(t)
	l.item("A") // 2
	l.ready("A", "app")
	l.merged("A", "app")                                            // 6
	l.closeRound("verify", false)                                   // 7, 8
	l.add("delivery.merged", "", map[string]any{"head": "4444444"}) // 9
	l.item("B")                                                     // 10
	l.ready("B", "app")                                             // 11, 12, 13
	l.merged("B", "app")                                            // 14
	l.seqs("after a delivery", 8, 8, 0, 0, 0, 0, 0, 0)

	// A diagnostic that has reported is settled, also when its report is the
	// last thing to close.
	l = newProgressLog(t)
	l.item("A") // 2
	l.add("item.added", "D", map[string]any{"title": "Item D", "kind": "reproduce-first", "source": "plan",
		"scope":     "diagnostic-only",
		"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/D", "branch": "b", "base": "main"}}}) // 3
	l.ready("A", "app")                          // 4, 5, 6
	l.merged("A", "app")                         // 7
	l.assign("D", "reproduction", "demo-tester") // 8
	l.closeRound("integration", false)           // 9, 10
	l.done("D", "reproduction")                  // 11
	l.seqs("a diagnostic reports last", 10, 0, 11)

	// A blocking question of an integrated item is a wait of its own, and its
	// answer makes the move due again.
	l = newProgressLog(t)
	l.item("A") // 2
	l.ready("A", "app")
	l.merged("A", "app")               // 6
	l.closeRound("integration", false) // 7, 8
	l.add("question.asked", "A", map[string]any{"number": 1, "audience": "operator", "blocking": true, "question": "q"})
	l.add("question.answered", "", map[string]any{"number": 1, "answer": "y", "by": "operator"}) // 10
	l.seqs("a question of a merged item", 8, 8, 0, 10)

	// A round without a closed round step has none.
	l = newProgressLog(t)
	l.item("A")
	l.ready("A", "app")
	l.merged("A", "app")
	l.seqs("no round step", 1, 0, 0, 0, 0, 0, 0)

	// The question of a dropped item, or without an item, stands next to it,
	// answered and not.
	l = newProgressLog(t)
	l.item("A") // 2
	l.add("question.asked", "A", map[string]any{"number": 1, "audience": "operator", "blocking": true, "question": "q"})
	l.add("question.asked", "", map[string]any{"number": 2, "audience": "operator", "blocking": true, "question": "q"})
	l.drop("A")                        // 5, 6
	l.closeRound("integration", false) // 7, 8
	l.add("question.answered", "", map[string]any{"number": 1, "answer": "y", "by": "operator"})
	l.seqs("questions", 8, 8, 8)
}

func stateOf(t *testing.T, events []board.Event) *board.State {
	t.Helper()
	state, err := board.Fold(events)
	if err != nil {
		t.Fatal(err)
	}
	return state
}
