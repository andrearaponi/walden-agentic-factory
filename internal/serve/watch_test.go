package serve_test

import (
	"encoding/json"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
)

type eventBuilder struct {
	t      *testing.T
	events []board.Event
	seq    int64
}

func newEventBuilder(t *testing.T, at time.Time) *eventBuilder {
	t.Helper()
	b := &eventBuilder{t: t}
	b.add(at, "assistant", "log.opened", "", map[string]any{
		"format": 1, "round": "wf-test", "version": "0.6.0",
	})
	return b
}

func (b *eventBuilder) add(at time.Time, actor, typ, item string, data map[string]any) int64 {
	b.t.Helper()
	b.seq++
	raw, err := json.Marshal(data)
	if err != nil {
		b.t.Fatalf("marshal event data: %v", err)
	}
	var itemPtr *string
	if item != "" {
		cp := item
		itemPtr = &cp
	}
	b.events = append(b.events, board.Event{
		Seq:   b.seq,
		At:    at.UTC().Format("2006-01-02T15:04:05.000Z"),
		Actor: actor,
		Type:  typ,
		Item:  itemPtr,
		Data:  raw,
	})
	return b.seq
}

func (b *eventBuilder) addItem(at time.Time, id, repo string) int64 {
	return b.add(at, "wf-orchestrator", "item.added", id, map[string]any{
		"title": "item " + id,
		"kind":  "feature",
		"worktrees": []map[string]any{
			{"repo": repo, "path": "wt/" + repo + "/" + id, "branch": id, "base": "origin/main"},
		},
		"source": "plan",
	})
}

func (b *eventBuilder) addItemRepos(at time.Time, id string, repos ...string) int64 {
	wts := make([]map[string]any, 0, len(repos))
	for _, r := range repos {
		wts = append(wts, map[string]any{
			"repo": r, "path": "wt/" + r + "/" + id, "branch": id, "base": "origin/main",
		})
	}
	return b.add(at, "wf-orchestrator", "item.added", id, map[string]any{
		"title":     "item " + id,
		"kind":      "feature",
		"worktrees": wts,
		"source":    "plan",
	})
}

func (b *eventBuilder) assign(at time.Time, item, to, step string) int64 {
	return b.add(at, "wf-orchestrator", "item.assigned", item, map[string]any{
		"to": to, "step": step,
	})
}

func (b *eventBuilder) stepDone(at time.Time, actor, item, step string) int64 {
	return b.add(at, actor, "step.done", item, map[string]any{"step": step})
}

func (b *eventBuilder) stepBlocked(at time.Time, actor, item, step, reason string) int64 {
	return b.add(at, actor, "step.blocked", item, map[string]any{"step": step, "reason": reason})
}

func (b *eventBuilder) stepPaused(at time.Time, actor, item, step string) int64 {
	return b.add(at, actor, "step.paused", item, map[string]any{"step": step})
}

func (b *eventBuilder) dropItem(at time.Time, item string) int64 {
	decSeq := b.add(at, "assistant", "decision", item, map[string]any{
		"decision": "drop " + item,
		"by":       "operator",
	})
	b.seq++
	raw, err := json.Marshal(map[string]any{})
	if err != nil {
		b.t.Fatalf("marshal event data: %v", err)
	}
	cpItem := item
	cpRef := decSeq
	b.events = append(b.events, board.Event{
		Seq:   b.seq,
		At:    at.UTC().Format("2006-01-02T15:04:05.000Z"),
		Actor: "wf-orchestrator",
		Type:  "item.dropped",
		Item:  &cpItem,
		Ref:   &cpRef,
		Data:  raw,
	})
	return b.seq
}

func (b *eventBuilder) askQuestion(at time.Time, num int, item, audience string, blocking bool) int64 {
	return b.add(at, "wf-orchestrator", "question.asked", item, map[string]any{
		"audience": audience,
		"blocking": blocking,
		"question": "q" + strconv.Itoa(num),
		"number":   num,
	})
}

func (b *eventBuilder) answerQuestion(at time.Time, num int, by string) int64 {
	return b.add(at, "assistant", "question.answered", "", map[string]any{
		"number": num,
		"answer": "ok",
		"by":     by,
	})
}

