package serve_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func (s *coreService) askOperator() {
	t := s.t
	t.Helper()
	p := filepath.Join(t.TempDir(), "question.json")
	if err := os.WriteFile(p, []byte(`{"question":"Proceed?","audience":"operator","blocking":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	l := s.reg.Members["wf-orchestrator"]
	t.Setenv("HC_SOCKET", filepath.Join(s.folder.Dir, "test.sock"))
	t.Setenv("HC_TERMINAL_SOCKET", os.Getenv("HC_SOCKET"))
	t.Setenv("HC_TERMINAL_ID", l.Address)
	t.Setenv(herdr.LaunchEnv, l.ID)
	var out, stderr bytes.Buffer
	code := cli.Main(cli.Env{Args: []string{"ask", "--file", p, "--factory", s.folder.Dir}, Stdout: &out, Stderr: &stderr, Herdr: s.client, Now: s.clock.Now, After: s.clock.After, Zone: time.UTC})
	if code != 0 || out.String() != "question 1\n" || stderr.Len() != 0 {
		t.Fatalf("question: %d %s %s", code, out.String(), stderr.String())
	}
}

func (s *coreService) notifications() string {
	s.t.Helper()
	data, err := os.ReadFile(filepath.Join(s.folder.Dir, "state", "notifications.log"))
	if err != nil {
		s.t.Fatal(err)
	}
	return string(data)
}

func sampledAgent(col *telemetrytest.Collector, name, status string) bool {
	for _, metric := range col.Metrics() {
		if metric["name"] != "factory.agents" {
			continue
		}
		for _, raw := range metric["gauge"].(map[string]any)["dataPoints"].([]any) {
			point := raw.(map[string]any)
			attrs := telemetrytest.AttrMap(point["attributes"])
			if point["asInt"] == "1" && attrs["agent.name"]["stringValue"] == name && attrs["agent.status"]["stringValue"] == status {
				return true
			}
		}
	}
	return false
}

func TestCoreServeIndependentAlertsAndExport(t *testing.T) {
	t.Run("member and connection fail independently of log and export", func(t *testing.T) {
		s := newCoreService(t)
		col := telemetrytest.NewCollector(t)
		telemetrytest.Yes(t, s.folder.Dir, col.URL, "metadata")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
		t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
		s.client.Set(s.prepare("wf-spec", "t1", "idle"))
		s.client.Set(s.prepare("wf-rev", "t2", "idle"))
		s.client.Set(s.prepare("wf-orchestrator", "t3", "working"))
		s.save()
		s.log.addItem(s.clock.Now(), "B", "repo")
		s.log.mergeRequested(s.clock.Now(), "B", "repo", "abcdef1", "abc1234")
		s.log.writeLog(s.folder.Dir)
		s.askOperator()
		if log := s.notifications(); strings.Count(log, "\n") != 1 || !strings.Contains(log, "[wf-test] factory: question 1 blocks the round") {
			t.Fatalf("immediate: %s", log)
		}
		before := len(s.client.Calls())
		s.client.After = func(_ context.Context, q herdrtest.Request) error {
			if q.Method == "event" && q.Address == "t9" {
				return herdr.ErrDisconnected
			}
			return nil
		}
		s.start(true)
		h := s.h
		s.observed("wf-spec", "idle")
		// A new interval timer means the preceding real sample and export
		// have both completed, including their loopback collector requests.
		cycle := func(n int) {
			t.Helper()
			h.waitUntil(func() bool { return s.clock.Count(time.Second) >= n }, "export cycle") // clock-bound
		}
		cycle(1)
		col.Reset()
		s.client.Publish(s.reg.RoundID, herdr.Event{Kind: "invalid", Address: "t2", Seq: 8})
		h.waitUntil(func() bool {
			return strings.Contains(h.stderr.String(), "wf-rev") && s.snapshot().Member("wf-rev").Presence == herdr.Unavailable
		}, "failure isolated to reviewer")
		h.tick(coreStall)
		cycle(2)
		if !sampledAgent(col, "wf-spec", "idle") || !sampledAgent(col, "wf-rev", "?") || strings.Count(s.notifications(), "Stalled agent: wf-spec") != 1 {
			t.Fatalf("healthy watch or export stopped: %s %s", s.notifications(), h.stderr.String())
		}
		col.Reset()
		for i, word := range []string{"working", "idle"} {
			s.client.Publish(s.reg.RoundID, herdr.Event{Kind: "status", Address: "t1", Seq: uint64(9 + i), Status: word, StatusMS: uint64(30 + i)})
			s.observed("wf-spec", word)
		}
		s.client.Publish(s.reg.RoundID, herdr.Event{Kind: "status", Address: "t9", Seq: 11})
		h.waitUntil(func() bool {
			return !s.snapshot().Available() && strings.Contains(h.stderr.String(), "connection closed")
		}, "snapshot invalidation")
		h.tick(coreStall)
		cycle(3)
		log := s.notifications()
		if strings.Count(log, "\n") != 4 || strings.Count(log, "Blocking question 1") != 1 || strings.Count(log, "Merge request waiting: B") != 1 || strings.Count(log, "Stalled agent:") != 1 {
			t.Fatalf("age alerts or stale stall: %s", log)
		}
		if !sampledAgent(col, "wf-spec", "?") || sampledAgent(col, "wf-spec", "idle") {
			t.Fatalf("stale sample after disconnect: %v", col.Metrics())
		}
		h.tick(coreStall)
		cycle(4)
		if log != s.notifications() || strings.Count(h.stderr.String(), "warning") != 2 {
			t.Fatalf("repeated failure or alert: %s %s", h.stderr.String(), s.notifications())
		}
		if calls := s.client.Calls()[before:]; len(calls) != 2 || calls[1].Method != "events.subscribe" {
			t.Fatalf("reconnected or sampled through Core: %v", calls)
		}
		// A new launch can be followed. It cannot re-enable any suspended ID.
		s.client.Set(s.prepare("wf-impl2", "t4", "working"))
		s.save()
		h.tick(boardTick)
		s.observed("wf-impl2", "working")
		if s.snapshot().Member("wf-spec").Presence != herdr.Unavailable || s.snapshot().Member("wf-rev").Presence != herdr.Unavailable || len(s.client.Calls()) != before+4 {
			t.Fatal("new launch revived a suspended watch")
		}
		s.stop()
	})
	t.Run("corrupt register and old watch data", func(t *testing.T) {
		s := newCoreService(t)
		s.client.Set(s.prepare("wf-spec", "t1", "idle"))
		s.save()
		s.log.askQuestion(s.clock.Now(), 1, "A", "operator", true)
		s.log.addItem(s.clock.Now(), "B", "repo")
		seq := s.log.mergeRequested(s.clock.Now(), "B", "repo", "abc1234", "abcdef1")
		s.log.writeLog(s.folder.Dir)
		state := filepath.Join(s.folder.Dir, "state")
		old := fmt.Sprintf(`{"version":1,"agents":{"wf-spec":{"last":"idle","spell":{"changes":[1],"steps":{"3":"2020-01-01T00:00:00Z"}}}},"questions":[1],"merges":[{"item":"B","repo":"repo","first_request_seq":%d}],"resumed":1,"floor":"2026-12-10T11:00:00Z"}`, seq)
		if err := serve.WriteAtomic(state, "serve-watch.json", []byte(old)); err != nil {
			t.Fatal(err)
		}
		s.start(false)
		s.observed("wf-spec", "idle")
		h := s.h
		if err := serve.WriteAtomic(state, "terminals.json", []byte("{")); err != nil {
			t.Fatal(err)
		}
		h.tick(coreStall * 2)
		h.tick(boardTick)
		if s.snapshot().Available() || len(h.getAlerts()) != 0 || strings.Count(h.stderr.String(), "warning") != 1 || !strings.Contains(h.stderr.String(), "terminals.json") {
			t.Fatalf("bad register: %+v %q", h.getAlerts(), h.stderr.String())
		}
		s.stop()
		s.checkCalls(1)
		raw, err := os.ReadFile(filepath.Join(state, "serve-watch.json"))
		if err != nil {
			t.Fatal(err)
		}
		w, err := serve.ReadWatchState(raw)
		if err != nil || !w.Questions[1] || len(w.Merges) != 1 || w.Resumed != 1 || w.Floor.Hour() != 11 || bytes.Contains(raw, []byte("2020-01-01")) {
			t.Fatalf("bad migration: %s %v", raw, err)
		}
	})
	t.Run("remove one holder while notifying another with telemetry disabled", func(t *testing.T) {
		s := newCoreService(t)
		s.log.addItem(s.clock.Now(), "B", "repo")
		s.log.assign(s.clock.Now(), "B", "wf-impl2", "design")
		s.log.writeLog(s.folder.Dir)
		s.client.Set(s.prepare("wf-spec", "t1", "idle"))
		s.client.Set(s.prepare("wf-impl2", "t2", "idle"))
		s.save()
		alerts := make(chan string, 4)
		release := make(chan struct{}, 1)
		defer close(release)
		h := startHarness(t, s.folder.Dir, s.clock, serve.Config{Stall: coreStall}, serve.Deps{
			Herdr: s.client, Notify: func(title, _ string) {
				alerts <- title
				if strings.Contains(title, "wf-impl2") {
					<-release
				}
			},
		}, false)
		h.waitLoops(2) // first log read and the initial snapshot
		h.waitWatchParked()
		before := h.loopCount()
		s.clock.Advance(coreStall)
		select {
		case title := <-alerts:
			if !strings.Contains(title, "wf-impl2") {
				t.Fatal("wrong order", title)
			}
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("no stall")
		}
		if err := s.reg.Retire("wf-spec", 70); err != nil {
			t.Fatal(err)
		}
		s.save()
		release <- struct{}{}
		h.waitLoops(before + 1)
		h.tick(boardTick)
		if len(alerts) > 0 {
			t.Fatalf("late stall for removed member: %s", <-alerts)
		}
		if err := h.stop(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(s.folder.Dir, "state", "telemetry")); !os.IsNotExist(err) {
			t.Fatal("disabled watcher touched telemetry")
		}
		s.checkCalls(1)
	})
	t.Run("wrong Core", func(t *testing.T) {
		s := newCoreService(t)
		s.prepare("wf-spec", "t1", "idle")
		s.save()
		s.client = herdrtest.NewCore("other")
		s.start(false)
		h := s.h
		h.waitUntil(func() bool { return strings.Contains(h.stderr.String(), "different Core") }, "Core identity failure")
		h.tick(coreStall * 2)
		h.tick(boardTick)
		s.stop()
		if len(s.client.Calls()) != 1 || len(h.getAlerts()) > 0 || strings.Count(h.stderr.String(), "warning") != 1 {
			t.Fatalf("retry: %v %s", s.client.Calls(), h.stderr.String())
		}
	})
	t.Run("silence at the same tick as a due stall", func(t *testing.T) {
		s := newCoreService(t)
		s.client.Set(s.prepare("wf-spec", "t1", "idle"))
		s.save()
		s.start(false)
		s.observed("wf-spec", "idle")
		s.h.tick(45 * time.Second) // clock-bound
		s.h.waitUntil(func() bool { return strings.Contains(s.h.stderr.String(), "45 seconds") }, "silence warning")
		if len(s.h.getAlerts()) != 0 || s.snapshot().Available() {
			t.Fatal("silent snapshot triggered a stale stall")
		}
		s.stop()
		s.checkCalls(1)
	})
}
