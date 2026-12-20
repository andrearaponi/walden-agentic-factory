package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func streamRegister() *round.Register {
	return &round.Register{CoreID: "core-a", RoundID: "round", Root: "/round folder", Members: map[string]round.Launch{
		"wf-spec": {ID: "launch", Address: "t7", Phase: round.Ready, PID: 112, CreatedMS: 1234, Program: "/tools/pi"},
	}}
}

func TestCoreSubscriptionTranscript(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // clock-bound
	defer cancel()
	known := streamRegister()
	filter := Filter{RoundID: "round"}
	fact := func(seq int, kind, data string) string {
		return fmt.Sprintf(`notification:{"jsonrpc":"2.0","method":"event","params":{"seq":%d,"type":%q,"terminal":"t7","data":%s}}`, seq, kind, data)
	}
	blocked := strings.ReplaceAll(strings.Replace(wireLive, `"turn":0`, `"turn":1`, 1), "idle", "blocked")
	steps := []struct {
		line     string
		presence Presence
		word     string
		turn     uint64
	}{
		{`notification:{"jsonrpc":"2.0","method":"heartbeat","params":{"seq":99}}`, Pending, "", 0},
		{fact(4, "created", wireLive), Live, "idle", 0},
		{fact(5, "status", `{"status":null,"records":{"child":{"state":"working"}},"reported":true}`), Live, "unknown", 0},
		{fact(7, "status", `{"status":{"state":"working"},"status_ms":1241}`), Live, "working", 0},
		{fact(8, "status", `{"status":{"state":"done"},"status_ms":1242}`), Live, "done", 1},
		{fact(9, "turn", `{"turn":1,"state":"done"}`), Live, "done", 1},
		{`notification:{"jsonrpc":"2.0","method":"missed","params":{"seq":14,"terminals":[` + blocked + `]}}`, Live, "blocked", 1},
		{fact(13, "status", `{"status":{"state":"idle"}}`), Live, "blocked", 1},
		{fact(14, "removed", `{}`), Live, "blocked", 1},
		{fact(16, "labels", `{"labels":{"factory.launch":"launch"}}`), Mismatch, "", 0},
		{fact(17, "labels", `{"labels":{"factory.round":"round","factory.launch":"launch"},"record":`+blocked+`}`), Live, "blocked", 1},
		{fact(18, "keep", `{"keep":true}`), Mismatch, "", 0},
		{fact(19, "keep", `{"keep":false}`), Live, "blocked", 1},
		{fact(20, "lost", `{"reason":"holder_lost"}`), Absent, "", 0},
		{fact(21, "restarted", wireLive), Absent, "", 0},
		{fact(22, "finished", `{"reason":"exited"}`), Absent, "", 0},
		{fact(23, "removed", `{}`), Absent, "", 0},
	}
	lines := []string{resultLine(1, wireHello), resultLine(2, `{"seq":2,"terminals":[]}`)}
	for _, step := range steps {
		lines = append(lines, step.line)
	}
	client, dir := scriptCore(t, lines...)
	stream, err := OpenStream(ctx, client, StreamOptions{CoreID: "core-a", Filter: filter})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	// The register was empty at subscription. The binding appears before
	// the creation event, so this is pending, not an exit.
	r, err := NewReducer("core-a", filter, stream.Initial, nil)
	if err != nil {
		t.Fatal(err)
	}
	var early Projection
	for i, step := range steps {
		e, ok := <-stream.Events
		if !ok {
			t.Fatalf("at %d: %v", i, stream.Err())
		}
		changed, err := r.Apply(e, known)
		if err != nil {
			t.Fatal(err)
		}
		if (i == 0 || i == 5 || i == 7 || i == 8) && changed {
			t.Fatalf("spurious change on %s", step.line)
		}
		view, err := r.View(known)
		if err != nil {
			t.Fatal(err)
		}
		m := view.Member("wf-spec")
		if m.Presence != step.presence || m.Status != step.word || m.Turn != step.turn {
			t.Fatalf("at %d, got %+v after %s", i, m, step.line)
		}
		if i == 1 {
			early = view
		}
	}
	if early.Member("wf-spec").Status != "idle" {
		t.Fatal("later events changed the earlier projection")
	}
	if _, ok := <-stream.Events; ok || !errors.Is(stream.Err(), ErrDisconnected) {
		t.Fatalf("expected EOF: %v", stream.Err())
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil || strings.Count(string(calls), "\n") != 2 || !strings.Contains(string(calls), `"labels":{"factory.round":"round"}`) {
		t.Fatalf("unexpected calls: %s %v", calls, err)
	}

	// Start again with lower sequence numbers. This time the creation
	// arrives before binding. A later snapshot replaces the entire cache.
	filter = Filter{LaunchID: "launch"}
	client, dir = scriptCore(t, resultLine(1, wireHello), resultLine(2, `{"seq":0,"terminals":[]}`), fact(1, "created", wireLive),
		`notification:{"jsonrpc":"2.0","method":"missed","params":{"seq":2,"terminals":[]}}`,
		`notification:{"jsonrpc":"2.0","method":"missed","params":{"seq":3}}`)
	fresh, err := OpenStream(ctx, client, StreamOptions{CoreID: "core-a", Filter: filter})
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	r, err = NewReducer("core-a", filter, fresh.Initial, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []Presence{Live, Absent} {
		var before *round.Register
		if i == 1 {
			before = known
		}
		if changed, err := r.Apply(<-fresh.Events, before); !changed || err != nil {
			t.Fatal("missing early creation or snapshot", err)
		}
		if view, err := r.View(known); err != nil || view.Member("wf-spec").Presence != want {
			t.Fatalf("view %d: %+v %v", i, view, err)
		}
	}
	if _, ok := <-fresh.Events; ok || !errors.Is(fresh.Err(), ErrProtocol) {
		t.Fatalf("incomplete snapshot accepted: %v", fresh.Err())
	}
	calls, err = os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil || !strings.Contains(string(calls), `"labels":{"factory.launch":"launch"}`) {
		t.Fatalf("launch filter: %s %v", calls, err)
	}

	t.Run("isolate only the malformed member", func(t *testing.T) {
		other := known.Members["wf-spec"]
		other.Address = "t8"
		other.ID = "second"
		known.Members["wf-review"] = other
		client, _ := scriptCore(t, resultLine(1, wireHello), resultLine(2, `{"seq":4,"terminals":[`+wireLive+`,{"address":"t8","pid":"bad"}]}`),
			fact(5, "status", `{"status":{"state":"error"}}`), fact(6, "status", `{"status":17}`))
		f := Filter{RoundID: "round"}
		s, err := OpenStream(ctx, client, StreamOptions{CoreID: "core-a", Filter: f})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		reducer, err := NewReducer("core-a", f, s.Initial, known)
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []Presence{Live, Unavailable} {
			if _, err := reducer.Apply(<-s.Events, known); err != nil {
				t.Fatal(err)
			}
			view, err := reducer.View(known)
			if err != nil {
				t.Fatal(err)
			}
			if member := view.Member("wf-spec"); member.Presence != want || i == 0 && member.Status != "error" || view.Member("wf-review").Presence != Unavailable {
				t.Fatalf("incorrect isolation: %+v", view)
			}
		}
	})
}

func TestCoreObservationOccurrences(t *testing.T) {
	// Explicit timeline, including two blocks without a new turn or clock tick.
	steps := []struct {
		status               string
		turn, ms, occurrence uint64
	}{
		{"idle", 0, 1, 1}, {"blocked", 0, 2, 2}, {"blocked", 0, 2, 2}, {"idle", 0, 2, 3}, {"blocked", 0, 2, 4},
		{"working", 0, 3, 5}, {"done", 1, 4, 6}, {"idle", 1, 5, 6}, {"idle", 1, 5, 6}, {"done", 1, 6, 7},
		{"unknown", 1, 7, 8}, {"idle", 1, 8, 9}, {"idle", 2, 9, 10}, {"error", 2, 10, 11}, {"error", 2, 10, 11},
	}
	var last Observation
	for i, step := range steps {
		m := Member{LaunchID: "original", Presence: Live, Status: step.status, Turn: step.turn, StatusMS: step.ms}
		next, ok := m.Observe(last)
		if !ok || next.Occurrence != step.occurrence || next.Status != step.status {
			t.Fatalf("step %d: %+v", i, next)
		}
		if step.status == "done" {
			// A wait can exit on the status before the matching turn event.
			data, err := json.Marshal(next)
			if err != nil {
				t.Fatal(err)
			}
			var saved Observation
			if err := json.Unmarshal(data, &saved); err != nil {
				t.Fatal(err)
			}
			if after, ok := m.Observe(saved); !ok || after != next {
				t.Fatal("duplicate after restart")
			}
		}
		last = next
	}
	for _, p := range []Presence{Pending, Unavailable, Mismatch} {
		if got, ok := (Member{LaunchID: "original", Presence: p}).Observe(last); ok || got != last {
			t.Fatal("uncertain status became a report")
		}
	}
	for _, p := range []Presence{Finished, Absent, Absent} {
		next, ok := (Member{LaunchID: "original", Presence: p}).Observe(last)
		if !ok || next.Status != "gone" || next.Occurrence != 12 {
			t.Fatalf("expected one loss: %+v", next)
		}
		last = next
	}
	if got, ok := (Member{LaunchID: "next", Presence: Live, Status: "idle"}).Observe(last); !ok || got.Occurrence != 1 || got.LaunchID != "next" {
		t.Fatal("replacement inherited previous occurrence")
	}
}
