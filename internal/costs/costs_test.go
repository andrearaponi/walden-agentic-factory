package costs_test

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/costs"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

func envLookup(vars map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := vars[k]
		return v, ok
	}
}

func encodePi(p string) string {
	return "--" + strings.ReplaceAll(strings.Trim(p, "/"), "/", "-") + "--"
}

func encodeClaude(p string) string {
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

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func rowByAgentCLI(t *testing.T, rep *costs.Report, agent, cli string) costs.Row {
	t.Helper()
	for _, r := range rep.Rows {
		if r.Agent == agent && r.CLI == cli {
			return r
		}
	}
	t.Fatalf("row (%q, %q) not found in %+v", agent, cli, rep.Rows)
	return costs.Row{}
}

func assertNear(t *testing.T, label string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s: got %.6f, want %.6f", label, got, want)
	}
}

func TestCosts_R1_AC1_DefaultFoldersAndClaudeConfigDir(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	home := filepath.Join(root, "home")
	factory := filepath.Join(root, "round.1", "factory")
	other := filepath.Join(root, "other.2", "factory")
	if err := os.MkdirAll(factory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}

	piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
	otherPiDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(other))
	claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))
	otherClaudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(other))

	writeFile(t, filepath.Join(piDir, "p1.jsonl"),
		`{"type":"session_info","name":"pi-mine"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"input":100,"cost":{"total":0.5}},"content":[]}}`+"\n")
	writeFile(t, filepath.Join(otherPiDir, "p2.jsonl"),
		`{"type":"session_info","name":"pi-other"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":9000,"input":100,"cost":{"total":9.0}},"content":[]}}`+"\n")
	writeFile(t, filepath.Join(claudeDir, "c1.jsonl"),
		`{"type":"agent-name","agentName":"claude-default"}`+"\n"+
			`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":2000},"content":[]}}`+"\n"+
			`{"type":"cost-state","totalCostUSD":1.25}`+"\n")
	writeFile(t, filepath.Join(otherClaudeDir, "c2.jsonl"),
		`{"type":"agent-name","agentName":"claude-other"}`+"\n"+
			`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":8000},"content":[]}}`+"\n")

	// 1. Default HOME with CLAUDE_CONFIG_DIR unset: reads factory's pi + default Claude, ignores other path.
	rep, err := costs.Read(costs.Options{
		TargetDir: factory,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("default read failed: %v", err)
	}
	if len(rep.Rows) != 2 {
		t.Fatalf("got %d rows (%+v), want 2", len(rep.Rows), rep.Rows)
	}
	rowByAgentCLI(t, rep, "pi-mine", "pi")
	rowByAgentCLI(t, rep, "claude-default", "claude")

	// 2. CLAUDE_CONFIG_DIR set to custom directory (both absolute and ~/...): reads Claude sessions from custom dir only.
	customCfg := filepath.Join(home, "custom-claude-cfg")
	customClaudeDir := filepath.Join(customCfg, "projects", encodeClaude(factory))
	writeFile(t, filepath.Join(customClaudeDir, "c3.jsonl"),
		`{"type":"agent-name","agentName":"claude-custom"}`+"\n"+
			`{"type":"assistant","timestamp":"2026-11-20T12:00:00.000Z","message":{"id":"m9","model":"claude-big","usage":{"output_tokens":3000},"content":[]}}`+"\n"+
			`{"type":"cost-state","totalCostUSD":2.0}`+"\n")

	for _, cfgVal := range []string{customCfg, "~/custom-claude-cfg"} {
		repCustom, err := costs.Read(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{
				"HOME":              home,
				"CLAUDE_CONFIG_DIR": cfgVal,
			}),
		})
		if err != nil {
			t.Fatalf("custom CLAUDE_CONFIG_DIR=%q read failed: %v", cfgVal, err)
		}
		if len(repCustom.Rows) != 2 {
			t.Fatalf("custom config %q got %d rows (%+v), want 2", cfgVal, len(repCustom.Rows), repCustom.Rows)
		}
		rowByAgentCLI(t, repCustom, "pi-mine", "pi")
		rowByAgentCLI(t, repCustom, "claude-custom", "claude")
	}

	// 3. CLAUDE_CONFIG_DIR="" (set to empty string) falls back to <HOME>/.claude/projects/.
	repEmpty, err := costs.Read(costs.Options{
		TargetDir: factory,
		LookupEnv: envLookup(map[string]string{
			"HOME":              home,
			"CLAUDE_CONFIG_DIR": "",
		}),
	})
	if err != nil {
		t.Fatalf("empty CLAUDE_CONFIG_DIR read failed: %v", err)
	}
	if len(repEmpty.Rows) != 2 {
		t.Fatalf("empty CLAUDE_CONFIG_DIR got %d rows (%+v), want 2", len(repEmpty.Rows), repEmpty.Rows)
	}
	rowByAgentCLI(t, repEmpty, "pi-mine", "pi")
	rowByAgentCLI(t, repEmpty, "claude-default", "claude")
}

