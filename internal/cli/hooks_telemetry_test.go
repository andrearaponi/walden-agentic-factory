package cli_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/lock"
	"github.com/andrearaponi/walden-agentic-factory/internal/notify"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
	"github.com/andrearaponi/walden-agentic-factory/internal/walden/waldentest"
)

func independentHooksSHA(text string, size int) string {
	sum := sha256.Sum256([]byte(text))
	out := hex.EncodeToString(sum[:])[:size]
	if strings.Trim(out, "0") == "" {
		out = out[:len(out)-1] + "1"
	}
	return out
}

func independentHooksRoundID(factoryDir, roundName string) string {
	abs, _ := filepath.Abs(factoryDir)
	realDir, err := filepath.EvalSymlinks(abs)
	if err != nil {
		realDir = abs
	}
	return independentHooksSHA("walden-agentic-factory/round\x00"+realDir+"\x00"+roundName, 16)
}

func independentHooksTraceID(rid, item string) string {
	if item != "" {
		return independentHooksSHA("trace\x00"+rid+"\x00"+item, 32)
	}
	return independentHooksSHA("trace\x00"+rid, 32)
}

func isolateHooksEnv(t *testing.T) (homeDir, lockDir string) {
	t.Helper()
	clearTelemetryEnv(t)
	homeDir = filepath.Join(t.TempDir(), "home")
	claudeDir := filepath.Join(t.TempDir(), "claude")
	lockDir = filepath.Join(t.TempDir(), "locks")
	for _, d := range []string{homeDir, claudeDir, lockDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", homeDir)
	t.Setenv("CLAUDE_CONFIG_DIR", claudeDir)
	t.Setenv("FACTORY_NOTIFY_SILENT", "1")
	t.Setenv("HERDR_PANE_ID", "")
	_ = os.Unsetenv("HERDR_PANE_ID")
	t.Setenv("HERDR_ENV", "")
	_ = os.Unsetenv("HERDR_ENV")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	return homeDir, lockDir
}

type hooksFactory struct {
	dir     string
	product string
	lockDir string
	homeDir string
	round   string
	exe     string
	nextSeq int
}

func marshalHooksEvent(t *testing.T, seq int, at, actor, typ, item string, data map[string]any) string {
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
		Seq:   int64(seq),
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
	return string(b)
}

func newHooksFactory(t *testing.T, roundName string) *hooksFactory {
	t.Helper()
	homeDir, lockDir := isolateHooksEnv(t)
	base := t.TempDir()
	dir := filepath.Join(base, "factory")
	product := filepath.Join(base, "product")
	for _, sub := range []string{
		filepath.Join(dir, "bin"),
		filepath.Join(dir, "board"),
		filepath.Join(dir, "checks"),
		filepath.Join(dir, "hooks"),
		filepath.Join(dir, "roles"),
		filepath.Join(dir, "state"),
		filepath.Join(dir, "wt"),
		filepath.Join(product, "factory"),
	} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, role := range []string{"orchestrator", "implementer", "reviewer"} {
		if err := os.WriteFile(filepath.Join(dir, "roles", role+".md"), []byte("# "+role+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	envText := fmt.Sprintf("ROUND=%s\nLOCK_DIR=%s\n", roundName, lockDir)
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte(envText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state", "origin"), []byte("product: "+product+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	teamText := "# name\trole\tkind\targs\n" +
		"wf-orch\torchestrator\tpi\t--model test\n" +
		"wf-impl\timplementer\tpi\t--model test\n" +
		"wf-rev\treviewer\tpi\t--model test\n"
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(teamText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "PLAN.md"), []byte("# Plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "RETRO.md"), []byte("# Retro\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(product, ".open-rounds"), []byte(dir+"\t"+roundName+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	opened := marshalHooksEvent(t, 1, "2026-12-11T09:00:00.000Z", "factory", "log.opened", "", map[string]any{
		"format": 1, "round": roundName, "version": "0.6.0",
	})
	if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(opened+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	return &hooksFactory{
		dir:     dir,
		product: product,
		lockDir: lockDir,
		homeDir: homeDir,
		round:   roundName,
		exe:     filepath.Join(dir, "bin", "factory"),
		nextSeq: 2,
	}
}

func (hf *hooksFactory) addItem(t *testing.T, itemID, repo, wtRelPath, branch, holder string) {
	t.Helper()
	ts1 := fmt.Sprintf("2026-12-11T09:%02d:00.000Z", hf.nextSeq)
	lines := []string{
		marshalHooksEvent(t, hf.nextSeq, ts1, "wf-orch", "item.added", itemID, map[string]any{
			"title":   "Item " + itemID,
			"kind":    "feature",
			"feature": branch,
			"source":  "PLAN.md",
			"worktrees": []any{
				map[string]any{"repo": repo, "path": wtRelPath, "branch": branch, "base": "origin/main"},
			},
		}),
	}
	hf.nextSeq++
	if holder != "" {
		ts2 := fmt.Sprintf("2026-12-11T09:%02d:00.000Z", hf.nextSeq)
		lines = append(lines, marshalHooksEvent(t, hf.nextSeq, ts2, "wf-orch", "item.assigned", itemID, map[string]any{
			"to":   holder,
			"step": "implementation",
		}))
		hf.nextSeq++
	}
	f, err := os.OpenFile(filepath.Join(hf.dir, "board", "events.jsonl"), os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	for _, l := range lines {
		if _, err := f.WriteString(l + "\n"); err != nil {
			t.Fatal(err)
		}
	}
}

func (hf *hooksFactory) installStandinTelemetry(t *testing.T, scriptBody string) string {
	t.Helper()
	callsFile := filepath.Join(t.TempDir(), "telemetry.calls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + callsFile + "'\n" + scriptBody
	p := filepath.Join(hf.dir, "bin", "factory")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return callsFile
}

type hooksCLIOpts struct {
	Now     func() time.Time
	After   func(time.Duration) <-chan time.Time
	Zone    *time.Location
	Herdr   *herdrtest.Core
	Walden  *waldentest.Fake
	Desktop notify.DesktopNotifier
}

func (hf *hooksFactory) run(args []string, o hooksCLIOpts) (int, string, string) {
	var stdout, stderr bytes.Buffer
	nowFn := o.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	env := cli.Env{
		Args:   args,
		Stdout: &stdout,
		Stderr: &stderr,
		Stdin:  strings.NewReader(""),
		Exe:    hf.exe,
		Now:    nowFn,
		After:  o.After,
		Zone:   o.Zone,
	}
	if o.Herdr != nil {
		env.Herdr = o.Herdr
	}
	if o.Walden != nil {
		env.Walden = o.Walden
	}
	if o.Desktop != nil {
		env.Desktop = o.Desktop
	}
	code := cli.Main(env)
	return code, stdout.String(), stderr.String()
}

func (hf *hooksFactory) export(t *testing.T) {
	t.Helper()
	code, _, stderr := hf.run([]string{"telemetry", "export", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC})
	if code != 0 {
		t.Fatalf("telemetry export failed (code=%d): %s", code, stderr)
	}
}

func runIsolatedGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=Test Author",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test Author",
		"GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_AUTHOR_DATE=1764840000 +0000",
		"GIT_COMMITTER_DATE=1764840000 +0000",
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git -C %s %v failed: %v\n%s", dir, args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (hf *hooksFactory) initRepoAndWorktree(t *testing.T, repoName, wtName, branch string) (bare, checkout, wtDir string) {
	t.Helper()
	gitBase := t.TempDir()
	bare = filepath.Join(gitBase, repoName+".git")
	checkout = filepath.Join(gitBase, repoName)
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	runIsolatedGit(t, bare, "init", "--bare", "-b", "main")
	runIsolatedGit(t, gitBase, "clone", bare, checkout)
	if err := os.WriteFile(filepath.Join(checkout, "README.md"), []byte("init\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runIsolatedGit(t, checkout, "add", "README.md")
	runIsolatedGit(t, checkout, "commit", "-m", "init")
	runIsolatedGit(t, checkout, "push", "-u", "origin", "main")
	runIsolatedGit(t, checkout, "remote", "set-head", "origin", "main")

	wtDir = filepath.Join(hf.dir, "wt", repoName, wtName)
	if err := os.MkdirAll(filepath.Dir(wtDir), 0o755); err != nil {
		t.Fatal(err)
	}
	runIsolatedGit(t, checkout, "worktree", "add", "-b", branch, wtDir, "origin/main")
	return bare, checkout, wtDir
}

func filterSpansByName(col *telemetrytest.Collector, names ...string) []map[string]any {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var out []map[string]any
	for _, sp := range col.Spans() {
		if name, _ := sp["name"].(string); want[name] {
			out = append(out, sp)
		}
	}
	return out
}

func filterLogsByEvent(col *telemetrytest.Collector, events ...string) []map[string]any {
	want := map[string]bool{}
	for _, e := range events {
		want[e] = true
	}
	var out []map[string]any
	for _, lg := range col.Logs() {
		attrs := telemetrytest.AttrMap(lg["attributes"])
		if ev, _ := attrs["event.name"]["stringValue"].(string); want[ev] {
			out = append(out, lg)
		}
	}
	return out
}

func filterMetricsByName(col *telemetrytest.Collector, names ...string) []map[string]any {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var out []map[string]any
	for _, m := range col.Metrics() {
		if name, _ := m["name"].(string); want[name] {
			out = append(out, m)
		}
	}
	return out
}

func countSpoolEvent(t *testing.T, factoryDir, target string) int {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(factoryDir, "state", "telemetry", "events.jsonl"))
	if err != nil {
		return 0
	}
	count := 0
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			continue
		}
		if obj["kind"] == "span" && obj["name"] == target {
			count++
		} else if obj["kind"] == "log" {
			if attrs, ok := obj["attrs"].(map[string]any); ok && attrs["event.name"] == target {
				count++
			}
		}
	}
	return count
}

func TestHooks_R9_AC1_CloseEmitsRoundClosedInProcess(t *testing.T) {
	hf := newHooksFactory(t, "wf-r9-ac1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	callsFile := hf.installStandinTelemetry(t, "")
	fixedNow := time.Date(2026, 12, 11, 15, 20, 30, 123456000, time.UTC)

	code, _, _ := hf.run([]string{"close", "--factory", hf.dir}, hooksCLIOpts{
		Now:   func() time.Time { return fixedNow },
		Zone:  time.UTC,
		Herdr: herdrtest.NewCore("one"),
	})
	if code != 0 {
		t.Fatalf("close exited %d, want 0", code)
	}
	callsRaw, _ := os.ReadFile(callsFile)
	if strings.Contains(string(callsRaw), "--emit") || strings.Contains(string(callsRaw), "--now") {
		t.Fatalf("close called bin/factory with --emit/--now:\n%s", callsRaw)
	}
	if strings.TrimSpace(string(callsRaw)) != "telemetry export --final" {
		t.Fatalf("close telemetry calls = %q, want %q", strings.TrimSpace(string(callsRaw)), "telemetry export --final")
	}

	// Do not reset col between close and telemetry export (post-item-E compatible).
	hf.export(t)

	logs := filterLogsByEvent(col, "round.closed")
	if len(logs) != 1 {
		t.Fatalf("got %d round.closed logs, want 1", len(logs))
	}
	lg := logs[0]
	if lg["body"].(map[string]any)["stringValue"] != "round closed" {
		t.Fatalf("body = %#v, want \"round closed\"", lg["body"])
	}
	if lg["timeUnixNano"] != "1797002430123456000" {
		t.Fatalf("timeUnixNano = %v, want 1797002430123456000", lg["timeUnixNano"])
	}
	wantTrace := independentHooksTraceID(independentHooksRoundID(hf.dir, hf.round), "")
	if lg["traceId"] != wantTrace {
		t.Fatalf("traceId = %v, want round traceId %s", lg["traceId"], wantTrace)
	}
	attrs := telemetrytest.AttrMap(lg["attributes"])
	if _, hasItem := attrs["factory.item.id"]; hasItem {
		t.Fatalf("round.closed must not carry factory.item.id: %#v", attrs)
	}
}

func TestHooks_R9_AC2_CloseWorktreeCounts(t *testing.T) {
	hf := newHooksFactory(t, "wf-r9-ac2")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	hf.installStandinTelemetry(t, "")

	_, checkout, wtNeed := hf.initRepoAndWorktree(t, "app", "a-need", "a-need")
	if err := os.WriteFile(filepath.Join(wtNeed, "dirty.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wtUn1 := filepath.Join(hf.dir, "wt", "app", "b-un1")
	wtUn2 := filepath.Join(hf.dir, "wt", "app", "c-un2")
	runIsolatedGit(t, checkout, "worktree", "add", "-b", "b-un1", wtUn1, "origin/main")
	runIsolatedGit(t, checkout, "worktree", "add", "-b", "c-un2", wtUn2, "origin/main")

	code, _, _ := hf.run([]string{"close", "--factory", hf.dir}, hooksCLIOpts{
		Zone:  time.UTC,
		Herdr: herdrtest.NewCore("one"),
	})
	if code != 0 {
		t.Fatalf("close exited %d, want 0", code)
	}
	hf.export(t)

	logs := filterLogsByEvent(col, "round.closed")
	if len(logs) != 1 {
		t.Fatalf("got %d round.closed logs, want 1", len(logs))
	}
	attrs := telemetrytest.AttrMap(logs[0]["attributes"])
	if attrs["close.worktrees.needed"]["intValue"] != "1" ||
		attrs["close.worktrees.unneeded"]["intValue"] != "2" ||
		attrs["close.worktrees.removed"]["intValue"] != "0" {
		t.Fatalf("close.worktrees attrs = %#v, want (1, 2, 0)", attrs)
	}
}

func TestHooks_R9_AC3_CloseFailureNoRecord(t *testing.T) {
	hf := newHooksFactory(t, "wf-r9-ac3")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	hf.installStandinTelemetry(t, "")

	// 1. Exit 2: unknown option --bogus
	code2, _, _ := hf.run([]string{"close", "--bogus", "--factory", hf.dir}, hooksCLIOpts{
		Zone:  time.UTC,
		Herdr: herdrtest.NewCore("one"),
	})
	if code2 != 2 {
		t.Fatalf("--bogus exit = %d, want 2", code2)
	}

	// 2. Exit 1: state/origin absent (no product)
	if err := os.Remove(filepath.Join(hf.dir, "state", "origin")); err != nil {
		t.Fatal(err)
	}
	code1, _, _ := hf.run([]string{"close", "--factory", hf.dir}, hooksCLIOpts{
		Zone:  time.UTC,
		Herdr: herdrtest.NewCore("one"),
	})
	if code1 != 1 {
		t.Fatalf("missing product exit = %d, want 1", code1)
	}

	hf.export(t)
	if logs := filterLogsByEvent(col, "round.closed"); len(logs) != 0 {
		t.Fatalf("failed close emitted %d round.closed logs, want 0", len(logs))
	}
}

func TestHooks_R9_AC5_CloseExportsPendingAndRoundClosed(t *testing.T) {
	hf := newHooksFactory(t, "wf-r9-ac5")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	// Compile ./cmd/factory into <scratch>/bin/factory; close invokes it directly for telemetry export --final.
	binPath := filepath.Join(hf.dir, "bin", "factory")
	build := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ../../cmd/factory: %v\n%s", err, out)
	}

	// Produce pending lock.run and operator.notify records first (no daemon running).
	codeLock, _, errLock := hf.run([]string{"lock", "res-r9", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC})
	if codeLock != 0 {
		t.Fatalf("lock failed: code=%d stderr=%q", codeLock, errLock)
	}
	codeNotify, _, errNotify := hf.run([]string{"notify", "r9-title", "r9-body", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC})
	if codeNotify != 0 {
		t.Fatalf("notify failed: code=%d stderr=%q", codeNotify, errNotify)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("pending commands unexpectedly contacted collector (%d requests)", len(col.Requests()))
	}

	// Run compiled bin/factory close; collector must ALREADY hold pending records AND round.closed when close returns.
	cmd := exec.Command(binPath, "close", "--factory", hf.dir)
	cmd.Dir = hf.dir
	cmd.Env = append(os.Environ(),
		"NO_PROXY=127.0.0.1",
		"OTEL_EXPORTER_OTLP_ENDPOINT="+col.URL,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bin/factory close failed: %v\n%s", err, out)
	}

	if spans := filterSpansByName(col, "lock.run"); len(spans) != 1 {
		t.Fatalf("after close: got %d lock.run spans, want 1", len(spans))
	}
	if logs := filterLogsByEvent(col, "operator.notify"); len(logs) != 1 {
		t.Fatalf("after close: got %d operator.notify logs, want 1", len(logs))
	}
	if logs := filterLogsByEvent(col, "round.closed"); len(logs) != 1 {
		t.Fatalf("after close: got %d round.closed logs, want 1", len(logs))
	}
}

func TestHooks_CommitsCLIWiring(t *testing.T) {
	hf := newHooksFactory(t, "wf-commits-wire")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	_, _, wtDir := hf.initRepoAndWorktree(t, "repo", "feat", "feat")
	hf.addItem(t, "B", "repo", "wt/repo/feat", "feat", "wf-impl")
	if err := os.WriteFile(filepath.Join(wtDir, "hello.txt"), []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runIsolatedGit(t, wtDir, "add", "hello.txt")
	runIsolatedGit(t, wtDir, "commit", "-m", "wired commit")

	hf.export(t)

	if logs := filterLogsByEvent(col, "factory.git.commit"); len(logs) != 1 {
		t.Fatalf("cli telemetry export got %d factory.git.commit logs, want 1 (check internal/cli/telemetry_commits.go)", len(logs))
	}
	if metrics := filterMetricsByName(col, "factory.code.lines_added"); len(metrics) != 1 {
		t.Fatalf("cli telemetry export got %d factory.code.lines_added metrics, want 1", len(metrics))
	}
}

func chdirForTest(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
}

func writeWaldenSpecForApprove(t *testing.T, wtDir, feature string) {
	t.Helper()
	specDir := filepath.Join(wtDir, ".walden", "specs", feature)
	if err := os.MkdirAll(specDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"requirements.md", "design.md", "tasks.md"} {
		body := "---\nwalden_schema_version: v1alpha1\nstatus: in-review\n---\n\n# " + name + "\n"
		if err := os.WriteFile(filepath.Join(specDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runIsolatedGit(t, wtDir, "add", ".walden")
	runIsolatedGit(t, wtDir, "commit", "-m", "add walden spec")
}

func snapshotDirState(t *testing.T, dir string) map[string]string {
	t.Helper()
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	out := map[string]string{}
	if err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if info.IsDir() {
			out[rel] = "<DIR>"
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[rel] = string(b)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func mapsEqualString(a, b map[string]string) bool {
	if (a == nil) != (b == nil) || len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func normalizeScratchPaths(s, dir, product string) string {
	for _, pair := range [][2]string{{dir, "<F>"}, {product, "<P>"}} {
		if real, err := filepath.EvalSymlinks(pair[0]); err == nil && real != "" {
			s = strings.ReplaceAll(s, real, pair[1])
		}
		s = strings.ReplaceAll(s, pair[0], pair[1])
	}
	return s
}

// sixRunFixture creates a fresh factory with one item B on wt/repo/feat ready for all 6 hooked commands.
type sixRunFixture struct {
	hf    *hooksFactory
	wtDir string
}

func newSixRunFixture(t *testing.T, roundName string) *sixRunFixture {
	t.Helper()
	hf := newHooksFactory(t, roundName)
	_, _, wtDir := hf.initRepoAndWorktree(t, "repo", "feat", "feat")
	writeWaldenSpecForApprove(t, wtDir, "feat")
	hf.addItem(t, "B", "repo", "wt/repo/feat", "feat", "wf-impl")
	return &sixRunFixture{hf: hf, wtDir: wtDir}
}

type cmdOutcome struct {
	code   int
	stdout string
	stderr string
}

func (sf *sixRunFixture) runOne(t *testing.T, which string, lockCmd []string) cmdOutcome {
	t.Helper()
	if len(lockCmd) == 0 {
		lockCmd = []string{"sh", "-c", "echo lock-ok"}
	}
	opts := hooksCLIOpts{
		Zone:   time.UTC,
		Herdr:  herdrtest.NewCore("one"),
		Walden: &waldentest.Fake{},
	}
	var args []string
	switch which {
	case "lock":
		args = append([]string{"lock", "res-six", "--factory", sf.hf.dir, "--"}, lockCmd...)
	case "approve":
		args = []string{"approve", "B", "requirements", "--factory", sf.hf.dir}
	case "preflight":
		args = []string{"preflight", sf.wtDir, "--factory", sf.hf.dir}
	case "notify":
		args = []string{"notify", "six-title", "six-body", "--factory", sf.hf.dir}
	case "agents":
		t.Setenv("HERDR_ENV", "1")
		args = []string{"agents", "add", "wf-impl", "--factory", sf.hf.dir}
	case "close":
		args = []string{"close", "--factory", sf.hf.dir}
	default:
		t.Fatalf("unknown command %q", which)
	}
	code, out, errOut := sf.hf.run(args, opts)
	return cmdOutcome{code: code, stdout: out, stderr: errOut}
}

func TestHooks_R1_AC1_DisabledWritesNothingWithEnabledContrast(t *testing.T) {
	col := telemetrytest.NewCollector(t)

	for _, mode := range []string{"unset", "env-empty", "sdk-disabled"} {
		for _, preExisting := range []bool{false, true} {
			sf := newSixRunFixture(t, "r1ac1-"+mode)
			sf.hf.installStandinTelemetry(t, "")
			stateDir := filepath.Join(sf.hf.dir, "state", "telemetry")
			if preExisting {
				if err := os.MkdirAll(stateDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(stateDir, "sentinel.txt"), []byte("keep-me\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			switch mode {
			case "unset":
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
				_ = os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
				_ = os.Unsetenv("OTEL_SDK_DISABLED")
			case "env-empty":
				fEnv, _ := os.ReadFile(filepath.Join(sf.hf.dir, "factory.env"))
				_ = os.WriteFile(filepath.Join(sf.hf.dir, "factory.env"), append(fEnv, []byte("OTEL_EXPORTER_OTLP_ENDPOINT="+col.URL+"\n")...), 0o644)
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
				_ = os.Unsetenv("OTEL_SDK_DISABLED")
			case "sdk-disabled":
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
				t.Setenv("OTEL_SDK_DISABLED", "true")
			}

			before := snapshotDirState(t, stateDir)
			for _, cmd := range []string{"lock", "preflight", "approve", "notify", "agents", "close"} {
				sf.runOne(t, cmd, nil)
			}
			after := snapshotDirState(t, stateDir)
			if !mapsEqualString(before, after) {
				t.Fatalf("mode=%s preExisting=%v: state/telemetry changed:\nbefore=%v\nafter=%v", mode, preExisting, before, after)
			}
		}
	}

	// Enabled contrast: writes spool.
	sfOn := newSixRunFixture(t, "r1ac1-on")
	sfOn.hf.installStandinTelemetry(t, "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	_ = os.Unsetenv("OTEL_SDK_DISABLED")
	sfOn.runOne(t, "lock", nil)
	if countSpoolEvent(t, sfOn.hf.dir, "lock.run") != 1 {
		t.Fatal("enabled contrast did not write lock.run to spool")
	}
}

func TestHooks_R1_AC2_NoEmitSubprocessDisabledOrEnabled(t *testing.T) {
	col := telemetrytest.NewCollector(t)

	// Disabled: zero calls to bin/factory across all 6 commands.
	sfOff := newSixRunFixture(t, "r1ac2-off")
	callsOff := sfOff.hf.installStandinTelemetry(t, "")
	for _, cmd := range []string{"lock", "preflight", "approve", "notify", "agents", "close"} {
		sfOff.runOne(t, cmd, nil)
	}
	if _, err := os.Stat(callsOff); !os.IsNotExist(err) {
		raw, _ := os.ReadFile(callsOff)
		t.Fatalf("disabled commands invoked bin/factory:\n%s", raw)
	}

	// Enabled: all 6 write their spool records directly in Go, zero --emit/--now calls;
	// only close invokes bin/factory telemetry export --final.
	sfOn := newSixRunFixture(t, "r1ac2-on")
	callsOn := sfOn.hf.installStandinTelemetry(t, "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sfOn.hf.dir, col.URL, "metadata")
	for _, cmd := range []string{"lock", "preflight", "approve", "notify", "agents", "close"} {
		sfOn.runOne(t, cmd, nil)
	}
	callsRaw, _ := os.ReadFile(callsOn)
	if strings.Contains(string(callsRaw), "--emit") || strings.Contains(string(callsRaw), "--now") {
		t.Fatalf("enabled commands invoked bin/factory with --emit/--now:\n%s", callsRaw)
	}
	if strings.TrimSpace(string(callsRaw)) != "telemetry export --final" {
		t.Fatalf("enabled commands bin/factory calls = %q, want only %q", strings.TrimSpace(string(callsRaw)), "telemetry export --final")
	}
	for _, ev := range []string{"lock.run", "walden.approve", "delivery.preflight", "operator.notify", "agent.lifecycle", "round.closed"} {
		if n := countSpoolEvent(t, sfOn.hf.dir, ev); n != 1 {
			t.Fatalf("enabled contrast: spool %s count = %d, want 1", ev, n)
		}
	}
}

func TestHooks_R1_AC3_DisabledIdenticalExitAndStdoutAcrossSettings(t *testing.T) {
	col := telemetrytest.NewCollector(t)

	runSuite := func(mode string) map[string]cmdOutcome {
		sf := newSixRunFixture(t, "r1ac3-same")
		sf.hf.installStandinTelemetry(t, "")
		switch mode {
		case "unset":
			_ = os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
			_ = os.Unsetenv("OTEL_SDK_DISABLED")
		case "env-empty":
			fEnv, _ := os.ReadFile(filepath.Join(sf.hf.dir, "factory.env"))
			_ = os.WriteFile(filepath.Join(sf.hf.dir, "factory.env"), append(fEnv, []byte("OTEL_EXPORTER_OTLP_ENDPOINT="+col.URL+"\n")...), 0o644)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
			_ = os.Unsetenv("OTEL_SDK_DISABLED")
		case "sdk-disabled":
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
			t.Setenv("OTEL_SDK_DISABLED", "true")
		}
		res := map[string]cmdOutcome{}
		res["lock-ok"] = sf.runOne(t, "lock", []string{"sh", "-c", "echo cmd-out"})
		res["lock-fail"] = sf.runOne(t, "lock", []string{"sh", "-c", "echo fail-out; exit 7"})
		res["preflight"] = sf.runOne(t, "preflight", nil)
		res["approve"] = sf.runOne(t, "approve", nil)
		res["notify"] = sf.runOne(t, "notify", nil)
		res["agents"] = sf.runOne(t, "agents", nil)
		res["close"] = sf.runOne(t, "close", nil)
		// Normalize per-tempdir factory paths (both symlinked and real) in stdout for cross-run comparison.
		for k, v := range res {
			v.stdout = normalizeScratchPaths(v.stdout, sf.hf.dir, sf.hf.product)
			res[k] = v
		}
		return res
	}

	base := runSuite("unset")
	if base["lock-fail"].code != 7 || !strings.Contains(base["lock-fail"].stdout, "fail-out") {
		t.Fatalf("baseline lock-fail unexpected: %+v", base["lock-fail"])
	}
	for _, nonEmpty := range []string{"lock-ok", "approve", "preflight", "agents", "close"} {
		if strings.TrimSpace(base[nonEmpty].stdout) == "" {
			t.Fatalf("baseline %s had empty stdout", nonEmpty)
		}
	}
	for _, mode := range []string{"env-empty", "sdk-disabled"} {
		got := runSuite(mode)
		for k, want := range base {
			if got[k].code != want.code || got[k].stdout != want.stdout {
				t.Fatalf("mode=%s cmd=%s: got (code=%d out=%q), want (code=%d out=%q)",
					mode, k, got[k].code, got[k].stdout, want.code, want.stdout)
			}
		}
	}
}

func TestHooks_R2_AC1_AllSixExportThroughTelemetryExport(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r2-ac1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")
	callsFile := sf.hf.installStandinTelemetry(t, "")

	for _, cmd := range []string{"lock", "preflight", "approve", "notify", "agents", "close"} {
		out := sf.runOne(t, cmd, nil)
		if out.code != 0 {
			t.Fatalf("cmd %s exited %d: stderr=%q", cmd, out.code, out.stderr)
		}
	}
	callsRaw, _ := os.ReadFile(callsFile)
	if strings.Contains(string(callsRaw), "--emit") || strings.Contains(string(callsRaw), "--now") {
		t.Fatalf("unexpected --emit/--now call:\n%s", callsRaw)
	}

	// Do not reset col between close and export (post-item-E compatible).
	sf.hf.export(t)

	for _, spanName := range []string{"lock.run", "walden.approve", "delivery.preflight"} {
		if got := filterSpansByName(col, spanName); len(got) != 1 {
			t.Fatalf("span %s count = %d, want 1", spanName, len(got))
		}
	}
	for _, evName := range []string{"operator.notify", "agent.lifecycle", "round.closed"} {
		if got := filterLogsByEvent(col, evName); len(got) != 1 {
			t.Fatalf("log %s count = %d, want 1", evName, len(got))
		}
	}
}

func TestHooks_R2_AC2_CreatesMissingStateTelemetry(t *testing.T) {
	hf := newHooksFactory(t, "wf-r2-ac2")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	stateDir := filepath.Join(hf.dir, "state", "telemetry")
	if _, err := os.Stat(stateDir); !os.IsNotExist(err) {
		t.Fatal("state/telemetry should not exist yet")
	}
	code, _, stderr := hf.run([]string{"lock", "res-r2ac2", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC})
	if code != 0 {
		t.Fatalf("lock failed: code=%d stderr=%q", code, stderr)
	}
	if info, err := os.Stat(stateDir); err != nil || !info.IsDir() {
		t.Fatalf("state/telemetry not created as dir: err=%v", err)
	}
	hf.export(t)
	if spans := filterSpansByName(col, "lock.run"); len(spans) != 1 {
		t.Fatalf("got %d lock.run spans, want 1", len(spans))
	}
}

func TestHooks_R2_AC3_ConcurrentAtomicSpoolAppends(t *testing.T) {
	hf := newHooksFactory(t, "wf-r2-ac3")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "full")
	t.Setenv("FACTORY_OTEL_CAPTURE", "full")

	arg := strings.Repeat("x", 3000)
	const workers = 8
	const perWorker = 25

	var wg sync.WaitGroup
	errs := make(chan string, workers*perWorker)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			resName := fmt.Sprintf("res-w%d", worker)
			for i := 0; i < perWorker; i++ {
				code, _, stderr := hf.run([]string{"lock", resName, "--factory", hf.dir, "--", "true", arg}, hooksCLIOpts{Zone: time.UTC})
				if code != 0 {
					errs <- fmt.Sprintf("w%d/%d exit %d: %s", worker, i, code, stderr)
				}
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}

	raw, err := os.ReadFile(filepath.Join(hf.dir, "state", "telemetry", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != workers*perWorker {
		t.Fatalf("spool lines = %d, want %d", len(lines), workers*perWorker)
	}
	for i, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("corrupt line %d: %v", i+1, err)
		}
	}

	hf.export(t)
	if spans := filterSpansByName(col, "lock.run"); len(spans) != workers*perWorker {
		t.Fatalf("exported %d lock.run spans, want %d", len(spans), workers*perWorker)
	}
}

func TestHooks_R2_AC4_FiveNonCloseCommandsMakeZeroHTTPRequests(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r2-ac4")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	for _, cmd := range []string{"lock", "preflight", "approve", "notify", "agents"} {
		out := sf.runOne(t, cmd, nil)
		if out.code != 0 {
			t.Fatalf("cmd %s failed: code=%d stderr=%q", cmd, out.code, out.stderr)
		}
	}
	for _, ev := range []string{"lock.run", "walden.approve", "delivery.preflight", "operator.notify", "agent.lifecycle"} {
		if n := countSpoolEvent(t, sf.hf.dir, ev); n != 1 {
			t.Fatalf("spool %s count = %d, want 1", ev, n)
		}
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("non-close commands sent %d HTTP requests, want 0", len(col.Requests()))
	}
}

func runFaultyStateComparison(t *testing.T) (disabled, enabled map[string]cmdOutcome) {
	t.Helper()
	col := telemetrytest.NewCollector(t)
	runAll := func(enable bool) map[string]cmdOutcome {
		sf := newSixRunFixture(t, "wf-r2-faulty")
		sf.hf.installStandinTelemetry(t, "")
		if err := os.WriteFile(filepath.Join(sf.hf.dir, "state", "telemetry"), []byte("blocker"), 0o644); err != nil {
			t.Fatal(err)
		}
		if enable {
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
			telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")
		} else {
			_ = os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
		}
		out := map[string]cmdOutcome{
			"lock":      sf.runOne(t, "lock", []string{"sh", "-c", "echo cmd-out; exit 7"}),
			"preflight": sf.runOne(t, "preflight", nil),
			"approve":   sf.runOne(t, "approve", nil),
			"notify":    sf.runOne(t, "notify", nil),
			"agents":    sf.runOne(t, "agents", nil),
			"close":     sf.runOne(t, "close", nil),
		}
		for k, v := range out {
			v.stdout = normalizeScratchPaths(v.stdout, sf.hf.dir, sf.hf.product)
			out[k] = v
		}
		return out
	}
	return runAll(false), runAll(true)
}

func TestHooks_R2_AC5_UnwritableStatePreservesExitStatus(t *testing.T) {
	dis, en := runFaultyStateComparison(t)
	if en["lock"].code != 7 {
		t.Fatalf("lock exit = %d, want 7", en["lock"].code)
	}
	if en["close"].code != 0 {
		t.Fatalf("close exit = %d, want 0", en["close"].code)
	}
	for _, cmd := range []string{"lock", "approve", "preflight", "notify", "agents", "close"} {
		if en[cmd].code != dis[cmd].code {
			t.Fatalf("%s exit enabled=%d != disabled=%d", cmd, en[cmd].code, dis[cmd].code)
		}
	}
}

func TestHooks_R2_AC6_UnwritableStatePreservesStdout(t *testing.T) {
	dis, en := runFaultyStateComparison(t)
	if strings.TrimSpace(en["lock"].stdout) != "cmd-out" {
		t.Fatalf("lock stdout = %q, want \"cmd-out\"", en["lock"].stdout)
	}
	for _, cmd := range []string{"approve", "preflight", "notify", "agents", "close"} {
		if strings.TrimSpace(en[cmd].stdout) == "" {
			t.Fatalf("%s had empty stdout", cmd)
		}
	}
	for _, cmd := range []string{"lock", "approve", "preflight", "notify", "agents", "close"} {
		if en[cmd].stdout != dis[cmd].stdout {
			t.Fatalf("%s stdout enabled=%q != disabled=%q", cmd, en[cmd].stdout, dis[cmd].stdout)
		}
	}
}

func TestHooks_R2_AC7_UnwritableStateWarnsOnStderrNoStackTrace(t *testing.T) {
	_, en := runFaultyStateComparison(t)
	for _, cmd := range []string{"lock", "approve", "preflight", "notify", "agents", "close"} {
		se := en[cmd].stderr
		if !strings.Contains(se, "state/telemetry") {
			t.Fatalf("%s stderr missing state/telemetry: %q", cmd, se)
		}
		if strings.Contains(se, "Traceback") || strings.Contains(se, "goroutine") {
			t.Fatalf("%s stderr contains stack trace: %q", cmd, se)
		}
	}
}

func TestHooks_R2_AC8_FactoryEnvEndpointFallback(t *testing.T) {
	hf := newHooksFactory(t, "wf-r2-ac8")
	col := telemetrytest.NewCollector(t)
	// Endpoint set ONLY in factory.env, unset in process environment.
	fEnv, _ := os.ReadFile(filepath.Join(hf.dir, "factory.env"))
	if err := os.WriteFile(filepath.Join(hf.dir, "factory.env"), append(fEnv, []byte("OTEL_EXPORTER_OTLP_ENDPOINT="+col.URL+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	if code, _, se := hf.run([]string{"lock", "res-env", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC}); code != 0 {
		t.Fatalf("lock failed: %d %q", code, se)
	}
	if code, _, se := hf.run([]string{"notify", "t", "b", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC}); code != 0 {
		t.Fatalf("notify failed: %d %q", code, se)
	}
	hf.export(t)

	if len(filterSpansByName(col, "lock.run")) != 1 {
		t.Fatalf("expected 1 lock.run span from factory.env")
	}
	if len(filterLogsByEvent(col, "operator.notify")) != 1 {
		t.Fatalf("expected 1 operator.notify log from factory.env")
	}
}

func TestHooks_R2_AC9_WorktreeItemTracePlacement(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r2-ac9")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	chdirForTest(t, sf.wtDir)
	for _, cmd := range []string{"lock", "preflight", "approve"} {
		out := sf.runOne(t, cmd, nil)
		if out.code != 0 {
			t.Fatalf("%s failed: %d %q", cmd, out.code, out.stderr)
		}
	}
	sf.hf.export(t)

	wantTraceB := independentHooksTraceID(independentHooksRoundID(sf.hf.dir, sf.hf.round), "B")
	for _, name := range []string{"lock.run", "walden.approve", "delivery.preflight"} {
		spans := filterSpansByName(col, name)
		if len(spans) != 1 || spans[0]["traceId"] != wantTraceB {
			t.Fatalf("%s traceId = %v, want item B traceId %s", name, spans, wantTraceB)
		}
	}
}

func TestHooks_R2_AC10_OutsideGitAndUnownedWorktreeRoundTrace(t *testing.T) {
	hf := newHooksFactory(t, "wf-r2-ac10")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	// 1. Outside any git repository
	outside := t.TempDir()
	chdirForTest(t, outside)
	if code, _, se := hf.run([]string{"lock", "res-out", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC}); code != 0 {
		t.Fatalf("lock outside git failed: %d %q", code, se)
	}

	// 2. Unowned git worktree wt/repo/unowned (not registered to any item in board/events.jsonl)
	_, _, wtUnowned := hf.initRepoAndWorktree(t, "repo", "unowned", "unowned")
	chdirForTest(t, wtUnowned)
	if code, _, se := hf.run([]string{"lock", "res-unowned", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC}); code != 0 {
		t.Fatalf("lock unowned wt failed: %d %q", code, se)
	}

	hf.export(t)
	wantRoundTrace := independentHooksTraceID(independentHooksRoundID(hf.dir, hf.round), "")
	spans := filterSpansByName(col, "lock.run")
	if len(spans) != 2 {
		t.Fatalf("got %d lock.run spans, want 2", len(spans))
	}
	for i, sp := range spans {
		if sp["traceId"] != wantRoundTrace {
			t.Fatalf("span[%d] traceId = %v, want round traceId %s", i, sp["traceId"], wantRoundTrace)
		}
	}
}

func TestHooks_R2_AC11_SpanTimestampBrackets(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r2-ac11")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	chdirForTest(t, sf.wtDir)
	before := time.Now().Add(-10 * time.Millisecond).UnixNano()
	for _, cmd := range []string{"lock", "preflight", "approve"} {
		out := sf.runOne(t, cmd, nil)
		if out.code != 0 {
			t.Fatalf("%s failed: %d %q", cmd, out.code, out.stderr)
		}
	}
	after := time.Now().Add(10 * time.Millisecond).UnixNano()
	sf.hf.export(t)

	for _, name := range []string{"lock.run", "walden.approve", "delivery.preflight"} {
		spans := filterSpansByName(col, name)
		if len(spans) != 1 {
			t.Fatalf("%s count = %d, want 1", name, len(spans))
		}
		start, err1 := strconv.ParseInt(spans[0]["startTimeUnixNano"].(string), 10, 64)
		end, err2 := strconv.ParseInt(spans[0]["endTimeUnixNano"].(string), 10, 64)
		if err1 != nil || err2 != nil || start > end || start < before || end > after {
			t.Fatalf("%s times [%d, %d] outside bracket [%d, %d]", name, start, end, before, after)
		}
	}
}

// --- Task 4: R3 (lock.run), R4 (lock.incident), R10 (lock histograms) ---

type fakeLockWatcher struct {
	ch chan struct{}
}

func (w *fakeLockWatcher) Events() <-chan struct{} { return w.ch }
func (w *fakeLockWatcher) Close() error            { return nil }

func createFakeHeldLock(t *testing.T, locksDir, resource string, pid int, root, head, pane string) string {
	t.Helper()
	lockDir := filepath.Join(locksDir, resource+".lock")
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		t.Fatal(err)
	}
	owner := fmt.Sprintf("%d 2026-12-11T12:00:00Z /tmp cmd\n", pid)
	if err := os.WriteFile(filepath.Join(lockDir, "owner"), []byte(owner), 0o644); err != nil {
		t.Fatal(err)
	}
	if pane != "" {
		if err := os.WriteFile(filepath.Join(lockDir, "pane"), []byte(pane+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if root != "" {
		if err := os.WriteFile(filepath.Join(lockDir, "root"), []byte(root+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if head != "" {
		if err := os.WriteFile(filepath.Join(lockDir, "head"), []byte(head+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return lockDir
}

func driveHooksClock(t *testing.T, clk *clocktest.Clock, done <-chan int, step time.Duration, maxSteps int) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second) // clock-bound
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	steps := 0
	for {
		select {
		case code := <-done:
			return code
		case <-tick.C:
			if time.Now().After(deadline) {
				t.Fatalf("timed out driving fake clock (steps=%d, asked=%v)", steps, clk.Asked())
			}
			if steps < maxSteps {
				clk.Advance(step)
				steps++
			}
		}
	}
}

func runTimeoutLockWithClock(t *testing.T, hf *hooksFactory, res, cwd string, command []string) int {
	t.Helper()
	clk := clocktest.New(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	done := make(chan int, 1)
	go func() {
		done <- lock.Execute(lock.Options{
			Factory:    hf.dir,
			Resource:   res,
			Mode:       lock.ModeRun,
			RunTimeout: 1 * time.Second, // clock-bound
			Cwd:        cwd,
			Command:    command,
			Stdout:     io.Discard,
			Stderr:     io.Discard,
			Now:        clk.Now,
			After:      clk.After,
			Notify:     func(string, string) {},
		})
	}()
	return driveHooksClock(t, clk, done, 500*time.Millisecond, 60)
}

func runTimedLockWithClock(t *testing.T, hf *hooksFactory, res string, waitDur, holdDur time.Duration, extra func(*lock.Options)) int {
	t.Helper()
	clk := clocktest.New(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	var w *fakeLockWatcher
	var holderLockDir string
	const fakeHolderPID = 999991

	opts := lock.Options{
		Factory:  hf.dir,
		Resource: res,
		Mode:     lock.ModeRun,
		Poll:     1 * time.Second, // clock-bound
		Command:  []string{"true"},
		Stdout:   io.Discard,
		Stderr:   io.Discard,
		Now:      clk.Now,
		After:    clk.After,
		Notify:   func(string, string) {},
		PIDAlive: func(pid int) bool { return pid == fakeHolderPID },
		BeforeEmit: func() {
			if holdDur > 0 {
				clk.Advance(holdDur)
			}
		},
	}
	if waitDur > 0 {
		holderLockDir = createFakeHeldLock(t, hf.lockDir, res, fakeHolderPID, hf.dir, "", "")
		w = &fakeLockWatcher{ch: make(chan struct{}, 4)}
		opts.Watch = func(dirs ...string) (lock.DirWatcher, error) { return w, nil }
	}
	if extra != nil {
		extra(&opts)
	}

	done := make(chan int, 1)
	go func() {
		done <- lock.Execute(opts)
	}()

	if waitDur > 0 {
		clk.BlockUntil(1)
		if err := os.RemoveAll(holderLockDir); err != nil {
			t.Fatal(err)
		}
		clk.Advance(waitDur)
		w.ch <- struct{}{}
	}

	return <-done
}

func TestHooks_R3_AC1_LockEmitsLockRunSpan(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	code, _, se := hf.run([]string{"lock", "plain", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC})
	if code != 0 {
		t.Fatalf("lock failed: %d %q", code, se)
	}
	hf.export(t)
	if spans := filterSpansByName(col, "lock.run"); len(spans) != 1 {
		t.Fatalf("got %d lock.run spans, want 1", len(spans))
	}
}

func TestHooks_R3_AC2_LockResourceAttr(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac2")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	hf.run([]string{"lock", "plain", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC})
	hf.export(t)
	attrs := telemetrytest.AttrMap(filterSpansByName(col, "lock.run")[0]["attributes"])
	if attrs["lock.resource"]["stringValue"] != "plain" {
		t.Fatalf("lock.resource = %#v, want plain", attrs["lock.resource"])
	}
}

func TestHooks_R3_AC3_LockExitCodes(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac3")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	hf.run([]string{"lock", "r-ok", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC})
	hf.run([]string{"lock", "r-fail", "--factory", hf.dir, "--", "sh", "-c", "exit 7"}, hooksCLIOpts{Zone: time.UTC})
	if rc := runTimeoutLockWithClock(t, hf, "r-to", "", []string{"sleep", "60"}); rc != 124 {
		t.Fatalf("run-timeout rc = %d, want 124", rc)
	}

	hf.export(t)
	spans := filterSpansByName(col, "lock.run")
	if len(spans) != 3 {
		t.Fatalf("got %d lock.run spans, want 3", len(spans))
	}
	got := map[string]string{}
	for _, sp := range spans {
		a := telemetrytest.AttrMap(sp["attributes"])
		got[a["lock.resource"]["stringValue"].(string)] = a["exit_code"]["intValue"].(string)
	}
	if got["r-ok"] != "0" || got["r-fail"] != "7" || got["r-to"] != "124" {
		t.Fatalf("exit_codes = %v, want 0, 7, 124", got)
	}
}

func TestHooks_R3_AC4_LockSpanStatusCodes(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac4")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	hf.run([]string{"lock", "s-ok", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC})
	hf.run([]string{"lock", "s-fail", "--factory", hf.dir, "--", "sh", "-c", "exit 7"}, hooksCLIOpts{Zone: time.UTC})
	runTimeoutLockWithClock(t, hf, "s-to", "", []string{"sleep", "60"})
	hf.export(t)

	got := map[string]string{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		res := telemetrytest.AttrMap(sp["attributes"])["lock.resource"]["stringValue"].(string)
		got[res] = sp["status"].(map[string]any)["code"].(json.Number).String()
	}
	if got["s-ok"] != "1" || got["s-fail"] != "2" || got["s-to"] != "2" {
		t.Fatalf("status codes = %v, want s-ok=1 s-fail=2 s-to=2", got)
	}
}

func TestHooks_R3_AC5_LockWaitMSInjectedClock(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac5")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	// 1. Free lock -> wait_ms == 0
	if rc := runTimedLockWithClock(t, hf, "w-free", 0, 0, nil); rc != 0 {
		t.Fatalf("free rc = %d", rc)
	}
	// 2. Waited lock -> wait_ms == 1500
	if rc := runTimedLockWithClock(t, hf, "w-waited", 1500*time.Millisecond, 0, nil); rc != 0 {
		t.Fatalf("waited rc = %d", rc)
	}
	// 3. Wait timeout -> wait_ms == 2000
	const fakePID = 999992
	createFakeHeldLock(t, hf.lockDir, "w-to", fakePID, hf.dir, "", "")
	clk := clocktest.New(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	done := make(chan int, 1)
	go func() {
		done <- lock.Execute(lock.Options{
			Factory:  hf.dir,
			Resource: "w-to",
			Mode:     lock.ModeRun,
			Timeout:  2 * time.Second, // clock-bound
			Poll:     1 * time.Second, // clock-bound
			Command:  []string{"true"},
			Stdout:   io.Discard,
			Stderr:   io.Discard,
			Now:      clk.Now,
			After:    clk.After,
			Notify:   func(string, string) {},
			PIDAlive: func(pid int) bool { return pid == fakePID },
		})
	}()
	clk.BlockUntil(1)
	clk.Advance(1 * time.Second) // clock-bound
	clk.BlockUntil(1)
	clk.Advance(1 * time.Second) // clock-bound
	if rc := <-done; rc != 75 {
		t.Fatalf("wait-timeout rc = %d, want 75", rc)
	}

	hf.export(t)
	got := map[string]string{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		got[a["lock.resource"]["stringValue"].(string)] = a["wait_ms"]["intValue"].(string)
	}
	if got["w-free"] != "0" || got["w-waited"] != "1500" || got["w-to"] != "2000" {
		t.Fatalf("wait_ms = %v, want w-free=0 w-waited=1500 w-to=2000", got)
	}
}

func TestHooks_R3_AC6_LockHoldMSInjectedClock(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac6")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	if rc := runTimedLockWithClock(t, hf, "h-exact", 0, 2345*time.Millisecond, nil); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	hf.export(t)
	attrs := telemetrytest.AttrMap(filterSpansByName(col, "lock.run")[0]["attributes"])
	if attrs["hold_ms"]["intValue"] != "2345" {
		t.Fatalf("hold_ms = %#v, want 2345", attrs["hold_ms"])
	}
}

func TestHooks_R3_AC7_LockTimedOutAttr(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac7")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	hf.run([]string{"lock", "t-normal", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC})
	runTimeoutLockWithClock(t, hf, "t-out", "", []string{"sleep", "60"})

	hf.export(t)
	got := map[string]any{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		got[a["lock.resource"]["stringValue"].(string)] = a["timed_out"]["boolValue"]
	}
	if got["t-normal"] != false || got["t-out"] != true {
		t.Fatalf("timed_out = %v, want t-normal=false t-out=true", got)
	}
}

func TestHooks_R3_AC8_LockDirtyAttr(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac8")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	if err := os.WriteFile(filepath.Join(hf.dir, "hooks", "d-ok.post.sh"), []byte("return 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hf.dir, "hooks", "d-bad.post.sh"), []byte("return 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	hf.run([]string{"lock", "d-ok", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC})
	hf.run([]string{"lock", "d-bad", "--factory", hf.dir, "--", "true"}, hooksCLIOpts{Zone: time.UTC})
	hf.export(t)

	got := map[string]any{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		got[a["lock.resource"]["stringValue"].(string)] = a["dirty"]["boolValue"]
	}
	if got["d-ok"] != false || got["d-bad"] != true {
		t.Fatalf("dirty = %v, want d-ok=false d-bad=true", got)
	}
}

func TestHooks_R3_AC9_LockWorktreeAttr(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac9")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	_, _, wtDir := hf.initRepoAndWorktree(t, "repo", "feat", "feat")
	subDir := filepath.Join(wtDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "in-wt", Command: []string{"true"}, Cwd: subDir, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "out-wt", Command: []string{"true"}, Cwd: t.TempDir(), Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})

	hf.export(t)
	byRes := map[string]map[string]map[string]any{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		byRes[a["lock.resource"]["stringValue"].(string)] = a
	}
	if byRes["in-wt"]["worktree"]["stringValue"] != "<factory>/wt/repo/feat" {
		t.Fatalf("in-wt worktree = %#v, want <factory>/wt/repo/feat", byRes["in-wt"]["worktree"])
	}
	if _, ok := byRes["out-wt"]["worktree"]; ok {
		t.Fatalf("out-wt unexpectedly set worktree = %#v", byRes["out-wt"]["worktree"])
	}
}

func TestHooks_R3_AC10_LockCommitSHAAttr(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac10")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	_, _, wtDir := hf.initRepoAndWorktree(t, "repo", "feat", "feat")
	wantHead := runIsolatedGit(t, wtDir, "rev-parse", "HEAD")
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "sha-res", Command: []string{"true"}, Cwd: wtDir, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})

	hf.export(t)
	attrs := telemetrytest.AttrMap(filterSpansByName(col, "lock.run")[0]["attributes"])
	if attrs["commit_sha"]["stringValue"] != wantHead {
		t.Fatalf("commit_sha = %#v, want %s", attrs["commit_sha"], wantHead)
	}
}

func TestHooks_R3_AC11_LockCommandCaptureGating(t *testing.T) {
	const marker = "CMD_MARKER_R3_AC11"
	for _, mode := range []string{"metadata", "full"} {
		hf := newHooksFactory(t, "wf-r3-ac11-"+mode)
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
		telemetrytest.Yes(t, hf.dir, col.URL, mode)
		t.Setenv("FACTORY_OTEL_CAPTURE", mode)

		hf.run([]string{"lock", "cmd-res", "--factory", hf.dir, "--", "sh", "-c", "echo " + marker}, hooksCLIOpts{Zone: time.UTC})
		hf.export(t)

		sp := filterSpansByName(col, "lock.run")[0]
		a := telemetrytest.AttrMap(sp["attributes"])
		if mode == "full" {
			if cmdVal, _ := a["command"]["stringValue"].(string); !strings.Contains(cmdVal, marker) {
				t.Fatalf("full mode command attr = %#v, want marker %q", a["command"], marker)
			}
		} else {
			if _, ok := a["command"]; ok {
				t.Fatalf("metadata mode unexpectedly exported command attr: %#v", a["command"])
			}
			for _, req := range col.Requests() {
				decoded, _ := json.Marshal(req.Body)
				if strings.Contains(string(decoded), marker) {
					t.Fatalf("metadata mode leaked marker %q in %s body", marker, req.Path)
				}
			}
		}
	}
}

func TestHooks_R3_AC12_UnacquiredLockOmitsHoldMS(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac12")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	const fakePID = 999993
	// 1. Wait timeout (75)
	createFakeHeldLock(t, hf.lockDir, "u-to", fakePID, hf.dir, "", "")
	clk := clocktest.New(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	done := make(chan int, 1)
	go func() {
		done <- lock.Execute(lock.Options{
			Factory: hf.dir, Resource: "u-to", Timeout: 1 * time.Second, Poll: 1 * time.Second, // clock-bound
			Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard,
			Now: clk.Now, After: clk.After, Notify: func(string, string) {},
			PIDAlive: func(pid int) bool { return pid == fakePID },
		})
	}()
	clk.BlockUntil(1)
	clk.Advance(1 * time.Second) // clock-bound
	if rc := <-done; rc != 75 {
		t.Fatalf("wait timeout rc = %d, want 75", rc)
	}

	// 2. Dirty resource (76)
	if err := os.WriteFile(filepath.Join(hf.lockDir, "u-dirty.dirty"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rc := lock.Execute(lock.Options{Factory: hf.dir, Resource: "u-dirty", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}}); rc != 76 {
		t.Fatalf("dirty rc = %d, want 76", rc)
	}

	// 3. Waiter killed by SIGTERM (143)
	createFakeHeldLock(t, hf.lockDir, "u-sig", fakePID, hf.dir, "", "")
	sigCh := make(chan os.Signal, 1)
	clkSig := clocktest.New(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	doneSig := make(chan int, 1)
	go func() {
		doneSig <- lock.Execute(lock.Options{
			Factory: hf.dir, Resource: "u-sig", Poll: 30 * time.Second, // clock-bound
			Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard,
			Now: clkSig.Now, After: clkSig.After, Signals: sigCh, Notify: func(string, string) {},
			PIDAlive: func(pid int) bool { return pid == fakePID },
		})
	}()
	clkSig.BlockUntil(1)
	sigCh <- syscall.SIGTERM
	if rc := <-doneSig; rc != 143 {
		t.Fatalf("waiter sigterm rc = %d, want 143", rc)
	}

	hf.export(t)
	byRes := map[string]map[string]map[string]any{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		byRes[a["lock.resource"]["stringValue"].(string)] = a
	}
	for res, wantCode := range map[string]string{"u-to": "75", "u-dirty": "76", "u-sig": "143"} {
		a := byRes[res]
		if a == nil || a["exit_code"]["intValue"] != wantCode {
			t.Fatalf("%s attrs = %#v, want exit_code=%s", res, a, wantCode)
		}
		if _, hasHold := a["hold_ms"]; hasHold {
			t.Fatalf("%s must omit hold_ms, got %#v", res, a["hold_ms"])
		}
	}
}

func TestHooks_R3_AC13_HolderSignalsRecordExitCode(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac13")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	for _, tc := range []struct {
		res  string
		sig  os.Signal
		want int
	}{
		{"sig-term", syscall.SIGTERM, 143},
		{"sig-hup", syscall.SIGHUP, 129},
	} {
		sigCh := make(chan os.Signal, 1)
		readyFile := filepath.Join(t.TempDir(), "ready")
		done := make(chan int, 1)
		go func() {
			done <- lock.Execute(lock.Options{
				Factory: hf.dir, Resource: tc.res,
				Command: []string{"sh", "-c", "echo ok > '" + readyFile + "'; exec sleep 60"},
				Stdout:  io.Discard, Stderr: io.Discard, Signals: sigCh, Notify: func(string, string) {},
			})
		}()
		readyOK := false
		deadline := time.Now().Add(10 * time.Second) // clock-bound
		for time.Now().Before(deadline) {
			if _, err := os.Stat(readyFile); err == nil {
				readyOK = true
				break
			}
			runtimeGosched()
		}
		if !readyOK {
			t.Fatalf("%s: ready file %s was not created within 10s", tc.res, readyFile)
		}
		sigCh <- tc.sig
		if rc := <-done; rc != tc.want {
			t.Fatalf("%s rc = %d, want %d", tc.res, rc, tc.want)
		}
	}

	hf.export(t)
	byRes := map[string]string{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		byRes[a["lock.resource"]["stringValue"].(string)] = a["exit_code"]["intValue"].(string)
	}
	if byRes["sig-term"] != "143" || byRes["sig-hup"] != "129" {
		t.Fatalf("signal exit codes = %v, want 143 and 129", byRes)
	}
}

func runtimeGosched() {
	// Yield briefly while polling for the ready marker.
	<-time.After(5 * time.Millisecond)
}

func TestHooks_R3_AC14_NonRunLockModesEmitZeroLockRunSpans(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac14")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	hf.run([]string{"lock", "res-a", "--recover", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC})
	hf.run([]string{"lock", "res-a", "--clear", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC})
	hf.run([]string{"lock", "--bogus", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC})
	hf.export(t)

	if spans := filterSpansByName(col, "lock.run"); len(spans) != 0 {
		t.Fatalf("non-run lock modes emitted %d lock.run spans, want 0", len(spans))
	}
}

func TestHooks_R3_AC15_LockContendedAttr(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac15")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	// 1. Waited -> true
	runTimedLockWithClock(t, hf, "c-waited", 500*time.Millisecond, 0, nil)
	// 2. Wait-timeout -> true
	const fakePID = 999994
	createFakeHeldLock(t, hf.lockDir, "c-to", fakePID, hf.dir, "", "")
	clk := clocktest.New(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	done := make(chan int, 1)
	go func() {
		done <- lock.Execute(lock.Options{
			Factory: hf.dir, Resource: "c-to", Timeout: 1 * time.Second, Poll: 1 * time.Second, // clock-bound
			Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard,
			Now: clk.Now, After: clk.After, Notify: func(string, string) {},
			PIDAlive: func(pid int) bool { return pid == fakePID },
		})
	}()
	clk.BlockUntil(1)
	clk.Advance(1 * time.Second) // clock-bound
	<-done
	// 3. Free -> false
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "c-free", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	// 4. Dirty -> false
	_ = os.WriteFile(filepath.Join(hf.lockDir, "c-dirty.dirty"), []byte("dirty\n"), 0o644)
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "c-dirty", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	// 5. Stale dead lock -> false
	createFakeHeldLock(t, hf.lockDir, "c-stale", 999995, hf.dir, "", "")
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "c-stale", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}, PIDAlive: func(int) bool { return false }})

	hf.export(t)
	got := map[string]any{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		got[a["lock.resource"]["stringValue"].(string)] = a["lock.contended"]["boolValue"]
	}
	want := map[string]bool{"c-waited": true, "c-to": true, "c-free": false, "c-dirty": false, "c-stale": false}
	for k, w := range want {
		if got[k] != w {
			t.Fatalf("%s lock.contended = %v, want %v", k, got[k], w)
		}
	}
}

func TestHooks_R3_AC16_LockOutcomeAllNineCases(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac16")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	// 1. exit 0 -> completed
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "o-ok", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	// 2. exit 7 -> failed
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "o-fail", Command: []string{"sh", "-c", "exit 7"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	// 3. cmd exit 75 under lock -> failed (NOT wait_timeout!)
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "o-cmd75", Command: []string{"sh", "-c", "exit 75"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	// 4. pre-hook fails (70) -> failed
	_ = os.WriteFile(filepath.Join(hf.dir, "hooks", "o-pre.pre.sh"), []byte("#!/bin/sh\nreturn 1\n"), 0o755)
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "o-pre", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	// 5. dirty (76) -> dirty
	_ = os.WriteFile(filepath.Join(hf.lockDir, "o-dirty.dirty"), []byte("dirty\n"), 0o644)
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "o-dirty", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	// 6. wait timeout (75) -> wait_timeout
	const fakePID = 999996
	createFakeHeldLock(t, hf.lockDir, "o-wto", fakePID, hf.dir, "", "")
	clk1 := clocktest.New(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	d1 := make(chan int, 1)
	go func() {
		d1 <- lock.Execute(lock.Options{
			Factory: hf.dir, Resource: "o-wto", Timeout: 1 * time.Second, Poll: 1 * time.Second, // clock-bound
			Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard,
			Now: clk1.Now, After: clk1.After, Notify: func(string, string) {},
			PIDAlive: func(pid int) bool { return pid == fakePID },
		})
	}()
	clk1.BlockUntil(1)
	clk1.Advance(1 * time.Second) // clock-bound
	<-d1
	// 7. run timeout (124) -> run_timeout
	runTimeoutLockWithClock(t, hf, "o-rto", "", []string{"sleep", "60"})
	// 8. waiter interrupted -> interrupted
	createFakeHeldLock(t, hf.lockDir, "o-wsig", fakePID, hf.dir, "", "")
	sigW := make(chan os.Signal, 1)
	clk3 := clocktest.New(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	d3 := make(chan int, 1)
	go func() {
		d3 <- lock.Execute(lock.Options{
			Factory: hf.dir, Resource: "o-wsig", Poll: 30 * time.Second, // clock-bound
			Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard,
			Now: clk3.Now, After: clk3.After, Signals: sigW, Notify: func(string, string) {},
			PIDAlive: func(pid int) bool { return pid == fakePID },
		})
	}()
	clk3.BlockUntil(1)
	sigW <- syscall.SIGTERM
	<-d3
	// 9. holder interrupted -> interrupted
	sigH := make(chan os.Signal, 1)
	ready := filepath.Join(t.TempDir(), "ready")
	d4 := make(chan int, 1)
	go func() {
		d4 <- lock.Execute(lock.Options{
			Factory: hf.dir, Resource: "o-hsig",
			Command: []string{"sh", "-c", "echo x > '" + ready + "'; exec sleep 60"},
			Stdout:  io.Discard, Stderr: io.Discard, Signals: sigH, Notify: func(string, string) {},
		})
	}()
	readyOK := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); { // clock-bound
		if _, err := os.Stat(ready); err == nil {
			readyOK = true
			break
		}
		runtimeGosched()
	}
	if !readyOK {
		t.Fatalf("o-hsig: ready file %s was not created within 10s", ready)
	}
	sigH <- syscall.SIGTERM
	<-d4

	hf.export(t)
	got := map[string]string{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		got[a["lock.resource"]["stringValue"].(string)] = a["lock.outcome"]["stringValue"].(string)
	}
	want := map[string]string{
		"o-ok":    "completed",
		"o-fail":  "failed",
		"o-cmd75": "failed",
		"o-pre":   "failed",
		"o-dirty": "dirty",
		"o-wto":   "wait_timeout",
		"o-rto":   "run_timeout",
		"o-wsig":  "interrupted",
		"o-hsig":  "interrupted",
	}
	for k, w := range want {
		if got[k] != w {
			t.Fatalf("%s lock.outcome = %q, want %q", k, got[k], w)
		}
	}
}

func TestHooks_R3_AC17_LockAgentFromRegister(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac17")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	team := herdrtest.RegisterTeam(t, hf.dir, map[string]string{"wf-impl": "t7"})
	team.As(t, "wf-impl")

	lock.Execute(lock.Options{Factory: hf.dir, Resource: "a-known", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	t.Setenv("HC_TERMINAL_ID", "t9")
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "a-other", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	team.As(t, "")
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "a-unset", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})

	hf.export(t)
	byRes := map[string]map[string]map[string]any{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		byRes[a["lock.resource"]["stringValue"].(string)] = a
	}
	if byRes["a-known"]["agent.name"]["stringValue"] != "wf-impl" {
		t.Fatalf("a-known agent.name = %#v, want wf-impl", byRes["a-known"]["agent.name"])
	}
	for _, r := range []string{"a-other", "a-unset"} {
		if _, ok := byRes[r]["agent.name"]; ok {
			t.Fatalf("%s unexpectedly set agent.name = %#v", r, byRes[r]["agent.name"])
		}
	}
}

func TestHooks_R3_AC18_LockHolderAgentSameFactory(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac18")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	team := herdrtest.RegisterTeam(t, hf.dir, map[string]string{"wf-impl": "t1", "wf-rev": "t2"})
	team.As(t, "wf-impl")

	// 1. Uncontended wf-impl -> no lock.holder.agent
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "ha-free", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	team.As(t, "wf-rev")
	// 2. wf-rev waits behind wf-impl (t1) in same factory -> lock.holder.agent = wf-impl
	runTimedLockWithClock(t, hf, "ha-wait", 500*time.Millisecond, 0, func(o *lock.Options) {
		_ = os.WriteFile(filepath.Join(hf.lockDir, "ha-wait.lock", "pane"), []byte("t1\n"), 0o644)
	})

	hf.export(t)
	byRes := map[string]map[string]map[string]any{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		byRes[a["lock.resource"]["stringValue"].(string)] = a
	}
	if _, ok := byRes["ha-free"]["lock.holder.agent"]; ok {
		t.Fatalf("uncontended ha-free should omit lock.holder.agent")
	}
	if byRes["ha-wait"]["lock.holder.agent"]["stringValue"] != "wf-impl" {
		t.Fatalf("ha-wait lock.holder.agent = %#v, want wf-impl", byRes["ha-wait"]["lock.holder.agent"])
	}
}

func TestHooks_R3_AC19_LockHolderItemSameFactory(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac19")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	_, _, wtDir := hf.initRepoAndWorktree(t, "repo", "feat", "feat")
	hf.addItem(t, "B", "repo", "wt/repo/feat", "feat", "wf-impl")

	// Holder in item B's worktree -> lock.holder.item = B
	runTimedLockWithClock(t, hf, "hi-item", 500*time.Millisecond, 0, func(o *lock.Options) {
		_ = os.WriteFile(filepath.Join(hf.lockDir, "hi-item.lock", "head"), []byte(wtDir+"\n"), 0o644)
	})
	// Holder outside git -> lock.holder.item absent
	runTimedLockWithClock(t, hf, "hi-none", 500*time.Millisecond, 0, func(o *lock.Options) {
		_ = os.Remove(filepath.Join(hf.lockDir, "hi-none.lock", "head"))
	})

	hf.export(t)
	byRes := map[string]map[string]map[string]any{}
	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		byRes[a["lock.resource"]["stringValue"].(string)] = a
	}
	if byRes["hi-item"]["lock.holder.item"]["stringValue"] != "B" {
		t.Fatalf("hi-item lock.holder.item = %#v, want B", byRes["hi-item"]["lock.holder.item"])
	}
	if _, ok := byRes["hi-none"]["lock.holder.item"]; ok {
		t.Fatalf("hi-none unexpectedly set lock.holder.item = %#v", byRes["hi-none"]["lock.holder.item"])
	}
}

func TestHooks_R3_AC20_LockHolderOtherFactory(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac20")
	otherFactory := filepath.Join(t.TempDir(), "other-factory")
	_ = os.MkdirAll(otherFactory, 0o755)
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	team := herdrtest.RegisterTeam(t, hf.dir, map[string]string{"wf-impl": "t1"})
	team.As(t, "wf-impl")

	runTimedLockWithClock(t, hf, "ho-other", 500*time.Millisecond, 0, func(o *lock.Options) {
		_ = os.WriteFile(filepath.Join(hf.lockDir, "ho-other.lock", "root"), []byte(otherFactory+"\n"), 0o644)
		_ = os.WriteFile(filepath.Join(hf.lockDir, "ho-other.lock", "pane"), []byte("t1\n"), 0o644)
	})

	hf.export(t)
	a := telemetrytest.AttrMap(filterSpansByName(col, "lock.run")[0]["attributes"])
	if a["lock.holder.other_factory"]["boolValue"] != true {
		t.Fatalf("lock.holder.other_factory = %#v, want true", a["lock.holder.other_factory"])
	}
	if _, ok := a["lock.holder.agent"]; ok {
		t.Fatalf("other_factory must omit lock.holder.agent")
	}
	if _, ok := a["lock.holder.item"]; ok {
		t.Fatalf("other_factory must omit lock.holder.item")
	}
}

func TestHooks_R3_AC21_WaitPlusHoldMatchesSpanDuration(t *testing.T) {
	hf := newHooksFactory(t, "wf-r3-ac21")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	runTimedLockWithClock(t, hf, "dur-free", 0, 1200*time.Millisecond, nil)
	runTimedLockWithClock(t, hf, "dur-waited", 800*time.Millisecond, 1200*time.Millisecond, nil)
	hf.export(t)

	for _, sp := range filterSpansByName(col, "lock.run") {
		a := telemetrytest.AttrMap(sp["attributes"])
		w, _ := strconv.ParseInt(a["wait_ms"]["intValue"].(string), 10, 64)
		h, _ := strconv.ParseInt(a["hold_ms"]["intValue"].(string), 10, 64)
		s, _ := strconv.ParseInt(sp["startTimeUnixNano"].(string), 10, 64)
		e, _ := strconv.ParseInt(sp["endTimeUnixNano"].(string), 10, 64)
		spanMS := float64(e-s) / 1e6
		if math.Abs(float64(w+h)-spanMS) > 2 {
			t.Fatalf("wait(%d)+hold(%d) != span duration %.2f ms", w, h, spanMS)
		}
	}
}

func emitAllFiveIncidents(t *testing.T, hf *hooksFactory, detailMarker string) {
	t.Helper()
	// 1. timed-out (run-timeout)
	runTimeoutLockWithClock(t, hf, "inc-res", "", []string{"sh", "-c", "sleep 60 # " + detailMarker})

	// 2. dirty (pre hook saves LOCK_STATE, failing sourced post hook marks dirty)
	_ = os.WriteFile(filepath.Join(hf.dir, "hooks", "inc-res.pre.sh"), []byte("echo saved > \"$LOCK_STATE/saved\"\n"), 0o755)
	_ = os.WriteFile(filepath.Join(hf.dir, "hooks", "inc-res.post.sh"), []byte("return 1\n"), 0o755)
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "inc-res", PID: 999998, Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})

	dead := func(int) bool { return false }
	// 3. recover-failed (post hook still fails)
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "inc-res", Mode: lock.ModeRecover, PIDAlive: dead, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})

	// 4. recovered (fix post hook and recover)
	_ = os.WriteFile(filepath.Join(hf.dir, "hooks", "inc-res.post.sh"), []byte("return 0\n"), 0o755)
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "inc-res", Mode: lock.ModeRecover, PIDAlive: dead, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})

	// 5. cleared (make dirty again and --clear)
	_ = os.WriteFile(filepath.Join(hf.lockDir, "inc-res.dirty"), []byte("dirty\n"), 0o644)
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "inc-res", Mode: lock.ModeClear, PIDAlive: dead, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
}

func TestHooks_R4_AC1_IncidentLogCountMatchesIncidentsLog(t *testing.T) {
	hf := newHooksFactory(t, "wf-r4-ac1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	emitAllFiveIncidents(t, hf, "M1")
	hf.export(t)

	raw, err := os.ReadFile(filepath.Join(hf.lockDir, "incidents.log"))
	if err != nil {
		t.Fatal(err)
	}
	fileLines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	logs := filterLogsByEvent(col, "lock.incident")
	if len(logs) != 5 || len(logs) != len(fileLines) {
		t.Fatalf("incident logs=%d incidents.log lines=%d, want 5", len(logs), len(fileLines))
	}
}

func TestHooks_R4_AC2_IncidentResourceAndKinds(t *testing.T) {
	hf := newHooksFactory(t, "wf-r4-ac2")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	emitAllFiveIncidents(t, hf, "M2")
	hf.export(t)

	kinds := []string{}
	for _, lg := range filterLogsByEvent(col, "lock.incident") {
		a := telemetrytest.AttrMap(lg["attributes"])
		if a["lock.resource"]["stringValue"] != "inc-res" {
			t.Fatalf("lock.resource = %#v, want inc-res", a["lock.resource"])
		}
		kinds = append(kinds, a["lock.incident"]["stringValue"].(string))
	}
	want := "timed-out,dirty,recover-failed,recovered,cleared"
	if strings.Join(kinds, ",") != want {
		t.Fatalf("incident kinds = %q, want %q", strings.Join(kinds, ","), want)
	}
}

func TestHooks_R4_AC3_IncidentSeverities(t *testing.T) {
	hf := newHooksFactory(t, "wf-r4-ac3")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	emitAllFiveIncidents(t, hf, "M3")
	hf.export(t)

	got := map[string]string{}
	for _, lg := range filterLogsByEvent(col, "lock.incident") {
		kind := telemetrytest.AttrMap(lg["attributes"])["lock.incident"]["stringValue"].(string)
		got[kind] = lg["severityText"].(string)
	}
	want := map[string]string{
		"timed-out":      "WARN",
		"dirty":          "WARN",
		"recover-failed": "WARN",
		"recovered":      "INFO",
		"cleared":        "INFO",
	}
	for k, w := range want {
		if got[k] != w {
			t.Fatalf("%s severity = %q, want %q", k, got[k], w)
		}
	}
}

func TestHooks_R4_AC4_IncidentDetailCaptureGating(t *testing.T) {
	const marker = "INC_DETAIL_MARKER_R4AC4"
	for _, mode := range []string{"metadata", "full"} {
		hf := newHooksFactory(t, "wf-r4-ac4-"+mode)
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
		telemetrytest.Yes(t, hf.dir, col.URL, mode)
		t.Setenv("FACTORY_OTEL_CAPTURE", mode)

		runTimeoutLockWithClock(t, hf, "inc-det", "", []string{"sh", "-c", "sleep 60 # " + marker})

		hf.export(t)
		lg := filterLogsByEvent(col, "lock.incident")[0]
		a := telemetrytest.AttrMap(lg["attributes"])
		if mode == "full" {
			if det, _ := a["lock.incident.detail"]["stringValue"].(string); !strings.Contains(det, marker) {
				t.Fatalf("full mode lock.incident.detail = %#v, want marker %q", a["lock.incident.detail"], marker)
			}
		} else {
			if _, ok := a["lock.incident.detail"]; ok {
				t.Fatalf("metadata mode unexpectedly exported lock.incident.detail: %#v", a["lock.incident.detail"])
			}
			for _, req := range col.Requests() {
				decoded, _ := json.Marshal(req.Body)
				if strings.Contains(string(decoded), marker) {
					t.Fatalf("metadata mode leaked marker %q in %s body", marker, req.Path)
				}
			}
		}
	}
}

func TestHooks_R4_AC5_RunModeIncidentSharesSpanAndTraceID(t *testing.T) {
	hf := newHooksFactory(t, "wf-r4-ac5")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	_, _, wtDir := hf.initRepoAndWorktree(t, "repo", "feat", "feat")
	hf.addItem(t, "B", "repo", "wt/repo/feat", "feat", "wf-impl")

	runTimeoutLockWithClock(t, hf, "inc-link", wtDir, []string{"sleep", "60"})

	hf.export(t)
	sp := filterSpansByName(col, "lock.run")[0]
	lg := filterLogsByEvent(col, "lock.incident")[0]
	if lg["spanId"] != sp["spanId"] || lg["traceId"] != sp["traceId"] {
		t.Fatalf("incident (%v, %v) != lock.run (%v, %v)", lg["traceId"], lg["spanId"], sp["traceId"], sp["spanId"])
	}
}

func TestHooks_R10_AC1_LockWaitDurationHistogram(t *testing.T) {
	hf := newHooksFactory(t, "wf-r10-ac1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	runTimedLockWithClock(t, hf, "res-w", 500*time.Millisecond, 100*time.Millisecond, nil)
	runTimedLockWithClock(t, hf, "res-w", 1000*time.Millisecond, 100*time.Millisecond, nil)
	runTimedLockWithClock(t, hf, "res-w", 2000*time.Millisecond, 100*time.Millisecond, nil)
	hf.export(t)

	m := filterMetricsByName(col, "factory.lock.wait.duration")[0]
	dp := m["histogram"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
	sumVal, _ := dp["sum"].(json.Number).Float64()
	if dp["count"] != "3" || math.Abs(sumVal-3.5) > 0.003 {
		t.Fatalf("wait histogram count=%v sum=%v, want 3 and 3.5", dp["count"], sumVal)
	}
}

func TestHooks_R10_AC2_LockHeldDurationHistogram(t *testing.T) {
	hf := newHooksFactory(t, "wf-r10-ac2")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	// 2 held locks (1.5s + 2.5s = 4.0s) + 1 wait-timeout (no hold_ms).
	runTimedLockWithClock(t, hf, "res-h", 0, 1500*time.Millisecond, nil)
	runTimedLockWithClock(t, hf, "res-h", 0, 2500*time.Millisecond, nil)
	const fakePID = 999997
	createFakeHeldLock(t, hf.lockDir, "res-h", fakePID, hf.dir, "", "")
	clk := clocktest.New(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	done := make(chan int, 1)
	go func() {
		done <- lock.Execute(lock.Options{
			Factory: hf.dir, Resource: "res-h", Timeout: 1 * time.Second, Poll: 1 * time.Second, // clock-bound
			Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard,
			Now: clk.Now, After: clk.After, Notify: func(string, string) {},
			PIDAlive: func(pid int) bool { return pid == fakePID },
		})
	}()
	clk.BlockUntil(1)
	clk.Advance(1 * time.Second) // clock-bound
	<-done

	hf.export(t)
	m := filterMetricsByName(col, "factory.lock.held.duration")[0]
	dp := m["histogram"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
	sumVal, _ := dp["sum"].(json.Number).Float64()
	if dp["count"] != "2" || math.Abs(sumVal-4.0) > 0.002 {
		t.Fatalf("held histogram count=%v sum=%v, want 2 and 4.0", dp["count"], sumVal)
	}
}

func TestHooks_R10_AC3_LockHistogramPointAttributes(t *testing.T) {
	hf := newHooksFactory(t, "wf-r10-ac3")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	_, _, wtDir := hf.initRepoAndWorktree(t, "repo", "feat", "feat")
	hf.addItem(t, "B", "repo", "wt/repo/feat", "feat", "wf-impl")
	team := herdrtest.RegisterTeam(t, hf.dir, map[string]string{"wf-impl": "t1"})
	team.As(t, "wf-impl")

	// res-a attributed to item B + wf-impl; res-b unattributed.
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "res-a", Command: []string{"true"}, Cwd: wtDir, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	team.As(t, "")
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "res-b", Command: []string{"true"}, Cwd: t.TempDir(), Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	hf.export(t)

	m := filterMetricsByName(col, "factory.lock.wait.duration")[0]
	dps := m["histogram"].(map[string]any)["dataPoints"].([]any)
	if len(dps) != 2 {
		t.Fatalf("got %d wait histogram points, want 2", len(dps))
	}
	sawA, sawB := false, false
	for _, rawDP := range dps {
		a := telemetrytest.AttrMap(rawDP.(map[string]any)["attributes"])
		if a["lock.resource"]["stringValue"] == "res-a" &&
			a["lock.outcome"]["stringValue"] == "completed" &&
			a["factory.item.id"]["stringValue"] == "B" &&
			a["agent.name"]["stringValue"] == "wf-impl" {
			sawA = true
		}
		if a["lock.resource"]["stringValue"] == "res-b" &&
			a["lock.outcome"]["stringValue"] == "completed" &&
			a["factory.item.id"] == nil &&
			a["agent.name"] == nil {
			sawB = true
		}
	}
	if !sawA || !sawB {
		t.Fatalf("missing expected point attributes: %#v", dps)
	}
}

func TestHooks_R10_AC4_LockHistogramBoundsBucketsAndSeriesContinuity(t *testing.T) {
	hf := newHooksFactory(t, "wf-r10-ac4")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	// Cycle 1: wait_ms=1000 (exact boundary <=1 -> bucket 1) + wait_ms=2000 ((1,5] -> bucket 2),
	//          hold_ms=5000 (exact boundary <=5 -> bucket 2).
	runTimedLockWithClock(t, hf, "res-b", 1000*time.Millisecond, 5000*time.Millisecond, nil)
	runTimedLockWithClock(t, hf, "res-b", 2000*time.Millisecond, 5000*time.Millisecond, nil)
	hf.export(t)

	wantBounds := `[0.1,1,5,15,30,60,120,300,600,900,1800,3600]`
	waitM := filterMetricsByName(col, "factory.lock.wait.duration")[0]
	heldM := filterMetricsByName(col, "factory.lock.held.duration")[0]
	if waitM["unit"] != "s" || heldM["unit"] != "s" {
		t.Fatalf("units = (%v, %v), want (\"s\", \"s\")", waitM["unit"], heldM["unit"])
	}

	waitHist := waitM["histogram"].(map[string]any)
	if waitHist["aggregationTemporality"].(json.Number).String() != "1" {
		t.Fatalf("wait temporality = %v, want 1", waitHist["aggregationTemporality"])
	}
	waitDP1 := waitHist["dataPoints"].([]any)[0].(map[string]any)
	gotBounds, _ := json.Marshal(waitDP1["explicitBounds"])
	if string(gotBounds) != wantBounds {
		t.Fatalf("wait explicitBounds = %s, want %s", gotBounds, wantBounds)
	}
	gotWaitBuckets, _ := json.Marshal(waitDP1["bucketCounts"])
	wantWaitBuckets := `["0","1","1","0","0","0","0","0","0","0","0","0","0"]`
	if string(gotWaitBuckets) != wantWaitBuckets {
		t.Fatalf("wait bucketCounts = %s, want %s", gotWaitBuckets, wantWaitBuckets)
	}
	heldHist := heldM["histogram"].(map[string]any)
	if heldHist["aggregationTemporality"].(json.Number).String() != "1" {
		t.Fatalf("held temporality = %v, want 1", heldHist["aggregationTemporality"])
	}
	heldDP1 := heldHist["dataPoints"].([]any)[0].(map[string]any)
	gotHeldBounds, _ := json.Marshal(heldDP1["explicitBounds"])
	if string(gotHeldBounds) != wantBounds {
		t.Fatalf("held explicitBounds = %s, want %s", gotHeldBounds, wantBounds)
	}
	gotHeldBuckets, _ := json.Marshal(heldDP1["bucketCounts"])
	wantHeldBuckets := `["0","0","2","0","0","0","0","0","0","0","0","0","0"]`
	if string(gotHeldBuckets) != wantHeldBuckets {
		t.Fatalf("held bucketCounts = %s, want %s", gotHeldBuckets, wantHeldBuckets)
	}
	end1 := waitDP1["timeUnixNano"].(string)

	// Cycle 2: series continuity b.startTimeUnixNano == a.timeUnixNano.
	col.Reset()
	runTimedLockWithClock(t, hf, "res-b", 500*time.Millisecond, 1000*time.Millisecond, nil)
	hf.export(t)
	waitDP2 := filterMetricsByName(col, "factory.lock.wait.duration")[0]["histogram"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
	if waitDP2["startTimeUnixNano"] != end1 {
		t.Fatalf("cycle 2 startTimeUnixNano = %v, want cycle 1 timeUnixNano %s", waitDP2["startTimeUnixNano"], end1)
	}
}

func TestHooks_R10_AC5_LockHistogramMultiCycleAnd503Retry(t *testing.T) {
	hf := newHooksFactory(t, "wf-r10-ac5")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	// Cycle 1: 2 calls -> count 2
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "res-r", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "res-r", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	hf.export(t)
	c1 := filterMetricsByName(col, "factory.lock.wait.duration")[0]["histogram"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)["count"]
	if c1 != "2" {
		t.Fatalf("cycle 1 count = %v, want 2", c1)
	}

	// Cycle 2: 1 call; 503 on metrics then 200 retry -> single count 1 (total 3)
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "res-r", Command: []string{"true"}, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	col.Reset()
	col.SetStatuses(200, 503)
	code, _, _ := hf.run([]string{"telemetry", "export", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC})
	if code != 1 {
		t.Fatalf("expected export failure on 503 metrics, got code=%d", code)
	}

	col.Reset()
	col.SetStatuses(200, 200)
	hf.export(t)
	c2 := filterMetricsByName(col, "factory.lock.wait.duration")[0]["histogram"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)["count"]
	if c2 != "1" {
		t.Fatalf("cycle 2 retry count = %v, want 1", c2)
	}
}

func TestHooks_R10_AC6_NonLockSpansEmitNoLockHistograms(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r10-ac6")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	if out := sf.runOne(t, "approve", nil); out.code != 0 {
		t.Fatalf("approve failed: %d %q", out.code, out.stderr)
	}
	sf.hf.export(t)

	if len(filterSpansByName(col, "walden.approve")) != 1 {
		t.Fatal("expected 1 walden.approve span")
	}
	if m := filterMetricsByName(col, "factory.lock.wait.duration", "factory.lock.held.duration"); len(m) != 0 {
		t.Fatalf("unexpected lock histograms on approve-only export: %v", m)
	}
}

// --- Task 5: R5 (approve), R6 (preflight), R7 (notify), R8 (agents), R14.AC1/AC3 ---

func runThreeApproveOutcomes(t *testing.T, sf *sixRunFixture) (approvedCode, refusedCode, uncheckedCode int) {
	t.Helper()
	// Add second item C BEFORE call 1 appends an approval event to board/events.jsonl.
	_, _, wtC := sf.hf.initRepoAndWorktree(t, "repo", "feat-c", "feat-c")
	writeWaldenSpecForApprove(t, wtC, "feat-c")
	sf.hf.addItem(t, "C", "repo", "wt/repo/feat-c", "feat-c", "wf-impl")

	// 1. Approved (requirements, status: in-review -> exit 0)
	c1, _, _ := sf.hf.run([]string{"approve", "B", "requirements", "--factory", sf.hf.dir}, hooksCLIOpts{
		Zone:   time.UTC,
		Herdr:  herdrtest.NewCore("one"),
		Walden: &waldentest.Fake{},
	})
	// 2. Refused (design without round 0 -> exit 1)
	c2, _, _ := sf.hf.run([]string{"approve", "B", "design", "--factory", sf.hf.dir}, hooksCLIOpts{
		Zone:   time.UTC,
		Herdr:  herdrtest.NewCore("one"),
		Walden: &waldentest.Fake{},
	})
	// 3. Unchecked (walden status failure on C -> exit 2)
	c3, _, _ := sf.hf.run([]string{"approve", "C", "requirements", "--factory", sf.hf.dir}, hooksCLIOpts{
		Zone:  time.UTC,
		Herdr: herdrtest.NewCore("one"),
		Walden: &waldentest.Fake{
			StatusFails: map[string]error{wtC: errors.New("walden status unavailable")},
		},
	})
	return c1, c2, c3
}

func TestHooks_R5_AC1_ApproveEmitsThreeSpans(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r5-ac1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	c1, c2, c3 := runThreeApproveOutcomes(t, sf)
	if c1 != 0 || c2 != 1 || c3 != 2 {
		t.Fatalf("approve codes = (%d, %d, %d), want (0, 1, 2)", c1, c2, c3)
	}
	sf.hf.export(t)
	if spans := filterSpansByName(col, "walden.approve"); len(spans) != 3 {
		t.Fatalf("got %d walden.approve spans, want 3", len(spans))
	}
}

func TestHooks_R5_AC2_ApproveFeatureAndPhaseAttrs(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r5-ac2")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	sf.hf.run([]string{"approve", "B", "design", "--factory", sf.hf.dir}, hooksCLIOpts{
		Zone:   time.UTC,
		Herdr:  herdrtest.NewCore("one"),
		Walden: &waldentest.Fake{},
	})
	sf.hf.export(t)
	a := telemetrytest.AttrMap(filterSpansByName(col, "walden.approve")[0]["attributes"])
	if a["walden.feature"]["stringValue"] != "feat" || a["walden.phase"]["stringValue"] != "design" {
		t.Fatalf("feature/phase = (%#v, %#v), want (feat, design)", a["walden.feature"], a["walden.phase"])
	}
}

func TestHooks_R5_AC3_ApproveExitCodesAndStatus(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r5-ac3")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	runThreeApproveOutcomes(t, sf)
	sf.hf.export(t)
	spans := filterSpansByName(col, "walden.approve")
	if len(spans) != 3 {
		t.Fatalf("got %d spans, want 3", len(spans))
	}
	want := [][2]string{{"0", "1"}, {"1", "2"}, {"2", "2"}}
	for i, sp := range spans {
		ec := telemetrytest.AttrMap(sp["attributes"])["exit_code"]["intValue"].(string)
		sc := sp["status"].(map[string]any)["code"].(json.Number).String()
		if ec != want[i][0] || sc != want[i][1] {
			t.Fatalf("span[%d] (exit_code=%s, status=%s), want %v", i, ec, sc, want[i])
		}
	}
}

func TestHooks_R5_AC4_ApproveOutcomes(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r5-ac4")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	runThreeApproveOutcomes(t, sf)
	sf.hf.export(t)
	spans := filterSpansByName(col, "walden.approve")
	want := []string{"approved", "refused", "unchecked"}
	for i, w := range want {
		got := telemetrytest.AttrMap(spans[i]["attributes"])["approve.outcome"]["stringValue"]
		if got != w {
			t.Fatalf("span[%d] approve.outcome = %q, want %q", i, got, w)
		}
	}
}

func TestHooks_R5_AC5_ApproveRefusalReason(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r5-ac5")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	code, _, stderr := sf.hf.run([]string{"approve", "B", "design", "--factory", sf.hf.dir}, hooksCLIOpts{
		Zone:   time.UTC,
		Herdr:  herdrtest.NewCore("one"),
		Walden: &waldentest.Fake{},
	})
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	sf.hf.export(t)
	a := telemetrytest.AttrMap(filterSpansByName(col, "walden.approve")[0]["attributes"])
	reason, _ := a["approve.reason"]["stringValue"].(string)
	if reason == "" || strings.HasPrefix(reason, "approve: ") || strings.HasPrefix(reason, "factory: ") {
		t.Fatalf("approve.reason = %q (stderr=%q), want non-empty first refusal line without prefix", reason, stderr)
	}
}

func TestHooks_R5_AC6_ApproveWorktreeAndCommitSHA(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r5-ac6")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")
	wantHead := runIsolatedGit(t, sf.wtDir, "rev-parse", "HEAD")

	if out := sf.runOne(t, "approve", nil); out.code != 0 {
		t.Fatalf("approve failed: %d %q", out.code, out.stderr)
	}
	sf.hf.export(t)
	a := telemetrytest.AttrMap(filterSpansByName(col, "walden.approve")[0]["attributes"])
	if a["worktree"]["stringValue"] != "<factory>/wt/repo/feat" || a["commit_sha"]["stringValue"] != wantHead {
		t.Fatalf("worktree/commit_sha = (%#v, %#v), want (<factory>/wt/repo/feat, %s)", a["worktree"], a["commit_sha"], wantHead)
	}
}

func TestHooks_R5_AC7_ApproveBadArgsEmitZeroSpans(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r5-ac7")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	sf.hf.run([]string{"approve", "--factory", sf.hf.dir}, hooksCLIOpts{Zone: time.UTC})
	sf.hf.run([]string{"approve", "B", "bogusphase", "--factory", sf.hf.dir}, hooksCLIOpts{Zone: time.UTC})
	sf.hf.export(t)
	if spans := filterSpansByName(col, "walden.approve"); len(spans) != 0 {
		t.Fatalf("bad approve args emitted %d spans, want 0", len(spans))
	}
}

func TestHooks_R6_AC1_PreflightCleanAndRefusedSpans(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r6-ac1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	// 1. Clean
	if out := sf.runOne(t, "preflight", nil); out.code != 0 {
		t.Fatalf("clean preflight failed: %d %q", out.code, out.stderr)
	}
	// 2. Refused (dirty worktree)
	_ = os.WriteFile(filepath.Join(sf.wtDir, "dirty.txt"), []byte("x\n"), 0o644)
	if out := sf.runOne(t, "preflight", nil); out.code != 1 {
		t.Fatalf("refused preflight code = %d, want 1", out.code)
	}
	sf.hf.export(t)
	if spans := filterSpansByName(col, "delivery.preflight"); len(spans) != 2 {
		t.Fatalf("got %d delivery.preflight spans, want 2", len(spans))
	}
}

func TestHooks_R6_AC2_PreflightExitCodesAndStatus(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r6-ac2")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	sf.runOne(t, "preflight", nil)
	_ = os.WriteFile(filepath.Join(sf.wtDir, "dirty.txt"), []byte("x\n"), 0o644)
	sf.runOne(t, "preflight", nil)
	sf.hf.export(t)

	spans := filterSpansByName(col, "delivery.preflight")
	want := [][2]string{{"0", "1"}, {"1", "2"}}
	for i, sp := range spans {
		ec := telemetrytest.AttrMap(sp["attributes"])["exit_code"]["intValue"].(string)
		sc := sp["status"].(map[string]any)["code"].(json.Number).String()
		if ec != want[i][0] || sc != want[i][1] {
			t.Fatalf("span[%d] (exit_code=%s, status=%s), want %v", i, ec, sc, want[i])
		}
	}
}

func TestHooks_R6_AC3_PreflightOutcomes(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r6-ac3")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	// 1. passed
	sf.runOne(t, "preflight", nil)
	// 2. refused (delivery check exits 1)
	chk := filepath.Join(sf.hf.dir, "checks", "c.delivery.sh")
	_ = os.WriteFile(chk, []byte("#!/bin/sh\necho 'REFUSED: bad1'\necho 'REFUSED: bad2'\nexit 1\n"), 0o755)
	sf.runOne(t, "preflight", nil)
	// 3. unchecked (delivery check exits 3)
	_ = os.WriteFile(chk, []byte("#!/bin/sh\necho 'cannot check'\nexit 3\n"), 0o755)
	sf.runOne(t, "preflight", nil)

	sf.hf.export(t)
	spans := filterSpansByName(col, "delivery.preflight")
	want := []string{"passed", "refused", "unchecked"}
	if len(spans) != 3 {
		t.Fatalf("got %d spans, want 3", len(spans))
	}
	for i, w := range want {
		got := telemetrytest.AttrMap(spans[i]["attributes"])["delivery.outcome"]["stringValue"]
		if got != w {
			t.Fatalf("span[%d] delivery.outcome = %q, want %q", i, got, w)
		}
	}
}

func TestHooks_R6_AC4_PreflightFindingsCount(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r6-ac4")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	sf.runOne(t, "preflight", nil)
	_ = os.WriteFile(filepath.Join(sf.hf.dir, "checks", "c1.delivery.sh"), []byte("#!/bin/sh\necho 'REFUSED: finding one'\nexit 1\n"), 0o755)
	_ = os.WriteFile(filepath.Join(sf.hf.dir, "checks", "c2.delivery.sh"), []byte("#!/bin/sh\necho 'REFUSED: finding two'\nexit 1\n"), 0o755)
	sf.runOne(t, "preflight", nil)

	sf.hf.export(t)
	spans := filterSpansByName(col, "delivery.preflight")
	f0 := telemetrytest.AttrMap(spans[0]["attributes"])["delivery.findings"]["intValue"]
	f1 := telemetrytest.AttrMap(spans[1]["attributes"])["delivery.findings"]["intValue"]
	if f0 != "0" || f1 != "2" {
		t.Fatalf("delivery.findings = (%v, %v), want (0, 2)", f0, f1)
	}
}

func TestHooks_R6_AC5_PreflightFeaturesAttr(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r6-ac5")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")
	wf := &waldentest.Fake{
		ReleaseChecks: map[string]waldentest.Result{
			"feat-a": {OK: true, Out: "RELEASABLE"},
			"feat-b": {OK: true, Out: "RELEASABLE"},
			"":       {OK: true, Out: "RELEASABLE"},
		},
	}

	sf.hf.run([]string{"preflight", sf.wtDir, "feat-a", "feat-b", "--factory", sf.hf.dir}, hooksCLIOpts{Zone: time.UTC, Walden: wf})
	sf.hf.run([]string{"preflight", sf.wtDir, "--all", "--factory", sf.hf.dir}, hooksCLIOpts{Zone: time.UTC, Walden: wf})
	sf.hf.run([]string{"preflight", sf.wtDir, "--factory", sf.hf.dir}, hooksCLIOpts{Zone: time.UTC, Walden: wf})
	sf.hf.export(t)

	spans := filterSpansByName(col, "delivery.preflight")
	if len(spans) != 3 {
		t.Fatalf("got %d spans, want 3", len(spans))
	}
	if got := telemetrytest.AttrMap(spans[0]["attributes"])["delivery.features"]["stringValue"]; got != "feat-a feat-b" {
		t.Fatalf("span[0] delivery.features = %q, want \"feat-a feat-b\"", got)
	}
	if got := telemetrytest.AttrMap(spans[1]["attributes"])["delivery.features"]["stringValue"]; got != "--all" {
		t.Fatalf("span[1] delivery.features = %q, want \"--all\"", got)
	}
	if _, ok := telemetrytest.AttrMap(spans[2]["attributes"])["delivery.features"]; ok {
		t.Fatal("span[2] without features should omit delivery.features")
	}
}

func TestHooks_R6_AC6_PreflightWorktreeAndCommitSHA(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r6-ac6")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")
	wantHead := runIsolatedGit(t, sf.wtDir, "rev-parse", "HEAD")

	if out := sf.runOne(t, "preflight", nil); out.code != 0 {
		t.Fatalf("preflight failed: %d %q", out.code, out.stderr)
	}
	sf.hf.export(t)
	a := telemetrytest.AttrMap(filterSpansByName(col, "delivery.preflight")[0]["attributes"])
	if a["worktree"]["stringValue"] != "<factory>/wt/repo/feat" || a["commit_sha"]["stringValue"] != wantHead {
		t.Fatalf("worktree/commit_sha = (%#v, %#v), want (<factory>/wt/repo/feat, %s)", a["worktree"], a["commit_sha"], wantHead)
	}
}

func TestHooks_R6_AC7_PreflightBadArgsEmitZeroSpans(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r6-ac7")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	sf.hf.run([]string{"preflight", "--factory", sf.hf.dir}, hooksCLIOpts{Zone: time.UTC})
	sf.hf.run([]string{"preflight", sf.wtDir, "--all", "feat-a", "--factory", sf.hf.dir}, hooksCLIOpts{Zone: time.UTC})
	sf.hf.run([]string{"preflight", "--bogus", sf.wtDir, "--factory", sf.hf.dir}, hooksCLIOpts{Zone: time.UTC})
	sf.hf.export(t)
	if spans := filterSpansByName(col, "delivery.preflight"); len(spans) != 0 {
		t.Fatalf("bad preflight args emitted %d spans, want 0", len(spans))
	}
}

type failingDesktopNotifier struct{}

func (failingDesktopNotifier) OSAScript(context.Context, string, string) error {
	return errors.New("osascript unavailable")
}

func (failingDesktopNotifier) NotifySend(context.Context, string, string) error {
	return errors.New("notify-send unavailable")
}

func TestHooks_R7_AC1_NotifyEmitsOperatorNotifyLog(t *testing.T) {
	hf := newHooksFactory(t, "r1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	if code, _, se := hf.run([]string{"notify", "Need OK", "please check", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Desktop: failingDesktopNotifier{}}); code != 0 {
		t.Fatalf("notify failed: %d %q", code, se)
	}
	hf.export(t)
	if logs := filterLogsByEvent(col, "operator.notify"); len(logs) != 1 {
		t.Fatalf("got %d operator.notify logs, want 1", len(logs))
	}
}

func TestHooks_R7_AC2_NotifyBodyIncludesRoundAndTitle(t *testing.T) {
	hf := newHooksFactory(t, "r1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	hf.run([]string{"notify", "title", "body", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Desktop: failingDesktopNotifier{}})
	hf.export(t)
	lg := filterLogsByEvent(col, "operator.notify")[0]
	if lg["body"].(map[string]any)["stringValue"] != "[r1] title" {
		t.Fatalf("body = %#v, want \"[r1] title\"", lg["body"])
	}
}

func TestHooks_R7_AC3_NotifyBodyCaptureGating(t *testing.T) {
	const marker = "NOTIFY_BODY_MARKER_R7AC3"
	for _, mode := range []string{"metadata", "full"} {
		hf := newHooksFactory(t, "r7ac3-"+mode)
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
		telemetrytest.Yes(t, hf.dir, col.URL, mode)
		t.Setenv("FACTORY_OTEL_CAPTURE", mode)

		hf.run([]string{"notify", "t", marker, "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Desktop: failingDesktopNotifier{}})
		hf.export(t)
		a := telemetrytest.AttrMap(filterLogsByEvent(col, "operator.notify")[0]["attributes"])
		if mode == "full" {
			if a["notify.body"]["stringValue"] != marker {
				t.Fatalf("full mode notify.body = %#v, want %q", a["notify.body"], marker)
			}
		} else {
			if _, ok := a["notify.body"]; ok {
				t.Fatalf("metadata mode unexpectedly exported notify.body: %#v", a["notify.body"])
			}
			for _, req := range col.Requests() {
				decoded, _ := json.Marshal(req.Body)
				if strings.Contains(string(decoded), marker) {
					t.Fatalf("metadata mode leaked marker %q in %s body", marker, req.Path)
				}
			}
		}
	}
}

type deliveredDesktop struct{ failingDesktopNotifier }

func (deliveredDesktop) OSAScript(context.Context, string, string) error { return nil }

func TestHooks_R7_AC4_NotifyChannelDesktopVsBell(t *testing.T) {
	hf := newHooksFactory(t, "r7ac4")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	t.Setenv("FACTORY_NOTIFY_SILENT", "")
	t.Setenv("HERDR_ENV", "1")
	legacy := herdrtest.NewCore("one")
	for _, d := range []notify.DesktopNotifier{deliveredDesktop{}, failingDesktopNotifier{}} {
		if code, _, se := hf.run([]string{"notify", "title", "body", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: legacy, Desktop: d}); code != 0 {
			t.Fatalf("notify: %d %s", code, se)
		}
	}
	if len(legacy.Calls()) != 0 {
		t.Fatal("operator alert reached Herdr")
	}
	hf.export(t)
	logs := filterLogsByEvent(col, "operator.notify")
	if len(logs) != 2 {
		t.Fatalf("got %d operator.notify logs, want 2", len(logs))
	}
	ch0 := telemetrytest.AttrMap(logs[0]["attributes"])["notify.channel"]["stringValue"]
	ch1 := telemetrytest.AttrMap(logs[1]["attributes"])["notify.channel"]["stringValue"]
	if ch0 != "desktop" || ch1 != "bell" {
		t.Fatalf("notify.channel = (%q, %q), want (desktop, bell)", ch0, ch1)
	}
}

func TestHooks_R7_AC5_NotifyBadArgsAndHelpEmitZeroLogs(t *testing.T) {
	hf := newHooksFactory(t, "r7ac5")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")

	hf.run([]string{"notify", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC})
	hf.run([]string{"notify", "--help"}, hooksCLIOpts{Zone: time.UTC})
	hf.export(t)
	if logs := filterLogsByEvent(col, "operator.notify"); len(logs) != 0 {
		t.Fatalf("got %d operator.notify logs, want 0", len(logs))
	}
}

func TestHooks_R8_AC1_AgentsUpAndAddEmitStartLogs(t *testing.T) {
	hf := newHooksFactory(t, "r8ac1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	t.Setenv("HERDR_ENV", "1")
	team := "# name\trole\tkind\targs\n" +
		"wf-orch\torchestrator\tpi\t--model test\n" +
		"wf-impl\timplementer\tpi\t--model test\n" +
		"#off wf-rev\treviewer\tclaude\t--model test\n"
	_ = os.WriteFile(filepath.Join(hf.dir, "team.tsv"), []byte(team), 0o644)

	fake := herdrtest.NewCore("one")
	if code, _, se := hf.run([]string{"agents", "up", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: fake}); code != 0 {
		t.Fatalf("agents up failed: %d %q", code, se)
	}
	if code, _, se := hf.run([]string{"agents", "add", "wf-rev", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: fake}); code != 0 {
		t.Fatalf("agents add failed: %d %q", code, se)
	}

	hf.export(t)
	logs := filterLogsByEvent(col, "agent.lifecycle")
	if len(logs) != 3 {
		t.Fatalf("got %d agent.lifecycle logs, want 3", len(logs))
	}
	for i, lg := range logs {
		if act := telemetrytest.AttrMap(lg["attributes"])["agent.action"]["stringValue"]; act != "start" {
			t.Fatalf("log[%d] agent.action = %q, want start", i, act)
		}
	}
}

func TestHooks_R8_AC2_AgentsStartAttrsMatchTeamAndTerminals(t *testing.T) {
	hf := newHooksFactory(t, "r8ac2")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	t.Setenv("HERDR_ENV", "1")

	fake := herdrtest.NewCore("one")
	if code, _, se := hf.run([]string{"agents", "add", "wf-impl", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: fake}); code != 0 {
		t.Fatalf("agents add failed: %d %q", code, se)
	}
	var reg struct {
		Members map[string]struct{ Address string }
	}
	raw, err := os.ReadFile(filepath.Join(hf.dir, "state", "terminals.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &reg); err != nil {
		t.Fatal(err)
	}
	wantPane := reg.Members["wf-impl"].Address

	hf.export(t)
	a := telemetrytest.AttrMap(filterLogsByEvent(col, "agent.lifecycle")[0]["attributes"])
	if a["agent.name"]["stringValue"] != "wf-impl" ||
		a["agent.role"]["stringValue"] != "implementer" ||
		a["agent.kind"]["stringValue"] != "pi" ||
		a["agent.pane"]["stringValue"] != wantPane || wantPane == "" {
		t.Fatalf("agent attrs = %#v, want (wf-impl, implementer, pi, %q)", a, wantPane)
	}
}

func TestHooks_R8_AC3_AgentsRemoveEmitsRemoveLog(t *testing.T) {
	hf := newHooksFactory(t, "r8ac3")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	t.Setenv("HERDR_ENV", "1")

	fake := herdrtest.NewCore("one")
	hf.run([]string{"agents", "add", "wf-impl", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: fake})
	if code, _, se := hf.run([]string{"agents", "remove", "wf-impl", "--force", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: fake}); code != 0 {
		t.Fatalf("agents remove failed: %d %q", code, se)
	}

	hf.export(t)
	logs := filterLogsByEvent(col, "agent.lifecycle")
	if len(logs) != 2 {
		t.Fatalf("got %d agent.lifecycle logs, want 2", len(logs))
	}
	a := telemetrytest.AttrMap(logs[1]["attributes"])
	if a["agent.action"]["stringValue"] != "remove" || a["agent.name"]["stringValue"] != "wf-impl" {
		t.Fatalf("remove log attrs = %#v, want action=remove name=wf-impl", a)
	}
}

func TestHooks_R8_AC4_AgentsStartFailedErrorSeverity(t *testing.T) {
	hf := newHooksFactory(t, "r8ac4")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	t.Setenv("HERDR_ENV", "1")

	fake := herdrtest.NewCore("one")
	fake.Before = func(_ context.Context, q herdrtest.Request) error {
		if q.Method == "terminal.run" {
			return errors.New("start boom")
		}
		return nil
	}
	code, _, _ := hf.run([]string{"agents", "add", "wf-impl", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: fake})
	if code == 0 {
		t.Fatal("expected non-zero exit when agent start fails")
	}

	hf.export(t)
	logs := filterLogsByEvent(col, "agent.lifecycle")
	if len(logs) != 1 {
		t.Fatalf("got %d agent.lifecycle logs, want 1", len(logs))
	}
	a := telemetrytest.AttrMap(logs[0]["attributes"])
	if a["agent.action"]["stringValue"] != "start-failed" ||
		a["agent.name"]["stringValue"] != "wf-impl" ||
		logs[0]["severityText"] != "ERROR" {
		t.Fatalf("start-failed log = %#v", logs[0])
	}
}

func TestHooks_R8_AC5_AgentsReadOnlyAndDryRunEmitZeroLogs(t *testing.T) {
	hf := newHooksFactory(t, "r8ac5")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	t.Setenv("HERDR_ENV", "1")

	fake := herdrtest.NewCore("one")
	hf.run([]string{"agents", "list", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: fake})
	hf.run([]string{"agents", "kinds", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: fake})
	hf.run([]string{"agents", "up", "--dry-run", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: fake})
	hf.run([]string{"agents", "add", "wf-impl", "--dry-run", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: fake})

	hf.export(t)
	if logs := filterLogsByEvent(col, "agent.lifecycle"); len(logs) != 0 {
		t.Fatalf("read-only/dry-run agents commands emitted %d logs, want 0", len(logs))
	}
}

func TestHooks_R14_AC1_ItemIDOnFourWorktreeRecords(t *testing.T) {
	sf := newSixRunFixture(t, "wf-r14-ac1")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "metadata")

	// 1. delivery.preflight (before approve dirties wt)
	if out := sf.runOne(t, "preflight", nil); out.code != 0 {
		t.Fatalf("preflight failed: %d %q", out.code, out.stderr)
	}
	// 2. walden.approve
	if out := sf.runOne(t, "approve", nil); out.code != 0 {
		t.Fatalf("approve failed: %d %q", out.code, out.stderr)
	}
	// 3 & 4. lock.run + lock.incident (run-timeout inside wtDir)
	runTimeoutLockWithClock(t, sf.hf, "r14-res", sf.wtDir, []string{"sleep", "60"})

	sf.hf.export(t)
	wantTraceB := independentHooksTraceID(independentHooksRoundID(sf.hf.dir, sf.hf.round), "B")

	for _, name := range []string{"lock.run", "walden.approve", "delivery.preflight"} {
		spans := filterSpansByName(col, name)
		if len(spans) != 1 {
			t.Fatalf("%s count = %d, want 1", name, len(spans))
		}
		if spans[0]["traceId"] != wantTraceB {
			t.Fatalf("%s traceId = %v, want %s", name, spans[0]["traceId"], wantTraceB)
		}
		if got := telemetrytest.AttrMap(spans[0]["attributes"])["factory.item.id"]["stringValue"]; got != "B" {
			t.Fatalf("%s factory.item.id = %q, want B", name, got)
		}
	}
	incLogs := filterLogsByEvent(col, "lock.incident")
	if len(incLogs) != 1 || incLogs[0]["traceId"] != wantTraceB ||
		telemetrytest.AttrMap(incLogs[0]["attributes"])["factory.item.id"]["stringValue"] != "B" {
		t.Fatalf("lock.incident = %#v, want traceId=%s and factory.item.id=B", incLogs, wantTraceB)
	}
}

func TestHooks_R14_AC3_RoundRecordsOmitItemID(t *testing.T) {
	hf := newHooksFactory(t, "wf-r14-ac3")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, hf.dir, col.URL, "metadata")
	t.Setenv("HERDR_ENV", "1")
	hf.installStandinTelemetry(t, "")

	// 1. lock outside git
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "r14-out", Command: []string{"true"}, Cwd: t.TempDir(), Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	// 2. lock in unowned worktree
	_, checkout, wtUnowned := hf.initRepoAndWorktree(t, "repo", "unowned", "unowned")
	lock.Execute(lock.Options{Factory: hf.dir, Resource: "r14-unowned", Command: []string{"true"}, Cwd: wtUnowned, Stdout: io.Discard, Stderr: io.Discard, Notify: func(string, string) {}})
	// 3. notify
	hf.run([]string{"notify", "t", "b", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC})
	// 4. agents add
	hf.run([]string{"agents", "add", "wf-impl", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: herdrtest.NewCore("one")})
	// 5. _integration commit
	wtInt := filepath.Join(hf.dir, "wt", "repo", "_integration")
	runIsolatedGit(t, checkout, "worktree", "add", "-b", "integration-r14", wtInt, "origin/main")
	_ = os.WriteFile(filepath.Join(wtInt, "int.txt"), []byte("x\n"), 0o644)
	runIsolatedGit(t, wtInt, "add", "int.txt")
	runIsolatedGit(t, wtInt, "commit", "-m", "int commit")
	// 6. close (do not reset col between close and export)
	hf.run([]string{"close", "--factory", hf.dir}, hooksCLIOpts{Zone: time.UTC, Herdr: herdrtest.NewCore("one")})

	hf.export(t)

	lockSpans := filterSpansByName(col, "lock.run")
	if len(lockSpans) != 2 {
		t.Fatalf("got %d lock.run spans, want 2", len(lockSpans))
	}
	for i, sp := range lockSpans {
		if _, ok := telemetrytest.AttrMap(sp["attributes"])["factory.item.id"]; ok {
			t.Fatalf("lock.run[%d] unexpectedly has factory.item.id", i)
		}
	}
	for _, ev := range []string{"operator.notify", "agent.lifecycle", "round.closed", "factory.git.commit"} {
		logs := filterLogsByEvent(col, ev)
		if len(logs) != 1 {
			t.Fatalf("%s count = %d, want 1", ev, len(logs))
		}
		if _, ok := telemetrytest.AttrMap(logs[0]["attributes"])["factory.item.id"]; ok {
			t.Fatalf("%s unexpectedly has factory.item.id", ev)
		}
	}
}

func TestHooks_EndToEnd_Binary(t *testing.T) {
	sf := newSixRunFixture(t, "wf-hooks-e2e")
	col := telemetrytest.NewCollector(t)
	telemetrytest.Yes(t, sf.hf.dir, col.URL, "full")

	binPath := filepath.Join(t.TempDir(), "factory")
	build := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ../../cmd/factory: %v\n%s", err, out)
	}

	// Only isolated Core and Walden scripts are reachable.
	rt := herdrtest.Install(t)
	fakeBin := rt.Bin
	fakeWalden := `#!/bin/sh
case "$1" in
  status) printf '{"ok":true,"result":{"documents":[{"name":"requirements.md","status":"in-review","fresh":true}]}}\n' ;;
  approve) echo 'approved' ;;
  release) echo 'RELEASABLE' ;;
  *) echo 'ok' ;;
esac
`
	if err := os.WriteFile(filepath.Join(fakeBin, "walden"), []byte(fakeWalden), 0o755); err != nil {
		t.Fatal(err)
	}

	// Wrapper at <factory>/bin/factory records every subprocess invocation and delegates to compiled binPath.
	callsFile := filepath.Join(t.TempDir(), "e2e-tel.calls")
	wrapper := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + callsFile + "'\nexec \"" + binPath + "\" \"$@\" --factory \"" + sf.hf.dir + "\"\n"
	if err := os.WriteFile(filepath.Join(sf.hf.dir, "bin", "factory"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}

	// Add a new unpushed commit in item B's worktree wt/repo/feat.
	if err := os.WriteFile(filepath.Join(sf.wtDir, "feature.txt"), []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runIsolatedGit(t, sf.wtDir, "add", "feature.txt")
	runIsolatedGit(t, sf.wtDir, "commit", "-m", "e2e feature commit")

	runBin := func(cwd string, args ...string) {
		t.Helper()
		cmd := exec.Command(binPath, args...)
		cmd.Dir = cwd
		cmd.Env = []string{
			"PATH=" + fakeBin + ":" + os.Getenv("PATH"),
			"HOME=" + sf.hf.homeDir,
			"CLAUDE_CONFIG_DIR=" + filepath.Join(sf.hf.homeDir, ".claude"),
			"NO_PROXY=127.0.0.1",
			"FACTORY_NOTIFY_SILENT=1",
			"HC_SOCKET=" + filepath.Join(rt.State, "endpoint"),
			"OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL,
			"FACTORY_OTEL_CAPTURE=full",
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("factory %v failed: %v\n%s", args, err, out)
		}
	}

	// Run all 6 hooked commands (preflight before approve so wtDir is clean).
	runBin(sf.wtDir, "lock", "e2e-res", "--factory", sf.hf.dir, "--", "true")
	runBin(sf.hf.dir, "preflight", sf.wtDir, "--factory", sf.hf.dir)
	runBin(sf.hf.dir, "approve", "B", "requirements", "--factory", sf.hf.dir)
	runBin(sf.hf.dir, "notify", "e2e-title", "e2e-body", "--factory", sf.hf.dir)
	runBin(sf.hf.dir, "agents", "add", "wf-impl", "--factory", sf.hf.dir)
	runBin(sf.hf.dir, "close", "--factory", sf.hf.dir)

	// Confirm only close invoked <factory>/bin/factory (for telemetry export --final) with zero --emit/--now calls.
	callsRaw, err := os.ReadFile(callsFile)
	if err != nil {
		t.Fatalf("read wrapper calls file: %v", err)
	}
	if strings.Contains(string(callsRaw), "--emit") || strings.Contains(string(callsRaw), "--now") {
		t.Fatalf("compiled binary called bin/factory with --emit/--now:\n%s", callsRaw)
	}
	if strings.TrimSpace(string(callsRaw)) != "telemetry export --final" {
		t.Fatalf("compiled binary calls to bin/factory = %q, want %q", strings.TrimSpace(string(callsRaw)), "telemetry export --final")
	}

	// Do not reset col between close and telemetry export (post-item-E compatible).
	runBin(sf.hf.dir, "telemetry", "export", "--factory", sf.hf.dir)

	for _, spanName := range []string{"lock.run", "walden.approve", "delivery.preflight"} {
		spans := filterSpansByName(col, spanName)
		if len(spans) != 1 {
			t.Fatalf("e2e span %s count = %d, want 1", spanName, len(spans))
		}
		if got := telemetrytest.AttrMap(spans[0]["attributes"])["factory.item.id"]["stringValue"]; got != "B" {
			t.Fatalf("e2e span %s factory.item.id = %q, want B", spanName, got)
		}
	}
	for _, ev := range []string{"operator.notify", "agent.lifecycle", "round.closed"} {
		if logs := filterLogsByEvent(col, ev); len(logs) != 1 {
			t.Fatalf("e2e log %s count = %d, want 1", ev, len(logs))
		}
	}
	// Commit logs include the walden spec commit + e2e feature commit (both on item B).
	cLogs := filterLogsByEvent(col, "factory.git.commit")
	if len(cLogs) < 1 {
		t.Fatalf("e2e factory.git.commit count = %d, want >= 1", len(cLogs))
	}
	for _, lg := range cLogs {
		if got := telemetrytest.AttrMap(lg["attributes"])["factory.item.id"]["stringValue"]; got != "B" {
			t.Fatalf("e2e commit factory.item.id = %q, want B", got)
		}
	}
	for _, mName := range []string{
		"factory.lock.wait.duration",
		"factory.lock.held.duration",
		"factory.code.lines_added",
		"factory.code.lines_deleted",
		"factory.code.files_changed",
	} {
		if m := filterMetricsByName(col, mName); len(m) != 1 {
			t.Fatalf("e2e metric %s count = %d, want 1", mName, len(m))
		}
	}

	// Second export must produce zero duplicate commit logs.
	col.Reset()
	runBin(sf.hf.dir, "telemetry", "export", "--factory", sf.hf.dir)
	if logs := filterLogsByEvent(col, "factory.git.commit"); len(logs) != 0 {
		t.Fatalf("second export emitted %d duplicate commit logs, want 0", len(logs))
	}
}
