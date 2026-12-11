package sessions

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

func buildScratchRoundForR10(t *testing.T) *testEnv {
	t.Helper()
	e := newTestEnv(t)
	e.writeItems(
		testItemSpec{ID: "A", Worktrees: []string{"wt/repo/core"}},
		testItemSpec{ID: "C", Worktrees: []string{"wt/repo/extra"}},
	)
	e.writeTeam("wf-orch\torchestrator\tpi\nwf-impl\timplementer\tclaude\n")
	// Spool spans: one for item A (earlier start T=100), one for round (T=102).
	e.writeSpool(
		`{"v":1,"kind":"span","name":"lock.run","item":"A","start":1767225500,"end":1767225505,"attrs":{"lock.resource":"r"}}`,
		`{"v":1,"kind":"span","name":"lock.run","start":1767225502,"end":1767225504,"attrs":{"lock.resource":"r2"}}`,
	)
	// pi session for item A + compaction
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"session","id":"sp","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item A: go"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":1000,"usage":{"output":5},"content":[{"type":"toolCall","id":"pc1","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:05Z","message":{"role":"toolResult","toolCallId":"pc1","timestamp":1767225605000,"durationMs":2000,"content":"ok"}}`,
		`{"type":"compaction","id":"cmp1","timestamp":"2026-01-01T00:00:07Z","tokensBefore":10000}`,
	}, "\n")+"\n")
	// Claude session for item C + round
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sc","agentName":"wf-impl","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: go"}}`,
		`{"type":"assistant","sessionId":"sc","agentName":"wf-impl","timestamp":"2026-01-01T00:00:02Z","message":{"id":"cm1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"cc1","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","agentName":"wf-impl","timestamp":"2026-01-01T00:00:04Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"cc1","content":"ok"}]}}`,
	}, "\n")+"\n")
	return e
}

func countOutsideParent(t *testing.T, spans []map[string]any) int {
	t.Helper()
	byID := map[string]map[string]any{}
	for _, sp := range spans {
		byID[sp["spanId"].(string)] = sp
	}
	outside := 0
	for _, sp := range spans {
		pid, _ := sp["parentSpanId"].(string)
		if pid == "" {
			continue
		}
		parent, ok := byID[pid]
		if !ok {
			continue
		}
		cs, ce := spanTimes(t, sp)
		ps, pe := spanTimes(t, parent)
		if cs < ps || ce > pe {
			outside++
		}
	}
	return outside
}

func TestSessions_R10_AC1_FactoryItemRootsOnlyOnFinal(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "A"}, testItemSpec{ID: "B"}, testItemSpec{ID: "C"})
	e.writeSpool(`{"v":1,"kind":"span","name":"lock.run","item":"A","start":1767225600,"end":1767225601,"attrs":{}}`)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: go"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "factory.item")) != 0 {
		t.Fatalf("normal export must not emit factory.item")
	}
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	items := spansByName(e.collector.Spans(), "factory.item")
	if len(items) != 2 {
		t.Fatalf("expected 2 factory.item spans (A and C), got %d", len(items))
	}
	seen := map[string]bool{}
	for _, sp := range items {
		seen[sp["traceId"].(string)] = true
	}
	if !seen[e.traceID("A")] || !seen[e.traceID("C")] || seen[e.traceID("B")] {
		t.Fatalf("factory.item traces mismatch: %+v", seen)
	}
}

func TestSessions_R10_AC2_FactoryRoundRootMatchesTurnLink(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "C"})
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: go"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "factory.round")) != 0 {
		t.Fatalf("normal export must not emit factory.round")
	}
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	rounds := spansByName(e.collector.Spans(), "factory.round")
	turns := spansByName(e.collector.Spans(), "agent.turn")
	if len(rounds) != 1 || len(turns) != 1 {
		t.Fatalf("rounds=%d turns=%d", len(rounds), len(turns))
	}
	link := spanLinks(turns[0])[0]
	if rounds[0]["traceId"] != link.TraceID || rounds[0]["spanId"] != link.SpanID {
		t.Fatalf("factory.round (%v,%v) != turn link %+v", rounds[0]["traceId"], rounds[0]["spanId"], link)
	}
}

