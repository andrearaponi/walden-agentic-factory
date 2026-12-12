package sessions

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

func TestSessions_R7_AC1_IncrementalBatchesAndCursorUpgrades(t *testing.T) {
	// 1. Incremental append: 2 responses exported, append 1 -> second run sends only 1 gen_ai.chat, each spanId once.
	e := newTestEnv(t)
	p := e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "gen_ai.chat")) != 2 {
		t.Fatalf("pass 1 expected 2 chats")
	}
	e.appendFile(p, `{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","timestamp":1767225603000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	beforePass2 := len(e.collector.Spans())
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	all := e.collector.Spans()
	pass2Chats := spansByName(all[beforePass2:], "gen_ai.chat")
	if len(pass2Chats) != 1 {
		t.Fatalf("pass 2 expected 1 chat, got %d", len(pass2Chats))
	}
	seenIDs := map[string]int{}
	for _, sp := range all {
		seenIDs[sp["spanId"].(string)]++
	}
	for id, cnt := range seenIDs {
		if cnt != 1 {
			t.Fatalf("spanId %s arrived %d times, want 1", id, cnt)
		}
	}

	// 2. 300-response Claude file with 1 tool call each -> >500 spans splits across >= 2 HTTP requests without breaking held response.
	eBig := newTestEnv(t)
	var lines []string
	for i := 0; i < 300; i++ {
		ts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i*3) * time.Second) // clock-bound
		lines = append(lines,
			fmt.Sprintf(`{"type":"user","sessionId":"big","timestamp":%q,"message":{"role":"user","content":"go %d"}}`, ts.Format(time.RFC3339), i),
			fmt.Sprintf(`{"type":"assistant","sessionId":"big","timestamp":%q,"message":{"id":"m%d","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"c%d","name":"Read","input":{}}]}}`, ts.Add(time.Second).Format(time.RFC3339), i, i), // clock-bound
			fmt.Sprintf(`{"type":"user","sessionId":"big","timestamp":%q,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c%d","content":"ok"}]}}`, ts.Add(2*time.Second).Format(time.RFC3339), i),                                           // clock-bound
		)
	}
	lines = append(lines, `{"type":"user","sessionId":"big","timestamp":"2026-01-01T00:20:00Z","message":{"role":"user","content":"end"}}`)
	eBig.writeClaude("big.jsonl", strings.Join(lines, "\n")+"\n")
	if err := eBig.export(false); err != nil {
		t.Fatal(err)
	}
	if len(eBig.collector.Requests()) < 2 {
		t.Fatalf("expected >= 2 HTTP batch requests for 300-response file, got %d", len(eBig.collector.Requests()))
	}
	bigChats := spansByName(eBig.collector.Spans(), "gen_ai.chat")
	if len(bigChats) != 300 {
		t.Fatalf("expected 300 gen_ai.chat spans, got %d", len(bigChats))
	}
	bigIDs := map[string]int{}
	for _, sp := range eBig.collector.Spans() {
		bigIDs[sp["spanId"].(string)]++
	}
	for id, cnt := range bigIDs {
		if cnt != 1 {
			t.Fatalf("big file spanId %s duplicated %d times", id, cnt)
		}
	}

	// 2b. Finding 1.2: Claude file crossing BatchRecords (500) ON a new held 2-part assistant response (no user line between)
	//     exercises checkpoint rollback in ReadSessionBatch without splitting or dropping part 1 of the boundary response.
	eHeldSplit := newTestEnv(t)
	eHeldSplit.env["FACTORY_OTEL_CAPTURE"] = "full"
	var hLines []string
	// Each iteration without a user line between responses emits gen_ai.chat + agent.turn (2 records) when the next assistant starts;
	// 250 prior responses = 500 records emitted right as response 250's first part becomes held!
	for i := 0; i < 251; i++ {
		ts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i*2) * time.Second) // clock-bound
		if i == 250 {
			// Boundary response spans TWO parts: rollback MUST re-read part 1 so completion is "BOUND_P1\nBOUND_P2".
			hLines = append(hLines,
				fmt.Sprintf(`{"type":"assistant","sessionId":"hs","timestamp":%q,"message":{"id":"m250","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"BOUND_P1"}]}}`, ts.Format(time.RFC3339)),
				fmt.Sprintf(`{"type":"assistant","sessionId":"hs","timestamp":%q,"message":{"id":"m250","model":"cm","usage":{"output_tokens":7},"content":[{"type":"text","text":"BOUND_P2"}]}}`, ts.Add(time.Second).Format(time.RFC3339)), // clock-bound
			)
		} else {
			hLines = append(hLines,
				fmt.Sprintf(`{"type":"assistant","sessionId":"hs","timestamp":%q,"message":{"id":"m%d","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"r%d"}]}}`, ts.Format(time.RFC3339), i, i),
			)
		}
	}
	hLines = append(hLines, `{"type":"user","sessionId":"hs","timestamp":"2026-01-01T00:20:00Z","message":{"role":"user","content":"done"}}`)
	eHeldSplit.writeClaude("held-split.jsonl", strings.Join(hLines, "\n")+"\n")
	if err := eHeldSplit.export(false); err != nil {
		t.Fatal(err)
	}
	if len(eHeldSplit.collector.Requests()) < 2 {
		t.Fatalf("held-split expected >= 2 batch requests, got %d", len(eHeldSplit.collector.Requests()))
	}
	hsChats := spansByName(eHeldSplit.collector.Spans(), "gen_ai.chat")
	if len(hsChats) != 251 {
		t.Fatalf("held-split got %d chats, want 251", len(hsChats))
	}
	foundBound := false
	for _, sp := range hsChats {
		if rid, _ := attrStr(sp, "gen_ai.response.id"); rid == "m250" {
			foundBound = true
			if comp, _ := attrStr(sp, "factory.completion"); comp != "BOUND_P1\nBOUND_P2" {
				t.Fatalf("boundary held response m250 completion = %q, want BOUND_P1\\nBOUND_P2", comp)
			}
		}
	}
	if !foundBound {
		t.Fatalf("boundary held response m250 missing")
	}

	// 2c. Finding 2.1: full-capture pi file with <500 records but >4 MiB content splits on BatchBytes
	//     and checkpoints cursors.json after batch 1 (proven via SetStatuses(200, 503)).
	eBytes := newTestEnv(t)
	eBytes.env["FACTORY_OTEL_CAPTURE"] = "full"
	chunk64K := strings.Repeat("B", 65536)
	var bLines []string
	for i := 0; i < 80; i++ {
		bLines = append(bLines, fmt.Sprintf(
			`{"type":"message","id":"b%d","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":%d,"durationMs":10,"usage":{"output":5},"content":[{"type":"text","text":%q}]}}`,
			i, 1767225601000+i*100, chunk64K,
		))
	}
	bigPath := eBytes.writePi("bigbytes.jsonl", strings.Join(bLines, "\n")+"\n")
	realBig, _ := filepath.EvalSymlinks(bigPath)
	bigInfo, err := os.Stat(realBig)
	if err != nil {
		t.Fatal(err)
	}
	eBytes.collector.SetStatuses(200, 503)
	if err := eBytes.export(false); err == nil {
		t.Fatalf("expected error on batch 2 503")
	}
	curMid, err := telemetry.LoadCursors(filepath.Join(eBytes.factory, "state", "telemetry"), false)
	if err != nil {
		t.Fatal(err)
	}
	midOff := curMid.Sources[realBig].Offset
	if midOff <= 0 || midOff >= bigInfo.Size() {
		t.Fatalf("ReadSessionBatch must checkpoint cursors.json mid-file on BatchBytes: offset=%d, size=%d", midOff, bigInfo.Size())
	}
	eBytes.collector.SetStatuses(200)
	if err := eBytes.export(false); err != nil {
		t.Fatalf("retry after 503 failed: %v", err)
	}
	if len(eBytes.collector.Requests()) < 3 {
		t.Fatalf("BatchBytes split + retry expected >= 3 HTTP requests, got %d", len(eBytes.collector.Requests()))
	}
	// Count unique gen_ai.chat spanIds delivered across batch 1 (200) + retry batch 2 (200) — must be all 80.
	uniqueChats := map[string]bool{}
	for _, sp := range spansByName(eBytes.collector.Spans(), "gen_ai.chat") {
		uniqueChats[sp["spanId"].(string)] = true
	}
	if len(uniqueChats) != 80 {
		t.Fatalf("BatchBytes split + retry delivered %d unique chats, want 80", len(uniqueChats))
	}

	// 3. Upgrade 10-field "first" cursor + append 1 response -> only appended response exported.
	eFirst := newTestEnv(t)
	firstLine := `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}` + "\n"
	fp := eFirst.writePi("p.jsonl", firstLine)
	realFP, _ := filepath.EvalSymlinks(fp)
	stateDir := filepath.Join(eFirst.factory, "state", "telemetry")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	firstCursors := fmt.Sprintf(`{"version":1,"sources":{%q:{"offset":%d,"generation":0,"session":{"kind":"pi","conversation":null,"agent":null,"model":"m1","provider":null,"item":null,"prompt":null,"time":"1767225601","calls":[],"last":null}}},"series":{},"tree":{"final":false,"roots_sent":false,"extents":{},"round":null,"dispatches":[]}}`, realFP, len(firstLine))
	if err := os.WriteFile(filepath.Join(stateDir, "cursors.json"), []byte(firstCursors), 0o644); err != nil {
		t.Fatal(err)
	}
	eFirst.appendFile(fp, `{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","responseId":"appended-first","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := eFirst.export(false); err != nil {
		t.Fatal(err)
	}
	fChats := spansByName(eFirst.collector.Spans(), "gen_ai.chat")
	if len(fChats) != 1 {
		t.Fatalf("first-cursor upgrade expected 1 chat, got %d", len(fChats))
	}
	if id, _ := attrStr(fChats[0], "gen_ai.response.id"); id != "appended-first" {
		t.Fatalf("first-cursor upgrade chat id = %q, want appended-first", id)
	}

	// 4. Upgrade 16-field "hierarchy" cursor + append 1 response -> only appended response exported.
	eHier := newTestEnv(t)
	hp := eHier.writePi("p.jsonl", firstLine)
	realHP, _ := filepath.EvalSymlinks(hp)
	hStateDir := filepath.Join(eHier.factory, "state", "telemetry")
	if err := os.MkdirAll(hStateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hierCursors := fmt.Sprintf(`{"version":1,"sources":{%q:{"offset":%d,"generation":0,"session":{"kind":"pi","conversation":null,"agent":null,"model":"m1","provider":null,"item":null,"prompt":null,"time":"1767225601","calls":[],"last":null,"first":"1767225601","asked":null,"turn":null,"traces":{},"stretch":{},"cwd":null}}},"series":{},"tree":{"final":false,"roots_sent":false,"extents":{},"round":null,"dispatches":[]}}`, realHP, len(firstLine))
	if err := os.WriteFile(filepath.Join(hStateDir, "cursors.json"), []byte(hierCursors), 0o644); err != nil {
		t.Fatal(err)
	}
	eHier.appendFile(hp, `{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","responseId":"appended-hier","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := eHier.export(false); err != nil {
		t.Fatal(err)
	}
	hChats := spansByName(eHier.collector.Spans(), "gen_ai.chat")
	if len(hChats) != 1 {
		t.Fatalf("hierarchy-cursor upgrade expected 1 chat, got %d", len(hChats))
	}
	if id, _ := attrStr(hChats[0], "gen_ai.response.id"); id != "appended-hier" {
		t.Fatalf("hierarchy-cursor upgrade chat id = %q, want appended-hier", id)
	}

	// 5. Finding 1.4: firstTime OS error on unreadable 0o000 file with a 10-field "first" cursor skips without resetting offset.
	if os.Geteuid() != 0 {
		eFirstErr := newTestEnv(t)
		upPath := eFirstErr.writePi("unreadable-first.jsonl", firstLine+firstLine)
		realUP, _ := filepath.EvalSymlinks(upPath)
		upStateDir := filepath.Join(eFirstErr.factory, "state", "telemetry")
		if err := os.MkdirAll(upStateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		origOff := len(firstLine)
		upCursors := fmt.Sprintf(`{"version":1,"sources":{%q:{"offset":%d,"generation":0,"session":{"kind":"pi","conversation":null,"agent":null,"model":"m1","provider":null,"item":null,"prompt":null,"time":"1767225601","calls":[],"last":null}}},"series":{},"tree":{"final":false,"roots_sent":false,"extents":{},"round":null,"dispatches":[]}}`, realUP, origOff)
		if err := os.WriteFile(filepath.Join(upStateDir, "cursors.json"), []byte(upCursors), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(upPath, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(upPath, 0o644) })
		if err := eFirstErr.export(false); err != nil {
			t.Fatalf("export with unreadable first-cursor file failed: %v", err)
		}
		curAfter, err := telemetry.LoadCursors(upStateDir, false)
		if err != nil {
			t.Fatal(err)
		}
		if curAfter.Sources[realUP].Offset != int64(origOff) {
			t.Fatalf("firstTime OS error reset offset from %d to %d", origOff, curAfter.Sources[realUP].Offset)
		}
	}
}

func TestSessions_R7_AC2_RestartNoDuplicates(t *testing.T) {
	e := newTestEnv(t)
	p := e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	// First exporter run
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	// Append 1 response, fresh ExportPass run, then final ExportPass
	e.appendFile(p, `{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","timestamp":1767225603000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	all := e.collector.Spans()
	if len(spansByName(all, "gen_ai.chat")) != 3 || len(spansByName(all, "agent.turn")) != 3 {
		t.Fatalf("got %d chats and %d turns, want 3 each", len(spansByName(all, "gen_ai.chat")), len(spansByName(all, "agent.turn")))
	}
	seen := map[string]int{}
	for _, sp := range all {
		seen[sp["spanId"].(string)]++
	}
	for id, cnt := range seen {
		if cnt != 1 {
			t.Fatalf("spanId %s duplicated %d times across restart", id, cnt)
		}
	}
}

func TestSessions_R7_AC3_DelayedToolResultNoChatResend(t *testing.T) {
	e := newTestEnv(t)
	p := e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}}]}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	e.collector.Reset()
	e.appendFile(p, `{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "agent.tool_call")) != 1 || len(spansByName(e.collector.Spans(), "gen_ai.chat")) != 0 {
		t.Fatalf("second cycle expected 1 tool_call and 0 chat, got %+v", e.collector.Spans())
	}
}

func TestSessions_R7_AC4_RetryAfter503SameSpanIDs(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	e.collector.SetStatuses(503)
	if err := e.export(false); err == nil {
		t.Fatalf("expected error on 503")
	}
	firstAttempt := e.collector.Spans()
	if len(firstAttempt) != 2 {
		t.Fatalf("attempt 1 expected 2 spans, got %d", len(firstAttempt))
	}
	e.collector.Reset()
	e.collector.SetStatuses(200)
	if err := e.export(false); err != nil {
		t.Fatalf("attempt 2: %v", err)
	}
	secondAttempt := e.collector.Spans()
	if len(secondAttempt) != 2 {
		t.Fatalf("attempt 2 expected 2 spans, got %d", len(secondAttempt))
	}
	for i := range firstAttempt {
		if firstAttempt[i]["spanId"] != secondAttempt[i]["spanId"] {
			t.Fatalf("spanId mismatch on retry: %v vs %v", firstAttempt[i]["spanId"], secondAttempt[i]["spanId"])
		}
	}
}

func TestSessions_R7_AC5_DeterministicIDsAndSingleFileDamagedReset(t *testing.T) {
	e := newTestEnv(t)
	p1 := e.writePi("p1.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	p2 := e.writePi("p2.jsonl", `{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	wantChat1 := indepSpanID("gen_ai.chat", "pi", "p1", "r1")
	wantTurn1 := indepSpanID("agent.turn", "pi", "p1", "r1")
	firstChat := spansByName(e.collector.Spans(), "gen_ai.chat")[0]["spanId"]
	firstTurn := spansByName(e.collector.Spans(), "agent.turn")[0]["spanId"]
	if firstChat != wantChat1 || firstTurn != wantTurn1 {
		t.Fatalf("IDs mismatch: chat=%v (want %s), turn=%v (want %s)", firstChat, wantChat1, firstTurn, wantTurn1)
	}

	// Delete cursors.json and re-export -> identical span IDs.
	cursorsPath := filepath.Join(e.factory, "state", "telemetry", "cursors.json")
	if err := os.Remove(cursorsPath); err != nil {
		t.Fatal(err)
	}
	e.collector.Reset()
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	secondChat := spansByName(e.collector.Spans(), "gen_ai.chat")[0]["spanId"]
	secondTurn := spansByName(e.collector.Spans(), "agent.turn")[0]["spanId"]
	if secondChat != wantChat1 || secondTurn != wantTurn1 {
		t.Fatalf("after removing cursors.json IDs differed: %v/%v", secondChat, secondTurn)
	}

	// Corrupt ONLY p1's session object in cursors.json -> p1 resets to offset 0, p2 stays intact, no cursors.json.bad!
	realP1, _ := filepath.EvalSymlinks(p1)
	realP2, _ := filepath.EvalSymlinks(p2)
	raw, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var cDoc map[string]any
	if err := json.Unmarshal(raw, &cDoc); err != nil {
		t.Fatal(err)
	}
	sources := cDoc["sources"].(map[string]any)
	sources[realP1].(map[string]any)["session"] = map[string]any{"broken": true}
	p2BeforeOff := sources[realP2].(map[string]any)["offset"]
	modRaw, _ := json.Marshal(cDoc)
	if err := os.WriteFile(cursorsPath, modRaw, 0o644); err != nil {
		t.Fatal(err)
	}

	e.collector.Reset()
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cursorsPath + ".bad"); !os.IsNotExist(err) {
		t.Fatalf("damaged session object must not rename cursors.json to .bad")
	}
	// Only p1 was re-exported; p2 was NOT re-exported.
	chatsAfter := spansByName(e.collector.Spans(), "gen_ai.chat")
	if len(chatsAfter) != 1 || chatsAfter[0]["spanId"] != wantChat1 {
		t.Fatalf("expected only p1 re-exported with same spanId, got %+v", chatsAfter)
	}
	raw2, _ := os.ReadFile(cursorsPath)
	var cDoc2 map[string]any
	_ = json.Unmarshal(raw2, &cDoc2)
	if cDoc2["sources"].(map[string]any)[realP2].(map[string]any)["offset"] != p2BeforeOff {
		t.Fatalf("p2 cursor should remain unchanged")
	}
}

func TestSessions_R7_AC6_InvalidAndIncompleteLines(t *testing.T) {
	e := newTestEnv(t)
	p := e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`not json at all`,
		`{"type":"message","value":NaN}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`, // no trailing newline!
	}, "\n"))
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := len(spansByName(e.collector.Spans(), "gen_ai.chat")); got != 1 {
		t.Fatalf("pass 1 expected 1 chat, got %d", got)
	}
	e.collector.Reset()
	e.appendFile(p, "\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := len(spansByName(e.collector.Spans(), "gen_ai.chat")); got != 1 {
		t.Fatalf("pass 2 after newline expected 1 chat, got %d", got)
	}
}

