package board

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func same(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := json.MarshalIndent(got, "", "  ")
		w, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("got %s\nwant %s", g, w)
	}
}

func TestEventLog_R7_AC2_ItemsInTheOrderTheyWereAdded(t *testing.T) {
	j := newJournal(t)
	j.must(
		in("item.added", "B", `{"title":"Second","kind":"maintenance","source":"q.2","worktrees":[{"repo":"r","path":"wt/r/lint","branch":"lint","base":"origin/main"}]}`),
		in("item.added", "A", `{"title":"First","kind":"feature","feature":"event-log","source":"design","scope":"the log","worktrees":[{"repo":"r","path":"wt/r/event-log","branch":"event-log","base":"origin/main"},{"repo":"s","path":"wt/s/event-log","branch":"event-log","base":"main"}]}`),
	)
	if len(j.s.Items) != 2 {
		t.Fatalf("%d items", len(j.s.Items))
	}
	same(t, *j.s.Items[0], Item{ID: "B", Title: "Second", Kind: "maintenance", Source: "q.2",
		Worktrees: []Worktree{{Repo: "r", Path: "wt/r/lint", Branch: "lint", Base: "origin/main"}}, Phase: "queued"})
	same(t, *j.s.Items[1], Item{ID: "A", Title: "First", Kind: "feature", Feature: "event-log", Source: "design", Scope: "the log",
		Worktrees: []Worktree{
			{Repo: "r", Path: "wt/r/event-log", Branch: "event-log", Base: "origin/main"},
			{Repo: "s", Path: "wt/s/event-log", Branch: "event-log", Base: "main"},
		}, Phase: "queued"})
}

func TestEventLog_R7_AC3_OpenStep(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"))
	item := j.s.Items[0]
	if item.Step != nil {
		t.Fatalf("step = %+v before any assignment", item.Step)
	}
	j.at = "2026-12-07T09:00:00.000Z"
	j.must(in("item.assigned", "A", `{"to":"wf-spec","step":"design","on":"design"}`)) // seq 3
	j.at = "2026-12-07T09:05:00.000Z"
	want := Step{Step: "design", On: "design", Holder: "wf-spec", Seq: 3, At: "2026-12-07T09:00:00.000Z", Status: "working"}
	same(t, *item.Step, want)
	j.must(in("step.blocked", "A", `{"step":"design","reason":"r"}`))
	want.Status = "blocked"
	same(t, *item.Step, want)
	j.must(in("step.paused", "A", `{"step":"design"}`))
	want.Status = "paused"
	same(t, *item.Step, want)
	j.must(done("A", "design"))
	if item.Step != nil {
		t.Fatalf("step = %+v after step.done", item.Step)
	}
}

func TestEventLog_R7_AC4_LastClosedStep(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), assigned("A", "design"))
	j.at = "2026-12-07T09:00:00.000Z"
	j.must(by("wf-spec", in("step.done", "A", `{"step":"design","commits":{"walden-factory":"66fed9d"}}`))) // seq 4
	item := j.s.Items[0]
	same(t, *item.LastDone, Done{Step: "design", Actor: "wf-spec", Commits: map[string]string{"walden-factory": "66fed9d"},
		Seq: 4, At: "2026-12-07T09:00:00.000Z"})

	j.must(in("item.assigned", "A", `{"to":"wf-reviewer","step":"round0"}`))
	j.at = "2026-12-07T09:30:00.000Z"
	j.must(by("wf-reviewer", reviewed("A", "0", "design", "[]", ""))) // seq 6
	if item.Step != nil {
		t.Fatalf("step = %+v after the round", item.Step)
	}
	same(t, *item.LastDone, Done{Step: "round0", Actor: "wf-reviewer", Commits: map[string]string{"r": "0123abc"},
		Seq: 6, At: "2026-12-07T09:30:00.000Z"})
}

