package cli

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// merging is a fixture with item A, a commit on its branch, and the integration
// worktree of its repository.
func merging(t *testing.T) (f *fixture, item, integration string) {
	f = newFixture(t)
	item = f.itemA()
	integration = f.worktree("walden-factory", "_integration")
	f.commit(item, "a.txt", "of the item\n")
	return f, item, integration
}

func (f *fixture) mergeInto(dir, commit string) string {
	f.t.Helper()
	f.gitIn(dir, "merge", "-q", "--no-ff", "-m", "merge", commit)
	return f.head(dir)
}

// otherBranch is a commit of a branch of its own, ready to be merged.
func (f *fixture) otherBranch(repo, name string) string {
	f.t.Helper()
	return f.commit(f.worktree(repo, name), name+".txt", name+"\n")
}

// wantRequest checks a merge.requested against git itself.
func wantRequest(t *testing.T, f *fixture, e board.Event, repo, item, integration string) {
	t.Helper()
	against, commit := f.head(integration), f.head(item)
	tree := f.gitIn(integration, "merge-tree", "--write-tree", against, commit)
	wantEvent(t, e, "merge.requested", "wf-orchestrator", "A", fmt.Sprintf(
		`{"repo":%q,"branch":"event-log","commit":%q,"against":%q,"tree":%q}`, repo, commit, against, tree))
}

func wantDone(t *testing.T, f *fixture, repo, merge, integration string, predicted bool) {
	t.Helper()
	wantEvent(t, f.last(), "merge.done", "assistant", "A", fmt.Sprintf(
		`{"repo":%q,"commit":%q,"tree":%q,"as_predicted":%t}`,
		repo, merge, f.gitIn(integration, "rev-parse", merge+"^{tree}"), predicted))
}

func TestCommands_R2_AC1_OnlyTheOrchestrator(t *testing.T) {
	f, _, _ := merging(t)
	f.addItem("C", "board-views", "board-views", "walden-factory")
	decision := f.put("assistant", "decision", "C", map[string]any{"decision": "drop it", "by": "assistant"}, "")
	for _, c := range []struct {
		call []string
		typ  string
	}{
		{[]string{"item", "add", "B", "--title", "t", "--kind", "maintenance", "--source", "s",
			"--worktree", "walden-factory=wt/walden-factory/b"}, "item.added"},
		{args("assign A --to wf-spec --step design"), "item.assigned"},
		{args("ask --approval A design"), "question.asked"},
		{[]string{"drop", "C", "--decision", strconv.FormatInt(decision.Seq, 10)}, "item.dropped"},
		{args("merge request A"), "merge.requested"},
	} {
		f.refused(pRev, c.call, "next: factory help reviewer")
		f.refused(noPane, c.call, "next: factory help assistant")
		f.ok(pOrch, c.call...)
		wantType(t, f, c.typ)
	}
}

func TestCommands_R2_AC4_OnlyTheAssistant(t *testing.T) {
	f := newFixture(t)
	dir := f.itemA()
	integration := f.worktree("walden-factory", "_integration")
	f.specify(dir)
	f.readRound("design", at(f.head(dir)))
	f.asked("", "assistant", true, "Go on?")
	f.ok(pOrch, "merge", "request", "A")
	f.mergeInto(integration, f.head(dir))
	for _, c := range []struct {
		call []string
		typ  string
	}{
		{args("answer 1 --text yes"), "question.answered"},
		{args("decide --text yes"), "decision"},
		{args("merge done A"), "merge.done"},
	} {
		f.refused(pOrch, c.call, "next: factory help orchestrator")
		f.refused(pSpec, c.call, "next: factory help spec")
		f.ok(noPane, c.call...)
		wantType(t, f, c.typ)
	}
	// approve is admitted to assistant and a holding spec agent (factory-checks C2).
	f.refused(pOrch, args("approve A design"), "next: factory help orchestrator")
	f.refused(pImpl, args("approve A design"), "next: factory help implementer")
	f.refused(pSpec, args("approve A design"), "next: factory show A")
	f.ok(noPane, args("approve A design")...)
	wantType(t, f, "approval")
}

func TestCommands_R9_AC1_RequestWithThePredictedTree(t *testing.T) {
	f, item, integration := merging(t)
	f.commit(integration, "i.txt", "of the integration\n")
	before := f.seq()
	f.ok(pOrch, "merge", "request", "A")
	if got := f.types(before); !reflect.DeepEqual(got, []string{"merge.requested"}) {
		t.Fatalf("events %v", got)
	}
	wantRequest(t, f, f.last(), "walden-factory", item, integration)

	f, first, second := both(t)
	firstIntegration := f.worktree("walden-factory", "_integration")
	secondIntegration := f.worktree("walden", "_integration")
	before = f.seq()
	f.ok(pOrch, "merge", "request", "A")
	events := f.events()[before:]
	if len(events) != 2 {
		t.Fatalf("events %v", f.types(before))
	}
	// In the order of the repository names.
	wantRequest(t, f, events[0], "walden", second, secondIntegration)
	wantRequest(t, f, events[1], "walden-factory", first, firstIntegration)
}

