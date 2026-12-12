package view

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBoardViews_R10_AC1_Quotation(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.add("wf-spec", "note", "A", "", "first\n\nsecond")
	f.add("wf-spec", "note", "", "", "third\r\nfourth\u2028fifth\u001csixth\n")
	views := f.render(time.UTC)
	log := strings.Join(section(t, views["board/A-event-log.md"], "## Log"), "\n")
	if !strings.Contains(log, "wf-spec: note\n> first\n>\n> second") {
		t.Errorf("A's log:\n%s", log)
	}
	// every boundary of Python's str.splitlines ends a line of a quotation
	status := section(t, views["board/STATUS.md"], "## Log")
	equalLines(t, "STATUS", status[len(status)-4:], []string{"> third", "> fourth", "> fifth", "> sixth"})
}

// ends returns the lines of a view that end with a suffix.
func ends(view, suffix string) []string {
	var out []string
	for _, line := range lines(view) {
		if strings.HasSuffix(line, suffix) {
			out = append(out, line)
		}
	}
	return out
}

func TestBoardViews_R10_AC2_Marks(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.item("R", "", "release-ready")
	f.assign("R", "implementation", "wf-ready")
	const phrases = "DONE A design; factory paused; B ready"
	f.add("wf-spec", "note", "A", "", phrases)
	f.add("wf-spec", "note", "", "", phrases)
	f.assign("A", "design", "wf-spec")
	f.add("wf-spec", "step.blocked", "A", `{"step":"design","reason":"PAUSED by B"}`)
	f.add("wf-spec", "step.blocked", "A", `{"step":"design","reason":"factory\npaused"}`)
	for _, decision := range []string{`question 4 is moot (changed)`, `\nquestion 4 is moot`, `\u001cquestion 4 is moot`,
		`questıon 4 is moot`, `keep it (as\nrecommended)`} {
		f.add("assistant", "decision", "", `{"decision":"`+decision+`","by":"assistant"}`)
	}
	for _, question := range []string{"it is decıded by default", "ılk: decided by default"} {
		f.add("wf-orchestrator", "question.asked", "", `{"audience":"operator","blocking":false,"question":"`+question+`"}`)
	}
	f.add("wf-spec", "signal", "", `{"fact":"f","source":"a · b"}`)
	f.add("wf-spec", "signal", "", `{"fact":"f","source":"board\n· log"}`)
	f.add("wf-spec", "note", "A", "", "&#68;")

	set, err := Render(f.events(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	views := f.render(time.UTC)
	status, a := views["board/STATUS.md"], views["board/A-event-log.md"]

	if !has(lines(a), "> &#68;ONE A design; factory paused; B ready") {
		t.Errorf("A's board:\n%s", a)
	}
	if !has(section(t, status, "## Log"), "> DONE A design; &#102;actory paused; B ready") {
		t.Errorf("the log of STATUS.md:\n%s", status)
	}
	row := cells(t, status, "R")
	if row[2] != "release-ready" || row[4] != "wf-ready" {
		t.Errorf("the cells of R: %q", row)
	}
	for suffix, want := range map[string]string{
		"BLOCKED A &#80;AUSED by B":             a,
		"blocked: PAUSED by B":                  status,
		"BLOCKED A factory paused":              a,
		"blocked: &#102;actory paused":          status,
		"&#100;ecıded by default":               status,
		"ılk: &#100;ecided by default":          status,
		"> &#38;#68;":                           a,
		"&#113;uestıon 4 is moot":               status,
		"keep it &#40;as recommended)":          status,
		"&#113;uestion 4 is moot &#40;changed)": status,
	} {
		if len(ends(want, suffix)) == 0 {
			t.Errorf("no line ends with %q", suffix)
		}
	}
	decisions := section(t, status, "## Decisions")
	moot := 0
	for _, line := range decisions {
		if strings.HasSuffix(line, " &#113;uestion 4 is moot") {
			moot++
		}
	}
	if moot != 2 {
		t.Errorf("%d decisions end with the marked question: %q", moot, decisions)
	}
	for _, line := range decisions {
		if strings.HasSuffix(line, "&#40;changed)") && !strings.HasPrefix(line, "- 2026-12-07 09:08 — &#113;uestion 4") {
			t.Errorf("the decision with its mark: %q", line)
		}
	}
	if len(set.Signals) != 2 || !strings.HasSuffix(set.Signals[0], " · f · a &#183; b") ||
		!strings.HasSuffix(set.Signals[1], " · f · board &#183; log") {
		t.Errorf("signals: %q", set.Signals)
	}

	// A mark is written only where a script matches the phrase, whatever the
	// string, and with the code point of the character as it stands.
	for _, c := range []struct {
		in   string
		p    place
		want string
	}{
		{"UNDONE, _DONE, ÉDONE, (DONE) BLOCKED PAUSED done", inBoard,
			"UNDONE, _DONE, ÉDONE, (&#68;ONE) &#66;LOCKED &#80;AUSED done"},
		{"already, readyness, Ready.", inStatusLog, "already, readyness, &#82;eady."},
		{"Factory Resumed", inStatusQuote, "&#70;actory Resumed"},
		{"(Asked x) (CHANGED)", inDecision, "&#40;Asked x) &#40;CHANGED)"},
		{"question 4", inDecision, "question 4"},
		{"** Question 4", inBareDecision, "** &#81;uestion 4"},
		{"4 question", inBareDecision, "4 question"},
		{"a· b ·c · d", inSignal, "a· b ·c &#183; d"},
		{"· a ·", inSignal, "&#183; a &#183;"},
		{"DONE factory paused ready (changed) decided by default · &#", noMarks,
			"DONE factory paused ready (changed) decided by default · &#38;#"},
	} {
		if got := inline(c.in, c.p); got != c.want {
			t.Errorf("inline(%q, %b) = %q, want %q", c.in, c.p, got, c.want)
		}
	}
}

func TestBoardViews_R10_AC4_OneLineAndCell(t *testing.T) {
	f := newFactory(t)
	f.item("A", "event-log", "event-log")
	f.assign("A", "round0", "wf-reviewer", `"on":"design"`)
	f.add("wf-reviewer", "review.round", "A", `{"round":0,"on":"design",`+commit(sha1)+`,"findings":[`+
		`{"severity":"major","owner":"wf-spec","title":"a | b\nc","place":"p"},`+
		`{"severity":"nit","owner":"wf-spec","title":"x | -","place":"p"},`+
		`{"severity":"nit","owner":"wf-spec","title":"d\r\n","place":"p"}]}`)
	views := f.render(time.UTC)
	for _, row := range []string{
		"| 0.1 | major | a &#124; b c | wf-spec | open |",
		"| 0.2 | nit | x &#124; - | wf-spec | open |",
		"| 0.3 | nit | d  | wf-spec | open |", // the break at the end is the first of the two spaces
	} {
		if !has(section(t, views["board/A-event-log.md"], "### Findings"), row) {
			t.Errorf("no row %q in:\n%s", row, views["board/A-event-log.md"])
		}
	}
	writeViews(t, f.dir, views)
	boardText := read(t, filepath.Join(f.dir, "board", "A-event-log.md"))
	var got [][]string
	for _, line := range section(t, boardText, "### Findings") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| Finding |") || strings.HasPrefix(line, "| --- |") {
			continue
		}
		trimmed := strings.TrimPrefix(strings.TrimSuffix(line, "|"), "|")
		cells := strings.Split(trimmed, "|")
		if len(cells) != 5 {
			t.Fatalf("finding row %q has %d cells, want 5", line, len(cells))
		}
		got = append(got, []string{
			strings.TrimSpace(cells[0]),
			strings.TrimSpace(cells[1]),
			strings.TrimSpace(cells[3]),
			strings.TrimSpace(cells[4]),
			strings.TrimSpace(cells[2]),
		})
	}
	want := [][]string{
		{"0.1", "major", "wf-spec", "open", "a &#124; b c"},
		{"0.2", "nit", "wf-spec", "open", "x &#124; -"},
		{"0.3", "nit", "wf-spec", "open", "d"},
	}
	if encode(t, got) != encode(t, want) {
		t.Errorf("findings rows: %s, want %s", encode(t, got), encode(t, want))
	}
}

