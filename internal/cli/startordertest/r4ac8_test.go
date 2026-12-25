package startordertest

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// A start at full that has not succeeded adds nothing, beside a close that is
// whole, held or killed, beside the event, and after the round is opened again.
// The round before it is at off or at metadata, with the yes to full and its
// lines in place.
func TestLaunchSafetyR4AC8(t *testing.T) {
	program := telemetrytest.BuildPackage(t, heldProgram)
	var scenes []scene
	for _, earlier := range []string{off, metadata} {
		after := ", after " + earlier
		for _, start := range [][]string{serveArgs, addArgs} {
			for _, held := range []string{afterStore, beforeSuccess} {
				scenes = append(scenes, scene{start[0] + " " + start[1] + " held " + held + ", beside a close and an opening" + after,
					func(r *rig) { reopened(r, earlier, start, held) }})
			}
		}
		scenes = append(scenes, scene{"add held at its launch, beside a close and an opening" + after,
			func(r *rig) { reopened(r, earlier, addArgs, atLaunch) }})
		for _, point := range []round.StartPoint{round.PointCloseTemp, round.PointCloseFiles} {
			for _, how := range []string{"held, the close ends first", "held, the start ends first", "killed"} {
				for _, second := range []bool{false, true} {
					name := "a close " + how + " after its temporary file"
					if point == round.PointCloseFiles {
						name = "a close " + how + " after it took the files"
					}
					if second {
						name = "a second close, " + name
					}
					scenes = append(scenes, scene{name + after, func(r *rig) { heldClose(r, earlier, point, how, second) }})
				}
			}
		}
		scenes = append(scenes,
			scene{"the event before the success" + after, func(r *rig) { eventBeforeSuccess(r, earlier) }},
			scene{"a folder at state/closed" + after, func(r *rig) { folderAtClosed(r, earlier) }},
			scene{"a success before the close" + after, func(r *rig) { successBeforeClose(r, earlier) }})
	}
	for _, then := range []string{"is held", "is killed"} {
		scenes = append(scenes, scene{"a narrower success beside a held close, then a start at full that " + then,
			func(r *rig) { narrowerBesideClose(r, then) }})
	}
	for _, start := range [][]string{serveArgs, addArgs} {
		scenes = append(scenes,
			scene{start[0] + " with the confirmed choice, overtaken", func(r *rig) { confirmedOvertaken(r, start) }})
	}
	scenes = append(scenes,
		scene{"up overtaken at its first launch and opened again", upReopened},
		scene{"a narrower start that was overtaken and then failed", narrowerOvertaken},
		scene{"a start that has begun again, beside a close", func(r *rig) { lockChange(r, metadata, full, true) }},
		scene{"a yes taken out before the close and put back", yesPutBack})
	play(t, program, scenes)
}

// sent is how often the record of a marker has reached the collector.
func (r *rig) sent(marker string) int {
	n := 0
	for _, request := range r.col.Requests() {
		if bytes.Contains(request.RawBody, []byte(marker)) {
			n++
		}
	}
	return n
}

// restricted is what holds after a start at full that has not succeeded: first,
// with no command typed, nothing comes to the collector and no service holds
// its lock. Then the exports by hand, by a worker and by close send no more
// than the choice before the start, in the open round and after the close.
func (r *rig) restricted(earlier string, worker []string) {
	r.t.Helper()
	r.silent()
	want, ofWorker := countsOff, off
	if earlier == metadata {
		want, ofWorker = countsMetadata, metadata
	}
	r.exportsAre(want)
	if worker != nil {
		if got := r.sends(append(at(full), worker...), exportArgs...); got != ofWorker {
			r.t.Fatalf("a worker's export: %s, not %s; stored %q", got, ofWorker, r.record())
		}
	}
	if got := r.closeSends(at(full)); got != off {
		r.t.Fatalf("close at full sends %s; stored %q", got, r.record())
	}
	r.silent()
	r.exportsAre(want)
}

