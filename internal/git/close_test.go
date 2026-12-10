package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_TERMINAL_PROMPT=0",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func makeBareAndClone(t *testing.T) (bare, clone string) {
	t.Helper()
	root := t.TempDir()
	bare = filepath.Join(root, "remote.git")
	clone = filepath.Join(root, "checkout")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, bare, "init", "--bare", "-b", "main")
	runTestGit(t, root, "clone", bare, clone)
	if err := os.WriteFile(filepath.Join(clone, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, clone, "add", "a.txt")
	runTestGit(t, clone, "commit", "-m", "init")
	runTestGit(t, clone, "push", "-u", "origin", "main")
	runTestGit(t, clone, "remote", "set-head", "origin", "main")
	return bare, clone
}

func TestCloseGit_Fetch(t *testing.T) {
	// 1. Real local bare remote fetch updates origin/main.
	bare, clone := makeBareAndClone(t)
	other := filepath.Join(t.TempDir(), "other")
	runTestGit(t, filepath.Dir(other), "clone", bare, other)
	if err := os.WriteFile(filepath.Join(other, "b.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, other, "add", "b.txt")
	runTestGit(t, other, "commit", "-m", "second")
	runTestGit(t, other, "push", "origin", "main")
	wantTip := runTestGit(t, other, "rev-parse", "HEAD")

	if err := Fetch(context.Background(), clone, "origin"); err != nil {
		t.Fatalf("Fetch(origin): %v", err)
	}
	gotTip, err := Resolve(clone, "origin/main")
	if err != nil || gotTip != wantTip {
		t.Fatalf("origin/main after fetch = (%q, %v), want %q", gotTip, err, wantTip)
	}

	// 2. Failing remote returns an error.
	if err := Fetch(context.Background(), clone, "no-such-remote"); err == nil {
		t.Fatal("expected error for missing remote")
	}

	// 3. Fake git verifies GIT_TERMINAL_PROMPT=0, closed stdin, args `-q -- origin`,
	// and process-group kill on context cancellation.
	fakeBin := t.TempDir()
	recordFile := filepath.Join(t.TempDir(), "record.txt")
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	readyFile := filepath.Join(t.TempDir(), "ready")

	fakeGit := "#!/bin/sh\n" +
		"{\n" +
		"  printf 'ARGS=%s\\n' \"$*\"\n" +
		"  printf 'PROMPT=%s\\n' \"$GIT_TERMINAL_PROMPT\"\n" +
		"  if read -r line; then printf 'STDIN=%s\\n' \"$line\"; else printf 'STDIN=EOF\\n'; fi\n" +
		"} > '" + recordFile + "'\n" +
		"if [ \"$3\" = \"fetch\" ] && [ \"$6\" = \"hang\" ]; then\n" +
		"  sleep 60 &\n" +
		"  echo $! > '" + pidFile + "'\n" +
		"  : > '" + readyFile + "'\n" +
		"  wait\n" +
		"fi\n"
	if err := os.WriteFile(filepath.Join(fakeBin, "git"), []byte(fakeGit), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := Fetch(context.Background(), clone, "origin"); err != nil {
		t.Fatalf("fake git fetch origin: %v", err)
	}
	recBytes, err := os.ReadFile(recordFile)
	if err != nil {
		t.Fatal(err)
	}
	rec := string(recBytes)
	if !strings.Contains(rec, "ARGS=-C "+clone+" fetch -q -- origin\n") {
		t.Fatalf("unexpected git args:\n%s", rec)
	}
	if !strings.Contains(rec, "PROMPT=0\n") {
		t.Fatalf("missing GIT_TERMINAL_PROMPT=0:\n%s", rec)
	}
	if !strings.Contains(rec, "STDIN=EOF\n") {
		t.Fatalf("stdin not closed:\n%s", rec)
	}

	// Context cancellation kills the whole process group (fake git + background sleep).
	ctx, cancel := context.WithCancel(context.Background())
	doneCh := make(chan error, 1)
	go func() {
		doneCh <- Fetch(ctx, clone, "hang")
	}()

	deadline := time.After(5 * time.Second) // clock-bound
	for {
		if _, err := os.Stat(readyFile); err == nil {
			break
		}
		select {
		case <-deadline:
			cancel()
			t.Fatal("timed out waiting for fake git child to start")
		case <-time.After(10 * time.Millisecond):
		}
	}
	pidBytes, err := os.ReadFile(pidFile)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	childPID, err := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
	if err != nil || childPID <= 0 {
		cancel()
		t.Fatalf("bad child pid %q", string(pidBytes))
	}

	cancel()
	select {
	case err := <-doneCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Fetch after cancel = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("Fetch did not return after context cancellation")
	}

	// Verify the grandchild sleep was killed with the process group.
	killDeadline := time.After(2 * time.Second) // clock-bound
	for {
		if err := syscall.Kill(childPID, 0); errors.Is(err, syscall.ESRCH) {
			break
		}
		select {
		case <-killDeadline:
			t.Fatalf("background child pid %d still alive after Fetch cancel", childPID)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestCloseGit_WorktreeListAndSymbolicRef(t *testing.T) {
	_, clone := makeBareAndClone(t)
	wt := filepath.Join(t.TempDir(), "wt-feat")
	runTestGit(t, clone, "worktree", "add", "-b", "feat-x", wt, "origin/main")

	paths, err := WorktreeList(wt)
	if err != nil {
		t.Fatalf("WorktreeList: %v", err)
	}
	if len(paths) != 2 {
		t.Fatalf("WorktreeList len = %d (%v), want 2", len(paths), paths)
	}
	realClone, _ := filepath.EvalSymlinks(clone)
	realWT, _ := filepath.EvalSymlinks(wt)
	real0, _ := filepath.EvalSymlinks(paths[0])
	real1, _ := filepath.EvalSymlinks(paths[1])
	if real0 != realClone || real1 != realWT {
		t.Fatalf("WorktreeList = [%q, %q], want [%q, %q]", real0, real1, realClone, realWT)
	}

	br, err := SymbolicRefShort(wt, "HEAD")
	if err != nil || br != "feat-x" {
		t.Fatalf("SymbolicRefShort(HEAD) = (%q, %v), want feat-x", br, err)
	}
	base, err := SymbolicRefShort(wt, "refs/remotes/origin/HEAD")
	if err != nil || base != "origin/main" {
		t.Fatalf("SymbolicRefShort(origin/HEAD) = (%q, %v), want origin/main", base, err)
	}

	// Detached HEAD -> ErrNotFound.
	runTestGit(t, wt, "checkout", "--detach", "HEAD")
	if _, err := SymbolicRefShort(wt, "HEAD"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("detached HEAD err = %v, want ErrNotFound", err)
	}

	// Missing remote HEAD -> ErrNotFound.
	runTestGit(t, clone, "remote", "set-head", "origin", "--delete")
	if _, err := SymbolicRefShort(wt, "refs/remotes/origin/HEAD"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted origin/HEAD err = %v, want ErrNotFound", err)
	}
}

func TestCloseGit_StatusWithUntracked(t *testing.T) {
	_, clone := makeBareAndClone(t)
	// Override repo config to hide untracked files; StatusWithUntracked must still show them.
	runTestGit(t, clone, "config", "status.showUntrackedFiles", "no")
	if err := os.WriteFile(filepath.Join(clone, ".gitignore"), []byte("*.ignored\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, clone, "add", ".gitignore")
	runTestGit(t, clone, "commit", "-m", "gitignore")

	if err := os.WriteFile(filepath.Join(clone, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, "untracked.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, "cache.ignored"), []byte("tmp\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	lines, err := StatusWithUntracked(clone, false)
	if err != nil {
		t.Fatalf("StatusWithUntracked(false): %v", err)
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, " M a.txt") || !strings.Contains(joined, "?? untracked.txt") {
		t.Fatalf("expected leading columns preserved for modified and untracked:\n%q", joined)
	}
	if strings.Contains(joined, "cache.ignored") {
		t.Fatalf("unexpected ignored file when ignored=false:\n%q", joined)
	}

	ignLines, err := StatusWithUntracked(clone, true)
	if err != nil {
		t.Fatalf("StatusWithUntracked(true): %v", err)
	}
	ignJoined := strings.Join(ignLines, "\n")
	if !strings.Contains(ignJoined, "!! cache.ignored") {
		t.Fatalf("missing ignored entry when ignored=true:\n%q", ignJoined)
	}
}

func TestCloseGit_AheadAndOverlooked(t *testing.T) {
	_, clone := makeBareAndClone(t)
	if err := os.WriteFile(filepath.Join(clone, "b.txt"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, clone, "add", "b.txt")
	runTestGit(t, clone, "commit", "-m", "add b")
	runTestGit(t, clone, "push", "origin", "main")

	n, err := AheadCount(clone, "origin/main")
	if err != nil || n != 0 {
		t.Fatalf("AheadCount at base = (%d, %v), want 0", n, err)
	}
	for i := 1; i <= 2; i++ {
		if err := os.WriteFile(filepath.Join(clone, "a.txt"), []byte(strconv.Itoa(i)+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runTestGit(t, clone, "commit", "-am", "c"+strconv.Itoa(i))
	}
	n, err = AheadCount(clone, "origin/main")
	if err != nil || n != 2 {
		t.Fatalf("AheadCount ahead 2 = (%d, %v), want 2", n, err)
	}

	ov, err := OverlookedCount(clone)
	if err != nil || ov != 0 {
		t.Fatalf("initial OverlookedCount = (%d, %v), want 0", ov, err)
	}
	runTestGit(t, clone, "update-index", "--skip-worktree", "a.txt")
	ov, err = OverlookedCount(clone)
	if err != nil || ov != 1 {
		t.Fatalf("skip-worktree OverlookedCount = (%d, %v), want 1", ov, err)
	}
	runTestGit(t, clone, "update-index", "--assume-unchanged", "b.txt")
	ov, err = OverlookedCount(clone)
	if err != nil || ov != 2 {
		t.Fatalf("skip-worktree+assume-unchanged OverlookedCount = (%d, %v), want 2", ov, err)
	}
}

func TestCloseGit_WorktreeRemoveAndDeleteBranch(t *testing.T) {
	_, clone := makeBareAndClone(t)
	wt := filepath.Join(t.TempDir(), "wt-del")
	runTestGit(t, clone, "worktree", "add", "-b", "del-branch", wt, "origin/main")

	// Locked worktree must be refused (never --force).
	runTestGit(t, clone, "worktree", "lock", wt)
	if err := WorktreeRemove(clone, wt); err == nil {
		t.Fatal("expected WorktreeRemove to refuse locked worktree")
	}
	if _, err := os.Stat(wt); err != nil {
		t.Fatalf("locked worktree disappeared: %v", err)
	}

	// Dirty/untracked worktree must be refused (proves --force is never passed,
	// since single --force deletes dirty worktrees while still refusing locked ones).
	dirtyWT := filepath.Join(t.TempDir(), "wt-dirty")
	runTestGit(t, clone, "worktree", "add", "-b", "dirty-branch", dirtyWT, "origin/main")
	if err := os.WriteFile(filepath.Join(dirtyWT, "untracked.txt"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WorktreeRemove(clone, dirtyWT); err == nil {
		t.Fatal("expected WorktreeRemove to refuse dirty/untracked worktree without --force")
	}
	if _, err := os.Stat(dirtyWT); err != nil {
		t.Fatalf("dirty worktree disappeared: %v", err)
	}

	// Unlock -> WorktreeRemove succeeds -> DeleteBranch removes del-branch.
	runTestGit(t, clone, "worktree", "unlock", wt)
	if err := WorktreeRemove(clone, wt); err != nil {
		t.Fatalf("WorktreeRemove(unlocked): %v", err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("removed worktree still exists: %v", err)
	}
	if err := DeleteBranch(clone, "del-branch"); err != nil {
		t.Fatalf("DeleteBranch: %v", err)
	}
	if _, err := Resolve(clone, "refs/heads/del-branch"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted branch still resolves: %v", err)
	}
}
