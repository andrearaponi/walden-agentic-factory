package closetest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// The named cases of close. The combinations of the four parts are in the
// states around the close.
func TestLaunchSafetyR4AC6(t *testing.T) {
	t.Run("a round that was off, opened again and started", openedAgain)
	t.Run("full narrowed to metadata before the close", narrowed)
	t.Run("lines that were forgotten", forgotten)
	t.Run("a shell that says more", saysMore)
	t.Run("a header of another collector in the shell", otherHeader)
	t.Run("off recorded twice", offTwice)
	t.Run("a supported choice", supported)
	t.Run("an allowed command that fails", fails)
	t.Run("a launch ID", worker)
	t.Run("the first close with the line that init wrote, or off", firstClose)
	t.Run("an endpoint with a user and a password", userAndPassword)
	t.Run("an address that cannot be read", unreadableAddress)
	t.Run("a lost choice", lostChoice)
	t.Run("no yes", noYes)
	t.Run("the costs that the export would miss", costs)
}

func openedAgain(t *testing.T) {
	s := newScene(t)
	s.plan(round.TelemetryLabel + " off")
	s.exits(0, nil, "signal", "a fact of the round that was off", "--source", "plan")
	s.exits(0, nil, serveArgs...)
	if parts := round.ReadActiveChoice(s.Dir).Parts; parts.Confirmed == nil || parts.Confirmed.On {
		t.Fatalf("the start did not store off: %+v", parts)
	}
	s.closes(nil, quiet)

	s.records(s.A.URL, round.CaptureFull)
	s.closes(nil, heldBack, "--remove-merged")
	// No yes and no line changes that.
	s.lines(endpoint(s.A.URL), capture(round.CaptureFull))
	for _, mode := range []string{round.CaptureMetadata, round.CaptureFull} {
		s.yes(s.A.URL, mode)
		s.exits(1, nil, "telemetry", "export", "--final")
	}
	if got := s.received(); len(got) != 0 {
		t.Fatalf("%d requests while the round was off", len(got))
	}

	s.reopen()
	s.exits(0, nil, serveArgs...)
	s.closes(nil, sent)

	seen := records(t, s.received())
	signals, closes := 0, 0
	for record, count := range seen {
		if count != 1 {
			t.Errorf("the collector has %d times: %s", count, record)
		}
		if strings.Contains(record, `"signal from `) {
			signals += count
		}
		if strings.Contains(record, `"round closed"`) {
			closes += count
		}
	}
	// One signal, and the records of the two closes that had a collector.
	spooled := strings.Count(spool(t, s), `"round.closed"`)
	if signals != 1 || closes != spooled || closes < 2 {
		t.Errorf("%d signals and %d closes at the collector, %d closes recorded", signals, closes, spooled)
	}
}

// records counts each log record and span that the requests hold.
func records(t *testing.T, requests []telemetrytest.RecordedRequest) map[string]int {
	t.Helper()
	seen := map[string]int{}
	var walk func(value any)
	walk = func(value any) {
		switch value := value.(type) {
		case map[string]any:
			for name, inner := range value {
				if list, ok := inner.([]any); ok && (name == "logRecords" || name == "spans") {
					for _, record := range list {
						text, err := json.Marshal(record)
						if err != nil {
							t.Fatal(err)
						}
						seen[string(text)]++
					}
					continue
				}
				walk(inner)
			}
		case []any:
			for _, inner := range value {
				walk(inner)
			}
		}
	}
	for _, request := range requests {
		walk(map[string]any(request.Body))
	}
	return seen
}

