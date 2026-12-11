package sessions

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func jsonStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestSessions_R14_AC1_ToolFailureErrorTypes(t *testing.T) {
	e := newTestEnv(t)
	piCases := []struct {
		id, tool, text, want string
	}{
		{"p-exit", "bash", "oops\nCommand exited with code 2", "command_exit_nonzero"},
		{"p-to", "bash", "Command timed out after 30 seconds", "command_timeout"},
		{"p-lock", "bash", "with-lock: res is still held after 60s\nCommand exited with code 75", "lock_busy"},
		{"p-abort", "bash", "Command aborted", "aborted"},
		{"p-op-abort", "read", "Operation aborted", "aborted"},
		{"p-edit1", "edit", "Could not find the exact text in f.txt. Make sure...", "edit_mismatch"},
		{"p-edit2", "edit", "Could not find edits[1] in f.txt", "edit_mismatch"},
		{"p-inv", "read", "Tool nope not found", "invalid_input"},
		{"p-unk", "read", "ENOENT: no such file or directory", "unknown"},
	}
	var piLines []string
	var piToolCalls []string
	for _, tc := range piCases {
		piToolCalls = append(piToolCalls, fmt.Sprintf(`{"type":"toolCall","id":%q,"name":%q,"arguments":{}}`, tc.id, tc.tool))
	}
	piLines = append(piLines, fmt.Sprintf(`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[%s]}}`, strings.Join(piToolCalls, ",")))
	for i, tc := range piCases {
		piLines = append(piLines, fmt.Sprintf(`{"type":"message","id":"tr%d","timestamp":"2026-01-01T00:00:%02dZ","message":{"role":"toolResult","toolCallId":%q,"timestamp":%d,"durationMs":10,"isError":true,"content":%s}}`, i, i+2, tc.id, 1767225602000+i*1000, jsonStr(tc.text)))
	}
	e.writePi("p.jsonl", strings.Join(piLines, "\n")+"\n")

	clCases := []struct {
		id, tool, text, want string
	}{
		{"c-exit", "Bash", "Exit code 1\nfailed", "command_exit_nonzero"},
		{"c-exit-done", "Bash", "Exit code 1\ndone", "command_exit_nonzero"},
		{"c-to", "Bash", "Exit code 1\nCommand timed out after 2m", "command_timeout"},
		{"c-perm1", "Bash", "<tool_use_error>Permission for this action was denied by user</tool_use_error>", "permission_denied"},
		{"c-perm2", "Bash", "Permission for this command was denied by a built-in Claude Code safety check", "permission_denied"},
		{"c-perm3", "Bash", "Blocked: sleep 30 followed by: echo hi", "permission_denied"},
		{"c-edit", "Edit", "String to replace not found in file", "edit_mismatch"},
		{"c-medit", "MultiEdit", "Found 2 matches of the string to replace in file", "edit_mismatch"},
		{"c-abort", "Bash", "[Request interrupted by user for tool use]", "aborted"},
		{"c-tok", "Read", "File content (31550 tokens) exceeds maximum allowed tokens (25000)", "invalid_input"},
	}
	var clCalls, clResults []string
	for _, tc := range clCases {
		clCalls = append(clCalls, fmt.Sprintf(`{"type":"tool_use","id":%q,"name":%q,"input":{}}`, tc.id, tc.tool))
		clResults = append(clResults, fmt.Sprintf(`{"type":"tool_result","tool_use_id":%q,"is_error":true,"content":%s}`, tc.id, jsonStr(tc.text)))
	}
	e.writeClaude("c.jsonl", strings.Join([]string{
		fmt.Sprintf(`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[%s]}}`, strings.Join(clCalls, ",")),
		fmt.Sprintf(`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[%s]}}`, strings.Join(clResults, ",")),
	}, "\n")+"\n")

	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	for _, tc := range piCases {
		if got, _ := attrStr(byID[tc.id], "error.type"); got != tc.want {
			t.Fatalf("%s error.type = %q, want %q", tc.id, got, tc.want)
		}
	}
	for _, tc := range clCases {
		if got, _ := attrStr(byID[tc.id], "error.type"); got != tc.want {
			t.Fatalf("%s error.type = %q, want %q", tc.id, got, tc.want)
		}
	}
}

