package cli

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
)

// healthLinesOf is the lines of the section Health of a status text.
func healthLinesOf(text string) []string {
	var out []string
	inside := false
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "== ") {
			inside = l == "== Health"
		} else if inside && l != "" {
			out = append(out, l)
		}
	}
	return out
}

func TestHealthR3AC5(t *testing.T) {
	f, item, integration := merging(t)
	f.zone = time.UTC
	f.clock = clocktest.New(fixtureNow)

	// B and E have a closed design, C a question, D a merge request and a
	// question, A a merge request.
	for _, id := range []string{"B", "C", "D", "E"} {
		name := "item-" + strings.ToLower(id)
		f.worktree("walden-factory", name)
		f.addItem(id, "", name, "walden-factory")
	}
	for _, id := range []string{"B", "E"} {
		f.assigned(id, "wf-spec", "design", "")
		if id == "B" {
			f.put("wf-spec", "step.done", id, map[string]any{"step": "design"}, "")
			f.asked("C", "operator", true, "Go on?")
			f.asked("D", "assistant", true, "Go on?")
			f.put("wf-orchestrator", "merge.requested", "D",
				map[string]any{"repo": "walden-factory", "branch": "item-d", "commit": "1111111", "against": "2222222"}, "")
		} else {
			f.put("wf-spec", "step.done", id, map[string]any{"step": "design"}, "")
		}
	}
	f.clock.Advance(time.Minute)
	f.ok(pOrch, "merge", "request", "A")

	// waits is the lines on waits without their ages, which only grow.
	waits := func() []string {
		t.Helper()
		f.clock.Advance(time.Minute)
		var out []string
		for _, l := range healthLinesOf(f.ok(pOrch, "status").stdout) {
			if strings.HasPrefix(l, "  waits") {
				i := strings.LastIndex(l, ", ")
				if !strings.HasSuffix(l, " min") || i < 0 {
					t.Fatalf("a wait without its age: %q", l)
				}
				out = append(out, strings.TrimPrefix(l[:i], "  waits on "))
			}
		}
		return out
	}
	want := []string{
		"orchestrator: B, next step",
		"operator: question 1 of C",
		"assistant: question 2 of D",
		"assistant: D, merge in walden-factory",
		"orchestrator: E, next step",
		"assistant: A, merge in walden-factory",
	}
	wantLines := func(when string) {
		t.Helper()
		if got := waits(); !slices.Equal(got, want) {
			t.Errorf("%s:\n%s\nwant:\n%s", when, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	gone := func(line string) {
		t.Helper()
		i := slices.Index(want, line)
		if i < 0 {
			t.Fatalf("no wait %q to settle", line)
		}
		want = slices.Delete(want, i, i+1)
	}
	wantLines("before")

	f.ok(pOrch, "assign", "B", "--to", "wf-spec", "--step", "tasks")
	gone("orchestrator: B, next step")
	wantLines("after an assignment")

	f.ok(noPane, "answer", "1", "--text", "yes", "--by", "operator")
	gone("operator: question 1 of C")
	wantLines("after an answer")

	f.mergeInto(integration, f.head(item))
	f.ok(noPane, "merge", "done", "A")
	gone("assistant: A, merge in walden-factory")
	wantLines("after a merge")

	for _, c := range []struct{ id, wait string }{
		{"D", "assistant: D, merge in walden-factory"},
		{"E", "orchestrator: E, next step"},
	} {
		decision := f.put("assistant", "decision", c.id, map[string]any{"decision": "drop it", "by": "assistant"}, "")
		f.ok(pOrch, "drop", c.id, "--decision", strconv.FormatInt(decision.Seq, 10))
		gone(c.wait)
		wantLines("after the drop of " + c.id)
	}

	f.ok(noPane, "note", "B", "--text", "a note")
	f.ok(pOrch, "inbox")
	wantLines("after a note and a read inbox")
}
