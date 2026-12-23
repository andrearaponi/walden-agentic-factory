package agents

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const piImpl = "wf-impl\timplementer\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n"

// refused is one way in which a registered worker stops being usable, with the
// cause and the next step that a person or an agent has to read, all written by
// hand.
type refused struct {
	name, state string // the short state of agents list
	change      func(*herdr.Terminal)
	cause, step string
	never       []string
	finishedToo bool
}

func refusedCases() []refused {
	const (
		kept       = "keep is set on the terminal t1 of wf-spec"
		replaced   = "the program in the terminal t1 of wf-spec is not the one that was registered"
		lost       = "the program of wf-spec in its terminal t1 was lost"
		unverified = "the terminal t1 of wf-spec could not be verified"
	)
	noKeep := []string{"keep is set", "release", "taken", "NAME TAKEN"}
	base := []struct {
		name, state, cause, step string
		change                   func(*herdr.Terminal)
		never                    []string
	}{
		{"replaced by a shell", "replaced", replaced, "hc attach --observe", func(t *herdr.Terminal) { t.PID, t.Program, t.CreatedMS = 999, "/bin/sh", t.CreatedMS+5 }, noKeep},
		{"replaced by a resumed agent", "replaced", replaced, "hc attach --observe", func(t *herdr.Terminal) { t.PID = 999 }, noKeep},
		{"lost", "lost", lost, "Look at `bin/factory agents list` again", func(t *herdr.Terminal) { t.Reason = "signaled" }, noKeep},
		{"no PID", "unverified", unverified, "No replacement is safe before that look.", func(t *herdr.Terminal) { t.PID = 0 }, noKeep},
		{"changed labels", "unverified", unverified, "No replacement is safe before that look.", func(t *herdr.Terminal) { t.Labels = map[string]string{"factory.round": t.Labels["factory.round"]} }, noKeep},
		{"spawn pending", "unverified", unverified, "No replacement is safe before that look.", func(t *herdr.Terminal) { t.Reason = "spawn_pending" }, noKeep},
		{"finished with changed labels", "unverified", unverified, "No replacement is safe before that look.", func(t *herdr.Terminal) {
			t.State, t.Status, t.FinishedMS = "finished", "", t.CreatedMS+1
			t.Labels = map[string]string{"factory.round": t.Labels["factory.round"]}
		}, noKeep},
	}
	cases := []refused{{name: "kept", state: "kept", cause: kept, step: "An agent does not release a worker.", change: func(t *herdr.Terminal) { t.Keep = true }}}
	for _, b := range base {
		for _, keep := range []bool{false, true} {
			name := b.name
			if keep {
				name += ", keep on"
			}
			change := b.change
			cases = append(cases, refused{name: name, state: b.state, cause: b.cause, step: b.step, never: b.never, change: func(t *herdr.Terminal) {
				change(t)
				t.Keep = keep
			}})
		}
	}
	return cases
}

// check compares one text with the cause and next step of a case.
func (c refused) check(t *testing.T, what, said string) {
	t.Helper()
	for _, want := range []string{c.cause, c.step} {
		if !strings.Contains(said, want) {
			t.Fatalf("%s lacks %q:\n%s", what, want, said)
		}
	}
	for _, never := range c.never {
		if strings.Contains(said, never) {
			t.Fatalf("%s says %q:\n%s", what, never, said)
		}
	}
}

// pair is a started team of two, with the record of wf-spec changed.
func refusedTeam(t *testing.T, change func(*herdr.Terminal)) *coreFixture {
	t.Helper()
	f := coreTeam(t, piSpec+piImpl)
	f.started(t)
	record := f.terminal(t, "wf-spec")
	change(&record)
	f.core.Set(record)
	f.core.ResetCalls()
	f.out.Reset()
	f.errOut.Reset()
	return f
}

// unchanged runs a refused command and checks that it changed no file and that
// Core received nothing but looks.
func (f *coreFixture) unchanged(t *testing.T, what string, command func() error) string {
	t.Helper()
	before := f.disk(t)
	f.core.ResetCalls()
	err := command()
	if err == nil {
		t.Fatalf("%s was accepted: %s", what, f.out.String())
	}
	for _, method := range f.methods() {
		if method != "terminal.get" && method != "terminal.list" && method != "events.subscribe" {
			t.Fatalf("%s sent %s", what, method)
		}
	}
	if f.disk(t) != before {
		t.Fatalf("%s changed the round", what)
	}
	return err.Error()
}

func rows(text string) []string {
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		out = append(out, strings.Join(strings.Fields(line), " "))
	}
	return out
}

