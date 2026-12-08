// Package herdrtest is a Herdr for the tests.
package herdrtest

import (
	"context"
	"sync"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

// Call is one call that the fake received.
type Call struct {
	Method string // "agent list", "agent prompt" or "notification show"
	Args   []string
}

// Fake records every call. The zero value answers each one, with no agent.
type Fake struct {
	List   []herdr.Agent
	Err    error      // every call fails with it
	Silent bool       // no call answers: it ends only with its context
	OnCall func(Call) // runs while the call is being made

	mu    sync.Mutex
	calls []Call
}

// Calls are the calls received, in order.
func (f *Fake) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Call(nil), f.calls...)
}

// Sent are the prompts and the notifications among the calls.
func (f *Fake) Sent() []Call {
	var sent []Call
	for _, c := range f.Calls() {
		if c.Method != "agent list" {
			sent = append(sent, c)
		}
	}
	return sent
}

func (f *Fake) receive(ctx context.Context, c Call) error {
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
	if f.OnCall != nil {
		f.OnCall(c)
	}
	if f.Silent {
		<-ctx.Done()
		return ctx.Err()
	}
	return f.Err
}

// Agents answers `herdr agent list` with List.
func (f *Fake) Agents(ctx context.Context) ([]herdr.Agent, error) {
	if err := f.receive(ctx, Call{Method: "agent list"}); err != nil {
		return nil, err
	}
	return f.List, nil
}

// Prompt records a prompt.
func (f *Fake) Prompt(ctx context.Context, target, text string) error {
	return f.receive(ctx, Call{Method: "agent prompt", Args: []string{target, text}})
}

// Notify records a notification.
func (f *Fake) Notify(ctx context.Context, title, body string) error {
	return f.receive(ctx, Call{Method: "notification show", Args: []string{title, body}})
}