func TestSessions_R14_AC2_ProcessExitCode(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"p-e2","name":"bash","arguments":{}},{"type":"toolCall","id":"p-to","name":"bash","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"p-e2","timestamp":1767225602000,"durationMs":10,"isError":true,"content":"Command exited with code 2"}}`,
		`{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"p-to","timestamp":1767225603000,"durationMs":10,"isError":true,"content":"Command timed out after 30 seconds"}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"c-e1","name":"Bash","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c-e1","is_error":true,"content":"Exit code 1\nerr"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	if v, ok := attrInt(byID["p-e2"], "process.exit_code"); !ok || v != "2" {
		t.Fatalf("p-e2 exit_code = (%q,%v), want 2", v, ok)
	}
	if v, ok := attrInt(byID["c-e1"], "process.exit_code"); !ok || v != "1" {
		t.Fatalf("c-e1 exit_code = (%q,%v), want 1", v, ok)
	}
	if hasAttr(byID["p-to"], "process.exit_code") {
		t.Fatalf("p-to timeout must not carry process.exit_code")
	}
}

func TestSessions_R14_AC3_ToolTimedOutBool(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"to","name":"bash","arguments":{}},{"type":"toolCall","id":"ex","name":"bash","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"to","timestamp":1767225602000,"durationMs":10,"isError":true,"content":"Command timed out after 30 seconds"}}`,
		`{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"ex","timestamp":1767225603000,"durationMs":10,"isError":true,"content":"Command exited with code 2"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	if v, ok := attrBool(byID["to"], "factory.tool.timed_out"); !ok || !v {
		t.Fatalf("to timed_out = (%v,%v), want true", v, ok)
	}
	if v, ok := attrBool(byID["ex"], "factory.tool.timed_out"); !ok || v {
		t.Fatalf("ex timed_out = (%v,%v), want false", v, ok)
	}
}

func TestSessions_R14_AC4_MetadataFixedMessagesNoLeak(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "metadata"
	piCases := []struct {
		id, tool, text, wantMsg string
	}{
		{"c1", "bash", "SECRET_M1\nCommand exited with code 2", "command exited with code 2"},
		{"c2", "bash", "SECRET_M2\nCommand timed out after 30 seconds", "command timed out"},
		{"c3", "bash", "SECRET_M3\nwith-lock: r is still held after 60s\nCommand exited with code 75", "command exited with code 75"},
		{"c4", "bash", "SECRET_M4\nCommand aborted", "aborted"},
		{"c5", "edit", "Could not find the exact text in SECRET_M5", "edit text not found"},
		{"c6", "read", "Tool SECRET_M6 not found", "invalid input"},
		{"c7", "read", "ENOENT: SECRET_M7", "tool error"},
	}
	var calls, lines []string
	for _, tc := range piCases {
		calls = append(calls, fmt.Sprintf(`{"type":"toolCall","id":%q,"name":%q,"arguments":{}}`, tc.id, tc.tool))
	}
	lines = append(lines, fmt.Sprintf(`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[%s]}}`, strings.Join(calls, ",")))
	for i, tc := range piCases {
		lines = append(lines, fmt.Sprintf(`{"type":"message","id":"tr%d","timestamp":"2026-01-01T00:00:%02dZ","message":{"role":"toolResult","toolCallId":%q,"timestamp":%d,"durationMs":10,"isError":true,"content":%s}}`, i, i+2, tc.id, 1767225602000+i*1000, jsonStr(tc.text)))
	}
	e.writePi("p.jsonl", strings.Join(lines, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"c8","name":"Bash","input":{}},{"type":"tool_use","id":"c9","name":"Bash","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c8","is_error":true,"content":"Exit code 1\nSECRET_M8"},{"type":"tool_result","tool_use_id":"c9","is_error":true,"content":"Permission for this action was denied SECRET_M9"}]}}`,
	}, "\n")+"\n")

	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	body := allDecodedBodies(e.collector)
	for i := 1; i <= 9; i++ {
		if strings.Contains(body, fmt.Sprintf("SECRET_M%d", i)) {
			t.Fatalf("SECRET_M%d leaked in metadata capture", i)
		}
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	for _, tc := range piCases {
		if _, msg := spanStatus(byID[tc.id]); msg != tc.wantMsg {
			t.Fatalf("%s status.message = %q, want %q", tc.id, msg, tc.wantMsg)
		}
	}
	if _, msg := spanStatus(byID["c8"]); msg != "command exited with code 1" {
		t.Fatalf("c8 status.message = %q", msg)
	}
	if _, msg := spanStatus(byID["c9"]); msg != "permission denied" {
		t.Fatalf("c9 status.message = %q", msg)
	}
}

func TestSessions_R14_AC5_FullStatusMessageLineChoiceAnd256Cut(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "full"
	long300 := strings.Repeat("x", 300)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"bash","arguments":{}},{"type":"toolCall","id":"c2","name":"bash","arguments":{}},{"type":"toolCall","id":"c3","name":"bash","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"isError":true,"content":"building\nFAIL: marker-x\n\nCommand exited with code 1"}}`,
		`{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"c2","timestamp":1767225603000,"durationMs":10,"isError":true,"content":"Command timed out after 30 seconds"}}`,
		fmt.Sprintf(`{"type":"message","id":"tr3","timestamp":"2026-01-01T00:00:04Z","message":{"role":"toolResult","toolCallId":"c3","timestamp":1767225604000,"durationMs":10,"isError":true,"content":%s}}`, jsonStr(long300+"\nCommand exited with code 1")),
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	if _, msg := spanStatus(byID["c1"]); msg != "FAIL: marker-x" {
		t.Fatalf("c1 msg = %q", msg)
	}
	if _, msg := spanStatus(byID["c2"]); msg != "Command timed out after 30 seconds" {
		t.Fatalf("c2 msg = %q", msg)
	}
	if _, msg := spanStatus(byID["c3"]); msg != long300[:256] {
		t.Fatalf("c3 len=%d, want 256", len(msg))
	}
}

