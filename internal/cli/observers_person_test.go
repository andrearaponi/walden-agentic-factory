package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

var program struct {
	sync.Mutex
	path string
}

// builtProgram compiles the factory once for the package, under the isolated
// home that TestMain removes. What the tests start is this program, never the
// test runner.
func builtProgram(t *testing.T) string {
	t.Helper()
	program.Lock()
	defer program.Unlock()
	if program.path != "" {
		return program.path
	}
	home := os.Getenv("HOME")
	if !strings.HasPrefix(filepath.Base(filepath.Dir(home)), "factory-guard-") {
		t.Fatalf("HOME is not the isolated one: %s", home)
	}
	built := buildFactoryBinary(t, filepath.Join(home, "observers-factory"))
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a, errA := os.Stat(built)
	b, errB := os.Stat(self)
	if errA != nil || errB != nil || os.SameFile(a, b) || a.Mode()&0o100 == 0 {
		t.Fatalf("not the built program: %s %v %v", built, errA, errB)
	}
	program.path = built
	return built
}

// selectingNames lead hc to a Core or mark a shell as a terminal of one.
var selectingNames = []string{
	"HC_SOCKET", "HC_SESSION", "HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME",
	"XDG_CACHE_HOME", "XDG_RUNTIME_DIR", "HC_TERMINAL_ID", "HC_TERMINAL_SOCKET", herdr.LaunchEnv,
}

// shell is an environment whose selection of a Core is only what is given.
func shell(selection ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if key, _, _ := strings.Cut(kv, "="); !slices.Contains(selectingNames, key) {
			env = append(env, kv)
		}
	}
	return append(env, selection...)
}

func ownXDG() []string {
	var env []string
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR"} {
		env = append(env, name+"="+os.Getenv(name))
	}
	return env
}

// plainShell selects the round's Core by its socket and has no XDG name.
func (r *observerRound) plainShell() []string {
	return shell("HC_SOCKET="+filepath.Join(r.runtime.State, "endpoint"), "HOME="+os.Getenv("HOME"))
}

// factory runs the built program against the round, in a bounded time.
func (r *observerRound) factory(env []string, argv ...string) (int, string, string) {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // clock-bound
	defer cancel()
	cmd := exec.CommandContext(ctx, builtProgram(r.t), append(argv, "--factory", r.dir)...)
	cmd.Dir, cmd.Env = r.dir, env
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ctx.Err() != nil || cmd.ProcessState == nil {
		r.t.Fatalf("%v: %v %s", argv, err, errOut.String())
	}
	return cmd.ProcessState.ExitCode(), out.String(), errOut.String()
}

// prepared is one command of a file, as a line for a shell and as words.
type prepared struct {
	line  string
	words []string
}

// commands asks for the file of a worker and reads the commands in it.
func (r *observerRound) commands(env []string, argv ...string) []prepared {
	t := r.t
	t.Helper()
	code, out, errOut := r.factory(env, append([]string{"agents", "commands"}, argv...)...)
	if code != 0 || strings.Count(out, "\n") != 1 || !strings.HasPrefix(out, "state/commands/") {
		t.Fatalf("agents commands %v: %d %q %q", argv, code, out, errOut)
	}
	data, err := os.ReadFile(filepath.Join(r.dir, strings.TrimSpace(out)))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	var found []prepared
	for i, line := range lines {
		if line != "The same words for a program that uses no shell:" {
			continue
		}
		p := prepared{line: lines[i-1]}
		if err := json.Unmarshal([]byte(lines[i+1]), &p.words); err != nil {
			t.Fatal(err)
		}
		found = append(found, p)
	}
	return found
}

