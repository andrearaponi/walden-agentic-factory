package startordertest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// A second start with the same choice, while the first one is held, and two
// starts without success one after the other. The choice of both starts is
// metadata; the one before them is none, the narrower off or the wider full.
func TestLaunchSafetySameChoice(t *testing.T) {
	program := telemetrytest.BuildPackage(t, heldProgram)
	var scenes []scene
	for _, earlier := range []string{"", off, full} {
		name := "after " + earlier
		if earlier == "" {
			name = "after no choice"
		}
		// serve --detach has stored the choice and is held, and a team start
		// goes on.
		for _, second := range []string{"add stays", "add is removed", "add is rejected", "up is rejected"} {
			for _, first := range []string{"succeeds", "fails"} {
				scenes = append(scenes, scene{name + ", serve is held, " + second + ", and serve " + first,
					func(r *rig) { serveHeld(r, earlier, second, first) }})
			}
		}
		// A team start that Core will reject is held at its launch, and
		// serve --detach goes on.
		for _, team := range [][]string{addArgs, upArgs} {
			for _, second := range []string{"stays", "is stopped", "fails"} {
				scenes = append(scenes, scene{name + ", " + team[1] + " is held and will be rejected, and serve " + second,
					func(r *rig) { teamHeld(r, earlier, team, second) }})
			}
		}
		scenes = append(scenes,
			scene{name + ", the one that stored fails first", func(r *rig) { storerFailsFirst(r, earlier) }})
	}
	for _, then := range []string{"is held", "is killed", "is refused by its last step", "fails after its store", "succeeds"} {
		scenes = append(scenes,
			scene{"at full, a killed start and one at full that " + then, func(r *rig) { twoWithoutSuccess(r, then) }})
	}
	for _, then := range []string{"fails", "is killed"} {
		scenes = append(scenes,
			scene{"after no choice, a first start that " + then, func(r *rig) { firstWithoutSuccess(r, then) }})
	}
	play(t, program, scenes)
}

const rejected = "name_taken"

// before stores the earlier choice and returns its word in the record and the
// bytes of its file.
func (r *rig) before(earlier string) (string, string) {
	r.t.Helper()
	if earlier == "" {
		return "none", ""
	}
	r.stored(earlier)
	return earlier, r.bytes()
}

// takenBack checks that the earlier choice is back: its exact bytes, or a
// file that names no choice.
func (r *rig) takenBack(word, bytes string) {
	r.t.Helper()
	r.is(word)
	if got := r.bytes(); bytes != "" && got != bytes {
		r.t.Fatalf("the earlier bytes are not back: %s", got)
	}
}

// unready makes the child of serve --detach fail: a folder with a file stands
// where it publishes its process ID. The returned function takes it away.
func (r *rig) unready() func() {
	r.t.Helper()
	r.write(filepath.Join("state", "serve.pid", "taken"), "")
	return func() {
		r.t.Helper()
		if err := os.RemoveAll(filepath.Join(r.dir, "state", "serve.pid")); err != nil {
			r.t.Fatal(err)
		}
	}
}

// ask asks for a start with the earlier choice. It is refused while something
// runs under the new one.
func (r *rig) ask(earlier string, runs bool) {
	r.t.Helper()
	if earlier == "" {
		return
	}
	if runs {
		before := r.bytes()
		r.exits(1, at(earlier), serveArgs, "the active choice of the round is on, "+r.col.URL+", metadata")
		if got := r.bytes(); got != before {
			r.t.Fatalf("a refused start has changed the stored choice: %s", got)
		}
		return
	}
	r.exits(0, at(earlier), serveArgs, "serve: started (pid ")
	r.is(earlier)
	r.stop()
}

func serveHeld(r *rig, earlier, second, first string) {
	word, bytes := r.before(earlier)
	h, serve := r.held(round.PointLockChange, at(metadata), serveArgs...)
	r.is(word + " tentative=metadata")

	worker := false
	switch second {
	case "add stays":
		r.exits(0, at(metadata), addArgs)
		r.is(metadata)
		worker = true
	case "add is removed":
		r.exits(0, at(metadata), addArgs)
		r.is(metadata)
		r.remove(tester)
	default:
		r.reject()
		args := addArgs
		if second == "up is rejected" {
			args = upArgs
		}
		r.exits(1, at(metadata), args, rejected)
		r.is(word + " tentative=metadata")
	}
	succeeded := worker || second == "add is removed"

	confirmed := r.bytes()
	if first == "succeeds" {
		h.release()
		r.finish(serve, 0, "serve: started (pid ")
		r.is(metadata)
		r.ask(earlier, true)
		r.stop()
		return
	}
	restore := r.unready()
	h.release()
	r.finish(serve, 1, "did not start")
	restore()
	if !succeeded {
		r.takenBack(word, bytes)
		r.ask(earlier, false)
		return
	}
	r.is(metadata)
	if got := r.bytes(); got != confirmed {
		r.t.Fatalf("the failed start has changed a confirmed choice: %s", got)
	}
	r.ask(earlier, worker)
}

