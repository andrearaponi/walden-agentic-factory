package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/walden/waldentest"
)

const feature = "event-log"

// document is a document of a specification that waits for its approval.
func document(body string) string {
	return "---\nstatus: in-review\napproved_at:\nlast_modified:\napproved_fingerprint:\n---\n\n" + body + "\n"
}

func spec(dir, name string) string { return filepath.Join(dir, ".walden", "specs", feature, name) }

// specify commits the three documents of the specification in a worktree.
func (f *fixture) specify(dir string) {
	f.t.Helper()
	for _, name := range []string{"requirements.md", "design.md", "tasks.md"} {
		f.write(spec(dir, name), document("The "+name+"."))
		f.gitIn(dir, "add", spec(dir, name))
	}
	f.gitIn(dir, "commit", "-q", "-m", "specify")
}

// readRound records a round 0 of a phase of A at the commits given, with a
// finding of each severity given.
func (f *fixture) readRound(phase string, commits map[string]any, severities ...string) int64 {
	f.t.Helper()
	f.assigned("A", "wf-reviewer", "round0", phase)
	findings := []any{}
	for _, severity := range severities {
		findings = append(findings, finding(severity, "One"))
	}
	return f.put("wf-reviewer", "review.round", "A",
		map[string]any{"round": 0, "on": phase, "commits": commits, "findings": findings}, "").Seq
}

// approvable is a fixture with item A and its specification committed in its
// one worktree.
func approvable(t *testing.T) (f *fixture, dir string) {
	f = newFixture(t)
	dir = f.itemA()
	f.specify(dir)
	return f, dir
}

// both is a fixture with item A in two repositories, specified in each, and a
// clean round 0 of the design.
func both(t *testing.T) (f *fixture, first, second string) {
	f = newFixture(t)
	first = f.worktree("walden-factory", "event-log")
	second = f.worktree("walden", "event-log")
	f.addItem("A", feature, "event-log", "walden-factory", "walden")
	f.specify(first)
	f.specify(second)
	f.readRound("design", map[string]any{"walden-factory": f.head(first), "walden": f.head(second)})
	return f, first, second
}

func at(commit string) map[string]any { return map[string]any{"walden-factory": commit} }

func approvalsIn(f *fixture) (dirs []string) {
	for _, c := range f.walden.Approvals() {
		dirs = append(dirs, c.Dir)
	}
	return dirs
}

func noWalden(t *testing.T, f *fixture) {
	t.Helper()
	if calls := f.walden.Calls(); len(calls) != 0 {
		t.Fatalf("Walden was called: %v", calls)
	}
}

func replaceIn(f *fixture, path, old, new string) {
	f.t.Helper()
	content, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(content), old) {
		f.t.Fatalf("%s does not hold %q: %v", path, old, err)
	}
	f.write(path, strings.Replace(string(content), old, new, 1))
}

func TestCommands_R1_AC3_OnTheOperatorsWord(t *testing.T) {
	for _, by := range []string{"operator", "assistant"} {
		f, dir := approvable(t)
		f.readRound("design", at(f.head(dir)))
		f.asked("", "operator", true, "Go on?")
		f.asked("A", "assistant", true, "Approve the design of A: factory approve A design")
		call := func(words ...string) []string {
			if by == "operator" {
				words = append(words, "--by", "operator")
			}
			return words
		}
		f.ok(noPane, call("answer", "1", "--text", "yes")...)
		wantEvent(t, f.last(), "question.answered", "assistant", "", `{"number":1,"answer":"yes","by":"`+by+`"}`)
		f.ok(noPane, call("decide", "--text", "yes")...)
		wantEvent(t, f.last(), "decision", "assistant", "", `{"decision":"yes","by":"`+by+`"}`)
		f.ok(noPane, call("approve", "A", "design")...)
		wantEvent(t, f.last(), "question.answered", "assistant", "", `{"number":2,"answer":"approved","by":"`+by+`"}`)
		if events := f.events(); events[len(events)-2].Type != "approval" || events[len(events)-2].Actor != "assistant" {
			t.Fatalf("%+v", events[len(events)-2])
		}
	}
}

func TestCommands_R8_AC1_NeverAnUnderscoreWorktree(t *testing.T) {
	f := newFixture(t)
	dir := f.worktree("walden-factory", "_integration")
	f.specify(dir)
	f.addItem("A", feature, "_integration", "walden-factory")
	f.readRound("design", at(f.head(dir)))
	for _, phase := range []string{"requirements", "design", "tasks"} {
		f.refused(noPane, []string{"approve", "A", phase}, "_integration", "next: factory show A")
	}
	noWalden(t, f)
}

