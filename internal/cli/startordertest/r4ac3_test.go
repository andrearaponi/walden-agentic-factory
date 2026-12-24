package startordertest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// up against serve --detach in both orders at each held point, pairs that are
// held and released together, a stop and then another choice, the team starts
// that are refused beside a service, and state/serve.lock that cannot be
// opened.
func TestLaunchSafetyR4AC3(t *testing.T) {
	program := telemetrytest.BuildPackage(t, heldProgram)
	var scenes []scene
	for _, same := range []bool{false, true} {
		with := map[bool]string{false: " with another choice", true: " with the same choice"}[same]
		for _, at := range []string{beforeExclusive, afterStore, atFirstStep} {
			scenes = append(scenes,
				scene{"up is held " + at + ", then serve" + with, func(r *rig) { upFirst(r, at, same) }},
				scene{"serve is held " + at + ", then up" + with, func(r *rig) { serveFirst(r, at, same) }})
		}
		scenes = append(scenes,
			scene{"add and serve are released together" + with, func(r *rig) { releasedTogether(r, same) }},
			scene{"a worker of up lives and is not ready, then serve" + with, func(r *rig) { notReady(r, same) }})
	}
	for _, change := range [][2]string{{off, full}, {full, off}, {full, metadata}} {
		scenes = append(scenes, scene{"a stop at " + change[0] + ", then up at " + change[1],
			func(r *rig) { stopThenAnother(r, change[0], change[1]) }})
		scenes = append(scenes, scene{"up and add at " + change[1] + " beside a service at " + change[0],
			func(r *rig) { besideAnother(r, change[0], change[1]) }})
	}
	scenes = append(scenes,
		scene{"up and add at metadata beside a service at full", func(r *rig) { besideAnother(r, metadata, full) }},
		scene{"up and add for another collector beside a service", besideAnotherCollector},
		scene{"a rejected add beside a service in the foreground that went on", rejectedBesideForeground},
		scene{"a worker that lives and fails before it is ready keeps its choice", unreadyKeeps},
		scene{"the change of the lock, alone", func(r *rig) { lockChange(r, full, metadata, false) }},
		scene{"the change of the lock, beside a close", func(r *rig) { lockChange(r, full, metadata, true) }},
		scene{"serve in the foreground with another choice, alone", func(r *rig) { foregroundAnother(r, false) }},
		scene{"serve in the foreground with another choice, beside a service", func(r *rig) { foregroundAnother(r, true) }})
	for _, exports := range []bool{false, true} {
		kind := map[bool]string{false: "telemetry off", true: "telemetry on"}[exports]
		scenes = append(scenes, scene{"beside a service of an earlier version with " + kind,
			func(r *rig) { besideEarlier(r, exports) }})
	}
	for _, earlier := range []string{"", full} {
		for _, choice := range []string{full, off} {
			name := "serve.lock cannot be opened, a start at " + choice + " after " + earlier
			if earlier == "" {
				name = "serve.lock cannot be opened, a start at " + choice + " after no choice"
			}
			scenes = append(scenes, scene{name, func(r *rig) { unopenable(r, earlier, choice) }})
		}
	}
	play(t, program, scenes)
}

const (
	beforeExclusive = "before the exclusive lock"
	atFirstStep     = "at its first step outside the lock"
)

// named is a choice as a message names it.
func (r *rig) named(choice string) string {
	if choice == off {
		return "off"
	}
	return "on, " + r.col.URL + ", " + choice
}

// otherChoice is what a start is told that has another choice than the active
// one.
func (r *rig) otherChoice(active, has, holds string) string {
	return "the active choice of the round is " + r.named(active) + ", and this start has " + r.named(has) +
		", while " + holds
}

const (
	liveWorkers = "a registered worker is live or cannot be confirmed absent ("
	serviceRuns = "the service runs"
)

// oneService checks what stays of up and serve --detach that overlapped.
func (r *rig) oneService(choice string, launches int) {
	r.t.Helper()
	r.is(choice)
	if got := r.launches(); got != launches {
		r.t.Fatalf("%d launches, not %d", got, launches)
	}
	r.servicePID()
	r.stop()
}

