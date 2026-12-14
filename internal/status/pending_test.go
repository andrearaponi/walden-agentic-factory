package status

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

func (f *factoryBuilder) appendEventWithRef(at, actor, typ string, item *string, ref *int64, data map[string]any, text string) int64 {
	f.t.Helper()
	f.seq++
	raw, err := json.Marshal(data)
	if err != nil {
		f.t.Fatal(err)
	}
	ev := board.Event{
		Seq:   f.seq,
		At:    at,
		Actor: actor,
		Type:  typ,
		Item:  item,
		Ref:   ref,
		Data:  raw,
		Text:  text,
	}
	b, err := json.Marshal(ev)
	if err != nil {
		f.t.Fatal(err)
	}
	f.events = append(f.events, string(b))
	f.flushLog()
	return f.seq
}

func renderText(t *testing.T, dir string, opts Options) (*Result, string) {
	t.Helper()
	res, err := Read(context.Background(), dir, opts)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	var buf bytes.Buffer
	if err := FormatText(&buf, res); err != nil {
		t.Fatalf("FormatText: %v", err)
	}
	return res, buf.String()
}

func extractSection(out, heading string) ([]string, bool) {
	lines := strings.Split(out, "\n")
	start := -1
	for i, line := range lines {
		if line == heading {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, false
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "== ") {
			end = i
			break
		}
	}
	body := lines[start+1 : end]
	for len(body) > 0 && body[len(body)-1] == "" {
		body = body[:len(body)-1]
	}
	return body, true
}

