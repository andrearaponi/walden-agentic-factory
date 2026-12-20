package agents

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/boundedexec/exectest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func TestSlimLifecycleDetachProcess(t *testing.T) {
	t.Run("owner", func(t *testing.T) { exectest.CheckOwner(t, "osStartServe") })
	exectest.Cases(t, 30*time.Second, true, osStartServe) // clock-bound
}

func handoffTeam(t *testing.T) *coreFixture {
	f := coreTeam(t, piSpec+strings.ReplaceAll(piSpec, "wf-spec", "wf-next"))
	f.o.StartServe = nil
	mustMkdirAll(t, filepath.Join(f.dir, "bin"))
	return f
}

func checkStarted(t *testing.T, f *coreFixture, relay, warning string) string {
	t.Helper()
	const row = "%-26s %-13s %-9s %-10s %s\n"
	const start = "started  %-26s %-13s %s\n"
	roster := fmt.Sprintf(start, "wf-spec", "spec", "t1") + fmt.Sprintf(start, "wf-next", "spec", "t2") + fmt.Sprintf(row, "NAME", "ROLE", "KIND", "TERMINAL", "STATE")
	reg := f.register(t)
	for i, name := range []string{"wf-spec", "wf-next"} {
		addr := fmt.Sprintf("t%d", i+1)
		if m := reg.Members[name]; m.Phase != round.Ready || m.Address != addr || m.ID == "" {
			t.Fatalf("registration for %s: %+v", name, m)
		}
		roster += fmt.Sprintf(row, name, "spec", "pi", addr, "idle")
	}
	if f.out.String() != roster+relay || f.errOut.String() != warning {
		t.Fatalf("got %q / %q, want %q / %q", f.out.String(), f.errOut.String(), roster+relay, warning)
	}
	return roster
}

