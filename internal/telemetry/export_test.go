package telemetry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func writeSpool(t *testing.T, factoryDir string, content string) string {
	t.Helper()
	stateDir := filepath.Join(factoryDir, "state", "telemetry")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(stateDir, "events.jsonl")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func appendSpool(t *testing.T, factoryDir string, content string) {
	t.Helper()
	p := filepath.Join(factoryDir, "state", "telemetry", "events.jsonl")
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
}

func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if info.IsDir() {
			snap[rel] = "<DIR>"
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		snap[rel] = string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func mapsEqual(a, b map[string]string) bool {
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

func TestTelemetry_R1_AC1_DisabledNoOpWithEnabledContrast(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir, `{"v":1,"kind":"span","name":"s1","start":100,"end":101}`+"\n")

	disabledOpts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{})}
	if err := telemetry.ExportPass(context.Background(), dir, false, disabledOpts); err != nil {
		t.Fatalf("disabled export failed: %v", err)
	}
	if err := telemetry.ExportPass(context.Background(), dir, true, disabledOpts); err != nil {
		t.Fatalf("disabled export --final failed: %v", err)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("disabled runs sent %d requests, want 0", len(col.Requests()))
	}

	// Enabled contrast: same spool delivered once endpoint is configured.
	enabledOpts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, enabledOpts); err != nil {
		t.Fatalf("enabled export failed: %v", err)
	}
	if len(col.Spans()) != 1 {
		t.Fatalf("enabled contrast delivered %d spans, want 1", len(col.Spans()))
	}
}

func TestTelemetry_R1_AC2_DisabledLeavesStateUntouched(t *testing.T) {
	// Case 1: absent state/telemetry/ stays absent.
	dirAbsent := t.TempDir()
	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{})}
	var buf bytes.Buffer
	if err := telemetry.ExportPass(context.Background(), dirAbsent, false, opts); err != nil {
		t.Fatal(err)
	}
	if err := telemetry.ExportPass(context.Background(), dirAbsent, true, opts); err != nil {
		t.Fatal(err)
	}
	if err := telemetry.FormatStatus(&buf, dirAbsent, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dirAbsent, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatal("disabled run created state/telemetry/")
	}

	// Case 2: existing state/telemetry/ is byte-identical before and after.
	dirExist := t.TempDir()
	writeSpool(t, dirExist, `{"v":1,"kind":"span","name":"s1","start":100,"end":101}`+"\n")
	stateDir := filepath.Join(dirExist, "state", "telemetry")
	before := snapshotDir(t, stateDir)

	if err := telemetry.ExportPass(context.Background(), dirExist, false, opts); err != nil {
		t.Fatal(err)
	}
	if err := telemetry.ExportPass(context.Background(), dirExist, true, opts); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := telemetry.FormatStatus(&buf, dirExist, opts); err != nil {
		t.Fatal(err)
	}
	after := snapshotDir(t, stateDir)
	if !mapsEqual(before, after) {
		t.Fatalf("state/telemetry changed when disabled:\nbefore=%v\nafter=%v", before, after)
	}
}

func TestTelemetry_R1_AC4_DisabledStatusLine(t *testing.T) {
	dir := t.TempDir()
	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{})}
	var buf bytes.Buffer
	if err := telemetry.FormatStatus(&buf, dir, opts); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "disabled") {
		t.Fatalf("status output = %q, want line containing disabled", out)
	}
}

func TestTelemetry_R1_AC5_SDKDisabledCaseInsensitive(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir, `{"v":1,"kind":"span","name":"s1","start":100,"end":101}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		"OTEL_SDK_DISABLED":           "TRUE",
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatalf("OTEL_SDK_DISABLED=TRUE failed: %v", err)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("got %d requests with OTEL_SDK_DISABLED=TRUE, want 0", len(col.Requests()))
	}
}

func TestTelemetry_R1_AC6_EnvOverridesFactoryEnvEvenWhenEmpty(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col1 := telemetrytest.NewCollector(t)
	col2 := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("OTEL_EXPORTER_OTLP_ENDPOINT="+col1.URL+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeSpool(t, dir, `{"v":1,"kind":"span","name":"s1","start":100,"end":101}`+"\n")

	// Env pointing to col2 beats factory.env pointing to col1.
	opts2 := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col2.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts2); err != nil {
		t.Fatal(err)
	}
	if len(col1.Requests()) != 0 || len(col2.Requests()) != 1 {
		t.Fatalf("col1=%d col2=%d requests, want 0 and 1", len(col1.Requests()), len(col2.Requests()))
	}

	// Explicitly empty env overrides factory.env and disables export.
	appendSpool(t, dir, `{"v":1,"kind":"span","name":"s2","start":102,"end":103}`+"\n")
	optsEmpty := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "",
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, optsEmpty); err != nil {
		t.Fatal(err)
	}
	if len(col1.Requests()) != 0 || len(col2.Requests()) != 1 {
		t.Fatalf("empty env sent requests: col1=%d col2=%d", len(col1.Requests()), len(col2.Requests()))
	}
}

func TestTelemetry_R1_AC7_FactoryEnvFallback(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("OTEL_EXPORTER_OTLP_ENDPOINT="+col.URL+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeSpool(t, dir, `{"v":1,"kind":"span","name":"from-env-file","start":100,"end":101}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	spans := col.Spans()
	if len(spans) != 1 || spans[0]["name"] != "from-env-file" {
		t.Fatalf("spans = %v, want from-env-file", spans)
	}
}

