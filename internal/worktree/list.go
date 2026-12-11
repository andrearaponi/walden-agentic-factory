package worktree

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/andrearaponi/walden-agentic-factory/internal/git"
)

// ListOptions configures listing git worktrees under <factory>/wt.
type ListOptions struct {
	Factory string
	Stdout  io.Writer
}

// List scans <factory>/wt/<repo>/<name> in sorted order, skipping non-directories,
// symlinks, and non-worktree directories, and prints one tabular line per git worktree.
func List(opts ListOptions) error {
	absFactory, err := validateFactory(opts.Factory)
	if err != nil {
		return err
	}
	out := opts.Stdout
	if out == nil {
		out = io.Discard
	}
	wtRoot := filepath.Join(absFactory, "wt")
	repos, err := os.ReadDir(wtRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", wtRoot, err)
	}
	for _, repo := range repos {
		if !repo.IsDir() {
			continue
		}
		repoPath := filepath.Join(wtRoot, repo.Name())
		entries, err := os.ReadDir(repoPath)
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", repoPath, err)
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dir := filepath.Join(repoPath, entry.Name())
			if !isWorktreeTop(dir) {
				continue
			}
			branch, err := git.CurrentBranch(dir)
			if err != nil {
				return err
			}
			if branch == "" {
				branch = "(detached)"
			}
			dirty, err := git.DirtyTrackedCount(dir)
			if err != nil {
				return err
			}
			short, err := git.ShortHead(dir)
			if err != nil {
				return err
			}
			rel := "wt/" + repo.Name() + "/" + entry.Name()
			if _, err := fmt.Fprintf(out, "%-44s %-44s %s  %d uncommitted\n", rel, branch, short, dirty); err != nil {
				return err
			}
		}
	}
	return nil
}
