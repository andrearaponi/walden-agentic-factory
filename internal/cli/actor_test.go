package cli

import (
	"context"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func TestCommands_R1_AC1_ActorFromTerminal(t *testing.T) {
	f := newFixture(t)
	f.ok(pSpec, "note", "--text", "signed: wf-reviewer", "--section", "log")
	if got := f.last().Actor; got != "wf-spec" {
		t.Fatalf("actor %q, want wf-spec", got)
	}
}

// heldClock is the clock of the time limits, held by the test: asked receives
// each limit that the command asks for, and fire passes it.
type heldClock struct {
	asked chan time.Duration
	fire  chan time.Time
}

func holdClock(f *fixture) heldClock {
	c := heldClock{asked: make(chan time.Duration, 8), fire: make(chan time.Time)}
	f.after = func(d time.Duration) <-chan time.Time {
		c.asked <- d
		return c.fire
	}
	return c
}

// pass runs a call whose limit the test passes once the command waits for it,
// and returns the limit.
func (c heldClock) pass(t *testing.T, call func() result) (result, time.Duration) {
	t.Helper()
	done := make(chan result, 1)
	go func() { done <- call() }()
	var limit time.Duration
	select {
	case limit = <-c.asked:
	case r := <-done:
		t.Fatalf("the call ended without asking for a limit: exit %d, %s", r.code, r.stderr)
	}
	select {
	case r := <-done:
		t.Fatalf("the call ended before the limit passed: exit %d, %s", r.code, r.stderr)
	default:
	}
	c.fire <- time.Time{}
	return <-done, limit
}

func TestCommands_R1_AC7_HerdrDoesNotAnswer(t *testing.T) {
	f := newFixture(t)
	f.herdr.Before = func(ctx context.Context, _ herdrtest.Request) error { <-ctx.Done(); return ctx.Err() }
	clock := holdClock(f)
	r, limit := clock.pass(t, func() result { return f.run(pSpec, "note", "--text", "x") })
	if limit != 10*time.Second { // clock-bound
		t.Errorf("limit %v", limit)
	}
	if r.code != 1 || f.logBytes() != "" {
		t.Fatalf("exit %d, %s; last event %+v", r.code, r.stderr, f.last())
	}
}
