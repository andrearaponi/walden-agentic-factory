package herdrtest

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

// Request is a call observed by the in-memory Core, including rejected calls.
type Request struct {
	Method, Address, Text, Condition string
	Open                             herdr.OpenOptions
	Run                              herdr.RunRequest
	Filter                           herdr.Filter
	All                              bool
}

// Core is an independent terminal store. Configure hooks before use. Before
// runs before the effect, After after the effect but before the reply. Both
// run outside the store lock so a barrier can admit another connection.
type Core struct {
	Before, After func(context.Context, Request) error
	InitialStatus string
	SendResult    herdr.Submission
	Screen        herdr.Screen

	id              string
	mu              sync.Mutex
	next            uint32
	terminals       map[string]herdr.Terminal
	calls, accepted []Request
	facts           []fact
	changed         chan struct{}
}

type fact struct {
	labels map[string]string
	event  herdr.Event
}

func NewCore(id string, records ...herdr.Terminal) *Core {
	started := true
	c := &Core{id: id, terminals: map[string]herdr.Terminal{}, changed: make(chan struct{}), InitialStatus: "idle",
		SendResult: herdr.Submission{Started: &started}, Screen: herdr.Screen{Text: "fixture screen", Complete: true}}
	for _, t := range records {
		c.terminals[t.Address] = copyTerminal(t)
	}
	return c
}

func copyTerminal(t herdr.Terminal) herdr.Terminal { t.Labels = maps.Clone(t.Labels); return t }

func (c *Core) Calls() []Request { c.mu.Lock(); defer c.mu.Unlock(); return slices.Clone(c.calls) }
func (c *Core) ResetCalls() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls, c.accepted = nil, nil
}

func (c *Core) Accepted() []Request {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.accepted)
}

func (c *Core) emit(t herdr.Terminal, e herdr.Event) {
	e.Seq = uint64(len(c.facts) + 1)
	e.Address = t.Address
	c.facts = append(c.facts, fact{maps.Clone(t.Labels), e})
	close(c.changed)
	c.changed = make(chan struct{})
}

// Publish queues one wire fact for a round subscription, independently of
// the live store. The test owns the sequence (including intentionally stale
// facts after missed) and must not mutate the payload after publication.
func (c *Core) Publish(roundID string, event herdr.Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.facts = append(c.facts, fact{labels: map[string]string{"factory.round": roundID}, event: event})
	close(c.changed)
	c.changed = make(chan struct{})
}

// Set supplies an independent observation, including a replaced program.
func (c *Core) Set(t herdr.Terminal) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.set(t)
}

func (c *Core) set(t herdr.Terminal) {
	t = copyTerminal(t)
	c.terminals[t.Address] = t
	c.emit(t, herdr.Event{Kind: "created", Record: &t})
}

// Report changes the root status and emits a status followed, when needed,
// by a separate turn event. The test supplies the timestamp, even for ties.
func (c *Core) Report(address, word string, ms uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.report(address, word, ms)
}

func (c *Core) report(address, word string, ms uint64) {
	t := c.terminals[address]
	ended := t.Status == "working" && word != "working"
	t.Status, t.StatusMS = word, ms
	c.emit(t, herdr.Event{Kind: "status", Status: word, StatusMS: ms})
	if ended {
		t.Turn++
		c.emit(t, herdr.Event{Kind: "turn", Turn: t.Turn})
	}
	c.terminals[address] = t
}

func (c *Core) transact(ctx context.Context, q Request, action func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	c.calls = append(c.calls, q)
	c.mu.Unlock()
	if c.Before != nil {
		if err := c.Before(ctx, q); err != nil {
			return err
		}
	}
	c.mu.Lock()
	err := ctx.Err()
	if err == nil {
		err = action()
	}
	c.mu.Unlock()
	if err == nil && c.After != nil {
		return c.After(ctx, q)
	}
	return err
}