func TestEventLog_R7_AC5_RoundsAndFindings(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), assigned("A", "round0"))
	j.at = "2026-12-07T09:00:00.000Z"
	first := j.must(in("review.round", "A", `{"round":0,"on":"design","commits":{"r":"66fed9d"},"findings":[
		{"severity":"major","owner":"wf-spec","place":"design.md:3","title":"one","detail":"more"},
		{"severity":"nit","owner":"wf-spec","place":"design.md:9","title":"two"}]}`))
	closing := j.must(in("finding.closed", "A", `{"finding":"0.1"}`))
	j.must(assigned("A", "round0"))
	second := j.must(in("review.round", "A", `{"round":0,"delta":true,"on":"design","commits":{"r":"8e20abf"},
		"findings":[{"severity":"minor","owner":"wf-spec","place":"p","title":"three"}],"closes":["0.2"]}`))
	j.must(in("finding.left", "A", `{"finding":"0.3","reason":"not worth it"}`))

	item := j.s.Items[0]
	same(t, item.Rounds, []Round{
		{Seq: first, Round: 0, On: "design", Commits: map[string]string{"r": "66fed9d"},
			Counts: Counts{Major: 1, Nit: 1}, At: "2026-12-07T09:00:00.000Z"},
		{Seq: second, Round: 0, Delta: true, On: "design", Commits: map[string]string{"r": "8e20abf"},
			Counts: Counts{Minor: 1}, At: "2026-12-07T09:00:00.000Z"},
	})
	same(t, item.Findings, []*Finding{
		{ID: "0.1", Severity: "major", Owner: "wf-spec", Place: "design.md:3", Title: "one", Detail: "more",
			State: "closed", ClosedBy: closing},
		{ID: "0.2", Severity: "nit", Owner: "wf-spec", Place: "design.md:9", Title: "two", State: "closed", ClosedBy: second},
		{ID: "0.3", Severity: "minor", Owner: "wf-spec", Place: "p", Title: "three", State: "left", Reason: "not worth it"},
	})
}

func TestEventLog_R7_AC6_Questions(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"))
	j.at = "2026-12-07T09:00:00.000Z"
	j.must(in("question.asked", "A", `{"audience":"operator","blocking":true,"question":"Merge?","options":["yes","no"],
		"recommended":"yes","reason":"it is ready","risk":"low","waiting":"item B","default":"yes"}`))
	j.must(in("question.asked", "", `{"audience":"assistant","blocking":false,"question":"Push?"}`))
	open := Question{Number: 1, Item: "A", Audience: "operator", Blocking: true, Question: "Merge?",
		Options: []string{"yes", "no"}, Recommended: "yes", Reason: "it is ready", Risk: "low", Waiting: "item B",
		Default: "yes", Asked: "2026-12-07T09:00:00.000Z"}
	same(t, *j.s.Questions[0], open)

	j.at = "2026-12-07T10:00:00.000Z"
	j.must(by("assistant", in("question.answered", "", `{"number":1,"answer":"yes, merge","by":"operator","changed":true}`)))
	open.Answer, open.By, open.Carrier, open.Answered, open.Changed =
		"yes, merge", "operator", "assistant", "2026-12-07T10:00:00.000Z", true
	same(t, *j.s.Questions[0], open)
	same(t, *j.s.Questions[1], Question{Number: 2, Audience: "assistant", Question: "Push?", Asked: "2026-12-07T09:00:00.000Z"})
}

func TestEventLog_R7_AC7_Decisions(t *testing.T) {
	j := newJournal(t)
	j.at = "2026-12-07T09:00:00.000Z"
	j.must(in("decision", "", `{"decision":"two rounds","by":"operator"}`), asked(""))
	j.at = "2026-12-07T10:00:00.000Z"
	j.must(by("assistant", in("question.answered", "", `{"number":1,"answer":"go","by":"assistant"}`)))
	same(t, j.s.Decisions, []Decision{
		{At: "2026-12-07T09:00:00.000Z", By: "operator", Text: "two rounds"},
		{At: "2026-12-07T10:00:00.000Z", By: "assistant", Question: 1, Text: "go"},
	})
}