func TestStatus_R4_AC9_PendingMergesAndRefresh(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\n")
	f.openLog("2026-12-14T10:00:00.000Z", "wf-r11")
	f.addItem("2026-12-14T10:01:00.000Z", "A", "Item A", "feature", "feat-a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"},
		map[string]any{"repo": "api", "path": "wt/api/a", "branch": "a", "base": "origin/main"},
	)
	f.addItem("2026-12-14T10:02:00.000Z", "B", "Item B", "feature", "feat-b",
		map[string]any{"repo": "web", "path": "wt/web/b", "branch": "b", "base": "origin/main"},
	)

	// B/web requested earliest (seq 4), then A/app (seq 5), then A/app refreshed (seq 6) with newer commit & against,
	// then A/api requested at now (seq 7 -> 0 min immediate).
	seqB := f.appendEvent("2026-12-14T10:03:00.000Z", "t-orch", "merge.requested", strPtr("B"), map[string]any{
		"repo": "web", "branch": "b", "commit": "4444444ddddddddddddddddddddddddddddddddd", "against": "0000000aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}, "")
	seqApp := f.appendEvent("2026-12-14T10:05:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "app", "branch": "a", "commit": "1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "against": "0000000aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}, "")
	f.appendEvent("2026-12-14T10:15:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "app", "branch": "a", "commit": "3333333ccccccccccccccccccccccccccccccccc", "against": "bbbbbbb111111111111111111111111111111111",
	}, "")
	seqApi := f.appendEvent("2026-12-14T10:20:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "api", "branch": "a", "commit": "2222222bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "against": "bbbbbbb111111111111111111111111111111111",
	}, "")

	opts := testOpts(time.Date(2026, 12, 14, 10, 20, 0, 0, time.UTC))
	opts.Audience = "assistant"
	res, out := renderText(t, f.dir, opts)

	if res.Data.Items[0].Step != "ready" {
		t.Fatalf("item A phase = %q, want ready", res.Data.Items[0].Step)
	}

	waitIdx := strings.Index(out, "== Waiting on the operator:")
	pendIdx := strings.Index(out, "== Pending for assistant\n")
	resIdx := strings.Index(out, "== Exclusive resources")
	if pendIdx < 0 {
		t.Fatalf("missing heading == Pending for assistant in output:\n%s", out)
	}
	if !(waitIdx >= 0 && waitIdx < pendIdx && pendIdx < resIdx) {
		t.Fatalf("section placement wrong: waiting=%d pending=%d resources=%d\n%s", waitIdx, pendIdx, resIdx, out)
	}

	lines, ok := extractSection(out, "== Pending for assistant")
	if !ok {
		t.Fatalf("could not extract == Pending for assistant:\n%s", out)
	}
	want := []string{
		"  merge A app",
		"    #" + itoa64(seqApp) + " 2026-12-14 11:05, 15 min, recheck 3333333 against bbbbbbb",
		"  merge A api",
		"    #" + itoa64(seqApi) + " 2026-12-14 11:20, 0 min, recheck 2222222 against bbbbbbb",
		"  merge B web",
		"    #" + itoa64(seqB) + " 2026-12-14 11:03, 17 min, recheck 4444444 against 0000000",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("pending lines =\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

func TestStatus_R4_AC10_PendingMergeEndAndCancel(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\n")
	f.openLog("2026-12-14T10:00:00.000Z", "wf-r11")
	f.addItem("2026-12-14T10:01:00.000Z", "A", "Item A", "feature", "feat-a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"},
		map[string]any{"repo": "api", "path": "wt/api/a", "branch": "a", "base": "origin/main"},
	)
	f.addItem("2026-12-14T10:02:00.000Z", "B", "Item B", "feature", "feat-b",
		map[string]any{"repo": "web", "path": "wt/web/b", "branch": "b", "base": "origin/main"},
	)
	f.appendEvent("2026-12-14T10:05:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "app", "branch": "a", "commit": "1111111", "against": "aaaaaaa",
	}, "")
	seqApi := f.appendEvent("2026-12-14T10:06:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "api", "branch": "a", "commit": "2222222", "against": "aaaaaaa",
	}, "")
	f.appendEvent("2026-12-14T10:07:00.000Z", "t-orch", "merge.requested", strPtr("B"), map[string]any{
		"repo": "web", "branch": "b", "commit": "3333333", "against": "aaaaaaa",
	}, "")

	// Round-step assignment (item: nil) must preserve open item merges.
	f.appendEvent("2026-12-14T10:08:00.000Z", "t-orch", "item.assigned", nil, map[string]any{
		"to": "t-rev", "step": "integration",
	}, "")

	// Complete A/app: removes A/app while keeping A/api even though A moves to phase integrated.
	f.appendEvent("2026-12-14T10:10:00.000Z", "assistant", "merge.done", strPtr("A"), map[string]any{
		"repo": "app", "commit": "4444444", "tree": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "as_predicted": true,
	}, "")

	opts := testOpts(time.Date(2026, 12, 14, 10, 20, 0, 0, time.UTC))
	opts.Audience = "assistant"
	res, out := renderText(t, f.dir, opts)
	if res.Data.Items[0].Step != "integrated" {
		t.Fatalf("item A phase after first merge.done = %q, want integrated", res.Data.Items[0].Step)
	}
	lines, _ := extractSection(out, "== Pending for assistant")
	joined := strings.Join(lines, "\n")
	if strings.Contains(joined, "merge A app") {
		t.Fatalf("completed repo A/app still shown:\n%s", joined)
	}
	if !strings.Contains(joined, "merge A api") || !strings.Contains(joined, "#"+itoa64(seqApi)) || !strings.Contains(joined, "merge B web") {
		t.Fatalf("expected A/api and B/web to remain open:\n%s", joined)
	}

	// Reassign A -> cancels A/api; subsequent request starts a brand-new occurrence with new #seq and time.
	f.appendEvent("2026-12-14T10:21:00.000Z", "t-orch", "item.assigned", strPtr("A"), map[string]any{
		"to": "t-impl", "step": "fixes",
	}, "")
	opts = testOpts(time.Date(2026, 12, 14, 10, 25, 0, 0, time.UTC))
	opts.Audience = "assistant"
	_, out = renderText(t, f.dir, opts)
	lines, _ = extractSection(out, "== Pending for assistant")
	if strings.Contains(strings.Join(lines, "\n"), "merge A ") {
		t.Fatalf("reassigned item A still has open merge:\n%s", strings.Join(lines, "\n"))
	}

	f.appendEvent("2026-12-14T10:26:00.000Z", "t-impl", "step.done", strPtr("A"), map[string]any{"step": "fixes"}, "")
	seqApiNew := f.appendEvent("2026-12-14T10:27:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "api", "branch": "a", "commit": "5555555", "against": "bbbbbbb",
	}, "")
	opts = testOpts(time.Date(2026, 12, 14, 10, 30, 0, 0, time.UTC))
	opts.Audience = "assistant"
	_, out = renderText(t, f.dir, opts)
	lines, _ = extractSection(out, "== Pending for assistant")
	joined = strings.Join(lines, "\n")
	if !strings.Contains(joined, "#"+itoa64(seqApiNew)+" 2026-12-14 11:27, 3 min, recheck 5555555 against bbbbbbb") {
		t.Fatalf("post-reassignment request missing new seq/timestamp:\n%s", joined)
	}

	// Dropping B removes B/web while keeping A/api.
	decSeq := f.appendEvent("2026-12-14T10:31:00.000Z", "assistant", "decision", strPtr("B"), map[string]any{
		"decision": "drop B", "by": "operator",
	}, "")
	f.appendEventWithRef("2026-12-14T10:32:00.000Z", "t-orch", "item.dropped", strPtr("B"), &decSeq, map[string]any{}, "")
	opts = testOpts(time.Date(2026, 12, 14, 10, 35, 0, 0, time.UTC))
	opts.Audience = "assistant"
	_, out = renderText(t, f.dir, opts)
	lines, _ = extractSection(out, "== Pending for assistant")
	joined = strings.Join(lines, "\n")
	if strings.Contains(joined, "merge B web") {
		t.Fatalf("dropped item B still shown:\n%s", joined)
	}
	if !strings.Contains(joined, "merge A api") {
		t.Fatalf("expected A/api to remain after dropping B:\n%s", joined)
	}
}

