package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessions_DiscoverAndReadUsage_CostsAPI(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	realFactory := filepath.Join(tmp, "real[1]", "factory")
	linkFactory := filepath.Join(tmp, "link-factory")

	if err := os.MkdirAll(realFactory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realFactory, linkFactory); err != nil {
		t.Fatal(err)
	}

	env := map[string]string{
		"HOME":              home,
		"CLAUDE_CONFIG_DIR": "~/custom-claude",
	}
	opts := DiscoverOptions{
		LookupEnv: func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		},
	}

	// Verify DiscoverFolders: pi encoding, CLAUDE_CONFIG_DIR tilde expansion, symlink both paths.
	folders := DiscoverFolders(linkFactory, realFactory, opts)
	if len(folders) != 4 {
		t.Fatalf("expected 4 folders (2 pi + 2 claude), got %d: %+v", len(folders), folders)
	}
	wantPiLink := filepath.Join(home, ".pi", "agent", "sessions", "--"+strings.ReplaceAll(strings.Trim(linkFactory, "/"), "/", "-")+"--")
	wantPiReal := filepath.Join(home, ".pi", "agent", "sessions", "--"+strings.ReplaceAll(strings.Trim(realFactory, "/"), "/", "-")+"--")
	wantClLink := filepath.Join(home, "custom-claude", "projects", encodeClaudeFolder(linkFactory))
	wantClReal := filepath.Join(home, "custom-claude", "projects", encodeClaudeFolder(realFactory))
	if folders[0] != (FileRef{Kind: "pi", Path: wantPiLink}) {
		t.Fatalf("folders[0] = %+v, want %q", folders[0], wantPiLink)
	}
	if folders[1] != (FileRef{Kind: "pi", Path: wantPiReal}) {
		t.Fatalf("folders[1] = %+v, want %q", folders[1], wantPiReal)
	}
	if folders[2] != (FileRef{Kind: "claude", Path: wantClLink}) {
		t.Fatalf("folders[2] = %+v, want %q", folders[2], wantClLink)
	}
	if folders[3] != (FileRef{Kind: "claude", Path: wantClReal}) {
		t.Fatalf("folders[3] = %+v, want %q", folders[3], wantClReal)
	}

	// Verify DiscoverOptions overrides (PiSessionsDir, ClaudeProjectsDir).
	overridePi := filepath.Join(tmp, "ov-pi")
	overrideCl := filepath.Join(tmp, "ov-cl")
	ovFolders := DiscoverFolders(realFactory, realFactory, DiscoverOptions{
		LookupEnv:         opts.LookupEnv,
		PiSessionsDir:     overridePi,
		ClaudeProjectsDir: overrideCl,
	})
	if len(ovFolders) != 2 || !strings.HasPrefix(ovFolders[0].Path, overridePi) || !strings.HasPrefix(ovFolders[1].Path, overrideCl) {
		t.Fatalf("override folders mismatch: %+v", ovFolders)
	}

	// Verify >200-char Claude folder fallback when absent, and prefix match without globbing when present.
	longFactory := "/" + strings.Repeat("a", 210)
	longEncoded := encodeClaudeFolder(longFactory)
	if len(longEncoded) <= 200 {
		t.Fatalf("expected len > 200")
	}
	emptyProjects := filepath.Join(tmp, "empty-projects")
	if err := os.MkdirAll(emptyProjects, 0o755); err != nil {
		t.Fatal(err)
	}
	longFolders := DiscoverFolders(longFactory, longFactory, DiscoverOptions{
		LookupEnv:         opts.LookupEnv,
		ClaudeProjectsDir: emptyProjects,
	})
	wantFallback := filepath.Join(emptyProjects, longEncoded[:200])
	if len(longFolders) != 2 || longFolders[1].Path != wantFallback {
		t.Fatalf("expected 200-char fallback %q, got %+v", wantFallback, longFolders)
	}
	// DiscoverFiles ignores missing fallback folder cleanly.
	if gotFiles := DiscoverFiles(longFactory, longFactory, DiscoverOptions{
		LookupEnv:         opts.LookupEnv,
		ClaudeProjectsDir: emptyProjects,
	}); len(gotFiles) != 0 {
		t.Fatalf("expected 0 files for missing fallback folder, got %+v", gotFiles)
	}
	// Now create two hashed directories under emptyProjects (with brackets to verify no globbing).
	hashedA := filepath.Join(emptyProjects, longEncoded[:200]+"-hash1")
	hashedB := filepath.Join(emptyProjects, longEncoded[:200]+"-hash2")
	if err := os.MkdirAll(hashedA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(hashedB, 0o755); err != nil {
		t.Fatal(err)
	}
	longFolders2 := DiscoverFolders(longFactory, longFactory, DiscoverOptions{
		LookupEnv:         opts.LookupEnv,
		ClaudeProjectsDir: emptyProjects,
	})
	if len(longFolders2) != 3 || longFolders2[1].Path != hashedA || longFolders2[2].Path != hashedB {
		t.Fatalf("expected sorted hashed matches, got %+v", longFolders2)
	}

	// Verify DiscoverFiles deduplicates symlinked files preserving first-seen kind and excludes subagents/.
	if err := os.MkdirAll(wantPiLink, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wantPiReal, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(wantClReal, "s1", "subagents"), 0o755); err != nil {
		t.Fatal(err)
	}
	piFile := filepath.Join(wantPiReal, "p1.jsonl")
	if err := os.WriteFile(piFile, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(piFile, filepath.Join(wantPiLink, "p1-link.jsonl")); err != nil {
		t.Fatal(err)
	}
	clMain := filepath.Join(wantClReal, "s1.jsonl")
	if err := os.WriteFile(clMain, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clSub := filepath.Join(wantClReal, "s1", "subagents", "sub1.jsonl")
	if err := os.WriteFile(clSub, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	discovered := DiscoverFiles(linkFactory, realFactory, opts)
	if len(discovered) != 2 {
		t.Fatalf("expected 2 deduplicated files (no subagents), got %+v", discovered)
	}

	// ReadUsage on pi:
	// - outer timestamp preferred before message.timestamp (ISO Z, offset, naive UTC, numeric epoch-ms; boolean rejected)
	// - scalar usage.cost alongside usage.cost.total
	// - absent model -> Models["-"]
	// - compaction filtered by Since
	// - invalid UTF-8 bytes tolerated + final line without trailing \n parsed
	piContent := strings.Join([]string{
		`{"type":"session_info","name":"wf-spec"}`,
		`{"type":"compaction","timestamp":"2026-01-01T00:00:05Z"}`,
		`{"type":"compaction","timestamp":"2026-01-01T00:02:00+00:00"}`,
		`{"type":"message","timestamp":true,"message":{"role":"assistant","timestamp":1767225610000,"usage":{"output":10,"cacheWrite":20,"cacheRead":30,"input":40,"cost":0.25},"content":[{"type":"toolCall","id":"c1"}]}}`,
		`{"type":"model_change","modelId":"pi-m1"}`,
		// Outer timestamp (00:03:00 naive UTC) wins over earlier message.timestamp (00:00:01).
		`{"type":"message","timestamp":"2026-01-01T00:03:00","message":{"role":"assistant","timestamp":1767225601000,"usage":{"output":50,"cacheWrite":5,"cacheRead":6,"input":7,"cost":{"total":1.5}},"content":[{"type":"toolCall","id":"c2"},{"type":"text","text":"hi` + "\xff" + `"}]}}`,
	}, "\n") // intentionally no trailing newline on final line
	if err := os.WriteFile(piFile, []byte(piContent), 0o644); err != nil {
		t.Fatal(err)
	}

	piAll, err := ReadUsage("pi", piFile, ReadUsageOptions{})
	if err != nil {
		t.Fatalf("ReadUsage pi: %v", err)
	}
	if piAll.File != "p1.jsonl" || piAll.Agent != "wf-spec" || piAll.Kind != "pi" {
		t.Fatalf("pi metadata mismatch: %+v", piAll)
	}
	if piAll.Responses != 2 || piAll.Tools != 2 || piAll.Compactions != 2 {
		t.Fatalf("pi counts mismatch: %+v", piAll)
	}
	if piAll.Models["-"] != 1 || piAll.Models["pi-m1"] != 1 {
		t.Fatalf("pi models mismatch: %+v", piAll.Models)
	}
	if piAll.Output != 60 || piAll.CacheWrite != 25 || piAll.CacheRead != 36 || piAll.Input != 47 {
		t.Fatalf("pi tokens mismatch: %+v", piAll)
	}
	if piAll.Cost == nil || *piAll.Cost != 1.75 {
		t.Fatalf("pi cost = %v, want 1.75", piAll.Cost)
	}

	// Since filter on pi: 2026-01-01T00:01:00Z keeps only second compaction and second response (outer ts 00:03:00).
	sincePi := time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC)
	piSince, err := ReadUsage("pi", piFile, ReadUsageOptions{Since: &sincePi})
	if err != nil {
		t.Fatalf("ReadUsage pi since: %v", err)
	}
	if piSince.Responses != 1 || piSince.Compactions != 1 || piSince.Output != 50 || piSince.Cost == nil || *piSince.Cost != 1.5 {
		t.Fatalf("pi since mismatch: %+v", piSince)
	}

	// Empty pi file has non-nil Cost = 0.0.
	emptyPi := filepath.Join(wantPiReal, "empty.jsonl")
	if err := os.WriteFile(emptyPi, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	piEmpty, err := ReadUsage("pi", emptyPi, ReadUsageOptions{})
	if err != nil || piEmpty.Cost == nil || *piEmpty.Cost != 0.0 {
		t.Fatalf("empty pi should have non-nil 0.0 cost: %+v, err=%v", piEmpty, err)
	}

	// ReadUsage on Claude Code (including [brackets] in path, isSidechain subagent, tools before dedup,
	// <synthetic> skip, absent model "-", compaction Since filtering, Started before Since, trailing EOF cost-state).
	clMainContent := strings.Join([]string{
		`{"type":"assistant","agentName":"wf-impl","timestamp":"2026-01-01T00:00:10Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":300,"cache_creation_input_tokens":10,"cache_read_input_tokens":20,"input_tokens":5},"content":[{"type":"tool_use","id":"t1"}]}}`,
		// Second part of same message.id "m1": tool_use must count, tokens must NOT double-count.
		`{"type":"assistant","timestamp":"2026-01-01T00:00:11Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":300,"cache_creation_input_tokens":10,"cache_read_input_tokens":20,"input_tokens":5},"content":[{"type":"tool_use","id":"t2"}]}}`,
		// Synthetic response must be skipped.
		`{"type":"assistant","timestamp":"2026-01-01T00:00:12Z","message":{"id":"syn","model":"<synthetic>","usage":{"output_tokens":999},"content":[]}}`,
		// Absent model -> "-"
		`{"type":"assistant","timestamp":"2026-01-01T00:02:00Z","message":{"id":"m2","usage":{"output_tokens":100},"content":[]}}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-01-01T00:00:15Z"}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-01-01T00:02:15Z"}`,
		`{"type":"cost-state","totalCostUSD":4.0}`, // no trailing newline
	}, "\n")
	if err := os.WriteFile(clMain, []byte(clMainContent), 0o644); err != nil {
		t.Fatal(err)
	}
	// Subagent file with isSidechain: true, its own agentName and cost-state (both must be ignored).
	clSubContent := strings.Join([]string{
		`{"type":"assistant","isSidechain":true,"agentName":"sub-agent","timestamp":"2026-01-01T00:02:10Z","message":{"id":"m1","model":"claude-small","usage":{"output_tokens":500,"input_tokens":1},"content":[{"type":"tool_use","id":"ts1"}]}}`,
		`{"type":"cost-state","totalCostUSD":99.0}`,
	}, "\n")
	if err := os.WriteFile(clSub, []byte(clSubContent), 0o644); err != nil {
		t.Fatal(err)
	}

	clWithSub, err := ReadUsage("claude", clMain, ReadUsageOptions{IncludeSubagents: true})
	if err != nil {
		t.Fatalf("ReadUsage claude with subagents: %v", err)
	}
	if clWithSub.File != "s1.jsonl" || clWithSub.Agent != "wf-impl" {
		t.Fatalf("claude metadata mismatch: %+v", clWithSub)
	}
	// Responses: m1 (main) + m2 (main) + m1 (sub, per-file dedup!) = 3; Tools: t1+t2+ts1 = 3; Output: 300+100+500 = 900.
	if clWithSub.Responses != 3 || clWithSub.Tools != 3 || clWithSub.Compactions != 2 || clWithSub.Output != 900 {
		t.Fatalf("claude with subagents counts mismatch: %+v", clWithSub)
	}
	if clWithSub.Models["claude-big"] != 1 || clWithSub.Models["-"] != 1 || clWithSub.Models["claude-small"] != 1 {
		t.Fatalf("claude models mismatch: %+v", clWithSub.Models)
	}
	if clWithSub.Cost == nil || *clWithSub.Cost != 4.0 {
		t.Fatalf("claude cost = %v, want 4.0", clWithSub.Cost)
	}

	// Without IncludeSubagents, subagent file is ignored.
	clNoSub, err := ReadUsage("claude", clMain, ReadUsageOptions{IncludeSubagents: false})
	if err != nil {
		t.Fatalf("ReadUsage claude without subagents: %v", err)
	}
	if clNoSub.Responses != 2 || clNoSub.Tools != 2 || clNoSub.Output != 400 {
		t.Fatalf("claude without subagents mismatch: %+v", clNoSub)
	}

	// With Since after Started (00:00:10Z), Started is still 00:00:10Z so Cost must be nil,
	// and only post-Since responses/compactions are counted.
	sinceCl := time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC)
	clSince, err := ReadUsage("claude", clMain, ReadUsageOptions{Since: &sinceCl, IncludeSubagents: true})
	if err != nil {
		t.Fatalf("ReadUsage claude since: %v", err)
	}
	if clSince.Started == nil || !clSince.Started.Equal(time.Date(2026, 1, 1, 0, 0, 10, 0, time.UTC)) {
		t.Fatalf("claude Started should be earliest response ignoring Since, got %v", clSince.Started)
	}
	if clSince.Cost != nil {
		t.Fatalf("claude Cost must be nil when Started < Since, got %v", *clSince.Cost)
	}
	if clSince.Responses != 2 || clSince.Compactions != 1 || clSince.Output != 600 {
		t.Fatalf("claude since counts mismatch: %+v", clSince)
	}

	// Verify zero writes to state/telemetry/.
	if _, err := os.Stat(filepath.Join(realFactory, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("ReadUsage must not create state/telemetry/")
	}
}
