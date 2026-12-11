package agents

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func TestAgents_R1_AC2_TeamParsingAndCommentPreservation(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	fx.installSkill(t, filepath.Join(fx.home, ".agents", "skills"), "walden", "# walden\n")

	initialTeam := "" +
		"# Header comment\n" +
		"\n" +
		"#off short-comment-with-fewer-than-3-cols\n" +
		"t-orch\torchestrator\tpi\t--append-system-prompt {role_file}\n" +
		"t-impl\timplementer\tpi\twalden\t--append-system-prompt {role_file}\n" +
		"# mid comment\n" +
		"#off t-mon\tmonitor\tclaude\tall\t--append-system-prompt-file {role_file}\n" +
		"\n"
	fx.writeTeam(t, initialTeam)

	team, err := LoadTeam(fx.dir)
	if err != nil {
		t.Fatalf("LoadTeam: %v", err)
	}
	if len(team.Rows) != 3 {
		t.Fatalf("len(Rows) = %d, want 3: %+v", len(team.Rows), team.Rows)
	}
	// Legacy 4-column row: Skills == nil.
	if team.Rows[0].Name != "t-orch" || team.Rows[0].Skills != nil || team.Rows[0].Args != "--append-system-prompt {role_file}" {
		t.Fatalf("row 0 unexpected: %+v", team.Rows[0])
	}
	// 5-column row: Skills == "walden".
	if team.Rows[1].Name != "t-impl" || team.Rows[1].Skills == nil || *team.Rows[1].Skills != "walden" {
		t.Fatalf("row 1 unexpected: %+v", team.Rows[1])
	}
	// Disabled #off row.
	if team.Rows[2].Name != "t-mon" || !team.Rows[2].Off {
		t.Fatalf("row 2 unexpected: %+v", team.Rows[2])
	}

	// Start team, add a clone, then remove it: unrelated comments and blank lines must survive.
	if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-impl2", "t-impl", false); err != nil {
		t.Fatalf("Add clone: %v", err)
	}
	if err := Remove(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-impl2", false); err != nil {
		t.Fatalf("Remove clone: %v", err)
	}
	after, err := os.ReadFile(filepath.Join(fx.dir, "team.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(after)
	for _, want := range []string{
		"# Header comment\n\n#off short-comment-with-fewer-than-3-cols\n",
		"# mid comment\n",
		"#off t-mon\tmonitor\tclaude\tall\t--append-system-prompt-file {role_file}\n",
		"#off t-impl2\timplementer\tpi\twalden\t--append-system-prompt {role_file}\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rewritten team.tsv missing %q:\n%s", want, got)
		}
	}
}

func TestAgents_R4_AC1_AgentPrefixResolution(t *testing.T) {
	t.Run("with AGENT_PREFIX=t-", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeEnv(t, "AGENT_PREFIX=\"t-\"\n")
		fx.writeTeam(t,
			"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
				"t-implementer\timplementer\tpi\tall\t--append-system-prompt {role_file}\n"+
				"t-implementer2\timplementer\tpi\tall\t--append-system-prompt {role_file}\n")
		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
			t.Fatalf("Up: %v", err)
		}
		// Lose implementer2 and revive using unprefixed name.
		fx.fake.Lose("t-implementer2")
		if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "implementer2", "", false); err != nil {
			t.Fatalf("Add implementer2: %v", err)
		}
		// Clone implementer3 --like implementer (both unprefixed).
		if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "implementer3", "implementer", false); err != nil {
			t.Fatalf("Add implementer3 --like implementer: %v", err)
		}
		// Remove using unprefixed name.
		if err := Remove(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "implementer3", false); err != nil {
			t.Fatalf("Remove implementer3: %v", err)
		}
		team, err := LoadTeam(fx.dir)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, r := range team.Rows {
			if r.Name == "t-implementer3" && r.Off {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected disabled t-implementer3 in team.tsv: %+v", team.Rows)
		}
	})

	t.Run("without AGENT_PREFIX names are verbatim", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
			t.Fatalf("Up: %v", err)
		}
		if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "spec", "orch", false); err != nil {
			t.Fatalf("Add spec: %v", err)
		}
		panes, _ := LoadPanes(fx.dir)
		if _, ok := panes["spec"]; !ok {
			t.Fatalf("expected verbatim 'spec' in panes: %+v", panes)
		}
	})
}

