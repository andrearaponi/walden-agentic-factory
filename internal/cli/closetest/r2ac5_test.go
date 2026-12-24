package closetest

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// The markers of the header values, of the user and password and of the query
// of an endpoint, and of the line of the plan.
var markers = []string{"HEADERMARK", "USERMARK", "PASSMARK", "QUERYMARK", "PLANMARK"}

// marked is an address with a user, a password and a query.
func marked(address string) string {
	return strings.Replace(address, "http://", "http://USERMARK:PASSMARK@", 1) + "?key=QUERYMARK"
}

const headers = `OTEL_EXPORTER_OTLP_HEADERS="x-marker=HEADERMARK-LINE"`

var shellMarks = []string{"OTEL_EXPORTER_OTLP_HEADERS=x-marker=HEADERMARK-SHELL", "FACTORY_OTEL_CAPTURE=full"}

// clean says that no marker is in what the commands wrote, in a file of the
// round that the product writes, or in what the runtime was asked.
func (s *scene) clean() {
	s.t.Helper()
	check := func(where, text string) {
		for _, marker := range markers {
			if at := strings.Index(text, marker); at >= 0 {
				s.t.Errorf("%s holds %s: %q", where, marker, text[max(0, at-200):min(len(text), at+80)])
			}
		}
	}
	check("the output of a command", s.output.String())
	// The files that hold the markers by construction are the operator's.
	operator := map[string]bool{"factory.env": true, "PLAN.md": true, "team.tsv": true}
	read := 0
	for _, root := range []string{s.Dir, s.Fake.Root, filepath.Join(s.Root, "product")} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || entry.IsDir() {
				if err == nil && (path == filepath.Join(s.Dir, "bin") || path == s.Fake.Bin) {
					return fs.SkipDir
				}
				return err
			}
			if !entry.Type().IsRegular() || operator[entry.Name()] {
				return nil
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			read++
			check(path, string(content))
			return nil
		})
		if err != nil {
			s.t.Fatal(err)
		}
	}
	if read == 0 {
		s.t.Fatal("no file was read")
	}
}

// recordLaunches makes the fake runtime of the round keep each launch request
// as it gets it: its own log has the method only.
func (s *scene) recordLaunches() {
	s.t.Helper()
	program := filepath.Join(s.Fake.Bin, "hc")
	content, err := os.ReadFile(program)
	if err != nil {
		s.t.Fatal(err)
	}
	const launch = "\n    if method == 'terminal.run':\n"
	if strings.Count(string(content), launch) != 1 {
		s.t.Fatal("the fake runtime has no longer one place that launches")
	}
	changed := strings.Replace(string(content), launch, launch+"        append(ROOT / 'launches.jsonl', p)\n", 1)
	if err := os.WriteFile(program, []byte(changed), 0o700); err != nil {
		s.t.Fatal(err)
	}
}

// refused runs a command that is refused for its telemetry.
func (s *scene) refused(env []string, args ...string) {
	s.t.Helper()
	got := s.run(env, args...)
	if got.Code != 1 || !strings.Contains(got.ErrOut, "telemetry") {
		s.t.Fatalf("%v: exit %d, %q %q", args, got.Code, got.Out, got.ErrOut)
	}
}

