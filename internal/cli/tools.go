package cli

import (
	"flag"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/tools"
)

func init() {
	register(Command{
		Path:    []string{"tools"},
		Usage:   `tools [--since "YYYY-MM-DD HH:MM"] [--cwd <dir>] [--pi-sessions <dir>] [--claude-projects <dir>] [--factory <folder>]`,
		Help:    "Print tool calls, command kinds, failures, and durations for the round as Markdown.",
		Roles:   []string{anyone},
		Example: `factory tools`,
		Args:    [2]int{0, 0},
		Flags: func(fs *flag.FlagSet) {
			options(fs,
				"since", `count only responses from this local time on ("YYYY-MM-DD HH:MM")`,
				"cwd", "folder whose sessions to inspect (default: the factory folder)",
				"pi-sessions", "base folder for pi sessions (default: ~/.pi/agent/sessions)",
				"claude-projects", "base folder for Claude Code projects (default: ~/.claude/projects or $CLAUDE_CONFIG_DIR/projects)",
			)
		},
		Run: runTools,
	})
}

func runTools(c *Context) error {
	zone := c.zone()

	var since *time.Time
	if c.given("since") {
		t, err := tools.ParseSince(c.option("since"), zone)
		if err != nil {
			return Wrong("%v", err)
		}
		since = &t
	}

	for _, name := range []string{"cwd", "pi-sessions", "claude-projects"} {
		if c.given(name) && c.option(name) == "" {
			return Wrong("--%s must not be empty", name)
		}
	}

	targetDir := c.Factory
	if c.given("cwd") {
		targetDir = c.option("cwd")
	}

	summaries, folders, err := tools.Read(tools.Options{
		TargetDir:         targetDir,
		PiSessionsDir:     c.option("pi-sessions"),
		ClaudeProjectsDir: c.option("claude-projects"),
		Since:             since,
	})
	if err != nil {
		return Refuse("factory tools: %v", err)
	}
	rep := tools.Aggregate(summaries, folders)
	if err := tools.Format(c.Env.Stdout, rep); err != nil {
		return Refuse("factory tools: %v", err)
	}
	return nil
}
