package sessions

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestSessions_R4_AC1_PromptItemPrefix(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "A"}, testItemSpec{ID: "C"})
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: read the board"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"user","content":"done"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	wantTrace := e.traceID("C")
	chats := spansByName(e.collector.Spans(), "gen_ai.chat")
	turns := spansByName(e.collector.Spans(), "agent.turn")
	if len(chats) != 2 || len(turns) != 2 {
		t.Fatalf("chats=%d turns=%d, want 2 each", len(chats), len(turns))
	}
	for _, sp := range append(chats, turns...) {
		if sp["traceId"] != wantTrace {
			t.Fatalf("%s traceId=%v, want %s", sp["name"], sp["traceId"], wantTrace)
		}
	}
}

func TestSessions_R4_AC2_PromptBoardPathSingleMatch(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "A"}, testItemSpec{ID: "C"})
	// Session 1: board/A-core.md
	e.writePi("p1.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go on with board/A-core.md"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"s1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	// Session 2: board/A-otel-core-and-exporter.md
	e.writePi("p2.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"check board/A-otel-core-and-exporter.md"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"s2","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	// Session 3: both board/A-x.md and board/C-y.md -> ambiguous -> round trace
	e.writePi("p3.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"compare board/A-x.md and board/C-y.md"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"s3","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	// Finding 1.1: false-prefix xboard/A-core.md must stay in round trace (left boundary check).
	e.writePi("p4.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"see xboard/A-core.md"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"s4","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		id, _ := attrStr(sp, "gen_ai.response.id")
		byID[id] = sp
	}
	if byID["s1"]["traceId"] != e.traceID("A") || byID["s2"]["traceId"] != e.traceID("A") {
		t.Fatalf("single board/A- prompts should get A trace")
	}
	if byID["s3"]["traceId"] != e.traceID("") {
		t.Fatalf("ambiguous board/A- and board/C- should get round trace, got %v", byID["s3"]["traceId"])
	}
	if byID["s4"]["traceId"] != e.traceID("") {
		t.Fatalf("false-prefix xboard/A-core.md must stay in round trace, got %v", byID["s4"]["traceId"])
	}
}

func TestSessions_R4_AC3_StickyPromptItem(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "A"}, testItemSpec{ID: "C"})
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: start"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"r1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":"continue"}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","responseId":"r2","timestamp":1767225603000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"u3","timestamp":"2026-01-01T00:00:04Z","message":{"role":"user","content":"Item A: start"}}`,
		`{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:05Z","message":{"role":"assistant","model":"m1","responseId":"r3","timestamp":1767225605000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		id, _ := attrStr(sp, "gen_ai.response.id")
		byID[id] = sp
	}
	if byID["r1"]["traceId"] != e.traceID("C") || byID["r2"]["traceId"] != e.traceID("C") || byID["r3"]["traceId"] != e.traceID("A") {
		t.Fatalf("sticky item mismatch: r1=%v r2=%v r3=%v", byID["r1"]["traceId"], byID["r2"]["traceId"], byID["r3"]["traceId"])
	}
}

func TestSessions_R4_AC4_WorktreePathAttributionWithOverlap(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(
		testItemSpec{ID: "A", Worktrees: []string{"wt/repo/core"}},
		testItemSpec{ID: "C", Worktrees: []string{"wt/repo/other"}},
	)
	e.writePi("p.jsonl", strings.Join([]string{
		// Single worktree path -> A
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"r-single","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{"path":"wt/repo/core/x.go"}}]}}`,
		// Overlapping path "awt/wt/repo/core" -> iterative pos=absStart+1 scan finds core -> A
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","responseId":"r-overlap","timestamp":1767225602000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c2","name":"read","arguments":{"path":"awt/wt/repo/core/x.go"}}]}}`,
		// Both worktrees -> ambiguous -> round
		`{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","responseId":"r-both","timestamp":1767225603000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c3","name":"read","arguments":{"a":"wt/repo/core/x.go","b":"wt/repo/other/y.go"}}]}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		id, _ := attrStr(sp, "gen_ai.response.id")
		byID[id] = sp
	}
	if byID["r-single"]["traceId"] != e.traceID("A") {
		t.Fatalf("r-single traceId=%v, want A", byID["r-single"]["traceId"])
	}
	if byID["r-overlap"]["traceId"] != e.traceID("A") {
		t.Fatalf("r-overlap (awt/wt/repo/core) traceId=%v, want A", byID["r-overlap"]["traceId"])
	}
	if byID["r-both"]["traceId"] != e.traceID("") {
		t.Fatalf("r-both traceId=%v, want round", byID["r-both"]["traceId"])
	}
}

