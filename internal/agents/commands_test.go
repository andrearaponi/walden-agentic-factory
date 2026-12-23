package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// commandRound is a round with a worker in t1 and another in t2, whose team
// never changes by itself. A test edits the record of t1.
type commandRound struct {
	t           *testing.T
	dir         string
	team        *herdrtest.Team
	runtime     *herdrtest.Runtime // nil for a Core in memory
	out, errOut bytes.Buffer
	o           Options
}

func newCommandRound(t *testing.T, process bool) *commandRound {
	t.Helper()
	c := &commandRound{t: t}
	if process {
		c.runtime = herdrtest.Install(t)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.dir = dir
	rows := "wf-spec\tspec\tpi\tnone\nwf-rev\treviewer\tpi\tnone\n"
	mustWriteFile(t, filepath.Join(dir, "team.tsv"), rows)
	mustWriteFile(t, filepath.Join(dir, "factory.env"), "AGENT_PREFIX=wf-\n")
	c.team = herdrtest.RegisterTeam(t, dir, nil)
	c.o = Options{Factory: dir, Stdout: &c.out, Stderr: &c.errOut}
	if process {
		c.seed()
	} else {
		c.o.Herdr = c.team.Core
	}
	return c
}

// seed gives the process fake the records of wf-rev and the ones given, or the
// registered record of wf-spec.
func (c *commandRound) seed(spec ...herdr.Terminal) {
	if spec == nil {
		spec = []herdr.Terminal{c.team.Records["wf-spec"]}
	}
	c.runtime.Seed(c.t, append(spec, c.team.Records["wf-rev"])...)
}

func (c *commandRound) record(change func(*herdr.Terminal)) herdr.Terminal {
	r := c.team.Records["wf-spec"]
	r.Labels = maps.Clone(r.Labels)
	change(&r)
	return r
}

func (c *commandRound) commands(name, old string) error {
	c.out.Reset()
	c.errOut.Reset()
	return Commands(context.Background(), c.o, name, old)
}

func (c *commandRound) noFile() {
	c.t.Helper()
	if _, err := os.Lstat(filepath.Join(c.dir, "state", "commands")); !os.IsNotExist(err) {
		c.t.Fatalf("a commands folder: %v", err)
	}
}

func TestObserversCommandStates(t *testing.T) {
	ctx := context.Background()
	ended := func(keep bool) func(*commandRound) {
		return func(c *commandRound) {
			c.team.Core.Set(c.record(func(r *herdr.Terminal) { r.State, r.Status, r.Keep, r.FinishedMS = "finished", "", keep, 200 }))
		}
	}
	gone := func(c *commandRound) {
		s, err := c.team.Core.Open(ctx, herdr.OpenOptions{})
		if err != nil {
			c.t.Fatal(err)
		}
		defer s.Close()
		if _, err := s.Kill(ctx, "t1"); err != nil {
			c.t.Fatal(err)
		}
		if err := s.Remove(ctx, "t1"); err != nil {
			c.t.Fatal(err)
		}
	}
	cases := []struct {
		state, name, old string
		prepare          func(*commandRound)
		want             []string
	}{
		{"ended", "spec", "", ended(false), []string{"has ended", "`bin/factory agents add wf-spec`"}},
		{"ended and kept", "wf-spec", "", ended(true), []string{"the program of wf-spec has ended", "`bin/factory agents remove wf-spec`, then `bin/factory agents add wf-spec`"}},
		{"absent", "wf-spec", "", gone, []string{"wf-spec is not running", "`bin/factory agents add wf-spec`"}},
		{"reserved", "wf-new", "", func(c *commandRound) {
			lock, err := c.team.Folder.LockLaunches()
			if err != nil {
				c.t.Fatal(err)
			}
			defer lock.Close()
			if _, err := c.team.Register.Reserve("wf-new", "spec", "pi", "/tools/pi"); err != nil {
				c.t.Fatal(err)
			}
			if err := lock.Save(c.team.Register); err != nil {
				c.t.Fatal(err)
			}
		}, []string{"unresolved launch", "`bin/factory agents list`"}},
		{"foreign", "wf-spec", "", func(c *commandRound) {
			gone(c)
			c.team.Core.Set(herdr.Terminal{Address: "t9", Name: "wf-spec", State: "live", Status: "idle", PID: 9})
		}, []string{"another terminal, t9", "not this worker", "`bin/factory agents list`"}},
		{"not registered", "wf-monitor", "", func(*commandRound) {}, []string{"no registered worker", "`bin/factory agents list`"}},
		{"an address that was never one", "wf-spec", "t7", func(*commandRound) {}, []string{"no past launch at t7", "`bin/factory agents list`"}},
		{"no answer", "wf-spec", "", func(c *commandRound) {
			c.team.Core.Before = func(_ context.Context, q herdrtest.Request) error {
				if q.Method == "terminal.list" {
					return herdr.ErrDisconnected
				}
				return nil
			}
		}, []string{"Core gave no usable answer", "`bin/factory agents list`"}},
	}
	for _, c := range cases {
		t.Run(c.state, func(t *testing.T) {
			r := newCommandRound(t, false)
			c.prepare(r)
			r.team.Core.ResetCalls()
			err := r.commands(c.name, c.old)
			if err == nil {
				t.Fatalf("a file for %s: %s", c.state, r.out.String())
			}
			for _, want := range c.want {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("%v lacks %q", err, want)
				}
			}
			if strings.Contains(err.Error(), "attach") || r.out.Len() != 0 {
				t.Fatalf("an observer: %v %s", err, r.out.String())
			}
			r.noFile()
			for _, q := range r.team.Core.Calls() {
				if q.Method != "hello" && q.Method != "terminal.list" {
					t.Fatalf("sent %s", q.Method)
				}
			}
		})
	}
	// Without a register there is no worker to name.
	dir := t.TempDir()
	mustWriteFile(t, filepath.Join(dir, "team.tsv"), "wf-spec\tspec\tpi\tnone\n")
	if err := Commands(ctx, Options{Factory: dir, Herdr: herdrtest.NewCore("one")}, "wf-spec", ""); err == nil || !strings.Contains(err.Error(), "no registered worker") {
		t.Fatalf("no register: %v", err)
	}
}

