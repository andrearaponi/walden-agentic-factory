package herdrtest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

func TestWait_NFR5_HerdrFake(t *testing.T) {
	ctx := context.Background()
	f := &Fake{}
	f.Set("wf-spec", "working", 300, "w1:p2")

	got, err := f.AgentGet(ctx, "wf-spec")
	if want := (herdr.Agent{Name: "wf-spec", PaneID: "w1:p2", Status: "working", Change: 300}); err != nil || got != want {
		t.Fatalf("AgentGet = %+v, %v", got, err)
	}
	if got, err := f.AgentWait(ctx, "wf-spec", []string{"working"}, 0); err != nil || got.Status != "working" {
		t.Fatalf("a status already asked for: %+v, %v", got, err)
	}

	type answer struct {
		agent herdr.Agent
		err   error
	}
	start := func(ctx context.Context) chan answer {
		done := make(chan answer, 1)
		go func() {
			agent, err := f.AgentWait(ctx, "wf-spec", []string{"idle", "blocked"}, time.Hour) // clock-bound
			done <- answer{agent, err}
		}()
		if !f.Waiting("wf-spec") {
			t.Fatal("no call waits")
		}
		return done
	}

	done := start(ctx)
	f.Set("wf-spec", "unknown", 301, "w1:p2")
	if !f.Waiting("wf-spec") {
		t.Fatal("the call no longer waits")
	}
	select {
	case a := <-done:
		t.Fatalf("answered for a status not asked for: %+v", a)
	default:
	}
	f.Set("wf-spec", "idle", 302, "w1:p2")
	if a := <-done; a.err != nil || a.agent.Status != "idle" || a.agent.Change != 302 {
		t.Fatalf("%+v", a)
	}

	f.Set("wf-spec", "working", 303, "w1:p2")
	done = start(ctx)
	f.NotFound("wf-spec")
	if a := <-done; !errors.Is(a.err, herdr.ErrNotFound) {
		t.Fatalf("not found while waiting: %+v", a)
	}
	if _, err := f.AgentWait(ctx, "wf-spec", []string{"idle"}, 0); !errors.Is(err, herdr.ErrNotFound) {
		t.Fatalf("not found at once: %v", err)
	}
	if _, err := f.AgentGet(ctx, "wf-spec"); !errors.Is(err, herdr.ErrNotFound) {
		t.Fatalf("AgentGet of a name not found: %v", err)
	}

	f.Set("wf-spec", "working", 304, "w1:p2")
	done = start(ctx)
	f.Fail("wf-spec")
	if a := <-done; a.err == nil || errors.Is(a.err, herdr.ErrNotFound) {
		t.Fatalf("failing: %+v", a)
	}

	f.Set("wf-spec", "working", 305, "w1:p2")
	cancelled, cancel := context.WithCancel(ctx)
	done = start(cancelled)
	cancel()
	if a := <-done; !errors.Is(a.err, context.Canceled) {
		t.Fatalf("cancelled: %+v", a)
	}

	// The reads of a wait are calls, and not something sent.
	if calls := f.About("wf-spec"); len(calls) != 8 {
		t.Fatalf("%d calls about wf-spec: %v", len(calls), calls)
	}
	if sent := f.Sent(); len(sent) != 0 {
		t.Fatalf("sent %v", sent)
	}
}
