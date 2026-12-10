package agents

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

const (
	minPaneWidth  = 80
	minPaneHeight = 30
)

// PaneRecord is one 3-column entry in state/panes.tsv.
type PaneRecord struct {
	Pane string
	Tab  string
}

// LoadPanes reads <factoryDir>/state/panes.tsv, returning an empty map when the
// file does not exist and ignoring lines with fewer than 3 TAB-separated columns.
func LoadPanes(factoryDir string) (map[string]PaneRecord, error) {
	path := filepath.Join(factoryDir, "state", "panes.tsv")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]PaneRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(map[string]PaneRecord)
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSuffix(raw, "\r")
		parts := strings.Split(line, "\t")
		if len(parts) < 3 || parts[0] == "" {
			continue
		}
		out[parts[0]] = PaneRecord{Pane: parts[1], Tab: parts[2]}
	}
	return out, nil
}

// SavePanes atomically writes panes as sorted 3-column TAB-separated rows to
// <factoryDir>/state/panes.tsv, creating state/ if needed.
func SavePanes(factoryDir string, panes map[string]PaneRecord) error {
	names := make([]string, 0, len(panes))
	for name := range panes {
		names = append(names, name)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	for _, name := range names {
		rec := panes[name]
		fmt.Fprintf(&buf, "%s\t%s\t%s\n", name, rec.Pane, rec.Tab)
	}
	return atomicWriteFile(filepath.Join(factoryDir, "state", "panes.tsv"), buf.Bytes(), 0o644)
}

// SplitDirection picks how to split a pane of size width x height:
// "right" if width >= 2.2*height and width >= 80, else "down" if height >= 30,
// else "right" if width >= 80, else "".
func SplitDirection(width, height int) string {
	if float64(width) >= 2.2*float64(height) && width >= minPaneWidth {
		return "right"
	}
	if height >= minPaneHeight {
		return "down"
	}
	if width >= minPaneWidth {
		return "right"
	}
	return ""
}

func allocatePane(ctx context.Context, client herdr.Client, absFactory, label string, panes map[string]PaneRecord) (paneID, tabID string, err error) {
	byTab := make(map[string][]string)
	for _, rec := range panes {
		byTab[rec.Tab] = append(byTab[rec.Tab], rec.Pane)
	}
	tabs := make([]string, 0, len(byTab))
	for tab := range byTab {
		tabs = append(tabs, tab)
		sort.Strings(byTab[tab])
	}
	sort.Strings(tabs)

	bestArea := 0
	bestPane := ""
	bestDir := ""
	bestTab := ""

	for _, tab := range tabs {
		var layout []herdr.LayoutPane
		for _, p := range byTab[tab] {
			lp, layoutErr := client.PaneLayout(ctx, p)
			if layoutErr != nil {
				if isHerdrNotFound(layoutErr) {
					return "", "", errors.New("herdr is not installed or not in PATH")
				}
				continue
			}
			if len(lp) > 0 {
				layout = lp
				break
			}
		}
		if len(layout) == 0 {
			continue
		}
		sort.Slice(layout, func(i, j int) bool {
			return layout[i].PaneID < layout[j].PaneID
		})
		for _, lp := range layout {
			dir := SplitDirection(lp.Rect.Width, lp.Rect.Height)
			if dir == "" {
				continue
			}
			area := lp.Rect.Width * lp.Rect.Height
			if bestPane == "" || area > bestArea {
				bestArea = area
				bestPane = lp.PaneID
				bestDir = dir
				bestTab = tab
			}
		}
	}

	if bestPane != "" {
		newPane, splitErr := client.PaneSplit(ctx, bestPane, bestDir, absFactory, true)
		if splitErr != nil {
			return "", "", formatHerdrSubcmdErr("pane split", splitErr)
		}
		return newPane, bestTab, nil
	}

	tab, tabErr := client.TabCreate(ctx, os.Getenv("HERDR_WORKSPACE_ID"), absFactory, label+" +", true)
	if tabErr != nil {
		return "", "", formatHerdrSubcmdErr("tab create", tabErr)
	}
	return tab.RootPaneID, tab.TabID, nil
}
