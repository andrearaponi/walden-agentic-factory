package watch_test

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/wait"
	"github.com/andrearaponi/walden-agentic-factory/internal/watch"
)

func TestResumeRequiresOpenRound(t *testing.T) {
	before := watch.Resume{Resumed: 2, Floor: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)}
	now := time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC)
	for _, status := range []string{"held", "closed"} {
		// The round resumed, then stopped again before the consumer read the log.
		r := before
		if advanced := r.Advance(&board.State{Status: status}, 5, now); advanced || r != before {
			t.Errorf("%s: advanced=%t, got %+v, want unchanged %+v", status, advanced, r, before)
		}
	}
}

// Start both consumers from their own on-disk format, not a value generated
// by the current encoder. Only wait has already reported assignment 3.
func TestIndependentWatchHistory(t *testing.T) {
	const actor = `{"version":1,"agents":{"worker":{"observation":{"launch":"one","status":"done","turn":1,"occurrence":1},"spell":{"steps":{"3":"2026-01-01T10:00:00Z"},"reported":{"3":true},"no_wait":"0001-01-01T00:00:00Z","no_wait_reported":false}}},"questions":{},"resumed":2,"floor":"2026-01-01T10:00:00Z"}`
	const service = `{"version":2,"agents":{"worker":{"observation":{"launch":"one","status":"done","turn":1,"occurrence":1},"spell":{"steps":{"3":"2026-01-01T10:00:00Z"},"reported":{}}}},"questions":[],"merges":[],"resumed":2,"floor":"2026-01-01T10:00:00Z"}`
	w, err := wait.ReadWatch([]byte(actor))
	if err != nil {
		t.Fatal(err)
	}
	s, err := serve.ReadWatchState([]byte(service))
	if err != nil {
		t.Fatal(err)
	}
	if data, err := json.Marshal(w); err != nil || string(data) != actor {
		t.Fatalf("wait format: %s (%v)", data, err)
	}
	data, err := serve.MarshalWatchState(s)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, data) != nil || compact.String() != service {
		t.Fatalf("serve format: %s (%v)", data, err)
	}

	state := &board.State{Status: "open",
		Items:      []*board.Item{{ID: "A", Track: board.Track{Step: &board.Step{Seq: 4, Step: "fixes", Holder: "worker", Status: "working"}}}},
		RoundSteps: map[string]*board.Track{"test": {Step: &board.Step{Seq: 3, Step: "test", Holder: "worker", Status: "working"}}},
	}
	m := herdr.Member{Presence: herdr.Live, LaunchID: "one", Status: "idle", Turn: 1}
	w.ObserveMember("worker", m)
	s.ObserveMember("worker", m)
	wc := wait.Config{Role: wait.Orchestrator, Watched: []string{"worker"}, Stall: 20 * time.Minute} // clock-bound
	sc := serve.WatchThresholds{Stall: 45 * time.Minute}                                             // clock-bound
	at := func(min int) time.Time { return time.Date(2026, 1, 1, 10, min, 0, 0, time.UTC) }
	if reports, next := w.Due(state, wc, nil, at(5)); len(reports) != 0 || !next.Equal(at(25)) {
		t.Fatalf("wait before resume: %v, next %v", reports, next)
	}
	if alerts, next := s.Due(state, nil, sc, at(5)); len(alerts) != 0 || !next.Equal(at(45)) {
		t.Fatalf("serve before resume: %v, next %v", alerts, next)
	}
	for _, minute := range []int{10, 15} { // The second read must not move the floor.
		w.Log(state, 6, at(minute))
		s.Log(state, 6, at(minute))
	}
	reports, next := w.Due(state, wc, nil, at(30))
	if len(reports) != 1 || reports[0].Scope != "A" || !next.IsZero() {
		t.Fatalf("wait after resume: %v, next %v", reports, next)
	}
	w.Made(reports)
	if alerts, next := s.Due(state, nil, sc, at(54)); len(alerts) != 0 || !next.Equal(at(55)) {
		t.Fatalf("serve before threshold: %v, next %v", alerts, next)
	}
	if alerts, next := s.Due(state, nil, sc, at(55)); len(alerts) != 2 || alerts[0].Scope != "test" || alerts[1].Scope != "A" || !next.IsZero() {
		t.Fatalf("serve at threshold: %v, next %v", alerts, next)
	}
}
