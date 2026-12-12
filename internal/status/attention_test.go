package status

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

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func TestStatus_R4_AC1_TextParityWithJSON(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\nt-rev\treviewer\tpi\nt-spec\tspec\tpi\n")
	f.writePanes("t-orch\tw1:p1\nt-rev\tw1:p2\nt-spec\tw1:p3\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	f.addItem("2026-12-09T10:01:00.000Z", "A", "Status", "feature", "factory-status",
		map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-status", "branch": "factory-status", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "Approve?",
	}, "")
	f.appendEvent("2026-12-09T10:03:00.000Z", "t-orch", "question.asked", nil, map[string]any{
		"number": 2, "audience": "operator", "blocking": false, "question": "Default?", "default": "ok",
	}, "")

	fake := &herdrtest.Fake{
		List: []herdr.Agent{
			{Name: "t-orch", PaneID: "w1:p1", Status: "idle"},
			{Name: "t-rev", PaneID: "w1:p2", Status: "blocked"},
			{Name: "t-spec", PaneID: "w9:p9", Status: "working"},
		},
	}
	opts := testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC))
	opts.HerdrEnv = true
	opts.Herdr = fake

	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := FormatText(&buf, res); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	for _, want := range []string{
		"== Agents (2026-12-09 11:10)",
		"t-orch", "(free)",
		"t-rev", "<- a question or an approval waits in its pane",
		"t-spec", "<- the name is used by another agent, in pane w9:p9",
		"== Items (1, 1 open)",
		"factory-status",
		"== Waiting on the operator: 1 blocking, 1 non-blocking",
		"1 (2026-12-09 11:02, A) — for operator: Approve?",
		"== Exclusive resources (shared by every factory on this machine)",
		"  none in use",
		"== Last events",
		"== Attention",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}

	// Verify every "  ! " Attention line matches res.Data.Attention in exact order.
	var textAttention []string
	inAtt := false
	for _, line := range strings.Split(out, "\n") {
		if line == "== Attention" {
			inAtt = true
			continue
		}
		if inAtt && strings.HasPrefix(line, "  ! ") {
			textAttention = append(textAttention, strings.TrimPrefix(line, "  ! "))
		}
	}
	if !reflect.DeepEqual(textAttention, res.Data.Attention) {
		t.Fatalf("Attention mismatch:\ntext: %v\njson: %v", textAttention, res.Data.Attention)
	}
}

func TestStatus_R4_AC2_AudienceFilter(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\n")
	f.writePanes("t-orch\tw1:p1\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	f.addItem("2026-12-09T10:01:00.000Z", "A", "Status", "feature", "factory-status",
		map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-status", "branch": "factory-status", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "Op block?",
	}, "")
	f.appendEvent("2026-12-09T10:03:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 2, "audience": "assistant", "blocking": true, "question": "Asst block?",
	}, "")
	f.appendEvent("2026-12-09T10:04:00.000Z", "t-orch", "question.asked", nil, map[string]any{
		"number": 3, "audience": "operator", "blocking": false, "question": "Op nonblock?", "default": "ok",
	}, "")

	// Filter to assistant: 1 blocking, 0 non-blocking.
	opts := testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC))
	opts.Audience = "assistant"
	resAsst, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(resAsst.Data.Waiting.Blocking) != 1 || *resAsst.Data.Waiting.Blocking[0].Number != "2" || len(resAsst.Data.Waiting.NonBlocking) != 0 {
		t.Fatalf("--for assistant waiting = %+v", resAsst.Data.Waiting)
	}
	var txt bytes.Buffer
	_ = FormatText(&txt, resAsst)
	if !strings.Contains(txt.String(), "== Waiting on the operator: 1 blocking, 0 non-blocking") {
		t.Errorf("assistant text heading wrong:\n%s", txt.String())
	}

	// Filter to operator: 1 blocking, 1 non-blocking.
	opts.Audience = "operator"
	resOp, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(resOp.Data.Waiting.Blocking) != 1 || *resOp.Data.Waiting.Blocking[0].Number != "1" || len(resOp.Data.Waiting.NonBlocking) != 1 {
		t.Fatalf("--for operator waiting = %+v", resOp.Data.Waiting)
	}

	// When only an operator question blocks and --for assistant is passed, Attention still sees all blocking questions.
	f2 := newFactory(t, "t-orch\torchestrator\tpi\n")
	f2.writePanes("t-orch\tw1:p1\n")
	f2.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	f2.addItem("2026-12-09T10:01:00.000Z", "A", "Status", "feature", "factory-status",
		map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-status", "branch": "factory-status", "base": "origin/main"})
	f2.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "Op only?",
	}, "")
	opts2 := testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC))
	opts2.Audience = "assistant"
	opts2.HerdrEnv = true
	opts2.Herdr = &herdrtest.Fake{List: []herdr.Agent{{Name: "t-orch", PaneID: "w1:p1", Status: "idle"}}}
	res2, err := Read(context.Background(), f2.dir, opts2)
	if err != nil {
		t.Fatal(err)
	}
	if len(res2.Data.Waiting.Blocking) != 0 {
		t.Fatalf("expected 0 filtered blocking questions, got %+v", res2.Data.Waiting.Blocking)
	}
	wantAtt := "nobody is working and 1 blocking question(s) wait on the operator"
	if !containsStr(res2.Data.Attention, wantAtt) {
		t.Fatalf("Attention = %v, want %q", res2.Data.Attention, wantAtt)
	}
}

