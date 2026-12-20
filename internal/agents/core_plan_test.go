package agents

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const (
	piSpec    = "wf-spec\tspec\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n"
	claudeRev = "wf-rev\treviewer\tclaude\tnone\t--name={name} --append-system-prompt-file {role_file} --settings {factory}/review.json\n"
)

type coreFixture struct {
	*testFixture
	o           Options
	folder      *round.Folder
	core        *herdrtest.Core
	out, errOut bytes.Buffer
	bin         string
	serves      int
}

func coreTeam(t *testing.T, team string) *coreFixture {
	t.Helper()
	f := &coreFixture{testFixture: newTestFixture(t), core: herdrtest.NewCore("local"), bin: t.TempDir()}
	target := filepath.Join(f.dir, "round with spaces")
	mustMkdirAll(t, target)
	if err := os.Rename(filepath.Join(f.dir, "roles"), filepath.Join(target, "roles")); err != nil {
		t.Fatal(err)
	}
	f.dir = target
	f.writeTeam(t, team)
	f.writeEnv(t, "AGENT_PREFIX=wf-\nROUND=example\n")
	mustWriteFile(t, filepath.Join(f.dir, "review.json"), `{"env":{"EXAMPLE":"before"}}`)
	var err error
	f.folder, err = round.Open(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pi", "claude"} {
		if err := os.WriteFile(filepath.Join(f.bin, name), []byte("#!/bin/sh\nexit 97\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", f.bin)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("HERDR_PANE_ID", "foreign")
	t.Setenv("HC_TERMINAL_ID", "")
	t.Setenv("HC_TERMINAL_SOCKET", "")
	t.Setenv(herdr.LaunchEnv, "")
	f.o = f.opts(&f.out, &f.errOut)
	f.o.Herdr = f.core
	f.o.StartServe = func(context.Context, string) (string, string) { f.serves++; return "serve: fixture", "" }

	return f
}

func (f *coreFixture) inside(t *testing.T) {
	t.Helper()
	f.core.Set(herdr.Terminal{Address: "t6", State: "live", PID: 45, Program: "/bin/sh"})
	t.Setenv("HC_TERMINAL_ID", "t6")
	t.Setenv("HC_TERMINAL_SOCKET", os.Getenv("HC_SOCKET"))
}

func (f *coreFixture) disk(t *testing.T) string {
	t.Helper()
	var data strings.Builder
	err := filepath.WalkDir(f.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		s, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(&data, "%s %d\n", p, s.ModTime().UnixNano())
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		data.Write(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return data.String()
}

func TestCoreDryRunBoundaries(t *testing.T) {
	ctx := context.Background()
	f := coreTeam(t, piSpec+"#off "+claudeRev)
	before := f.disk(t)
	if err := Up(ctx, f.o, true); err != nil {
		t.Fatal(err)
	}
	preview := f.out.String()
	for _, s := range []string{"wf-spec", f.folder.RealDir, filepath.Join(f.bin, "pi"), "'" + filepath.Join(f.folder.RealDir, "roles/spec.md") + "'", "not checked"} {
		if !strings.Contains(preview, s) {
			t.Fatalf("missing %q in %s", s, preview)
		}
	}
	if strings.Contains(preview, "wf-rev") || strings.Contains(preview, "pane") || len(f.core.Calls()) != 0 {
		t.Fatalf("offline preview: %s %+v", preview, f.core.Calls())
	}
	if err := os.Remove(filepath.Join(f.bin, "claude")); err != nil {
		t.Fatal(err)
	}
	f.out.Reset()
	if err := Add(ctx, f.o, "rev", "", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.out.String(), "not found") || !strings.Contains(f.out.String(), "wf-rev.json") {
		t.Fatalf("preview: %s", f.out.String())
	}
	f.inside(t)
	f.out.Reset()
	if err := Up(ctx, f.o, true); err != nil || !strings.Contains(f.out.String(), "checked") {
		t.Fatalf("inside: %s %v", f.out.String(), err)
	}
	f.core.Set(herdr.Terminal{Address: "t4", Name: "wf-spec", State: "live"})
	if err := Add(ctx, f.o, "spec", "", true); err == nil || !strings.Contains(err.Error(), "t4") {
		t.Fatalf("missed conflict: %v", err)
	}
	for _, q := range f.core.Calls() {
		if q.Method != "hello" && q.Method != "terminal.list" && q.Method != "terminal.get" {
			t.Errorf("preview effect: %+v", q)
		}
	}
	if f.serves != 0 || f.disk(t) != before {
		t.Fatal("preview changed the round or started serve")
	}
}

func TestCoreStaticPlanAndSkills(t *testing.T) {
	for _, bad := range []string{"t7\tspec\tpi\n", "t1b\tspec\tpi\n", "wf-bad\tmissing\tpi\n", "wf-bad\tspec\tpi\tnone\t--model <model>\n", "wf-bad\tspec\tpi\tmissing\n", "wf-bad\tspec\tpi\tnone\t--append-system-prompt-file {role_file}\n", "wf-bad\tspec\tclaude\tnone\t--settings /absent\n", "wf-bad\tspec\tpi\tnone\t'bad\n"} {
		f := coreTeam(t, claudeRev+bad)
		f.inside(t)
		before := f.disk(t)
		if _, err := preflight(context.Background(), f.o, "", "", false); err == nil || !strings.Contains(err.Error(), strings.Split(bad, "\t")[0]) {
			t.Fatalf("bad row %q: %v", bad, err)
		}
		if f.disk(t) != before || len(f.core.Calls()) != 0 {
			t.Fatalf("effects before validation: %+v", f.core.Calls())
		}
	}
	f := coreTeam(t, "#off "+piSpec)
	if _, err := preflight(context.Background(), f.o, "", "", false); err == nil || len(f.core.Calls()) != 0 {
		t.Fatal("empty selection reached Core")
	}
	f.writeTeam(t, "t1a\tspec\tpi\twalden, walden\t--name {name} --model 'a b' --append-system-prompt={role_file} '$literal'\n"+claudeRev)
	piSkill := f.installSkill(t, filepath.Join(f.home, ".agents", "skills"), "walden", "# Example")
	f.installSkill(t, filepath.Join(f.home, ".claude", "skills"), "misc", "# Example")
	before := f.disk(t)
	batch, err := preflight(context.Background(), f.o, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	defer batch.close()
	if len(batch.plans) != 2 {
		t.Fatal("wrong plan length")
	}
	want := []string{filepath.Join(f.bin, "pi"), "--name", "t1a", "--model", "a b", "--append-system-prompt=" + filepath.Join(f.folder.RealDir, "roles/spec.md"), "$literal", "--no-skills", "--skill", piSkill}
	if got := batch.plans[0].argv; !reflect.DeepEqual(got, want) {
		t.Fatalf("argv %q, want %q", got, want)
	}
	claude := batch.plans[1]
	if strings.Count(strings.Join(claude.argv, " "), "--settings") != 1 || !bytes.Contains(claude.settings.data, []byte(`"misc": "off"`)) || !bytes.Contains(claude.settings.data, []byte("before")) {
		t.Fatalf("Claude plan: %+v", claude)
	}
	if f.disk(t) != before {
		t.Fatal("static plan published files")
	}
}

func TestCoreBatchReusesSelectedConnection(t *testing.T) {
	for _, selection := range []string{"explicit", "default"} {
		t.Run(selection, func(t *testing.T) {
			f := coreTeam(t, piSpec+claudeRev)
			f.inside(t)
			controls := 1
			if selection == "default" {
				t.Setenv("HC_SOCKET", "")
				controls = 2 // origin and independently selected endpoint
			}
			if err := Up(context.Background(), f.o, false); err != nil {
				t.Fatal(err)
			}
			hellos, subs := f.requests("hello"), f.requests("events.subscribe")
			if len(subs) == 0 || len(hellos) != controls+len(subs) || len(f.requests("terminal.list")) != 2 {
				t.Fatalf("unexpected batch connections: %+v", f.core.Calls())
			}
			for _, q := range hellos[controls:] {
				if q.Open.CoreID != "local" || !reflect.DeepEqual(q.Open.Required, []string{"events.subscribe"}) {
					t.Fatalf("expected separate pinned event stream: %+v", q)
				}
			}
		})
	}
}

func TestCoreBatchPreflight(t *testing.T) {
	ctx := context.Background()
	for _, scenario := range []string{"missing CLI", "missing hc", "incompatible", "bad list", "foreign caller", "legacy", "last conflict", "ok"} {
		t.Run(scenario, func(t *testing.T) {
			f := coreTeam(t, claudeRev+piSpec)
			var expect string
			switch scenario {
			case "missing CLI":
				if err := os.Remove(filepath.Join(f.bin, "pi")); err != nil {
					t.Fatal(err)
				}
				expect = "pi"
			case "missing hc":
				f.core.Before = func(context.Context, herdrtest.Request) error { return exec.ErrNotFound }
				expect = "hc"
			case "incompatible":
				f.core.Before = func(context.Context, herdrtest.Request) error { return herdr.ErrIncompatible }
				expect = "incompatible"
			case "bad list":
				f.core.Before = func(_ context.Context, q herdrtest.Request) error {
					if q.Method == "terminal.list" {
						return herdr.ErrProtocol
					}
					return nil
				}
				expect = "protocol"
			case "foreign caller":
				f.inside(t)
				t.Setenv(herdr.LaunchEnv, "another")
				expect = "identity"
			case "legacy":
				mustWriteFile(t, filepath.Join(f.dir, "state/panes.tsv"), "wf-spec\tp7\ttab\n")
				expect = "original binary"
			case "last conflict":
				f.core.Set(herdr.Terminal{Address: "t8", Name: "wf-spec", State: "live"})
				expect = "t8"
			case "ok":
				f.core.Set(herdr.Terminal{Address: "t8", Name: "wf-spec", State: "finished"})
				f.core.Set(herdr.Terminal{Address: "remote/t8", Name: "wf-spec", State: "live"})
			}
			before := f.disk(t)
			batch, err := preflight(ctx, f.o, "", "", false)
			if batch != nil {
				defer batch.close()
			}
			if expect == "" && err != nil || expect != "" && (err == nil || !strings.Contains(err.Error(), expect)) {
				t.Fatalf("want %q, got %v", expect, err)
			}
			calls := f.core.Calls()
			if (scenario == "missing CLI" || scenario == "legacy") && len(calls) > 0 {
				t.Fatal("unexpected call")
			}
			if scenario == "ok" || scenario == "last conflict" {
				if len(calls) != 2 || calls[0].Method != "hello" || calls[1].Method != "terminal.list" || !calls[1].All {
					t.Fatalf("wanted one all-terminal preflight: %+v", calls)
				}
			}
			if f.disk(t) != before || f.serves != 0 {
				t.Fatal("preflight changed the round")
			}
		})
	}
	t.Run("deadline and lock", func(t *testing.T) {
		f := coreTeam(t, piSpec)
		clock := clocktest.New(time.Unix(2, 0))
		f.o.Now = clock.Now
		f.o.After = clock.After
		inside := make(chan struct{})
		f.core.Before = func(ctx context.Context, q herdrtest.Request) error {
			if q.Method == "terminal.list" {
				close(inside)
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		}
		result := make(chan error, 1)
		go func() {
			b, e := preflight(ctx, f.o, "", "", false)
			if b != nil {
				b.close()
			}
			result <- e
		}()
		select {
		case <-inside:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("no preflight")
		}
		if lock, err := f.folder.LockLaunches(); err == nil {
			lock.Close()
			t.Fatal("batch preflight did not hold the lock")
		}
		clock.Advance(10 * time.Second) // clock-bound
		if err := <-result; !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("timeout: %v", err)
		}
		lock, err := f.folder.LockLaunches()
		if err != nil {
			t.Fatal(err)
		}
		lock.Close()
	})
}
