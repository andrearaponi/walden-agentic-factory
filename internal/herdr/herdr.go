// Package herdr is the one place that calls Herdr, through its command line.
package herdr

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Agent is an agent that Herdr knows.
type Agent struct {
	Name   string `json:"name"` // empty for an agent that was given none
	PaneID string `json:"pane_id"`
}

// Client is what the commands ask of Herdr. A call ends when its context does.
type Client interface {
	Agents(ctx context.Context) ([]Agent, error)
	Prompt(ctx context.Context, target, text string) error
	Notify(ctx context.Context, title, body string) error
}

// CLI is Herdr on its command line.
type CLI struct{}

func run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "herdr", args...)
	// A child of herdr that holds the output open does not hold the command.
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return nil, fmt.Errorf("herdr %s %s: %w: %s", args[0], args[1], err, message)
		}
		return nil, fmt.Errorf("herdr %s %s: %w", args[0], args[1], err)
	}
	return stdout.Bytes(), nil
}

// Agents is `herdr agent list`.
func (CLI) Agents(ctx context.Context) ([]Agent, error) {
	out, err := run(ctx, "agent", "list")
	if err != nil {
		return nil, err
	}
	var answer struct {
		Result struct {
			Agents []Agent `json:"agents"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return nil, fmt.Errorf("herdr agent list: %w", err)
	}
	return answer.Result.Agents, nil
}

// Prompt is `herdr agent prompt <target> <text>`. Herdr reads no separator
// before them, so neither may start like an option.
func (CLI) Prompt(ctx context.Context, target, text string) error {
	_, err := run(ctx, "agent", "prompt", target, text)
	return err
}

// Notify is `herdr notification show <title> --body <text>`.
func (CLI) Notify(ctx context.Context, title, body string) error {
	_, err := run(ctx, "notification", "show", title, "--body", body)
	return err
}
