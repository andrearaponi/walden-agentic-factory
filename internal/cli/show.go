package cli

// factory show: the text of the board of an item or of a round step. It reads
// the log, takes no lock and writes no file.

import (
	"flag"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

var showCommand = Command{
	Path:  []string{"show"},
	Usage: "show (<item> | --step <integration|test>) [--factory <folder>]",
	Help:  "Print the board of an item, or of a step of the round.",
	Args:  [2]int{0, 1},
	Flags: func(fs *flag.FlagSet) { options(fs, "step", "a step of the round, in place of an item") },
	Run:   command(show),
}

func show(c *Context) error {
	id, step := c.arg(0), c.option("step")
	rounds := strings.Join(board.RoundStepNames(), " or ")
	switch {
	case id != "" && c.given("step"):
		return Wrong("give an item, or --step with a step of the round (%s), not both", rounds)
	case c.given("step") && !board.RoundStep(step):
		return Wrong("--step is a step of the round: %s, not %q", rounds, step)
	case id == "" && !c.given("step"):
		return Wrong("give an item, or --step %s", rounds)
	}
	_, state, err := c.state()
	if err != nil {
		return RefuseNext("factory log verify", "factory show: %v", err)
	}
	if id != "" {
		var ids []string
		found := false
		for _, item := range state.Items {
			ids = append(ids, item.ID)
			found = found || item.ID == id
		}
		if !found {
			return RefuseNext(c.helpOfPane(), "factory show: no item %q. The items of the log are: %s",
				id, strings.Join(ids, ", "))
		}
	}
	// The text of a board comes from the package of the views, which is not
	// part of the binary yet.
	return RefuseNext(c.helpOfPane(), "factory show: this build cannot print a board yet")
}
