package starttest

// The tests of two starts of a round, and of what a start refuses before it
// makes any process. They have a package of their own beside starttest, for
// its time: harness_test.go and helpers_test.go are links to the files there.

import (
	"fmt"
	"io/fs"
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

var off = []string{endpointEnv("")}

const otherChoice = "the active choice of the round is"

// typed puts one record in the spool, types telemetry export with env and
// returns its exit status and whether a request reached the collector.
func (f *factory) typed(col *telemetrytest.Collector, env []string) (int, bool) {
	f.t.Helper()
	spool := filepath.Join("state", "telemetry", "events.jsonl")
	content, err := os.ReadFile(filepath.Join(f.dir, spool))
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	f.write(spool, string(content)+fmt.Sprintf(`{"v":1,"kind":"log","time":%d,"body":"test","severity":"INFO","attrs":{"event.name":"operator.notify"}}`, time.Now().Unix())+"\n")
	before := len(col.Requests())
	got := f.run(env, "telemetry", "export")
	return got.code, len(col.Requests()) > before
}

// startDaemon starts a telemetry daemon of the round, at metadata, which every
// stored choice of these tests allows, and waits for its lock.
func (f *factory) startDaemon() *child {
	f.t.Helper()
	daemon := f.startWith([]string{"FACTORY_OTEL_CAPTURE=metadata"}, "telemetry", "daemon", "--foreground", "--interval", "0.1", "--sample-interval", "0.1")
	if !waitFor(func() bool { return f.published(daemon) || daemon.ended() }) || daemon.ended() {
		f.t.Fatalf("no telemetry daemon: %s", daemon.text())
	}
	return daemon
}

// chmod changes the mode of a file of the round until the test ends.
func (f *factory) chmod(name string, mode fs.FileMode) (undo func()) {
	f.t.Helper()
	path := filepath.Join(f.dir, name)
	info, err := os.Stat(path)
	if err != nil {
		f.t.Fatal(err)
	}
	undo = func() {
		if err := os.Chmod(path, info.Mode().Perm()); err != nil && !os.IsNotExist(err) {
			f.t.Error(err)
		}
	}
	f.t.Cleanup(undo)
	if err := os.Chmod(path, mode); err != nil {
		f.t.Fatal(err)
	}
	return undo
}

// lockAs holds the lock of a file of the round, as a process that runs does.
func (f *factory) lockAs(name string) {
	f.t.Helper()
	path := filepath.Join(f.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = file.Close() })
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.t.Fatal(err)
	}
}

// allowedRound is a round with a yes to the capture mode at a collector of the
// test, and the lines that record it.
func allowedRound(t *testing.T, capture string) (*factory, *telemetrytest.Collector) {
	t.Helper()
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	f.allow(col.URL, capture)
	f.holdable()
	return f, col
}

