package board

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestEventLog_R4_AC5_ItemGivenOrMissing(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), asked("A"))
	accepted(t, j.add(in("decision", "A", `{"decision":"d","by":"operator"}`)))
	refused(t, j.add(in("question.answered", "A", `{"number":1,"answer":"yes","by":"operator"}`)), "item")
	j.must(assigned("A", "design"))
	refused(t, j.add(done("", "design")), "item")
}

func TestEventLog_R5_AC1_ItemNeverAdded(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"))
	for _, e := range []Event{done("Z", "design"), noted("Z"), assigned("Z", "design")} {
		err := j.add(e)
		refused(t, err, "item")
		if !strings.Contains(err.Error(), `"Z"`) {
			t.Fatalf("error %q does not name Z", err)
		}
	}
	accepted(t, j.add(added("Z")))
}

func TestEventLog_R5_AC2_ItemAddedTwice(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"))
	refused(t, j.add(added("A")), "item")
}

func TestEventLog_R5_AC3_RefToNoEarlierEvent(t *testing.T) {
	j := newJournal(t)
	j.must(noted(""), noted(""), noted(""), noted("")) // seq 1 to 5
	refused(t, j.add(ref(9, noted(""))), "ref")
	refused(t, j.add(ref(6, noted(""))), "ref")
	refused(t, j.add(ref(0, noted(""))), "ref")
	accepted(t, j.add(ref(5, noted(""))))
}

func TestEventLog_R5_AC4_DroppedNeedsADecision(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), added("B"))
	note := j.must(noted(""))
	decision := j.must(decided())
	j.must(asked(""))
	answer := j.must(answered("1"))
	refused(t, j.add(in("item.dropped", "A", "")), "ref")
	refused(t, j.add(ref(note, in("item.dropped", "A", ""))), "ref")
	accepted(t, j.add(ref(decision, in("item.dropped", "A", ""))))
	accepted(t, j.add(ref(answer, in("item.dropped", "B", ""))))
}

func TestEventLog_R5_AC5_StepIsNotTheOpenOne(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"))
	refused(t, j.add(done("A", "design")), "data.step")
	j.must(assigned("A", "design"))
	refused(t, j.add(done("A", "tasks")), "data.step")
	refused(t, j.add(in("step.blocked", "A", `{"step":"tasks","reason":"r"}`)), "data.step")
	refused(t, j.add(in("step.paused", "A", `{"step":"tasks"}`)), "data.step")
	accepted(t, j.add(done("A", "design")))
	refused(t, j.add(done("A", "design")), "data.step")

	// A round step is a scope of its own; a blocked step stays open.
	refused(t, j.add(done("", "test")), "data.step")
	j.must(assigned("", "test"), in("step.blocked", "", `{"step":"test","reason":"r"}`),
		in("step.paused", "", `{"step":"test"}`), done("", "test"))
	refused(t, j.add(done("", "test")), "data.step")
}

func TestEventLog_R5_AC6_DroppedItem(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"))
	decision := j.must(decided())
	j.must(ref(decision, in("item.dropped", "A", "")))
	refused(t, j.add(assigned("A", "design")), "item")
	refused(t, j.add(asked("A")), "item")
	refused(t, j.add(ref(decision, in("item.dropped", "A", ""))), "item")
	accepted(t, j.add(noted("A")))
	accepted(t, j.add(in("signal", "A", `{"fact":"f","source":"s"}`)))
}

