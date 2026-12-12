package wait

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

func event(seq int64, actor, typ, item, data string) board.Event {
	e := board.Event{Seq: seq, At: "2026-12-07T19:41:05.000Z", Actor: actor, Type: typ, Data: json.RawMessage(data)}
	if item != "" {
		e.Item = &item
	}
	return e
}

// everyType is one event of every type of the log, written by several actors.
// Only what the table of the events for an actor reads is filled in.
func everyType() []board.Event {
	return []board.Event{
		event(1, "factory", "log.opened", "", `{}`),
		event(2, "factory", "log.repaired", "", `{}`),
		event(3, "wf-orchestrator", "item.added", "A", `{}`),
		event(4, "wf-orchestrator", "item.assigned", "A", `{"to":"wf-spec","step":"design"}`),
		event(5, "wf-orchestrator", "item.assigned", "A", `{"to":"wf-reviewer","step":"round0"}`),
		event(6, "assistant", "item.assigned", "A", `{"to":"wf-orchestrator","step":"preparation"}`),
		event(7, "wf-orchestrator", "item.dropped", "B", `{}`),
		event(8, "wf-spec", "step.done", "A", `{"step":"design"}`),
		event(9, "wf-spec", "step.blocked", "A", `{"step":"design","reason":"x"}`),
		event(10, "wf-tester", "step.paused", "", `{"step":"test"}`),
		event(11, "wf-spec", "note", "A", `{}`),
		event(12, "wf-reviewer", "review.round", "A", `{}`),
		event(13, "wf-reviewer", "finding.closed", "A", `{}`),
		event(14, "wf-orchestrator", "finding.left", "A", `{}`),
		event(15, "wf-orchestrator", "question.asked", "A", `{"number":1}`),
		event(16, "wf-spec", "question.asked", "", `{"number":2}`),
		event(17, "assistant", "question.answered", "", `{"number":1}`),
		event(18, "assistant", "question.answered", "", `{"number":2}`),
		event(19, "assistant", "decision", "", `{}`),
		event(20, "assistant", "approval", "A", `{}`),
		event(21, "wf-orchestrator", "merge.requested", "A", `{}`),
		event(22, "assistant", "merge.done", "A", `{}`),
		event(23, "wf-orchestrator", "lock.run", "", `{}`),
		event(24, "wf-orchestrator", "lock.incident", "", `{}`),
		event(25, "assistant", "delivery.preflight", "", `{}`),
		event(26, "assistant", "delivery.pushed", "", `{}`),
		event(27, "assistant", "delivery.opened", "", `{}`),
		event(28, "assistant", "delivery.ci", "", `{}`),
		event(29, "assistant", "delivery.merged", "", `{}`),
		event(30, "assistant", "agent.started", "", `{}`),
		event(31, "assistant", "agent.stopped", "", `{}`),
		event(32, "assistant", "round.hold", "", `{}`),
		event(33, "assistant", "round.resume", "", `{}`),
		event(34, "assistant", "round.closed", "", `{}`),
		event(35, "wf-reviewer", "signal", "A", `{}`),
	}
}

func seqs(events []board.Event) []int64 {
	out := []int64{}
	for _, e := range events {
		out = append(out, e.Seq)
	}
	return out
}

func TestWait_R2_AC1_Table(t *testing.T) {
	for _, c := range []struct {
		actor, role string
		want        []int64
	}{
		{"wf-orchestrator", "orchestrator", []int64{6, 8, 9, 10, 12, 17, 18, 19, 20, 22, 32, 33, 34}},
		{"wf-spec", "spec", []int64{4, 18}},
		{"wf-reviewer", "reviewer", []int64{5}},
		{"assistant", "assistant", []int64{15, 16, 21}},
	} {
		if got := seqs(For(everyType(), c.actor, c.role)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("events for %s = %v, want %v", c.actor, got, c.want)
		}
	}
}

func TestWait_R2_AC2_OwnEvents(t *testing.T) {
	events := []board.Event{
		event(1, "wf-orchestrator", "item.assigned", "A", `{"to":"wf-orchestrator","step":"preparation"}`),
		event(2, "assistant", "question.asked", "", `{"number":1}`),
		event(3, "assistant", "question.answered", "", `{"number":1}`),
	}
	if got := seqs(For(events, "wf-orchestrator", "orchestrator")); !reflect.DeepEqual(got, []int64{3}) {
		t.Errorf("the orchestrator gets %v, want [3]", got)
	}
	if got := seqs(For(events, "assistant", "assistant")); len(got) != 0 {
		t.Errorf("the assistant gets its own %v", got)
	}
}