func TestAgents_R4_AC2_AddExistingDisabledAndCloneRows(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	fx.installSkill(t, filepath.Join(fx.home, ".agents", "skills"), "walden", "# walden\n")
	fx.writeEnv(t, "AGENT_PREFIX=t-\n")
	fx.writeTeam(t,
		"t-implementer\timplementer\tpi\twalden\t--append-system-prompt {role_file}\n"+
			"#off t-usage\tmonitor\tclaude\tall\t--append-system-prompt-file {role_file}\n")

	// Dry-run on #off row ignores --like if passed.
	var out bytes.Buffer
	if err := Add(context.Background(), fx.opts(&out, &bytes.Buffer{}), "usage", "implementer", true); err != nil {
		t.Fatalf("Add usage --dry-run: %v", err)
	}
	if !strings.Contains(out.String(), "--kind claude") || !strings.Contains(out.String(), "roles/monitor.md") {
		t.Fatalf("expected existing #off claude monitor row, got:\n%s", out.String())
	}

	// Start team and clone t-implementer3 --like implementer; verify skills column copied.
	if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "implementer3", "implementer", false); err != nil {
		t.Fatalf("Add implementer3: %v", err)
	}
	team, err := LoadTeam(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	var cloned *Row
	for i := range team.Rows {
		if team.Rows[i].Name == "t-implementer3" {
			cloned = &team.Rows[i]
		}
	}
	if cloned == nil || cloned.Role != "implementer" || cloned.Kind != "pi" || cloned.Skills == nil || *cloned.Skills != "walden" {
		t.Fatalf("cloned row mismatch: %+v", cloned)
	}
}

func TestAgents_R4_AC3_AddRefusalsPreserveDiskAndHerdr(t *testing.T) {
	t.Run("missing row without --like", func(t *testing.T) {
		fx := newTestFixture(t)
		teamText := "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"
		fx.writeTeam(t, teamText)
		err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-new", "", false)
		if err == nil || !strings.Contains(err.Error(), "t-new") || !strings.Contains(err.Error(), "--like") {
			t.Fatalf("err = %v", err)
		}
		assertFileEqual(t, filepath.Join(fx.dir, "team.tsv"), teamText)
	})

	t.Run("unknown --like source", func(t *testing.T) {
		fx := newTestFixture(t)
		teamText := "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"
		fx.writeTeam(t, teamText)
		err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-new", "t-ghost", false)
		if err == nil || !strings.Contains(err.Error(), "t-ghost") {
			t.Fatalf("err = %v", err)
		}
		assertFileEqual(t, filepath.Join(fx.dir, "team.tsv"), teamText)
	})

	t.Run("invalid new name", func(t *testing.T) {
		fx := newTestFixture(t)
		teamText := "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"
		fx.writeTeam(t, teamText)
		err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "BadName", "t-orch", false)
		if err == nil || !strings.Contains(err.Error(), "BadName") {
			t.Fatalf("err = %v", err)
		}
		assertFileEqual(t, filepath.Join(fx.dir, "team.tsv"), teamText)
	})

	t.Run("missing per-agent settings file for cloned {name}", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		mustWriteFile(t, filepath.Join(fx.dir, "settings", "t-rev.json"), `{"env":{}}`)
		teamText := "t-rev\treviewer\tclaude\tall\t--append-system-prompt-file {role_file} --settings {factory}/settings/{name}.json\n"
		fx.writeTeam(t, teamText)
		err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-rev2", "t-rev", false)
		wantPath := filepath.Join(fx.dir, "settings", "t-rev2.json")
		if err == nil || !strings.Contains(err.Error(), wantPath) {
			t.Fatalf("err = %v, want %s", err, wantPath)
		}
		assertFileEqual(t, filepath.Join(fx.dir, "team.tsv"), teamText)
		if _, statErr := os.Stat(filepath.Join(fx.dir, "state")); statErr == nil {
			t.Fatal("state/ should not be created")
		}
	})

	t.Run("foreign clash and already running", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		teamText := "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n" +
			"t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n"
		fx.writeTeam(t, teamText)
		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
			t.Fatalf("Up: %v", err)
		}
		// Already running.
		callsBefore := len(fx.fake.Calls())
		err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", "", false)
		if err == nil || !strings.Contains(err.Error(), "already running") {
			t.Fatalf("already-running err = %v", err)
		}
		for _, c := range fx.fake.Calls()[callsBefore:] {
			if c.Method == "pane split" || c.Method == "tab create" || c.Method == "agent start" {
				t.Fatalf("unexpected mutating Herdr call: %+v", c)
			}
		}
		// Foreign clash.
		fp := fx.fake.AddStranger("t-spec2", "idle")
		err = Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-spec2", "t-spec", false)
		if err == nil || !strings.Contains(err.Error(), "t-spec2 in pane "+fp) {
			t.Fatalf("foreign clash err = %v", err)
		}
		assertFileEqual(t, filepath.Join(fx.dir, "team.tsv"), teamText)
	})
}

