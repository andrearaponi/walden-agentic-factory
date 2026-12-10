package closing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func TestClose_R3_AC1_LinksNonGitAndStandaloneReposStay(t *testing.T) {
	f := newTestFixture(t, "wf-r3-ac1")
	bare, checkout := makeBareAndCheckout(t, "app")

	// 1. Symlinked worktree under wt/app/link-wt
	realTarget := filepath.Join(t.TempDir(), "outside-wt")
	addWorktree(t, checkout, realTarget, "outside-wt", "origin/main")
	if err := os.MkdirAll(filepath.Join(f.dir, "wt", "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realTarget, filepath.Join(f.dir, "wt", "app", "link-wt")); err != nil {
		t.Fatal(err)
	}

	// 2. Worktree inside a symlinked repo directory wt/linked-repo/wt-inside
	realRepoDir := filepath.Join(t.TempDir(), "real-repo-dir")
	addWorktree(t, checkout, filepath.Join(realRepoDir, "wt-inside"), "wt-inside", "origin/main")
	if err := os.Symlink(realRepoDir, filepath.Join(f.dir, "wt", "linked-repo")); err != nil {
		t.Fatal(err)
	}

	// 3. Plain non-git folder under wt/app/plain-dir
	if err := os.MkdirAll(filepath.Join(f.dir, "wt", "app", "plain-dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 4. Standalone git clone under wt/app/standalone (.git is a directory)
	runGit(t, filepath.Join(f.dir, "wt", "app"), "clone", bare, filepath.Join(f.dir, "wt", "app", "standalone"))

	var stdout, stderr bytes.Buffer
	res, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Needed != 4 || res.Unneeded != 0 {
		t.Fatalf("Needed=%d Unneeded=%d, want 4/0\nstdout:\n%s", res.Needed, res.Unneeded, stdout.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"wt/app/link-wt: stays. It is reached through a link",
		"wt/app/plain-dir: stays. It is not a git worktree",
		"wt/app/standalone: stays. It is a repository of its own",
		"wt/linked-repo/wt-inside: stays. It is reached through a link",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout missing %q:\n%s", want, out)
		}
	}
}

func TestClose_R3_AC2_FetchOncePerRepoAnd60sBound(t *testing.T) {
	f := newTestFixture(t, "wf-r3-ac2")
	_, checkout := makeBareAndCheckout(t, "app")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-1"), "feat-1", "origin/main")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-2"), "feat-2", "origin/main")

	clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	var mu sync.Mutex
	var fetchCalls []string

	var stdout, stderr bytes.Buffer
	opts := f.defaultOpts(&stdout, &stderr)
	opts.Now = clk.Now
	opts.After = clk.After
	opts.Fetch = func(_ context.Context, dir, remote string) error {
		mu.Lock()
		fetchCalls = append(fetchCalls, filepath.Base(dir)+":"+remote)
		mu.Unlock()
		return nil
	}

	if _, err := Run(context.Background(), f.dir, opts); err != nil {
		t.Fatalf("Run: %v", err)
	}
	mu.Lock()
	calls := append([]string(nil), fetchCalls...)
	mu.Unlock()
	if len(calls) != 1 || calls[0] != "feat-1:origin" {
		t.Fatalf("fetchCalls = %v, want exactly 1 call [feat-1:origin]", calls)
	}
	asked := clk.Asked()
	if len(asked) != 1 || asked[0] != 60*time.Second { // clock-bound
		t.Fatalf("After durations = %v, want [60s]", asked)
	}

	// Finding 1.5: custom REMOTE in factory.env overrides default "origin".
	t.Run("custom REMOTE from factory.env", func(t *testing.T) {
		fu := newTestFixture(t, "wf-r3-ac2-upstream")
		writeTestFile(t, filepath.Join(fu.dir, "factory.env"),
			"ROUND=\"wf-r3-ac2-upstream\"\nLOCK_DIR=\""+fu.locks+"\"\nREMOTE=\"upstream\"\n")
		bare, co := makeBareAndCheckout(t, "app")
		runGit(t, co, "remote", "add", "upstream", bare)
		runGit(t, co, "fetch", "-q", "upstream")
		runGit(t, co, "remote", "set-head", "upstream", "main")
		addWorktree(t, co, filepath.Join(fu.dir, "wt", "app", "feat-u"), "feat-u", "upstream/main")

		var gotRemotes []string
		var outU, errU bytes.Buffer
		optsU := fu.defaultOpts(&outU, &errU)
		optsU.Fetch = func(_ context.Context, _, remote string) error {
			gotRemotes = append(gotRemotes, remote)
			return nil
		}
		if _, err := Run(context.Background(), fu.dir, optsU); err != nil {
			t.Fatalf("Run custom REMOTE: %v", err)
		}
		if len(gotRemotes) != 1 || gotRemotes[0] != "upstream" {
			t.Fatalf("Fetch remotes = %v, want [upstream]", gotRemotes)
		}
		if !strings.Contains(outU.String(), "wt/app/feat-u: not needed any more. Everything in it is in upstream/main") {
			t.Fatalf("stdout did not inspect against upstream/main:\n%s", outU.String())
		}
	})
}

func TestClose_R3_AC3_FetchFailureAndTimeoutWarnOnceAndContinue(t *testing.T) {
	// Subcase 1: fetch error prints one warning naming repo and remote, inspection continues.
	f1 := newTestFixture(t, "wf-r3-ac3-err")
	_, checkout1 := makeBareAndCheckout(t, "app")
	addWorktree(t, checkout1, filepath.Join(f1.dir, "wt", "app", "feat-1"), "feat-1", "origin/main")
	addWorktree(t, checkout1, filepath.Join(f1.dir, "wt", "app", "feat-2"), "feat-2", "origin/main")

	var stdout1, stderr1 bytes.Buffer
	opts1 := f1.defaultOpts(&stdout1, &stderr1)
	opts1.Fetch = func(_ context.Context, _, _ string) error {
		return errors.New("could not resolve host")
	}
	res1, err := Run(context.Background(), f1.dir, opts1)
	if err != nil {
		t.Fatalf("Run on fetch error: %v", err)
	}
	if res1.Unneeded != 2 {
		t.Fatalf("Unneeded = %d, want 2 (continued with local refs)", res1.Unneeded)
	}
	if count := strings.Count(stdout1.String(), "app: origin did not answer"); count != 1 {
		t.Fatalf("expected exactly 1 fetch warning, got %d:\n%s", count, stdout1.String())
	}

	// Subcase 2: fetch timeout at 60s via clocktest.Clock warns once and continues.
	f2 := newTestFixture(t, "wf-r3-ac3-timeout")
	_, checkout2 := makeBareAndCheckout(t, "app")
	addWorktree(t, checkout2, filepath.Join(f2.dir, "wt", "app", "feat-1"), "feat-1", "origin/main")

	clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	var stdout2, stderr2 bytes.Buffer
	opts2 := f2.defaultOpts(&stdout2, &stderr2)
	opts2.Now = clk.Now
	opts2.After = clk.After
	opts2.Fetch = func(ctx context.Context, _, _ string) error {
		<-ctx.Done()
		return ctx.Err()
	}

	doneCh := make(chan error, 1)
	go func() {
		_, err := Run(context.Background(), f2.dir, opts2)
		doneCh <- err
	}()
	clk.BlockUntil(1)
	clk.Advance(60 * time.Second) // clock-bound
	if err := <-doneCh; err != nil {
		t.Fatalf("Run on fetch timeout: %v", err)
	}
	if !strings.Contains(stdout2.String(), "app: origin did not answer (no answer in 60 seconds)") {
		t.Fatalf("stdout missing timeout warning:\n%s", stdout2.String())
	}
	if !strings.Contains(stdout2.String(), "wt/app/feat-1: not needed any more") {
		t.Fatalf("inspection did not continue after timeout:\n%s", stdout2.String())
	}
}

func TestClose_R3_AC4_MissingRemoteHeadStays(t *testing.T) {
	f := newTestFixture(t, "wf-r3-ac4")
	_, checkout := makeBareAndCheckout(t, "app")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-a"), "feat-a", "origin/main")
	runGit(t, checkout, "remote", "set-head", "origin", "--delete")

	var stdout, stderr bytes.Buffer
	opts := f.defaultOpts(&stdout, &stderr)
	opts.Fetch = func(_ context.Context, _, _ string) error { return nil }
	res, err := Run(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Needed != 1 || res.Unneeded != 0 {
		t.Fatalf("Needed=%d Unneeded=%d, want 1/0", res.Needed, res.Unneeded)
	}
	if !strings.Contains(stdout.String(), "wt/app/feat-a: stays. The default branch of origin is not known here") {
		t.Fatalf("unexpected stdout:\n%s", stdout.String())
	}
}

func TestClose_R3_AC5_DirtyOverlookedAheadSquashedAndModifyDelete(t *testing.T) {
	f := newTestFixture(t, "wf-r3-ac5")
	_, checkout := makeBareAndCheckout(t, "app")
	runGit(t, checkout, "config", "status.showUntrackedFiles", "no")

	// 1. Ahead unmerged commit
	wtAhead := filepath.Join(f.dir, "wt", "app", "a-ahead")
	addWorktree(t, checkout, wtAhead, "a-ahead", "origin/main")
	writeTestFile(t, filepath.Join(wtAhead, "ahead.txt"), "unmerged\n")
	runGit(t, wtAhead, "add", "ahead.txt")
	runGit(t, wtAhead, "commit", "-m", "unmerged")

	// 2. Untracked file under status.showUntrackedFiles=no
	wtUntracked := filepath.Join(f.dir, "wt", "app", "b-untracked")
	addWorktree(t, checkout, wtUntracked, "b-untracked", "origin/main")
	writeTestFile(t, filepath.Join(wtUntracked, "new.txt"), "untracked\n")

	// 3. skip-worktree file
	wtSkip := filepath.Join(f.dir, "wt", "app", "c-skip")
	addWorktree(t, checkout, wtSkip, "c-skip", "origin/main")
	runGit(t, wtSkip, "update-index", "--skip-worktree", "f.txt")

	// 4. assume-unchanged file
	wtAssume := filepath.Join(f.dir, "wt", "app", "d-assume")
	addWorktree(t, checkout, wtAssume, "d-assume", "origin/main")
	runGit(t, wtAssume, "update-index", "--assume-unchanged", "f.txt")

	// 5. True squash-merged worktree (2 commits squashed onto origin/main) -> unneeded!
	wtSquash := filepath.Join(f.dir, "wt", "app", "e-squash")
	addWorktree(t, checkout, wtSquash, "e-squash", "origin/main")
	writeTestFile(t, filepath.Join(wtSquash, "sq.txt"), "part1\n")
	runGit(t, wtSquash, "add", "sq.txt")
	runGit(t, wtSquash, "commit", "-m", "sq1")
	writeTestFile(t, filepath.Join(wtSquash, "sq.txt"), "part1\npart2\n")
	runGit(t, wtSquash, "commit", "-am", "sq2")
	// Apply exact squash result onto main and push.
	writeTestFile(t, filepath.Join(checkout, "sq.txt"), "part1\npart2\n")
	runGit(t, checkout, "add", "sq.txt")
	runGit(t, checkout, "commit", "-m", "squash e-squash")
	runGit(t, checkout, "push", "origin", "main")

	// 6. Modify/delete conflict (finding 0.2): HEAD deletes f.txt, origin/main modifies f.txt.
	// git merge-tree --write-tree exits 1 with conflicts=["f.txt"] and mergedTree == baseTree!
	wtModDel := filepath.Join(f.dir, "wt", "app", "f-moddel")
	addWorktree(t, checkout, wtModDel, "f-moddel", "origin/main")
	runGit(t, wtModDel, "rm", "f.txt")
	runGit(t, wtModDel, "commit", "-m", "delete f.txt on branch")
	writeTestFile(t, filepath.Join(checkout, "f.txt"), "modified on main\n")
	runGit(t, checkout, "commit", "-am", "modify f.txt on main")
	runGit(t, checkout, "push", "origin", "main")

	var stdout, stderr bytes.Buffer
	res, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Needed != 5 || res.Unneeded != 1 {
		t.Fatalf("Needed=%d Unneeded=%d, want 5/1\nstdout:\n%s", res.Needed, res.Unneeded, stdout.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"wt/app/a-ahead: stays. It has 1 commit(s) that origin/main does not have",
		"wt/app/b-untracked: stays. It has 1 path(s) that are not committed",
		"wt/app/c-skip: stays. It has 1 file(s) that git was told to overlook",
		"wt/app/d-assume: stays. It has 1 file(s) that git was told to overlook",
		"wt/app/e-squash: not needed any more. Its 2 commit(s) are not in origin/main, which has their work: merging them into it changes nothing",
		"wt/app/f-moddel: stays. It has 1 commit(s) that origin/main does not have",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout missing %q:\n%s", want, out)
		}
	}
}

func TestClose_R3_AC6_ItemOwnershipFromLogOnlyIgnoringStatusMD(t *testing.T) {
	f := newTestFixture(t, "wf-r3-ac6")
	_, checkout := makeBareAndCheckout(t, "app")
	_, libCheckout := makeBareAndCheckout(t, "lib")
	_, apiCheckout := makeBareAndCheckout(t, "api")

	// Create worktrees covering open phases, delivered, dropped, _main, and _integration.
	addWorktree(t, appOr(libCheckout), filepath.Join(f.dir, "wt", "lib", "feat-d"), "feat-d", "origin/main")
	addWorktree(t, apiCheckout, filepath.Join(f.dir, "wt", "api", "feat-b"), "feat-b", "origin/main")
	addWorktree(t, apiCheckout, filepath.Join(f.dir, "wt", "api", "feat-drop"), "feat-drop", "origin/main")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-q"), "feat-q", "origin/main")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-spec"), "feat-spec", "origin/main")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-r0"), "feat-r0", "origin/main")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-impl"), "feat-impl", "origin/main")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-rev"), "feat-rev", "origin/main")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "feat-ready"), "feat-ready", "origin/main")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "_main"), "wt-main", "origin/main")
	addWorktree(t, checkout, filepath.Join(f.dir, "wt", "app", "_integration"), "wt-int", "origin/main")

	// Conflicting STATUS.md falsely claiming everything is delivered.
	writeTestFile(t, filepath.Join(f.dir, "board", "STATUS.md"),
		"# Status\n\n## Items\n\n| # | Item | Feature | Phase | Holder | Waiting for |\n"+
			"| --- | --- | --- | --- | --- | --- |\n"+
			"| 1 | D1 | feat-d | delivered | — | — |\n"+
			"| 2 | Q1 | feat-q | delivered | — | — |\n")

	eb := newEvBuilder(t, f.dir)
	// B1 -> delivered (over)
	eb.addItem("B1", "api", "feat-b")
	eb.markDelivered("B1", "api", "feat-b")
	// X1 -> dropped (over)
	eb.addItem("X1", "api", "feat-drop")
	dec := eb.append("assistant", "decision", "X1", map[string]any{"decision": "drop", "by": "operator"}, 0)
	eb.append("wf-orchestrator", "item.dropped", "X1", nil, dec.Seq)
	// D1 -> integrated (not over)
	eb.addItem("D1", "lib", "feat-d")
	eb.append("wf-orchestrator", "merge.requested", "D1", map[string]any{
		"repo": "lib", "branch": "feat-d", "commit": testSHA1, "against": testSHA2, "tree": testTree,
	}, 0)
	eb.append("assistant", "merge.done", "D1", map[string]any{
		"repo": "lib", "commit": testSHA2, "tree": testTree, "as_predicted": true,
	}, 0)
	// Q1 -> queued
	eb.addItem("Q1", "app", "feat-q")
	// S1 -> spec
	eb.addItem("S1", "app", "feat-spec")
	eb.append("wf-orchestrator", "item.assigned", "S1", map[string]any{"to": "wf-spec", "step": "design"}, 0)
	// R0 -> round 0
	eb.addItem("R0", "app", "feat-r0")
	eb.append("wf-orchestrator", "item.assigned", "R0", map[string]any{"to": "wf-rev", "step": "round0", "on": "design", "commits": map[string]string{"app": testSHA1}}, 0)
	// I1 -> implementation
	eb.addItem("I1", "app", "feat-impl")
	eb.append("wf-orchestrator", "item.assigned", "I1", map[string]any{"to": "wf-impl", "step": "implementation"}, 0)
	// V1 -> review
	eb.addItem("V1", "app", "feat-rev")
	eb.append("wf-orchestrator", "item.assigned", "V1", map[string]any{"to": "wf-rev", "step": "review", "on": "code", "commits": map[string]string{"app": testSHA1}}, 0)
	// M1 -> ready
	eb.addItem("M1", "app", "feat-ready")
	eb.append("wf-orchestrator", "merge.requested", "M1", map[string]any{
		"repo": "app", "branch": "feat-ready", "commit": testSHA1, "against": testSHA2, "tree": testTree,
	}, 0)

	var stdout, stderr bytes.Buffer
	res, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// 7 open items + _main + _integration = 9 needed; B1 (delivered) + X1 (dropped) = 2 unneeded.
	if res.Needed != 9 || res.Unneeded != 2 {
		t.Fatalf("Needed=%d Unneeded=%d, want 9/2\nstdout:\n%s", res.Needed, res.Unneeded, stdout.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"wt/lib/feat-d: stays. In the log its item, D1 at integrated, is not over",
		"wt/app/feat-q: stays. In the log its item, Q1 at queued, is not over",
		"wt/app/feat-spec: stays. In the log its item, S1 at spec, is not over",
		"wt/app/feat-r0: stays. In the log its item, R0 at round 0, is not over",
		"wt/app/feat-impl: stays. In the log its item, I1 at implementation, is not over",
		"wt/app/feat-rev: stays. In the log its item, V1 at review, is not over",
		"wt/app/feat-ready: stays. In the log its item, M1 at ready, is not over",
		"wt/app/_main: stays. The log has 7 item(s) that are not over",
		"wt/app/_integration: stays. The log has 7 item(s) that are not over",
		"wt/api/feat-b: not needed any more",
		"wt/api/feat-drop: not needed any more",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout missing %q:\n%s", want, out)
		}
	}

	// Defensive synthetic-state check for empty phase -> "without a phase" (finding 0.4).
	if got := phaseWhere(""); got != "without a phase" {
		t.Fatalf("phaseWhere(\"\") = %q, want \"without a phase\"", got)
	}
	synSnap := &round.Snapshot{
		State: &board.State{
			Items: []*board.Item{{
				ID:        "E0",
				Phase:     "",
				Worktrees: []board.Worktree{{Repo: "app", Path: "wt/app/e0"}},
			}},
		},
	}
	own := buildOwnership(synSnap, []wtEntry{{shown: "wt/app/e0", repo: "app", name: "e0"}})
	if oi, ok := own.openOwner["wt/app/e0"]; !ok || oi.id != "E0" || oi.where != "without a phase" {
		t.Fatalf("synthetic empty phase owner = (%+v, %v), want E0 without a phase", oi, ok)
	}
}

