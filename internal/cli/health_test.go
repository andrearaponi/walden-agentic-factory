package cli

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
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
	f.clock.Advance(time.Minute) // clock-bound
	f.ok(pOrch, "merge", "request", "A")

	// waits is the lines on waits without their ages, which only grow.
	waits := func() []string {
		t.Helper()
		f.clock.Advance(time.Minute) // clock-bound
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

// pageHealthLines is the lines of the section Health of a page, without tags.
func pageHealthLines(t *testing.T, base string) []string {
	t.Helper()
	body := httpBody(t, base)
	_, rest, found := strings.Cut(body, "<h3>Health</h3>")
	if !found {
		t.Fatalf("the page has no section Health:\n%s", body)
	}
	section, _, _ := strings.Cut(rest, "</section>")
	var out []string
	tags := regexp.MustCompile(`<[^>]*>`)
	for _, m := range regexp.MustCompile(`(?s)<div[^>]*>(.*?)</div>`).FindAllStringSubmatch(section, -1) {
		out = append(out, html.UnescapeString(tags.ReplaceAllString(m[1], "")))
	}
	return out
}

func httpBody(t *testing.T, url string) string {
	t.Helper()
	client := http.Client{Timeout: 30 * time.Second} // clock-bound
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d, %v\n%s", url, resp.StatusCode, err, body)
	}
	return string(body)
}

// served starts factory view on loopback for the fixture and stops it at the
// end of the test.
func (f *fixture) served() string {
	f.t.Helper()
	f.t.Setenv("FACTORY_VIEW_KEEP", "0")
	_, base, stop := startViewCLI(f.t, f.env([]string{"view", "--port", "0"}, nil, nil))
	f.t.Cleanup(func() { stop() })
	return base
}

