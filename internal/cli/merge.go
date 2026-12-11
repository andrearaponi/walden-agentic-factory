package cli

// The merges of an item into the integration branch of each repository: the
// request with the tree that git predicts, and the merge that was made. Neither
// command merges anything.

import (
	"flag"
	"sort"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
)

// itemOfMerge is the item of a merge command and its worktrees, in the order of
// the repository names.
func (c *Context) itemOfMerge(command string) (scope, []board.Event, []worktree, error) {
	if err := c.caller(command); err != nil {
		return scope{}, nil, nil, err
	}
	events, state, err := c.state()
	if err != nil {
		return scope{}, nil, nil, err
	}
	s, err := c.scope(state, c.arg(0), "")
	if err != nil {
		return scope{}, nil, nil, err
	}
	all, err := c.worktrees(s)
	sort.SliceStable(all, func(i, j int) bool { return all[i].repo < all[j].repo })
	return s, events, all, err
}

// integrationHead is the integration worktree of a repository and the commit it
// is at.
func (c *Context) integrationHead(repo string) (worktree, string, error) {
	w := c.integration(repo)
	if !isWorktree(w.dir) {
		return w, "", Refuse("factory: %s is missing: it is the integration worktree of %s", w.path, repo)
	}
	head, err := git.Head(w.dir)
	return w, head, err
}

func init() {
	register(mergeRequestCommand, mergeDoneCommand)
}

var mergeRequestCommand = Command{
	Path:    []string{"merge", "request"},
	Usage:   "merge request <item> [--factory <folder>]",
	Help:    "Ask for the merge of an item, checked against the integration head.",
	Args:    [2]int{1, 1},
	Roles:   []string{orchestrator},
	Example: `factory merge request A`,
	Order:   210,
	Run:     command(mergeRequest),
}

func mergeRequest(c *Context) error {
	s, events, all, err := c.itemOfMerge("merge request")
	if err != nil {
		return err
	}

	// Every repository is checked before the first request is written.
	var (
		requests  []map[string]any
		conflicts []string
	)
	for _, w := range all {
		integration, against, err := c.integrationHead(w.repo)
		if err != nil {
			return err
		}
		commit, err := git.Head(w.dir)
		if err != nil {
			return err
		}
		tree, files, err := git.MergeTree(integration.dir, against, commit)
		if err != nil {
			return err
		}
		if len(files) > 0 {
			conflicts = append(conflicts, w.repo+": "+strings.Join(files, ", "))
			continue
		}
		requests = append(requests, map[string]any{"repo": w.repo, "branch": w.branch, "commit": commit,
			"against": against, "tree": tree})
	}
	if len(conflicts) > 0 {
		return Refuse("factory merge request: conflicts in %s\nIn the worktree of the item, merge the integration head "+
			"into the item's branch, resolve, commit, and ask again.", strings.Join(conflicts, "; "))
	}

	c.again = "factory merge request " + s.id()
	for _, request := range requests {
		if requested(s.item, assignedLast(events, s.id()), request) {
			continue
		}
		if _, err := c.write("merge.requested", s.id(), request, ""); err != nil {
			return err
		}
	}
	return nil
}

// assignedLast is the seq of the last assignment of an item, or 0.
func assignedLast(events []board.Event, item string) int64 {
	var last int64
	for _, e := range events {
		if e.Type == "item.assigned" && e.Item != nil && *e.Item == item {
			last = e.Seq
		}
	}
	return last
}

// lastRequest is the last merge.requested of a repository, or nil, and whether
// a merge.done of that repository follows it.
func lastRequest(item *board.Item, repo any) (request *board.Merge, done bool) {
	for i := range item.Merges {
		switch m := &item.Merges[i]; {
		case m.Repo != repo:
		case m.Done:
			done = true
		default:
			request, done = m, false
		}
	}
	return request, done
}

// requested says whether the last request of the repository leaves nothing to
// ask. One older than the last assignment no longer lets a merge be recorded.
// Otherwise a recorded merge is final, and only the same commit against the same
// head is the same request.
func requested(item *board.Item, assigned int64, request map[string]any) bool {
	last, done := lastRequest(item, request["repo"])
	if last == nil || last.Seq < assigned {
		return false
	}
	return done || last.Commit == request["commit"] && last.Against == request["against"]
}

var mergeDoneCommand = Command{
	Path:    []string{"merge", "done"},
	Usage:   "merge done <item> [--repo <repo>] [--factory <folder>]",
	Help:    "Record the merge of an item that was made in the integration worktree.",
	Args:    [2]int{1, 1},
	Roles:   []string{assistant},
	Example: `factory merge done A --repo walden-factory`,
	Order:   220,
	Flags:   func(fs *flag.FlagSet) { options(fs, "repo", "the repository, when the item has more than one") },
	Run:     command(mergeDone),
}

func mergeDone(c *Context) error {
	s, _, all, err := c.itemOfMerge("merge done")
	if err != nil {
		return err
	}
	repo := c.option("repo")
	if repo == "" {
		if len(all) != 1 {
			return Wrong("give --repo: item %s has the repositories %s", s.id(), repositories(all))
		}
		repo = all[0].repo
	}
	if _, found := worktreeOf(all, repo); !found {
		return Refuse("factory merge done: item %s has no worktree in %s: its repositories are %s",
			s.id(), repo, repositories(all))
	}
	request, done := lastRequest(s.item, repo)
	if request == nil {
		return Refuse("factory merge done: item %s has no merge.requested for %s", s.id(), repo)
	}
	if done {
		return Refuse("factory merge done: the merge of item %s in %s is already recorded", s.id(), repo)
	}
	integration, head, err := c.integrationHead(repo)
	if err != nil {
		return err
	}
	chain, err := git.Parents(integration.dir, request.Against, head)
	if err != nil {
		return err
	}
	merge := mergeOf(chain, request.Commit)
	if merge == "" {
		return Refuse("factory merge done: %s has no merge of %s after %s: merge it with --no-ff, then run this again",
			integration.path, request.Commit, request.Against)
	}
	tree, err := git.Tree(integration.dir, merge)
	if err != nil {
		return err
	}
	_, err = c.write("merge.done", s.id(), map[string]any{"repo": repo, "commit": merge, "tree": tree,
		"as_predicted": tree == request.Tree}, "")
	return err
}

// mergeOf is the oldest commit of a chain that merged a commit in, or nothing.
// A merge that came after it does not hide it.
func mergeOf(chain []git.Commit, commit string) string {
	for _, c := range chain {
		for i, parent := range c.Parents {
			if i > 0 && parent == commit {
				return c.ID
			}
		}
	}
	return ""
}