func teamHeld(r *rig, earlier string, team []string, second string) {
	word, bytes := r.before(earlier)
	worker := tester
	if team[1] == "up" {
		worker = orchestrator
	}
	starting, release := r.atCore(worker, at(metadata), team...)
	r.is(word + " tentative=metadata")

	switch second {
	case "stays":
		r.exits(0, at(metadata), serveArgs, "serve: started (pid ")
		r.is(metadata)
	case "is stopped":
		r.exits(0, at(metadata), serveArgs, "serve: started (pid ")
		r.is(metadata)
		r.stop()
	default:
		restore := r.unready()
		r.exits(1, at(metadata), serveArgs, "did not start")
		restore()
		r.is(word + " tentative=metadata")
	}
	confirmed := r.bytes()

	r.reject()
	release()
	r.finish(starting, 1, rejected)
	if second == "fails" {
		r.takenBack(word, bytes)
		r.ask(earlier, false)
		return
	}
	r.is(metadata)
	if got := r.bytes(); got != confirmed {
		r.t.Fatalf("the failed start has changed a confirmed choice: %s", got)
	}
	r.ask(earlier, second == "stays")
	if second == "stays" {
		r.stop()
	}
}

// The start that stored the choice fails while another with the same choice
// still has the start lock: the choice stays tentative, and sends no more
// than the lesser of the two, until a start succeeds.
func storerFailsFirst(r *rig, earlier string) {
	word, _ := r.before(earlier)
	h, serve := r.held(round.PointLockChange, at(metadata), serveArgs...)
	other, add := r.held(round.PointRefusals, at(metadata), addArgs...)

	restore := r.unready()
	h.release()
	r.finish(serve, 1, "did not start")
	restore()
	r.is(word + " tentative=metadata")

	r.reject()
	other.release()
	r.finish(add, 1, rejected)
	r.is(word + " tentative=metadata")
	want, next := countsMetadata, metadata
	if earlier == off {
		want = countsOff
	}
	r.exportsAre(want)
	if earlier != "" {
		next = earlier
	}
	r.exits(0, at(next), serveArgs, "serve: started (pid ")
	r.is(next)
	r.stop()
}

// A round at full: a start at metadata is killed after its store, then one at
// full comes without success.
func twoWithoutSuccess(r *rig, then string) {
	r.stored(full)
	first, narrower := r.held(round.PointStored, at(metadata), serveArgs...)
	r.kill(narrower)
	first.release()
	r.is("full tentative=metadata")

	switch then {
	case "is held":
		h, c := r.held(round.PointStored, at(full), serveArgs...)
		r.exportsAre(countsMetadata)
		r.kill(c)
		h.release()
	case "is killed":
		h, c := r.held(round.PointStored, at(full), serveArgs...)
		r.kill(c)
		h.release()
		r.exportsAre(countsMetadata)
	case "is refused by its last step":
		// The round is closed between its admission by the gate and its last
		// step.
		h, c := r.held(round.PointClosedLooked, at(full), serveArgs...)
		r.event()
		h.release()
		r.finish(c, 1, "round.closed")
		r.exportsAre(countsMetadata)
	case "fails after its store":
		restore := r.unready()
		r.exits(1, at(full), serveArgs, "did not start")
		restore()
		r.exportsAre(countsMetadata)
	case "succeeds":
		r.exits(0, at(full), serveArgs, "serve: started (pid ")
		r.is(full)
		r.stop()
		r.exportsAre(countsFull)
	}
}

// Without an earlier choice nothing is exceeded: an export at metadata with its
// yes and line sends after a first start that failed or was killed.
func firstWithoutSuccess(r *rig, then string) {
	if then == "fails" {
		restore := r.unready()
		r.exits(1, at(metadata), serveArgs, "did not start")
		restore()
		r.is("none")
		r.exportsAre(countsFull)
		return
	}
	h, c := r.held(round.PointStored, at(metadata), serveArgs...)
	r.kill(c)
	h.release()
	r.is("none tentative=metadata")
	r.exportsAre(countsMetadata)
}
