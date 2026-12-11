package cli

import (
	"context"

	"github.com/andrearaponi/walden-agentic-factory/internal/checks"
)

func init() {
	register(Command{
		Path:    []string{"validate-ci"},
		Usage:   "validate-ci <worktree> [<version>] [--factory <folder>]",
		Help:    "Validate every specification in a worktree with the Walden version pinned by its CI.",
		Args:    [2]int{1, 2},
		Roles:   []string{anyone},
		Example: `factory validate-ci wt/app/feat-a`,
		Order:   310,
		Run:     runValidateCI,
	})
}

func runValidateCI(c *Context) error {
	wt := c.arg(0)
	if wt == "" {
		return Wrong("worktree path must not be empty")
	}
	ver := ""
	if len(c.Args) == 2 {
		ver = c.arg(1)
		if !checks.ValidVersion(ver) {
			return Wrong("version %q is not valid", ver)
		}
	}

	code := checks.ValidateCI(context.Background(), checks.ValidateCIOptions{
		Factory:   c.Factory,
		Worktree:  wt,
		Version:   ver,
		Walden:    c.Env.Walden,
		Installer: c.Env.GoInstaller,
		Stdout:    c.Env.Stdout,
		Stderr:    c.Env.Stderr,
	})
	if code != 0 {
		return exitStatus(code)
	}
	return nil
}