// contrast stops what is left and starts again at full: that start counts.
func (r *rig) contrast() {
	r.t.Helper()
	if !round.Closed(r.dir, nil) {
		r.t.Fatal("the round is not closed")
	}
	r.reopen()
	r.exits(0, at(full), serveArgs, "serve: started (pid ")
	r.is(full)
	if got := r.delivers(); got != full {
		r.t.Fatalf("the service of the new start sends %s", got)
	}
	r.stop()
	marker := r.pending()
	if got := r.run(at(full), exportArgs...); got.code != 0 || r.sent(marker) != 1 {
		r.t.Fatalf("the export after the new start: exit %d %q, sent %d times", got.code, got.errOut, r.sent(marker))
	}
	marker = r.pending()
	if got := r.closeSends(at(full)); got != full {
		r.t.Fatalf("close at full after the new start sends %s", got)
	}
	if got := r.run(at(full), exportArgs...); got.code != 0 || r.sent(marker) != 1 {
		r.t.Fatalf("the record of the close: exit %d %q, sent %d times", got.code, got.errOut, r.sent(marker))
	}
}

// overtaken waits for a start that a close has overtaken: serve --detach exits
// 1 and add 0.
func (r *rig) overtaken(c *child, start []string) {
	r.t.Helper()
	code := 1
	if start[0] == "agents" {
		code = 0
	}
	output := r.finish(c, code, "this start has not succeeded: a close began while it ran")
	if strings.Contains(output, "serve: started") {
		r.t.Fatalf("an overtaken start made a service: %q", output)
	}
}

func reopened(r *rig, earlier string, start []string, held string) {
	r.stored(earlier)
	worker := r.launchID()
	var c *child
	var release func()
	switch held {
	case afterStore:
		var h *point
		h, c = r.held(round.PointStored, at(full), start...)
		release = h.release
	case beforeSuccess:
		var h *point
		h, c = r.held(round.PointMarkers, at(full), start...)
		release = h.release
	case atLaunch:
		c, release = r.atCore(tester, at(full), start...)
	}
	r.closeRound(at(off))
	r.reopen()
	release()
	r.overtaken(c, start)
	r.noService()
	r.is(earlier + " tentative=full")
	r.restricted(earlier, worker)
	// What the start launched is stopped.
	if start[0] == "agents" && r.launches() > 0 {
		r.reopen()
		r.remove(tester)
		r.closeRound(at(off))
	}
	r.contrast()
}

// A close is held or killed at a point while a start at full is held just
// before it records its success. With second, a whole close has come before and
// its file is removed.
func heldClose(r *rig, earlier string, point round.StartPoint, how string, second bool) {
	r.stored(earlier)
	worker := r.launchID()
	start, c := r.held(round.PointMarkers, at(full), serveArgs...)
	if second {
		r.closeRound(at(off))
		r.reopen()
	}
	closed, closing := r.held(point, at(off), r.closeArgs()...)

	// The start succeeds only when the close has not come to its file.
	succeeds := point == round.PointCloseTemp && !second
	switch how {
	case "held, the close ends first":
		closed.release()
		r.finish(closing, 0)
		succeeds = false
		start.release()
	case "held, the start ends first":
		start.release()
		r.wait("the start beside the held close", c.ended)
		closed.release()
		r.finish(closing, 0)
	case "killed":
		r.kill(closing)
		closed.release()
		start.release()
	}
	if succeeds {
		r.finish(c, 0, "serve: started (pid ")
		if how == "killed" {
			r.is(full)
			r.stop()
			return
		}
		r.noService()
		r.is(full)
		r.exportsAre(countsFull)
		return
	}
	r.overtaken(c, serveArgs)
	r.noService()
	r.is(earlier + " tentative=full")
	if how == "killed" {
		// The round is open, and the start succeeds when it is run again.
		r.silent()
		r.exits(0, at(full), serveArgs, "serve: started (pid ")
		r.is(full)
		r.stop()
		return
	}
	r.restricted(earlier, worker)
}

// The event closes the round after the start has looked at the markers.
func eventBeforeSuccess(r *rig, earlier string) {
	r.stored(earlier)
	worker := r.launchID()
	h, c := r.held(round.PointMarkers, at(full), serveArgs...)
	r.event()
	h.release()
	// Whether it records its success or not, the doubt leaves what stood
	// before.
	r.wait("the start", c.ended)
	if c.cmd.ProcessState.ExitCode() == 0 {
		r.stop()
	}
	r.noService()
	r.restricted(earlier, worker)
	r.reopen()
	r.restricted(earlier, worker)
}