func TestSessions_R10_AC3_SessionParentIsRoot(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "C"})
	e.writePi("p1.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: go"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writePi("p2.jsonl", `{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	itemRoot := spansByName(e.collector.Spans(), "factory.item")[0]["spanId"]
	roundRoot := spansByName(e.collector.Spans(), "factory.round")[0]["spanId"]
	for _, sp := range spansByName(e.collector.Spans(), "agent.session") {
		if sp["traceId"] == e.traceID("C") {
			if sp["parentSpanId"] != itemRoot {
				t.Fatalf("item C session parent=%v, want %v", sp["parentSpanId"], itemRoot)
			}
		} else {
			if sp["parentSpanId"] != roundRoot {
				t.Fatalf("round session parent=%v, want %v", sp["parentSpanId"], roundRoot)
			}
		}
	}
}

func TestSessions_R10_AC4_NonSessionSpansParentPlacement(t *testing.T) {
	e := newTestEnv(t)
	e.writeSpool(
		`{"v":1,"kind":"span","name":"sp-item","item":"A","start":1767225600,"end":1767225601,"attrs":{}}`,
		`{"v":1,"kind":"span","name":"sp-round","start":1767225600,"end":1767225601,"attrs":{}}`,
		`{"v":1,"kind":"span","name":"sp-explicit","item":"A","parent_span_id":"0123456789abcdef","start":1767225600,"end":1767225601,"attrs":{}}`,
		`{"v":1,"kind":"span","name":"sp-bad-parent","item":"A","parent_span_id":"not-hex","start":1767225600,"end":1767225601,"attrs":{}}`,
	)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byName := map[string]map[string]any{}
	for _, sp := range e.collector.Spans() {
		byName[sp["name"].(string)] = sp
	}
	if byName["sp-item"]["parentSpanId"] != e.itemSpanID("A") {
		t.Fatalf("sp-item parent=%v, want %s", byName["sp-item"]["parentSpanId"], e.itemSpanID("A"))
	}
	if byName["sp-round"]["parentSpanId"] != e.roundSpanID() {
		t.Fatalf("sp-round parent=%v, want %s", byName["sp-round"]["parentSpanId"], e.roundSpanID())
	}
	if byName["sp-explicit"]["parentSpanId"] != "0123456789abcdef" {
		t.Fatalf("sp-explicit parent=%v", byName["sp-explicit"]["parentSpanId"])
	}
	if pid, _ := byName["sp-bad-parent"]["parentSpanId"].(string); pid != "" {
		t.Fatalf("sp-bad-parent should stay parentless, got %q", pid)
	}
}

func TestSessions_R10_AC5_FactoryItemSpanBounds(t *testing.T) {
	e := buildScratchRoundForR10(t)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	var itemA map[string]any
	for _, sp := range spansByName(e.collector.Spans(), "factory.item") {
		if sp["traceId"] == e.traceID("A") {
			itemA = sp
		}
	}
	s, end := spanTimes(t, itemA)
	// Earliest in A: spool span at 1767225500s; latest in A: compaction at 1767225607s.
	if s != 1767225500000000000 || end != 1767225607000000000 {
		t.Fatalf("factory.item A bounds = (%d, %d), want (1767225500000000000, 1767225607000000000)", s, end)
	}
}

func TestSessions_R10_AC6_FactoryRoundSpanBounds(t *testing.T) {
	e := buildScratchRoundForR10(t)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	all := e.collector.Spans()
	var minS, maxE uint64
	first := true
	var roundSpan map[string]any
	for _, sp := range all {
		if sp["name"] == "factory.round" {
			roundSpan = sp
			continue
		}
		if sp["name"] == "factory.item" {
			continue
		}
		s, end := spanTimes(t, sp)
		if first || s < minS {
			minS = s
		}
		if first || end > maxE {
			maxE = end
		}
		first = false
	}
	rs, re := spanTimes(t, roundSpan)
	if rs != minS || re != maxE {
		t.Fatalf("factory.round bounds (%d,%d) != min/max (%d,%d)", rs, re, minS, maxE)
	}
}

func TestSessions_R10_AC7_FactoryItemIDAttribute(t *testing.T) {
	e := buildScratchRoundForR10(t)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	for _, sp := range spansByName(e.collector.Spans(), "factory.item") {
		id, ok := attrStr(sp, "factory.item.id")
		if !ok || (id != "A" && id != "C") {
			t.Fatalf("unexpected factory.item.id = (%q,%v)", id, ok)
		}
	}
}

func TestSessions_R10_AC8_RootsSentOnceAcrossRepeatedFinal(t *testing.T) {
	e := buildScratchRoundForR10(t)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	e.collector.Reset()
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "factory.item")) != 0 || len(spansByName(e.collector.Spans(), "factory.round")) != 0 {
		t.Fatalf("second final must not re-send roots: %+v", e.collector.Spans())
	}
}

func TestSessions_R10_AC9_EveryChildInsideParentWithNegativeContrast(t *testing.T) {
	e := buildScratchRoundForR10(t)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	spans := e.collector.Spans()
	if len(spans) < 10 {
		t.Fatalf("expected full round spans, got %d", len(spans))
	}
	if out := countOutsideParent(t, spans); out != 0 {
		t.Fatalf("expected 0 spans outside parent, got %d", out)
	}

	// Negative contrast: shift one child span's end past its parent and verify outside() detects 1!
	shifted := make([]map[string]any, len(spans))
	mutated := false
	for i, sp := range spans {
		cp := map[string]any{}
		for k, v := range sp {
			cp[k] = v
		}
		if !mutated && sp["name"] == "gen_ai.chat" {
			_, ce := spanTimes(t, sp)
			cp["endTimeUnixNano"] = strconv.FormatUint(ce+1_000_000_000_000, 10)
			mutated = true
		}
		shifted[i] = cp
	}
	if out := countOutsideParent(t, shifted); out != 1 {
		t.Fatalf("negative contrast expected outside==1, got %d", out)
	}
}

func TestSessions_R10_AC10_SingleRootPerItemTraceReachable(t *testing.T) {
	e := buildScratchRoundForR10(t)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"A", "C"} {
		tid := e.traceID(item)
		byID := map[string]map[string]any{}
		var roots []map[string]any
		for _, sp := range e.collector.Spans() {
			if sp["traceId"] != tid {
				continue
			}
			byID[sp["spanId"].(string)] = sp
			if pid, _ := sp["parentSpanId"].(string); pid == "" {
				roots = append(roots, sp)
			}
		}
		if len(roots) != 1 || roots[0]["name"] != "factory.item" {
			t.Fatalf("item %s roots = %+v, want exactly 1 factory.item", item, roots)
		}
		rootID := roots[0]["spanId"].(string)
		for id := range byID {
			cur := id
			steps := 0
			for cur != rootID {
				sp, ok := byID[cur]
				if !ok {
					t.Fatalf("item %s span %s broken parent chain at %s", item, id, cur)
				}
				cur, _ = sp["parentSpanId"].(string)
				steps++
				if steps > 20 {
					t.Fatalf("cycle in item %s span %s", item, id)
				}
			}
		}
	}
}

func TestSessions_R10_AC11_FactoryItemLinksToRound(t *testing.T) {
	e := buildScratchRoundForR10(t)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	round := spansByName(e.collector.Spans(), "factory.round")[0]
	for _, sp := range spansByName(e.collector.Spans(), "factory.item") {
		links := spanLinks(sp)
		if len(links) != 1 || links[0].TraceID != round["traceId"] || links[0].SpanID != round["spanId"] {
			t.Fatalf("factory.item links = %+v, want round (%v,%v)", links, round["traceId"], round["spanId"])
		}
	}
}

func TestSessions_R12_AC1_EverySpanCarriesValidScope(t *testing.T) {
	e := buildScratchRoundForR10(t)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	spans := e.collector.Spans()
	if len(spans) == 0 {
		t.Fatal("expected spans")
	}
	for _, sp := range spans {
		sc, ok := attrStr(sp, "factory.scope")
		if !ok || (sc != "item" && sc != "round" && sc != "integration") {
			t.Fatalf("span %s invalid factory.scope=(%q,%v)", sp["name"], sc, ok)
		}
	}
}

func TestSessions_R12_AC2_ItemTraceScopeIsItem(t *testing.T) {
	e := buildScratchRoundForR10(t)
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	for _, sp := range e.collector.Spans() {
		if sp["traceId"] == e.traceID("A") || sp["traceId"] == e.traceID("C") {
			if sc, _ := attrStr(sp, "factory.scope"); sc != "item" {
				t.Fatalf("item span %s scope=%q, want item", sp["name"], sc)
			}
		}
	}
}

func TestSessions_R12_AC3_TesterRoleAndFirstCursorUpgradeIntegrationScope(t *testing.T) {
	e := newTestEnv(t)
	e.writeTeam("wf-tester\ttester\tpi\n")
	// Part 1: live tester session in round trace -> all spans carry integration scope.
	e.writePi("t1.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-tester","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	for _, sp := range e.collector.Spans() {
		if sp["name"] == "factory.round" {
			continue
		}
		if sc, _ := attrStr(sp, "factory.scope"); sc != "integration" {
			t.Fatalf("tester %s scope=%q, want integration", sp["name"], sc)
		}
	}

	// Part 2: upgrade 10-field "first" cursor for wf-tester with a pending call -> emitted tool_call gets integration scope!
	e2 := newTestEnv(t)
	e2.writeTeam("wf-tester\ttester\tpi\n")
	prefix := strings.Join([]string{
		`{"type":"session_info","name":"wf-tester","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"pend1","name":"read","arguments":{}}]}}`,
	}, "\n") + "\n"
	p := e2.writePi("t2.jsonl", prefix)
	realP, _ := filepath.EvalSymlinks(p)
	stateDir := filepath.Join(e2.factory, "state", "telemetry")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	firstJSON := fmt.Sprintf(`{"version":1,"sources":{%q:{"offset":%d,"generation":0,"session":{"kind":"pi","conversation":null,"agent":"wf-tester","model":"m1","provider":null,"item":null,"prompt":null,"time":"1767225601","calls":[{"id":"pend1","parent":"0123456789abcdef","item":null,"source":null,"name":"read","start":"1767225601","line":0}],"last":null}}},"series":{},"tree":{"final":false,"roots_sent":false,"extents":{},"round":null,"dispatches":[]}}`, realP, len(prefix))
	if err := os.WriteFile(filepath.Join(stateDir, "cursors.json"), []byte(firstJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	e2.appendFile(p, `{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:05Z","message":{"role":"toolResult","toolCallId":"pend1","timestamp":1767225605000,"durationMs":10,"content":"ok"}}`+"\n")
	if err := e2.export(false); err != nil {
		t.Fatal(err)
	}
	calls := spansByName(e2.collector.Spans(), "agent.tool_call")
	if len(calls) != 1 {
		t.Fatalf("expected 1 tool_call from upgraded first cursor, got %d", len(calls))
	}
	if sc, _ := attrStr(calls[0], "factory.scope"); sc != "integration" {
		t.Fatalf("upgraded tester pending call scope=%q, want integration", sc)
	}
}

func TestSessions_R12_AC4_IntegrationWorktreePathScope(t *testing.T) {
	e := newTestEnv(t)
	e.writeTeam("wf-orch\torchestrator\tpi\n")
	e.writePi("o.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"bash","arguments":{"command":"git -C wt/repo/_integration status"}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","timestamp":1767225603000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c2","name":"bash","arguments":{"command":"ls"}}]}}`,
		`{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:04Z","message":{"role":"toolResult","toolCallId":"c2","timestamp":1767225604000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range e.collector.Spans() {
		byID[sp["spanId"].(string)] = sp
	}
	for _, id := range []string{
		indepSpanID("agent.turn", "pi", "o", "r1"),
		indepSpanID("gen_ai.chat", "pi", "o", "r1"),
		indepSpanID("agent.tool_call", "pi", "o", "c1"),
	} {
		if sc, _ := attrStr(byID[id], "factory.scope"); sc != "integration" {
			t.Fatalf("r1 span %s scope=%q, want integration", id, sc)
		}
	}
	for _, id := range []string{
		indepSpanID("agent.turn", "pi", "o", "r2"),
		indepSpanID("gen_ai.chat", "pi", "o", "r2"),
		indepSpanID("agent.tool_call", "pi", "o", "c2"),
	} {
		if sc, _ := attrStr(byID[id], "factory.scope"); sc != "round" {
			t.Fatalf("r2 span %s scope=%q, want round", id, sc)
		}
	}
}

func TestSessions_R12_AC5_RoundScopeDefault(t *testing.T) {
	e := newTestEnv(t)
	e.writeTeam("wf-orch\torchestrator\tpi\n")
	e.writeSpool(`{"v":1,"kind":"span","name":"lock.run","start":1767225600,"end":1767225601,"attrs":{}}`)
	e.writePi("o.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"factory.round", "lock.run", "agent.session"} {
		sp := spansByName(e.collector.Spans(), name)[0]
		if sc, _ := attrStr(sp, "factory.scope"); sc != "round" {
			t.Fatalf("%s scope=%q, want round", name, sc)
		}
	}
}

func TestSessions_R13_AC1_DispatchLinkExpandedVarAndEndedFiles(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "C"})
	// Orchestrator pi session in /f runs B=$PWD\nherdr agent prompt wf-spec "Item C: read $B/board" from T0=10s to T2=20s.
	e.writePi("orch1.jsonl", strings.Join([]string{
		`{"type":"session","id":"o1","cwd":"/f","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:10Z","message":{"role":"assistant","model":"m1","timestamp":1767225610000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"disp1","name":"bash","arguments":{"command":"B=$PWD\nherdr agent prompt wf-spec \"Item C: read $B/board\""}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:20Z","message":{"role":"toolResult","toolCallId":"disp1","timestamp":1767225620000,"durationMs":10000,"content":"sent"}}`,
	}, "\n")+"\n")
	// Later orch file to end orch1 without --final
	e.writePi("orch2.jsonl", `{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:01:00Z"}`+"\n")
	// wf-spec session receives prompt at T1=15s
	e.writePi("spec1.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-spec","timestamp":"2026-01-01T00:00:14Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:15Z","message":{"role":"user","timestamp":1767225615000,"content":"Item C: read /f/board"}}`,
		`{"type":"message","id":"sr1","timestamp":"2026-01-01T00:00:16Z","message":{"role":"assistant","model":"m1","timestamp":1767225616000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writePi("spec2.jsonl", `{"type":"session_info","name":"wf-spec","timestamp":"2026-01-01T00:01:00Z"}`+"\n")

	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	wantDispSpan := indepSpanID("agent.tool_call", "pi", "orch1", "disp1")
	wantSpecSess := indepSessionSpanID("pi", "spec1", "C", 0)
	var specSess map[string]any
	for _, sp := range spansByName(e.collector.Spans(), "agent.session") {
		if sp["spanId"] == wantSpecSess {
			specSess = sp
		}
	}
	if specSess == nil {
		t.Fatalf("spec1 agent.session not found")
	}
	links := spanLinks(specSess)
	if len(links) != 1 || links[0].TraceID != e.traceID("") || links[0].SpanID != wantDispSpan {
		t.Fatalf("spec1 links = %+v, want (%s, %s)", links, e.traceID(""), wantDispSpan)
	}

	// Finding 2.1: two-phase ClosingPass read — both files are Claude files so "a-spec.jsonl" sorts
	// strictly BEFORE "z-orch.jsonl" by full path; on --final, ClosingPass must read z-orch BEFORE calling
	// CloseSessions on a-spec so a-spec's agent.session receives the dispatch link!
	eOrder := newTestEnv(t)
	eOrder.writeItems(testItemSpec{ID: "C"})
	aSpec := eOrder.writeClaude("a-spec.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"as","agentName":"wf-spec","timestamp":"2026-01-01T00:00:15Z","message":{"role":"user","content":"Item C: from z-orch"}}`,
		`{"type":"assistant","sessionId":"as","agentName":"wf-spec","timestamp":"2026-01-01T00:00:16Z","message":{"id":"sm1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"ok"}]}}`,
	}, "\n")+"\n")
	zOrch := eOrder.writeClaude("z-orch.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"zo","agentName":"wf-orch","cwd":"/f","timestamp":"2026-01-01T00:00:10Z","message":{"id":"zm1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"z-disp","name":"Bash","input":{"command":"herdr agent prompt wf-spec \"Item C: from z-orch\""}}]}}`,
		`{"type":"user","sessionId":"zo","agentName":"wf-orch","cwd":"/f","timestamp":"2026-01-01T00:00:20Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"z-disp","content":"ok"}]}}`,
	}, "\n")+"\n")
	if aSpec >= zOrch {
		t.Fatalf("expected a-spec full path %q < z-orch %q", aSpec, zOrch)
	}
	// Keep both mtimes == eOrder.now so phase 1 holds both responses and only ClosingPass ReadToClose emits them!
	if err := os.Chtimes(aSpec, eOrder.now, eOrder.now); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(zOrch, eOrder.now, eOrder.now); err != nil {
		t.Fatal(err)
	}
	if err := eOrder.export(true); err != nil {
		t.Fatal(err)
	}
	wantZDisp := indepSpanID("agent.tool_call", "claude", "z-orch", "z-disp")
	wantASpec := indepSessionSpanID("claude", "a-spec", "C", 0)
	foundZLink := false
	for _, sp := range spansByName(eOrder.collector.Spans(), "agent.session") {
		if sp["spanId"] == wantASpec {
			ls := spanLinks(sp)
			if len(ls) != 1 || ls[0].SpanID != wantZDisp {
				t.Fatalf("a-spec links = %+v, want [%s] from later-sorted held z-orch", ls, wantZDisp)
			}
			foundZLink = true
		}
	}
	if !foundZLink {
		t.Fatalf("a-spec agent.session not found")
	}
}