func TestCosts_R1_AC2_SymlinkDiscoveryAndDedup(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	// Resolve root itself so macOS /var -> /private/var does not obscure our explicit symlink.
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	realFactory := filepath.Join(root, "real-factory")
	linkFactory := filepath.Join(root, "link-factory")
	if err := os.MkdirAll(realFactory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realFactory, linkFactory); err != nil {
		t.Fatalf("symlink factory: %v", err)
	}

	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	// One pi session under link path, one under real path: both must be included.
	writeFile(t, filepath.Join(piBase, encodePi(linkFactory), "p-link.jsonl"),
		`{"type":"session_info","name":"pi-both"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":1.0}},"content":[]}}`+"\n")
	writeFile(t, filepath.Join(piBase, encodePi(realFactory), "p-real.jsonl"),
		`{"type":"session_info","name":"pi-both"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T11:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":2000,"cost":{"total":2.0}},"content":[]}}`+"\n")

	// One Claude session in real path + symlink to the exact same file in link path: must be counted once.
	realClaudeFile := filepath.Join(claudeBase, encodeClaude(realFactory), "c-same.jsonl")
	linkClaudeFile := filepath.Join(claudeBase, encodeClaude(linkFactory), "c-same-link.jsonl")
	writeFile(t, realClaudeFile,
		`{"type":"agent-name","agentName":"claude-dedup"}`+"\n"+
			`{"type":"assistant","timestamp":"2026-11-20T12:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":500},"content":[]}}`+"\n"+
			`{"type":"cost-state","totalCostUSD":0.75}`+"\n")
	if err := os.MkdirAll(filepath.Dir(linkClaudeFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realClaudeFile, linkClaudeFile); err != nil {
		t.Fatalf("symlink session file: %v", err)
	}

	rep, err := costs.Read(costs.Options{
		TargetDir:         linkFactory,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}

	piRow := rowByAgentCLI(t, rep, "pi-both", "pi")
	if piRow.Sessions != 2 || piRow.Responses != 2 || piRow.Output != 3000 {
		t.Fatalf("pi row mismatch: %+v", piRow)
	}
	assertNear(t, "pi cost", piRow.Cost, 3.0)

	claudeRow := rowByAgentCLI(t, rep, "claude-dedup", "claude")
	if claudeRow.Sessions != 1 || claudeRow.Responses != 1 || claudeRow.Output != 500 {
		t.Fatalf("claude dedup row mismatch (duplicate symlink counted twice?): %+v", claudeRow)
	}
	assertNear(t, "claude cost", claudeRow.Cost, 0.75)

	// Multi-segment non-existent target path under a symlinked parent: prefix-walk EvalSymlinks must
	// re-append missing segments in exact order (kills reversed tail assembly in evalSymlinksPrefix).
	removedUnderLink := filepath.Join(linkFactory, "removed-parent", "removed-round")
	removedUnderReal := filepath.Join(realFactory, "removed-parent", "removed-round")
	writeFile(t, filepath.Join(piBase, encodePi(removedUnderReal), "p-gone.jsonl"),
		`{"type":"session_info","name":"ghost-agent"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T13:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":400,"cost":{"total":0.25}},"content":[]}}`+"\n")

	repMissing, err := costs.Read(costs.Options{
		TargetDir:         removedUnderLink,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatalf("Read on missing leaf under symlinked parent failed: %v", err)
	}
	ghost := rowByAgentCLI(t, repMissing, "ghost-agent", "pi")
	if ghost.Sessions != 1 || ghost.Output != 400 {
		t.Fatalf("ghost-agent mismatch: %+v", ghost)
	}
}

func TestCosts_R1_AC3_LongClaudePrefixLiteralBrackets(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	// Target path containing '[' and ']' whose encoded Claude folder name exceeds 200 chars.
	target := filepath.Join(root, strings.Repeat("segment[1]-", 22)+"factory")
	encoded := encodeClaude(target)
	if len(encoded) <= 200 {
		t.Fatalf("expected len(encoded) > 200, got %d", len(encoded))
	}
	prefix := encoded[:200]

	// ClaudeProjectsDir ALSO contains '[' and ']' to kill filepath.Glob mutations, and holds
	// two matching subfolders plus one non-matching sibling to kill single-match truncation.
	claudeBase := filepath.Join(root, "projects[1]")
	piBase := filepath.Join(root, "pi-empty")

	writeFile(t, filepath.Join(claudeBase, prefix+"-hash1", "s1.jsonl"),
		`{"type":"agent-name","agentName":"agent-hash1"}`+"\n"+
			`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":1100},"content":[]}}`+"\n"+
			`{"type":"cost-state","totalCostUSD":1.0}`+"\n")
	writeFile(t, filepath.Join(claudeBase, prefix+"-hash2", "s2.jsonl"),
		`{"type":"agent-name","agentName":"agent-hash2"}`+"\n"+
			`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m2","model":"claude-big","usage":{"output_tokens":2200},"content":[]}}`+"\n"+
			`{"type":"cost-state","totalCostUSD":2.0}`+"\n")
	writeFile(t, filepath.Join(claudeBase, prefix[:199]+"X-other", "s3.jsonl"),
		`{"type":"agent-name","agentName":"agent-sibling"}`+"\n"+
			`{"type":"assistant","timestamp":"2026-11-20T12:00:00.000Z","message":{"id":"m3","model":"claude-big","usage":{"output_tokens":9999},"content":[]}}`+"\n")

	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if len(rep.Rows) != 2 {
		t.Fatalf("got %d rows (%+v), want exactly 2 (hash1 + hash2, excluding sibling)", len(rep.Rows), rep.Rows)
	}
	r1 := rowByAgentCLI(t, rep, "agent-hash1", "claude")
	r2 := rowByAgentCLI(t, rep, "agent-hash2", "claude")
	if r1.Output != 1100 || r2.Output != 2200 {
		t.Fatalf("unexpected outputs: r1=%+v r2=%+v", r1, r2)
	}
}

func TestCosts_R1_AC6_UnreadableAndMalformedSkipped(t *testing.T) {
	t.Parallel()

	// Part A: unreadable session folder (regular file causing ENOTDIR for every UID) beside valid Claude folder.
	t.Run("unreadable_folder_enotdir", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		target := filepath.Join(root, "factory")
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatal(err)
		}
		piBase := filepath.Join(root, "pi")
		claudeBase := filepath.Join(root, "claude")

		// Regular file at the exact pi session folder path -> ENOTDIR for every UID including root.
		writeFile(t, filepath.Join(piBase, encodePi(target)), "not a directory")
		writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "ok.jsonl"),
			`{"type":"agent-name","agentName":"claude-ok"}`+"\n"+
				`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":500},"content":[]}}`+"\n")

		rep, err := costs.Read(costs.Options{
			TargetDir:         target,
			PiSessionsDir:     piBase,
			ClaudeProjectsDir: claudeBase,
		})
		if err != nil {
			t.Fatalf("expected readable Claude session despite ENOTDIR pi folder, got err: %v", err)
		}
		r := rowByAgentCLI(t, rep, "claude-ok", "claude")
		if r.Responses != 1 || r.Output != 500 {
			t.Fatalf("unexpected row: %+v", r)
		}
	})

	// Part B: 0o000 session folder when running as non-root.
	t.Run("unreadable_folder_chmod000", func(t *testing.T) {
		t.Parallel()
		if os.Geteuid() == 0 {
			t.Skip("chmod 000 is bypassed by root")
		}
		root := t.TempDir()
		target := filepath.Join(root, "factory")
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatal(err)
		}
		piBase := filepath.Join(root, "pi")
		claudeBase := filepath.Join(root, "claude")

		lockedPiDir := filepath.Join(piBase, encodePi(target))
		if err := os.MkdirAll(lockedPiDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(lockedPiDir, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(lockedPiDir, 0o755) })

		writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "ok.jsonl"),
			`{"type":"agent-name","agentName":"claude-ok"}`+"\n"+
				`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":600},"content":[]}}`+"\n")

		rep, err := costs.Read(costs.Options{
			TargetDir:         target,
			PiSessionsDir:     piBase,
			ClaudeProjectsDir: claudeBase,
		})
		if err != nil {
			t.Fatalf("expected readable Claude session despite 000 pi folder, got err: %v", err)
		}
		if got := rowByAgentCLI(t, rep, "claude-ok", "claude").Output; got != 600 {
			t.Fatalf("output=%d, want 600", got)
		}
	})

	// Part C: unreadable session files (bad.jsonl dir for all UIDs + 0o000 file for non-root)
	// and malformed/non-object JSON lines inside a valid session file.
	t.Run("unreadable_files_and_malformed_lines", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		target := filepath.Join(root, "factory")
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatal(err)
		}
		piBase := filepath.Join(root, "pi")
		claudeBase := filepath.Join(root, "claude")
		piDir := filepath.Join(piBase, encodePi(target))

		// Directory named bad.jsonl fails Read for every UID.
		if err := os.MkdirAll(filepath.Join(piDir, "bad.jsonl"), 0o755); err != nil {
			t.Fatal(err)
		}
		if os.Geteuid() != 0 {
			noPerm := filepath.Join(piDir, "no-perm.jsonl")
			writeFile(t, noPerm, `{"type":"session_info","name":"blocked"}`+"\n")
			if err := os.Chmod(noPerm, 0o000); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(noPerm, 0o644) })
		}

		// Valid file containing invalid JSON, a JSON array, a JSON scalar, and valid lines.
		writeFile(t, filepath.Join(piDir, "good.jsonl"), strings.Join([]string{
			`not valid json at all`,
			`[1, 2, 3]`,
			`"just a string"`,
			`42`,
			`{"type":"session_info","name":"resilient-pi"}`,
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":700,"cost":{"total":0.7}},"content":[]}}`,
			`{truncated`,
		}, "\n")+"\n")

		rep, err := costs.Read(costs.Options{
			TargetDir:         target,
			PiSessionsDir:     piBase,
			ClaudeProjectsDir: claudeBase,
		})
		if err != nil {
			t.Fatalf("Read failed on resilient fixture: %v", err)
		}
		if len(rep.Rows) != 1 {
			t.Fatalf("got %d rows, want 1: %+v", len(rep.Rows), rep.Rows)
		}
		r := rowByAgentCLI(t, rep, "resilient-pi", "pi")
		if r.Sessions != 1 || r.Responses != 1 || r.Output != 700 {
			t.Fatalf("unexpected row: %+v", r)
		}
		assertNear(t, "cost", r.Cost, 0.7)
	})
}

