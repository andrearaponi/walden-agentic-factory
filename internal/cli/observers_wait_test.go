package cli

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// suspended is the whole warning of version 0.10.0 for a worker that a wait
// cannot verify. A search of the tests found none that held it.
const suspended = "factory: warning: Herdr Core: cannot verify wf-implementer; suspending its watch\n"

const (
	gone      = "agent wf-spec: gone"
	stalledAt = "agent wf-spec: free for 20 min, holds A design since 20:41"
)

// edit changes the record of a worker in Core. Later reports keep the change.
func (f *fixture) edit(name string, change func(*herdr.Terminal)) {
	record := f.rig.Records[name]
	record.Labels = maps.Clone(record.Labels)
	change(&record)
	f.rig.Records[name] = record
	f.herdr.Set(record)
}

// editing is edit while a wait runs, which has acted on it on return.
func (f *fixture) editing(w *running, name string, change func(*herdr.Terminal)) {
	f.t.Helper()
	before := w.clock.Count(tick)
	f.edit(name, change)
	w.ticked(before)
}

func keep(on bool) func(*herdr.Terminal) { return func(r *herdr.Terminal) { r.Keep = on } }

// kept checks that a wait ended with the report of one kept worker alone.
func (f *fixture) keptReport(r result, name string) {
	f.t.Helper()
	address := f.rig.Records[name].Address
	reports := reportsOf(r.stdout)
	if r.code != 0 || len(reports) != 1 ||
		!strings.HasPrefix(reports[0], fmt.Sprintf("agent %s: kept: keep is set on the terminal %s of %s, ", name, address, name)) ||
		!strings.Contains(reports[0], "A person releases it: `bin/factory agents commands "+name+"`") ||
		!strings.HasSuffix(reports[0], "An agent does not release a worker.") ||
		!strings.Contains(r.stdout, " "+name+"=kept") {
		f.t.Fatalf("no report of the kept %s: %d %q %q", name, r.code, r.stdout, r.stderr)
	}
}

// ends runs a wait of a minute to its end.
func (f *fixture) ends(pane string) result {
	f.t.Helper()
	w := f.start(pane, "--limit", "60")
	w.advance(time.Minute) // clock-bound
	return w.result()
}

// noReport runs a wait to its limit, with no report, and checks its status line.
func (f *fixture) noReport(pane, status string) result {
	f.t.Helper()
	r := f.ends(pane)
	if r.code != 0 || len(reportsOf(r.stdout)) != 0 || !strings.Contains(r.stdout, status) {
		f.t.Fatalf("want no report and %s: %d %q %q", status, r.code, r.stdout, r.stderr)
	}
	return r
}

// remember takes the records as Core has them, so that an edit starts from what
// the fixture reported.
func (f *fixture) remember() {
	f.t.Helper()
	session, err := f.herdr.Open(context.Background(), herdr.OpenOptions{})
	if err != nil {
		f.t.Fatal(err)
	}
	defer session.Close()
	for name, record := range f.rig.Records {
		if f.rig.Records[name], err = session.Get(context.Background(), record.Address); err != nil {
			f.t.Fatal(err)
		}
	}
}

// at2050 is a fixture in which every agent works, with its clock at 20:50.
func at2050(t *testing.T) *fixture {
	t.Helper()
	f := waiting(t)
	f.remember()
	f.clock = clocktest.New(clockTime(20, 50))
	return f
}

var whens = []string{"before the wait", "while it runs", "between two waits"}

// during applies a change at one of the three times, and returns the wait that
// sees it first.
func (f *fixture) during(when, pane string, apply func(), live func(*running)) *running {
	f.t.Helper()
	switch when {
	case "before the wait":
		apply()
		return f.start(pane, "--limit", "3600")
	case "while it runs":
		w := f.start(pane, "--limit", "3600")
		before := w.clock.Count(tick)
		if live != nil {
			live(w)
		} else {
			apply()
		}
		w.ticked(before)
		return w
	}
	if r := f.ends(pane); r.code != 0 {
		f.t.Fatal(r)
	}
	apply()
	return f.start(pane, "--limit", "3600")
}

