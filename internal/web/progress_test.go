package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

// progressStart is the time of the first event of a round of these tests.
var progressStart = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

const (
	progressCommit  = "1111111"
	progressAgainst = "2222222"
)

// progressRound is a round of the tests of Progress: a folder, a log written by
// hand and the fake Core.
type progressRound struct {
	t      *testing.T
	dir    string
	locks  string
	team   *herdrtest.Team
	events []board.Event
	clock  time.Time // of the next event
	now    time.Time // of the reading
	zone   *time.Location
}

// newProgressRound makes a round whose team has the agents, registered and
// idle.
func newProgressRound(t *testing.T, agents ...string) *progressRound {
	t.Helper()
	if len(agents) == 0 {
		agents = []string{"wf-orch", "wf-spec", "wf-impl", "wf-rev", "wf-tester"}
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &progressRound{t: t, dir: filepath.Join(root, "factory"), locks: filepath.Join(root, "locks"),
		clock: progressStart, now: progressStart.Add(12 * time.Hour), zone: time.UTC} // clock-bound
	for _, folder := range []string{r.at("board"), r.at("state"), r.locks} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var team strings.Builder
	for _, name := range agents {
		role := "implementer"
		if strings.HasSuffix(name, "orch") {
			role = "orchestrator"
		}
		fmt.Fprintf(&team, "%s\t%s\tclaude\tnone\t-\n", name, role)
	}
	r.write(r.at("team.tsv"), team.String())
	r.write(r.at("factory.env"), "ROUND=\"demo\"\nLOCK_DIR=\""+r.locks+"\"\n")
	r.team = herdrtest.RegisterTeam(t, r.dir, nil)
	r.put("assistant", "log.opened", "", map[string]any{"format": 1, "round": "demo", "version": "0.10.0"}, "")
	return r
}

func (r *progressRound) at(parts ...string) string {
	return filepath.Join(append([]string{r.dir}, parts...)...)
}

func (r *progressRound) write(path, content string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// wait moves the clock of the events on.
func (r *progressRound) wait(minutes int) {
	r.clock = r.clock.Add(time.Duration(minutes) * time.Minute) // clock-bound
}

// put writes an event at the clock of the round and folds the log, so that a
// log that the board refuses fails the test.
func (r *progressRound) put(actor, typ, item string, data map[string]any, text string, ref ...int64) int64 {
	r.t.Helper()
	return r.putAt(r.clock.UTC().Format("2006-01-02T15:04:05.000Z"), actor, typ, item, data, text, ref...)
}

func (r *progressRound) putAt(at, actor, typ, item string, data map[string]any, text string, ref ...int64) int64 {
	r.t.Helper()
	if data == nil {
		data = map[string]any{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		r.t.Fatal(err)
	}
	e := board.Event{Seq: int64(len(r.events) + 1), At: at, Actor: actor, Type: typ, Data: raw, Text: text}
	if item != "" {
		e.Item = &item
	}
	if len(ref) > 0 {
		e.Ref = &ref[0]
	}
	r.events = append(r.events, e)
	if _, err := board.Fold(r.events); err != nil {
		r.t.Fatalf("the log is not valid: %v", err)
	}
	r.save("")
	return e.Seq
}

// save writes the log, with tail after its last event.
func (r *progressRound) save(tail string) {
	r.t.Helper()
	var out strings.Builder
	for _, e := range r.events {
		line, err := json.Marshal(e)
		if err != nil {
			r.t.Fatal(err)
		}
		out.Write(append(line, '\n'))
	}
	r.write(r.at("board", "events.jsonl"), out.String()+tail)
}

// add records an item with a worktree wt/<repo>/<id> for each repository.
func (r *progressRound) add(id, feature string, repos ...string) {
	r.t.Helper()
	if len(repos) == 0 {
		repos = []string{"app"}
	}
	var worktrees []any
	for _, repo := range repos {
		worktrees = append(worktrees, map[string]any{"repo": repo, "path": "wt/" + repo + "/" + id,
			"branch": "fs/" + id, "base": "origin/main"})
	}
	data := map[string]any{"title": "Item " + id, "kind": "maintenance", "source": "plan", "worktrees": worktrees}
	if feature != "" {
		data["kind"], data["feature"] = "feature", feature
	}
	r.put("wf-orch", "item.added", id, data, "")
}

// assign gives a step of an item, or of the round with no item.
func (r *progressRound) assign(item, to, step string, on ...string) int64 {
	r.t.Helper()
	data := map[string]any{"to": to, "step": step}
	if len(on) > 0 {
		data["on"] = on[0]
	}
	return r.put("wf-orch", "item.assigned", item, data, "")
}

func (r *progressRound) done(item, step string) int64 {
	r.t.Helper()
	return r.put("wf-impl", "step.done", item, map[string]any{"step": step}, "")
}

func (r *progressRound) block(item, step, reason string) {
	r.t.Helper()
	r.put("wf-impl", "step.blocked", item, map[string]any{"step": step, "reason": reason}, "")
}

// step gives a step and closes it after the minutes.
func (r *progressRound) step(item, step string, minutes int, on ...string) {
	r.t.Helper()
	r.assign(item, "wf-impl", step, on...)
	r.wait(minutes)
	r.done(item, step)
}

// review writes a review.round, with a new finding for each severity, and
// closes the findings that closes names. It returns the ids of the new ones.
func (r *progressRound) review(item string, round int, on string, severities []string, closes ...string) []string {
	r.t.Helper()
	state, err := board.Fold(r.events)
	if err != nil {
		r.t.Fatal(err)
	}
	var track *board.Track
	for _, it := range state.Items {
		if it.ID == item {
			track = &it.Track
		}
	}
	if item == "" {
		track = state.RoundSteps["integration"]
	}
	before := 0
	if track != nil {
		for _, f := range track.Findings {
			if f.Round == round {
				before++
			}
		}
	}
	var ids []string
	findings := []any{}
	counts := map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0}
	for i, s := range severities {
		counts[s]++
		ids = append(ids, fmt.Sprintf("%d.%d", round, before+i+1))
		findings = append(findings, map[string]any{"id": ids[i], "severity": s,
			"owner": "wf-impl", "place": "a", "title": "t", "detail": "d"})
	}
	data := map[string]any{"round": round, "on": on, "commits": map[string]string{"app": progressCommit},
		"findings": findings, "counts": counts}
	if len(closes) > 0 {
		data["closes"] = closes
	}
	r.put("wf-rev", "review.round", item, data, "")
	return ids
}

// codeReview gives the review step of an item and closes it with its findings.
func (r *progressRound) codeReview(item string, severities []string, closes ...string) []string {
	r.t.Helper()
	r.assign(item, "wf-rev", "review", "code")
	return r.review(item, 1, "code", severities, closes...)
}

// drop drops an item, after the decision that says so.
func (r *progressRound) drop(item string) {
	r.t.Helper()
	seq := r.put("wf-orch", "decision", item, map[string]any{"decision": "drop it", "by": "assistant"}, "")
	r.put("wf-orch", "item.dropped", item, nil, "", seq)
}

// ask asks the question with that number, after as many answered ones that
// block nothing as the numbers before it need.
func (r *progressRound) ask(number int, item, audience string, blocking bool, text string) {
	r.t.Helper()
	state, err := board.Fold(r.events)
	if err != nil {
		r.t.Fatal(err)
	}
	for n := len(state.Questions) + 1; n < number; n++ {
		r.put("wf-orch", "question.asked", "",
			map[string]any{"number": n, "audience": "assistant", "blocking": false, "question": "Noted?"}, "")
		r.answer(n)
	}
	r.put("wf-orch", "question.asked", item,
		map[string]any{"number": number, "audience": audience, "blocking": blocking, "question": text}, "")
}

func (r *progressRound) answer(number int) {
	r.t.Helper()
	r.put("assistant", "question.answered", "", map[string]any{"number": number, "answer": "yes", "by": "assistant"}, "")
}

func (r *progressRound) request(item, repo string) {
	r.t.Helper()
	r.put("wf-orch", "merge.requested", item,
		map[string]any{"repo": repo, "branch": "fs/" + item, "commit": progressCommit, "against": progressAgainst}, "")
}

func (r *progressRound) merged(item, repo string) {
	r.t.Helper()
	r.put("assistant", "merge.done", item,
		map[string]any{"repo": repo, "commit": progressCommit, "tree": strings.Repeat("3", 40), "as_predicted": true}, "")
}

func (r *progressRound) merge(item, repo string) {
	r.t.Helper()
	r.request(item, repo)
	r.merged(item, repo)
}

func (r *progressRound) deliver() {
	r.t.Helper()
	r.put("assistant", "delivery.merged", "", map[string]any{"head": progressCommit}, "")
}

// address is where the fake Core has the agent.
func (r *progressRound) address(name string) string {
	r.t.Helper()
	record, ok := r.team.Records[name]
	if !ok {
		r.t.Fatalf("no agent %s", name)
	}
	return record.Address
}

// report sets the word that Core reports for the agent.
func (r *progressRound) report(name, word string) {
	r.t.Helper()
	r.team.Core.Report(r.address(name), word, 200)
}

// read is one reading of the round, with the part Progress or without it.
func (r *progressRound) read(progress bool) (*status.Data, error) {
	opts := status.DefaultOptions()
	opts.Herdr = r.team.Core
	opts.Now = func() time.Time { return r.now }
	opts.Zone = r.zone
	opts.DiskFree = func(string) (float64, error) { return 100, nil }
	opts.Progress = progress
	res, err := status.Read(context.Background(), r.dir, opts)
	if err != nil {
		return nil, err
	}
	return res.Data, nil
}

// pageOf is the answer of the handler of the page to GET /.
func pageOf(t *testing.T, progress bool, rounds ...*progressRound) string {
	t.Helper()
	var folders []string
	byFolder := map[string]*progressRound{}
	for _, r := range rounds {
		folders = append(folders, r.dir)
		byFolder[r.dir] = r
	}
	first := rounds[0]
	srv := New(Config{Folders: folders, Keep: 0, Now: func() time.Time { return first.now }, Zone: first.zone,
		Read: func(_ context.Context, folder string) (*status.Data, error) { return byFolder[folder].read(progress) }})
	rec := httptest.NewRecorder()
	srv.Handler([]string{"view.test"}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://view.test/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("the page: %d %s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func (r *progressRound) page() string {
	r.t.Helper()
	return pageOf(r.t, true, r)
}

// words is markup without its tags.
func words(markup string) string {
	return html.UnescapeString(anyTag.ReplaceAllString(markup, ""))
}

// progressSection is the part Progress of the first panel, or empty.
func progressSection(page string) string {
	_, rest, found := strings.Cut(page, `<h3>Progress</h3>`)
	if !found {
		return ""
	}
	section, _, _ := strings.Cut(rest, `</section>`)
	return section
}

var factRow = regexp.MustCompile(`(?s)<div><dt>(.*?)</dt><dd>(.*?)</dd></div>`)

// facts is the rows of Progress, by their names, without tags.
func facts(page string) map[string]string {
	out := map[string]string{}
	// A detail has lines of its own.
	for _, m := range factRow.FindAllStringSubmatch(detailsElement.ReplaceAllString(progressSection(page), ""), -1) {
		out[words(m[1])] = words(m[2])
	}
	return out
}

func wantFact(t *testing.T, page, name, want string) {
	t.Helper()
	if got := facts(page)[name]; got != want {
		t.Errorf("%s:\n%q\nwant:\n%q", name, got, want)
	}
}

// itemRow is a row of Items: its five cells without the state, the state, and
// the lines of its second row.
type itemRow struct {
	cells []string
	state string
	more  []string
	raw   string // the second row as it is in the page
}

var (
	tableRow  = regexp.MustCompile(`(?s)<tr class="([^"]*)">(.*?)</tr>`)
	tableCell = regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`)
	nowState  = regexp.MustCompile(`(?s)<small class="now">(.*?)</small>`)
	moreLine  = regexp.MustCompile(`(?s)<p>(.*?)</p>`)
)

// itemRows is the rows of the section Items, by item id.
func itemRows(t *testing.T, page string) map[string]*itemRow {
	t.Helper()
	_, rest, _ := strings.Cut(page, `<h3>Items</h3>`)
	section, _, _ := strings.Cut(rest, `</section>`)
	out := map[string]*itemRow{}
	var last *itemRow
	for _, row := range tableRow.FindAllStringSubmatch(section, -1) {
		if strings.HasPrefix(row[1], "more") {
			last.raw = row[2]
			// The details of an item have lines of their own.
			lines, _, _ := strings.Cut(row[2], `<details`)
			for _, l := range moreLine.FindAllStringSubmatch(lines, -1) {
				last.more = append(last.more, words(l[1]))
			}
			continue
		}
		r := &itemRow{}
		if m := nowState.FindStringSubmatch(row[2]); m != nil {
			r.state = words(m[1])
		}
		for _, c := range tableCell.FindAllStringSubmatch(nowState.ReplaceAllString(row[2], ""), -1) {
			r.cells = append(r.cells, c[1])
		}
		id, _, found := strings.Cut(strings.TrimPrefix(r.cells[0], "<b>"), "</b>")
		if !found {
			t.Fatalf("a row without an item: %s", row[2])
		}
		out[html.UnescapeString(id)] = r
		last = r
	}
	return out
}

func wantState(t *testing.T, rows map[string]*itemRow, id, want string) {
	t.Helper()
	got := ""
	if r := rows[id]; r != nil {
		got = r.state
	}
	if got != want {
		t.Errorf("state of %s: %q, want %q", id, got, want)
	}
}

func wantMore(t *testing.T, rows map[string]*itemRow, id string, want ...string) {
	t.Helper()
	var got []string
	if r := rows[id]; r != nil {
		got = r.more
	}
	if !slices.Equal(got, want) {
		t.Errorf("second row of %s:\n%q\nwant:\n%q", id, got, want)
	}
}

func TestProgressR1AC1(t *testing.T) {
	r := newProgressRound(t)
	for _, id := range []string{"D1", "D2", "I", "M", "Q", "X"} {
		r.add(id, "")
	}
	r.merge("D1", "app")
	r.merge("D2", "app")
	r.deliver()
	r.merge("I", "app")
	r.assign("M", "wf-impl", "implementation")
	r.drop("X")
	wantFact(t, r.page(), "Items",
		"3 of 5 integrated, 2 of those delivered; 2 left, 0 with a merge requested; counted apart, dropped: 1")

	// A diagnostic that has reported, and a merge requested.
	r.put("wf-orch", "item.added", "R", map[string]any{"title": "Look", "kind": "reproduce-first", "source": "plan",
		"scope": "diagnostic-only", "worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/R",
			"branch": "fs/R", "base": "origin/main"}}}, "")
	r.step("R", "reproduction", 5)
	r.done("M", "implementation")
	r.request("M", "app")
	wantFact(t, r.page(), "Items",
		"3 of 5 integrated, 2 of those delivered; 2 left, 1 with a merge requested; counted apart, dropped: 1, reported diagnostics: 1")

	// Every item integrated and nothing delivered is not a finished round.
	all := newProgressRound(t)
	all.add("A", "")
	all.add("B", "")
	all.merge("A", "app")
	all.merge("B", "app")
	wantFact(t, all.page(), "Items",
		"2 of 2 integrated, 0 of those delivered; 0 left, 0 with a merge requested; the delivery is still to come")

	wantFact(t, newProgressRound(t).page(), "Items", "the board has no item")

	// Merged in one repository, with an open request in the other: left, and
	// Health counts it as integrated.
	two := newProgressRound(t)
	two.add("A", "", "app", "web")
	two.add("B", "")
	two.request("A", "app")
	two.request("A", "web")
	two.merged("A", "app")
	two.merge("B", "app")
	page := two.page()
	wantFact(t, page, "Items",
		"1 of 2 integrated (1 more with a merge still open), 0 of those delivered; 1 left, 1 with a merge requested")
	if health := healthSection(page); !strings.Contains(health, "0 delivered, 2 integrated") {
		t.Errorf("Health: %s", health)
	}
}

func TestProgressR1AC2(t *testing.T) {
	r := newProgressRound(t)
	for _, id := range []string{"DEL", "INT", "DRP", "REQ", "OPN", "BLK", "PAU", "QUE", "NOT", "TSK", "DSG", "IMP", "BACK"} {
		r.add(id, "")
	}
	r.put("wf-orch", "item.added", "REP", map[string]any{"title": "Look", "kind": "reproduce-first", "source": "plan",
		"scope": "diagnostic-only", "worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/REP",
			"branch": "fs/REP", "base": "origin/main"}}}, "")
	r.step("REP", "reproduction", 1)
	r.merge("DEL", "app")
	r.deliver()
	r.merge("INT", "app")
	r.drop("DRP")
	r.step("REQ", "implementation", 1)
	r.request("REQ", "app")
	r.assign("OPN", "wf-impl", "implementation")
	r.assign("BLK", "wf-impl", "implementation")
	r.block("BLK", "implementation", "no key")
	r.assign("PAU", "wf-impl", "implementation")
	r.put("wf-impl", "step.paused", "PAU", map[string]any{"step": "implementation"}, "")
	r.ask(40, "QUE", "operator", true, "Which one?")

	// Tasks approved, design closed and implementation closed.
	r.assign("TSK", "wf-rev", "round0", "tasks")
	r.review("TSK", 0, "tasks", nil)
	r.put("assistant", "approval", "TSK", map[string]any{"feature": "f", "phase": "tasks",
		"commits": map[string]string{"app": progressCommit}, "walden": "0.21.0"}, "", int64(len(r.events)))
	r.step("DSG", "design", 1)
	r.step("IMP", "implementation", 1)

	// Merged, given back and corrected.
	r.merge("BACK", "app")
	r.step("BACK", "fixes", 1)
	r.now = r.clock.Add(5 * time.Minute) // clock-bound

	page := r.page()
	rows := itemRows(t, page)
	for id, state := range map[string]string{
		"DEL": "delivered ✓", "INT": "integrated ✓", "DRP": "dropped", "REQ": "merge requested",
		"REP": "reported ✓", "OPN": "open", "BLK": "blocked", "PAU": "paused", "QUE": "question open",
		"NOT": "not started", "TSK": "next step not given", "DSG": "next step not given",
		"IMP": "next step not given", "BACK": "next step not given",
	} {
		wantState(t, rows, id, state)
	}
	wantMore(t, rows, "TSK", "last result: tasks approved 8 min ago")
	wantMore(t, rows, "DSG", "last result: design closed 7 min ago")
	wantMore(t, rows, "IMP", "code not reviewed", "last result: implementation closed 6 min ago")
	wantMore(t, rows, "BACK", "last result: fixes closed 5 min ago")

	// The present cells are those of the page without the feature, and a merge
	// request is not called waiting.
	without := itemRows(t, pageOf(t, false, r))
	for id, row := range rows {
		if !slices.Equal(row.cells, without[id].cells) {
			t.Errorf("cells of %s:\n%q\nwithout the feature:\n%q", id, row.cells, without[id].cells)
		}
	}
	if len(rows) != len(without) {
		t.Errorf("%d rows, %d without the feature", len(rows), len(without))
	}
	if waiting := words(rows["REQ"].cells[3]); waiting != "" {
		t.Errorf("Waiting for of REQ: %q", waiting)
	}

	// Requested again, and a new assignment that voids a request.
	r.request("BACK", "app")
	wantState(t, itemRows(t, r.page()), "BACK", "merge requested")
	r.assign("BACK", "wf-impl", "fixes")
	wantState(t, itemRows(t, r.page()), "BACK", "open")
}

func TestProgressR1AC3(t *testing.T) {
	r := newProgressRound(t)
	r.add("A", "")
	r.add("Z", "")
	r.step("A", "implementation", 1)
	wantMore(t, itemRows(t, r.page()), "A", "code not reviewed", "last result: implementation closed 11 h 59 min ago")

	review := func() string {
		t.Helper()
		row := itemRows(t, r.page())["A"]
		if len(row.more) == 0 {
			return ""
		}
		return row.more[0]
	}
	want := func(words string) {
		t.Helper()
		if got := review(); got != words {
			t.Errorf("code review:\n%q\nwant:\n%q", got, words)
		}
	}

	major := r.codeReview("A", []string{"major"})
	want("last code review: 1 major open")
	r.step("A", "fixes", 1)
	want("last code review: 1 major open; found before fixes closed since")
	minors := r.codeReview("A", []string{"minor", "minor"}, major...)
	want("last code review: 2 minor open, no blocker and no major ✓")
	r.codeReview("A", nil, minors...)
	want("last code review: no blocker and no major open ✓")
	r.step("A", "design", 1)
	want("last code review: no blocker and no major open; design closed since: nothing was reviewed since")
	r.merge("A", "app")
	want("last code review: no blocker and no major open; design closed since: nothing was reviewed since")

	// A clean review again, then a round 0 with a blocker, which is no code
	// review and changes nothing of it.
	r.codeReview("A", nil)
	want("last code review: no blocker and no major open ✓")
	r.assign("A", "wf-rev", "round0", "design")
	r.review("A", 0, "design", []string{"blocker"})
	want("last code review: no blocker and no major open ✓")

	// A clean round 0 is no code review: nothing without an implementation,
	// and not reviewed with one.
	r.step("Z", "design", 1)
	r.assign("Z", "wf-rev", "round0", "design")
	r.review("Z", 0, "design", nil)
	if more := itemRows(t, r.page())["Z"].more; slices.ContainsFunc(more, func(s string) bool { return strings.Contains(s, "review") }) {
		t.Errorf("Z has had no implementation: %q", more)
	}
	r.step("Z", "implementation", 1)
	r.now = r.clock.Add(5 * time.Minute) // clock-bound
	wantMore(t, itemRows(t, r.page()), "Z", "code not reviewed", "last result: implementation closed 5 min ago")
}

func TestProgressR1AC4(t *testing.T) {
	r := newProgressRound(t)
	r.add("A", "")
	rows := func(want string) {
		t.Helper()
		page := r.page()
		wantFact(t, page, "Round steps", want)
		if strings.Contains(facts(page)["Round steps"], "passed") {
			t.Error("a closed step is not said to have passed")
		}
	}
	rows("integration not started; test not started; verify not started")
	r.assign("", "wf-impl", "integration")
	rows("integration open; test not started; verify not started")
	r.done("", "integration")
	r.assign("", "wf-tester", "test")
	r.block("", "test", "no browser")
	rows("integration closed; test blocked; verify not started")
	r.assign("", "wf-orch", "verify")
	r.put("wf-orch", "step.paused", "", map[string]any{"step": "verify"}, "")
	rows("integration closed; test blocked; verify paused")
	r.assign("", "wf-rev", "integration")
	rows("integration open; test blocked; verify paused")
	r.review("", 1, "code", nil)
	rows("integration closed; test blocked; verify paused")
}

func TestProgressR1AC7(t *testing.T) {
	r := newProgressRound(t)
	for _, id := range []string{"DEL", "INT", "PART", "REQ", "CLN", "DRT", "LATE", "IMP", "DRP", "NOT", "OPN", "BLK", "PAU", "QUE"} {
		r.add(id, "")
	}
	r.put("wf-orch", "item.added", "REP", map[string]any{"title": "Look", "kind": "reproduce-first", "source": "plan",
		"scope": "diagnostic-only", "worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/REP",
			"branch": "fs/REP", "base": "origin/main"}}}, "")
	r.step("REP", "reproduction", 1)
	r.merge("DEL", "app")
	r.deliver()
	r.merge("INT", "app")
	r.request("PART", "web")
	r.merge("PART", "app")
	r.request("REQ", "app")
	r.codeReview("CLN", nil)
	r.codeReview("DRT", []string{"major"})
	r.codeReview("LATE", nil)
	r.step("LATE", "design", 1)
	r.step("IMP", "implementation", 1)
	r.drop("DRP")
	r.assign("OPN", "wf-impl", "implementation")
	r.assign("BLK", "wf-impl", "implementation")
	r.block("BLK", "implementation", "no key")
	r.assign("PAU", "wf-impl", "implementation")
	r.put("wf-impl", "step.paused", "PAU", map[string]any{"step": "implementation"}, "")
	r.ask(40, "QUE", "operator", true, "Which one?")
	r.step("", "integration", 1)

	page := r.page()
	rows := itemRows(t, page)
	var marked []string
	for id, row := range rows {
		if strings.Contains(row.state, "✓") {
			marked = append(marked, id+" state")
		}
		for _, line := range row.more {
			if strings.Contains(line, "✓") {
				marked = append(marked, id+" review")
			}
		}
	}
	slices.Sort(marked)
	if want := []string{"CLN review", "DEL state", "INT state", "REP state"}; !slices.Equal(marked, want) {
		t.Errorf("marks: %q, want %q", marked, want)
	}
	part := progressSection(page)
	if strings.Contains(part, "✓") {
		t.Errorf("a mark in Progress: %s", part)
	}
	const hidden = `<span aria-hidden="true">✓</span>`
	if n := strings.Count(page, "✓"); n != 4 || n != strings.Count(page, hidden) {
		t.Errorf("%d marks, %d hidden from a screen reader", n, strings.Count(page, hidden))
	}

	// Without the marks and the classes the text is the same and names every
	// state.
	bare := regexp.MustCompile(` class="[^"]*"`).ReplaceAllString(strings.ReplaceAll(page, hidden, ""), "")
	_, body, _ := strings.Cut(bare, "<body>")
	text := words(body)
	_, styled, _ := strings.Cut(page, "<body>")
	if text != words(strings.ReplaceAll(styled, hidden, "")) {
		t.Error("the text differs without the classes")
	}
	for _, state := range []string{"delivered", "integrated", "merge requested", "reported", "dropped", "not started",
		"next step not given", "open", "blocked", "paused", "question open"} {
		if !strings.Contains(text, state) {
			t.Errorf("the text does not name the state %q", state)
		}
	}
}

// taskPath is the task document of a feature in the worktree of an item.
func (r *progressRound) taskPath(repo, id, feature string) string {
	return r.at("wt", repo, id, ".walden", "specs", feature, "tasks.md")
}

// taskList is a task document with total tasks, the first done of them checked.
func taskList(done, total int) string {
	var b strings.Builder
	b.WriteString("# Implementation Plan\n\n")
	for n := 1; n <= total; n++ {
		box := " "
		if n <= done {
			box = "x"
		}
		fmt.Fprintf(&b, "- [%s] %d. Task %d\n  - Requirements: `R1.AC1`\n", box, n, n)
	}
	return b.String()
}

func TestProgressR1AC5(t *testing.T) {
	r := newProgressRound(t)
	r.add("IMP", "f")
	r.add("REV", "f")
	r.add("RDY", "f")
	r.add("DSG", "f")
	r.add("NOF", "")
	r.add("TWO", "f", "app", "web")
	r.assign("IMP", "wf-impl", "implementation")
	r.step("REV", "implementation", 1)
	r.assign("REV", "wf-rev", "review", "code")
	r.request("RDY", "app")
	r.assign("DSG", "wf-spec", "design")
	r.assign("NOF", "wf-impl", "implementation")
	r.assign("TWO", "wf-impl", "implementation")

	// Nine tasks of which four are checked: subtasks count in place of their
	// task, and a box in a fenced block, one in the text of a task and one
	// without a number do not count.
	doc := func(fifth string) string {
		return "# Implementation Plan\n\n" +
			"- [x] 1. One\n- [x] 2. Two\n" +
			"- [ ] 3. Three, with subtasks\n  - [x] 3.1 First of three\n  - [x] 3.2 Second of three\n" +
			"  - [ ] 3.3 Third of three\n" +
			"- [" + fifth + "] 4. Four\n  - The text of a task with - [x] 9. a box in it\n  - [x] a box without a number\n" +
			"    - [x] 8. a box too far in\n" +
			"- [ ] 5. Five\n\n```text\n- [x] 6. A box in a fenced block\n```\n\n~~~~\n~~~\n- [x] 7. Still fenced\n~~~~\n" +
			"- [ ] 6. Six\n- [ ] 7. Seven\n"
	}
	for _, id := range []string{"IMP", "REV", "RDY", "DSG"} {
		r.write(r.taskPath("app", id, "f"), doc(" "))
	}
	r.write(r.taskPath("app", "NOF", "f"), doc(" "))
	r.write(r.taskPath("app", "TWO", "f"), taskList(1, 2))
	r.write(r.taskPath("web", "TWO", "f"), taskList(3, 3))

	line := func(rows map[string]*itemRow, id string) []string {
		var out []string
		for _, l := range rows[id].more {
			if strings.HasPrefix(l, "tasks in ") {
				out = append(out, l)
			}
		}
		return out
	}
	rows := itemRows(t, r.page())
	nine := []string{"tasks in app: 4 of 9 checked off, not verified"}
	for id, want := range map[string][]string{
		"IMP": nine, "REV": nine, "RDY": nine, "DSG": nil, "NOF": nil,
		"TWO": {"tasks in app: 1 of 2 checked off, not verified", "tasks in web: 3 of 3 checked off, not verified"},
	} {
		if got := line(rows, id); !slices.Equal(got, want) {
			t.Errorf("tasks of %s: %q, want %q", id, got, want)
		}
	}

	// One more is there at the next reading.
	r.write(r.taskPath("app", "IMP", "f"), doc("x"))
	if got := line(itemRows(t, r.page()), "IMP"); !slices.Equal(got, []string{"tasks in app: 5 of 9 checked off, not verified"}) {
		t.Errorf("the next reading: %q", got)
	}
}

var detailsElement = regexp.MustCompile(`(?s)<details.*?</details>`)

func TestProgressR1AC6(t *testing.T) {
	// A round with one item whose document is good, or made bad by spoil.
	const good = "tasks in app: 4 of 9 checked off, not verified"
	round := func(feature string) *progressRound {
		r := newProgressRound(t)
		r.add("A", feature)
		r.add("B", "")
		r.assign("A", "wf-impl", "implementation")
		r.ask(1, "B", "operator", true, "Which one?")
		r.write(r.taskPath("app", "A", feature), taskList(4, 9))
		return r
	}
	whole := round("f")
	// The panel without the folder, the details and the tasks line.
	panel := func(r *progressRound, page string) string {
		page = detailsElement.ReplaceAllString(strings.ReplaceAll(page, r.dir, "DIR"), "")
		return strings.ReplaceAll(page, "tasks in app: unknown", good)
	}
	complete := panel(whole, whole.page())
	if !strings.Contains(complete, good) {
		t.Fatalf("the good document: %q", itemRows(t, whole.page())["A"].more)
	}

	unknown := func(name string, r *progressRound, page string) {
		t.Helper()
		var got []string
		for _, l := range itemRows(t, page)["A"].more {
			if strings.HasPrefix(l, "tasks in ") {
				got = append(got, l)
			}
		}
		if !slices.Equal(got, []string{"tasks in app: unknown"}) {
			t.Errorf("%s: %q, want unknown", name, got)
		}
		if other := panel(r, page); other != complete {
			t.Errorf("%s: the rest of the panel differs from that of a good document", name)
		}
	}

	for _, c := range []struct {
		name  string
		spoil func(r *progressRound, path string)
	}{
		{"no worktree", func(r *progressRound, _ string) { os.RemoveAll(r.at("wt", "app", "A")) }},
		{"no document", func(_ *progressRound, path string) { os.Remove(path) }},
		{"no tasks", func(r *progressRound, path string) { r.write(path, "# Implementation Plan\n\nNothing yet.\n") }},
		{"a folder in its place", func(_ *progressRound, path string) {
			os.Remove(path)
			os.Mkdir(path, 0o755)
		}},
		{"a link in its place", func(r *progressRound, path string) {
			other := r.at("other.md")
			r.write(other, taskList(4, 9))
			os.Remove(path)
			if err := os.Symlink(other, path); err != nil {
				t.Fatal(err)
			}
		}},
		{"no read permission", func(_ *progressRound, path string) { os.Chmod(path, 0) }},
		{"larger than 1 MiB", func(r *progressRound, path string) {
			text := taskList(4, 9)
			r.write(path, text+strings.Repeat("x", 1<<20-len(text)+1))
		}},
	} {
		if c.name == "no read permission" && os.Geteuid() == 0 {
			t.Log("not run as root: " + c.name)
			continue
		}
		r := round("f")
		c.spoil(r, r.taskPath("app", "A", "f"))
		unknown(c.name, r, r.page())
	}

	// A feature that is not one plain folder name. The document that such a
	// name would reach is there.
	for _, feature := range []string{"g/f", ".."} {
		r := round("f")
		r.add("C", feature)
		r.assign("C", "wf-impl", "implementation")
		r.write(r.at("wt", "app", "C", ".walden", "specs", feature, "tasks.md"), taskList(4, 9))
		if got := itemRows(t, r.page())["C"].more; !slices.Contains(got, "tasks in app: unknown") {
			t.Errorf("feature %q: %q", feature, got)
		}
	}

	// A link in place of the document, and of each folder above it, that leads
	// out of the worktree is not followed.
	const marker = "MARKER-OUTSIDE"
	parts := []string{".walden", "specs", "f", "tasks.md"}
	for i := range parts {
		r := round("f")
		outside := r.at("outside")
		r.write(filepath.Join(append([]string{outside}, parts...)...), "- [x] 1. "+marker+"\n")
		inside := r.at(append([]string{"wt", "app", "A"}, parts[:i+1]...)...)
		if err := os.RemoveAll(inside); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(append([]string{outside}, parts[:i+1]...)...), inside); err != nil {
			t.Fatal(err)
		}
		page := r.page()
		if strings.Contains(page, marker) {
			t.Errorf("a link in place of %s was followed", parts[i])
		}
		unknown("a link in place of "+parts[i], r, page)
	}

	// A pipe in place of the document, with a document in it, which the test
	// holds open so that the reading would wait for more.
	r := round("f")
	path := r.taskPath("app", "A", "f")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Fatal(err)
	}
	pipe, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	if _, err := pipe.WriteString(taskList(4, 9)); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		data *status.Data
		err  error
	}
	read := make(chan outcome, 1)
	go func() {
		data, err := r.read(true)
		read <- outcome{data, err}
	}()
	var got outcome
	select {
	case got = <-read:
	case <-time.After(10 * time.Second): // clock-bound
		t.Error("the reading waits on a pipe")
		pipe.Close()
		got = <-read
	}
	pipe.Close()
	if got.err != nil {
		t.Fatal(got.err)
	}
	page := renderPanel(0, Entry{Folder: r.dir, Data: got.data}, "")
	if strings.Contains(page, "4 of 9") {
		t.Error("the pipe was read")
	}
	if !strings.Contains(page, "tasks in app: unknown") {
		t.Error("the pipe is not unknown")
	}
}

