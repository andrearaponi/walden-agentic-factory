package lifecycle

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func makeExportContext(t *testing.T, e *lcTestEnv) *telemetry.ExportContext {
	t.Helper()
	settings := telemetry.ReadSettings(e.factory, e.opts())
	cfg := telemetry.NewConfig(e.factory, settings, e.opts())
	stateDir := filepath.Join(cfg.Factory, "state", "telemetry")
	if err := telemetry.EnsureState(stateDir); err != nil {
		t.Fatal(err)
	}
	cur, err := telemetry.LoadCursors(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	return &telemetry.ExportContext{
		Config:   cfg,
		Cursors:  cur,
		Options:  e.opts(),
		StateDir: stateDir,
	}
}

func makePiChatRecord(item, agent, model string, startNano, endNano uint64, inp, out, cr, cw int64, cost *float64) telemetry.Record {
	attrs := map[string]any{
		"gen_ai.operation.name":                    "chat",
		"gen_ai.provider.name":                     "pi",
		"gen_ai.request.model":                     model,
		"gen_ai.usage.input_tokens":                inp + cr + cw,
		"gen_ai.usage.output_tokens":               out,
		"gen_ai.usage.cache_read.input_tokens":     cr,
		"gen_ai.usage.cache_creation.input_tokens": cw,
		"factory.scope":                            "round",
	}
	if agent != "" {
		attrs["agent.name"] = agent
	}
	if item != "" {
		attrs["factory.item.id"] = item
		attrs["factory.scope"] = "item"
	}
	if cost != nil {
		attrs["factory.cost.estimated_usd"] = *cost
	}
	return telemetry.Record{
		Kind:      "span",
		Name:      "gen_ai.chat",
		Item:      item,
		StartNano: startNano,
		EndNano:   endNano,
		Attrs:     attrs,
	}
}

type histPoint struct {
	Unit          string
	Temporality   int
	Count         string
	Sum           float64
	Bounds        []float64
	Buckets       []string
	Attrs         map[string]string
	StartTimeNano uint64
	TimeUnixNano  uint64
}

func histogramPoints(t *testing.T, metrics []map[string]any, name string) []histPoint {
	t.Helper()
	var out []histPoint
	for _, m := range metrics {
		if m["name"] != name {
			continue
		}
		unit, _ := m["unit"].(string)
		h, _ := m["histogram"].(map[string]any)
		if h == nil {
			continue
		}
		temp := int(jsonNumToInt64(h["aggregationTemporality"]))
		dps, _ := h["dataPoints"].([]any)
		for _, rawDP := range dps {
			dp, _ := rawDP.(map[string]any)
			hp := histPoint{
				Unit:        unit,
				Temporality: temp,
				Count:       dp["count"].(string),
				Sum:         jsonNumToFloat64(dp["sum"]),
				Attrs:       map[string]string{},
			}
			hp.StartTimeNano, _ = strconv.ParseUint(dp["startTimeUnixNano"].(string), 10, 64)
			hp.TimeUnixNano, _ = strconv.ParseUint(dp["timeUnixNano"].(string), 10, 64)
			if rawB, ok := dp["explicitBounds"].([]any); ok {
				for _, b := range rawB {
					hp.Bounds = append(hp.Bounds, jsonNumToFloat64(b))
				}
			}
			if rawC, ok := dp["bucketCounts"].([]any); ok {
				for _, c := range rawC {
					hp.Buckets = append(hp.Buckets, c.(string))
				}
			}
			for k, v := range telemetrytest.AttrMap(dp["attributes"]) {
				if sv, ok := v["stringValue"].(string); ok {
					hp.Attrs[k] = sv
				}
			}
			out = append(out, hp)
		}
	}
	return out
}

type sumPoint struct {
	Unit          string
	Temporality   int
	IsMonotonic   bool
	AsDouble      *float64
	Attrs         map[string]string
	StartTimeNano uint64
	TimeUnixNano  uint64
}

func sumPoints(t *testing.T, metrics []map[string]any, name string) []sumPoint {
	t.Helper()
	var out []sumPoint
	for _, m := range metrics {
		if m["name"] != name {
			continue
		}
		unit, _ := m["unit"].(string)
		sm, _ := m["sum"].(map[string]any)
		if sm == nil {
			continue
		}
		temp := int(jsonNumToInt64(sm["aggregationTemporality"]))
		mono, _ := sm["isMonotonic"].(bool)
		dps, _ := sm["dataPoints"].([]any)
		for _, rawDP := range dps {
			dp, _ := rawDP.(map[string]any)
			sp := sumPoint{
				Unit:        unit,
				Temporality: temp,
				IsMonotonic: mono,
				Attrs:       map[string]string{},
			}
			sp.StartTimeNano, _ = strconv.ParseUint(dp["startTimeUnixNano"].(string), 10, 64)
			sp.TimeUnixNano, _ = strconv.ParseUint(dp["timeUnixNano"].(string), 10, 64)
			if rawD, ok := dp["asDouble"]; ok {
				f := jsonNumToFloat64(rawD)
				sp.AsDouble = &f
			}
			for k, v := range telemetrytest.AttrMap(dp["attributes"]) {
				if sv, ok := v["stringValue"].(string); ok {
					sp.Attrs[k] = sv
				}
			}
			out = append(out, sp)
		}
	}
	return out
}

func jsonNumToInt64(v any) int64 {
	switch x := v.(type) {
	case json.Number:
		n, _ := x.Int64()
		return n
	case float64:
		return int64(x)
	}
	return 0
}

func jsonNumToFloat64(v any) float64 {
	switch x := v.(type) {
	case json.Number:
		f, _ := x.Float64()
		return f
	case float64:
		return x
	}
	return 0
}

func floatPtr(f float64) *float64 { return &f }

func TestLifecycle_R13_AC1_SessionSpanPhaseFromTimeline(t *testing.T) {
	e := newLCTestEnv(t)
	t0 := "2026-12-04T09:00:00.000Z"
	t1 := "2026-12-04T09:10:00.000Z"
	t2 := "2026-12-04T09:20:00.000Z"
	e.openLog(t0)
	e.addItem(t0, "A")
	e.assignItem(t0, "A", "t-spec", "requirements")
	e.assignItem(t1, "A", "t-impl", "implementation")
	e.appendEvent("2026-12-04T09:15:00.000Z", "wf-orch", "merge.requested", strPtr("A"), nil, map[string]any{
		"repo": "repo", "branch": "br-a", "commit": "abcdef1", "against": "1234567",
	}, "")
	e.appendEvent(t2, "assistant", "merge.done", strPtr("A"), nil, map[string]any{
		"repo": "repo", "commit": "abcdef2", "tree": "1234567890abcdef1234567890abcdef12345678", "as_predicted": true,
	}, "")

	// Assert PhaseResolver directly (exact hook S's bridge wires).
	resolver := PhaseResolver(e.factory)
	startSpec := mustNano(t, t0) + 10_000_000_000
	startImpl := mustNano(t, t1) + 10_000_000_000
	if got := resolver("A", startSpec); got != "spec" {
		t.Fatalf("PhaseResolver(A, t0+10s) = %q, want spec", got)
	}
	if got := resolver("A", startImpl); got != "implementation" {
		t.Fatalf("PhaseResolver(A, t1+10s) = %q, want implementation", got)
	}

	tl := ReadPhaseTimeline(e.factory)
	r1 := makePiChatRecord("A", "t-spec", "m1", startSpec, startSpec+1_000_000_000, 1, 2, 0, 0, nil)
	r1.SpanID = "1111111111111111"
	r2 := makePiChatRecord("A", "t-impl", "m1", startImpl, startImpl+1_000_000_000, 1, 2, 0, 0, nil)
	r2.SpanID = "2222222222222222"
	AttachSessionPhase(tl, &r1)
	AttachSessionPhase(tl, &r2)

	pass := makeExportContext(t, e)
	if err := pass.PostRecords(context.Background(), []telemetry.Record{r1, r2}, 0); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		byID[sp["spanId"].(string)] = sp
	}
	if p, _ := attrStr(byID["1111111111111111"], "factory.item.phase"); p != "spec" {
		t.Fatalf("r1 phase = %q, want spec", p)
	}
	if p, _ := attrStr(byID["2222222222222222"], "factory.item.phase"); p != "implementation" {
		t.Fatalf("r2 phase = %q, want implementation", p)
	}
}

