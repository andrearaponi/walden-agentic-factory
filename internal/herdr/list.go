package herdr

import (
	"context"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// ReadProjection is the standalone live check for readers and closing. Its
// single budget includes hello, the unfiltered local list and child cleanup.
// A failed list is never an empty projection.
func ReadProjection(parent context.Context, client Client, r *round.Register, limit time.Duration, after func(time.Duration) <-chan time.Time) (Projection, error) {
	if after == nil {
		after = time.After
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	late := after(limit)
	type result struct {
		view Projection
		err  error
	}
	done := make(chan result, 1)
	go func() {
		view, err := listProjection(ctx, client, r)
		done <- result{view, err}
	}()
	select {
	case res := <-done:
		// When the reply and deadline are both ready, the deadline wins.
		select {
		case <-late:
			return Projection{}, context.DeadlineExceeded
		case <-parent.Done():
			return Projection{}, parent.Err()
		default:
			return res.view, res.err
		}
	case <-late:
	case <-parent.Done():
	}
	cancel()
	<-done
	if parent.Err() != nil {
		return Projection{}, parent.Err()
	}
	return Projection{}, context.DeadlineExceeded
}

func listProjection(ctx context.Context, client Client, r *round.Register) (Projection, error) {
	opts := OpenOptions{Required: []string{"terminal.list"}}
	if r != nil {
		opts.CoreID = r.CoreID
	}
	s, err := client.Open(ctx, opts)
	if err != nil {
		return Projection{}, err
	}
	defer s.Close()
	records, err := s.List(ctx, true)
	if err != nil {
		return Projection{}, err
	}
	return Project(s.CoreID(), r, Snapshot{Terminals: records})
}