// The rest of the helpers and the tests of who acts and what is in the way.

// openRows is the rows of the table of open steps: the step, then the holder.
func openRows(page string) [][2]string {
	var out [][2]string
	for _, m := range openRow.FindAllStringSubmatch(progressSection(page), -1) {
		out = append(out, [2]string{words(m[1]), words(m[2])})
	}
	return out
}

var (
	openRow = regexp.MustCompile(`(?s)<tr><td data-label="Step">(.*?)</td><td data-label="Holder">(.*?)</td>` +
		`<td data-label="Elapsed">(.*?)</td><td data-label="(.*?)">(.*?)</td></tr>`)
	agentSaid = regexp.MustCompile(`(?s)<li class="[^"]*"><b>(.*?)</b> <span>.*?</span> <span class="st">(.*?)</span></li>`)
)

func wantOpen(t *testing.T, page string, want ...[2]string) {
	t.Helper()
	if got := openRows(page); !slices.Equal(got, want) {
		t.Errorf("open steps:\n%q\nwant:\n%q", got, want)
	}
}

// moverLines is the lines of an item that say who can move it on, or why
// nobody is named.
func moverLines(t *testing.T, page, item string) []string {
	t.Helper()
	row := itemRows(t, page)[item]
	if row == nil {
		t.Fatalf("no row of %s", item)
	}
	var out []string
	for _, line := range row.more {
		if strings.HasPrefix(line, "can move it on: ") || strings.HasPrefix(line, "nobody is named: ") {
			out = append(out, line)
		}
	}
	return out
}

