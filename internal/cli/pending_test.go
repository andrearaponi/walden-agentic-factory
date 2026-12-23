package cli

// factory pending: what is open for the caller. Every owner and settling event
// is written by hand from the roles and from the table of the requirements.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unicode"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// minute is a time of the round of these tests, so many minutes after 12:00.
func minute(m int) time.Time { return time.Date(2026, 12, 7, 12, m, 0, 0, time.UTC) }

// pendingRound is a round with items A and B, read at 13:00.
func pendingRound(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.zone = time.UTC
	f.clock = clocktest.New(minute(60))
	f.addItem("A", "event-log", "event-log", "walden-factory")
	f.addItem("B", "", "item-b", "walden-factory")
	return f
}

// event appends an event of a minute of the round and returns its seq.
func (f *fixture) event(m int, actor, typ, item string, data map[string]any) int64 {
	f.t.Helper()
	return f.putAt(minute(m), actor, typ, item, data, "").Seq
}

func (f *fixture) give(m int, item, to, step string) int64 {
	f.t.Helper()
	return f.event(m, orch, "item.assigned", item, map[string]any{"to": to, "step": step})
}

// close records that a step ended: done, blocked or paused.
func (f *fixture) close(m int, actor, item, step, how string) int64 {
	f.t.Helper()
	data := map[string]any{"step": step}
	if how == "blocked" {
		data["reason"] = "no tool"
	}
	return f.event(m, actor, "step."+how, item, data)
}

// reviewed records a review round with a finding of each severity.
func (f *fixture) reviewed(m int, item string, severities ...string) int64 {
	f.t.Helper()
	findings := []any{}
	for _, severity := range severities {
		findings = append(findings, finding(severity, "One"))
	}
	return f.event(m, "wf-reviewer", "review.round", item, map[string]any{"round": 1, "on": "code",
		"commits": map[string]any{"walden-factory": "1111111"}, "findings": findings})
}

func (f *fixture) question(m int, item, audience string, blocking bool, text string) int64 {
	f.t.Helper()
	return f.event(m, orch, "question.asked", item,
		map[string]any{"audience": audience, "blocking": blocking, "question": text})
}

func (f *fixture) answered(m, number int) int64 {
	f.t.Helper()
	return f.event(m, "assistant", "question.answered", "",
		map[string]any{"number": number, "answer": "Yes", "by": "operator"})
}

func (f *fixture) mergeAsked(m int, item, commit string) int64 {
	f.t.Helper()
	return f.event(m, orch, "merge.requested", item,
		map[string]any{"repo": "walden-factory", "branch": "item", "commit": commit, "against": "2222222"})
}

func (f *fixture) mergeMade(m int, item string) int64 {
	f.t.Helper()
	return f.event(m, "assistant", "merge.done", item, map[string]any{"repo": "walden-factory",
		"commit": "1111111", "tree": "3333333333333333333333333333333333333333", "as_predicted": true})
}

// pending is what the agent of a terminal reads.
func (f *fixture) pending(pane string) string {
	f.t.Helper()
	r := f.ok(pane, "pending")
	if r.stderr != "" {
		f.t.Fatalf("pending: %s", r.stderr)
	}
	return r.stdout
}

// moveLines is an answer without its lines on waits.
func moveLines(out string) string {
	for strings.HasPrefix(out, "wait of ") {
		_, out, _ = strings.Cut(out, "\n")
	}
	return out
}

// section is the lines under the header that starts with a title, up to the
// next line that is not indented.
func section(out, title string) []string {
	var lines []string
	inside := false
	for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if !strings.HasPrefix(l, "  ") {
			inside = strings.HasPrefix(l, title)
		} else if inside {
			lines = append(lines, l)
		}
	}
	return lines
}

// listed are the seqs of the events of a section.
func seqsUnder(out, title string) []int64 {
	seqs := []int64{}
	for _, l := range section(out, title) {
		if rest, ok := strings.CutPrefix(l, "  #"); ok {
			n, err := strconv.ParseInt(rest[:strings.IndexByte(rest, ' ')], 10, 64)
			if err == nil {
				seqs = append(seqs, n)
			}
		}
	}
	return seqs
}

// open are the seqs of the events that asked for the open moves of the reader.
func (f *fixture) open(pane string) []int64 {
	f.t.Helper()
	return seqsUnder(f.pending(pane), "== Open for ")
}

func (f *fixture) wantOpen(pane string, want ...int64) {
	f.t.Helper()
	if got := f.open(pane); !slices.Equal(got, append([]int64{}, want...)) {
		f.t.Errorf("open for %q: %v, want %v\n%s", pane, got, want, f.pending(pane))
	}
}

func wantLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("the lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestPendingR1AC1(t *testing.T) {
	t.Run("a step closed that the orchestrator read", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "A", "wf-spec", "design")
		done := f.close(2, "wf-spec", "A", "design", "done")
		f.ok(pOrch, "inbox")
		if out := f.ok(pOrch, "inbox").stdout; out != "nothing new\n" {
			t.Fatalf("inbox: %q", out)
		}
		wantLines(t, section(f.pending(pOrch), "== Open for wf-orchestrator"),
			"  #"+strconv.FormatInt(done, 10)+" 12:02 wf-spec step.done A design",
			"    open for 58 min",
			"  factory show A")
	})
	t.Run("two questions that the assistant read", func(t *testing.T) {
		f := pendingRound(t)
		first := f.question(1, "A", "assistant", true, "Ship it?")
		second := f.question(2, "", "operator", false, "Rename it?")
		f.ok(noPane, "inbox")
		if out := f.ok(noPane, "inbox").stdout; out != "nothing new\n" {
			t.Fatalf("inbox: %q", out)
		}
		f.wantOpen(noPane, first, second)
		f.wantOpen(pOrch)
		if out := f.pending(pOrch); !strings.HasPrefix(moveLines(out), "no open move found\n") {
			t.Errorf("with no move:\n%s", out)
		}
	})
	t.Run("each kind for its actor", func(t *testing.T) {
		f := pendingRound(t)
		work := f.give(1, "A", "wf-implementer", "implementation")
		f.give(4, "", "wf-tester", "test")
		test := f.close(5, "wf-tester", "", "test", "blocked")
		f.give(6, "", "wf-reviewer", "integration")
		review := f.reviewed(7, "", "blocker")
		question := f.question(8, "A", "assistant", false, "Go on?")
		f.give(9, "B", "wf-spec", "design")
		item := f.close(10, "wf-spec", "B", "design", "done")

		f.wantOpen(noPane, test, review, question)
		f.wantOpen(pOrch, item)
		f.wantOpen(pImpl, work)
		f.wantOpen(pSpec)
		f.wantOpen(pRev)
	})
	t.Run("merge", func(t *testing.T) {
		f := pendingRound(t)
		merge := f.mergeAsked(1, "B", "1111111")
		f.wantOpen(noPane, merge)
		f.wantOpen(pOrch)
	})
	t.Run("a stopped integration and verify", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "", "wf-implementer", "integration")
		integration := f.close(2, "wf-implementer", "", "integration", "blocked")
		f.give(3, "", "wf-tester", "verify")
		verify := f.close(4, "wf-tester", "", "verify", "paused")
		f.wantOpen(pOrch, integration, verify)
		f.wantOpen(noPane)
		f.wantOpen(pImpl)
	})
	t.Run("help", func(t *testing.T) {
		f := pendingRound(t)
		for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester", "assistant"} {
			if out := f.ok(noPane, "help", role).stdout; !strings.Contains(out, "factory pending") {
				t.Errorf("help %s does not list pending:\n%s", role, out)
			}
		}
	})
}

