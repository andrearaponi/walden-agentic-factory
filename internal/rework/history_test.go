package rework

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("parse time %q: %v", s, err)
	}
	return ts.UTC()
}

func timePtr(ts time.Time) *time.Time {
	cp := ts.UTC()
	return &cp
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRework_R1_AC4_HistoryCorruptAndCutEvents(t *testing.T) {
	t.Parallel()

	// Part 1: In-place corrupt line (seq == lineNumber, line 4 replaced with corrupt text) + trailing cut bytes without '\n'.
	inPlace := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"fx","source":"plan","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{corrupt json line at seq 4`,
		`{"seq":5,"at":"2026-12-13T10:02:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"implementation"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:03:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:04:00.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"r":"abc1234"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:05:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
	}, "\n") + "\n" + `{"seq":9,"at":"2026-12-13T10:06:00.000Z","actor":"impl1","type":"step.done"` // cut trailing bytes

	dir := t.TempDir()
	eventsPath := filepath.Join(dir, "board", "events.jsonl")
	writeFile(t, eventsPath, inPlace)
	beforeBytes, err := os.ReadFile(eventsPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeStat, err := os.Stat(eventsPath)
	if err != nil {
		t.Fatal(err)
	}

	h := ReadHistory(dir)
	ivs := h.Intervals("X")
	if len(ivs) != 3 {
		t.Fatalf("in-place corrupt: got %d intervals, want 3: %+v", len(ivs), ivs)
	}
	if ivs[0].Step != "implementation" || ivs[0].Category != CatFirstPass || ivs[0].End == nil || !ivs[0].End.Equal(mustTime(t, "2026-12-13T10:02:00.000Z")) {
		t.Fatalf("interval 0 mismatch: %+v", ivs[0])
	}
	if ivs[1].Step != "review" || ivs[1].Category != CatFirstPass || ivs[1].End == nil || !ivs[1].End.Equal(mustTime(t, "2026-12-13T10:04:00.000Z")) {
		t.Fatalf("interval 1 mismatch: %+v", ivs[1])
	}
	if ivs[2].Step != "fixes" || ivs[2].Category != CatFixesCodeReview || ivs[2].End != nil {
		t.Fatalf("interval 2 mismatch (cut step.done must be ignored leaving fixes open): %+v", ivs[2])
	}

	afterBytes, err := os.ReadFile(eventsPath)
	if err != nil {
		t.Fatal(err)
	}
	afterStat, err := os.Stat(eventsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeBytes, afterBytes) || !beforeStat.ModTime().Equal(afterStat.ModTime()) {
		t.Fatalf("ReadHistory modified board/events.jsonl")
	}

	// Part 2: Inserted corrupt line AND forward-jumped invalid event (seq 99 -> prevSeq must restore so valid seq 4..5 apply).
	inserted := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`not even json`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"fx","source":"plan","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":99,"at":"2026-12-13T10:00:02.000Z","actor":"orch","type":"step.done","item":"MISSING","ref":null,"data":{"step":"implementation"},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:02:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"implementation"},"text":""}`,
	}, "\n") + "\n" + `{"truncated`
	hIns := FoldHistory([]byte(inserted))
	ivsIns := hIns.Intervals("X")
	if len(ivsIns) != 1 || ivsIns[0].Step != "implementation" || ivsIns[0].Category != CatFirstPass || ivsIns[0].End == nil {
		t.Fatalf("inserted corrupt line: got %+v, want 1 closed implementation interval", ivsIns)
	}

	// Part 3: Unreadable board/events.jsonl directory (works under UID 0 too) and 0o000 file when non-root.
	dirIsDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirIsDir, "board", "events.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	if hDir := ReadHistory(dirIsDir); len(hDir.Intervals("X")) != 0 {
		t.Fatalf("directory events.jsonl: expected empty history, got %+v", hDir.Intervals("X"))
	}

	if os.Geteuid() != 0 {
		dirPerm := t.TempDir()
		p := filepath.Join(dirPerm, "board", "events.jsonl")
		writeFile(t, p, inPlace)
		if err := os.Chmod(p, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
		if hPerm := ReadHistory(dirPerm); len(hPerm.Intervals("X")) != 0 {
			t.Fatalf("0o000 events.jsonl: expected empty history, got %+v", hPerm.Intervals("X"))
		}
	}
}

