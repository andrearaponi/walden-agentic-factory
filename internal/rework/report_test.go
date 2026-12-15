package rework

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/costs"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"
)

func encodePiFolder(p string) string {
	trimmed := strings.TrimLeft(p, string(filepath.Separator))
	var b strings.Builder
	b.WriteString("--")
	for _, r := range trimmed {
		if r == '/' || r == '\\' || r == ':' {
			b.WriteByte('-')
		} else {
			b.WriteRune(r)
		}
	}
	b.WriteString("--")
	return b.String()
}

func encodeClaudeFolder(p string) string {
	var b strings.Builder
	for _, r := range p {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func mapLookup(kv map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := kv[k]
		return v, ok
	}
}

func standardReworkEvents() string {
	return strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"test-r10","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"feat-x","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/core","branch":"core","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"feat-y","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/ui","branch":"ui","base":"main"}]},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:00:03.000Z","actor":"orch","type":"item.added","item":"Z","ref":null,"data":{"title":"Item Z","kind":"feature","feature":"feat-z","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/docs","branch":"docs","base":"main"}]},"text":""}`,
		// X: implementation [10:01:00, 10:03:00], review round 1 [10:03:10, 10:03:30], fixes [10:04:00, 10:05:10]
		`{"seq":5,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:03:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"repo":"111aaaa"}},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:03:10.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:03:30.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"repo":"111aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"fix bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":9,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
		`{"seq":10,"at":"2026-12-13T10:05:10.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"fixes","commits":{"repo":"111bbbb"}},"text":""}`,
		// Y: implementation [10:05:30, 10:06:30], clean review [10:06:40, 10:07:00], clean delta [10:07:10, 10:07:40]
		`{"seq":11,"at":"2026-12-13T10:05:30.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{"seq":12,"at":"2026-12-13T10:06:30.000Z","actor":"impl1","type":"step.done","item":"Y","ref":null,"data":{"step":"implementation","commits":{"repo":"222aaaa"}},"text":""}`,
		`{"seq":13,"at":"2026-12-13T10:06:40.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{"seq":14,"at":"2026-12-13T10:07:00.000Z","actor":"rev1","type":"review.round","item":"Y","ref":null,"data":{"round":1,"on":"code","commits":{"repo":"222aaaa"},"findings":[],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
		`{"seq":15,"at":"2026-12-13T10:07:10.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"rev1","step":"delta","on":"code"},"text":""}`,
		`{"seq":16,"at":"2026-12-13T10:07:40.000Z","actor":"rev1","type":"review.round","item":"Y","ref":null,"data":{"round":2,"delta":true,"on":"code","commits":{"repo":"222bbbb"},"findings":[],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
		// Z: design [10:08:00, 10:09:00], round0 [10:09:10, 10:09:30], fixes (round 0) [10:10:00, 10:11:00], follow-up round0 [10:11:10, 10:11:40]
		`{"seq":17,"at":"2026-12-13T10:08:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"spec1","step":"design"},"text":""}`,
		`{"seq":18,"at":"2026-12-13T10:09:00.000Z","actor":"spec1","type":"step.done","item":"Z","ref":null,"data":{"step":"design"},"text":""}`,
		`{"seq":19,"at":"2026-12-13T10:09:10.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"rev1","step":"round0","on":"design"},"text":""}`,
		`{"seq":20,"at":"2026-12-13T10:09:30.000Z","actor":"rev1","type":"review.round","item":"Z","ref":null,"data":{"round":0,"on":"design","commits":{"repo":"333aaaa"},"findings":[{"id":"0.1","severity":"major","owner":"spec1","place":"design.md:1","title":"gap"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":21,"at":"2026-12-13T10:10:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"spec1","step":"fixes"},"text":""}`,
		`{"seq":22,"at":"2026-12-13T10:11:00.000Z","actor":"spec1","type":"step.done","item":"Z","ref":null,"data":{"step":"fixes"},"text":""}`,
		`{"seq":23,"at":"2026-12-13T10:11:10.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"rev1","step":"round0","on":"design"},"text":""}`,
		`{"seq":24,"at":"2026-12-13T10:11:40.000Z","actor":"rev1","type":"review.round","item":"Z","ref":null,"data":{"round":0,"on":"design","commits":{"repo":"333bbbb"},"findings":[],"closes":["0.1"],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
	}, "\n") + "\n"
}

func standardTeam() string {
	return strings.Join([]string{
		"# name\trole\tcli\tmodel",
		"orch\torchestrator\tpi\tpi-m1",
		"spec1\tspec\tpi\tpi-m1",
		"impl1\timplementer\tpi\tpi-m1",
		"rev1\treviewer\tclaude\tclaude-opus",
	}, "\n") + "\n"
}

func formatMarkdown(t *testing.T, rep *Report) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Format(&buf, rep); err != nil {
		t.Fatalf("Format: %v", err)
	}
	return buf.String()
}

func findCategoryRow(t *testing.T, rep *Report, cat Category) CategoryRow {
	t.Helper()
	for _, r := range rep.Categories {
		if r.Category == cat {
			return r
		}
	}
	t.Fatalf("category %q not found in %+v", cat, rep.Categories)
	return CategoryRow{}
}

func findItemRow(t *testing.T, rep *Report, label string) ItemRow {
	t.Helper()
	for _, r := range rep.Items {
		if r.Label == label {
			return r
		}
	}
	t.Fatalf("item %q not found in %+v", label, rep.Items)
	return ItemRow{}
}

func assertTwoWayReconciliation(t *testing.T, rep *Report) {
	t.Helper()
	// 1. Category rows sum to CategoryTotal
	var sumCat CategoryRow
	for _, r := range rep.Categories {
		sumCat.Responses += r.Responses
		sumCat.Tools += r.Tools
		sumCat.Output += r.Output
		sumCat.CacheWrite += r.CacheWrite
		sumCat.CacheRead += r.CacheRead
		sumCat.Input += r.Input
		sumCat.UnknownSessions += r.UnknownSessions
		if r.HasKnownCost {
			sumCat.HasKnownCost = true
			sumCat.Cost += r.Cost
		}
	}
	if sumCat.Responses != rep.CategoryTotal.Responses ||
		sumCat.Tools != rep.CategoryTotal.Tools ||
		sumCat.Output != rep.CategoryTotal.Output ||
		sumCat.CacheWrite != rep.CategoryTotal.CacheWrite ||
		sumCat.CacheRead != rep.CategoryTotal.CacheRead ||
		sumCat.Input != rep.CategoryTotal.Input ||
		sumCat.UnknownSessions != rep.CategoryTotal.UnknownSessions ||
		sumCat.HasKnownCost != rep.CategoryTotal.HasKnownCost ||
		math.Abs(sumCat.Cost-rep.CategoryTotal.Cost) > 1e-9 {
		t.Fatalf("By category does not reconcile with Total:\nsum:   %+v\ntotal: %+v", sumCat, rep.CategoryTotal)
	}

	// 2. Every item row reconciles horizontally across the 7 category cells
	colTotals := make(map[Category]CostCell)
	var itemGrand CostCell
	for _, ir := range rep.Items {
		var rowSum CostCell
		for _, cat := range allItemColumns {
			c := ir.Categories[cat]
			if c.HasKnownCost {
				rowSum.HasKnownCost = true
				rowSum.Cost += c.Cost
			}
			rowSum.UnknownSessions += c.UnknownSessions

			col := colTotals[cat]
			if c.HasKnownCost {
				col.HasKnownCost = true
				col.Cost += c.Cost
			}
			col.UnknownSessions += c.UnknownSessions
			colTotals[cat] = col
		}
		if rowSum.HasKnownCost != ir.HasKnownCost ||
			rowSum.UnknownSessions != ir.UnknownSessions ||
			math.Abs(rowSum.Cost-ir.Cost) > 1e-9 {
			t.Fatalf("item row %q horizontal mismatch: sum=%+v row=(has=%v cost=%.4f unk=%d)",
				ir.Label, rowSum, ir.HasKnownCost, ir.Cost, ir.UnknownSessions)
		}
		if ir.HasKnownCost {
			itemGrand.HasKnownCost = true
			itemGrand.Cost += ir.Cost
		}
		itemGrand.UnknownSessions += ir.UnknownSessions
	}

	// 3. Vertical column totals match ItemTotal and CategoryRow
	if itemGrand.HasKnownCost != rep.ItemTotal.HasKnownCost ||
		itemGrand.UnknownSessions != rep.ItemTotal.UnknownSessions ||
		math.Abs(itemGrand.Cost-rep.ItemTotal.Cost) > 1e-9 {
		t.Fatalf("ItemTotal mismatch: sum=%+v total=(has=%v cost=%.4f unk=%d)",
			itemGrand, rep.ItemTotal.HasKnownCost, rep.ItemTotal.Cost, rep.ItemTotal.UnknownSessions)
	}
	if rep.ItemTotal.HasKnownCost != rep.CategoryTotal.HasKnownCost ||
		rep.ItemTotal.UnknownSessions != rep.CategoryTotal.UnknownSessions ||
		math.Abs(rep.ItemTotal.Cost-rep.CategoryTotal.Cost) > 1e-9 {
		t.Fatalf("ItemTotal vs CategoryTotal mismatch: item=%.4f/%d cat=%.4f/%d",
			rep.ItemTotal.Cost, rep.ItemTotal.UnknownSessions, rep.CategoryTotal.Cost, rep.CategoryTotal.UnknownSessions)
	}
	for _, cr := range rep.Categories {
		col := colTotals[cr.Category]
		if col.HasKnownCost != cr.HasKnownCost ||
			col.UnknownSessions != cr.UnknownSessions ||
			math.Abs(col.Cost-cr.Cost) > 1e-9 {
			t.Fatalf("column %q vertical mismatch vs By category: col=%+v cat=(has=%v cost=%.4f unk=%d)",
				cr.Category, col, cr.HasKnownCost, cr.Cost, cr.UnknownSessions)
		}
	}
}

func TestRework_R1_AC1_DiscoverySymlinksLongPrefixAndTilde(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	home := filepath.Join(root, "home")
	claudeCfg := filepath.Join(root, "claude-cfg")

	// Build a target path whose encoded name is >200 chars (for Claude prefix truncation)
	// yet <245 chars (so pi's single-component folder name fits within OS 255-byte limits),
	// containing glob metacharacters '[' and ']'.
	baseLen := len(root) + len("/proj-[a-z]-/round")
	padLen := 212 - baseLen
	if padLen < 10 {
		padLen = 10
	}
	longSeg := "proj-[a-z]-" + strings.Repeat("a", padLen)
	realTarget := filepath.Join(root, longSeg, "round")
	otherTarget := filepath.Join(root, "other-round")
	if err := os.MkdirAll(realTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(otherTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	realTargetResolved, err := filepath.EvalSymlinks(realTarget)
	if err != nil {
		t.Fatal(err)
	}
	symlinkTarget := filepath.Join(root, "round-link")
	if err := os.Symlink(realTarget, symlinkTarget); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(realTarget, "board", "events.jsonl"), standardReworkEvents())

	piBase := filepath.Join(home, "custom-pi")
	claudeBase := filepath.Join(claudeCfg, "projects")

	// Pi session under realTarget AND symlink to the same file under symlinkTarget (must be deduplicated).
	piRealDir := filepath.Join(piBase, encodePiFolder(realTargetResolved))
	piSymDir := filepath.Join(piBase, encodePiFolder(symlinkTarget))
	piFile := filepath.Join(piRealDir, "s1.jsonl")
	writeFile(t, piFile, strings.Join([]string{
		`{"type":"session","id":"p1","timestamp":"2026-12-13T10:01:10Z"}`,
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:10Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:20Z","message":{"role":"user","content":"Item X: build"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":1000,"cost":{"total":0.25}},"content":[]}}`,
	}, "\n")+"\n")
	if err := os.MkdirAll(piSymDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(piFile, filepath.Join(piSymDir, "s1-dup.jsonl")); err != nil {
		t.Fatal(err)
	}

	// Unrelated folder session must NOT be included.
	writeFile(t, filepath.Join(piBase, encodePiFolder(otherTarget), "other.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:10Z"}`,
		`{"type":"message","id":"a9","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":9000,"cost":{"total":9.99}},"content":[]}}`,
	}, "\n")+"\n")

	// Claude session under truncated >200-char prefix folder with hash suffix.
	encodedLong := encodeClaudeFolder(realTargetResolved)
	if len(encodedLong) <= 200 {
		t.Fatalf("expected encoded path > 200 chars, got %d", len(encodedLong))
	}
	claudeDir := filepath.Join(claudeBase, encodedLong[:200]+"-hash999")
	writeFile(t, filepath.Join(claudeDir, "c1.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"c1","agentName":"impl1","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"assistant","sessionId":"c1","agentName":"impl1","timestamp":"2026-12-13T10:04:20Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":50,"output_tokens":2000},"content":[{"type":"text","text":"fixed"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.05}`,
	}, "\n")+"\n")

	// Use ~/ override for --pi-sessions and CLAUDE_CONFIG_DIR for Claude.
	rep, err := Read(Options{
		TargetDir:     symlinkTarget,
		PiSessionsDir: "~/custom-pi",
		LookupEnv: mapLookup(map[string]string{
			"HOME":              home,
			"CLAUDE_CONFIG_DIR": claudeCfg,
		}),
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	assertTwoWayReconciliation(t, rep)
	// pi (0.25 first pass) + claude (0.05 fixes code review) = 0.30, counted once (not 0.55 and not 10.29).
	if rep.CategoryTotal.Responses != 2 || math.Abs(rep.CategoryTotal.Cost-0.30) > 1e-9 {
		t.Fatalf("Total = (resp=%d cost=%.4f), want (2, 0.30)", rep.CategoryTotal.Responses, rep.CategoryTotal.Cost)
	}
	rowX := findItemRow(t, rep, "X")
	if math.Abs(rowX.Categories[CatFirstPass].Cost-0.25) > 1e-9 ||
		math.Abs(rowX.Categories[CatFixesCodeReview].Cost-0.05) > 1e-9 ||
		math.Abs(rowX.Cost-0.30) > 1e-9 {
		t.Fatalf("row X mismatch: %+v", rowX)
	}

	// Also exercise ~/ override for --claude-projects (independent of CLAUDE_CONFIG_DIR).
	claudeHomeDir := filepath.Join(home, "custom-claude", "projects", encodedLong[:200]+"-hash999")
	writeFile(t, filepath.Join(claudeHomeDir, "c2.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"c2","agentName":"impl1","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"assistant","sessionId":"c2","agentName":"impl1","timestamp":"2026-12-13T10:04:20Z","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":50,"output_tokens":2000},"content":[{"type":"text","text":"fixed"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.09}`,
	}, "\n")+"\n")
	repTildeClaude, err := Read(Options{
		TargetDir:         symlinkTarget,
		PiSessionsDir:     "~/custom-pi",
		ClaudeProjectsDir: "~/custom-claude/projects",
		LookupEnv:         mapLookup(map[string]string{"HOME": home}),
	})
	if err != nil {
		t.Fatalf("Read with ~/ --claude-projects failed: %v", err)
	}
	assertTwoWayReconciliation(t, repTildeClaude)
	if math.Abs(repTildeClaude.CategoryTotal.Cost-0.34) > 1e-9 {
		t.Fatalf("tilde --claude-projects Total = %.4f, want 0.34 (0.25 pi + 0.09 claude)", repTildeClaude.CategoryTotal.Cost)
	}
}

func TestRework_R1_AC4_ReportCorruptAndUnreadable(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	factoryDir := filepath.Join(root, "round")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	// board/events.jsonl with an in-place corrupt line (seq 4 replaced, preserving seq == lineNumber) + trailing cut bytes.
	events := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"fx","source":"plan","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{in-place corrupt line at seq 4`,
		`{"seq":5,"at":"2026-12-13T10:02:00.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"r":"abc1234"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:03:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
	}, "\n") + "\n" + `{"seq":7,"at":"2026-12-13T10:04:00.000Z","actor":"impl1"` // trailing cut bytes
	writeFile(t, filepath.Join(factoryDir, "board", "events.jsonl"), events)

	piDir := filepath.Join(piBase, encodePiFolder(factoryDir))
	// Unreadable session entry: directory named bad.jsonl/ (fails read for every UID including root)
	if err := os.MkdirAll(filepath.Join(piDir, "bad.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 {
		noPerm := filepath.Join(piDir, "noperm.jsonl")
		writeFile(t, noPerm, `{"type":"session_info","name":"impl1"}`+"\n")
		if err := os.Chmod(noPerm, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(noPerm, 0o644) })
	}

	// Valid session file containing a corrupt JSONL line and a non-object JSON line.
	writeFile(t, filepath.Join(piDir, "good.jsonl"), strings.Join([]string{
		`{"type":"session","id":"p1","timestamp":"2026-12-13T10:03:10Z"}`,
		`{corrupt session line`,
		`["non-object-array"]`,
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:03:10Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:03:15Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:03:30Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":500,"cost":{"total":0.05}},"content":[]}}`,
	}, "\n")+"\n")

	rep, err := Read(Options{
		TargetDir:         factoryDir,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
		LookupEnv:         mapLookup(map[string]string{"HOME": root}),
	})
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	assertTwoWayReconciliation(t, rep)
	fixesRow := findCategoryRow(t, rep, CatFixesCodeReview)
	if fixesRow.Responses != 1 || math.Abs(fixesRow.Cost-0.05) > 1e-9 {
		t.Fatalf("fixes (code review) = %+v, want 1 response / 0.05", fixesRow)
	}
}

func TestRework_R1_AC5_ReportSinceFoldsFromSeq1(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	factoryDir := filepath.Join(root, "round")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	// In standardReworkEvents(): X fixes opens at 10:04:00Z after round 1 review at 10:03:30Z, closes 10:05:10Z.
	// Place post-cutoff responses at 10:05:05Z/10:05:06Z so --since "2026-12-13 10:05" (UTC) is strictly after fixes opened.
	writeFile(t, filepath.Join(factoryDir, "board", "events.jsonl"), standardReworkEvents())

	piDir := filepath.Join(piBase, encodePiFolder(factoryDir))
	writeFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
		`{"type":"session","id":"p1","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:40Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":1000,"cost":{"total":0.25}},"content":[]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:05:01Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:05:05Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":500,"cost":{"total":0.05}},"content":[]}}`,
	}, "\n")+"\n")
	claudeDir := filepath.Join(claudeBase, encodeClaudeFolder(factoryDir))
	writeFile(t, filepath.Join(claudeDir, "c1.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"c1","agentName":"impl1","timestamp":"2026-12-13T10:01:45Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"assistant","sessionId":"c1","agentName":"impl1","timestamp":"2026-12-13T10:01:50Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":50,"output_tokens":1000},"content":[{"type":"text","text":"early"}]}}`,
		`{"type":"user","sessionId":"c1","agentName":"impl1","timestamp":"2026-12-13T10:05:02Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"assistant","sessionId":"c1","agentName":"impl1","timestamp":"2026-12-13T10:05:06Z","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":50,"output_tokens":1000},"content":[{"type":"text","text":"late"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.00}`,
	}, "\n")+"\n")

	sinceUTC, err := costs.ParseSince("2026-12-13 10:05", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	repUTC, err := Read(Options{
		TargetDir:         factoryDir,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
		Since:             &sinceUTC,
		LookupEnv:         mapLookup(map[string]string{"HOME": root}),
	})
	if err != nil {
		t.Fatalf("Read UTC failed: %v", err)
	}
	assertTwoWayReconciliation(t, repUTC)

	// Pre-since responses excluded; post-since pi (0.05) + post-since Claude (unknown, started before --since) both land in fixes (code review).
	fixes := findCategoryRow(t, repUTC, CatFixesCodeReview)
	if fixes.Responses != 2 || math.Abs(fixes.Cost-0.05) > 1e-9 || fixes.UnknownSessions != 1 {
		t.Fatalf("UTC fixes (code review) = %+v, want responses=2 cost=0.05 unknown=1", fixes)
	}
	fp := findCategoryRow(t, repUTC, CatFirstPass)
	if fp.Responses != 0 {
		t.Fatalf("UTC first pass should have 0 responses after --since 10:05, got %+v", fp)
	}
	if repUTC.Coverage.StartedBeforeSince != 1 || repUTC.Coverage.CostedSessions != 1 || repUTC.Coverage.TotalSessions != 2 {
		t.Fatalf("UTC coverage = %+v, want 1/2 costed, 1 started before --since", repUTC.Coverage)
	}

	// Same wall-clock string "2026-12-13 10:05" in Europe/Rome (winter UTC+1) equals 09:05Z -> includes ALL responses and costed Claude!
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		rome = time.FixedZone("CET", 3600)
	}
	sinceRome, err := costs.ParseSince("2026-12-13 10:05", rome)
	if err != nil {
		t.Fatal(err)
	}
	repRome, err := Read(Options{
		TargetDir:         factoryDir,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
		Since:             &sinceRome,
		LookupEnv:         mapLookup(map[string]string{"HOME": root}),
	})
	if err != nil {
		t.Fatalf("Read Rome failed: %v", err)
	}
	assertTwoWayReconciliation(t, repRome)
	if repRome.CategoryTotal.Responses != 4 || repRome.Coverage.StartedBeforeSince != 0 || math.Abs(repRome.CategoryTotal.Cost-1.30) > 1e-9 {
		t.Fatalf("Rome 10:05 (=09:05Z) should include all 4 responses and 1.30 known cost, got resp=%d cost=%.2f cov=%+v",
			repRome.CategoryTotal.Responses, repRome.CategoryTotal.Cost, repRome.Coverage)
	}
}

