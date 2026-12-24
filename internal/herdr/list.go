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
	var pin string
	if r != nil {
		pin = r.CoreID
	}
	coreID, records, err := completeList(parent, client, pin, limit, after)
	if err != nil {
		return Projection{}, err
	}
	return Project(coreID, r, Snapshot{Terminals: records})
}

// completeList asks for every terminal on a connection of its own, within one
// limit, and returns after that connection has been closed.
func completeList(parent context.Context, client Client, coreID string, limit time.Duration, after func(time.Duration) <-chan time.Time) (string, []Terminal, error) {
	if after == nil {
		after = time.After
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	late := after(limit)
	type result struct {
		coreID  string
		records []Terminal
		err     error
	}
	done := make(chan result, 1)
	go func() {
		var res result
		res.coreID, res.records, res.err = listOnce(ctx, client, coreID)
		done <- res
	}()
	select {
	case res := <-done:
		// When the reply and deadline are both ready, the deadline wins.
		select {
		case <-late:
			return "", nil, context.DeadlineExceeded
		case <-parent.Done():
			return "", nil, parent.Err()
		default:
			return res.coreID, res.records, res.err
		}
	case <-late:
	case <-parent.Done():
	}
	cancel()
	<-done
	if parent.Err() != nil {
		return "", nil, parent.Err()
	}
	return "", nil, context.DeadlineExceeded
}

func listOnce(ctx context.Context, client Client, coreID string) (string, []Terminal, error) {
	s, err := client.Open(ctx, OpenOptions{CoreID: coreID, Required: []string{"terminal.list"}})
	if err != nil {
		return "", nil, err
	}
	defer s.Close()
	records, err := s.List(ctx, true)
	if err != nil {
		return "", nil, err
	}
	return s.CoreID(), records, nil
}
