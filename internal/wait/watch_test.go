package wait

import (
	"encoding/json"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"reflect"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

func at(hour, minute int) time.Time { return time.Date(2026, 12, 7, hour, minute, 0, 0, time.UTC) }

// holding is a state in which wf-spec holds the step design of item A,
// assigned at 19:41Z with seq 4.
func holding(status string) *board.State {
	return &board.State{Status: "open", Items: []*board.Item{{ID: "A", Track: board.Track{Step: &board.Step{
		Step: "design", Holder: "wf-spec", Seq: 4, At: "2026-12-07T19:41:00.000Z", Status: status}}}}}
}

var orchestratorConfig = Config{Actor: "wf-orchestrator", Role: Orchestrator, Watched: []string{"wf-spec"},
	Orchestrator: "wf-orchestrator", Stall: 20 * time.Minute} // clock-bound

func lines(w *Watch, s *board.State, c Config, now time.Time) []string {
	due, _ := w.Due(s, c, nil, now)
	w.Made(due)
	out := []string{}
	for _, r := range due {
		out = append(out, ReportLine(r, time.UTC))
	}
	return out
}

func TestWait_R4_AC5_Watch(t *testing.T) {
	t.Run("working again starts the measure again", func(t *testing.T) {
		w, s := NewWatch(), holding("working")
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(300)})
		if got := lines(w, s, orchestratorConfig, at(20, 0)); len(got) != 0 {
			t.Fatalf("at once: %q", got)
		}
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: "working", StatusMS: 301})
		lines(w, s, orchestratorConfig, at(20, 15))
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(302)})
		_, next := w.Due(s, orchestratorConfig, nil, at(20, 16))
		if !next.Equal(at(20, 36)) {
			t.Errorf("next deadline = %v, want 20:36", next)
		}
		if got := lines(w, s, orchestratorConfig, at(20, 35)); len(got) != 0 {
			t.Errorf("before 20 min of the second spell: %q", got)
		}
		want := []string{"agent wf-spec: free for 20 min, holds A design since 19:41"}
		if got := lines(w, s, orchestratorConfig, at(20, 36)); !reflect.DeepEqual(got, want) {
			t.Errorf("at 20:36: %q", got)
		}
		if got := lines(w, s, orchestratorConfig, at(21, 36)); len(got) != 0 {
			t.Errorf("a second report in the same spell: %q", got)
		}
	})
	t.Run("a step assigned anew has a measure of its own", func(t *testing.T) {
		w, s := NewWatch(), holding("working")
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(300)})
		lines(w, s, orchestratorConfig, at(20, 0))
		s.Items[0].Step.Seq = 9
		lines(w, s, orchestratorConfig, at(20, 15))
		if got := lines(w, s, orchestratorConfig, at(20, 34)); len(got) != 0 {
			t.Errorf("before 20 min of the new assignment: %q", got)
		}
		if got := lines(w, s, orchestratorConfig, at(20, 35)); len(got) != 1 {
			t.Errorf("at 20 min of the new assignment: %q", got)
		}
	})
	t.Run("no report for a closed, blocked or paused step", func(t *testing.T) {
		for _, s := range []*board.State{holding("blocked"), holding("paused"), {Status: "open"}} {
			w := NewWatch()
			w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(300)})
			lines(w, s, orchestratorConfig, at(20, 0))
			if got := lines(w, s, orchestratorConfig, at(23, 0)); len(got) != 0 {
				t.Errorf("%q", got)
			}
		}
	})
	t.Run("the spell survives the watch file", func(t *testing.T) {
		w, s := NewWatch(), holding("working")
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(300)})
		lines(w, s, orchestratorConfig, at(20, 50))
		b, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		for change, due := range map[int64]time.Time{300: at(21, 10), 302: at(21, 13)} {
			next, err := ReadWatch(b)
			if err != nil {
				t.Fatal(err)
			}
			next.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(change)})
			_, deadline := next.Due(s, orchestratorConfig, nil, at(20, 53))
			if !deadline.Equal(due) {
				t.Errorf("change %d: next deadline %v, want %v", change, deadline, due)
			}
		}
	})
	t.Run("done to idle keeps the spell across waits", func(t *testing.T) {
		s := holding("working")
		for _, c := range []struct {
			first, second string
			inWait        bool
			due           time.Time
		}{
			{"done", "idle", true, at(20, 20)},
			{"done", "idle", false, at(20, 20)},
			{"idle", "done", true, at(20, 30)},
		} {
			w := NewWatch()
			w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: c.first, StatusMS: 300})
			lines(w, s, orchestratorConfig, at(20, 0))
			if !c.inWait {
				data, err := json.Marshal(w)
				if err != nil {
					t.Fatal(err)
				}
				w, err = ReadWatch(data)
				if err != nil {
					t.Fatal(err)
				}
			}
			w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: c.second, StatusMS: 301})
			_, deadline := w.Due(s, orchestratorConfig, nil, at(20, 10))
			if !deadline.Equal(c.due) {
				t.Errorf("%s to %s, in wait %v: next deadline %v, want %v", c.first, c.second, c.inWait, deadline, c.due)
			}
		}
	})
}

