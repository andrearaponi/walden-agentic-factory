package lifecycle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLifecycle_R3_AC1_FactoryItemsGaugeAndNormalizePhase(t *testing.T) {
	if got := NormalizePhase("waiting"); got != "other" {
		t.Fatalf("NormalizePhase(waiting) = %q, want other", got)
	}
	if got := NormalizePhase("**Round 0** (design)"); got != "round_0" {
		t.Fatalf("NormalizePhase(**Round 0** (design)) = %q, want round_0", got)
	}

	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.addItem("2026-12-04T09:00:02.000Z", "B")
	e.addItem("2026-12-04T09:00:03.000Z", "C")
	e.assignItem("2026-12-04T09:00:10.000Z", "A", "t-spec", "requirements")
	e.assignItem("2026-12-04T09:00:11.000Z", "B", "t-spec", "design")
	lastAt := "2026-12-04T09:00:12.500Z"
	e.assignItem(lastAt, "C", "t-rev", "round0")

	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	lastNano := mustNano(t, lastAt)
	pts := gaugePoints(t, e.collector.Metrics(), "factory.items")
	atLast := map[string]int64{}
	for _, pt := range pts {
		if pt.TimeNano == lastNano && pt.AsInt != nil {
			atLast[pt.Attrs["factory.item.phase"]] = *pt.AsInt
		}
	}
	if atLast["spec"] != 2 || atLast["round_0"] != 1 || atLast["queued"] != 0 {
		t.Fatalf("factory.items at last transition = %+v, want spec=2 round_0=1 queued=0", atLast)
	}
}

func TestLifecycle_R3_AC3_BlockingQuestionsExactPoints(t *testing.T) {
	e := newLCTestEnv(t)
	t0 := "2026-12-04T09:00:00.000Z"
	t1 := "2026-12-04T09:01:00.000Z"
	t2 := "2026-12-04T09:02:00.000Z"
	t3 := "2026-12-04T09:03:00.000Z"
	t4 := "2026-12-04T09:04:00.000Z"
	t5 := "2026-12-04T09:05:00.000Z"

	e.openLog(t0)
	e.appendEvent(t1, "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "q1",
	}, "")
	e.appendEvent(t2, "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 2, "audience": "operator", "blocking": true, "question": "q2",
	}, "")
	// Non-blocking question at t3 MUST NOT emit a factory.questions.blocking point!
	e.appendEvent(t3, "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 3, "audience": "operator", "blocking": false, "question": "q3", "default": "A",
	}, "")
	e.appendEvent(t4, "assistant", "question.answered", nil, nil, map[string]any{
		"number": 1, "answer": "yes", "by": "operator",
	}, "")
	e.appendEvent(t5, "assistant", "question.answered", nil, nil, map[string]any{
		"number": 2, "answer": "no", "by": "operator",
	}, "")

	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	pts := gaugePoints(t, e.collector.Metrics(), "factory.questions.blocking")
	wantTimes := []uint64{mustNano(t, t0), mustNano(t, t1), mustNano(t, t2), mustNano(t, t4), mustNano(t, t5)}
	wantVals := []int64{0, 1, 2, 1, 0}
	if len(pts) != len(wantVals) {
		t.Fatalf("got %d blocking points %+v, want %d", len(pts), pts, len(wantVals))
	}
	for i := range wantVals {
		if pts[i].TimeNano != wantTimes[i] || pts[i].AsInt == nil || *pts[i].AsInt != wantVals[i] {
			t.Fatalf("pt[%d] = (ts=%d val=%v), want (ts=%d val=%d)", i, pts[i].TimeNano, pts[i].AsInt, wantTimes[i], wantVals[i])
		}
	}
}

