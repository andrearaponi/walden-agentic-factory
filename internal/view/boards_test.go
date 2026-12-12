package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func headings(text string) []string {
	var out []string
	for _, line := range lines(text) {
		if strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

var itemSections = []string{"## Reproduction", "## Spec", "## Implementation", "## Review", "### Findings",
	"## Questions for the operator", "## Handover", "## Log"}

func TestBoardViews_R3_AC1_Sections(t *testing.T) {
	views := fixtureRound(t, false).render(time.UTC)
	for path, heading := range map[string]string{
		"board/A-event-log.md":        "# A — event-log",
		"board/B-factory-commands.md": "# B — factory-commands",
		"board/C-board-page.md":       "# C — board-page",
		"board/R-release-ready.md":    "# R — release-ready",
		"board/E-go-build.md":         "# E — go-build",
	} {
		text, found := views[path]
		if !found {
			t.Fatalf("no %s in %v", path, keys(views))
		}
		equalLines(t, path, headings(text), append([]string{heading}, itemSections...))
		if !strings.HasPrefix(text, generated+"\n"+heading+"\n") {
			t.Errorf("%s starts with %q", path, lines(text)[:2])
		}
	}
}

func keys(views map[string]string) []string {
	var out []string
	for path := range views {
		out = append(out, path)
	}
	return out
}

// head returns the lines of a board between its heading and its first section.
func head(text string) []string {
	var out []string
	for _, line := range lines(text)[2:] {
		if strings.HasPrefix(line, "## ") {
			break
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func TestBoardViews_R3_AC2_Head(t *testing.T) {
	f := fixtureRound(t, false)
	views := f.render(time.UTC)
	equalLines(t, "head of A", head(views["board/A-event-log.md"]), []string{
		"- Title: The event log",
		"- Source: design §7",
		"- Kind: feature",
		"- Repositories and worktrees: walden-factory → `wt/walden-factory/event-log`, branch `event-log` (from a477c97)" +
			"; walden → `wt/walden/event-log`, branch `event-log` (from a477c97)",
		"- Holds the worktrees: —",
		"- Phase: integrated",
	})
	for item, path := range map[string]string{"A": "board/A-event-log.md", "B": "board/B-factory-commands.md",
		"C": "board/C-board-page.md", "R": "board/R-release-ready.md", "E": "board/E-go-build.md"} {
		if want := "- Phase: " + cells(t, views["board/STATUS.md"], item)[3]; !has(head(views[path]), want) {
			t.Errorf("%s: no line %q in %q", path, want, head(views[path]))
		}
	}
	if !has(head(views["board/R-release-ready.md"]), "- Holds the worktrees: wf-implementer2") {
		t.Errorf("head of R: %q", head(views["board/R-release-ready.md"]))
	}
	f.add("wf-orchestrator", "item.added", "S", `{"title":"t","kind":"feature","source":"s","scope":"the views only",`+
		`"worktrees":[{"repo":"r","path":"wt/r/s","branch":"b","base":"main"}]}`)
	if got := head(f.render(time.UTC)["board/S-s.md"])[3]; got != "- Scope: the views only" {
		t.Errorf("scope: %q", got)
	}
}

func TestBoardViews_R3_AC3_Findings(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.assign("A", "round0", "wf-reviewer", `"on":"design"`)
	f.add("wf-reviewer", "review.round", "A", `{"round":0,"on":"design",`+commit(sha1)+`,"findings":[`+
		`{"severity":"major","owner":"wf-spec","title":"No lock","place":"design.md"},`+
		`{"severity":"minor","owner":"wf-spec","title":"A word","place":"design.md"}]}`)
	f.assign("A", "round0", "wf-reviewer", `"on":"design"`)
	f.add("wf-reviewer", "review.round", "A", `{"round":0,"on":"design",`+commit(sha2)+`,"findings":[],"closes":["0.1"]}`)
	table := func() []string { return section(t, f.render(time.UTC)["board/A-event-log.md"], "### Findings") }
	equalLines(t, "Findings", table(), []string{
		"| Finding | Severity | What | Owner | State |",
		"| --- | --- | --- | --- | --- |",
		"| 0.1 | major | No lock | wf-spec | closed @ 8e20abf |",
		"| 0.2 | minor | A word | wf-spec | open |",
	})
	f.add("wf-orchestrator", "finding.left", "A", `{"finding":"0.2","reason":"accepted"}`)
	if got := table()[3]; got != "| 0.2 | minor | A word | wf-spec | left: accepted |" {
		t.Errorf("a left finding: %q", got)
	}
	f.assign("A", "review", "wf-reviewer", `"on":"code"`)
	f.add("wf-reviewer", "review.round", "A", `{"round":1,"on":"code",`+commit(sha1)+`,"findings":[`+
		`{"severity":"nit","owner":"wf-spec","title":"x","place":"p"},{"severity":"nit","owner":"wf-spec","title":"y","place":"p"}]}`)
	f.add("wf-spec", "finding.closed", "A", `{"finding":"1.1","commits":{"walden-factory":"`+sha2+`","walden":"`+sha3+`"}}`)
	f.add("wf-spec", "finding.closed", "A", `{"finding":"1.2"}`)
	equalLines(t, "Findings closed by a finding.closed", table()[4:], []string{
		"| 1.1 | nit | x | wf-spec | closed @ walden=1a2b3c4 walden-factory=8e20abf |",
		"| 1.2 | nit | y | wf-spec | closed |",
	})
}

func TestBoardViews_R3_AC5_Texts(t *testing.T) {
	board := fixtureRound(t, true).render(time.UTC)["board/A-event-log.md"]
	// Every text of A is under its section, after the line that gives its time,
	// its actor and its type, in the order of the log.
	equalLines(t, "Spec", section(t, board, "## Spec"), []string{
		"2026-12-07 09:06 wf-spec, step.done:", "> The design is written.",
		"2026-12-07 09:07 wf-spec, note:", "> plain text",
		"2026-12-07 09:12 wf-spec, step.done:", "> The lock is in the design.",
		"2026-12-07 09:15 assistant, approval:", "> Approved.",
	})
	equalLines(t, "Implementation", section(t, board, "## Implementation"), []string{
		"2026-12-07 09:17 wf-implementer, step.done:", "> The code is written.",
		"2026-12-07 09:22 wf-implementer, step.done:", "> Renamed.",
	})
	questions := section(t, board, "## Questions for the operator")
	if want := []string{"2026-12-07 09:39 assistant, question.answered:", "> The operator said so."}; !strings.Contains(
		strings.Join(questions, "\n"), strings.Join(want, "\n")) {
		t.Errorf("the text of the answer to a question of A: %q", questions)
	}
	b := fixtureRound(t, true).render(time.UTC)["board/B-factory-commands.md"]
	equalLines(t, "Handover", section(t, b, "## Handover"), []string{
		"2026-12-07 09:35 wf-spec, step.paused:", "> Next: the actor of B.",
	})

	// A note goes to the section it names, the log when it names none, and the
	// text of a reproduction or a fix goes by its step.
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.assign("A", "reproduction", "wf-implementer")
	f.add("wf-implementer", "step.done", "A", `{"step":"reproduction"}`, "reproduced")
	for _, name := range []string{"reproduction", "spec", "implementation", "review", "handover", "log"} {
		f.add("wf-spec", "note", "A", `{"section":"`+name+`"}`, "note on "+name)
	}
	f.add("wf-spec", "note", "A", "", "note on nothing")
	got := f.render(time.UTC)["board/A-event-log.md"]
	for heading, want := range map[string][]string{
		"## Reproduction":   {"> reproduced", "> note on reproduction"},
		"## Spec":           {"> note on spec"},
		"## Implementation": {"> note on implementation"},
		"## Review":         {"> note on review"},
		"## Handover":       {"> note on handover"},
		"## Log":            {"> note on log", "> note on nothing"},
	} {
		var quoted []string
		for _, line := range section(t, got, heading) {
			if strings.HasPrefix(line, ">") {
				quoted = append(quoted, line)
			}
		}
		equalLines(t, heading, quoted, want)
	}
}

func TestBoardViews_R3_AC6_Questions(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	for i := 0; i < 4; i++ {
		f.add("wf-orchestrator", "question.asked", "", `{"audience":"operator","blocking":true,"question":"q"}`)
	}
	f.now = start.Add(62 * minute)
	f.add("wf-orchestrator", "question.asked", "A", `{"audience":"operator","blocking":true,"question":"Rotate the log?"}`)
	questions := func() []string {
		return section(t, f.render(time.UTC)["board/A-event-log.md"], "## Questions for the operator")
	}
	equalLines(t, "asked", questions(), []string{"- **5** (2026-12-07 10:02) — Rotate the log?"})
	f.add("assistant", "question.answered", "", `{"number":5,"answer":"yes","by":"operator"}`)
	equalLines(t, "answered", questions(), []string{"- **5** (2026-12-07 10:02) — Rotate the log? — yes"})
}

func TestBoardViews_R3_AC7_Log(t *testing.T) {
	f := fixtureRound(t, true)
	var got []string
	for _, line := range section(t, f.render(time.UTC)["board/A-event-log.md"], "## Log") {
		if strings.HasPrefix(line, "- ") {
			got = append(got, line)
		}
	}
	// the events of A, the two answers to its questions included: question 1 is
	// open, question 3 was answered
	var want []string
	for _, e := range f.events() {
		mine := e.Item != nil && *e.Item == "A"
		if e.Type == "question.answered" && strings.Contains(string(e.Data), `"number":3`) {
			mine = true
		}
		if !mine {
			continue
		}
		at, err := time.Parse("2006-01-02T15:04:05.000Z", e.At)
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, "- "+at.Format("2006-01-02 15:04")+" "+e.Actor+": ")
	}
	if len(got) != len(want) {
		t.Fatalf("%d log lines of A, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("line %d: %q does not start with %q", i, got[i], want[i])
		}
	}
	for _, wanted := range []string{
		"- 2026-12-07 09:07 wf-spec: note",
		"- 2026-12-07 09:18 wf-implementer: lock.run",
		"- 2026-12-07 09:39 assistant: question 3 answered, decided by operator",
	} {
		if !has(got, wanted) {
			t.Errorf("no line %q", wanted)
		}
	}
	b := section(t, f.render(time.UTC)["board/B-factory-commands.md"], "## Log")
	for _, wanted := range []string{
		"- 2026-12-07 09:32 wf-spec: 0.2 closed @ walden-factory=8e20abf",
		"- 2026-12-07 09:33 wf-orchestrator: 0.3 left: accepted",
	} {
		if !has(b, wanted) {
			t.Errorf("no line %q in %q", wanted, b)
		}
	}
}

func TestBoardViews_R4_AC1_RoundStepBoards(t *testing.T) {
	views := fixtureRound(t, false).render(time.UTC)
	integration, test := views["board/step@integration.md"], views["board/step@test.md"]
	for step, text := range map[string]string{"integration": integration, "test": test} {
		equalLines(t, step, headings(text), []string{"# " + step + " — wf-fixture", "## Review", "### Findings",
			"## Handover", "## Log"})
		if !strings.HasPrefix(text, generated+"\n") || !has(head(text), "- Holds: —") {
			t.Errorf("%s: head %q", step, head(text))
		}
	}
	if !has(section(t, integration, "### Findings"), "| 1.1 | minor | A stale word | wf-implementer | open |") {
		t.Errorf("Findings: %q", section(t, integration, "### Findings"))
	}
	review := strings.Join(section(t, integration, "## Review"), "\n")
	for _, wanted := range []string{"Round 1 on code @ walden-factory=8e20abf", "README.md:1", "> It names the old file."} {
		if !strings.Contains(review, wanted) {
			t.Errorf("no %q in the review of the integration:\n%s", wanted, review)
		}
	}
	equalLines(t, "Handover", section(t, test, "## Handover"), []string{
		"2026-12-07 09:59 wf-tester, step.paused:", "> step 7 of the checklist",
	})
	for _, wanted := range []string{"PAUSED test test", "DONE test test"} {
		if !has(section(t, test, "## Log"), wanted) {
			t.Errorf("no %q in the log of test", wanted)
		}
	}
	f := newFactory(t)
	f.assign("", "test", "wf-tester")
	if got := head(f.render(time.UTC)["board/step@test.md"]); !has(got, "- Holds: wf-tester") {
		t.Errorf("head of an open step: %q", got)
	}
}

func TestBoardViews_R4_AC1_VerifyBoard(t *testing.T) {
	f := newFactory(t)
	f.assign("", "verify", "wf-implementer")
	open := f.render(time.UTC)["board/step@verify.md"]
	equalLines(t, "verify open headings", headings(open), []string{
		"# verify — wf-fixture", "## Review", "### Findings", "## Handover", "## Log",
	})
	if !strings.HasPrefix(open, generated+"\n") || !has(head(open), "- Holds: wf-implementer") {
		t.Errorf("verify open head: %q", head(open))
	}

	f.add("wf-implementer", "step.done", "", `{"step":"verify",`+commit(sha1)+`}`, "all 19 features green")
	closed := f.render(time.UTC)["board/step@verify.md"]
	equalLines(t, "verify closed headings", headings(closed), []string{
		"# verify — wf-fixture", "## Review", "### Findings", "## Handover", "## Log",
	})
	if !strings.HasPrefix(closed, generated+"\n") || !has(head(closed), "- Holds: —") {
		t.Errorf("verify closed head: %q", head(closed))
	}
	log := section(t, closed, "## Log")
	equalLines(t, "verify log tail", log[len(log)-2:], []string{
		"DONE verify verify @ walden-factory=66fed9d",
		"> all 19 features green",
	})
}

func TestBoardViews_R4_AC2_VerifyNoItemBoard(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.assign("", "verify", "wf-implementer")
	f.add("wf-implementer", "step.done", "", `{"step":"verify",`+commit(sha1)+`}`, "final verify ok")
	views := f.render(time.UTC)
	for _, path := range []string{"board/step@verify.md", "board/STATUS.md"} {
		var found int
		for _, line := range lines(views[path]) {
			if strings.HasSuffix(line, "wf-implementer: verify verify done @ walden-factory=66fed9d") {
				found++
			}
		}
		if found != 1 {
			t.Errorf("%s: %d lines of the done of verify", path, found)
		}
	}
	for path, text := range views {
		if strings.HasPrefix(path, "board/step@") || path == "board/STATUS.md" {
			continue
		}
		for _, word := range []string{"verify verify", "final verify ok"} {
			if strings.Contains(text, word) {
				t.Errorf("%s names %q", path, word)
			}
		}
	}
}

func TestBoardViews_R4_AC3_VerifyPath(t *testing.T) {
	f := newFactory(t)
	f.item("step", "integration", "integration")
	f.assign("", "verify", "wf-implementer")
	views := f.render(time.UTC)
	equalLines(t, "the item", headings(views["board/step-integration.md"]),
		append([]string{"# step — integration"}, itemSections...))
	equalLines(t, "the verify round step", headings(views["board/step@verify.md"]),
		[]string{"# verify — wf-fixture", "## Review", "### Findings", "## Handover", "## Log"})
	writeViews(t, f.dir, views)
	entries, err := os.ReadDir(filepath.Join(f.dir, "board"))
	if err != nil {
		t.Fatal(err)
	}
	var stepItems []string
	var sawVerify bool
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "step-") || strings.HasPrefix(name, "step.") {
			stepItems = append(stepItems, name)
		}
		if name == "step@verify.md" {
			sawVerify = true
		}
	}
	equalLines(t, "item boards for step", stepItems, []string{"step-integration.md"})
	if !sawVerify {
		t.Errorf("step@verify.md missing from board directory")
	}
}

func TestBoardViews_R4_AC2_NoItemBoard(t *testing.T) {
	views := fixtureRound(t, false).render(time.UTC)
	for _, path := range []string{"board/step@test.md", "board/STATUS.md"} {
		var found int
		for _, line := range lines(views[path]) {
			if strings.HasSuffix(line, "wf-tester: test test done") {
				found++
			}
		}
		if found != 1 {
			t.Errorf("%s: %d lines of the done of test", path, found)
		}
	}
	for path, text := range views {
		if strings.HasPrefix(path, "board/step@") || path == "board/STATUS.md" {
			continue
		}
		for _, word := range []string{"test test", "wf-tester", "integration round", "step 7 of the checklist"} {
			if strings.Contains(text, word) {
				t.Errorf("%s names %q", path, word)
			}
		}
	}
}

func TestBoardViews_R4_AC3_Paths(t *testing.T) {
	f := newFactory(t)
	f.item("step", "integration", "integration")
	f.assign("step", "design", "wf-spec")
	f.add("wf-spec", "step.done", "step", `{"step":"design"}`)
	f.assign("", "integration", "wf-reviewer")
	f.add("wf-reviewer", "review.round", "", `{"round":1,"on":"code",`+commit(sha1)+`,"findings":[`+
		`{"severity":"minor","owner":"wf-spec","title":"x","place":"p"}]}`)
	views := f.render(time.UTC)
	equalLines(t, "the item", headings(views["board/step-integration.md"]),
		append([]string{"# step — integration"}, itemSections...))
	equalLines(t, "the round step", headings(views["board/step@integration.md"]),
		[]string{"# integration — wf-fixture", "## Review", "### Findings", "## Handover", "## Log"})
	writeViews(t, f.dir, views)
	entries, err := os.ReadDir(filepath.Join(f.dir, "board"))
	if err != nil {
		t.Fatal(err)
	}
	var stepItems []string
	var sawRoundStep bool
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "step-") || strings.HasPrefix(name, "step.") {
			stepItems = append(stepItems, name)
		}
		if name == "step@integration.md" {
			sawRoundStep = true
		}
	}
	equalLines(t, "item boards for step", stepItems, []string{"step-integration.md"})
	if !sawRoundStep {
		t.Errorf("step@integration.md missing from board directory")
	}
}

