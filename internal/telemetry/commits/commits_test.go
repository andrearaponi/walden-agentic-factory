package commits

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func indSHA(text string, size int) string {
	sum := sha256.Sum256([]byte(text))
	out := hex.EncodeToString(sum[:])[:size]
	if strings.Trim(out, "0") == "" {
		out = out[:len(out)-1] + "1"
	}
	return out
}

func indTraceID(factoryDir, roundName, item string) string {
	abs, _ := filepath.Abs(factoryDir)
	realDir := evalPath(abs)
	rid := indSHA("walden-agentic-factory/round\x00"+realDir+"\x00"+roundName, 16)
	if item != "" {
		return indSHA("trace\x00"+rid+"\x00"+item, 32)
	}
	return indSHA("trace\x00"+rid, 32)
}

func gitRun(t *testing.T, dir string, extraEnv []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=Test Author",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test Author",
		"GIT_COMMITTER_EMAIL=test@example.com",
	}
	cmd.Env = append(env, extraEnv...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git -C %s %v failed: %v\n%s", dir, args, err, out)
	}
	return strings.TrimSpace(string(out))
}

type commitTestFactory struct {
	dir      string
	bare     string
	checkout string
	nextSeq  int
}

func marshalBoardEvent(t *testing.T, seq int64, at, actor, typ, item string, data map[string]any) []byte {
	t.Helper()
	rawData, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var itemPtr *string
	if item != "" {
		itemPtr = &item
	}
	ev := board.Event{
		Seq:   seq,
		At:    at,
		Actor: actor,
		Type:  typ,
		Item:  itemPtr,
		Data:  rawData,
	}
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newCommitFactory(t *testing.T) *commitTestFactory {
	t.Helper()
	t.Setenv("NO_PROXY", "127.0.0.1")
	base := t.TempDir()
	dir := filepath.Join(base, "factory")
	bare := filepath.Join(base, "repo.git")
	checkout := filepath.Join(base, "repo")
	for _, d := range []string{
		filepath.Join(dir, "board"),
		filepath.Join(dir, "wt"),
		bare,
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("ROUND=r-commits\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opened := marshalBoardEvent(t, 1, "2026-12-11T09:00:00.000Z", "factory", "log.opened", "", map[string]any{
		"format": 1, "round": "r-commits", "version": "0.6.0",
	})
	if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), append(opened, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	gitRun(t, bare, nil, "init", "--bare", "-b", "main")
	gitRun(t, base, nil, "clone", bare, checkout)
	if err := os.WriteFile(filepath.Join(checkout, "base.txt"), []byte("line1\nline2\nline3\nline4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, checkout, []string{"GIT_COMMITTER_DATE=1764840000 +0000"}, "add", "base.txt")
	gitRun(t, checkout, []string{"GIT_COMMITTER_DATE=1764840000 +0000"}, "commit", "-m", "initial base")
	gitRun(t, checkout, nil, "push", "-u", "origin", "main")
	gitRun(t, checkout, nil, "remote", "set-head", "origin", "main")

	return &commitTestFactory{
		dir:      dir,
		bare:     bare,
		checkout: checkout,
		nextSeq:  2,
	}
}

func (cf *commitTestFactory) addWorktree(t *testing.T, repo, name, branch string) string {
	t.Helper()
	wtDir := filepath.Join(cf.dir, "wt", repo, name)
	if err := os.MkdirAll(filepath.Dir(wtDir), 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, cf.checkout, nil, "worktree", "add", "-b", branch, wtDir, "origin/main")
	return wtDir
}

func (cf *commitTestFactory) addItem(t *testing.T, itemID, repo, wtRelPath, branch, holder string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(cf.dir, "board", "events.jsonl"), os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	ts1 := fmt.Sprintf("2026-12-11T09:%02d:00.000Z", cf.nextSeq)
	evAdd := marshalBoardEvent(t, int64(cf.nextSeq), ts1, "wf-orch", "item.added", itemID, map[string]any{
		"title":   "Item " + itemID,
		"kind":    "feature",
		"feature": branch,
		"source":  "PLAN.md",
		"worktrees": []any{
			map[string]any{"repo": repo, "path": wtRelPath, "branch": branch, "base": "origin/main"},
		},
	})
	cf.nextSeq++
	_, _ = f.Write(append(evAdd, '\n'))

	if holder != "" {
		ts2 := fmt.Sprintf("2026-12-11T09:%02d:00.000Z", cf.nextSeq)
		evAssign := marshalBoardEvent(t, int64(cf.nextSeq), ts2, "wf-orch", "item.assigned", itemID, map[string]any{
			"to":   holder,
			"step": "implementation",
		})
		cf.nextSeq++
		_, _ = f.Write(append(evAssign, '\n'))
	}
}

func (cf *commitTestFactory) commitFile(t *testing.T, wtDir, file, content, msg string, unixSec int64) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(wtDir, file), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{
		fmt.Sprintf("GIT_AUTHOR_DATE=%d +0000", unixSec),
		fmt.Sprintf("GIT_COMMITTER_DATE=%d +0000", unixSec),
	}
	gitRun(t, wtDir, env, "add", file)
	if msg == "" {
		gitRun(t, wtDir, env, "commit", "--allow-empty-message", "-m", "")
	} else {
		gitRun(t, wtDir, env, "commit", "-m", msg)
	}
	return gitRun(t, wtDir, nil, "rev-parse", "HEAD")
}

func (cf *commitTestFactory) exportWith(t *testing.T, col *telemetrytest.Collector, capture string, src *Source) error {
	t.Helper()
	env := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL}
	if capture != "" {
		env["FACTORY_OTEL_CAPTURE"] = capture
	}
	opts := telemetry.Options{
		LookupEnv: func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		},
	}
	if src != nil {
		opts.Sources = []telemetry.Source{src}
	}
	return telemetry.ExportPass(context.Background(), cf.dir, false, opts)
}

func commitLogs(col *telemetrytest.Collector) []map[string]any {
	var out []map[string]any
	for _, lg := range col.Logs() {
		if telemetrytest.AttrMap(lg["attributes"])["event.name"]["stringValue"] == "factory.git.commit" {
			out = append(out, lg)
		}
	}
	return out
}

func codeMetricMap(col *telemetrytest.Collector) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, m := range col.Metrics() {
		name, _ := m["name"].(string)
		if strings.HasPrefix(name, "factory.code.") {
			out[name] = m
		}
	}
	return out
}

