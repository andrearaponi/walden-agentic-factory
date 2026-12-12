package sessions

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessions_R1_AC1_PiFolderDiscovery(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("s1.jsonl", strings.Join([]string{
		`{"type":"session","id":"s-one","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","provider":"p1","timestamp":1767225601000,"durationMs":500,"usage":{"input":1,"output":2,"cacheRead":0,"cacheWrite":0}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","provider":"p1","timestamp":1767225603000,"durationMs":500,"usage":{"input":1,"output":3,"cacheRead":0,"cacheWrite":0}}}`,
	}, "\n")+"\n")

	if err := e.export(false); err != nil {
		t.Fatalf("export: %v", err)
	}
	chats := spansByName(e.collector.Spans(), "gen_ai.chat")
	if len(chats) != 2 {
		t.Fatalf("got %d gen_ai.chat spans, want 2", len(chats))
	}
}

func TestSessions_R1_AC2_ClaudeFolderAndConfigDir(t *testing.T) {
	// Run 1: default ~/.claude/projects/
	e1 := newTestEnv(t)
	clContent := strings.Join([]string{
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"c-model","usage":{"input_tokens":1,"output_tokens":5},"content":[{"type":"text","text":"a"}]}}`,
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":"next"}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:03Z","message":{"id":"m2","model":"c-model","usage":{"input_tokens":1,"output_tokens":6},"content":[{"type":"text","text":"b"}]}}`,
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:04Z","message":{"role":"user","content":"done"}}`,
	}, "\n") + "\n"
	e1.writeClaude("c1.jsonl", clContent)
	if err := e1.export(false); err != nil {
		t.Fatalf("run 1 export: %v", err)
	}
	if got := len(spansByName(e1.collector.Spans(), "gen_ai.chat")); got != 2 {
		t.Fatalf("run 1 got %d gen_ai.chat, want 2", got)
	}

	// Run 2: custom CLAUDE_CONFIG_DIR + >200-char factory path
	e2 := newTestEnv(t)
	longFactory := filepath.Join(e2.root, strings.Repeat("d", 100), strings.Repeat("e", 110))
	if err := os.MkdirAll(longFactory, 0o755); err != nil {
		t.Fatal(err)
	}
	e2.factory = longFactory
	e2.realFactory, _ = filepath.EvalSymlinks(longFactory)
	customCfg := filepath.Join(e2.root, "custom-claude")
	e2.env["CLAUDE_CONFIG_DIR"] = customCfg
	encoded := encodeClaudeFolder(longFactory)
	if len(encoded) <= 200 {
		t.Fatalf("expected encoded len > 200, got %d", len(encoded))
	}
	hashedDir := filepath.Join(customCfg, "projects", encoded[:200]+"-hash99")
	if err := os.MkdirAll(hashedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hashedDir, "c2.jsonl"), []byte(clContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e2.export(false); err != nil {
		t.Fatalf("run 2 export: %v", err)
	}
	if got := len(spansByName(e2.collector.Spans(), "gen_ai.chat")); got != 2 {
		t.Fatalf("run 2 (>200-char + CLAUDE_CONFIG_DIR) got %d gen_ai.chat, want 2", got)
	}
}

func TestSessions_R1_AC3_SymlinkFactoryBothFolders(t *testing.T) {
	e := newTestEnv(t)
	linkPath := filepath.Join(e.root, "l[1]")
	if err := os.Symlink(e.factory, linkPath); err != nil {
		t.Fatal(err)
	}
	e.factory = linkPath

	line1 := `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"resp-link","timestamp":1767225601000,"durationMs":100,"usage":{"input":1,"output":2}}}` + "\n"
	line2 := `{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","responseId":"resp-real","timestamp":1767225602000,"durationMs":100,"usage":{"input":1,"output":2}}}` + "\n"
	if err := os.WriteFile(filepath.Join(e.piDirFor(linkPath), "a.jsonl"), []byte(line1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.piDirFor(e.realFactory), "b.jsonl"), []byte(line2), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatalf("export: %v", err)
	}
	seen := map[string]bool{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		if id, ok := attrStr(sp, "gen_ai.response.id"); ok {
			seen[id] = true
		}
	}
	if !seen["resp-link"] || !seen["resp-real"] || len(seen) != 2 {
		t.Fatalf("expected resp-link and resp-real, got %+v", seen)
	}
}