func TestCosts_R2_AC1_PiUsageReading(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	// Epoch ms for 2026-11-20T12:30:00Z (used on msg 3 with NO outer line timestamp).
	msg3Time := time.Date(2026, 11, 20, 12, 30, 0, 0, time.UTC)
	// Earlier bogus inner timestamp on msg 1 (2025-01-01T00:00:00Z) must be overridden by outer line timestamp.
	msg1InnerWrong := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()

	writeFile(t, filepath.Join(piBase, encodePi(target), "2026-11-20_p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"pi-worker"}`,
		`{"type":"message","timestamp":"2026-11-20T09:59:00.000Z","message":{"role":"user","content":[]}}`,
		// Msg 1 BEFORE model_change: missing model -> "-", outer timestamp overrides inner message.timestamp.
		`{"type":"message","timestamp":"2026-11-20T10:05:00.000Z","message":{"role":"assistant","timestamp":` + strconv.FormatInt(msg1InnerWrong, 10) + `,"usage":{"input":10000,"output":100000,"cacheRead":200000,"cacheWrite":50000,"cost":{"total":0.5}},"content":[{"type":"text"}]}}`,
		`{"type":"model_change","modelId":"big","timestamp":"2026-11-20T10:06:00.000Z"}`,
		// Msg 2 AFTER model_change: inherits "big", object cost.total, 1 toolCall.
		`{"type":"message","timestamp":"2026-11-20T10:15:00.000Z","message":{"role":"assistant","usage":{"input":20000,"output":400000,"cacheRead":300000,"cacheWrite":150000,"cost":{"total":1.5}},"content":[{"type":"toolCall"},{"type":"text"}]}}`,
		`{"type":"compaction","timestamp":"2026-11-20T11:00:00.000Z"}`,
		// Msg 3: per-message model override, numeric cost (not object), 2 toolCalls, NO outer timestamp -> epoch-ms fallback.
		`{"type":"message","message":{"role":"assistant","model":"override-m","timestamp":` + strconv.FormatInt(msg3Time.UnixMilli(), 10) + `,"usage":{"input":30000,"output":500000,"cacheRead":500000,"cacheWrite":0,"cost":2.5},"content":[{"type":"toolCall"},{"type":"toolCall"}]}}`,
	}, "\n")+"\n")

	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	r := rowByAgentCLI(t, rep, "pi-worker", "pi")
	if r.Sessions != 1 || r.Responses != 3 || r.Tools != 3 || r.Compactions != 1 {
		t.Fatalf("counts mismatch: %+v", r)
	}
	if r.Output != 1_000_000 || r.CacheWrite != 200_000 || r.CacheRead != 1_000_000 || r.Input != 60_000 {
		t.Fatalf("tokens mismatch: %+v", r)
	}
	if r.Models["-"] != 1 || r.Models["big"] != 1 || r.Models["override-m"] != 1 || len(r.Models) != 3 {
		t.Fatalf("models mismatch: %+v", r.Models)
	}
	if r.First == nil || !r.First.Equal(time.Date(2026, 11, 20, 10, 5, 0, 0, time.UTC)) {
		t.Fatalf("First=%v, want 2026-11-20T10:05:00Z", r.First)
	}
	if r.Last == nil || !r.Last.Equal(msg3Time) {
		t.Fatalf("Last=%v, want %v", r.Last, msg3Time)
	}
	if r.Costed != 1 {
		t.Fatalf("Costed=%d, want 1", r.Costed)
	}
	assertNear(t, "cost", r.Cost, 4.5)

	var out bytes.Buffer
	if err := costs.Format(&out, rep, time.UTC); err != nil {
		t.Fatal(err)
	}
	wantRow := "| pi-worker | pi | -, big, override-m | 1 | 2026-11-20 10:05 | 2026-11-20 12:30 | 3 | 3 | 1.00M | 0.20M | 1.00M | 0.06M | 1 | 4.50 |"
	if !strings.Contains(out.String(), wantRow) {
		t.Fatalf("formatted table missing expected row:\nwant: %s\ngot:\n%s", wantRow, out.String())
	}
}

func TestCosts_R2_AC2_ClaudeUsageAndDedup(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "s1.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"t-reviewer","sessionId":"s1"}`,
		// 2-line response sharing message.id "m1" (text on line 1, tool_use on line 2).
		`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"input_tokens":10000,"output_tokens":300000,"cache_creation_input_tokens":400000,"cache_read_input_tokens":9000000},"content":[{"type":"text","text":"x"}]}}`,
		`{"type":"assistant","timestamp":"2026-11-20T11:00:01.000Z","message":{"id":"m1","model":"claude-big","usage":{"input_tokens":10000,"output_tokens":300000,"cache_creation_input_tokens":400000,"cache_read_input_tokens":9000000},"content":[{"type":"tool_use","name":"Bash"}]}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-11-20T11:30:00.000Z"}`,
		// m2 with two tool_use blocks.
		`{"type":"assistant","timestamp":"2026-11-20T12:00:00.000Z","message":{"id":"m2","model":"claude-big","usage":{"input_tokens":5000,"output_tokens":200000,"cache_creation_input_tokens":100000,"cache_read_input_tokens":1000000},"content":[{"type":"tool_use","name":"Read"},{"type":"tool_use","name":"Bash"}]}}`,
		// TWO distinct assistant lines without message.id (one omitted, one null) -> both must count.
		`{"type":"assistant","timestamp":"2026-11-20T12:10:00.000Z","message":{"model":"claude-big","usage":{"input_tokens":1000,"output_tokens":50000,"cache_creation_input_tokens":0,"cache_read_input_tokens":0},"content":[]}}`,
		`{"type":"assistant","timestamp":"2026-11-20T12:20:00.000Z","message":{"id":null,"model":"claude-big","usage":{"input_tokens":2000,"output_tokens":60000,"cache_creation_input_tokens":0,"cache_read_input_tokens":0},"content":[]}}`,
		// Synthetic assistant line -> must be skipped completely (tokens, tools, responses, model).
		`{"type":"assistant","timestamp":"2026-11-20T12:30:00.000Z","message":{"id":"m0","model":"<synthetic>","usage":{"input_tokens":999999,"output_tokens":999999},"content":[{"type":"tool_use","name":"Fake"}]}}`,
	}, "\n")+"\n")

	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	r := rowByAgentCLI(t, rep, "t-reviewer", "claude")
	if r.Responses != 4 || r.Tools != 3 || r.Compactions != 1 {
		t.Fatalf("counts mismatch (want responses=4, tools=3, compactions=1): %+v", r)
	}
	if r.Output != 610_000 || r.CacheWrite != 500_000 || r.CacheRead != 10_000_000 || r.Input != 18_000 {
		t.Fatalf("tokens mismatch: %+v", r)
	}
	if _, hasSynth := r.Models["<synthetic>"]; hasSynth {
		t.Fatalf("<synthetic> model must be excluded: %+v", r.Models)
	}
	if r.Models["claude-big"] != 4 {
		t.Fatalf("models mismatch: %+v", r.Models)
	}
}

