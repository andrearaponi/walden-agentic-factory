package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func cliRepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func fakeCLIExe(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "factory")
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho fake\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func runInitCLI(t *testing.T, exe string, h herdr.Client, args ...string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Main(Env{
		Args:   args,
		Stdout: &out,
		Stderr: &errBuf,
		Stdin:  strings.NewReader(""),
		Exe:    exe,
		Herdr:  h,
	})
	return code, out.String(), errBuf.String()
}

func TestInit_R1_AC1_Help(t *testing.T) {
	exe := fakeCLIExe(t)
	tmp := t.TempDir()

	for _, flag := range []string{"--help", "-h"} {
		code, stdout, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), "init", flag)
		if code != 0 {
			t.Fatalf("init %s: exit %d, stderr=%q", flag, code, stderr)
		}
		if stderr != "" {
			t.Fatalf("init %s: expected empty stderr, got %q", flag, stderr)
		}
		if !strings.HasPrefix(stdout, "usage: factory init") {
			t.Fatalf("init %s: stdout should start with usage: factory init:\n%s", flag, stdout)
		}
		for _, opt := range []string{
			"--name", "--prefix", "--update-scripts", "--product", "--as-it-is",
			"--with-open-rounds", "--from", "--take", "--update", "--new-product",
			"--update-product", "--skill",
		} {
			if !strings.Contains(stdout, opt) {
				t.Fatalf("init %s: stdout missing option %s:\n%s", flag, opt, stdout)
			}
		}
	}
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) != 0 {
		t.Fatalf("help should not write anything")
	}
}

func TestInit_R1_AC2_BadFlagsAndEmptyValues(t *testing.T) {
	exe := fakeCLIExe(t)
	tmp := t.TempDir()
	target := filepath.Join(tmp, "should-not-exist")

	badCalls := [][]string{
		{"init", "--unknown", target},
		{"init", "--name"},
		{"init", "--name", "", target},
		{"init", "--product", "", target},
		{"init", "--new-product", ""},
		{"init", "--update-product", ""},
		{"init", "--from", "", "--new-product", target},
		{"init", "--take", "", "--from", tmp, "--product", target},
		{"init", "--skill", "", target},
		{"init", target, filepath.Join(tmp, "second")},
	}
	for _, call := range badCalls {
		code, stdout, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), call...)
		if code != 2 {
			t.Fatalf("%v: exit %d, want 2 (stderr=%q)", call, code, stderr)
		}
		if stdout != "" {
			t.Fatalf("%v: expected empty stdout, got %q", call, stdout)
		}
		if !strings.Contains(stderr, "usage: factory init") {
			t.Fatalf("%v: stderr missing usage: factory init:\n%s", call, stderr)
		}
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			t.Fatalf("%v: created %s on error", call, target)
		}
	}
}

func TestInit_R1_AC3_ModeCombinations(t *testing.T) {
	exe := fakeCLIExe(t)
	tmp := t.TempDir()
	p1 := filepath.Join(tmp, "p1")
	p2 := filepath.Join(tmp, "p2")
	d1 := filepath.Join(tmp, "d1")
	r1 := filepath.Join(tmp, "r1")

	badModes := [][]string{
		{"init", "--product", p1, "--new-product", p2},
		{"init", "--product", p1, "--product", p2, d1},
		{"init", "--new-product", p1, "--update-product", p2},
		{"init"}, // round mode with no positional directory
		{"init", "--new-product", p1, d1},
		{"init", "--new-product", p1, ""},
		{"init", "--update-product", p1, d1},
		{"init", "--update-product", p1, ""},
		{"init", "--from", r1, d1},
		{"init", "--take", "docs/a.md", "--product", p1},
		{"init", "--take", "docs/a.md", "--from", r1},
		{"init", "--take", "docs/a.md", "--from", r1, "--product", p1, d1},
		{"init", "--take", "docs/a.md", "--from", r1, "--product", p1, ""},
		{"init", "--update", "--new-product", p1, "--from", r1, "--take", "docs/a.md"},
		{"init", "--update", d1},
	}
	for _, call := range badModes {
		code, stdout, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), call...)
		if code != 2 {
			t.Fatalf("%v: exit %d, want 2 (stderr=%q)", call, code, stderr)
		}
		if stdout != "" {
			t.Fatalf("%v: expected empty stdout, got %q", call, stdout)
		}
		if !strings.Contains(stderr, "usage: factory init") {
			t.Fatalf("%v: stderr missing usage:\n%s", call, stderr)
		}
	}
	entries, _ := os.ReadDir(tmp)
	if len(entries) != 0 {
		t.Fatalf("bad mode calls wrote files: %v", entries)
	}
}

