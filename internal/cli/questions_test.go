package cli

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// asked appends a question of the orchestrator for an audience.
func (f *fixture) asked(item, audience string, blocking bool, question string) {
	f.t.Helper()
	f.put("wf-orchestrator", "question.asked", item,
		map[string]any{"audience": audience, "blocking": blocking, "question": question}, "")
}

// questionFile writes a question file.
func (f *fixture) questionFile(content map[string]any) string {
	f.t.Helper()
	raw, err := json.Marshal(content)
	if err != nil {
		f.t.Fatal(err)
	}
	return f.file("question.json", string(raw))
}

func question(audience string, blocking bool) map[string]any {
	return map[string]any{"audience": audience, "blocking": blocking, "question": "Go on?"}
}

func TestCommands_R1_AC4_ByOnlyFromTheAssistant(t *testing.T) {
	f := newFixture(t)
	f.asked("", "operator", true, "Go on?")
	for _, pane := range []string{pOrch, pSpec} {
		f.refused(pane, []string{"answer", "1", "--text", "yes", "--by", "operator"})
		f.refused(pane, []string{"decide", "--text", "yes", "--by", "operator"})
	}
}

func TestCommands_R1_AC5_ByIsOperator(t *testing.T) {
	f := newFixture(t)
	f.asked("", "operator", true, "Go on?")
	f.wrong(noPane, []string{"answer", "1", "--text", "yes", "--by", "orchestrator"}, "operator")
	f.wrong(noPane, []string{"decide", "--text", "yes", "--by", "assistant"}, "operator")
	f.wrong(noPane, []string{"answer", "1", "--text", "yes", "--by", ""}, "operator")
}

func TestCommands_R2_AC5_WhoHoldsTheRound(t *testing.T) {
	f := newFixture(t)
	f.refused(pRev, args("hold --text limit"), "next: factory help reviewer")
	f.ok(pOrch, "hold", "--text", "limit")
	wantType(t, f, "round.hold")
	f.refused(pRev, args("resume"))
	f.ok(noPane, "resume")
	f.ok(noPane, "hold", "--text", "limit")
	wantType(t, f, "round.hold")
	f.ok(pOrch, "resume")
	wantType(t, f, "round.resume")
}

// dropping is a fixture with item C and the questions 1 to 6 asked.
func dropping(t *testing.T) *fixture {
	f := newFixture(t)
	f.addItem("C", "board-views", "board-views", "walden-factory")
	for i := 0; i < 6; i++ {
		f.asked("", "assistant", false, "Q?")
	}
	return f
}

func TestCommands_R4_AC11_DropOnADecision(t *testing.T) {
	f := dropping(t)
	decision := f.put("assistant", "decision", "C", map[string]any{"decision": "C waits", "by": "assistant"}, "")
	f.ok(pOrch, "drop", "C", "--decision", strconv.FormatInt(decision.Seq, 10))
	e := f.last()
	wantEvent(t, e, "item.dropped", "wf-orchestrator", "C", `{}`)
	if e.Ref == nil || *e.Ref != decision.Seq {
		t.Fatalf("ref %v, want %d", e.Ref, decision.Seq)
	}
	if got := f.item("C").Phase; got != "dropped" {
		t.Errorf("phase %s", got)
	}
}

func TestCommands_R4_AC12_DropOnAnAnswer(t *testing.T) {
	f := dropping(t)
	f.asked("C", "operator", true, "Drop C?")
	answer := f.put("assistant", "question.answered", "", map[string]any{"number": 7, "answer": "yes", "by": "operator"}, "")
	f.ok(pOrch, "drop", "C", "--question", "7")
	if e := f.last(); e.Type != "item.dropped" || e.Ref == nil || *e.Ref != answer.Seq {
		t.Fatalf("%s with ref %v, want %d", e.Type, e.Ref, answer.Seq)
	}
}

func TestCommands_R4_AC13_DropNamesOneReason(t *testing.T) {
	f := dropping(t)
	f.wrong(pOrch, args("drop C"), "--decision", "--question")
	f.wrong(pOrch, args("drop C --decision 12 --question 7"), "--decision", "--question")
	f.wrong(pOrch, args("drop C --decision x"), "--decision")
}