func TestStatus_R4_AC11_PendingBlockingAssistantQuestions(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\n")
	f.openLog("2026-12-14T10:00:00.000Z", "wf-r11")
	f.addItem("2026-12-14T10:01:00.000Z", "A", "Item A", "feature", "feat-a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"},
	)

	// Q1: answered blocking assistant question (excluded).
	f.appendEvent("2026-12-14T10:02:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 1, "audience": "assistant", "blocking": true, "question": "UNIQUE_BODY_Q1 answered?",
	}, "")
	f.appendEvent("2026-12-14T10:03:00.000Z", "assistant", "question.answered", nil, map[string]any{
		"number": 1, "answer": "yes", "by": "assistant",
	}, "")
	// Q2: open blocking operator question (excluded).
	f.appendEvent("2026-12-14T10:04:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 2, "audience": "operator", "blocking": true, "question": "UNIQUE_BODY_Q2 operator?",
	}, "")
	// Q3: open non-blocking assistant question (excluded).
	f.appendEvent("2026-12-14T10:05:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 3, "audience": "assistant", "blocking": false, "question": "UNIQUE_BODY_Q3 nonblocking?", "default": "keep",
	}, "")
	// Q4: open item-scoped blocking assistant question asked 14 min ago (included first).
	f.appendEvent("2026-12-14T10:06:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 4, "audience": "assistant", "blocking": true, "question": "UNIQUE_BODY_Q4 item scoped?",
	}, "")
	// Q5: open round-level (item: null) blocking assistant question asked at now -> 0 min (included second).
	f.appendEvent("2026-12-14T10:20:00.000Z", "t-orch", "question.asked", nil, map[string]any{
		"number": 5, "audience": "assistant", "blocking": true, "question": "UNIQUE_BODY_Q5 round level?",
	}, "")

	opts := testOpts(time.Date(2026, 12, 14, 10, 20, 0, 0, time.UTC))
	opts.Audience = "assistant"
	_, out := renderText(t, f.dir, opts)

	pendLines, ok := extractSection(out, "== Pending for assistant")
	if !ok {
		t.Fatalf("missing pending section:\n%s", out)
	}
	wantPend := []string{
		"  question 4 (A), 2026-12-14 11:06, 14 min",
		"  question 5, 2026-12-14 11:20, 0 min",
	}
	if !reflect.DeepEqual(pendLines, wantPend) {
		t.Fatalf("pending questions =\n%s\nwant:\n%s", strings.Join(pendLines, "\n"), strings.Join(wantPend, "\n"))
	}
	pendJoined := strings.Join(pendLines, "\n")
	for _, body := range []string{"UNIQUE_BODY_Q1", "UNIQUE_BODY_Q2", "UNIQUE_BODY_Q3", "UNIQUE_BODY_Q4", "UNIQUE_BODY_Q5"} {
		if strings.Contains(pendJoined, body) {
			t.Fatalf("pending section must not repeat question body %q:\n%s", body, pendJoined)
		}
	}

	// Waiting on the operator still lists Q5 and Q4 once each (highest number first) without duplication.
	waitLines, ok := extractSection(out, "== Waiting on the operator: 2 blocking, 1 non-blocking")
	if !ok {
		t.Fatalf("missing waiting section:\n%s", out)
	}
	if len(waitLines) != 2 || !strings.Contains(waitLines[0], "UNIQUE_BODY_Q5") || !strings.Contains(waitLines[1], "UNIQUE_BODY_Q4") {
		t.Fatalf("waiting lines = %+v, want [Q5 Q4]", waitLines)
	}

	// Answering Q4 removes it from both Waiting on the operator and Pending for assistant.
	f.appendEvent("2026-12-14T10:21:00.000Z", "assistant", "question.answered", nil, map[string]any{
		"number": 4, "answer": "approved", "by": "assistant",
	}, "")
	opts = testOpts(time.Date(2026, 12, 14, 10, 22, 0, 0, time.UTC))
	opts.Audience = "assistant"
	_, out = renderText(t, f.dir, opts)
	pendLines, _ = extractSection(out, "== Pending for assistant")
	wantAfter := []string{"  question 5, 2026-12-14 11:20, 2 min"}
	if !reflect.DeepEqual(pendLines, wantAfter) {
		t.Fatalf("pending after answering Q4 = %+v, want %+v", pendLines, wantAfter)
	}
	waitLines, ok = extractSection(out, "== Waiting on the operator: 1 blocking, 1 non-blocking")
	if !ok || len(waitLines) != 1 || !strings.Contains(waitLines[0], "UNIQUE_BODY_Q5") {
		t.Fatalf("waiting after answering Q4 = %+v", waitLines)
	}
}

