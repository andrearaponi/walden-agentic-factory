package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func makeMinimalSkill(t *testing.T, scriptNames ...string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets", "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "factory", "PLAN.md"), []byte("# Plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range scriptNames {
		if err := os.WriteFile(filepath.Join(dir, "scripts", name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestSetup_ResolveSkill(t *testing.T) {
	skill := makeMinimalSkill(t)
	exe := filepath.Join(skill, "scripts", "factory")
	if err := os.WriteFile(exe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Explicit --skill flag.
	got, err := ResolveSkill(skill, "/nonexistent/bin/factory")
	if err != nil {
		t.Fatalf("ResolveSkill(--skill): %v", err)
	}
	if got != skill {
		t.Fatalf("ResolveSkill(--skill) = %q, want %q", got, skill)
	}

	// Direct executable inside <skill>/scripts/factory.
	got, err = ResolveSkill("", exe)
	if err != nil {
		t.Fatalf("ResolveSkill(direct): %v", err)
	}
	if got != skill {
		t.Fatalf("ResolveSkill(direct) = %q, want %q", got, skill)
	}

	// Symlink to executable resolves through EvalSymlinks.
	linkDir := t.TempDir()
	linkExe := filepath.Join(linkDir, "factory")
	if err := os.Symlink(exe, linkExe); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveSkill("", linkExe)
	if err != nil {
		t.Fatalf("ResolveSkill(symlink): %v", err)
	}
	wantReal, _ := filepath.EvalSymlinks(skill)
	gotReal, _ := filepath.EvalSymlinks(got)
	if gotReal != wantReal {
		t.Fatalf("ResolveSkill(symlink) = %q, want %q", gotReal, wantReal)
	}

	// Missing assets/factory fails naming resolved path and --skill.
	empty := t.TempDir()
	_, err = ResolveSkill(empty, exe)
	if err == nil {
		t.Fatal("expected error for skill dir without assets/factory")
	}
	if !strings.Contains(err.Error(), empty) || !strings.Contains(err.Error(), "--skill") {
		t.Fatalf("error %q should name %q and --skill", err.Error(), empty)
	}

	// Executable outside any skill dir fails naming --skill.
	standalone := filepath.Join(empty, "bin", "factory")
	if err := os.MkdirAll(filepath.Dir(standalone), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(standalone, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = ResolveSkill("", standalone)
	if err == nil || !strings.Contains(err.Error(), "--skill") {
		t.Fatalf("expected error naming --skill, got %v", err)
	}

	// Verify gitBlobHash matches `git hash-object --no-filters`.
	sample := []byte("hello world\ncaf\xe9\n")
	samplePath := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(samplePath, sample, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "hash-object", "--no-filters", "--", samplePath).Output()
	if err != nil {
		t.Fatalf("git hash-object: %v", err)
	}
	wantHash := strings.TrimSpace(string(out))
	if gotHash := gitBlobHash(sample); gotHash != wantHash {
		t.Fatalf("gitBlobHash = %q, want %q", gotHash, wantHash)
	}
}

func TestSetup_R4_AC1_RetiredCatalogActiveSubset(t *testing.T) {
	stage3Names := []string{
		"with-lock.sh",
		"worktree.sh",
		"notify.sh",
		"agents.py",
		"factory-init.sh",
		"factory-adopt.py",
		"wait.py",
		"telemetry-hook.sh",
	}
	stage2Names := []string{
		"status.py",
		"view.py",
		"metrics.py",
		"approve.sh",
		"preflight-delivery.sh",
		"validate-ci-walden.sh",
		"close.py",
	}

	// Synthetic skill folder with stage-3 scripts present: exactly the 7 stage-2 scripts are active.
	preE := makeMinimalSkill(t, stage3Names...)
	activePreE := ActiveRemovedScripts(preE)
	if len(activePreE) != 7 {
		t.Fatalf("pre-E active count = %d, want 7 (%v)", len(activePreE), activePreE)
	}
	preEMap := map[string]string{}
	for _, r := range activePreE {
		preEMap[r.Name()] = r.Replacement
	}
	for _, name := range stage2Names {
		if preEMap[name] == "" {
			t.Fatalf("expected stage-2 script %q to be active with replacement", name)
		}
	}
	for _, name := range stage3Names {
		if _, found := preEMap[name]; found {
			t.Fatalf("stage-3 script %q should not be active when present in scripts/", name)
		}
	}

	// Synthetic skill folder lacking all 15 scripts: all 15 are active.
	postE := makeMinimalSkill(t, "telemetry.py", "session-costs.py")
	activePostE := ActiveRemovedScripts(postE)
	if len(activePostE) != 15 {
		t.Fatalf("post-E active count = %d, want 15 (%v)", len(activePostE), activePostE)
	}
	postEMap := map[string]string{}
	for _, r := range activePostE {
		postEMap[r.Name()] = r.Replacement
	}
	for _, name := range append(stage2Names, stage3Names...) {
		if postEMap[name] == "" {
			t.Fatalf("expected retired script %q to be active with non-empty replacement", name)
		}
	}
}

func TestSetup_ScanRemovedScripts(t *testing.T) {
	skill := makeMinimalSkill(t) // all 15 retired scripts absent -> active
	product := t.TempDir()
	factoryDir := filepath.Join(product, "factory")
	if err := os.MkdirAll(filepath.Join(factoryDir, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}

	plan := strings.Join([]string{
		"run bin/status.py bin/close.py",
		"also bin/status.py,bin/close.py;bin/with-lock.sh",
		"prefix {{FACTORY}}/bin/status.py && scripts/factory-init.sh",
		"nested bin/bin/status.py",
		"dedup bin/status.py bin/status.py",
		"crlf bin/view.py\r",
		"ignore sbin/status.py bin/status.py.bak tools/status.py my-status.py",
	}, "\n")
	if err := os.WriteFile(filepath.Join(factoryDir, "PLAN.md"), []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	// Binary file with NUL byte must be ignored.
	if err := os.WriteFile(filepath.Join(factoryDir, "hooks", "blob.bin"), []byte("a\x00bin/status.py\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	hits, err := ScanRemovedScripts(product, skill)
	if err != nil {
		t.Fatalf("ScanRemovedScripts: %v", err)
	}
	if len(hits) != 6 {
		t.Fatalf("got %d hits, want 6: %+v", len(hits), hits)
	}
	checkLine := func(idx, wantLine int, wantScripts ...string) {
		t.Helper()
		h := hits[idx]
		if h.Rel != "PLAN.md" || h.Line != wantLine || !h.TemplateBacked {
			t.Fatalf("hit[%d] = %+v, want PLAN.md:%d templateBacked=true", idx, h, wantLine)
		}
		var got []string
		for _, s := range h.Scripts {
			got = append(got, s.Name())
		}
		if strings.Join(got, ",") != strings.Join(wantScripts, ",") {
			t.Fatalf("hit[%d] scripts = %v, want %v", idx, got, wantScripts)
		}
	}
	checkLine(0, 1, "status.py", "close.py")
	checkLine(1, 2, "status.py", "close.py", "with-lock.sh")
	checkLine(2, 3, "status.py", "factory-init.sh")
	checkLine(3, 4, "status.py")
	checkLine(4, 5, "status.py")
	checkLine(5, 6, "view.py")

	// Verify isSkillScript covers files, subpaths, mixed-case, retired scripts, and factory.
	for _, yes := range []string{"bin/factory", "bin/status.py", "bin/agents.py/inside", "Bin/Agents.py", "bin/wait.py"} {
		if !isSkillScript(yes, skill) {
			t.Fatalf("isSkillScript(%q) = false, want true", yes)
		}
	}
	for _, no := range []string{"bin/custom.sh", "docs/bin/status.py", "PLAN.md"} {
		if isSkillScript(no, skill) {
			t.Fatalf("isSkillScript(%q) = true, want false", no)
		}
	}
}