func TestPendingR1AC2(t *testing.T) {
	t.Run("integration reviewed and test closed", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "", "wf-reviewer", "integration")
		f.give(2, "", "wf-tester", "test")
		review := f.reviewed(3, "", "blocker")
		f.wantOpen(noPane, review)
		test := f.close(4, "wf-tester", "", "test", "done")
		f.wantOpen(noPane, review, test)
		f.give(5, "", "wf-tester", "verify")
		f.wantOpen(noPane, review)
		f.give(6, "", "wf-reviewer", "integration")
		f.wantOpen(noPane)
		if out := f.pending(noPane); !strings.HasPrefix(moveLines(out), "no open move found\n") {
			t.Errorf("after the new assignment:\n%s", out)
		}
	})
	t.Run("a blocked test stays", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "", "wf-tester", "test")
		test := f.close(2, "wf-tester", "", "test", "blocked")
		f.give(3, "", "wf-tester", "verify")
		f.wantOpen(noPane, test)
		f.wantOpen(pOrch)
	})
	t.Run("a paused verify stays", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "", "wf-tester", "verify")
		verify := f.close(2, "wf-tester", "", "verify", "paused")
		f.give(3, "", "wf-tester", "test")
		f.wantOpen(pOrch, verify)
		f.wantOpen(noPane)
	})
	t.Run("the delivery settles every round step", func(t *testing.T) {
		f := pendingRound(t)
		f.mergeAsked(1, "A", "1111111")
		f.mergeMade(2, "A")
		f.give(3, "", "wf-tester", "verify")
		verify := f.close(4, "wf-tester", "", "verify", "paused")
		f.give(5, "", "wf-reviewer", "integration")
		review := f.reviewed(6, "", "blocker")
		f.wantOpen(pOrch, verify)
		f.wantOpen(noPane, review)
		f.event(7, "assistant", "delivery.merged", "", map[string]any{"head": "1111111"})
		f.wantOpen(pOrch)
		f.wantOpen(noPane)
	})
}

func TestPendingR1AC3(t *testing.T) {
	f := pendingRound(t)
	f.give(1, "A", "wf-implementer", "implementation")
	f.question(2, "A", "operator", true, "Ship it without the second format?\nsecond line")
	f.mergeAsked(3, "B", "1111111")
	f.mergeAsked(10, "B", "4444444")
	f.question(11, "", "assistant", false, "Rename it?")

	wantLines(t, section(f.pending(noPane), "== Open for assistant"),
		"  #5 12:02 wf-orchestrator question.asked A question 1 for operator blocking",
		"      Ship it without the second format?",
		"    open for 58 min",
		"  #6 12:03 wf-orchestrator merge.requested B walden-factory 1111111",
		"    open for 57 min",
		"    last requested commit 4444444",
		"  #8 12:11 wf-orchestrator question.asked - question 2 for assistant",
		"      Rename it?",
		"    open for 49 min",
		"  factory show A; factory show B")
	wantLines(t, section(f.pending(pImpl), "== Open for wf-implementer"),
		"  #4 12:01 wf-orchestrator item.assigned A implementation to wf-implementer",
		"    open for 59 min",
		"  factory show A")

	// A request after a new assignment has its own number and age.
	f.give(20, "B", "wf-spec", "design")
	f.mergeAsked(30, "B", "5555555")
	wantLines(t, section(f.pending(noPane), "== Open for assistant")[3:6],
		"  #8 12:11 wf-orchestrator question.asked - question 2 for assistant",
		"      Rename it?",
		"    open for 49 min")
	wantLines(t, section(f.pending(noPane), "== Open for assistant")[6:9],
		"  #10 12:30 wf-orchestrator merge.requested B walden-factory 5555555",
		"    open for 30 min",
		"    last requested commit 5555555")

	// After a hold and a resume an older move has both ages.
	f.event(40, "assistant", "round.hold", "", map[string]any{})
	f.event(48, "assistant", "round.resume", "", map[string]any{})
	later := f.question(55, "", "assistant", false, "And now?")
	out := section(f.pending(noPane), "== Open for assistant")
	wantLines(t, out[:3],
		"  #5 12:02 wf-orchestrator question.asked A question 1 for operator blocking",
		"      Ship it without the second format?",
		"    open for 58 min (12 min since resume)")
	wantLines(t, out[len(out)-4:],
		"  #"+strconv.FormatInt(later, 10)+" 12:55 wf-orchestrator question.asked - question 3 for assistant",
		"      And now?",
		"    open for 5 min",
		"  factory show A; factory show B")

	// The times are those of the place where the command runs.
	f.zone = time.FixedZone("east", 3600)
	if out := f.pending(pImpl); !strings.Contains(out, "  #4 13:01 wf-orchestrator item.assigned A implementation to wf-implementer\n") {
		t.Errorf("an hour east:\n%s", out)
	}
	f.zone = time.UTC

	// An age of hours is said in hours.
	f.clock.Advance(125 * time.Minute) // clock-bound
	if out := f.pending(pImpl); !strings.Contains(out, "    open for 3 h 4 min (2 h 17 min since resume)\n") {
		t.Errorf("two hours later:\n%s", out)
	}
}

func TestPendingR1AC4(t *testing.T) {
	t.Run("a blocked step and a blocked diagnostic", func(t *testing.T) {
		f := pendingRound(t)
		f.event(0, orch, "item.added", "D", map[string]any{"title": "Item D", "kind": "reproduce-first",
			"scope": "diagnostic-only", "source": "plan", "worktrees": []any{map[string]any{
				"repo": "walden-factory", "path": "wt/walden-factory/d", "branch": "d", "base": "origin/main"}}})
		f.give(1, "A", "wf-spec", "design")
		blocked := f.close(2, "wf-spec", "A", "design", "blocked")
		f.give(3, "D", "wf-implementer", "reproduction")
		diagnostic := f.close(4, "wf-implementer", "D", "reproduction", "blocked")
		first := f.question(5, "A", "operator", true, "Which tool?")
		second := f.question(6, "D", "operator", true, "Which host?")
		other := f.question(7, "B", "operator", true, "Other item?")
		soft := f.question(8, "A", "assistant", false, "A note?")

		out := section(f.pending(pOrch), "== Open for wf-orchestrator")
		wantLines(t, out,
			"  #"+strconv.FormatInt(blocked, 10)+" 12:02 wf-spec step.blocked A design",
			"      no tool",
			"    open for 58 min",
			"    blocking question 1 for operator has no answer",
			"  #"+strconv.FormatInt(diagnostic, 10)+" 12:04 wf-implementer step.blocked D reproduction",
			"      no tool",
			"    open for 56 min",
			"    blocking question 2 for operator has no answer",
			"  factory show A; factory show D")
		// The assistant brings each question, the one that does not block too.
		f.wantOpen(noPane, first, second, other, soft)

		f.answered(9, 1)
		f.answered(10, 2)
		f.wantOpen(pOrch, blocked, diagnostic)
		if out := f.pending(pOrch); strings.Contains(out, "blocking question") {
			t.Errorf("an answered question is still named:\n%s", out)
		}
		f.wantOpen(noPane, other, soft)
	})
	t.Run("a clean round 0 whose approval is asked for", func(t *testing.T) {
		f, dir := approvable(t)
		f.zone = time.UTC
		round := f.readRound("design", at(f.head(dir)))
		f.ok(pOrch, "ask", "--approval", "A", "design")
		asked := f.seq()
		out := section(f.pending(pOrch), "== Open for wf-orchestrator")
		if got := seqsUnder(f.pending(pOrch), "== Open for "); !slices.Equal(got, []int64{round}) ||
			!slices.Contains(out, "    blocking question 1 for assistant has no answer") {
			t.Errorf("the orchestrator: %v\n%s", got, strings.Join(out, "\n"))
		}
		f.wantOpen(noPane, asked)
	})
}