func TestWait_R2_AC1_VerifyStepDone(t *testing.T) {
	events := []board.Event{
		event(1, "factory", "log.opened", "", `{}`),
		event(2, "wf-implementer", "step.done", "", `{"step":"integration"}`),
		event(3, "wf-tester", "step.done", "", `{"step":"test"}`),
		event(4, "wf-implementer", "step.blocked", "", `{"step":"verify","reason":"lock dirty"}`),
		event(5, "wf-implementer", "step.paused", "", `{"step":"verify"}`),
		event(6, "wf-implementer", "step.done", "", `{"step":"verify"}`),
		event(7, "wf-orchestrator", "question.asked", "A", `{"number":1}`),
		event(8, "wf-orchestrator", "merge.requested", "A", `{}`),
	}
	for _, c := range []struct {
		actor, role string
		want        []int64
	}{
		{"wf-orchestrator", "orchestrator", []int64{2, 3, 4, 5, 6}},
		{"assistant", "assistant", []int64{6, 7, 8}},
		{"wf-spec", "spec", []int64{}},
		{"wf-reviewer", "reviewer", []int64{}},
	} {
		if got := seqs(For(events, c.actor, c.role)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("events for %s = %v, want %v", c.actor, got, c.want)
		}
	}
}

func TestWait_R2_AC2_AssistantOwnVerifyDone(t *testing.T) {
	events := []board.Event{
		event(1, "assistant", "step.done", "", `{"step":"verify"}`),
	}
	if got := seqs(For(events, "assistant", "assistant")); len(got) != 0 {
		t.Errorf("assistant got its own verify step.done: %v", got)
	}
	if got := seqs(For(events, "wf-orchestrator", "orchestrator")); !reflect.DeepEqual(got, []int64{1}) {
		t.Errorf("orchestrator got %v, want [1]", got)
	}
}

func TestWait_R9_AC1_VerifyLine(t *testing.T) {
	loc := time.FixedZone("test", 3600)
	hash := "66fed9d0123456789012345678901234567890ab"
	e := event(21, "wf-implementer", "step.done", "", `{"step":"verify","commits":{"walden-factory":"`+hash+`"}}`)
	want := []string{"#21 20:41 wf-implementer step.done verify verify walden-factory=66fed9d"}
	if got := Lines(e, loc, func(board.Event) string { return "" }); !reflect.DeepEqual(got, want) {
		t.Errorf("Lines = %q, want %q", got, want)
	}
}

