package status

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const healthTeam = "demo-orch\torchestrator\tpi\ndemo-spec\tspec\tpi\ndemo-impl\timplementer\tpi\n" +
	"demo-reviewer\treviewer\tpi\ndemo-tester\ttester\tpi\n"

// healthRound is a factory folder whose log a test writes by hand, on one day.
type healthRound struct {
	*factoryBuilder
	team    *herdrtest.Team
	found   map[string]int // findings so far of a scope and a round
	damaged bool           // the test means to have a line that is not valid
}

func newHealthRound(t *testing.T) *healthRound {
	t.Helper()
	f := newFactory(t, healthTeam)
	f.openLog(hm(9, 0), "demo")
	return &healthRound{factoryBuilder: f, team: herdrtest.RegisterTeam(t, f.dir, nil), found: map[string]int{}}
}

func hm(h, m int) string { return fmt.Sprintf("2026-12-07T%02d:%02d:00.000Z", h, m) }

func optional(item string) *string {
	if item == "" {
		return nil
	}
	return &item
}

func (r *healthRound) add(at, typ, item string, data map[string]any) int64 {
	r.t.Helper()
	if data == nil {
		data = map[string]any{}
	}
	return r.appendEvent(at, "demo-orch", typ, optional(item), data, "")
}

func (r *healthRound) addRef(at, typ, item string, data map[string]any, ref int64) int64 {
	r.t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		r.t.Fatal(err)
	}
	line, err := json.Marshal(board.Event{Seq: r.seq + 1, At: at, Actor: "demo-orch", Type: typ,
		Item: optional(item), Ref: &ref, Data: raw})
	if err != nil {
		r.t.Fatal(err)
	}
	r.appendRawLine(string(line))
	return r.seq
}

func (r *healthRound) item(at, id string) {
	r.t.Helper()
	r.add(at, "item.added", id, map[string]any{"title": "Item " + id, "kind": "feature", "source": "plan",
		"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/" + id, "branch": "b", "base": "origin/main"}}})
}

func (r *healthRound) assign(at, item, step, holder string) {
	r.t.Helper()
	r.add(at, "item.assigned", item, map[string]any{"to": holder, "step": step})
}

func (r *healthRound) done(at, item, step string) {
	r.t.Helper()
	r.add(at, "step.done", item, map[string]any{"step": step})
}

func (r *healthRound) blocked(at, item, step string) {
	r.t.Helper()
	r.add(at, "step.blocked", item, map[string]any{"step": step, "reason": "a reason"})
}

// review closes the open review step of a scope with the findings of one round,
// given by their severities, and closes the findings named.
func (r *healthRound) review(at, item string, round int, on string, closes []string, severities ...string) int64 {
	r.t.Helper()
	findings := []any{}
	counts := map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0}
	for _, s := range severities {
		key := fmt.Sprintf("%s/%d", item, round)
		r.found[key]++
		counts[s]++
		findings = append(findings, map[string]any{"id": fmt.Sprintf("%d.%d", round, r.found[key]),
			"severity": s, "owner": "demo-impl", "place": "a", "title": "t", "detail": "d"})
	}
	data := map[string]any{"round": round, "on": on, "commits": map[string]string{"app": "1111111"},
		"findings": findings, "counts": counts}
	if closes != nil {
		data["closes"] = closes
	}
	return r.add(at, "review.round", item, data)
}

// codeReview hands the review step out and closes it.
func (r *healthRound) codeReview(at, item string, round int, severities ...string) {
	r.t.Helper()
	r.assign(at, item, "review", "demo-reviewer")
	r.review(at, item, round, "code", nil, severities...)
}

func (r *healthRound) merge(at, item, typ string) {
	r.t.Helper()
	data := map[string]any{"repo": "app", "branch": "b", "commit": "1111111", "against": "2222222"}
	if typ == "merge.done" {
		data = map[string]any{"repo": "app", "commit": "1111111", "tree": strings.Repeat("3", 40), "as_predicted": true}
	}
	r.add(at, typ, item, data)
}

func (r *healthRound) readAt(h, m int) *Result {
	r.t.Helper()
	opts := testOpts(time.Date(2026, 12, 7, h, m, 0, 0, time.UTC))
	opts.Herdr = r.team.Core
	res, err := Read(context.Background(), r.dir, opts)
	if err != nil {
		r.t.Fatal(err)
	}
	r.requireValid(res)
	return res
}

// requireValid refuses a log with a line that the board does not take: a test
// could pass on it and check nothing.
func (r *healthRound) requireValid(res *Result) {
	r.t.Helper()
	for _, l := range res.Data.Attention {
		if !r.damaged && (strings.Contains(l, "not a valid event") || strings.Contains(l, "invalid line(s)")) {
			r.t.Fatalf("the log of the test is not valid: %s", l)
		}
	}
}

func textOf(t *testing.T, res *Result) string {
	t.Helper()
	var out bytes.Buffer
	if err := FormatText(&out, res); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// sectionOf is the lines of one section of the text, without its heading.
func sectionOf(text, heading string) []string {
	var out []string
	inside := false
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "== ") {
			inside = strings.HasPrefix(l, "== "+heading)
			continue
		}
		if inside && l != "" {
			out = append(out, l)
		}
	}
	return out
}

// health is the section read at a time of the day, without its lines on waits.
func (r *healthRound) health(h, m int) []string {
	r.t.Helper()
	var out []string
	for _, l := range sectionOf(textOf(r.t, r.readAt(h, m)), "Health") {
		if !strings.HasPrefix(l, "  waits") {
			out = append(out, l)
		}
	}
	return out
}

// block is the line that starts with the words, and the ones indented under it.
func block(lines []string, start string) []string {
	for i, l := range lines {
		if !strings.HasPrefix(l, start) {
			continue
		}
		end := i + 1
		for end < len(lines) && strings.HasPrefix(lines[end], "   ") {
			end++
		}
		return lines[i:end]
	}
	return nil
}