func TestSessions_R7_AC7_ShorterFileResetsFromStart(t *testing.T) {
	e := newTestEnv(t)
	longContent := strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"old1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","responseId":"old2","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n") + "\n"
	p := e.writePi("p.jsonl", longContent)
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	e.collector.Reset()
	shortContent := `{"type":"message","id":"r-new","timestamp":"2026-01-01T00:00:10Z","message":{"role":"assistant","model":"m1","responseId":"fresh","timestamp":1767225610000,"durationMs":100,"usage":{"output":5}}}` + "\n"
	if err := os.WriteFile(p, []byte(shortContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	chats := spansByName(e.collector.Spans(), "gen_ai.chat")
	if len(chats) != 1 {
		t.Fatalf("expected 1 new chat after truncation, got %d", len(chats))
	}
	if id, _ := attrStr(chats[0], "gen_ai.response.id"); id != "fresh" {
		t.Fatalf("got response.id=%q, want fresh", id)
	}
}

func TestSessions_R8_AC1_TurnPerResponseBothCLIs(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","timestamp":1767225603000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":"ok"}]}}`,
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:03Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"done"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	piTurns, clTurns := 0, 0
	for _, sp := range spansByName(e.collector.Spans(), "agent.turn") {
		if k, _ := attrStr(sp, "agent.kind"); k == "pi" {
			piTurns++
		} else if k == "claude" {
			clTurns++
		}
	}
	if piTurns != 2 || clTurns != 2 {
		t.Fatalf("turns pi=%d claude=%d, want 2 each", piTurns, clTurns)
	}
}

func TestSessions_R8_AC2_IncompleteTurnHeldUntilPrompt(t *testing.T) {
	e := newTestEnv(t)
	p := e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "gen_ai.chat")) != 1 || len(spansByName(e.collector.Spans(), "agent.tool_call")) != 1 || len(spansByName(e.collector.Spans(), "agent.turn")) != 0 {
		t.Fatalf("pass 1 expected chat+tool_call and 0 turns")
	}
	e.collector.Reset()
	e.appendFile(p, `{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:05Z","message":{"role":"user","content":"next"}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := len(spansByName(e.collector.Spans(), "agent.turn")); got != 1 {
		t.Fatalf("pass 2 expected 1 turn, got %d", got)
	}
	e.collector.Reset()
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := len(e.collector.Spans()); got != 0 {
		t.Fatalf("pass 3 expected 0 spans, got %d", got)
	}
}