func TestAgents_R4_AC4_AddDryRun(t *testing.T) {
	for _, in := range []bool{false, true} {
		fx := newTestFixture(t)
		if in {
			t.Setenv("HERDR_ENV", "1")
		}
		fx.writeEnv(t, "AGENT_PREFIX=t-\n")
		teamText := "t-implementer\timplementer\tpi\tall\t--append-system-prompt {role_file}\n" +
			"#off t-usage\tmonitor\tclaude\tall\t--append-system-prompt-file {role_file}\n"
		fx.writeTeam(t, teamText)

		var out bytes.Buffer
		if err := Add(context.Background(), fx.opts(&out, &bytes.Buffer{}), "usage", "", true); err != nil {
			t.Fatalf("in=%v add usage --dry-run: %v", in, err)
		}
		if !strings.HasPrefix(out.String(), "would split the largest pane of the factory and run:\n  herdr agent start t-usage ") {
			t.Fatalf("unexpected dry-run stdout:\n%s", out.String())
		}
		out.Reset()
		if err := Add(context.Background(), fx.opts(&out, &bytes.Buffer{}), "implementer3", "implementer", true); err != nil {
			t.Fatalf("in=%v add implementer3 --dry-run: %v", in, err)
		}
		if !strings.Contains(out.String(), "herdr agent start t-implementer3 ") {
			t.Fatalf("unexpected clone dry-run stdout:\n%s", out.String())
		}
		assertFileEqual(t, filepath.Join(fx.dir, "team.tsv"), teamText)
		if _, err := os.Stat(filepath.Join(fx.dir, "state")); err == nil {
			t.Fatal("dry-run should not create state/")
		}
	}
}

