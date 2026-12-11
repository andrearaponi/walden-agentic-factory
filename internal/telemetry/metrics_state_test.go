package telemetry_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func TestTelemetry_DispatchJSON(t *testing.T) {
	dWithDigest := telemetry.Dispatch{
		Agent:     "wf8-spec",
		Digest:    "0123456789abcdef",
		StartNano: 1764843000000000000,
		EndNano:   1764843001000000000,
		TraceID:   "0123456789abcdef0123456789abcdef",
		SpanID:    "fedcba9876543210",
	}
	raw, err := json.Marshal(dWithDigest)
	if err != nil {
		t.Fatalf("marshal with digest: %v", err)
	}
	wantWith := `["wf8-spec","0123456789abcdef",1764843000000000000,1764843001000000000,"0123456789abcdef0123456789abcdef","fedcba9876543210"]`
	if string(raw) != wantWith {
		t.Fatalf("marshal with digest = %s, want %s", raw, wantWith)
	}
	var rt telemetry.Dispatch
	if err := json.Unmarshal(raw, &rt); err != nil {
		t.Fatalf("unmarshal with digest: %v", err)
	}
	if rt != dWithDigest {
		t.Fatalf("round-trip = %+v, want %+v", rt, dWithDigest)
	}

	// Empty Digest must marshal as JSON null and unmarshal back to "".
	dNoDigest := dWithDigest
	dNoDigest.Digest = ""
	rawNull, err := json.Marshal(dNoDigest)
	if err != nil {
		t.Fatalf("marshal empty digest: %v", err)
	}
	wantNull := `["wf8-spec",null,1764843000000000000,1764843001000000000,"0123456789abcdef0123456789abcdef","fedcba9876543210"]`
	if string(rawNull) != wantNull {
		t.Fatalf("marshal empty digest = %s, want %s", rawNull, wantNull)
	}
	var rtNull telemetry.Dispatch
	if err := json.Unmarshal(rawNull, &rtNull); err != nil {
		t.Fatalf("unmarshal null digest: %v", err)
	}
	if rtNull != dNoDigest {
		t.Fatalf("round-trip null = %+v, want %+v", rtNull, dNoDigest)
	}

	// Non-null non-hex16 digest and malformed shapes must be rejected.
	badCases := []string{
		`["wf8-spec","nothex",1,2,"0123456789abcdef0123456789abcdef","fedcba9876543210"]`,
		`["wf8-spec","0000000000000000",1,2,"0123456789abcdef0123456789abcdef","fedcba9876543210"]`,
		`["wf8-spec","",1,2,"0123456789abcdef0123456789abcdef","fedcba9876543210"]`,
		`["wf8-spec",null,-1,2,"0123456789abcdef0123456789abcdef","fedcba9876543210"]`,
		`["wf8-spec",null,1,2,"short","fedcba9876543210"]`,
		`["wf8-spec",null,1,2]`,
	}
	for _, bad := range badCases {
		var d telemetry.Dispatch
		if err := json.Unmarshal([]byte(bad), &d); err == nil {
			t.Fatalf("expected error for invalid dispatch %s, got %+v", bad, d)
		}
	}
}