func TestSessions_R4_AC5_HolderAttribution(t *testing.T) {
	// Run 1: wf-impl holds only B -> item B
	e1 := newTestEnv(t)
	e1.writeItems(testItemSpec{ID: "B", Holder: "wf-impl"})
	e1.writePi("p.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-impl","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e1.export(false); err != nil {
		t.Fatal(err)
	}
	if spansByName(e1.collector.Spans(), "gen_ai.chat")[0]["traceId"] != e1.traceID("B") {
		t.Fatalf("single holder should get trace B")
	}

	// Run 2: wf-impl holds both B and D -> round trace
	e2 := newTestEnv(t)
	e2.writeItems(testItemSpec{ID: "B", Holder: "wf-impl"}, testItemSpec{ID: "D", Holder: "wf-impl"})
	e2.writePi("p.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-impl","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e2.export(false); err != nil {
		t.Fatal(err)
	}
	if spansByName(e2.collector.Spans(), "gen_ai.chat")[0]["traceId"] != e2.traceID("") {
		t.Fatalf("multi-item holder should get round trace")
	}
}

func TestSessions_R4_AC6_FallbackRoundTrace(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "A"})
	e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if spansByName(e.collector.Spans(), "gen_ai.chat")[0]["traceId"] != e.traceID("") {
		t.Fatalf("unattributed response should get round trace")
	}
}