func wantLines(t *testing.T, when string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\ngot:\n%s\nwant:\n%s", when, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

const noFixes = "fixes: 0 after round 0, 0 after code review"

func TestHealthR1AC1(t *testing.T) {
	empty := newHealthRound(t)
	wantLines(t, "a round without items", empty.health(9, 1), "  items: none in the log")

	r := newHealthRound(t)
	for _, id := range []string{"queued", "open", "ready", "merged", "later", "dropped"} {
		r.item(hm(9, 1), id)
	}
	r.assign(hm(9, 2), "open", "design", "demo-spec")
	for _, id := range []string{"ready", "merged"} {
		r.codeReview(hm(9, 4), id, 1)
		r.merge(hm(9, 4), id, "merge.requested")
	}
	r.merge(hm(9, 5), "merged", "merge.done")
	ref := r.add(hm(9, 6), "decision", "dropped", map[string]any{"decision": "drop", "by": "operator"})
	r.addRef(hm(9, 7), "item.dropped", "dropped", map[string]any{}, ref)
	// later is still queued: two queued, two active of which one ready.
	wantLines(t, "before a delivery", r.health(9, 8)[:1],
		"  items: 2 queued, 2 active (1 ready), 0 delivered, 1 integrated, 1 dropped")

	r.add(hm(9, 9), "delivery.merged", "", map[string]any{"head": "4444444"})
	wantLines(t, "after a delivery", r.health(9, 10)[:1],
		"  items: 2 queued, 2 active (1 ready), 1 delivered, 0 integrated since, 1 dropped")

	r.codeReview(hm(9, 11), "later", 1)
	r.merge(hm(9, 12), "later", "merge.requested")
	r.merge(hm(9, 13), "later", "merge.done")
	wantLines(t, "a merge after a delivery", r.health(9, 14)[:1],
		"  items: 1 queued, 2 active (1 ready), 1 delivered, 1 integrated since, 1 dropped")
}

func TestHealthR1AC2(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	r.item(hm(9, 1), "B")
	_, _ = r.initGitWorktree("wt/app/A", "2026-12-07T09:00:00Z")
	r.assign(hm(10, 0), "A", "design", "demo-spec")
	r.done(hm(10, 10), "A", "design")
	r.assign(hm(10, 15), "B", "design", "demo-spec")

	item := func(when string, h, m int, want string) {
		t.Helper()
		got := block(r.health(h, m), "  A:")
		if len(got) == 0 || got[0] != want {
			t.Errorf("%s: got %q, want %q", when, got, want)
		}
	}
	closed := func(age string) string { return "  A: design closed " + age + " ago; " + noFixes }
	item("closed design", 10, 20, closed("10 min"))
	wantLines(t, "nothing closed yet", block(r.health(10, 20), "  B:")[:1], "  B: no result yet; "+noFixes)

	r.assign(hm(10, 20), "A", "round0", "demo-reviewer")
	item("an assignment", 10, 30, closed("20 min"))
	r.add(hm(10, 30), "note", "A", map[string]any{"section": "log"})
	item("a note", 10, 40, closed("30 min"))
	r.add(hm(10, 40), "question.asked", "A", map[string]any{"number": 1, "audience": "operator",
		"blocking": true, "question": "Go on?"})
	item("a question", 10, 50, closed("40 min"))
	r.blocked(hm(10, 50), "A", "round0")
	item("a block", 11, 0, closed("50 min"))
	commitIn(t, filepath.Join(r.dir, "wt/app/A"), "next.txt", "next\n", "2026-12-07T11:00:00Z")
	item("a commit", 11, 10, closed("1 h 0 min"))

	ref := r.review(hm(11, 10), "A", 0, "design", nil, "major")
	item("a review with a major", 11, 20, "  A: round0 closed 10 min ago; "+noFixes)
	r.addRef(hm(11, 20), "approval", "A", map[string]any{"feature": "f", "phase": "design",
		"commits": map[string]string{"app": "1111111"}, "walden": "0.21.0"}, ref)
	item("an approval", 11, 30, "  A: design approved 10 min ago; "+noFixes)
	r.assign(hm(11, 22), "A", "round0", "demo-reviewer")
	second := r.review(hm(11, 23), "A", 0, "tasks", nil)
	r.addRef(hm(11, 24), "approval", "A", map[string]any{"feature": "f", "phase": "tasks",
		"commits": map[string]string{"app": "1111111"}, "walden": "0.21.0"}, second)
	item("a second approval", 11, 29, "  A: tasks approved 5 min ago; "+noFixes)

	r.codeReview(hm(11, 30), "A", 1)
	r.merge(hm(11, 31), "A", "merge.requested")
	r.merge(hm(11, 32), "A", "merge.done")
	r.assign(hm(11, 33), "A", "implementation", "demo-impl")
	item("a merge, for an item assigned again", 11, 42, "  A: merged in app 10 min ago; "+noFixes)

	// The form of the log takes a day that no month has. Its time cannot be
	// read, and that is not zero.
	r.done("2026-12-32T08:20:00.000Z", "B", "design")
	wantLines(t, "an unreadable time", block(r.health(11, 50), "  B:")[:1],
		"  B: design closed, time unknown; "+noFixes)
	if got, want := r.waits(11, 50), "  waits on orchestrator: B, next step, time unknown"; !slices.Contains(got, want) {
		t.Errorf("a wait with an unreadable time: %q is not in %q", want, got)
	}
}

func TestHealthR1AC3(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	r.assign(hm(10, 0), "A", "design", "demo-spec")
	r.assign(hm(10, 5), "", "verify", "demo-tester")
	r.blocked(hm(10, 30), "", "verify")
	want := []string{
		"  items: 0 queued, 1 active (0 ready), 0 delivered, 0 integrated, 0 dropped",
		"  round step verify 55 min, demo-tester, blocked",
		"  A: no result yet; " + noFixes,
		"    design 1 h 0 min, demo-spec, open; code not reviewed",
	}
	address := r.team.Register.Members["demo-spec"].Address
	for i, word := range []string{"working", "idle"} {
		r.team.Core.Report(address, word, uint64(200+i))
		got := r.health(11, 0)
		wantLines(t, "holder "+word, got, want...)
		if strings.Contains(strings.Join(got, "\n"), "working") {
			t.Errorf("holder %s: the section says working", word)
		}
	}

	r.done(hm(11, 0), "", "verify")
	wantLines(t, "verify closed", r.health(11, 1),
		"  items: 0 queued, 1 active (0 ready), 0 delivered, 0 integrated, 0 dropped",
		"  round step closed last: verify, 1 min ago",
		"  A: no result yet; "+noFixes,
		"    design 1 h 1 min, demo-spec, open; code not reviewed")

	merged := newHealthRound(t)
	merged.item(hm(9, 1), "A")
	merged.codeReview(hm(9, 2), "A", 1)
	merged.assign(hm(9, 3), "A", "delta", "demo-reviewer")
	merged.request(hm(9, 4), "A", "app")
	merged.merge(hm(9, 5), "A", "merge.done")
	wantLines(t, "merged while a step is open", block(merged.health(9, 32), "  A:"),
		"  A: merged in app 27 min ago; "+noFixes,
		"    delta 29 min, demo-reviewer, open",
		"    review on code: no finding open")

	for _, order := range [][]string{{"test", "verify"}, {"verify", "test"}} {
		r := newHealthRound(t)
		for i, step := range order {
			r.assign(hm(10, i), "", step, "demo-tester")
		}
		ages := map[string]string{order[0]: "10 min", order[1]: "9 min"}
		for range 50 {
			got := r.health(10, 10)
			if len(got) != 3 || got[1] != "  round step test "+ages["test"]+", demo-tester, open" ||
				got[2] != "  round step verify "+ages["verify"]+", demo-tester, open" {
				t.Fatalf("assigned %v: %q, want test before verify in every reading", order, got)
			}
		}
	}
}

func TestHealthR1AC4(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	r.item(hm(9, 1), "B")
	r.assign(hm(10, 0), "A", "design", "demo-spec")
	r.assign(hm(10, 1), "B", "implementation", "demo-impl")
	r.blocked(hm(10, 2), "B", "implementation")
	r.assign(hm(10, 3), "", "integration", "demo-impl")
	r.done(hm(10, 4), "", "integration")

	at := uint64(200) // each report of Core is later than the one before
	report := func(words ...string) {
		for i, word := range words {
			at++
			r.team.Core.Report(fmt.Sprintf("t%d", i+1), word, at)
		}
	}
	read := func() (health, agents []string) {
		text := textOf(t, r.readAt(11, 0))
		return sectionOf(text, "Health"), sectionOf(text, "Agents")
	}
	var healths, agents [][]string
	add := func() {
		h, a := read()
		healths, agents = append(healths, h), append(agents, a)
	}
	report("working", "working", "working", "working", "working")
	add()
	report("idle", "idle", "idle", "idle", "idle")
	add()
	report("idle", "unknown", "idle", "idle", "idle")
	add()
	r.team.Core.Before = func(context.Context, herdrtest.Request) error { return exec.ErrNotFound }
	add()

	if len(healths[0]) < 3 {
		t.Fatalf("no section to compare: %q", healths[0])
	}
	for i := 1; i < 4; i++ {
		wantLines(t, fmt.Sprintf("state %d of Core", i), healths[i], healths[0]...)
	}
	for i := range agents {
		for j := range i {
			if slices.Equal(agents[i], agents[j]) {
				t.Errorf("the Agents section is the same in states %d and %d: %q", j, i, agents[i])
			}
		}
	}
}

func TestHealthR1AC5(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	lastClosed := func(h, m int) []string {
		var out []string
		for _, l := range r.health(h, m) {
			if strings.HasPrefix(l, "  round step closed last") {
				out = append(out, l)
			}
		}
		return out
	}
	r.assign(hm(9, 2), "A", "implementation", "demo-impl")
	wantLines(t, "no round step closed", lastClosed(9, 3))

	r.assign(hm(9, 3), "", "integration", "demo-impl")
	r.done(hm(10, 0), "", "integration")
	const closed = "  round step closed last: integration, 5 h 4 min ago, without a review"
	wantLines(t, "integration closed at 10:00", lastClosed(15, 4), closed)

	for i := range 5 {
		r.add(hm(10, i+1), "note", "A", map[string]any{"section": "log"})
	}
	r.codeReview(hm(11, 0), "A", 1)
	r.merge(hm(11, 1), "A", "merge.requested")
	r.merge(hm(11, 2), "A", "merge.done")
	wantLines(t, "after notes and a merge", lastClosed(15, 4), closed)
	r.assign(hm(12, 0), "", "test", "demo-tester")
	wantLines(t, "with test open", lastClosed(15, 4), closed)
	r.done(hm(15, 3), "", "test")
	wantLines(t, "with test closed", lastClosed(15, 4), "  round step closed last: test, 1 min ago")
	r.assign(hm(16, 0), "", "integration", "demo-impl")
	r.done(hm(16, 5), "", "integration")
	wantLines(t, "integration closed again", lastClosed(16, 10),
		"  round step closed last: integration, 5 min ago, without a review")
}

func TestHealthR2AC1(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	r.item(hm(9, 1), "B")
	r.assign(hm(9, 2), "A", "round0", "demo-reviewer")
	r.review(hm(9, 3), "A", 0, "design", nil, "major")
	r.assign(hm(9, 4), "A", "fixes", "demo-spec")
	r.done(hm(9, 5), "A", "fixes")
	r.codeReview(hm(9, 6), "A", 1, "blocker")
	r.assign(hm(9, 7), "A", "fixes", "demo-impl")
	r.assign(hm(9, 8), "A", "fixes", "demo-spec") // another holder adds none
	r.done(hm(9, 9), "A", "fixes")
	r.codeReview(hm(9, 10), "A", 2, "major")
	r.assign(hm(9, 11), "A", "fixes", "demo-impl")
	r.done(hm(9, 12), "A", "fixes")

	r.assign(hm(9, 13), "B", "fixes", "demo-impl")
	r.done(hm(9, 14), "B", "fixes")

	got := r.health(9, 15)
	wantLines(t, "1 and 2", block(got, "  A:")[:1], "  A: fixes closed 3 min ago; fixes: 1 after round 0, 2 after code review")
	wantLines(t, "without a review", block(got, "  B:"),
		"  B: fixes closed 1 min ago; "+noFixes,
		"    code not reviewed; fixes before any review: 1")

	rows := HealthItem{ID: "A", Result: &HealthResult{Step: "fixes"}, AfterRound0: 3, BeforeReview: 12,
		AfterReview: 0, CodeReviewed: true, Subject: "review on code"}
	wantLines(t, "three counts in a row, one zero", cuts(rows.rows()),
		"  A: fixes closed 0 min ago", "   fixes 3/0/12; review on code", "   no finding open")
}

func TestHealthR2AC2(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	r.codeReview(hm(9, 2), "A", 1, "major", "major", "minor")
	findings := func() string { b := block(r.health(9, 30), "  A:"); return b[len(b)-1] }
	wantLines(t, "first review", []string{findings()}, "    review on code: 2 major, 1 minor open")

	r.assign(hm(9, 3), "A", "review", "demo-reviewer")
	r.review(hm(9, 4), "A", 2, "code", []string{"1.1"})
	wantLines(t, "one major closed", []string{findings()}, "    review on code: 1 major, 1 minor open")

	r.add(hm(9, 5), "finding.left", "A", map[string]any{"finding": "1.3", "reason": "accepted"})
	wantLines(t, "a finding left", []string{findings()}, "    review on code: 1 major open")

	rows := HealthItem{ID: "A", CodeReviewed: true, Subject: "review on code",
		Open: board.Counts{Blocker: 7, Major: 0, Minor: 5, Nit: 2}}
	wantLines(t, "four counts in a row, one zero", cuts(rows.rows())[2:], "   7/0/5/2")
}

func TestHealthR2AC3(t *testing.T) {
	r := newHealthRound(t)
	for _, id := range []string{"never", "round0", "code"} {
		r.item(hm(9, 1), id)
	}
	r.assign(hm(9, 2), "never", "implementation", "demo-impl")
	r.assign(hm(9, 3), "round0", "round0", "demo-reviewer")
	r.review(hm(9, 4), "round0", 0, "design", nil)
	r.codeReview(hm(9, 5), "code", 1)
	got := r.health(9, 6)
	wantLines(t, "never reviewed", block(got, "  never:")[1:], "    implementation 4 min, demo-impl, open; code not reviewed")
	wantLines(t, "a clean round 0", block(got, "  round0:")[1:],
		"    code not reviewed", "    round 0 on design: no finding open")
	wantLines(t, "a clean code review", block(got, "  code:")[1:], "    review on code: no finding open")
}

func TestHealthR2AC4(t *testing.T) {
	for _, closes := range [][]string{nil, {"1.1"}} {
		r := newHealthRound(t)
		r.item(hm(9, 1), "A")
		r.codeReview(hm(9, 2), "A", 1, "major")
		findings := func() string { b := block(r.health(9, 30), "  A:"); return b[len(b)-1] }
		r.assign(hm(9, 3), "A", "fixes", "demo-impl")
		wantLines(t, "fixes open", []string{findings()}, "    review on code: 1 major open")
		r.done(hm(9, 4), "A", "fixes")
		wantLines(t, "fixes closed", []string{findings()}, "    review on code: 1 major open, before last fixes")
		r.assign(hm(9, 5), "A", "review", "demo-reviewer")
		r.review(hm(9, 6), "A", 2, "code", closes)
		want := "    review on code: 1 major open"
		if closes != nil {
			want = "    review on code: no finding open"
		}
		wantLines(t, fmt.Sprintf("the next review, which closes %v", closes), []string{findings()}, want)
	}

	last := func(r *healthRound) []string { b := block(r.health(9, 30), "  A:"); return b[len(b)-1:] }
	other := newHealthRound(t)
	other.item(hm(9, 1), "A")
	other.codeReview(hm(9, 2), "A", 1, "minor")
	other.assign(hm(9, 3), "A", "implementation", "demo-impl")
	other.done(hm(9, 4), "A", "implementation")
	wantLines(t, "a closed step that is not fixes", last(other), "    review on code: 1 minor open")
	other.assign(hm(9, 5), "A", "fixes", "demo-impl")
	other.done(hm(9, 6), "A", "fixes")
	wantLines(t, "then fixes closed", last(other), "    review on code: 1 minor open, before last fixes")

	clean := newHealthRound(t)
	clean.item(hm(9, 1), "A")
	clean.codeReview(hm(9, 2), "A", 1)
	clean.assign(hm(9, 3), "A", "fixes", "demo-impl")
	clean.done(hm(9, 4), "A", "fixes")
	wantLines(t, "fixes with no finding open", last(clean), "    review on code: no finding open")
}

// integrationLines are the lines of Health on the integration.
func integrationLines(lines []string) []string {
	var out []string
	for _, l := range lines {
		if strings.HasPrefix(l, "  integration") {
			out = append(out, l)
		}
	}
	return out
}

func TestHealthR2AC5(t *testing.T) {
	log := func(severities ...string) *healthRound {
		r := newHealthRound(t)
		r.item(hm(9, 1), "A")
		r.assign(hm(9, 2), "A", "implementation", "demo-impl")
		r.assign(hm(9, 3), "", "integration", "demo-impl")
		r.review(hm(10, 0), "", 1, "code", nil, severities...)
		return r
	}
	const (
		one   = "  integration review 5 h 4 min ago: 1 blocker open"
		none  = "  integration review 5 h 4 min ago: no finding open"
		reOne = "  integration reclosed, review 5 h 4 min ago: 1 blocker open"
		reNo  = "  integration reclosed, review 5 h 4 min ago: no finding open"
	)
	blocker, clean := log("blocker"), log()
	wantLines(t, "a blocker", integrationLines(blocker.health(15, 4)), one)
	wantLines(t, "a clean review", integrationLines(clean.health(15, 4)), none)

	never := newHealthRound(t)
	never.assign(hm(9, 3), "", "integration", "demo-impl")
	wantLines(t, "open and never reviewed", integrationLines(never.health(9, 4)))
	never.done(hm(10, 0), "", "integration")
	wantLines(t, "closed by its holder", integrationLines(never.health(15, 4)),
		"  integration closed and never reviewed")

	// How long it stays, with its holder closing the integration again.
	for _, c := range []struct {
		r           *healthRound
		line, again string
	}{{blocker, one, reOne}, {clean, none, reNo}} {
		for i := range 5 {
			c.r.add(hm(10, i+1), "note", "A", map[string]any{"section": "log"})
		}
		c.r.codeReview(hm(11, 0), "A", 1)
		c.r.merge(hm(11, 1), "A", "merge.requested")
		c.r.merge(hm(11, 2), "A", "merge.done")
		c.r.assign(hm(11, 3), "", "test", "demo-tester")
		wantLines(t, "with test open", integrationLines(c.r.health(15, 4)), c.line)
		c.r.done(hm(11, 4), "", "test")
		wantLines(t, "with test closed", integrationLines(c.r.health(15, 4)), c.line)
		c.r.assign(hm(11, 5), "", "integration", "demo-impl")
		c.r.done(hm(11, 6), "", "integration")
		wantLines(t, "closed again by its holder", integrationLines(c.r.health(15, 4)), c.again)
	}

	// A second review that does not close it keeps it; a review that closes it,
	// finding.closed and a finding left each end it.
	blocker.assign(hm(11, 10), "", "integration", "demo-reviewer")
	blocker.review(hm(11, 11), "", 2, "code", nil)
	wantLines(t, "a review that does not close it", integrationLines(blocker.health(15, 4)),
		"  integration review 3 h 53 min ago: 1 blocker open")
	for name, end := range map[string]func(r *healthRound){
		"a closing review": func(r *healthRound) {
			r.assign(hm(11, 0), "", "integration", "demo-reviewer")
			r.review(hm(11, 0), "", 2, "code", []string{"1.1"})
		},
		"finding.closed": func(r *healthRound) {
			r.add(hm(11, 0), "finding.closed", "", map[string]any{"finding": "1.1"})
		},
		"a finding left": func(r *healthRound) {
			r.add(hm(11, 0), "finding.left", "", map[string]any{"finding": "1.1", "reason": "accepted"})
		},
	} {
		r := log("blocker")
		end(r)
		got := integrationLines(r.health(15, 4))
		if len(got) != 1 || !strings.HasSuffix(got[0], ": no finding open") {
			t.Errorf("%s: %q, want no finding open", name, got)
		}
	}

	// An item with a major of its own: neither is in the number of the other.
	both := log("blocker")
	both.codeReview(hm(10, 1), "A", 1, "major")
	got := both.health(15, 4)
	wantLines(t, "the integration", integrationLines(got), one)
	b := block(got, "  A:")
	wantLines(t, "the item", b[len(b)-1:], "    review on code: 1 major open")

	rows := HealthLines(HealthFacts{Integration: &HealthIntegration{Reviewed: true,
		Reclosed: true, ReviewAge: HealthAge{Minutes: 1439},
		Open: board.Counts{Blocker: 10000001, Major: 20000002, Minor: 30000003, Nit: 40000004}}})
	if got := cuts(rows...); !slices.Contains(got, "  integration: 10000001/20000002/30000003/40000004") {
		t.Errorf("four counts in a row: %q", got)
	}
}

func TestHealthR4AC1(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	r.assign(hm(9, 2), "A", "design", "demo-spec")
	complete := r.health(9, 30)
	before := textOf(t, r.readAt(9, 30))

	// A cut last line: Health is that of the complete ones.
	logPath := filepath.Join(r.dir, "board", "events.jsonl")
	content, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, append(content, `{"seq":4,"at":"2026-12-07T09:03`...), 0o644); err != nil {
		t.Fatal(err)
	}
	wantLines(t, "a cut last line", r.health(9, 30), complete...)

	// A damaged complete line.
	r.damaged = true
	r.appendRawLine(`{"seq":4,"at":"2026-12-07T09:04:00.000Z","actor":"demo-orch","type":"question.asked","data":{`)
	res := r.readAt(9, 30)
	after := textOf(t, res)
	got := sectionOf(after, "Health")
	wantLines(t, "a damaged line", got,
		"  progress, fixes, reviews and waits are unknown: a line of the event log is not valid",
		"  run factory log verify. The counts of the other sections cover only the readable lines")
	if strings.ContainsAny(strings.Join(got, ""), "0123456789") {
		t.Errorf("the unknown state gives a number: %q", got)
	}
	for _, heading := range []string{"Items", "Waiting", "Exclusive", "Last events"} {
		wantLines(t, "section "+heading, sectionOf(after, heading), sectionOf(before, heading)...)
	}
}

