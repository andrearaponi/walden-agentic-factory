package status

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

type factoryBuilder struct {
	t      *testing.T
	dir    string
	events []string
	seq    int64
}

func newFactory(t *testing.T, team string) *factoryBuilder {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"board", "state", "wt"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(team), 0o644); err != nil {
		t.Fatal(err)
	}
	// Isolate LOCK_DIR to a clean scratch folder by default.
	locks := filepath.Join(t.TempDir(), "locks")
	if err := os.MkdirAll(locks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("LOCK_DIR=\""+locks+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &factoryBuilder{t: t, dir: dir}
}

func (f *factoryBuilder) lockDir() string {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.dir, "factory.env"))
	if err != nil {
		f.t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "LOCK_DIR="); ok {
			return strings.Trim(rest, `"'`)
		}
	}
	f.t.Fatal("LOCK_DIR not found")
	return ""
}

func (f *factoryBuilder) writeEnv(content string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, "factory.env"), []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *factoryBuilder) writePanes(content string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, "state", "panes.tsv"), []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *factoryBuilder) appendEvent(at, actor, typ string, item *string, data map[string]any, text string) int64 {
	f.t.Helper()
	f.seq++
	raw, err := json.Marshal(data)
	if err != nil {
		f.t.Fatal(err)
	}
	ev := board.Event{
		Seq:   f.seq,
		At:    at,
		Actor: actor,
		Type:  typ,
		Item:  item,
		Data:  raw,
		Text:  text,
	}
	b, err := json.Marshal(ev)
	if err != nil {
		f.t.Fatal(err)
	}
	f.events = append(f.events, string(b))
	f.flushLog()
	return f.seq
}

func (f *factoryBuilder) appendRawLine(line string) {
	f.t.Helper()
	f.seq++
	f.events = append(f.events, line)
	f.flushLog()
}

func (f *factoryBuilder) flushLog() {
	f.t.Helper()
	content := strings.Join(f.events, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(f.dir, "board", "events.jsonl"), []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *factoryBuilder) openLog(at, roundName string) {
	f.appendEvent(at, "factory", "log.opened", nil, map[string]any{
		"format":  1,
		"round":   roundName,
		"version": "0.5.0",
	}, "")
}

func (f *factoryBuilder) addItem(at, id, title, kind, feature string, worktrees ...map[string]any) {
	data := map[string]any{
		"title":     title,
		"kind":      kind,
		"source":    "plan",
		"worktrees": worktrees,
	}
	if feature != "" {
		data["feature"] = feature
	}
	f.appendEvent(at, "t-orch", "item.added", strPtr(id), data, "")
}

func (f *factoryBuilder) initGitWorktree(relPath, commitDate string) (wtDir, fullHash string) {
	f.t.Helper()
	wtDir = filepath.Join(f.dir, relPath)
	if err := os.MkdirAll(wtDir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	cfg := filepath.Join(f.t.TempDir(), "gitconfig")
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = t\n\temail = t@example.invalid\n"), 0o644); err != nil {
		f.t.Fatal(err)
	}
	f.t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	f.t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	gitExec(f.t, wtDir, nil, "init", "-q", "-b", "main")
	fullHash = commitIn(f.t, wtDir, "init.txt", "hello\n", commitDate)
	return wtDir, fullHash
}

func gitExec(t *testing.T, dir string, extraEnv []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), extraEnv...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commitIn(t *testing.T, dir, file, content, isoDate string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	var env []string
	if isoDate != "" {
		env = []string{"GIT_AUTHOR_DATE=" + isoDate, "GIT_COMMITTER_DATE=" + isoDate}
	}
	gitExec(t, dir, env, "add", file)
	gitExec(t, dir, env, "commit", "-q", "-m", file)
	return gitExec(t, dir, nil, "rev-parse", "HEAD")
}

func strPtr(s string) *string { return &s }

func testOpts(now time.Time) Options {
	opts := DefaultOptions()
	opts.Now = func() time.Time { return now }
	opts.Zone = time.FixedZone("UTC+1", 3600)
	opts.DiskFree = func(string) (float64, error) { return 85.34, nil }
	return opts
}

func snapshotTree(t *testing.T, root string) map[string][2]int64 {
	t.Helper()
	out := make(map[string][2]int64)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out[rel] = [2]int64{info.Size(), info.ModTime().UnixNano()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestStatus_R1_AC1_FoldFromLog(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	f.addItem("2026-12-09T10:01:00.000Z", "A", "Status", "feature", "factory-status",
		map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-status", "branch": "factory-status", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number":   1,
		"audience": "operator",
		"blocking": true,
		"question": "Ship it?",
	}, "")

	// Write a conflicting board/STATUS.md and item board to prove they are ignored.
	conflict := "# Status — wrong\n\n## Items\n\n| # | Item | Feature | Phase | Holder | Waiting for |\n| --- | --- | --- | --- | --- | --- |\n| 1 | Z | bogus | ready | nobody | — |\n\n## Waiting on the operator\n\n### Blocking\n\n- **99** (2026-12-09 11:00, Z) — for operator: Fake question?\n"
	if err := os.WriteFile(filepath.Join(f.dir, "board", "STATUS.md"), []byte(conflict), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "board", "A-factory-status.md"), []byte("DONE A review @ walden-factory=deadbeef: 0 blocker, 0 major, 0 minor\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(res.Data.Items) != 1 || res.Data.Items[0].Item != "A" || res.Data.Items[0].Worktree != "factory-status" {
		t.Fatalf("Items = %+v", res.Data.Items)
	}
	if len(res.Data.Waiting.Blocking) != 1 || *res.Data.Waiting.Blocking[0].Number != "1" {
		t.Fatalf("Blocking = %+v", res.Data.Waiting.Blocking)
	}

	// Removing board/STATUS.md altogether produces the exact same data.
	if err := os.Remove(filepath.Join(f.dir, "board", "STATUS.md")); err != nil {
		t.Fatal(err)
	}
	res2, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC)))
	if err != nil {
		t.Fatalf("Read without STATUS.md: %v", err)
	}
	if !reflect.DeepEqual(res.Data, res2.Data) {
		t.Fatalf("data differs when STATUS.md is removed:\n%+v\nvs\n%+v", res.Data, res2.Data)
	}
}

