package metrics

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

const (
	testSHA1 = "66fed9d0000000000000000000000000000000a1"
	testSHA2 = "8e20abf0000000000000000000000000000000b2"
	testSHA3 = "1a2b3c40000000000000000000000000000000c3"
	testTree = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"
)

func loadZone(t *testing.T, name string) *time.Location {
	t.Helper()
	z, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func writeFile(dir, rel, content string) error {
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, []byte(content), 0o644)
}

func makeFactory(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"board", "state"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte("wf-orchestrator\torchestrator\tpi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("ROUND=\"wf-test\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func eventLine(t *testing.T, seq int64, at, actor, typ, item string, data map[string]any, text string, ref int64) string {
	t.Helper()
	e := board.Event{
		Seq:   seq,
		At:    at,
		Actor: actor,
		Type:  typ,
		Text:  text,
	}
	if item != "" {
		e.Item = &item
	}
	if ref != 0 {
		e.Ref = &ref
	}
	if data != nil {
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		e.Data = raw
	}
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeLog(t *testing.T, dir string, lines ...string) {
	t.Helper()
	content := strings.Join(lines, "\n")
	if content != "" {
		content += "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func renderDir(t *testing.T, dir string, zone *time.Location) string {
	t.Helper()
	rep, err := Read(dir)
	if err != nil {
		t.Fatalf("Read(%q): %v", dir, err)
	}
	var buf bytes.Buffer
	if err := Format(&buf, rep, Options{Zone: zone}); err != nil {
		t.Fatalf("Format: %v", err)
	}
	return buf.String()
}

func openData() map[string]any {
	return map[string]any{"format": 1, "round": "wf-test", "version": "0.5.0"}
}

func itemData(title, kind, feature, wtName string) map[string]any {
	d := map[string]any{
		"title":  title,
		"kind":   kind,
		"source": "PLAN.md",
		"worktrees": []any{
			map[string]any{
				"repo":   "walden-factory",
				"path":   "wt/walden-factory/" + wtName,
				"branch": wtName,
				"base":   "origin/main",
			},
		},
	}
	if feature != "" {
		d["feature"] = feature
	}
	return d
}

func TestMetrics_R1_AC1_IgnoresMarkdownBoards(t *testing.T) {
	dir := makeFactory(t)
	writeLog(t, dir,
		eventLine(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", "", openData(), "", 0),
		eventLine(t, 2, "2026-12-09T09:30:00.000Z", "wf-orchestrator", "item.added", "A", itemData("Metrics", "feature", "factory-metrics", "factory-metrics"), "", 0),
		eventLine(t, 3, "2026-12-09T11:30:00.000Z", "wf-orchestrator", "merge.requested", "A", map[string]any{
			"repo": "walden-factory", "branch": "factory-metrics", "commit": testSHA1, "against": testSHA2, "tree": testTree,
		}, "", 0),
	)

	want := "## Numbers of the round\n\n" +
		"- Log from 2026-12-09 09:00 to 2026-12-09 11:30: 2.5 hours.\n" +
		"- Operator: 0 decisions recorded: 0 as recommended, 0 changed. Still open: 0 blocking, 0 non-blocking questions, 0 of them decided by default.\n" +
		"\n| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| A | factory-metrics | 12-09 09:30 | 12-09 11:30 | 2.0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |\n" +
		"\nFindings in all reviews: 0 blocker, 0 major, 0 minor.\n" +
		"Delta passes that found nothing: 0. One that finds something ends as a review round.\n" +
		"\nHours include every wait: for the operator, for a free implementer, for a night. Read them next to the log before drawing conclusions.\n"

	// With Markdown boards absent.
	gotAbsent := renderDir(t, dir, time.UTC)
	if gotAbsent != want {
		t.Fatalf("without Markdown boards:\ngot:\n%s\nwant:\n%s", gotAbsent, want)
	}

	// With conflicting STATUS.md and item Markdown boards present.
	conflictingStatus := "# Round\n\n## Items\n\n| # | Item | Feature | Phase |\n| --- | --- | --- | --- |\n" +
		"| 1 | Z | fake-feature | ready |\n\n" +
		"## Waiting on the operator\n\n### Blocking\n- **1** (2026-12-09 09:00) — Fake blocking?\n\n" +
		"## Decisions\n- 2026-12-09 10:00 — question 9 (asked 2026-12-09 09:00): yes (as recommended)\n\n" +
		"## Log\n- 2026-12-01 00:00 — Z ready\n- 2026-12-31 23:59 — end\n"
	conflictingBoard := "# Z\n\nDONE Z review @ walden-factory=1234567: 5 blocker, 4 major, 3 minor\nBLOCKED Z stuck\nDONE A delta @ walden-factory=1234567: clean\n"
	if err := os.WriteFile(filepath.Join(dir, "board", "STATUS.md"), []byte(conflictingStatus), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "board", "Z-fake.md"), []byte(conflictingBoard), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "board", "A-factory-metrics.md"), []byte(conflictingBoard), 0o644); err != nil {
		t.Fatal(err)
	}

	gotConflict := renderDir(t, dir, time.UTC)
	if gotConflict != want {
		t.Fatalf("with conflicting Markdown boards:\ngot:\n%s\nwant:\n%s", gotConflict, want)
	}
}

func TestMetrics_R1_AC2_MissingAndEmptyLog(t *testing.T) {
	want := "## Numbers of the round\n\n" +
		"- Operator: 0 decisions recorded: 0 as recommended, 0 changed. Still open: 0 blocking, 0 non-blocking questions, 0 of them decided by default.\n" +
		"\n| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"\nFindings in all reviews: 0 blocker, 0 major, 0 minor.\n" +
		"Delta passes that found nothing: 0. One that finds something ends as a review round.\n" +
		"\nHours include every wait: for the operator, for a free implementer, for a night. Read them next to the log before drawing conclusions.\n"

	// Missing board/events.jsonl.
	dirMissing := makeFactory(t)
	gotMissing := renderDir(t, dirMissing, time.UTC)
	if gotMissing != want {
		t.Fatalf("missing log:\ngot:\n%s\nwant:\n%s", gotMissing, want)
	}
	if strings.Contains(gotMissing, "- Log from") || strings.Contains(gotMissing, "- Answers of the operator:") {
		t.Fatalf("unexpected span or answers line in zero-event report:\n%s", gotMissing)
	}

	// 0-byte board/events.jsonl.
	dirEmpty := makeFactory(t)
	if err := os.WriteFile(filepath.Join(dirEmpty, "board", "events.jsonl"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	gotEmpty := renderDir(t, dirEmpty, time.UTC)
	if gotEmpty != want {
		t.Fatalf("empty log:\ngot:\n%s\nwant:\n%s", gotEmpty, want)
	}
}

func TestMetrics_R1_AC3_TrailingCutLine(t *testing.T) {
	dir := makeFactory(t)
	lines := []string{
		eventLine(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", "", openData(), "", 0),
		eventLine(t, 2, "2026-12-09T10:00:00.000Z", "wf-orchestrator", "item.added", "A", itemData("Metrics", "feature", "factory-metrics", "factory-metrics"), "", 0),
	}
	writeLog(t, dir, lines...)
	cleanOut := renderDir(t, dir, time.UTC)

	// Append 30 incomplete bytes without a trailing newline.
	logPath := filepath.Join(dir, "board", "events.jsonl")
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	cutBytes := `{"seq":3,"at":"2026-12-09T10:` // 29 bytes + 1 char = 30 bytes
	cutBytes += "0"
	if len(cutBytes) != 30 {
		t.Fatalf("expected 30 cut bytes, got %d", len(cutBytes))
	}
	if err := os.WriteFile(logPath, append(raw, []byte(cutBytes)...), 0o644); err != nil {
		t.Fatal(err)
	}

	cutOut := renderDir(t, dir, time.UTC)
	if cutOut != cleanOut {
		t.Fatalf("trailing cut line altered output:\ngot:\n%s\nwant:\n%s", cutOut, cleanOut)
	}
}

func TestMetrics_R1_AC4_MissingAndDirTeamTSV(t *testing.T) {
	// Missing team.tsv.
	dirNoTeam := t.TempDir()
	absNoTeam, _ := filepath.Abs(dirNoTeam)
	_, err := Read(dirNoTeam)
	if err == nil {
		t.Fatal("expected refusal when team.tsv is missing")
	}
	if !strings.Contains(err.Error(), absNoTeam) || !strings.Contains(err.Error(), "team.tsv") {
		t.Fatalf("error %q does not name folder %q and team.tsv", err.Error(), absNoTeam)
	}

	// Directory named team.tsv.
	dirTeamDir := t.TempDir()
	absTeamDir, _ := filepath.Abs(dirTeamDir)
	if err := os.Mkdir(filepath.Join(dirTeamDir, "team.tsv"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = Read(dirTeamDir)
	if err == nil {
		t.Fatal("expected refusal when team.tsv is a directory")
	}
	if !strings.Contains(err.Error(), absTeamDir) || !strings.Contains(err.Error(), "team.tsv") {
		t.Fatalf("error %q does not name folder %q and team.tsv", err.Error(), absTeamDir)
	}
}

func TestMetrics_R1_AC5_CorruptLineAndInvalidTimestamp(t *testing.T) {
	// Malformed JSON on line 3.
	dirJSON := makeFactory(t)
	writeLog(t, dirJSON,
		eventLine(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", "", openData(), "", 0),
		eventLine(t, 2, "2026-12-09T09:01:00.000Z", "wf-orchestrator", "item.added", "A", itemData("A", "feature", "f-a", "f-a"), "", 0),
		`{"seq":3, broken json`,
	)
	_, err := Read(dirJSON)
	if err == nil {
		t.Fatal("expected refusal on malformed JSON line 3")
	}
	if !strings.Contains(err.Error(), "line 3") || !strings.Contains(err.Error(), "factory log verify") {
		t.Fatalf("error %q does not name line 3 and factory log verify", err.Error())
	}

	// Invalid state transition: step.done for unknown item on line 4.
	dirState := makeFactory(t)
	writeLog(t, dirState,
		eventLine(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", "", openData(), "", 0),
		eventLine(t, 2, "2026-12-09T09:01:00.000Z", "wf-orchestrator", "item.added", "A", itemData("A", "feature", "f-a", "f-a"), "", 0),
		eventLine(t, 3, "2026-12-09T09:02:00.000Z", "wf-orchestrator", "signal", "", map[string]any{"fact": "ok", "source": "s"}, "", 0),
		eventLine(t, 4, "2026-12-09T09:03:00.000Z", "wf-spec", "step.done", "Z", map[string]any{"step": "design"}, "", 0),
	)
	_, err = Read(dirState)
	if err == nil {
		t.Fatal("expected refusal on unknown-item step.done on line 4")
	}
	if !strings.Contains(err.Error(), "line 4") || !strings.Contains(err.Error(), "factory log verify") {
		t.Fatalf("error %q does not name line 4 and factory log verify", err.Error())
	}

	// Finding 0.2: regex-valid but calendar-invalid timestamp passes board.DecodeLine/Apply
	// and RequireClean(), so Compute must reject it naming the invalid timestamp and factory log verify.
	badTS := "2026-99-99T00:00:00.000Z"
	dirBadTS := makeFactory(t)
	writeLog(t, dirBadTS,
		eventLine(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", "", openData(), "", 0),
		eventLine(t, 2, badTS, "wf-orchestrator", "signal", "", map[string]any{"fact": "bad date", "source": "s"}, "", 0),
	)
	_, err = Read(dirBadTS)
	if err == nil {
		t.Fatal("expected Compute error on calendar-invalid timestamp")
	}
	if !strings.Contains(err.Error(), badTS) || !strings.Contains(err.Error(), "factory log verify") {
		t.Fatalf("error %q does not name %q and factory log verify", err.Error(), badTS)
	}

	// Finding 1.2: calendar-invalid middle event (between valid logStart and logEnd) must be
	// rejected in the snap.Events loop instead of leaving AddedAt as zero time.
	midBadTS := "2026-12-32T00:00:00.000Z"
	dirMidBadTS := makeFactory(t)
	writeLog(t, dirMidBadTS,
		eventLine(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", "", openData(), "", 0),
		eventLine(t, 2, midBadTS, "wf-orchestrator", "item.added", "A", itemData("A", "feature", "f-a", "f-a"), "", 0),
		eventLine(t, 3, "2027-01-01T00:00:00.000Z", "wf-orchestrator", "signal", "", map[string]any{"fact": "later", "source": "s"}, "", 0),
	)
	_, err = Read(dirMidBadTS)
	if err == nil {
		t.Fatal("expected Compute error on calendar-invalid middle event timestamp")
	}
	if !strings.Contains(err.Error(), midBadTS) || !strings.Contains(err.Error(), "factory log verify") {
		t.Fatalf("error %q does not name %q and factory log verify", err.Error(), midBadTS)
	}

	// Also check Compute directly on bad question and merge timestamps.
	itemID := "A"
	badQSnap := &round.Snapshot{
		Events: []board.Event{{Seq: 1, At: "2026-12-09T09:00:00.000Z", Type: "log.opened"}},
		State: &board.State{
			Questions: []*board.Question{{Number: 1, Asked: "2026-12-09T09:00:00.000Z", Answered: badTS}},
		},
	}
	if _, err := Compute(badQSnap); err == nil || !strings.Contains(err.Error(), badTS) || !strings.Contains(err.Error(), "factory log verify") {
		t.Fatalf("bad question timestamp error = %v, want %q and factory log verify", err, badTS)
	}

	badMSnap := &round.Snapshot{
		Events: []board.Event{{Seq: 1, At: "2026-12-09T09:00:00.000Z", Type: "log.opened"}},
		State: &board.State{
			Items: []*board.Item{{ID: itemID, Merges: []board.Merge{{At: badTS, Done: false}}}},
		},
	}
	if _, err := Compute(badMSnap); err == nil || !strings.Contains(err.Error(), badTS) || !strings.Contains(err.Error(), "factory log verify") {
		t.Fatalf("bad merge timestamp error = %v, want %q and factory log verify", err, badTS)
	}
}

func TestMetrics_R1_AC6_UnreadableLogDir(t *testing.T) {
	dir := makeFactory(t)
	if err := os.Mkdir(filepath.Join(dir, "board", "events.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Read(dir)
	if err == nil {
		t.Fatal("expected refusal when board/events.jsonl is a directory")
	}
	if !strings.Contains(err.Error(), "board/events.jsonl") {
		t.Fatalf("error %q does not name board/events.jsonl", err.Error())
	}
}

func TestMetrics_R2_AC1_LogSpanAndDST(t *testing.T) {
	rome := loadZone(t, "Europe/Rome")

	// Autumn DST fallback on 2026-10-25 in Europe/Rome:
	// 00:30Z = 02:30 CEST (+02:00), 02:30Z = 03:30 CET (+01:00); UTC elapsed is 2.0 hours.
	dirDST := makeFactory(t)
	writeLog(t, dirDST,
		eventLine(t, 1, "2026-10-25T00:30:00.000Z", "factory", "log.opened", "", openData(), "", 0),
		eventLine(t, 2, "2026-10-25T02:30:00.000Z", "wf-orchestrator", "signal", "", map[string]any{"fact": "dst", "source": "s"}, "", 0),
	)
	gotDST := renderDir(t, dirDST, rome)
	wantDST := "- Log from 2026-10-25 02:30 to 2026-10-25 03:30: 2.0 hours.\n"
	if !strings.Contains(gotDST, wantDST) {
		t.Fatalf("DST log span mismatch:\ngot:\n%s\nwant line:\n%s", gotDST, wantDST)
	}

	// Single-event log prints 0.0 hours.
	dirSingle := makeFactory(t)
	writeLog(t, dirSingle,
		eventLine(t, 1, "2026-10-25T00:30:00.000Z", "factory", "log.opened", "", openData(), "", 0),
	)
	gotSingle := renderDir(t, dirSingle, rome)
	wantSingle := "- Log from 2026-10-25 02:30 to 2026-10-25 02:30: 0.0 hours.\n"
	if !strings.Contains(gotSingle, wantSingle) {
		t.Fatalf("single-event log span mismatch:\ngot:\n%s\nwant line:\n%s", gotSingle, wantSingle)
	}
}

func TestMetrics_R2_AC2_OperatorDecisionsAndOpenQuestions(t *testing.T) {
	dir := makeFactory(t)
	writeLog(t, dir,
		eventLine(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", "", openData(), "", 0),
		// Q1: blocking, answered as recommended (changed omitted).
		eventLine(t, 2, "2026-12-09T09:10:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
			"number": 1, "audience": "operator", "blocking": true, "question": "Q1?", "options": []string{"a", "b"}, "recommended": "a",
		}, "", 0),
		eventLine(t, 3, "2026-12-09T09:40:00.000Z", "assistant", "question.answered", "", map[string]any{
			"number": 1, "answer": "a", "by": "operator",
		}, "", 0),
		// Q2: non-blocking with default, answered as changed (should NOT count in open defaults).
		eventLine(t, 4, "2026-12-09T10:00:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
			"number": 2, "audience": "operator", "blocking": false, "question": "Q2?", "default": "keep",
		}, "", 0),
		eventLine(t, 5, "2026-12-09T11:00:00.000Z", "assistant", "question.answered", "", map[string]any{
			"number": 2, "answer": "change it", "by": "operator", "changed": true,
		}, "", 0),
		// 2 standalone decisions (1 operator, 1 assistant).
		eventLine(t, 6, "2026-12-09T11:10:00.000Z", "assistant", "decision", "", map[string]any{
			"decision": "Ship 0.5.0", "by": "operator",
		}, "", 0),
		eventLine(t, 7, "2026-12-09T11:20:00.000Z", "assistant", "decision", "", map[string]any{
			"decision": "Run vet", "by": "assistant",
		}, "", 0),
		// Q3: open blocking with default (must NOT count in open non-blocking defaults).
		eventLine(t, 8, "2026-12-09T11:30:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
			"number": 3, "audience": "operator", "blocking": true, "question": "Q3?", "default": "fallback",
		}, "", 0),
		// Q4: open non-blocking with default.
		eventLine(t, 9, "2026-12-09T11:40:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
			"number": 4, "audience": "operator", "blocking": false, "question": "Q4?", "default": "auto",
		}, "", 0),
		// Q5: open non-blocking without default.
		eventLine(t, 10, "2026-12-09T11:50:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
			"number": 5, "audience": "operator", "blocking": false, "question": "Q5?",
		}, "", 0),
	)

	got := renderDir(t, dir, time.UTC)
	want := "- Operator: 4 decisions recorded: 1 as recommended, 1 changed. Still open: 1 blocking, 2 non-blocking questions, 1 of them decided by default.\n"
	if !strings.Contains(got, want) {
		t.Fatalf("operator summary mismatch:\ngot:\n%s\nwant line:\n%s", got, want)
	}

	// Finding 1.3: asymmetric as-recommended (2: omitted + explicit false) vs changed (1: true).
	t.Run("asymmetric recommended vs changed", func(t *testing.T) {
		dirAsym := makeFactory(t)
		writeLog(t, dirAsym,
			eventLine(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", "", openData(), "", 0),
			eventLine(t, 2, "2026-12-09T09:10:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
				"number": 1, "audience": "operator", "blocking": true, "question": "Q1?",
			}, "", 0),
			eventLine(t, 3, "2026-12-09T09:20:00.000Z", "assistant", "question.answered", "", map[string]any{
				"number": 1, "answer": "a", "by": "operator",
			}, "", 0),
			eventLine(t, 4, "2026-12-09T09:30:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
				"number": 2, "audience": "operator", "blocking": true, "question": "Q2?",
			}, "", 0),
			eventLine(t, 5, "2026-12-09T09:40:00.000Z", "assistant", "question.answered", "", map[string]any{
				"number": 2, "answer": "b", "by": "operator", "changed": false,
			}, "", 0),
			eventLine(t, 6, "2026-12-09T09:50:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
				"number": 3, "audience": "operator", "blocking": true, "question": "Q3?",
			}, "", 0),
			eventLine(t, 7, "2026-12-09T10:00:00.000Z", "assistant", "question.answered", "", map[string]any{
				"number": 3, "answer": "c", "by": "operator", "changed": true,
			}, "", 0),
		)
		gotAsym := renderDir(t, dirAsym, time.UTC)
		wantAsym := "- Operator: 3 decisions recorded: 2 as recommended, 1 changed. Still open: 0 blocking, 0 non-blocking questions, 0 of them decided by default.\n"
		if !strings.Contains(gotAsym, wantAsym) {
			t.Fatalf("asymmetric operator summary mismatch:\ngot:\n%s\nwant line:\n%s", gotAsym, wantAsym)
		}
	})
}

func TestMetrics_R2_AC3_AnswerWaitMedianAndLongest(t *testing.T) {
	dir := makeFactory(t)
	baseLines := []string{
		eventLine(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", "", openData(), "", 0),
		// Q1: 0.5h wait (09:00 -> 09:30)
		eventLine(t, 2, "2026-12-09T09:00:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
			"number": 1, "audience": "operator", "blocking": true, "question": "Q1?",
		}, "", 0),
		// Q2: 6.0h wait (09:00 -> 15:00)
		eventLine(t, 3, "2026-12-09T09:00:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
			"number": 2, "audience": "operator", "blocking": true, "question": "Q2?",
		}, "", 0),
		// Q3: 1.0h wait (09:00 -> 10:00)
		eventLine(t, 4, "2026-12-09T09:00:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
			"number": 3, "audience": "operator", "blocking": true, "question": "Q3?",
		}, "", 0),
		eventLine(t, 5, "2026-12-09T09:30:00.000Z", "assistant", "question.answered", "", map[string]any{
			"number": 1, "answer": "yes", "by": "operator",
		}, "", 0),
		eventLine(t, 6, "2026-12-09T10:00:00.000Z", "assistant", "question.answered", "", map[string]any{
			"number": 3, "answer": "yes", "by": "operator",
		}, "", 0),
		eventLine(t, 7, "2026-12-09T15:00:00.000Z", "assistant", "question.answered", "", map[string]any{
			"number": 2, "answer": "yes", "by": "operator",
		}, "", 0),
	}
	writeLog(t, dir, baseLines...)

	// Odd count (3 waits: 0.5h, 1.0h, 6.0h -> median 1.0h, longest 6.0h).
	gotOdd := renderDir(t, dir, time.UTC)
	wantOdd := "- Answers of the operator: 3 timed; the median came after 1.0 hours, the longest after 6.0 hours.\n"
	if !strings.Contains(gotOdd, wantOdd) {
		t.Fatalf("odd answer waits mismatch:\ngot:\n%s\nwant line:\n%s", gotOdd, wantOdd)
	}

	// Add 4th answered question with 2.0h wait (15:00 -> 17:00) -> waits: 0.5h, 1.0h, 2.0h, 6.0h -> median 1.5h, longest 6.0h.
	evenLines := append(baseLines,
		eventLine(t, 8, "2026-12-09T15:00:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
			"number": 4, "audience": "operator", "blocking": false, "question": "Q4?",
		}, "", 0),
		eventLine(t, 9, "2026-12-09T17:00:00.000Z", "assistant", "question.answered", "", map[string]any{
			"number": 4, "answer": "ok", "by": "operator",
		}, "", 0),
	)
	writeLog(t, dir, evenLines...)

	gotEven := renderDir(t, dir, time.UTC)
	wantEven := "- Answers of the operator: 4 timed; the median came after 1.5 hours, the longest after 6.0 hours.\n"
	if !strings.Contains(gotEven, wantEven) {
		t.Fatalf("even answer waits mismatch:\ngot:\n%s\nwant line:\n%s", gotEven, wantEven)
	}
}

func TestMetrics_R2_AC4_OmitAnswersWhenNoneAnswered(t *testing.T) {
	dir := makeFactory(t)
	writeLog(t, dir,
		eventLine(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", "", openData(), "", 0),
		eventLine(t, 2, "2026-12-09T09:10:00.000Z", "assistant", "decision", "", map[string]any{
			"decision": "First", "by": "operator",
		}, "", 0),
		eventLine(t, 3, "2026-12-09T09:20:00.000Z", "assistant", "decision", "", map[string]any{
			"decision": "Second", "by": "assistant",
		}, "", 0),
		eventLine(t, 4, "2026-12-09T09:30:00.000Z", "wf-orchestrator", "question.asked", "", map[string]any{
			"number": 1, "audience": "operator", "blocking": true, "question": "Still open?",
		}, "", 0),
	)

	got := renderDir(t, dir, time.UTC)
	for _, line := range strings.Split(got, "\n") {
		if strings.HasPrefix(line, "- Answers of the operator:") {
			t.Fatalf("unexpected answers line when no question is answered: %q", line)
		}
	}
}

type logBuilder struct {
	t   *testing.T
	dir string
	now time.Time
	log *eventlog.Log
}

func newLogBuilder(t *testing.T, start time.Time) *logBuilder {
	t.Helper()
	dir := makeFactory(t)
	b := &logBuilder{t: t, dir: dir, now: start}
	log, err := eventlog.Open(dir, func() time.Time { return b.now }, "0.5.0")
	if err != nil {
		t.Fatal(err)
	}
	b.log = log
	return b
}

func (b *logBuilder) setTime(at time.Time) { b.now = at }

func (b *logBuilder) append(actor, typ, item string, data map[string]any, text string, ref int64) board.Event {
	b.t.Helper()
	e := board.Event{Actor: actor, Type: typ, Text: text}
	if item != "" {
		e.Item = &item
	}
	if ref != 0 {
		e.Ref = &ref
	}
	if data != nil {
		raw, err := json.Marshal(data)
		if err != nil {
			b.t.Fatal(err)
		}
		e.Data = raw
	}
	written, err := b.log.Append(e, nil)
	if err != nil {
		b.t.Fatalf("Append(%s, %q): %v", typ, item, err)
	}
	return written
}

func (b *logBuilder) addItem(id, title, kind, feature, wtName string) {
	b.t.Helper()
	b.append("wf-orchestrator", "item.added", id, itemData(title, kind, feature, wtName), "", 0)
}

func (b *logBuilder) assign(item, step, to, on string) {
	b.t.Helper()
	d := map[string]any{"to": to, "step": step}
	if on != "" {
		d["on"] = on
	}
	if step == "round0" || step == "review" || step == "delta" || step == "integration" {
		d["commits"] = map[string]string{"walden-factory": testSHA1}
	}
	b.append("wf-orchestrator", "item.assigned", item, d, "", 0)
}

func (b *logBuilder) done(actor, item, step string) {
	b.t.Helper()
	b.append(actor, "step.done", item, map[string]any{"step": step}, "", 0)
}

func (b *logBuilder) blocked(actor, item, step, reason string) {
	b.t.Helper()
	b.append(actor, "step.blocked", item, map[string]any{"step": step, "reason": reason}, "", 0)
}

func (b *logBuilder) paused(actor, item, step string) {
	b.t.Helper()
	b.append(actor, "step.paused", item, map[string]any{"step": step}, "handover", 0)
}

func (b *logBuilder) review(item string, roundNum int, delta bool, on string, findings []map[string]any) {
	b.t.Helper()
	if findings == nil {
		findings = []map[string]any{}
	}
	d := map[string]any{
		"round":    roundNum,
		"on":       on,
		"commits":  map[string]string{"walden-factory": testSHA1},
		"findings": findings,
	}
	if delta {
		d["delta"] = true
	}
	b.append("wf-reviewer", "review.round", item, d, "", 0)
}

func mkFinding(severity, title string) map[string]any {
	return map[string]any{
		"severity": severity,
		"owner":    "wf-implementer",
		"title":    title,
		"place":    "file.go:1",
	}
}

func tableRows(report string) (header string, rows []string) {
	lines := strings.Split(report, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "| Item |") {
			header = line
			for j := i + 2; j < len(lines); j++ {
				if !strings.HasPrefix(lines[j], "| ") {
					break
				}
				rows = append(rows, lines[j])
			}
			break
		}
	}
	return header, rows
}

func TestMetrics_R3_AC1_ItemOrderFeatureLabelsAndRoundSteps(t *testing.T) {
	b := newLogBuilder(t, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	b.addItem("B", "Commands", "feature", "factory-commands", "factory-commands")
	b.setTime(time.Date(2026, 12, 9, 9, 5, 0, 0, time.UTC))
	b.addItem("A", "CLI rev", "revision", "walden-cli", "cli-rev")
	b.setTime(time.Date(2026, 12, 9, 9, 10, 0, 0, time.UTC))
	b.addItem("E", "Go build", "maintenance", "", "go-build")
	b.setTime(time.Date(2026, 12, 9, 9, 15, 0, 0, time.UTC))
	dec := b.append("assistant", "decision", "A", map[string]any{"decision": "drop A", "by": "operator"}, "", 0)
	b.append("wf-orchestrator", "item.dropped", "A", nil, "", dec.Seq)
	// Round steps: integration and test.
	b.setTime(time.Date(2026, 12, 9, 9, 20, 0, 0, time.UTC))
	b.assign("", "integration", "wf-reviewer", "code")
	b.review("", 1, false, "code", nil)
	b.assign("", "test", "wf-tester", "")
	b.done("wf-tester", "", "test")

	got := renderDir(t, b.dir, time.UTC)
	header, rows := tableRows(got)
	wantHeader := "| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |"
	if header != wantHeader {
		t.Fatalf("header = %q, want %q", header, wantHeader)
	}
	wantRows := []string{
		"| B | factory-commands | 12-09 09:00 | — | — | 0 | 0 | 0 | 0 | 0 | 0 | 0 |",
		"| A | cli-rev (Walden: walden-cli) | 12-09 09:05 | — | — | 0 | 0 | 0 | 0 | 0 | 0 | 0 |",
		"| E | go-build | 12-09 09:10 | — | — | 0 | 0 | 0 | 0 | 0 | 0 | 0 |",
	}
	if len(rows) != len(wantRows) {
		t.Fatalf("got %d rows, want %d:\n%s", len(rows), len(wantRows), strings.Join(rows, "\n"))
	}
	for i := range wantRows {
		if rows[i] != wantRows[i] {
			t.Errorf("row %d:\ngot:  %s\nwant: %s", i, rows[i], wantRows[i])
		}
	}
}

func TestMetrics_R3_AC2_ItemLeadTimeAndSpringDST(t *testing.T) {
	// Part 1: first of two merge.requested timestamps and absent merge.requested.
	b := newLogBuilder(t, time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	b.addItem("A", "Item A", "feature", "feat-a", "feat-a")
	b.addItem("B", "Item B", "feature", "feat-b", "feat-b")
	b.setTime(time.Date(2026, 12, 9, 14, 30, 0, 0, time.UTC))
	b.append("wf-orchestrator", "merge.requested", "A", map[string]any{
		"repo": "walden-factory", "branch": "feat-a", "commit": testSHA1, "against": testSHA2, "tree": testTree,
	}, "", 0)
	b.setTime(time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC))
	b.assign("A", "fixes", "wf-implementer", "")
	b.done("wf-implementer", "A", "fixes")
	b.setTime(time.Date(2026, 12, 9, 16, 45, 0, 0, time.UTC))
	b.append("wf-orchestrator", "merge.requested", "A", map[string]any{
		"repo": "walden-factory", "branch": "feat-a", "commit": testSHA3, "against": testSHA2, "tree": testTree,
	}, "", 0)

	gotUTC := renderDir(t, b.dir, time.UTC)
	_, rows := tableRows(gotUTC)
	wantA := "| A | feat-a | 12-09 10:00 | 12-09 14:30 | 4.5 | 1 | 0 | 0 | 0 | 0 | 0 | 0 |"
	wantB := "| B | feat-b | 12-09 10:00 | — | — | 0 | 0 | 0 | 0 | 0 | 0 | 0 |"
	if len(rows) != 2 || rows[0] != wantA || rows[1] != wantB {
		t.Fatalf("UTC rows mismatch:\ngot:\n%s\nwant:\n%s\n%s", strings.Join(rows, "\n"), wantA, wantB)
	}

	// Part 2: spring-forward DST jump in Europe/Rome on 2026-03-29
	// 00:30Z = 01:30 CET (+01:00), 02:30Z = 04:30 CEST (+02:00); true UTC elapsed is 2.0h.
	rome := loadZone(t, "Europe/Rome")
	bDST := newLogBuilder(t, time.Date(2026, 3, 29, 0, 30, 0, 0, time.UTC))
	bDST.addItem("C", "Spring DST", "feature", "dst", "dst")
	bDST.setTime(time.Date(2026, 3, 29, 2, 30, 0, 0, time.UTC))
	bDST.append("wf-orchestrator", "merge.requested", "C", map[string]any{
		"repo": "walden-factory", "branch": "dst", "commit": testSHA1, "against": testSHA2, "tree": testTree,
	}, "", 0)

	gotDST := renderDir(t, bDST.dir, rome)
	_, dstRows := tableRows(gotDST)
	wantC := "| C | dst | 03-29 01:30 | 03-29 04:30 | 2.0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |"
	if len(dstRows) != 1 || dstRows[0] != wantC {
		t.Fatalf("spring DST row mismatch:\ngot:  %v\nwant: %s", dstRows, wantC)
	}
}

func TestMetrics_R3_AC3_ExactIDDoneBlockedAndNoPaused(t *testing.T) {
	b := newLogBuilder(t, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	b.addItem("A1", "Item A1", "feature", "a1", "a1")
	b.addItem("A10", "Item A10", "feature", "a10", "a10")
	b.addItem("BA1", "Item BA1", "feature", "ba1", "ba1")

	// A1: 5 step.done, 5 review.round, 1 step.blocked, 2 step.paused -> DONE=10, BLOCKED=1.
	for i := 0; i < 5; i++ {
		b.assign("A1", "design", "wf-spec", "")
		if i == 0 {
			b.blocked("wf-spec", "A1", "design", "waiting")
		}
		if i == 1 || i == 2 {
			b.paused("wf-spec", "A1", "design")
		}
		b.done("wf-spec", "A1", "design")
		b.assign("A1", "round0", "wf-reviewer", "design")
		b.review("A1", 0, false, "design", nil)
	}

	// A10: 1 step.done, 0 step.blocked.
	b.assign("A10", "implementation", "wf-implementer", "")
	b.done("wf-implementer", "A10", "implementation")

	// BA1: 0 step.done, 2 step.blocked.
	b.assign("BA1", "implementation", "wf-implementer", "")
	b.blocked("wf-implementer", "BA1", "implementation", "first")
	b.assign("BA1", "implementation", "wf-implementer", "")
	b.blocked("wf-implementer", "BA1", "implementation", "second")

	got := renderDir(t, b.dir, time.UTC)
	_, rows := tableRows(got)
	want := []string{
		"| A1 | a1 | 12-09 09:00 | — | — | 10 | 1 | 5 | 0 | 0 | 0 | 0 |",
		"| A10 | a10 | 12-09 09:00 | — | — | 1 | 0 | 0 | 0 | 0 | 0 | 0 |",
		"| BA1 | ba1 | 12-09 09:00 | — | — | 0 | 2 | 0 | 0 | 0 | 0 | 0 |",
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d", len(rows), len(want))
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d:\ngot:  %s\nwant: %s", i, rows[i], want[i])
		}
	}
}

func TestMetrics_R3_AC4_ReviewRoundsAndCleanDeltaPasses(t *testing.T) {
	b := newLogBuilder(t, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	b.addItem("A", "Item A", "feature", "feat-a", "feat-a")

	// 1. round 0 finding 1 major -> review round
	b.assign("A", "round0", "wf-reviewer", "design")
	b.review("A", 0, false, "design", []map[string]any{mkFinding("major", "m1")})
	// 2. clean round 0 with delta=true -> still review round (round == 0)
	b.assign("A", "round0", "wf-reviewer", "design")
	b.review("A", 0, true, "design", nil)
	// 3. round 1 finding 1 minor -> review round
	b.assign("A", "review", "wf-reviewer", "code")
	b.review("A", 1, false, "code", []map[string]any{mkFinding("minor", "n1")})
	// 4. round 2 with delta=true finding 1 minor -> review round
	b.assign("A", "delta", "wf-reviewer", "code")
	b.review("A", 2, true, "code", []map[string]any{mkFinding("minor", "n2")})
	// 5. round 3 with delta=true finding 1 nit -> review round (nit makes it non-clean)
	b.assign("A", "delta", "wf-reviewer", "code")
	b.review("A", 3, true, "code", []map[string]any{mkFinding("nit", "nit1")})
	// 6. round 4 with delta=true and 0 findings -> clean delta pass
	b.assign("A", "delta", "wf-reviewer", "code")
	b.review("A", 4, true, "code", nil)

	got := renderDir(t, b.dir, time.UTC)
	_, rows := tableRows(got)
	want := "| A | feat-a | 12-09 09:00 | — | — | 6 | 0 | 5 | 1 | 0 | 1 | 2 |"
	if len(rows) != 1 || rows[0] != want {
		t.Fatalf("review/delta row mismatch:\ngot:  %v\nwant: %s", rows, want)
	}

	// Finding 1.1: clean non-delta code review and delta rounds with blocker/major findings
	// must all count as review rounds (never clean delta passes).
	t.Run("non-delta clean and delta with blocker or major", func(t *testing.T) {
		b2 := newLogBuilder(t, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
		b2.addItem("B", "Item B", "feature", "feat-b", "feat-b")
		// 1. Clean non-delta code review (round 1, delta=false, 0 findings) -> review round, not delta.
		b2.assign("B", "review", "wf-reviewer", "code")
		b2.review("B", 1, false, "code", nil)
		// 2. Delta round with 1 blocker -> review round, not delta.
		b2.assign("B", "delta", "wf-reviewer", "code")
		b2.review("B", 2, true, "code", []map[string]any{mkFinding("blocker", "b1")})
		// 3. Delta round with 1 major -> review round, not delta.
		b2.assign("B", "delta", "wf-reviewer", "code")
		b2.review("B", 3, true, "code", []map[string]any{mkFinding("major", "m1")})

		got2 := renderDir(t, b2.dir, time.UTC)
		_, rows2 := tableRows(got2)
		want2 := "| B | feat-b | 12-09 09:00 | — | — | 3 | 0 | 3 | 0 | 1 | 1 | 0 |"
		if len(rows2) != 1 || rows2[0] != want2 {
			t.Fatalf("non-delta/blocker/major delta row mismatch:\ngot:  %v\nwant: %s", rows2, want2)
		}
	})
}

func TestMetrics_R3_AC5_FindingSeveritySumsUnaffectedByCloseOrLeave(t *testing.T) {
	b := newLogBuilder(t, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	b.addItem("A", "Item A", "feature", "feat-a", "feat-a")

	b.assign("A", "review", "wf-reviewer", "code")
	b.review("A", 1, false, "code", []map[string]any{
		mkFinding("blocker", "b1"),
		mkFinding("major", "m1"),
		mkFinding("minor", "n1"),
		mkFinding("minor", "n2"),
		mkFinding("nit", "nit1"),
	})
	b.assign("A", "review", "wf-reviewer", "code")
	b.review("A", 2, false, "code", []map[string]any{
		mkFinding("major", "m2"),
		mkFinding("minor", "n3"),
		mkFinding("nit", "nit2"),
	})
	// Close 1 major (1.2) and leave 1 minor (1.3).
	b.append("wf-implementer", "finding.closed", "A", map[string]any{
		"finding": "1.2", "commits": map[string]string{"walden-factory": testSHA2},
	}, "", 0)
	b.append("wf-orchestrator", "finding.left", "A", map[string]any{
		"finding": "1.3", "reason": "accepted",
	}, "", 0)

	got := renderDir(t, b.dir, time.UTC)
	_, rows := tableRows(got)
	want := "| A | feat-a | 12-09 09:00 | — | — | 2 | 0 | 2 | 0 | 1 | 2 | 3 |"
	if len(rows) != 1 || rows[0] != want {
		t.Fatalf("severity row mismatch:\ngot:  %v\nwant: %s", rows, want)
	}
}

func TestMetrics_R3_AC6_SummaryTotalsAndFooter(t *testing.T) {
	b := newLogBuilder(t, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	b.addItem("A", "Item A", "feature", "feat-a", "feat-a")
	b.addItem("B", "Item B", "feature", "feat-b", "feat-b")

	// A: 0/1/2 findings + 1 clean delta.
	b.assign("A", "review", "wf-reviewer", "code")
	b.review("A", 1, false, "code", []map[string]any{
		mkFinding("major", "am1"),
		mkFinding("minor", "an1"),
		mkFinding("minor", "an2"),
	})
	b.assign("A", "delta", "wf-reviewer", "code")
	b.review("A", 2, true, "code", nil)

	// B: 1/1/1 findings + 0 clean deltas.
	b.assign("B", "review", "wf-reviewer", "code")
	b.review("B", 1, false, "code", []map[string]any{
		mkFinding("blocker", "bb1"),
		mkFinding("major", "bm1"),
		mkFinding("minor", "bn1"),
	})

	// integration round-step review: 0/0/1 findings (excluded from summary totals).
	b.assign("", "integration", "wf-reviewer", "code")
	b.review("", 1, false, "code", []map[string]any{mkFinding("minor", "int1")})

	got := renderDir(t, b.dir, time.UTC)
	wantTail := "\nFindings in all reviews: 1 blocker, 2 major, 3 minor.\n" +
		"Delta passes that found nothing: 1. One that finds something ends as a review round.\n" +
		"\nHours include every wait: for the operator, for a free implementer, for a night. Read them next to the log before drawing conclusions.\n"
	if !strings.HasSuffix(got, wantTail) {
		t.Fatalf("summary/footer mismatch:\ngot:\n%s\nwant suffix:\n%s", got, wantTail)
	}
}

func TestMetrics_R3_AC7_IgnoresCarriedPoisonProse(t *testing.T) {
	rome := loadZone(t, "Europe/Rome")
	dirPoison, _ := buildBoardViewsFixture(t, false)
	dirPlain, _ := buildBoardViewsFixture(t, true)

	gotPoison := renderDir(t, dirPoison, rome)
	gotPlain := renderDir(t, dirPlain, rome)
	if gotPoison != gotPlain {
		t.Fatalf("poison prose changed metrics output:\n--- poison ---\n%s\n--- plain ---\n%s", gotPoison, gotPlain)
	}
}

const boardViewsGoldenRome = "## Numbers of the round\n\n" +
	"- Log from 2026-12-07 10:00 to 2026-12-07 11:01: 1.0 hours.\n" +
	"- Operator: 5 decisions recorded: 1 as recommended, 1 changed. Still open: 1 blocking, 1 non-blocking questions, 1 of them decided by default.\n" +
	"- Answers of the operator: 2 timed; the median came after 0.0 hours, the longest after 0.0 hours.\n" +
	"\n| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |\n" +
	"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n" +
	"| A | event-log | 12-07 10:00 | 12-07 10:47 | 0.8 | 10 | 1 | 4 | 1 | 0 | 1 | 2 |\n" +
	"| B | factory-commands | 12-07 10:01 | — | — | 1 | 1 | 1 | 0 | 0 | 1 | 1 |\n" +
	"| C | board-page | 12-07 10:02 | — | — | 0 | 0 | 0 | 0 | 0 | 0 | 0 |\n" +
	"| R | release-ready | 12-07 10:03 | — | — | 0 | 0 | 0 | 0 | 0 | 0 | 0 |\n" +
	"| E | go-build | 12-07 10:04 | — | — | 1 | 0 | 0 | 0 | 0 | 0 | 0 |\n" +
	"\nFindings in all reviews: 0 blocker, 2 major, 3 minor.\n" +
	"Delta passes that found nothing: 1. One that finds something ends as a review round.\n" +
	"\nHours include every wait: for the operator, for a free implementer, for a night. Read them next to the log before drawing conclusions.\n"

func TestMetrics_R4_AC1_BoardViewsFixtureGoldenAndDifferential(t *testing.T) {
	rome := loadZone(t, "Europe/Rome")
	dir, events := buildBoardViewsFixture(t, false)

	// Confirm the local 63-event fixture log renders the exact board-views kept files.
	rendered, err := view.Render(events, rome)
	if err != nil {
		t.Fatalf("view.Render: %v", err)
	}
	keptDir := filepath.Join("..", "..", "internal", "view", "testdata", "round", "kept")
	for _, f := range rendered.Files {
		keptBytes, err := os.ReadFile(filepath.Join(keptDir, filepath.FromSlash(f.Path)))
		if err != nil {
			t.Fatalf("read kept %s: %v", f.Path, err)
		}
		if !bytes.Equal(f.Bytes, keptBytes) {
			t.Fatalf("fixture view %s drifted from internal/view/testdata/round/kept", f.Path)
		}
	}

	got := renderDir(t, dir, rome)
	if got != boardViewsGoldenRome {
		t.Fatalf("board-views golden mismatch:\ngot:\n%s\nwant:\n%s", got, boardViewsGoldenRome)
	}

	// Conditional live differential check while scripts/metrics.py is still present on disk.
	legacyScript := filepath.Join("..", "..", "scripts", "metrics.py")
	scriptBytes, err := os.ReadFile(legacyScript)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		t.Fatalf("stat legacy script: %v", err)
	}
	scratch := t.TempDir()
	for _, f := range rendered.Files {
		if err := writeFile(scratch, f.Path, string(f.Bytes)); err != nil {
			t.Fatal(err)
		}
	}
	scriptPath := filepath.Join(scratch, "bin", "metrics.py")
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scriptPath, scriptBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", "-B", scriptPath)
	cmd.Dir = scratch
	var pyOut, pyErr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &pyOut, &pyErr
	if err := cmd.Run(); err != nil {
		t.Fatalf("legacy script failed: %v\nstderr: %s", err, pyErr.String())
	}
	if pyErr.Len() != 0 {
		t.Fatalf("legacy script wrote stderr: %q", pyErr.String())
	}
	if got != pyOut.String() {
		t.Fatalf("differential mismatch vs legacy script:\ngot:\n%s\nlegacy:\n%s", got, pyOut.String())
	}
}

func TestMetrics_R4_AC2_ZoneShiftsDisplayNotHours(t *testing.T) {
	rome := loadZone(t, "Europe/Rome")
	b := newLogBuilder(t, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	b.addItem("A", "Zone item", "feature", "zone-feat", "zone-feat")
	b.setTime(time.Date(2026, 12, 9, 9, 30, 0, 0, time.UTC))
	b.append("wf-orchestrator", "question.asked", "A", map[string]any{
		"audience": "operator", "blocking": true, "question": "Proceed?",
	}, "", 0)
	b.setTime(time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC))
	b.append("assistant", "question.answered", "", map[string]any{
		"number": 1, "answer": "yes", "by": "operator",
	}, "", 0)
	b.setTime(time.Date(2026, 12, 9, 11, 30, 0, 0, time.UTC))
	b.append("wf-orchestrator", "merge.requested", "A", map[string]any{
		"repo": "walden-factory", "branch": "zone-feat", "commit": testSHA1, "against": testSHA2, "tree": testTree,
	}, "", 0)

	gotUTC := renderDir(t, b.dir, time.UTC)
	gotRome := renderDir(t, b.dir, rome)

	wantUTC := "## Numbers of the round\n\n" +
		"- Log from 2026-12-09 09:00 to 2026-12-09 11:30: 2.5 hours.\n" +
		"- Operator: 1 decisions recorded: 1 as recommended, 0 changed. Still open: 0 blocking, 0 non-blocking questions, 0 of them decided by default.\n" +
		"- Answers of the operator: 1 timed; the median came after 1.5 hours, the longest after 1.5 hours.\n" +
		"\n| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| A | zone-feat | 12-09 09:00 | 12-09 11:30 | 2.5 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |\n" +
		"\nFindings in all reviews: 0 blocker, 0 major, 0 minor.\n" +
		"Delta passes that found nothing: 0. One that finds something ends as a review round.\n" +
		"\nHours include every wait: for the operator, for a free implementer, for a night. Read them next to the log before drawing conclusions.\n"

	wantRome := "## Numbers of the round\n\n" +
		"- Log from 2026-12-09 10:00 to 2026-12-09 12:30: 2.5 hours.\n" +
		"- Operator: 1 decisions recorded: 1 as recommended, 0 changed. Still open: 0 blocking, 0 non-blocking questions, 0 of them decided by default.\n" +
		"- Answers of the operator: 1 timed; the median came after 1.5 hours, the longest after 1.5 hours.\n" +
		"\n| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| A | zone-feat | 12-09 10:00 | 12-09 12:30 | 2.5 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |\n" +
		"\nFindings in all reviews: 0 blocker, 0 major, 0 minor.\n" +
		"Delta passes that found nothing: 0. One that finds something ends as a review round.\n" +
		"\nHours include every wait: for the operator, for a free implementer, for a night. Read them next to the log before drawing conclusions.\n"

	if gotUTC != wantUTC {
		t.Fatalf("UTC report mismatch:\ngot:\n%s\nwant:\n%s", gotUTC, wantUTC)
	}
	if gotRome != wantRome {
		t.Fatalf("Europe/Rome report mismatch:\ngot:\n%s\nwant:\n%s", gotRome, wantRome)
	}
	if gotNil, gotMachine := renderDir(t, b.dir, nil), renderDir(t, b.dir, view.MachineZone()); gotNil != gotMachine {
		t.Fatalf("nil Options.Zone did not default to view.MachineZone():\nnil:\n%s\nmachine:\n%s", gotNil, gotMachine)
	}
}