// cuts is the lines of entries as the text prints them.
func cuts(entries ...HealthEntry) []string {
	var out []string
	for _, e := range entries {
		for _, l := range e {
			out = append(out, l.Cut())
		}
	}
	return out
}

// designRows is the round of the design where the integration and an item take
// rows.
func designRows() HealthFacts {
	return HealthFacts{Queued: 1, Active: 3, Ready: 1, Delivered: 2, Integrated: 1, AfterDelivery: true,
		RoundClosed: &HealthClosed{Step: "test", Age: HealthAge{Minutes: 304}},
		Integration: &HealthIntegration{Reviewed: true, Reclosed: true, ReviewAge: HealthAge{Minutes: 1439},
			Open: board.Counts{Blocker: 10001, Major: 10002, Minor: 10999, Nit: 12000}},
		Items: []HealthItem{{ID: "payments", Result: &HealthResult{Step: "design", Age: HealthAge{Minutes: 27}},
			Step:        &HealthStep{Step: "fixes", Holder: "demo-spec", State: "open", Age: HealthAge{Minutes: 4}},
			AfterRound0: 3, BeforeReview: 12, Subject: "round 0 on requirements",
			Open: board.Counts{Blocker: 1234567890, Minor: 9876543210, Nit: 456789}, BeforeFixes: true}}}
}

// linesOf is the lines of facts, without those on waits.
func linesOf(f HealthFacts) []string {
	return slices.DeleteFunc(cuts(HealthLines(f)...), func(l string) bool { return strings.HasPrefix(l, "  waits") })
}

func keys(lines []string) (fixes, findings bool) {
	return slices.Contains(lines, "  key of fixes: after round 0/after code review/before any review"),
		slices.Contains(lines, "  key of open findings: blocker/major/minor/nit")
}

