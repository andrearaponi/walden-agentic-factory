package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runWTGit(t *testing.T, dir string, args ...string) string {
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

func initBareAndClone(t *testing.T) (bare, clone string) {
	t.Helper()
	root := t.TempDir()
	bare = filepath.Join(root, "remote.git")
	runWTGit(t, root, "init", "--bare", "-b", "main", bare)

	seed := filepath.Join(root, "seed")
	runWTGit(t, root, "clone", bare, seed)
	if err := os.WriteFile(filepath.Join(seed, "a.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runWTGit(t, seed, "add", "a.txt")
	runWTGit(t, seed, "commit", "-m", "initial")
	runWTGit(t, seed, "push", "-u", "origin", "main")

	clone = filepath.Join(root, "checkout")
	runWTGit(t, root, "clone", bare, clone)
	return bare, clone
}

func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatalf("EvalSymlinks(%s): %v", p, err)
	}
	return r
}

func installFakeGitWrapper(t *testing.T, body string) (record string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	record = filepath.Join(dir, "record.log")
	script := "#!" + sh + "\n" +
		"REAL_GIT='" + realGit + "'\n" +
		"RECORD='" + record + "'\n" +
		body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return record
}

func TestWorktreeGit_IsGitDirAndTopLevelNoLocks(t *testing.T) {
	_, clone := initBareAndClone(t)

	// Valid repo and subdirectory.
	if !IsGitDir(clone) {
		t.Fatalf("IsGitDir(%s) = false, want true", clone)
	}
	sub := filepath.Join(clone, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if !IsGitDir(sub) {
		t.Fatalf("IsGitDir(%s) = false, want true", sub)
	}

	// Non-git directory, missing path, and regular file.
	plain := t.TempDir()
	if IsGitDir(plain) {
		t.Fatalf("IsGitDir(plain) = true, want false")
	}
	if IsGitDir(filepath.Join(plain, "missing")) {
		t.Fatalf("IsGitDir(missing) = true, want false")
	}
	file := filepath.Join(plain, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if IsGitDir(file) {
		t.Fatalf("IsGitDir(file) = true, want false")
	}

	// TopLevelNoLocks resolves to clone root from both root and sub.
	top, err := TopLevelNoLocks(sub)
	if err != nil {
		t.Fatalf("TopLevelNoLocks(sub): %v", err)
	}
	if realPath(t, top) != realPath(t, clone) {
		t.Fatalf("TopLevelNoLocks(sub) = %s, want %s", top, clone)
	}
	if _, err := TopLevelNoLocks(plain); err == nil {
		t.Fatalf("TopLevelNoLocks(plain) succeeded, want error")
	}

	// Verify --no-optional-locks is passed to git for both IsGitDir and TopLevelNoLocks.
	record := installFakeGitWrapper(t, `printf '%s\n' "$*" >> "$RECORD"; exec "$REAL_GIT" "$@"`)
	if !IsGitDir(clone) {
		t.Fatalf("IsGitDir under wrapper = false")
	}
	if _, err := TopLevelNoLocks(clone); err != nil {
		t.Fatalf("TopLevelNoLocks under wrapper: %v", err)
	}
	logged, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(logged)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 git calls, got %d:\n%s", len(lines), logged)
	}
	for i, l := range lines {
		if !strings.HasPrefix(l, "--no-optional-locks -C ") {
			t.Errorf("call %d missing --no-optional-locks: %q", i, l)
		}
	}
}

func TestWorktreeGit_RefAndRemoteBranchExists(t *testing.T) {
	bare, clone := initBareAndClone(t)
	ctx := context.Background()

	// Local ref checks.
	ok, err := RefExists(clone, "refs/heads/main")
	if err != nil || !ok {
		t.Fatalf("RefExists(refs/heads/main) = (%v, %v), want (true, nil)", ok, err)
	}
	ok, err = RefExists(clone, "refs/heads/does-not-exist")
	if err != nil || ok {
		t.Fatalf("RefExists(missing) = (%v, %v), want (false, nil)", ok, err)
	}
	if _, err := RefExists(t.TempDir(), "refs/heads/main"); err == nil {
		t.Fatalf("RefExists in non-git dir succeeded, want error")
	}

	// Remote-only branch: push from another clone so clone has no local ref.
	other := filepath.Join(t.TempDir(), "other")
	runWTGit(t, filepath.Dir(other), "clone", bare, other)
	runWTGit(t, other, "checkout", "-b", "remote-only")
	runWTGit(t, other, "push", "origin", "remote-only")

	ok, err = RefExists(clone, "refs/heads/remote-only")
	if err != nil || ok {
		t.Fatalf("RefExists(remote-only) = (%v, %v), want (false, nil)", ok, err)
	}
	ok, err = RemoteBranchExists(ctx, clone, "origin", "remote-only")
	if err != nil || !ok {
		t.Fatalf("RemoteBranchExists(remote-only) = (%v, %v), want (true, nil)", ok, err)
	}
	ok, err = RemoteBranchExists(ctx, clone, "origin", "never-pushed")
	if err != nil || ok {
		t.Fatalf("RemoteBranchExists(never-pushed) = (%v, %v), want (false, nil)", ok, err)
	}

	// Fake git wrapper checks GIT_TERMINAL_PROMPT=0, closed stdin, and exit 128 classification.
	record := installFakeGitWrapper(t, `
stdin_state=open
if ! read -r _ 2>/dev/null; then stdin_state=closed; fi
printf 'prompt=%s stdin=%s args=%s\n' "$GIT_TERMINAL_PROMPT" "$stdin_state" "$*" >> "$RECORD"
for a in "$@"; do
  if [ "$a" = "ls-remote" ]; then
    echo "fatal: could not read from remote" >&2
    exit 128
  fi
done
exec "$REAL_GIT" "$@"
`)
	ok, err = RemoteBranchExists(ctx, clone, "origin", "remote-only")
	if err == nil || ok {
		t.Fatalf("RemoteBranchExists(exit 128) = (%v, %v), want (false, error)", ok, err)
	}
	if !strings.Contains(err.Error(), "could not read from remote") {
		t.Fatalf("unexpected error: %v", err)
	}
	logged, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	text := string(logged)
	if !strings.Contains(text, "prompt=0 stdin=closed ") {
		t.Fatalf("expected GIT_TERMINAL_PROMPT=0 and closed stdin, got: %q", text)
	}
	if !strings.Contains(text, "ls-remote --exit-code -- origin refs/heads/remote-only") {
		t.Fatalf("unexpected ls-remote args: %q", text)
	}
}

func TestWorktreeGit_WorktreeAddAndCheckout(t *testing.T) {
	bare, clone := initBareAndClone(t)
	firstHead := runWTGit(t, clone, "rev-parse", "HEAD")

	// Detached worktree add.
	mainWT := filepath.Join(t.TempDir(), "_main")
	if err := WorktreeAddDetached(clone, mainWT, "origin/main"); err != nil {
		t.Fatalf("WorktreeAddDetached: %v", err)
	}
	if got := runWTGit(t, mainWT, "rev-parse", "HEAD"); got != firstHead {
		t.Fatalf("_main HEAD = %s, want %s", got, firstHead)
	}
	if branch, err := CurrentBranch(mainWT); err != nil || branch != "" {
		t.Fatalf("_main CurrentBranch = (%q, %v), want (\"\", nil)", branch, err)
	}

	// Advance bare remote and fetch, then CheckoutDetached updates _main.
	other := filepath.Join(t.TempDir(), "other")
	runWTGit(t, filepath.Dir(other), "clone", bare, other)
	if err := os.WriteFile(filepath.Join(other, "a.txt"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runWTGit(t, other, "add", "a.txt")
	runWTGit(t, other, "commit", "-m", "second")
	runWTGit(t, other, "push", "origin", "main")
	secondHead := runWTGit(t, other, "rev-parse", "HEAD")

	if err := Fetch(context.Background(), clone, "origin"); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if err := CheckoutDetached(mainWT, "origin/main"); err != nil {
		t.Fatalf("CheckoutDetached: %v", err)
	}
	if got := runWTGit(t, mainWT, "rev-parse", "HEAD"); got != secondHead {
		t.Fatalf("updated _main HEAD = %s, want %s", got, secondHead)
	}

	// Branch worktree add with --no-track.
	featWT := filepath.Join(t.TempDir(), "feat-a")
	if err := WorktreeAddBranch(clone, "feat-a", featWT, "origin/main"); err != nil {
		t.Fatalf("WorktreeAddBranch: %v", err)
	}
	if branch, err := CurrentBranch(featWT); err != nil || branch != "feat-a" {
		t.Fatalf("featWT CurrentBranch = (%q, %v), want (\"feat-a\", nil)", branch, err)
	}
	// Verify no upstream is configured (--no-track).
	cmd := exec.Command("git", "-C", featWT, "rev-parse", "--abbrev-ref", "@{upstream}")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("expected no upstream on feat-a, got %q", strings.TrimSpace(string(out)))
	}
	// Verify clone stayed on main at firstHead.
	if got := runWTGit(t, clone, "branch", "--show-current"); got != "main" {
		t.Fatalf("clone branch = %q, want main", got)
	}
	if got := runWTGit(t, clone, "rev-parse", "HEAD"); got != firstHead {
		t.Fatalf("clone HEAD moved to %s, want %s", got, firstHead)
	}
}

func TestWorktreeGit_CurrentBranchAndDirtyTrackedCount(t *testing.T) {
	_, clone := initBareAndClone(t)

	// Clean branch.
	if branch, err := CurrentBranch(clone); err != nil || branch != "main" {
		t.Fatalf("CurrentBranch = (%q, %v), want (\"main\", nil)", branch, err)
	}
	if n, err := DirtyTrackedCount(clone); err != nil || n != 0 {
		t.Fatalf("DirtyTrackedCount(clean) = (%d, %v), want (0, nil)", n, err)
	}

	// Untracked file alone must yield 0.
	if err := os.WriteFile(filepath.Join(clone, "untracked.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n, err := DirtyTrackedCount(clone); err != nil || n != 0 {
		t.Fatalf("DirtyTrackedCount(untracked) = (%d, %v), want (0, nil)", n, err)
	}

	// Modify tracked file -> count 1.
	if err := os.WriteFile(filepath.Join(clone, "a.txt"), []byte("modified\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n, err := DirtyTrackedCount(clone); err != nil || n != 1 {
		t.Fatalf("DirtyTrackedCount(modified) = (%d, %v), want (1, nil)", n, err)
	}

	// Detached worktree returns empty branch.
	det := filepath.Join(t.TempDir(), "det")
	if err := WorktreeAddDetached(clone, det, "HEAD"); err != nil {
		t.Fatal(err)
	}
	if branch, err := CurrentBranch(det); err != nil || branch != "" {
		t.Fatalf("CurrentBranch(detached) = (%q, %v), want (\"\", nil)", branch, err)
	}

	// Verify both CurrentBranch and DirtyTrackedCount pass --no-optional-locks.
	record := installFakeGitWrapper(t, `printf '%s\n' "$*" >> "$RECORD"; exec "$REAL_GIT" "$@"`)
	if _, err := CurrentBranch(clone); err != nil {
		t.Fatal(err)
	}
	if _, err := DirtyTrackedCount(clone); err != nil {
		t.Fatal(err)
	}
	logged, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(logged)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 git calls, got %d:\n%s", len(lines), logged)
	}
	for i, l := range lines {
		if !strings.HasPrefix(l, "--no-optional-locks -C ") {
			t.Errorf("call %d missing --no-optional-locks: %q", i, l)
		}
	}
}