func TestTelemetry_R3_AC7_DerivedSpanIDStableAcrossRetry(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	col.SetStatuses(503, 200)
	dir := t.TempDir()
	writeSpool(t, dir, `{"v":1,"kind":"span","name":"retry-me","start":100,"end":101}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err == nil {
		t.Fatal("expected error on 503")
	}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatalf("retry failed: %v", err)
	}

	spans := col.Spans()
	if len(spans) != 2 {
		t.Fatalf("got %d spans across 503+200, want 2", len(spans))
	}
	if spans[0]["spanId"] != spans[1]["spanId"] {
		t.Fatalf("derived spanId drifted: %v vs %v", spans[0]["spanId"], spans[1]["spanId"])
	}
}

func TestTelemetry_R3_AC9_SpoolSpanDefaultParentAndScope(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir,
		`{"v":1,"kind":"span","name":"item-span","item":"A","start":100,"end":101}`+"\n"+
			`{"v":1,"kind":"span","name":"round-span","start":102,"end":103}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}

	realDir, _ := filepath.EvalSymlinks(dir)
	rid := independentSHA("walden-agentic-factory/round\x00"+realDir+"\x00", 16)
	wantItemParent := independentSHA("factory.item\x00"+rid+"\x00A", 16)
	wantRoundParent := independentSHA("round.span\x00"+rid, 16)

	spans := col.Spans()
	if len(spans) != 2 {
		t.Fatalf("got %d spans, want 2", len(spans))
	}
	if spans[0]["parentSpanId"] != wantItemParent {
		t.Fatalf("item span parentSpanId = %v, want %s", spans[0]["parentSpanId"], wantItemParent)
	}
	if telemetrytest.AttrMap(spans[0]["attributes"])["factory.scope"]["stringValue"] != "item" {
		t.Fatalf("item span factory.scope = %#v, want item", spans[0]["attributes"])
	}
	if spans[1]["parentSpanId"] != wantRoundParent {
		t.Fatalf("round span parentSpanId = %v, want %s", spans[1]["parentSpanId"], wantRoundParent)
	}
	if telemetrytest.AttrMap(spans[1]["attributes"])["factory.scope"]["stringValue"] != "round" {
		t.Fatalf("round span factory.scope = %#v, want round", spans[1]["attributes"])
	}
}

func TestTelemetry_R5_AC1_IncrementalCursorReadsOnlyNewLines(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir,
		`{"kind":"span","name":"s1","start":1,"end":2}`+"\n"+
			`{"kind":"span","name":"s2","start":2,"end":3}`+"\n"+
			`{"kind":"span","name":"s3","start":3,"end":4}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	if len(col.Spans()) != 3 {
		t.Fatalf("pass 1 sent %d spans, want 3", len(col.Spans()))
	}

	col.Reset()
	appendSpool(t, dir,
		`{"kind":"span","name":"s4","start":4,"end":5}`+"\n"+
			`{"kind":"span","name":"s5","start":5,"end":6}`+"\n"+
			`{"kind":"span","name":"s6","start":6,"end":7}`+"\n")
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	spans := col.Spans()
	if len(spans) != 3 || spans[0]["name"] != "s4" || spans[1]["name"] != "s5" || spans[2]["name"] != "s6" {
		t.Fatalf("pass 2 spans = %v, want [s4, s5, s6]", spans)
	}
}

func TestTelemetry_R5_AC6_PartialTrailingLineHeldBack(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	line1 := `{"kind":"span","name":"complete","start":1,"end":2}` + "\n"
	line2NoNL := `{"kind":"span","name":"partial","start":2,"end":3}`
	writeSpool(t, dir, line1+line2NoNL)

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	if len(col.Spans()) != 1 || col.Spans()[0]["name"] != "complete" {
		t.Fatalf("pass 1 spans = %v, want [complete]", col.Spans())
	}
	cursors, err := telemetry.LoadCursors(filepath.Join(dir, "state", "telemetry"), false)
	if err != nil {
		t.Fatal(err)
	}
	if cursors.Sources["events.jsonl"].Offset != int64(len(line1)) {
		t.Fatalf("offset = %d, want %d", cursors.Sources["events.jsonl"].Offset, len(line1))
	}

	col.Reset()
	appendSpool(t, dir, "\n")
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	if len(col.Spans()) != 1 || col.Spans()[0]["name"] != "partial" {
		t.Fatalf("pass 2 spans = %v, want [partial]", col.Spans())
	}
}

func TestTelemetry_R5_AC7_InvalidLinesSkippedAndCursorAdvances(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir,
		`{"kind":"span","name":"good1","start":1,"end":2}`+"\n"+
			`not json at all`+"\n"+
			`{"kind":"mystery","name":"x","time":1}`+"\n"+
			`{"v":2,"kind":"span","name":"v2","start":1,"end":2}`+"\n"+
			`{"kind":"span","name":"backwards","start":5,"end":2}`+"\n"+
			`{"kind":"span","name":"good2","start":3,"end":4}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	spans := col.Spans()
	if len(spans) != 2 || spans[0]["name"] != "good1" || spans[1]["name"] != "good2" {
		t.Fatalf("pass 1 spans = %v, want [good1, good2]", spans)
	}

	col.Reset()
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("pass 2 sent %d requests, want 0", len(col.Requests()))
	}
}