func TestHealthNFR1Rows(t *testing.T) {
	wantLines(t, "the example of the design", linesOf(designRows()),
		"  items: 1 queued, 3 active (1 ready), 2 delivered, 1 integrated since, 0 dropped",
		"  key of fixes: after round 0/after code review/before any review",
		"  key of open findings: blocker/major/minor/nit",
		"  round step closed last: test, 5 h 4 min ago; integration reclosed, review 23 h 59 min ago",
		"  integration: 10001/10002/10999/12000",
		"  payments: design closed 27 min ago; fixes 4 min, demo-spec, open",
		"   fixes 3/0/12; code not reviewed; round 0 on requirements",
		"   1234567890/0/9876543210/456789 before last fixes")

	// With 45678 nits the line of the findings has 100 characters, and the item
	// keeps its ordinary lines.
	f := designRows()
	f.Items[0].Open.Nit = 45678
	got := block(linesOf(f), "  payments:")
	wantLines(t, "45678 nits", got,
		"  payments: design closed 27 min ago; fixes: 3 after round 0, 0 after code review",
		"    fixes 4 min, demo-spec, open; code not reviewed; fixes before any review: 12",
		"    round 0 on requirements: 1234567890 blocker, 9876543210 minor, 45678 nit open, before last fixes")
	if len(got) == 3 && utf8.RuneCountInString(got[2]) != 100 {
		t.Errorf("the line with 45678 nits has %d characters, want 100", utf8.RuneCountInString(got[2]))
	}

	const huge = 1_000_000_000_000_000_000
	// 10001 and 10999 blockers give different rows, and two neighbours that are
	// exchanged give the exchanged row.
	row := func(c board.Counts) (string, string) {
		lines := linesOf(HealthFacts{
			Integration: &HealthIntegration{Reviewed: true, Reclosed: true, ReviewAge: HealthAge{Minutes: 1439}, Open: c},
			Items: []HealthItem{{ID: "A", CodeReviewed: true, Subject: "round 0 on requirements", Open: c,
				BeforeFixes: true}}})
		integration := integrationLines(lines)
		item := block(lines, "  A:")
		if len(integration) != 1 || len(item) != 3 {
			t.Fatalf("%+v: %q and %q, want one line and three", c, integration, item)
		}
		return integration[0], item[2]
	}
	for counts, want := range map[board.Counts]string{
		{Blocker: 10001, Major: 10000, Minor: 10000, Nit: 10000}:  "10001/10000/10000/10000",
		{Blocker: 10999, Major: 10000, Minor: 10000, Nit: 10000}:  "10999/10000/10000/10000",
		{Blocker: 10000, Major: 10999, Minor: 10000, Nit: 10000}:  "10000/10999/10000/10000",
		{Blocker: 10000, Major: 10000, Minor: 10999, Nit: 10000}:  "10000/10000/10999/10000",
		{Blocker: 10000, Major: 10000, Minor: 10000, Nit: 10999}:  "10000/10000/10000/10999",
		{Blocker: 0, Major: huge, Minor: huge + 1, Nit: huge + 2}: "0/1000000000000000000/1000000000000000001/1000000000000000002",
		{Blocker: huge, Major: 0, Minor: huge + 1, Nit: huge + 2}: "1000000000000000000/0/1000000000000000001/1000000000000000002",
		{Blocker: huge, Major: huge + 1, Minor: 0, Nit: huge + 2}: "1000000000000000000/1000000000000000001/0/1000000000000000002",
		{Blocker: huge, Major: huge + 1, Minor: huge + 2, Nit: 0}: "1000000000000000000/1000000000000000001/1000000000000000002/0",
	} {
		integration, item := row(counts)
		if integration != "  integration: "+want || item != "   "+want+" before last fixes" {
			t.Errorf("%+v: %q and %q, want the row %s", counts, integration, item, want)
		}
	}

	// A zero in each place of the fixes.
	big := math.MaxInt
	result := &HealthResult{Phase: "requirements", Age: HealthAge{Minutes: 1439}}
	for want, c := range map[string]struct{ round0, review, before int }{
		"   fixes 9223372036854775807/9223372036854775806/0": {big, big - 1, 0},
		"   fixes 9223372036854775807/0/9223372036854775806": {big, 0, big - 1},
		"   fixes 0/9223372036854775807/9223372036854775806": {0, big, big - 1},
	} {
		lines := linesOf(HealthFacts{Items: []HealthItem{{ID: "A", Result: result, CodeReviewed: true,
			AfterRound0: c.round0, AfterReview: c.review, BeforeReview: c.before}}})
		b := block(lines, "  A:")
		if len(b) != 2 || b[1] != want {
			t.Errorf("fixes: %q, want the row %q", b, want)
		}
		if fixes, findings := keys(lines); !fixes || findings {
			t.Errorf("an item without a review: keys of fixes %v, of findings %v, want only the first", fixes, findings)
		}
	}

	lines := linesOf(HealthFacts{Items: []HealthItem{{ID: "A", CodeReviewed: true, AfterRound0: big, AfterReview: big,
		Subject: "review on code", Result: &HealthResult{Repo: "payments-service", Age: HealthAge{Minutes: 27}}}}})
	wantLines(t, "nothing open, merged in a repository", block(lines, "  A:"),
		"  A: merged in payments-service 27 min ago",
		"   fixes 9223372036854775807/9223372036854775807/0; review on code",
		"   no finding open")
	if fixes, findings := keys(lines); !fixes || findings {
		t.Errorf("nothing open: keys of fixes %v, of findings %v, want only the first", fixes, findings)
	}

	// The integration alone takes a row, closed last by its holder.
	lines = linesOf(HealthFacts{
		RoundClosed: &HealthClosed{Step: "integration", Age: HealthAge{Minutes: 304}},
		Integration: designRows().Integration})
	wantLines(t, "closed last by its holder", lines,
		"  items: none in the log",
		"  key of open findings: blocker/major/minor/nit",
		"  round step closed last: integration, 5 h 4 min ago, without a review; review 23 h 59 min ago",
		"  integration: 10001/10002/10999/12000")
	byReview := designRows().Integration
	byReview.Reclosed = false
	byReview.Open = board.Counts{Blocker: 1000001, Major: 1000002, Minor: 1000999, Nit: 1200000}
	lines = linesOf(HealthFacts{
		RoundClosed: &HealthClosed{Step: "integration", Age: HealthAge{Minutes: 1439}, ByReview: true},
		Integration: byReview})
	wantLines(t, "closed last by its review", lines[2:],
		"  round step closed last: integration, 23 h 59 min ago", "  integration: 1000001/1000002/1000999/1200000")

	// The items of the round, in one line and in two.
	wantLines(t, "one line", linesOf(HealthFacts{Queued: 1})[:1],
		"  items: 1 queued, 0 active (0 ready), 0 delivered, 0 integrated, 0 dropped")
	wantLines(t, "two lines", linesOf(HealthFacts{Queued: big, Active: big, Ready: big, Delivered: big,
		Integrated: big, AfterDelivery: true, Dropped: big}),
		"  items: 9223372036854775807 queued, 9223372036854775807 active (9223372036854775807 ready),",
		"    9223372036854775807 delivered, 9223372036854775807 integrated since, 9223372036854775807 dropped")
}

// The names of the tests of the widths: 32 and 64 characters, and a repository
// of 200 outside ASCII.
var (
	longName = strings.Repeat("abcdefgh", 8)
	longRepo = strings.Repeat("àbcdéfgh", 25)
)

// checkWidths holds the widths of every line of the entries: no line over 100,
// and 8 characters at least of a cut name.
func checkWidths(t *testing.T, when string, entries []HealthEntry) {
	t.Helper()
	for _, e := range entries {
		for _, l := range e {
			text := l.Cut()
			if n := utf8.RuneCountInString(text); n > 100 {
				t.Errorf("%s: %d characters: %q", when, n, text)
			}
			for _, p := range l.Parts {
				if !p.Name {
					continue
				}
				runes := []rune(p.Text)
				shown := p.Text
				if len(runes) > 8 {
					shown = string(runes[:7])
				}
				if !strings.Contains(text, shown) {
					t.Errorf("%s: less than 8 characters of %q in %q", when, p.Text, text)
				}
			}
		}
	}
}