func (b *eventBuilder) mergeRequested(at time.Time, item, repo, commit, against string) int64 {
	return b.add(at, "wf-orchestrator", "merge.requested", item, map[string]any{
		"repo": repo, "branch": item, "commit": commit, "against": against,
	})
}

func (b *eventBuilder) mergeDone(at time.Time, item, repo, commit string) int64 {
	return b.add(at, "assistant", "merge.done", item, map[string]any{
		"repo": repo, "commit": commit, "tree": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "as_predicted": true,
	})
}

func (b *eventBuilder) hold(at time.Time) int64 {
	return b.add(at, "assistant", "round.hold", "", map[string]any{})
}

func (b *eventBuilder) resume(at time.Time) int64 {
	return b.add(at, "assistant", "round.resume", "", map[string]any{})
}

func (b *eventBuilder) closeRound(at time.Time) int64 {
	return b.add(at, "assistant", "round.closed", "", map[string]any{})
}

func (b *eventBuilder) signal(at time.Time, fact string) int64 {
	return b.add(at, "wf-orchestrator", "signal", "", map[string]any{
		"fact": fact, "source": "test",
	})
}

func (b *eventBuilder) fold() (*board.State, []board.Event) {
	b.t.Helper()
	st, err := board.Fold(b.events)
	if err != nil {
		b.t.Fatalf("board.Fold: %v", err)
	}
	return st, append([]board.Event(nil), b.events...)
}

func (b *eventBuilder) writeLog(factoryDir string) {
	b.t.Helper()
	logPath := filepath.Join(factoryDir, "board", "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		b.t.Fatal(err)
	}
	var raw []byte
	for _, e := range b.events {
		line, err := json.Marshal(e)
		if err != nil {
			b.t.Fatalf("marshal event: %v", err)
		}
		raw = append(raw, line...)
		raw = append(raw, '\n')
	}
	if err := os.WriteFile(logPath, raw, 0o644); err != nil {
		b.t.Fatal(err)
	}
}

var defaultThresholds = serve.WatchThresholds{
	Stall:       45 * time.Minute, // clock-bound
	QuestionAge: 30 * time.Minute, // clock-bound
	MergeAge:    30 * time.Minute, // clock-bound
}

func TestServeLock_R1_AC3_StalePIDOverwritten(t *testing.T) {
	t.Parallel()

	factoryDir := t.TempDir()
	stateDir := filepath.Join(factoryDir, "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pidPath := filepath.Join(stateDir, "serve.pid")
	if err := os.WriteFile(pidPath, []byte("999999\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	lk, err := serve.AcquireLock(factoryDir)
	if err != nil {
		t.Fatalf("AcquireLock with stale PID failed: %v", err)
	}
	if got := serve.ReadServePID(stateDir); got != os.Getpid() {
		lk.Release()
		t.Fatalf("serve.pid=%d, want current PID %d", got, os.Getpid())
	}

	lk.Release()
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("serve.pid should be removed after Release, stat err=%v", err)
	}

	// Finding 1.5: Release must NOT remove state/serve.pid if another PID now owns it.
	lk2, err := serve.AcquireLock(factoryDir)
	if err != nil {
		t.Fatalf("second AcquireLock failed: %v", err)
	}
	if err := os.WriteFile(pidPath, []byte("777777\n"), 0o644); err != nil {
		lk2.Release()
		t.Fatal(err)
	}
	lk2.Release()
	if got := serve.ReadServePID(stateDir); got != 777777 {
		t.Fatalf("Release deleted foreign serve.pid: got %d, want 777777", got)
	}
}

func TestServeWatch_R3_AC2_NonStalledAgentsProduceNoAlert(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "A", "walden-factory")
	eb.addItem(t0, "B", "walden-factory")
	eb.addItem(t0, "C", "walden-factory")
	eb.assign(t0, "A", "wf-spec", "design")
	eb.assign(t0, "B", "wf-spec", "tasks")
	eb.assign(t0, "C", "wf-rev", "review")
	eb.stepBlocked(t0.Add(time.Minute), "wf-spec", "A", "design", "waiting") // clock-bound
	eb.stepPaused(t0.Add(time.Minute), "wf-spec", "B", "tasks")              // clock-bound
	st, evs := eb.fold()

	w := serve.NewWatchState()
	// wf-impl free with no open step; wf-spec free with blocked + paused steps; wf-rev non-free statuses.
	w.ObserveMember("wf-impl", herdr.Member{LaunchID: "wf-impl", Presence: herdr.Live, Status: "idle", StatusMS: uint64(1)})
	w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(2)})

	for i, status := range []string{"working", "blocked", "unknown", "gone"} {
		presence := herdr.Live
		if status == "gone" {
			presence = herdr.Absent
		}
		w.ObserveMember("wf-rev", herdr.Member{LaunchID: "wf-rev", Presence: presence, Status: status, StatusMS: uint64(10 + i)})
		due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(90*time.Minute)) // clock-bound
		if len(due) != 0 {
			t.Fatalf("status=%s produced unexpected alerts: %+v", status, due)
		}
	}
}

