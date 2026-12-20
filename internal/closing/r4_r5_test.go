package closing

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func setupDeliveredWorktree(t *testing.T, roundName, repo, wtName string) (*testFixture, string, string) {
	t.Helper()
	f := newTestFixture(t, roundName)
	_, checkout := makeBareAndCheckout(t, repo)
	wtPath := filepath.Join(f.dir, "wt", repo, wtName)
	addWorktree(t, checkout, wtPath, wtName, "origin/main")
	eb := newEvBuilder(t, f.dir)
	eb.addItem("B1", repo, wtName)
	eb.markDelivered("B1", repo, wtName)
	return f, checkout, wtPath
}

func TestClose_R4_AC1_TwoRunRemovalWhenUnchanged(t *testing.T) {
	f, _, wtPath := setupDeliveredWorktree(t, "wf-r4-ac1", "api", "feat-b")

	// Run 1: lists wt/api/feat-b in state/close.list, does not remove.
	var stdout, stderr bytes.Buffer
	res1, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run 1: %v", err)
	}
	if res1.Unneeded != 1 || res1.Removed != 0 {
		t.Fatalf("Run 1 counts = (%d, %d), want (1, 0)", res1.Unneeded, res1.Removed)
	}
	if _, err := os.Stat(wtPath); err != nil {
		t.Fatalf("Run 1 removed worktree prematurely: %v", err)
	}

	// Run 2: --remove-merged removes confirmed worktree.
	stdout.Reset()
	opts2 := f.defaultOpts(&stdout, &stderr)
	opts2.RemoveMerged = true
	res2, err := Run(context.Background(), f.dir, opts2)
	if err != nil {
		t.Fatalf("Run 2: %v", err)
	}
	if res2.Removed != 1 || res2.Unneeded != 0 {
		t.Fatalf("Run 2 counts = (unneeded=%d, removed=%d), want (0, 1)\nstdout:\n%s", res2.Unneeded, res2.Removed, stdout.String())
	}
	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Fatalf("wtPath still exists after Run 2: %v", err)
	}
}

func TestClose_R4_AC2_NewOrChangedWorktreeStaysAndRelists(t *testing.T) {
	f, checkout, wtPath := setupDeliveredWorktree(t, "wf-r4-ac2", "api", "feat-b")
	writeTestFile(t, filepath.Join(checkout, ".gitignore"), "*.tmp\n")
	runGit(t, checkout, "add", ".gitignore")
	runGit(t, checkout, "commit", "-m", "gitignore")
	runGit(t, checkout, "push", "origin", "main")
	runGit(t, wtPath, "pull", "--ff-only", "origin", "main")

	// 1. Newly unneeded (never listed before): --remove-merged leaves it on disk and lists it.
	var stdout, stderr bytes.Buffer
	opts := f.defaultOpts(&stdout, &stderr)
	opts.RemoveMerged = true
	res1, err := Run(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Run 1: %v", err)
	}
	if res1.Removed != 0 || res1.Unneeded != 1 || !strings.Contains(stdout.String(), "not on the list of the run before") {
		t.Fatalf("Run 1: removed=%d unneeded=%d\nstdout:\n%s", res1.Removed, res1.Unneeded, stdout.String())
	}

	// 2. Ignored file changes since previous list -> stays and relists.
	writeTestFile(t, filepath.Join(wtPath, "new.tmp"), "ignored\n")
	stdout.Reset()
	res2, err := Run(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Run 2: %v", err)
	}
	if res2.Removed != 0 || res2.Unneeded != 1 || !strings.Contains(stdout.String(), "changed since") {
		t.Fatalf("Run 2 (ignored changed): removed=%d unneeded=%d\nstdout:\n%s", res2.Removed, res2.Unneeded, stdout.String())
	}
	if _, err := os.Stat(wtPath); err != nil {
		t.Fatalf("worktree removed despite ignored change: %v", err)
	}

	// 3. HEAD changes (fast-forward merged commit) -> stays and relists.
	writeTestFile(t, filepath.Join(checkout, "f.txt"), "v2\n")
	runGit(t, checkout, "commit", "-am", "v2")
	runGit(t, checkout, "push", "origin", "main")
	runGit(t, wtPath, "pull", "--ff-only", "origin", "main")
	stdout.Reset()
	res3, err := Run(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Run 3: %v", err)
	}
	if res3.Removed != 0 || res3.Unneeded != 1 || !strings.Contains(stdout.String(), "changed since") {
		t.Fatalf("Run 3 (HEAD changed): removed=%d unneeded=%d\nstdout:\n%s", res3.Removed, res3.Unneeded, stdout.String())
	}

	// 4. Following run with no changes -> removed!
	stdout.Reset()
	res4, err := Run(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Run 4: %v", err)
	}
	if res4.Removed != 1 || res4.Unneeded != 0 {
		t.Fatalf("Run 4: removed=%d unneeded=%d\nstdout:\n%s", res4.Removed, res4.Unneeded, stdout.String())
	}
	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Fatalf("worktree not removed on Run 4: %v", err)
	}
}

