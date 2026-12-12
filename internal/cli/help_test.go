package cli

import (
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

func TestCommands_R10_AC6_NoOtherPrompt(t *testing.T) {
	f := newFixture(t)
	dir := f.itemA()
	integration := f.worktree("walden-factory", "_integration")
	f.addItem("C", "board-views", "board-views", "walden-factory")
	quiet := func(pane string, words ...string) {
		t.Helper()
		f.ok(pane, words...)
		if got := f.herdr.Sent(); len(got) != 0 {
			t.Fatalf("%v sent %q", words, got)
		}
	}
	quiet(pOrch, "item", "add", "B", "--title", "t", "--kind", "maintenance", "--source", "s",
		"--worktree", "walden-factory=wt/walden-factory/b")
	quiet(pSpec, "note", "A", "--text", "x")
	quiet(pSpec, "signal", "a fact", "--source", "s")
	f.assigned("A", "wf-spec", "design", "")
	quiet(pSpec, "blocked", "A", "--reason", "x")
	quiet(pSpec, "paused", "A", "--text", "x")
	quiet(pSpec, "done", "A", "--step", "design")
	f.assigned("A", "wf-reviewer", "round0", "design")
	quiet(pRev, submit(f.roundFile(round(0, f.head(dir), finding("blocker", "One"))), "A")...)
	quiet(pRev, "finding", "leave", "A", "0.1", "--reason", "x")
	quiet(pOrch, "ask", "--approval", "A", "design")
	quiet(noPane, "decide", "--item", "C", "--text", "drop it")
	quiet(pOrch, "drop", "C", "--decision", strconv.FormatInt(f.seq(), 10))
	quiet(noPane, "hold", "--text", "x")
	quiet(noPane, "resume")
	quiet(pOrch, "merge", "request", "A")
	f.commit(dir, "a.txt", "a\n")
	quiet(pOrch, "merge", "request", "A")
	f.mergeInto(integration, f.head(dir))
	quiet(noPane, "merge", "done", "A")
	quiet(noPane, "delivery", "merged", f.head(integration))
}

func TestCommands_R11_AC3_UnknownItem(t *testing.T) {
	f := newFixture(t)
	f.addItem("A", "event-log", "event-log", "walden-factory")
	f.addItem("B", "factory-commands", "factory-commands", "walden-factory")
	f.addItem("E", "", "go-build", "walden-factory")
	f.refused(pSpec, args("show Z"), "Z", "A, B, E", "next: factory help spec")
	// A command that only reads does not resolve the actor: for a pane that
	// no row names, that would ask Herdr.
	f.refused("w9:p9", args("show Z"), "next: factory --help")
	f.refused(noPane, args("show Z"), "next: factory help assistant")
	f.ok("w9:p9", args("show A")...)
	if got := f.herdr.Calls(); len(got) != 0 {
		t.Fatalf("a read asked Herdr: %v", got)
	}
	f.write(f.at("board", "events.jsonl"), "not a log\n")
	f.refused(pSpec, args("show A"), "next: factory log verify")
}

// listed are the commands that `factory help <role>` names, in its order, with
// the line of each and its example.
func listed(t *testing.T, f *fixture, role string) (names []string, usage, example map[string]string) {
	t.Helper()
	r := f.ok(noPane, "help", role)
	usage, example = map[string]string{}, map[string]string{}
	name := ""
	for _, line := range strings.Split(strings.TrimSpace(r.stdout), "\n") {
		if call, found := strings.CutPrefix(line, "  example: "); found {
			example[name] = call
			continue
		}
		words := strings.Fields(line)
		if len(words) < 2 || words[0] != "factory" {
			t.Fatalf("help %s: line %q", role, line)
		}
		var parts []string
		for _, w := range words[1:] {
			if strings.ContainsAny(w[:1], "<[(-") {
				break
			}
			parts = append(parts, w)
		}
		name = strings.Join(parts, " ")
		names = append(names, name)
		usage[name] = line
	}
	return names, usage, example
}

// words splits a line as a shell would, for lines with double quotes only.
func words(line string) []string {
	var all []string
	var word strings.Builder
	quoted := false
	for _, r := range line + " " {
		switch {
		case r == '"':
			quoted = !quoted
		case r == ' ' && !quoted:
			if word.Len() > 0 {
				all = append(all, word.String())
				word.Reset()
			}
		default:
			word.WriteRune(r)
		}
	}
	return all
}

func TestCommands_R11_AC4_HelpWithExamples(t *testing.T) {
	f := newFixture(t)
	names, usage, example := listed(t, f, "reviewer")
	if !contains(names, "review submit") || contains(names, "assign") {
		t.Fatalf("reviewer: %v", names)
	}
	if !strings.HasPrefix(usage["paused"], "factory paused <item>") ||
		strings.Contains(usage["paused"]+example["paused"], "--commit") {
		t.Errorf("paused of a reviewer: %q, %q", usage["paused"], example["paused"])
	}

	_, usage, example = listed(t, f, "tester")
	for _, name := range []string{"done", "blocked", "paused"} {
		if !strings.HasPrefix(usage[name], "factory "+name+" --step test") ||
			!strings.HasPrefix(example[name], "factory "+name+" --step test") {
			t.Errorf("%s of a tester: %q, %q", name, usage[name], example[name])
		}
	}
	if got := example["done"]; got != `factory done --step test --text "3/0/1"` {
		t.Errorf("done of a tester: %q", got)
	}

	// Every command has an example of its own, with options that it takes.
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester", "assistant"} {
		names, _, example := listed(t, f, role)
		for _, name := range names {
			if !strings.HasPrefix(example[name], "factory "+name) {
				t.Fatalf("%s, %s: example %q", role, name, example[name])
			}
			toks := words(example[name])[1:]
			dash := -1
			for i, tok := range toks {
				if tok == "--" {
					dash = i
					break
				}
			}
			if dash >= 0 {
				withHelp := make([]string, 0, len(toks)+1)
				withHelp = append(withHelp, toks[:dash]...)
				withHelp = append(withHelp, "--help")
				withHelp = append(withHelp, toks[dash:]...)
				f.ok(noPane, withHelp...)
			} else {
				f.ok(noPane, append(toks, "--help")...)
			}
		}
	}
}