func TestRework_R2_AC1_StepIntervalBoundaries(t *testing.T) {
	t.Parallel()

	log := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"fx","source":"plan","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"fy","source":"plan","worktrees":[{"repo":"r","path":"wt/r/y","branch":"y","base":"main"}]},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:02:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"implementation"},"text":""}`,
		// Gap between 10:02:00 and 10:03:00
		`{"seq":6,"at":"2026-12-13T10:03:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:04:00.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"r":"abc1234"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"fix"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		// fixes opened, then superseded by another item.assigned without step.done (half-open)
		`{"seq":8,"at":"2026-12-13T10:05:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
		`{"seq":9,"at":"2026-12-13T10:06:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl2","step":"fixes"},"text":""}`,
		// decision + item.dropped closes impl2's fixes inclusively
		`{"seq":10,"at":"2026-12-13T10:06:30.000Z","actor":"assistant","type":"decision","item":"X","ref":null,"data":{"decision":"drop X","by":"operator"},"text":""}`,
		`{"seq":11,"at":"2026-12-13T10:07:00.000Z","actor":"orch","type":"item.dropped","item":"X","ref":10,"data":{},"text":""}`,
		// Y has an open step at EOF, with a step.blocked event that must leave the interval open.
		`{"seq":12,"at":"2026-12-13T10:08:00.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{"seq":13,"at":"2026-12-13T10:09:00.000Z","actor":"impl1","type":"step.blocked","item":"Y","ref":null,"data":{"step":"implementation","reason":"waiting on spec"},"text":""}`,
	}, "\n") + "\n"

	h := FoldHistory([]byte(log))

	ivsX := h.Intervals("X")
	if len(ivsX) != 4 {
		t.Fatalf("X intervals = %d, want 4: %+v", len(ivsX), ivsX)
	}

	// Interval 0: implementation [10:01:00, 10:02:00] inclusive
	if ivsX[0].Step != "implementation" || ivsX[0].Holder != "impl1" || ivsX[0].Category != CatFirstPass ||
		!ivsX[0].Start.Equal(mustTime(t, "2026-12-13T10:01:00.000Z")) ||
		ivsX[0].End == nil || !ivsX[0].End.Equal(mustTime(t, "2026-12-13T10:02:00.000Z")) || ivsX[0].EndExclusive {
		t.Fatalf("X[0] mismatch: %+v", ivsX[0])
	}

	// Interval 1: review [10:03:00, 10:04:00] inclusive
	if ivsX[1].Step != "review" || ivsX[1].Holder != "rev1" || ivsX[1].Category != CatFirstPass ||
		!ivsX[1].Start.Equal(mustTime(t, "2026-12-13T10:03:00.000Z")) ||
		ivsX[1].End == nil || !ivsX[1].End.Equal(mustTime(t, "2026-12-13T10:04:00.000Z")) || ivsX[1].EndExclusive {
		t.Fatalf("X[1] mismatch: %+v", ivsX[1])
	}

	// Interval 2: fixes [10:05:00, 10:06:00) half-open (superseded by seq 9)
	if ivsX[2].Step != "fixes" || ivsX[2].Holder != "impl1" || ivsX[2].Category != CatFixesCodeReview ||
		!ivsX[2].Start.Equal(mustTime(t, "2026-12-13T10:05:00.000Z")) ||
		ivsX[2].End == nil || !ivsX[2].End.Equal(mustTime(t, "2026-12-13T10:06:00.000Z")) || !ivsX[2].EndExclusive {
		t.Fatalf("X[2] mismatch: %+v", ivsX[2])
	}

	// Interval 3: fixes [10:06:00, 10:07:00] inclusive (closed by item.dropped)
	if ivsX[3].Step != "fixes" || ivsX[3].Holder != "impl2" || ivsX[3].Category != CatFixesCodeReview ||
		!ivsX[3].Start.Equal(mustTime(t, "2026-12-13T10:06:00.000Z")) ||
		ivsX[3].End == nil || !ivsX[3].End.Equal(mustTime(t, "2026-12-13T10:07:00.000Z")) || ivsX[3].EndExclusive {
		t.Fatalf("X[3] mismatch: %+v", ivsX[3])
	}

	// Gap timestamp 10:02:30 falls outside every interval of X.
	gapTime := mustTime(t, "2026-12-13T10:02:30.000Z")
	for i, iv := range ivsX {
		if iv.Contains(gapTime) {
			t.Fatalf("gap timestamp %s unexpectedly contained in X[%d]: %+v", gapTime, i, iv)
		}
	}

	// Y: open-ended at EOF [10:08:00, nil)
	ivsY := h.Intervals("Y")
	if len(ivsY) != 1 || ivsY[0].Step != "implementation" || ivsY[0].Holder != "impl1" ||
		!ivsY[0].Start.Equal(mustTime(t, "2026-12-13T10:08:00.000Z")) || ivsY[0].End != nil {
		t.Fatalf("Y[0] mismatch: %+v", ivsY)
	}
	if !ivsY[0].Contains(mustTime(t, "2026-12-13T23:59:59.000Z")) {
		t.Fatalf("open-ended interval must contain timestamps after Start")
	}
}

