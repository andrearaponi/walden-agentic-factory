package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

type costDataPoint struct {
	Unit        string
	Temporality int
	IsMonotonic bool
	StartNano   uint64
	TimeNano    uint64
	Value       float64
	Attrs       map[string]string
}

func registerCostAttributionHook(t *testing.T) {
	t.Helper()
	RegisterResponseMetricsHook(func(ctx context.Context, pass *telemetry.ExportContext, records []telemetry.Record, endedClaude *ClaudeCostSnapshot) (bool, error) {
		var costRec *telemetry.Record
		if endedClaude != nil && endedClaude.WhenNano != 0 &&
			!math.IsNaN(endedClaude.Amount) && !math.IsInf(endedClaude.Amount, 0) && endedClaude.Amount > 0 {
			var r telemetry.Record
			if endedClaude.Mixed {
				r = telemetry.MixedCostRecord(endedClaude.Agent, endedClaude.WhenNano, endedClaude.Amount)
			} else {
				r = telemetry.CostRecord(endedClaude.Agent, endedClaude.Item, endedClaude.WhenNano, endedClaude.Amount)
			}
			costRec = &r
		}
		if err := pass.PostResponseMetrics(ctx, records, costRec); err != nil {
			return false, err
		}
		return costRec != nil, nil
	})
	t.Cleanup(func() {
		RegisterResponseMetricsHook(nil)
	})
}

func collectCostPoints(t *testing.T, col *telemetrytest.Collector) []costDataPoint {
	t.Helper()
	var out []costDataPoint
	for _, m := range col.Metrics() {
		if m["name"] != "factory.cost.usd" {
			continue
		}
		unit, _ := m["unit"].(string)
		sumObj, _ := m["sum"].(map[string]any)
		if sumObj == nil {
			continue
		}
		temp := 0
		switch f := sumObj["aggregationTemporality"].(type) {
		case float64:
			temp = int(f)
		case json.Number:
			if n, err := f.Int64(); err == nil {
				temp = int(n)
			}
		}
		mono, _ := sumObj["isMonotonic"].(bool)
		dps, _ := sumObj["dataPoints"].([]any)
		for _, raw := range dps {
			dp, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			attrs := map[string]string{}
			if list, ok := dp["attributes"].([]any); ok {
				for k, v := range telemetrytest.AttrMap(list) {
					if s, ok := v["stringValue"].(string); ok {
						attrs[k] = s
					}
				}
			}
			var val float64
			switch v := dp["asDouble"].(type) {
			case float64:
				val = v
			case json.Number:
				f, err := v.Float64()
				if err != nil {
					t.Fatalf("invalid asDouble %q: %v", v, err)
				}
				val = f
			default:
				t.Fatalf("factory.cost.usd dataPoint missing asDouble: %+v", dp)
			}
			var startNS, timeNS uint64
			if s, ok := dp["startTimeUnixNano"].(string); ok && s != "" {
				startNS, _ = strconv.ParseUint(s, 10, 64)
			}
			if s, ok := dp["timeUnixNano"].(string); ok && s != "" {
				timeNS, _ = strconv.ParseUint(s, 10, 64)
			}
			out = append(out, costDataPoint{
				Unit:        unit,
				Temporality: temp,
				IsMonotonic: mono,
				StartNano:   startNS,
				TimeNano:    timeNS,
				Value:       val,
				Attrs:       attrs,
			})
		}
	}
	return out
}

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-6
}