func TestEventLog_R7_AC8_ApprovalsAndMerges(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), assigned("A", "round0"))
	round := j.must(reviewed("A", "0", "design", "[]", ""))
	j.at = "2026-12-07T09:00:00.000Z"
	approved := j.must(ref(round, approval("A", "design")))
	requested := j.must(in("merge.requested", "A",
		`{"repo":"r","branch":"event-log","commit":"0123abc","against":"4567def","tree":"0123456789012345678901234567890123456789","conflicts":["a.go"]}`))
	merged := j.must(in("merge.done", "A",
		`{"repo":"r","commit":"89abcde","tree":"9876543210987654321098765432109876543210","as_predicted":true}`))
	item := j.s.Items[0]
	same(t, item.Approvals, []Approval{{Seq: approved, At: "2026-12-07T09:00:00.000Z", Feature: "f", Phase: "design",
		Commits: map[string]string{"r": "0123abc"}, Walden: "approved", Ref: round}})
	same(t, item.Merges, []Merge{
		{Seq: requested, At: "2026-12-07T09:00:00.000Z", Repo: "r", Branch: "event-log", Commit: "0123abc",
			Against: "4567def", Tree: "0123456789012345678901234567890123456789", Conflicts: []string{"a.go"}},
		{Seq: merged, At: "2026-12-07T09:00:00.000Z", Done: true, Repo: "r", Commit: "89abcde",
			Tree: "9876543210987654321098765432109876543210", AsPredicted: true},
	})
}

func TestEventLog_R7_AC9_RoundStatus(t *testing.T) {
	j := newJournal(t)
	check := func(status string, last int64) {
		t.Helper()
		if j.s.Status != status || j.s.LastSeq != last {
			t.Fatalf("status %q, last seq %d, want %q, %d", j.s.Status, j.s.LastSeq, status, last)
		}
	}
	if j.s.Round != "wf-test" || j.s.Format != 1 || j.s.Version != "0.4.0" {
		t.Fatalf("round %q, format %d, version %q", j.s.Round, j.s.Format, j.s.Version)
	}
	check("open", 1)
	j.must(bare("round.hold"))
	check("held", 2)
	j.must(bare("round.resume"))
	check("open", 3)
	j.at = "2026-12-07T09:00:00.000Z"
	j.must(bare("round.closed"))
	check("closed", 4)
	if j.s.LastAt != "2026-12-07T09:00:00.000Z" {
		t.Fatalf("last time %q", j.s.LastAt)
	}
}

func TestEventLog_R7_AC10_ABadEventGivesNoState(t *testing.T) {
	note := Event{Seq: 2, At: at0, Actor: "wf-test", Type: "note", Data: json.RawMessage(`{}`)}
	bad := done("Z", "design")
	bad.Seq, bad.At = 3, at0
	after := note
	after.Seq = 4
	s, err := Fold([]Event{opened(1), note, bad, after})
	var e *Error
	if s != nil || !errors.As(err, &e) {
		t.Fatalf("Fold = %v, %v, want a refusal and no state", s, err)
	}
	if e.Seq != 3 || e.Field != "item" || e.Error() != `seq 3: item: no item.added added item "Z"` {
		t.Fatalf("error = %q (seq %d)", e, e.Seq)
	}
}

func TestEventLog_R7_AC11_RoundSteps(t *testing.T) {
	j := newJournal(t)
	j.must(in("item.assigned", "", `{"to":"wf-reviewer","step":"integration"}`))
	j.at = "2026-12-07T09:00:00.000Z"
	round := j.must(by("wf-reviewer", reviewed("", "1", "code", findingsOf("major"), "")))
	assignment := j.must(in("item.assigned", "", `{"to":"wf-tester","step":"test"}`))

	integration := j.s.RoundSteps["integration"]
	if integration.Step != nil {
		t.Fatalf("open step %+v", integration.Step)
	}
	same(t, *integration.LastDone, Done{Step: "integration", Actor: "wf-reviewer",
		Commits: map[string]string{"r": "0123abc"}, Seq: round, At: "2026-12-07T09:00:00.000Z"})
	same(t, integration.Rounds, []Round{{Seq: round, Round: 1, On: "code", Commits: map[string]string{"r": "0123abc"},
		Counts: Counts{Major: 1}, At: "2026-12-07T09:00:00.000Z"}})
	same(t, integration.Findings, []*Finding{{ID: "1.1", Round: 1, Severity: "major", Owner: "wf-spec", Place: "a.go:1",
		Title: "t", State: "open"}})
	same(t, *j.s.RoundSteps["test"].Step, Step{Step: "test", Holder: "wf-tester", Seq: assignment,
		At: "2026-12-07T09:00:00.000Z", Status: "working"})
	if len(j.s.Items) != 0 {
		t.Fatalf("%d items", len(j.s.Items))
	}
}

