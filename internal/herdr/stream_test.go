package herdr_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func TestCoreStreamFailureAndRelease(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second) // clock-bound
	defer cancel()
	_, r, term := registered(t)
	options := func(clock *clocktest.Clock) herdr.StreamOptions {
		return herdr.StreamOptions{CoreID: "a", Filter: herdr.Filter{RoundID: r.RoundID}, Now: clock.Now, After: clock.After}
	}
	start := func(t *testing.T, c *herdrtest.Core, opts herdr.StreamOptions) *herdr.Stream {
		t.Helper()
		s, err := herdr.OpenStream(ctx, c, opts)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		return s
	}
	next := func(t *testing.T, s *herdr.Stream) herdr.Event {
		t.Helper()
		select {
		case e, ok := <-s.Events:
			if !ok {
				t.Fatalf("closed too early: %v", s.Err())
			}
			return e
		case <-ctx.Done():
			t.Fatal(ctx.Err())
			return herdr.Event{}
		}
	}
	for _, method := range []string{"hello", "events.subscribe"} {
		t.Run("initial budget at "+method, func(t *testing.T) {
			clock := clocktest.New(time.Unix(10, 0))
			c := herdrtest.NewCore("a", term)
			blocked := make(chan struct{})
			c.Before = func(ctx context.Context, q herdrtest.Request) error {
				if q.Method == method {
					close(blocked)
					<-ctx.Done()
					return ctx.Err()
				}
				return nil
			}
			result := make(chan error, 1)
			go func() {
				s, err := herdr.OpenStream(ctx, c, options(clock))
				if s != nil {
					s.Close()
				}
				result <- err
			}()
			select {
			case <-blocked:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			clock.Advance(10 * time.Second) // clock-bound
			if err := <-result; !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("handshake deadline: %v", err)
			}
		})
	}
	t.Run("quiet period starts at last notification", func(t *testing.T) {
		clock := clocktest.New(time.Unix(0, 0))
		c := herdrtest.NewCore("a", term)
		opts := options(clock)
		rearmed := make(chan struct{}, 1)
		opts.After = func(d time.Duration) <-chan time.Time {
			timer := clock.After(d)
			if d == 40*time.Second { // clock-bound
				rearmed <- struct{}{}
			}
			return timer
		}
		s := start(t, c, opts)
		clock.Advance(40 * time.Second) // clock-bound
		c.Report("t1", "working", 1)
		if got := next(t, s); got.Status != "working" {
			t.Fatalf("expected activity: %+v", got)
		}
		clock.Advance(5 * time.Second) // clock-bound
		select {
		case <-rearmed:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-s.Events:
			t.Fatal("expired despite recent activity")
		}
		clock.Advance(39 * time.Second) // clock-bound
		if s.Err() != nil {
			t.Fatal("timed out before 45 seconds")
		}
		clock.Advance(time.Second) // clock-bound
		if _, ok := <-s.Events; ok || !errors.Is(s.Err(), herdr.ErrStreamSilent) {
			t.Fatalf("expected silence timeout: %v", s.Err())
		}
		if len(c.Calls()) != 2 {
			t.Fatalf("expected hello and subscribe only: %v", c.Calls())
		}
	})
	t.Run("consumer stops receiving", func(t *testing.T) {
		clock := clocktest.New(time.Unix(0, 0))
		c := herdrtest.NewCore("a", term)
		second := make(chan struct{})
		count := 0
		c.After = func(_ context.Context, q herdrtest.Request) error {
			if q.Method == "event" {
				count++
				if count == 2 {
					close(second)
				}
			}
			return nil
		}
		s := start(t, c, options(clock))
		c.Report("t1", "working", 2)
		c.Report("t1", "idle", 3)
		// By the second Next, the first event is held for the stalled reader.
		select {
		case <-second:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		joined := make(chan struct{})
		go func() { s.Close(); close(joined) }()
		select {
		case <-joined:
		case <-ctx.Done():
			t.Fatal("close stuck in event delivery")
		}
		if _, ok := <-s.Events; ok || !errors.Is(s.Err(), context.Canceled) {
			t.Fatalf("events after close: %v", s.Err())
		}
	})
	t.Run("a failed reader does not close its peer", func(t *testing.T) {
		clock := clocktest.New(time.Unix(0, 0))
		c := herdrtest.NewCore("a", term)
		dropped := errors.New("dropped")
		var once sync.Once
		c.After = func(_ context.Context, q herdrtest.Request) error {
			var err error
			if q.Method == "event" {
				once.Do(func() { err = dropped })
			}
			return err
		}
		one, two := start(t, c, options(clock)), start(t, c, options(clock))
		c.Report("t1", "working", 2)
		var failed, healthy *herdr.Stream
		select {
		case _, ok := <-one.Events:
			if ok {
				failed, healthy = two, one
			} else {
				failed, healthy = one, two
				next(t, healthy)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		if _, ok := <-failed.Events; ok || !errors.Is(failed.Err(), dropped) {
			t.Fatalf("failed stream: %v", failed.Err())
		}
		c.Report("t1", "done", 3)
		if e := next(t, healthy); e.Status != "done" {
			t.Fatalf("lost peer: %+v", e)
		}
		if len(c.Calls()) != 4 {
			t.Fatalf("unexpected reconnection or polling: %v", c.Calls())
		}
	})
}