func TestRework_R3_AC1_PiPerResponseNativeCosts(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	factoryDir := filepath.Join(root, "round")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	writeFile(t, filepath.Join(factoryDir, "board", "events.jsonl"), standardReworkEvents())
	writeFile(t, filepath.Join(piBase, encodePiFolder(factoryDir), "impl.jsonl"), strings.Join([]string{
		`{"type":"session","id":"p1","timestamp":"2026-12-13T10:01:10Z"}`,
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:10Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:30Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":100,"output":2000,"cost":{"total":0.25}},"content":[{"type":"toolCall","id":"t1","name":"bash"}]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:04:30Z","message":{"role":"assistant","model":"m1","usage":{"input":50,"output":1000,"cost":{"total":0.05}},"content":[]}}`,
		`{"type":"message","id":"u3","timestamp":"2026-12-13T10:05:40Z","message":{"role":"user","content":"Item Y: implement"}}`,
		`{"type":"message","id":"a3","timestamp":"2026-12-13T10:06:00Z","message":{"role":"assistant","model":"m1","usage":{"input":80,"output":1500,"cost":{"total":0.20}},"content":[]}}`,
	}, "\n")+"\n")

	rep, err := Read(Options{
		TargetDir:         factoryDir,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: claudeBase,
		LookupEnv:         mapLookup(map[string]string{"HOME": root}),
	})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	assertTwoWayReconciliation(t, rep)

	rowX := findItemRow(t, rep, "X")
	if math.Abs(rowX.Categories[CatFirstPass].Cost-0.25) > 1e-9 ||
		math.Abs(rowX.Categories[CatFixesCodeReview].Cost-0.05) > 1e-9 ||
		math.Abs(rowX.Cost-0.30) > 1e-9 {
		t.Fatalf("X = %+v, want first pass 0.25, fixes (code review) 0.05, total 0.30", rowX)
	}
	rowY := findItemRow(t, rep, "Y")
	if math.Abs(rowY.Categories[CatFirstPass].Cost-0.20) > 1e-9 || math.Abs(rowY.Cost-0.20) > 1e-9 {
		t.Fatalf("Y = %+v, want first pass 0.20, total 0.20", rowY)
	}
	md := formatMarkdown(t, rep)
	if !strings.Contains(md, "| X | 0.25 | 0.00 | 0.05 | 0.00 | 0.00 | 0.00 | 0.00 | 0 | 0.30 |") {
		t.Fatalf("X Markdown row mismatch:\n%s", md)
	}
	if !strings.Contains(md, "| Y | 0.20 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0 | 0.20 |") {
		t.Fatalf("Y Markdown row mismatch:\n%s", md)
	}
}

func TestRework_R3_AC2_ClaudeMixedSessionNoFabricatedPrices(t *testing.T) {
	t.Parallel()

	// Fixture 1: pi (X 0.25 first pass, X 0.05 fixes, Y 0.20 first pass) + closed Claude 1.25 across X & Y (both first pass).
	root1 := t.TempDir()
	f1 := filepath.Join(root1, "round")
	pi1 := filepath.Join(root1, "pi")
	cl1 := filepath.Join(root1, "claude")
	writeFile(t, filepath.Join(f1, "board", "events.jsonl"), standardReworkEvents())
	writeFile(t, filepath.Join(pi1, encodePiFolder(f1), "impl.jsonl"), strings.Join([]string{
		`{"type":"session","id":"p1","timestamp":"2026-12-13T10:01:10Z"}`,
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:10Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:30Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":100,"output":2000,"cost":{"total":0.25}},"content":[]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:04:30Z","message":{"role":"assistant","model":"m1","usage":{"input":50,"output":1000,"cost":{"total":0.05}},"content":[]}}`,
		`{"type":"message","id":"u3","timestamp":"2026-12-13T10:05:40Z","message":{"role":"user","content":"Item Y: implement"}}`,
		`{"type":"message","id":"a3","timestamp":"2026-12-13T10:06:00Z","message":{"role":"assistant","model":"m1","usage":{"input":80,"output":1500,"cost":{"total":0.20}},"content":[]}}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(cl1, encodeClaudeFolder(f1), "cl.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"c1","agentName":"impl1","timestamp":"2026-12-13T10:02:10Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"assistant","sessionId":"c1","agentName":"impl1","timestamp":"2026-12-13T10:02:20Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":3000},"content":[{"type":"text","text":"x"}]}}`,
		`{"type":"user","sessionId":"c1","agentName":"impl1","timestamp":"2026-12-13T10:05:45Z","message":{"role":"user","content":"Item Y: impl"}}`,
		`{"type":"assistant","sessionId":"c1","agentName":"impl1","timestamp":"2026-12-13T10:05:50Z","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":3000},"content":[{"type":"text","text":"y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n")+"\n")

	opts1 := Options{
		TargetDir:         f1,
		PiSessionsDir:     pi1,
		ClaudeProjectsDir: cl1,
		LookupEnv:         mapLookup(map[string]string{"HOME": root1}),
	}
	input1, err := costs.ReadAttributed(opts1)
	if err != nil {
		t.Fatalf("ReadAttributed: %v", err)
	}
	for _, s := range input1.Sessions {
		if s.Kind == "claude" {
			for i, r := range s.Responses {
				if r.Cost != nil {
					t.Fatalf("Claude response[%d] must have nil per-response cost, got %v", i, *r.Cost)
				}
			}
		}
	}
	rep1, err := Read(opts1)
	if err != nil {
		t.Fatalf("Read 1: %v", err)
	}
	assertTwoWayReconciliation(t, rep1)
	if math.Abs(findItemRow(t, rep1, "X").Cost-0.30) > 1e-9 ||
		math.Abs(findItemRow(t, rep1, "Y").Cost-0.20) > 1e-9 ||
		math.Abs(findItemRow(t, rep1, "(mixed)").Cost-1.25) > 1e-9 ||
		math.Abs(rep1.CategoryTotal.Cost-1.75) > 1e-9 {
		t.Fatalf("fixture 1 items/total mismatch: %+v / total=%.2f", rep1.Items, rep1.CategoryTotal.Cost)
	}
	if math.Abs(findCategoryRow(t, rep1, CatFirstPass).Cost-1.70) > 1e-9 ||
		math.Abs(findCategoryRow(t, rep1, CatFixesCodeReview).Cost-0.05) > 1e-9 {
		t.Fatalf("fixture 1 categories mismatch: %+v", rep1.Categories)
	}

	// Fixture 2: closed Claude 1.25 spanning X first pass (10:02:20Z) and X/Y fixes (X fixes at 10:04:20Z, Y impl at 10:05:50Z -> mixed in both tables).
	root2 := t.TempDir()
	f2 := filepath.Join(root2, "round")
	pi2 := filepath.Join(root2, "pi")
	cl2 := filepath.Join(root2, "claude")
	writeFile(t, filepath.Join(f2, "board", "events.jsonl"), standardReworkEvents())
	writeFile(t, filepath.Join(cl2, encodeClaudeFolder(f2), "cl.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"c2","agentName":"impl1","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"assistant","sessionId":"c2","agentName":"impl1","timestamp":"2026-12-13T10:04:20Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":3000},"content":[{"type":"text","text":"fix x"}]}}`,
		`{"type":"user","sessionId":"c2","agentName":"impl1","timestamp":"2026-12-13T10:05:45Z","message":{"role":"user","content":"Item Y: impl"}}`,
		`{"type":"assistant","sessionId":"c2","agentName":"impl1","timestamp":"2026-12-13T10:05:50Z","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":3000},"content":[{"type":"text","text":"impl y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n")+"\n")

	rep2, err := Read(Options{
		TargetDir:         f2,
		PiSessionsDir:     pi2,
		ClaudeProjectsDir: cl2,
		LookupEnv:         mapLookup(map[string]string{"HOME": root2}),
	})
	if err != nil {
		t.Fatalf("Read 2: %v", err)
	}
	assertTwoWayReconciliation(t, rep2)
	if math.Abs(findCategoryRow(t, rep2, CatMixed).Cost-1.25) > 1e-9 ||
		math.Abs(findItemRow(t, rep2, "(mixed)").Categories[CatMixed].Cost-1.25) > 1e-9 {
		t.Fatalf("fixture 2 should land 1.25 in (mixed) in both tables: cats=%+v items=%+v", rep2.Categories, rep2.Items)
	}

	// Fixture 3: single-category item-attributed Claude session with <stem>/subagents/sub1.jsonl folded in
	// (subagent has r.Item == "" and r.Subagent == true, so it must NOT push the session into (mixed))
	// PLUS a pure-round (AttributionNone) Claude session landing in (round) in both tables.
	root3 := t.TempDir()
	f3 := filepath.Join(root3, "round")
	pi3 := filepath.Join(root3, "pi")
	cl3 := filepath.Join(root3, "claude")
	writeFile(t, filepath.Join(f3, "board", "events.jsonl"), standardReworkEvents())
	clDir3 := filepath.Join(cl3, encodeClaudeFolder(f3))
	writeFile(t, filepath.Join(clDir3, "c-sub.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"c-sub","agentName":"impl1","timestamp":"2026-12-13T10:01:30Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"assistant","sessionId":"c-sub","agentName":"impl1","timestamp":"2026-12-13T10:02:00Z","message":{"id":"m1","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":2000},"content":[{"type":"text","text":"main"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.80}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(clDir3, "c-sub", "subagents", "sub1.jsonl"), strings.Join([]string{
		`{"type":"assistant","sessionId":"c-sub","timestamp":"2026-12-13T10:02:25Z","message":{"id":"subm1","model":"claude-opus","usage":{"input_tokens":50,"output_tokens":1500},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{"file_path":"a.go"}},{"type":"tool_use","id":"tu2","name":"Bash","input":{"command":"go test"}}]}}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(clDir3, "c-round.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"c-round","agentName":"orch","timestamp":"2026-12-13T10:04:15Z","message":{"role":"user","content":"check round queue"}}`,
		`{"type":"assistant","sessionId":"c-round","agentName":"orch","timestamp":"2026-12-13T10:04:20Z","message":{"id":"rm1","model":"claude-opus","usage":{"input_tokens":30,"output_tokens":600},"content":[{"type":"text","text":"ok"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.15}`,
	}, "\n")+"\n")

	opts3 := Options{
		TargetDir:         f3,
		PiSessionsDir:     pi3,
		ClaudeProjectsDir: cl3,
		LookupEnv:         mapLookup(map[string]string{"HOME": root3}),
	}
	in3, err := costs.ReadAttributed(opts3)
	if err != nil {
		t.Fatalf("ReadAttributed 3: %v", err)
	}
	rep3, err := Read(opts3)
	if err != nil {
		t.Fatalf("Read 3: %v", err)
	}
	assertTwoWayReconciliation(t, rep3)
	fp3 := findCategoryRow(t, rep3, CatFirstPass)
	if fp3.Responses != 2 || fp3.Tools != 2 || fp3.Output != 3500 || fp3.Input != 150 || math.Abs(fp3.Cost-0.80) > 1e-9 {
		t.Fatalf("fixture 3 subagent session should fold into first pass (resp=2 tools=2 out=3500 in=150 cost=0.80), got %+v", fp3)
	}
	rowX3 := findItemRow(t, rep3, "X")
	if math.Abs(rowX3.Categories[CatFirstPass].Cost-0.80) > 1e-9 || rowX3.Categories[CatMixed].HasKnownCost {
		t.Fatalf("fixture 3 X row should stay in First pass (not Mixed): %+v", rowX3)
	}
	roundCat3 := findCategoryRow(t, rep3, CatRound)
	roundItem3 := findItemRow(t, rep3, "(round)")
	if roundCat3.Responses != 1 || math.Abs(roundCat3.Cost-0.15) > 1e-9 ||
		roundItem3.Kind != costs.BucketUnattributed || math.Abs(roundItem3.Cost-0.15) > 1e-9 {
		t.Fatalf("fixture 3 pure-round Claude mismatch: cat=%+v item=%+v", roundCat3, roundItem3)
	}
	cRep3 := costs.BuildBreakdown(in3, []costs.Dimension{costs.DimItem})
	if len(cRep3.Tables[0].Rows) != len(rep3.Items) {
		t.Fatalf("fixture 3 item rows diverge from costs --by item: costs=%+v rework=%+v", cRep3.Tables[0].Rows, rep3.Items)
	}
	for i, cr := range cRep3.Tables[0].Rows {
		if cr.Label != rep3.Items[i].Label || cr.Kind != rep3.Items[i].Kind || math.Abs(cr.Cost-rep3.Items[i].Cost) > 1e-9 {
			t.Fatalf("fixture 3 row[%d] diverges from costs --by item: costs=%+v rework=%+v", i, cr, rep3.Items[i])
		}
	}

	// Fixture 4: subagent-only --since window (main response before --since, subagent after --since) -> CatRound.
	since3 := mustTime(t, "2026-12-13T10:02:10.000Z")
	opts4 := Options{
		TargetDir:         f3,
		PiSessionsDir:     pi3,
		ClaudeProjectsDir: cl3,
		Since:             &since3,
		LookupEnv:         mapLookup(map[string]string{"HOME": root3}),
	}
	in4, err := costs.ReadAttributed(opts4)
	if err != nil {
		t.Fatalf("ReadAttributed 4: %v", err)
	}
	// Find c-sub session in in4 and verify it has only the subagent response under --since.
	foundSubOnly := false
	for _, s := range in4.Sessions {
		if strings.HasSuffix(s.Path, "c-sub.jsonl") {
			if len(s.Responses) != 1 || !s.Responses[0].Subagent {
				t.Fatalf("expected c-sub under --since to have 1 subagent-only response, got %+v", s.Responses)
			}
			foundSubOnly = true
		}
	}
	if !foundSubOnly {
		t.Fatalf("c-sub.jsonl missing from --since attributed sessions: %+v", in4.Sessions)
	}
	rep4, err := Read(opts4)
	if err != nil {
		t.Fatalf("Read 4: %v", err)
	}
	assertTwoWayReconciliation(t, rep4)
	// c-sub (subagent-only -> CatRound, unknown because started before --since) + c-round (CatRound, 0.15 costed)
	roundCat4 := findCategoryRow(t, rep4, CatRound)
	if roundCat4.Responses != 2 || roundCat4.UnknownSessions != 1 || math.Abs(roundCat4.Cost-0.15) > 1e-9 {
		t.Fatalf("fixture 4 subagent-only --since window should land in (round) (resp=2 unk=1 cost=0.15), got %+v", roundCat4)
	}
}

