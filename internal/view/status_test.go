package view

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBoardViews_R2_AC1_Headings(t *testing.T) {
	var headings []string
	for _, line := range lines(fixtureRound(t, false).status()) {
		if strings.HasPrefix(line, "#") {
			headings = append(headings, line)
		}
	}
	equalLines(t, "headings", headings, []string{"# Status — wf-fixture", "## Items", "## Decisions",
		"## Waiting on the operator", "### Blocking", "### Non-blocking", "## Log"})
}

func TestBoardViews_R2_AC2_Rows(t *testing.T) {
	f := newFactory(t)
	f.item("B", "factory-commands", "factory-commands")
	f.item("A", "event-log", "event-log")
	equalLines(t, "Items", section(t, f.status(), "## Items"), []string{
		"| # | Item | Feature | Phase | Holder | Waiting for |",
		"| --- | --- | --- | --- | --- | --- |",
		"| 1 | B | factory-commands | queued | — | — |",
		"| 2 | A | event-log | queued | — | — |",
	})
}

// cells returns the cells of the Items row of an item.
func cells(t *testing.T, status, item string) []string {
	t.Helper()
	for _, line := range section(t, status, "## Items") {
		parts := strings.Split(strings.Trim(line, "|"), "|")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		if len(parts) == 6 && parts[1] == item {
			return parts
		}
	}
	t.Fatalf("no row of %s", item)
	return nil
}

func TestBoardViews_R2_AC3_FeatureCell(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.item("W", "walden-cli", "cli-revision")
	f.item("E", "", "go-build")
	status := f.status()
	for item, want := range map[string]string{"A": "event-log", "W": "cli-revision (Walden: walden-cli)", "E": "go-build"} {
		if got := cells(t, status, item)[2]; got != want {
			t.Errorf("Feature cell of %s: %q, want %q", item, got, want)
		}
	}
}

func TestBoardViews_R2_AC4_PhaseCell(t *testing.T) {
	f := newFactory(t)
	for _, id := range []string{"A", "B", "M", "D"} {
		f.item(id, id, id)
	}
	f.assign("A", "round0", "wf-reviewer", `"on":"design"`)
	f.assign("B", "design", "wf-spec")
	f.add("wf-spec", "step.blocked", "B", `{"step":"design","reason":"no input"}`)
	f.add("wf-orchestrator", "merge.requested", "M",
		`{"repo":"walden-factory","branch":"M","commit":"`+sha1+`","against":"`+sha2+`"}`)
	f.add("assistant", "merge.done", "M", `{"repo":"walden-factory","commit":"`+sha3+`","tree":"`+tree+`","as_predicted":true}`)
	decision := f.add("assistant", "decision", "D", `{"decision":"drop it","by":"operator"}`)
	f.append(withRef(event("wf-orchestrator", "item.dropped", "D", ""), decision.Seq))
	status := f.status()
	for item, want := range map[string]string{"A": "round 0 (round0 on design)", "B": "spec (design, blocked)",
		"M": "integrated", "D": "dropped"} {
		if got := cells(t, status, item)[3]; got != want {
			t.Errorf("Phase cell of %s: %q, want %q", item, got, want)
		}
	}
	f.add("wf-spec", "step.paused", "B", `{"step":"design"}`)
	if got := cells(t, f.status(), "B")[3]; got != "spec (design, paused)" {
		t.Errorf("Phase cell of a paused step: %q", got)
	}
}

func TestBoardViews_R2_AC5_HolderCell(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.assign("A", "design", "wf-spec")
	if got := cells(t, f.status(), "A")[4]; got != "wf-spec" {
		t.Errorf("Holder: %q", got)
	}
	f.add("wf-spec", "step.done", "A", `{"step":"design"}`)
	if got := cells(t, f.status(), "A")[4]; got != "—" {
		t.Errorf("Holder after the step: %q", got)
	}
}

func TestBoardViews_R2_AC6_WaitingCell(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.item("B", "factory-commands", "factory-commands")
	for i := 0; i < 3; i++ {
		f.add("wf-orchestrator", "question.asked", "", `{"audience":"operator","blocking":true,"question":"q"}`)
	}
	f.assign("A", "design", "wf-spec")
	f.add("wf-spec", "step.blocked", "A", `{"step":"design","reason":"needs the design of A"}`)
	f.add("wf-orchestrator", "question.asked", "A", `{"audience":"operator","blocking":true,"question":"q"}`)
	status := f.status()
	if got := cells(t, status, "A")[5]; got != "needs the design of A; question 4" {
		t.Errorf("Waiting for of A: %q", got)
	}
	if got := cells(t, status, "B")[5]; got != "—" {
		t.Errorf("Waiting for of B: %q", got)
	}
	f.assign("A", "design", "wf-spec")
	f.add("assistant", "question.answered", "", `{"number":4,"answer":"yes","by":"operator"}`)
	if got := cells(t, f.status(), "A")[5]; got != "—" {
		t.Errorf("Waiting for once the step is assigned again and the question answered: %q", got)
	}
}