func TestStatus_R4_AC4_TelemetryLagLine(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	telDir := filepath.Join(f.dir, "state", "telemetry")
	if err := os.MkdirAll(telDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// 300-byte spool, cursor offset 100, failed last.json, daemon not running.
	if err := os.WriteFile(filepath.Join(telDir, "events.jsonl"), bytes.Repeat([]byte("a"), 300), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(telDir, "cursors.json"), []byte(`{"sources":{"events.jsonl":{"offset":100}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := time.Date(2026, 12, 9, 10, 15, 30, 0, time.UTC)
	if err := os.WriteFile(filepath.Join(telDir, "last.json"), []byte(`{"time":`+strconvItoa(int(ts.Unix()))+`,"ok":false,"detail":"connection refused"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := testOpts(time.Date(2026, 12, 9, 10, 20, 0, 0, time.UTC))
	opts.WithTelemetry = true
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	wantFail := "telemetry: 200 bytes not exported, daemon not running, last export 2026-12-09 11:15:30 failed (connection refused)"
	if res.Telemetry != wantFail {
		t.Fatalf("Telemetry =\n%q\nwant:\n%q", res.Telemetry, wantFail)
	}

	// Lock daemon.lock, write daemon.pid, offset 300, ok=true.
	lockFile, err := os.OpenFile(filepath.Join(telDir, "daemon.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lockFile.Close()
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
	if err := os.WriteFile(filepath.Join(telDir, "daemon.pid"), []byte("4242\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(telDir, "cursors.json"), []byte(`{"sources":{"events.jsonl":{"offset":300}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(telDir, "last.json"), []byte(`{"time":`+strconvItoa(int(ts.Unix()))+`,"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	wantOK := "telemetry: 0 bytes not exported, daemon running (pid 4242), last export 2026-12-09 11:15:30 ok"
	if res.Telemetry != wantOK {
		t.Fatalf("Telemetry =\n%q\nwant:\n%q", res.Telemetry, wantOK)
	}

	// Missing last.json.
	if err := os.Remove(filepath.Join(telDir, "last.json")); err != nil {
		t.Fatal(err)
	}
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Telemetry, "no export has run yet") {
		t.Fatalf("Telemetry = %q, want 'no export has run yet'", res.Telemetry)
	}
}

func TestStatus_R4_AC5_TelemetryDisabled(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	opts.WithTelemetry = true

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil || res.Telemetry != "" {
		t.Fatalf("unset endpoint: telemetry=%q err=%v", res.Telemetry, err)
	}
	var buf bytes.Buffer
	_ = FormatText(&buf, res)
	if strings.Contains(buf.String(), "telemetry:") {
		t.Errorf("unexpected telemetry line:\n%s", buf.String())
	}

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "true")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil || res.Telemetry != "" {
		t.Fatalf("OTEL_SDK_DISABLED=true: telemetry=%q err=%v", res.Telemetry, err)
	}
}

func TestStatus_R4_AC6_TelemetryMalformedReadOnly(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")
	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	opts.WithTelemetry = true

	// Missing state/telemetry/.
	before := snapshotTree(t, f.dir)
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Read missing telemetry dir: %v", err)
	}
	if !strings.HasPrefix(res.Telemetry, "telemetry: 0 bytes not exported, daemon not running, no export has run yet") {
		t.Fatalf("Telemetry = %q", res.Telemetry)
	}
	if after := snapshotTree(t, f.dir); !reflect.DeepEqual(before, after) {
		t.Fatalf("state/telemetry was created/modified")
	}

	// Malformed cursors.json and last.json.
	telDir := filepath.Join(f.dir, "state", "telemetry")
	_ = os.MkdirAll(telDir, 0o755)
	_ = os.WriteFile(filepath.Join(telDir, "cursors.json"), []byte("{not json"), 0o644)
	_ = os.WriteFile(filepath.Join(telDir, "last.json"), []byte("{not json"), 0o644)
	before = snapshotTree(t, f.dir)
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Read malformed telemetry: %v", err)
	}
	if !strings.Contains(res.Telemetry, "0 bytes not exported") || !strings.Contains(res.Telemetry, "last export cannot be read") {
		t.Fatalf("Telemetry = %q", res.Telemetry)
	}
	if after := snapshotTree(t, f.dir); !reflect.DeepEqual(before, after) {
		t.Fatalf("malformed telemetry files modified")
	}
}

func TestStatus_R6_AC1_MovedAfterReview(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	appDir, appHash1 := f.initGitWorktree("wt/app/feat", "2026-12-09T09:00:00Z")
	_, apiHash1 := f.initGitWorktree("wt/api/feat", "2026-12-09T09:00:00Z")

	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	f.addItem("2026-12-09T10:01:00.000Z", "A", "Multi", "feature", "feat",
		map[string]any{"repo": "app", "path": "wt/app/feat", "branch": "feat", "base": "origin/main"},
		map[string]any{"repo": "api", "path": "wt/api/feat", "branch": "feat", "base": "origin/main"},
		map[string]any{"repo": "ghost", "path": "wt/ghost/feat", "branch": "feat", "base": "origin/main"},
	)
	f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "item.assigned", strPtr("A"), map[string]any{
		"to": "t-rev", "step": "review", "on": "code",
	}, "")
	// Review names app and api (matching), plus extra repo whose worktree does not exist.
	f.appendEvent("2026-12-09T10:03:00.000Z", "t-rev", "review.round", strPtr("A"), map[string]any{
		"round": 1, "on": "code",
		"commits":  map[string]string{"app": appHash1, "api": apiHash1, "ghost": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		"findings": []any{}, "counts": map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0},
	}, "")
	// Mark ready via merge.requested.
	f.appendEvent("2026-12-09T10:04:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "app", "branch": "feat", "commit": appHash1, "against": appHash1,
	}, "")

	opts := testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC))
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 0 {
		t.Fatalf("matching verdict raised Attention: %v", res.Data.Attention)
	}

	// Commit in app -> raises mismatch with 7-char hashes.
	appHash2 := commitIn(t, appDir, "change.txt", "v2\n", "2026-12-09T10:05:00Z")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	wantMismatch := "A: app is at " + appHash2[:7] + ", the last review saw " + appHash1[:7] + ": the reviewer has to read the delta"
	if !containsStr(res.Data.Attention, wantMismatch) {
		t.Fatalf("Attention = %v, want %q", res.Data.Attention, wantMismatch)
	}

	// Delta verdict naming only app clears app mismatch, but omits api -> missing commit of api.
	f.appendEvent("2026-12-09T10:06:00.000Z", "t-orch", "item.assigned", strPtr("A"), map[string]any{
		"to": "t-rev", "step": "delta", "on": "code",
	}, "")
	f.appendEvent("2026-12-09T10:07:00.000Z", "t-rev", "review.round", strPtr("A"), map[string]any{
		"round": 1, "delta": true, "on": "code",
		"commits":  map[string]string{"app": appHash2},
		"findings": []any{}, "counts": map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0},
	}, "")
	f.appendEvent("2026-12-09T10:08:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "app", "branch": "feat", "commit": appHash2, "against": appHash1,
	}, "")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	wantMissingAPI := "A: the last review names no commit of api"
	if !containsStr(res.Data.Attention, wantMissingAPI) || containsStr(res.Data.Attention, wantMismatch) {
		t.Fatalf("Attention = %v, want %q", res.Data.Attention, wantMissingAPI)
	}

	// Same check runs in phase integrated.
	f.appendEvent("2026-12-09T10:09:00.000Z", "assistant", "merge.done", strPtr("A"), map[string]any{
		"repo": "app", "commit": appHash2, "tree": "4444444444444444444444444444444444444444", "as_predicted": true,
	}, "")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Data.Items[0].Step != "integrated" || !containsStr(res.Data.Attention, wantMissingAPI) {
		t.Fatalf("integrated check failed: item=%+v att=%v", res.Data.Items[0], res.Data.Attention)
	}
}