func TestObserversWaitKept(t *testing.T) {
	steps := map[string]func(*fixture){
		"open": func(f *fixture) { f.assignedAt(clockTime(20, 41), "A", "wf-spec", "design") },
		"BLOCKED": func(f *fixture) {
			f.assignedAt(clockTime(20, 41), "A", "wf-spec", "design")
			f.put("wf-spec", "step.blocked", "A", map[string]any{"step": "design", "reason": "x"}, "")
		},
		"PAUSED": func(f *fixture) {
			f.assignedAt(clockTime(20, 41), "A", "wf-spec", "design")
			f.put("wf-spec", "step.paused", "A", map[string]any{"step": "design"}, "")
		},
		"none": func(*fixture) {},
		"held": func(f *fixture) { f.put("assistant", "round.hold", "", map[string]any{}, "") },
	}
	for _, state := range []string{"idle", "working", "blocked", "error", ""} {
		for step, prepare := range steps {
			for _, when := range whens {
				t.Run(fmt.Sprintf("%q, step %s, %s", state, step, when), func(t *testing.T) {
					f := at2050(t)
					prepare(f)
					f.ok(pOrch, "inbox")
					held := func() {
						f.edit("wf-spec", func(r *herdr.Terminal) { r.Keep, r.Status, r.StatusMS = true, state, 500 })
					}
					f.keptReport(f.during(when, pOrch, held, nil).result(), "wf-spec")
					// The next wait does not repeat it, and its line still says it.
					f.noReport(pOrch, "wf-spec=kept")
				})
			}
		}
	}
	t.Run("again after a release, and the others stay watched", func(t *testing.T) {
		f := at2050(t)
		f.edit("wf-spec", keep(true))
		f.keptReport(f.ends(pOrch), "wf-spec")
		w := f.start(pOrch, "--limit", "3600")
		f.becomes(w, "wf-tester", "blocked", 600)
		if got := reportsOf(w.result().stdout); !slices.Equal(got, []string{"agent wf-tester: blocked"}) {
			t.Fatalf("reports %q", got)
		}
		f.edit("wf-spec", keep(false))
		f.noReport(pOrch, "wf-spec=working")
		f.edit("wf-spec", keep(true))
		f.keptReport(f.ends(pOrch), "wf-spec")
	})
}

func TestObserversWaitKeptOrchestrator(t *testing.T) {
	const warning = "factory: warning: Herdr Core: wf-spec is kept: keep is set on the terminal "
	warned := func(t *testing.T, r result, times int) {
		t.Helper()
		if strings.Count(r.stderr, "warning") != times || times > 0 && !strings.Contains(r.stderr, warning) {
			t.Fatalf("%d warnings wanted: %q", times, r.stderr)
		}
	}
	t.Run("a worker is warned about once", func(t *testing.T) {
		f := at2050(t)
		f.edit("wf-spec", keep(true))
		warned(t, f.noReport(noPane, "wf-spec=kept"), 1)
		warned(t, f.noReport(noPane, "wf-spec=kept"), 0)
		// Released and kept again with no wait to see it: the same occurrence.
		f.edit("wf-spec", keep(false))
		f.edit("wf-spec", keep(true))
		warned(t, f.noReport(noPane, "wf-spec=kept"), 0)
		// A release that a wait saw ends it.
		w := f.start(noPane, "--limit", "60")
		f.editing(w, "wf-spec", keep(false))
		f.editing(w, "wf-spec", keep(true))
		w.advance(time.Minute) // clock-bound
		warned(t, w.result(), 1)
	})
	for _, round := range []string{"open", "held"} {
		t.Run("a kept orchestrator, "+round+" round", func(t *testing.T) {
			f := at2050(t)
			if round == "held" {
				f.put("assistant", "round.hold", "", map[string]any{}, "")
				f.ok(noPane, "inbox")
			}
			f.edit(orch, keep(true))
			w := f.start(noPane, "--limit", "3600")
			r := w.result()
			f.keptReport(r, orch)
			warned(t, r, 0)
			warned(t, f.noReport(noPane, orch+"=kept"), 0)
		})
	}
	t.Run("the measure starts again after the release", func(t *testing.T) {
		f := at2050(t)
		f.edit(orch, func(r *herdr.Terminal) { r.Keep, r.Status, r.StatusMS = true, "idle", 300 })
		f.keptReport(f.start(noPane, "--limit", "7200").result(), orch)
		w := f.start(noPane, "--limit", "7200")
		w.advance(30 * time.Minute) // clock-bound
		w.goesOn()
		f.editing(w, orch, keep(false))
		reportsAt(w, clockTime(22, 5), "agent "+orch+": free for 45 min with no wait running")
	})
}

