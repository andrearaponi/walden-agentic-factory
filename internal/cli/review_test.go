package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// finding is a finding of a round file, as a reviewer writes it.
func finding(severity, title string) map[string]any {
	return map[string]any{"severity": severity, "owner": "wf-spec", "place": "design.md:1", "title": title}
}

// roundFile writes a round file.
func (f *fixture) roundFile(content map[string]any) string {
	f.t.Helper()
	raw, err := json.Marshal(content)
	if err != nil {
		f.t.Fatal(err)
	}
	return f.file("round.json", string(raw))
}

// round is the content of a round file of walden-factory.
func round(number int, commit string, findings ...map[string]any) map[string]any {
	list := []any{}
	for _, one := range findings {
		list = append(list, one)
	}
	return map[string]any{"round": number, "on": "design", "commits": map[string]any{"walden-factory": commit},
		"findings": list}
}

// reviewing is a fixture where wf-reviewer holds round 0 of item A, with the
// worktree of A.
func reviewing(t *testing.T) (*fixture, string) {
	f := newFixture(t)
	dir := f.itemA()
	f.assigned("A", "wf-reviewer", "round0", "design")
	return f, dir
}

func submit(path string, item ...string) []string {
	return append(append([]string{"review", "submit"}, item...), "--file", path)
}

func TestCommands_R2_AC3_OnlyAReviewerSubmits(t *testing.T) {
	f, dir := reviewing(t)
	file := f.roundFile(round(0, f.head(dir), finding("minor", "One")))
	f.refused(pOrch, submit(file, "A"), "next: factory help orchestrator")
	f.refused(pSpec, submit(file, "A"))
	f.refused(noPane, submit(file, "A"))
	f.ok(pRev, submit(file, "A")...)
	wantType(t, f, "review.round")
}

func TestCommands_R2_AC9_WhoLeavesAFinding(t *testing.T) {
	f, dir := reviewing(t)
	f.ok(pRev, submit(f.roundFile(round(0, f.head(dir), finding("minor", "One"), finding("nit", "Two"))), "A")...)
	call := []string{"finding", "leave", "A", "0.2", "--reason", "accepted"}
	f.refused(pSpec, call, "next: factory help spec")
	f.refused(noPane, call, "next: factory help assistant")
	f.ok(pRev, call...)
	wantType(t, f, "finding.left")
	f.ok(pOrch, "finding", "leave", "A", "0.1", "--reason", "accepted")
	wantType(t, f, "finding.left")
}

func TestCommands_R3_AC2_CommitsOfARound(t *testing.T) {
	f, dir := reviewing(t)
	f.refused(pRev, submit(f.roundFile(round(0, "0123abc")), "A"), "0123abc", "next: factory show A")
	for _, bad := range []string{"HEAD", "--output=x", "abc"} {
		f.refused(pRev, submit(f.roundFile(round(0, bad)), "A"), "commits.walden-factory")
	}
	other := round(0, f.head(dir))
	other["commits"] = map[string]any{"elsewhere": f.head(dir)}
	f.refused(pRev, submit(f.roundFile(other), "A"), "commits.elsewhere", "walden-factory")
	f.ok(pRev, submit(f.roundFile(round(0, strings.ToUpper(f.head(dir)[:7]))), "A")...)
	wantCommits(t, f, f.head(dir))

	integration := f.worktree("walden-factory", "_integration")
	unmerged := f.commit(dir, "item.txt", "not merged\n")
	f.assigned("", "wf-reviewer", "integration", "")
	whole := func(commit string) map[string]any {
		r := round(1, commit)
		r["on"] = "code"
		return r
	}
	f.refused(pRev, submit(f.roundFile(whole(unmerged))), unmerged, "next: factory show --step integration")
	f.ok(pRev, submit(f.roundFile(whole(f.head(integration))))...)
	wantCommits(t, f, f.head(integration))
}

func wantCommits(t *testing.T, f *fixture, commit string) {
	t.Helper()
	e := f.last()
	got, _ := dataOf(t, e)["commits"].(map[string]any)
	if e.Type != "review.round" || len(got) != 1 || got["walden-factory"] != commit {
		t.Fatalf("%s with commits %v, want %s", e.Type, got, commit)
	}
}

func TestCommands_R6_AC1_PrintsTheIds(t *testing.T) {
	f, dir := reviewing(t)
	head := f.head(dir)
	f.ok(pRev, submit(f.roundFile(round(0, head, finding("major", "One"), finding("minor", "Two"))), "A")...)
	f.assigned("A", "wf-reviewer", "round0", "design")
	third := round(0, head, finding("blocker", "Three"), finding("minor", "Four"), finding("nit", "Five"))
	third["text"] = "The second reading."
	r := f.ok(pRev, submit(f.roundFile(third), "A")...)
	for _, line := range []string{"0.3 blocker Three\n", "0.4 minor Four\n", "0.5 nit Five\n"} {
		if !strings.Contains(r.stdout, line) {
			t.Errorf("stdout does not say %q:\n%s", line, r.stdout)
		}
	}
	if got := f.last().Text; got != "The second reading." {
		t.Errorf("text %q", got)
	}
}