func TestHooks_R11_AC1_UnpushedCommitsEmitLogs(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wt := cf.addWorktree(t, "repo", "feat", "feat")
	sha1 := cf.commitFile(t, wt, "a.txt", "one\n", "first", 1764843001)
	sha2 := cf.commitFile(t, wt, "b.txt", "two\n", "second", 1764843002)

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	logs := commitLogs(col)
	if len(logs) != 2 {
		t.Fatalf("got %d factory.git.commit logs, want 2", len(logs))
	}
	// Oldest-first export order (commits.go:429).
	r0 := telemetrytest.AttrMap(logs[0]["attributes"])["vcs.ref.head.revision"]["stringValue"]
	r1 := telemetrytest.AttrMap(logs[1]["attributes"])["vcs.ref.head.revision"]["stringValue"]
	if r0 != sha1 || r1 != sha2 {
		t.Fatalf("commit order = [%v, %v], want oldest-first [%s, %s]", r0, r1, sha1, sha2)
	}
}

func TestHooks_R11_AC2_CommitterTimestampExact(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wt := cf.addWorktree(t, "repo", "feat", "feat")
	cf.commitFile(t, wt, "a.txt", "one\n", "ts test", 1764843123)

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	logs := commitLogs(col)
	if len(logs) != 1 || logs[0]["timeUnixNano"] != "1764843123000000000" {
		t.Fatalf("timeUnixNano = %v, want 1764843123000000000", logs)
	}
}

func TestHooks_R11_AC3_CommitRevisionMatchesHEAD(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wt := cf.addWorktree(t, "repo", "feat", "feat")
	sha := cf.commitFile(t, wt, "a.txt", "one\n", "rev test", 1764843010)

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	logs := commitLogs(col)
	if len(logs) != 1 {
		t.Fatalf("got %d logs, want 1", len(logs))
	}
	attrs := telemetrytest.AttrMap(logs[0]["attributes"])
	if attrs["vcs.ref.head.revision"]["stringValue"] != sha {
		t.Fatalf("revision = %v, want %s", attrs["vcs.ref.head.revision"], sha)
	}
	if logs[0]["body"].(map[string]any)["stringValue"] != "commit "+sha[:12] {
		t.Fatalf("body = %#v, want commit %s", logs[0]["body"], sha[:12])
	}
}

func TestHooks_R11_AC4_BranchNameAndDetachedHEAD(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)

	// Branch name differing from folder name ("topic/renamed" in wt/repo/feat)
	wtBranch := cf.addWorktree(t, "repo", "feat", "topic/renamed")
	shaBranch := cf.commitFile(t, wtBranch, "a.txt", "one\n", "on branch", 1764843010)

	// Detached HEAD worktree
	wtDetached := cf.addWorktree(t, "repo", "det", "det-tmp")
	gitRun(t, wtDetached, nil, "checkout", "--detach", "HEAD")
	shaDetached := cf.commitFile(t, wtDetached, "b.txt", "two\n", "detached", 1764843020)

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	byRev := map[string]map[string]map[string]any{}
	for _, lg := range commitLogs(col) {
		a := telemetrytest.AttrMap(lg["attributes"])
		byRev[a["vcs.ref.head.revision"]["stringValue"].(string)] = a
	}
	if byRev[shaBranch]["vcs.ref.head.name"]["stringValue"] != "topic/renamed" {
		t.Fatalf("branch name = %#v, want topic/renamed", byRev[shaBranch]["vcs.ref.head.name"])
	}
	if _, hasName := byRev[shaDetached]["vcs.ref.head.name"]; hasName {
		t.Fatalf("detached HEAD must omit vcs.ref.head.name, got %#v", byRev[shaDetached]["vcs.ref.head.name"])
	}
}

func TestHooks_R11_AC5_WorktreeAttributeCleaned(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wt := cf.addWorktree(t, "repo", "feat", "feat")
	cf.commitFile(t, wt, "a.txt", "one\n", "wt attr", 1764843010)

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	attrs := telemetrytest.AttrMap(commitLogs(col)[0]["attributes"])
	if attrs["worktree"]["stringValue"] != "<factory>/wt/repo/feat" {
		t.Fatalf("worktree = %q, want <factory>/wt/repo/feat", attrs["worktree"]["stringValue"])
	}
}

func TestHooks_R11_AC6_MergeFlagTrueAndFalse(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wtA := cf.addWorktree(t, "repo", "feat-a", "feat-a")
	shaReg := cf.commitFile(t, wtA, "a.txt", "one\n", "regular", 1764843010)

	wtInt := cf.addWorktree(t, "repo", "_integration", "integration-test")
	env := []string{"GIT_AUTHOR_DATE=1764843020 +0000", "GIT_COMMITTER_DATE=1764843020 +0000"}
	gitRun(t, wtInt, env, "merge", "--no-ff", "-m", "merge feat-a", "feat-a")
	shaMerge := gitRun(t, wtInt, nil, "rev-parse", "HEAD")

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	byRev := map[string]map[string]map[string]any{}
	for _, lg := range commitLogs(col) {
		a := telemetrytest.AttrMap(lg["attributes"])
		byRev[a["vcs.ref.head.revision"]["stringValue"].(string)] = a
	}
	if byRev[shaReg]["factory.git.merge"]["boolValue"] != false {
		t.Fatalf("regular commit merge = %#v, want false", byRev[shaReg]["factory.git.merge"])
	}
	if byRev[shaMerge]["factory.git.merge"]["boolValue"] != true {
		t.Fatalf("merge commit merge = %#v, want true", byRev[shaMerge]["factory.git.merge"])
	}
}