func TestLifecycle_R13_AC2_NoPhaseWhenAbsentOrBeforeItemAdded(t *testing.T) {
	// Case 1: no board/events.jsonl
	e1 := newLCTestEnv(t)
	if got := PhaseResolver(e1.factory)("A", mustNano(t, "2026-12-04T09:05:00.000Z")); got != "" {
		t.Fatalf("expected empty phase without events.jsonl, got %q", got)
	}
	r1 := makePiChatRecord("A", "t-spec", "m1", mustNano(t, "2026-12-04T09:05:00.000Z"), mustNano(t, "2026-12-04T09:05:01.000Z"), 1, 2, 0, 0, nil)
	AttachSessionPhase(ReadPhaseTimeline(e1.factory), &r1)
	pass1 := makeExportContext(t, e1)
	if err := pass1.PostRecords(context.Background(), []telemetry.Record{r1}, 0); err != nil {
		t.Fatal(err)
	}
	if hasAttr(spansByName(e1.collector.Spans(), "gen_ai.chat")[0], "factory.item.phase") {
		t.Fatalf("span without events.jsonl must omit factory.item.phase")
	}

	// Case 2: turn starting before A was added
	e2 := newLCTestEnv(t)
	e2.openLog("2026-12-04T09:00:00.000Z")
	e2.addItem("2026-12-04T09:10:00.000Z", "A")
	early := mustNano(t, "2026-12-04T09:05:00.000Z")
	if got := PhaseResolver(e2.factory)("A", early); got != "" {
		t.Fatalf("expected empty phase before item.added, got %q", got)
	}
	r2 := makePiChatRecord("A", "t-spec", "m1", early, early+1_000_000_000, 1, 2, 0, 0, nil)
	AttachSessionPhase(ReadPhaseTimeline(e2.factory), &r2)
	pass2 := makeExportContext(t, e2)
	if err := pass2.PostRecords(context.Background(), []telemetry.Record{r2}, 0); err != nil {
		t.Fatal(err)
	}
	if hasAttr(spansByName(e2.collector.Spans(), "gen_ai.chat")[0], "factory.item.phase") {
		t.Fatalf("span before item.added must omit factory.item.phase")
	}
}