func TestTelemetry_R5_AC8_MissingSpoolSucceedsWithZeroRequests(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatalf("missing spool export failed: %v", err)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("missing spool sent %d requests, want 0", len(col.Requests()))
	}
}

func TestTelemetry_R5_AC9_ShorterSpoolResetsOffsetAndIncrementsGeneration(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir,
		`{"kind":"span","name":"long-first-record-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","start":1,"end":2}`+"\n"+
			`{"kind":"span","name":"long-second-record-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","start":2,"end":3}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}

	col.Reset()
	writeSpool(t, dir, `{"kind":"span","name":"new","start":10,"end":11}`+"\n")
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	spans := col.Spans()
	if len(spans) != 1 || spans[0]["name"] != "new" {
		t.Fatalf("after truncation got spans=%v, want [new]", spans)
	}
	cursors, err := telemetry.LoadCursors(filepath.Join(dir, "state", "telemetry"), false)
	if err != nil {
		t.Fatal(err)
	}
	if cursors.Sources["events.jsonl"].Generation != 1 {
		t.Fatalf("generation = %d, want 1", cursors.Sources["events.jsonl"].Generation)
	}
}

func TestTelemetry_R5_AC10_BatchingOver2000Records(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	var b strings.Builder
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&b, `{"kind":"span","name":"s%d","start":%d,"end":%d}`+"\n", i, 1000+i, 1001+i)
	}
	writeSpool(t, dir, b.String())

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	if len(col.Spans()) != 2000 {
		t.Fatalf("got %d spans, want 2000", len(col.Spans()))
	}
	if len(col.Requests()) != 4 {
		t.Fatalf("got %d trace requests, want 4 batches of 500", len(col.Requests()))
	}
}

func TestTelemetry_R5_AC11_DerivedLockHistograms(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	// wait_ms values: 500 (0.5s -> bucket 1), 1000 (1.0s exact boundary -> bucket 1, <=1), 2000 (2.0s -> bucket 2).
	// hold_ms values: 2000 (2.0s -> bucket 2), 6000 (6.0s -> bucket 3).
	writeSpool(t, dir,
		`{"kind":"span","name":"lock.run","item":"A","start":100,"end":105,"attrs":{"lock.resource":"wf-suite","lock.outcome":"ok","agent.name":"impl","wait_ms":500,"hold_ms":2000}}`+"\n"+
			`{"kind":"span","name":"lock.run","item":"A","start":110,"end":118,"attrs":{"lock.resource":"wf-suite","lock.outcome":"ok","agent.name":"impl","wait_ms":1000,"hold_ms":6000}}`+"\n"+
			`{"kind":"span","name":"lock.run","item":"A","start":120,"end":122,"attrs":{"lock.resource":"wf-suite","lock.outcome":"ok","agent.name":"impl","wait_ms":2000}}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}

	byName := map[string]map[string]any{}
	for _, m := range col.Metrics() {
		byName[m["name"].(string)] = m
	}

	waitM := byName["factory.lock.wait.duration"]
	heldM := byName["factory.lock.held.duration"]
	if waitM == nil || heldM == nil {
		t.Fatalf("missing lock histograms: got %v", byName)
	}
	if waitM["unit"] != "s" || heldM["unit"] != "s" {
		t.Fatalf("units = (%v, %v), want (s, s)", waitM["unit"], heldM["unit"])
	}

	wantBounds := `[0.1,1,5,15,30,60,120,300,600,900,1800,3600]`
	wantWaitBuckets := `["0","2","1","0","0","0","0","0","0","0","0","0","0"]`
	wantHeldBuckets := `["0","0","1","1","0","0","0","0","0","0","0","0","0"]`

	waitHist := waitM["histogram"].(map[string]any)
	if waitHist["aggregationTemporality"].(json.Number).String() != "1" {
		t.Fatalf("wait temporality = %v, want 1", waitHist["aggregationTemporality"])
	}
	waitDP := waitHist["dataPoints"].([]any)[0].(map[string]any)
	if waitDP["count"] != "3" || waitDP["sum"].(json.Number).String() != "3.5" ||
		waitDP["min"].(json.Number).String() != "0.5" || waitDP["max"].(json.Number).String() != "2" {
		t.Fatalf("wait dp count/sum/min/max = (%v, %v, %v, %v), want (3, 3.5, 0.5, 2)",
			waitDP["count"], waitDP["sum"], waitDP["min"], waitDP["max"])
	}
	gotWaitBounds, _ := json.Marshal(waitDP["explicitBounds"])
	if string(gotWaitBounds) != wantBounds {
		t.Fatalf("wait explicitBounds = %s, want %s", gotWaitBounds, wantBounds)
	}
	gotWaitBuckets, _ := json.Marshal(waitDP["bucketCounts"])
	if string(gotWaitBuckets) != wantWaitBuckets {
		t.Fatalf("wait bucketCounts = %s, want %s", gotWaitBuckets, wantWaitBuckets)
	}
	waitAttrs := telemetrytest.AttrMap(waitDP["attributes"])
	if waitAttrs["lock.resource"]["stringValue"] != "wf-suite" ||
		waitAttrs["lock.outcome"]["stringValue"] != "ok" ||
		waitAttrs["factory.item.id"]["stringValue"] != "A" ||
		waitAttrs["agent.name"]["stringValue"] != "impl" {
		t.Fatalf("wait attrs = %#v", waitAttrs)
	}

	heldHist := heldM["histogram"].(map[string]any)
	heldDP := heldHist["dataPoints"].([]any)[0].(map[string]any)
	if heldDP["count"] != "2" || heldDP["sum"].(json.Number).String() != "8" ||
		heldDP["min"].(json.Number).String() != "2" || heldDP["max"].(json.Number).String() != "6" {
		t.Fatalf("held dp count/sum/min/max = (%v, %v, %v, %v), want (2, 8, 2, 6)",
			heldDP["count"], heldDP["sum"], heldDP["min"], heldDP["max"])
	}
	gotHeldBounds, _ := json.Marshal(heldDP["explicitBounds"])
	if string(gotHeldBounds) != wantBounds {
		t.Fatalf("held explicitBounds = %s, want %s", gotHeldBounds, wantBounds)
	}
	gotHeldBuckets, _ := json.Marshal(heldDP["bucketCounts"])
	if string(gotHeldBuckets) != wantHeldBuckets {
		t.Fatalf("held bucketCounts = %s, want %s", gotHeldBuckets, wantHeldBuckets)
	}
}