func TestHealthNFR1Widths(t *testing.T) {
	counts := []int{12, 120, 9999, 10000, math.MaxInt}
	ages := map[string]HealthAge{
		"23 h 59 min":   {Minutes: 1439},
		"106751 d 23 h": {Minutes: int(time.Duration(math.MaxInt64) / time.Minute)}, // clock-bound
		"time unknown":  {Unknown: true},
	}
	// Each set gives a value to the seven counts of an item: alike, and mixed.
	var sets [][7]int
	for i := range counts {
		var alike, mixed [7]int
		for j := range alike {
			alike[j], mixed[j] = counts[i], counts[(i+j)%len(counts)]
		}
		sets = append(sets, alike, mixed)
	}
	for ageWords, age := range ages {
		for _, set := range sets {
			for _, name := range []string{"a", longName} {
				for _, result := range []*HealthResult{
					{Phase: "requirements", Age: age}, {Repo: longRepo, Age: age}, {Step: "implementation", Age: age},
				} {
					for _, reviewed := range []bool{true, false} {
						it := HealthItem{ID: name, Result: result,
							Step:        &HealthStep{Step: "implementation", Holder: name, State: "blocked", Age: age},
							AfterRound0: set[0], AfterReview: set[1], BeforeReview: set[2], CodeReviewed: reviewed,
							Subject:     "round 0 on requirements",
							Open:        board.Counts{Blocker: set[3], Major: set[4], Minor: set[5], Nit: set[6]},
							BeforeFixes: true}
						if !reviewed {
							it.AfterReview = 0
						}
						when := fmt.Sprintf("%s, %v, name of %d, %+v, reviewed %v", ageWords, set, len(name), *result, reviewed)
						f := HealthFacts{Queued: set[0], Active: set[1], Ready: set[2], Delivered: set[3],
							Integrated: set[4], AfterDelivery: true, Dropped: set[5],
							RoundOpen:   []HealthStep{{Step: "integration", Holder: name, State: "blocked", Age: age}},
							RoundClosed: &HealthClosed{Step: "integration", Age: age},
							Integration: &HealthIntegration{Reviewed: true, Reclosed: true, ReviewAge: age, Open: it.Open},
							Items:       []HealthItem{it}}
						entries := HealthLines(f)
						checkWidths(t, when, entries)
						item := entries[len(entries)-1]
						if len(item) > 3 {
							t.Errorf("%s: %d lines for an item", when, len(item))
						}
						inPlace(t, when, cuts(item), it, ageWords)
						text := strings.Join(cuts(entries...), "\n")
						for _, n := range []int{set[0], set[1], set[2], set[3], set[4], set[5]} {
							if !strings.Contains(text, strconv.Itoa(n)) {
								t.Errorf("%s: the count %d is missing", when, n)
							}
						}
						if !strings.Contains(text, "round step integration "+ageWords+", ") {
							t.Errorf("%s: the age of the open round step is missing:\n%s", when, text)
						}
						if n := strings.Count(text, ageWords); n < 5 {
							t.Errorf("%s: the age stands %d times, want the result, two steps, the closing and the review:\n%s",
								when, n, text)
						}
					}
				}
			}
		}
	}

	// With 9999 of each, short names and the usual age, the lines stay ordinary.
	nines := board.Counts{Blocker: 9999, Major: 9999, Minor: 9999, Nit: 9999}
	usual := HealthAge{Minutes: 1439}
	got := linesOf(HealthFacts{Items: []HealthItem{{ID: "A", Result: &HealthResult{Phase: "requirements", Age: usual},
		Step:        &HealthStep{Step: "implementation", Holder: "demo-impl", State: "blocked", Age: usual},
		AfterRound0: 9999, BeforeReview: 9999, Subject: "round 0 on requirements", Open: nines, BeforeFixes: true}},
		Integration: &HealthIntegration{Reviewed: true, Reclosed: true, ReviewAge: usual, Open: nines}})
	wantLines(t, "9999 of each", got[1:],
		"  integration reclosed, review 23 h 59 min ago: 9999 blocker, 9999 major, 9999 minor, 9999 nit open",
		"  A: requirements approved 23 h 59 min ago; fixes: 9999 after round 0, 0 after code review",
		"    implementation 23 h 59 min, demo-impl, blocked; code not reviewed; fixes before any review: 9999",
		"    round 0 on requirements: 9999 blocker, 9999 major, 9999 minor, 9999 nit open, before last fixes")

	// More than 100 findings of each severity, from the events of a log.
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	findings := func(n int, severity string) []string { return strings.Fields(strings.Repeat(severity+" ", n)) }
	all := slices.Concat(findings(120, "blocker"), findings(118, "major"), findings(131, "minor"), findings(104, "nit"))
	r.assign(hm(9, 2), "A", "round0", "demo-reviewer")
	r.review(hm(9, 3), "A", 0, "requirements", nil, all...)
	r.assign(hm(9, 4), "A", "fixes", "demo-spec")
	r.done(hm(9, 5), "A", "fixes")
	r.assign(hm(9, 6), "", "integration", "demo-reviewer")
	r.review(hm(9, 7), "", 1, "code", nil, all...)
	r.assign(hm(9, 8), "", "integration", "demo-impl")
	r.done(hm(9, 9), "", "integration")
	later := func() []string {
		opts := testOpts(time.Date(2026, 12, 8, 9, 6, 0, 0, time.UTC))
		opts.Herdr = r.team.Core
		res, err := Read(context.Background(), r.dir, opts)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, l := range sectionOf(textOf(t, res), "Health") {
			if !strings.HasPrefix(l, "  waits") {
				out = append(out, l)
			}
		}
		return out
	}
	lines := later()
	wantLines(t, "the integration from its review", integrationLines(lines),
		"  integration reclosed, review 23 h 59 min ago: 120 blocker, 118 major, 131 minor, 104 nit open")
	b := block(lines, "  A:")
	if len(b) != 3 {
		t.Fatalf("item A: %q", b)
	}
	wantLines(t, "the item from its review", b[2:],
		"    round 0 on requirements: 120 blocker, 118 major, 131 minor, 104 nit open, before last fixes")

	// A question and a note of nearly 65,536 bytes add no text.
	huge := strings.Repeat("padding ", 8100)
	before := r.health(9, 30)
	r.add(hm(9, 10), "question.asked", "A", map[string]any{"number": 1, "audience": "operator",
		"blocking": false, "question": huge})
	r.add(hm(9, 11), "note", "A", map[string]any{"section": "log"})
	r.appendEvent(hm(9, 12), "demo-orch", "note", optional("A"), map[string]any{"section": "log"}, huge)
	wantLines(t, "a huge question and notes", r.health(9, 30), before...)
}

// inPlace holds each count, severity and age of an item in its place, in words
// or in rows.
func inPlace(t *testing.T, when string, lines []string, it HealthItem, age string) {
	t.Helper()
	text := strings.Join(lines, "\n")
	n := strconv.Itoa
	fixes := []string{"fixes: " + n(it.AfterRound0) + " after round 0, " + n(it.AfterReview) + " after code review"}
	if it.BeforeReview > 0 {
		fixes = append(fixes, "fixes before any review: "+n(it.BeforeReview))
	}
	open := []string{": " + n(it.Open.Blocker) + " blocker, " + n(it.Open.Major) + " major, " +
		n(it.Open.Minor) + " minor, " + n(it.Open.Nit) + " nit open, before last fixes"}
	if !strings.Contains(text, "after round 0") {
		fixes = []string{"   fixes " + n(it.AfterRound0) + "/" + n(it.AfterReview) + "/" + n(it.BeforeReview)}
		open = []string{"   " + n(it.Open.Blocker) + "/" + n(it.Open.Major) + "/" + n(it.Open.Minor) + "/" +
			n(it.Open.Nit) + " before last fixes"}
	}
	want := append(append(fixes, open...), "round 0 on requirements", "implementation "+age+", ", ", blocked")
	if !it.CodeReviewed {
		want = append(want, "code not reviewed")
	}
	if age == "time unknown" {
		want = append(want, ", time unknown")
	} else {
		want = append(want, " "+age+" ago")
	}
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("%s: %q is missing:\n%s", when, w, text)
		}
	}
}

// waits is the lines on waits read at a time of the day, for one audience.
func (r *healthRound) waitsFor(audience string, h, m int) []string {
	r.t.Helper()
	opts := testOpts(time.Date(2026, 12, 7, h, m, 0, 0, time.UTC))
	opts.Herdr = r.team.Core
	opts.Audience = audience
	res, err := Read(context.Background(), r.dir, opts)
	if err != nil {
		r.t.Fatal(err)
	}
	r.requireValid(res)
	var out []string
	for _, l := range sectionOf(textOf(r.t, res), "Health") {
		if strings.HasPrefix(l, "  waits") {
			out = append(out, l)
		}
	}
	return out
}

func (r *healthRound) waits(h, m int) []string {
	r.t.Helper()
	return r.waitsFor("", h, m)
}

func (r *healthRound) ask(at, item string, number int, audience string, blocking bool) {
	r.t.Helper()
	r.add(at, "question.asked", item, map[string]any{"number": number, "audience": audience,
		"blocking": blocking, "question": "a question that is not repeated"})
}

func (r *healthRound) answer(at string, number int) {
	r.t.Helper()
	r.add(at, "question.answered", "", map[string]any{"number": number, "answer": "yes", "by": "operator"})
}

const none = "  waits: none"

func TestHealthR3AC1(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	r.item(hm(9, 1), "B")
	r.item(hm(9, 1), "Q")
	r.assign(hm(10, 0), "A", "implementation", "demo-impl")
	r.assign(hm(10, 0), "B", "design", "demo-spec")
	r.add(hm(10, 1), "approval", "Q", map[string]any{"feature": "f", "phase": "requirements",
		"commits": map[string]string{"app": "1111111"}, "walden": "0.21.0"})
	r.done(hm(10, 5), "A", "implementation")
	r.team.Core.Report(r.team.Register.Members["demo-spec"].Address, "working", 200)
	wantLines(t, "a closed step while another agent works", r.waits(10, 32),
		"  waits on orchestrator: A, next step, 27 min")

	next := func(age string) string { return "  waits on orchestrator: A, next step, " + age }
	wantLines(t, "a clock behind the log", r.waits(10, 0), next("0 min"))
	wantLines(t, "a result with a clock behind the log", block(r.health(10, 0), "  A:")[:1],
		"  A: implementation closed 0 min ago; "+noFixes)
	r.add(hm(10, 40), "approval", "A", map[string]any{"feature": "f", "phase": "requirements",
		"commits": map[string]string{"app": "1111111"}, "walden": "0.21.0"})
	wantLines(t, "an approval", r.waits(10, 42), next("2 min"))

	r.ask(hm(10, 50), "A", 1, "operator", true)
	wantLines(t, "a blocking question", r.waits(10, 52), "  waits on operator: question 1 of A, 2 min")
	r.answer(hm(11, 0), 1)
	wantLines(t, "its answer", r.waits(11, 3), next("3 min"))

	r.ask(hm(11, 10), "A", 2, "operator", false)
	wantLines(t, "an open question that does not block", r.waits(11, 15), next("15 min"))
	r.answer(hm(11, 20), 2)
	wantLines(t, "the answer to one that did not block", r.waits(11, 23), next("23 min"))

	r.add(hm(11, 30), "round.hold", "", nil)
	r.add(hm(11, 40), "round.resume", "", nil)
	wantLines(t, "after a hold and a resume", r.waits(11, 45), next("45 min (5 min since resume)"))
}

func TestHealthR3AC2(t *testing.T) {
	r := newHealthRound(t)
	for _, id := range []string{"A", "B", "C"} {
		r.item(hm(9, 1), id)
	}
	r.assign(hm(15, 0), "A", "design", "demo-spec")
	r.assign(hm(15, 0), "B", "implementation", "demo-impl")
	r.assign(hm(15, 0), "", "verify", "demo-tester")
	r.assign(hm(15, 0), "", "test", "demo-tester")
	r.assign(hm(15, 0), "C", "tasks", "demo-spec")
	r.blocked(hm(15, 32), "A", "design")
	r.add(hm(15, 33), "step.paused", "B", map[string]any{"step": "implementation"})
	r.blocked(hm(15, 34), "", "verify")
	r.blocked(hm(15, 35), "", "test")
	want := []string{
		"  waits on orchestrator: A, design blocked, 28 min",
		"  waits on orchestrator: B, implementation paused, 27 min",
		"  waits on orchestrator: round step verify blocked, 26 min",
		"  waits on assistant: round step test blocked, 25 min",
	}
	wantLines(t, "blocked and paused steps", r.waits(16, 0), want...)

	// Questions about another item, and about none, hide none of them.
	r.ask(hm(16, 0), "C", 1, "operator", true)
	r.ask(hm(16, 1), "", 2, "operator", true)
	wantLines(t, "with other questions", r.waits(16, 2),
		"  waits on orchestrator: A, design blocked, 30 min",
		"  waits on orchestrator: B, implementation paused, 29 min",
		"  waits on orchestrator: round step verify blocked, 28 min",
		"  waits on assistant: round step test blocked, 27 min",
		"  waits on operator: question 1 of C, 2 min",
		"  waits on operator: round question 2, 1 min")

	// A blocked step whose question is answered at 16:16 gives 1 min at 16:17.
	r.ask(hm(16, 10), "A", 3, "operator", true)
	wantLines(t, "a question of the blocked item", block(r.waits(16, 11), "  waits on orchestrator: A"))
	r.answer(hm(16, 16), 3)
	got := r.waits(16, 17)
	if !slices.Contains(got, "  waits on orchestrator: A, design blocked, 1 min") {
		t.Errorf("after the answer: %q, want the blocked design since 1 min and not 45", got)
	}

	has := func(when string, h, m int, want string) {
		t.Helper()
		if got := r.waits(h, m); !slices.Contains(got, want) {
			t.Errorf("%s: %q is not in %q", when, want, got)
		}
	}
	r.item(hm(16, 20), "D")
	r.assign(hm(16, 20), "D", "design", "demo-spec")
	r.blocked(hm(16, 25), "D", "design")
	has("a later block of another item", 16, 30, "  waits on orchestrator: A, design blocked, 14 min")
	r.ask(hm(16, 40), "A", 4, "operator", true)
	r.answer(hm(16, 50), 4)
	has("a second answer", 17, 0, "  waits on orchestrator: A, design blocked, 10 min")
	r.add(hm(17, 10), "step.paused", "A", map[string]any{"step": "design"})
	has("a pause after the block", 17, 20, "  waits on orchestrator: A, design paused, 10 min")
}