func TestBoardViews_R5_AC1_Place(t *testing.T) {
	board := fixtureRound(t, true).render(time.UTC)["board/A-event-log.md"]
	log := section(t, board, "## Log")
	var closing, above []string
	for i, line := range log {
		if strings.HasPrefix(line, "DONE") || strings.HasPrefix(line, "BLOCKED") || strings.HasPrefix(line, "PAUSED") {
			closing = append(closing, line)
			above = append(above, log[i-1][:len("- 2026-12-07 09:00")])
		}
	}
	// each is directly below the log line of its event, whose time says which
	equalLines(t, "the log lines above them", above, []string{
		"- 2026-12-07 09:06", "- 2026-12-07 09:09", "- 2026-12-07 09:10", "- 2026-12-07 09:12", "- 2026-12-07 09:14",
		"- 2026-12-07 09:17", "- 2026-12-07 09:20", "- 2026-12-07 09:22", "- 2026-12-07 09:24", "- 2026-12-07 09:26",
		"- 2026-12-07 09:28",
	})
	equalLines(t, "closing lines", closing, []string{
		"DONE A design @ walden-factory=66fed9d",
		"BLOCKED A plain text",
		"DONE A round 0 @ walden-factory=66fed9d: 0 blocker, 1 major, 0 minor",
		"DONE A fixes @ walden-factory=8e20abf",
		"DONE A round 0 @ walden-factory=8e20abf: 0 blocker, 0 major, 0 minor",
		"DONE A implementation @ walden-factory=66fed9d",
		"DONE A review @ walden-factory=66fed9d: 0 blocker, 0 major, 1 minor",
		"DONE A fixes @ walden-factory=8e20abf",
		"DONE A review @ walden-factory=8e20abf: 0 blocker, 0 major, 1 minor",
		"DONE A fixes @ walden-factory=1a2b3c4",
		"DONE A delta @ walden-factory=1a2b3c4: clean",
	})
	for i, line := range log {
		if line == "BLOCKED A plain text" && log[i+1] != "> The reviewer waits for the spec writer." {
			t.Errorf("after the closing line of the block: %q", log[i+1])
		}
	}
	// no other line of the whole board starts with a closing word
	var all int
	for _, line := range lines(board) {
		if strings.HasPrefix(line, "DONE") || strings.HasPrefix(line, "BLOCKED") || strings.HasPrefix(line, "PAUSED") {
			all++
		}
	}
	if all != len(closing) {
		t.Errorf("%d lines start with a closing word, %d in the log", all, len(closing))
	}
}