func TestLifecycle_R3_AC4_NonBlockingQuestionsExactPoints(t *testing.T) {
	e := newLCTestEnv(t)
	t0 := "2026-12-04T09:00:00.000Z"
	t1 := "2026-12-04T09:01:00.000Z"
	t2 := "2026-12-04T09:02:00.000Z"
	t3 := "2026-12-04T09:03:00.000Z"

	e.openLog(t0)
	e.appendEvent(t1, "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "q1",
	}, "")
	e.appendEvent(t2, "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 2, "audience": "operator", "blocking": false, "question": "q2", "default": "A",
	}, "")
	e.appendEvent(t3, "assistant", "question.answered", nil, nil, map[string]any{
		"number": 1, "answer": "yes", "by": "operator",
	}, "")

	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	pts := gaugePoints(t, e.collector.Metrics(), "factory.questions.non_blocking")
	if len(pts) != 2 {
		t.Fatalf("got %d non_blocking points %+v, want exactly 2 (log.opened and q2)", len(pts), pts)
	}
	if pts[0].TimeNano != mustNano(t, t0) || *pts[0].AsInt != 0 {
		t.Fatalf("pt[0] = %+v, want 0 at t0", pts[0])
	}
	if pts[1].TimeNano != mustNano(t, t2) || *pts[1].AsInt != 1 {
		t.Fatalf("pt[1] = %+v, want 1 at t2", pts[1])
	}
}

func setupPhaseSequence(e *lcTestEnv) (t0, t1, t2, t3 string) {
	t0 = "2026-12-04T09:00:00.000Z"
	t1 = "2026-12-04T09:05:00.000Z"
	t2 = "2026-12-04T09:10:00.000Z"
	t3 = "2026-12-04T09:20:00.000Z"
	e.openLog(t0)
	e.addItem(t0, "A")
	e.assignItem(t1, "A", "t-spec", "requirements")
	e.assignItem(t2, "A", "t-spec", "design") // intra-phase (still spec)
	e.assignItem(t3, "A", "t-rev", "round0")
	return t0, t1, t2, t3
}

func TestLifecycle_R4_AC1_ItemPhaseSpansAndNoIntraPhaseSpan(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	spans := spansByName(e.collector.Spans(), "item.phase")
	if len(spans) != 2 {
		t.Fatalf("cycle 1 got %d item.phase spans, want 2 (queued and spec)", len(spans))
	}
	e.collector.Reset()
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(e.collector.Spans()) != 0 {
		t.Fatalf("cycle 2 with nothing appended should emit 0 spans, got %d", len(e.collector.Spans()))
	}
}

func TestLifecycle_R4_AC2_ItemPhaseAttribute(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)
	e.assignItem("2026-12-04T09:30:00.000Z", "A", "t-impl", "implementation")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	spans := spansByName(e.collector.Spans(), "item.phase")
	want := []string{"queued", "spec", "round_0"}
	if len(spans) != len(want) {
		t.Fatalf("got %d spans, want %d", len(spans), len(want))
	}
	for i, w := range want {
		if got, _ := attrStr(spans[i], "factory.item.phase"); got != w {
			t.Fatalf("span[%d] factory.item.phase = %q, want %q", i, got, w)
		}
	}
}

func TestLifecycle_R4_AC3_ItemNextPhaseAttribute(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	spans := spansByName(e.collector.Spans(), "item.phase")
	if got, _ := attrStr(spans[0], "factory.item.next_phase"); got != "spec" {
		t.Fatalf("span[0] next_phase = %q, want spec", got)
	}
	if got, _ := attrStr(spans[1], "factory.item.next_phase"); got != "round_0" {
		t.Fatalf("span[1] next_phase = %q, want round_0", got)
	}
}

func TestLifecycle_R4_AC4_ItemPhaseExactStartAndEnd(t *testing.T) {
	e := newLCTestEnv(t)
	_, t1, _, t3 := setupPhaseSequence(e)
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	specSpan := spansByName(e.collector.Spans(), "item.phase")[1]
	s, end := spanTimes(t, specSpan)
	if s != mustNano(t, t1) || end != mustNano(t, t3) {
		t.Fatalf("spec span times = (%d, %d), want (%d, %d)", s, end, mustNano(t, t1), mustNano(t, t3))
	}
}

func TestLifecycle_R4_AC5_ItemPhaseTraceID(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	wantTrace := e.traceID("A")
	for _, sp := range spansByName(e.collector.Spans(), "item.phase") {
		if sp["traceId"] != wantTrace {
			t.Fatalf("traceId = %v, want %s", sp["traceId"], wantTrace)
		}
	}
}

