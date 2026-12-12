package view

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	beginMarker = "<!-- factory: signals, generated from board/events.jsonl; add one with factory signal -->"
	endMarker   = "<!-- factory: end of signals -->"
)

func signal(f *factory, fact, source string) {
	f.t.Helper()
	f.add("wf-spec", "signal", "", `{"fact":"`+fact+`","source":"`+source+`"}`)
}

func TestBoardViews_R7_AC1_SignalLines(t *testing.T) {
	f := fixtureRound(t, true)
	retro := filepath.Join(f.dir, "RETRO.md")
	content := read(t, retro)
	if want := "## Signals\n\n" + beginMarker + "\n" +
		"- 2026-12-07 10:51 · wf-implementer · plain text · plain text\n" +
		"- 2026-12-07 10:52 · wf-reviewer · plain text · plain text\n" + endMarker + "\n"; content != want {
		t.Errorf("RETRO.md:\n%s\nwant:\n%s", content, want)
	}
	got := parseSignalBlock(t, content)
	want := [][]string{
		{"2026-12-07 10:51", "wf-implementer", "plain text", "plain text"},
		{"2026-12-07 10:52", "wf-reviewer", "plain text", "plain text"},
	}
	if encode(t, got) != encode(t, want) {
		t.Errorf("signal block rows: %s, want %s", encode(t, got), encode(t, want))
	}
}

// parseSignalBlock extracts the lines between beginMarker and endMarker and
// splits each "- <time> · <actor> · <fact> · <source>" line into 4 parts.
func parseSignalBlock(t *testing.T, content string) [][]string {
	t.Helper()
	all := lines(content)
	startIdx, endIdx := -1, -1
	for i, line := range all {
		if line == beginMarker {
			startIdx = i
		} else if line == endMarker && startIdx >= 0 {
			endIdx = i
			break
		}
	}
	if startIdx < 0 || endIdx < 0 {
		t.Fatalf("missing signal markers in:\n%s", content)
	}
	var rows [][]string
	for _, line := range all[startIdx+1 : endIdx] {
		if !strings.HasPrefix(line, "- ") {
			t.Fatalf("unexpected signal line %q", line)
		}
		parts := strings.Split(strings.TrimPrefix(line, "- "), " · ")
		if len(parts) != 4 {
			t.Fatalf("signal line %q split into %d parts, want 4", line, len(parts))
		}
		rows = append(rows, parts)
	}
	return rows
}

func TestBoardViews_R7_AC2_KeepsTheRest(t *testing.T) {
	f := live(t)
	retro := filepath.Join(f.dir, "RETRO.md")
	before := "# Retrospective\n\ntext before\r\n\n## Signals\n\n- 2026-12-01 10:00 · someone · by hand · memory\n"
	after := "\ntext after, with no newline at the end\n\n## To propose\n\n- one  "
	write(t, retro, before+beginMarker+"\nan old line\n"+endMarker+"\n"+after)
	f.item("A", "event-log", "event-log")
	for i := 0; i < 9; i++ {
		if i == 3 || i == 6 {
			signal(f, "fact "+strconv.Itoa(i), "s")
		} else {
			f.add("wf-spec", "note", "A", "", "note")
		}
	}
	want := before + beginMarker + "\n- 2026-12-07 09:04 · wf-spec · fact 3 · s\n- 2026-12-07 09:07 · wf-spec · fact 6 · s\n" +
		endMarker + "\n" + after
	if got := read(t, retro); got != want {
		t.Errorf("RETRO.md:\n%q\nwant:\n%q", got, want)
	}
}

// templates returns the 0.3.1 copy of a template and the template of the tree,
// each with its placeholders filled.
func templates(t *testing.T, name string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for which, path := range map[string]string{
		"0.3.1": filepath.Join("testdata", "templates", name),
		"the tree": filepath.Join("..", "..", "assets", "factory", map[string]string{"STATUS.md": "board/STATUS.md",
			"RETRO.md": "RETRO.md"}[name]),
	} {
		out[which] = placeholder.ReplaceAllString(read(t, path), "word")
	}
	return out
}