func TestStatus_R6_AC2_NoPostReviewMismatch(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	wtDir, h1 := f.initGitWorktree("wt/app/a", "2026-12-09T09:00:00Z")
	wtB, hb1 := f.initGitWorktree("wt/app/b", "2026-12-09T09:00:00Z")
	wtC, hc1 := f.initGitWorktree("wt/app/c", "2026-12-09T09:00:00Z")

	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	// Item A: ready with matching code review, followed by round 0 on another hash -> no mismatch.
	f.addItem("2026-12-09T10:01:00.000Z", "A", "A", "feature", "a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "item.assigned", strPtr("A"), map[string]any{"to": "t-rev", "step": "review", "on": "code"}, "")
	f.appendEvent("2026-12-09T10:03:00.000Z", "t-rev", "review.round", strPtr("A"), map[string]any{
		"round": 1, "on": "code", "commits": map[string]string{"app": h1},
		"findings": []any{}, "counts": map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0},
	}, "")
	f.appendEvent("2026-12-09T10:04:00.000Z", "t-orch", "item.assigned", strPtr("A"), map[string]any{"to": "t-rev", "step": "round0", "on": "tasks"}, "")
	f.appendEvent("2026-12-09T10:05:00.000Z", "t-rev", "review.round", strPtr("A"), map[string]any{
		"round": 0, "on": "tasks", "commits": map[string]string{"app": "0000000000000000000000000000000000000000"},
		"findings": []any{}, "counts": map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0},
	}, "")
	f.appendEvent("2026-12-09T10:06:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "app", "branch": "a", "commit": h1, "against": h1,
	}, "")
	_ = wtDir

	// Item B: ready with only round 0 -> no mismatch even if HEAD moved.
	f.addItem("2026-12-09T10:07:00.000Z", "B", "B", "feature", "b",
		map[string]any{"repo": "app", "path": "wt/app/b", "branch": "b", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:08:00.000Z", "t-orch", "item.assigned", strPtr("B"), map[string]any{"to": "t-rev", "step": "round0", "on": "design"}, "")
	f.appendEvent("2026-12-09T10:09:00.000Z", "t-rev", "review.round", strPtr("B"), map[string]any{
		"round": 0, "on": "design", "commits": map[string]string{"app": hb1},
		"findings": []any{}, "counts": map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0},
	}, "")
	hb2 := commitIn(t, wtB, "b2.txt", "b2\n", "2026-12-09T10:09:30Z")
	f.appendEvent("2026-12-09T10:10:00.000Z", "t-orch", "merge.requested", strPtr("B"), map[string]any{
		"repo": "app", "branch": "b", "commit": hb2, "against": hb1,
	}, "")

	// Item C: in phase review with new commit after review -> no mismatch.
	f.addItem("2026-12-09T10:11:00.000Z", "C", "C", "feature", "c",
		map[string]any{"repo": "app", "path": "wt/app/c", "branch": "c", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:12:00.000Z", "t-orch", "item.assigned", strPtr("C"), map[string]any{"to": "t-rev", "step": "review", "on": "code"}, "")
	f.appendEvent("2026-12-09T10:13:00.000Z", "t-rev", "review.round", strPtr("C"), map[string]any{
		"round": 1, "on": "code", "commits": map[string]string{"app": hc1},
		"findings": []any{}, "counts": map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0},
	}, "")
	commitIn(t, wtC, "c2.txt", "c2\n", "2026-12-09T10:14:00Z")

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 15, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 0 {
		t.Fatalf("unexpected Attention: %v", res.Data.Attention)
	}
}

func TestStatus_R6_AC3_FailingReviewStreak(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")
	f.addItem("2026-12-09T10:01:00.000Z", "A", "A", "feature", "a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"})

	addRound := func(at string, roundNum int, step, on, sev string) {
		f.appendEvent(at, "t-orch", "item.assigned", strPtr("A"), map[string]any{"to": "t-rev", "step": step, "on": on}, "")
		findings := []any{}
		counts := map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0}
		if sev != "" {
			findings = append(findings, map[string]any{
				"id": strconvItoa(roundNum) + ".1", "severity": sev, "owner": "t-impl", "place": "a.go:1", "title": "bug", "detail": "d",
			})
			counts[sev] = 1
		}
		f.appendEvent(at, "t-rev", "review.round", strPtr("A"), map[string]any{
			"round": roundNum, "on": on,
			"commits":  map[string]string{"app": "1111111111111111111111111111111111111111"},
			"findings": findings, "counts": counts,
		}, "")
	}

	opts := testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC))
	// 2 consecutive failing rounds -> no streak warning yet.
	addRound("2026-12-09T10:02:00.000Z", 0, "round0", "design", "major")
	addRound("2026-12-09T10:03:00.000Z", 1, "review", "code", "blocker")
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 0 {
		t.Fatalf("2 failing rounds should not warn: %v", res.Data.Attention)
	}

	// 3rd consecutive failing round -> raises streak warning.
	addRound("2026-12-09T10:04:00.000Z", 2, "review", "code", "major")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	want := "A: the last 3 rounds each found a blocker or a major: check what the fixes assume before another fix"
	if !containsStr(res.Data.Attention, want) {
		t.Fatalf("Attention = %v, want %q", res.Data.Attention, want)
	}

	// Clean round resets streak.
	addRound("2026-12-09T10:05:00.000Z", 3, "review", "code", "")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 0 {
		t.Fatalf("clean round did not reset streak: %v", res.Data.Attention)
	}
}