func TestCosts_R2_AC3_ClaudeSubagentsFolded(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")
	claudeDir := filepath.Join(claudeBase, encodeClaude(target))

	// Main file uses message.id "m1", agentName "t-reviewer", cost-state 4.0.
	writeFile(t, filepath.Join(claudeDir, "s1.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"t-reviewer","sessionId":"s1"}`,
		`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"input_tokens":10000,"output_tokens":300000,"cache_creation_input_tokens":0,"cache_read_input_tokens":1000000},"content":[{"type":"tool_use","name":"Read"}]}}`,
		`{"type":"cost-state","sessionId":"s1","totalCostUSD":4.0}`,
	}, "\n")+"\n")

	// Sub-agent REUSES message.id "m1" (proving per-file dedup), adds tool_use + compact_boundary,
	// and has its own agentName and cost-state (both must be ignored).
	writeFile(t, filepath.Join(claudeDir, "s1", "subagents", "agent-a1.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"sub-should-be-ignored"}`,
		`{"type":"assistant","timestamp":"2026-11-20T12:00:00.000Z","isSidechain":true,"message":{"id":"m1","model":"claude-small","usage":{"input_tokens":5000,"output_tokens":50000,"cache_creation_input_tokens":1000,"cache_read_input_tokens":100000},"content":[{"type":"tool_use","name":"Grep"}]}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-11-20T12:05:00.000Z"}`,
		`{"type":"cost-state","sessionId":"s1","totalCostUSD":99.0}`,
	}, "\n")+"\n")

	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if len(rep.Rows) != 1 {
		t.Fatalf("got %d rows, want 1: %+v", len(rep.Rows), rep.Rows)
	}
	r := rowByAgentCLI(t, rep, "t-reviewer", "claude")
	if r.Sessions != 1 || r.Responses != 2 || r.Tools != 2 || r.Compactions != 1 {
		t.Fatalf("subagent folding counts mismatch: %+v", r)
	}
	if r.Output != 350_000 || r.CacheWrite != 1_000 || r.CacheRead != 1_100_000 || r.Input != 15_000 {
		t.Fatalf("subagent folding tokens mismatch: %+v", r)
	}
	if r.Models["claude-big"] != 1 || r.Models["claude-small"] != 1 {
		t.Fatalf("models mismatch: %+v", r.Models)
	}
	if r.Costed != 1 {
		t.Fatalf("Costed=%d, want 1", r.Costed)
	}
	assertNear(t, "parent cost only (ignore subagent cost-state)", r.Cost, 4.0)
}

func TestCosts_R2_AC4_AgentNameAttribution(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	writeFile(t, filepath.Join(piBase, encodePi(target), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"initial-name"}`,
		`{"type":"session_info","name":"final-pi-name"}`,
		`{"type":"session_info","name":""}`,
		`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":0.5}},"content":[]}}`,
	}, "\n")+"\n")

	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "c1.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"first-claude"}`,
		`{"type":"agent-name","agentName":"t-reviewer"}`,
		`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":500},"content":[]}}`,
	}, "\n")+"\n")

	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if len(rep.Rows) != 2 {
		t.Fatalf("got %d rows, want 2: %+v", len(rep.Rows), rep.Rows)
	}
	rowByAgentCLI(t, rep, "final-pi-name", "pi")
	rowByAgentCLI(t, rep, "t-reviewer", "claude")
}

func TestCosts_R2_AC5_UnnamedSessionFallback(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	writeFile(t, filepath.Join(piBase, encodePi(target), "2026-11-20T10-00-00_abc.jsonl"),
		`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":0.1}},"content":[]}}`+"\n")
	writeFile(t, filepath.Join(piBase, encodePi(target), "short.jsonl"),
		`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":900,"cost":{"total":0.1}},"content":[]}}`+"\n")
	writeFile(t, filepath.Join(piBase, encodePi(target), "ééééééééééééééééééé-tail.jsonl"),
		`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":800,"cost":{"total":0.1}},"content":[]}}`+"\n")
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "feedc0de-1111-2222-3333-444455556666.jsonl"),
		`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":500},"content":[]}}`+"\n")
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "a.jsonl"),
		`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m2","model":"claude-big","usage":{"output_tokens":400},"content":[]}}`+"\n")
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "éééééééé-1234.jsonl"),
		`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m3","model":"claude-big","usage":{"output_tokens":300},"content":[]}}`+"\n")

	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	rowByAgentCLI(t, rep, "2026-11-20T10-00-00", "pi")
	rowByAgentCLI(t, rep, "short.jsonl", "pi")
	rowByAgentCLI(t, rep, "ééééééééééééééééééé", "pi")
	rowByAgentCLI(t, rep, "feedc0de", "claude")
	rowByAgentCLI(t, rep, "a.jsonl", "claude")
	rowByAgentCLI(t, rep, "éééééééé", "claude")
}

func TestCosts_R2_AC6_ZeroResponseSessionExcluded(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	// Claude session with only user message, compaction, and cost-state (0 responses).
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "empty-claude.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"zero-claude"}`,
		`{"type":"user","timestamp":"2026-11-20T12:00:00.000Z","message":{"role":"user","content":"hi"}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-11-20T12:05:00.000Z"}`,
		`{"type":"cost-state","totalCostUSD":9.99}`,
	}, "\n")+"\n")

	// Pi session with response before --since + compaction after --since (0 counted responses).
	writeFile(t, filepath.Join(piBase, encodePi(target), "old-pi.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"old-pi"}`,
		`{"type":"message","timestamp":"2026-11-20T09:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":500,"cost":{"total":1.0}},"content":[]}}`,
		`{"type":"compaction","timestamp":"2026-11-20T13:00:00.000Z"}`,
	}, "\n")+"\n")

	// One included pi session after --since.
	writeFile(t, filepath.Join(piBase, encodePi(target), "active-pi.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"active-pi"}`,
		`{"type":"message","timestamp":"2026-11-20T14:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":0.5}},"content":[]}}`,
	}, "\n")+"\n")

	since := time.Date(2026, 11, 20, 11, 0, 0, 0, time.UTC)
	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
		Since:             &since,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if len(rep.Rows) != 1 {
		t.Fatalf("expected only 1 row, got %+v", rep.Rows)
	}
	if rep.Total.Sessions != 1 || rep.Total.Compactions != 0 || rep.Total.Costed != 1 {
		t.Fatalf("excluded sessions leaked into Total: %+v", rep.Total)
	}
	assertNear(t, "total cost", rep.Total.Cost, 0.5)
}

func TestCosts_R2_AC7_ClaudeCostStateLastNumeric(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	// Two numeric cost-state lines -> uses the later value (3.75).
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "closed.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"claude-closed"}`,
		`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":2000},"content":[]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
		`{"type":"cost-state","totalCostUSD":3.75}`,
	}, "\n")+"\n")

	// Boolean totalCostUSD must be rejected (unknown cost, not 1.00).
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "bool-cost.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"claude-bool"}`,
		`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":1000},"content":[]}}`,
		`{"type":"cost-state","totalCostUSD":true}`,
	}, "\n")+"\n")

	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	closed := rowByAgentCLI(t, rep, "claude-closed", "claude")
	if closed.Costed != 1 {
		t.Fatalf("closed Costed=%d, want 1", closed.Costed)
	}
	assertNear(t, "closed cost", closed.Cost, 3.75)

	boolRow := rowByAgentCLI(t, rep, "claude-bool", "claude")
	if boolRow.Costed != 0 {
		t.Fatalf("boolean totalCostUSD must be ignored (Costed=%d, Cost=%.2f)", boolRow.Costed, boolRow.Cost)
	}
}