func TestClose_R4_AC3_UnreadableLogBlocksRemovalCutLineAllows(t *testing.T) {
	f, _, wtPath := setupDeliveredWorktree(t, "wf-r4-ac3", "api", "feat-b")
	// Run 1 populates state/close.list with valid log.
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("Run 1: %v", err)
	}
	logPath := filepath.Join(f.dir, "board", "events.jsonl")
	validLog := readTestFile(t, logPath)

	optsRM := f.defaultOpts(&stdout, &stderr)
	optsRM.RemoveMerged = true

	// 1. Missing board/events.jsonl -> removes 0, still closes.
	if err := os.Remove(logPath); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	res, err := Run(context.Background(), f.dir, optsRM)
	if err != nil || res.Removed != 0 || !strings.Contains(stdout.String(), "nothing was removed: board/events.jsonl could not be read") {
		t.Fatalf("missing log: err=%v removed=%d\nstdout:\n%s", err, res.Removed, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(f.dir, "state", "closed")); err != nil {
		t.Fatal("missing log still must write state/closed")
	}

	// 2. Empty board/events.jsonl -> removes 0.
	writeTestFile(t, logPath, "")
	stdout.Reset()
	res, err = Run(context.Background(), f.dir, optsRM)
	if err != nil || res.Removed != 0 || !strings.Contains(stdout.String(), "board/events.jsonl is empty") {
		t.Fatalf("empty log: err=%v removed=%d\nstdout:\n%s", err, res.Removed, stdout.String())
	}

	// 3. Corrupt complete line -> removes 0, names factory log verify.
	writeTestFile(t, logPath, validLog+"{corrupt json line\n")
	stdout.Reset()
	res, err = Run(context.Background(), f.dir, optsRM)
	if err != nil || res.Removed != 0 || !strings.Contains(stdout.String(), "factory log verify") {
		t.Fatalf("corrupt log: err=%v removed=%d\nstdout:\n%s", err, res.Removed, stdout.String())
	}
	if _, err := os.Stat(wtPath); err != nil {
		t.Fatal("worktree should still exist after corrupt log")
	}

	// 4. Valid log + trailing cut line (no newline) -> allows removal!
	writeTestFile(t, logPath, validLog+`{"seq":99,"at":"2026-12-09`)
	stdout.Reset()
	res, err = Run(context.Background(), f.dir, optsRM)
	if err != nil || res.Removed != 1 {
		t.Fatalf("cut-line log: err=%v removed=%d\nstdout:\n%s", err, res.Removed, stdout.String())
	}
	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Fatal("worktree should have been removed with trailing cut line")
	}
}