func TestSessions_R4_AC7_ItemIDAndSourceAttributes(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(
		testItemSpec{ID: "A", Worktrees: []string{"wt/repo/core"}},
		testItemSpec{ID: "B", Holder: "wf-impl"},
		testItemSpec{ID: "C"},
	)
	// Prompt -> C
	e.writePi("p-prompt.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: go"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"cp","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"cp","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	// Path -> A
	e.writePi("p-path.jsonl", strings.Join([]string{
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"cpath","name":"read","arguments":{"path":"wt/repo/core/f.go"}}]}}`,
		`{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"cpath","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	// Holder -> B
	e.writePi("p-holder.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-impl","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"ch","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr3","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"ch","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	// None -> round
	e.writePi("p-none.jsonl", strings.Join([]string{
		`{"type":"message","id":"r4","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"cn","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr4","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"cn","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	wantByTrace := map[string][2]string{
		e.traceID("C"): {"C", "prompt"},
		e.traceID("A"): {"A", "path"},
		e.traceID("B"): {"B", "holder"},
		e.traceID(""):  {"", ""},
	}
	checked := map[string]int{}
	for _, sp := range e.collector.Spans() {
		name, _ := sp["name"].(string)
		if name != "agent.turn" && name != "gen_ai.chat" && name != "agent.tool_call" {
			continue
		}
		tid, _ := sp["traceId"].(string)
		want := wantByTrace[tid]
		id, hasID := attrStr(sp, "factory.item.id")
		src, hasSrc := attrStr(sp, "factory.item.source")
		if want[0] == "" {
			if hasID || hasSrc {
				t.Fatalf("round span %s should not have item attrs, got id=%q src=%q", name, id, src)
			}
		} else {
			if id != want[0] || src != want[1] {
				t.Fatalf("%s trace=%s got (%q,%q), want (%q,%q)", name, tid, id, src, want[0], want[1])
			}
		}
		checked[want[1]]++
	}
	for _, src := range []string{"prompt", "path", "holder", ""} {
		if checked[src] != 3 {
			t.Fatalf("source %q checked %d spans, want 3 (turn+chat+tool_call)", src, checked[src])
		}
	}
}

func TestSessions_R4_AC8_EventsMissingEmptyOrUnreadable(t *testing.T) {
	run := func(name string, setup func(*testEnv)) {
		t.Run(name, func(t *testing.T) {
			e := newTestEnv(t)
			setup(e)
			e.writePi("p.jsonl", strings.Join([]string{
				`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: go"}}`,
				`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
			}, "\n")+"\n")
			if err := e.export(false); err != nil {
				t.Fatalf("export: %v", err)
			}
			chats := spansByName(e.collector.Spans(), "gen_ai.chat")
			if len(chats) != 1 || chats[0]["traceId"] != e.traceID("") {
				t.Fatalf("expected 1 chat in round trace, got %+v", chats)
			}
		})
	}
	run("absent", func(e *testEnv) {})
	run("empty", func(e *testEnv) {
		if err := os.MkdirAll(filepath.Join(e.factory, "board"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(e.factory, "board", "events.jsonl"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	// Finding 0.9: directory named board/events.jsonl fails os.ReadFile for every UID.
	run("unreadable_dir", func(e *testEnv) {
		if err := os.MkdirAll(filepath.Join(e.factory, "board", "events.jsonl"), 0o755); err != nil {
			t.Fatal(err)
		}
	})
}

func TestSessions_R4_AC9_CompactionTraceAttribution(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "C"}, testItemSpec{ID: "B", Holder: "wf-impl"})
	e.writePi("p1.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: start"}}`,
		`{"type":"compaction","id":"cmp1","timestamp":"2026-01-01T00:00:05Z"}`,
	}, "\n")+"\n")
	e.writePi("p2.jsonl", `{"type":"compaction","id":"cmp2","timestamp":"2026-01-01T00:00:05Z"}`+"\n")
	// Finding 1.1: compaction attributed via R4.AC5 holder rule (no naming prompt).
	e.writePi("p3.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-impl","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"compaction","id":"cmp3","timestamp":"2026-01-01T00:00:05Z"}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.compaction") {
		bySpan[sp["spanId"].(string)] = sp
	}
	if bySpan[indepSpanID("agent.compaction", "pi", "p1", "cmp1")]["traceId"] != e.traceID("C") {
		t.Fatalf("compaction after Item C should be in trace C")
	}
	if bySpan[indepSpanID("agent.compaction", "pi", "p2", "cmp2")]["traceId"] != e.traceID("") {
		t.Fatalf("unattributed compaction should be in round trace")
	}
	cmp3 := bySpan[indepSpanID("agent.compaction", "pi", "p3", "cmp3")]
	if cmp3["traceId"] != e.traceID("B") {
		t.Fatalf("holder compaction should be in trace B, got %v", cmp3["traceId"])
	}
	if src, _ := attrStr(cmp3, "factory.item.source"); src != "holder" {
		t.Fatalf("holder compaction factory.item.source = %q, want holder", src)
	}
}

func TestSessions_R4_AC10_QueuedPromptCrossCycleAndBashIgnored(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "full"
	e.writeItems(testItemSpec{ID: "A"}, testItemSpec{ID: "C"})

	// Pass 1: Item A prompt, response m1 with two tool_use at T0=10s, first tool_result at T1=12s,
	// queued prompt "Item C: also this" at Tq=11s (< T1), ignored commandMode:"bash" attachment,
	// second tool_result at T2=15s. Release m1 via idle so pass 1 persists state.Queued across cycle.
	p := e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"cs","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":"Item A: start"}}`,
		`{"type":"assistant","sessionId":"cs","timestamp":"2026-01-01T00:00:10Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{}},{"type":"tool_use","id":"tu2","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"cs","timestamp":"2026-01-01T00:00:12Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":"ok1"}]}}`,
		`{"type":"attachment","sessionId":"cs","timestamp":"2026-01-01T00:00:11Z","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"Item C: also this"}}`,
		`{"type":"attachment","sessionId":"cs","timestamp":"2026-01-01T00:00:13Z","attachment":{"type":"queued_command","commandMode":"bash","prompt":"Item A: ignored bash"}}`,
		`{"type":"user","sessionId":"cs","timestamp":"2026-01-01T00:00:15Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu2","content":"ok2"}]}}`,
	}, "\n")+"\n")
	// Set mtime old enough to release m1 in pass 1.
	old := e.now.Add(-65 * time.Second) // clock-bound
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}

	// Pass 2 (cross-cycle!): append second response m2 at T3=20s and finalize.
	e.appendFile(p, `{"type":"assistant","sessionId":"cs","timestamp":"2026-01-01T00:00:20Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":7},"content":[{"type":"text","text":"ans2"}]}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}

	spans := e.collector.Spans()
	traceA := e.traceID("A")
	traceC := e.traceID("C")
	turn1 := indepSpanID("agent.turn", "claude", "c", "m1")
	turn2 := indepSpanID("agent.turn", "claude", "c", "m2")
	chat2 := indepSpanID("gen_ai.chat", "claude", "c", "m2")

	bySpan := map[string]map[string]any{}
	for _, sp := range spans {
		bySpan[sp["spanId"].(string)] = sp
	}
	// First turn and both tool calls stay in A.
	if bySpan[turn1]["traceId"] != traceA {
		t.Fatalf("turn1 traceId=%v, want A", bySpan[turn1]["traceId"])
	}
	for _, cid := range []string{"tu1", "tu2"} {
		sp := bySpan[indepSpanID("agent.tool_call", "claude", "c", cid)]
		if sp == nil || sp["traceId"] != traceA {
			t.Fatalf("tool_call %s traceId=%v, want A", cid, sp)
		}
	}
	// Second turn and chat are in C (bash attachment ignored!).
	if bySpan[turn2]["traceId"] != traceC || bySpan[chat2]["traceId"] != traceC {
		t.Fatalf("turn2/chat2 should be in trace C")
	}
	// Second gen_ai.chat starts at T2 (15s), NOT Tq (11s)!
	s2, e2 := spanTimes(t, bySpan[chat2])
	if s2 != 1767225615000000000 || e2 != 1767225620000000000 {
		t.Fatalf("chat2 times = (%d, %d), want (1767225615000000000, 1767225620000000000)", s2, e2)
	}
	// Cross-cycle full-capture Seek reread recovered queued prompt text as factory.prompt!
	if fp, _ := attrStr(bySpan[chat2], "factory.prompt"); fp != "Item C: also this" {
		t.Fatalf("chat2 factory.prompt = %q, want %q", fp, "Item C: also this")
	}
}

func TestSessions_R5_AC1_ItemTurnLinksToRound(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "C"})
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: go"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	turns := spansByName(e.collector.Spans(), "agent.turn")
	if len(turns) != 1 {
		t.Fatalf("got %d turns, want 1", len(turns))
	}
	links := spanLinks(turns[0])
	if len(links) != 1 || links[0].TraceID != e.traceID("") || links[0].SpanID != e.roundSpanID() {
		t.Fatalf("turn links = %+v, want round (%s, %s)", links, e.traceID(""), e.roundSpanID())
	}
}

func TestSessions_R5_AC2_RoundLinkSpanIDStableAcrossRuns(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "A"}, testItemSpec{ID: "C"})
	e.writePi("p1.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item A: go"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":"end"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	link1 := spanLinks(spansByName(e.collector.Spans(), "agent.turn")[0])[0]

	e.collector.Reset()
	e.writePi("p2.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: go"}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":"end"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	link2 := spanLinks(spansByName(e.collector.Spans(), "agent.turn")[0])[0]
	if link1 != link2 || link1.SpanID != e.roundSpanID() {
		t.Fatalf("links differ: %+v vs %+v", link1, link2)
	}
}

func TestSessions_R5_AC3_RoundTurnHasNoLink(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	turns := spansByName(e.collector.Spans(), "agent.turn")
	if len(turns) != 1 || len(spanLinks(turns[0])) != 0 {
		t.Fatalf("round turn must have no links: %+v", turns)
	}
}

func TestSessions_R6_AC1_MetadataAndUnsetExportNoContent(t *testing.T) {
	markers := []string{"PROMPT_M1", "THINK_M2", "TEXT_M3", "ARG_M4", "RES_M5"}
	session := strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"PROMPT_M1"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"thinking","thinking":"THINK_M2"},{"type":"text","text":"TEXT_M3"},{"type":"toolCall","id":"c1","name":"read","arguments":{"k":"ARG_M4"}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"RES_M5"}}`,
	}, "\n") + "\n"

	for _, mode := range []string{"", "metadata"} {
		t.Run("mode_"+mode, func(t *testing.T) {
			e := newTestEnv(t)
			if mode != "" {
				e.env["FACTORY_OTEL_CAPTURE"] = mode
			}
			e.writePi("p.jsonl", session)
			if err := e.export(true); err != nil {
				t.Fatal(err)
			}
			body := allDecodedBodies(e.collector)
			for _, m := range markers {
				if strings.Contains(body, m) {
					t.Fatalf("capture=%q leaked marker %q", mode, m)
				}
			}
		})
	}
}

