package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func (f *coreFixture) requests(method string) []herdrtest.Request {
	var found []herdrtest.Request
	for _, q := range f.core.Calls() {
		if q.Method == method {
			found = append(found, q)
		}
	}
	return found
}

func (f *coreFixture) register(t *testing.T) *round.Register {
	t.Helper()
	r, err := f.folder.Terminals()
	if err != nil || r == nil {
		t.Fatalf("read launch register: %v", err)
	}
	return r
}

func (f *coreFixture) teamText(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, "team.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCoreOrderedLaunchAndBinding(t *testing.T) {
	if path := os.Getenv("TEST_CORE_READ_BOUND"); path != "" {
		// A distinct process must see the actual registration before input,
		// even while the initiating process holds its lifecycle lock.
		bytes, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var r struct {
			Members map[string]struct {
				Phase, Address string
				PID            int
			}
		}
		if err := json.Unmarshal(bytes, &r); err != nil {
			t.Fatal(err)
		}
		bound := r.Members["wf-rev"]
		if r.Members["wf-spec"].Phase != "ready" || bound.Phase != "bound" || bound.Address != "t2" || bound.PID != 102 {
			t.Fatalf("before input: %+v", r)
		}
		fmt.Println("verified bound worker")
		return
	}
	ctx := context.Background()
	team := piSpec + "#off wf-off\tspec\tpi\n" + strings.Replace(claudeRev, " --append-system-prompt-file {role_file}", "", 1)
	f := coreTeam(t, team)
	f.inside(t)
	cfg := filepath.Join(f.home, "custom claude")
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	path := filepath.Join(f.dir, "state", "terminals.json")
	f.core.Before = func(ctx context.Context, q herdrtest.Request) error {
		switch q.Method {
		case "terminal.list":
			// The settings used must be those already validated in memory.
			return os.WriteFile(filepath.Join(f.dir, "review.json"), []byte(`{"env":{"EXAMPLE":"later"}}`), 0600)
		case "terminal.run":
			r, err := f.folder.Terminals()
			if err != nil || r == nil {
				return errors.New("no durable reservation")
			}
			l := r.Members[q.Run.Name]
			if l.Phase != round.Reserved || l.ID != q.Run.LaunchID || r.RoundID != q.Run.RoundID {
				return errors.New("wrong reservation")
			}
			subs := f.requests("events.subscribe")
			if len(subs) == 0 || subs[len(subs)-1].Filter.LaunchID != l.ID {
				return errors.New("missing early subscription")
			}
		case "terminal.send":
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCoreOrderedLaunchAndBinding$")
			cmd.Env = append(os.Environ(), "TEST_CORE_READ_BOUND="+path)
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), "verified bound worker") {
				return fmt.Errorf("child: %s %v", out, err)
			}
		}
		return nil
	}
	if err := Up(ctx, f.o, false); err != nil {
		t.Fatal(err)
	}
	runs := f.requests("terminal.run")
	if len(runs) != 2 || runs[0].Run.Name != "wf-spec" || runs[1].Run.Name != "wf-rev" || runs[0].Run.LaunchID == runs[1].Run.LaunchID {
		t.Fatalf("runs: %+v", runs)
	}
	want := []string{filepath.Join(f.bin, "pi"), "--name", "wf-spec", "--append-system-prompt", filepath.Join(f.folder.RealDir, "roles/spec.md"), "--no-skills"}
	if r := runs[0].Run; r.CWD != f.folder.RealDir || r.ClaudeConfigDir != "" || !reflect.DeepEqual(r.Argv, want) {
		t.Fatalf("pi: %+v", r)
	}
	settings := filepath.Join(f.folder.RealDir, "state/settings/wf-rev.json")
	if r := runs[1].Run; r.ClaudeConfigDir != cfg || !reflect.DeepEqual(r.Argv, []string{filepath.Join(f.bin, "claude"), "--name=wf-rev", "--settings", settings}) {
		t.Fatalf("Claude: %+v", r)
	}
	data, err := os.ReadFile(settings)
	if err != nil || !strings.Contains(string(data), "before") || strings.Contains(string(data), "later") {
		t.Fatalf("settings: %s %v", data, err)
	}
	if got := f.teamText(t); got != team {
		t.Fatalf("up changed team: %q", got)
	}
	if r := f.register(t); r.Members["wf-rev"].Phase != round.Ready {
		t.Fatal("fallback launch not ready")
	}
	s, err := f.core.Open(ctx, herdr.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Kill(ctx, "t6"); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"t1", "t2"} {
		rec, err := s.Get(ctx, id)
		if err != nil || rec.State != "live" || rec.Labels["factory.launch"] != runs[i].Run.LaunchID {
			t.Fatalf("lost worker %s: %+v %v", id, rec, err)
		}
	}
	if sent := f.core.Accepted(); len(sent) != 1 || sent[0].Address != "t2" || !strings.Contains(sent[0].Text, "roles/reviewer.md") {
		t.Fatalf("unexpected inputs %+v", sent)
	}
	t.Run("relaunch only after confirmed exit", func(t *testing.T) {
		f := coreTeam(t, piSpec)
		if err := Add(ctx, f.o, "spec", "", false); err != nil {
			t.Fatal(err)
		}
		original := f.register(t).Members["wf-spec"]
		peer, err := f.core.Open(ctx, herdr.OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer peer.Close()
		ended, err := peer.Kill(ctx, original.Address)
		if err != nil {
			t.Fatal(err)
		}
		if err := Add(ctx, f.o, "spec", "", false); err != nil {
			t.Fatal(err)
		}
		reg := f.register(t)
		replacement := reg.Members["wf-spec"]
		if len(reg.Past) != 1 || reg.Past[0].LaunchID != original.ID || reg.Past[0].FinishedMS != ended.FinishedMS || replacement.ID == original.ID || replacement.Address == original.Address || replacement.Phase != round.Ready {
			t.Fatalf("retired launch confused with replacement: %+v", reg)
		}
	})
}