func appOr(s string) string { return s }

func TestClose_R3_AC7_UnownedWorktreeWithMissingOpenItem(t *testing.T) {
	f := newTestFixture(t, "wf-r3-ac7")
	_, apiCheckout := makeBareAndCheckout(t, "api")
	addWorktree(t, apiCheckout, filepath.Join(f.dir, "wt", "api", "feat-b"), "feat-b", "origin/main")

	// Case 1: Z9 is open with absent worktree wt/app/panel-rework; wt/api/feat-b is undeclared -> stays naming Z9.
	eb := newEvBuilder(t, f.dir)
	eb.addItem("Z9", "app", "panel-rework")
	eb.append("wf-orchestrator", "item.assigned", "Z9", map[string]any{"to": "wf-impl", "step": "implementation"}, 0)

	var stdout, stderr bytes.Buffer
	res1, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run case 1: %v", err)
	}
	if res1.Needed != 1 || res1.Unneeded != 0 || !strings.Contains(stdout.String(), "Z9 at implementation") {
		t.Fatalf("case 1: Needed=%d Unneeded=%d\nstdout:\n%s", res1.Needed, res1.Unneeded, stdout.String())
	}

	// Case 2: B1 (delivered) explicitly declares wt/api/feat-b -> not held back by Z9!
	eb.addItem("B1", "api", "feat-b")
	eb.markDelivered("B1", "api", "feat-b")
	stdout.Reset()
	res2, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run case 2: %v", err)
	}
	if res2.Needed != 0 || res2.Unneeded != 1 || !strings.Contains(stdout.String(), "wt/api/feat-b: not needed any more") {
		t.Fatalf("case 2: Needed=%d Unneeded=%d\nstdout:\n%s", res2.Needed, res2.Unneeded, stdout.String())
	}
}