func TestBoardViews_R2_AC7_Decisions(t *testing.T) {
	f := newFactory(t)
	f.item("C", "board-views", "board-views")
	f.item("A", "event-log", "event-log")
	for i := 0; i < 2; i++ {
		f.add("wf-orchestrator", "question.asked", "", `{"audience":"operator","blocking":true,"question":"q"}`)
	}
	f.now = start.Add(62 * time.Minute) // NFR5 bound
	f.add("wf-orchestrator", "question.asked", "A", `{"audience":"operator","blocking":true,"question":"q"}`)
	f.now = start.Add(75 * time.Minute) // NFR5 bound
	f.add("assistant", "question.answered", "", `{"number":3,"answer":"Take the first","by":"operator"}`)
	f.now = start.Add(80 * time.Minute) // NFR5 bound
	f.add("assistant", "decision", "C", `{"decision":"Keep the shapes","by":"operator"}`)
	equalLines(t, "Decisions", section(t, f.status(), "## Decisions"), []string{
		"- 2026-12-07 10:20 — C: Keep the shapes",
		"- 2026-12-07 10:15 — question 3 (asked 2026-12-07 10:02): Take the first (as recommended)",
	})
	f.add("assistant", "question.answered", "", `{"number":1,"answer":"No","by":"operator","changed":true}`)
	if got := section(t, f.status(), "## Decisions")[0]; got != "- 2026-12-07 10:21 — question 1 (asked 2026-12-07 09:02): No (changed)" {
		t.Errorf("a changed answer: %q", got)
	}
}

func TestBoardViews_R2_AC8_Questions(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	for i := 0; i < 4; i++ {
		f.add("wf-orchestrator", "question.asked", "", `{"audience":"assistant","blocking":false,"question":"small?"}`)
	}
	f.now = start.Add(62 * time.Minute) // NFR5 bound
	f.add("wf-orchestrator", "question.asked", "A", `{"audience":"operator","blocking":true,"question":"Which one?",`+
		`"options":["first","second"],"recommended":"first","reason":"it is simpler"}`)
	equalLines(t, "Blocking", section(t, f.status(), "### Blocking"), []string{
		"- **5** (2026-12-07 10:02, A) — for operator: Which one? Options: first; second. Recommended: first, because it is simpler.",
	})
	f.add("wf-orchestrator", "question.asked", "", `{"audience":"operator","blocking":false,"question":"Name?",`+
		`"default":"factory","risk":"none","waiting":"nothing","recommended":"factory"}`)
	nonBlocking := section(t, f.status(), "### Non-blocking")
	if len(nonBlocking) != 5 {
		t.Fatalf("non-blocking: %q", nonBlocking)
	}
	if want := "- **6** (2026-12-07 10:03) — for operator: Name? Recommended: factory. Decided by default: factory." +
		" Risk: none. Waiting behind it: nothing."; nonBlocking[0] != want {
		t.Errorf("highest number first, every field:\n%s\n%s", nonBlocking[0], want)
	}
	if !strings.HasPrefix(nonBlocking[4], "- **1** (") {
		t.Errorf("the lowest number is last: %q", nonBlocking[4])
	}
	f.add("assistant", "question.answered", "", `{"number":5,"answer":"first","by":"operator"}`)
	for _, line := range lines(f.status()) {
		if strings.HasPrefix(line, "- **5**") {
			t.Errorf("an answered question is still listed: %q", line)
		}
	}
}

// logLines returns the lines of the log of STATUS.md that are not quoted text.
func logLines(t *testing.T, status string) []string {
	t.Helper()
	var out []string
	for _, line := range section(t, status, "## Log") {
		if strings.HasPrefix(line, "- ") {
			out = append(out, line)
		}
	}
	return out
}