func TestLaunchSafetyR2AC5(t *testing.T) {
	t.Run("a success", func(t *testing.T) {
		s := newScene(t)
		s.recordLaunches()
		s.yes(s.A.URL, round.CaptureFull)
		s.lines(endpoint(marked(s.A.URL)), capture(round.CaptureFull), headers)
		env := append([]string{"OTEL_EXPORTER_OTLP_ENDPOINT=" + marked(s.A.URL)}, shellMarks...)
		s.exits(0, env, "agents", "up", "--dry-run")
		s.exits(0, env, "agents", "add", "ttester", "--dry-run")
		s.exits(0, env, "agents", "up")
		s.exits(0, env, "agents", "add", "ttester")
		s.exits(0, env, "telemetry", "status")
		s.record("the body of the record", "the content of the record")
		s.exits(0, env, "telemetry", "export")
		s.exits(0, nil, "telemetry", "export")
		s.exits(0, env, stopArgs...)
		s.closes(env, sent)
		// The markers were in use: a header went to the collector, and the
		// launch requests are among the files that are read.
		sentHeader := false
		for _, request := range s.received() {
			sentHeader = sentHeader || strings.HasPrefix(request.Headers.Get("x-marker"), "HEADERMARK")
		}
		if !holds(s.received(), "the body of the record") || !sentHeader {
			t.Fatal("nothing was sent with the marked header")
		}
		launches, err := os.ReadFile(filepath.Join(s.Fake.State, "launches.jsonl"))
		if err != nil || !strings.HasPrefix(s.Fake.State, s.Fake.Root) || !strings.Contains(string(launches), implementer) {
			t.Fatalf("no launch request to read: %v", err)
		}
		s.clean()
	})

	t.Run("each refusal", func(t *testing.T) {
		s := newScene(t)
		s.lines(headers)
		starts := [][]string{{"agents", "up"}, {"agents", "up", "--dry-run"}, {"agents", "add", "ttester"},
			{"agents", "add", "ttester", "--dry-run"}, {"serve", "--interval", "0.1"}, serveArgs,
			{"telemetry", "export"}, {"telemetry", "daemon", "--foreground", "--interval", "0.1"}}
		refusedAll := func() {
			for _, args := range starts {
				s.refused(shellMarks, args...)
			}
		}
		s.lines(endpoint(marked(s.A.URL)), capture(round.CaptureFull))
		// No yes, a yes that names the marked address, and a yes with words.
		s.plan(round.TelemetryLabel + " off, PLANMARK")
		refusedAll()
		s.plan(round.TelemetryLabel + " on, " + marked(s.A.URL) + ", full")
		refusedAll()
		s.plan(round.TelemetryLabel + " on, " + s.A.URL + ", full, PLANMARK")
		refusedAll()
		// A yes to less, and another collector in the lines.
		s.yes(s.A.URL, round.CaptureMetadata)
		refusedAll()
		s.yes(s.A.URL, round.CaptureFull)
		s.lines(endpoint(marked(s.B.URL)))
		refusedAll()
		// A stored choice that says less, and one that cannot be read.
		s.lines(endpoint(marked(s.A.URL)))
		choice := filepath.Join("state", round.ChoiceDir, round.ChoiceFile)
		content, err := round.StoredParts{Confirmed: &round.Choice{}}.Encode()
		if err != nil {
			t.Fatal(err)
		}
		s.write(choice, string(content))
		s.refused(shellMarks, "telemetry", "export")
		s.refused(shellMarks, "telemetry", "daemon", "--foreground")
		s.write(choice, "{")
		// A preview cannot tell which workers are live: it names the file and
		// exits 0.
		for _, args := range starts {
			if args[len(args)-1] == "--dry-run" {
				s.exits(0, shellMarks, args...)
			} else {
				s.refused(shellMarks, args...)
			}
		}
		if got := s.received(); len(got) != 0 {
			t.Fatalf("%d requests after refusals", len(got))
		}
		s.clean()
	})

	t.Run("the log of a service that is refused", func(t *testing.T) {
		s := newScene(t)
		s.records(s.A.URL, round.CaptureFull)
		s.lines(endpoint(marked(s.A.URL)), headers)
		s.exits(0, shellMarks, serveArgs...)
		s.plan(round.TelemetryLabel + " off, PLANMARK")
		s.record("the body of the record", "the content of the record")
		log := filepath.Join(s.Dir, "state", "serve.log")
		for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) { // clock-bound
			if content, _ := os.ReadFile(log); strings.Contains(string(content), "telemetry not allowed") {
				break
			}
			if time.Now().After(end) {
				t.Fatal("the service did not log a refusal")
			}
		}
		s.exits(0, nil, stopArgs...)
		s.clean()
	})

	t.Run("each warning", func(t *testing.T) {
		for _, warning := range []struct {
			kind  string
			setup func(s *scene)
			env   []string
		}{
			{offered, func(s *scene) {
				s.records(s.A.URL, round.CaptureMetadata)
				s.lines(endpoint(marked(s.A.URL)))
			}, shellMarks},
			{asked, func(s *scene) {
				s.plan(round.TelemetryLabel + " off, PLANMARK")
				s.lines(endpoint(marked(s.A.URL)), capture(round.CaptureFull))
			}, shellMarks},
			{heldBack, func(s *scene) {
				s.records(s.A.URL, round.CaptureFull)
				s.lines(endpoint(marked(s.A.URL)))
				content, err := round.StoredParts{Confirmed: &round.Choice{}}.Encode()
				if err != nil {
					s.t.Fatal(err)
				}
				s.write(filepath.Join("state", round.ChoiceDir, round.ChoiceFile), string(content))
			}, shellMarks},
		} {
			t.Run(warning.kind, func(t *testing.T) {
				s := newScene(t)
				s.lines(headers)
				warning.setup(s)
				s.closes(warning.env, warning.kind)
				s.clean()
			})
		}
	})

	t.Run("an export that fails", func(t *testing.T) {
		closed, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		nothing := "http://" + closed.Addr().String()
		if err := closed.Close(); err != nil {
			t.Fatal(err)
		}
		for _, to := range []string{"a collector that refuses", "a port where nothing listens"} {
			t.Run(to, func(t *testing.T) {
				s := newScene(t)
				address := s.A.URL
				if to == "a collector that refuses" {
					s.A.SetStatuses(400, 400, 400, 400, 400, 400, 400, 400, 400, 400, 400, 400)
				} else {
					address = nothing
				}
				s.yes(address, round.CaptureFull)
				s.lines(endpoint(marked(address)), capture(round.CaptureFull), headers)
				s.record("the body of the record", "the content of the record")
				got := s.close(shellMarks)
				if !strings.Contains(got.ErrOut, "was not all exported") {
					t.Fatalf("close: %q", got.ErrOut)
				}
				s.run(nil, "telemetry", "export", "--final")
				s.run(nil, "telemetry", "status")
				s.clean()
			})
		}
	})
}