func TestCommands_R8_AC2_RequirementsWithoutARound(t *testing.T) {
	f, dir := approvable(t)
	f.ok(noPane, "approve", "A", "requirements")
	want := []waldentest.Call{{Method: "approve", Dir: dir, Feature: feature, Phase: "requirements"}}
	if got := f.walden.Approvals(); !reflect.DeepEqual(got, want) {
		t.Fatalf("approvals %v", got)
	}
	if e := f.last(); e.Type != "approval" || e.Ref != nil {
		t.Fatalf("%+v", e)
	}
	f.wrong(noPane, args("approve A code"), "requirements", "design", "tasks")
	f.addItem("E", "", "go-build", "walden-factory")
	f.refused(noPane, args("approve E design"), "E")
}

func TestCommands_R8_AC3_NobodyReadTheDesign(t *testing.T) {
	f, dir := approvable(t)
	f.readRound("requirements", at(f.head(dir)))
	for _, phase := range []string{"design", "tasks"} {
		f.refused(noPane, []string{"approve", "A", phase}, "has no round 0 of the "+phase, "next: factory show A")
	}
	noWalden(t, f)
}

func TestCommands_R8_AC4_ARoundWithAMajor(t *testing.T) {
	for _, phase := range []string{"requirements", "design"} {
		for _, severity := range []string{"major", "blocker"} {
			f, dir := approvable(t)
			f.readRound(phase, at(f.head(dir)))
			f.readRound(phase, at(f.head(dir)), severity)
			f.refused(noPane, []string{"approve", "A", phase}, severity)
			noWalden(t, f)
			f.readRound(phase, at(f.head(dir)), "minor", "nit")
			f.ok(noPane, "approve", "A", phase)
			if got := approvalsIn(f); !reflect.DeepEqual(got, []string{dir}) {
				t.Fatalf("approvals in %v", got)
			}
		}
	}
}

func TestCommands_R8_AC5_TextThatIsNotCommitted(t *testing.T) {
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	replaceIn(f, spec(dir, "design.md"), "The design.md.", "Another sentence.")
	f.refused(noPane, args("approve A design"), "design.md", "next: factory show A")
	noWalden(t, f)

	// Only the front matter, as Walden's approval leaves it.
	f.write(spec(dir, "design.md"), document("The design.md."))
	replaceIn(f, spec(dir, "design.md"), "last_modified:", "last_modified: now")
	f.ok(noPane, "approve", "A", "design")

	// The text that round 0 read, put back over a later commit and not
	// committed: it is what the reviewer read, and still not a commit.
	f, dir = approvable(t)
	f.readRound("design", at(f.head(dir)))
	replaceIn(f, spec(dir, "design.md"), "The design.md.", "Another sentence.")
	f.gitIn(dir, "commit", "-q", "-a", "-m", "change")
	replaceIn(f, spec(dir, "design.md"), "Another sentence.", "The design.md.")
	f.refused(noPane, args("approve A design"), "design.md", "not committed")
	noWalden(t, f)

	// A document that the commit does not have.
	f, dir = approvable(t)
	f.gitIn(dir, "rm", "-q", "--cached", spec(dir, "design.md"))
	f.gitIn(dir, "commit", "-q", "-m", "drop it")
	f.readRound("design", at(f.head(dir)))
	f.refused(noPane, args("approve A design"), "design.md")
	noWalden(t, f)
}

func TestCommands_R8_AC6_TextThatChangedAfterTheRound(t *testing.T) {
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	replaceIn(f, spec(dir, "requirements.md"), "The requirements.md.", "Another sentence.")
	f.gitIn(dir, "commit", "-q", "-a", "-m", "change")
	f.refused(noPane, args("approve A design"), "requirements.md")
	noWalden(t, f)

	f, dir = approvable(t)
	f.readRound("design", at(f.head(dir)))
	replaceIn(f, spec(dir, "requirements.md"), "status: in-review", "status: approved")
	f.gitIn(dir, "commit", "-q", "-a", "-m", "front matter")
	f.ok(noPane, "approve", "A", "design")
}

// approveBefore approves a document as an earlier run did, outside the fake
// that records the calls of the test.
func approveBefore(t *testing.T, dir, phase string) {
	t.Helper()
	if _, err := (&waldentest.Fake{}).Approve(context.Background(), dir, feature, phase); err != nil {
		t.Fatal(err)
	}
}