func TestLifecycle_R13_AC3_ReplayExportSamePhase(t *testing.T) {
	e := newLCTestEnv(t)
	t0 := "2026-12-04T09:00:00.000Z"
	t1 := "2026-12-04T09:10:00.000Z"
	e.openLog(t0)
	e.addItem(t0, "A")
	e.assignItem(t0, "A", "t-spec", "requirements")
	e.assignItem(t1, "A", "t-impl", "implementation")

	startSpec := mustNano(t, t0) + 10_000_000_000
	startImpl := mustNano(t, t1) + 10_000_000_000

	exportPair := func() (string, string) {
		e.collector.Reset()
		tl := ReadPhaseTimeline(e.factory)
		r1 := makePiChatRecord("A", "t-spec", "m1", startSpec, startSpec+1_000_000_000, 1, 2, 0, 0, nil)
		r1.SpanID = "1111111111111111"
		r2 := makePiChatRecord("A", "t-impl", "m1", startImpl, startImpl+1_000_000_000, 1, 2, 0, 0, nil)
		r2.SpanID = "2222222222222222"
		AttachSessionPhase(tl, &r1)
		AttachSessionPhase(tl, &r2)
		pass := makeExportContext(t, e)
		if err := pass.PostRecords(context.Background(), []telemetry.Record{r1, r2}, 0); err != nil {
			t.Fatal(err)
		}
		byID := map[string]map[string]any{}
		for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
			byID[sp["spanId"].(string)] = sp
		}
		p1, _ := attrStr(byID["1111111111111111"], "factory.item.phase")
		p2, _ := attrStr(byID["2222222222222222"], "factory.item.phase")
		return p1, p2
	}

	p1a, p2a := exportPair()
	// Advance board/events.jsonl to integrated and delete cursors.json & lifecycle.json.
	e.appendEvent("2026-12-04T09:15:00.000Z", "wf-orch", "merge.requested", strPtr("A"), nil, map[string]any{
		"repo": "repo", "branch": "br-a", "commit": "abcdef1", "against": "1234567",
	}, "")
	e.appendEvent("2026-12-04T09:20:00.000Z", "assistant", "merge.done", strPtr("A"), nil, map[string]any{
		"repo": "repo", "commit": "abcdef2", "tree": "1234567890abcdef1234567890abcdef12345678", "as_predicted": true,
	}, "")
	_ = os.Remove(filepath.Join(e.factory, "state", "telemetry", "cursors.json"))
	_ = os.Remove(filepath.Join(e.factory, "state", "telemetry", "lifecycle.json"))

	p1b, p2b := exportPair()
	if p1a != "spec" || p2a != "implementation" || p1a != p1b || p2a != p2b {
		t.Fatalf("replay phase mismatch: (%q,%q) vs (%q,%q)", p1a, p2a, p1b, p2b)
	}
}

func TestLifecycle_R15_AC1_TokenUsageInputAndOutput(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	rec := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225601_000_000_000, 4, 196, 1305, 5824, nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{rec}, nil); err != nil {
		t.Fatal(err)
	}
	byType := map[string]histPoint{}
	for _, hp := range histogramPoints(t, e.collector.Metrics(), "gen_ai.client.token.usage") {
		byType[hp.Attrs["gen_ai.token.type"]] = hp
	}
	if byType["input"].Count != "1" || byType["input"].Sum != 7133 {
		t.Fatalf("input point = %+v, want count=1 sum=7133", byType["input"])
	}
	if byType["output"].Count != "1" || byType["output"].Sum != 196 {
		t.Fatalf("output point = %+v, want count=1 sum=196", byType["output"])
	}
}