func TestSessions_R8_AC3_ChatParentIsTurn(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	chat := spansByName(e.collector.Spans(), "gen_ai.chat")[0]
	turn := spansByName(e.collector.Spans(), "agent.turn")[0]
	wantTurn := indepSpanID("agent.turn", "pi", "p", "r1")
	if turn["spanId"] != wantTurn || chat["parentSpanId"] != wantTurn || chat["traceId"] != turn["traceId"] {
		t.Fatalf("chat parent mismatch: chat=%+v turn=%+v", chat, turn)
	}
}

func TestSessions_R8_AC4_TurnSpansMinStartToMaxEnd(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":1000,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"bash","arguments":{"command":"ls"}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:06Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225606000,"durationMs":3000,"content":"ok"}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"ls"}}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:41Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":"ok"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byKind := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.turn") {
		k, _ := attrStr(sp, "agent.kind")
		byKind[k] = sp
	}
	sp, ep := spanTimes(t, byKind["pi"])
	if sp != 1767225601000000000 || ep != 1767225606000000000 {
		t.Fatalf("pi turn times = (%d, %d)", sp, ep)
	}
	sc, ec := spanTimes(t, byKind["claude"])
	if sc != 1767225600000000000 || ec != 1767225641000000000 {
		t.Fatalf("claude turn times = (%d, %d)", sc, ec)
	}
}

