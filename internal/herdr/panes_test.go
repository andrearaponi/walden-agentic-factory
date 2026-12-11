package herdr

import (
	"context"
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestHerdr_PanesAndCommandError(t *testing.T) {
	ctx := context.Background()

	t.Run("exact argv and JSON decoding", func(t *testing.T) {
		body := `
case "$1:$2" in
  tab:create)
    printf '{"result":{"tab":{"tab_id":"w1:t2"},"root_pane":{"pane_id":"w1:p10"}}}\n'
    ;;
  pane:layout)
    printf '{"result":{"layout":{"panes":[{"pane_id":"w1:p10","rect":{"width":240,"height":60}},{"pane_id":"w1:p11","rect":{"width":120,"height":60}}]}}}\n'
    ;;
  pane:split)
    printf '{"result":{"pane":{"pane_id":"w1:p11"}}}\n'
    ;;
  agent:start)
    printf '{"result":{"ok":true}}\n'
    ;;
  pane:close)
    printf '{"result":{"ok":true}}\n'
    ;;
  *)
    echo "unexpected $*" >&2
    exit 9
    ;;
esac`
		record := script(t, body)

		tab, err := (CLI{}).TabCreate(ctx, "ws-1", "/tmp/fac", "wf-r7", true)
		if err != nil {
			t.Fatalf("TabCreate: %v", err)
		}
		if tab != (Tab{TabID: "w1:t2", RootPaneID: "w1:p10"}) {
			t.Fatalf("TabCreate = %+v, want {w1:t2 w1:p10}", tab)
		}

		if _, err := (CLI{}).TabCreate(ctx, "", "/tmp/fac", "wf-r7", false); err != nil {
			t.Fatalf("TabCreate(noFocus=false): %v", err)
		}

		panes, err := (CLI{}).PaneLayout(ctx, "w1:p10")
		if err != nil {
			t.Fatalf("PaneLayout: %v", err)
		}
		wantPanes := []LayoutPane{
			{PaneID: "w1:p10", Rect: Rect{Width: 240, Height: 60}},
			{PaneID: "w1:p11", Rect: Rect{Width: 120, Height: 60}},
		}
		if !reflect.DeepEqual(panes, wantPanes) {
			t.Fatalf("PaneLayout = %+v, want %+v", panes, wantPanes)
		}

		newPane, err := (CLI{}).PaneSplit(ctx, "w1:p10", "right", "/tmp/fac", true)
		if err != nil {
			t.Fatalf("PaneSplit: %v", err)
		}
		if newPane != "w1:p11" {
			t.Fatalf("PaneSplit = %q, want w1:p11", newPane)
		}

		if _, err := (CLI{}).PaneSplit(ctx, "w1:p10", "down", "/tmp/fac", false); err != nil {
			t.Fatalf("PaneSplit(noFocus=false): %v", err)
		}

		if err := (CLI{}).AgentStart(ctx, "t-spec", "pi", "w1:p10", 180*time.Second, []string{"--no-skills", "--skill", "/s/walden"}); err != nil { // clock-bound
			t.Fatalf("AgentStart(with extra): %v", err)
		}
		if err := (CLI{}).AgentStart(ctx, "t-bare", "codex", "w1:p11", 180*time.Second, nil); err != nil { // clock-bound
			t.Fatalf("AgentStart(no extra): %v", err)
		}
		if err := (CLI{}).PaneClose(ctx, "w1:p11"); err != nil {
			t.Fatalf("PaneClose: %v", err)
		}

		wanted := "" +
			"[tab][create][--workspace][ws-1][--cwd][/tmp/fac][--label][wf-r7][--no-focus]\n" +
			"[tab][create][--workspace][][--cwd][/tmp/fac][--label][wf-r7]\n" +
			"[pane][layout][--pane][w1:p10]\n" +
			"[pane][split][--pane][w1:p10][--direction][right][--cwd][/tmp/fac][--no-focus]\n" +
			"[pane][split][--pane][w1:p10][--direction][down][--cwd][/tmp/fac]\n" +
			"[agent][start][t-spec][--kind][pi][--pane][w1:p10][--timeout][180000][--][--no-skills][--skill][/s/walden]\n" +
			"[agent][start][t-bare][--kind][codex][--pane][w1:p11][--timeout][180000]\n" +
			"[pane][close][w1:p11]\n"
		if got := recorded(t, record); got != wanted {
			t.Fatalf("argv mismatch:\ngot:\n%s\nwant:\n%s", got, wanted)
		}
	})

	t.Run("empty IDs refused", func(t *testing.T) {
		script(t, `printf '{"result":{"tab":{"tab_id":""},"root_pane":{"pane_id":"p1"}}}\n'`)
		if _, err := (CLI{}).TabCreate(ctx, "", "/tmp", "lbl", true); err == nil {
			t.Fatal("expected error for empty tab_id")
		}
		script(t, `printf '{"result":{"tab":{"tab_id":"t1"},"root_pane":{"pane_id":""}}}\n'`)
		if _, err := (CLI{}).TabCreate(ctx, "", "/tmp", "lbl", true); err == nil {
			t.Fatal("expected error for empty root pane_id")
		}
		script(t, `printf '{"result":{"pane":{"pane_id":""}}}\n'`)
		if _, err := (CLI{}).PaneSplit(ctx, "p1", "right", "/tmp", true); err == nil {
			t.Fatal("expected error for empty split pane_id")
		}
	})

	t.Run("CommandError stderr vs stdout fallback", func(t *testing.T) {
		script(t, `echo "stderr failure" >&2; echo "stdout ignored"; exit 1`)
		_, err := (CLI{}).TabCreate(ctx, "", "/tmp", "lbl", true)
		var ce *CommandError
		if !errors.As(err, &ce) {
			t.Fatalf("expected *CommandError, got %T: %v", err, err)
		}
		if ce.Subcmd != "tab create" || ce.Output != "stderr failure" {
			t.Fatalf("CommandError = %+v, want subcmd='tab create' output='stderr failure'", ce)
		}
		if !strings.HasPrefix(err.Error(), "herdr tab create: ") || !strings.HasSuffix(err.Error(), ": stderr failure") {
			t.Fatalf("unexpected Error(): %q", err.Error())
		}

		script(t, `printf '   stdout only failure   \n'; exit 1`)
		_, err = (CLI{}).PaneSplit(ctx, "p1", "right", "/tmp", true)
		ce = nil
		if !errors.As(err, &ce) {
			t.Fatalf("expected *CommandError for stdout fallback, got %T: %v", err, err)
		}
		if ce.Subcmd != "pane split" || ce.Output != "stdout only failure" {
			t.Fatalf("CommandError = %+v, want subcmd='pane split' output='stdout only failure'", ce)
		}
		if !strings.Contains(err.Error(), "stdout only failure") {
			t.Fatalf("Error() missing stdout fallback: %q", err.Error())
		}

		script(t, `exit 1`)
		err = (CLI{}).AgentStart(ctx, "a", "pi", "p1", 180*time.Second, nil) // clock-bound
		ce = nil
		if !errors.As(err, &ce) || ce.Output != "" {
			t.Fatalf("expected empty-output CommandError, got %+v (%v)", ce, err)
		}
	})

	t.Run("missing binary unwraps exec.ErrNotFound", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, err := (CLI{}).Agents(ctx)
		if !errors.Is(err, exec.ErrNotFound) {
			t.Fatalf("expected exec.ErrNotFound, got %v", err)
		}
		var ce *CommandError
		if !errors.As(err, &ce) {
			t.Fatalf("expected *CommandError wrapping ErrNotFound, got %T", err)
		}
	})

	t.Run("ErrTimeout still takes precedence over CommandError", func(t *testing.T) {
		script(t, `printf '{"error":{"code":"timeout"}}\n' >&2; exit 1`)
		err := (CLI{}).AgentStart(ctx, "a", "pi", "p1", 180*time.Second, nil) // clock-bound
		if !errors.Is(err, ErrTimeout) {
			t.Fatalf("expected ErrTimeout, got %v", err)
		}
		var ce *CommandError
		if errors.As(err, &ce) {
			t.Fatalf("did not expect CommandError on timeout, got %+v", ce)
		}
	})
}
