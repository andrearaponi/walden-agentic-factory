package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

type testFixture struct {
	dir  string
	home string
	fake *herdrtest.Fake
}

func newTestFixture(t *testing.T) *testFixture {
	t.Helper()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	t.Setenv("HERDR_ENV", "")
	t.Setenv("HERDR_PANE_ID", "")
	t.Setenv("HERDR_WORKSPACE_ID", "")

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	dir := t.TempDir()
	mustMkdirAll(t, filepath.Join(dir, "roles"))
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "monitor"} {
		mustWriteFile(t, filepath.Join(dir, "roles", role+".md"), "# "+role+"\n")
	}
	return &testFixture{
		dir:  dir,
		home: home,
		fake: &herdrtest.Fake{},
	}
}

func mustMkdirAll(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWriteFile(t *testing.T, p, content string) {
	t.Helper()
	mustMkdirAll(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *testFixture) writeTeam(t *testing.T, content string) {
	t.Helper()
	mustWriteFile(t, filepath.Join(f.dir, "team.tsv"), content)
}

func (f *testFixture) writeEnv(t *testing.T, content string) {
	t.Helper()
	mustWriteFile(t, filepath.Join(f.dir, "factory.env"), content)
}

func (f *testFixture) installSkill(t *testing.T, root, name, skillMD string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	mustWriteFile(t, filepath.Join(dir, "SKILL.md"), skillMD)
	return dir
}

func (f *testFixture) opts(stdout, stderr *bytes.Buffer) Options {
	return Options{
		Factory: f.dir,
		Stdout:  stdout,
		Stderr:  stderr,
		Herdr:   f.fake,
	}
}

func TestAgents_R1_AC3_TeamValidationRefusals(t *testing.T) {
	cases := []struct {
		name    string
		team    string
		wantSub string
	}{
		{
			name:    "two-column active row",
			team:    "# comment\nt-orch\torchestrator\n",
			wantSub: "line 2",
		},
		{
			name:    "uppercase agent name",
			team:    "T-Orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n",
			wantSub: "T-Orch",
		},
		{
			name:    "33-character agent name",
			team:    "a" + strings.Repeat("b", 32) + "\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n",
			wantSub: "a" + strings.Repeat("b", 32),
		},
		{
			name: "duplicate name across active and off rows",
			team: "t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n" +
				"#off t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n",
			wantSub: "t-spec",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newTestFixture(t)
			t.Setenv("HERDR_ENV", "1")
			fx.writeTeam(t, tc.team)
			var out, errBuf bytes.Buffer
			err := Up(context.Background(), fx.opts(&out, &errBuf), true)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantSub)
			}
			if len(fx.fake.Calls()) != 0 {
				t.Fatalf("expected 0 Herdr calls, got %+v", fx.fake.Calls())
			}
			if _, statErr := os.Stat(filepath.Join(fx.dir, "state")); statErr == nil {
				t.Fatal("expected no state/ directory created")
			}
		})
	}
}

func TestAgents_R1_AC4_RolePlaceholderAndQuotingRefusals(t *testing.T) {
	cases := []struct {
		name     string
		team     string
		wantSubs []string
	}{
		{
			name:     "missing role file",
			team:     "t-x\tghost\tpi\tall\t--append-system-prompt {role_file}\n",
			wantSubs: []string{"t-x", "ghost.md"},
		},
		{
			name:     "unfilled placeholder",
			team:     "t-spec\tspec\tpi\tall\t--model <provider/model> --append-system-prompt {role_file}\n",
			wantSubs: []string{"t-spec", "<provider/model>"},
		},
		{
			name:     "unclosed double quote",
			team:     "t-spec\tspec\tpi\tall\t--append-system-prompt \"{role_file}\n",
			wantSubs: []string{"t-spec", "unclosed double quote"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newTestFixture(t)
			t.Setenv("HERDR_ENV", "1")
			fx.writeTeam(t, tc.team)
			var out, errBuf bytes.Buffer
			err := Up(context.Background(), fx.opts(&out, &errBuf), true)
			if err == nil {
				t.Fatalf("expected refusal, got nil")
			}
			for _, sub := range tc.wantSubs {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("error = %q, want substring %q", err.Error(), sub)
				}
			}
			if len(fx.fake.Calls()) != 0 {
				t.Fatalf("expected 0 Herdr calls, got %+v", fx.fake.Calls())
			}
			if _, statErr := os.Stat(filepath.Join(fx.dir, "state")); statErr == nil {
				t.Fatal("expected no state/ created")
			}
		})
	}
}

func TestAgents_R1_AC5_SubstitutionsAndEmptyArgs(t *testing.T) {
	// Include a space in the factory folder path to verify per-token substitution preserves a single argv element.
	fx := newTestFixture(t)
	spacedDir := filepath.Join(t.TempDir(), "my factory")
	mustMkdirAll(t, filepath.Join(spacedDir, "roles"))
	mustWriteFile(t, filepath.Join(spacedDir, "roles", "spec.md"), "# spec\n")
	mustWriteFile(t, filepath.Join(spacedDir, "roles", "orchestrator.md"), "# orch\n")
	mustWriteFile(t, filepath.Join(spacedDir, "team.tsv"),
		"t-spec\tspec\tpi\tall\t--append-system-prompt {role_file} --label \"agent {name}\" --root {factory}\n"+
			"t-bare\torchestrator\tcodex\tall\t\n")

	var out, errBuf bytes.Buffer
	opts := Options{Factory: spacedDir, Stdout: &out, Stderr: &errBuf, Herdr: fx.fake}
	if err := Up(context.Background(), opts, true); err != nil {
		t.Fatalf("Up --dry-run: %v", err)
	}
	got := out.String()
	wantRole := ShellQuote(filepath.Join(spacedDir, "roles", "spec.md"))
	wantRoot := ShellQuote(spacedDir)
	if !strings.Contains(got, "herdr agent start t-spec --kind pi --pane '<pane>' --timeout 180000 -- --append-system-prompt "+wantRole+" --label 'agent t-spec' --root "+wantRoot) {
		t.Fatalf("unexpected spec dry-run output:\n%s", got)
	}
	if !strings.Contains(got, "  herdr agent start t-bare --kind codex --pane '<pane>' --timeout 180000\n") {
		t.Fatalf("empty args should omit --:\n%s", got)
	}
}

