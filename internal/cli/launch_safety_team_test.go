package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// The collector stands in records only: nothing here runs a service or an
// export.
const teamCollector = "http://collector.invalid:4318"

var (
	teamOff      = roundpkg.Choice{}
	teamMetadata = roundpkg.Choice{On: true, Collector: teamCollector, Capture: "metadata"}
	teamFull     = roundpkg.Choice{On: true, Collector: teamCollector, Capture: "full"}
)

// teamRound is a round with two rows and a yes to full in its plan, and the
// assistant's shell on a fake Core. factory.env says what a start chooses.
type teamRound struct {
	t    *testing.T
	dir  string
	core *herdrtest.Core
	hook func(roundpkg.StartPoint)
}

func newTeamRound(t *testing.T, choice roundpkg.Choice, records ...herdr.Terminal) *teamRound {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &teamRound{t: t, dir: dir}
	row := "\timplementer\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n"
	r.write("team.tsv", "timplementer"+row+"timplementer2"+row)
	r.write("roles/implementer.md", "wait for work")
	r.write("bin/pi", "#!/bin/sh\nexit 97\n")
	r.write("PLAN.md", "# Plan\n\n## Goal\n\n- **Telemetry:** on, "+teamCollector+", full\n")
	r.chooses(choice)

	for _, name := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_SDK_DISABLED", "FACTORY_OTEL_CAPTURE", "FACTORY_LAUNCH_ID"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", filepath.Join(dir, "bin"))
	t.Setenv("HC_SESSION", "launch-safety")
	t.Setenv("HC_SOCKET", filepath.Join(dir, "private.sock"))
	t.Setenv("HC_TERMINAL_SOCKET", filepath.Join(dir, "private.sock"))
	t.Setenv("HC_TERMINAL_ID", "t9")
	shell := herdr.Terminal{Address: "t9", Name: "shell", PID: 80, State: "live", Program: "/bin/sh"}
	r.core = herdrtest.NewCore("one", append([]herdr.Terminal{shell}, records...)...)
	return r
}

func (r *teamRound) path(name string) string { return filepath.Join(r.dir, filepath.FromSlash(name)) }

func (r *teamRound) write(name, content string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(r.path(name)), 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(r.path(name), []byte(content), 0o700); err != nil {
		r.t.Fatal(err)
	}
}

// read returns the content of a file, or a word for one that is not there.
func (r *teamRound) read(name string) string {
	content, err := os.ReadFile(r.path(name))
	if os.IsNotExist(err) {
		return "(none)"
	}
	if err != nil {
		r.t.Fatal(err)
	}
	return string(content)
}

// chooses writes the lines of factory.env for a choice.
func (r *teamRound) chooses(choice roundpkg.Choice) {
	lines := "ROUND=launch-safety\n"
	if choice.On {
		lines += "OTEL_EXPORTER_OTLP_ENDPOINT=\"" + choice.Collector + "\"\n"
		if choice.Capture == "full" {
			lines += "FACTORY_OTEL_CAPTURE=\"full\"\n"
		}
	}
	r.write("factory.env", lines)
}

const (
	storedFile    = "state/telemetry-choice/active.json"
	registersFile = "state/terminals.json"
)

func (r *teamRound) store(confirmed roundpkg.Choice) {
	r.t.Helper()
	content, err := roundpkg.StoredParts{Confirmed: &confirmed}.Encode()
	if err != nil {
		r.t.Fatal(err)
	}
	r.write(storedFile, string(content))
}

func (r *teamRound) parts() roundpkg.StoredParts {
	r.t.Helper()
	active := roundpkg.ReadActiveChoice(r.dir)
	if active.State == roundpkg.ChoiceUnreadable {
		r.t.Fatal(active.Cause)
	}
	return active.Parts
}