func TestCommands_R9_AC2_Conflict(t *testing.T) {
	f, first, second := both(t)
	integration := f.worktree("walden-factory", "_integration")
	f.worktree("walden", "_integration")
	f.commit(first, "CHANGELOG.md", "# Changelog\n\n- of the item\n")
	f.commit(integration, "CHANGELOG.md", "# Changelog\n\n- of another\n")
	f.commit(second, "b.txt", "clean\n")
	f.refused(pOrch, args("merge request A"), "CHANGELOG.md", "merge the integration head", "next: factory show A")
}

func TestCommands_R9_AC3_NoIntegrationWorktree(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.refused(pOrch, args("merge request A"), "wt/walden-factory/_integration", "next: factory show A")
}

func TestCommands_R9_AC4_TheMergeOfTheRequest(t *testing.T) {
	f, item, integration := merging(t)
	f.ok(pOrch, "merge", "request", "A")
	merge := f.mergeInto(integration, f.head(item))
	f.ok(noPane, "merge", "done", "A")
	wantDone(t, f, "walden-factory", merge, integration, true)

	f, item, integration = merging(t)
	f.ok(pOrch, "merge", "request", "A")
	f.mergeInto(integration, f.otherBranch("walden-factory", "other"))
	merge = f.mergeInto(integration, f.head(item))
	f.ok(noPane, "merge", "done", "A")
	wantDone(t, f, "walden-factory", merge, integration, false)

	f, item, integration = merging(t)
	f.ok(pOrch, "merge", "request", "A")
	merge = f.mergeInto(integration, f.head(item))
	head := f.mergeInto(integration, f.otherBranch("walden-factory", "other"))
	f.ok(noPane, "merge", "done", "A")
	wantDone(t, f, "walden-factory", merge, integration, true)
	if merge == head {
		t.Fatal("the fixture has one merge")
	}
}

func TestCommands_R9_AC5_NoMergeOfTheRequest(t *testing.T) {
	f, item, integration := merging(t)
	f.refused(noPane, args("merge done A"), "merge.requested", "next: factory show A")
	f.ok(pOrch, "merge", "request", "A")
	f.refused(noPane, args("merge done A"))
	f.commit(integration, "plain.txt", "plain\n")
	f.refused(noPane, args("merge done A"), "next: factory show A")

	// A fast-forward has no merge commit.
	f, item, integration = merging(t)
	f.ok(pOrch, "merge", "request", "A")
	f.gitIn(integration, "merge", "-q", "--ff-only", f.head(item))
	f.refused(noPane, args("merge done A"))
	// The next merge has the item's commit as its first parent: it is not the
	// merge of the request.
	f.mergeInto(integration, f.otherBranch("walden-factory", "other"))
	f.refused(noPane, args("merge done A"), "no merge of")
}

func TestCommands_R9_AC6_WhichRepository(t *testing.T) {
	f, first, second := both(t)
	f.worktree("walden-factory", "_integration")
	integration := f.worktree("walden", "_integration")
	f.commit(first, "a.txt", "a\n")
	f.commit(second, "b.txt", "b\n")
	f.ok(pOrch, "merge", "request", "A")
	merge := f.mergeInto(integration, f.head(second))
	f.wrong(noPane, args("merge done A"), "walden, walden-factory")
	f.refused(noPane, args("merge done A --repo other"), "walden, walden-factory")
	f.ok(noPane, "merge", "done", "A", "--repo", "walden")
	wantDone(t, f, "walden", merge, integration, true)
}

func TestCommands_R9_AC7_NotTwice(t *testing.T) {
	f, first, second := both(t)
	firstIntegration := f.worktree("walden-factory", "_integration")
	secondIntegration := f.worktree("walden", "_integration")
	f.commit(first, "a.txt", "a\n")
	f.commit(second, "b.txt", "b\n")
	f.put("wf-orchestrator", "merge.requested", "A", map[string]any{"repo": "walden", "branch": "event-log",
		"commit": f.head(second), "against": f.head(secondIntegration)}, "")

	before := f.seq()
	f.ok(pOrch, "merge", "request", "A")
	if got := f.types(before); len(got) != 1 {
		t.Fatalf("events %v", got)
	}
	wantRequest(t, f, f.last(), "walden-factory", first, firstIntegration)
	before = f.seq()
	f.ok(pOrch, "merge", "request", "A")
	if got := f.types(before); len(got) != 0 {
		t.Fatalf("events %v", got)
	}

	// Assigned again, with no new commit: both requests are stale.
	f.assigned("A", "wf-reviewer", "delta", "code")
	f.put("wf-reviewer", "review.round", "A", map[string]any{"round": 1, "delta": true, "on": "code",
		"commits": map[string]any{"walden": f.head(second)}, "findings": []any{}}, "")
	before = f.seq()
	f.ok(pOrch, "merge", "request", "A")
	if got := f.types(before); !reflect.DeepEqual(got, []string{"merge.requested", "merge.requested"}) {
		t.Fatalf("events %v", got)
	}
	f.mergeInto(secondIntegration, f.head(second))
	f.ok(noPane, "merge", "done", "A", "--repo", "walden")
	wantType(t, f, "merge.done")
}

