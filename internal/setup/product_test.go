package setup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetup_R5_AC1_RefuseExistingProduct(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	customPlan := []byte("# Custom product plan preserved\n")
	if err := os.WriteFile(filepath.Join(prod, "factory", "PLAN.md"), customPlan, 0o644); err != nil {
		t.Fatal(err)
	}
	err := Run(Options{Mode: ModeNewProduct, Product: prod, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), prod) {
		t.Fatalf("expected refusal naming %q, got %v", prod, err)
	}
	if got, _ := os.ReadFile(filepath.Join(prod, "factory", "PLAN.md")); !bytes.Equal(got, customPlan) {
		t.Fatal("existing factory/PLAN.md was modified")
	}

	// Also refuse an existing symlink or regular file at <product>.
	symTarget := t.TempDir()
	symProd := filepath.Join(t.TempDir(), "prod-link")
	if err := os.Symlink(symTarget, symProd); err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Mode: ModeNewProduct, Product: symProd, Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal for symlink at <product>")
	}
	regFile := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(regFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Mode: ModeNewProduct, Product: regFile, Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal for non-directory at <product>")
	}
}

func TestSetup_R5_AC2_NewProductFreshScaffoldAndPreservation(t *testing.T) {
	skill := makeTestSkill(t)
	exe := fakeExe(t, "bin")

	// 1. Fresh directory.
	prod1 := filepath.Join(t.TempDir(), "fresh-prod")
	var out bytes.Buffer
	if err := Run(Options{Mode: ModeNewProduct, Product: prod1, Skill: skill, Executable: exe, Stdout: &out}); err != nil {
		t.Fatalf("Run --new-product fresh: %v", err)
	}
	for _, d := range []string{"factory", ".skeleton", "rounds"} {
		info, err := os.Stat(filepath.Join(prod1, d))
		if err != nil || !info.IsDir() {
			t.Fatalf("missing dir %s", d)
		}
	}
	for _, rel := range []string{"PLAN.md", "team.tsv"} {
		want, _ := os.ReadFile(filepath.Join(skill, "assets", "factory", rel))
		gotF, _ := os.ReadFile(filepath.Join(prod1, "factory", rel))
		gotS, _ := os.ReadFile(filepath.Join(prod1, ".skeleton", rel))
		if !bytes.Equal(gotF, want) || !bytes.Equal(gotS, want) {
			t.Fatalf("%s mismatch in factory/ or .skeleton/", rel)
		}
	}
	seenRaw, err := os.ReadFile(filepath.Join(prod1, ".skeleton", ".seen"))
	if err != nil {
		t.Fatalf("missing .skeleton/.seen: %v", err)
	}
	seenLines := strings.Split(strings.TrimSpace(string(seenRaw)), "\n")
	if len(seenLines) != 2 {
		t.Fatalf("expected 2 seen records, got %d:\n%s", len(seenLines), string(seenRaw))
	}
	for _, page := range []string{"README.md", "LESSONS.md"} {
		if _, err := os.Stat(filepath.Join(prod1, page)); err != nil {
			t.Fatalf("missing %s: %v", page, err)
		}
	}
	gi, _ := os.ReadFile(filepath.Join(prod1, ".gitignore"))
	if !strings.Contains(string(gi), "local.env\n") || !strings.Contains(string(gi), ".open-rounds\n") {
		t.Fatalf(".gitignore = %q", string(gi))
	}
	ga, _ := os.ReadFile(filepath.Join(prod1, ".gitattributes"))
	if !strings.Contains(string(ga), ".skeleton/.seen merge=union\n") {
		t.Fatalf(".gitattributes = %q", string(ga))
	}
	if !strings.Contains(out.String(), "factory init <work-folder> --product "+prod1) {
		t.Fatalf("unexpected stdout:\n%s", out.String())
	}

	// 2. Existing directory with pre-existing README.md and .gitignore lacking trailing newline.
	prod2 := t.TempDir()
	existingReadme := "# My Product README\n"
	existingGI := "*.tmp" // no trailing newline
	if err := os.WriteFile(filepath.Join(prod2, "README.md"), []byte(existingReadme), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod2, ".gitignore"), []byte(existingGI), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Mode: ModeNewProduct, Product: prod2, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("Run --new-product existing dir: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(prod2, "README.md")); string(got) != existingReadme {
		t.Fatalf("README.md was overwritten: %q", string(got))
	}
	gotGI, _ := os.ReadFile(filepath.Join(prod2, ".gitignore"))
	wantGI := "*.tmp\nlocal.env\n.open-rounds\n"
	if string(gotGI) != wantGI {
		t.Fatalf(".gitignore = %q, want %q", string(gotGI), wantGI)
	}
}

