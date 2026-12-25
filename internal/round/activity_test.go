package round

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

var activityStart = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

// activityLog is a log written by hand, with its events at minutes after
// activityStart.
type activityLog struct {
	t      *testing.T
	events []board.Event
}

func newActivityLog(t *testing.T, items ...string) *activityLog {
	l := &activityLog{t: t}
	l.put(0, "log.opened", "", map[string]any{"format": 1, "round": "demo", "version": "0.10.0"})
	for _, id := range items {
		l.put(0, "item.added", id, map[string]any{"title": id, "kind": "maintenance", "source": "plan",
			"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/" + id, "branch": id, "base": "origin/main"}}})
	}
	return l
}

func (l *activityLog) put(minute int, typ, item string, data map[string]any, ref ...int64) int64 {
	l.t.Helper()
	at := activityStart.Add(time.Duration(minute) * time.Minute).Format("2006-01-02T15:04:05.000Z") // clock-bound
	return l.putAt(at, typ, item, data, ref...)
}

func (l *activityLog) putAt(at, typ, item string, data map[string]any, ref ...int64) int64 {
	l.t.Helper()
	if data == nil {
		data = map[string]any{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		l.t.Fatal(err)
	}
	e := board.Event{Seq: int64(len(l.events) + 1), At: at, Actor: "wf-orch", Type: typ, Data: raw, Text: "fixture"}
	if item != "" {
		e.Item = &item
	}
	if len(ref) > 0 {
		e.Ref = &ref[0]
	}
	l.events = append(l.events, e)
	if _, err := board.Fold(l.events); err != nil {
		l.t.Fatalf("the log is not valid: %v", err)
	}
	return e.Seq
}

func (l *activityLog) assign(minute int, item, step string, on ...string) {
	l.t.Helper()
	data := map[string]any{"to": "wf-impl", "step": step}
	if len(on) > 0 {
		data["on"] = on[0]
	}
	l.put(minute, "item.assigned", item, data)
}

func (l *activityLog) block(minute int, item, step string) {
	l.t.Helper()
	l.put(minute, "step.blocked", item, map[string]any{"step": step, "reason": "x"})
}

func (l *activityLog) done(minute int, item, step string) {
	l.t.Helper()
	l.put(minute, "step.done", item, map[string]any{"step": step})
}

func (l *activityLog) review(minute int, item string, round int, on string) {
	l.t.Helper()
	l.put(minute, "review.round", item, map[string]any{"round": round, "on": on,
		"commits": map[string]string{"app": "1111111"}, "findings": []any{},
		"counts": map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0}})
}

func (l *activityLog) activities() []Activity {
	l.t.Helper()
	state, err := board.Fold(l.events)
	if err != nil {
		l.t.Fatal(err)
	}
	return Activities(l.events, state)
}

// want compares the activities, each written with its times at the minute.
func (l *activityLog) want(minute int, want ...string) {
	l.t.Helper()
	now := activityStart.Add(time.Duration(minute) * time.Minute) // clock-bound
	var got []string
	for _, a := range l.activities() {
		line := a.Item + " " + a.Step
		if a.On != "" {
			line += " " + a.On
		}
		switch {
		case a.Open && a.Stopped != "":
			line += " " + a.Stopped
		case a.Open:
			line += " open"
		case a.Closed:
			line += " closed"
		default:
			line += " ended"
		}
		if times, ok := a.Times(now); ok {
			line += fmt.Sprintf(" %v-%v=%v", times.Elapsed, times.Wait, times.Net)
		} else {
			line += " unknown"
		}
		got = append(got, line)
	}
	if !slices.Equal(got, want) {
		l.t.Errorf("activities:\n%q\nwant:\n%q", got, want)
	}
}