func TestRework_R2_AC7_ReportRespTimestampVsStartNano(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	f := filepath.Join(root, "round")
	piBase := filepath.Join(root, "pi")
	clBase := filepath.Join(root, "claude")
	writeFile(t, filepath.Join(f, "board", "events.jsonl"), standardReworkEvents())

	// 1. Pi assistant response with NO timestamp after a timestamped prompt during X's fixes:
	//    reader.go sets StartNano from prior line's lastTime (10:04:10Z -> inside fixes), while discover.go leaves Timestamp == nil.
	//    rework MUST use resp.Timestamp (nil -> (unclassified)), never StartNano.
	writeFile(t, filepath.Join(piBase, encodePiFolder(f), "pi-nots.jsonl"), strings.Join([]string{
		`{"type":"session","id":"p-nots","timestamp":"2026-12-13T10:04:05Z"}`,
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:04:05Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a1","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":500,"cost":{"total":0.07}},"content":[]}}`,
	}, "\n")+"\n")

	// 2. Claude Code user prompt during X's implementation (10:01:30Z) whose assistant response arrives during X's fixes (10:04:30Z):
	//    reader.go sets StartNano from prior line lastTime (10:01:30Z -> implementation / first pass), while discover.go sets Timestamp to 10:04:30Z (fixes).
	//    rework MUST use resp.Timestamp (fixes (code review)), never StartNano.
	writeFile(t, filepath.Join(clBase, encodeClaudeFolder(f), "cl-span.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"c-span","agentName":"impl1","timestamp":"2026-12-13T10:01:30Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"assistant","sessionId":"c-span","agentName":"impl1","timestamp":"2026-12-13T10:04:30Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":50,"output_tokens":1000},"content":[{"type":"text","text":"done in fixes"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.40}`,
	}, "\n")+"\n")

	// 3. Claude Code assistant response with NO timestamp after a timestamped prompt during X's fixes:
	//    StartNano == 10:04:10Z (!= 0), Timestamp == nil -> MUST classify as (unclassified), never fixes (code review).
	writeFile(t, filepath.Join(clBase, encodeClaudeFolder(f), "cl-nots.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"c-nots","agentName":"impl1","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"assistant","sessionId":"c-nots","agentName":"impl1","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":40,"output_tokens":800},"content":[{"type":"text","text":"no ts"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.13}`,
	}, "\n")+"\n")

	opts := Options{
		TargetDir:         f,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: clBase,
		LookupEnv:         mapLookup(map[string]string{"HOME": root}),
	}
	in, err := costs.ReadAttributed(opts)
	if err != nil {
		t.Fatalf("ReadAttributed: %v", err)
	}
	// Confirm fixture preconditions on StartNano vs Timestamp directly from ReadAttributed.
	var sawPiNoTS, sawClSpan, sawClNoTS bool
	for _, s := range in.Sessions {
		if len(s.Responses) != 1 {
			t.Fatalf("unexpected responses in %s: %+v", s.Path, s.Responses)
		}
		r := s.Responses[0]
		switch {
		case strings.HasSuffix(s.Path, "pi-nots.jsonl"):
			if r.StartNano == 0 || r.Timestamp != nil {
				t.Fatalf("pi-nots precondition failed: StartNano=%d Timestamp=%v", r.StartNano, r.Timestamp)
			}
			sawPiNoTS = true
		case strings.HasSuffix(s.Path, "cl-span.jsonl"):
			tStart := time.Unix(0, int64(r.StartNano)).UTC()
			if !tStart.Equal(mustTime(t, "2026-12-13T10:01:30.000Z")) || r.Timestamp == nil || !r.Timestamp.Equal(mustTime(t, "2026-12-13T10:04:30.000Z")) {
				t.Fatalf("cl-span precondition failed: StartNano=%v Timestamp=%v", tStart, r.Timestamp)
			}
			sawClSpan = true
		case strings.HasSuffix(s.Path, "cl-nots.jsonl"):
			if r.StartNano == 0 || r.Timestamp != nil {
				t.Fatalf("cl-nots precondition failed: StartNano=%d Timestamp=%v", r.StartNano, r.Timestamp)
			}
			sawClNoTS = true
		}
	}
	if !sawPiNoTS || !sawClSpan || !sawClNoTS {
		t.Fatalf("missing precondition sessions: piNoTS=%v clSpan=%v clNoTS=%v", sawPiNoTS, sawClSpan, sawClNoTS)
	}

	rep, err := Read(opts)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	assertTwoWayReconciliation(t, rep)
	// pi-nots (0.07) + cl-nots (0.13) = 0.20 in (unclassified); cl-span (0.40) in fixes (code review); 0.00 in first pass.
	if fp := findCategoryRow(t, rep, CatFirstPass); fp.Responses != 0 {
		t.Fatalf("first pass must have 0 responses (cl-span Timestamp is in fixes, not implementation): %+v", fp)
	}
	if fx := findCategoryRow(t, rep, CatFixesCodeReview); fx.Responses != 1 || math.Abs(fx.Cost-0.40) > 1e-9 {
		t.Fatalf("fixes (code review) = %+v, want 1 response / 0.40 (cl-span only)", fx)
	}
	if un := findCategoryRow(t, rep, CatUnclassified); un.Responses != 2 || math.Abs(un.Cost-0.20) > 1e-9 {
		t.Fatalf("(unclassified) = %+v, want 2 responses / 0.20 (pi-nots 0.07 + cl-nots 0.13)", un)
	}
}

