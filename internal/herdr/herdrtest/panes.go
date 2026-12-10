package herdrtest

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

type fakePane struct {
	id   string
	tab  string
	rect herdr.Rect
}

func (f *Fake) initPanesLocked() {
	if f.panes == nil {
		f.panes = make(map[string]*fakePane)
	}
}

func (f *Fake) defaultRectLocked() herdr.Rect {
	if f.DefaultRect.Width > 0 && f.DefaultRect.Height > 0 {
		return f.DefaultRect
	}
	return herdr.Rect{Width: 240, Height: 60}
}

// TabCreate records a `tab create` call and allocates a tab and root pane.
func (f *Fake) TabCreate(ctx context.Context, workspace, cwd, label string, noFocus bool) (herdr.Tab, error) {
	args := []string{"--workspace", workspace, "--cwd", cwd, "--label", label}
	if noFocus {
		args = append(args, "--no-focus")
	}
	if err := f.receive(ctx, Call{Method: "tab create", Args: args}); err != nil {
		return herdr.Tab{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.TabCreateErr != nil {
		return herdr.Tab{}, f.TabCreateErr
	}
	f.initPanesLocked()
	f.nextID++
	tabID := fmt.Sprintf("t%d", f.nextID)
	paneID := fmt.Sprintf("p%d", f.nextID)
	f.panes[paneID] = &fakePane{
		id:   paneID,
		tab:  tabID,
		rect: f.defaultRectLocked(),
	}
	return herdr.Tab{TabID: tabID, RootPaneID: paneID}, nil
}

// PaneLayout records a `pane layout` call and returns all panes in paneID's tab.
func (f *Fake) PaneLayout(ctx context.Context, paneID string) ([]herdr.LayoutPane, error) {
	if err := f.receive(ctx, Call{Method: "pane layout", Args: []string{paneID}}); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.panes[paneID]
	if !ok {
		return nil, fmt.Errorf("herdr pane layout: pane %s not found", paneID)
	}
	var layout []herdr.LayoutPane
	for _, candidate := range f.panes {
		if candidate.tab == p.tab {
			layout = append(layout, herdr.LayoutPane{
				PaneID: candidate.id,
				Rect:   candidate.rect,
			})
		}
	}
	sort.Slice(layout, func(i, j int) bool {
		return layout[i].PaneID < layout[j].PaneID
	})
	return layout, nil
}

// PaneSplit records a `pane split` call, halves the target pane along direction,
// and allocates a sibling pane in the same tab.
func (f *Fake) PaneSplit(ctx context.Context, paneID, direction, cwd string, noFocus bool) (string, error) {
	args := []string{"--pane", paneID, "--direction", direction, "--cwd", cwd}
	if noFocus {
		args = append(args, "--no-focus")
	}
	if err := f.receive(ctx, Call{Method: "pane split", Args: args}); err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.PaneSplitErr != nil {
		return "", f.PaneSplitErr
	}
	p, ok := f.panes[paneID]
	if !ok {
		return "", fmt.Errorf("herdr pane split: pane %s not found", paneID)
	}
	newRect := p.rect
	switch direction {
	case "right":
		half := p.rect.Width / 2
		p.rect.Width = half
		newRect.Width = half
	case "down":
		half := p.rect.Height / 2
		p.rect.Height = half
		newRect.Height = half
	default:
		return "", fmt.Errorf("herdr pane split: invalid direction %q", direction)
	}
	f.nextID++
	newID := fmt.Sprintf("p%d", f.nextID)
	f.panes[newID] = &fakePane{
		id:   newID,
		tab:  p.tab,
		rect: newRect,
	}
	return newID, nil
}

// AgentStart records an `agent start` call and either delegates to StartFunc or
// appends an idle agent in paneID after verifying the pane exists and the name is free.
func (f *Fake) AgentStart(ctx context.Context, name, kind, paneID string, timeout time.Duration, extraArgs []string) error {
	args := []string{
		name,
		"--kind", kind,
		"--pane", paneID,
		"--timeout", strconv.FormatInt(timeout.Milliseconds(), 10),
	}
	if len(extraArgs) > 0 {
		args = append(args, "--")
		args = append(args, extraArgs...)
	}
	if err := f.receive(ctx, Call{Method: "agent start", Args: args}); err != nil {
		return err
	}
	f.mu.Lock()
	fn := f.StartFunc
	f.mu.Unlock()
	if fn != nil {
		return fn(name, kind, paneID, timeout, extraArgs)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.panes[paneID]; !ok {
		return fmt.Errorf("herdr agent start: pane %s not found", paneID)
	}
	for _, existing := range f.List {
		if existing.Name == name {
			return fmt.Errorf("herdr agent start: agent %s already exists", name)
		}
	}
	f.List = append(f.List, herdr.Agent{Name: name, PaneID: paneID, Status: "idle"})
	return nil
}

// PaneClose records a `pane close` call, deletes the pane, and removes any live
// agent running in that pane.
func (f *Fake) PaneClose(ctx context.Context, paneID string) error {
	if err := f.receive(ctx, Call{Method: "pane close", Args: []string{paneID}}); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.panes, paneID)
	kept := f.List[:0]
	for _, a := range f.List {
		if a.PaneID != paneID {
			kept = append(kept, a)
		}
	}
	f.List = kept
	return nil
}

// Restart clears all live panes and agents, simulating a Herdr restart.
func (f *Fake) Restart() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.panes = nil
	f.List = nil
}

// Lose removes the named agent and its pane from the live Herdr state.
func (f *Fake) Lose(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	kept := f.List[:0]
	for _, a := range f.List {
		if a.Name == name {
			delete(f.panes, a.PaneID)
			continue
		}
		kept = append(kept, a)
	}
	f.List = kept
}

// AddStranger adds a live agent owned by another factory in a fresh pane and
// returns the foreign pane ID.
func (f *Fake) AddStranger(name, status string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.initPanesLocked()
	f.nextID++
	tabID := fmt.Sprintf("ft%d", f.nextID)
	paneID := fmt.Sprintf("fp%d", f.nextID)
	f.panes[paneID] = &fakePane{
		id:   paneID,
		tab:  tabID,
		rect: f.defaultRectLocked(),
	}
	f.List = append(f.List, herdr.Agent{Name: name, PaneID: paneID, Status: status})
	return paneID
}
