package view

// The readers of 0.3.1 on the views of the fixture round: the end-to-end proof.
// The kept views and the hand-written boards of testdata/round were typed by
// hand, the first for the fixture round and the second, from the templates of
// 0.3.1, for the plain one. Neither was made by Render.

import (
	"io/fs"
	"os"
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
	same(t, "telemetry_board", telemetryValues(t, fixture), telemetryValues(t, plain))

	items, of := sessionValues(t, fixture)
	plainItems, plainOf := sessionValues(t, plain)
	same(t, "read_items", items, plainItems)
	same(t, "item_of", of, plainOf)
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