func TestStatus_R1_AC2_MissingOrEmptyLog(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	for _, kind := range []string{"missing", "empty"} {
		if kind == "empty" {
			if err := os.WriteFile(filepath.Join(f.dir, "board", "events.jsonl"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
		if err != nil {
			t.Fatalf("%s: Read: %v", kind, err)
		}
		if len(res.Data.Items) != 0 || len(res.Data.Waiting.Blocking) != 0 || len(res.Data.Waiting.NonBlocking) != 0 ||
			len(res.Data.Events) != 0 || res.Data.PausedSince != nil || len(res.Data.Attention) != 0 {
			t.Fatalf("%s: unexpected data = %+v", kind, res.Data)
		}
	}
}

func TestStatus_R1_AC3_RoundFallback(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	locks := f.lockDir()
	f.openLog("2026-12-09T10:00:00.000Z", "from-log")
	f.writeEnv("LOCK_DIR=\"" + locks + "\"\nROUND=\"first\"\nROUND=\"second\"\n")

	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil || res.Data.Round != "second" {
		t.Fatalf("duplicate ROUND: got %q, %v; want second", res.Data.Round, err)
	}

	f.writeEnv("LOCK_DIR=\"" + locks + "\"\n")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil || res.Data.Round != "from-log" {
		t.Fatalf("fallback to log.opened: got %q, %v; want from-log", res.Data.Round, err)
	}

	if err := os.Remove(filepath.Join(f.dir, "board", "events.jsonl")); err != nil {
		t.Fatal(err)
	}
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil || res.Data.Round != filepath.Base(f.dir) {
		t.Fatalf("fallback to basename: got %q, %v; want %q", res.Data.Round, err, filepath.Base(f.dir))
	}
}

func TestStatus_R1_AC4_MissingTeam(t *testing.T) {
	dir := t.TempDir()
	_, err := Read(context.Background(), dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err == nil || !strings.Contains(err.Error(), dir) || !strings.Contains(err.Error(), "team.tsv") {
		t.Fatalf("Read(%s) = %v, want error naming folder and team.tsv", dir, err)
	}
}

func TestStatus_R1_AC5_CorruptAndCutLog(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	f.appendRawLine("{bad json line")
	f.addItem("2026-12-09T10:01:00.000Z", "A", "Status", "feature", "factory-status",
		map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-status", "branch": "factory-status", "base": "origin/main"})
	// Append trailing cut bytes without newline.
	logPath := filepath.Join(f.dir, "board", "events.jsonl")
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, append(raw, []byte(`{"seq":4,"cut`)...), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 5, 0, 0, time.UTC)))
	if err != nil {
		t.Fatalf("Read on corrupt/cut log should succeed, got: %v", err)
	}
	if len(res.Data.Items) != 1 || res.Data.Items[0].Item != "A" {
		t.Fatalf("valid item A not folded: %+v", res.Data.Items)
	}
	joined := strings.Join(res.Data.Attention, "\n")
	if !strings.Contains(joined, "line 2") || !strings.Contains(joined, "factory log verify") || !strings.Contains(joined, "cut byte") {
		t.Fatalf("Attention missing corrupt/cut report:\n%s", joined)
	}
}

func TestStatus_R1_AC6_UnreadableLog(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	if err := os.Mkdir(filepath.Join(f.dir, "board", "events.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err == nil || !strings.Contains(err.Error(), "board/events.jsonl") {
		t.Fatalf("Read when events.jsonl is dir = %v, want error naming board/events.jsonl", err)
	}
}

func TestStatus_R1_AC8_ReadOnlyNoLock(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	lockPath := filepath.Join(f.dir, "state", "events.lock")
	lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lf.Close()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)

	before := snapshotTree(t, f.dir)
	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	opts.WithTelemetry = true
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	var buf bytes.Buffer
	if err := FormatText(&buf, res); err != nil {
		t.Fatal(err)
	}
	if err := FormatJSON(&buf, res.Data); err != nil {
		t.Fatal(err)
	}
	after := snapshotTree(t, f.dir)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("factory tree changed:\nbefore=%v\nafter=%v", before, after)
	}
}

func TestStatus_R2_AC1_HerdrAgents(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\nt-impl\timplementer\tpi\nt-spec\tspec\tpi\n")
	f.writePanes("t-orch\tw1:p1\nt-impl\tw1:p3\nt-spec\tw1:p4\n")
	fake := &herdrtest.Fake{
		List: []herdr.Agent{
			{Name: "t-orch", PaneID: "w1:p1", Status: "working"},
			{Name: "t-impl", PaneID: "w1:p3", Status: "idle"},
			{Name: "t-spec", PaneID: "w1:p4", Status: ""},
		},
	}
	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	opts.HerdrEnv = true
	opts.Herdr = fake

	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !res.Data.Herdr {
		t.Fatal("Herdr = false, want true")
	}
	want := []Agent{
		{Name: "t-orch", Role: "orchestrator", Status: "working"},
		{Name: "t-impl", Role: "implementer", Status: "idle"},
		{Name: "t-spec", Role: "spec", Status: "unknown"},
	}
	if !reflect.DeepEqual(res.Data.Agents, want) {
		t.Fatalf("Agents = %+v, want %+v", res.Data.Agents, want)
	}
}

func TestStatus_R2_AC2_TakenByPane(t *testing.T) {
	f := newFactory(t, "t-rev\treviewer\tpi\nt-unrec\tspec\tpi\n")
	f.writePanes("t-rev\tw1:p4\n")
	fake := &herdrtest.Fake{
		List: []herdr.Agent{
			{Name: "t-rev", PaneID: "w9:p9", Status: "working"},
			{Name: "t-unrec", PaneID: "w8:p8", Status: "idle"},
		},
	}
	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	opts.HerdrEnv = true
	opts.Herdr = fake

	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if res.Data.Agents[0].Status != "not running" || res.Data.Agents[0].TakenByPane != "w9:p9" {
		t.Fatalf("t-rev = %+v", res.Data.Agents[0])
	}
	if res.Data.Agents[1].Status != "not running" || res.Data.Agents[1].TakenByPane != "w8:p8" {
		t.Fatalf("t-unrec = %+v", res.Data.Agents[1])
	}
	var text bytes.Buffer
	if err := FormatText(&text, res); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "w9:p9") {
		t.Errorf("text missing taken pane note:\n%s", text.String())
	}
	joined := strings.Join(res.Data.Attention, "\n")
	if !strings.Contains(joined, "t-rev: another agent of this Herdr session has this name") {
		t.Errorf("Attention missing taken-by-pane warning:\n%s", joined)
	}
}