func TestWait_R9_AC1_Lines(t *testing.T) {
	loc := time.FixedZone("test", 3600)
	closing := func(e board.Event) string { return "DONE A round 0 @ walden-factory=66fed9d: 0 blocker" }
	hash := "66fed9d0123456789012345678901234567890ab"
	for i, c := range []struct {
		e    board.Event
		want []string
	}{
		{event(14, "wf-orchestrator", "item.assigned", "A", `{"to":"wf-reviewer","step":"round0","on":"design"}`),
			[]string{"#14 20:41 wf-orchestrator item.assigned A round0 to wf-reviewer on design"}},
		{event(14, "wf-orchestrator", "item.assigned", "", `{"to":"wf-tester","step":"test"}`),
			[]string{"#14 20:41 wf-orchestrator item.assigned test test to wf-tester"}},
		{event(14, "wf-spec", "step.done", "A", `{"step":"design","commits":{"walden-factory":"`+hash+`","docs":"abcdef1"}}`),
			[]string{"#14 20:41 wf-spec step.done A design docs=abcdef1 walden-factory=66fed9d"}},
		{event(15, "wf-tester", "step.done", "", `{"step":"test"}`),
			[]string{"#15 20:41 wf-tester step.done test test"}},
		{event(16, "wf-spec", "step.blocked", "A", `{"step":"design","reason":"no herdr"}`),
			[]string{"#16 20:41 wf-spec step.blocked A design", "    no herdr"}},
		{event(17, "wf-spec", "step.paused", "A", `{"step":"design"}`),
			[]string{"#17 20:41 wf-spec step.paused A design"}},
		{event(18, "wf-reviewer", "review.round", "A", `{"round":0}`),
			[]string{"#18 20:41 wf-reviewer review.round A DONE A round 0 @ walden-factory=66fed9d: 0 blocker"}},
		{event(18, "wf-reviewer", "review.round", "", `{"round":1}`),
			[]string{"#18 20:41 wf-reviewer review.round integration DONE A round 0 @ walden-factory=66fed9d: 0 blocker"}},
		{event(19, "wf-orchestrator", "question.asked", "A", `{"number":4,"audience":"operator","blocking":true,"question":"Which one?"}`),
			[]string{"#19 20:41 wf-orchestrator question.asked A question 4 for operator blocking", "    Which one?"}},
		{event(20, "wf-orchestrator", "question.asked", "", `{"number":5,"audience":"assistant","blocking":false,"question":"And this?"}`),
			[]string{"#20 20:41 wf-orchestrator question.asked - question 5 for assistant", "    And this?"}},
		{event(21, "assistant", "question.answered", "", `{"number":4,"answer":"the first","by":"operator"}`),
			[]string{"#21 20:41 assistant question.answered - question 4 by operator", "    the first"}},
		{event(22, "assistant", "decision", "", `{"decision":"stop at nine","by":"operator"}`),
			[]string{"#22 20:41 assistant decision - by operator", "    stop at nine"}},
		{event(23, "assistant", "approval", "A", `{"feature":"event-log","phase":"design"}`),
			[]string{"#23 20:41 assistant approval A event-log design"}},
		{event(24, "wf-orchestrator", "merge.requested", "A", `{"repo":"walden-factory","commit":"`+hash+`"}`),
			[]string{"#24 20:41 wf-orchestrator merge.requested A walden-factory 66fed9d"}},
		{event(25, "assistant", "merge.done", "A", `{"repo":"walden-factory","as_predicted":true}`),
			[]string{"#25 20:41 assistant merge.done A walden-factory as predicted"}},
		{event(26, "assistant", "merge.done", "A", `{"repo":"walden-factory","as_predicted":false}`),
			[]string{"#26 20:41 assistant merge.done A walden-factory not as predicted"}},
		{event(27, "assistant", "round.hold", "", `{}`), []string{"#27 20:41 assistant round.hold -"}},
		{event(28, "assistant", "round.resume", "", `{}`), []string{"#28 20:41 assistant round.resume -"}},
		{event(29, "assistant", "round.closed", "", `{}`), []string{"#29 20:41 assistant round.closed -"}},
	} {
		if got := Lines(c.e, loc, closing); !reflect.DeepEqual(got, c.want) {
			t.Errorf("case %d (%s):\n got %q\nwant %q", i, c.e.Type, got, c.want)
		}
	}
	empty := func(board.Event) string { return "" }
	got := Lines(event(18, "wf-reviewer", "review.round", "A", `{}`), loc, empty)
	if want := []string{"#18 20:41 wf-reviewer review.round A"}; !reflect.DeepEqual(got, want) {
		t.Errorf("with no closing line: %q", got)
	}
}

func TestWait_R9_AC2_LineUnder(t *testing.T) {
	loc := time.FixedZone("test", 3600)
	closing := func(board.Event) string { return "" }
	long := strings.Repeat("à", 150) + strings.Repeat("b", 150)
	e := event(1, "wf-spec", "step.done", "A", `{"step":"design"}`)
	e.Text = "\n" + long + "\nmore\n"
	want := []string{"#1 20:41 wf-spec step.done A design", "    " + strings.Repeat("à", 150) + strings.Repeat("b", 50)}
	if got := Lines(e, loc, closing); !reflect.DeepEqual(got, want) {
		t.Errorf("a long second line:\n got %q\nwant %q", got, want)
	}
	for _, text := range []string{"", "\n\n", "  \r\n"} {
		e.Text = text
		if got := Lines(e, loc, closing); len(got) != 1 {
			t.Errorf("text %q gave %q", text, got)
		}
	}
	e.Text = "first\r\nsecond"
	if got := Lines(e, loc, closing); len(got) != 2 || got[1] != "    first" {
		t.Errorf("a CRLF text gave %q", got)
	}
}