func TestStatus_R6_AC4_QuietCommit(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	wtA, _ := f.initGitWorktree("wt/app/a", "2026-12-09T10:20:00Z")
	_, _ = f.initGitWorktree("wt/app/q", "2026-12-09T10:20:00Z")
	_, hr := f.initGitWorktree("wt/app/r", "2026-12-09T10:20:00Z")

	f.openLog("2026-12-09T09:50:00.000Z", "wf-r6")
	// Item A in implementation, last event at 10:00; commit at 10:20; clock at 10:40 -> 20 min quiet.
	f.addItem("2026-12-09T09:55:00.000Z", "A", "A", "feature", "a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:00:00.000Z", "t-orch", "item.assigned", strPtr("A"), map[string]any{"to": "t-impl", "step": "implementation"}, "")

	// Item Q still queued -> ignored.
	f.addItem("2026-12-09T10:00:00.000Z", "Q", "Q", "feature", "q",
		map[string]any{"repo": "app", "path": "wt/app/q", "branch": "q", "base": "origin/main"})

	// Item R is ready -> ignored.
	f.addItem("2026-12-09T10:00:00.000Z", "R", "R", "feature", "r",
		map[string]any{"repo": "app", "path": "wt/app/r", "branch": "r", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:00:00.000Z", "t-orch", "merge.requested", strPtr("R"), map[string]any{
		"repo": "app", "branch": "r", "commit": hr, "against": hr,
	}, "")

	// Clock at 10:25 UTC -> only 5 minutes after commit -> no quiet commit.
	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 25, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 0 {
		t.Fatalf("5 min old commit should not warn: %v", res.Data.Attention)
	}

	// Clock at 10:40 UTC -> 20 minutes after commit (11:20 in UTC+1) -> warns only for A.
	res, err = Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 40, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 1 || !strings.Contains(res.Data.Attention[0], "A: app is at ") ||
		!strings.Contains(res.Data.Attention[0], "committed at 11:20") || !strings.Contains(res.Data.Attention[0], "after 20 minutes") {
		t.Fatalf("Attention = %v", res.Data.Attention)
	}
	_ = wtA

	// Appending an event for A after the commit clears the warning.
	f.appendEvent("2026-12-09T10:25:00.000Z", "t-impl", "note", strPtr("A"), map[string]any{"section": "implementation"}, "working")
	res, err = Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 40, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 0 {
		t.Fatalf("event after commit did not clear quiet commit: %v", res.Data.Attention)
	}
}

