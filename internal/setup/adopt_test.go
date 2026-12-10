package setup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func treeManifest(t *testing.T, root string) string {
	t.Helper()
	var lines []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, _ := filepath.Rel(root, p)
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, _ := os.Readlink(p)
			lines = append(lines, fmt.Sprintf("L %s -> %s", filepath.ToSlash(rel), target))
			return nil
		}
		if info.IsDir() {
			lines = append(lines, fmt.Sprintf("D %s %o", filepath.ToSlash(rel), info.Mode().Perm()))
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		lines = append(lines, fmt.Sprintf("F %s %o %s", filepath.ToSlash(rel), info.Mode().Perm(), hex.EncodeToString(sum[:])))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func TestSetup_R7_AC1_MissingOrInvalidCoreFiles(t *testing.T) {
	skill := makeTestSkill(t)
	exe := fakeExe(t, "bin")

	// Missing PLAN.md.
	d1 := t.TempDir()
	_ = os.WriteFile(filepath.Join(d1, "team.tsv"), []byte("orch\torchestrator\n"), 0o644)
	p1 := filepath.Join(t.TempDir(), "p1")
	if err := Run(Options{Mode: ModeNewProduct, Product: p1, From: d1, Skill: skill, Executable: exe}); err == nil || !strings.Contains(err.Error(), "PLAN.md") {
		t.Fatalf("missing PLAN.md err = %v", err)
	}
	if _, err := os.Lstat(p1); !os.IsNotExist(err) {
		t.Fatal("p1 should not exist")
	}

	// Missing team.tsv.
	d2 := t.TempDir()
	_ = os.WriteFile(filepath.Join(d2, "PLAN.md"), []byte("# P\n"), 0o644)
	p2 := filepath.Join(t.TempDir(), "p2")
	if err := Run(Options{Mode: ModeNewProduct, Product: p2, From: d2, Skill: skill, Executable: exe}); err == nil || !strings.Contains(err.Error(), "team.tsv") {
		t.Fatalf("missing team.tsv err = %v", err)
	}

	// Binary PLAN.md.
	d3 := t.TempDir()
	_ = os.WriteFile(filepath.Join(d3, "PLAN.md"), []byte("bad\x00plan\n"), 0o644)
	_ = os.WriteFile(filepath.Join(d3, "team.tsv"), []byte("orch\torchestrator\n"), 0o644)
	p3 := filepath.Join(t.TempDir(), "p3")
	if err := Run(Options{Mode: ModeNewProduct, Product: p3, From: d3, Skill: skill, Executable: exe}); err == nil || !strings.Contains(err.Error(), "PLAN.md") {
		t.Fatalf("binary PLAN.md err = %v", err)
	}

	// Symlinked team.tsv.
	d4 := t.TempDir()
	_ = os.WriteFile(filepath.Join(d4, "PLAN.md"), []byte("# P\n"), 0o644)
	realTeam := filepath.Join(t.TempDir(), "team.tsv")
	_ = os.WriteFile(realTeam, []byte("orch\torchestrator\n"), 0o644)
	_ = os.Symlink(realTeam, filepath.Join(d4, "team.tsv"))
	p4 := filepath.Join(t.TempDir(), "p4")
	if err := Run(Options{Mode: ModeNewProduct, Product: p4, From: d4, Skill: skill, Executable: exe}); err == nil || !strings.Contains(err.Error(), "team.tsv") {
		t.Fatalf("symlink team.tsv err = %v", err)
	}
}

func TestSetup_R7_AC2_SourceRoundReadOnly(t *testing.T) {
	skill := repoRoot(t)
	exe := fakeExe(t, "bin")
	from := makeSampleRound(t, skill, "r-ro", "r1")
	_ = os.WriteFile(filepath.Join(from, "docs_note.txt"), []byte("hello\n"), 0o644)

	before := treeManifest(t, from)

	// Successful adoption.
	prod := filepath.Join(t.TempDir(), "prod-ok")
	if err := Run(Options{Mode: ModeNewProduct, Product: prod, From: from, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("adopt ok: %v", err)
	}
	if after := treeManifest(t, from); after != before {
		t.Fatalf("source round changed after successful adoption")
	}

	// Refused --take adoption.
	if err := Run(Options{Mode: ModeTake, Product: prod, From: from, Take: []string{"RETRO.md"}, Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal on RETRO.md")
	}
	if after := treeManifest(t, from); after != before {
		t.Fatalf("source round changed after refused adoption")
	}
}

func TestSetup_R7_AC3_RoundParamsPrefixInferenceAndFolderBoundaries(t *testing.T) {
	skill := makeTestSkill(t)
	exe := fakeExe(t, "bin")

	// Round WITHOUT factory.env, with moved Factory folder path and boundary edge cases.
	from := t.TempDir()
	oldFolder := "/opt/old-factory-r1"
	planText := strings.Join([]string{
		"# Old Round",
		"Factory folder: `" + oldFolder + "`",
		"Keep sibling " + oldFolder + "-designs and " + oldFolder + ".bak untouched.",
		"Sentence end " + oldFolder + ".",
		"Current dir " + from + ".",
		"Agent acme-orchestrator talks to acme-spec and acme-assistant.",
	}, "\n") + "\n"
	teamText := "acme-orchestrator\torchestrator\n#off acme-tester\ttester\n"
	if err := os.WriteFile(filepath.Join(from, "PLAN.md"), []byte(planText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(from, "team.tsv"), []byte(teamText), 0o644); err != nil {
		t.Fatal(err)
	}

	prod := filepath.Join(t.TempDir(), "prod-infer")
	var out bytes.Buffer
	if err := Run(Options{Mode: ModeNewProduct, Product: prod, From: from, Skill: skill, Executable: exe, Stdout: &out}); err != nil {
		t.Fatalf("adopt without factory.env: %v", err)
	}
	if !strings.Contains(out.String(), `the team says that it is "acme-"`) {
		t.Fatalf("expected inferred prefix notice, got:\n%s", out.String())
	}
	gotPlan, _ := os.ReadFile(filepath.Join(prod, "factory", "PLAN.md"))
	ps := string(gotPlan)
	for _, want := range []string{
		"Factory folder: `{{FACTORY}}`",
		"Keep sibling " + oldFolder + "-designs and " + oldFolder + ".bak untouched.",
		"Sentence end {{FACTORY}}.",
		"Current dir {{FACTORY}}.",
		"Agent {{PREFIX}}orchestrator talks to {{PREFIX}}spec and {{PREFIX}}assistant.",
	} {
		if !strings.Contains(ps, want) {
			t.Fatalf("adopted PLAN.md missing %q:\n%s", want, ps)
		}
	}
}

func TestSetup_R7_AC4_PlaceholderRestorationEncodingAndRoundTrip(t *testing.T) {
	skill := repoRoot(t)
	exe := fakeExe(t, "bin")
	fakeHome := filepath.Join(t.TempDir(), "fakehome")
	_ = os.MkdirAll(fakeHome, 0o755)

	from := makeSampleRound(t, skill, "r-four", "p4")

	// Customize PLAN.md title, ## Goal, ## Queue, plus extra section, $HOME, and round path.
	origPlanBytes, _ := os.ReadFile(filepath.Join(from, "PLAN.md"))
	origPlan := string(origPlanBytes)
	customPlan := strings.Replace(origPlan, "# r-four — factory plan", "# Custom Round Four Title", 1)
	if customPlan == origPlan {
		t.Fatalf("failed to replace PLAN.md title in fixture")
	}
	goalStart := strings.Index(customPlan, "## Goal\n")
	queueStart := strings.Index(customPlan, "## Queue\n")
	reposStart := strings.Index(customPlan, "## Repositories\n")
	if goalStart < 0 || queueStart < 0 || reposStart < 0 || !(goalStart < queueStart && queueStart < reposStart) {
		t.Fatalf("unexpected PLAN.md section layout in fixture")
	}
	customPlan = customPlan[:goalStart] +
		"## Goal\n\n- **Outcome:** round-four custom goal only\n\n" +
		"## Queue\n\n| 1 | Z9 | unique-queue-item |\n\n" +
		customPlan[reposStart:] +
		"\n## Custom Rules\nRead " + fakeHome + "/notes.txt and " + from + "/docs/ref.md with p4-orchestrator.\n"
	_ = os.WriteFile(filepath.Join(from, "PLAN.md"), []byte(customPlan), 0o644)

	// Customize factory.env with BRANCH_PREFIX and non-template ROUND/TAB_LABEL/AGENT_PREFIX lines.
	origEnvBytes, _ := os.ReadFile(filepath.Join(from, "factory.env"))
	customEnv := string(origEnvBytes)
	customEnv = strings.Replace(customEnv, `ROUND="r-four"`, `ROUND="r-four" # custom round comment`, 1)
	customEnv = strings.Replace(customEnv, `TAB_LABEL="r-four"`, `TAB_LABEL="custom-tab-label"`, 1)
	customEnv = strings.Replace(customEnv, `AGENT_PREFIX="p4-"`, `AGENT_PREFIX="p4-" # custom prefix comment`, 1)
	customEnv = strings.Replace(customEnv, `BRANCH_PREFIX=""`, `BRANCH_PREFIX="feat/"`, 1)
	_ = os.WriteFile(filepath.Join(from, "factory.env"), []byte(customEnv), 0o644)

	// Add executable custom hook with $HOME (counted, NOT rewritten to ~) and ISO-8859-1 bytes.
	_ = os.MkdirAll(filepath.Join(from, "hooks"), 0o755)
	hookBytes := append([]byte("#!/bin/sh\n# caf\xe9\necho "+fakeHome+"/bin "+from+"/wt\n"), nil...)
	_ = os.WriteFile(filepath.Join(from, "hooks", "my.pre.sh"), hookBytes, 0o755)

	// Add binary file in docs/.
	_ = os.MkdirAll(filepath.Join(from, "docs"), 0o755)
	binData := []byte{0x00, 0x02, 'p', '4', '-', 's', 'p', 'e', 'c', 0xff}
	_ = os.WriteFile(filepath.Join(from, "docs", "raw.bin"), binData, 0o644)

	prod := filepath.Join(t.TempDir(), "prod-r7ac4")
	var out bytes.Buffer
	if err := Run(Options{
		Mode:       ModeNewProduct,
		Product:    prod,
		From:       from,
		Skill:      skill,
		Executable: exe,
		Home:       fakeHome,
		Stdout:     &out,
	}); err != nil {
		t.Fatalf("adopt: %v", err)
	}

	gotPlanBytes, _ := os.ReadFile(filepath.Join(prod, "factory", "PLAN.md"))
	gotPlan := string(gotPlanBytes)
	if strings.Contains(gotPlan, from) || strings.Contains(gotPlan, fakeHome) {
		t.Fatalf("PLAN.md still contains round path or HOME:\n%s", gotPlan)
	}
	if !strings.Contains(gotPlan, "Read ~/notes.txt and {{FACTORY}}/docs/ref.md with {{PREFIX}}orchestrator.") {
		t.Fatalf("PLAN.md custom section not restored:\n%s", gotPlan)
	}
	if !strings.HasPrefix(gotPlan, "# {{NAME}} — factory plan\n") || strings.Contains(gotPlan, "Custom Round Four Title") {
		t.Fatalf("PLAN.md title not reset to template:\n%s", gotPlan)
	}
	if strings.Contains(gotPlan, "round-four custom goal only") || !strings.Contains(gotPlan, "- **Outcome:** <one sentence: what is true when the round is over>") {
		t.Fatalf("PLAN.md ## Goal not reset to template:\n%s", gotPlan)
	}
	if strings.Contains(gotPlan, "unique-queue-item") || !strings.Contains(gotPlan, "| 1 | <id> | `<feature-name>` |") {
		t.Fatalf("PLAN.md ## Queue not reset to template:\n%s", gotPlan)
	}

	gotEnvBytes, _ := os.ReadFile(filepath.Join(prod, "factory", "factory.env"))
	gotEnv := string(gotEnvBytes)
	for _, wantLine := range []string{
		"\nROUND=\"{{NAME}}\"\n",
		"\nTAB_LABEL=\"{{NAME}}\"\n",
		"\nAGENT_PREFIX=\"{{PREFIX}}\"\n",
		"\nBRANCH_PREFIX=\"feat/\"\n",
	} {
		if !strings.Contains(gotEnv, wantLine) {
			t.Fatalf("factory.env missing exact line %q:\n%s", wantLine, gotEnv)
		}
	}
	for _, forbidden := range []string{"custom round comment", "custom-tab-label", "custom prefix comment"} {
		if strings.Contains(gotEnv, forbidden) {
			t.Fatalf("factory.env still contains %q:\n%s", forbidden, gotEnv)
		}
	}

	gotHook, _ := os.ReadFile(filepath.Join(prod, "factory", "hooks", "my.pre.sh"))
	if !bytes.Contains(gotHook, []byte("caf\xe9")) || !bytes.Contains(gotHook, []byte(fakeHome+"/bin")) || !bytes.Contains(gotHook, []byte("{{FACTORY}}/wt")) {
		t.Fatalf("hooks/my.pre.sh unexpected bytes: %q", string(gotHook))
	}
	if info, _ := os.Stat(filepath.Join(prod, "factory", "hooks", "my.pre.sh")); info.Mode()&0o111 == 0 {
		t.Fatal("hooks/my.pre.sh lost execute bit")
	}

	gotBin, _ := os.ReadFile(filepath.Join(prod, "factory", "docs", "raw.bin"))
	if !bytes.Equal(gotBin, binData) {
		t.Fatal("docs/raw.bin altered during adoption")
	}

	// Unprefixed round: unchanged factory.env omitted; unprefixed team.tsv rows (including #off ) get {{PREFIX}}.
	unpref := makeSampleRound(t, skill, "r-plain", "")
	_ = os.WriteFile(filepath.Join(unpref, "team.tsv"), []byte("orchestrator\torchestrator\tpi\n#off tester\ttester\tpi\n"), 0o644)
	prodUnpref := filepath.Join(t.TempDir(), "prod-unpref")
	if err := Run(Options{Mode: ModeNewProduct, Product: prodUnpref, From: unpref, Skill: skill, Executable: exe, Home: fakeHome}); err != nil {
		t.Fatalf("adopt unprefixed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(prodUnpref, "factory", "factory.env")); !os.IsNotExist(err) {
		t.Fatal("unchanged factory.env should be omitted in --new mode")
	}
	gotTeam, _ := os.ReadFile(filepath.Join(prodUnpref, "factory", "team.tsv"))
	wantTeam := "{{PREFIX}}orchestrator\torchestrator\tpi\n#off {{PREFIX}}tester\ttester\tpi\n"
	if string(gotTeam) != wantTeam {
		t.Fatalf("unprefixed team.tsv = %q, want %q", string(gotTeam), wantTeam)
	}

	// Round-trip: start a new round from adopted product prod.
	nextRound := filepath.Join(t.TempDir(), "r-next")
	if err := Run(Options{Mode: ModeRound, Dir: nextRound, Name: "r-next", Prefix: "n9", Product: prod, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("round-trip init --product: %v", err)
	}
	rtEnv, _ := os.ReadFile(filepath.Join(nextRound, "factory.env"))
	if !strings.Contains(string(rtEnv), `BRANCH_PREFIX="feat/"`) || !strings.Contains(string(rtEnv), `ROUND="r-next"`) {
		t.Fatalf("round-trip factory.env:\n%s", string(rtEnv))
	}
}

func TestSetup_R7_AC5_OwnFilesDiscoverySymlinksAndRefusedOwn(t *testing.T) {
	skill := makeTestSkill(t, "telemetry.py")
	exe := fakeExe(t, "bin")
	from := makeSampleRound(t, skill, "r-own", "o1")

	// Valid own files in hooks, checks, docs, skills, roles, bin.
	for _, rel := range []string{
		"hooks/a.sh",
		"checks/b.status.sh",
		"docs/c.md",
		"skills/my/SKILL.md",
		"roles/custom.md",
		"bin/custom.sh",
	} {
		full := filepath.Join(from, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		_ = os.WriteFile(full, []byte("ok\n"), 0o644)
	}
	// Ignored: dotfiles, __pycache__, nested bin subdir, skill scripts & retired scripts.
	_ = os.WriteFile(filepath.Join(from, "docs", ".hidden"), []byte("x"), 0o644)
	_ = os.MkdirAll(filepath.Join(from, "docs", "__pycache__"), 0o755)
	_ = os.WriteFile(filepath.Join(from, "docs", "__pycache__", "a.pyc"), []byte("x"), 0o644)
	_ = os.MkdirAll(filepath.Join(from, "bin", "sub"), 0o755)
	_ = os.WriteFile(filepath.Join(from, "bin", "sub", "nested.sh"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(from, "bin", "status.py"), []byte("#!/bin/sh\n"), 0o755)

	// Symlinks: file link and nested dir link (top-level dir link tested below).
	outsideFile := filepath.Join(t.TempDir(), "ext.txt")
	_ = os.WriteFile(outsideFile, []byte("ext"), 0o644)
	_ = os.Symlink(outsideFile, filepath.Join(from, "docs", "filelink.md"))
	outsideDir := t.TempDir()
	_ = os.Symlink(outsideDir, filepath.Join(from, "docs", "dirlink"))

	// Refused own files: private key, > 2 MiB, unreadable (when non-root).
	_ = os.WriteFile(filepath.Join(from, "docs", "key.pem"), []byte("-----BEGIN RSA PRIVATE KEY-----\nabc\n"), 0o644)
	_ = os.WriteFile(filepath.Join(from, "docs", "huge.dat"), bytes.Repeat([]byte("a"), adoptLimit+10), 0o644)
	if os.Geteuid() != 0 {
		unreadable := filepath.Join(from, "docs", "secret000.txt")
		_ = os.WriteFile(unreadable, []byte("nope"), 0o000)
		t.Cleanup(func() { _ = os.Chmod(unreadable, 0o644) })
	}

	prod := filepath.Join(t.TempDir(), "prod-own")
	var out bytes.Buffer
	if err := Run(Options{Mode: ModeNewProduct, Product: prod, From: from, Skill: skill, Executable: exe, Stdout: &out}); err != nil {
		t.Fatalf("adopt own: %v", err)
	}
	for _, want := range []string{"hooks/a.sh", "checks/b.status.sh", "docs/c.md", "skills/my/SKILL.md", "roles/custom.md", "bin/custom.sh"} {
		if _, err := os.Stat(filepath.Join(prod, "factory", filepath.FromSlash(want))); err != nil {
			t.Fatalf("expected own file %s taken", want)
		}
	}
	for _, omit := range []string{"docs/.hidden", "docs/__pycache__/a.pyc", "bin/sub/nested.sh", "bin/factory", "bin/telemetry.py", "bin/status.py", "docs/key.pem", "docs/huge.dat"} {
		if _, err := os.Lstat(filepath.Join(prod, "factory", filepath.FromSlash(omit))); !os.IsNotExist(err) {
			t.Fatalf("file %s should not be taken", omit)
		}
	}
	rep := out.String()
	for _, want := range []string{
		"not read, because a link leads there:",
		"docs/filelink.md",
		"docs/dirlink/",
		"not taken:",
		"docs/key.pem",
		"docs/huge.dat",
	} {
		if !strings.Contains(rep, want) {
			t.Fatalf("report missing %q:\n%s", want, rep)
		}
	}
	if os.Geteuid() != 0 && !strings.Contains(rep, "docs/secret000.txt") {
		t.Fatalf("report missing unreadable docs/secret000.txt:\n%s", rep)
	}

	// Top-level symlinked own folder (checks -> external dir) is reported as checks/ and not copied.
	fromTopLink := makeSampleRound(t, skill, "r-toplink", "tl")
	extChecks := t.TempDir()
	_ = os.WriteFile(filepath.Join(extChecks, "leak.sh"), []byte("#!/bin/sh\necho leak\n"), 0o755)
	_ = os.Symlink(extChecks, filepath.Join(fromTopLink, "checks"))
	prodTopLink := filepath.Join(t.TempDir(), "prod-toplink")
	var outTop bytes.Buffer
	if err := Run(Options{Mode: ModeNewProduct, Product: prodTopLink, From: fromTopLink, Skill: skill, Executable: exe, Stdout: &outTop}); err != nil {
		t.Fatalf("adopt top-level dir link: %v", err)
	}
	if !strings.Contains(outTop.String(), "not read, because a link leads there: checks/") {
		t.Fatalf("expected checks/ in link report, got:\n%s", outTop.String())
	}
	if _, err := os.Lstat(filepath.Join(prodTopLink, "factory", "checks")); !os.IsNotExist(err) {
		t.Fatalf("top-level symlinked checks/ must not be copied into product")
	}

	// NFR3: symlinks at roles/spec.md, factory.env, and board/checklist.md are never followed.
	t.Run("NFR3_symlinks_never_followed", func(t *testing.T) {
		fromSym := makeSampleRound(t, skill, "r-nfr3", "es")
		extDir := t.TempDir()
		extSpec := filepath.Join(extDir, "ext-spec.md")
		_ = os.WriteFile(extSpec, []byte("EXTERNAL LINE 1\nEXTERNAL LINE 2\n"), 0o644)
		extEnv := filepath.Join(extDir, "ext.env")
		_ = os.WriteFile(extEnv, []byte("ROUND=\"LEAKED-ROUND\"\nAGENT_PREFIX=\"leaked-\"\n"), 0o644)
		extChecklist := filepath.Join(extDir, "ext-checklist.md")
		_ = os.WriteFile(extChecklist, []byte("secret checklist\n"), 0o644)

		_ = os.Remove(filepath.Join(fromSym, "roles", "spec.md"))
		_ = os.Symlink(extSpec, filepath.Join(fromSym, "roles", "spec.md"))
		_ = os.Remove(filepath.Join(fromSym, "factory.env"))
		_ = os.Symlink(extEnv, filepath.Join(fromSym, "factory.env"))
		_ = os.MkdirAll(filepath.Join(fromSym, "board"), 0o755)
		_ = os.Symlink(extChecklist, filepath.Join(fromSym, "board", "checklist.md"))

		origPlan, _ := os.ReadFile(filepath.Join(fromSym, "PLAN.md"))
		_ = os.WriteFile(filepath.Join(fromSym, "PLAN.md"), append(origPlan, []byte("\nSee board/checklist.md for checks.\n")...), 0o644)

		prodSym := filepath.Join(t.TempDir(), "prod-nfr3")
		var symOut bytes.Buffer
		if err := Run(Options{Mode: ModeNewProduct, Product: prodSym, From: fromSym, Skill: skill, Executable: exe, Stdout: &symOut}); err != nil {
			t.Fatalf("adopt with source symlinks: %v", err)
		}
		symRep := symOut.String()
		if !strings.Contains(symRep, "not read, because a link leads there:") || !strings.Contains(symRep, "roles/spec.md") {
			t.Fatalf("expected roles/spec.md in link report:\n%s", symRep)
		}
		if strings.Contains(symRep, "roles/spec.md (+") {
			t.Fatalf("differingTemplates followed symlinked roles/spec.md:\n%s", symRep)
		}
		if !strings.Contains(symRep, `the team says that it is "es-"`) {
			t.Fatalf("factory.env symlink was followed instead of inferring prefix from team.tsv:\n%s", symRep)
		}
		if strings.Contains(symRep, "LEAKED-ROUND") || strings.Contains(symRep, "leaked-") {
			t.Fatalf("report leaked contents from symlinked factory.env:\n%s", symRep)
		}
		if _, err := os.Lstat(filepath.Join(prodSym, "factory", "factory.env")); !os.IsNotExist(err) {
			t.Fatalf("symlinked factory.env must not be adopted")
		}
		if strings.Contains(symRep, "board/checklist.md") {
			t.Fatalf("namedByPlan followed symlinked board/checklist.md:\n%s", symRep)
		}
	})
}

func TestSetup_R7_AC6_TakeRefusalsAndAllOrNothing(t *testing.T) {
	skill := makeTestSkill(t, "telemetry.py")
	exe := fakeExe(t, "bin")
	from := makeSampleRound(t, skill, "r-refuse", "rf")
	prod := makeProductFromSkill(t, skill)

	// Prepare files in from.
	_ = os.WriteFile(filepath.Join(from, "RETRO.md"), []byte("retro\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(from, "board"), 0o755)
	_ = os.WriteFile(filepath.Join(from, "board", "STATUS.md"), []byte("st\n"), 0o644)
	_ = os.WriteFile(filepath.Join(from, "state", "panes.tsv"), []byte("p\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(from, "wt", "r"), 0o755)
	_ = os.WriteFile(filepath.Join(from, "wt", "r", "a.txt"), []byte("w\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(from, "bin", "telemetry.py"), 0o755)
	_ = os.WriteFile(filepath.Join(from, "docs_valid.md"), []byte("valid\n"), 0o644)
	// 300 KB private key file.
	key300 := append(bytes.Repeat([]byte("x"), 300*1024), []byte("\n-----BEGIN PRIVATE KEY-----\n")...)
	_ = os.WriteFile(filepath.Join(from, "key300.txt"), key300, 0o644)
	// > 2 MiB file.
	_ = os.WriteFile(filepath.Join(from, "big.bin"), bytes.Repeat([]byte("z"), adoptLimit+1), 0o644)
	// Symlink in source (direct file and intermediate symlinked directory).
	ext := filepath.Join(t.TempDir(), "ext.md")
	_ = os.WriteFile(ext, []byte("ext"), 0o644)
	_ = os.Symlink(ext, filepath.Join(from, "link.md"))
	extSharedDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(extSharedDir, "note.md"), []byte("external note\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(from, "docs"), 0o755)
	_ = os.Symlink(extSharedDir, filepath.Join(from, "docs", "shared"))
	// Subpath shadow bin/status.py/inside.
	_ = os.MkdirAll(filepath.Join(from, "bin", "status.py"), 0o755)
	_ = os.WriteFile(filepath.Join(from, "bin", "status.py", "inside"), []byte("x"), 0o644)

	badPaths := []string{
		"retro.md",             // wrong case
		"Roles/spec.md",        // wrong case
		"Bin/telemetry.py",     // wrong case
		"State/panes.tsv",      // wrong case
		"../outside",           // traversal
		"/etc/passwd",          // absolute
		"wt/r/a.txt",           // wt/
		"state/panes.tsv",      // state/
		"RETRO.md",             // record
		"board/STATUS.md",      // record
		"bin/factory",          // skill script
		"bin/status.py/inside", // retired script subpath
		"PLAN.md",              // existing without --update
		"link.md",              // symlink in source
		"docs/shared/note.md",  // intermediate symlinked directory in source
		"key300.txt",           // 300 KB private key
		"big.bin",              // > 2 MiB
	}
	for _, bad := range badPaths {
		err := Run(Options{
			Mode:       ModeTake,
			Product:    prod,
			From:       from,
			Take:       []string{"docs_valid.md", bad}, // paired with a valid file!
			Skill:      skill,
			Executable: exe,
		})
		if err == nil {
			t.Fatalf("expected refusal for --take %q", bad)
		}
		if _, statErr := os.Lstat(filepath.Join(prod, "factory", "docs_valid.md")); !os.IsNotExist(statErr) {
			t.Fatalf("all-or-nothing violated when paired with %q", bad)
		}
	}

	// Duplicate --take in same call.
	if err := Run(Options{Mode: ModeTake, Product: prod, From: from, Take: []string{"docs_valid.md", "docs_valid.md"}, Skill: skill, Executable: exe}); err == nil {
		t.Fatal("expected refusal on duplicate --take")
	}

	// Existing target hints --update.
	if err := Run(Options{Mode: ModeTake, Product: prod, From: from, Take: []string{"PLAN.md"}, Skill: skill, Executable: exe}); err == nil || !strings.Contains(err.Error(), "--update") {
		t.Fatalf("existing file refusal should hint --update, got %v", err)
	}

	// Unrelated symlink in product's factory/ refuses --take (finding 0.2).
	prodSym := makeProductFromSkill(t, skill)
	_ = os.Symlink(ext, filepath.Join(prodSym, "factory", "unrelated-link.md"))
	if err := Run(Options{Mode: ModeTake, Product: prodSym, From: from, Take: []string{"docs_valid.md"}, Skill: skill, Executable: exe}); err == nil || !strings.Contains(err.Error(), "link") {
		t.Fatalf("unrelated symlink in factory/ should refuse --take, got %v", err)
	}

	// Target is an existing directory in product/factory/ (refused with and without --update, writing nothing).
	_ = os.WriteFile(filepath.Join(from, "docs", "isadir"), []byte("regular file in round\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(prod, "factory", "docs", "isadir"), 0o755)
	for _, upd := range []bool{false, true} {
		err := Run(Options{
			Mode:       ModeTake,
			Product:    prod,
			From:       from,
			Take:       []string{"docs_valid.md", "docs/isadir"},
			TakeUpdate: upd,
			Skill:      skill,
			Executable: exe,
		})
		if err == nil || !strings.Contains(err.Error(), "is a folder") {
			t.Fatalf("target dir refusal (update=%v): err=%v, want 'is a folder'", upd, err)
		}
		if _, statErr := os.Lstat(filepath.Join(prod, "factory", "docs_valid.md")); !os.IsNotExist(statErr) {
			t.Fatalf("all-or-nothing violated on target dir refusal (update=%v)", upd)
		}
	}

	// Non-root chmod 000 refusal.
	if os.Geteuid() != 0 {
		noRead := filepath.Join(from, "unreadable.txt")
		_ = os.WriteFile(noRead, []byte("secret"), 0o000)
		t.Cleanup(func() { _ = os.Chmod(noRead, 0o644) })
		if err := Run(Options{Mode: ModeTake, Product: prod, From: from, Take: []string{"unreadable.txt"}, Skill: skill, Executable: exe}); err == nil {
			t.Fatal("expected refusal for unreadable file")
		}
	}
}

func TestSetup_R7_AC7_TakeUnchangedTemplateNoOp(t *testing.T) {
	skill := makeTestSkill(t)
	exe := fakeExe(t, "bin")
	from := makeSampleRound(t, skill, "r-noop", "np")
	prod := makeProductFromSkill(t, skill)

	beforeProd := treeManifest(t, prod)
	var out bytes.Buffer
	if err := Run(Options{
		Mode:       ModeTake,
		Product:    prod,
		From:       from,
		Take:       []string{"roles/spec.md"},
		Skill:      skill,
		Executable: exe,
		Stdout:     &out,
	}); err != nil {
		t.Fatalf("unchanged template --take failed: %v", err)
	}
	if !strings.Contains(out.String(), "is as the template of the skill has it: there is nothing to take") {
		t.Fatalf("unexpected stdout:\n%s", out.String())
	}
	if afterProd := treeManifest(t, prod); afterProd != beforeProd {
		t.Fatal("product directory was modified on unchanged template no-op")
	}
}

func TestSetup_R7_AC8_TakeUpdateExistingFiles(t *testing.T) {
	skill := makeTestSkill(t, "telemetry.py")
	exe := fakeExe(t, "bin")
	from := makeSampleRound(t, skill, "r-upd", "u1")
	prod := makeProductFromSkill(t, skill)

	// Existing custom script in product + updated version in round.
	_ = os.MkdirAll(filepath.Join(prod, "factory", "hooks"), 0o755)
	_ = os.WriteFile(filepath.Join(prod, "factory", "hooks", "own.sh"), []byte("#!/bin/sh\necho old\n"), 0o644)
	_ = os.WriteFile(filepath.Join(from, "hooks", "own.sh"), []byte("#!/bin/sh\necho "+from+"\n"), 0o755)

	// Existing template-backed file in product + updated version in round.
	_ = os.MkdirAll(filepath.Join(prod, "factory", "roles"), 0o755)
	_ = os.WriteFile(filepath.Join(prod, "factory", "roles", "spec.md"), []byte("old spec\n"), 0o644)
	_ = os.WriteFile(filepath.Join(from, "roles", "spec.md"), []byte("Spec role for r-upd\nNew line.\n"), 0o644)

	var out bytes.Buffer
	if err := Run(Options{
		Mode:       ModeTake,
		Product:    prod,
		From:       from,
		Take:       []string{"hooks/own.sh", "roles/spec.md"},
		TakeUpdate: true,
		Skill:      skill,
		Executable: exe,
		Stdout:     &out,
	}); err != nil {
		t.Fatalf("--take --update failed: %v", err)
	}
	if !strings.Contains(out.String(), "updated in factory/, as asked: hooks/own.sh, roles/spec.md") {
		t.Fatalf("unexpected stdout:\n%s", out.String())
	}
	gotHook, _ := os.ReadFile(filepath.Join(prod, "factory", "hooks", "own.sh"))
	if string(gotHook) != "#!/bin/sh\necho {{FACTORY}}\n" {
		t.Fatalf("updated hook = %q", string(gotHook))
	}
	if info, _ := os.Stat(filepath.Join(prod, "factory", "hooks", "own.sh")); info.Mode()&0o111 == 0 {
		t.Fatal("updated hook did not preserve execute bit")
	}
	gotSpec, _ := os.ReadFile(filepath.Join(prod, "factory", "roles", "spec.md"))
	if string(gotSpec) != "Spec role for {{NAME}}\nNew line.\n" {
		t.Fatalf("updated spec = %q", string(gotSpec))
	}
	wantTpl, _ := os.ReadFile(filepath.Join(skill, "assets", "factory", "roles", "spec.md"))
	if gotSkel, _ := os.ReadFile(filepath.Join(prod, ".skeleton", "roles", "spec.md")); !bytes.Equal(gotSkel, wantTpl) {
		t.Fatal(".skeleton/roles/spec.md not synced")
	}
	if !isSeenBytes(prod, "roles/spec.md", wantTpl) {
		t.Fatal(".skeleton/.seen not updated for roles/spec.md")
	}

	// Still refuses skill scripts, RETRO.md, and private keys even with --update.
	_ = os.WriteFile(filepath.Join(from, "RETRO.md"), []byte("r\n"), 0o644)
	_ = os.WriteFile(filepath.Join(from, "hooks", "key.sh"), []byte("-----BEGIN EC PRIVATE KEY-----\n"), 0o644)
	for _, bad := range []string{"bin/telemetry.py", "RETRO.md", "hooks/key.sh"} {
		if err := Run(Options{Mode: ModeTake, Product: prod, From: from, Take: []string{bad}, TakeUpdate: true, Skill: skill, Executable: exe}); err == nil {
			t.Fatalf("--take --update should still refuse %s", bad)
		}
	}
}

func TestSetup_R7_AC9_TakeTemplateSyncsSkeletonAndUpdateProduct(t *testing.T) {
	skill := makeTestSkill(t)
	exe := fakeExe(t, "bin")
	from := makeSampleRound(t, skill, "r-sync", "s1")
	prod := makeProductFromSkill(t, skill)

	_ = os.WriteFile(filepath.Join(from, "roles", "spec.md"), []byte("Spec role for r-sync\nProduct tweak.\n"), 0o644)
	if err := Run(Options{
		Mode:       ModeTake,
		Product:    prod,
		From:       from,
		Take:       []string{"roles/spec.md"},
		Skill:      skill,
		Executable: exe,
	}); err != nil {
		t.Fatalf("--take roles/spec.md: %v", err)
	}

	runGitTest(t, prod, "init", "-q")
	runGitTest(t, prod, "config", "commit.gpgsign", "false")
	runGitTest(t, prod, "add", ".")
	runGitTest(t, prod, "commit", "-q", "-m", "after take")

	var out bytes.Buffer
	if err := Run(Options{Mode: ModeUpdateProduct, Product: prod, Skill: skill, Executable: exe, Stdout: &out}); err != nil {
		t.Fatalf("--update-product after take: %v", err)
	}
	if !strings.Contains(out.String(), "up to date with the skill: 3 file(s)") {
		t.Fatalf("expected 3 up-to-date files, got:\n%s", out.String())
	}
}

func TestSetup_R7_AC10_TransactionalRollbackOnWriteFailure(t *testing.T) {
	skill := makeTestSkill(t)
	exe := fakeExe(t, "bin")
	from := makeSampleRound(t, skill, "r-rb", "rb")
	prod := makeProductFromSkill(t, skill)

	// Existing file to be replaced (mode 0640) plus new nested file + template-backed file.
	_ = os.MkdirAll(filepath.Join(prod, "factory", "hooks"), 0o755)
	_ = os.WriteFile(filepath.Join(prod, "factory", "hooks", "existing.sh"), []byte("original-content\n"), 0o640)
	_ = os.WriteFile(filepath.Join(from, "hooks", "existing.sh"), []byte("new-content\n"), 0o755)
	_ = os.MkdirAll(filepath.Join(from, "docs", "deep"), 0o755)
	_ = os.WriteFile(filepath.Join(from, "docs", "deep", "new.md"), []byte("deep\n"), 0o644)
	_ = os.WriteFile(filepath.Join(from, "roles", "spec.md"), []byte("Spec role for r-rb\nModified.\n"), 0o644)

	before := treeManifest(t, prod)

	// Fail on the write to .skeleton/.seen (after docs/deep/new.md, hooks/existing.sh,
	// factory/roles/spec.md, and .skeleton/roles/spec.md have already been written!).
	writes := 0
	err := Run(Options{
		Mode:       ModeTake,
		Product:    prod,
		From:       from,
		Take:       []string{"docs/deep/new.md", "hooks/existing.sh", "roles/spec.md"},
		TakeUpdate: true,
		Skill:      skill,
		Executable: exe,
		BeforeWrite: func(dest string) error {
			writes++
			if strings.HasSuffix(dest, filepath.Join(".skeleton", ".seen")) {
				return errors.New("simulated disk full")
			}
			return nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "taken back") {
		t.Fatalf("expected rollback error, got %v", err)
	}
	if writes < 4 {
		t.Fatalf("expected at least 4 writes before failure, got %d", writes)
	}
	after := treeManifest(t, prod)
	if after != before {
		t.Fatalf("rollback did not restore exact product state!\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestSetup_R7_AC11_AdoptionReport(t *testing.T) {
	skill := makeTestSkill(t, "telemetry.py")
	// Use a multi-line roles/spec.md template so modifying + adding lines exercises the LCS DP loop.
	_ = os.WriteFile(filepath.Join(skill, "assets", "factory", "roles", "spec.md"), []byte("Header\nSpec role for {{NAME}}\nMiddle\nFooter\n"), 0o644)
	exe := fakeExe(t, "bin")
	fakeHome := filepath.Join(t.TempDir(), "homeuser")
	_ = os.MkdirAll(fakeHome, 0o755)
	extFile := filepath.Join(fakeHome, "external.cfg")
	_ = os.WriteFile(extFile, []byte("cfg\n"), 0o644)

	from := makeSampleRound(t, skill, "r-report", "rp")

	// Plan with extra section, one whole-token round name mention, one non-whole-token mention
	// (r-report2 / my_r-report must NOT be counted), plan-named round doc, $HOME, external ~/ file.
	_ = os.MkdirAll(filepath.Join(from, "tmp"), 0o755)
	_ = os.WriteFile(filepath.Join(from, "tmp", "plan-doc.md"), []byte("note\n"), 0o644)
	_ = os.WriteFile(filepath.Join(from, "PLAN.md"), []byte(
		"# r-report\nFactory folder: `"+from+"`\n"+
			"## Extra Stuff\n"+
			"This line mentions r-report and tmp/plan-doc.md and "+fakeHome+"/external.cfg.\n"+
			"Non-whole tokens r-report2 and my_r-report do not count.\n",
	), 0o644)

	// > 8 own files to trigger folder grouping in listedFiles.
	_ = os.MkdirAll(filepath.Join(from, "docs"), 0o755)
	for i := 1; i <= 9; i++ {
		_ = os.WriteFile(filepath.Join(from, "docs", fmt.Sprintf("f%d.md", i)), []byte("x\n"), 0o644)
	}
	// Differing template (roles/spec.md): replace one line and insert another around a shared Middle line (+2 -1 via LCS).
	_ = os.WriteFile(filepath.Join(from, "roles", "spec.md"), []byte("Header\nModified spec\nMiddle\nAdded line\nFooter\n"), 0o644)
	// Changed skill script (bin/telemetry.py) AND modified bin/factory (must be excluded!).
	_ = os.WriteFile(filepath.Join(from, "bin", "telemetry.py"), []byte("#!/bin/sh\necho changed\n"), 0o755)
	_ = os.WriteFile(filepath.Join(from, "bin", "factory"), []byte("different-binary"), 0o755)
	// Also put scripts/factory in synthetic skill to prove changedScripts ignores bin/factory even when scripts/factory exists!
	_ = os.WriteFile(filepath.Join(skill, "scripts", "factory"), []byte("installed-binary"), 0o755)

	// Refused own file (private key).
	_ = os.WriteFile(filepath.Join(from, "hooks", "bad.pem"), []byte("-----BEGIN PRIVATE KEY-----\n"), 0o644)

	prod := filepath.Join(t.TempDir(), "prod-report")
	var out bytes.Buffer
	if err := Run(Options{
		Mode:       ModeNewProduct,
		Product:    prod,
		From:       from,
		Skill:      skill,
		Executable: exe,
		Home:       fakeHome,
		Stdout:     &out,
	}); err != nil {
		t.Fatalf("adopt report run: %v", err)
	}
	rep := out.String()
	for _, want := range []string{
		"taken into factory/: PLAN.md, team.tsv, docs/ (9 files)",
		"the plan names these files of the round, and they were not taken: tmp/plan-doc.md",
		"not taken: hooks/bad.pem",
		"1 line(s) of the plan still name the round, \"r-report\"",
		"sections of the plan that the template does not have: Extra Stuff",
		"the home of whoever ran the round is named in: PLAN.md (1, now ~)",
		"the plan names files of this machine outside the folder of the round: ~/external.cfg",
		"roles/spec.md (+2 -1)",
		"To take one: factory init --take <path> --from " + from + " --product " + prod,
		"the round has these scripts otherwise than the skill has them now: bin/telemetry.py",
		"not read: board/, tmp/, tools/, state/ and wt/",
	} {
		if !strings.Contains(rep, want) {
			t.Fatalf("report missing %q:\n%s", want, rep)
		}
	}
	if strings.Contains(rep, "bin/factory") {
		t.Fatalf("changedScripts should exclude bin/factory:\n%s", rep)
	}
}