func TestRework_R3_AC3_ClaudeSingleItemMultiCategoryMixed(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	f := filepath.Join(root, "round")
	piBase := filepath.Join(root, "pi")
	clBase := filepath.Join(root, "claude")
	writeFile(t, filepath.Join(f, "board", "events.jsonl"), standardReworkEvents())
	writeFile(t, filepath.Join(clBase, encodeClaudeFolder(f), "cl-x.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"cx","agentName":"impl1","timestamp":"2026-12-13T10:01:30Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"assistant","sessionId":"cx","agentName":"impl1","timestamp":"2026-12-13T10:02:00Z","message":{"id":"m1","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":2000},"content":[{"type":"text","text":"impl"}]}}`,
		`{"type":"user","sessionId":"cx","agentName":"impl1","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"assistant","sessionId":"cx","agentName":"impl1","timestamp":"2026-12-13T10:04:30Z","message":{"id":"m2","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":2000},"content":[{"type":"text","text":"fixes"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.00}`,
	}, "\n")+"\n")

	rep, err := Read(Options{
		TargetDir:         f,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: clBase,
		LookupEnv:         mapLookup(map[string]string{"HOME": root}),
	})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	assertTwoWayReconciliation(t, rep)
	md := formatMarkdown(t, rep)
	if !strings.Contains(md, "| X | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 1.00 | 0 | 1.00 |") {
		t.Fatalf("X row must put 1.00 in Mixed and 0.00 in First pass / Fixes (code review):\n%s", md)
	}
	if !strings.Contains(md, "| (mixed) | 2 | 0 | 4.0K | 0.0K | 0.0K | 0.2K | 0 | 1.00 |") {
		t.Fatalf("By category (mixed) row mismatch:\n%s", md)
	}
}

func TestRework_R3_AC4_UnknownCostsDistinctAndZeroResponseExcluded(t *testing.T) {
	t.Parallel()

	// Case 1: Open Claude alone during X fixes -> "?" (never "0.00") + zero-cost pi on Y (0.00, 0 unknown) + zero-response session excluded.
	root1 := t.TempDir()
	f1 := filepath.Join(root1, "round")
	pi1 := filepath.Join(root1, "pi")
	cl1 := filepath.Join(root1, "claude")
	writeFile(t, filepath.Join(f1, "board", "events.jsonl"), standardReworkEvents())
	// Open Claude (no cost-state) on X fixes
	writeFile(t, filepath.Join(cl1, encodeClaudeFolder(f1), "open.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"co","agentName":"impl1","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"assistant","sessionId":"co","agentName":"impl1","timestamp":"2026-12-13T10:04:30Z","message":{"id":"m1","model":"claude-opus","usage":{"input_tokens":50,"output_tokens":1000},"content":[{"type":"text","text":"working"}]}}`,
	}, "\n")+"\n")
	// Zero-cost pi on Y implementation
	writeFile(t, filepath.Join(pi1, encodePiFolder(f1), "zero.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:05:35Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:05:40Z","message":{"role":"user","content":"Item Y: impl"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:06:00Z","message":{"role":"assistant","model":"local","usage":{"input":10,"output":500,"cost":{"total":0.0}},"content":[]}}`,
	}, "\n")+"\n")
	// Zero-response session file (must be excluded from all rows and coverage)
	writeFile(t, filepath.Join(pi1, encodePiFolder(f1), "empty.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:00Z"}`,
		`{"type":"message","id":"u0","timestamp":"2026-12-13T10:01:05Z","message":{"role":"user","content":"Item X: hello"}}`,
	}, "\n")+"\n")

	rep1, err := Read(Options{
		TargetDir:         f1,
		PiSessionsDir:     pi1,
		ClaudeProjectsDir: cl1,
		LookupEnv:         mapLookup(map[string]string{"HOME": root1}),
	})
	if err != nil {
		t.Fatalf("Read 1: %v", err)
	}
	assertTwoWayReconciliation(t, rep1)
	if rep1.Coverage.TotalSessions != 2 || rep1.Coverage.CostedSessions != 1 || rep1.Coverage.OpenWithoutCostState != 1 {
		t.Fatalf("case 1 coverage = %+v, want 1/2 costed, 1 open without cost-state (zero-response excluded)", rep1.Coverage)
	}
	md1 := formatMarkdown(t, rep1)
	// X unknown-only prints "?" in Fixes (code review) and Known cost (est.), and sorts AFTER Y (0.00).
	if !strings.Contains(md1, "| Y | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0 | 0.00 |") {
		t.Fatalf("Y zero-cost pi mismatch:\n%s", md1)
	}
	if !strings.Contains(md1, "| X | 0.00 | 0.00 | ? | 0.00 | 0.00 | 0.00 | 0.00 | 1 | ? |") {
		t.Fatalf("X unknown-only cell must print ? (never 0.00):\n%s", md1)
	}
	if !strings.Contains(md1, "| fixes (code review) | 1 | 0 | 1.0K | 0.0K | 0.0K | 0.1K | 1 | ? |") {
		t.Fatalf("fixes (code review) unknown-only row must print ?:\n%s", md1)
	}

	// Case 2: Pair pi 0.05 on X fixes with the open Claude session -> "0.05 +" and 1 unknown.
	writeFile(t, filepath.Join(pi1, encodePiFolder(f1), "pi-fix.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:04:05Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:04:15Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:04:40Z","message":{"role":"assistant","model":"m1","usage":{"input":20,"output":500,"cost":{"total":0.05}},"content":[]}}`,
	}, "\n")+"\n")

	rep2, err := Read(Options{
		TargetDir:         f1,
		PiSessionsDir:     pi1,
		ClaudeProjectsDir: cl1,
		LookupEnv:         mapLookup(map[string]string{"HOME": root1}),
	})
	if err != nil {
		t.Fatalf("Read 2: %v", err)
	}
	assertTwoWayReconciliation(t, rep2)
	md2 := formatMarkdown(t, rep2)
	if !strings.Contains(md2, "| X | 0.00 | 0.00 | 0.05 + | 0.00 | 0.00 | 0.00 | 0.00 | 1 | 0.05 + |") {
		t.Fatalf("X paired known+unknown must print 0.05 +:\n%s", md2)
	}
	if !strings.Contains(md2, "| fixes (code review) | 2 | 0 | 1.5K | 0.0K | 0.0K | 0.1K | 1 | 0.05 + |") {
		t.Fatalf("fixes (code review) paired must print 0.05 +:\n%s", md2)
	}

	// Case 3: Closed Claude session started before --since -> "?" and increments StartedBeforeSince.
	root3 := t.TempDir()
	f3 := filepath.Join(root3, "round")
	cl3 := filepath.Join(root3, "claude")
	writeFile(t, filepath.Join(f3, "board", "events.jsonl"), standardReworkEvents())
	writeFile(t, filepath.Join(cl3, encodeClaudeFolder(f3), "pre.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"cp","agentName":"impl1","timestamp":"2026-12-13T10:01:30Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"assistant","sessionId":"cp","agentName":"impl1","timestamp":"2026-12-13T10:02:00Z","message":{"id":"m1","model":"claude-opus","usage":{"input_tokens":50,"output_tokens":1000},"content":[{"type":"text","text":"pre"}]}}`,
		`{"type":"user","sessionId":"cp","agentName":"impl1","timestamp":"2026-12-13T10:04:15Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"assistant","sessionId":"cp","agentName":"impl1","timestamp":"2026-12-13T10:04:30Z","message":{"id":"m2","model":"claude-opus","usage":{"input_tokens":50,"output_tokens":1000},"content":[{"type":"text","text":"post"}]}}`,
		`{"type":"cost-state","totalCostUSD":0.75}`,
	}, "\n")+"\n")
	since := mustTime(t, "2026-12-13T10:04:00.000Z")
	rep3, err := Read(Options{
		TargetDir:         f3,
		PiSessionsDir:     filepath.Join(root3, "pi"),
		ClaudeProjectsDir: cl3,
		Since:             &since,
		LookupEnv:         mapLookup(map[string]string{"HOME": root3}),
	})
	if err != nil {
		t.Fatalf("Read 3: %v", err)
	}
	assertTwoWayReconciliation(t, rep3)
	if rep3.Coverage.StartedBeforeSince != 1 || rep3.Coverage.OpenWithoutCostState != 0 {
		t.Fatalf("case 3 coverage = %+v, want StartedBeforeSince=1", rep3.Coverage)
	}
	md3 := formatMarkdown(t, rep3)
	if !strings.Contains(md3, "| X | 0.00 | 0.00 | ? | 0.00 | 0.00 | 0.00 | 0.00 | 1 | ? |") {
		t.Fatalf("case 3 pre-since Claude must render ?:\n%s", md3)
	}
}

func TestRework_R3_AC5_AbsentEmptyUnreadableEventsNoGuessing(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		setup      func(t *testing.T, factoryDir string)
		wantStatus string
	}{
		{
			name:       "absent",
			setup:      func(t *testing.T, factoryDir string) {},
			wantStatus: "absent",
		},
		{
			name: "empty",
			setup: func(t *testing.T, factoryDir string) {
				writeFile(t, filepath.Join(factoryDir, "board", "events.jsonl"), "   \n")
			},
			wantStatus: "empty",
		},
		{
			name: "unreadable-dir",
			setup: func(t *testing.T, factoryDir string) {
				if err := os.MkdirAll(filepath.Join(factoryDir, "board", "events.jsonl"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			wantStatus: "unreadable",
		},
	}
	if os.Geteuid() != 0 {
		cases = append(cases, struct {
			name       string
			setup      func(t *testing.T, factoryDir string)
			wantStatus string
		}{
			name: "unreadable-000",
			setup: func(t *testing.T, factoryDir string) {
				p := filepath.Join(factoryDir, "board", "events.jsonl")
				writeFile(t, p, standardReworkEvents())
				if err := os.Chmod(p, 0o000); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
			},
			wantStatus: "unreadable",
		})
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			f := filepath.Join(root, "round")
			if err := os.MkdirAll(f, 0o755); err != nil {
				t.Fatal(err)
			}
			tc.setup(t, f)
			piBase := filepath.Join(root, "pi")
			clBase := filepath.Join(root, "claude")
			writeFile(t, filepath.Join(piBase, encodePiFolder(f), "s.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:00Z"}`,
				`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:10Z","message":{"role":"user","content":"Item X: fixes on wt/repo/core/a.go"}}`,
				`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":1000,"cost":{"total":0.42}},"content":[{"type":"toolCall","id":"t1","name":"read","arguments":{"path":"wt/repo/core/a.go"}}]}}`,
			}, "\n")+"\n")
			writeFile(t, filepath.Join(clBase, encodeClaudeFolder(f), "c-noev.jsonl"), strings.Join([]string{
				`{"type":"user","sessionId":"c-noev","agentName":"impl1","timestamp":"2026-12-13T10:01:15Z","message":{"role":"user","content":"Item X: fixes"}}`,
				`{"type":"assistant","sessionId":"c-noev","agentName":"impl1","timestamp":"2026-12-13T10:02:05Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":20,"output_tokens":500},"content":[{"type":"text","text":"work"}]}}`,
				`{"type":"cost-state","totalCostUSD":0.58}`,
			}, "\n")+"\n")

			opts := Options{
				TargetDir:         f,
				PiSessionsDir:     piBase,
				ClaudeProjectsDir: clBase,
				LookupEnv:         mapLookup(map[string]string{"HOME": root}),
			}
			in, err := costs.ReadAttributed(opts)
			if err != nil {
				t.Fatalf("ReadAttributed(%s): %v", tc.name, err)
			}
			rep, err := Read(opts)
			if err != nil {
				t.Fatalf("Read(%s): %v", tc.name, err)
			}
			assertTwoWayReconciliation(t, rep)
			if len(rep.Items) != 1 || rep.Items[0].Label != "(round)" || rep.Items[0].Kind != costs.BucketUnattributed || math.Abs(rep.Items[0].Cost-1.00) > 1e-9 {
				t.Fatalf("expected all pi+Claude work under (round) with 1.00, got %+v", rep.Items)
			}
			cRep := costs.BuildBreakdown(in, []costs.Dimension{costs.DimItem})
			if len(cRep.Tables[0].Rows) != 1 || cRep.Tables[0].Rows[0].Label != "(round)" || math.Abs(cRep.Tables[0].Rows[0].Cost-1.00) > 1e-9 {
				t.Fatalf("costs --by item reconciliation mismatch: %+v", cRep.Tables[0].Rows)
			}
			for _, cat := range fixedWorkflowCategories {
				if row := findCategoryRow(t, rep, cat); row.Responses != 0 {
					t.Fatalf("expected 0 responses in %q without events.jsonl, got %+v", cat, row)
				}
			}
			md := formatMarkdown(t, rep)
			wantNote := "Note: board/events.jsonl is " + tc.wantStatus + "; item and rework step attribution are unavailable (shown under (round))."
			if !strings.Contains(md, wantNote) {
				t.Fatalf("missing note %q in:\n%s", wantNote, md)
			}
		})
	}
}