func TestTelemetry_R5_AC12_DerivedCodeCounters(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir,
		`{"kind":"log","item":"A","time":100,"body":"commit 1","attrs":{"event.name":"factory.git.commit","agent.name":"impl","factory.git.lines_added":10,"factory.git.lines_deleted":3,"factory.git.files_changed":2}}`+"\n"+
			`{"kind":"log","item":"A","time":105,"body":"commit 2","attrs":{"event.name":"factory.git.commit","agent.name":"impl","factory.git.lines_added":25,"factory.git.lines_deleted":7,"factory.git.files_changed":4}}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}

	byName := map[string]map[string]any{}
	for _, m := range col.Metrics() {
		byName[m["name"].(string)] = m
	}

	checks := []struct {
		name, unit, want string
	}{
		{"factory.code.lines_added", "{line}", "35"},
		{"factory.code.lines_deleted", "{line}", "10"},
		{"factory.code.files_changed", "{file}", "6"},
	}
	for _, tc := range checks {
		m := byName[tc.name]
		if m == nil {
			t.Fatalf("missing metric %s", tc.name)
		}
		if m["unit"] != tc.unit {
			t.Fatalf("%s unit = %v, want %s", tc.name, m["unit"], tc.unit)
		}
		sum := m["sum"].(map[string]any)
		if sum["aggregationTemporality"].(json.Number).String() != "1" || sum["isMonotonic"] != true {
			t.Fatalf("%s sum header = %#v", tc.name, sum)
		}
		dp := sum["dataPoints"].([]any)[0].(map[string]any)
		if dp["asInt"] != tc.want {
			t.Fatalf("%s asInt = %v, want %s", tc.name, dp["asInt"], tc.want)
		}
		if telemetrytest.AttrMap(dp["attributes"])["factory.item.id"]["stringValue"] != "A" {
			t.Fatalf("%s attrs missing factory.item.id=A: %#v", tc.name, dp["attributes"])
		}
	}
}

func TestTelemetry_R5_AC13_DerivedSeriesContinuityAnd503Safety(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	line1 := `{"kind":"span","name":"lock.run","item":"A","start":100,"end":101,"attrs":{"lock.resource":"wf-suite","lock.outcome":"ok","wait_ms":100}}` + "\n"
	writeSpool(t, dir, line1)

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}

	// Traces succeeds (200), metrics fails (503): series must remain empty in cursors.json.
	col.SetStatuses(200, 503)
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err == nil {
		t.Fatal("expected error when metrics returned 503")
	}
	cAfterFail, err := telemetry.LoadCursors(filepath.Join(dir, "state", "telemetry"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cAfterFail.Series) != 0 {
		t.Fatalf("series mutated on 503: %v", cAfterFail.Series)
	}

	// Batch 1 accepted (traces 200, metrics 200).
	col.Reset()
	col.SetStatuses(200, 200)
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatalf("batch 1 failed: %v", err)
	}
	m1 := col.Metrics()[0]["histogram"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
	end1 := m1["timeUnixNano"].(string)

	// Batch 2 for the same lock series (even with identical/earlier timestamps must start at end1 and end >= start + 1ms).
	col.Reset()
	appendSpool(t, dir, `{"kind":"span","name":"lock.run","item":"A","start":101,"end":101,"attrs":{"lock.resource":"wf-suite","lock.outcome":"ok","wait_ms":200}}`+"\n")
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatalf("batch 2 failed: %v", err)
	}
	m2 := col.Metrics()[0]["histogram"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
	start2 := m2["startTimeUnixNano"].(string)
	end2 := m2["timeUnixNano"].(string)
	if start2 != end1 {
		t.Fatalf("point 2 startTimeUnixNano = %s, want point 1 timeUnixNano %s", start2, end1)
	}
	if !(end2 > start2) {
		t.Fatalf("point 2 timeUnixNano %s is not strictly after startTimeUnixNano %s", end2, start2)
	}
}

func TestTelemetry_R6_AC1_CursorAdvancesToSpoolSizeOn2xx(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	spoolPath := writeSpool(t, dir, `{"kind":"span","name":"s1","start":10,"end":11}`+"\n")
	info, err := os.Stat(spoolPath)
	if err != nil {
		t.Fatal(err)
	}

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	c, err := telemetry.LoadCursors(filepath.Join(dir, "state", "telemetry"), false)
	if err != nil {
		t.Fatal(err)
	}
	if c.Sources["events.jsonl"].Offset != info.Size() {
		t.Fatalf("cursor offset = %d, want spool size %d", c.Sources["events.jsonl"].Offset, info.Size())
	}
}

func TestTelemetry_R6_AC2_CursorUnchangedOn503AndClosedPort(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir, `{"kind":"span","name":"hold-cursor","start":10,"end":11}`+"\n")

	// 1. 503 failure
	col.SetStatuses(503)
	opts503 := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts503); err == nil {
		t.Fatal("expected error on 503")
	}
	c1, _ := telemetry.LoadCursors(filepath.Join(dir, "state", "telemetry"), false)
	if c1.Sources["events.jsonl"].Offset != 0 {
		t.Fatalf("offset moved on 503: %d", c1.Sources["events.jsonl"].Offset)
	}

	// 2. Closed port failure
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()
	optsClosed := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://" + closedAddr,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, optsClosed); err == nil {
		t.Fatal("expected error on closed port")
	}
	c2, _ := telemetry.LoadCursors(filepath.Join(dir, "state", "telemetry"), false)
	if c2.Sources["events.jsonl"].Offset != 0 {
		t.Fatalf("offset moved on closed port: %d", c2.Sources["events.jsonl"].Offset)
	}

	// 3. Succeeds on 200 and delivers the same record
	col.Reset()
	col.SetStatuses(200)
	if err := telemetry.ExportPass(context.Background(), dir, false, opts503); err != nil {
		t.Fatalf("recovery export failed: %v", err)
	}
	if len(col.Spans()) != 1 || col.Spans()[0]["name"] != "hold-cursor" {
		t.Fatalf("recovery spans = %v, want [hold-cursor]", col.Spans())
	}
}

func TestTelemetry_R6_AC3_ResumesWithZeroRequestsWhenIdle(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir, `{"kind":"span","name":"once","start":10,"end":11}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	col.Reset()
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("idle second pass sent %d requests, want 0", len(col.Requests()))
	}
}

