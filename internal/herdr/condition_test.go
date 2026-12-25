package herdr_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// The words of a refusal before the causes were added. They still begin it.
const unverifiedWords = "hc: unverified terminal ownership"

// atPhase stores the registered launch as bound, not yet ready.
func atPhase(t *testing.T, f *round.Folder, r *round.Register, phase round.LaunchPhase) {
	t.Helper()
	lock, err := f.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	l := r.Members["wf-spec"]
	l.Phase = phase
	r.Members["wf-spec"] = l
	if err := lock.Save(r); err != nil {
		t.Fatal(err)
	}
}

func methods(calls []herdrtest.Request) []string {
	var out []string
	for _, q := range calls {
		if q.Method != "hello" {
			out = append(out, q.Method)
		}
	}
	return out
}

func finishedRecord(t herdr.Terminal) herdr.Terminal {
	t.State, t.Status, t.FinishedMS = "finished", "", 40
	return t
}

func TestObserversConditionTable(t *testing.T) {
	ctx := context.Background()
	// The states, by keep and by live or finished, are written here by hand.
	type states struct{ live, liveKept, finished, finishedKept herdr.State }
	all := func(s herdr.State) states { return states{s, s, s, s} }
	variants := []struct {
		name   string
		change func(*herdr.Terminal)
		want   states
	}{
		{"intact", func(*herdr.Terminal) {}, states{herdr.Matching, herdr.Kept, herdr.Ended, herdr.Ended}},
		{"loss reason", func(r *herdr.Terminal) { r.Reason = "signaled" }, states{herdr.Lost, herdr.Lost, herdr.Ended, herdr.Ended}},
		{"holder lost", func(r *herdr.Terminal) { r.Reason = "holder_lost" }, states{herdr.Lost, herdr.Lost, herdr.Ended, herdr.Ended}},
		{"spawn pending", func(r *herdr.Terminal) { r.Reason = "spawn_pending" }, states{herdr.Unverified, herdr.Unverified, herdr.Ended, herdr.Ended}},
		{"other process", func(r *herdr.Terminal) { r.PID = 999 }, all(herdr.Replaced)},
		{"shell", func(r *herdr.Terminal) { r.PID, r.Program, r.CreatedMS = 999, "/bin/sh", 77 }, all(herdr.Replaced)},
		{"no PID", func(r *herdr.Terminal) { r.PID = 0 }, all(herdr.Unverified)},
		{"launch label", func(r *herdr.Terminal) { r.Labels["factory.launch"] = "other" }, all(herdr.Unverified)},
		{"round label", func(r *herdr.Terminal) { delete(r.Labels, "factory.round") }, all(herdr.Unverified)},
		{"other creation time", func(r *herdr.Terminal) { r.CreatedMS++ }, all(herdr.Unverified)},
		{"other process and labels", func(r *herdr.Terminal) { r.PID, r.Labels["factory.launch"] = 999, "other" }, all(herdr.Unverified)},
		{"other process and round label", func(r *herdr.Terminal) { r.PID = 999; delete(r.Labels, "factory.round") }, all(herdr.Unverified)},
		{"spawn pending and labels", func(r *herdr.Terminal) { r.Reason, r.Labels["factory.launch"] = "spawn_pending", "other" }, all(herdr.Unverified)},
		{"name, folder, program", func(r *herdr.Terminal) { r.Name, r.CWD, r.Program = "x", "/another", "/bin/sh" }, all(herdr.Unverified)},
	}
	cases := 0
	for _, phase := range []round.LaunchPhase{round.Ready, round.Bound} {
		f, r, original := registered(t)
		atPhase(t, f, r, phase)
		for _, v := range variants {
			for _, keep := range []bool{false, true} {
				for _, finished := range []bool{false, true} {
					cases++
					term := original
					term.Labels = maps.Clone(original.Labels)
					term.Keep = keep
					want := v.want.live
					switch {
					case finished && keep:
						want = v.want.finishedKept
					case finished:
						want = v.want.finished
					case keep:
						want = v.want.liveKept
					}
					word := "idle"
					if finished {
						term, word = finishedRecord(term), "unknown"
					}
					v.change(&term)
					label := string(phase) + "/" + v.name
					if keep {
						label += "/kept"
					}
					if finished {
						label += "/finished"
					}
					view, err := herdr.Project("a", r, herdr.Snapshot{Terminals: []herdr.Terminal{term}})
					if err != nil {
						t.Fatalf("%s: %v", label, err)
					}
					if got := view.Condition("wf-spec"); got != (herdr.Condition{State: want, Word: word, Finished: finished, Keep: keep}) {
						t.Fatalf("%s: condition %+v, want state %d", label, got, want)
					}
					presence := herdr.Mismatch
					switch want {
					case herdr.Matching:
						presence = herdr.Live
					case herdr.Ended:
						presence = herdr.Finished
					}
					if got := view.Member("wf-spec").Presence; got != presence {
						t.Fatalf("%s: presence %d, want %d", label, got, presence)
					}
					checkTarget(t, ctx, label, f, term, want, phase)
				}
			}
		}
	}
	if cases != 112 {
		t.Fatalf("%d cases, want 112", cases)
	}
}

