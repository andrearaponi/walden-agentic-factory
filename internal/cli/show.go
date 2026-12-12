package cli

// factory show: the text of the board of an item or of a round step. It reads
// the log, takes no lock and writes no file.

import (
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

func init() {
	register(Command{
		Path:    []string{"show"},
		Usage:   "show (<item> | --step <" + strings.Join(board.RoundStepNames(), "|") + ">) [--factory <folder>]",
		Help:    "Print the board of an item, or of a step of the round.",
		Args:    [2]int{0, 1},
		Roles:   []string{anyone},
		Example: `factory show A`,
		Order:   260,
		Flags:   func(fs *flag.FlagSet) { options(fs, "step", "a step of the round, in place of an item") },
		Run:     command(show),
	})
}

func joinOr(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	default:
		return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
	}
}

func show(c *Context) error {
	id, step := c.arg(0), c.option("step")
	rounds := joinOr(board.RoundStepNames())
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
	// The text is the one of the views, so that the terminal and the file of
	// the board cannot disagree.
	text, err := view.New(c.Factory, c.Env.Stderr).Text(id, step)
	var (
		none *view.NoBoardError
		path *view.FileError
	)
	switch {
	case errors.As(err, &none), errors.As(err, &path):
		return RefuseNext(c.helpOfPane(), "factory show: %v", err)
	case err != nil:
		return RefuseNext("factory log verify", "factory show: %v", err)
	}
	_, err = io.WriteString(c.Env.Stdout, text)
	return err
}