// change edits the record that Core has for the agent.
func (r *progressRound) change(name string, edit func(*herdr.Terminal)) {
	r.t.Helper()
	record, ok := r.team.Records[name]
	if !ok {
		r.t.Fatalf("no agent %s", name)
	}
	record.Labels = maps.Clone(record.Labels)
	edit(&record)
	r.team.Core.Set(record)
}

// noCore makes Core answer for another one, so that the reading has no state.
func (r *progressRound) noCore() { r.team.Core = herdrtest.NewCore("two") }

func TestProgressR2AC1(t *testing.T) {
	for _, c := range []struct {
		name string
		ask  func(*progressRound)
		want string
	}{
		{"both", func(r *progressRound) {
			r.ask(40, "a", "operator", true, "Which one?")
			r.ask(76, "", "assistant", true, "And this?")
		}, "for the operator: 40; for the assistant: 76"},
		{"the operator alone", func(r *progressRound) {
			r.ask(40, "a", "operator", true, "Which one?")
		}, "for the operator: 40"},
		{"the assistant alone", func(r *progressRound) {
			r.ask(76, "", "assistant", true, "And this?")
		}, "the operator has nothing to answer; for the assistant: 76 (the title and the lamp count these too)"},
		{"none", func(r *progressRound) {
			r.ask(3, "a", "operator", false, "No need to wait?")
		}, "nobody has a blocking question to answer"},
	} {
		t.Run(c.name, func(t *testing.T) {
			build := func() *progressRound {
				r := newProgressRound(t)
				r.add("a", "")
				c.ask(r)
				return r
			}
			one, two := build(), build()
			for _, rounds := range [][]*progressRound{{one}, {one, two}} {
				with, without := pageOf(t, true, rounds...), pageOf(t, false, rounds...)
				wantFact(t, with, "To answer", c.want)
				// The title, the lamp, the counts and the section of the
				// questions are what they are without Progress.
				for _, part := range []*regexp.Regexp{pageTitle, pagePlate, pageCounts, pageQuestions} {
					got, want := part.FindAllString(with, -1), part.FindAllString(without, -1)
					if len(want) == 0 || !slices.Equal(got, want) {
						t.Errorf("%s:\n%q\nwithout Progress:\n%q", part, got, want)
					}
				}
			}
		})
	}
}

