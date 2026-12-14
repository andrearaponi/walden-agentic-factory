package costs_test

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/costs"
)

func standardEventsJSONL() string {
	return strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"test-r10","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"t-orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"feat-x","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/core","branch":"core","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"t-orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"feat-y","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/ui","branch":"ui","base":"main"}]},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:00:03.000Z","actor":"t-orch","type":"item.added","item":"Z","ref":null,"data":{"title":"Item Z","kind":"feature","feature":"feat-z","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/docs","branch":"docs","base":"main"}]},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:00:10.000Z","actor":"t-orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"t-spec","step":"design"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:01:00.000Z","actor":"t-orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"t-impl","step":"implementation"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:03:00.000Z","actor":"t-impl","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"repo":"111aaaa"}},"text":"impl done"}`,
		`{"seq":8,"at":"2026-12-13T10:03:10.000Z","actor":"t-orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"t-rev","step":"review"},"text":""}`,
		`{"seq":9,"at":"2026-12-13T10:03:30.000Z","actor":"t-rev","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"repo":"111aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"t-impl","place":"a.go:1","title":"fix bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":"round 1"}`,
		`{"seq":10,"at":"2026-12-13T10:04:00.000Z","actor":"t-orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"t-impl","step":"fixes"},"text":""}`,
		`{"seq":11,"at":"2026-12-13T10:05:30.000Z","actor":"t-orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"t-impl","step":"implementation"},"text":""}`,
		`{"seq":12,"at":"2026-12-13T10:06:00.000Z","actor":"t-orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"t-rev","step":"implementation"},"text":""}`,
	}, "\n") + "\n"
}

func standardTeamTSV() string {
	return strings.Join([]string{
		"# name\trole\tcli\tmodel",
		"t-orch\torchestrator\tpi\tpi-m1",
		"t-spec\tspec\tpi\tpi-m1",
		"t-impl\timplementer\tpi\tpi-m1",
		"t-rev\treviewer\tclaude\tclaude-opus",
	}, "\n") + "\n"
}

func findBreakdownTable(t *testing.T, rep *costs.BreakdownReport, dim costs.Dimension) costs.BreakdownTable {
	t.Helper()
	for _, tbl := range rep.Tables {
		if tbl.Dimension == dim {
			return tbl
		}
	}
	t.Fatalf("breakdown table %q not found in %+v", dim, rep.Tables)
	return costs.BreakdownTable{}
}

func findBreakdownRow(t *testing.T, tbl costs.BreakdownTable, label string) costs.BreakdownRow {
	t.Helper()
	for _, r := range tbl.Rows {
		if r.Label == label {
			return r
		}
	}
	t.Fatalf("row %q not found in %s table: %+v", label, tbl.Dimension, tbl.Rows)
	return costs.BreakdownRow{}
}

func assertTableReconciles(t *testing.T, tbl costs.BreakdownTable) {
	t.Helper()
	var sum costs.BreakdownRow
	for _, r := range tbl.Rows {
		sum.Responses += r.Responses
		sum.Tools += r.Tools
		sum.Output += r.Output
		sum.CacheWrite += r.CacheWrite
		sum.CacheRead += r.CacheRead
		sum.Input += r.Input
		sum.UnknownSessions += r.UnknownSessions
		if r.HasKnownCost {
			sum.HasKnownCost = true
			sum.Cost += r.Cost
		}
	}
	if sum.Responses != tbl.Total.Responses ||
		sum.Tools != tbl.Total.Tools ||
		sum.Output != tbl.Total.Output ||
		sum.CacheWrite != tbl.Total.CacheWrite ||
		sum.CacheRead != tbl.Total.CacheRead ||
		sum.Input != tbl.Total.Input ||
		sum.UnknownSessions != tbl.Total.UnknownSessions ||
		sum.HasKnownCost != tbl.Total.HasKnownCost ||
		math.Abs(sum.Cost-tbl.Total.Cost) > 1e-9 {
		t.Fatalf("table %s does not reconcile with Total:\nsum:   %+v\ntotal: %+v", tbl.Dimension, sum, tbl.Total)
	}
}

