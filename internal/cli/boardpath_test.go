package cli

// item add and the board path of an item: no two items of a log share one.

import (
	"strconv"
	"strings"
	"testing"
)

// newItem is a call of item add. Without a feature the item is a maintenance
// one, and its board takes the name of the worktree.
func newItem(id, feature, worktree string) []string {
	call := []string{"item", "add", id, "--title", "t", "--source", "s",
		"--worktree", "walden-factory=wt/walden-factory/" + worktree}
	if feature == "" {
		return append(call, "--kind", "maintenance")
	}
	return append(call, "--kind", "feature", "--feature", feature)
}

func TestCommands_R3_AC10_SharedBoardPath(t *testing.T) {
	f := newFixture(t)
	f.addItem("A", "event-log", "event-log", "walden-factory") // board/A-event-log.md
	shared := [][]string{
		newItem("A-event", "log", "z"),
		newItem("a", "event-log", "z"),
		newItem("a-event", "", "log"),
		// Of several worktrees the first names the board.
		append(newItem("a-event", "", "log"), "--worktree", "walden=wt/walden/x"),
	}
	for _, call := range shared {
		f.refused(pOrch, call, "item A ", "board/A-event-log.md")
	}

	// A dropped item keeps its board.
	f.ok(noPane, "decide", "--item", "A", "--text", "drop it")
	f.ok(pOrch, "drop", "A", "--decision", strconv.FormatInt(f.seq(), 10))
	f.refused(pOrch, shared[1], "item A ", "board/A-event-log.md")

	f.ok(pOrch, newItem("A-event", "other", "z")...)
	wantType(t, f, "item.added")

	// The same id is for the check of the log to refuse.
	r := f.refused(pOrch, newItem("A", "event-log", "event-log"), "A")
	if strings.Contains(r.stderr, "board/") {
		t.Errorf("the same id was refused for its board path:\n%s", r.stderr)
	}
}

func TestCommands_R12_AC2_SharedBoardPath(t *testing.T) {
	f := newFixture(t)
	f.addItem("A", "event-log", "event-log", "walden-factory")
	r := f.refused(pOrch, newItem("a", "event-log", "z"))
	if !strings.HasSuffix(r.stderr, "\nnext: factory show A\n") {
		t.Errorf("%swant next: factory show A", r.stderr)
	}
	f.ok(pOrch, "show", "A")
}
