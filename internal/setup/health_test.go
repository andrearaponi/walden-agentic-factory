package setup

import (
	"strings"
	"testing"
)

func TestHealthC4(t *testing.T) {
	root := repoRoot(t)
	running := reviewText(t, root, "references/running.md")
	readme := reviewText(t, root, "README.md")
	lessons := reviewText(t, root, "references/lessons.md")

	reviewClauses(t, running,
		"\n\n**Health.** `bin/factory status` and the page of `bin/factory view` have a section Health, read from the event log alone: who has the next move and for how long, what each item last produced, how many fixes it had after round 0 and after a code review, what its last review and that of the integration left open, and the round step closed last. Whether an agent works changes nothing there. A wait is a fact and not a fault: the orchestrator can hold a step back for an item that depends on another one, and the log does not say why. A closed step is a result and not always a success: its closing line says which. The time next to an open step counts from its assignment, and that of a wait from the event that made it due. `before last fixes` means that no review has followed the last fixes, so the findings can be corrected already. `reclosed` means that the integration was closed again after that review and not reviewed again. When very large counts leave no room for their words, they stand in rows such as `3/0/12`, with all their digits, and a key above says what each place counts. Nobody is named for a finding, because the log does not say who has its correction now. Items merged after a delivery are counted as `integrated since`, and no second delivery is shown as due. When a line of the log is damaged, Health says that it is unknown until the log is repaired.\n\n",
		"The default output and `--for operator` do not have that section, and `--json` format 1 has neither it nor Health.",
	)
	reviewClauses(t, readme,
		"the items with who holds each and what it waits for, Health, which says who has the next move and what each item last produced, the agents",
		"`bin/factory status --json` prints them as data, without Health, for a program of your own.",
	)
	reviewClauses(t, lessons,
		"\n12. A line of the board that a command can read for each hand-off: who was given which step, and when. `bin/factory status` sees a commit that no line follows, and its section Health now shows a step that was closed and has no next one, with its age. Before that, in one round five steps waited 27 to 42 minutes that way, and nothing showed them. A line for each hand-off is still a proposal.\n",
	)

	for text, gone := range map[string]string{
		running: "stay unchanged",
		readme:  "prints the same facts as data",
	} {
		if strings.Contains(text, gone) {
			t.Errorf("a sentence that is no longer true is still there: %q", gone)
		}
	}
}