// The logs of "Beside Health" in the design: what pending lists for its caller,
// and what Health says holds the round. Each answer is written by hand.
func TestPendingBeside(t *testing.T) {
	// round is a round with item A alone, read at 13:00.
	round := func(t *testing.T) *fixture {
		f := newFixture(t)
		f.zone = time.UTC
		f.clock = clocktest.New(minute(60))
		f.addItem("A", "event-log", "event-log", "walden-factory")
		return f
	}
	waits := func(t *testing.T, f *fixture, want ...string) {
		t.Helper()
		var got []string
		for _, l := range healthLinesOf(f.ok(pOrch, "status").stdout) {
			if rest, ok := strings.CutPrefix(l, "  waits on "); ok {
				got = append(got, rest)
			}
		}
		wantLines(t, got, want...)
	}

	t.Run("a result with an open blocking question", func(t *testing.T) {
		f := round(t)
		f.give(0, "A", "wf-spec", "design")
		done := f.close(10, "wf-spec", "A", "design", "done")
		question := f.question(20, "A", "operator", true, "Go on?")
		f.wantOpen(pOrch, done)
		f.wantOpen(noPane, question) // the operator's in Health, the assistant's here
		waits(t, f, "operator: question 1 of A, 40 min")
	})
	t.Run("a question that does not block", func(t *testing.T) {
		f := round(t)
		f.give(0, "A", "wf-spec", "design")
		question := f.question(10, "A", "assistant", false, "Go on?")
		f.wantOpen(noPane, question)
		waits(t, f)
	})
	t.Run("the result of a diagnostic", func(t *testing.T) {
		f := round(t)
		f.event(0, orch, "item.added", "D", map[string]any{"title": "Item D", "kind": "reproduce-first",
			"scope": "diagnostic-only", "source": "plan", "worktrees": []any{map[string]any{
				"repo": "walden-factory", "path": "wt/walden-factory/d", "branch": "d", "base": "origin/main"}}})
		f.give(0, "D", "wf-implementer", "reproduction")
		done := f.close(10, "wf-implementer", "D", "reproduction", "done")
		f.wantOpen(pOrch, done)
		waits(t, f)
	})
	t.Run("a finished round step while an item is open", func(t *testing.T) {
		f := round(t)
		f.give(0, "", "wf-tester", "test")
		test := f.close(10, "wf-tester", "", "test", "done")
		f.wantOpen(noPane, test)
		f.wantOpen(pOrch)
		waits(t, f)
	})
	t.Run("a review after the merge of its item", func(t *testing.T) {
		f := round(t)
		f.mergeAsked(0, "A", "1111111")
		f.mergeMade(1, "A")
		f.give(5, "A", "wf-reviewer", "review")
		f.mergeAsked(6, "A", "1111111")
		f.mergeMade(7, "A")
		review := f.reviewed(10, "A", "major")
		f.wantOpen(pOrch, review)
		waits(t, f)
	})

	// merged is a round whose only item is merged at a minute.
	merged := func(t *testing.T, m int) *fixture {
		f := round(t)
		f.mergeAsked(m, "A", "1111111")
		f.mergeMade(m, "A")
		return f
	}
	const (
		verifyLine = "  #%s wf-tester step.done verify verify"
		testLine   = "  #%s wf-tester step.done test test"
	)
	lines := func(t *testing.T, f *fixture, want ...string) {
		t.Helper()
		var got []string
		for _, l := range section(f.pending(noPane), "== Open for assistant") {
			if !strings.HasPrefix(l, "  factory show") {
				got = append(got, l)
			}
		}
		wantLines(t, got, want...)
		f.wantOpen(pOrch)
	}
	line := func(form string, seq int64, clock string) string {
		return strings.Replace(form, "%s", strconv.FormatInt(seq, 10)+" "+clock, 1)
	}

	t.Run("two round steps assigned together", func(t *testing.T) {
		f := merged(t, 0)
		f.give(0, "", "wf-tester", "verify")
		f.give(1, "", "wf-tester", "test")
		verify := f.close(10, "wf-tester", "", "verify", "done")
		test := f.close(20, "wf-tester", "", "test", "done")
		lines(t, f,
			line(verifyLine, verify, "12:10"), "    open for 50 min",
			line(testLine, test, "12:20"), "    open for 40 min")
		waits(t, f, "assistant: what follows test, 40 min")
	})
	t.Run("the second assigned after the first ended", func(t *testing.T) {
		f := merged(t, 0)
		f.give(0, "", "wf-tester", "verify")
		f.close(10, "wf-tester", "", "verify", "done")
		f.give(15, "", "wf-tester", "test")
		test := f.close(20, "wf-tester", "", "test", "done")
		lines(t, f, line(testLine, test, "12:20"), "    open for 40 min")
		waits(t, f, "assistant: what follows test, 40 min")
	})
	t.Run("the last item merged after the step", func(t *testing.T) {
		f := round(t)
		f.give(0, "", "wf-tester", "verify")
		verify := f.close(10, "wf-tester", "", "verify", "done")
		f.mergeAsked(30, "A", "1111111")
		f.mergeMade(30, "A")
		lines(t, f, line(verifyLine, verify, "12:10"), "    open for 50 min")
		waits(t, f, "assistant: what follows verify, 30 min")
	})
	t.Run("the age after an approval", func(t *testing.T) {
		f := round(t)
		f.give(0, "A", "wf-reviewer", "round0")
		review := f.event(10, "wf-reviewer", "review.round", "A", map[string]any{"round": 0, "on": "design",
			"commits": map[string]any{"walden-factory": "1111111"}, "findings": []any{}})
		f.approved(30, "A", "design", review)
		if out := f.pending(pOrch); !strings.Contains(out, "    open for 50 min\n") {
			t.Errorf("pending counts from the result:\n%s", out)
		}
		f.wantOpen(pOrch, review)
		waits(t, f, "orchestrator: A, next step, 30 min")
	})
}

func TestPendingR4AC1(t *testing.T) {
	t.Run("an invalid line", func(t *testing.T) {
		f := pendingRound(t)
		f.question(1, "A", "assistant", true, "Go on?")
		f.appendRaw("not an event\n")
		r := f.run(noPane, "pending")
		if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "factory log verify") {
			t.Errorf("exit %d\nstdout %s\nstderr %s", r.code, r.stdout, r.stderr)
		}
	})
	t.Run("a log that cannot be read", func(t *testing.T) {
		f := pendingRound(t)
		log := f.at("board", "events.jsonl")
		if err := os.Remove(log); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(log, 0o755); err != nil {
			t.Fatal(err)
		}
		r := f.run(noPane, "pending")
		if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "events.jsonl") {
			t.Errorf("exit %d\nstdout %s\nstderr %s", r.code, r.stdout, r.stderr)
		}
	})
	t.Run("a cut last line", func(t *testing.T) {
		f := pendingRound(t)
		question := f.question(1, "A", "assistant", true, "Go on?")
		f.appendRaw(`{"seq":`)
		f.wantOpen(noPane, question)
	})
	t.Run("no event", func(t *testing.T) {
		f := newFixture(t)
		if out := f.pending(noPane); !strings.HasPrefix(moveLines(out), "no open move found\n") {
			t.Errorf("%q", out)
		}
	})
}

func TestPendingR4AC2(t *testing.T) {
	// every is a round with one open move of each kind.
	every := func(t *testing.T) *fixture {
		f := pendingRound(t)
		f.give(1, "A", "wf-implementer", "implementation")
		f.give(2, "B", "wf-spec", "design")
		f.close(3, "wf-spec", "B", "design", "done")
		// The test comes last: an assignment after it would settle its result.
		f.give(4, "", "wf-tester", "verify")
		f.close(5, "wf-tester", "", "verify", "blocked")
		f.give(6, "", "wf-tester", "test")
		f.close(7, "wf-tester", "", "test", "done")
		f.question(8, "", "assistant", false, "Go on?")
		f.mergeAsked(9, "A", "1111111")
		return f
	}
	panes := []string{noPane, pOrch, pImpl}
	silent := func(t *testing.T, f *fixture, words string) {
		t.Helper()
		for _, pane := range panes {
			out := f.pending(pane)
			if !strings.Contains(out, words) || strings.Contains(out, "== ") || strings.Contains(out, "#") ||
				strings.Contains(out, "no open move") {
				t.Errorf("for %q, want only %q:\n%s", pane, words, out)
			}
		}
	}
	counts := func(t *testing.T, f *fixture) []int {
		t.Helper()
		var n []int
		for _, pane := range panes {
			n = append(n, len(f.open(pane)))
		}
		return n
	}
	closedFile := func(f *fixture) { f.write(f.at("state", "closed"), "") }

	t.Run("open", func(t *testing.T) {
		// Work for the implementer, two results for the orchestrator, and a
		// round step, a question and a merge for the assistant.
		if got := counts(t, every(t)); !slices.Equal(got, []int{3, 2, 1}) {
			t.Fatalf("open moves of the assistant, the orchestrator and the implementer: %v", got)
		}
	})
	t.Run("held, then resumed", func(t *testing.T) {
		f := every(t)
		f.event(20, "assistant", "round.hold", "", map[string]any{})
		silent(t, f, "the round is held")
		f.event(40, "assistant", "round.resume", "", map[string]any{})
		if got := counts(t, f); !slices.Equal(got, []int{3, 2, 1}) {
			t.Errorf("after resume: %v", got)
		}
		if out := f.pending(pImpl); !strings.Contains(out, "    open for 59 min (20 min since resume)\n") {
			t.Errorf("after resume:\n%s", out)
		}
	})
	t.Run("closed by an event", func(t *testing.T) {
		f := every(t)
		f.event(20, "assistant", "round.closed", "", map[string]any{})
		silent(t, f, "the round is closed")
	})
	t.Run("closed by the file", func(t *testing.T) {
		f := every(t)
		closedFile(f)
		silent(t, f, "the round is closed")
	})
	t.Run("held and closed", func(t *testing.T) {
		f := every(t)
		f.event(20, "assistant", "round.hold", "", map[string]any{})
		closedFile(f)
		silent(t, f, "the round is closed")
	})
}