func TestSessions_R1_AC4_ScopeToFactoryAndExcludeSubagentsAndSidechain(t *testing.T) {
	e := newTestEnv(t)
	// Factory Claude file: one non-sidechain response + one isSidechain:true line.
	e.writeClaude("main.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"assistant","isSidechain":true,"sessionId":"cs1","timestamp":"2026-01-01T00:00:01Z","message":{"id":"side-1","model":"c-model","usage":{"output_tokens":5},"content":[{"type":"text","text":"s"}]}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:02Z","message":{"id":"keep-1","model":"c-model","usage":{"output_tokens":5},"content":[{"type":"text","text":"k"}]}}`,
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:03Z","message":{"role":"user","content":"done"}}`,
	}, "\n")+"\n")

	// Subagents folder inside factory Claude folder.
	subDir := filepath.Join(e.claudeDirFor(e.factory), "main", "subagents")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "sub.jsonl"), []byte(
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:02Z","message":{"id":"sub-1","model":"c-model","usage":{"output_tokens":5},"content":[{"type":"text","text":"sub"}]}}`+"\n"+
			`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:03Z","message":{"role":"user","content":"end"}}`+"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	// Another factory's pi & Claude files.
	otherPath := filepath.Join(e.root, "other-factory")
	if err := os.WriteFile(filepath.Join(e.piDirFor(otherPath), "other.jsonl"), []byte(
		`{"type":"message","id":"o1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"other-pi","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.claudeDirFor(otherPath), "other.jsonl"), []byte(
		`{"type":"assistant","sessionId":"oc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"other-cl","model":"c-model","usage":{"output_tokens":5},"content":[{"type":"text","text":"o"}]}}`+"\n"+
			`{"type":"user","sessionId":"oc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":"end"}}`+"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := e.export(false); err != nil {
		t.Fatalf("export: %v", err)
	}
	chats := spansByName(e.collector.Spans(), "gen_ai.chat")
	if len(chats) != 1 {
		t.Fatalf("expected exactly 1 gen_ai.chat (keep-1), got %d: %+v", len(chats), chats)
	}
	if id, _ := attrStr(chats[0], "gen_ai.response.id"); id != "keep-1" {
		t.Fatalf("got response.id=%q, want keep-1", id)
	}
}

func TestSessions_R1_AC5_NoSessionFoldersStillExportsSpool(t *testing.T) {
	e := newTestEnv(t)
	e.writeSpool(`{"v":1,"kind":"span","name":"lock.run","start":1767225600,"end":1767225601,"attrs":{"lock.resource":"r"}}`)
	if err := e.export(false); err != nil {
		t.Fatalf("export: %v", err)
	}
	spans := e.collector.Spans()
	if len(spans) != 1 || spans[0]["name"] != "lock.run" {
		t.Fatalf("expected only lock.run spool span, got %+v", spans)
	}
}

func TestSessions_R1_AC6_UnreadableFileAndDirSkipped(t *testing.T) {
	e := newTestEnv(t)
	piDir := e.piDirFor(e.factory)
	// Directory named bad.jsonl fails Read for every UID including root.
	if err := os.MkdirAll(filepath.Join(piDir, "bad.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Readable file beside it.
	e.writePi("good.jsonl", `{"type":"message","id":"g1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"good-1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")

	if os.Geteuid() != 0 {
		unreadableFile := filepath.Join(piDir, "noperm.jsonl")
		if err := os.WriteFile(unreadableFile, []byte("{}\n"), 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(unreadableFile, 0o644) })
		clDir := e.claudeDirFor(e.factory)
		if err := os.Chmod(clDir, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(clDir, 0o755) })
	}

	if err := e.export(false); err != nil {
		t.Fatalf("export should succeed despite unreadable entries: %v", err)
	}
	chats := spansByName(e.collector.Spans(), "gen_ai.chat")
	if len(chats) != 1 {
		t.Fatalf("expected 1 gen_ai.chat from good.jsonl, got %d", len(chats))
	}
	lastRaw, err := os.ReadFile(filepath.Join(e.factory, "state", "telemetry", "last.json"))
	if err != nil {
		t.Fatalf("read last.json: %v", err)
	}
	if !strings.Contains(string(lastRaw), `"ok":true`) {
		t.Fatalf("last.json should record ok:true, got %s", string(lastRaw))
	}
}

func TestSessions_R1_AC7_DisabledNoOpWithEnabledContrast(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("s1.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")

	// Disabled: unset endpoint.
	delete(e.env, "OTEL_EXPORTER_OTLP_ENDPOINT")
	if err := e.export(false); err != nil {
		t.Fatalf("disabled export: %v", err)
	}
	if got := len(e.collector.Requests()); got != 0 {
		t.Fatalf("disabled export sent %d requests, want 0", got)
	}
	if _, err := os.Stat(filepath.Join(e.factory, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("disabled export must not create state/telemetry/")
	}

	// Enabled contrast with the same files.
	e.env["OTEL_EXPORTER_OTLP_ENDPOINT"] = e.collector.URL
	if err := e.export(false); err != nil {
		t.Fatalf("enabled export: %v", err)
	}
	if got := len(spansByName(e.collector.Spans(), "gen_ai.chat")); got != 1 {
		t.Fatalf("enabled contrast got %d gen_ai.chat, want 1", got)
	}
}

func TestSessions_R1_AC8_SessionFilesUnchanged(t *testing.T) {
	e := newTestEnv(t)
	orig := `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}` + "\n"
	p := e.writePi("s1.jsonl", orig)
	fixedTime := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(p, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}
	beforeInfo, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	beforeBytes, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}

	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}

	afterInfo, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	afterBytes, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeBytes, afterBytes) {
		t.Fatalf("session file bytes changed")
	}
	if !beforeInfo.ModTime().Equal(afterInfo.ModTime()) {
		t.Fatalf("session file mtime changed: %v -> %v", beforeInfo.ModTime(), afterInfo.ModTime())
	}
}

func TestSessions_R2_AC1_OneChatPerResponse(t *testing.T) {
	e := newTestEnv(t)
	// pi: 3 responses
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"p1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":1}}}`,
		`{"type":"message","id":"p2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","timestamp":1767225602000,"durationMs":100,"usage":{"output":1}}}`,
		`{"type":"message","id":"p3","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","timestamp":1767225603000,"durationMs":100,"usage":{"output":1}}}`,
	}, "\n")+"\n")
	// Claude: 3-part response + prompt; 2 parts interleaved with tool_result; 2 lines without message.id
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"start"}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":10},"content":[{"type":"thinking","thinking":"t"}]}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:02Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":20},"content":[{"type":"text","text":"hi"}]}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:03Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":30},"content":[{"type":"text","text":"bye"}]}}`,
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:04Z","message":{"role":"user","content":"next"}}`,
		// Parts around tool_result for m2
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:05Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":10},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:06Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":"ok"}]}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:07Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":15},"content":[{"type":"tool_use","id":"tu2","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:08Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu2","content":"ok2"}]}}`,
		// 2 lines without message.id -> 2 separate gen_ai.chat spans
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:09Z","message":{"model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"a"}]}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:10Z","message":{"model":"cm","usage":{"output_tokens":6},"content":[{"type":"text","text":"b"}]}}`,
		// Finding 1.1: <synthetic> response must be skipped completely.
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:11Z","message":{"id":"syn-1","model":"<synthetic>","usage":{"output_tokens":99},"content":[{"type":"text","text":"err"}]}}`,
	}, "\n")+"\n")

	if err := e.export(true); err != nil {
		t.Fatalf("export: %v", err)
	}
	spans := e.collector.Spans()
	chats := spansByName(spans, "gen_ai.chat")
	// 3 pi + 1 (m1) + 1 (m2) + 2 (no-id) = 7
	if len(chats) != 7 {
		t.Fatalf("got %d gen_ai.chat, want 7", len(chats))
	}
	// Verify both tool calls tu1 and tu2 share m2's turn span as parentSpanId.
	wantM2Turn := indepSpanID("agent.turn", "claude", "c", "m2")
	toolCalls := spansByName(spans, "agent.tool_call")
	if len(toolCalls) != 2 {
		t.Fatalf("got %d tool calls, want 2", len(toolCalls))
	}
	for _, tc := range toolCalls {
		if tc["parentSpanId"] != wantM2Turn {
			t.Fatalf("tool call parent=%v, want %s", tc["parentSpanId"], wantM2Turn)
		}
	}
}