func TestEventLog_R7_AC11_IntegrationStepDone(t *testing.T) {
	j := newJournal(t)
	j.must(in("item.assigned", "", `{"to":"wf-reviewer","step":"integration"}`))
	j.at = "2026-12-07T09:00:00.000Z"
	round := j.must(by("wf-reviewer", reviewed("", "1", "code", findingsOf("major"), "")))
	testAssign := j.must(in("item.assigned", "", `{"to":"wf-tester","step":"test"}`))

	j.at = "2026-12-07T09:15:00.000Z"
	j.must(in("item.assigned", "", `{"to":"wf-implementer","step":"integration"}`))
	j.at = "2026-12-07T09:30:00.000Z"
	doneSeq := j.must(by("wf-implementer", in("step.done", "", `{"step":"integration","commits":{"walden-factory":"8e20abf"}}`)))

	integration := j.s.RoundSteps["integration"]
	if integration.Step != nil {
		t.Fatalf("open step %+v, want nil", integration.Step)
	}
	same(t, *integration.LastDone, Done{
		Step:    "integration",
		Actor:   "wf-implementer",
		Commits: map[string]string{"walden-factory": "8e20abf"},
		Seq:     doneSeq,
		At:      "2026-12-07T09:30:00.000Z",
	})
	same(t, integration.Rounds, []Round{{
		Seq:     round,
		Round:   1,
		On:      "code",
		Commits: map[string]string{"r": "0123abc"},
		Counts:  Counts{Major: 1},
		At:      "2026-12-07T09:00:00.000Z",
	}})
	same(t, integration.Findings, []*Finding{{
		ID:       "1.1",
		Round:    1,
		Severity: "major",
		Owner:    "wf-spec",
		Place:    "a.go:1",
		Title:    "t",
		State:    "open",
	}})
	same(t, *j.s.RoundSteps["test"].Step, Step{
		Step:   "test",
		Holder: "wf-tester",
		Seq:    testAssign,
		At:     "2026-12-07T09:00:00.000Z",
		Status: "working",
	})
	if len(j.s.Items) != 0 {
		t.Fatalf("%d items, want 0", len(j.s.Items))
	}
}

func TestEventLog_R7_AC11_VerifyIndependentOfIntegration(t *testing.T) {
	j := newJournal(t)
	j.at = "2026-12-07T09:00:00.000Z"
	intAssign := j.must(in("item.assigned", "", `{"to":"wf-reviewer","step":"integration"}`))
	j.at = "2026-12-07T09:05:00.000Z"
	j.must(in("item.assigned", "", `{"to":"wf-implementer","step":"verify"}`))
	j.at = "2026-12-07T09:20:00.000Z"
	doneSeq := j.must(by("wf-implementer", in("step.done", "", `{"step":"verify","commits":{"walden-factory":"8e20abf"}}`)))

	verify := j.s.RoundSteps["verify"]
	if verify.Step != nil {
		t.Fatalf("verify open step = %+v, want nil", verify.Step)
	}
	same(t, *verify.LastDone, Done{
		Step:    "verify",
		Actor:   "wf-implementer",
		Commits: map[string]string{"walden-factory": "8e20abf"},
		Seq:     doneSeq,
		At:      "2026-12-07T09:20:00.000Z",
	})
	same(t, *j.s.RoundSteps["integration"].Step, Step{
		Step:   "integration",
		Holder: "wf-reviewer",
		Seq:    intAssign,
		At:     "2026-12-07T09:00:00.000Z",
		Status: "working",
	})
	if len(j.s.Items) != 0 {
		t.Fatalf("%d items, want 0", len(j.s.Items))
	}
}