func TestStatus_R2_AC3_AgentNotRunning(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\n")
	f.writePanes("t-orch\tw1:p1\n")
	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	opts.HerdrEnv = true
	opts.Herdr = &herdrtest.Fake{List: nil}

	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	var buf bytes.Buffer
	if err := FormatJSON(&buf, res.Data); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(buf.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	agents := raw["agents"].([]any)
	ag := agents[0].(map[string]any)
	if ag["status"] != "not running" {
		t.Fatalf("status = %v, want not running", ag["status"])
	}
	if _, hasTaken := ag["taken_by_pane"]; hasTaken {
		t.Fatalf("taken_by_pane should be omitted when absent from Herdr: %v", ag)
	}
}

func TestStatus_R2_AC4_HerdrUnreachable(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\n")

	t.Run("HERDR_ENV unset makes zero calls", func(t *testing.T) {
		fake := &herdrtest.Fake{}
		opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
		opts.HerdrEnv = false
		opts.Herdr = fake
		res, err := Read(context.Background(), f.dir, opts)
		if err != nil {
			t.Fatal(err)
		}
		if res.Data.Herdr || res.Data.Agents[0].Status != "?" {
			t.Fatalf("got herdr=%v status=%q", res.Data.Herdr, res.Data.Agents[0].Status)
		}
		if len(fake.Calls()) != 0 {
			t.Fatalf("expected 0 Herdr calls, got %v", fake.Calls())
		}
		var text bytes.Buffer
		_ = FormatText(&text, res)
		if !strings.Contains(text.String(), "Herdr is not reachable") {
			t.Errorf("text missing unreachable note:\n%s", text.String())
		}
	})

	t.Run("failing fake", func(t *testing.T) {
		opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
		opts.HerdrEnv = true
		opts.Herdr = &herdrtest.Fake{Err: errors.New("boom")}
		res, err := Read(context.Background(), f.dir, opts)
		if err != nil {
			t.Fatal(err)
		}
		if res.Data.Herdr || res.Data.Agents[0].Status != "?" {
			t.Fatalf("got herdr=%v status=%q", res.Data.Herdr, res.Data.Agents[0].Status)
		}
	})

	t.Run("hanging fake times out at 10s on injected clock", func(t *testing.T) {
		clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
		opts := testOpts(clk.Now())
		opts.Now = clk.Now
		opts.After = clk.After
		opts.HerdrEnv = true
		opts.Herdr = &herdrtest.Fake{Silent: true}

		done := make(chan *Result, 1)
		errCh := make(chan error, 1)
		go func() {
			r, err := Read(context.Background(), f.dir, opts)
			if err != nil {
				errCh <- err
				return
			}
			done <- r
		}()
		clk.BlockUntil(1)
		clk.Advance(10 * time.Second) // clock-bound
		select {
		case err := <-errCh:
			t.Fatal(err)
		case res := <-done:
			if res.Data.Herdr || res.Data.Agents[0].Status != "?" {
				t.Fatalf("got herdr=%v status=%q", res.Data.Herdr, res.Data.Agents[0].Status)
			}
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("Read did not return after advancing clock by 10s")
		}
	})
}

func TestStatus_R2_AC5_AgentBlocked(t *testing.T) {
	f := newFactory(t, "t-spec\tspec\tpi\n")
	f.writePanes("t-spec\tw1:p2\n")
	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	opts.HerdrEnv = true
	opts.Herdr = &herdrtest.Fake{
		List: []herdr.Agent{{Name: "t-spec", PaneID: "w1:p2", Status: "blocked"}},
	}
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	wantAtt := "t-spec is blocked on a question in its pane: read it and bring it to the operator"
	if !containsStr(res.Data.Attention, wantAtt) {
		t.Fatalf("Attention = %v, want %q", res.Data.Attention, wantAtt)
	}
	var text bytes.Buffer
	_ = FormatText(&text, res)
	if !strings.Contains(text.String(), "a question or an approval waits in its pane") {
		t.Errorf("text missing blocked note:\n%s", text.String())
	}
}

func TestStatus_R3_AC1_JSONFormat1Keys(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := FormatJSON(&buf, res.Data); err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(buf.Bytes(), &obj); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	wantKeys := []string{
		"agents", "at", "attention", "disk_free_gb", "events", "factory",
		"format", "herdr", "items", "paused_since", "resources", "round", "waiting",
	}
	if !reflect.DeepEqual(keys, wantKeys) {
		t.Fatalf("JSON keys = %v, want %v", keys, wantKeys)
	}
	if obj["format"] != float64(1) {
		t.Fatalf("format = %v, want 1", obj["format"])
	}
}

func TestStatus_R3_AC2_JSONItems(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	// Item A: feature in round 0 (round0 on design held by wf-reviewer, with open question 1).
	f.addItem("2026-12-09T10:01:00.000Z", "A", "Status", "feature", "factory-status",
		map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-status", "branch": "factory-status", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "item.assigned", strPtr("A"), map[string]any{
		"to": "wf-reviewer", "step": "round0", "on": "design",
	}, "")
	f.appendEvent("2026-12-09T10:03:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "Proceed?",
	}, "")

	// Item B: revision whose Walden feature differs from worktree name, in integrated.
	f.addItem("2026-12-09T10:04:00.000Z", "B", "Revise", "revision", "event-log",
		map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/one-marker", "branch": "one-marker", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:05:00.000Z", "t-orch", "merge.requested", strPtr("B"), map[string]any{
		"repo": "walden-factory", "branch": "one-marker",
		"commit": "1111111111111111111111111111111111111111", "against": "2222222222222222222222222222222222222222",
	}, "")
	f.appendEvent("2026-12-09T10:06:00.000Z", "assistant", "merge.done", strPtr("B"), map[string]any{
		"repo": "walden-factory", "commit": "3333333333333333333333333333333333333333",
		"tree": "4444444444444444444444444444444444444444", "as_predicted": true,
	}, "")

	// Item C: dropped.
	f.addItem("2026-12-09T10:07:00.000Z", "C", "Drop me", "maintenance", "",
		map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/drop-c", "branch": "drop-c", "base": "origin/main"})
	decSeq := f.appendEvent("2026-12-09T10:08:00.000Z", "assistant", "decision", strPtr("C"), map[string]any{
		"decision": "drop C", "by": "operator",
	}, "")
	rawDrop, _ := json.Marshal(map[string]any{})
	f.seq++
	dropEv := board.Event{
		Seq: f.seq, At: "2026-12-09T10:09:00.000Z", Actor: "t-orch", Type: "item.dropped",
		Item: strPtr("C"), Ref: &decSeq, Data: rawDrop,
	}
	b, _ := json.Marshal(dropEv)
	f.events = append(f.events, string(b))
	f.flushLog()

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	want := []Item{
		{
			Item: "A", Feature: "factory-status", Worktree: "factory-status",
			Phase: "round 0 (round0 on design)", Step: "round 0",
			Open: true, Over: false, Holder: "wf-reviewer", WaitingFor: "question 1",
		},
		{
			Item: "B", Feature: "one-marker (Walden: event-log)", Worktree: "one-marker",
			Phase: "integrated", Step: "integrated",
			Open: false, Over: false, Holder: "", WaitingFor: "",
		},
		{
			Item: "C", Feature: "drop-c", Worktree: "drop-c",
			Phase: "dropped", Step: "dropped",
			Open: false, Over: true, Holder: "", WaitingFor: "",
		},
	}
	if !reflect.DeepEqual(res.Data.Items, want) {
		t.Fatalf("Items =\n%+v\nwant:\n%+v", res.Data.Items, want)
	}
}

