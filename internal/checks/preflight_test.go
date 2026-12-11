package checks

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/walden/waldentest"
)

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func initTestRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = t\n\temail = t@example.invalid\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q", "-b", "main")
	commitFiles(t, dir, files, "init")
	return dir
}

func commitFiles(t *testing.T, dir string, files map[string]string, msg string) string {
	t.Helper()
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		gitRun(t, dir, "add", rel)
	}
	gitRun(t, dir, "commit", "-q", "-m", msg)
	return gitRun(t, dir, "rev-parse", "HEAD")
}

func makeFactoryDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"board", "state", "bin"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte("wf-orch\torchestrator\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func snapshotDirTree(t *testing.T, root string) map[string][2]int64 {
	t.Helper()
	out := make(map[string][2]int64)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out[rel] = [2]int64{info.Size(), info.ModTime().UnixNano()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestChecks_R3_AC1_CleanWorktreePass(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{
		"README.md": "Example paths: /home/herdr/work and /Users/you/project\n",
	})
	fakeW := &waldentest.Fake{}
	var out, errBuf bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory:  fac,
		Worktree: wt,
		Walden:   fakeW,
		Home:     "/home/actualuser",
		User:     "actualuser",
		Stdout:   &out,
		Stderr:   &errBuf,
	})
	if code != 0 || errBuf.Len() != 0 {
		t.Fatalf("code=%d stderr=%q stdout=%q", code, errBuf.String(), out.String())
	}
	if len(fakeW.Calls()) != 0 {
		t.Fatalf("expected 0 Walden calls, got %+v", fakeW.Calls())
	}
	realWT, _ := filepath.EvalSymlinks(wt)
	shortSHA := gitRun(t, wt, "rev-parse", "--short", "HEAD")
	want := realWT + " @ " + shortSHA + ": no local path in 1 tracked files; the evidence was not checked"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("stdout = %q, want substring %q", out.String(), want)
	}
}

func TestChecks_R3_AC2_UncommittedDirtyWorktree(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{
		"a.txt": "leaks /home/myuser/src\n",
		"b.txt": "clean\n",
	})
	// Modify a tracked file and add 9 untracked files (10 dirty paths total -> cap at 8).
	if err := os.WriteFile(filepath.Join(wt, "b.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 9; i++ {
		name := "extra-" + strconv.Itoa(i) + ".txt"
		if err := os.WriteFile(filepath.Join(wt, name), []byte("new\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errBuf bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory:  fac,
		Worktree: wt,
		Walden:   &waldentest.Fake{},
		Home:     "/home/myuser",
		User:     "myuser",
		Stdout:   &out,
		Stderr:   &errBuf,
	})
	if code != 1 {
		t.Fatalf("code = %d, want 1; out=%s err=%s", code, out.String(), errBuf.String())
	}
	s := out.String()
	// Reports uncommitted finding with count 10 and exactly 8 path lines, AND continues to report local-path finding.
	if !strings.Contains(s, "REFUSED uncommitted: 10 path(s)") ||
		!strings.Contains(s, "b.txt") || !strings.Contains(s, "extra-1.txt") ||
		!strings.Contains(s, "REFUSED local paths:") ||
		!strings.Contains(s, "REFUSED, 2 finding(s)") {
		t.Fatalf("unexpected stdout:\n%s", s)
	}
	dirtyLines := 0
	inUncommitted := false
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(line, "REFUSED uncommitted:") {
			inUncommitted = true
			continue
		}
		if inUncommitted {
			if strings.HasPrefix(line, "  ") {
				dirtyLines++
			} else {
				break
			}
		}
	}
	if dirtyLines != 8 {
		t.Fatalf("printed %d dirty path lines, want exactly 8:\n%s", dirtyLines, s)
	}
}

