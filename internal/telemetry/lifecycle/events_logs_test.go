package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

func (e *lcTestEnv) addReviewRound(at, item string, round int, on string, findings []map[string]any, closes []string) int64 {
	counts := map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0}
	for _, f := range findings {
		if sev, ok := f["severity"].(string); ok {
			counts[sev]++
		}
	}
	data := map[string]any{
		"round":    round,
		"on":       on,
		"commits":  map[string]string{"repo": "abcdef1"},
		"findings": findings,
		"counts":   counts,
	}
	if len(closes) > 0 {
		data["closes"] = closes
	}
	return e.appendEvent(at, "t-rev", "review.round", strPtr(item), nil, data, "")
}

func logBodyStr(lg map[string]any) string {
	b, _ := lg["body"].(map[string]any)
	if b == nil {
		return ""
	}
	s, _ := b["stringValue"].(string)
	return s
}

func TestLifecycle_R5_AC1_OperatorQuestionOnce(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent("2026-12-04T09:01:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "q1",
	}, "")
	e.appendEvent("2026-12-04T09:02:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 2, "audience": "operator", "blocking": false, "question": "q2", "default": "A",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	qLogs := logsByEvent(e.collector.Logs(), "operator.question")
	if len(qLogs) != 2 {
		t.Fatalf("cycle 1 got %d operator.question logs, want 2", len(qLogs))
	}
	if logBodyStr(qLogs[0]) != "question 1" || logBodyStr(qLogs[1]) != "question 2" {
		t.Fatalf("question bodies = (%q, %q)", logBodyStr(qLogs[0]), logBodyStr(qLogs[1]))
	}
	e.collector.Reset()
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := len(logsByEvent(e.collector.Logs(), "operator.question")); got != 0 {
		t.Fatalf("cycle 2 got %d operator.question logs, want 0", got)
	}
}

func TestLifecycle_R5_AC2_QuestionNumberAndBlocking(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent("2026-12-04T09:01:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "q1",
	}, "")
	e.appendEvent("2026-12-04T09:02:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 2, "audience": "operator", "blocking": false, "question": "q2",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	logs := logsByEvent(e.collector.Logs(), "operator.question")
	if n, _ := attrStr(logs[0], "operator.question.number"); n != "1" {
		t.Fatalf("log[0] number = %q, want 1", n)
	}
	if b, ok := attrBool(logs[0], "operator.question.blocking"); !ok || !b {
		t.Fatalf("log[0] blocking = (%v,%v), want true", b, ok)
	}
	if n, _ := attrStr(logs[1], "operator.question.number"); n != "2" {
		t.Fatalf("log[1] number = %q, want 2", n)
	}
	if b, ok := attrBool(logs[1], "operator.question.blocking"); !ok || b {
		t.Fatalf("log[1] blocking = (%v,%v), want false", b, ok)
	}
}

func TestLifecycle_R5_AC3_QuestionByDefault(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent("2026-12-04T09:01:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": false, "question": "q1", "default": "A",
	}, "")
	e.appendEvent("2026-12-04T09:02:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 2, "audience": "operator", "blocking": true, "question": "q2",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	logs := logsByEvent(e.collector.Logs(), "operator.question")
	if b, ok := attrBool(logs[0], "operator.question.by_default"); !ok || !b {
		t.Fatalf("log[0] by_default = (%v,%v), want true", b, ok)
	}
	if b, ok := attrBool(logs[1], "operator.question.by_default"); !ok || b {
		t.Fatalf("log[1] by_default = (%v,%v), want false", b, ok)
	}
}

func TestLifecycle_R5_AC4_QuestionExactTimestamp(t *testing.T) {
	e := newLCTestEnv(t)
	ts := "2026-12-04T09:30:12.345Z"
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent(ts, "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "q1",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	lg := logsByEvent(e.collector.Logs(), "operator.question")[0]
	want := strconv.FormatUint(mustNano(t, ts), 10)
	if lg["timeUnixNano"] != want {
		t.Fatalf("timeUnixNano = %v, want %s", lg["timeUnixNano"], want)
	}
}

func TestLifecycle_R5_AC5_QuestionTraceID(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.appendEvent("2026-12-04T09:01:00.000Z", "wf-orch", "question.asked", strPtr("A"), nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "item q",
	}, "")
	e.appendEvent("2026-12-04T09:02:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 2, "audience": "operator", "blocking": true, "question": "round q",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	logs := logsByEvent(e.collector.Logs(), "operator.question")
	if logs[0]["traceId"] != e.traceID("A") || logs[1]["traceId"] != e.traceID("") {
		t.Fatalf("traceIds = (%v, %v), want (%s, %s)", logs[0]["traceId"], logs[1]["traceId"], e.traceID("A"), e.traceID(""))
	}
}

func TestLifecycle_R5_AC6_QuestionTextContentOnlyInFull(t *testing.T) {
	run := func(capture string) (string, string) {
		e := newLCTestEnv(t)
		e.env["FACTORY_OTEL_CAPTURE"] = capture
		e.openLog("2026-12-04T09:00:00.000Z")
		e.appendEvent("2026-12-04T09:01:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
			"number": 1, "audience": "operator", "blocking": true, "question": "Q_MARKER_SECRET",
		}, "")
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		txt, _ := attrStr(logsByEvent(e.collector.Logs(), "operator.question")[0], "operator.question.text")
		return txt, allDecodedBodies(e.collector)
	}
	txtFull, _ := run("full")
	if txtFull != "Q_MARKER_SECRET" {
		t.Fatalf("full operator.question.text = %q", txtFull)
	}
	txtMeta, bodyMeta := run("metadata")
	if txtMeta != "" || strings.Contains(bodyMeta, "Q_MARKER_SECRET") {
		t.Fatalf("metadata leaked question text")
	}
}

