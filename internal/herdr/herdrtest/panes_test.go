package herdrtest

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

func TestHerdrtest_PanesLifecycle(t *testing.T) {
	ctx := context.Background()
	f := &Fake{}

	// Default tab creates 240x60 root pane.
	tab, err := f.TabCreate(ctx, "ws-1", "/fac", "r7", true)
	if err != nil {
		t.Fatalf("TabCreate: %v", err)
	}
	if tab.TabID == "" || tab.RootPaneID == "" {
		t.Fatalf("empty tab IDs: %+v", tab)
	}
	layout, err := f.PaneLayout(ctx, tab.RootPaneID)
	if err != nil {
		t.Fatalf("PaneLayout: %v", err)
	}
	wantLayout := []herdr.LayoutPane{{PaneID: tab.RootPaneID, Rect: herdr.Rect{Width: 240, Height: 60}}}
	if !reflect.DeepEqual(layout, wantLayout) {
		t.Fatalf("initial layout = %+v, want %+v", layout, wantLayout)
	}

	// Split right halves width: 240x60 -> two 120x60 panes.
	p2, err := f.PaneSplit(ctx, tab.RootPaneID, "right", "/fac", true)
	if err != nil {
		t.Fatalf("PaneSplit right: %v", err)
	}
	// Split down halves height: 120x60 -> two 120x30 panes.
	p3, err := f.PaneSplit(ctx, p2, "down", "/fac", true)
	if err != nil {
		t.Fatalf("PaneSplit down: %v", err)
	}
	layout, err = f.PaneLayout(ctx, tab.RootPaneID)
	if err != nil {
		t.Fatalf("PaneLayout after splits: %v", err)
	}
	if len(layout) != 3 {
		t.Fatalf("expected 3 panes in layout, got %+v", layout)
	}
	rectByPane := map[string]herdr.Rect{}
	for _, lp := range layout {
		rectByPane[lp.PaneID] = lp.Rect
	}
	if rectByPane[tab.RootPaneID] != (herdr.Rect{Width: 120, Height: 60}) {
		t.Fatalf("root pane rect = %+v, want 120x60", rectByPane[tab.RootPaneID])
	}
	if rectByPane[p2] != (herdr.Rect{Width: 120, Height: 30}) || rectByPane[p3] != (herdr.Rect{Width: 120, Height: 30}) {
		t.Fatalf("split rects p2=%+v p3=%+v, want 120x30 each", rectByPane[p2], rectByPane[p3])
	}

	// AgentStart default: appends idle agent, rejects unknown pane and duplicate name.
	if err := f.AgentStart(ctx, "t-orch", "pi", tab.RootPaneID, 180*time.Second, []string{"--no-skills"}); err != nil { // clock-bound
		t.Fatalf("AgentStart t-orch: %v", err)
	}
	if err := f.AgentStart(ctx, "t-orch", "pi", p2, 180*time.Second, nil); err == nil { // clock-bound
		t.Fatal("expected duplicate agent name error")
	}
	if err := f.AgentStart(ctx, "t-ghost", "pi", "p999", 180*time.Second, nil); err == nil { // clock-bound
		t.Fatal("expected unknown pane error")
	}
	if err := f.AgentStart(ctx, "t-spec", "claude", p2, 180*time.Second, nil); err != nil { // clock-bound
		t.Fatalf("AgentStart t-spec: %v", err)
	}

	// Agents returns a defensive copy.
	list, err := f.Agents(ctx)
	if err != nil {
		t.Fatalf("Agents: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("Agents = %+v, want 2 agents", list)
	}
	list[0].Name = "mutated"
	list2, _ := f.Agents(ctx)
	if list2[0].Name != "t-orch" {
		t.Fatalf("Agents did not copy slice: %+v", list2)
	}

	// AddStranger adds a foreign agent in its own pane.
	fp := f.AddStranger("t-foreign", "working")
	if fp == "" {
		t.Fatal("AddStranger returned empty pane ID")
	}

	// Lose removes agent and its pane.
	f.Lose("t-spec")
	if _, err := f.PaneLayout(ctx, p2); err == nil {
		t.Fatal("expected lost pane p2 to be absent")
	}
	list, _ = f.Agents(ctx)
	for _, a := range list {
		if a.Name == "t-spec" {
			t.Fatalf("t-spec should have been removed by Lose: %+v", list)
		}
	}

	// PaneClose deletes pane and removes running agent in that pane.
	if err := f.PaneClose(ctx, tab.RootPaneID); err != nil {
		t.Fatalf("PaneClose: %v", err)
	}
	list, _ = f.Agents(ctx)
	if len(list) != 1 || list[0].Name != "t-foreign" {
		t.Fatalf("after PaneClose, Agents = %+v, want only t-foreign", list)
	}

	// Restart clears all panes and agents.
	f.Restart()
	list, _ = f.Agents(ctx)
	if len(list) != 0 {
		t.Fatalf("after Restart, Agents = %+v, want empty", list)
	}

	// Custom DefaultRect, StartFunc, and specific error hooks.
	f2 := &Fake{
		DefaultRect:  herdr.Rect{Width: 90, Height: 40},
		TabCreateErr: errors.New("tab boom"),
		PaneSplitErr: errors.New("split boom"),
		AgentsErr:    errors.New("list boom"),
	}
	if _, err := f2.Agents(ctx); err == nil || err.Error() != "list boom" {
		t.Fatalf("AgentsErr = %v, want 'list boom'", err)
	}
	if _, err := f2.TabCreate(ctx, "", "/fac", "x", true); err == nil || err.Error() != "tab boom" {
		t.Fatalf("TabCreateErr = %v, want 'tab boom'", err)
	}
	f2.TabCreateErr = nil
	t2, err := f2.TabCreate(ctx, "", "/fac", "x", true)
	if err != nil {
		t.Fatalf("TabCreate f2: %v", err)
	}
	lay2, _ := f2.PaneLayout(ctx, t2.RootPaneID)
	if lay2[0].Rect != (herdr.Rect{Width: 90, Height: 40}) {
		t.Fatalf("custom DefaultRect = %+v, want 90x40", lay2[0].Rect)
	}
	if _, err := f2.PaneSplit(ctx, t2.RootPaneID, "right", "/fac", true); err == nil || err.Error() != "split boom" {
		t.Fatalf("PaneSplitErr = %v, want 'split boom'", err)
	}

	var startCalled bool
	f2.StartFunc = func(name, kind, paneID string, timeout time.Duration, extraArgs []string) error {
		startCalled = true
		return errors.New("custom start err")
	}
	if err := f2.AgentStart(ctx, "a", "pi", t2.RootPaneID, 180*time.Second, nil); err == nil || err.Error() != "custom start err" || !startCalled { // clock-bound
		t.Fatalf("StartFunc result = %v (called=%v)", err, startCalled)
	}

	// Verify OnCall and Calls capture lifecycle methods.
	var seenMethods []string
	for _, c := range f.Calls() {
		seenMethods = append(seenMethods, c.Method)
	}
	for _, want := range []string{"tab create", "pane layout", "pane split", "agent start", "agent list", "pane close"} {
		found := false
		for _, m := range seenMethods {
			if m == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("method %q not recorded in Calls(): %v", want, seenMethods)
		}
	}
}
