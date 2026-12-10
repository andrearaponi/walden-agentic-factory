package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func TestAgents_TeamAndShellWords(t *testing.T) {
	t.Run("ValidName", func(t *testing.T) {
		valid := []string{"a", "wf7-spec", "t_impl2", "a" + strings.Repeat("0", 31)}
		for _, n := range valid {
			if !ValidName(n) {
				t.Errorf("ValidName(%q) = false, want true", n)
			}
		}
		invalid := []string{"", "A", "1agent", "wf-Spec", "a b", "a.b", "a" + strings.Repeat("0", 32)}
		for _, n := range invalid {
			if ValidName(n) {
				t.Errorf("ValidName(%q) = true, want false", n)
			}
		}
	})

	t.Run("ParseShellWords", func(t *testing.T) {
		cases := []struct {
			in   string
			want []string
		}{
			{"", nil},
			{"   \t  ", nil},
			{"--model foo --settings '{\"env\": {}}'", []string{"--model", "foo", "--settings", `{"env": {}}`}},
			{`--msg "hello \"world\" \\ \$ \x"`, []string{"--msg", `hello "world" \ $ \x`}},
			{`a\ b '' ""`, []string{"a b", "", ""}},
		}
		for _, tc := range cases {
			got, err := ParseShellWords(tc.in)
			if err != nil {
				t.Errorf("ParseShellWords(%q) unexpected err: %v", tc.in, err)
				continue
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ParseShellWords(%q) = %#v, want %#v", tc.in, got, tc.want)
			}
		}
		bad := []string{`"unclosed`, `'unclosed`, `trailing\`, `"trailing\`}
		for _, in := range bad {
			if _, err := ParseShellWords(in); err == nil {
				t.Errorf("ParseShellWords(%q) succeeded, want error", in)
			}
		}
	})

	t.Run("ShellQuote", func(t *testing.T) {
		cases := []struct {
			in   string
			want string
		}{
			{"", "''"},
			{"--skill", "--skill"},
			{"/tmp/fac/state/settings/t-spec.json", "/tmp/fac/state/settings/t-spec.json"},
			{"a_b@c%d+e=f:g,h.i/j-k", "a_b@c%d+e=f:g,h.i/j-k"},
			{"<pane>", "'<pane>'"},
			{"has space", "'has space'"},
			{"it's", `'it'\''s'`},
		}
		for _, tc := range cases {
			if got := ShellQuote(tc.in); got != tc.want {
				t.Errorf("ShellQuote(%q) = %q, want %q", tc.in, got, tc.want)
			}
		}
	})

	t.Run("WriteTeam atomic and RowText", func(t *testing.T) {
		dir := t.TempDir()
		s := "walden"
		r5 := Row{Name: "t-spec", Role: "spec", Kind: "pi", Skills: &s, Args: "--append-system-prompt {role_file}"}
		r4 := Row{Name: "t-orch", Role: "orchestrator", Kind: "pi", Skills: nil, Args: "--append-system-prompt {role_file}"}
		if got := RowText(r5); got != "t-spec\tspec\tpi\twalden\t--append-system-prompt {role_file}" {
			t.Fatalf("RowText(5-col) = %q", got)
		}
		if got := RowText(r4); got != "t-orch\torchestrator\tpi\t--append-system-prompt {role_file}" {
			t.Fatalf("RowText(4-col) = %q", got)
		}
		lines := []string{"# header", RowText(r5), "", "#off " + RowText(r4), ""}
		if err := WriteTeam(dir, lines); err != nil {
			t.Fatalf("WriteTeam: %v", err)
		}
		team, err := LoadTeam(dir)
		if err != nil {
			t.Fatalf("LoadTeam: %v", err)
		}
		if len(team.Rows) != 2 || team.Rows[0].Off || !team.Rows[1].Off {
			t.Fatalf("unexpected rows: %+v", team.Rows)
		}
		if team.Rows[0].Skills == nil || *team.Rows[0].Skills != "walden" {
			t.Fatalf("row 0 skills = %v, want walden", team.Rows[0].Skills)
		}
		if team.Rows[1].Skills != nil {
			t.Fatalf("row 1 skills = %v, want nil (legacy 4-col)", *team.Rows[1].Skills)
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".tmp-") {
				t.Fatalf("leftover temp file %s", e.Name())
			}
		}
	})
}