var (
	pageTitle     = regexp.MustCompile(`(?s)<title>.*?</title>`)
	pagePlate     = regexp.MustCompile(`(?s)<header class="plate">.*?</header>`)
	pageCounts    = regexp.MustCompile(`(?s)<ul class="counts">.*?</ul>`)
	pageQuestions = regexp.MustCompile(`(?s)<h3>Waiting on you</h3>.*?</section>`)
)

func TestProgressR2AC2(t *testing.T) {
	foreign := herdr.Terminal{Name: "wf-spec", Address: "t9", State: "live", Status: "working", PID: 7, CreatedMS: 1}
	ended := func(x *herdr.Terminal) { x.State, x.Status, x.FinishedMS = "finished", "", 500 }
	say := func(word string) func(*progressRound) {
		return func(r *progressRound) { r.report("wf-spec", word) }
	}
	change := func(edit func(*herdr.Terminal)) func(*progressRound) {
		return func(r *progressRound) {
			r.report("wf-spec", "working")
			r.change("wf-spec", edit)
		}
	}
	for _, c := range []struct {
		name    string
		core    func(*progressRound)
		holding string
		said    string // the first word of the Agents section, or all of it
		refused bool
	}{
		{"working", say("working"), "working", "working", false},
		{"free", say("idle"), "free", "idle (free)", false},
		{"done", say("done"), "free", "done (free)", false},
		{"blocked", say("blocked"), "blocked", "blocked", false},
		{"error", say("error"), "error", "error", false},
		{"unknown", say("unknown"), "unknown", "unknown", false},
		{"kept", change(func(x *herdr.Terminal) { x.Keep = true }),
			"?: keep is set on its terminal", "?: keep is set", true},
		{"lost", change(func(x *herdr.Terminal) { x.Reason = "signaled" }),
			"not running: its program was lost", "not running: the program of wf-spec", true},
		{"replaced", change(func(x *herdr.Terminal) { x.PID = 999 }),
			"not running: the program in its terminal is not the one that was registered",
			"not running: the program in the terminal", true},
		{"unverified", change(func(x *herdr.Terminal) { x.PID = 0 }),
			"?: its terminal could not be verified", "?: the terminal", true},
		{"ended and kept", change(func(x *herdr.Terminal) { ended(x); x.Keep = true }),
			"not running: its program has ended and the record is kept",
			"not running: the program of wf-spec has ended", true},
		{"name taken", func(r *progressRound) {
			r.change("wf-spec", ended)
			r.team.Core.Set(foreign)
		}, "not running: another agent has its name", "not running: another agent has its name", true},
		{"ended", func(r *progressRound) { r.change("wf-spec", ended) }, "not running", "not running", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newProgressRound(t)
			r.add("a", "")
			r.assign("a", "wf-spec", "design")
			c.core(r)
			page := r.page()
			wantOpen(t, page, [2]string{"a: design, open", "wf-spec, " + c.holding})
			said := ""
			for _, m := range agentSaid.FindAllStringSubmatch(page, -1) {
				if words(m[1]) == "wf-spec" {
					said = words(m[2])
				}
			}
			if !strings.HasPrefix(said, c.said) {
				t.Errorf("the Agents section says %q", said)
			}
			section := words(progressSection(page))
			if c.refused {
				if _, cell, _ := strings.Cut(openRows(page)[0][1], ", "); strings.Contains(cell, "working") {
					t.Errorf("a refused holder is working: %q", cell)
				}
				if strings.Contains(facts(page)["Working now"], "wf-spec") {
					t.Errorf("a refused holder works: %q", facts(page)["Working now"])
				}
			}
			for _, address := range []string{r.address("wf-spec"), "t9"} {
				if regexp.MustCompile(`\b` + address + `\b`).MatchString(section) {
					t.Errorf("Progress has the address %s: %s", address, section)
				}
			}
		})
	}
	t.Run("Core not reachable", func(t *testing.T) {
		r := newProgressRound(t)
		r.add("a", "")
		r.assign("a", "wf-spec", "design")
		r.report("wf-spec", "working")
		r.noCore()
		wantOpen(t, r.page(), [2]string{"a: design, open", "wf-spec, unknown"})
	})
}