func TestSessions_R6_AC2_FullCaptureChatContentOnly(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "full"
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"PROMPT_M1"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"first","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"thinking","thinking":"THINK_M2"},{"type":"text","text":"TEXT_M3"},{"type":"toolCall","id":"c1","name":"read","arguments":{"k":"ARG_M4"}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"RES_M5"}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","responseId":"second","timestamp":1767225603000,"durationMs":100,"usage":{"output":5},"content":[{"type":"text","text":"AFTER_TOOL"}]}}`,
	}, "\n")+"\n")
	// Claude thinking + text across two lines
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"CL_PROMPT"}}`,
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"cm1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"thinking","thinking":"CL_THINK"}]}}`,
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"id":"cm1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"CL_TEXT"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		id, _ := attrStr(sp, "gen_ai.response.id")
		byID[id] = sp
	}
	if p, _ := attrStr(byID["first"], "factory.prompt"); p != "PROMPT_M1" {
		t.Fatalf("first factory.prompt = %q", p)
	}
	if th, _ := attrStr(byID["first"], "factory.thinking"); th != "THINK_M2" {
		t.Fatalf("first factory.thinking = %q", th)
	}
	if tx, _ := attrStr(byID["first"], "factory.completion"); tx != "TEXT_M3" {
		t.Fatalf("first factory.completion = %q", tx)
	}
	if hasAttr(byID["second"], "factory.prompt") {
		t.Fatalf("second chat after toolResult must not carry factory.prompt")
	}
	if th, _ := attrStr(byID["cm1"], "factory.thinking"); th != "CL_THINK" {
		t.Fatalf("claude thinking = %q", th)
	}
	if tx, _ := attrStr(byID["cm1"], "factory.completion"); tx != "CL_TEXT" {
		t.Fatalf("claude completion = %q", tx)
	}
	// Neither agent.turn nor agent.session holds content markers.
	for _, sp := range append(spansByName(e.collector.Spans(), "agent.turn"), spansByName(e.collector.Spans(), "agent.session")...) {
		for _, k := range []string{"factory.prompt", "factory.thinking", "factory.completion"} {
			if hasAttr(sp, k) {
				t.Fatalf("%s must not carry %s", sp["name"], k)
			}
		}
	}

	// Finding 1.1: cross-cycle Seek reread of regular (non-queued) pi and Claude user prompts in full capture.
	eCross := newTestEnv(t)
	eCross.env["FACTORY_OTEL_CAPTURE"] = "full"
	piCross := eCross.writePi("pi-cross.jsonl", `{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"PI_CROSS_PROMPT"}}`+"\n")
	clCross := eCross.writeClaude("cl-cross.jsonl", `{"type":"user","sessionId":"sc2","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"CL_CROSS_PROMPT"}}`+"\n")
	if err := eCross.export(false); err != nil {
		t.Fatal(err)
	}
	eCross.appendFile(piCross, `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"pi-cross-r","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"text","text":"ok"}]}}`+"\n")
	eCross.appendFile(clCross, `{"type":"assistant","sessionId":"sc2","timestamp":"2026-01-01T00:00:01Z","message":{"id":"cl-cross-r","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"ok"}]}}`+"\n")
	if err := eCross.export(true); err != nil {
		t.Fatal(err)
	}
	crossByID := map[string]map[string]any{}
	for _, sp := range spansByName(eCross.collector.Spans(), "gen_ai.chat") {
		id, _ := attrStr(sp, "gen_ai.response.id")
		crossByID[id] = sp
	}
	if p, _ := attrStr(crossByID["pi-cross-r"], "factory.prompt"); p != "PI_CROSS_PROMPT" {
		t.Fatalf("cross-cycle pi factory.prompt = %q, want PI_CROSS_PROMPT", p)
	}
	if p, _ := attrStr(crossByID["cl-cross-r"], "factory.prompt"); p != "CL_CROSS_PROMPT" {
		t.Fatalf("cross-cycle claude factory.prompt = %q, want CL_CROSS_PROMPT", p)
	}
}