func TestAgents_R1_AC6_KnownCLIRoleAndSettingsChecks(t *testing.T) {
	t.Run("claude wrong role option refused", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.writeTeam(t, "t-rev\treviewer\tclaude\tall\t--append-system-prompt {role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		if err == nil || !strings.Contains(err.Error(), "t-rev") || !strings.Contains(err.Error(), "--append-system-prompt-file {role_file}") {
			t.Fatalf("err = %v, want t-rev and --append-system-prompt-file {role_file}", err)
		}
	})

	t.Run("pi wrong role option refused", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt-file {role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		if err == nil || !strings.Contains(err.Error(), "t-spec") || !strings.Contains(err.Error(), "--append-system-prompt {role_file}") {
			t.Fatalf("err = %v, want t-spec and --append-system-prompt {role_file}", err)
		}
	})

	t.Run("bare role_file refused", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.writeTeam(t, "t-spec\tspec\tpi\tall\t{role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		if err == nil || !strings.Contains(err.Error(), "--append-system-prompt") {
			t.Fatalf("err = %v, want role-option refusal", err)
		}
	})

	t.Run("claude trailing --settings refused", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.writeTeam(t, "t-rev\treviewer\tclaude\tall\t--append-system-prompt-file {role_file} --settings\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		if err == nil || !strings.Contains(err.Error(), "--settings") {
			t.Fatalf("err = %v, want missing --settings value refusal", err)
		}
	})

	t.Run("claude --settings --append-system-prompt-file refused", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.writeTeam(t, "t-rev\treviewer\tclaude\tall\t--settings --append-system-prompt-file {role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		if err == nil || !strings.Contains(err.Error(), "t-rev") {
			t.Fatalf("err = %v, want refusal on --settings followed by flag", err)
		}
	})

	t.Run("claude missing settings file refused naming expanded path", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.writeTeam(t, "t-rev\treviewer\tclaude\tall\t--append-system-prompt-file {role_file} --settings {factory}/settings/{name}.json\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		wantPath := filepath.Join(fx.dir, "settings", "t-rev.json")
		if err == nil || !strings.Contains(err.Error(), "t-rev") || !strings.Contains(err.Error(), wantPath) {
			t.Fatalf("err = %v, want t-rev and %s", err, wantPath)
		}
	})

	t.Run("claude inline JSON and existing settings file pass", func(t *testing.T) {
		fx := newTestFixture(t)
		mustWriteFile(t, filepath.Join(fx.dir, "settings", "t-rev.json"), `{"env":{}}`)
		fx.writeTeam(t,
			"t-rev\treviewer\tclaude\tall\t--append-system-prompt-file {role_file} --settings {factory}/settings/{name}.json\n"+
				"t-inline\treviewer\tclaude\tall\t--append-system-prompt-file {role_file} --settings '{\"env\": {}}'\n")
		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true); err != nil {
			t.Fatalf("expected inline JSON and existing settings file to pass, got %v", err)
		}
	})

	t.Run("claude wrong role option (= form) refused", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.writeTeam(t, "t-rev\treviewer\tclaude\tall\t--append-system-prompt={role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		if err == nil || !strings.Contains(err.Error(), "t-rev") || !strings.Contains(err.Error(), "--append-system-prompt-file {role_file}") {
			t.Fatalf("err = %v, want t-rev and --append-system-prompt-file {role_file}", err)
		}
	})

	t.Run("pi wrong role option (= form) refused", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt-file={role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		if err == nil || !strings.Contains(err.Error(), "t-spec") || !strings.Contains(err.Error(), "--append-system-prompt {role_file}") {
			t.Fatalf("err = %v, want t-spec and --append-system-prompt {role_file}", err)
		}
	})

	t.Run("claude missing settings file (= form) refused naming expanded path", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.writeTeam(t, "t-rev\treviewer\tclaude\tall\t--append-system-prompt-file={role_file} --settings={factory}/settings/{name}.json\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		wantPath := filepath.Join(fx.dir, "settings", "t-rev.json")
		if err == nil || !strings.Contains(err.Error(), "t-rev") || !strings.Contains(err.Error(), wantPath) {
			t.Fatalf("err = %v, want t-rev and %s", err, wantPath)
		}
	})

	t.Run("claude empty --settings= refused", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.writeTeam(t, "t-rev\treviewer\tclaude\tall\t--append-system-prompt-file={role_file} --settings=\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		if err == nil || !strings.Contains(err.Error(), "t-rev") || !strings.Contains(err.Error(), "does not exist") {
			t.Fatalf("err = %v, want t-rev and missing file refusal", err)
		}
	})

	t.Run("claude and pi valid = forms accepted", func(t *testing.T) {
		fx := newTestFixture(t)
		mustWriteFile(t, filepath.Join(fx.dir, "settings", "t-rev.json"), `{"env":{}}`)
		fx.writeTeam(t,
			"t-rev\treviewer\tclaude\tall\t--append-system-prompt-file={role_file} --settings={factory}/settings/{name}.json\n"+
				"t-inline\treviewer\tclaude\tall\t--append-system-prompt-file={role_file} --settings='{\"env\":{}}'\n"+
				"t-spec\tspec\tpi\tall\t--append-system-prompt={role_file}\n")
		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true); err != nil {
			t.Fatalf("expected valid = forms to pass, got %v", err)
		}
	})
}

func TestAgents_R1_AC7_UnknownKindPassthrough(t *testing.T) {
	fx := newTestFixture(t)
	fx.writeTeam(t, "t-codex\tspec\tcodex\tall\t--some-option {role_file}\n")
	var out bytes.Buffer
	if err := Up(context.Background(), fx.opts(&out, &bytes.Buffer{}), true); err != nil {
		t.Fatalf("unknown kind failed: %v", err)
	}
	wantRole := filepath.Join(fx.dir, "roles", "spec.md")
	if !strings.Contains(out.String(), "--some-option "+wantRole) {
		t.Fatalf("output missing expanded role_file:\n%s", out.String())
	}
}

func TestAgents_R2_AC1_AllOrOmittedSkillsUnchanged(t *testing.T) {
	fx := newTestFixture(t)
	mustWriteFile(t, filepath.Join(fx.dir, "settings", "t-rev.json"), `{"env":{}}`)
	fx.writeTeam(t,
		"t-pi-all\tspec\tpi\tALL\t--append-system-prompt {role_file}\n"+
			"t-pi-legacy\tspec\tpi\t--append-system-prompt {role_file}\n"+
			"t-claude-all\treviewer\tclaude\tall\t--append-system-prompt-file {role_file} --settings {factory}/settings/t-rev.json\n")
	var out bytes.Buffer
	if err := Up(context.Background(), fx.opts(&out, &bytes.Buffer{}), true); err != nil {
		t.Fatalf("Up --dry-run: %v", err)
	}
	got := out.String()
	if strings.Contains(got, "--no-skills") || strings.Contains(got, "--skill") {
		t.Fatalf("all/omitted pi rows should not add skill flags:\n%s", got)
	}
	if strings.Contains(got, filepath.Join(fx.dir, "state", "settings")) {
		t.Fatalf("all claude row should not rewrite --settings to state/settings:\n%s", got)
	}
}