func TestCommands_R11_AC5_OnlyWhatTheRoleMayRun(t *testing.T) {
	f := newFixture(t)
	agent := []string{"done", "blocked", "paused", "note", "signal", "inbox", "wait", "show", "status", "view", "metrics", "preflight", "validate-ci", "lock", "agents list", "help"}
	wantByRole := map[string][]string{
		"orchestrator": {"item add", "assign", "done", "blocked", "paused", "note", "signal", "finding leave",
			"ask", "drop", "hold", "resume", "merge request", "inbox", "wait", "show", "status", "view", "metrics", "preflight", "validate-ci", "lock",
			"worktree main", "worktree add", "worktree integration", "worktree list", "notify", "agents list", "help"},
		"spec":        {"done", "blocked", "paused", "note", "signal", "approve", "inbox", "wait", "show", "status", "view", "metrics", "preflight", "validate-ci", "lock", "agents list", "help"},
		"implementer": agent,
		"reviewer": {"done", "blocked", "paused", "note", "signal", "review submit", "finding leave",
			"inbox", "wait", "show", "status", "view", "metrics", "preflight", "validate-ci", "lock", "agents list", "help"},
		"tester": agent,
		"assistant": {"note", "signal", "answer", "decide", "hold", "resume", "approve", "merge done",
			"delivery merged", "inbox", "wait", "show", "status", "view", "metrics", "preflight", "validate-ci", "lock", "close",
			"worktree main", "worktree add", "worktree integration", "worktree list", "notify",
			"agents up", "agents add", "agents remove", "agents list", "agents kinds", "init", "help"},
	}
	// known is the set of commands present in 0.6.0 (including log verify and
	// version, which have no role and must never appear in factory help).
	// Commands registered later in their own files are checked below against
	// their declared Roles without editing this test.
	known := map[string]bool{"log verify": true, "version": true}
	for _, list := range wantByRole {
		for _, name := range list {
			known[name] = true
		}
	}
	for role, want := range wantByRole {
		got, _, _ := listed(t, f, role)
		var gotKnown []string
		for _, name := range got {
			if known[name] {
				gotKnown = append(gotKnown, name)
			}
		}
		if !reflect.DeepEqual(gotKnown, want) {
			t.Errorf("%s:\n%v\nwant\n%v", role, gotKnown, want)
		}
		for _, c := range commands {
			name := commandName(c)
			inHelp := contains(got, name)
			if inHelp != admitsRoles(c.Roles, role) {
				t.Errorf("%s, %q: listed=%v, admits=%v", role, name, inHelp, admitsRoles(c.Roles, role))
			}
		}
	}
}

