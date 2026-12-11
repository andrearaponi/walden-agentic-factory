package cli

import (
	"context"
	"flag"

	wt "github.com/andrearaponi/walden-agentic-factory/internal/worktree"
)

func flagProvided(fs *flag.FlagSet, name string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}

func init() {
	register(worktreeMainCommand, worktreeAddCommand, worktreeIntegrationCommand, worktreeListCommand)
}

var worktreeMainCommand = Command{
	Path:    []string{"worktree", "main"},
	Usage:   "worktree main <repo> <checkout> [--base <ref>] [--factory <folder>]",
	Help:    "Create or update the detached _main worktree for a repository.",
	Roles:   []string{orchestrator, assistant},
	Example: `factory worktree main app /path/to/app`,
	Order:   340,
	Flags: func(fs *flag.FlagSet) {
		fs.String("base", "", "base ref (default: remote HEAD or <remote>/main)")
	},
	Args: [2]int{2, 2},
	Run: func(c *Context) error {
		repo := c.Args[0]
		checkout := c.Args[1]
		base := c.option("base")
		if !wt.ValidPathSegment(repo) {
			return Wrong("invalid repo name %q", repo)
		}
		if flagProvided(c.Flags, "base") && !wt.ValidOptionValue(base) {
			return Wrong("invalid --base %q", base)
		}
		err := wt.Main(context.Background(), wt.MainOptions{
			Factory:  c.Factory,
			Repo:     repo,
			Checkout: checkout,
			Base:     base,
			Stdout:   c.Env.Stdout,
		})
		if err != nil {
			return Refuse("%v", err)
		}
		return nil
	},
}

var worktreeAddCommand = Command{
	Path:    []string{"worktree", "add"},
	Usage:   "worktree add <repo> <checkout> <feature> [--base <ref>] [--branch <name>] [--factory <folder>]",
	Help:    "Create a worktree for a feature on a fresh untracked branch.",
	Roles:   []string{orchestrator, assistant},
	Example: `factory worktree add app /path/to/app feat-a`,
	Order:   350,
	Flags: func(fs *flag.FlagSet) {
		fs.String("base", "", "base ref (default: remote HEAD or <remote>/main)")
		fs.String("branch", "", "branch name (default: [<BRANCH_PREFIX>/]<feature>)")
	},
	Args: [2]int{3, 3},
	Run: func(c *Context) error {
		repo := c.Args[0]
		checkout := c.Args[1]
		feature := c.Args[2]
		base := c.option("base")
		branch := c.option("branch")
		if !wt.ValidPathSegment(repo) {
			return Wrong("invalid repo name %q", repo)
		}
		if !wt.ValidPathSegment(feature) {
			return Wrong("invalid feature name %q", feature)
		}
		if flagProvided(c.Flags, "base") && !wt.ValidOptionValue(base) {
			return Wrong("invalid --base %q", base)
		}
		if flagProvided(c.Flags, "branch") && !wt.ValidOptionValue(branch) {
			return Wrong("invalid --branch %q", branch)
		}
		err := wt.Add(context.Background(), wt.AddOptions{
			Factory:  c.Factory,
			Repo:     repo,
			Checkout: checkout,
			Feature:  feature,
			Base:     base,
			Branch:   branch,
			Stdout:   c.Env.Stdout,
		})
		if err != nil {
			return Refuse("%v", err)
		}
		return nil
	},
}

var worktreeIntegrationCommand = Command{
	Path:    []string{"worktree", "integration"},
	Usage:   "worktree integration <repo> <checkout> [--base <ref>] [--branch <name>] [--factory <folder>]",
	Help:    "Create the local-only _integration worktree for a repository.",
	Roles:   []string{orchestrator, assistant},
	Example: `factory worktree integration app /path/to/app`,
	Order:   360,
	Flags: func(fs *flag.FlagSet) {
		fs.String("base", "", "base ref (default: remote HEAD or <remote>/main)")
		fs.String("branch", "", "branch name (default: [<BRANCH_PREFIX>/]integration-<slug(ROUND)>)")
	},
	Args: [2]int{2, 2},
	Run: func(c *Context) error {
		repo := c.Args[0]
		checkout := c.Args[1]
		base := c.option("base")
		branch := c.option("branch")
		if !wt.ValidPathSegment(repo) {
			return Wrong("invalid repo name %q", repo)
		}
		if flagProvided(c.Flags, "base") && !wt.ValidOptionValue(base) {
			return Wrong("invalid --base %q", base)
		}
		if flagProvided(c.Flags, "branch") && !wt.ValidOptionValue(branch) {
			return Wrong("invalid --branch %q", branch)
		}
		err := wt.Integration(context.Background(), wt.IntegrationOptions{
			Factory:  c.Factory,
			Repo:     repo,
			Checkout: checkout,
			Base:     base,
			Branch:   branch,
			Stdout:   c.Env.Stdout,
		})
		if err != nil {
			return Refuse("%v", err)
		}
		return nil
	},
}

var worktreeListCommand = Command{
	Path:    []string{"worktree", "list"},
	Usage:   "worktree list [--factory <folder>]",
	Help:    "List all git worktrees under wt/ with branch, commit, and dirty count.",
	Args:    [2]int{0, 0},
	Roles:   []string{orchestrator, assistant},
	Example: `factory worktree list`,
	Order:   370,
	Run: func(c *Context) error {
		err := wt.List(wt.ListOptions{
			Factory: c.Factory,
			Stdout:  c.Env.Stdout,
		})
		if err != nil {
			return Refuse("%v", err)
		}
		return nil
	},
}