func TestSessions_R6_AC3_FullCaptureToolCallContent(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "full"
	// Same-cycle pi tool call + cross-cycle pi & Claude delayed tool results (Finding 1.1: exercises Seek reread in callArguments).
	pSame := e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{"file":"ARG_M4"}},{"type":"toolCall","id":"c-pi-cross","name":"read","arguments":{"file":"ARG_PI_CROSS"}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"RES_M5"}}`,
	}, "\n")+"\n")
	clCross := e.writeClaude("c.jsonl", `{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"c-cl-cross","name":"Read","input":{"file_path":"ARG_CL_CROSS"}}]}}`+"\n")
	old := e.now.Add(-65 * time.Second) // clock-bound
	if err := os.Chtimes(clCross, old, old); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	e.appendFile(pSame, `{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"c-pi-cross","timestamp":1767225603000,"durationMs":10,"content":"RES_PI_CROSS"}}`+"\n")
	e.appendFile(clCross, `{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:03Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c-cl-cross","content":"RES_CL_CROSS"}]}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	for id, want := range map[string][2]string{
		"c1":         {"ARG_M4", "RES_M5"},
		"c-pi-cross": {"ARG_PI_CROSS", "RES_PI_CROSS"},
		"c-cl-cross": {"ARG_CL_CROSS", "RES_CL_CROSS"},
	} {
		args, _ := attrStr(byID[id], "gen_ai.tool.call.arguments")
		res, _ := attrStr(byID[id], "gen_ai.tool.call.result")
		if !strings.Contains(args, want[0]) || res != want[1] {
			t.Fatalf("%s args=%q res=%q, want (%q, %q)", id, args, res, want[0], want[1])
		}
	}
}