func TestStatus_R3_AC3_JSONWaiting(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	f.addItem("2026-12-09T10:01:00.000Z", "A", "Status", "feature", "factory-status",
		map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-status", "branch": "factory-status", "base": "origin/main"})
	// Question 1: non-blocking, no item, with default.
	f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "question.asked", nil, map[string]any{
		"number": 1, "audience": "assistant", "blocking": false,
		"question": "Keep <old> & default?", "default": "yes",
	}, "")
	// Question 2: blocking, item A, all fields.
	f.appendEvent("2026-12-09T10:03:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 2, "audience": "operator", "blocking": true,
		"question": "Merge A?", "options": []string{"merge", "wait"},
		"recommended": "merge", "reason": "green", "risk": "low", "waiting": "B, C",
	}, "")
	// Question 3: blocking, answered -> must not appear.
	f.appendEvent("2026-12-09T10:04:00.000Z", "t-orch", "question.asked", nil, map[string]any{
		"number": 3, "audience": "operator", "blocking": true, "question": "Answered?",
	}, "")
	f.appendEvent("2026-12-09T10:05:00.000Z", "assistant", "question.answered", nil, map[string]any{
		"number": 3, "answer": "yes", "by": "operator",
	}, "")
	// Question 4: blocking -> appears before question 2 (highest number first).
	f.appendEvent("2026-12-09T10:06:00.000Z", "t-orch", "question.asked", nil, map[string]any{
		"number": 4, "audience": "assistant", "blocking": true, "question": "Second blocking?",
	}, "")

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Waiting.Blocking) != 2 || *res.Data.Waiting.Blocking[0].Number != "4" || *res.Data.Waiting.Blocking[1].Number != "2" {
		t.Fatalf("Blocking = %+v", res.Data.Waiting.Blocking)
	}
	q2 := res.Data.Waiting.Blocking[1]
	if *q2.Asked != "2026-12-09 11:03" || *q2.Item != "A" || *q2.Audience != "operator" {
		t.Fatalf("q2 = %+v", q2)
	}
	wantQ2 := "for operator: Merge A? Options: merge; wait. Recommended: merge, because green. Risk: low. Waiting behind it: B, C."
	if q2.Text != wantQ2 {
		t.Fatalf("q2.Text = %q, want %q", q2.Text, wantQ2)
	}

	if len(res.Data.Waiting.NonBlocking) != 1 {
		t.Fatalf("NonBlocking = %+v", res.Data.Waiting.NonBlocking)
	}
	q1 := res.Data.Waiting.NonBlocking[0]
	if *q1.Number != "1" || q1.Item != nil || *q1.Audience != "assistant" {
		t.Fatalf("q1 = %+v", q1)
	}
	if q1.Text != "for assistant: Keep <old> & default? Decided by default: yes." {
		t.Fatalf("q1.Text = %q", q1.Text)
	}
	// Verify JSON does not HTML-escape < or &.
	var buf bytes.Buffer
	if err := FormatJSON(&buf, res.Data); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Keep <old> & default?") {
		t.Errorf("JSON escaped HTML characters:\n%s", buf.String())
	}
}