func TestSessions_R14_AC6_FullStatusMessageRedactsTokenAndPEM(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "full"
	tok := "gh" + "p_" + "1234567890ab" + strings.Repeat("Z", 20) // 36 chars total
	boundaryLine := strings.Repeat("a", 240) + tok
	pemBlock := "-----BEGIN " + "PRIVATE KEY-----\nINNER_KEY_SECRET_LINE\n-----END " + "PRIVATE KEY-----"
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c-tok","name":"bash","arguments":{}},{"type":"toolCall","id":"c-bound","name":"bash","arguments":{}},{"type":"toolCall","id":"c-pem","name":"bash","arguments":{}}]}}`,
		fmt.Sprintf(`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c-tok","timestamp":1767225602000,"durationMs":10,"isError":true,"content":%s}}`, jsonStr("failed "+tok+"\nCommand exited with code 1")),
		fmt.Sprintf(`{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"c-bound","timestamp":1767225603000,"durationMs":10,"isError":true,"content":%s}}`, jsonStr(boundaryLine+"\nCommand exited with code 1")),
		fmt.Sprintf(`{"type":"message","id":"tr3","timestamp":"2026-01-01T00:00:04Z","message":{"role":"toolResult","toolCallId":"c-pem","timestamp":1767225604000,"durationMs":10,"isError":true,"content":%s}}`, jsonStr(pemBlock+"\nCommand exited with code 1")),
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	body := allDecodedBodies(e.collector)
	if strings.Contains(body, "gh"+"p_1234567890ab") || strings.Contains(body, "INNER_KEY_SECRET_LINE") {
		t.Fatalf("secret leaked in body")
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	if _, msg := spanStatus(byID["c-tok"]); msg != "failed [REDACTED]" {
		t.Fatalf("c-tok msg = %q", msg)
	}
	if _, msg := spanStatus(byID["c-bound"]); msg != strings.Repeat("a", 240)+"[REDACTED]" {
		t.Fatalf("c-bound msg = %q", msg)
	}
	if _, msg := spanStatus(byID["c-pem"]); msg != "[REDACTED]" {
		t.Fatalf("c-pem msg = %q, want [REDACTED]", msg)
	}
}

func TestSessions_R14_AC7_SuccessfulToolCallNoFailureAttrsWithContrast(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"ok1","name":"bash","arguments":{"command":"ls"}},{"type":"toolCall","id":"err1","name":"bash","arguments":{"command":"false"}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"ok1","timestamp":1767225602000,"durationMs":10,"isError":false,"content":"ok\nCommand exited with code 0"}}`,
		`{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"err1","timestamp":1767225603000,"durationMs":10,"isError":true,"content":"Command exited with code 1"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	okSp := byID["ok1"]
	for _, k := range []string{"error.type", "process.exit_code", "factory.tool.timed_out"} {
		if hasAttr(okSp, k) {
			t.Fatalf("ok tool_call must not carry %s", k)
		}
	}
	if code, msg := spanStatus(okSp); code != 0 || msg != "" {
		t.Fatalf("ok tool_call status = (%d, %q), want (0, empty)", code, msg)
	}
	// Contrast: failed call in the same run carries all failure attrs + status.code 2.
	errSp := byID["err1"]
	if code, msg := spanStatus(errSp); code != 2 || msg == "" || !hasAttr(errSp, "error.type") || !hasAttr(errSp, "process.exit_code") || !hasAttr(errSp, "factory.tool.timed_out") {
		t.Fatalf("contrast failed tool_call incomplete: %+v", errSp)
	}
}

func TestSessions_R15_AC1_ModelError(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","stopReason":"error","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	chat := spansByName(e.collector.Spans(), "gen_ai.chat")[0]
	if code, _ := spanStatus(chat); code != 2 {
		t.Fatalf("status.code = %d, want 2", code)
	}
	if et, _ := attrStr(chat, "error.type"); et != "model_error" {
		t.Fatalf("error.type = %q, want model_error", et)
	}
}

func TestSessions_R15_AC2_ModelAborted(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","stopReason":"aborted","timestamp":1767225601000,"durationMs":100,"usage":{"output":0}}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	chat := spansByName(e.collector.Spans(), "gen_ai.chat")[0]
	if code, _ := spanStatus(chat); code != 2 {
		t.Fatalf("status.code = %d, want 2", code)
	}
	if et, _ := attrStr(chat, "error.type"); et != "aborted" {
		t.Fatalf("error.type = %q, want aborted", et)
	}
}

