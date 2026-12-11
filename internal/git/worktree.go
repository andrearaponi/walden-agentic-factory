package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func runNoOptionalLocksNonInteractive(dir string, args ...string) (stdout []byte, status int, err error) {
	cmd := exec.Command("git", append([]string{"--no-optional-locks", "-C", dir}, args...)...)
	cmd.Stdin = nil
	cmd.Env = nonInteractiveEnv()
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		status = -1
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			status = exit.ExitCode()
		}
		firstLine, _, _ := strings.Cut(strings.TrimSpace(errOut.String()), "\n")
		if firstLine == "" {
			firstLine = err.Error()
		}
		return out.Bytes(), status, fmt.Errorf("git %s in %s: %s", args[0], dir, firstLine)
	}
	return out.Bytes(), 0, nil
}

// IsGitDir reports whether dir is an existing directory inside a git repository
// or worktree without refreshing optional locks.
func IsGitDir(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	_, _, err = runNoOptionalLocksNonInteractive(dir, "rev-parse", "--git-dir")
	return err == nil
}

// TopLevelNoLocks returns the top-level directory of the worktree containing dir
// using --no-optional-locks and non-interactive settings.
func TopLevelNoLocks(dir string) (string, error) {
	out, _, err := runNoOptionalLocksNonInteractive(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// RefExists reports whether fullRef exists in dir (using show-ref --verify --quiet).
func RefExists(dir, fullRef string) (bool, error) {
	_, status, err := runCloseGit(dir, "show-ref", "--verify", "--quiet", "--", fullRef)
	if err == nil {
		return true, nil
	}
	if status == 1 {
		return false, nil
	}
	return false, err
}

// RemoteBranchExists reports whether refs/heads/<branch> exists on remote via
// `git -C <dir> ls-remote --exit-code -- <remote> refs/heads/<branch>`.
// Exit 0 returns (true, nil); exit 2 returns (false, nil); any other error
// returns (false, err).
func RemoteBranchExists(ctx context.Context, dir, remote, branch string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "ls-remote", "--exit-code", "--", remote, "refs/heads/"+branch)
	cmd.Stdin = nil
	cmd.Env = nonInteractiveEnv()
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return false, ctxErr
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 2 {
		return false, nil
	}
	firstLine, _, _ := strings.Cut(strings.TrimSpace(errOut.String()), "\n")
	if firstLine == "" {
		firstLine = err.Error()
	}
	return false, fmt.Errorf("git ls-remote in %s: %s", dir, firstLine)
}

// WorktreeAddDetached creates a detached worktree at dst on base.
func WorktreeAddDetached(dir, dst, base string) error {
	_, _, err := runCloseGit(dir, "worktree", "add", "-q", "--detach", "--", dst, base)
	return err
}

// CheckoutDetached updates an existing worktree to detached HEAD at base.
func CheckoutDetached(dir, base string) error {
	_, _, err := runCloseGit(dir, "checkout", "-q", "--detach", base)
	return err
}

// WorktreeAddBranch creates a worktree at dst on a new untracked branch from base.
func WorktreeAddBranch(dir, branch, dst, base string) error {
	_, _, err := runCloseGit(dir, "worktree", "add", "-q", "--no-track", "-b", branch, "--", dst, base)
	return err
}

// CurrentBranch returns the checked-out branch name of dir, or "" when detached,
// using --no-optional-locks.
func CurrentBranch(dir string) (string, error) {
	out, _, err := runNoOptionalLocksNonInteractive(dir, "branch", "--show-current")
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// DirtyTrackedCount returns the count of uncommitted tracked paths in dir using
// `--no-optional-locks status --porcelain --untracked-files=no`.
func DirtyTrackedCount(dir string) (int, error) {
	out, _, err := runNoOptionalLocksNonInteractive(dir, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return 0, err
	}
	count := 0
	for _, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		if line != "" {
			count++
		}
	}
	return count, nil
}