func TestAgents_R2_AC2_PiSkillResolutionAndDedup(t *testing.T) {
	fx := newTestFixture(t)
	waldenDir := fx.installSkill(t, filepath.Join(fx.home, ".agents", "skills"), "walden", "# walden\n")
	testabDir := fx.installSkill(t, filepath.Join(fx.home, ".agents", "skills"), "walden-testability", "# testab\n")
	piOnlyDir := fx.installSkill(t, filepath.Join(fx.home, ".pi", "agent", "skills"), "pi-only", "# pi\n")
	// Test ~-prefixed CLAUDE_CONFIG_DIR expansion for pi lookup.
	t.Setenv("CLAUDE_CONFIG_DIR", "~/.my-claude")
	herdrDir := fx.installSkill(t, filepath.Join(fx.home, ".my-claude", "skills"), "herdr", "# herdr\n")
	// Install shadowed lower-precedence copies to enforce search order:
	// ~/.agents/skills > ~/.pi/agent/skills > <CLAUDE_CONFIG_DIR>/skills.
	fx.installSkill(t, filepath.Join(fx.home, ".pi", "agent", "skills"), "walden", "# shadowed walden in pi\n")
	fx.installSkill(t, filepath.Join(fx.home, ".my-claude", "skills"), "walden", "# shadowed walden in claude\n")
	fx.installSkill(t, filepath.Join(fx.home, ".my-claude", "skills"), "pi-only", "# shadowed pi-only in claude\n")
	absSkill := filepath.Join(t.TempDir(), "abs-skill")
	mustMkdirAll(t, absSkill)
	tildeSkill := filepath.Join(fx.home, "rel-skill")
	mustMkdirAll(t, tildeSkill)

	fx.writeTeam(t,
		"t-none\tspec\tpi\tNONE\t--append-system-prompt {role_file}\n"+
			"t-orch\torchestrator\tpi\therdr\t--append-system-prompt {role_file}\n"+
			"t-spec\tspec\tpi\twalden, walden-testability, pi-only\t--append-system-prompt {role_file}\n"+
			"t-paths\tspec\tpi\t"+absSkill+", ~/rel-skill\t--append-system-prompt {role_file}\n"+
			"t-dedup\tspec\tpi\twalden, walden, ~/.agents/skills/walden\t-ns --skill "+waldenDir+" --append-system-prompt {role_file}\n")

	var out bytes.Buffer
	if err := Up(context.Background(), fx.opts(&out, &bytes.Buffer{}), true); err != nil {
		t.Fatalf("Up --dry-run: %v", err)
	}
	lines := strings.Split(out.String(), "\n")
	findLine := func(agent string) string {
		for _, l := range lines {
			if strings.Contains(l, "herdr agent start "+agent+" ") {
				return l
			}
		}
		t.Fatalf("missing line for %s in:\n%s", agent, out.String())
		return ""
	}

	noneLine := findLine("t-none")
	if !strings.Contains(noneLine, "--no-skills") || strings.Contains(noneLine, "--skill ") {
		t.Errorf("t-none line unexpected: %s", noneLine)
	}
	orchLine := findLine("t-orch")
	if !strings.Contains(orchLine, "--no-skills --skill "+herdrDir) {
		t.Errorf("t-orch line unexpected: %s", orchLine)
	}
	specLine := findLine("t-spec")
	wantSpec := "--no-skills --skill " + waldenDir + " --skill " + testabDir + " --skill " + piOnlyDir
	if !strings.Contains(specLine, wantSpec) {
		t.Errorf("t-spec line = %s\nwant substring %s", specLine, wantSpec)
	}
	pathsLine := findLine("t-paths")
	if !strings.Contains(pathsLine, "--skill "+absSkill+" --skill "+tildeSkill) {
		t.Errorf("t-paths line unexpected: %s", pathsLine)
	}
	dedupLine := findLine("t-dedup")
	if strings.Contains(dedupLine, "--no-skills") {
		t.Errorf("t-dedup should not duplicate --no-skills when -ns is present: %s", dedupLine)
	}
	if strings.Count(dedupLine, waldenDir) != 1 {
		t.Errorf("t-dedup duplicated walden path (%d times): %s", strings.Count(dedupLine, waldenDir), dedupLine)
	}

	// Also verify duplicate skill in skills column when NOT pre-existing in row.Args.
	fx.writeTeam(t, "t-dup2\tspec\tpi\twalden, walden, ~/.agents/skills/walden\t--append-system-prompt {role_file}\n")
	out.Reset()
	if err := Up(context.Background(), fx.opts(&out, &bytes.Buffer{}), true); err != nil {
		t.Fatalf("dup2 Up: %v", err)
	}
	if strings.Count(out.String(), waldenDir) != 1 {
		t.Fatalf("skills column duplicates were not deduplicated:\n%s", out.String())
	}
}

func TestAgents_R2_AC3_PiMissingSkillRefused(t *testing.T) {
	for _, skill := range []string{"nowhere", "~/no-such-skill"} {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "t-spec\tspec\tpi\t"+skill+"\t--append-system-prompt {role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		if err == nil || !strings.Contains(err.Error(), skill) || !strings.Contains(err.Error(), "t-spec") {
			t.Fatalf("skill=%q err=%v, want missing skill and t-spec", skill, err)
		}
		if len(fx.fake.Calls()) != 0 {
			t.Fatalf("expected 0 Herdr calls, got %+v", fx.fake.Calls())
		}
	}
}