// up is held, and serve --detach comes. Its choice is metadata, or full when it
// is the same as that of up.
func upFirst(r *rig, when string, same bool) {
	other := metadata
	if same {
		other = full
	}
	var up, serve *child
	var release func()
	switch when {
	case beforeExclusive:
		var h *point
		h, up = r.held(round.PointFirstReading, at(full), upArgs...)
		release = h.release
		// Nothing holds the lock: serve --detach comes to its end.
		r.exits(0, at(other), serveArgs, "serve: started (pid ")
		release()
		if !same {
			// up is the later one: it is refused and launches nothing.
			r.finish(up, 1, r.otherChoice(metadata, full, serviceRuns))
			r.oneService(metadata, 0)
			return
		}
		r.finish(up, 0, "serve: already running (pid ")
		r.oneService(full, 2)
		return
	case afterStore:
		var h *point
		h, up = r.held(round.PointStored, at(full), upArgs...)
		release = h.release
		serve = r.start(at(other), serveArgs...)
	case atFirstStep:
		up, release = r.atCore(orchestrator, at(full), upArgs...)
		serve = r.start(at(other), serveArgs...)
		if same {
			// The lock is shared: serve --detach goes on beside up.
			r.finish(serve, 0, "serve: started (pid ")
		}
	}
	release()
	r.finish(up, 0)
	if !same {
		r.finish(serve, 1, r.otherChoice(full, metadata, liveWorkers))
		r.is(full)
		if got := r.launches(); got != 2 {
			r.t.Fatalf("%d launches", got)
		}
		r.servicePID() // the one that up made
		r.stop()
		return
	}
	output := r.finish(serve, 0)
	if !strings.Contains(output, "serve: started (pid ") && !strings.Contains(output, "serve: already running (pid ") {
		r.t.Fatalf("serve says %q", output)
	}
	r.oneService(full, 2)
}

// serve --detach is held, and up comes. Its choice is metadata, or full when it
// is the same as that of up.
func serveFirst(r *rig, when string, same bool) {
	choice := metadata
	if same {
		choice = full
	}
	var h *point
	var serve, up *child
	switch when {
	case beforeExclusive:
		h, serve = r.held(round.PointFirstReading, at(choice), serveArgs...)
		r.exits(0, at(full), upArgs, "serve: started (pid ")
		h.release()
		if !same {
			// serve --detach is the later one: no process of its own.
			r.finish(serve, 1, r.otherChoice(full, metadata, liveWorkers))
			r.oneService(full, 2)
			return
		}
		r.finish(serve, 0, "serve: already running (pid ")
		r.oneService(full, 2)
		return
	case afterStore:
		h, serve = r.held(round.PointStored, at(choice), serveArgs...)
	case atFirstStep:
		h, serve = r.held(round.PointLastLook, at(choice), serveArgs...)
	}
	up = r.start(at(full), upArgs...)
	if same && when == atFirstStep {
		// The lock is shared, and up finds the lock of the service taken.
		r.finish(up, 0, "serve: already running (pid ")
	}
	h.release()
	r.finish(serve, 0, "serve: started (pid ")
	if !same {
		r.finish(up, 1, r.otherChoice(metadata, full, serviceRuns))
		r.oneService(metadata, 0)
		return
	}
	r.finish(up, 0)
	r.oneService(full, 2)
}

// Two starts are held before the exclusive lock and released together.
func releasedTogether(r *rig, same bool) {
	r.stored(off)
	choice := metadata
	if same {
		choice = full
	}
	first, add := r.held(round.PointFirstReading, at(full), addArgs...)
	second, serve := r.held(round.PointFirstReading, at(choice), serveArgs...)
	first.release()
	second.release()
	r.wait("both starts", func() bool { return add.ended() && serve.ended() })
	added, served := add.cmd.ProcessState.ExitCode(), serve.cmd.ProcessState.ExitCode()
	switch {
	case same:
		r.finish(add, 0)
		r.finish(serve, 0, "serve: started (pid ")
		r.oneService(full, 1)
	case added == 0 && served == 1:
		r.finish(serve, 1, r.otherChoice(full, metadata, liveWorkers))
		r.is(full)
		r.noService()
		if got := r.launches(); got != 1 {
			r.t.Fatalf("%d launches", got)
		}
	case added == 1 && served == 0:
		r.finish(add, 1, r.otherChoice(metadata, full, serviceRuns))
		r.oneService(metadata, 0)
	default:
		r.t.Fatalf("add %d %q, serve %d %q", added, add.text(), served, serve.text())
	}
}

