package view

// Pure-Go structural verification of the generated views against the kept
// stage-1 views (R11.AC1) and between the carried-text fixture round and the
// plain fixture round (R10.AC3).

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
)

// writeViews puts the views of a log in a folder, as files.
func writeViews(t *testing.T, dir string, views map[string]string) {
	t.Helper()
	for path, content := range views {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(full)
		write(t, full, content)
	}
}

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

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if g, w := encode(t, got), encode(t, want); g != w {
		t.Errorf("%s:\ngot:  %s\nwant: %s", what, g, w)
	}
}

var (
	decisionLineRe = regexp.MustCompile(`^- (\d{4}-\d{2}-\d{2} \d{2}:\d{2}) — (.*)$`)
	questionRefRe  = regexp.MustCompile(`(?i)^question (\d+) \(asked (\d{4}-\d{2}-\d{2} \d{2}:\d{2})\):`)
	questionLineRe = regexp.MustCompile(`^- \*\*(\d+)\*\* \((\d{4}-\d{2}-\d{2} \d{2}:\d{2})(?:, ([^)]+))?\) — for ([^:]+):`)
	statusLogRe    = regexp.MustCompile(`^- (\d{4}-\d{2}-\d{2} \d{2}:\d{2}) — ([^:]+):`)
	readyWordRe    = regexp.MustCompile(`(?i)\bready\b`)
	pausePhraseRe  = regexp.MustCompile(`(?i)factory (?:paused|resumed)`)
	defaultRe      = regexp.MustCompile(`(?i)decided by default`)
	decisionMarkRe = regexp.MustCompile(`(?i)\(as recommended\)|\(changed\)|\(asked `)
)

func parseTableRows(t *testing.T, sec []string, wantCols int) [][]string {
	t.Helper()
	var rows [][]string
	headerSkipped := 0
	for _, line := range sec {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		headerSkipped++
		if headerSkipped <= 2 {
			continue
		}
		trimmed := strings.TrimPrefix(strings.TrimSuffix(line, "|"), "|")
		cells := strings.Split(trimmed, "|")
		if len(cells) != wantCols {
			t.Fatalf("table row %q has %d cells, want %d", line, len(cells), wantCols)
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		rows = append(rows, cells)
	}
	return rows
}

func hasUnmarkedClosingWord(line string) bool {
	for _, word := range []string{"DONE", "BLOCKED", "PAUSED"} {
		for idx := 0; idx < len(line); {
			pos := strings.Index(line[idx:], word)
			if pos < 0 {
				break
			}
			at := idx + pos
			beforeOK := true
			if at > 0 {
				prev := []rune(line[:at])
				r := prev[len(prev)-1]
				if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
					beforeOK = false
				}
			}
			if beforeOK {
				return true
			}
			idx = at + len(word)
		}
	}
	return false
}