func TestHealthWalk(t *testing.T) {
	f := newFixture(t)
	f.zone = time.UTC
	f.clock = clocktest.New(fixtureNow)
	dirA := f.worktree("walden-factory", "event-log")
	dirB := f.worktree("walden-factory", "item-b")
	integration := f.worktree("walden-factory", "_integration")
	f.specify(dirA)
	base := f.served()

	// step runs a command a minute after the one before, and reads the section
	// as the text and the page show it.
	step := func(pane string, args []string, want ...string) {
		t.Helper()
		f.clock.Advance(time.Minute) // clock-bound
		f.ok(pane, args...)
		text := healthLinesOf(f.ok(pOrch, "status").stdout)
		if !slices.Equal(text, want) {
			t.Errorf("after %s:\n%s\nwant:\n%s", strings.Join(args, " "),
				strings.Join(text, "\n"), strings.Join(want, "\n"))
		}
		trimmed := make([]string, len(text))
		for i, l := range text {
			trimmed[i] = strings.TrimLeft(l, " ")
		}
		if page := pageHealthLines(t, base); !slices.Equal(page, trimmed) {
			t.Errorf("after %s, the page:\n%s\ntext:\n%s", strings.Join(args, " "),
				strings.Join(page, "\n"), strings.Join(trimmed, "\n"))
		}
	}
	cmd := func(line string, rest ...string) []string { return append(strings.Fields(line), rest...) }
	roundFile := func(number int, on, commit string, closes []string, findings ...map[string]any) string {
		content := round(number, commit, findings...)
		content["on"] = on
		if closes != nil {
			content["closes"] = closes
		}
		return f.roundFile(content)
	}
	const noCode = "    code not reviewed"
	counts := func(queued, active, delivered, integrated int) string {
		return fmt.Sprintf("  items: %d queued, %d active (0 ready), %d delivered, %d integrated, 0 dropped",
			queued, active, delivered, integrated)
	}
	// A merge request makes its item ready: it counts as active, and only the
	// merge is owed for it.
	ready := func(active, integrated int) string {
		return fmt.Sprintf("  items: 0 queued, %d active (1 ready), 0 delivered, %d integrated, 0 dropped",
			active, integrated)
	}
	b := func(age int) string {
		return fmt.Sprintf("  B: implementation closed %d min ago; fixes: 0 after round 0, 0 after code review", age)
	}
	a := func(result string, fixes int) string {
		return fmt.Sprintf("  A: %s; fixes: %d after round 0, 0 after code review", result, fixes)
	}
	closed := func(age int) string {
		return fmt.Sprintf("  A: design closed %d min ago; fixes: 0 after round 0, 0 after code review", age)
	}
	waitB := func(words string) string { return "  waits on orchestrator: B, next step, " + words }

	// The first two items, a design that closes and an implementation that
	// closes while the reviewer works.
	step(pOrch, cmd("item add A --kind feature --feature event-log --source plan --worktree walden-factory=wt/walden-factory/event-log --title A"),
		counts(1, 0, 0, 0), "  waits: none")
	step(pOrch, cmd("item add B --kind maintenance --source plan --worktree walden-factory=wt/walden-factory/item-b --title B"),
		counts(2, 0, 0, 0), "  waits: none")
	step(pOrch, cmd("assign A --to wf-spec --step design"),
		counts(1, 1, 0, 0), "  waits: none",
		a("no result yet", 0), "    design 0 min, wf-spec, open; code not reviewed")
	step(pSpec, cmd("done A --step design --text done"),
		counts(1, 1, 0, 0), "  waits on orchestrator: A, next step, 0 min",
		closed(0), noCode)
	step(pOrch, cmd("assign B --to wf-implementer --step implementation"),
		counts(0, 2, 0, 0), "  waits on orchestrator: A, next step, 1 min",
		closed(1), noCode,
		"  B: no result yet; fixes: 0 after round 0, 0 after code review",
		"    implementation 0 min, wf-implementer, open; code not reviewed")
	step(pOrch, cmd("assign A --to wf-reviewer --step round0 --on design"),
		counts(0, 2, 0, 0), "  waits: none",
		closed(2), "    round0 0 min, wf-reviewer, open; code not reviewed",
		"  B: no result yet; fixes: 0 after round 0, 0 after code review",
		"    implementation 1 min, wf-implementer, open; code not reviewed")
	step(pImpl, cmd("done B --step implementation --text done"),
		counts(0, 2, 0, 0), waitB("0 min"),
		closed(3), "    round0 1 min, wf-reviewer, open; code not reviewed",
		b(0), noCode)

	// A stopped step, a question that takes its place, the answer, and a hold.
	step(pRev, cmd("blocked A --reason no-proof"),
		counts(0, 2, 0, 0), waitB("1 min"), "  waits on orchestrator: A, round0 blocked, 0 min",
		closed(4), "    round0 2 min, wf-reviewer, blocked; code not reviewed",
		b(1), noCode)
	step(pOrch, cmd("ask --item A", "--file", f.questionFile(question("operator", true))),
		counts(0, 2, 0, 0), waitB("2 min"), "  waits on operator: question 1 of A, 0 min",
		closed(5), "    round0 3 min, wf-reviewer, blocked; code not reviewed",
		b(2), noCode)
	step(noPane, cmd("answer 1 --text yes --by operator"),
		counts(0, 2, 0, 0), waitB("3 min"), "  waits on orchestrator: A, round0 blocked, 0 min",
		closed(6), "    round0 4 min, wf-reviewer, blocked; code not reviewed",
		b(3), noCode)
	step(pOrch, cmd("hold --text limit"),
		counts(0, 2, 0, 0), "  waits: none shown, the round is paused",
		closed(7), "    round0 5 min, wf-reviewer, blocked; code not reviewed",
		b(4), noCode)
	step(noPane, cmd("resume"),
		counts(0, 2, 0, 0), waitB("5 min (0 min since resume)"),
		"  waits on orchestrator: A, round0 blocked, 2 min (0 min since resume)",
		closed(8), "    round0 6 min, wf-reviewer, blocked; code not reviewed",
		b(5), noCode)

	// Round 0 of the design, its approval, and the two merges.
	step(pOrch, cmd("assign A --to wf-reviewer --step round0 --on design"),
		counts(0, 2, 0, 0), waitB("6 min (1 min since resume)"),
		closed(9), "    round0 0 min, wf-reviewer, open; code not reviewed",
		b(6), noCode)
	step(pRev, submit(roundFile(0, "design", f.head(dirA), nil, finding("minor", "One")), "A"),
		counts(0, 2, 0, 0), waitB("7 min (2 min since resume)"), "  waits on orchestrator: A, next step, 0 min",
		a("round0 closed 0 min ago", 0), noCode, "    round 0 on design: 1 minor open",
		b(7), noCode)
	step(noPane, cmd("approve A design --by operator"),
		counts(0, 2, 0, 0), waitB("8 min (3 min since resume)"), "  waits on orchestrator: A, next step, 0 min",
		a("design approved 0 min ago", 0), noCode, "    round 0 on design: 1 minor open",
		b(8), noCode)
	commitA := f.commit(dirA, "a.txt", "of A\n")
	step(pOrch, cmd("merge request A"),
		ready(2, 0), waitB("9 min (4 min since resume)"),
		"  waits on assistant: A, merge in walden-factory, 0 min",
		a("design approved 1 min ago", 0), noCode, "    round 0 on design: 1 minor open",
		b(9), noCode)
	f.mergeInto(integration, commitA)
	step(noPane, cmd("merge done A"),
		counts(0, 1, 0, 1), waitB("10 min (5 min since resume)"),
		b(10), noCode)
	commitB := f.commit(dirB, "b.txt", "of B\n")
	step(pOrch, cmd("merge request B"),
		ready(1, 1),
		"  waits on assistant: B, merge in walden-factory, 0 min",
		b(11), noCode)
	f.mergeInto(integration, commitB)
	step(noPane, cmd("merge done B"),
		counts(0, 0, 0, 2), "  waits: none")

	// The integration: a review with a blocker, its correction, a closing
	// without a review, the next review and the delivery.
	step(pOrch, cmd("assign --to wf-reviewer --step integration"),
		counts(0, 0, 0, 2), "  waits: none",
		"  round step integration 0 min, wf-reviewer, open")
	blocker := finding("blocker", "Broken")
	blocker["owner"] = "wf-implementer"
	step(pRev, submit(roundFile(1, "code", f.head(integration), nil, blocker)),
		counts(0, 0, 0, 2), "  waits on assistant: what follows integration, 0 min",
		"  round step closed last: integration, 0 min ago",
		"  integration review 0 min ago: 1 blocker open")
	step(pOrch, cmd("assign A --to wf-implementer --step fixes"),
		counts(0, 1, 0, 1), "  waits: none",
		"  round step closed last: integration, 1 min ago",
		"  integration review 1 min ago: 1 blocker open",
		a("merged in walden-factory 5 min ago", 1), "    fixes 0 min, wf-implementer, open; code not reviewed",
		"    round 0 on design: 1 minor open")
	fix := f.commit(dirA, "fix.txt", "the correction\n")
	step(pImpl, cmd("done A --step fixes --text done", "--commit", fix),
		counts(0, 1, 0, 1), "  waits on orchestrator: A, next step, 0 min",
		"  round step closed last: integration, 2 min ago",
		"  integration review 2 min ago: 1 blocker open",
		a("fixes closed 0 min ago", 1), noCode, "    round 0 on design: 1 minor open, before last fixes")
	step(pOrch, cmd("merge request A"),
		ready(1, 1),
		"  waits on assistant: A, merge in walden-factory, 0 min",
		"  round step closed last: integration, 3 min ago",
		"  integration review 3 min ago: 1 blocker open",
		a("fixes closed 1 min ago", 1), noCode, "    round 0 on design: 1 minor open, before last fixes")
	f.mergeInto(integration, fix)
	step(noPane, cmd("merge done A"),
		counts(0, 0, 0, 2), "  waits on assistant: what follows integration, 0 min",
		"  round step closed last: integration, 4 min ago",
		"  integration review 4 min ago: 1 blocker open")
	step(pOrch, cmd("assign --to wf-implementer --step integration"),
		counts(0, 0, 0, 2), "  waits: none",
		"  round step integration 0 min, wf-implementer, open",
		"  round step closed last: integration, 5 min ago",
		"  integration review 5 min ago: 1 blocker open")
	step(pImpl, cmd("done --step integration --text done"),
		counts(0, 0, 0, 2), "  waits on assistant: what follows integration, 0 min",
		"  round step closed last: integration, 0 min ago, without a review",
		"  integration reclosed, review 6 min ago: 1 blocker open")
	step(pOrch, cmd("assign --to wf-reviewer --step integration"),
		counts(0, 0, 0, 2), "  waits: none",
		"  round step integration 0 min, wf-reviewer, open",
		"  round step closed last: integration, 1 min ago, without a review",
		"  integration reclosed, review 7 min ago: 1 blocker open")
	step(pRev, submit(roundFile(2, "code", f.head(integration), []string{"1.1"})),
		counts(0, 0, 0, 2), "  waits on assistant: what follows integration, 0 min",
		"  round step closed last: integration, 0 min ago",
		"  integration review 0 min ago: no finding open")
	step(noPane, cmd("delivery merged", f.head(integration)),
		"  items: 0 queued, 0 active (0 ready), 2 delivered, 0 integrated since, 0 dropped", "  waits: none",
		"  round step closed last: integration, 1 min ago",
		"  integration review 1 min ago: no finding open")
}

