package git

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// InRepo reports whether dir is inside a git repository.
func InRepo(dir string) bool {
	_, _, err := runNoOptionalLocks(dir, "rev-parse", "--git-dir")
	return err == nil
}

// StatusPorcelainPaths runs `git --no-optional-locks status --porcelain` in dir,
// scoped to paths after `--` when provided. Leading status-column spaces are
// preserved.
func StatusPorcelainPaths(dir string, paths ...string) ([]string, error) {
	args := []string{"status", "--porcelain"}
	if len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	}
	out, _, err := runNoOptionalLocks(dir, args...)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSuffix(string(out), "\n")
	if trimmed == "" {
		return nil, nil
	}
	return strings.Split(trimmed, "\n"), nil
}

// MergeFile runs `git merge-file` in place on own using base and src with the
// three conflict labels. It passes `--` before the file arguments so paths
// starting with `-` are never parsed as options.
//
// Exit code 0 returns (0, nil). Conflict counts 1..127 return (code, nil).
// Fatal git failures (exit status >= 128) or execution errors return (code, err).
func MergeFile(own, base, src, labelOwn, labelBase, labelSrc string) (int, error) {
	cmd := exec.Command("git", "merge-file",
		"-L", labelOwn,
		"-L", labelBase,
		"-L", labelSrc,
		"--", own, base, src,
	)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code := exit.ExitCode()
		if code >= 1 && code < 128 {
			return code, nil
		}
		message := strings.TrimSpace(errOut.String())
		if message == "" {
			message = err.Error()
		}
		return code, fmt.Errorf("git merge-file failed (exit %d): %s", code, message)
	}
	return -1, fmt.Errorf("git merge-file failed: %w", err)
}