func TestClose_R4_AC4_HerdrUnavailableOrTimeoutBlocksRemoval(t *testing.T) {
	f, _, wtPath := setupDeliveredWorktree(t, "wf-r4-ac4", "api", "feat-b")
	writeTestFile(t, filepath.Join(f.dir, "team.tsv"), "t-impl\timplementer\tpi\nt-rev\treviewer\tpi\n")
	team := herdrtest.RegisterTeam(t, f.dir, nil)

	// Run 1: list worktree.
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("Run 1: %v", err)
	}

	// Case 1: missing Core.
	stdout.Reset()
	opts := f.defaultOpts(&stdout, &stderr)
	opts.RemoveMerged = true

	fake := team.Core
	fake.Before = func(context.Context, herdrtest.Request) error { return os.ErrNotExist }
	opts.Herdr = fake
	res, err := Run(context.Background(), f.dir, opts)
	if err != nil || res.Removed != 0 {
		t.Fatalf("outside Herdr: err=%v removed=%d", err, res.Removed)
	}
	if !strings.Contains(stdout.String(), "t-impl, t-rev") || !strings.Contains(stdout.String(), "Herdr could not be asked") {
		t.Fatalf("outside Herdr stdout:\n%s", stdout.String())
	}
	if len(fake.Calls()) != 1 || fake.Calls()[0].Method != "hello" {
		t.Fatal("expected one failed open", fake.Calls())
	}

	// Case 2: failing fake Herdr.
	stdout.Reset()

	fake.Before = func(context.Context, herdrtest.Request) error { return errors.New("failed") }
	res, err = Run(context.Background(), f.dir, opts)
	if err != nil || res.Removed != 0 || !strings.Contains(stdout.String(), "t-impl, t-rev") {
		t.Fatalf("failing Herdr: err=%v removed=%d\nstdout:\n%s", err, res.Removed, stdout.String())
	}

	// Case 3: hanging Herdr past 20s on clocktest.Clock.
	clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	stdout.Reset()
	optsTimeout := f.defaultOpts(&stdout, &stderr)
	optsTimeout.RemoveMerged = true

	fake.Before = func(ctx context.Context, _ herdrtest.Request) error { <-ctx.Done(); return ctx.Err() }
	optsTimeout.Herdr = fake
	optsTimeout.Now = clk.Now
	optsTimeout.After = clk.After
	optsTimeout.Fetch = func(_ context.Context, _, _ string) error { return nil }

	type runOut struct {
		res *Result
		err error
	}
	doneCh := make(chan runOut, 1)
	go func() {
		r, e := Run(context.Background(), f.dir, optsTimeout)
		doneCh <- runOut{res: r, err: e}
	}()
	clk.BlockUntil(1)
	clk.Advance(20 * time.Second) // clock-bound
	got := <-doneCh
	if got.err != nil || got.res.Removed != 0 {
		t.Fatalf("hanging Herdr: err=%v removed=%v", got.err, got.res)
	}
	if !strings.Contains(stdout.String(), "t-impl, t-rev") || !strings.Contains(stdout.String(), "Herdr could not be asked") {
		t.Fatalf("hanging Herdr stdout:\n%s", stdout.String())
	}
	if _, err := os.Stat(wtPath); err != nil {
		t.Fatalf("worktree removed despite Herdr failure: %v", err)
	}
}

func TestClose_R4_AC5_RunningRecordedAgentBlocksRemoval(t *testing.T) {
	f, _, wtPath := setupDeliveredWorktree(t, "wf-r4-ac5", "api", "feat-b")
	writeTestFile(t, filepath.Join(f.dir, "team.tsv"), "t-impl\timplementer\tpi\nt-rev\treviewer\tpi\n")
	team := herdrtest.RegisterTeam(t, f.dir, nil)

	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("Run 1: %v", err)
	}

	stdout.Reset()
	opts := f.defaultOpts(&stdout, &stderr)
	opts.RemoveMerged = true

	opts.Herdr = herdrtest.NewCore("one", team.Records["t-impl"], herdr.Terminal{Name: "t-rev", Address: "t9", State: "live"}, herdr.Terminal{Name: "other-factory", Address: "t8", State: "live"})
	res, err := Run(context.Background(), f.dir, opts)
	if err != nil || res.Removed != 0 {
		t.Fatalf("running agent: err=%v removed=%d", err, res.Removed)
	}
	out := stdout.String()
	if !strings.Contains(out, "agents of this factory are running (t-impl)") || !strings.Contains(out, "bin/factory agents remove") {
		t.Fatalf("unexpected stdout:\n%s", out)
	}
	if strings.Contains(out, "t-rev") || strings.Contains(out, "other-factory") {
		t.Fatalf("foreign/unrecorded agents should not be named:\n%s", out)
	}
	if _, err := os.Stat(wtPath); err != nil {
		t.Fatal("worktree should not be removed while recorded agent runs")
	}
}