// A worker of a team start lives and is not ready yet.
func notReady(r *rig, same bool) {
	ready := r.atWork()
	up := r.start(at(full), upArgs...)
	r.launched(up, orchestrator)
	if same {
		r.exits(0, at(full), serveArgs, "serve: started (pid ")
	} else {
		r.exits(1, at(metadata), serveArgs, r.otherChoice(full, metadata, liveWorkers+orchestrator))
		r.noService()
	}
	ready(orchestrator)
	r.launched(up, implementer)
	ready(implementer)
	r.finish(up, 0)
	r.oneService(full, 2)
}

// A worker is launched and fails before it is ready: the team start fails, and
// something was made under its choice.
func unreadyKeeps(r *rig) {
	r.stored(metadata)
	if err := os.WriteFile(filepath.Join(r.rt.State, "initial-status"), []byte("blocked"), 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.exits(1, at(full), addArgs, "before readiness")
	r.is("metadata tentative=full")
	r.exits(1, at(metadata), serveArgs, r.otherChoice(full, metadata, liveWorkers+tester))
	r.noService()
	r.exportsAre(countsMetadata)
}

// reported is what the command of a worker that was launched sends.
func (r *rig) reported() string {
	r.t.Helper()
	folder, err := round.Open(r.dir)
	if err != nil {
		r.t.Fatal(err)
	}
	register, err := folder.Terminals()
	if err != nil || register == nil || register.Members[implementer].ID == "" {
		r.t.Fatalf("no launch of the implementer: %v", err)
	}
	env := append(at(full), herdr.LaunchEnv+"="+register.Members[implementer].ID)
	return r.sends(env, exportArgs...)
}

// The team and the service stop, and up with another choice succeeds: the new
// workers and the service all report it.
func stopThenAnother(r *rig, before, after string) {
	for _, choice := range []string{before, after} {
		r.write("team.tsv", team)
		r.exits(0, at(choice), upArgs, "serve: started (pid ")
		r.is(choice)
		r.servicePID()
		if choice == off {
			r.pending()
			requests := len(r.col.Requests())
			if got := r.reported(); got != off {
				r.t.Fatalf("a worker sends %s", got)
			}
			if got := len(r.col.Requests()); got != requests {
				r.t.Fatalf("requests with telemetry off")
			}
		} else {
			if got := r.delivers(); got != choice {
				r.t.Fatalf("the service sends %s, not %s", got, choice)
			}
		}
		r.stop()
		if choice != off {
			if got := r.reported(); got != choice {
				r.t.Fatalf("a worker sends %s, not %s", got, choice)
			}
		}
		for _, worker := range []string{orchestrator, implementer} {
			r.remove(worker)
		}
	}
}

// refusedUnchanged runs up and add, which are refused with the text and change
// nothing: the registrations, team.tsv, the stored choice, the service.
func (r *rig) refusedUnchanged(env []string, text string) {
	r.t.Helper()
	state := func() string {
		register, err := os.ReadFile(filepath.Join(r.dir, "state", "terminals.json"))
		if err != nil && !os.IsNotExist(err) {
			r.t.Fatal(err)
		}
		return string(register) + string(r.read("team.tsv")) + r.bytes() + strconv.Itoa(r.servicePID())
	}
	before, launches := state(), r.launches()
	for _, args := range [][]string{upArgs, addArgs} {
		r.exits(1, env, args, text, "use the active choice, or stop the workers and the service first")
		if got := state(); got != before {
			r.t.Fatalf("a refused %s has changed the round:\n%s\n%s", args[1], before, got)
		}
		if got := r.launches(); got != launches {
			r.t.Fatalf("a refused %s has launched", args[1])
		}
	}
}

func besideAnother(r *rig, running, starting string) {
	r.exits(0, at(running), serveArgs, "serve: started (pid ")
	r.refusedUnchanged(at(starting), r.otherChoice(running, starting, serviceRuns))
	r.stop()
}

func besideAnotherCollector(r *rig) {
	r.exits(0, at(metadata), serveArgs, "serve: started (pid ")
	active := r.named(metadata)
	// The operator now names another collector.
	second := telemetrytest.NewCollector(r.t)
	telemetrytest.Yes(r.t, r.dir, second.URL, full)
	r.appendEnv(`OTEL_EXPORTER_OTLP_ENDPOINT="` + second.URL + `"`)
	r.refusedUnchanged(at(metadata), "the active choice of the round is "+active+", and this start has on, "+second.URL+", metadata")
	if got := len(second.Requests()); got != 0 {
		r.t.Fatalf("%d requests at the other collector", got)
	}
	r.stop()
}

// serve in the foreground with the same choice goes on while the launch of add
// is held, and add is then rejected: the choice stays.
func rejectedBesideForeground(r *rig) {
	r.stored(off)
	add, release := r.atCore(tester, at(full), addArgs...)
	serve := r.start(at(full), foregroundArgs...)
	r.running(serve, full)
	confirmed := r.bytes()
	r.reject()
	release()
	r.finish(add, 1, rejected)
	if got := r.bytes(); got != confirmed {
		r.t.Fatalf("the rejected add has changed the choice: %s", got)
	}
	serve.end()
	r.finish(serve, 0)
}

// holdLock holds the lock of a file of the round, as a process of an earlier
// version does, until the case ends.
func (r *rig) holdLock(name string) func() {
	r.t.Helper()
	path := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		r.t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { _ = file.Close() })
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		r.t.Fatal(err)
	}
	return func() { _ = file.Close() }
}