func TestSessionAttribution_R17_AC6_SingleItemRoundCompactionAndUpgrade(t *testing.T) {
	// 1. Unit checks on ClassifyDimension / ClassifySessionItem, MaxCostItems cap, pi JSON omission.
	if got := ClassifyDimension(nil); got.Class != AttributionNone || got.Value != "" {
		t.Fatalf("ClassifyDimension(nil) = %+v", got)
	}
	if got := ClassifyDimension([]string{"", ""}); got.Class != AttributionNone || got.Value != "" {
		t.Fatalf("ClassifyDimension([\"\",\"\"]) = %+v", got)
	}
	if got := ClassifyDimension([]string{"C", "C"}); got.Class != AttributionValue || got.Value != "C" {
		t.Fatalf("ClassifyDimension([C,C]) = %+v", got)
	}
	if got := ClassifyDimension([]string{"X", "Y"}); got.Class != AttributionMixed || got.Value != "" {
		t.Fatalf("ClassifyDimension([X,Y]) = %+v", got)
	}
	if got := ClassifyDimension([]string{"X", ""}); got.Class != AttributionMixed || got.Value != "" {
		t.Fatalf("ClassifyDimension([X,\"\"]) = %+v", got)
	}

	piState := NewSessionState("pi")
	piRaw, err := MarshalState(piState)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(piRaw), `"cost_items"`) {
		t.Fatalf("pi state must omit cost_items: %s", string(piRaw))
	}
	piWithCostItems := strings.Replace(string(piRaw), `"queued":[]}`, `"queued":[],"cost_items":[]}`, 1)
	if s, up, err := LoadState(nil, json.RawMessage(piWithCostItems), "", "pi", 100); s != nil || up || err != nil {
		t.Fatalf("pi state with cost_items must be rejected, got (%v,%v,%v)", s, up, err)
	}

	clNew := NewSessionState("claude")
	clNewRaw, err := MarshalState(clNew)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(clNewRaw), `"cost_items":[]`) {
		t.Fatalf("new claude state must marshal \"cost_items\":[], got %s", string(clNewRaw))
	}
	for i := 0; i < MaxCostItems+44; i++ {
		clNew.RecordCostItem(fmt.Sprintf("I%03d", i))
	}
	if clNew.CostItems == nil || len(*clNew.CostItems) != MaxCostItems {
		t.Fatalf("CostItems cap broken: len=%d want %d", len(clNew.costItemsSlice()), MaxCostItems)
	}
	if item, mixed := ClassifySessionItem(clNew.costItemsSlice()); item != "" || !mixed {
		t.Fatalf("capped CostItems classification = (%q,%v), want (\"\",true)", item, mixed)
	}

	// Deduplication in RecordCostItem and deep-copy isolation in CopyState (1.4).
	clDedup := NewSessionState("claude")
	for i := 0; i < MaxCostItems+44; i++ {
		clDedup.RecordCostItem("X")
	}
	if len(clDedup.costItemsSlice()) != 1 || clDedup.costItemsSlice()[0] != "X" {
		t.Fatalf("RecordCostItem failed to deduplicate repeated X: %v", clDedup.costItemsSlice())
	}
	clCopy := CopyState(clDedup)
	clCopy.RecordCostItem("Y")
	if len(clDedup.costItemsSlice()) != 1 || clDedup.costItemsSlice()[0] != "X" {
		t.Fatalf("CopyState aliased CostItems with original: orig=%v copy=%v", clDedup.costItemsSlice(), clCopy.costItemsSlice())
	}
	if item, mixed := ClassifySessionItem(clCopy.costItemsSlice()); item != "" || !mixed || len(clCopy.costItemsSlice()) != 2 {
		t.Fatalf("RecordCostItem(Y) after 300x X failed: targets=%v class=(%q,%v)", clCopy.costItemsSlice(), item, mixed)
	}

	// Strict parseSessionShape validation: reject null, non-array, non-string element, and >MaxCostItems.
	tooMany := make([]string, MaxCostItems+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("T%03d", i)
	}
	tooManyJSON, _ := json.Marshal(tooMany)
	baseClRaw, _ := MarshalState(NewSessionState("claude"))
	for _, bad := range []string{
		strings.Replace(string(baseClRaw), `"cost_items":[]`, `"cost_items":null`, 1),
		strings.Replace(string(baseClRaw), `"cost_items":[]`, `"cost_items":"X"`, 1),
		strings.Replace(string(baseClRaw), `"cost_items":[]`, `"cost_items":[123]`, 1),
		strings.Replace(string(baseClRaw), `"cost_items":[]`, `"cost_items":`+string(tooManyJSON), 1),
	} {
		if s, up, err := LoadState(nil, json.RawMessage(bad), "", "claude", 100); s != nil || up || err != nil {
			t.Fatalf("expected invalid cost_items rejected, got (%v,%v,%v) for %s", s, up, err, bad)
		}
	}

	// 2. Legacy 0.6.0 / 0.8.0 cursor upgrades:
	//    (a) 0.8.0 current shape lacking cost_items -> upgraded==false, seeds Stretch, Traces, Turn (nil->""), Last (nil->"").
	//        Case (a1): Last is null, Turn.Item is null, Traces has X -> isolates Turn.Item==nil seeding "".
	legacyCurrentTurnNil := `{
		"kind":"claude","conversation":"c1","agent":"t-impl","model":null,"provider":null,
		"item":null,"prompt":null,"time":"1767225610",
		"calls":[],"last":null,
		"first":"1767225600","asked":null,
		"turn":{"id":"m1","span":"0123456789abcdef","item":null,"source":null,"scope":"round","start":1,"end":2,"skills":[]},
		"traces":{"X":{"start":1,"end":2,"asks":[],"skills":[]}},
		"stretch":{},"cwd":"/f","cmodel":null,"skill":null,"queued":[],"cost":"1.00","cost_added":"0"
	}`
	sLegCur, upLegCur, err := LoadState(nil, json.RawMessage(legacyCurrentTurnNil), "", "claude", 100)
	if err != nil || sLegCur == nil || upLegCur {
		t.Fatalf("legacy current upgrade = (%v,%v,%v), want non-nil upgraded=false", sLegCur, upLegCur, err)
	}
	if item, mixed := ClassifySessionItem(sLegCur.costItemsSlice()); item != "" || !mixed {
		t.Fatalf("legacy current with Traces[X] + Turn nil item (Last:null) = (%q,%v) targets=%v, want mixed", item, mixed, sLegCur.costItemsSlice())
	}
	//        Case (a2): Last.Item is null, Turn is null, Traces has X -> isolates Last.Item==nil seeding "".
	legacyCurrentLastNil := `{
		"kind":"claude","conversation":"c1","agent":"t-impl","model":null,"provider":null,
		"item":null,"prompt":null,"time":"1767225610",
		"calls":[],"last":{"id":"m1","span":"0123456789abcdef","item":null,"source":null},
		"first":"1767225600","asked":null,"turn":null,
		"traces":{"X":{"start":1,"end":2,"asks":[],"skills":[]}},
		"stretch":{},"cwd":"/f","cmodel":null,"skill":null,"queued":[],"cost":"1.00","cost_added":"0"
	}`
	sLegLast, upLegLast, err := LoadState(nil, json.RawMessage(legacyCurrentLastNil), "", "claude", 100)
	if err != nil || sLegLast == nil || upLegLast {
		t.Fatalf("legacy current last-nil upgrade = (%v,%v,%v), want non-nil upgraded=false", sLegLast, upLegLast, err)
	}
	if item, mixed := ClassifySessionItem(sLegLast.costItemsSlice()); item != "" || !mixed {
		t.Fatalf("legacy current with Traces[X] + Last nil item (Turn:null) = (%q,%v) targets=%v, want mixed", item, mixed, sLegLast.costItemsSlice())
	}

	//    (b) 0.6.0 first shape with Last.Item == nil seeds [""], and Last.Item == "C" seeds ["C"].
	tmpDir := t.TempDir()
	dummyFile := filepath.Join(tmpDir, "s.jsonl")
	dummyLines := `{"type":"user","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"hi"}}` + "\n"
	if err := os.WriteFile(dummyFile, []byte(dummyLines), 0o644); err != nil {
		t.Fatal(err)
	}
	firstNilLast := `{
		"kind":"claude","conversation":"c1","agent":"t-impl","model":null,"provider":null,
		"item":null,"prompt":null,"time":"1767225600","calls":[],
		"last":{"id":"m1","span":"0123456789abcdef","item":null,"source":null}
	}`
	sFirstNil, upFirstNil, err := LoadState(nil, json.RawMessage(firstNilLast), dummyFile, "claude", int64(len(dummyLines)))
	if err != nil || sFirstNil == nil || !upFirstNil {
		t.Fatalf("first shape nil-last = (%v,%v,%v)", sFirstNil, upFirstNil, err)
	}
	if sFirstNil.CostItems == nil || len(*sFirstNil.CostItems) != 1 || (*sFirstNil.CostItems)[0] != "" {
		t.Fatalf("first shape nil-last CostItems = %v, want [\"\"]", sFirstNil.costItemsSlice())
	}
	firstItemLast := strings.Replace(firstNilLast, `"item":null`, `"item":"C"`, 2)
	sFirstC, upFirstC, err := LoadState(nil, json.RawMessage(firstItemLast), dummyFile, "claude", int64(len(dummyLines)))
	if err != nil || sFirstC == nil || !upFirstC {
		t.Fatalf("first shape item-C = (%v,%v,%v)", sFirstC, upFirstC, err)
	}
	if item, mixed := ClassifySessionItem(sFirstC.costItemsSlice()); item != "C" || mixed {
		t.Fatalf("first shape item-C = (%q,%v), want (C,false)", item, mixed)
	}

	//    (c) hierarchy shape lacking cost_items with Stretch-only (Traces/Turn/Last empty) isolates Stretch seeding.
	hierCursor := `{
		"kind":"claude","conversation":"c1","agent":"t-impl","model":null,"provider":null,
		"item":"C","prompt":null,"time":"1767225600","calls":[],"last":null,
		"first":"1767225600","asked":null,"turn":null,
		"traces":{},"stretch":{"C":1},"cwd":"/f"
	}`
	sHier, upHier, err := LoadState(nil, json.RawMessage(hierCursor), dummyFile, "claude", int64(len(dummyLines)))
	if err != nil || sHier == nil || !upHier {
		t.Fatalf("hierarchy upgrade = (%v,%v,%v)", sHier, upHier, err)
	}
	if item, mixed := ClassifySessionItem(sHier.costItemsSlice()); item != "C" || mixed {
		t.Fatalf("hierarchy Stretch-only item-C = (%q,%v) targets=%v, want (C,false)", item, mixed, sHier.costItemsSlice())
	}

	// 3. Collector proofs:
	//    (a) Pre-response compact_boundary persisted across cycle 1 -> cycle 2 single-item C responses (including no message.id).
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "C"})
	registerCostAttributionHook(t)

	clSingle := e.writeClaude("c-single.jsonl", strings.Join([]string{
		`{"type":"system","subtype":"compact_boundary","uuid":"cb1","sessionId":"s1","agentName":"t-impl","timestamp":"2026-01-01T00:00:01Z","compactMetadata":{"preTokens":100,"postTokens":50,"durationMs":10}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	// Verify persisted cursor has "cost_items":[] despite Traces[""] from pre-response compaction.
	cur, err := telemetry.LoadCursors(filepath.Join(e.factory, "state", "telemetry"), false)
	if err != nil {
		t.Fatal(err)
	}
	realSingle, _ := filepath.EvalSymlinks(clSingle)
	if !strings.Contains(string(cur.Sources[realSingle].Session), `"cost_items":[]`) {
		t.Fatalf("compaction-only cursor must persist cost_items:[], got %s", string(cur.Sources[realSingle].Session))
	}

	// Append two responses on item C (second response has NO message.id so s.Last becomes nil).
	e.appendFile(clSingle, strings.Join([]string{
		`{"type":"user","sessionId":"s1","agentName":"t-impl","timestamp":"2026-01-01T00:00:05Z","message":{"role":"user","content":"Item C: start"}}`,
		`{"type":"assistant","sessionId":"s1","agentName":"t-impl","timestamp":"2026-01-01T00:00:06Z","message":{"id":"m1","model":"claude-opus","usage":{"output_tokens":10},"content":[{"type":"text","text":"spec done"}]}}`,
		`{"type":"user","sessionId":"s1","agentName":"t-impl","timestamp":"2026-01-01T00:00:10Z","message":{"role":"user","content":"continue implementation"}}`,
		`{"type":"assistant","sessionId":"s1","agentName":"t-impl","timestamp":"2026-01-01T00:00:11Z","message":{"model":"claude-opus","usage":{"output_tokens":15},"content":[{"type":"text","text":"impl done"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.85}`,
	}, "\n")+"\n")

	//    (b) Pure-round session (responses with no item).
	e.writeClaude("c-round.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"s2","agentName":"t-orch","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":"check round status"}}`,
		`{"type":"assistant","sessionId":"s2","agentName":"t-orch","timestamp":"2026-01-01T00:00:03Z","message":{"id":"rm1","model":"claude-opus","usage":{"output_tokens":5},"content":[{"type":"text","text":"ok"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.40}`,
	}, "\n")+"\n")

	//    (c) Zero-response session with timestamp and cost-state.
	e.writeClaude("c-zero.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"s3","agentName":"t-zero","timestamp":"2026-01-01T00:00:04Z","message":{"role":"user","content":"Item C: never answered"}}`,
		`{"type":"cost-state","totalCostUSD":0.15}`,
	}, "\n")+"\n")

	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	pts := collectCostPoints(t, e.collector)
	if len(pts) != 3 {
		t.Fatalf("got %d cost points, want 3: %+v", len(pts), pts)
	}
	byAgent := map[string]costDataPoint{}
	for _, pt := range pts {
		byAgent[pt.Attrs["agent.name"]] = pt
	}
	pSingle := byAgent["t-impl"]
	if !approxEqual(pSingle.Value, 0.85) || pSingle.Attrs["gen_ai.provider.name"] != "anthropic" || pSingle.Attrs["factory.item.id"] != "C" {
		t.Fatalf("single-item C point = %+v", pSingle)
	}
	if _, has := pSingle.Attrs["gen_ai.request.model"]; has {
		t.Fatalf("single-item C must omit gen_ai.request.model: %+v", pSingle.Attrs)
	}
	if _, has := pSingle.Attrs["factory.cost.attribution"]; has {
		t.Fatalf("single-item C must omit factory.cost.attribution: %+v", pSingle.Attrs)
	}

	pRound := byAgent["t-orch"]
	if !approxEqual(pRound.Value, 0.40) || pRound.Attrs["gen_ai.provider.name"] != "anthropic" {
		t.Fatalf("pure-round point = %+v", pRound)
	}
	if _, has := pRound.Attrs["factory.item.id"]; has {
		t.Fatalf("pure-round must omit factory.item.id: %+v", pRound.Attrs)
	}
	if _, has := pRound.Attrs["factory.cost.attribution"]; has {
		t.Fatalf("pure-round must omit factory.cost.attribution: %+v", pRound.Attrs)
	}

	pZero := byAgent["t-zero"]
	if !approxEqual(pZero.Value, 0.15) || pZero.Attrs["gen_ai.provider.name"] != "anthropic" {
		t.Fatalf("zero-response point = %+v", pZero)
	}
	if _, has := pZero.Attrs["factory.item.id"]; has {
		t.Fatalf("zero-response must omit factory.item.id: %+v", pZero.Attrs)
	}
	if _, has := pZero.Attrs["factory.cost.attribution"]; has {
		t.Fatalf("zero-response must omit factory.cost.attribution: %+v", pZero.Attrs)
	}
}