func TestSessions_R6_AC4_FullCaptureRedactsSecrets(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "full"
	bearerTok := "Bear" + "er " + "secretBearerToken1234567890"
	ghpTok := "gh" + "p_" + "1234567890abcdefghij1234567890"
	e.writePi("p.jsonl", strings.Join([]string{
		fmt.Sprintf(`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"bash","arguments":{"command":"curl -H '%s'"}}]}}`, bearerTok),
		fmt.Sprintf(`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"tok=%s"}}`, ghpTok),
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	body := allDecodedBodies(e.collector)
	if strings.Contains(body, "secretBearerToken1234567890") || strings.Contains(body, "1234567890abcdefghij") {
		t.Fatalf("secret leaked in body")
	}
	calls := spansByName(e.collector.Spans(), "agent.tool_call")
	args, _ := attrStr(calls[0], "gen_ai.tool.call.arguments")
	res, _ := attrStr(calls[0], "gen_ai.tool.call.result")
	if !strings.Contains(args, "[REDACTED]") || !strings.Contains(res, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] in args=%q and res=%q", args, res)
	}
}

func TestSessions_R6_AC5_FullCaptureTruncationAndUTF8SafeCap(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "full"
	// 70000-byte result (and multi-byte UTF-8 > MAX_KEPT to verify UTF-8-safe truncation).
	bigResult := strings.Repeat("é", 140000) // 280000 bytes > MAX_KEPT (262144) and > 65536
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{"k":"short"}}]}}`,
		fmt.Sprintf(`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":%q}}`, bigResult),
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	calls := spansByName(e.collector.Spans(), "agent.tool_call")
	res, _ := attrStr(calls[0], "gen_ai.tool.call.result")
	if len(res) > 65536 || !utf8.ValidString(res) {
		t.Fatalf("result len=%d validUTF8=%v", len(res), utf8.ValidString(res))
	}
	if tr, ok := attrBool(calls[0], "truncated"); !ok || !tr {
		t.Fatalf("tool_call truncated = (%v,%v), want true", tr, ok)
	}
	for _, name := range []string{"gen_ai.chat", "agent.turn"} {
		sp := spansByName(e.collector.Spans(), name)[0]
		if hasAttr(sp, "truncated") {
			t.Fatalf("%s must not have truncated attribute", name)
		}
	}
}

func TestSessions_R6_AC6_MetadataDoesNotLeakToolPath(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "metadata"
	e.writeItems(testItemSpec{ID: "A", Worktrees: []string{"wt/repo/core"}})
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{"path":"wt/repo/core/marker-file.go"}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(allDecodedBodies(e.collector), "marker-file") {
		t.Fatalf("marker-file leaked in metadata capture")
	}
	if spansByName(e.collector.Spans(), "gen_ai.chat")[0]["traceId"] != e.traceID("A") {
		t.Fatalf("response should still be attributed to item A via path")
	}
}