// failingLog lets a number of appends through and then fails.
type failingLog struct {
	appender
	left *int
}

func (l failingLog) Append(e board.Event, followUp func(board.Event, *board.State) error) (board.Event, error) {
	if *l.left == 0 {
		return board.Event{}, errors.New("the disk is full")
	}
	*l.left--
	return l.appender.Append(e, followUp)
}

func TestCommands_R12_AC5_SecondAppendFails(t *testing.T) {
	f, first, second := both(t)
	f.worktree("walden-factory", "_integration")
	f.worktree("walden", "_integration")
	f.commit(first, "a.txt", "a\n")
	f.commit(second, "b.txt", "b\n")

	left, before := 1, f.seq()
	testHook = func(c *Context) { c.log = failingLog{appender: c.log, left: &left} }
	defer func() { testHook = nil }()
	r := f.run(pOrch, "merge", "request", "A")
	testHook = nil

	if r.code != 1 {
		t.Fatalf("exit %d, %s", r.code, r.stderr)
	}
	if got := f.types(before); !reflect.DeepEqual(got, []string{"merge.requested"}) {
		t.Fatalf("events %v", got)
	}
	for _, word := range []string{"the disk is full", fmt.Sprintf("seq %d", f.last().Seq),
		"run the same command again: factory merge request A", "next: factory merge request A"} {
		if !strings.Contains(r.stderr, word) {
			t.Errorf("the output does not say %q:\n%s", word, r.stderr)
		}
	}
	before = f.seq()
	f.ok(pOrch, "merge", "request", "A")
	if got := f.types(before); !reflect.DeepEqual(got, []string{"merge.requested"}) {
		t.Fatalf("events %v", got)
	}
	if got := dataOf(t, f.last())["repo"]; got != "walden-factory" {
		t.Errorf("repo %v", got)
	}
}

func TestCommands_R9_AC5_SecondMergeDone(t *testing.T) {
	f, item, integration := merging(t)
	f.ok(pOrch, "merge", "request", "A")
	f.mergeInto(integration, f.head(item))
	f.ok(noPane, "merge", "done", "A")
	f.refused(noPane, args("merge done A"), "already recorded", "next: factory show A")
}

func TestCommands_R9_AC7_OnlyTheLastRequest(t *testing.T) {
	f, item, integration := merging(t)
	x := f.head(item)
	f.ok(pOrch, "merge", "request", "A")
	f.commit(item, "b.txt", "later\n")
	f.ok(pOrch, "merge", "request", "A")
	f.gitIn(item, "reset", "-q", "--hard", x)

	before := f.seq()
	f.ok(pOrch, "merge", "request", "A")
	if got := f.types(before); !reflect.DeepEqual(got, []string{"merge.requested"}) {
		t.Fatalf("events %v", got)
	}
	wantRequest(t, f, f.last(), "walden-factory", item, integration)
}

func TestCommands_R9_AC7_AfterTheMerge(t *testing.T) {
	f, item, integration := merging(t)
	f.ok(pOrch, "merge", "request", "A")
	f.mergeInto(integration, f.head(item))
	f.ok(noPane, "merge", "done", "A")

	nothing := func() {
		t.Helper()
		before := f.seq()
		f.ok(pOrch, "merge", "request", "A")
		if got := f.types(before); len(got) != 0 {
			t.Fatalf("events %v", got)
		}
		if phase := f.item("A").Phase; phase != "integrated" {
			t.Fatalf("phase %q", phase)
		}
	}
	nothing()
	// A commit that nobody was assigned to make asks for nothing either.
	f.commit(item, "b.txt", "later\n")
	nothing()

	// Assigned again, the item can be asked for again.
	f.assigned("A", "wf-implementer", "fixes", "code")
	before := f.seq()
	f.ok(pOrch, "merge", "request", "A")
	if got := f.types(before); !reflect.DeepEqual(got, []string{"merge.requested"}) {
		t.Fatalf("events %v", got)
	}
	// The new request has no merge.done of its own yet.
	merge := f.mergeInto(integration, f.head(item))
	f.ok(noPane, "merge", "done", "A")
	wantDone(t, f, "walden-factory", merge, integration, true)
}

func TestCommands_R9_AC7_TheIntegrationHeadMoved(t *testing.T) {
	f, item, integration := merging(t)
	f.ok(pOrch, "merge", "request", "A")
	// Another item is merged first: the same commit is tried against a new head.
	f.mergeInto(integration, f.otherBranch("walden-factory", "other"))

	before := f.seq()
	f.ok(pOrch, "merge", "request", "A")
	if got := f.types(before); !reflect.DeepEqual(got, []string{"merge.requested"}) {
		t.Fatalf("events %v", got)
	}
	wantRequest(t, f, f.last(), "walden-factory", item, integration)
}