func TestCommands_R6_AC2_TheBinarySetsIdsAndCounts(t *testing.T) {
	f, dir := reviewing(t)
	withID := finding("minor", "One")
	withID["id"] = "0.1"
	f.refused(pRev, submit(f.roundFile(round(0, f.head(dir), withID)), "A"),
		"findings[0].id", "next: factory review submit --help")
	counted := round(0, f.head(dir))
	counted["counts"] = map[string]any{"blocker": 0}
	f.refused(pRev, submit(f.roundFile(counted), "A"), "counts", "next: factory review submit --help")
}

func TestCommands_R6_AC3_Owners(t *testing.T) {
	f, dir := reviewing(t)
	for _, owner := range []any{"", "nobody", "wf-off", "factory", nil} {
		second := finding("minor", "Two")
		if owner == nil {
			delete(second, "owner")
		} else {
			second["owner"] = owner
		}
		f.refused(pRev, submit(f.roundFile(round(0, f.head(dir), finding("minor", "One"), second)), "A"),
			"findings[1].owner", "next: factory review submit --help")
	}
	operator, helper := finding("minor", "One"), finding("minor", "Two")
	operator["owner"], helper["owner"] = "operator", "assistant"
	f.ok(pRev, submit(f.roundFile(round(0, f.head(dir), operator, helper)), "A")...)
	wantType(t, f, "review.round")
}

func TestCommands_R6_AC4_Closes(t *testing.T) {
	f, dir := reviewing(t)
	head := f.head(dir)
	closing := func(number int, ids ...string) map[string]any {
		r := round(number, head)
		r["closes"] = ids
		return r
	}
	f.refused(pRev, submit(f.roundFile(closing(0, "0.9")), "A"), "0.9", "next: factory review submit --help")
	f.ok(pRev, submit(f.roundFile(round(0, head, finding("minor", "One"))), "A")...)
	f.assigned("A", "wf-reviewer", "delta", "")
	f.ok(pRev, submit(f.roundFile(closing(1, "0.1")), "A")...)
	f.assigned("A", "wf-reviewer", "delta", "")
	f.refused(pRev, submit(f.roundFile(closing(2, "0.1")), "A"), "0.1")

	integration := f.worktree("walden-factory", "_integration")
	head = f.head(integration)
	f.assigned("", "wf-reviewer", "integration", "")
	f.ok(pRev, submit(f.roundFile(round(1, head, finding("minor", "Whole"))))...)
	f.assigned("", "wf-reviewer", "integration", "")
	f.refused(pRev, submit(f.roundFile(closing(2, "1.9"))), "1.9")
}

func TestCommands_R6_AC6_LeaveAFinding(t *testing.T) {
	f, dir := reviewing(t)
	f.ok(pRev, submit(f.roundFile(round(0, f.head(dir), finding("minor", "One"), finding("minor", "Two"))), "A")...)
	f.ok(pRev, "finding", "leave", "A", "0.2", "--reason", "accepted risk", "--question", "6")
	wantEvent(t, f.last(), "finding.left", "wf-reviewer", "A", `{"finding":"0.2","reason":"accepted risk","question":6}`)
	if got := f.item("A").Findings[1].State; got != "left" {
		t.Errorf("0.2 is %s", got)
	}
	f.refused(pRev, []string{"finding", "leave", "A", "0.2", "--reason", "again"}, "0.2", "next: factory show A")
	f.wrong(pRev, args("finding leave A 0.1"), "--reason")
	f.wrong(pRev, args("finding leave A 0.1 --reason x --question zero"), "--question")

	integration := f.worktree("walden-factory", "_integration")
	f.assigned("", "wf-reviewer", "integration", "")
	f.ok(pRev, submit(f.roundFile(round(1, f.head(integration), finding("minor", "Whole"))))...)
	f.ok(pOrch, "finding", "leave", "1.1", "--reason", "later")
	wantEvent(t, f.last(), "finding.left", "wf-orchestrator", "", `{"finding":"1.1","reason":"later"}`)
}

// secondReviewer adds a reviewer with a pane of its own to the team.
func (f *fixture) secondReviewer() (pane string) {
	f.write(f.at("team.tsv"), fixtureTeam+"wf-reviewer2\treviewer\tclaude\tnone\t-\n")
	f.write(f.at("state", "panes.tsv"), fixturePanes+"wf-reviewer2\tw1:p6\tw1:t1\n")
	return "w1:p6"
}

func TestCommands_R2_AC10_OnlyTheHolder(t *testing.T) {
	f, dir := reviewing(t)
	second := f.secondReviewer()
	file := f.roundFile(round(0, f.head(dir), finding("minor", "One")))
	f.refused(second, submit(file, "A"), "wf-reviewer holds")
	// Another role gets the refusal of its role, which names no holder.
	if r := f.refused(pOrch, submit(file, "A")); strings.Contains(r.stderr, "wf-reviewer") {
		t.Errorf("stderr %q names the holder", r.stderr)
	}
	f.ok(pRev, submit(file, "A")...)
	wantType(t, f, "review.round")

	// With no open step there is no holder: the check of the log answers.
	f = newFixture(t)
	dir = f.itemA()
	f.refused(pRev, submit(f.roundFile(round(0, f.head(dir))), "A"), "has no open review step")

	// The integration review has no item, and a holder all the same.
	f = newFixture(t)
	integration := f.worktree("walden-factory", "_integration")
	second = f.secondReviewer()
	f.assigned("", "wf-reviewer", "integration", "")
	content := round(1, f.head(integration))
	content["on"] = "code"
	f.refused(second, submit(f.roundFile(content)), "wf-reviewer holds")
	f.ok(pRev, submit(f.roundFile(content))...)
}