func TestBoardViews_R2_AC9_Log(t *testing.T) {
	t.Run("the fixture round", func(t *testing.T) {
		f := fixtureRound(t, false)
		var want []string
		for _, e := range f.events() {
			switch {
			case e.Type == "signal", e.Type == "finding.closed", e.Type == "finding.left", e.Type == "lock.run",
				e.Type == "note" && e.Item != nil:
				continue
			}
			at, err := time.Parse("2006-01-02T15:04:05.000Z", e.At)
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, "- "+at.Format("2006-01-02 15:04")+" — "+e.Actor+": ")
		}
		got := logLines(t, f.status())
		if len(got) != len(want) {
			t.Fatalf("%d log lines, want %d", len(got), len(want))
		}
		for i := range want {
			if !strings.HasPrefix(got[i], want[i]) {
				t.Errorf("line %d: %q does not start with %q", i, got[i], want[i])
			}
		}
	})
	t.Run("the summaries", func(t *testing.T) {
		f := newFactory(t)
		f.item("A", "event-log", "event-log")
		f.assign("A", "round0", "wf-reviewer", `"on":"design"`, commit(sha1))
		f.add("wf-reviewer", "step.paused", "A", `{"step":"round0",`+commit(sha2)+`}`)
		f.add("wf-reviewer", "step.blocked", "A", `{"step":"round0","reason":"no text"}`)
		f.add("wf-reviewer", "review.round", "A", `{"round":0,"on":"design",`+commit(sha1)+`,"findings":[]}`)
		f.add("assistant", "approval", "A", `{"feature":"event-log","phase":"requirements","walden":"ok",`+commit(sha1)+`}`)
		f.assign("A", "implementation", "wf-implementer")
		f.add("wf-implementer", "step.done", "A", `{"step":"implementation","commits":{"walden-factory":"`+sha2+`","walden":"`+sha1+`"}}`)
		f.assign("A", "delta", "wf-reviewer", `"on":"code"`)
		f.add("wf-reviewer", "review.round", "A", `{"round":2,"delta":true,"on":"code",`+commit(sha2)+`,"findings":[`+
			`{"severity":"nit","owner":"wf-implementer","title":"t","place":"p"}]}`)
		f.add("wf-orchestrator", "question.asked", "A", `{"audience":"operator","blocking":true,"question":"q"}`)
		f.add("assistant", "question.answered", "", `{"number":1,"answer":"a","by":"operator"}`)
		f.add("wf-orchestrator", "question.asked", "", `{"audience":"assistant","blocking":true,"question":"q"}`)
		f.add("assistant", "question.answered", "", `{"number":2,"answer":"a","by":"assistant"}`)
		f.add("assistant", "decision", "A", `{"decision":"d","by":"operator"}`)
		f.add("assistant", "decision", "", `{"decision":"d","by":"assistant"}`)
		f.add("wf-orchestrator", "merge.requested", "A",
			`{"repo":"walden-factory","branch":"event-log","commit":"`+sha1+`","against":"`+sha2+`"}`)
		f.add("assistant", "merge.done", "A", `{"repo":"walden-factory","commit":"`+sha3+`","tree":"`+tree+`","as_predicted":false}`)
		f.add("assistant", "delivery.preflight", "", `{"head":"`+sha1+`","outcome":"passed"}`)
		f.add("assistant", "delivery.pushed", "", `{"head":"`+sha1+`"}`)
		f.add("assistant", "delivery.opened", "", `{"head":"`+sha1+`","link":"https://example.test/pr/1"}`)
		f.add("assistant", "delivery.ci", "", `{"head":"`+sha1+`","outcome":"green","link":"https://example.test/ci"}`)
		f.add("assistant", "delivery.merged", "", `{"head":"`+sha2+`"}`)
		f.add("assistant", "agent.started", "", `{"name":"wf-spec","role":"spec","cli":"claude","model":"m","pane":"p1"}`)
		f.add("assistant", "agent.stopped", "", `{"name":"wf-spec"}`)
		f.add("wf-spec", "lock.incident", "", `{"resource":"wf-suite","incident":"a dead holder"}`)
		f.add("wf-spec", "note", "", "", "a thought")
		f.add("assistant", "round.hold", "", "")
		f.add("assistant", "round.resume", "", "")
		f.add("assistant", "round.closed", "", "")

		var got []string
		for _, line := range logLines(t, f.status()) {
			_, summary, found := strings.Cut(line[len("- 2026-12-07 09:00 — "):], ": ")
			if !found {
				t.Fatalf("no actor in %q", line)
			}
			got = append(got, summary)
		}
		equalLines(t, "summaries", got, []string{
			"log opened: round wf-fixture, factory 0.4.0",
			"A added: Item A",
			"A round0 on design to wf-reviewer @ walden-factory=66fed9d",
			"A round0 paused @ walden-factory=8e20abf",
			"A round0 blocked: no text",
			"A round 0 on design @ walden-factory=66fed9d: 0 blocker, 0 major, 0 minor, 0 nit",
			"A requirements approved @ walden-factory=66fed9d",
			"A implementation to wf-implementer",
			"A implementation done @ walden=66fed9d walden-factory=8e20abf",
			"A delta on code to wf-reviewer",
			"A round 2 delta on code @ walden-factory=8e20abf: 0 blocker, 0 major, 0 minor, 1 nit",
			"question 1 (A) for operator",
			"question 1 answered, decided by operator",
			"question 2 for assistant",
			"question 2 answered",
			"decision on A, by operator",
			"decision",
			"A ready: merge request of walden-factory @ 66fed9d against 8e20abf",
			"A merged in walden-factory as 1a2b3c4, tree 9f8e7d6, not as predicted",
			"preflight @ 66fed9d: passed",
			"pushed @ 66fed9d",
			"opened @ 66fed9d https://example.test/pr/1",
			"ci @ 66fed9d: green https://example.test/ci",
			"merged @ 8e20abf",
			"agent wf-spec started: spec, claude, m",
			"agent wf-spec stopped",
			"lock wf-suite: a dead holder",
			"note",
			"factory paused",
			"factory resumed",
			"round closed",
		})
	})
}