func folderAtClosed(r *rig, earlier string) {
	r.stored(earlier)
	h, c := r.held(round.PointStored, at(full), serveArgs...)
	if err := os.Mkdir(filepath.Join(r.dir, "state", "closed"), 0o700); err != nil {
		r.t.Fatal(err)
	}
	r.exits(1, at(off), r.closeArgs(), "state/closed")
	h.release()
	r.finish(c, 0, "serve: started (pid ")
	r.is(full)
	if got := r.delivers(); got != full {
		r.t.Fatalf("the service sends %s", got)
	}
	r.stop()
	r.exportsAre(countsFull)
}

func successBeforeClose(r *rig, earlier string) {
	r.stored(earlier)
	r.exits(0, at(full), serveArgs, "serve: started (pid ")
	r.closeRound(at(off))
	r.noService()
	r.is(full)
	r.exportsAre(countsFull)
}

// A round at full: a close is held before state/closed is there, a start at
// metadata succeeds and stops, and one at full is held or killed.
func narrowerBesideClose(r *rig, then string) {
	r.stored(full)
	closed, closing := r.held(round.PointCloseTemp, at(off), r.closeArgs()...)
	r.exits(0, at(metadata), serveArgs, "serve: started (pid ")
	r.stop()
	h, c := r.held(round.PointStored, at(full), serveArgs...)
	if then == "is killed" {
		r.kill(c)
		h.release()
	}
	r.exportsAre(countsMetadata)
	closed.release()
	r.finish(closing, 0)
	r.exportsAre(countsMetadata)
	if then == "is held" {
		h.release()
		r.overtaken(c, serveArgs)
		r.noService()
	}
	r.silent()
	r.exportsAre(countsMetadata)
}

// The choice of the start is the confirmed one: an export at it still sends.
func confirmedOvertaken(r *rig, start []string) {
	r.stored(metadata)
	h, c := r.held(round.PointMarkers, at(metadata), start...)
	r.closeRound(at(off))
	h.release()
	code := 1
	if start[0] == "agents" {
		code = 0
	}
	output := r.finish(c, code, "this start has not succeeded: a close began while it ran")
	if strings.Contains(output, "not the active one") {
		r.t.Fatalf("the message with the confirmed choice: %q", output)
	}
	r.noService()
	r.is(metadata)
	r.exportsAre(countsMetadata)
}

func upReopened(r *rig) {
	r.stored(off)
	up, release := r.atCore(orchestrator, at(full), upArgs...)
	r.closeRound(at(off))
	r.reopen()
	release()
	output := r.finish(up, 0, "this start has not succeeded: a close began while it ran")
	if strings.Contains(output, "serve: started") {
		r.t.Fatalf("an overtaken up made a service: %q", output)
	}
	r.noService()
	r.is("off tentative=full")
	r.restricted(off, nil)
}

func narrowerOvertaken(r *rig) {
	r.stored(full)
	h, c := r.held(round.PointStored, at(metadata), serveArgs...)
	r.closeRound(at(off))
	r.reopen()
	h.release()
	r.overtaken(c, serveArgs)
	r.noService()
	r.is("full tentative=metadata")
	r.silent()
	r.exportsAre(countsMetadata)
	r.closeRound(at(off))
	r.exportsAre(countsMetadata)
}

func yesPutBack(r *rig) {
	r.stored(metadata)
	plan := string(r.read("PLAN.md"))
	var without []string
	for _, line := range strings.Split(plan, "\n") {
		if !strings.HasPrefix(line, "- **Telemetry:**") {
			without = append(without, line)
		}
	}
	if len(without) == len(strings.Split(plan, "\n")) {
		r.t.Fatalf("the plan has no Telemetry line:\n%s", plan)
	}
	r.write("PLAN.md", strings.Join(without, "\n"))
	const refusedBoth = "full:refused metadata:refused"
	r.exportsAre(refusedBoth)
	r.closeRound(at(off))
	r.exportsAre(refusedBoth)
	r.write("PLAN.md", plan)
	r.exportsAre(countsMetadata)
	r.closeRound(at(off))
	r.exportsAre(countsMetadata)
}