// confirmed holds that the stored choice is this one and nothing stands beside
// it.
func (r *teamRound) confirmed(want roundpkg.Choice) {
	r.t.Helper()
	parts := r.parts()
	if parts.Confirmed == nil || !parts.Confirmed.Same(want) || parts.Tentative != nil || parts.Limit != nil {
		r.t.Fatalf("the stored choice is %s, want %s confirmed", r.read(storedFile), want.Text())
	}
}

func (r *teamRound) run(args ...string) (int, string) {
	r.t.Helper()
	var out, errOut bytes.Buffer
	code := Main(Env{Args: append(args, "--factory", r.dir), Stdout: &out, Stderr: &errOut, Herdr: r.core, StartHook: r.hook})
	return code, errOut.String()
}

func (r *teamRound) launches() int {
	count := 0
	for _, call := range r.core.Calls() {
		if call.Method == "terminal.run" {
			count++
		}
	}
	return count
}

func (r *teamRound) succeeds(args ...string) string {
	r.t.Helper()
	code, errOut := r.run(args...)
	if code != 0 {
		r.t.Fatalf("%v: exit %d\n%s", args, code, errOut)
	}
	return errOut
}

// refused runs a command that must end with exit 1, say each part and launch
// nothing, and leave the stored choice and the registrations as they were.
func (r *teamRound) refused(args []string, parts ...string) {
	r.t.Helper()
	launches, stored, registers := r.launches(), r.read(storedFile), r.read(registersFile)
	code, errOut := r.run(args...)
	if code != 1 {
		r.t.Fatalf("%v: exit %d\n%s", args, code, errOut)
	}
	for _, part := range parts {
		if !strings.Contains(errOut, part) {
			r.t.Fatalf("%v: %q does not say %q", args, errOut, part)
		}
	}
	if n := r.launches(); n != launches {
		r.t.Fatalf("%v: %d launches, want %d", args, n, launches)
	}
	if now := r.read(storedFile); now != stored {
		r.t.Fatalf("%v: the stored choice was %q and is %q", args, stored, now)
	}
	if now := r.read(registersFile); now != registers {
		r.t.Fatalf("%v: the registrations were %q and are %q", args, registers, now)
	}
}

// noStartFiles holds that no start has left its own file.
func (r *teamRound) noStartFiles() {
	r.t.Helper()
	left, err := filepath.Glob(r.path("state/" + roundpkg.StartFilePrefix + "*"))
	if err != nil {
		r.t.Fatal(err)
	}
	if len(left) != 0 {
		r.t.Fatalf("files of starts are left: %v", left)
	}
}

var (
	addFirst  = []string{"agents", "add", "timplementer"}
	addSecond = []string{"agents", "add", "timplementer2"}
)

// TestLaunchSafetyR1AC3Orders: a close between the gate of an add and its
// admission makes it refuse and launch nothing, and a close while its launch is
// held lets it finish with that launch, without its choice.
func TestLaunchSafetyR1AC3Orders(t *testing.T) {
	closeRound := func(r *teamRound) {
		if err := closing.MarkClosed(r.path("state"), "closed: 2026-12-09 12:34\n", nil); err != nil {
			t.Error(err)
		}
	}
	for _, closes := range []bool{true, false} {
		name := "a close between the gate and the admission"
		if !closes {
			name += ", control"
		}
		t.Run(name, func(t *testing.T) {
			r := newTeamRound(t, teamFull)
			reached := false
			r.hook = func(p roundpkg.StartPoint) {
				if p == roundpkg.PointClosedLooked {
					reached = true
					if closes {
						closeRound(r)
					}
				}
			}
			if closes {
				r.refused(addFirst, "the round is closed: state/closed exists")
				if r.read(storedFile) != "(none)" || r.read(registersFile) != "(none)" {
					t.Fatalf("a refused start wrote %q and %q", r.read(storedFile), r.read(registersFile))
				}
			} else {
				r.succeeds(addFirst...)
				if r.launches() != 1 {
					t.Fatalf("%d launches", r.launches())
				}
				r.confirmed(teamFull)
			}
			r.noStartFiles()
			if !reached {
				t.Fatal("the start did not come to the point after its gate")
			}
		})
	}
	for _, closes := range []bool{true, false} {
		name := "a close while the launch is held"
		if !closes {
			name += ", control"
		}
		t.Run(name, func(t *testing.T) {
			r := newTeamRound(t, teamFull)
			held := ""
			r.core.Before = func(_ context.Context, q herdrtest.Request) error {
				if q.Method == "terminal.run" {
					held = r.read(storedFile)
					if closes {
						closeRound(r)
					}
				}
				return nil
			}
			errOut := r.succeeds(addFirst...)
			if r.launches() != 1 || held == "" {
				t.Fatalf("%d launches, held with %q", r.launches(), held)
			}
			r.noStartFiles()
			if !closes {
				r.confirmed(teamFull)
				if strings.Contains(errOut, "has not succeeded") {
					t.Fatal(errOut)
				}
				return
			}
			for _, part := range []string{"this start has not succeeded: a close began while it ran", "the choice of this start is not the active one", "bin/factory serve --detach"} {
				if !strings.Contains(errOut, part) {
					t.Fatalf("%q does not say %q", errOut, part)
				}
			}
			if now := r.read(storedFile); now != held || r.parts().Confirmed != nil {
				t.Fatalf("the add changed the stored choice: %q, held %q", now, held)
			}
		})
	}
}