func TestObserversWaitRelease(t *testing.T) {
	// stalls has wf-spec free with its step open, kept and reported as such.
	stalls := func(t *testing.T) *fixture {
		t.Helper()
		f := held(t)
		f.remember()
		f.ok(pOrch, "inbox")
		f.edit("wf-spec", keep(true))
		f.keptReport(f.start(pOrch, "--limit", "7200").result(), "wf-spec")
		return f
	}
	t.Run("in the same wait", func(t *testing.T) {
		f := stalls(t)
		w := f.start(pOrch, "--limit", "7200")
		w.advance(30 * time.Minute) // clock-bound
		w.goesOn()
		f.editing(w, "wf-spec", keep(false))
		reportsAt(w, clockTime(21, 40), stalledAt)
	})
	t.Run("in a later wait", func(t *testing.T) {
		f := stalls(t)
		f.clock.Advance(30 * time.Minute) // clock-bound
		f.edit("wf-spec", keep(false))
		reportsAt(f.start(pOrch, "--limit", "7200"), clockTime(21, 40), stalledAt)
	})
	blocked := []string{"agent wf-spec: blocked"}
	t.Run("blocked after its release, same wait", func(t *testing.T) {
		f := stalls(t)
		w := f.start(pOrch, "--limit", "7200")
		f.editing(w, "wf-spec", keep(false))
		f.becomes(w, "wf-spec", "blocked", 700)
		if got := reportsOf(w.result().stdout); !slices.Equal(got, blocked) {
			t.Fatalf("reports %q", got)
		}
	})
	t.Run("blocked after its release, later wait", func(t *testing.T) {
		f := stalls(t)
		f.edit("wf-spec", func(r *herdr.Terminal) { r.Keep, r.Status, r.StatusMS = false, "blocked", 700 })
		if got := reportsOf(f.start(pOrch, "--limit", "7200").result().stdout); !slices.Equal(got, blocked) {
			t.Fatalf("reports %q", got)
		}
	})
	t.Run("an earlier block is not repeated", func(t *testing.T) {
		f := at2050(t)
		f.edit("wf-spec", func(r *herdr.Terminal) { r.Status, r.StatusMS = "blocked", 600 })
		if got := reportsOf(f.start(pOrch, "--limit", "60").result().stdout); !slices.Equal(got, blocked) {
			t.Fatalf("reports %q", got)
		}
		f.edit("wf-spec", keep(true))
		f.keptReport(f.ends(pOrch), "wf-spec")
		f.edit("wf-spec", keep(false))
		f.noReport(pOrch, "wf-spec=blocked")
	})
}

func TestObserversWaitEnded(t *testing.T) {
	ends := map[string]func(*herdr.Terminal){
		"exit": func(r *herdr.Terminal) { r.State, r.Status, r.FinishedMS = "finished", "", 1001 },
		"kill": func(r *herdr.Terminal) {
			r.State, r.Status, r.Reason, r.FinishedMS = "finished", "", "killed", 1001
		},
		"loss":           func(r *herdr.Terminal) { r.Reason = "signaled" },
		"loss announced": nil,
		"replacement":    func(r *herdr.Terminal) { r.PID, r.CreatedMS = 999, r.CreatedMS+5 },
	}
	for name, end := range ends {
		for _, kept := range []bool{false, true} {
			for _, when := range whens {
				for _, reported := range []bool{false, true} {
					if reported && !kept || end == nil && when != "while it runs" {
						continue
					}
					t.Run(fmt.Sprintf("%s, keep %v, %s, keep reported %v", name, kept, when, reported), func(t *testing.T) {
						f := at2050(t)
						if reported {
							f.edit("wf-spec", keep(true))
							f.keptReport(f.ends(pOrch), "wf-spec")
						}
						address := f.rig.Records["wf-spec"].Address
						apply := func() {
							f.edit("wf-spec", func(r *herdr.Terminal) {
								end(r)
								r.Keep = kept
							})
						}
						var announce func(*running)
						if end == nil {
							announce = func(*running) {
								f.herdr.Publish(f.rig.Register.RoundID, herdr.Event{Kind: "lost", Seq: 1000, Address: address})
							}
						}
						r := f.during(when, pOrch, apply, announce).result()
						if got := reportsOf(r.stdout); !slices.Equal(got, []string{gone}) || !strings.Contains(r.stdout, "wf-spec=gone") {
							t.Fatalf("reports %q %q", got, r.stderr)
						}
						if end == nil {
							return
						}
						f.noReport(pOrch, "wf-spec=gone")
						// Core brings it back as a new process.
						f.edit("wf-spec", func(r *herdr.Terminal) {
							r.State, r.Status, r.Reason, r.PID, r.Keep = "live", "working", "", 777, false
						})
						f.noReport(pOrch, "wf-spec=gone")
					})
				}
			}
		}
	}
}

