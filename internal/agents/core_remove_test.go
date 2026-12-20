package agents

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func TestCoreRosterAndUnresolvedRows(t *testing.T) {
	ctx := context.Background()
	f := coreTeam(t, piSpec+"#off "+claudeRev+"wf-free\tspec\tpi\nwf-taken\tspec\tpi\n")
	if err := Add(ctx, f.o, "spec", "", false); err != nil {
		t.Fatal(err)
	}
	f.core.Report("t1", "", 111)
	f.core.Set(herdr.Terminal{Address: "t9", Name: "wf-taken", State: "live", Status: "working"})
	f.core.After = func(_ context.Context, q herdrtest.Request) error {
		if q.Method == "terminal.run" {
			return herdr.ErrDisconnected
		}
		return nil
	}
	if err := Add(ctx, f.o, "copy", "spec", false); err == nil {
		t.Fatal("expected lost run reply")
	}
	f.core.After = nil
	pending := f.register(t).Members["wf-copy"]
	id := pending.ID
	if id == "" || pending.Phase != round.Reserved {
		t.Fatal("no reservation")
	}
	before := f.disk(t)
	f.out.Reset()
	if err := List(ctx, f.o); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(f.out.String()), "\n")
	want := []string{"NAME ROLE KIND TERMINAL STATE", "wf-spec spec pi t1 unknown", "wf-rev reviewer claude - off", "wf-free spec pi - not running", "wf-taken spec pi - NAME TAKEN", "wf-copy spec pi - unresolved"}
	if len(lines) != len(want) {
		t.Fatalf("roster: %q", lines)
	}
	for i, w := range want {
		if !strings.HasPrefix(strings.Join(strings.Fields(lines[i]), " "), w) {
			t.Fatalf("line %d: %q, want %s", i, lines[i], w)
		}
	}
	if !strings.Contains(lines[4], "t9") || !strings.Contains(lines[5], id) || !strings.Contains(lines[5], "t2") || f.disk(t) != before {
		t.Fatalf("read-only roster: %q", lines)
	}
	f.out.Reset()
	f.core.Before = func(_ context.Context, q herdrtest.Request) error { return exec.ErrNotFound }
	if err := List(ctx, f.o); err != nil || !strings.Contains(f.out.String(), "?") || strings.Contains(f.out.String(), "not running") || f.disk(t) != before {
		t.Fatalf("outage: %v %s", err, f.out.String())
	}
	f.core.Before = nil
	// Two different programs carry the same launch label. Even --force must
	// not guess. A finished and a live record can share their name.
	s, err := f.core.Open(ctx, herdr.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	duplicate, err := s.Get(ctx, "t2")
	if err != nil {
		t.Fatal(err)
	}
	duplicate.Address = "t3"
	duplicate.State = "finished"
	duplicate.PID++
	f.core.Set(duplicate)
	if err := Remove(ctx, f.o, "copy", true); err == nil || len(f.requests("terminal.kill")) != 0 || len(f.requests("terminal.rm")) != 0 || f.disk(t) != before {
		t.Fatalf("ambiguous removal: %v", err)
	}
	if err := s.Remove(ctx, "t3"); err != nil {
		t.Fatal(err)
	}
	old := f.teamText(t)
	if err := Remove(ctx, f.o, "wf-copy", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.register(t).Members["wf-copy"]; ok || f.teamText(t) != old {
		t.Fatal("failed clone left behind or published")
	}
	if kills := f.requests("terminal.kill"); len(kills) != 1 || kills[0].Address != "t2" {
		t.Fatalf("wrong recovery: %+v", kills)
	}
	if _, err := s.Get(ctx, "t2"); !errors.Is(err, herdr.ErrNotFound) {
		t.Fatal("finished candidate left behind")
	}
}

func TestCoreRemoveOwnershipAndForce(t *testing.T) {
	ctx := context.Background()
	for _, mode := range []string{"invalid team", "no team", "unregistered", "missing hc", "incompatible", "legacy", "changed pid", "kept", "other instance", "foreign caller", "working", "idle"} {
		t.Run(mode, func(t *testing.T) {
			f := coreTeam(t, piSpec)
			if err := Add(ctx, f.o, "spec", "", false); err != nil {
				t.Fatal(err)
			}
			s, err := f.core.Open(ctx, herdr.OpenOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			rec, err := s.Get(ctx, "t1")
			if err != nil {
				t.Fatal(err)
			}
			name := "spec"
			switch mode {
			case "invalid team":
				f.writeTeam(t, piSpec+piSpec)
			case "no team":
				if err := os.Remove(filepath.Join(f.dir, "team.tsv")); err != nil {
					t.Fatal(err)
				}
			case "unregistered":
				name = "unknown"
			case "missing hc":
				f.core.Before = func(context.Context, herdrtest.Request) error { return exec.ErrNotFound }
			case "incompatible":
				f.core.Before = func(context.Context, herdrtest.Request) error { return herdr.ErrIncompatible }
			case "legacy":
				mustWriteFile(t, filepath.Join(f.dir, "state/panes.tsv"), "wf-spec\tp2\ttab\n")
			case "changed pid":
				rec.PID++
				f.core.Set(rec)
			case "kept":
				rec.Keep = true
				f.core.Set(rec)
			case "other instance":
				f.core = herdrtest.NewCore("other", rec)
				f.o.Herdr = f.core
			case "foreign caller":
				f.inside(t)
				t.Setenv(herdr.LaunchEnv, "wrong")
			case "working":
				f.core.Report("t1", "working", 55)
			}
			before := f.disk(t)
			if mode != "idle" {
				err := Remove(ctx, f.o, name, mode != "working")
				if err == nil || len(f.requests("terminal.kill")) != 0 || len(f.requests("terminal.rm")) != 0 || f.disk(t) != before {
					t.Fatalf("unsafe removal: %v", err)
				}
				if mode != "working" {
					return
				}
				if !strings.Contains(err.Error(), "--force") {
					t.Errorf("no recovery advice: %v", err)
				}
			}
			if err := Remove(ctx, f.o, "wf-spec", mode == "working"); err != nil {
				t.Fatal(err)
			}
			var effects []string
			for _, q := range f.core.Calls() {
				if q.Method == "terminal.kill" || q.Method == "terminal.rm" || strings.HasPrefix(q.Method, "server.") {
					effects = append(effects, q.Method+":"+q.Address)
				}
			}
			if strings.Join(effects, ",") != "terminal.kill:t1,terminal.rm:t1" || f.teamText(t) != "#off "+piSpec || len(f.register(t).Members) != 0 {
				t.Fatalf("removal: %v", effects)
			}
		})
	}
}

func TestCoreConfirmedRetirement(t *testing.T) {
	ctx := context.Background()
	for _, mode := range []string{"lost kill reply", "lost rm reply", "retirement write", "absent", "foreign namesake", "unresolved"} {
		t.Run(mode, func(t *testing.T) {
			f := coreTeam(t, piSpec)
			if mode == "unresolved" {
				f.core.Before = func(_ context.Context, q herdrtest.Request) error {
					if q.Method == "terminal.run" {
						return herdr.ErrDisconnected
					}
					return nil
				}
				if err := Add(ctx, f.o, "spec", "", false); err == nil {
					t.Fatal("expected missing launch reply")
				}
				before := f.disk(t)
				if err := Remove(ctx, f.o, "spec", true); err == nil || !strings.Contains(err.Error(), "unresolved") || f.disk(t) != before {
					t.Fatalf("forgot a pending start: %v", err)
				}
				return
			}
			if err := Add(ctx, f.o, "spec", "", false); err != nil {
				t.Fatal(err)
			}
			original := f.register(t).Members["wf-spec"]
			before := f.disk(t)
			s, err := f.core.Open(ctx, herdr.OpenOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			switch mode {
			case "absent", "foreign namesake":
				if _, err := s.Kill(ctx, "t1"); err != nil {
					t.Fatal(err)
				}
				if mode == "absent" {
					if err := s.Remove(ctx, "t1"); err != nil {
						t.Fatal(err)
					}
				}
			case "retirement write":
				f.o.BeforeWrite = func(path string) error {
					if filepath.Base(path) == "terminals.json" {
						return errors.New("failed to save retirement")
					}
					return nil
				}
			default:
				f.core.After = func(_ context.Context, q herdrtest.Request) error {
					if mode == "lost kill reply" && q.Method == "terminal.kill" || mode == "lost rm reply" && q.Method == "terminal.rm" {
						return herdr.ErrDisconnected
					}
					return nil
				}
			}
			if mode != "absent" && mode != "foreign namesake" {
				if err := Remove(ctx, f.o, "spec", false); err == nil {
					t.Fatal("claimed complete removal")
				}
				if f.register(t).Members["wf-spec"] != original {
					t.Fatal("lost recovery record")
				}
				if mode == "retirement write" {
					if f.teamText(t) != "#off "+piSpec {
						t.Fatal("must disable before retirement")
					}
				} else if f.disk(t) != before {
					t.Fatal("unconfirmed stop changed files")
				}
				f.o.BeforeWrite = nil
				f.core.After = nil
			}
			f.core.Set(herdr.Terminal{Name: "wf-spec", State: "live", Address: "t8", PID: 8})
			if err := Remove(ctx, f.o, "spec", false); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Get(ctx, "t8"); err != nil || !strings.Contains(f.errOut.String(), "t8") {
				t.Fatalf("namesake: %v %s", err, f.errOut.String())
			}
			if kills := f.requests("terminal.kill"); len(kills) != 1 || kills[0].Address != "t1" {
				t.Fatalf("wrong kill: %+v", kills)
			}
			reg := f.register(t)
			if len(reg.Members) != 0 || len(reg.Past) != 1 || reg.Past[0].LaunchID != original.ID || f.teamText(t) != "#off "+piSpec {
				t.Fatalf("retirement: %+v", reg)
			}
		})
	}
}