// deafCore is a Core that cannot be asked.
type deafCore struct{}

func (deafCore) Open(context.Context, herdr.OpenOptions) (herdr.Session, error) {
	return nil, errors.New("no answer from Core")
}

func TestPendingR4AC3(t *testing.T) {
	record := func(change func(r *herdr.Terminal)) func(f *fixture) {
		return func(f *fixture) {
			r := f.rig.Records["wf-spec"]
			labels := map[string]string{}
			for k, v := range r.Labels {
				labels[k] = v
			}
			r.Labels = labels
			change(&r)
			f.herdr.Set(r)
		}
	}
	cases := []struct {
		name    string
		pane    string
		change  func(f *fixture)
		deaf    bool
		refusal string
	}{
		{"a terminal that is no member", "t99", nil, false, "identity"},
		{"a worker of another round", pSpec, record(func(r *herdr.Terminal) { r.Labels[herdr.RoundLabel] = "other" }),
			false, "identity"},
		{"a stale registration", pSpec, record(func(r *herdr.Terminal) { r.Labels[herdr.LaunchLabel] = "old" }),
			false, "identity"},
		{"a terminal that has ended", pSpec, record(func(r *herdr.Terminal) { r.State = "exited" }), false, "identity"},
		{"Core cannot be asked", pSpec, nil, true, "identity"},
		{"a folder without state", noPane, func(f *fixture) {
			if err := os.RemoveAll(f.at("state")); err != nil {
				f.t.Fatal(err)
			}
		}, false, "state/"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := pendingRound(t)
			f.question(1, "A", "assistant", true, "Go on?")
			if c.change != nil {
				c.change(f)
			}
			call := func(command string) result {
				if !c.deaf {
					return f.run(c.pane, command)
				}
				f.callerAt(c.pane)
				f.t.Setenv("PATH", f.path)
				var out, warn strings.Builder
				env := f.env([]string{command}, &out, &warn)
				env.Herdr = deafCore{}
				code := Main(env)
				return result{code, out.String(), warn.String()}
			}
			inbox, got := call("inbox"), call("pending")
			if inbox.code != 1 || !strings.Contains(inbox.stderr, c.refusal) {
				t.Fatalf("inbox was not refused for %s: %+v", c.refusal, inbox)
			}
			cause := func(r result) string { first, _, _ := strings.Cut(r.stderr, "\n"); return first }
			if got.code != 1 || got.stdout != "" || cause(got) != cause(inbox) {
				t.Errorf("pending: exit %d\nstdout %s\nstderr %s\ninbox: %s", got.code, got.stdout, got.stderr, inbox.stderr)
			}
		})
	}
}

func TestPendingR4AC6(t *testing.T) {
	const (
		head    = "Not in this list:"
		answers = "  answers and decisions: the Decisions of board/STATUS.md"
		agents  = "  reports about agents: factory status"
	)
	orchestrator := []string{head, answers, agents,
		"  items that are still queued: factory status and the Queue of PLAN.md"}
	assistantLines := []string{head, answers, agents,
		"  the first round step after the last merge, and the close of the round after the delivery: factory status",
		"  failures that the manual test gives only in its text: board/outcome.md"}
	worker := []string{head, answers}

	last := func(t *testing.T, f *fixture, pane string, want []string) {
		t.Helper()
		out := f.pending(pane)
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		i := slices.Index(lines, head)
		if i < 0 {
			t.Fatalf("no last part:\n%s", out)
		}
		wantLines(t, lines[i:], want...)
		if strings.Contains(out, "nothing to do") {
			t.Errorf("for %q:\n%s", pane, out)
		}
	}
	each := func(t *testing.T, f *fixture) {
		t.Helper()
		last(t, f, pOrch, orchestrator)
		last(t, f, noPane, assistantLines)
		last(t, f, pImpl, worker)
	}

	t.Run("four queued items", func(t *testing.T) {
		f := pendingRound(t)
		f.addItem("C", "", "item-c", "walden-factory")
		f.addItem("E", "", "item-e", "walden-factory")
		for _, pane := range []string{noPane, pOrch, pImpl} {
			f.wantOpen(pane)
			if out := f.pending(pane); !strings.HasPrefix(moveLines(out), "no open move found\n") {
				t.Errorf("for %q:\n%s", pane, out)
			}
		}
		each(t, f)
	})
	t.Run("every item merged and no round step", func(t *testing.T) {
		f := pendingRound(t)
		for _, item := range []string{"A", "B"} {
			f.mergeAsked(1, item, "1111111")
			f.mergeMade(2, item)
		}
		each(t, f)
	})
	t.Run("one move", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "A", "wf-implementer", "implementation")
		f.give(2, "B", "wf-spec", "design")
		f.close(3, "wf-spec", "B", "design", "done")
		f.question(4, "", "assistant", false, "Go on?")
		for _, pane := range []string{noPane, pOrch, pImpl} {
			if n := len(f.open(pane)); n != 1 {
				t.Fatalf("for %q: %d moves", pane, n)
			}
		}
		each(t, f)
	})
}

// approved appends the approval of a phase that names the round it rests on.
func (f *fixture) approved(m int, item, phase string, ref int64) {
	f.t.Helper()
	log, err := eventlog.Open(f.dir, func() time.Time { return minute(m) }, "0.4.0")
	if err != nil {
		f.t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"feature": "event-log", "phase": phase,
		"commits": map[string]any{"walden-factory": "1111111"}, "walden": "0.21.0"})
	if err != nil {
		f.t.Fatal(err)
	}
	e := board.Event{Actor: "assistant", Type: "approval", Item: &item, Ref: &ref, Data: data}
	if _, err := log.Append(e, nil); err != nil {
		f.t.Fatal(err)
	}
}

// shownFixture is a round in which wf-spec was given a step of A that was then
// given to another agent, who closed it.
func shownFixture(t *testing.T) (f *fixture, first, again, done int64) {
	f = pendingRound(t)
	first = f.give(1, "A", "wf-spec", "design")
	again = f.give(5, "A", "wf-implementer", "design")
	done = f.close(6, "wf-implementer", "A", "design", "done")
	return f, first, again, done
}

func TestPendingR1AC5(t *testing.T) {
	const title = "== Settled before you saw them"
	num := func(seq int64) string { return strconv.FormatInt(seq, 10) }

	t.Run("an assignment given to another", func(t *testing.T) {
		f, first, again, done := shownFixture(t)
		out := f.pending(pSpec)
		f.wantOpen(pSpec)
		wantLines(t, section(out, title),
			"  #"+num(first)+" 12:01 wf-orchestrator item.assigned A design to wf-spec",
			"    settled by #"+num(again)+" 12:05 wf-orchestrator item.assigned A design to wf-implementer")
		second := f.pending(pImpl)
		f.wantOpen(pImpl)
		wantLines(t, section(second, title),
			"  #"+num(again)+" 12:05 wf-orchestrator item.assigned A design to wf-implementer",
			"    settled by #"+num(done)+" 12:06 wf-implementer step.done A design")
		f.ok(pSpec, "inbox")
		if out := f.pending(pSpec); strings.Contains(out, title) {
			t.Errorf("after an inbox:\n%s", out)
		}
	})
	t.Run("more than five", func(t *testing.T) {
		for _, n := range []int{5, 7} {
			f := pendingRound(t)
			for i := range n + 1 {
				f.give(2*i+1, "A", "wf-spec", "design")
				f.close(2*i+2, "wf-spec", "A", "design", "done")
			}
			out := f.pending(pOrch)
			// The last result is open; each of the n before it was settled by the
			// assignment that followed.
			results := []int64{}
			for _, e := range f.events() {
				if e.Type == "step.done" {
					results = append(results, e.Seq)
				}
			}
			past := results[:n]
			note := "  2 others, older than these, are not listed"
			if len(past) <= 5 {
				if strings.Contains(out, "older than these") {
					t.Errorf("%d settled:\n%s", len(past), out)
				}
			} else {
				past = past[len(past)-5:]
				if !strings.Contains(out, note+"\n") {
					t.Errorf("%d settled, no %q:\n%s", n, note, out)
				}
			}
			if got := seqsUnder(out, title); !slices.Equal(got, past) {
				t.Errorf("%d steps: listed %v, want %v\n%s", n, got, past, out)
			}
		}
	})
	t.Run("a cursor ahead of the events in memory", func(t *testing.T) {
		f, first, _, _ := shownFixture(t)
		older := f.events()
		f.note()
		f.setCursor("wf-spec", strconv.FormatInt(f.seq(), 10)+"\n")
		p := &reading{c: &Context{Factory: f.dir}, events: older}
		fresh, ok := p.fresh("wf-spec", "spec")
		if !ok || len(fresh) != 0 || len(p.unknown) != 0 || has(fresh, first) {
			t.Errorf("fresh %v, known %v, unknown %v", fresh, ok, p.unknown)
		}
		f.setCursor("wf-spec", strconv.FormatInt(f.seq()+1, 10)+"\n")
		p = &reading{c: &Context{Factory: f.dir}, events: older}
		if _, ok := p.fresh("wf-spec", "spec"); ok || !slices.Equal(p.unknown, []string{"wf-spec"}) {
			t.Errorf("past the log: known %v, unknown %v", ok, p.unknown)
		}
	})
}