// written checks the one line of standard output and returns the file.
func (c *commandRound) written(kind string) string {
	c.t.Helper()
	want := "state/commands/wf-spec-t1-" + kind + ".txt"
	if got := c.out.String(); got != want+"\n" {
		c.t.Fatalf("standard output %q, want %q; %s", got, want, c.errOut.String())
	}
	folder, err := os.Lstat(filepath.Join(c.dir, "state", "commands"))
	if err != nil || !folder.IsDir() || folder.Mode().Perm() != 0700 {
		c.t.Fatalf("folder: %v %v", folder.Mode(), err)
	}
	info, err := os.Lstat(filepath.Join(c.dir, filepath.FromSlash(want)))
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		c.t.Fatalf("file: %v %v", info.Mode(), err)
	}
	data, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(want)))
	if err != nil {
		c.t.Fatal(err)
	}
	return string(data)
}

// commandsOf reads each command line of a file with the JSON words after it,
// and compares them with the words that a shell gets from the line.
func commandsOf(t *testing.T, text string) []string {
	t.Helper()
	lines := strings.Split(text, "\n")
	var operations []string
	for i, line := range lines {
		if !strings.HasPrefix(line, "/usr/bin/env ") {
			continue
		}
		var words []string
		if err := json.Unmarshal([]byte(lines[i+2]), &words); err != nil {
			t.Fatalf("no words after %q: %v", line, err)
		}
		out, err := exec.Command("/bin/sh", "-c", `printf '%s\0' `+line).Output()
		if err != nil || !slices.Equal(strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), words) {
			t.Fatalf("the shell reads other words: %q %v %v", line, words, err)
		}
		hc := slices.IndexFunc(words, func(w string) bool { return strings.HasSuffix(w, "/hc") })
		operations = append(operations, strings.Join(words[hc+1:], " "))
	}
	return operations
}