func TestSessions_R15_AC3_EmptyModelResponse(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r-empty","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","stopReason":"stop","timestamp":1767225601000,"durationMs":100,"usage":{"output":0}}}`,
		`{"type":"message","id":"r-withid","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","stopReason":"stop","responseId":"resp-ok","timestamp":1767225602000,"durationMs":100,"usage":{"output":0}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		bySpan[sp["spanId"].(string)] = sp
	}
	spEmpty := bySpan[indepSpanID("gen_ai.chat", "pi", "p", "r-empty")]
	spWithID := bySpan[indepSpanID("gen_ai.chat", "pi", "p", "r-withid")]
	if code, _ := spanStatus(spEmpty); code != 2 {
		t.Fatalf("empty response status.code = %d, want 2", code)
	}
	if et, _ := attrStr(spEmpty, "error.type"); et != "empty_model_response" {
		t.Fatalf("empty response error.type = %q", et)
	}
	if code, _ := spanStatus(spWithID); code == 2 || hasAttr(spWithID, "error.type") {
		t.Fatalf("response with responseId must not be marked error")
	}
}

func TestSessions_R15_AC4_ModelFailureMetadataFixedMessages(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "metadata"
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","stopReason":"error","errorMessage":"SECRET_ERR_1","timestamp":1767225601000,"durationMs":100,"usage":{"output":0}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","stopReason":"aborted","errorMessage":"SECRET_ERR_2","timestamp":1767225602000,"durationMs":100,"usage":{"output":0}}}`,
		`{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","stopReason":"stop","errorMessage":"SECRET_ERR_3","timestamp":1767225603000,"durationMs":100,"usage":{"output":0}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	body := allDecodedBodies(e.collector)
	if strings.Contains(body, "SECRET_ERR_") {
		t.Fatalf("errorMessage marker leaked in metadata capture")
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		bySpan[sp["spanId"].(string)] = sp
	}
	want := map[string]string{
		"r1": "model error",
		"r2": "aborted",
		"r3": "empty model response",
	}
	for id, wantMsg := range want {
		if _, msg := spanStatus(bySpan[indepSpanID("gen_ai.chat", "pi", "p", id)]); msg != wantMsg {
			t.Fatalf("%s msg = %q, want %q", id, msg, wantMsg)
		}
	}
}

func TestSessions_R15_AC5_ModelFailureFullErrorMessageAndRedaction(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "full"
	tok := "gh" + "p_" + "1234567890ab" + strings.Repeat("Q", 20)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","stopReason":"error","errorMessage":"marker-e: overloaded\nsecond line","timestamp":1767225601000,"durationMs":100,"usage":{"output":0}}}`,
		fmt.Sprintf(`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","stopReason":"error","errorMessage":%s,"timestamp":1767225602000,"durationMs":100,"usage":{"output":0}}}`, jsonStr(strings.Repeat("a", 240)+tok+"\nline2")),
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(allDecodedBodies(e.collector), "gh"+"p_1234567890ab") {
		t.Fatalf("token leaked in body")
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		bySpan[sp["spanId"].(string)] = sp
	}
	if _, msg := spanStatus(bySpan[indepSpanID("gen_ai.chat", "pi", "p", "r1")]); msg != "marker-e: overloaded" {
		t.Fatalf("r1 msg = %q", msg)
	}
	if _, msg := spanStatus(bySpan[indepSpanID("gen_ai.chat", "pi", "p", "r2")]); msg != strings.Repeat("a", 240)+"[REDACTED]" {
		t.Fatalf("r2 msg = %q", msg)
	}
}

func TestSessions_R15_AC6_SuccessResponseNoErrorWithContrast(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"ok1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","stopReason":"stop","timestamp":1767225601000,"durationMs":100,"usage":{"output":10}}}`,
		`{"type":"message","id":"fail1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","stopReason":"error","timestamp":1767225602000,"durationMs":100,"usage":{"output":0}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		bySpan[sp["spanId"].(string)] = sp
	}
	okSp := bySpan[indepSpanID("gen_ai.chat", "pi", "p", "ok1")]
	if code, _ := spanStatus(okSp); code == 2 || hasAttr(okSp, "error.type") {
		t.Fatalf("ok response must not carry error status or error.type")
	}
	failSp := bySpan[indepSpanID("gen_ai.chat", "pi", "p", "fail1")]
	if code, _ := spanStatus(failSp); code != 2 || !hasAttr(failSp, "error.type") {
		t.Fatalf("contrast failed response must carry status 2 and error.type")
	}
}

func TestSessions_R16_AC1_CompactionOperationName(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"compaction","id":"c1","timestamp":"2026-01-01T00:00:05Z"}`+"\n")
	e.writeClaude("c.jsonl", `{"type":"system","subtype":"compact_boundary","uuid":"u1","sessionId":"sc","timestamp":"2026-01-01T00:00:05Z"}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	comps := spansByName(e.collector.Spans(), "agent.compaction")
	if len(comps) != 2 {
		t.Fatalf("got %d compactions, want 2", len(comps))
	}
	for _, sp := range comps {
		if op, _ := attrStr(sp, "gen_ai.operation.name"); op != "compaction" {
			t.Fatalf("operation.name = %q, want compaction", op)
		}
	}
}