func TestStatus_R4_AC13_PendingHeldAndClosedPrecedence(t *testing.T) {
	setupOpenPending := func(t *testing.T) *factoryBuilder {
		t.Helper()
		f := newFactory(t, "t-orch\torchestrator\tpi\n")
		f.openLog("2026-12-14T10:00:00.000Z", "wf-r11")
		f.addItem("2026-12-14T10:01:00.000Z", "A", "Item A", "feature", "feat-a",
			map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"},
		)
		f.appendEvent("2026-12-14T10:02:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
			"repo": "app", "branch": "a", "commit": "1111111", "against": "aaaaaaa",
		}, "")
		f.appendEvent("2026-12-14T10:03:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
			"number": 1, "audience": "assistant", "blocking": true, "question": "Proceed?",
		}, "")
		return f
	}

	now := time.Date(2026, 12, 14, 10, 20, 0, 0, time.UTC)

	assertNoActionOrNone := func(t *testing.T, label string, lines []string) {
		t.Helper()
		joined := strings.Join(lines, "\n")
		for _, forbidden := range []string{"  none", "  merge ", "  question "} {
			if strings.Contains(joined, forbidden) {
				t.Fatalf("%s: unexpected %q in pending section:\n%s", label, forbidden, joined)
			}
		}
	}

	// 1. Held only (round.hold, no state/closed) -> paused line.
	fHeld := setupOpenPending(t)
	fHeld.appendEvent("2026-12-14T10:05:00.000Z", "assistant", "round.hold", nil, map[string]any{}, "")
	before := snapshotTree(t, fHeld.dir)
	opts := testOpts(now)
	opts.Audience = "assistant"
	_, out := renderText(t, fHeld.dir, opts)
	lines, ok := extractSection(out, "== Pending for assistant")
	if !ok || len(lines) != 1 || lines[0] != "  round paused: no action needed while held" {
		t.Fatalf("held round pending lines = %+v, want paused line", lines)
	}
	assertNoActionOrNone(t, "held", lines)
	if !reflect.DeepEqual(before, snapshotTree(t, fHeld.dir)) {
		t.Fatal("held round read mutated factory folder")
	}

	// 2. Closed via round.closed event -> closed line.
	fClosedEv := setupOpenPending(t)
	fClosedEv.appendEvent("2026-12-14T10:05:00.000Z", "assistant", "round.closed", nil, map[string]any{}, "")
	before = snapshotTree(t, fClosedEv.dir)
	_, out = renderText(t, fClosedEv.dir, opts)
	lines, ok = extractSection(out, "== Pending for assistant")
	if !ok || len(lines) != 1 || lines[0] != "  round closed: no action needed" {
		t.Fatalf("closed-event pending lines = %+v, want [  round closed: no action needed]", lines)
	}
	assertNoActionOrNone(t, "round.closed", lines)
	if !reflect.DeepEqual(before, snapshotTree(t, fClosedEv.dir)) {
		t.Fatal("closed-event read mutated factory folder")
	}

	// 3. Closed via regular file state/closed on open log -> closed line.
	fClosedFile := setupOpenPending(t)
	if err := os.WriteFile(filepath.Join(fClosedFile.dir, "state", "closed"), []byte("2026-12-14\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before = snapshotTree(t, fClosedFile.dir)
	_, out = renderText(t, fClosedFile.dir, opts)
	lines, ok = extractSection(out, "== Pending for assistant")
	if !ok || len(lines) != 1 || lines[0] != "  round closed: no action needed" {
		t.Fatalf("state/closed pending lines = %+v, want [  round closed: no action needed]", lines)
	}
	assertNoActionOrNone(t, "state/closed", lines)
	if !reflect.DeepEqual(before, snapshotTree(t, fClosedFile.dir)) {
		t.Fatal("state/closed read mutated factory folder")
	}

	// 4. Both round.hold and regular file state/closed -> closed takes precedence over held.
	fBoth := setupOpenPending(t)
	fBoth.appendEvent("2026-12-14T10:05:00.000Z", "assistant", "round.hold", nil, map[string]any{}, "")
	if err := os.WriteFile(filepath.Join(fBoth.dir, "state", "closed"), []byte("2026-12-14\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before = snapshotTree(t, fBoth.dir)
	_, out = renderText(t, fBoth.dir, opts)
	lines, ok = extractSection(out, "== Pending for assistant")
	if !ok || len(lines) != 1 || lines[0] != "  round closed: no action needed" {
		t.Fatalf("held+state/closed pending lines = %+v, want [  round closed: no action needed]", lines)
	}
	assertNoActionOrNone(t, "held+state/closed", lines)
	if !reflect.DeepEqual(before, snapshotTree(t, fBoth.dir)) {
		t.Fatal("held+state/closed read mutated factory folder")
	}

	// 5. Directory state/closed is NOT a regular file and must NOT suppress open pending entries.
	fDir := setupOpenPending(t)
	if err := os.Mkdir(filepath.Join(fDir.dir, "state", "closed"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, out = renderText(t, fDir.dir, opts)
	lines, _ = extractSection(out, "== Pending for assistant")
	if !strings.Contains(strings.Join(lines, "\n"), "  merge A app") {
		t.Fatalf("directory state/closed wrongly suppressed pending entries:\n%s", strings.Join(lines, "\n"))
	}
}

func TestStatus_R4_AC14_PendingPostResumeAges(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\n")
	f.openLog("2026-12-14T10:00:00.000Z", "wf-r11")
	f.addItem("2026-12-14T10:01:00.000Z", "A", "Item A", "feature", "feat-a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"},
		map[string]any{"repo": "api", "path": "wt/api/a", "branch": "a", "base": "origin/main"},
	)

	// Pre-resume merge (10:05 -> 99 min at 11:44) and pre-resume blocking assistant Q1 (10:06 -> 98 min at 11:44).
	seqApp := f.appendEvent("2026-12-14T10:05:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "app", "branch": "a", "commit": "1111111", "against": "aaaaaaa",
	}, "")
	f.appendEvent("2026-12-14T10:06:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 1, "audience": "assistant", "blocking": true, "question": "Pre-resume question?",
	}, "")

	// 90-minute hold from 10:10 to 11:40.
	f.appendEvent("2026-12-14T10:10:00.000Z", "assistant", "round.hold", nil, map[string]any{}, "")
	f.appendEvent("2026-12-14T11:40:00.000Z", "assistant", "round.resume", nil, map[string]any{}, "")

	// Post-resume Q2 at exact round.resume (11:40 -> 4 min single age, no since resume).
	f.appendEvent("2026-12-14T11:40:00.000Z", "t-orch", "question.asked", nil, map[string]any{
		"number": 2, "audience": "assistant", "blocking": true, "question": "Exact resume question?",
	}, "")
	// Post-resume merge A/api at resume + 1 min (11:41 -> 3 min single age).
	seqApi := f.appendEvent("2026-12-14T11:41:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "api", "branch": "a", "commit": "2222222", "against": "bbbbbbb",
	}, "")
	// Post-resume Q3 at resume + 1 min (11:41 -> 3 min single age).
	f.appendEvent("2026-12-14T11:41:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 3, "audience": "assistant", "blocking": true, "question": "After resume question?",
	}, "")

	// Read 4 minutes after resume (11:44Z -> 12:44 UTC+1).
	opts := testOpts(time.Date(2026, 12, 14, 11, 44, 0, 0, time.UTC))
	opts.Audience = "assistant"
	_, out := renderText(t, f.dir, opts)

	lines, ok := extractSection(out, "== Pending for assistant")
	if !ok {
		t.Fatalf("missing pending section:\n%s", out)
	}
	want := []string{
		"  merge A app",
		"    #" + itoa64(seqApp) + " 2026-12-14 11:05, 99 min (4 min since resume)",
		"    recheck 1111111 against aaaaaaa",
		"  merge A api",
		"    #" + itoa64(seqApi) + " 2026-12-14 12:41, 3 min, recheck 2222222 against bbbbbbb",
		"  question 1 (A), 2026-12-14 11:06, 98 min (4 min since resume)",
		"  question 2, 2026-12-14 12:40, 4 min",
		"  question 3 (A), 2026-12-14 12:41, 3 min",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("post-resume pending lines =\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}

	// Future event timestamps must clamp waiting age to 0 min (never negative).
	nowClamp := time.Date(2026, 12, 14, 11, 44, 0, 0, time.UTC)
	if got := waitingMinutes(nowClamp, nowClamp.Add(5*time.Minute)); got != 0 { // clock-bound
		t.Fatalf("waitingMinutes(future) = %d, want 0", got)
	}
}

func TestStatus_R4_AC15_PendingOmittedDefaultAndOperator(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\tpi\n")
	f.openLog("2026-12-14T10:00:00.000Z", "wf-r11")
	f.addItem("2026-12-14T10:01:00.000Z", "A", "Item A", "feature", "feat-a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"},
	)
	f.appendEvent("2026-12-14T10:02:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "app", "branch": "a", "commit": "1111111", "against": "aaaaaaa",
	}, "")
	f.appendEvent("2026-12-14T10:03:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 1, "audience": "assistant", "blocking": true, "question": "Proceed?",
	}, "")

	for _, aud := range []string{"", "operator"} {
		opts := testOpts(time.Date(2026, 12, 14, 10, 15, 0, 0, time.UTC))
		opts.Audience = aud
		res, out := renderText(t, f.dir, opts)
		if res.Pending != nil {
			t.Fatalf("Audience=%q: expected nil Pending, got %+v", aud, res.Pending)
		}
		if strings.Contains(out, "Pending for assistant") || strings.Contains(out, "recheck 1111111") {
			t.Fatalf("Audience=%q: output must omit pending section:\n%s", aud, out)
		}
	}
}