const handOffTitle = "== Hand-offs with no confirmed arrival"

// refusedPrompt is a round in which Core did not take the prompt for the assignment
// of a step of A to wf-spec.
func refusedPrompt(t *testing.T) (*fixture, int64) {
	f := pendingRound(t)
	f.worktree("walden-factory", "event-log")
	f.herdr.Before = func(_ context.Context, q herdrtest.Request) error {
		if q.Method == "terminal.send" {
			return errors.New("not sent")
		}
		return nil
	}
	f.ok(pOrch, "assign", "A", "--to", "wf-spec", "--step", "design")
	f.herdr.Before = nil
	if f.record("wf-spec") != "(no file)" {
		t.Fatalf("the refused prompt is recorded: %q", f.record("wf-spec"))
	}
	return f, f.seq()
}

func TestPendingR2AC1(t *testing.T) {
	t.Run("a prompt that Core refused", func(t *testing.T) {
		f, assigned := refusedPrompt(t)
		for _, pane := range []string{noPane, pOrch} {
			if got := seqsUnder(f.pending(pane), handOffTitle); !slices.Equal(got, []int64{assigned}) {
				t.Errorf("for %q: %v, want %v\n%s", pane, got, assigned, f.pending(pane))
			}
		}
		for _, pane := range []string{pSpec, pImpl} {
			if out := f.pending(pane); strings.Contains(out, "Hand-offs") {
				t.Errorf("a worker gets the list:\n%s", out)
			}
		}
		f.ok(pSpec, "inbox")
		if out := f.pending(noPane); strings.Contains(out, "Hand-offs") {
			t.Errorf("after an inbox of the holder:\n%s", out)
		}
	})
	t.Run("an event of the holder in the scope", func(t *testing.T) {
		f := pendingRound(t)
		assigned := f.give(1, "A", "wf-spec", "design")
		f.event(2, "wf-spec", "note", "B", map[string]any{})
		f.event(3, "wf-implementer", "note", "A", map[string]any{})
		if got := seqsUnder(f.pending(noPane), handOffTitle); !slices.Equal(got, []int64{assigned}) {
			t.Fatalf("after notes of others and elsewhere: %v", got)
		}
		f.event(4, "wf-spec", "note", "A", map[string]any{})
		if out := f.pending(noPane); strings.Contains(out, "Hand-offs") {
			t.Errorf("after a note of the holder:\n%s", out)
		}
	})
	// An item may have the name of a round step: they are two scopes.
	t.Run("an item named like the round step", func(t *testing.T) {
		f := pendingRound(t)
		f.addItem("test", "", "item-test", "walden-factory")
		assigned := f.give(1, "", "wf-tester", "test")
		f.event(2, "wf-tester", "note", "test", map[string]any{})
		if got := seqsUnder(f.pending(noPane), handOffTitle); !slices.Equal(got, []int64{assigned}) {
			t.Errorf("after a note about the item: %v, want %d", got, assigned)
		}
	})
	t.Run("what the holder wrote before counts for nothing", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "A", "wf-spec", "design")
		f.ok(pSpec, "inbox")
		f.close(2, "wf-spec", "A", "design", "done")
		again := f.give(3, "A", "wf-spec", "fixes")
		if got := seqsUnder(f.pending(noPane), handOffTitle); !slices.Equal(got, []int64{again}) {
			t.Errorf("the second hand-off: %v, want %d\n%s", got, again, f.pending(noPane))
		}
	})
	t.Run("a step that went to another holder", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "A", "wf-spec", "design")
		second := f.give(2, "A", "wf-implementer", "design")
		if got := seqsUnder(f.pending(noPane), handOffTitle); !slices.Equal(got, []int64{second}) {
			t.Errorf("hand-offs %v, want %d\n%s", got, second, f.pending(noPane))
		}
	})
	t.Run("delivered, and assigned to oneself", func(t *testing.T) {
		f := pendingRound(t)
		f.worktree("walden-factory", "event-log")
		f.ok(pOrch, "assign", "A", "--to", "wf-spec", "--step", "design")
		f.event(2, "wf-implementer", "item.assigned", "B", map[string]any{"to": "wf-implementer", "step": "design"})
		for _, pane := range []string{noPane, pOrch} {
			if out := f.pending(pane); strings.Contains(out, "Hand-offs") {
				t.Errorf("for %q:\n%s", pane, out)
			}
		}
	})
	// The prompt record is read before the cursor. A pipe in place of the
	// record holds the reading there while the test moves the cursor.
	t.Run("the order of the two readings", func(t *testing.T) {
		f := pendingRound(t)
		assigned := f.give(1, "A", "wf-spec", "design")
		if got := seqsUnder(f.pending(noPane), handOffTitle); !slices.Equal(got, []int64{assigned}) {
			t.Fatalf("before: %v", got)
		}
		if err := os.MkdirAll(f.at("state", "cursors"), 0o755); err != nil {
			t.Fatal(err)
		}
		pipe := f.at("state", "cursors", "wf-spec.prompted")
		if err := syscall.Mkfifo(pipe, 0o600); err != nil {
			t.Fatal(err)
		}
		call := f.launch(noPane, "pending")
		var writer *os.File
		open := func() bool {
			var err error
			writer, err = os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
			if err != nil && !errors.Is(err, syscall.ENXIO) {
				t.Fatal(err)
			}
			return err == nil
		}
		// A test that fails lets a reading that still waits go on.
		t.Cleanup(func() {
			if writer == nil {
				open()
			}
			if writer != nil {
				writer.Close()
			}
		})
		until(t, "the reading of the prompt record", func() bool { return call.ended() || open() })
		if call.ended() {
			t.Fatalf("pending did not read the record:\n%s%s", call.stdout, call.stderr)
		}
		f.setCursor("wf-spec", strconv.FormatInt(assigned, 10)+"\n")
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		writer = nil
		r := call.result()
		if r.code != 0 || strings.Contains(r.stdout, "Hand-offs") {
			t.Errorf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	})
}

func TestPendingR2AC2(t *testing.T) {
	f, assigned := refusedPrompt(t)
	f.clock.Advance(17 * time.Minute) // clock-bound
	for _, pane := range []string{noPane, pOrch} {
		out := f.pending(pane)
		// The command recorded the assignment at the time of the clock.
		wantLines(t, section(out, handOffTitle),
			"  #"+strconv.FormatInt(assigned, 10)+" 13:00 wf-orchestrator item.assigned A design to wf-spec",
			"    17 min. The text may have arrived. To check: factory agents read wf-spec, or the factory inbox of wf-spec itself")
		for _, word := range []string{"failed", "lost", "factory assign", "factory agents send"} {
			if strings.Contains(out, word) {
				t.Errorf("for %q the text says %q:\n%s", pane, word, out)
			}
		}
	}
}

// launchPhase puts the launch of an agent in a phase, in the register.
func (f *fixture) launchPhase(name string, phase roundpkg.LaunchPhase) {
	f.t.Helper()
	l := f.rig.Register.Members[name]
	l.Phase = phase
	f.rig.Register.Members[name] = l
	(&coreRound{fixture: f, folder: f.rig.Folder, reg: f.rig.Register}).save()
}

