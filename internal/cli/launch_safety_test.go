package cli

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/agents"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// noTransport connects nowhere and counts what asked it to.
type noTransport struct{ attempts atomic.Int32 }

func (n *noTransport) RoundTrip(*http.Request) (*http.Response, error) {
	n.attempts.Add(1)
	return nil, errors.New("this test connects nowhere")
}

// TestLaunchSafetyR3AC7: a round made from a product starts nothing toward the
// collector of the earlier round, which is off the machine here. Everything
// runs in process: the service is a stub and the transport cannot connect.
func TestLaunchSafetyR3AC7(t *testing.T) {
	runtime := herdrtest.Install(t)
	transport := &noTransport{}
	previous := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = previous })
	for _, name := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_SDK_DISABLED", "FACTORY_OTEL_CAPTURE"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}

	root := t.TempDir()
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	// init copies the program that runs it: a stub that only fails.
	exe := filepath.Join(root, "factory-stub")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexit 97\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string) {
		code, out, errOut := runCLI(t, Env{Args: args, Exe: exe})
		return code, out + errOut
	}
	initialize := func(args ...string) {
		t.Helper()
		if code, out := run(append([]string{"init"}, args...)...); code != 0 {
			t.Fatalf("init %v: %d %s", args, code, out)
		}
	}

	const collector = "http://collector.invalid:4318"
	first, product, next := filepath.Join(root, "first"), filepath.Join(root, "product"), filepath.Join(root, "next")
	initialize(first, "--skill", repo, "--name", "first", "--prefix", "t")
	environment, err := os.ReadFile(filepath.Join(first, "factory.env"))
	if err != nil {
		t.Fatal(err)
	}
	lines := "OTEL_EXPORTER_OTLP_ENDPOINT=\"" + collector + "\"\nFACTORY_OTEL_CAPTURE=\"full\"\n"
	yes := "# Plan\n\n## Goal\n\n- **Telemetry:** on, " + collector + ", full\n"
	for name, content := range map[string]string{"factory.env": string(environment) + lines, "PLAN.md": yes} {
		if err := os.WriteFile(filepath.Join(first, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	initialize("--new-product", product, "--from", first, "--skill", repo)
	initialize(next, "--product", product, "--skill", repo, "--name", "next", "--prefix", "t")
	team := "timplementer\timplementer\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n"
	if err := os.WriteFile(filepath.Join(next, "team.tsv"), []byte(team), 0o600); err != nil {
		t.Fatal(err)
	}

	asked := 0
	up := func() error {
		t.Helper()
		options := startOptions(&Context{Factory: next})
		options.StartServe = func(context.Context, string) (string, string) {
			asked++
			return "", ""
		}
		return agents.Up(context.Background(), options, false)
	}
	refused := func(what, text string) {
		t.Helper()
		for _, part := range []string{"telemetry not allowed: ", "Telemetry line", "`## Goal`"} {
			if !strings.Contains(text, part) {
				t.Fatalf("%s: %q does not hold %q", what, text, part)
			}
		}
		if asked != 0 || transport.attempts.Load() != 0 {
			t.Fatalf("%s: %d services asked, %d connections", what, asked, transport.attempts.Load())
		}
		for _, call := range runtime.Calls(t) {
			if call.Method == "terminal.run" {
				t.Fatalf("%s: a worker was launched", what)
			}
		}
	}

	err = up()
	if err == nil {
		t.Fatal("agents up started a team without a yes")
	}
	refused("agents up", err.Error())
	code, out := run("serve", "--detach", "--factory", next)
	if code != 1 {
		t.Fatalf("serve --detach: %d %s", code, out)
	}
	refused("serve --detach", out)

	// With the yes of this round the same start asks for its service.
	if err := os.WriteFile(filepath.Join(next, "PLAN.md"), []byte(yes), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := up(); err != nil {
		t.Fatal(err)
	}
	if asked != 1 || transport.attempts.Load() != 0 {
		t.Fatalf("after the yes: %d services asked, %d connections", asked, transport.attempts.Load())
	}
}

// TestLaunchSafetyServeWithoutState: serve in a folder that has no state/
// names what is missing, in the foreground and detached, and writes nothing.
func TestLaunchSafetyServeWithoutState(t *testing.T) {
	for _, name := range []string{"FACTORY_LAUNCH_ID", "HC_TERMINAL_ID", "HC_TERMINAL_SOCKET", "HERDR_PANE_ID"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range [][]string{{"serve"}, {"serve", "--detach"}} {
		dir := t.TempDir()
		var out, errOut bytes.Buffer
		code := Main(Env{
			Args:    append(mode, "--factory", dir),
			Stdout:  &out,
			Stderr:  &errOut,
			Exe:     filepath.Join(dir, "bin", "factory"),
			Herdr:   herdrtest.NewCore("one"),
			Signals: make(chan os.Signal, 1),
		})
		if code != 1 || out.Len() != 0 || !strings.Contains(errOut.String(), "has no folder state/") {
			t.Errorf("%v: exit %d, %q, %q", mode, code, out.String(), errOut.String())
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Errorf("%v: the folder has %d entries, %v", mode, len(entries), err)
		}
	}
}