func TestRework_R3_AC6_AbsentUnreadableTeamTSV(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		setup func(t *testing.T, factoryDir string)
	}{
		{
			name:  "absent",
			setup: func(t *testing.T, factoryDir string) {},
		},
		{
			name: "unreadable-dir",
			setup: func(t *testing.T, factoryDir string) {
				if err := os.MkdirAll(filepath.Join(factoryDir, "team.tsv"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	if os.Geteuid() != 0 {
		cases = append(cases, struct {
			name  string
			setup func(t *testing.T, factoryDir string)
		}{
			name: "unreadable-000",
			setup: func(t *testing.T, factoryDir string) {
				p := filepath.Join(factoryDir, "team.tsv")
				writeFile(t, p, standardTeam())
				if err := os.Chmod(p, 0o000); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
			},
		})
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			f := filepath.Join(root, "round")
			writeFile(t, filepath.Join(f, "board", "events.jsonl"), standardReworkEvents())
			tc.setup(t, f)

			piBase := filepath.Join(root, "pi")
			piDir := filepath.Join(piBase, encodePiFolder(f))
			// spec1: Z fixes (round 0) 0.03
			writeFile(t, filepath.Join(piDir, "spec.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"spec1","timestamp":"2026-12-13T10:10:05Z"}`,
				`{"type":"message","id":"u1","timestamp":"2026-12-13T10:10:10Z","message":{"role":"user","content":"Item Z: round 0 fixes"}}`,
				`{"type":"message","id":"a1","timestamp":"2026-12-13T10:10:30Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":400,"cost":{"total":0.03}},"content":[]}}`,
			}, "\n")+"\n")
			// impl1: X fixes (code review) 0.05
			writeFile(t, filepath.Join(piDir, "impl.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:04:05Z"}`,
				`{"type":"message","id":"u1","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: code fixes"}}`,
				`{"type":"message","id":"a1","timestamp":"2026-12-13T10:04:30Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":500,"cost":{"total":0.05}},"content":[]}}`,
			}, "\n")+"\n")
			// rev1: Z follow-up round0 0.02
			writeFile(t, filepath.Join(piDir, "rev.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"rev1","timestamp":"2026-12-13T10:11:15Z"}`,
				`{"type":"message","id":"u1","timestamp":"2026-12-13T10:11:20Z","message":{"role":"user","content":"Item Z: follow-up round0"}}`,
				`{"type":"message","id":"a1","timestamp":"2026-12-13T10:11:30Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":300,"cost":{"total":0.02}},"content":[]}}`,
			}, "\n")+"\n")

			rep, err := Read(Options{
				TargetDir:         f,
				PiSessionsDir:     piBase,
				ClaudeProjectsDir: filepath.Join(root, "claude"),
				LookupEnv:         mapLookup(map[string]string{"HOME": root}),
			})
			if err != nil {
				t.Fatalf("Read(%s): %v", tc.name, err)
			}
			assertTwoWayReconciliation(t, rep)
			if math.Abs(findCategoryRow(t, rep, CatFixesRound0).Cost-0.03) > 1e-9 ||
				math.Abs(findCategoryRow(t, rep, CatFixesCodeReview).Cost-0.05) > 1e-9 ||
				math.Abs(findCategoryRow(t, rep, CatFollowUpReview).Cost-0.02) > 1e-9 {
				t.Fatalf("categories mismatch without team.tsv: %+v", rep.Categories)
			}
			md := formatMarkdown(t, rep)
			if strings.Contains(md, "team.tsv") || strings.Contains(md, "Note:") {
				t.Fatalf("unexpected note for absent/unreadable team.tsv:\n%s", md)
			}
		})
	}
}

func TestRework_R4_AC1_ByCategoryLayoutAndReconciliation(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	f := filepath.Join(root, "round")
	piBase := filepath.Join(root, "pi")
	clBase := filepath.Join(root, "claude")
	writeFile(t, filepath.Join(f, "board", "events.jsonl"), standardReworkEvents())
	writeFile(t, filepath.Join(f, "team.tsv"), standardTeam())

	piDir := filepath.Join(piBase, encodePiFolder(f))
	// impl1: X 0.25 first pass, X 0.05 code-review fixes, Y 0.16 first pass (with distinct non-zero cacheWrite / cacheRead)
	writeFile(t, filepath.Join(piDir, "impl.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:10Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:30Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":100,"output":2000,"cacheWrite":1200,"cacheRead":3400,"cost":{"total":0.25}},"content":[{"type":"toolCall","id":"t1","name":"bash"}]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:04:30Z","message":{"role":"assistant","model":"m1","usage":{"input":50,"output":1000,"cacheWrite":400,"cacheRead":800,"cost":{"total":0.05}},"content":[]}}`,
		`{"type":"message","id":"u3","timestamp":"2026-12-13T10:05:40Z","message":{"role":"user","content":"Item Y: impl"}}`,
		`{"type":"message","id":"a3","timestamp":"2026-12-13T10:06:00Z","message":{"role":"assistant","model":"m1","usage":{"input":80,"output":1200,"cacheWrite":300,"cacheRead":600,"cost":{"total":0.16}},"content":[]}}`,
	}, "\n")+"\n")
	// rev1: Y clean delta 0.04 (first pass), Z follow-up round0 0.02
	writeFile(t, filepath.Join(piDir, "rev.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"rev1","timestamp":"2026-12-13T10:07:15Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:07:20Z","message":{"role":"user","content":"Item Y: delta"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:07:30Z","message":{"role":"assistant","model":"m1","usage":{"input":40,"output":600,"cost":{"total":0.04}},"content":[]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:11:15Z","message":{"role":"user","content":"Item Z: round0"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:11:25Z","message":{"role":"assistant","model":"m1","usage":{"input":30,"output":400,"cost":{"total":0.02}},"content":[]}}`,
	}, "\n")+"\n")
	// spec1: Z design 0.10, Z round-0 fixes 0.03
	writeFile(t, filepath.Join(piDir, "spec.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"spec1","timestamp":"2026-12-13T10:08:10Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:08:20Z","message":{"role":"user","content":"Item Z: design"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:08:30Z","message":{"role":"assistant","model":"m1","usage":{"input":60,"output":1000,"cost":{"total":0.10}},"content":[]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:10:10Z","message":{"role":"user","content":"Item Z: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:10:30Z","message":{"role":"assistant","model":"m1","usage":{"input":20,"output":500,"cost":{"total":0.03}},"content":[]}}`,
	}, "\n")+"\n")
	// orch: pure round 0.04 during X fixes (no item prompt before it), then wrong-holder Z 0.01 during Z fixes -> (unclassified)
	writeFile(t, filepath.Join(piDir, "orch-round.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"orch","timestamp":"2026-12-13T10:04:15Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:04:20Z","message":{"role":"user","content":"check status"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:04:25Z","message":{"role":"assistant","model":"m1","usage":{"input":20,"output":300,"cost":{"total":0.04}},"content":[]}}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(piDir, "orch-z.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"orch","timestamp":"2026-12-13T10:10:15Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:10:20Z","message":{"role":"user","content":"Item Z: check"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:10:25Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":200,"cost":{"total":0.01}},"content":[]}}`,
	}, "\n")+"\n")
	// Claude mixed across X (first pass) & X (fixes) -> (mixed) in By category too: 1.25, with distinct non-zero cache tokens and 3 tool_use calls
	writeFile(t, filepath.Join(clBase, encodeClaudeFolder(f), "cl.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"cmix","agentName":"impl1","timestamp":"2026-12-13T10:02:10Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"assistant","sessionId":"cmix","agentName":"impl1","timestamp":"2026-12-13T10:02:20Z","message":{"id":"m1","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":3000,"cache_creation_input_tokens":2100,"cache_read_input_tokens":5500},"content":[{"type":"tool_use","id":"cu1","name":"Read","input":{"file_path":"a.go"}},{"type":"tool_use","id":"cu2","name":"Bash","input":{"command":"go test"}}]}}`,
		`{"type":"user","sessionId":"cmix","agentName":"impl1","timestamp":"2026-12-13T10:04:40Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"assistant","sessionId":"cmix","agentName":"impl1","timestamp":"2026-12-13T10:04:45Z","message":{"id":"m2","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":2000,"cache_creation_input_tokens":900,"cache_read_input_tokens":1500},"content":[{"type":"tool_use","id":"cu3","name":"Edit","input":{"file_path":"a.go"}}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n")+"\n")

	opts := Options{
		TargetDir:         f,
		PiSessionsDir:     piBase,
		ClaudeProjectsDir: clBase,
		LookupEnv:         mapLookup(map[string]string{"HOME": root}),
	}
	rep, err := Read(opts)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	assertTwoWayReconciliation(t, rep)

	// Reconcile Total with costs.Read and costs.BuildBreakdown
	costRep, err := costs.Read(opts)
	if err != nil {
		t.Fatalf("costs.Read: %v", err)
	}
	if rep.CategoryTotal.Responses != costRep.Total.Responses ||
		rep.CategoryTotal.Tools != costRep.Total.Tools ||
		rep.CategoryTotal.Output != costRep.Total.Output ||
		rep.CategoryTotal.CacheWrite != costRep.Total.CacheWrite ||
		rep.CategoryTotal.CacheRead != costRep.Total.CacheRead ||
		rep.CategoryTotal.Input != costRep.Total.Input ||
		math.Abs(rep.CategoryTotal.Cost-costRep.Total.Cost) > 1e-9 {
		t.Fatalf("CategoryTotal != costs.Read Total: rework=%+v costs=%+v", rep.CategoryTotal, costRep.Total)
	}

	wantOrder := []Category{
		CatFirstPass, CatFixesRound0, CatFixesCodeReview, CatFollowUpReview,
		CatRound, CatUnclassified, CatMixed,
	}
	if len(rep.Categories) != len(wantOrder) {
		t.Fatalf("categories count = %d, want %d", len(rep.Categories), len(wantOrder))
	}
	for i, w := range wantOrder {
		if rep.Categories[i].Category != w {
			t.Fatalf("category[%d] = %q, want %q", i, rep.Categories[i].Category, w)
		}
	}

	md := formatMarkdown(t, rep)
	wantLines := []string{
		"## By category",
		"| Category | Responses | Tool calls | Output | Cache written | Cache read | Input | Unknown sessions | Known cost (est.) |",
		"| first pass | 4 | 1 | 4.8K | 1.5K | 4.0K | 0.3K | 0 | 0.55 |",
		"| fixes (round 0) | 1 | 0 | 0.5K | 0.0K | 0.0K | 0.0K | 0 | 0.03 |",
		"| fixes (code review) | 1 | 0 | 1.0K | 0.4K | 0.8K | 0.1K | 0 | 0.05 |",
		"| follow-up review | 1 | 0 | 0.4K | 0.0K | 0.0K | 0.0K | 0 | 0.02 |",
		"| (round) | 1 | 0 | 0.3K | 0.0K | 0.0K | 0.0K | 0 | 0.04 |",
		"| (unclassified) | 1 | 0 | 0.2K | 0.0K | 0.0K | 0.0K | 0 | 0.01 |",
		"| (mixed) | 2 | 3 | 5.0K | 3.0K | 7.0K | 0.2K | 0 | 1.25 |",
		"| Total | 11 | 4 | 12.2K | 4.9K | 11.8K | 0.6K | 0 | 1.95 |",
	}
	for _, wl := range wantLines {
		if !strings.Contains(md, wl) {
			t.Fatalf("missing line %q in:\n%s", wl, md)
		}
	}
}

func TestRework_R4_AC2_ByItemLayoutSortingAndReconciliation(t *testing.T) {
	t.Parallel()

	// Build a pure AttributedInput to exercise exact sorting tie-breaks:
	// - X: 0.25 first pass + 0.05 fixes (code review) = 0.30 (never 0.35)
	// - B & A: tied at cost 0.20, B has higher Output (2000 vs 1000) -> B before A
	// - D & C: tied at cost 0.10 and Output 500 -> C before D (ascending label)
	// - E: 0.00 known cost -> before U (unknown-only "?")
	// - (round) before (mixed) after named items
	floatPtr := func(v float64) *float64 { return &v }
	h := FoldHistory([]byte(standardReworkEvents()))

	tX1 := mustTime(t, "2026-12-13T10:02:00.000Z")
	tXFix := mustTime(t, "2026-12-13T10:04:30.000Z")
	tY := mustTime(t, "2026-12-13T10:06:00.000Z")

	input := &costs.AttributedInput{
		Sessions: []sessions.AttributedSession{
			{
				Kind:  "pi",
				Agent: "impl1",
				Cost:  floatPtr(0.90),
				Responses: []sessions.AttributedResponse{
					{Item: "X", Timestamp: &tX1, Output: 1000, Cost: floatPtr(0.25)},
					{Item: "X", Timestamp: &tXFix, Output: 500, Cost: floatPtr(0.05)},
					{Item: "B", Timestamp: &tY, Output: 2000, Cost: floatPtr(0.20)},
					{Item: "A", Timestamp: &tY, Output: 1000, Cost: floatPtr(0.20)},
					{Item: "D", Timestamp: &tY, Output: 500, Cost: floatPtr(0.10)},
					{Item: "C", Timestamp: &tY, Output: 500, Cost: floatPtr(0.10)},
					{Item: "E", Timestamp: &tY, Output: 100, Cost: floatPtr(0.00)},
					{Item: "", Timestamp: &tXFix, Output: 300, Cost: floatPtr(0.04)},
				},
			},
			{
				Kind:         "claude",
				Agent:        "impl1",
				Cost:         nil, // unknown-only item U
				HasCostState: false,
				ItemAttr:     sessions.DimensionAttribution{Class: sessions.AttributionValue, Value: "U"},
				Responses: []sessions.AttributedResponse{
					{Item: "U", Timestamp: &tY, Output: 9999},
				},
			},
			{
				Kind:         "claude",
				Agent:        "impl1",
				Cost:         floatPtr(1.25),
				HasCostState: true,
				ItemAttr:     sessions.DimensionAttribution{Class: sessions.AttributionMixed},
				Responses: []sessions.AttributedResponse{
					{Item: "X", Timestamp: &tX1, Output: 2000},
					{Item: "Y", Timestamp: &tY, Output: 2000},
				},
			},
		},
	}
	input.Coverage = costs.ComputeCoverage(input.Sessions)

	rep := Build(input, h)
	assertTwoWayReconciliation(t, rep)

	// Verify exact row order against hand-worked expectations AND costs.BuildBreakdown(DimItem).
	wantLabels := []string{"X", "B", "A", "C", "D", "E", "U", "(round)", "(mixed)"}
	if len(rep.Items) != len(wantLabels) {
		t.Fatalf("items len = %d, want %d: %+v", len(rep.Items), len(wantLabels), rep.Items)
	}
	for i, w := range wantLabels {
		if rep.Items[i].Label != w {
			t.Fatalf("item[%d] = %q, want %q", i, rep.Items[i].Label, w)
		}
	}

	cRep := costs.BuildBreakdown(input, []costs.Dimension{costs.DimItem})
	cRows := cRep.Tables[0].Rows
	if len(cRows) != len(rep.Items) {
		t.Fatalf("costs --by item row count %d != rework %d", len(cRows), len(rep.Items))
	}
	for i := range cRows {
		if cRows[i].Label != rep.Items[i].Label ||
			cRows[i].UnknownSessions != rep.Items[i].UnknownSessions ||
			cRows[i].HasKnownCost != rep.Items[i].HasKnownCost ||
			math.Abs(cRows[i].Cost-rep.Items[i].Cost) > 1e-9 {
			t.Fatalf("row[%d] diverges from costs --by item: costs=%+v rework=%+v", i, cRows[i], rep.Items[i])
		}
	}

	md := formatMarkdown(t, rep)
	if !strings.Contains(md, "| Item | First pass | Fixes (round 0) | Fixes (code review) | Follow-up review | Round | Unclassified | Mixed | Unknown sessions | Known cost (est.) |") {
		t.Fatalf("missing 10-column By item header:\n%s", md)
	}
	// X must show 0.25 + 0.05 = 0.30 (never 0.35).
	if !strings.Contains(md, "| X | 0.25 | 0.00 | 0.05 | 0.00 | 0.00 | 0.00 | 0.00 | 0 | 0.30 |") {
		t.Fatalf("X row mismatch:\n%s", md)
	}
	if strings.Contains(md, "| X |") && strings.Contains(md, "| 0.35 |") {
		t.Fatalf("X double-counted fixes into 0.35:\n%s", md)
	}
}

func TestRework_R4_AC3_TokenUnitsAndCostCellFormatting(t *testing.T) {
	t.Parallel()

	floatPtr := func(v float64) *float64 { return &v }
	h := FoldHistory([]byte(standardReworkEvents()))
	tX1 := mustTime(t, "2026-12-13T10:02:00.000Z")
	tXFix := mustTime(t, "2026-12-13T10:04:30.000Z")

	// Threshold 999,999 -> thousands (%.1fK)
	inLow := &costs.AttributedInput{
		Sessions: []sessions.AttributedSession{
			{
				Kind:  "pi",
				Agent: "impl1",
				Cost:  floatPtr(0.10),
				Responses: []sessions.AttributedResponse{
					{Item: "X", Timestamp: &tX1, Output: 999_999, Cost: floatPtr(0.10)},
				},
			},
			{
				Kind:         "claude",
				Agent:        "impl1",
				Cost:         nil,
				HasCostState: false,
				ItemAttr:     sessions.DimensionAttribution{Class: sessions.AttributionValue, Value: "X"},
				Responses: []sessions.AttributedResponse{
					{Item: "X", Timestamp: &tXFix, Output: 0},
				},
			},
		},
	}
	inLow.Coverage = costs.ComputeCoverage(inLow.Sessions)
	mdLow := formatMarkdown(t, Build(inLow, h))
	if !strings.Contains(mdLow, "| first pass | 1 | 0 | 1000.0K |") || !strings.Contains(mdLow, "Tokens in thousands.") {
		t.Fatalf("999,999 output tokens must use thousands (%%.1fK):\n%s", mdLow)
	}
	// X has 0.10 first pass, ? fixes (code review), 0.10 + total
	if !strings.Contains(mdLow, "| X | 0.10 | 0.00 | ? | 0.00 | 0.00 | 0.00 | 0.00 | 1 | 0.10 + |") {
		t.Fatalf("cost cells (%%.2f, ?, %%.2f +) mismatch:\n%s", mdLow)
	}

	// Threshold 1,000,000 -> millions (%.2fM)
	inHigh := &costs.AttributedInput{
		Sessions: []sessions.AttributedSession{
			{
				Kind:  "pi",
				Agent: "impl1",
				Cost:  floatPtr(0.10),
				Responses: []sessions.AttributedResponse{
					{Item: "X", Timestamp: &tX1, Output: 1_000_000, Cost: floatPtr(0.10)},
				},
			},
		},
	}
	inHigh.Coverage = costs.ComputeCoverage(inHigh.Sessions)
	mdHigh := formatMarkdown(t, Build(inHigh, h))
	if !strings.Contains(mdHigh, "| first pass | 1 | 0 | 1.00M |") || !strings.Contains(mdHigh, "Tokens in millions.") {
		t.Fatalf("1,000,000 output tokens must use millions (%%.2fM):\n%s", mdHigh)
	}
}

func TestRework_R4_AC4_CoverageMissingCostNoteAndFooter(t *testing.T) {
	t.Parallel()

	floatPtr := func(v float64) *float64 { return &v }
	h := FoldHistory([]byte(standardReworkEvents()))
	tX1 := mustTime(t, "2026-12-13T10:02:00.000Z")
	tXFix := mustTime(t, "2026-12-13T10:04:30.000Z")

	// Run 1: 1 costed pi + 1 open Claude + 1 pre-since Claude => 1/3 costed, 2 unknown (1 open, 1 before --since)
	inMixed := &costs.AttributedInput{
		Sessions: []sessions.AttributedSession{
			{
				Kind:      "pi",
				Agent:     "impl1",
				Cost:      floatPtr(0.25),
				Responses: []sessions.AttributedResponse{{Item: "X", Timestamp: &tX1, Output: 1000, Cost: floatPtr(0.25)}},
			},
			{
				Kind:         "claude",
				Agent:        "impl1",
				Cost:         nil,
				HasCostState: false, // open without cost-state
				ItemAttr:     sessions.DimensionAttribution{Class: sessions.AttributionValue, Value: "X"},
				Responses:    []sessions.AttributedResponse{{Item: "X", Timestamp: &tXFix, Output: 500}},
			},
			{
				Kind:         "claude",
				Agent:        "impl1",
				Cost:         nil,
				HasCostState: true, // had cost-state, but started before --since
				ItemAttr:     sessions.DimensionAttribution{Class: sessions.AttributionValue, Value: "X"},
				Responses:    []sessions.AttributedResponse{{Item: "X", Timestamp: &tXFix, Output: 500}},
			},
		},
	}
	inMixed.Coverage = costs.ComputeCoverage(inMixed.Sessions)
	mdMixed := formatMarkdown(t, Build(inMixed, h))

	wantCov := "Coverage: 1/3 included sessions costed (2 unknown: 1 open without cost-state, 1 started before --since)."
	wantMissing := "+ 2 session(s) are not in the cost: Claude Code writes the cost of a session when the session ends, and for the whole session. A session still open, or one that started before --since, has none here. ? means that none of the agent's sessions has one."
	wantFooter := "Tokens in thousands. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill."
	for _, want := range []string{wantCov, wantMissing, wantFooter} {
		if !strings.Contains(mdMixed, want) {
			t.Fatalf("missing %q in:\n%s", want, mdMixed)
		}
	}

	// Run 2: Fully costed => keeps Coverage and footer, omits "+ ... session(s) are not in the cost"
	inFull := &costs.AttributedInput{
		Sessions: []sessions.AttributedSession{inMixed.Sessions[0]},
	}
	inFull.Coverage = costs.ComputeCoverage(inFull.Sessions)
	mdFull := formatMarkdown(t, Build(inFull, h))

	wantCovFull := "Coverage: 1/1 included sessions costed (0 unknown: 0 open without cost-state, 0 started before --since)."
	if !strings.Contains(mdFull, wantCovFull) || !strings.Contains(mdFull, wantFooter) {
		t.Fatalf("fully costed run missing coverage or footer:\n%s", mdFull)
	}
	if strings.Contains(mdFull, "session(s) are not in the cost") {
		t.Fatalf("fully costed run must omit missing-cost paragraph:\n%s", mdFull)
	}
}

func reworkSection(t *testing.T, md, heading string) string {
	t.Helper()
	idx := strings.Index(md, heading+"\n")
	if idx < 0 {
		t.Fatalf("section %q not found in:\n%s", heading, md)
	}
	rest := md[idx+len(heading)+1:]
	end := len(rest)
	for _, marker := range []string{"\n## By ", "\nCoverage: "} {
		if i := strings.Index(rest, marker); i >= 0 && i < end {
			end = i
		}
	}
	return rest[:end]
}

func reworkEventsWithRoundItem() string {
	return strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"test-r11","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"Round","ref":null,"data":{"title":"Item Round","kind":"feature","feature":"feat-r","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/round","branch":"round","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"feat-y","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/ui","branch":"ui","base":"main"}]},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"Round","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"impl1","type":"step.done","item":"Round","ref":null,"data":{"step":"implementation","commits":{"repo":"111aaaa"}},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:03:10.000Z","actor":"orch","type":"item.assigned","item":"Round","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:03:30.000Z","actor":"rev1","type":"review.round","item":"Round","ref":null,"data":{"round":1,"on":"code","commits":{"repo":"111aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"fix"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"Round","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
		`{"seq":9,"at":"2026-12-13T10:05:10.000Z","actor":"impl1","type":"step.done","item":"Round","ref":null,"data":{"step":"fixes","commits":{"repo":"111bbbb"}},"text":""}`,
		`{"seq":10,"at":"2026-12-13T10:05:30.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{"seq":11,"at":"2026-12-13T10:06:30.000Z","actor":"impl1","type":"step.done","item":"Y","ref":null,"data":{"step":"implementation","commits":{"repo":"222aaaa"}},"text":""}`,
	}, "\n") + "\n"
}