func TestInit_R1_AC4_NameAndPrefixValidation(t *testing.T) {
	exe := fakeCLIExe(t)
	skill := cliRepoRoot(t)
	tmp := t.TempDir()

	badCalls := [][]string{
		{"init", "--skill", skill, "--name", "bad\nname", filepath.Join(tmp, "n1")},
		{"init", "--skill", skill, "--name", "bad\tname", filepath.Join(tmp, "n2")},
		{"init", "--skill", skill, "--prefix", "Bad", filepath.Join(tmp, "p1")},
		{"init", "--skill", skill, "--prefix", "1a", filepath.Join(tmp, "p2")},
		{"init", "--skill", skill, "--prefix", "a-", filepath.Join(tmp, "p3")},
		{"init", "--skill", skill, "--prefix", "abcdefghijklm", filepath.Join(tmp, "p4")},
	}
	for _, call := range badCalls {
		code, stdout, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), call...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "usage: factory init") {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", call, code, stdout, stderr)
		}
	}
	entries, _ := os.ReadDir(tmp)
	if len(entries) != 0 {
		t.Fatalf("invalid name/prefix created files: %v", entries)
	}

	// Valid empty prefix and valid 5-char prefix succeed.
	okEmpty := filepath.Join(tmp, "ok-empty")
	if code, _, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), "init", "--skill", skill, "--prefix", "", okEmpty); code != 0 {
		t.Fatalf("empty prefix failed: code=%d stderr=%q", code, stderr)
	}
	okValid := filepath.Join(tmp, "ok-wf-r7")
	if code, _, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), "init", "--skill", skill, "--prefix", "wf-r7", okValid); code != 0 {
		t.Fatalf("wf-r7 prefix failed: code=%d stderr=%q", code, stderr)
	}
}