func TestBoardViews_R5_AC2_Done(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.assign("A", "design", "wf-spec")
	design := f.add("wf-spec", "step.done", "A", `{"step":"design",`+commit(sha1)+`}`)
	f.assign("", "test", "wf-tester")
	test := f.add("wf-tester", "step.done", "", `{"step":"test"}`, "3/1/0")
	if got := ClosingLine(design); got != "DONE A design @ walden-factory=66fed9d" {
		t.Errorf("%q", got)
	}
	if got := ClosingLine(test); got != "DONE test test" {
		t.Errorf("%q", got)
	}
	log := section(t, f.render(time.UTC)["board/step@test.md"], "## Log")
	equalLines(t, "test", log[len(log)-2:], []string{"DONE test test", "> 3/1/0"})
}

func TestBoardViews_R5_AC2_VerifyClosingLine(t *testing.T) {
	f := newFactory(t)
	f.assign("", "verify", "wf-implementer")
	ev := f.add("wf-implementer", "step.done", "", `{"step":"verify",`+commit(sha1)+`}`, "all green")
	want := "DONE verify verify @ walden-factory=66fed9d"
	if got := ClosingLine(ev); got != want {
		t.Errorf("ClosingLine = %q, want %q", got, want)
	}
	log := section(t, f.render(time.UTC)["board/step@verify.md"], "## Log")
	equalLines(t, "verify", log[len(log)-2:], []string{want, "> all green"})
}