func (c *Core) Open(ctx context.Context, o herdr.OpenOptions) (herdr.Session, error) {
	s := &connection{c: c, closed: make(chan struct{})}
	err := c.transact(ctx, Request{Method: "hello", Open: o}, func() error {
		return s.Require(o.CoreID, o.Required)
	})
	if err != nil {
		return nil, err
	}
	return s, nil
}

type connection struct {
	c      *Core
	filter herdr.Filter
	index  int
	closed chan struct{}
	once   sync.Once
}

func (s *connection) CoreID() string { return s.c.id }
func (s *connection) Close()         { s.once.Do(func() { close(s.closed) }) }

func (s *connection) Require(coreID string, methods []string) error {
	if coreID != "" && s.CoreID() != coreID {
		return herdr.ErrWrongCore
	}
	available := herdr.StartupMethods()
	for _, method := range methods {
		if !slices.Contains(available, method) {
			return herdr.ErrIncompatible
		}
	}
	return nil
}

func (s *connection) call(ctx context.Context, q Request, action func() error) error {
	select {
	case <-s.closed:
		return herdr.ErrDisconnected
	default:
	}
	if s.filter != (herdr.Filter{}) {
		return herdr.ErrInvalidRequest
	}
	return s.c.transact(ctx, q, action)
}

func (s *connection) List(ctx context.Context, all bool) (list []herdr.Terminal, err error) {
	err = s.call(ctx, Request{Method: "terminal.list", All: all}, func() error {
		list = []herdr.Terminal{}
		for _, t := range s.c.terminals {
			if all || t.State == "live" {
				list = append(list, copyTerminal(t))
			}
		}
		return nil
	})
	return
}

func (s *connection) Get(ctx context.Context, addr string) (t herdr.Terminal, err error) {
	err = s.call(ctx, Request{Method: "terminal.get", Address: addr}, func() error {
		stored, ok := s.c.terminals[addr]
		if !ok {
			return herdr.ErrNotFound
		}
		t = copyTerminal(stored)
		return nil
	})
	return
}

func (s *connection) Run(ctx context.Context, r herdr.RunRequest) (t herdr.Terminal, err error) {
	r.Argv = slices.Clone(r.Argv)
	err = s.call(ctx, Request{Method: "terminal.run", Run: r}, func() error {
		c := s.c
		if len(r.Argv) == 0 {
			return herdr.ErrInvalidRequest
		}
		for _, a := range c.terminals {
			if a.Name == r.Name && a.State == "live" && !strings.Contains(a.Address, "/") {
				return &herdr.RPCError{Method: "terminal.run", Kind: "name_taken"}
			}
		}
		for {
			c.next++
			if _, exists := c.terminals[fmt.Sprintf("t%d", c.next)]; !exists {
				break
			}
		}
		t = herdr.Terminal{
			Address: fmt.Sprintf("t%d", c.next), Name: r.Name, CWD: r.CWD, Program: r.Argv[0],
			CreatedMS: uint64(c.next), PID: 100 + c.next, State: "live", Status: "unknown",
			Labels: map[string]string{"factory.round": r.RoundID, "factory.launch": r.LaunchID},
		}
		c.set(t)
		if c.InitialStatus != "" {
			c.report(t.Address, c.InitialStatus, t.CreatedMS)
		}
		return nil
	})
	if err != nil {
		return herdr.Terminal{}, err
	}
	return
}

func (s *connection) Send(ctx context.Context, addr, text, cond string) (sent herdr.Submission, err error) {
	q := Request{Method: "terminal.send", Address: addr, Text: text, Condition: cond}
	err = s.call(ctx, q, func() error {
		t, ok := s.c.terminals[addr]
		if !ok {
			return herdr.ErrNotFound
		}
		switch {
		case t.State != "live":
			return &herdr.RPCError{Method: q.Method, Kind: "finished"}
		case t.Status == "blocked":
			return &herdr.RPCError{Method: q.Method, Kind: "blocked"}
		case cond != "" && cond != t.Status:
			return &herdr.RPCError{Method: q.Method, Kind: "status_mismatch"}
		}
		s.c.accepted = append(s.c.accepted, q)
		sent = s.c.SendResult
		sent.Status = t.Status
		sent.Turn = t.Turn
		return nil
	})
	if err != nil {
		return herdr.Submission{}, err
	}
	return
}