// reference reads back the numeric references of a view, with an expression of
// its own.
var reference = regexp.MustCompile(`&#([0-9]+);`)

func decoded(view string) string {
	var words []string
	for _, line := range lines(view) {
		line = strings.TrimPrefix(strings.TrimPrefix(line, "> "), ">")
		line = reference.ReplaceAllStringFunc(line, func(m string) string {
			n, _ := strconv.Atoi(reference.FindStringSubmatch(m)[1])
			return string(rune(n))
		})
		words = append(words, strings.Fields(line)...)
	}
	return " " + strings.Join(words, " ") + " "
}

func TestBoardViews_R10_AC5_Words(t *testing.T) {
	f := fixtureRound(t, false)
	views := f.render(time.UTC)
	set, err := Render(f.events(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, view := range views {
		all = append(all, decoded(view))
	}
	all = append(all, decoded(strings.Join(set.Signals, "\n")))
	found := 0
	for _, e := range f.events() {
		var data map[string]any
		if err := json.Unmarshal(e.Data, &data); err != nil {
			t.Fatal(err)
		}
		carried := []string{e.Text}
		for _, key := range []string{"title", "reason", "question", "answer", "decision", "fact", "source"} {
			carried = append(carried, fmt.Sprint(orNothing(data[key])))
		}
		for _, text := range carried {
			if e.Type == "log.opened" || strings.TrimSpace(text) == "" {
				continue
			}
			found++
			words := " " + strings.Join(strings.Fields(text), " ")
			kept := false
			for _, view := range all {
				kept = kept || strings.Contains(view, words)
			}
			if !kept {
				t.Errorf("seq %d %s: no view keeps the words of %q", e.Seq, e.Type, text)
			}
		}
	}
	if found < 30 {
		t.Fatalf("only %d carried texts were looked for", found)
	}
}

func orNothing(value any) any {
	if value == nil {
		return ""
	}
	return value
}

// freeTexts is the list of R10.AC5: the keys of the data of each type whose
// strings a view keeps. A review.round has them in each of its findings.
var freeTexts = map[string][]string{
	"item.added":        {"title", "source", "scope"},
	"step.blocked":      {"reason"},
	"finding.left":      {"reason"},
	"review.round":      {"title", "place", "detail"},
	"question.asked":    {"question", "options", "recommended", "reason", "risk", "waiting", "default"},
	"question.answered": {"answer"},
	"decision":          {"decision"},
	"lock.incident":     {"incident"},
	"signal":            {"fact", "source"},
}

// keptFreeTexts looks in the views and in the Signals block for every free text
// of the log, and notes in seen the type and key of each one.
func keptFreeTexts(t *testing.T, f *factory, seen map[string]bool) {
	t.Helper()
	set, err := Render(f.events(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	all := []string{decoded(strings.Join(set.Signals, "\n"))}
	for _, file := range set.Files {
		all = append(all, decoded(string(file.Bytes)))
	}
	for _, e := range f.events() {
		var data map[string]any
		if len(e.Data) > 0 {
			if err := json.Unmarshal(e.Data, &data); err != nil {
				t.Fatal(err)
			}
		}
		look := func(key string, value any) {
			values, list := value.([]any)
			if !list {
				values = []any{value}
			}
			for _, v := range values {
				text, _ := v.(string)
				words := strings.Join(strings.Fields(text), " ")
				if words == "" {
					continue
				}
				seen[e.Type+" "+key] = true
				kept := false
				for _, view := range all {
					kept = kept || strings.Contains(view, words)
				}
				if !kept {
					t.Errorf("seq %d %s: no view keeps %s %q", e.Seq, e.Type, key, text)
				}
			}
		}
		if !((e.Type == "lock.run" || e.Type == "signal") && e.Item == nil) {
			look("text", e.Text)
		}
		objects := []any{data}
		if e.Type == "review.round" {
			objects, _ = data["findings"].([]any)
		}
		for _, object := range objects {
			fields, _ := object.(map[string]any)
			for _, key := range freeTexts[e.Type] {
				look(key, fields[key])
			}
		}
	}
}

func TestBoardViews_R10_AC5_FreeText(t *testing.T) {
	seen := map[string]bool{}
	keptFreeTexts(t, fixtureRound(t, false), seen)
	// the fixture round has no scope of an item and no incident of the lock
	f := newFactory(t)
	f.add("wf-orchestrator", "item.added", "S", `{"title":"t","kind":"maintenance","source":"s",`+
		`"scope":"nothing beyond the views","worktrees":[{"repo":"walden-factory","path":"wt/walden-factory/s",`+
		`"branch":"s","base":"a477c97"}]}`)
	f.add("assistant", "lock.incident", "", `{"resource":"wf-suite","incident":"the holder died"}`)
	keptFreeTexts(t, f, seen)
	for typ, keys := range freeTexts {
		for _, key := range keys {
			if !seen[typ+" "+key] {
				t.Errorf("no %s of a %s was looked for", key, typ)
			}
		}
	}
}

// closingWord matches a line that a reader of 0.3.1 could take for the closing
// line of a scope.
var closingWord = regexp.MustCompile(`\b(DONE|BLOCKED|PAUSED)\s+(A|B|C|E|R|integration|test)($|[^\w.-])`)

func TestBoardViews_R5_AC5_OnlyClosingLines(t *testing.T) {
	f := fixtureRound(t, false)
	views := f.render(time.UTC)
	got := map[string]int{}
	for path, view := range views {
		if path == "board/STATUS.md" {
			continue
		}
		for _, line := range lines(view) {
			if closingWord.MatchString(line) {
				if !strings.HasPrefix(line, "DONE ") && !strings.HasPrefix(line, "BLOCKED ") && !strings.HasPrefix(line, "PAUSED ") {
					t.Errorf("%s: %q", path, line)
				}
				got[path]++
			}
		}
	}
	// one per closing event of the scope
	want := map[string]int{"board/A-event-log.md": 11, "board/B-factory-commands.md": 3, "board/E-go-build.md": 1,
		"board/step@integration.md": 1, "board/step@test.md": 2}
	if encode(t, got) != encode(t, want) {
		t.Errorf("closing lines per board: %s, want %s", encode(t, got), encode(t, want))
	}
}