func TestChecks_R3_AC3_LocalPathScanning(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	facParent := t.TempDir()
	realFac := filepath.Join(facParent, "real-factory-r6")
	for _, sub := range []string{"board", "state", "bin"} {
		if err := os.MkdirAll(filepath.Join(realFac, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	symFac := filepath.Join(facParent, "my-factory-r6")
	if err := os.Symlink(realFac, symFac); err != nil {
		t.Fatal(err)
	}
	resolvedFac, _ := filepath.EvalSymlinks(symFac)

	// Binary file with NUL, other-user path, and longer user prefix (/home/testuser2/src) must pass.
	wtClean := initTestRepo(t, map[string]string{
		"bin.dat":  "prefix\x00/var/lib/runner/secret\n",
		"docs.txt": "/home/otheruser/src and /Users/someone/dev and /home/testuser2/src and /Users/testuser2/dev\n",
	})
	var out bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: symFac, Worktree: wtClean, Home: "/var/lib/runner", User: "testuser",
		Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	})
	if code != 0 {
		t.Fatalf("binary + other-user + testuser2 should pass: code=%d out=%s", code, out.String())
	}

	// Each forbidden pattern triggers REFUSED local paths; distinct Home (/var/lib/runner) tests $HOME needle directly;
	// symlinked factory tests both absFactory and realFactory; 25+ hits print exactly 20 hit lines before "  …".
	var many strings.Builder
	for i := 1; i <= 25; i++ {
		many.WriteString("line " + strconv.Itoa(i) + " /var/lib/runner/dev/tool.sh " + strings.Repeat("x", 240) + "\n")
	}
	wtLeaky := initTestRepo(t, map[string]string{
		"1-home.txt":    "/var/lib/runner/dev/tool.sh\n",
		"2-absfac.txt":  symFac + "/tmp/e2e\n",
		"3-realfac.txt": resolvedFac + "/tmp/real\n",
		"4-base.txt":    "../my-factory-r6/tmp/logs\n",
		"5-users.txt":   "/Users/testuser/src\n",
		"6-many25.txt":  many.String(),
	})
	out.Reset()
	code = Preflight(context.Background(), PreflightOptions{
		Factory: symFac, Worktree: wtLeaky, Home: "/var/lib/runner", User: "testuser",
		Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	})
	if code != 1 {
		t.Fatalf("expected exit 1, got %d:\n%s", code, out.String())
	}
	s := out.String()
	for _, want := range []string{
		"REFUSED local paths: 30 line(s)",
		"  1-home.txt:1:",
		"  2-absfac.txt:1:",
		"  3-realfac.txt:1:",
		"  4-base.txt:1:",
		"  5-users.txt:1:",
		"  …",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	hitLines := 0
	inLocal := false
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(line, "REFUSED local paths:") {
			inLocal = true
			continue
		}
		if inLocal {
			if line == "  …" {
				break
			}
			if strings.HasPrefix(line, "  ") {
				hitLines++
				if len(line) > 220 {
					t.Errorf("detail line exceeded 220 bytes: %d", len(line))
				}
			}
		}
	}
	if hitLines != 20 {
		t.Fatalf("printed %d local-path hit lines before …, want exactly 20:\n%s", hitLines, s)
	}
}

func TestChecks_R3_AC4_BinScriptTokenAndSkillExceptions(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	for _, name := range []string{"with-lock.sh", "factory", "legacy-only.py", ".hidden.sh"} {
		if err := os.WriteFile(filepath.Join(fac, "bin", name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Ordinary repo referencing bin/with-lock.sh fails; non-token matches pass.
	wtNonToken := initTestRepo(t, map[string]string{
		"ok.txt": "combined-with-lock.sh and sbin/with-lock.sh.old and bin/.hidden.sh\n",
	})
	var out bytes.Buffer
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtNonToken, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 0 {
		t.Fatalf("non-token matches should pass: code=%d out=%s", code, out.String())
	}

	// Non-skill repo tracking scripts/with-lock.sh WITHOUT scripts/factory-init.sh must STILL refuse bin/with-lock.sh.
	wtNonSkillScripts := initTestRepo(t, map[string]string{
		"scripts/with-lock.sh": "#!/bin/sh\n",
		"doc.md":               "run bin/with-lock.sh now\n",
	})
	out.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtNonSkillScripts, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 1 || !strings.Contains(out.String(), "doc.md:1:") {
		t.Fatalf("non-skill repo with scripts/with-lock.sh must still refuse bin/with-lock.sh: code=%d out=%s", code, out.String())
	}

	wtBad := initTestRepo(t, map[string]string{"doc.md": "run bin/with-lock.sh now\n"})
	out.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtBad, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 1 || !strings.Contains(out.String(), "doc.md:1:") {
		t.Fatalf("ordinary repo bin/with-lock.sh should fail: code=%d out=%s", code, out.String())
	}

	// Tracking bin/with-lock.sh in ordinary repo allows it.
	commitFiles(t, wtBad, map[string]string{"bin/with-lock.sh": "#!/bin/sh\n"}, "track own bin")
	out.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtBad, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 0 {
		t.Fatalf("repo tracking its own bin/with-lock.sh should pass: code=%d out=%s", code, out.String())
	}

	// Skill repo (tracks scripts/factory-init.sh): scripts/with-lock.sh and cmd/factory/main.go exempt bin/with-lock.sh and bin/factory;
	// untracked bin/legacy-only.py or absolute <factory>/bin/with-lock.sh still fail.
	wtSkill := initTestRepo(t, map[string]string{
		"scripts/factory-init.sh": "#!/bin/sh\n",
		"scripts/with-lock.sh":    "#!/bin/sh\n",
		"cmd/factory/main.go":     "package main\n",
		"SKILL.md":                "Use bin/with-lock.sh and bin/factory here.\n",
	})
	out.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtSkill, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 0 {
		t.Fatalf("skill repo exceptions should pass: code=%d out=%s", code, out.String())
	}

	// Absolute <factory>/bin/with-lock.sh still refused in skill repo.
	commitFiles(t, wtSkill, map[string]string{"abs.md": fac + "/bin/with-lock.sh\n"}, "add abs factory bin ref")
	out.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtSkill, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 1 || !strings.Contains(out.String(), "abs.md:1:") {
		t.Fatalf("skill repo absolute <factory>/bin/with-lock.sh should fail: code=%d out=%s", code, out.String())
	}

	commitFiles(t, wtSkill, map[string]string{"abs.md": "clean\n", "bad.md": "stale bin/legacy-only.py\n"}, "add stale bin ref")
	out.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtSkill, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 1 || !strings.Contains(out.String(), "bad.md:1:") {
		t.Fatalf("skill repo untracked bin/legacy-only.py should fail: code=%d out=%s", code, out.String())
	}
}

func TestChecks_R3_AC4_SkillRepoWithoutFactoryInit(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	for _, name := range []string{"factory", "telemetry.py", "helper.sh"} {
		if err := os.WriteFile(filepath.Join(fac, "bin", name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// (1) Skill repo tracking SKILL.md, cmd/factory/main.go, and scripts/telemetry.py
	// without scripts/factory-init.sh exempts bin/factory and bin/telemetry.py.
	wtSkill := initTestRepo(t, map[string]string{
		"SKILL.md":             "Use bin/factory and bin/telemetry.py here.\n",
		"cmd/factory/main.go":  "package main\n",
		"scripts/telemetry.py": "#!/usr/bin/env python3\n",
	})
	var out bytes.Buffer
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtSkill, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 0 {
		t.Fatalf("skill repo without scripts/factory-init.sh should pass: code=%d out=%s", code, out.String())
	}

	// (2) Non-skill repo tracking SKILL.md and scripts/telemetry.py without cmd/factory/
	// still refuses bin/telemetry.py.
	wtNonSkill := initTestRepo(t, map[string]string{
		"SKILL.md":             "Use bin/telemetry.py here.\n",
		"scripts/telemetry.py": "#!/usr/bin/env python3\n",
	})
	out.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtNonSkill, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 1 || !strings.Contains(out.String(), "SKILL.md:1:") {
		t.Fatalf("non-skill repo without cmd/factory/ must refuse bin/telemetry.py: code=%d out=%s", code, out.String())
	}

	// (3a) Skill repo without scripts/factory-init.sh still refuses untracked bin/helper.sh.
	commitFiles(t, wtSkill, map[string]string{"bad.md": "run bin/helper.sh\n"}, "add untracked helper ref")
	out.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtSkill, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 1 || !strings.Contains(out.String(), "bad.md:1:") {
		t.Fatalf("skill repo must refuse untracked bin/helper.sh: code=%d out=%s", code, out.String())
	}

	// (3b) Skill repo without scripts/factory-init.sh still refuses absolute <factory>/bin/telemetry.py.
	commitFiles(t, wtSkill, map[string]string{"bad.md": "clean\n", "abs.md": fac + "/bin/telemetry.py\n"}, "add abs telemetry ref")
	out.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtSkill, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 1 || !strings.Contains(out.String(), "abs.md:1:") {
		t.Fatalf("skill repo must refuse absolute <factory>/bin/telemetry.py: code=%d out=%s", code, out.String())
	}

	// (4) Legacy skill repo tracking scripts/factory-init.sh continues to pass.
	wtLegacy := initTestRepo(t, map[string]string{
		"scripts/factory-init.sh": "#!/bin/sh\n",
		"scripts/telemetry.py":    "#!/usr/bin/env python3\n",
		"cmd/factory/main.go":     "package main\n",
		"doc.md":                  "Use bin/factory and bin/telemetry.py.\n",
	})
	out.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtLegacy, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &out,
	}); code != 0 {
		t.Fatalf("legacy skill repo with scripts/factory-init.sh should pass: code=%d out=%s", code, out.String())
	}
}

func TestChecks_R3_AC5_InvalidWorktreeExit2(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)

	// Missing directory.
	var errBuf bytes.Buffer
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: filepath.Join(t.TempDir(), "nope"), Stderr: &errBuf,
	}); code != 2 || !strings.Contains(errBuf.String(), "no directory") {
		t.Fatalf("missing dir: code=%d err=%q", code, errBuf.String())
	}

	// Non-git folder.
	errBuf.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: t.TempDir(), Stderr: &errBuf,
	}); code != 2 || !strings.Contains(errBuf.String(), "not in a git worktree") {
		t.Fatalf("non-git: code=%d err=%q", code, errBuf.String())
	}

	// Git repo with zero commits.
	emptyRepo := t.TempDir()
	gitRun(t, emptyRepo, "init", "-q", "-b", "main")
	errBuf.Reset()
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: emptyRepo, Stderr: &errBuf,
	}); code != 2 || !strings.Contains(errBuf.String(), "has no commit") {
		t.Fatalf("empty repo: code=%d err=%q", code, errBuf.String())
	}
}