func TestRework_R2_AC2_FixesClassification(t *testing.T) {
	t.Parallel()

	log := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"A","ref":null,"data":{"title":"Item A","kind":"feature","feature":"fa","source":"plan","worktrees":[{"repo":"r","path":"wt/r/a","branch":"a","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"orch","type":"item.added","item":"B","ref":null,"data":{"title":"Item B","kind":"feature","feature":"fb","source":"plan","worktrees":[{"repo":"r","path":"wt/r/b","branch":"b","base":"main"}]},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:00:03.000Z","actor":"orch","type":"item.added","item":"C","ref":null,"data":{"title":"Item C","kind":"feature","feature":"fc","source":"plan","worktrees":[{"repo":"r","path":"wt/r/c","branch":"c","base":"main"}]},"text":""}`,
		// A: round0 (round 0) -> fixes => fixes (round 0)
		`{"seq":5,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"A","ref":null,"data":{"to":"rev1","step":"round0","on":"design"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:02:00.000Z","actor":"rev1","type":"review.round","item":"A","ref":null,"data":{"round":0,"on":"design","commits":{"r":"aaa1111"},"findings":[{"id":"0.1","severity":"major","owner":"spec1","place":"design.md:1","title":"gap"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:03:00.000Z","actor":"orch","type":"item.assigned","item":"A","ref":null,"data":{"to":"spec1","step":"fixes"},"text":""}`,
		// B: review (round 1) -> fixes => fixes (code review)
		`{"seq":8,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"B","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{"seq":9,"at":"2026-12-13T10:05:00.000Z","actor":"rev1","type":"review.round","item":"B","ref":null,"data":{"round":1,"on":"code","commits":{"r":"bbb1111"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"b.go:1","title":"bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":10,"at":"2026-12-13T10:06:00.000Z","actor":"orch","type":"item.assigned","item":"B","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
		// C: fixes with no preceding review.round => (unclassified), and does NOT set pendingFollowUpReview so a following review stays first pass.
		`{"seq":11,"at":"2026-12-13T10:07:00.000Z","actor":"orch","type":"item.assigned","item":"C","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
		`{"seq":12,"at":"2026-12-13T10:07:30.000Z","actor":"impl1","type":"step.done","item":"C","ref":null,"data":{"step":"fixes"},"text":""}`,
		`{"seq":13,"at":"2026-12-13T10:08:00.000Z","actor":"orch","type":"item.assigned","item":"C","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
	}, "\n") + "\n"

	h := FoldHistory([]byte(log))

	ivsA := h.Intervals("A")
	if len(ivsA) != 2 || ivsA[1].Step != "fixes" || ivsA[1].Category != CatFixesRound0 {
		t.Fatalf("item A fixes = %+v, want %q", ivsA, CatFixesRound0)
	}
	ivsB := h.Intervals("B")
	if len(ivsB) != 2 || ivsB[1].Step != "fixes" || ivsB[1].Category != CatFixesCodeReview {
		t.Fatalf("item B fixes = %+v, want %q", ivsB, CatFixesCodeReview)
	}
	ivsC := h.Intervals("C")
	if len(ivsC) != 2 || ivsC[0].Step != "fixes" || ivsC[0].Category != CatUnclassified {
		t.Fatalf("item C pre-review fixes = %+v, want %q", ivsC, CatUnclassified)
	}
	if ivsC[1].Step != "review" || ivsC[1].Category != CatFirstPass {
		t.Fatalf("item C review after pre-review fixes = %+v, want %q", ivsC[1], CatFirstPass)
	}
}

func TestRework_R2_AC3_FollowUpReviewAcrossReassignment(t *testing.T) {
	t.Parallel()

	log := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"Z","ref":null,"data":{"title":"Item Z","kind":"feature","feature":"fz","source":"plan","worktrees":[{"repo":"r","path":"wt/r/z","branch":"z","base":"main"}]},"text":""}`,
		// Round 0 -> fixes -> follow-up round0
		`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"rev1","step":"round0","on":"design"},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:02:00.000Z","actor":"rev1","type":"review.round","item":"Z","ref":null,"data":{"round":0,"on":"design","commits":{"r":"aaa1111"},"findings":[{"id":"0.1","severity":"major","owner":"spec1","place":"d.md:1","title":"gap"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"spec1","step":"fixes"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:04:00.000Z","actor":"spec1","type":"step.done","item":"Z","ref":null,"data":{"step":"fixes"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:05:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"rev2","step":"round0","on":"design"},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:06:00.000Z","actor":"rev2","type":"review.round","item":"Z","ref":null,"data":{"round":0,"on":"design","commits":{"r":"aaa2222"},"findings":[],"closes":["0.1"],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
		// Code review round 1 -> fixes -> delta (paused & reassigned to rev2) -> closing review.round
		`{"seq":9,"at":"2026-12-13T10:07:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{"seq":10,"at":"2026-12-13T10:08:00.000Z","actor":"impl1","type":"step.done","item":"Z","ref":null,"data":{"step":"implementation"},"text":""}`,
		`{"seq":11,"at":"2026-12-13T10:09:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{"seq":12,"at":"2026-12-13T10:10:00.000Z","actor":"rev1","type":"review.round","item":"Z","ref":null,"data":{"round":1,"on":"code","commits":{"r":"bbb1111"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"z.go:1","title":"bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":13,"at":"2026-12-13T10:11:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
		`{"seq":14,"at":"2026-12-13T10:12:00.000Z","actor":"impl1","type":"step.done","item":"Z","ref":null,"data":{"step":"fixes"},"text":""}`,
		`{"seq":15,"at":"2026-12-13T10:13:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"rev1","step":"delta","on":"code"},"text":""}`,
		`{"seq":16,"at":"2026-12-13T10:14:00.000Z","actor":"rev1","type":"step.paused","item":"Z","ref":null,"data":{"step":"delta"},"text":""}`,
		`{"seq":17,"at":"2026-12-13T10:15:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"rev2","step":"review","on":"code"},"text":""}`,
		`{"seq":18,"at":"2026-12-13T10:16:00.000Z","actor":"rev2","type":"review.round","item":"Z","ref":null,"data":{"round":2,"on":"code","commits":{"r":"bbb2222"},"findings":[],"closes":["1.1"],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
		// Clean delta immediately after closing review.round (no intervening forward step or fixes) must classify as first pass.
		`{"seq":19,"at":"2026-12-13T10:17:00.000Z","actor":"orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"rev2","step":"delta","on":"code"},"text":""}`,
	}, "\n") + "\n"

	h := FoldHistory([]byte(log))
	ivs := h.Intervals("Z")
	want := []struct {
		step   string
		holder string
		cat    Category
	}{
		{"round0", "rev1", CatFirstPass},
		{"fixes", "spec1", CatFixesRound0},
		{"round0", "rev2", CatFollowUpReview},
		{"implementation", "impl1", CatFirstPass},
		{"review", "rev1", CatFirstPass},
		{"fixes", "impl1", CatFixesCodeReview},
		{"delta", "rev1", CatFollowUpReview},
		{"review", "rev2", CatFollowUpReview},
		{"delta", "rev2", CatFirstPass},
	}
	if len(ivs) != len(want) {
		t.Fatalf("got %d intervals, want %d: %+v", len(ivs), len(want), ivs)
	}
	for i, w := range want {
		if ivs[i].Step != w.step || ivs[i].Holder != w.holder || ivs[i].Category != w.cat {
			t.Fatalf("interval[%d] = (%s, %s, %s), want (%s, %s, %s)",
				i, ivs[i].Step, ivs[i].Holder, ivs[i].Category, w.step, w.holder, w.cat)
		}
	}
	// Verify paused delta (interval 6) stayed open until superseded by seq 17 at 10:15:00 (half-open).
	if ivs[6].End == nil || !ivs[6].End.Equal(mustTime(t, "2026-12-13T10:15:00.000Z")) || !ivs[6].EndExclusive {
		t.Fatalf("paused delta interval should stay open until reassignment: %+v", ivs[6])
	}
}

func TestRework_R2_AC4_InitialReviewsAndCleanDeltaFirstPass(t *testing.T) {
	t.Parallel()

	log := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"fy","source":"plan","worktrees":[{"repo":"r","path":"wt/r/y","branch":"y","base":"main"}]},"text":""}`,
		// Initial round0 on design (clean) -> approval -> first round0 on tasks (clean) -> initial code review (clean) -> clean delta (no fixes)
		`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"rev1","step":"round0","on":"design"},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:02:00.000Z","actor":"rev1","type":"review.round","item":"Y","ref":null,"data":{"round":0,"on":"design","commits":{"r":"aaa1111"},"findings":[],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:02:30.000Z","actor":"spec1","type":"approval","item":"Y","ref":4,"data":{"feature":"fy","phase":"design","commits":{"r":"aaa1111"},"walden":"ok"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:03:00.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"rev1","step":"round0","on":"tasks"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:04:00.000Z","actor":"rev1","type":"review.round","item":"Y","ref":null,"data":{"round":0,"on":"tasks","commits":{"r":"aaa2222"},"findings":[],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:05:00.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{"seq":9,"at":"2026-12-13T10:06:00.000Z","actor":"rev1","type":"review.round","item":"Y","ref":null,"data":{"round":1,"on":"code","commits":{"r":"bbb1111"},"findings":[],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
		`{"seq":10,"at":"2026-12-13T10:07:00.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"rev1","step":"delta","on":"code"},"text":""}`,
		`{"seq":11,"at":"2026-12-13T10:08:00.000Z","actor":"rev1","type":"review.round","item":"Y","ref":null,"data":{"round":2,"delta":true,"on":"code","commits":{"r":"bbb2222"},"findings":[],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
	}, "\n") + "\n"

	h := FoldHistory([]byte(log))
	ivs := h.Intervals("Y")
	if len(ivs) != 4 {
		t.Fatalf("got %d intervals, want 4: %+v", len(ivs), ivs)
	}
	for i, iv := range ivs {
		if iv.Category != CatFirstPass {
			t.Fatalf("interval[%d] (%s) category = %q, want %q", i, iv.Step, iv.Category, CatFirstPass)
		}
	}
}

func TestRework_R2_AC5_ForwardStepsClearPendingFollowUp(t *testing.T) {
	t.Parallel()

	log := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"W","ref":null,"data":{"title":"Item W","kind":"feature","feature":"fw","source":"plan","worktrees":[{"repo":"r","path":"wt/r/w","branch":"w","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"W","ref":null,"data":{"to":"spec1","step":"preparation"},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:02:00.000Z","actor":"orch","type":"item.assigned","item":"W","ref":null,"data":{"to":"spec1","step":"reproduction"},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"orch","type":"item.assigned","item":"W","ref":null,"data":{"to":"spec1","step":"requirements"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"W","ref":null,"data":{"to":"spec1","step":"design"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:05:00.000Z","actor":"orch","type":"item.assigned","item":"W","ref":null,"data":{"to":"spec1","step":"tasks"},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:06:00.000Z","actor":"orch","type":"item.assigned","item":"W","ref":null,"data":{"to":"spec1","step":"spec"},"text":""}`,
		// Round 0 -> fixes (sets pendingFollowUpReview=true) -> advance directly to implementation (clears pendingFollowUpReview) -> initial code review must be first pass.
		`{"seq":9,"at":"2026-12-13T10:07:00.000Z","actor":"orch","type":"item.assigned","item":"W","ref":null,"data":{"to":"rev1","step":"round0","on":"tasks"},"text":""}`,
		`{"seq":10,"at":"2026-12-13T10:08:00.000Z","actor":"rev1","type":"review.round","item":"W","ref":null,"data":{"round":0,"on":"tasks","commits":{"r":"aaa1111"},"findings":[{"id":"0.1","severity":"minor","owner":"spec1","place":"t.md:1","title":"nit"}],"counts":{"blocker":0,"major":0,"minor":1,"nit":0}},"text":""}`,
		`{"seq":11,"at":"2026-12-13T10:09:00.000Z","actor":"orch","type":"item.assigned","item":"W","ref":null,"data":{"to":"spec1","step":"fixes"},"text":""}`,
		`{"seq":12,"at":"2026-12-13T10:10:00.000Z","actor":"spec1","type":"step.done","item":"W","ref":null,"data":{"step":"fixes"},"text":""}`,
		`{"seq":13,"at":"2026-12-13T10:11:00.000Z","actor":"orch","type":"item.assigned","item":"W","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{"seq":14,"at":"2026-12-13T10:12:00.000Z","actor":"impl1","type":"step.done","item":"W","ref":null,"data":{"step":"implementation"},"text":""}`,
		`{"seq":15,"at":"2026-12-13T10:13:00.000Z","actor":"orch","type":"item.assigned","item":"W","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
	}, "\n") + "\n"

	h := FoldHistory([]byte(log))
	ivs := h.Intervals("W")
	want := []struct {
		step string
		cat  Category
	}{
		{"preparation", CatFirstPass},
		{"reproduction", CatFirstPass},
		{"requirements", CatFirstPass},
		{"design", CatFirstPass},
		{"tasks", CatFirstPass},
		{"spec", CatFirstPass},
		{"round0", CatFirstPass},
		{"fixes", CatFixesRound0},
		{"implementation", CatFirstPass},
		{"review", CatFirstPass},
	}
	if len(ivs) != len(want) {
		t.Fatalf("got %d intervals, want %d: %+v", len(ivs), len(want), ivs)
	}
	for i, w := range want {
		if ivs[i].Step != w.step || ivs[i].Category != w.cat {
			t.Fatalf("interval[%d] = (%s, %s), want (%s, %s)", i, ivs[i].Step, ivs[i].Category, w.step, w.cat)
		}
	}
}

func TestRework_R2_AC6_HolderAndBoundaryMatch(t *testing.T) {
	t.Parallel()

	log := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"fx","source":"plan","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:02:00.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"r":"abc1234"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		// fixes [10:03:00, 10:04:00] closed by step.done, followed at identical millisecond 10:04:00 by implementation for same holder impl1
		`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:04:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"fixes"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		// Superseding assignment at 10:05:00 to impl2 (makes seq 7 half-open [10:04:00, 10:05:00))
		`{"seq":8,"at":"2026-12-13T10:05:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl2","step":"fixes"},"text":""}`,
	}, "\n") + "\n"

	h := FoldHistory([]byte(log))

	// At Start, interior, and inclusive End of fixes (seq 5..6):
	for _, ts := range []string{
		"2026-12-13T10:03:00.000Z",
		"2026-12-13T10:03:30.000Z",
		"2026-12-13T10:04:00.000Z", // identical-ms tie: matches interval 1 (fixes) in chronological seq order
	} {
		if got := h.Classify("X", "impl1", timePtr(mustTime(t, ts))); got != CatFixesCodeReview {
			t.Fatalf("Classify(X, impl1, %s) = %q, want %q", ts, got, CatFixesCodeReview)
		}
	}

	// Inside implementation (10:04:00.001..10:04:59.999) matches impl1 as first pass.
	if got := h.Classify("X", "impl1", timePtr(mustTime(t, "2026-12-13T10:04:30.000Z"))); got != CatFirstPass {
		t.Fatalf("Classify(X, impl1, 10:04:30) = %q, want %q", got, CatFirstPass)
	}

	// At superseding boundary 10:05:00: half-open [10:04:00, 10:05:00) excludes impl1 -> (unclassified); impl2 matches fixes (code review).
	boundary := timePtr(mustTime(t, "2026-12-13T10:05:00.000Z"))
	if got := h.Classify("X", "impl1", boundary); got != CatUnclassified {
		t.Fatalf("Classify(X, impl1, 10:05:00 half-open end) = %q, want %q", got, CatUnclassified)
	}
	if got := h.Classify("X", "impl2", boundary); got != CatFixesCodeReview {
		t.Fatalf("Classify(X, impl2, 10:05:00 superseding start) = %q, want %q", got, CatFixesCodeReview)
	}
}

