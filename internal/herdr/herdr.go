// Package herdr is the one place that calls Herdr, through its command line.
package herdr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Agent is an agent that Herdr knows.
type Agent struct {
	Name   string `json:"name"` // empty for an agent that was given none
	PaneID string `json:"pane_id"`
	Status string `json:"agent_status"`     // idle, working, blocked, done or unknown
	Change int64  `json:"state_change_seq"` // grows at each change of status
}

var (
	// ErrNotFound is the answer for a name that Herdr does not know.
	ErrNotFound = errors.New("herdr: agent not found")
	// ErrTimeout is the answer of a wait whose time limit passed.
	ErrTimeout = errors.New("herdr: timed out")
)

// Client is what the commands ask of Herdr. A call ends when its context does.
type Client interface {
	Agents(ctx context.Context) ([]Agent, error)
	Prompt(ctx context.Context, target, text string) error
	Notify(ctx context.Context, title, body string) error
	NotifySound(ctx context.Context, title, body, sound string) error
	AgentGet(ctx context.Context, name string) (Agent, error)
	// AgentWait answers once the agent has one of the statuses until.
	AgentWait(ctx context.Context, name string, until []string, timeout time.Duration) (Agent, error)
	TabCreate(ctx context.Context, workspace, cwd, label string, noFocus bool) (Tab, error)
	PaneLayout(ctx context.Context, paneID string) ([]LayoutPane, error)
	PaneSplit(ctx context.Context, paneID, direction, cwd string, noFocus bool) (string, error)
	AgentStart(ctx context.Context, name, kind, paneID string, timeout time.Duration, extraArgs []string) error
	PaneClose(ctx context.Context, paneID string) error
}

// CommandError carries the trimmed stderr of a failed herdr call, falling back
// to trimmed stdout when stderr is empty, while unwrapping the underlying error.
type CommandError struct {
	Subcmd string
	Output string
	Err    error
}

func (e *CommandError) Error() string {
	if e.Output != "" {
		return fmt.Sprintf("herdr %s: %v: %s", e.Subcmd, e.Err, e.Output)
	}
	return fmt.Sprintf("herdr %s: %v", e.Subcmd, e.Err)
}

func (e *CommandError) Unwrap() error {
	return e.Err
}

// CLI is Herdr on its command line.
type CLI struct {
	// Path is the executable. Empty: the herdr of PATH at each call.
	Path string
}

func (c CLI) run(ctx context.Context, args ...string) ([]byte, error) {
	name := c.Path
	if name == "" {
		name = "herdr"
	}
	cmd := exec.CommandContext(ctx, name, args...)
	// A child of herdr that holds the output open does not hold the command.
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		switch errorCode(stderr.Bytes()) {
		case "agent_not_found":
			return nil, fmt.Errorf("herdr %s %s: %w", args[0], args[1], ErrNotFound)
		case "timeout":
			return nil, fmt.Errorf("herdr %s %s: %w", args[0], args[1], ErrTimeout)
		}
		subcmd := args[0] + " " + args[1]
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = strings.TrimSpace(stdout.String())
		}
		return nil, &CommandError{Subcmd: subcmd, Output: message, Err: err}
	}
	return stdout.Bytes(), nil
}

// errorCode is the error.code of an answer of Herdr, or nothing.
func errorCode(stderr []byte) string {
	var answer struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(stderr, &answer)
	return answer.Error.Code
}

// Agents is `herdr agent list`: the names, panes, statuses, and state change sequences.
func (c CLI) Agents(ctx context.Context) ([]Agent, error) {
	out, err := c.run(ctx, "agent", "list")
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

// one reads the agent that `agent get` and `agent wait` answer with.
func (c CLI) one(ctx context.Context, args ...string) (Agent, error) {
	out, err := c.run(ctx, args...)
	if err != nil {
		return Agent{}, err
	}
	var answer struct {
		Result struct {
			Agent Agent `json:"agent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return Agent{}, fmt.Errorf("herdr %s %s: %w", args[0], args[1], err)
	}
	if answer.Result.Agent.Status == "" {
		return Agent{}, fmt.Errorf("herdr %s %s: the answer holds no agent", args[0], args[1])
	}
	return answer.Result.Agent, nil
}

// AgentGet is `herdr agent get <name>`.
func (c CLI) AgentGet(ctx context.Context, name string) (Agent, error) {
	return c.one(ctx, "agent", "get", name)
}

// AgentWait is `herdr agent wait <name> --until <status>... --timeout <ms>`.
// The process ends with the context.
func (c CLI) AgentWait(ctx context.Context, name string, until []string, timeout time.Duration) (Agent, error) {
	args := []string{"agent", "wait", name}
	for _, status := range until {
		args = append(args, "--until", status)
	}
	return c.one(ctx, append(args, "--timeout", strconv.FormatInt(timeout.Milliseconds(), 10))...)
}

// Prompt is `herdr agent prompt <target> <text>`. Herdr reads no separator
// before them, so neither may start like an option.
func (c CLI) Prompt(ctx context.Context, target, text string) error {
	_, err := c.run(ctx, "agent", "prompt", target, text)
	return err
}

// Notify is `herdr notification show <title> --body <text>`.
func (c CLI) Notify(ctx context.Context, title, body string) error {
	_, err := c.run(ctx, "notification", "show", title, "--body", body)
	return err
}

// NotifySound is `herdr notification show <title> [--body <text>] [--sound <sound>]`.
func (c CLI) NotifySound(ctx context.Context, title, body, sound string) error {
	args := []string{"notification", "show", title}
	if body != "" {
		args = append(args, "--body", body)
	}
	if sound != "" {
		args = append(args, "--sound", sound)
	}
	_, err := c.run(ctx, args...)
	return err
}
