package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// coreRound adds Core-specific operations to the shared round fixture.
type coreRound struct {
	*fixture
	core    *herdrtest.Core
	folder  *roundpkg.Folder
	reg     *roundpkg.Register
	records map[string]herdr.Terminal
}

func asCore(f *fixture) *coreRound {
	t := f.t
	t.Helper()
	f.write(f.at("factory.env"), "ROUND=round\nAGENT_PREFIX=wf-\n")
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("HERDR_PANE_ID", "misleading")
	c := herdrtest.NewCore("one")
	for _, r := range f.rig.Records {
		c.Set(r)
	}
	return &coreRound{fixture: f, core: c, folder: f.rig.Folder, reg: f.rig.Register, records: f.rig.Records}
}

func (f *coreRound) save() {
	f.t.Helper()
	lock, err := f.folder.LockLaunches()
	if err != nil {
		f.t.Fatal(err)
	}
	defer lock.Close()
	if err := lock.Save(f.reg); err != nil {
		f.t.Fatal(err)
	}
}

func (f *coreRound) as(name string) {
	f.t.Helper()
	l := f.reg.Members[name]
	socket := ""
	if name != "" {
		socket = f.at("endpoint")
	}
	f.t.Setenv("HC_SOCKET", socket)
	f.t.Setenv("HC_TERMINAL_SOCKET", socket)
	f.t.Setenv("HC_TERMINAL_ID", l.Address)
	f.t.Setenv(herdr.LaunchEnv, l.ID)
}

func (f *coreRound) invoke(args ...string) result {
	var out, errOut bytes.Buffer
	env := f.env(args, &out, &errOut)
	env.Herdr = f.core
	code := Main(env)
	return result{code, out.String(), errOut.String()}
}

func (f *coreRound) success(args ...string) result {
	f.t.Helper()
	got := f.invoke(args...)
	if got.code != 0 || got.stderr != "" {
		f.t.Fatalf("%v: %+v", args, got)
	}
	return got
}

func TestCoreWorkerAndAssistantActors(t *testing.T) {
	base, wt := approvable(t)
	f := asCore(base)
	f.as("wf-spec")
	f.success("note", "--text", "by wf-reviewer")
	if got := f.last().Actor; got != "wf-spec" {
		t.Fatalf("actor = %q", got)
	}
	if calls := f.core.Calls(); len(calls) != 2 || calls[0].Open.Socket != f.at("endpoint") || calls[1].Method != "terminal.get" || calls[1].Address != "t2" {
		t.Fatalf("expected one origin check: %+v", calls)
	}
	for _, argv := range [][]string{{"decide", "--by", "operator", "--text", "not yours"}, {"serve", "--stop"}} {
		before := len(f.core.Calls())
		got := f.invoke(argv...)
		if got.code != 1 || !strings.Contains(got.stderr, "factory help spec") || len(f.core.Calls()) != before+2 {
			t.Fatalf("%v: %+v, calls %+v", argv, got, f.core.Calls()[before:])
		}
	}
	f.readRound("design", at(f.head(wt)))
	f.assigned("A", "wf-spec", "tasks", "")
	if got := f.invoke("approve", "A", "design", "--by", "operator"); got.code != 1 || !strings.Contains(got.stderr, "only the assistant") {
		t.Fatalf("spec --by: %+v", got)
	}
	noWalden(t, base)
	f.success("approve", "A", "design")
	if e := f.last(); e.Type != "approval" || e.Actor != "wf-spec" || len(approvalsIn(base)) != 1 {
		t.Fatalf("approval: %+v", e)
	}
	store := cursors.Store{Dir: f.at("state", "cursors")}
	for _, argv := range [][]string{{"inbox"}, {"wait", "--limit", "1"}} {
		assigned := f.assigned("A", "wf-spec", "tasks", "")
		f.after = time.After
		got := f.success(argv...)
		if n, err := store.PeekCursor("wf-spec"); n != assigned.Seq || err != nil || !strings.Contains(got.stdout, "item.assigned") {
			t.Fatalf("cursor %d %v: %+v", n, err, got)
		}
		if n, _ := store.PeekCursor("assistant"); n != 0 {
			t.Fatal("consumed the assistant cursor")
		}
	}
	f.as("")
	before := len(f.core.Calls())
	f.success("decide", "--by", "operator", "--text", "approved")
	if e := f.last(); e.Actor != "assistant" || dataOf(t, e)["by"] != "operator" || len(f.core.Calls()) != before {
		t.Fatalf("external assistant: %+v", e)
	}
	f.core.Set(herdr.Terminal{Address: "t9", Name: "ordinary-shell", State: "live", PID: 119, Program: "/bin/sh"})
	t.Setenv("HC_TERMINAL_ID", "t9")
	t.Setenv("HC_TERMINAL_SOCKET", f.at("origin"))
	f.success("note", "--text", "from shell")
	calls := f.core.Calls()[before:]
	if f.last().Actor != "assistant" || len(calls) != 3 || calls[0].Open.Socket != f.at("origin") || os.Getenv("HC_SOCKET") != "" {
		t.Fatalf("origin/selection: %+v", calls)
	}
	before = len(f.core.Calls())
	f.as("wf-spec")
	f.success("help", "spec")
	f.success("agents", "kinds")
	f.success("metrics")
	got := f.invoke("show", "UNKNOWN")
	if !strings.Contains(got.stderr, "factory help spec") || len(f.core.Calls()) != before {
		t.Fatalf("read-only help: %+v", got)
	}
}

