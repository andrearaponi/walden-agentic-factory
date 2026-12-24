package setup

import (
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// TestProgressC5 reads the guides of the page: the commands of the guide of the
// supervisor have to be read as their forms.
func TestProgressC5(t *testing.T) {
	root := repoRoot(t)
	running := reviewText(t, root, "references/running.md")

	var kinds []string
	for _, line := range strings.Split(running, "\n") {
		text, found := strings.CutPrefix(line, `bin/factory note --text "`)
		if !found || !strings.HasPrefix(text, "project estimate:") {
			continue
		}
		text, found = strings.CutSuffix(text, `"`)
		if !found {
			t.Fatalf("the command is not whole: %q", line)
		}
		note, is := round.LastProjectEstimate([]board.Event{
			{At: "2026-01-01T00:00:00.000Z", Actor: "assistant", Type: "note", Text: text}})
		if !is {
			t.Fatalf("not an estimate note: %q", text)
		}
		kind := note.Kind
		switch {
		case kind == round.EstimateGiven && note.To.IsZero():
			kind = "a time"
		case kind == round.EstimateGiven:
			kind = "a range"
		}
		kinds = append(kinds, kind)
	}
	if got := strings.Join(kinds, ", "); got != "a time, a range, none" {
		t.Errorf("the commands of the guide are read as %q", got)
	}

	reviewClauses(t, running,
		"**Progress.** The page of `bin/factory view` begins each factory with a part Progress",
		"None of it needs telemetry. An estimate is no promise.",
		"An item whose next step is not given may be held back for another one, and the page cannot tell.",
		"The note names no item: in a note on an item the line is no estimate.",
		"Write one during an ordinary status update, and again when it no longer holds, for example after a pause.",
		"Without one the page says that the total cannot be estimated.",
	)
	reviewClauses(t, reviewText(t, root, "README.md"),
		"The page begins with Progress: what is done and what is left, who works, what holds up the end, "+
			"how long each open step has taken and, when the assistant has written one, its estimate for the whole project.",
		"An estimate is no promise, and none of this needs telemetry.",
		"An item whose next step is not given may be held back for another one, and the page cannot tell.",
	)
	reviewClauses(t, reviewText(t, root, "SKILL.md"),
		"Write the estimate on the board too, as [running.md](references/running.md) says for the page.")
}