func TestCommands_R11_AC6_UnknownRole(t *testing.T) {
	f := newFixture(t)
	for _, call := range []string{"help operator", "help"} {
		f.wrong(noPane, args(call), "orchestrator", "spec", "implementer", "reviewer", "tester", "assistant")
	}
}

func TestCommands_R11_AC8_ShowArguments(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	for _, call := range []string{"show A --step test", "show --step design", "show"} {
		f.wrong(noPane, args(call), "integration", "test", "usage: factory show")
	}
}

func TestCommands_R11_AC8_ShowNamesVerify(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	for _, call := range []string{"show A --step verify", "show --step design", "show"} {
		f.wrong(noPane, args(call), "integration", "test", "verify", "usage: factory show")
	}
	out := f.ok(noPane, "show", "--help").stdout
	want := "usage: factory show (<item> | --step <integration|test|verify>)"
	if !strings.Contains(out, want) {
		t.Errorf("show --help:\n%s\nwant substring %q", out, want)
	}
}

func TestCommands_R12_AC2_TheCommandToRunInstead(t *testing.T) {
	f := newFixture(t)
	f.herdr.List = []herdr.Agent{{Name: "wf4-reviewer", PaneID: "w9:p9"}}
	dir := f.itemA()
	integration := f.worktree("walden-factory", "_integration")
	f.specify(dir)
	f.addItem("C", "board-views", "board-views", "walden-factory")
	f.addItem("E", "", "go-build", "walden-factory")
	f.worktree("walden-factory", "two")
	f.worktree("walden", "two")
	f.addItem("M", "two", "two", "walden-factory", "walden")
	f.assigned("A", "wf-reviewer", "round0", "design")
	f.assigned("M", "wf-spec", "design", "")
	f.asked("C", "operator", true, "Drop C?")
	if err := f.mkdir("wt", "walden-factory", "plain"); err != nil {
		t.Fatal(err)
	}
	add := func(path string) []string {
		return []string{"item", "add", "Z", "--title", "t", "--kind", "feature", "--source", "s",
			"--worktree", "walden-factory=" + path}
	}
	head := f.head(dir)
	file := func(name string, content map[string]any) string {
		path := f.roundFile(content)
		return f.file(name, readFile(t, path))
	}
	absent := file("absent.json", round(0, "0123abc"))
	withCounts := round(0, head)
	withCounts["counts"] = 1
	counts := file("counts.json", withCounts)
	owner := finding("minor", "One")
	owner["owner"] = "nobody"
	owned := file("owner.json", round(0, head, owner))
	closing := round(0, head)
	closing["closes"] = []string{"0.9"}
	closes := file("closes.json", closing)
	good := file("good.json", round(0, head))
	numbered := f.file("number.json", `{"audience":"operator","blocking":true,"question":"?","number":3}`)

	for _, c := range []struct {
		criterion, pane string
		call            []string
		next            string
	}{
		{"R1.AC4", pOrch, args("answer 1 --text x --by operator"), "factory help orchestrator"},
		{"R1.AC6", "w9:p9", args("note --text x"), "factory --help"},
		{"R2.AC1", pRev, add("wt/walden-factory/z"), "factory help reviewer"},
		{"R2.AC2", pImpl, args("done A --step round0"), "factory show A"},
		{"R2.AC3", pOrch, submit(good, "A"), "factory help orchestrator"},
		{"R2.AC4", pImpl, args("approve A design"), "factory help implementer"},
		{"R2.AC5", pRev, args("hold --text x"), "factory help reviewer"},
		{"R2.AC7", pRev, args("done A --step round0"), "factory review submit"},
		{"R2.AC8", pSpec, args("done M --step tasks"), "factory show M"},
		{"R2.AC9", pSpec, args("finding leave A 0.1 --reason x"), "factory help spec"},
		{"R3.AC1", pSpec, args("done M --step design --commit walden=0123abc"), "factory show M"},
		{"R3.AC2", pRev, submit(absent, "A"), "factory show A"},
		{"R3.AC3", pOrch, add("wt/walden-factory/plain"), "factory item add --help"},
		{"R3.AC6", pOrch, add("wt/walden-factory/_integration"), "factory item add --help"},
		{"R3.AC7", pOrch, args("assign C --to wf-spec --step requirements"), "factory show C"},
		{"R3.AC8", pSpec, args("done M --step design --commit 0123abc"), "factory show M"},
		{"R3.AC9", pOrch, add("../z"), "factory item add --help"},
		{"R4.AC1", pOrch, []string{"item", "add", "A", "--title", "t", "--kind", "feature", "--source", "s",
			"--worktree", "walden-factory=wt/walden-factory/z"}, "factory show A"},
		{"R4.AC4", pOrch, args("assign A --to nobody --step design"), "factory show A"},
		{"R4.AC14", pOrch, args("drop C --question 1"), "factory show C"},
		{"R4.AC15", pOrch, args("assign A --to wf-tester --step test"), "factory show A"},
		{"R5.AC5 round", pRev, submit(f.file("broken.json", "{"), "A"), "factory review submit --help"},
		{"R5.AC5 question", pOrch, []string{"ask", "--file", f.file("broken2.json", "{")}, "factory ask --help"},
		{"R6.AC2", pRev, submit(counts, "A"), "factory review submit --help"},
		{"R6.AC3", pRev, submit(owned, "A"), "factory review submit --help"},
		{"R6.AC4", pRev, submit(closes, "A"), "factory review submit --help"},
		{"R7.AC3", pOrch, args("ask --approval E design"), "factory show E"},
		{"R7.AC5", noPane, args("answer 99 --text x"), "factory help assistant"},
		{"R7.AC7", pOrch, []string{"ask", "--file", numbered}, "factory ask --help"},
		{"R8.AC3", noPane, args("approve A design"), "factory show A"},
		{"R8 no item", noPane, []string{"approve", "", "design"}, "factory help assistant"},
		{"R9.AC5", noPane, args("merge done A"), "factory show A"},
		{"R9 no item", pOrch, []string{"merge", "request", ""}, "factory help orchestrator"},
		{"R11.AC3", noPane, args("show Z"), "factory help assistant"},
		{"R12.AC1", pSpec, args("note Z --text x"), "factory help spec"},
		{"R13.AC2", noPane, args("resume"), "factory help assistant"},
	} {
		r := f.refused(c.pane, c.call)
		if !strings.HasSuffix(r.stderr, "\nnext: "+c.next+"\n") {
			t.Errorf("%s, %v:\n%swant next: %s", c.criterion, c.call, r.stderr, c.next)
		}
	}

	// Whoever holds a review step and is no reviewer is not sent to submit it.
	f.assigned("A", "wf-spec", "review", "code")
	r := f.refused(pSpec, args("done A --step review"), "factory review submit")
	if !strings.HasSuffix(r.stderr, "\nnext: factory show A\n") {
		t.Errorf("stderr %q", r.stderr)
	}
	// A conflict and an integration worktree that is missing.
	f.commit(dir, "CHANGELOG.md", "# Changelog\n\n- of the item\n")
	f.commit(integration, "CHANGELOG.md", "# Changelog\n\n- of another\n")
	for _, c := range []struct {
		call []string
		next string
	}{
		{args("merge request A"), "factory show A"},
		{args("merge request M"), "factory show M"},
	} {
		if r := f.refused(pOrch, c.call); !strings.HasSuffix(r.stderr, "\nnext: "+c.next+"\n") {
			t.Errorf("%v: %q", c.call, r.stderr)
		}
	}
	refusalsOfApprovals(t)
}