func TestAgents_R4_AC5_LiveAddBehaviorAndFailurePreservesTeam(t *testing.T) {
	t.Run("outside Herdr refused", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", "", false)
		if err == nil || !strings.Contains(err.Error(), "HERDR_ENV") {
			t.Fatalf("err = %v, want HERDR_ENV refusal", err)
		}
	})

	t.Run("revive off row, clone with trailing blanks trimmed, no list table", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.installSkill(t, filepath.Join(fx.home, ".agents", "skills"), "walden", "# walden\n")
		fx.writeTeam(t,
			"t-impl\timplementer\tpi\twalden\t--append-system-prompt {role_file}\n"+
				"#off t-mon\tmonitor\tclaude\tall\t--append-system-prompt-file {role_file}\n\n\n")
		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
			t.Fatalf("Up: %v", err)
		}

		// Revive #off t-mon.
		var out bytes.Buffer
		if err := Add(context.Background(), fx.opts(&out, &bytes.Buffer{}), "t-mon", "", false); err != nil {
			t.Fatalf("Add t-mon: %v", err)
		}
		if strings.Contains(out.String(), "NAME                       ROLE") {
			t.Fatalf("Add must not print list table:\n%s", out.String())
		}
		if !strings.HasPrefix(out.String(), "started  t-mon") {
			t.Fatalf("Add missing started line:\n%s", out.String())
		}

		// Clone t-impl2 --like t-impl and verify panes.tsv saved before agent start.
		sawPaneBeforeStart := false
		fx.fake.OnCall = func(c herdrtest.Call) {
			if c.Method == "agent start" && len(c.Args) > 0 && c.Args[0] == "t-impl2" {
				panes, _ := LoadPanes(fx.dir)
				if rec, ok := panes["t-impl2"]; ok && rec.Pane != "" && rec.Tab != "" {
					sawPaneBeforeStart = true
				}
			}
		}
		if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-impl2", "t-impl", false); err != nil {
			t.Fatalf("Add t-impl2: %v", err)
		}
		if !sawPaneBeforeStart {
			t.Fatal("state/panes.tsv was not saved before agent start")
		}
		raw, _ := os.ReadFile(filepath.Join(fx.dir, "team.tsv"))
		if !strings.HasSuffix(string(raw), "t-impl2\timplementer\tpi\twalden\t--append-system-prompt {role_file}\n") {
			t.Fatalf("unexpected team.tsv tail:\n%q", string(raw))
		}
		if strings.Contains(string(raw), "#off t-mon") {
			t.Fatalf("t-mon should have been enabled in team.tsv:\n%s", string(raw))
		}
	})

	t.Run("start failure leaves team.tsv byte-identical", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		teamText := "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"
		fx.writeTeam(t, teamText)
		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
			t.Fatalf("Up: %v", err)
		}
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		fx.fake.StartFunc = func(name, kind, paneID string, timeout time.Duration, extraArgs []string) error {
			return errors.New("start refused")
		}
		opts := fx.opts(&bytes.Buffer{}, &bytes.Buffer{})
		opts.Now = clk.Now
		opts.After = clk.After

		done := make(chan error, 1)
		go func() { done <- Add(context.Background(), opts, "t-spec", "t-orch", false) }()
		for i := 0; i < 3; i++ {
			clk.BlockUntil(1)
			clk.Advance(3 * time.Second) // clock-bound
		}
		if err := <-done; err == nil {
			t.Fatal("expected start failure")
		}
		assertFileEqual(t, filepath.Join(fx.dir, "team.tsv"), teamText)
	})
}