func (s *connection) Read(ctx context.Context, addr string) (screen herdr.Screen, err error) {
	err = s.call(ctx, Request{Method: "terminal.read", Address: addr}, func() error {
		if _, ok := s.c.terminals[addr]; !ok {
			return herdr.ErrNotFound
		}
		screen = s.c.Screen
		return nil
	})
	return
}

func (s *connection) Kill(ctx context.Context, addr string) (out herdr.Terminal, err error) {
	err = s.call(ctx, Request{Method: "terminal.kill", Address: addr}, func() error {
		t, ok := s.c.terminals[addr]
		if !ok {
			return herdr.ErrNotFound
		}
		if t.State == "live" {
			t.State, t.Status, t.FinishedMS = "finished", "unknown", t.CreatedMS+1
			s.c.terminals[addr] = t
			s.c.emit(t, herdr.Event{Kind: "finished"})
		}
		out = copyTerminal(t)
		return nil
	})
	return
}

func (s *connection) Remove(ctx context.Context, addr string) error {
	return s.call(ctx, Request{Method: "terminal.rm", Address: addr}, func() error {
		t, ok := s.c.terminals[addr]
		if !ok {
			return herdr.ErrNotFound
		}
		if t.State == "live" {
			return &herdr.RPCError{Method: "terminal.rm", Kind: "live"}
		}
		delete(s.c.terminals, addr)
		s.c.emit(t, herdr.Event{Kind: "removed"})
		return nil
	})
}

func (s *connection) matches(labels map[string]string) bool {
	f := s.filter
	return (f.RoundID == "" || labels["factory.round"] == f.RoundID) && (f.LaunchID == "" || labels["factory.launch"] == f.LaunchID)
}

func (s *connection) Subscribe(ctx context.Context, f herdr.Filter) (snap herdr.Snapshot, err error) {
	err = s.call(ctx, Request{Method: "events.subscribe", Filter: f}, func() error {
		if (f.RoundID == "") == (f.LaunchID == "") {
			return herdr.ErrInvalidRequest
		}
		s.filter = f
		s.index = len(s.c.facts)
		snap.Seq = uint64(s.index)
		snap.Terminals = []herdr.Terminal{}
		for _, t := range s.c.terminals {
			if s.matches(t.Labels) {
				snap.Terminals = append(snap.Terminals, copyTerminal(t))
			}
		}
		return nil
	})
	return
}

func (s *connection) Next(ctx context.Context) (herdr.Event, error) {
	if s.filter == (herdr.Filter{}) {
		return herdr.Event{}, herdr.ErrInvalidRequest
	}
	for {
		select {
		case <-s.closed:
			return herdr.Event{}, herdr.ErrDisconnected
		case <-ctx.Done():
			return herdr.Event{}, ctx.Err()
		default:
		}
		s.c.mu.Lock()
		for s.index < len(s.c.facts) {
			f := s.c.facts[s.index]
			s.index++
			if s.matches(f.labels) {
				s.c.mu.Unlock()
				if after := s.c.After; after != nil {
					if err := after(ctx, Request{Method: "event", Address: f.event.Address}); err != nil {
						return herdr.Event{}, err
					}
				}
				return f.event, nil
			}
		}
		changed := s.c.changed
		s.c.mu.Unlock()
		select {
		case <-s.closed:
			return herdr.Event{}, herdr.ErrDisconnected
		case <-ctx.Done():
			return herdr.Event{}, ctx.Err()
		case <-changed:
		}
	}
}
