package agents

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// keptRecordOf turns the record of wf-spec into an ended one that keep holds.
func keptRecordOf(record herdr.Terminal) herdr.Terminal {
	record.State, record.Status, record.Keep, record.FinishedMS = "finished", "", true, record.CreatedMS+1
	return record
}

// oneKept is a started team of one worker whose ended record keep holds. "up"
// on a team of two would be refused for the other worker, which still runs.
func oneKept(t *testing.T, keep bool) *coreFixture {
	t.Helper()
	f := coreTeam(t, piSpec)
	f.started(t)
	record := keptRecordOf(f.terminal(t, "wf-spec"))
	record.Keep = keep
	f.core.Set(record)
	f.core.ResetCalls()
	f.out.Reset()
	f.errOut.Reset()
	return f
}

// changes is what a command asked Core to change.
func (f *coreFixture) changes() []string {
	var out []string
	for _, q := range f.core.Calls() {
		switch q.Method {
		case "hello", "terminal.get", "terminal.list", "events.subscribe":
		default:
			out = append(out, q.Method+" "+q.Address)
		}
	}
	return out
}

func TestObserversRemoveEndedKept(t *testing.T) {
	ctx := context.Background()
	for _, force := range []bool{false, true} {
		for _, command := range []string{"add", "up"} {
			f := oneKept(t, true)
			team := f.teamText(t)
			if err := Remove(ctx, f.o, "wf-spec", force); err != nil {
				t.Fatalf("force=%v: %v %s", force, err, f.errOut.String())
			}
			if got := f.changes(); !slices.Equal(got, []string{"terminal.rm t1"}) {
				t.Fatalf("force=%v changed %v", force, got)
			}
			r := f.register(t)
			if _, ok := r.Members["wf-spec"]; ok || len(r.Past) != 1 || r.Past[0].Address != "t1" {
				t.Fatalf("launch not retired: %+v", r)
			}
			want := []string{"removed wf-spec (terminal t1)", "If Core brings the terminal t1 of wf-spec back, `bin/factory agents commands wf-spec --old t1` prepares the commands that look at it and end it."}
			if got := rows(f.out.String()); !slices.Equal(got, want) {
				t.Fatalf("output %q", got)
			}
			f.core.ResetCalls()
			var err error
			if command == "add" {
				err = Add(ctx, f.o, "wf-spec", "", false)
			} else {
				// The removal switched the row off, as it always does; "up" starts
				// the rows that are on.
				f.writeTeam(t, team)
				err = Up(ctx, f.o, false)
			}
			if err != nil {
				t.Fatalf("%s after the removal: %v %s", command, err, f.errOut.String())
			}
			if got := f.register(t).Members["wf-spec"]; got.Address == "" || got.Address == "t1" || got.ID == r.Past[0].LaunchID {
				t.Fatalf("%s: not a new launch: %+v", command, got)
			}
		}
	}
	// The control: a removal that stops a live program says nothing about one
	// that may come back.
	f := refusedTeam(t, func(*herdr.Terminal) {})
	if err := Remove(ctx, f.o, "wf-spec", false); err != nil || strings.Contains(f.out.String(), "--old") {
		t.Fatalf("an ordinary removal: %v %s", err, f.out.String())
	}
	// A keep set after the command read its list is in the record that goes, so the
	// removal still says how to look for the terminal: on a record that had ended,
	// and on a program that the removal stops.
	for _, late := range []struct {
		ended  bool
		before string
	}{{true, "terminal.get"}, {false, "terminal.kill"}} {
		f := coreTeam(t, piSpec)
		f.started(t)
		record := f.terminal(t, "wf-spec")
		if late.ended {
			record = keptRecordOf(record)
			record.Keep = false
			f.core.Set(record)
		}
		f.out.Reset()
		set := false
		f.core.Before = func(_ context.Context, q herdrtest.Request) error {
			if q.Method == late.before && !set {
				set = true
				record.Keep = true
				f.core.Set(record)
			}
			return nil
		}
		err := Remove(ctx, f.o, "wf-spec", false)
		f.core.Before = nil
		if err != nil || !set || !strings.Contains(f.out.String(), "bin/factory agents commands wf-spec --old t1") {
			t.Fatalf("keep set before %s: set=%v %v %s", late.before, set, err, f.out.String())
		}
	}
	// A finished record whose labels changed is nobody's to remove.
	for _, keep := range []bool{true, false} {
		f := refusedTeam(t, func(r *herdr.Terminal) {
			*r = keptRecordOf(*r)
			r.Keep = keep
			r.Labels = map[string]string{herdr.RoundLabel: r.Labels[herdr.RoundLabel]}
		})
		for _, force := range []bool{false, true} {
			said := f.unchanged(t, "remove", func() error { return Remove(ctx, f.o, "wf-spec", force) })
			if !strings.Contains(said, "the terminal t1 of wf-spec could not be verified") {
				t.Fatalf("keep=%v: %s", keep, said)
			}
		}
	}
}