func TestSessionAttribution_R17_AC9_MixedMultiItemNeverChargesLastItem(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "X"}, testItemSpec{ID: "Y"})
	registerCostAttributionHook(t)

	// pi spends 0.25 on X impl, 0.05 on X fixes, 0.20 on Y.
	e.writePi("pi.jsonl", strings.Join([]string{
		`{"type":"session","id":"pi-s1","timestamp":"2026-01-01T00:00:01Z"}`,
		`{"type":"session_info","name":"t-pi","timestamp":"2026-01-01T00:00:01Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","timestamp":1767225603000,"durationMs":200,"usage":{"input":10,"output":20,"cost":{"total":0.25}}}}`,
		`{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:04Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-01-01T00:00:05Z","message":{"role":"assistant","model":"m1","timestamp":1767225605000,"durationMs":100,"usage":{"input":5,"output":10,"cost":{"total":0.05}}}}`,
		`{"type":"message","id":"u3","timestamp":"2026-01-01T00:00:06Z","message":{"role":"user","content":"Item Y: implement"}}`,
		`{"type":"message","id":"a3","timestamp":"2026-01-01T00:00:07Z","message":{"role":"assistant","model":"m1","timestamp":1767225607000,"durationMs":150,"usage":{"input":8,"output":12,"cost":{"total":0.20}}}}`,
	}, "\n")+"\n")

	// Claude spends 1.25 across X then Y.
	e.writeClaude("cl.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"cl-s1","agentName":"t-cl","timestamp":"2026-01-01T00:00:10Z","message":{"role":"user","content":"Item X: work"}}`,
		`{"type":"assistant","sessionId":"cl-s1","agentName":"t-cl","timestamp":"2026-01-01T00:00:11Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":10,"output_tokens":20},"content":[{"type":"text","text":"did X"}]}}`,
		`{"type":"user","sessionId":"cl-s1","agentName":"t-cl","timestamp":"2026-01-01T00:00:12Z","message":{"role":"user","content":"Item Y: work"}}`,
		`{"type":"assistant","sessionId":"cl-s1","agentName":"t-cl","timestamp":"2026-01-01T00:00:13Z","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":15,"output_tokens":25},"content":[{"type":"text","text":"did Y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n")+"\n")

	if err := e.export(true); err != nil {
		t.Fatal(err)
	}

	pts := collectCostPoints(t, e.collector)
	var sumX, sumY, sumMixed, total float64
	for _, pt := range pts {
		total += pt.Value
		if item, ok := pt.Attrs["factory.item.id"]; ok {
			if _, hasAttr := pt.Attrs["factory.cost.attribution"]; hasAttr {
				t.Fatalf("item point must not carry factory.cost.attribution: %+v", pt)
			}
			switch item {
			case "X":
				sumX += pt.Value
			case "Y":
				sumY += pt.Value
			default:
				t.Fatalf("unexpected item %q in %+v", item, pt)
			}
		} else if pt.Attrs["factory.cost.attribution"] == "mixed" {
			if pt.Attrs["gen_ai.provider.name"] != "anthropic" || pt.Attrs["agent.name"] != "t-cl" {
				t.Fatalf("mixed point attrs = %+v", pt.Attrs)
			}
			if _, hasModel := pt.Attrs["gen_ai.request.model"]; hasModel {
				t.Fatalf("mixed point must omit gen_ai.request.model: %+v", pt.Attrs)
			}
			sumMixed += pt.Value
		} else {
			t.Fatalf("unexpected unattributed cost point: %+v", pt)
		}
	}
	if !approxEqual(sumX, 0.30) || !approxEqual(sumY, 0.20) || !approxEqual(sumMixed, 1.25) || !approxEqual(total, 1.75) {
		t.Fatalf("cost sums X=%.4f Y=%.4f mixed=%.4f total=%.4f, want 0.30/0.20/1.25/1.75", sumX, sumY, sumMixed, total)
	}

	// Verify zero factory.cost.estimated_usd on Claude gen_ai.chat and on ALL agent.turn/agent.session spans.
	for _, sp := range e.collector.Spans() {
		name, _ := sp["name"].(string)
		switch name {
		case "gen_ai.chat":
			prov, _ := attrStr(sp, "gen_ai.provider.name")
			if prov == "anthropic" && hasAttr(sp, "factory.cost.estimated_usd") {
				t.Fatalf("Claude gen_ai.chat span must not carry factory.cost.estimated_usd (R2.AC6)")
			}
		case "agent.turn", "agent.session":
			if hasAttr(sp, "factory.cost.estimated_usd") {
				t.Fatalf("%s span must not carry factory.cost.estimated_usd", name)
			}
		}
	}
}

func TestSessionAttribution_R17_AC10_MixedItemAndRoundBothOrders(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "X", Worktrees: []string{"wt/repo/core"}})
	registerCostAttributionHook(t)

	// 1. Round -> X
	e.writeClaude("round-then-x.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"srx","agentName":"a-rx","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":"check status"}}`,
		`{"type":"assistant","sessionId":"srx","agentName":"a-rx","timestamp":"2026-01-01T00:00:02Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"round"}]}}`,
		`{"type":"user","sessionId":"srx","agentName":"a-rx","timestamp":"2026-01-01T00:00:03Z","message":{"role":"user","content":"Item X: go"}}`,
		`{"type":"assistant","sessionId":"srx","agentName":"a-rx","timestamp":"2026-01-01T00:00:04Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"item X"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.60}`,
	}, "\n")+"\n")

	// 2. X -> Round (X via path attribution without sticky prompt, followed by a no-path response).
	e.writeClaude("x-then-round.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sxr","agentName":"a-xr","timestamp":"2026-01-01T00:00:05Z","message":{"role":"user","content":"inspect repo"}}`,
		`{"type":"assistant","sessionId":"sxr","agentName":"a-xr","timestamp":"2026-01-01T00:00:06Z","message":{"id":"m3","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"wt/repo/core/a.go"}}]}}`,
		`{"type":"user","sessionId":"sxr","agentName":"a-xr","timestamp":"2026-01-01T00:00:07Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`,
		`{"type":"user","sessionId":"sxr","agentName":"a-xr","timestamp":"2026-01-01T00:00:08Z","message":{"role":"user","content":"summarize round"}}`,
		`{"type":"assistant","sessionId":"sxr","agentName":"a-xr","timestamp":"2026-01-01T00:00:09Z","message":{"id":"m4","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"round summary"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.70}`,
	}, "\n")+"\n")

	// 3. Pure-round contrast.
	e.writeClaude("pure-round.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sr","agentName":"a-round","timestamp":"2026-01-01T00:00:10Z","message":{"role":"user","content":"round only"}}`,
		`{"type":"assistant","sessionId":"sr","agentName":"a-round","timestamp":"2026-01-01T00:00:11Z","message":{"id":"m5","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"done"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.30}`,
	}, "\n")+"\n")

	// 4. Single-item X contrast.
	e.writeClaude("pure-x.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sx","agentName":"a-x","timestamp":"2026-01-01T00:00:12Z","message":{"role":"user","content":"Item X: only"}}`,
		`{"type":"assistant","sessionId":"sx","agentName":"a-x","timestamp":"2026-01-01T00:00:13Z","message":{"id":"m6","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"done"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.40}`,
	}, "\n")+"\n")

	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byAgent := map[string]costDataPoint{}
	for _, pt := range collectCostPoints(t, e.collector) {
		byAgent[pt.Attrs["agent.name"]] = pt
	}
	if len(byAgent) != 4 {
		t.Fatalf("got %d agent cost points, want 4: %+v", len(byAgent), byAgent)
	}
	for _, name := range []string{"a-rx", "a-xr"} {
		pt := byAgent[name]
		if pt.Attrs["factory.cost.attribution"] != "mixed" || pt.Attrs["gen_ai.provider.name"] != "anthropic" {
			t.Fatalf("%s must be mixed, got %+v", name, pt)
		}
		if _, has := pt.Attrs["factory.item.id"]; has {
			t.Fatalf("%s must omit factory.item.id: %+v", name, pt.Attrs)
		}
		if _, has := pt.Attrs["gen_ai.request.model"]; has {
			t.Fatalf("%s must omit gen_ai.request.model: %+v", name, pt.Attrs)
		}
	}
	if _, has := byAgent["a-round"].Attrs["factory.item.id"]; has {
		t.Fatalf("pure-round must omit factory.item.id: %+v", byAgent["a-round"])
	}
	if _, has := byAgent["a-round"].Attrs["factory.cost.attribution"]; has {
		t.Fatalf("pure-round must omit factory.cost.attribution: %+v", byAgent["a-round"])
	}
	if byAgent["a-x"].Attrs["factory.item.id"] != "X" {
		t.Fatalf("single-item X attrs = %+v", byAgent["a-x"].Attrs)
	}
	if _, has := byAgent["a-x"].Attrs["factory.cost.attribution"]; has {
		t.Fatalf("single-item X must omit factory.cost.attribution: %+v", byAgent["a-x"].Attrs)
	}
}