func TestSessions_R16_AC2_CompactionConversationID(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"session","id":"s-one","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"compaction","id":"c1","timestamp":"2026-01-01T00:00:05Z"}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", `{"type":"system","subtype":"compact_boundary","uuid":"u1","sessionId":"cl-sid","timestamp":"2026-01-01T00:00:05Z"}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	for _, sp := range spansByName(e.collector.Spans(), "agent.compaction") {
		k, _ := attrStr(sp, "agent.kind")
		cid, _ := attrStr(sp, "gen_ai.conversation.id")
		if (k == "pi" && cid != "s-one") || (k == "claude" && cid != "cl-sid") {
			t.Fatalf("%s compaction conversation.id = %q", k, cid)
		}
	}
}

func TestSessions_R16_AC3_CompactionModelIncludingHeldClaude(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p1.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m-one","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"compaction","id":"cmp-pi","timestamp":"2026-01-01T00:00:05Z"}`,
	}, "\n")+"\n")
	// Compaction on line 1 (no prior model) -> no gen_ai.request.model
	e.writePi("p2.jsonl", `{"type":"compaction","id":"cmp-none","timestamp":"2026-01-01T00:00:05Z"}`+"\n")
	// Claude compact_boundary arriving WHILE response m1 is held (no prompt after m1 before boundary!) -> c-model known from line 1 of m1!
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"c-model","usage":{"output_tokens":5},"content":[{"type":"text","text":"hi"}]}}`,
		`{"type":"system","subtype":"compact_boundary","uuid":"cmp-cl","sessionId":"sc","timestamp":"2026-01-01T00:00:05Z"}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:06Z","message":{"role":"user","content":"done"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.compaction") {
		bySpan[sp["spanId"].(string)] = sp
	}
	if m, _ := attrStr(bySpan[indepSpanID("agent.compaction", "pi", "p1", "cmp-pi")], "gen_ai.request.model"); m != "m-one" {
		t.Fatalf("pi compaction model = %q, want m-one", m)
	}
	if m, _ := attrStr(bySpan[indepSpanID("agent.compaction", "claude", "c", "cmp-cl")], "gen_ai.request.model"); m != "c-model" {
		t.Fatalf("held claude compaction model = %q, want c-model", m)
	}
	if hasAttr(bySpan[indepSpanID("agent.compaction", "pi", "p2", "cmp-none")], "gen_ai.request.model") {
		t.Fatalf("line-1 compaction must not carry gen_ai.request.model")
	}
}

func TestSessions_R16_AC4_CompactionTokensBefore(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"compaction","id":"c1","timestamp":"2026-01-01T00:00:05Z","tokensBefore":180000}`+"\n")
	e.writeClaude("c.jsonl", `{"type":"system","subtype":"compact_boundary","uuid":"u1","sessionId":"sc","timestamp":"2026-01-01T00:00:05Z","compactMetadata":{"preTokens":170000}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	for _, sp := range spansByName(e.collector.Spans(), "agent.compaction") {
		k, _ := attrStr(sp, "agent.kind")
		v, _ := attrInt(sp, "factory.compaction.tokens_before")
		if (k == "pi" && v != "180000") || (k == "claude" && v != "170000") {
			t.Fatalf("%s tokens_before = %q", k, v)
		}
	}
}

func TestSessions_R16_AC5_CompactionTokensAfter(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"compaction","id":"c1","timestamp":"2026-01-01T00:00:05Z","tokensBefore":180000}`+"\n")
	e.writeClaude("c.jsonl", `{"type":"system","subtype":"compact_boundary","uuid":"u1","sessionId":"sc","timestamp":"2026-01-01T00:00:05Z","compactMetadata":{"postTokens":9000}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	for _, sp := range spansByName(e.collector.Spans(), "agent.compaction") {
		k, _ := attrStr(sp, "agent.kind")
		if k == "claude" {
			if v, _ := attrInt(sp, "factory.compaction.tokens_after"); v != "9000" {
				t.Fatalf("claude tokens_after = %q, want 9000", v)
			}
		} else if hasAttr(sp, "factory.compaction.tokens_after") {
			t.Fatalf("pi compaction must not carry tokens_after")
		}
	}
}

func TestSessions_R16_AC6_CompactionDurationMs(t *testing.T) {
	e := newTestEnv(t)
	e.writeClaude("c.jsonl", `{"type":"system","subtype":"compact_boundary","uuid":"u1","sessionId":"sc","timestamp":"2026-01-01T00:01:00Z","compactMetadata":{"durationMs":41000}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	s, end := spanTimes(t, spansByName(e.collector.Spans(), "agent.compaction")[0])
	// 2026-01-01T00:01:00Z = 1767225660s; minus 41s = 1767225619s
	if s != 1767225619000000000 || end != 1767225660000000000 {
		t.Fatalf("compaction duration times = (%d, %d)", s, end)
	}
}

func TestSessions_R16_AC7_CompactionLineBeforeAndLine1Fallback(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p1.jsonl", strings.Join([]string{
		`{"type":"session","id":"s1","timestamp":"2026-01-01T00:00:10Z"}`,
		`{"type":"compaction","id":"c1","timestamp":"2026-01-01T00:00:25Z"}`,
	}, "\n")+"\n")
	e.writePi("p2.jsonl", `{"type":"compaction","id":"c2","timestamp":"2026-01-01T00:00:30Z"}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.compaction") {
		bySpan[sp["spanId"].(string)] = sp
	}
	s1, e1 := spanTimes(t, bySpan[indepSpanID("agent.compaction", "pi", "p1", "c1")])
	if s1 != 1767225610000000000 || e1 != 1767225625000000000 {
		t.Fatalf("p1 compaction times = (%d, %d)", s1, e1)
	}
	s2, e2 := spanTimes(t, bySpan[indepSpanID("agent.compaction", "pi", "p2", "c2")])
	if s2 != 1767225630000000000 || e2 != 1767225630000000000 {
		t.Fatalf("p2 line-1 compaction times = (%d, %d)", s2, e2)
	}
}