func TestClose_R4_AC6_NoMatchingRunningAgentOrEmptyPanesPermitsRemoval(t *testing.T) {
	// Case 1: Herdr lists only foreign pane and unrecorded agent -> removes worktree.
	f1, _, wt1 := setupDeliveredWorktree(t, "wf-r4-ac6-a", "api", "feat-b")
	herdrtest.RegisterTeam(t, f1.dir, map[string]string{"wf-impl": "t1"})
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f1.dir, f1.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("f1 Run 1: %v", err)
	}
	stdout.Reset()
	opts1 := f1.defaultOpts(&stdout, &stderr)
	opts1.RemoveMerged = true

	opts1.Herdr = herdrtest.NewCore("one", herdr.Terminal{Name: "wf-impl", Address: "t9", State: "live"}, herdr.Terminal{Name: "other-factory", Address: "t8", State: "live"})
	res1, err := Run(context.Background(), f1.dir, opts1)
	if err != nil || res1.Removed != 1 {
		t.Fatalf("f1 Run 2: err=%v removed=%d\nstdout:\n%s", err, res1.Removed, stdout.String())
	}
	if _, err := os.Stat(wt1); !os.IsNotExist(err) {
		t.Fatal("wt1 should have been removed")
	}

	// Case 2: no registrations outside Herdr -> removes worktree with 0 Herdr calls.
	f2, _, wt2 := setupDeliveredWorktree(t, "wf-r4-ac6-b", "api", "feat-b")
	fake := herdrtest.NewCore("one")
	stdout.Reset()
	opts2 := f2.defaultOpts(&stdout, &stderr)

	opts2.Herdr = fake
	if _, err := Run(context.Background(), f2.dir, opts2); err != nil {
		t.Fatalf("f2 Run 1: %v", err)
	}
	stdout.Reset()
	opts2.RemoveMerged = true
	res2, err := Run(context.Background(), f2.dir, opts2)
	if err != nil || res2.Removed != 1 {
		t.Fatalf("f2 Run 2: err=%v removed=%d\nstdout:\n%s", err, res2.Removed, stdout.String())
	}
	if len(fake.Calls()) != 0 {
		t.Fatalf("expected 0 Herdr calls with no registrations, got %v", fake.Calls())
	}
	if _, err := os.Stat(wt2); !os.IsNotExist(err) {
		t.Fatal("wt2 should have been removed")
	}
}

func TestClose_R4_AC7_PermissionCheckStuckDirsAndSymlinks(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("chmod permission check requires non-root user")
	}
	f, checkout, wtPath := setupDeliveredWorktree(t, "wf-r4-ac7", "api", "feat-b")
	writeTestFile(t, filepath.Join(checkout, ".gitignore"), "ignored-dir/\nempty-ro/\next-link\n")
	runGit(t, checkout, "add", ".gitignore")
	runGit(t, checkout, "commit", "-m", "gitignore")
	runGit(t, checkout, "push", "origin", "main")
	runGit(t, wtPath, "pull", "--ff-only", "origin", "main")

	// External read-only directory pointed to by a symlink inside wtPath.
	extDir := filepath.Join(t.TempDir(), "ext-ro")
	writeTestFile(t, filepath.Join(extDir, "keep.txt"), "precious\n")
	if err := os.Chmod(extDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(extDir, 0o755) })
	if err := os.Symlink(extDir, filepath.Join(wtPath, "ext-link")); err != nil {
		t.Fatal(err)
	}

	// Empty read-only subdirectory (555) -> must be allowed once other blockers clear.
	emptyRO := filepath.Join(wtPath, "empty-ro")
	if err := os.MkdirAll(emptyRO, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(emptyRO, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(emptyRO, 0o755) })

	// Subdir that will be chmod 000 (set before Run 1 so Run 1 lists it as-is and Run 2 hits stuck(wtPath)).
	blockedSub := filepath.Join(wtPath, "ignored-dir")
	writeTestFile(t, filepath.Join(blockedSub, "inside.txt"), "x\n")
	if err := os.Chmod(blockedSub, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(blockedSub, 0o755) })

	// Run 1: list worktree while ignored-dir is 000.
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("Run 1: %v", err)
	}

	// Subcase 1: --remove-merged hits stuck(wtPath) on 000 subdir -> stays registered, reports feat-b/ignored-dir, stays in close.list.
	stdout.Reset()
	optsRM := f.defaultOpts(&stdout, &stderr)
	optsRM.RemoveMerged = true
	res1, err := Run(context.Background(), f.dir, optsRM)
	if err != nil || res1.Removed != 0 {
		t.Fatalf("000 subdir: err=%v removed=%d\nstdout:\n%s", err, res1.Removed, stdout.String())
	}
	if !strings.Contains(stdout.String(), "the folder feat-b/ignored-dir cannot be emptied by this user: nothing of it was removed") {
		t.Fatalf("000 subdir missing expected message:\n%s", stdout.String())
	}
	if !strings.Contains(readTestFile(t, filepath.Join(f.dir, "state", "close.list")), "wt/api/feat-b\t") {
		t.Fatal("failed removal must stay in state/close.list")
	}

	// Restore blockedSub to 755 and re-list so close.list reflects readable ignored-dir.
	if err := os.Chmod(blockedSub, 0o755); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("re-list Run: %v", err)
	}

	// Subcase 2: chmod 555 on worktree root -> stays registered, reports feat-b, stays in close.list.
	if err := os.Chmod(wtPath, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(wtPath, 0o755) })
	stdout.Reset()
	res2, err := Run(context.Background(), f.dir, optsRM)
	if err != nil || res2.Removed != 0 {
		t.Fatalf("555 root: err=%v removed=%d\nstdout:\n%s", err, res2.Removed, stdout.String())
	}
	if !strings.Contains(stdout.String(), "the folder feat-b cannot be emptied by this user: nothing of it was removed") {
		t.Fatalf("555 root missing expected message:\n%s", stdout.String())
	}
	if listed, err := git.WorktreeList(checkout); err != nil || len(listed) != 2 {
		t.Fatalf("worktree was unregistered despite stuck root: %v, %v", listed, err)
	}

	// Subcase 3: restore wtPath to 755 (keeping empty-ro at 555 and ext-link to 555 extDir) -> removed cleanly!
	if err := os.Chmod(wtPath, 0o755); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	res3, err := Run(context.Background(), f.dir, optsRM)
	if err != nil || res3.Removed != 1 {
		t.Fatalf("writable removal: err=%v removed=%d\nstdout:\n%s", err, res3.Removed, stdout.String())
	}
	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Fatalf("wtPath still exists: %v", err)
	}
	if got := readTestFile(t, filepath.Join(extDir, "keep.txt")); got != "precious\n" {
		t.Fatalf("external symlink target altered: %q", got)
	}
}