func TestAgents_R4_AC6_RemovePreCheckRefusals(t *testing.T) {
	t.Run("outside Herdr", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		_ = SavePanes(fx.dir, map[string]PaneRecord{"t-orch": {Pane: "p1", Tab: "t1"}})
		err := Remove(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", false)
		if err == nil || !strings.Contains(err.Error(), "HERDR_ENV") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("unrecorded agent name", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		err := Remove(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", false)
		if err == nil || !strings.Contains(err.Error(), "state/panes.tsv") {
			t.Fatalf("err = %v", err)
		}
		if len(fx.fake.Calls()) != 0 {
			t.Fatalf("expected 0 Herdr calls, got %+v", fx.fake.Calls())
		}
	})

	t.Run("missing or malformed team.tsv refused before closing pane", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		_ = SavePanes(fx.dir, map[string]PaneRecord{"t-orch": {Pane: "p1", Tab: "t1"}})
		err := Remove(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", false)
		if err == nil || !strings.Contains(err.Error(), "team.tsv") {
			t.Fatalf("missing team.tsv err = %v", err)
		}
		fx.writeTeam(t, "broken-row\n")
		err = Remove(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", false)
		if err == nil || !strings.Contains(err.Error(), "line 1") {
			t.Fatalf("malformed team.tsv err = %v", err)
		}
		if len(fx.fake.Calls()) != 0 {
			t.Fatalf("expected 0 Herdr calls, got %+v", fx.fake.Calls())
		}
	})

	t.Run("working agent refused without --force", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		teamText := "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"
		fx.writeTeam(t, teamText)
		_ = SavePanes(fx.dir, map[string]PaneRecord{"t-orch": {Pane: "p1", Tab: "t1"}})
		fx.fake.List = []herdr.Agent{{Name: "t-orch", PaneID: "p1", Status: "working"}}

		err := Remove(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", false)
		if err == nil || !strings.Contains(err.Error(), "working") || !strings.Contains(err.Error(), "--force") {
			t.Fatalf("err = %v", err)
		}
		for _, c := range fx.fake.Calls() {
			if c.Method == "pane close" {
				t.Fatalf("must not close pane of working agent: %+v", c)
			}
		}
		assertFileEqual(t, filepath.Join(fx.dir, "team.tsv"), teamText)
		panes, _ := LoadPanes(fx.dir)
		if _, ok := panes["t-orch"]; !ok {
			t.Fatal("panes.tsv should still contain t-orch")
		}
	})
}

func TestAgents_R4_AC7_RemoveIdleAndForceWorking(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
		force  bool
	}{
		{"idle without force", "idle", false},
		{"working with force", "working", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newTestFixture(t)
			t.Setenv("HERDR_ENV", "1")
			fx.writeEnv(t, "AGENT_PREFIX=t-\n")
			fx.writeTeam(t, "t-impl\timplementer\tpi\tall\t--append-system-prompt {role_file}\n")
			if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
				t.Fatalf("Up: %v", err)
			}
			for i := range fx.fake.List {
				if fx.fake.List[i].Name == "t-impl" {
					fx.fake.List[i].Status = tc.status
				}
			}

			var out, errBuf bytes.Buffer
			if err := Remove(context.Background(), fx.opts(&out, &errBuf), "impl", tc.force); err != nil {
				t.Fatalf("Remove: %v", err)
			}
			closed := false
			for _, c := range fx.fake.Calls() {
				if c.Method == "pane close" {
					closed = true
				}
			}
			if !closed {
				t.Fatal("expected pane close call")
			}
			panes, _ := LoadPanes(fx.dir)
			if len(panes) != 0 {
				t.Fatalf("panes should be empty, got %+v", panes)
			}
			rawTeam, _ := os.ReadFile(filepath.Join(fx.dir, "team.tsv"))
			if !strings.HasPrefix(string(rawTeam), "#off t-impl\t") {
				t.Fatalf("team.tsv not disabled:\n%s", string(rawTeam))
			}
			wantOut := "removed  t-impl (its row in team.tsv is off; `factory agents add t-impl` brings it back)\n"
			if out.String() != wantOut {
				t.Fatalf("stdout = %q, want %q", out.String(), wantOut)
			}
		})
	}
}

func TestAgents_R4_AC8_RemoveForeignTakenDoesNotClosePane(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
	if err := SavePanes(fx.dir, map[string]PaneRecord{"t-spec": {Pane: "p2", Tab: "t1"}}); err != nil {
		t.Fatal(err)
	}
	fx.fake.List = []herdr.Agent{{Name: "t-spec", PaneID: "p99", Status: "working"}}

	var out, errBuf bytes.Buffer
	if err := Remove(context.Background(), fx.opts(&out, &errBuf), "t-spec", false); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	for _, c := range fx.fake.Calls() {
		if c.Method == "pane close" {
			t.Fatalf("must send zero pane close calls when foreign owns name: %+v", c)
		}
	}
	wantErr := "agents: the name t-spec now belongs to another agent (pane p99): nothing is closed\n"
	if errBuf.String() != wantErr {
		t.Fatalf("stderr = %q, want %q", errBuf.String(), wantErr)
	}
	panes, _ := LoadPanes(fx.dir)
	if len(panes) != 0 {
		t.Fatalf("panes should be cleaned: %+v", panes)
	}
	rawTeam, _ := os.ReadFile(filepath.Join(fx.dir, "team.tsv"))
	if !strings.HasPrefix(string(rawTeam), "#off t-spec\t") {
		t.Fatalf("team.tsv should be disabled:\n%s", string(rawTeam))
	}
	if !strings.Contains(out.String(), "removed  t-spec ") {
		t.Fatalf("missing removed line on stdout: %q", out.String())
	}
}