func TestClose_R3_AC8_LiveAndDeadLockHolders(t *testing.T) {
	f := newTestFixture(t, "wf-r3-ac8")
	_, apiCheckout := makeBareAndCheckout(t, "api")
	wtPath := filepath.Join(f.dir, "wt", "api", "feat-b")
	addWorktree(t, apiCheckout, wtPath, "feat-b", "origin/main")

	// Live PID (our own PID) with head line 1 = wtPath (no root or commit files).
	lockDir := filepath.Join(f.locks, "wf-suite.lock")
	writeTestFile(t, filepath.Join(lockDir, "head"), wtPath+"\n")
	writeTestFile(t, filepath.Join(lockDir, "owner"), strconv.Itoa(os.Getpid())+" wf-impl\n")

	var stdout, stderr bytes.Buffer
	resLive, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run live lock: %v", err)
	}
	if resLive.Needed != 1 || resLive.Unneeded != 0 || !strings.Contains(stdout.String(), "lock wf-suite") {
		t.Fatalf("live lock: Needed=%d Unneeded=%d\nstdout:\n%s", resLive.Needed, resLive.Unneeded, stdout.String())
	}

	// Dead PID: spawn a trivial child and reap it so its PID is guaranteed dead.
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	deadPID := cmd.Process.Pid
	writeTestFile(t, filepath.Join(lockDir, "owner"), strconv.Itoa(deadPID)+" wf-impl\n")

	stdout.Reset()
	resDead, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run dead lock: %v", err)
	}
	if resDead.Needed != 0 || resDead.Unneeded != 1 || !strings.Contains(stdout.String(), "wt/api/feat-b: not needed any more") {
		t.Fatalf("dead lock: Needed=%d Unneeded=%d\nstdout:\n%s", resDead.Needed, resDead.Unneeded, stdout.String())
	}
}