// checkTarget runs each operation on a Core of its own and compares both the
// result and every request that Core received.
func checkTarget(t *testing.T, ctx context.Context, label string, f *round.Folder, term herdr.Terminal, state herdr.State, phase round.LaunchPhase) {
	t.Helper()
	for _, op := range []string{"read", "send", "kill", "remove"} {
		core := herdrtest.NewCore("a", term)
		s, err := core.Open(ctx, herdr.OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		target, err := herdr.PinTarget(s, f, "wf-spec")
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		switch op {
		case "read":
			_, err = target.Read(ctx)
		case "send":
			_, err = target.Send(ctx, "text", herdr.Work)
		case "kill":
			_, err = target.Kill(ctx, true)
		case "remove":
			err = target.Remove(ctx)
		}
		s.Close()
		sent := methods(core.Calls())
		var refused *herdr.OwnershipError
		switch state {
		case herdr.Matching:
			want := []string{"terminal.get", "terminal." + op}
			switch {
			case op == "remove":
				want = want[:1]
				if err == nil || errors.Is(err, herdr.ErrUnverified) {
					t.Fatalf("%s %s: a live terminal was removed: %v", label, op, err)
				}
			case op == "send" && phase == round.Bound:
				want = want[:1]
				if !errors.Is(err, herdr.ErrNotReady) {
					t.Fatalf("%s %s: %v", label, op, err)
				}
			case err != nil:
				t.Fatalf("%s %s: %v", label, op, err)
			}
			if !slices.Equal(sent, want) {
				t.Fatalf("%s %s: requests %v, want %v", label, op, sent, want)
			}
		case herdr.Ended:
			want := []string{"terminal.get"}
			switch op {
			case "read", "send":
				if !errors.Is(err, herdr.ErrNotReady) {
					t.Fatalf("%s %s: %v", label, op, err)
				}
			case "kill":
				if err != nil {
					t.Fatalf("%s %s: %v", label, op, err)
				}
			case "remove":
				want = append(want, "terminal.rm")
				if err != nil {
					t.Fatalf("%s %s: %v", label, op, err)
				}
			}
			if !slices.Equal(sent, want) {
				t.Fatalf("%s %s: requests %v, want %v", label, op, sent, want)
			}
		default:
			if !errors.Is(err, herdr.ErrUnverified) || !errors.As(err, &refused) || !strings.HasPrefix(err.Error(), unverifiedWords) {
				t.Fatalf("%s %s: not a refusal with its cause: %v", label, op, err)
			}
			if refused.Name != "wf-spec" || refused.Address != "t1" || refused.Condition.State != state || refused.Ready != (phase == round.Ready) || refused.Caller {
				t.Fatalf("%s %s: %+v", label, op, refused)
			}
			if !slices.Equal(sent, []string{"terminal.get"}) {
				t.Fatalf("%s %s: requests %v", label, op, sent)
			}
		}
	}
}

func TestObserversConflicts(t *testing.T) {
	_, r, original := registered(t)
	foreign := herdr.Terminal{Address: "t7", Name: "wf-spec", State: "live", Status: "working", PID: 900, Labels: map[string]string{}}
	row := herdr.Terminal{Address: "t8", Name: "wf-reviewer", State: "live", Status: "idle", PID: 901}
	with := func(change func(*herdr.Terminal)) herdr.Terminal {
		t := original
		t.Labels = maps.Clone(original.Labels)
		change(&t)
		return t
	}
	cases := []struct {
		name  string
		rows  []herdr.Terminal
		check map[string]string
	}{
		{"own live terminal holds the name", []herdr.Terminal{original}, map[string]string{"wf-spec": ""}},
		{"own kept terminal holds the name", []herdr.Terminal{with(func(t *herdr.Terminal) { t.Keep = true })}, map[string]string{"wf-spec": ""}},
		{"own replaced terminal holds the name", []herdr.Terminal{with(func(t *herdr.Terminal) { t.PID = 999 })}, map[string]string{"wf-spec": ""}},
		{"own live terminal was renamed", []herdr.Terminal{with(func(t *herdr.Terminal) { t.Name = "x" }), foreign}, map[string]string{"wf-spec": ""}},
		{"beside the ended record", []herdr.Terminal{finishedRecord(original), foreign}, map[string]string{"wf-spec": "t7"}},
		{"beside the ended kept record", []herdr.Terminal{with(func(t *herdr.Terminal) { t.Keep, t.State, t.FinishedMS = true, "finished", 40 }), foreign}, map[string]string{"wf-spec": "t7"}},
		{"beside a finished record of another process", []herdr.Terminal{with(func(t *herdr.Terminal) { t.PID, t.State = 999, "finished" }), foreign}, map[string]string{"wf-spec": "t7"}},
		{"beside an unverified finished record", []herdr.Terminal{with(func(t *herdr.Terminal) { t.PID, t.State = 0, "finished" }), foreign}, map[string]string{"wf-spec": "t7"}},
		{"own terminal is absent", []herdr.Terminal{foreign}, map[string]string{"wf-spec": "t7"}},
		{"a row without a launch", []herdr.Terminal{original, row}, map[string]string{"wf-reviewer": "t8", "wf-spec": "", "wf-other": ""}},
	}
	for _, c := range cases {
		view, err := herdr.Project("a", r, herdr.Snapshot{Terminals: c.rows})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for name, want := range c.check {
			if got := view.Conflict(name); got != want {
				t.Fatalf("%s: conflict of %s is %q, want %q", c.name, name, got, want)
			}
		}
		if got := view.Without(map[string]bool{r.Members["wf-spec"].ID: true}); got.Conflict("wf-spec") != "" || got.Condition("wf-spec") != (herdr.Condition{}) {
			t.Fatalf("%s: a suspended member keeps a reading", c.name)
		}
	}
	// An own record that cannot be read holds no conflict, and has no condition.
	view, err := herdr.Project("a", r, herdr.Snapshot{Terminals: []herdr.Terminal{foreign}, Invalid: []string{"t1"}})
	if err != nil || view.Conflict("wf-spec") != "" || view.Condition("wf-spec") != (herdr.Condition{}) {
		t.Fatalf("unreadable own record: %v %q %+v", err, view.Conflict("wf-spec"), view.Condition("wf-spec"))
	}
	// Without a register every live name is taken.
	if view, err = herdr.Project("a", nil, herdr.Snapshot{Terminals: []herdr.Terminal{foreign}}); err != nil || view.Conflict("wf-spec") != "t7" {
		t.Fatalf("no register: %v %q", err, view.Conflict("wf-spec"))
	}
	// The recorded owner of the name stays as it was for a replaced program.
	view, err = herdr.Project("a", r, herdr.Snapshot{Terminals: []herdr.Terminal{with(func(t *herdr.Terminal) { t.Keep = true })}})
	if err != nil || view.Member("wf-spec").TakenBy != "t1" {
		t.Fatalf("member changed: %v %+v", err, view.Member("wf-spec"))
	}
	// A terminal that leaves the filter of a stream is unverified, not ended.
	filter := herdr.Filter{RoundID: r.RoundID}
	reducer, err := herdr.NewReducer("a", filter, herdr.Snapshot{Seq: 1, Terminals: []herdr.Terminal{original}}, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reducer.Apply(herdr.Event{Seq: 2, Kind: "labels", Address: "t1", Labels: map[string]string{}}, r); err != nil {
		t.Fatal(err)
	}
	view, err = reducer.View(r)
	if err != nil || view.Member("wf-spec").Presence != herdr.Mismatch || view.Conflict("wf-spec") != "" ||
		view.Condition("wf-spec") != (herdr.Condition{State: herdr.Unverified, Word: "unknown"}) {
		t.Fatalf("left the filter: %v %+v %+v", err, view.Member("wf-spec"), view.Condition("wf-spec"))
	}
}

func TestObserversRefusals(t *testing.T) {
	ctx := context.Background()
	f, r, original := registered(t)
	// A launch that is not registered yet gets no exception for keep: a finished
	// record binds it only without keep.
	pending, err := r.Reserve("pending", "spec", "pi", "/cli/pi")
	if err != nil {
		t.Fatal(err)
	}
	for _, keep := range []bool{false, true} {
		record := finishedRecord(original)
		record.Name, record.Address, record.Keep = "pending", "t7", keep
		record.Labels = map[string]string{"factory.round": r.RoundID, "factory.launch": pending.ID}
		if _, err := herdr.Bind("a", r, "pending", record, 100); (err != nil) != keep {
			t.Fatalf("bind of a finished record with keep=%v: %v", keep, err)
		}
	}
	origin := f.Dir + "/fixture.sock"
	kept := original
	kept.Keep = true
	core := herdrtest.NewCore("a", kept)
	s, err := core.Open(ctx, herdr.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	target, err := herdr.PinTarget(s, f, "wf-spec")
	if err != nil {
		t.Fatal(err)
	}
	// The words of today begin the refusal of a target and of a caller.
	_, err = target.Read(ctx)
	var refused *herdr.OwnershipError
	if !errors.Is(err, herdr.ErrUnverified) || !errors.As(err, &refused) || !strings.HasPrefix(err.Error(), unverifiedWords+": keep is set") || refused.Caller {
		t.Fatalf("target: %v", err)
	}
	t.Setenv("HC_SOCKET", origin)
	t.Setenv("HC_TERMINAL_SOCKET", origin)
	t.Setenv("HC_TERMINAL_ID", "t1")
	t.Setenv(herdr.LaunchEnv, r.Members["wf-spec"].ID)
	core.ResetCalls()
	_, err = herdr.Identify(ctx, core, f.Dir)
	refused = nil
	if !errors.Is(err, herdr.ErrUnverified) || !errors.As(err, &refused) || !strings.HasPrefix(err.Error(), unverifiedWords+": keep is set") || !refused.Caller {
		t.Fatalf("caller: %v", err)
	}
	if got := methods(core.Calls()); !slices.Equal(got, []string{"terminal.get"}) {
		t.Fatalf("caller requests: %v", got)
	}
	// An ended record refuses its caller with the words alone.
	ended := herdrtest.NewCore("a", finishedRecord(kept))
	if _, err = herdr.Identify(ctx, ended, f.Dir); err == nil || err.Error() != unverifiedWords {
		t.Fatalf("ended caller: %v", err)
	}
	// A terminal that is not registered keeps the words of today.
	t.Setenv(herdr.LaunchEnv, "")
	t.Setenv("HC_TERMINAL_ID", "t9")
	other := herdr.Terminal{Address: "t9", State: "live", PID: 4, Program: "/bin/sh", Labels: map[string]string{"factory.launch": "x"}}
	if _, err = herdr.Identify(ctx, herdrtest.NewCore("a", other), f.Dir); err == nil || err.Error() != "t9 is not a confirmed ordinary terminal" {
		t.Fatalf("unregistered caller: %v", err)
	}
}

func TestObserversTexts(t *testing.T) {
	causes := []struct {
		condition herdr.Condition
		want      string
	}{
		{herdr.Condition{State: herdr.Kept, Keep: true}, "keep is set on the terminal t4 of wf-spec, so the round refuses it (a pane of the Herdr window is one example of what sets it)"},
		{herdr.Condition{State: herdr.Lost}, "the program of wf-spec in its terminal t4 was lost, and Core may bring the terminal back"},
		{herdr.Condition{State: herdr.Replaced}, "the program in the terminal t4 of wf-spec is not the one that was registered"},
		{herdr.Condition{State: herdr.Unverified}, "the terminal t4 of wf-spec could not be verified"},
		{herdr.Condition{State: herdr.Ended, Keep: true, Finished: true}, "the program of wf-spec has ended, and the record of its terminal t4 is still there because keep is set"},
		{herdr.Condition{State: herdr.Ended, Finished: true}, ""},
		{herdr.Condition{State: herdr.Matching}, ""},
		{herdr.Condition{}, ""},
	}
	for _, c := range causes {
		if got := herdr.Cause("wf-spec", "t4", c.condition); got != c.want {
			t.Fatalf("cause of state %d: %q, want %q", c.condition.State, got, c.want)
		}
	}
	const local = "`bin/factory agents commands wf-spec`"
	steps := []struct {
		state herdr.State
		ready bool
		want  []string
		never []string
	}{
		{herdr.Kept, true, []string{local, "`herdr-app do terminal.park --terminal <address in that window>`", "`herdr-app ls`", "Closing the pane, its tab or its space ends the worker.", "An agent does not release a worker."}, []string{"agents remove", "send it no prompt", "t4"}},
		{herdr.Kept, false, []string{local, "An agent does not release a worker.", "after the release, run `bin/factory agents remove wf-spec` and then `bin/factory agents add wf-spec`, and send it no prompt."}, []string{"t4"}},
		{herdr.Lost, true, []string{"Look at `bin/factory agents list` again.", "If it lasts, a person can end the terminal", local, "hc attach --observe", "hc kill", "hc rm"}, []string{"release", "keep", "taken", "agents add"}},
		{herdr.Replaced, true, []string{"A person looks first", "work in progress", local, "hc attach --observe", "hc kill", "hc rm", "Then the assistant runs `bin/factory agents add wf-spec`."}, []string{"release", "keep", "taken"}},
		{herdr.Unverified, true, []string{"Look at `bin/factory agents list` again.", "If it lasts, a person looks at the terminal and decides whether to end it", local, "hc attach --observe", "hc kill", "hc rm", "No replacement is safe before that look."}, []string{"release", "keep", "taken", "lost", "replaced", "ended"}},
		{herdr.Ended, true, []string{"Run `bin/factory agents remove wf-spec`, then `bin/factory agents add wf-spec`."}, []string{"release"}},
	}
	for _, s := range steps {
		c := herdr.Condition{State: s.state, Keep: s.state == herdr.Kept || s.state == herdr.Ended}
		got := herdr.NextStep("wf-spec", c, s.ready)
		for _, want := range s.want {
			if !strings.Contains(got, want) {
				t.Fatalf("step of state %d lacks %q: %s", s.state, want, got)
			}
		}
		for _, never := range s.never {
			if strings.Contains(got, never) {
				t.Fatalf("step of state %d says %q: %s", s.state, never, got)
			}
		}
	}
	// A worker reads a step for itself. Its refusal is the words, the cause and
	// that step.
	own := []struct {
		state herdr.State
		want  string
	}{
		{herdr.Lost, "Leave the work as it is until the terminal is verified again or a person decides."},
		{herdr.Unverified, "Leave the work as it is until the terminal is verified again or a person decides."},
		{herdr.Replaced, "Stop and change nothing until a person decides."},
	}
	for _, o := range own {
		c := herdr.Condition{State: o.state}
		got := (&herdr.OwnershipError{Name: "wf-spec", Address: "t4", Condition: c, Ready: true, Caller: true}).Error()
		if want := unverifiedWords + ": " + herdr.Cause("wf-spec", "t4", c) + ". " + o.want; got != want {
			t.Fatalf("own refusal %q, want %q", got, want)
		}
	}
	kept := herdr.Condition{State: herdr.Kept, Keep: true}
	mine := (&herdr.OwnershipError{Name: "wf-spec", Address: "t4", Condition: kept, Ready: true, Caller: true}).Error()
	theirs := (&herdr.OwnershipError{Name: "wf-spec", Address: "t4", Condition: kept, Ready: true}).Error()
	if mine != theirs || !strings.Contains(mine, local) {
		t.Fatalf("a kept worker reads the release as everyone does: %s", mine)
	}
}

func TestObserversResumedCaller(t *testing.T) {
	ctx := context.Background()
	f, r, original := registered(t)
	origin := f.Dir + "/fixture.sock"
	t.Setenv("HC_SOCKET", origin)
	t.Setenv("HC_TERMINAL_SOCKET", origin)
	t.Setenv("HC_TERMINAL_ID", "t1")
	refusal := func(term herdr.Terminal, marker string) string {
		t.Helper()
		t.Setenv(herdr.LaunchEnv, marker)
		core := herdrtest.NewCore("a", term)
		who, err := herdr.Identify(ctx, core, f.Dir)
		if err == nil || who != (herdr.Caller{}) {
			t.Fatalf("accepted: %+v %v", who, err)
		}
		for _, method := range methods(core.Calls()) {
			if method != "terminal.get" {
				t.Fatalf("a refused caller sent %s", method)
			}
		}
		return err.Error()
	}
	launch := r.Members["wf-spec"].ID
	// The same program, name and labels, as another process.
	resumed := original
	resumed.PID = 999
	kept := original
	kept.Keep = true
	for _, c := range []struct {
		name string
		term herdr.Terminal
		want string
	}{
		{"resumed", resumed, "the program in the terminal t1 of wf-spec is not the one that was registered. Stop and change nothing until a person decides."},
		{"kept", kept, "keep is set on the terminal t1 of wf-spec, so the round refuses it (a pane of the Herdr window is one example of what sets it). A person releases it: `bin/factory agents commands wf-spec` prepares the command"},
	} {
		with, without := refusal(c.term, launch), refusal(c.term, "")
		if !strings.HasPrefix(with, unverifiedWords+": "+c.want) || !strings.HasPrefix(without, "t1 is not a confirmed ordinary terminal: "+c.want) {
			t.Fatalf("%s:\n%s\n%s", c.name, with, without)
		}
		if strings.TrimPrefix(with, unverifiedWords) != strings.TrimPrefix(without, "t1 is not a confirmed ordinary terminal") {
			t.Fatalf("%s: not the same instruction:\n%s\n%s", c.name, with, without)
		}
	}
	bare := original
	bare.Labels = nil
	if got := refusal(bare, ""); got != "t1 is missing its factory launch marker: the terminal t1 of wf-spec could not be verified. Leave the work as it is until the terminal is verified again or a person decides." {
		t.Fatalf("labels gone: %s", got)
	}
	// A terminal that matches has nothing to explain.
	if got := refusal(original, ""); got != "t1 is not a confirmed ordinary terminal" {
		t.Fatalf("marker dropped by a matching worker: %s", got)
	}
}