func TestPendingR2AC3(t *testing.T) {
	count := func(t *testing.T, f *fixture) []string {
		t.Helper()
		var lines []string
		for _, l := range strings.Split(f.pending(noPane), "\n") {
			if strings.HasPrefix(l, "events new for ") {
				lines = append(lines, l)
			}
		}
		return lines
	}
	f := pendingRound(t)
	f.give(1, "A", "wf-spec", "design")
	first := f.close(10, "wf-spec", "A", "design", "done")
	f.give(11, "B", "wf-spec", "design")
	f.close(12, "wf-spec", "B", "design", "done")
	// The orchestrator is not ready: its row counts all the same.
	f.launchPhase(orch, roundpkg.Bound)
	wantLines(t, count(t, f), "events new for wf-orchestrator: 2, the oldest #"+strconv.FormatInt(first, 10)+", 50 min")
	f.launchPhase(orch, roundpkg.Ready)
	if out := f.pending(pOrch); strings.Contains(out, "events new for") {
		t.Errorf("the orchestrator is given the count:\n%s", out)
	}
	f.ok(pOrch, "inbox")
	wantLines(t, count(t, f), "events new for wf-orchestrator: none")

	// An answer whose prompt was delivered was shown.
	f.question(13, "A", "assistant", true, "Go on?")
	f.report(orch, "idle", 300)
	f.ok(noPane, "answer", "1", "--text", "Yes", "--by", "operator")
	if got, want := f.record(orch), strconv.FormatInt(f.seq(), 10)+"\n"; f.last().Type != "question.answered" || got != want {
		t.Fatalf("the answer was not delivered: %s %q, want %q", f.last().Type, got, want)
	}
	wantLines(t, count(t, f), "events new for wf-orchestrator: none")

	f.write(f.at("team.tsv"), "wf-spec\tspec\tclaude\tnone\t-\n")
	wantLines(t, count(t, f), "events new for the orchestrator: team.tsv has no agent with that role")
	if err := os.Remove(f.at("team.tsv")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(f.at("team.tsv"), 0o755); err != nil {
		t.Fatal(err)
	}
	wantLines(t, count(t, f), "events new for the orchestrator: unknown, team.tsv: is a directory")
}

func TestPendingR2AC4(t *testing.T) {
	// A damaged file of each kind: a cursor that is no number, a cursor past
	// the last event and a prompt record that cannot be read. A directory in
	// its place cannot be read by any user.
	damage := map[string]func(f *fixture, agent string) string{
		"a word": func(f *fixture, agent string) string {
			f.setCursor(agent, "word\n")
			return "unknown what was shown to " + agent + ": state/cursors/" + agent + " does not hold a number and a newline"
		},
		"past the end": func(f *fixture, agent string) string {
			f.setCursor(agent, "999\n")
			return "unknown what was shown to " + agent + ": state/cursors/" + agent + " holds 999, past the last event of the log"
		},
		"a record that cannot be read": func(f *fixture, agent string) string {
			if err := os.MkdirAll(f.at("state", "cursors", agent+".prompted"), 0o755); err != nil {
				f.t.Fatal(err)
			}
			return "unknown what was shown to " + agent + ": state/cursors/" + agent + ".prompted: is a directory"
		},
	}
	for name, harm := range damage {
		// The holder, the orchestrator and the caller, one at a time.
		for _, agent := range []string{"wf-spec", orch, "assistant"} {
			t.Run(name+" of "+agent, func(t *testing.T) {
				f := pendingRound(t)
				held := f.give(1, "A", "wf-spec", "design")
				f.give(2, "B", "wf-implementer", "design")
				f.close(3, "wf-implementer", "B", "design", "done")
				question := f.question(4, "", "assistant", false, "Go on?")
				line := harm(f, agent)
				out := f.pending(noPane)
				if !strings.Contains(out, line+"\n") {
					t.Errorf("no line %q:\n%s", line, out)
				}
				if strings.Count(out, "unknown what was shown") != 1 {
					t.Errorf("not one line for the agent:\n%s", out)
				}
				f.wantOpen(noPane, question)
				arrived := slices.Contains(seqsUnder(out, handOffTitle), held)
				counted := strings.Contains(out, "events new for "+orch+":")
				if arrived != (agent != "wf-spec") || counted != (agent != orch) {
					t.Errorf("%s: hand-off %v, count %v:\n%s", agent, arrived, counted, out)
				}
			})
		}
	}
	t.Run("two agents at once", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "A", "wf-spec", "design")
		f.give(2, "B", "wf-implementer", "design")
		first := damage["a word"](f, "wf-spec")
		second := damage["past the end"](f, "wf-implementer")
		out := f.pending(noPane)
		for _, line := range []string{first, second} {
			if !strings.Contains(out, line+"\n") {
				t.Errorf("no line %q:\n%s", line, out)
			}
		}
		if strings.Contains(out, "Hand-offs") {
			t.Errorf("an arrival is claimed:\n%s", out)
		}
	})
	t.Run("no file", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "A", "wf-spec", "design")
		if out := f.pending(noPane); strings.Contains(out, "unknown") {
			t.Errorf("%s", out)
		}
	})
}

func TestPendingNFR2(t *testing.T) {
	const hostile = "a\x1b[2Kb\rc\ad\u009be\u2028f\u2029g"
	const shownAs = "a\ufffd[2Kb\ufffdc\ufffdd\ufffde\ufffdf\ufffdg"
	f := pendingRound(t)
	f.event(0, orch, "item.added", "D", map[string]any{"title": "Item D", "kind": "reproduce-first",
		"scope": "diagnostic-only", "source": "plan", "worktrees": []any{map[string]any{
			"repo": "walden-factory", "path": "wt/walden-factory/d", "branch": "d", "base": "origin/main"}}})
	f.give(1, "D", "wf-implementer", "reproduction")
	f.close(2, "wf-implementer", "D", "reproduction", "done")
	f.event(3, "assistant", "decision", "D", map[string]any{"decision": hostile + " " + strings.Repeat("x", 300), "by": "operator"})
	f.give(4, "A", "wf-spec", "design")
	f.event(5, "wf-spec", "step.blocked", "A", map[string]any{"step": "design", "reason": hostile})
	f.question(6, "", "assistant", true, hostile)

	// A decision is in what settled the diagnostic, a reason and a question in
	// the open moves.
	for _, c := range []struct{ pane, want string }{
		{pOrch, "      " + shownAs + " " + strings.Repeat("x", 200-len([]rune(hostile))-1) + "\n"},
		{pOrch, "      " + shownAs + "\n"},
		{noPane, "      " + shownAs + "\n"},
	} {
		out := f.pending(c.pane)
		if !strings.Contains(out, c.want) {
			t.Errorf("for %q, no %q:\n%q", c.pane, c.want, out)
		}
		for _, r := range out {
			if r != '\n' && unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
				t.Errorf("for %q: control character %U:\n%q", c.pane, r, out)
				break
			}
		}
	}
	// inbox prints what it printed before.
	if out := f.ok(noPane, "inbox").stdout; !strings.Contains(out, "    "+hostile+"\n") {
		t.Errorf("inbox: %q", out)
	}

	// A review is printed with the closing line that inbox gives it.
	f = pendingRound(t)
	f.give(1, "A", "wf-reviewer", "review")
	review := "#" + strconv.FormatInt(f.reviewed(2, "A", "blocker"), 10) + " "
	lines := section(f.pending(pOrch), "== Open for ")
	for _, l := range strings.Split(f.ok(pOrch, "inbox").stdout, "\n") {
		if strings.HasPrefix(l, review) {
			if !strings.Contains(l, " DONE A review @ ") || !slices.Contains(lines, "  "+l) {
				t.Errorf("inbox gives %q, pending %q", l, lines)
			}
			return
		}
	}
	t.Errorf("inbox has no line of the review %s", review)
}

// mark writes the wait mark of an actor beside its lock file. A held one is
// that of a process that lives, as far as a look can tell.
func (f *fixture) mark(actor, content string, held bool) (release func()) {
	f.t.Helper()
	f.write(f.lockFile(actor), "")
	path := f.at("state", "cursors", actor+".wait")
	f.write(path, content)
	if !held {
		return func() {}
	}
	return hold(f.t, path)
}

// waitsOf are the lines on waits.
func waitsOf(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "wait of ") {
			lines = append(lines, l)
		}
	}
	return lines
}

const (
	sentence = " This does not show that a chat will be woken."
	noOrch   = "wait of " + orch + ": none runs"
)

func runsLine(actor, pid string) string {
	return "wait of " + actor + ": runs, process " + pid + "." + sentence
}

