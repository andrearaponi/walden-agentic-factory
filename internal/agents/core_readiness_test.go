package agents_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/agents"
	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func TestCoreReadinessAndFallback(t *testing.T) {
	for _, scenario := range []string{"ready before reply", "ready after reply", "with role", "blocked then idle", "error", "exit", "failed stream", "spawn failure", "unconfirmed", "silent"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			for _, d := range []string{"roles", "bin", "state"} {
				if err := os.Mkdir(filepath.Join(dir, d), 0700); err != nil {
					t.Fatal(err)
				}
			}
			role := filepath.Join(dir, "roles", "spec.md")
			if err := os.WriteFile(role, []byte("role"), 0600); err != nil {
				t.Fatal(err)
			}
			args := "--name {name}"
			if scenario == "with role" {
				args += " --append-system-prompt {role_file}"
			}
			if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte("worker\tspec\tpi\tnone\t"+args+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(dir, "bin", "factory")
			if err := os.WriteFile(bin, []byte("#!/bin/sh\necho watcher-started\n"), 0700); err != nil {
				t.Fatal(err)
			}
			c := herdrtest.NewCore("one")
			c.InitialStatus = ""
			success := scenario == "ready before reply" || scenario == "ready after reply" || scenario == "with role"
			if scenario == "unconfirmed" {
				no := false
				c.SendResult = herdr.Submission{Started: &no}
			}
			c.Before = func(_ context.Context, q herdrtest.Request) error {
				if q.Method == "terminal.run" && scenario == "spawn failure" {
					return &herdr.RPCError{Method: q.Method, Kind: "spawn_failed"}
				}
				return nil
			}
			c.After = func(ctx context.Context, q herdrtest.Request) error {
				if scenario == "failed stream" && q.Method == "event" {
					return herdr.ErrDisconnected
				}
				if q.Method != "terminal.run" {
					return nil
				}
				switch scenario {
				case "blocked then idle":
					c.Report("t1", "blocked", 10)
					c.Report("t1", "idle", 11)
				case "error":
					c.Report("t1", "error", 10)
				case "exit":
					s, err := c.Open(ctx, herdr.OpenOptions{})
					if err != nil {
						return err
					}
					defer s.Close()
					_, err = s.Kill(ctx, "t1")
					return err
				case "ready after reply", "silent":
				default:
					c.Report("t1", "done", 10)
				}
				return nil
			}
			// Only the readiness clock advances. Core itself remains reachable.
			clock := clocktest.New(time.Unix(1, 0))
			after := func(d time.Duration) <-chan time.Time {
				if d == agents.StartTimeout {
					return clock.After(d)
				}
				return nil
			}
			var out, stderr bytes.Buffer
			cmd := []string{"agents", "up"}
			if success {
				cmd = []string{"agents", "add", "worker"}
			}
			env := cli.Env{Exe: bin, Args: cmd, Herdr: c, Now: clock.Now, After: after, Stdout: &out, Stderr: &stderr}
			done := make(chan int, 1)
			go func() { done <- cli.Main(env) }()
			if scenario == "silent" || scenario == "ready after reply" {
				// Use the published binding as a cross-process barrier, not an
				// assumption about how many milliseconds it takes to launch.
				f, err := round.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				limit := time.After(5 * time.Second) // clock-bound
				for {
					reg, err := f.Terminals()
					if err != nil {
						t.Fatal(err)
					}
					if reg != nil && reg.Members["worker"].Phase == round.Bound {
						break
					}
					select {
					case code := <-done:
						t.Fatalf("early exit %d: %s", code, stderr.String())
					case <-limit:
						t.Fatal("no binding")
					case <-time.After(time.Millisecond):
					}
				}
				clock.Advance(179 * time.Second) // clock-bound
				if len(c.Accepted()) != 0 {
					t.Fatal("input before readiness")
				}
				if scenario == "silent" {
					clock.Advance(time.Second) // clock-bound
				} else {
					c.Report("t1", "idle", 11)
				}
			}
			var code int
			select {
			case code = <-done:
			case <-time.After(5 * time.Second): // clock-bound
				t.Fatal("startup did not return")
			}
			if success {
				if code != 0 || stderr.Len() != 0 || !strings.Contains(out.String(), "started") || !strings.Contains(out.String(), "worker") || !strings.Contains(out.String(), "t1") {
					t.Fatalf("start: %d %s %s", code, out.String(), stderr.String())
				}
			} else if code != 1 || !strings.Contains(stderr.String(), "worker") || scenario != "spawn failure" && !strings.Contains(stderr.String(), "t1") || strings.Contains(out.String(), "watcher-started") {
				t.Fatalf("failure: %d %s %s", code, out.String(), stderr.String())
			}
			if scenario == "silent" && !strings.Contains(stderr.String(), "180") {
				t.Fatalf("missing readiness bound: %s", stderr.String())
			}
			if scenario == "blocked then idle" && !strings.Contains(stderr.String(), "blocked") {
				t.Fatal("early block lost")
			}
			want := 0
			if success && scenario != "with role" || scenario == "unconfirmed" {
				want = 1
			}
			if sent := c.Accepted(); len(sent) != want || want == 1 && !strings.Contains(sent[0].Text, "roles/spec.md") {
				t.Fatalf("want %d fallbacks, got %+v", want, sent)
			}
			if scenario != "spawn failure" {
				f, err := round.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				reg, err := f.Terminals()
				if err != nil || reg == nil {
					t.Fatal("no record", err)
				}
				l := reg.Members["worker"]
				if l.Address != "t1" || (l.Phase == round.Ready) != success {
					t.Fatalf("unexpected binding: %+v", l)
				}
			}
		})
	}
}
