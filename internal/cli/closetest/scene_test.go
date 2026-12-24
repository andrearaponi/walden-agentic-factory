// Package closetest drives on the compiled commands the cases of close that
// the states around it do not hold and shows what no record of a round may
// repeat. It also reads in the source the places that send. One round is used
// at a time.
package closetest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing/statetest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func TestMain(m *testing.M) {
	code := herdrtest.RunIsolated(m)
	telemetrytest.RemoveProgram()
	os.Exit(code)
}

const (
	implementer = "timplementer"
	team        = "torchestrator\torchestrator\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n" +
		implementer + "\timplementer\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n" +
		"#off ttester\ttester\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n"

	warned = "close: the telemetry of the round was not exported: "
)

var (
	serveArgs = []string{"serve", "--detach", "--interval", "0.1", "--sample-interval", "0.1"}
	stopArgs  = []string{"serve", "--stop"}
)

// scene is one round with everything its commands wrote and its collectors got.
type scene struct {
	t *testing.T
	*statetest.Scratch
	output strings.Builder

	mu  sync.Mutex
	got []telemetrytest.RecordedRequest // at A, over every command
}

func newScene(t *testing.T) *scene {
	t.Helper()
	s := &scene{t: t, Scratch: statetest.NewScratch(t, telemetrytest.BuildProgram(t), "../../..")}
	s.write("team.tsv", team)
	s.A.SetOnRequest(func(request telemetrytest.RecordedRequest) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.got = append(s.got, request)
	})
	return s
}

func (s *scene) received() []telemetrytest.RecordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]telemetrytest.RecordedRequest(nil), s.got...)
}

func (s *scene) write(name, content string) {
	s.t.Helper()
	if err := s.Write(name, content); err != nil {
		s.t.Fatal(err)
	}
}

// plan writes PLAN.md with the line under Goal.
func (s *scene) plan(line string) {
	s.t.Helper()
	s.write("PLAN.md", "# Plan\n\n## Goal\n\nThe cases of close.\n\n"+line+"\n")
}

func (s *scene) yes(collector, capture string) {
	s.t.Helper()
	s.plan(round.TelemetryLabel + " on, " + collector + ", " + capture)
}

// lines appends lines to factory.env; the last one of a setting wins.
func (s *scene) lines(values ...string) {
	s.t.Helper()
	if err := s.AppendEnv(values...); err != nil {
		s.t.Fatal(err)
	}
}

func endpoint(value string) string { return `OTEL_EXPORTER_OTLP_ENDPOINT="` + value + `"` }

func capture(value string) string { return `FACTORY_OTEL_CAPTURE="` + value + `"` }

// records writes the yes and the lines of a choice.
func (s *scene) records(collector, mode string) {
	s.t.Helper()
	s.yes(collector, mode)
	s.lines(endpoint(collector), capture(mode))
}

func (s *scene) run(env []string, args ...string) statetest.Ran {
	s.t.Helper()
	got, err := s.Command(env, args...)
	if err != nil {
		s.t.Fatal(err)
	}
	s.output.WriteString(got.Out + got.ErrOut)
	return got
}

func (s *scene) exits(code int, env []string, args ...string) statetest.Ran {
	s.t.Helper()
	got := s.run(env, args...)
	if got.Code != code {
		s.t.Fatalf("%v: exit %d, not %d: %q %q", args, got.Code, code, got.Out, got.ErrOut)
	}
	return got
}

// shell runs a command as it is printed.
func (s *scene) shell(env []string, command string) statetest.Ran {
	s.t.Helper()
	got, err := s.Exec(env, "/bin/sh", "-c", command)
	if err != nil {
		s.t.Fatal(err)
	}
	s.output.WriteString(got.Out + got.ErrOut)
	return got
}