func TestPendingR3AC1(t *testing.T) {
	const (
		kill    = " To end it without moving its cursor: kill 4242."
		noID    = "wait of assistant: unknown: state/cursors/assistant.wait is held, with no process ID in it"
		busy    = "wait of assistant: unknown: another command holds state/cursors/assistant.lock, a prompt on its way does so for up to 10 seconds, read again"
		unknown = "wait of assistant: unknown: state/cursors/assistant."
	)
	held := func(content string) func(f *fixture) {
		return func(f *fixture) { f.mark("assistant", content, true) }
	}
	closed := func(name string) func(f *fixture) {
		return func(f *fixture) {
			f.mark("assistant", "4242\n", false)
			if err := os.Chmod(f.at("state", "cursors", name), 0); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	cases := []struct {
		name  string
		setup func(f *fixture)
		want  string
		root  bool // root reads the file all the same
	}{
		{"no mark", func(*fixture) {}, "wait of assistant: none runs", false},
		{"a mark of a wait that ended", func(f *fixture) { f.mark("assistant", "4242\n", false) },
			"wait of assistant: none runs", false},
		{"a free mark with 0", func(f *fixture) { f.mark("assistant", "0\n", false) },
			"wait of assistant: none runs", false},
		{"a held mark", held("4242\n"), runsLine("assistant", "4242") + kill, false},
		{"held 0", held("0\n"), noID, false},
		{"held -1", held("-1\n"), noID, false},
		{"held 1", held("1\n"), noID, false},
		{"held word", held("word\n"), noID, false},
		{"held nothing", held(""), noID, false},
		{"the lock is busy", func(f *fixture) {
			f.mark("assistant", "4242\n", true)
			hold(f.t, f.lockFile("assistant"))
		}, busy, false},
		{"the lock was removed", func(f *fixture) {
			f.mark("assistant", "4242\n", true)
			if err := os.Remove(f.lockFile("assistant")); err != nil {
				f.t.Fatal(err)
			}
		}, unknown + "lock: no such file or directory", false},
		{"the mark cannot be read", closed("assistant.wait"), unknown + "wait: permission denied", true},
		{"the lock cannot be opened", closed("assistant.lock"), unknown + "lock: permission denied", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.root && os.Geteuid() == 0 {
				t.Log("not run as root: a file without permission is still read")
				return
			}
			f := pendingRound(t)
			c.setup(f)
			out := f.pending(noPane)
			wantLines(t, waitsOf(out), c.want, noOrch)
			if got := strings.Count(out, "kill "); got != strings.Count(c.want, "kill ") {
				t.Errorf("%d commands:\n%s", got, out)
			}
		})
	}
	t.Run("the orchestrator has the command for its own", func(t *testing.T) {
		f := pendingRound(t)
		f.mark(orch, "4242\n", true)
		wantLines(t, waitsOf(f.pending(pOrch)), runsLine(orch, "4242")+kill)
	})
}

func TestPendingR3AC2(t *testing.T) {
	f := pendingRound(t)
	f.mark(orch, "777\n", true)
	out := f.pending(noPane)
	wantLines(t, waitsOf(out), "wait of assistant: none runs", runsLine(orch, "777"))
	if strings.Contains(out, "kill ") {
		t.Errorf("a command for the wait of another:\n%s", out)
	}
	f.mark("assistant", "888\n", true)
	if out := f.pending(pOrch); strings.Contains(out, "888") || strings.Contains(out, "wait of assistant") {
		t.Errorf("the orchestrator is told of the assistant:\n%s", out)
	}
	for _, pane := range []string{pSpec, pImpl} {
		if out := f.pending(pane); strings.Contains(out, "wait of ") {
			t.Errorf("a worker is told of waits:\n%s", out)
		}
	}
	// Without an orchestrator, or a roster that can be read, the line says so.
	f.write(f.at("team.tsv"), "wf-spec\tspec\tclaude\tnone\t-\n")
	wantLines(t, waitsOf(f.pending(noPane))[1:],
		"wait of the orchestrator: unknown: team.tsv has no agent with that role")
}

func TestPendingR3AC3(t *testing.T) {
	f := pendingRound(t)
	// A wait that goes on without a reader prints a closed step to nobody.
	running := f.start(pOrch, "--limit", "600")
	f.event(1, orch, "item.assigned", "A", map[string]any{"to": "wf-spec", "step": "design"})
	pid := strconv.Itoa(os.Getpid())
	for pane, want := range map[string]string{noPane: runsLine(orch, pid),
		pOrch: runsLine(orch, pid) + " To end it without moving its cursor: kill " + pid + "."} {
		out := f.pending(pane)
		if !slices.Contains(waitsOf(out), want) {
			t.Errorf("for %q, no %q:\n%s", pane, want, out)
		}
		for _, word := range []string{"watching", "watches", "will be called", "somebody"} {
			if strings.Contains(out, word) {
				t.Errorf("for %q the text says %q:\n%s", pane, word, out)
			}
		}
		if strings.Count(out, "runs, process") != strings.Count(out, sentence) {
			t.Errorf("for %q a running wait without the sentence:\n%s", pane, out)
		}
	}
	running.goesOn()
}

func TestPendingR4AC2Whole(t *testing.T) {
	for _, how := range []string{"held", "closed"} {
		t.Run(how, func(t *testing.T) {
			f := pendingRound(t)
			f.give(1, "A", "wf-spec", "design")
			f.give(2, "B", "wf-implementer", "design")
			f.close(3, "wf-implementer", "B", "design", "done")
			f.question(4, "", "assistant", false, "Go on?")
			f.mark(orch, "777\n", true)
			before := f.pending(noPane)
			for _, part := range []string{"== Open for assistant", "== Hand-offs", "events new for " + orch + ": "} {
				if !strings.Contains(before, part) {
					t.Fatalf("no %q to hide:\n%s", part, before)
				}
			}
			typ := "round.hold"
			if how == "closed" {
				typ = "round.closed"
			}
			f.event(5, "assistant", typ, "", map[string]any{})
			wantLines(t, strings.Split(strings.TrimSuffix(f.pending(noPane), "\n"), "\n"),
				"wait of assistant: none runs", runsLine(orch, "777"),
				map[string]string{"held": "the round is held: no move is listed until it resumes",
					"closed": "the round is closed: no move is listed"}[how])
		})
	}
}

func TestPendingR4AC4(t *testing.T) {
	// full is a round with something to show in every part.
	full := func(t *testing.T) *fixture {
		f := pendingRound(t)
		f.give(1, "A", "wf-spec", "design")                 // 4: a hand-off
		f.give(2, "B", "wf-implementer", "design")          // 5: settled
		f.close(3, "wf-implementer", "B", "design", "done") // 6: open for the orchestrator
		f.question(4, "", "assistant", false, "Go on?")     // 7: open for the assistant
		f.setCursor("wf-tester", "word\n")
		return f
	}
	states := map[string]func(f *fixture){
		"no state/cursors": func(f *fixture) {
			if err := os.RemoveAll(f.at("state", "cursors")); err != nil {
				f.t.Fatal(err)
			}
		},
		"a lock file removed": func(f *fixture) {
			f.mark("assistant", "4242\n", false)
			if err := os.Remove(f.lockFile("assistant")); err != nil {
				f.t.Fatal(err)
			}
		},
		"a held mark": func(f *fixture) { f.mark(orch, "4242\n", true) },
	}
	for name, setup := range states {
		t.Run(name, func(t *testing.T) {
			f := full(t)
			setup(f)
			age(t, f.dir)
			before := snapshot(t, f.dir)
			f.herdr.ResetCalls()
			for range 2 {
				for _, pane := range []string{noPane, pOrch, pSpec, pImpl} {
					f.pending(pane)
				}
			}
			if after := snapshot(t, f.dir); after != before {
				t.Errorf("the factory folder changed:\n%s\nbefore:\n%s", after, before)
			}
			for _, call := range f.herdr.Calls() {
				if call.Method == "terminal.send" || call.Method == "terminal.run" || call.Method == "terminal.kill" {
					t.Errorf("an input to Core: %+v", call)
				}
			}
			// The next inbox prints what the test wrote out: the step closed
			// for the orchestrator, the question for the assistant, and the
			// assignment for its holder.
			for pane, want := range map[string][]int64{pOrch: {6}, noPane: {7}, pSpec: {4}} {
				if got := printed(f.ok(pane, "inbox").stdout); !slices.Equal(got, want) {
					t.Errorf("inbox of %q: %v, want %v", pane, got, want)
				}
			}
		})
	}
}

// stopped holds the next call that takes the lock of an actor, once armed, and
// tells of a call that waits for it.
type stopped struct {
	armed       atomic.Bool
	at, waiting chan struct{}
	release     chan struct{}
	released    sync.Once
}

func stopAt(f *fixture, actor string) *stopped {
	s := &stopped{at: make(chan struct{}), waiting: make(chan struct{}, 1), release: make(chan struct{})}
	f.lockHooks = LockHooks{
		BeforeLock: func(got string) {
			if got == actor {
				select {
				case s.waiting <- struct{}{}:
				default:
				}
			}
		},
		AfterLock: func(got string) {
			if got == actor && s.armed.CompareAndSwap(true, false) {
				close(s.at)
				<-s.release
			}
		},
	}
	f.t.Cleanup(s.goOn)
	return s
}

func (s *stopped) goOn() { s.released.Do(func() { close(s.release) }) }

func (s *stopped) await(t *testing.T, what string, c chan struct{}) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatalf("waited in vain for %s", what)
	}
}