func TestServeWatch_R3_AC3_AllSixMidSpellResets(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)

	// 1. working for 1m at minute 40 then idle -> 0 at 45m, notifies at 41+45=86m.
	t.Run("working_then_idle", func(t *testing.T) {
		t.Parallel()
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		st, evs := eb.fold()

		w := serve.NewWatchState()
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(1)})
		if due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0); len(due) != 0 {
			t.Fatalf("unexpected alert at t0: %+v", due)
		}
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "working", StatusMS: uint64(2)})
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(3)})
		if due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(41*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert at 41m: %+v", due)
		}
		if due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(45*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert at 45m: %+v", due)
		}
		if due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(85*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert at 85m: %+v", due)
		}
		due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(86*time.Minute)) // clock-bound
		if len(due) != 1 || due[0].Agent != "wf-spec" {
			t.Fatalf("expected 1 alert at 86m, got %+v", due)
		}
	})

	// 2. unknown at minute 40 then idle -> resets spell.
	t.Run("unknown_then_idle", func(t *testing.T) {
		t.Parallel()
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		st, evs := eb.fold()

		w := serve.NewWatchState()
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(1)})
		w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0)
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "unknown", StatusMS: uint64(2)})
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(3)})
		w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(40*time.Minute))                               // clock-bound
		if due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(45*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert at 45m: %+v", due)
		}
		due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(85*time.Minute)) // clock-bound
		if len(due) != 1 {
			t.Fatalf("expected 1 alert at 85m, got %+v", due)
		}
	})

	// 3. step.done at minute 40 -> 0 alerts at 45m and 90m.
	t.Run("step_done", func(t *testing.T) {
		t.Parallel()
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		st1, evs1 := eb.fold()

		w := serve.NewWatchState()
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(1)})
		w.Due(st1, serve.OpenMerges(evs1, st1), defaultThresholds, t0)

		eb.stepDone(t0.Add(40*time.Minute), "wf-spec", "A", "design") // clock-bound
		st2, evs2 := eb.fold()
		if due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(45*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert after step.done: %+v", due)
		}
	})

	// 4. step.blocked at minute 40 (prunes step start), then reassigned at 41m -> 0 at 45m, fires at 86m.
	t.Run("step_blocked", func(t *testing.T) {
		t.Parallel()
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		st1, evs1 := eb.fold()

		w := serve.NewWatchState()
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(1)})
		w.Due(st1, serve.OpenMerges(evs1, st1), defaultThresholds, t0)

		eb.stepBlocked(t0.Add(40*time.Minute), "wf-spec", "A", "design", "spec gap") // clock-bound
		st2, evs2 := eb.fold()
		if due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(40*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert when blocked: %+v", due)
		}
		if due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(45*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert at 45m while blocked: %+v", due)
		}
		// Even if the same step seq returned to working later, its pruned start restarts cleanly.
		st2.Items[0].Step.Status = "working"
		if due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(45*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("pruned blocked step must restart measure at 45m, got %+v", due)
		}
		due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(90*time.Minute)) // clock-bound
		if len(due) != 1 {
			t.Fatalf("expected 1 alert at 90m after restart, got %+v", due)
		}
	})

	// 5. step.paused at minute 40 -> pruned and restarted.
	t.Run("step_paused", func(t *testing.T) {
		t.Parallel()
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		st1, evs1 := eb.fold()

		w := serve.NewWatchState()
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(1)})
		w.Due(st1, serve.OpenMerges(evs1, st1), defaultThresholds, t0)

		eb.stepPaused(t0.Add(40*time.Minute), "wf-spec", "A", "design") // clock-bound
		st2, evs2 := eb.fold()
		if due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(40*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert when paused: %+v", due)
		}
		if due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(45*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert at 45m while paused: %+v", due)
		}
		st2.Items[0].Step.Status = "working"
		if due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(45*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("pruned paused step must restart measure at 45m, got %+v", due)
		}
		due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(90*time.Minute)) // clock-bound
		if len(due) != 1 {
			t.Fatalf("expected 1 alert at 90m, got %+v", due)
		}
	})

	// 6. item.assigned reassignment to another agent at 40m (and reassigned back at 41m).
	t.Run("reassignment", func(t *testing.T) {
		t.Parallel()
		eb := newEventBuilder(t, t0)
		eb.addItem(t0, "A", "walden-factory")
		eb.assign(t0, "A", "wf-spec", "design")
		st1, evs1 := eb.fold()

		w := serve.NewWatchState()
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(1)})
		w.Due(st1, serve.OpenMerges(evs1, st1), defaultThresholds, t0)

		eb.assign(t0.Add(40*time.Minute), "A", "wf-spec2", "design") // clock-bound
		st2, evs2 := eb.fold()
		if due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(40*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert after reassignment away: %+v", due)
		}
		eb.assign(t0.Add(41*time.Minute), "A", "wf-spec", "design") // clock-bound
		st3, evs3 := eb.fold()
		w.Due(st3, serve.OpenMerges(evs3, st3), defaultThresholds, t0.Add(41*time.Minute))                               // clock-bound
		if due, _ := w.Due(st3, serve.OpenMerges(evs3, st3), defaultThresholds, t0.Add(45*time.Minute)); len(due) != 0 { // clock-bound
			t.Fatalf("unexpected alert at 45m after reassignment back: %+v", due)
		}
		due, _ := w.Due(st3, serve.OpenMerges(evs3, st3), defaultThresholds, t0.Add(86*time.Minute)) // clock-bound
		if len(due) != 1 || due[0].Scope != "A" || due[0].Step != "design" {
			t.Fatalf("expected 1 alert at 86m, got %+v", due)
		}
	})
}