func TestTelemetry_R6_AC4_CorruptCursorsRenamedToBad(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir, `{"kind":"span","name":"recovered","start":10,"end":11}`+"\n")
	stateDir := filepath.Join(dir, "state", "telemetry")
	const junk = "not json at all"
	if err := os.WriteFile(filepath.Join(stateDir, "cursors.json"), []byte(junk), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatalf("export with corrupt cursors.json failed: %v", err)
	}
	if len(col.Spans()) != 1 || col.Spans()[0]["name"] != "recovered" {
		t.Fatalf("spans = %v, want [recovered]", col.Spans())
	}
	badRaw, err := os.ReadFile(filepath.Join(stateDir, "cursors.json.bad"))
	if err != nil {
		t.Fatalf("cursors.json.bad missing: %v", err)
	}
	if string(badRaw) != junk {
		t.Fatalf("cursors.json.bad = %q, want %q", badRaw, junk)
	}
	c, err := telemetry.LoadCursors(stateDir, false)
	if err != nil || c.Sources["events.jsonl"].Offset == 0 {
		t.Fatalf("new cursors.json invalid: err=%v cursors=%+v", err, c)
	}
}

func TestTelemetry_R6_AC5_ConcurrentExportPassSerializedByLock(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	col.SetBlock(started, release)

	dir := t.TempDir()
	writeSpool(t, dir,
		`{"kind":"span","name":"c1","start":10,"end":11}`+"\n"+
			`{"kind":"span","name":"c2","start":11,"end":12}`+"\n")

	envLookup := makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})

	p2BeforeLock := make(chan struct{})
	p2AfterLock := make(chan struct{})

	var wg sync.WaitGroup
	var err1, err2 error
	wg.Add(1)
	go func() {
		defer wg.Done()
		err1 = telemetry.ExportPass(context.Background(), dir, false, telemetry.Options{
			LookupEnv: envLookup,
		})
	}()

	// Wait until pass 1 is inside the HTTP post (holding export.lock).
	<-started

	// Launch pass 2 and confirm it reaches BeforeLock while pass 1 still holds the lock,
	// and does NOT reach AfterLock until release is closed.
	wg.Add(1)
	go func() {
		defer wg.Done()
		err2 = telemetry.ExportPass(context.Background(), dir, false, telemetry.Options{
			LookupEnv:  envLookup,
			BeforeLock: func() { close(p2BeforeLock) },
			AfterLock:  func() { close(p2AfterLock) },
		})
	}()

	<-p2BeforeLock
	select {
	case <-p2AfterLock:
		t.Fatal("pass 2 acquired export.lock while pass 1 still held it")
	default:
	}

	close(release)
	wg.Wait()
	<-p2AfterLock

	if err1 != nil || err2 != nil {
		t.Fatalf("concurrent passes failed: err1=%v err2=%v", err1, err2)
	}
	spans := col.Spans()
	if len(spans) != 2 {
		t.Fatalf("received %d spans across two concurrent passes, want 2 (sent exactly once)", len(spans))
	}
}