func TestClose_R4_AC8_WorktreeRemoveWithoutForce(t *testing.T) {
	f, checkout, wtLocked := setupDeliveredWorktree(t, "wf-r4-ac8", "api", "feat-locked")
	wtNormal := filepath.Join(f.dir, "wt", "api", "feat-normal")
	addWorktree(t, checkout, wtNormal, "feat-normal", "origin/main")
	runGit(t, checkout, "worktree", "lock", wtLocked)

	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("Run 1: %v", err)
	}

	stdout.Reset()
	optsRM := f.defaultOpts(&stdout, &stderr)
	optsRM.RemoveMerged = true
	res, err := Run(context.Background(), f.dir, optsRM)
	if err != nil {
		t.Fatalf("Run 2: %v", err)
	}
	if res.Removed != 1 || res.Unneeded != 1 {
		t.Fatalf("counts = (unneeded=%d, removed=%d), want (1, 1)\nstdout:\n%s", res.Unneeded, res.Removed, stdout.String())
	}
	if _, err := os.Stat(wtNormal); !os.IsNotExist(err) {
		t.Fatal("normal worktree was not removed")
	}
	if _, err := os.Stat(wtLocked); err != nil {
		t.Fatal("locked worktree must not be force-removed")
	}
	if !strings.Contains(readTestFile(t, filepath.Join(f.dir, "state", "close.list")), "wt/api/feat-locked\t") {
		t.Fatal("locked worktree must stay in state/close.list")
	}
}

func TestClose_R4_AC9_HalfwayRemovalVsCleanRefusal(t *testing.T) {
	// Case 1: locked worktree -> "nothing of it was removed".
	f1, checkout1, wt1 := setupDeliveredWorktree(t, "wf-r4-ac9-a", "api", "feat-b")
	runGit(t, checkout1, "worktree", "lock", wt1)
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f1.dir, f1.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("f1 Run 1: %v", err)
	}
	stdout.Reset()
	opts1 := f1.defaultOpts(&stdout, &stderr)
	opts1.RemoveMerged = true
	if _, err := Run(context.Background(), f1.dir, opts1); err != nil {
		t.Fatalf("f1 Run 2: %v", err)
	}
	if !strings.Contains(stdout.String(), "git did not remove it") || !strings.Contains(stdout.String(), "nothing of it was removed") {
		t.Fatalf("locked refusal stdout:\n%s", stdout.String())
	}

	// Case 2: simulated halfway removal via Options.WorktreeRemove:
	// unregisters worktree metadata from checkout while leaving files on disk and returning an error.
	f2, checkout2, wt2 := setupDeliveredWorktree(t, "wf-r4-ac9-b", "api", "feat-b")
	stdout.Reset()
	if _, err := Run(context.Background(), f2.dir, f2.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("f2 Run 1: %v", err)
	}
	stdout.Reset()
	opts2 := f2.defaultOpts(&stdout, &stderr)
	opts2.RemoveMerged = true
	opts2.WorktreeRemove = func(co, p string) error {
		// Delete admin metadata dir under <co>/.git/worktrees/* so git worktree list no longer shows p.
		adminBase := filepath.Join(co, ".git", "worktrees")
		if err := os.RemoveAll(adminBase); err != nil {
			return err
		}
		return errors.New("failed to delete remaining files")
	}
	res2, err := Run(context.Background(), f2.dir, opts2)
	if err != nil || res2.Removed != 0 {
		t.Fatalf("halfway Run 2: err=%v removed=%d", err, res2.Removed)
	}
	out2 := stdout.String()
	if !strings.Contains(out2, "git took it off its list") || !strings.Contains(out2, "Remove it by hand") {
		t.Fatalf("halfway stdout missing expected warning:\n%s", out2)
	}
	if strings.Contains(out2, "nothing of it was removed") {
		t.Fatalf("halfway stdout must NOT say nothing of it was removed:\n%s", out2)
	}
	if _, err := os.Stat(wt2); err != nil {
		t.Fatal("simulated halfway files should still exist on disk")
	}
	_ = checkout2
}