// ends finishes the terminal of a worker.
func (r *teamRound) ends(name string) {
	r.t.Helper()
	session, err := r.core.Open(context.Background(), herdr.OpenOptions{})
	if err != nil {
		r.t.Fatal(err)
	}
	defer session.Close()
	records, err := session.List(context.Background(), true)
	if err != nil {
		r.t.Fatal(err)
	}
	i := slices.IndexFunc(records, func(t herdr.Terminal) bool { return t.Name == name && t.State == "live" })
	if i < 0 {
		r.t.Fatalf("no live terminal %s", name)
	}
	records[i].State, records[i].Status, records[i].FinishedMS = "finished", "", records[i].CreatedMS+1
	r.core.Set(records[i])
}

// TestLaunchSafetyR1AC5: a worker whose terminal ended is replaced with one
// launch request and no question.
func TestLaunchSafetyR1AC5(t *testing.T) {
	r := newTeamRound(t, teamFull)
	r.succeeds(addFirst...)
	stored := r.read(storedFile)
	r.ends("timplementer")
	if errOut := r.succeeds(addFirst...); errOut != "" {
		t.Fatalf("the replacement said %q", errOut)
	}
	if r.launches() != 2 {
		t.Fatalf("%d launches, want the first and one replacement", r.launches())
	}
	if now := r.read(storedFile); now != stored {
		t.Fatalf("the replacement changed the stored choice: %q, was %q", now, stored)
	}
}