func assertItemTableMatchesCosts(t *testing.T, in *costs.AttributedInput, rep *Report) {
	t.Helper()
	cb := costs.BuildBreakdown(in, []costs.Dimension{costs.DimItem})
	cRows := cb.Tables[0].Rows
	if len(cRows) != len(rep.Items) {
		t.Fatalf("costs --by item rows (%d) != rework Items (%d)", len(cRows), len(rep.Items))
	}
	for i := range cRows {
		if cRows[i].Label != rep.Items[i].Label ||
			cRows[i].UnknownSessions != rep.Items[i].UnknownSessions ||
			costs.FormatBreakdownCost(cRows[i].HasKnownCost, cRows[i].Cost, cRows[i].UnknownSessions) !=
				costs.FormatBreakdownCost(rep.Items[i].HasKnownCost, rep.Items[i].Cost, rep.Items[i].UnknownSessions) {
			t.Fatalf("row[%d] diverges from costs --by item: costs=%+v rework=%+v", i, cRows[i], rep.Items[i])
		}
	}
	if cb.Tables[0].Total.UnknownSessions != rep.ItemTotal.UnknownSessions ||
		costs.FormatBreakdownCost(cb.Tables[0].Total.HasKnownCost, cb.Tables[0].Total.Cost, cb.Tables[0].Total.UnknownSessions) !=
			costs.FormatBreakdownCost(rep.ItemTotal.HasKnownCost, rep.ItemTotal.Cost, rep.ItemTotal.UnknownSessions) {
		t.Fatalf("Total diverges from costs --by item: costs=%+v rework=%+v", cb.Tables[0].Total, rep.ItemTotal)
	}
}

func TestRework_R4_AC5_ByCategoryVerticalRoundingNotes(t *testing.T) {
	t.Parallel()

	floatPtr := func(v float64) *float64 { return &v }
	h := FoldHistory([]byte(standardReworkEvents()))
	tImpl := mustTime(t, "2026-12-13T10:02:00.000Z")
	tFix := mustTime(t, "2026-12-13T10:04:30.000Z")

	for _, tc := range []struct {
		name     string
		costEach float64
		wantDiff string
	}{
		{"pos_014", 0.014, "+0.01"},
		{"neg_016", 0.016, "-0.01"},
	} {
		in := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{
					Kind:  "pi",
					Agent: "impl1",
					Cost:  floatPtr(tc.costEach * 2),
					Responses: []sessions.AttributedResponse{
						{Item: "X", Timestamp: &tImpl, Output: 499940, CacheWrite: 140, CacheRead: 160, Input: 140, Cost: floatPtr(tc.costEach)},
						{Item: "X", Timestamp: &tFix, Output: 499940, CacheWrite: 140, CacheRead: 160, Input: 140, Cost: floatPtr(tc.costEach)},
					},
				},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		md := formatMarkdown(t, Build(in, h))
		catSec := reworkSection(t, md, "## By category")

		wantNote := fmt.Sprintf(
			"Rounding difference in ## By category (displayed total minus sum of displayed known values): columns Output +0.1K, Cache written +0.1K, Cache read -0.1K, Input +0.1K, Known cost (est.) %s.",
			tc.wantDiff,
		)
		if !strings.Contains(catSec, "\n\n"+wantNote+"\n") {
			t.Fatalf("%s: missing expected By category note:\nwant: %s\ngot:\n%s", tc.name, wantNote, catSec)
		}
		if strings.Contains(catSec, "\nNote:") {
			t.Fatalf("%s: rounding note must not start with Note::\n%s", tc.name, catSec)
		}
		if !strings.Contains(catSec, "| Total | 2 | 0 | 999.9K | 0.3K | 0.3K | 0.3K | 0 | 0.03 |") {
			t.Fatalf("%s: authoritative Total cell altered:\n%s", tc.name, catSec)
		}
		for _, line := range strings.Split(catSec, "\n") {
			if strings.HasPrefix(line, "| ") && strings.Contains(strings.ToLower(line), "rounding") {
				t.Fatalf("%s: unexpected rounding row inside table: %q", tc.name, line)
			}
		}
	}
}

