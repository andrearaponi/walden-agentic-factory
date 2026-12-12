package cli

// The commands that anyone runs: note and signal.

import (
	"flag"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

func init() {
	register(
		Command{
			Path:      []string{"note"},
			Usage:     "note [<item>] [--section <section>] (--text <text> | --file <path>) [--factory <folder>]",
			Help:      "Write a note in a section of an item, or of the round.",
			Args:      [2]int{0, 1},
			Roles:     []string{anyone},
			Example:   `factory note A --section implementation --file note.md`,
			Order:     30,
			HelpOrder: 100,
			Flags: func(fs *flag.FlagSet) {
				fs.String("section", "log", "one of "+strings.Join(board.Sections(), ", "))
				textOptions(fs)
			},
			Run: command(func(c *Context) error {
				section := c.option("section")
				if !contains(board.Sections(), section) {
					return Wrong("no section %q: the sections are %s", section, strings.Join(board.Sections(), ", "))
				}
				text, err := c.required()
				if err != nil {
					return err
				}
				if err := c.caller("note"); err != nil {
					return err
				}
				_, state, err := c.state()
				if err != nil {
					return err
				}
				c.known(state, c.arg(0))
				_, err = c.write("note", c.arg(0), map[string]any{"section": section}, text)
				return err
			}),
		},
		Command{
			Path:      []string{"signal"},
			Usage:     "signal <fact> --source <source> [--factory <folder>]",
			Help:      "Record a fact about the process, with where it comes from.",
			Args:      [2]int{1, 1},
			Roles:     []string{anyone},
			Example:   `factory signal "a verify waited 20 minutes for the lock" --source "the log of A"`,
			Order:     40,
			HelpOrder: 110,
			Flags:     func(fs *flag.FlagSet) { options(fs, "source", "where the fact comes from") },
			Run: command(func(c *Context) error {
				source := c.option("source")
				if source == "" {
					return Wrong("give the source of the fact with --source")
				}
				if err := c.caller("signal"); err != nil {
					return err
				}
				_, err := c.write("signal", "", map[string]any{"fact": c.arg(0), "source": source}, "")
				return err
			}),
		},
	)
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
