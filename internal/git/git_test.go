package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// own is the test's own git: no expected value comes from the package under test.
func own(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, dir, file, content string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	own(t, dir, "add", file)
	own(t, dir, "commit", "-q", "-m", file)
	return own(t, dir, "rev-parse", "HEAD")
}

// repository makes a repository on the branch main, with one commit.
func repository(t *testing.T) (dir, first string) {
	t.Helper()
	config := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(config, []byte("[user]\n\tname = t\n\temail = t@example.invalid\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir = t.TempDir()
	own(t, dir, "init", "-q", "-b", "main")
	return dir, commit(t, dir, "a", "one\ntwo\nthree\n")
}

func TestCommands_Git_ResolveHeadTopLevelShowAndTree(t *testing.T) {
	dir, first := repository(t)

	full, err := Resolve(dir, first[:7])
	if err != nil || full != first {
		t.Errorf("Resolve: %q, %v; want %q", full, err, first)
	}
	if _, err := Resolve(dir, "0123abc"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Resolve of an absent commit: %v", err)
	}
	// A tree is not a commit.
	if _, err := Resolve(dir, own(t, dir, "rev-parse", "HEAD^{tree}")); !errors.Is(err, ErrNotFound) {
		t.Errorf("Resolve of a tree: %v", err)
	}
	if _, err := Resolve(t.TempDir(), first); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("Resolve outside a repository: %v", err)
	}

	if head, err := Head(dir); err != nil || head != first {
		t.Errorf("Head: %q, %v", head, err)
	}

	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if top, err := TopLevel(sub); err != nil || top != real {
		t.Errorf("TopLevel: %q, %v; want %q", top, err, real)
	}
	if _, err := TopLevel(t.TempDir()); err == nil {
		t.Error("TopLevel outside a repository: no error")
	}

	if content, err := Show(dir, first, "a"); err != nil || string(content) != "one\ntwo\nthree\n" {
		t.Errorf("Show: %q, %v", content, err)
	}
	if _, err := Show(dir, first, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Show of an absent file: %v", err)
	}

	if tree, err := Tree(dir, first); err != nil || tree != own(t, dir, "rev-parse", first+"^{tree}") {
		t.Errorf("Tree: %q, %v", tree, err)
	}
}

func TestCommands_Git_ParentsAndMergeTree(t *testing.T) {
	dir, base := repository(t)
	own(t, dir, "checkout", "-q", "-b", "side")
	side := commit(t, dir, "b", "side\n")
	own(t, dir, "checkout", "-q", "-b", "clash", base)
	clash := commit(t, dir, "a", "ONE\ntwo\nthree\n")
	own(t, dir, "checkout", "-q", "main")
	main := commit(t, dir, "a", "uno\ntwo\nthree\n")

	tree, conflicts, err := MergeTree(dir, main, side)
	want := own(t, dir, "merge-tree", "--write-tree", main, side)
	if err != nil || len(conflicts) != 0 || tree != want {
		t.Errorf("MergeTree: %q %v %v; want %q", tree, conflicts, err, want)
	}
	_, conflicts, err = MergeTree(dir, main, clash)
	if err != nil || !reflect.DeepEqual(conflicts, []string{"a"}) {
		t.Errorf("MergeTree with a conflict: %v %v", conflicts, err)
	}
	if _, _, err := MergeTree(dir, main, "0123abc"); err == nil {
		t.Error("MergeTree of an absent commit: no error")
	}

	own(t, dir, "merge", "-q", "--no-ff", "-m", "merge side", side)
	merge := own(t, dir, "rev-parse", "HEAD")
	later := commit(t, dir, "c", "later\n")
	got, err := Parents(dir, main, later)
	wanted := []Commit{{ID: merge, Parents: []string{main, side}}, {ID: later, Parents: []string{merge}}}
	if err != nil || !reflect.DeepEqual(got, wanted) {
		t.Errorf("Parents, oldest first: %v, %v; want %v", got, err, wanted)
	}
}

func TestCommands_Git_IsAncestor(t *testing.T) {
	dir, base := repository(t)
	own(t, dir, "checkout", "-q", "-b", "side")
	side := commit(t, dir, "b", "side\n")
	own(t, dir, "checkout", "-q", "main")
	head := commit(t, dir, "c", "main\n")

	for rev, want := range map[string]bool{base: true, head: true, side: false} {
		if got, err := IsAncestor(dir, rev, "HEAD"); err != nil || got != want {
			t.Errorf("IsAncestor(%s): %v, %v; want %v", rev, got, err, want)
		}
	}
	if _, err := IsAncestor(dir, "0123abc", "HEAD"); err == nil {
		t.Error("IsAncestor of an absent commit: no error")
	}
}

func TestStatus_GitHeadCommit(t *testing.T) {
	dir, _ := repository(t)
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-09T14:30:00Z")
	t.Setenv("GIT_AUTHOR_DATE", "2026-12-09T14:30:00Z")
	full := commit(t, dir, "timed", "content\n")

	wantShort := own(t, dir, "rev-parse", "--short", "HEAD")
	gotShort, gotTime, err := HeadCommit(dir)
	if err != nil {
		t.Fatalf("HeadCommit: %v", err)
	}
	if gotShort != wantShort || !strings.HasPrefix(full, gotShort) {
		t.Errorf("shortHash = %q, want %q (prefix of %q)", gotShort, wantShort, full)
	}
	wantTime := time.Date(2026, 12, 9, 14, 30, 0, 0, time.UTC)
	if !gotTime.Equal(wantTime) || gotTime.Location() != time.UTC {
		t.Errorf("commitTime = %v (%v), want %v (UTC)", gotTime, gotTime.Location(), wantTime)
	}

	if _, _, err := HeadCommit(t.TempDir()); err == nil {
		t.Error("HeadCommit outside a repository: expected error")
	}
}

func TestChecks_GitReadOnlyHelpers(t *testing.T) {
	dir, first := repository(t)
	if err := os.MkdirAll(filepath.Join(dir, ".walden", "evidence"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	evCommit := commit(t, dir, ".walden/evidence/feat.json", "{}\n")
	afterCommit := commit(t, dir, "docs/running.md", "updated\n")
	_ = commit(t, dir, ".walden/evidence/other.json", "{}\n")

	indexPath := filepath.Join(dir, ".git", "index")
	oldTime := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(indexPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	short, err := ShortHead(dir)
	if err != nil || short != own(t, dir, "rev-parse", "--short", "HEAD") {
		t.Fatalf("ShortHead = %q, %v", short, err)
	}
	porcelain, err := StatusPorcelain(dir)
	if err != nil || len(porcelain) != 0 {
		t.Fatalf("clean StatusPorcelain = %v, %v", porcelain, err)
	}
	tracked, err := TrackedFiles(dir)
	if err != nil || !reflect.DeepEqual(tracked, []string{".walden/evidence/feat.json", ".walden/evidence/other.json", "a", "docs/running.md"}) {
		t.Fatalf("TrackedFiles = %v, %v", tracked, err)
	}
	lastEv, err := LastCommitForPath(dir, ".walden/evidence/feat.json")
	if err != nil || lastEv != own(t, dir, "rev-parse", "--short", evCommit) {
		t.Fatalf("LastCommitForPath = %q, %v", lastEv, err)
	}
	noneEv, err := LastCommitForPath(dir, "does/not/exist")
	if err != nil || noneEv != "" {
		t.Fatalf("LastCommitForPath missing = %q, %v", noneEv, err)
	}
	count, err := RevListCount(dir, evCommit, "HEAD")
	if err != nil || count != 2 {
		t.Fatalf("RevListCount = %d, %v; want 2", count, err)
	}
	diffNames, err := DiffNamesExcluding(dir, evCommit, "HEAD", ".walden/evidence")
	if err != nil || !reflect.DeepEqual(diffNames, []string{"docs/running.md"}) {
		t.Fatalf("DiffNamesExcluding = %v, %v; want [docs/running.md]", diffNames, err)
	}
	_ = first
	_ = afterCommit

	// Make working tree dirty with modified tracked file and untracked file;
	// check leading spaces are preserved and .git/index mtime stays unchanged.
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	porcelain, err = StatusPorcelain(dir)
	if err != nil || !reflect.DeepEqual(porcelain, []string{" M a", "?? untracked.txt"}) {
		t.Fatalf("dirty StatusPorcelain = %q, %v", porcelain, err)
	}
	info, err := os.Stat(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(oldTime) {
		t.Fatalf(".git/index mtime changed: got %v, want %v", info.ModTime(), oldTime)
	}
}