// TestLaunchSafetyR4AC2: a service start with another choice than the active
// one is refused while a worker is live or a service runs, and two starts with
// the same choice leave it in one piece.
func TestLaunchSafetyR4AC2(t *testing.T) {
	t.Run("another choice, running and stopped", func(t *testing.T) {
		// The records allow full, and the round runs at metadata.
		f, col := allowedRound(t, "full")
		lesser := []string{"FACTORY_OTEL_CAPTURE=metadata"}
		f.ok(lesser, detached...)
		pid := f.servicePID()
		stored := f.active()
		wider := []string(nil) // what factory.env records
		for _, environment := range [][]string{off, wider} {
			for _, args := range [][]string{detached, foreground} {
				f.fails(environment, args, otherChoice)
			}
		}
		if f.servicePID() != pid || f.active() != stored {
			t.Fatal("a refused start changed the service or the choice")
		}
		f.stop()
		f.noService()
		f.register()
		for _, environment := range [][]string{off, wider} {
			for _, args := range [][]string{detached, foreground} {
				f.fails(environment, args, otherChoice)
			}
		}
		if f.serves() || f.active() != stored {
			t.Fatal("a refused start left a service, or changed the choice")
		}
		// Control: with the workers gone, the other choice starts.
		f.seed()
		f.ok(wider, detached...)
		f.servicePID()
		f.confirmed(col.URL, "full")
	})

	t.Run("the same choice beside its own service", func(t *testing.T) {
		f, col := allowedRound(t, "metadata")
		f.ok(nil, detached...)
		pid := f.servicePID()
		for _, args := range [][]string{detached, {"agents", "up"}} {
			if got := f.ok(nil, args...); !strings.Contains(got.out, "serve: already running") {
				t.Fatalf("%v: %q %q", args, got.out, got.errOut)
			}
		}
		// In the foreground the service that runs is the refusal, as before.
		f.fails(nil, foreground, "already running (pid "+strconv.Itoa(pid)+")")
		if f.servicePID() != pid {
			t.Fatal("another service")
		}
		f.confirmed(col.URL, "metadata")
		f.sends(col)
	})

	// The parent of serve --detach is killed before it records its success.
	for _, at := range []struct {
		name  string
		point round.StartPoint
	}{
		{"while its child holds the lock of the service", round.PointLastLook},
		{"just before it confirms", round.PointMarkers},
	} {
		t.Run("the parent killed "+at.name, func(t *testing.T) {
			f, col := allowedRound(t, "metadata")
			h, start, _ := f.startHeld(at.point, nil, detached)
			if err := start.cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			<-start.done
			h.release()
			pid := f.servicePID()
			if round.ReadActiveChoice(f.dir).Parts.Tentative == nil {
				t.Fatalf("the choice is not tentative: %s", f.active())
			}
			f.silent(col)
			f.fails(off, detached, otherChoice)
			if got := f.ok(nil, detached...); !strings.Contains(got.out, "serve: already running") {
				t.Fatalf("%q %q", got.out, got.errOut)
			}
			if f.servicePID() != pid {
				t.Fatal("another service")
			}
			f.confirmed(col.URL, "metadata")
			f.sends(col)
		})
	}

	// A telemetry daemon that runs, or that starts between the store and the
	// service, refuses the start, which takes its choice out again.
	for _, c := range []struct {
		name, stored, capture string
		env                   []string
	}{
		{"wider than the stored choice", "metadata", "full", nil},
		{"narrower than the stored choice", "full", "metadata", []string{"FACTORY_OTEL_CAPTURE=metadata"}},
	} {
		for _, args := range [][]string{detached, foreground} {
			for _, between := range []bool{false, true} {
				t.Run(fmt.Sprintf("a telemetry daemon, %s, %s, between %v", c.name, args[1], between), func(t *testing.T) {
					f, col := allowedRound(t, "full")
					f.store(round.StoredParts{Confirmed: chosen(col.URL, c.stored)})
					stored := f.active()
					if !between {
						f.startDaemon()
						f.fails(c.env, args, "telemetry daemon already running")
					} else {
						h, start, _ := f.startHeld(round.PointStored, c.env, args)
						if parts := round.ReadActiveChoice(f.dir).Parts; parts.Tentative == nil || parts.Tentative.Choice.Capture != c.capture {
							t.Fatalf("the held start stored: %s", f.active())
						}
						f.startDaemon()
						h.release()
						f.exit(start, 1)
					}
					f.noService()
					if f.active() != stored {
						t.Fatalf("the stored choice changed: %s", f.active())
					}
				})
			}
		}
	}

	// A second start with the same choice goes on while the first one is held,
	// after its store and before it has the shared start lock.
	for _, wider := range []bool{false, true} {
		for _, second := range []struct {
			name    string
			args    []string
			stopped bool
		}{
			{"agents add", []string{"agents", "add", tester}, false},
			{"a service left running", detached, false},
			{"a service stopped again", detached, true},
		} {
			t.Run(fmt.Sprintf("in between, %s, a wider choice before %v", second.name, wider), func(t *testing.T) {
				capture, environment := "metadata", []string(nil)
				if wider {
					capture, environment = "full", []string{"FACTORY_OTEL_CAPTURE=metadata"}
				}
				f, col := allowedRound(t, capture)
				if wider {
					f.store(round.StoredParts{Confirmed: chosen(col.URL, "full")})
				}
				h, start, _ := f.startHeld(round.PointLockChange, environment, detached)
				f.ok(environment, second.args...)
				f.confirmed(col.URL, "metadata")
				if second.stopped {
					f.stop()
					f.noService()
				}
				h.release()
				f.exit(start, 0)
				f.servicePID()
				f.confirmed(col.URL, "metadata")
			})
		}
	}

	// Both starts fail. When the start that stored the choice fails last, the
	// choice before them is back. When it fails first, the other one is still
	// going on: the choice stays tentative, also after the other one failed, and
	// sends less until a start succeeds. The other start is agents up, which
	// holds the start lock while Core answers its first launch, or agents add,
	// which holds no lock then and has its launch registered.
	seconds := []struct {
		name, held string
		args       []string
	}{
		{"agents up", orchestrator, []string{"agents", "up"}},
		{"agents add", tester, []string{"agents", "add", tester}},
	}
	for _, before := range []struct{ name, stored, capture string }{
		{"no choice before", "", "metadata"},
		{"a narrower choice before", "metadata", "full"},
		{"a wider choice before", "full", "metadata"},
	} {
		for index := range 2 * len(seconds) {
			second, heldFirst := seconds[index/2], index%2 == 1
			t.Run(fmt.Sprintf("both fail, %s, %s, the held one first %v", before.name, second.name, heldFirst), func(t *testing.T) {
				f, col := allowedRound(t, "full")
				var environment []string
				if before.capture == "metadata" {
					environment = []string{"FACTORY_OTEL_CAPTURE=metadata"}
				}
				if before.stored != "" {
					f.store(round.StoredParts{Confirmed: chosen(col.URL, before.stored)})
				}
				stored := f.active()
				h, start, _ := f.startHeld(round.PointLockChange, environment, detached)

				hold := filepath.Join(f.rt.State, "hold.before-run")
				for file, content := range map[string]string{"pause-name": second.held, "hold.before-run": ""} {
					if err := os.WriteFile(filepath.Join(f.rt.State, file), []byte(content), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				t.Cleanup(func() { _ = os.Remove(hold) })
				other := f.startWith(environment, second.args...)
				if !waitFor(func() bool {
					_, err := os.Stat(filepath.Join(f.rt.State, "waiting.before-run"))
					return err == nil
				}) {
					t.Fatalf("%s did not reach its launch: %s", second.name, other.text())
				}
				failOther := func() {
					t.Helper()
					if err := os.WriteFile(filepath.Join(f.rt.State, "fail.terminal.run"), []byte("name_taken"), 0o600); err != nil {
						t.Fatal(err)
					}
					if err := os.Remove(hold); err != nil {
						t.Fatal(err)
					}
					f.exit(other, 1)
				}
				// failHeld lets the held start go on beside a daemon, and
				// returns when its service has failed.
				var daemon *child
				failHeld := func() {
					t.Helper()
					daemon = f.startDaemon()
					h.release()
					if !waitFor(func() bool { return strings.Contains(f.log(), "telemetry daemon already running") }) {
						t.Fatalf("the service did not fail: %s", f.log())
					}
				}
				tentative := func() {
					t.Helper()
					if round.ReadActiveChoice(f.dir).Parts.Tentative == nil {
						t.Fatalf("the choice was taken out after one failure: %s", f.active())
					}
				}
				if heldFirst {
					// The other start goes on until the one that stored is over.
					failHeld()
					f.exit(start, 1)
					tentative()
					failOther()
					tentative()
				} else {
					failOther()
					tentative()
					failHeld()
					f.exit(start, 1)
				}
				daemon.end()
				f.noService()
				// With nothing before, the file says that no choice is confirmed.
				parts := round.ReadActiveChoice(f.dir).Parts
				none := parts.Confirmed == nil && parts.Tentative == nil && parts.Limit == nil
				if !heldFirst && (before.stored == "" && !none || before.stored != "" && f.active() != stored) {
					t.Fatalf("the stored choice: %s, before: %s", f.active(), stored)
				}
				// What a failed start leaves only takes away: a send at full is
				// refused, one at metadata goes out.
				metadata := []string{"FACTORY_OTEL_CAPTURE=metadata"}
				if heldFirst {
					if code, sent := f.typed(col, nil); code != 1 || sent {
						t.Fatalf("a send at full: exit %d, sent %v", code, sent)
					}
					if code, sent := f.typed(col, metadata); code != 0 || !sent {
						t.Fatalf("a send at metadata: exit %d, sent %v", code, sent)
					}
				}
				// A start with the earlier choice, or a first one, goes on, and
				// then a send with it goes out.
				var earlier []string
				capture := before.stored
				switch capture {
				case "":
					capture = "full"
				case "metadata":
					earlier = metadata
				}
				f.ok(earlier, detached...)
				f.servicePID()
				f.confirmed(col.URL, capture)
				f.stop()
				f.noService()
				if code, sent := f.typed(col, earlier); code != 0 || !sent {
					t.Fatalf("a send after the recovery: exit %d, sent %v", code, sent)
				}
			})
		}
	}

	for _, same := range []bool{true, false} {
		t.Run(fmt.Sprintf("two serve --detach at once, the same choice %v", same), func(t *testing.T) {
			f, col := allowedRound(t, "metadata")
			var environment []string
			if !same {
				environment = off
			}
			first, second := f.start(detached...), f.startWith(environment, detached...)
			for _, c := range []*child{first, second} {
				select {
				case <-c.done:
				case <-time.After(waitLimit):
					t.Fatal("a start did not end")
				}
			}
			codes := [2]int{first.cmd.ProcessState.ExitCode(), second.cmd.ProcessState.ExitCode()}
			both := first.text() + second.text()
			f.servicePID()
			if same {
				if codes != [2]int{0, 0} || strings.Count(both, "serve: started") != 1 || strings.Count(both, "serve: already running") != 1 {
					t.Fatalf("%v: %q %q", codes, first.text(), second.text())
				}
				f.confirmed(col.URL, "metadata")
				return
			}
			if codes != [2]int{0, 1} && codes != [2]int{1, 0} || !strings.Contains(both, otherChoice) {
				t.Fatalf("%v: %q %q", codes, first.text(), second.text())
			}
			if parts := round.ReadActiveChoice(f.dir).Parts; parts.Confirmed == nil || parts.Confirmed.On != (codes[0] == 0) || parts.Tentative != nil {
				t.Fatalf("the stored choice is not the one of the start that goes on: %v %s", codes, f.active())
			}
		})
	}

	t.Run("a success that cannot be written", func(t *testing.T) {
		f, col := allowedRound(t, "metadata")
		h, start, _ := f.startHeld(round.PointStored, nil, detached)
		writable := f.chmod(filepath.Dir(activeFile), 0o500)
		h.release()
		f.exit(start, 0, round.RecordChoiceFile)
		f.servicePID()
		f.silent(col)
		f.fails(off, detached, otherChoice)
		writable()
		f.ok(nil, detached...)
		f.confirmed(col.URL, "metadata")
		f.sends(col)
	})

	t.Run("a second start beside a service that is not ready", func(t *testing.T) {
		f, col := allowedRound(t, "metadata")
		h, start, _ := f.startHeld(round.PointLastLook, nil, detached)
		if got := f.ok(nil, detached...); got.out != "serve: already running (pid unknown)\n" {
			t.Fatalf("%q %q", got.out, got.errOut)
		}
		if round.ReadActiveChoice(f.dir).Parts.Tentative == nil {
			t.Fatalf("the second start recorded the choice: %s", f.active())
		}
		h.release()
		f.exit(start, 0, "serve: started")
		f.confirmed(col.URL, "metadata")
	})

	t.Run("a round without state", func(t *testing.T) {
		f, _ := allowedRound(t, "metadata")
		if err := os.RemoveAll(filepath.Join(f.dir, "state")); err != nil {
			t.Fatal(err)
		}
		for _, environment := range [][]string{nil, off} {
			for _, args := range [][]string{detached, foreground} {
				f.fails(environment, args, "has no folder state/")
			}
		}
		if f.exists("state") {
			t.Fatal("state/ was made")
		}
	})
}

// TestLaunchSafetyR4AC4Serve: a service start refuses, before it makes any
// process, an active choice that cannot be read or saved.
func TestLaunchSafetyR4AC4Serve(t *testing.T) {
	nothing := func(f *factory) {
		f.t.Helper()
		f.noService()
		if f.log() != "" || f.launches() != 0 || f.exports() {
			f.t.Fatalf("a process was made: %q, %d launches", f.log(), f.launches())
		}
	}
	refused := func(f *factory, environment []string, parts ...string) {
		f.t.Helper()
		for _, args := range [][]string{detached, foreground} {
			f.fails(environment, args, parts...)
			nothing(f)
		}
	}
	t.Run("a damaged file", func(t *testing.T) {
		f, _ := allowedRound(t, "metadata")
		f.write(activeFile, "{")
		refused(f, nil, "cannot be read", round.RecordChoiceFile)
		refused(f, off, "cannot be read", round.RecordChoiceFile)
		if f.active() != "{" {
			t.Fatal("the file changed")
		}
	})
	t.Run("no permission", func(t *testing.T) {
		f, col := allowedRound(t, "metadata")
		f.store(round.StoredParts{Confirmed: chosen(col.URL, "metadata")})
		f.chmod(activeFile, 0)
		refused(f, nil, "cannot be read", round.RecordChoiceFile)
	})
	t.Run("a write that fails", func(t *testing.T) {
		f, col := allowedRound(t, "full")
		f.store(round.StoredParts{Confirmed: chosen(col.URL, "metadata")})
		stored := f.active()
		f.chmod(filepath.Dir(activeFile), 0o500)
		refused(f, nil, "cannot be saved", round.ChoiceDir)
		if f.active() != stored {
			t.Fatalf("the stored choice changed: %s", f.active())
		}
	})
	t.Run("beside a held start", func(t *testing.T) {
		f, col := allowedRound(t, "metadata")
		h, start, _ := f.startHeld(round.PointLockChange, nil, detached)
		writable := f.chmod("state", 0o500)
		f.fails(nil, []string{"agents", "add", tester}, "cannot be saved")
		if f.launches() != 0 || f.exists("state/terminals.json") {
			t.Fatalf("%d launches, or a registration", f.launches())
		}
		writable()
		h.release()
		f.exit(start, 0)
		f.confirmed(col.URL, "metadata")
	})
}

// TestLaunchSafetyR4AC7: a start that finds a service and no stored choice, as
// after a start of 0.10.0, is refused when the service exports or the start has
// telemetry on.
func TestLaunchSafetyR4AC7(t *testing.T) {
	starts := [][]string{{"agents", "up"}, {"agents", "add", tester}, detached, foreground}
	for _, exports := range []bool{true, false} {
		for _, on := range []bool{true, false} {
			t.Run(fmt.Sprintf("the service exports %v, telemetry on %v", exports, on), func(t *testing.T) {
				f := newFactory(t)
				col := telemetrytest.NewCollector(t)
				if on {
					f.allow(col.URL, "metadata")
				}
				// The locks and the files of the process IDs, as 0.10.0
				// leaves them. Nothing stops or signals this service.
				pid := strconv.Itoa(os.Getpid()) + "\n"
				f.lockAs("state/serve.lock")
				f.write("state/serve.pid", pid)
				if exports {
					f.lockAs("state/telemetry/daemon.lock")
					f.write("state/telemetry/daemon.pid", pid)
				}
				for _, args := range starts {
					if !exports && !on {
						// Control: nothing exports, before or after. In the
						// foreground the service that runs is the refusal.
						if args[0] == "serve" && len(args) == len(foreground) {
							f.fails(nil, args, "already running")
						} else {
							f.ok(nil, args...)
						}
						continue
					}
					f.fails(nil, args, "a service runs and the round has no stored choice", "serve --stop")
					if f.launches() != 0 || f.exists("state/terminals.json") || f.active() != "" {
						t.Fatalf("%v: %d launches, or a registration, or a choice", args, f.launches())
					}
				}
				if string(f.read("state/serve.pid")) != pid || f.log() != "" || len(col.Requests()) != 0 {
					t.Fatalf("a process was made: %q, %d requests", f.log(), len(col.Requests()))
				}
			})
		}
	}
}

// TestLaunchSafetyOneCollector: the start, the stored choice and the service
// name one collector, the one of the last line.
func TestLaunchSafetyOneCollector(t *testing.T) {
	f := newFactory(t)
	named, earlier := telemetrytest.NewCollector(t), telemetrytest.NewCollector(t)
	f.yes(named.URL, "metadata")
	f.appendEnv(endpointLine(earlier.URL), endpointLine(named.URL))
	f.ok(nil, "agents", "up")
	f.servicePID()
	if !waitFor(func() bool { return len(named.Requests()) > 0 }) {
		t.Fatalf("no request\n%s", f.log())
	}
	f.confirmed(named.URL, "metadata")
	f.stop()
	f.noService()
	if n := len(earlier.Requests()); n != 0 {
		t.Fatalf("%d requests to the collector of the earlier line", n)
	}
}
