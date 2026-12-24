package startordertest

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// A start at full that is held after its store, in its child, before its
// success or in Core at its first launch: every sender runs with new records,
// at metadata and at full. Then the start fails, succeeds, is killed or meets a
// close, which is a sender too. The senders run once for each held point and
// earlier choice, in the case that goes on to succeed; the other cases of the
// same hold compare the typed exports.
func TestLaunchSafetyTentative(t *testing.T) {
	program := telemetrytest.BuildPackage(t, heldProgram)
	var scenes []scene
	for _, hold := range []string{afterStore, inChild, beforeSuccess, atLaunch} {
		for _, earlier := range []string{off, metadata, ""} {
			for _, then := range []string{"fails", "succeeds", "is killed", "meets a close"} {
				if hold == beforeSuccess && then == "fails" {
					continue // a ready start fails only when it is overtaken
				}
				name := hold + " after " + earlier + ", which " + then
				if earlier == "" {
					name = hold + " after no choice, which " + then
				}
				scenes = append(scenes, scene{name, func(r *rig) { tentative(r, hold, earlier, then) }})
			}
		}
	}
	for _, by := range []string{"export", "daemon"} {
		for _, lowered := range []bool{true, false} {
			with := map[bool]string{true: "lowered records", false: "records as the start had them"}[lowered]
			scenes = append(scenes,
				scene{"a worker's " + by + " under full with " + with, func(r *rig) { workerUnder(r, full, by, lowered) }})
		}
	}
	for _, lowered := range []bool{true, false} {
		with := map[bool]string{true: "lowered records", false: "records that allow it"}[lowered]
		scenes = append(scenes,
			scene{"a worker's full left in its environment, " + with, func(r *rig) { workerUnder(r, "", "export", lowered) }},
			scene{"a worker's command and no start, " + with, func(r *rig) { workerWithoutStart(r, lowered) }})
	}
	play(t, program, scenes)
}

const (
	afterStore    = "after its store"
	inChild       = "in its child"
	beforeSuccess = "before its success"
	atLaunch      = "in Core at its launch"
	refused       = "refused"
)

// may is what each sender may send, typed at metadata and at full.
type may struct{ send, daemon, worker, close [2]string }

var (
	// With off confirmed, nothing may be sent.
	underOff = may{
		send:   [2]string{refused, refused},
		daemon: [2]string{refused, refused},
		worker: [2]string{off, off},
		close:  [2]string{off, off},
	}
	// With metadata confirmed, a tentative full adds nothing.
	underMetadata = may{
		send:   [2]string{metadata, refused},
		daemon: [2]string{metadata, refused},
		worker: [2]string{metadata, metadata},
		close:  [2]string{metadata, off},
	}
	// Without an earlier choice, a tentative full takes nothing away, and after
	// a success at full both modes may be sent.
	underFull = may{
		send:   [2]string{metadata, full},
		daemon: [2]string{metadata, full},
		worker: [2]string{metadata, full},
		close:  [2]string{metadata, full},
	}
)

// launchID registers the launch of the implementer, which Core does not show,
// and returns the environment of a command that it has left behind.
func (r *rig) launchID() []string {
	r.t.Helper()
	herdrtest.RegisterTeam(r.t, r.dir, map[string]string{implementer: "t2"})
	folder, err := round.Open(r.dir)
	if err != nil {
		r.t.Fatal(err)
	}
	register, err := folder.Terminals()
	if err != nil {
		r.t.Fatal(err)
	}
	return []string{herdr.LaunchEnv + "=" + register.Members[implementer].ID}
}

var exportArgs = []string{"telemetry", "export"}

// daemonSends starts a telemetry daemon with a new record and says what it
// sends, or that it is refused.
func (r *rig) daemonSends(env []string, want string) string {
	r.t.Helper()
	c := r.start(env, daemonArgs...)
	defer func() {
		c.end()
		r.wait("the end of the daemon", func() bool { return !r.locked("state/telemetry/daemon.lock") || r.serves() })
	}()
	if want == refused {
		r.wait("the refusal of the daemon", c.ended)
		if c.cmd.ProcessState.ExitCode() == 1 {
			return refused
		}
		return c.text()
	}
	r.wait("the daemon", func() bool { return c.ended() || r.published(c) })
	if c.ended() {
		// With the choice off, a daemon of a worker ends at once.
		if c.cmd.ProcessState.ExitCode() == 0 && want == off {
			return off
		}
		return fmt.Sprintf("ended (%v): %s", c.cmd.ProcessState, c.text())
	}
	if want != off {
		return r.delivers()
	}
	before := len(r.col.Requests())
	marker := r.pending()
	time.Sleep(quiet)
	if got := r.arrived(marker, before); got != "nothing" {
		return got
	}
	return off
}

func (r *rig) closeSends(env []string) string {
	r.t.Helper()
	marker := r.pending()
	before := len(r.col.Requests())
	r.closeRound(env)
	if got := r.arrived(marker, before); got != "nothing" {
		return got
	}
	return off
}