func TestRework_R4_AC6_ByItemHorizontalRoundingNotes(t *testing.T) {
	t.Parallel()

	floatPtr := func(v float64) *float64 { return &v }
	tImpl := mustTime(t, "2026-12-13T10:02:00.000Z")
	tFix := mustTime(t, "2026-12-13T10:04:30.000Z")

	t.Run("item_x_pos_and_neg", func(t *testing.T) {
		t.Parallel()
		h := FoldHistory([]byte(standardReworkEvents()))
		for _, tc := range []struct {
			name     string
			costEach float64
			wantDiff string
		}{
			{"pos", 0.014, "+0.01"},
			{"neg", 0.016, "-0.01"},
		} {
			in := &costs.AttributedInput{
				Sessions: []sessions.AttributedSession{
					{
						Kind:  "pi",
						Agent: "impl1",
						Cost:  floatPtr(tc.costEach * 2),
						Responses: []sessions.AttributedResponse{
							{Item: "X", Timestamp: &tImpl, Output: 1000, Cost: floatPtr(tc.costEach)},
							{Item: "X", Timestamp: &tFix, Output: 1000, Cost: floatPtr(tc.costEach)},
						},
					},
				},
			}
			in.Coverage = costs.ComputeCoverage(in.Sessions)
			rep := Build(in, h)
			assertItemTableMatchesCosts(t, in, rep)
			itemSec := reworkSection(t, formatMarkdown(t, rep), "## By item")
			wantNote := fmt.Sprintf(
				"Rounding difference in ## By item (displayed total minus sum of displayed known values): rows X %s, Total %s.",
				tc.wantDiff, tc.wantDiff,
			)
			if !strings.Contains(itemSec, "\n\n"+wantNote+"\n") {
				t.Fatalf("%s: missing expected note:\nwant: %s\ngot:\n%s", tc.name, wantNote, itemSec)
			}
			if !strings.Contains(itemSec, "| 0 | 0.03 |") {
				t.Fatalf("%s: item total altered:\n%s", tc.name, itemSec)
			}
		}
	})

	t.Run("item_id_colliding_with_header", func(t *testing.T) {
		t.Parallel()
		h := FoldHistory([]byte(reworkEventsWithRoundItem()))
		in := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{
					Kind:  "pi",
					Agent: "impl1",
					Cost:  floatPtr(0.028),
					Responses: []sessions.AttributedResponse{
						{Item: "Round", Timestamp: &tImpl, Output: 1000, Cost: floatPtr(0.014)},
						{Item: "Round", Timestamp: &tFix, Output: 1000, Cost: floatPtr(0.014)},
					},
				},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		rep := Build(in, h)
		assertItemTableMatchesCosts(t, in, rep)
		itemSec := reworkSection(t, formatMarkdown(t, rep), "## By item")
		wantNote := "Rounding difference in ## By item (displayed total minus sum of displayed known values): rows Round +0.01, Total +0.01."
		if !strings.Contains(itemSec, "\n\n"+wantNote+"\n") {
			t.Fatalf("missing expected horizontal note with rows Round:\nwant: %s\ngot:\n%s", wantNote, itemSec)
		}
	})

	t.Run("mixed_bucket_horizontal", func(t *testing.T) {
		t.Parallel()
		h := FoldHistory([]byte(standardReworkEvents()))
		tY := mustTime(t, "2026-12-13T10:06:00.000Z")
		in := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{
					Kind:     "claude",
					Agent:    "impl1",
					Cost:     floatPtr(0.014),
					ItemAttr: sessions.DimensionAttribution{Class: sessions.AttributionMixed},
					Responses: []sessions.AttributedResponse{
						{Item: "X", Timestamp: &tImpl, Output: 1000},
						{Item: "Y", Timestamp: &tY, Output: 1000},
					},
				},
				{
					Kind:     "claude",
					Agent:    "impl1",
					Cost:     floatPtr(0.014),
					ItemAttr: sessions.DimensionAttribution{Class: sessions.AttributionMixed},
					Responses: []sessions.AttributedResponse{
						{Item: "X", Timestamp: &tImpl, Output: 1000},
						{Item: "X", Timestamp: &tFix, Output: 1000},
					},
				},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		rep := Build(in, h)
		assertItemTableMatchesCosts(t, in, rep)
		itemSec := reworkSection(t, formatMarkdown(t, rep), "## By item")
		wantNote := "Rounding difference in ## By item (displayed total minus sum of displayed known values): rows (mixed) +0.01, Total +0.01."
		if !strings.Contains(itemSec, "\n\n"+wantNote+"\n") {
			t.Fatalf("missing expected (mixed) horizontal note:\nwant: %s\ngot:\n%s", wantNote, itemSec)
		}
	})

	t.Run("synthetic_all_seven_categories", func(t *testing.T) {
		t.Parallel()
		// Every one of the 7 categories appears in two rows (including row (round)),
		// so dropping any single index from []int{1, 2, 3, 4, 5, 6, 7} shifts +0.01 to +0.02.
		rowLabels := []string{"A1", "A2", "A3", "A4", "(round)", "A5", "A6"}
		items := make([]ItemRow, 0, len(allItemColumns))
		tot := ItemRow{Label: "Total", Categories: map[Category]CostCell{}, HasKnownCost: true}
		for i := 0; i < len(allItemColumns); i++ {
			c1 := allItemColumns[i]
			c2 := allItemColumns[(i+1)%len(allItemColumns)]
			row := ItemRow{
				Label:        rowLabels[i],
				HasKnownCost: true,
				Cost:         0.028,
				Categories: map[Category]CostCell{
					c1: {HasKnownCost: true, Cost: 0.014},
					c2: {HasKnownCost: true, Cost: 0.014},
				},
			}
			items = append(items, row)
			tot.Cost += 0.028
			t1 := tot.Categories[c1]
			t1.HasKnownCost = true
			t1.Cost += 0.014
			tot.Categories[c1] = t1
			t2 := tot.Categories[c2]
			t2.HasKnownCost = true
			t2.Cost += 0.014
			tot.Categories[c2] = t2
		}
		rep := &Report{
			Items:     items,
			ItemTotal: tot,
			Coverage:  costs.Coverage{TotalSessions: 1, CostedSessions: 1},
		}
		itemSec := reworkSection(t, formatMarkdown(t, rep), "## By item")
		wantPrefix := "Rounding difference in ## By item (displayed total minus sum of displayed known values): rows A1 +0.01, A2 +0.01, A3 +0.01, A4 +0.01, (round) +0.01, A5 +0.01, A6 +0.01"
		if !strings.Contains(itemSec, "\n\n"+wantPrefix) {
			t.Fatalf("synthetic 7-category horizontal note mismatch:\nwant prefix: %s\ngot:\n%s", wantPrefix, itemSec)
		}
	})
}

func TestRework_R4_AC7_ByItemVerticalAndDualAxisRoundingNotes(t *testing.T) {
	t.Parallel()

	floatPtr := func(v float64) *float64 { return &v }
	tImpl := mustTime(t, "2026-12-13T10:02:00.000Z")
	tFix := mustTime(t, "2026-12-13T10:04:30.000Z")
	tY := mustTime(t, "2026-12-13T10:06:00.000Z")
	tRound := mustTime(t, "2026-12-13T10:00:05.000Z")

	// (a) X and Y both in First pass: 0.014 (+0.01) and 0.016 (-0.01).
	hStd := FoldHistory([]byte(standardReworkEvents()))
	for _, tc := range []struct {
		name     string
		costEach float64
		wantDiff string
	}{
		{"pos", 0.014, "+0.01"},
		{"neg", 0.016, "-0.01"},
	} {
		in := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{
					Kind:  "pi",
					Agent: "impl1",
					Cost:  floatPtr(tc.costEach * 2),
					Responses: []sessions.AttributedResponse{
						{Item: "X", Timestamp: &tImpl, Output: 1000, Cost: floatPtr(tc.costEach)},
						{Item: "Y", Timestamp: &tY, Output: 1000, Cost: floatPtr(tc.costEach)},
					},
				},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		rep := Build(in, hStd)
		assertItemTableMatchesCosts(t, in, rep)
		itemSec := reworkSection(t, formatMarkdown(t, rep), "## By item")
		wantNote := fmt.Sprintf(
			"Rounding difference in ## By item (displayed total minus sum of displayed known values): columns First pass %s, Known cost (est.) %s.",
			tc.wantDiff, tc.wantDiff,
		)
		if !strings.Contains(itemSec, "\n\n"+wantNote+"\n") {
			t.Fatalf("(a) %s missing expected note:\nwant: %s\ngot:\n%s", tc.name, wantNote, itemSec)
		}
	}

	// (b) X First pass 0.014 + Y Fixes (code review) 0.014 -> row Total +0.01; column Known cost (est.) +0.01.
	{
		hXY := FoldHistory([]byte(strings.Join([]string{
			`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"test-b","version":"0.8.0"},"text":""}`,
			`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"X","kind":"feature","feature":"fx","source":"p","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
			`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Y","kind":"feature","feature":"fy","source":"p","worktrees":[{"repo":"r","path":"wt/r/y","branch":"y","base":"main"}]},"text":""}`,
			`{"seq":4,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
			`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"r":"111aaaa"}},"text":""}`,
			`{"seq":6,"at":"2026-12-13T10:03:10.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
			`{"seq":7,"at":"2026-12-13T10:03:30.000Z","actor":"rev1","type":"review.round","item":"Y","ref":null,"data":{"round":1,"on":"code","commits":{"r":"222aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"b.go:1","title":"fix"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
			`{"seq":8,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
			`{"seq":9,"at":"2026-12-13T10:05:10.000Z","actor":"impl1","type":"step.done","item":"Y","ref":null,"data":{"step":"fixes","commits":{"r":"333aaaa"}},"text":""}`,
		}, "\n") + "\n"))
		in := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{
					Kind:  "pi",
					Agent: "impl1",
					Cost:  floatPtr(0.028),
					Responses: []sessions.AttributedResponse{
						{Item: "X", Timestamp: &tImpl, Output: 1000, Cost: floatPtr(0.014)},
						{Item: "Y", Timestamp: &tFix, Output: 1000, Cost: floatPtr(0.014)},
					},
				},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		rep := Build(in, hXY)
		assertItemTableMatchesCosts(t, in, rep)
		itemSec := reworkSection(t, formatMarkdown(t, rep), "## By item")
		wantNote := "Rounding difference in ## By item (displayed total minus sum of displayed known values): row Total +0.01; column Known cost (est.) +0.01."
		if !strings.Contains(itemSec, "\n\n"+wantNote+"\n") {
			t.Fatalf("(b) missing expected dual-axis note:\nwant: %s\ngot:\n%s", wantNote, itemSec)
		}
	}

	// (c) Dual-axis collision with item ID "Round" + Y + (round).
	{
		hRound := FoldHistory([]byte(reworkEventsWithRoundItem()))
		in := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{
					Kind:  "pi",
					Agent: "impl1",
					Cost:  floatPtr(0.056),
					Responses: []sessions.AttributedResponse{
						{Item: "", Timestamp: &tRound, Output: 1000, Cost: floatPtr(0.014)},
						{Item: "Round", Timestamp: &tImpl, Output: 1000, Cost: floatPtr(0.014)},
						{Item: "Round", Timestamp: &tFix, Output: 1000, Cost: floatPtr(0.014)},
						{Item: "Y", Timestamp: &tY, Output: 1000, Cost: floatPtr(0.014)},
					},
				},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		rep := Build(in, hRound)
		assertItemTableMatchesCosts(t, in, rep)
		itemSec := reworkSection(t, formatMarkdown(t, rep), "## By item")
		wantNote := "Rounding difference in ## By item (displayed total minus sum of displayed known values): rows Round +0.01, Total +0.01; columns First pass +0.01, Known cost (est.) +0.01."
		if !strings.Contains(itemSec, "\n\n"+wantNote+"\n") {
			t.Fatalf("(c) missing expected dual-axis Round collision note:\nwant: %s\ngot:\n%s", wantNote, itemSec)
		}
	}

	// (d) Direct synthetic &Report{} exercising all 8 vertical cost columns simultaneously.
	// 3 rows each with 0.014 in all 7 categories: every category col has 0.03 vs 0.04 (+0.01),
	// and Known cost (est.) has 0.10*3=0.30 vs 0.294->0.29 (-0.01).
	{
		makeRow := func(label string) ItemRow {
			cats := make(map[Category]CostCell, len(allItemColumns))
			for _, c := range allItemColumns {
				cats[c] = CostCell{HasKnownCost: true, Cost: 0.014}
			}
			return ItemRow{Label: label, Categories: cats, HasKnownCost: true, Cost: 7 * 0.014}
		}
		totCats := make(map[Category]CostCell, len(allItemColumns))
		for _, c := range allItemColumns {
			totCats[c] = CostCell{HasKnownCost: true, Cost: 3 * 0.014}
		}
		rep := &Report{
			Items:     []ItemRow{makeRow("A"), makeRow("B"), makeRow("C")},
			ItemTotal: ItemRow{Label: "Total", Categories: totCats, HasKnownCost: true, Cost: 21 * 0.014},
			Coverage:  costs.Coverage{TotalSessions: 1, CostedSessions: 1},
		}
		itemSec := reworkSection(t, formatMarkdown(t, rep), "## By item")
		wantCols := "columns First pass +0.01, Fixes (round 0) +0.01, Fixes (code review) +0.01, Follow-up review +0.01, Round +0.01, Unclassified +0.01, Mixed +0.01, Known cost (est.) -0.01."
		if !strings.Contains(itemSec, wantCols) {
			t.Fatalf("(d) synthetic 8-column vertical note mismatch:\nwant substring: %s\ngot:\n%s", wantCols, itemSec)
		}
	}
}

func TestRework_R4_AC8_OmitZeroRoundingDifferences(t *testing.T) {
	t.Parallel()

	floatPtr := func(v float64) *float64 { return &v }
	h := FoldHistory([]byte(standardReworkEvents()))
	tImpl := mustTime(t, "2026-12-13T10:02:00.000Z")
	tFix := mustTime(t, "2026-12-13T10:04:30.000Z")

	// Exact sum 0.25 + 0.05 and all-zero 0.00 + 0.00 -> zero rounding notes on both tables.
	for _, tc := range []struct {
		name   string
		c1, c2 float64
		tok    int64
	}{
		{"exact_025_005", 0.25, 0.05, 1000},
		{"all_zero", 0.00, 0.00, 0},
	} {
		in := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{
					Kind:  "pi",
					Agent: "impl1",
					Cost:  floatPtr(tc.c1 + tc.c2),
					Responses: []sessions.AttributedResponse{
						{Item: "X", Timestamp: &tImpl, Output: tc.tok, Cost: floatPtr(tc.c1)},
						{Item: "X", Timestamp: &tFix, Output: tc.tok, Cost: floatPtr(tc.c2)},
					},
				},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		md := formatMarkdown(t, Build(in, h))
		if strings.Contains(md, "Rounding difference") {
			t.Fatalf("%s expected zero rounding notes:\n%s", tc.name, md)
		}
	}

	// Asymmetric: token diff only in ## By category, exact cost -> note on ## By category only, none on ## By item.
	inAsym := &costs.AttributedInput{
		Sessions: []sessions.AttributedSession{
			{
				Kind:  "pi",
				Agent: "impl1",
				Cost:  floatPtr(0.30),
				Responses: []sessions.AttributedResponse{
					{Item: "X", Timestamp: &tImpl, Output: 140, Cost: floatPtr(0.25)},
					{Item: "X", Timestamp: &tFix, Output: 140, Cost: floatPtr(0.05)},
				},
			},
		},
	}
	inAsym.Coverage = costs.ComputeCoverage(inAsym.Sessions)
	mdAsym := formatMarkdown(t, Build(inAsym, h))
	if !strings.Contains(reworkSection(t, mdAsym, "## By category"), "column Output +0.1K.") {
		t.Fatalf("asymmetric fixture missing By category Output note:\n%s", mdAsym)
	}
	if strings.Contains(reworkSection(t, mdAsym, "## By item"), "Rounding difference") {
		t.Fatalf("asymmetric fixture must emit no By item note:\n%s", mdAsym)
	}
}