func TestAgents_PanesAndSplitGeometry(t *testing.T) {
	t.Run("SavePanes and LoadPanes 3-column invariant", func(t *testing.T) {
		dir := t.TempDir()
		empty, err := LoadPanes(dir)
		if err != nil || len(empty) != 0 {
			t.Fatalf("missing LoadPanes = (%v, %v), want empty map", empty, err)
		}
		want := map[string]PaneRecord{
			"t-spec": {Pane: "p2", Tab: "t1"},
			"t-orch": {Pane: "p1", Tab: "t1"},
		}
		if err := SavePanes(dir, want); err != nil {
			t.Fatalf("SavePanes: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "state", "panes.tsv"))
		if err != nil {
			t.Fatalf("read panes.tsv: %v", err)
		}
		wantFile := "t-orch\tp1\tt1\nt-spec\tp2\tt1\n"
		if string(raw) != wantFile {
			t.Fatalf("panes.tsv =\n%q\nwant:\n%q", string(raw), wantFile)
		}
		// Append a malformed 2-column line and verify LoadPanes ignores it.
		if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), append(raw, []byte("short\tp9\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := LoadPanes(dir)
		if err != nil {
			t.Fatalf("LoadPanes: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("LoadPanes = %+v, want %+v", got, want)
		}
	})

	t.Run("SplitDirection boundaries", func(t *testing.T) {
		cases := []struct {
			w, h int
			want string
		}{
			{240, 60, "right"}, // 240 >= 132 && >= 80
			{132, 60, "right"}, // exact 2.2 * 60 = 132
			{131, 60, "down"},  // < 2.2*60, height >= 30
			{79, 30, "down"},   // width < 80, height >= 30
			{80, 29, "right"},  // height < 30, width >= 80
			{79, 29, ""},       // too small in both dimensions
		}
		for _, tc := range cases {
			if got := SplitDirection(tc.w, tc.h); got != tc.want {
				t.Errorf("SplitDirection(%d, %d) = %q, want %q", tc.w, tc.h, got, tc.want)
			}
		}
	})

	t.Run("allocatePane splits largest and opens overflow tab", func(t *testing.T) {
		t.Setenv("HERDR_WORKSPACE_ID", "ws-1")
		ctx := context.Background()
		dir := t.TempDir()
		fake := &herdrtest.Fake{DefaultRect: herdr.Rect{Width: 160, Height: 40}}

		tab, err := fake.TabCreate(ctx, "ws-1", dir, "r7", true)
		if err != nil {
			t.Fatal(err)
		}
		panes := map[string]PaneRecord{"t-1": {Pane: tab.RootPaneID, Tab: tab.TabID}}

		// 160x40 -> 160 >= 88 -> split right -> two 80x40 panes.
		p2, t2, err := allocatePane(ctx, fake, dir, "r7", panes)
		if err != nil {
			t.Fatalf("allocatePane 1: %v", err)
		}
		if t2 != tab.TabID {
			t.Fatalf("split 1 tab = %q, want %q", t2, tab.TabID)
		}
		panes["t-2"] = PaneRecord{Pane: p2, Tab: t2}

		// Largest panes are 80x40 (< 2.2*40=88, height >= 30) -> split down -> 80x20.
		p3, t3, err := allocatePane(ctx, fake, dir, "r7", panes)
		if err != nil {
			t.Fatalf("allocatePane 2: %v", err)
		}
		if t3 != tab.TabID {
			t.Fatalf("split 2 tab = %q, want %q", t3, tab.TabID)
		}
		panes["t-3"] = PaneRecord{Pane: p3, Tab: t3}

		// Force overflow: fake with unsplittable 70x20 pane opens "r7 +" tab.
		small := &herdrtest.Fake{DefaultRect: herdr.Rect{Width: 70, Height: 20}}
		st, err := small.TabCreate(ctx, "ws-1", dir, "r7", true)
		if err != nil {
			t.Fatal(err)
		}
		smallPanes := map[string]PaneRecord{"t-1": {Pane: st.RootPaneID, Tab: st.TabID}}
		op, ot, err := allocatePane(ctx, small, dir, "r7", smallPanes)
		if err != nil {
			t.Fatalf("overflow allocatePane: %v", err)
		}
		if ot == st.TabID || op == "" {
			t.Fatalf("expected overflow tab, got pane=%q tab=%q (orig=%q)", op, ot, st.TabID)
		}
		calls := small.Calls()
		last := calls[len(calls)-1]
		if last.Method != "tab create" || !strings.Contains(strings.Join(last.Args, " "), "r7 +") {
			t.Fatalf("expected overflow tab create 'r7 +', got %+v", last)
		}
	})
}

func TestAgents_R5_AC5_KindsOutput(t *testing.T) {
	// Plain text output in sorted key order: claude before pi.
	var plain bytes.Buffer
	if err := Kinds(&plain, false); err != nil {
		t.Fatalf("Kinds(plain): %v", err)
	}
	claudeIdx := strings.Index(plain.String(), "claude")
	piIdx := strings.Index(plain.String(), "\npi ")
	if claudeIdx < 0 || piIdx < 0 || claudeIdx >= piIdx {
		t.Fatalf("plain output missing sorted claude/pi:\n%s", plain.String())
	}
	if !strings.Contains(plain.String(), "--append-system-prompt-file") || !strings.Contains(plain.String(), "--settings") {
		t.Fatalf("plain output missing claude options:\n%s", plain.String())
	}
	if !strings.Contains(plain.String(), "--append-system-prompt") {
		t.Fatalf("plain output missing pi role option:\n%s", plain.String())
	}

	// JSON output with exact schema and [] (not null) for pi file_options.
	var js bytes.Buffer
	if err := Kinds(&js, true); err != nil {
		t.Fatalf("Kinds(json): %v", err)
	}
	if !strings.Contains(js.String(), `"file_options": []`) {
		t.Fatalf("JSON output should serialize empty file_options as []:\n%s", js.String())
	}
	var decoded map[string]KindInfo
	if err := json.Unmarshal(js.Bytes(), &decoded); err != nil {
		t.Fatalf("Kinds JSON invalid: %v\n%s", err, js.String())
	}
	want := map[string]KindInfo{
		"claude": {Label: "Claude Code", RoleOption: "--append-system-prompt-file", FileOptions: []string{"--settings"}},
		"pi":     {Label: "pi", RoleOption: "--append-system-prompt", FileOptions: []string{}},
	}
	if !reflect.DeepEqual(decoded, want) {
		t.Fatalf("Kinds JSON decoded = %+v, want %+v", decoded, want)
	}
}
