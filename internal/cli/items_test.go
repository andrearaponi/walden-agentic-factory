package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func args(line string) []string { return strings.Fields(line) }

func TestCommands_R2_AC2_OnlyTheHolderCloses(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.assigned("A", "wf-spec", "design", "")

	for _, call := range [][]string{args("done A --step design"), args("blocked A --reason x"), args("paused A --text x")} {
		f.refused(pImpl, call, "wf-implementer", "next: factory show A")
		f.refused(noPane, call)
	}
	f.ok(pSpec, args("done A --step design")...)
	wantEvent(t, f.last(), "step.done", "wf-spec", "A", `{"step":"design"}`)
	// Once the step is closed nobody holds it.
	f.refused(pSpec, args("done A --step design"))

	f.worktree("walden-factory", "_integration")
	f.assigned("", "wf-tester", "test", "")
	f.refused(pSpec, args("done --step test"), "next: factory show --step test")
	f.ok(pTester, args("done --step test")...)
	wantEvent(t, f.last(), "step.done", "wf-tester", "", `{"step":"test"}`)
}

func TestCommands_R2_AC2_IntegrationHolder(t *testing.T) {
	f := newFixture(t)
	f.worktree("walden-factory", "_integration")
	f.assigned("", "wf-implementer", "integration", "")

	f.refused(pSpec, args("done --step integration"), "wf-spec", "next: factory show --step integration")
	f.refused(noPane, args("done --step integration"))
	f.ok(pImpl, args("done --step integration")...)
	wantEvent(t, f.last(), "step.done", "wf-implementer", "", `{"step":"integration"}`)
	f.refused(pImpl, args("done --step integration"))
}

func TestCommands_R2_AC2_VerifyHolder(t *testing.T) {
	f := newFixture(t)
	f.worktree("walden-factory", "_integration")
	f.assigned("", "wf-implementer", "verify", "")

	f.refused(pSpec, args("done --step verify"), "wf-spec", "next: factory show --step verify")
	f.refused(noPane, args("done --step verify"))
	f.ok(pImpl, args("done --step verify")...)
	wantEvent(t, f.last(), "step.done", "wf-implementer", "", `{"step":"verify"}`)
	f.refused(pImpl, args("done --step verify"))
}

func TestCommands_R2_AC7_ReviewStepNeedsARound(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.assigned("A", "wf-reviewer", "round0", "design")
	f.refused(pRev, args("done A --step round0"), "factory review submit", "next: factory review submit")
}

func TestCommands_R2_AC7_DoneIntegration(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.worktree("walden-factory", "_integration")

	for _, c := range []struct{ step, on string }{
		{"round0", "design"},
		{"review", ""},
		{"delta", ""},
	} {
		f.assigned("A", "wf-reviewer", c.step, c.on)
		f.refused(pRev, []string{"done", "A", "--step", c.step}, "factory review submit", "next: factory review submit")
	}

	f.assigned("", "wf-implementer", "integration", "")
	f.ok(pImpl, args("done --step integration")...)
	wantEvent(t, f.last(), "step.done", "wf-implementer", "", `{"step":"integration"}`)

	f.assigned("", "wf-reviewer", "integration", "")
	f.ok(pRev, args("done --step integration")...)
	wantEvent(t, f.last(), "step.done", "wf-reviewer", "", `{"step":"integration"}`)
}

func TestCommands_R2_AC7_DoneVerify(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.worktree("walden-factory", "_integration")

	for _, c := range []struct{ step, on string }{
		{"round0", "design"},
		{"review", ""},
		{"delta", ""},
	} {
		f.assigned("A", "wf-reviewer", c.step, c.on)
		f.refused(pRev, []string{"done", "A", "--step", c.step}, "factory review submit", "next: factory review submit")
	}

	f.assigned("", "wf-implementer", "verify", "")
	f.ok(pImpl, args("done --step verify")...)
	wantEvent(t, f.last(), "step.done", "wf-implementer", "", `{"step":"verify"}`)

	f.assigned("", "wf-reviewer", "verify", "")
	f.ok(pRev, args("done --step verify")...)
	wantEvent(t, f.last(), "step.done", "wf-reviewer", "", `{"step":"verify"}`)
}