func TestHealthR3AC3(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	r.item(hm(9, 1), "B")
	r.ask(hm(10, 0), "A", 1, "operator", true)
	r.ask(hm(10, 1), "B", 2, "assistant", true)
	r.ask(hm(10, 2), "B", 3, "operator", false)
	for _, audience := range []string{"", "operator", "assistant"} {
		wantLines(t, "for "+audience, r.waitsFor(audience, 10, 5),
			"  waits on operator: question 1 of A, 5 min",
			"  waits on assistant: question 2 of B, 4 min")
		res := r.readAt(10, 5)
		if text := strings.Join(sectionOf(textOf(t, res), "Health"), "\n"); strings.Contains(text, "not repeated") {
			t.Errorf("Health repeats the text of a question:\n%s", text)
		}
	}

	ref := r.add(hm(10, 6), "decision", "A", map[string]any{"decision": "drop", "by": "operator"})
	r.addRef(hm(10, 7), "item.dropped", "A", map[string]any{}, ref)
	wantLines(t, "of a dropped item", r.waits(10, 9),
		"  waits on operator: question 1 of A, 9 min",
		"  waits on assistant: question 2 of B, 8 min")
	r.answer(hm(10, 10), 1)
	r.answer(hm(10, 10), 2)
	wantLines(t, "answered", r.waits(10, 11), none)
}

func (r *healthRound) request(at, item, repo string) {
	r.t.Helper()
	r.add(at, "merge.requested", item, map[string]any{"repo": repo, "branch": "b", "commit": "1111111", "against": "2222222"})
}

func TestHealthR3AC4(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	r.codeReview(hm(9, 2), "A", 1)
	r.request(hm(10, 0), "A", "app")
	r.request(hm(10, 1), "A", "api")
	r.request(hm(10, 30), "A", "app") // repeated: the first age stays
	wantLines(t, "two repositories", r.waits(10, 40),
		"  waits on assistant: A, merge in app, 40 min",
		"  waits on assistant: A, merge in api, 39 min")
	r.merge(hm(10, 50), "A", "merge.done")
	wantLines(t, "the merge in one", r.waits(10, 51), "  waits on assistant: A, merge in api, 50 min")
}

func TestHealthR3AC6(t *testing.T) {
	// One log with a wait of each of R3.AC1 to R3.AC4, one with that of R3.AC8.
	each := func() *healthRound {
		r := newHealthRound(t)
		for _, id := range []string{"A", "B", "C"} {
			r.item(hm(9, 1), id)
		}
		r.assign(hm(10, 0), "A", "design", "demo-spec")
		r.done(hm(10, 1), "A", "design")
		r.assign(hm(10, 2), "B", "design", "demo-spec")
		r.blocked(hm(10, 3), "B", "design")
		r.ask(hm(10, 4), "", 1, "operator", true)
		r.codeReview(hm(10, 5), "C", 1)
		r.request(hm(10, 6), "C", "app")
		return r
	}
	after := func() *healthRound {
		r := newHealthRound(t)
		r.item(hm(9, 1), "A")
		r.codeReview(hm(9, 2), "A", 1)
		r.request(hm(9, 3), "A", "app")
		r.merge(hm(9, 4), "A", "merge.done")
		r.assign(hm(9, 5), "", "integration", "demo-impl")
		r.done(hm(10, 0), "", "integration")
		return r
	}
	marker := func(r *healthRound) {
		if err := os.WriteFile(filepath.Join(r.dir, "state", "closed"), []byte("closed\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const paused = "  waits: none shown, the round is paused"
	const closed = "  waits: none shown, the round is closed"

	for name, c := range map[string]struct {
		build func() *healthRound
		waits int
	}{"each wait": {each, 4}, "after a round step": {after, 1}} {
		open := c.build()
		waits := open.waits(11, 0)
		if len(waits) != c.waits || waits[0] == none {
			t.Fatalf("%s: %q, want %d waits", name, waits, c.waits)
		}
		facts := open.health(11, 0)
		for how, end := range map[string]struct {
			do   func(r *healthRound)
			want string
		}{
			"hold":            {func(r *healthRound) { r.add(hm(10, 10), "round.hold", "", nil) }, paused},
			"round.closed":    {func(r *healthRound) { r.add(hm(10, 10), "round.closed", "", nil) }, closed},
			"the marker":      {marker, closed},
			"hold and marker": {func(r *healthRound) { r.add(hm(10, 10), "round.hold", "", nil); marker(r) }, closed},
		} {
			r := c.build()
			end.do(r)
			wantLines(t, name+", "+how, r.waits(11, 0), end.want)
			wantLines(t, name+", "+how+": the other lines", r.health(11, 0), facts...)
		}
		r := c.build()
		r.add(hm(10, 10), "round.hold", "", nil)
		r.add(hm(10, 20), "round.resume", "", nil)
		back := r.waits(11, 0)
		if len(back) != len(waits) {
			t.Fatalf("%s after resume: %q, want %q again", name, back, waits)
		}
		for i, l := range back {
			if l != waits[i]+" (40 min since resume)" {
				t.Errorf("%s after resume: %q, want %q and the time since the resume", name, l, waits[i])
			}
		}
	}
}

func TestHealthR3AC7(t *testing.T) {
	for _, scope := range []string{"diagnostic-only", ""} {
		r := newHealthRound(t)
		data := map[string]any{"title": "Item A", "kind": "reproduce-first", "source": "plan",
			"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/A", "branch": "b", "base": "main"}}}
		if scope != "" {
			data["scope"] = scope
		}
		r.add(hm(9, 1), "item.added", "A", data)
		r.assign(hm(10, 0), "A", "reproduction", "demo-reviewer")
		r.blocked(hm(10, 1), "A", "reproduction")
		wantLines(t, scope+" blocked", r.waits(10, 3), "  waits on orchestrator: A, reproduction blocked, 2 min")
		r.done(hm(10, 5), "A", "reproduction")
		waits, second := r.waits(10, 10), block(r.health(10, 10), "  A:")[1:]
		if scope == "" {
			wantLines(t, "an ordinary item", waits, "  waits on orchestrator: A, next step, 5 min")
			wantLines(t, "an ordinary item", second, "    code not reviewed")
		} else {
			wantLines(t, "a reported diagnostic", waits, none)
			wantLines(t, "a reported diagnostic", second, "    diagnostic reported; code not reviewed")
		}
	}

	r := newHealthRound(t)
	r.add(hm(9, 1), "item.added", "A", map[string]any{"title": "Item A", "kind": "reproduce-first",
		"source": "plan", "scope": "diagnostic-only",
		"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/A", "branch": "b", "base": "main"}}})
	r.assign(hm(10, 0), "A", "preparation", "demo-impl")
	r.done(hm(10, 5), "A", "preparation")
	wantLines(t, "a diagnostic that was only prepared", r.waits(10, 35),
		"  waits on orchestrator: A, next step, 30 min")
}

