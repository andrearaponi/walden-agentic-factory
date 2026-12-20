package lifecycle

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func TestCoreSampleFromSnapshot(t *testing.T) {
	e := newLCTestEnv(t)
	e.setLockDir(filepath.Join(e.root, "locks"))
	folder, err := round.Open(e.factory)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := folder.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	r, err := lock.Load("selected")
	if err != nil {
		t.Fatal(err)
	}
	add := func(addr string) herdr.Terminal {
		t.Helper()
		l, err := r.Reserve("t-spec", "spec", "pi", "/tools/pi")
		if err != nil {
			t.Fatal(err)
		}
		l.Phase, l.Address, l.PID, l.CreatedMS, l.VerifiedMS = round.Ready, addr, 12, 1, 2
		r.Members["t-spec"] = l
		if err := lock.Save(r); err != nil {
			t.Fatal(err)
		}
		return herdr.Terminal{Name: "t-spec", Address: addr, Program: l.Program, CWD: r.Root, State: "live", Status: "working", CreatedMS: 1, PID: 12, Labels: map[string]string{herdr.RoundLabel: r.RoundID, herdr.LaunchLabel: l.ID}}
	}
	worker := add("t7")
	p, err := herdr.Project("selected", r, herdr.Snapshot{Terminals: []herdr.Terminal{worker}})
	if err != nil {
		t.Fatal(err)
	}
	worker.Status = "error"
	client := herdrtest.NewCore("selected", worker)
	opts := e.sampleOpts(client, 50)

	reads := 0
	opts.Snapshot = func() herdr.Projection { reads++; return p }
	sample := func(want string) {
		t.Helper()
		e.collector.Reset()
		e.now = e.now.Add(time.Minute) // clock-bound
		if _, disabled, err := RunSample(context.Background(), e.factory, opts); err != nil || disabled {
			t.Fatalf("sample: %v disabled=%v", err, disabled)
		}
		if err := e.export(false); err != nil {
			t.Fatal(err)
		}
		seen := 0
		for _, pt := range gaugePoints(t, e.collector.Metrics(), "factory.agents") {
			if pt.Attrs["agent.name"] == "t-spec" && pt.AsInt != nil && *pt.AsInt == 1 {
				seen++
				if pt.Attrs["agent.status"] != want {
					t.Fatalf("stale or polled sample: %v, want %s", pt.Attrs, want)
				}
			}
		}
		if seen != 1 {
			t.Fatalf("got %d live gauges for t-spec", seen)
		}
	}
	sample("working")
	// Publication can race the sample. An old snapshot cannot describe the
	// replacement, even if both programs are currently idle or working.
	if err := r.Retire("t-spec", 3); err != nil {
		t.Fatal(err)
	}
	add("t8")
	sample("?")
	p = herdr.Projection{}
	sample("?")
	if reads != 3 || len(client.Calls()) != 0 {
		t.Fatalf("sample made a second status query: %d %v", reads, client.Calls())
	}
}