func TestCosts_R2_AC8_UnknownClaudeVsZeroPiCost(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	// Open Claude session alone -> "?"
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "open-alone.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"claude-open"}`,
		`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":1000},"content":[]}}`,
	}, "\n")+"\n")

	// Paired closed (4.00) + open Claude sessions for one agent -> "4.00 +"
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "pair-closed.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"claude-pair"}`,
		`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":3000},"content":[]}}`,
		`{"type":"cost-state","totalCostUSD":4.0}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "pair-open.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"claude-pair"}`,
		`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m2","model":"claude-big","usage":{"output_tokens":2000},"content":[]}}`,
	}, "\n")+"\n")

	// Pi session with omitted usage.cost -> still costed as "0.00".
	writeFile(t, filepath.Join(piBase, encodePi(target), "zero-pi.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"pi-zero"}`,
		`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":500},"content":[]}}`,
	}, "\n")+"\n")

	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}

	var out bytes.Buffer
	if err := costs.Format(&out, rep, time.UTC); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{
		"| claude-pair | claude | claude-big | 2 | 2026-11-20 10:00 | 2026-11-20 11:00 | 2 | 0 | 5.0K | 0.0K | 0.0K | 0.0K | 0 | 4.00 + |",
		"| claude-open | claude | claude-big | 1 | 2026-11-20 10:00 | 2026-11-20 10:00 | 1 | 0 | 1.0K | 0.0K | 0.0K | 0.0K | 0 | ? |",
		"| pi-zero | pi | big | 1 | 2026-11-20 10:00 | 2026-11-20 10:00 | 1 | 0 | 0.5K | 0.0K | 0.0K | 0.0K | 0 | 0.00 |",
		"| Total | | | 4 | 2026-11-20 10:00 | 2026-11-20 11:00 | 4 | 0 | 6.5K | 0.0K | 0.0K | 0.0K | 0 | 4.00 + |",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing row:\nwant: %s\ngot:\n%s", want, text)
		}
	}
}

func TestCosts_R3_AC1_SinceBoundaryAndExclusions(t *testing.T) {
	t.Parallel()

	// Verify ParseSince interprets time in the injected zone.
	cet := time.FixedZone("CET", 3600)
	parsedCET, err := costs.ParseSince("2026-11-20 13:30", cet)
	if err != nil {
		t.Fatalf("ParseSince CET failed: %v", err)
	}
	parsedUTC, err := costs.ParseSince("2026-11-20 12:30", time.UTC)
	if err != nil {
		t.Fatalf("ParseSince UTC failed: %v", err)
	}
	if !parsedCET.Equal(parsedUTC) {
		t.Fatalf("CET 13:30 (%v) != UTC 12:30 (%v)", parsedCET, parsedUTC)
	}
	// nil zone defaults to view.MachineZone() without panicking.
	parsedNilZone, err := costs.ParseSince("2026-11-20 12:30", nil)
	if err != nil {
		t.Fatalf("ParseSince(nil) failed: %v", err)
	}
	wantNilZone, _ := costs.ParseSince("2026-11-20 12:30", view.MachineZone())
	if !parsedNilZone.Equal(wantNilZone) {
		t.Fatalf("ParseSince(nil) = %v, want %v", parsedNilZone, wantNilZone)
	}

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	// Pi session with responses and compactions before, at exact cutoff, after, and with invalid/missing timestamps.
	writeFile(t, filepath.Join(piBase, encodePi(target), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"pi-window"}`,
		`{"type":"compaction","timestamp":"2026-11-20T12:29:59.000Z"}`,
		`{"type":"message","timestamp":"2026-11-20T12:29:59.000Z","message":{"role":"assistant","model":"big","usage":{"output":100,"cost":{"total":1.0}},"content":[]}}`,
		`{"type":"message","timestamp":"not-a-timestamp","message":{"role":"assistant","model":"big","usage":{"output":200,"cost":{"total":2.0}},"content":[]}}`,
		`{"type":"message","message":{"role":"assistant","model":"big","usage":{"output":300,"cost":{"total":3.0}},"content":[]}}`,
		`{"type":"compaction","timestamp":"2026-11-20T12:30:00.000Z"}`,
		`{"type":"message","timestamp":"2026-11-20T12:30:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":400,"cost":{"total":0.4}},"content":[]}}`,
		`{"type":"message","timestamp":"2026-11-20T12:35:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":600,"cost":{"total":0.6}},"content":[]}}`,
	}, "\n")+"\n")

	// Session with only responses earlier than --since -> must be excluded entirely.
	writeFile(t, filepath.Join(piBase, encodePi(target), "p-old.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"pi-expired"}`,
		`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":9000,"cost":{"total":9.0}},"content":[]}}`,
	}, "\n")+"\n")

	// Claude session with compactions and responses before/at/after/invalid.
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "c1.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"claude-window"}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-11-20T12:29:59.000Z"}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-11-20T12:30:00.000Z"}`,
		`{"type":"assistant","timestamp":"bad-ts","message":{"id":"m0","model":"claude-big","usage":{"output_tokens":777},"content":[]}}`,
		`{"type":"assistant","timestamp":"2026-11-20T12:30:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":500},"content":[]}}`,
	}, "\n")+"\n")

	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
		Since:             &parsedCET,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if len(rep.Rows) != 2 {
		t.Fatalf("got %d rows (%+v), want 2 (pi-expired dropped)", len(rep.Rows), rep.Rows)
	}
	piRow := rowByAgentCLI(t, rep, "pi-window", "pi")
	if piRow.Responses != 2 || piRow.Output != 1000 || piRow.Compactions != 1 {
		t.Fatalf("piRow mismatch: %+v", piRow)
	}
	assertNear(t, "piRow cost", piRow.Cost, 1.0)

	cRow := rowByAgentCLI(t, rep, "claude-window", "claude")
	if cRow.Responses != 1 || cRow.Output != 500 || cRow.Compactions != 1 {
		t.Fatalf("cRow mismatch: %+v", cRow)
	}
}

func TestCosts_R3_AC2_PiSinceSumsPostCutoffCost(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	writeFile(t, filepath.Join(piBase, encodePi(target), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"pi-mid"}`,
		`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":1.50}},"content":[]}}`,
		`{"type":"message","timestamp":"2026-11-20T12:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":2000,"cost":{"total":0.75}},"content":[]}}`,
		`{"type":"message","timestamp":"2026-11-20T13:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":3000,"cost":1.25},"content":[]}}`,
	}, "\n")+"\n")

	since, err := costs.ParseSince("2026-11-20 12:00", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
		Since:             &since,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	r := rowByAgentCLI(t, rep, "pi-mid", "pi")
	if r.Responses != 2 || r.Output != 5000 || r.Costed != 1 {
		t.Fatalf("unexpected row: %+v", r)
	}
	assertNear(t, "post-since pi cost", r.Cost, 2.00)
}