func TestClose_R3_AC9_IgnoredTruncationAndSquashDescription(t *testing.T) {
	f := newTestFixture(t, "wf-r3-ac9")
	_, checkout := makeBareAndCheckout(t, "app")
	writeTestFile(t, filepath.Join(checkout, ".gitignore"), "*.tmp\n")
	runGit(t, checkout, "add", ".gitignore")
	runGit(t, checkout, "commit", "-m", "ignore tmp")
	runGit(t, checkout, "push", "origin", "main")

	// Worktree 1: 8 ignored files -> lists first 6 + ", and 2 more".
	wtIgn := filepath.Join(f.dir, "wt", "app", "feat-ign")
	addWorktree(t, checkout, wtIgn, "feat-ign", "origin/main")
	for i := 1; i <= 8; i++ {
		writeTestFile(t, filepath.Join(wtIgn, fmt.Sprintf("f%d.tmp", i)), "x\n")
	}

	// Worktree 2: 2 commits squashed into origin/main.
	wtSq := filepath.Join(f.dir, "wt", "app", "feat-sq")
	addWorktree(t, checkout, wtSq, "feat-sq", "origin/main")
	writeTestFile(t, filepath.Join(wtSq, "s.txt"), "1\n")
	runGit(t, wtSq, "add", "s.txt")
	runGit(t, wtSq, "commit", "-m", "c1")
	writeTestFile(t, filepath.Join(wtSq, "s.txt"), "1\n2\n")
	runGit(t, wtSq, "commit", "-am", "c2")
	writeTestFile(t, filepath.Join(checkout, "s.txt"), "1\n2\n")
	runGit(t, checkout, "add", "s.txt")
	runGit(t, checkout, "commit", "-m", "squash")
	runGit(t, checkout, "push", "origin", "main")

	var stdout, stderr bytes.Buffer
	res, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Unneeded != 2 {
		t.Fatalf("Unneeded = %d, want 2", res.Unneeded)
	}
	out := stdout.String()
	wantIgn := "What git ignored in it goes with it: f1.tmp, f2.tmp, f3.tmp, f4.tmp, f5.tmp, f6.tmp, and 2 more"
	wantSq := "wt/app/feat-sq: not needed any more. Its 2 commit(s) are not in origin/main, which has their work: merging them into it changes nothing"
	if !strings.Contains(out, wantIgn) {
		t.Fatalf("missing truncated ignored list %q:\n%s", wantIgn, out)
	}
	if !strings.Contains(out, wantSq) {
		t.Fatalf("missing squash description %q:\n%s", wantSq, out)
	}
}