func TestLifecycle_R5_AC7_OperatorDecisionAnsweredAndBare(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent("2026-12-04T09:01:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "q1",
	}, "")
	e.appendEvent("2026-12-04T09:02:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{
		"number": 1, "answer": "yes", "by": "operator",
	}, "")
	e.appendEvent("2026-12-04T09:03:00.000Z", "assistant", "decision", nil, nil, map[string]any{
		"decision": "proceed", "by": "operator",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	logs := logsByEvent(e.collector.Logs(), "operator.decision")
	if len(logs) != 2 {
		t.Fatalf("got %d operator.decision logs, want 2", len(logs))
	}
	if n, _ := attrStr(logs[0], "operator.question.number"); n != "1" {
		t.Fatalf("answered number = %q, want 1", n)
	}
	if logBodyStr(logs[0]) != "decision of question 1" || logBodyStr(logs[1]) != "decision" {
		t.Fatalf("decision bodies = (%q, %q)", logBodyStr(logs[0]), logBodyStr(logs[1]))
	}
	if hasAttr(logs[1], "operator.question.number") {
		t.Fatalf("bare decision must not carry operator.question.number")
	}
	e.collector.Reset()
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(e.collector.Logs()) != 0 {
		t.Fatalf("second cycle must emit 0 logs")
	}
}

func TestLifecycle_R5_AC8_WaitSeconds(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent("2026-12-04T09:30:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "q1",
	}, "")
	e.appendEvent("2026-12-04T10:15:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{
		"number": 1, "answer": "yes", "by": "operator",
	}, "")
	e.appendEvent("2026-12-04T10:16:00.000Z", "assistant", "decision", nil, nil, map[string]any{
		"decision": "bare", "by": "operator",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	logs := logsByEvent(e.collector.Logs(), "operator.decision")
	if v, ok := attrInt(logs[0], "wait_seconds"); !ok || v != "2700" {
		t.Fatalf("wait_seconds = (%q,%v), want 2700", v, ok)
	}
	if hasAttr(logs[1], "wait_seconds") {
		t.Fatalf("bare decision must not carry wait_seconds")
	}
}

func TestLifecycle_R5_AC9_DecisionOutcome(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent("2026-12-04T09:01:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "q1",
	}, "")
	e.appendEvent("2026-12-04T09:02:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 2, "audience": "operator", "blocking": true, "question": "q2",
	}, "")
	e.appendEvent("2026-12-04T09:02:30.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 3, "audience": "operator", "blocking": true, "question": "q3",
	}, "")
	e.appendEvent("2026-12-04T09:03:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{
		"number": 1, "answer": "rec", "by": "operator", "changed": false,
	}, "")
	e.appendEvent("2026-12-04T09:04:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{
		"number": 2, "answer": "other", "by": "operator", "changed": true,
	}, "")
	// Finding 1.2: answer with changed omitted must carry "as recommended".
	e.appendEvent("2026-12-04T09:04:30.000Z", "assistant", "question.answered", nil, nil, map[string]any{
		"number": 3, "answer": "omitted", "by": "operator",
	}, "")
	e.appendEvent("2026-12-04T09:05:00.000Z", "assistant", "decision", nil, nil, map[string]any{
		"decision": "bare", "by": "operator",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	logs := logsByEvent(e.collector.Logs(), "operator.decision")
	if v, _ := attrStr(logs[0], "operator.decision.outcome"); v != "as recommended" {
		t.Fatalf("log[0] (changed:false) outcome = %q", v)
	}
	if v, _ := attrStr(logs[1], "operator.decision.outcome"); v != "changed" {
		t.Fatalf("log[1] (changed:true) outcome = %q", v)
	}
	if v, _ := attrStr(logs[2], "operator.decision.outcome"); v != "as recommended" {
		t.Fatalf("log[2] (changed omitted) outcome = %q, want as recommended", v)
	}
	if hasAttr(logs[3], "operator.decision.outcome") {
		t.Fatalf("bare decision must not carry operator.decision.outcome")
	}
}

func TestLifecycle_R5_AC10_DecisionExactTimestamp(t *testing.T) {
	e := newLCTestEnv(t)
	ts := "2026-12-04T10:15:05.500Z"
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent("2026-12-04T09:01:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "q1",
	}, "")
	e.appendEvent(ts, "assistant", "question.answered", nil, nil, map[string]any{
		"number": 1, "answer": "yes", "by": "operator",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	lg := logsByEvent(e.collector.Logs(), "operator.decision")[0]
	want := strconv.FormatUint(mustNano(t, ts), 10)
	if lg["timeUnixNano"] != want {
		t.Fatalf("timeUnixNano = %v, want %s", lg["timeUnixNano"], want)
	}
}

func TestLifecycle_R5_AC11_DecisionTraceInheritanceAndBareRound(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.appendEvent("2026-12-04T09:01:00.000Z", "wf-orch", "question.asked", strPtr("A"), nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "item q",
	}, "")
	e.appendEvent("2026-12-04T09:02:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
		"number": 2, "audience": "operator", "blocking": true, "question": "round q",
	}, "")
	e.appendEvent("2026-12-04T09:03:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{
		"number": 1, "answer": "a1", "by": "operator",
	}, "")
	e.appendEvent("2026-12-04T09:04:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{
		"number": 2, "answer": "a2", "by": "operator",
	}, "")
	// Bare decision even with item:"A" still goes to round trace per R5.AC11 parity.
	e.appendEvent("2026-12-04T09:05:00.000Z", "assistant", "decision", strPtr("A"), nil, map[string]any{
		"decision": "bare on A", "by": "operator",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	logs := logsByEvent(e.collector.Logs(), "operator.decision")
	if logs[0]["traceId"] != e.traceID("A") || logs[1]["traceId"] != e.traceID("") || logs[2]["traceId"] != e.traceID("") {
		t.Fatalf("decision traceIds = (%v, %v, %v)", logs[0]["traceId"], logs[1]["traceId"], logs[2]["traceId"])
	}
}

func TestLifecycle_R5_AC12_DecisionTextContentOnlyInFull(t *testing.T) {
	// Finding 1.2: test BOTH question.answered (answer) and bare decision (decision) in full & metadata.
	run := func(capture string) (string, string, string) {
		e := newLCTestEnv(t)
		e.env["FACTORY_OTEL_CAPTURE"] = capture
		e.openLog("2026-12-04T09:00:00.000Z")
		e.appendEvent("2026-12-04T09:00:30.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{
			"number": 1, "audience": "operator", "blocking": true, "question": "q1",
		}, "")
		e.appendEvent("2026-12-04T09:01:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{
			"number": 1, "answer": "ANS_MARKER_SECRET", "by": "operator",
		}, "")
		e.appendEvent("2026-12-04T09:02:00.000Z", "assistant", "decision", nil, nil, map[string]any{
			"decision": "DEC_MARKER_SECRET", "by": "operator",
		}, "")
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		dLogs := logsByEvent(e.collector.Logs(), "operator.decision")
		ansTxt, _ := attrStr(dLogs[0], "operator.decision.text")
		decTxt, _ := attrStr(dLogs[1], "operator.decision.text")
		return ansTxt, decTxt, allDecodedBodies(e.collector)
	}
	ansFull, decFull, _ := run("full")
	if ansFull != "ANS_MARKER_SECRET" || decFull != "DEC_MARKER_SECRET" {
		t.Fatalf("full operator.decision.text = (%q, %q)", ansFull, decFull)
	}
	ansMeta, decMeta, bodyMeta := run("metadata")
	if ansMeta != "" || decMeta != "" || strings.Contains(bodyMeta, "ANS_MARKER_SECRET") || strings.Contains(bodyMeta, "DEC_MARKER_SECRET") {
		t.Fatalf("metadata leaked answer or decision text")
	}
}