func TestCoreUncertainLaunchRecovery(t *testing.T) {
	for _, failure := range []string{"reserve", "bind", "lost reply", "name taken"} {
		t.Run(failure, func(t *testing.T) {
			ctx := context.Background()
			f := coreTeam(t, piSpec+claudeRev)
			fault := errors.New("injected failure")
			commits := 0
			f.o.BeforeWrite = func(path string) error {
				if filepath.Base(path) == "terminals.json" {
					commits++
					if failure == "reserve" && commits == 4 || failure == "bind" && commits == 5 {
						return fault
					}
				}
				return nil
			}
			f.core.Before = func(_ context.Context, q herdrtest.Request) error {
				if failure == "name taken" && q.Method == "terminal.run" && q.Run.Name == "wf-rev" {
					f.core.Set(herdr.Terminal{Address: "t7", State: "live", Name: q.Run.Name})
				}
				return nil
			}
			f.core.After = func(_ context.Context, q herdrtest.Request) error {
				if failure == "lost reply" && q.Method == "terminal.run" && q.Run.Name == "wf-rev" {
					return fault
				}
				return nil
			}
			err := Up(ctx, f.o, false)
			if err == nil || !strings.Contains(err.Error(), "wf-rev") || f.serves != 0 || f.teamText(t) != piSpec+claudeRev {
				t.Fatalf("partial startup: %v, serves %d", err, f.serves)
			}
			r := f.register(t)
			if r.Members["wf-spec"].Phase != round.Ready {
				t.Fatal("first worker lost")
			}
			second, ok := r.Members["wf-rev"]
			switch failure {
			case "reserve":
				if ok || len(f.requests("terminal.run")) != 1 {
					t.Fatal("started without reservation")
				}
			case "name taken":
				if ok || len(f.requests("terminal.kill")) != 0 {
					t.Fatal("adopted or killed name winner")
				}
			default:
				if !ok || second.Phase != round.Reserved {
					t.Errorf("missing recovery state: %+v", second)
				}
				if err := Add(ctx, f.o, "rev", "", false); err == nil || !strings.Contains(err.Error(), "unresolved") || len(f.requests("terminal.run")) != 2 {
					t.Fatalf("duplicate attempt: %v", err)
				}
			}
		})
	}
	t.Run("concurrent commands", func(t *testing.T) {
		f := coreTeam(t, piSpec)
		entered, release := make(chan struct{}), make(chan struct{})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second) // clock-bound
		defer cancel()
		f.core.Before = func(ctx context.Context, q herdrtest.Request) error {
			if q.Method == "terminal.run" {
				close(entered)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-release:
				}
			}
			return nil
		}
		done := make(chan error, 1)
		go func() { done <- Up(ctx, f.o, false) }()
		select {
		case <-entered:
		case err := <-done:
			t.Fatalf("first startup: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		err := Add(ctx, f.o, "spec", "", false)
		close(release)
		if first := <-done; first != nil || err == nil || !strings.Contains(err.Error(), "lock") || len(f.requests("terminal.run")) != 1 {
			t.Fatalf("concurrent launches: %v %v", first, err)
		}
	})
}

func TestCoreAddPublication(t *testing.T) {
	ctx := context.Background()
	for _, failure := range []bool{false, true} {
		t.Run(fmt.Sprintf("write failure=%t", failure), func(t *testing.T) {
			f := coreTeam(t, piSpec+"#off "+claudeRev)
			old := f.teamText(t)
			f.o.BeforeWrite = func(path string) error {
				if filepath.Base(path) == "team.tsv" {
					r, err := f.folder.Terminals()
					if err != nil || r == nil || r.Members["wf-copy"].Phase != round.Ready {
						return errors.New("published before ready")
					}
					if failure {
						return errors.New("team write failed")
					}
				}
				return nil
			}
			err := Add(ctx, f.o, "copy", "wf-spec", false)
			if failure {
				if err == nil || !strings.Contains(err.Error(), "team write failed") || f.teamText(t) != old {
					t.Fatalf("team publication: %v", err)
				}
				l := f.register(t).Members["wf-copy"]
				t.Setenv("HC_TERMINAL_ID", l.Address)
				t.Setenv("HC_TERMINAL_SOCKET", os.Getenv("HC_SOCKET"))
				t.Setenv(herdr.LaunchEnv, l.ID)
				if _, err := herdr.Identify(ctx, f.core, f.dir); err == nil {
					t.Fatal("unpublished clone gained a role")
				}
				return
			}
			if err != nil || f.teamText(t) != old+strings.Replace(piSpec, "wf-spec", "wf-copy", 1) {
				t.Fatalf("clone: %q %v", f.teamText(t), err)
			}
			f.o.BeforeWrite = nil
			if err := Add(ctx, f.o, "wf-rev", "", false); err != nil || strings.Contains(f.teamText(t), "#off") {
				t.Fatalf("revive: %v", err)
			}
			if err := Add(ctx, f.o, "rev", "", false); err == nil || !strings.Contains(err.Error(), "already running") {
				t.Fatalf("duplicate: %v", err)
			}
			if f.serves != 0 {
				t.Fatal("add started serve")
			}
		})
	}
}
