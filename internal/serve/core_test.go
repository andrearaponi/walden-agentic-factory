package serve_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
)

const coreStall = 4 * time.Second // clock-bound
const boardTick = 200 * time.Millisecond

// Keep the real service loop, file publications, thresholds and lock. The
// sampler's read-only view is captured again after the loop evaluates timers.
type coreService struct {
	t        *testing.T
	folder   *round.Folder
	reg      *round.Register
	client   *herdrtest.Core
	clock    *clocktest.Clock
	log      *eventBuilder
	h        *serveHarness
	snapshot func() herdr.Projection
	applied  herdr.Projection // protected by h.mu; updated after Due, not just after receipt
}

func newCoreService(t *testing.T) *coreService {
	t.Helper()
	scrubServeEnv(t)
	t.Setenv("FACTORY_NOTIFY_SILENT", "1")
	dir := newScratchFactory(t)
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("ROUND=wf-test\nLOCK_DIR="+filepath.Join(dir, "locks")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := round.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	lk, err := f.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	defer lk.Close()
	r, err := lk.Load("one")
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	b := newEventBuilder(t, t0)
	b.addItem(t0, "A", "repo")
	b.assign(t0, "A", "wf-spec", "design")
	b.writeLog(dir)
	return &coreService{t: t, folder: f, reg: r, client: herdrtest.NewCore("one"), clock: clocktest.New(t0), log: b}
}

func (s *coreService) save() {
	s.t.Helper()
	lk, err := s.folder.LockLaunches()
	if err != nil {
		s.t.Fatal(err)
	}
	defer lk.Close()
	if err := lk.Save(s.reg); err != nil {
		s.t.Fatal(err)
	}
}

// prepare does not publish either side of the join.
func (s *coreService) prepare(name, address, word string) herdr.Terminal {
	s.t.Helper()
	role := map[string]string{"wf-spec": "spec", "wf-orchestrator": "orchestrator", "wf-rev": "reviewer", "wf-impl2": "implementer"}[name]
	l, err := s.reg.Reserve(name, role, "pi", "/tools/pi")
	if err != nil {
		s.t.Fatal(err)
	}
	l.Address, l.Phase, l.PID, l.CreatedMS, l.VerifiedMS = address, round.Ready, 100+uint32(len(s.reg.Past)), 10, 11
	s.reg.Members[name] = l
	return herdr.Terminal{Address: address, State: "live", Name: name, Program: l.Program, CWD: s.folder.RealDir, CreatedMS: l.CreatedMS, PID: l.PID, Status: word, StatusMS: 12, Labels: map[string]string{herdr.RoundLabel: s.reg.RoundID, herdr.LaunchLabel: l.ID}}
}

func (s *coreService) start(realExport bool) {
	t := s.t
	t.Helper()
	if !realExport {
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	}
	ready := make(chan struct{})
	s.applied = herdr.Projection{}
	deps := serve.Deps{Herdr: s.client, RunTelemetry: func(ctx context.Context, dir string, opts lifecycle.LoopOptions) error {
		s.snapshot = opts.SampleOpts.Snapshot
		close(ready)
		if realExport {
			return lifecycle.RunLoop(ctx, dir, opts)
		}
		<-ctx.Done()
		return nil
	}}
	deps.OnLoop = func() {
		<-ready
		if s.snapshot != nil {
			s.applied = s.snapshot()
		}
	}
	cfg := serve.Config{Stall: coreStall, LogInterval: boardTick, QuestionAge: coreStall * 2, MergeAge: coreStall * 2, Interval: time.Second, SampleInterval: time.Second} // clock-bound
	s.h = startHarness(t, s.folder.Dir, s.clock, cfg, deps, !realExport)
	select {
	case <-ready:
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("no sample options")
	}
	if s.snapshot == nil {
		t.Fatal("serve did not supply a live snapshot")
	}
	s.h.waitWatchParked()
}

func (s *coreService) observed(name, status string) {
	s.t.Helper()
	s.h.waitUntil(func() bool {
		s.h.mu.Lock()
		defer s.h.mu.Unlock()
		return s.applied.Member(name).Status == status
	}, name+"="+status)
	s.h.waitWatchParked()
}

func (s *coreService) stop() {
	s.t.Helper()
	if err := s.h.stop(); err != nil {
		s.t.Fatal(err)
	}
	if serve.ProbeServe(filepath.Join(s.folder.Dir, "state")) || s.snapshot().Available() {
		s.t.Fatal("stopped service retained lock or live snapshot")
	}

}

func (s *coreService) checkCalls(want int) {
	s.t.Helper()
	n := 0
	for _, q := range s.client.Calls() {
		switch q.Method {
		case "hello":
			if q.Open.CoreID != s.reg.CoreID {
				s.t.Fatalf("unpinned connection: %+v", q)
			}
		case "events.subscribe":
			n++
			if q.Filter != (herdr.Filter{RoundID: s.reg.RoundID}) {
				s.t.Fatalf("wrong filter: %+v", q)
			}
		default:
			s.t.Fatalf("unexpected poll or control: %+v", q)
		}
	}
	if n != want || len(s.client.Calls()) != 2*want {
		s.t.Fatalf("want %d subscriptions, got %+v", want, s.client.Calls())
	}
}

func TestCoreServeRegistrationOrders(t *testing.T) {
	for _, first := range []string{"creation", "registration"} {
		t.Run(first, func(t *testing.T) {
			s := newCoreService(t)
			s.start(false)
			h := s.h
			h.tick(boardTick)
			s.checkCalls(0)
			s.client.Set(s.prepare("wf-rev", "t1", "working"))
			s.save()
			h.tick(boardTick)
			s.observed("wf-rev", "working")
			worker := s.prepare("wf-spec", "t2", "idle")
			if first == "creation" {
				s.client.Set(worker)
				// This later fact proves created was consumed before publication.
				s.client.Report("t1", "blocked", 56)
				s.observed("wf-rev", "blocked")
				h.tick(coreStall)
				if len(h.getAlerts()) != 0 {
					t.Fatal("unregistered terminal triggered alert")
				}
				s.save()
				h.tick(boardTick)
				if m := s.snapshot().Member("wf-spec"); m.Presence != herdr.Live || m.Status != "idle" {
					t.Fatalf("lost creation before registration: %+v", m)
				}
			} else {
				s.save()
				h.tick(boardTick)
				if m := s.snapshot().Member("wf-spec"); m.Presence != herdr.Pending {
					t.Fatalf("a later binding was called gone: %+v", m)
				}
				h.tick(coreStall)
				if len(h.getAlerts()) != 0 {
					t.Fatal("pending registration triggered alert")
				}
				s.client.Set(worker)
				s.observed("wf-spec", "idle")
			}
			h.tick(coreStall - boardTick)
			if len(h.getAlerts()) != 0 {
				t.Fatal("measure predates verified registration")
			}
			h.tick(boardTick)
			if a := h.getAlerts(); len(a) != 1 || !strings.Contains(a[0].title, "wf-spec") {
				t.Fatalf("stall: %+v", a)
			}
			// A late fact cannot revive a removed launch.
			if err := s.reg.Retire("wf-spec", 100); err != nil {
				t.Fatal(err)
			}
			s.save()
			h.tick(boardTick)
			s.client.Report("t2", "done", 27)
			s.client.Report("t1", "error", 60)
			s.observed("wf-rev", "error")
			h.tick(coreStall)
			if a := h.getAlerts(); len(a) != 1 || s.snapshot().Member("wf-spec").Presence == herdr.Live {
				t.Fatalf("retired launch received alert %+v", a)
			}
			worker.State = "finished"
			s.client.Set(worker)
			replacement := s.prepare("wf-spec", "t3", "idle")
			s.save()
			h.tick(boardTick)
			if m := s.snapshot().Member("wf-spec"); m.Address != "t3" || m.Presence != herdr.Pending {
				t.Fatalf("replacement not pending before creation: %+v", m)
			}
			s.client.Set(replacement)
			h.tick(boardTick)
			s.observed("wf-spec", "idle")
			if m := s.snapshot().Member("wf-spec"); m.Address != "t3" || m.LaunchID == worker.Labels[herdr.LaunchLabel] {
				t.Fatalf("still following old launch: %+v", m)
			}
			h.tick(coreStall)
			if len(h.getAlerts()) != 2 {
				t.Fatal("replacement did not get a distinct stall measure")
			}
			s.stop()
			s.checkCalls(1)
		})
	}
}

func TestCoreServeSnapshotReplacement(t *testing.T) {
	s := newCoreService(t)
	worker := s.prepare("wf-spec", "t1", "idle")
	peer := s.prepare("wf-rev", "t2", "idle")
	s.client.Set(worker)
	s.client.Set(peer)
	s.save()
	s.start(false)
	s.observed("wf-spec", "idle")
	h := s.h
	h.tick(coreStall - boardTick)
	fact := func(e herdr.Event) { s.client.Publish(s.reg.RoundID, e) }
	missed := func(seq uint64, term herdr.Terminal) {
		fact(herdr.Event{Kind: "missed", Seq: seq, Missed: &herdr.Snapshot{Seq: seq, Terminals: []herdr.Terminal{term, peer}}})
	}
	// This binding was published since the last log tick. The new
	// snapshot, unlike the old cache, settles its absence immediately.
	s.prepare("wf-impl2", "t3", "working")
	s.save()
	worker.Status = "working"
	missed(40, worker)
	fact(herdr.Event{Kind: "status", Seq: 39, Address: "t1", Status: "idle", StatusMS: 12})
	fact(herdr.Event{Kind: "status", Seq: 40, Address: "t1", Status: "done"})
	fact(herdr.Event{Kind: "status", Seq: 42, Address: "t2", Status: "error"})
	s.observed("wf-rev", "error")
	if m := s.snapshot().Member("wf-spec"); m.Status != "working" {
		t.Fatalf("stale event undid replacement snapshot: %+v", m)
	}
	if m := s.snapshot().Member("wf-impl2"); m.Presence != herdr.Absent || m.Address != "t3" {
		t.Fatalf("missed was joined with an old registration: %+v", m)
	}
	h.tick(boardTick)
	if len(h.getAlerts()) != 0 {
		t.Fatal("stale free spell")
	}
	worker.Status, worker.Turn, worker.StatusMS = "done", 1, 44
	missed(50, worker)
	s.observed("wf-spec", "done")
	h.tick(coreStall / 2)
	fact(herdr.Event{Kind: "heartbeat", Seq: 90})
	fact(herdr.Event{Kind: "status", Seq: 51, Address: "t1", Status: "idle", StatusMS: 45})
	s.observed("wf-spec", "idle")
	h.tick(coreStall / 2)
	if len(h.getAlerts()) != 1 {
		t.Fatal("heartbeat or done to idle restarted timer")
	}
	worker.Status, worker.StatusMS = "idle", 45
	missed(55, worker)
	fact(herdr.Event{Kind: "status", Seq: 56, Address: "t2", Status: "working"})
	s.observed("wf-rev", "working")
	h.tick(coreStall)
	if len(h.getAlerts()) != 1 {
		t.Fatal("unchanged snapshot repeated alert")
	}
	fact(herdr.Event{Kind: "status", Seq: 57, Address: "t1", Status: "done", StatusMS: 46})
	s.observed("wf-spec", "done")
	fact(herdr.Event{Kind: "labels", Seq: 58, Address: "t1", Labels: map[string]string{"factory.round": "other"}})
	h.waitUntil(func() bool { return s.snapshot().Member("wf-spec").Presence == herdr.Mismatch }, "label exit")
	h.tick(coreStall)
	if len(h.getAlerts()) != 1 {
		t.Fatal("alert on label exit")
	}
	fact(herdr.Event{Kind: "labels", Seq: 59, Address: "t1", Labels: worker.Labels, Record: &worker})
	s.observed("wf-spec", "idle")
	h.tick(coreStall)
	if len(h.getAlerts()) != 2 {
		t.Fatal("re-entry with complete record not observed")
	}
	s.stop()
	s.checkCalls(1)
}

func TestCoreServeReplacementSpells(t *testing.T) {
	s := newCoreService(t)
	old := s.prepare("wf-spec", "t1", "idle")
	s.client.Set(old)
	s.save()
	s.start(false)
	s.observed("wf-spec", "idle")
	s.h.tick(coreStall - boardTick)
	s.stop()
	// No service observed removal. Both launches have occurrence one and
	// identical status, turn and status time; their IDs distinguish the spells.
	if err := s.reg.Retire(old.Name, 50); err != nil {
		t.Fatal(err)
	}
	old.State = "finished"
	s.client.Set(old)
	fresh := s.prepare("wf-spec", "t2", "idle")
	s.client.Set(fresh)
	s.save()
	s.start(false)
	s.observed("wf-spec", "idle")
	h := s.h
	h.tick(boardTick)
	if a := h.getAlerts(); len(a) != 0 {
		t.Fatalf("replacement inherited the retired launch's stall measure: %+v", a)
	}
	s.client.Report("t1", "blocked", 45)
	h.tick(coreStall - boardTick)
	if a := h.getAlerts(); len(a) != 1 {
		t.Fatalf("replacement did not receive one new timer: %+v", a)
	}
	s.stop()
	s.start(false)
	s.observed("wf-spec", "idle")
	h = s.h
	h.tick(coreStall)
	if len(h.getAlerts()) != 0 {
		t.Fatal("restart repeated the same alert")
	}
	s.client.Report("t2", "done", 20)
	s.observed("wf-spec", "done")
	h.tick(coreStall)
	if len(h.getAlerts()) != 1 {
		t.Fatal("idle to done did not start a new measure")
	}
	s.client.Report("t2", "working", 21)
	s.observed("wf-spec", "working")
	s.client.Report("t2", "idle", 22)
	s.observed("wf-spec", "idle")
	s.log.hold(s.clock.Now())
	s.log.writeLog(s.folder.Dir)
	h.tick(coreStall)
	s.log.resume(s.clock.Now())
	s.log.writeLog(s.folder.Dir)
	h.tick(boardTick)
	h.tick(coreStall - boardTick)
	if len(h.getAlerts()) != 1 {
		t.Fatal("hold counted towards stall")
	}
	h.tick(boardTick)
	if len(h.getAlerts()) != 2 {
		t.Fatal("resume did not restart the measure")
	}
	s.stop()
	s.checkCalls(3)
	raw, err := os.ReadFile(filepath.Join(s.folder.Dir, "state", "serve-watch.json"))
	if err != nil || !bytes.Contains(raw, []byte(`"version": 2`)) || !bytes.Contains(raw, []byte(fresh.Labels[herdr.LaunchLabel])) || bytes.Contains(raw, []byte(old.Labels[herdr.LaunchLabel])) {
		t.Fatalf("watch identity: %s %v", raw, err)
	}
}