func TestTelemetry_R7_AC13_FinalExportsRootsOnce(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	writeSpool(t, dir,
		`{"kind":"span","name":"work1","item":"A","start":1000,"end":1005}`+"\n"+
			`{"kind":"span","name":"work2","item":"A","start":1002,"end":1010}`+"\n")

	fixedNow := time.Unix(2000, 0)
	opts := telemetry.Options{
		LookupEnv: makeEnvLookup(map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		}),
		Now: func() time.Time { return fixedNow },
	}
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatal(err)
	}
	col.Reset()

	// First --final emits factory.item (for A, linked to factory.round) and factory.round.
	if err := telemetry.ExportPass(context.Background(), dir, true, opts); err != nil {
		t.Fatal(err)
	}
	spans := col.Spans()
	if len(spans) != 2 {
		t.Fatalf("first --final emitted %d spans, want 2 (factory.item + factory.round)", len(spans))
	}
	realDir, _ := filepath.EvalSymlinks(dir)
	rid := independentSHA("walden-agentic-factory/round\x00"+realDir+"\x00", 16)
	wantRoundTrace := independentSHA("trace\x00"+rid, 32)
	wantRoundSpan := independentSHA("round.span\x00"+rid, 16)

	itemSpan := spans[0]
	roundSpan := spans[1]
	if itemSpan["name"] != "factory.item" ||
		itemSpan["startTimeUnixNano"] != "1000000000000" ||
		itemSpan["endTimeUnixNano"] != "1010000000000" {
		t.Fatalf("item root = %#v", itemSpan)
	}
	itemAttrs := telemetrytest.AttrMap(itemSpan["attributes"])
	if itemAttrs["factory.item.id"]["stringValue"] != "A" || itemAttrs["factory.scope"]["stringValue"] != "item" {
		t.Fatalf("item root attrs = %#v", itemAttrs)
	}
	links := itemSpan["links"].([]any)
	link0 := links[0].(map[string]any)
	if link0["traceId"] != wantRoundTrace || link0["spanId"] != wantRoundSpan {
		t.Fatalf("item root link = %#v, want (%s, %s)", link0, wantRoundTrace, wantRoundSpan)
	}

	if roundSpan["name"] != "factory.round" ||
		roundSpan["spanId"] != wantRoundSpan ||
		roundSpan["startTimeUnixNano"] != "1000000000000" ||
		roundSpan["endTimeUnixNano"] != "1010000000000" {
		t.Fatalf("round root = %#v", roundSpan)
	}
	if telemetrytest.AttrMap(roundSpan["attributes"])["factory.scope"]["stringValue"] != "round" {
		t.Fatalf("round root attrs = %#v", roundSpan["attributes"])
	}

	// Second --final must emit nothing.
	col.Reset()
	if err := telemetry.ExportPass(context.Background(), dir, true, opts); err != nil {
		t.Fatal(err)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("second --final sent %d requests, want 0", len(col.Requests()))
	}

	// Empty-factory --final must emit factory.round using injected Options.Now.
	col.Reset()
	emptyDir := t.TempDir()
	emptyNow := time.Unix(1764843000, 123456789)
	emptyOpts := telemetry.Options{
		LookupEnv: makeEnvLookup(map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		}),
		Now: func() time.Time { return emptyNow },
	}
	if err := telemetry.ExportPass(context.Background(), emptyDir, true, emptyOpts); err != nil {
		t.Fatalf("empty --final failed: %v", err)
	}
	emptySpans := col.Spans()
	if len(emptySpans) != 1 || emptySpans[0]["name"] != "factory.round" {
		t.Fatalf("empty --final spans = %v, want single factory.round", emptySpans)
	}
	if emptySpans[0]["startTimeUnixNano"] != "1764843000123456789" ||
		emptySpans[0]["endTimeUnixNano"] != "1764843000123456789" {
		t.Fatalf("empty --final factory.round times = (%v, %v), want injected Now 1764843000123456789",
			emptySpans[0]["startTimeUnixNano"], emptySpans[0]["endTimeUnixNano"])
	}
}

type funcSource struct {
	name  string
	order int
	fn    func(ctx context.Context, pass *telemetry.ExportContext, final bool) error
}

func (f funcSource) Name() string { return f.name }
func (f funcSource) Order() int   { return f.order }
func (f funcSource) Export(ctx context.Context, pass *telemetry.ExportContext, final bool) error {
	return f.fn(ctx, pass, final)
}

