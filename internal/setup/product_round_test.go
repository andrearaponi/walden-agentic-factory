package setup

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

func runGitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func makeTestSkill(t *testing.T, scriptNames ...string) string {
	t.Helper()
	skill := t.TempDir()
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nmetadata:\n  version: \"0.6.0\"\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(skill, "assets", "factory")
	if err := os.MkdirAll(filepath.Join(tpl, "roles"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "PLAN.md"), []byte("# {{NAME}}\nFactory folder: `{{FACTORY}}`\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "team.tsv"), []byte("{{PREFIX}}orchestrator\torchestrator\n{{PREFIX}}spec\tspec\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "factory.env"), []byte("ROUND=\"{{NAME}}\"\nTAB_LABEL=\"{{NAME}}\"\nAGENT_PREFIX=\"{{PREFIX}}\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "roles", "spec.md"), []byte("Spec role for {{NAME}}\n"), 0o644); err != nil {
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
	if err := os.MkdirAll(filepath.Join(skill, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, s := range scriptNames {
		if err := os.WriteFile(filepath.Join(skill, "scripts", s), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return skill
}

func makeProductFromSkill(t *testing.T, skill string) string {
	t.Helper()
	prod := filepath.Join(t.TempDir(), "product")
	if err := os.MkdirAll(filepath.Join(prod, "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(prod, ".skeleton"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(prod, "rounds"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"PLAN.md", "team.tsv"} {
		data, err := os.ReadFile(filepath.Join(skill, "assets", "factory", rel))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(prod, "factory", rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(prod, ".skeleton", rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := noteBases(prod); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, ".gitignore"), []byte("local.env\n.open-rounds\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return prod
}

func TestSetup_R3_AC1_ProductOverlayAndCleanRepo(t *testing.T) {
	skill := makeTestSkill(t, "tool.sh")
	prod := makeProductFromSkill(t, skill)

	if err := os.WriteFile(filepath.Join(prod, "factory", "PLAN.md"), []byte("# Product Plan {{NAME}}\nFolder: {{FACTORY}}\nPrefix: {{PREFIX}}orch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(prod, "factory", "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(prod, "factory", "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(prod, "factory", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, "factory", "hooks", "custom.sh"), []byte("#!/bin/sh\necho {{FACTORY}}\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	binData := []byte{0x00, 0x01, '{', '{', 'N', 'A', 'M', 'E', '}', '}'}
	if err := os.WriteFile(filepath.Join(prod, "factory", "docs", "data.bin"), binData, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, "factory", "bin", "own.sh"), []byte("#!/bin/sh\necho own\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	runGitTest(t, prod, "init", "-q")
	runGitTest(t, prod, "config", "commit.gpgsign", "false")
	runGitTest(t, prod, "add", ".")
	runGitTest(t, prod, "commit", "-q", "-m", "init product")

	roundDir := filepath.Join(t.TempDir(), "r-prod")
	exe := fakeExe(t, "factory-bin")
	var out bytes.Buffer
	err := Run(Options{
		Mode:       ModeRound,
		Dir:        roundDir,
		Name:       "r-prod",
		Prefix:     "p2",
		Product:    prod,
		Skill:      skill,
		Executable: exe,
		Stdout:     &out,
	})
	if err != nil {
		t.Fatalf("Run --product: %v", err)
	}

	plan, _ := os.ReadFile(filepath.Join(roundDir, "PLAN.md"))
	wantPlan := "# Product Plan r-prod\nFolder: " + roundDir + "\nPrefix: p2-orch\n"
	if string(plan) != wantPlan {
		t.Fatalf("PLAN.md = %q, want %q", string(plan), wantPlan)
	}
	// Untouched skill template kept.
	spec, _ := os.ReadFile(filepath.Join(roundDir, "roles", "spec.md"))
	if string(spec) != "Spec role for r-prod\n" {
		t.Fatalf("roles/spec.md = %q", string(spec))
	}
	// Custom hook executable with placeholder substituted.
	hookBytes, _ := os.ReadFile(filepath.Join(roundDir, "hooks", "custom.sh"))
	if string(hookBytes) != "#!/bin/sh\necho "+roundDir+"\n" {
		t.Fatalf("hooks/custom.sh = %q", string(hookBytes))
	}
	if info, _ := os.Stat(filepath.Join(roundDir, "hooks", "custom.sh")); info.Mode()&0o111 == 0 {
		t.Fatal("hooks/custom.sh should be executable")
	}
	// Product binary verbatim.
	gotBin, _ := os.ReadFile(filepath.Join(roundDir, "docs", "data.bin"))
	if !bytes.Equal(gotBin, binData) {
		t.Fatal("docs/data.bin altered")
	}
	// Product own script and skill scripts both present in bin/.
	for _, b := range []string{"own.sh", "tool.sh", "factory"} {
		if info, statErr := os.Stat(filepath.Join(roundDir, "bin", b)); statErr != nil || info.Mode()&0o111 == 0 {
			t.Fatalf("bin/%s missing or not executable: %v", b, statErr)
		}
	}
	if !strings.Contains(out.String(), "2 of its files in place of the skill's, 3 of its own") {
		t.Fatalf("unexpected product counts in stdout:\n%s", out.String())
	}
	// Product git status remains clean (.open-rounds is gitignored).
	if st := runGitTest(t, prod, "status", "--porcelain"); st != "" {
		t.Fatalf("product repo became dirty:\n%s", st)
	}
	// Second run preserves edits.
	edited := []byte("# Keep me\n")
	if err := os.WriteFile(filepath.Join(roundDir, "PLAN.md"), edited, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Mode: ModeRound, Dir: roundDir, Name: "r-prod", Prefix: "p2", Product: prod, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("second Run --product: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(roundDir, "PLAN.md")); !bytes.Equal(got, edited) {
		t.Fatal("second run overwrote PLAN.md")
	}
}

func TestSetup_R3_AC2_ProductFactoryMissingOrSymlink(t *testing.T) {
	skill := makeTestSkill(t)
	exe := fakeExe(t, "bin")

	// Missing factory/.
	noFactory := t.TempDir()
	dst1 := filepath.Join(t.TempDir(), "r1")
	err := Run(Options{Mode: ModeRound, Dir: dst1, Product: noFactory, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), noFactory) {
		t.Fatalf("missing factory/: got err=%v", err)
	}
	if _, statErr := os.Lstat(dst1); !os.IsNotExist(statErr) {
		t.Fatalf("dst1 should not be created")
	}

	// Symlinked factory/.
	symProd := t.TempDir()
	realDir := t.TempDir()
	if err := os.Symlink(realDir, filepath.Join(symProd, "factory")); err != nil {
		t.Fatal(err)
	}
	dst2 := filepath.Join(t.TempDir(), "r2")
	err = Run(Options{Mode: ModeRound, Dir: dst2, Product: symProd, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), filepath.Join(symProd, "factory")) {
		t.Fatalf("symlink factory/: got err=%v", err)
	}
	if _, statErr := os.Lstat(dst2); !os.IsNotExist(statErr) {
		t.Fatalf("dst2 should not be created")
	}

	// Nested symlink in factory/docs/.
	nestedProd := makeProductFromSkill(t, skill)
	if err := os.MkdirAll(filepath.Join(nestedProd, "factory", "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(target, []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(nestedProd, "factory", "docs", "link.md")); err != nil {
		t.Fatal(err)
	}
	dst3 := filepath.Join(t.TempDir(), "r3")
	err = Run(Options{Mode: ModeRound, Dir: dst3, Product: nestedProd, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), filepath.Join(nestedProd, "factory")) {
		t.Fatalf("nested symlink: got err=%v", err)
	}
	if _, statErr := os.Lstat(dst3); !os.IsNotExist(statErr) {
		t.Fatalf("dst3 should not be created")
	}
}

func TestSetup_R3_AC3_ProductSkillScriptShadowing(t *testing.T) {
	skill := makeTestSkill(t, "tool.sh")
	exe := fakeExe(t, "bin")

	stage4Entry := RetiredCatalog[15] // dynamically joined stage-4 retired script
	cases := []struct {
		name string
		rel  string
	}{
		{"factory", "bin/factory"},
		{"current-script", "bin/tool.sh"},
		{"retired-script", "bin/status.py"},
		{"stage4-retired-script", "bin/" + stage4Entry.Name()},
		{"dir-shadow", "bin/tool.sh/inside"},
		{"mixed-case", "Bin/Tool.sh"},
		{"mixed-case-retired", "Bin/Status.py"},
	}

	for _, tc := range cases {
		for _, asItIs := range []bool{false, true} {
			prod := makeProductFromSkill(t, skill)
			full := filepath.Join(prod, "factory", filepath.FromSlash(tc.rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(t.TempDir(), "r-shadow")
			err := Run(Options{
				Mode:       ModeRound,
				Dir:        dst,
				Product:    prod,
				AsItIs:     asItIs,
				Skill:      skill,
				Executable: exe,
			})
			if err == nil || !strings.Contains(err.Error(), "factory/"+tc.rel) {
				t.Fatalf("%s (asItIs=%v): err=%v, want factory/%s", tc.name, asItIs, err, tc.rel)
			}
			if _, statErr := os.Lstat(dst); !os.IsNotExist(statErr) {
				t.Fatalf("%s (asItIs=%v): round dir should not be created", tc.name, asItIs)
			}
		}
	}
}

func TestSetup_R3_AC4_ConflictMarkerGuards(t *testing.T) {
	skill := makeTestSkill(t)
	exe := fakeExe(t, "bin")

	// Conflict markers (full block, lone =======, lone <<<<<<<, lone >>>>>>>) in template-backed PLAN.md refused even with --as-it-is.
	for _, marker := range []string{
		"<<<<<<< this product\nfoo\n=======\nbar\n>>>>>>> the skill, now\n",
		"normal\n=======\nmore\n",
		"normal\n<<<<<<< this product\nmore\n",
		"normal\n>>>>>>> the skill, now\nmore\n",
		"normal\n<<<<<<<\nmore\n",
		"normal\n>>>>>>>\nmore\n",
	} {
		for _, asItIs := range []bool{false, true} {
			prod := makeProductFromSkill(t, skill)
			if err := os.WriteFile(filepath.Join(prod, "factory", "PLAN.md"), []byte(marker), 0o644); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(t.TempDir(), "r-conflict")
			err := Run(Options{Mode: ModeRound, Dir: dst, Product: prod, AsItIs: asItIs, Skill: skill, Executable: exe})
			if err == nil || !strings.Contains(err.Error(), "factory/PLAN.md") {
				t.Fatalf("expected conflict refusal on PLAN.md for %q (asItIs=%v), got %v", marker, asItIs, err)
			}
			if _, statErr := os.Lstat(dst); !os.IsNotExist(statErr) {
				t.Fatalf("round dir should not be created")
			}
		}
	}

	// Non-marker lines without space after angle brackets (<<<<<<<nospace / >>>>>>>nospace) are allowed in template-backed PLAN.md.
	prodNonMarker := makeProductFromSkill(t, skill)
	if err := os.WriteFile(filepath.Join(prodNonMarker, "factory", "PLAN.md"), []byte("# {{NAME}}\n<<<<<<<nospace\n>>>>>>>nospace\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dstNonMarker := filepath.Join(t.TempDir(), "r-non-marker")
	if err := Run(Options{Mode: ModeRound, Dir: dstNonMarker, Product: prodNonMarker, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("non-marker lines without space should succeed: %v", err)
	}

	// Same conflict markers in product-own docs/merging.md succeed.
	prodOwn := makeProductFromSkill(t, skill)
	if err := os.MkdirAll(filepath.Join(prodOwn, "factory", "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prodOwn, "factory", "docs", "merging.md"), []byte("<<<<<<< a\n=======\n>>>>>>> b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "r-own-markers")
	if err := Run(Options{Mode: ModeRound, Dir: dst, Product: prodOwn, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("product-own conflict markers should succeed: %v", err)
	}
}

func TestSetup_R3_AC5_StaleAndOlderTemplateRefusal(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	// Stale: skill template changes since .skeleton/PLAN.md.
	v1Plan, _ := os.ReadFile(filepath.Join(skill, "assets", "factory", "PLAN.md"))
	v2Plan := []byte("# {{NAME}}\nFactory folder: `{{FACTORY}}`\nNew skill line.\n")
	if err := os.WriteFile(filepath.Join(skill, "assets", "factory", "PLAN.md"), v2Plan, 0o644); err != nil {
		t.Fatal(err)
	}
	dst1 := filepath.Join(t.TempDir(), "r-stale")
	err := Run(Options{Mode: ModeRound, Dir: dst1, Product: prod, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), "factory/PLAN.md") || !strings.Contains(err.Error(), "--update-product") || !strings.Contains(err.Error(), "--as-it-is") {
		t.Fatalf("stale refusal = %v", err)
	}
	if _, statErr := os.Lstat(dst1); !os.IsNotExist(statErr) {
		t.Fatal("dst1 should not be created on stale refusal")
	}

	// Older: advance .skeleton/PLAN.md to v2, keep v1 in .seen, revert skill to v1.
	if err := os.WriteFile(filepath.Join(prod, ".skeleton", "PLAN.md"), v2Plan, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := noteSeenBytes(prod, "PLAN.md", v2Plan); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "assets", "factory", "PLAN.md"), v1Plan, 0o644); err != nil {
		t.Fatal(err)
	}
	dst2 := filepath.Join(t.TempDir(), "r-older")
	err = Run(Options{Mode: ModeRound, Dir: dst2, Product: prod, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), "older") || !strings.Contains(err.Error(), "factory/PLAN.md") || !strings.Contains(err.Error(), "--as-it-is") {
		t.Fatalf("older refusal = %v", err)
	}
	if _, statErr := os.Lstat(dst2); !os.IsNotExist(statErr) {
		t.Fatal("dst2 should not be created on older refusal")
	}
}

func TestSetup_R3_AC6_AsItIsBypassesStaleAndOlder(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	prodPlan := []byte("# Product Custom {{NAME}}\n")
	if err := os.WriteFile(filepath.Join(prod, "factory", "PLAN.md"), prodPlan, 0o644); err != nil {
		t.Fatal(err)
	}
	v1Plan, _ := os.ReadFile(filepath.Join(skill, "assets", "factory", "PLAN.md"))
	v2Plan := []byte("# {{NAME}}\nNewer template\n")

	// Stale + --as-it-is.
	if err := os.WriteFile(filepath.Join(skill, "assets", "factory", "PLAN.md"), v2Plan, 0o644); err != nil {
		t.Fatal(err)
	}
	dstStale := filepath.Join(t.TempDir(), "r-as-stale")
	if err := Run(Options{Mode: ModeRound, Dir: dstStale, Name: "r1", Product: prod, AsItIs: true, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("stale --as-it-is: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dstStale, "PLAN.md")); string(got) != "# Product Custom r1\n" {
		t.Fatalf("stale --as-it-is PLAN.md = %q", string(got))
	}

	// Older + --as-it-is.
	if err := os.WriteFile(filepath.Join(prod, ".skeleton", "PLAN.md"), v2Plan, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := noteSeenBytes(prod, "PLAN.md", v2Plan); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "assets", "factory", "PLAN.md"), v1Plan, 0o644); err != nil {
		t.Fatal(err)
	}
	dstOlder := filepath.Join(t.TempDir(), "r-as-older")
	if err := Run(Options{Mode: ModeRound, Dir: dstOlder, Name: "r2", Product: prod, AsItIs: true, WithOpenRounds: true, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("older --as-it-is: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dstOlder, "PLAN.md")); string(got) != "# Product Custom r2\n" {
		t.Fatalf("older --as-it-is PLAN.md = %q", string(got))
	}
}

func TestSetup_R3_AC7_ClosedRoundRefusal(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	closedDir := filepath.Join(t.TempDir(), "r-closed")
	if err := os.MkdirAll(filepath.Join(closedDir, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(closedDir, "state", "closed"), []byte("closed: 2026-12-01 10:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Run(Options{Mode: ModeRound, Dir: closedDir, Product: prod, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), "2026-12-01 10:00") || !strings.Contains(err.Error(), "state/closed") {
		t.Fatalf("closed refusal = %v", err)
	}
	if _, statErr := os.Lstat(filepath.Join(closedDir, "PLAN.md")); !os.IsNotExist(statErr) {
		t.Fatal("closedDir should not be modified")
	}
}

func TestSetup_R3_AC8_OpenRoundsBlockingAndNotes(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	openDir := filepath.Join(t.TempDir(), "open-one")
	if err := os.MkdirAll(openDir, 0o755); err != nil {
		t.Fatal(err)
	}
	closedOther := filepath.Join(t.TempDir(), "closed-one")
	if err := os.MkdirAll(filepath.Join(closedOther, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(closedOther, "state", "closed"), []byte("closed: 2026-12-01 09:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	goneDir := filepath.Join(t.TempDir(), "moved-away")

	// Deleted + closed entries alone do not block, and deleted prints a stderr note.
	openFile := filepath.Join(prod, ".open-rounds")
	content1 := "\tblank\t2026-12-01 08:00\n" +
		goneDir + "\tgone-round\t2026-12-01 08:00\n" +
		closedOther + "\tclosed-round\t2026-12-01 09:00\n"
	if err := os.WriteFile(openFile, []byte(content1), 0o644); err != nil {
		t.Fatal(err)
	}
	dst1 := filepath.Join(t.TempDir(), "r-ok")
	var stderr bytes.Buffer
	if err := Run(Options{Mode: ModeRound, Dir: dst1, Product: prod, Skill: skill, Executable: exe, Stderr: &stderr}); err != nil {
		t.Fatalf("deleted+closed should not block: %v", err)
	}
	if !strings.Contains(stderr.String(), "gone-round") || !strings.Contains(stderr.String(), goneDir) {
		t.Fatalf("expected stderr note about missing folder, got:\n%s", stderr.String())
	}

	// Re-running on dst1 itself is allowed (same real path skipped).
	if err := Run(Options{Mode: ModeRound, Dir: dst1, Product: prod, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("re-run on self should not block: %v", err)
	}

	// Add another open round -> new round is refused without creating directory.
	if err := os.WriteFile(openFile, []byte(openDir+"\tactive-round\t2026-12-01 10:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst2 := filepath.Join(t.TempDir(), "r-blocked")
	err := Run(Options{Mode: ModeRound, Dir: dst2, Product: prod, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), "active-round") || !strings.Contains(err.Error(), "bin/factory close") || !strings.Contains(err.Error(), "--with-open-rounds") {
		t.Fatalf("open round refusal = %v", err)
	}
	if _, statErr := os.Lstat(dst2); !os.IsNotExist(statErr) {
		t.Fatal("dst2 should not be created when blocked by open round")
	}
}

func TestSetup_R3_AC9_WithOpenRoundsBypass(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	openDir := filepath.Join(t.TempDir(), "open-one")
	if err := os.MkdirAll(openDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, ".open-rounds"), []byte(openDir+"\tactive\t2026-12-01 10:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "r-second")
	if err := Run(Options{Mode: ModeRound, Dir: dst, Product: prod, WithOpenRounds: true, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("--with-open-rounds failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "PLAN.md")); err != nil {
		t.Fatalf("round folder not created: %v", err)
	}
}

func TestSetup_R3_AC10_RefuseRoundInsideProduct(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	inside := filepath.Join(prod, "work")
	if err := Run(Options{Mode: ModeRound, Dir: inside, Product: prod, Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal for round inside product")
	}
	if _, statErr := os.Lstat(inside); !os.IsNotExist(statErr) {
		t.Fatal("inside directory should not exist after refusal")
	}
	if err := Run(Options{Mode: ModeRound, Dir: prod, Product: prod, Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal for round equal to product")
	}
}

func TestSetup_R3_AC11_SlugAndRoundArchiveCollision(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	// Empty slug from "---".
	dst1 := filepath.Join(t.TempDir(), "r-bad-slug")
	err := Run(Options{Mode: ModeRound, Dir: dst1, Name: "---", Product: prod, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), "---") {
		t.Fatalf("bad slug refusal = %v", err)
	}
	if _, statErr := os.Lstat(dst1); !os.IsNotExist(statErr) {
		t.Fatal("dst1 should not be created")
	}

	// Colliding non-empty rounds/r1/.
	if err := os.MkdirAll(filepath.Join(prod, "rounds", "r1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, "rounds", "r1", ".round"), []byte("abc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst2 := filepath.Join(t.TempDir(), "r-collide")
	err = Run(Options{Mode: ModeRound, Dir: dst2, Name: "r1", Product: prod, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), "rounds/r1") || !strings.Contains(err.Error(), "--name") {
		t.Fatalf("collision refusal = %v", err)
	}
	if _, statErr := os.Lstat(dst2); !os.IsNotExist(statErr) {
		t.Fatal("dst2 should not be created")
	}

	// Repeat on existing round that already has state/origin succeeds even if rounds/r2/ exists.
	dst3 := filepath.Join(t.TempDir(), "r-repeat")
	if err := Run(Options{Mode: ModeRound, Dir: dst3, Name: "r2", Product: prod, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("initial r2: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(prod, "rounds", "r2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, "rounds", "r2", ".round"), []byte("xyz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Mode: ModeRound, Dir: dst3, Name: "r2", Product: prod, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("repeat with existing state/origin should succeed: %v", err)
	}
}

func TestSetup_R3_AC12_StateOriginFormatsAndSymlinkedParent(t *testing.T) {
	skill := makeTestSkill(t)
	exe := fakeExe(t, "bin")
	fixedNow := func() time.Time { return time.Date(2026, 12, 10, 14, 30, 0, 0, time.UTC) }
	zone := time.FixedZone("UTC+2", 2*3600)

	readOrigin := func(dir string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, "state", "origin"))
		if err != nil {
			t.Fatalf("read origin: %v", err)
		}
		return string(b)
	}

	// 1. Non-git product.
	nonGitProd := makeProductFromSkill(t, skill)
	r1 := filepath.Join(t.TempDir(), "r1")
	if err := Run(Options{Mode: ModeRound, Dir: r1, Product: nonGitProd, Skill: skill, Executable: exe, Now: fixedNow, Zone: zone}); err != nil {
		t.Fatal(err)
	}
	want1 := "skill: 0.6.0\nproduct: " + nonGitProd + "\nproduct-commit: not a repository\nmade: 2026-12-10 16:30\n"
	if got := readOrigin(r1); got != want1 {
		t.Fatalf("non-git origin =\n%q\nwant:\n%q", got, want1)
	}

	// 2. Empty git repo (no commit yet).
	emptyGitProd := makeProductFromSkill(t, skill)
	runGitTest(t, emptyGitProd, "init", "-q")
	r2 := filepath.Join(t.TempDir(), "r2")
	if err := Run(Options{Mode: ModeRound, Dir: r2, Product: emptyGitProd, Skill: skill, Executable: exe, Now: fixedNow, Zone: zone}); err != nil {
		t.Fatal(err)
	}
	if got := readOrigin(r2); !strings.Contains(got, "product-commit: no commit yet, with changes that are not committed\n") {
		t.Fatalf("empty git origin =\n%q", got)
	}

	// 3. Clean commit behind a symlinked parent directory (macOS TMPDIR case): NO false parent-repo suffix.
	realBase := t.TempDir()
	realProd := filepath.Join(realBase, "prod")
	if err := os.MkdirAll(filepath.Join(realProd, "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realProd, "factory", "PLAN.md"), []byte("# {{NAME}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realProd, ".gitignore"), []byte(".open-rounds\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, realProd, "init", "-q")
	runGitTest(t, realProd, "config", "commit.gpgsign", "false")
	runGitTest(t, realProd, "add", ".")
	runGitTest(t, realProd, "commit", "-q", "-m", "initial")
	shortHash := runGitTest(t, realProd, "rev-parse", "--short", "HEAD")

	symParent := filepath.Join(t.TempDir(), "link-parent")
	if err := os.Symlink(realBase, symParent); err != nil {
		t.Fatal(err)
	}
	symProd := filepath.Join(symParent, "prod")
	r3 := filepath.Join(t.TempDir(), "r3")
	if err := Run(Options{Mode: ModeRound, Dir: r3, Product: symProd, Skill: skill, Executable: exe, Now: fixedNow, Zone: zone}); err != nil {
		t.Fatal(err)
	}
	want3 := "skill: 0.6.0\nproduct: " + symProd + "\nproduct-commit: " + shortHash + "\nmade: 2026-12-10 16:30\n"
	if got := readOrigin(r3); got != want3 {
		t.Fatalf("symlinked clean repo origin =\n%q\nwant:\n%q", got, want3)
	}

	// 4. Dirty git repo appends uncommitted suffix; repeat on r3 does NOT overwrite origin.
	if err := os.WriteFile(filepath.Join(realProd, "factory", "extra.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r4 := filepath.Join(t.TempDir(), "r4")
	if err := Run(Options{Mode: ModeRound, Dir: r4, Product: realProd, WithOpenRounds: true, Skill: skill, Executable: exe, Now: fixedNow, Zone: zone}); err != nil {
		t.Fatal(err)
	}
	if got := readOrigin(r4); !strings.Contains(got, "product-commit: "+shortHash+", with changes that are not committed\n") {
		t.Fatalf("dirty git origin =\n%q", got)
	}
	// Repeat on r3 keeps original clean origin (not overwritten).
	laterNow := func() time.Time { return time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC) }
	if err := Run(Options{Mode: ModeRound, Dir: r3, Product: symProd, WithOpenRounds: true, Skill: skill, Executable: exe, Now: laterNow, Zone: zone}); err != nil {
		t.Fatal(err)
	}
	if got := readOrigin(r3); got != want3 {
		t.Fatalf("repeat overwrote state/origin:\n%q", got)
	}

	// 5. Product inside a subdirectory of a parent git repository includes parent-repo suffix.
	parentRepo := t.TempDir()
	subProd := filepath.Join(parentRepo, "sub", "prod")
	if err := os.MkdirAll(filepath.Join(subProd, "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subProd, "factory", "PLAN.md"), []byte("# {{NAME}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parentRepo, ".gitignore"), []byte(".open-rounds\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, parentRepo, "init", "-q")
	runGitTest(t, parentRepo, "config", "commit.gpgsign", "false")
	runGitTest(t, parentRepo, "add", ".")
	runGitTest(t, parentRepo, "commit", "-q", "-m", "parent")
	parentHash := runGitTest(t, parentRepo, "rev-parse", "--short", "HEAD")

	r5 := filepath.Join(t.TempDir(), "r5")
	if err := Run(Options{Mode: ModeRound, Dir: r5, Product: subProd, Skill: skill, Executable: exe, Now: fixedNow, Zone: zone}); err != nil {
		t.Fatal(err)
	}
	got5 := readOrigin(r5)
	if !strings.Contains(got5, "product-commit: "+parentHash+" of ") || !strings.Contains(got5, ", the repository that it is in\n") {
		t.Fatalf("parent-repo subdir origin =\n%q", got5)
	}

	// 6. Compatibility with internal/telemetry.BaseCommit.
	if got := telemetry.BaseCommit(r3); got != shortHash {
		t.Fatalf("telemetry.BaseCommit(r3) = %q, want %q", got, shortHash)
	}
}

// A release candidate keeps its suffix in state/origin. No other suffix is a version,
// and none is cut off to leave a stable one.
func TestSetup_R3_AC12_ReleaseCandidateVersionInStateOrigin(t *testing.T) {
	for declared, want := range map[string]string{
		"9.9.9":        "9.9.9",
		"9.9.9-rc.1":   "9.9.9-rc.1",
		"9.9.9-rc.12":  "9.9.9-rc.12",
		"9.9.9-beta":   "unknown",
		"9.9.9-rc.":    "unknown",
		"9.9.9-rc.1.2": "unknown",
	} {
		t.Run(declared, func(t *testing.T) {
			skill := makeTestSkill(t)
			front := "---\nmetadata:\n  version: \"" + declared + "\"\n---\n"
			if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte(front), 0o644); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), "r")
			if err := Run(Options{Mode: ModeRound, Dir: dir, Product: makeProductFromSkill(t, skill), Skill: skill, Executable: fakeExe(t, "bin")}); err != nil {
				t.Fatal(err)
			}
			origin, err := os.ReadFile(filepath.Join(dir, "state", "origin"))
			if err != nil {
				t.Fatal(err)
			}
			if first, _, _ := strings.Cut(string(origin), "\n"); first != "skill: "+want {
				t.Fatalf("state/origin of %s begins %q, want %q", declared, first, "skill: "+want)
			}
		})
	}
}

func TestSetup_R3_AC13_OpenRoundsRecord(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")
	fixedNow := func() time.Time { return time.Date(2026, 12, 10, 9, 5, 0, 0, time.UTC) }
	zone := time.FixedZone("UTC+1", 3600)

	r := filepath.Join(t.TempDir(), "round-rec")
	if err := Run(Options{Mode: ModeRound, Dir: r, Name: "wf-r7", Product: prod, Skill: skill, Executable: exe, Now: fixedNow, Zone: zone}); err != nil {
		t.Fatal(err)
	}
	realR, _ := filepath.EvalSymlinks(r)
	wantLine := realR + "\twf-r7\t2026-12-10 10:05\n"
	got1, err := os.ReadFile(filepath.Join(prod, ".open-rounds"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got1) != wantLine {
		t.Fatalf(".open-rounds = %q, want %q", string(got1), wantLine)
	}

	// Repeat run does not duplicate the entry.
	if err := Run(Options{Mode: ModeRound, Dir: r, Name: "wf-r7", Product: prod, Skill: skill, Executable: exe, Now: fixedNow, Zone: zone}); err != nil {
		t.Fatal(err)
	}
	got2, _ := os.ReadFile(filepath.Join(prod, ".open-rounds"))
	if string(got2) != wantLine {
		t.Fatalf(".open-rounds duplicated:\n%q", string(got2))
	}
}