func TestEventLog_R5_AC7_FindingNotOpen(t *testing.T) {
	j := newJournal(t)
	closed := func(item, id string) Event { return in("finding.closed", item, `{"finding":"`+id+`"}`) }
	left := func(item, id string) Event { return in("finding.left", item, `{"finding":"`+id+`","reason":"r"}`) }
	j.must(added("A"), added("B"), assigned("A", "round0"), reviewed("A", "0", "design", findingsOf("minor", "nit"), ""))
	refused(t, j.add(closed("A", "0.9")), "data.finding")
	refused(t, j.add(closed("B", "0.1")), "data.finding")
	refused(t, j.add(closed("", "0.1")), "data.finding")
	accepted(t, j.add(closed("A", "0.1")))
	refused(t, j.add(closed("A", "0.1")), "data.finding")
	refused(t, j.add(left("A", "0.1")), "data.finding")

	j.must(assigned("A", "round0"))
	refused(t, j.add(reviewed("A", "0", "design", "[]", `,"closes":["0.1"]`)), "data.closes")
	refused(t, j.add(reviewed("A", "0", "design", "[]", `,"closes":["0.2","0.2"]`)), "data.closes")
	j.must(left("A", "0.2"))
	refused(t, j.add(closed("A", "0.2")), "data.finding")
	refused(t, j.add(reviewed("A", "0", "design", "[]", `,"closes":["0.2"]`)), "data.closes")

	// The findings of the review of the integration have no item.
	j.must(assigned("", "integration"), reviewed("", "1", "code", findingsOf("major"), ""))
	refused(t, j.add(closed("A", "1.1")), "data.finding")
	accepted(t, j.add(closed("", "1.1")))
}

func TestEventLog_R5_AC8_QuestionNotOpen(t *testing.T) {
	j := newJournal(t)
	j.must(asked(""), asked(""), asked(""))
	refused(t, j.add(answered("4")), "data.number")
	refused(t, j.add(answered("0")), "data.number")
	accepted(t, j.add(answered("2")))
	refused(t, j.add(answered("2")), "data.number")
}

func TestEventLog_R5_AC9_ApprovalRestsOnItsRound0(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), added("B"))
	ofB := j.must(assigned("B", "round0"), reviewed("B", "0", "design", "[]", ""))
	round1 := j.must(assigned("A", "review"), reviewed("A", "1", "design", "[]", ""))
	onTasks := j.must(assigned("A", "round0"), reviewed("A", "0", "tasks", "[]", ""))
	onDesign := j.must(assigned("A", "round0"), reviewed("A", "0", "design", "[]", ""))
	note := j.must(noted("A"))
	for _, wrong := range []int64{ofB, round1, onTasks, note} {
		refused(t, j.add(ref(wrong, approval("A", "design"))), "ref")
	}
	refused(t, j.add(ref(onDesign, approval("A", "requirements"))), "ref")
	accepted(t, j.add(ref(onDesign, approval("A", "design"))))
}

func TestEventLog_R5_AC10_MergeWithoutARequest(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), assigned("A", "review"))
	refused(t, j.add(mergeDone("A")), "type")
	j.must(mergeRequested("A"))
	accepted(t, j.add(mergeDone("A")))
	// A second repository of the same request.
	accepted(t, j.add(mergeDone("A")))
	j.must(mergeRequested("A"), assigned("A", "fixes"))
	refused(t, j.add(mergeDone("A")), "type")
}

func TestEventLog_R5_AC11_HoldAndResume(t *testing.T) {
	j := newJournal(t)
	refused(t, j.add(bare("round.resume")), "type")
	j.must(bare("round.hold"))
	refused(t, j.add(bare("round.hold")), "type")
	j.must(bare("round.resume"), bare("round.hold"), bare("round.resume"))
	refused(t, j.add(bare("round.resume")), "type")
}

func TestEventLog_R5_AC12_DesignAndTasksApprovalNeedARef(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"))
	refused(t, j.add(approval("A", "design")), "ref")
	refused(t, j.add(approval("A", "tasks")), "ref")
	accepted(t, j.add(approval("A", "requirements")))
}

func TestEventLog_R5_AC13_ReviewStepClosesWithItsRound(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"))
	for _, step := range []string{"round0", "review", "delta"} {
		j.must(assigned("A", step))
		err := j.add(done("A", step))
		refused(t, err, "data.step")
		if !strings.Contains(err.Error(), "review.round") {
			t.Fatalf("step %q: error %q does not name review.round", step, err)
		}
	}
}

