package herdrtest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

func TestCoreFakeIndependentSessions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second) // clock-bound
	defer cancel()
	a, b := NewCore("a"), NewCore("b")
	open := func(c *Core) herdr.Session {
		t.Helper()
		s, err := c.Open(ctx, herdr.OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		return s
	}
	control, stream, other := open(a), open(a), open(b)
	if _, err := a.Open(ctx, herdr.OpenOptions{CoreID: "b"}); !errors.Is(err, herdr.ErrWrongCore) {
		t.Fatalf("wrong core: %v", err)
	}
	if _, err := stream.Subscribe(ctx, herdr.Filter{LaunchID: "first"}); err != nil {
		t.Fatal(err)
	}
	if _, err := stream.List(ctx, false); !errors.Is(err, herdr.ErrInvalidRequest) {
		t.Fatal("subscription accepted a call")
	}
	started := make(chan struct{})
	release := make(chan struct{})
	lost := errors.New("lost reply")
	a.After = func(ctx context.Context, q Request) error {
		switch q.Method {
		case "terminal.run":
			close(started)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-release:
				return lost
			}
		case "terminal.send":
			return lost
		}
		return nil
	}
	req := herdr.RunRequest{Name: "spec", RoundID: "round", LaunchID: "first", Argv: []string{"/tools/pi"}, CWD: "/round"}
	result := make(chan error, 1)
	go func() { _, err := control.Run(ctx, req); result <- err }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	for _, kind := range []string{"created", "status"} {
		e, err := stream.Next(ctx)
		if err != nil || e.Kind != kind || e.Address != "t1" {
			t.Fatalf("event: %+v %v", e, err)
		}
	}
	if rows, err := other.List(ctx, true); err != nil || len(rows) != 0 {
		t.Fatal("state shared across cores")
	}
	req.LaunchID = "second"
	if term, err := other.Run(ctx, req); err != nil || term.Address != "t1" {
		t.Fatalf("independent address: %v %v", term, err)
	}
	close(release)
	if err := <-result; !errors.Is(err, lost) {
		t.Fatal("missing simulated lost reply")
	}
	target, err := control.Get(ctx, "t1")
	if err != nil || target.Labels["factory.launch"] != "first" {
		t.Fatalf("record lost: %v", err)
	}
	if _, err := control.Send(ctx, "t1", "work", "idle"); !errors.Is(err, lost) {
		t.Fatal("missing lost acknowledgement")
	}
	a.Report("t1", "blocked", 3)
	if _, err := control.Send(ctx, "t1", "no", ""); err == nil {
		t.Fatal("blocked input accepted")
	}
	if accepted := a.Accepted(); len(accepted) != 1 || accepted[0].Text != "work" || len(b.Accepted()) != 0 {
		t.Fatalf("accepted: %+v", accepted)
	}
	if _, err := other.Kill(ctx, "t1"); err != nil {
		t.Fatal(err)
	}
	if err := other.Remove(ctx, "t1"); err != nil {
		t.Fatal(err)
	}
	if record, err := control.Get(ctx, "t1"); err != nil || record.State != "live" {
		t.Fatal("removed wrong terminal")
	}
	stream.Close()
	if _, err := stream.Next(ctx); !errors.Is(err, herdr.ErrDisconnected) {
		t.Fatalf("closed stream: %v", err)
	}
}