func TestHooks_R11_AC7_DiffCountsIncludingBinary(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wt := cf.addWorktree(t, "repo", "feat", "feat")

	// Add 3-line text file, delete 2 lines from base.txt, add binary file -> 3 files, 3 added, 2 deleted.
	if err := os.WriteFile(filepath.Join(wt, "new.txt"), []byte("a\nb\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "base.txt"), []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "bin.dat"), []byte{0x00, 0x01, 0x02, 0xff}, 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"GIT_AUTHOR_DATE=1764843010 +0000", "GIT_COMMITTER_DATE=1764843010 +0000"}
	gitRun(t, wt, env, "add", "new.txt", "base.txt", "bin.dat")
	gitRun(t, wt, env, "commit", "-m", "mixed changes")

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	attrs := telemetrytest.AttrMap(commitLogs(col)[0]["attributes"])
	if attrs["factory.git.files_changed"]["intValue"] != "3" ||
		attrs["factory.git.lines_added"]["intValue"] != "3" ||
		attrs["factory.git.lines_deleted"]["intValue"] != "2" {
		t.Fatalf("diff counts = (files=%v, add=%v, del=%v), want (3, 3, 2)",
			attrs["factory.git.files_changed"], attrs["factory.git.lines_added"], attrs["factory.git.lines_deleted"])
	}
}

func TestHooks_R11_AC8_MergeCommitOmitsDiffCounts(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wtA := cf.addWorktree(t, "repo", "feat-a", "feat-a")
	cf.commitFile(t, wtA, "a.txt", "one\n", "regular", 1764843010)

	wtInt := cf.addWorktree(t, "repo", "_integration", "integration-test")
	env := []string{"GIT_AUTHOR_DATE=1764843020 +0000", "GIT_COMMITTER_DATE=1764843020 +0000"}
	gitRun(t, wtInt, env, "merge", "--no-ff", "-m", "merge feat-a", "feat-a")
	shaMerge := gitRun(t, wtInt, nil, "rev-parse", "HEAD")

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	for _, lg := range commitLogs(col) {
		a := telemetrytest.AttrMap(lg["attributes"])
		if a["vcs.ref.head.revision"]["stringValue"] == shaMerge {
			for _, k := range []string{"factory.git.files_changed", "factory.git.lines_added", "factory.git.lines_deleted"} {
				if _, ok := a[k]; ok {
					t.Fatalf("merge commit unexpectedly carried %s = %#v", k, a[k])
				}
			}
			return
		}
	}
	t.Fatal("merge commit log not found")
}

func TestHooks_R11_AC9_FirstParentOwnershipAndTracePlacement(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wtB := cf.addWorktree(t, "repo", "feat", "feat")
	cf.addItem(t, "B", "repo", "wt/repo/feat", "feat", "wf-impl")
	shaFeat := cf.commitFile(t, wtB, "a.txt", "one\n", "item B commit", 1764843010)

	// Merge feat into _integration BEFORE any export (and _integration sorts before feat!).
	wtInt := cf.addWorktree(t, "repo", "_integration", "integration-test")
	env := []string{"GIT_AUTHOR_DATE=1764843020 +0000", "GIT_COMMITTER_DATE=1764843020 +0000"}
	gitRun(t, wtInt, env, "merge", "--no-ff", "-m", "merge feat", "feat")
	shaMerge := gitRun(t, wtInt, nil, "rev-parse", "HEAD")

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	wantTraceB := indTraceID(cf.dir, "r-commits", "B")
	wantTraceRound := indTraceID(cf.dir, "r-commits", "")

	byRev := map[string]map[string]any{}
	for _, lg := range commitLogs(col) {
		a := telemetrytest.AttrMap(lg["attributes"])
		byRev[a["vcs.ref.head.revision"]["stringValue"].(string)] = lg
	}
	if byRev[shaFeat]["traceId"] != wantTraceB {
		t.Fatalf("feat commit traceId = %v, want item B traceId %s", byRev[shaFeat]["traceId"], wantTraceB)
	}
	if byRev[shaMerge]["traceId"] != wantTraceRound {
		t.Fatalf("_integration merge traceId = %v, want round traceId %s", byRev[shaMerge]["traceId"], wantTraceRound)
	}

	// Pass 2 fallback (ownOnly=false): commit on a branch with NO worktree under wt/, merged via --no-ff
	// into two worktrees -> must be exported and attributed to the first worktree in path order (aaa-holder).
	gitRun(t, cf.checkout, nil, "checkout", "-b", "orphan-br", "origin/main")
	shaOrphan := cf.commitFile(t, cf.checkout, "orphan.txt", "orphan\n", "orphan branch commit", 1764843030)
	gitRun(t, cf.checkout, nil, "checkout", "main")

	wtFirst := cf.addWorktree(t, "repo", "aaa-holder", "aaa-holder")
	wtSecond := cf.addWorktree(t, "repo", "zzz-holder", "zzz-holder")
	cf.addItem(t, "A1", "repo", "wt/repo/aaa-holder", "aaa-holder", "wf-impl")
	cf.addItem(t, "Z1", "repo", "wt/repo/zzz-holder", "zzz-holder", "wf-impl2")
	mergeEnv := []string{"GIT_AUTHOR_DATE=1764843040 +0000", "GIT_COMMITTER_DATE=1764843040 +0000"}
	gitRun(t, wtFirst, mergeEnv, "merge", "--no-ff", "-m", "merge orphan into aaa", "orphan-br")
	gitRun(t, wtSecond, mergeEnv, "merge", "--no-ff", "-m", "merge orphan into zzz", "orphan-br")

	col.Reset()
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	byRev2 := map[string]map[string]any{}
	for _, lg := range commitLogs(col) {
		a := telemetrytest.AttrMap(lg["attributes"])
		byRev2[a["vcs.ref.head.revision"]["stringValue"].(string)] = lg
	}
	orphanLog, ok := byRev2[shaOrphan]
	if !ok {
		t.Fatalf("pass-2 fallback commit %s was dropped (expected export via first path-ordered worktree)", shaOrphan)
	}
	wantTraceA1 := indTraceID(cf.dir, "r-commits", "A1")
	if orphanLog["traceId"] != wantTraceA1 {
		t.Fatalf("pass-2 commit traceId = %v, want A1 traceId %s", orphanLog["traceId"], wantTraceA1)
	}
	orphanAttrs := telemetrytest.AttrMap(orphanLog["attributes"])
	if orphanAttrs["factory.item.id"]["stringValue"] != "A1" {
		t.Fatalf("pass-2 commit factory.item.id = %#v, want A1", orphanAttrs["factory.item.id"])
	}
}

func TestHooks_R11_AC10_SingleHolderAgentAttribution(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)

	// 1. Single holder ("wf-impl")
	wtSingle := cf.addWorktree(t, "repo", "feat-single", "feat-single")
	cf.addItem(t, "B1", "repo", "wt/repo/feat-single", "feat-single", "wf-impl")
	shaSingle := cf.commitFile(t, wtSingle, "a.txt", "1\n", "single", 1764843010)

	// 2. No open step (holder == "")
	wtNoStep := cf.addWorktree(t, "repo", "feat-nostep", "feat-nostep")
	cf.addItem(t, "B2", "repo", "wt/repo/feat-nostep", "feat-nostep", "")
	shaNoStep := cf.commitFile(t, wtNoStep, "b.txt", "2\n", "nostep", 1764843011)

	// 3. _integration worktree
	wtInt := cf.addWorktree(t, "repo", "_integration", "integration-test")
	shaInt := cf.commitFile(t, wtInt, "d.txt", "4\n", "int", 1764843013)

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	byRev := map[string]map[string]map[string]any{}
	for _, lg := range commitLogs(col) {
		a := telemetrytest.AttrMap(lg["attributes"])
		byRev[a["vcs.ref.head.revision"]["stringValue"].(string)] = a
	}
	if byRev[shaSingle]["agent.name"]["stringValue"] != "wf-impl" {
		t.Fatalf("single holder agent.name = %#v, want wf-impl", byRev[shaSingle]["agent.name"])
	}
	for label, sha := range map[string]string{"nostep": shaNoStep, "integration": shaInt} {
		if _, ok := byRev[sha]["agent.name"]; ok {
			t.Fatalf("%s must omit agent.name, got %#v", label, byRev[sha]["agent.name"])
		}
	}

	// 4. Multi-holder string guard on resolveItemAndAgent (in case of malformed multi-holder state).
	multiState := &board.State{
		Items: []*board.Item{{
			ID: "B3",
			Worktrees: []board.Worktree{{
				Repo: "repo",
				Path: "wt/repo/feat-multi",
			}},
			Track: board.Track{
				Step: &board.Step{Holder: "wf-impl, wf-impl2"},
			},
		}},
	}
	realFac := evalPath(cf.dir)
	gotItem, gotAgent := resolveItemAndAgent(realFac, filepath.Join(realFac, "wt", "repo", "feat-multi"), multiState)
	if gotItem != "B3" || gotAgent != "" {
		t.Fatalf("multi-holder resolveItemAndAgent = (%q, %q), want (\"B3\", \"\")", gotItem, gotAgent)
	}
}

func TestHooks_R11_AC11_SubjectCaptureGatingAndEdgeCases(t *testing.T) {
	// Verify references/running.md documents first line of commit message under full capture.
	runningBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "references", "running.md"))
	if err != nil {
		t.Fatalf("read references/running.md: %v", err)
	}
	if !strings.Contains(string(runningBytes), "first line of each commit message") {
		t.Fatal("references/running.md missing 'first line of each commit message'")
	}

	// Metadata mode: subject marker absent from body.
	cfMeta := newCommitFactory(t)
	colMeta := telemetrytest.NewCollector(t)
	wtMeta := cfMeta.addWorktree(t, "repo", "feat", "feat")
	cfMeta.commitFile(t, wtMeta, "a.txt", "1\n", "SUBJ_MARKER_11\n\nBODY_MARKER_11", 1764843010)
	if err := cfMeta.exportWith(t, colMeta, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	for _, req := range colMeta.Requests() {
		raw, _ := telemetry.MarshalJSONNoEscape(req.Body)
		if strings.Contains(string(raw), "SUBJ_MARKER_11") || strings.Contains(string(raw), "BODY_MARKER_11") {
			t.Fatal("metadata mode leaked commit subject or body")
		}
	}

	// Full mode: multi-line commit (first line only), empty subject (omitted), 0x1e byte in subject + next commit intact.
	cfFull := newCommitFactory(t)
	colFull := telemetrytest.NewCollector(t)
	wtFull := cfFull.addWorktree(t, "repo", "feat", "feat")
	shaMulti := cfFull.commitFile(t, wtFull, "a.txt", "1\n", "SUBJ_MARKER_FULL\n\nBODY_MARKER_HIDDEN", 1764843010)
	shaEmpty := cfFull.commitFile(t, wtFull, "b.txt", "2\n", "", 1764843011)
	shaRS := cfFull.commitFile(t, wtFull, "c.txt", "3\n", "before\x1eafter", 1764843012)
	shaNext := cfFull.commitFile(t, wtFull, "d.txt", "4\n", "after-rs-commit", 1764843013)

	if err := cfFull.exportWith(t, colFull, "full", nil); err != nil {
		t.Fatal(err)
	}
	byRev := map[string]map[string]map[string]any{}
	for _, lg := range commitLogs(colFull) {
		a := telemetrytest.AttrMap(lg["attributes"])
		byRev[a["vcs.ref.head.revision"]["stringValue"].(string)] = a
	}
	if len(byRev) != 4 {
		t.Fatalf("got %d commit logs in full mode, want 4", len(byRev))
	}
	if byRev[shaMulti]["factory.git.subject"]["stringValue"] != "SUBJ_MARKER_FULL" {
		t.Fatalf("multi-line subject = %#v, want SUBJ_MARKER_FULL", byRev[shaMulti]["factory.git.subject"])
	}
	for _, req := range colFull.Requests() {
		raw, _ := telemetry.MarshalJSONNoEscape(req.Body)
		if strings.Contains(string(raw), "BODY_MARKER_HIDDEN") {
			t.Fatal("full mode leaked commit body beyond first line")
		}
	}
	if _, hasEmpty := byRev[shaEmpty]["factory.git.subject"]; hasEmpty {
		t.Fatalf("empty subject must omit factory.git.subject, got %#v", byRev[shaEmpty]["factory.git.subject"])
	}
	if byRev[shaRS]["factory.git.subject"]["stringValue"] != "before\x1eafter" {
		t.Fatalf("0x1e subject = %#v, want before\\x1eafter", byRev[shaRS]["factory.git.subject"])
	}
	if byRev[shaNext]["factory.git.subject"]["stringValue"] != "after-rs-commit" {
		t.Fatalf("commit after 0x1e subject = %#v, want after-rs-commit", byRev[shaNext]["factory.git.subject"])
	}
}