// structuralSnapshot extracts every structural element of STATUS.md, every
// item/round-step board, and RETRO.md Signals without relying on carried prose.
func structuralSnapshot(t *testing.T, dir string) map[string]any {
	t.Helper()
	out := map[string]any{}

	statusText := read(t, filepath.Join(dir, "board", "STATUS.md"))
	out["status_headings"] = headings(statusText)
	out["items"] = parseTableRows(t, section(t, statusText, "## Items"), 6)

	var decisions [][]string
	for _, line := range section(t, statusText, "## Decisions") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		m := decisionLineRe.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("malformed decision line: %q", line)
		}
		ts, rest := m[1], m[2]
		qNum, asked, outcome := "", "", ""
		if qm := questionRefRe.FindStringSubmatch(rest); qm != nil {
			qNum, asked = qm[1], qm[2]
			body := strings.TrimPrefix(rest, qm[0])
			switch {
			case strings.HasSuffix(body, " (as recommended)"):
				outcome = "as recommended"
				body = strings.TrimSuffix(body, " (as recommended)")
			case strings.HasSuffix(body, " (changed)"):
				outcome = "changed"
				body = strings.TrimSuffix(body, " (changed)")
			}
			if decisionMarkRe.MatchString(body) {
				t.Errorf("unmarked decision phrase in carried text: %q", line)
			}
		} else {
			if decisionMarkRe.MatchString(rest) {
				t.Errorf("unmarked decision phrase in standalone decision: %q", line)
			}
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rest)), "question") {
				t.Errorf("unmarked leading question word in standalone decision: %q", line)
			}
		}
		decisions = append(decisions, []string{ts, qNum, asked, outcome})
	}
	out["decisions"] = decisions

	extractQuestions := func(secName string, checkDefault bool) [][]string {
		var qs [][]string
		for _, line := range section(t, statusText, secName) {
			if !strings.HasPrefix(line, "- ") {
				continue
			}
			m := questionLineRe.FindStringSubmatch(line)
			if m == nil {
				t.Fatalf("malformed question line in %s: %q", secName, line)
			}
			defCount := 0
			if checkDefault {
				defCount = len(defaultRe.FindAllStringIndex(line, -1))
				if defCount > 1 {
					t.Errorf("unmarked 'decided by default' in carried text: %q", line)
				}
			}
			qs = append(qs, []string{m[1], m[2], m[3], m[4], string(rune('0' + defCount))})
		}
		return qs
	}
	out["blocking"] = extractQuestions("### Blocking", false)
	out["non_blocking"] = extractQuestions("### Non-blocking", true)

	var statusLog [][]string
	for _, line := range section(t, statusText, "## Log") {
		if strings.HasPrefix(line, ">") {
			if pausePhraseRe.MatchString(line) {
				t.Errorf("unmarked factory paused/resumed in STATUS Log quote: %q", line)
			}
			continue
		}
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		m := statusLogRe.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("malformed STATUS Log line: %q", line)
		}
		statusLog = append(statusLog, []string{
			m[1],
			m[2],
			string(rune('0' + len(pausePhraseRe.FindAllStringIndex(line, -1)))),
			string(rune('0' + len(readyWordRe.FindAllStringIndex(line, -1)))),
		})
	}
	out["status_log"] = statusLog

	boardNames := listed(t, filepath.Join(dir, "board"))
	var boards []string
	for _, name := range boardNames {
		if name == "STATUS.md" || name == "events.jsonl" {
			continue
		}
		boards = append(boards, name)
		content := read(t, filepath.Join(dir, "board", name))
		out["headings:"+name] = headings(content)
		var findings [][]string
		for _, row := range parseTableRows(t, section(t, content, "### Findings"), 5) {
			findings = append(findings, []string{row[0], row[1], row[3], row[4]})
		}
		out["findings:"+name] = findings

		var closings []string
		for _, line := range lines(content) {
			switch {
			case strings.HasPrefix(line, "DONE "):
				closings = append(closings, line)
			case strings.HasPrefix(line, "PAUSED "):
				closings = append(closings, line)
			case strings.HasPrefix(line, "BLOCKED "):
				fields := strings.Fields(line)
				if len(fields) < 2 {
					t.Fatalf("malformed BLOCKED line in %s: %q", name, line)
				}
				// Compare verb + scope; the reason after scope is carried text
				// and must contain no unmarked closing words of its own.
				rest := strings.TrimPrefix(line, fields[0]+" "+fields[1])
				if hasUnmarkedClosingWord(rest) {
					t.Errorf("unmarked closing word in BLOCKED reason of %s: %q", name, line)
				}
				closings = append(closings, fields[0]+" "+fields[1])
			default:
				if hasUnmarkedClosingWord(line) {
					t.Errorf("unmarked closing word outside closing line in %s: %q", name, line)
				}
			}
		}
		out["closings:"+name] = closings
	}
	out["boards"] = boards

	var signalMeta [][]string
	for _, row := range parseSignalBlock(t, read(t, filepath.Join(dir, "RETRO.md"))) {
		signalMeta = append(signalMeta, []string{row[0], row[1]})
	}
	out["signals"] = signalMeta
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
	fixture, plain := fixtureRound(t, false), fixtureRound(t, true)
	if read(t, filepath.Join(fixture.dir, "board", "STATUS.md")) == read(t, filepath.Join(plain.dir, "board", "STATUS.md")) {
		t.Fatal("the two rounds give the same views")
	}
	same(t, "structural snapshot", structuralSnapshot(t, fixture.dir), structuralSnapshot(t, plain.dir))
}

func TestBoardViews_R10_AC3_PureGoStructural(t *testing.T) {
	fixture, plain := fixtureRound(t, false), fixtureRound(t, true)
	got := structuralSnapshot(t, fixture.dir)
	want := structuralSnapshot(t, plain.dir)
	same(t, "pure-Go structural equivalence", got, want)

	// Verify the snapshot itself covers the full fixture round shape.
	same(t, "boards", got["boards"], []string{
		"A-event-log.md", "B-factory-commands.md", "C-board-page.md",
		"E-go-build.md", "R-release-ready.md", "step@integration.md", "step@test.md",
	})
	same(t, "signals", got["signals"], [][]string{
		{"2026-12-07 10:51", "wf-implementer"},
		{"2026-12-07 10:52", "wf-reviewer"},
	})
	same(t, "integration findings", got["findings:step@integration.md"], [][]string{
		{"1.1", "minor", "wf-implementer", "open"},
	})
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