func TestCosts_R6_AC1_ParseDimensionsAndFormatStructure(t *testing.T) {
	t.Parallel()

	// 1. ParseDimensions valid inputs, deduplication, and first-seen order.
	parseCases := []struct {
		raw  string
		want []costs.Dimension
	}{
		{"item", []costs.Dimension{costs.DimItem}},
		{"item,phase", []costs.Dimension{costs.DimItem, costs.DimPhase}},
		{"item,item", []costs.Dimension{costs.DimItem}},
		{"all", []costs.Dimension{costs.DimItem, costs.DimPhase, costs.DimRole, costs.DimModel}},
		{"phase,all", []costs.Dimension{costs.DimPhase, costs.DimItem, costs.DimRole, costs.DimModel}},
		{" role , model , role ", []costs.Dimension{costs.DimRole, costs.DimModel}},
	}
	for _, tc := range parseCases {
		got, err := costs.ParseDimensions(tc.raw)
		if err != nil {
			t.Fatalf("ParseDimensions(%q) unexpected error: %v", tc.raw, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("ParseDimensions(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}

	// 2. ReadAttributed with pre-existing state/telemetry/cursors.json (immutable)
	// and a second target with absent state/telemetry/ (stays absent).
	root := t.TempDir()
	home := filepath.Join(root, "home")

	factoryWithCursors := filepath.Join(root, "round-with-cursors")
	writeFile(t, filepath.Join(factoryWithCursors, "board", "events.jsonl"), standardEventsJSONL())
	writeFile(t, filepath.Join(factoryWithCursors, "team.tsv"), standardTeamTSV())
	cursorsPath := filepath.Join(factoryWithCursors, "state", "telemetry", "cursors.json")
	cursorsData := `{"v":1,"files":{"sentinel":"keep"}}` + "\n"
	writeFile(t, cursorsPath, cursorsData)
	cursorsBeforeStat, err := os.Stat(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}

	piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factoryWithCursors))
	writeFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"t-impl"}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: work"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":1000000,"cacheWrite":500000,"cacheRead":250000,"input":100000,"cost":{"total":1.50}},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}}]}}`,
	}, "\n")+"\n")

	input, err := costs.ReadAttributed(costs.Options{
		TargetDir: factoryWithCursors,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("ReadAttributed failed: %v", err)
	}
	if input.AbsTarget == "" || input.RealTarget == "" || len(input.SearchedFolders) == 0 || input.Since {
		t.Fatalf("unexpected AttributedInput metadata: %+v", input)
	}
	if input.Context != (costs.ContextStatus{Events: costs.FileOK, Team: costs.FileOK}) {
		t.Fatalf("unexpected ContextStatus: %+v", input.Context)
	}
	if input.Coverage != (costs.Coverage{TotalSessions: 1, CostedSessions: 1}) {
		t.Fatalf("unexpected Coverage: %+v", input.Coverage)
	}

	// Verify cursors.json byte- and mtime-identical.
	cursorsAfterBytes, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	cursorsAfterStat, err := os.Stat(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(cursorsAfterBytes) != cursorsData || !cursorsBeforeStat.ModTime().Equal(cursorsAfterStat.ModTime()) {
		t.Fatalf("cursors.json mutated by ReadAttributed")
	}

	// Verify 1,000,000 output tokens -> millions (1.00M) and section order for --by all.
	dimsAll, _ := costs.ParseDimensions("all")
	repAll := costs.BuildBreakdown(input, dimsAll)
	var bufAll bytes.Buffer
	if err := costs.FormatBreakdown(&bufAll, repAll); err != nil {
		t.Fatalf("FormatBreakdown(all): %v", err)
	}
	wantAll := strings.Join([]string{
		"## By item",
		"",
		"| Item | Responses | Tool calls | Output | Cache written | Cache read | Input | Unknown sessions | Known cost (est.) |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		"| X | 1 | 1 | 1.00M | 0.50M | 0.25M | 0.10M | 0 | 1.50 |",
		"| Total | 1 | 1 | 1.00M | 0.50M | 0.25M | 0.10M | 0 | 1.50 |",
		"",
		"## By phase",
		"",
		"| Phase | Responses | Tool calls | Output | Cache written | Cache read | Input | Unknown sessions | Known cost (est.) |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		"| implementation | 1 | 1 | 1.00M | 0.50M | 0.25M | 0.10M | 0 | 1.50 |",
		"| Total | 1 | 1 | 1.00M | 0.50M | 0.25M | 0.10M | 0 | 1.50 |",
		"",
		"## By role",
		"",
		"| Role | Responses | Tool calls | Output | Cache written | Cache read | Input | Unknown sessions | Known cost (est.) |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		"| implementer | 1 | 1 | 1.00M | 0.50M | 0.25M | 0.10M | 0 | 1.50 |",
		"| Total | 1 | 1 | 1.00M | 0.50M | 0.25M | 0.10M | 0 | 1.50 |",
		"",
		"## By model",
		"",
		"| Model | Responses | Tool calls | Output | Cache written | Cache read | Input | Unknown sessions | Known cost (est.) |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		"| pi-m1 | 1 | 1 | 1.00M | 0.50M | 0.25M | 0.10M | 0 | 1.50 |",
		"| Total | 1 | 1 | 1.00M | 0.50M | 0.25M | 0.10M | 0 | 1.50 |",
		"",
		"Coverage: 1/1 included sessions costed (0 unknown: 0 open without cost-state, 0 started before --since).",
		"",
		"Tokens in millions. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.",
	}, "\n") + "\n"
	if bufAll.String() != wantAll {
		t.Fatalf("FormatBreakdown(all) mismatch:\n--- got ---\n%s--- want ---\n%s", bufAll.String(), wantAll)
	}

	// 3. Absent state/telemetry/ stays absent; 999,999 output tokens -> thousands (1000.0K).
	factoryNoTelemetry := filepath.Join(root, "round-no-telemetry")
	writeFile(t, filepath.Join(factoryNoTelemetry, "board", "events.jsonl"), standardEventsJSONL())
	writeFile(t, filepath.Join(factoryNoTelemetry, "team.tsv"), standardTeamTSV())
	writeFile(t, filepath.Join(home, ".pi", "agent", "sessions", encodePi(factoryNoTelemetry), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"t-impl"}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: work"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":999999,"cost":{"total":0.50}},"content":[]}}`,
	}, "\n")+"\n")

	input2, err := costs.ReadAttributed(costs.Options{
		TargetDir: factoryNoTelemetry,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("ReadAttributed(no-telemetry) failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(factoryNoTelemetry, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry must remain absent, stat err=%v", err)
	}
	repItem := costs.BuildBreakdown(input2, []costs.Dimension{costs.DimItem})
	var bufItem bytes.Buffer
	if err := costs.FormatBreakdown(&bufItem, repItem); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bufItem.String(), "| X | 1 | 0 | 1000.0K | 0.0K | 0.0K | 0.0K | 0 | 0.50 |") {
		t.Fatalf("expected 1000.0K for 999,999 output tokens:\n%s", bufItem.String())
	}
	if !strings.Contains(bufItem.String(), "Tokens in thousands. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.") {
		t.Fatalf("expected thousands footer:\n%s", bufItem.String())
	}

	// 4. Exercise every exported downstream symbol consumed by review-rework (C6).
	unitM, fmtM, footM := costs.FormatTokenFooter(1_000_000)
	if unitM != "millions" || fmtM(1_000_000) != "1.00M" || !strings.HasPrefix(footM, "Tokens in millions.") {
		t.Fatalf("FormatTokenFooter(1M) = (%q, %q, %q)", unitM, fmtM(1_000_000), footM)
	}
	unitK, fmtK, footK := costs.FormatTokenFooter(999_999)
	if unitK != "thousands" || fmtK(999_999) != "1000.0K" || !strings.HasPrefix(footK, "Tokens in thousands.") {
		t.Fatalf("FormatTokenFooter(999999) = (%q, %q, %q)", unitK, fmtK(999_999), footK)
	}
	if got := costs.FormatCoverageLine(costs.ComputeCoverage(input2.Sessions)); got != "Coverage: 1/1 included sessions costed (0 unknown: 0 open without cost-state, 0 started before --since)." {
		t.Fatalf("FormatCoverageLine = %q", got)
	}
	if got := costs.FormatMissingCostNote(0); got != "" {
		t.Fatalf("FormatMissingCostNote(0) = %q, want empty", got)
	}
	if got := costs.FormatMissingCostNote(2); !strings.HasPrefix(got, "+ 2 session(s) are not in the cost:") {
		t.Fatalf("FormatMissingCostNote(2) = %q", got)
	}
	if got := costs.FormatBreakdownCost(true, 1.25, 0); got != "1.25" {
		t.Fatalf("FormatBreakdownCost = %q", got)
	}
	sampleRows := []costs.BreakdownRow{
		{Label: "(mixed)", Kind: costs.BucketMixed, HasKnownCost: true, Cost: 1.0},
		{Label: "(round)", Kind: costs.BucketUnattributed, HasKnownCost: true, Cost: 0.5},
		{Label: "X", Kind: costs.BucketNamed, HasKnownCost: true, Cost: 0.2},
	}
	costs.SortBreakdownRows(sampleRows)
	if sampleRows[0].Label != "X" || sampleRows[1].Label != "(round)" || sampleRows[2].Label != "(mixed)" {
		t.Fatalf("SortBreakdownRows order = %+v", sampleRows)
	}
	_ = []costs.FileStatus{costs.FileOK, costs.FileAbsent, costs.FileEmpty, costs.FileUnreadable}

	// 5. ReadAttributed tilde expansion on PiSessionsDir/ClaudeProjectsDir, symlink realPath
	// discovery, and ErrNoSessions.Since (true when --since excludes all responses, false otherwise).
	realTarget := filepath.Join(root, "real-round")
	writeFile(t, filepath.Join(realTarget, "board", "events.jsonl"), standardEventsJSONL())
	writeFile(t, filepath.Join(realTarget, "team.tsv"), standardTeamTSV())
	linkTarget := filepath.Join(root, "link-round")
	if err := os.Symlink(realTarget, linkTarget); err != nil {
		t.Fatalf("symlink failed: %v", err)
	}
	resolvedRealTarget, err := filepath.EvalSymlinks(realTarget)
	if err != nil {
		t.Fatal(err)
	}
	// Place both pi and Claude sessions under ~/custom-* using the REAL target encoding (not linkTarget).
	writeFile(t, filepath.Join(home, "custom-pi", encodePi(resolvedRealTarget), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"t-impl"}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: work"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":1000,"cost":{"total":0.25}},"content":[]}}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(home, "custom-claude", encodeClaude(resolvedRealTarget), "c1.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"sc-sym","agentName":"t-rev","timestamp":"2026-12-13T10:03:15Z","message":{"role":"user","content":"Item X: rev"}}`,
		`{"type":"assistant","sessionId":"sc-sym","agentName":"t-rev","timestamp":"2026-12-13T10:03:20Z","message":{"id":"cs1","model":"claude-opus","usage":{"output_tokens":2000},"content":[{"type":"text","text":"ok"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.75}`,
	}, "\n")+"\n")

	symOpts := costs.Options{
		TargetDir:         linkTarget,
		PiSessionsDir:     "~/custom-pi",
		ClaudeProjectsDir: "~/custom-claude",
		LookupEnv:         envLookup(map[string]string{"HOME": home}),
	}
	symIn, err := costs.ReadAttributed(symOpts)
	if err != nil {
		t.Fatalf("ReadAttributed(symlink + tilde) failed: %v", err)
	}
	if symIn.AbsTarget == symIn.RealTarget {
		t.Fatalf("expected symlinked AbsTarget (%q) != RealTarget (%q)", symIn.AbsTarget, symIn.RealTarget)
	}
	if len(symIn.Sessions) != 2 {
		t.Fatalf("ReadAttributed(symlink + tilde) found %d sessions, want 2 (1 pi + 1 claude)", len(symIn.Sessions))
	}
	symTbl := findBreakdownTable(t, costs.BuildBreakdown(symIn, []costs.Dimension{costs.DimItem}), costs.DimItem)
	assertTableReconciles(t, symTbl)
	assertNear(t, "symlink+tilde X", findBreakdownRow(t, symTbl, "X").Cost, 1.00)

	// Post-all-responses Since returns *ErrNoSessions with Since: true.
	afterAll, err := costs.ParseSince("2026-12-13 10:10", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	symOptsAfter := symOpts
	symOptsAfter.Since = &afterAll
	_, err = costs.ReadAttributed(symOptsAfter)
	var noSessSince *costs.ErrNoSessions
	if !errors.As(err, &noSessSince) {
		t.Fatalf("ReadAttributed(post-all-responses Since) err = %v, want *costs.ErrNoSessions", err)
	}
	if !noSessSince.Since || len(noSessSince.Folders) == 0 || !strings.Contains(err.Error(), "no session with a response since then in:") {
		t.Fatalf("ReadAttributed(post-all-responses Since) = %+v (%q), want Since=true and 'since then'", noSessSince, err.Error())
	}

	// Empty folder without Since returns *ErrNoSessions with Since: false.
	emptyTarget := filepath.Join(root, "empty-target")
	if err := os.MkdirAll(emptyTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = costs.ReadAttributed(costs.Options{
		TargetDir:         emptyTarget,
		PiSessionsDir:     "~/custom-pi",
		ClaudeProjectsDir: "~/custom-claude",
		LookupEnv:         envLookup(map[string]string{"HOME": home}),
	})
	var noSessEmpty *costs.ErrNoSessions
	if !errors.As(err, &noSessEmpty) {
		t.Fatalf("ReadAttributed(empty) err = %v, want *costs.ErrNoSessions", err)
	}
	if noSessEmpty.Since || strings.Contains(err.Error(), "since then") || !strings.Contains(err.Error(), "no session with a response in:") {
		t.Fatalf("ReadAttributed(empty) = %+v (%q), want Since=false without 'since then'", noSessEmpty, err.Error())
	}
}

func TestCosts_R6_AC2_ParseDimensionsInvalid(t *testing.T) {
	t.Parallel()

	invalid := []string{"", "agent", "item,unknown", ",", "item,", " , ", "item,,phase"}
	for _, raw := range invalid {
		dims, err := costs.ParseDimensions(raw)
		if err == nil || len(dims) != 0 {
			t.Errorf("ParseDimensions(%q) = (%v, %v), want error", raw, dims, err)
			continue
		}
		msg := err.Error()
		for _, want := range []string{"--by", "item", "phase", "role", "model", "all"} {
			if !strings.Contains(msg, want) {
				t.Errorf("ParseDimensions(%q) error %q missing %q", raw, msg, want)
			}
		}
	}
}

func TestCosts_R6_AC3_ItemBreakdownClosedReopenAndRound(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	home := filepath.Join(root, "home")
	factory := filepath.Join(root, "factory")
	writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
	writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())

	piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
	claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))

	// pi spends 0.25 on X first implementation, 0.05 on X fixes, 0.20 on Y.
	writeFile(t, filepath.Join(piDir, "pi-impl.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"t-impl"}`,
		`{"type":"model_change","modelId":"pi-m1"}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:50.000Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":20000,"input":1000,"cost":{"total":0.25}},"content":[{"type":"toolCall","id":"t1","name":"bash","arguments":{}}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:04:50.000Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:05:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156300000,"usage":{"output":10000,"input":500,"cost":{"total":0.05}},"content":[]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:05:50.000Z","message":{"role":"user","content":"Item Y: implement"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:06:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156360000,"usage":{"output":15000,"input":800,"cost":{"total":0.20}},"content":[]}}`,
	}, "\n")+"\n")

	// Claude spends 1.25 across X and Y (mixed).
	mixedPath := filepath.Join(claudeDir, "claude-mixed.jsonl")
	mixedInitial := strings.Join([]string{
		`{"type":"user","sessionId":"s-mix","agentName":"t-rev","timestamp":"2026-12-13T10:03:15Z","message":{"role":"user","content":"Item X: review"}}`,
		`{"type":"assistant","sessionId":"s-mix","agentName":"t-rev","timestamp":"2026-12-13T10:03:20Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":1000,"output_tokens":30000},"content":[{"type":"text","text":"ok X"}]}}`,
		`{"type":"user","sessionId":"s-mix","agentName":"t-rev","timestamp":"2026-12-13T10:06:10Z","message":{"role":"user","content":"Item Y: review"}}`,
		`{"type":"assistant","sessionId":"s-mix","agentName":"t-rev","timestamp":"2026-12-13T10:06:15Z","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":1000,"output_tokens":30000},"content":[{"type":"text","text":"ok Y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n") + "\n"
	writeFile(t, mixedPath, mixedInitial)

	opts := costs.Options{
		TargetDir: factory,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	}

	// Run 1: X = 0.30, Y = 0.20, (mixed) = 1.25, Total = 1.75.
	in1, err := costs.ReadAttributed(opts)
	if err != nil {
		t.Fatalf("ReadAttributed run 1: %v", err)
	}
	rep1 := costs.BuildBreakdown(in1, []costs.Dimension{costs.DimItem})
	tbl1 := findBreakdownTable(t, rep1, costs.DimItem)
	assertTableReconciles(t, tbl1)
	assertNear(t, "run1 X", findBreakdownRow(t, tbl1, "X").Cost, 0.30)
	assertNear(t, "run1 Y", findBreakdownRow(t, tbl1, "Y").Cost, 0.20)
	assertNear(t, "run1 (mixed)", findBreakdownRow(t, tbl1, "(mixed)").Cost, 1.25)
	assertNear(t, "run1 Total", tbl1.Total.Cost, 1.75)

	var out1 bytes.Buffer
	if err := costs.FormatBreakdown(&out1, rep1); err != nil {
		t.Fatal(err)
	}
	wantOut1 := strings.Join([]string{
		"## By item",
		"",
		"| Item | Responses | Tool calls | Output | Cache written | Cache read | Input | Unknown sessions | Known cost (est.) |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		"| X | 2 | 1 | 30.0K | 0.0K | 0.0K | 1.5K | 0 | 0.30 |",
		"| Y | 1 | 0 | 15.0K | 0.0K | 0.0K | 0.8K | 0 | 0.20 |",
		"| (mixed) | 2 | 0 | 60.0K | 0.0K | 0.0K | 2.0K | 0 | 1.25 |",
		"| Total | 5 | 1 | 105.0K | 0.0K | 0.0K | 4.3K | 0 | 1.75 |",
		"",
		"Coverage: 2/2 included sessions costed (0 unknown: 0 open without cost-state, 0 started before --since).",
		"",
		"Tokens in thousands. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.",
	}, "\n") + "\n"
	if out1.String() != wantOut1 {
		t.Fatalf("run 1 formatted output mismatch:\n--- got ---\n%s--- want ---\n%s", out1.String(), wantOut1)
	}

	// Run 2: add pure-round Claude session (0.40); (round) stays separate from (mixed), Total = 2.15.
	roundPath := filepath.Join(claudeDir, "claude-round.jsonl")
	writeFile(t, roundPath, strings.Join([]string{
		`{"type":"user","sessionId":"s-rnd","agentName":"t-orch","timestamp":"2026-12-13T10:00:30Z","message":{"role":"user","content":"Check round status"}}`,
		`{"type":"assistant","sessionId":"s-rnd","agentName":"t-orch","timestamp":"2026-12-13T10:00:35Z","message":{"id":"cr1","model":"claude-opus","usage":{"input_tokens":500,"output_tokens":5000},"content":[{"type":"text","text":"status ok"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.40}`,
	}, "\n")+"\n")

	in2, err := costs.ReadAttributed(opts)
	if err != nil {
		t.Fatalf("ReadAttributed run 2: %v", err)
	}
	rep2 := costs.BuildBreakdown(in2, []costs.Dimension{costs.DimItem})
	tbl2 := findBreakdownTable(t, rep2, costs.DimItem)
	assertTableReconciles(t, tbl2)
	assertNear(t, "run2 X", findBreakdownRow(t, tbl2, "X").Cost, 0.30)
	assertNear(t, "run2 Y", findBreakdownRow(t, tbl2, "Y").Cost, 0.20)
	assertNear(t, "run2 (round)", findBreakdownRow(t, tbl2, "(round)").Cost, 0.40)
	assertNear(t, "run2 (mixed)", findBreakdownRow(t, tbl2, "(mixed)").Cost, 1.25)
	assertNear(t, "run2 Total", tbl2.Total.Cost, 2.15)
	// Order: X, Y, (round), (mixed).
	if len(tbl2.Rows) != 4 || tbl2.Rows[0].Label != "X" || tbl2.Rows[1].Label != "Y" || tbl2.Rows[2].Label != "(round)" || tbl2.Rows[3].Label != "(mixed)" {
		t.Fatalf("run 2 row order = %+v", tbl2.Rows)
	}

	// Run 3: remove pure-round file and reopen mixed Claude session at 2.00 -> (mixed) = 2.00, Total = 2.50.
	if err := os.Remove(roundPath); err != nil {
		t.Fatal(err)
	}
	reopenLines := strings.Join([]string{
		`{"type":"user","sessionId":"s-mix","agentName":"t-rev","timestamp":"2026-12-13T10:07:00Z","message":{"role":"user","content":"Item Y: delta review"}}`,
		`{"type":"assistant","sessionId":"s-mix","agentName":"t-rev","timestamp":"2026-12-13T10:07:10Z","message":{"id":"cm3","model":"claude-opus","usage":{"input_tokens":500,"output_tokens":10000},"content":[{"type":"text","text":"delta ok"}]}}`,
		`{"type":"cost-state","totalCostUSD":2.00}`,
	}, "\n") + "\n"
	writeFile(t, mixedPath, mixedInitial+reopenLines)

	in3, err := costs.ReadAttributed(opts)
	if err != nil {
		t.Fatalf("ReadAttributed run 3: %v", err)
	}
	rep3 := costs.BuildBreakdown(in3, []costs.Dimension{costs.DimItem})
	tbl3 := findBreakdownTable(t, rep3, costs.DimItem)
	assertTableReconciles(t, tbl3)
	assertNear(t, "run3 X", findBreakdownRow(t, tbl3, "X").Cost, 0.30)
	assertNear(t, "run3 Y", findBreakdownRow(t, tbl3, "Y").Cost, 0.20)
	assertNear(t, "run3 (mixed)", findBreakdownRow(t, tbl3, "(mixed)").Cost, 2.00)
	assertNear(t, "run3 Total", tbl3.Total.Cost, 2.50)
}

func TestCosts_R6_AC4_IndependentPhaseRoleModelBreakdowns(t *testing.T) {
	t.Parallel()

	// Part 1: single closed Claude Code session spending 1.00 across spec and implementation of X
	// with 2 models (main claude-opus + sub-agent claude-haiku) and a team.tsv role.
	t.Run("claude_multi_phase_multi_model_single_item", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
		writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())

		claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))
		writeFile(t, filepath.Join(claudeDir, "s1.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"s1","agentName":"t-impl","timestamp":"2026-12-13T10:00:20Z","message":{"role":"user","content":"Item X: design"}}`,
			`{"type":"assistant","sessionId":"s1","agentName":"t-impl","timestamp":"2026-12-13T10:00:30Z","message":{"id":"m1","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":2000},"content":[{"type":"text","text":"spec work"}]}}`,
			`{"type":"user","sessionId":"s1","agentName":"t-impl","timestamp":"2026-12-13T10:01:20Z","message":{"role":"user","content":"Item X: implement"}}`,
			`{"type":"assistant","sessionId":"s1","agentName":"t-impl","timestamp":"2026-12-13T10:01:30Z","message":{"id":"m2","model":"claude-opus","usage":{"input_tokens":200,"output_tokens":3000},"content":[{"type":"text","text":"impl work"}]}}`,
			`{"type":"cost-state","totalCostUSD":1.00}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "s1", "subagents", "agent-a1.jsonl"),
			`{"type":"assistant","sessionId":"s1","isSidechain":true,"timestamp":"2026-12-13T10:01:40Z","message":{"id":"sub1","model":"claude-haiku","usage":{"input_tokens":50,"output_tokens":1000},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{}}]}}`+"\n")

		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("ReadAttributed: %v", err)
		}
		if len(in.Sessions) != 1 {
			t.Fatalf("got %d sessions, want 1", len(in.Sessions))
		}
		// Zero fabricated per-response Claude costs (agent-session-tracing R2 AC6).
		for i, r := range in.Sessions[0].Responses {
			if r.Cost != nil {
				t.Fatalf("Claude response[%d] must have nil Cost, got %v", i, *r.Cost)
			}
		}

		dims, _ := costs.ParseDimensions("all")
		rep := costs.BuildBreakdown(in, dims)
		for _, dim := range dims {
			tbl := findBreakdownTable(t, rep, dim)
			assertTableReconciles(t, tbl)
			assertNear(t, string(dim)+" Total", tbl.Total.Cost, 1.00)
			if tbl.Total.Responses != 3 || tbl.Total.Tools != 1 || tbl.Total.Output != 6000 {
				t.Fatalf("table %s unexpected totals: %+v", dim, tbl.Total)
			}
		}

		// Item: X = 1.00 (single item across both phases).
		itemTbl := findBreakdownTable(t, rep, costs.DimItem)
		if len(itemTbl.Rows) != 1 || itemTbl.Rows[0].Label != "X" {
			t.Fatalf("By item rows = %+v, want only X", itemTbl.Rows)
		}
		assertNear(t, "item X", itemTbl.Rows[0].Cost, 1.00)

		// Phase: (mixed) = 1.00 (NOT solely implementation).
		phaseTbl := findBreakdownTable(t, rep, costs.DimPhase)
		if len(phaseTbl.Rows) != 1 || phaseTbl.Rows[0].Label != "(mixed)" || phaseTbl.Rows[0].Kind != costs.BucketMixed {
			t.Fatalf("By phase rows = %+v, want only (mixed)", phaseTbl.Rows)
		}
		assertNear(t, "phase (mixed)", phaseTbl.Rows[0].Cost, 1.00)

		// Role: implementer = 1.00.
		roleTbl := findBreakdownTable(t, rep, costs.DimRole)
		if len(roleTbl.Rows) != 1 || roleTbl.Rows[0].Label != "implementer" {
			t.Fatalf("By role rows = %+v, want only implementer", roleTbl.Rows)
		}
		assertNear(t, "role implementer", roleTbl.Rows[0].Cost, 1.00)

		// Model: (mixed) = 1.00 (main claude-opus + sub-agent claude-haiku).
		modelTbl := findBreakdownTable(t, rep, costs.DimModel)
		if len(modelTbl.Rows) != 1 || modelTbl.Rows[0].Label != "(mixed)" || modelTbl.Rows[0].Kind != costs.BucketMixed {
			t.Fatalf("By model rows = %+v, want only (mixed)", modelTbl.Rows)
		}
		assertNear(t, "model (mixed)", modelTbl.Rows[0].Cost, 1.00)
	})

	// Part 2: unlisted agent -> (unassigned), plus multi-phase/multi-model pi session
	// whose responses split natively across phases and models.
	t.Run("unlisted_agent_and_multi_phase_pi", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
		writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())

		piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
		claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))

		// Multi-phase, multi-model pi session (t-spec): 0.15 in spec/pi-m1, 0.35 in implementation/pi-m2.
		writeFile(t, filepath.Join(piDir, "pi-multi.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-spec"}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:20.000Z","message":{"role":"user","content":"Item X: design"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156030000,"usage":{"output":1000,"cost":{"total":0.15}},"content":[]}}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"assistant","model":"pi-m2","timestamp":1797156090000,"usage":{"output":2000,"cost":{"total":0.35}},"content":[]}}`,
		}, "\n")+"\n")

		// Unlisted Claude agent (not in team.tsv) -> role (unassigned), spending 0.60 on Y/implementation/claude-sonnet.
		writeFile(t, filepath.Join(claudeDir, "unlisted.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"s-u","agentName":"ghost-agent","timestamp":"2026-12-13T10:05:40Z","message":{"role":"user","content":"Item Y: work"}}`,
			`{"type":"assistant","sessionId":"s-u","agentName":"ghost-agent","timestamp":"2026-12-13T10:05:45Z","message":{"id":"u1","model":"claude-sonnet","usage":{"output_tokens":4000},"content":[{"type":"text","text":"done"}]}}`,
			`{"type":"cost-state","totalCostUSD":0.60}`,
		}, "\n")+"\n")

		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("ReadAttributed: %v", err)
		}
		for _, s := range in.Sessions {
			if s.Kind == "claude" {
				for _, r := range s.Responses {
					if r.Cost != nil {
						t.Fatalf("Claude response must have nil Cost, got %v", *r.Cost)
					}
				}
			}
		}

		dims, _ := costs.ParseDimensions("all")
		rep := costs.BuildBreakdown(in, dims)
		for _, dim := range dims {
			tbl := findBreakdownTable(t, rep, dim)
			assertTableReconciles(t, tbl)
			assertNear(t, string(dim)+" Total", tbl.Total.Cost, 1.10)
		}

		phaseTbl := findBreakdownTable(t, rep, costs.DimPhase)
		assertNear(t, "phase spec", findBreakdownRow(t, phaseTbl, "spec").Cost, 0.15)
		assertNear(t, "phase implementation", findBreakdownRow(t, phaseTbl, "implementation").Cost, 0.95)

		roleTbl := findBreakdownTable(t, rep, costs.DimRole)
		assertNear(t, "role spec", findBreakdownRow(t, roleTbl, "spec").Cost, 0.50)
		assertNear(t, "role (unassigned)", findBreakdownRow(t, roleTbl, "(unassigned)").Cost, 0.60)

		modelTbl := findBreakdownTable(t, rep, costs.DimModel)
		assertNear(t, "model pi-m1", findBreakdownRow(t, modelTbl, "pi-m1").Cost, 0.15)
		assertNear(t, "model pi-m2", findBreakdownRow(t, modelTbl, "pi-m2").Cost, 0.35)
		assertNear(t, "model claude-sonnet", findBreakdownRow(t, modelTbl, "claude-sonnet").Cost, 0.60)
	})

	// Part 3: missing model on both pi (omits model_change and message.model) and
	// Claude Code (omits message.model) maps to BucketUnattributed label "(unknown)"
	// in ## By model (never "-" or ""), and reconciles with Total.
	t.Run("missing_model_unknown_bucket", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
		writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())

		piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
		claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))

		// pi session with one response omitting model_change and message.model (0.12)
		// and one response with an explicit named model pi-m1 (0.28).
		writeFile(t, filepath.Join(piDir, "pi-nomodel.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl"}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:50.000Z","message":{"role":"user","content":"Item X: work"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","timestamp":1797156120000,"usage":{"output":1000,"cost":{"total":0.12}},"content":[]}}`,
			`{"type":"message","timestamp":"2026-12-13T10:02:10.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156130000,"usage":{"output":2000,"cost":{"total":0.28}},"content":[]}}`,
		}, "\n")+"\n")

		// Claude Code session omitting message.model (ModelAttr == AttributionNone, cost 0.60).
		writeFile(t, filepath.Join(claudeDir, "claude-nomodel.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"s-nm","agentName":"t-rev","timestamp":"2026-12-13T10:03:15Z","message":{"role":"user","content":"Item X: rev"}}`,
			`{"type":"assistant","sessionId":"s-nm","agentName":"t-rev","timestamp":"2026-12-13T10:03:20Z","message":{"id":"nm1","usage":{"output_tokens":3000},"content":[{"type":"text","text":"reviewed"}]}}`,
			`{"type":"cost-state","totalCostUSD":0.60}`,
		}, "\n")+"\n")

		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("ReadAttributed: %v", err)
		}

		rep := costs.BuildBreakdown(in, []costs.Dimension{costs.DimModel})
		modelTbl := findBreakdownTable(t, rep, costs.DimModel)
		assertTableReconciles(t, modelTbl)
		assertNear(t, "model Total", modelTbl.Total.Cost, 1.00)

		if len(modelTbl.Rows) != 2 {
			t.Fatalf("By model rows = %+v, want exactly [pi-m1, (unknown)]", modelTbl.Rows)
		}
		if modelTbl.Rows[0].Label != "pi-m1" || modelTbl.Rows[0].Kind != costs.BucketNamed {
			t.Fatalf("By model row[0] = %+v, want BucketNamed pi-m1", modelTbl.Rows[0])
		}
		assertNear(t, "model pi-m1", modelTbl.Rows[0].Cost, 0.28)

		unk := modelTbl.Rows[1]
		if unk.Label != "(unknown)" || unk.Kind != costs.BucketUnattributed || unk.Responses != 2 || unk.Output != 4000 {
			t.Fatalf("By model row[1] = %+v, want BucketUnattributed (unknown) combining pi + Claude (2 responses, 4000 output)", unk)
		}
		assertNear(t, "model (unknown)", unk.Cost, 0.72)
	})
}