func TestClose_R4_AC10_BranchDeletionRules(t *testing.T) {
	f := newTestFixture(t, "wf-r4-ac10")
	writeTestFile(t, filepath.Join(f.dir, "factory.env"),
		"ROUND=\"wf-r4-ac10\"\nLOCK_DIR=\""+f.locks+"\"\nBRANCH_PREFIX=\"wf\"\n")

	_, checkout := makeBareAndCheckout(t, "app")
	// Put operator checkout on operator-work with its own commit so we prove close
	// never switches its branch and have a distinct commit for the moved-ref check.
	runGit(t, checkout, "checkout", "-b", "operator-work")
	writeTestFile(t, filepath.Join(checkout, "op.txt"), "operator work\n")
	runGit(t, checkout, "add", "op.txt")
	runGit(t, checkout, "commit", "-m", "operator commit")
	opCommit := runGit(t, checkout, "rev-parse", "HEAD")

	// 1. Matching branch wf/feat-a (ahead=0) -> branch MUST be deleted.
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-a"), "wf/feat-a", "origin/main")
	// 2. Custom branch special-g -> branch MUST stay.
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-g"), "special-g", "origin/main")
	// 3. _main on branch wf/_main -> branch MUST stay.
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "_main"), "wf/_main", "origin/main")
	// 4. _integration -> branch MUST stay.
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "_integration"), "integration-wf", "origin/main")
	// 5. Squashed feat-e (ahead=2, branch wf/feat-e) -> branch MUST stay.
	wtSq := filepath.Join(f.dir, "wt", "app", "feat-e")
	addWorktree(t, checkout, wtSq, "wf/feat-e", "origin/main")
	writeTestFile(t, filepath.Join(wtSq, "sq.txt"), "1\n")
	runGit(t, wtSq, "add", "sq.txt")
	runGit(t, wtSq, "commit", "-m", "sq1")
	writeTestFile(t, filepath.Join(wtSq, "sq.txt"), "1\n2\n")
	runGit(t, wtSq, "commit", "-am", "sq2")
	// Squash onto main in a temporary worktree so operator checkout stays on operator-work.
	tmpMain := filepath.Join(t.TempDir(), "push-main")
	addWorktree(t, checkout, tmpMain, "tmp-push", "origin/main")
	writeTestFile(t, filepath.Join(tmpMain, "sq.txt"), "1\n2\n")
	runGit(t, tmpMain, "add", "sq.txt")
	runGit(t, tmpMain, "commit", "-m", "squash feat-e")
	runGit(t, tmpMain, "push", "origin", "HEAD:main")
	runGit(t, checkout, "worktree", "remove", "--", tmpMain)
	runGit(t, checkout, "branch", "-D", "tmp-push")
	// 6. Matching branch wf/feat-moved whose ref moves after inspection -> branch MUST stay (finding 1.4).
	wtMoved := filepath.Join(f.dir, "wt", "app", "feat-moved")
	addWorktree(t, checkout, wtMoved, "wf/feat-moved", "origin/main")

	// Valid log with all items delivered so all 6 worktrees are unneeded.
	eb := newEvBuilder(t, f.dir)
	eb.addItem("A", "app", "feat-a")
	eb.markDelivered("A", "app", "feat-a")

	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("Run 1: %v", err)
	}
	stdout.Reset()
	optsRM := f.defaultOpts(&stdout, &stderr)
	optsRM.RemoveMerged = true
	optsRM.WorktreeRemove = func(co, p string) error {
		if err := git.WorktreeRemove(co, p); err != nil {
			return err
		}
		if filepath.Base(p) == "feat-moved" {
			// Advance refs/heads/wf/feat-moved to a different commit before branch deletion.
			runGit(t, co, "update-ref", "refs/heads/wf/feat-moved", opCommit)
		}
		return nil
	}
	res, err := Run(context.Background(), f.dir, optsRM)
	if err != nil {
		t.Fatalf("Run 2: %v", err)
	}
	if res.Removed != 6 || res.Unneeded != 0 {
		t.Fatalf("Run 2 counts = (unneeded=%d, removed=%d), want (0, 6)\nstdout:\n%s", res.Unneeded, res.Removed, stdout.String())
	}

	// Assert stdout states why each kept branch stayed (finding 1.4).
	out := stdout.String()
	for _, want := range []string{
		"wt/app/feat-a: removed, with its branch wf/feat-a",
		"wt/app/feat-e: removed. Its branch wf/feat-e stays: origin/main does not have its commits, only their work",
		"wt/app/feat-g: removed. Its branch special-g stays: factory close deletes only the branch that bin/factory worktree made for an item",
		"wt/app/_main: removed. Its branch wf/_main stays: factory close deletes only the branch that bin/factory worktree made for an item",
		"wt/app/_integration: removed. Its branch integration-wf stays: factory close deletes only the branch that bin/factory worktree made for an item",
		"wt/app/feat-moved: removed. Its branch wf/feat-moved stays: git did not delete it",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("Run 2 stdout missing %q:\n%s", want, out)
		}
	}

	// wf/feat-a deleted; all others kept!
	if _, err := git.Resolve(checkout, "refs/heads/wf/feat-a"); !errors.Is(err, git.ErrNotFound) {
		t.Fatalf("wf/feat-a should have been deleted, err=%v", err)
	}
	for _, keptBranch := range []string{"special-g", "wf/_main", "integration-wf", "wf/feat-e", "wf/feat-moved"} {
		if _, err := git.Resolve(checkout, "refs/heads/"+keptBranch); err != nil {
			t.Fatalf("branch %q should have stayed, err=%v", keptBranch, err)
		}
	}
	curBranch, err := git.SymbolicRefShort(checkout, "HEAD")
	if err != nil || curBranch != "operator-work" {
		t.Fatalf("checkout branch = (%q, %v), want operator-work", curBranch, err)
	}
}