// senders runs every sender but close at both capture modes.
func (r *rig) senders(want may, worker []string, daemonToo bool) {
	r.t.Helper()
	check := func(what, choice, got, expected string) {
		r.t.Helper()
		if got != expected {
			r.t.Fatalf("%s at %s: %s, not %s; stored %q\n%s", what, choice, got, expected, r.record(), r.log())
		}
	}
	for i, choice := range []string{metadata, full} {
		check("export", choice, r.sends(at(choice), exportArgs...), want.send[i])
		check("export --final", choice, r.sends(at(choice), append(exportArgs, "--final")...), want.send[i])
		check("a worker's export", choice, r.sends(append(at(choice), worker...), exportArgs...), want.worker[i])
		if daemonToo {
			check("daemon", choice, r.daemonSends(at(choice), want.daemon[i]), want.daemon[i])
		}
	}
}

func tentative(r *rig, hold, earlier, then string) {
	want := underFull
	switch earlier {
	case off:
		want = underOff
		r.stored(off)
	case metadata:
		want = underMetadata
		r.stored(metadata)
	}
	worker := r.launchID()

	var h *point
	var c *child
	var release func()
	switch hold {
	case afterStore:
		h, c = r.held(round.PointStored, at(full), serveArgs...)
	case inChild:
		h, c = r.held(round.PointLastLook, at(full), serveArgs...)
	case beforeSuccess:
		h, c = r.held(round.PointMarkers, at(full), serveArgs...)
	case atLaunch:
		c, release = r.atCore(tester, at(full), addArgs...)
	}
	if h != nil {
		release = h.release
	}
	stored := "none"
	if earlier != "" {
		stored = earlier
	}
	r.is(stored + " tentative=full")

	// A ready service passes nothing, and no daemon runs beside it.
	ready := hold == beforeSuccess
	if ready {
		r.servicePID()
		before := len(r.col.Requests())
		r.pending()
		time.Sleep(quiet)
		if got := len(r.col.Requests()); got != before {
			r.t.Fatalf("the service sends before its success\n%s", r.log())
		}
	}
	if then == "succeeds" {
		r.senders(want, worker, !ready)
	}
	typed := countsFull
	switch earlier {
	case off:
		typed = countsOff
	case metadata:
		typed = countsMetadata
	}

	child := hold != atLaunch
	switch then {
	case "fails":
		if child {
			// The child cannot publish its process ID: a folder with a file
			// stands where it goes.
			r.write(filepath.Join("state", "serve.pid", "taken"), "")
			release()
			r.finish(c, 1, "did not start")
		} else {
			r.reject()
			release()
			r.finish(c, 1, "name_taken")
		}
		r.is(stored)
		r.exportsAre(typed)
	case "succeeds":
		release()
		r.finish(c, 0)
		r.is(full)
		if child {
			if got := r.delivers(); got != full {
				r.t.Fatalf("the service sends %s after its success", got)
			}
			r.stop()
		}
		r.exportsAre(countsFull)
	case "is killed":
		r.kill(c)
		release()
		runs := false
		switch {
		case hold == inChild || ready:
			// The child that was left becomes a service, and passes nothing.
			r.servicePID()
			before := len(r.col.Requests())
			r.pending()
			time.Sleep(quiet)
			if got := len(r.col.Requests()); got != before {
				r.t.Fatalf("the service of a killed start sends\n%s", r.log())
			}
			runs = true
		case hold == atLaunch:
			r.wait("the launch of the killed start", func() bool { return r.launches() == 1 })
		}
		r.is(stored + " tentative=full")
		r.exportsAre(typed)
		if runs {
			r.stop()
		}
	case "meets a close":
		for i, choice := range []string{metadata, full} {
			if got := r.closeSends(at(choice)); got != want.close[i] {
				r.t.Fatalf("close at %s: %s, not %s; stored %q\n%s", choice, got, want.close[i], r.record(), r.log())
			}
		}
		release()
		code := 1
		if !child {
			code = 0
		}
		r.finish(c, code, "this start has not succeeded: a close began while it ran")
		r.noService()
		r.is(stored + " tentative=full")
		r.exportsAre(typed)
	}
}

// lower makes the Telemetry line of the plan allow metadata only.
func (r *rig) lower() {
	r.t.Helper()
	telemetrytest.Yes(r.t, r.dir, r.col.URL, metadata)
}

// A worker's command has records or an environment that do not agree with the
// stored choice: a lesser choice could be supported where the one that counts
// is not. It sends nothing before, during and after a start that is killed. The
// same case with the records as they were does send.
func workerUnder(r *rig, confirmed, by string, lowered bool) {
	if confirmed != "" {
		r.stored(confirmed)
	}
	worker := append(at(full), r.launchID()...)
	if lowered {
		r.lower()
	}
	// The expected values, before, during and after.
	want := [3]string{off, off, off}
	if !lowered {
		want = [3]string{full, metadata, metadata}
	}
	check := func(i int) {
		r.t.Helper()
		var got string
		if by == "export" {
			got = r.sends(worker, exportArgs...)
		} else {
			got = r.daemonSends(worker, want[i])
		}
		if got != want[i] {
			r.t.Fatalf("a worker's %s %s the start: %s, not %s; stored %q", by, []string{"before", "during", "after"}[i], got, want[i], r.record())
		}
	}
	check(0)
	h, c := r.held(round.PointStored, at(metadata), serveArgs...)
	check(1)
	r.kill(c)
	h.release()
	check(2)
}

func workerWithoutStart(r *rig, lowered bool) {
	r.stored(full)
	worker := append(at(metadata), r.launchID()...)
	want := metadata
	if lowered {
		r.lower()
		want = off
	}
	if got := r.sends(worker, exportArgs...); got != want {
		r.t.Fatalf("a worker's export with no start: %s, not %s", got, want)
	}
}
