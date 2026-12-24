package starttest

// The tests of the start of a service, on the compiled commands. Where a test
// needs a command to stand at one point of its start, the program of the round
// is the one under testdata/held, which only adds that hold.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// TestLaunchSafetyR1AC4: a service is not started in a closed round, also when
// the close comes while the start runs.
func TestLaunchSafetyR1AC4(t *testing.T) {
	for _, telemetry := range []bool{false, true} {
		name := "telemetry off"
		if telemetry {
			name = "telemetry on"
		}
		set := func(t *testing.T) (*factory, *telemetrytest.Collector) {
			f := newFactory(t)
			col := telemetrytest.NewCollector(t)
			if telemetry {
				f.allow(col.URL, "metadata")
			}
			f.holdable()
			return f, col
		}
		// close exports on its own, so only what comes after it counts.
		closeRound := func(f *factory, col *telemetrytest.Collector) int {
			f.t.Helper()
			f.closeRound()
			return len(col.Requests())
		}
		nothing := func(f *factory, col *telemetrytest.Collector, before int) {
			f.t.Helper()
			f.noService()
			if f.exports() || len(col.Requests()) != before {
				f.t.Fatalf("an export: %d requests", len(col.Requests())-before)
			}
		}

		// The gate has passed, and close writes its file before the start is
		// admitted.
		for _, args := range [][]string{detached, foreground} {
			t.Run(fmt.Sprintf("%s, the gate has passed, %v", name, args[1]), func(t *testing.T) {
				f, col := set(t)
				h, start, _ := f.startHeld(round.PointClosedLooked, nil, args)
				before := closeRound(f, col)
				h.release()
				f.exit(start, 1, "the round is closed")
				nothing(f, col, before)
			})
		}

		// close comes between the lock of the service and its last look, with
		// the round left closed or opened again.
		for _, reopened := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, the child before its last look, reopened %v", name, reopened), func(t *testing.T) {
				f, col := set(t)
				h, start, _ := f.startHeld(round.PointLastLook, nil, detached)
				before := closeRound(f, col)
				if reopened {
					if err := os.Remove(filepath.Join(f.dir, "state", "closed")); err != nil {
						t.Fatal(err)
					}
				}
				h.release()
				f.exit(start, 1, "this start has not succeeded")
				nothing(f, col, before)
				// Control: the open round starts its service.
				if reopened {
					f.ok(nil, detached...)
					f.servicePID()
					f.stop()
				}
			})
		}

		t.Run(name+", the foreground after its store", func(t *testing.T) {
			f, col := set(t)
			h, start, _ := f.startHeld(round.PointStored, nil, foreground)
			before := closeRound(f, col)
			h.release()
			f.exit(start, 1, "the round is closed")
			nothing(f, col, before)
		})
	}

	t.Run("up is overtaken and starts no service", func(t *testing.T) {
		f := newFactory(t)
		hold := filepath.Join(f.rt.State, "hold.before-run")
		for file, content := range map[string]string{"pause-name": implementer, "hold.before-run": ""} {
			if err := os.WriteFile(filepath.Join(f.rt.State, file), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() { _ = os.Remove(hold) })
		up := f.start("agents", "up")
		if !waitFor(func() bool {
			_, err := os.Stat(filepath.Join(f.rt.State, "waiting.before-run"))
			return err == nil
		}) {
			t.Fatal("up did not reach its launch")
		}
		f.closeRound()
		if err := os.Remove(hold); err != nil {
			t.Fatal(err)
		}
		f.exit(up, 0, "bin/factory serve --detach")
		f.noService()
	})
}

