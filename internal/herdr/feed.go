package herdr

import (
	"context"
	"slices"
	"strings"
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
	// gone lists the addresses that a replacement lacks without a reason and
	// that Core's complete list did not rule out.
	gone []string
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
		// A stream says nothing about a terminal that left its filter. One
		// complete list tells such a terminal from one that ended.
		seen := newSightings(s.Initial)
		for _, addr := range unexplained(s.ctx, client, known.CoreID, registeredWithout(known, s.Initial), after) {
			r.unverify(addr)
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
			if missing := seen.note(e, filter); len(missing) > 0 {
				next.gone = unexplained(s.ctx, client, known.CoreID, missing, after)
			}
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
	changed, err := f.reducer.Apply(u.event, current)
	if err == nil && changed {
		for _, addr := range u.gone {
			f.reducer.unverify(addr)
		}
	}
	return changed, err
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

// The complete list is read while the stream keeps its facts in order, so its
// limit stays far below the one after which a silent stream has failed.
const listLimit = 10 * time.Second

// unexplained returns the missing addresses that the complete list holds, and
// all of them when there is no complete list. Neither is an end of a program.
func unexplained(ctx context.Context, client Client, coreID string, missing []string, after func(time.Duration) <-chan time.Time) []string {
	if len(missing) == 0 {
		return nil
	}
	_, records, err := completeList(ctx, client, coreID, listLimit, after)
	if err != nil {
		return missing
	}
	listed := make(map[string]bool, len(records))
	for _, t := range records {
		listed[t.Address] = true
	}
	return slices.DeleteFunc(missing, func(addr string) bool { return !listed[addr] })
}

// registeredWithout lists the registered addresses that the first answer
// lacks. A reserved launch has no address yet.
func registeredWithout(known *round.Register, snap Snapshot) []string {
	held := addresses(snap)
	var missing []string
	for _, l := range known.Members {
		if l.Phase != round.Reserved && l.Address != "" && !held[l.Address] {
			missing = append(missing, l.Address)
		}
	}
	slices.Sort(missing)
	return missing
}

func addresses(snap Snapshot) map[string]bool {
	held := make(map[string]bool, len(snap.Terminals)+len(snap.Invalid))
	for _, t := range snap.Terminals {
		held[t.Address] = true
	}
	for _, addr := range snap.Invalid {
		held[addr] = true
	}
	return held
}

// sightings are the terminals that one stream has seen live and has not seen
// end or leave.
type sightings struct {
	seq  uint64
	live map[string]bool
}

func newSightings(snap Snapshot) *sightings {
	s := &sightings{seq: snap.Seq}
	s.replace(snap)
	return s
}

func (s *sightings) replace(snap Snapshot) {
	s.live = make(map[string]bool)
	for _, t := range snap.Terminals {
		if t.State == "live" && !strings.Contains(t.Address, "/") {
			s.live[t.Address] = true
		}
	}
}

// note follows one fact. For a replacement after missed facts it returns the
// terminals that were live and that the replacement lacks.
func (s *sightings) note(e Event, filter Filter) []string {
	if e.Kind == "heartbeat" || e.Seq <= s.seq {
		return nil
	}
	s.seq = e.Seq
	switch e.Kind {
	case "missed":
		if e.Missed == nil {
			return nil
		}
		held := addresses(*e.Missed)
		var missing []string
		for addr := range s.live {
			if !held[addr] {
				missing = append(missing, addr)
			}
		}
		slices.Sort(missing)
		s.replace(*e.Missed)
		return missing
	case "finished", "removed", "lost", "restarted", "invalid":
		delete(s.live, e.Address)
	case "created":
		if e.Record != nil && e.Record.State == "live" {
			s.live[e.Address] = true
		} else {
			delete(s.live, e.Address)
		}
	case "labels":
		switch {
		case e.Labels[RoundLabel] != filter.RoundID:
			delete(s.live, e.Address)
		case e.Record != nil && e.Record.State == "live":
			s.live[e.Address] = true
		}
	}
	return nil
}

// unverify marks an address that only a complete list, or no list, speaks for.
// A fact of the stream about an end or a bad record still stands.
func (r *Reducer) unverify(address string) {
	if state, ok := r.stopped[address]; ok && state != Mismatch {
		return
	}
	r.stop(address, Mismatch)
}
