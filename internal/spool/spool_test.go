package spool

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

func writeEventsLog(t *testing.T, factoryDir string, items ...struct {
	id, repo, relPath string
}) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(factoryDir, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	var lines []string
	openData, _ := json.Marshal(map[string]any{"format": 1, "round": "wf-r7", "version": "0.6.0"})
	openEv, _ := json.Marshal(board.Event{
		Seq: 1, At: "2026-12-10T10:00:00.000Z", Actor: "factory", Type: "log.opened", Data: openData,
	})
	lines = append(lines, string(openEv))
	for i, it := range items {
		id := it.id
		data, _ := json.Marshal(map[string]any{
			"title":   "Title " + id,
			"kind":    "feature",
			"feature": "feat-" + strings.ToLower(id),
			"source":  "plan",
			"worktrees": []any{map[string]any{
				"repo": it.repo, "path": it.relPath, "branch": "b", "base": "origin/main",
			}},
		})
		ev, _ := json.Marshal(board.Event{
			Seq: int64(i + 2), At: "2026-12-10T10:01:00.000Z", Actor: "wf-orch", Type: "item.added", Item: &id, Data: data,
		})
		lines = append(lines, string(ev))
	}
	if err := os.WriteFile(filepath.Join(factoryDir, "board", "events.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSpool_TelemetryEnabledAndGuards(t *testing.T) {
	dir := t.TempDir()
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}

	// TelemetryEnabled works without team.tsv and respects env > factory.env.
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("OTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	_ = os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	t.Setenv("OTEL_SDK_DISABLED", "")
	_ = os.Unsetenv("OTEL_SDK_DISABLED")
	if !TelemetryEnabled(dir) {
		t.Fatal("TelemetryEnabled should be true from factory.env alone")
	}

	// Empty env overrides non-empty factory.env; disabled leaves state/telemetry untouched.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	if TelemetryEnabled(dir) {
		t.Fatal("empty env OTEL_EXPORTER_OTLP_ENDPOINT must disable telemetry")
	}
	var warnBuf bytes.Buffer
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	EmitSpan(dir, Span{Name: "lock.run", Start: now, End: now, Status: "ok"}, &warnBuf)
	EmitLog(dir, Log{EventName: "lock.incident", Time: now, Severity: "WARN"}, &warnBuf)
	if _, err := os.Stat(filepath.Join(dir, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("disabled EmitSpan/EmitLog must not create state/telemetry (err=%v)", err)
	}
	if warnBuf.Len() != 0 {
		t.Fatalf("disabled EmitSpan/EmitLog wrote stderr: %q", warnBuf.String())
	}

	// OTEL_SDK_DISABLED=TrUe disables even with env endpoint set.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "TrUe")
	if TelemetryEnabled(dir) {
		t.Fatal("OTEL_SDK_DISABLED=TrUe must disable telemetry")
	}

	// Re-enable to test directory guards on EmitSpan and EmitLog.
	t.Setenv("OTEL_SDK_DISABLED", "")
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")
	warnBuf.Reset()
	EmitSpan(missingDir, Span{Name: "lock.run", Start: now, End: now, Status: "ok"}, &warnBuf)
	if _, err := os.Stat(missingDir); !os.IsNotExist(err) {
		t.Fatalf("EmitSpan created missing factory directory %s", missingDir)
	}
	if !strings.Contains(warnBuf.String(), "state/telemetry") {
		t.Fatalf("EmitSpan missing warning for nonexistent factory: %q", warnBuf.String())
	}
	warnBuf.Reset()
	EmitLog(missingDir, Log{EventName: "lock.incident", Time: now, Severity: "INFO"}, &warnBuf)
	if _, err := os.Stat(missingDir); !os.IsNotExist(err) {
		t.Fatalf("EmitLog created missing factory directory %s", missingDir)
	}
	if !strings.Contains(warnBuf.String(), "state/telemetry") {
		t.Fatalf("EmitLog missing warning for nonexistent factory: %q", warnBuf.String())
	}

	regFile := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(regFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	warnBuf.Reset()
	EmitLog(regFile, Log{EventName: "lock.incident", Time: now, Severity: "INFO"}, &warnBuf)
	if !strings.Contains(warnBuf.String(), "state/telemetry") || strings.Contains(warnBuf.String(), "<nil>") {
		t.Fatalf("bad warning for non-dir factory: %q", warnBuf.String())
	}

	// ItemOfWorktree: board/events.jsonl regular-file guard + ignores STATUS.md + ignores _-prefixed.
	wtGood := filepath.Join(realDir, "wt", "app", "feat-f")
	wtInteg := filepath.Join(realDir, "wt", "app", "_integration")
	for _, p := range []string{wtGood, wtInteg} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// When board/events.jsonl is a directory (not regular file), ItemOfWorktree returns "".
	if err := os.MkdirAll(filepath.Join(dir, "board", "events.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ItemOfWorktree(dir, realDir, wtGood); got != "" {
		t.Fatalf("ItemOfWorktree with dir events.jsonl = %q, want empty", got)
	}
	if err := os.RemoveAll(filepath.Join(dir, "board", "events.jsonl")); err != nil {
		t.Fatal(err)
	}
	writeEventsLog(t, dir, struct{ id, repo, relPath string }{"F", "app", "wt/app/feat-f"})
	if err := os.WriteFile(filepath.Join(dir, "board", "STATUS.md"), []byte("| 1 | Z | feat-f | ready | - | - |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ItemOfWorktree(dir, realDir, wtGood); got != "F" {
		t.Errorf("ItemOfWorktree(wt/app/feat-f) = %q, want F", got)
	}
	if got := ItemOfWorktree(dir, realDir, wtInteg); got != "" {
		t.Errorf("ItemOfWorktree(_integration) = %q, want empty", got)
	}

	// PaneAgent: missing file, unmatched, single match, sorted-first on duplicate panes.
	if got := PaneAgent(dir, "w1:p1"); got != "" {
		t.Errorf("PaneAgent without panes.tsv = %q, want empty", got)
	}
	if err := os.MkdirAll(filepath.Join(dir, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	panesContent := "# header\nwf-z\tw1:p2\nwf-a\tw1:p2\nwf-impl\tw1:p3\n"
	if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte(panesContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := PaneAgent(dir, ""); got != "" {
		t.Errorf("PaneAgent empty paneID = %q, want empty", got)
	}
	if got := PaneAgent(dir, "w1:p9"); got != "" {
		t.Errorf("PaneAgent unknown paneID = %q, want empty", got)
	}
	if got := PaneAgent(dir, "w1:p3"); got != "wf-impl" {
		t.Errorf("PaneAgent(w1:p3) = %q, want wf-impl", got)
	}
	if got := PaneAgent(dir, "w1:p2"); got != "wf-a" {
		t.Errorf("PaneAgent(w1:p2) = %q, want wf-a (sorted first)", got)
	}
}

func TestSpool_SpanAndLogContract(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	spanID := NewSpanID()
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(spanID) || spanID == "0000000000000000" {
		t.Fatalf("bad NewSpanID: %q", spanID)
	}

	start := time.Date(2026, 12, 10, 12, 0, 5, 123456000, time.UTC)
	earlier := time.Date(2026, 12, 10, 12, 0, 4, 0, time.UTC)
	var warnBuf bytes.Buffer

	// EmitSpan clamps end < start, omits empty string attrs/content, includes content.command.
	EmitSpan(dir, Span{
		Name:   "lock.run",
		Start:  start,
		End:    earlier, // clamped to start
		SpanID: spanID,
		Status: "ok",
		Item:   "F",
		Attrs: map[string]any{
			"lock.resource": "wf-suite",
			"exit_code":     0,
			"empty.str":     "",
		},
		Content: map[string]string{
			"command": "go test ./...",
			"ignored": "",
		},
	}, &warnBuf)

	// EmitLog with empty Body (must still serialize "body":"") and content.
	EmitLog(dir, Log{
		EventName: "lock.incident",
		Time:      start,
		Body:      "",
		Severity:  "WARN",
		SpanID:    spanID,
		Item:      "F",
		Attrs: map[string]any{
			"lock.resource": "wf-suite",
			"lock.incident": "timed-out",
			"empty.attr":    "",
		},
		Content: map[string]string{
			"lock.incident.detail": "command exceeded --run-timeout 10s",
			"empty.content":        "",
		},
	}, &warnBuf)

	// EmitLog with empty content and default severity omits "content", "span_id", "item".
	EmitLog(dir, Log{
		EventName: "lock.incident",
		Time:      start,
		Body:      "",
		Attrs: map[string]any{
			"lock.resource": "wf-suite",
			"lock.incident": "cleared",
		},
	}, &warnBuf)

	if warnBuf.Len() != 0 {
		t.Fatalf("unexpected stderr warnings: %q", warnBuf.String())
	}

	spoolPath := filepath.Join(dir, "state", "telemetry", "events.jsonl")
	raw, err := os.ReadFile(spoolPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3:\n%s", len(lines), raw)
	}

	decode := func(line string) map[string]any {
		var obj map[string]any
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		if err := dec.Decode(&obj); err != nil {
			t.Fatalf("invalid JSON %q: %v", line, err)
		}
		return obj
	}

	spanObj := decode(lines[0])
	if spanObj["v"] != json.Number("1") || spanObj["kind"] != "span" || spanObj["name"] != "lock.run" ||
		spanObj["span_id"] != spanID || spanObj["status"] != "ok" || spanObj["item"] != "F" {
		t.Fatalf("bad span record: %+v", spanObj)
	}
	if spanObj["start"] != spanObj["end"] || !strings.HasSuffix(string(spanObj["start"].(json.Number)), ".123456") {
		t.Fatalf("bad clamped timestamps: start=%v end=%v", spanObj["start"], spanObj["end"])
	}
	spanAttrs := spanObj["attrs"].(map[string]any)
	if spanAttrs["factory.item.id"] != "F" {
		t.Errorf("span missing factory.item.id: %+v", spanAttrs)
	}
	if _, exists := spanAttrs["empty.str"]; exists {
		t.Errorf("span kept empty attr: %+v", spanAttrs)
	}
	spanContent := spanObj["content"].(map[string]any)
	if spanContent["command"] != "go test ./..." {
		t.Errorf("span bad content: %+v", spanContent)
	}
	if _, exists := spanContent["ignored"]; exists {
		t.Errorf("span kept empty content key: %+v", spanContent)
	}

	log1 := decode(lines[1])
	if log1["v"] != json.Number("1") || log1["kind"] != "log" || log1["severity"] != "WARN" ||
		log1["span_id"] != spanID || log1["item"] != "F" {
		t.Fatalf("bad log1 record: %+v", log1)
	}
	if body, ok := log1["body"].(string); !ok || body != "" {
		t.Fatalf("log1 body must be empty string, got %#v", log1["body"])
	}
	if !strings.HasSuffix(string(log1["time"].(json.Number)), ".123456") {
		t.Fatalf("log1 bad time: %v", log1["time"])
	}
	log1Attrs := log1["attrs"].(map[string]any)
	if log1Attrs["event.name"] != "lock.incident" || log1Attrs["factory.item.id"] != "F" {
		t.Errorf("log1 bad attrs: %+v", log1Attrs)
	}
	log1Content := log1["content"].(map[string]any)
	if log1Content["lock.incident.detail"] != "command exceeded --run-timeout 10s" {
		t.Errorf("log1 bad content: %+v", log1Content)
	}

	log2 := decode(lines[2])
	if log2["severity"] != "INFO" {
		t.Errorf("log2 default severity = %v, want INFO", log2["severity"])
	}
	if _, exists := log2["content"]; exists {
		t.Errorf("log2 should omit empty content: %+v", log2)
	}
	if _, exists := log2["span_id"]; exists {
		t.Errorf("log2 should omit empty span_id: %+v", log2)
	}
	if _, exists := log2["item"]; exists {
		t.Errorf("log2 should omit empty item: %+v", log2)
	}

	// Contract validation against scripts/telemetry_record.py#parse_line using python3 -B.
	repoRoot := filepath.Join("..", "..")
	recPy := filepath.Join(repoRoot, "scripts", "telemetry_record.py")
	if _, err := os.Stat(recPy); err == nil {
		pyCode := "import sys; sys.path.insert(0, sys.argv[1]); import telemetry_record\n" +
			"lines = [l for l in open(sys.argv[2], 'rb').read().splitlines() if l]\n" +
			"assert len(lines) == 3, len(lines)\n" +
			"recs = [telemetry_record.parse_line(l) for l in lines]\n" +
			"assert all(r is not None for r in recs), recs\n" +
			"assert recs[0]['kind'] == 'span' and recs[0]['name'] == 'lock.run' and recs[0]['content']['command'] == 'go test ./...'\n" +
			"assert recs[1]['kind'] == 'log' and recs[1]['severity'] == 'WARN' and recs[1]['span_id'] == recs[0]['span_id']\n" +
			"assert recs[2]['kind'] == 'log' and recs[2]['severity'] == 'INFO' and recs[2]['span_id'] is None and recs[2]['item'] is None\n" +
			"print('ALL_PARSED')\n"
		cmd := exec.Command("python3", "-B", "-c", pyCode, filepath.Join(repoRoot, "scripts"), spoolPath)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("telemetry_record.py#parse_line rejected spool lines: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "ALL_PARSED") {
			t.Fatalf("unexpected python output: %s", out)
		}
	}
}

func TestSpool_ConcurrentAppendAndErrorIsolation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// Concurrent 3 KB span and log appends stay whole on their own JSON lines.
	const workers = 10
	const perWorker = 10
	bigCmd := strings.Repeat("x", 3072)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	var wg sync.WaitGroup
	for g := 0; g < workers; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			var errBuf bytes.Buffer
			for i := 0; i < perWorker; i++ {
				EmitSpan(dir, Span{
					Name:    "lock.run",
					Start:   now,
					End:     now,
					Status:  "ok",
					Attrs:   map[string]any{"worker": id, "seq": i},
					Content: map[string]string{"command": bigCmd},
				}, &errBuf)
				EmitLog(dir, Log{
					EventName: "lock.incident",
					Time:      now,
					Severity:  "WARN",
					Attrs:     map[string]any{"worker": id, "seq": i},
					Content:   map[string]string{"lock.incident.detail": bigCmd},
				}, &errBuf)
				if errBuf.Len() > 0 {
					t.Errorf("worker %d warning: %s", id, errBuf.String())
				}
			}
		}(g)
	}
	wg.Wait()

	raw, err := os.ReadFile(filepath.Join(dir, "state", "telemetry", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if want := workers * perWorker * 2; len(lines) != want {
		t.Fatalf("got %d lines, want %d", len(lines), want)
	}
	for i, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("line %d corrupted: %v", i+1, err)
		}
	}

	// Error isolation: unwritable state/telemetry (regular file) writes one warning naming state/telemetry.
	badDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(badDir, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "state", "telemetry"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}
	var warnBuf bytes.Buffer
	EmitSpan(badDir, Span{Name: "lock.run", Start: now, End: now, Status: "ok"}, &warnBuf)
	if lines := strings.Split(strings.TrimSpace(warnBuf.String()), "\n"); len(lines) != 1 || !strings.Contains(lines[0], "state/telemetry") {
		t.Fatalf("expected 1 warning line naming state/telemetry, got %q", warnBuf.String())
	}
	warnBuf.Reset()
	EmitLog(badDir, Log{EventName: "lock.incident", Time: now, Severity: "WARN"}, &warnBuf)
	if lines := strings.Split(strings.TrimSpace(warnBuf.String()), "\n"); len(lines) != 1 || !strings.Contains(lines[0], "state/telemetry") {
		t.Fatalf("expected 1 warning line naming state/telemetry on EmitLog, got %q", warnBuf.String())
	}
}
