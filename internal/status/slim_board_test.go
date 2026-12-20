package status

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func TestSlimBoardStatus(t *testing.T) {
	const (
		facts    = "nobody is working, 1 item(s) are open and nothing waits on the operator"
		prompt   = ": the orchestrator may have stopped, prompt it"
		blockers = "nobody is working and 2 blocking question(s) wait on the operator"
		paused   = "the factory is paused since 2026-12-09 11:30"
		resume   = `: to resume it, see "Stopping and resuming" in references/running.md`
	)
	for _, mode := range []string{"queued", "mixed", "working", "unavailable", "empty", "held", "held empty", "held unavailable", "fold after hold"} {
		t.Run(mode, func(t *testing.T) {
			f := newFactory(t, "t-orch\torchestrator\tpi\nt-impl\timplementer\tpi\n")
			opts := testOpts(time.Date(2026, 12, 9, 10, 45, 0, 0, time.UTC))
			opts.Audience = "assistant"
			team := herdrtest.RegisterTeam(t, f.dir, nil)
			opts.Herdr = team.Core
			if mode == "working" {
				team.Core.Report("t2", "working", 202)
			}
			if strings.Contains(mode, "unavailable") {
				team.Core.Before = func(context.Context, herdrtest.Request) error { return exec.ErrNotFound }
			}
			f.openLog("2026-12-09T09:50:00.000Z", "wf-test")
			if !strings.Contains(mode, "empty") {
				f.addItem("2026-12-09T09:55:00.000Z", "A", "A", "feature", "a", map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"})
			}
			var open, closed string
			held := strings.Contains(mode, "held") || mode == "fold after hold"
			switch {
			case held:
				if mode == "held" {
					f.initGitWorktree("wt/app/a", "2026-12-09T10:10:00Z")
					f.appendEvent("2026-12-09T10:00:00.000Z", "t-orch", "item.assigned", strPtr("A"), map[string]any{"to": "t-impl", "step": "implementation"}, "")
				}
				f.appendEvent("2026-12-09T10:30:00.000Z", "assistant", "round.hold", nil, map[string]any{}, "night")
				open, closed = paused+resume, "round closed: "+paused
			case mode == "queued":
				open, closed = facts+prompt, "round closed: "+facts
			case mode == "mixed":
				for i, audience := range []string{"operator", "assistant"} {
					f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{"number": i + 1, "audience": audience, "blocking": true, "question": "Go?"}, "")
				}
				open, closed = blockers, "round closed: "+blockers
			}
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			cursors := filepath.Join(f.dir, "state", "cursors")
			must(os.MkdirAll(cursors, 0700))
			must(os.WriteFile(filepath.Join(cursors, "assistant"), []byte("1\n"), 0600))
			check := func(want string, ended, isHeld bool) {
				t.Helper()
				before, stamps := snapshotStatusDir(t, f.dir), snapshotTree(t, f.dir)
				res, text := renderText(t, f.dir, opts)
				var buf bytes.Buffer
				must(FormatJSON(&buf, res.Data))
				var obj map[string]any
				must(json.Unmarshal(buf.Bytes(), &obj))
				keys := strings.Fields("agents at attention disk_free_gb events factory format herdr items paused_since resources round waiting")
				if len(obj) != len(keys) || obj["format"] != float64(1) {
					t.Fatal(obj)
				}
				for _, key := range keys {
					if _, ok := obj[key]; !ok {
						t.Fatal(key)
					}
				}
				var timestamp any
				if isHeld {
					timestamp = "2026-12-09 11:30"
				}
				if obj["paused_since"] != timestamp || obj["herdr"] == strings.Contains(mode, "unavailable") {
					t.Fatal(obj)
				}
				var lines []string
				entries := []any{}
				if want != "" {
					lines = []string{"  ! " + want}
					entries = append(entries, want)
				}
				if got, ok := extractSection(text, "== Attention"); ok != (want != "") || !slices.Equal(got, lines) || !reflect.DeepEqual(obj["attention"], entries) {
					t.Fatalf("want %q, got %v\n%s", want, obj["attention"], text)
				}
				pending, ok := extractSection(text, "== Pending for assistant")
				if !ok {
					t.Fatal(text)
				}
				switch {
				case ended:
					if !slices.Equal(pending, []string{"  round closed: no action needed"}) {
						t.Fatal(pending)
					}
				case isHeld:
					if !slices.Equal(pending, []string{"  round paused: no action needed while held"}) {
						t.Fatal(pending)
					}
				case mode != "mixed":
					if !slices.Equal(pending, []string{"  none"}) {
						t.Fatal(pending)
					}
				}
				if mode == "mixed" {
					q := res.Data.Waiting.Blocking
					if len(q) != 1 || *q[0].Number != "2" || *q[0].Audience != "assistant" {
						t.Fatal(q)
					}
				}
				if !reflect.DeepEqual(before, snapshotStatusDir(t, f.dir)) || !reflect.DeepEqual(stamps, snapshotTree(t, f.dir)) {
					t.Fatal("status wrote to the round")
				}
			}
			marker := filepath.Join(f.dir, "state", "closed")
			check(open, false, held)
			must(os.Mkdir(marker, 0700))
			check(open, false, held)
			must(os.Remove(marker))
			must(os.WriteFile(marker, []byte("closed"), 0600))
			check(closed, true, held)
			must(os.Remove(marker))
			if !held || mode == "fold after hold" {
				f.appendEvent("2026-12-09T10:40:00.000Z", "assistant", "round.closed", nil, map[string]any{}, "")
				if held {
					closed = "round closed: " + facts
				}
				check(closed, true, false)
			}
		})
	}
	t.Run("stalls table", func(t *testing.T) {
		raw, err := os.ReadFile("../../references/running.md")
		if err != nil {
			t.Fatal(err)
		}
		_, tail, ok := strings.Cut(string(raw), "## 5. Stalls\n")
		section, _, end := strings.Cut(tail, "\n## 6.")
		if !ok || !end {
			t.Fatal("missing stalls section")
		}
		var open, closed string
		for _, row := range strings.Split(section, "\n") {
			if strings.HasPrefix(row, "| Open round:") {
				open = row
			}
			if strings.HasPrefix(row, "| `round closed:`") {
				closed = strings.ToLower(row)
			}
		}
		if !strings.Contains(open, "agents read orchestrator") || !strings.Contains(open, "agents send orchestrator") || !strings.Contains(closed, "unfinished work") || !strings.Contains(closed, "hold") || !strings.Contains(closed, "no action needed") || strings.Contains(closed, "prompt") || strings.Contains(closed, "resume") {
			t.Fatalf("%s\n%s", open, closed)
		}
	})
}