// TestLaunchSafetyR2AC3: the service that up starts or reuses has the choice of
// that start.
func TestLaunchSafetyR2AC3(t *testing.T) {
	t.Run("off", func(t *testing.T) {
		f := newFactory(t)
		col := telemetrytest.NewCollector(t)
		f.ok(nil, "agents", "up")
		f.servicePID()
		time.Sleep(quiet)
		if f.exports() || len(col.Requests()) != 0 {
			t.Fatalf("telemetry off, and the service exports: %d requests", len(col.Requests()))
		}
		if got := round.ReadActiveChoice(f.dir).Parts.Confirmed; got == nil || got.On {
			t.Fatalf("the stored choice is not off: %s", f.active())
		}
	})
	t.Run("on, started", func(t *testing.T) {
		f := newFactory(t)
		col := telemetrytest.NewCollector(t)
		f.allow(col.URL, "metadata")
		f.ok(nil, "agents", "up")
		f.servicePID()
		if !waitFor(func() bool { return len(col.Requests()) > 0 && f.exports() }) {
			t.Fatalf("telemetry on, and the service does not export\n%s", f.log())
		}
		f.confirmed(col.URL, "metadata")
	})
	t.Run("on, reused", func(t *testing.T) {
		f := newFactory(t)
		col := telemetrytest.NewCollector(t)
		f.allow(col.URL, "metadata")
		f.ok(nil, detached...)
		pid := f.servicePID()
		if got := f.ok(nil, "agents", "up"); !strings.Contains(got.out, "serve: already running") {
			t.Fatalf("up did not reuse the service: %q %q", got.out, got.errOut)
		}
		if f.servicePID() != pid || !f.exports() {
			t.Fatal("the service changed")
		}
		f.sends(col)
		f.confirmed(col.URL, "metadata")
	})
}

// TestLaunchSafetyR3AC3: a service sends nothing while factory.env or the plan
// no longer support the active choice, and nor do the commands of a worker.
func TestLaunchSafetyR3AC3(t *testing.T) {
	f := newFactory(t)
	col, other := telemetrytest.NewCollector(t), telemetrytest.NewCollector(t)
	base, plan := string(f.read("factory.env")), ""

	type edit struct {
		name      string
		env, plan func()
	}
	envWith := func(lines ...string) func() {
		return func() { f.write("factory.env", base+strings.Join(lines, "\n")+"\n") }
	}
	planLine := func(line string) func() { return func() { f.answer(line) } }
	for _, service := range []struct {
		capture string
		lines   []string
		edits   []edit
	}{
		{"metadata", []string{endpointLine(col.URL)}, []edit{
			{"the plan says off", nil, planLine(round.TelemetryLabel + " off")},
			{"the plan names another collector", nil, planLine(yesLine(other.URL, "metadata"))},
			{"factory.env names another collector", envWith(endpointLine(other.URL)), nil},
			{"the line commented out", envWith("# " + endpointLine(col.URL)), nil},
			{"telemetry turned off in factory.env", envWith(endpointLine(col.URL), `OTEL_SDK_DISABLED="true"`), nil},
		}},
		{"full", []string{endpointLine(col.URL), captureLine("full")}, []edit{
			{"the capture line removed", envWith(endpointLine(col.URL)), nil},
			{"the plan allows metadata only", nil, planLine(yesLine(col.URL, "metadata"))},
		}},
	} {
		recorded := base + strings.Join(service.lines, "\n") + "\n"
		f.write("factory.env", recorded)
		f.yes(col.URL, service.capture)
		plan = string(f.read("PLAN.md"))
		f.ok(shell(col.URL, service.capture), detached...)
		f.servicePID()
		f.sends(col)
		for _, e := range service.edits {
			paused, resumed := f.lines("export paused"), f.lines("export resumed")
			if e.env != nil {
				e.env()
			}
			if e.plan != nil {
				e.plan()
			}
			if !waitFor(func() bool { return f.lines("export paused") > paused }) {
				t.Fatalf("%s: the service did not pause\n%s", e.name, f.log())
			}
			f.silent(col)
			f.write("factory.env", recorded)
			f.write("PLAN.md", plan)
			if !waitFor(func() bool { return f.lines("export resumed") > resumed }) {
				t.Fatalf("%s: the service did not resume\n%s", e.name, f.log())
			}
			f.sends(col)
		}
		f.stop()
		f.noService()
	}

	// A worker's commands, at full. The lesser setting of its environment, or
	// a lesser tentative choice, does not make them send.
	registered := f.register()
	lesser := append(f.as(registered, implementer), endpointEnv(col.URL), "FACTORY_OTEL_CAPTURE=metadata")
	recorded := base + endpointLine(col.URL) + "\n" + captureLine("full") + "\n"
	for _, stored := range []struct {
		name  string
		parts round.StoredParts
	}{
		{"confirmed", round.StoredParts{Confirmed: chosen(col.URL, "full")}},
		{"with a lesser tentative choice", round.StoredParts{Confirmed: chosen(col.URL, "full"),
			Tentative: &round.TentativeChoice{Choice: *chosen(col.URL, "metadata"), File: ".start-1-x"}}},
	} {
		f.store(stored.parts)
		f.write("factory.env", base+endpointLine(col.URL)+"\n")
		f.unsent()
		requests := len(col.Requests())
		for _, args := range [][]string{{"telemetry", "export"}, {"telemetry", "export", "--final"}} {
			f.run(lesser, args...)
		}
		daemon := f.startWith(lesser, "telemetry", "daemon", "--foreground", "--interval", "0.1", "--sample-interval", "0.1")
		if !waitFor(func() bool { return f.published(daemon) || daemon.ended() }) {
			t.Fatalf("%s: no daemon", stored.name)
		}
		time.Sleep(quiet)
		daemon.end()
		if got := len(col.Requests()); got != requests {
			t.Fatalf("%s: a worker sent %d requests", stored.name, got-requests)
		}
		// Control: with the records as they were, the same command sends.
		f.write("factory.env", recorded)
		f.unsent()
		f.ok(lesser, "telemetry", "export")
		if len(col.Requests()) == requests {
			t.Fatalf("%s: the control sent nothing", stored.name)
		}
	}
	if n := len(other.Requests()); n != 0 {
		t.Fatalf("%d requests to the other collector", n)
	}
}