// earlierService stands in for a service of an earlier version: its locks and a
// process ID of a child of the case, and no stored choice.
func (r *rig) earlierService(exports bool) {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), commandLimit)
	stand := exec.CommandContext(ctx, "/bin/sleep", "60")
	if err := stand.Start(); err != nil {
		cancel()
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() {
		cancel()
		_ = stand.Wait()
	})
	r.holdLock("state/serve.lock")
	if exports {
		r.holdLock("state/telemetry/daemon.lock")
	}
	r.write("state/serve.pid", strconv.Itoa(stand.Process.Pid)+"\n")
}

func besideEarlier(r *rig, exports bool) {
	r.earlierService(exports)
	const lost = "a service runs and the round has no stored choice"
	r.exits(1, at(full), addArgs, lost)
	if exports {
		r.exits(1, at(off), addArgs, lost)
		r.is("none")
		return
	}
	// A start with telemetry off is admitted, and its launch is rejected: the
	// round is as it was.
	r.reject()
	r.exits(1, at(off), addArgs, rejected)
	r.is("none")
}

// state/serve.lock cannot be opened, so it is not known whether a service runs.
func unopenable(r *rig, earlier, choice string) {
	if earlier != "" {
		r.stored(earlier)
	}
	lock := filepath.Join(r.dir, "state", "serve.lock")
	r.write("state/serve.lock", "")
	if err := os.Chmod(lock, 0); err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { _ = os.Chmod(lock, 0o600) })
	const unknown = "state/serve.lock cannot be opened, so it is not known whether a service runs"
	before := r.bytes()

	// A service start cannot go on with any choice.
	r.exits(1, at(choice), serveArgs, unknown)
	// A team start goes on only where the choice does not matter: it is the
	// active one, or it is off and there is none.
	admitted := choice == earlier || earlier == "" && choice == off
	if !admitted {
		r.exits(1, at(choice), addArgs, unknown)
		if got := r.launches(); got != 0 {
			r.t.Fatalf("%d launches", got)
		}
		if got := r.bytes(); got != before {
			r.t.Fatalf("a refused start has changed the stored choice: %s", got)
		}
		return
	}
	r.exits(0, at(choice), addArgs)
	r.is(choice)
}