func TestSessions_R8_AC5_UnresolvedToolCallDroppedOnTurnComplete(t *testing.T) {
	e := newTestEnv(t)
	p := e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":500,"usage":{"output":5},"content":[{"type":"toolCall","id":"orphan","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:10Z","message":{"role":"user","content":"next"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	turn := spansByName(e.collector.Spans(), "agent.turn")[0]
	chat := spansByName(e.collector.Spans(), "gen_ai.chat")[0]
	ts, te := spanTimes(t, turn)
	cs, ce := spanTimes(t, chat)
	if ts != cs || te != ce {
		t.Fatalf("turn times (%d,%d) != chat times (%d,%d)", ts, te, cs, ce)
	}
	if len(spansByName(e.collector.Spans(), "agent.tool_call")) != 0 {
		t.Fatalf("expected 0 tool_call spans")
	}
	// Late result appended after turn completed must be ignored!
	e.collector.Reset()
	e.appendFile(p, `{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:20Z","message":{"role":"toolResult","toolCallId":"orphan","timestamp":1767225620000,"durationMs":10,"content":"too late"}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "agent.tool_call")) != 0 {
		t.Fatalf("late tool result after turn completion must be ignored")
	}
}

func TestSessions_R8_AC6_TurnConversationID(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"session","id":"s-one","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	turn := spansByName(e.collector.Spans(), "agent.turn")[0]
	if cid, _ := attrStr(turn, "gen_ai.conversation.id"); cid != "s-one" {
		t.Fatalf("turn conversation.id = %q, want s-one", cid)
	}
}

func TestSessions_R8_AC7_TurnHasNoTokensOrCost(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"input":10,"output":20,"cacheRead":30,"cacheWrite":40,"cost":{"total":0.5}}}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	turn := spansByName(e.collector.Spans(), "agent.turn")[0]
	chat := spansByName(e.collector.Spans(), "gen_ai.chat")[0]
	for _, k := range []string{
		"gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens",
		"gen_ai.usage.cache_read.input_tokens", "gen_ai.usage.cache_creation.input_tokens",
		"factory.cost.estimated_usd",
	} {
		if hasAttr(turn, k) {
			t.Fatalf("agent.turn must not carry %s", k)
		}
		if !hasAttr(chat, k) {
			t.Fatalf("gen_ai.chat must carry %s", k)
		}
	}
}

func TestSessions_R9_AC1_SessionPerFileAndTrace(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "A"}, testItemSpec{ID: "C"})
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: start"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: start"}}`,
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"c"}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":"Item A: start"}}`,
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:03Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"a"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	sessions := spansByName(e.collector.Spans(), "agent.session")
	piC, clC, clA := 0, 0, 0
	for _, sp := range sessions {
		k, _ := attrStr(sp, "agent.kind")
		tid := sp["traceId"]
		if k == "pi" && tid == e.traceID("C") {
			piC++
		} else if k == "claude" && tid == e.traceID("C") {
			clC++
		} else if k == "claude" && tid == e.traceID("A") {
			clA++
		}
	}
	if len(sessions) != 3 || piC != 1 || clC != 1 || clA != 1 {
		t.Fatalf("sessions mismatch total=%d piC=%d clC=%d clA=%d", len(sessions), piC, clC, clA)
	}
}

