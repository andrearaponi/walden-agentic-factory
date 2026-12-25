package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

var (
	healthDiv = regexp.MustCompile(`(?s)<div[^>]*>(.*?)</div>`)
	anyTag    = regexp.MustCompile(`<[^>]*>`)
)

// healthSection is the section Health of one panel, or empty.
func healthSection(panel string) string {
	_, rest, found := strings.Cut(panel, `<h3>Health</h3>`)
	if !found {
		return ""
	}
	section, _, _ := strings.Cut(rest, `</section>`)
	return section
}

// pageLines is the lines of a section without its tags.
func pageLines(section string) []string {
	var out []string
	for _, m := range healthDiv.FindAllStringSubmatch(section, -1) {
		out = append(out, html.UnescapeString(anyTag.ReplaceAllString(m[1], "")))
	}
	return out
}

// textLines is the lines of the section Health of the text, without their
// indentation.
func textLines(t *testing.T, data *status.Data) []string {
	t.Helper()
	var out bytes.Buffer
	if err := status.FormatText(&out, &status.Result{Data: data}); err != nil {
		t.Fatal(err)
	}
	var lines []string
	inside := false
	for _, l := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(l, "== ") {
			inside = l == "== Health"
		} else if inside {
			lines = append(lines, strings.TrimLeft(l, " "))
		}
	}
	return lines
}

