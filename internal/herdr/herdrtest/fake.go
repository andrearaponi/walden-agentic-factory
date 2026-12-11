// Package herdrtest is a Herdr for the tests.
package herdrtest

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

// Call is one call that the fake received.
type Call struct {
	// "agent list", "agent get", "agent wait", "agent prompt" or
	// "notification show". The first argument of get and wait is the agent.
	Method string
	Args   []string
}

// Fake records every call. The zero value answers each one, with no agent.
type Fake struct {
	List         []herdr.Agent
	Err          error      // every call fails with it
	Silent       bool       // no call answers: it ends only with its context
	OnCall       func(Call) // runs while the call is being made
	DefaultRect  herdr.Rect
	AgentsErr    error
	TabCreateErr error
	PaneSplitErr error
	StartFunc    func(name, kind, paneID string, timeout time.Duration, extraArgs []string) error

	mu      sync.Mutex
	calls   []Call
	agents  map[string]*agent
	changed chan struct{} // closed and replaced at each change
	nextID  int
	panes   map[string]*fakePane
}

// agent is what the fake says of one agent.
type agent struct {
	is      herdr.Agent
	missing bool
	failing bool
	hanging bool
	blocked []*[]string // the until of each call of AgentWait that waits
}

// Calls are the calls received, in order.
func (f *Fake) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Call(nil), f.calls...)
}

// About are the calls of AgentGet and AgentWait for an agent.
func (f *Fake) About(name string) []Call {
	var about []Call
	for _, c := range f.Calls() {
		if (c.Method == "agent get" || c.Method == "agent wait") && c.Args[0] == name {
			about = append(about, c)
		}
	}
	return about
}

// Sent are the prompts and the notifications among the calls.
func (f *Fake) Sent() []Call {
	var sent []Call
	for _, c := range f.Calls() {
		if c.Method == "agent prompt" || c.Method == "notification show" {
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

// Agents answers `herdr agent list` with a copy of List.
func (f *Fake) Agents(ctx context.Context) ([]herdr.Agent, error) {
	if err := f.receive(ctx, Call{Method: "agent list"}); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.AgentsErr != nil {
		return nil, f.AgentsErr
	}
	return append([]herdr.Agent(nil), f.List...), nil
}

// Prompt records a prompt.
func (f *Fake) Prompt(ctx context.Context, target, text string) error {
	return f.receive(ctx, Call{Method: "agent prompt", Args: []string{target, text}})
}

// Notify records a notification.
func (f *Fake) Notify(ctx context.Context, title, body string) error {
	return f.receive(ctx, Call{Method: "notification show", Args: []string{title, body}})
}

// NotifySound records a notification with optional body and sound flags.
func (f *Fake) NotifySound(ctx context.Context, title, body, sound string) error {
	args := []string{title}
	if body != "" {
		args = append(args, "--body", body)
	}
	if sound != "" {
		args = append(args, "--sound", sound)
	}
	return f.receive(ctx, Call{Method: "notification show", Args: args})
}

// locked returns the agent of a name. The caller holds the mutex.
func (f *Fake) locked(name string) *agent {
	if f.agents == nil {
		f.agents, f.changed = map[string]*agent{}, make(chan struct{})
	}
	a := f.agents[name]
	if a == nil {
		a = &agent{missing: true}
		f.agents[name] = a
	}
	return a
}

func (f *Fake) change(name string, apply func(*agent)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	apply(f.locked(name))
	close(f.changed)
	f.changed = make(chan struct{})
}

// Set gives an agent a status, a change number and a pane.
func (f *Fake) Set(name, status string, change int64, pane string) {
	f.change(name, func(a *agent) {
		a.is = herdr.Agent{Name: name, PaneID: pane, Status: status, Change: change}
		a.missing, a.failing = false, false
	})
}

// NotFound makes Herdr know no agent of a name, which is also what the fake
// says of a name that was never set.
func (f *Fake) NotFound(name string) { f.change(name, func(a *agent) { a.missing = true }) }

// Fail makes every call about an agent fail.
func (f *Fake) Fail(name string) {
	f.change(name, func(a *agent) { a.missing, a.failing = false, true })
}

// Hang makes AgentGet of an agent answer nothing: the call ends only with its
// context. AgentWait answers as before.
func (f *Fake) Hang(name string) { f.change(name, func(a *agent) { a.hanging = true }) }

var errFailing = errors.New("herdrtest: this call fails")

// answer is what a call about an agent answers now. The caller holds the mutex.
func (a *agent) answer() (herdr.Agent, error) {
	switch {
	case a.failing:
		return herdr.Agent{}, errFailing
	case a.missing:
		return herdr.Agent{}, herdr.ErrNotFound
	}
	return a.is, nil
}

// blocks says whether a call that waits for one of until goes on waiting.
func (a *agent) blocks(until []string) bool {
	if a.failing || a.missing {
		return false
	}
	for _, status := range until {
		if status == a.is.Status {
			return false
		}
	}
	return true
}

// AgentGet answers with what was set.
func (f *Fake) AgentGet(ctx context.Context, name string) (herdr.Agent, error) {
	if err := f.receive(ctx, Call{Method: "agent get", Args: []string{name}}); err != nil {
		return herdr.Agent{}, err
	}
	f.mu.Lock()
	a := f.locked(name)
	if a.hanging {
		f.mu.Unlock()
		<-ctx.Done()
		return herdr.Agent{}, ctx.Err()
	}
	defer f.mu.Unlock()
	return a.answer()
}

// AgentWait answers once the agent has one of the statuses until, is not found
// or fails, or ends with its context. It ignores the timeout.
func (f *Fake) AgentWait(ctx context.Context, name string, until []string, timeout time.Duration) (herdr.Agent, error) {
	if err := f.receive(ctx, Call{Method: "agent wait", Args: append([]string{name}, until...)}); err != nil {
		return herdr.Agent{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.locked(name)
	if a.blocks(until) {
		a.blocked = append(a.blocked, &until)
		defer func() {
			for i, u := range a.blocked {
				if u == &until {
					a.blocked = append(a.blocked[:i], a.blocked[i+1:]...)
					break
				}
			}
		}()
	}
	for a.blocks(until) {
		changed := f.changed
		f.mu.Unlock()
		select {
		case <-changed:
			f.mu.Lock()
		case <-ctx.Done():
			f.mu.Lock()
			return herdr.Agent{}, ctx.Err()
		}
	}
	return a.answer()
}

// Blocked says whether a call of AgentWait for an agent waits for a change that
// has not come.
func (f *Fake) Blocked(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.locked(name)
	for _, until := range a.blocked {
		if a.blocks(*until) {
			return true
		}
	}
	return false
}

// Waiting returns once Blocked holds. It gives up, and says so, after a bounded
// time.
func (f *Fake) Waiting(name string) bool {
	limit := time.After(5 * time.Second)
	for !f.Blocked(name) {
		select {
		case <-limit:
			return false
		case <-time.After(time.Millisecond):
		}
	}
	return true
}