func TestBoardViews_R5_AC3_BlockedAndPaused(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.assign("A", "implementation", "wf-implementer")
	blocked := f.add("wf-implementer", "step.blocked", "A", `{"step":"implementation","reason":"needs the design of B"}`)
	paused := f.add("wf-implementer", "step.paused", "A",
		`{"step":"implementation",`+commit(sha3)+`}`)
	f.assign("", "test", "wf-tester")
	test := f.add("wf-tester", "step.paused", "", `{"step":"test"}`, "step 7 of the checklist")
	for want, e := range map[string]string{
		"BLOCKED A needs the design of B":                  ClosingLine(blocked),
		"PAUSED A implementation @ walden-factory=1a2b3c4": ClosingLine(paused),
		"PAUSED test test":                                 ClosingLine(test),
	} {
		if e != want {
			t.Errorf("%q, want %q", e, want)
		}
	}
	got := f.render(time.UTC)["board/step@test.md"]
	if !has(section(t, got, "## Handover"), "> step 7 of the checklist") || !has(section(t, got, "## Log"), "PAUSED test test") {
		t.Errorf("%s", got)
	}
}

func TestBoardViews_R5_AC4_ReviewRounds(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	minor := `{"severity":"minor","owner":"wf-spec","title":"t","place":"p"}`
	major := `{"severity":"major","owner":"wf-spec","title":"t","place":"p"}`
	both := `"commits":{"walden-factory":"` + sha1 + `","walden":"` + sha2 + `"}`
	cases := []struct{ step, item, data, want string }{
		{"round0", "A", `{"round":0,"on":"design",` + commit(sha1) + `,"findings":[` + major + `]}`,
			"DONE A round 0 @ walden-factory=66fed9d: 0 blocker, 1 major, 0 minor"},
		{"delta", "A", `{"round":1,"delta":true,"on":"code",` + commit(sha1) + `,"findings":[]}`,
			"DONE A delta @ walden-factory=66fed9d: clean"},
		{"delta", "A", `{"round":1,"delta":true,"on":"code",` + commit(sha1) + `,"findings":[` + minor + `]}`,
			"DONE A review @ walden-factory=66fed9d: 0 blocker, 0 major, 1 minor"},
		{"review", "A", `{"round":1,"on":"code",` + both + `,"findings":[]}`,
			"DONE A review @ walden=8e20abf walden-factory=66fed9d: 0 blocker, 0 major, 0 minor"},
		{"integration", "", `{"round":1,"on":"code",` + commit(sha1) + `,"findings":[]}`,
			"DONE integration review @ walden-factory=66fed9d: 0 blocker, 0 major, 0 minor"},
		{"round0", "A", `{"round":0,"delta":true,"on":"design",` + commit(sha1) + `,"findings":[]}`,
			"DONE A round 0 @ walden-factory=66fed9d: 0 blocker, 0 major, 0 minor"},
	}
	for _, c := range cases {
		f.assign(c.item, c.step, "wf-reviewer")
		if got := ClosingLine(f.add("wf-reviewer", "review.round", c.item, c.data)); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
	note := f.add("wf-spec", "note", "A", "", "x")
	if got := ClosingLine(note); got != "" {
		t.Errorf("a note has a closing line: %q", got)
	}
}