func TestStatus_R6_AC5_PausedSuppressesQuietAndStall(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\n")
	f.writePanes("t-orch\tw1:p1\n")
	_, _ = f.initGitWorktree("wt/app/a", "2026-12-09T10:10:00Z")

	f.openLog("2026-12-09T09:50:00.000Z", "wf-r6")
	f.addItem("2026-12-09T09:55:00.000Z", "A", "A", "feature", "a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:00:00.000Z", "t-orch", "item.assigned", strPtr("A"), map[string]any{"to": "t-impl", "step": "implementation"}, "")
	f.appendEvent("2026-12-09T10:30:00.000Z", "assistant", "round.hold", nil, map[string]any{}, "night")

	opts := testOpts(time.Date(2026, 12, 9, 10, 45, 0, 0, time.UTC))
	opts.HerdrEnv = true
	opts.Herdr = &herdrtest.Fake{List: []herdr.Agent{{Name: "t-orch", PaneID: "w1:p1", Status: "idle"}}}

	res, err := Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(res.Data.Attention, "\n")
	if !strings.Contains(joined, "the factory is paused since 2026-12-09 11:30") {
		t.Fatalf("missing paused Attention line:\n%s", joined)
	}
	if strings.Contains(joined, "committed at") || strings.Contains(joined, "nobody is working") {
		t.Fatalf("paused should suppress quiet-commit and stalled-factory:\n%s", joined)
	}

	// Resume re-enables both quiet-commit and stalled-factory, removes paused.
	f.appendEvent("2026-12-09T10:35:00.000Z", "assistant", "round.resume", nil, map[string]any{}, "")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	joined = strings.Join(res.Data.Attention, "\n")
	if strings.Contains(joined, "the factory is paused") {
		t.Fatalf("paused line remained after resume:\n%s", joined)
	}
	if !strings.Contains(joined, "committed at") || !strings.Contains(joined, "nobody is working") {
		t.Fatalf("resume did not restore quiet-commit and stalled-factory:\n%s", joined)
	}
}