func TestRework_R2_AC7_MismatchUnnamedGapMissingTimestampUnclassified(t *testing.T) {
	t.Parallel()

	log := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"fx","source":"plan","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:02:00.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"r":"abc1234"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:04:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"fixes"},"text":""}`,
		// Gap [10:04:00.001 .. 10:04:59.999]
		`{"seq":7,"at":"2026-12-13T10:05:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"delta","on":"code"},"text":""}`,
	}, "\n") + "\n"

	h := FoldHistory([]byte(log))
	insideFixes := timePtr(mustTime(t, "2026-12-13T10:03:30.000Z"))
	inGap := timePtr(mustTime(t, "2026-12-13T10:04:30.000Z"))

	// 1. Wrong holder during X's fixes
	if got := h.Classify("X", "orchestrator", insideFixes); got != CatUnclassified {
		t.Fatalf("wrong holder = %q, want %q", got, CatUnclassified)
	}
	// 2. Unnamed session during X's fixes
	if got := h.Classify("X", "", insideFixes); got != CatUnclassified {
		t.Fatalf("unnamed session = %q, want %q", got, CatUnclassified)
	}
	// 3. Assigned holder in gap after step.done
	if got := h.Classify("X", "impl1", inGap); got != CatUnclassified {
		t.Fatalf("gap after step.done = %q, want %q", got, CatUnclassified)
	}
	// 4. Assigned holder with nil timestamp
	if got := h.Classify("X", "impl1", nil); got != CatUnclassified {
		t.Fatalf("nil timestamp = %q, want %q", got, CatUnclassified)
	}
}