func TestAgents_R5_AC2_MissingHerdrRefused(t *testing.T) {
	runCases := func(t *testing.T, mkClient func(t *testing.T) herdr.Client) {
		t.Helper()
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		_ = SavePanes(fx.dir, map[string]PaneRecord{"t-orch": {Pane: "p1", Tab: "t1"}})

		opts := Options{Factory: fx.dir, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Herdr: mkClient(t)}

		for _, tc := range []struct {
			name string
			fn   func() error
		}{
			{"list", func() error { return List(context.Background(), opts) }},
			{"up", func() error { return Up(context.Background(), opts, false) }},
			{"add", func() error { return Add(context.Background(), opts, "t-orch", "", false) }},
			{"remove", func() error { return Remove(context.Background(), opts, "t-orch", false) }},
		} {
			err := tc.fn()
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), "herdr") {
				t.Errorf("%s: err = %v, want refusal naming herdr", tc.name, err)
			}
		}
	}

	t.Run("fake AgentsErr exec.ErrNotFound", func(t *testing.T) {
		runCases(t, func(t *testing.T) herdr.Client {
			return &herdrtest.Fake{AgentsErr: exec.ErrNotFound}
		})
	})

	t.Run("real CLI with empty PATH", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		runCases(t, func(t *testing.T) herdr.Client {
			return herdr.CLI{}
		})
	})
}

func TestAgents_R5_AC4_TabCreateAndPaneSplitStdoutFallback(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	longMsg := strings.Repeat("E", 500)

	t.Run("tab create failure in Up", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		herdrPath := filepath.Join(t.TempDir(), "herdr")
		script := "#!" + sh + "\n" +
			`case "$1:$2" in` + "\n" +
			`  agent:list) printf '{"result":{"agents":[]}}\n' ;;` + "\n" +
			`  tab:create) printf '` + longMsg + `\n'; exit 1 ;;` + "\n" +
			`esac` + "\n"
		if err := os.WriteFile(herdrPath, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		opts := Options{Factory: fx.dir, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Herdr: herdr.CLI{Path: herdrPath}}
		err := Up(context.Background(), opts, false)
		want := "herdr tab create failed: " + strings.Repeat("E", 400)
		if err == nil || err.Error() != want {
			t.Fatalf("err = %v, want %q", err, want)
		}
	})

	t.Run("pane split failure in Add", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t,
			"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
				"t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
		_ = SavePanes(fx.dir, map[string]PaneRecord{"t-orch": {Pane: "p1", Tab: "t1"}})
		herdrPath := filepath.Join(t.TempDir(), "herdr")
		script := "#!" + sh + "\n" +
			`case "$1:$2" in` + "\n" +
			`  agent:list) printf '{"result":{"agents":[{"name":"t-orch","pane_id":"p1","agent_status":"idle"}]}}\n' ;;` + "\n" +
			`  pane:layout) printf '{"result":{"layout":{"panes":[{"pane_id":"p1","rect":{"width":240,"height":60}}]}}}\n' ;;` + "\n" +
			`  pane:split) printf '` + longMsg + `\n'; exit 1 ;;` + "\n" +
			`esac` + "\n"
		if err := os.WriteFile(herdrPath, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		opts := Options{Factory: fx.dir, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Herdr: herdr.CLI{Path: herdrPath}}
		err := Add(context.Background(), opts, "t-spec", "", false)
		want := "herdr pane split failed: " + strings.Repeat("E", 400)
		if err == nil || err.Error() != want {
			t.Fatalf("err = %v, want %q", err, want)
		}
	})
}

func assertFileEqual(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(got) != want {
		t.Fatalf("%s modified:\ngot:\n%q\nwant:\n%q", path, string(got), want)
	}
}