func TestCosts_R3_AC3_ClaudeClosedStartedAtOrAfterSince(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")
	claudeDir := filepath.Join(claudeBase, encodeClaude(target))

	writeFile(t, filepath.Join(claudeDir, "s1.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"claude-fresh"}`,
		`{"type":"assistant","timestamp":"2026-11-20T12:30:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":4000},"content":[]}}`,
		`{"type":"cost-state","totalCostUSD":3.50}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(claudeDir, "s1", "subagents", "agent-a1.jsonl"), strings.Join([]string{
		`{"type":"assistant","timestamp":"2026-11-20T12:35:00.000Z","isSidechain":true,"message":{"id":"m2","model":"claude-small","usage":{"output_tokens":1000},"content":[]}}`,
	}, "\n")+"\n")

	since, err := costs.ParseSince("2026-11-20 12:30", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
		Since:             &since,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	r := rowByAgentCLI(t, rep, "claude-fresh", "claude")
	if r.Sessions != 1 || r.Costed != 1 || r.Output != 5000 {
		t.Fatalf("unexpected row: %+v", r)
	}
	assertNear(t, "closed session started >= since", r.Cost, 3.50)

	var out bytes.Buffer
	if err := costs.Format(&out, rep, time.UTC); err != nil {
		t.Fatal(err)
	}
	wantRow := "| claude-fresh | claude | claude-big, claude-small | 1 | 2026-11-20 12:30 | 2026-11-20 12:35 | 2 | 0 | 5.0K | 0.0K | 0.0K | 0.0K | 0 | 3.50 |"
	if !strings.Contains(out.String(), wantRow) {
		t.Fatalf("missing expected row:\nwant: %s\ngot:\n%s", wantRow, out.String())
	}
}

func TestCosts_R3_AC4_ClaudeStartedBeforeSinceUnknownCost(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")
	claudeDir := filepath.Join(claudeBase, encodeClaude(target))

	// Case 1: closed Claude session whose main file started before --since, with a response after --since.
	writeFile(t, filepath.Join(claudeDir, "main-early.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"main-early"}`,
		`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":300000},"content":[]}}`,
		`{"type":"assistant","timestamp":"2026-11-20T13:00:00.000Z","message":{"id":"m2","model":"claude-big","usage":{"output_tokens":700000},"content":[]}}`,
		`{"type":"cost-state","totalCostUSD":4.00}`,
	}, "\n")+"\n")

	// Case 2: closed Claude session whose main-file responses are ALL >= --since, while its sub-agent
	// has a response BEFORE --since (kills computing Started from main file alone).
	writeFile(t, filepath.Join(claudeDir, "sub-early.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"sub-early"}`,
		`{"type":"assistant","timestamp":"2026-11-20T13:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":400000},"content":[]}}`,
		`{"type":"cost-state","totalCostUSD":5.00}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(claudeDir, "sub-early", "subagents", "agent-a1.jsonl"), strings.Join([]string{
		`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","isSidechain":true,"message":{"id":"ms1","model":"claude-small","usage":{"output_tokens":50000},"content":[]}}`,
	}, "\n")+"\n")

	since, err := costs.ParseSince("2026-11-20 12:30", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
		Since:             &since,
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}

	rMain := rowByAgentCLI(t, rep, "main-early", "claude")
	if rMain.Responses != 1 || rMain.Output != 700_000 || rMain.Costed != 0 {
		t.Fatalf("main-early mismatch (cost must be unknown): %+v", rMain)
	}

	rSub := rowByAgentCLI(t, rep, "sub-early", "claude")
	if rSub.Responses != 1 || rSub.Output != 400_000 || rSub.Costed != 0 {
		t.Fatalf("sub-early mismatch (subagent pre-since response must make cost unknown): %+v", rSub)
	}

	var out bytes.Buffer
	if err := costs.Format(&out, rep, time.UTC); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"| main-early | claude | claude-big | 1 | 2026-11-20 13:00 | 2026-11-20 13:00 | 1 | 0 | 0.70M | 0.00M | 0.00M | 0.00M | 0 | ? |",
		"| sub-early | claude | claude-big | 1 | 2026-11-20 13:00 | 2026-11-20 13:00 | 1 | 0 | 0.40M | 0.00M | 0.00M | 0.00M | 0 | ? |",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing row:\nwant: %s\ngot:\n%s", want, out.String())
		}
	}
}

