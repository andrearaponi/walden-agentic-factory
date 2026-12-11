package cli

// Recording the delivery merge: marks every integrated item as delivered so
// factory close knows its worktrees are no longer needed.

import (
	"errors"
	"flag"
	"fmt"
	"sort"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
)

func init() {
	register(Command{
		Path:    []string{"delivery", "merged"},
		Usage:   "delivery merged <head> [--outcome <text>] [--link <url>] [--text <text> | --file <path>] [--factory <folder>]",
		Help:    "Record that the delivery was merged, moving integrated items to delivered.",
		Args:    [2]int{1, 1},
		Roles:   []string{assistant},
		Example: `factory delivery merged 0123abc --link https://example.test/pr/1`,
		Order:   230,
		Flags: func(fs *flag.FlagSet) {
			options(fs, "outcome", "short outcome of the delivery", "link", "pull request or release URL")
			textOptions(fs)
		},
		Run: command(deliveryMerged),
	})
}

func deliveryMerged(c *Context) error {
	head := c.arg(0)
	if !shaForm.MatchString(head) {
		return Wrong("<head> is 7 to 40 hexadecimal digits, not %q", head)
	}
	text, _, err := c.text()
	if err != nil {
		return err
	}
	if err := c.caller("delivery merged"); err != nil {
		return err
	}
	_, state, err := c.state()
	if err != nil {
		return err
	}
	integrated := integratedItems(state)
	if len(integrated) == 0 {
		return Refuse("factory delivery merged: no item has phase integrated")
	}
	resolved, err := c.resolveDeliveryHead(integrated, head)
	if err != nil {
		return err
	}
	data := map[string]any{"head": resolved}
	if outcome := c.option("outcome"); outcome != "" {
		data["outcome"] = outcome
	}
	if link := c.option("link"); link != "" {
		data["link"] = link
	}
	if _, err := c.write("delivery.merged", "", data, text); err != nil {
		return err
	}
	ids := make([]string, len(integrated))
	for i, item := range integrated {
		ids[i] = item.ID
	}
	fmt.Fprintf(c.Env.Stdout, "delivered: %s\n", strings.Join(ids, ", "))
	return nil
}

// integratedItems returns every item currently in phase integrated, preserving
// the item.added order of state.Items.
func integratedItems(state *board.State) []*board.Item {
	var items []*board.Item
	for _, item := range state.Items {
		if item.Phase == "integrated" {
			items = append(items, item)
		}
	}
	return items
}

// resolveDeliveryHead resolves head to a 40-digit lowercase commit hash across
// the sorted unique repositories of the integrated items.
func (c *Context) resolveDeliveryHead(items []*board.Item, head string) (string, error) {
	itemPaths := map[string][]string{}
	for _, item := range items {
		for _, w := range item.Worktrees {
			itemPaths[w.Repo] = append(itemPaths[w.Repo], w.Path)
		}
	}
	repos := make([]string, 0, len(itemPaths))
	for repo := range itemPaths {
		repos = append(repos, repo)
	}
	sort.Strings(repos)

	foundDirs := map[string]string{}
	for _, repo := range repos {
		candidates := []string{
			c.folder("wt/" + repo + "/_main"),
			c.folder("wt/" + repo + "/" + integrationName),
		}
		for _, p := range itemPaths[repo] {
			candidates = append(candidates, c.folder(p))
		}
		for _, dir := range candidates {
			if isWorktree(dir) {
				foundDirs[repo] = dir
				break
			}
		}
	}
	if len(foundDirs) == 0 {
		return "", Refuse("factory delivery merged: cannot resolve %s: no git worktree exists on disk for %s",
			head, strings.Join(repos, ", "))
	}

	var resolved, resolvedRepo string
	for _, repo := range repos {
		dir, ok := foundDirs[repo]
		if !ok {
			continue
		}
		full, err := git.Resolve(dir, head)
		if errors.Is(err, git.ErrNotFound) {
			continue
		}
		if err != nil {
			return "", Refuse("factory delivery merged: %s: %v", repo, err)
		}
		full = strings.ToLower(full)
		if resolved == "" {
			resolved, resolvedRepo = full, repo
		} else if full != resolved {
			return "", Refuse("factory delivery merged: %s resolves to different commits in %s and %s",
				head, resolvedRepo, repo)
		}
	}
	if resolved == "" {
		return "", Refuse("factory delivery merged: %s does not resolve in %s (fetch the base branch first)",
			head, strings.Join(repos, ", "))
	}
	return resolved, nil
}