func TestLifecycle_R15_AC2_TokenUsageCacheReadAndCreation(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	rec := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225601_000_000_000, 4, 196, 1305, 5824, nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{rec}, nil); err != nil {
		t.Fatal(err)
	}
	byType := map[string]histPoint{}
	for _, hp := range histogramPoints(t, e.collector.Metrics(), "gen_ai.client.token.usage") {
		byType[hp.Attrs["gen_ai.token.type"]] = hp
	}
	if byType["cache_read"].Count != "1" || byType["cache_read"].Sum != 1305 {
		t.Fatalf("cache_read = %+v", byType["cache_read"])
	}
	if byType["cache_creation"].Count != "1" || byType["cache_creation"].Sum != 5824 {
		t.Fatalf("cache_creation = %+v", byType["cache_creation"])
	}
}

func TestLifecycle_R15_AC3_TokenUsageAttributesAndUnredactedTokenType(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	recItem := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225601_000_000_000, 4, 196, 1305, 5824, nil)
	recRound := makePiChatRecord("", "t-spec", "m1", 1767225602_000_000_000, 1767225603_000_000_000, 1, 2, 0, 0, nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{recItem, recRound}, nil); err != nil {
		t.Fatal(err)
	}
	pts := histogramPoints(t, e.collector.Metrics(), "gen_ai.client.token.usage")
	if len(pts) != 8 {
		t.Fatalf("got %d points, want 8 (4 item + 4 round)", len(pts))
	}
	seenItemTypes := map[string]bool{}
	seenRoundNoItem := 0
	for _, hp := range pts {
		if hp.Attrs["gen_ai.operation.name"] != "chat" || hp.Attrs["gen_ai.provider.name"] != "pi" || hp.Attrs["gen_ai.request.model"] != "m1" || hp.Attrs["agent.name"] != "t-spec" {
			t.Fatalf("unexpected attrs: %+v", hp.Attrs)
		}
		tt := hp.Attrs["gen_ai.token.type"]
		if tt == "[REDACTED]" {
			t.Fatalf("gen_ai.token.type was redacted!")
		}
		if hp.Attrs["factory.item.id"] == "A" {
			seenItemTypes[tt] = true
		} else if _, has := hp.Attrs["factory.item.id"]; !has {
			seenRoundNoItem++
		}
	}
	if len(seenItemTypes) != 4 || seenRoundNoItem != 4 {
		t.Fatalf("seenItemTypes=%+v seenRoundNoItem=%d", seenItemTypes, seenRoundNoItem)
	}
}

func TestLifecycle_R15_AC4_TokenUsageUnitTemporalityBoundsAndBucket(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	rec := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225601_000_000_000, 4, 196, 1305, 5824, nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{rec}, nil); err != nil {
		t.Fatal(err)
	}
	wantBounds := []float64{1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144, 1048576, 4194304, 16777216, 67108864}
	for _, hp := range histogramPoints(t, e.collector.Metrics(), "gen_ai.client.token.usage") {
		if hp.Unit != "{token}" || hp.Temporality != 1 || len(hp.Bounds) != len(wantBounds) {
			t.Fatalf("bad histogram meta: %+v", hp)
		}
		for i, w := range wantBounds {
			if hp.Bounds[i] != w {
				t.Fatalf("bound[%d]=%v want %v", i, hp.Bounds[i], w)
			}
		}
		if hp.Attrs["gen_ai.token.type"] == "output" {
			// 196 is in (64, 256], which is bucket index 4.
			if hp.Buckets[4] != "1" {
				t.Fatalf("196 expected in bucket 4 (64,256], got %+v", hp.Buckets)
			}
		}
	}
}

func TestLifecycle_R16_AC1_DurationHistogram(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	r1 := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225602_500_000_000, 1, 2, 0, 0, nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{r1}, nil); err != nil {
		t.Fatal(err)
	}
	pts1 := histogramPoints(t, e.collector.Metrics(), "gen_ai.client.operation.duration")
	if len(pts1) != 1 || pts1[0].Count != "1" || math.Abs(pts1[0].Sum-2.5) > 1e-6 {
		t.Fatalf("single duration = %+v, want count=1 sum=2.5", pts1)
	}

	e.collector.Reset()
	r2 := makePiChatRecord("A", "t-spec", "m1", 1767225610_000_000_000, 1767225612_500_000_000, 1, 2, 0, 0, nil)
	r3 := makePiChatRecord("A", "t-spec", "m1", 1767225613_000_000_000, 1767225613_500_000_000, 1, 2, 0, 0, nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{r2, r3}, nil); err != nil {
		t.Fatal(err)
	}
	pts2 := histogramPoints(t, e.collector.Metrics(), "gen_ai.client.operation.duration")
	if len(pts2) != 1 || pts2[0].Count != "2" || math.Abs(pts2[0].Sum-3.0) > 1e-6 {
		t.Fatalf("two durations = %+v, want count=2 sum=3.0", pts2)
	}
}