func TestCommands_R2_AC8_AnotherStep(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.assigned("A", "wf-spec", "design", "")
	for _, call := range []string{"done A --step tasks", "blocked A --step tasks --reason x", "paused A --step tasks --text x"} {
		f.refused(pSpec, args(call), "design", "next: factory show A")
	}
}

func TestCommands_R3_AC1_CommitsOfAScope(t *testing.T) {
	f := newFixture(t)
	dir := f.itemA()
	f.assigned("A", "wf-spec", "design", "")
	for _, call := range []string{"done A --step design --commit 0123abc", "paused A --commit 0123abc --text x"} {
		f.refused(pSpec, args(call), "0123abc", "next: factory show A")
	}
	f.refused(pOrch, args("assign A --to wf-spec --step design --commit 0123abc"), "0123abc")
	f.ok(pSpec, "done", "A", "--step", "design", "--commit", f.head(dir))
	wantEvent(t, f.last(), "step.done", "wf-spec", "A", `{"step":"design","commits":{"walden-factory":"`+f.head(dir)+`"}}`)

	// The item worktree and _integration share their objects, so only the
	// history tells whether an item commit is integrated.
	integration := f.worktree("walden-factory", "_integration")
	older := f.head(integration)
	head := f.commit(integration, "merged.txt", "merged\n")
	unmerged := f.commit(dir, "item.txt", "not merged\n")
	f.gitIn(integration, "cat-file", "-e", unmerged)

	f.refused(pOrch, []string{"assign", "--to", "wf-reviewer", "--step", "integration", "--commit", "0123abc"}, "0123abc")
	f.refused(pOrch, []string{"assign", "--to", "wf-reviewer", "--step", "integration", "--commit", unmerged}, unmerged)
	for _, commit := range []string{head, older} {
		f.ok(pOrch, "assign", "--to", "wf-reviewer", "--step", "integration", "--commit", commit)
		wantEvent(t, f.last(), "item.assigned", "wf-orchestrator", "",
			`{"to":"wf-reviewer","step":"integration","commits":{"walden-factory":"`+commit+`"}}`)
	}
	f.refused(pRev, []string{"paused", "--step", "integration", "--text", "x", "--commit", unmerged}, unmerged)
	f.ok(pRev, "paused", "--step", "integration", "--text", "x", "--commit", older[:7])
	wantEvent(t, f.last(), "step.paused", "wf-reviewer", "",
		`{"step":"integration","commits":{"walden-factory":"`+older+`"}}`)

	f.ok(pOrch, "assign", "--to", "wf-tester", "--step", "test")
	f.refused(pTester, []string{"done", "--step", "test", "--commit", unmerged}, unmerged)
	f.ok(pTester, "done", "--step", "test", "--commit", head)
	wantType(t, f, "step.done")
}

func TestCommands_R3_AC1_DoneIntegrationCommits(t *testing.T) {
	f := newFixture(t)
	dir := f.itemA()
	integration := f.worktree("walden-factory", "_integration")
	older := f.head(integration)
	head := f.commit(integration, "merged.txt", "merged\n")
	unmerged := f.commit(dir, "item.txt", "not merged\n")
	f.gitIn(integration, "cat-file", "-e", unmerged)

	f.assigned("", "wf-implementer", "integration", "")
	f.refused(pImpl, []string{"done", "--step", "integration", "--commit", "0123abc"},
		"0123abc", "next: factory show --step integration")
	f.refused(pImpl, []string{"done", "--step", "integration", "--commit", unmerged},
		unmerged, "next: factory show --step integration")

	f.ok(pImpl, "done", "--step", "integration", "--commit", head[:7])
	wantEvent(t, f.last(), "step.done", "wf-implementer", "",
		`{"step":"integration","commits":{"walden-factory":"`+head+`"}}`)

	f.assigned("", "wf-implementer", "integration", "")
	f.ok(pImpl, "done", "--step", "integration", "--commit", older[:7])
	wantEvent(t, f.last(), "step.done", "wf-implementer", "",
		`{"step":"integration","commits":{"walden-factory":"`+older+`"}}`)
}

