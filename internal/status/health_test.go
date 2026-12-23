package status

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

const healthTeam = "demo-orch\torchestrator\tpi\ndemo-spec\tspec\tpi\ndemo-impl\timplementer\tpi\n" +
	"demo-reviewer\treviewer\tpi\ndemo-tester\ttester\tpi\n"

// healthRound is a factory folder whose log a test writes by hand, on one day.
type healthRound struct {
	*factoryBuilder
	team  *herdrtest.Team
	found map[string]int // findings so far of a scope and a round
}

func newHealthRound(t *testing.T) *healthRound {
	t.Helper()
	f := newFactory(t, healthTeam)
	f.openLog(hm(9, 0), "demo")
	return &healthRound{f, herdrtest.RegisterTeam(t, f.dir, nil), map[string]int{}}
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
	return res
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

	r.codeReview(hm(11, 30), "A", 1)
	r.merge(hm(11, 31), "A", "merge.requested")
	r.merge(hm(11, 32), "A", "merge.done")
	r.assign(hm(11, 33), "A", "implementation", "demo-impl")
	item("a merge, for an item assigned again", 11, 42, "  A: merged in app 10 min ago; "+noFixes)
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

func linesOf(f HealthFacts) []string { return cuts(HealthLines(f)...) }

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
		"106751 d 23 h": {Minutes: int(time.Duration(math.MaxInt64) / time.Minute)},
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
