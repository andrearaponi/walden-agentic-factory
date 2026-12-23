package serve_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

const (
	stallAge    = 2 * time.Minute // clock-bound
	questionAge = 3 * time.Minute // clock-bound
	mergeAge    = 4 * time.Minute // clock-bound
)

var (
	stallAlert    = recordedAlert{"Stalled agent: wf-spec (A design)", "agent wf-spec: free for 2 min, holds A design since 12:00"}
	questionAlert = recordedAlert{"Blocking question 1 (A, operator)", "question 1 for operator (item A): open for 3 min"}
	mergeAlert    = recordedAlert{"Merge request waiting: B (repo)", "merge request for B (repo): waiting for 4 min"}
)

func (s *coreService) startBoard() {
	s.t.Helper()
	cfg := serve.Config{Stall: stallAge, QuestionAge: questionAge, MergeAge: mergeAge, Interval: time.Second, SampleInterval: time.Second} // clock-bound
	s.log.writeLog(s.folder.Dir)
	// The harness counts every short wait as the board loop's timer. The real
	// telemetry loop takes the controlled clock directly, so that its own waits,
	// down to zero, never stand in for that timer.
	// The loop is ready once it has written its PID and ended its first round.
	ready := make(chan struct{})
	signalReady := sync.OnceFunc(func() { close(ready) })
	state := filepath.Join(s.folder.Dir, "state", "telemetry")
	telemetryLoop := func(ctx context.Context, dir string, opts lifecycle.LoopOptions) error {
		opts.After = s.clock.After
		opts.SampleOpts.After = s.clock.After
		opts.OnTick = func() {
			if telemetry.ReadPID(state) == os.Getpid() {
				signalReady()
			}
		}
		return lifecycle.RunLoop(ctx, dir, opts)
	}
	deps := serve.Deps{Herdr: s.client, RunTelemetry: telemetryLoop}
	enabled := telemetry.DisabledReason(telemetry.ReadSettings(s.folder.Dir, telemetry.Options{})) == ""
	if enabled {
		// serve starts its board loop early when it does not start the telemetry
		// loop itself. Hold the board's first round until the loop is ready: its
		// first sample then precedes the team's state, which only a later sample
		// can observe.
		deps.OnLoop = sync.OnceFunc(func() {
			select {
			case <-ready:
			case <-time.After(5 * time.Second): // clock-bound
			}
		})
	}
	s.h = startHarness(s.t, s.folder.Dir, s.clock, cfg, deps, true)
	if enabled {
		s.h.waitUntil(func() bool {
			select {
			case <-ready:
				return true
			default:
				return false
			}
		}, "telemetry loop")
	}
	if len(s.reg.Members) > 0 {
		s.h.heartbeat = s.reg.RoundID
		s.h.waitLoops(2)
	}
	s.h.waitWatchParked()
}

// Advance only from a parked board loop, with no outstanding events. Keep
// clock ticks and heartbeat observations separate even under the race detector.
func (h *serveHarness) advanceBoard(d time.Duration) {
	h.t.Helper()
	for d > 0 {
		h.waitWatchParked()
		if h.heartbeat != "" {
			n := h.loopCount()
			h.herdr.Publish(h.heartbeat, herdr.Event{Kind: "heartbeat"})
			h.waitLoops(n + 1)
			h.waitWatchParked()
		}
		step := min(d, 20*time.Second) // clock-bound
		n := h.loopCount()
		h.clk.Advance(step)
		h.waitLoops(n + 1)
		h.waitWatchParked()
		d -= step
	}
}

func (h *serveHarness) expectBoard(want ...recordedAlert) {
	h.t.Helper()
	h.waitWatchParked()
	if got := h.getAlerts(); !reflect.DeepEqual(got, want) {
		h.t.Fatalf("at %s, got %+v want %+v; %s", h.clk.Now(), got, want, h.stderr.String())
	}
}
func (h *serveHarness) stopBoard() {
	h.t.Helper()
	if err := h.stop(); err != nil {
		h.t.Fatal(err)
	}
}
func (s *coreService) watchDisk() *serve.WatchState {
	s.t.Helper()
	raw, err := os.ReadFile(filepath.Join(s.folder.Dir, "state", "serve-watch.json"))
	if err != nil {
		s.t.Fatal(err)
	}
	w, err := serve.ReadWatchState(raw)
	if err != nil {
		s.t.Fatal(err)
	}
	return w
}