func TestLifecycle_R16_AC2_DurationAttributes(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	r := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225602_500_000_000, 1, 2, 0, 0, nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{r}, nil); err != nil {
		t.Fatal(err)
	}
	pt := histogramPoints(t, e.collector.Metrics(), "gen_ai.client.operation.duration")[0]
	for k, w := range map[string]string{
		"gen_ai.operation.name": "chat",
		"gen_ai.provider.name":  "pi",
		"gen_ai.request.model":  "m1",
		"agent.name":            "t-spec",
		"factory.item.id":       "A",
	} {
		if pt.Attrs[k] != w {
			t.Fatalf("%s = %q, want %q", k, pt.Attrs[k], w)
		}
	}
}

func TestLifecycle_R16_AC3_DurationUnitBoundsAndBucket(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	r := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225602_500_000_000, 1, 2, 0, 0, nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{r}, nil); err != nil {
		t.Fatal(err)
	}
	wantBounds := []float64{0.01, 0.02, 0.04, 0.08, 0.16, 0.32, 0.64, 1.28, 2.56, 5.12, 10.24, 20.48, 40.96, 81.92}
	pt := histogramPoints(t, e.collector.Metrics(), "gen_ai.client.operation.duration")[0]
	if pt.Unit != "s" || pt.Temporality != 1 || len(pt.Bounds) != len(wantBounds) {
		t.Fatalf("bad duration meta: %+v", pt)
	}
	for i, w := range wantBounds {
		if pt.Bounds[i] != w {
			t.Fatalf("bound[%d]=%v want %v", i, pt.Bounds[i], w)
		}
	}
	// 2.5 is in (1.28, 2.56], bucket index 8.
	if pt.Buckets[8] != "1" {
		t.Fatalf("2.5 expected in bucket 8 (1.28,2.56], got %+v", pt.Buckets)
	}
}

func TestLifecycle_R17_AC1_PiResponseCostSum(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	r1 := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225601_000_000_000, 1, 2, 0, 0, floatPtr(0.033317))
	r2 := makePiChatRecord("A", "t-spec", "m1", 1767225602_000_000_000, 1767225603_000_000_000, 1, 2, 0, 0, floatPtr(0.010000))
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{r1, r2}, nil); err != nil {
		t.Fatal(err)
	}
	pts := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")
	if len(pts) != 1 || pts[0].AsDouble == nil || math.Abs(*pts[0].AsDouble-0.043317) > 1e-6 {
		t.Fatalf("cost sum = %+v, want 0.043317", pts)
	}
}

func TestLifecycle_R17_AC2_PiCostAttributes(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	r := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225601_000_000_000, 1, 2, 0, 0, floatPtr(0.05))
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{r}, nil); err != nil {
		t.Fatal(err)
	}
	pt := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")[0]
	for k, w := range map[string]string{
		"gen_ai.provider.name": "pi",
		"gen_ai.request.model": "m1",
		"agent.name":           "t-spec",
		"factory.item.id":      "A",
	} {
		if pt.Attrs[k] != w {
			t.Fatalf("%s = %q, want %q", k, pt.Attrs[k], w)
		}
	}
}

func TestLifecycle_R17_AC3_CostSumUnitTemporalityMonotonic(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	r := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225601_000_000_000, 1, 2, 0, 0, floatPtr(0.05))
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{r}, nil); err != nil {
		t.Fatal(err)
	}
	pt := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")[0]
	if pt.Unit != "{USD}" || pt.Temporality != 1 || !pt.IsMonotonic {
		t.Fatalf("cost sum meta = %+v, want {USD} delta monotonic", pt)
	}
}

func TestLifecycle_R17_AC4_NoCostWhenUnestimated(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	r := makePiChatRecord("A", "t-impl", "cm", 1767225600_000_000_000, 1767225601_000_000_000, 1, 2, 0, 0, nil)
	r.Attrs["gen_ai.provider.name"] = "anthropic"
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{r}, nil); err != nil {
		t.Fatal(err)
	}
	if len(histogramPoints(t, e.collector.Metrics(), "gen_ai.client.token.usage")) == 0 {
		t.Fatalf("expected token usage points")
	}
	if len(sumPoints(t, e.collector.Metrics(), "factory.cost.usd")) != 0 {
		t.Fatalf("expected 0 factory.cost.usd points when unestimated")
	}
}