func TestSessions_R2_AC2_ChatCoreAttributes(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"session","id":"s-one","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"model_change","modelId":"m-one","provider":"p-one","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"cs-one","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"assistant","sessionId":"cs-one","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"c-model","usage":{"output_tokens":5},"content":[{"type":"text","text":"x"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	chats := spansByName(e.collector.Spans(), "gen_ai.chat")
	if len(chats) != 2 {
		t.Fatalf("got %d chats, want 2", len(chats))
	}
	byKind := map[string]map[string]any{}
	for _, sp := range chats {
		k, _ := attrStr(sp, "agent.kind")
		byKind[k] = sp
	}
	pi := byKind["pi"]
	for k, want := range map[string]string{
		"gen_ai.operation.name":  "chat",
		"gen_ai.provider.name":   "p-one",
		"gen_ai.request.model":   "m-one",
		"gen_ai.conversation.id": "s-one",
	} {
		if got, _ := attrStr(pi, k); got != want {
			t.Fatalf("pi %s = %q, want %q", k, got, want)
		}
	}
	cl := byKind["claude"]
	for k, want := range map[string]string{
		"gen_ai.operation.name":  "chat",
		"gen_ai.provider.name":   "anthropic",
		"gen_ai.request.model":   "c-model",
		"gen_ai.conversation.id": "cs-one",
	} {
		if got, _ := attrStr(cl, k); got != want {
			t.Fatalf("claude %s = %q, want %q", k, got, want)
		}
	}
}

func TestSessions_R2_AC3_ResponseModelRecorded(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m-one","responseModel":"m-two","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	e.writeClaude("c.jsonl", `{"type":"assistant","sessionId":"cs","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"c-model","usage":{"output_tokens":5},"content":[]}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		k, _ := attrStr(sp, "agent.kind")
		if k == "pi" {
			if got, _ := attrStr(sp, "gen_ai.response.model"); got != "m-two" {
				t.Fatalf("pi response.model = %q, want m-two", got)
			}
			if hasAttr(sp, "factory.model.inferred") {
				t.Fatalf("pi with explicit responseModel must not set factory.model.inferred")
			}
		} else {
			if got, _ := attrStr(sp, "gen_ai.response.model"); got != "c-model" {
				t.Fatalf("claude response.model = %q, want c-model", got)
			}
		}
	}
}

func TestSessions_R2_AC4_TokenSums(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"input":4,"output":196,"cacheRead":1305,"cacheWrite":5824}}}`+"\n")
	e.writeClaude("c.jsonl", `{"type":"assistant","sessionId":"cs","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"input_tokens":4,"output_tokens":196,"cache_read_input_tokens":1305,"cache_creation_input_tokens":5824},"content":[]}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	chats := spansByName(e.collector.Spans(), "gen_ai.chat")
	if len(chats) != 2 {
		t.Fatalf("got %d chats, want 2", len(chats))
	}
	for _, sp := range chats {
		for k, want := range map[string]string{
			"gen_ai.usage.output_tokens":               "196",
			"gen_ai.usage.cache_read.input_tokens":     "1305",
			"gen_ai.usage.cache_creation.input_tokens": "5824",
			"gen_ai.usage.input_tokens":                "7133",
		} {
			if got, ok := attrInt(sp, k); !ok || got != want {
				t.Fatalf("%s = (%q, %v), want %q", k, got, ok, want)
			}
		}
	}
}

func TestSessions_R2_AC5_ClaudeMultiPartCountedOnceAndLatePart(t *testing.T) {
	e := newTestEnv(t)
	p := e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"cs","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"assistant","sessionId":"cs","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":50},"content":[{"type":"text","text":"1"}]}}`,
		`{"type":"assistant","sessionId":"cs","timestamp":"2026-01-01T00:00:02Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":50},"content":[{"type":"text","text":"2"}]}}`,
		`{"type":"assistant","sessionId":"cs","timestamp":"2026-01-01T00:00:03Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":50},"content":[{"type":"text","text":"3"}]}}`,
	}, "\n")+"\n")
	// Set mtime 65s in the past so idle release triggers.
	old := e.now.Add(-65 * time.Second) // clock-bound
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	chats1 := spansByName(e.collector.Spans(), "gen_ai.chat")
	if len(chats1) != 1 {
		t.Fatalf("pass 1 got %d chats, want 1", len(chats1))
	}
	if out, _ := attrInt(chats1[0], "gen_ai.usage.output_tokens"); out != "50" {
		t.Fatalf("output_tokens = %q, want 50", out)
	}

	// Append late part with same message.id carrying tool_use + tool_result: no second gen_ai.chat, late tool call attaches to m1's turn!
	// Then append a user prompt (closing m1's turn) followed by another late m1 part (Finding 1.2): must be ignored!
	e.appendFile(p, strings.Join([]string{
		`{"type":"assistant","sessionId":"cs","timestamp":"2026-01-01T00:01:10Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":50},"content":[{"type":"tool_use","id":"late-call","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"cs","timestamp":"2026-01-01T00:01:11Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"late-call","content":"ok"}]}}`,
		`{"type":"user","sessionId":"cs","timestamp":"2026-01-01T00:01:12Z","message":{"role":"user","content":"close turn"}}`,
		`{"type":"assistant","sessionId":"cs","timestamp":"2026-01-01T00:01:13Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":50},"content":[{"type":"tool_use","id":"after-close-call","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"cs","timestamp":"2026-01-01T00:01:14Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"after-close-call","content":"ok"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	allSpans := e.collector.Spans()
	if got := len(spansByName(allSpans, "gen_ai.chat")); got != 1 {
		t.Fatalf("total gen_ai.chat = %d, want 1", got)
	}
	calls := spansByName(allSpans, "agent.tool_call")
	wantTurn := indepSpanID("agent.turn", "claude", "c", "m1")
	if len(calls) != 1 || calls[0]["parentSpanId"] != wantTurn {
		t.Fatalf("late tool_call = %+v, want 1 call under %s (after-close-call ignored)", calls, wantTurn)
	}
	if cid, _ := attrStr(calls[0], "gen_ai.tool.call.id"); cid != "late-call" {
		t.Fatalf("expected only late-call, got %q", cid)
	}
}

func TestSessions_R2_AC6_EstimatedCost(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"dec","timestamp":1767225601000,"durationMs":100,"usage":{"output":5,"cost":{"total":0.033317}}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","responseId":"int","timestamp":1767225602000,"durationMs":100,"usage":{"output":5,"cost":{"total":2}}}}`,
		`{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:03Z","message":{"role":"assistant","model":"m1","responseId":"scalar","timestamp":1767225603000,"durationMs":100,"usage":{"output":5,"cost":0.5}}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", `{"type":"assistant","sessionId":"cs","timestamp":"2026-01-01T00:00:01Z","message":{"id":"cl","model":"cm","usage":{"output_tokens":5},"content":[]}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		id, _ := attrStr(sp, "gen_ai.response.id")
		byID[id] = sp
	}
	if v, ok := attrDouble(byID["dec"], "factory.cost.estimated_usd"); !ok || v != 0.033317 {
		t.Fatalf("dec cost = (%v, %v), want 0.033317", v, ok)
	}
	if v, ok := attrDouble(byID["int"], "factory.cost.estimated_usd"); !ok || v != 2.0 {
		t.Fatalf("int cost must be doubleValue 2, got (%v, %v)", v, ok)
	}
	if v, ok := attrDouble(byID["scalar"], "factory.cost.estimated_usd"); !ok || v != 0.5 {
		t.Fatalf("scalar cost = (%v, %v), want 0.5", v, ok)
	}
	if hasAttr(byID["cl"], "factory.cost.estimated_usd") {
		t.Fatalf("claude span must not carry factory.cost.estimated_usd")
	}
}

func TestSessions_R2_AC7_AgentKind(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"session","id":"sp","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":50,"content":"ok"}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":"ok"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	counts := map[string]map[string]int{"pi": {}, "claude": {}}
	for _, sp := range e.collector.Spans() {
		name, _ := sp["name"].(string)
		if name == "factory.round" || name == "factory.item" {
			continue
		}
		k, ok := attrStr(sp, "agent.kind")
		if !ok {
			t.Fatalf("span %s missing agent.kind", name)
		}
		counts[k][name]++
	}
	for _, kind := range []string{"pi", "claude"} {
		for _, spanName := range []string{"agent.session", "agent.turn", "gen_ai.chat", "agent.tool_call"} {
			if counts[kind][spanName] != 1 {
				t.Fatalf("%s %s count = %d, want 1", kind, spanName, counts[kind][spanName])
			}
		}
	}
}

func TestSessions_R2_AC8_AgentNameAndUnnamed(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("named.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-spec","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":50,"content":"ok"}}`,
	}, "\n")+"\n")
	e.writePi("unnamed.jsonl", `{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"unnamed-r","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`+"\n")
	e.writeClaude("cl.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sc","agentName":"wf-impl","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"assistant","sessionId":"sc","agentName":"wf-impl","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","agentName":"wf-impl","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":"ok"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	specCount, implCount, unnamedChecked := 0, 0, false
	for _, sp := range e.collector.Spans() {
		name, _ := sp["name"].(string)
		if name == "factory.round" || name == "factory.item" {
			continue
		}
		if rid, _ := attrStr(sp, "gen_ai.response.id"); rid == "unnamed-r" {
			unnamedChecked = true
			if hasAttr(sp, "agent.name") || hasAttr(sp, "gen_ai.agent.name") {
				t.Fatalf("unnamed pi span must not carry agent.name or gen_ai.agent.name")
			}
			continue
		}
		an, ok1 := attrStr(sp, "agent.name")
		gan, ok2 := attrStr(sp, "gen_ai.agent.name")
		if ok1 || ok2 {
			if an != gan {
				t.Fatalf("agent.name=%q != gen_ai.agent.name=%q", an, gan)
			}
			if an == "wf-spec" {
				specCount++
			}
			if an == "wf-impl" {
				implCount++
			}
		}
	}
	if specCount != 4 || implCount != 4 || !unnamedChecked {
		t.Fatalf("specCount=%d implCount=%d unnamedChecked=%v", specCount, implCount, unnamedChecked)
	}
}

func TestSessions_R2_AC9_AgentRoleIncludingOffRow(t *testing.T) {
	e := newTestEnv(t)
	e.writeTeam("wf-spec\tspec\tpi\n#off wf-off\treviewer\tpi\n")
	e.writePi("s1.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-spec","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writePi("s2.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-off","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writePi("s3.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-ghost","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, sp := range e.collector.Spans() {
		name, _ := sp["name"].(string)
		if name != "agent.session" && name != "agent.turn" && name != "gen_ai.chat" {
			continue
		}
		agent, _ := attrStr(sp, "agent.name")
		role, hasRole := attrStr(sp, "agent.role")
		switch agent {
		case "wf-spec":
			if !hasRole || role != "spec" {
				t.Fatalf("wf-spec %s role = (%q,%v), want spec", name, role, hasRole)
			}
			counts["spec"]++
		case "wf-off":
			if !hasRole || role != "reviewer" {
				t.Fatalf("wf-off %s role = (%q,%v), want reviewer", name, role, hasRole)
			}
			counts["off"]++
		case "wf-ghost":
			if hasRole {
				t.Fatalf("wf-ghost must not carry agent.role, got %q", role)
			}
			counts["ghost"]++
		}
	}
	if counts["spec"] != 3 || counts["off"] != 3 || counts["ghost"] != 3 {
		t.Fatalf("role span counts = %+v, want 3 each", counts)
	}
}

func TestSessions_R2_AC10_AgentPane(t *testing.T) {
	e := newTestEnv(t)
	e.writePanes("wf-spec\tp-7\t12345\n")
	e.writePi("s1.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-spec","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writePi("s2.jsonl", strings.Join([]string{
		`{"type":"session_info","name":"wf-other","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	seenSpec, seenOther := 0, 0
	for _, sp := range e.collector.Spans() {
		name, _ := sp["name"].(string)
		if name != "agent.session" && name != "agent.turn" && name != "gen_ai.chat" {
			continue
		}
		agent, _ := attrStr(sp, "agent.name")
		pane, hasPane := attrStr(sp, "agent.pane")
		if agent == "wf-spec" {
			if !hasPane || pane != "p-7" {
				t.Fatalf("wf-spec %s pane = (%q,%v), want p-7", name, pane, hasPane)
			}
			seenSpec++
		} else if agent == "wf-other" {
			if hasPane {
				t.Fatalf("wf-other must not carry agent.pane, got %q", pane)
			}
			seenOther++
		}
	}
	if seenSpec != 3 || seenOther != 3 {
		t.Fatalf("seenSpec=%d seenOther=%d, want 3 each", seenSpec, seenOther)
	}
}

func TestSessions_R2_AC11_PiChatTimesAndDuration(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"with-dur","timestamp":1767225601000,"durationMs":6758,"usage":{"output":5}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:10Z","message":{"role":"assistant","model":"m1","responseId":"no-dur","timestamp":1767225610000,"usage":{"output":5}}}`,
		`{"type":"message","id":"r3","timestamp":"2026-01-01T00:00:20Z","message":{"role":"assistant","model":"m1","responseId":"neg-dur","timestamp":1767225620000,"durationMs":-5,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		id, _ := attrStr(sp, "gen_ai.response.id")
		byID[id] = sp
	}
	s1, e1 := spanTimes(t, byID["with-dur"])
	if s1 != 1767225601000000000 || e1 != 1767225607758000000 {
		t.Fatalf("with-dur times = (%d, %d), want (1767225601000000000, 1767225607758000000)", s1, e1)
	}
	s2, e2 := spanTimes(t, byID["no-dur"])
	if s2 != 1767225610000000000 || e2 != 1767225610000000000 {
		t.Fatalf("no-dur times = (%d, %d)", s2, e2)
	}
	s3, e3 := spanTimes(t, byID["neg-dur"])
	if s3 != 1767225620000000000 || e3 != 1767225620000000000 {
		t.Fatalf("neg-dur times = (%d, %d)", s3, e3)
	}
}

func TestSessions_R2_AC12_ClaudeChatTimesAndDownwardClamp(t *testing.T) {
	e := newTestEnv(t)
	// File 1: prompt at T0 (+00:00), parts to T1 (Z, 9 digits), plus reversed-timestamp response (prompt T=20 > answer T=15) verifying start clamps DOWN to end (finding 0.9!).
	e.writeClaude("c1.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:01+00:00","message":{"role":"user","content":"go"}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:02.500Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"a"}]}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:05.123456789Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"b"}]}}`,
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:20Z","message":{"role":"user","content":"rev"}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:15Z","message":{"id":"m-rev","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"c"}]}}`,
	}, "\n")+"\n")
	// File 2: response on line 1 at T2.
	e.writeClaude("c2.jsonl", `{"type":"assistant","sessionId":"cs2","timestamp":"2026-01-01T00:00:10Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"first"}]}}`+"\n")

	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		id, _ := attrStr(sp, "gen_ai.response.id")
		byID[id] = sp
	}
	s1, e1 := spanTimes(t, byID["m1"])
	if s1 != 1767225601000000000 || e1 != 1767225605123456789 {
		t.Fatalf("m1 times = (%d, %d)", s1, e1)
	}
	s2, e2 := spanTimes(t, byID["m2"])
	if s2 != 1767225610000000000 || e2 != 1767225610000000000 {
		t.Fatalf("m2 line-1 times = (%d, %d)", s2, e2)
	}
	// Downward clamp check (finding 0.9): start (T=20) > end (T=15) MUST clamp start down to end (T=15), NOT raise end to T=20!
	sr, er := spanTimes(t, byID["m-rev"])
	if sr != 1767225615000000000 || er != 1767225615000000000 {
		t.Fatalf("reversed times must clamp start down to end (1767225615000000000), got (%d, %d)", sr, er)
	}
}

func TestSessions_R2_AC13_ClaudeHoldAndIdleRelease(t *testing.T) {
	e := newTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "full"
	// File 1: held across part 1, part 2 + system line, then released by prompt.
	p1 := e.writeClaude("c1.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":10},"content":[{"type":"text","text":"part1"}]}}`,
	}, "\n")+"\n")
	if err := os.Chtimes(p1, e.now, e.now); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := len(spansByName(e.collector.Spans(), "gen_ai.chat")); got != 0 {
		t.Fatalf("pass 1 should hold response, got %d chats", got)
	}

	e.appendFile(p1, strings.Join([]string{
		`{"type":"assistant","sessionId":"cs1","timestamp":"2026-01-01T00:00:02Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":25},"content":[{"type":"text","text":"part2"}]}}`,
		`{"type":"system","sessionId":"cs1","timestamp":"2026-01-01T00:00:03Z","subtype":"info"}`,
	}, "\n")+"\n")
	if err := os.Chtimes(p1, e.now, e.now); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := len(spansByName(e.collector.Spans(), "gen_ai.chat")); got != 0 {
		t.Fatalf("pass 2 after part2+system should still hold, got %d chats", got)
	}

	e.appendFile(p1, `{"type":"user","sessionId":"cs1","timestamp":"2026-01-01T00:00:04Z","message":{"role":"user","content":"next"}}`+"\n")
	if err := os.Chtimes(p1, e.now, e.now); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	chats := spansByName(e.collector.Spans(), "gen_ai.chat")
	if len(chats) != 1 {
		t.Fatalf("pass 3 after prompt got %d chats, want 1", len(chats))
	}
	comp, _ := attrStr(chats[0], "factory.completion")
	if comp != "part1\npart2" {
		t.Fatalf("completion = %q, want both parts", comp)
	}

	// File 2: released by advancing injected clock Options.Now +61s past mtime (no sleep!).
	e.collector.Reset()
	p2 := e.writeClaude("c2.jsonl", `{"type":"assistant","sessionId":"cs2","timestamp":"2026-01-01T00:00:10Z","message":{"id":"m2","model":"cm","usage":{"output_tokens":7},"content":[{"type":"text","text":"idle"}]}}`+"\n")
	mtime := e.now
	if err := os.Chtimes(p2, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := len(spansByName(e.collector.Spans(), "gen_ai.chat")); got != 0 {
		t.Fatalf("file 2 should hold at 0s, got %d", got)
	}
	e.now = mtime.Add(61 * time.Second) // clock-bound
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := len(spansByName(e.collector.Spans(), "gen_ai.chat")); got != 1 {
		t.Fatalf("file 2 should release at +61s, got %d", got)
	}
}

func TestSessions_R2_AC14_CompactionSpan(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"session","id":"sp","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"compaction","id":"cmp1","timestamp":"2026-01-01T00:00:05Z","tokensBefore":180000,"usage":{"input":10,"output":20,"cacheRead":30,"cacheWrite":40,"cost":{"total":0.0125}}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"go"}}`,
		`{"type":"system","subtype":"compact_boundary","uuid":"u1","sessionId":"sc","timestamp":"2026-01-01T00:00:05Z","compactMetadata":{"preTokens":100000}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	comps := spansByName(e.collector.Spans(), "agent.compaction")
	if len(comps) != 2 {
		t.Fatalf("got %d agent.compaction spans, want 2", len(comps))
	}
	for _, sp := range comps {
		k, _ := attrStr(sp, "agent.kind")
		if k == "pi" {
			if inp, _ := attrInt(sp, "gen_ai.usage.input_tokens"); inp != "80" {
				t.Fatalf("pi compaction input_tokens = %q, want 80", inp)
			}
			if out, _ := attrInt(sp, "gen_ai.usage.output_tokens"); out != "20" {
				t.Fatalf("pi compaction output_tokens = %q, want 20", out)
			}
			// Finding 1.4: pi compaction carries factory.cost.estimated_usd when usage.cost is present.
			if c, ok := attrDouble(sp, "factory.cost.estimated_usd"); !ok || c != 0.0125 {
				t.Fatalf("pi compaction cost = (%v,%v), want 0.0125", c, ok)
			}
		} else {
			if hasAttr(sp, "gen_ai.usage.input_tokens") || hasAttr(sp, "gen_ai.usage.output_tokens") {
				t.Fatalf("claude compaction must not carry token usage attrs")
			}
		}
	}
}

func TestSessions_R2_AC15_ResponseID(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","responseId":"r-one","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","model":"m1","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", `{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"msg-one","model":"cm","usage":{"output_tokens":5},"content":[]}}`+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		bySpan[sp["spanId"].(string)] = sp
	}
	sp1 := bySpan[indepSpanID("gen_ai.chat", "pi", "p", "r1")]
	sp2 := bySpan[indepSpanID("gen_ai.chat", "pi", "p", "r2")]
	sp3 := bySpan[indepSpanID("gen_ai.chat", "claude", "c", "msg-one")]
	if id, _ := attrStr(sp1, "gen_ai.response.id"); id != "r-one" {
		t.Fatalf("r1 response.id = %q, want r-one", id)
	}
	if hasAttr(sp2, "gen_ai.response.id") {
		t.Fatalf("r2 without responseId must not carry gen_ai.response.id")
	}
	if id, _ := attrStr(sp3, "gen_ai.response.id"); id != "msg-one" {
		t.Fatalf("claude response.id = %q, want msg-one", id)
	}
}

func TestSessions_R2_AC16_InferredResponseModel(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m-one","timestamp":1767225601000,"durationMs":100,"usage":{"output":5}}}`,
		`{"type":"message","id":"r2","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","timestamp":1767225602000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	bySpan := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "gen_ai.chat") {
		bySpan[sp["spanId"].(string)] = sp
	}
	sp1 := bySpan[indepSpanID("gen_ai.chat", "pi", "p", "r1")]
	sp2 := bySpan[indepSpanID("gen_ai.chat", "pi", "p", "r2")]
	if rm, _ := attrStr(sp1, "gen_ai.response.model"); rm != "m-one" {
		t.Fatalf("r1 response.model = %q, want m-one", rm)
	}
	if inf, ok := attrBool(sp1, "factory.model.inferred"); !ok || !inf {
		t.Fatalf("r1 factory.model.inferred = (%v,%v), want true", inf, ok)
	}
	if hasAttr(sp2, "gen_ai.response.model") || hasAttr(sp2, "factory.model.inferred") {
		t.Fatalf("r2 with no model must carry neither response.model nor model.inferred")
	}
}

func TestSessions_R3_AC1_ToolCallSpansBothCLIs(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"pc1","name":"read","arguments":{}},{"type":"toolCall","id":"pc2","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"pc1","timestamp":1767225602000,"durationMs":50,"content":"ok1"}}`,
		`{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"pc2","timestamp":1767225603000,"durationMs":50,"content":"ok2"}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"cc1","name":"Read","input":{}},{"type":"tool_use","id":"cc2","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"cc1","content":"ok1"},{"type":"tool_result","tool_use_id":"cc2","content":"ok2"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	piCount, clCount := 0, 0
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		if k, _ := attrStr(sp, "agent.kind"); k == "pi" {
			piCount++
		} else if k == "claude" {
			clCount++
		}
	}
	if piCount != 2 || clCount != 2 {
		t.Fatalf("tool_call counts pi=%d claude=%d, want 2 each", piCount, clCount)
	}
}

func TestSessions_R3_AC2_ToolCallParentIsTurn(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"pc1","name":"bash","arguments":{"command":"ls"}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"pc1","timestamp":1767225602000,"durationMs":50,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	turns := spansByName(e.collector.Spans(), "agent.turn")
	calls := spansByName(e.collector.Spans(), "agent.tool_call")
	if len(turns) != 1 || len(calls) != 1 {
		t.Fatalf("turns=%d calls=%d", len(turns), len(calls))
	}
	wantTurn := indepSpanID("agent.turn", "pi", "p", "r1")
	if turns[0]["spanId"] != wantTurn {
		t.Fatalf("turn spanId=%v, want %s", turns[0]["spanId"], wantTurn)
	}
	if calls[0]["parentSpanId"] != wantTurn || calls[0]["traceId"] != turns[0]["traceId"] {
		t.Fatalf("call parent/trace mismatch: call=%+v turn=%+v", calls[0], turns[0])
	}
}

func TestSessions_R3_AC3_ToolCallAttributes(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"toolu_x","name":"bash","arguments":{"command":"ls"}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"toolu_x","timestamp":1767225602000,"durationMs":50,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	calls := spansByName(e.collector.Spans(), "agent.tool_call")
	if len(calls) != 1 {
		t.Fatalf("got %d tool calls, want 1", len(calls))
	}
	for k, want := range map[string]string{
		"gen_ai.operation.name": "execute_tool",
		"gen_ai.tool.name":      "bash",
		"gen_ai.tool.call.id":   "toolu_x",
	} {
		if got, _ := attrStr(calls[0], k); got != want {
			t.Fatalf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestSessions_R3_AC4_PiToolCallTimes(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}},{"type":"toolCall","id":"c2","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":615,"content":"ok"}}`,
		`{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"c2","timestamp":1767225603000,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	s1, e1 := spanTimes(t, byID["c1"])
	if s1 != 1767225601385000000 || e1 != 1767225602000000000 {
		t.Fatalf("c1 times = (%d, %d), want (1767225601385000000, 1767225602000000000)", s1, e1)
	}
	s2, e2 := spanTimes(t, byID["c2"])
	if s2 != 1767225603000000000 || e2 != 1767225603000000000 {
		t.Fatalf("c2 (no durationMs) times = (%d, %d)", s2, e2)
	}
}

func TestSessions_R3_AC5_ClaudeToolCallTimesAndClamp(t *testing.T) {
	e := newTestEnv(t)
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"c1","name":"Read","input":{}},{"type":"tool_use","id":"c-rev","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:05Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":"ok"}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c-rev","content":"ok"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	s1, e1 := spanTimes(t, byID["c1"])
	if s1 != 1767225602000000000 || e1 != 1767225605000000000 {
		t.Fatalf("c1 times = (%d, %d)", s1, e1)
	}
	// Downward clamp: start (T=2) > end (T=1) clamps start down to T=1.
	sr, er := spanTimes(t, byID["c-rev"])
	if sr != 1767225601000000000 || er != 1767225601000000000 {
		t.Fatalf("c-rev times = (%d, %d), want both 1767225601000000000", sr, er)
	}
}

func TestSessions_R3_AC6_ToolCallErrorStatus(t *testing.T) {
	e := newTestEnv(t)
	e.writePi("p.jsonl", strings.Join([]string{
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"p-err","name":"read","arguments":{}},{"type":"toolCall","id":"p-ok","name":"read","arguments":{}}]}}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"p-err","timestamp":1767225602000,"durationMs":50,"isError":true,"content":"fail"}}`,
		`{"type":"message","id":"tr2","timestamp":"2026-01-01T00:00:03Z","message":{"role":"toolResult","toolCallId":"p-ok","timestamp":1767225603000,"durationMs":50,"isError":false,"content":"ok"}}`,
	}, "\n")+"\n")
	e.writeClaude("c.jsonl", strings.Join([]string{
		`{"type":"assistant","sessionId":"sc","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m1","model":"cm","usage":{"output_tokens":5},"content":[{"type":"tool_use","id":"c-err","name":"Read","input":{}},{"type":"tool_use","id":"c-ok","name":"Read","input":{}}]}}`,
		`{"type":"user","sessionId":"sc","timestamp":"2026-01-01T00:00:02Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c-err","is_error":true,"content":"fail"},{"type":"tool_result","tool_use_id":"c-ok","is_error":false,"content":"ok"}]}}`,
	}, "\n")+"\n")
	if err := e.export(true); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, sp := range spansByName(e.collector.Spans(), "agent.tool_call") {
		id, _ := attrStr(sp, "gen_ai.tool.call.id")
		byID[id] = sp
	}
	for _, errID := range []string{"p-err", "c-err"} {
		if code, _ := spanStatus(byID[errID]); code != 2 {
			t.Fatalf("%s status.code = %d, want 2", errID, code)
		}
	}
	for _, okID := range []string{"p-ok", "c-ok"} {
		if code, _ := spanStatus(byID[okID]); code == 2 {
			t.Fatalf("%s must not have status.code 2", okID)
		}
	}
}

func TestSessions_R3_AC7_ToolCallWaitsForResult(t *testing.T) {
	e := newTestEnv(t)
	p := e.writePi("p.jsonl", `{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":100,"usage":{"output":5},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}}]}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "gen_ai.chat")) != 1 || len(spansByName(e.collector.Spans(), "agent.tool_call")) != 0 {
		t.Fatalf("pass 1 should send 1 chat and 0 tool_call")
	}

	e.collector.Reset()
	e.appendFile(p, `{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":1767225602000,"durationMs":50,"content":"ok"}}`+"\n")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(spansByName(e.collector.Spans(), "agent.tool_call")) != 1 || len(spansByName(e.collector.Spans(), "gen_ai.chat")) != 0 {
		t.Fatalf("pass 2 should send 1 tool_call and 0 chat, got %+v", e.collector.Spans())
	}

	// Third export sends nothing more.
	e.collector.Reset()
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(e.collector.Spans()) != 0 {
		t.Fatalf("pass 3 should send 0 spans, got %d", len(e.collector.Spans()))
	}
}