func TestSessions_R13_AC2_DispatchMatchingRulesAndDedup(t *testing.T) {
	// Subtest 1: wrong agent, ended before prompt, started after prompt, and isCompactSummary -> 0 links.
	t.Run("no_match_and_compact_summary", func(t *testing.T) {
		e := newTestEnv(t)
		e.writeItems(testItemSpec{ID: "C"})
		e.writePi("orch.jsonl", strings.Join([]string{
			`{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:00:00Z"}`,
			`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[` +
				`{"type":"toolCall","id":"d-wrong","name":"bash","arguments":{"command":"herdr agent prompt wf-impl \"Item C: go\""}},` +
				`{"type":"toolCall","id":"d-before","name":"bash","arguments":{"command":"herdr agent prompt wf-spec \"Item C: go\""}},` +
				`{"type":"toolCall","id":"d-after","name":"bash","arguments":{"command":"herdr agent prompt wf-spec \"Item C: go\""}},` +
				`{"type":"toolCall","id":"d-comp","name":"bash","arguments":{"command":"herdr agent prompt wf-spec \"Item C: summary\""}}` +
				`]}}`,
			// d-wrong spans 10..20 (wrong agent)
			`{"type":"message","id":"t1","timestamp":"2026-01-01T00:00:20Z","message":{"role":"toolResult","toolCallId":"d-wrong","timestamp":1767225620000,"durationMs":10000,"content":"ok"}}`,
			// d-before spans 01..05 (ended before prompt at 15s)
			`{"type":"message","id":"t2","timestamp":"2026-01-01T00:00:05Z","message":{"role":"toolResult","toolCallId":"d-before","timestamp":1767225605000,"durationMs":4000,"content":"ok"}}`,
			// d-after spans 25..30 (starts after prompt at 15s)
			`{"type":"message","id":"t3","timestamp":"2026-01-01T00:00:30Z","message":{"role":"toolResult","toolCallId":"d-after","timestamp":1767225630000,"durationMs":5000,"content":"ok"}}`,
			// d-comp spans 40..50 (around compact summary at 45s)
			`{"type":"message","id":"t4","timestamp":"2026-01-01T00:00:50Z","message":{"role":"toolResult","toolCallId":"d-comp","timestamp":1767225650000,"durationMs":10000,"content":"ok"}}`,
		}, "\n")+"\n")
		e.writeClaude("spec.jsonl", strings.Join([]string{
			`{"type":"user","sessionId":"sc","agentName":"wf-spec","timestamp":"2026-01-01T00:00:15Z","message":{"role":"user","content":"Item C: go"}}`,
			`{"type":"assistant","sessionId":"sc","agentName":"wf-spec","timestamp":"2026-01-01T00:00:16Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"a"}]}}`,
			`{"type":"user","isCompactSummary":true,"sessionId":"sc","agentName":"wf-spec","timestamp":"2026-01-01T00:00:45Z","message":{"role":"user","content":"Item C: summary"}}`,
			`{"type":"assistant","sessionId":"sc","agentName":"wf-spec","timestamp":"2026-01-01T00:00:46Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"b"}]}}`,
		}, "\n")+"\n")
		if err := e.export(true); err != nil {
			t.Fatal(err)
		}
		wantSess := indepSessionSpanID("claude", "spec", "C", 0)
		for _, sp := range spansByName(e.collector.Spans(), "agent.session") {
			if sp["spanId"] == wantSess && len(spanLinks(sp)) != 0 {
				t.Fatalf("expected 0 links, got %+v", spanLinks(sp))
			}
		}
	})

	// Subtest 2: earlier text-matching Claude tool_use (with cwd="/f" while tool_result has cwd="/other")
	// beats later non-matching call; and heredoc before herdr still extracts dispatch.
	t.Run("text_match_beats_later_and_heredoc", func(t *testing.T) {
		e := newTestEnv(t)
		e.writeItems(testItemSpec{ID: "C"})
		e.writeClaude("orch.jsonl", strings.Join([]string{
			// Earlier call (T=10..30) with cwd=/f, matching text via B=$PWD, and a heredoc before herdr.
			`{"type":"assistant","sessionId":"co","agentName":"wf-orch","cwd":"/f","timestamp":"2026-01-01T00:00:10Z","message":{"id":"om1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"d-early","name":"Bash","input":{"command":"B=$PWD\ncat <<EOF\nherdr agent prompt wf-spec \"ignored\"\nEOF\nherdr agent prompt wf-spec \"Item C: read $B/board\""}}]}}`,
			// Later call (T=12..30) in the same multi-part response with different text.
			`{"type":"assistant","sessionId":"co","agentName":"wf-orch","cwd":"/f","timestamp":"2026-01-01T00:00:12Z","message":{"id":"om1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"d-late","name":"Bash","input":{"command":"herdr agent prompt wf-spec \"Item C: something else\""}}]}}`,
			// tool_result carries a DIFFERENT cwd="/other" (must NOT overwrite tool_use's cwd="/f").
			`{"type":"user","sessionId":"co","agentName":"wf-orch","cwd":"/other","timestamp":"2026-01-01T00:00:30Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"d-early","content":"ok"},{"type":"tool_result","tool_use_id":"d-late","content":"ok"}]}}`,
		}, "\n")+"\n")
		// Export orch in pass 1 first so dispatches are ALSO stored in Tree.Dispatches,
		// then verify SpanID dedup in sessionLinks when same dispatch is in both ctx.Dispatches and Tree.Dispatches!
		e.writePi("spec.jsonl", strings.Join([]string{
			`{"type":"session_info","name":"wf-spec","timestamp":"2026-01-01T00:00:14Z"}`,
			`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:15Z","message":{"role":"user","timestamp":1767225615000,"content":"Item C: read /f/board"}}`,
			`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:16Z","message":{"role":"assistant","model":"m1","timestamp":1767225616000,"durationMs":100,"usage":{"output":5}}}`,
		}, "\n")+"\n")
		if err := e.export(true); err != nil {
			t.Fatal(err)
		}
		wantEarly := indepSpanID("agent.tool_call", "claude", "orch", "d-early")
		wantSpec := indepSessionSpanID("pi", "spec", "C", 0)
		for _, sp := range spansByName(e.collector.Spans(), "agent.session") {
			if sp["spanId"] == wantSpec {
				links := spanLinks(sp)
				if len(links) != 1 || links[0].SpanID != wantEarly {
					t.Fatalf("expected link to earlier text-matching %s, got %+v", wantEarly, links)
				}
			}
		}
	})

	// Subtest 3: two differing-text dispatches -> later start wins; and SpanID dedup when same dispatch appears twice in list.
	t.Run("later_start_and_spanid_dedup", func(t *testing.T) {
		e := newTestEnv(t)
		s := NewSessionState("pi")
		s.Agent = strPtr("wf-spec")
		r := NewReader(NewContext(telemetry.NewConfig(e.factory, telemetry.Settings{}, e.opts())), filepath.Join(e.root, "s.jsonl"), "pi", 0, s)
		ask := AskEntry{Digest: indepSHA("Item C: exact", 16), TimeNano: 150}
		dEarly := telemetry.Dispatch{Agent: "wf-spec", Digest: ask.Digest, StartNano: 100, EndNano: 200, TraceID: e.traceID(""), SpanID: "1111111111111111"}
		dLate := telemetry.Dispatch{Agent: "wf-spec", Digest: indepSHA("other", 16), StartNano: 120, EndNano: 200, TraceID: e.traceID(""), SpanID: "2222222222222222"}
		// Duplicate dEarly (simulating ctx.Dispatches + Tree.Dispatches): len(same) after SpanID dedup is 1, so dEarly STILL wins over dLate!
		links := r.sessionLinks([]AskEntry{ask}, []telemetry.Dispatch{dEarly, dEarly, dLate})
		if len(links) != 1 || links[0].SpanID != dEarly.SpanID {
			t.Fatalf("SpanID dedup failed: got %+v, want %s", links, dEarly.SpanID)
		}
		// Two differing-text dispatches: later StartNano wins.
		dA := telemetry.Dispatch{Agent: "wf-spec", Digest: indepSHA("diff1", 16), StartNano: 100, EndNano: 200, TraceID: e.traceID(""), SpanID: "aaaaaaaaaaaaaaaa"}
		dB := telemetry.Dispatch{Agent: "wf-spec", Digest: indepSHA("diff2", 16), StartNano: 130, EndNano: 200, TraceID: e.traceID(""), SpanID: "bbbbbbbbbbbbbbbb"}
		links2 := r.sessionLinks([]AskEntry{ask}, []telemetry.Dispatch{dA, dB})
		if len(links2) != 1 || links2[0].SpanID != dB.SpanID {
			t.Fatalf("later start failed: got %+v, want %s", links2, dB.SpanID)
		}
		// Tie-break on StartNano keeps first match (>).
		dTie1 := telemetry.Dispatch{Agent: "wf-spec", Digest: indepSHA("diff1", 16), StartNano: 130, EndNano: 200, TraceID: e.traceID(""), SpanID: "cccccccccccccccc"}
		dTie2 := telemetry.Dispatch{Agent: "wf-spec", Digest: indepSHA("diff2", 16), StartNano: 130, EndNano: 200, TraceID: e.traceID(""), SpanID: "dddddddddddddddd"}
		links3 := r.sessionLinks([]AskEntry{ask}, []telemetry.Dispatch{dTie1, dTie2})
		if len(links3) != 1 || links3[0].SpanID != dTie1.SpanID {
			t.Fatalf("StartNano tie-break must keep first match: got %+v, want %s", links3, dTie1.SpanID)
		}
	})
}