func TestLifecycle_R17_AC5_EndedClaudeCostAdded(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	// Open session (endedClaude == nil): no cost point.
	if added, err := EmitResponseMetrics(context.Background(), pass, nil, nil); err != nil || added {
		t.Fatalf("open session = (%v, %v)", added, err)
	}
	if len(sumPoints(t, e.collector.Metrics(), "factory.cost.usd")) != 0 {
		t.Fatalf("open session emitted cost")
	}
	// Ended session with totalCostUSD = 1.25.
	snap := ClaudeCostSnapshotFromTotals("t-impl", "", 1767225610_000_000_000, strPtr("1.25"), nil)
	if snap == nil {
		t.Fatal("expected non-nil ClaudeCostSnapshot")
	}
	if added, err := EmitResponseMetrics(context.Background(), pass, nil, snap); err != nil || !added {
		t.Fatalf("ended session = (%v, %v)", added, err)
	}
	pts := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")
	if len(pts) != 1 || pts[0].AsDouble == nil || math.Abs(*pts[0].AsDouble-1.25) > 1e-6 {
		t.Fatalf("ended claude cost = %+v, want 1.25", pts)
	}
}

func TestLifecycle_R17_AC6_EndedClaudeCostAttributes(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	snapItem := ClaudeCostSnapshotFromTotals("t-impl", "C", 1767225610_000_000_000, strPtr("1.25"), nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, nil, snapItem); err != nil {
		t.Fatal(err)
	}
	ptItem := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")[0]
	if ptItem.Attrs["gen_ai.provider.name"] != "anthropic" || ptItem.Attrs["agent.name"] != "t-impl" || ptItem.Attrs["factory.item.id"] != "C" {
		t.Fatalf("item claude cost attrs = %+v", ptItem.Attrs)
	}
	if _, hasModel := ptItem.Attrs["gen_ai.request.model"]; hasModel {
		t.Fatalf("claude cost must not carry gen_ai.request.model")
	}
	if _, hasAttr := ptItem.Attrs["factory.cost.attribution"]; hasAttr {
		t.Fatalf("single-item claude cost must not carry factory.cost.attribution, got %+v", ptItem.Attrs)
	}

	e.collector.Reset()
	snapRound := ClaudeCostSnapshotFromTotals("t-impl", "", 1767225620_000_000_000, strPtr("0.5"), nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, nil, snapRound); err != nil {
		t.Fatal(err)
	}
	ptRound := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")[0]
	if _, hasItem := ptRound.Attrs["factory.item.id"]; hasItem {
		t.Fatalf("round claude cost must not carry factory.item.id")
	}
	if _, hasAttr := ptRound.Attrs["factory.cost.attribution"]; hasAttr {
		t.Fatalf("round claude cost must not carry factory.cost.attribution, got %+v", ptRound.Attrs)
	}
}