func TestProgressR2AC3(t *testing.T) {
	r := newProgressRound(t)
	r.add("A", "")
	r.add("B", "")
	r.assign("A", "wf-impl", "implementation")
	r.block("A", "implementation", "no tool")
	r.assign("B", "wf-impl", "design")
	r.assign("", "wf-tester", "verify")
	r.report("wf-impl", "working")
	r.report("wf-tester", "working")
	r.report("wf-spec", "working")
	page := r.page()
	wantFact(t, page, "Working now",
		"wf-spec: no open step; wf-impl: A implementation (blocked), B design; wf-tester: round step verify")
	if strings.Contains(facts(page)["Working now"], "wf-rev") {
		t.Error("a free holder is there")
	}

	r = newProgressRound(t)
	wantFact(t, r.page(), "Working now", "nobody is working")
	r.report("wf-impl", "unknown")
	wantFact(t, r.page(), "Working now", "the state of 1 agent is unknown")
	r.report("wf-rev", "unknown")
	wantFact(t, r.page(), "Working now", "the state of 2 agents is unknown")
	r.report("wf-spec", "working")
	wantFact(t, r.page(), "Working now", "wf-spec: no open step; the state of 2 agents is unknown")

	// A kept worker that Core reports working is one whose state is not known.
	r = newProgressRound(t)
	r.report("wf-impl", "working")
	r.change("wf-impl", func(x *herdr.Terminal) { x.Keep = true })
	wantFact(t, r.page(), "Working now", "the state of 1 agent is unknown")

	r.noCore()
	got := facts(r.page())["Working now"]
	if got != "who works is unknown: Core cannot be reached" || strings.Contains(got, "nobody") {
		t.Errorf("without Core: %q", got)
	}
}

// lock writes the files of a held lock of the round. A file whose content is
// empty is left out.
func (r *progressRound) lock(name string, files map[string]string) {
	r.t.Helper()
	dir := filepath.Join(r.locks, name+".lock")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		r.t.Fatal(err)
	}
	for file, content := range files {
		if content != "" {
			r.write(filepath.Join(dir, file), content)
		}
	}
}

// held is the files of a lock of this round, taken minutes before the reading.
func (r *progressRound) held(pid, group, minutes int, worktree string) map[string]string {
	at := r.now.Add(-time.Duration(minutes) * time.Minute).UTC().Format("2006-01-02T15:04:05Z") // clock-bound
	files := map[string]string{
		"owner": fmt.Sprintf("%d %s %s make test\n", pid, at, worktree),
		"root":  r.dir + "\n",
		"head":  worktree + "\n0123456789\n",
	}
	if group != 0 {
		files["group"] = fmt.Sprintf("%d\n", group)
	}
	return files
}

func TestProgressR2AC4(t *testing.T) {
	// The group of this test is written into a lock. A group of 1 would mean
	// every process, so the test does not go on with it.
	group := syscall.Getpgrp()
	if group <= 1 {
		t.Fatalf("the process group of the test is %d", group)
	}
	// nowhere is a number that no system gives to a process or a group.
	const nowhere = 2147483647
	pid := os.Getpid()
	r := newProgressRound(t)
	r.add("a", "")
	worktree := r.at("wt", "app", "a")
	outside := t.TempDir()
	for _, folder := range []string{worktree, outside} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	wantFact(t, r.page(), "Background", "none")

	background := func() string {
		t.Helper()
		page := r.page()
		wantFact(t, page, "Working now", "nobody is working")
		got := facts(page)["Background"]
		for _, word := range []string{"ended", "finished", "advanc", "progress", strconv.Itoa(nowhere)} {
			if strings.Contains(got, word) {
				t.Errorf("Background says %q: %q", word, got)
			}
		}
		return got
	}
	want := func(words string) {
		t.Helper()
		if got := background(); got != words {
			t.Errorf("Background:\n%q\nwant:\n%q", got, words)
		}
	}
	const (
		there   = "the process that holds the lock is there"
		grouped = "the process that holds the lock is gone, and something that the command started still runs"
		unknown = "whether the command still runs is unknown"
	)

	r.lock("heavy", r.held(pid, group, 44, worktree))
	want("a command holds heavy for 44 min, in the worktree of a: " + there)
	r.lock("heavy", r.held(pid, group, 44, outside))
	want("a command holds heavy for 44 min: " + there)
	r.lock("heavy", r.held(nowhere, group, 90, outside))
	want("a command holds heavy for 1 h 30 min: " + grouped)
	r.lock("heavy", r.held(nowhere, nowhere, 44, outside))
	want("a command holds heavy for 44 min: " + unknown)
	if err := os.Remove(filepath.Join(r.locks, "heavy.lock", "group")); err != nil {
		t.Fatal(err)
	}
	want("a command holds heavy for 44 min: " + unknown)

	noTime := r.held(pid, 0, 0, outside)
	noTime["owner"] = fmt.Sprintf("%d lately %s make test\n", pid, outside)
	r.lock("heavy", noTime)
	want("a command holds heavy for an unknown time: " + there)

	// Locks that are not of this round, or are not held.
	longer := r.held(pid, 0, 5, outside)
	longer["root"] = r.dir + "-two\n"
	r.lock("longer", longer)
	rootless := r.held(pid, 0, 5, outside)
	rootless["root"] = ""
	r.lock("rootless", rootless)
	r.lock("spoiled", r.held(pid, 0, 5, outside))
	r.write(filepath.Join(r.locks, "spoiled.dirty"), "left by a command\n")
	want("a command holds heavy for an unknown time: " + there)

	// A link to the folder is the folder.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(r.dir, link); err != nil {
		t.Fatal(err)
	}
	linked := r.held(pid, 0, 7, outside)
	linked["root"] = link + "\n"
	r.lock("second", linked)
	want("a command holds heavy for an unknown time: " + there + "; a command holds second for 7 min: " + there)
}

func TestProgressR2AC5(t *testing.T) {
	step := func(to, step string) func(*progressRound) {
		return func(r *progressRound) { r.assign("A", to, step) }
	}
	asked := func(audience string, before func(*progressRound)) func(*progressRound) {
		return func(r *progressRound) {
			if before != nil {
				before(r)
			}
			r.ask(40, "A", audience, true, "SECRET-QUESTION?")
		}
	}
	noOpen := func(r *progressRound) { r.step("A", "design", 5) }
	stopped := func(r *progressRound) {
		r.assign("A", "wf-impl", "implementation")
		r.block("A", "implementation", "SECRET-REASON")
		r.add("B", "")
		r.assign("B", "wf-impl", "design")
		r.report("wf-impl", "working")
	}
	free := step("wf-spec", "design")
	working := func(r *progressRound) {
		r.assign("A", "wf-spec", "design")
		r.report("wf-spec", "working")
	}
	requested := func(r *progressRound) {
		r.step("A", "implementation", 5)
		r.request("A", "app")
	}
	for _, c := range []struct {
		name  string
		setup func(*progressRound)
		want  string // empty: nobody is named and nothing is said
	}{
		{"blocked, its holder elsewhere", stopped, "can move it on: orchestrator"},
		{"next step not given", noOpen, "can move it on: orchestrator"},
		{"merge requested", requested, "can move it on: assistant"},
		{"open step, free holder", free, "can move it on: wf-spec (free)"},
		{"open step, working holder", working, ""},
		{"not started", func(*progressRound) {}, ""},
		{"queued, question to the operator", asked("operator", nil), "can move it on: operator"},
		{"queued, question to the assistant", asked("assistant", nil), "can move it on: assistant"},
		{"no open step, question", asked("operator", noOpen), "can move it on: operator"},
		{"blocked, question", asked("assistant", stopped), "can move it on: assistant"},
		{"working holder, question", asked("operator", working), "can move it on: operator, wf-spec (working)"},
		{"free holder, question", asked("operator", free), "can move it on: operator, wf-spec (free)"},
		{"merge requested, question", asked("operator", requested), "can move it on: assistant, operator"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newProgressRound(t)
			r.add("A", "")
			c.setup(r)
			page := r.page()
			var want []string
			if c.want != "" {
				want = []string{c.want}
			}
			if got := moverLines(t, page, "A"); !slices.Equal(got, want) {
				t.Errorf("movers %q, want %q", got, want)
			}
			row := itemRows(t, page)["A"]
			if added := strings.Join(row.more, " ") + progressSection(page); strings.Contains(added, "SECRET") {
				t.Errorf("the added rows repeat a text: %s", added)
			}
		})
	}

	// An item that is not left names nobody.
	r := newProgressRound(t)
	r.add("A", "")
	r.step("A", "implementation", 5)
	r.merge("A", "app")
	if got := moverLines(t, r.page(), "A"); got != nil {
		t.Errorf("integrated: %q", got)
	}

	// At rest nobody is named.
	for _, rest := range []struct {
		name, want string
		stop       func(*progressRound)
	}{
		{"held", "nobody is named: the round is paused", func(r *progressRound) {
			r.put("assistant", "round.hold", "", nil, "SECRET-PAUSE")
		}},
		{"closed", "nobody is named: the round is closed", func(r *progressRound) {
			r.write(r.at("state", "closed"), "closed\n")
		}},
	} {
		t.Run(rest.name, func(t *testing.T) {
			r := newProgressRound(t)
			r.add("A", "")
			r.assign("A", "wf-impl", "implementation")
			r.block("A", "implementation", "SECRET-REASON")
			rest.stop(r)
			page := r.page()
			if got := moverLines(t, page, "A"); !slices.Equal(got, []string{rest.want}) {
				t.Errorf("movers %q", got)
			}
			if strings.Contains(progressSection(page), "SECRET") {
				t.Error("Progress repeats a reason")
			}
		})
	}
}

