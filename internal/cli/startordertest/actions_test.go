package startordertest

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// The rows of the design's table of orders, one for each action of a start,
// that run on the compiled commands, and the group beside a service. Each case
// that is expected to go on shows that it does: its control is the same order
// without the other command.
func TestLaunchSafetyActionsCompiled(t *testing.T) {
	play(t, telemetrytest.BuildPackage(t, heldProgram), actions())
}

func actions() []scene {
	scenes := []scene{
		{"beside a service", besideService},
		{"beside a service, after a start that was killed", killedBesideService},
		{"a daemon and no service", daemonAlone},
	}
	for _, other := range []bool{false, true} {
		name := func(row string) string {
			if other {
				return row + ", with the other command"
			}
			return row + ", alone"
		}
		scenes = append(scenes,
			scene{name("the process ID"), func(r *rig) { processID(r, other) }},
			scene{name("the launch"), func(r *rig) { launchBesideClose(r, other) }},
			scene{name("the daemon"), func(r *rig) { daemonAfterLook(r, other) }},
			scene{name("the change of the lock at metadata"), func(r *rig) { lockChange(r, full, metadata, other) }},
			scene{name("the change of the lock at full"), func(r *rig) { lockChange(r, metadata, full, other) }},
			scene{name("the files of another choice, add"), func(r *rig) { filesOfAnother(r, addArgs, other) }},
			scene{name("the files of another choice, up"), func(r *rig) { filesOfAnother(r, upArgs, other) }},
			scene{name("the files of the same choice"), func(r *rig) { filesOfTheSame(r, other) }},
			scene{name("serve in the foreground, another choice"), func(r *rig) { foregroundAnother(r, other) }},
			scene{name("serve in the foreground, a failure after its store"), func(r *rig) { foregroundFailure(r, other) }},
			scene{name("the message with full confirmed"), func(r *rig) { message(r, full, other) }},
			scene{name("the message with off confirmed"), func(r *rig) { message(r, off, other) }},
			scene{name("the service of up"), func(r *rig) { serviceOfUp(r, other) }},
		)
	}
	for _, choice := range []string{metadata, off} {
		for _, by := range []string{"nothing", "a close", "a close that is cut off"} {
			scenes = append(scenes, scene{"the choice taken out at " + choice + " beside " + by,
				func(r *rig) { takenOut(r, choice, by) }})
		}
	}
	return scenes
}

// running waits until the service that the start c makes is ready and its
// success is recorded as the record says.
func (r *rig) running(c *child, record string) {
	r.t.Helper()
	r.wait("the success of "+strings.Join(c.cmd.Args[1:], " "), func() bool {
		return c.ended() || r.serves() && r.record() == record
	})
	if c.ended() {
		r.t.Fatalf("%v ended: %s\n%s", c.cmd.Args[1:], c.text(), r.log())
	}
}

// daemon starts a telemetry daemon of its own and waits until it has its lock.
func (r *rig) daemon(choice string) *child {
	r.t.Helper()
	c := r.start(at(choice), daemonArgs...)
	r.wait("the telemetry daemon", func() bool {
		return c.ended() || r.published(c)
	})
	if c.ended() {
		r.t.Fatalf("the daemon ended (%v): %s", c.cmd.ProcessState, c.text())
	}
	return c
}

const daemonRuns = "telemetry daemon already running (pid "

// atWork makes the next workers live without being ready. The returned
// function makes the worker ready.
func (r *rig) atWork() func(worker string) {
	r.t.Helper()
	path := filepath.Join(r.rt.State, "initial-status")
	if err := os.WriteFile(path, []byte("working"), 0o600); err != nil {
		r.t.Fatal(err)
	}
	return func(worker string) {
		r.t.Helper()
		folder, err := round.Open(r.dir)
		if err != nil {
			r.t.Fatal(err)
		}
		register, err := folder.Terminals()
		if err != nil || register == nil || register.Members[worker].Address == "" {
			r.t.Fatalf("no address of %s: %v", worker, err)
		}
		r.report(register.Members[worker].Address, "idle")
	}
}