func TestInit_R1_AC5_SkillResolution(t *testing.T) {
	skill := t.TempDir()
	if err := os.MkdirAll(filepath.Join(skill, "assets", "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "assets", "factory", "PLAN.md"), []byte("# {{NAME}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(skill, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	directExe := filepath.Join(skill, "scripts", "factory")
	if err := os.WriteFile(directExe, []byte("exe-bytes"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Direct <skill>/scripts/factory without --skill.
	r1 := filepath.Join(t.TempDir(), "r-direct")
	if code, _, stderr := runInitCLI(t, directExe, herdrtest.NewCore("one"), "init", r1); code != 0 {
		t.Fatalf("direct skill resolution failed: code=%d stderr=%q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(r1, "PLAN.md")); err != nil {
		t.Fatalf("r1/PLAN.md missing: %v", err)
	}

	// 2. Symlink to <skill>/scripts/factory without --skill.
	symExe := filepath.Join(t.TempDir(), "factory-link")
	if err := os.Symlink(directExe, symExe); err != nil {
		t.Fatal(err)
	}
	r2 := filepath.Join(t.TempDir(), "r-symlink")
	if code, _, stderr := runInitCLI(t, symExe, herdrtest.NewCore("one"), "init", r2); code != 0 {
		t.Fatalf("symlink skill resolution failed: code=%d stderr=%q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(r2, "PLAN.md")); err != nil {
		t.Fatalf("r2/PLAN.md missing: %v", err)
	}

	// 3. Standalone binary with explicit --skill.
	standalone := fakeCLIExe(t)
	r3 := filepath.Join(t.TempDir(), "r-flag")
	if code, _, stderr := runInitCLI(t, standalone, herdrtest.NewCore("one"), "init", "--skill", skill, r3); code != 0 {
		t.Fatalf("--skill resolution failed: code=%d stderr=%q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(r3, "PLAN.md")); err != nil {
		t.Fatalf("r3/PLAN.md missing: %v", err)
	}
}

func TestInit_R1_AC6_MissingSkillTemplates(t *testing.T) {
	exe := fakeCLIExe(t)
	emptySkill := t.TempDir()
	dst := filepath.Join(t.TempDir(), "no-round")

	code, stdout, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), "init", "--skill", emptySkill, dst)
	if code != 1 {
		t.Fatalf("missing assets/factory exit = %d, want 1", code)
	}
	if stdout != "" {
		t.Fatalf("expected empty stdout, got %q", stdout)
	}
	if !strings.Contains(stderr, emptySkill) || !strings.Contains(stderr, "--skill") {
		t.Fatalf("stderr should name %q and --skill:\n%s", emptySkill, stderr)
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatal("target dir should not be created")
	}
}

func TestInit_R1_AC7_LeadingDashPaths(t *testing.T) {
	exe := fakeCLIExe(t)
	skill := cliRepoRoot(t)

	work := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	// Create product in `-dashed`.
	if code, _, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), "init", "--skill", skill, "--new-product", "-dashed"); code != 0 {
		t.Fatalf("--new-product -dashed failed: code=%d stderr=%q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(work, "-dashed", "factory", "PLAN.md")); err != nil {
		t.Fatalf("-dashed product missing PLAN.md: %v", err)
	}

	// Commit `-dashed` as a git repo and run `--update-product -dashed`.
	gitCmd := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", filepath.Join(work, "-dashed")}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitCmd("init", "-q")
	gitCmd("config", "commit.gpgsign", "false")
	gitCmd("add", ".")
	gitCmd("commit", "-q", "-m", "init")

	if code, _, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), "init", "--skill", skill, "--update-product", "-dashed"); code != 0 {
		t.Fatalf("--update-product -dashed failed: code=%d stderr=%q", code, stderr)
	}

	// Create round in `-- -round`.
	if code, _, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), "init", "--skill", skill, "--", "-round"); code != 0 {
		t.Fatalf("init -- -round failed: code=%d stderr=%q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(work, "-round", "PLAN.md")); err != nil {
		t.Fatalf("-round missing PLAN.md: %v", err)
	}
}

func TestInit_R1_AC8_HelpAndCallerAccess(t *testing.T) {
	exe := fakeCLIExe(t)
	skill := cliRepoRoot(t)

	// 1. factory --help lists init.
	code, stdout, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), "--help")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "  init ") {
		t.Fatalf("factory --help: code=%d stderr=%q stdout=\n%s", code, stderr, stdout)
	}

	// 2. factory help assistant lists init; other 5 roles omit it.
	code, stdout, _ = runInitCLI(t, exe, herdrtest.NewCore("one"), "help", "assistant")
	if code != 0 || !strings.Contains(stdout, "factory init ") {
		t.Fatalf("help assistant should list init:\n%s", stdout)
	}
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester"} {
		code, stdout, _ = runInitCLI(t, exe, herdrtest.NewCore("one"), "help", role)
		if code != 0 || strings.Contains(stdout, "factory init ") {
			t.Fatalf("help %s should omit init:\n%s", role, stdout)
		}
	}

	// 3. Running factory init with foreign HC_TERMINAL_ID and unset HC_TERMINAL_ID both succeed with 0 Herdr calls.
	h := herdrtest.NewCore("one")
	t.Setenv("HC_TERMINAL_ID", "w99:p99")
	r1 := filepath.Join(t.TempDir(), "r-pane")
	if code, _, stderr := runInitCLI(t, exe, h, "init", "--skill", skill, r1); code != 0 {
		t.Fatalf("init with foreign HC_TERMINAL_ID failed: code=%d stderr=%q", code, stderr)
	}
	t.Setenv("HC_TERMINAL_ID", "")
	r2 := filepath.Join(t.TempDir(), "r-nopane")
	if code, _, stderr := runInitCLI(t, exe, h, "init", "--skill", skill, r2); code != 0 {
		t.Fatalf("init with unset HC_TERMINAL_ID failed: code=%d stderr=%q", code, stderr)
	}
	if len(h.Calls()) != 0 {
		t.Fatalf("init should not call Herdr, got %v", h.Calls())
	}
}