func TestStatus_R3_AC4_PausedSinceHeld(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	f.appendEvent("2026-12-09T11:25:00.000Z", "assistant", "round.hold", nil, map[string]any{}, "quota")

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if res.Data.PausedSince == nil || *res.Data.PausedSince != "2026-12-09 12:25" {
		t.Fatalf("PausedSince = %v, want 2026-12-09 12:25", res.Data.PausedSince)
	}
}

func TestStatus_R3_AC5_JSONLastEvents(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6") // 1
	f.addItem("2026-12-09T10:01:00.000Z", "A", "Item <A> & Co", "feature", "factory-status",
		map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-status", "branch": "factory-status", "base": "origin/main"}) // 2
	f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "signal", nil, map[string]any{"fact": "ignored", "source": "s"}, "")
	f.appendEvent("2026-12-09T10:03:00.000Z", "t-orch", "note", strPtr("A"), map[string]any{"section": "log"}, "item note ignored")
	f.appendEvent("2026-12-09T10:04:00.000Z", "t-orch", "note", nil, map[string]any{"section": "log"}, "round note kept")                    // 3
	f.appendEvent("2026-12-09T10:05:00.000Z", "assistant", "decision", nil, map[string]any{"decision": "d1", "by": "operator"}, "")          // 4
	f.appendEvent("2026-12-09T10:06:00.000Z", "assistant", "round.hold", nil, map[string]any{}, "")                                          // 5
	f.appendEvent("2026-12-09T10:07:00.000Z", "assistant", "round.resume", nil, map[string]any{}, "")                                        // 6
	f.appendEvent("2026-12-09T10:08:00.000Z", "assistant", "decision", strPtr("A"), map[string]any{"decision": "d2", "by": "assistant"}, "") // 7

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Events) != 5 {
		t.Fatalf("len(Events) = %d, want 5: %+v", len(res.Data.Events), res.Data.Events)
	}
	wantTexts := []string{
		"t-orch: note",
		"assistant: decision, by operator",
		"assistant: factory paused",
		"assistant: factory resumed",
		"assistant: decision on A",
	}
	for i, w := range wantTexts {
		if res.Data.Events[i].Text != w {
			t.Errorf("Events[%d].Text = %q, want %q", i, res.Data.Events[i].Text, w)
		}
		if res.Data.Events[i].At == nil || !strings.HasPrefix(*res.Data.Events[i].At, "2026-12-09 11:0") {
			t.Errorf("Events[%d].At = %v", i, res.Data.Events[i].At)
		}
	}
}