func TestCosts_R6_AC5_UnknownCostsAndCoverageSplit(t *testing.T) {
	t.Parallel()

	// FormatBreakdownCost edge cases.
	costCases := []struct {
		hasKnown bool
		cost     float64
		unknown  int
		want     string
	}{
		{false, 0, 0, ""},
		{false, 0, 1, "?"},
		{false, 0, 3, "?"},
		{true, 0.30, 1, "0.30 +"},
		{true, 0.30, 0, "0.30"},
		{true, -0.0, 0, "0.00"},
		{true, -0.001, 0, "0.00"},
		{true, 0.0, 1, "0.00 +"},
	}
	for _, tc := range costCases {
		if got := costs.FormatBreakdownCost(tc.hasKnown, tc.cost, tc.unknown); got != tc.want {
			t.Errorf("FormatBreakdownCost(%v, %v, %d) = %q, want %q", tc.hasKnown, tc.cost, tc.unknown, got, tc.want)
		}
	}

	root := t.TempDir()
	home := filepath.Join(root, "home")
	factory := filepath.Join(root, "factory")
	writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
	writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())

	piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
	claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))

	// 1. Costed pi (0.30 on X, after --since 10:01).
	writeFile(t, filepath.Join(piDir, "pi-x.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"t-impl"}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: work"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":10000,"cost":{"total":0.30}},"content":[]}}`,
	}, "\n")+"\n")

	// 2. Open Claude without cost-state on X (after --since 10:01).
	writeFile(t, filepath.Join(claudeDir, "open-x.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"s-open-x","agentName":"t-impl","timestamp":"2026-12-13T10:02:10Z","message":{"role":"user","content":"Item X: more"}}`,
		`{"type":"assistant","sessionId":"s-open-x","agentName":"t-impl","timestamp":"2026-12-13T10:02:20Z","message":{"id":"ox1","model":"claude-opus","usage":{"output_tokens":5000},"content":[{"type":"text","text":"working"}]}}`,
	}, "\n")+"\n")

	// 3. Closed mixed Claude (1.25 across X & Y, started after --since 10:01).
	writeFile(t, filepath.Join(claudeDir, "closed-mixed.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"s-cm","agentName":"t-rev","timestamp":"2026-12-13T10:03:15Z","message":{"role":"user","content":"Item X: rev"}}`,
		`{"type":"assistant","sessionId":"s-cm","agentName":"t-rev","timestamp":"2026-12-13T10:03:20Z","message":{"id":"cm1","model":"claude-opus","usage":{"output_tokens":8000},"content":[{"type":"text","text":"ok X"}]}}`,
		`{"type":"user","sessionId":"s-cm","agentName":"t-rev","timestamp":"2026-12-13T10:05:40Z","message":{"role":"user","content":"Item Y: rev"}}`,
		`{"type":"assistant","sessionId":"s-cm","agentName":"t-rev","timestamp":"2026-12-13T10:05:45Z","message":{"id":"cm2","model":"claude-opus","usage":{"output_tokens":8000},"content":[{"type":"text","text":"ok Y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n")+"\n")

	// 4. Closed Claude started BEFORE --since (10:00:40 < 10:01:00) with post---since response on Z.
	writeFile(t, filepath.Join(claudeDir, "before-since-z.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"s-z","agentName":"t-rev","timestamp":"2026-12-13T10:00:35Z","message":{"role":"user","content":"Item Z: early"}}`,
		`{"type":"assistant","sessionId":"s-z","agentName":"t-rev","timestamp":"2026-12-13T10:00:40Z","message":{"id":"z0","model":"claude-opus","usage":{"output_tokens":1000},"content":[{"type":"text","text":"early"}]}}`,
		`{"type":"assistant","sessionId":"s-z","agentName":"t-rev","timestamp":"2026-12-13T10:06:10Z","message":{"id":"z1","model":"claude-opus","usage":{"output_tokens":4000},"content":[{"type":"text","text":"later"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.90}`,
	}, "\n")+"\n")

	since, err := costs.ParseSince("2026-12-13 10:01", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	opts := costs.Options{
		TargetDir: factory,
		Since:     &since,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	}

	// Run A: 4 sessions (2 costed, 2 unknown: 1 open without cost-state, 1 started before --since).
	inA, err := costs.ReadAttributed(opts)
	if err != nil {
		t.Fatalf("ReadAttributed run A: %v", err)
	}
	wantCovA := costs.Coverage{
		TotalSessions:        4,
		CostedSessions:       2,
		UnknownSessions:      2,
		OpenWithoutCostState: 1,
		StartedBeforeSince:   1,
	}
	if inA.Coverage != wantCovA {
		t.Fatalf("run A Coverage = %+v, want %+v", inA.Coverage, wantCovA)
	}
	repA := costs.BuildBreakdown(inA, []costs.Dimension{costs.DimItem})
	tblA := findBreakdownTable(t, repA, costs.DimItem)
	assertTableReconciles(t, tblA)

	rowX := findBreakdownRow(t, tblA, "X")
	if rowX.UnknownSessions != 1 || costs.FormatBreakdownCost(rowX.HasKnownCost, rowX.Cost, rowX.UnknownSessions) != "0.30 +" {
		t.Fatalf("run A X = %+v", rowX)
	}
	rowZ := findBreakdownRow(t, tblA, "Z")
	if rowZ.HasKnownCost || rowZ.UnknownSessions != 1 || costs.FormatBreakdownCost(rowZ.HasKnownCost, rowZ.Cost, rowZ.UnknownSessions) != "?" {
		t.Fatalf("run A Z must be ? (never 0.00): %+v", rowZ)
	}
	rowMix := findBreakdownRow(t, tblA, "(mixed)")
	if rowMix.UnknownSessions != 0 || costs.FormatBreakdownCost(rowMix.HasKnownCost, rowMix.Cost, rowMix.UnknownSessions) != "1.25" {
		t.Fatalf("run A (mixed) = %+v", rowMix)
	}

	var outA bytes.Buffer
	if err := costs.FormatBreakdown(&outA, repA); err != nil {
		t.Fatal(err)
	}
	sA := outA.String()
	for _, want := range []string{
		"| X | 2 | 0 | 15.0K | 0.0K | 0.0K | 0.0K | 1 | 0.30 + |",
		"| Z | 1 | 0 | 4.0K | 0.0K | 0.0K | 0.0K | 1 | ? |",
		"| (mixed) | 2 | 0 | 16.0K | 0.0K | 0.0K | 0.0K | 0 | 1.25 |",
		"| Total | 5 | 0 | 35.0K | 0.0K | 0.0K | 0.0K | 2 | 1.55 + |",
		"Coverage: 2/4 included sessions costed (2 unknown: 1 open without cost-state, 1 started before --since).",
		"+ 2 session(s) are not in the cost: Claude Code writes the cost of a session when the session ends, and for the whole session. A session still open, or one that started before --since, has none here. ? means that none of the agent's sessions has one.",
	} {
		if !strings.Contains(sA, want) {
			t.Fatalf("run A output missing %q:\n%s", want, sA)
		}
	}

	// Run B: add an open mixed Claude session -> (mixed) becomes "1.25 +" with 1 unknown, Coverage = 2/5 (3 unknown: 2 open, 1 before --since).
	writeFile(t, filepath.Join(claudeDir, "open-mixed.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"s-om","agentName":"t-rev","timestamp":"2026-12-13T10:03:40Z","message":{"role":"user","content":"Item X: open"}}`,
		`{"type":"assistant","sessionId":"s-om","agentName":"t-rev","timestamp":"2026-12-13T10:03:45Z","message":{"id":"om1","model":"claude-opus","usage":{"output_tokens":2000},"content":[{"type":"text","text":"open X"}]}}`,
		`{"type":"user","sessionId":"s-om","agentName":"t-rev","timestamp":"2026-12-13T10:05:50Z","message":{"role":"user","content":"Item Y: open"}}`,
		`{"type":"assistant","sessionId":"s-om","agentName":"t-rev","timestamp":"2026-12-13T10:05:55Z","message":{"id":"om2","model":"claude-opus","usage":{"output_tokens":2000},"content":[{"type":"text","text":"open Y"}]}}`,
	}, "\n")+"\n")

	inB, err := costs.ReadAttributed(opts)
	if err != nil {
		t.Fatalf("ReadAttributed run B: %v", err)
	}
	repB := costs.BuildBreakdown(inB, []costs.Dimension{costs.DimItem})
	tblB := findBreakdownTable(t, repB, costs.DimItem)
	assertTableReconciles(t, tblB)
	var outB bytes.Buffer
	if err := costs.FormatBreakdown(&outB, repB); err != nil {
		t.Fatal(err)
	}
	sB := outB.String()
	for _, want := range []string{
		"| (mixed) | 4 | 0 | 20.0K | 0.0K | 0.0K | 0.0K | 1 | 1.25 + |",
		"Coverage: 2/5 included sessions costed (3 unknown: 2 open without cost-state, 1 started before --since).",
		"+ 3 session(s) are not in the cost:",
	} {
		if !strings.Contains(sB, want) {
			t.Fatalf("run B output missing %q:\n%s", want, sB)
		}
	}

	// Run C: unknown-only Total row must format as ? (never 0.00 or 0.00 +) with Total.HasKnownCost == false,
	// both for an open-only session and for a started-before---since-only session.
	t.Run("unknown_only_total_is_question_mark", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name        string
			sessionJSON string
			sinceStr    string
			wantCov     string
		}{
			{
				name: "open_without_cost_state_only",
				sessionJSON: strings.Join([]string{
					`{"type":"user","sessionId":"s-only-open","agentName":"t-impl","timestamp":"2026-12-13T10:02:10Z","message":{"role":"user","content":"Item X: open only"}}`,
					`{"type":"assistant","sessionId":"s-only-open","agentName":"t-impl","timestamp":"2026-12-13T10:02:20Z","message":{"id":"oo1","model":"claude-opus","usage":{"output_tokens":5000},"content":[{"type":"text","text":"working"}]}}`,
				}, "\n") + "\n",
				wantCov: "Coverage: 0/1 included sessions costed (1 unknown: 1 open without cost-state, 0 started before --since).",
			},
			{
				name: "started_before_since_only",
				sessionJSON: strings.Join([]string{
					`{"type":"user","sessionId":"s-only-before","agentName":"t-rev","timestamp":"2026-12-13T10:00:35Z","message":{"role":"user","content":"Item Z: early"}}`,
					`{"type":"assistant","sessionId":"s-only-before","agentName":"t-rev","timestamp":"2026-12-13T10:00:40Z","message":{"id":"ob0","model":"claude-opus","usage":{"output_tokens":1000},"content":[{"type":"text","text":"early"}]}}`,
					`{"type":"assistant","sessionId":"s-only-before","agentName":"t-rev","timestamp":"2026-12-13T10:06:10Z","message":{"id":"ob1","model":"claude-opus","usage":{"output_tokens":5000},"content":[{"type":"text","text":"later"}]}}`,
					`{"type":"cost-state","totalCostUSD":0.90}`,
				}, "\n") + "\n",
				sinceStr: "2026-12-13 10:01",
				wantCov:  "Coverage: 0/1 included sessions costed (1 unknown: 0 open without cost-state, 1 started before --since).",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				subRoot := t.TempDir()
				subHome := filepath.Join(subRoot, "home")
				subFactory := filepath.Join(subRoot, "factory")
				writeFile(t, filepath.Join(subFactory, "board", "events.jsonl"), standardEventsJSONL())
				writeFile(t, filepath.Join(subFactory, "team.tsv"), standardTeamTSV())
				writeFile(t, filepath.Join(subHome, ".claude", "projects", encodeClaude(subFactory), "only.jsonl"), tc.sessionJSON)

				subOpts := costs.Options{
					TargetDir: subFactory,
					LookupEnv: envLookup(map[string]string{"HOME": subHome}),
				}
				if tc.sinceStr != "" {
					ts, err := costs.ParseSince(tc.sinceStr, time.UTC)
					if err != nil {
						t.Fatal(err)
					}
					subOpts.Since = &ts
				}
				subIn, err := costs.ReadAttributed(subOpts)
				if err != nil {
					t.Fatalf("ReadAttributed: %v", err)
				}
				subRep := costs.BuildBreakdown(subIn, []costs.Dimension{costs.DimItem})
				subTbl := findBreakdownTable(t, subRep, costs.DimItem)
				assertTableReconciles(t, subTbl)
				if subTbl.Total.HasKnownCost {
					t.Fatalf("Total.HasKnownCost = true, want false for unknown-only fixture: %+v", subTbl.Total)
				}
				if subTbl.Total.UnknownSessions != 1 {
					t.Fatalf("Total.UnknownSessions = %d, want 1", subTbl.Total.UnknownSessions)
				}
				var subOut bytes.Buffer
				if err := costs.FormatBreakdown(&subOut, subRep); err != nil {
					t.Fatal(err)
				}
				s := subOut.String()
				for _, want := range []string{
					"| Total | 1 | 0 | 5.0K | 0.0K | 0.0K | 0.0K | 1 | ? |",
					tc.wantCov,
					"+ 1 session(s) are not in the cost:",
				} {
					if !strings.Contains(s, want) {
						t.Fatalf("unknown-only output missing %q:\n%s", want, s)
					}
				}
				if strings.Contains(s, "0.00") {
					t.Fatalf("unknown-only output must never print 0.00 or 0.00 +:\n%s", s)
				}
			})
		}
	})
}