func TestStatus_R4_AC16_Pending80ColumnsLongNames(t *testing.T) {
	// Case (a): 20-char item + 60-char repo -> combined "  merge <20> <60>" = 89 > 80,
	// separate "  merge <20>" = 28 <= 80 and "    repo <60>" = 69 <= 80, zero ellipsis.
	item20 := strings.Repeat("I", 20)
	repo60 := strings.Repeat("r", 60)

	fA := newFactory(t, "t-orch\torchestrator\tpi\n")
	fA.openLog("2026-12-14T10:00:00.000Z", "wf-r11")
	fA.addItem("2026-12-14T10:01:00.000Z", item20, "Separate lines", "feature", "feat-sep",
		map[string]any{"repo": repo60, "path": "wt/" + repo60 + "/a", "branch": "a", "base": "origin/main"},
	)
	seqA := fA.appendEvent("2026-12-14T10:05:00.000Z", "t-orch", "merge.requested", strPtr(item20), map[string]any{
		"repo": repo60, "branch": "a", "commit": "1234567abcdef", "against": "fedcba9876543",
	}, "")

	optsA := testOpts(time.Date(2026, 12, 14, 10, 20, 0, 0, time.UTC))
	optsA.Audience = "assistant"
	_, outA := renderText(t, fA.dir, optsA)
	linesA, ok := extractSection(outA, "== Pending for assistant")
	if !ok {
		t.Fatalf("case (a): missing pending section:\n%s", outA)
	}
	for _, line := range linesA {
		if n := utf8.RuneCountInString(line); n > 80 {
			t.Fatalf("case (a): line exceeds 80 runes (%d): %q", n, line)
		}
	}
	joinedA := strings.Join(linesA, "\n")
	if strings.Contains(joinedA, "…") {
		t.Fatalf("case (a): unexpected ellipsis when each name fits on its own line:\n%s", joinedA)
	}
	wantA := []string{
		"  merge " + item20,
		"    repo " + repo60,
		"    #" + itoa64(seqA) + " 2026-12-14 11:05, 15 min, recheck 1234567 against fedcba9",
	}
	if !reflect.DeepEqual(linesA, wantA) {
		t.Fatalf("case (a) lines =\n%s\nwant:\n%s", joinedA, strings.Join(wantA, "\n"))
	}

	// Case (b): 64-char item + 90-char repo + pre-resume age + item-scoped blocking assistant question.
	item64 := "item-" + strings.Repeat("x", 59)
	repo90 := "repo-" + strings.Repeat("y", 85)
	if len(item64) != 64 || len(repo90) != 90 {
		t.Fatalf("bad lengths: item=%d repo=%d", len(item64), len(repo90))
	}

	fB := newFactory(t, "t-orch\torchestrator\tpi\n")
	fB.openLog("2026-12-14T10:00:00.000Z", "wf-r11")
	fB.addItem("2026-12-14T10:01:00.000Z", item64, "Overlong names", "feature", "feat-long",
		map[string]any{"repo": repo90, "path": "wt/long/b", "branch": "b", "base": "origin/main"},
	)
	seqB := fB.appendEvent("2026-12-14T10:05:00.000Z", "t-orch", "merge.requested", strPtr(item64), map[string]any{
		"repo": repo90, "branch": "b", "commit": "abcdef1234567", "against": "7654321fedcba",
	}, "")
	fB.appendEvent("2026-12-14T10:06:00.000Z", "t-orch", "question.asked", strPtr(item64), map[string]any{
		"number": 1, "audience": "assistant", "blocking": true, "question": "Long item question?",
	}, "")
	fB.appendEvent("2026-12-14T10:10:00.000Z", "assistant", "round.hold", nil, map[string]any{}, "")
	fB.appendEvent("2026-12-14T11:40:00.000Z", "assistant", "round.resume", nil, map[string]any{}, "")

	optsB := testOpts(time.Date(2026, 12, 14, 11, 44, 0, 0, time.UTC))
	optsB.Audience = "assistant"
	resB, outB := renderText(t, fB.dir, optsB)
	if len(resB.Data.Attention) != 0 {
		t.Fatalf("case (b): unexpected attention (log errors?): %v", resB.Data.Attention)
	}
	linesB, ok := extractSection(outB, "== Pending for assistant")
	if !ok {
		t.Fatalf("case (b): missing pending section:\n%s", outB)
	}
	for _, line := range append([]string{"== Pending for assistant"}, linesB...) {
		if n := utf8.RuneCountInString(line); n > 80 {
			t.Fatalf("case (b): line exceeds 80 runes (%d): %q", n, line)
		}
	}
	joinedB := strings.Join(linesB, "\n")
	wantCutRepo := "    repo " + repo90[:70] + "…"
	for _, must := range []string{
		"  merge " + item64,
		wantCutRepo,
		"#" + itoa64(seqB),
		"2026-12-14 11:05",
		"99 min (4 min since resume)",
		"recheck abcdef1 against 7654321",
		"  question 1 (" + item64 + ")",
		"    2026-12-14 11:06, 98 min (4 min since resume)",
	} {
		if !strings.Contains(joinedB, must) {
			t.Fatalf("case (b): missing %q in:\n%s", must, joinedB)
		}
	}

	// Case (c): 3-digit question number with 64-char item ID ("  question 100 (<64 chars>)" = 81 runes > 80)
	// wraps to "  question 100" + "    item <item>" keeping every line <= 80 runes.
	var bufC bytes.Buffer
	if err := formatPendingAssistant(&bufC, &PendingAssistant{
		State: "open",
		Questions: []PendingQuestion{{
			Number:  100,
			Item:    item64,
			AskedAt: "2026-12-14 11:06",
			AgeMin:  14,
		}},
	}); err != nil {
		t.Fatalf("case (c) formatPendingAssistant: %v", err)
	}
	linesC, ok := extractSection(bufC.String(), "== Pending for assistant")
	if !ok {
		t.Fatalf("case (c): missing pending section:\n%s", bufC.String())
	}
	for _, line := range append([]string{"== Pending for assistant"}, linesC...) {
		if n := utf8.RuneCountInString(line); n > 80 {
			t.Fatalf("case (c): line exceeds 80 runes (%d): %q", n, line)
		}
	}
	wantC := []string{
		"  question 100",
		"    item " + item64,
		"    2026-12-14 11:06, 14 min",
	}
	if !reflect.DeepEqual(linesC, wantC) {
		t.Fatalf("case (c) lines =\n%s\nwant:\n%s", strings.Join(linesC, "\n"), strings.Join(wantC, "\n"))
	}
}

