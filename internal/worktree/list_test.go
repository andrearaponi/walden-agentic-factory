package worktree

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWorktree_R3_AC1_ListSortedOutputAndSkipNonGit(t *testing.T) {
	ctx := context.Background()
	_, checkout := makeRepoFixture(t, "main")

	// Place factory inside a git repo to also verify plain directories inside a
	// parent git repo are skipped by List.
	factory := t.TempDir()
	runGit(t, factory, "init", "-b", "main")

	if err := Main(ctx, MainOptions{Factory: factory, Repo: "app", Checkout: checkout}); err != nil {
		t.Fatalf("Main: %v", err)
	}
	if err := Add(ctx, AddOptions{Factory: factory, Repo: "app", Checkout: checkout, Feature: "feat-clean"}); err != nil {
		t.Fatalf("Add(clean): %v", err)
	}
	if err := Add(ctx, AddOptions{Factory: factory, Repo: "app", Checkout: checkout, Feature: "feat-dirty"}); err != nil {
		t.Fatalf("Add(dirty): %v", err)
	}
	if err := Add(ctx, AddOptions{Factory: factory, Repo: "beta", Checkout: checkout, Feature: "feat-b"}); err != nil {
		t.Fatalf("Add(beta): %v", err)
	}

	// Modify one tracked file and add one untracked file in feat-dirty.
	dirtyWT := filepath.Join(factory, "wt", "app", "feat-dirty")
	if err := os.WriteFile(filepath.Join(dirtyWT, "file.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirtyWT, "untracked.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Add non-git entries that must be skipped: plain dir, regular file, symlink.
	if err := os.MkdirAll(filepath.Join(factory, "wt", "app", "plain-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(factory, "wt", "app", "stray-file"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dirtyWT, filepath.Join(factory, "wt", "app", "sym-wt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(factory, "wt", "top-file"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := List(ListOptions{Factory: factory, Stdout: &out}); err != nil {
		t.Fatalf("List: %v", err)
	}

	short := runGit(t, checkout, "rev-parse", "--short", "HEAD")
	wantLines := []string{
		fmt.Sprintf("%-44s %-44s %s  %d uncommitted", "wt/app/_main", "(detached)", short, 0),
		fmt.Sprintf("%-44s %-44s %s  %d uncommitted", "wt/app/feat-clean", "feat-clean", short, 0),
		fmt.Sprintf("%-44s %-44s %s  %d uncommitted", "wt/app/feat-dirty", "feat-dirty", short, 1),
		fmt.Sprintf("%-44s %-44s %s  %d uncommitted", "wt/beta/feat-b", "feat-b", short, 0),
	}
	want := strings.Join(wantLines, "\n") + "\n"
	if out.String() != want {
		t.Fatalf("List output:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestWorktree_R3_AC2_ListEmptyOrMissingWT(t *testing.T) {
	// Missing wt/ directory.
	factory1 := t.TempDir()
	var out1 bytes.Buffer
	if err := List(ListOptions{Factory: factory1, Stdout: &out1}); err != nil {
		t.Fatalf("List(no wt/): %v", err)
	}
	if out1.Len() != 0 {
		t.Fatalf("List(no wt/) stdout = %q, want empty", out1.String())
	}

	// Empty / non-git folders under wt/.
	factory2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(factory2, "wt", "app", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out2 bytes.Buffer
	if err := List(ListOptions{Factory: factory2, Stdout: &out2}); err != nil {
		t.Fatalf("List(empty wt/): %v", err)
	}
	if out2.Len() != 0 {
		t.Fatalf("List(empty wt/) stdout = %q, want empty", out2.String())
	}

	// Missing factory folder still refused.
	missing := filepath.Join(t.TempDir(), "missing-factory")
	if err := List(ListOptions{Factory: missing, Stdout: &out2}); err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatalf("List(missing) err = %v, want error naming %s", err, missing)
	}
}

func TestWorktree_R3_AC3_LockFreeReadOnlyAndNoOptionalLocks(t *testing.T) {
	ctx := context.Background()
	_, checkout := makeRepoFixture(t, "main")
	factory := t.TempDir()

	// Enable telemetry in factory.env; worktree must never write spool records.
	writeFactoryEnv(t, factory, "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318\n")

	// Create board/ content to verify it stays untouched.
	boardDir := filepath.Join(factory, "board")
	if err := os.MkdirAll(boardDir, 0o755); err != nil {
		t.Fatal(err)
	}
	boardFile := filepath.Join(boardDir, "STATUS.md")
	if err := os.WriteFile(boardFile, []byte("untouched\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Hold an exclusive flock on state/events.lock for the entire test.
	stateDir := filepath.Join(factory, "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lockFile, err := os.OpenFile(filepath.Join(stateDir, "events.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lockFile.Close()
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("flock state/events.lock: %v", err)
	}
	defer syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)

	// All four worktree operations must succeed while events.lock is held.
	if err := Main(ctx, MainOptions{Factory: factory, Repo: "app", Checkout: checkout}); err != nil {
		t.Fatalf("Main while locked: %v", err)
	}
	if err := Add(ctx, AddOptions{Factory: factory, Repo: "app", Checkout: checkout, Feature: "feat-a"}); err != nil {
		t.Fatalf("Add while locked: %v", err)
	}
	if err := Integration(ctx, IntegrationOptions{Factory: factory, Repo: "app", Checkout: checkout}); err != nil {
		t.Fatalf("Integration while locked: %v", err)
	}

	// Verify linked worktree index mtime stays unchanged across List even when
	// a clean tracked file is touched (which would refresh the index without
	// --no-optional-locks).
	wtDir := filepath.Join(factory, "wt", "app", "feat-a")
	cmd := exec.Command("git", "--no-optional-locks", "-C", wtDir, "rev-parse", "--git-path", "index")
	idxOut, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("rev-parse --git-path index: %v\n%s", err, idxOut)
	}
	idxPath := strings.TrimSpace(string(idxOut))
	if !filepath.IsAbs(idxPath) {
		idxPath = filepath.Join(wtDir, idxPath)
	}
	oldTime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(idxPath, oldTime, oldTime); err != nil {
		t.Fatalf("Chtimes(index): %v", err)
	}
	// Touch a clean tracked file to a current timestamp so a locking git status would rewrite index.
	now := time.Now()
	if err := os.Chtimes(filepath.Join(wtDir, "file.txt"), now, now); err != nil {
		t.Fatalf("Chtimes(file.txt): %v", err)
	}

	var out bytes.Buffer
	if err := List(ListOptions{Factory: factory, Stdout: &out}); err != nil {
		t.Fatalf("List while locked: %v", err)
	}
	idxInfo, err := os.Stat(idxPath)
	if err != nil {
		t.Fatalf("Stat(index): %v", err)
	}
	if !idxInfo.ModTime().Equal(oldTime) {
		t.Fatalf("index mtime changed from %v to %v (List did not preserve --no-optional-locks)", oldTime, idxInfo.ModTime())
	}

	// Verify board/ and state/telemetry/ were not modified or created.
	if data, err := os.ReadFile(boardFile); err != nil || string(data) != "untouched\n" {
		t.Fatalf("board/STATUS.md modified: %q, %v", string(data), err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry/ should not exist after worktree operations")
	}

	// Verify via fake git shim that every git invocation by List passes --no-optional-locks.
	record := installFakeGitShim(t, `printf '%s\n' "$*" >> "$RECORD"; exec "$REAL_GIT" "$@"`)
	out.Reset()
	if err := List(ListOptions{Factory: factory, Stdout: &out}); err != nil {
		t.Fatalf("List under git shim: %v", err)
	}
	logged, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(logged)), "\n")
	if len(lines) == 0 {
		t.Fatalf("expected git invocations from List")
	}
	for i, l := range lines {
		if !strings.HasPrefix(l, "--no-optional-locks ") {
			t.Errorf("List git call %d missing --no-optional-locks: %q", i, l)
		}
	}
}
