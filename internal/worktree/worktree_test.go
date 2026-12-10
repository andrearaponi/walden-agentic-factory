package worktree

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) string {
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

func makeRepoFixture(t *testing.T, defaultBranch string) (bare, checkout string) {
	t.Helper()
	root := t.TempDir()
	bare = filepath.Join(root, "remote.git")
	runGit(t, root, "init", "--bare", "-b", defaultBranch, bare)

	seed := filepath.Join(root, "seed")
	runGit(t, root, "clone", bare, seed)
	if err := os.WriteFile(filepath.Join(seed, "file.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, seed, "add", "file.txt")
	runGit(t, seed, "commit", "-m", "initial")
	runGit(t, seed, "push", "-u", "origin", defaultBranch)

	checkout = filepath.Join(root, "checkout")
	runGit(t, root, "clone", bare, checkout)
	return bare, checkout
}

func pushNewCommit(t *testing.T, bare, branch, filename, content string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pusher")
	runGit(t, filepath.Dir(dir), "clone", "-b", branch, bare, dir)
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", filename)
	runGit(t, dir, "commit", "-m", "update "+filename)
	runGit(t, dir, "push", "origin", branch)
	return runGit(t, dir, "rev-parse", "HEAD")
}

func writeFactoryEnv(t *testing.T, factoryDir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(factoryDir, "factory.env"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func installGitSentinel(t *testing.T) string {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "git-called")
	script := "#!" + sh + "\ntouch '" + marker + "'\nexit 99\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+filepath.Dir(sh))
	return marker
}

func installFakeGitShim(t *testing.T, body string) string {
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
	record := filepath.Join(dir, "git.log")
	script := "#!" + sh + "\nREAL_GIT='" + realGit + "'\nRECORD='" + record + "'\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return record
}

func TestWorktree_ValidateSegmentAndOption(t *testing.T) {
	validSegs := []string{"app", "feat-1", "a_b.c", "_main"}
	for _, s := range validSegs {
		if !ValidPathSegment(s) {
			t.Errorf("ValidPathSegment(%q) = false, want true", s)
		}
	}
	invalidSegs := []string{"", ".", "..", "-bad", "../escape", "a/b", `a\b`, "a\x00b"}
	for _, s := range invalidSegs {
		if ValidPathSegment(s) {
			t.Errorf("ValidPathSegment(%q) = true, want false", s)
		}
	}

	validOpts := []string{"origin/main", "wf/feat-1", "v1.0"}
	for _, s := range validOpts {
		if !ValidOptionValue(s) {
			t.Errorf("ValidOptionValue(%q) = false, want true", s)
		}
	}
	invalidOpts := []string{"", "-", "-x", "a\x00b"}
	for _, s := range invalidOpts {
		if ValidOptionValue(s) {
			t.Errorf("ValidOptionValue(%q) = true, want false", s)
		}
	}

	slugCases := []struct {
		in, want string
	}{
		{"Test Round 1", "test-round-1"},
		{"wf-r7", "wf-r7"},
		{"---", ""},
		{"  !!!  ", ""},
		{"Alpha_Beta.2", "alpha_beta.2"},
		{"  My   Round!  ", "my-round"},
	}
	for _, tc := range slugCases {
		if got := Slug(tc.in); got != tc.want {
			t.Errorf("Slug(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWorktree_R1_AC1_MissingOrFileFactory(t *testing.T) {
	base := t.TempDir()
	missing := filepath.Join(base, "no-such-factory")
	regFile := filepath.Join(base, "not-a-dir")
	if err := os.WriteFile(regFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	marker := installGitSentinel(t)
	ctx := context.Background()

	for _, target := range []string{missing, regFile} {
		var out bytes.Buffer
		if err := Main(ctx, MainOptions{Factory: target, Repo: "app", Checkout: base, Stdout: &out}); err == nil || !strings.Contains(err.Error(), target) {
			t.Errorf("Main(%s) err = %v, want error naming %s", target, err, target)
		}
		if out.Len() != 0 {
			t.Errorf("Main(%s) stdout = %q, want empty", target, out.String())
		}
		if err := Add(ctx, AddOptions{Factory: target, Repo: "app", Checkout: base, Feature: "f", Stdout: &out}); err == nil || !strings.Contains(err.Error(), target) {
			t.Errorf("Add(%s) err = %v, want error naming %s", target, err, target)
		}
		if err := Integration(ctx, IntegrationOptions{Factory: target, Repo: "app", Checkout: base, Stdout: &out}); err == nil || !strings.Contains(err.Error(), target) {
			t.Errorf("Integration(%s) err = %v, want error naming %s", target, err, target)
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("missing factory folder was created: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("git was invoked despite missing/file factory folder")
	}
}

func TestWorktree_R1_AC2_NonGitCheckoutAndBadRemote(t *testing.T) {
	ctx := context.Background()
	factory := t.TempDir()
	plainDir := t.TempDir()
	missingDir := filepath.Join(plainDir, "missing")

	for _, bad := range []string{plainDir, missingDir} {
		var out bytes.Buffer
		if err := Main(ctx, MainOptions{Factory: factory, Repo: "app", Checkout: bad, Stdout: &out}); err == nil || !strings.Contains(err.Error(), bad) {
			t.Errorf("Main(%s) err = %v, want error naming checkout", bad, err)
		}
		if err := Add(ctx, AddOptions{Factory: factory, Repo: "app", Checkout: bad, Feature: "feat", Stdout: &out}); err == nil || !strings.Contains(err.Error(), bad) {
			t.Errorf("Add(%s) err = %v, want error naming checkout", bad, err)
		}
		if err := Integration(ctx, IntegrationOptions{Factory: factory, Repo: "app", Checkout: bad, Stdout: &out}); err == nil || !strings.Contains(err.Error(), bad) {
			t.Errorf("Integration(%s) err = %v, want error naming checkout", bad, err)
		}
		if out.Len() != 0 {
			t.Errorf("stdout = %q, want empty", out.String())
		}
	}

	_, checkout := makeRepoFixture(t, "main")
	for _, envCase := range []struct {
		content string
		wantKey string
	}{
		{"REMOTE=-bad\n", "REMOTE"},
		{"BRANCH_PREFIX=-bad\n", "BRANCH_PREFIX"},
	} {
		writeFactoryEnv(t, factory, envCase.content)
		for _, fn := range []struct {
			name string
			call func() error
		}{
			{"main", func() error { return Main(ctx, MainOptions{Factory: factory, Repo: "app", Checkout: checkout}) }},
			{"add", func() error {
				return Add(ctx, AddOptions{Factory: factory, Repo: "app", Checkout: checkout, Feature: "f"})
			}},
			{"integration", func() error {
				return Integration(ctx, IntegrationOptions{Factory: factory, Repo: "app", Checkout: checkout})
			}},
		} {
			err := fn.call()
			if err == nil || !strings.Contains(err.Error(), envCase.wantKey) {
				t.Errorf("%s with %s: err = %v, want error naming %s", fn.name, strings.TrimSpace(envCase.content), err, envCase.wantKey)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(factory, "wt")); !os.IsNotExist(err) {
		t.Fatalf("wt/ should not exist after refusals")
	}
}

func TestWorktree_R1_AC3_FetchNonInteractiveAndCheckoutUnchanged(t *testing.T) {
	ctx := context.Background()
	bare, checkout := makeRepoFixture(t, "main")
	origHead := runGit(t, checkout, "rev-parse", "HEAD")

	// Add a dirty modification in checkout to confirm checkout working tree is untouched.
	dirtyFile := filepath.Join(checkout, "file.txt")
	if err := os.WriteFile(dirtyFile, []byte("local-edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Push new commit to bare remote after clone.
	newHead := pushNewCommit(t, bare, "main", "new.txt", "from-remote\n")

	factory := t.TempDir()
	if err := Main(ctx, MainOptions{Factory: factory, Repo: "app", Checkout: checkout}); err != nil {
		t.Fatalf("Main: %v", err)
	}
	if got := runGit(t, filepath.Join(factory, "wt", "app", "_main"), "rev-parse", "HEAD"); got != newHead {
		t.Fatalf("_main HEAD = %s, want %s", got, newHead)
	}

	// Push another commit and test custom REMOTE=upstream with Add and Integration.
	bare2, checkout2 := makeRepoFixture(t, "main")
	runGit(t, checkout2, "remote", "rename", "origin", "upstream")
	origHead2 := runGit(t, checkout2, "rev-parse", "HEAD")
	newHead2 := pushNewCommit(t, bare2, "main", "up.txt", "upstream-v2\n")

	factory2 := t.TempDir()
	writeFactoryEnv(t, factory2, "REMOTE=upstream\n")
	if err := Add(ctx, AddOptions{Factory: factory2, Repo: "app", Checkout: checkout2, Feature: "f1"}); err != nil {
		t.Fatalf("Add(upstream): %v", err)
	}
	if got := runGit(t, filepath.Join(factory2, "wt", "app", "f1"), "rev-parse", "HEAD"); got != newHead2 {
		t.Fatalf("f1 HEAD = %s, want %s", got, newHead2)
	}
	if err := Integration(ctx, IntegrationOptions{Factory: factory2, Repo: "app", Checkout: checkout2}); err != nil {
		t.Fatalf("Integration(upstream): %v", err)
	}
	if got := runGit(t, filepath.Join(factory2, "wt", "app", "_integration"), "rev-parse", "HEAD"); got != newHead2 {
		t.Fatalf("_integration HEAD = %s, want %s", got, newHead2)
	}

	// Verify both checkouts kept their original branch, HEAD, and working tree.
	if got := runGit(t, checkout, "branch", "--show-current"); got != "main" {
		t.Fatalf("checkout branch = %q, want main", got)
	}
	if got := runGit(t, checkout, "rev-parse", "HEAD"); got != origHead {
		t.Fatalf("checkout HEAD = %s, want %s", got, origHead)
	}
	data, err := os.ReadFile(dirtyFile)
	if err != nil || string(data) != "local-edit\n" {
		t.Fatalf("checkout working tree changed: %q, %v", string(data), err)
	}
	if got := runGit(t, checkout2, "rev-parse", "HEAD"); got != origHead2 {
		t.Fatalf("checkout2 HEAD = %s, want %s", got, origHead2)
	}
}

func TestWorktree_R1_AC4_FetchFailureRefuses(t *testing.T) {
	ctx := context.Background()
	_, checkout := makeRepoFixture(t, "main")
	runGit(t, checkout, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "missing.git"))

	factory := t.TempDir()
	var out bytes.Buffer
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"main", Main(ctx, MainOptions{Factory: factory, Repo: "app", Checkout: checkout, Stdout: &out})},
		{"add", Add(ctx, AddOptions{Factory: factory, Repo: "app", Checkout: checkout, Feature: "f", Stdout: &out})},
		{"integration", Integration(ctx, IntegrationOptions{Factory: factory, Repo: "app", Checkout: checkout, Stdout: &out})},
	} {
		if tc.err == nil {
			t.Errorf("%s succeeded despite broken remote", tc.name)
			continue
		}
		if !strings.Contains(tc.err.Error(), "origin") || !strings.Contains(tc.err.Error(), checkout) {
			t.Errorf("%s err = %v, want remote and checkout named", tc.name, tc.err)
		}
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
	if _, err := os.Stat(filepath.Join(factory, "wt")); !os.IsNotExist(err) {
		t.Fatalf("wt/ should not exist after fetch failure")
	}
}

func TestWorktree_R1_AC5_BaseResolutionAndUnresolvable(t *testing.T) {
	ctx := context.Background()

	// Case 1: origin/HEAD points to origin/trunk.
	bareTrunk, checkoutTrunk := makeRepoFixture(t, "trunk")
	trunkHead := runGit(t, checkoutTrunk, "rev-parse", "HEAD")
	factory1 := t.TempDir()
	if err := Main(ctx, MainOptions{Factory: factory1, Repo: "app", Checkout: checkoutTrunk}); err != nil {
		t.Fatalf("Main(trunk): %v", err)
	}
	if got := runGit(t, filepath.Join(factory1, "wt", "app", "_main"), "rev-parse", "HEAD"); got != trunkHead {
		t.Fatalf("trunk _main HEAD = %s, want %s", got, trunkHead)
	}

	// Case 2: origin/HEAD absent -> falls back to origin/main.
	bareMain, checkoutMain := makeRepoFixture(t, "main")
	runGit(t, checkoutMain, "remote", "set-head", "origin", "-d")
	mainHead := runGit(t, checkoutMain, "rev-parse", "HEAD")
	factory2 := t.TempDir()
	if err := Add(ctx, AddOptions{Factory: factory2, Repo: "app", Checkout: checkoutMain, Feature: "f-main"}); err != nil {
		t.Fatalf("Add(no origin/HEAD): %v", err)
	}
	if got := runGit(t, filepath.Join(factory2, "wt", "app", "f-main"), "rev-parse", "HEAD"); got != mainHead {
		t.Fatalf("f-main HEAD = %s, want %s", got, mainHead)
	}

	// Case 3: explicit --base overrides remote HEAD.
	secondCommit := pushNewCommit(t, bareTrunk, "trunk", "two.txt", "two\n")
	if err := Add(ctx, AddOptions{Factory: factory1, Repo: "app", Checkout: checkoutTrunk, Feature: "at-old", Base: trunkHead}); err != nil {
		t.Fatalf("Add(--base): %v", err)
	}
	if got := runGit(t, filepath.Join(factory1, "wt", "app", "at-old"), "rev-parse", "HEAD"); got != trunkHead || got == secondCommit {
		t.Fatalf("at-old HEAD = %s, want %s (not %s)", got, trunkHead, secondCommit)
	}

	// Case 4: unresolvable --base fails before creating wt/<repo> or branch.
	_ = bareMain
	factory3 := t.TempDir()
	if err := Add(ctx, AddOptions{Factory: factory3, Repo: "app", Checkout: checkoutMain, Feature: "badbase", Base: "refs/heads/no-such-base"}); err == nil {
		t.Fatalf("Add with unresolvable --base succeeded, want error")
	}
	if _, err := os.Stat(filepath.Join(factory3, "wt")); !os.IsNotExist(err) {
		t.Fatalf("wt/ should not exist on unresolvable --base")
	}
	if out := runGit(t, checkoutMain, "branch", "--list", "badbase"); out != "" {
		t.Fatalf("branch badbase was created despite unresolvable --base")
	}
}

func TestWorktree_R1_AC6_MainCreatesDetachedWorktree(t *testing.T) {
	ctx := context.Background()
	_, checkout := makeRepoFixture(t, "main")
	branchesBefore := runGit(t, checkout, "branch", "--list")
	headFull := runGit(t, checkout, "rev-parse", "HEAD")

	factory := t.TempDir()
	var out bytes.Buffer
	if err := Main(ctx, MainOptions{Factory: factory, Repo: "app", Checkout: checkout, Stdout: &out}); err != nil {
		t.Fatalf("Main: %v", err)
	}
	dst := filepath.Join(factory, "wt", "app", "_main")
	if got := runGit(t, dst, "rev-parse", "HEAD"); got != headFull {
		t.Fatalf("_main HEAD = %s, want %s", got, headFull)
	}
	if got := runGit(t, dst, "branch", "--show-current"); got != "" {
		t.Fatalf("_main branch = %q, want detached", got)
	}
	if got := runGit(t, checkout, "branch", "--list"); got != branchesBefore {
		t.Fatalf("checkout branches changed: %q vs %q", got, branchesBefore)
	}
	short := runGit(t, dst, "rev-parse", "--short", "HEAD")
	want := fmt.Sprintf("worktree: %s at %s (origin/main, detached; nobody works here)\n", dst, short)
	if out.String() != want {
		t.Fatalf("stdout = %q, want %q", out.String(), want)
	}
}

func TestWorktree_R1_AC7_MainUpdatesExistingWorktree(t *testing.T) {
	ctx := context.Background()
	bare, checkout := makeRepoFixture(t, "main")
	factory := t.TempDir()

	if err := Main(ctx, MainOptions{Factory: factory, Repo: "app", Checkout: checkout}); err != nil {
		t.Fatalf("first Main: %v", err)
	}
	newHead := pushNewCommit(t, bare, "main", "file.txt", "v2\n")

	var out bytes.Buffer
	if err := Main(ctx, MainOptions{Factory: factory, Repo: "app", Checkout: checkout, Stdout: &out}); err != nil {
		t.Fatalf("second Main: %v", err)
	}
	dst := filepath.Join(factory, "wt", "app", "_main")
	if got := runGit(t, dst, "rev-parse", "HEAD"); got != newHead {
		t.Fatalf("updated _main HEAD = %s, want %s", got, newHead)
	}
	if got := runGit(t, dst, "branch", "--show-current"); got != "" {
		t.Fatalf("updated _main branch = %q, want detached", got)
	}
	short := runGit(t, dst, "rev-parse", "--short", "HEAD")
	want := fmt.Sprintf("worktree: %s at %s (origin/main, detached; nobody works here)\n", dst, short)
	if out.String() != want {
		t.Fatalf("stdout = %q, want %q", out.String(), want)
	}
}

func TestWorktree_R1_AC8_MainRefusesInvalidOrDirtyTarget(t *testing.T) {
	ctx := context.Background()
	bare, checkout := makeRepoFixture(t, "main")

	// 1. Regular file at _main.
	factoryFile := t.TempDir()
	dstFile := filepath.Join(factoryFile, "wt", "app", "_main")
	if err := os.MkdirAll(filepath.Dir(dstFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dstFile, []byte("keep-file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Main(ctx, MainOptions{Factory: factoryFile, Repo: "app", Checkout: checkout, Stdout: &out}); err == nil {
		t.Fatalf("Main succeeded over regular file")
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
	if data, err := os.ReadFile(dstFile); err != nil || string(data) != "keep-file\n" {
		t.Fatalf("regular file altered: %q, %v", string(data), err)
	}

	// 2. Symlink at _main pointing to a real git clone of bare.
	factorySym := t.TempDir()
	targetRoot := t.TempDir()
	target := filepath.Join(targetRoot, "real-clone")
	runGit(t, targetRoot, "clone", bare, target)
	targetHead := runGit(t, target, "rev-parse", "HEAD")
	dstSym := filepath.Join(factorySym, "wt", "app", "_main")
	if err := os.MkdirAll(filepath.Dir(dstSym), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, dstSym); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := Main(ctx, MainOptions{Factory: factorySym, Repo: "app", Checkout: checkout, Stdout: &out}); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Main over symlink: err = %v, want error naming symlink", err)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
	if info, err := os.Lstat(dstSym); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink was altered")
	}
	if got := runGit(t, target, "branch", "--show-current"); got != "main" {
		t.Fatalf("symlink target branch = %q, want main", got)
	}
	if got := runGit(t, target, "rev-parse", "HEAD"); got != targetHead {
		t.Fatalf("symlink target HEAD = %s, want %s", got, targetHead)
	}

	// 3. Plain non-git directory inside a parent git repo that has origin/main.
	parentRoot := t.TempDir()
	parentGit := filepath.Join(parentRoot, "parent-repo")
	runGit(t, parentRoot, "clone", bare, parentGit)
	parentHead := runGit(t, parentGit, "rev-parse", "HEAD")
	dstPlain := filepath.Join(parentGit, "wt", "app", "_main")
	if err := os.MkdirAll(dstPlain, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(dstPlain, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("keep-dir\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := Main(ctx, MainOptions{Factory: parentGit, Repo: "app", Checkout: checkout, Stdout: &out}); err == nil || !strings.Contains(err.Error(), "not a git worktree") {
		t.Fatalf("Main over plain non-git dir inside parent git repo: err = %v, want error naming not a git worktree", err)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
	if got := runGit(t, parentGit, "branch", "--show-current"); got != "main" {
		t.Fatalf("parent git repo branch = %q, want main", got)
	}
	if got := runGit(t, parentGit, "rev-parse", "HEAD"); got != parentHead {
		t.Fatalf("parent git repo HEAD = %s, want %s", got, parentHead)
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep-dir\n" {
		t.Fatalf("plain dir altered: %q, %v", string(data), err)
	}

	// 4. Existing _main with uncommitted conflicting change.
	factoryDirty := t.TempDir()
	if err := Main(ctx, MainOptions{Factory: factoryDirty, Repo: "app", Checkout: checkout}); err != nil {
		t.Fatalf("initial Main: %v", err)
	}
	dstDirty := filepath.Join(factoryDirty, "wt", "app", "_main")
	if err := os.WriteFile(filepath.Join(dstDirty, "file.txt"), []byte("dirty-local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pushNewCommit(t, bare, "main", "file.txt", "remote-conflict\n")
	out.Reset()
	if err := Main(ctx, MainOptions{Factory: factoryDirty, Repo: "app", Checkout: checkout, Stdout: &out}); err == nil {
		t.Fatalf("Main succeeded despite conflicting local modification")
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
	if data, err := os.ReadFile(filepath.Join(dstDirty, "file.txt")); err != nil || string(data) != "dirty-local\n" {
		t.Fatalf("dirty _main content overwritten: %q, %v", string(data), err)
	}
}

func TestWorktree_R1_AC9_AddBranchNamingAndNoTrack(t *testing.T) {
	ctx := context.Background()
	_, checkout := makeRepoFixture(t, "main")

	// 1. Default naming (<feature>).
	factory1 := t.TempDir()
	var out1 bytes.Buffer
	if err := Add(ctx, AddOptions{Factory: factory1, Repo: "app", Checkout: checkout, Feature: "feat-default", Stdout: &out1}); err != nil {
		t.Fatalf("Add default: %v", err)
	}
	dst1 := filepath.Join(factory1, "wt", "app", "feat-default")
	if got := runGit(t, dst1, "branch", "--show-current"); got != "feat-default" {
		t.Fatalf("branch = %q, want feat-default", got)
	}
	if out, err := exec.Command("git", "-C", dst1, "rev-parse", "--abbrev-ref", "@{upstream}").CombinedOutput(); err == nil {
		t.Fatalf("expected no upstream, got %q", strings.TrimSpace(string(out)))
	}
	short1 := runGit(t, dst1, "rev-parse", "--short", "HEAD")
	want1 := fmt.Sprintf("worktree: %s on feat-default from origin/main (%s)\n", dst1, short1)
	if out1.String() != want1 {
		t.Fatalf("stdout = %q, want %q", out1.String(), want1)
	}

	// 2. BRANCH_PREFIX naming (<prefix>/<feature>).
	factory2 := t.TempDir()
	writeFactoryEnv(t, factory2, "BRANCH_PREFIX=wf\n")
	var out2 bytes.Buffer
	if err := Add(ctx, AddOptions{Factory: factory2, Repo: "app", Checkout: checkout, Feature: "feat-prefixed", Stdout: &out2}); err != nil {
		t.Fatalf("Add prefixed: %v", err)
	}
	dst2 := filepath.Join(factory2, "wt", "app", "feat-prefixed")
	if got := runGit(t, dst2, "branch", "--show-current"); got != "wf/feat-prefixed" {
		t.Fatalf("branch = %q, want wf/feat-prefixed", got)
	}
	if _, err := exec.Command("git", "-C", dst2, "rev-parse", "--abbrev-ref", "@{upstream}").CombinedOutput(); err == nil {
		t.Fatalf("expected no upstream on prefixed branch")
	}

	// 3. Explicit --branch overrides BRANCH_PREFIX.
	var out3 bytes.Buffer
	if err := Add(ctx, AddOptions{Factory: factory2, Repo: "app", Checkout: checkout, Feature: "feat-custom", Branch: "custom/name", Stdout: &out3}); err != nil {
		t.Fatalf("Add --branch: %v", err)
	}
	dst3 := filepath.Join(factory2, "wt", "app", "feat-custom")
	if got := runGit(t, dst3, "branch", "--show-current"); got != "custom/name" {
		t.Fatalf("branch = %q, want custom/name", got)
	}
	if got := runGit(t, checkout, "branch", "--show-current"); got != "main" {
		t.Fatalf("checkout branch moved to %q, want main", got)
	}
}

func TestWorktree_R1_AC10_IntegrationSlugAndBranchNaming(t *testing.T) {
	ctx := context.Background()
	_, checkout := makeRepoFixture(t, "main")

	// 1. ROUND + BRANCH_PREFIX.
	factory1 := t.TempDir()
	writeFactoryEnv(t, factory1, "ROUND=\"Test Round 1\"\nBRANCH_PREFIX=wf\n")
	var out1 bytes.Buffer
	if err := Integration(ctx, IntegrationOptions{Factory: factory1, Repo: "app", Checkout: checkout, Stdout: &out1}); err != nil {
		t.Fatalf("Integration(ROUND+BRANCH_PREFIX): %v", err)
	}
	dst1 := filepath.Join(factory1, "wt", "app", "_integration")
	if got := runGit(t, dst1, "branch", "--show-current"); got != "wf/integration-test-round-1" {
		t.Fatalf("branch = %q, want wf/integration-test-round-1", got)
	}
	if _, err := exec.Command("git", "-C", dst1, "rev-parse", "--abbrev-ref", "@{upstream}").CombinedOutput(); err == nil {
		t.Fatalf("expected no upstream on integration branch")
	}
	short1 := runGit(t, dst1, "rev-parse", "--short", "HEAD")
	want1 := fmt.Sprintf("worktree: %s on wf/integration-test-round-1 from origin/main (%s); local only, never push it\n", dst1, short1)
	if out1.String() != want1 {
		t.Fatalf("stdout = %q, want %q", out1.String(), want1)
	}

	// 2. Unset ROUND and empty BRANCH_PREFIX -> integration-round.
	factory2 := t.TempDir()
	var out2 bytes.Buffer
	if err := Integration(ctx, IntegrationOptions{Factory: factory2, Repo: "app", Checkout: checkout, Stdout: &out2}); err != nil {
		t.Fatalf("Integration(default): %v", err)
	}
	dst2 := filepath.Join(factory2, "wt", "app", "_integration")
	if got := runGit(t, dst2, "branch", "--show-current"); got != "integration-round" {
		t.Fatalf("branch = %q, want integration-round", got)
	}

	// 3. Explicit --branch overrides both.
	factory3 := t.TempDir()
	writeFactoryEnv(t, factory3, "ROUND=\"Test Round 1\"\nBRANCH_PREFIX=wf\n")
	var out3 bytes.Buffer
	if err := Integration(ctx, IntegrationOptions{Factory: factory3, Repo: "app", Checkout: checkout, Branch: "custom", Stdout: &out3}); err != nil {
		t.Fatalf("Integration(--branch): %v", err)
	}
	dst3 := filepath.Join(factory3, "wt", "app", "_integration")
	if got := runGit(t, dst3, "branch", "--show-current"); got != "custom" {
		t.Fatalf("branch = %q, want custom", got)
	}
	if !strings.Contains(out3.String(), "local only, never push it") {
		t.Fatalf("stdout missing local-only note: %q", out3.String())
	}
}

func TestWorktree_R1_AC11_IntegrationEmptySlugRefusal(t *testing.T) {
	ctx := context.Background()
	_, checkout := makeRepoFixture(t, "main")
	factory := t.TempDir()
	writeFactoryEnv(t, factory, "ROUND=\"---\"\n")

	var out bytes.Buffer
	err := Integration(ctx, IntegrationOptions{Factory: factory, Repo: "app", Checkout: checkout, Stdout: &out})
	if err == nil {
		t.Fatalf("Integration with ROUND=--- succeeded, want error")
	}
	if !strings.Contains(err.Error(), "ROUND") || !strings.Contains(err.Error(), "--branch") {
		t.Fatalf("err = %v, want ROUND and --branch named", err)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
	if _, statErr := os.Stat(filepath.Join(factory, "wt")); !os.IsNotExist(statErr) {
		t.Fatalf("wt/ should not exist after empty-slug refusal")
	}

	// Passing --branch custom succeeds.
	if err := Integration(ctx, IntegrationOptions{Factory: factory, Repo: "app", Checkout: checkout, Branch: "custom", Stdout: &out}); err != nil {
		t.Fatalf("Integration(--branch custom) failed: %v", err)
	}
	if got := runGit(t, filepath.Join(factory, "wt", "app", "_integration"), "branch", "--show-current"); got != "custom" {
		t.Fatalf("branch = %q, want custom", got)
	}
}

func TestWorktree_R2_AC1_DestinationExistsRefusal(t *testing.T) {
	ctx := context.Background()
	_, checkout := makeRepoFixture(t, "main")

	kinds := []struct {
		name  string
		setup func(dst string)
	}{
		{"dir", func(dst string) {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dst, "keep"), []byte("ok"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"file", func(dst string) {
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dst, []byte("ok"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"symlink", func(dst string) {
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), dst); err != nil {
				t.Fatal(err)
			}
		}},
		{"dangling-symlink", func(dst string) {
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(t.TempDir(), "nonexistent"), dst); err != nil {
				t.Fatal(err)
			}
		}},
	}

	for _, k := range kinds {
		factory := t.TempDir()
		addDst := filepath.Join(factory, "wt", "app", "feat-"+k.name)
		k.setup(addDst)
		var out bytes.Buffer
		err := Add(ctx, AddOptions{Factory: factory, Repo: "app", Checkout: checkout, Feature: "feat-" + k.name, Stdout: &out})
		if err == nil || !strings.Contains(err.Error(), addDst) {
			t.Errorf("Add over %s: err = %v, want error naming %s", k.name, err, addDst)
		}
		if runGit(t, checkout, "branch", "--list", "feat-"+k.name) != "" {
			t.Errorf("Add over %s created branch", k.name)
		}

		intDst := filepath.Join(factory, "wt", "app", "_integration")
		k.setup(intDst)
		err = Integration(ctx, IntegrationOptions{Factory: factory, Repo: "app", Checkout: checkout, Branch: "int-" + k.name, Stdout: &out})
		if err == nil || !strings.Contains(err.Error(), intDst) {
			t.Errorf("Integration over %s: err = %v, want error naming %s", k.name, err, intDst)
		}
		if runGit(t, checkout, "branch", "--list", "int-"+k.name) != "" {
			t.Errorf("Integration over %s created branch", k.name)
		}
	}
}

func TestWorktree_R2_AC2_LocalBranchExistsRefusal(t *testing.T) {
	ctx := context.Background()
	_, checkout := makeRepoFixture(t, "main")
	runGit(t, checkout, "branch", "taken-local")

	factory := t.TempDir()
	var out bytes.Buffer
	err := Add(ctx, AddOptions{Factory: factory, Repo: "app", Checkout: checkout, Feature: "taken-local", Stdout: &out})
	if err == nil || !strings.Contains(err.Error(), "taken-local") || !strings.Contains(err.Error(), checkout) || !strings.Contains(err.Error(), "--branch") {
		t.Fatalf("Add local conflict err = %v, want branch, checkout, and --branch named", err)
	}
	if _, statErr := os.Stat(filepath.Join(factory, "wt", "app", "taken-local")); !os.IsNotExist(statErr) {
		t.Fatalf("destination was created on local branch conflict")
	}

	err = Integration(ctx, IntegrationOptions{Factory: factory, Repo: "app", Checkout: checkout, Branch: "taken-local", Stdout: &out})
	if err == nil || !strings.Contains(err.Error(), "taken-local") || !strings.Contains(err.Error(), checkout) || !strings.Contains(err.Error(), "--branch") {
		t.Fatalf("Integration local conflict err = %v, want branch, checkout, and --branch named", err)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
}

func TestWorktree_R2_AC3_RemoteBranchExistsRefusal(t *testing.T) {
	ctx := context.Background()
	bare, checkout := makeRepoFixture(t, "main")

	// Push branch only to bare remote so checkout does not have refs/heads/remote-taken.
	other := filepath.Join(t.TempDir(), "other")
	runGit(t, filepath.Dir(other), "clone", bare, other)
	runGit(t, other, "checkout", "-b", "remote-taken")
	runGit(t, other, "push", "origin", "remote-taken")

	factory := t.TempDir()
	var out bytes.Buffer
	err := Add(ctx, AddOptions{Factory: factory, Repo: "app", Checkout: checkout, Feature: "remote-taken", Stdout: &out})
	if err == nil || !strings.Contains(err.Error(), "remote-taken") || !strings.Contains(err.Error(), "origin") || !strings.Contains(err.Error(), "--branch") {
		t.Fatalf("Add remote conflict err = %v, want branch, remote, and --branch named", err)
	}
	if runGit(t, checkout, "branch", "--list", "remote-taken") != "" {
		t.Fatalf("Add created local branch despite remote conflict")
	}
	if _, statErr := os.Stat(filepath.Join(factory, "wt")); !os.IsNotExist(statErr) {
		t.Fatalf("wt/ should not exist after remote branch conflict")
	}

	err = Integration(ctx, IntegrationOptions{Factory: factory, Repo: "app", Checkout: checkout, Branch: "remote-taken", Stdout: &out})
	if err == nil || !strings.Contains(err.Error(), "remote-taken") || !strings.Contains(err.Error(), "origin") || !strings.Contains(err.Error(), "--branch") {
		t.Fatalf("Integration remote conflict err = %v, want branch, remote, and --branch named", err)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
}

func TestWorktree_R2_AC4_RemoteCheckErrorRefusal(t *testing.T) {
	ctx := context.Background()
	_, checkout := makeRepoFixture(t, "main")
	factory := t.TempDir()

	installFakeGitShim(t, `
for a in "$@"; do
  if [ "$a" = "ls-remote" ]; then
    echo "fatal: remote transport failure" >&2
    exit 128
  fi
done
exec "$REAL_GIT" "$@"
`)

	var out bytes.Buffer
	err := Add(ctx, AddOptions{Factory: factory, Repo: "app", Checkout: checkout, Feature: "f-err", Stdout: &out})
	if err == nil || !strings.Contains(err.Error(), "origin") {
		t.Fatalf("Add ls-remote exit 128 err = %v, want error naming origin", err)
	}
	if runGit(t, checkout, "branch", "--list", "f-err") != "" {
		t.Fatalf("Add created local branch despite ls-remote failure")
	}
	if _, statErr := os.Stat(filepath.Join(factory, "wt")); !os.IsNotExist(statErr) {
		t.Fatalf("wt/ should not exist after ls-remote failure")
	}

	err = Integration(ctx, IntegrationOptions{Factory: factory, Repo: "app", Checkout: checkout, Branch: "int-err", Stdout: &out})
	if err == nil || !strings.Contains(err.Error(), "origin") {
		t.Fatalf("Integration ls-remote exit 128 err = %v, want error naming origin", err)
	}
	if runGit(t, checkout, "branch", "--list", "int-err") != "" {
		t.Fatalf("Integration created local branch despite ls-remote failure")
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
}