func TestSessions_R13_AC3_MultipleDispatchesAndSingleCallTwoAgents(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "C"})
	e.writePi("orch.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:00:00Z"}`,
		// Two separate calls to wf-spec
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"d1","name":"bash","arguments":{"command":"herdr agent prompt wf-spec \"Item C: write the design\""}}]}}`,
		`{"type":"message","id":"t1","timestamp":"2026-01-01T00:00:10Z","message":{"role":"toolResult","toolCallId":"d1","timestamp":1767225610000,"durationMs":9000,"content":"ok"}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:20Z","message":{"role":"assistant","model":"m1","timestamp":1767225620000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"d2","name":"bash","arguments":{"command":"herdr agent prompt wf-spec \"Item C: correct it\""}}]}}`,
		`{"type":"message","id":"t2","timestamp":"2026-01-01T00:00:30Z","message":{"role":"toolResult","toolCallId":"d2","timestamp":1767225630000,"durationMs":10000,"content":"ok"}}`,
		// Single call dispatching to both wf-a and wf-b
		`{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:40Z","message":{"role":"assistant","model":"m1","timestamp":1767225640000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"d-both","name":"bash","arguments":{"command":"herdr agent prompt wf-a \"Item C: a\"; herdr agent prompt wf-b \"Item C: b\""}}]}}`,
		`{"type":"message","id":"t3","timestamp":"2026-01-01T00:00:50Z","message":{"role":"toolResult","toolCallId":"d-both","timestamp":1767225650000,"durationMs":10000,"content":"ok"}}`,
	}, "\n")+"\n")
	e.writePi("spec.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-spec","timestamp":"2026-01-01T00:00:04Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:05Z","message":{"role":"user","timestamp":1767225605000,"content":"Item C: write the design"}}`,
		`{"type":"message","id":"s1","timestamp":"2026-01-01T00:00:06Z","message":{"role":"assistant","model":"m1","timestamp":1767225606000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:25Z","message":{"role":"user","timestamp":1767225625000,"content":"Item C: correct it"}}`,
		`{"type":"message","id":"s2","timestamp":"2026-01-01T00:00:26Z","message":{"role":"assistant","model":"m1","timestamp":1767225626000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writePi("wfa.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-a","timestamp":"2026-01-01T00:00:44Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:45Z","message":{"role":"user","timestamp":1767225645000,"content":"Item C: a"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-01-01T00:00:46Z","message":{"role":"assistant","model":"m1","timestamp":1767225646000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writePi("wfb.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-b","timestamp":"2026-01-01T00:00:44Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:45Z","message":{"role":"user","timestamp":1767225645000,"content":"Item C: b"}}`,
		`{"type":"message","id":"b1","timestamp":"2026-01-01T00:00:46Z","message":{"role":"assistant","model":"m1","timestamp":1767225646000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")

	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.session") {
		bySpan[sp["spanId"].(string)] = sp
	}
	specLinks := spanLinks(bySpan[indepSessionSpanID("pi", "spec", "C", 0)])
	wantD1 := indepSpanID("agent.tool_call", "pi", "orch", "d1")
	wantD2 := indepSpanID("agent.tool_call", "pi", "orch", "d2")
	if len(specLinks) != 2 || specLinks[0].SpanID != wantD1 || specLinks[1].SpanID != wantD2 {
		t.Fatalf("spec links = %+v, want [%s, %s]", specLinks, wantD1, wantD2)
	}
	wantBoth := indepSpanID("agent.tool_call", "pi", "orch", "d-both")
	for _, stem := range []string{"wfa", "wfb"} {
		links := spanLinks(bySpan[indepSessionSpanID("pi", stem, "C", 0)])
		if len(links) != 1 || links[0].SpanID != wantBoth {
			t.Fatalf("%s links = %+v, want [%s]", stem, links, wantBoth)
		}
	}
}

func TestSessions_R13_AC4_TypedPromptHasNoLink(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-spec","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","timestamp":1767225601000,"content":"hello"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	sess := spansByName(e.collector.Spans(), "agent.session")[0]
	if len(spanLinks(sess)) != 0 {
		t.Fatalf("typed prompt session must have no links: %+v", spanLinks(sess))
	}
}

func TestSessions_R13_AC5_QueuedPromptLinksByQueuedTimestamp(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "A"}, testItemSpec{ID: "C"})
	// Orchestrator dispatches to wf-spec from T0=10s to T2=15s.
	e.writePi("orch1.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:10Z","message":{"role":"assistant","model":"m1","timestamp":1767225610000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"dq","name":"bash","arguments":{"command":"herdr agent prompt wf-spec \"Item C: also this\""}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:15Z","message":{"role":"toolResult","toolCallId":"dq","timestamp":1767225615000,"durationMs":5000,"content":"ok"}}`,
	}, "\n")+"\n")
	e.writePi("orch2.jsonl", `{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:01:00Z"}`+"\n")

	// Claude wf-spec: tool_result at T3=25s (> T2=15s!), THEN queued prompt with timestamp T1=12s (inside T0..T2!), then response.
	e.writeClaude("spec1.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sc","agentName":"wf-spec","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":"Item A: work"}}`,
		`{"type":"assistant","sessionId":"sc","agentName":"wf-spec","timestamp":"2026-01-01T00:00:05Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","agentName":"wf-spec","timestamp":"2026-01-01T00:00:25Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":"ok"}]}}`,
		`{"type":"attachment","sessionId":"sc","agentName":"wf-spec","timestamp":"2026-01-01T00:00:12Z","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"Item C: also this"}}`,
		`{"type":"assistant","sessionId":"sc","agentName":"wf-spec","timestamp":"2026-01-01T00:00:30Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"done"}]}}`,
	}, "\n")+"\n")
	e.writeClaude("spec2.jsonl", `{"type":"user","sessionId":"sc2","agentName":"wf-spec","timestamp":"2026-01-01T00:01:00Z","message":{"role":"user","content":"later"}}`+"\n")

	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	wantDisp := indepSpanID("agent.tool_call", "pi", "orch1", "dq")
	wantSessC := indepSessionSpanID("claude", "spec1", "C", 0)
	var sessC map[string]any
	for _, sp := range spansByName(e.collector.Spans(), "agent.session") {
		if sp["spanId"] == wantSessC {
			sessC = sp
		}
	}
	if sessC == nil {
		t.Fatalf("spec1 C session not found")
	}
	links := spanLinks(sessC)
	if len(links) != 1 || links[0].SpanID != wantDisp {
		t.Fatalf("queued prompt session links = %+v, want [%s]", links, wantDisp)
	}
}