func TestWait_R4_AC3_ReportLine(t *testing.T) {
	zone := time.FixedZone("test", 5*3600+45*60)
	assigned := time.Date(2026, 12, 7, 14, 56, 0, 0, time.UTC)
	if _, offset := assigned.In(time.Local).Zone(); offset == 5*3600+45*60 {
		t.Fatal("positive control: time.Local is at +05:45, so this check cannot tell the zones apart")
	}
	s := holding("working")
	s.Items[0].Step.At = "2026-12-07T14:56:00.000Z"
	w := NewWatch()
	w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(300)})
	w.Due(s, orchestratorConfig, nil, at(15, 0))
	due, _ := w.Due(s, orchestratorConfig, nil, at(15, 20))
	if len(due) != 1 || !due[0].Assigned.Equal(assigned) {
		t.Fatalf("due = %+v", due)
	}
	if got, want := ReportLine(due[0], zone), "agent wf-spec: free for 20 min, holds A design since 20:41"; got != want {
		t.Errorf("ReportLine = %q, want %q", got, want)
	}
	for want, r := range map[string]Report{
		"agent wf-spec: blocked":                                      {Kind: ReportBlocked, Agent: "wf-spec"},
		"agent wf-reviewer: gone":                                     {Kind: ReportGone, Agent: "wf-reviewer"},
		"agent wf-orchestrator: free for 45 min with no wait running": {Kind: ReportNoWait, Agent: "wf-orchestrator", Minutes: 45},
		"question 4: open for 30 min, for operator":                   {Kind: ReportQuestion, Question: 4, Minutes: 30, Audience: "operator"},
	} {
		if got := ReportLine(r, zone); got != want {
			t.Errorf("ReportLine = %q, want %q", got, want)
		}
	}
}

func TestWait_R5_AC8_Watch(t *testing.T) {
	assistant := Config{Actor: "assistant", Role: Assistant, Watched: []string{"wf-spec", "wf-orchestrator"},
		Orchestrator: "wf-orchestrator", Stall: 20 * time.Minute, QuestionAge: 30 * time.Minute} // clock-bound
	s := holding("working")
	s.Questions = []*board.Question{{Number: 4, Blocking: true, Audience: "operator", Asked: "2026-12-07T20:00:00.000Z"}}
	notRunning := false
	observe := func(w *Watch, now time.Time) {
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: "idle", StatusMS: uint64(300)})
		w.ObserveMember("wf-orchestrator", herdr.Member{LaunchID: "wf-orchestrator", Presence: herdr.Live, Status: "idle", StatusMS: 200})
	}
	deadlines := func(w *Watch, now time.Time) []string {
		due, _ := w.Due(s, assistant, &notRunning, now)
		w.Made(due)
		out := []string{}
		for _, r := range due {
			out = append(out, ReportLine(r, time.UTC))
		}
		return out
	}

	// A wait before the hold measures, then no wait runs through the hold.
	first := NewWatch()
	first.Log(s, 0, at(20, 0))
	observe(first, at(20, 0))
	deadlines(first, at(20, 0))
	kept, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("nothing but blocked and gone while held", func(t *testing.T) {
		held := *s
		held.Status = "held"
		w, _ := ReadWatch(kept)
		w.Log(&held, 0, at(21, 0))
		observe(w, at(21, 0))
		if due, _ := w.Due(&held, assistant, &notRunning, at(23, 0)); len(due) != 0 {
			t.Errorf("held: %+v", due)
		}
		w.ObserveMember("wf-spec", herdr.Member{LaunchID: "spec", Presence: herdr.Live, Status: "blocked", StatusMS: 301})
		if due, _ := w.Due(&held, orchestratorConfig, nil, at(23, 0)); len(due) != 1 || due[0].Kind != ReportBlocked {
			t.Errorf("held, blocked: %+v", due)
		}
	})
	t.Run("the measures start again at the wait that reads the resume", func(t *testing.T) {
		w, _ := ReadWatch(kept)
		w.Log(s, 9, at(22, 0))
		observe(w, at(22, 0))
		if got := deadlines(w, at(22, 0)); len(got) != 0 {
			t.Errorf("at the start: %q", got)
		}
		if got := deadlines(w, at(22, 19)); len(got) != 0 {
			t.Errorf("before 20 min: %q", got)
		}
		want := []string{"agent wf-spec: free for 20 min, holds A design since 19:41",
			"agent wf-orchestrator: free for 20 min with no wait running"}
		if got := deadlines(w, at(22, 20)); !reflect.DeepEqual(got, want) {
			t.Errorf("at 20 min: %q", got)
		}
		if got := deadlines(w, at(22, 29)); len(got) != 0 {
			t.Errorf("before 30 min: %q", got)
		}
		want = []string{"question 4: open for 150 min, for operator"}
		if got := deadlines(w, at(22, 30)); !reflect.DeepEqual(got, want) {
			t.Errorf("at 30 min: %q", got)
		}
		// The same resume restarts nothing a second time.
		w.Log(s, 9, at(23, 0))
		if w.Floor != at(22, 0) {
			t.Errorf("Floor = %v", w.Floor)
		}
	})
}