func TestCommands_R4_AC14_DropOnAnOpenQuestion(t *testing.T) {
	f := dropping(t)
	f.asked("C", "operator", true, "Drop C?")
	f.refused(pOrch, args("drop C --question 7"), "7", "next: factory show C")
	f.refused(pOrch, args("drop C --question 99"), "99")
	// The seq of an event that is not a decision.
	f.refused(pOrch, args("drop C --decision 1"), "decision")
}

func TestCommands_R5_AC5_FileThatDoesNotFit(t *testing.T) {
	f, dir := reviewing(t)
	head := f.head(dir)
	ask := func(path string) []string { return []string{"ask", "--file", path} }

	kind := round(0, head, finding("minor", "One"), finding("huge", "Two"))
	f.refused(pRev, submit(f.roundFile(kind), "A"), "findings[1].severity", "next: factory review submit --help")

	unknown := question("operator", true)
	unknown["urgency"] = "high"
	f.refused(pOrch, ask(f.questionFile(unknown)), "urgency", "next: factory ask --help")

	missing := question("operator", true)
	delete(missing, "blocking")
	f.refused(pOrch, ask(f.questionFile(missing)), "blocking")
	noRound := round(0, head)
	delete(noRound, "round")
	f.refused(pRev, submit(f.roundFile(noRound), "A"), "data.round")

	broken := f.file("broken.json", "{\n  \"audience\": \"operator\",\n  \"blocking\": yes\n}\n")
	f.refused(pOrch, ask(broken), "line 3, column 15")
	for _, content := range []string{"", "[1]", "{} {}", `{"blocking": true, "blocking": false}`, `{"text": 3}`} {
		f.refused(pOrch, ask(f.file("bad.json", content)), "next: factory ask --help")
	}
}

func TestCommands_R7_AC1_PrintsTheNumber(t *testing.T) {
	f := dropping(t)
	f.ok(pOrch, "ask", "--file", f.questionFile(question("assistant", false)))
	r := f.ok(pOrch, "ask", "--file", f.questionFile(question("assistant", false)))
	if r.stdout != "question 8\n" {
		t.Errorf("stdout %q", r.stdout)
	}

	f = newFixture(t)
	f.addItem("C", "board-views", "board-views", "walden-factory")
	for i := 0; i < 4; i++ {
		f.asked("", "assistant", false, "Q?")
	}
	content := question("operator", false)
	content["options"] = []string{"yes", "no"}
	content["text"] = "The context."
	r = f.ok(pOrch, "ask", "--item", "C", "--file", f.questionFile(content))
	if r.stdout != "question 5\n" {
		t.Errorf("stdout %q", r.stdout)
	}
	wantEvent(t, f.last(), "question.asked", "wf-orchestrator", "C",
		`{"audience":"operator","blocking":false,"question":"Go on?","options":["yes","no"],"number":5}`)
	if got := f.last().Text; got != "The context." {
		t.Errorf("text %q", got)
	}
}

func TestCommands_R7_AC2_AskForAnApproval(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	r := f.ok(pOrch, "ask", "--approval", "A", "design")
	wantEvent(t, f.last(), "question.asked", "wf-orchestrator", "A",
		`{"audience":"assistant","blocking":true,"question":"Approve the design of A: factory approve A design","number":1}`)
	if r.stdout != "question 1\n" {
		t.Errorf("stdout %q", r.stdout)
	}
	f.wrong(pOrch, args("ask --approval A code"), "requirements", "design", "tasks")
	f.wrong(pOrch, args("ask --approval A"), "usage: factory ask")
	f.wrong(pOrch, args("ask"), "--file", "--approval")
	f.wrong(pOrch, args("ask design --file x"), "usage: factory ask")
}

func TestCommands_R7_AC3_ApprovalNeedsAFeature(t *testing.T) {
	f := newFixture(t)
	f.addItem("E", "", "go-build", "walden-factory")
	f.refused(pOrch, args("ask --approval E design"), "E", "next: factory show E")
}