func TestEventLog_R5_AC13_DoneIntegration(t *testing.T) {
	for _, step := range []string{"round0", "review", "delta"} {
		if !ReviewStep(step) {
			t.Fatalf("ReviewStep(%q) = false, want true", step)
		}
	}
	for _, step := range []string{"integration", "test"} {
		if ReviewStep(step) {
			t.Fatalf("ReviewStep(%q) = true, want false", step)
		}
	}

	j := newJournal(t)
	j.must(added("A"))
	for _, step := range []string{"round0", "review", "delta"} {
		j.must(assigned("A", step))
		err := j.add(done("A", step))
		refused(t, err, "data.step")
		if !strings.Contains(err.Error(), "review.round") {
			t.Fatalf("step %q: error %q does not name review.round", step, err)
		}
	}

	for _, step := range []string{"integration", "test"} {
		j.must(assigned("", step))
		accepted(t, j.add(done("", step)))
		if got := j.s.RoundSteps[step].Step; got != nil {
			t.Fatalf("RoundSteps[%q].Step = %+v, want nil", step, got)
		}
		refused(t, j.add(done("", step)), "data.step")
	}
}

func TestEventLog_R5_AC13_DoneVerify(t *testing.T) {
	j := newJournal(t)
	j.must(assigned("", "verify"))
	accepted(t, j.add(done("", "verify")))
	if got := j.s.RoundSteps["verify"].Step; got != nil {
		t.Fatalf("RoundSteps[%q].Step = %+v, want nil", "verify", got)
	}
	refused(t, j.add(done("", "verify")), "data.step")
}

func TestEventLog_R5_AC14_ReviewRefusedOnVerify(t *testing.T) {
	j := newJournal(t)
	roundInt := reviewed("", "1", "code", "[]", "")
	checkNoOpenReview := func(err error) {
		t.Helper()
		refused(t, err, "item")
		if !strings.Contains(err.Error(), "has no open review step") {
			t.Fatalf("error %q does not say %q", err, "has no open review step")
		}
	}

	j.must(assigned("", "verify"))
	checkNoOpenReview(j.add(roundInt))

	j.must(assigned("", "integration"), done("", "integration"))
	checkNoOpenReview(j.add(roundInt))

	j.must(assigned("", "integration"))
	accepted(t, j.add(roundInt))
	checkNoOpenReview(j.add(roundInt))
}

func TestEventLog_R5_AC14_ReviewAfterIntegrationDone(t *testing.T) {
	j := newJournal(t)
	roundA := reviewed("A", "1", "code", "[]", "")
	roundInt := reviewed("", "1", "code", "[]", "")
	checkNoOpenReview := func(err error) {
		t.Helper()
		refused(t, err, "item")
		if !strings.Contains(err.Error(), "has no open review step") {
			t.Fatalf("error %q does not say %q", err, "has no open review step")
		}
	}

	j.must(added("A"))
	checkNoOpenReview(j.add(roundA))
	j.must(assigned("A", "implementation"))
	checkNoOpenReview(j.add(roundA))
	j.must(assigned("A", "review"))
	accepted(t, j.add(roundA))
	j.must(assigned("A", "delta"))
	accepted(t, j.add(roundA))

	// Round-scoped review.round (no item).
	checkNoOpenReview(j.add(roundInt))
	j.must(assigned("", "test"))
	checkNoOpenReview(j.add(roundInt))
	j.must(assigned("", "integration"), done("", "integration"))
	checkNoOpenReview(j.add(roundInt))
	j.must(assigned("", "integration"))
	accepted(t, j.add(roundInt))
	checkNoOpenReview(j.add(roundInt))
}

func TestEventLog_R5_AC15_IntegrationRound0Refused(t *testing.T) {
	j := newJournal(t)
	j.must(assigned("", "integration"))
	refused(t, j.add(reviewed("", "0", "code", "[]", "")), "data.round")
	accepted(t, j.add(reviewed("", "1", "code", "[]", "")))
}

func TestEventLog_R5_AC14_RoundNeedsAnOpenReviewStep(t *testing.T) {
	j := newJournal(t)
	round := reviewed("A", "1", "code", "[]", "")
	j.must(added("A"))
	refused(t, j.add(round), "item")
	j.must(assigned("A", "implementation"))
	refused(t, j.add(round), "item")
	j.must(assigned("A", "review"))
	accepted(t, j.add(round))
	refused(t, j.add(round), "item")
	j.must(assigned("A", "delta"))
	accepted(t, j.add(round))

	refused(t, j.add(reviewed("", "1", "code", "[]", "")), "item")
	j.must(assigned("", "test"))
	refused(t, j.add(reviewed("", "1", "code", "[]", "")), "item")
	j.must(assigned("", "integration"))
	accepted(t, j.add(reviewed("", "1", "code", "[]", "")))
}