func TestObserversCommandFiles(t *testing.T) {
	// A space and a quote are in paths that the words hold.
	home := filepath.Join(t.TempDir(), "it's a home")
	t.Run("states", func(t *testing.T) {
		watch := []string{"attach --observe t1"}
		release := []string{"keep t1 --off"}
		end := []string{"attach --observe t1", "kill t1", "rm t1"}
		type state struct {
			name, kind string
			change     func(*herdr.Terminal)
			operations []string
			note       string
		}
		var states []state
		for _, word := range []string{"idle", "working", "done", "blocked", "error", ""} {
			states = append(states, state{"verified " + word, "watch", func(r *herdr.Terminal) { r.Status = word }, watch, "watch wf-spec"})
		}
		states = append(states,
			state{"kept", "release", func(r *herdr.Terminal) { r.Keep = true }, release, "no command to watch it, because keep is set"},
			state{"replaced", "end", func(r *herdr.Terminal) { r.PID = 999 }, end, "no command to watch it, because the program in the terminal t1 of wf-spec is not the one that was registered"},
			state{"lost", "end", func(r *herdr.Terminal) { r.Reason = "signaled" }, end, "no command to watch it, because the program of wf-spec in its terminal t1 was lost"},
			state{"unverified", "end", func(r *herdr.Terminal) { r.PID = 0 }, end, "no command to watch it, because the terminal t1 of wf-spec could not be verified"},
		)
		for _, s := range states {
			t.Run(s.name, func(t *testing.T) {
				c := newCommandRound(t, true)
				t.Setenv("HOME", home)
				c.seed(c.record(s.change))
				if err := c.commands("spec", ""); err != nil {
					t.Fatal(err)
				}
				text := c.written(s.kind)
				if got := commandsOf(t, text); !slices.Equal(got, s.operations) {
					t.Fatalf("operations %v, want %v\n%s", got, s.operations, text)
				}
				if !strings.Contains(c.errOut.String(), s.note) {
					t.Fatalf("standard error: %s", c.errOut.String())
				}
				for _, want := range []string{"on the machine and with the account of the factory", "Pass on the path of this file, not its content."} {
					if !strings.Contains(text, want) {
						t.Fatalf("the file lacks %q:\n%s", want, text)
					}
				}
				switch s.kind {
				case "end":
					if !strings.Contains(text, "This terminal may not hold the worker.") {
						t.Fatalf("the terminal is presented as the worker:\n%s", text)
					}
					// Neither the file nor its run sends the reader back to the run.
					for _, said := range []string{text, c.errOut.String()} {
						if !strings.Contains(said, "the numbered commands of the file") || strings.Contains(said, "bin/factory agents commands") {
							t.Fatalf("the next step:\n%s", said)
						}
					}
				case "release":
					if strings.Contains(text, "never ready") {
						t.Fatalf("a ready launch:\n%s", text)
					}
					if !strings.Contains(text, "herdr-app do terminal.park --terminal <address in that window>") || !strings.Contains(text, "ends the worker") {
						t.Fatalf("release:\n%s", text)
					}
				}
				for _, value := range []string{c.runtime.State, "it's a home"} {
					if strings.Contains(c.out.String()+c.errOut.String(), value) {
						t.Fatalf("the selection is in an output: %s %s", c.out.String(), c.errOut.String())
					}
				}
				for _, call := range c.runtime.Calls(t) {
					if call.Method != "hello" && call.Method != "terminal.list" {
						t.Fatalf("sent %s", call.Method)
					}
				}
			})
		}
	})
	// The release of a launch that was never ready says what comes after it.
	t.Run("kept, never ready", func(t *testing.T) {
		c := newCommandRound(t, true)
		lock, err := c.team.Folder.LockLaunches()
		if err != nil {
			t.Fatal(err)
		}
		l := c.team.Register.Members["wf-spec"]
		l.Phase = round.Bound
		c.team.Register.Members["wf-spec"] = l
		if err := lock.Save(c.team.Register); err != nil {
			t.Fatal(err)
		}
		lock.Close()
		c.seed(c.record(func(r *herdr.Terminal) { r.Keep = true }))
		if err := c.commands("spec", ""); err != nil {
			t.Fatal(err)
		}
		const want = "This launch was never ready: after the release, run bin/factory agents remove wf-spec and then bin/factory agents add wf-spec, and send it no prompt."
		if text := c.written("release"); !strings.Contains(text, want) {
			t.Fatalf("the file lacks %q:\n%s", want, text)
		}
	})
	t.Run("retired launch", func(t *testing.T) {
		c := newCommandRound(t, true)
		lock, err := c.team.Folder.LockLaunches()
		if err != nil {
			t.Fatal(err)
		}
		if err := c.team.Register.Retire("wf-spec", 120); err != nil {
			t.Fatal(err)
		}
		if err := lock.Save(c.team.Register); err != nil {
			t.Fatal(err)
		}
		lock.Close()
		// Two live terminals of the name hide the state of the team.
		c.seed(c.team.Records["wf-spec"], herdr.Terminal{Address: "t9", Name: "wf-spec", State: "live", Status: "idle", PID: 9, Program: "/bin/sh", CWD: c.dir, CreatedMS: 5})
		if err := c.commands("wf-rev", ""); err == nil {
			t.Fatal("the team could be read")
		}
		if err := c.commands("spec", "t1"); err != nil {
			t.Fatal(err)
		}
		text := c.written("end")
		if got := commandsOf(t, text); !slices.Equal(got, []string{"attach --observe t1", "kill t1", "rm t1"}) || !strings.Contains(text, "may not hold the worker") {
			t.Fatalf("%v\n%s", got, text)
		}
		if err := c.commands("wf-spec", "t9"); err == nil {
			t.Fatal("an address that the name never had")
		}
	})
	t.Run("links and replacement", func(t *testing.T) {
		c := newCommandRound(t, true)
		folder := filepath.Join(c.dir, "state", "commands")
		outside := t.TempDir()
		if err := os.Symlink(outside, folder); err != nil {
			t.Fatal(err)
		}
		if err := c.commands("wf-spec", ""); err == nil || !strings.Contains(err.Error(), "not a real folder") || c.out.Len() != 0 {
			t.Fatalf("a linked folder: %v", err)
		}
		if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
			t.Fatalf("written through the link: %v %v", entries, err)
		}
		if err := errors.Join(os.Remove(folder), os.Mkdir(folder, 0755), os.Chmod(folder, 0755)); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(outside, "target")
		mustWriteFile(t, target, "keep me\n")
		file := filepath.Join(folder, "wf-spec-t1-watch.txt")
		if err := os.Symlink(target, file); err != nil {
			t.Fatal(err)
		}
		if err := c.commands("wf-spec", ""); err != nil {
			t.Fatal(err)
		}
		c.written("watch")
		if data, err := os.ReadFile(target); err != nil || string(data) != "keep me\n" {
			t.Fatalf("the target of the link changed: %q %v", data, err)
		}
		mustWriteFile(t, file, "earlier\n")
		if err := os.Chmod(file, 0644); err != nil {
			t.Fatal(err)
		}
		if err := c.commands("wf-spec", ""); err != nil {
			t.Fatal(err)
		}
		c.written("watch")
		mustWriteFile(t, file, "earlier\n")
		renameFile = func(string, string) error { return errors.New("no rename") }
		t.Cleanup(func() { renameFile = os.Rename })
		if err := c.commands("wf-spec", ""); err == nil || c.out.Len() != 0 {
			t.Fatalf("a failed rename: %v", err)
		}
		if data, err := os.ReadFile(file); err != nil || string(data) != "earlier\n" {
			t.Fatalf("the earlier file: %q %v", data, err)
		}
		if entries, err := os.ReadDir(folder); err != nil || len(entries) != 1 {
			t.Fatalf("a temporary file stays: %v %v", entries, err)
		}
	})
}