func TestSetup_R6_AC1_UpdateProductGitPreconditions(t *testing.T) {
	skill := makeTestSkill(t)
	exe := fakeExe(t, "bin")

	// Missing factory/.
	if err := Run(Options{Mode: ModeUpdateProduct, Product: t.TempDir(), Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal on missing factory/")
	}

	// Symlink in factory/.
	symProd := makeProductFromSkill(t, skill)
	runGitTest(t, symProd, "init", "-q")
	runGitTest(t, symProd, "config", "commit.gpgsign", "false")
	runGitTest(t, symProd, "add", ".")
	runGitTest(t, symProd, "commit", "-q", "-m", "init")
	if err := os.Symlink(filepath.Join(symProd, "README.md"), filepath.Join(symProd, "factory", "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Mode: ModeUpdateProduct, Product: symProd, Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal on symlink in factory/")
	}

	// Non-git product.
	nonGit := makeProductFromSkill(t, skill)
	origPlan, _ := os.ReadFile(filepath.Join(nonGit, "factory", "PLAN.md"))
	if err := Run(Options{Mode: ModeUpdateProduct, Product: nonGit, Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal on non-git product")
	}
	if got, _ := os.ReadFile(filepath.Join(nonGit, "factory", "PLAN.md")); !bytes.Equal(got, origPlan) {
		t.Fatal("non-git product modified on refusal")
	}

	// Dirty factory/ and dirty .skeleton/.
	dirtyProd := makeProductFromSkill(t, skill)
	runGitTest(t, dirtyProd, "init", "-q")
	runGitTest(t, dirtyProd, "config", "commit.gpgsign", "false")
	runGitTest(t, dirtyProd, "add", ".")
	runGitTest(t, dirtyProd, "commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(dirtyProd, "factory", "PLAN.md"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Mode: ModeUpdateProduct, Product: dirtyProd, Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal on dirty factory/")
	}
	runGitTest(t, dirtyProd, "checkout", "--", "factory/PLAN.md")
	if err := os.WriteFile(filepath.Join(dirtyProd, ".skeleton", "PLAN.md"), []byte("dirty-skel\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(Options{Mode: ModeUpdateProduct, Product: dirtyProd, Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal on dirty .skeleton/")
	}

	// Missing git in PATH.
	cleanProd := makeProductFromSkill(t, skill)
	runGitTest(t, cleanProd, "init", "-q")
	runGitTest(t, cleanProd, "config", "commit.gpgsign", "false")
	runGitTest(t, cleanProd, "add", ".")
	runGitTest(t, cleanProd, "commit", "-q", "-m", "init")
	t.Setenv("PATH", t.TempDir())
	if err := Run(Options{Mode: ModeUpdateProduct, Product: cleanProd, Skill: skill, Executable: exe}); err == nil || !strings.Contains(err.Error(), "no git") {
		t.Fatalf("expected no-git refusal, got %v", err)
	}
}

func TestSetup_R6_AC2_UpdateProductClassifications(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	// Add a product-own file (must be skipped), a later-added template file (seen for first time),
	// and a template-backed file with conflict markers (STILL IN CONFLICT).
	if err := os.MkdirAll(filepath.Join(prod, "factory", "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, "factory", "docs", "own.md"), []byte("own\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(prod, "factory", "roles"), 0o755); err != nil {
		t.Fatal(err)
	}
	customSpec := []byte("Custom spec role\n")
	if err := os.WriteFile(filepath.Join(prod, "factory", "roles", "spec.md"), customSpec, 0o644); err != nil {
		t.Fatal(err)
	}
	// Make PLAN.md have an older skill situation: advance .skeleton/PLAN.md to v2, keep v1 in .seen, skill stays at v1.
	v2Plan := []byte("# {{NAME}}\nNewer v2\n")
	if err := os.WriteFile(filepath.Join(prod, ".skeleton", "PLAN.md"), v2Plan, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := noteSeenBytes(prod, "PLAN.md", v2Plan); err != nil {
		t.Fatal(err)
	}
	// Put conflict markers in team.tsv (template-backed).
	if err := os.WriteFile(filepath.Join(prod, "factory", "team.tsv"), []byte("<<<<<<< a\n=======\n>>>>>>> b\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	runGitTest(t, prod, "init", "-q")
	runGitTest(t, prod, "config", "commit.gpgsign", "false")
	runGitTest(t, prod, "add", ".")
	runGitTest(t, prod, "commit", "-q", "-m", "setup")

	var out bytes.Buffer
	err := Run(Options{Mode: ModeUpdateProduct, Product: prod, Skill: skill, Executable: exe, Stdout: &out})
	if !errors.Is(err, ErrUpdateIssues) {
		t.Fatalf("expected ErrUpdateIssues, got %v", err)
	}
	summary := out.String()
	for _, want := range []string{
		"seen for the first time, taken as made from the template of now: factory/roles/spec.md",
		"STILL IN CONFLICT: factory/team.tsv",
		"OLDER SKILL for: factory/PLAN.md",
	} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary missing %q:\n%s", want, summary)
		}
	}
	// First-seen template file recorded in .skeleton without modifying factory/roles/spec.md.
	if got, _ := os.ReadFile(filepath.Join(prod, "factory", "roles", "spec.md")); !bytes.Equal(got, customSpec) {
		t.Fatal("factory/roles/spec.md was altered on first-seen recording")
	}
	wantSpecTpl, _ := os.ReadFile(filepath.Join(skill, "assets", "factory", "roles", "spec.md"))
	if got, _ := os.ReadFile(filepath.Join(prod, ".skeleton", "roles", "spec.md")); !bytes.Equal(got, wantSpecTpl) {
		t.Fatal(".skeleton/roles/spec.md does not match skill template")
	}

	// Verify clean older-only product leaves git worktree clean!
	prodOlder := makeProductFromSkill(t, skill)
	if err := os.WriteFile(filepath.Join(prodOlder, ".skeleton", "PLAN.md"), v2Plan, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := noteSeenBytes(prodOlder, "PLAN.md", v2Plan); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, prodOlder, "init", "-q")
	runGitTest(t, prodOlder, "config", "commit.gpgsign", "false")
	runGitTest(t, prodOlder, "add", ".")
	runGitTest(t, prodOlder, "commit", "-q", "-m", "init older")

	out.Reset()
	err = Run(Options{Mode: ModeUpdateProduct, Product: prodOlder, Skill: skill, Executable: exe, Stdout: &out})
	if !errors.Is(err, ErrUpdateIssues) {
		t.Fatalf("older-only expected ErrUpdateIssues, got %v", err)
	}
	if !strings.Contains(out.String(), "OLDER SKILL for: factory/PLAN.md") || !strings.Contains(out.String(), "up to date with the skill: 1 file(s)") {
		t.Fatalf("unexpected older-only summary:\n%s", out.String())
	}
	if st := runGitTest(t, prodOlder, "status", "--porcelain"); st != "" {
		t.Fatalf("older-only update dirtied git worktree:\n%s", st)
	}
}

func TestSetup_R6_AC3_UpdateProductCleanMerge(t *testing.T) {
	skill := makeTestSkill(t)
	basePlan := "line 1\nline 2\nline 3\nline 4\n"
	if err := os.WriteFile(filepath.Join(skill, "assets", "factory", "PLAN.md"), []byte(basePlan), 0o644); err != nil {
		t.Fatal(err)
	}
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	// Product edits line 1.
	if err := os.WriteFile(filepath.Join(prod, "factory", "PLAN.md"), []byte("product line 1\nline 2\nline 3\nline 4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, prod, "init", "-q")
	runGitTest(t, prod, "config", "commit.gpgsign", "false")
	runGitTest(t, prod, "add", ".")
	runGitTest(t, prod, "commit", "-q", "-m", "init")

	// Skill edits line 4.
	skillV2 := "line 1\nline 2\nline 3\nskill line 4\n"
	if err := os.WriteFile(filepath.Join(skill, "assets", "factory", "PLAN.md"), []byte(skillV2), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := Run(Options{Mode: ModeUpdateProduct, Product: prod, Skill: skill, Executable: exe, Stdout: &out}); err != nil {
		t.Fatalf("clean update failed: %v", err)
	}
	if !strings.Contains(out.String(), "the skill's changes are in: factory/PLAN.md") {
		t.Fatalf("unexpected clean merge output:\n%s", out.String())
	}
	gotPlan, _ := os.ReadFile(filepath.Join(prod, "factory", "PLAN.md"))
	wantPlan := "product line 1\nline 2\nline 3\nskill line 4\n"
	if string(gotPlan) != wantPlan {
		t.Fatalf("merged PLAN.md = %q, want %q", string(gotPlan), wantPlan)
	}
	gotSkel, _ := os.ReadFile(filepath.Join(prod, ".skeleton", "PLAN.md"))
	if string(gotSkel) != skillV2 {
		t.Fatalf(".skeleton/PLAN.md not updated")
	}
	if !isSeenBytes(prod, "PLAN.md", []byte(skillV2)) {
		t.Fatal(".skeleton/.seen missing new hash")
	}

	// Commit and re-run -> reports up to date: 2 file(s).
	runGitTest(t, prod, "add", ".")
	runGitTest(t, prod, "commit", "-q", "-m", "updated")
	out.Reset()
	if err := Run(Options{Mode: ModeUpdateProduct, Product: prod, Skill: skill, Executable: exe, Stdout: &out}); err != nil {
		t.Fatalf("repeat update failed: %v", err)
	}
	if !strings.Contains(out.String(), "up to date with the skill: 2 file(s)") {
		t.Fatalf("repeat update output:\n%s", out.String())
	}
}

func TestSetup_R6_AC4_UpdateProductConflictLifecycle(t *testing.T) {
	skill := makeTestSkill(t)
	basePlan := "line 1\nshared line\nline 3\n"
	if err := os.WriteFile(filepath.Join(skill, "assets", "factory", "PLAN.md"), []byte(basePlan), 0o644); err != nil {
		t.Fatal(err)
	}
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	if err := os.WriteFile(filepath.Join(prod, "factory", "PLAN.md"), []byte("line 1\nproduct version\nline 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, prod, "init", "-q")
	runGitTest(t, prod, "config", "commit.gpgsign", "false")
	runGitTest(t, prod, "add", ".")
	runGitTest(t, prod, "commit", "-q", "-m", "init")

	skillV2 := "line 1\nskill version\nline 3\n"
	if err := os.WriteFile(filepath.Join(skill, "assets", "factory", "PLAN.md"), []byte(skillV2), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	err := Run(Options{Mode: ModeUpdateProduct, Product: prod, Skill: skill, Executable: exe, Stdout: &out})
	if !errors.Is(err, ErrUpdateIssues) {
		t.Fatalf("conflict update expected ErrUpdateIssues, got %v", err)
	}
	if !strings.Contains(out.String(), "CONFLICT in: factory/PLAN.md") {
		t.Fatalf("missing CONFLICT in stdout:\n%s", out.String())
	}
	gotPlan, _ := os.ReadFile(filepath.Join(prod, "factory", "PLAN.md"))
	if !strings.Contains(string(gotPlan), "<<<<<<< this product\n") || !strings.Contains(string(gotPlan), ">>>>>>> the skill, now\n") {
		t.Fatalf("missing conflict markers in PLAN.md:\n%s", string(gotPlan))
	}
	if gotSkel, _ := os.ReadFile(filepath.Join(prod, ".skeleton", "PLAN.md")); string(gotSkel) != skillV2 {
		t.Fatal(".skeleton/PLAN.md not updated on conflict")
	}

	// Resolve conflict, commit, and re-run -> exits 0.
	if err := os.WriteFile(filepath.Join(prod, "factory", "PLAN.md"), []byte("line 1\nresolved version\nline 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, prod, "add", ".")
	runGitTest(t, prod, "commit", "-q", "-m", "resolve")
	out.Reset()
	if err := Run(Options{Mode: ModeUpdateProduct, Product: prod, Skill: skill, Executable: exe, Stdout: &out}); err != nil {
		t.Fatalf("post-resolve update failed: %v", err)
	}
	if !strings.Contains(out.String(), "up to date with the skill: 2 file(s)") {
		t.Fatalf("post-resolve output:\n%s", out.String())
	}
}

func TestSetup_R6_AC5_FatalMergeFileFailure(t *testing.T) {
	skill := makeTestSkill(t)
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	runGitTest(t, prod, "init", "-q")
	runGitTest(t, prod, "config", "commit.gpgsign", "false")
	runGitTest(t, prod, "add", ".")
	runGitTest(t, prod, "commit", "-q", "-m", "init")

	// Change skill template so merge is attempted.
	if err := os.WriteFile(filepath.Join(skill, "assets", "factory", "PLAN.md"), []byte("# changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := Run(Options{
		Mode:       ModeUpdateProduct,
		Product:    prod,
		Skill:      skill,
		Executable: exe,
		MergeFile: func(_, _, _, _, _, _ string) (int, error) {
			return 128, errors.New("simulated fatal merge-file")
		},
	})
	if err == nil || errors.Is(err, ErrUpdateIssues) || !strings.Contains(err.Error(), "factory/PLAN.md") {
		t.Fatalf("expected fatal error naming factory/PLAN.md, got %v", err)
	}
}

func makeSampleRound(t *testing.T, skill, name, prefix string) string {
	t.Helper()
	r := filepath.Join(t.TempDir(), name)
	if err := Run(Options{
		Mode:       ModeRound,
		Dir:        r,
		Name:       name,
		Prefix:     prefix,
		Skill:      skill,
		Executable: fakeExe(t, "factory-bin"),
	}); err != nil {
		t.Fatalf("makeSampleRound: %v", err)
	}
	return r
}

func TestSetup_R5_AC3_NewProductFromValidationAndInsideRefusal(t *testing.T) {
	skill := repoRoot(t)
	exe := fakeExe(t, "bin")

	// Missing --from directory.
	missingFrom := filepath.Join(t.TempDir(), "does-not-exist")
	prod1 := filepath.Join(t.TempDir(), "p1")
	err := Run(Options{Mode: ModeNewProduct, Product: prod1, From: missingFrom, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), missingFrom) {
		t.Fatalf("missing --from err = %v", err)
	}
	if _, statErr := os.Lstat(prod1); !os.IsNotExist(statErr) {
		t.Fatal("prod1 should not exist")
	}

	// Product inside --from.
	fromDir := makeSampleRound(t, skill, "r-src", "r1")
	insideProd := filepath.Join(fromDir, "prod")
	err = Run(Options{Mode: ModeNewProduct, Product: insideProd, From: fromDir, Skill: skill, Executable: exe})
	if err == nil || !strings.Contains(err.Error(), "inside") {
		t.Fatalf("inside --from err = %v", err)
	}
	if _, statErr := os.Lstat(insideProd); !os.IsNotExist(statErr) {
		t.Fatal("insideProd should not exist")
	}
}

func TestSetup_R5_AC4_NewProductFromWithTakeAndSymlinkedParent(t *testing.T) {
	skill := repoRoot(t)
	exe := fakeExe(t, "bin")
	fromDir := makeSampleRound(t, skill, "r-adopt", "r1")

	if err := os.MkdirAll(filepath.Join(fromDir, "tmp", "realtest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fromDir, "tmp", "realtest", "machines.json"), []byte(`{"dir":"`+fromDir+`"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Non-existent product behind a symlinked parent (finding 0.3 + 0.7).
	realParent := t.TempDir()
	symParent := filepath.Join(t.TempDir(), "sym-parent")
	if err := os.Symlink(realParent, symParent); err != nil {
		t.Fatal(err)
	}
	prod := filepath.Join(symParent, "new-product")

	var out bytes.Buffer
	err := Run(Options{
		Mode:       ModeNewProduct,
		Product:    prod,
		From:       fromDir,
		Take:       []string{"tmp/realtest/machines.json"},
		Skill:      skill,
		Executable: exe,
		Stdout:     &out,
	})
	if err != nil {
		t.Fatalf("--new-product --from --take failed: %v", err)
	}
	for _, d := range []string{"factory", ".skeleton", "rounds"} {
		info, statErr := os.Stat(filepath.Join(prod, d))
		if statErr != nil || !info.IsDir() {
			t.Fatalf("missing required product dir %s", d)
		}
	}
	for _, f := range []string{"README.md", "LESSONS.md", ".gitignore", ".gitattributes", ".skeleton/.seen", "factory/PLAN.md", "factory/team.tsv", "factory/tmp/realtest/machines.json"} {
		if _, statErr := os.Stat(filepath.Join(prod, filepath.FromSlash(f))); statErr != nil {
			t.Fatalf("missing %s: %v", f, statErr)
		}
	}
	takenBytes, _ := os.ReadFile(filepath.Join(prod, "factory", "tmp", "realtest", "machines.json"))
	if string(takenBytes) != "{\"dir\":\"{{FACTORY}}\"}\n" {
		t.Fatalf("taken machines.json = %q", string(takenBytes))
	}
	if !strings.Contains(out.String(), "made out of "+fromDir) || !strings.Contains(out.String(), "taken into factory/, as asked: tmp/realtest/machines.json") {
		t.Fatalf("unexpected stdout:\n%s", out.String())
	}
}

func TestSetup_R5_AC5_AdoptFailureCleansNewProduct(t *testing.T) {
	skill := repoRoot(t)
	exe := fakeExe(t, "bin")

	badFrom := t.TempDir() // missing PLAN.md and team.tsv
	newProd := filepath.Join(t.TempDir(), "should-not-exist")
	err := Run(Options{Mode: ModeNewProduct, Product: newProd, From: badFrom, Skill: skill, Executable: exe})
	if err == nil {
		t.Fatal("expected adoption failure on dir missing PLAN.md")
	}
	if _, statErr := os.Lstat(newProd); !os.IsNotExist(statErr) {
		t.Fatalf("newly created product %s was not cleaned up", newProd)
	}
}