func TestSessionAttribution_R17_AC11_CrossCycleRestartReopenAndDelta(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "X"}, testItemSpec{ID: "Y"})
	registerCostAttributionHook(t)

	// (a) Cycle 1: response on X only (with a user prompt afterward so it finalizes during cycle 1).
	clMixed := e.writeClaude("mixed.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sm","agentName":"t-mix","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":"Item X: start"}}`,
		`{"type":"assistant","sessionId":"sm","agentName":"t-mix","timestamp":"2026-01-01T00:00:02Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":10},"content":[{"type":"text","text":"X done"}]}}`,
		`{"type":"user","sessionId":"sm","agentName":"t-mix","timestamp":"2026-01-01T00:00:03Z","message":{"role":"user","content":"Item Y: next"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(collectCostPoints(t, e.collector)) != 0 {
		t.Fatalf("open session must emit 0 cost points")
	}

	// Restart (fresh ExportPass reading persisted cursors.json): response on Y + cost-state 1.25 + final.
	e.collector.Reset()
	e.appendFile(clMixed, strings.Join([]string{
		`{"type":"assistant","sessionId":"sm","agentName":"t-mix","timestamp":"2026-01-01T00:00:05Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":10},"content":[{"type":"text","text":"Y done"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	pts1 := collectCostPoints(t, e.collector)
	if len(pts1) != 1 || !approxEqual(pts1[0].Value, 1.25) || pts1[0].Attrs["factory.cost.attribution"] != "mixed" {
		t.Fatalf("cycle 2 mixed point = %+v, want 1.25 mixed", pts1)
	}
	if _, has := pts1[0].Attrs["factory.item.id"]; has {
		t.Fatalf("mixed must omit factory.item.id: %+v", pts1[0].Attrs)
	}

	// (b) Reopen mixed session across restart at 2.00 -> emits only +0.75 on same mixed series with delta continuity.
	e.collector.Reset()
	e.appendFile(clMixed, strings.Join([]string{
		`{"type":"user","sessionId":"sm","agentName":"t-mix","timestamp":"2026-01-01T00:00:10Z","message":{"role":"user","content":"Item Y: more"}}`,
		`{"type":"assistant","sessionId":"sm","agentName":"t-mix","timestamp":"2026-01-01T00:00:12Z","message":{"id":"m3","model":"cm","usage":{"output_tokens":10},"content":[{"type":"text","text":"more done"}]}}`,
		`{"type":"cost-state","totalCostUSD":2.00}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	pts2 := collectCostPoints(t, e.collector)
	if len(pts2) != 1 || !approxEqual(pts2[0].Value, 0.75) || pts2[0].Attrs["factory.cost.attribution"] != "mixed" {
		t.Fatalf("reopened mixed delta = %+v, want 0.75 mixed", pts2)
	}
	if pts2[0].StartNano != pts1[0].TimeNano || pts2[0].TimeNano <= pts2[0].StartNano {
		t.Fatalf("mixed delta series continuity broken: a=(%d..%d) b=(%d..%d)",
			pts1[0].StartNano, pts1[0].TimeNano, pts2[0].StartNano, pts2[0].TimeNano)
	}

	// Another restart + export with nothing new emits 0 cost points.
	e.collector.Reset()
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	if got := collectCostPoints(t, e.collector); len(got) != 0 {
		t.Fatalf("idempotent restart export emitted %+v, want 0", got)
	}

	// (c) Single-item X ended at 1.00, then reopened on Y at 1.75 -> prior 1.00 on X untouched, only +0.75 on mixed.
	e.collector.Reset()
	clFlip := e.writeClaude("flip.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sf","agentName":"t-flip","timestamp":"2026-01-01T00:01:01Z","message":{"role":"user","content":"Item X: work"}}`,
		`{"type":"assistant","sessionId":"sf","agentName":"t-flip","timestamp":"2026-01-01T00:01:02Z","message":{"id":"fm1","model":"cm","usage":{"output_tokens":10},"content":[{"type":"text","text":"X"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.00}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	ptsFlip1 := collectCostPoints(t, e.collector)
	if len(ptsFlip1) != 1 || !approxEqual(ptsFlip1[0].Value, 1.00) || ptsFlip1[0].Attrs["factory.item.id"] != "X" {
		t.Fatalf("flip pass 1 = %+v, want 1.00 on X", ptsFlip1)
	}
	if _, has := ptsFlip1[0].Attrs["factory.cost.attribution"]; has {
		t.Fatalf("flip pass 1 must omit factory.cost.attribution: %+v", ptsFlip1[0].Attrs)
	}

	e.collector.Reset()
	e.appendFile(clFlip, strings.Join([]string{
		`{"type":"user","sessionId":"sf","agentName":"t-flip","timestamp":"2026-01-01T00:01:10Z","message":{"role":"user","content":"Item Y: work"}}`,
		`{"type":"assistant","sessionId":"sf","agentName":"t-flip","timestamp":"2026-01-01T00:01:12Z","message":{"id":"fm2","model":"cm","usage":{"output_tokens":10},"content":[{"type":"text","text":"Y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.75}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	ptsFlip2 := collectCostPoints(t, e.collector)
	if len(ptsFlip2) != 1 || !approxEqual(ptsFlip2[0].Value, 0.75) || ptsFlip2[0].Attrs["factory.cost.attribution"] != "mixed" {
		t.Fatalf("flip pass 2 = %+v, want +0.75 mixed", ptsFlip2)
	}
	if _, has := ptsFlip2[0].Attrs["factory.item.id"]; has {
		t.Fatalf("flip pass 2 mixed must omit factory.item.id: %+v", ptsFlip2[0].Attrs)
	}
}

func TestSessionAttribution_R17_AC12_AbsentOrEmptyEventsNoGuessing(t *testing.T) {
	for _, tc := range []struct {
		name       string
		writeEmpty bool
	}{
		{name: "absent", writeEmpty: false},
		{name: "empty", writeEmpty: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			registerCostAttributionHook(t)
			if tc.writeEmpty {
				if err := os.MkdirAll(filepath.Join(e.factory, "board"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(e.factory, "board", "events.jsonl"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			e.writeClaude("noguess.jsonl", strings.Join([]string{
				`{"type":"user","sessionId":"sn","agentName":"t-impl","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":"Item X: start"}}`,
				`{"type":"assistant","sessionId":"sn","agentName":"t-impl","timestamp":"2026-01-01T00:00:02Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"wt/repo/core/a.go"}}]}}`,
				`{"type":"user","sessionId":"sn","agentName":"t-impl","timestamp":"2026-01-01T00:00:03Z","message":{"role":"user","content":"Item Y: start"}}`,
				`{"type":"assistant","sessionId":"sn","agentName":"t-impl","timestamp":"2026-01-01T00:00:04Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"done"}]}}`,
				`{"type":"cost-state","totalCostUSD":1.25}`,
			}, "\n")+"\n")
			if err := e.export(true); err != nil {
				t.Fatal(err)
			}
			pts := collectCostPoints(t, e.collector)
			if len(pts) != 1 || !approxEqual(pts[0].Value, 1.25) {
				t.Fatalf("pts = %+v, want single 1.25 point", pts)
			}
			if pts[0].Attrs["gen_ai.provider.name"] != "anthropic" || pts[0].Attrs["agent.name"] != "t-impl" {
				t.Fatalf("attrs = %+v", pts[0].Attrs)
			}
			if _, has := pts[0].Attrs["factory.item.id"]; has {
				t.Fatalf("absent/empty events must not guess factory.item.id: %+v", pts[0].Attrs)
			}
			if _, has := pts[0].Attrs["factory.cost.attribution"]; has {
				t.Fatalf("absent/empty events must not emit factory.cost.attribution: %+v", pts[0].Attrs)
			}
		})
	}
}

func sameTimePtr(a, b *time.Time) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Equal(*b)
}

func sameFloatPtr(a, b *float64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return approxEqual(*a, *b)
}

func TestSessionAttribution_R21_AC1_AttributionAndReadUsageDifferential(t *testing.T) {
	// Part A: Reconcile ReadAttributed vs collector on R17.AC9 closed fixture (1.75) and after mixed reopen (2.50).
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "X"}, testItemSpec{ID: "Y"})
	e.writeTeam("t-pi\timplementer\tpi\nt-cl\treviewer\tclaude\n")
	registerCostAttributionHook(t)

	e.writePi("pi.jsonl", strings.Join([]string{
		`{"type":"session","id":"p1","timestamp":"2026-01-01T00:00:01Z"}`,
		`{"type":"session_info","name":"t-pi","timestamp":"2026-01-01T00:00:01Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","timestamp":1767225603000,"durationMs":200,"usage":{"input":10,"output":20,"cost":{"total":0.25}}}}`,
		`{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:04Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-01-01T00:00:05Z","message":{"role":"assistant","model":"m1","timestamp":1767225605000,"durationMs":100,"usage":{"input":5,"output":10,"cost":{"total":0.05}}}}`,
		`{"type":"message","id":"u3","timestamp":"2026-01-01T00:00:06Z","message":{"role":"user","content":"Item Y: implement"}}`,
		`{"type":"message","id":"a3","timestamp":"2026-01-01T00:00:07Z","message":{"role":"assistant","model":"m1","timestamp":1767225607000,"durationMs":150,"usage":{"input":8,"output":12,"cost":{"total":0.20}}}}`,
	}, "\n")+"\n")

	clPath := e.writeClaude("cl.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"c1","agentName":"t-cl","timestamp":"2026-01-01T00:00:10Z","message":{"role":"user","content":"Item X: review"}}`,
		`{"type":"assistant","sessionId":"c1","agentName":"t-cl","timestamp":"2026-01-01T00:00:11Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":10,"output_tokens":20},"content":[{"type":"text","text":"X"}]}}`,
		`{"type":"user","sessionId":"c1","agentName":"t-cl","timestamp":"2026-01-01T00:00:12Z","message":{"role":"user","content":"Item Y: review"}}`,
		`{"type":"assistant","sessionId":"c1","agentName":"t-cl","timestamp":"2026-01-01T00:00:13Z","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":15,"output_tokens":25},"content":[{"type":"text","text":"Y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n")+"\n")

	if err := e.export(true); err != nil {
		t.Fatal(err)
	}

	sumAttributed := func(rep *AttributedReport) (x, y, mixed, total float64) {
		for _, s := range rep.Sessions {
			if s.Kind == "pi" {
				for _, r := range s.Responses {
					if r.Cost == nil {
						continue
					}
					total += *r.Cost
					switch r.Item {
					case "X":
						x += *r.Cost
					case "Y":
						y += *r.Cost
					}
				}
			} else if s.Cost != nil {
				total += *s.Cost
				switch s.ItemAttr.Class {
				case AttributionValue:
					if s.ItemAttr.Value == "X" {
						x += *s.Cost
					} else if s.ItemAttr.Value == "Y" {
						y += *s.Cost
					}
				case AttributionMixed:
					mixed += *s.Cost
				}
			}
		}
		return
	}

	sumCollector := func(col *telemetrytest.Collector) (x, y, mixed, total float64) {
		for _, pt := range collectCostPoints(t, col) {
			total += pt.Value
			if id, ok := pt.Attrs["factory.item.id"]; ok {
				if id == "X" {
					x += pt.Value
				} else if id == "Y" {
					y += pt.Value
				}
			} else if pt.Attrs["factory.cost.attribution"] == "mixed" {
				mixed += pt.Value
			}
		}
		return
	}

	discOpts := DiscoverOptions{LookupEnv: func(k string) (string, bool) { v, ok := e.env[k]; return v, ok }}
	phaseFn := func(item string, startNano uint64) string {
		if item == "X" || item == "Y" {
			return "implementation"
		}
		return ""
	}
	rep1 := ReadAttributed(e.factory, e.realFactory, ReadAttributedOptions{
		Discover:         discOpts,
		IncludeSubagents: true,
		PhaseAt:          phaseFn,
	})
	ax1, ay1, am1, at1 := sumAttributed(rep1)
	cx1, cy1, cm1, ct1 := sumCollector(e.collector)
	if !approxEqual(ax1, 0.30) || !approxEqual(ay1, 0.20) || !approxEqual(am1, 1.25) || !approxEqual(at1, 1.75) {
		t.Fatalf("ReadAttributed 1 = (X=%.2f Y=%.2f mixed=%.2f total=%.2f), want 0.30/0.20/1.25/1.75", ax1, ay1, am1, at1)
	}
	if !approxEqual(ax1, cx1) || !approxEqual(ay1, cy1) || !approxEqual(am1, cm1) || !approxEqual(at1, ct1) {
		t.Fatalf("ReadAttributed vs collector mismatch: (%.2f,%.2f,%.2f,%.2f) vs (%.2f,%.2f,%.2f,%.2f)",
			ax1, ay1, am1, at1, cx1, cy1, cm1, ct1)
	}
	// Verify Role and RoleAttr from team.tsv.
	for _, s := range rep1.Sessions {
		if s.Agent == "t-pi" && (s.Role != "implementer" || s.RoleAttr != (DimensionAttribution{Class: AttributionValue, Value: "implementer"})) {
			t.Fatalf("pi role mismatch: %+v", s)
		}
		if s.Agent == "t-cl" && (s.Role != "reviewer" || s.RoleAttr != (DimensionAttribution{Class: AttributionValue, Value: "reviewer"})) {
			t.Fatalf("claude role mismatch: %+v", s)
		}
	}

	// Reopen mixed Claude session at 2.00 and reconcile again.
	e.appendFile(clPath, strings.Join([]string{
		`{"type":"user","sessionId":"c1","agentName":"t-cl","timestamp":"2026-01-01T00:00:20Z","message":{"role":"user","content":"Item Y: more"}}`,
		`{"type":"assistant","sessionId":"c1","agentName":"t-cl","timestamp":"2026-01-01T00:00:21Z","message":{"id":"cm3","model":"claude-opus","usage":{"input_tokens":5,"output_tokens":5},"content":[{"type":"text","text":"more"}]}}`,
		`{"type":"cost-state","totalCostUSD":2.00}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	rep2 := ReadAttributed(e.factory, e.realFactory, ReadAttributedOptions{
		Discover:         discOpts,
		IncludeSubagents: true,
		PhaseAt:          phaseFn,
	})
	ax2, ay2, am2, at2 := sumAttributed(rep2)
	cx2, cy2, cm2, ct2 := sumCollector(e.collector)
	if !approxEqual(ax2, 0.30) || !approxEqual(ay2, 0.20) || !approxEqual(am2, 2.00) || !approxEqual(at2, 2.50) {
		t.Fatalf("ReadAttributed 2 = (X=%.2f Y=%.2f mixed=%.2f total=%.2f), want 0.30/0.20/2.00/2.50", ax2, ay2, am2, at2)
	}
	if !approxEqual(ax2, cx2) || !approxEqual(ay2, cy2) || !approxEqual(am2, cm2) || !approxEqual(at2, ct2) {
		t.Fatalf("ReadAttributed vs collector mismatch after reopen: (%.2f,%.2f,%.2f,%.2f) vs (%.2f,%.2f,%.2f,%.2f)",
			ax2, ay2, am2, at2, cx2, cy2, cm2, ct2)
	}

	// Part B & C: Main-file isSidechain:true skipped, subagent isSidechain:true kept,
	// multi-model ModelAttr=mixed, missing model "-" -> AttributionNone, and QueuedPromptText flush order.
	e2 := newTestEnv(t)
	e2.writeItems(testItemSpec{ID: "X"}, testItemSpec{ID: "Y"})
	clMain := e2.writeClaude("edge.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"s-edge","agentName":"t-edge","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":"Item X: first"}}`,
		`{"type":"assistant","isSidechain":true,"sessionId":"s-edge","agentName":"t-edge","timestamp":"2026-01-01T00:00:02Z","message":{"id":"side-main","model":"claude-side","usage":{"input_tokens":999,"output_tokens":999},"content":[{"type":"text","text":"skip me"}]}}`,
		`{"type":"assistant","sessionId":"s-edge","agentName":"t-edge","timestamp":"2026-01-01T00:00:03Z","message":{"id":"m1","model":"claude-a","usage":{"input_tokens":10,"output_tokens":20},"content":[{"type":"text","text":"X work"}]}}`,
		`{"type":"attachment","timestamp":"2026-01-01T00:00:04Z","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"Item Y: queued next"}}`,
		`{"type":"assistant","sessionId":"s-edge","agentName":"t-edge","timestamp":"2026-01-01T00:00:05Z","message":{"id":"m2","model":"claude-a","usage":{"input_tokens":5,"output_tokens":5},"content":[{"type":"text","text":"Y work"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.00}`,
	}, "\n")+"\n")
	// Add subagent file with isSidechain:true and a second model -> ModelAttr must be AttributionMixed.
	subDir := filepath.Join(strings.TrimSuffix(clMain, ".jsonl"), "subagents")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	subLines := strings.Join([]string{
		`{"type":"assistant","isSidechain":true,"agentName":"ignored-sub","timestamp":"2026-01-01T00:00:06Z","message":{"id":"sub1","model":"claude-b","usage":{"input_tokens":3,"output_tokens":7},"content":[{"type":"tool_use","name":"Read","input":{}}]}}`,
		`{"type":"cost-state","totalCostUSD":99.00}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(subDir, "sub1.jsonl"), []byte(subLines), 0o644); err != nil {
		t.Fatal(err)
	}
	// Add a pi session with missing model -> ModelAttr must be AttributionNone (not Value{"-"}).
	e2.writePi("nomodel.jsonl", strings.Join([]string{
		`{"type":"message","id":"a1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","usage":{"output":5}}}`,
	}, "\n")+"\n")

	discOpts2 := DiscoverOptions{LookupEnv: func(k string) (string, bool) { v, ok := e2.env[k]; return v, ok }}
	repEdge := ReadAttributed(e2.factory, e2.realFactory, ReadAttributedOptions{
		Discover:         discOpts2,
		IncludeSubagents: true,
	})
	var clEdge, piNoModel *AttributedSession
	for i := range repEdge.Sessions {
		s := &repEdge.Sessions[i]
		if s.File == "edge.jsonl" {
			clEdge = s
		} else if s.File == "nomodel.jsonl" {
			piNoModel = s
		}
	}
	if clEdge == nil || piNoModel == nil {
		t.Fatalf("missing edge sessions: %+v", repEdge.Sessions)
	}
	if len(clEdge.Responses) != 3 {
		t.Fatalf("expected 3 responses (2 main + 1 subagent, main isSidechain skipped), got %d: %+v", len(clEdge.Responses), clEdge.Responses)
	}
	// Verify QueuedPromptText flush order: m1 attributed to X, m2 attributed to Y, subagent attributed to "" with Subagent=true.
	if clEdge.Responses[0].Item != "X" || clEdge.Responses[1].Item != "Y" || !clEdge.Responses[2].Subagent || clEdge.Responses[2].Item != "" {
		t.Fatalf("QueuedPromptText / subagent attribution mismatch: %+v", clEdge.Responses)
	}
	if clEdge.Agent != "t-edge" || clEdge.Cost == nil || !approxEqual(*clEdge.Cost, 1.00) {
		t.Fatalf("subagent leaked agentName or cost-state: agent=%q cost=%v", clEdge.Agent, clEdge.Cost)
	}
	if clEdge.ModelAttr.Class != AttributionMixed {
		t.Fatalf("multi-model (main + subagent) ModelAttr = %+v, want AttributionMixed", clEdge.ModelAttr)
	}
	if clEdge.RoleAttr.Class != AttributionNone || clEdge.Role != "" {
		t.Fatalf("unlisted agent RoleAttr = %+v, want AttributionNone", clEdge.RoleAttr)
	}
	if piNoModel.Responses[0].Model != "-" || piNoModel.ModelAttr.Class != AttributionNone {
		t.Fatalf("missing model = %q attr=%+v, want '-' and AttributionNone", piNoModel.Responses[0].Model, piNoModel.ModelAttr)
	}

	// Verify IncludeSubagents: false excludes <stem>/subagents/*.jsonl (1.5).
	repNoSub := ReadAttributed(e2.factory, e2.realFactory, ReadAttributedOptions{
		Discover:         discOpts2,
		IncludeSubagents: false,
	})
	var clEdgeNoSub *AttributedSession
	for i := range repNoSub.Sessions {
		if repNoSub.Sessions[i].File == "edge.jsonl" {
			clEdgeNoSub = &repNoSub.Sessions[i]
		}
	}
	if clEdgeNoSub == nil || len(clEdgeNoSub.Responses) != 2 {
		t.Fatalf("IncludeSubagents=false: edge.jsonl = %+v, want 2 main responses only", clEdgeNoSub)
	}
	for _, r := range clEdgeNoSub.Responses {
		if r.Subagent {
			t.Fatalf("IncludeSubagents=false returned subagent response: %+v", r)
		}
	}
	if clEdgeNoSub.ModelAttr != (DimensionAttribution{Class: AttributionValue, Value: "claude-a"}) {
		t.Fatalf("IncludeSubagents=false ModelAttr = %+v, want {Value, claude-a}", clEdgeNoSub.ModelAttr)
	}

	// Part D: Differential check — ReadAttributed vs ReadUsage across all 4 conflict cases,
	// contiguous & non-contiguous multi-line Claude message.id, invalid UTF-8, EOF cost-state without \n,
	// subagents with isSidechain:true, zero-response exclusion, and --since.
	eDiff := newTestEnv(t)
	eDiff.writeItems(testItemSpec{ID: "X", Worktrees: []string{"wt/repo/core"}})

	// Pi fixture: raw uncached input, id-less toolCall, outer timestamp != message.timestamp,
	// outer timestamp omitted falling back to message.timestamp, compaction, invalid UTF-8 bytes in line.
	piDiffBytes := bytes.Join([][]byte{
		[]byte(`{"type":"session_info","name":"diff-pi","timestamp":"2026-11-20T10:00:00Z"}`),
		[]byte(`{"type":"model_change","modelId":"pi-fallback","timestamp":"2026-11-20T10:00:01Z"}`),
		[]byte(`{"type":"compaction","timestamp":"2026-11-20T10:02:00Z"}`),
		// Invalid UTF-8 byte \xff inside text alongside outer timestamp != inner message.timestamp and id-less toolCall:
		append(append([]byte(`{"type":"message","id":"p1","timestamp":"2026-11-20T10:05:00Z","message":{"role":"assistant","model":"pi-m1","timestamp":1735689600000,"usage":{"input":10000,"cacheRead":200000,"cacheWrite":50000,"output":500,"cost":{"total":0.12}},"content":[{"type":"text","text":"bad `), 0xff), []byte(` utf8"},{"type":"toolCall","name":"bash","arguments":{"command":"ls"}}]}}`)...),
		// Outer timestamp omitted -> falls back to message.timestamp (2026-11-20T10:06:00Z = 1795169160000ms), numeric cost directly:
		[]byte(`{"type":"message","id":"p2","message":{"role":"assistant","timestamp":1795169160000,"usage":{"input":300,"cacheRead":1000,"cacheWrite":200,"output":40,"cost":0.03},"content":[{"type":"toolCall","id":"tc2","name":"read","arguments":{"path":"wt/repo/core/a.go"}}]}}`),
	}, []byte("\n"))
	piDiffBytes = append(piDiffBytes, '\n')
	if err := os.WriteFile(filepath.Join(eDiff.piDirFor(eDiff.factory), "diff-pi.jsonl"), piDiffBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	// Zero-response pi session (must be excluded by both ReadAttributed and costs).
	eDiff.writePi("zero-pi.jsonl", `{"type":"session_info","name":"empty-pi","timestamp":"2026-11-20T10:00:00Z"}`+"\n")

	// Claude fixture: raw uncached input_tokens, contiguous multi-line message.id where line 2 omits usage
	// and adds id-less tool_use, non-contiguous late line sharing message.id adding another tool_use,
	// invalid UTF-8 byte, compaction, subagent with isSidechain:true, and EOF cost-state WITHOUT trailing \n.
	clDiffPath := filepath.Join(eDiff.claudeDirFor(eDiff.factory), "diff-cl.jsonl")
	clDiffBytes := bytes.Join([][]byte{
		[]byte(`{"type":"user","sessionId":"sd","agentName":"diff-cl","timestamp":"2026-11-20T10:01:00Z","message":{"role":"user","content":"Item X: diff"}}`),
		[]byte(`{"type":"system","subtype":"compact_boundary","timestamp":"2026-11-20T10:03:00Z"}`),
		append(append([]byte(`{"type":"assistant","sessionId":"sd","agentName":"diff-cl","timestamp":"2026-11-20T10:04:00Z","message":{"id":"m1","model":"cl-m1","usage":{"input_tokens":15000,"cache_creation_input_tokens":500000,"cache_read_input_tokens":10000000,"output_tokens":500000},"content":[{"type":"text","text":"hi `), 0xfe), []byte(`"},{"type":"tool_use","name":"Bash","input":{"command":"echo 1"}}]}}`)...),
		// Contiguous line of m1 omitting usage and adding an id-bearing tool_use + id-less tool_use:
		[]byte(`{"type":"assistant","sessionId":"sd","agentName":"diff-cl","timestamp":"2026-11-20T10:04:05Z","message":{"id":"m1","model":"cl-m1","content":[{"type":"tool_use","id":"tu1","name":"Read","input":{"file_path":"wt/repo/core/b.go"}},{"type":"tool_use","name":"Grep","input":{}}]}}`),
		// Second response m2:
		[]byte(`{"type":"assistant","sessionId":"sd","agentName":"diff-cl","timestamp":"2026-11-20T10:07:00Z","message":{"id":"m2","model":"cl-m2","usage":{"input_tokens":200,"cache_creation_input_tokens":300,"cache_read_input_tokens":400,"output_tokens":50},"content":[{"type":"text","text":"done"}]}}`),
		// Non-contiguous late line sharing m1 adding one more tool_use:
		[]byte(`{"type":"assistant","sessionId":"sd","agentName":"diff-cl","timestamp":"2026-11-20T10:07:05Z","message":{"id":"m1","model":"cl-m1","content":[{"type":"tool_use","name":"Bash","input":{}}]}}`),
		// EOF cost-state WITHOUT trailing newline:
		[]byte(`{"type":"cost-state","totalCostUSD":1.85}`),
	}, []byte("\n"))
	if err := os.WriteFile(clDiffPath, clDiffBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	// Subagent with isSidechain:true and earlier timestamp (10:00:30Z) to exercise Started across subagents under --since.
	diffSubDir := filepath.Join(strings.TrimSuffix(clDiffPath, ".jsonl"), "subagents")
	if err := os.MkdirAll(diffSubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	diffSubLines := `{"type":"assistant","isSidechain":true,"timestamp":"2026-11-20T10:00:30Z","message":{"id":"sub-a","model":"cl-sub","usage":{"input_tokens":11,"cache_creation_input_tokens":22,"cache_read_input_tokens":33,"output_tokens":44},"content":[{"type":"tool_use","name":"Read","input":{}}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(diffSubDir, "sub-a.jsonl"), []byte(diffSubLines), 0o644); err != nil {
		t.Fatal(err)
	}
	// Zero-response Claude session (must be excluded).
	eDiff.writeClaude("zero-cl.jsonl", `{"type":"user","sessionId":"sz","agentName":"empty-cl","timestamp":"2026-11-20T10:00:00Z","message":{"role":"user","content":"hello"}}`+"\n")

	// Path-only Claude session (no sticky prompt): worktree path arrives on contiguous line 2 of message.id "pm1" (1.2).
	eDiff.writeClaude("path-cl.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sp","agentName":"path-cl","timestamp":"2026-11-20T10:05:00Z","message":{"role":"user","content":"inspect files"}}`,
		`{"type":"assistant","sessionId":"sp","agentName":"path-cl","timestamp":"2026-11-20T10:05:01Z","message":{"id":"pm1","model":"cl-m1","usage":{"input_tokens":10,"output_tokens":20},"content":[{"type":"text","text":"reading"}]}}`,
		`{"type":"assistant","sessionId":"sp","agentName":"path-cl","timestamp":"2026-11-20T10:05:02Z","message":{"id":"pm1","model":"cl-m1","content":[{"type":"tool_use","id":"ptu1","name":"Read","input":{"file_path":"wt/repo/core/c.go"}}]}}`,
		`{"type":"cost-state","totalCostUSD":0.45}`,
	}, "\n")+"\n")

	discDiff := DiscoverOptions{LookupEnv: func(k string) (string, bool) { v, ok := eDiff.env[k]; return v, ok }}
	sinceCut := time.Date(2026, 11, 20, 10, 4, 30, 0, time.UTC)
	diffPhaseAt := func(item string, startNano uint64) string {
		if item == "X" {
			return "implementation"
		}
		return ""
	}

	for _, since := range []*time.Time{nil, &sinceCut} {
		rep := ReadAttributed(eDiff.factory, eDiff.realFactory, ReadAttributedOptions{
			Discover:         discDiff,
			Since:            since,
			IncludeSubagents: true,
			PhaseAt:          diffPhaseAt,
		})
		files := DiscoverFiles(eDiff.factory, eDiff.realFactory, discDiff)
		wantByPath := map[string]UsageSummary{}
		for _, ref := range files {
			sum, err := ReadUsage(ref.Kind, ref.Path, ReadUsageOptions{Since: since, IncludeSubagents: true})
			if err != nil || sum.Responses == 0 {
				continue
			}
			wantByPath[ref.Path] = sum
		}
		if len(rep.Sessions) != len(wantByPath) {
			t.Fatalf("since=%v: ReadAttributed returned %d sessions, ReadUsage had %d", since, len(rep.Sessions), len(wantByPath))
		}
		for _, got := range rep.Sessions {
			want, ok := wantByPath[got.Path]
			if !ok {
				t.Fatalf("since=%v: unexpected session %s in ReadAttributed", since, got.Path)
			}
			var gotTools int
			var gotOut, gotCW, gotCR, gotIn int64
			gotModels := map[string]int{}
			for _, r := range got.Responses {
				gotTools += r.Tools
				gotOut += r.Output
				gotCW += r.CacheWrite
				gotCR += r.CacheRead
				gotIn += r.Input
				gotModels[r.Model]++
			}
			if len(got.Responses) != want.Responses ||
				gotTools != want.Tools ||
				gotOut != want.Output ||
				gotCW != want.CacheWrite ||
				gotCR != want.CacheRead ||
				gotIn != want.Input ||
				got.Compactions != want.Compactions ||
				got.Agent != want.Agent ||
				!sameTimePtr(got.Started, want.Started) ||
				!sameTimePtr(got.First, want.First) ||
				!sameTimePtr(got.Last, want.Last) ||
				!sameFloatPtr(got.Cost, want.Cost) {
				t.Fatalf("since=%v file=%s differential mismatch:\n  got:  resp=%d tools=%d out=%d cw=%d cr=%d in=%d comp=%d agent=%q started=%v first=%v last=%v cost=%v\n  want: resp=%d tools=%d out=%d cw=%d cr=%d in=%d comp=%d agent=%q started=%v first=%v last=%v cost=%v",
					since, got.File,
					len(got.Responses), gotTools, gotOut, gotCW, gotCR, gotIn, got.Compactions, got.Agent, got.Started, got.First, got.Last, got.Cost,
					want.Responses, want.Tools, want.Output, want.CacheWrite, want.CacheRead, want.Input, want.Compactions, want.Agent, want.Started, want.First, want.Last, want.Cost)
			}
			if len(gotModels) != len(want.Models) {
				t.Fatalf("since=%v file=%s models mismatch: got=%v want=%v", since, got.File, gotModels, want.Models)
			}
			for m, cnt := range want.Models {
				if gotModels[m] != cnt {
					t.Fatalf("since=%v file=%s model %q count=%d want %d", since, got.File, m, gotModels[m], cnt)
				}
			}
			// Non-vacuous hand-worked literal checks on the unfiltered pass.
			if since == nil {
				switch got.File {
				case "diff-pi.jsonl":
					wantFirst := time.Date(2026, 11, 20, 10, 5, 0, 0, time.UTC)
					if len(got.Responses) != 2 || gotIn != 10300 || gotTools != 2 || got.First == nil || !got.First.Equal(wantFirst) {
						t.Fatalf("diff-pi literal check failed: resp=%d in=%d tools=%d first=%v", len(got.Responses), gotIn, gotTools, got.First)
					}
					if got.Responses[0].StartNano != 1735689600_000_000_000 {
						t.Fatalf("diff-pi StartNano = %d, want inner message.timestamp 1735689600000000000", got.Responses[0].StartNano)
					}
					// Verify pi worktree-path item attribution without a sticky prompt (1.2).
					if got.Responses[1].Item != "X" || got.Responses[1].ItemSource != "path" {
						t.Fatalf("diff-pi p2 path attribution = (%q,%q), want (X,path)", got.Responses[1].Item, got.Responses[1].ItemSource)
					}
				case "diff-cl.jsonl":
					if len(got.Responses) != 3 || gotIn != 15211 || gotTools != 5 || got.Cost == nil || !approxEqual(*got.Cost, 1.85) {
						t.Fatalf("diff-cl literal check failed: resp=%d in=%d tools=%d cost=%v", len(got.Responses), gotIn, gotTools, got.Cost)
					}
					// Verify folded subagent does NOT pollute single-item ItemAttr or PhaseAttr (1.1).
					if got.ItemAttr != (DimensionAttribution{Class: AttributionValue, Value: "X"}) {
						t.Fatalf("diff-cl with folded subagent ItemAttr = %+v, want {Value, X}", got.ItemAttr)
					}
					if got.PhaseAttr != (DimensionAttribution{Class: AttributionValue, Value: "implementation"}) {
						t.Fatalf("diff-cl with folded subagent PhaseAttr = %+v, want {Value, implementation}", got.PhaseAttr)
					}
				case "path-cl.jsonl":
					// Verify Claude contiguous multi-line worktree-path attribution without sticky prompt (1.2).
					if len(got.Responses) != 1 || got.Responses[0].Item != "X" || got.Responses[0].ItemSource != "path" {
						t.Fatalf("path-cl attribution = %+v, want single response with Item=X ItemSource=path", got.Responses)
					}
					if got.ItemAttr != (DimensionAttribution{Class: AttributionValue, Value: "X"}) {
						t.Fatalf("path-cl ItemAttr = %+v, want {Value, X}", got.ItemAttr)
					}
				}
			} else if got.File == "diff-cl.jsonl" {
				if got.Cost != nil {
					t.Fatalf("diff-cl with pre-since subagent must have Cost=nil, got %v", *got.Cost)
				}
			}
		}
	}
}

func snapshotDirTree(t *testing.T, root string) map[string]struct {
	bytes []byte
	mtime int64
} {
	t.Helper()
	snap := map[string]struct {
		bytes []byte
		mtime int64
	}{}
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return snap
	}
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		snap[rel] = struct {
			bytes []byte
			mtime int64
		}{bytes: b, mtime: info.ModTime().UnixNano()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestSessionAttribution_R21_AC2_ReadOnlyNoCursorOrNetworkTouch(t *testing.T) {
	// Subtest 1: OTEL_EXPORTER_OTLP_ENDPOINT set + pre-existing cursors.json -> zero bytes/mtime/network change.
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "X"})
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"s1","agentName":"t-impl","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":"Item X: work"}}`,
		`{"type":"assistant","sessionId":"s1","agentName":"t-impl","timestamp":"2026-01-01T00:00:02Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"ok"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.50}`,
	}, "\n")+"\n")
	stateDir := filepath.Join(e.factory, "state", "telemetry")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "cursors.json"), []byte(`{"version":1,"sources":{},"series":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	beforeState := snapshotDirTree(t, stateDir)
	beforeSessions := snapshotDirTree(t, e.home)

	rep := ReadAttributed(e.factory, e.realFactory, ReadAttributedOptions{
		Discover:         DiscoverOptions{LookupEnv: func(k string) (string, bool) { v, ok := e.env[k]; return v, ok }},
		IncludeSubagents: true,
	})
	if len(rep.Sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(rep.Sessions))
	}
	if len(e.collector.Requests()) != 0 {
		t.Fatalf("ReadAttributed sent %d HTTP requests, want 0", len(e.collector.Requests()))
	}

	afterState := snapshotDirTree(t, stateDir)
	afterSessions := snapshotDirTree(t, e.home)
	if len(beforeState) != len(afterState) {
		t.Fatalf("state/telemetry/ file count changed: %d -> %d", len(beforeState), len(afterState))
	}
	for k, bv := range beforeState {
		av, ok := afterState[k]
		if !ok || !bytes.Equal(bv.bytes, av.bytes) || bv.mtime != av.mtime {
			t.Fatalf("state/telemetry/%s modified by ReadAttributed", k)
		}
	}
	if len(beforeSessions) != len(afterSessions) {
		t.Fatalf("session files count changed: %d -> %d", len(beforeSessions), len(afterSessions))
	}
	for k, bv := range beforeSessions {
		av, ok := afterSessions[k]
		if !ok || !bytes.Equal(bv.bytes, av.bytes) || bv.mtime != av.mtime {
			t.Fatalf("session file %s modified by ReadAttributed", k)
		}
	}

	// Subtest 2: state/telemetry/ absent and telemetry disabled -> stays absent.
	e2 := newTestEnv(t)
	delete(e2.env, "OTEL_EXPORTER_OTLP_ENDPOINT")
	e2.writePi("p.jsonl", `{"type":"message","id":"a1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","usage":{"output":5,"cost":{"total":0.10}}}}`+"\n")
	rep2 := ReadAttributed(e2.factory, e2.realFactory, ReadAttributedOptions{
		Discover:         DiscoverOptions{LookupEnv: func(k string) (string, bool) { v, ok := e2.env[k]; return v, ok }},
		IncludeSubagents: true,
	})
	if len(rep2.Sessions) != 1 {
		t.Fatalf("expected 1 pi session offline, got %d", len(rep2.Sessions))
	}
	if _, err := os.Stat(filepath.Join(e2.factory, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry/ must remain absent, stat err=%v", err)
	}
}

func TestSessionAttribution_R21_AC3_AbsentEmptyUnreadableContextNoGuessing(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, e *testEnv)
	}{
		{
			name:  "absent",
			setup: func(t *testing.T, e *testEnv) {},
		},
		{
			name: "empty",
			setup: func(t *testing.T, e *testEnv) {
				if err := os.MkdirAll(filepath.Join(e.factory, "board"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(e.factory, "board", "events.jsonl"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(e.factory, "team.tsv"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "unreadable",
			setup: func(t *testing.T, e *testEnv) {
				if err := os.MkdirAll(filepath.Join(e.factory, "board", "events.jsonl"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Join(e.factory, "team.tsv"), 0o755); err != nil {
					t.Fatal(err)
				}
				if os.Geteuid() != 0 {
					_ = os.Chmod(filepath.Join(e.factory, "board", "events.jsonl"), 0o000)
					_ = os.Chmod(filepath.Join(e.factory, "team.tsv"), 0o000)
					t.Cleanup(func() {
						_ = os.Chmod(filepath.Join(e.factory, "board", "events.jsonl"), 0o755)
						_ = os.Chmod(filepath.Join(e.factory, "team.tsv"), 0o755)
					})
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			tc.setup(t, e)
			e.writeClaude("c.jsonl", strings.Join([]string{
				`{"type":"user","sessionId":"s1","agentName":"t-impl","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":"Item X: implement"}}`,
				`{"type":"assistant","sessionId":"s1","agentName":"t-impl","timestamp":"2026-01-01T00:00:02Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"wt/repo/core/a.go"}}]}}`,
				`{"type":"cost-state","totalCostUSD":0.75}`,
			}, "\n")+"\n")

			rep := ReadAttributed(e.factory, e.realFactory, ReadAttributedOptions{
				Discover:         DiscoverOptions{LookupEnv: func(k string) (string, bool) { v, ok := e.env[k]; return v, ok }},
				IncludeSubagents: true,
				PhaseAt: func(item string, startNano uint64) string {
					if item != "" {
						return "implementation"
					}
					return ""
				},
			})
			if len(rep.Sessions) != 1 {
				t.Fatalf("expected 1 readable session, got %d", len(rep.Sessions))
			}
			s := rep.Sessions[0]
			if s.Cost == nil || !approxEqual(*s.Cost, 0.75) {
				t.Fatalf("cost = %v, want 0.75", s.Cost)
			}
			if s.Role != "" || s.RoleAttr.Class != AttributionNone || s.ItemAttr.Class != AttributionNone || s.PhaseAttr.Class != AttributionNone {
				t.Fatalf("guessed attribution when context %s: %+v", tc.name, s)
			}
			if len(s.Responses) != 1 || s.Responses[0].Item != "" || s.Responses[0].ItemSource != "" || s.Responses[0].Phase != "" {
				t.Fatalf("guessed response attribution: %+v", s.Responses)
			}
		})
	}
}