func TestChecks_R3_AC6_ReadOnlyAndLockFree(t *testing.T) {
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "clean\n"})

	// Hold state/events.lock exclusively throughout both runs.
	lf, err := os.OpenFile(filepath.Join(fac, "state", "events.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lf.Close()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)

	// Telemetry disabled: both worktree and factory remain byte-for-byte identical.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	beforeWT := snapshotDirTree(t, wt)
	beforeFac := snapshotDirTree(t, fac)
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Home: "/h/u", User: "u", Walden: &waldentest.Fake{},
	}); code != 0 {
		t.Fatalf("disabled run code = %d, want 0", code)
	}
	if !reflect.DeepEqual(beforeWT, snapshotDirTree(t, wt)) {
		t.Fatal("worktree modified with telemetry disabled")
	}
	if !reflect.DeepEqual(beforeFac, snapshotDirTree(t, fac)) {
		t.Fatal("factory modified with telemetry disabled")
	}

	// Telemetry enabled: worktree stays untouched, and only state/telemetry/events.jsonl changes in factory.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Home: "/h/u", User: "u", Walden: &waldentest.Fake{},
		Now: func() time.Time { return now },
	}); code != 0 {
		t.Fatalf("enabled run code = %d, want 0", code)
	}
	if !reflect.DeepEqual(beforeWT, snapshotDirTree(t, wt)) {
		t.Fatal("worktree modified with telemetry enabled")
	}
	if _, err := os.Stat(filepath.Join(fac, "state", "telemetry", "events.jsonl")); err != nil {
		t.Fatalf("expected spool file with telemetry enabled: %v", err)
	}
}