func TestLifecycle_R17_AC9_MixedClaudeCostSnapshot(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)

	// 1. Positive delta via MixedClaudeCostSnapshotFromTotals.
	snap1 := MixedClaudeCostSnapshotFromTotals("t-impl", 1767225610_000_000_000, strPtr("1.25"), nil)
	if snap1 == nil || !snap1.Mixed || snap1.Item != "" || snap1.Agent != "t-impl" || math.Abs(snap1.Amount-1.25) > 1e-9 {
		t.Fatalf("snap1 = %+v", snap1)
	}
	if added, err := EmitResponseMetrics(context.Background(), pass, nil, snap1); err != nil || !added {
		t.Fatalf("EmitResponseMetrics(snap1) = (%v, %v)", added, err)
	}
	pts1 := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")
	if len(pts1) != 1 || pts1[0].AsDouble == nil || math.Abs(*pts1[0].AsDouble-1.25) > 1e-6 {
		t.Fatalf("pts1 = %+v", pts1)
	}
	if pts1[0].Attrs["gen_ai.provider.name"] != "anthropic" ||
		pts1[0].Attrs["agent.name"] != "t-impl" ||
		pts1[0].Attrs["factory.cost.attribution"] != "mixed" {
		t.Fatalf("pts1 attrs = %+v", pts1[0].Attrs)
	}
	if _, has := pts1[0].Attrs["factory.item.id"]; has {
		t.Fatalf("mixed point must omit factory.item.id: %+v", pts1[0].Attrs)
	}
	if _, has := pts1[0].Attrs["gen_ai.request.model"]; has {
		t.Fatalf("mixed point must omit gen_ai.request.model: %+v", pts1[0].Attrs)
	}

	// 2. Non-growing / non-numeric / zero-time rejection.
	if s := MixedClaudeCostSnapshotFromTotals("t-impl", 0, strPtr("1.25"), nil); s != nil {
		t.Fatalf("whenNano=0 must return nil, got %+v", s)
	}
	for _, bad := range []*string{nil, strPtr("n/a"), strPtr("1/2"), strPtr("0x10"), strPtr("NaN"), strPtr("Inf")} {
		if s := MixedClaudeCostSnapshotFromTotals("t-impl", 1767225620_000_000_000, bad, nil); s != nil {
			t.Fatalf("bad cost %v must return nil, got %+v", bad, s)
		}
	}
	if s := MixedClaudeCostSnapshotFromTotals("t-impl", 1767225620_000_000_000, strPtr("1.25"), strPtr("1.25")); s != nil {
		t.Fatalf("non-growing cost must return nil, got %+v", s)
	}
	if s := MixedClaudeCostSnapshotFromTotals("t-impl", 1767225620_000_000_000, strPtr("1.00"), strPtr("1.25")); s != nil {
		t.Fatalf("decreasing cost must return nil, got %+v", s)
	}

	// 3. Empty agent omits agent.name.
	e.collector.Reset()
	snapAnon := MixedClaudeCostSnapshotFromTotals("", 1767225625_000_000_000, strPtr("0.50"), nil)
	if added, err := EmitResponseMetrics(context.Background(), pass, nil, snapAnon); err != nil || !added {
		t.Fatalf("EmitResponseMetrics(snapAnon) = (%v, %v)", added, err)
	}
	ptAnon := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")[0]
	if ptAnon.Attrs["factory.cost.attribution"] != "mixed" || ptAnon.Attrs["gen_ai.provider.name"] != "anthropic" {
		t.Fatalf("ptAnon attrs = %+v", ptAnon.Attrs)
	}
	if _, has := ptAnon.Attrs["agent.name"]; has {
		t.Fatalf("empty agent must omit agent.name: %+v", ptAnon.Attrs)
	}
	if _, has := ptAnon.Attrs["factory.item.id"]; has {
		t.Fatalf("anon mixed must omit factory.item.id: %+v", ptAnon.Attrs)
	}

	// 4. Forced empty factory.item.id even if ClaudeCostSnapshot.Item is populated when Mixed == true.
	e.collector.Reset()
	snapForced := &ClaudeCostSnapshot{
		Agent:    "t-impl",
		Item:     "Y",
		Mixed:    true,
		WhenNano: 1767225630_000_000_000,
		Amount:   0.75,
	}
	if added, err := EmitResponseMetrics(context.Background(), pass, nil, snapForced); err != nil || !added {
		t.Fatalf("EmitResponseMetrics(snapForced) = (%v, %v)", added, err)
	}
	ptForced := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")[0]
	if ptForced.Attrs["factory.cost.attribution"] != "mixed" {
		t.Fatalf("ptForced attrs = %+v", ptForced.Attrs)
	}
	if _, has := ptForced.Attrs["factory.item.id"]; has {
		t.Fatalf("Mixed==true must force empty factory.item.id even if Item was set: %+v", ptForced.Attrs)
	}
	if ptForced.StartTimeNano != pts1[0].TimeUnixNano {
		t.Fatalf("delta continuity across mixed points broken: %d vs %d", ptForced.StartTimeNano, pts1[0].TimeUnixNano)
	}
}

func TestLifecycle_R17_AC7_ClaudeCostDeltaAndSeriesContinuity(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)

	// Pass 1: Cost 1.25, CostAdded nil -> emits 1.25.
	s1 := ClaudeCostSnapshotFromTotals("t-impl", "C", 1767225610_000_000_000, strPtr("1.25"), nil)
	if _, err := EmitResponseMetrics(context.Background(), pass, nil, s1); err != nil {
		t.Fatal(err)
	}
	pts1 := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")
	if len(pts1) != 1 || math.Abs(*pts1[0].AsDouble-1.25) > 1e-6 {
		t.Fatalf("pass 1 cost = %+v", pts1)
	}
	// Finding 1.6: persist cursors.json and reload into a fresh ExportContext (simulating daemon restart).
	if err := pass.SaveCursors(); err != nil {
		t.Fatal(err)
	}
	pass = makeExportContext(t, e)

	// Pass 2: Cost 2.0, CostAdded 1.25 -> emits delta 0.75 with delta series continuity across restart!
	e.collector.Reset()
	s2 := ClaudeCostSnapshotFromTotals("t-impl", "C", 1767225620_000_000_000, strPtr("2.0"), strPtr("1.25"))
	if _, err := EmitResponseMetrics(context.Background(), pass, nil, s2); err != nil {
		t.Fatal(err)
	}
	pts2 := sumPoints(t, e.collector.Metrics(), "factory.cost.usd")
	if len(pts2) != 1 || math.Abs(*pts2[0].AsDouble-0.75) > 1e-6 {
		t.Fatalf("pass 2 cost = %+v, want 0.75", pts2)
	}
	// Verify OTLP delta series continuity: b.startTimeUnixNano == a.timeUnixNano && b.timeUnixNano > b.startTimeUnixNano.
	if pts2[0].StartTimeNano != pts1[0].TimeUnixNano || pts2[0].TimeUnixNano <= pts2[0].StartTimeNano {
		t.Fatalf("delta series continuity broken: a=(%d..%d) b=(%d..%d)",
			pts1[0].StartTimeNano, pts1[0].TimeUnixNano, pts2[0].StartTimeNano, pts2[0].TimeUnixNano)
	}

	// Pass 3 (unchanged 2.0 vs 2.0) & Pass 4 (decreased 1.5 vs 2.0): nil snapshot -> no cost point!
	if s3 := ClaudeCostSnapshotFromTotals("t-impl", "C", 1767225630_000_000_000, strPtr("2.0"), strPtr("2.0")); s3 != nil {
		t.Fatalf("unchanged cost should yield nil snapshot, got %+v", s3)
	}
	if s4 := ClaudeCostSnapshotFromTotals("t-impl", "C", 1767225640_000_000_000, strPtr("1.5"), strPtr("2.0")); s4 != nil {
		t.Fatalf("decreased cost should yield nil snapshot, got %+v", s4)
	}
}