func TestSessions_R17_AC1_CommandKindAllAndCrossCycle(t *testing.T) {
	e := newTestEnv(t)
	cases := []struct {
		id, cmd, want string
	}{
		{"k1", "bin/factory wait --limit 300", "wait"},
		{"k2", "wait.py --timeout 300", "wait"},
		{"k3", "cd wt/r/x && ../../../bin/factory lock suite -- tests/run.sh", "lock"},
		{"k4", "with-lock.sh suite -- tests/run.sh", "lock"},
		{"k5", "for i in $(seq 1 5); do test -e f && break; sleep 10; done", "poll"},
		{"k6", "python3 run-proofs.py feat", "proofs"},
		{"k7", "bash tests/sample.test.sh R1.AC1", "test"},
		{"k8", "walden status feat", "walden"},
		{"k9", `herdr agent prompt wf-spec "go"`, "herdr"},
		{"k10", "git -C wt/r/x log -1", "git"},
		{"k11", "bin/factory status", "other"},
		{"k12", "ls -la", "other"},
		{"k13", `echo a\ #b; git log`, "git"},
		{"k14", `ls;# git log`, "other"},
		{"k15", `f=${w##*:}; git log`, "git"},
		{"k16", `env -i A=1 timeout --kill-after=5 30 git log`, "git"},
		{"k17", `python3 -B -m pytest -q`, "test"},
		{"k18", `bash -lc git`, "other"},
		{"k18b", `bash -lc "git status"`, "other"},
		{"k19", "cat <<EOF\ngit status\nEOF", "other"},
		{"k20", `for git in a b; do echo; done`, "other"},
		{"k21", "cat <<< \"hello\"\ngit status", "git"},
		{"k22", "> git echo a", "other"},
		{"k23", "X=1 command exec nohup time -p walden status", "walden"},
		{"k24", "other/run.sh", "other"},
		{"k25", "{ lint.sh; }", "other"},
	}
	var calls, lines []string
	for _, tc := range cases {
		calls = append(calls, fmt.Sprintf(`{"type":"toolCall","id":%q,"name":"bash","arguments":{"command":%s}}`, tc.id, jsonStr(tc.cmd)))
	}
	// Plus cross-cycle pending call k-cross
	calls = append(calls, `{"type":"toolCall","id":"k-cross","name":"bash","arguments":{"command":"walden verify feat"}}`)
	lines = append(lines, fmt.Sprintf(`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[%s]}}`, strings.Join(calls, ",")))
	for i, tc := range cases {
		lines = append(lines, fmt.Sprintf(`{"type":"message","id":"tr%d","timestamp":"2026-01-01T00:00:%02dZ","message":{"role":"toolResult","toolCallId":%q,"timestamp":%d,"durationMs":10,"content":"ok"}}`, i, i+2, tc.id, 1767225602000+i*1000))
	}
	p := e.writePi("p.jsonl", strings.Join(lines, "\n")+"\n")
	// Claude Bash call
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"cl-bash","name":"Bash","input":{"command":"git status"}}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"cl-bash","content":"ok"}]}}`,
	}, "\n")+"\n")

	// Pass 1 exports all except k-cross (still pending in cursors.json).
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	// Pass 2 appends k-cross result and finalizes.
	e.appendFile(p, `{"type":"message","id":"tr-cross","timestamp":"2026-01-01T00:00:40Z","message":{"role":"toolResult","toolCallId":"k-cross","timestamp":1767225640000,"durationMs":10,"content":"ok"}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}

	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	for _, tc := range cases {
		if got, _ := attrStr(byID[tc.id], "factory.cmd.kind"); got != tc.want {
			t.Fatalf("%s (%q) kind = %q, want %q", tc.id, tc.cmd, got, tc.want)
		}
	}
	if got, _ := attrStr(byID["cl-bash"], "factory.cmd.kind"); got != "git" {
		t.Fatalf("claude Bash kind = %q, want git", got)
	}
	if got, _ := attrStr(byID["k-cross"], "factory.cmd.kind"); got != "walden" {
		t.Fatalf("cross-cycle pending call kind = %q, want walden", got)
	}
}