func spool(t *testing.T, s *scene) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(s.Dir, "state", "telemetry", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func narrowed(t *testing.T) {
	s := newScene(t)
	s.records(s.A.URL, round.CaptureFull)
	s.exits(0, nil, serveArgs...)
	s.exits(0, nil, stopArgs...)
	s.records(s.A.URL, round.CaptureMetadata)
	s.record("the body of the record", "the content of the record")
	closed, _ := s.closes(nil, sent)
	if !holds(closed.A, "the body of the record") || holds(s.received(), "the content of the record") {
		t.Fatalf("close did not send the record without its content")
	}
}

func forgotten(t *testing.T) {
	s := newScene(t)
	s.yes(s.A.URL, round.CaptureFull)
	s.exits(0, nil, serveArgs...)
	s.lines(endpoint(s.A.URL), capture(round.CaptureFull))
	s.closes(nil, heldBack)
	s.lines(endpoint(s.A.URL), capture(round.CaptureFull))
	s.yes(s.A.URL, round.CaptureMetadata)
	s.exits(1, nil, "telemetry", "export", "--final")
	if !strings.Contains(spool(t, s), `"round.closed"`) {
		t.Fatalf("the record of the close is not in the spool")
	}
}

func saysMore(t *testing.T) {
	for _, shell := range []struct {
		name, command string
		env           func(s *scene) []string
	}{
		{"full", "env -u FACTORY_OTEL_CAPTURE bin/factory telemetry export --final",
			func(*scene) []string { return []string{"FACTORY_OTEL_CAPTURE=full"} }},
		{"another collector", "env -u OTEL_EXPORTER_OTLP_ENDPOINT bin/factory telemetry export --final",
			func(s *scene) []string { return []string{"OTEL_EXPORTER_OTLP_ENDPOINT=" + s.B.URL} }},
	} {
		t.Run(shell.name, func(t *testing.T) {
			s := newScene(t)
			s.records(s.A.URL, round.CaptureMetadata)
			s.exits(0, nil, serveArgs...)
			s.exits(0, nil, stopArgs...)
			s.record("the body of the record", "the content of the record")
			env := shell.env(s)
			_, command := s.closes(env, offered)
			if command != shell.command {
				t.Fatalf("the warning names %q, not %q", command, shell.command)
			}
			done := s.shell(env, command)
			if done.Code != 0 || len(done.B) != 0 || !holds(done.A, "the body of the record") {
				t.Fatalf("exit %d, %d and %d requests, %q", done.Code, len(done.A), len(done.B), done.ErrOut)
			}
			if holds(s.received(), "the content of the record") {
				t.Fatalf("the content went out")
			}
		})
	}
}

func otherHeader(t *testing.T) {
	s := newScene(t)
	s.records(s.A.URL, round.CaptureMetadata)
	env := []string{"OTEL_EXPORTER_OTLP_ENDPOINT=" + s.B.URL, "OTEL_EXPORTER_OTLP_HEADERS=x-other=of-the-other-collector"}
	_, command := s.closes(env, offered)
	const want = "env -u OTEL_EXPORTER_OTLP_ENDPOINT -u OTEL_EXPORTER_OTLP_HEADERS bin/factory telemetry export --final"
	if command != want {
		t.Fatalf("the warning names %q, not %q", command, want)
	}
	done := s.shell(env, command)
	if done.Code != 0 || len(done.B) != 0 || len(done.A) == 0 {
		t.Fatalf("exit %d, %d and %d requests, %q", done.Code, len(done.A), len(done.B), done.ErrOut)
	}
	for _, request := range done.A {
		if request.Headers.Get("x-other") != "" {
			t.Fatalf("the header of the other collector went to the collector of the round")
		}
	}
}

func offTwice(t *testing.T) {
	for _, stored := range []struct {
		name, kind string
	}{
		{"no stored choice", asked},
		{"a start stored off", heldBack},
	} {
		t.Run(stored.name, func(t *testing.T) {
			s := newScene(t)
			s.plan(round.TelemetryLabel + " off")
			s.lines(endpoint(""))
			if stored.kind == heldBack {
				s.exits(0, nil, serveArgs...)
			}
			env := []string{"OTEL_EXPORTER_OTLP_ENDPOINT=" + s.A.URL, "FACTORY_OTEL_CAPTURE=full"}
			s.closes(env, stored.kind)
			s.exits(1, env, "telemetry", "export", "--final")
			if got := s.received(); len(got) != 0 {
				t.Fatalf("%d requests", len(got))
			}
		})
	}
}

func supported(t *testing.T) {
	for _, stored := range []bool{true, false} {
		name := "without a stored choice"
		if stored {
			name = "under the active choice"
		}
		t.Run(name, func(t *testing.T) {
			s := newScene(t)
			s.records(s.A.URL, round.CaptureFull)
			if stored {
				s.exits(0, nil, serveArgs...)
				s.exits(0, nil, stopArgs...)
			}
			s.record("the body of the record", "the content of the record")
			closed, _ := s.closes(nil, sent)
			posted := map[string]int{}
			for _, request := range closed.A {
				posted[request.Path]++
			}
			for path, count := range posted {
				if count != 1 {
					t.Errorf("%d requests to %s for one export", count, path)
				}
			}
			if !holds(closed.A, "the content of the record") {
				t.Errorf("the record did not go out at full")
			}
		})
	}
}

func fails(t *testing.T) {
	const notAll = "close: the telemetry of the round was not all exported ("
	t.Run("a collector that refuses, and the export again", func(t *testing.T) {
		s := newScene(t)
		s.records(s.A.URL, round.CaptureFull)
		s.record("the body of the record", "the content of the record")
		s.A.SetStatuses(400, 400, 400, 400, 400, 400, 400, 400)
		closed := s.close(nil)
		if !strings.Contains(closed.ErrOut, notAll) || strings.Contains(closed.ErrOut, warned) {
			t.Fatalf("close: %q", closed.ErrOut)
		}
		s.A.SetStatuses()
		done := s.exits(0, nil, "telemetry", "export", "--final")
		if !holds(done.A, "the body of the record") {
			t.Fatalf("the export does not send what failed: %q", done.ErrOut)
		}
	})
	t.Run("an address with a scheme that cannot be used", func(t *testing.T) {
		s := newScene(t)
		s.records("ftp://127.0.0.1:9", round.CaptureFull)
		closed := s.close(nil)
		if !strings.Contains(closed.ErrOut, notAll) || strings.Contains(closed.ErrOut, warned) {
			t.Fatalf("close: %q", closed.ErrOut)
		}
	})
}

func worker(t *testing.T) {
	s := newScene(t)
	s.records(s.A.URL, round.CaptureFull)
	s.exits(0, []string{"FACTORY_OTEL_CAPTURE=metadata"}, serveArgs...)
	s.exits(0, nil, stopArgs...)
	s.record("the body of the record", "the content of the record")
	id := s.launchID()
	closed, _ := s.closes(append([]string{"FACTORY_OTEL_CAPTURE=full"}, id...), sent)
	if !holds(closed.A, "the body of the record") || holds(s.received(), "the content of the record") {
		t.Fatalf("the export of a worker did not send at metadata")
	}
}

// What stood at a first close makes no difference to a second one, also with
// the line that init wrote and with the word off.
func firstClose(t *testing.T) {
	for _, first := range []string{"the line that init wrote", "off"} {
		t.Run(first, func(t *testing.T) {
			s := newScene(t)
			if first == "off" {
				s.plan(round.TelemetryLabel + " off")
			} else if content, err := os.ReadFile(filepath.Join(s.Dir, "PLAN.md")); err != nil ||
				!strings.Contains(string(content), round.TelemetryLabel) {
				t.Fatalf("init wrote no line: %v", err)
			}
			s.lines(endpoint(s.A.URL), capture(round.CaptureFull))
			s.closes(nil, asked)
			s.yes(s.A.URL, round.CaptureFull)
			s.closes(nil, sent)
		})
	}
}

func userAndPassword(t *testing.T) {
	s := newScene(t)
	address := strings.Replace(s.A.URL, "http://", "http://someone:a-password@", 1)
	s.lines(endpoint(address), capture(round.CaptureFull))
	s.plan(round.TelemetryLabel + " off")
	closed, _ := s.closes(nil, asked)
	s.yes(s.A.URL, round.CaptureFull)
	again, _ := s.closes(nil, sent)
	for _, text := range []string{closed.Out, closed.ErrOut, again.Out, again.ErrOut} {
		if strings.Contains(text, "a-password") || strings.Contains(text, "someone") {
			t.Fatalf("close repeats the user of the endpoint: %q", text)
		}
	}
}

func lostChoice(t *testing.T) {
	s := newScene(t)
	s.records(s.A.URL, round.CaptureFull)
	s.exits(0, []string{"FACTORY_OTEL_CAPTURE=metadata"}, serveArgs...)
	s.exits(0, nil, stopArgs...)
	if err := os.RemoveAll(filepath.Join(s.Dir, "state", round.ChoiceDir)); err != nil {
		t.Fatal(err)
	}
	s.record("the body of the record", "the content of the record")
	closed, _ := s.closes(nil, sent)
	if !holds(closed.A, "the content of the record") {
		t.Fatalf("without a stored choice the records decide: %q", closed.ErrOut)
	}
}

// What made 0.10.0 send, a collector and full recorded, sends nothing without
// the yes, and neither does a yes that was taken back.
// An address that cannot be taken apart is in no line that would count: close
// asks for no yes, names no command and does not repeat it. A choice that the
// records allow by themselves is still offered first.
func unreadableAddress(t *testing.T) {
	s := newScene(t)
	s.lines(capture(round.CaptureFull))
	shell := []string{"OTEL_EXPORTER_OTLP_ENDPOINT=someone:a-password@collector"}
	closed, _ := s.closes(shell, heldBack)
	if !strings.Contains(closed.ErrOut, "address that this close was given cannot be read") {
		t.Fatalf("close says %q", closed.ErrOut)
	}
	s.records(s.A.URL, round.CaptureFull)
	again, _ := s.closes(shell, offered)
	for _, text := range []string{closed.Out, closed.ErrOut, again.Out, again.ErrOut} {
		if strings.Contains(text, "a-password") || strings.Contains(text, "someone") {
			t.Fatalf("close repeats the user of the endpoint: %q", text)
		}
	}
}

func noYes(t *testing.T) {
	s := newScene(t)
	s.lines(endpoint(s.A.URL), capture(round.CaptureFull))
	s.exits(0, nil, "signal", "a fact", "--source", "plan")
	s.record("the body of the record", "the content of the record")
	s.closes(nil, asked)
	s.yes(s.A.URL, round.CaptureFull)
	s.plan(round.TelemetryLabel + " off")
	s.closes(nil, asked)
	if got := s.received(); len(got) != 0 {
		t.Fatalf("%d requests without a yes", len(got))
	}
}

// close says which costs an export would miss only when it runs that export:
// for a session that is still open, and when the runtime cannot be asked.
func costs(t *testing.T) {
	s := newScene(t)
	s.write("team.tsv", "tclaude\timplementer\tclaude\tnone\t--name {name} --append-system-prompt {role_file}\n")
	s.Fake.SeedTeam(t, herdrtest.RegisterTeam(t, s.Dir, nil), "idle")
	// The folder that Claude Code keeps for the round, by the prefix of its
	// name when that is long.
	folder := regexp.MustCompile(`[^A-Za-z0-9-]`).ReplaceAllString(s.Dir, "-")
	session := filepath.Join(s.Root, "home", "claude", "projects", folder[:min(len(folder), 200)], "session.jsonl")
	if err := os.MkdirAll(filepath.Dir(session), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(session, []byte(`{"agentName":"tclaude","type":"assistant"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.lines(endpoint(s.A.URL), capture(round.CaptureMetadata))

	for _, shell := range []struct {
		env    []string
		notice string
	}{
		{nil, "tclaude has a Claude Code session still open"},
		{[]string{"HC_SOCKET=" + filepath.Join(s.Root, "no-runtime")}, "the cost of sessions still running may be missing"},
	} {
		s.plan(round.TelemetryLabel + " off")
		closed, _ := s.closes(shell.env, asked)
		if strings.Contains(closed.ErrOut, "cost of") || strings.Contains(closed.ErrOut, "its cost") {
			t.Fatalf("a close that skips the export names costs that it would miss: %q", closed.ErrOut)
		}
		s.yes(s.A.URL, round.CaptureMetadata)
		closed, _ = s.closes(shell.env, sent)
		if !strings.Contains(closed.ErrOut, shell.notice) {
			t.Fatalf("a close that exports does not say %q: %q", shell.notice, closed.ErrOut)
		}
	}
}