func TestProgressR2AC6(t *testing.T) {
	r := newProgressRound(t)
	if err := os.Remove(r.locks); err != nil {
		t.Fatal(err)
	}
	wantFact(t, r.page(), "Background", "none")

	const unknown = "unknown: the lock folder cannot be listed"
	r.write(r.locks, "a file\n")
	wantFact(t, r.page(), "Background", unknown)

	if err := os.Remove(r.locks); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(r.locks, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(r.locks, 0o755) })
	if _, err := os.ReadDir(r.locks); err == nil {
		t.Log("the folder without permission can be read (root): not checked")
		return
	}
	wantFact(t, r.page(), "Background", unknown)
}

func TestProgressR3AC7(t *testing.T) {
	const nothing = "nothing is known to hold it up"
	hold := func(r *progressRound) {
		r.put("assistant", "round.hold", "", nil, "night")
	}
	// integrated makes an item that has nothing left to do.
	integrated := func(r *progressRound, id string) {
		r.add(id, "")
		r.step(id, "implementation", 5)
		r.merge(id, "app")
	}
	for _, c := range []struct {
		name  string
		setup func(*progressRound)
		want  string
	}{
		{"nothing", func(r *progressRound) {
			r.add("a", "")
			r.assign("a", "wf-impl", "design")
		}, nothing},
		{"a question of the operator", func(r *progressRound) {
			r.add("a", "")
			r.assign("a", "wf-impl", "design")
			r.ask(40, "a", "operator", true, "Which?")
		}, "question 40 for the operator is open (a)"},
		{"a question of the round", func(r *progressRound) {
			r.ask(40, "", "assistant", true, "Which?")
		}, "question 40 for the assistant is open"},
		{"a blocked step", func(r *progressRound) {
			r.add("a", "")
			r.assign("a", "wf-impl", "implementation")
			r.block("a", "implementation", "SECRET")
		}, "implementation of a is blocked; the orchestrator can move it on"},
		{"a paused step", func(r *progressRound) {
			r.add("a", "")
			r.assign("a", "wf-impl", "design")
			r.put("wf-impl", "step.paused", "a", map[string]any{"step": "design", "commits": map[string]string{"app": progressCommit}}, "")
		}, "design of a is paused; the orchestrator can move it on"},
		{"an item not started", func(r *progressRound) {
			r.add("a", "")
		}, "a has not started"},
		{"several, a step that stopped before the question", func(r *progressRound) {
			r.add("waits", "")
			r.add("stops", "")
			r.add("asks", "")
			r.assign("stops", "wf-impl", "implementation")
			r.block("stops", "implementation", "SECRET")
			r.ask(40, "asks", "operator", true, "Which?")
		}, "question 40 for the operator is open (asks); and 2 more"},
		{"a blocked and a queued item with a question each", func(r *progressRound) {
			r.add("A", "")
			r.add("Q", "")
			r.assign("A", "wf-impl", "implementation")
			r.block("A", "implementation", "SECRET")
			r.ask(40, "A", "operator", true, "Which?")
			r.ask(41, "Q", "operator", true, "And?")
		}, "question 40 for the operator is open (A); and 1 more"},
		{"held", func(r *progressRound) {
			r.add("a", "")
			r.assign("a", "wf-impl", "implementation")
			r.block("a", "implementation", "SECRET")
			hold(r)
		}, "implementation of a is blocked; the round is paused"},
		{"held, nothing", func(r *progressRound) { hold(r) }, nothing + "; the round is paused"},
		{"a blocked test after the last merge", func(r *progressRound) {
			integrated(r, "a")
			r.assign("", "wf-tester", "test")
			r.put("wf-tester", "step.blocked", "", map[string]any{"step": "test", "reason": "SECRET"}, "")
		}, "the round step test is blocked; the assistant can move it on"},
		{"a blocked verify after the last merge", func(r *progressRound) {
			integrated(r, "a")
			r.assign("", "wf-tester", "verify")
			r.put("wf-tester", "step.blocked", "", map[string]any{"step": "verify", "reason": "SECRET"}, "")
		}, "the round step verify is blocked; the orchestrator can move it on"},
		{"a question after the last merge", func(r *progressRound) {
			integrated(r, "a")
			r.ask(40, "", "operator", true, "Which?")
		}, "question 40 for the operator is open"},
		{"the round steps closed", func(r *progressRound) {
			integrated(r, "a")
			for _, step := range []string{"integration", "test", "verify"} {
				r.assign("", "wf-tester", step)
				r.put("wf-tester", "step.done", "", map[string]any{"step": step}, "2 tests failed")
			}
		}, "the three steps of the round are closed; the log does not know whether they passed or have to run again, " +
			"and the delivery is still to come"},
		{"two round steps closed", func(r *progressRound) {
			integrated(r, "a")
			for _, step := range []string{"integration", "test"} {
				r.assign("", "wf-tester", step)
				r.put("wf-tester", "step.done", "", map[string]any{"step": step}, "")
			}
		}, nothing},
		{"a merge requested only", func(r *progressRound) {
			r.add("a", "")
			r.step("a", "implementation", 5)
			r.request("a", "app")
		}, nothing},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newProgressRound(t)
			c.setup(r)
			page := r.page()
			wantFact(t, page, "In the way", c.want)
			if c.name == "a merge requested only" {
				if got := moverLines(t, page, "a"); !slices.Equal(got, []string{"can move it on: assistant"}) {
					t.Errorf("movers %q", got)
				}
			}
		})
	}

	// Once the round is delivered or closed there is no such row.
	r := newProgressRound(t)
	integrated(r, "a")
	r.deliver()
	if got, there := facts(r.page())["In the way"]; there {
		t.Errorf("delivered: %q", got)
	}
	r = newProgressRound(t)
	r.add("a", "")
	r.write(r.at("state", "closed"), "closed\n")
	if got, there := facts(r.page())["In the way"]; there {
		t.Errorf("closed: %q", got)
	}
}

// The tests of the times, the estimates and the details.

// openTime is the time cells of an open step, and the label of the second.
type openTime struct{ elapsed, label, left string }

// openTimes is the time cells of the table of open steps, by step.
func openTimes(page string) map[string]openTime {
	out := map[string]openTime{}
	for _, m := range openRow.FindAllStringSubmatch(progressSection(page), -1) {
		out[words(m[1])] = openTime{elapsed: words(m[3]), label: words(m[4]), left: words(m[5])}
	}
	return out
}

func (r *progressRound) hold() {
	r.t.Helper()
	r.put("assistant", "round.hold", "", nil, "a pause")
}

func (r *progressRound) resume() {
	r.t.Helper()
	r.put("assistant", "round.resume", "", nil, "")
}

const columnHead = "Time left, if it goes on like the earlier ones"

var notElapsed = regexp.MustCompile(`(?i)\b(work|worked|working|active|cpu)\b`)

func TestProgressR3AC1(t *testing.T) {
	check := func(r *progressRound, after int, step, elapsed string) {
		t.Helper()
		r.now = progressStart.Add(time.Duration(after) * time.Minute) // clock-bound
		page := r.page()
		got := openTimes(page)[step]
		if got.elapsed != elapsed {
			t.Errorf("%s: elapsed %q, want %q", step, got.elapsed, elapsed)
		}
		if cells := got.elapsed + " " + got.left; notElapsed.MatchString(cells) {
			t.Errorf("%s: the time cells say %q", step, cells)
		}
		for _, head := range []string{`<th scope="col">Elapsed</th>`, `<th scope="col">` + columnHead + `</th>`,
			`data-label="Elapsed"`, `data-label="` + columnHead + `"`} {
			if !strings.Contains(progressSection(page), head) {
				t.Errorf("no %s", head)
			}
		}
	}

	r := newProgressRound(t)
	r.add("a", "")
	r.assign("a", "wf-impl", "implementation")
	r.wait(20)
	r.hold()
	r.wait(44)
	r.resume()
	check(r, 90, "a: implementation, open", "1 h 30 min, of which 44 min recorded wait")

	// Blocked at 10:10, given again at 10:25, held from 10:20 to 10:40.
	r = newProgressRound(t)
	r.add("a", "")
	r.assign("a", "wf-impl", "implementation")
	r.wait(10)
	r.block("a", "implementation", "no tool")
	r.wait(10)
	r.hold()
	r.wait(5)
	r.assign("a", "wf-impl", "implementation")
	r.wait(15)
	r.resume()
	check(r, 60, "a: implementation, open", "1 h, of which 30 min recorded wait")

	// A step of the round stands with its holder and the state from Core.
	r = newProgressRound(t)
	r.assign("", "wf-tester", "verify")
	r.wait(10)
	r.hold()
	r.wait(5)
	r.resume()
	r.report("wf-tester", "working")
	check(r, 40, "round: verify, open", "40 min, of which 5 min recorded wait")
	wantOpen(t, r.page(), [2]string{"round: verify, open", "wf-tester, working"})

	// Without a wait none is shown.
	r = newProgressRound(t)
	r.add("a", "")
	r.assign("a", "wf-spec", "design")
	check(r, 25, "a: design, open", "25 min")
}

// closedDesigns closes a design of so many net minutes, each on its own item.
func closedDesigns(r *progressRound, prefix string, minutes ...int) {
	r.t.Helper()
	for i, m := range minutes {
		id := fmt.Sprintf("%s%d", prefix, i)
		r.add(id, "")
		r.step(id, "design", m)
	}
}