func TestSlimLifecycleHandoff(t *testing.T) {
	const sentinel = "readable parent input\n"
	if os.Getenv("TEST_LIFECYCLE_STDIN") == "yes" {
		// A pipe containing a sentinel makes accidentally inheriting stdin observable.
		for _, endpoint := range []string{"", "http://127.0.0.1:1"} {
			t.Run("receipt", func(t *testing.T) {
				t.Setenv("PYTHON", exectest.Python(t))
				f := handoffTeam(t)
				exectest.Environment(t, endpoint)
				path := filepath.Join(f.dir, "transcript")
				file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				f.o.Stdout = io.MultiWriter(&f.out, file)
				t.Setenv("RECEIPT", path)
				t.Setenv("INHERITED_VALUE", "two words")
				const standin = `#!/bin/sh
exec "$PYTHON" -IB -c '
import os, sys
with open(os.environ["RECEIPT"], "a") as f:
    print(*sys.argv[1:], os.environ["HC_SESSION"], os.environ["HC_SOCKET"], os.environ["HERDR_ENV"], os.environ["OTEL_EXPORTER_OTLP_ENDPOINT"], os.environ["INHERITED_VALUE"], "EOF" if os.read(0,1)==b"" else "INPUT", sep="|", file=f)
os.write(1,b"first line\r\nserve: already running (pid unknown)\r\n")' "$@"
`
				if err := os.WriteFile(filepath.Join(f.dir, "bin", "factory"), []byte(standin), 0700); err != nil {
					t.Fatal(err)
				}
				if err := Up(context.Background(), f.o, false); err != nil {
					t.Fatal(err)
				}
				const relay = "first line\nserve: already running (pid unknown)\n"
				roster := checkStarted(t, f, relay, "")
				want := roster + "serve|--detach|--factory|" + f.dir + "|" + os.Getenv("HC_SESSION") + "|" + os.Getenv("HC_SOCKET") + "|1|" + endpoint + "|two words|EOF\n" + relay
				if data, err := os.ReadFile(path); err != nil || string(data) != want {
					t.Fatalf("transcript %q (%v), want %q", data, err, want)
				}
			})
		}
		if data, err := io.ReadAll(os.Stdin); err != nil || string(data) != sentinel {
			t.Fatal("parent input lost", err)
		}
		fmt.Println("checked both handoffs")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second) // clock-bound
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSlimLifecycleHandoff$", "-test.v")
	cmd.Env = append(os.Environ(), "TEST_LIFECYCLE_STDIN=yes")
	cmd.Stdin = strings.NewReader(sentinel)
	if text, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(text), "checked both handoffs") || strings.Count(string(text), "--- PASS: TestSlimLifecycleHandoff/receipt") != 2 {
		t.Fatalf("sentinel subprocess: %v %s", err, text)
	}
	for scenario, reason := range map[string]string{"missing": "no bin/factory", "permission": syscall.EACCES.Error(), "diagnostic": "last two words", "blank": "exit 7", "timeout": "no answer in 30 s", "cancel": "context canceled"} {
		t.Run(scenario, func(t *testing.T) {
			python := exectest.Python(t)
			f := handoffTeam(t)
			exectest.Environment(t, "")
			var err error
			if scenario == "timeout" || scenario == "cancel" {
				exectest.Drive(t, python, f.dir, scenario, 30*time.Second, func(ctx context.Context, _ string, after exectest.After) (string, string) { // clock-bound
					f.o.After = after
					err = Up(ctx, f.o, false)
					return "", ""
				})
			} else {
				if scenario != "missing" {
					mode := os.FileMode(0700)
					if scenario == "permission" {
						mode = 0600
					}
					diagnostic := "  \n\t\n"
					if scenario == "diagnostic" {
						diagnostic = "ignored\n   last  two\twords  \n  \n"
					}
					if err := os.WriteFile(filepath.Join(f.dir, "bin", "factory"), []byte("#!/bin/sh\necho partial\nprintf '"+diagnostic+"' >&2\nexit 7\n"), mode); err != nil {
						t.Fatal(err)
					}
				}
				err = Up(ctx, f.o, false)
			}
			if err != nil {
				t.Fatal(err)
			}
			checkStarted(t, f, "", "agents: factory serve did not start ("+reason+"): bin/factory serve --detach starts it\n")
		})
	}
	for _, action := range []string{"dry", "refused", "partial", "add-list-remove"} {
		t.Run(action, func(t *testing.T) {
			f := handoffTeam(t)
			exectest.Environment(t, "http://127.0.0.1:1")
			receipt := filepath.Join(f.dir, "receipt")
			t.Setenv("RECEIPT", receipt)
			if err := os.WriteFile(filepath.Join(f.dir, "bin", "factory"), []byte("#!/bin/sh\necho called >> \"$RECEIPT\"\n"), 0700); err != nil {
				t.Fatal(err)
			}
			switch action {
			case "dry":
				if err := Up(ctx, f.o, true); err != nil {
					t.Fatal(err)
				}
			case "refused":
				f.core.Set(herdr.Terminal{Address: "t8", Name: "wf-next", State: "live"})
				if Up(ctx, f.o, false) == nil || len(f.requests("terminal.run")) != 0 {
					t.Fatal("not refused")
				}
			case "partial":
				f.core.Before = func(_ context.Context, q herdrtest.Request) error {
					if q.Method == "terminal.run" && q.Run.Name == "wf-next" {
						return errors.New("second launch failed")
					}
					return nil
				}
				if Up(ctx, f.o, false) == nil || f.register(t).Members["wf-spec"].Phase != round.Ready {
					t.Fatal("not partial")
				}
			case "add-list-remove":
				if err := Add(ctx, f.o, "spec", "", false); err != nil {
					t.Fatal(err)
				}
				if err := List(ctx, f.o); err != nil {
					t.Fatal(err)
				}
				if err := Remove(ctx, f.o, "spec", false); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := os.Stat(receipt); !os.IsNotExist(err) {
				t.Fatal("unexpected receipt", err)
			}
		})
	}
}