func TestTelemetry_ResponseMetrics_TokenTypesUnredacted(t *testing.T) {
	dir := t.TempDir()
	opts := telemetry.Options{
		LookupEnv: makeEnvLookup(map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": "http://127.0.0.1:4318",
		}),
	}
	cfg := telemetry.NewConfig(dir, telemetry.ReadSettings(dir, opts), opts)

	// Confirm IsSecretName("gen_ai.token.type") is true so the bypass is genuinely tested.
	if !telemetry.IsSecretName("gen_ai.token.type") {
		t.Fatal("expected IsSecretName(gen_ai.token.type) == true")
	}

	chat := telemetry.Record{
		Kind:      "span",
		Name:      "gen_ai.chat",
		Item:      "A",
		StartNano: 1000_000_000,
		EndNano:   2500_000_000,
		Attrs: map[string]any{
			"gen_ai.operation.name":                    "chat",
			"gen_ai.provider.name":                     "anthropic",
			"gen_ai.request.model":                     "claude-opus",
			"agent.name":                               "wf8-impl",
			"gen_ai.usage.input_tokens":                100,
			"gen_ai.usage.output_tokens":               50,
			"gen_ai.usage.cache_read.input_tokens":     20,
			"gen_ai.usage.cache_creation.input_tokens": 10,
			"factory.cost.estimated_usd":               0.25,
		},
	}
	extraCost := telemetry.CostRecord("wf8-impl", "A", 3000_000_000, 0.75)

	series := map[string]uint64{}
	metrics := telemetry.ResponseMetrics([]telemetry.Record{chat}, &extraCost, cfg, series)
	if len(metrics) != 3 {
		t.Fatalf("got %d response metrics, want 3 (tokens, duration, cost)", len(metrics))
	}

	// Verify all four token types arrive unredacted as distinct histogram points.
	tokMetric := metrics[0]
	if tokMetric.Name != "gen_ai.client.token.usage" || tokMetric.Histogram == nil {
		t.Fatalf("metrics[0] = %+v, want gen_ai.client.token.usage histogram", tokMetric)
	}
	seenTypes := map[string]float64{}
	for _, dp := range tokMetric.Histogram.DataPoints {
		raw, err := telemetry.MarshalJSONNoEscape(dp.Attributes)
		if err != nil {
			t.Fatal(err)
		}
		var list []any
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatal(err)
		}
		attrs := telemetrytest.AttrMap(list)
		tt := attrs["gen_ai.token.type"]["stringValue"].(string)
		seenTypes[tt] = dp.Sum
	}
	wantTypes := map[string]float64{
		"input":          100,
		"output":         50,
		"cache_read":     20,
		"cache_creation": 10,
	}
	if len(seenTypes) != 4 {
		t.Fatalf("token types = %v, want 4 distinct unredacted series", seenTypes)
	}
	for k, wantSum := range wantTypes {
		if seenTypes[k] != wantSum {
			t.Fatalf("token type %q sum = %v, want %v", k, seenTypes[k], wantSum)
		}
	}

	// Verify duration histogram and cost sum (asDouble).
	durMetric := metrics[1]
	if durMetric.Name != "gen_ai.client.operation.duration" || durMetric.Histogram == nil || len(durMetric.Histogram.DataPoints) != 1 {
		t.Fatalf("duration metric = %+v", durMetric)
	}
	if durMetric.Histogram.DataPoints[0].Sum != 1.5 {
		t.Fatalf("duration sum = %v, want 1.5", durMetric.Histogram.DataPoints[0].Sum)
	}

	costMetric := metrics[2]
	if costMetric.Name != "factory.cost.usd" || costMetric.Sum == nil || !costMetric.Sum.IsMonotonic {
		t.Fatalf("cost metric = %+v", costMetric)
	}
	totalCost := 0.0
	for _, dp := range costMetric.Sum.DataPoints {
		if dp.AsDouble == nil {
			t.Fatalf("cost data point missing asDouble: %+v", dp)
		}
		totalCost += *dp.AsDouble
	}
	if totalCost != 1.0 {
		t.Fatalf("total cost = %v, want 1.0 (0.25 + 0.75)", totalCost)
	}
}