func TestRework_R2_AC8_PureRoundIsolation(t *testing.T) {
	t.Parallel()

	log := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"fx","source":"plan","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:02:00.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"r":"abc1234"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
		// Round steps (item: null) must not produce item intervals.
		`{"seq":6,"at":"2026-12-13T10:03:10.000Z","actor":"orch","type":"item.assigned","item":null,"ref":null,"data":{"to":"tester1","step":"test"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:03:20.000Z","actor":"orch","type":"item.assigned","item":null,"ref":null,"data":{"to":"impl1","step":"verify"},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:03:30.000Z","actor":"orch","type":"item.assigned","item":null,"ref":null,"data":{"to":"orch","step":"integration"},"text":""}`,
	}, "\n") + "\n"

	h := FoldHistory([]byte(log))
	if ivs := h.Intervals(""); len(ivs) != 0 {
		t.Fatalf("empty item should have 0 intervals, got %+v", ivs)
	}
	duringFixes := timePtr(mustTime(t, "2026-12-13T10:03:25.000Z"))
	for _, agent := range []string{"orch", "tester1", "impl1", ""} {
		if got := h.Classify("", agent, duringFixes); got != CatRound {
			t.Fatalf("Classify(\"\", %q, duringFixes) = %q, want %q", agent, got, CatRound)
		}
	}
	if got := h.Classify("", "orch", nil); got != CatRound {
		t.Fatalf("Classify(\"\", orch, nil) = %q, want %q", got, CatRound)
	}
}