func TestChecks_R4_AC1_AllWithoutSpecs(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "ok\n"})
	fakeW := &waldentest.Fake{}
	var out bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, All: true, Home: "/h/u", User: "u", Walden: fakeW, Stdout: &out, Stderr: &out,
	})
	if code != 0 || len(fakeW.Calls()) != 0 || !strings.Contains(out.String(), "no Walden feature in this repository") {
		t.Fatalf("no specs: code=%d calls=%+v out=%s", code, fakeW.Calls(), out.String())
	}

	// Empty .walden/specs dir also passes with zero Walden calls.
	if err := os.MkdirAll(filepath.Join(wt, ".walden", "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	code = Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, All: true, Home: "/h/u", User: "u", Walden: fakeW, Stdout: &out, Stderr: &out,
	})
	if code != 0 || len(fakeW.Calls()) != 0 || !strings.Contains(out.String(), "no Walden feature in this repository") {
		t.Fatalf("empty specs: code=%d calls=%+v out=%s", code, fakeW.Calls(), out.String())
	}
}

func TestChecks_R4_AC2_ReleaseCheckPass(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{
		".walden/specs/feat-a/requirements.md": "# R\n",
	})
	fakeW := &waldentest.Fake{}
	var out bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Features: []string{"feat-a"}, Home: "/h/u", User: "u",
		Walden: fakeW, Stdout: &out, Stderr: &out,
	})
	if code != 0 || !strings.Contains(out.String(), "walden release check: RELEASABLE for feat-a") {
		t.Fatalf("named feature: code=%d out=%s", code, out.String())
	}

	out.Reset()
	code = Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, All: true, Home: "/h/u", User: "u",
		Walden: fakeW, Stdout: &out, Stderr: &out,
	})
	if code != 0 || !strings.Contains(out.String(), "walden release check: RELEASABLE for the repository") {
		t.Fatalf("--all: code=%d out=%s", code, out.String())
	}
}