// The fields of a question stay below its log line, answered or not.
func TestBoardViews_R2_AC10_QuestionFields(t *testing.T) {
	f := newFactory(t)
	f.add("wf-orchestrator", "question.asked", "", `{"audience":"operator","blocking":true,`+
		`"question":"Was the factory paused overnight?","options":["yes","later"],"recommended":"yes",`+
		`"reason":"two readings"}`, "see the review")
	f.add("wf-orchestrator", "question.asked", "", `{"audience":"assistant","blocking":false,`+
		`"question":"Keep the old file?","default":"keep it","risk":"low","waiting":"the release"}`)
	want := []string{
		"- 2026-12-07 09:00 — wf-orchestrator: question 1 for operator",
		"> Was the &#102;actory paused overnight? Options: yes; later. Recommended: yes, because two readings.",
		"> see the review",
		"- 2026-12-07 09:01 — wf-orchestrator: question 2 for assistant",
		"> Keep the old file? Decided by default: keep it. Risk: low. Waiting behind it: the release.",
	}
	equalLines(t, "the log of the open questions", section(t, f.status(), "## Log")[1:], want)
	f.add("assistant", "question.answered", "", `{"number":1,"answer":"later","by":"operator","changed":true}`)
	f.add("assistant", "question.answered", "", `{"number":2,"answer":"keep it","by":"assistant"}`)
	got := section(t, f.status(), "## Log")[1:]
	if len(got) < len(want) {
		t.Fatalf("the log after the answers: %q", got)
	}
	equalLines(t, "the log after the answers", got[:len(want)], want)
}

func TestBoardViews_R2_AC10_LogText(t *testing.T) {
	f := newFactory(t)
	f.add("assistant", "round.hold", "", "", "weekly limit")
	got := section(t, f.status(), "## Log")
	equalLines(t, "Log", got[1:], []string{"- 2026-12-07 09:00 — assistant: factory paused", "> weekly limit"})
}

// The views take every fact of several events from the state function of the
// event log: they import nothing else of the module, and they fold no events of
// their own.
func TestBoardViews_NFR1_Imports(t *testing.T) {
	module := "github.com/andrearaponi/walden-agentic-factory/"
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	read, folds, applies := 0, 0, 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		read++
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			first, _, _ := strings.Cut(path, "/")
			if strings.Contains(first, ".") && path != module+"internal/board" && path != module+"internal/eventlog" {
				t.Errorf("%s imports %q", name, path)
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := selector.X.(*ast.Ident); !ok || pkg.Name != "board" {
				return true
			}
			switch selector.Sel.Name {
			case "Fold":
				folds++
				if len(call.Args) != 1 {
					t.Errorf("%s: board.Fold with %d arguments", name, len(call.Args))
				} else if arg, ok := call.Args[0].(*ast.Ident); !ok || arg.Name != "nil" {
					t.Errorf("%s: board.Fold of events: the walk starts from board.Fold(nil)", name)
				}
			case "Apply":
				applies++
			}
			return true
		})
	}
	if read == 0 || folds == 0 || applies == 0 {
		t.Fatalf("%d files read, %d calls of board.Fold, %d of board.Apply", read, folds, applies)
	}
}