func TestStatus_R3_AC6_EmptyArraysNotNull(t *testing.T) {
	f := newFactory(t, "")
	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := FormatJSON(&buf, res.Data); err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(buf.Bytes(), &obj); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"agents", "items", "resources", "events", "attention"} {
		arr, ok := obj[k].([]any)
		if !ok || len(arr) != 0 {
			t.Errorf("%s = %#v, want empty JSON array []", k, obj[k])
		}
	}
	waiting := obj["waiting"].(map[string]any)
	for _, k := range []string{"blocking", "non_blocking"} {
		arr, ok := waiting[k].([]any)
		if !ok || len(arr) != 0 {
			t.Errorf("waiting.%s = %#v, want empty JSON array []", k, waiting[k])
		}
	}
}

func TestStatus_R3_AC7_AtAndDiskFreeGB(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	clk := clocktest.New(time.Date(2026, 12, 9, 14, 7, 33, 0, time.UTC))
	opts := DefaultOptions()
	opts.Now = clk.Now
	opts.Zone = time.FixedZone("UTC-5", -5*3600)
	opts.DiskFree = func(string) (float64, error) { return 42.678, nil }

	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Data.At != "2026-12-09 09:07" {
		t.Errorf("At = %q, want 2026-12-09 09:07", res.Data.At)
	}
	if res.Data.DiskFreeGB != 42.7 {
		t.Errorf("DiskFreeGB = %v, want 42.7", res.Data.DiskFreeGB)
	}

	// Also verify real statfs returns a positive number rounded to <= 1 decimal place.
	opts.DiskFree = nil
	resReal, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Read with real statfs: %v", err)
	}
	if resReal.Data.DiskFreeGB <= 0 {
		t.Errorf("real DiskFreeGB = %v, want > 0", resReal.Data.DiskFreeGB)
	}
}

func TestStatus_R3_AC8_PausedSinceNull(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	opts := testOpts(time.Date(2026, 12, 9, 10, 30, 0, 0, time.UTC))

	// Before round.hold.
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil || res.Data.PausedSince != nil {
		t.Fatalf("before hold: %v, %v", res.Data.PausedSince, err)
	}

	// Hold then resume.
	f.appendEvent("2026-12-09T10:05:00.000Z", "assistant", "round.hold", nil, map[string]any{}, "")
	f.appendEvent("2026-12-09T10:10:00.000Z", "assistant", "round.resume", nil, map[string]any{}, "")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil || res.Data.PausedSince != nil {
		t.Fatalf("after resume: %v, %v", res.Data.PausedSince, err)
	}

	// Closed.
	f.appendEvent("2026-12-09T10:15:00.000Z", "assistant", "round.closed", nil, map[string]any{}, "")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil || res.Data.PausedSince != nil {
		t.Fatalf("after closed: %v, %v", res.Data.PausedSince, err)
	}
}