func TestCosts_R6_AC6_AbsentEmptyUnreadableContextNoGuessing(t *testing.T) {
	t.Parallel()

	writeSessions := func(t *testing.T, home, factory string) {
		t.Helper()
		piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
		claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))
		writeFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl"}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:50.000Z","message":{"role":"user","content":"Item X: work on wt/repo/core/a.go"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":10000,"cost":{"total":0.40}},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{"path":"wt/repo/core/a.go"}}]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "c1.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"sc","agentName":"t-rev","timestamp":"2026-12-13T10:03:00Z","message":{"role":"user","content":"Item X: review wt/repo/core/a.go"}}`,
			`{"type":"assistant","sessionId":"sc","agentName":"t-rev","timestamp":"2026-12-13T10:03:10Z","message":{"id":"m1","model":"claude-opus","usage":{"output_tokens":20000},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{"file_path":"wt/repo/core/a.go"}}]}}`,
			`{"type":"cost-state","totalCostUSD":0.60}`,
		}, "\n")+"\n")
	}

	assertUncontextualized := func(t *testing.T, home, factory string, wantEvents, wantTeam costs.FileStatus) {
		t.Helper()
		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("ReadAttributed failed: %v", err)
		}
		if in.Context.Events != wantEvents || in.Context.Team != wantTeam {
			t.Fatalf("Context = %+v, want {Events:%q Team:%q}", in.Context, wantEvents, wantTeam)
		}

		dimsAll, _ := costs.ParseDimensions("all")
		repAll := costs.BuildBreakdown(in, dimsAll)
		for _, dim := range dimsAll {
			tbl := findBreakdownTable(t, repAll, dim)
			assertTableReconciles(t, tbl)
			assertNear(t, string(dim)+" Total", tbl.Total.Cost, 1.00)
		}

		// Must NEVER guess item X, any phase, or any role.
		if rows := findBreakdownTable(t, repAll, costs.DimItem).Rows; len(rows) != 1 || rows[0].Label != "(round)" {
			t.Fatalf("By item must be only (round), got %+v", rows)
		}
		if rows := findBreakdownTable(t, repAll, costs.DimPhase).Rows; len(rows) != 1 || rows[0].Label != "(none)" {
			t.Fatalf("By phase must be only (none), got %+v", rows)
		}
		if rows := findBreakdownTable(t, repAll, costs.DimRole).Rows; len(rows) != 1 || rows[0].Label != "(unassigned)" {
			t.Fatalf("By role must be only (unassigned), got %+v", rows)
		}

		var outAll bytes.Buffer
		if err := costs.FormatBreakdown(&outAll, repAll); err != nil {
			t.Fatal(err)
		}
		sAll := outAll.String()
		wantEvNote := "Note: board/events.jsonl is " + string(wantEvents) + "; item and phase attribution are unavailable (shown under (round) and (none))."
		wantTmNote := "Note: team.tsv is " + string(wantTeam) + "; role attribution is unavailable (shown under (unassigned))."
		if !strings.Contains(sAll, wantEvNote) || !strings.Contains(sAll, wantTmNote) {
			t.Fatalf("missing expected context notes (%q, %q):\n%s", wantEvNote, wantTmNote, sAll)
		}
		if strings.Contains(sAll, "| X |") {
			t.Fatalf("output must not guess item X:\n%s", sAll)
		}

		// --by model must print NO spurious context notes.
		repModel := costs.BuildBreakdown(in, []costs.Dimension{costs.DimModel})
		var outModel bytes.Buffer
		if err := costs.FormatBreakdown(&outModel, repModel); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(outModel.String(), "Note:") {
			t.Fatalf("--by model must not print context notes:\n%s", outModel.String())
		}
	}

	t.Run("absent", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		if err := os.MkdirAll(factory, 0o755); err != nil {
			t.Fatal(err)
		}
		writeSessions(t, home, factory)
		assertUncontextualized(t, home, factory, costs.FileAbsent, costs.FileAbsent)
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		writeFile(t, filepath.Join(factory, "board", "events.jsonl"), "   \n\t\n")
		writeFile(t, filepath.Join(factory, "team.tsv"), "\n  \n")
		writeSessions(t, home, factory)
		assertUncontextualized(t, home, factory, costs.FileEmpty, costs.FileEmpty)
	})

	t.Run("unreadable_dirs_and_invalid_utf8", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		// Directories in place of files cause EISDIR for every UID (including root).
		if err := os.MkdirAll(filepath.Join(factory, "board", "events.jsonl"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(factory, "team.tsv"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeSessions(t, home, factory)
		assertUncontextualized(t, home, factory, costs.FileUnreadable, costs.FileUnreadable)

		// Invalid UTF-8 team.tsv is also FileUnreadable (matching sessions.ReadRoles).
		factoryUTF8 := filepath.Join(root, "factory-utf8")
		if err := os.MkdirAll(filepath.Join(factoryUTF8, "board", "events.jsonl"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(factoryUTF8, "team.tsv"), []byte{0xff, 0xfe, '\t', 'a', '\t', 'b'}, 0o644); err != nil {
			t.Fatal(err)
		}
		writeSessions(t, home, factoryUTF8)
		assertUncontextualized(t, home, factoryUTF8, costs.FileUnreadable, costs.FileUnreadable)
	})

	t.Run("unreadable_chmod_000_nonroot", func(t *testing.T) {
		t.Parallel()
		if os.Geteuid() == 0 {
			t.Skip("chmod 000 bypassed under UID 0")
		}
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		evPath := filepath.Join(factory, "board", "events.jsonl")
		tmPath := filepath.Join(factory, "team.tsv")
		writeFile(t, evPath, standardEventsJSONL())
		writeFile(t, tmPath, standardTeamTSV())
		if err := os.Chmod(evPath, 0o000); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(tmPath, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = os.Chmod(evPath, 0o644)
			_ = os.Chmod(tmPath, 0o644)
		})
		writeSessions(t, home, factory)
		assertUncontextualized(t, home, factory, costs.FileUnreadable, costs.FileUnreadable)
	})

	t.Run("zero_value_file_status_no_spurious_note", func(t *testing.T) {
		t.Parallel()
		rep := &costs.BreakdownReport{
			Dimensions: []costs.Dimension{costs.DimItem, costs.DimPhase, costs.DimRole},
			Tables: []costs.BreakdownTable{
				{Dimension: costs.DimItem, Total: costs.BreakdownRow{Label: "Total", HasKnownCost: true, Cost: 1.0}},
			},
			Coverage: costs.Coverage{TotalSessions: 1, CostedSessions: 1},
			Context:  costs.ContextStatus{}, // zero-value FileStatus("")
		}
		var buf bytes.Buffer
		if err := costs.FormatBreakdown(&buf, rep); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buf.String(), "Note:") {
			t.Fatalf("zero-value FileStatus must not print Note lines:\n%s", buf.String())
		}
	})

	t.Run("empty_dimensions_infers_context_from_tables", func(t *testing.T) {
		t.Parallel()
		repItemRole := &costs.BreakdownReport{
			Dimensions: nil, // exercises fallback scanning rep.Tables
			Tables: []costs.BreakdownTable{
				{Dimension: costs.DimItem, Total: costs.BreakdownRow{Label: "Total", HasKnownCost: true, Cost: 1.0}},
				{Dimension: costs.DimRole, Total: costs.BreakdownRow{Label: "Total", HasKnownCost: true, Cost: 1.0}},
			},
			Coverage: costs.Coverage{TotalSessions: 1, CostedSessions: 1},
			Context:  costs.ContextStatus{Events: costs.FileAbsent, Team: costs.FileAbsent},
		}
		var buf bytes.Buffer
		if err := costs.FormatBreakdown(&buf, repItemRole); err != nil {
			t.Fatal(err)
		}
		s := buf.String()
		for _, want := range []string{
			"Note: board/events.jsonl is absent; item and phase attribution are unavailable (shown under (round) and (none)).",
			"Note: team.tsv is absent; role attribution is unavailable (shown under (unassigned)).",
		} {
			if !strings.Contains(s, want) {
				t.Fatalf("empty Dimensions fallback missing %q:\n%s", want, s)
			}
		}

		repModelOnly := &costs.BreakdownReport{
			Dimensions: nil,
			Tables: []costs.BreakdownTable{
				{Dimension: costs.DimModel, Total: costs.BreakdownRow{Label: "Total", HasKnownCost: true, Cost: 1.0}},
			},
			Coverage: costs.Coverage{TotalSessions: 1, CostedSessions: 1},
			Context:  costs.ContextStatus{Events: costs.FileAbsent, Team: costs.FileAbsent},
		}
		var bufModel bytes.Buffer
		if err := costs.FormatBreakdown(&bufModel, repModelOnly); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(bufModel.String(), "Note:") {
			t.Fatalf("empty Dimensions fallback for model-only table must not print Note lines:\n%s", bufModel.String())
		}
	})
}

func TestCosts_R6_AC7_DeterministicSortingAndReconciliation(t *testing.T) {
	t.Parallel()

	// 1. All 6 permutations of closely spaced floats prove transitive strict weak ordering (1 unique order).
	base := []costs.BreakdownRow{
		{Label: "A", Kind: costs.BucketNamed, HasKnownCost: true, Cost: 1.0000000015, Output: 100},
		{Label: "B", Kind: costs.BucketNamed, HasKnownCost: true, Cost: 1.0000000008, Output: 200},
		{Label: "C", Kind: costs.BucketNamed, HasKnownCost: true, Cost: 1.0000000000, Output: 300},
	}
	perms := [][3]int{
		{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0},
	}
	orders := map[string]int{}
	for _, p := range perms {
		rows := []costs.BreakdownRow{base[p[0]], base[p[1]], base[p[2]]}
		costs.SortBreakdownRows(rows)
		key := rows[0].Label + "," + rows[1].Label + "," + rows[2].Label
		orders[key]++
	}
	if len(orders) != 1 {
		t.Fatalf("SortBreakdownRows produced %d distinct orders across 6 permutations (non-transitive): %v", len(orders), orders)
	}

	// 2. IEEE-754 decimal addition drift (0.10 + 0.20 == 0.30000000000000004 vs 0.30) must tie on cost,
	// breaking ties by descending Output then ascending Label; 0.00 sorts before named ?, then unattributed, then (mixed).
	driftRows := []costs.BreakdownRow{
		{Label: "(mixed)", Kind: costs.BucketMixed, HasKnownCost: true, Cost: 9.99, Output: 9999},
		{Label: "(round)", Kind: costs.BucketUnattributed, HasKnownCost: true, Cost: 5.00, Output: 5000},
		{Label: "U-unknown", Kind: costs.BucketNamed, HasKnownCost: false, UnknownSessions: 1, Output: 8000},
		{Label: "Z-zero", Kind: costs.BucketNamed, HasKnownCost: true, Cost: 0.0, Output: 100},
		{Label: "T-tie-b", Kind: costs.BucketNamed, HasKnownCost: true, Cost: 0.30, Output: 500},
		{Label: "T-tie-a", Kind: costs.BucketNamed, HasKnownCost: true, Cost: 0.10 + 0.20, Output: 500},
		{Label: "T-higher-out", Kind: costs.BucketNamed, HasKnownCost: true, Cost: 0.30, Output: 900},
		{Label: "Top", Kind: costs.BucketNamed, HasKnownCost: true, Cost: 1.50, Output: 50},
	}
	costs.SortBreakdownRows(driftRows)
	gotLabels := make([]string, len(driftRows))
	for i, r := range driftRows {
		gotLabels[i] = r.Label
	}
	wantLabels := []string{"Top", "T-higher-out", "T-tie-a", "T-tie-b", "Z-zero", "U-unknown", "(round)", "(mixed)"}
	if !reflect.DeepEqual(gotLabels, wantLabels) {
		t.Fatalf("SortBreakdownRows order:\ngot:  %v\nwant: %v", gotLabels, wantLabels)
	}

	// 3. Full fixture with tied costs, zero-cost pi, unknown-only Claude, round work, and mixed work
	// reconciles every column across all 4 dimensions.
	root := t.TempDir()
	home := filepath.Join(root, "home")
	factory := filepath.Join(root, "factory")
	writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
	writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())

	piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
	claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))

	// pi: 0.10 + 0.20 on X (tied with Y's 0.30, higher output -> X before Y), 0.30 on Y, 0.00 on round.
	writeFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"t-impl"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:05.000Z","message":{"role":"user","content":"Round check"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:08.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156008000,"usage":{"output":500,"cacheWrite":10,"cacheRead":20,"input":30,"cost":{"total":0.0}},"content":[]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:50.000Z","message":{"role":"user","content":"Item X: part 1"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":3000,"cacheWrite":100,"cacheRead":200,"input":300,"cost":{"total":0.10}},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{}}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:02:10.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156130000,"usage":{"output":3000,"cacheWrite":100,"cacheRead":200,"input":300,"cost":{"total":0.20}},"content":[]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:05:40.000Z","message":{"role":"user","content":"Item Y: part 1"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:05:45.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156345000,"usage":{"output":4000,"cacheWrite":50,"cacheRead":60,"input":70,"cost":{"total":0.30}},"content":[]}}`,
	}, "\n")+"\n")

	// Unknown-only Claude on Z.
	writeFile(t, filepath.Join(claudeDir, "open-z.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"sz","agentName":"t-rev","timestamp":"2026-12-13T10:06:05Z","message":{"role":"user","content":"Item Z: open"}}`,
		`{"type":"assistant","sessionId":"sz","agentName":"t-rev","timestamp":"2026-12-13T10:06:10Z","message":{"id":"z1","model":"claude-opus","usage":{"output_tokens":9000,"cache_creation_input_tokens":10,"cache_read_input_tokens":20,"input_tokens":30},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{}}]}}`,
	}, "\n")+"\n")

	// Closed mixed Claude across X & Y (1.25).
	writeFile(t, filepath.Join(claudeDir, "mixed.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:03:15Z","message":{"role":"user","content":"Item X: rev"}}`,
		`{"type":"assistant","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:03:20Z","message":{"id":"m1","model":"claude-opus","usage":{"output_tokens":2000,"input_tokens":40},"content":[]}}`,
		`{"type":"user","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:05:50Z","message":{"role":"user","content":"Item Y: rev"}}`,
		`{"type":"assistant","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:05:55Z","message":{"id":"m2","model":"claude-opus","usage":{"output_tokens":2000,"input_tokens":50},"content":[]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n")+"\n")

	in, err := costs.ReadAttributed(costs.Options{
		TargetDir: factory,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("ReadAttributed: %v", err)
	}
	dimsAll, _ := costs.ParseDimensions("all")
	rep := costs.BuildBreakdown(in, dimsAll)

	// Every dimension reconciles to exact same overall totals:
	// Responses=7, Tools=2, Output=23500, CacheWrite=270, CacheRead=500, Input=820, UnknownSessions=1, Cost=1.85.
	for _, dim := range dimsAll {
		tbl := findBreakdownTable(t, rep, dim)
		assertTableReconciles(t, tbl)
		if tbl.Total.Responses != 7 || tbl.Total.Tools != 2 || tbl.Total.Output != 23500 ||
			tbl.Total.CacheWrite != 270 || tbl.Total.CacheRead != 500 || tbl.Total.Input != 820 ||
			tbl.Total.UnknownSessions != 1 || !tbl.Total.HasKnownCost {
			t.Fatalf("table %s unexpected totals: %+v", dim, tbl.Total)
		}
		assertNear(t, string(dim)+" Total cost", tbl.Total.Cost, 1.85)
	}

	itemTbl := findBreakdownTable(t, rep, costs.DimItem)
	gotItemOrder := make([]string, len(itemTbl.Rows))
	for i, r := range itemTbl.Rows {
		gotItemOrder[i] = r.Label
	}
	// X (0.30, 6000) before Y (0.30, 4000) before Z (?) before (round) (0.00) before (mixed) (1.25).
	wantItemOrder := []string{"X", "Y", "Z", "(round)", "(mixed)"}
	if !reflect.DeepEqual(gotItemOrder, wantItemOrder) {
		t.Fatalf("By item order:\ngot:  %v\nwant: %v", gotItemOrder, wantItemOrder)
	}

	// 4. bucketKey{kind, label} collision separation: a real model literally named "(unknown)"
	// stays in BucketNamed separate from a missing-model response in BucketUnattributed "(unknown)".
	colRoot := t.TempDir()
	colHome := filepath.Join(colRoot, "home")
	colFactory := filepath.Join(colRoot, "factory")
	writeFile(t, filepath.Join(colFactory, "board", "events.jsonl"), standardEventsJSONL())
	writeFile(t, filepath.Join(colFactory, "team.tsv"), standardTeamTSV())
	writeFile(t, filepath.Join(colHome, ".pi", "agent", "sessions", encodePi(colFactory), "collide.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"t-impl"}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:50.000Z","message":{"role":"user","content":"Item X: work"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"(unknown)","timestamp":1797156120000,"usage":{"output":1000,"cost":{"total":0.25}},"content":[]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:02:10.000Z","message":{"role":"assistant","timestamp":1797156130000,"usage":{"output":2000,"cost":{"total":0.75}},"content":[]}}`,
	}, "\n")+"\n")
	colIn, err := costs.ReadAttributed(costs.Options{
		TargetDir: colFactory,
		LookupEnv: envLookup(map[string]string{"HOME": colHome}),
	})
	if err != nil {
		t.Fatalf("ReadAttributed(bucketKey collision): %v", err)
	}
	colTbl := findBreakdownTable(t, costs.BuildBreakdown(colIn, []costs.Dimension{costs.DimModel}), costs.DimModel)
	assertTableReconciles(t, colTbl)
	if len(colTbl.Rows) != 2 {
		t.Fatalf("bucketKey collision rows = %+v, want 2 separate rows", colTbl.Rows)
	}
	if colTbl.Rows[0].Kind != costs.BucketNamed || colTbl.Rows[0].Label != "(unknown)" {
		t.Fatalf("row[0] = %+v, want BucketNamed (unknown)", colTbl.Rows[0])
	}
	assertNear(t, "named (unknown)", colTbl.Rows[0].Cost, 0.25)
	if colTbl.Rows[1].Kind != costs.BucketUnattributed || colTbl.Rows[1].Label != "(unknown)" {
		t.Fatalf("row[1] = %+v, want BucketUnattributed (unknown)", colTbl.Rows[1])
	}
	assertNear(t, "unattributed (unknown)", colTbl.Rows[1].Cost, 0.75)
}

func formatBreakdownSection(t *testing.T, out, heading string) string {
	t.Helper()
	idx := strings.Index(out, heading+"\n")
	if idx < 0 {
		t.Fatalf("section %q not found in:\n%s", heading, out)
	}
	rest := out[idx+len(heading)+1:]
	end := len(rest)
	for _, marker := range []string{"\n## By ", "\nCoverage: "} {
		if i := strings.Index(rest, marker); i >= 0 && i < end {
			end = i
		}
	}
	return rest[:end]
}

func setupTwoAgentSameRoleFixture(t *testing.T, costEach float64) (home, factory string) {
	t.Helper()
	root := t.TempDir()
	home = filepath.Join(root, "home")
	factory = filepath.Join(root, "factory")
	writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
	teamTSV := strings.Join([]string{
		"# name\trole\tcli\tmodel",
		"t-orch\torchestrator\tpi\tpi-m1",
		"t-impl1\timplementer\tpi\tpi-m1",
		"t-impl2\timplementer\tpi\tpi-m2",
	}, "\n") + "\n"
	writeFile(t, filepath.Join(factory, "team.tsv"), teamTSV)

	piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
	// Agent 1: X during spec phase (10:00:30Z), model pi-m1.
	writeFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"t-impl1"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:20.000Z","message":{"role":"user","content":"Item X: design"}}`,
		fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:00:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156030000,"usage":{"output":499940,"cacheWrite":140,"cacheRead":160,"input":140,"cost":{"total":%.3f}},"content":[]}}`, costEach),
	}, "\n")+"\n")
	// Agent 2: X during implementation phase (10:01:30Z), model pi-m2.
	writeFile(t, filepath.Join(piDir, "p2.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"t-impl2"}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:20.000Z","message":{"role":"user","content":"Item X: implement"}}`,
		fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"assistant","model":"pi-m2","timestamp":1797156090000,"usage":{"output":499940,"cacheWrite":140,"cacheRead":160,"input":140,"cost":{"total":%.3f}},"content":[]}}`, costEach),
	}, "\n")+"\n")
	return home, factory
}

func TestCosts_R6_AC8_BreakdownSignedRoundingNotes(t *testing.T) {
	t.Parallel()

	dimsAll, err := costs.ParseDimensions("all")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name         string
		costEach     float64
		wantRowCost  string
		wantCostDiff string
	}{
		{"positive_0.014", 0.014, "0.01", "+0.01"},
		{"negative_0.016", 0.016, "0.02", "-0.01"},
	} {
		home, factory := setupTwoAgentSameRoleFixture(t, tc.costEach)
		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("%s ReadAttributed: %v", tc.name, err)
		}
		var buf bytes.Buffer
		if err := costs.FormatBreakdown(&buf, costs.BuildBreakdown(in, dimsAll)); err != nil {
			t.Fatalf("%s FormatBreakdown: %v", tc.name, err)
		}
		out := buf.String()

		// By item and By role each have a single 0.03 row -> zero rounding note.
		for _, heading := range []string{"## By item", "## By role"} {
			sec := formatBreakdownSection(t, out, heading)
			if strings.Contains(sec, "Rounding difference") {
				t.Fatalf("%s: %s should have no rounding note:\n%s", tc.name, heading, sec)
			}
			if !strings.Contains(sec, "| Total | 2 | 0 | 999.9K | 0.3K | 0.3K | 0.3K | 0 | 0.03 |") {
				t.Fatalf("%s: %s missing authoritative Total row:\n%s", tc.name, heading, sec)
			}
		}

		// By phase and By model each have two rows with diffs across all five rounded columns.
		for _, heading := range []string{"## By phase", "## By model"} {
			sec := formatBreakdownSection(t, out, heading)
			wantNote := fmt.Sprintf(
				"Rounding difference in %s (displayed total minus sum of displayed known values): columns Output +0.1K, Cache written +0.1K, Cache read -0.1K, Input +0.1K, Known cost (est.) %s.",
				heading, tc.wantCostDiff,
			)
			if !strings.Contains(sec, "\n\n"+wantNote) {
				t.Fatalf("%s: %s missing expected note separated by blank line:\nwant: %s\ngot:\n%s", tc.name, heading, wantNote, sec)
			}
			if !strings.Contains(sec, "| Total | 2 | 0 | 999.9K | 0.3K | 0.3K | 0.3K | 0 | 0.03 |") {
				t.Fatalf("%s: %s authoritative Total altered:\n%s", tc.name, heading, sec)
			}
			// Verify no rounding row was added inside the Markdown table.
			tableRows := 0
			for _, line := range strings.Split(sec, "\n") {
				if strings.HasPrefix(line, "| ") {
					tableRows++
					if strings.Contains(strings.ToLower(line), "rounding") {
						t.Fatalf("%s: %s added rounding row inside table: %q", tc.name, heading, line)
					}
				}
			}
			// header + separator + 2 data rows + Total = 5 lines.
			if tableRows != 5 {
				t.Fatalf("%s: %s table row line count = %d, want 5\n%s", tc.name, heading, tableRows, sec)
			}
			if !strings.Contains(sec, "| "+tc.wantRowCost+" |") {
				t.Fatalf("%s: %s missing displayed row cost %q:\n%s", tc.name, heading, tc.wantRowCost, sec)
			}
		}
	}
}

func TestCosts_R6_AC9_ZeroDiffAndDefaultCostsUnchanged(t *testing.T) {
	t.Parallel()

	dimsAll, _ := costs.ParseDimensions("all")

	// 1. Exact sum 0.25 + 0.05 = 0.30 and exact token sums -> zero rounding notes.
	for _, tc := range []struct {
		name  string
		cost1 float64
		cost2 float64
		tok   int
	}{
		{"exact_0.25_plus_0.05", 0.25, 0.05, 1000},
		{"all_zero", 0.00, 0.00, 0},
	} {
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
		writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())
		piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
		writeFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl"}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:20.000Z","message":{"role":"user","content":"Item X: design"}}`,
			fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:00:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156030000,"usage":{"output":%d,"cacheWrite":%d,"cacheRead":%d,"input":%d,"cost":{"total":%.2f}},"content":[]}}`, tc.tok, tc.tok, tc.tok, tc.tok, tc.cost1),
			`{"type":"message","timestamp":"2026-12-13T10:01:20.000Z","message":{"role":"user","content":"Item Y: implement"}}`,
			fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"assistant","model":"pi-m2","timestamp":1797156090000,"usage":{"output":%d,"cacheWrite":%d,"cacheRead":%d,"input":%d,"cost":{"total":%.2f}},"content":[]}}`, tc.tok, tc.tok, tc.tok, tc.tok, tc.cost2),
		}, "\n")+"\n")
		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("%s ReadAttributed: %v", tc.name, err)
		}
		var buf bytes.Buffer
		if err := costs.FormatBreakdown(&buf, costs.BuildBreakdown(in, dimsAll)); err != nil {
			t.Fatalf("%s FormatBreakdown: %v", tc.name, err)
		}
		if strings.Contains(buf.String(), "Rounding difference") {
			t.Fatalf("%s should emit no rounding note:\n%s", tc.name, buf.String())
		}
	}

	// 2. Default costs.Format (without --by) on the two-agent 0.014 + 0.014 fixture renders
	// two 0.01 agent rows against Total 0.03 with zero rounding note (byte-identical to R4.AC1).
	home, factory := setupTwoAgentSameRoleFixture(t, 0.014)
	rep, err := costs.Read(costs.Options{
		TargetDir: factory,
		LookupEnv: envLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("default Read: %v", err)
	}
	var defBuf bytes.Buffer
	if err := costs.Format(&defBuf, rep, time.UTC); err != nil {
		t.Fatalf("default Format: %v", err)
	}
	defOut := defBuf.String()
	wantHeader := "| Agent | CLI | Models | Sessions | From | To | Responses | Tool calls | Output | Cache written | Cache read | Input | Compactions | Cost (est.) |"
	if !strings.HasPrefix(defOut, wantHeader+"\n") {
		t.Fatalf("default Format missing 14-column header:\n%s", defOut)
	}
	if !strings.Contains(defOut, "| t-impl1 | pi | pi-m1 | 1 | 2026-12-13 10:00 | 2026-12-13 10:00 | 1 | 0 | 499.9K | 0.1K | 0.2K | 0.1K | 0 | 0.01 |") ||
		!strings.Contains(defOut, "| t-impl2 | pi | pi-m2 | 1 | 2026-12-13 10:01 | 2026-12-13 10:01 | 1 | 0 | 499.9K | 0.1K | 0.2K | 0.1K | 0 | 0.01 |") ||
		!strings.Contains(defOut, "| Total | | | 2 | 2026-12-13 10:00 | 2026-12-13 10:01 | 2 | 0 | 999.9K | 0.3K | 0.3K | 0.3K | 0 | 0.03 |") {
		t.Fatalf("default Format rows/Total unexpected:\n%s", defOut)
	}
	if strings.Contains(defOut, "Rounding difference") {
		t.Fatalf("default Format must not emit any rounding note:\n%s", defOut)
	}
}

