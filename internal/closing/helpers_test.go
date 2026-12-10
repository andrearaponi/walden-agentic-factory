package closing

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

const (
	testSHA1 = "66fed9d0000000000000000000000000000000a1"
	testSHA2 = "8e20abf0000000000000000000000000000000b2"
	testTree = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"
)

type testFixture struct {
	t       *testing.T
	dir     string
	product string
	locks   string
}

func newTestFixture(t *testing.T, roundName string) *testFixture {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"board", "state", "bin"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	locks := filepath.Join(t.TempDir(), "locks")
	if err := os.MkdirAll(locks, 0o755); err != nil {
		t.Fatal(err)
	}
	product := filepath.Join(t.TempDir(), "product")
	if err := os.MkdirAll(filepath.Join(product, "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "team.tsv"), "wf-orchestrator\torchestrator\tpi\nwf-impl\timplementer\tclaude\n")
	writeTestFile(t, filepath.Join(dir, "factory.env"), "ROUND=\""+roundName+"\"\nLOCK_DIR=\""+locks+"\"\n")
	writeTestFile(t, filepath.Join(dir, "state", "origin"), "product: "+product+"\n")
	writeTestFile(t, filepath.Join(dir, "PLAN.md"), "# Plan\n\nFactory folder: `"+dir+"`\n")
	writeTestFile(t, filepath.Join(dir, "RETRO.md"), "# Retro\n\n## Actions\n\n| Action | Owner |\n| --- | --- |\n| Fix foo | wf-impl |\n")
	return &testFixture{t: t, dir: dir, product: product, locks: locks}
}

func (f *testFixture) defaultOpts(stdout, stderr *bytes.Buffer) Options {
	return Options{
		Now:  func() time.Time { return time.Date(2026, 12, 9, 12, 34, 0, 0, time.UTC) },
		Zone: time.UTC,
		Metrics: func(_ context.Context, _ string) (string, error) {
			return "## Numbers of the round\n\n- Operator: 0 decisions recorded: 0 as recommended, 0 changed. Still open: 0 blocking, 0 non-blocking questions, 0 of them decided by default.\n", nil
		},
		Stdout: stdout,
		Stderr: stderr,
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func runGit(t *testing.T, dir string, args ...string) string {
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

func makeBareAndCheckout(t *testing.T, name string) (bare, checkout string) {
	t.Helper()
	root := t.TempDir()
	bare = filepath.Join(root, name+".git")
	checkout = filepath.Join(root, name)
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, bare, "init", "--bare", "-b", "main")
	runGit(t, root, "clone", bare, checkout)
	writeTestFile(t, filepath.Join(checkout, "f.txt"), "initial\n")
	runGit(t, checkout, "add", "f.txt")
	runGit(t, checkout, "commit", "-m", "init")
	runGit(t, checkout, "push", "-u", "origin", "main")
	runGit(t, checkout, "remote", "set-head", "origin", "main")
	return bare, checkout
}

func addWorktree(t *testing.T, checkout, wtPath, branch, startPoint string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(wtPath), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, checkout, "worktree", "add", "-b", branch, wtPath, startPoint)
}

type dirEntryStat struct {
	size  int64
	mtime time.Time
	isDir bool
}

func snapshotDir(t *testing.T, root string) map[string]dirEntryStat {
	t.Helper()
	snap := make(map[string]dirEntryStat)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		snap[rel] = dirEntryStat{size: info.Size(), mtime: info.ModTime(), isDir: info.IsDir()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

type evBuilder struct {
	t   *testing.T
	dir string
	now time.Time
	log *eventlog.Log
}

func newEvBuilder(t *testing.T, dir string) *evBuilder {
	t.Helper()
	b := &evBuilder{t: t, dir: dir, now: time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)}
	log, err := eventlog.Open(dir, func() time.Time { return b.now }, "0.5.0")
	if err != nil {
		t.Fatal(err)
	}
	b.log = log
	return b
}

func (b *evBuilder) append(actor, typ, item string, data map[string]any, ref int64) board.Event {
	b.t.Helper()
	e := board.Event{Actor: actor, Type: typ}
	if item != "" {
		e.Item = &item
	}
	if ref != 0 {
		e.Ref = &ref
	}
	if data != nil {
		raw, err := json.Marshal(data)
		if err != nil {
			b.t.Fatal(err)
		}
		e.Data = raw
	}
	w, err := b.log.Append(e, nil)
	if err != nil {
		b.t.Fatalf("Append(%s, %q): %v", typ, item, err)
	}
	b.now = b.now.Add(time.Duration(60e9))
	return w
}

func (b *evBuilder) addItem(id, repo, wtName string) {
	b.t.Helper()
	b.append("wf-orchestrator", "item.added", id, map[string]any{
		"title":   "Item " + id,
		"kind":    "feature",
		"feature": wtName,
		"source":  "PLAN.md",
		"worktrees": []any{
			map[string]any{
				"repo":   repo,
				"path":   "wt/" + repo + "/" + wtName,
				"branch": wtName,
				"base":   "origin/main",
			},
		},
	}, 0)
}

func (b *evBuilder) markDelivered(id, repo, wtName string) {
	b.t.Helper()
	b.append("wf-orchestrator", "merge.requested", id, map[string]any{
		"repo": repo, "branch": wtName, "commit": testSHA1, "against": testSHA2, "tree": testTree,
	}, 0)
	b.append("assistant", "merge.done", id, map[string]any{
		"repo": repo, "commit": testSHA2, "tree": testTree, "as_predicted": true,
	}, 0)
	b.append("assistant", "delivery.merged", "", map[string]any{"head": testSHA2}, 0)
}