func TestPendingR4AC5(t *testing.T) {
	// once checks that a wait ended with the event, shown once.
	once := func(t *testing.T, r result, seq int64) {
		t.Helper()
		if r.code != 0 || !slices.Equal(printed(r.stdout), []int64{seq}) || r.stderr != "" {
			t.Errorf("the wait: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
	t.Run("a wait that starts during a look", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "A", "wf-spec", "design")
		f.mark(orch, "4242\n", false) // of a wait that ended
		s := stopAt(f, orch)
		s.armed.Store(true)
		reading := f.launch(pOrch, "pending")
		s.await(t, "the look", s.at)
		done := f.close(2, "wf-spec", "A", "design", "done")
		other := f.start(pImpl, "--limit", "600")
		starting := f.launch(pOrch, "wait", "--limit", "600")
		s.await(t, "the wait to wait for the lock", s.waiting)
		other.goesOn()
		starting.goesOn()
		s.goOn()
		if r := reading.result(); r.code != 0 || !strings.Contains(r.stdout, "wait of "+orch+": none runs") {
			t.Errorf("the reading: %+v", r)
		}
		once(t, starting.result(), done)
	})
	t.Run("a wait that runs and has an event to print", func(t *testing.T) {
		f := pendingRound(t)
		f.give(1, "A", "wf-spec", "design")
		s := stopAt(f, orch)
		running := f.start(pOrch, "--limit", "600")
		other := f.start(pImpl, "--limit", "600")
		s.armed.Store(true)
		reading := f.launch(pOrch, "pending")
		s.await(t, "the look", s.at)
		done := f.close(2, "wf-spec", "A", "design", "done")
		f.clock.Advance(tick)
		s.await(t, "the wait to wait for the lock", s.waiting)
		running.goesOn()
		other.goesOn()
		s.goOn()
		if r := reading.result(); r.code != 0 || !strings.Contains(r.stdout, "runs, process "+strconv.Itoa(os.Getpid())) {
			t.Errorf("the reading: %+v", r)
		}
		once(t, running.result(), done)
	})
	t.Run("the lock is held by a wait", func(t *testing.T) {
		f := pendingRound(t)
		f.mark(orch, "4242\n", false)
		release := hold(t, f.lockFile(orch))
		other := f.start(pImpl, "--limit", "600")
		reading := f.launch(pOrch, "pending").result()
		wantLines(t, waitsOf(reading.stdout),
			"wait of "+orch+": unknown: another command holds state/cursors/"+orch+
				".lock, a prompt on its way does so for up to 10 seconds, read again")
		other.goesOn()
		release()
	})
}

func TestPendingUnknown(t *testing.T) {
	const (
		busy = "wait of " + orch + ": unknown: another command holds state/cursors/" + orch +
			".lock, a prompt on its way does so for up to 10 seconds, read again"
		noID = "wait of " + orch + ": unknown: state/cursors/" + orch + ".wait is held, with no process ID in it"
	)
	// asked is a round in which the orchestrator asked the assistant.
	asked := func(t *testing.T) *fixture {
		f := pendingRound(t)
		f.question(1, "A", "assistant", true, "Go on?")
		return f
	}
	answer := []string{"answer", "1", "--text", "Ship it", "--by", "operator"}
	sends := func(f *fixture) int {
		n := 0
		for _, call := range f.herdr.Calls() {
			if call.Method == "terminal.send" {
				n++
			}
		}
		return n
	}
	// read is what the orchestrator and the assistant read of its wait.
	read := func(t *testing.T, f *fixture, want string) {
		t.Helper()
		for _, pane := range []string{pOrch, noPane} {
			out := f.pending(pane)
			if !slices.Contains(waitsOf(out), want) || strings.Contains(out, "kill ") {
				t.Errorf("for %q, want %q and no command:\n%s", pane, want, out)
			}
		}
	}

	t.Run("for a moment", func(t *testing.T) {
		f := asked(t)
		f.mark(orch, "4242\n", false)
		at, release := make(chan struct{}), make(chan struct{})
		var released sync.Once
		goOn := func() { released.Do(func() { close(release) }) }
		f.herdr.Before = func(_ context.Context, q herdrtest.Request) error {
			if q.Method == "terminal.send" {
				close(at)
				<-release
				return errors.New("not sent")
			}
			return nil
		}
		answering := f.launch(noPane, answer...)
		t.Cleanup(goOn)
		select {
		case <-at:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatalf("no prompt:\n%s%s", answering.stdout, answering.stderr)
		}
		read(t, f, busy)
		goOn()
		if r := answering.result(); r.code != 0 {
			t.Fatalf("%+v", r)
		}
		read(t, f, noOrch)
	})
	t.Run("for good, a mark held with 0", func(t *testing.T) {
		f := asked(t)
		f.mark(orch, "0\n", true)
		f.ok(noPane, answer...)
		if n := sends(f); n != 0 {
			t.Errorf("%d prompts to a wait that seems to run", n)
		}
		if board := f.bytesOf(f.at("board", "STATUS.md")); !strings.Contains(board, "Ship it") {
			t.Errorf("the answer is not in the Decisions:\n%s", board)
		}
		read(t, f, noID)
	})
	t.Run("a lock that stays busy", func(t *testing.T) {
		f := asked(t)
		f.mark(orch, "4242\n", false)
		release := hold(t, f.lockFile(orch))
		before := f.clock.Count(cursorLimit)
		answering := f.launch(noPane, answer...)
		until(t, "the prompt to wait for the lock", func() bool { return f.clock.Count(cursorLimit) > before })
		f.clock.Advance(cursorLimit)
		if r := answering.result(); r.code != 0 {
			t.Fatalf("%+v", r)
		}
		if n := sends(f); n != 1 {
			t.Errorf("%d prompts, want one after the limit", n)
		}
		read(t, f, busy)
		release()
	})
}

func TestPendingNFR1(t *testing.T) {
	f := pendingRound(t)
	f.path = t.TempDir() // no program can be found
	calls := func(pane, command string) []string {
		f.herdr.ResetCalls()
		f.ok(pane, command)
		methods := []string{}
		for _, call := range f.herdr.Calls() {
			methods = append(methods, call.Method)
		}
		return methods
	}
	inbox, got := calls(pSpec, "inbox"), calls(pSpec, "pending")
	if len(inbox) != 2 || !slices.Equal(inbox, got) || got[1] != "terminal.get" {
		t.Errorf("a worker: inbox %q, pending %q", inbox, got)
	}
	if got := calls(noPane, "pending"); len(got) != 0 {
		t.Errorf("the assistant outside Core: %q", got)
	}
}

// A review of the integration does not end a wait of the assistant: only the
// reading at its end shows that review.
func TestPendingR3AC6(t *testing.T) {
	f := waiting(t)
	f.give(0, "", "wf-reviewer", "integration")
	wait := f.start(noPane, "--limit", "60")
	review := f.reviewed(1, "", "blocker")
	wait.advance(60 * time.Second) // clock-bound
	if r := wait.result(); r.code != 0 || !strings.HasPrefix(r.stdout, "nothing new after 60 s\n") {
		t.Fatalf("the wait at its limit: %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if got := f.open(noPane); !slices.Equal(got, []int64{review}) {
		t.Errorf("open for the assistant: %v, want %d\n%s", got, review, f.pending(noPane))
	}
}
