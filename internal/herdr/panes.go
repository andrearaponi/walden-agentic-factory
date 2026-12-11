package herdr

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

// Tab is a newly created Herdr tab and its initial root pane.
type Tab struct {
	TabID      string
	RootPaneID string
}

// Rect is the character-cell size of a pane in a Herdr layout.
type Rect struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// LayoutPane is one pane reported by `herdr pane layout`.
type LayoutPane struct {
	PaneID string `json:"pane_id"`
	Rect   Rect   `json:"rect"`
}

// TabCreate is `herdr tab create --workspace <ws> --cwd <cwd> --label <label> [--no-focus]`.
func (c CLI) TabCreate(ctx context.Context, workspace, cwd, label string, noFocus bool) (Tab, error) {
	args := []string{"tab", "create", "--workspace", workspace, "--cwd", cwd, "--label", label}
	if noFocus {
		args = append(args, "--no-focus")
	}
	out, err := c.run(ctx, args...)
	if err != nil {
		return Tab{}, err
	}
	var answer struct {
		Result struct {
			Tab struct {
				TabID string `json:"tab_id"`
			} `json:"tab"`
			RootPane struct {
				PaneID string `json:"pane_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return Tab{}, fmt.Errorf("herdr tab create: %w", err)
	}
	if answer.Result.Tab.TabID == "" || answer.Result.RootPane.PaneID == "" {
		return Tab{}, fmt.Errorf("herdr tab create: the answer holds no tab_id or root pane_id")
	}
	return Tab{
		TabID:      answer.Result.Tab.TabID,
		RootPaneID: answer.Result.RootPane.PaneID,
	}, nil
}

// PaneLayout is `herdr pane layout --pane <paneID>`.
func (c CLI) PaneLayout(ctx context.Context, paneID string) ([]LayoutPane, error) {
	out, err := c.run(ctx, "pane", "layout", "--pane", paneID)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Result struct {
			Layout struct {
				Panes []LayoutPane `json:"panes"`
			} `json:"layout"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return nil, fmt.Errorf("herdr pane layout: %w", err)
	}
	return answer.Result.Layout.Panes, nil
}

// PaneSplit is `herdr pane split --pane <paneID> --direction <direction> --cwd <cwd> [--no-focus]`.
func (c CLI) PaneSplit(ctx context.Context, paneID, direction, cwd string, noFocus bool) (string, error) {
	args := []string{"pane", "split", "--pane", paneID, "--direction", direction, "--cwd", cwd}
	if noFocus {
		args = append(args, "--no-focus")
	}
	out, err := c.run(ctx, args...)
	if err != nil {
		return "", err
	}
	var answer struct {
		Result struct {
			Pane struct {
				PaneID string `json:"pane_id"`
			} `json:"pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return "", fmt.Errorf("herdr pane split: %w", err)
	}
	if answer.Result.Pane.PaneID == "" {
		return "", fmt.Errorf("herdr pane split: the answer holds no pane_id")
	}
	return answer.Result.Pane.PaneID, nil
}

// AgentStart is `herdr agent start <name> --kind <kind> --pane <paneID> --timeout <ms> [-- <extraArgs...>]`.
func (c CLI) AgentStart(ctx context.Context, name, kind, paneID string, timeout time.Duration, extraArgs []string) error {
	args := []string{
		"agent", "start", name,
		"--kind", kind,
		"--pane", paneID,
		"--timeout", strconv.FormatInt(timeout.Milliseconds(), 10),
	}
	if len(extraArgs) > 0 {
		args = append(args, "--")
		args = append(args, extraArgs...)
	}
	_, err := c.run(ctx, args...)
	return err
}

// PaneClose is `herdr pane close <paneID>`.
func (c CLI) PaneClose(ctx context.Context, paneID string) error {
	_, err := c.run(ctx, "pane", "close", paneID)
	return err
}