func TestHooks_R11_AC12_CommitsTxtDurabilityAndRetry(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wt := cf.addWorktree(t, "repo", "feat", "feat")
	sha1 := cf.commitFile(t, wt, "a.txt", "one\n", "c1", 1764843010)
	commitsPath := filepath.Join(cf.dir, "state", "telemetry", "commits.txt")

	// 1. Full 503 on logs -> commits.txt NOT created.
	col.SetStatuses(503)
	if err := cf.exportWith(t, col, "metadata", nil); err == nil {
		t.Fatal("expected error on 503 logs")
	}
	if _, err := os.Stat(commitsPath); !os.IsNotExist(err) {
		t.Fatal("commits.txt should not exist after 503 logs")
	}

	// 2. Partial failure: 200 on logs, 503 on metrics -> commits.txt still NOT written.
	col.Reset()
	col.SetStatuses(200, 503)
	if err := cf.exportWith(t, col, "metadata", nil); err == nil {
		t.Fatal("expected error on 503 metrics")
	}
	if _, err := os.Stat(commitsPath); !os.IsNotExist(err) {
		t.Fatal("commits.txt should not exist after 200-logs / 503-metrics")
	}

	// 3. 200 on both -> exported and recorded in commits.txt.
	col.Reset()
	col.SetStatuses(200, 200)
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	if len(commitLogs(col)) != 1 || len(codeMetricMap(col)) != 3 {
		t.Fatalf("retry logs=%d metrics=%d, want 1 and 3", len(commitLogs(col)), len(codeMetricMap(col)))
	}

	// 4. Second export -> 0 duplicates.
	col.Reset()
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("second export sent %d requests, want 0", len(col.Requests()))
	}

	// 5. Merge into another worktree wt/repo/other -> only the merge commit exports (sha1 NOT duplicated).
	wtOther := cf.addWorktree(t, "repo", "other", "other")
	env := []string{"GIT_AUTHOR_DATE=1764843020 +0000", "GIT_COMMITTER_DATE=1764843020 +0000"}
	gitRun(t, wtOther, env, "merge", "--no-ff", "-m", "merge feat", "feat")
	shaMerge := gitRun(t, wtOther, nil, "rev-parse", "HEAD")

	col.Reset()
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	logs := commitLogs(col)
	if len(logs) != 1 || telemetrytest.AttrMap(logs[0]["attributes"])["vcs.ref.head.revision"]["stringValue"] != shaMerge {
		t.Fatalf("after merge got logs=%v, want only %s (not %s)", logs, shaMerge, sha1)
	}

	// 6. Corrupt cursors.json (renamed to .bad) must NOT re-emit already recorded commits.
	if err := os.WriteFile(filepath.Join(cf.dir, "state", "telemetry", "cursors.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	col.Reset()
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	if len(commitLogs(col)) != 0 {
		t.Fatalf("corrupt cursors.json re-emitted %d commits, want 0", len(commitLogs(col)))
	}

	// 7. Unreadable commits.txt (replaced with directory) skips emitting without error.
	cf.commitFile(t, wt, "z.txt", "z\n", "after-unreadable", 1764843030)
	_ = os.Remove(commitsPath)
	if err := os.Mkdir(commitsPath, 0o755); err != nil {
		t.Fatal(err)
	}
	col.Reset()
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatalf("unreadable commits.txt should skip cleanly, got %v", err)
	}
	if len(commitLogs(col)) != 0 {
		t.Fatalf("unreadable commits.txt emitted %d commits, want 0", len(commitLogs(col)))
	}
}