func TestCommands_R3_AC1_VerifyCommits(t *testing.T) {
	f := newFixture(t)
	dir := f.itemA()
	integration := f.worktree("walden-factory", "_integration")
	older := f.head(integration)
	head := f.commit(integration, "merged.txt", "merged\n")
	unmerged := f.commit(dir, "item.txt", "not merged\n")
	f.gitIn(integration, "cat-file", "-e", unmerged)

	relDir := f.at("wt", "walden-factory", "release-wf-r9")
	f.gitIn(integration, "worktree", "add", "-q", "-b", "release-wf-r9", relDir, head)
	release := f.commit(relDir, "release.txt", "release\n")
	f.gitIn(integration, "cat-file", "-e", release)

	// assign on verify accepts _integration HEAD and release-branch descendants,
	// and refuses unknown, unmerged, and older commits.
	for _, bad := range []string{"0123abc", unmerged, older} {
		f.refused(pOrch, []string{"assign", "--to", "wf-implementer", "--step", "verify", "--commit", bad},
			bad, "next: factory show --step verify")
	}
	for _, good := range []string{head, release} {
		f.ok(pOrch, "assign", "--to", "wf-implementer", "--step", "verify", "--commit", good[:7])
		wantEvent(t, f.last(), "item.assigned", "wf-orchestrator", "",
			`{"to":"wf-implementer","step":"verify","commits":{"walden-factory":"`+good+`"}}`)
	}

	// paused on verify enforces the same ancestry rule.
	for _, bad := range []string{"0123abc", unmerged, older} {
		f.refused(pImpl, []string{"paused", "--step", "verify", "--text", "hold", "--commit", bad},
			bad, "next: factory show --step verify")
	}
	for _, good := range []string{head, release} {
		f.ok(pImpl, "paused", "--step", "verify", "--text", "hold", "--commit", good[:7])
		wantEvent(t, f.last(), "step.paused", "wf-implementer", "",
			`{"step":"verify","commits":{"walden-factory":"`+good+`"}}`)
	}

	// done on verify enforces the same ancestry rule.
	for _, bad := range []string{"0123abc", unmerged, older} {
		f.refused(pImpl, []string{"done", "--step", "verify", "--commit", bad},
			bad, "next: factory show --step verify")
	}
	f.ok(pImpl, "done", "--step", "verify", "--commit", head[:7])
	wantEvent(t, f.last(), "step.done", "wf-implementer", "",
		`{"step":"verify","commits":{"walden-factory":"`+head+`"}}`)

	f.assigned("", "wf-implementer", "verify", "")
	f.ok(pImpl, "done", "--step", "verify", "--commit", release[:7])
	wantEvent(t, f.last(), "step.done", "wf-implementer", "",
		`{"step":"verify","commits":{"walden-factory":"`+release+`"}}`)

	// review submit with no item targets integration and still refuses release commits.
	f.assigned("", "wf-reviewer", "integration", "")
	whole := round(1, release)
	whole["on"] = "code"
	f.refused(pRev, submit(f.roundFile(whole)), release, "next: factory show --step integration")
}

