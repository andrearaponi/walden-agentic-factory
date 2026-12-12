package cli

// The scope of a call, its worktrees, and the commits that a call gives for
// them.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
)

// integrationName is the folder of the worktree of the integration of a
// repository.
const (
	integrationName = "_integration"
	verifyStep      = "verify"
)

// scope is what a call acts on: an item, or a round step.
type scope struct {
	item *board.Item // nil for a round step
	step string      // the round step
}

// scope finds the scope of an item id, or of the round step when there is none,
// and sends a later refusal of the call to read it.
func (c *Context) scope(state *board.State, id, roundStep string) (scope, error) {
	if id == "" && roundStep != "" {
		c.show = "factory show --step " + roundStep
		return scope{step: roundStep}, nil
	}
	item := c.known(state, id)
	if item == nil {
		return scope{}, Refuse("factory: no item %q in the log", id)
	}
	return scope{item: item}, nil
}

// id is the item of an event of the scope: none for a round step.
func (s scope) id() string {
	if s.item == nil {
		return ""
	}
	return s.item.ID
}

// name is the item, or the round step.
func (s scope) name() string {
	if s.item == nil {
		return s.step
	}
	return s.item.ID
}

func (s scope) track(state *board.State) *board.Track {
	if s.item == nil {
		return state.RoundSteps[s.step]
	}
	return &s.item.Track
}

// worktree is a worktree of a scope: its path as the log or the factory folder
// names it, and the folder.
type worktree struct{ repo, path, branch, dir string }

// folder is a path of the factory folder on the disk.
func (c *Context) folder(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(c.Factory, filepath.FromSlash(path))
}

// integration is the integration worktree of a repository.
func (c *Context) integration(repo string) worktree {
	path := "wt/" + repo + "/" + integrationName
	return worktree{repo: repo, path: path, dir: c.folder(path)}
}

// worktrees are those of the item, or for a round step the integration worktree
// of every repository that has one, in the order of the repository names.
func (c *Context) worktrees(s scope) ([]worktree, error) {
	var all []worktree
	if s.item != nil {
		for _, w := range s.item.Worktrees {
			all = append(all, worktree{repo: w.Repo, path: w.Path, branch: w.Branch, dir: c.folder(w.Path)})
		}
		return all, nil
	}
	repos, err := os.ReadDir(c.folder("wt"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, repo := range repos {
		w := c.integration(repo.Name())
		if _, err := os.Lstat(w.dir); err == nil {
			all = append(all, w)
		}
	}
	return all, nil
}

// isWorktree says whether a folder is the top folder of a git worktree.
func isWorktree(dir string) bool {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	top, err := git.TopLevel(dir)
	if err != nil {
		return false
	}
	top, err = filepath.EvalSymlinks(top)
	return err == nil && top == real
}

const repoName = `[A-Za-z0-9][A-Za-z0-9._-]*`

var (
	shaForm  = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	repoForm = regexp.MustCompile(`^` + repoName + `$`)
)

// commitValue is one value of --commit. The repository may be left out.
type commitValue struct{ repo, sha string }

// commitOptions reads the values of --commit. Their shape is checked here,
// before any of them reaches git.
func (c *Context) commitOptions() ([]commitValue, error) {
	var values []commitValue
	seen := map[string]bool{}
	for _, value := range c.repeated("commit") {
		repo, sha, named := strings.Cut(value, "=")
		if !named {
			repo, sha = "", value
		}
		if !shaForm.MatchString(sha) || named && !repoForm.MatchString(repo) {
			return nil, Wrong("--commit is <sha> or <repo>=<sha>, with 7 to 40 hexadecimal digits, not %q", value)
		}
		if seen[repo] {
			return nil, Wrong("--commit is given twice for %s", orTheRepository(repo))
		}
		seen[repo] = true
		values = append(values, commitValue{repo: repo, sha: sha})
	}
	return values, nil
}

func orTheRepository(repo string) string {
	if repo == "" {
		return "the same repository"
	}
	return repo
}

// worktreeOf is the worktree of a repository among those of a scope.
func worktreeOf(all []worktree, repo string) (worktree, bool) {
	for _, w := range all {
		if w.repo == repo {
			return w, true
		}
	}
	return worktree{}, false
}

func repositories(all []worktree) string {
	var names []string
	for _, w := range all {
		names = append(names, w.repo)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// commits gives the full names of the commits of a call, by repository.
func (c *Context) commits(s scope, values []commitValue) (map[string]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	all, err := c.worktrees(s)
	if err != nil {
		return nil, err
	}
	commits := map[string]string{}
	for _, v := range values {
		repo := v.repo
		if repo == "" {
			if len(all) != 1 {
				return nil, Refuse("factory: say the repository of %s as <repo>=<sha>: %s has the repositories %s",
					v.sha, s.name(), repositories(all))
			}
			repo = all[0].repo
		}
		w, found := worktreeOf(all, repo)
		if !found {
			return nil, Refuse("factory: %s has no worktree in %s: its repositories are %s", s.name(), repo, repositories(all))
		}
		if _, twice := commits[repo]; twice {
			return nil, Wrong("--commit is given twice for %s", repo)
		}
		if commits[repo], err = c.commitOf(s, w, v.sha); err != nil {
			return nil, err
		}
	}
	return commits, nil
}

// commitOf is the full name of a commit of the scope in a worktree. For a round
// step the worktrees of a repository share their objects, so only the history
// against the integration head tells: integration and test require an ancestor
// of HEAD, while verify requires HEAD or a descendant (e.g. a release branch).
func (c *Context) commitOf(s scope, w worktree, sha string) (string, error) {
	full, err := git.Resolve(w.dir, sha)
	if errors.Is(err, git.ErrNotFound) {
		return "", Refuse("factory: %s has no commit %s", w.repo, sha)
	}
	if err != nil || s.item != nil {
		return full, err
	}
	if s.step == verifyStep {
		descends, err := git.IsAncestor(w.dir, "HEAD", full)
		if err != nil {
			return "", err
		}
		if !descends {
			return "", Refuse("factory: commit %s does not descend from %s", sha, w.path)
		}
		return full, nil
	}
	integrated, err := git.IsAncestor(w.dir, full, "HEAD")
	if err != nil {
		return "", err
	}
	if !integrated {
		return "", Refuse("factory: commit %s is not in the history of %s", sha, w.path)
	}
	return full, nil
}

// heads are the commits that the worktrees of a scope are at. A step of
// preparation may have worktrees that are not made yet.
func (c *Context) heads(s scope, step string) (map[string]string, error) {
	all, err := c.worktrees(s)
	if err != nil {
		return nil, err
	}
	heads := map[string]string{}
	for _, w := range all {
		if _, err := os.Stat(w.dir); step == preparation && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if heads[w.repo], err = git.Head(w.dir); err != nil {
			return nil, err
		}
	}
	if len(heads) == 0 {
		return nil, nil
	}
	return heads, nil
}
