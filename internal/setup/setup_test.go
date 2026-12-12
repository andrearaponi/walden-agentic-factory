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
	stage2Names := make([]string, 0, 7)
	stage3Names := make([]string, 0, 8)
	stage4Names := make([]string, 0, 17)
	for i, r := range RetiredCatalog {
		switch {
		case i < 7:
			stage2Names = append(stage2Names, r.Name())
		case i < 15:
			stage3Names = append(stage3Names, r.Name())
		default:
			stage4Names = append(stage4Names, r.Name())
		}
	}
	if len(RetiredCatalog) != 32 || len(stage4Names) != 17 {
		t.Fatalf("RetiredCatalog count = %d (stage4=%d), want 32 (17)", len(RetiredCatalog), len(stage4Names))
	}

	// Synthetic skill folder with stage-3 and stage-4 scripts present: exactly the 7 stage-2 scripts are active.
	preStage3 := makeMinimalSkill(t, append(append([]string{}, stage3Names...), stage4Names...)...)
	active7 := ActiveRemovedScripts(preStage3)
	if len(active7) != 7 {
		t.Fatalf("stage-2 active count = %d, want 7 (%v)", len(active7), active7)
	}
	map7 := map[string]string{}
	for _, r := range active7 {
		map7[r.Name()] = r.Replacement
	}
	for _, name := range stage2Names {
		if map7[name] == "" {
			t.Fatalf("expected stage-2 script %q to be active with replacement", name)
		}
	}
	for _, name := range append(append([]string{}, stage3Names...), stage4Names...) {
		if _, found := map7[name]; found {
			t.Fatalf("present script %q should not be active when present in scripts/", name)
		}
	}

	// Synthetic skill folder with stage-4 scripts present and stage-2+3 absent: exactly 15 are active.
	preStage4 := makeMinimalSkill(t, stage4Names...)
	active15 := ActiveRemovedScripts(preStage4)
	if len(active15) != 15 {
		t.Fatalf("stage-2+3 active count = %d, want 15 (%v)", len(active15), active15)
	}

	// Synthetic skill folder lacking all 32 scripts: all 32 are active.
	postStage4 := makeMinimalSkill(t)
	active32 := ActiveRemovedScripts(postStage4)
	if len(active32) != 32 {
		t.Fatalf("stage-2+3+4 active count = %d, want 32 (%v)", len(active32), active32)
	}
	map32 := map[string]string{}
	for _, r := range active32 {
		map32[r.Name()] = r.Replacement
	}
	for _, r := range RetiredCatalog {
		if map32[r.Name()] == "" {
			t.Fatalf("expected retired script %q to be active with non-empty replacement", r.Name())
		}
	}
}

func TestSetup_R4_AC1_Stage4RetiredCatalog(t *testing.T) {
	if len(RetiredCatalog) != 32 {
		t.Fatalf("RetiredCatalog length = %d, want 32", len(RetiredCatalog))
	}
	var stage3And4 []string
	var stage4Only []string
	for i, r := range RetiredCatalog {
		if i >= 7 {
			stage3And4 = append(stage3And4, r.Name())
		}
		if i >= 15 {
			stage4Only = append(stage4Only, r.Name())
		}
	}
	if len(stage4Only) != 17 {
		t.Fatalf("stage-4 entry count = %d, want 17", len(stage4Only))
	}

	// 7 stage-2 active when stage-3 + stage-4 present.
	if got := len(ActiveRemovedScripts(makeMinimalSkill(t, stage3And4...))); got != 7 {
		t.Fatalf("active with stage-3+4 present = %d, want 7", got)
	}
	// 15 stage-2+3 active when stage-4 present.
	if got := len(ActiveRemovedScripts(makeMinimalSkill(t, stage4Only...))); got != 15 {
		t.Fatalf("active with stage-4 present = %d, want 15", got)
	}
	// All 32 active when scripts/ has none of them.
	skillEmpty := makeMinimalSkill(t)
	activeAll := ActiveRemovedScripts(skillEmpty)
	if len(activeAll) != 32 {
		t.Fatalf("active with empty scripts/ = %d, want 32", len(activeAll))
	}

	// Verify stage-4 replacements and R4.AC2 refusal on stage-4 scripts.
	byStem := map[string]RetiredScript{}
	for _, r := range activeAll {
		byStem[r.Stem] = r
	}
	if byStem["telemetry"].Replacement != "bin/factory telemetry" {
		t.Fatalf("telemetry replacement = %q", byStem["telemetry"].Replacement)
	}
	if byStem["session-costs"].Replacement != "bin/factory costs" {
		t.Fatalf("session-costs replacement = %q", byStem["session-costs"].Replacement)
	}
	if byStem["telemetry_core"].Replacement != "removed (telemetry runs inside bin/factory telemetry)" {
		t.Fatalf("telemetry_core replacement = %q", byStem["telemetry_core"].Replacement)
	}

	prod := t.TempDir()
	if err := os.MkdirAll(filepath.Join(prod, "factory", "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	doc := strings.Join([]string{
		"run " + "bin/" + byStem["telemetry"].Name(),
		"costs via " + "bin/" + byStem["session-costs"].Name(),
		"mod " + "scripts/" + byStem["telemetry_core"].Name(),
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(prod, "factory", "docs", "notes.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	hits, err := ScanRemovedScripts(prod, skillEmpty)
	if err != nil {
		t.Fatalf("ScanRemovedScripts: %v", err)
	}
	if len(hits) != 3 {
		t.Fatalf("stage-4 ScanRemovedScripts hits = %d, want 3: %+v", len(hits), hits)
	}
	// R4.AC3: when telemetry script is present in scripts/, ScanRemovedScripts skips it.
	skillWithTel := makeMinimalSkill(t, byStem["telemetry"].Name())
	hitsFiltered, err := ScanRemovedScripts(prod, skillWithTel)
	if err != nil {
		t.Fatalf("ScanRemovedScripts filtered: %v", err)
	}
	if len(hitsFiltered) != 2 {
		t.Fatalf("filtered hits = %d, want 2: %+v", len(hitsFiltered), hitsFiltered)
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