func TestSessionAttribution_R21_AC4_SingleItemMultiPhaseSession(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "X"})

	t0 := uint64(1767225600) * 1_000_000_000 // 2026-01-01T00:00:00Z
	// Place spec -> implementation boundary between first user prompt (00:00:10Z) and first assistant line (00:00:15Z)
	// so StartNano must use prior line's lastTime (00:00:10Z -> spec), not assistant moment (00:00:15Z -> implementation) (1.3).
	t1 := uint64(1767225612) * 1_000_000_000 // 2026-01-01T00:00:12Z
	phaseAt := func(item string, startNano uint64) string {
		if item != "X" {
			return ""
		}
		if startNano >= t1 {
			return "implementation"
		}
		if startNano >= t0 {
			return "spec"
		}
		return ""
	}

	e.writeClaude("multiphase.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"mp","agentName":"t-dev","timestamp":"2026-01-01T00:00:10Z","message":{"role":"user","content":"Item X: write spec"}}`,
		`{"type":"assistant","sessionId":"mp","agentName":"t-dev","timestamp":"2026-01-01T00:00:15Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":10},"content":[{"type":"text","text":"spec done"}]}}`,
		`{"type":"user","sessionId":"mp","agentName":"t-dev","timestamp":"2026-01-01T00:01:10Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"assistant","sessionId":"mp","agentName":"t-dev","timestamp":"2026-01-01T00:01:15Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":20},"content":[{"type":"text","text":"impl done"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.00}`,
	}, "\n")+"\n")

	rep := ReadAttributed(e.factory, e.realFactory, ReadAttributedOptions{
		Discover:         DiscoverOptions{LookupEnv: func(k string) (string, bool) { v, ok := e.env[k]; return v, ok }},
		IncludeSubagents: true,
		PhaseAt:          phaseAt,
	})
	if len(rep.Sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(rep.Sessions))
	}
	s := rep.Sessions[0]
	if s.ItemAttr != (DimensionAttribution{Class: AttributionValue, Value: "X"}) {
		t.Fatalf("ItemAttr = %+v, want {Value, X}", s.ItemAttr)
	}
	if s.PhaseAttr.Class != AttributionMixed || s.PhaseAttr.Value != "" {
		t.Fatalf("PhaseAttr = %+v, want {Mixed, \"\"}", s.PhaseAttr)
	}
	if len(s.Responses) != 2 ||
		s.Responses[0].StartNano != 1767225610_000_000_000 || s.Responses[0].Phase != "spec" ||
		s.Responses[1].StartNano != 1767225670_000_000_000 || s.Responses[1].Phase != "implementation" {
		t.Fatalf("response StartNano/phases = %+v, want [1767225610e9/spec, 1767225670e9/implementation]", s.Responses)
	}
}