func TestCosts_R6_AC10_UnknownPartialRoundMixedAndSince(t *testing.T) {
	t.Parallel()

	// (a) Unknown-only ? table omits cost rounding note while still reconciling token columns.
	{
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
		writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())
		claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))
		writeFile(t, filepath.Join(claudeDir, "open-x.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"ox","agentName":"t-rev","timestamp":"2026-12-13T10:01:10Z","message":{"role":"user","content":"Item X: open"}}`,
			`{"type":"assistant","sessionId":"ox","agentName":"t-rev","timestamp":"2026-12-13T10:01:20Z","message":{"id":"ox1","model":"claude-opus","usage":{"output_tokens":140},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "open-y.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"oy","agentName":"t-rev","timestamp":"2026-12-13T10:05:40Z","message":{"role":"user","content":"Item Y: open"}}`,
			`{"type":"assistant","sessionId":"oy","agentName":"t-rev","timestamp":"2026-12-13T10:05:45Z","message":{"id":"oy1","model":"claude-opus","usage":{"output_tokens":140},"content":[]}}`,
		}, "\n")+"\n")

		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("(a) ReadAttributed: %v", err)
		}
		var buf bytes.Buffer
		if err := costs.FormatBreakdown(&buf, costs.BuildBreakdown(in, []costs.Dimension{costs.DimItem})); err != nil {
			t.Fatalf("(a) FormatBreakdown: %v", err)
		}
		out := buf.String()
		if !strings.Contains(out, "| Total | 2 | 0 | 0.3K | 0.0K | 0.0K | 0.0K | 2 | ? |") {
			t.Fatalf("(a) expected unknown-only Total ?:\n%s", out)
		}
		wantNote := "Rounding difference in ## By item (displayed total minus sum of displayed known values): column Output +0.1K."
		if !strings.Contains(out, wantNote) {
			t.Fatalf("(a) expected token rounding note without cost:\nwant: %s\ngot:\n%s", wantNote, out)
		}
		if strings.Contains(out, "Known cost (est.) +") || strings.Contains(out, "Known cost (est.) -") {
			t.Fatalf("(a) unknown-only table must not emit cost rounding note:\n%s", out)
		}
	}

	// (b) --since run: 0.01 + (0.014 pi + open Claude on X), 0.01 (0.014 pi on Y), and ? (closed Claude started before --since on Z)
	// against Total 0.03 + -> +0.01 for Known cost (est.) with exact Coverage split and missing-cost note.
	{
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
		writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())
		piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
		claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))

		writeFile(t, filepath.Join(piDir, "px.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl"}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:20.000Z","message":{"role":"user","content":"Item X: work"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156090000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(piDir, "py.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl"}`,
			`{"type":"message","timestamp":"2026-12-13T10:05:35.000Z","message":{"role":"user","content":"Item Y: work"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:05:40.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156340000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "open-x.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"cx","agentName":"t-rev","timestamp":"2026-12-13T10:02:00Z","message":{"role":"user","content":"Item X: open"}}`,
			`{"type":"assistant","sessionId":"cx","agentName":"t-rev","timestamp":"2026-12-13T10:02:10Z","message":{"id":"cx1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "before-since-z.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"cz","agentName":"t-rev","timestamp":"2026-12-13T10:00:20Z","message":{"role":"user","content":"Item Z: early"}}`,
			`{"type":"assistant","sessionId":"cz","agentName":"t-rev","timestamp":"2026-12-13T10:00:30Z","message":{"id":"cz0","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			`{"type":"user","sessionId":"cz","agentName":"t-rev","timestamp":"2026-12-13T10:06:05Z","message":{"role":"user","content":"Item Z: after"}}`,
			`{"type":"assistant","sessionId":"cz","agentName":"t-rev","timestamp":"2026-12-13T10:06:10Z","message":{"id":"cz1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			`{"type":"cost-state","totalCostUSD":1.00}`,
		}, "\n")+"\n")

		since := time.Date(2026, 12, 13, 10, 1, 0, 0, time.UTC)
		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			Since:     &since,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("(b) ReadAttributed: %v", err)
		}
		var buf bytes.Buffer
		if err := costs.FormatBreakdown(&buf, costs.BuildBreakdown(in, []costs.Dimension{costs.DimItem})); err != nil {
			t.Fatalf("(b) FormatBreakdown: %v", err)
		}
		out := buf.String()
		for _, want := range []string{
			"| X | 2 | 0 | 2.0K | 0.0K | 0.0K | 0.0K | 1 | 0.01 + |",
			"| Y | 1 | 0 | 1.0K | 0.0K | 0.0K | 0.0K | 0 | 0.01 |",
			"| Z | 1 | 0 | 1.0K | 0.0K | 0.0K | 0.0K | 1 | ? |",
			"| Total | 4 | 0 | 4.0K | 0.0K | 0.0K | 0.0K | 2 | 0.03 + |",
			"Rounding difference in ## By item (displayed total minus sum of displayed known values): column Known cost (est.) +0.01.",
			"Coverage: 2/4 included sessions costed (2 unknown: 1 open without cost-state, 1 started before --since).",
			"+ 2 session(s) are not in the cost:",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("(b) missing %q:\n%s", want, out)
			}
		}
	}

	// (c) 0.30 + and ? totaling 0.30 + prints no cost rounding note.
	{
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
		writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())
		piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
		claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))
		writeFile(t, filepath.Join(piDir, "px.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl"}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:20.000Z","message":{"role":"user","content":"Item X: work"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156090000,"usage":{"output":1000,"cost":{"total":0.30}},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "open-x.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"ox","agentName":"t-rev","timestamp":"2026-12-13T10:02:00Z","message":{"role":"user","content":"Item X: open"}}`,
			`{"type":"assistant","sessionId":"ox","agentName":"t-rev","timestamp":"2026-12-13T10:02:10Z","message":{"id":"ox1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "open-y.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"oy","agentName":"t-rev","timestamp":"2026-12-13T10:05:40Z","message":{"role":"user","content":"Item Y: open"}}`,
			`{"type":"assistant","sessionId":"oy","agentName":"t-rev","timestamp":"2026-12-13T10:05:45Z","message":{"id":"oy1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
		}, "\n")+"\n")
		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("(c) ReadAttributed: %v", err)
		}
		var buf bytes.Buffer
		if err := costs.FormatBreakdown(&buf, costs.BuildBreakdown(in, []costs.Dimension{costs.DimItem})); err != nil {
			t.Fatalf("(c) FormatBreakdown: %v", err)
		}
		out := buf.String()
		if !strings.Contains(out, "| X | 2 | 0 | 2.0K | 0.0K | 0.0K | 0.0K | 1 | 0.30 + |") ||
			!strings.Contains(out, "| Y | 1 | 0 | 1.0K | 0.0K | 0.0K | 0.0K | 1 | ? |") ||
			!strings.Contains(out, "| Total | 3 | 0 | 3.0K | 0.0K | 0.0K | 0.0K | 2 | 0.30 + |") {
			t.Fatalf("(c) unexpected rows:\n%s", out)
		}
		if strings.Contains(out, "Rounding difference") {
			t.Fatalf("(c) should emit no rounding note:\n%s", out)
		}
	}

	// (d) (round) 0.014 + (mixed) 0.014 totaling 0.03 -> +0.01 for Known cost (est.).
	{
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
		writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())
		piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))
		claudeDir := filepath.Join(home, ".claude", "projects", encodeClaude(factory))
		writeFile(t, filepath.Join(piDir, "round.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-orch"}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:05.000Z","message":{"role":"user","content":"Check round status"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:08.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156008000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
		}, "\n")+"\n")
		writeFile(t, filepath.Join(claudeDir, "mixed.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:01:20Z","message":{"role":"user","content":"Item X: rev"}}`,
			`{"type":"assistant","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:01:30Z","message":{"id":"m1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			`{"type":"user","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:05:40Z","message":{"role":"user","content":"Item Y: rev"}}`,
			`{"type":"assistant","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:05:45Z","message":{"id":"m2","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			`{"type":"cost-state","totalCostUSD":0.014}`,
		}, "\n")+"\n")
		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("(d) ReadAttributed: %v", err)
		}
		var buf bytes.Buffer
		if err := costs.FormatBreakdown(&buf, costs.BuildBreakdown(in, []costs.Dimension{costs.DimItem})); err != nil {
			t.Fatalf("(d) FormatBreakdown: %v", err)
		}
		out := buf.String()
		for _, want := range []string{
			"| (round) | 1 | 0 | 1.0K | 0.0K | 0.0K | 0.0K | 0 | 0.01 |",
			"| (mixed) | 2 | 0 | 2.0K | 0.0K | 0.0K | 0.0K | 0 | 0.01 |",
			"| Total | 3 | 0 | 3.0K | 0.0K | 0.0K | 0.0K | 0 | 0.03 |",
			"Rounding difference in ## By item (displayed total minus sum of displayed known values): column Known cost (est.) +0.01.",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("(d) missing %q:\n%s", want, out)
			}
		}
	}
}

func TestCosts_R6_AC11_KMBoundaryTokenRounding(t *testing.T) {
	t.Parallel()

	runCase := func(t *testing.T, name string, outputs []int64, wantNote string, wantTotalCell string) {
		t.Helper()
		root := t.TempDir()
		home := filepath.Join(root, "home")
		factory := filepath.Join(root, "factory")
		writeFile(t, filepath.Join(factory, "board", "events.jsonl"), standardEventsJSONL())
		writeFile(t, filepath.Join(factory, "team.tsv"), standardTeamTSV())
		piDir := filepath.Join(home, ".pi", "agent", "sessions", encodePi(factory))

		items := []string{"X", "Y", "Z"}
		times := []struct {
			user string
			asst string
			ms   int64
		}{
			{"2026-12-13T10:01:20.000Z", "2026-12-13T10:01:30.000Z", 1797156090000},
			{"2026-12-13T10:05:35.000Z", "2026-12-13T10:05:40.000Z", 1797156340000},
			{"2026-12-13T10:06:05.000Z", "2026-12-13T10:06:10.000Z", 1797156370000},
		}
		lines := []string{`{"type":"session_info","name":"t-impl"}`}
		for i, outTok := range outputs {
			lines = append(lines,
				fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"user","content":"Item %s: work"}}`, times[i].user, items[i]),
				fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"assistant","model":"pi-m1","timestamp":%d,"usage":{"output":%d,"cost":{"total":0.10}},"content":[]}}`, times[i].asst, times[i].ms, outTok),
			)
		}
		writeFile(t, filepath.Join(piDir, "p.jsonl"), strings.Join(lines, "\n")+"\n")

		in, err := costs.ReadAttributed(costs.Options{
			TargetDir: factory,
			LookupEnv: envLookup(map[string]string{"HOME": home}),
		})
		if err != nil {
			t.Fatalf("%s ReadAttributed: %v", name, err)
		}
		var buf bytes.Buffer
		if err := costs.FormatBreakdown(&buf, costs.BuildBreakdown(in, []costs.Dimension{costs.DimItem})); err != nil {
			t.Fatalf("%s FormatBreakdown: %v", name, err)
		}
		out := buf.String()
		if !strings.Contains(out, "| Total | "+fmt.Sprintf("%d", len(outputs))+" | 0 | "+wantTotalCell+" |") {
			t.Fatalf("%s missing Total output cell %q:\n%s", name, wantTotalCell, out)
		}
		if wantNote == "" {
			if strings.Contains(out, "Rounding difference") {
				t.Fatalf("%s expected no rounding note:\n%s", name, out)
			}
		} else if !strings.Contains(out, wantNote) {
			t.Fatalf("%s missing expected note:\nwant: %s\ngot:\n%s", name, wantNote, out)
		}
	}

	runCase(t, "below_1M_999880", []int64{499940, 499940},
		"Rounding difference in ## By item (displayed total minus sum of displayed known values): column Output +0.1K.",
		"999.9K")
	runCase(t, "boundary_999999_zero_diff", []int64{499940, 500059},
		"",
		"1000.0K")
	runCase(t, "above_1M_1002000", []int64{334000, 334000, 334000},
		"Rounding difference in ## By item (displayed total minus sum of displayed known values): column Output +0.01M.",
		"1.00M")
}