// close runs close, which ends with status 0.
func (s *scene) close(env []string, args ...string) statetest.Ran {
	s.t.Helper()
	product := filepath.Join(s.Root, "product")
	if err := os.MkdirAll(filepath.Join(product, "factory"), 0o700); err != nil {
		s.t.Fatal(err)
	}
	return s.exits(0, env, append([]string{"close", "--product", product}, args...)...)
}

// reopen opens the round again, as only the operator does.
func (s *scene) reopen() {
	s.t.Helper()
	if err := os.Remove(filepath.Join(s.Dir, "state", "closed")); err != nil {
		s.t.Fatal(err)
	}
}

// The kinds of a close: what its export came to.
const (
	sent     = "sent"
	quiet    = "quiet"
	offered  = "a command" // the records allow a choice
	asked    = "a yes"     // the operator's answer is asked for
	heldBack = "held back"
)

// outcome is the kind of one close, with the command that its warning names.
func (s *scene) outcome(closed statetest.Ran) (string, string) {
	s.t.Helper()
	var warnings []string
	for _, line := range strings.Split(closed.ErrOut, "\n") {
		if strings.HasPrefix(line, "close: the telemetry of the round") {
			warnings = append(warnings, line)
		}
	}
	requests := len(closed.A) + len(closed.B)
	switch {
	case len(warnings) == 0 && requests > 0:
		return sent, ""
	case len(warnings) == 0:
		return quiet, ""
	case len(warnings) > 1 || requests > 0 || !strings.HasPrefix(warnings[0], warned):
		s.t.Fatalf("close: %d requests, %q", requests, warnings)
	}
	warning := warnings[0]
	_, command, _ := strings.Cut(warning, "run bin/factory")
	if command != "" {
		command = "bin/factory" + command
	} else if _, rest, ok := strings.Cut(warning, "run env "); ok {
		command = "env " + rest
	} else if _, rest, ok := strings.Cut(warning, "run FACTORY_"); ok {
		command = "FACTORY_" + rest
	}
	switch {
	case strings.Contains(warning, "only when the operator says yes"):
		return asked, command
	case command != "":
		return offered, command
	case strings.Contains(warning, "bin/factory"):
		s.t.Fatalf("a command in %q", warning)
	}
	return heldBack, ""
}

func (s *scene) closes(env []string, want string, args ...string) (statetest.Ran, string) {
	s.t.Helper()
	closed := s.close(env, args...)
	got, command := s.outcome(closed)
	if got != want {
		s.t.Fatalf("close: %s, not %s: %d requests, %q", got, want, len(closed.A)+len(closed.B), closed.ErrOut)
	}
	return closed, command
}

// record puts a record into the spool. Its body goes out at both capture
// modes, its content only at full.
func (s *scene) record(body, content string) {
	s.t.Helper()
	line, err := json.Marshal(map[string]any{"v": 1, "kind": "log", "time": 1700000000, "body": body,
		"severity": "INFO", "attrs": map[string]any{"event.name": "operator.notify"}, "content": map[string]any{"notify.body": content}})
	if err != nil {
		s.t.Fatal(err)
	}
	spool := filepath.Join(s.Dir, "state", "telemetry", "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(spool), 0o700); err != nil {
		s.t.Fatal(err)
	}
	file, err := os.OpenFile(spool, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		s.t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.Write(append(line, '\n')); err != nil {
		s.t.Fatal(err)
	}
}

func holds(requests []telemetrytest.RecordedRequest, text string) bool {
	for _, request := range requests {
		if strings.Contains(string(request.RawBody), text) {
			return true
		}
	}
	return false
}

// launchID is the environment of a registered worker.
func (s *scene) launchID() []string {
	s.t.Helper()
	herdrtest.RegisterTeam(s.t, s.Dir, map[string]string{implementer: "t2"})
	folder, err := round.Open(s.Dir)
	if err != nil {
		s.t.Fatal(err)
	}
	register, err := folder.Terminals()
	if err != nil {
		s.t.Fatal(err)
	}
	return []string{herdr.LaunchEnv + "=" + register.Members[implementer].ID}
}
