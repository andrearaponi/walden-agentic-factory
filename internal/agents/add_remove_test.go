package agents

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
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
		session, err := fx.fake.Open(context.Background(), herdr.OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := session.Kill(context.Background(), "t3"); err != nil {
			t.Fatal(err)
		}
		session.Close()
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
		panes := registered(t, fx.dir).Members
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
	if !strings.Contains(out.String(), "claude --") || !strings.Contains(out.String(), "roles/monitor.md") {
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
			if c.Method != "hello" && c.Method != "terminal.list" {
				t.Fatalf("unexpected mutating Herdr call: %+v", c)
			}
		}
		// Foreign clash.
		fx.fake.Set(herdr.Terminal{Name: "t-spec2", Status: "idle", Address: "t8", State: "live"})
		err = Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-spec2", "t-spec", false)
		if err == nil || !strings.Contains(err.Error(), "t-spec2 is in use by another terminal t8") {
			t.Fatalf("foreign clash err = %v", err)
		}
		assertFileEqual(t, filepath.Join(fx.dir, "team.tsv"), teamText)
	})
}

func TestAgents_R4_AC5_LiveAddBehaviorAndFailurePreservesTeam(t *testing.T) {
	t.Run("plain shell accepted", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-orch", "", false)
		if err != nil || len(registered(t, fx.dir).Members) != 1 {
			t.Fatalf("err = %v, want one owned launch", err)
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

		// Reservation must be durable before the request.
		sawReservation := false
		fx.fake.Before = func(_ context.Context, q herdrtest.Request) error {
			if q.Method == "terminal.run" && q.Run.Name == "t-impl2" {
				f, err := round.Open(fx.dir)
				if err != nil {
					return err
				}
				reg, err := f.Terminals()
				if err != nil {
					return err
				}
				sawReservation = reg != nil && reg.Members["t-impl2"].Phase == round.Reserved && reg.Members["t-impl2"].ID == q.Run.LaunchID
			}
			return nil
		}
		if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-impl2", "t-impl", false); err != nil {
			t.Fatalf("Add t-impl2: %v", err)
		}
		if !sawReservation {
			t.Fatal("reservation was not saved before terminal.run")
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
		fx.fake.Before = func(_ context.Context, q herdrtest.Request) error {
			if q.Method == "terminal.run" {
				return errors.New("start refused")
			}
			return nil
		}
		if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-spec", "t-orch", false); err == nil {
			t.Fatal("expected start failure")
		}
		assertFileEqual(t, filepath.Join(fx.dir, "team.tsv"), teamText)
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

func registered(t *testing.T, dir string) *round.Register {
	t.Helper()
	f, err := round.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.Terminals()
	if err != nil || r == nil {
		t.Fatalf("registration: %v", err)
	}
	return r
}