func TestTelemetry_ExportContext_Contract(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	// 1. PostRecords BatchBytes splitting: 70 spans each carrying a 65536-byte content string
	//    (~4.58 MiB > BatchBytes 4 MiB, < BatchRecords 500) must split into > 1 /v1/traces request.
	bigContent := strings.Repeat("c", telemetry.MaxText)
	batchRecs := make([]telemetry.Record, 70)
	for i := range batchRecs {
		batchRecs[i] = telemetry.Record{
			Kind:      "span",
			Name:      fmt.Sprintf("chunk-%d", i),
			Item:      "A",
			StartNano: uint64(1000 + i),
			EndNano:   uint64(2000 + i),
			Content:   map[string]any{"body": bigContent},
		}
	}

	chatRec := telemetry.Record{
		Kind:      "span",
		Name:      "gen_ai.chat",
		Item:      "A",
		StartNano: 1000_000_000,
		EndNano:   2000_000_000,
		Attrs: map[string]any{
			"gen_ai.operation.name":      "chat",
			"gen_ai.provider.name":       "anthropic",
			"gen_ai.request.model":       "claude",
			"agent.name":                 "impl",
			"gen_ai.usage.input_tokens":  100,
			"factory.cost.estimated_usd": 0.1,
		},
	}
	costRec := telemetry.CostRecord("impl", "A", 3000_000_000, 0.2)

	lockRec := telemetry.Record{
		Kind:      "span",
		Name:      "lock.run",
		Item:      "A",
		StartNano: 4000_000_000,
		EndNano:   5000_000_000,
		Attrs: map[string]any{
			"lock.resource": "wf-suite",
			"lock.outcome":  "ok",
			"wait_ms":       500,
		},
	}

	envOpts := func(src telemetry.Source) telemetry.Options {
		return telemetry.Options{
			LookupEnv: makeEnvLookup(map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
				"FACTORY_OTEL_CAPTURE":        "full",
			}),
			Sources: []telemetry.Source{src},
		}
	}

	// Pass 1: PostRecords splits > 4 MiB across multiple requests.
	err := telemetry.ExportPass(context.Background(), dir, false, envOpts(funcSource{
		name: "post-records", order: 10,
		fn: func(ctx context.Context, pass *telemetry.ExportContext, final bool) error {
			return pass.PostRecords(ctx, batchRecs, 0)
		},
	}))
	if err != nil {
		t.Fatalf("PostRecords pass failed: %v", err)
	}
	if len(col.Requests()) < 2 {
		t.Fatalf("PostRecords sent %d requests for >4 MiB content, want >= 2 (BatchBytes split)", len(col.Requests()))
	}
	if len(col.Spans()) != len(batchRecs) {
		t.Fatalf("PostRecords delivered %d spans, want %d", len(col.Spans()), len(batchRecs))
	}

	// Pass 2: PostResponseMetrics on 503 fails and leaves Cursors.Series empty; on 200 updates Series.
	col.Reset()
	col.SetStatuses(503)
	err = telemetry.ExportPass(context.Background(), dir, false, envOpts(funcSource{
		name: "resp-metrics-fail", order: 20,
		fn: func(ctx context.Context, pass *telemetry.ExportContext, final bool) error {
			e := pass.PostResponseMetrics(ctx, []telemetry.Record{chatRec}, &costRec)
			if len(pass.Cursors.Series) != 0 {
				t.Errorf("PostResponseMetrics mutated Series on 503: %v", pass.Cursors.Series)
			}
			return e
		},
	}))
	if err == nil {
		t.Fatal("expected PostResponseMetrics error on 503")
	}

	col.Reset()
	col.SetStatuses(200)
	var seriesAfterResp int
	err = telemetry.ExportPass(context.Background(), dir, false, envOpts(funcSource{
		name: "resp-metrics-ok", order: 20,
		fn: func(ctx context.Context, pass *telemetry.ExportContext, final bool) error {
			if err := pass.PostResponseMetrics(ctx, []telemetry.Record{chatRec}, &costRec); err != nil {
				return err
			}
			seriesAfterResp = len(pass.Cursors.Series)
			return pass.SaveCursors()
		},
	}))
	if err != nil {
		t.Fatalf("PostResponseMetrics 200 failed: %v", err)
	}
	if seriesAfterResp == 0 || len(col.Metrics()) != 3 {
		t.Fatalf("PostResponseMetrics: series=%d metrics=%d, want >0 and 3", seriesAfterResp, len(col.Metrics()))
	}

	// Pass 3: PostDerivedMetrics on 503 leaves Cursors.Series unchanged; on 200 updates Series;
	//         plus WidenTree, KeepDispatches (dedup + MaxDispatches cap), and SaveCursors.
	col.Reset()
	col.SetStatuses(503)
	err = telemetry.ExportPass(context.Background(), dir, false, envOpts(funcSource{
		name: "derived-fail", order: 15,
		fn: func(ctx context.Context, pass *telemetry.ExportContext, final bool) error {
			before := len(pass.Cursors.Series)
			e := pass.PostDerivedMetrics(ctx, []telemetry.Record{lockRec})
			if len(pass.Cursors.Series) != before {
				t.Errorf("PostDerivedMetrics mutated Series on 503: before=%d after=%d", before, len(pass.Cursors.Series))
			}
			return e
		},
	}))
	if err == nil {
		t.Fatal("expected PostDerivedMetrics error on 503")
	}

	col.Reset()
	col.SetStatuses(200)
	err = telemetry.ExportPass(context.Background(), dir, false, envOpts(funcSource{
		name: "derived-tree-dispatches", order: 15,
		fn: func(ctx context.Context, pass *telemetry.ExportContext, final bool) error {
			before := len(pass.Cursors.Series)
			if err := pass.PostDerivedMetrics(ctx, []telemetry.Record{lockRec}); err != nil {
				return err
			}
			if len(pass.Cursors.Series) <= before {
				t.Errorf("PostDerivedMetrics did not add series entry on 200")
			}
			pass.WidenTree([]telemetry.Record{lockRec})

			// Feed MaxDispatches+10 unique dispatches plus a duplicate of the last entry
			// so dedup is asserted inside the retained newest-1024 window (not evicted by trimming).
			dispatches := make([]telemetry.Dispatch, 0, telemetry.MaxDispatches+11)
			dispatches = append(dispatches, telemetry.Dispatch{
				Agent:     "agent-0",
				Digest:    "",
				StartNano: 100,
				EndNano:   200,
				TraceID:   "0123456789abcdef0123456789abcdef",
				SpanID:    "0123456789abcdef",
			})
			for i := 1; i < telemetry.MaxDispatches+10; i++ {
				dispatches = append(dispatches, telemetry.Dispatch{
					Agent:     fmt.Sprintf("agent-%d", i),
					Digest:    "fedcba9876543210",
					StartNano: uint64(100 + i),
					EndNano:   uint64(200 + i),
					TraceID:   "0123456789abcdef0123456789abcdef",
					SpanID:    "0123456789abcdef",
				})
			}
			// Duplicate the newest dispatch so broken dedup leaves a duplicate inside the retained window.
			dispatches = append(dispatches, dispatches[len(dispatches)-1])
			pass.KeepDispatches(dispatches)
			return pass.SaveCursors()
		},
	}))
	if err != nil {
		t.Fatalf("derived/tree/dispatches pass failed: %v", err)
	}
	if len(col.Metrics()) != 1 || col.Metrics()[0]["name"] != "factory.lock.wait.duration" {
		t.Fatalf("PostDerivedMetrics got %v, want factory.lock.wait.duration", col.Metrics())
	}

	saved, err := telemetry.LoadCursors(filepath.Join(dir, "state", "telemetry"), false)
	if err != nil {
		t.Fatalf("reload cursors: %v", err)
	}
	if ext, ok := saved.Tree.Extents["A"]; !ok || ext != [2]uint64{4000_000_000, 5000_000_000} {
		t.Fatalf("WidenTree extent A = %v (ok=%v), want [4000000000, 5000000000]", ext, ok)
	}
	if len(saved.Tree.Dispatches) != telemetry.MaxDispatches {
		t.Fatalf("dispatches len = %d, want MaxDispatches %d", len(saved.Tree.Dispatches), telemetry.MaxDispatches)
	}
	wantLast := fmt.Sprintf("agent-%d", telemetry.MaxDispatches+9)
	wantPrev := fmt.Sprintf("agent-%d", telemetry.MaxDispatches+8)
	if saved.Tree.Dispatches[0].Agent != "agent-10" ||
		saved.Tree.Dispatches[telemetry.MaxDispatches-2].Agent != wantPrev ||
		saved.Tree.Dispatches[telemetry.MaxDispatches-1].Agent != wantLast {
		t.Fatalf("dispatches dedup/cap failed: first=%q prev=%q last=%q (want agent-10, %s, %s)",
			saved.Tree.Dispatches[0].Agent,
			saved.Tree.Dispatches[telemetry.MaxDispatches-2].Agent,
			saved.Tree.Dispatches[telemetry.MaxDispatches-1].Agent,
			wantPrev, wantLast)
	}
}