func TestObserversCommandSelection(t *testing.T) {
	for _, c := range []struct {
		name, want string
		prepare    func(*commandRound)
	}{
		{"another Core", "does not reach the registered Core", func(c *commandRound) {
			// The team is read from the registered Core, and the words reach
			// another one that has the same terminals.
			c.o.Herdr = c.team.Core
			c.runtime.SetCoreID(c.t, "two")
		}},
		{"no Core", "does not reach the registered Core", func(c *commandRound) {
			c.o.Herdr = c.team.Core
			mustWriteFile(c.t, filepath.Join(c.runtime.Bin, "hc"), "#!/bin/sh\nexit 1\n")
		}},
		{"a relative path", "XDG_RUNTIME_DIR holds a relative path", func(c *commandRound) {
			c.t.Setenv("XDG_RUNTIME_DIR", "private-run")
		}},
		{"a control character", "XDG_CACHE_HOME holds a control character", func(c *commandRound) {
			c.t.Setenv("XDG_CACHE_HOME", "/private\ncache")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newCommandRound(t, true)
			c.prepare(r)
			err := r.commands("wf-spec", "")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
			r.noFile()
			said := err.Error() + r.out.String() + r.errOut.String()
			for _, value := range []string{os.Getenv("HC_SOCKET"), os.Getenv("HC_SESSION"), os.Getenv("HOME"), "private-run", "/private", r.runtime.Bin} {
				if value != "" && strings.Contains(said, value) {
					t.Fatalf("a value of the selection is in the output: %q in %s", value, said)
				}
			}
			if r.out.Len() != 0 {
				t.Fatalf("standard output: %s", r.out.String())
			}
		})
	}
}