func TestClose_R5_AC1_CloseListAndClosedState(t *testing.T) {
	f, _, _ := setupDeliveredWorktree(t, "wf-r5-ac1", "api", "feat-b")
	// Synthetic offset +05:45 matches no host MachineZone() (finding 1.2).
	zone := time.FixedZone("TEST+0545", 5*3600+45*60)
	t.Setenv("TZ", "UTC")

	var stdout, stderr bytes.Buffer
	opts := f.defaultOpts(&stdout, &stderr)
	opts.Now = func() time.Time { return time.Date(2026, 12, 9, 10, 15, 0, 0, time.UTC) }
	opts.Zone = zone

	if _, err := Run(context.Background(), f.dir, opts); err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantClosed := "closed: 2026-12-09 16:00\nproduct: " + f.product + "\nkept: " + filepath.Join(f.product, "rounds", "wf-r5-ac1") + "\n"
	if got := readTestFile(t, filepath.Join(f.dir, "state", "closed")); got != wantClosed {
		t.Fatalf("state/closed:\ngot:\n%s\nwant:\n%s", got, wantClosed)
	}
	gotList := readTestFile(t, filepath.Join(f.dir, "state", "close.list"))
	if !strings.HasPrefix(gotList, "wt/api/feat-b\t") || strings.Count(strings.TrimSuffix(gotList, "\n"), "\t") != 2 {
		t.Fatalf("unexpected state/close.list: %q", gotList)
	}
}

