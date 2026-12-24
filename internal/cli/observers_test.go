package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// observerRound is a registered team over the stand-in for hc, which logs every
// request: an orchestrator in t1, an implementer in t2 and a reviewer in t3.
type observerRound struct {
	t       *testing.T
	dir     string
	team    *herdrtest.Team
	runtime *herdrtest.Runtime
	core    *herdrtest.StandIn
}

func newObserverRound(t *testing.T) *observerRound {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := herdrtest.InstallStandIn(t, root)
	t.Setenv("PATH", s.Bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HC_SOCKET", filepath.Join(s.Round.State, "endpoint"))
	t.Setenv("HC_SESSION", "round-session")
	for _, name := range []string{"HC_TERMINAL_ID", "HC_TERMINAL_SOCKET", herdr.LaunchEnv} {
		t.Setenv(name, "")
	}
	dir := filepath.Join(root, "factory round")
	if err := os.MkdirAll(filepath.Join(dir, "roles"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "board"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"orchestrator", "implementer", "reviewer"} {
		if err := os.WriteFile(filepath.Join(dir, "roles", role+".md"), []byte("# "+role+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	rows := "wf-orch\torchestrator\tpi\tnone\nwf-impl\timplementer\tpi\tnone\nwf-rev\treviewer\tpi\tnone\n"
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(rows), 0600); err != nil {
		t.Fatal(err)
	}
	team := herdrtest.RegisterTeam(t, dir, nil)
	s.Round.SeedTeam(t, team, "idle")
	return &observerRound{t, dir, team, s.Round, s}
}

// change edits the record of one worker in the Core of the round, whose other
// records are the registered ones.
func (r *observerRound) change(name string, edit func(*herdr.Terminal)) {
	var records []herdr.Terminal
	for other, record := range r.team.Records {
		record.Labels = maps.Clone(record.Labels)
		if other == name {
			edit(&record)
		}
		records = append(records, record)
	}
	r.runtime.Seed(r.t, records...)
}

// run is one command of the factory against the round, as the caller that the
// environment names.
func (r *observerRound) run(argv ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Main(Env{Args: argv, Stdout: &out, Stderr: &errOut, Exe: filepath.Join(r.dir, "bin", "factory"), Now: time.Now})
	return code, out.String(), errOut.String()
}

// requests are the methods that Core received since from, all of them.
func (r *observerRound) requests(from int) []string {
	var methods []string
	for _, c := range r.core.Log(r.t)[from:] {
		if c.Method != "hello" {
			methods = append(methods, c.Method)
		}
	}
	return methods
}

// disk is every file of the factory with its content.
func (r *observerRound) disk() string {
	var out strings.Builder
	err := filepath.WalkDir(r.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		fmt.Fprintf(&out, "%s\n%s\n", path, data)
		return err
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return out.String()
}

// refuses runs a command that has to be refused with every one of the words,
// with no change to the round and only looks sent to Core.
func (r *observerRound) refuses(want, never []string, argv ...string) {
	t := r.t
	t.Helper()
	before, from := r.disk(), len(r.core.Log(t))
	code, out, errOut := r.run(argv...)
	if code != 1 {
		t.Fatalf("%v: code %d, %q, %q", argv, code, out, errOut)
	}
	for _, text := range want {
		if !strings.Contains(errOut, text) {
			t.Fatalf("%v lacks %q:\n%s", argv, text, errOut)
		}
	}
	for _, text := range never {
		if strings.Contains(errOut+out, text) {
			t.Fatalf("%v says %q:\n%s%s", argv, text, out, errOut)
		}
	}
	for _, method := range r.requests(from) {
		if method != "terminal.get" && method != "terminal.list" && method != "events.subscribe" {
			t.Fatalf("%v sent %s", argv, method)
		}
	}
	if r.disk() != before {
		t.Fatalf("%v changed the round", argv)
	}
}

// states of wf-impl in t2, with what has to be read about each, written by hand.
func implStates() []struct {
	name        string
	change      func(*herdr.Terminal)
	want, never []string
	own         []string
} {
	type state = struct {
		name        string
		change      func(*herdr.Terminal)
		want, never []string
		own         []string
	}
	const (
		leave = "Leave the work as it is until the terminal is verified again or a person decides."
		stop  = "Stop and change nothing until a person decides."
	)
	quiet := []string{"keep is set", "release", "taken"}
	replaced := []string{"the program in the terminal t2 of wf-impl is not the one that was registered"}
	unverified := []string{"the terminal t2 of wf-impl could not be verified"}
	states := []state{{
		"kept", func(r *herdr.Terminal) { r.Keep = true },
		[]string{"keep is set on the terminal t2 of wf-impl", "A person releases it: `bin/factory agents commands wf-impl`", "`herdr-app do terminal.park --terminal <address in that window>`", "An agent does not release a worker."},
		nil, []string{"keep is set on the terminal t2 of wf-impl", "`bin/factory agents commands wf-impl`", "An agent does not release a worker."},
	}}
	add := func(name string, change func(*herdr.Terminal), want, never, own []string) {
		for _, keep := range []bool{false, true} {
			label := name
			if keep {
				label += ", keep on"
			}
			states = append(states, state{label, func(r *herdr.Terminal) { change(r); r.Keep = keep }, want, never, own})
		}
	}
	add("replaced by a shell", func(r *herdr.Terminal) { r.PID, r.Program, r.CreatedMS = 999, "/bin/sh", 500 },
		append(replaced, "hc attach --observe", "Then the assistant runs `bin/factory agents add wf-impl`."), quiet, append(replaced, stop))
	add("replaced by a resumed agent", func(r *herdr.Terminal) { r.PID = 999 },
		append(replaced, "hc attach --observe", "hc kill", "hc rm"), quiet, append(replaced, stop))
	lost := []string{"the program of wf-impl in its terminal t2 was lost"}
	add("lost", func(r *herdr.Terminal) { r.Reason = "signaled" },
		append(lost, "Look at `bin/factory agents list` again"), quiet, append(lost, leave))
	advice := append(unverified, "Look at `bin/factory agents list` again", "No replacement is safe before that look.")
	add("no PID", func(r *herdr.Terminal) { r.PID = 0 }, advice, quiet, append(unverified, leave))
	add("changed labels", func(r *herdr.Terminal) { delete(r.Labels, herdr.LaunchLabel) }, advice, quiet, append(unverified, leave))
	add("spawn pending", func(r *herdr.Terminal) { r.Reason = "spawn_pending" }, advice, quiet, append(unverified, leave))
	add("finished with changed labels", func(r *herdr.Terminal) {
		r.State, r.FinishedMS = "finished", 500
		delete(r.Labels, herdr.LaunchLabel)
	}, advice, quiet, append(unverified, leave))
	return states
}

func TestObserversAgentRefusals(t *testing.T) {
	r := newObserverRound(t)
	cases := 0
	for _, s := range implStates() {
		cases++
		t.Run(s.name, func(t *testing.T) {
			r.t = t
			r.change("wf-impl", s.change)
			for _, argv := range [][]string{
				{"agents", "read", "wf-impl"},
				{"agents", "send", "wf-impl", "--text", "hello"},
				{"agents", "remove", "wf-impl"},
				{"agents", "remove", "wf-impl", "--force"},
				{"agents", "add", "wf-impl"},
				{"agents", "up"},
			} {
				r.refuses(s.want, s.never, argv...)
			}
		})
	}
	if cases != 15 {
		t.Fatalf("%d states, want 15", cases)
	}
}

func TestObserversOwnCommandRefusals(t *testing.T) {
	r := newObserverRound(t)
	for _, s := range implStates() {
		if strings.HasPrefix(s.name, "finished") {
			continue // no program runs a command there
		}
		t.Run(s.name, func(t *testing.T) {
			r.t = t
			r.change("wf-impl", s.change)
			// A resumed program may or may not have the variable of its launch.
			for _, launch := range []bool{true, false} {
				r.team.As(t, "wf-impl")
				if !launch {
					t.Setenv(herdr.LaunchEnv, "")
				}
				for _, argv := range [][]string{
					{"inbox"},
					{"signal", "a fact", "--source", "the test"},
					{"wait", "--limit", "1"},
				} {
					r.refuses(append([]string{"cannot verify Core caller identity"}, s.own...), s.never, argv...)
				}
			}
		})
	}
	// The control: the registered program runs its own command.
	r.t = t
	r.change("wf-impl", func(*herdr.Terminal) {})
	r.team.As(t, "wf-impl")
	if code, _, errOut := r.run("signal", "a fact", "--source", "the test"); code != 0 {
		t.Fatalf("own command: %d %s", code, errOut)
	}
}

func TestObserversCommandAccess(t *testing.T) {
	r := newObserverRound(t)
	const path = "state/commands/wf-impl-t2-watch.txt\n"
	for _, caller := range []string{"", "wf-orch"} {
		r.team.As(t, caller)
		if err := os.RemoveAll(filepath.Join(r.dir, "state", "commands")); err != nil {
			t.Fatal(err)
		}
		code, out, errOut := r.run("agents", "commands", "wf-impl")
		if code != 0 || out != path {
			t.Fatalf("%q: code %d, %q, %s", caller, code, out, errOut)
		}
		if _, err := os.Stat(filepath.Join(r.dir, strings.TrimSpace(out))); err != nil {
			t.Fatalf("%q: %v", caller, err)
		}
	}
	if err := os.RemoveAll(filepath.Join(r.dir, "state", "commands")); err != nil {
		t.Fatal(err)
	}
	for _, caller := range []string{"wf-impl", "wf-rev"} {
		r.team.As(t, caller)
		code, out, errOut := r.run("agents", "commands", "wf-impl")
		if code == 0 || out != "" || !strings.Contains(errOut, "agents commands") {
			t.Fatalf("%s: code %d, %q, %q", caller, code, out, errOut)
		}
		if _, err := os.Stat(filepath.Join(r.dir, "state", "commands")); !os.IsNotExist(err) {
			t.Fatalf("%s wrote a file: %v", caller, err)
		}
	}
	r.team.As(t, "")
	if code, _, _ := r.run("agents", "commands", "wf-impl", "--old", ""); code == 0 {
		t.Fatal("an empty address")
	}
	help := runHelpArgs(t, "agents", "commands", "--help")
	for _, want := range []string{"factory agents commands <name> [--old <address>]", "private file", "that a person runs"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help lacks %q: %s", want, help)
		}
	}
	for _, role := range []string{"assistant", "orchestrator", "spec", "implementer", "reviewer", "tester"} {
		listed := strings.Contains(runHelpArgs(t, "help", role), "agents commands")
		if admitted := role == "assistant" || role == "orchestrator"; listed != admitted {
			t.Fatalf("%s: listed %v", role, listed)
		}
	}
	for _, argv := range [][]string{{"agents", "commands", "--help"}, {"agents", "--help"}, {"help", "assistant"}, {"help", "orchestrator"}} {
		if out := runHelpArgs(t, argv...); strings.Contains(out, "pane") {
			t.Fatalf("%v: %s", argv, out)
		}
	}
}