func TestHealthC1(t *testing.T) {
	f, _, _ := merging(t)
	f.zone = time.UTC
	f.clock = clocktest.New(fixtureNow)
	f.addItem("B", "", "item-b", "walden-factory")
	f.assigned("B", "wf-spec", "design", "")
	f.put("wf-spec", "step.done", "B", map[string]any{"step": "design"}, "")
	f.asked("A", "operator", true, "Go on?")
	// The lock folder cannot be listed, which only the text and the page say.
	locks := f.write(f.at("not-a-folder"), "x\n")
	f.write(f.at("factory.env"), "ROUND=\"wf-test\"\nLOCK_DIR=\""+locks+"\"\n")

	text := f.ok(pOrch, "status").stdout
	if len(healthLinesOf(text)) == 0 || !strings.Contains(text, "unknown: the lock folder cannot be listed") {
		t.Fatalf("the round has no Health and no unreadable lock folder:\n%s", text)
	}

	want := []string{"agents", "at", "attention", "disk_free_gb", "events", "factory", "format", "herdr",
		"items", "paused_since", "resources", "round", "waiting"}
	check := func(name, raw string, data map[string]any) {
		t.Helper()
		var got []string
		for key := range data {
			got = append(got, key)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) || data["format"] != 1.0 {
			t.Errorf("%s: format %v with the keys %v, want 1 with %v", name, data["format"], got, want)
		}
		if strings.Contains(strings.ToLower(raw), `"health`) {
			t.Errorf("%s has a key of Health:\n%s", name, raw)
		}
		for _, line := range healthLinesOf(text) {
			if strings.Contains(raw, strings.TrimSpace(line)) {
				t.Errorf("%s has the line %q of Health", name, line)
			}
		}
	}

	raw := f.ok(pOrch, "status", "--json").stdout
	var one map[string]any
	if err := json.Unmarshal([]byte(raw), &one); err != nil {
		t.Fatalf("status --json: %v\n%s", err, raw)
	}
	check("status --json", raw, one)

	raw = httpBody(t, f.served()+"status.json")
	var folders []struct{ Data map[string]any }
	if err := json.Unmarshal([]byte(raw), &folders); err != nil || len(folders) != 1 {
		t.Fatalf("/status.json: %d folders, %v\n%s", len(folders), err, raw)
	}
	check("/status.json", raw, folders[0].Data)
}
