package herdr

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Feed starts one round subscription without delaying the first board read.
// The receiving loop owns the reducer, including joins with later registers.
// Only the connector and the ordered, cancellable handoff run in the background.
type Feed struct {
	updates <-chan Update
	ctx     context.Context
	cancel  context.CancelCauseFunc
	done    chan struct{}
	reducer *Reducer
	stream  atomic.Pointer[Stream]
}

type Update struct {
	initial *Reducer
	event   Event
}

// Replacement settles all currently published bindings, unlike a normal
// change or the initial snapshot (which has its request-time register).
func (u Update) Replacement() bool { return u.event.Kind == "missed" }

// Follow pins the registration at the start of the request: a member bound
// while hello is in flight may still be waiting for its created event.
func Follow(parent context.Context, client Client, known *round.Register, now func() time.Time, after func(time.Duration) <-chan time.Time) *Feed {
	ctx, cancel := context.WithCancelCause(parent)
	out := make(chan Update)
	f := &Feed{updates: out, ctx: ctx, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(f.done)
		defer close(out)
		filter := Filter{RoundID: known.RoundID}
		s, err := OpenStream(ctx, client, StreamOptions{CoreID: known.CoreID, Filter: filter, Now: now, After: after})
		if err != nil {
			cancel(err)
			return
		}
		defer s.Close()
		f.stream.Store(s)
		r, err := NewReducer(known.CoreID, filter, s.Initial, known)
		if err != nil {
			cancel(err)
			return
		}
		next := Update{initial: r}
		for {
			select {
			case out <- next:
			case <-s.ctx.Done():
				cancel(s.Err())
				return
			}
			e, ok := <-s.Events
			if !ok {
				cancel(s.Err())
				return
			}
			next = Update{event: e}
		}
	}()
	return f
}

// Updates on an absent feed disables its select case.
func (f *Feed) Updates() <-chan Update {
	if f == nil {
		return nil
	}
	return f.updates
}

// Apply consumes one receive from Updates. A closed feed is a failed watch,
// never an empty team. The owner must retire it on error, not reconnect.
func (f *Feed) Apply(u Update, ok bool, current *round.Register) (bool, error) {
	if !ok {
		return false, f.Err()
	}
	if u.initial != nil {
		f.reducer = u.initial
		return true, nil
	}
	return f.reducer.Apply(u.event, current)
}

// View is unavailable until the first update, and again after failure.
func (f *Feed) View(current *round.Register) (Projection, error) {
	if err := f.Err(); err != nil {
		return Projection{}, err
	}
	if f.reducer == nil {
		return Projection{}, nil
	}
	return f.reducer.View(current)
}

// Err is safe for a sampler. On a clock tick shared by a stall and
// the silence alarm, never depend on the alarm goroutine running first.
func (f *Feed) Err() error {
	if err := context.Cause(f.ctx); err != nil {
		return err
	}
	if s := f.stream.Load(); s != nil {
		if s.now().Sub(*s.last.Load()) >= quietLimit {
			s.cancel(ErrStreamSilent)
		}
		return s.Err()
	}
	return nil
}

func (f *Feed) Close() { f.cancel(context.Canceled); <-f.done }