func TestProgressR3AC2(t *testing.T) {
	left := func(r *progressRound, step, want string) {
		t.Helper()
		got := openTimes(r.page())[step]
		if got.left != want || got.label != columnHead {
			t.Errorf("%s: %q under %q, want %q", step, got.left, got.label, want)
		}
	}
	after := func(r *progressRound, minutes int) {
		r.now = r.clock.Add(time.Duration(minutes) * time.Minute) // clock-bound
	}
	const (
		first  = "about 15 min left, 2 to 40 (estimate from 4)"
		second = "about 18 min left, 8 to 38 (estimate from 3)"
		step   = "open: design, open"
	)

	r := newProgressRound(t)
	closedDesigns(r, "d", 8, 12, 20, 30, 50)
	r.add("open", "")
	r.assign("open", "wf-spec", "design")
	after(r, 10)
	left(r, step, first)
	after(r, 12)
	left(r, step, second)

	// Other steps, a question and the state of the holder change nothing.
	r = newProgressRound(t)
	closedDesigns(r, "d", 8, 12, 20, 30, 50)
	for _, on := range []string{"design", "requirements"} {
		r.add("r-"+on, "")
		r.assign("r-"+on, "wf-rev", "round0", on)
		r.wait(100)
		r.review("r-"+on, 0, on, nil)
	}
	r.add("open", "")
	r.assign("open", "wf-spec", "design")
	r.ask(1, "open", "operator", true, "Which?")
	after(r, 10)
	for _, word := range []string{"idle", "working", "unknown"} {
		r.report("wf-spec", word)
		left(r, step, first)
	}
	r.change("wf-spec", func(x *herdr.Terminal) { x.Reason = "signaled" })
	left(r, step, first)

	// A hold of an hour during the open one changes none of the numbers.
	r = newProgressRound(t)
	closedDesigns(r, "d", 8, 12, 20, 30, 50)
	r.add("open", "")
	r.assign("open", "wf-spec", "design")
	r.wait(5)
	r.hold()
	r.wait(60)
	r.resume()
	after(r, 5)
	left(r, step, first)
	after(r, 7)
	left(r, step, second)

	// A middle that is not whole is rounded down.
	r = newProgressRound(t)
	closedDesigns(r, "d", 8, 12, 21, 30, 50)
	r.add("open", "")
	r.assign("open", "wf-spec", "design")
	after(r, 10)
	left(r, step, first)

	// A round0 is compared with those that read the same, and only those.
	r = newProgressRound(t)
	n := 0
	round0 := func(on string, minutes int) {
		n++
		id := fmt.Sprintf("r%d", n)
		r.add(id, "")
		r.assign(id, "wf-rev", "round0", on)
		r.wait(minutes)
		r.review(id, 0, on, nil)
	}
	for _, m := range []int{30, 40, 50} {
		round0("design", m)
		round0("requirements", 200)
	}
	r.add("open", "")
	r.assign("open", "wf-rev", "round0", "design")
	after(r, 10)
	left(r, "open: round0 of design, open", "about 30 min left, 20 to 40 (estimate from 3)")

	// An integration has the earlier integrations, and no other step.
	r = newProgressRound(t)
	for _, m := range []int{70, 90, 190} {
		r.assign("", "wf-orch", "integration")
		r.wait(m)
		r.done("", "integration")
		r.assign("", "wf-tester", "test")
		r.wait(500)
		r.done("", "test")
	}
	r.assign("", "wf-orch", "integration")
	after(r, 10)
	left(r, "round: integration, open", "about 1 h 20 min left, 1 h to 3 h (estimate from 3)")
}

func TestProgressR3AC3(t *testing.T) {
	var numberLeft = regexp.MustCompile(`about|\bmin left\b|estimate from`)
	for _, c := range []struct {
		name  string
		setup func(*progressRound)
		net   int // minutes of the open design at the reading
		want  string
	}{
		{"closed twice", func(r *progressRound) { closedDesigns(r, "d", 20, 30) }, 10,
			"no estimate: too few earlier ones, 2 closed"},
		{"longer than all", func(r *progressRound) {
			closedDesigns(r, "d", 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12)
		}, 40, "no estimate: it has taken longer than all of 12 earlier ones"},
		{"two of 12 still longer", func(r *progressRound) {
			closedDesigns(r, "d", 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 60, 70)
		}, 40, "no estimate: only 2 of 12 earlier ones took longer than this"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newProgressRound(t)
			c.setup(r)
			r.add("open", "")
			r.assign("open", "wf-spec", "design")
			r.now = r.clock.Add(time.Duration(c.net) * time.Minute) // clock-bound
			got := openTimes(r.page())["open: design, open"].left
			if got != c.want || numberLeft.MatchString(got) {
				t.Errorf("%q, want %q", got, c.want)
			}
		})
	}

	// Every way of being held up is named, also where there would be a number.
	for _, c := range []struct {
		name, step, want string
		stop             func(*progressRound)
	}{
		{"blocked", "open: design, blocked", "no estimate: the step is blocked",
			func(r *progressRound) { r.block("open", "design", "no tool") }},
		{"paused", "open: design, paused", "no estimate: the step is paused",
			func(r *progressRound) { r.put("wf-spec", "step.paused", "open", map[string]any{"step": "design"}, "") }},
		{"held", "open: design, open", "no estimate: the round is paused", (*progressRound).hold},
		{"closed", "open: design, open", "no estimate: the round is closed",
			func(r *progressRound) { r.write(r.at("state", "closed"), "closed\n") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newProgressRound(t)
			closedDesigns(r, "d", 30, 40, 50)
			r.add("open", "")
			r.assign("open", "wf-spec", "design")
			r.wait(5)
			c.stop(r)
			r.now = r.clock
			got := openTimes(r.page())[c.step]
			if got.left != c.want || numberLeft.MatchString(got.left) {
				t.Errorf("%q, want %q", got.left, c.want)
			}
		})
	}
}

// detailsOf is the lines of each detail of the page whose id is of Progress or
// of an item, with its summary first, by id. The ids come in the order of the
// page.
func detailsOf(t *testing.T, page string) (map[string][]string, []string) {
	t.Helper()
	out := map[string][]string{}
	var order []string
	for _, m := range detailBlock.FindAllStringSubmatch(page, -1) {
		id, body := m[1], m[2]
		if !strings.HasSuffix(id, "-steps") && !strings.Contains(id, "-item-") {
			continue
		}
		if _, twice := out[id]; twice {
			t.Errorf("the id %s is there twice", id)
		}
		summary, rest, _ := strings.Cut(body, `</summary>`)
		lines := []string{words(summary)}
		for _, l := range moreLine.FindAllStringSubmatch(rest, -1) {
			lines = append(lines, words(l[1]))
		}
		out[id], order = lines, append(order, id)
	}
	return out, order
}

var detailBlock = regexp.MustCompile(`(?s)<details id="([^"]*)"[^>]*><summary[^>]*>(.*?)</details>`)

// scriptOfToday is the hash of the script of the page before Progress.
const scriptOfToday = "16add0c5dc1c3ba789fcb6a69b122403d413acf4cdfd0a9dd37d7718d9bb7696"

func TestProgressR3AC6(t *testing.T) {
	r := newProgressRound(t)
	r.add("a", "feat")
	r.add("b", "")
	r.add("new", "")
	r.write(r.taskPath("app", "a", "feat"), taskList(1, 2))
	// Two round0 on design of 20 and 25 minutes, the second with 5 of hold.
	r.assign("a", "wf-rev", "round0", "design")
	r.wait(20)
	r.review("a", 0, "design", nil)
	r.assign("a", "wf-rev", "round0", "design")
	r.wait(10)
	r.hold()
	r.wait(5)
	r.resume()
	r.wait(10)
	r.review("a", 0, "design", nil)
	r.assign("a", "wf-impl", "implementation")
	r.wait(3)
	r.step("b", "design", 7)

	want := []string{"details of a",
		"round0 of design: 2 times, 45 min, of which 5 min of recorded wait",
		"implementation: 1 time, 10 min so far, one still open",
		"last result: round0 closed 10 min ago",
		"task in app: 1. Task 1 (checked)",
		"task in app: 2. Task 2 (not checked)"}
	r.now = r.clock
	first := r.page()
	found, order := detailsOf(t, first)
	got := found["f0-item-0"]
	if !slices.Equal(got, want) {
		t.Errorf("the detail of a:\n%q\nwant:\n%q", got, want)
	}
	if b := found["f0-item-1"]; len(b) < 2 || b[0] != "details of b" || b[1] != "design: 1 time, 7 min" {
		t.Errorf("the detail of b: %q", found["f0-item-1"])
	}
	if !slices.Equal(order, []string{"f0-item-0", "f0-item-1"}) {
		t.Errorf("details %q: an item without an activity has none, nor has a round without a step", order)
	}

	// The round steps, never summed together.
	r.assign("", "wf-orch", "integration")
	r.wait(30)
	r.done("", "integration")
	r.assign("", "wf-rev", "integration")
	r.wait(10)
	r.hold()
	r.wait(10)
	r.resume()
	r.wait(20)
	r.review("", 1, "code", nil)
	r.assign("", "wf-tester", "test")
	r.wait(90)
	r.done("", "test")
	found, _ = detailsOf(t, r.page())
	if steps := found["f0-steps"]; len(steps) != 3 {
		t.Errorf("a step never given has a line: %q", steps)
	}
	r.assign("", "wf-tester", "verify")
	r.wait(20)
	r.now = r.clock
	second := r.page()
	found, _ = detailsOf(t, second)
	wantSteps := []string{"details of the round steps",
		"integration: 2 times, 1 h 10 min, of which 10 min of recorded wait",
		"test: 1 time, 1 h 30 min",
		"verify: 1 time, 20 min so far, one still open"}
	if !slices.Equal(found["f0-steps"], wantSteps) {
		t.Errorf("the round steps:\n%q\nwant:\n%q", found["f0-steps"], wantSteps)
	}

	// Every detail is closed as the page is sent.
	if strings.Contains(first, "<details open") || regexp.MustCompile(`<details[^>]*\sopen[\s>=]`).MatchString(second) {
		t.Error("a detail is open in the page")
	}

	// One more item, and another item that changed its step: the rows stand in
	// another order and each id stays with its item.
	_, before := detailsOf(t, second)
	r.add("later", "")
	r.step("later", "design", 2)
	r.assign("b", "wf-rev", "review", "code")
	r.report("wf-rev", "working")
	r.now = r.clock
	third := r.page()
	found, after := detailsOf(t, third)
	for id, item := range map[string]string{"f0-item-0": "a", "f0-item-1": "b", "f0-item-3": "later"} {
		if len(found[id]) == 0 || found[id][0] != "details of "+item {
			t.Errorf("%s: %q, want the detail of %s", id, found[id], item)
		}
	}
	items := func(ids []string) []string {
		return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !strings.Contains(id, "-item-") })
	}
	if slices.Equal(items(before), items(after)[:len(items(before))]) {
		t.Fatalf("the rows stand in the same order: %q, %q", before, after)
	}

	// Two rounds on one page share no id.
	other := newProgressRound(t)
	other.add("a", "")
	other.step("a", "design", 4)
	other.assign("", "wf-orch", "integration")
	both, _ := detailsOf(t, pageOf(t, true, r, other))
	if both["f1-item-0"] == nil || both["f1-steps"] == nil || both["f0-item-0"] == nil || both["f0-steps"] == nil {
		t.Errorf("the ids of two rounds: %v", both)
	}

	if sum := sha256.Sum256([]byte(Script)); hex.EncodeToString(sum[:]) != scriptOfToday {
		t.Errorf("the script of the page changed: %x", sum)
	}
}

