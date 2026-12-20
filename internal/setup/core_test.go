package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoreLegacyRefreshGuard(t *testing.T) {
	for _, fixture := range []string{"registered", "unreadable", "dangling", "empty"} {
		t.Run(fixture, func(t *testing.T) {
			dir := t.TempDir()
			opts := Options{Mode: ModeRound, Dir: dir, Skill: makeMinimalSkill(t), Executable: fakeExe(t, "old")}
			if err := Run(opts); err != nil {
				t.Fatal(err)
			}
			plan := filepath.Join(dir, "PLAN.md")
			if err := os.Remove(plan); err != nil {
				t.Fatal(err)
			}
			board := filepath.Join(dir, "board", "events.jsonl")
			if err := os.WriteFile(board, []byte("kept"), 0600); err != nil {
				t.Fatal(err)
			}
			legacy := filepath.Join(dir, "state", "panes.tsv")
			rows := "  # comment\r\n\n"
			var err error
			switch fixture {
			case "unreadable":
				err = os.Mkdir(legacy, 0700)
			case "dangling":
				err = os.Symlink("missing", legacy)
			default:
				if fixture == "registered" {
					rows += "wf-spec\tp2\ttab\n"
				}
				err = os.WriteFile(legacy, []byte(rows), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			opts.UpdateScripts = true
			opts.Executable = fakeExe(t, "new")
			err = Run(opts)
			want := "old"
			if fixture == "empty" {
				want = "new"
				if err != nil {
					t.Fatal(err)
				}
			} else {
				if err == nil || !strings.Contains(err.Error(), "state/panes.tsv") || !strings.Contains(err.Error(), "original binary") {
					t.Fatalf("missing refusal: %v", err)
				}
				if _, err := os.Stat(plan); !os.IsNotExist(err) {
					t.Fatal("wrote a template before refusing")
				}
			}
			for path, expected := range map[string]string{board: "kept", filepath.Join(dir, "bin", "factory"): want} {
				if b, e := os.ReadFile(path); e != nil || string(b) != expected {
					t.Fatalf("%s: %q %v", path, b, e)
				}
			}
			if fixture == "registered" {
				if b, e := os.ReadFile(legacy); e != nil || string(b) != rows {
					t.Fatal("pane rows changed")
				}
			}
		})
	}
}