func TestCommands_R7_AC4_Answer(t *testing.T) {
	f := dropping(t)
	f.ok(noPane, "answer", "3", "--text", "Yes.")
	wantEvent(t, f.last(), "question.answered", "assistant", "", `{"number":3,"answer":"Yes.","by":"assistant"}`)
	if got := f.state().Questions[2]; got.Answer != "Yes." || got.Answered == "" {
		t.Errorf("question 3: %+v", got)
	}
	f.ok(noPane, "answer", "4", "--file", f.file("a.md", "No,\nnot now.\n"), "--changed", "--by", "operator")
	wantEvent(t, f.last(), "question.answered", "assistant", "",
		`{"number":4,"answer":"No,\nnot now.\n","by":"operator","changed":true}`)
	f.wrong(noPane, args("answer 5"), "--text")
	f.wrong(noPane, args("answer five --text x"), "five")
}

func TestCommands_R7_AC5_NoSuchOpenQuestion(t *testing.T) {
	f := dropping(t)
	f.refused(noPane, args("answer 99 --text x"), "99", "next: factory help assistant")
	f.ok(noPane, "answer", "3", "--text", "Yes.")
	f.refused(noPane, args("answer 3 --text again"), "3")
}

func TestCommands_R7_AC6_Decide(t *testing.T) {
	f := dropping(t)
	f.ok(noPane, "decide", "--item", "C", "--text", "C waits for 0.5.0")
	wantEvent(t, f.last(), "decision", "assistant", "C", `{"decision":"C waits for 0.5.0","by":"assistant"}`)
	f.ok(noPane, "decide", "--text", "No release today.")
	wantEvent(t, f.last(), "decision", "assistant", "", `{"decision":"No release today.","by":"assistant"}`)
	f.wrong(noPane, args("decide --item C"), "--text")
}

func TestCommands_R7_AC7_TheBinaryNumbers(t *testing.T) {
	f := newFixture(t)
	numbered := question("operator", true)
	numbered["number"] = 3
	f.refused(pOrch, []string{"ask", "--file", f.questionFile(numbered)}, "number", "next: factory ask --help")
}

func TestCommands_R10_AC2_PromptTheAsker(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.asked("A", "assistant", true, "Go on?")
	f.asked("", "assistant", true, "And the release?")
	f.ok(noPane, "answer", "1", "--text", "Yes.")
	wantSent(t, f, sent("agent prompt", "wf-orchestrator",
		"factory: question 1 is answered by assistant. Read it with: factory show A"))
	f.herdr = &herdrtest.Fake{}
	f.ok(noPane, "answer", "2", "--text", "Tomorrow.\nNot today.", "--by", "operator")
	wantSent(t, f, sent("agent prompt", "wf-orchestrator",
		"factory: question 2 is answered by operator. The answer: Tomorrow."))
}

func TestCommands_R10_AC4_NotifyTheOperator(t *testing.T) {
	f := newFixture(t)
	ask := func(audience string, blocking bool) result {
		return f.ok(pOrch, "ask", "--file", f.questionFile(question(audience, blocking)))
	}
	ask("operator", false)
	ask("assistant", true)
	wantSent(t, f)
	ask("operator", true)
	wantSent(t, f, sent("notification show", "factory: question 3 blocks the round",
		"Question 3 for the operator: Go on?"))

	f.herdr = &herdrtest.Fake{Silent: true}
	clock := holdClock(f)
	r, _ := clock.pass(t, func() result {
		return f.run(pOrch, "ask", "--file", f.questionFile(question("operator", true)))
	})
	if r.code != 0 || !strings.Contains(r.stderr, "operator") || !strings.Contains(r.stderr, "Question 4") {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
}

func TestCommands_R13_AC1_Hold(t *testing.T) {
	f := newFixture(t)
	f.ok(noPane, "hold", "--text", "weekly limit")
	if e := f.last(); e.Type != "round.hold" || e.Text != "weekly limit" || e.Item != nil {
		t.Fatalf("%+v", e)
	}
	if got := f.state().Status; got != "held" {
		t.Errorf("status %s", got)
	}
	f.wrong(noPane, args("hold"), "--text")
}

func TestCommands_R13_AC2_Resume(t *testing.T) {
	f := newFixture(t)
	f.ok(noPane, "hold", "--text", "weekly limit")
	f.ok(noPane, "resume")
	if e := f.last(); e.Type != "round.resume" || e.Text != "" {
		t.Fatalf("%+v", e)
	}
	if got := f.state().Status; got != "open" {
		t.Errorf("status %s", got)
	}
	f.refused(noPane, args("resume"), "not held")
}