func TestLifecycle_R17_AC8_InvalidOrMissingClaudeCostIgnored(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	for _, bad := range []*string{nil, strPtr("n/a"), strPtr("1/2"), strPtr("0x10"), strPtr("NaN"), strPtr("Inf")} {
		if snap := ClaudeCostSnapshotFromTotals("t-impl", "C", 1767225610_000_000_000, bad, nil); snap != nil {
			t.Fatalf("bad cost %v should yield nil snapshot, got %+v", bad, snap)
		}
	}
	// Finding 1.6: invalid costAdded string must also yield nil / false.
	for _, badAdded := range []*string{strPtr("bad"), strPtr("1/2"), strPtr("0x10")} {
		if _, ok := ClaudeCostDelta(strPtr("2.0"), badAdded); ok {
			t.Fatalf("ClaudeCostDelta with invalid costAdded %v should return false", *badAdded)
		}
	}
	if snap := ClaudeCostSnapshotFromTotals("t-impl", "C", 0, strPtr("1.5"), nil); snap != nil {
		t.Fatalf("whenNano == 0 must yield nil snapshot")
	}
	// Other metrics (token usage) still export cleanly without cost.
	rec := makePiChatRecord("C", "t-impl", "cm", 1767225600_000_000_000, 1767225601_000_000_000, 10, 20, 0, 0, nil)
	rec.Attrs["gen_ai.provider.name"] = "anthropic"
	if added, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{rec}, nil); err != nil || added {
		t.Fatalf("EmitResponseMetrics = (%v, %v)", added, err)
	}
	if len(histogramPoints(t, e.collector.Metrics(), "gen_ai.client.token.usage")) == 0 {
		t.Fatalf("expected token usage exported")
	}
	if len(sumPoints(t, e.collector.Metrics(), "factory.cost.usd")) != 0 {
		t.Fatalf("expected no factory.cost.usd")
	}
}

func TestLifecycle_R18_AC1_ResponseMetricsRetryOn503PreservesSeries(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	r1 := makePiChatRecord("A", "t-spec", "m1", 1767225600_000_000_000, 1767225601_000_000_000, 1, 10, 0, 0, nil)
	r2 := makePiChatRecord("A", "t-spec", "m1", 1767225602_000_000_000, 1767225603_000_000_000, 1, 20, 0, 0, nil)

	// Pass 1: 503 fails, Cursors.Series must remain untouched.
	e.collector.SetStatuses(503)
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{r1, r2}, nil); err == nil {
		t.Fatal("expected error on 503")
	}
	if len(pass.Cursors.Series) != 0 {
		t.Fatalf("Series mutated on 503: %+v", pass.Cursors.Series)
	}

	// Pass 2: 200 succeeds with count=2 sum=30 for output, and updates Series.
	e.collector.Reset()
	e.collector.SetStatuses(200)
	if _, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{r1, r2}, nil); err != nil {
		t.Fatal(err)
	}
	if len(pass.Cursors.Series) == 0 {
		t.Fatalf("Series not updated on 200")
	}
	for _, hp := range histogramPoints(t, e.collector.Metrics(), "gen_ai.client.token.usage") {
		if hp.Attrs["gen_ai.token.type"] == "output" {
			if hp.Count != "2" || hp.Sum != 30 {
				t.Fatalf("output retry point = %+v, want count=2 sum=30", hp)
			}
		}
	}
}

func TestLifecycle_R18_AC2_EmptyRecordsAndNoClaudeCostSendsZeroMetricRequests(t *testing.T) {
	e := newLCTestEnv(t)
	pass := makeExportContext(t, e)
	nonChat := telemetry.Record{Kind: "span", Name: "lock.run", StartNano: 1, EndNano: 2}
	if added, err := EmitResponseMetrics(context.Background(), pass, []telemetry.Record{nonChat}, nil); err != nil || added {
		t.Fatalf("EmitResponseMetrics = (%v, %v)", added, err)
	}
	if len(e.collector.Requests()) != 0 {
		t.Fatalf("expected 0 /v1/metrics requests, got %d", len(e.collector.Requests()))
	}
}
