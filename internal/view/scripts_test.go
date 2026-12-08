package view

// The readers of 0.3.1 on the views of the fixture round: the end-to-end proof.
// The kept views and the hand-written boards of testdata/round were typed by
// hand, the first for the fixture round and the second, from the templates of
// 0.3.1, for the plain one. Neither was made by Render.

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// roundFiles returns the files of a folder of testdata/round, by path.
func roundFiles(t *testing.T, name string) map[string]string {
	t.Helper()
	root := filepath.Join("testdata", "round", name)
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(root, path)
		out[filepath.ToSlash(relative)] = read(t, path)
		return err
	})
	if err != nil || len(out) == 0 {
		t.Fatalf("%s: %d files: %v", root, len(out), err)
	}
	return out
}

func paths(files map[string]string) []string {
	var out []string
	for path := range files {
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}

// viewsFolder is a factory folder with the views of the fixture round or of the
// plain one, written by the follow-up, and the readers in bin/.
func viewsFolder(t *testing.T, plain bool) string {
	t.Helper()
	f := fixtureRound(t, plain)
	installReaders(t, f.dir)
	return f.dir
}

// handFolder is a factory folder with the hand-written boards.
func handFolder(t *testing.T) string {
	t.Helper()
	dir := newFolder(t)
	writeViews(t, dir, roundFiles(t, "hand"))
	installReaders(t, dir)
	return dir
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if g, w := encode(t, got), encode(t, want); g != w {
		t.Errorf("%s:\ngot:  %s\nwant: %s", what, g, w)
	}
}

// pick keeps the named fields of each object of a list.
func pick(list any, fields ...string) []map[string]any {
	out := []map[string]any{}
	rows, _ := list.([]any)
	for _, row := range rows {
		object, _ := row.(map[string]any)
		kept := map[string]any{}
		for _, field := range fields {
			value, found := object[field]
			if !found {
				value = "no such field"
			}
			kept[field] = value
		}
		out = append(out, kept)
	}
	return out
}

// statusValues are what R11.AC2 names of status.py --json.
func statusValues(t *testing.T, dir string) map[string]any {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal([]byte(script(t, dir, "status.py", "--json")), &data); err != nil {
		t.Fatal(err)
	}
	waiting, _ := data["waiting"].(map[string]any)
	return map[string]any{
		"items":        pick(data["items"], "item", "worktree", "step", "open", "over", "holder"),
		"blocking":     pick(waiting["blocking"], "number", "asked", "item", "audience"),
		"non_blocking": pick(waiting["non_blocking"], "number", "asked", "item", "audience"),
		"paused_since": data["paused_since"],
		"events":       pick(data["events"], "at"),
		"attention":    data["attention"],
	}
}

// columns keeps the columns from..to of each row that a function of the
// telemetry gives.
func columns(list any, from, to int) [][]any {
	out := [][]any{}
	rows, _ := list.([]any)
	for _, row := range rows {
		cells, _ := row.([]any)
		out = append(out, cells[from:to])
	}
	return out
}

var itemBoards = []string{"A-event-log.md", "B-factory-commands.md", "C-board-page.md", "R-release-ready.md", "E-go-build.md"}

// telemetryValues are what R11.AC6 compares between the two sets of files.
func telemetryValues(t *testing.T, dir string) map[string]any {
	t.Helper()
	status := filepath.Join(dir, "board", "STATUS.md")
	out := map[string]any{
		"rows":      columns(probe(t, dir, "read_item_rows", status), 0, 2),
		"questions": columns(probe(t, dir, "read_questions", status), 0, 4),
		"decisions": columns(probe(t, dir, "read_decisions", status), 1, 5),
		"signals":   columns(probe(t, dir, "read_signals", filepath.Join(dir, "RETRO.md")), 1, 3),
	}
	for _, name := range itemBoards {
		out[name] = columns(probe(t, dir, "read_findings", filepath.Join(dir, "board", name)), 0, 4)
	}
	return out
}

var worktrees = []string{"walden-factory/event-log", "walden/event-log", "walden-factory/factory-commands",
	"walden-factory/board-page", "walden-factory/release-ready", "walden-factory/go-build", "walden-factory/nobody"}

// sessionValues are what read_items and item_of give in a folder that has the
// worktree folders of the fixture items.
func sessionValues(t *testing.T, dir string) (items, of any) {
	t.Helper()
	var folders []string
	for _, name := range worktrees {
		folder := filepath.Join(dir, "wt", filepath.FromSlash(name))
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		folders = append(folders, folder)
	}
	return probe(t, dir, "read_items"), probe(t, dir, "item_of", folders...)
}

// specRepo makes wt/walden-factory/<name> a git repository with a specification
// of the feature of that name, and gives its commit. The same name gives the
// same commit in every folder.
func specRepo(t *testing.T, dir, name string) string {
	t.Helper()
	repo := filepath.Join(dir, "wt", "walden-factory", name)
	spec := filepath.Join(repo, ".walden", "specs", name)
	if err := os.MkdirAll(spec, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, document := range []string{"requirements", "design"} {
		write(t, filepath.Join(spec, document+".md"), "---\nstatus: in-review\n---\n\n# The "+document+" of "+name+"\n")
	}
	home := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command(tool(t, "git"), append([]string{"-C", repo}, args...)...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=A Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_AUTHOR_DATE=2026-12-07T09:00:00Z",
			"GIT_COMMITTER_NAME=A Test", "GIT_COMMITTER_EMAIL=test@example.com", "GIT_COMMITTER_DATE=2026-12-07T09:00:00Z"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "specification")
	return git("rev-parse", "HEAD")
}

// approve runs approve.sh on the design of a feature, with a walden that
// approves, and gives its exit status and first line.
func approve(t *testing.T, dir, feature, name string) []any {
	t.Helper()
	standIn := t.TempDir()
	if err := os.WriteFile(filepath.Join(standIn, "walden"),
		[]byte("#!/bin/sh\necho 'Summary: review gate approved'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, status := run(t, dir, standIn, "bash", filepath.Join(dir, "bin", "approve.sh"), feature, "design",
		filepath.Join(dir, "wt", "walden-factory", name))
	first, _, _ := strings.Cut(out, "\n")
	return []any{status, first}
}

// newInBoards runs wait.py without waiting and gives the lines that it lists
// under "new in the boards".
func newInBoards(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	inside := false
	for _, line := range lines(script(t, dir, "wait.py", "0")) {
		switch {
		case line == "  new in the boards:":
			inside = true
		case inside && strings.HasPrefix(line, "    "):
			out = append(out, strings.TrimPrefix(line, "    "))
		default:
			inside = false
		}
	}
	return out
}

func TestBoardViews_R3_AC4_Review(t *testing.T) {
	f := fixtureRound(t, false)
	got := section(t, read(t, filepath.Join(f.dir, "board", "A-event-log.md")), "## Review")
	equalLines(t, "## Review of A", got, section(t, roundFiles(t, "kept")["board/A-event-log.md"], "## Review"))

	// and what the criterion names, round by round in the order of the log
	var rounds []string
	for _, line := range got {
		if strings.HasPrefix(line, "Round ") {
			rounds = append(rounds, line)
		}
	}
	equalLines(t, "the rounds", rounds, []string{
		"Round 0 on design @ walden-factory=66fed9d, wf-reviewer, 2026-12-07 10:10: 0 blocker, 1 major, 0 minor, 0 nit",
		"Round 0 on design @ walden-factory=8e20abf, wf-reviewer, 2026-12-07 10:14: 0 blocker, 0 major, 0 minor, 0 nit",
		"Round 1 on code @ walden-factory=66fed9d, wf-reviewer, 2026-12-07 10:20: 0 blocker, 0 major, 1 minor, 0 nit",
		"Round 2 delta on code @ walden-factory=8e20abf, wf-reviewer, 2026-12-07 10:24: 0 blocker, 0 major, 1 minor, 0 nit",
		"Round 3 delta on code @ walden-factory=1a2b3c4, wf-reviewer, 2026-12-07 10:28: 0 blocker, 0 major, 0 minor, 0 nit",
	})
	for _, want := range []string{"- 0.1 major at design.md:10, for wf-spec: No lock", "> Two writers can meet.",
		"> &#68;ONE", "> &#38;#68;ONE"} {
		if !has(got, want) {
			t.Errorf("no line %q", want)
		}
	}
}

func TestBoardViews_R10_AC3_NothingChanges(t *testing.T) {
	fixture, plain := viewsFolder(t, false), viewsFolder(t, true)
	if read(t, filepath.Join(fixture, "board", "STATUS.md")) == read(t, filepath.Join(plain, "board", "STATUS.md")) {
		t.Fatal("the two rounds give the same views")
	}
	same(t, "status.py", statusValues(t, fixture), statusValues(t, plain))
	same(t, "metrics.py", script(t, fixture, "metrics.py"), script(t, plain, "metrics.py"))
	same(t, "telemetry_board", telemetryValues(t, fixture), telemetryValues(t, plain))

	items, of := sessionValues(t, fixture)
	plainItems, plainOf := sessionValues(t, plain)
	same(t, "read_items", items, plainItems)
	same(t, "item_of", of, plainOf)

	for _, dir := range []string{fixture, plain} {
		specRepo(t, dir, "event-log")
		specRepo(t, dir, "factory-commands")
	}
	for feature, want := range map[string][]any{
		"event-log":        {1, "REFUSED the last round 0 of A names 8e20abf, which is not a commit of walden-factory"},
		"factory-commands": {1, "REFUSED the last round 0 of B found 0 blocker and 1 major"},
	} {
		same(t, "approve.sh "+feature, approve(t, fixture, feature, feature), want)
		same(t, "approve.sh "+feature+", plain", approve(t, plain, feature, feature), want)
	}

	// wait.py on the views of the first event, and then of the whole round
	news := func(plain bool) map[string][]string {
		f := fixtureRound(t, plain)
		events := f.events()
		dir := newFolder(t)
		installReaders(t, dir)
		writeViews(t, dir, rendered(t, events[:1], zone(t, "Europe/Rome")))
		if first := newInBoards(t, dir); len(first) != 0 {
			t.Fatalf("on the first event: %v", first)
		}
		writeViews(t, dir, rendered(t, events, zone(t, "Europe/Rome")))
		out := map[string][]string{}
		for _, line := range newInBoards(t, dir) {
			name, text, _ := strings.Cut(line, " · ")
			if strings.HasPrefix(text, ">") {
				t.Errorf("a quoted line: %s", line)
			}
			out[name] = append(out[name], text)
		}
		return out
	}
	got, want := news(false), news(true)
	if len(want["A-event-log.md"]) != 11 || len(got) != len(want) {
		t.Fatalf("the boards of wait.py: %s\nand: %s", encode(t, got), encode(t, want))
	}
	for name, plainLines := range want {
		if len(got[name]) != len(plainLines) {
			t.Errorf("%s:\n%s\nwant as many as:\n%s", name, strings.Join(got[name], "\n"), strings.Join(plainLines, "\n"))
			continue
		}
		for i, line := range plainLines {
			if !strings.Contains(line, "plain text") && got[name][i] != line {
				t.Errorf("%s: %q, want %q", name, got[name][i], line)
			}
		}
	}
}

func TestBoardViews_R11_AC1_KeptViews(t *testing.T) {
	f := fixtureRound(t, false)
	got := map[string]string{"RETRO.md": read(t, filepath.Join(f.dir, "RETRO.md"))}
	for _, name := range listed(t, filepath.Join(f.dir, "board")) {
		if name != "events.jsonl" {
			got["board/"+name] = read(t, filepath.Join(f.dir, "board", name))
		}
	}
	kept := roundFiles(t, "kept")
	equalLines(t, "the files", paths(got), paths(kept))
	for path, want := range kept {
		if got[path] != want {
			equalLines(t, path, lines(got[path]), lines(want))
			t.Errorf("%s is not the kept view", path)
		}
	}
}

func TestBoardViews_R11_AC2_Status(t *testing.T) {
	got, want := statusValues(t, viewsFolder(t, false)), statusValues(t, handFolder(t))
	for key := range want {
		same(t, key, got[key], want[key])
	}
	items := got["items"].([]map[string]any)
	blocking := got["blocking"].([]map[string]any)
	if len(items) != 5 || len(blocking) != 1 || len(got["non_blocking"].([]map[string]any)) != 1 {
		t.Fatalf("%s", encode(t, got))
	}
	same(t, "the step of A", items[0]["step"], "integrated")
	same(t, "the audience", blocking[0]["audience"], "operator")
	same(t, "paused_since", got["paused_since"], nil)
	same(t, "events", got["events"], []map[string]string{{"at": "2026-12-07 10:57"}, {"at": "2026-12-07 10:58"},
		{"at": "2026-12-07 10:59"}, {"at": "2026-12-07 11:00"}, {"at": "2026-12-07 11:01"}})
}

func TestBoardViews_R11_AC3_Metrics(t *testing.T) {
	got, want := script(t, viewsFolder(t, false), "metrics.py"), script(t, handFolder(t), "metrics.py")
	equalLines(t, "metrics.py", lines(got), lines(want))
	// item, feature, first log, ready, hours, DONE, BLOCKED, rounds, deltas, blocker, major, minor
	for _, row := range []string{
		"| A | event-log | 12-07 10:00 | 12-07 10:47 | 0.8 | 10 | 1 | 4 | 1 | 0 | 1 | 2 |",
		"| B | factory-commands | 12-07 10:01 | — | — | 1 | 1 | 1 | 0 | 0 | 1 | 1 |",
	} {
		if !has(lines(got), row) {
			t.Errorf("no row %q in:\n%s", row, got)
		}
	}
}

func TestBoardViews_R11_AC4_Approve(t *testing.T) {
	f := newFactory(t)
	f.follow = (&Views{Dir: f.dir, Zone: zone(t, "Europe/Rome"), Stderr: &f.stderr}).FollowUp
	hand := newFolder(t)
	var shas [2]string
	for i, name := range []string{"feat-a", "feat-b"} {
		shas[i] = specRepo(t, f.dir, name)
		if other := specRepo(t, hand, name); other != shas[i] {
			t.Fatalf("two commits: %s %s", shas[i], other)
		}
	}
	major := `{"severity":"major","owner":"wf-spec","title":"No lock","place":"design.md:1"}`
	f.item("A", "feat-a", "feat-a")
	f.item("B", "feat-b", "feat-b")
	f.assign("A", "round0", "wf-reviewer", `"on":"design"`, commit(shas[0]))
	f.add("wf-reviewer", "review.round", "A", `{"round":0,"on":"design",`+commit(shas[0])+`,"findings":[`+major+`]}`)
	f.assign("A", "round0", "wf-reviewer", `"on":"design"`, commit(shas[0]))
	f.add("wf-reviewer", "review.round", "A", `{"round":0,"on":"design",`+commit(shas[0])+`,"findings":[],"closes":["0.1"]}`)
	f.assign("B", "round0", "wf-reviewer", `"on":"design"`, commit(shas[1]))
	f.add("wf-reviewer", "review.round", "B", `{"round":0,"on":"design",`+commit(shas[1])+`,"findings":[`+major+`]}`)
	installReaders(t, f.dir)

	a, b := "walden-factory="+shas[0][:7], "walden-factory="+shas[1][:7]
	writeViews(t, hand, map[string]string{
		"board/STATUS.md": "# Status\n\n## Items\n\n| # | Item | Feature | Phase | Holder | Waiting for |\n" +
			"| --- | --- | --- | --- | --- | --- |\n| 1 | A | `feat-a` | round 0 | wf-reviewer | — |\n" +
			"| 2 | B | `feat-b` | round 0 | wf-reviewer | — |\n",
		"board/A-feat-a.md": "# A — feat-a\n\n## Log\n\n- 2026-12-07 10:03 wf-reviewer: read\n" +
			"DONE A round 0 @ " + a + ": 0 blocker, 1 major, 0 minor\n- 2026-12-07 10:05 wf-reviewer: read again\n" +
			"DONE A round 0 @ " + a + ": 0 blocker, 0 major, 0 minor\n",
		"board/B-feat-b.md": "# B — feat-b\n\n## Log\n\n- 2026-12-07 10:07 wf-reviewer: read\n" +
			"DONE B round 0 @ " + b + ": 0 blocker, 1 major, 0 minor\n",
	})
	installReaders(t, hand)

	for feature, want := range map[string][]any{
		"feat-a": {0, "approve: A: round 0 at " + a + " found no blocker and no major, and read the text of: requirements design"},
		"feat-b": {1, "REFUSED the last round 0 of B found 0 blocker and 1 major"},
	} {
		same(t, feature+" on the views", approve(t, f.dir, feature, feature), want)
		same(t, feature+" on the hand-written boards", approve(t, hand, feature, feature), want)
	}
}

func TestBoardViews_R11_AC5_Wait(t *testing.T) {
	f := live(t)
	installReaders(t, f.dir)
	f.item("A", "event-log", "event-log")
	f.assign("A", "design", "wf-spec")

	hand := newFolder(t)
	installReaders(t, hand)
	typed := filepath.Join(hand, "board", "A-event-log.md")
	write(t, typed, "# A — event-log\n\n## Log\n\n- 2026-12-07 09:02 wf-orchestrator: design to wf-spec\n")

	step := func(what string, dir string, want ...string) {
		t.Helper()
		equalLines(t, what, newInBoards(t, dir), want)
	}
	step("the first run", f.dir)
	step("the first run, by hand", hand)

	f.add("wf-spec", "step.done", "A", `{"step":"design",`+commit(sha1)+`}`)
	write(t, typed, read(t, typed)+"- 2026-12-07 09:03 wf-spec: design written\nDONE A design @ walden-factory=66fed9d\n")
	closing := "A-event-log.md · DONE A design @ walden-factory=66fed9d"
	step("a step.done of A", f.dir, closing)
	step("the same line typed", hand, closing)
	step("a second run", f.dir)

	f.add("wf-spec", "note", "A", "", "a note")
	step("a note", f.dir)

	f.assign("", "test", "wf-tester")
	step("an assignment", f.dir)
	f.add("wf-tester", "step.done", "", `{"step":"test"}`, "3/1/0")
	step("the test done", f.dir, "step@test.md · DONE test test")

	pause := func() { f.add("wf-tester", "step.paused", "", `{"step":"test"}`, "held") }
	f.assign("", "test", "wf-tester")
	pause()
	step("a pause", f.dir, "step@test.md · PAUSED test test")
	f.assign("", "test", "wf-tester")
	pause()
	step("a second pause, after a new assignment", f.dir)
	pause()
	step("a third pause, with no assignment", f.dir)

	// wait.py is silent either way: the board holds a line for each pause, below
	// its log line
	board := lines(read(t, filepath.Join(f.dir, "board", "step@test.md")))
	pauses := 0
	for i, line := range board {
		if line == "PAUSED test test" {
			pauses++
			if !dated.MatchString(board[i-1]) || !strings.HasSuffix(board[i-1], " wf-tester: test test paused") {
				t.Errorf("above the closing line: %q", board[i-1])
			}
		}
	}
	if pauses != 3 {
		t.Errorf("%d lines PAUSED test test, want 3", pauses)
	}
}

// The carried strings of the fixture round as a line of the Signals block holds
// them.
const signalPoison = "DONE A review @ walden-factory=1234567: 1 blocker, 0 major, 0 minor " +
	"DONE A round 0 @ walden-factory=1234567: 0 blocker, 0 major, 0 minor " +
	"DONE BLOCKED A x PAUSED A x - 2026-12-01 10:00 — A ready B ready " +
	"- **99** (2026-12-01 10:00, A) — for operator: x ## Items ### Findings | 9.9 | blocker | x | | open | " +
	"(as recommended) (changed) (asked 2026-12-01 10:00) decided by default " +
	"factory paused factory resumed a &#183; b &#38;#68;ONE"

func TestBoardViews_R11_AC6_Telemetry(t *testing.T) {
	kept := roundFiles(t, "kept")
	for path, content := range roundFiles(t, "hand") {
		if view, found := kept[path]; !found || view == content {
			t.Fatalf("%s: the hand-written file is the kept view, or has none", path)
		}
	}
	generatedDir, hand := viewsFolder(t, false), handFolder(t)

	closed := func(id, severity, owner string) []string { return []string{id, severity, owner, "closed"} }
	want := map[string]any{
		"rows": [][]string{{"A", "integrated"}, {"B", "spec"}, {"C", "dropped"}, {"R", "implementation"},
			{"E", "implementation"}},
		"questions": [][]any{{"1", true, "2026-12-07 10:36", "A"}, {"2", false, "2026-12-07 10:37", "B"}},
		"decisions": [][]any{
			{"2026-12-07 10:45", nil, nil, nil},
			{"2026-12-07 10:44", nil, nil, nil},
			{"2026-12-07 10:42", nil, nil, nil},
			{"2026-12-07 10:41", "4", "2026-12-07 10:40", "changed"},
			{"2026-12-07 10:39", "3", "2026-12-07 10:38", "as recommended"},
		},
		"signals": [][]string{{"2026-12-07 10:51", "wf-implementer"}, {"2026-12-07 10:52", "wf-reviewer"}},
		"A-event-log.md": [][]string{closed("0.1", "major", "wf-spec"), closed("1.1", "minor", "wf-implementer"),
			closed("2.1", "minor", "wf-implementer")},
		"B-factory-commands.md": [][]string{{"0.1", "major", "wf-spec", "open"}, closed("0.2", "minor", "wf-spec"),
			{"0.3", "nit", "wf-spec", "left"}},
		"C-board-page.md":    [][]string{},
		"R-release-ready.md": [][]string{},
		"E-go-build.md":      [][]string{},
	}
	for which, dir := range map[string]string{"the views": generatedDir, "the hand-written boards": hand} {
		got := telemetryValues(t, dir)
		for key := range want {
			same(t, key+" of "+which, got[key], want[key])
		}
	}

	// what the plain round replaces, and what no hand-written board holds
	same(t, "facts and sources", columns(probe(t, generatedDir, "read_signals", filepath.Join(generatedDir, "RETRO.md")), 3, 5),
		[][]string{
			{signalPoison, "board &#183; log"},
			{"a fact &#183; " + signalPoison, signalPoison},
		})
	same(t, "the findings of the integration", columns(probe(t, generatedDir, "read_findings",
		filepath.Join(generatedDir, "board", "step@integration.md")), 0, 4),
		[][]string{{"1.1", "minor", "wf-implementer", "open"}})
}

func TestBoardViews_R11_AC7_Session(t *testing.T) {
	items, of := sessionValues(t, viewsFolder(t, false))
	handItems, handOf := sessionValues(t, handFolder(t))
	item := func(worktree string, holders ...string) map[string]any {
		return map[string]any{"worktree": worktree, "holders": append([]string{}, holders...)}
	}
	want := map[string]any{
		"A": item("event-log"),
		"B": item("factory-commands", "wf-spec"),
		"C": item("board-page"),
		"R": item("release-ready", "wf-implementer2"),
		"E": item("go-build"),
	}
	same(t, "read_items on the views", items, want)
	same(t, "read_items on the hand-written boards", handItems, want)
	paths := []any{"A", "A", "B", "C", "R", "E", nil}
	same(t, "item_of on the views", of, paths)
	same(t, "item_of on the hand-written boards", handOf, paths)
}