func TestServeWatch_R3_AC6_MultipleOpenStepsTrackedIndependently(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 11, 20, 30, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "B", "walden-factory")
	eb.addItem(t0, "C", "walden-factory")
	eb.assign(t0, "B", "wf-spec2", "design")
	eb.assign(t0.Add(10*time.Minute), "C", "wf-spec2", "requirements") // clock-bound
	st, evs := eb.fold()

	w := serve.NewWatchState()
	w.ObserveMember("wf-spec2", herdr.Member{LaunchID: "wf-spec2", Presence: herdr.Live, Status: "idle", StatusMS: uint64(5)})
	w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(10*time.Minute)) // clock-bound

	due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(55*time.Minute)) // clock-bound
	if len(due) != 2 {
		t.Fatalf("expected 2 independent stall alerts, got %+v", due)
	}
	if due[0].Scope != "B" || due[0].Step != "design" || due[1].Scope != "C" || due[1].Step != "requirements" {
		t.Fatalf("unexpected alert pair: %+v", due)
	}
}

func TestServeWatch_R3_AC11_HeldAndClosedRoundSuppressStall(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	for _, kind := range []string{"held", "closed"} {
		kind := kind
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			eb := newEventBuilder(t, t0)
			eb.addItem(t0, "A", "walden-factory")
			eb.assign(t0, "A", "wf-spec", "design")
			if kind == "held" {
				eb.hold(t0.Add(time.Minute)) // clock-bound
			} else {
				eb.closeRound(t0.Add(time.Minute)) // clock-bound
			}
			st, evs := eb.fold()

			w := serve.NewWatchState()
			w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(1)})
			due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(90*time.Minute)) // clock-bound
			if len(due) != 0 {
				t.Fatalf("%s round must suppress stall alerts, got %+v", kind, due)
			}
		})
	}
}