// refusalsOfApprovals are the rows of R12.AC2 that need a state of their own:
// the refusals of an approval, and a call that fails after its first write.
func refusalsOfApprovals(t *testing.T) {
	t.Helper()
	// read is item A, specified, with a clean round 0 of the design.
	read := func(t *testing.T) (*fixture, string) {
		f, dir := approvable(t)
		f.readRound("design", at(f.head(dir)))
		return f, dir
	}
	for _, c := range []struct {
		criterion string
		state     func(t *testing.T) *fixture
		says      string // what tells this refusal from another
	}{
		{"R8.AC1", func(t *testing.T) *fixture {
			f := newFixture(t)
			f.worktree("walden-factory", "_integration")
			f.addItem("A", feature, "_integration", "walden-factory")
			return f
		}, "not the worktree of an item"},
		{"R8.AC4", func(t *testing.T) *fixture {
			f, dir := read(t)
			f.readRound("design", at(f.head(dir)), "major")
			return f
		}, "1 major"},
		{"R8.AC5", func(t *testing.T) *fixture {
			f, dir := read(t)
			replaceIn(f, spec(dir, "design.md"), "The design.md.", "Another sentence.")
			return f
		}, "not committed"},
		{"R8.AC6", func(t *testing.T) *fixture {
			f, dir := read(t)
			replaceIn(f, spec(dir, "design.md"), "The design.md.", "Another sentence.")
			f.gitIn(dir, "commit", "-q", "-a", "-m", "change")
			return f
		}, "changed after round 0"},
		{"R8.AC9", func(t *testing.T) *fixture {
			f, dir := read(t)
			f.walden.Refuses = map[string]error{dir: errors.New("no proof")}
			return f
		}, "Walden did not approve"},
		{"R8.AC12", func(t *testing.T) *fixture {
			f, _ := approvable(t)
			f.readRound("design", at("0123abc"))
			return f
		}, "which round 0 names"},
		{"R8.AC15", func(t *testing.T) *fixture {
			f := newFixture(t)
			f.put("wf-orchestrator", "item.added", "A", map[string]any{"title": "t", "kind": "feature", "source": "s",
				"feature": feature, "worktrees": []any{map[string]any{"repo": "walden-factory", "path": "../outside",
					"branch": "main", "base": "origin/main"}}}, "")
			return f
		}, "of this factory"},
	} {
		f := c.state(t)
		r := f.refused(noPane, args("approve A design"), c.says)
		if !strings.HasSuffix(r.stderr, "\nnext: factory show A\n") {
			t.Errorf("%s:\n%swant next: factory show A", c.criterion, r.stderr)
		}
	}

	f, first, second := both(t)
	f.worktree("walden-factory", "_integration")
	f.worktree("walden", "_integration")
	f.commit(first, "a.txt", "a\n")
	f.commit(second, "b.txt", "b\n")
	left := 1
	testHook = func(c *Context) { c.log = failingLog{appender: c.log, left: &left} }
	defer func() { testHook = nil }()
	r := f.run(pOrch, "merge", "request", "A")
	if r.code != 1 || !strings.HasSuffix(r.stderr, "\nnext: factory merge request A\n") {
		t.Errorf("R12.AC5: exit %d\n%s", r.code, r.stderr)
	}
}

func TestCommands_R12_AC3_Help(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	all := []string{"item add", "assign", "done", "blocked", "paused", "note", "signal", "review submit",
		"finding leave", "ask", "answer", "decide", "drop", "hold", "resume", "approve", "merge request",
		"merge done", "delivery merged", "show", "help"}
	if len(all) != 21 {
		t.Fatalf("%d commands", len(all))
	}
	before := f.logBytes()
	for _, name := range all {
		r := f.ok(pRev, append(args(name), "--help")...)
		if !strings.HasPrefix(r.stdout, "usage: factory "+name) {
			t.Errorf("%s --help: %q", name, r.stdout)
		}
	}
	if f.logBytes() != before {
		t.Error("the log grew")
	}
}

func (f *fixture) mkdir(parts ...string) error { return os.MkdirAll(f.at(parts...), 0o755) }

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestCommands_R12_AC2_NotTheHolder(t *testing.T) {
	f, dir := reviewing(t)
	second := f.secondReviewer()
	r := f.refused(second, submit(f.roundFile(round(0, f.head(dir))), "A"), "wf-reviewer holds")
	if !strings.HasSuffix(r.stderr, "\nnext: factory show A\n") {
		t.Errorf("stderr %q", r.stderr)
	}
}
