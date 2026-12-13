package tools

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func encodePiFolder(p string) string {
	return "--" + strings.ReplaceAll(strings.Trim(p, "/"), "/", "-") + "--"
}

func encodeClaudeFolder(p string) string {
	var b strings.Builder
	for _, r := range p {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func envLookup(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestTools_R1_AC1_DiscoveryScopeAndClaudeConfigDir(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	factoryDir := filepath.Join(root, "factory-alpha")
	otherDir := filepath.Join(root, "factory-other")
	customClaudeCfg := filepath.Join(root, "custom-claude")
	for _, d := range []string{home, factoryDir, otherDir, customClaudeCfg} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Main pi session for factoryDir.
	piFactoryFile := filepath.Join(home, ".pi", "agent", "sessions", encodePiFolder(factoryDir), "pi-main.jsonl")
	writeFixture(t, piFactoryFile, strings.Join([]string{
		`{"type":"session_info","name":"pi-impl"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"p1","name":"bash","arguments":{"command":"git status"}}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:02.000Z","message":{"role":"toolResult","toolCallId":"p1","durationMs":1500,"isError":false,"content":[{"type":"text","text":"ok"}]}}`,
	}, "\n")+"\n")

	// Pi session for another factory (must be ignored).
	piOtherFile := filepath.Join(home, ".pi", "agent", "sessions", encodePiFolder(otherDir), "pi-other.jsonl")
	writeFixture(t, piOtherFile, strings.Join([]string{
		`{"type":"session_info","name":"other-agent"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"po1","name":"bash","arguments":{"command":"ls"}}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:01.000Z","message":{"role":"toolResult","toolCallId":"po1","durationMs":500,"isError":false,"content":"ok"}}`,
	}, "\n")+"\n")

	// Default Claude Code session for factoryDir with an isSidechain: true line carrying a different agentName.
	claudeFactoryDir := filepath.Join(home, ".claude", "projects", encodeClaudeFolder(factoryDir))
	writeFixture(t, filepath.Join(claudeFactoryDir, "c-main.jsonl"), strings.Join([]string{
		`{"type":"assistant","agentName":"claude-main","timestamp":"2026-12-13T10:01:00.000Z","message":{"id":"cm1","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"cu1","name":"Bash","input":{"command":"go test ./..."}}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:01:04.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"cu1","is_error":false,"content":"PASS"}]}}`,
		`{"type":"assistant","isSidechain":true,"agentName":"sub-agent-evil","timestamp":"2026-12-13T10:02:00.000Z","message":{"id":"cm-side","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"cu-side","name":"Bash","input":{"command":"ls"}}]}}`,
		`{"type":"user","isSidechain":true,"timestamp":"2026-12-13T10:02:01.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"cu-side","is_error":false,"content":"ok"}]}}`,
	}, "\n")+"\n")

	// Claude Code subagents/ file (must be ignored).
	writeFixture(t, filepath.Join(claudeFactoryDir, "subagents", "sub1.jsonl"), strings.Join([]string{
		`{"type":"assistant","agentName":"sub-nested","timestamp":"2026-12-13T10:03:00.000Z","message":{"id":"subm1","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"subu1","name":"Bash","input":{"command":"ls"}}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:03:01.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"subu1","is_error":false,"content":"ok"}]}}`,
	}, "\n")+"\n")

	// Claude Code session in custom CLAUDE_CONFIG_DIR/projects/.
	customClaudeDir := filepath.Join(customClaudeCfg, "projects", encodeClaudeFolder(factoryDir))
	writeFixture(t, filepath.Join(customClaudeDir, "c-custom.jsonl"), strings.Join([]string{
		`{"type":"assistant","agentName":"claude-custom","timestamp":"2026-12-13T11:00:00.000Z","message":{"id":"cc1","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"ccu1","name":"Read","input":{"file_path":"a.go"}}]}}`,
		`{"type":"user","timestamp":"2026-12-13T11:00:02.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"ccu1","is_error":false,"content":"ok"}]}}`,
	}, "\n")+"\n")

	// Run 1: CLAUDE_CONFIG_DIR unset -> reads ~/.pi/agent/sessions and ~/.claude/projects.
	sums, _, err := Read(Options{
		TargetDir: factoryDir,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("Run 1 Read: %v", err)
	}
	if len(sums) != 2 {
		t.Fatalf("Run 1 got %d sessions, want 2: %+v", len(sums), sums)
	}
	byKind := map[string]SessionSummary{}
	for _, s := range sums {
		byKind[s.Kind] = s
	}
	if piSum := byKind["pi"]; piSum.Agent != "pi-impl" || piSum.Responses != 1 || len(piSum.Calls) != 1 || piSum.Calls[0].CmdKind != "git" {
		t.Fatalf("Run 1 unexpected pi summary: %+v", piSum)
	}
	if clSum := byKind["claude"]; clSum.Agent != "claude-main" || clSum.Responses != 1 || len(clSum.Calls) != 1 || clSum.Calls[0].CmdKind != "test" {
		t.Fatalf("Run 1 unexpected claude summary (sidechain/subagent leaked?): %+v", clSum)
	}

	// Run 2: CLAUDE_CONFIG_DIR set -> reads customClaudeCfg/projects instead of ~/.claude/projects.
	sums2, _, err := Read(Options{
		TargetDir: factoryDir,
		LookupEnv: envLookup(map[string]string{"HOME": home, "CLAUDE_CONFIG_DIR": customClaudeCfg}),
	})
	if err != nil {
		t.Fatalf("Run 2 Read: %v", err)
	}
	if len(sums2) != 2 {
		t.Fatalf("Run 2 got %d sessions, want 2: %+v", len(sums2), sums2)
	}
	byKind2 := map[string]SessionSummary{}
	for _, s := range sums2 {
		byKind2[s.Kind] = s
	}
	if clSum := byKind2["claude"]; clSum.Agent != "claude-custom" || clSum.Responses != 1 || len(clSum.Calls) != 1 || clSum.Calls[0].Tool != "Read" {
		t.Fatalf("Run 2 unexpected claude summary: %+v", clSum)
	}

	// Run 3: CLAUDE_CONFIG_DIR="" -> falls back to ~/.claude/projects.
	sums3, _, err := Read(Options{
		TargetDir: factoryDir,
		LookupEnv: envLookup(map[string]string{"HOME": home, "CLAUDE_CONFIG_DIR": ""}),
	})
	if err != nil {
		t.Fatalf("Run 3 Read: %v", err)
	}
	byKind3 := map[string]SessionSummary{}
	for _, s := range sums3 {
		byKind3[s.Kind] = s
	}
	if clSum := byKind3["claude"]; clSum.Agent != "claude-main" {
		t.Fatalf("Run 3 empty CLAUDE_CONFIG_DIR should fall back to ~/.claude/projects, got agent=%q", clSum.Agent)
	}
}

func TestTools_R1_AC2_SymlinkTargetAndDedup(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	realTarget := filepath.Join(root, "real-factory")
	linkTarget := filepath.Join(root, "link-factory")
	if err := os.MkdirAll(realTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realTarget, linkTarget); err != nil {
		t.Fatal(err)
	}

	resolvedReal, err := filepath.EvalSymlinks(realTarget)
	if err != nil {
		t.Fatal(err)
	}
	absLink, err := filepath.Abs(linkTarget)
	if err != nil {
		t.Fatal(err)
	}

	piBase := filepath.Join(home, ".pi", "agent", "sessions")
	linkFolder := filepath.Join(piBase, encodePiFolder(absLink))
	realFolder := filepath.Join(piBase, encodePiFolder(resolvedReal))

	// 1. Distinct session exclusively under link folder.
	writeFixture(t, filepath.Join(linkFolder, "from-link.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"agent-link"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"l1","name":"read"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:01.000Z","message":{"role":"toolResult","toolCallId":"l1","durationMs":1000,"isError":false,"content":"ok"}}`,
	}, "\n")+"\n")

	// 2. Distinct session exclusively under real folder (NOT symlinked into linkFolder):
	// fails if resolved real-path folder discovery is omitted.
	writeFixture(t, filepath.Join(realFolder, "only-real.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"agent-only-real"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:30.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"o1","name":"read"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:31.000Z","message":{"role":"toolResult","toolCallId":"o1","durationMs":1000,"isError":false,"content":"ok"}}`,
	}, "\n")+"\n")

	// 3. Shared session under real folder symlinked into link folder -> must be counted only once.
	sharedFile := filepath.Join(realFolder, "shared.jsonl")
	writeFixture(t, sharedFile, strings.Join([]string{
		`{"type":"session_info","name":"agent-shared"}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"r1","name":"read"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:01.000Z","message":{"role":"toolResult","toolCallId":"r1","durationMs":1000,"isError":false,"content":"ok"}}`,
	}, "\n")+"\n")
	if err := os.Symlink(sharedFile, filepath.Join(linkFolder, "dup-shared.jsonl")); err != nil {
		t.Fatal(err)
	}

	sums, _, err := Read(Options{
		TargetDir: linkTarget,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("Read symlink target: %v", err)
	}
	if len(sums) != 3 {
		t.Fatalf("got %d sessions, want 3 (link + only-real + deduped shared): %+v", len(sums), sums)
	}
	totalCalls := 0
	agentCounts := map[string]int{}
	for _, s := range sums {
		totalCalls += len(s.Calls)
		agentCounts[s.Agent]++
	}
	if totalCalls != 3 {
		t.Fatalf("total calls = %d, want 3", totalCalls)
	}
	for _, wantAgent := range []string{"agent-link", "agent-only-real", "agent-shared"} {
		if agentCounts[wantAgent] != 1 {
			t.Fatalf("agent %q count = %d, want 1 (all counts: %v)", wantAgent, agentCounts[wantAgent], agentCounts)
		}
	}

	// Subtest: evalSymlinksPrefix walks ancestors when trailing leaf does not exist under a symlinked parent.
	t.Run("NonExistentLeafUnderSymlinkParent", func(t *testing.T) {
		nonExistent := filepath.Join(linkTarget, "nested", "future-leaf")
		gotAbs, gotReal, err := ResolvePaths(nonExistent, nil)
		if err != nil {
			t.Fatalf("ResolvePaths(%q): %v", nonExistent, err)
		}
		wantAbs := filepath.Join(absLink, "nested", "future-leaf")
		wantReal := filepath.Join(resolvedReal, "nested", "future-leaf")
		if gotAbs != wantAbs || gotReal != wantReal {
			t.Fatalf("ResolvePaths(%q) = (%q, %q), want (%q, %q)", nonExistent, gotAbs, gotReal, wantAbs, wantReal)
		}
		if gotAbs == gotReal {
			t.Fatalf("expected distinct absPath and realPath for symlinked parent, both=%q", gotAbs)
		}

		// Verify Read discovers a session encoded under the resolved real path for the non-existent leaf.
		leafRealFolder := filepath.Join(piBase, encodePiFolder(wantReal))
		writeFixture(t, filepath.Join(leafRealFolder, "leaf-real.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"agent-leaf-real"}`,
			`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"lf1","name":"read"}]}}`,
			`{"type":"message","timestamp":"2026-12-13T10:02:01.000Z","message":{"role":"toolResult","toolCallId":"lf1","durationMs":1000,"isError":false,"content":"ok"}}`,
		}, "\n")+"\n")
		leafSums, _, err := Read(Options{
			TargetDir: nonExistent,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("Read non-existent leaf under symlink parent: %v", err)
		}
		if len(leafSums) != 1 || leafSums[0].Agent != "agent-leaf-real" {
			t.Fatalf("unexpected summaries for non-existent leaf: %+v", leafSums)
		}
	})
}

func TestTools_R1_AC3_LongClaudePrefixWithGlobChars(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	longSeg := "proj-[alpha]-" + strings.Repeat("segment1234567890-", 12) + "end"
	targetDir := filepath.Join(root, longSeg)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	absTarget, _, err := ResolvePaths(targetDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded := encodeClaudeFolder(absTarget)
	if len(encoded) <= 200 {
		t.Fatalf("test setup error: encoded len %d <= 200", len(encoded))
	}
	prefix := encoded[:200]

	projects := filepath.Join(home, ".claude", "projects")
	// Matching folder with extra suffix beyond 200 chars.
	writeFixture(t, filepath.Join(projects, prefix+"-extra-suffix", "long.jsonl"), strings.Join([]string{
		`{"type":"assistant","agentName":"long-agent","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"m1","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u1","name":"Bash","input":{"command":"git diff"}}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:00:03.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"u1","is_error":false,"content":"ok"}]}}`,
	}, "\n")+"\n")
	// Non-matching sibling folder (must be ignored).
	writeFixture(t, filepath.Join(projects, "other-project", "skip.jsonl"), strings.Join([]string{
		`{"type":"assistant","agentName":"skip-agent","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"m2","model":"claude-sonnet-4","content":[]}}`,
	}, "\n")+"\n")

	sums, _, err := Read(Options{
		TargetDir: targetDir,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("Read long Claude prefix: %v", err)
	}
	if len(sums) != 1 || sums[0].Agent != "long-agent" || len(sums[0].Calls) != 1 || sums[0].Calls[0].CmdKind != "git" {
		t.Fatalf("unexpected summaries for long prefix: %+v", sums)
	}
}

func TestTools_R1_AC6_UnreadableAndCorruptTolerance(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	targetDir := filepath.Join(root, "factory-resilient")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	absTarget, _, err := ResolvePaths(targetDir, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Regular file at the pi folder path causes ENOTDIR on os.ReadDir for every UID (including root).
	piFolderPath := filepath.Join(home, ".pi", "agent", "sessions", encodePiFolder(absTarget))
	writeFixture(t, piFolderPath, "not a directory")

	// Valid Claude folder containing bad.jsonl directory, unreadable 0o000 file (when non-root),
	// and a valid file with corrupt JSON, a JSON array line, a >70 KB result line, and EOF without newline.
	claudeFolder := filepath.Join(home, ".claude", "projects", encodeClaudeFolder(absTarget))
	if err := os.MkdirAll(filepath.Join(claudeFolder, "bad.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 {
		unreadable := filepath.Join(claudeFolder, "unreadable.jsonl")
		writeFixture(t, unreadable, `{"type":"assistant","message":{"id":"u","model":"claude","content":[]}}`+"\n")
		if err := os.Chmod(unreadable, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(unreadable, 0o644) })

		// Also verify a 0o000 folder is skipped cleanly when non-root.
		unreadableDir := filepath.Join(root, "unreadable-claude-projects")
		unreadableSub := filepath.Join(unreadableDir, encodeClaudeFolder(absTarget))
		if err := os.MkdirAll(unreadableSub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(unreadableSub, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(unreadableSub, 0o755) })

		// Pair the 0o000 Claude folder with a valid pi session so Read succeeds.
		piValidBase := filepath.Join(root, "pi-valid-base")
		writeFixture(t, filepath.Join(piValidBase, encodePiFolder(absTarget), "ok.jsonl"),
			`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[]}}`+"\n")
		sumsUnreadableDir, _, err := Read(Options{
			TargetDir:         targetDir,
			PiSessionsDir:     piValidBase,
			ClaudeProjectsDir: unreadableDir,
			LookupEnv:         envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("Read with 0o000 claude folder failed: %v", err)
		}
		if len(sumsUnreadableDir) != 1 || sumsUnreadableDir[0].Responses != 1 {
			t.Fatalf("unexpected summaries with 0o000 claude folder: %+v", sumsUnreadableDir)
		}
	}

	bigPayload := strings.Repeat("x", 72*1024)
	validContent := strings.Join([]string{
		`{corrupt json line`,
		`[1, 2, 3]`,
		`"just a string"`,
		`{"type":"assistant","agentName":"resilient-agent","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"m1","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"git status"}}]}}`,
		fmt.Sprintf(`{"type":"user","timestamp":"2026-12-13T10:00:05.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":false,"content":"%s"}]}}`, bigPayload),
		// Final line has no trailing newline.
		`{"type":"assistant","timestamp":"2026-12-13T10:00:06.000Z","message":{"id":"m2","model":"claude-sonnet-4","content":[]}}`,
	}, "\n")
	writeFixture(t, filepath.Join(claudeFolder, "good.jsonl"), validContent)

	sums, _, err := Read(Options{
		TargetDir: targetDir,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("Read with corrupt/unreadable entries failed: %v", err)
	}
	if len(sums) != 1 {
		t.Fatalf("got %d summaries, want 1: %+v", len(sums), sums)
	}
	s := sums[0]
	if s.Agent != "resilient-agent" || s.Responses != 2 || len(s.Calls) != 1 || s.Calls[0].Duration != 5*time.Second { // clock-bound
		t.Fatalf("unexpected resilient summary: %+v", s)
	}
}

func TestTools_R2_AC1_PiToolCallsAndDurationFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pi-session.jsonl")

	// Base timestamps:
	// 2026-12-13T10:00:00.000Z = 1797156000000 ms
	// 2026-12-13T10:00:10.000Z = 1797156010000 ms
	// 2026-12-13T10:00:20.000Z = 1797156020000 ms
	// 2026-12-13T10:00:30.000Z = 1797156030000 ms
	// 2026-12-13T10:00:40.000Z = 1797156040000 ms
	// 2026-12-13T10:00:45.000Z = 1797156045000 ms
	t0 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	t10 := time.Date(2026, 12, 13, 10, 0, 10, 0, time.UTC)
	t20 := time.Date(2026, 12, 13, 10, 0, 20, 0, time.UTC)
	t30 := time.Date(2026, 12, 13, 10, 0, 30, 0, time.UTC)
	t40 := time.Date(2026, 12, 13, 10, 0, 40, 0, time.UTC)
	t45 := time.Date(2026, 12, 13, 10, 0, 45, 0, time.UTC)

	// 2 assistant responses, 4 completed toolCalls (durationMs > 0, durationMs == 0 verbatim,
	// negative durationMs clamped to 0, absent durationMs falling back to max(0, end - callTime)),
	// plus 1 toolCall with empty id (ignored).
	// Also test message.timestamp precedence over outer ISO timestamp on response 1 and result 1,
	// and outer ISO fallback on response 2 and result 4.
	lines := []string{
		`{"type":"session_info","name":"pi-worker"}`,
		// Response 1: outer timestamp is 09:00:00Z, message.timestamp is t0 (ms) -> message.timestamp wins.
		fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T09:00:00.000Z","message":{"role":"assistant","timestamp":%d,"content":[{"type":"toolCall","id":"c1","name":"bash","arguments":{"command":"git status"}},{"type":"toolCall","id":"c2","name":"read"},{"type":"toolCall","id":"","name":"bash","arguments":{"command":"echo ignored"}}]}}`, t0.UnixMilli()),
		// c1 result: durationMs = 2500, message.timestamp = t10 (outer is 09:05:00Z) -> dur = 2.5s, interval [t10-2.5s, t10].
		fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T09:05:00.000Z","message":{"role":"toolResult","toolCallId":"c1","timestamp":%d,"durationMs":2500,"isError":false,"content":"ok"}}`, t10.UnixMilli()),
		// c2 result: durationMs = 0 (kept verbatim, must NOT fall back to t20-t0=20s) -> dur = 0, interval [t20, t20].
		fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:00:20.000Z","message":{"role":"toolResult","toolCallId":"c2","durationMs":0,"isError":false,"content":"ok"}}`),
		// Response 2: no message.timestamp, outer ISO is t30 -> outer ISO fallback.
		`{"type":"message","timestamp":"2026-12-13T10:00:30.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"c3","name":"read"},{"type":"toolCall","id":"c4","name":"bash","arguments":{"command":"go test ./..."}}]}}`,
		// c3 result: negative durationMs = -500 -> clamped to 0, must NOT fall back to end - callTime.
		`{"type":"message","timestamp":"2026-12-13T10:00:40.000Z","message":{"role":"toolResult","toolCallId":"c3","durationMs":-500,"isError":false,"content":"ok"}}`,
		// c4 result: absent durationMs -> falls back to max(0, t45 - t30) = 15s, interval [t30, t45].
		`{"type":"message","timestamp":"2026-12-13T10:00:45.000Z","message":{"role":"toolResult","toolCallId":"c4","isError":false,"content":"ok"}}`,
	}
	writeFixture(t, path, strings.Join(lines, "\n")+"\n")

	sum, ok, err := ReadSessionFile("pi", path, nil)
	if err != nil || !ok {
		t.Fatalf("ReadSessionFile: ok=%v err=%v", ok, err)
	}
	if sum.Responses != 2 {
		t.Fatalf("Responses = %d, want 2", sum.Responses)
	}
	if len(sum.Calls) != 4 {
		t.Fatalf("len(Calls) = %d, want 4: %+v", len(sum.Calls), sum.Calls)
	}
	if sum.Unresolved != 0 {
		t.Fatalf("Unresolved = %d, want 0", sum.Unresolved)
	}

	// Verify each of the 4 calls against hand-worked expectations.
	wantDurs := []time.Duration{
		2500 * time.Millisecond,
		0,
		0,
		15 * time.Second, // clock-bound
	}
	wantStarts := []uint64{
		uint64(t10.Add(-2500 * time.Millisecond).UnixNano()),
		uint64(t20.UnixNano()),
		uint64(t40.UnixNano()),
		uint64(t30.UnixNano()),
	}
	wantEnds := []uint64{
		uint64(t10.UnixNano()),
		uint64(t20.UnixNano()),
		uint64(t40.UnixNano()),
		uint64(t45.UnixNano()),
	}
	for i := 0; i < 4; i++ {
		c := sum.Calls[i]
		if c.Duration != wantDurs[i] {
			t.Errorf("call[%d] Duration = %v, want %v", i, c.Duration, wantDurs[i])
		}
		if !c.HasInterval {
			t.Errorf("call[%d] HasInterval = false, want true", i)
		}
		if c.Interval.StartNano != wantStarts[i] || c.Interval.EndNano != wantEnds[i] {
			t.Errorf("call[%d] Interval = [%d, %d], want [%d, %d]", i, c.Interval.StartNano, c.Interval.EndNano, wantStarts[i], wantEnds[i])
		}
	}

	// Subtest: missing-timestamp HasInterval rules (end == nil && callTime != nil vs both nil).
	t.Run("MissingTimestamps", func(t *testing.T) {
		p2 := filepath.Join(dir, "pi-missing-ts.jsonl")
		writeFixture(t, p2, strings.Join([]string{
			// Call with callTime present, toolResult has no timestamp, durationMs=3000 -> HasInterval=true [t0, t0+3s].
			`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"m1","name":"read"}]}}`,
			`{"type":"message","message":{"role":"toolResult","toolCallId":"m1","durationMs":3000,"isError":false,"content":"ok"}}`,
			// Call with neither callTime nor endTime, durationMs=4000 -> HasInterval=false, Duration=4s.
			`{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall","id":"m2","name":"read"}]}}`,
			`{"type":"message","message":{"role":"toolResult","toolCallId":"m2","durationMs":4000,"isError":false,"content":"ok"}}`,
		}, "\n")+"\n")

		s2, ok2, err2 := ReadSessionFile("pi", p2, nil)
		if err2 != nil || !ok2 {
			t.Fatalf("ReadSessionFile missing ts: ok=%v err=%v", ok2, err2)
		}
		if len(s2.Calls) != 2 {
			t.Fatalf("len(Calls) = %d, want 2", len(s2.Calls))
		}
		c0 := s2.Calls[0]
		if !c0.HasInterval || c0.Duration != 3*time.Second || c0.Interval.StartNano != uint64(t0.UnixNano()) || c0.Interval.EndNano != uint64(t0.Add(3*time.Second).UnixNano()) { // clock-bound
			t.Fatalf("call[0] mismatch: %+v", c0)
		}
		c1 := s2.Calls[1]
		if c1.HasInterval || c1.Duration != 4*time.Second { // clock-bound
			t.Fatalf("call[1] mismatch (want HasInterval=false, Duration=4s): %+v", c1)
		}
	})

	// Subtest: pi message.timestamp given as ISO string (winning over outer ISO) and
	// absent durationMs with clock-skew end < callTime clamped to 0.
	t.Run("ISOMessageTimestampAndClockSkewFallback", func(t *testing.T) {
		p3 := filepath.Join(dir, "pi-iso-skew.jsonl")
		t15 := time.Date(2026, 12, 13, 10, 0, 15, 0, time.UTC)
		t05 := time.Date(2026, 12, 13, 10, 0, 5, 0, time.UTC)
		writeFixture(t, p3, strings.Join([]string{
			// Outer timestamp is 09:00:00Z, message.timestamp ISO is t10 (10:00:10Z) -> message.timestamp ISO wins.
			`{"type":"message","timestamp":"2026-12-13T09:00:00.000Z","message":{"role":"assistant","timestamp":"2026-12-13T10:00:10.000Z","content":[{"type":"toolCall","id":"iso1","name":"read"},{"type":"toolCall","id":"skew1","name":"read"}]}}`,
			// iso1: outer is 09:05:00Z, message.timestamp ISO is t15 (10:00:15Z), absent durationMs -> fallback 5s [t10, t15].
			`{"type":"message","timestamp":"2026-12-13T09:05:00.000Z","message":{"role":"toolResult","toolCallId":"iso1","timestamp":"2026-12-13T10:00:15.000Z","isError":false,"content":"ok"}}`,
			// skew1: message.timestamp ISO is t05 (10:00:05Z < t10), absent durationMs -> clamped to 0 [t05, t05].
			`{"type":"message","timestamp":"2026-12-13T10:00:50.000Z","message":{"role":"toolResult","toolCallId":"skew1","timestamp":"2026-12-13T10:00:05.000Z","isError":false,"content":"ok"}}`,
		}, "\n")+"\n")

		s3, ok3, err3 := ReadSessionFile("pi", p3, nil)
		if err3 != nil || !ok3 {
			t.Fatalf("ReadSessionFile iso/skew: ok=%v err=%v", ok3, err3)
		}
		if len(s3.Calls) != 2 {
			t.Fatalf("len(Calls) = %d, want 2: %+v", len(s3.Calls), s3.Calls)
		}
		isoCall := s3.Calls[0]
		if isoCall.Duration != 5*time.Second || !isoCall.HasInterval || isoCall.Interval.StartNano != uint64(t10.UnixNano()) || isoCall.Interval.EndNano != uint64(t15.UnixNano()) { // clock-bound
			t.Fatalf("iso1 mismatch: %+v (want dur=5s, [%d, %d])", isoCall, t10.UnixNano(), t15.UnixNano())
		}
		skewCall := s3.Calls[1]
		if skewCall.Duration != 0 || !skewCall.HasInterval || skewCall.Interval.StartNano != uint64(t05.UnixNano()) || skewCall.Interval.EndNano != uint64(t05.UnixNano()) {
			t.Fatalf("skew1 mismatch: %+v (want dur=0, [%d, %d])", skewCall, t05.UnixNano(), t05.UnixNano())
		}
	})
}

func TestTools_R2_AC2_ClaudeMultilineDedupAndSidechain(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "claude-multiline.jsonl")

	t0 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 12, 13, 10, 0, 1, 0, time.UTC)
	t2 := time.Date(2026, 12, 13, 10, 0, 2, 0, time.UTC)
	t5 := time.Date(2026, 12, 13, 10, 0, 5, 0, time.UTC)
	t8 := time.Date(2026, 12, 13, 10, 0, 8, 0, time.UTC)

	lines := []string{
		// 1 multiline assistant response sharing message.id="msg_1" across 3 lines with 3 distinct tool_use + 1 duplicate tool_use id "tu1".
		`{"type":"assistant","agentName":"wf10-tester","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"msg_1","model":"claude-opus-4","content":[{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"git status"}}]}}`,
		`{"type":"assistant","timestamp":"2026-12-13T10:00:01.000Z","message":{"id":"msg_1","model":"claude-opus-4","content":[{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"git status"}},{"type":"tool_use","id":"tu2","name":"Bash","input":{"command":"go test ./..."}}]}}`,
		`{"type":"assistant","timestamp":"2026-12-13T10:00:02.000Z","message":{"id":"msg_1","model":"claude-opus-4","content":[{"type":"tool_use","id":"tu3","name":"Read","input":{"file_path":"a.go"}}]}}`,
		// 3 matching tool_results; tu3 has clock skew (09:59:59 < 10:00:02) clamped to 0.
		`{"type":"user","timestamp":"2026-12-13T10:00:05.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"tu1","is_error":false,"content":"ok"}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:00:08.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"tu2","is_error":false,"content":"PASS"}]}}`,
		`{"type":"user","timestamp":"2026-12-13T09:59:59.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"tu3","is_error":false,"content":"data"}]}}`,
		// 2 assistant lines with missing / null message.id -> count individually (+2 responses -> total 3).
		`{"type":"assistant","timestamp":"2026-12-13T10:00:10.000Z","message":{"model":"claude-opus-4","content":[{"type":"text","text":"no id"}]}}`,
		`{"type":"assistant","timestamp":"2026-12-13T10:00:11.000Z","message":{"id":null,"model":"claude-opus-4","content":[{"type":"text","text":"null id"}]}}`,
		// <synthetic> model -> skipped.
		`{"type":"assistant","timestamp":"2026-12-13T10:00:12.000Z","message":{"id":"msg_syn","model":"<synthetic>","content":[]}}`,
		// isSidechain: true with distinct agentName -> skipped before agentName/assistant/tool_result.
		`{"type":"assistant","isSidechain":true,"agentName":"sidechain-hijack","timestamp":"2026-12-13T10:00:13.000Z","message":{"id":"msg_side","model":"claude-opus-4","content":[{"type":"tool_use","id":"tu-side","name":"Bash","input":{"command":"ls"}}]}}`,
		`{"type":"user","isSidechain":true,"timestamp":"2026-12-13T10:00:14.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"tu-side","is_error":false,"content":"ok"}]}}`,
	}
	writeFixture(t, path, strings.Join(lines, "\n")+"\n")

	sum, ok, err := ReadSessionFile("claude", path, nil)
	if err != nil || !ok {
		t.Fatalf("ReadSessionFile claude: ok=%v err=%v", ok, err)
	}
	if sum.Agent != "wf10-tester" {
		t.Fatalf("Agent = %q, want wf10-tester", sum.Agent)
	}
	if sum.Responses != 3 {
		t.Fatalf("Responses = %d, want 3 (1 multiline + 2 null/missing id)", sum.Responses)
	}
	if len(sum.Calls) != 3 {
		t.Fatalf("len(Calls) = %d, want 3 (never 4 or 6): %+v", len(sum.Calls), sum.Calls)
	}

	// tu1: [t0, t5] = 5s; tu2: [t1, t8] = 7s; tu3: clock skew -> 0s, [t2, t2].
	wantDurs := []time.Duration{5 * time.Second, 7 * time.Second, 0} // clock-bound
	wantStarts := []uint64{uint64(t0.UnixNano()), uint64(t1.UnixNano()), uint64(t2.UnixNano())}
	wantEnds := []uint64{uint64(t5.UnixNano()), uint64(t8.UnixNano()), uint64(t2.UnixNano())}
	for i := 0; i < 3; i++ {
		c := sum.Calls[i]
		if c.Duration != wantDurs[i] || c.Interval.StartNano != wantStarts[i] || c.Interval.EndNano != wantEnds[i] {
			t.Errorf("call[%d] got dur=%v iv=[%d,%d], want dur=%v iv=[%d,%d]",
				i, c.Duration, c.Interval.StartNano, c.Interval.EndNano, wantDurs[i], wantStarts[i], wantEnds[i])
		}
	}
}

func TestTools_R2_AC3_FailureAndTimeoutClassificationBothCLIs(t *testing.T) {
	dir := t.TempDir()

	// Pi fixture using real array-form content [{"type":"text","text":"..."}] on toolResult.
	piPath := filepath.Join(dir, "pi-fail.jsonl")
	writeFixture(t, piPath, strings.Join([]string{
		`{"type":"session_info","name":"pi-fail-agent"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[` +
			`{"type":"toolCall","id":"p1","name":"bash","arguments":{"command":"echo ok"}},` +
			`{"type":"toolCall","id":"p2","name":"bash","arguments":{"command":"false"}},` +
			`{"type":"toolCall","id":"p3","name":"bash","arguments":{"command":"bin/factory lock suite -- tests/run.sh"}},` +
			`{"type":"toolCall","id":"p4","name":"edit"},` +
			`{"type":"toolCall","id":"p5","name":"bash","arguments":{"command":"sleep 999"}}` +
			`]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:01.000Z","message":{"role":"toolResult","toolCallId":"p1","durationMs":100,"isError":false,"content":[{"type":"text","text":"ok"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:02.000Z","message":{"role":"toolResult","toolCallId":"p2","durationMs":200,"isError":true,"content":[{"type":"text","text":"some output"},{"type":"text","text":"Command exited with code 1"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:03.000Z","message":{"role":"toolResult","toolCallId":"p3","durationMs":300,"isError":true,"content":[{"type":"text","text":"with-lock: suite is still held after 60s\nCommand exited with code 75"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:04.000Z","message":{"role":"toolResult","toolCallId":"p4","durationMs":400,"isError":true,"content":[{"type":"text","text":"Could not find the exact text in file.go"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:05.000Z","message":{"role":"toolResult","toolCallId":"p5","durationMs":500,"isError":true,"content":[{"type":"text","text":"Command timed out after 30s"}]}}`,
	}, "\n")+"\n")

	// Claude Code fixture covering the exact same 5 outcomes.
	claudePath := filepath.Join(dir, "claude-fail.jsonl")
	writeFixture(t, claudePath, strings.Join([]string{
		`{"type":"assistant","agentName":"claude-fail-agent","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"cf1","model":"claude-sonnet-4","content":[` +
			`{"type":"tool_use","id":"c1","name":"Bash","input":{"command":"echo ok"}},` +
			`{"type":"tool_use","id":"c2","name":"Bash","input":{"command":"false"}},` +
			`{"type":"tool_use","id":"c3","name":"Bash","input":{"command":"bin/factory lock suite -- tests/run.sh"}},` +
			`{"type":"tool_use","id":"c4","name":"Edit","input":{"file_path":"a.go"}},` +
			`{"type":"tool_use","id":"c5","name":"Bash","input":{"command":"sleep 999"}}` +
			`]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:00:01.000Z","message":{"content":[` +
			`{"type":"tool_result","tool_use_id":"c1","is_error":false,"content":"ok"},` +
			`{"type":"tool_result","tool_use_id":"c2","is_error":true,"content":"Exit code 2\nboom"},` +
			`{"type":"tool_result","tool_use_id":"c3","is_error":true,"content":"Exit code 75\nwith-lock: suite is still held after 60s"},` +
			`{"type":"tool_result","tool_use_id":"c4","is_error":true,"content":"<tool_use_error>String to replace not found in file</tool_use_error>"},` +
			`{"type":"tool_result","tool_use_id":"c5","is_error":true,"content":[{"type":"text","text":"Command timed out after 120s"}]}` +
			`]}}`,
	}, "\n")+"\n")

	want := []struct {
		failed   bool
		timedOut bool
		errType  string
	}{
		{false, false, ""},
		{true, false, "command_exit_nonzero"},
		{true, false, "lock_busy"},
		{true, false, "edit_mismatch"},
		{true, true, "command_timeout"},
	}

	for _, tc := range []struct {
		kind string
		path string
	}{
		{"pi", piPath},
		{"claude", claudePath},
	} {
		sum, ok, err := ReadSessionFile(tc.kind, tc.path, nil)
		if err != nil || !ok {
			t.Fatalf("%s ReadSessionFile: ok=%v err=%v", tc.kind, ok, err)
		}
		if len(sum.Calls) != 5 {
			t.Fatalf("%s len(Calls) = %d, want 5", tc.kind, len(sum.Calls))
		}
		for i, w := range want {
			got := sum.Calls[i]
			if got.Failed != w.failed || got.TimedOut != w.timedOut || got.ErrorType != w.errType {
				t.Errorf("%s call[%d]: got Failed=%v TimedOut=%v ErrorType=%q, want Failed=%v TimedOut=%v ErrorType=%q",
					tc.kind, i, got.Failed, got.TimedOut, got.ErrorType, w.failed, w.timedOut, w.errType)
			}
		}
	}
}

func TestTools_R2_AC4_CommandKindClassificationBothCLIs(t *testing.T) {
	dir := t.TempDir()

	type cmdCase struct {
		id       string
		toolPi   string
		toolCl   string
		cmdJSON  string // raw JSON value for command field ("" for non-shell)
		wantKind string
	}
	cases := []cmdCase{
		{"1", "bash", "Bash", `"bin/factory wait --limit 60"`, "wait"},
		{"2", "bash", "Bash", `"bin/factory lock suite -- tests/run.sh"`, "lock"}, // lock takes precedence over test
		{"3", "bash", "Bash", `"sleep 5"`, "poll"},
		{"4", "bash", "Bash", `"python3 scripts/run-proofs.py"`, "proofs"},
		{"5", "bash", "Bash", `"go test ./..."`, "test"},
		{"6", "bash", "Bash", `"walden status tool-efficiency"`, "walden"},
		{"7", "bash", "Bash", `"herdr agent list"`, "herdr"},
		{"8", "bash", "Bash", `"git status"`, "git"},
		{"9", "bash", "Bash", `"ls -la"`, "other"},
		{"10", "bash", "Bash", `"echo \"unclosed"`, "other"},
		{"11", "bash", "Bash", `12345`, "other"}, // non-string command -> other
		{"12", "read", "Edit", "", ""},           // non-shell tool -> no CmdKind
	}

	var piUses, piResults, clUses, clResults []string
	for _, c := range cases {
		if c.cmdJSON != "" {
			piUses = append(piUses, fmt.Sprintf(`{"type":"toolCall","id":"p%s","name":%q,"arguments":{"command":%s}}`, c.id, c.toolPi, c.cmdJSON))
			clUses = append(clUses, fmt.Sprintf(`{"type":"tool_use","id":"c%s","name":%q,"input":{"command":%s}}`, c.id, c.toolCl, c.cmdJSON))
		} else {
			piUses = append(piUses, fmt.Sprintf(`{"type":"toolCall","id":"p%s","name":%q,"arguments":{"path":"a.go"}}`, c.id, c.toolPi))
			clUses = append(clUses, fmt.Sprintf(`{"type":"tool_use","id":"c%s","name":%q,"input":{"file_path":"a.go"}}`, c.id, c.toolCl))
		}
		piResults = append(piResults, fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:00:05.000Z","message":{"role":"toolResult","toolCallId":"p%s","durationMs":100,"isError":false,"content":"ok"}}`, c.id))
		clResults = append(clResults, fmt.Sprintf(`{"type":"tool_result","tool_use_id":"c%s","is_error":false,"content":"ok"}`, c.id))
	}

	piPath := filepath.Join(dir, "pi-kinds.jsonl")
	writeFixture(t, piPath, fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[%s]}}`+"\n%s\n",
		strings.Join(piUses, ","), strings.Join(piResults, "\n")))

	clPath := filepath.Join(dir, "cl-kinds.jsonl")
	writeFixture(t, clPath, fmt.Sprintf(`{"type":"assistant","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"k1","model":"claude-sonnet-4","content":[%s]}}`+"\n"+
		`{"type":"user","timestamp":"2026-12-13T10:00:05.000Z","message":{"content":[%s]}}`+"\n",
		strings.Join(clUses, ","), strings.Join(clResults, ",")))

	for _, cli := range []struct {
		kind string
		path string
	}{
		{"pi", piPath},
		{"claude", clPath},
	} {
		sum, ok, err := ReadSessionFile(cli.kind, cli.path, nil)
		if err != nil || !ok {
			t.Fatalf("%s ReadSessionFile: ok=%v err=%v", cli.kind, ok, err)
		}
		if len(sum.Calls) != len(cases) {
			t.Fatalf("%s len(Calls) = %d, want %d", cli.kind, len(sum.Calls), len(cases))
		}
		for i, c := range cases {
			if sum.Calls[i].CmdKind != c.wantKind {
				t.Errorf("%s case %s (%s): CmdKind = %q, want %q", cli.kind, c.id, c.cmdJSON, sum.Calls[i].CmdKind, c.wantKind)
			}
		}
	}
}

func TestTools_R2_AC5_UnresolvedCallsExcludedFromCompleted(t *testing.T) {
	dir := t.TempDir()

	// Pi: 1 completed bash call + 1 unresolved bash call.
	piPath := filepath.Join(dir, "pi-unresolved.jsonl")
	writeFixture(t, piPath, strings.Join([]string{
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"done1","name":"bash","arguments":{"command":"git status"}},{"type":"toolCall","id":"pend1","name":"bash","arguments":{"command":"sleep 30"}}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:02.000Z","message":{"role":"toolResult","toolCallId":"done1","durationMs":1000,"isError":false,"content":"ok"}}`,
	}, "\n")+"\n")

	sumPi, ok, err := ReadSessionFile("pi", piPath, nil)
	if err != nil || !ok {
		t.Fatalf("pi ReadSessionFile: ok=%v err=%v", ok, err)
	}
	if len(sumPi.Calls) != 1 || sumPi.Unresolved != 1 {
		t.Fatalf("pi got len(Calls)=%d Unresolved=%d, want 1 and 1", len(sumPi.Calls), sumPi.Unresolved)
	}

	// Claude: 1 completed Bash call + 1 unresolved Bash call.
	clPath := filepath.Join(dir, "claude-unresolved.jsonl")
	writeFixture(t, clPath, strings.Join([]string{
		`{"type":"assistant","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"m1","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"done1","name":"Bash","input":{"command":"git status"}},{"type":"tool_use","id":"pend1","name":"Bash","input":{"command":"sleep 30"}}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:00:02.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"done1","is_error":false,"content":"ok"}]}}`,
	}, "\n")+"\n")

	sumCl, ok, err := ReadSessionFile("claude", clPath, nil)
	if err != nil || !ok {
		t.Fatalf("claude ReadSessionFile: ok=%v err=%v", ok, err)
	}
	if len(sumCl.Calls) != 1 || sumCl.Unresolved != 1 {
		t.Fatalf("claude got len(Calls)=%d Unresolved=%d, want 1 and 1", len(sumCl.Calls), sumCl.Unresolved)
	}
}

func renderReport(t *testing.T, rep *Report) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Format(&buf, rep); err != nil {
		t.Fatalf("Format: %v", err)
	}
	return buf.String()
}

func makeInterval(start time.Time, dur time.Duration) Interval {
	s := uint64(start.UnixNano())
	return Interval{StartNano: s, EndNano: s + uint64(dur.Nanoseconds())}
}

func TestTools_R2_AC6_AgentNamingAndFallback(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	target := filepath.Join(root, "factory-names")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	absTarget, _, err := ResolvePaths(target, nil)
	if err != nil {
		t.Fatal(err)
	}

	piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePiFolder(absTarget))
	clDir := filepath.Join(home, ".claude", "projects", encodeClaudeFolder(absTarget))

	// 1. Renamed pi session (second session_info overrides first).
	writeFixture(t, filepath.Join(piDir, "renamed.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"old-name"}`,
		`{"type":"session_info","name":"new-pi-name"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"p1","name":"read"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:01.000Z","message":{"role":"toolResult","toolCallId":"p1","durationMs":1000,"isError":false,"content":"ok"}}`,
	}, "\n")+"\n")

	// 2. Unnamed pi session -> Read returns Agent=="", Aggregate/Format uses 19-rune basename prefix.
	unnamedPiName := "2026-12-13T10-00-00_abcdef123456.jsonl"
	writeFixture(t, filepath.Join(piDir, unnamedPiName), strings.Join([]string{
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"p2","name":"read"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:01.000Z","message":{"role":"toolResult","toolCallId":"p2","durationMs":1000,"isError":false,"content":"ok"}}`,
	}, "\n")+"\n")

	// 3. Named Claude session.
	writeFixture(t, filepath.Join(clDir, "named-claude.jsonl"), strings.Join([]string{
		`{"type":"assistant","agentName":"claude-spec","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"m1","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"c1","name":"Read","input":{}}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:00:01.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"c1","is_error":false,"content":"ok"}]}}`,
	}, "\n")+"\n")

	// 4. Unnamed Claude session -> Read returns Agent=="", Aggregate/Format uses 8-rune basename prefix.
	unnamedClName := "deadbeef-1234-5678.jsonl"
	writeFixture(t, filepath.Join(clDir, unnamedClName), strings.Join([]string{
		`{"type":"assistant","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"m2","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"c2","name":"Read","input":{}}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:00:01.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"c2","is_error":false,"content":"ok"}]}}`,
	}, "\n")+"\n")

	sums, folders, err := Read(Options{
		TargetDir: target,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(sums) != 4 {
		t.Fatalf("got %d summaries, want 4", len(sums))
	}
	byFile := map[string]SessionSummary{}
	for _, s := range sums {
		byFile[s.File] = s
	}
	if byFile["renamed.jsonl"].Agent != "new-pi-name" {
		t.Fatalf("renamed pi Agent = %q, want new-pi-name", byFile["renamed.jsonl"].Agent)
	}
	if byFile[unnamedPiName].Agent != "" {
		t.Fatalf("unnamed pi Read Agent = %q, want empty string", byFile[unnamedPiName].Agent)
	}
	if byFile["named-claude.jsonl"].Agent != "claude-spec" {
		t.Fatalf("named claude Agent = %q, want claude-spec", byFile["named-claude.jsonl"].Agent)
	}
	if byFile[unnamedClName].Agent != "" {
		t.Fatalf("unnamed claude Read Agent = %q, want empty string", byFile[unnamedClName].Agent)
	}

	rep := Aggregate(sums, folders)
	out := renderReport(t, rep)

	wantPiPrefix := "2026-12-13T10-00-00" // 19 runes
	wantClPrefix := "deadbeef"            // 8 runes

	gotAgents := map[string]bool{}
	for _, r := range rep.AgentRows {
		gotAgents[r.Agent] = true
	}
	for _, want := range []string{"new-pi-name", wantPiPrefix, "claude-spec", wantClPrefix} {
		if !gotAgents[want] {
			t.Errorf("Report.AgentRows missing %q (got %+v)", want, rep.AgentRows)
		}
		if !strings.Contains(out, "| "+want+" |") {
			t.Errorf("rendered By agent table missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "old-name") {
		t.Errorf("rendered report should not contain replaced old-name:\n%s", out)
	}

	// Subtest: non-ASCII multibyte filenames truncate by rune count (19 pi / 8 Claude), not byte length.
	t.Run("MultibyteRuneFallback", func(t *testing.T) {
		mbRoot := t.TempDir()
		mbHome := filepath.Join(mbRoot, "home")
		mbTarget := filepath.Join(mbRoot, "factory-mb")
		if err := os.MkdirAll(mbTarget, 0o755); err != nil {
			t.Fatal(err)
		}
		absMB, _, err := ResolvePaths(mbTarget, nil)
		if err != nil {
			t.Fatal(err)
		}

		// 19 Greek letters (38 bytes) + trailing ASCII.
		mbPiPrefix := "αβγδεζηθικλμνξοπρστ"
		mbClPrefix := "αβγδεζηθ"
		writeFixture(t, filepath.Join(mbHome, ".pi", "agent", "sessions", encodePiFolder(absMB), mbPiPrefix+"uvwxyz.jsonl"), strings.Join([]string{
			`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"mbp1","name":"read"}]}}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:01.000Z","message":{"role":"toolResult","toolCallId":"mbp1","durationMs":1000,"isError":false,"content":"ok"}}`,
		}, "\n")+"\n")
		writeFixture(t, filepath.Join(mbHome, ".claude", "projects", encodeClaudeFolder(absMB), mbClPrefix+"ικλ.jsonl"), strings.Join([]string{
			`{"type":"assistant","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"mbm1","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"mbc1","name":"Read","input":{}}]}}`,
			`{"type":"user","timestamp":"2026-12-13T10:00:01.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"mbc1","is_error":false,"content":"ok"}]}}`,
		}, "\n")+"\n")

		mbSums, mbFolders, err := Read(Options{
			TargetDir: mbTarget,
			LookupEnv: envLookup(map[string]string{"HOME": mbHome}),
		})
		if err != nil {
			t.Fatalf("Read multibyte: %v", err)
		}
		mbOut := renderReport(t, Aggregate(mbSums, mbFolders))
		if !strings.Contains(mbOut, "| "+mbPiPrefix+" | pi |") {
			t.Errorf("multibyte pi 19-rune fallback missing %q:\n%s", mbPiPrefix, mbOut)
		}
		if !strings.Contains(mbOut, "| "+mbClPrefix+" | claude |") {
			t.Errorf("multibyte claude 8-rune fallback missing %q:\n%s", mbClPrefix, mbOut)
		}
	})
}

func TestTools_R3_AC1_ConsecutiveRepeatsAndAggregatePurity(t *testing.T) {
	base := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	sec := time.Second // clock-bound

	// Session 1: test, test, test, read, test, wait, wait -> test repeated=2, read repeated=0, wait repeated=1.
	// Session 2: starts with wait -> NOT repeated across session boundary; then non-shell tool named "wait" -> NOT repeated because cmd:wait != tool:wait.
	input := []SessionSummary{
		{
			Kind:      "pi",
			File:      "s1.jsonl",
			Agent:     "impl",
			Responses: 2,
			Calls: []ToolCallRecord{
				{Tool: "bash", CmdKind: "test", Duration: sec, Interval: makeInterval(base, sec), HasInterval: true},
				{Tool: "bash", CmdKind: "test", Duration: sec, Interval: makeInterval(base.Add(sec), sec), HasInterval: true},
				{Tool: "bash", CmdKind: "test", Duration: sec, Interval: makeInterval(base.Add(2*sec), sec), HasInterval: true},
				{Tool: "read", CmdKind: "", Duration: sec, Interval: makeInterval(base.Add(3*sec), sec), HasInterval: true},
				{Tool: "bash", CmdKind: "test", Duration: sec, Interval: makeInterval(base.Add(4*sec), sec), HasInterval: true},
				{Tool: "bash", CmdKind: "wait", Duration: sec, Interval: makeInterval(base.Add(5*sec), sec), HasInterval: true},
				{Tool: "bash", CmdKind: "wait", Duration: sec, Interval: makeInterval(base.Add(6*sec), sec), HasInterval: true},
			},
		},
		{
			Kind:      "pi",
			File:      "s2.jsonl",
			Agent:     "impl",
			Responses: 1,
			Calls: []ToolCallRecord{
				{Tool: "bash", CmdKind: "wait", Duration: sec, Interval: makeInterval(base.Add(10*sec), sec), HasInterval: true},
			},
		},
	}

	// Deep copy input to prove Aggregate is strictly pure.
	snapshot := make([]SessionSummary, len(input))
	for i := range input {
		snapshot[i] = input[i]
		snapshot[i].Calls = append([]ToolCallRecord(nil), input[i].Calls...)
	}

	rep := Aggregate(input, []string{"/tmp/f1"})
	if !reflect.DeepEqual(input, snapshot) {
		t.Fatalf("Aggregate mutated caller's SessionSummary slice")
	}

	kindByName := map[string]KindRow{}
	for _, kr := range rep.KindRows {
		kindByName[kr.Kind] = kr
	}
	if kr := kindByName["test"]; kr.Calls != 4 || kr.Repeated != 2 {
		t.Errorf("kind test = %+v, want Calls=4 Repeated=2", kr)
	}
	if kr := kindByName["wait"]; kr.Calls != 3 || kr.Repeated != 1 {
		t.Errorf("kind wait = %+v, want Calls=3 Repeated=1", kr)
	}

	toolByName := map[string]ToolRow{}
	for _, tr := range rep.ToolRows {
		toolByName[tr.Tool] = tr
	}
	if tr := toolByName["read"]; tr.Calls != 1 || tr.Repeated != 0 {
		t.Errorf("tool read = %+v, want Calls=1 Repeated=0", tr)
	}
	if tr := toolByName["bash"]; tr.Calls != 7 || tr.Repeated != 3 {
		t.Errorf("tool bash = %+v, want Calls=7 Repeated=3", tr)
	}

	// Verify cmd:<kind> vs tool:<name> prefix isolation: shell "wait" followed by non-shell tool literally named "wait" is NOT a repeat.
	prefixCheck := Aggregate([]SessionSummary{
		{
			Kind:      "pi",
			File:      "s3.jsonl",
			Agent:     "a",
			Responses: 1,
			Calls: []ToolCallRecord{
				{Tool: "bash", CmdKind: "wait", Duration: sec},
				{Tool: "wait", CmdKind: "", Duration: sec},
			},
		},
	}, nil)
	if prefixCheck.AgentTotal.Repeated != 0 {
		t.Fatalf("cmd:wait followed by tool:wait should have Repeated=0, got %d", prefixCheck.AgentTotal.Repeated)
	}
}

func TestTools_R3_AC2_SummedVsMergedOverlappingAndNestedDurations(t *testing.T) {
	t0 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

	// 1. Overlapping: [10:00:00, 10:00:10] (10s) + [10:00:05, 10:00:15] (10s) -> summed 20.0s, merged 15.0s.
	repOverlap := Aggregate([]SessionSummary{{
		Kind: "pi", File: "a.jsonl", Agent: "a", Responses: 1,
		Calls: []ToolCallRecord{
			{Tool: "bash", CmdKind: "test", Duration: 10 * time.Second, Interval: makeInterval(t0, 10*time.Second), HasInterval: true},                    // clock-bound
			{Tool: "bash", CmdKind: "test", Duration: 10 * time.Second, Interval: makeInterval(t0.Add(5*time.Second), 10*time.Second), HasInterval: true}, // clock-bound
		},
	}}, nil)
	if repOverlap.AgentTotal.SummedDuration != 20*time.Second || repOverlap.AgentTotal.MergedDuration != 15*time.Second { // clock-bound
		t.Fatalf("overlap: got summed=%v merged=%v, want 20s / 15s", repOverlap.AgentTotal.SummedDuration, repOverlap.AgentTotal.MergedDuration)
	}

	// 2. Nested: [10:00:00, 10:00:20] (20s) + [10:00:05, 10:00:10] (5s) -> summed 25.0s, merged 20.0s.
	repNested := Aggregate([]SessionSummary{{
		Kind: "pi", File: "b.jsonl", Agent: "b", Responses: 1,
		Calls: []ToolCallRecord{
			{Tool: "bash", CmdKind: "test", Duration: 20 * time.Second, Interval: makeInterval(t0, 20*time.Second), HasInterval: true},                  // clock-bound
			{Tool: "bash", CmdKind: "test", Duration: 5 * time.Second, Interval: makeInterval(t0.Add(5*time.Second), 5*time.Second), HasInterval: true}, // clock-bound
		},
	}}, nil)
	if repNested.AgentTotal.SummedDuration != 25*time.Second || repNested.AgentTotal.MergedDuration != 20*time.Second { // clock-bound
		t.Fatalf("nested: got summed=%v merged=%v, want 25s / 20s", repNested.AgentTotal.SummedDuration, repNested.AgentTotal.MergedDuration)
	}

	// 3. Concurrent agents: two agents each running wait on [10:00:00, 10:05:00] -> Total summed 600.0s, merged 300.0s.
	repConcurrent := Aggregate([]SessionSummary{
		{
			Kind: "pi", File: "a1.jsonl", Agent: "agent-1", Responses: 1,
			Calls: []ToolCallRecord{
				{Tool: "bash", CmdKind: "wait", Duration: 5 * time.Minute, Interval: makeInterval(t0, 5*time.Minute), HasInterval: true}, // clock-bound
			},
		},
		{
			Kind: "claude", File: "a2.jsonl", Agent: "agent-2", Responses: 1,
			Calls: []ToolCallRecord{
				{Tool: "Bash", CmdKind: "wait", Duration: 5 * time.Minute, Interval: makeInterval(t0, 5*time.Minute), HasInterval: true}, // clock-bound
			},
		},
	}, nil)
	if repConcurrent.AgentTotal.SummedDuration != 600*time.Second || repConcurrent.AgentTotal.MergedDuration != 300*time.Second { // clock-bound
		t.Fatalf("concurrent: got summed=%v merged=%v, want 600s / 300s", repConcurrent.AgentTotal.SummedDuration, repConcurrent.AgentTotal.MergedDuration)
	}
	outConcurrent := renderReport(t, repConcurrent)
	if !strings.Contains(outConcurrent, "| Total | | 2 | 2 | 2 | 2 | 0 | 0 | 0 | 600.0s | 300.0s |") {
		t.Fatalf("concurrent formatted Total mismatch:\n%s", outConcurrent)
	}

	// 4. Sequential non-overlapping: 10.0s + 5.0s -> summed 15.0s, merged 15.0s.
	repSeq := Aggregate([]SessionSummary{{
		Kind: "pi", File: "s.jsonl", Agent: "s", Responses: 1,
		Calls: []ToolCallRecord{
			{Tool: "bash", CmdKind: "git", Duration: 10 * time.Second, Interval: makeInterval(t0, 10*time.Second), HasInterval: true},                   // clock-bound
			{Tool: "bash", CmdKind: "git", Duration: 5 * time.Second, Interval: makeInterval(t0.Add(20*time.Second), 5*time.Second), HasInterval: true}, // clock-bound
		},
	}}, nil)
	if repSeq.AgentTotal.SummedDuration != 15*time.Second || repSeq.AgentTotal.MergedDuration != 15*time.Second { // clock-bound
		t.Fatalf("sequential: got summed=%v merged=%v, want 15s / 15s", repSeq.AgentTotal.SummedDuration, repSeq.AgentTotal.MergedDuration)
	}
}

func TestTools_R3_AC3_FooterNotElapsedRoundTime(t *testing.T) {
	rep := Aggregate([]SessionSummary{{
		Kind: "pi", File: "s.jsonl", Agent: "agent-a", Responses: 1,
		Calls: []ToolCallRecord{{Tool: "bash", CmdKind: "git", Duration: time.Second}}, // clock-bound
	}}, nil)
	out := renderReport(t, rep)

	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "|") && strings.Contains(strings.ToLower(line), "elapsed") {
			t.Errorf("table header/row must not describe summed duration as elapsed round time: %q", line)
		}
	}
	if !strings.Contains(out, "Summed duration adds individual call durations across concurrent calls and agents; it is not elapsed round time.") {
		t.Errorf("footer missing explicit summed-duration disclaimer:\n%s", out)
	}
}

func TestTools_R3_AC4_NeutralNoCostNoWaste(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	target := filepath.Join(root, "factory-neutral")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	absTarget, _, err := ResolvePaths(target, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Pi session with usage.cost.total and consecutive repeats.
	writeFixture(t, filepath.Join(home, ".pi", "agent", "sessions", encodePiFolder(absTarget), "pi.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"pi-a"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","usage":{"output":500,"cost":{"total":1.25}},"content":[{"type":"toolCall","id":"1","name":"bash","arguments":{"command":"go test ./..."}},{"type":"toolCall","id":"2","name":"bash","arguments":{"command":"go test ./..."}}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:02.000Z","message":{"role":"toolResult","toolCallId":"1","durationMs":1000,"isError":false,"content":"ok"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:04.000Z","message":{"role":"toolResult","toolCallId":"2","durationMs":1000,"isError":false,"content":"ok"}}`,
	}, "\n")+"\n")

	// Claude session with cost-state and repeated calls.
	writeFixture(t, filepath.Join(home, ".claude", "projects", encodeClaudeFolder(absTarget), "cl.jsonl"), strings.Join([]string{
		`{"type":"assistant","agentName":"cl-a","timestamp":"2026-12-13T10:01:00.000Z","message":{"id":"m1","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"c1","name":"Bash","input":{"command":"git status"}}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:01:01.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"c1","is_error":false,"content":"ok"}]}}`,
		`{"type":"cost-state","timestamp":"2026-12-13T10:01:02.000Z","totalCostUSD":2.50}`,
	}, "\n")+"\n")

	sums, folders, err := Read(Options{
		TargetDir: target,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	out := renderReport(t, Aggregate(sums, folders))

	lower := strings.ToLower(out)
	for _, forbidden := range []string{"$", "usd", "1.25", "2.50", "waste", "redundant", "inefficient"} {
		if strings.Contains(lower, forbidden) {
			t.Errorf("report must not contain %q:\n%s", forbidden, out)
		}
	}
	if !strings.Contains(out, "No cost per tool is estimated") {
		t.Errorf("footer should state no cost per tool is estimated:\n%s", out)
	}
}

func TestTools_R3_AC5_NoRawContentOrSecrets(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	target := filepath.Join(root, "factory-privacy")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	absTarget, _, err := ResolvePaths(target, nil)
	if err != nil {
		t.Fatal(err)
	}

	markers := []string{
		"SENTINEL_PROMPT_901",
		"SENTINEL_CMD_902",
		"SENTINEL_PATH_903",
		"SENTINEL_ARG_904",
		"SENTINEL_OK_RESULT_905",
		"SENTINEL_ERR_RESULT_906",
		"Bearer_SECRET_TOKEN_907",
		"ghp_SECRETTOKEN908XYZ",
	}

	writeFixture(t, filepath.Join(home, ".pi", "agent", "sessions", encodePiFolder(absTarget), "priv.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"priv-agent"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"user","content":"SENTINEL_PROMPT_901 Bearer_SECRET_TOKEN_907"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:01.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"p1","name":"bash","arguments":{"command":"echo SENTINEL_CMD_902 ghp_SECRETTOKEN908XYZ"}},{"type":"toolCall","id":"p2","name":"read","arguments":{"path":"/secret/SENTINEL_PATH_903","note":"SENTINEL_ARG_904"}}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:02.000Z","message":{"role":"toolResult","toolCallId":"p1","durationMs":500,"isError":true,"content":[{"type":"text","text":"SENTINEL_ERR_RESULT_906 Bearer_SECRET_TOKEN_907\nCommand exited with code 1"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:03.000Z","message":{"role":"toolResult","toolCallId":"p2","durationMs":300,"isError":false,"content":[{"type":"text","text":"SENTINEL_OK_RESULT_905"}]}}`,
	}, "\n")+"\n")

	sums, folders, err := Read(Options{
		TargetDir: target,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	out := renderReport(t, Aggregate(sums, folders))

	for _, m := range markers {
		if strings.Contains(out, m) {
			t.Errorf("report leaked raw marker %q:\n%s", m, out)
		}
	}
}

func TestTools_R4_AC1_ByAgentTableLayoutAndSorting(t *testing.T) {
	t0 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	sec := time.Second // clock-bound

	sums := []SessionSummary{
		// Tie on Calls==2 across distinct agents ("beta" vs "alpha") and across CLIs ("claude" vs "pi").
		// Deliberately place "beta" before "alpha" and "pi" before "claude" to exercise sorting.
		{
			Kind: "pi", File: "beta-pi.jsonl", Agent: "beta", Responses: 1,
			Calls: []ToolCallRecord{
				{Tool: "read", Duration: sec, Interval: makeInterval(t0.Add(30*sec), sec), HasInterval: true},
				{Tool: "bash", CmdKind: "git", Duration: sec, Interval: makeInterval(t0.Add(31*sec), sec), HasInterval: true},
			},
		},
		{
			Kind: "pi", File: "a-pi.jsonl", Agent: "alpha", Responses: 1,
			Calls: []ToolCallRecord{
				{Tool: "bash", CmdKind: "git", Duration: sec, Interval: makeInterval(t0, sec), HasInterval: true},
				{Tool: "bash", CmdKind: "git", Failed: true, TimedOut: true, ErrorType: "command_timeout", Duration: 2 * sec, Interval: makeInterval(t0.Add(sec), 2*sec), HasInterval: true},
			},
		},
		{
			Kind: "claude", File: "a-cl.jsonl", Agent: "alpha", Responses: 2,
			Calls: []ToolCallRecord{
				{Tool: "Bash", CmdKind: "test", Duration: sec, Interval: makeInterval(t0.Add(10*sec), sec), HasInterval: true},
				{Tool: "Read", Duration: sec, Interval: makeInterval(t0.Add(11*sec), sec), HasInterval: true},
			},
		},
		// Higher Calls==3 -> sorted first.
		{
			Kind: "pi", File: "b.jsonl", Agent: "zeta", Responses: 1,
			Calls: []ToolCallRecord{
				{Tool: "read", Duration: sec, Interval: makeInterval(t0.Add(20*sec), sec), HasInterval: true},
				{Tool: "read", Duration: sec, Interval: makeInterval(t0.Add(21*sec), sec), HasInterval: true},
				{Tool: "edit", Failed: true, ErrorType: "edit_mismatch", Duration: sec, Interval: makeInterval(t0.Add(22*sec), sec), HasInterval: true},
			},
		},
		// 0-call session with responses -> sorted last.
		{
			Kind: "claude", File: "zero.jsonl", Agent: "quiet", Responses: 3,
			Calls: nil,
		},
	}

	rep := Aggregate(sums, nil)
	out := renderReport(t, rep)

	// Verify exact sort order: zeta/pi (3), alpha/claude (2), alpha/pi (2), beta/pi (2), quiet/claude (0).
	if len(rep.AgentRows) != 5 {
		t.Fatalf("len(AgentRows) = %d, want 5", len(rep.AgentRows))
	}
	wantOrder := []struct{ agent, cli string }{
		{"zeta", "pi"},
		{"alpha", "claude"},
		{"alpha", "pi"},
		{"beta", "pi"},
		{"quiet", "claude"},
	}
	for i, w := range wantOrder {
		r := rep.AgentRows[i]
		if r.Agent != w.agent || r.CLI != w.cli {
			t.Errorf("AgentRows[%d] = (%s, %s), want (%s, %s)", i, r.Agent, r.CLI, w.agent, w.cli)
		}
		if r.Calls != r.Succeeded+r.Failed {
			t.Errorf("row %s/%s: Calls %d != Succeeded %d + Failed %d", r.Agent, r.CLI, r.Calls, r.Succeeded, r.Failed)
		}
		if r.Timeouts > r.Failed {
			t.Errorf("row %s/%s: Timeouts %d > Failed %d", r.Agent, r.CLI, r.Timeouts, r.Failed)
		}
	}
	if rep.AgentTotal.CLI != "" || rep.AgentTotal.Calls != 9 || rep.AgentTotal.Succeeded != 7 || rep.AgentTotal.Failed != 2 || rep.AgentTotal.Timeouts != 1 {
		t.Fatalf("AgentTotal mismatch: %+v", rep.AgentTotal)
	}

	wantBlock := strings.Join([]string{
		"## By agent",
		"",
		"| Agent | CLI | Sessions | Responses | Calls | Succeeded | Failed | Timeouts | Repeated | Summed duration | Merged duration |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		"| zeta | pi | 1 | 1 | 3 | 2 | 1 | 0 | 1 | 3.0s | 3.0s |",
		"| alpha | claude | 1 | 2 | 2 | 2 | 0 | 0 | 0 | 2.0s | 2.0s |",
		"| alpha | pi | 1 | 1 | 2 | 1 | 1 | 1 | 1 | 3.0s | 3.0s |",
		"| beta | pi | 1 | 1 | 2 | 2 | 0 | 0 | 0 | 2.0s | 2.0s |",
		"| quiet | claude | 1 | 3 | 0 | 0 | 0 | 0 | 0 | 0.0s | 0.0s |",
		"| Total | | 5 | 8 | 9 | 7 | 2 | 1 | 2 | 10.0s | 10.0s |",
	}, "\n") + "\n"
	if !strings.Contains(out, wantBlock) {
		t.Fatalf("By agent section mismatch:\n%s\nwant block:\n%s", out, wantBlock)
	}
}

func TestTools_R4_AC2_ByCommandKindTableAndZeroShell(t *testing.T) {
	t0 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	sec := time.Second // clock-bound

	rep := Aggregate([]SessionSummary{{
		Kind: "pi", File: "k.jsonl", Agent: "a", Responses: 1,
		Calls: []ToolCallRecord{
			{Tool: "bash", CmdKind: "test", Duration: 2 * sec, Interval: makeInterval(t0, 2*sec), HasInterval: true},
			{Tool: "bash", CmdKind: "test", Duration: 3 * sec, Interval: makeInterval(t0.Add(2*sec), 3*sec), HasInterval: true},
			{Tool: "bash", CmdKind: "wait", Duration: 4 * sec, Interval: makeInterval(t0.Add(5*sec), 4*sec), HasInterval: true},
			{Tool: "bash", CmdKind: "lock", Duration: 1 * sec, Interval: makeInterval(t0.Add(9*sec), 1*sec), HasInterval: true},
			{Tool: "bash", CmdKind: "other", Duration: 1 * sec, Interval: makeInterval(t0.Add(10*sec), 1*sec), HasInterval: true},
			{Tool: "read", CmdKind: "", Duration: 5 * sec, Interval: makeInterval(t0.Add(11*sec), 5*sec), HasInterval: true},
		},
	}}, nil)
	out := renderReport(t, rep)

	wantHeader := "| Kind | Calls | Succeeded | Failed | Timeouts | Repeated | Summed duration | Merged duration |"
	// Observed kinds sorted by Calls desc then Kind asc: test(2), lock(1), other(1), wait(1).
	wantKinds := []string{"test", "lock", "other", "wait"}
	if len(rep.KindRows) != len(wantKinds) {
		t.Fatalf("len(KindRows) = %d, want %d: %+v", len(rep.KindRows), len(wantKinds), rep.KindRows)
	}
	for i, wk := range wantKinds {
		if rep.KindRows[i].Kind != wk {
			t.Errorf("KindRows[%d] = %q, want %q", i, rep.KindRows[i].Kind, wk)
		}
	}
	if rep.KindTotal.Calls != 5 || rep.KindTotal.SummedDuration != 11*sec || rep.KindTotal.MergedDuration != 11*sec {
		t.Fatalf("KindTotal mismatch (must exclude non-shell read): %+v", rep.KindTotal)
	}
	wantKindBlock := strings.Join([]string{
		"## By command kind",
		"",
		wantHeader,
		"| --- | --- | --- | --- | --- | --- | --- | --- |",
		"| test | 2 | 2 | 0 | 0 | 1 | 5.0s | 5.0s |",
		"| lock | 1 | 1 | 0 | 0 | 0 | 1.0s | 1.0s |",
		"| other | 1 | 1 | 0 | 0 | 0 | 1.0s | 1.0s |",
		"| wait | 1 | 1 | 0 | 0 | 0 | 4.0s | 4.0s |",
		"| Total | 5 | 5 | 0 | 0 | 1 | 11.0s | 11.0s |",
	}, "\n") + "\n"
	if !strings.Contains(out, wantKindBlock) {
		t.Fatalf("By command kind section mismatch:\n%s\nwant block:\n%s", out, wantKindBlock)
	}

	// Second fixture: zero shell calls -> header + zero Total row.
	repZero := Aggregate([]SessionSummary{{
		Kind: "pi", File: "z.jsonl", Agent: "a", Responses: 1,
		Calls: []ToolCallRecord{{Tool: "read", CmdKind: "", Duration: sec}},
	}}, nil)
	outZero := renderReport(t, repZero)
	wantZeroBlock := "## By command kind\n\n" + wantHeader + "\n| --- | --- | --- | --- | --- | --- | --- | --- |\n| Total | 0 | 0 | 0 | 0 | 0 | 0.0s | 0.0s |\n"
	if !strings.Contains(outZero, wantZeroBlock) {
		t.Fatalf("zero-shell By command kind mismatch:\n%s", outZero)
	}
}

func TestTools_R4_AC3_ByToolReconcilesWithByAgent(t *testing.T) {
	t0 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	sec := time.Second // clock-bound

	rep := Aggregate([]SessionSummary{
		{
			Kind: "pi", File: "a.jsonl", Agent: "impl", Responses: 2,
			Calls: []ToolCallRecord{
				{Tool: "bash", CmdKind: "test", Duration: 4 * sec, Interval: makeInterval(t0, 4*sec), HasInterval: true},
				{Tool: "bash", CmdKind: "test", Failed: true, TimedOut: true, ErrorType: "command_timeout", Duration: 6 * sec, Interval: makeInterval(t0.Add(2*sec), 6*sec), HasInterval: true},
				{Tool: "read", Duration: 2 * sec, Interval: makeInterval(t0.Add(10*sec), 2*sec), HasInterval: true},
			},
		},
		{
			Kind: "claude", File: "b.jsonl", Agent: "rev", Responses: 1,
			Calls: []ToolCallRecord{
				{Tool: "Bash", CmdKind: "git", Duration: 3 * sec, Interval: makeInterval(t0.Add(1*sec), 3*sec), HasInterval: true},
				{Tool: "Edit", Failed: true, ErrorType: "edit_mismatch", Duration: 1 * sec, Interval: makeInterval(t0.Add(12*sec), 1*sec), HasInterval: true},
			},
		},
	}, nil)
	out := renderReport(t, rep)

	at := rep.AgentTotal
	tt := rep.ToolTotal
	if tt.Calls != at.Calls || tt.Succeeded != at.Succeeded || tt.Failed != at.Failed ||
		tt.Timeouts != at.Timeouts || tt.Repeated != at.Repeated ||
		tt.SummedDuration != at.SummedDuration || tt.MergedDuration != at.MergedDuration {
		t.Fatalf("By tool Total %+v != By agent Total %+v", tt, at)
	}
	// Hand-worked check: intervals [0,4], [2,8], [1,4] -> [0,8] (8s); [10,12] (2s); [12,13] (1s) -> merged 11.0s, summed 16.0s.
	// Per-tool rows sorted by Calls desc then Tool asc: bash (2, summed 10.0s, merged 8.0s), Bash (1), Edit (1), read (1).
	if tt.Calls != 5 || tt.Succeeded != 3 || tt.Failed != 2 || tt.Timeouts != 1 || tt.Repeated != 1 || tt.SummedDuration != 16*sec || tt.MergedDuration != 11*sec {
		t.Fatalf("hand-worked ToolTotal mismatch: %+v", tt)
	}
	wantToolBlock := strings.Join([]string{
		"## By tool",
		"",
		"| Tool | Calls | Succeeded | Failed | Timeouts | Repeated | Summed duration | Merged duration |",
		"| --- | --- | --- | --- | --- | --- | --- | --- |",
		"| bash | 2 | 1 | 1 | 1 | 1 | 10.0s | 8.0s |",
		"| Bash | 1 | 1 | 0 | 0 | 0 | 3.0s | 3.0s |",
		"| Edit | 1 | 0 | 1 | 0 | 0 | 1.0s | 1.0s |",
		"| read | 1 | 1 | 0 | 0 | 0 | 2.0s | 2.0s |",
		"| Total | 5 | 3 | 2 | 1 | 1 | 16.0s | 11.0s |",
	}, "\n") + "\n"
	if !strings.Contains(out, wantToolBlock) {
		t.Fatalf("By tool section mismatch:\n%s\nwant block:\n%s", out, wantToolBlock)
	}
}

func TestTools_R4_AC4_FailuresTablePresenceAndOmission(t *testing.T) {
	repFail := Aggregate([]SessionSummary{{
		Kind: "pi", File: "f.jsonl", Agent: "a", Responses: 1,
		Calls: []ToolCallRecord{
			{Tool: "bash", CmdKind: "test", Failed: true, ErrorType: "command_exit_nonzero"},
			{Tool: "bash", CmdKind: "test", Failed: true, ErrorType: "command_exit_nonzero"},
			{Tool: "bash", CmdKind: "wait", Failed: true, TimedOut: true, ErrorType: "command_timeout"},
			{Tool: "bash", CmdKind: "lock", Failed: true, ErrorType: "lock_busy"},
		},
	}}, nil)
	outFail := renderReport(t, repFail)

	wantBlock := strings.Join([]string{
		"## Failures",
		"",
		"| Error type | Calls |",
		"| --- | --- |",
		"| command_exit_nonzero | 2 |",
		"| command_timeout | 1 |",
		"| lock_busy | 1 |",
		"| Total | 4 |",
	}, "\n") + "\n"
	if !strings.Contains(outFail, wantBlock) {
		t.Fatalf("Failures section mismatch:\n%s\nwant block:\n%s", outFail, wantBlock)
	}

	// All-success fixture omits ## Failures completely.
	repOK := Aggregate([]SessionSummary{{
		Kind: "pi", File: "ok.jsonl", Agent: "a", Responses: 1,
		Calls: []ToolCallRecord{{Tool: "bash", CmdKind: "git"}},
	}}, nil)
	outOK := renderReport(t, repOK)
	if strings.Contains(outOK, "## Failures") {
		t.Fatalf("all-success report must omit ## Failures:\n%s", outOK)
	}
}

func TestTools_R4_AC5_UnresolvedFooterNote(t *testing.T) {
	repUnres := Aggregate([]SessionSummary{{
		Kind: "pi", File: "u.jsonl", Agent: "a", Responses: 1,
		Calls:      []ToolCallRecord{{Tool: "bash", CmdKind: "git"}},
		Unresolved: 2,
	}}, nil)
	outUnres := renderReport(t, repUnres)

	wantNote := "+ 2 tool call(s) without a result yet are not included in the counts or durations."
	noteIdx := strings.Index(outUnres, wantNote)
	footerIdx := strings.Index(outUnres, "Summed duration adds individual call durations")
	if noteIdx < 0 || footerIdx < 0 || noteIdx >= footerIdx {
		t.Fatalf("unresolved note must appear before duration footer:\n%s", outUnres)
	}

	// Zero unresolved calls -> no line starting with "+ ".
	repZero := Aggregate([]SessionSummary{{
		Kind: "pi", File: "z.jsonl", Agent: "a", Responses: 1,
		Calls:      []ToolCallRecord{{Tool: "bash", CmdKind: "git"}},
		Unresolved: 0,
	}}, nil)
	outZero := renderReport(t, repZero)
	for _, line := range strings.Split(outZero, "\n") {
		if strings.HasPrefix(line, "+ ") {
			t.Fatalf("zero-unresolved report must not have '+ ' line: %q", line)
		}
	}
}

func TestTools_R4_AC6_DurationFormatting(t *testing.T) {
	cases := []struct {
		dur  time.Duration
		want string
	}{
		{0, "0.0s"},
		{650 * time.Millisecond, "0.7s"},
		{12500 * time.Millisecond, "12.5s"},
		{300000 * time.Millisecond, "300.0s"},
	}
	for _, tc := range cases {
		if got := formatDuration(tc.dur); got != tc.want {
			t.Errorf("formatDuration(%v) = %q, want %q", tc.dur, got, tc.want)
		}
	}
	// Also verify through Format() output.
	t0 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	rep := Aggregate([]SessionSummary{
		{Kind: "pi", File: "1.jsonl", Agent: "a0", Responses: 1, Calls: []ToolCallRecord{{Tool: "t0", Duration: 0, Interval: makeInterval(t0, 0), HasInterval: true}}},
		{Kind: "pi", File: "2.jsonl", Agent: "a1", Responses: 1, Calls: []ToolCallRecord{{Tool: "t1", Duration: 650 * time.Millisecond, Interval: makeInterval(t0, 650*time.Millisecond), HasInterval: true}}},
		{Kind: "pi", File: "3.jsonl", Agent: "a2", Responses: 1, Calls: []ToolCallRecord{{Tool: "t2", Duration: 12500 * time.Millisecond, Interval: makeInterval(t0, 12500*time.Millisecond), HasInterval: true}}},
		{Kind: "pi", File: "4.jsonl", Agent: "a3", Responses: 1, Calls: []ToolCallRecord{{Tool: "t3", Duration: 300000 * time.Millisecond, Interval: makeInterval(t0, 300000*time.Millisecond), HasInterval: true}}},
	}, nil)
	out := renderReport(t, rep)
	for _, want := range []string{"| 0.0s | 0.0s |", "| 0.7s | 0.7s |", "| 12.5s | 12.5s |", "| 300.0s | 300.0s |"} {
		if !strings.Contains(out, want) {
			t.Errorf("formatted report missing %q:\n%s", want, out)
		}
	}
}