func TestInit_UpdateProductExitCode(t *testing.T) {
	exe := fakeCLIExe(t)
	skill := t.TempDir()
	tpl := filepath.Join(skill, "assets", "factory")
	if err := os.MkdirAll(tpl, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(skill, "assets", "product"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "assets", "product", "README.md"), []byte("# Product\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "assets", "product", "LESSONS.md"), []byte("# Lessons\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v1Plan := []byte("# {{NAME}}\nshared line\n")
	if err := os.WriteFile(filepath.Join(tpl, "PLAN.md"), v1Plan, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "team.tsv"), []byte("{{PREFIX}}orchestrator\torchestrator\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	prod := filepath.Join(t.TempDir(), "prod-conflict")
	if code, _, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), "init", "--skill", skill, "--new-product", prod); code != 0 {
		t.Fatalf("--new-product failed: code=%d stderr=%q", code, stderr)
	}

	gitCmd := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", prod}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitCmd("init", "-q")
	gitCmd("config", "commit.gpgsign", "false")
	gitCmd("add", ".")
	gitCmd("commit", "-q", "-m", "init")

	// Product edits line 2; skill also edits line 2 -> 3-way conflict.
	if err := os.WriteFile(filepath.Join(prod, "factory", "PLAN.md"), []byte("# {{NAME}}\nproduct edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd("add", "factory/PLAN.md")
	gitCmd("commit", "-q", "-m", "product edit")

	if err := os.WriteFile(filepath.Join(tpl, "PLAN.md"), []byte("# {{NAME}}\nskill edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runInitCLI(t, exe, herdrtest.NewCore("one"), "init", "--skill", skill, "--update-product", prod)
	if code != 1 {
		t.Fatalf("--update-product conflict exit = %d, want 1 (stdout=%q stderr=%q)", code, stdout, stderr)
	}
	if stderr != "" {
		t.Fatalf("--update-product conflict expected empty stderr, got %q", stderr)
	}
	if !strings.Contains(stdout, "CONFLICT in:") || !strings.Contains(stdout, "factory/PLAN.md") {
		t.Fatalf("--update-product conflict stdout missing CONFLICT in: factory/PLAN.md:\n%s", stdout)
	}

	// Commit the conflicted file and re-run: STILL IN CONFLICT must also exit 1 with empty stderr.
	gitCmd("add", ".")
	gitCmd("commit", "-q", "-m", "commit conflict")
	code, stdout, stderr = runInitCLI(t, exe, herdrtest.NewCore("one"), "init", "--skill", skill, "--update-product", prod)
	if code != 1 || stderr != "" || !strings.Contains(stdout, "STILL IN CONFLICT:") {
		t.Fatalf("--update-product pending conflict: code=%d stderr=%q stdout=\n%s", code, stderr, stdout)
	}

	// Resolve conflict, revert skill to v1 -> OLDER SKILL must also exit 1 with empty stderr.
	if err := os.WriteFile(filepath.Join(prod, "factory", "PLAN.md"), []byte("# {{NAME}}\nresolved\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd("add", "factory/PLAN.md")
	gitCmd("commit", "-q", "-m", "resolve")
	if err := os.WriteFile(filepath.Join(tpl, "PLAN.md"), v1Plan, 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runInitCLI(t, exe, herdrtest.NewCore("one"), "init", "--skill", skill, "--update-product", prod)
	if code != 1 || stderr != "" || !strings.Contains(stdout, "OLDER SKILL for:") {
		t.Fatalf("--update-product older skill: code=%d stderr=%q stdout=\n%s", code, stderr, stdout)
	}
}