func TestChecks_R4_AC3_StaleEvidenceAndAfterDiff(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{
		".walden/specs/feat-a/requirements.md": "# R\n",
		".walden/evidence/feat-a.json":         "{}\n",
	})
	evShort := gitRun(t, wt, "rev-parse", "--short", "HEAD")
	// Modify 7 files after evidence to verify the 5-file cap as well as count=7.
	commitFiles(t, wt, map[string]string{
		"docs/f1.md": "1\n",
		"docs/f2.md": "2\n",
		"docs/f3.md": "3\n",
		"docs/f4.md": "4\n",
		"docs/f5.md": "5\n",
		"docs/f6.md": "6\n",
		"docs/f7.md": "7\n",
	}, "doc edits after evidence")

	fakeW := &waldentest.Fake{
		ReleaseChecks: map[string]waldentest.Result{
			"feat-a": {
				Out: "Summary: NOT RELEASABLE — 1 blocker(s)\n- feat-a: chain=pass evidence=FAIL\n- worktree: 0 uncommitted\n",
				OK:  false,
			},
			"unknown-feat": {
				Out: "feature \"unknown-feat\" not found\n",
				OK:  false,
			},
		},
	}

	var out bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Features: []string{"feat-a"}, Home: "/h/u", User: "u",
		Walden: fakeW, Stdout: &out, Stderr: &out,
	})
	if code != 1 {
		t.Fatalf("stale evidence code = %d, want 1", code)
	}
	s := out.String()
	for _, want := range []string{
		"REFUSED evidence: walden release check feat-a: NOT RELEASABLE",
		"  - feat-a: chain=pass evidence=FAIL",
		"  - worktree: 0 uncommitted",
		"  feat-a: its evidence is of " + evShort + "; 1 commit(s) after it changed 7 file(s): docs/f1.md docs/f2.md docs/f3.md docs/f4.md docs/f5.md",
		"Evidence is the last commit of a head",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "docs/f6.md") || strings.Contains(s, "docs/f7.md") {
		t.Errorf("afterEvidence exceeded 5 files:\n%s", s)
	}

	// Unknown feature without "- " lines shows up to first 6 lines.
	out.Reset()
	code = Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Features: []string{"unknown-feat"}, Home: "/h/u", User: "u",
		Walden: fakeW, Stdout: &out, Stderr: &out,
	})
	if code != 1 || !strings.Contains(out.String(), `feature "unknown-feat" not found`) {
		t.Fatalf("unknown feature: code=%d out=%s", code, out.String())
	}
}

func TestChecks_R4_AC4_WaldenUnavailableExit2(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{".walden/specs/feat-a/requirements.md": "# R\n"})
	var errBuf bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Features: []string{"feat-a"}, Home: "/h/u", User: "u",
		Walden: &waldentest.Fake{Unavailable: true}, Stderr: &errBuf,
	})
	if code != 2 || !strings.Contains(errBuf.String(), "walden") {
		t.Fatalf("unavailable walden: code=%d err=%q", code, errBuf.String())
	}
}

func TestChecks_R4_AC5_WrongFeatureArgsExit2(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "ok\n"})
	fakeW := &waldentest.Fake{}

	for _, tc := range []PreflightOptions{
		{Factory: fac, Worktree: "", Walden: fakeW},
		{Factory: fac, Worktree: wt, All: true, Features: []string{"feat-a"}, Walden: fakeW},
		{Factory: fac, Worktree: wt, Features: []string{"-bad"}, Walden: fakeW},
		{Factory: fac, Worktree: wt, Features: []string{"a/b"}, Walden: fakeW},
	} {
		var errBuf bytes.Buffer
		tc.Stderr = &errBuf
		if code := Preflight(context.Background(), tc); code != 2 || errBuf.Len() == 0 {
			t.Errorf("%+v: code=%d err=%q, want exit 2 with stderr", tc, code, errBuf.String())
		}
	}
	if len(fakeW.Calls()) != 0 {
		t.Fatalf("rejected args must make 0 Walden calls: %+v", fakeW.Calls())
	}
}