func TestSessions_R17_AC2_CommandKindPrecedence(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[` +
			`{"type":"toolCall","id":"p1","name":"bash","arguments":{"command":"git status; sleep 5; bin/factory wait"}},` +
			`{"type":"toolCall","id":"p2","name":"bash","arguments":{"command":"git status; sleep 5; wait.py"}},` +
			`{"type":"toolCall","id":"p3","name":"bash","arguments":{"command":"while ! git fetch; do sleep 30; done"}}` +
			`]}}`,
		`{"type":"message","id":"t1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"p1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"p2","timestamp":1767225603000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t3","timestamp":"2026-01-01T00:00:04Z","message":{"role":"toolResult","toolCallId":"p3","timestamp":1767225604000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	if k, _ := attrStr(byID["p1"], "factory.cmd.kind"); k != "wait" {
		t.Fatalf("p1 = %q, want wait", k)
	}
	if k, _ := attrStr(byID["p2"], "factory.cmd.kind"); k != "wait" {
		t.Fatalf("p2 = %q, want wait", k)
	}
	if k, _ := attrStr(byID["p3"], "factory.cmd.kind"); k != "poll" {
		t.Fatalf("p3 = %q, want poll", k)
	}
}

func TestSessions_R17_AC3_UnparseableOrNonStringCommandIsOther(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[` +
			`{"type":"toolCall","id":"bad1","name":"bash","arguments":{"command":"echo \"unclosed"}},` +
			`{"type":"toolCall","id":"bad2","name":"bash","arguments":{"command":123}}` +
			`]}}`,
		`{"type":"message","id":"t1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"bad1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"bad2","timestamp":1767225603000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		if k, _ := attrStr(sp, "factory.cmd.kind"); k != "other" {
			t.Fatalf("expected other, got %q", k)
		}
	}
}

func TestSessions_R17_AC4_NonShellToolHasNoCommandKind(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"pr","name":"read","arguments":{"path":"f"}}]}}`,
		`{"type":"message","id":"t1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"pr","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"ce","name":"Edit","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"ce","content":"ok"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	calls := spansByName(e.collector.Spans(), "agent.tool_call")
	if len(calls) != 2 {
		t.Fatalf("got %d calls, want 2", len(calls))
	}
	for _, sp := range calls {
		if hasAttr(sp, "factory.cmd.kind") {
			t.Fatalf("non-shell tool must not carry factory.cmd.kind")
		}
	}
}