func TestStatus_R6_AC6_StalledFactory(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\nt-impl\timplementer\tpi\n")
	f.writePanes("t-orch\tw1:p1\nt-impl\tw1:p2\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r6")

	opts := testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC))
	opts.HerdrEnv = true
	opts.Herdr = &herdrtest.Fake{List: []herdr.Agent{{Name: "t-orch", PaneID: "w1:p1", Status: "idle"}}}

	// Zero open items -> no stall warning.
	res, err := Read(context.Background(), f.dir, opts)
	if err != nil || len(res.Data.Attention) != 0 {
		t.Fatalf("0 open items: att=%v err=%v", res.Data.Attention, err)
	}

	// Add 1 open item -> stalled orchestrator warning.
	f.addItem("2026-12-09T10:01:00.000Z", "A", "A", "feature", "a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"})
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	wantStall := "nobody is working, 1 item(s) are open and nothing waits on the operator: the orchestrator may have stopped, prompt it"
	if !containsStr(res.Data.Attention, wantStall) {
		t.Fatalf("Attention = %v, want %q", res.Data.Attention, wantStall)
	}

	// With 1 working agent -> no stall warning.
	opts.Herdr = &herdrtest.Fake{List: []herdr.Agent{
		{Name: "t-orch", PaneID: "w1:p1", Status: "idle"},
		{Name: "t-impl", PaneID: "w1:p2", Status: "working"},
	}}
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil || len(res.Data.Attention) != 0 {
		t.Fatalf("1 working agent: att=%v err=%v", res.Data.Attention, err)
	}

	// Back to 0 working agents, add 1 blocking question -> blocking question count line.
	opts.Herdr = &herdrtest.Fake{List: []herdr.Agent{{Name: "t-orch", PaneID: "w1:p1", Status: "idle"}}}
	f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "Go?",
	}, "")
	res, err = Read(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	wantBlock := "nobody is working and 1 blocking question(s) wait on the operator"
	if !containsStr(res.Data.Attention, wantBlock) {
		t.Fatalf("Attention = %v, want %q", res.Data.Attention, wantBlock)
	}
}