func TestProgressActivities(t *testing.T) {
	t.Run("the same step again, another step and another subject", func(t *testing.T) {
		l := newActivityLog(t, "a", "b")
		l.assign(0, "a", "design")
		l.put(5, "item.assigned", "a", map[string]any{"to": "wf-spec", "step": "design"}) // another holder
		l.assign(10, "a", "tasks")                                                        // replaces it
		l.done(30, "a", "tasks")
		l.assign(30, "a", "round0", "requirements")
		l.assign(40, "a", "round0", "design") // another subject replaces
		l.assign(45, "a", "round0", "design") // the same goes on
		l.assign(50, "a", "design", "tasks")  // what another step reads is not part of it
		l.assign(55, "a", "design", "code")
		l.assign(60, "b", "review", "code")
		l.review(70, "b", 1, "code")
		l.want(100,
			"a design ended 10m0s-0s=10m0s",
			"a tasks closed 20m0s-0s=20m0s",
			"a round0 requirements ended 10m0s-0s=10m0s",
			"a round0 design ended 10m0s-0s=10m0s",
			"a design open 50m0s-0s=50m0s",
			"b review code closed 10m0s-0s=10m0s")
	})

	t.Run("stops and holds", func(t *testing.T) {
		l := newActivityLog(t, "a", "b", "c", "d")
		// A stop inside a hold.
		l.assign(0, "a", "design")
		l.put(10, "round.hold", "", nil)
		l.block(20, "a", "design")
		l.assign(25, "a", "design")
		l.put(40, "round.resume", "", nil)
		l.done(60, "a", "design")
		// A hold inside a stop.
		l.assign(60, "b", "design")
		l.block(70, "b", "design")
		l.put(80, "round.hold", "", nil)
		l.put(90, "round.resume", "", nil)
		l.assign(100, "b", "design")
		l.done(110, "b", "design")
		// A stop that a closing ends, after a second block that starts nothing.
		l.assign(110, "c", "design")
		l.block(120, "c", "design")
		l.block(125, "c", "design")
		l.done(130, "c", "design")
		// A drop, of a paused step.
		l.assign(140, "d", "design")
		l.put(150, "step.paused", "d", map[string]any{"step": "design"})
		decision := l.put(160, "decision", "d", map[string]any{"decision": "drop", "by": "assistant"})
		l.put(160, "item.dropped", "d", nil, decision)
		l.want(500,
			"a design closed 1h0m0s-30m0s=30m0s",
			"b design closed 50m0s-30m0s=20m0s",
			"c design closed 20m0s-10m0s=10m0s",
			"d design ended 20m0s-10m0s=10m0s")
	})

	t.Run("open ones", func(t *testing.T) {
		l := newActivityLog(t, "a", "b")
		l.assign(0, "a", "design")
		l.block(10, "a", "design")
		l.assign(0+20, "b", "design")
		l.put(30, "round.hold", "", nil)
		l.want(60, "a design blocked 1h0m0s-50m0s=10m0s", "b design open 40m0s-30m0s=10m0s")
		// A time after the reading counts as zero.
		l.want(5, "a design blocked 5m0s-0s=5m0s", "b design open 0s-0s=0s")
	})

	t.Run("the steps of the round", func(t *testing.T) {
		l := newActivityLog(t, "a")
		l.assign(0, "", "integration")
		l.assign(0, "", "test")
		l.assign(5, "a", "review", "code")
		l.review(10, "a", 1, "code") // of an item: the integration stays open
		l.want(20, " integration open 20m0s-0s=20m0s", " test open 20m0s-0s=20m0s", "a review code closed 5m0s-0s=5m0s")
		l.review(30, "", 1, "code") // without an item it ends integration
		l.want(40, " integration closed 30m0s-0s=30m0s", " test open 40m0s-0s=40m0s", "a review code closed 5m0s-0s=5m0s")
		l.put(40, "round.hold", "", nil)
		l.put(50, "round.closed", "", nil)
		l.want(90, " integration closed 30m0s-0s=30m0s", " test open 1h30m0s-10m0s=1h20m0s", "a review code closed 5m0s-0s=5m0s")
	})

	// The form of the log lets a month 13 through. It stands after every time
	// that can be read, so these events are the last ones.
	t.Run("a time that cannot be read", func(t *testing.T) {
		const bad = "2026-13-01T10:00:00.000Z"
		l := newActivityLog(t, "a", "b", "c", "d")
		l.assign(0, "a", "design")
		l.done(10, "a", "design")
		l.assign(10, "b", "design")
		l.assign(20, "c", "design")
		l.putAt(bad, "step.blocked", "b", map[string]any{"step": "design", "reason": "x"})
		l.putAt(bad, "step.done", "c", map[string]any{"step": "design"})
		l.putAt(bad, "item.assigned", "d", map[string]any{"to": "wf-impl", "step": "design"})
		l.want(60, "a design closed 10m0s-0s=10m0s", "b design blocked unknown", "c design closed unknown",
			"d design open unknown")
	})
}

func TestProgressRemaining(t *testing.T) {
	minutes := func(found ...int) []time.Duration {
		out := make([]time.Duration, len(found))
		for i, m := range found {
			out[i] = time.Duration(m) * time.Minute // clock-bound
		}
		return out
	}
	ten := 10 * time.Minute // clock-bound
	for _, c := range []struct {
		name    string
		net     time.Duration
		earlier []time.Duration
		want    Estimate
	}{
		{"the first example", ten, minutes(8, 12, 20, 30, 50), Estimate{Closed: 5, Longer: 4, Low: 2, Mid: 15, High: 40}},
		{"the second example", ten + 2*time.Minute, minutes(50, 30, 20, 12, 8), // clock-bound
			Estimate{Closed: 5, Longer: 3, Low: 8, Mid: 18, High: 38}},
		{"a middle that is not whole", ten, minutes(8, 12, 21, 30, 50), Estimate{Closed: 5, Longer: 4, Low: 2, Mid: 15, High: 40}},
		{"an equal net time is not longer", ten, minutes(10, 10, 10), Estimate{Closed: 3}},
		{"nor are 50 seconds more", ten, []time.Duration{ten + 50*time.Second, ten + 50*time.Second, ten + 50*time.Second}, // clock-bound
			Estimate{Closed: 3}},
		{"whole minutes on both sides", ten + 50*time.Second, minutes(11, 11, 11), // clock-bound
			Estimate{Closed: 3, Longer: 3, Low: 1, Mid: 1, High: 1}},
		{"three longer", ten, minutes(11, 13, 19), Estimate{Closed: 3, Longer: 3, Low: 1, Mid: 3, High: 9}},
		{"two longer", ten, minutes(1, 11, 13), Estimate{Closed: 3, Longer: 2}},
		{"none closed", ten, nil, Estimate{}},
	} {
		if got := Remaining(c.net, c.earlier); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}