func TestHealthR3AC8(t *testing.T) {
	const follows = "  waits on assistant: what follows integration, "
	// Two items, integration closed at 10:00: one merged, the other one as the
	// case says.
	build := func(review bool) *healthRound {
		r := newHealthRound(t)
		r.item(hm(9, 1), "A")
		r.item(hm(9, 1), "B")
		ref := r.add(hm(9, 2), "decision", "B", map[string]any{"decision": "drop", "by": "operator"})
		r.addRef(hm(9, 2), "item.dropped", "B", map[string]any{}, ref)
		r.codeReview(hm(9, 3), "A", 1)
		r.request(hm(9, 4), "A", "app")
		r.merge(hm(9, 5), "A", "merge.done")
		if review {
			r.assign(hm(9, 6), "", "integration", "demo-reviewer")
			r.review(hm(10, 0), "", 1, "code", nil)
		} else {
			r.assign(hm(9, 6), "", "integration", "demo-impl")
			r.done(hm(10, 0), "", "integration")
		}
		return r
	}
	for _, review := range []bool{true, false} {
		r := build(review)
		wantLines(t, "every item settled", r.waits(15, 4), follows+"5 h 4 min")
		for i := range 5 {
			r.add(hm(10, i+1), "note", "A", map[string]any{"section": "log"})
		}
		wantLines(t, "after five notes", r.waits(15, 4), follows+"5 h 4 min")
		r.assign(hm(15, 5), "", "test", "demo-tester")
		wantLines(t, "test handed out", r.waits(15, 6), none)
		r.done(hm(15, 7), "", "test")
		wantLines(t, "test closed", r.waits(15, 8), "  waits on assistant: what follows test, 1 min")
		r.assign(hm(15, 9), "", "verify", "demo-tester")
		r.done(hm(15, 10), "", "verify")
		r.add(hm(15, 11), "delivery.merged", "", map[string]any{"head": "4444444"})
		wantLines(t, "delivered", r.waits(15, 12), none)

		// An item merged after that delivery has none.
		r.item(hm(15, 13), "C")
		r.codeReview(hm(15, 14), "C", 1)
		r.request(hm(15, 15), "C", "app")
		r.merge(hm(15, 16), "C", "merge.done")
		wantLines(t, "merged after a delivery", r.waits(15, 17), none)
	}

	// The last item merged, or dropped, after integration was closed.
	for _, drop := range []bool{false, true} {
		r := newHealthRound(t)
		r.item(hm(9, 1), "A")
		r.assign(hm(9, 2), "A", "implementation", "demo-impl")
		r.assign(hm(9, 3), "", "integration", "demo-impl")
		r.done(hm(10, 0), "", "integration")
		wantLines(t, "one item in implementation", r.waits(15, 4), none)
		if drop {
			ref := r.add(hm(15, 10), "decision", "A", map[string]any{"decision": "drop", "by": "operator"})
			r.addRef(hm(15, 10), "item.dropped", "A", map[string]any{}, ref)
		} else {
			r.done(hm(15, 8), "A", "implementation")
			r.codeReview(hm(15, 9), "A", 1)
			r.request(hm(15, 9), "A", "app")
			r.merge(hm(15, 10), "A", "merge.done")
		}
		wantLines(t, fmt.Sprintf("the last one settled, dropped %v", drop), r.waits(15, 11), follows+"1 min")
	}

	// None while a merged item is back, a second repository is open, or an item
	// is queued.
	back := build(false)
	back.assign(hm(10, 1), "A", "fixes", "demo-impl")
	wantLines(t, "back for a correction", block(back.waits(10, 5), "  waits on assistant: what"))
	two := newHealthRound(t)
	two.item(hm(9, 1), "A")
	two.codeReview(hm(9, 2), "A", 1)
	two.request(hm(9, 3), "A", "app")
	two.request(hm(9, 3), "A", "api")
	two.merge(hm(9, 4), "A", "merge.done")
	two.assign(hm(9, 5), "", "integration", "demo-impl")
	two.done(hm(10, 0), "", "integration")
	wantLines(t, "a second repository", two.waits(10, 5), "  waits on assistant: A, merge in api, 1 h 2 min")
	queued := build(false)
	queued.item(hm(10, 1), "Q")
	wantLines(t, "a queued item", queued.waits(10, 5), none)

	// A diagnostic that has reported is settled, also when its report is the
	// last thing to close.
	report := newHealthRound(t)
	report.item(hm(9, 1), "A")
	report.add(hm(9, 1), "item.added", "D", map[string]any{"title": "Item D", "kind": "reproduce-first",
		"source": "plan", "scope": "diagnostic-only",
		"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/D", "branch": "b", "base": "main"}}})
	report.codeReview(hm(9, 2), "A", 1)
	report.request(hm(9, 3), "A", "app")
	report.merge(hm(9, 4), "A", "merge.done")
	report.assign(hm(9, 5), "D", "reproduction", "demo-reviewer")
	report.assign(hm(9, 6), "", "integration", "demo-impl")
	report.done(hm(10, 0), "", "integration")
	wantLines(t, "a diagnostic at work", report.waits(10, 5), none)
	report.done(hm(15, 0), "D", "reproduction")
	wantLines(t, "the diagnostic reported", report.waits(15, 1), follows+"1 min")

	// A blocking question of an integrated item is a wait of its own, and its
	// answer starts the age again.
	later := build(false)
	later.ask(hm(15, 0), "A", 1, "operator", true)
	wantLines(t, "a question of a merged item", later.waits(15, 5), "  waits on operator: question 1 of A, 5 min")
	later.answer(hm(15, 20), 1)
	wantLines(t, "its answer", later.waits(15, 21), follows+"1 min")

	// A request that a correction gave up does not keep the item unsettled.
	given := newHealthRound(t)
	given.item(hm(9, 1), "A")
	given.codeReview(hm(9, 2), "A", 1)
	given.request(hm(9, 3), "A", "app")
	given.request(hm(9, 3), "A", "api")
	given.assign(hm(9, 4), "A", "fixes", "demo-impl")
	given.done(hm(9, 5), "A", "fixes")
	given.codeReview(hm(9, 6), "A", 2)
	given.request(hm(9, 7), "A", "app")
	given.assign(hm(9, 8), "", "integration", "demo-impl")
	given.done(hm(10, 0), "", "integration")
	given.merge(hm(15, 0), "A", "merge.done")
	wantLines(t, "the second request given up", given.waits(15, 1), follows+"1 min")

	// A round without a closed round step has none.
	bare := newHealthRound(t)
	bare.item(hm(9, 1), "A")
	bare.codeReview(hm(9, 2), "A", 1)
	bare.request(hm(9, 3), "A", "app")
	bare.merge(hm(9, 4), "A", "merge.done")
	wantLines(t, "no round step", bare.waits(10, 5), none)

	// The question of a dropped item, or without an item, does not hide it.
	asked := newHealthRound(t)
	asked.item(hm(9, 1), "B")
	asked.ask(hm(9, 2), "B", 1, "operator", true)
	asked.ask(hm(9, 3), "", 2, "operator", true)
	ref := asked.add(hm(9, 4), "decision", "B", map[string]any{"decision": "drop", "by": "operator"})
	asked.addRef(hm(9, 4), "item.dropped", "B", map[string]any{}, ref)
	asked.assign(hm(9, 5), "", "integration", "demo-impl")
	asked.done(hm(10, 0), "", "integration")
	wantLines(t, "open questions", asked.waits(10, 5),
		"  waits on operator: question 1 of B, 1 h 3 min",
		"  waits on operator: round question 2, 1 h 2 min",
		follows+"5 min")
}

func TestHealthNFR1Waits(t *testing.T) {
	for _, c := range []struct{ item, repo, want string }{
		{longName, "api", "  waits on assistant: " + longName[:50] + "…, merge in api, 23 h 59 min"},
		{"a", "ap\np", "  waits on assistant: a, merge in ap p, 23 h 59 min"},
	} {
		entries := HealthLines(HealthFacts{Waits: []HealthWait{{Kind: round.MoveMerge, Owner: "assistant",
			Item: c.item, Repo: c.repo, Age: HealthAge{Minutes: 1439}}}})
		wantLines(t, "a merge of "+strconv.Quote(c.repo), cuts(entries[1:]...), c.want)
	}

	ages := map[string]HealthAge{
		"23 h 59 min":   {Minutes: 1439},
		"106751 d 23 h": {Minutes: int(time.Duration(math.MaxInt64) / time.Minute)}, // clock-bound
		"time unknown":  {Unknown: true},
	}
	for words, age := range ages {
		for _, name := range []string{"a", longName} {
			for _, resume := range []bool{false, true} {
				for _, number := range []int{12, 999_999_999_999_999, math.MaxInt} {
					waits := []HealthWait{
						{Kind: round.MoveNextStep, Owner: "orchestrator", Item: name},
						{Kind: round.MoveStoppedStep, Owner: "orchestrator", Item: name, Step: "implementation", State: "blocked"},
						{Kind: round.MoveStoppedStep, Owner: "orchestrator", Step: "integration", State: "blocked"},
						{Kind: round.MoveQuestion, Owner: "assistant", Item: name, Question: number},
						{Kind: round.MoveQuestion, Owner: "assistant", Question: number},
						{Kind: round.MoveMerge, Owner: "assistant", Item: name, Repo: longRepo},
						{Kind: round.MoveAfterRoundStep, Owner: "assistant", Step: "integration"},
					}
					for i := range waits {
						waits[i].Age = age
						if resume {
							since := age
							waits[i].Resumed = &since
						}
					}
					entries := HealthLines(HealthFacts{Waits: waits})
					// Only the widest lines, past that age or a number of 15 digits,
					// leave a name less than 8 characters.
					when := fmt.Sprintf("%s, name of %d, resume %v, number %d", words, len(name), resume, number)
					if words != "106751 d 23 h" && number != math.MaxInt {
						checkWidths(t, when, entries)
					}
					for _, l := range cuts(entries...) {
						if n := utf8.RuneCountInString(l); n > 100 {
							t.Errorf("%s: %d characters: %q", when, n, l)
						}
					}
					got := cuts(entries[1:]...)
					if len(got) != len(waits) {
						t.Fatalf("%d lines for %d waits: %q", len(got), len(waits), got)
					}
					end := ", " + words
					if resume {
						end += " (" + words + " since resume)"
					}
					for i, l := range got {
						if !strings.HasSuffix(l, end) {
							t.Errorf("%q does not end with its ages %q", l, end)
						}
						if (i == 3 || i == 4) && !strings.Contains(l, "question "+strconv.Itoa(number)) {
							t.Errorf("%q has not the whole number %d", l, number)
						}
					}
				}
			}
		}
	}
}