func TestEventLog_R5_AC15_Round0ExactlyForStepRound0(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), assigned("A", "round0"))
	refused(t, j.add(reviewed("A", "1", "design", "[]", "")), "data.round")
	accepted(t, j.add(reviewed("A", "0", "design", "[]", "")))
	j.must(assigned("A", "review"))
	refused(t, j.add(reviewed("A", "0", "code", "[]", "")), "data.round")
}

func TestEventLog_R5_AC16_AfterTheRoundClosed(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), bare("round.closed"))
	for _, e := range []Event{
		assigned("A", "design"), asked(""), added("B"), decided(), bare("round.closed"), bare("round.hold"),
	} {
		refused(t, j.add(e), "type")
	}
	for _, e := range []Event{
		signalled(), noted("A"),
		in("agent.stopped", "", `{"name":"wf-spec"}`),
		in("lock.run", "", `{"resource":"r","waited_ms":0,"held_ms":1,"exit":0}`),
		in("lock.incident", "", `{"resource":"r","incident":"i"}`),
	} {
		accepted(t, j.add(e))
	}
	// Only the binary writes a repair, so no caller prepares it.
	accepted(t, Apply(j.s, Event{Seq: j.s.LastSeq + 1, At: at0, Actor: "factory", Type: "log.repaired",
		Data: json.RawMessage(`{"removed_bytes":30}`)}))
}

func TestEventLog_R5_AC17_LogOpenedIsTheFirstEventOnly(t *testing.T) {
	note := func(seq int64) Event {
		return Event{Seq: seq, At: at0, Actor: "wf-test", Type: "note", Data: json.RawMessage(`{}`)}
	}
	seqOf := func(events ...Event) int64 {
		t.Helper()
		s, err := Fold(events)
		var e *Error
		if s != nil || !errors.As(err, &e) {
			t.Fatalf("Fold = %v, %v, want a refusal and no state", s, err)
		}
		return e.Seq
	}
	if seq := seqOf(note(1), note(2), note(3)); seq != 1 {
		t.Fatalf("seq = %d, want 1", seq)
	}
	if seq := seqOf(opened(1), note(2), note(3), opened(4)); seq != 4 {
		t.Fatalf("seq = %d, want 4", seq)
	}
	if _, err := Fold([]Event{opened(1), note(2)}); err != nil {
		t.Fatal(err)
	}
}

func TestEventLog_R5_AC18_DeliveryMergedRequiresIntegrated(t *testing.T) {
	merged := in("delivery.merged", "", `{"head":"0123abc"}`)

	// Empty log (only log.opened): refused on field "type" naming "integrated".
	j := newJournal(t)
	err := j.add(merged)
	refused(t, err, "type")
	if !strings.Contains(err.Error(), "integrated") {
		t.Fatalf("error %q does not name integrated", err)
	}

	// Items only in review or ready: refused.
	j.must(added("A"), added("B"),
		assigned("A", "review"),
		assigned("B", "review"), mergeRequested("B"))
	err = j.add(merged)
	refused(t, err, "type")
	if !strings.Contains(err.Error(), "integrated") {
		t.Fatalf("error %q does not name integrated", err)
	}

	// At least one item in integrated: accepted; moves integrated to delivered.
	j.must(mergeDone("B"))
	accepted(t, j.add(merged))
	if got := j.s.items["B"].Phase; got != "delivered" {
		t.Fatalf("item B phase = %q, want delivered", got)
	}
	if got := j.s.items["A"].Phase; got != "review" {
		t.Fatalf("item A phase = %q, want review", got)
	}

	// Immediate second delivery.merged after items moved to delivered: refused.
	err = j.add(merged)
	refused(t, err, "type")
	if !strings.Contains(err.Error(), "integrated") {
		t.Fatalf("error %q does not name integrated", err)
	}

	// Second delivery.merged after another item reaches integrated: accepted.
	j.must(mergeRequested("A"), mergeDone("A"))
	accepted(t, j.add(merged))
	if got := j.s.items["A"].Phase; got != "delivered" {
		t.Fatalf("item A phase = %q, want delivered", got)
	}
}