func TestCosts_R4_AC1_FullTableParityAndTieBreaks(t *testing.T) {
	t.Parallel()

	t.Run("mixed_parity_fixture", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		target := filepath.Join(root, "round.1", "factory")
		piBase := filepath.Join(root, "pi")
		claudeBase := filepath.Join(root, "claude")
		piDir := filepath.Join(piBase, encodePi(target))
		claudeDir := filepath.Join(claudeBase, encodeClaude(target))

		// Exact fixture from tests/session-costs.test.sh.
		writeFile(t, filepath.Join(piDir, "2026-11-20_p1.jsonl"), strings.Join([]string{
			`{"type":"session","id":"p1","timestamp":"2026-11-20T10:00:00.000Z","cwd":"/factory"}`,
			`{"type":"session_info","name":"t-implementer"}`,
			`{"type":"model_change","modelId":"big","timestamp":"2026-11-20T10:00:01.000Z"}`,
			`{"type":"message","timestamp":"2026-11-20T10:04:00.000Z","message":{"role":"user","content":[]}}`,
			`{"type":"message","timestamp":"2026-11-20T10:05:00.000Z","message":{"role":"assistant","usage":{"input":100000,"output":1000000,"cacheRead":5000000,"cacheWrite":200000,"cost":{"total":1.5}},"content":[{"type":"toolCall"},{"type":"text"}]}}`,
			`{"type":"compaction","timestamp":"2026-11-20T11:00:00.000Z"}`,
			`{"type":"message","timestamp":"2026-11-20T12:00:00.000Z","message":{"role":"assistant","usage":{"input":50000,"output":2000000,"cacheRead":0,"cacheWrite":0,"cost":{"total":2.5}},"content":[{"type":"toolCall"},{"type":"toolCall"}]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(piDir, "2026-11-21_p2.jsonl"), strings.Join([]string{
			`{"type":"session","id":"p2","timestamp":"2026-11-21T08:59:00.000Z","cwd":"/factory"}`,
			`{"type":"session_info","name":"t-implementer"}`,
			`{"type":"model_change","modelId":"big","timestamp":"2026-11-21T08:59:01.000Z"}`,
			`{"type":"message","timestamp":"2026-11-21T09:00:00.000Z","message":{"role":"assistant","usage":{"input":0,"output":500000,"cacheRead":1000000,"cacheWrite":0,"cost":{"total":0.25}},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "s1.jsonl"), strings.Join([]string{
			`{"type":"agent-name","agentName":"t-reviewer","sessionId":"s1"}`,
			`{"type":"user","timestamp":"2026-11-20T10:59:00.000Z","message":{"role":"user","content":"go"}}`,
			`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"input_tokens":10000,"output_tokens":300000,"cache_creation_input_tokens":400000,"cache_read_input_tokens":9000000},"content":[{"type":"text","text":"x"}]}}`,
			`{"type":"assistant","timestamp":"2026-11-20T11:00:01.000Z","message":{"id":"m1","model":"claude-big","usage":{"input_tokens":10000,"output_tokens":300000,"cache_creation_input_tokens":400000,"cache_read_input_tokens":9000000},"content":[{"type":"tool_use","name":"Bash"}]}}`,
			`{"type":"system","subtype":"compact_boundary","timestamp":"2026-11-20T11:30:00.000Z"}`,
			`{"type":"assistant","timestamp":"2026-11-20T13:00:00.000Z","message":{"id":"m2","model":"claude-big","usage":{"input_tokens":10000,"output_tokens":700000,"cache_creation_input_tokens":0,"cache_read_input_tokens":1000000},"content":[{"type":"tool_use","name":"Read"},{"type":"tool_use","name":"Bash"}]}}`,
			`{"type":"assistant","timestamp":"2026-11-20T13:05:00.000Z","message":{"id":"m0","model":"<synthetic>","usage":{"input_tokens":0,"output_tokens":0},"content":[{"type":"text","text":"limit"}]}}`,
			`{"type":"cost-state","sessionId":"s1","totalCostUSD":4.0}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "s1", "subagents", "agent-a1.jsonl"),
			`{"type":"assistant","timestamp":"2026-11-20T12:00:00.000Z","isSidechain":true,"message":{"id":"m9","model":"claude-small","usage":{"input_tokens":0,"output_tokens":50000,"cache_creation_input_tokens":0,"cache_read_input_tokens":100000},"content":[{"type":"text","text":"x"}]}}`+"\n")
		writeFile(t, filepath.Join(claudeDir, "s2.jsonl"), strings.Join([]string{
			`{"type":"agent-name","agentName":"t-reviewer","sessionId":"s2"}`,
			`{"type":"assistant","timestamp":"2026-11-20T14:00:00.000Z","message":{"id":"m3","model":"claude-big","usage":{"input_tokens":0,"output_tokens":500000,"cache_creation_input_tokens":100000,"cache_read_input_tokens":2000000},"content":[{"type":"tool_use","name":"Bash"}]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "feedc0de-1111-2222-3333-444455556666.jsonl"), strings.Join([]string{
			`{"type":"assistant","timestamp":"2026-11-19T08:00:00.000Z","message":{"id":"m7","model":"claude-big","usage":{"input_tokens":0,"output_tokens":100000,"cache_creation_input_tokens":0,"cache_read_input_tokens":0},"content":[]}}`,
			`{"type":"cost-state","sessionId":"feedc0de","totalCostUSD":0.5}`,
		}, "\n")+"\n")

		rep, err := costs.Read(costs.Options{
			TargetDir:         target,
			PiSessionsDir:     piBase,
			ClaudeProjectsDir: claudeBase,
		})
		if err != nil {
			t.Fatalf("Read failed: %v", err)
		}
		var out bytes.Buffer
		if err := costs.Format(&out, rep, time.UTC); err != nil {
			t.Fatal(err)
		}

		want := strings.Join([]string{
			"| Agent | CLI | Models | Sessions | From | To | Responses | Tool calls | Output | Cache written | Cache read | Input | Compactions | Cost (est.) |",
			"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |",
			"| t-implementer | pi | big | 2 | 2026-11-20 10:05 | 2026-11-21 09:00 | 3 | 3 | 3.50M | 0.20M | 6.00M | 0.15M | 1 | 4.25 |",
			"| t-reviewer | claude | claude-big, claude-small | 2 | 2026-11-20 11:00 | 2026-11-20 14:00 | 4 | 4 | 1.55M | 0.50M | 12.10M | 0.02M | 1 | 4.00 + |",
			"| feedc0de | claude | claude-big | 1 | 2026-11-19 08:00 | 2026-11-19 08:00 | 1 | 0 | 0.10M | 0.00M | 0.00M | 0.00M | 0 | 0.50 |",
			"| Total | | | 5 | 2026-11-19 08:00 | 2026-11-21 09:00 | 8 | 7 | 5.15M | 0.70M | 18.10M | 0.17M | 2 | 8.75 + |",
			"",
			"+ 1 session(s) are not in the cost: Claude Code writes the cost of a session when the session ends, and for the whole session. A session still open, or one that started before --since, has none here. ? means that none of the agent's sessions has one.",
			"",
			"Tokens in millions. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.",
		}, "\n") + "\n"

		if out.String() != want {
			t.Fatalf("full table mismatch:\n--- got ---\n%s--- want ---\n%s", out.String(), want)
		}
	})

	t.Run("tie_breaks_models_agent_and_cli", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		target := filepath.Join(root, "factory")
		piBase := filepath.Join(root, "pi")
		claudeBase := filepath.Join(root, "claude")

		// Equal-output agents ("alpha", "beta", "same" on pi, "same" on claude) + equal-count model tie.
		writeFile(t, filepath.Join(piBase, encodePi(target), "p-beta.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"beta"}`,
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"z-model","usage":{"output":100000,"cost":{"total":0.1}},"content":[]}}`,
			`{"type":"message","timestamp":"2026-11-20T10:01:00.000Z","message":{"role":"assistant","model":"a-model","usage":{"output":100000,"cost":{"total":0.1}},"content":[]}}`,
			`{"type":"message","timestamp":"2026-11-20T10:02:00.000Z","message":{"role":"assistant","model":"m-model","usage":{"output":100000,"cost":{"total":0.1}},"content":[]}}`,
			`{"type":"message","timestamp":"2026-11-20T10:03:00.000Z","message":{"role":"assistant","model":"m-model","usage":{"output":200000,"cost":{"total":0.2}},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(piBase, encodePi(target), "p-alpha.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"alpha"}`,
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":500000,"cost":{"total":0.5}},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(piBase, encodePi(target), "p-same.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"same"}`,
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":500000,"cost":{"total":0.5}},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "c-same.jsonl"), strings.Join([]string{
			`{"type":"agent-name","agentName":"same"}`,
			`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":500000},"content":[]}}`,
			`{"type":"cost-state","totalCostUSD":0.5}`,
		}, "\n")+"\n")

		rep, err := costs.Read(costs.Options{
			TargetDir:         target,
			PiSessionsDir:     piBase,
			ClaudeProjectsDir: claudeBase,
		})
		if err != nil {
			t.Fatalf("Read failed: %v", err)
		}
		if len(rep.Rows) != 4 {
			t.Fatalf("got %d rows, want 4", len(rep.Rows))
		}
		wantOrder := [][2]string{
			{"alpha", "pi"},
			{"beta", "pi"},
			{"same", "claude"},
			{"same", "pi"},
		}
		for i, w := range wantOrder {
			if rep.Rows[i].Agent != w[0] || rep.Rows[i].CLI != w[1] {
				t.Fatalf("row %d = (%q, %q), want (%q, %q) (all=%+v)", i, rep.Rows[i].Agent, rep.Rows[i].CLI, w[0], w[1], rep.Rows)
			}
		}

		var out bytes.Buffer
		if err := costs.Format(&out, rep, time.UTC); err != nil {
			t.Fatal(err)
		}
		wantBeta := "| beta | pi | m-model, a-model, z-model | 1 | 2026-11-20 10:00 | 2026-11-20 10:03 | 4 | 0 | 0.50M | 0.00M | 0.00M | 0.00M | 0 | 0.50 |"
		if !strings.Contains(out.String(), wantBeta) {
			t.Fatalf("model tie-break mismatch:\nwant: %s\ngot:\n%s", wantBeta, out.String())
		}
	})
}

func TestCosts_R4_AC2_TokenUnitThreshold(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		output   int64
		wantCell string
	}{
		{name: "exact_1M", output: 1_000_000, wantCell: "| 1.00M | 0.00M | 0.00M | 0.00M |"},
		{name: "below_1M_999999", output: 999_999, wantCell: "| 1000.0K | 0.0K | 0.0K | 0.0K |"},
		{name: "half_million", output: 500_000, wantCell: "| 500.0K | 0.0K | 0.0K | 0.0K |"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			target := filepath.Join(root, "factory")
			piBase := filepath.Join(root, "pi")
			claudeBase := filepath.Join(root, "claude")

			writeFile(t, filepath.Join(piBase, encodePi(target), "p1.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"worker"}`,
				`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":` + strconv.FormatInt(tc.output, 10) + `,"cost":{"total":1.0}},"content":[]}}`,
			}, "\n")+"\n")

			rep, err := costs.Read(costs.Options{
				TargetDir:         target,
				PiSessionsDir:     piBase,
				ClaudeProjectsDir: claudeBase,
			})
			if err != nil {
				t.Fatalf("Read failed: %v", err)
			}
			var out bytes.Buffer
			if err := costs.Format(&out, rep, time.UTC); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), tc.wantCell) {
				t.Fatalf("expected token cells %q in:\n%s", tc.wantCell, out.String())
			}
		})
	}
}