func TestCoreRefuseUncertainActor(t *testing.T) {
	for _, name := range []string{"no marker", "no address", "no origin", "remote", "other socket", "selected core changed", "before registration", "bound", "retired", "foreign round", "changed pid", "disabled", "role changed", "offline"} {
		t.Run(name, func(t *testing.T) {
			f := asCore(newFixture(t))
			f.as("wf-spec")
			l := f.reg.Members["wf-spec"]
			term := f.records["wf-spec"]
			switch name {
			case "no marker":
				t.Setenv(herdr.LaunchEnv, "")
			case "no address":
				t.Setenv("HC_TERMINAL_ID", "")
			case "no origin":
				t.Setenv("HC_TERMINAL_SOCKET", "")
			case "remote":
				t.Setenv("HC_TERMINAL_ID", "other/t2")
			case "other socket":
				t.Setenv("HC_SOCKET", f.at("other"))
			case "selected core changed":
				t.Setenv("HC_SOCKET", "")
				f.core.Before = func(_ context.Context, q herdrtest.Request) error {
					if q.Method == "hello" && q.Open.Socket == "" {
						return herdr.ErrWrongCore
					}
					return nil
				}
			case "before registration":
				delete(f.reg.Members, "wf-spec")
				f.save()
			case "bound":
				l.Phase = roundpkg.Bound
				f.reg.Members["wf-spec"] = l
				f.save()
			case "retired":
				if err := f.reg.Retire("wf-spec", 120); err != nil {
					t.Fatal(err)
				}
				f.save()
			case "foreign round":
				term.Labels[herdr.RoundLabel] = "other"
				f.core.Set(term)
			case "changed pid":
				term.PID++
				f.core.Set(term)
			case "disabled":
				f.write(f.at("team.tsv"), "#off wf-spec\tspec\tclaude\n")
			case "role changed":
				f.write(f.at("team.tsv"), "wf-spec\torchestrator\tclaude\n")
			case "offline":
				f.core.Before = func(context.Context, herdrtest.Request) error { return errors.New("unavailable") }
			}
			before := snapshot(t, f.dir)
			for _, argv := range [][]string{{"note", "--text", "no"}, {"approve", "A", "design"}, {"inbox"}, {"wait", "--limit", "1"}, {"serve", "--stop"}} {
				got := f.invoke(argv...)
				if got.code != 1 || !strings.Contains(got.stderr, "identity") || !strings.Contains(got.stderr, "factory --help") {
					t.Fatalf("%v: %+v", argv, got)
				}
			}
			if snapshot(t, f.dir) != before {
				t.Fatal("unverified caller changed round")
			}
			noWalden(t, f.fixture)
		})
	}
	t.Run("single deadline", func(t *testing.T) {
		f := asCore(newFixture(t))
		f.as("wf-spec")
		t.Setenv("HC_SOCKET", "")
		clock := holdClock(f.fixture)
		inside := make(chan struct{})
		f.core.Before = func(ctx context.Context, q herdrtest.Request) error {
			if q.Method == "terminal.get" {
				close(inside)
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		}
		done := make(chan result, 1)
		go func() { done <- f.invoke("note", "--text", "no") }()
		select {
		case <-inside:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("lookup did not start")
		}
		if d := <-clock.asked; d != 10*time.Second { // clock-bound
			t.Fatalf("identity bound %s", d)
		}
		clock.fire <- time.Time{}
		got := <-done
		if got.code != 1 || !strings.Contains(got.stderr, "time") || len(clock.asked) != 0 || f.logBytes() != "" {
			t.Fatalf("identity timeout: %+v", got)
		}
	})
}