func TestStatus_R4_AC7_JSONNoTelemetryKey(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")
	resOn, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	var bufOn bytes.Buffer
	_ = FormatJSON(&bufOn, resOn.Data)

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	resOff, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	var bufOff bytes.Buffer
	_ = FormatJSON(&bufOff, resOff.Data)

	if bufOn.String() != bufOff.String() {
		t.Fatalf("JSON changed when telemetry enabled:\non:\n%s\noff:\n%s", bufOn.String(), bufOff.String())
	}
	if strings.Contains(bufOn.String(), "telemetry") {
		t.Fatalf("JSON must not contain telemetry key:\n%s", bufOn.String())
	}
}

func TestStatus_R5_AC1_LockDirPrecedence(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("XDG_STATE_HOME", filepath.Join(fakeHome, "xdg"))

	mkLock := func(dir, name string) {
		if err := os.MkdirAll(filepath.Join(dir, name+".lock"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".lock", "owner"), []byte("111 2026-12-09T10:00:00Z other\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. LOCK_DIR with ~/...
	tildeDir := filepath.Join(fakeHome, "custom-locks")
	mkLock(tildeDir, "from-tilde")
	f.writeEnv("LOCK_DIR=\"~/custom-locks\"\n")
	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 1, 0, 0, time.UTC)))
	if err != nil || len(res.Data.Resources) != 1 || res.Data.Resources[0].Name != "from-tilde" {
		t.Fatalf("LOCK_DIR ~: resources=%+v err=%v", res.Data.Resources, err)
	}

	// 2. XDG_STATE_HOME fallback.
	xdgDir := filepath.Join(fakeHome, "xdg", "agentic-factory", "locks")
	mkLock(xdgDir, "from-xdg")
	f.writeEnv("")
	res, err = Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 1, 0, 0, time.UTC)))
	if err != nil || len(res.Data.Resources) != 1 || res.Data.Resources[0].Name != "from-xdg" {
		t.Fatalf("XDG_STATE_HOME: resources=%+v err=%v", res.Data.Resources, err)
	}

	// 3. HOME/.local/state fallback.
	t.Setenv("XDG_STATE_HOME", "")
	homeDir := filepath.Join(fakeHome, ".local", "state", "agentic-factory", "locks")
	mkLock(homeDir, "from-home")
	res, err = Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 1, 0, 0, time.UTC)))
	if err != nil || len(res.Data.Resources) != 1 || res.Data.Resources[0].Name != "from-home" {
		t.Fatalf("HOME fallback: resources=%+v err=%v", res.Data.Resources, err)
	}
}

