package wait

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func TestCoreWaitOccurrencesAndSpells(t *testing.T) {
	const worker = "wf-spec"
	s := holding("working")
	w, err := ReadWatch([]byte(`{"agents":{"wf-spec":{"last":"blocked","blocked":1}},"questions":{"3":true},"resumed":2,"floor":"2026-12-07T19:00:00Z"}`))
	if err != nil || len(w.Agents) != 0 || !w.Questions[3] || w.Resumed != 2 || !w.Floor.Equal(at(19, 0)) {
		t.Fatalf("old watch: %+v %v", w, err)
	}
	restart := func(t *testing.T) {
		t.Helper()
		data, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		w, err = ReadWatch(data)
		if err != nil || w.Version != 1 || !w.Questions[3] {
			t.Fatalf("persisted watch %s: %v", data, err)
		}
		if got := lines(w, s, orchestratorConfig, at(23, 0)); len(got) > 0 {
			t.Fatal("reported stale status", got)
		}
	}
	t.Run("ordered occurrences and snapshots", func(t *testing.T) {
		launch := round.Launch{ID: "launch", Phase: round.Ready, Address: "t1", PID: 40, CreatedMS: 1, Program: "/tools/pi"}
		reg := &round.Register{Root: "/round", CoreID: "one", RoundID: "round", Members: map[string]round.Launch{worker: launch}}
		term := herdr.Terminal{Address: "t1", Name: worker, CWD: "/round", Program: "/tools/pi", PID: 40, CreatedMS: 1, State: "live", Status: "blocked", StatusMS: 12, Labels: map[string]string{"factory.round": "round", "factory.launch": "launch"}}
		snap := herdr.Snapshot{Seq: 10, Terminals: []herdr.Terminal{term}}
		reducer, err := herdr.NewReducer("one", herdr.Filter{RoundID: "round"}, snap, reg)
		if err != nil {
			t.Fatal(err)
		}
		check := func(want string) {
			t.Helper()
			view, err := reducer.View(reg)
			if err != nil {
				t.Fatal(err)
			}
			w.ObserveMember(worker, view.Member(worker))
			got := lines(w, s, orchestratorConfig, at(20, 0))
			if want == "" && len(got) != 0 || want != "" && (len(got) != 1 || got[0] != "agent wf-spec: "+want) {
				t.Fatalf("reports: %q want %q", got, want)
			}
		}
		check("blocked")
		restart(t)
		check("")
		snap.Seq = 20
		for _, step := range []struct {
			seq                uint64
			kind, status, want string
		}{
			{20, "missed", "", ""}, {18, "status", "idle", ""}, {21, "status", "blocked", ""},
			{23, "status", "idle", ""}, {25, "status", "blocked", "blocked"},
			{26, "status", "error", "error"}, {27, "status", "error", ""},
			{28, "status", "working", ""}, {29, "status", "done", ""}, {30, "turn", "", ""},
			{31, "finished", "", "gone"}, {32, "removed", "", ""},
		} {
			e := herdr.Event{Seq: step.seq, Kind: step.kind, Address: "t1", Status: step.status, StatusMS: 12}
			if e.Kind == "missed" {
				e.Missed = &snap
			}
			if e.Kind == "turn" {
				e.Turn = 1
			}
			if _, err := reducer.Apply(e, reg); err != nil {
				t.Fatal(err)
			}
			check(step.want)
			if step.want != "" {
				restart(t)
				check("")
			}
		}
	})
	t.Run("one timer per assignment and spell", func(t *testing.T) {
		member := herdr.Member{Presence: herdr.Live, LaunchID: "next", Status: "done", Turn: 2, StatusMS: 5}
		check := func(now, timeDue time.Time, want int) {
			t.Helper()
			w.ObserveMember(worker, member)
			due, next := w.Due(s, orchestratorConfig, nil, now)
			if len(due) != want || !next.Equal(timeDue) {
				t.Fatalf("at %s: reports %+v next %v want %d at %v", now, due, next, want, timeDue)
			}
			w.Made(due)
		}
		none := time.Time{}
		check(at(20, 0), at(20, 20), 0)
		restart(t)
		member.Status, member.StatusMS = "idle", 6
		check(at(20, 12), at(20, 20), 0)
		check(at(20, 20), none, 1)
		restart(t)
		check(at(20, 21), none, 0)
		s.Items[0].Step.Seq = 7
		check(at(20, 22), at(20, 42), 0)
		member.Status = "done"
		check(at(20, 25), at(20, 45), 0)
		member.Turn++
		check(at(20, 26), at(20, 46), 0)
		member.Status = "unknown"
		check(at(20, 27), none, 0)
		member.Status = "idle"
		check(at(20, 28), at(20, 48), 0)
		member.LaunchID = "replacement"
		check(at(20, 29), at(20, 49), 0)
		member.Presence = herdr.Unavailable
		check(at(20, 50), none, 0)
	})
	t.Run("no wait, hold and resume", func(t *testing.T) {
		w, _ = ReadWatch(nil)
		c := Config{Role: Assistant, Orchestrator: worker, Watched: []string{worker}, Stall: orchestratorConfig.Stall}
		s := holding("working")
		m := herdr.Member{Presence: herdr.Live, LaunchID: "new", Status: "idle"}
		probe := func(now time.Time, waiting bool, want ...string) {
			t.Helper()
			w.ObserveMember(worker, m)
			due, _ := w.Due(s, c, &waiting, now)
			if len(due) != len(want) {
				t.Fatalf("at %s: got %v want %v", now, due, want)
			}
			for i, r := range due {
				if r.Kind != want[i] {
					t.Fatalf("unexpected report %+v", r)
				}
			}
			w.Made(due)
		}
		probe(at(20, 0), false)
		s.Status = "held"
		probe(at(21, 0), false)
		s.Status = "open"
		w.Log(s, 17, at(21, 0))
		probe(at(21, 0), false)
		probe(at(21, 15), true)
		probe(at(21, 16), false)
		probe(at(21, 20), false, ReportStall)
		probe(at(21, 36), false, ReportNoWait)
		probe(at(22, 0), false)
		m.Status = "working"
		probe(at(22, 1), false)
		m.Status = "idle"
		probe(at(22, 2), false)
		probe(at(22, 22), false, ReportStall, ReportNoWait)
	})
}