func TestAgents_R2_AC4_ClaudeSkillDiscoveryAndSettingsMerge(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	claudeCfg := filepath.Join(fx.home, "claude-cfg")
	t.Setenv("CLAUDE_CONFIG_DIR", claudeCfg)

	fx.installSkill(t, filepath.Join(claudeCfg, "skills"), "walden", "---\nname: walden\n---\n")
	fx.installSkill(t, filepath.Join(claudeCfg, "skills"), "walden-testability", "# testab\n")
	fx.installSkill(t, filepath.Join(claudeCfg, "skills"), "herdr", "# herdr\n")
	// skills/synced/*/*/SKILL.md with front-matter name override AND one with empty name: fallback.
	mustWriteFile(t, filepath.Join(claudeCfg, "skills", "synced", "org", "folder-cf", "SKILL.md"),
		"---\nname: \"cloudflare\"\ndescription: cf\n---\n")
	mustWriteFile(t, filepath.Join(claudeCfg, "skills", "synced", "org", "blank-name", "SKILL.md"),
		"---\nname:   \ndescription: oops\n---\n")
	// commands/*.md (and one shadowed by skills/walden).
	mustWriteFile(t, filepath.Join(claudeCfg, "commands", "shipit.md"), "# shipit\n")
	mustWriteFile(t, filepath.Join(claudeCfg, "commands", "walden.md"), "# cmd\n")

	mustWriteFile(t, filepath.Join(fx.dir, "settings", "t-spec.json"), `{
  "env": {"CLAUDE_CODE_DISABLE_AUTO_MEMORY": "1"},
  "skillOverrides": {"herdr": "name-only"}
}`)
	fx.writeTeam(t, "t-spec\tspec\tclaude\twalden, walden-testability\t--append-system-prompt-file {role_file} --settings {factory}/settings/{name}.json\n")

	var out, errBuf bytes.Buffer
	if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
		t.Fatalf("live Up: %v", err)
	}

	// Verify Herdr received exactly one --settings pointing at state/settings/t-spec.json.
	wantSettingsPath := filepath.Join(fx.dir, "state", "settings", "t-spec.json")
	var startCall herdrtest.Call
	for _, c := range fx.fake.Calls() {
		if c.Method == "agent start" {
			startCall = c
		}
	}
	settingsCount := 0
	settingsVal := ""
	for i, arg := range startCall.Args {
		if arg == "--settings" && i+1 < len(startCall.Args) {
			settingsCount++
			settingsVal = startCall.Args[i+1]
		}
	}
	if settingsCount != 1 || settingsVal != wantSettingsPath {
		t.Fatalf("agent start --settings count=%d val=%q, want 1 and %q (args=%v)", settingsCount, settingsVal, wantSettingsPath, startCall.Args)
	}

	data, err := os.ReadFile(wantSettingsPath)
	if err != nil {
		t.Fatalf("read generated settings: %v", err)
	}
	if !strings.HasSuffix(string(data), "\n") {
		t.Fatal("generated settings missing trailing newline")
	}
	var parsed struct {
		Env            map[string]string `json:"env"`
		SkillOverrides map[string]string `json:"skillOverrides"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal generated settings: %v", err)
	}
	if parsed.Env["CLAUDE_CODE_DISABLE_AUTO_MEMORY"] != "1" {
		t.Fatalf("env not preserved: %+v", parsed.Env)
	}
	wantOverrides := map[string]string{
		"herdr":      "name-only",
		"cloudflare": "off",
		"blank-name": "off",
		"shipit":     "off",
	}
	if !reflect.DeepEqual(parsed.SkillOverrides, wantOverrides) {
		t.Fatalf("skillOverrides = %+v, want %+v", parsed.SkillOverrides, wantOverrides)
	}

	assertSingleGeneratedSettings := func(t *testing.T, calls []herdrtest.Call, agentName, wantPath string) {
		t.Helper()
		var sc herdrtest.Call
		found := false
		for _, c := range calls {
			if c.Method == "agent start" && len(c.Args) > 0 && c.Args[0] == agentName {
				sc = c
				found = true
			}
		}
		if !found {
			t.Fatalf("missing agent start call for %s", agentName)
		}
		count := 0
		val := ""
		for i, arg := range sc.Args {
			if strings.HasPrefix(arg, "--settings=") {
				t.Fatalf("unstripped --settings= argument remained in agent start for %s: %v", agentName, sc.Args)
			}
			if arg == "--settings" && i+1 < len(sc.Args) {
				count++
				val = sc.Args[i+1]
			}
		}
		if count != 1 || val != wantPath {
			t.Fatalf("agent %s --settings count=%d val=%q, want 1 and %q (args=%v)", agentName, count, val, wantPath, sc.Args)
		}
	}

	t.Run("settings equals form stripped and merged", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		cfg := filepath.Join(fx.home, "claude-eq")
		t.Setenv("CLAUDE_CONFIG_DIR", cfg)
		fx.installSkill(t, filepath.Join(cfg, "skills"), "walden", "# walden\n")
		fx.installSkill(t, filepath.Join(cfg, "skills"), "herdr", "# herdr\n")
		mustWriteFile(t, filepath.Join(cfg, "commands", "shipit.md"), "# shipit\n")
		mustWriteFile(t, filepath.Join(fx.dir, "settings", "t-spec.json"), `{"env":{"SRC":"eq-file"},"skillOverrides":{"herdr":"name-only"}}`)
		fx.writeTeam(t, "t-spec\tspec\tclaude\twalden\t--append-system-prompt-file {role_file} --settings={factory}/settings/{name}.json\n")

		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
			t.Fatalf("Up: %v", err)
		}
		wantPath := filepath.Join(fx.dir, "state", "settings", "t-spec.json")
		assertSingleGeneratedSettings(t, fx.fake.Calls(), "t-spec", wantPath)

		raw, err := os.ReadFile(wantPath)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Env            map[string]string `json:"env"`
			SkillOverrides map[string]string `json:"skillOverrides"`
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Env, map[string]string{"SRC": "eq-file"}) {
			t.Fatalf("env = %+v, want SRC=eq-file", got.Env)
		}
		if !reflect.DeepEqual(got.SkillOverrides, map[string]string{"herdr": "name-only", "shipit": "off"}) {
			t.Fatalf("skillOverrides = %+v", got.SkillOverrides)
		}
	})

	t.Run("inline JSON settings stripped and merged", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		cfg := filepath.Join(fx.home, "claude-inline")
		t.Setenv("CLAUDE_CONFIG_DIR", cfg)
		fx.installSkill(t, filepath.Join(cfg, "skills"), "walden", "# walden\n")
		fx.installSkill(t, filepath.Join(cfg, "skills"), "herdr", "# herdr\n")
		fx.writeTeam(t,
			"t-space\tspec\tclaude\twalden\t--append-system-prompt-file {role_file} --settings '{\"env\":{\"MODE\":\"inline\"},\"skillOverrides\":{\"herdr\":\"name-only\"}}'\n"+
				"t-eq\tspec\tclaude\twalden\t--append-system-prompt-file {role_file} --settings='{\"env\":{\"MODE\":\"inline-eq\"},\"skillOverrides\":{\"herdr\":\"custom\"}}'\n")

		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
			t.Fatalf("Up: %v", err)
		}
		for _, tc := range []struct {
			agent, wantMode, wantHerdr string
		}{
			{"t-space", "inline", "name-only"},
			{"t-eq", "inline-eq", "custom"},
		} {
			wantPath := filepath.Join(fx.dir, "state", "settings", tc.agent+".json")
			assertSingleGeneratedSettings(t, fx.fake.Calls(), tc.agent, wantPath)
			raw, err := os.ReadFile(wantPath)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Env            map[string]string `json:"env"`
				SkillOverrides map[string]string `json:"skillOverrides"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Env, map[string]string{"MODE": tc.wantMode}) {
				t.Fatalf("%s env = %+v, want MODE=%s", tc.agent, got.Env, tc.wantMode)
			}
			if !reflect.DeepEqual(got.SkillOverrides, map[string]string{"herdr": tc.wantHerdr}) {
				t.Fatalf("%s skillOverrides = %+v, want herdr=%s", tc.agent, got.SkillOverrides, tc.wantHerdr)
			}
		}
	})

	t.Run("multiple settings flags stripped and last flag wins", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		cfg := filepath.Join(fx.home, "claude-multi")
		t.Setenv("CLAUDE_CONFIG_DIR", cfg)
		fx.installSkill(t, filepath.Join(cfg, "skills"), "walden", "# walden\n")
		fx.installSkill(t, filepath.Join(cfg, "skills"), "herdr", "# herdr\n")
		mustWriteFile(t, filepath.Join(cfg, "commands", "shipit.md"), "# shipit\n")
		mustWriteFile(t, filepath.Join(fx.dir, "settings", "first.json"), `{"env":{"WHICH":"first","ONLY_FIRST":"1"},"skillOverrides":{"herdr":"from-first","shipit":"keep-first"}}`)
		mustWriteFile(t, filepath.Join(fx.dir, "settings", "second.json"), `{"env":{"WHICH":"second"},"skillOverrides":{"herdr":"from-second"}}`)
		fx.writeTeam(t, "t-spec\tspec\tclaude\twalden\t--append-system-prompt-file {role_file} --settings {factory}/settings/first.json --settings={factory}/settings/second.json\n")

		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
			t.Fatalf("Up: %v", err)
		}
		wantPath := filepath.Join(fx.dir, "state", "settings", "t-spec.json")
		assertSingleGeneratedSettings(t, fx.fake.Calls(), "t-spec", wantPath)

		raw, err := os.ReadFile(wantPath)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Env            map[string]string `json:"env"`
			SkillOverrides map[string]string `json:"skillOverrides"`
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Env, map[string]string{"WHICH": "second"}) {
			t.Fatalf("env = %+v, want only second flag env", got.Env)
		}
		if !reflect.DeepEqual(got.SkillOverrides, map[string]string{"herdr": "from-second", "shipit": "off"}) {
			t.Fatalf("skillOverrides = %+v, want last-flag override and hidden shipit", got.SkillOverrides)
		}
	})
}