func TestTelemetry_R7_AC14_FinalPersistsAcrossFailure(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	col.SetStatuses(503)
	dir := t.TempDir()
	writeSpool(t, dir, `{"kind":"span","name":"work","item":"A","start":500,"end":505}`+"\n")

	opts := telemetry.Options{LookupEnv: makeEnvLookup(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	})}
	if err := telemetry.ExportPass(context.Background(), dir, true, opts); err == nil {
		t.Fatal("expected error on 503 during --final")
	}

	cFail, err := telemetry.LoadCursors(filepath.Join(dir, "state", "telemetry"), false)
	if err != nil {
		t.Fatal(err)
	}
	if !cFail.Tree.Final || cFail.Tree.RootsSent {
		t.Fatalf("after failed --final: tree=%+v, want Final=true RootsSent=false", cFail.Tree)
	}

	// Subsequent non-final export completes finalization and clears Tree.Final.
	col.Reset()
	col.SetStatuses(200, 200)
	if err := telemetry.ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatalf("follow-up non-final export failed: %v", err)
	}
	names := make([]string, 0, len(col.Spans()))
	for _, s := range col.Spans() {
		names = append(names, s["name"].(string))
	}
	if len(names) != 3 || names[0] != "work" || names[1] != "factory.item" || names[2] != "factory.round" {
		t.Fatalf("follow-up spans = %v, want [work, factory.item, factory.round]", names)
	}

	cDone, err := telemetry.LoadCursors(filepath.Join(dir, "state", "telemetry"), false)
	if err != nil {
		t.Fatal(err)
	}
	if cDone.Tree.Final || !cDone.Tree.RootsSent {
		t.Fatalf("after completed finalization: tree=%+v, want Final=false RootsSent=true", cDone.Tree)
	}
}