func TestClose_R5_AC2_StateWriteFailureLeavesOpenRoundsIntact(t *testing.T) {
	// Subcase 1: directory at state/close.list -> refuses naming state/close.list, .open-rounds untouched.
	f1 := newTestFixture(t, "wf-r5-ac2-a")
	open1 := f1.dir + "\twf-r5-ac2-a\n"
	writeTestFile(t, filepath.Join(f1.product, ".open-rounds"), open1)
	if err := os.Mkdir(filepath.Join(f1.dir, "state", "close.list"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	_, err := Run(context.Background(), f1.dir, f1.defaultOpts(&stdout, &stderr))
	if err == nil || !strings.Contains(err.Error(), "state/close.list") {
		t.Fatalf("dir at close.list: err=%v, want state/close.list", err)
	}
	if got := readTestFile(t, filepath.Join(f1.product, ".open-rounds")); got != open1 {
		t.Fatalf(".open-rounds altered on close.list failure: %q", got)
	}

	// Subcase 2: directory at state/closed -> refuses naming state/closed, .open-rounds untouched.
	f2 := newTestFixture(t, "wf-r5-ac2-b")
	open2 := f2.dir + "\twf-r5-ac2-b\n"
	writeTestFile(t, filepath.Join(f2.product, ".open-rounds"), open2)
	if err := os.Mkdir(filepath.Join(f2.dir, "state", "closed"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = Run(context.Background(), f2.dir, f2.defaultOpts(&stdout, &stderr))
	if err == nil || !strings.Contains(err.Error(), "state/closed") {
		t.Fatalf("dir at closed: err=%v, want state/closed", err)
	}
	if got := readTestFile(t, filepath.Join(f2.product, ".open-rounds")); got != open2 {
		t.Fatalf(".open-rounds altered on closed failure: %q", got)
	}
}

func TestClose_R5_AC3_OpenRoundsRemovalDirectAndSymlink(t *testing.T) {
	f := newTestFixture(t, "wf-r5-ac3")
	linkDir := filepath.Join(t.TempDir(), "factory-link")
	if err := os.Symlink(f.dir, linkDir); err != nil {
		t.Fatal(err)
	}
	otherRound := filepath.Join(t.TempDir(), "other-round")
	openContent := f.dir + "\twf-r5-ac3\n" +
		linkDir + "\twf-r5-ac3-link\n" +
		otherRound + "\twf-other\n"
	writeTestFile(t, filepath.Join(f.product, ".open-rounds"), openContent)

	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	got := readTestFile(t, filepath.Join(f.product, ".open-rounds"))
	want := otherRound + "\twf-other\n"
	if got != want {
		t.Fatalf(".open-rounds:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestClose_R5_AC4_UnwritableOpenRoundsRefuses(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("chmod read-only test requires non-root user")
	}
	f := newTestFixture(t, "wf-r5-ac4")
	// Pre-create writable rounds/<slug> so step 6 succeeds, then make product dir 555 so atomicWrite(.open-rounds) fails.
	keptDir := filepath.Join(f.product, "rounds", "wf-r5-ac4")
	if err := os.MkdirAll(keptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(f.product, ".open-rounds"), f.dir+"\twf-r5-ac4\n")
	if err := os.Chmod(f.product, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f.product, 0o755) })

	var stdout, stderr bytes.Buffer
	_, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err == nil || !strings.Contains(err.Error(), ".open-rounds") {
		t.Fatalf("unwritable .open-rounds: err=%v, want error naming .open-rounds", err)
	}
}

func TestClose_R5_AC5_LockFreeReadOnlyBoardAndReclose(t *testing.T) {
	f, _, _ := setupDeliveredWorktree(t, "wf-r5-ac5", "api", "feat-b")
	writeTestFile(t, filepath.Join(f.dir, "board", "STATUS.md"), "# Status\nunchanged\n")

	// Hold exclusive flock on state/events.lock during both closes.
	lockPath := filepath.Join(f.dir, "state", "events.lock")
	lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lf.Close()
		t.Fatalf("flock: %v", err)
	}
	defer func() {
		_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
		_ = lf.Close()
	}()

	boardDir := filepath.Join(f.dir, "board")
	beforeSnap := snapshotDir(t, boardDir)
	beforeLog := readTestFile(t, filepath.Join(boardDir, "events.jsonl"))

	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("Run 1 under flock: %v", err)
	}
	stdout.Reset()
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("Run 2 (re-close) under flock: %v", err)
	}

	afterSnap := snapshotDir(t, boardDir)
	afterLog := readTestFile(t, filepath.Join(boardDir, "events.jsonl"))
	if !reflect.DeepEqual(beforeSnap, afterSnap) || beforeLog != afterLog {
		t.Fatal("board/ files changed during factory close")
	}
}