// TestLaunchSafetyR4AC1: a start with another choice is refused beside a live
// worker, and a start that is refused or whose launch is rejected leaves the
// stored choice as it was. The cases beside a service are in the tests of the
// compiled command.
func TestLaunchSafetyR4AC1(t *testing.T) {
	for _, pair := range []struct {
		name          string
		first, second roundpkg.Choice
	}{{"wider", teamMetadata, teamFull}, {"narrower", teamFull, teamMetadata}} {
		t.Run("another choice beside a live worker, "+pair.name, func(t *testing.T) {
			r := newTeamRound(t, pair.first)
			r.succeeds(addFirst...)
			r.chooses(pair.second)
			for _, command := range [][]string{addSecond, {"agents", "up"}} {
				r.refused(command, "the active choice of the round is "+pair.first.Text(), "timplementer")
			}
			// The control: with the active choice the same command starts.
			r.chooses(pair.first)
			r.succeeds(addSecond...)
			r.confirmed(pair.first)
		})
	}

	for _, before := range []struct {
		name   string
		stored *roundpkg.Choice
		start  roundpkg.Choice
	}{{"no choice", nil, teamFull}, {"a narrower one", &teamMetadata, teamFull}, {"a wider one", &teamFull, teamMetadata}} {
		prepared := func(t *testing.T, records ...herdr.Terminal) *teamRound {
			r := newTeamRound(t, before.start, records...)
			if before.stored != nil {
				r.store(*before.stored)
			}
			return r
		}
		t.Run("a name taken, stored "+before.name, func(t *testing.T) {
			r := prepared(t, herdr.Terminal{Address: "t1", Name: "timplementer", PID: 90, State: "live", Program: "/bin/sh"})
			r.refused(addFirst, "timplementer")
		})
		t.Run("a label in use, stored "+before.name, func(t *testing.T) {
			r := prepared(t)
			r.core.Before = func(_ context.Context, q herdrtest.Request) error {
				if q.Method == "events.subscribe" && q.Filter.LaunchID != "" {
					r.core.Set(herdr.Terminal{Address: "t2", Name: "other", PID: 91, State: "live", Program: "/bin/sh",
						Labels: map[string]string{"factory.launch": q.Filter.LaunchID}})
				}
				return nil
			}
			r.refused(addFirst, "launch label already in use")
		})
		t.Run("a launch that Core rejects, stored "+before.name, func(t *testing.T) {
			r := prepared(t)
			held := ""
			r.core.Before = func(_ context.Context, q herdrtest.Request) error {
				if q.Method != "terminal.run" {
					return nil
				}
				held = r.read(storedFile)
				return &herdr.RPCError{Method: q.Method, Kind: "invalid_params"}
			}
			stored := r.read(storedFile)
			if code, errOut := r.run(addFirst...); code != 1 || !strings.Contains(errOut, "could not start timplementer") {
				t.Fatalf("exit %d\n%s", code, errOut)
			}
			// The start had stored its choice, and has taken it out.
			if held == stored {
				t.Fatalf("nothing was stored before the launch: %q", held)
			}
			switch now := r.read(storedFile); {
			case before.stored != nil && now != stored:
				t.Fatalf("the stored choice was %q and is %q", stored, now)
			case before.stored == nil:
				if parts := r.parts(); parts.Confirmed != nil || parts.Tentative != nil || parts.Limit != nil {
					t.Fatalf("a choice is left: %q", now)
				}
			}
			if strings.Contains(r.read(registersFile), "timplementer") {
				t.Fatalf("a rejected launch is registered: %s", r.read(registersFile))
			}
			r.noStartFiles()
		})
	}

	// A lock of the service that cannot be opened matters only to a start that
	// must know whether a service runs.
	for _, c := range []struct {
		name    string
		stored  *roundpkg.Choice
		start   roundpkg.Choice
		refused bool
	}{
		{"the same choice", &teamFull, teamFull, false},
		{"another choice", &teamMetadata, teamFull, true},
		{"none stored, telemetry on", nil, teamFull, true},
		{"none stored, telemetry off", nil, teamOff, false},
	} {
		t.Run("a serve.lock that cannot be opened, "+c.name, func(t *testing.T) {
			r := newTeamRound(t, c.start)
			if c.stored != nil {
				r.store(*c.stored)
			}
			r.write("state/serve.lock", "")
			if err := os.Chmod(r.path("state/serve.lock"), 0); err != nil {
				t.Fatal(err)
			}
			if file, err := os.Open(r.path("state/serve.lock")); err == nil {
				file.Close()
				t.Log("not run: this user opens a file without permission")
				return
			}
			if c.refused {
				r.refused(addFirst, "state/serve.lock cannot be opened")
				return
			}
			r.succeeds(addFirst...)
			r.confirmed(c.start)
		})
	}
}