func TestServeWatch_R3_AC12_RoundResumeRestartsStallMeasure(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "A", "walden-factory")
	eb.assign(t0, "A", "wf-spec", "design")
	stOpen1, evsOpen1 := eb.fold()

	w := serve.NewWatchState()
	w.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(1)})
	w.Due(stOpen1, serve.OpenMerges(evsOpen1, stOpen1), defaultThresholds, t0)

	eb.hold(t0.Add(5 * time.Minute))    // clock-bound
	eb.resume(t0.Add(95 * time.Minute)) // clock-bound
	stResumed, evsResumed := eb.fold()

	resumeObserved := t0.Add(95 * time.Minute) // clock-bound
	w.Log(stResumed, serve.LastResumeSeq(evsResumed), resumeObserved)

	if due, _ := w.Due(stResumed, serve.OpenMerges(evsResumed, stResumed), defaultThresholds, resumeObserved); len(due) != 0 {
		t.Fatalf("unexpected alert immediately at resume: %+v", due)
	}
	if due, _ := w.Due(stResumed, serve.OpenMerges(evsResumed, stResumed), defaultThresholds, resumeObserved.Add(44*time.Minute)); len(due) != 0 { // clock-bound
		t.Fatalf("unexpected alert at resume+44m: %+v", due)
	}

	// Persist and reload across restart: Floor must NOT shift forward on re-reading the same resume seq.
	raw, err := serve.MarshalWatchState(w)
	if err != nil {
		t.Fatal(err)
	}
	w2, err := serve.ReadWatchState(raw)
	if err != nil {
		t.Fatal(err)
	}
	w2.ObserveMember("wf-spec", herdr.Member{LaunchID: "wf-spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(1)})
	w2.Log(stResumed, serve.LastResumeSeq(evsResumed), resumeObserved.Add(45*time.Minute))                                      // clock-bound
	due, _ := w2.Due(stResumed, serve.OpenMerges(evsResumed, stResumed), defaultThresholds, resumeObserved.Add(45*time.Minute)) // clock-bound
	if len(due) != 1 || due[0].Kind != serve.AlertStall || due[0].Minutes != 45 {
		t.Fatalf("expected stall alert at resume+45m after restart, got %+v", due)
	}
}

func TestServeWatch_R4_AC2_NonBlockingAndAnsweredQuestionsNoAlert(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "A", "walden-factory")
	eb.askQuestion(t0, 1, "A", "operator", false)
	eb.askQuestion(t0, 2, "A", "operator", true)
	eb.answerQuestion(t0.Add(20*time.Minute), 2, "operator") // clock-bound
	st, evs := eb.fold()

	w := serve.NewWatchState()
	due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(90*time.Minute)) // clock-bound
	if len(due) != 0 {
		t.Fatalf("non-blocking and answered questions must produce 0 alerts, got %+v", due)
	}
}

func TestServeWatch_R4_AC5_ClosedMergeRequestsNoAlert(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	sha1 := "1111111"
	sha2 := "2222222"
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "A", "walden-factory")
	eb.addItem(t0, "B", "walden-factory")
	eb.addItem(t0, "C", "walden-factory")
	eb.mergeRequested(t0, "A", "walden-factory", sha1, sha2)
	eb.mergeRequested(t0, "B", "walden-factory", sha1, sha2)
	eb.mergeRequested(t0, "C", "walden-factory", sha1, sha2)

	eb.mergeDone(t0.Add(10*time.Minute), "A", "walden-factory", sha1) // clock-bound
	eb.assign(t0.Add(10*time.Minute), "B", "wf-impl", "fixes")        // clock-bound
	eb.dropItem(t0.Add(10*time.Minute), "C")                          // clock-bound
	st, evs := eb.fold()

	open := serve.OpenMerges(evs, st)
	if len(open) != 0 {
		t.Fatalf("expected 0 open merges, got %+v", open)
	}
	w := serve.NewWatchState()
	due, _ := w.Due(st, open, defaultThresholds, t0.Add(90*time.Minute)) // clock-bound
	if len(due) != 0 {
		t.Fatalf("expected 0 alerts for closed merge requests, got %+v", due)
	}
}

