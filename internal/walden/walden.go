// Package walden is the one place that calls Walden, through its command line.
package walden

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ErrUnavailable reports that the walden binary could not be found or started.
var ErrUnavailable = errors.New("walden binary unavailable")

// Document is what Walden says of one document of a specification.
type Document struct {
	Name                string `json:"name"`
	Status              string `json:"status"`
	Fresh               bool   `json:"fresh"`
	ApprovedAt          string `json:"approved_at"`
	ApprovedFingerprint string `json:"approved_fingerprint"`
}

// Client is what the commands ask of Walden, in a worktree.
type Client interface {
	Status(ctx context.Context, worktree, feature string) ([]Document, error)
	// Approve returns what Walden printed. An error is a refusal, and says why.
	Approve(ctx context.Context, worktree, feature, phase string) (string, error)
	// ReleaseCheck runs `walden release check [<feature>]` in worktree.
	ReleaseCheck(ctx context.Context, worktree, feature string) (out string, ok bool, err error)
	// Validate runs `<binary> validate <feature> --all --json` in worktree with CI=true.
	Validate(ctx context.Context, binary, worktree, feature string) (out string, ok bool, err error)
	// Version runs `<binary> version` and returns its first output line.
	Version(ctx context.Context, binary string) (string, error)
	// LookPath resolves the walden executable path or returns ErrUnavailable.
	LookPath() (string, error)
}

// CLI is Walden on its command line.
type CLI struct {
	Path string // empty: resolve "walden" on PATH
}

func (c CLI) binary() string {
	if c.Path != "" {
		return c.Path
	}
	return "walden"
}

// LookPath resolves the walden executable path or wraps failure with ErrUnavailable.
func (c CLI) LookPath() (string, error) {
	if c.Path != "" {
		info, err := os.Stat(c.Path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
			return "", fmt.Errorf("%w: %s", ErrUnavailable, c.Path)
		}
		return c.Path, nil
	}
	found, err := exec.LookPath("walden")
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return found, nil
}

func run(ctx context.Context, bin, dir string, args ...string) (stdout, all string, err error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), out.String() + errOut.String(), err
}

// Status is `walden status <feature> --json`.
func (c CLI) Status(ctx context.Context, worktree, feature string) ([]Document, error) {
	out, all, err := run(ctx, c.binary(), worktree, "status", feature, "--json")
	if err != nil {
		return nil, fmt.Errorf("walden status: %w: %s", err, strings.TrimSpace(all))
	}
	var answer struct {
		OK     bool `json:"ok"`
		Result struct {
			Documents []Document `json:"documents"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &answer); err != nil {
		return nil, fmt.Errorf("walden status: not JSON: %w", err)
	}
	if !answer.OK {
		return nil, errors.New("walden status: it did not answer ok")
	}
	return answer.Result.Documents, nil
}

// Approve is `walden review approve <feature> --phase <phase>`.
func (c CLI) Approve(ctx context.Context, worktree, feature, phase string) (string, error) {
	_, all, err := run(ctx, c.binary(), worktree, "review", "approve", feature, "--phase", phase)
	if err != nil {
		return all, fmt.Errorf("walden review approve: %w: %s", err, strings.TrimSpace(all))
	}
	return all, nil
}

// ReleaseCheck runs `walden release check [<feature>]` in worktree.
func (c CLI) ReleaseCheck(ctx context.Context, worktree, feature string) (out string, ok bool, err error) {
	bin, err := c.LookPath()
	if err != nil {
		return "", false, err
	}
	args := []string{"release", "check"}
	if feature != "" {
		args = append(args, feature)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = worktree
	cmd.WaitDelay = time.Second
	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	runErr := cmd.Run()
	if runErr == nil {
		return combined.String(), true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		return combined.String(), false, nil
	}
	return "", false, fmt.Errorf("%w: %v", ErrUnavailable, runErr)
}

// Validate runs `<binary> validate <feature> --all --json` in worktree with CI=true.
func (c CLI) Validate(ctx context.Context, binary, worktree, feature string) (out string, ok bool, err error) {
	bin := binary
	if bin == "" {
		bin, err = c.LookPath()
		if err != nil {
			return "", false, err
		}
	}
	cmd := exec.CommandContext(ctx, bin, "validate", feature, "--all", "--json")
	cmd.Dir = worktree
	cmd.Env = withEnvVar(os.Environ(), "CI", "true")
	cmd.WaitDelay = time.Second
	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	runErr := cmd.Run()
	if runErr == nil {
		return combined.String(), true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		return combined.String(), false, nil
	}
	return "", false, fmt.Errorf("%w: %v", ErrUnavailable, runErr)
}

// Version runs `<binary> version` and returns its first stdout line.
func (c CLI) Version(ctx context.Context, binary string) (string, error) {
	bin := binary
	if bin == "" {
		var err error
		bin, err = c.LookPath()
		if err != nil {
			return "", err
		}
	}
	cmd := exec.CommandContext(ctx, bin, "version")
	cmd.WaitDelay = time.Second
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(out.String(), "\n")
	return strings.TrimSuffix(first, "\r"), nil
}

func withEnvVar(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return append(out, prefix+val)
}