func TestSlimBoardServeIdle(t *testing.T)       { serveIdle(t, false) }
func TestSlimBoardServeIdleResume(t *testing.T) { serveIdle(t, true) }
func serveIdle(t *testing.T, resume bool) {
	s := newCoreService(t) // telemetry off: sampling must not contribute merge scans
	s.client.Set(s.prepare("wf-spec", "t1", "working"))
	s.save()
	if resume {
		at := s.clock.Now()
		s.log.addItem(at, "B", "repo")
		s.log.mergeRequested(at, "B", "repo", "1111111", "2222222")
		s.log.hold(at)
		s.log.resume(at)
	}
	s.startBoard()
	h := s.h
	for i := 0; i < 5; i++ {
		if i%2 == 0 {
			h.tickOnce(boardTick)
		} else {
			before := h.loopCount()
			s.client.Publish(s.reg.RoundID, herdr.Event{Kind: "heartbeat"})
			h.waitLoops(before + 1)
		}
		h.expectBoard()
	}
	h.stopBoard()
	if h.stderr.String() != "" {
		t.Fatal(h.stderr)
	}
}

func TestSlimBoardServeLive(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("telemetry=%t", enabled), func(t *testing.T) {
			s := newCoreService(t)
			var col *telemetrytest.Collector
			if enabled {
				col = telemetrytest.NewCollector(t)
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
				t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
			}
			s.client.Set(s.prepare("wf-spec", "t1", "idle"))
			s.save()
			at := s.clock.Now()
			s.log.askQuestion(at, 1, "A", "operator", true)
			s.log.addItem(at, "B", "repo")
			s.log.mergeRequested(at, "B", "repo", "1111111", "2222222")
			s.startBoard()
			h := s.h
			if enabled {
				h.waitUntil(func() bool { return s.clock.Count(time.Second) >= 1 }, "first sample") // clock-bound
			}
			var want []recordedAlert
			for i, deadline := range []time.Duration{stallAge, questionAge, mergeAge} {
				h.advanceBoard(at.Add(deadline).Sub(s.clock.Now()) - boardTick)
				h.expectBoard(want...)
				h.advanceBoard(boardTick)
				want = append(want, []recordedAlert{stallAlert, questionAlert, mergeAlert}[i])
				h.expectBoard(want...)
			}
			h.advanceBoard(mergeAge)
			h.expectBoard(want...)
			if enabled {
				h.waitUntil(func() bool { return sampledAgent(col, "wf-spec", "idle") }, "live sample")
			}
			h.stopBoard()
			w := s.watchDisk()
			if !w.Agents["wf-spec"].Spell.Reported[3] || !w.Questions[1] || !w.Merges[serve.MergeKey{Item: "B", Repo: "repo", FirstRequestSeq: 6}] {
				t.Fatalf("missing records: %+v", w)
			}
			s.startBoard()
			s.h.advanceBoard(mergeAge)
			s.h.expectBoard()
			s.h.stopBoard()
		})
	}
	for _, change := range []string{"recheck", "cancel", "resume"} {
		t.Run(change, func(t *testing.T) {
			s := newCoreService(t)
			at := s.clock.Now()
			s.log.addItem(at, "B", "repo")
			s.log.mergeRequested(at, "B", "repo", "1111111", "2222222")
			s.startBoard()
			h := s.h
			h.tick(stallAge)
			switch change {
			case "recheck":
				s.log.mergeRequested(s.clock.Now(), "B", "repo", "1111111", "3333333")
			case "cancel":
				s.log.assign(s.clock.Now(), "B", "wf-spec", "design")
			case "resume":
				s.log.hold(s.clock.Now())
				s.log.resume(s.clock.Now())
				at = s.clock.Now().Add(boardTick)
			}
			s.log.writeLog(s.folder.Dir)
			h.tick(boardTick)
			h.tick(at.Add(mergeAge).Sub(s.clock.Now()) - boardTick)
			h.expectBoard()
			h.tick(boardTick)
			if change == "cancel" {
				h.expectBoard()
			} else {
				h.expectBoard(mergeAlert)
				if !s.watchDisk().Merges[serve.MergeKey{Item: "B", Repo: "repo", FirstRequestSeq: 5}] {
					t.Fatal("lost first request")
				}
			}
			h.stopBoard()
		})
	}
	for _, change := range []string{"working", "replace"} {
		for _, before := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s-before=%t", change, before), func(t *testing.T) {
				s := newCoreService(t)
				old := s.prepare("wf-spec", "t1", "idle")
				s.client.Set(old)
				s.save()
				s.startBoard()
				h := s.h
				h.tick(stallAge - boardTick)
				h.expectBoard()
				var want []recordedAlert
				if !before {
					h.tick(boardTick)
					want = append(want, stallAlert)
					h.expectBoard(want...)
				}
				if change == "working" {
					h.transition("t1", "working", 21)
					h.tick(stallAge)
					h.expectBoard(want...)
					h.transition("t1", "idle", 22)
				} else {
					if err := s.reg.Retire("wf-spec", 50); err != nil {
						t.Fatal(err)
					}
					s.save()
					h.tick(boardTick)
					h.expectBoard(want...)
					// Retire in the register before publishing the replacement. Wait for
					// each individual event to be applied and the next timer to be armed.
					publish := func(worker herdr.Terminal) {
						n := h.loopCount()
						s.client.Set(worker)
						h.waitLoops(n + 1)
						h.waitWatchParked()
					}
					old.State = "finished"
					publish(old)
					fresh := s.prepare("wf-spec", "t2", "idle")
					s.save()
					h.tick(boardTick)
					publish(fresh)
				}
				h.tick(stallAge - boardTick)
				h.expectBoard(want...)
				h.tick(boardTick)
				h.expectBoard(append(want, stallAlert)...)
				h.stopBoard()
			})
		}
	}
	t.Run("retire between two due alerts", func(t *testing.T) {
		s := newCoreService(t)
		s.client.Set(s.prepare("wf-rev", "t1", "idle"))
		s.client.Set(s.prepare("wf-spec", "t2", "idle"))
		s.save()
		s.log.addItem(s.clock.Now(), "B", "repo")
		s.log.assign(s.clock.Now(), "B", "wf-rev", "design")
		s.log.writeLog(s.folder.Dir)
		// Both are due in name order. Publish retirement during the first
		// notification, after Due and before the second stillDue check.
		if err := s.reg.Retire("wf-spec", 50); err != nil {
			t.Fatal(err)
		}
		var titles []string
		notify := func(title, body string) {
			titles = append(titles, title)
			lk, err := s.folder.LockLaunches()
			if err != nil {
				t.Error(err)
				return
			}
			defer lk.Close()
			if err := lk.Save(s.reg); err != nil {
				t.Error(err)
			}
		}
		h := startHarness(t, s.folder.Dir, s.clock, serve.Config{Stall: stallAge}, serve.Deps{Herdr: s.client, Notify: notify}, false)
		h.heartbeat = s.reg.RoundID
		h.waitLoops(2)
		h.waitWatchParked()
		h.tick(stallAge)
		h.stopBoard()
		if !reflect.DeepEqual(titles, []string{"Stalled agent: wf-rev (B design)"}) || !s.watchDisk().Agents["wf-rev"].Spell.Reported[5] {
			t.Fatal(titles)
		}
	})
	t.Run("stream lost", func(t *testing.T) {
		s := newCoreService(t)
		s.client.Set(s.prepare("wf-spec", "t1", "idle"))
		s.save()
		s.log.askQuestion(s.clock.Now(), 1, "A", "operator", true)
		s.client.After = func(_ context.Context, q herdrtest.Request) error {
			if q.Method == "event" && q.Address == "t9" {
				return herdr.ErrDisconnected
			}
			return nil
		}
		s.startBoard()
		h := s.h
		h.tick(stallAge - boardTick)
		h.expectBoard()
		s.client.Publish(s.reg.RoundID, herdr.Event{Kind: "status", Address: "t9", Seq: 99})
		h.waitUntil(func() bool { return strings.Contains(h.stderr.String(), "connection closed") }, "lost stream")
		h.heartbeat = ""
		h.tick(boardTick)
		h.expectBoard()
		h.tick(questionAge - stallAge)
		h.expectBoard(questionAlert)
		h.stopBoard()
		if strings.Count(h.stderr.String(), "warning") != 1 {
			t.Fatal(h.stderr)
		}
	})
}