func TestServeWatch_R4_AC7_ReassignedThenNewMergeRequestRenotifies(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	sha1 := "1111111"
	sha2 := "2222222"
	sha3 := "3333333"
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "B", "walden-factory")
	seq1 := eb.mergeRequested(t0, "B", "walden-factory", sha1, sha2)
	st1, evs1 := eb.fold()

	w := serve.NewWatchState()
	due1, _ := w.Due(st1, serve.OpenMerges(evs1, st1), defaultThresholds, t0.Add(30*time.Minute)) // clock-bound
	if len(due1) != 1 || due1[0].Seq != seq1 {
		t.Fatalf("expected first merge alert seq=%d, got %+v", seq1, due1)
	}
	w.MarkNotified(due1[0])

	// Reassign B, then issue a brand new merge.requested -> must be treated as a new open merge request.
	eb.assign(t0.Add(40*time.Minute), "B", "wf-impl", "fixes")                           // clock-bound
	eb.stepDone(t0.Add(45*time.Minute), "wf-impl", "B", "fixes")                         // clock-bound
	seq2 := eb.mergeRequested(t0.Add(50*time.Minute), "B", "walden-factory", sha3, sha2) // clock-bound
	st2, evs2 := eb.fold()

	if due, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(79*time.Minute)); len(due) != 0 { // clock-bound
		t.Fatalf("unexpected early alert at +29m: %+v", due)
	}
	due2, _ := w.Due(st2, serve.OpenMerges(evs2, st2), defaultThresholds, t0.Add(80*time.Minute)) // clock-bound
	if len(due2) != 1 || due2[0].Kind != serve.AlertMerge || due2[0].Item != "B" || due2[0].Repo != "walden-factory" || due2[0].Seq != seq2 {
		t.Fatalf("expected new merge alert seq=%d, got %+v", seq2, due2)
	}
}

func TestServeWatch_R4_AC9_HeldAndClosedRoundSuppressQuestionAndMerge(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	for _, kind := range []string{"held", "closed"} {
		kind := kind
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			eb := newEventBuilder(t, t0)
			eb.addItem(t0, "B", "walden-factory")
			eb.askQuestion(t0, 1, "B", "operator", true)
			eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
			if kind == "held" {
				eb.hold(t0.Add(5 * time.Minute)) // clock-bound
			} else {
				eb.closeRound(t0.Add(5 * time.Minute)) // clock-bound
			}
			st, evs := eb.fold()

			w := serve.NewWatchState()
			due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, t0.Add(90*time.Minute)) // clock-bound
			if len(due) != 0 {
				t.Fatalf("%s round must suppress question and merge alerts, got %+v", kind, due)
			}
		})
	}
}

func TestServeWatch_R4_AC10_RoundResumeRestartsQuestionAndMergeMeasures(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItem(t0, "B", "walden-factory")
	eb.askQuestion(t0, 1, "B", "operator", true)
	eb.mergeRequested(t0, "B", "walden-factory", "1111111", "2222222")
	eb.hold(t0.Add(5 * time.Minute))    // clock-bound
	eb.resume(t0.Add(95 * time.Minute)) // clock-bound
	st, evs := eb.fold()

	resumeObserved := t0.Add(95 * time.Minute) // clock-bound
	w := serve.NewWatchState()
	w.Log(st, serve.LastResumeSeq(evs), resumeObserved)

	if due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, resumeObserved); len(due) != 0 {
		t.Fatalf("unexpected alerts at resume+0m: %+v", due)
	}
	if due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, resumeObserved.Add(29*time.Minute)); len(due) != 0 { // clock-bound
		t.Fatalf("unexpected alerts at resume+29m: %+v", due)
	}
	due, _ := w.Due(st, serve.OpenMerges(evs, st), defaultThresholds, resumeObserved.Add(30*time.Minute)) // clock-bound
	if len(due) != 2 || due[0].Kind != serve.AlertQuestion || due[1].Kind != serve.AlertMerge {
		t.Fatalf("expected 1 question + 1 merge alert at resume+30m, got %+v", due)
	}
}