func TestObserversWaitReplaced(t *testing.T) {
	replace := func(r *herdr.Terminal) { r.PID++ }
	for _, when := range whens[:2] {
		t.Run(when, func(t *testing.T) {
			f := at2050(t)
			w := f.during(when, pOrch, func() { f.edit("wf-spec", replace) }, nil)
			// No time passes: the first look tells it.
			r := w.result()
			if got := reportsOf(r.stdout); !slices.Equal(got, []string{gone}) || !strings.Contains(r.stdout, "wf-spec=gone") || r.stderr != "" {
				t.Fatalf("reports %q in %q %q", got, r.stdout, r.stderr)
			}
		})
	}
	t.Run("a wait of the assistant", func(t *testing.T) {
		f := at2050(t)
		f.edit("wf-spec", replace)
		if r := f.noReport(noPane, "wf-spec=gone"); r.stderr != "" {
			t.Fatalf("a warning: %q", r.stderr)
		}
	})
}

func TestObserversWaitUnverified(t *testing.T) {
	noPID := func(r *herdr.Terminal) { r.PID = 0 }
	line := "nothing new after 60 s\n" + statuses("wf-implementer", "not asked")
	t.Run("one warning in each wait", func(t *testing.T) {
		f := at2050(t)
		f.edit("wf-implementer", noPID)
		for range [2]int{} {
			f.ends(pOrch).want(t, 0, line, suspended)
		}
	})
	t.Run("the assistant, past its stall limit", func(t *testing.T) {
		f := at2050(t)
		f.edit(orch, func(r *herdr.Terminal) { r.PID, r.Status = 0, "idle" })
		w := f.start(noPane, "--limit", "2400")
		w.advance(30 * time.Minute) // clock-bound
		w.goesOn()
		w.advance(10 * time.Minute) // clock-bound
		r := w.result()
		if len(reportsOf(r.stdout)) != 0 || !strings.Contains(r.stdout, orch+"=not asked") ||
			strings.Count(r.stderr, "warning") != 1 || !strings.Contains(r.stderr, "cannot verify "+orch) {
			t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
		}
	})
	// free has wf-spec free with its step open since the start of a wait.
	free := func(t *testing.T) *fixture {
		t.Helper()
		f := held(t)
		f.remember()
		f.ok(pOrch, "inbox")
		return f
	}
	t.Run("verified again, the measure goes on", func(t *testing.T) {
		f := free(t)
		pid := f.rig.Records["wf-spec"].PID
		w := f.start(pOrch, "--limit", "7200")
		w.advance(10 * time.Minute) // clock-bound
		f.editing(w, "wf-spec", noPID)
		w.advance(9 * time.Minute) // clock-bound
		f.editing(w, "wf-spec", func(r *herdr.Terminal) { r.PID = pid })
		reportsAt(w, clockTime(21, 10), stalledAt)
	})
	t.Run("released, the measure starts again", func(t *testing.T) {
		f := free(t)
		w := f.start(pOrch, "--limit", "7200")
		w.advance(10 * time.Minute) // clock-bound
		f.editing(w, "wf-spec", keep(true))
		f.keptReport(w.result(), "wf-spec")
		later := f.start(pOrch, "--limit", "7200")
		later.advance(10 * time.Minute) // clock-bound
		f.editing(later, "wf-spec", keep(false))
		reportsAt(later, clockTime(21, 30), stalledAt)
	})
	t.Run("a loss that Core announces, without a PID", func(t *testing.T) {
		f := at2050(t)
		f.edit("wf-spec", noPID)
		w := f.start(pOrch, "--limit", "3600")
		before := w.clock.Count(tick)
		f.herdr.Publish(f.rig.Register.RoundID, herdr.Event{Kind: "lost", Seq: 1000, Address: f.rig.Records["wf-spec"].Address})
		w.ticked(before)
		if got := reportsOf(w.result().stdout); !slices.Equal(got, []string{gone}) {
			t.Fatalf("reports %q", got)
		}
	})
}

func TestObserversWaitListFailure(t *testing.T) {
	f := at2050(t)
	ctx := context.Background()
	session, err := f.herdr.Open(ctx, herdr.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	missing := f.rig.Records["wf-implementer"].Address
	if _, err := session.Kill(ctx, missing); err != nil {
		t.Fatal(err)
	}
	if err := session.Remove(ctx, missing); err != nil {
		t.Fatal(err)
	}
	session.Close()
	lists := 0
	f.herdr.Before = func(_ context.Context, q herdrtest.Request) error {
		if q.Method == "terminal.list" {
			lists++
			return herdr.ErrDisconnected
		}
		return nil
	}
	w := f.start(pOrch, "--limit", "3600")
	f.becomes(w, "wf-spec", "blocked", 600)
	r := w.result()
	if got := reportsOf(r.stdout); !slices.Equal(got, []string{"agent wf-spec: blocked"}) || lists != 1 ||
		!strings.Contains(r.stdout, "wf-implementer=not asked") || r.stderr != suspended {
		t.Fatalf("reports %q after %d lists: %q %q", got, lists, r.stdout, r.stderr)
	}
}
