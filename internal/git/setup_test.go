package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initSetupTestRepo(t *testing.T, dir string) {
	t.Helper()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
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
	run("init", "-q")
	run("config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-q", "-m", "initial")
}

func TestSetupGit_InRepo(t *testing.T) {
	nonRepo := t.TempDir()
	if InRepo(nonRepo) {
		t.Fatalf("InRepo(%s) = true, want false", nonRepo)
	}

	repo := t.TempDir()
	initSetupTestRepo(t, repo)
	if !InRepo(repo) {
		t.Fatalf("InRepo(%s) = false, want true", repo)
	}

	sub := filepath.Join(repo, "nested", "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if !InRepo(sub) {
		t.Fatalf("InRepo(%s) = false, want true", sub)
	}
}

func TestSetupGit_StatusPorcelainPaths(t *testing.T) {
	repo := t.TempDir()
	initSetupTestRepo(t, repo)

	if err := os.MkdirAll(filepath.Join(repo, "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".skeleton"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "factory", "PLAN.md"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "other.txt"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	lines, err := StatusPorcelainPaths(repo, ".skeleton")
	if err != nil {
		t.Fatalf("StatusPorcelainPaths(.skeleton): %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("expected clean .skeleton, got %v", lines)
	}

	lines, err = StatusPorcelainPaths(repo, "factory", ".skeleton")
	if err != nil {
		t.Fatalf("StatusPorcelainPaths(factory, .skeleton): %v", err)
	}
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "?? ") || !strings.Contains(lines[0], "factory/") {
		t.Fatalf("unexpected lines: %q", lines)
	}

	// Leading-dash path must be handled safely after `--`.
	dashPath := "-dash.txt"
	if err := os.WriteFile(filepath.Join(repo, dashPath), []byte("d\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, err = StatusPorcelainPaths(repo, dashPath)
	if err != nil {
		t.Fatalf("StatusPorcelainPaths(%q): %v", dashPath, err)
	}
	if len(lines) != 1 || !strings.Contains(lines[0], dashPath) {
		t.Fatalf("expected %q in status, got %q", dashPath, lines)
	}
}

func TestSetupGit_MergeFile(t *testing.T) {
	dir := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	// Clean merge with relative leading-dash filenames to verify `--`.
	own := "-own.txt"
	base := "-base.txt"
	src := "-src.txt"
	if err := os.WriteFile(base, []byte("line 1\nline 2\nline 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("product line 1\nline 2\nline 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("line 1\nline 2\nskill line 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	count, err := MergeFile(own, base, src, "this product", "the skill, when the product took it", "the skill, now")
	if err != nil || count != 0 {
		t.Fatalf("clean MergeFile = (%d, %v), want (0, nil)", count, err)
	}
	got, err := os.ReadFile(own)
	if err != nil {
		t.Fatal(err)
	}
	want := "product line 1\nline 2\nskill line 3\n"
	if string(got) != want {
		t.Fatalf("clean merge output = %q, want %q", string(got), want)
	}

	// Conflicting merge: exit 1..127 returns (count, nil) and writes labels.
	if err := os.WriteFile(own, []byte("line 1\nproduct edit\nline 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("line 1\nskill edit\nline 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	count, err = MergeFile(own, base, src, "this product", "the skill, when the product took it", "the skill, now")
	if err != nil || count != 1 {
		t.Fatalf("conflict MergeFile = (%d, %v), want (1, nil)", count, err)
	}
	got, err = os.ReadFile(own)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "<<<<<<< this product\n") || !strings.Contains(string(got), ">>>>>>> the skill, now\n") {
		t.Fatalf("expected conflict markers with labels, got:\n%s", string(got))
	}

	// Fatal error (missing file): exit >= 128 returns non-nil error.
	count, err = MergeFile(filepath.Join(dir, "missing"), base, src, "a", "b", "c")
	if err == nil || count < 128 {
		t.Fatalf("fatal MergeFile = (%d, %v), want code >= 128 and non-nil error", count, err)
	}
}
