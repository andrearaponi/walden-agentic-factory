package cli

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func TestCommands_R1_AC1_ActorFromPane(t *testing.T) {
	f := newFixture(t)
	f.ok(pSpec, "note", "--text", "signed: wf-reviewer", "--section", "log")
	if got := f.last().Actor; got != "wf-spec" {
		t.Fatalf("actor %q, want wf-spec", got)
	}
}

func TestCommands_R1_AC2_Assistant(t *testing.T) {
	for name, prepare := range map[string]func(f *fixture) string{
		"no pane": func(f *fixture) string { return noPane },
		"a pane with no row and no name in Herdr": func(f *fixture) string {
			f.herdr.List = []herdr.Agent{{PaneID: "w1:p6"}, {Name: "wf4-spec", PaneID: "w2:p1"}}
			return "w1:p6"
		},
		"no state/panes.tsv": func(f *fixture) string {
			if err := os.Remove(f.at("state", "panes.tsv")); err != nil {
				t.Fatal(err)
			}
			return pSpec
		},
		"a Herdr that fails": func(f *fixture) string {
			f.herdr.Err = errors.New("no server")
			return "w1:p6"
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.ok(prepare(f), "note", "--text", "x")
			if got := f.last().Actor; got != "assistant" {
				t.Fatalf("actor %q, want assistant", got)
			}
		})
	}
}

func TestCommands_R1_AC6_ForeignPane(t *testing.T) {
	f := newFixture(t)
	f.herdr.List = []herdr.Agent{{Name: "wf4-reviewer", PaneID: "w9:p1"}}
	f.refused("w9:p1", []string{"note", "--text", "x"}, "wf4-reviewer", "state/panes.tsv", "next: factory --help")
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
	f.herdr = &herdrtest.Fake{Silent: true}
	clock := holdClock(f)
	r, limit := clock.pass(t, func() result { return f.run("w1:p6", "note", "--text", "x") })
	if limit != 10*time.Second { // clock-bound
		t.Errorf("limit %v", limit)
	}
	if r.code != 0 || f.last().Actor != "assistant" || f.last().Type != "note" {
		t.Fatalf("exit %d, %s; last event %+v", r.code, r.stderr, f.last())
	}
}
