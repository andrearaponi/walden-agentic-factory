package cli

// factory help <role>: each registered command whose Roles admit the role,
// with its usage and one example.

import (
	"fmt"
	"sort"
	"strings"
)

func init() {
	register(Command{
		Path:      []string{"help"},
		Usage:     "help <" + strings.Join(roles, "|") + "> [--factory <folder>]",
		Help:      "List the commands that a role runs, each with an example.",
		Args:      [2]int{1, 1},
		Roles:     []string{anyone},
		Example:   `factory help reviewer`,
		Order:     438,
		HelpOrder: orderLast,
		Run: command(func(c *Context) error {
			role := c.arg(0)
			if !contains(roles, role) {
				return Wrong("no role %q: the roles are %s", role, strings.Join(roles, ", "))
			}
			for _, cmd := range helpCommands() {
				if !admitsRoles(cmd.Roles, role) {
					continue
				}
				shown := RoleExample{
					Usage: strings.TrimSuffix(cmd.Usage, " [--factory <folder>]"),
					Call:  cmd.Example,
				}
				if own, found := cmd.ByRole[role]; found {
					shown = own
				}
				fmt.Fprintf(c.Env.Stdout, "factory %s\n  example: %s\n", shown.Usage, shown.Call)
			}
			return nil
		}),
	})
}

// helpCommands returns all commands that participate in `factory help <role>`,
// ordered by HelpOrder (falling back to Order) and then by command path.
func helpCommands() []Command {
	var list []Command
	for _, c := range commands {
		if len(c.Roles) == 0 {
			continue
		}
		list = append(list, c)
	}
	sort.SliceStable(list, func(i, j int) bool {
		ki, kj := helpOrderKey(list[i]), helpOrderKey(list[j])
		if ki != kj {
			return ki < kj
		}
		return commandName(list[i]) < commandName(list[j])
	})
	return list
}