func TestStatus_R5_AC2_HeldLocks(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	locks := f.lockDir()
	for _, name := range []string{"e2e", "db", "unsigned"} {
		if err := os.MkdirAll(filepath.Join(locks, name+".lock"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(locks, "e2e.lock", "owner"), []byte("100 2026-12-09T10:00:00Z "+f.dir+"/wt/app\n"), 0o644)
	_ = os.WriteFile(filepath.Join(locks, "db.lock", "owner"), []byte("200 2026-12-09T10:00:00Z /other/factory\n"), 0o644)

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 2, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	want := []Resource{
		{Name: "db", State: "held", By: "another factory", Owner: "200 2026-12-09T10:00:00Z /other/factory"},
		{Name: "e2e", State: "held", By: "this factory", Owner: "100 2026-12-09T10:00:00Z " + f.dir + "/wt/app"},
		{Name: "unsigned", State: "held", By: "another factory", Owner: "(unsigned)"},
	}
	if !reflect.DeepEqual(res.Data.Resources, want) {
		t.Fatalf("Resources =\n%+v\nwant:\n%+v", res.Data.Resources, want)
	}
}

func TestStatus_R5_AC3_DirtyLocks(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	locks := f.lockDir()
	_ = os.MkdirAll(filepath.Join(locks, "stack.lock"), 0o755)
	_ = os.WriteFile(filepath.Join(locks, "stack.lock", "owner"), []byte("100 2026-12-09T10:00:00Z "+f.dir+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(locks, "stack.dirty"), []byte("post hook interrupted\nextra line\n"), 0o644)

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 2, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Resources) != 1 || res.Data.Resources[0].State != "dirty" || res.Data.Resources[0].Mark == nil || *res.Data.Resources[0].Mark != "post hook interrupted" {
		t.Fatalf("Resources = %+v", res.Data.Resources)
	}
	joined := strings.Join(res.Data.Attention, "\n")
	if !strings.Contains(joined, "stack was left dirty") || !strings.Contains(joined, "--recover") || !strings.Contains(joined, "--clear") {
		t.Fatalf("Attention = %q", joined)
	}
}

func TestStatus_R5_AC4_MovedUnderLock(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	wtDir, first := f.initGitWorktree("wt/app/feat", "2026-12-09T09:00:00Z")
	second := commitIn(t, wtDir, "b.txt", "changed\n", "2026-12-09T09:05:00Z")
	locks := f.lockDir()
	lockPath := filepath.Join(locks, "suite.lock")
	_ = os.MkdirAll(lockPath, 0o755)

	writeLock := func(root, commit string, pid int) {
		_ = os.WriteFile(filepath.Join(lockPath, "root"), []byte(root+"\n"), 0o644)
		_ = os.WriteFile(filepath.Join(lockPath, "head"), []byte(wtDir+"\n"+commit+"\n"), 0o644)
		_ = os.WriteFile(filepath.Join(lockPath, "owner"), []byte(strconvItoa(pid)+" 2026-12-09T10:00:00Z "+root+"\n"), 0o644)
	}

	opts := testOpts(time.Date(2026, 12, 9, 10, 1, 0, 0, time.UTC))

	// Live PID + this factory + moved HEAD -> Attention line.
	writeLock(f.dir, first, os.Getpid())
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(res.Data.Attention, "\n")
	wantSub := "wt/app/feat moved from " + first[:7] + " to " + second[:7] + " while a command holds suite"
	if !strings.Contains(joined, wantSub) {
		t.Fatalf("Attention = %q, want substring %q", joined, wantSub)
	}

	// Matching HEAD -> no Attention.
	writeLock(f.dir, second, os.Getpid())
	res, _ = Read(context.Background(), f.dir, opts)
	if len(res.Data.Attention) != 0 {
		t.Fatalf("matching HEAD raised Attention: %v", res.Data.Attention)
	}

	// Other factory root -> no Attention.
	writeLock(t.TempDir(), first, os.Getpid())
	res, _ = Read(context.Background(), f.dir, opts)
	if len(res.Data.Attention) != 0 {
		t.Fatalf("other factory raised Attention: %v", res.Data.Attention)
	}

	// Dead PID -> no Attention.
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	writeLock(f.dir, first, cmd.Process.Pid)
	res, _ = Read(context.Background(), f.dir, opts)
	if len(res.Data.Attention) != 0 {
		t.Fatalf("dead PID raised Attention: %v", res.Data.Attention)
	}
}

func TestStatus_R5_AC5_StaleLock(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	locks := f.lockDir()
	for _, item := range []struct {
		name, owner string
	}{
		{"oldz", "101 2026-12-09T10:00:00Z other"},
		{"oldnoz", "102 2026-12-09T10:00:00 other"},
		{"fresh", "103 2026-12-09T10:15:00Z other"},
		{"unsigned", ""},
	} {
		_ = os.MkdirAll(filepath.Join(locks, item.name+".lock"), 0o755)
		if item.owner != "" {
			_ = os.WriteFile(filepath.Join(locks, item.name+".lock", "owner"), []byte(item.owner+"\n"), 0o644)
		}
	}

	now := time.Date(2026, 12, 9, 10, 20, 0, 0, time.UTC)
	opts := testOpts(now)
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	want1 := "oldz has been held for 20 minutes (pid 101): check whether the command is hung"
	want2 := "oldnoz has been held for 20 minutes (pid 102): check whether the command is hung"
	if !containsStr(res.Data.Attention, want1) || !containsStr(res.Data.Attention, want2) || len(res.Data.Attention) != 2 {
		t.Fatalf("Attention = %v, want %q and %q", res.Data.Attention, want1, want2)
	}

	// LockStaleMin = 0 disables stale-lock check.
	opts.LockStaleMin = 0
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 0 {
		t.Fatalf("LockStaleMin=0 raised Attention: %v", res.Data.Attention)
	}
}

func TestStatus_R5_AC6_LowDisk(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	opts.DiskFree = func(string) (float64, error) { return 12.4, nil }

	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	want := "only 12 GB free on disk: builds fail when it fills up"
	if !containsStr(res.Data.Attention, want) {
		t.Fatalf("Attention = %v, want %q", res.Data.Attention, want)
	}

	// LowDiskGB = 0 disables the low-disk warning.
	opts.LowDiskGB = 0
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 0 {
		t.Fatalf("LowDiskGB=0 raised Attention: %v", res.Data.Attention)
	}
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func strconvItoa(n int) string {
	return json.Number(bytes.TrimSpace([]byte(fmtInt(n)))).String()
}

func fmtInt(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [32]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