func TestLifecycle_R6_AC1_FindingOpenedOnceInItemTrace(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
	e.addReviewRound("2026-12-04T09:02:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "major", "owner": "t-spec", "place": "d:1", "title": "f1"},
		{"id": "0.2", "severity": "minor", "owner": "t-spec", "place": "d:2", "title": "f2"},
	}, nil)
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	opened := logsByEvent(e.collector.Logs(), "review.finding.opened")
	if len(opened) != 2 || opened[0]["traceId"] != e.traceID("A") || opened[1]["traceId"] != e.traceID("A") {
		t.Fatalf("opened logs = %+v", opened)
	}
	e.collector.Reset()
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(logsByEvent(e.collector.Logs(), "review.finding.opened")) != 0 {
		t.Fatalf("cycle 2 must emit 0 finding logs")
	}
}

func TestLifecycle_R6_AC2_FindingAttributesOpenClosedLeft(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "review")
	e.addReviewRound("2026-12-04T09:02:00.000Z", "A", 1, "code", []map[string]any{
		{"id": "1.1", "severity": "minor", "owner": "t-impl", "place": "a.go:1", "title": "t1"},
		{"id": "1.2", "severity": "major", "owner": "t-impl", "place": "a.go:2", "title": "t2"},
	}, nil)
	e.appendEvent("2026-12-04T09:05:00.000Z", "t-rev", "finding.closed", strPtr("A"), nil, map[string]any{"finding": "1.2"}, "")
	e.appendEvent("2026-12-04T09:06:00.000Z", "wf-orch", "finding.left", strPtr("A"), nil, map[string]any{"finding": "1.1", "reason": "defer"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	opened := logsByEvent(e.collector.Logs(), "review.finding.opened")
	closed := logsByEvent(e.collector.Logs(), "review.finding.closed")
	if len(opened) != 2 || len(closed) != 2 {
		t.Fatalf("opened=%d closed=%d, want 2 each", len(opened), len(closed))
	}
	for k, want := range map[string]string{
		"review.finding.id":       "1.2",
		"review.finding.severity": "major",
		"review.finding.owner":    "t-impl",
		"review.finding.state":    "open",
	} {
		if got, _ := attrStr(opened[1], k); got != want {
			t.Fatalf("opened 1.2 %s = %q, want %q", k, got, want)
		}
	}
	if st, _ := attrStr(closed[0], "review.finding.state"); st != "closed" {
		t.Fatalf("closed 1.2 state = %q", st)
	}
	if sev, _ := attrStr(closed[0], "review.finding.severity"); sev != "major" {
		t.Fatalf("closed 1.2 severity = %q", sev)
	}
	if ow, _ := attrStr(closed[0], "review.finding.owner"); ow != "t-impl" {
		t.Fatalf("closed 1.2 owner = %q", ow)
	}
	if st, _ := attrStr(closed[1], "review.finding.state"); st != "left" {
		t.Fatalf("left 1.1 state = %q", st)
	}
}

func TestLifecycle_R6_AC3_FindingClosedByReviewRoundClosesAndLeft(t *testing.T) {
	// Finding 1.3: verify ALL closing attributes + content + resolution_seconds + review.round across
	// review.round closes, finding.closed, and finding.left, PLUS cross-item findingKey{item, id} isolation!
	e := newLCTestEnv(t)
	e.env["FACTORY_OTEL_CAPTURE"] = "full"
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.addItem("2026-12-04T09:00:02.000Z", "B")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
	e.addReviewRound("2026-12-04T09:02:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "major", "owner": "t-spec", "place": "d:1", "title": "title-A-01"},
		{"id": "0.2", "severity": "minor", "owner": "t-spec", "place": "d:2", "title": "title-A-02"},
	}, nil)
	// Open finding 0.1 on item B with distinct metadata and opened timestamp!
	e.assignItem("2026-12-04T09:03:00.000Z", "B", "t-rev", "round0")
	e.addReviewRound("2026-12-04T09:04:00.000Z", "B", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "nit", "owner": "t-impl", "place": "b:1", "title": "title-B-01"},
	}, nil)
	// Close A/0.1 via review.round closes at 09:05:00Z (resolution_seconds = 180).
	e.assignItem("2026-12-04T09:04:30.000Z", "A", "t-rev", "round0")
	e.addReviewRound("2026-12-04T09:05:00.000Z", "A", 0, "design", []map[string]any{}, []string{"0.1"})
	// Close B/0.1 via finding.closed at 09:09:00Z (resolution_seconds = 300).
	e.appendEvent("2026-12-04T09:09:00.000Z", "t-rev", "finding.closed", strPtr("B"), nil, map[string]any{"finding": "0.1"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	opened := logsByEvent(e.collector.Logs(), "review.finding.opened")
	if logBodyStr(opened[0]) != "finding 0.1 opened" {
		t.Fatalf("opened body = %q", logBodyStr(opened[0]))
	}
	closed1 := logsByEvent(e.collector.Logs(), "review.finding.closed")
	if len(closed1) != 2 {
		t.Fatalf("expected 2 closed logs (A/0.1 via closes, B/0.1 via finding.closed), got %d", len(closed1))
	}
	// Assert ALL fields on A/0.1 closed via review.round closes:
	cA := closed1[0]
	if logBodyStr(cA) != "finding 0.1 closed" {
		t.Fatalf("A/0.1 body = %q", logBodyStr(cA))
	}
	for k, want := range map[string]string{
		"review.finding.id":       "0.1",
		"review.finding.severity": "major",
		"review.finding.owner":    "t-spec",
		"review.finding.state":    "closed",
		"review.finding.text":     "title-A-01",
	} {
		if got, _ := attrStr(cA, k); got != want {
			t.Fatalf("A/0.1 (review.round closes) %s = %q, want %q", k, got, want)
		}
	}
	if r, _ := attrInt(cA, "review.round"); r != "0" {
		t.Fatalf("A/0.1 review.round = %q, want 0", r)
	}
	if sec, _ := attrInt(cA, "review.finding.resolution_seconds"); sec != "180" {
		t.Fatalf("A/0.1 resolution_seconds = %q, want 180", sec)
	}
	// Assert cross-item isolation on B/0.1:
	cB := closed1[1]
	for k, want := range map[string]string{
		"review.finding.id":       "0.1",
		"review.finding.severity": "nit",
		"review.finding.owner":    "t-impl",
		"review.finding.state":    "closed",
		"review.finding.text":     "title-B-01",
	} {
		if got, _ := attrStr(cB, k); got != want {
			t.Fatalf("B/0.1 %s = %q, want %q", k, got, want)
		}
	}
	if sec, _ := attrInt(cB, "review.finding.resolution_seconds"); sec != "300" {
		t.Fatalf("B/0.1 resolution_seconds = %q, want 300", sec)
	}

	// Leave A/0.2 via finding.left at 09:10:00Z (resolution_seconds = 480) and assert ALL fields!
	e.collector.Reset()
	e.appendEvent("2026-12-04T09:10:00.000Z", "wf-orch", "finding.left", strPtr("A"), nil, map[string]any{"finding": "0.2", "reason": "ok"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	closed2 := logsByEvent(e.collector.Logs(), "review.finding.closed")
	if len(closed2) != 1 {
		t.Fatalf("expected 1 left log (0.2), got %d", len(closed2))
	}
	cLeft := closed2[0]
	if st, _ := attrStr(cLeft, "review.finding.state"); st != "left" {
		t.Fatalf("state = %q, want left", st)
	}
	if r, _ := attrInt(cLeft, "review.round"); r != "0" {
		t.Fatalf("finding.left review.round = %q, want 0", r)
	}
	if sec, _ := attrInt(cLeft, "review.finding.resolution_seconds"); sec != "480" {
		t.Fatalf("finding.left resolution_seconds = %q, want 480", sec)
	}
	if txt, _ := attrStr(cLeft, "review.finding.text"); txt != "title-A-02" {
		t.Fatalf("finding.left text = %q, want title-A-02", txt)
	}
}

func TestLifecycle_R6_AC4_FindingSeverities(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
	e.addReviewRound("2026-12-04T09:02:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "blocker", "owner": "t-spec", "place": "d:1", "title": "b"},
		{"id": "0.2", "severity": "major", "owner": "t-spec", "place": "d:2", "title": "m"},
		{"id": "0.3", "severity": "minor", "owner": "t-spec", "place": "d:3", "title": "n"},
	}, nil)
	e.appendEvent("2026-12-04T09:05:00.000Z", "t-rev", "finding.closed", strPtr("A"), nil, map[string]any{"finding": "0.2"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	opened := logsByEvent(e.collector.Logs(), "review.finding.opened")
	closed := logsByEvent(e.collector.Logs(), "review.finding.closed")
	if opened[0]["severityText"] != "WARN" || opened[1]["severityText"] != "WARN" || opened[2]["severityText"] != "INFO" {
		t.Fatalf("opened severities = (%v, %v, %v), want (WARN, WARN, INFO)", opened[0]["severityText"], opened[1]["severityText"], opened[2]["severityText"])
	}
	if closed[0]["severityText"] != "INFO" {
		t.Fatalf("closed major severity = %v, want INFO", closed[0]["severityText"])
	}
}

func TestLifecycle_R6_AC5_FindingTextContentOnlyInFull(t *testing.T) {
	run := func(capture string) (string, string, string) {
		e := newLCTestEnv(t)
		e.env["FACTORY_OTEL_CAPTURE"] = capture
		e.openLog("2026-12-04T09:00:00.000Z")
		e.addItem("2026-12-04T09:00:01.000Z", "A")
		e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
		e.addReviewRound("2026-12-04T09:02:00.000Z", "A", 0, "design", []map[string]any{
			{"id": "0.1", "severity": "major", "owner": "t-spec", "place": "d:1", "title": "FIND_MARKER_SECRET"},
		}, nil)
		e.appendEvent("2026-12-04T09:05:00.000Z", "t-rev", "finding.closed", strPtr("A"), nil, map[string]any{"finding": "0.1"}, "")
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		tOpen, _ := attrStr(logsByEvent(e.collector.Logs(), "review.finding.opened")[0], "review.finding.text")
		tClose, _ := attrStr(logsByEvent(e.collector.Logs(), "review.finding.closed")[0], "review.finding.text")
		return tOpen, tClose, allDecodedBodies(e.collector)
	}
	oFull, cFull, _ := run("full")
	if oFull != "FIND_MARKER_SECRET" || cFull != "FIND_MARKER_SECRET" {
		t.Fatalf("full finding text = (%q, %q)", oFull, cFull)
	}
	oMeta, cMeta, bodyMeta := run("metadata")
	if oMeta != "" || cMeta != "" || strings.Contains(bodyMeta, "FIND_MARKER_SECRET") {
		t.Fatalf("metadata leaked finding text")
	}
}

func TestLifecycle_R6_AC6_FindingExactTimestamps(t *testing.T) {
	e := newLCTestEnv(t)
	tOpen := "2026-12-04T10:00:00.250Z"
	tClose := "2026-12-04T10:05:30.750Z"
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
	e.addReviewRound(tOpen, "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "major", "owner": "t-spec", "place": "d:1", "title": "t"},
	}, nil)
	e.appendEvent(tClose, "t-rev", "finding.closed", strPtr("A"), nil, map[string]any{"finding": "0.1"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := logsByEvent(e.collector.Logs(), "review.finding.opened")[0]["timeUnixNano"]; got != strconv.FormatUint(mustNano(t, tOpen), 10) {
		t.Fatalf("opened ts = %v", got)
	}
	if got := logsByEvent(e.collector.Logs(), "review.finding.closed")[0]["timeUnixNano"]; got != strconv.FormatUint(mustNano(t, tClose), 10) {
		t.Fatalf("closed ts = %v", got)
	}
}

func TestLifecycle_R6_AC7_FindingResolutionSeconds(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
	e.addReviewRound("2026-12-04T10:00:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "major", "owner": "t-spec", "place": "d:1", "title": "t"},
	}, nil)
	e.appendEvent("2026-12-04T10:05:30.000Z", "t-rev", "finding.closed", strPtr("A"), nil, map[string]any{"finding": "0.1"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	lg := logsByEvent(e.collector.Logs(), "review.finding.closed")[0]
	if v, ok := attrInt(lg, "review.finding.resolution_seconds"); !ok || v != "330" {
		t.Fatalf("resolution_seconds = (%q,%v), want 330", v, ok)
	}
}

func TestLifecycle_R6_AC8_FindingReviewRoundInt(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
	e.addReviewRound("2026-12-04T09:02:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "minor", "owner": "t-spec", "place": "d:1", "title": "t"},
	}, nil)
	e.assignItem("2026-12-04T09:03:00.000Z", "A", "t-rev", "review")
	e.addReviewRound("2026-12-04T09:04:00.000Z", "A", 1, "code", []map[string]any{
		{"id": "1.1", "severity": "minor", "owner": "t-impl", "place": "c:1", "title": "t"},
	}, nil)
	e.appendEvent("2026-12-04T09:05:00.000Z", "t-rev", "finding.closed", strPtr("A"), nil, map[string]any{"finding": "1.1"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	opened := logsByEvent(e.collector.Logs(), "review.finding.opened")
	if r0, _ := attrInt(opened[0], "review.round"); r0 != "0" {
		t.Fatalf("0.1 review.round = %q, want 0", r0)
	}
	if r1, _ := attrInt(opened[1], "review.round"); r1 != "1" {
		t.Fatalf("1.1 review.round = %q, want 1", r1)
	}
	// Finding 1.3: closed finding logs also carry review.round.
	closed := logsByEvent(e.collector.Logs(), "review.finding.closed")
	if rc, _ := attrInt(closed[0], "review.round"); rc != "1" {
		t.Fatalf("closed 1.1 review.round = %q, want 1", rc)
	}
}

func TestLifecycle_R6_AC9_InvalidFindingEventSkipped(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
	e.addReviewRound("2026-12-04T09:02:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "minor", "owner": "t-spec", "place": "d:1", "title": "t"},
	}, nil)
	e.appendEvent("2026-12-04T09:03:00.000Z", "t-rev", "finding.closed", strPtr("A"), nil, map[string]any{"finding": "0.1"}, "")
	// Invalid finding.left on already-closed 0.1
	e.appendEvent("2026-12-04T09:04:00.000Z", "wf-orch", "finding.left", strPtr("A"), nil, map[string]any{"finding": "0.1", "reason": "dup"}, "")
	// Valid signal after the invalid event must still export!
	e.appendEvent("2026-12-04T09:05:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "after", "source": "s"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if got := len(logsByEvent(e.collector.Logs(), "review.finding.closed")); got != 1 {
		t.Fatalf("expected 1 valid finding.closed (invalid finding.left skipped), got %d", got)
	}
	if got := len(logsByEvent(e.collector.Logs(), "retro.signal")); got != 1 {
		t.Fatalf("expected valid signal after invalid event to export, got %d", got)
	}
}

func TestLifecycle_R7_AC1_RetroSignalOnceInRoundTrace(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.appendEvent("2026-12-04T09:01:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "f1", "source": "s1"}, "")
	// Finding 1.2: signal carrying item:"A" must STILL export in round trace with no factory.item.id!
	e.appendEvent("2026-12-04T09:02:00.000Z", "t-impl", "signal", strPtr("A"), nil, map[string]any{"fact": "f2", "source": "s2"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	sigs := logsByEvent(e.collector.Logs(), "retro.signal")
	if len(sigs) != 2 || sigs[0]["traceId"] != e.traceID("") || sigs[1]["traceId"] != e.traceID("") {
		t.Fatalf("retro.signal logs mismatch: %+v", sigs)
	}
	if hasAttr(sigs[1], "factory.item.id") {
		t.Fatalf("retro.signal with event item must not carry factory.item.id")
	}
	if logBodyStr(sigs[0]) != "signal from t-spec" || logBodyStr(sigs[1]) != "signal from t-impl" {
		t.Fatalf("signal bodies = (%q, %q)", logBodyStr(sigs[0]), logBodyStr(sigs[1]))
	}
	e.collector.Reset()
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(logsByEvent(e.collector.Logs(), "retro.signal")) != 0 {
		t.Fatalf("second cycle must emit 0 retro.signal logs")
	}
}

func TestLifecycle_R7_AC2_RetroSignalWhoAndSource(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent("2026-12-04T09:01:00.000Z", "wf-spec", "signal", nil, nil, map[string]any{"fact": "f1", "source": "board/D"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	lg := logsByEvent(e.collector.Logs(), "retro.signal")[0]
	if w, _ := attrStr(lg, "retro.who"); w != "wf-spec" {
		t.Fatalf("retro.who = %q, want wf-spec", w)
	}
	if s, _ := attrStr(lg, "retro.source"); s != "board/D" {
		t.Fatalf("retro.source = %q, want board/D", s)
	}
}

func TestLifecycle_R7_AC3_RetroSignalExactTimestamp(t *testing.T) {
	e := newLCTestEnv(t)
	ts := "2026-12-04T11:00:00.500Z"
	e.openLog("2026-12-04T09:00:00.000Z")
	e.appendEvent(ts, "wf-spec", "signal", nil, nil, map[string]any{"fact": "f1", "source": "s"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	lg := logsByEvent(e.collector.Logs(), "retro.signal")[0]
	if lg["timeUnixNano"] != strconv.FormatUint(mustNano(t, ts), 10) {
		t.Fatalf("signal timeUnixNano = %v", lg["timeUnixNano"])
	}
}

func TestLifecycle_R7_AC4_RetroSignalFactContentOnlyInFull(t *testing.T) {
	run := func(capture string) (string, string) {
		e := newLCTestEnv(t)
		e.env["FACTORY_OTEL_CAPTURE"] = capture
		e.openLog("2026-12-04T09:00:00.000Z")
		e.appendEvent("2026-12-04T09:01:00.000Z", "wf-spec", "signal", nil, nil, map[string]any{
			"fact": "SIG_MARKER_SECRET", "source": "s",
		}, "")
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		txt, _ := attrStr(logsByEvent(e.collector.Logs(), "retro.signal")[0], "retro.fact")
		return txt, allDecodedBodies(e.collector)
	}
	fFull, _ := run("full")
	if fFull != "SIG_MARKER_SECRET" {
		t.Fatalf("full retro.fact = %q", fFull)
	}
	fMeta, bodyMeta := run("metadata")
	if fMeta != "" || strings.Contains(bodyMeta, "SIG_MARKER_SECRET") {
		t.Fatalf("metadata leaked retro.fact")
	}
}

func TestLifecycle_R9_AC1_EachEventOnceAndIncrementalAppend(t *testing.T) {
	e := newLCTestEnv(t)
	setupPhaseSequence(e)
	e.appendEvent("2026-12-04T09:21:00.000Z", "wf-orch", "question.asked", strPtr("A"), nil, map[string]any{
		"number": 1, "audience": "operator", "blocking": true, "question": "q1",
	}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(e.collector.Spans()) == 0 || len(e.collector.Logs()) == 0 || len(e.collector.Metrics()) == 0 {
		t.Fatalf("cycle 1 expected spans, logs, and metrics")
	}

	// Cycle 2 on unchanged log sends 0 requests.
	e.collector.Reset()
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(e.collector.Requests()) != 0 {
		t.Fatalf("cycle 2 unchanged log sent %d requests, want 0", len(e.collector.Requests()))
	}

	// Append 1 signal -> cycle 3 sends ONLY that signal.
	e.appendEvent("2026-12-04T09:22:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "new", "source": "s"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	if len(e.collector.Spans()) != 0 || len(e.collector.Metrics()) != 0 || len(logsByEvent(e.collector.Logs(), "retro.signal")) != 1 {
		t.Fatalf("cycle 3 should send only the appended signal")
	}

	// Finding 1.5: 503 on /v1/traces (spans) and 503 on /v1/metrics (metrics) must leave LastSeq unchanged and retry cleanly.
	t.Run("retry_on_span_and_metric_503", func(t *testing.T) {
		e503 := newLCTestEnv(t)
		setupPhaseSequence(e503) // emits spans (/v1/traces) and metrics (/v1/metrics)
		// 1. 503 on /v1/traces (first request)
		e503.collector.SetStatuses(503)
		if err := e503.export(false); err == nil {
			t.Fatal("expected error on /v1/traces 503")
		}
		st1, _ := LoadLifecycle(filepath.Join(e503.factory, "state", "telemetry"), false)
		if st1.LastSeq != 0 {
			t.Fatalf("LastSeq advanced on /v1/traces 503: %d", st1.LastSeq)
		}
		// 2. 200 on /v1/traces, 503 on /v1/metrics (second request)
		e503.collector.SetStatuses(200, 503)
		if err := e503.export(false); err == nil {
			t.Fatal("expected error on /v1/metrics 503")
		}
		st2, _ := LoadLifecycle(filepath.Join(e503.factory, "state", "telemetry"), false)
		if st2.LastSeq != 0 {
			t.Fatalf("LastSeq advanced on /v1/metrics 503: %d", st2.LastSeq)
		}
		// 3. 200 on all -> LastSeq advances to 5!
		e503.collector.SetStatuses(200, 200, 200)
		if err := e503.export(false); err != nil {
			t.Fatalf("retry export failed: %v", err)
		}
		st3, _ := LoadLifecycle(filepath.Join(e503.factory, "state", "telemetry"), false)
		if st3.LastSeq != 5 {
			t.Fatalf("LastSeq after 200 = %d, want 5", st3.LastSeq)
		}
	})

	// Finding 1.6: truncated/replaced board/events.jsonl (maxSeq < effectiveLastSeq) resets cursor and re-exports.
	t.Run("truncation_reset", func(t *testing.T) {
		eTr := newLCTestEnv(t)
		eTr.openLog("2026-12-04T09:00:00.000Z")
		eTr.appendEvent("2026-12-04T09:01:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "s1", "source": "x"}, "")
		eTr.appendEvent("2026-12-04T09:02:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "s2", "source": "x"}, "")
		if err := eTr.export(false); err != nil {
			t.Fatal(err)
		}
		// Replace log with shorter log (maxSeq=2 < LastSeq=3)
		_ = os.Remove(eTr.eventsPath())
		eTr.seq = 0
		eTr.openLog("2026-12-04T09:00:00.000Z")
		eTr.appendEvent("2026-12-04T09:05:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "fresh", "source": "x"}, "")
		eTr.collector.Reset()
		if err := eTr.export(false); err != nil {
			t.Fatal(err)
		}
		if len(logsByEvent(eTr.collector.Logs(), "retro.signal")) != 1 {
			t.Fatalf("expected truncated log to re-export fresh signal")
		}
	})
}

func TestLifecycle_R9_AC2_FreshCursorExportsAllExistingEvents(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
	e.appendEvent("2026-12-04T09:02:00.000Z", "wf-orch", "question.asked", strPtr("A"), nil, map[string]any{"number": 1, "audience": "operator", "blocking": true, "question": "q1"}, "")
	e.appendEvent("2026-12-04T09:03:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{"number": 2, "audience": "operator", "blocking": false, "question": "q2"}, "")
	e.appendEvent("2026-12-04T09:04:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{"number": 1, "answer": "a1", "by": "operator"}, "")
	e.appendEvent("2026-12-04T09:05:00.000Z", "assistant", "decision", nil, nil, map[string]any{"decision": "d1", "by": "operator"}, "")
	e.addReviewRound("2026-12-04T09:06:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "major", "owner": "t-spec", "place": "p1", "title": "f1"},
		{"id": "0.2", "severity": "minor", "owner": "t-spec", "place": "p2", "title": "f2"},
		{"id": "0.3", "severity": "nit", "owner": "t-spec", "place": "p3", "title": "f3"},
	}, nil)
	e.appendEvent("2026-12-04T09:07:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "s1", "source": "x"}, "")
	e.appendEvent("2026-12-04T09:08:00.000Z", "t-impl", "signal", nil, nil, map[string]any{"fact": "s2", "source": "y"}, "")

	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	logs := e.collector.Logs()
	if len(logsByEvent(logs, "operator.question")) != 2 ||
		len(logsByEvent(logs, "operator.decision")) != 2 ||
		len(logsByEvent(logs, "review.finding.opened")) != 3 ||
		len(logsByEvent(logs, "retro.signal")) != 2 {
		t.Fatalf("unexpected fresh export counts: q=%d d=%d f=%d s=%d",
			len(logsByEvent(logs, "operator.question")),
			len(logsByEvent(logs, "operator.decision")),
			len(logsByEvent(logs, "review.finding.opened")),
			len(logsByEvent(logs, "retro.signal")))
	}
}

func TestLifecycle_R9_AC3_CorruptLifecycleStateRenamedToBadAndRewritten(t *testing.T) {
	badPayloads := []struct {
		name string
		body string
	}{
		{"not_json", "not json"},
		{"legacy_060", `{"version":1,"items":[]}`},
		{"negative_seq", `{"version":1,"last_seq":-1,"live_points":[],"attention":[]}`},
		{"null_attention_elem", `{"version":1,"last_seq":0,"live_points":[],"attention":[null]}`},
		{"trailing_tokens", `{"version":1,"last_seq":0,"live_points":[],"attention":[]} extra`},
		// Finding 1.5: missing required key, wrong version, and null attr value in live_points.
		{"missing_last_seq", `{"version":1,"live_points":[],"attention":[]}`},
		{"wrong_version", `{"version":2,"last_seq":0,"live_points":[],"attention":[]}`},
		{"null_live_attr", `{"version":1,"last_seq":0,"live_points":[["factory.agents",{"agent.name":null}]],"attention":[]}`},
	}
	for _, tc := range badPayloads {
		t.Run(tc.name, func(t *testing.T) {
			e := newLCTestEnv(t)
			e.openLog("2026-12-04T09:00:00.000Z")
			e.appendEvent("2026-12-04T09:01:00.000Z", "t-spec", "signal", nil, nil, map[string]any{"fact": "f", "source": "s"}, "")
			stateDir := filepath.Join(e.factory, "state", "telemetry")
			if err := os.MkdirAll(stateDir, 0o755); err != nil {
				t.Fatal(err)
			}
			lcPath := filepath.Join(stateDir, "lifecycle.json")
			if err := os.WriteFile(lcPath, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := e.export(false); err != nil {
				t.Fatalf("export failed: %v", err)
			}
			badRaw, err := os.ReadFile(lcPath + ".bad")
			if err != nil || string(badRaw) != tc.body {
				t.Fatalf("lifecycle.json.bad = (%q, %v), want %q", string(badRaw), err, tc.body)
			}
			if len(logsByEvent(e.collector.Logs(), "retro.signal")) != 1 {
				t.Fatalf("expected events exported after corrupt state reset")
			}
			st, err := LoadLifecycle(stateDir, false)
			if err != nil || st.LastSeq != 2 {
				t.Fatalf("rewritten lifecycle state invalid: %+v err=%v", st, err)
			}
		})
	}
}

func TestLifecycle_R14_AC1_BoardLogItemID(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
	e.addReviewRound("2026-12-04T09:02:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "minor", "owner": "t-spec", "place": "d:1", "title": "t"},
	}, nil)
	e.appendEvent("2026-12-04T09:03:00.000Z", "wf-orch", "question.asked", strPtr("A"), nil, map[string]any{"number": 1, "audience": "operator", "blocking": true, "question": "qA"}, "")
	e.appendEvent("2026-12-04T09:04:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{"number": 1, "answer": "aA", "by": "operator"}, "")
	e.appendEvent("2026-12-04T09:05:00.000Z", "wf-orch", "question.asked", nil, nil, map[string]any{"number": 2, "audience": "operator", "blocking": true, "question": "qRound"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	fLog := logsByEvent(e.collector.Logs(), "review.finding.opened")[0]
	qLogs := logsByEvent(e.collector.Logs(), "operator.question")
	dLog := logsByEvent(e.collector.Logs(), "operator.decision")[0]
	for _, lg := range []map[string]any{fLog, qLogs[0], dLog} {
		if id, _ := attrStr(lg, "factory.item.id"); id != "A" {
			t.Fatalf("expected factory.item.id=A, got %q", id)
		}
	}
	if hasAttr(qLogs[1], "factory.item.id") {
		t.Fatalf("round-level question must not carry factory.item.id")
	}
}

func TestLifecycle_R14_AC2_BoardLogItemPhase(t *testing.T) {
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem("2026-12-04T09:01:00.000Z", "A", "t-rev", "round0")
	e.addReviewRound("2026-12-04T09:02:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "minor", "owner": "t-spec", "place": "d:1", "title": "t"},
	}, nil)
	// Finding 1.5: item-scoped question asked in round_0, answered in implementation!
	e.appendEvent("2026-12-04T09:03:00.000Z", "wf-orch", "question.asked", strPtr("A"), nil, map[string]any{"number": 1, "audience": "operator", "blocking": true, "question": "qA"}, "")
	e.assignItem("2026-12-04T09:05:00.000Z", "A", "t-impl", "implementation")
	e.appendEvent("2026-12-04T09:06:00.000Z", "t-rev", "finding.closed", strPtr("A"), nil, map[string]any{"finding": "0.1"}, "")
	e.appendEvent("2026-12-04T09:07:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{"number": 1, "answer": "aA", "by": "operator"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	openLog := logsByEvent(e.collector.Logs(), "review.finding.opened")[0]
	closeLog := logsByEvent(e.collector.Logs(), "review.finding.closed")[0]
	qLog := logsByEvent(e.collector.Logs(), "operator.question")[0]
	dLog := logsByEvent(e.collector.Logs(), "operator.decision")[0]
	if p, _ := attrStr(openLog, "factory.item.phase"); p != "round_0" {
		t.Fatalf("openLog phase = %q, want round_0", p)
	}
	if p, _ := attrStr(closeLog, "factory.item.phase"); p != "implementation" {
		t.Fatalf("closeLog phase = %q, want implementation", p)
	}
	if p, _ := attrStr(qLog, "factory.item.phase"); p != "round_0" {
		t.Fatalf("qLog phase = %q, want round_0", p)
	}
	if p, _ := attrStr(dLog, "factory.item.phase"); p != "implementation" {
		t.Fatalf("dLog phase = %q, want implementation", p)
	}
}

func TestLifecycle_R14_AC3_BoardLogSpanIDMatchesItemPhaseSpan(t *testing.T) {
	e := newLCTestEnv(t)
	tSpec := "2026-12-04T09:01:00.000Z"
	tRound0 := "2026-12-04T09:02:00.000Z"
	tImpl := "2026-12-04T09:05:00.000Z"
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:00:01.000Z", "A")
	e.assignItem(tSpec, "A", "t-spec", "requirements")
	e.assignItem(tRound0, "A", "t-rev", "round0")
	e.addReviewRound("2026-12-04T09:03:00.000Z", "A", 0, "design", []map[string]any{
		{"id": "0.1", "severity": "minor", "owner": "t-spec", "place": "d:1", "title": "t"},
	}, nil)
	e.appendEvent("2026-12-04T09:04:00.000Z", "wf-orch", "question.asked", strPtr("A"), nil, map[string]any{"number": 1, "audience": "operator", "blocking": true, "question": "qA"}, "")
	e.assignItem(tImpl, "A", "t-impl", "implementation")
	e.appendEvent("2026-12-04T09:06:00.000Z", "assistant", "question.answered", nil, nil, map[string]any{"number": 1, "answer": "aA", "by": "operator"}, "")
	if err := e.export(false); err != nil {
		t.Fatal(err)
	}
	openLog := logsByEvent(e.collector.Logs(), "review.finding.opened")[0]
	qLog := logsByEvent(e.collector.Logs(), "operator.question")[0]
	dLog := logsByEvent(e.collector.Logs(), "operator.decision")[0]
	var specSpanID, round0SpanID string
	for _, sp := range spansByName(e.collector.Spans(), "item.phase") {
		ph, _ := attrStr(sp, "factory.item.phase")
		if ph == "spec" {
			specSpanID = sp["spanId"].(string)
		} else if ph == "round_0" {
			round0SpanID = sp["spanId"].(string)
		}
	}
	wantRound0 := e.phaseSpanID("A", mustNano(t, tRound0), "round_0")
	wantImpl := e.phaseSpanID("A", mustNano(t, tImpl), "implementation")
	if round0SpanID != wantRound0 || openLog["spanId"] != round0SpanID || openLog["spanId"] == specSpanID {
		t.Fatalf("openLog spanId=%v, round0=%s (want %s), spec=%s", openLog["spanId"], round0SpanID, wantRound0, specSpanID)
	}
	if qLog["spanId"] != wantRound0 {
		t.Fatalf("qLog spanId=%v, want %s", qLog["spanId"], wantRound0)
	}
	if dLog["spanId"] != wantImpl {
		t.Fatalf("dLog spanId=%v, want %s", dLog["spanId"], wantImpl)
	}
}

func TestLifecycle_R14_AC4_BoardLogBeforeFirstPhaseHasNoPhaseOrSpanID(t *testing.T) {
	// Round-0 finding 0.8: board.Apply rejects pre-item.added events, so test enrichBoardLog directly
	// on both a pre-transition timestamp and an empty PhaseTimeline, posted via telemetry.ToLog/telemetry.Post.
	e := newLCTestEnv(t)
	e.openLog("2026-12-04T09:00:00.000Z")
	e.addItem("2026-12-04T09:10:00.000Z", "A")
	tl := FoldTimeline(e.factory)

	cfg := telemetry.NewConfig(e.factory, telemetry.ReadSettings(e.factory, e.opts()), e.opts())
	recBefore := telemetry.Record{
		Kind:     "log",
		TimeNano: mustNano(t, "2026-12-04T09:05:00.000Z"), // before A's first transition at 09:10
		Item:     "A",
		Severity: "INFO",
		Body:     "early log",
		Attrs:    map[string]any{"event.name": "operator.question"},
	}
	enrichBoardLog(cfg.RoundID, tl, &recBefore)

	recEmptyTL := telemetry.Record{
		Kind:     "log",
		TimeNano: mustNano(t, "2026-12-04T09:15:00.000Z"),
		Item:     "A",
		Severity: "INFO",
		Body:     "empty tl log",
		Attrs:    map[string]any{"event.name": "operator.question"},
	}
	enrichBoardLog(cfg.RoundID, newPhaseTimeline(), &recEmptyTL)

	otlpLogs := []telemetry.OTLPLogRecord{
		telemetry.ToLog(recBefore, cfg),
		telemetry.ToLog(recEmptyTL, cfg),
	}
	if detail := telemetry.Post(context.Background(), "logs", telemetry.Payload("logs", otlpLogs, cfg), cfg); detail != "" {
		t.Fatalf("post failed: %s", detail)
	}
	logs := e.collector.Logs()
	if len(logs) != 2 {
		t.Fatalf("got %d logs, want 2", len(logs))
	}
	for i, lg := range logs {
		if hasAttr(lg, "factory.item.phase") {
			t.Fatalf("log[%d] must not have factory.item.phase", i)
		}
		if sid, _ := lg["spanId"].(string); sid != "" {
			t.Fatalf("log[%d] must not have spanId, got %q", i, sid)
		}
	}
}
