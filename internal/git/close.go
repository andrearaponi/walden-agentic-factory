package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func nonInteractiveEnv() []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_TERMINAL_PROMPT=") {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_TERMINAL_PROMPT=0")
}

func runCloseGit(dir string, args ...string) (stdout []byte, status int, err error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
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

// Fetch runs `git -C <dir> fetch -q -- <remote>` non-interactively in its own
// process group and kills the group if ctx is cancelled.
func Fetch(ctx context.Context, dir, remote string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd := exec.Command("git", "-C", dir, "fetch", "-q", "--", remote)
	cmd.Stdin = nil
	cmd.Env = nonInteractiveEnv()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	rErr, wErr, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout = wErr
	cmd.Stderr = wErr

	if err := cmd.Start(); err != nil {
		_ = rErr.Close()
		_ = wErr.Close()
		return fmt.Errorf("git fetch in %s: %w", dir, err)
	}
	_ = wErr.Close()

	var errBuf bytes.Buffer
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(&errBuf, io.LimitReader(rErr, 65536))
	}()

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	select {
	case waitErr := <-waitDone:
		_ = rErr.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		wg.Wait()
		_ = rErr.Close()
		if waitErr != nil {
			firstLine, _, _ := strings.Cut(strings.TrimSpace(errBuf.String()), "\n")
			if firstLine == "" {
				firstLine = waitErr.Error()
			}
			return fmt.Errorf("git fetch in %s: %s", dir, firstLine)
		}
		return nil
	case <-ctx.Done():
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = rErr.Close()
		wg.Wait()
		<-waitDone
		return ctx.Err()
	}
}

// WorktreeList returns the worktree paths from `git worktree list --porcelain`
// in porcelain order (index 0 is the main operator checkout).
func WorktreeList(dir string) ([]string, error) {
	out, _, err := runCloseGit(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// SymbolicRefShort returns the short name of ref, or ErrNotFound when the
// symbolic ref does not exist (such as missing remote HEAD or detached HEAD).
func SymbolicRefShort(dir, ref string) (string, error) {
	out, status, err := runCloseGit(dir, "symbolic-ref", "-q", "--short", ref)
	if status == 1 {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// StatusWithUntracked runs `git status --porcelain --untracked-files=normal`
// (plus `--ignored` when ignored is true), preserving leading status columns.
func StatusWithUntracked(dir string, ignored bool) ([]string, error) {
	args := []string{"status", "--porcelain", "--untracked-files=normal"}
	if ignored {
		args = append(args, "--ignored")
	}
	out, _, err := runCloseGit(dir, args...)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSuffix(string(out), "\n")
	if trimmed == "" {
		return nil, nil
	}
	var lines []string
	for _, line := range strings.Split(trimmed, "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// AheadCount returns the number of commits in base..HEAD.
func AheadCount(dir, base string) (int, error) {
	out, _, err := runCloseGit(dir, "rev-list", "--count", base+"..HEAD")
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("git rev-list in %s: unexpected count %q", dir, strings.TrimSpace(string(out)))
	}
	return n, nil
}

// OverlookedCount counts tracked files marked skip-worktree ('S') or
// assume-unchanged (lowercase ASCII 'a'..'z') in `git ls-files -v`.
func OverlookedCount(dir string) (int, error) {
	out, _, err := runCloseGit(dir, "ls-files", "-v")
	if err != nil {
		return 0, err
	}
	count := 0
	for _, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		if len(line) == 0 {
			continue
		}
		if line[0] == 'S' || (line[0] >= 'a' && line[0] <= 'z') {
			count++
		}
	}
	return count, nil
}

// WorktreeRemove runs `git -C <checkout> worktree remove -- <path>` without --force.
func WorktreeRemove(checkout, path string) error {
	_, _, err := runCloseGit(checkout, "worktree", "remove", "--", path)
	return err
}

// DeleteBranch runs `git -C <checkout> branch -q -D -- <branch>`.
func DeleteBranch(checkout, branch string) error {
	_, _, err := runCloseGit(checkout, "branch", "-q", "-D", "--", branch)
	return err
}
