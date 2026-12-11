package cli

import (
	"context"
	"flag"
	"math"

	"github.com/andrearaponi/walden-agentic-factory/internal/checks"
)

func init() {
	register(Command{
		Path:    []string{"preflight"},
		Usage:   "preflight <worktree> [<feature> ... | --all] [--factory <folder>]",
		Help:    "Check clean worktree, forbidden local paths, Walden evidence, and factory delivery checks.",
		Roles:   []string{anyone},
		Example: `factory preflight wt/app/feat-a --all`,
		Order:   300,
		Flags: func(fs *flag.FlagSet) {
			fs.Bool("all", false, "check Walden release evidence for the whole repository")
		},
		Args: [2]int{1, math.MaxInt},
		Run:  runPreflight,
	})
}

func runPreflight(c *Context) error {
	wt := c.arg(0)
	if wt == "" {
		return Wrong("worktree path must not be empty")
	}
	all := c.option("all") == "true"
	features := c.Args[1:]
	if all && len(features) > 0 {
		return Wrong("name the features, or give --all for the whole repository")
	}
	for _, feat := range features {
		if !checks.ValidFeatureName(feat) {
			return Wrong("feature %q is not a valid feature name", feat)
		}
	}

	code := checks.Preflight(context.Background(), checks.PreflightOptions{
		Factory:  c.Factory,
		Worktree: wt,
		Features: features,
		All:      all,
		Walden:   c.Env.Walden,
		Now:      c.Env.Now,
		Stdout:   c.Env.Stdout,
		Stderr:   c.Env.Stderr,
	})
	if code != 0 {
		return exitStatus(code)
	}
	return nil
}