func TestObserversList(t *testing.T) {
	ctx := context.Background()
	list := func(t *testing.T, f *coreFixture) []string {
		t.Helper()
		f.out.Reset()
		if err := List(ctx, f.o); err != nil {
			t.Fatal(err)
		}
		return rows(f.out.String())
	}
	// The control: verified workers have a table and nothing below it.
	control := list(t, refusedTeam(t, func(*herdr.Terminal) {}))
	if !slices.Equal(control, []string{"NAME ROLE KIND TERMINAL STATE", "wf-spec spec pi t1 idle", "wf-impl implementer pi t2 idle"}) {
		t.Fatalf("control: %q", control)
	}
	cases := 0
	for _, c := range refusedCases() {
		cases++
		f := refusedTeam(t, c.change)
		got := list(t, f)
		want := []string{control[0], "wf-spec spec pi t1 " + c.state, control[2]}
		if len(got) != 4 || !slices.Equal(got[:3], want) {
			t.Fatalf("%s: %q, want %q and one line below", c.name, got, want)
		}
		c.check(t, c.name, got[3])
		if strings.Contains(f.out.String(), "NAME TAKEN") || strings.Contains(f.out.String(), "not running") {
			t.Fatalf("%s: %s", c.name, f.out.String())
		}
	}
	if cases != 15 {
		t.Fatalf("%d cases, want 15", cases)
	}
	// A registered worker without a team row says its cause too.
	f := refusedTeam(t, func(r *herdr.Terminal) { r.Keep = true })
	f.writeTeam(t, strings.Replace(f.teamText(t), "wf-spec\t", "#gone\t", 1))
	if got := list(t, f); len(got) != 4 || got[2] != "wf-spec spec pi t1 kept (no team row)" || !strings.HasPrefix(got[3], "keep is set on the terminal t1 of wf-spec") {
		t.Fatalf("no team row: %q", got)
	}
	// An ended worker whose record is kept is not called kept.
	f = refusedTeam(t, func(r *herdr.Terminal) { r.State, r.Status, r.Keep, r.FinishedMS = "finished", "", true, r.CreatedMS+1 })
	got := list(t, f)
	if len(got) != 4 || got[1] != "wf-spec spec pi t1 not running" || !strings.HasPrefix(got[3], "the program of wf-spec has ended") || !strings.Contains(got[3], "`bin/factory agents remove wf-spec`") {
		t.Fatalf("ended and kept: %q", got)
	}
	// A foreign terminal with the name beside the ended record is a conflict.
	f = refusedTeam(t, func(r *herdr.Terminal) { r.State, r.Status, r.FinishedMS = "finished", "", r.CreatedMS+1 })
	f.core.Set(herdr.Terminal{Address: "t9", Name: "wf-spec", State: "live", Status: "idle", PID: 9})
	if got = list(t, f); len(got) != 3 || got[1] != "wf-spec spec pi - NAME TAKEN by another terminal: t9" {
		t.Fatalf("conflict: %q", got)
	}
	// A worker whose launch never became ready says so after its release.
	f = refusedTeam(t, func(r *herdr.Terminal) { r.Keep = true })
	r := f.register(t)
	l := r.Members["wf-spec"]
	l.Phase = round.Bound
	r.Members["wf-spec"] = l
	f.save(t, r)
	if got = list(t, f); len(got) != 4 || !strings.Contains(got[3], "send it no prompt") {
		t.Fatalf("kept before readiness: %q", got)
	}
}

func (f *coreFixture) save(t *testing.T, r *round.Register) {
	t.Helper()
	lock, err := f.folder.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := lock.Save(r); err != nil {
		t.Fatal(err)
	}
}

func TestObserversTeamRefusals(t *testing.T) {
	ctx := context.Background()
	for _, c := range refusedCases() {
		t.Run(c.name, func(t *testing.T) {
			f := refusedTeam(t, c.change)
			for _, force := range []bool{false, true} {
				what := fmt.Sprintf("remove force=%v", force)
				said := f.unchanged(t, what, func() error { return Remove(ctx, f.o, "wf-spec", force) })
				c.check(t, what, said)
			}
			c.check(t, "add", f.unchanged(t, "add", func() error { return Add(ctx, f.o, "wf-spec", "", false) }))
			c.check(t, "up", f.unchanged(t, "up", func() error { return Up(ctx, f.o, false) }))
		})
	}
}

func TestObserversKeptBeforeReady(t *testing.T) {
	// The keep reaches the start in two orders: after the first "idle", when the
	// start looks once more, and while the program still works.
	for _, initial := range []string{"idle", "working"} {
		t.Run(initial, func(t *testing.T) { keptBeforeReady(t, initial) })
	}
}