func TestHooks_R11_AC13_BrokenWorktreeAndTimeoutIsolated(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)

	// Broken worktree beside a healthy worktree.
	brokenDir := filepath.Join(cf.dir, "wt", "repo", "a-broken")
	if err := os.MkdirAll(brokenDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brokenDir, ".git"), []byte("gitdir: /nonexistent-gitdir\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	wtOK := cf.addWorktree(t, "repo", "b-healthy", "b-healthy")
	shaOK := cf.commitFile(t, wtOK, "ok.txt", "ok\n", "healthy commit", 1764843010)

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatalf("broken worktree failed export: %v", err)
	}
	logs := commitLogs(col)
	if len(logs) != 1 || telemetrytest.AttrMap(logs[0]["attributes"])["vcs.ref.head.revision"]["stringValue"] != shaOK {
		t.Fatalf("healthy commit missing: %v", logs)
	}

	// Injected gitTimeout seam: one worktree times out cleanly while export succeeds.
	cfTO := newCommitFactory(t)
	colTO := telemetrytest.NewCollector(t)
	cfTO.addWorktree(t, "repo", "slow", "slow")
	src := &Source{
		gitTimeout: 20 * time.Millisecond, // clock-bound
		runGit: func(ctx context.Context, folder string, options, args []string) ([]byte, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}
	if err := cfTO.exportWith(t, colTO, "metadata", src); err != nil {
		t.Fatalf("timed-out worktree failed export: %v", err)
	}
	if len(colTO.Requests()) != 0 {
		t.Fatalf("timed-out worktree sent %d requests, want 0", len(colTO.Requests()))
	}
}