func snapshotStatusDir(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if info.IsDir() {
			snap[rel] = "dir"
		} else {
			raw, _ := os.ReadFile(path)
			snap[rel] = string(raw)
		}
		return nil
	})
	return snap
}

func TestStatus_R4_AC8_ServeLineReadOnlyBothTelemetryModes(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

	for _, telEnabled := range []bool{false, true} {
		mode := "disabled"
		if telEnabled {
			mode = "enabled"
		}
		t.Run("telemetry_"+mode, func(t *testing.T) {
			if telEnabled {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
				t.Setenv("OTEL_SDK_DISABLED", "")
			} else {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
				t.Setenv("OTEL_SDK_DISABLED", "")
			}

			// 1. Missing state/ directory -> serve: not running, strictly read-only.
			f := newFactory(t, "t-orch\torchestrator\tpi\n")
			f.openLog("2026-12-12T11:00:00.000Z", "wf-r9")
			_ = os.RemoveAll(filepath.Join(f.dir, "state"))
			before := snapshotStatusDir(t, f.dir)

			opts := testOpts(now)
			opts.WithTelemetry = true
			res, err := Read(context.Background(), f.dir, opts)
			if err != nil {
				t.Fatalf("Read missing state/: %v", err)
			}
			if res.Serve != "serve: not running" {
				t.Fatalf("missing state/ Serve=%q, want %q", res.Serve, "serve: not running")
			}
			var buf bytes.Buffer
			if err := FormatText(&buf, res); err != nil {
				t.Fatal(err)
			}
			text := buf.String()
			if !strings.Contains(text, "\nserve: not running\n") {
				t.Fatalf("FormatText missing serve line:\n%s", text)
			}
			if telEnabled {
				serveIdx := strings.Index(text, "serve: not running")
				telIdx := strings.Index(text, "telemetry: ")
				if telIdx < 0 || serveIdx > telIdx {
					t.Fatalf("expected serve: before telemetry: when enabled:\n%s", text)
				}
			} else if strings.Contains(text, "telemetry:") {
				t.Fatalf("unexpected telemetry: line when disabled:\n%s", text)
			}
			if after := snapshotStatusDir(t, f.dir); !reflect.DeepEqual(before, after) {
				t.Fatalf("Read modified directory when state/ was missing")
			}

			// 2. Existing state/ without state/serve.lock -> serve: not running, strictly read-only.
			stateDir := filepath.Join(f.dir, "state")
			if err := os.MkdirAll(stateDir, 0o755); err != nil {
				t.Fatal(err)
			}
			lockPath := filepath.Join(stateDir, "serve.lock")
			before = snapshotStatusDir(t, f.dir)
			res, err = Read(context.Background(), f.dir, opts)
			if err != nil {
				t.Fatalf("Read state/ without serve.lock: %v", err)
			}
			if res.Serve != "serve: not running" {
				t.Fatalf("state/ without serve.lock Serve=%q, want %q", res.Serve, "serve: not running")
			}
			if _, serr := os.Stat(lockPath); !errors.Is(serr, os.ErrNotExist) {
				t.Fatalf("Read must not create state/serve.lock: %v", serr)
			}
			if after := snapshotStatusDir(t, f.dir); !reflect.DeepEqual(before, after) {
				t.Fatalf("Read modified directory when state/ existed without serve.lock")
			}

			// 3. Unlocked state/serve.lock -> serve: not running.
			if err := os.WriteFile(lockPath, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			before = snapshotStatusDir(t, f.dir)
			res, err = Read(context.Background(), f.dir, opts)
			if err != nil {
				t.Fatalf("Read unlocked lock: %v", err)
			}
			if res.Serve != "serve: not running" {
				t.Fatalf("unlocked Serve=%q, want %q", res.Serve, "serve: not running")
			}
			if after := snapshotStatusDir(t, f.dir); !reflect.DeepEqual(before, after) {
				t.Fatalf("Read modified directory on unlocked serve.lock")
			}

			// 3. Held state/serve.lock with valid PID, missing PID, and malformed PIDs.
			lk, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			if err := syscall.Flock(int(lk.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
				_ = lk.Close()
				t.Fatalf("flock serve.lock: %v", err)
			}
			t.Cleanup(func() {
				_ = syscall.Flock(int(lk.Fd()), syscall.LOCK_UN)
				_ = lk.Close()
			})

			pidPath := filepath.Join(stateDir, "serve.pid")
			if err := os.WriteFile(pidPath, []byte("54321\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			before = snapshotStatusDir(t, f.dir)
			res, err = Read(context.Background(), f.dir, opts)
			if err != nil {
				t.Fatalf("Read held valid pid: %v", err)
			}
			if res.Serve != "serve: running (pid 54321)" {
				t.Fatalf("held valid pid Serve=%q, want %q", res.Serve, "serve: running (pid 54321)")
			}
			if after := snapshotStatusDir(t, f.dir); !reflect.DeepEqual(before, after) {
				t.Fatalf("Read modified directory on held serve.lock")
			}

			// Missing and malformed PIDs -> serve: running (pid unknown).
			_ = os.Remove(pidPath)
			res, err = Read(context.Background(), f.dir, opts)
			if err != nil || res.Serve != "serve: running (pid unknown)" {
				t.Fatalf("missing pid: Serve=%q err=%v", res.Serve, err)
			}
			for _, bad := range []string{"", "0\n", "abc\n"} {
				if err := os.WriteFile(pidPath, []byte(bad), 0o644); err != nil {
					t.Fatal(err)
				}
				res, err = Read(context.Background(), f.dir, opts)
				if err != nil || res.Serve != "serve: running (pid unknown)" {
					t.Fatalf("malformed pid %q: Serve=%q err=%v", bad, res.Serve, err)
				}
			}

			// WithTelemetry: false -> no serve: line and no blank line.
			optsNoTel := testOpts(now)
			optsNoTel.WithTelemetry = false
			resNoTel, err := Read(context.Background(), f.dir, optsNoTel)
			if err != nil {
				t.Fatal(err)
			}
			if resNoTel.Serve != "" {
				t.Fatalf("WithTelemetry=false Serve=%q, want empty", resNoTel.Serve)
			}
			var bufNoTel bytes.Buffer
			if err := FormatText(&bufNoTel, resNoTel); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(bufNoTel.String(), "serve:") || strings.Contains(bufNoTel.String(), "\n\n") {
				t.Fatalf("WithTelemetry=false must emit no serve: or blank line:\n%q", bufNoTel.String())
			}

			// Unlock before testing chmod 0000 on a separate factory.
			_ = syscall.Flock(int(lk.Fd()), syscall.LOCK_UN)
			_ = lk.Close()

			if os.Geteuid() != 0 {
				fBad := newFactory(t, "t-orch\torchestrator\tpi\n")
				fBad.openLog("2026-12-12T11:00:00.000Z", "wf-r9")
				badState := filepath.Join(fBad.dir, "state")
				if err := os.MkdirAll(badState, 0o755); err != nil {
					t.Fatal(err)
				}
				badLock := filepath.Join(badState, "serve.lock")
				if err := os.WriteFile(badLock, nil, 0o000); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(badLock, 0o644) })

				resBad, err := Read(context.Background(), fBad.dir, opts)
				if err != nil {
					t.Fatalf("Read chmod 0000: %v", err)
				}
				if resBad.Serve != "serve: state cannot be read" {
					t.Fatalf("unreadable Serve=%q, want %q", resBad.Serve, "serve: state cannot be read")
				}
			}
		})
	}
}