func TestStatus_R4_AC17_PendingEmptyOpenState(t *testing.T) {
	// 1. Empty open round with no events.jsonl.
	fEmpty := newFactory(t, "t-orch\torchestrator\tpi\n")
	opts := testOpts(time.Date(2026, 12, 14, 10, 15, 0, 0, time.UTC))
	opts.Audience = "assistant"
	_, out := renderText(t, fEmpty.dir, opts)
	lines, ok := extractSection(out, "== Pending for assistant")
	if !ok || !reflect.DeepEqual(lines, []string{"  none"}) {
		t.Fatalf("empty round pending lines = %+v, want [  none]", lines)
	}

	// 2. Open round where all merges are done and blocking assistant Q is answered,
	// while non-blocking assistant Q and blocking operator Q remain open.
	fDone := newFactory(t, "t-orch\torchestrator\tpi\n")
	fDone.openLog("2026-12-14T10:00:00.000Z", "wf-r11")
	fDone.addItem("2026-12-14T10:01:00.000Z", "A", "Item A", "feature", "feat-a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"},
	)
	fDone.appendEvent("2026-12-14T10:02:00.000Z", "t-orch", "merge.requested", strPtr("A"), map[string]any{
		"repo": "app", "branch": "a", "commit": "1111111", "against": "aaaaaaa",
	}, "")
	fDone.appendEvent("2026-12-14T10:03:00.000Z", "assistant", "merge.done", strPtr("A"), map[string]any{
		"repo": "app", "commit": "2222222", "tree": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "as_predicted": true,
	}, "")
	fDone.appendEvent("2026-12-14T10:04:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 1, "audience": "assistant", "blocking": true, "question": "Done?",
	}, "")
	fDone.appendEvent("2026-12-14T10:05:00.000Z", "assistant", "question.answered", nil, map[string]any{
		"number": 1, "answer": "yes", "by": "assistant",
	}, "")
	fDone.appendEvent("2026-12-14T10:06:00.000Z", "t-orch", "question.asked", nil, map[string]any{
		"number": 2, "audience": "assistant", "blocking": false, "question": "Non-blocking?", "default": "ok",
	}, "")
	fDone.appendEvent("2026-12-14T10:07:00.000Z", "t-orch", "question.asked", strPtr("A"), map[string]any{
		"number": 3, "audience": "operator", "blocking": true, "question": "Operator only?",
	}, "")

	_, out = renderText(t, fDone.dir, opts)
	lines, ok = extractSection(out, "== Pending for assistant")
	if !ok || !reflect.DeepEqual(lines, []string{"  none"}) {
		t.Fatalf("all-clear round pending lines = %+v, want [  none]", lines)
	}
}

func itoa64(n int64) string {
	return strconv.FormatInt(n, 10)
}