func TestTelemetry_ReadBatch_Over64KiB(t *testing.T) {
	dir := t.TempDir()
	spool := filepath.Join(dir, "events.jsonl")

	// Construct a 100 KiB single line (exceeds bufio.Scanner's 64 KiB token cap)
	// followed by a trailing partial line without '\n'.
	bigPayload := strings.Repeat("x", 100*1024)
	line1 := `{"kind":"log","time":100,"body":"` + bigPayload + `"}` + "\n"
	partial := `{"kind":"log","time":101,"body":"incomplete"`

	if err := os.WriteFile(spool, []byte(line1+partial), 0o644); err != nil {
		t.Fatal(err)
	}

	lines, nextOff, err := telemetry.ReadBatch(spool, 0)
	if err != nil {
		t.Fatalf("ReadBatch error: %v", err)
	}
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1", len(lines))
	}
	if lines[0].Offset != 0 || len(lines[0].Raw) != len(line1) {
		t.Fatalf("line[0] offset=%d len=%d, want 0 and %d", lines[0].Offset, len(lines[0].Raw), len(line1))
	}
	if nextOff != int64(len(line1)) {
		t.Fatalf("nextOff = %d, want %d (holding back partial line)", nextOff, len(line1))
	}
	rec, ok := telemetry.ParseLine(lines[0].Raw)
	if !ok || len(rec.Body) != 100*1024 {
		t.Fatalf("ParseLine on 100 KiB line failed: ok=%v", ok)
	}

	// Verify BatchBytes (4 MiB) splits batches when lines total > 4 MiB (< BatchRecords).
	bigSpool := filepath.Join(dir, "big_batch.jsonl")
	chunkLine := `{"kind":"log","time":100,"body":"` + strings.Repeat("y", 70*1024) + `"}` + "\n"
	const numLines = 65 // ~4.55 MiB > 4 MiB, < 500 records
	var sb strings.Builder
	for i := 0; i < numLines; i++ {
		sb.WriteString(chunkLine)
	}
	if err := os.WriteFile(bigSpool, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	b1, off1, err := telemetry.ReadBatch(bigSpool, 0)
	if err != nil {
		t.Fatalf("ReadBatch 1 error: %v", err)
	}
	if len(b1) == 0 || len(b1) >= numLines {
		t.Fatalf("batch 1 got %d lines, want partial batch < %d due to BatchBytes", len(b1), numLines)
	}
	b2, off2, err := telemetry.ReadBatch(bigSpool, off1)
	if err != nil {
		t.Fatalf("ReadBatch 2 error: %v", err)
	}
	if len(b1)+len(b2) != numLines || off2 != int64(sb.Len()) {
		t.Fatalf("batch1=%d + batch2=%d != %d (off2=%d want %d)", len(b1), len(b2), numLines, off2, sb.Len())
	}
}

func TestTelemetry_LoadCursors_PartialRecovery(t *testing.T) {
	stateDir := t.TempDir()

	// Valid sources (including session RawMessage), corrupt series, corrupt tree ->
	// must recover Sources intact, reset Series & Tree, and NOT create cursors.json.bad.
	corruptSubfields := `{
  "version": 1,
  "sources": {
    "events.jsonl": {"offset": 128, "generation": 2},
    "/tmp/sess.jsonl": {"offset": 512, "generation": 0, "session": {"agent": "wf8-spec", "turn": null}}
  },
  "series": {"bad": "not-an-int"},
  "tree": {"final": "not-a-bool", "roots_sent": false, "extents": {}, "round": null, "dispatches": []}
}`
	cursorsPath := filepath.Join(stateDir, "cursors.json")
	if err := os.WriteFile(cursorsPath, []byte(corruptSubfields), 0o644); err != nil {
		t.Fatal(err)
	}

	c, err := telemetry.LoadCursors(stateDir, true)
	if err != nil {
		t.Fatalf("LoadCursors failed: %v", err)
	}
	if _, err := os.Stat(cursorsPath + ".bad"); !os.IsNotExist(err) {
		t.Fatalf("cursors.json.bad should NOT be created on corrupt series/tree")
	}
	ev, ok := c.Sources["events.jsonl"]
	if !ok || ev.Offset != 128 || ev.Generation != 2 {
		t.Fatalf("events.jsonl cursor = %+v, want offset=128 gen=2", ev)
	}
	sess, ok := c.Sources["/tmp/sess.jsonl"]
	if !ok || sess.Offset != 512 || !strings.Contains(string(sess.Session), `"wf8-spec"`) {
		t.Fatalf("session cursor = %+v, want preserved session RawMessage", sess)
	}
	if len(c.Series) != 0 {
		t.Fatalf("series = %v, want reset to empty map", c.Series)
	}
	if c.Tree.Final || c.Tree.RootsSent || len(c.Tree.Extents) != 0 || c.Tree.Round != nil || len(c.Tree.Dispatches) != 0 {
		t.Fatalf("tree = %+v, want reset to empty TreeState", c.Tree)
	}

	// Saving and reloading must emit non-null {} and [] for empty maps/slices.
	if err := telemetry.SaveCursors(stateDir, c); err != nil {
		t.Fatalf("SaveCursors failed: %v", err)
	}
	saved, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), `"extents":{}`) || !strings.Contains(string(saved), `"dispatches":[]`) {
		t.Fatalf("saved cursors.json missing empty {}/[]: %s", saved)
	}
}