func TestBoardViews_R7_AC3_AddsTheBlock(t *testing.T) {
	line := "- 2026-12-07 09:00 · wf-spec · f · s"
	block := beginMarker + "\n" + line + "\n" + endMarker + "\n"
	check := func(name, content, want string) {
		t.Helper()
		f := live(t)
		retro := filepath.Join(f.dir, "RETRO.md")
		write(t, retro, content)
		signal(f, "f", "s")
		if got := read(t, retro); got != want {
			t.Errorf("%s:\n%q\nwant:\n%q", name, got, want)
		}
	}
	for which, content := range templates(t, "RETRO.md") {
		if strings.Count(content, "\n## Signals\n") != 1 {
			t.Fatalf("%s: the template has no one ## Signals", which)
		}
		// Signals is the last section of both: the block follows its last line
		check(which, content, content+block)
	}
	check("a section after Signals", "## Signals\n\ntext\n\n## Next\nmore\n", "## Signals\n\ntext\n"+block+"\n## Next\nmore\n")
	check("no newline at the end", "## Signals\n\ntext", "## Signals\n\ntext\n"+block)
	check("no Signals", "# Retro\n\ntext\n", "# Retro\n\ntext\n\n## Signals\n\n"+block)
	check("no Signals, no newline", "text", "text\n\n## Signals\n\n"+block)
}

func TestBoardViews_R7_AC4_Creates(t *testing.T) {
	f := live(t)
	signal(f, "the fact", "the source")
	retro := filepath.Join(f.dir, "RETRO.md")
	if info, err := os.Lstat(retro); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("%v %v", info, err)
	}
	rows := parseSignalBlock(t, read(t, retro))
	if len(rows) != 1 {
		t.Fatalf("signal rows: %v", rows)
	}
	if got, want := encode(t, rows[0]), encode(t,
		[]string{"2026-12-07 09:00", "wf-spec", "the fact", "the source"}); got != want {
		t.Errorf("signal row: %s, want %s", got, want)
	}
}