func TestSessions_R9_AC2_SessionWaitsUntilEndedByNewerFile(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("f1.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-x","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "agent.session")) != 0 {
		t.Fatalf("active session must not emit agent.session yet")
	}
	// Finding 1.2: second file of the same agent with first == last (2026-01-01T00:00:01Z) MUST NOT end f1 (strict >)!
	e.collector.Reset()
	e.writePi("f-eq.jsonl", `{"type":"session_info","name":"wf-x","timestamp":"2026-01-01T00:00:01Z"}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "agent.session")) != 0 {
		t.Fatalf("equal timestamp (first == last) must NOT end f1")
	}
	e.collector.Reset()
	e.writePi("f2.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-x","timestamp":"2026-01-01T00:00:10Z"}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:11Z","message":{"role":"assistant","model":"m1","timestamp":1767225611000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	sessions := spansByName(e.collector.Spans(), "agent.session")
	wantF1 := indepSessionSpanID("pi", "f1", "", 0)
	if len(sessions) != 1 || sessions[0]["spanId"] != wantF1 {
		t.Fatalf("expected only f1 agent.session (%s), got %+v", wantF1, sessions)
	}
}

func TestSessions_R9_AC3_TurnAndCompactionParentIsSession(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "C"})
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item C: start"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"compaction","id":"cmp1","timestamp":"2026-01-01T00:00:05Z"}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	wantSess := indepSessionSpanID("pi", "p", "C", 0)
	sess := spansByName(e.collector.Spans(), "agent.session")[0]
	turn := spansByName(e.collector.Spans(), "agent.turn")[0]
	comp := spansByName(e.collector.Spans(), "agent.compaction")[0]
	if sess["spanId"] != wantSess || turn["parentSpanId"] != wantSess || comp["parentSpanId"] != wantSess {
		t.Fatalf("parent mismatch: sess=%v turn.parent=%v comp.parent=%v want=%s", sess["spanId"], turn["parentSpanId"], comp["parentSpanId"], wantSess)
	}
}

func TestSessions_R9_AC4_SessionMinStartMaxEnd(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":1000,"usage":{"output":5}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:10Z","message":{"role":"assistant","model":"m1","timestamp":1767225610000,"durationMs":2000,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	s, end := spanTimes(t, spansByName(e.collector.Spans(), "agent.session")[0])
	if s != 1767225601000000000 || end != 1767225612000000000 {
		t.Fatalf("session times = (%d, %d), want (1767225601000000000, 1767225612000000000)", s, end)
	}
}

func TestSessions_R9_AC5_SessionConversationID(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"session","id":"s-one","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", `{"type":"assistant","sessionId":"cl-conv","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[]}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byKind := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.session") {
		k, _ := attrStr(sp, "agent.kind")
		byKind[k] = sp
	}
	if cid, _ := attrStr(byKind["pi"], "gen_ai.conversation.id"); cid != "s-one" {
		t.Fatalf("pi session conv = %q", cid)
	}
	if cid, _ := attrStr(byKind["claude"], "gen_ai.conversation.id"); cid != "cl-conv" {
		t.Fatalf("claude session conv = %q", cid)
	}
}

func TestSessions_R9_AC6_SessionItemIDAttribute(t *testing.T) {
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
	for _, sp := range spansByName(e.collector.Spans(), "agent.session") {
		if sp["traceId"] == e.traceID("C") {
			if id, _ := attrStr(sp, "factory.item.id"); id != "C" {
				t.Fatalf("item C session factory.item.id = %q", id)
			}
		} else {
			if hasAttr(sp, "factory.item.id") {
				t.Fatalf("round session must not carry factory.item.id")
			}
		}
	}
}

func TestSessions_R9_AC7_SessionStretchAfterFinalAppend(t *testing.T) {
	e := newTestEnv(t)
	p := e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	sess0 := spansByName(e.collector.Spans(), "agent.session")[0]["spanId"]
	if sess0 != indepSessionSpanID("pi", "p", "", 0) {
		t.Fatalf("stretch 0 spanId mismatch: %v", sess0)
	}

	e.collector.Reset()
	e.appendFile(p, strings.Join([]string{
		`{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:10Z","message":{"role":"user","content":"more"}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:11Z","message":{"role":"assistant","model":"m1","timestamp":1767225611000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	sessions2 := spansByName(e.collector.Spans(), "agent.session")
	wantSess1 := indepSessionSpanID("pi", "p", "", 1)
	if len(sessions2) != 1 || sessions2[0]["spanId"] != wantSess1 || sessions2[0]["spanId"] == sess0 {
		t.Fatalf("stretch 1 session mismatch: got %+v, want %s", sessions2, wantSess1)
	}
	turns2 := spansByName(e.collector.Spans(), "agent.turn")
	if len(turns2) != 1 || turns2[0]["parentSpanId"] != wantSess1 {
		t.Fatalf("new turn parent should be stretch 1 session %s, got %+v", wantSess1, turns2)
	}
}

func TestSessions_R9_AC8_SessionSpanIDDeterministic(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	want := indepSessionSpanID("pi", "p", "", 0)
	id1 := spansByName(e.collector.Spans(), "agent.session")[0]["spanId"]
	if id1 != want {
		t.Fatalf("run 1 session spanId = %v, want %s", id1, want)
	}
	if err := os.Remove(filepath.Join(e.factory, "state", "telemetry", "cursors.json")); err != nil {
		t.Fatal(err)
	}
	e.collector.Reset()
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	id2 := spansByName(e.collector.Spans(), "agent.session")[0]["spanId"]
	if id2 != want {
		t.Fatalf("run 2 session spanId = %v, want %s", id2, want)
	}
}

func TestSessions_Hooks_PhaseAndResponseMetrics(t *testing.T) {
	e := newTestEnv(t)
	e.writeItems(testItemSpec{ID: "A"})

	RegisterPhaseResolver(func(factoryDir string) func(item string, startNano uint64) string {
		return func(item string, startNano uint64) string {
			if item == "A" {
				return "implementation"
			}
			return ""
		}
	})
	defer RegisterPhaseResolver(nil)

	type hookCall struct {
		recCount int
		ended    *ClaudeCostSnapshot
	}
	var calls []hookCall
	RegisterResponseMetricsHook(func(ctx context.Context, pass *telemetry.ExportContext, records []telemetry.Record, endedClaude *ClaudeCostSnapshot) (bool, error) {
		var snapCopy *ClaudeCostSnapshot
		if endedClaude != nil {
			cp := *endedClaude
			snapCopy = &cp
		}
		calls = append(calls, hookCall{recCount: len(records), ended: snapCopy})
		var costRec *telemetry.Record
		if endedClaude != nil {
			r := telemetry.CostRecord(endedClaude.Agent, endedClaude.Item, endedClaude.WhenNano, endedClaude.Amount)
			costRec = &r
		}
		if err := pass.PostResponseMetrics(ctx, records, costRec); err != nil {
			return false, err
		}
		return endedClaude != nil, nil
	})
	defer RegisterResponseMetricsHook(nil)

	// 1. pi session -> phase attached on item A spans; endedClaude must always be nil for pi.
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item A: go"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5,"cost":{"total":0.1}}}}`,
	}, "\n")+"\n")
	// 2. Claude session initially WITHOUT cost-state -> endedClaude nil on pass 1 and final pass 1.
	clPath := e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sc","agentName":"wf-impl","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item A: work"}}`,
		`{"type":"assistant","sessionId":"sc","agentName":"wf-impl","timestamp":"2026-01-01T00:00:01Z","message":{"id":"cm1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"done"}]}}`,
	}, "\n")+"\n")

	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	// Verify factory.item.phase attached to item A session spans.
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		if phase, _ := attrStr(sp, "factory.item.phase"); phase != "implementation" {
			t.Fatalf("expected factory.item.phase=implementation, got %q", phase)
		}
	}
	for _, c := range calls {
		if c.ended != nil {
			t.Fatalf("expected endedClaude == nil before cost-state, got %+v", c.ended)
		}
	}

	// 3. Append cost-state AFTER closing pass -> zero-span closing pass MUST invoke hook with populated ClaudeCostSnapshot
	//    and persist state.CostAdded = "1.5" AND Cursors.Series atomically!
	calls = nil
	e.collector.Reset()
	e.appendFile(clPath, `{"type":"cost-state","totalCostUSD":1.5}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	var gotSnap *ClaudeCostSnapshot
	for _, c := range calls {
		if c.ended != nil {
			gotSnap = c.ended
			if c.recCount != 0 {
				t.Fatalf("expected zero-span closing pass, got %d records", c.recCount)
			}
		}
	}
	if gotSnap == nil || gotSnap.Agent != "wf-impl" || gotSnap.Item != "A" || gotSnap.WhenNano != 1767225601000000000 || gotSnap.Amount != 1.5 {
		t.Fatalf("ClaudeCostSnapshot mismatch: %+v", gotSnap)
	}
	if len(e.collector.Metrics()) == 0 {
		t.Fatalf("expected factory.cost.usd metric posted")
	}

	// Verify cursors.json persisted cost_added == "1.5" and non-empty series!
	cur, err := telemetry.LoadCursors(filepath.Join(e.factory, "state", "telemetry"), false)
	if err != nil {
		t.Fatal(err)
	}
	realCl, _ := filepath.EvalSymlinks(clPath)
	st, _, err := LoadState(nil, cur.Sources[realCl].Session, realCl, "claude", cur.Sources[realCl].Offset)
	if err != nil || st == nil || st.CostAdded == nil || *st.CostAdded != "1.5" {
		t.Fatalf("cost_added not persisted: %+v", st)
	}
	if len(cur.Series) == 0 {
		t.Fatalf("Cursors.Series not persisted atomically with CostAdded")
	}

	// 4. Subsequent --final with no new cost (costToAdd <= 0) must NOT invoke hook at all (len(calls) == 0, Finding 1.4).
	calls = nil
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Fatalf("costToAdd == 0 with no open work must make 0 hook calls, got %+v", calls)
	}

	// 5. Claude session with cost-state but NO timestamp (state.Time == nil) must pass nil endedClaude.
	eNoTime := newTestEnv(t)
	eNoTime.writeClaude("notime.jsonl", `{"type":"cost-state","totalCostUSD":2.0}`+"\n")
	calls = nil
	if err := eNoTime.export(true); err != nil {
		t.Fatal(err)
	}
	for _, c := range calls {
		if c.ended != nil {
			t.Fatalf("state.Time == nil must pass nil endedClaude, got %+v", c.ended)
		}
	}
}
