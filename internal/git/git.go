// Package git is the one place that runs git for the commands, on its command
// line, with no shell. A caller checks the shape of every value that it takes
// from outside before it gives it here, so that git never reads one as an
// option.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrNotFound says that the repository does not have what was asked for.
var ErrNotFound = errors.New("not in the repository")

// run runs git in a folder. The exit status is -1 when git did not run.
func run(dir string, args ...string) (stdout []byte, status int, err error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		status = -1
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			status = exit.ExitCode()
		}
		message := strings.TrimSpace(errOut.String())
		if message == "" {
			message = err.Error()
		}
		return out.Bytes(), status, fmt.Errorf("git %s in %s: %s", args[0], dir, message)
	}
	return out.Bytes(), 0, nil
}

func line(dir string, args ...string) (string, error) {
	out, _, err := run(dir, args...)
	return strings.TrimSuffix(string(out), "\n"), err
}

// Resolve returns the full name of a commit of the repository, or ErrNotFound.
func Resolve(dir, rev string) (string, error) {
	out, status, err := run(dir, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if status == 1 {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// Head is the full name of the commit that the worktree is at.
func Head(dir string) (string, error) {
	return line(dir, "rev-parse", "--verify", "HEAD^{commit}")
}

// TopLevel is the top folder of the worktree that holds a folder, as git says
// it: with the links of the path followed.
func TopLevel(dir string) (string, error) {
	return line(dir, "rev-parse", "--show-toplevel")
}

// Show is the content of a file at a commit, or ErrNotFound.
func Show(dir, rev, path string) ([]byte, error) {
	object := rev + ":" + path
	if _, _, err := run(dir, "cat-file", "-e", object); err != nil {
		if _, headErr := Resolve(dir, rev); headErr != nil {
			return nil, headErr
		}
		return nil, ErrNotFound
	}
	out, _, err := run(dir, "cat-file", "blob", object)
	return out, err
}

// Tree is the full name of the tree of a commit.
func Tree(dir, rev string) (string, error) {
	return line(dir, "rev-parse", "--verify", rev+"^{tree}")
}

// Commit is a commit with its parents.
type Commit struct {
	ID      string
	Parents []string
}

// Parents lists the commits of the first-parent chain of to that come after
// from, the oldest first, each with its parents.
func Parents(dir, from, to string) ([]Commit, error) {
	out, _, err := run(dir, "rev-list", "--first-parent", "--parents", "--reverse", from+".."+to, "--")
	if err != nil {
		return nil, err
	}
	var commits []Commit
	for _, l := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(l); len(fields) > 0 {
			commits = append(commits, Commit{ID: fields[0], Parents: fields[1:]})
		}
	}
	return commits, nil
}

// MergeTree merges two commits without a worktree: the tree of the result, and
// the files in conflict, if any. It needs git 2.38 or later.
func MergeTree(dir, ours, theirs string) (tree string, conflicts []string, err error) {
	out, status, err := run(dir, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", ours, theirs)
	if err != nil && status != 1 {
		return "", nil, err
	}
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(fields[0]) != 40 {
		// Status 1 is also how git says that it could not merge at all.
		if err != nil {
			return "", nil, err
		}
		return "", nil, fmt.Errorf("git merge-tree in %s printed no tree", dir)
	}
	if status == 1 {
		conflicts = fields[1:]
	}
	return fields[0], conflicts, nil
}

// IsAncestor says whether a commit is in the history of another: the other
// itself, or one of its ancestors.
func IsAncestor(dir, rev, of string) (bool, error) {
	_, status, err := run(dir, "merge-base", "--is-ancestor", rev, of)
	if status == 1 {
		return false, nil
	}
	return err == nil, err
}
