package wait

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// moveLog is a log that a test writes, so that every event is one the board
// accepts.
type moveLog struct {
	t      *testing.T
	log    *eventlog.Log
	events []board.Event
}

// newMoveLog is a round with item A, item B with a blocked step, the diagnostic
// D and a round question. B and the question stay open beside every case: a
// settling event takes its own move and no other.
func newMoveLog(t *testing.T) *moveLog {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("ROUND=\"wf-test\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"board", "state"} {
		if err := os.Mkdir(filepath.Join(dir, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	log, err := eventlog.Open(dir, func() time.Time { return at }, "0.10.0")
	if err != nil {
		t.Fatal(err)
	}
	l := &moveLog{t: t, log: log}
	for _, id := range []string{"A", "B", "D"} {
		data := map[string]any{"title": "Item " + id, "kind": "maintenance", "source": "plan",
			"worktrees": []any{
				map[string]any{"repo": "one", "path": "wt/one/" + id, "branch": id, "base": "origin/main"},
				map[string]any{"repo": "two", "path": "wt/two/" + id, "branch": id, "base": "origin/main"}}}
		if id == "D" {
			data["kind"], data["scope"] = "reproduce-first", "diagnostic-only"
		}
		l.put("wf-orchestrator", "item.added", id, data)
	}
	l.assign("B", "wf-implementer", "implementation")
	l.step("wf-implementer", "step.blocked", "B", "implementation")
	l.ask("", "assistant", true)
	return l
}

// beside are the moves that are open in every log of newMoveLog.
var beside = []string{"orchestrator item B step.blocked", "assistant answer question 1"}

func (l *moveLog) put(actor, typ, item string, data map[string]any, ref ...int64) board.Event {
	l.t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		l.t.Fatal(err)
	}
	e := board.Event{Actor: actor, Type: typ, Data: raw}
	if item != "" {
		e.Item = &item
	}
	if len(ref) > 0 {
		e.Ref = &ref[0]
	}
	written, err := l.log.Append(e, nil)
	if err != nil {
		l.t.Fatal(err)
	}
	l.events = append(l.events, written)
	return written
}

func (l *moveLog) assign(item, to, step string) {
	l.t.Helper()
	l.put("wf-orchestrator", "item.assigned", item, map[string]any{"to": to, "step": step})
}

func (l *moveLog) step(actor, typ, item, step string) {
	l.t.Helper()
	data := map[string]any{"step": step}
	if typ == "step.blocked" {
		data["reason"] = "x"
	}
	l.put(actor, typ, item, data)
}

func (l *moveLog) ask(item, audience string, blocking bool) {
	l.t.Helper()
	l.put("wf-orchestrator", "question.asked", item,
		map[string]any{"audience": audience, "blocking": blocking, "question": "Go on?"})
}

func (l *moveLog) answer(number int) {
	l.t.Helper()
	l.put("assistant", "question.answered", "", map[string]any{"number": number, "answer": "Yes", "by": "operator"})
}

func (l *moveLog) decide(item string) board.Event {
	l.t.Helper()
	return l.put("assistant", "decision", item, map[string]any{"decision": "Keep it", "by": "operator"})
}

// review closes the open review step of a scope with a finding of each severity
// and returns their ids.
func (l *moveLog) review(item string, severities ...string) []string {
	l.t.Helper()
	findings := []any{}
	for _, severity := range severities {
		findings = append(findings, map[string]any{"severity": severity, "owner": "wf-spec", "place": "a:1", "title": "One"})
	}
	e := l.put("wf-reviewer", "review.round", item,
		map[string]any{"round": 1, "on": "code", "commits": map[string]any{"one": "1111111"}, "findings": findings})
	var ids []string
	for _, f := range dataOf(e).Findings {
		ids = append(ids, f.ID)
	}
	return ids
}

func (l *moveLog) leave(id string) {
	l.t.Helper()
	l.put("wf-orchestrator", "finding.left", "", map[string]any{"finding": id, "reason": "decided"})
}

func (l *moveLog) closeFinding(id string) {
	l.t.Helper()
	l.put("wf-reviewer", "finding.closed", "", map[string]any{"finding": id})
}

func (l *moveLog) requestMerge(item, repo, commit string) {
	l.t.Helper()
	l.put("wf-orchestrator", "merge.requested", item,
		map[string]any{"repo": repo, "branch": item, "commit": commit, "against": "2222222"})
}

func (l *moveLog) merged(item, repo string) {
	l.t.Helper()
	l.put("assistant", "merge.done", item, map[string]any{"repo": repo, "commit": "1111111",
		"tree": "3333333333333333333333333333333333333333", "as_predicted": true})
}

func (l *moveLog) delivered() {
	l.t.Helper()
	l.put("assistant", "delivery.merged", "", map[string]any{"head": "1111111"})
}

func (l *moveLog) moves() []Move {
	l.t.Helper()
	// The log has its log.opened before the events that the test appends.
	events, _, err := l.log.Read()
	if err != nil {
		l.t.Fatal(err)
	}
	moves, err := Moves(events)
	if err != nil {
		l.t.Fatal(err)
	}
	return moves
}

// words names a move: its owner, its kind, its scope and what asked for it.
func words(m Move) string {
	kind := map[MoveKind]string{Work: "work", FollowItem: "item", FollowStopped: "stopped",
		FollowRound: "round", Answer: "answer", Merge: "merge"}[m.Kind]
	scope := Scope(m.Asked)
	switch m.Kind {
	case Answer:
		return fmt.Sprintf("%s %s question %d", m.Owner, kind, m.Number)
	case Merge:
		return fmt.Sprintf("%s %s %s %s", m.Owner, kind, m.Item, m.Repo)
	case Work:
		return fmt.Sprintf("%s %s %s %s", m.Owner, kind, scope, m.Step)
	}
	return fmt.Sprintf("%s %s %s %s", m.Owner, kind, scope, m.Asked.Type)
}

// read gives the open moves of the log and those that its event settled.
func (l *moveLog) read(seq int64) (open, settled []string) {
	l.t.Helper()
	for _, m := range l.moves() {
		switch {
		case m.Settled == nil:
			open = append(open, words(m))
		case m.Settled.Seq == seq:
			settled = append(settled, words(m))
		}
	}
	slices.Sort(open)
	slices.Sort(settled)
	return open, settled
}

func sorted(lists ...[]string) []string {
	out := slices.Concat(lists...)
	slices.Sort(out)
	return out
}

func (l *moveLog) last() int64 { return l.events[len(l.events)-1].Seq }

// moveCase is one event of the log and what it settles. The words are written
// by hand from the roles and the table of the requirements.
type moveCase struct {
	name    string
	setup   func(l *moveLog)
	before  []string // open before the event, besides those beside
	event   func(l *moveLog)
	after   []string // open after it
	settled []string // settled by it
}

func TestPendingMoves(t *testing.T) {
	const (
		work     = "wf-spec work A design"
		itemDone = "orchestrator item A step.done"
		blocked  = "orchestrator item A step.blocked"
		reviewed = "orchestrator item A review.round"
	)
	assigned := func(l *moveLog) { l.assign("A", "wf-spec", "design") }
	done := func(l *moveLog) { assigned(l); l.step("wf-spec", "step.done", "A", "design") }
	stuck := func(l *moveLog) { assigned(l); l.step("wf-spec", "step.blocked", "A", "design") }
	diagnosed := func(l *moveLog) {
		l.assign("D", "wf-spec", "reproduction")
		l.step("wf-spec", "step.done", "D", "reproduction")
	}
	diagnosisBlocked := func(l *moveLog) {
		l.assign("D", "wf-spec", "reproduction")
		l.step("wf-spec", "step.blocked", "D", "reproduction")
	}
	roundStep := func(step, typ string) func(l *moveLog) {
		return func(l *moveLog) {
			l.assign("", "wf-tester", step)
			l.step("wf-tester", typ, "", step)
		}
	}
	integrationReview := func(severities ...string) func(l *moveLog) {
		return func(l *moveLog) {
			l.assign("", "wf-reviewer", "integration")
			l.review("", severities...)
		}
	}
	cases := []moveCase{
		// Work on a step.
		{"work, step.done", nil, nil, assigned, []string{work}, nil},
		{"work, result done", assigned, []string{work}, func(l *moveLog) { l.step("wf-spec", "step.done", "A", "design") },
			[]string{itemDone}, []string{work}},
		{"work, result blocked", assigned, []string{work}, func(l *moveLog) { l.step("wf-spec", "step.blocked", "A", "design") },
			[]string{blocked}, []string{work}},
		{"work, result paused", assigned, []string{work}, func(l *moveLog) { l.step("wf-spec", "step.paused", "A", "design") },
			[]string{"orchestrator item A step.paused"}, []string{work}},
		{"work, result review", func(l *moveLog) { l.assign("A", "wf-reviewer", "review") }, []string{"wf-reviewer work A review"},
			func(l *moveLog) { l.review("A") }, []string{reviewed}, []string{"wf-reviewer work A review"}},
		{"work, assigned again", assigned, []string{work}, func(l *moveLog) { l.assign("A", "wf-implementer", "design") },
			[]string{"wf-implementer work A design"}, []string{work}},
		{"work, dropped", func(l *moveLog) { assigned(l); l.decide("A") }, []string{work},
			func(l *moveLog) { l.put("wf-orchestrator", "item.dropped", "A", map[string]any{}, l.last()) },
			nil, []string{work}},
		{"work of a round step, result", func(l *moveLog) { l.assign("", "wf-tester", "test") },
			[]string{"wf-tester work test test"}, func(l *moveLog) { l.step("wf-tester", "step.done", "", "test") },
			[]string{"assistant round test step.done"}, []string{"wf-tester work test test"}},
		{"work, another item is assigned", assigned, []string{work}, func(l *moveLog) { l.assign("D", "wf-spec", "design") },
			[]string{work, "wf-spec work D design"}, nil},
		{"work, a note and a question", assigned, []string{work}, func(l *moveLog) {
			l.put("wf-spec", "note", "A", map[string]any{})
			l.ask("A", "assistant", true)
		}, []string{work, "assistant answer question 2"}, nil},

		// What follows for an item.
		{"item, next result", stuck, []string{blocked}, func(l *moveLog) { l.step("wf-spec", "step.done", "A", "design") },
			[]string{itemDone}, []string{blocked}},
		{"item, assigned", done, []string{itemDone}, func(l *moveLog) { l.assign("A", "wf-reviewer", "round0") },
			[]string{"wf-reviewer work A round0"}, []string{itemDone}},
		{"item, merge requested", done, []string{itemDone}, func(l *moveLog) { l.requestMerge("A", "one", "1111111") },
			[]string{"assistant merge A one"}, []string{itemDone}},
		{"item, merge done", func(l *moveLog) {
			assigned(l)
			l.requestMerge("A", "one", "1111111")
			l.step("wf-spec", "step.done", "A", "design")
		}, []string{itemDone, "assistant merge A one"}, func(l *moveLog) { l.merged("A", "one") },
			nil, []string{itemDone, "assistant merge A one"}},
		{"item, dropped", func(l *moveLog) { done(l); l.decide("") }, []string{itemDone},
			func(l *moveLog) { l.put("wf-orchestrator", "item.dropped", "A", map[string]any{}, l.last()) },
			nil, []string{itemDone}},
		{"item, a question about it", done, []string{itemDone}, func(l *moveLog) { l.ask("A", "assistant", true) },
			[]string{itemDone, "assistant answer question 2"}, nil},
		{"item, a decision about it", done, []string{itemDone}, func(l *moveLog) { l.decide("A") },
			[]string{itemDone}, nil},
		{"item, another item is assigned", done, []string{itemDone}, func(l *moveLog) { l.assign("D", "wf-spec", "design") },
			[]string{itemDone, "wf-spec work D design"}, nil},
		{"item, a finding closed", func(l *moveLog) { l.assign("A", "wf-reviewer", "review"); l.review("A", "blocker") },
			[]string{reviewed}, func(l *moveLog) { l.put("wf-reviewer", "finding.closed", "A", map[string]any{"finding": "1.1"}) },
			[]string{reviewed}, nil},

		// A diagnostic reports once.
		{"diagnostic done, a question about it", diagnosed, []string{"orchestrator item D step.done"},
			func(l *moveLog) { l.ask("D", "operator", false) },
			[]string{"assistant answer question 2"}, []string{"orchestrator item D step.done"}},
		{"diagnostic done, a decision about it", diagnosed, []string{"orchestrator item D step.done"},
			func(l *moveLog) { l.decide("D") }, nil, []string{"orchestrator item D step.done"}},
		{"diagnostic done, a decision about nothing", diagnosed, []string{"orchestrator item D step.done"},
			func(l *moveLog) { l.decide("") }, []string{"orchestrator item D step.done"}, nil},
		{"diagnostic done, a note", diagnosed, []string{"orchestrator item D step.done"},
			func(l *moveLog) { l.put("wf-spec", "note", "D", map[string]any{}) },
			[]string{"orchestrator item D step.done"}, nil},
		{"diagnostic done, another answer", func(l *moveLog) { diagnosed(l); l.ask("", "assistant", false) },
			[]string{"orchestrator item D step.done", "assistant answer question 2"}, func(l *moveLog) { l.answer(2) },
			[]string{"orchestrator item D step.done"}, []string{"assistant answer question 2"}},
		{"diagnostic done, assigned again", diagnosed, []string{"orchestrator item D step.done"},
			func(l *moveLog) { l.assign("D", "wf-spec", "reproduction") },
			[]string{"wf-spec work D reproduction"}, []string{"orchestrator item D step.done"}},
		{"diagnostic blocked, a question about it", diagnosisBlocked, []string{"orchestrator item D step.blocked"},
			func(l *moveLog) { l.ask("D", "operator", false) },
			[]string{"orchestrator item D step.blocked", "assistant answer question 2"}, nil},
		{"diagnostic blocked, a decision about it", diagnosisBlocked, []string{"orchestrator item D step.blocked"},
			func(l *moveLog) { l.decide("D") }, []string{"orchestrator item D step.blocked"}, nil},
		{"diagnostic blocked, a note", diagnosisBlocked, []string{"orchestrator item D step.blocked"},
			func(l *moveLog) { l.put("wf-spec", "note", "D", map[string]any{}) },
			[]string{"orchestrator item D step.blocked"}, nil},
		{"diagnostic blocked, a result", diagnosisBlocked, []string{"orchestrator item D step.blocked"},
			func(l *moveLog) { l.step("wf-spec", "step.done", "D", "reproduction") },
			[]string{"orchestrator item D step.done"}, []string{"orchestrator item D step.blocked"}},

		// A stopped integration or verify is the orchestrator's.
		{"integration blocked", func(l *moveLog) { l.assign("", "wf-implementer", "integration") },
			[]string{"wf-implementer work integration integration"},
			func(l *moveLog) { l.step("wf-implementer", "step.blocked", "", "integration") },
			[]string{"orchestrator stopped integration step.blocked"}, []string{"wf-implementer work integration integration"}},
		{"verify paused", func(l *moveLog) { l.assign("", "wf-tester", "verify") }, []string{"wf-tester work verify verify"},
			func(l *moveLog) { l.step("wf-tester", "step.paused", "", "verify") },
			[]string{"orchestrator stopped verify step.paused"}, []string{"wf-tester work verify verify"}},
		{"stopped, its result", roundStep("verify", "step.blocked"), []string{"orchestrator stopped verify step.blocked"},
			func(l *moveLog) { l.step("wf-tester", "step.done", "", "verify") },
			[]string{"assistant round verify step.done"}, []string{"orchestrator stopped verify step.blocked"}},
		{"stopped, assigned again", roundStep("verify", "step.blocked"), []string{"orchestrator stopped verify step.blocked"},
			func(l *moveLog) { l.assign("", "wf-tester", "verify") },
			[]string{"wf-tester work verify verify"}, []string{"orchestrator stopped verify step.blocked"}},
		{"stopped, delivered", func(l *moveLog) {
			assigned(l)
			l.requestMerge("A", "one", "1111111")
			l.merged("A", "one")
			roundStep("verify", "step.paused")(l)
		}, []string{work, "orchestrator stopped verify step.paused"}, func(l *moveLog) { l.delivered() },
			[]string{work}, []string{"orchestrator stopped verify step.paused"}},
		{"stopped, another round step is assigned", roundStep("integration", "step.blocked"),
			[]string{"orchestrator stopped integration step.blocked"},
			func(l *moveLog) { l.assign("", "wf-tester", "test") },
			[]string{"orchestrator stopped integration step.blocked", "wf-tester work test test"}, nil},

		// What follows for the round is the assistant's.
		{"test blocked", func(l *moveLog) { l.assign("", "wf-tester", "test") }, []string{"wf-tester work test test"},
			func(l *moveLog) { l.step("wf-tester", "step.blocked", "", "test") },
			[]string{"assistant round test step.blocked"}, []string{"wf-tester work test test"}},
		{"test paused", func(l *moveLog) { l.assign("", "wf-tester", "test") }, []string{"wf-tester work test test"},
			func(l *moveLog) { l.step("wf-tester", "step.paused", "", "test") },
			[]string{"assistant round test step.paused"}, []string{"wf-tester work test test"}},
		{"integration reviewed", func(l *moveLog) { l.assign("", "wf-reviewer", "integration") },
			[]string{"wf-reviewer work integration integration"}, func(l *moveLog) { l.review("", "blocker") },
			[]string{"assistant round integration review.round"}, []string{"wf-reviewer work integration integration"}},
		{"round, result of the same step", roundStep("test", "step.blocked"), []string{"assistant round test step.blocked"},
			func(l *moveLog) { l.step("wf-tester", "step.done", "", "test") },
			[]string{"assistant round test step.done"}, []string{"assistant round test step.blocked"}},
		{"round, the same step assigned", integrationReview("blocker"), []string{"assistant round integration review.round"},
			func(l *moveLog) { l.assign("", "wf-reviewer", "integration") },
			[]string{"wf-reviewer work integration integration"}, []string{"assistant round integration review.round"}},
		{"round, delivered", func(l *moveLog) {
			assigned(l)
			l.requestMerge("A", "one", "1111111")
			l.merged("A", "one")
			integrationReview("blocker")(l)
			roundStep("test", "step.done")(l)
		}, []string{work, "assistant round integration review.round", "assistant round test step.done"},
			func(l *moveLog) { l.delivered() }, []string{work},
			[]string{"assistant round integration review.round", "assistant round test step.done"}},
		{"done, another round step", roundStep("test", "step.done"), []string{"assistant round test step.done"},
			func(l *moveLog) { l.assign("", "wf-tester", "verify") },
			[]string{"wf-tester work verify verify"}, []string{"assistant round test step.done"}},
		{"done, another round step ends", func(l *moveLog) {
			l.assign("", "wf-tester", "verify")
			roundStep("test", "step.done")(l)
		}, []string{"wf-tester work verify verify", "assistant round test step.done"},
			func(l *moveLog) { l.step("wf-tester", "step.done", "", "verify") },
			[]string{"assistant round test step.done", "assistant round verify step.done"},
			[]string{"wf-tester work verify verify"}},
		{"clean review, another round step", integrationReview("minor", "nit"),
			[]string{"assistant round integration review.round"},
			func(l *moveLog) { l.assign("", "wf-tester", "verify") },
			[]string{"wf-tester work verify verify"}, []string{"assistant round integration review.round"}},
		{"blocker, another round step", integrationReview("blocker"), []string{"assistant round integration review.round"},
			func(l *moveLog) { l.assign("", "wf-tester", "test") },
			[]string{"assistant round integration review.round", "wf-tester work test test"}, nil},
		{"major, another round step", integrationReview("major"), []string{"assistant round integration review.round"},
			func(l *moveLog) { l.assign("", "wf-tester", "test") },
			[]string{"assistant round integration review.round", "wf-tester work test test"}, nil},
		{"blocked test, another round step", roundStep("test", "step.blocked"), []string{"assistant round test step.blocked"},
			func(l *moveLog) { l.assign("", "wf-tester", "verify") },
			[]string{"assistant round test step.blocked", "wf-tester work verify verify"}, nil},

		// The last blocker left, after and before another round step.
		{"left after the assignment", func(l *moveLog) {
			integrationReview("blocker")(l)
			l.assign("", "wf-tester", "verify")
		}, []string{"assistant round integration review.round", "wf-tester work verify verify"},
			func(l *moveLog) { l.leave("1.1") },
			[]string{"wf-tester work verify verify"}, []string{"assistant round integration review.round"}},
		{"closed after the assignment", func(l *moveLog) {
			integrationReview("blocker")(l)
			l.assign("", "wf-tester", "verify")
		}, []string{"assistant round integration review.round", "wf-tester work verify verify"},
			func(l *moveLog) { l.closeFinding("1.1") },
			[]string{"wf-tester work verify verify"}, []string{"assistant round integration review.round"}},
		{"one of two left", func(l *moveLog) {
			integrationReview("blocker", "major")(l)
			l.assign("", "wf-tester", "verify")
		}, []string{"assistant round integration review.round", "wf-tester work verify verify"},
			func(l *moveLog) { l.leave("1.1") },
			[]string{"assistant round integration review.round", "wf-tester work verify verify"}, nil},
		{"left before the assignment", func(l *moveLog) { integrationReview("blocker")(l); l.leave("1.1") },
			[]string{"assistant round integration review.round"},
			func(l *moveLog) { l.assign("", "wf-tester", "verify") },
			[]string{"wf-tester work verify verify"}, []string{"assistant round integration review.round"}},
		{"left, the other step assigned before the review", func(l *moveLog) {
			l.assign("", "wf-reviewer", "integration")
			l.assign("", "wf-tester", "test")
			l.review("", "blocker")
		}, []string{"assistant round integration review.round", "wf-tester work test test"},
			func(l *moveLog) { l.leave("1.1") },
			[]string{"assistant round integration review.round", "wf-tester work test test"}, nil},
		{"then the next assignment", func(l *moveLog) {
			l.assign("", "wf-reviewer", "integration")
			l.assign("", "wf-tester", "test")
			l.review("", "blocker")
			l.leave("1.1")
		}, []string{"assistant round integration review.round", "wf-tester work test test"},
			func(l *moveLog) { l.assign("", "wf-tester", "verify") },
			[]string{"wf-tester work test test", "wf-tester work verify verify"},
			[]string{"assistant round integration review.round"}},
		{"left, no other step ever", integrationReview("blocker"), []string{"assistant round integration review.round"},
			func(l *moveLog) { l.leave("1.1") },
			[]string{"assistant round integration review.round"}, nil},

		// A later result of the item answers the one before it, of any kind. A
		// blocked or paused step stays open, so it can end again.
		{"blocked, then paused", stuck, []string{blocked},
			func(l *moveLog) { l.step("wf-spec", "step.paused", "A", "design") },
			[]string{"orchestrator item A step.paused"}, []string{blocked}},
		{"paused, then blocked", func(l *moveLog) { assigned(l); l.step("wf-spec", "step.paused", "A", "design") },
			[]string{"orchestrator item A step.paused"},
			func(l *moveLog) { l.step("wf-spec", "step.blocked", "A", "design") },
			[]string{blocked}, []string{"orchestrator item A step.paused"}},
		{"blocked review, then its round", func(l *moveLog) {
			l.assign("A", "wf-reviewer", "review")
			l.step("wf-reviewer", "step.blocked", "A", "review")
		}, []string{blocked}, func(l *moveLog) { l.review("A") }, []string{reviewed}, []string{blocked}},

		// An assignment of an item says nothing on a round step.
		{"round step done, an item is assigned", roundStep("integration", "step.done"),
			[]string{"assistant round integration step.done"}, assigned,
			[]string{work, "assistant round integration step.done"}, nil},
		// Only the blockers and majors of that review keep it.
		{"blocker left beside a minor, another round step", func(l *moveLog) {
			integrationReview("blocker", "minor")(l)
			l.leave("1.1")
		}, []string{"assistant round integration review.round"},
			func(l *moveLog) { l.assign("", "wf-tester", "test") },
			[]string{"wf-tester work test test"}, []string{"assistant round integration review.round"}},
		// A question or a decision answers only a diagnostic that reported.
		{"paused diagnostic, asked and decided about", func(l *moveLog) {
			l.assign("D", "wf-spec", "reproduction")
			l.step("wf-spec", "step.paused", "D", "reproduction")
		}, []string{"orchestrator item D step.paused"},
			func(l *moveLog) { l.ask("D", "assistant", false); l.decide("D") },
			[]string{"orchestrator item D step.paused", "assistant answer question 2"}, nil},

		// Questions.
		{"answer", func(l *moveLog) { l.ask("A", "operator", false) }, []string{"assistant answer question 2"},
			func(l *moveLog) { l.answer(2) }, nil, []string{"assistant answer question 2"}},
		{"another answer", func(l *moveLog) { l.ask("A", "operator", true); l.ask("A", "assistant", true) },
			[]string{"assistant answer question 2", "assistant answer question 3"}, func(l *moveLog) { l.answer(3) },
			[]string{"assistant answer question 2"}, []string{"assistant answer question 3"}},

		// Merges.
		{"merge asked twice", func(l *moveLog) { l.requestMerge("A", "one", "1111111") },
			[]string{"assistant merge A one"}, func(l *moveLog) { l.requestMerge("A", "one", "4444444") },
			[]string{"assistant merge A one"}, nil},
		{"merge done in one repository", func(l *moveLog) {
			l.requestMerge("A", "one", "1111111")
			l.requestMerge("A", "two", "1111111")
		}, []string{"assistant merge A one", "assistant merge A two"}, func(l *moveLog) { l.merged("A", "one") },
			[]string{"assistant merge A two"}, []string{"assistant merge A one"}},
		{"merge, assigned again", func(l *moveLog) {
			l.requestMerge("A", "one", "1111111")
			l.requestMerge("A", "two", "1111111")
		}, []string{"assistant merge A one", "assistant merge A two"}, assigned,
			[]string{work}, []string{"assistant merge A one", "assistant merge A two"}},
		{"merge asked again after a reassignment", func(l *moveLog) {
			l.requestMerge("A", "one", "1111111")
			assigned(l)
		}, []string{work}, func(l *moveLog) { l.requestMerge("A", "one", "4444444") },
			[]string{work, "assistant merge A one"}, nil},
		{"merge, dropped", func(l *moveLog) { l.requestMerge("A", "one", "1111111"); l.decide("A") },
			[]string{"assistant merge A one"},
			func(l *moveLog) { l.put("wf-orchestrator", "item.dropped", "A", map[string]any{}, l.last()) },
			nil, []string{"assistant merge A one"}},
		{"merge, another item", func(l *moveLog) {
			l.requestMerge("A", "one", "1111111")
			l.requestMerge("D", "one", "1111111")
		}, []string{"assistant merge A one", "assistant merge D one"}, func(l *moveLog) { l.merged("D", "one") },
			[]string{"assistant merge A one"}, []string{"assistant merge D one"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newMoveLog(t)
			if c.setup != nil {
				c.setup(l)
			}
			open, _ := l.read(0)
			if want := sorted(beside, c.before); !slices.Equal(open, want) {
				t.Fatalf("open before:\n%q\nwant:\n%q", open, want)
			}
			c.event(l)
			open, settled := l.read(l.last())
			if want := sorted(beside, c.after); !slices.Equal(open, want) {
				t.Errorf("open after:\n%q\nwant:\n%q", open, want)
			}
			if want := sorted(c.settled); !slices.Equal(settled, want) {
				t.Errorf("settled:\n%q\nwant:\n%q", settled, want)
			}
		})
	}

	// Work is its holder's by name, also when that name is a role.
	t.Run("work of an agent named like a role", func(t *testing.T) {
		l := newMoveLog(t)
		l.assign("A", Orchestrator, "design")
		moves := l.moves()
		m := moves[len(moves)-1]
		if !m.For(Orchestrator, "") || m.For("wf-orchestrator", Orchestrator) {
			t.Errorf("the work of the agent %q: its own %v, the orchestrator's %v", m.Owner,
				m.For(Orchestrator, ""), m.For("wf-orchestrator", Orchestrator))
		}
	})
}