// TestLaunchSafetyR4AC4: a stored choice that is damaged, that may not be read
// or that cannot be written refuses the start with the name of the file.
func TestLaunchSafetyR4AC4(t *testing.T) {
	// denied takes a permission away until the test ends.
	denied := func(t *testing.T, r *teamRound, name string, mode os.FileMode) {
		info, err := os.Stat(r.path(name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(r.path(name), mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(r.path(name), info.Mode().Perm()) })
	}
	root := os.Geteuid() == 0

	t.Run("a damaged file", func(t *testing.T) {
		r := newTeamRound(t, teamFull)
		r.write(storedFile, "{")
		r.refused(addFirst, storedFile)
	})
	t.Run("a file that may not be read", func(t *testing.T) {
		if root {
			t.Log("not run: this user reads a file without permission")
			return
		}
		r := newTeamRound(t, teamFull)
		r.store(teamFull)
		denied(t, r, storedFile, 0)
		launches := r.launches()
		if code, errOut := r.run(addFirst...); code != 1 || !strings.Contains(errOut, storedFile) || r.launches() != launches {
			t.Fatalf("exit %d, %d launches\n%s", code, r.launches(), errOut)
		}
	})
	t.Run("a write that fails", func(t *testing.T) {
		if root {
			t.Log("not run: this user writes into a folder without permission")
			return
		}
		r := newTeamRound(t, teamFull)
		r.store(teamMetadata)
		denied(t, r, "state/telemetry-choice", 0o500)
		r.refused(addFirst, "cannot be saved", storedFile)
		r.noStartFiles()
	})
	t.Run("a file of the start that cannot be made while another start is held", func(t *testing.T) {
		if root {
			t.Log("not run: this user writes into a folder without permission")
			return
		}
		r := newTeamRound(t, teamFull)
		r.store(teamFull)
		folder, err := roundpkg.Open(r.dir)
		if err != nil {
			t.Fatal(err)
		}
		other := &roundpkg.LastStep{Folder: folder, Choice: teamFull}
		if err := other.Take(context.Background()); err != nil {
			t.Fatal(err)
		}
		defer other.Close()
		denied(t, r, "state", 0o500)
		r.refused(addFirst, "cannot be saved", "state")
	})
}

// The registration that 0.10.0 writes for one added worker, with @DIR@ for the
// folder of the round and @PI@ for the program. Recorded with 0.10.0 built from
// the tag v0.10.0, in a round with telemetry off and a fake Core, by
//
//	factory init --skill <tag> --name r410 --prefix t <round>
//	factory agents add timplementer --factory <round>
const registered010 = `{"version":1,"round_id":"c216e999a583c3f781cd58a45a422624","root":"@DIR@","core_id":"2633cdd3873644979d52c4250173a7ea","members":{"timplementer":{"launch":"d63451145d93821f766bd4143d4ff255","role":"implementer","kind":"pi","program":"@PI@","phase":"ready","address":"t1","pid":10001,"created_ms":1798078382638,"verified_ms":1798078382658}},"past":[]}
`

// TestLaunchSafetyR4AC5: a round begun with an earlier version has a live worker
// and no stored choice. The start goes on with its own choice, stores it and
// warns once.
func TestLaunchSafetyR4AC5(t *testing.T) {
	r := newTeamRound(t, teamFull)
	r.write(registersFile, strings.NewReplacer("@DIR@", r.dir, "@PI@", r.path("bin/pi")).Replace(registered010))
	shell := herdr.Terminal{Address: "t9", Name: "shell", PID: 80, State: "live", Program: "/bin/sh"}
	r.core = herdrtest.NewCore("2633cdd3873644979d52c4250173a7ea", shell, herdr.Terminal{
		Address: "t1", Name: "timplementer", CWD: r.dir, Program: r.path("bin/pi"), PID: 10001, CreatedMS: 1798078382638, State: "live", Status: "idle",
		Labels: map[string]string{"factory.round": "c216e999a583c3f781cd58a45a422624", "factory.launch": "d63451145d93821f766bd4143d4ff255"},
	})

	errOut := r.succeeds(addSecond...)
	const warning = "agents: warning: workers of this round are live and no telemetry choice is stored"
	if strings.Count(errOut, warning) != 1 {
		t.Fatalf("%q does not warn once", errOut)
	}
	if r.launches() != 1 {
		t.Fatalf("%d launches", r.launches())
	}
	r.confirmed(teamFull)
}