func keptBeforeReady(t *testing.T, initial string) {
	ctx := context.Background()
	f := coreTeam(t, piSpec)
	f.core.InitialStatus = initial
	// The terminal is kept after Core created it and before the start has seen
	// it ready.
	f.core.After = func(_ context.Context, q herdrtest.Request) error {
		if q.Method != "terminal.run" {
			return nil
		}
		s, err := f.core.Open(ctx, herdr.OpenOptions{})
		if err != nil {
			return err
		}
		defer s.Close()
		record, err := s.Get(ctx, "t1")
		if err != nil {
			return err
		}
		record.Keep = true
		f.core.Set(record)
		return nil
	}
	err := Add(ctx, f.o, "wf-spec", "", false)
	f.core.After = nil
	var owned *herdr.OwnershipError
	if !errors.As(err, &owned) || owned.Ready || owned.Condition.State != herdr.Kept {
		t.Fatalf("start: %v", err)
	}
	for _, want := range []string{"could not start wf-spec in t1", "keep is set on the terminal t1 of wf-spec", "An agent does not release a worker.", "`bin/factory agents remove wf-spec` and then `bin/factory agents add wf-spec`, and send it no prompt"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("start lacks %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), ".;") {
		t.Fatalf("a full stop inside the sentence: %v", err)
	}
	if slices.Contains(f.methods(), "terminal.send") || f.register(t).Members["wf-spec"].Phase != round.Bound {
		t.Fatalf("a kept launch got input: %v", f.methods())
	}
	// Released, it stays incomplete: removal and a new start are the way on.
	record := f.terminal(t, "wf-spec")
	record.Keep, record.Status = false, "idle"
	f.core.Set(record)
	f.core.InitialStatus = "idle"
	f.out.Reset()
	if err := List(ctx, f.o); err != nil || !strings.Contains(f.out.String(), "incomplete launch") {
		t.Fatalf("released: %v %s", err, f.out.String())
	}
	if err := Remove(ctx, f.o, "wf-spec", false); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if err := Add(ctx, f.o, "wf-spec", "", false); err != nil {
		t.Fatalf("add: %v", err)
	}
	if got := f.register(t).Members["wf-spec"]; got.Phase != round.Ready {
		t.Fatalf("new launch: %+v", got)
	}
}

func TestObserversRelease(t *testing.T) {
	ctx := context.Background()
	// use reads, prompts and identifies wf-spec, as the direct commands and the
	// worker's own commands do.
	use := func(t *testing.T, f *coreFixture) error {
		t.Helper()
		s, err := f.core.Open(ctx, herdr.OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		target, err := herdr.PinTarget(s, f.folder, "wf-spec")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := target.Read(ctx); err != nil {
			return err
		}
		if _, err := target.Send(ctx, "work", herdr.Work); err != nil {
			return err
		}
		launch := f.register(t).Members["wf-spec"]
		t.Setenv("HC_SOCKET", f.folder.Dir+"/core.sock")
		t.Setenv("HC_TERMINAL_SOCKET", f.folder.Dir+"/core.sock")
		t.Setenv("HC_TERMINAL_ID", launch.Address)
		t.Setenv(herdr.LaunchEnv, launch.ID)
		defer func() {
			t.Setenv("HC_TERMINAL_ID", "")
			t.Setenv("HC_TERMINAL_SOCKET", "")
			t.Setenv(herdr.LaunchEnv, "")
		}()
		who, err := herdr.Identify(ctx, f.core, f.folder.Dir)
		if err == nil && who.Name != "wf-spec" {
			t.Fatalf("identity: %+v", who)
		}
		return err
	}
	for _, c := range []struct {
		name   string
		change func(*herdr.Terminal)
	}{
		{"kept and released", func(r *herdr.Terminal) { r.Keep = true }},
		{"lost and recovered", func(r *herdr.Terminal) { r.Reason = "signaled" }},
		{"unverified and matching again", func(r *herdr.Terminal) { r.PID = 0 }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := coreTeam(t, piSpec)
			f.started(t)
			before := f.register(t).Members["wf-spec"]
			original := f.terminal(t, "wf-spec")
			changed := original
			c.change(&changed)
			f.core.Set(changed)
			if err := use(t, f); !errors.Is(err, herdr.ErrUnverified) {
				t.Fatalf("while %s: %v", c.name, err)
			}
			f.core.Set(original)
			f.core.ResetCalls()
			if err := use(t, f); err != nil {
				t.Fatalf("after: %v", err)
			}
			if got := f.register(t).Members["wf-spec"]; got != before {
				t.Fatalf("a new launch: %+v", got)
			}
			if slices.Contains(f.methods(), "terminal.run") {
				t.Fatal("a new launch was started")
			}
			f.out.Reset()
			if err := List(ctx, f.o); err != nil || !slices.Contains(rows(f.out.String()), "wf-spec spec pi t1 idle") || len(rows(f.out.String())) != 2 {
				t.Fatalf("list: %v %s", err, f.out.String())
			}
		})
	}
}
