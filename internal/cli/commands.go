package cli

import (
	"fmt"
	"sort"
	"strings"

	skill "github.com/andrearaponi/walden-agentic-factory"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

const (
	// orderDefault places commands without an explicit Order after ordered
	// commands (and before help in `factory help <role>`), sorted by path.
	orderDefault = 10000
	// orderLast pins a command (such as help) after unordered commands in
	// `factory help <role>`.
	orderLast = 20000
)

// commands is the table of commands of the binary, populated by register calls
// in each command file's init.
var commands []Command

// register adds one or more commands to the binary's command table, keeping
// the table in deterministic order independent of file init order.
func register(cmds ...Command) {
	for _, c := range cmds {
		if len(c.Path) == 0 {
			panic("cli: command has empty Path")
		}
		for _, word := range c.Path {
			if word == "" {
				panic("cli: command Path contains empty word")
			}
		}
		name := commandName(c)
		if findCommand(name) != nil {
			panic(fmt.Sprintf("cli: duplicate command %q", name))
		}
		if len(c.Roles) > 0 {
			for _, r := range c.Roles {
				if r != anyone && r != holder && !contains(roles, r) {
					panic(fmt.Sprintf("cli: command %q has unknown role %q", name, r))
				}
			}
			if c.Example == "" {
				panic(fmt.Sprintf("cli: command %q admits roles but has no Example", name))
			}
		}
		for r, ex := range c.ByRole {
			if !contains(roles, r) {
				panic(fmt.Sprintf("cli: command %q has ByRole for unknown role %q", name, r))
			}
			if ex.Usage == "" || ex.Call == "" {
				panic(fmt.Sprintf("cli: command %q has incomplete ByRole[%q]", name, r))
			}
		}
		commands = append(commands, c)
	}
	sort.SliceStable(commands, func(i, j int) bool {
		ki, kj := mainOrderKey(commands[i]), mainOrderKey(commands[j])
		if ki != kj {
			return ki < kj
		}
		return commandName(commands[i]) < commandName(commands[j])
	})
}

func commandName(c Command) string { return strings.Join(c.Path, " ") }

func findCommand(name string) *Command {
	for i := range commands {
		if commandName(commands[i]) == name {
			return &commands[i]
		}
	}
	return nil
}

func mainOrderKey(c Command) int {
	if c.Order == 0 {
		return orderDefault
	}
	return c.Order
}

func helpOrderKey(c Command) int {
	if c.HelpOrder != 0 {
		return c.HelpOrder
	}
	if c.Order != 0 {
		return c.Order
	}
	return orderDefault
}

func init() {
	register(
		Command{
			Path:  []string{"log", "verify"},
			Usage: "log verify [--factory <folder>]",
			Help:  "Check every line of the log of the round.",
			Order: 10,
			Run:   logVerify,
		},
		Command{
			Path:  []string{"version"},
			Usage: "version [--factory <folder>]",
			Help:  "Print the version of the binary.",
			Order: 20,
			Run:   version,
		},
	)
}

func version(c *Context) error {
	fmt.Fprintf(c.Env.Stdout, "factory %s\n", skill.Version())
	return nil
}

func logVerify(c *Context) error {
	report := eventlog.Verify(c.Factory)
	if report.Err != nil {
		return Refuse("%v", report.Err)
	}
	var wrong []string
	for _, p := range report.Problems {
		// One line each, whatever the log holds.
		wrong = append(wrong, fmt.Sprintf("line %d: %s", p.Line, strings.ReplaceAll(p.Err.Error(), "\n", `\n`)))
	}
	if report.Cut > 0 {
		wrong = append(wrong, fmt.Sprintf("the last line is cut: %d bytes with no newline after them; the next append removes them", report.Cut))
	}
	if len(report.Problems) > 0 {
		wrong = append(wrong, eventlog.Remedy)
	}
	switch {
	case len(wrong) > 0:
		return Refuse("%s", strings.Join(wrong, "\n"))
	case report.Events == 0:
		fmt.Fprintln(c.Env.Stdout, "log: no events")
	default:
		fmt.Fprintf(c.Env.Stdout, "log: %d events, last seq %d\n", report.Events, report.LastSeq)
	}
	return nil
}