func TestSlimBoardServeRecovery(t *testing.T) {
	for _, mode := range []string{"replacement", "directory", "malformed", "missing", "empty"} {
		t.Run(mode, func(t *testing.T) {
			s := newCoreService(t)
			at := s.clock.Now()
			b := s.log
			b.addItem(at, "B", "repo")
			b.askQuestion(at, 1, "A", "operator", true)
			b.mergeRequested(at, "B", "repo", "1111111", "2222222")
			s.startBoard()
			h := s.h
			h.tick(questionAge)
			h.expectBoard(questionAlert)
			// Cancel the merge and add an unseen question. Move its item between
			// equally long revisions, so a stale snapshot has a different alert.
			b.assign(s.clock.Now(), "B", "wf-spec", "design")
			b.askQuestion(s.clock.Now(), 2, "A", "operator", true)
			b.writeLog(s.folder.Dir)
			h.tick(boardTick)
			h.expectBoard(questionAlert)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			file := filepath.Join(s.folder.Dir, "board", "events.jsonl")
			stamp, err := os.Stat(file)
			must(err)
			raw, err := os.ReadFile(file)
			must(err)
			i := strings.LastIndex(string(raw), `"item":"A"`)
			if i < 0 {
				t.Fatal("no A question")
			}
			raw[i+8] = 'B'
			restore := func(replace bool) {
				dest := file
				if replace {
					dest += ".new"
				}
				must(os.WriteFile(dest, raw, 0600))
				must(os.Chtimes(dest, stamp.ModTime(), stamp.ModTime()))
				if replace {
					must(os.Rename(dest, file))
				}
				now, err := os.Stat(file)
				must(err)
				if now.Size() != stamp.Size() || !now.ModTime().Equal(stamp.ModTime()) {
					t.Fatal("different stamp")
				}
			}
			switch mode {
			case "replacement":
				restore(true)
			case "directory":
				must(os.Rename(file, file+".saved"))
				must(os.Mkdir(file, 0700))
			case "malformed":
				must(os.WriteFile(file, []byte("wrong\n"), 0600))
			case "missing":
				must(os.Remove(file))
			case "empty":
				must(os.Truncate(file, 0))
			}
			h.tick(boardTick)
			h.expectBoard(questionAlert)
			h.tick(questionAge)
			wantWarnings := 0
			if mode != "replacement" {
				h.expectBoard(questionAlert)
				h.tick(boardTick)
				h.expectBoard(questionAlert)
				if mode == "directory" {
					must(os.Remove(file))
					must(os.Rename(file+".saved", file))
				}
				if mode == "directory" || mode == "malformed" {
					wantWarnings = 1
				}
				restore(false)
				h.tick(boardTick)
			}
			second := recordedAlert{"Blocking question 2 (B, operator)", "question 2 for operator (item B): open for 3 min"}
			h.expectBoard(questionAlert, second)
			h.tick(mergeAge)
			h.expectBoard(questionAlert, second)
			h.stopBoard()
			if got := h.stderr.String(); strings.Count(got, "warning") != wantWarnings || wantWarnings == 1 && !strings.Contains(got, "board/events.jsonl") {
				t.Fatalf("warnings: %q", got)
			}
		})
	}
}