func TestObserversRemoveOrders(t *testing.T) {
	ctx := context.Background()
	// A recovery brings the terminal back with a new program that works.
	recovered := func(original herdr.Terminal) herdr.Terminal {
		original.PID, original.State, original.Status, original.Keep = original.PID+100, "live", "working", true
		return original
	}
	// Just before the removal: before the check of the record, and before the
	// request that removes it.
	for _, barrier := range []struct {
		method string
		nth    int
	}{{"terminal.get", 1}, {"terminal.get", 2}, {"terminal.rm", 1}} {
		for _, force := range []bool{false, true} {
			t.Run(fmt.Sprintf("before %s %d, force=%v", barrier.method, barrier.nth, force), func(t *testing.T) {
				f := coreTeam(t, piSpec)
				f.started(t)
				original := f.terminal(t, "wf-spec")
				before := f.register(t).Members["wf-spec"]
				f.core.Set(keptRecordOf(original))
				f.core.ResetCalls()
				f.out.Reset()
				seen := 0
				f.core.Before = func(_ context.Context, q herdrtest.Request) error {
					if q.Method == barrier.method {
						if seen++; seen == barrier.nth {
							f.core.Set(recovered(original))
						}
					}
					return nil
				}
				err := Remove(ctx, f.o, "wf-spec", force)
				f.core.Before = nil
				if seen < barrier.nth || err == nil {
					t.Fatalf("%v force=%v: seen %d, %v", barrier, force, seen, err)
				}
				want := []string{}
				if barrier.method == "terminal.rm" {
					want = []string{"terminal.rm t1"} // Core itself refuses it
				}
				if got := f.changes(); !slices.Equal(got, want) {
					t.Fatalf("%v force=%v sent %v", barrier, force, got)
				}
				if got := f.register(t).Members["wf-spec"]; got != before {
					t.Fatalf("%v: launch %+v", barrier, got)
				}
				if got := f.terminal(t, "wf-spec"); got.State != "live" || got.Status != "working" {
					t.Fatalf("%v: the live program: %+v", barrier, got)
				}
				if strings.Contains(f.out.String(), "removed") {
					t.Fatalf("%v: %s", barrier, f.out.String())
				}
			})
		}
	}
	// Just after the removal the launch stays retired, and the commands for the
	// old address can still be written.
	t.Run("after terminal.rm", func(t *testing.T) {
		c := newCommandRound(t, true)
		c.seed(keptRecordOf(c.team.Records["wf-spec"]))
		if err := Remove(ctx, c.o, "wf-spec", false); err != nil {
			t.Fatalf("remove: %v %s", err, c.errOut.String())
		}
		c.seed(recovered(c.team.Records["wf-spec"]))
		if err := c.commands("wf-spec", "t1"); err != nil {
			t.Fatalf("commands --old: %v %s", err, c.errOut.String())
		}
		path := strings.TrimSpace(c.out.String())
		data, err := os.ReadFile(filepath.Join(c.dir, path))
		if err != nil || !strings.HasSuffix(path, "-t1-end.txt") || !strings.Contains(string(data), "/hc kill t1\n") {
			t.Fatalf("the file %q: %v\n%s", path, err, data)
		}
		r, err := c.team.Folder.Terminals()
		if err != nil || r.Members["wf-spec"].Address != "" {
			t.Fatalf("launch after the recovery: %v %+v", err, r)
		}
	})
}

func TestObserversStartOnFinished(t *testing.T) {
	ctx := context.Background()
	start := map[string]func(Options) error{
		"add": func(o Options) error { return Add(ctx, o, "wf-spec", "", false) },
		"up":  func(o Options) error { return Up(ctx, o, false) },
	}
	for _, command := range []string{"add", "up"} {
		t.Run(command, func(t *testing.T) {
			f := oneKept(t, true)
			said := f.unchanged(t, command, func() error { return start[command](f.o) })
			for _, want := range []string{
				"wf-spec: cannot verify terminal t1: the program of wf-spec has ended",
				"Run `bin/factory agents remove wf-spec`, then `bin/factory agents add wf-spec`.",
			} {
				if !strings.Contains(said, want) {
					t.Fatalf("%q lacks %q", said, want)
				}
			}

			// The control: without keep the launch is replaced, by add alone.
			f = oneKept(t, false)
			old := f.register(t).Members["wf-spec"]
			if err := start[command](f.o); err != nil {
				t.Fatalf("without keep: %v %s", err, f.errOut.String())
			}
			if got := f.register(t).Members["wf-spec"]; got.ID == old.ID || got.Address == old.Address {
				t.Fatalf("launch not replaced: %+v", got)
			}

			// A foreign live terminal of the same name beside the finished own
			// record keeps the refusal of version 0.10.0.
			f = oneKept(t, false)
			f.core.Set(herdr.Terminal{Address: "t9", Name: "wf-spec", State: "live", Status: "idle", PID: 77, Program: "/bin/sh", CreatedMS: 1})
			said = f.unchanged(t, command, func() error { return start[command](f.o) })
			if want := "wf-spec is in use by another terminal t9; choose another AGENT_PREFIX in factory.env and team.tsv"; !strings.Contains(said, want) {
				t.Fatalf("%q lacks %q", said, want)
			}
		})
	}
}
