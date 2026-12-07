// Package walden is the one place that calls Walden, through its command line.
package walden

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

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
}

// CLI is Walden on its command line.
type CLI struct{}

func run(ctx context.Context, dir string, args ...string) (stdout, all string, err error) {
	cmd := exec.CommandContext(ctx, "walden", args...)
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), out.String() + errOut.String(), err
}

// Status is `walden status <feature> --json`.
func (CLI) Status(ctx context.Context, worktree, feature string) ([]Document, error) {
	out, all, err := run(ctx, worktree, "status", feature, "--json")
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
func (CLI) Approve(ctx context.Context, worktree, feature, phase string) (string, error) {
	_, all, err := run(ctx, worktree, "review", "approve", feature, "--phase", phase)
	if err != nil {
		return all, fmt.Errorf("walden review approve: %w: %s", err, strings.TrimSpace(all))
	}
	return all, nil
}
