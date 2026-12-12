package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetup_R4_AC2_RefuseRemovedScriptsInProduct(t *testing.T) {
	exe := fakeExe(t, "bin")

	// 1. Against the live repo skill tree: stage-2 removed scripts (including adjacent single-separator references).
	liveSkill := repoRoot(t)
	liveProd := makeProductFromSkill(t, liveSkill)
	if err := os.MkdirAll(filepath.Join(liveProd, "factory", "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(liveProd, "factory", "PLAN.md"), []byte(
		"# {{NAME}}\nrun bin/status.py bin/close.py\nalso bin/view.py,bin/metrics.py\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(liveProd, "factory", "hooks", "check.sh"), []byte(
		"#!/bin/sh\n{{FACTORY}}/bin/approve.sh\n",
	), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, asItIs := range []bool{false, true} {
		dst := filepath.Join(t.TempDir(), "r-live-removed")
		err := Run(Options{
			Mode:       ModeRound,
			Dir:        dst,
			Product:    liveProd,
			AsItIs:     asItIs,
			Skill:      liveSkill,
			Executable: exe,
		})
		if err == nil {
			t.Fatalf("expected refusal on stage-2 removed scripts (asItIs=%v)", asItIs)
		}
		msg := err.Error()
		for _, want := range []string{
			"factory/PLAN.md:2:",
			"factory/PLAN.md:3:",
			"factory/hooks/check.sh:2:",
			"bin/factory status",
			"bin/factory close",
			"bin/factory view",
			"bin/factory metrics",
			"bin/factory approve",
			"--update-product",
		} {
			if !strings.Contains(msg, want) {
				t.Fatalf("asItIs=%v: error missing %q:\n%s", asItIs, want, msg)
			}
		}
		if _, statErr := os.Lstat(dst); !os.IsNotExist(statErr) {
			t.Fatalf("round dir should not be created (asItIs=%v)", asItIs)
		}
	}

	// 2. Against a synthetic post-stage-4 skill tree (all 32 retired scripts absent):
	// every single stage-2, stage-3, and stage-4 script under bin/ and scripts/ is refused.
	postStage4Skill := makeTestSkill(t)
	postStage4Prod := makeProductFromSkill(t, postStage4Skill)
	if err := os.MkdirAll(filepath.Join(postStage4Prod, "factory", "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	var allRefs []string
	for _, r := range RetiredCatalog {
		prefix := "bin/"
		if r.Stem == "factory-init" || r.Stem == "factory-adopt" {
			prefix = "scripts/"
		}
		allRefs = append(allRefs, prefix+r.Name())
	}
	if err := os.WriteFile(filepath.Join(postStage4Prod, "factory", "docs", "old.md"), []byte(strings.Join(allRefs, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, asItIs := range []bool{false, true} {
		dst := filepath.Join(t.TempDir(), "r-post-stage4-removed")
		err := Run(Options{
			Mode:       ModeRound,
			Dir:        dst,
			Product:    postStage4Prod,
			AsItIs:     asItIs,
			Skill:      postStage4Skill,
			Executable: exe,
		})
		if err == nil {
			t.Fatalf("expected refusal for all %d removed scripts (asItIs=%v)", len(RetiredCatalog), asItIs)
		}
		msg := err.Error()
		for i := range allRefs {
			lineTag := filepath.ToSlash("factory/docs/old.md") + ":" + itoa(i+1) + ":"
			if !strings.Contains(msg, lineTag) {
				t.Fatalf("missing %q in error:\n%s", lineTag, msg)
			}
		}
		for _, r := range RetiredCatalog {
			if !strings.Contains(msg, r.Replacement) {
				t.Fatalf("missing replacement %q for %s in:\n%s", r.Replacement, r.Name(), msg)
			}
		}
		// Product-own only hits should not print template-backed --update-product hint.
		if strings.Contains(msg, "--update-product") {
			t.Fatalf("product-own only hits should not suggest --update-product:\n%s", msg)
		}
		if _, statErr := os.Lstat(dst); !os.IsNotExist(statErr) {
			t.Fatalf("round dir should not be created")
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestSetup_R4_AC3_IgnorePartialBinaryAndPresentScripts(t *testing.T) {
	// Synthetic skill where with-lock.sh IS present in scripts/, while status.py is absent.
	skill := makeTestSkill(t, "with-lock.sh", "tool.sh")
	prod := makeProductFromSkill(t, skill)
	exe := fakeExe(t, "bin")

	if err := os.MkdirAll(filepath.Join(prod, "factory", "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	safeDoc := strings.Join([]string{
		"sbin/status.py",
		"bin/status.py.bak",
		"tools/status.py",
		"my-status.py",
		"bin/with-lock.sh", // still present in this synthetic skill's scripts/
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(prod, "factory", "docs", "safe.md"), []byte(safeDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	// Binary file containing NUL byte before bin/status.py.
	if err := os.WriteFile(filepath.Join(prod, "factory", "docs", "blob.bin"), []byte("hdr\x00bin/status.py\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(t.TempDir(), "r-safe")
	if err := Run(Options{Mode: ModeRound, Dir: dst, Product: prod, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("expected safe product to pass, got: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "docs", "safe.md")); err != nil {
		t.Fatalf("round not initialized: %v", err)
	}
}

func TestSetup_R4_AC1_LiveRepoAll32Removed(t *testing.T) {
	active := ActiveRemovedScripts(repoRoot(t))
	if len(active) != 32 {
		t.Fatalf("ActiveRemovedScripts(repoRoot) = %d entries, want 32", len(active))
	}
	seen := make(map[string]bool, len(active))
	for _, r := range active {
		if r.Replacement == "" {
			t.Errorf("retired script %s has empty replacement", r.Name())
		}
		seen[r.Name()] = true
	}
	for _, r := range RetiredCatalog {
		if !seen[r.Name()] {
			t.Errorf("retired script %s not active against live repo", r.Name())
		}
	}
}