func TestClose_R3_AC10_SummaryLineAndRemoveMergedGuidance(t *testing.T) {
	f := newTestFixture(t, "wf-r3-ac10")
	_, checkout := makeBareAndCheckout(t, "app")
	wtNeeded := filepath.Join(f.dir, "wt", "app", "needed")
	addWorktree(t, checkout, wtNeeded, "needed", "origin/main")
	writeTestFile(t, filepath.Join(wtNeeded, "dirty.txt"), "x\n")
	wtUnneeded := filepath.Join(f.dir, "wt", "app", "unneeded")
	addWorktree(t, checkout, wtUnneeded, "unneeded", "origin/main")

	var stdout, stderr bytes.Buffer
	res, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Needed != 1 || res.Unneeded != 1 || res.Removed != 0 {
		t.Fatalf("counts = (%d, %d, %d), want (1, 1, 0)", res.Needed, res.Unneeded, res.Removed)
	}
	if _, err := os.Stat(wtUnneeded); err != nil {
		t.Fatalf("worktree removed without --remove-merged: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "  worktrees of wt/: 1 still needed, 1 not needed and still there, 0 removed\n") {
		t.Fatalf("missing exact summary line:\n%s", out)
	}
	if !strings.Contains(out, "1 worktree(s) can go:") || !strings.Contains(out, "--remove-merged") {
		t.Fatalf("missing --remove-merged guidance line:\n%s", out)
	}
}