func TestCosts_R4_AC3_TokenUnitFooter(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		output     int64
		wantSuffix string
	}{
		{
			name:       "millions",
			output:     1_000_000,
			wantSuffix: "\n\nTokens in millions. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.\n",
		},
		{
			name:       "thousands",
			output:     999_999,
			wantSuffix: "\n\nTokens in thousands. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.\n",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			target := filepath.Join(root, "factory")
			piBase := filepath.Join(root, "pi")
			claudeBase := filepath.Join(root, "claude")

			writeFile(t, filepath.Join(piBase, encodePi(target), "p1.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"worker"}`,
				`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":` + strconv.FormatInt(tc.output, 10) + `,"cost":{"total":1.0}},"content":[]}}`,
			}, "\n")+"\n")

			rep, err := costs.Read(costs.Options{
				TargetDir:         target,
				PiSessionsDir:     piBase,
				ClaudeProjectsDir: claudeBase,
			})
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := costs.Format(&out, rep, time.UTC); err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(out.String(), tc.wantSuffix) {
				t.Fatalf("unexpected footer:\nwant suffix: %q\ngot:\n%q", tc.wantSuffix, out.String())
			}
		})
	}
}

func TestCosts_R4_AC4_CostCellMarkers(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	// All-costed row: two pi sessions summing to 4.25.
	writeFile(t, filepath.Join(piBase, encodePi(target), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"pi-all"}`,
		`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":300000,"cost":{"total":4.00}},"content":[]}}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(piBase, encodePi(target), "p2.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"pi-all"}`,
		`{"type":"message","timestamp":"2026-11-20T11:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":100000,"cost":{"total":0.25}},"content":[]}}`,
	}, "\n")+"\n")

	// Mixed row: one closed (4.00) and one open Claude session -> "4.00 +".
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "c-closed.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"claude-mixed"}`,
		`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":200000},"content":[]}}`,
		`{"type":"cost-state","totalCostUSD":4.00}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "c-open.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"claude-mixed"}`,
		`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m2","model":"claude-big","usage":{"output_tokens":100000},"content":[]}}`,
	}, "\n")+"\n")

	// Uncosted-only row -> "?".
	writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "c-only-open.jsonl"), strings.Join([]string{
		`{"type":"agent-name","agentName":"claude-none"}`,
		`{"type":"assistant","timestamp":"2026-11-20T12:00:00.000Z","message":{"id":"m3","model":"claude-big","usage":{"output_tokens":50000},"content":[]}}`,
	}, "\n")+"\n")

	// Negative-zero cost (-0.001) must normalize to "0.00", never "-0.00".
	writeFile(t, filepath.Join(piBase, encodePi(target), "p-negzero.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"pi-negzero"}`,
		`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":-0.001}},"content":[]}}`,
	}, "\n")+"\n")

	rep, err := costs.Read(costs.Options{
		TargetDir:         target,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
	})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := costs.Format(&out, rep, time.UTC); err != nil {
		t.Fatal(err)
	}
	// Also verify Format with nil zone defaults to view.MachineZone() without panicking.
	var nilZoneOut, machineOut bytes.Buffer
	if err := costs.Format(&nilZoneOut, rep, nil); err != nil {
		t.Fatalf("Format(nil) failed: %v", err)
	}
	if err := costs.Format(&machineOut, rep, view.MachineZone()); err != nil {
		t.Fatalf("Format(MachineZone) failed: %v", err)
	}
	if nilZoneOut.String() != machineOut.String() {
		t.Fatalf("Format(nil) differed from Format(view.MachineZone())")
	}

	text := out.String()
	for _, want := range []string{
		"| pi-all | pi | big | 2 | 2026-11-20 10:00 | 2026-11-20 11:00 | 2 | 0 | 400.0K | 0.0K | 0.0K | 0.0K | 0 | 4.25 |",
		"| claude-mixed | claude | claude-big | 2 | 2026-11-20 10:00 | 2026-11-20 11:00 | 2 | 0 | 300.0K | 0.0K | 0.0K | 0.0K | 0 | 4.00 + |",
		"| claude-none | claude | claude-big | 1 | 2026-11-20 12:00 | 2026-11-20 12:00 | 1 | 0 | 50.0K | 0.0K | 0.0K | 0.0K | 0 | ? |",
		"| pi-negzero | pi | big | 1 | 2026-11-20 10:00 | 2026-11-20 10:00 | 1 | 0 | 1.0K | 0.0K | 0.0K | 0.0K | 0 | 0.00 |",
		"| Total | | | 6 | 2026-11-20 10:00 | 2026-11-20 12:00 | 6 | 0 | 751.0K | 0.0K | 0.0K | 0.0K | 0 | 8.25 + |",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing row:\nwant: %s\ngot:\n%s", want, text)
		}
	}
	if strings.Contains(text, "-0.00") {
		t.Fatalf("table contains -0.00:\n%s", text)
	}
}

func TestCosts_R4_AC5_MissingCostFooterPresent(t *testing.T) {
	t.Parallel()

	for _, count := range []int{1, 2} {
		count := count
		t.Run("missing_"+strconv.Itoa(count), func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			target := filepath.Join(root, "factory")
			piBase := filepath.Join(root, "pi")
			claudeBase := filepath.Join(root, "claude")

			for i := 1; i <= count; i++ {
				writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "open-"+strconv.Itoa(i)+".jsonl"), strings.Join([]string{
					`{"type":"agent-name","agentName":"open-agent"}`,
					`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m` + strconv.Itoa(i) + `","model":"claude-big","usage":{"output_tokens":1000},"content":[]}}`,
				}, "\n")+"\n")
			}

			rep, err := costs.Read(costs.Options{
				TargetDir:         target,
				PiSessionsDir:     piBase,
				ClaudeProjectsDir: claudeBase,
			})
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := costs.Format(&out, rep, time.UTC); err != nil {
				t.Fatal(err)
			}
			wantBetween := "\n\n+ " + strconv.Itoa(count) + " session(s) are not in the cost: Claude Code writes the cost of a session when the session ends, and for the whole session. A session still open, or one that started before --since, has none here. ? means that none of the agent's sessions has one.\n\nTokens in thousands."
			if !strings.Contains(out.String(), wantBetween) {
				t.Fatalf("missing expected uncosted footer:\nwant substring: %q\ngot:\n%q", wantBetween, out.String())
			}
		})
	}
}

func TestCosts_R4_AC6_MissingCostFooterOmittedWhenAllCosted(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		setup func(t *testing.T, target, piBase, claudeBase string)
	}{
		{
			name: "pi_only",
			setup: func(t *testing.T, target, piBase, _ string) {
				writeFile(t, filepath.Join(piBase, encodePi(target), "p1.jsonl"), strings.Join([]string{
					`{"type":"session_info","name":"pi-only"}`,
					`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":0.25}},"content":[]}}`,
				}, "\n")+"\n")
			},
		},
		{
			name: "closed_claude_only",
			setup: func(t *testing.T, target, _, claudeBase string) {
				writeFile(t, filepath.Join(claudeBase, encodeClaude(target), "c1.jsonl"), strings.Join([]string{
					`{"type":"agent-name","agentName":"claude-closed"}`,
					`{"type":"assistant","timestamp":"2026-11-20T10:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":1000},"content":[]}}`,
					`{"type":"cost-state","totalCostUSD":1.50}`,
				}, "\n")+"\n")
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			target := filepath.Join(root, "factory")
			piBase := filepath.Join(root, "pi")
			claudeBase := filepath.Join(root, "claude")
			tc.setup(t, target, piBase, claudeBase)

			rep, err := costs.Read(costs.Options{
				TargetDir:         target,
				PiSessionsDir:     piBase,
				ClaudeProjectsDir: claudeBase,
			})
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := costs.Format(&out, rep, time.UTC); err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(out.String(), "\n") {
				if strings.HasPrefix(line, "+ ") {
					t.Fatalf("unexpected missing-cost paragraph line %q in:\n%s", line, out.String())
				}
			}
		})
	}
}