func TestSessionAttribution_R21_AC5_UnknownVsZeroVsMixedCosts(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "X"}, testItemSpec{ID: "Y"})

	// 1. Open Claude session (no cost-state): HasCostState=false, Cost=nil.
	e.writeClaude("1-open.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"s1","agentName":"a-open","timestamp":"2026-01-01T00:10:00Z","message":{"role":"user","content":"Item X: open"}}`,
		`{"type":"assistant","sessionId":"s1","agentName":"a-open","timestamp":"2026-01-01T00:10:05Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"still running"}]}}`,
	}, "\n")+"\n")

	// 2. Closed Claude session starting before --since (main response at 00:01, second at 00:10): HasCostState=true, Cost=nil.
	e.writeClaude("2-presince.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"s2","agentName":"a-pre","timestamp":"2026-01-01T00:01:00Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"early"}]}}`,
		`{"type":"assistant","sessionId":"s2","agentName":"a-pre","timestamp":"2026-01-01T00:10:05Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"in window"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.90}`,
	}, "\n")+"\n")

	// 3. Closed Claude session whose subagent started before --since: HasCostState=true, Cost=nil.
	preSubMain := e.writeClaude("3-presub.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"s3","agentName":"a-presub","timestamp":"2026-01-01T00:10:05Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"in window"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.80}`,
	}, "\n")+"\n")
	preSubDir := filepath.Join(strings.TrimSuffix(preSubMain, ".jsonl"), "subagents")
	if err := os.MkdirAll(preSubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(preSubDir, "early.jsonl"), []byte(
		`{"type":"assistant","isSidechain":true,"timestamp":"2026-01-01T00:02:00Z","message":{"id":"sm1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"early sub"}]}}`+"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. Closed Claude session with an untimestamped assistant response under --since: HasCostState=true, Cost=nil.
	e.writeClaude("4-untimestamped.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"s4","agentName":"a-nots","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"no ts"}]}}`,
		`{"type":"assistant","sessionId":"s4","agentName":"a-nots","timestamp":"2026-01-01T00:10:05Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"in window"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.70}`,
	}, "\n")+"\n")

	// 5. Closed mixed Claude session inside --since: HasCostState=true, Cost=*1.25, ItemAttr=Mixed, per-response Cost=nil.
	e.writeClaude("5-mixed.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"s5","agentName":"a-mix","timestamp":"2026-01-01T00:10:01Z","message":{"role":"user","content":"Item X: work"}}`,
		`{"type":"assistant","sessionId":"s5","agentName":"a-mix","timestamp":"2026-01-01T00:10:02Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"X"}]}}`,
		`{"type":"user","sessionId":"s5","agentName":"a-mix","timestamp":"2026-01-01T00:10:03Z","message":{"role":"user","content":"Item Y: work"}}`,
		`{"type":"assistant","sessionId":"s5","agentName":"a-mix","timestamp":"2026-01-01T00:10:04Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"Y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n")+"\n")

	// 6. Pi session with omitted / 0.00 cost: HasCostState=false, Cost=*0.0 (non-nil), per-response Cost=*0.0 (non-nil).
	e.writePi("6-pi-zero.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"a-pizero","timestamp":"2026-01-01T00:10:00Z"}`,
		`{"type":"message","id":"a1","timestamp":"2026-01-01T00:10:02Z","message":{"role":"assistant","model":"m1","usage":{"output":5}}}`,
		`{"type":"message","id":"a2","timestamp":"2026-01-01T00:10:03Z","message":{"role":"assistant","model":"m1","usage":{"output":5,"cost":{"total":0}}}}`,
	}, "\n")+"\n")

	since := time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC)
	rep := ReadAttributed(e.factory, e.realFactory, ReadAttributedOptions{
		Discover:         DiscoverOptions{LookupEnv: func(k string) (string, bool) { v, ok := e.env[k]; return v, ok }},
		Since:            &since,
		IncludeSubagents: true,
	})
	byFile := map[string]AttributedSession{}
	for _, s := range rep.Sessions {
		byFile[s.File] = s
	}
	if len(byFile) != 6 {
		t.Fatalf("got %d sessions, want 6: %+v", len(byFile), rep.Sessions)
	}

	if s := byFile["1-open.jsonl"]; s.HasCostState || s.Cost != nil {
		t.Fatalf("open claude = HasCostState:%v Cost:%v, want false/nil", s.HasCostState, s.Cost)
	}
	if s := byFile["2-presince.jsonl"]; !s.HasCostState || s.Cost != nil {
		t.Fatalf("pre-since claude = HasCostState:%v Cost:%v, want true/nil", s.HasCostState, s.Cost)
	}
	if s := byFile["3-presub.jsonl"]; !s.HasCostState || s.Cost != nil {
		t.Fatalf("pre-since subagent claude = HasCostState:%v Cost:%v, want true/nil", s.HasCostState, s.Cost)
	}
	if s := byFile["4-untimestamped.jsonl"]; !s.HasCostState || s.Cost != nil {
		t.Fatalf("untimestamped claude under --since = HasCostState:%v Cost:%v, want true/nil", s.HasCostState, s.Cost)
	}
	if s := byFile["5-mixed.jsonl"]; !s.HasCostState || s.Cost == nil || !approxEqual(*s.Cost, 1.25) || s.ItemAttr.Class != AttributionMixed {
		t.Fatalf("closed mixed claude = %+v, want HasCostState:true Cost:1.25 Mixed", s)
	} else {
		for _, r := range s.Responses {
			if r.Cost != nil {
				t.Fatalf("claude per-response Cost must be nil (R2.AC6), got %v", *r.Cost)
			}
		}
	}
	if s := byFile["6-pi-zero.jsonl"]; s.HasCostState || s.Cost == nil || !approxEqual(*s.Cost, 0.0) {
		t.Fatalf("pi zero cost = HasCostState:%v Cost:%v, want false/*0.0", s.HasCostState, s.Cost)
	} else {
		for _, r := range s.Responses {
			if r.Cost == nil || !approxEqual(*r.Cost, 0.0) {
				t.Fatalf("pi response cost must be non-nil *0.0, got %v", r.Cost)
			}
		}
	}
}