func TestSessions_R18_AC1_ToolCallSkillNameAndExclusions(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[` +
			`{"type":"toolCall","id":"p-read-sk","name":"read","arguments":{"path":"/x/skills/walden-testability/SKILL.md"}},` +
			`{"type":"toolCall","id":"p-cat-sk","name":"bash","arguments":{"command":"cat /x/skills/walden/SKILL.md"}},` +
			`{"type":"toolCall","id":"p-head-sk","name":"bash","arguments":{"command":"head -n 5 /x/skills/s-head/SKILL.md"}},` +
			`{"type":"toolCall","id":"p-sed-sk","name":"bash","arguments":{"command":"sed -n 1,40p /x/skills/s-sed/SKILL.md"}},` +
			`{"type":"toolCall","id":"p-less-sk","name":"bash","arguments":{"command":"less /x/skills/s-less/SKILL.md"}},` +
			`{"type":"toolCall","id":"p-more-sk","name":"bash","arguments":{"command":"more /x/skills/s-more/SKILL.md"}},` +
			`{"type":"toolCall","id":"p-nl-sk","name":"bash","arguments":{"command":"nl /x/skills/s-nl/SKILL.md"}},` +
			`{"type":"toolCall","id":"p-readme","name":"read","arguments":{"path":"/x/README.md"}},` +
			`{"type":"toolCall","id":"p-cat-root","name":"bash","arguments":{"command":"cat /x/wt/repo/feat/SKILL.md"}}` +
			`]}}`,
		`{"type":"message","id":"t1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"p-read-sk","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"p-cat-sk","timestamp":1767225603000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t2a","timestamp":"2026-01-01T00:00:04Z","message":{"role":"toolResult","toolCallId":"p-head-sk","timestamp":1767225604000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t2b","timestamp":"2026-01-01T00:00:05Z","message":{"role":"toolResult","toolCallId":"p-sed-sk","timestamp":1767225605000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t2c","timestamp":"2026-01-01T00:00:06Z","message":{"role":"toolResult","toolCallId":"p-less-sk","timestamp":1767225606000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t2d","timestamp":"2026-01-01T00:00:07Z","message":{"role":"toolResult","toolCallId":"p-more-sk","timestamp":1767225607000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t2e","timestamp":"2026-01-01T00:00:08Z","message":{"role":"toolResult","toolCallId":"p-nl-sk","timestamp":1767225608000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t3","timestamp":"2026-01-01T00:00:09Z","message":{"role":"toolResult","toolCallId":"p-readme","timestamp":1767225609000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t4","timestamp":"2026-01-01T00:00:10Z","message":{"role":"toolResult","toolCallId":"p-cat-root","timestamp":1767225610000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[` +
			`{"type":"tool_use","id":"c-sk","name":"Skill","input":{"skill":"walden"}},` +
			`{"type":"tool_use","id":"c-read-sk","name":"Read","input":{"file_path":"/x/.claude/skills/other/SKILL.md"}},` +
			`{"type":"tool_use","id":"c-read-root","name":"Read","input":{"file_path":"/x/wt/repo/feat/SKILL.md"}},` +
			`{"type":"tool_use","id":"c-sk-bad","name":"Skill","input":{"skill":"x/y z"}}` +
			`]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[` +
			`{"type":"tool_result","tool_use_id":"c-sk","content":"ok"},` +
			`{"type":"tool_result","tool_use_id":"c-read-sk","content":"ok"},` +
			`{"type":"tool_result","tool_use_id":"c-read-root","content":"ok"},` +
			`{"type":"tool_result","tool_use_id":"c-sk-bad","content":"ok"}` +
			`]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	wantPresent := map[string]string{
		"c-sk":      "walden",
		"p-read-sk": "walden-testability",
		"c-read-sk": "other",
		"p-cat-sk":  "walden",
		"p-head-sk": "s-head",
		"p-sed-sk":  "s-sed",
		"p-less-sk": "s-less",
		"p-more-sk": "s-more",
		"p-nl-sk":   "s-nl",
	}
	for id, want := range wantPresent {
		if got, _ := attrStr(byID[id], "factory.skill.name"); got != want {
			t.Fatalf("%s factory.skill.name = %q, want %q", id, got, want)
		}
	}
	for _, id := range []string{"p-readme", "p-cat-root", "c-read-root", "c-sk-bad"} {
		if hasAttr(byID[id], "factory.skill.name") {
			t.Fatalf("%s must not carry factory.skill.name", id)
		}
	}
}

func TestSessions_R18_AC2_TurnSkillsLoadedDeduplicated(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"<skill name=\"walden\">body</skill>"}}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{"path":"/x/skills/walden-testability/SKILL.md"}},{"type":"toolCall","id":"c2","name":"read","arguments":{"path":"/x/skills/walden/SKILL.md"}}]}}`,
		`{"type":"message","id":"t1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"c2","timestamp":1767225603000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"u2","timestamp":"2026-01-01T00:00:04Z","message":{"role":"user","content":"plain prompt"}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:05Z","message":{"role":"assistant","model":"m1","timestamp":1767225605000,"durationMs":100,"usage":{"output":5}}}`,
		// Finding 1.3: <skill name="..."> NOT at index 0 must NOT load a skill (kills removing ^ anchor).
		`{"type":"message","id":"u3","timestamp":"2026-01-01T00:00:06Z","message":{"role":"user","content":"prefix <skill name=\"walden\">body</skill>"}}`,
		`{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:07Z","message":{"role":"assistant","model":"m1","timestamp":1767225607000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.turn") {
		bySpan[sp["spanId"].(string)] = sp
	}
	t1 := bySpan[indepSpanID("agent.turn", "pi", "p", "r1")]
	t2 := bySpan[indepSpanID("agent.turn", "pi", "p", "r2")]
	t3 := bySpan[indepSpanID("agent.turn", "pi", "p", "r3")]
	if got, _ := attrStr(t1, "factory.skills.loaded"); got != "walden,walden-testability" {
		t.Fatalf("t1 factory.skills.loaded = %q, want walden,walden-testability", got)
	}
	if hasAttr(t2, "factory.skills.loaded") {
		t.Fatalf("t2 without skills must not carry factory.skills.loaded")
	}
	if hasAttr(t3, "factory.skills.loaded") {
		t.Fatalf("t3 with non-leading <skill> tag must not carry factory.skills.loaded")
	}
}

func TestSessions_R18_AC3_SessionSkillsLoadedAcrossTurns(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p1.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{"path":"/x/skills/walden/SKILL.md"}}]}}`,
		`{"type":"message","id":"t1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","timestamp":1767225603000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c2","name":"read","arguments":{"path":"/x/skills/walden-testability/SKILL.md"}},{"type":"toolCall","id":"c3","name":"read","arguments":{"path":"/x/skills/walden/SKILL.md"}}]}}`,
		`{"type":"message","id":"t2","timestamp":"2026-01-01T00:00:04Z","message":{"role":"toolResult","toolCallId":"c2","timestamp":1767225604000,"durationMs":10,"content":"ok"}}`,
		`{"type":"message","id":"t3","timestamp":"2026-01-01T00:00:05Z","message":{"role":"toolResult","toolCallId":"c3","timestamp":1767225605000,"durationMs":10,"content":"ok"}}`,
	}, "\n")+"\n")
	e.writePi("p2.jsonl", `{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.session") {
		bySpan[sp["spanId"].(string)] = sp
	}
	s1 := bySpan[indepSessionSpanID("pi", "p1", "", 0)]
	s2 := bySpan[indepSessionSpanID("pi", "p2", "", 0)]
	if got, _ := attrStr(s1, "factory.skills.loaded"); got != "walden,walden-testability" {
		t.Fatalf("s1 factory.skills.loaded = %q, want walden,walden-testability", got)
	}
	if hasAttr(s2, "factory.skills.loaded") {
		t.Fatalf("s2 without skills must not carry factory.skills.loaded")
	}
}