func TestCommands_R8_AC7_ApprovesWhereItIsNot(t *testing.T) {
	f, first, second := both(t)
	approveBefore(t, first, "design")
	f.ok(noPane, "approve", "A", "design")
	want := []waldentest.Call{{Method: "approve", Dir: second, Feature: feature, Phase: "design"}}
	if got := f.walden.Approvals(); !reflect.DeepEqual(got, want) {
		t.Fatalf("approvals %v", got)
	}
	text, _ := dataOf(t, f.last())["walden"].(string)
	for _, line := range []string{
		"walden-factory: walden status: approved_at 2026-12-07T12:00:00Z, approved_fingerprint sha256:",
		"walden: Summary: approved design of event-log",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("walden does not hold %q:\n%s", line, text)
		}
	}
	staleApproval(t)
}

// staleApproval is the case of R8.AC7 of a document approved and then changed.
func staleApproval(t *testing.T) {
	f, dir := approvable(t)
	approveBefore(t, dir, "design")
	f.gitIn(dir, "commit", "-q", "-a", "-m", "approved")
	replaceIn(f, spec(dir, "design.md"), "The design.md.", "Another sentence.")
	f.gitIn(dir, "commit", "-q", "-a", "-m", "change")
	f.readRound("design", at(f.head(dir)))
	// The fake refuses a document that its front matter says is approved.
	f.refused(noPane, args("approve A design"), "Walden did not approve")
	if got := approvalsIn(f); !reflect.DeepEqual(got, []string{dir}) {
		t.Fatalf("approvals in %v", got)
	}
}

func TestCommands_R8_AC8_TheApproval(t *testing.T) {
	f, dir := approvable(t)
	seq := f.readRound("design", at(f.head(dir)))
	f.ok(noPane, "approve", "A", "design")
	e := f.last()
	wantEvent(t, e, "approval", "assistant", "A", `{"feature":"event-log","phase":"design",
		"commits":{"walden-factory":"`+f.head(dir)+`"},
		"walden":"walden-factory: Summary: approved design of event-log\nExit code: 0"}`)
	if e.Ref == nil || *e.Ref != seq {
		t.Fatalf("ref %v, want %d", e.Ref, seq)
	}

	f, _ = approvable(t)
	f.ok(noPane, "approve", "A", "requirements")
	if e := f.last(); e.Type != "approval" || e.Ref != nil {
		t.Fatalf("%+v", e)
	}
}

func TestCommands_R8_AC9_RerunAfterARefusal(t *testing.T) {
	f, first, second := both(t)
	f.walden.Refuses = map[string]error{second: errors.New("the proof of a criterion is missing")}
	f.refused(noPane, args("approve A design"), "wt/walden-factory/event-log", "factory approve A design",
		"the proof of a criterion is missing")
	if got := approvalsIn(f); !reflect.DeepEqual(got, []string{first, second}) {
		t.Fatalf("approvals in %v", got)
	}

	f.walden = &waldentest.Fake{}
	f.ok(noPane, "approve", "A", "design")
	if got := approvalsIn(f); !reflect.DeepEqual(got, []string{second}) {
		t.Fatalf("approvals in %v", got)
	}
	count := 0
	for _, typ := range f.types(0) {
		if typ == "approval" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%d approvals", count)
	}
}

func TestCommands_R8_AC10_AnswersTheQuestion(t *testing.T) {
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	f.ok(pOrch, "ask", "--approval", "A", "design")
	before := f.seq()
	f.ok(noPane, "approve", "A", "design")
	if got := f.types(before); !reflect.DeepEqual(got, []string{"approval", "question.answered"}) {
		t.Fatalf("events %v", got)
	}
	if got := f.state().Questions[0]; got.Answered == "" {
		t.Errorf("question %+v", got)
	}
}

func TestCommands_R8_AC11_CommitsNothing(t *testing.T) {
	f, first, second := both(t)
	heads := []string{f.head(first), f.head(second)}
	f.ok(noPane, "approve", "A", "design")
	if got := []string{f.head(first), f.head(second)}; !reflect.DeepEqual(got, heads) {
		t.Fatalf("heads %v, were %v", got, heads)
	}
}