func TestAgents_R2_AC5_ClaudeDryRunWritesNoSettings(t *testing.T) {
	fx := newTestFixture(t)
	fx.installSkill(t, filepath.Join(fx.home, ".claude", "skills"), "walden", "# walden\n")
	fx.writeTeam(t, "t-spec\tspec\tclaude\twalden\t--append-system-prompt-file {role_file}\n")

	var out bytes.Buffer
	if err := Up(context.Background(), fx.opts(&out, &bytes.Buffer{}), true); err != nil {
		t.Fatalf("Up --dry-run: %v", err)
	}
	wantPath := filepath.Join(fx.dir, "state", "settings", "t-spec.json")
	if !strings.Contains(out.String(), "--settings "+wantPath) {
		t.Fatalf("dry-run missing generated settings path:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(fx.dir, "state", "settings")); err == nil {
		t.Fatal("dry-run must not create state/settings/")
	}
}

func TestAgents_R2_AC6_ClaudeMissingSkillOrBadSettingsRefused(t *testing.T) {
	t.Run("missing skill", func(t *testing.T) {
		fx := newTestFixture(t)
		fx.installSkill(t, filepath.Join(fx.home, ".claude", "skills"), "walden", "# walden\n")
		fx.writeTeam(t, "t-spec\tspec\tclaude\twalden, nowhere\t--append-system-prompt-file {role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
		if err == nil || !strings.Contains(err.Error(), "nowhere") || !strings.Contains(err.Error(), "t-spec") {
			t.Fatalf("err = %v, want nowhere and t-spec", err)
		}
	})

	for _, tc := range []struct {
		name    string
		content string
	}{
		{"malformed JSON", `{broken`},
		{"JSON array", `["not", "an", "object"]`},
		{"JSON null", `null`},
		{"non-object skillOverrides", `{"skillOverrides": "bad"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newTestFixture(t)
			fx.installSkill(t, filepath.Join(fx.home, ".claude", "skills"), "walden", "# walden\n")
			mustWriteFile(t, filepath.Join(fx.dir, "settings", "t-spec.json"), tc.content)
			fx.writeTeam(t, "t-spec\tspec\tclaude\twalden\t--append-system-prompt-file {role_file} --settings {factory}/settings/{name}.json\n")
			err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
			if err == nil || !strings.Contains(err.Error(), "t-spec") || !strings.Contains(err.Error(), "JSON") {
				t.Fatalf("case %s: err = %v, want t-spec and JSON error", tc.name, err)
			}
		})
	}

	for _, tc := range []struct {
		name    string
		arg     string
		wantSub string
	}{
		{"inline malformed JSON", `--settings '{broken'`, "invalid character"},
		{"inline malformed JSON (= form)", `--settings='{broken'`, "invalid character"},
		{"inline non-object skillOverrides", `--settings '{"skillOverrides": "bad"}'`, "expected a JSON object"},
		{"inline trailing garbage", `--settings='{}extra'`, "invalid character"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newTestFixture(t)
			fx.installSkill(t, filepath.Join(fx.home, ".claude", "skills"), "walden", "# walden\n")
			fx.writeTeam(t, "t-spec\tspec\tclaude\twalden\t--append-system-prompt-file {role_file} "+tc.arg+"\n")
			err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
			if err == nil || !strings.Contains(err.Error(), "t-spec") || !strings.Contains(err.Error(), "JSON") || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("case %s: err = %v, want t-spec, JSON, and %q", tc.name, err, tc.wantSub)
			}
			if strings.Contains(err.Error(), "no such file") {
				t.Fatalf("case %s: inline JSON was treated as a file path: %v", tc.name, err)
			}
		})
	}
}

func TestAgents_R2_AC7_UnknownKindSkillFilterRefused(t *testing.T) {
	fx := newTestFixture(t)
	fx.writeTeam(t, "t-codex\tspec\tcodex\twalden\t--role {role_file}\n")
	err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true)
	if err == nil || !strings.Contains(err.Error(), "t-codex") || !strings.Contains(err.Error(), "codex") {
		t.Fatalf("err = %v, want t-codex and codex", err)
	}
	fx.writeTeam(t, "t-codex\tspec\tcodex\tall\t--role {role_file}\n")
	if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), true); err != nil {
		t.Fatalf("codex with all should pass: %v", err)
	}
}

func TestAgents_R3_AC1_UpAtomicPreChecks(t *testing.T) {
	t.Run("no enabled rows", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "#off t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false)
		if err == nil || !strings.Contains(err.Error(), "no enabled agent") {
			t.Fatalf("err = %v", err)
		}
		if len(fx.fake.Calls()) != 0 {
			t.Fatalf("expected 0 Herdr calls, got %+v", fx.fake.Calls())
		}
	})

	t.Run("bad second row starts nobody", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t,
			"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
				"t-bad\tspec\tclaude\tall\t--append-system-prompt {role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false)
		if err == nil || !strings.Contains(err.Error(), "t-bad") {
			t.Fatalf("err = %v", err)
		}
		if len(fx.fake.Calls()) != 0 {
			t.Fatalf("expected 0 Herdr calls, got %+v", fx.fake.Calls())
		}
		if _, statErr := os.Stat(filepath.Join(fx.dir, "state")); statErr == nil {
			t.Fatal("state/ should not be created")
		}
	})

	t.Run("foreign name clash refused in live and dry-run", func(t *testing.T) {
		for _, dry := range []bool{false, true} {
			fx := newTestFixture(t)
			t.Setenv("HERDR_ENV", "1")
			fp := fx.fake.AddStranger("t-spec", "working")
			fx.writeTeam(t,
				"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
					"t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
			err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), dry)
			if err == nil {
				t.Fatalf("dry=%v: expected foreign clash refusal", dry)
			}
			for _, sub := range []string{"t-spec in pane " + fp, "AGENT_PREFIX", "team.tsv"} {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("dry=%v: err=%q missing %q", dry, err.Error(), sub)
				}
			}
			for _, c := range fx.fake.Calls() {
				if c.Method != "agent list" {
					t.Fatalf("dry=%v: unexpected Herdr call %+v", dry, c)
				}
			}
			if _, statErr := os.Stat(filepath.Join(fx.dir, "state")); statErr == nil {
				t.Fatalf("dry=%v: state/ should not be created", dry)
			}
		}
	})
}

func TestAgents_R3_AC2_UpDryRunInsideAndOutsideHerdr(t *testing.T) {
	for _, in := range []bool{true, false} {
		fx := newTestFixture(t)
		if in {
			t.Setenv("HERDR_ENV", "1")
		} else {
			t.Setenv("HERDR_ENV", "")
		}
		fx.writeEnv(t, "TAB_LABEL=\"my-tab\"\n")
		fx.writeTeam(t,
			"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
				"t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
		var out bytes.Buffer
		if err := Up(context.Background(), fx.opts(&out, &bytes.Buffer{}), true); err != nil {
			t.Fatalf("inHerdr=%v: Up --dry-run: %v", in, err)
		}
		got := out.String()
		if !strings.Contains(got, "would create a Herdr tab 'my-tab' with cwd "+fx.dir+", then:\n") {
			t.Errorf("missing tab header:\n%s", got)
		}
		if strings.Count(got, "  (split the largest pane)\n") != 1 {
			t.Errorf("expected 1 split marker:\n%s", got)
		}
		if in {
			if !strings.Contains(got, "names: free in this Herdr session\n") {
				t.Errorf("missing free-names line:\n%s", got)
			}
		} else {
			if !strings.Contains(got, "names: not checked, this is not a pane inside Herdr\n") {
				t.Errorf("missing not-checked line:\n%s", got)
			}
		}
		for _, c := range fx.fake.Calls() {
			if c.Method == "tab create" || c.Method == "pane split" || c.Method == "agent start" {
				t.Fatalf("dry-run made mutating Herdr call: %+v", c)
			}
		}
		if _, statErr := os.Stat(filepath.Join(fx.dir, "state")); statErr == nil {
			t.Fatal("dry-run created state/")
		}
	}
}

func TestAgents_R3_AC3_LiveUpOutsideHerdrOrAlreadyRunningRefused(t *testing.T) {
	t.Run("outside Herdr refused", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false)
		if err == nil || !strings.Contains(err.Error(), "HERDR_ENV") {
			t.Fatalf("err = %v, want HERDR_ENV refusal", err)
		}
	})

	t.Run("already running refused advising factory agents add NAME", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t,
			"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
				"t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
			t.Fatalf("first Up: %v", err)
		}
		callsBefore := len(fx.fake.Calls())
		err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false)
		if err == nil || !strings.Contains(err.Error(), "t-orch") || !strings.Contains(err.Error(), "factory agents add NAME") {
			t.Fatalf("second Up err = %v, want running agents and factory agents add NAME", err)
		}
		for _, c := range fx.fake.Calls()[callsBefore:] {
			if c.Method == "tab create" || c.Method == "pane split" || c.Method == "agent start" {
				t.Fatalf("refused Up made mutating call: %+v", c)
			}
		}
	})
}

func TestAgents_R3_AC4_UpAfterHerdrRestartOverwritesStalePanes(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	fx.writeTeam(t,
		"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
			"t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
	if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
		t.Fatalf("first Up: %v", err)
	}
	oldPanes, err := LoadPanes(fx.dir)
	if err != nil {
		t.Fatal(err)
	}

	fx.fake.Restart()
	// Seed an extra dead stale entry not present as an enabled row in team.tsv.
	oldPanes["t-stale"] = PaneRecord{Pane: "p99", Tab: "t9"}
	if err := SavePanes(fx.dir, oldPanes); err != nil {
		t.Fatal(err)
	}

	if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
		t.Fatalf("Up after restart: %v", err)
	}
	newPanes, err := LoadPanes(fx.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(newPanes) != 2 {
		t.Fatalf("expected 2 panes after restart, got %+v", newPanes)
	}
	if _, hasStale := newPanes["t-stale"]; hasStale {
		t.Fatalf("dead stale entry t-stale was not pruned from state/panes.tsv: %+v", newPanes)
	}
	if newPanes["t-orch"].Pane == oldPanes["t-orch"].Pane {
		t.Fatalf("expected fresh pane IDs after restart: old=%+v new=%+v", oldPanes, newPanes)
	}

	t.Run("prunes dead stale entries while retaining still-live off agent", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t,
			"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
				"#off t-mon\tmonitor\tpi\tall\t--append-system-prompt {role_file}\n")
		// Start #off t-mon via Add so it is live in Herdr and recorded in state/panes.tsv.
		if err := Add(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), "t-mon", "", false); err != nil {
			t.Fatalf("Add t-mon: %v", err)
		}
		// Keep t-mon marked #off in team.tsv while still live, and add dead stale entries.
		fx.writeTeam(t,
			"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
				"#off t-mon\tmonitor\tpi\tall\t--append-system-prompt {role_file}\n")
		seeded, err := LoadPanes(fx.dir)
		if err != nil {
			t.Fatal(err)
		}
		monRec := seeded["t-mon"]
		seeded["t-stale"] = PaneRecord{Pane: "p99", Tab: "t9"}
		seeded["t-orch"] = PaneRecord{Pane: "p88", Tab: "t8"}
		if err := SavePanes(fx.dir, seeded); err != nil {
			t.Fatal(err)
		}

		if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
			t.Fatalf("Up with live #off monitor and stale entries: %v", err)
		}
		after, err := LoadPanes(fx.dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, hasStale := after["t-stale"]; hasStale {
			t.Fatalf("dead stale entry t-stale was not pruned: %+v", after)
		}
		if after["t-mon"] != monRec {
			t.Fatalf("still-live #off agent t-mon was not retained: got %+v, want %+v", after["t-mon"], monRec)
		}
		if after["t-orch"].Pane == "" || after["t-orch"].Pane == "p88" {
			t.Fatalf("expected fresh pane for t-orch, got %+v", after["t-orch"])
		}
	})
}

func TestAgents_R3_AC5_LayoutOverflowAndPanesWrittenBeforeStart(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("HERDR_WORKSPACE_ID", "ws-7")
	fx.writeEnv(t, "ROUND=wf-r7\n")
	teamText := "" +
		"t-a\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n" +
		"t-b\tspec\tpi\tall\t--append-system-prompt {role_file}\n" +
		"t-c\timplementer\tpi\tall\t--append-system-prompt {role_file}\n" +
		"t-d\treviewer\tpi\tall\t--append-system-prompt {role_file}\n" +
		"t-e\tmonitor\tpi\tall\t--append-system-prompt {role_file}\n"
	fx.writeTeam(t, teamText)

	// 160x40 -> split right (two 80x40) -> split down (two 80x20) -> split down (two 80x20) -> all 80x20 can still split right (40x20)!
	// Use 158x58 so:
	//   p1: 158x58 (>= 2.2*58=127.6, >=80) -> split right -> p1:79x58, p2:79x58
	//   p1: 79x58 (height >= 30) -> split down -> p1:79x29 (unsplittable!), p3:79x29 (unsplittable!)
	//   p2: 79x58 (height >= 30) -> split down -> p2:79x29 (unsplittable!), p4:79x29 (unsplittable!)
	//   5th agent (t-e): all 4 panes are 79x29 -> overflow tab "wf-r7 +"!
	fx.fake.DefaultRect = herdr.Rect{Width: 158, Height: 58}

	var observedBeforeStart []string
	fx.fake.OnCall = func(c herdrtest.Call) {
		if c.Method != "agent start" {
			return
		}
		agentName := c.Args[0]
		panes, err := LoadPanes(fx.dir)
		if err != nil {
			t.Errorf("LoadPanes before start of %s: %v", agentName, err)
			return
		}
		if rec, ok := panes[agentName]; !ok || rec.Pane == "" || rec.Tab == "" {
			t.Errorf("state/panes.tsv missing 3-col record for %s before agent start: %+v", agentName, panes)
			return
		}
		observedBeforeStart = append(observedBeforeStart, agentName)
	}

	if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
		t.Fatalf("Up: %v", err)
	}
	wantObserved := []string{"t-a", "t-b", "t-c", "t-d", "t-e"}
	if !reflect.DeepEqual(observedBeforeStart, wantObserved) {
		t.Fatalf("observed before start = %v, want %v", observedBeforeStart, wantObserved)
	}

	var tabLabels []string
	var splitDirs []string
	for _, c := range fx.fake.Calls() {
		if c.Method == "tab create" {
			for i, a := range c.Args {
				if a == "--label" && i+1 < len(c.Args) {
					tabLabels = append(tabLabels, c.Args[i+1])
				}
			}
		}
		if c.Method == "pane split" {
			for i, a := range c.Args {
				if a == "--direction" && i+1 < len(c.Args) {
					splitDirs = append(splitDirs, c.Args[i+1])
				}
			}
		}
	}
	if !reflect.DeepEqual(tabLabels, []string{"wf-r7", "wf-r7 +"}) {
		t.Fatalf("tab labels = %v, want [wf-r7, wf-r7 +]", tabLabels)
	}
	if !reflect.DeepEqual(splitDirs, []string{"right", "down", "down"}) {
		t.Fatalf("split directions = %v, want [right down down]", splitDirs)
	}

	// team.tsv must be byte-identical.
	gotTeam, err := os.ReadFile(filepath.Join(fx.dir, "team.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotTeam) != teamText {
		t.Fatalf("team.tsv modified by Up")
	}

	t.Run("tab label precedence TAB_LABEL over ROUND over folder basename", func(t *testing.T) {
		firstTabLabel := func(t *testing.T, calls []herdrtest.Call) string {
			t.Helper()
			for _, c := range calls {
				if c.Method == "tab create" {
					for i, a := range c.Args {
						if a == "--label" && i+1 < len(c.Args) {
							return c.Args[i+1]
						}
					}
				}
			}
			t.Fatalf("no tab create call with --label in %+v", calls)
			return ""
		}

		for _, tc := range []struct {
			name      string
			envText   string
			wantLabel func(dir string) string
		}{
			{
				name:      "TAB_LABEL wins over ROUND",
				envText:   "TAB_LABEL=\"preferred-tab\"\nROUND=\"wf-r7\"\n",
				wantLabel: func(string) string { return "preferred-tab" },
			},
			{
				name:      "ROUND wins when TAB_LABEL unset",
				envText:   "ROUND=\"wf-r7\"\n",
				wantLabel: func(string) string { return "wf-r7" },
			},
			{
				name:      "folder basename fallback when neither set",
				envText:   "AGENT_PREFIX=\"t-\"\n",
				wantLabel: filepath.Base,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fx := newTestFixture(t)
				t.Setenv("HERDR_ENV", "1")
				t.Setenv("TAB_LABEL", "")
				t.Setenv("ROUND", "")
				fx.writeEnv(t, tc.envText)
				fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
				if err := Up(context.Background(), fx.opts(&bytes.Buffer{}, &bytes.Buffer{}), false); err != nil {
					t.Fatalf("Up: %v", err)
				}
				got := firstTabLabel(t, fx.fake.Calls())
				want := tc.wantLabel(fx.dir)
				if got != want {
					t.Fatalf("tab label = %q, want %q", got, want)
				}
			})
		}
	})
}

func TestAgents_R3_AC6_RetryOnFakeClockAndReadinessWarning(t *testing.T) {
	t.Run("succeeds on attempt 3 after two 3-second fake-clock ticks", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))

		attempts := 0
		fx.fake.StartFunc = func(name, kind, paneID string, timeout time.Duration, extraArgs []string) error {
			attempts++
			if attempts < 3 {
				return errors.New("pane not at prompt yet")
			}
			fx.fake.List = append(fx.fake.List, herdr.Agent{Name: name, PaneID: paneID, Status: "idle"})
			return nil
		}

		var out, errBuf bytes.Buffer
		opts := fx.opts(&out, &errBuf)
		opts.Now = clk.Now
		opts.After = clk.After

		done := make(chan error, 1)
		go func() {
			done <- Up(context.Background(), opts, false)
		}()

		clk.BlockUntil(1)
		clk.Advance(3 * time.Second) // clock-bound
		clk.BlockUntil(1)
		clk.Advance(3 * time.Second) // clock-bound

		if err := <-done; err != nil {
			t.Fatalf("Up: %v", err)
		}
		if attempts != 3 {
			t.Fatalf("attempts = %d, want 3", attempts)
		}
		wantAsked := []time.Duration{3 * time.Second, 3 * time.Second} // clock-bound
		if !reflect.DeepEqual(clk.Asked(), wantAsked) {
			t.Fatalf("clk.Asked() = %v, want %v", clk.Asked(), wantAsked)
		}
	})

	t.Run("non-zero exit while live prints readiness warning", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
		fx.fake.StartFunc = func(name, kind, paneID string, timeout time.Duration, extraArgs []string) error {
			fx.fake.List = append(fx.fake.List, herdr.Agent{Name: name, PaneID: paneID, Status: "working"})
			return herdr.ErrTimeout
		}

		var out, errBuf bytes.Buffer
		if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
			t.Fatalf("Up: %v", err)
		}
		if !strings.Contains(errBuf.String(), "agents: t-spec started but is not ready yet: read its pane (") {
			t.Fatalf("expected readiness warning on stderr, got %q", errBuf.String())
		}
	})
}

func TestAgents_R3_AC7_StartFailureTruncationAndFallback(t *testing.T) {
	t.Run("stdout-only 500-char CLI error truncated to 400 chars", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")

		sh, err := exec.LookPath("sh")
		if err != nil {
			t.Fatal(err)
		}
		binDir := t.TempDir()
		longOut := strings.Repeat("Z", 500)
		fakeHerdr := "#!" + sh + "\n" +
			`case "$1:$2" in` + "\n" +
			`  agent:list) printf '{"result":{"agents":[]}}\n' ;;` + "\n" +
			`  tab:create) printf '{"result":{"tab":{"tab_id":"t1"},"root_pane":{"pane_id":"p1"}}}\n' ;;` + "\n" +
			`  agent:start) printf '` + longOut + `\n'; exit 1 ;;` + "\n" +
			`esac` + "\n"
		if err := os.WriteFile(filepath.Join(binDir, "herdr"), []byte(fakeHerdr), 0o755); err != nil {
			t.Fatal(err)
		}
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		opts := Options{
			Factory: fx.dir,
			Stdout:  &bytes.Buffer{},
			Stderr:  &bytes.Buffer{},
			Herdr:   herdr.CLI{Path: filepath.Join(binDir, "herdr")},
			Now:     clk.Now,
			After:   clk.After,
		}

		done := make(chan error, 1)
		go func() { done <- Up(context.Background(), opts, false) }()
		for i := 0; i < 3; i++ {
			clk.BlockUntil(1)
			clk.Advance(3 * time.Second) // clock-bound
		}
		err = <-done
		if err == nil {
			t.Fatal("expected start failure")
		}
		wantPrefix := "could not start t-spec in p1: " + strings.Repeat("Z", 400)
		if err.Error() != wantPrefix {
			t.Fatalf("err len=%d val=%q\nwant len=%d val=%q", len(err.Error()), err.Error(), len(wantPrefix), wantPrefix)
		}
	})

	t.Run("non-CommandError ErrTimeout falls back to err.Error()", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "t-spec\tspec\tpi\tall\t--append-system-prompt {role_file}\n")
		clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
		fx.fake.StartFunc = func(name, kind, paneID string, timeout time.Duration, extraArgs []string) error {
			return herdr.ErrTimeout
		}
		opts := fx.opts(&bytes.Buffer{}, &bytes.Buffer{})
		opts.Now = clk.Now
		opts.After = clk.After

		done := make(chan error, 1)
		go func() { done <- Up(context.Background(), opts, false) }()
		for i := 0; i < 3; i++ {
			clk.BlockUntil(1)
			clk.Advance(3 * time.Second) // clock-bound
		}
		err := <-done
		if err == nil || !strings.Contains(err.Error(), "could not start t-spec in ") || !strings.Contains(err.Error(), herdr.ErrTimeout.Error()) {
			t.Fatalf("err = %v, want t-spec and ErrTimeout text", err)
		}
	})
}

func TestAgents_R3_AC8_StartedOutputFallbackPromptAndListTable(t *testing.T) {
	fx := newTestFixture(t)
	t.Setenv("HERDR_ENV", "1")
	fx.writeTeam(t,
		"t-with\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
			"t-without\tspec\tcodex\tall\t--model foo\n")

	var out, errBuf bytes.Buffer
	if err := Up(context.Background(), fx.opts(&out, &errBuf), false); err != nil {
		t.Fatalf("Up: %v", err)
	}
	sent := fx.fake.Sent()
	if len(sent) != 1 || sent[0].Method != "agent prompt" || sent[0].Args[0] != "t-without" {
		t.Fatalf("expected exactly one fallback prompt for t-without, got %+v", sent)
	}
	wantPrompt := "Read " + filepath.Join(fx.dir, "roles", "spec.md") + " now: it is your role in this factory. Then wait for work."
	if sent[0].Args[1] != wantPrompt {
		t.Fatalf("prompt = %q, want %q", sent[0].Args[1], wantPrompt)
	}

	got := out.String()
	if !strings.Contains(got, "started  t-with                     orchestrator  ") {
		t.Errorf("missing started line for t-with:\n%s", got)
	}
	if !strings.Contains(got, "started  t-without                  spec          ") {
		t.Errorf("missing started line for t-without:\n%s", got)
	}
	headerIdx := strings.Index(got, "NAME                       ROLE          KIND      PANE     STATE\n")
	if headerIdx < 0 {
		t.Fatalf("missing list header after started lines:\n%s", got)
	}
	if strings.LastIndex(got, "started  ") > headerIdx {
		t.Fatalf("list table should follow started lines:\n%s", got)
	}
}

func TestAgents_R5_AC1_ListFormattingInsideAndOutsideHerdr(t *testing.T) {
	fx := newTestFixture(t)
	fx.writeTeam(t,
		"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
			"t-spec\tspec\tclaude\tall\t--append-system-prompt-file {role_file}\n"+
			"t-lost\timplementer\tpi\tall\t--append-system-prompt {role_file}\n"+
			"t-taken\treviewer\tpi\tall\t--append-system-prompt {role_file}\n"+
			"#off t-mon\tmonitor\tclaude\tall\t--append-system-prompt-file {role_file}\n")
	if err := SavePanes(fx.dir, map[string]PaneRecord{
		"t-orch":  {Pane: "p1", Tab: "t1"},
		"t-spec":  {Pane: "p2", Tab: "t1"},
		"t-lost":  {Pane: "p3", Tab: "t1"},
		"t-taken": {Pane: "p4", Tab: "t1"},
	}); err != nil {
		t.Fatal(err)
	}
	fx.fake.List = []herdr.Agent{
		{Name: "t-orch", PaneID: "p1", Status: "working"},
		{Name: "t-spec", PaneID: "p2", Status: ""},
		{Name: "t-taken", PaneID: "p99", Status: "idle"},
	}

	// Inside Herdr
	t.Setenv("HERDR_ENV", "1")
	var out bytes.Buffer
	if err := List(context.Background(), fx.opts(&out, &bytes.Buffer{})); err != nil {
		t.Fatalf("List inside Herdr: %v", err)
	}
	wantInside := "" +
		"NAME                       ROLE          KIND      PANE     STATE\n" +
		"t-orch                     orchestrator  pi        p1       working\n" +
		"t-spec                     spec          claude    p2       unknown\n" +
		"t-lost                     implementer   pi        p3       not running\n" +
		"t-taken                    reviewer      pi        p4       NAME TAKEN by another agent, in pane p99\n" +
		"t-mon                      monitor       claude    -        off\n"
	if out.String() != wantInside {
		t.Fatalf("List inside Herdr =\n%s\nwant:\n%s", out.String(), wantInside)
	}

	// Outside Herdr: zero Herdr calls, appends notice.
	t.Setenv("HERDR_ENV", "")
	callsBefore := len(fx.fake.Calls())
	out.Reset()
	if err := List(context.Background(), fx.opts(&out, &bytes.Buffer{})); err != nil {
		t.Fatalf("List outside Herdr: %v", err)
	}
	if len(fx.fake.Calls()) != callsBefore {
		t.Fatalf("List outside Herdr should not call Herdr: %+v", fx.fake.Calls()[callsBefore:])
	}
	if !strings.HasSuffix(out.String(), "(not inside Herdr: states and name clashes are not checked)\n") {
		t.Fatalf("missing outside-Herdr notice:\n%s", out.String())
	}
}

func TestAgents_R5_AC3_NonZeroAgentListTreatedAsEmpty(t *testing.T) {
	t.Run("fake AgentsErr", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t,
			"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n"+
				"#off t-mon\tmonitor\tclaude\tall\t--append-system-prompt-file {role_file}\n")
		fx.fake.AgentsErr = errors.New("exit status 1")
		var out bytes.Buffer
		if err := List(context.Background(), fx.opts(&out, &bytes.Buffer{})); err != nil {
			t.Fatalf("List should succeed on non-zero agent list: %v", err)
		}
		if !strings.Contains(out.String(), "not running") || !strings.Contains(out.String(), "off") {
			t.Fatalf("unexpected List output:\n%s", out.String())
		}
	})

	t.Run("real CLI exiting 1", func(t *testing.T) {
		fx := newTestFixture(t)
		t.Setenv("HERDR_ENV", "1")
		fx.writeTeam(t, "t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n")
		sh, err := exec.LookPath("sh")
		if err != nil {
			t.Fatal(err)
		}
		binDir := t.TempDir()
		herdrPath := filepath.Join(binDir, "herdr")
		if err := os.WriteFile(herdrPath, []byte("#!"+sh+"\necho 'server down' >&2; exit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		opts := Options{Factory: fx.dir, Stdout: &out, Stderr: &bytes.Buffer{}, Herdr: herdr.CLI{Path: herdrPath}}
		if err := List(context.Background(), opts); err != nil {
			t.Fatalf("List with failing herdr CLI: %v", err)
		}
		if !strings.Contains(out.String(), "not running") {
			t.Fatalf("expected 'not running' in:\n%s", out.String())
		}
	})
}