// person runs a command of a file from a shell that selects the other Core in
// every way, and checks that it reached the round's Core alone.
func (r *observerRound) person(p prepared, throughShell bool, args ...string) {
	t := r.t
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // clock-bound
	defer cancel()
	cmd := exec.CommandContext(ctx, p.words[0], p.words[1:]...)
	if throughShell {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", p.line)
	}
	cmd.Env = r.core.Elsewhere()
	from := len(r.core.Log(t))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %v %s", args, err, out)
	}
	log := r.core.Log(t)[from:]
	if len(log) != 1 || log[0].Core != "round" || !slices.Equal(log[0].Args, args) || len(log[0].Markers) != 0 {
		t.Fatalf("want %v on the round's Core, got %+v", args, log)
	}
}

// retire removes the launch of the implementer from the register, as a removal
// does, and leaves its address in the past launches.
func (r *observerRound) retire() {
	t := r.t
	t.Helper()
	folder, err := roundpkg.Open(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := folder.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	reg, err := lock.Load("one")
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Retire("wf-impl", 100); err != nil {
		t.Fatal(err)
	}
	if err := lock.Save(reg); err != nil {
		t.Fatal(err)
	}
}

func (r *observerRound) launch(name string) roundpkg.Launch {
	t := r.t
	t.Helper()
	folder, err := roundpkg.Open(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := folder.Terminals()
	if err != nil || reg == nil {
		t.Fatal("no register", err)
	}
	return reg.Members[name]
}

// The other Core has a terminal at the worker's address too.
func newTwoCores(t *testing.T) *observerRound {
	r := newObserverRound(t)
	r.core.Other.Seed(t, r.team.Records["wf-impl"])
	r.core.Other.SetCoreID(t, "two")
	return r
}

func keptRecord(t *herdr.Terminal)     { t.Keep = true }
func replacedRecord(t *herdr.Terminal) { t.PID++ }

// Every command of the factory for a person, in the places where it is
// prepared: 8 commands in 4 places, each run through a shell and as words.
const personRuns = 64

func TestObserversPersonCommands(t *testing.T) {
	r := newTwoCores(t)
	orch := r.launch("wf-orch")
	places := []struct {
		name     string
		env      []string
		identity bool // the caller is read before the list
	}{
		{"neither HC_SOCKET nor HC_SESSION", shell(ownXDG()...), false},
		{"HC_SOCKET, with HOME and no XDG name", r.plainShell(), false},
		{"HC_SESSION", shell(append(ownXDG(), "HC_SESSION=round-session")...), false},
		{"a terminal of the round's Core", shell(append(r.runtime.Caller(orch), "HOME="+os.Getenv("HOME"))...), true},
	}

	// A preparation only looks: the handshake and one list, after the read of
	// the caller where the caller is a terminal.
	looks := func(from int, identity bool) {
		t.Helper()
		var methods []string
		for _, c := range r.core.Log(t)[from:] {
			if c.Core != "round" || !slices.Equal(c.Args, []string{"connect"}) {
				t.Fatalf("a preparation ran %+v", c)
			}
			switch {
			case c.Method == "hello":
			case c.Method == "terminal.get" && identity && c.Address == orch.Address:
				methods = append(methods, c.Method)
			case c.Method == "terminal.list":
				methods = append(methods, c.Method)
			default:
				t.Fatalf("a preparation sent %+v", c)
			}
		}
		want := []string{"terminal.list"}
		if identity {
			want = []string{"terminal.get", "terminal.list"}
		}
		// A retired launch needs no list of the team.
		if !slices.Equal(methods, want) && !slices.Equal(methods, want[:len(want)-1]) {
			t.Fatalf("a preparation sent %v", methods)
		}
	}

	runs := 0
	// each prepares one file in every place and runs its commands both ways.
	each := func(argv []string, seed func(), want [][]string, after func(step int)) {
		t.Helper()
		for _, place := range places {
			seed()
			from := len(r.core.Log(t))
			file := r.commands(place.env, argv...)
			looks(from, place.identity)
			if len(file) != len(want) {
				t.Fatalf("%s, %v: %d commands, want %v", place.name, argv, len(file), want)
			}
			for _, throughShell := range []bool{true, false} {
				seed()
				for i, p := range file {
					r.person(p, throughShell, want[i]...)
					after(i)
					runs++
				}
			}
		}
	}
	record := func() map[string]any { return r.runtime.Terminal(t, "t2") }
	as := func(edit func(*herdr.Terminal)) func() {
		return func() { r.change("wf-impl", edit) }
	}
	verified := as(func(*herdr.Terminal) {})
	end := [][]string{{"attach", "--observe", "t2"}, {"kill", "t2"}, {"rm", "t2"}}
	ended := func(step int) {
		t.Helper()
		switch got := record(); {
		case step == 0 && (got == nil || got["state"] != "live"),
			step == 1 && (got == nil || got["state"] != "finished"),
			step == 2 && got != nil:
			t.Fatalf("after step %d: %v", step, got)
		}
	}

	// The observer only watches the verified address.
	each([]string{"wf-impl"}, verified, [][]string{{"attach", "--observe", "t2"}}, func(int) {
		t.Helper()
		if got := record(); got == nil || got["state"] != "live" || got["keep"] != false {
			t.Fatalf("watching changed %v", got)
		}
	})
	each([]string{"wf-impl"}, as(keptRecord), [][]string{{"keep", "t2", "--off"}}, func(int) {
		t.Helper()
		if got := record(); got == nil || got["keep"] != false || got["state"] != "live" {
			t.Fatalf("not released: %v", got)
		}
	})
	each([]string{"wf-impl"}, as(replacedRecord), end, ended)

	// Without an answer of the round's Core there is no file.
	noFile := func(argv ...string) {
		t.Helper()
		for _, broken := range []struct {
			name         string
			break_, mend func()
		}{
			{"the Core is stopped", func() {
				if err := os.Rename(r.runtime.State, r.runtime.State+".stopped"); err != nil {
					t.Fatal(err)
				}
			}, func() {
				if err := os.Rename(r.runtime.State+".stopped", r.runtime.State); err != nil {
					t.Fatal(err)
				}
			}},
			{"another Core answers", func() { r.runtime.SetCoreID(t, "two") }, func() { r.runtime.SetCoreID(t, "one") }},
		} {
			folder := filepath.Join(r.dir, "state", "commands")
			if err := os.RemoveAll(folder); err != nil {
				t.Fatal(err)
			}
			verified()
			broken.break_()
			code, out, errOut := r.factory(r.plainShell(), append([]string{"agents", "commands"}, argv...)...)
			broken.mend()
			entries, err := os.ReadDir(folder)
			if code != 1 || out != "" || len(entries) != 0 || err != nil && !os.IsNotExist(err) {
				t.Fatalf("%s, %v: %d %q %q %v", broken.name, argv, code, out, errOut, entries)
			}
		}
		verified()
	}
	noFile("wf-impl")

	r.retire()
	each([]string{"wf-impl", "--old", "t2"}, verified, end, ended)
	noFile("wf-impl", "--old", "t2")

	if runs != personRuns {
		t.Fatalf("%d runs, want %d", runs, personRuns)
	}
	if got := r.core.Other.Terminal(t, "t2"); got == nil || got["state"] != "live" || got["keep"] != false {
		t.Fatalf("the other Core's terminal changed: %v", got)
	}

	// The control: a removal does send a stop and a removal, and the log
	// holds them.
	control := newTwoCores(t)
	from := len(control.core.Log(t))
	if code, out, errOut := control.factory(control.plainShell(), "agents", "remove", "wf-impl", "--force"); code != 0 {
		t.Fatalf("remove: %d %q %q", code, out, errOut)
	}
	sent := control.requests(from)
	if !slices.Contains(sent, "terminal.kill") || !slices.Contains(sent, "terminal.rm") {
		t.Fatalf("the control saw %v", sent)
	}
}

func TestObserversPersonSteps(t *testing.T) {
	// listed checks that `agents list` gives the implementer one of the states.
	listed := func(r *observerRound, states ...string) {
		r.t.Helper()
		code, out, errOut := r.factory(r.plainShell(), "agents", "list")
		for _, line := range strings.Split(out, "\n") {
			fields := strings.Fields(line)
			if len(fields) > 4 && fields[0] == "wf-impl" && slices.ContainsFunc(states, func(s string) bool {
				return strings.HasSuffix(strings.Join(fields, " "), " "+s)
			}) {
				return
			}
		}
		r.t.Fatalf("wf-impl is not %q: %d\n%s%s", states, code, out, errOut)
	}
	run := func(r *observerRound, file []prepared, args ...[]string) {
		r.t.Helper()
		if len(file) != len(args) {
			r.t.Fatalf("%d commands, want %v", len(file), args)
		}
		for i, p := range file {
			r.person(p, true, args[i]...)
		}
	}
	end := [][]string{{"attach", "--observe", "t2"}, {"kill", "t2"}, {"rm", "t2"}}
	added := func(r *observerRound) {
		r.t.Helper()
		old := r.launch("wf-impl")
		if code, out, errOut := r.factory(r.plainShell(), "agents", "add", "wf-impl"); code != 0 {
			r.t.Fatalf("add: %d %q %q", code, out, errOut)
		}
		now := r.launch("wf-impl")
		if now.ID == "" || now.ID == old.ID || now.Address == "t2" || now.Phase != roundpkg.Ready {
			r.t.Fatalf("no new launch: %+v after %+v", now, old)
		}
		listed(r, "idle", "done")
		// No command of the round leaves a watcher behind.
		if _, err := os.Stat(filepath.Join(r.dir, "state", "serve.lock")); err == nil {
			r.t.Fatal("a watcher was started")
		}
	}

	t.Run("release a kept worker", func(t *testing.T) {
		r := newTwoCores(t)
		r.change("wf-impl", keptRecord)
		listed(r, "kept")
		run(r, r.commands(r.plainShell(), "wf-impl"), []string{"keep", "t2", "--off"})
		listed(r, "idle")
		from := len(r.core.Log(t))
		if code, out, errOut := r.factory(r.plainShell(), "agents", "send", "wf-impl", "--text", "go on"); code != 0 {
			t.Fatalf("send: %d %q %q", code, out, errOut)
		}
		if !slices.Contains(r.requests(from), "terminal.send") {
			t.Fatal("the released worker got no prompt")
		}
	})
	for _, c := range []struct {
		name, state string
		edit        func(*herdr.Terminal)
	}{
		{"end and replace a replaced worker", "replaced", replacedRecord},
		{"end and replace a lost worker", "lost", func(t *herdr.Terminal) { t.Reason = "core_restart" }},
		{"end and replace an unverified worker", "unverified", func(t *herdr.Terminal) { t.Reason = "spawn_pending" }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newTwoCores(t)
			r.change("wf-impl", c.edit)
			listed(r, c.state)
			run(r, r.commands(r.plainShell(), "wf-impl"), end...)
			added(r)
		})
	}
	t.Run("end an old terminal that came back", func(t *testing.T) {
		r := newTwoCores(t)
		// Core can bring back a kept terminal whose program ended.
		r.change("wf-impl", func(t *herdr.Terminal) { t.Keep, t.State = true, "finished" })
		code, out, errOut := r.factory(r.plainShell(), "agents", "remove", "wf-impl")
		if code != 0 || !strings.Contains(out+errOut, "agents commands wf-impl --old t2") {
			t.Fatalf("remove: %d %q %q", code, out, errOut)
		}
		r.change("wf-impl", keptRecord)
		listed(r, "NAME TAKEN by another terminal: t2")
		run(r, r.commands(r.plainShell(), "wf-impl", "--old", "t2"), end...)
		if got := r.runtime.Terminal(t, "t2"); got != nil {
			t.Fatalf("the old terminal is still there: %v", got)
		}
		added(r)
	})
}