// TestLaunchSafetyR3AC4: an environment that narrows the recorded choice starts
// the team and the service with the narrower one.
func TestLaunchSafetyR3AC4(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	f.allow(col.URL, "metadata")
	f.ok([]string{endpointEnv("")}, "agents", "up")
	f.servicePID()
	if got := round.ReadActiveChoice(f.dir).Parts.Confirmed; got == nil || got.On {
		t.Fatalf("the stored choice is not off: %s", f.active())
	}
	worker := f.worker()
	for _, environment := range [][]string{nil, worker} {
		got := f.ok(environment, "status")
		if !strings.Contains(got.out, "serve: running") || strings.Contains(got.out, "daemon running") {
			t.Fatalf("status: %q", got.out)
		}
	}
	f.run(worker, "telemetry", "export")
	time.Sleep(quiet)
	if f.exports() || len(col.Requests()) != 0 {
		t.Fatalf("an export: %d requests", len(col.Requests()))
	}
}

// TestLaunchSafetyR3AC5: a supported choice that is on starts with telemetry
// on, from either shell.
func TestLaunchSafetyR3AC5(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	f.allow(col.URL, "metadata")
	for i, start := range []struct {
		env, args []string
	}{
		{nil, []string{"agents", "up"}},
		{[]string{"FACTORY_OTEL_CAPTURE=metadata", "SHELL=/bin/zsh"}, detached},
	} {
		if i > 0 {
			f.stop()
			f.noService()
			f.unsent()
		}
		requests := len(col.Requests())
		f.ok(start.env, start.args...)
		f.servicePID()
		if !waitFor(func() bool { return len(col.Requests()) > requests && f.exports() }) {
			t.Fatalf("%v: telemetry is not on\n%s", start.args, f.log())
		}
		if got := f.ok(start.env, "status"); !strings.Contains(got.out, "daemon running") {
			t.Fatalf("status: %q", got.out)
		}
		f.confirmed(col.URL, "metadata")
	}
}

// TestLaunchSafetyR3AC9: a service whose stored choice goes missing or cannot
// be read sends nothing.
func TestLaunchSafetyR3AC9(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	f.allow(col.URL, "metadata")
	f.ok(shell(col.URL, "metadata"), detached...)
	f.servicePID()
	f.sends(col)
	stored := f.active()
	path := filepath.Join(f.dir, activeFile)
	remove := func(name string) {
		t.Helper()
		if err := os.RemoveAll(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, cause string
		lose        func()
	}{
		{"the file lost", "cannot be read", func() { remove(path) }},
		{"the folder lost", "lost", func() { remove(filepath.Dir(path)) }},
		{"the file damaged", activeFile, func() { f.write(activeFile, "{") }},
		{"a folder for the file", activeFile, func() {
			remove(path)
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		paused, resumed := f.lines("export paused"), f.lines("export resumed")
		c.lose()
		if !waitFor(func() bool { return f.lines("export paused") > paused }) {
			t.Fatalf("%s: the service did not pause\n%s", c.name, f.log())
		}
		f.silent(col)
		if !strings.Contains(f.log(), c.cause) {
			t.Fatalf("%s: the log does not name %q\n%s", c.name, c.cause, f.log())
		}
		remove(path)
		f.write(activeFile, stored)
		if !waitFor(func() bool { return f.lines("export resumed") > resumed }) {
			t.Fatalf("%s: the service did not resume\n%s", c.name, f.log())
		}
		f.sends(col)
	}
}