func TestBoardViews_R7_AC5_BrokenMarkers(t *testing.T) {
	for name, c := range map[string]struct{ content, marker string }{
		"no end":         {"## Signals\n" + beginMarker + "\n", endMarker},
		"no beginning":   {"## Signals\n" + endMarker + "\n", beginMarker},
		"end first":      {endMarker + "\n" + beginMarker + "\n", beginMarker},
		"two beginnings": {beginMarker + "\n" + beginMarker + "\n" + endMarker + "\n", beginMarker},
		"two ends":       {beginMarker + "\n" + endMarker + "\n" + endMarker + "\n", endMarker},
	} {
		f := live(t)
		retro := filepath.Join(f.dir, "RETRO.md")
		write(t, retro, c.content)
		_, err := f.try(event("wf-spec", "signal", "", `{"fact":"f","source":"s"}`))
		var failed *Error
		if !errors.As(err, &failed) {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(err.Error(), "RETRO.md") || !strings.Contains(err.Error(), c.marker) {
			t.Errorf("%s: the error does not name RETRO.md and the marker: %s", name, err)
		}
		if got := read(t, retro); got != c.content {
			t.Errorf("%s: RETRO.md changed: %q", name, got)
		}
		if events := f.events(); events[len(events)-1].Type != "signal" {
			t.Errorf("%s: the signal is not in the log", name)
		}
	}
}

func TestBoardViews_R8_AC1_ReplacesItsOwn(t *testing.T) {
	f := live(t)
	f.item("A", "event-log", "event-log")
	board := filepath.Join(f.dir, "board", "A-event-log.md")
	if err := os.Chmod(board, 0o644); err != nil {
		t.Fatal(err)
	}
	write(t, board, read(t, board)+"typed by hand\n")
	f.add("wf-spec", "note", "", "", "x")
	if got, want := read(t, board), f.render(time.UTC)["board/A-event-log.md"]; got != want {
		t.Errorf("the board:\n%s", got)
	}
	if info, err := os.Lstat(board); err != nil || info.Mode().Perm() != 0o444 {
		t.Errorf("%v %v", info.Mode(), err)
	}
	// the right bytes with another mode are written again too
	if err := os.Chmod(board, 0o600); err != nil {
		t.Fatal(err)
	}
	f.add("wf-spec", "note", "", "", "y")
	if info, err := os.Lstat(board); err != nil || info.Mode().Perm() != 0o444 {
		t.Errorf("%v %v", info.Mode(), err)
	}
	others, err := filepath.Glob(filepath.Join(f.dir, "board", "*.orig-*"))
	if err != nil || len(others) != 0 {
		t.Errorf("%v", others)
	}
}

const typedByHand = "# A — event-log\n\n## Log\n\n- 2026-12-07 09:00 wf-spec: design\n"

// handWritten appends six events with a board typed by hand at the path of A's,
// so that the next one, of seq 7, writes the view.
func handWritten(t *testing.T) (*factory, string) {
	t.Helper()
	f := live(t)
	for i := 0; i < 5; i++ {
		f.add("wf-spec", "note", "", "", "n")
	}
	board := filepath.Join(f.dir, "board", "A-event-log.md")
	write(t, board, typedByHand)
	f.item("A", "event-log", "event-log")
	return f, board
}

func TestBoardViews_R8_AC2_KeepsWhatItDidNotWrite(t *testing.T) {
	f, board := handWritten(t)
	if got := read(t, board+".orig-7"); got != typedByHand {
		t.Errorf("the copy: %q", got)
	}
	if got := read(t, board); !strings.HasPrefix(got, generated+"\n# A — event-log\n") {
		t.Errorf("the view: %q", got)
	}
	// a name that is taken is not taken again
	if err := os.Chmod(board, 0o644); err != nil {
		t.Fatal(err)
	}
	write(t, board, "typed again\n")
	write(t, board+".orig-8", "an older file\n")
	_, err := f.try(event("wf-spec", "note", "", "", "n"))
	var failed *Error
	if !errors.As(err, &failed) || read(t, board) != "typed again\n" || read(t, board+".orig-8") != "an older file\n" {
		t.Errorf("%v", err)
	}
}

func TestBoardViews_R8_AC3_SaysWhatItKept(t *testing.T) {
	f, _ := handWritten(t)
	said := lines(f.stderr.String())
	if len(said) != 1 || !strings.Contains(said[0], "board/A-event-log.md ") ||
		!strings.Contains(said[0], "board/A-event-log.md.orig-7") {
		t.Errorf("standard error: %q", f.stderr.String())
	}
}

func TestBoardViews_R8_AC4_TheTemplate(t *testing.T) {
	for which, content := range templates(t, "STATUS.md") {
		f := live(t)
		status := filepath.Join(f.dir, "board", "STATUS.md")
		write(t, status, content)
		f.add("wf-spec", "note", "", "", "n")
		if !strings.HasPrefix(read(t, status), generated+"\n") {
			t.Errorf("%s: not replaced", which)
		}
		copies, err := filepath.Glob(status + ".orig-*")
		if err != nil || len(copies) != 0 || f.stderr.Len() != 0 {
			t.Errorf("%s: a copy was kept: %v %s", which, copies, f.stderr.String())
		}
	}
	template := templates(t, "STATUS.md")["0.3.1"]
	for name, content := range map[string]string{
		"a row": strings.Replace(template, "| --- | --- | --- | --- | --- | --- |\n",
			"| --- | --- | --- | --- | --- | --- |\n| 1 | A | event-log | spec | wf-spec | — |\n", 1),
		"a decision": strings.Replace(template, "## Decisions\n", "## Decisions\n\n- 2026-12-07 10:00 — yes\n", 1),
		"a question": strings.Replace(template, "### Blocking\n", "### Blocking\n\n- **1** (2026-12-07 10:00) — x\n", 1),
		"a log line": template + "- 2026-12-07 10:00 — started\n",
	} {
		if content == template {
			t.Fatalf("%s: the template did not change", name)
		}
		f := live(t)
		status := filepath.Join(f.dir, "board", "STATUS.md")
		write(t, status, content)
		f.add("wf-spec", "note", "", "", "n")
		copies, err := filepath.Glob(status + ".orig-*")
		if err != nil || len(copies) != 1 || read(t, copies[0]) != content {
			t.Errorf("%s: not kept: %v", name, copies)
		}
	}
}

func TestBoardViews_R8_AC5_NotARegularFile(t *testing.T) {
	check := func(t *testing.T, f *factory) {
		t.Helper()
		_, err := f.try(event("wf-orchestrator", "item.assigned", "A", `{"to":"wf-spec","step":"design"}`))
		var failed *Error
		if !errors.As(err, &failed) || !strings.Contains(err.Error(), "board/A-event-log.md") {
			t.Fatalf("%v", err)
		}
		copies, err := filepath.Glob(filepath.Join(f.dir, "board", "*.orig-*"))
		if err != nil || len(copies) != 0 {
			t.Errorf("renamed: %v", copies)
		}
	}
	prepare := func(t *testing.T) (*factory, string) {
		f := live(t)
		f.item("A", "event-log", "event-log")
		board := filepath.Join(f.dir, "board", "A-event-log.md")
		if err := os.Remove(board); err != nil {
			t.Fatal(err)
		}
		return f, board
	}
	t.Run("a folder", func(t *testing.T) {
		f, board := prepare(t)
		if err := os.Mkdir(board, 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(board, "x"), "inside")
		check(t, f)
		if got := read(t, filepath.Join(board, "x")); got != "inside" || len(listed(t, board)) != 1 {
			t.Errorf("the folder changed: %q %v", got, listed(t, board))
		}
	})
	t.Run("a link", func(t *testing.T) {
		f, board := prepare(t)
		outside := filepath.Join(f.dir, "notes.md")
		write(t, outside, "mine")
		if err := os.Symlink(outside, board); err != nil {
			t.Fatal(err)
		}
		check(t, f)
		target, err := os.Readlink(board)
		if err != nil || target != outside || read(t, outside) != "mine" {
			t.Errorf("the link or its target changed: %q %v", target, err)
		}
	})
}

func TestBoardViews_R8_AC6_Documents(t *testing.T) {
	f := newFactory(t)
	f.follow = (&Views{Dir: f.dir, Zone: time.UTC, Stderr: &f.stderr}).FollowUp
	documents := map[string]string{
		"integration.md": "# Integration\n\n| Item | Merge |\n| --- | --- |\n| A | 1234567 |\n",
		"checklist.md":   "1. start the round\n",
		"outcome.md":     "DONE test (3/0/0)\n",
	}
	for name, content := range documents {
		write(t, filepath.Join(f.dir, "board", name), content)
		if err := os.Chmod(filepath.Join(f.dir, "board", name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range round(false) {
		f.append(e)
	}
	for name, content := range documents {
		full := filepath.Join(f.dir, "board", name)
		info, err := os.Lstat(full)
		if err != nil || info.Mode().Perm() != 0o644 || read(t, full) != content {
			t.Errorf("%s changed: %v", name, err)
		}
	}
	for _, name := range listed(t, filepath.Join(f.dir, "board")) {
		if strings.Contains(name, ".orig-") {
			t.Errorf("a copy: %s", name)
		}
	}
	for _, name := range []string{"step@integration.md", "step@test.md"} {
		if !strings.HasPrefix(read(t, filepath.Join(f.dir, "board", name)), generated) {
			t.Errorf("no %s", name)
		}
	}
}
