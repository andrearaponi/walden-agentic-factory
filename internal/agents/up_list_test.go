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

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

type testFixture struct {
	dir  string
	home string
	fake *herdrtest.Core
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

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mustMkdirAll(t, filepath.Join(dir, "roles"))
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "monitor"} {
		mustWriteFile(t, filepath.Join(dir, "roles", role+".md"), "# "+role+"\n")
	}
	return &testFixture{
		dir:  dir,
		home: home,
		fake: herdrtest.NewCore("one"),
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
	spacedDir := filepath.Join(fx.dir, "my factory")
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
	if !strings.Contains(got, "pi --append-system-prompt "+wantRole+" --label 'agent t-spec' --root "+wantRoot) {
		t.Fatalf("unexpected spec dry-run output:\n%s", got)
	}
	if !strings.Contains(got, "would start t-bare in "+wantRoot) || !strings.Contains(got, "codex\n") {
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
		for i, l := range lines {
			if strings.Contains(l, "would start "+agent+" in ") {
				return lines[i+1]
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
	var startCall herdrtest.Request
	for _, c := range fx.fake.Calls() {
		if c.Method == "terminal.run" {
			startCall = c
		}
	}
	settingsCount := 0
	settingsVal := ""
	for i, arg := range startCall.Run.Argv {
		if arg == "--settings" && i+1 < len(startCall.Run.Argv) {
			settingsCount++
			settingsVal = startCall.Run.Argv[i+1]
		}
	}
	if settingsCount != 1 || settingsVal != wantSettingsPath {
		t.Fatalf("agent start --settings count=%d val=%q, want 1 and %q (args=%v)", settingsCount, settingsVal, wantSettingsPath, startCall.Run.Argv)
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

	assertSingleGeneratedSettings := func(t *testing.T, calls []herdrtest.Request, agentName, wantPath string) {
		t.Helper()
		var sc herdrtest.Request
		found := false
		for _, c := range calls {
			if c.Method == "terminal.run" && c.Run.Name == agentName {
				sc = c
				found = true
			}
		}
		if !found {
			t.Fatalf("missing agent start call for %s", agentName)
		}
		count := 0
		val := ""
		for i, arg := range sc.Run.Argv {
			if strings.HasPrefix(arg, "--settings=") {
				t.Fatalf("unstripped --settings= argument remained in agent start for %s: %v", agentName, sc.Run.Argv)
			}
			if arg == "--settings" && i+1 < len(sc.Run.Argv) {
				count++
				val = sc.Run.Argv[i+1]
			}
		}
		if count != 1 || val != wantPath {
			t.Fatalf("agent %s --settings count=%d val=%q, want 1 and %q (args=%v)", agentName, count, val, wantPath, sc.Run.Argv)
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