func TestStatus_C6_ServeOpenMergesDelegation(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	eb := newEventBuilder(t, t0)
	eb.addItemRepos(t0, "A", "app", "api")
	eb.addItemRepos(t0, "B", "web")
	eb.addItemRepos(t0, "C", "cli")

	checkParity := func(label string) ([]round.OpenMerge, []serve.OpenMerge) {
		t.Helper()
		st, evs := eb.fold()
		rGot := round.OpenMerges(evs, st)
		sGot := serve.OpenMerges(evs, st)
		if len(rGot) != len(sGot) {
			t.Fatalf("%s: len mismatch round=%d serve=%d", label, len(rGot), len(sGot))
		}
		for i := range rGot {
			if sGot[i].Item != rGot[i].Item ||
				sGot[i].Repo != rGot[i].Repo ||
				sGot[i].FirstRequestSeq != rGot[i].FirstRequestSeq ||
				!sGot[i].At.Equal(rGot[i].At) {
				t.Fatalf("%s[%d]: serve=%+v != round=%+v", label, i, sGot[i], rGot[i])
			}
		}
		return rGot, sGot
	}

	// Open requests with refresh, plus round-step assignment that preserves item merges.
	eb.mergeRequested(t0.Add(1*time.Minute), "A", "app", "1111111", "aaaaaaa") // clock-bound
	eb.mergeRequested(t0.Add(2*time.Minute), "A", "api", "2222222", "aaaaaaa") // clock-bound
	eb.mergeRequested(t0.Add(3*time.Minute), "A", "app", "3333333", "bbbbbbb") // clock-bound
	eb.mergeRequested(t0.Add(4*time.Minute), "B", "web", "4444444", "aaaaaaa") // clock-bound
	eb.mergeRequested(t0.Add(5*time.Minute), "C", "cli", "5555555", "aaaaaaa") // clock-bound
	eb.assign(t0.Add(6*time.Minute), "", "wf-rev", "integration")              // clock-bound
	rGot, _ := checkParity("initial_refresh_and_round_step")
	if len(rGot) != 4 || rGot[0].Commit != "3333333" || rGot[0].Against != "bbbbbbb" {
		t.Fatalf("unexpected initial merges: %+v", rGot)
	}

	// Complete A/app, reassign B + re-request B/web, drop C.
	eb.mergeDone(t0.Add(10*time.Minute), "A", "app", "6666666")                 // clock-bound
	eb.assign(t0.Add(11*time.Minute), "B", "wf-impl", "fixes")                  // clock-bound
	eb.stepDone(t0.Add(12*time.Minute), "wf-impl", "B", "fixes")                // clock-bound
	eb.mergeRequested(t0.Add(13*time.Minute), "B", "web", "7777777", "ccccccc") // clock-bound
	eb.dropItem(t0.Add(14*time.Minute), "C")                                    // clock-bound
	rGot, sGot := checkParity("done_reassign_drop")
	if len(rGot) != 2 || rGot[0].Item != "A" || rGot[0].Repo != "api" || rGot[1].Item != "B" || rGot[1].Repo != "web" {
		t.Fatalf("unexpected merges after done/reassign/drop: %+v", rGot)
	}

	// WatchState.Due deduplication stays intact with delegated serve.OpenMerges.
	st, _ := eb.fold()
	w := serve.NewWatchState()
	due1, _ := w.Due(st, sGot, defaultThresholds, t0.Add(43*time.Minute)) // clock-bound
	if len(due1) != 2 {
		t.Fatalf("expected 2 due merge alerts at +43m, got %+v", due1)
	}
	for _, a := range due1 {
		w.MarkNotified(a)
	}
	due2, _ := w.Due(st, sGot, defaultThresholds, t0.Add(60*time.Minute)) // clock-bound
	if len(due2) != 0 {
		t.Fatalf("expected 0 duplicate alerts after MarkNotified, got %+v", due2)
	}
}