func TestHooks_R12_AC1_CodeCounterSums(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wt := cf.addWorktree(t, "repo", "feat", "feat")

	// Commit 1: +3 added, -2 deleted, 1 file (modify base.txt: remove 2 lines, add 3 lines -> 1 file)
	if err := os.WriteFile(filepath.Join(wt, "base.txt"), []byte("line1\nline2\nadd1\nadd2\nadd3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env1 := []string{"GIT_AUTHOR_DATE=1764843010 +0000", "GIT_COMMITTER_DATE=1764843010 +0000"}
	gitRun(t, wt, env1, "add", "base.txt")
	gitRun(t, wt, env1, "commit", "-m", "c1")

	// Commit 2: +5 added, 0 deleted, 2 files
	if err := os.WriteFile(filepath.Join(wt, "f1.txt"), []byte("a\nb\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "f2.txt"), []byte("d\ne\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env2 := []string{"GIT_AUTHOR_DATE=1764843020 +0000", "GIT_COMMITTER_DATE=1764843020 +0000"}
	gitRun(t, wt, env2, "add", "f1.txt", "f2.txt")
	gitRun(t, wt, env2, "commit", "-m", "c2")

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	metrics := codeMetricMap(col)
	want := map[string]string{
		"factory.code.lines_added":   "8",
		"factory.code.lines_deleted": "2",
		"factory.code.files_changed": "3",
	}
	for name, wantInt := range want {
		m := metrics[name]
		if m == nil {
			t.Fatalf("missing metric %s", name)
		}
		dp := m["sum"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
		if dp["asInt"] != wantInt {
			t.Fatalf("%s asInt = %v, want %s", name, dp["asInt"], wantInt)
		}
	}
}

func TestHooks_R12_AC2_CodeCounterPointAttributes(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wtB := cf.addWorktree(t, "repo", "feat", "feat")
	cf.addItem(t, "B", "repo", "wt/repo/feat", "feat", "wf-impl")
	cf.commitFile(t, wtB, "a.txt", "1\n2\n", "item B commit", 1764843010)

	wtInt := cf.addWorktree(t, "repo", "_integration", "integration-test")
	cf.commitFile(t, wtInt, "b.txt", "3\n", "int commit", 1764843020)

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	m := codeMetricMap(col)["factory.code.lines_added"]
	dps := m["sum"].(map[string]any)["dataPoints"].([]any)
	if len(dps) != 2 {
		t.Fatalf("got %d dataPoints, want 2 (item B + round)", len(dps))
	}
	sawB, sawRound := false, false
	for _, rawDP := range dps {
		dp := rawDP.(map[string]any)
		a := telemetrytest.AttrMap(dp["attributes"])
		if a["factory.item.id"]["stringValue"] == "B" && a["agent.name"]["stringValue"] == "wf-impl" && dp["asInt"] == "2" {
			sawB = true
		}
		if len(a) == 0 && dp["asInt"] == "1" {
			sawRound = true
		}
	}
	if !sawB || !sawRound {
		t.Fatalf("expected (B, wf-impl) and empty-attr round point; got %#v", dps)
	}
}

func TestHooks_R12_AC3_CodeCountersMonotonicDeltaUnitsAndTimes(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wt := cf.addWorktree(t, "repo", "feat", "feat")
	cf.commitFile(t, wt, "a.txt", "1\n", "single", 1764843010)

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	wantUnits := map[string]string{
		"factory.code.lines_added":   "{line}",
		"factory.code.lines_deleted": "{line}",
		"factory.code.files_changed": "{file}",
	}
	metrics := codeMetricMap(col)
	for name, unit := range wantUnits {
		m := metrics[name]
		if m == nil {
			t.Fatalf("missing metric %s", name)
		}
		if m["unit"] != unit {
			t.Fatalf("%s unit = %v, want %s", name, m["unit"], unit)
		}
		sum := m["sum"].(map[string]any)
		if sum["isMonotonic"] != true || sum["aggregationTemporality"].(json.Number).String() != "1" {
			t.Fatalf("%s sum header = %#v", name, sum)
		}
		dp := sum["dataPoints"].([]any)[0].(map[string]any)
		if !(dp["startTimeUnixNano"].(string) < dp["timeUnixNano"].(string)) {
			t.Fatalf("%s start %v not < time %v", name, dp["startTimeUnixNano"], dp["timeUnixNano"])
		}
	}
}

func TestHooks_R12_AC4_CodeCountersMultiCycleSeriesAndRetry(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wt := cf.addWorktree(t, "repo", "feat", "feat")
	cf.commitFile(t, wt, "a.txt", "1\n2\n", "c1", 1764843010)

	// Cycle 1: 2 lines added.
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	dp1 := codeMetricMap(col)["factory.code.lines_added"]["sum"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
	end1 := dp1["timeUnixNano"].(string)
	if dp1["asInt"] != "2" {
		t.Fatalf("cycle 1 lines_added = %v, want 2", dp1["asInt"])
	}

	// Cycle 2: 3 more lines, first attempt fails 503 on metrics, second succeeds 200.
	cf.commitFile(t, wt, "b.txt", "3\n4\n5\n", "c2", 1764843020)
	col.Reset()
	col.SetStatuses(200, 503)
	if err := cf.exportWith(t, col, "metadata", nil); err == nil {
		t.Fatal("expected 503 metrics error")
	}

	col.Reset()
	col.SetStatuses(200, 200)
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatalf("cycle 2 retry failed: %v", err)
	}
	dp2 := codeMetricMap(col)["factory.code.lines_added"]["sum"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
	start2 := dp2["startTimeUnixNano"].(string)
	end2 := dp2["timeUnixNano"].(string)
	if dp2["asInt"] != "3" {
		t.Fatalf("cycle 2 lines_added = %v, want 3 (total 2+3=5)", dp2["asInt"])
	}
	if start2 != end1 || !(start2 < end2) {
		t.Fatalf("non-overlapping series violated: end1=%s start2=%s end2=%s", end1, start2, end2)
	}
}

func TestHooks_R14_AC2_CommitItemIDPreservedAfterMerge(t *testing.T) {
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wtB := cf.addWorktree(t, "repo", "feat", "feat")
	cf.addItem(t, "B", "repo", "wt/repo/feat", "feat", "wf-impl")
	shaB := cf.commitFile(t, wtB, "a.txt", "1\n", "item B work", 1764843010)

	wtInt := cf.addWorktree(t, "repo", "_integration", "integration-test")
	env := []string{"GIT_AUTHOR_DATE=1764843020 +0000", "GIT_COMMITTER_DATE=1764843020 +0000"}
	gitRun(t, wtInt, env, "merge", "--no-ff", "-m", "merge feat", "feat")

	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	for _, lg := range commitLogs(col) {
		a := telemetrytest.AttrMap(lg["attributes"])
		if a["vcs.ref.head.revision"]["stringValue"] == shaB {
			if a["factory.item.id"]["stringValue"] != "B" {
				t.Fatalf("factory.item.id = %#v, want B", a["factory.item.id"])
			}
			return
		}
	}
	t.Fatal("commit log for shaB not found")
}

func TestHooks_CommitsNoOpAndSymlinkGuard(t *testing.T) {
	src := NewSource()
	if src.Name() != "commits" || src.Order() != 15 {
		t.Fatalf("Name=%q Order=%d, want commits / 15", src.Name(), src.Order())
	}

	// 1. No-op when wt/ absent: zero requests, commits.txt NOT created.
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	emptyDir := t.TempDir()
	opts := telemetry.Options{
		LookupEnv: func(k string) (string, bool) {
			if k == "OTEL_EXPORTER_OTLP_ENDPOINT" {
				return col.URL, true
			}
			return "", false
		},
		Sources: []telemetry.Source{src},
	}
	if err := telemetry.ExportPass(context.Background(), emptyDir, false, opts); err != nil {
		t.Fatal(err)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("empty wt/ sent %d requests, want 0", len(col.Requests()))
	}
	if _, err := os.Stat(filepath.Join(emptyDir, "state", "telemetry", "commits.txt")); !os.IsNotExist(err) {
		t.Fatal("commits.txt created on no-op pass")
	}

	// 2. Skip _main and .* at BOTH <repo> and <name> levels even with unpushed commits.
	cf := newCommitFactory(t)
	for _, pair := range [][2]string{
		{"_main", "feat"},
		{".hidden", "feat"},
		{"repo", "_main"},
		{"repo", ".hidden"},
	} {
		wt := cf.addWorktree(t, pair[0], pair[1], "br-"+pair[0]+"-"+pair[1])
		cf.commitFile(t, wt, "x.txt", "x\n", "should-skip", 1764843010)
	}
	col.Reset()
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	if len(commitLogs(col)) != 0 {
		t.Fatalf("_main/.* worktrees emitted %d logs, want 0", len(commitLogs(col)))
	}

	// 3. Outside-factory symlink wt/repo/ext -> external git checkout must NOT be attributed to an item.
	extDir := filepath.Join(t.TempDir(), "external-wt")
	gitRun(t, cf.checkout, nil, "worktree", "add", "-b", "ext-br", extDir, "origin/main")
	cf.commitFile(t, extDir, "e.txt", "ext\n", "outside commit", 1764843020)
	linkPath := filepath.Join(cf.dir, "wt", "repo", "ext")
	if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(extDir, linkPath); err != nil {
		t.Fatal(err)
	}
	cf.addItem(t, "EXT", "repo", "wt/repo/ext", "ext-br", "wf-impl")

	col.Reset()
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	logs := commitLogs(col)
	if len(logs) != 1 {
		t.Fatalf("symlink worktree got %d logs, want 1", len(logs))
	}
	attrs := telemetrytest.AttrMap(logs[0]["attributes"])
	if _, hasItem := attrs["factory.item.id"]; hasItem {
		t.Fatalf("outside-factory symlink was falsely attributed to item: %#v", attrs["factory.item.id"])
	}
	// Direct symlink guard in resolveItemAndAgent (even when wtTop is passed uncanonicalized).
	if snap, err := (&round.Folder{Dir: cf.dir}).ReadLog(); err != nil {
		t.Fatal(err)
	} else if gotItem, gotAgent := resolveItemAndAgent(evalPath(cf.dir), linkPath, snap.State); gotItem != "" || gotAgent != "" {
		t.Fatalf("resolveItemAndAgent on outside symlink = (%q, %q), want (\"\", \"\")", gotItem, gotAgent)
	}

	// 4. Non-worktree subdirectory guard (evalPath(top) != evalPath(folder)):
	// symlink wt/repo/sublink -> subdirectory inside an external git checkout must emit 0 logs.
	subExt := filepath.Join(t.TempDir(), "sub-ext-wt")
	gitRun(t, cf.checkout, nil, "worktree", "add", "-b", "sub-ext-br", subExt, "origin/main")
	subDir := filepath.Join(subExt, "nested")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cf.commitFile(t, subExt, "nested/f.txt", "nested\n", "nested commit", 1764843025)
	subLink := filepath.Join(cf.dir, "wt", "repo", "sublink")
	if err := os.Symlink(subDir, subLink); err != nil {
		t.Fatal(err)
	}
	col.Reset()
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatal(err)
	}
	if len(commitLogs(col)) != 0 {
		t.Fatalf("non-worktree subdirectory emitted %d commit logs, want 0", len(commitLogs(col)))
	}

	// 5. cleanGitEnv strips all five GIT_* hook vars and adds GIT_OPTIONAL_LOCKS=0,
	// and real export succeeds even when GIT_DIR/GIT_WORK_TREE point to nonexistent paths.
	cleaned := cleanGitEnv([]string{
		"PATH=/usr/bin",
		"GIT_DIR=/bad/dir",
		"GIT_WORK_TREE=/bad/wt",
		"GIT_INDEX_FILE=/bad/idx",
		"GIT_COMMON_DIR=/bad/common",
		"GIT_OBJECT_DIRECTORY=/bad/obj",
		"GIT_OPTIONAL_LOCKS=1",
	})
	sawOptLocks := false
	for _, kv := range cleaned {
		for _, forbidden := range []string{"GIT_DIR=", "GIT_WORK_TREE=", "GIT_INDEX_FILE=", "GIT_COMMON_DIR=", "GIT_OBJECT_DIRECTORY="} {
			if strings.HasPrefix(kv, forbidden) {
				t.Fatalf("cleanGitEnv failed to strip %s: %v", forbidden, cleaned)
			}
		}
		if kv == "GIT_OPTIONAL_LOCKS=0" {
			sawOptLocks = true
		}
	}
	if !sawOptLocks {
		t.Fatalf("cleanGitEnv missing GIT_OPTIONAL_LOCKS=0: %v", cleaned)
	}
	wtClean := cf.addWorktree(t, "repo", "env-clean", "env-clean")
	shaClean := cf.commitFile(t, wtClean, "env.txt", "ok\n", "env clean commit", 1764843028)
	t.Setenv("GIT_DIR", "/nonexistent-git-dir")
	t.Setenv("GIT_WORK_TREE", "/nonexistent-wt")
	col.Reset()
	if err := cf.exportWith(t, col, "metadata", nil); err != nil {
		t.Fatalf("export with poisoned GIT_DIR/GIT_WORK_TREE failed: %v", err)
	}
	envLogs := commitLogs(col)
	if len(envLogs) != 1 || telemetrytest.AttrMap(envLogs[0]["attributes"])["vcs.ref.head.revision"]["stringValue"] != shaClean {
		t.Fatalf("expected clean commit %s exported despite poisoned GIT_DIR, got %+v", shaClean, envLogs)
	}
}

func TestHooks_CommitsBatchAndEdgeGuards(t *testing.T) {
	// 1. Default NewSource() passes --max-count=1000 on BOTH rev-list and log with ~30s ctx.Deadline().
	cf := newCommitFactory(t)
	col := telemetrytest.NewCollector(t)
	wt := cf.addWorktree(t, "repo", "feat", "feat")
	cf.commitFile(t, wt, "a.txt", "1\n", "one", 1764843010)

	src := NewSource()
	sawRevListLimit := false
	sawLogLimit := false
	src.runGit = func(ctx context.Context, folder string, options, args []string) ([]byte, error) {
		dl, ok := ctx.Deadline()
		if !ok {
			t.Errorf("git call %v missing ctx deadline", args)
		} else {
			rem := time.Until(dl)
			if rem < 20*time.Second || rem > 35*time.Second { // clock-bound
				t.Errorf("git call %v deadline remaining = %v, want ~30s", args, rem)
			}
		}
		joined := strings.Join(args, " ")
		if strings.HasPrefix(joined, "rev-list ") && strings.Contains(joined, "--max-count=1000") {
			sawRevListLimit = true
		}
		if strings.HasPrefix(joined, "log ") && strings.Contains(joined, "--max-count=1000") {
			sawLogLimit = true
		}
		return defaultRunGit(ctx, folder, options, args)
	}
	if err := cf.exportWith(t, col, "metadata", src); err != nil {
		t.Fatal(err)
	}
	if !sawRevListLimit || !sawLogLimit {
		t.Fatalf("expected --max-count=1000 on both rev-list (%v) and log (%v)", sawRevListLimit, sawLogLimit)
	}

	// 2. Stub runGit splitting 501 commits into 2 /v1/logs posts (500 + 1).
	runStubBatch := func(t *testing.T, count int, subject string) (logReqCounts []int) {
		t.Helper()
		dir := t.TempDir()
		wtDir := filepath.Join(dir, "wt", "repo", "stub")
		if err := os.MkdirAll(wtDir, 0o755); err != nil {
			t.Fatal(err)
		}
		realWT := evalPath(wtDir)

		var ownBuf, logBuf strings.Builder
		for i := 0; i < count; i++ {
			id := fmt.Sprintf("%040x", i+1)
			ownBuf.WriteString(id + "\n")
			fmt.Fprintf(&logBuf, "\x1e%s\x1f%040x\x1f%d\x1f%s\n1\t0\tf.txt\n", id, i+10000, 1764843000+i, subject)
		}
		stubSrc := &Source{
			gitTimeout: 5 * time.Second, // clock-bound
			runGit: func(ctx context.Context, folder string, options, args []string) ([]byte, error) {
				switch args[0] {
				case "rev-parse":
					return []byte(realWT + "\nrefs/heads/stub\n"), nil
				case "rev-list":
					return []byte(ownBuf.String()), nil
				case "log":
					return []byte(logBuf.String()), nil
				default:
					return nil, errors.New("unexpected git subcommand")
				}
			},
		}
		c := telemetrytest.NewCollector(t)
		opts := telemetry.Options{
			LookupEnv: func(k string) (string, bool) {
				switch k {
				case "OTEL_EXPORTER_OTLP_ENDPOINT":
					return c.URL, true
				case "FACTORY_OTEL_CAPTURE":
					return "full", true
				}
				return "", false
			},
			Sources: []telemetry.Source{stubSrc},
		}
		if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
			t.Fatalf("stub batch export failed: %v", err)
		}
		for _, req := range c.Requests() {
			if req.Path != "/v1/logs" {
				continue
			}
			rl := req.Body["resourceLogs"].([]any)[0].(map[string]any)
			sl := rl["scopeLogs"].([]any)[0].(map[string]any)
			recs := sl["logRecords"].([]any)
			logReqCounts = append(logReqCounts, len(recs))
		}
		return logReqCounts
	}

	if got := runStubBatch(t, 501, "short"); len(got) != 2 || got[0] != 500 || got[1] != 1 {
		t.Fatalf("501 commits batch sizes = %v, want [500, 1]", got)
	}
	if got := runStubBatch(t, 65, strings.Repeat("s", 65*1024)); len(got) != 2 || got[0] != 64 || got[1] != 1 {
		t.Fatalf("65x65KiB commits batch sizes = %v, want [64, 1]", got)
	}

	// 3. Empty, uint64-overflowing, and sec*1e9-overflowing %ct skip cleanly without panicking or emitting;
	// maxCommitUnixSec (18446744073) is accepted while maxCommitUnixSec+1 (18446744074) is rejected.
	if _, ok := parseCommits([]byte("\x1e" + strings.Repeat("a", 40) + "\x1f\x1f\x1fempty-ts\n")); ok {
		t.Fatal("parseCommits accepted empty committer timestamp")
	}
	if _, ok := parseCommits([]byte("\x1e" + strings.Repeat("a", 40) + "\x1f\x1f99999999999999999999\x1foverflow-ts\n")); ok {
		t.Fatal("parseCommits accepted uint64-overflowing committer timestamp")
	}
	if _, ok := parseCommits([]byte("\x1e" + strings.Repeat("a", 40) + "\x1f\x1f18446744074\x1fsec-nano-overflow\n")); ok {
		t.Fatal("parseCommits accepted sec = maxCommitUnixSec+1 (18446744074) which overflows sec*1e9")
	}
	if parsed, ok := parseCommits([]byte("\x1e" + strings.Repeat("a", 40) + "\x1f\x1f18446744073\x1fsec-max-ok\n")); !ok || len(parsed) != 1 || parsed[0].sec != 18446744073 {
		t.Fatalf("parseCommits rejected maxCommitUnixSec (18446744073): ok=%v parsed=%+v", ok, parsed)
	}

	// 4. commits.txt strict 40/64-char lowercase hex filter.
	stDir := t.TempDir()
	hex40 := strings.Repeat("a", 40)
	hex64 := strings.Repeat("b", 64)
	upper40 := strings.Repeat("A", 40)
	if err := os.WriteFile(filepath.Join(stDir, "commits.txt"),
		[]byte(hex40+"\n"+hex64+"\n"+upper40+"\nshort\nnot-hex-"+strings.Repeat("z", 32)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, ok := loadRecordedCommits(stDir)
	if !ok || len(loaded) != 2 || !loaded[hex40] || !loaded[hex64] {
		t.Fatalf("loadRecordedCommits = %v (ok=%v), want only valid 40/64 lowercase hex", loaded, ok)
	}

	// 5. SaveCursors() error propagates BEFORE appending commits.txt.
	cfSave := newCommitFactory(t)
	colSave := telemetrytest.NewCollector(t)
	wtSave := cfSave.addWorktree(t, "repo", "feat", "feat")
	cfSave.commitFile(t, wtSave, "a.txt", "1\n", "save-err", 1764843010)
	colSave.SetOnRequest(func(req telemetrytest.RecordedRequest) {
		if req.Path == "/v1/metrics" {
			// Replace cursors.json with a directory so SaveCursors() rename fails with EISDIR.
			cp := filepath.Join(cfSave.dir, "state", "telemetry", "cursors.json")
			_ = os.Remove(cp)
			_ = os.Mkdir(cp, 0o755)
		}
	})
	if err := cfSave.exportWith(t, colSave, "metadata", nil); err == nil {
		t.Fatal("expected SaveCursors error to propagate")
	}
	if _, err := os.Stat(filepath.Join(cfSave.dir, "state", "telemetry", "commits.txt")); !os.IsNotExist(err) {
		t.Fatal("commits.txt was written despite SaveCursors failure")
	}

	// 6. Unwritable commits.txt error propagates (replace commits.txt with a directory right after 2xx metrics).
	cfWrite := newCommitFactory(t)
	colWrite := telemetrytest.NewCollector(t)
	wtWrite := cfWrite.addWorktree(t, "repo", "feat", "feat")
	cfWrite.commitFile(t, wtWrite, "a.txt", "1\n", "write-err", 1764843010)
	colWrite.SetOnRequest(func(req telemetrytest.RecordedRequest) {
		if req.Path == "/v1/metrics" {
			_ = os.Mkdir(filepath.Join(cfWrite.dir, "state", "telemetry", "commits.txt"), 0o755)
		}
	})
	if err := cfWrite.exportWith(t, colWrite, "metadata", nil); err == nil {
		t.Fatal("expected unwritable commits.txt error to propagate")
	}
}