func TestLifecycle_R4_AC6_EntrySeenTrue(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	for _, sp := range spansByName(e.collector.Spans(), "item.phase") {
		if v, ok := attrBool(sp, "factory.item.phase.entry_seen"); !ok || !v {
			t.Fatalf("factory.item.phase.entry_seen = (%v,%v), want true", v, ok)
		}
	}
}

func TestLifecycle_R4_AC7_ParentIsItemRoot(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	itemRoots := spansByName(e.collector.Spans(), "factory.item")
	if len(itemRoots) != 1 || itemRoots[0]["spanId"] != e.itemSpanID("A") {
		t.Fatalf("factory.item root mismatch: %+v", itemRoots)
	}
	for _, sp := range spansByName(e.collector.Spans(), "item.phase") {
		if sp["parentSpanId"] != itemRoots[0]["spanId"] {
			t.Fatalf("item.phase parentSpanId=%v, want %v", sp["parentSpanId"], itemRoots[0]["spanId"])
		}
	}
}

func TestLifecycle_R4_AC8_DeterministicSpanIDAcrossLifecycleReset(t *testing.T) {
	// Finding 1.6: verify exact integer formatSec6 truncation on sub-microsecond timestamp
	// 1764840000_000_000_999 (float64 %.6f would round up to .000001 instead of .000000).
	if got := formatSec6(1764840000_000_000_999); got != "1764840000.000000" {
		t.Fatalf("formatSec6(1764840000_000_000_999) = %q, want 1764840000.000000", got)
	}

	e := newLCTestEnv(t)
	t0, t1, _, _ := setupPhaseSequence(e)
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	first := spansByName(e.collector.Spans(), "item.phase")
	wantID0 := e.phaseSpanID("A", mustNano(t, t0), "queued")
	wantID1 := e.phaseSpanID("A", mustNano(t, t1), "spec")
	if first[0]["spanId"] != wantID0 || first[1]["spanId"] != wantID1 {
		t.Fatalf("first export spanIds = (%v, %v), want (%s, %s)", first[0]["spanId"], first[1]["spanId"], wantID0, wantID1)
	}

	// Corrupt lifecycle.json so it is renamed to .bad and re-exported.
	lcPath := filepath.Join(e.factory, "state", "telemetry", "lifecycle.json")
	if err := os.WriteFile(lcPath, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.collector.Reset()
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	second := spansByName(e.collector.Spans(), "item.phase")
	if len(second) != 2 {
		t.Fatalf("second export got %d spans, want 2", len(second))
	}
	for i := range first {
		if second[i]["spanId"] != first[i]["spanId"] ||
			second[i]["startTimeUnixNano"] != first[i]["startTimeUnixNano"] ||
			second[i]["endTimeUnixNano"] != first[i]["endTimeUnixNano"] {
			t.Fatalf("span[%d] mismatch after reset: %+v vs %+v", i, second[i], first[i])
		}
	}
}

func TestLifecycle_R4_AC9_ItemPhaseCarriesItemID(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	for _, sp := range spansByName(e.collector.Spans(), "item.phase") {
		if id, _ := attrStr(sp, "factory.item.id"); id != "A" {
			t.Fatalf("factory.item.id = %q, want A", id)
		}
		// Finding 1.6: item.phase spans carry factory.scope = "item".
		if sc, _ := attrStr(sp, "factory.scope"); sc != "item" {
			t.Fatalf("item.phase factory.scope = %q, want item", sc)
		}
	}
}

func TestLifecycle_R12_AC1_FoldTimelineTransitions(t *testing.T) {
	e := newLCTestEnv(t)
	t0, t1, _, t3 := setupPhaseSequence(e)
	tl := FoldTimeline(e.factory)
	trs := tl.Transitions("A")
	if len(trs) != 3 {
		t.Fatalf("got %d transitions %+v, want 3", len(trs), trs)
	}
	want := []PhaseTransition{
		{TimeNano: mustNano(t, t0), Item: "A", From: "", To: "queued"},
		{TimeNano: mustNano(t, t1), Item: "A", From: "queued", To: "spec"},
		{TimeNano: mustNano(t, t3), Item: "A", From: "spec", To: "round_0"},
	}
	for i := range want {
		if trs[i] != want[i] {
			t.Fatalf("tr[%d] = %+v, want %+v", i, trs[i], want[i])
		}
	}
}

func TestLifecycle_R12_AC2_IntraPhaseEventsNoTransitionOrSpan(t *testing.T) {
	e := newLCTestEnv(t)
	t0 := "2026-12-04T09:00:00.000Z"
	t1 := "2026-12-04T09:05:00.000Z"
	t2 := "2026-12-04T09:10:00.000Z"
	t3 := "2026-12-04T09:15:00.000Z"
	e.openLog(t0)
	e.addItem(t0, "A")
	e.assignItem(t1, "A", "t-spec", "requirements")
	e.assignItem(t2, "A", "t-spec", "design")
	e.assignItem(t3, "A", "t-spec", "tasks")

	tl := FoldTimeline(e.factory)
	if trs := tl.Transitions("A"); len(trs) != 2 {
		t.Fatalf("expected only 2 transitions (queued, spec), got %+v", trs)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	spans := spansByName(e.collector.Spans(), "item.phase")
	if len(spans) != 1 {
		t.Fatalf("expected only 1 item.phase span (queued), got %d", len(spans))
	}
}

func TestLifecycle_R12_AC4_InsertedCorruptLineAndTrailingCutTolerated(t *testing.T) {
	e := newLCTestEnv(t)
	t0 := "2026-12-04T09:00:00.000Z"
	t1 := "2026-12-04T09:05:00.000Z"
	t2 := "2026-12-04T09:10:00.000Z"
	e.openLog(t0)
	e.addItem(t0, "A")
	e.assignItem(t1, "A", "t-spec", "requirements")
	// Insert a corrupt non-JSON line between two valid phase transitions!
	e.appendRawLine("not json\n")
	e.assignItem(t2, "A", "t-impl", "implementation")
	// Append a trailing cut line without newline.
	e.appendRawLine(`{"seq":5,"at":"2026-12-04T09:15:00.000Z","type":`)

	before, err := os.ReadFile(e.eventsPath())
	if err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatalf("export failed on corrupt+cut log: %v", err)
	}
	tl := FoldTimeline(e.factory)
	if got := tl.PhaseAt("A", mustNano(t, "2026-12-04T09:06:00.000Z")); got != "spec" {
		t.Fatalf("PhaseAt after t1 = %q, want spec", got)
	}
	if got := tl.PhaseAt("A", mustNano(t, "2026-12-04T09:12:00.000Z")); got != "implementation" {
		t.Fatalf("PhaseAt after inserted not-json + t2 = %q, want implementation", got)
	}
	after, _ := os.ReadFile(e.eventsPath())
	if string(before) != string(after) {
		t.Fatalf("board/events.jsonl was modified")
	}
}

func TestLifecycle_R12_AC5_IgnoresStatusMarkdown(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)
	// Write a conflicting board/STATUS.md showing A in "delivered".
	statusMD := "## Items\n\n| # | Item | Feature | Phase | Holder |\n| --- | --- | --- | --- | --- |\n| 1 | A | feat-a | delivered | - |\n"
	if err := os.WriteFile(filepath.Join(e.factory, "board", "STATUS.md"), []byte(statusMD), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	spans := spansByName(e.collector.Spans(), "item.phase")
	if len(spans) != 2 {
		t.Fatalf("got %d spans, want 2", len(spans))
	}
	if next, _ := attrStr(spans[1], "factory.item.next_phase"); next != "round_0" {
		t.Fatalf("next_phase = %q, want round_0 (ignoring STATUS.md)", next)
	}
	tl := FoldTimeline(e.factory)
	if got := tl.PhaseAt("A", mustNano(t, "2026-12-04T09:25:00.000Z")); got != "round_0" {
		t.Fatalf("PhaseAt = %q, want round_0", got)
	}
}
