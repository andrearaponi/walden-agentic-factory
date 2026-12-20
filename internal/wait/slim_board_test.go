package wait

import (
	"context"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

func TestSlimBoardWaitIdle(t *testing.T)       { idleHistory(t, false) }
func TestSlimBoardWaitIdleResume(t *testing.T) { idleHistory(t, true) }

func idleHistory(t *testing.T, resume bool) {
	f := newRunFixture(t, time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC))
	appendEvent := func(typ, data string) {
		if _, err := f.log.Append(board.Event{Actor: "assistant", Type: typ, Data: []byte(data)}, nil); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 128; i++ {
		appendEvent("decision", `{"decision":"go","by":"operator"}`)
	}
	last := int64(131) // three setup events, then 128 decisions for the orchestrator
	if resume {
		appendEvent("round.hold", "{}")
		appendEvent("round.resume", "{}")
		last += 2
	}
	locked, err := f.store.Lock(testOrch, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = locked.SetCursor(last)
	locked.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, f.config(), f.deps()) }()
	waitTickCount(t, f.clock, f.tickCh, 2) // initial check and Core snapshot
	for i := 0; i < 5; i++ {
		before := f.clock.Count(logEvery)
		if i%2 == 0 {
			f.clock.Advance(logEvery)
		} else {
			f.team.Core.Publish(f.team.Register.RoundID, herdr.Event{Kind: "heartbeat"})
		}
		waitTickCount(t, f.clock, f.tickCh, before+1)
	}
	// Stop the wait itself, not its Core stream, so the last loop cannot
	// race a disconnection warning or a timeout print.
	f.signals <- syscall.SIGTERM
	if err := waitResult(t, done); err != Stopped(143) || f.stdout.Len() != 0 || f.stderr.Len() != 0 {
		t.Fatalf("%v: %s %s", err, f.stdout.String(), f.stderr.String())
	}
	if got, err := f.store.PeekCursor(testOrch); err != nil || got != last {
		t.Fatalf("cursor %d: %v", got, err)
	}
}