func TestRework_R4_AC9_UnknownPartialSpecialBucketsAndSince(t *testing.T) {
	t.Parallel()

	floatPtr := func(v float64) *float64 { return &v }
	h := FoldHistory([]byte(standardReworkEvents()))
	tImpl := mustTime(t, "2026-12-13T10:02:00.000Z")
	tFix := mustTime(t, "2026-12-13T10:04:30.000Z")

	// (a) Unknown-only ? run: zero cost rounding notes on either table, By category token diff preserved.
	{
		in := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{
					Kind: "claude", Agent: "impl1", Cost: nil, HasCostState: false,
					ItemAttr:  sessions.DimensionAttribution{Class: sessions.AttributionValue, Value: "X"},
					Responses: []sessions.AttributedResponse{{Item: "X", Timestamp: &tImpl, Output: 140}},
				},
				{
					Kind: "claude", Agent: "impl1", Cost: nil, HasCostState: false,
					ItemAttr:  sessions.DimensionAttribution{Class: sessions.AttributionValue, Value: "X"},
					Responses: []sessions.AttributedResponse{{Item: "X", Timestamp: &tFix, Output: 140}},
				},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		md := formatMarkdown(t, Build(in, h))
		catSec := reworkSection(t, md, "## By category")
		itemSec := reworkSection(t, md, "## By item")
		if !strings.Contains(catSec, "column Output +0.1K.") {
			t.Fatalf("(a) expected By category Output +0.1K note:\n%s", catSec)
		}
		if strings.Contains(catSec, "Known cost (est.) +") || strings.Contains(catSec, "Known cost (est.) -") {
			t.Fatalf("(a) unknown-only By category must omit cost note:\n%s", catSec)
		}
		if strings.Contains(itemSec, "Rounding difference") {
			t.Fatalf("(a) unknown-only By item must omit cost note:\n%s", itemSec)
		}
	}

	// (b) --since fixture: X has 0.01 + (0.014 pi + open Claude) in First pass, 0.01 (0.014 pi) in Fixes (code review),
	// and ? (closed pre-since Claude) in Follow-up review -> Total 0.03 +.
	{
		hFollow := FoldHistory([]byte(strings.Join([]string{
			`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"test-since","version":"0.8.0"},"text":""}`,
			`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"X","kind":"feature","feature":"fx","source":"p","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
			`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
			`{"seq":4,"at":"2026-12-13T10:03:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"r":"111aaaa"}},"text":""}`,
			`{"seq":5,"at":"2026-12-13T10:03:10.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
			`{"seq":6,"at":"2026-12-13T10:03:30.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"r":"111aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"fix"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
			`{"seq":7,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
			`{"seq":8,"at":"2026-12-13T10:05:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"fixes","commits":{"r":"222aaaa"}},"text":""}`,
			`{"seq":9,"at":"2026-12-13T10:05:10.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"delta","on":"code"},"text":""}`,
		}, "\n") + "\n"))
		tDelta := mustTime(t, "2026-12-13T10:05:20.000Z")
		in := &costs.AttributedInput{
			Since: true,
			Sessions: []sessions.AttributedSession{
				{
					Kind: "pi", Agent: "impl1", Cost: floatPtr(0.028),
					Responses: []sessions.AttributedResponse{
						{Item: "X", Timestamp: &tImpl, Output: 1000, Cost: floatPtr(0.014)},
						{Item: "X", Timestamp: &tFix, Output: 1000, Cost: floatPtr(0.014)},
					},
				},
				{
					Kind: "claude", Agent: "impl1", Cost: nil, HasCostState: false,
					ItemAttr:  sessions.DimensionAttribution{Class: sessions.AttributionValue, Value: "X"},
					Responses: []sessions.AttributedResponse{{Item: "X", Timestamp: &tImpl, Output: 1000}},
				},
				{
					Kind: "claude", Agent: "rev1", Cost: nil, HasCostState: true,
					ItemAttr:  sessions.DimensionAttribution{Class: sessions.AttributionValue, Value: "X"},
					Responses: []sessions.AttributedResponse{{Item: "X", Timestamp: &tDelta, Output: 1000}},
				},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		md := formatMarkdown(t, Build(in, hFollow))
		for _, want := range []string{
			"| X | 0.01 + | 0.00 | 0.01 | ? | 0.00 | 0.00 | 0.00 | 2 | 0.03 + |",
			"Rounding difference in ## By category (displayed total minus sum of displayed known values): column Known cost (est.) +0.01.",
			"Rounding difference in ## By item (displayed total minus sum of displayed known values): rows X +0.01, Total +0.01.",
			"Coverage: 1/3 included sessions costed (2 unknown: 1 open without cost-state, 1 started before --since).",
			"+ 2 session(s) are not in the cost:",
		} {
			if !strings.Contains(md, want) {
				t.Fatalf("(b) missing %q:\n%s", want, md)
			}
		}
	}

	// (c) 0.30 + and ? totaling 0.30 + -> omits cost rounding note.
	{
		in := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{
					Kind: "pi", Agent: "impl1", Cost: floatPtr(0.30),
					Responses: []sessions.AttributedResponse{{Item: "X", Timestamp: &tImpl, Output: 1000, Cost: floatPtr(0.30)}},
				},
				{
					Kind: "claude", Agent: "impl1", Cost: nil, HasCostState: false,
					ItemAttr:  sessions.DimensionAttribution{Class: sessions.AttributionValue, Value: "X"},
					Responses: []sessions.AttributedResponse{{Item: "X", Timestamp: &tImpl, Output: 1000}},
				},
				{
					Kind: "claude", Agent: "impl1", Cost: nil, HasCostState: false,
					ItemAttr:  sessions.DimensionAttribution{Class: sessions.AttributionValue, Value: "X"},
					Responses: []sessions.AttributedResponse{{Item: "X", Timestamp: &tFix, Output: 1000}},
				},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		md := formatMarkdown(t, Build(in, h))
		if strings.Contains(md, "Rounding difference") {
			t.Fatalf("(c) expected zero rounding notes:\n%s", md)
		}
	}

	// (d) (round) 0.014 + (mixed) 0.014 totaling 0.03 (+0.01), and
	// (round) 0.014 + (unclassified) 0.014 (wrong holder on X) + (mixed) 0.014 totaling 0.04 (+0.01).
	{
		tRound := mustTime(t, "2026-12-13T10:00:05.000Z")
		inRM := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{
					Kind: "pi", Agent: "orch", Cost: floatPtr(0.014),
					Responses: []sessions.AttributedResponse{{Item: "", Timestamp: &tRound, Output: 1000, Cost: floatPtr(0.014)}},
				},
				{
					Kind: "claude", Agent: "impl1", Cost: floatPtr(0.014),
					ItemAttr: sessions.DimensionAttribution{Class: sessions.AttributionMixed},
					Responses: []sessions.AttributedResponse{
						{Item: "X", Timestamp: &tImpl, Output: 1000},
						{Item: "X", Timestamp: &tFix, Output: 1000},
					},
				},
			},
		}
		inRM.Coverage = costs.ComputeCoverage(inRM.Sessions)
		mdRM := formatMarkdown(t, Build(inRM, h))
		if !strings.Contains(mdRM, "Rounding difference in ## By category (displayed total minus sum of displayed known values): column Known cost (est.) +0.01.") ||
			!strings.Contains(mdRM, "Rounding difference in ## By item (displayed total minus sum of displayed known values): row Total +0.01; column Known cost (est.) +0.01.") {
			t.Fatalf("(d) (round)+(mixed) unexpected notes:\n%s", mdRM)
		}

		inRUM := &costs.AttributedInput{
			Sessions: append([]sessions.AttributedSession{
				{
					Kind: "pi", Agent: "orch", Cost: floatPtr(0.014), // wrong holder on X -> (unclassified)
					Responses: []sessions.AttributedResponse{{Item: "X", Timestamp: &tFix, Output: 1000, Cost: floatPtr(0.014)}},
				},
			}, inRM.Sessions...),
		}
		inRUM.Coverage = costs.ComputeCoverage(inRUM.Sessions)
		mdRUM := formatMarkdown(t, Build(inRUM, h))
		if !strings.Contains(mdRUM, "| (unclassified) |") ||
			!strings.Contains(mdRUM, "| Total | 4 | 0 | 4.0K | 0.0K | 0.0K | 0.0K | 0 | 0.04 |") ||
			!strings.Contains(mdRUM, "Rounding difference in ## By category (displayed total minus sum of displayed known values): column Known cost (est.) +0.01.") ||
			!strings.Contains(mdRUM, "Rounding difference in ## By item (displayed total minus sum of displayed known values): row Total +0.01; column Known cost (est.) +0.01.") {
			t.Fatalf("(d) (round)+(unclassified)+(mixed) unexpected output:\n%s", mdRUM)
		}
	}

	// (e) Synthetic zero-row &Report{} and all-? table emit zero spurious notes.
	{
		mdZero := formatMarkdown(t, &Report{})
		if strings.Contains(mdZero, "Rounding difference") {
			t.Fatalf("(e) empty &Report{} emitted spurious note:\n%s", mdZero)
		}
		allQ := &Report{
			Categories:    []CategoryRow{{Category: CatFirstPass, UnknownSessions: 1}},
			CategoryTotal: CategoryRow{Category: Category("Total"), UnknownSessions: 1},
			Items: []ItemRow{{
				Label: "X", UnknownSessions: 1,
				Categories: map[Category]CostCell{CatFirstPass: {UnknownSessions: 1}},
			}},
			ItemTotal: ItemRow{
				Label: "Total", UnknownSessions: 1,
				Categories: map[Category]CostCell{CatFirstPass: {UnknownSessions: 1}},
			},
			Coverage: costs.Coverage{TotalSessions: 1, UnknownSessions: 1, OpenWithoutCostState: 1},
		}
		mdQ := formatMarkdown(t, allQ)
		if strings.Contains(mdQ, "Rounding difference") {
			t.Fatalf("(e) all-? synthetic table emitted spurious note:\n%s", mdQ)
		}
	}
}

func TestRework_R4_AC10_KMBoundaryTokenRounding(t *testing.T) {
	t.Parallel()

	floatPtr := func(v float64) *float64 { return &v }
	h := FoldHistory([]byte(standardReworkEvents()))
	tImpl := mustTime(t, "2026-12-13T10:02:00.000Z")
	tFix := mustTime(t, "2026-12-13T10:04:30.000Z")
	tRound := mustTime(t, "2026-12-13T10:00:05.000Z")

	cases := []struct {
		name      string
		resps     []sessions.AttributedResponse
		wantTotal string
		wantNote  string
	}{
		{
			name: "999880_k_plus_01",
			resps: []sessions.AttributedResponse{
				{Item: "X", Timestamp: &tImpl, Output: 499940, Cost: floatPtr(0.10)},
				{Item: "X", Timestamp: &tFix, Output: 499940, Cost: floatPtr(0.10)},
			},
			wantTotal: "999.9K",
			wantNote:  "Rounding difference in ## By category (displayed total minus sum of displayed known values): column Output +0.1K.",
		},
		{
			name: "999999_k_zero_omitted",
			resps: []sessions.AttributedResponse{
				{Item: "X", Timestamp: &tImpl, Output: 499940, Cost: floatPtr(0.10)},
				{Item: "X", Timestamp: &tFix, Output: 500059, Cost: floatPtr(0.10)},
			},
			wantTotal: "1000.0K",
			wantNote:  "",
		},
		{
			name: "1002000_m_plus_001",
			resps: []sessions.AttributedResponse{
				{Item: "X", Timestamp: &tImpl, Output: 334000, Cost: floatPtr(0.10)},
				{Item: "X", Timestamp: &tFix, Output: 334000, Cost: floatPtr(0.10)},
				{Item: "", Timestamp: &tRound, Output: 334000, Cost: floatPtr(0.10)},
			},
			wantTotal: "1.00M",
			wantNote:  "Rounding difference in ## By category (displayed total minus sum of displayed known values): column Output +0.01M.",
		},
	}

	for _, tc := range cases {
		in := &costs.AttributedInput{
			Sessions: []sessions.AttributedSession{
				{Kind: "pi", Agent: "impl1", Cost: floatPtr(0.10 * float64(len(tc.resps))), Responses: tc.resps},
			},
		}
		in.Coverage = costs.ComputeCoverage(in.Sessions)
		md := formatMarkdown(t, Build(in, h))
		catSec := reworkSection(t, md, "## By category")
		if !strings.Contains(catSec, fmt.Sprintf("| Total | %d | 0 | %s |", len(tc.resps), tc.wantTotal)) {
			t.Fatalf("%s missing expected Total output %q:\n%s", tc.name, tc.wantTotal, catSec)
		}
		if tc.wantNote == "" {
			if strings.Contains(catSec, "Rounding difference") {
				t.Fatalf("%s expected no rounding note:\n%s", tc.name, catSec)
			}
		} else if !strings.Contains(catSec, "\n\n"+tc.wantNote+"\n") {
			t.Fatalf("%s missing expected note:\nwant: %s\ngot:\n%s", tc.name, tc.wantNote, catSec)
		}
	}
}