// report writes a status of a terminal into the fake Core as Core reports it:
// the fake has no request for it.
func (r *rig) report(address, word string) {
	r.t.Helper()
	lock, err := os.OpenFile(filepath.Join(r.rt.State, "lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		r.t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(r.rt.State, "state.json"))
	if err != nil {
		r.t.Fatal(err)
	}
	var state struct {
		ID        any                       `json:"id"`
		Seq       int                       `json:"seq"`
		Next      int                       `json:"next"`
		Terminals map[string]map[string]any `json:"terminals"`
	}
	var whole map[string]any
	if err := json.Unmarshal(content, &whole); err != nil {
		r.t.Fatal(err)
	}
	if err := json.Unmarshal(content, &state); err != nil {
		r.t.Fatal(err)
	}
	terminal := state.Terminals[address]
	if terminal == nil {
		r.t.Fatalf("the fake Core has no terminal %s", address)
	}
	data := map[string]any{"status": map[string]any{"state": word}, "records": map[string]any{},
		"reported": true, "status_ms": time.Now().UnixMilli()}
	maps.Copy(terminal, data)
	whole["seq"], whole["terminals"] = state.Seq+1, state.Terminals
	event, err := json.Marshal(map[string]any{"labels": terminal["labels"],
		"event": map[string]any{"seq": state.Seq + 1, "terminal": address, "type": "status", "data": data}})
	if err != nil {
		r.t.Fatal(err)
	}
	after, err := json.Marshal(whole)
	if err != nil {
		r.t.Fatal(err)
	}
	events, err := os.OpenFile(filepath.Join(r.rt.State, "events.jsonl"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		r.t.Fatal(err)
	}
	_, err = events.Write(append(event, '\n'))
	if closeErr := events.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(r.rt.State, "state.json"), after, 0o600)
	}
	if err != nil {
		r.t.Fatal(err)
	}
}

// launched waits until Core has the address of the worker that c launches.
func (r *rig) launched(c *child, worker string) {
	r.t.Helper()
	folder, err := round.Open(r.dir)
	if err != nil {
		r.t.Fatal(err)
	}
	r.wait("the launch of "+worker, func() bool {
		register, err := folder.Terminals()
		return c.ended() || err == nil && register != nil && register.Members[worker].Address != ""
	})
	if c.ended() {
		r.t.Fatalf("%v ended: %s", c.cmd.Args[1:], c.text())
	}
}

func besideService(r *rig) {
	r.stored(metadata)
	r.exits(0, at(metadata), serveArgs, "serve: started (pid ")
	pid := r.servicePID()
	number := strconv.Itoa(pid)

	again := r.exits(0, at(metadata), serveArgs, "serve: already running (pid "+number+")")
	up := r.exits(0, at(metadata), upArgs, "serve: already running (pid "+number+")")
	foreground := r.exits(1, at(metadata), foregroundArgs, "kill "+number)
	for _, got := range []result{again, up, foreground} {
		if strings.Contains(got.out+got.errOut, "telemetry daemon") {
			r.t.Fatalf("a message names a telemetry daemon: %q %q", got.out, got.errOut)
		}
	}
	if strings.Contains(up.errOut, "serve") {
		r.t.Fatalf("up warns about its service: %q", up.errOut)
	}
	if got := r.servicePID(); got != pid {
		r.t.Fatalf("the service is %d, not %d", got, pid)
	}
	r.stop()
}

// A start is killed when its child is already a service: the same command
// records the choice, and the service sends.
func killedBesideService(r *rig) {
	h, c := r.held(round.PointMarkers, at(metadata), serveArgs...)
	pid := r.servicePID()
	r.kill(c)
	h.release()
	r.is("none tentative=metadata")
	r.exits(0, at(metadata), serveArgs, "serve: already running (pid "+strconv.Itoa(pid)+")")
	r.is(metadata)
	if got := r.delivers(); got != metadata {
		r.t.Fatalf("the service sends %q", got)
	}
	r.stop()
}

// The control of the group beside a service: with a daemon and no service, the
// two forms of serve are refused as before.
func daemonAlone(r *rig) {
	r.stored(metadata)
	daemon := r.daemon(metadata)
	r.exits(1, at(metadata), serveArgs, daemonRuns, "factory telemetry stop")
	r.exits(1, at(metadata), foregroundArgs, daemonRuns, "factory telemetry stop")
	r.is(metadata)
	daemon.end()
	r.noService()
}

// The child is held between the lock of its service and its last look.
func processID(r *rig, other bool) {
	h, c := r.held(round.PointLastLook, at(off), serveArgs...)
	if !other {
		h.release()
		r.finish(c, 0, "serve: started (pid ")
		r.servicePID()
		r.is(off)
		r.stop()
		return
	}
	// close looks a few times for the process ID of a service that is held,
	// warns that it did not stop it, and leaves it to find state/closed.
	closing := r.start(at(off), r.closeArgs()...)
	r.wait("state/closed", func() bool { return round.Closed(r.dir, nil) })
	r.reopen()
	h.release()
	r.finish(c, 1, "this start has not succeeded: a close began while it ran")
	r.finish(closing, 0)
	r.noService()
}

// close writes its file while Core holds the launch.
func launchBesideClose(r *rig, other bool) {
	c, release := r.atCore(tester, at(full), addArgs...)
	if other {
		r.closeRound(at(full))
	}
	release()
	output := r.finish(c, 0)
	if got := r.launches(); got != 1 {
		r.t.Fatalf("%d launches", got)
	}
	overtaken := strings.Contains(output, "this start has not succeeded: a close began while it ran")
	if overtaken != other {
		r.t.Fatalf("add says %q", output)
	}
	if other {
		r.is("none tentative=full")
		return
	}
	r.is(full)
}

// A telemetry daemon starts after the look for one.
func daemonAfterLook(r *rig, other bool) {
	r.stored(metadata)
	h, c := r.held(round.PointRefusals, at(full), serveArgs...)
	if !other {
		h.release()
		r.finish(c, 0, "serve: started (pid ")
		r.is(full)
		r.stop()
		r.exportsAre(countsFull)
		return
	}
	daemon := r.daemon(metadata)
	h.release()
	r.finish(c, 1, daemonRuns, "factory telemetry stop")
	r.is(metadata)
	daemon.end()
	r.noService()
	r.exportsAre(countsMetadata)
}

// Two starts at one choice. The second has found the choice of the first under
// the exclusive lock and is held between its two locks, while the first fails
// and takes it out. With the other command, a whole close and an opening come
// when the second has begun again and is held at its first reading.
func lockChange(r *rig, confirmed, choice string, other bool) {
	r.stored(confirmed)
	first, firstEnv := r.holdAs("HOLD", round.PointFirstReading, 0)
	change, changeEnv := r.holdAs("HOLD2", round.PointLockChange, 0)
	again, againEnv := r.holdAs("HOLD3", round.PointFirstReading, 1)
	env := append(append(append(at(choice), firstEnv...), changeEnv...), againEnv...)
	second := r.start(env, addArgs...)
	first.reached(second)

	stored, failing := r.held(round.PointLockChange, at(choice), serveArgs...)
	r.is(confirmed + " tentative=" + choice)
	first.release()
	change.reached(second)

	// The first fails after its store: its child meets a telemetry daemon,
	// which may send no more than the lesser of the two choices.
	daemon := r.daemon(metadata)
	stored.release()
	r.finish(failing, 1, daemonRuns)
	r.is(confirmed)
	daemon.end()
	change.release()

	again.reached(second)
	if !other {
		again.release()
		r.finish(second, 0)
		r.is(choice)
		if got := r.launches(); got != 1 {
			r.t.Fatalf("%d launches", got)
		}
	} else {
		r.closeRound(at(choice))
		r.reopen()
		again.release()
		// The cause is not asserted: a close and an opening that come before
		// this start has stored anything leave no trace of the close.
		r.finish(second, 1, "this start has not succeeded: ")
		r.is(confirmed)
		if got := r.launches(); got != 0 {
			r.t.Fatalf("%d launches", got)
		}
		choice = confirmed
	}
	want := countsFull
	if choice == metadata {
		want = countsMetadata
	}
	r.exportsAre(want)
}

// serve --detach at another choice is held between its first reading and the
// exclusive lock. A team start of one worker launches meanwhile, and that
// worker lives and is not ready.
func filesOfAnother(r *rig, teamStart []string, other bool) {
	if teamStart[1] == "up" {
		r.write("team.tsv", strings.Replace(team, orchestrator+"\t", "#off "+orchestrator+"\t", 1))
	}
	worker := tester
	if teamStart[1] == "up" {
		worker = implementer
	}
	var h *point
	var serve *child
	if other {
		h, serve = r.held(round.PointFirstReading, at(metadata), serveArgs...)
	}
	ready := r.atWork()
	starting := r.start(at(full), teamStart...)
	r.launched(starting, worker)
	if other {
		h.release()
		r.finish(serve, 1, "a registered worker is live or cannot be confirmed absent ("+worker+")")
	}
	ready(worker)
	r.finish(starting, 0)
	r.is(full)
	if teamStart[1] == "up" {
		r.servicePID()
		r.stop()
	}
	r.exportsAre(countsFull)
}

// The same with serve at the choice of the team start, and a telemetry daemon
// that starts after its look and makes it fail.
func filesOfTheSame(r *rig, other bool) {
	var first, refusals *point
	var serve *child
	if other {
		var firstEnv, refusalsEnv []string
		first, firstEnv = r.holdAs("HOLD", round.PointFirstReading, 0)
		refusals, refusalsEnv = r.holdAs("HOLD2", round.PointRefusals, 0)
		serve = r.start(append(append(at(full), firstEnv...), refusalsEnv...), serveArgs...)
		first.reached(serve)
	}
	ready := r.atWork()
	starting := r.start(at(full), addArgs...)
	r.launched(starting, tester)
	if other {
		first.release()
		refusals.reached(serve)
		daemon := r.daemon(full)
		refusals.release()
		r.finish(serve, 1, daemonRuns)
		daemon.end()
		r.noService()
		r.is("none tentative=full")
	}
	ready(tester)
	r.finish(starting, 0)
	r.is(full)
	r.exportsAre(countsFull)
}

func foregroundAnother(r *rig, other bool) {
	r.stored(off)
	if !other {
		c := r.start(at(full), foregroundArgs...)
		r.running(c, full)
		if got := r.delivers(); got != full {
			r.t.Fatalf("the service sends %q", got)
		}
		c.end()
		r.finish(c, 0, "serve: running (pid ")
		r.is(full)
		return
	}
	r.exits(0, at(off), serveArgs, "serve: started (pid ")
	before := r.bytes()
	r.exits(1, at(full), foregroundArgs, "the active choice of the round is off", "the service runs")
	if got := r.bytes(); got != before {
		r.t.Fatalf("the stored choice has changed: %s", got)
	}
	r.stop()
}

// serve in the foreground fails after its store. With the other command, a
// whole close comes before the rename that takes its choice out.
func foregroundFailure(r *rig, other bool) {
	r.stored(full)
	stored, storedEnv := r.holdAs("HOLD", round.PointStored, 0)
	takeOut, takeOutEnv := r.holdAs("HOLD2", round.PointTakeOut, 0)
	env := append(at(metadata), storedEnv...)
	if other {
		env = append(env, takeOutEnv...)
	}
	c := r.start(env, foregroundArgs...)
	stored.reached(c)
	daemon := r.daemon(metadata)
	stored.release()
	if !other {
		r.finish(c, 1, daemonRuns)
		r.is(full)
		daemon.end()
		r.noService()
		r.exportsAre(countsFull)
		return
	}
	takeOut.reached(c)
	daemon.end()
	// The service still has its lock here, so close waits for it.
	closing := r.start(at(metadata), r.closeArgs()...)
	r.wait("state/closed", func() bool { return round.Closed(r.dir, nil) })
	takeOut.release()
	r.finish(c, 1, daemonRuns)
	r.finish(closing, 0)
	r.is(full + " tentative=" + metadata)
	r.exportsAre(countsMetadata)
}

// serve --detach at full is held just before it records its success.
func message(r *rig, confirmed string, other bool) {
	r.stored(confirmed)
	h, c := r.held(round.PointMarkers, at(full), serveArgs...)
	if !other {
		h.release()
		r.finish(c, 0, "serve: started (pid ")
		r.is(full)
		r.stop()
		r.exportsAre(countsFull)
		return
	}
	r.closeRound(at(full))
	h.release()
	output := r.finish(c, 1, "this start has not succeeded: a close began while it ran")
	says := strings.Contains(output, "the choice of this start is not the active one")
	want := countsFull
	if confirmed == off {
		want = countsOff
	}
	if says != (confirmed == off) {
		r.t.Fatalf("the message with %s confirmed: %q", confirmed, output)
	}
	r.noService()
	r.exportsAre(want)
}

// up is held just before it records its success, at its first ready worker.
func serviceOfUp(r *rig, other bool) {
	h, c := r.held(round.PointMarkers, at(full), upArgs...)
	if other {
		r.closeRound(at(full))
		r.reopen()
	}
	h.release()
	if !other {
		r.finish(c, 0, "serve: started (pid ")
		r.is(full)
		r.stop()
		return
	}
	output := r.finish(c, 0, "this start has not succeeded: a close began while it ran",
		"bin/factory serve --detach with the same settings starts the service and records the choice")
	if strings.Contains(output, "serve: started") {
		r.t.Fatalf("an overtaken up made a service: %q", output)
	}
	r.noService()
	r.is("none tentative=full")
	r.exits(0, at(full), serveArgs, "serve: started (pid ")
	r.is(full)
	r.stop()
}

// A team start whose launch Core rejects is held before the rename that takes
// its choice out.
func takenOut(r *rig, choice, by string) {
	r.stored(full)
	r.reject()
	h, c := r.held(round.PointTakeOut, at(choice), addArgs...)
	switch by {
	case "a close":
		r.closeRound(at(choice))
	case "a close that is cut off":
		cut, closing := r.held(round.PointCloseFiles, at(choice), r.closeArgs()...)
		r.kill(closing)
		cut.release()
		if round.Closed(r.dir, nil) {
			r.t.Fatal("the close that was cut off has closed the round")
		}
	}
	h.release()
	r.finish(c, 1, "name_taken")
	if by == "nothing" {
		r.is(full)
		r.exportsAre(countsFull)
		return
	}
	r.is(full + " tentative=" + choice)
	want := countsMetadata
	if choice == off {
		want = countsOff
	}
	r.exportsAre(want)
	// A new start at full settles it.
	if by == "a close" {
		r.reopen()
	}
	r.exits(0, at(full), serveArgs, "serve: started (pid ")
	r.is(full)
	r.stop()
	r.exportsAre(countsFull)
}
