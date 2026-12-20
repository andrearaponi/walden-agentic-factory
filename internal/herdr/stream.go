package herdr

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

const quietLimit = 45 * time.Second

var ErrStreamSilent = errors.New("hc: no complete notification for 45 seconds")

type StreamOptions struct {
	CoreID string
	Filter Filter
	Now    func() time.Time
	After  func(time.Duration) <-chan time.Time
}

// Stream owns a dedicated connector. Consumers first reconcile Initial and
// then drain Events in order. Once Events closes they must stop using the
// observations from this subscription. There is no automatic reconnect.
type Stream struct {
	Initial Snapshot
	Events  <-chan Event
	ctx     context.Context
	cancel  context.CancelCauseFunc
	done    chan struct{}
	now     func() time.Time
	last    atomic.Pointer[time.Time]
}

func (s *Stream) Err() error { return context.Cause(s.ctx) }
func (s *Stream) Close()     { s.cancel(context.Canceled); <-s.done }

// OpenStream returns once Core has installed the subscription. A launcher
// can now submit terminal.run. A wait starts this function asynchronously
// so its board and signal checks never wait for the handshake.
func OpenStream(parent context.Context, c Client, o StreamOptions) (*Stream, error) {
	if o.CoreID == "" {
		return nil, ErrWrongCore
	}
	if _, err := o.Filter.labels(); err != nil {
		return nil, err
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.After == nil {
		o.After = time.After
	}
	ctx, cancel := context.WithCancelCause(parent)
	timer := o.After(10 * time.Second)
	ready, joined := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(joined)
		select {
		case <-timer:
			cancel(context.DeadlineExceeded)
		case <-ready:
		case <-ctx.Done():
		}
	}()
	session, err := c.Open(ctx, OpenOptions{CoreID: o.CoreID, Required: []string{"events.subscribe"}})
	var snap Snapshot
	if err == nil {
		snap, err = session.Subscribe(ctx, o.Filter)
	}
	close(ready)
	<-joined
	if err != nil || ctx.Err() != nil {
		cancel(err)
		if session != nil {
			session.Close()
		}
		return nil, context.Cause(ctx)
	}
	out := make(chan Event)
	s := &Stream{Initial: snap, Events: out, ctx: ctx, cancel: cancel, done: make(chan struct{})}
	s.now = o.Now
	last := o.Now()
	s.last.Store(&last)
	alarm := o.After(quietLimit)
	go s.follow(session, out, o, last, alarm)
	return s, nil
}

// Keep at most one event in hand. Even when the consumer stops receiving,
// cancellation and the quiet limit can still release both goroutines.
func (s *Stream) follow(session Session, out chan<- Event, o StreamOptions, last time.Time, alarm <-chan time.Time) {
	type result struct {
		event Event
		err   error
	}
	incoming := make(chan result)
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		for {
			e, err := session.Next(s.ctx)
			select {
			case incoming <- result{e, err}:
			case <-s.ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	defer func() {
		session.Close()
		<-joined
		close(out)
		close(s.done)
	}()
	recv := incoming
	var send chan<- Event
	var next Event
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-alarm:
			// Re-arm only on expiry, not on every terminal report.
			left := quietLimit - o.Now().Sub(last)
			if left <= 0 {
				s.cancel(ErrStreamSilent)
				return
			}
			alarm = o.After(left)
		case msg := <-recv:
			if msg.err != nil {
				s.cancel(msg.err)
				return
			}
			received := o.Now()
			last = received
			s.last.Store(&received)
			next = msg.event
			recv, send = nil, out
		case send <- next:
			recv, send = incoming, nil
		}
	}
}