func TestCommands_R8_AC12_ARoundThatNamesNoCommit(t *testing.T) {
	f := newFixture(t)
	first := f.worktree("walden-factory", "event-log")
	second := f.worktree("walden", "event-log")
	f.addItem("A", feature, "event-log", "walden-factory", "walden")
	f.specify(first)
	f.specify(second)
	f.readRound("design", at(f.head(first)))
	f.refused(noPane, args("approve A design"), "walden:", "next: factory show A")
	f.readRound("design", map[string]any{"walden-factory": f.head(first), "walden": "0123abc"})
	f.refused(noPane, args("approve A design"), "walden", "0123abc")
	noWalden(t, f)
}

func TestCommands_R8_AC13_AlreadyApproved(t *testing.T) {
	f, dir := approvable(t)
	seq := f.readRound("design", at(f.head(dir)))
	f.put("assistant", "approval", "A", map[string]any{"feature": feature, "phase": "design",
		"commits": at(f.head(dir)), "walden": "done"}, "", seq)
	f.asked("A", "assistant", true, "Approve the design of A: factory approve A design")
	before := f.seq()
	f.ok(noPane, "approve", "A", "design")
	if got := f.types(before); !reflect.DeepEqual(got, []string{"question.answered"}) {
		t.Fatalf("events %v", got)
	}
	noWalden(t, f)
	before = f.seq()
	f.ok(noPane, "approve", "A", "design")
	if got := f.types(before); len(got) != 0 {
		t.Fatalf("events %v", got)
	}
}

func TestCommands_R8_AC14_CannotCheck(t *testing.T) {
	check := func(t *testing.T, f *fixture, dir string, r result, before string) {
		t.Helper()
		if r.code != 2 || !strings.Contains(r.stderr, "could not check") || !strings.Contains(r.stderr, dir) {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
		if got := f.walden.Approvals(); len(got) != 0 || f.logBytes() != before {
			t.Fatalf("approvals %v; the log grew: %v", got, f.logBytes() != before)
		}
	}
	t.Run("status fails in the second worktree", func(t *testing.T) {
		f, _, second := both(t)
		f.walden.StatusFails = map[string]error{second: errors.New("exit status 2")}
		before := f.logBytes()
		check(t, f, "wt/walden/event-log", f.run(noPane, "approve", "A", "design"), before)
	})
	t.Run("status lists no document", func(t *testing.T) {
		f, _, second := both(t)
		f.walden.Omit = map[string]string{second: "design.md"}
		before := f.logBytes()
		check(t, f, "wt/walden/event-log", f.run(noPane, "approve", "A", "design"), before)
	})
	t.Run("status never answers", func(t *testing.T) {
		f, dir := approvable(t)
		f.readRound("design", at(f.head(dir)))
		f.walden.Silent = map[string]bool{dir: true}
		clock := holdClock(f)
		before := f.logBytes()
		r, limit := clock.pass(t, func() result { return f.run(noPane, "approve", "A", "design") })
		if limit != 30*time.Second { // clock-bound
			t.Errorf("limit %v", limit)
		}
		check(t, f, "wt/walden-factory/event-log", r, before)
	})
}

func TestCommands_R8_AC15_AWorktreeOfTheFactory(t *testing.T) {
	f := newFixture(t)
	outside := filepath.Join(filepath.Dir(f.dir), "outside", "repo")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	f.gitIn(outside, "init", "-q", "-b", "main")
	f.specify(outside)
	f.put("wf-orchestrator", "item.added", "A", map[string]any{"title": "t", "kind": "feature", "source": "s",
		"feature": feature, "worktrees": []any{map[string]any{"repo": "walden-factory", "path": "../outside/repo",
			"branch": "main", "base": "origin/main"}}}, "")
	f.readRound("design", at(f.head(outside)))
	f.refused(noPane, args("approve A design"), "../outside/repo", "wt/walden-factory/<name>", "next: factory show A")
	noWalden(t, f)

	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	link := filepath.Join(filepath.Dir(f.dir), "link")
	if err := os.Symlink(f.dir, link); err != nil {
		t.Fatal(err)
	}
	f.ok(noPane, "approve", "A", "design", "--factory", link)
	wantType(t, f, "approval")
}

func TestCommands_R10_AC3_PromptTheOrchestrator(t *testing.T) {
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	f.write(f.at("team.tsv"), "wf-spec\tspec\tclaude\tnone\t-\n"+fixtureTeam)
	f.ok(noPane, "approve", "A", "design")
	wantSent(t, f, sent("agent prompt", "wf-orchestrator",
		"factory: the design of A is approved. Read it with: factory show A"))
}
