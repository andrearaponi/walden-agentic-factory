package checks

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func TestChecks_InputValidators(t *testing.T) {
	for _, good := range []string{"a", "feat-1", "factory-checks", "a0-b1-c2"} {
		if !ValidFeatureName(good) {
			t.Errorf("ValidFeatureName(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{"", "-bad", "bad-", "a--b", "a/b", "A", "feat_1", "../x", "feat.1"} {
		if ValidFeatureName(bad) {
			t.Errorf("ValidFeatureName(%q) = true, want false", bad)
		}
	}

	for _, good := range []string{"v0.16.1", "latest", "main", "0.17.0-rc.1", "v1_2"} {
		if !ValidVersion(good) {
			t.Errorf("ValidVersion(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{"", ".", "..", "-flag", "--help", "../evil", "a/b", "v1 2", "v1@2"} {
		if ValidVersion(bad) {
			t.Errorf("ValidVersion(%q) = true, want false", bad)
		}
	}
}

func writeSpoolLog(t *testing.T, factoryDir string, items ...struct {
	id, repo, relPath string
}) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(factoryDir, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	var lines []string
	openData, _ := json.Marshal(map[string]any{"format": 1, "round": "wf-r6", "version": "0.5.0"})
	openEv, _ := json.Marshal(board.Event{
		Seq: 1, At: "2026-12-09T10:00:00.000Z", Actor: "factory", Type: "log.opened", Data: openData,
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
			Seq: int64(i + 2), At: "2026-12-09T10:01:00.000Z", Actor: "wf-orch", Type: "item.added", Item: &id, Data: data,
		})
		lines = append(lines, string(ev))
	}
	if err := os.WriteFile(filepath.Join(factoryDir, "board", "events.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChecks_Telemetry_DisabledAndItemLookup(t *testing.T) {
	dir := t.TempDir()
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}

	// TelemetryEnabled: factory.env-only (env vars unset), env override (including empty), and OTEL_SDK_DISABLED.
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("OTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	_ = os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	t.Setenv("OTEL_SDK_DISABLED", "")
	_ = os.Unsetenv("OTEL_SDK_DISABLED")
	if !TelemetryEnabled(dir) {
		t.Fatal("TelemetryEnabled should be true when enabled solely via factory.env")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	if TelemetryEnabled(dir) {
		t.Fatal("empty env OTEL_EXPORTER_OTLP_ENDPOINT must override factory.env")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	if !TelemetryEnabled(dir) {
		t.Fatal("TelemetryEnabled should be true")
	}
	t.Setenv("OTEL_SDK_DISABLED", "TrUe")
	if TelemetryEnabled(dir) {
		t.Fatal("OTEL_SDK_DISABLED=TrUe must disable telemetry")
	}

	// ItemOfWorktree: exact wt/<repo>/<name> match, no cross-repo fallback, ignores STATUS.md.
	writeSpoolLog(t, dir, struct{ id, repo, relPath string }{"A", "app", "wt/app/feat-a"})
	// Conflicting STATUS.md must be ignored.
	if err := os.WriteFile(filepath.Join(dir, "board", "STATUS.md"), []byte("| 1 | Z | feat-a | ready | - | - |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wtGood := filepath.Join(realDir, "wt", "app", "feat-a")
	wtOtherRepo := filepath.Join(realDir, "wt", "other", "feat-a")
	wtInteg := filepath.Join(realDir, "wt", "app", "_integration")
	for _, p := range []string{wtGood, wtOtherRepo, wtInteg} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if got := ItemOfWorktree(dir, realDir, ""); got != "" {
		t.Errorf("empty worktreeTop = %q, want empty", got)
	}
	if got := ItemOfWorktree(dir, realDir, wtGood); got != "A" {
		t.Errorf("ItemOfWorktree(wt/app/feat-a) = %q, want A", got)
	}
	if got := ItemOfWorktree(dir, realDir, wtOtherRepo); got != "" {
		t.Errorf("ItemOfWorktree(wt/other/feat-a) = %q, want empty (no cross-repo fallback)", got)
	}
	if got := ItemOfWorktree(dir, realDir, wtInteg); got != "" {
		t.Errorf("ItemOfWorktree(_integration) = %q, want empty", got)
	}
	if got := ItemOfWorktree(dir, realDir, t.TempDir()); got != "" {
		t.Errorf("ItemOfWorktree(external) = %q, want empty", got)
	}
}

func TestChecks_Telemetry_EmitAndSpoolContract(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// Missing --factory directory must warn on stderr and NOT create the directory.
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")
	var warnBuf bytes.Buffer
	EmitSpan(missingDir, Span{Name: "delivery.preflight", Status: "ok"}, &warnBuf)
	if _, err := os.Stat(missingDir); !os.IsNotExist(err) {
		t.Fatalf("EmitSpan created missing factory directory %s", missingDir)
	}
	if !strings.Contains(warnBuf.String(), "state/telemetry") {
		t.Fatalf("missing warning on nonexistent factory: %q", warnBuf.String())
	}

	// Regular file as factory directory must warn with non-<nil> detail.
	regFile := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(regFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	warnBuf.Reset()
	EmitSpan(regFile, Span{Name: "delivery.preflight", Status: "ok"}, &warnBuf)
	if !strings.Contains(warnBuf.String(), "state/telemetry") || strings.Contains(warnBuf.String(), "<nil>") {
		t.Fatalf("bad warning for non-dir factory: %q", warnBuf.String())
	}

	// Valid span emission: microsecond timestamps, empty-string attrs omitted, factory.item.id added.
	start := time.Date(2026, 12, 9, 10, 0, 0, 123456000, time.UTC)
	end := time.Date(2026, 12, 9, 10, 0, 1, 654321000, time.UTC)
	warnBuf.Reset()
	EmitSpan(dir, Span{
		Name:   "delivery.preflight",
		Start:  start,
		End:    end,
		Status: "ok",
		Item:   "C",
		Attrs: map[string]any{
			"exit_code":         0,
			"delivery.outcome":  "passed",
			"delivery.findings": 0,
			"delivery.features": "", // must be omitted
			"worktree":          "/tmp/wt/app/feat-c",
		},
	}, &warnBuf)
	if warnBuf.Len() != 0 {
		t.Fatalf("unexpected stderr warning: %q", warnBuf.String())
	}

	spoolPath := filepath.Join(dir, "state", "telemetry", "events.jsonl")
	raw, err := os.ReadFile(spoolPath)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		t.Fatalf("invalid spool JSON: %v\n%s", err, raw)
	}
	if obj["v"] != json.Number("1") || obj["kind"] != "span" || obj["name"] != "delivery.preflight" ||
		obj["status"] != "ok" || obj["item"] != "C" {
		t.Fatalf("unexpected record: %+v", obj)
	}
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(obj["span_id"].(string)) || obj["span_id"] == "0000000000000000" {
		t.Fatalf("bad span_id: %v", obj["span_id"])
	}
	if !strings.HasSuffix(string(obj["start"].(json.Number)), ".123456") || !strings.HasSuffix(string(obj["end"].(json.Number)), ".654321") {
		t.Fatalf("bad timestamps: start=%v end=%v", obj["start"], obj["end"])
	}
	attrs := obj["attrs"].(map[string]any)
	if attrs["factory.item.id"] != "C" {
		t.Fatalf("missing factory.item.id: %+v", attrs)
	}
	if _, exists := attrs["delivery.features"]; exists {
		t.Fatalf("empty-string attribute should be omitted: %+v", attrs)
	}

	// Contract check via internal/telemetry.ParseLine and ExportPass against telemetrytest.Collector.
	rec, ok := telemetry.ParseLine(bytes.TrimSpace(raw))
	if !ok || rec.Kind != "span" || rec.Name != "delivery.preflight" || rec.Item != "C" {
		t.Fatalf("telemetry.ParseLine rejected spool line: ok=%v rec=%+v", ok, rec)
	}
	col := telemetrytest.NewCollector(t)
	env := map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":    col.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION": "none",
		"OTEL_SDK_DISABLED":              "",
		"FACTORY_OTEL_CAPTURE":           "full",
	}
	if err := telemetry.ExportPass(context.Background(), dir, false, telemetry.Options{
		LookupEnv: func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		},
		Sources: []telemetry.Source{},
	}); err != nil {
		t.Fatalf("telemetry.ExportPass failed: %v", err)
	}
	spans := col.Spans()
	if len(spans) == 0 || spans[0]["name"] != "delivery.preflight" {
		t.Fatalf("exported spans missing delivery.preflight: %+v", spans)
	}
}

func TestChecks_R8_AC7_ConcurrentSpoolAppends(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	const workers = 16
	const perWorker = 10
	var wg sync.WaitGroup
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	for g := 0; g < workers; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			var errBuf bytes.Buffer
			for i := 0; i < perWorker; i++ {
				EmitSpan(dir, Span{
					Name:   "delivery.preflight",
					Start:  now,
					End:    now,
					Status: "ok",
					Item:   "C",
					Attrs: map[string]any{
						"exit_code":         0,
						"delivery.outcome":  "passed",
						"delivery.findings": 0,
						"worker":            id,
						"seq":               i,
					},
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
	if len(lines) != workers*perWorker {
		t.Fatalf("got %d lines, want %d", len(lines), workers*perWorker)
	}
	for i, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("line %d corrupted: %v\n%s", i+1, err, line)
		}
		if obj["name"] != "delivery.preflight" {
			t.Errorf("line %d unexpected name: %v", i+1, obj["name"])
		}
	}
}