func TestHealthSection(t *testing.T) {
	r := newHealthRound(t)
	for _, id := range []string{"Q", "A", "B", "C", "D", "E", "F"} {
		r.item(hm(9, 1), id)
	}
	integrate := func(at, id string) {
		r.codeReview(at, id, 1)
		r.request(at, id, "app")
		r.merge(at, id, "merge.done")
	}
	integrate(hm(9, 2), "D")
	integrate(hm(9, 3), "E")
	r.add(hm(9, 4), "delivery.merged", "", map[string]any{"head": "4444444"})
	integrate(hm(9, 5), "F")
	for n := 1; n <= 11; n++ {
		r.ask(hm(9, 6), "", n, "operator", false)
		r.answer(hm(9, 6), n)
	}

	r.assign(hm(9, 20), "C", "round0", "demo-reviewer")
	r.review(hm(9, 21), "C", 0, "tasks", nil, "major")
	r.assign(hm(9, 22), "C", "fixes", "demo-spec")
	r.done(hm(9, 23), "C", "fixes")
	r.assign(hm(9, 24), "C", "implementation", "demo-impl")
	r.done(hm(9, 25), "C", "implementation")

	r.assign(hm(9, 30), "", "integration", "demo-reviewer")
	r.review(hm(9, 56), "", 1, "code", nil, "blocker")

	r.codeReview(hm(10, 0), "C", 1, "blocker")
	r.assign(hm(10, 1), "C", "fixes", "demo-impl")
	r.done(hm(10, 2), "C", "fixes")
	r.codeReview(hm(10, 3), "C", 2, "major")
	r.assign(hm(10, 4), "C", "fixes", "demo-impl")
	r.done(hm(10, 5), "C", "fixes")
	r.assign(hm(10, 6), "C", "review", "demo-reviewer")
	r.review(hm(12, 51), "C", 3, "code", []string{"0.1", "1.1", "2.1"})
	r.request(hm(12, 57), "C", "app")

	r.assign(hm(13, 0), "A", "round0", "demo-reviewer")
	r.review(hm(13, 1), "A", 0, "requirements", nil, "minor", "minor")
	r.assign(hm(13, 2), "A", "fixes", "demo-spec")
	r.done(hm(13, 3), "A", "fixes")
	r.assign(hm(13, 4), "A", "design", "demo-spec")

	r.assign(hm(13, 40), "B", "round0", "demo-reviewer")
	r.review(hm(13, 50), "B", 0, "requirements", nil)
	r.add(hm(13, 58), "approval", "B", map[string]any{"feature": "f", "phase": "requirements",
		"commits": map[string]string{"app": "1111111"}, "walden": "0.21.0"})
	r.assign(hm(14, 2), "B", "design", "demo-spec")
	r.blocked(hm(14, 3), "B", "design")

	r.done(hm(14, 33), "A", "design")
	r.assign(hm(14, 48), "", "test", "demo-tester")
	r.add(hm(14, 50), "round.hold", "", nil)
	r.add(hm(14, 55), "round.resume", "", nil)
	r.ask(hm(14, 56), "B", 12, "operator", true)

	wantLines(t, "the section of the design", sectionOf(textOf(t, r.readAt(15, 0)), "Health"),
		"  items: 1 queued, 3 active (1 ready), 2 delivered, 1 integrated since, 0 dropped",
		"  waits on assistant: C, merge in app, 2 h 3 min (5 min since resume)",
		"  waits on orchestrator: A, next step, 27 min (5 min since resume)",
		"  waits on operator: question 12 of B, 4 min",
		"  round step test 12 min, demo-tester, open",
		"  round step closed last: integration, 5 h 4 min ago",
		"  integration review 5 h 4 min ago: 1 blocker open",
		"  A: design closed 27 min ago; fixes: 1 after round 0, 0 after code review",
		"    code not reviewed",
		"    round 0 on requirements: 2 minor open, before last fixes",
		"  B: requirements approved 1 h 2 min ago; fixes: 0 after round 0, 0 after code review",
		"    design 58 min, demo-spec, blocked; code not reviewed",
		"    round 0 on requirements: no finding open",
		"  C: review closed 2 h 9 min ago; fixes: 1 after round 0, 2 after code review",
		"    review on code: no finding open")
}

func TestHealthR4AC2(t *testing.T) {
	check := func(t *testing.T, r *healthRound, reason string) {
		t.Helper()
		res := r.readAt(9, 30)
		text := textOf(t, res)
		wantLines(t, "resources", sectionOf(text, "Exclusive resources")[:1], "  unknown: the lock folder cannot be listed")
		line := "the lock folder " + r.lockDir() + " cannot be listed (" + reason +
			"): the state of the exclusive resources is unknown"
		if !slices.Contains(res.Data.Attention, line) || !strings.Contains(text, "  ! "+line+"\n") {
			t.Errorf("attention %q in the text\n%s\nwant %q", res.Data.Attention, text, line)
		}
		var out bytes.Buffer
		if err := FormatJSON(&out, res.Data); err != nil {
			t.Fatal(err)
		}
		var data struct {
			Resources []Resource `json:"resources"`
			Attention []string   `json:"attention"`
		}
		if err := json.Unmarshal(out.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		if data.Resources == nil || len(data.Resources) != 0 || !slices.Contains(data.Attention, line) {
			t.Errorf("JSON resources %#v, attention %q: want an empty list and the line", data.Resources, data.Attention)
		}
	}

	t.Run("a file in its place", func(t *testing.T) {
		r := newHealthRound(t)
		if err := os.Remove(r.lockDir()); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(r.lockDir(), []byte("not a folder\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		check(t, r, "not a directory")
	})

	r := newHealthRound(t)
	locks := r.lockDir()
	if err := os.Chmod(locks, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locks, 0o755) })
	if _, err := os.ReadDir(locks); err == nil {
		t.Log("not run: a folder without read permission, which this user can still list")
	} else {
		check(t, r, "permission denied")
	}

	missing := newHealthRound(t)
	if err := os.Remove(missing.lockDir()); err != nil {
		t.Fatal(err)
	}
	res := missing.readAt(9, 30)
	wantLines(t, "a folder that does not exist", sectionOf(textOf(t, res), "Exclusive resources")[:1], "  none in use")
	if joined := strings.Join(res.Data.Attention, "\n"); strings.Contains(joined, "cannot be listed") {
		t.Errorf("attention for a folder that does not exist: %q", joined)
	}
}

func TestHealthR4AC4(t *testing.T) {
	r := newHealthRound(t)
	// The round's folder is inside another repository, which has a commit.
	_, outer := r.initGitWorktree(".", "2026-12-07T08:00:00Z")
	source := filepath.Join(t.TempDir(), "source")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	gitExec(t, source, nil, "init", "-q", "-b", "main")
	head := commitIn(t, source, "a.txt", "a\n", "2026-12-07T08:00:00Z")

	// linked makes the worktree of an item and records it with a clean code
	// review of its HEAD, and its merge request.
	minute := 0
	linked := func(id string, reviewed, merged bool) string {
		dir := filepath.Join(r.dir, "wt", "app", id)
		gitExec(t, source, nil, "worktree", "add", "-q", "-b", id, dir, "main")
		minute++
		at := hm(9, minute)
		r.item(at, id)
		if reviewed {
			r.assign(at, id, "review", "demo-reviewer")
			r.add(at, "review.round", id, map[string]any{"round": 1, "on": "code",
				"commits": map[string]string{"app": head}, "findings": []any{},
				"counts": map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0}})
		}
		r.request(at, id, "app")
		if merged {
			r.merge(at, id, "merge.done")
		}
		return dir
	}
	ready, integrated := linked("ready", true, false), linked("integrated", true, true)
	unread := linked("unread", false, false)
	missing := linked("missing", true, false)
	through := linked("through", true, false)

	lines := func() []string {
		var out []string
		for _, l := range r.readAt(9, 30).Data.Attention {
			if strings.Contains(l, "the HEAD of") {
				out = append(out, l)
			}
		}
		return out
	}
	var phases []string
	for _, it := range r.readAt(9, 30).Data.Items {
		phases = append(phases, it.Item+" "+it.Phase)
	}
	wantLines(t, "the items of the log", phases, "ready ready", "integrated integrated", "unread ready",
		"missing ready", "through ready")
	wantLines(t, "every worktree can be read", lines())

	// A worktree that is read through a symbolic link is not unreadable, and
	// neither is one that does not exist.
	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(through, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, through); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(missing); err != nil {
		t.Fatal(err)
	}
	wantLines(t, "through a link, and missing", lines())

	links := map[string]string{}
	for _, dir := range []string{ready, integrated, unread} {
		content, err := os.ReadFile(filepath.Join(dir, ".git"))
		if err != nil {
			t.Fatal(err)
		}
		links[dir] = string(content)
	}
	broken := map[string]func(link string) error{
		"without its link":          func(string) error { return nil },
		"with an empty .git folder": func(link string) error { return os.Mkdir(link, 0o755) },
		"with a link to a missing place": func(link string) error {
			return os.WriteFile(link, []byte("gitdir: "+filepath.Join(r.dir, "nowhere")+"\n"), 0o644)
		},
	}
	want := []string{
		"ready: the HEAD of app cannot be read: its last review cannot be compared with that repository",
		"integrated: the HEAD of app cannot be read: its last review cannot be compared with that repository",
	}
	for name, breakIt := range broken {
		for dir := range links {
			link := filepath.Join(dir, ".git")
			if err := os.RemoveAll(link); err != nil {
				t.Fatal(err)
			}
			if err := breakIt(link); err != nil {
				t.Fatal(err)
			}
		}
		// The first two are the case of the design: git answers with the commit
		// of the repository that holds the round.
		if name != "with a link to a missing place" {
			if got := gitExec(t, ready, nil, "rev-parse", "HEAD"); got != outer {
				t.Fatalf("%s: git gives %s, want the outer commit %s", name, got, outer)
			}
		}
		wantLines(t, name, lines(), want...)
		for dir, content := range links {
			link := filepath.Join(dir, ".git")
			if err := os.RemoveAll(link); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(link, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		wantLines(t, name+", the link put back", lines())
	}

	// A worktree behind a folder that may not be searched is there, and nobody
	// can look at it. With a file in the place of that folder there is none.
	app := filepath.Join(r.dir, "wt", "app")
	if err := os.Chmod(app, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(app, 0o755) })
	if _, err := os.Stat(ready); err == nil {
		t.Log("not run: a folder without search permission, which this user can still search")
	} else {
		wantLines(t, "behind a folder that may not be searched", lines(), append(want,
			"missing: the HEAD of app cannot be read: its last review cannot be compared with that repository",
			"through: the HEAD of app cannot be read: its last review cannot be compared with that repository")...)
	}
	if err := os.Chmod(app, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(app, app+"-aside"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app, []byte("not a folder\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantLines(t, "a file in the place of the folder", lines())
}

// folderState is the name, size, time and bytes of everything in a folder.
func folderState(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		var content []byte
		if info.Mode().IsRegular() {
			if content, err = os.ReadFile(path); err != nil {
				return err
			}
		}
		out = append(out, fmt.Sprintf("%s %v %d %d %q", path, info.Mode(), info.Size(), info.ModTime().UnixNano(), content))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHealthNFR2(t *testing.T) {
	r := newHealthRound(t)
	r.item(hm(9, 1), "A")
	r.codeReview(hm(9, 2), "A", 1, "major")
	r.assign(hm(9, 3), "", "integration", "demo-impl")
	r.done(hm(9, 4), "", "integration")

	lock, err := os.OpenFile(filepath.Join(r.dir, "state", "events.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}

	before := folderState(t, r.dir)
	read := make(chan string, 1)
	opts := testOpts(time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC))
	opts.Herdr = r.team.Core
	opts.WithTelemetry = true
	go func() {
		res, err := Read(context.Background(), r.dir, opts)
		if err != nil {
			read <- err.Error()
			return
		}
		var out bytes.Buffer
		_ = FormatText(&out, res)
		read <- out.String()
	}()
	select {
	case text := <-read:
		if len(sectionOf(text, "Health")) == 0 {
			t.Errorf("no section: %s", text)
		}
	case <-time.After(60 * time.Second): // clock-bound
		t.Fatal("the reading did not end while the log lock was held")
	}
	wantLines(t, "the folder after a reading", folderState(t, r.dir), before...)
}
