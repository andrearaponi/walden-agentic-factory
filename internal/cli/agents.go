package cli

import (
	"context"
	"flag"
	"math"

	"github.com/andrearaponi/walden-agentic-factory/internal/agents"
)

// startOptions are the options of the two commands that start workers.
func startOptions(c *Context) agents.Options {
	o := agentsOptions(c)
	o.Gate = newStartGate(c)
	o.StartHook = c.Env.StartHook
	return o
}

func agentsOptions(c *Context) agents.Options {
	return agents.Options{
		Factory: c.Factory,
		Stdout:  c.Env.Stdout,
		Stderr:  c.Env.Stderr,
		Now:     c.Env.Now,
		After:   c.Env.After,
		Herdr:   c.Env.Herdr,
	}
}

func flagBoolVal(fs *flag.FlagSet, name string) bool {
	if f := fs.Lookup(name); f != nil {
		if getter, ok := f.Value.(flag.Getter); ok {
			if b, ok := getter.Get().(bool); ok {
				return b
			}
		}
	}
	return false
}

func flagStringVal(fs *flag.FlagSet, name string) string {
	if f := fs.Lookup(name); f != nil {
		return f.Value.String()
	}
	return ""
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

func init() {
	register(agentsUpCommand, agentsAddCommand, agentsRemoveCommand, agentsListCommand, agentsKindsCommand,
		agentsSendCommand, agentsReadCommand, agentsSkillCommand, agentsCommandsCommand)
}

var agentsUpCommand = Command{
	Path:    []string{"agents", "up"},
	Usage:   "agents up [--dry-run] [--factory <folder>]",
	Help:    "Start each enabled agent of team.tsv in a Herdr Core terminal.",
	Roles:   []string{assistant},
	Example: `factory agents up --dry-run`,
	Order:   390,
	Flags: func(fs *flag.FlagSet) {
		fs.Bool("dry-run", false, "preview terminal names, folder and arguments without starting agents")
	},
	Args: [2]int{0, 0},
	Run: func(c *Context) error {
		if err := agents.Up(context.Background(), startOptions(c), flagBoolVal(c.Flags, "dry-run")); err != nil {
			return Refuse("agents: %v", err)
		}
		return nil
	},
}

var agentsAddCommand = Command{
	Path:    []string{"agents", "add"},
	Usage:   "agents add <name> [--like <other>] [--dry-run] [--factory <folder>]",
	Help:    "Start an agent from team.tsv, or clone another row under a new name.",
	Roles:   []string{assistant},
	Example: `factory agents add implementer3 --like implementer`,
	Order:   400,
	Flags: func(fs *flag.FlagSet) {
		fs.String("like", "", "name of an existing agent in team.tsv to copy")
		fs.Bool("dry-run", false, "preview the terminal name, folder and arguments without starting the agent")
	},
	Args: [2]int{1, 1},
	Run: func(c *Context) error {
		like := flagStringVal(c.Flags, "like")
		if flagWasSet(c.Flags, "like") && like == "" {
			return Wrong("--like needs the name of an agent of team.tsv")
		}
		if err := agents.Add(context.Background(), startOptions(c), c.Args[0], like, flagBoolVal(c.Flags, "dry-run")); err != nil {
			return Refuse("agents: %v", err)
		}
		return nil
	},
}

var agentsRemoveCommand = Command{
	Path:    []string{"agents", "remove"},
	Usage:   "agents remove <name> [--force] [--factory <folder>]",
	Help:    "Stop the verified terminal and disable the agent's row in team.tsv.",
	Roles:   []string{assistant},
	Example: `factory agents remove implementer3`,
	Order:   410,
	Flags: func(fs *flag.FlagSet) {
		fs.Bool("force", false, "stop a verified worker even while it is working")
	},
	Args: [2]int{1, 1},
	Run: func(c *Context) error {
		if err := agents.Remove(context.Background(), agentsOptions(c), c.Args[0], flagBoolVal(c.Flags, "force")); err != nil {
			return Refuse("agents: %v", err)
		}
		return nil
	},
}

var agentsListCommand = Command{
	Path:    []string{"agents", "list"},
	Usage:   "agents list [--factory <folder>]",
	Help:    "Show the registered addresses and live Core state of the team.",
	Args:    [2]int{0, 0},
	Roles:   []string{anyone},
	Example: `factory agents list`,
	Order:   420,
	Run: func(c *Context) error {
		if err := agents.List(context.Background(), agentsOptions(c)); err != nil {
			return Refuse("agents: %v", err)
		}
		return nil
	},
}

var agentsCommandsCommand = Command{
	Path:    []string{"agents", "commands"},
	Usage:   "agents commands <name> [--old <address>] [--factory <folder>]",
	Help:    "Write to a private file the commands that a person runs for a worker's terminal.",
	Roles:   []string{assistant, "orchestrator"},
	Example: `factory agents commands implementer`,
	Order:   425,
	Flags: func(fs *flag.FlagSet) {
		fs.String("old", "", "address of a retired launch of this name")
	},
	Args: [2]int{1, 1},
	Run: func(c *Context) error {
		if err := c.caller("agents commands"); err != nil {
			return err
		}
		old := flagStringVal(c.Flags, "old")
		if flagWasSet(c.Flags, "old") && old == "" {
			return Wrong("--old needs the address of a retired launch")
		}
		if err := agents.Commands(context.Background(), agentsOptions(c), c.Args[0], old); err != nil {
			return Refuse("agents commands: %v", err)
		}
		return nil
	},
}

var agentsKindsCommand = Command{
	Path:    []string{"agents", "kinds"},
	Usage:   "agents kinds [--json] [--factory <folder>]",
	Help:    "List the agent CLIs known to factory agents.",
	Roles:   []string{assistant},
	Example: `factory agents kinds --json`,
	Order:   430,
	Flags: func(fs *flag.FlagSet) {
		fs.Bool("json", false, "print the known CLIs as JSON")
	},
	Args: [2]int{0, 0},
	Run: func(c *Context) error {
		if err := agents.Kinds(c.Env.Stdout, flagBoolVal(c.Flags, "json")); err != nil {
			return Refuse("agents: %v", err)
		}
		return nil
	},
}

var agentsSkillCommand = Command{
	Path:    []string{"agents", "skill"},
	Usage:   "agents skill <path>... [--factory <folder>]",
	Help:    "Show who hid a skill, for each agent CLI: its author, or the operator's settings.",
	Roles:   []string{assistant},
	Example: `factory agents skill ~/.agents/skills/accessibility`,
	Order:   440,
	Args:    [2]int{1, math.MaxInt},
	Run: func(c *Context) error {
		if err := agents.SkillMarks(c.Env.Stdout, c.Args); err != nil {
			return Refuse("agents: %v", err)
		}
		return nil
	},
}
