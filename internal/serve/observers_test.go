package serve_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// holders is a served round with two idle workers that each hold a step, so
// that one can be changed while the other shows that alerts go on.
type holders struct {
	*coreService
	spec, rev herdr.Terminal
}

func newHolders(t *testing.T) holders {
	t.Helper()
	s := newCoreService(t)
	now := s.clock.Now()
	s.log.addItem(now, "B", "repo")
	s.log.assign(now, "B", "wf-rev", "design")
	s.log.writeLog(s.folder.Dir)
	r := holders{coreService: s, spec: s.prepare("wf-spec", "t1", "idle"), rev: s.prepare("wf-rev", "t2", "idle")}
	s.save()
	return r
}

// run starts serve on the two published terminals and waits until it has read
// both.
func (r holders) run() {
	r.t.Helper()
	r.client.Set(r.spec)
	r.client.Set(r.rev)
	r.start(false)
	r.observed("wf-spec", "idle")
	r.observed("wf-rev", "idle")
}

func (s *coreService) reads(want func(herdr.Projection) bool, desc string) {
	s.t.Helper()
	s.h.waitUntil(func() bool {
		s.h.mu.Lock()
		defer s.h.mu.Unlock()
		return want(s.applied)
	}, desc)
	s.h.waitWatchParked()
}

func (s *coreService) judges(name string, state herdr.State) {
	s.t.Helper()
	s.reads(func(p herdr.Projection) bool { return p.Condition(name).State == state }, "the condition of "+name)
}

// sets publishes the record and waits until serve gives it this condition.
func (s *coreService) sets(t herdr.Terminal, state herdr.State) {
	s.t.Helper()
	s.client.Set(t)
	s.judges(t.Name, state)
}

func kept(t herdr.Terminal) herdr.Terminal { t.Keep = true; return t }

// doubtful has the recorded program with a reason that does not say it lost it.
func doubtful(t herdr.Terminal) herdr.Terminal { t.Reason = "spawn_pending"; return t }

func (s *coreService) keptWarnings() int {
	return strings.Count(s.h.stderr.String(), "factory serve: warning: Core worker wf-spec is kept: ")
}

func (s *coreService) doubts() int {
	return strings.Count(s.h.stderr.String(), "factory serve: warning: cannot verify Core worker wf-spec; suspending its watch\n")
}

func (s *coreService) alerted(name string) int {
	n := 0
	for _, a := range s.h.getAlerts() {
		if strings.Contains(a.title, name) {
			n++
		}
	}
	return n
}

// marked reports whether the saved watch state holds the keep of wf-spec.
func (s *coreService) marked() bool {
	s.t.Helper()
	raw, err := os.ReadFile(filepath.Join(s.folder.Dir, "state", "serve-watch.json"))
	if err != nil {
		s.t.Fatal(err)
	}
	return strings.Contains(string(raw), `"wf-spec": "`+s.reg.Members["wf-spec"].ID+`"`)
}

func TestObserversServeOccurrence(t *testing.T) {
	r := newHolders(t)
	r.run()
	r.sets(kept(r.spec), herdr.Kept)
	// The clock has not moved: the mark was written when the keep started.
	if !r.marked() {
		t.Fatal("the keep was not saved when it started")
	}
	warning := r.h.stderr.String()
	if r.keptWarnings() != 1 || r.doubts() != 0 ||
		!strings.Contains(warning, "keep is set on the terminal t1 of wf-spec") ||
		!strings.Contains(warning, "`bin/factory agents commands wf-spec`") ||
		!strings.Contains(warning, "An agent does not release a worker.") {
		t.Fatalf("warning of the keep: %q", warning)
	}
	r.h.tick(coreStall)
	if r.alerted("wf-spec") != 0 || r.alerted("wf-rev") != 1 {
		t.Fatalf("alerts while wf-spec is kept: %+v", r.h.getAlerts())
	}
	// Further facts of the same keep say nothing new.
	r.client.Report("t1", "working", 20)
	r.observed("wf-rev", "idle")
	r.client.Report("t1", "idle", 21)
	r.h.tick(boardTick)
	if r.keptWarnings() != 1 {
		t.Fatalf("repeated warning: %q", r.h.stderr.String())
	}
	r.sets(r.spec, herdr.Matching)
	if r.marked() {
		t.Fatal("the end of the keep was not saved")
	}
	r.sets(kept(r.spec), herdr.Kept)
	if r.keptWarnings() != 2 || !r.marked() {
		t.Fatalf("a new keep is a new occurrence: %q", r.h.stderr.String())
	}
	r.stop()
}