// The tests of the estimate of the project.

func (r *progressRound) note(text string) {
	r.t.Helper()
	r.put("assistant", "note", "", nil, text)
}

// clockAt sets the clock of the events and of the reading.
func (r *progressRound) clockAt(day, hour, minute int) {
	r.clock = time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC)
	r.now = r.clock
}

func (r *progressRound) readAt(day, hour, minute int) string {
	r.t.Helper()
	r.now = time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC)
	return facts(r.page())["Project"]
}

// timesOf is the times that a text has.
func timesOf(text string) []string { return shownTime.FindAllString(text, -1) }

var (
	shownTime = regexp.MustCompile(`\d{4}-\d{2}-\d{2} \d{2}:\d{2}`)
	countdown = regexp.MustCompile(`\b\d+ (min|h|hours?|minutes?|days?)\b`)
)

func TestProgressR3AC4(t *testing.T) {
	zone := time.FixedZone("page", 2*3600)
	const ranged = "project estimate: 2026-12-26T18:00+01:00 to 2026-12-27T12:00+01:00, " +
		"valid until 2026-12-25T12:00+01:00\nSECRET reasons"
	const what = ". It is an estimate and not a measure. The end of the project is when no item is left and " +
		"the integration, the test and the final verification have passed; the delivery comes after it"
	const estimate = "estimate of the assistant, given 2026-12-24 15:35 and valid until 2026-12-25 13:00: " +
		"the end of the project is between 2026-12-26 19:00 and 2026-12-27 13:00"

	build := func() *progressRound {
		r := newProgressRound(t)
		r.zone = zone
		closedDesigns(r, "d", 8, 12, 20)
		r.add("open", "")
		r.assign("open", "wf-spec", "design")
		r.clockAt(24, 13, 35) // 14:35 in the zone of the note
		return r
	}
	r := build()
	without := openTimes(r.page())["open: design, open"]
	r.note(ranged)
	page := r.page()
	wantFact(t, page, "Project", estimate+what)
	if got := openTimes(page)["open: design, open"]; got != without || got.left == "" {
		t.Errorf("the estimate of the activity: %+v, without the note %+v", got, without)
	}
	if strings.Contains(page[strings.Index(page, `<h3>Progress</h3>`):strings.Index(page, `<h3>Waiting on you</h3>`)], "SECRET") {
		t.Error("Progress has the words of the note")
	}

	// Two readings an hour apart show the same, and nothing counts down.
	first, second := r.readAt(24, 14, 0), r.readAt(24, 15, 0)
	if first != second || first != estimate+what || countdown.MatchString(first) {
		t.Errorf("readings:\n%q\n%q", first, second)
	}

	// Nothing that happens changes its times or ends it.
	r.clockAt(24, 16, 0)
	r.done("open", "design")
	r.add("more", "")
	r.ask(40, "more", "operator", true, "Which?")
	r.hold()
	page = r.page()
	got := facts(page)["Project"]
	if got != estimate+what+". It may depend on an open question. The round is paused" {
		t.Errorf("with a question and a pause:\n%q", got)
	}
	if !strings.HasPrefix(facts(page)["In the way"], "question 40 for the operator is open") {
		t.Errorf("In the way: %q", facts(page)["In the way"])
	}
	r.resume()
	wantFact(t, r.page(), "Project", estimate+what+". It may depend on an open question")
	r.answer(40)
	wantFact(t, r.page(), "Project", estimate+what)

	// A single time gives one end and no range.
	r.note("project estimate: 2026-12-26T18:00+01:00, valid until 2026-12-25T12:00+01:00")
	got = facts(r.page())["Project"]
	if !strings.Contains(got, ": the end of the project is at 2026-12-26 19:00. It is an estimate") ||
		strings.Contains(got, "between") || len(timesOf(got)) != 3 {
		t.Errorf("a single time: %q", got)
	}

	// Late in the round.
	r = newProgressRound(t)
	r.add("a", "")
	r.step("a", "implementation", 5)
	r.merge("a", "app")
	for _, step := range []string{"integration", "test", "verify"} {
		r.assign("", "wf-tester", step)
		r.done("", step)
	}
	r.clockAt(24, 13, 35)
	r.note(ranged)
	before := r.readAt(24, 13, 40)
	r.clockAt(24, 14, 0)
	r.step("a", "fixes", 20)
	r.merge("a", "app")
	if got := r.readAt(24, 14, 30); got != before {
		t.Errorf("after a correction:\n%q\n%q", got, before)
	}
	r.clockAt(24, 15, 0)
	r.note("project estimate: 2026-12-28T18:00Z, valid until 2026-12-27T12:00Z")
	if got := r.readAt(24, 15, 1); !strings.HasPrefix(got, "estimate of the assistant, given 2026-12-24 15:00 ") {
		t.Errorf("a new note late in the round: %q", got)
	}
}

func TestProgressR3AC5(t *testing.T) {
	const cannot = "the total cannot be estimated: "
	const noted = "2026-12-24 10:00"
	const good = "project estimate: 2026-12-26T18:00Z, valid until 2026-12-25T12:00Z"
	check := func(r *progressRound, got, want string) {
		r.t.Helper()
		if got != want {
			r.t.Errorf("Project:\n%q\nwant:\n%q", got, want)
		}
	}
	fresh := func(t *testing.T, notes ...string) *progressRound {
		t.Helper()
		r := newProgressRound(t)
		r.add("a", "")
		for _, text := range notes {
			r.note(text)
		}
		return r
	}

	r := fresh(t)
	check(r, r.readAt(24, 22, 0), cannot+"there is no estimate note")

	// The time of the note is there, also when it is the first one.
	r = fresh(t, "project estimate: none")
	check(r, r.readAt(24, 22, 0), cannot+"the last estimate note, of "+noted+", gives none")
	r = fresh(t, good, "project estimate: none")
	check(r, r.readAt(24, 22, 0), cannot+"the last estimate note, of "+noted+", gives none")

	for _, line := range []string{
		"project estimate: tomorrow",
		"project estimate: 2027-02-30T18:00Z, valid until 2026-12-25T12:00Z",
		"project estimate: 2026-12-26T18:00, valid until 2026-12-25T12:00",
		"project estimate: 2026-12-27T12:00Z to 2026-12-26T12:00Z, valid until 2026-12-25T12:00Z",
		"project estimate: 2026-12-26T18:00Z, valid until 2026-12-24T09:00Z",
		"project estimate: 2026-12-26T18:00Z",
	} {
		r = fresh(t, good, line)
		check(r, r.readAt(24, 22, 0), cannot+"the last estimate note, of "+noted+", is not readable")
	}

	const passedEnd = cannot + "the end that the last estimate gave has passed. No longer valid: the assistant wrote at " + noted
	const passedValidity = cannot + "the validity of the last estimate has passed. No longer valid: the assistant wrote at " + noted
	r = fresh(t, "project estimate: 2026-12-24T12:00Z, valid until 2026-12-30T00:00Z")
	check(r, r.readAt(24, 22, 0), passedEnd+", valid until 2026-12-30 00:00, that the end of the project is at 2026-12-24 12:00")
	r = fresh(t, "project estimate: 2026-12-30T12:00Z, valid until 2026-12-24T12:00Z")
	check(r, r.readAt(24, 22, 0), passedValidity+", valid until 2026-12-24 12:00, that the end of the project is at 2026-12-30 12:00")
	r = fresh(t, "project estimate: 2026-12-24T12:00Z, valid until 2026-12-24T11:00Z")
	check(r, r.readAt(24, 22, 0), passedEnd+", valid until 2026-12-24 11:00, that the end of the project is at 2026-12-24 12:00")
	// A range has passed with its later end.
	r = fresh(t, "project estimate: 2026-12-24T12:00Z to 2026-12-30T12:00Z, valid until 2026-12-31T00:00Z")
	if got := r.readAt(24, 22, 0); !strings.HasPrefix(got, "estimate of the assistant") {
		t.Errorf("inside a range: %q", got)
	}

	// Current at 12:00 and no longer a minute later.
	r = fresh(t, "project estimate: 2026-12-30T12:00Z, valid until 2026-12-24T12:00Z")
	for _, second := range []int{0, 30} {
		r.now = time.Date(2026, 12, 24, 12, 0, second, 0, time.UTC)
		if got := facts(r.page())["Project"]; !strings.HasPrefix(got, "estimate of the assistant") {
			t.Errorf("at 12:00:%02d: %q", second, got)
		}
	}
	if got := r.readAt(24, 12, 1); !strings.HasPrefix(got, passedValidity) {
		t.Errorf("at 12:01: %q", got)
	}

	// A validity that passes during a hold has passed, and stays so.
	r = fresh(t, "project estimate: 2026-12-30T12:00Z, valid until 2026-12-24T12:00Z")
	r.wait(60)
	r.hold()
	if got := r.readAt(24, 13, 0); !strings.HasPrefix(got, passedValidity) {
		t.Errorf("in a hold: %q", got)
	}
	r.clockAt(24, 14, 0)
	r.resume()
	if got := r.readAt(24, 14, 1); !strings.HasPrefix(got, passedValidity) {
		t.Errorf("after the resume: %q", got)
	}

	// A note written during a hold is current, with the pause next to it.
	r = fresh(t)
	r.hold()
	r.note(good)
	if got := r.readAt(24, 11, 0); !strings.HasPrefix(got, "estimate of the assistant") ||
		!strings.HasSuffix(got, ". The round is paused") {
		t.Errorf("written during a hold: %q", got)
	}

	// Nothing is left to estimate.
	for _, notes := range [][]string{nil, {good}} {
		r = fresh(t, notes...)
		r.write(r.at("state", "closed"), "closed\n")
		check(r, r.readAt(24, 22, 0), "the round is closed")
		r = newProgressRound(t)
		r.add("a", "")
		r.step("a", "implementation", 5)
		r.merge("a", "app")
		r.deliver()
		for _, text := range notes {
			r.note(text)
		}
		check(r, r.readAt(24, 22, 0), "the round is delivered")
	}
}
