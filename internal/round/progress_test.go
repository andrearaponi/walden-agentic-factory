package round

import (
	"encoding/json"
	"fmt"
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