func TestHealthPage(t *testing.T) {
	data := sampleData("demo")
	data.Health = status.HealthLines(status.HealthFacts{Queued: 1, Active: 2, Ready: 1,
		RoundOpen: []status.HealthStep{{Step: "verify", Holder: "demo-tester", State: "blocked",
			Age: status.HealthAge{Minutes: 55}}},
		RoundClosed: &status.HealthClosed{Step: "integration", Age: status.HealthAge{Minutes: 304}},
		Integration: &status.HealthIntegration{},
		Items: []status.HealthItem{
			{ID: "A", Result: &status.HealthResult{Repo: "<app>&co", Age: status.HealthAge{Minutes: 3}},
				Subject: "review on code"},
			{ID: "B", Step: &status.HealthStep{Step: "design", Holder: "demo-spec", State: "open",
				Age: status.HealthAge{Unknown: true}}},
		}})
	render := func(d *status.Data) string {
		return renderPanel(0, Entry{Folder: "/tmp/demo", Data: d}, "")
	}

	panel := render(data)
	items, health, agents := strings.Index(panel, `<h3>Items</h3>`), strings.Index(panel, `<h3>Health</h3>`),
		strings.Index(panel, `<h3>Agents</h3>`)
	if items < 0 || health < items || agents < health {
		t.Fatalf("Items at %d, Health at %d, Agents at %d: the section follows Items", items, health, agents)
	}
	want := []string{
		"items: 1 queued, 2 active (1 ready), 0 delivered, 0 integrated, 0 dropped",
		"waits: none",
		"round step verify 55 min, demo-tester, blocked",
		"round step closed last: integration, 5 h 4 min ago, without a review",
		"integration closed and never reviewed",
		"A: merged in <app>&co 3 min ago; fixes: 0 after round 0, 0 after code review",
		"code not reviewed",
		"review on code: no finding open",
		"B: no result yet; fixes: 0 after round 0, 0 after code review",
		"design time unknown, demo-spec, open; code not reviewed",
	}
	got := pageLines(healthSection(panel))
	if !slices.Equal(got, want) {
		t.Errorf("page:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if text := textLines(t, data); !slices.Equal(got, text) {
		t.Errorf("page and text differ:\n%s\ntext:\n%s", strings.Join(got, "\n"), strings.Join(text, "\n"))
	}
	if section := healthSection(panel); strings.Contains(section, "<app>") {
		t.Errorf("markup of a name is not escaped: %s", section)
	}

	if bare := render(sampleData("demo")); strings.Contains(bare, "Health") {
		t.Errorf("a reading without Health has a section: %s", bare)
	}
}

func TestHealthR4AC2Page(t *testing.T) {
	dir := makeScratchFactory(t, "demo")
	env, err := os.ReadFile(filepath.Join(dir, "factory.env"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(env), `LOCK_DIR="`)
	locks, _, _ := strings.Cut(rest, `"`)
	page := func() string {
		t.Helper()
		opts := status.DefaultOptions()
		opts.Herdr = herdrtest.NewCore("one")
		res, err := status.Read(context.Background(), dir, opts)
		if err != nil {
			t.Fatal(err)
		}
		return renderPanel(0, Entry{Folder: dir, Data: res.Data}, "")
	}
	const none = `<p class="none">None in use.</p>`
	const unknown = `<p class="none">Unknown: the lock folder cannot be listed.</p>`
	if got := page(); !strings.Contains(got, none) || strings.Contains(got, unknown) {
		t.Errorf("an empty lock folder: %s", got)
	}

	if err := os.Remove(locks); err != nil {
		t.Fatal(err)
	}
	if got := page(); !strings.Contains(got, none) || strings.Contains(got, "cannot be listed") {
		t.Errorf("no lock folder: %s", got)
	}

	if err := os.WriteFile(locks, []byte("not a folder\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := page()
	line := html.EscapeString("the lock folder " + locks +
		" cannot be listed (not a directory): the state of the exclusive resources is unknown")
	if strings.Contains(got, none) || !strings.Contains(got, unknown) || !strings.Contains(got, "<li>"+line+"</li>") {
		t.Errorf("a file in place of the lock folder: %s", got)
	}
}

func TestHealthR4AC3(t *testing.T) {
	count := func(herdr bool, states ...string) string {
		data := sampleData("demo")
		data.Herdr = herdr
		for i, s := range states {
			data.Agents = append(data.Agents, status.Agent{Name: fmt.Sprintf("demo-%d", i), Role: "r", Status: s})
		}
		page := renderPanel(0, Entry{Folder: "/tmp/demo", Data: data}, "")
		_, rest, _ := strings.Cut(page, `items open</li><li class="count">`)
		found, _, _ := strings.Cut(rest, `</li></ul>`)
		return found
	}
	for _, c := range []struct {
		herdr  bool
		states []string
		want   string
	}{
		{true, []string{"working", "unknown", "?", "idle"}, "<b>1<small>/4</small></b>agents working, 2 unknown"},
		{true, []string{"working", "idle", "done", "not running"}, "<b>1<small>/4</small></b>agents working"},
		{false, []string{"?", "?", "?", "?"}, "<b>?<small>/4</small></b>agents working"},
	} {
		if got := count(c.herdr, c.states...); got != c.want {
			t.Errorf("herdr %v, %v: %q, want %q", c.herdr, c.states, got, c.want)
		}
	}
}

// writeLog writes a log of a folder, one minute for each event from 09:00, and
// folds it, so that the test uses only events that the board takes.
func writeLog(t *testing.T, dir, round string, events []healthEvent, damaged bool) {
	t.Helper()
	all := append([]healthEvent{{"log.opened", "", map[string]any{"format": 1, "round": round, "version": "0.5.0"}}},
		events...)
	var folded []board.Event
	var out strings.Builder
	for i, e := range all {
		raw, err := json.Marshal(e.data)
		if err != nil {
			t.Fatal(err)
		}
		ev := board.Event{Seq: int64(i + 1), At: fmt.Sprintf("2026-12-07T09:%02d:00.000Z", i), Actor: "demo-orch",
			Type: e.typ, Data: raw}
		if e.item != "" {
			item := e.item
			ev.Item = &item
		}
		folded = append(folded, ev)
		line, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(append(line, '\n'))
	}
	if _, err := board.Fold(folded); err != nil {
		t.Fatalf("the log of %s is not valid: %v", round, err)
	}
	if damaged {
		out.WriteString("{\"seq\":\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

type healthEvent struct {
	typ, item string
	data      map[string]any
}

const markup = "<i>x</i>"

func TestHealthR5AC1(t *testing.T) {
	added := func(id string) healthEvent {
		return healthEvent{"item.added", id, map[string]any{"title": "Item " + id, "kind": "feature", "source": "plan",
			"worktrees": []any{map[string]any{"repo": markup, "path": "wt/x/" + id, "branch": "b", "base": "main"}}}}
	}
	assigned := func(item, step string) healthEvent {
		return healthEvent{"item.assigned", item, map[string]any{"to": "demo-impl", "step": step}}
	}
	done := func(item, step string) healthEvent {
		return healthEvent{"step.done", item, map[string]any{"step": step}}
	}
	reviewed := func(item string, severities ...string) healthEvent {
		findings := []any{}
		counts := map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0}
		for i, s := range severities {
			counts[s]++
			findings = append(findings, map[string]any{"id": fmt.Sprintf("1.%d", i+1), "severity": s,
				"owner": "demo-impl", "place": "a", "title": "t", "detail": "d"})
		}
		return healthEvent{"review.round", item, map[string]any{"round": 1, "on": "code",
			"commits": map[string]string{markup: "1111111"}, "findings": findings, "counts": counts}}
	}
	requested := healthEvent{"merge.requested", "C", map[string]any{"repo": markup, "branch": "b",
		"commit": "1111111", "against": "2222222"}}

	// A wait of each of R3.AC1 to R3.AC4.
	waits := []healthEvent{added("A"), added("B"), added("C"),
		assigned("A", "design"), done("A", "design"),
		assigned("B", "design"), {"step.blocked", "B", map[string]any{"step": "design", "reason": "r"}},
		{"question.asked", "", map[string]any{"number": 1, "audience": "operator", "blocking": true, "question": "q"}},
		assigned("C", "review"), reviewed("C"), requested}
	// The wait of R3.AC8, and an open finding of the integration.
	after := []healthEvent{added("A"), assigned("A", "review"), reviewed("A"),
		{"merge.requested", "A", requested.data},
		{"merge.done", "A", map[string]any{"repo": markup, "commit": "1111111", "tree": strings.Repeat("3", 40),
			"as_predicted": true}},
		assigned("", "integration"), reviewed("", "blocker")}

	logs := []struct {
		round   string
		events  []healthEvent
		damaged bool
		holds   string // a line that shows that the log is the case
	}{
		{"waits", waits, false, "waits on assistant: C, merge in " + markup},
		{"after", after, false, "waits on assistant: what follows integration"},
		{"held", append(slices.Clone(waits), healthEvent{"round.hold", "", map[string]any{}}), false,
			"waits: none shown, the round is paused"},
		{"closed", append(slices.Clone(waits), healthEvent{"round.closed", "", map[string]any{}}), false,
			"waits: none shown, the round is closed"},
		{"damaged", waits, true, "progress, fixes, reviews and waits are unknown"},
		{"empty", nil, false, "items: none in the log"},
	}

	now := func() time.Time { return time.Date(2026, 12, 7, 14, 0, 0, 0, time.UTC) }
	read := func(ctx context.Context, folder string) (*status.Result, error) {
		opts := status.DefaultOptions()
		opts.Now, opts.Zone = now, time.UTC
		opts.Herdr = herdrtest.NewCore("one")
		opts.DiskFree = func(string) (float64, error) { return 40, nil }
		return status.Read(ctx, folder, opts)
	}
	cfg := DefaultConfig()
	cfg.Now, cfg.Zone, cfg.Keep = now, time.UTC, 0
	cfg.Read = func(ctx context.Context, folder string) (*status.Data, error) {
		res, err := read(ctx, folder)
		if err != nil {
			return nil, err
		}
		return res.Data, nil
	}
	for _, l := range logs {
		dir := makeScratchFactory(t, l.round)
		if l.events != nil {
			writeLog(t, dir, l.round, l.events, l.damaged)
		}
		cfg.Folders = append(cfg.Folders, dir)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "127.0.0.1:4780"
	New(cfg).Handler([]string{"127.0.0.1:4780"}).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	page := rec.Body.String()
	panels := strings.Split(page, `<section class="factory `)[1:]
	if len(panels) != len(logs) {
		t.Fatalf("%d panels for %d folders", len(panels), len(logs))
	}
	for i, l := range logs {
		res, err := read(context.Background(), cfg.Folders[i])
		if err != nil {
			t.Fatal(err)
		}
		text := textLines(t, res.Data)
		got := pageLines(healthSection(panels[i]))
		if len(got) == 0 || !slices.Equal(got, text) {
			t.Errorf("%s: page:\n%s\ntext:\n%s", l.round, strings.Join(got, "\n"), strings.Join(text, "\n"))
		}
		if !strings.Contains(strings.Join(got, "\n"), l.holds) {
			t.Errorf("%s: no line %q in\n%s", l.round, l.holds, strings.Join(got, "\n"))
		}
	}
	// The name with markup is on the page as text, and no element comes from it.
	if !strings.Contains(healthSection(panels[0]), "&lt;i&gt;x&lt;/i&gt;") || strings.Contains(page, markup) {
		t.Errorf("markup of a repository name:\n%s", healthSection(panels[0]))
	}

	// The rows, given directly, are on the page digit for digit.
	data := sampleData("demo")
	data.Health = status.HealthLines(status.HealthFacts{WaitsOff: "paused",
		RoundClosed: &status.HealthClosed{Step: "test", Age: status.HealthAge{Minutes: 304}},
		Integration: &status.HealthIntegration{Reviewed: true, Reclosed: true,
			ReviewAge: status.HealthAge{Minutes: 1439},
			Open:      board.Counts{Blocker: 10001, Major: 10002, Minor: 10999, Nit: 12000}},
		Items: []status.HealthItem{{ID: "payments",
			Result:      &status.HealthResult{Step: "design", Age: status.HealthAge{Minutes: 27}},
			Step:        &status.HealthStep{Step: "fixes", Holder: "demo-spec", State: "open", Age: status.HealthAge{Minutes: 4}},
			AfterRound0: 3, BeforeReview: 12, Subject: "round 0 on requirements",
			Open: board.Counts{Blocker: 1234567890, Minor: 9876543210, Nit: 456789}, BeforeFixes: true}}})
	want := []string{
		"items: none in the log",
		"key of fixes: after round 0/after code review/before any review",
		"key of open findings: blocker/major/minor/nit",
		"waits: none shown, the round is paused",
		"round step closed last: test, 5 h 4 min ago; integration reclosed, review 23 h 59 min ago",
		"integration: 10001/10002/10999/12000",
		"payments: design closed 27 min ago; fixes 4 min, demo-spec, open",
		"fixes 3/0/12; code not reviewed; round 0 on requirements",
		"1234567890/0/9876543210/456789 before last fixes",
	}
	rows := pageLines(healthSection(renderPanel(0, Entry{Folder: "/tmp/demo", Data: data}, "")))
	if !slices.Equal(rows, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
}

func TestHealthR5AC2Style(t *testing.T) {
	name, repo := strings.Repeat("abcdefgh", 8), strings.Repeat("àbcdéfgh", 25)
	section := func(state string) string {
		data := sampleData("demo")
		step := status.HealthStep{Step: "design", Holder: name, State: state, Age: status.HealthAge{Minutes: 5}}
		data.Health = status.HealthLines(status.HealthFacts{Active: 1, RoundOpen: []status.HealthStep{{
			Step: "verify", Holder: name, State: state, Age: status.HealthAge{Minutes: 5}}},
			Waits: []status.HealthWait{{Kind: round.MoveMerge, Owner: "assistant", Item: name, Repo: repo}},
			Items: []status.HealthItem{{ID: name, Step: &step,
				Result: &status.HealthResult{Repo: repo, Age: status.HealthAge{Minutes: 5}}}}})
		return healthSection(renderPanel(0, Entry{Folder: "/tmp/demo", Data: data}, ""))
	}

	open := section("open")
	if strings.Count(open, "<b>"+name+"</b>") != 4 || strings.Count(open, "<b>"+repo+"</b>") != 2 {
		t.Errorf("the names are not whole in the HTML:\n%s", open)
	}
	if !strings.Contains(open, `<ul class="res health">`) {
		t.Errorf("the list of the section: %s", open)
	}
	for _, not := range []string{"<details", "title=", "style="} {
		if strings.Contains(open, not) {
			t.Errorf("the section has %q", not)
		}
	}
	// No colour marks a state: the markup differs only in the words.
	for _, state := range []string{"blocked", "paused"} {
		if got := strings.ReplaceAll(section(state), ", "+state, ", open"); got != open {
			t.Errorf("a %s step differs from an open one in more than the word:\n%s\n%s", state, got, open)
		}
	}

	// The rules of the section let long words break, and none hides, cuts or
	// keeps text on one line.
	wraps, rules := false, 0
	for _, m := range regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`).FindAllStringSubmatch(Style, -1) {
		for _, selector := range strings.Split(m[1], ",") {
			selector = strings.TrimSpace(selector)
			if !regexp.MustCompile(`\.(res|health)\b`).MatchString(selector) {
				continue
			}
			rules++
			body := strings.Join(strings.Fields(m[2]), "")
			for _, hides := range []string{"white-space:nowrap", "white-space:pre", "overflow:hidden",
				"text-overflow", "line-clamp", "display:none", "visibility:hidden"} {
				if strings.Contains(body, hides) {
					t.Errorf("the rule %q of the section has %s", selector, hides)
				}
			}
			wraps = wraps || selector == ".res li" && strings.Contains(body, "overflow-wrap:anywhere")
		}
	}
	if rules == 0 || !wraps {
		t.Errorf("%d rules of the section, and a list entry that breaks long words: %v", rules, wraps)
	}
}