func TestObserversServeRestart(t *testing.T) {
	restart := func(r holders, change func()) {
		r.t.Helper()
		r.stop()
		if change != nil {
			change()
		}
		r.start(false)
		r.judges("wf-rev", herdr.Matching)
	}
	t.Run("keep, warning, restart", func(t *testing.T) {
		r := newHolders(t)
		r.run()
		r.sets(kept(r.spec), herdr.Kept)
		restart(r, nil)
		r.judges("wf-spec", herdr.Kept)
		r.h.tick(coreStall)
		if r.keptWarnings() != 0 || r.alerted("wf-spec") != 0 || !r.marked() {
			t.Fatalf("after the restart: %q %+v", r.h.stderr.String(), r.h.getAlerts())
		}
		r.stop()
	})
	t.Run("keep, restart, warning", func(t *testing.T) {
		r := newHolders(t)
		r.run()
		restart(r, func() { r.client.Set(kept(r.spec)) })
		r.judges("wf-spec", herdr.Kept)
		if r.keptWarnings() != 1 {
			t.Fatalf("keep found at the start: %q", r.h.stderr.String())
		}
		restart(r, nil)
		r.judges("wf-spec", herdr.Kept)
		if r.keptWarnings() != 0 {
			t.Fatalf("warned again: %q", r.h.stderr.String())
		}
		r.stop()
	})
	t.Run("release and new keep while stopped", func(t *testing.T) {
		r := newHolders(t)
		r.run()
		r.sets(kept(r.spec), herdr.Kept)
		restart(r, func() {
			r.client.Set(r.spec)
			r.client.Set(kept(r.spec))
		})
		r.judges("wf-spec", herdr.Kept)
		if r.keptWarnings() != 0 {
			t.Fatalf("one occurrence was reported twice: %q", r.h.stderr.String())
		}
		r.stop()
	})
}

func TestObserversServeRelease(t *testing.T) {
	// The first measure is one tick short of an alert when the keep starts.
	keptLate := func(t *testing.T) holders {
		r := newHolders(t)
		r.run()
		r.h.tick(coreStall - boardTick)
		r.sets(kept(r.spec), herdr.Kept)
		r.h.tick(coreStall)
		if r.alerted("wf-spec") != 0 {
			t.Fatalf("alert for a kept worker: %+v", r.h.getAlerts())
		}
		return r
	}
	// A new measure starts at the first look after the release.
	measuresAgain := func(r holders) {
		r.t.Helper()
		r.h.tick(coreStall - boardTick)
		if r.alerted("wf-spec") != 0 {
			r.t.Fatalf("the measure from before the keep went on: %+v", r.h.getAlerts())
		}
		r.h.tick(boardTick)
		if r.alerted("wf-spec") != 1 || r.marked() {
			r.t.Fatalf("no new measure: %+v", r.h.getAlerts())
		}
		r.stop()
	}
	t.Run("running", func(t *testing.T) {
		r := keptLate(t)
		r.sets(r.spec, herdr.Matching)
		measuresAgain(r)
	})
	t.Run("across a restart", func(t *testing.T) {
		r := keptLate(t)
		r.stop()
		r.client.Set(r.spec)
		r.start(false)
		r.judges("wf-spec", herdr.Matching)
		measuresAgain(r)
	})
}

func TestObserversServeUnverified(t *testing.T) {
	r := newHolders(t)
	r.run()
	r.sets(kept(r.spec), herdr.Kept)
	// The keep does not use up the warning of a worker that cannot be
	// verified, and a doubt does not end the keep.
	r.sets(doubtful(kept(r.spec)), herdr.Unverified)
	if r.keptWarnings() != 1 || r.doubts() != 1 || !r.marked() {
		t.Fatalf("doubt during a keep: %q", r.h.stderr.String())
	}
	r.sets(kept(r.spec), herdr.Kept)
	if r.keptWarnings() != 1 {
		t.Fatalf("the same keep was reported twice: %q", r.h.stderr.String())
	}
	r.sets(r.spec, herdr.Matching)
	r.h.tick(coreStall - boardTick)
	r.sets(doubtful(r.spec), herdr.Unverified)
	r.h.tick(coreStall)
	if r.alerted("wf-spec") != 0 || r.alerted("wf-rev") != 1 || r.doubts() != 1 {
		t.Fatalf("while wf-spec cannot be verified: %+v %q", r.h.getAlerts(), r.h.stderr.String())
	}
	// What was measured before the doubt does not count.
	r.sets(r.spec, herdr.Matching)
	r.h.tick(coreStall - boardTick)
	if r.alerted("wf-spec") != 0 {
		t.Fatalf("the measure from before the doubt went on: %+v", r.h.getAlerts())
	}
	r.h.tick(boardTick)
	if r.alerted("wf-spec") != 1 {
		t.Fatalf("no new measure: %+v", r.h.getAlerts())
	}
	r.stop()
}

func TestObserversServeListFailure(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(holders)
	}{
		// The worker is missing from the first answer: the complete list
		// still holds its terminal.
		{"label changed before the start", func(r holders) {
			moved := r.spec
			moved.Labels = maps.Clone(moved.Labels)
			delete(moved.Labels, herdr.RoundLabel)
			r.client.Set(moved)
		}},
		{"the list fails", func(r holders) {
			r.client.Before = func(_ context.Context, q herdrtest.Request) error {
				if q.Method == "terminal.list" {
					return herdr.ErrDisconnected
				}
				return nil
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newHolders(t)
			c.setup(r)
			r.client.Set(r.rev)
			r.start(false)
			r.observed("wf-rev", "idle")
			r.reads(func(p herdr.Projection) bool { return p.Member("wf-spec").Presence == herdr.Mismatch }, "wf-spec unverified")
			r.h.tick(coreStall)
			if r.doubts() != 1 || r.keptWarnings() != 0 || r.alerted("wf-spec") != 0 || r.alerted("wf-rev") != 1 {
				t.Fatalf("%q %+v", r.h.stderr.String(), r.h.getAlerts())
			}
			lists := 0
			for _, q := range r.client.Calls() {
				if q.Method == "terminal.list" {
					lists++
				}
			}
			if m := r.snapshot().Member("wf-spec"); lists != 1 || m.Presence != herdr.Mismatch {
				t.Fatalf("%d lists, member %+v", lists, m)
			}
			r.stop()
		})
	}
}
