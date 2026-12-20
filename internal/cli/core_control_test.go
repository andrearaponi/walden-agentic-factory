package cli

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// Track connection ownership separately from the fake's method log. In
// particular two hellos must not let a send use the origin override.
type controlClient struct {
	herdr.Client
	opened []*controlSession
	noSend bool
}

type controlSession struct {
	herdr.Session
	gets                 []string
	sent, closed, noSend bool
}

func (c *controlClient) Open(ctx context.Context, opts herdr.OpenOptions) (herdr.Session, error) {
	s, err := c.Client.Open(ctx, opts)
	if err != nil {
		return nil, err
	}
	conn := &controlSession{Session: s, noSend: c.noSend}
	c.opened = append(c.opened, conn)
	return conn, nil
}

func (s *controlSession) Require(coreID string, methods []string) error {
	if s.noSend && slices.Contains(methods, "terminal.send") {
		return herdr.ErrIncompatible
	}
	return s.Session.Require(coreID, methods)
}

func (s *controlSession) Get(ctx context.Context, address string) (herdr.Terminal, error) {
	s.gets = append(s.gets, address)
	return s.Session.Get(ctx, address)
}

func (s *controlSession) Send(ctx context.Context, address, text, condition string) (herdr.Submission, error) {
	s.sent = true
	return s.Session.Send(ctx, address, text, condition)
}

func (s *controlSession) Close() {
	s.closed = true
	s.Session.Close()
}

// Inspect the identity boundary before Main's deferred cleanup can hide an
// idle connector. Wait and serve have not started their event streams yet.
func TestCoreIdentityConnectionLifetime(t *testing.T) {
	for _, command := range []string{"wait", "serve", "note", "assign"} {
		t.Run(command, func(t *testing.T) {
			f := asCore(newFixture(t))
			f.as(orch)
			switch command {
			case "serve":
				f.as("")
				f.core.Set(herdr.Terminal{Address: "t9", State: "live", Name: "shell", PID: 9})
				t.Setenv("HC_TERMINAL_ID", "t9")
				t.Setenv("HC_TERMINAL_SOCKET", f.at("origin"))
			case "assign":
				// A sender normally keeps the selected connection, but only
				// after the caller has been verified on the origin.
				caller := f.records[orch]
				caller.State = "finished"
				f.core.Set(caller)
			}
			t.Setenv("HC_SOCKET", "")
			client := &controlClient{Client: f.core}
			c := &Context{Factory: f.dir, Env: Env{Herdr: client, After: time.After}}
			defer c.control.Close()
			var err error
			if command == "wait" {
				err = c.reader()
			} else {
				err = c.caller(command)
			}
			if command == "assign" {
				if err == nil || !strings.Contains(err.Error(), herdr.ErrUnverified.Error()) {
					t.Fatalf("expected identity refusal, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if len(client.opened) != 2 || len(f.coreCalls("terminal.get")) != 1 || len(f.coreCalls("terminal.send")) != 0 {
				t.Fatalf("expected two connections and only a caller get: %+v", f.core.Calls())
			}
			for i, s := range client.opened {
				if !s.closed {
					t.Errorf("identity connection %d still open after caller check", i)
				}
			}
		})
	}
}

func TestCorePromptControlConnection(t *testing.T) {
	for _, mode := range []string{"assign", "implicit", "direct", "self", "refused", "wrong core", "missing method", "replaced", "lost reply", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			f := asCore(newFixture(t))
			f.itemA()
			f.as(orch)
			client := &controlClient{Client: f.core}
			args := []string{"assign", "A", "--to", "wf-spec", "--step", "design"}
			wantGets := []string{"t1", "t2"}
			wantSend, wantAppend, wantPrompt := true, true, true
			wantCode, wantOpens := 0, 1
			var warning string
			switch mode {
			case "implicit":
				t.Setenv("HC_SOCKET", "")
				wantOpens = 2
			case "direct":
				args = []string{"agents", "send", "spec", "--text", "work"}
				wantAppend, wantPrompt = false, false
			case "self":
				args[3], args[5] = orch, "preparation"
				wantGets, wantSend, wantPrompt = []string{"t1"}, false, false
			case "refused":
				f.as("wf-spec")
				wantGets, wantCode = []string{"t2"}, 1
				wantSend, wantAppend, wantPrompt = false, false, false
			case "wrong core":
				t.Setenv("HC_SOCKET", "")
				f.core.Before = func(_ context.Context, q herdrtest.Request) error {
					if q.Method == "hello" && q.Open.Socket == "" {
						return herdr.ErrWrongCore
					}
					return nil
				}
				wantGets, wantCode = nil, 1
				wantSend, wantAppend, wantPrompt = false, false, false
			case "missing method":
				warning = herdr.ErrIncompatible.Error()
				client.noSend = true
				wantGets, wantSend, wantPrompt = []string{"t1"}, false, false
			case "replaced":
				warning = herdr.ErrUnverified.Error()
				f.core.After = func(_ context.Context, q herdrtest.Request) error {
					if q.Method == "terminal.get" && q.Address == "t2" {
						lock, err := f.folder.LockLaunches()
						if err != nil {
							return err
						}
						defer lock.Close()
						delete(f.reg.Members, "wf-spec")
						return lock.Save(f.reg)
					}
					return nil
				}
				wantSend, wantPrompt = false, false
			case "lost reply":
				warning = herdr.ErrDisconnected.Error()
				f.core.After = func(_ context.Context, q herdrtest.Request) error {
					if q.Method == "terminal.send" {
						return herdr.ErrDisconnected
					}
					return nil
				}
				wantPrompt = false
			case "timeout":
				warning = errTooLate.Error()
				f.clock = clocktest.New(fixtureNow)
				f.core.Before = func(ctx context.Context, q herdrtest.Request) error {
					if q.Method == "terminal.get" && q.Address == "t2" {
						f.clock.Advance(10 * time.Second) // clock-bound
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-time.After(5 * time.Second): // clock-bound
							return herdr.ErrDisconnected
						}
					}
					return nil
				}
				wantSend, wantPrompt = false, false
			}
			var out, warn bytes.Buffer
			env := f.env(args, &out, &warn)
			env.Herdr = client
			before := f.seq()
			if code := Main(env); code != wantCode || (f.seq() > before) != wantAppend || (f.record("wf-spec") != "(no file)") != wantPrompt {
				t.Fatalf("code=%d seq=%d prompted=%s stderr=%s", code, f.seq(), f.record("wf-spec"), warn.String())
			}
			if warning != "" && (!strings.Contains(warn.String(), "inbox") || !strings.Contains(warn.String(), warning)) {
				t.Fatalf("missing warning: %s", warn.String())
			}
			if len(client.opened) != wantOpens || len(f.coreCalls("terminal.send")) > 1 {
				t.Fatalf("unexpected connections or retry: %+v", f.core.Calls())
			}
			if mode == "implicit" {
				opens := f.coreCalls("hello")
				if opens[0].Open.Socket != f.at("endpoint") || opens[1].Open.Socket != "" || opens[1].Open.CoreID != f.reg.CoreID {
					t.Fatalf("wrong selection: %+v", opens)
				}
			}
			for i, s := range client.opened {
				gets, send := wantGets, wantSend
				if mode == "implicit" {
					gets, send = wantGets[i:i+1], i == 1
				}
				if !s.closed || !slices.Equal(s.gets, gets) || s.sent != send {
					t.Fatalf("connection %d: %+v", i, s)
				}
			}
		})
	}
}
