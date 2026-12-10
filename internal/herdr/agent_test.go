package herdr

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// What Herdr 0.9.3 prints, recorded on 2026-12-08 and shortened. An answer goes
// to standard output, an error to standard error.
const (
	agentInfo = `{"id":"cli:agent:get","result":{"agent":{"agent":"claude","agent_status":"working","cwd":"/work",` +
		`"focused":false,"name":"wf-spec","pane_id":"w1:p17","revision":2,"state_change_seq":1869,"tab_id":"w1:tC"},"type":"agent_info"}}`
	notFound = `{"error":{"code":"agent_not_found","message":"agent target wf-gone not found"},"id":"cli:agent:get"}`
	timedOut = `{"error":{"code":"timeout","message":"timed out waiting for agent status"},"id":"cli:agent:wait"}`
)

func answers(json string) string  { return "printf '%s\\n' '" + json + "'" }
func refusing(json string) string { return "printf '%s\\n' '" + json + "' >&2; exit 1" }

var spec = Agent{Name: "wf-spec", PaneID: "w1:p17", Status: "working", Change: 1869}

func TestWait_C3_AgentGet(t *testing.T) {
	ctx := context.Background()
	record := script(t, answers(agentInfo))
	got, err := CLI{}.AgentGet(ctx, "wf-spec")
	if err != nil || got != spec {
		t.Errorf("AgentGet = %+v, %v", got, err)
	}
	if got := recorded(t, record); got != "[agent][get][wf-spec]\n" {
		t.Errorf("the call: %q", got)
	}

	script(t, refusing(notFound))
	if _, err := (CLI{}).AgentGet(ctx, "wf-gone"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown name: %v", err)
	}
	for _, body := range []string{"echo 'no server' >&2; exit 1", answers(`{"id":"x","result":{}}`), answers("not json")} {
		script(t, body)
		if _, err := (CLI{}).AgentGet(ctx, "wf-spec"); err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestWait_C3_AgentWait(t *testing.T) {
	ctx := context.Background()
	record := script(t, answers(agentInfo))
	got, err := CLI{}.AgentWait(ctx, "wf-spec", []string{"idle", "done"}, 90*time.Second) // clock-bound
	if err != nil || got != spec {
		t.Errorf("AgentWait = %+v, %v", got, err)
	}
	if got, want := recorded(t, record), "[agent][wait][wf-spec][--until][idle][--until][done][--timeout][90000]\n"; got != want {
		t.Errorf("the call: %q, want %q", got, want)
	}

	script(t, refusing(notFound))
	if _, err := (CLI{}).AgentWait(ctx, "wf-gone", []string{"idle"}, time.Second); !errors.Is(err, ErrNotFound) { // clock-bound
		t.Errorf("an unknown name: %v", err)
	}
	script(t, refusing(timedOut))
	if _, err := (CLI{}).AgentWait(ctx, "wf-spec", []string{"idle"}, time.Second); !errors.Is(err, ErrTimeout) { // clock-bound
		t.Errorf("the time limit: %v", err)
	}

	// A cancelled call kills the process of herdr.
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	started := filepath.Join(t.TempDir(), "started")
	script(t, ": > '"+started+"'; exec "+sleep+" 600")
	cancelled, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		_, err := CLI{}.AgentWait(cancelled, "wf-spec", []string{"idle"}, time.Hour) // clock-bound
		done <- err
	}()
	deadline := time.Now().Add(5 * time.Second) // clock-bound
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("herdr did not start")
		}
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a cancelled call gave no error")
		}
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("a cancelled call did not end")
	}
}

func TestWait_C3_HerdrPath(t *testing.T) {
	ctx := context.Background()
	record := script(t, answers(agentInfo))
	path := filepath.Join(filepath.Dir(record), "herdr")

	t.Setenv("PATH", t.TempDir())
	got, err := CLI{Path: path}.AgentGet(ctx, "wf-spec")
	if err != nil || got != spec {
		t.Errorf("by its path, with no herdr on PATH: %+v, %v", got, err)
	}
	if _, err := (CLI{Path: path + "-missing"}).AgentGet(ctx, "wf-spec"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a path that names nothing: %v", err)
	}
	if _, err := (CLI{}).AgentGet(ctx, "wf-spec"); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("no path and no herdr on PATH: %v", err)
	}
}