func TestCommands_R3_AC3_WorktreeThatIsNotOne(t *testing.T) {
	f := newFixture(t)
	if err := os.MkdirAll(f.at("wt", "walden-factory", "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	add := func(id, name string) []string {
		return []string{"item", "add", id, "--title", "t", "--kind", "maintenance", "--source", "s",
			"--worktree", "walden-factory=wt/walden-factory/" + name}
	}
	f.refused(pOrch, add("A", "plain"), "wt/walden-factory/plain", "next: factory item add --help")
	// A folder inside a worktree is not the top folder of one.
	f.worktree("walden-factory", "made")
	if err := os.MkdirAll(f.at("wt", "walden-factory", "made", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.ok(pOrch, add("B", "not-yet")...)
	wantType(t, f, "item.added")
	f.ok(pOrch, add("C", "made")...)
	wantType(t, f, "item.added")
}

func wantType(t *testing.T, f *fixture, typ string) {
	t.Helper()
	if got := f.last().Type; got != typ {
		t.Fatalf("last event %s, want %s", got, typ)
	}
}

func TestCommands_R3_AC4_NotACommit(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.assigned("A", "wf-spec", "design", "")
	target := filepath.Join(filepath.Dir(f.dir), "x")
	for _, value := range []string{"--output=" + target, "HEAD", "abc123", "walden-factory=", "=0123abc",
		"-r=0123abc", strings.Repeat("a", 41)} {
		for _, call := range []string{"done A --step design", "paused A --text x"} {
			f.wrong(pSpec, append(args(call), "--commit", value))
		}
		f.wrong(pOrch, append(args("assign A --to wf-spec --step design"), "--commit", value))
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("a file was made at %s: %v", target, err)
	}
}

func TestCommands_R3_AC5_FullName(t *testing.T) {
	f := newFixture(t)
	dir := f.itemA()
	full := f.head(dir)
	f.assigned("A", "wf-spec", "design", "")
	f.ok(pSpec, "done", "A", "--step", "design", "--commit", strings.ToUpper(full[:7]))
	wantEvent(t, f.last(), "step.done", "wf-spec", "A", `{"step":"design","commits":{"walden-factory":"`+full+`"}}`)
}

func TestCommands_R3_AC6_UnderscoreWorktree(t *testing.T) {
	f := newFixture(t)
	f.worktree("walden-factory", "_integration")
	for _, name := range []string{"_integration", "_main", "_later"} {
		f.refused(pOrch, []string{"item", "add", "A", "--title", "t", "--kind", "feature", "--source", "s",
			"--worktree", "walden-factory=wt/walden-factory/" + name}, name, "next: factory item add --help")
	}
}

func TestCommands_R3_AC7_AssignNeedsTheWorktrees(t *testing.T) {
	f := newFixture(t)
	f.addItem("C", "board-views", "board-views", "walden-factory")
	first := args("assign C --to wf-spec --step requirements")
	f.refused(pOrch, first, "wt/walden-factory/board-views", "next: factory show C")
	f.ok(pOrch, args("assign C --to wf-orchestrator --step preparation")...)
	wantType(t, f, "item.assigned")
	f.worktree("walden-factory", "board-views")
	f.ok(pOrch, first...)
	wantType(t, f, "item.assigned")

	f.refused(pOrch, args("assign --to wf-reviewer --step integration"), "wt/<repo>/_integration")
	// A plain folder is not a worktree.
	if err := os.MkdirAll(f.at("wt", "walden-factory", "_integration"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.refused(pOrch, args("assign --to wf-reviewer --step integration"), "wt/walden-factory/_integration")
}

func TestCommands_R3_AC8_WhichRepository(t *testing.T) {
	f := newFixture(t)
	f.worktree("walden-factory", "x")
	f.worktree("walden", "x")
	f.addItem("A", "f", "x", "walden-factory", "walden")
	f.assigned("A", "wf-spec", "design", "")
	for _, value := range []string{"66fed9d", "other=66fed9d"} {
		f.refused(pSpec, []string{"done", "A", "--step", "design", "--commit", value}, "walden-factory", "walden,")
		f.refused(pOrch, []string{"assign", "A", "--to", "wf-spec", "--step", "design", "--commit", value}, "walden-factory")
	}
	// Once per repository.
	f.wrong(pSpec, args("done A --step design --commit walden=66fed9d --commit walden=77fed9d"), "walden")
}

func TestCommands_R3_AC9_PlaceOfAWorktree(t *testing.T) {
	f := newFixture(t)
	add := func(value string) []string {
		return []string{"item", "add", "A", "--title", "t", "--kind", "feature", "--source", "s", "--worktree", value}
	}
	for _, path := range []string{"../walden-factory", "/tmp/x", "wt/walden/x", "wt/walden-factory/a/b",
		"wt/walden-factory", "wt/walden-factory/a/../..", ""} {
		f.refused(pOrch, add("walden-factory="+path), "wt/walden-factory/<name>", "next: factory item add --help")
	}
	f.ok(pOrch, add("walden-factory=wt/walden-factory/x")...)
	wantType(t, f, "item.added")
}

func TestCommands_R4_AC1_ItemAdd(t *testing.T) {
	f := newFixture(t)
	call := []string{"item", "add", "A", "--title", "The log", "--kind", "feature", "--feature", "event-log",
		"--source", "design §5", "--scope", "the module",
		"--worktree", "walden-factory=wt/walden-factory/event-log", "--worktree", "walden=wt/walden/event-log"}
	f.ok(pOrch, call...)
	wantEvent(t, f.last(), "item.added", "wf-orchestrator", "A", `{"title":"The log","kind":"feature",
		"feature":"event-log","source":"design §5","scope":"the module","worktrees":[
		{"repo":"walden-factory","path":"wt/walden-factory/event-log","branch":"event-log","base":"origin/main"},
		{"repo":"walden","path":"wt/walden/event-log","branch":"event-log","base":"origin/main"}]}`)
	f.refused(pOrch, call, `"A"`, "next: factory show A")

	f.ok(pOrch, "item", "add", "B", "--title", "t", "--kind", "maintenance", "--source", "s",
		"--worktree", "walden-factory=wt/walden-factory/b", "--branch", "fix", "--base", "release")
	wantEvent(t, f.last(), "item.added", "wf-orchestrator", "B", `{"title":"t","kind":"maintenance","source":"s",
		"worktrees":[{"repo":"walden-factory","path":"wt/walden-factory/b","branch":"fix","base":"release"}]}`)

	// A feature never reaches Walden or git as an option.
	f.wrong(pOrch, []string{"item", "add", "C", "--title", "t", "--kind", "feature", "--source", "s",
		"--worktree", "r=wt/r/c", "--feature", "--phase"}, "--feature")
	f.wrong(pOrch, args("item add C --title t --kind feature --source s"), "--worktree")
	f.wrong(pOrch, args("item add C --kind feature --source s --worktree r=wt/r/c"), "--title")
	f.wrong(pOrch, args("item add C --title t --kind feature --source s --worktree wt/r/c"), "<repo>=<path>")
	f.refused(pOrch, args("item add C --title t --kind chore --source s --worktree r=wt/r/c"), "kind")
}

func TestCommands_R4_AC2_Assign(t *testing.T) {
	f := newFixture(t)
	dir := f.itemA()
	full := f.head(dir)
	f.ok(pOrch, "assign", "A", "--to", "wf-reviewer", "--step", "round0", "--on", "design",
		"--commit", full[:7], "--text", "read §3")
	e := f.last()
	wantEvent(t, e, "item.assigned", "wf-orchestrator", "A",
		`{"to":"wf-reviewer","step":"round0","on":"design","commits":{"walden-factory":"`+full+`"}}`)
	if e.Text != "read §3" {
		t.Errorf("text %q", e.Text)
	}
	if step := f.item("A").Step; step == nil || step.Holder != "wf-reviewer" {
		t.Fatalf("the open step: %+v", step)
	}
}

func TestCommands_R4_AC3_AssignByRole(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.ok(pOrch, args("assign A --to reviewer --step round0")...)
	wantEvent(t, f.last(), "item.assigned", "wf-orchestrator", "A", `{"to":"wf-reviewer","step":"round0"}`)
}

func TestCommands_R4_AC4_UnknownAgent(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.write(f.at("team.tsv"), fixtureTeam+"wf-reviewer2\treviewer\tclaude\tnone\t-\n")
	for _, to := range []string{"reviewer", "nobody", "wf-off", "assistant"} {
		f.refused(pOrch, []string{"assign", "A", "--to", to, "--step", "round0"},
			"wf-reviewer (reviewer)", "wf-reviewer2 (reviewer)", "wf-spec (spec)", "next: factory show A")
	}
}

func TestCommands_R4_AC5_Done(t *testing.T) {
	f := newFixture(t)
	dir := f.itemA()
	f.assigned("A", "wf-spec", "design", "")
	f.ok(pSpec, "done", "A", "--step", "design", "--commit", "walden-factory="+f.head(dir), "--text", "The design.")
	e := f.last()
	wantEvent(t, e, "step.done", "wf-spec", "A", `{"step":"design","commits":{"walden-factory":"`+f.head(dir)+`"}}`)
	if e.Text != "The design." {
		t.Errorf("text %q", e.Text)
	}
	f.wrong(pSpec, args("done A"), "--step")
}

func TestCommands_R4_AC6_Blocked(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.assigned("A", "wf-spec", "design", "")
	f.ok(pSpec, "blocked", "A", "--reason", "no proof can run", "--file", f.file("why.md", "A longer\ntext.\n"))
	e := f.last()
	wantEvent(t, e, "step.blocked", "wf-spec", "A", `{"step":"design","reason":"no proof can run"}`)
	if e.Text != "A longer\ntext.\n" {
		t.Errorf("text %q", e.Text)
	}
	f.wrong(pSpec, args("blocked A --text x"), "--reason")
}

func TestCommands_R4_AC7_Paused(t *testing.T) {
	f := newFixture(t)
	dir := f.itemA()
	wip := f.commit(dir, "wip.txt", "half\n")
	f.commit(dir, "later.txt", "later\n")
	f.assigned("A", "wf-spec", "design", "")
	f.ok(pSpec, "paused", "A", "--commit", wip[:10], "--text", "Half done.")
	e := f.last()
	wantEvent(t, e, "step.paused", "wf-spec", "A", `{"step":"design","commits":{"walden-factory":"`+wip+`"}}`)
	if e.Text != "Half done." {
		t.Errorf("text %q", e.Text)
	}
	f.ok(pSpec, "paused", "A", "--text", "Again.")
	wantEvent(t, f.last(), "step.paused", "wf-spec", "A", `{"step":"design","commits":{"walden-factory":"`+f.head(dir)+`"}}`)

	integration := f.worktree("walden-factory", "_integration")
	second := f.worktree("walden", "_integration")
	f.commit(second, "s.txt", "s\n")
	f.assigned("", "wf-tester", "test", "")
	f.ok(pTester, "paused", "--step", "test", "--text", "At item 3.")
	wantEvent(t, f.last(), "step.paused", "wf-tester", "",
		`{"step":"test","commits":{"walden-factory":"`+f.head(integration)+`","walden":"`+f.head(second)+`"}}`)

	f.wrong(pSpec, args("paused A"), "--text")
}

func TestCommands_R4_AC15_RoundSteps(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.worktree("walden-factory", "_integration")
	f.ok(pOrch, args("assign --to wf-tester --step test")...)
	wantEvent(t, f.last(), "item.assigned", "wf-orchestrator", "", `{"to":"wf-tester","step":"test"}`)
	f.ok(pTester, "blocked", "--step", "test", "--reason", "no build")
	wantEvent(t, f.last(), "step.blocked", "wf-tester", "", `{"step":"test","reason":"no build"}`)
	f.ok(pTester, "done", "--step", "test", "--text", "3/0/1")
	wantEvent(t, f.last(), "step.done", "wf-tester", "", `{"step":"test"}`)
	f.refused(pOrch, args("assign A --to wf-tester --step test"), "step of the round")
}

func TestCommands_R4_AC15_IntegrationDoneAndReview(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	integration := f.worktree("walden-factory", "_integration")
	head := f.head(integration)

	f.ok(pOrch, args("assign --to wf-implementer --step integration")...)
	wantEvent(t, f.last(), "item.assigned", "wf-orchestrator", "", `{"to":"wf-implementer","step":"integration"}`)

	sentBefore := len(f.herdr.Accepted())
	f.ok(pImpl, "done", "--step", "integration", "--commit", head[:7], "--text", "final verify ok")
	e := f.last()
	wantEvent(t, e, "step.done", "wf-implementer", "",
		`{"step":"integration","commits":{"walden-factory":"`+head+`"}}`)
	if e.Text != "final verify ok" {
		t.Fatalf("text = %q, want %q", e.Text, "final verify ok")
	}
	if sentAfter := len(f.herdr.Accepted()); sentAfter != sentBefore {
		t.Fatalf("done sent %d Herdr prompt(s), want 0", sentAfter-sentBefore)
	}

	whole := round(1, head)
	whole["on"] = "code"
	file := f.roundFile(whole)
	f.refused(pRev, submit(file), "has no open review step")

	f.ok(pOrch, args("assign --to wf-reviewer --step integration")...)
	wantEvent(t, f.last(), "item.assigned", "wf-orchestrator", "", `{"to":"wf-reviewer","step":"integration"}`)
	f.ok(pRev, submit(file)...)
	wantEvent(t, f.last(), "review.round", "wf-reviewer", "",
		`{"round":1,"on":"code","commits":{"walden-factory":"`+head+`"},"findings":[],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}}`)

	f.refused(pOrch, args("assign A --to wf-tester --step test"), "step of the round")
	f.refused(pOrch, args("assign A --to wf-implementer --step integration"), "step of the round")
}

func TestCommands_R4_AC15_VerifyRoundStep(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	integration := f.worktree("walden-factory", "_integration")
	head := f.head(integration)
	relDir := f.at("wt", "walden-factory", "release-wf-r9")
	f.gitIn(integration, "worktree", "add", "-q", "-b", "release-wf-r9", relDir, head)
	release := f.commit(relDir, "release.txt", "release\n")

	f.ok(pOrch, args("assign --to wf-reviewer --step integration")...)
	f.ok(pOrch, args("assign --to wf-implementer --step verify")...)
	wantEvent(t, f.last(), "item.assigned", "wf-orchestrator", "", `{"to":"wf-implementer","step":"verify"}`)

	f.ok(pImpl, "blocked", "--step", "verify", "--reason", "lock dirty")
	wantEvent(t, f.last(), "step.blocked", "wf-implementer", "", `{"step":"verify","reason":"lock dirty"}`)

	f.ok(pImpl, "paused", "--step", "verify", "--commit", release[:7], "--text", "halfway through verify")
	wantEvent(t, f.last(), "step.paused", "wf-implementer", "",
		`{"step":"verify","commits":{"walden-factory":"`+release+`"}}`)

	sentBefore := len(f.herdr.Accepted())
	f.ok(pImpl, "done", "--step", "verify", "--commit", release[:7], "--text", "all 19 features green")
	e := f.last()
	wantEvent(t, e, "step.done", "wf-implementer", "",
		`{"step":"verify","commits":{"walden-factory":"`+release+`"}}`)
	if e.Text != "all 19 features green" {
		t.Fatalf("text = %q, want %q", e.Text, "all 19 features green")
	}
	if sentAfter := len(f.herdr.Accepted()); sentAfter != sentBefore {
		t.Fatalf("done sent %d Herdr prompt(s), want 0", sentAfter-sentBefore)
	}

	st := f.state()
	if st.RoundSteps["integration"] == nil || st.RoundSteps["integration"].Step == nil ||
		st.RoundSteps["integration"].Step.Holder != "wf-reviewer" {
		t.Fatalf("integration step did not stay open: %+v", st.RoundSteps["integration"])
	}
	if st.RoundSteps["verify"].Step != nil {
		t.Fatalf("verify step = %+v, want nil", st.RoundSteps["verify"].Step)
	}

	f.refused(pOrch, args("assign A --to wf-implementer --step verify"), "step of the round")
}

func TestCommands_R4_AC16_NoItemNoRoundStep(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	for _, call := range []string{"done --step design", "blocked --reason x", "paused --text x",
		"assign --to wf-spec --step design", "assign --to wf-spec", "done"} {
		f.wrong(pSpec, args(call), "integration", "test", "usage: factory "+args(call)[0])
	}
}

func TestCommands_R4_AC16_NoItemNamesVerify(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	for _, call := range []string{"done --step design", "blocked --reason x", "paused --text x",
		"assign --to wf-spec --step design", "assign --to wf-spec", "done"} {
		f.wrong(pSpec, args(call), "integration, test or verify", "usage: factory "+args(call)[0])
	}
}

func TestCommands_R12_AC4_WrongCalls(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.assigned("A", "wf-spec", "design", "")
	for _, c := range []struct{ call, usage string }{
		{"done A --stepp design", "usage: factory done"},
		{"done", "usage: factory done"},
		{"signal a b --source c", "usage: factory signal"},
		{"done A B --step design", "usage: factory done"},
		{"item add", "usage: factory item add"},
		{"assign A --step design", "usage: factory assign"},
	} {
		f.wrong(pSpec, args(c.call), c.usage)
	}
}
