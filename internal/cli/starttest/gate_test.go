package starttest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// TestLaunchSafetyR1AC1: a registered worker cannot start workers.
func TestLaunchSafetyR1AC1(t *testing.T) {
	f := newFactory(t)
	registered := f.register()
	teamBytes, registrations := string(f.read("team.tsv")), string(f.read("state/terminals.json"))

	for _, start := range []struct {
		caller string
		args   []string
	}{
		{implementer, []string{"agents", "add", tester}},
		{implementer, []string{"agents", "add", "tfourth", "--like", implementer}},
		{orchestrator, []string{"agents", "up"}},
	} {
		got := f.run(f.as(registered, start.caller), start.args...)
		if got.code != 1 || got.out != "" || !strings.Contains(got.errOut, "only the assistant starts workers, and you are "+start.caller) {
			t.Fatalf("%v by %s: exit %d, %q %q", start.args, start.caller, got.code, got.out, got.errOut)
		}
		if f.launches() != 0 || string(f.read("team.tsv")) != teamBytes || string(f.read("state/terminals.json")) != registrations {
			t.Fatalf("%v by %s: %d launches, or a file changed", start.args, start.caller, f.launches())
		}
	}

	// Control: the same add by the assistant starts the worker, outside a
	// terminal and in an ordinary one.
	f.ok(nil, "agents", "add", tester)
	f.ok(f.inTerminal(), "agents", "add", "tfourth", "--like", implementer)
	if f.launches() != 2 {
		t.Fatalf("control: %d launches", f.launches())
	}
}

// TestLaunchSafetyR1AC2: a registered worker reads the team and previews a
// start as the assistant does.
func TestLaunchSafetyR1AC2(t *testing.T) {
	f := newFactory(t)
	col, other := telemetrytest.NewCollector(t), telemetrytest.NewCollector(t)
	commands := [][]string{
		{"agents", "list"}, {"agents", "kinds"}, {"agents", "kinds", "--json"},
		{"agents", "up", "--dry-run"}, {"agents", "add", tester, "--dry-run"},
		{"agents", "add", "tfourth", "--like", implementer, "--dry-run"},
	}
	cases := []struct {
		name    string
		prepare func()
		worker  []string // what the worker's environment has beside its launch
	}{
		{"off by default", func() {}, nil},
		{"on, stored from factory.env", func() {
			f.yes(col.URL, "metadata")
			f.store(round.StoredParts{Confirmed: chosen(col.URL, "metadata")})
		}, nil},
		{"the same, and the worker's environment would widen it", func() {
			f.yes(col.URL, "metadata")
			f.store(round.StoredParts{Confirmed: chosen(col.URL, "metadata")})
		}, []string{endpointEnv(other.URL), "FACTORY_OTEL_CAPTURE=full"}},
		{"stored off", func() {
			f.store(round.StoredParts{Confirmed: &round.Choice{Sources: round.ChoiceSources{On: round.SourceDefault}}})
		}, nil},
		{"the plan off after the start", func() {
			f.yes(col.URL, "metadata")
			f.store(round.StoredParts{Confirmed: chosen(col.URL, "metadata")})
			f.answer(round.TelemetryLabel + " off")
		}, nil},
		{"the stored choice unreadable", func() {
			f.yes(col.URL, "metadata")
			f.write("state/telemetry-choice/active.json", "{")
		}, nil},
	}
	for _, c := range cases {
		f.reset()
		registered := f.register()
		c.prepare()
		for _, args := range commands {
			assistant := f.run(f.inTerminal(), args...)
			worker := f.run(append(f.as(registered, implementer), c.worker...), args...)
			if worker != assistant {
				t.Fatalf("%s, %v: the worker got %+v, the assistant %+v", c.name, args, worker, assistant)
			}
		}
	}
	if f.launches() != 0 || len(col.Requests())+len(other.Requests()) != 0 {
		t.Fatalf("%d launches, %d requests", f.launches(), len(col.Requests())+len(other.Requests()))
	}
}

// closeRound closes the round with the command.
func (f *factory) closeRound() {
	f.t.Helper()
	product, err := os.MkdirTemp(f.root, "product-")
	if err != nil {
		f.t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(product, "factory"), 0o700); err != nil {
		f.t.Fatal(err)
	}
	f.ok(nil, "close", "--product", product)
	if !round.Closed(f.dir, nil) {
		f.t.Fatal("close did not close the round")
	}
}

// TestLaunchSafetyR1AC3: agents up and agents add are refused in a closed
// round before any contact with Core.
func TestLaunchSafetyR1AC3(t *testing.T) {
	f := newFactory(t)
	commands := [][]string{
		{"agents", "up"}, {"agents", "add", tester},
		{"agents", "up", "--dry-run"}, {"agents", "add", tester, "--dry-run"},
	}
	refused := func(what, named string) {
		t.Helper()
		for _, args := range commands {
			calls := f.calls("")
			for _, environment := range [][]string{nil, f.inTerminal()} {
				got := f.run(environment, args...)
				if got.code != 1 || got.out != "" || !strings.Contains(got.errOut, "the round is closed: "+named) {
					t.Fatalf("%s, %v: exit %d, %q %q", what, args, got.code, got.out, got.errOut)
				}
			}
			if f.calls("") != calls {
				t.Fatalf("%s, %v: %d calls to Core", what, args, f.calls("")-calls)
			}
		}
	}

	logPath := filepath.Join(f.dir, "board", "events.jsonl")
	opened, openedErr := os.ReadFile(logPath)
	restoreLog := func() {
		t.Helper()
		if openedErr == nil {
			f.write("board/events.jsonl", string(opened))
		} else if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}

	f.closeRound()
	refused("after close", "state/closed")

	// The event alone.
	f.reset()
	log := ""
	if content, err := os.ReadFile(logPath); err == nil {
		log = string(content)
	}
	if !strings.Contains(log, `"round.closed"`) {
		seq := strings.Count(log, "\n")
		if seq == 0 {
			log = `{"seq":1,"at":"2026-01-01T00:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"round","version":"0.10.0"},"text":""}` + "\n"
			seq = 1
		}
		f.write("board/events.jsonl", log+fmt.Sprintf(`{"seq":%d,"at":"2026-01-01T00:00:01.000Z","actor":"assistant","type":"round.closed","item":null,"ref":null,"data":{},"text":""}`, seq+1)+"\n")
	}
	refused("the event alone", "its event log has round.closed")

	// A folder at state/closed closes nothing.
	f.reset()
	restoreLog()
	if err := os.MkdirAll(filepath.Join(f.dir, "state", "closed"), 0o700); err != nil {
		t.Fatal(err)
	}
	f.ok(nil, "agents", "up", "--dry-run")
	f.ok(nil, "agents", "add", tester)

	// An add that looked before close wrote its file finishes.
	f.reset()
	hold := filepath.Join(f.rt.State, "hold.before-run")
	for name, content := range map[string]string{"pause-name": tester, "hold.before-run": ""} {
		if err := os.WriteFile(filepath.Join(f.rt.State, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = os.Remove(hold) })
	add := f.start("agents", "add", tester)
	if !waitFor(func() bool {
		_, err := os.Stat(filepath.Join(f.rt.State, "waiting.before-run"))
		return err == nil
	}) {
		t.Fatalf("the add did not reach its launch: %s", add.output.String())
	}
	f.closeRound()
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	<-add.done
	if code := add.cmd.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("the held add: exit %d, %s", code, add.output.String())
	}
	refused("after the held add", "state/closed")
}

// TestLaunchSafetyR2AC4: the preview of a start shows the telemetry choice, its
// sources and what the operator has to know, and changes nothing.
func TestLaunchSafetyR2AC4(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	yesMetadata := func() { f.answer(yesLine(col.URL, "metadata")) }
	yesFull := func() { f.answer(yesLine(col.URL, "full")) }
	recorded := func(lines ...string) { f.appendEnv(lines...) }
	form := "A yes is the line `- **Telemetry:** on, <collector>, <capture mode>` under `## Goal` of PLAN.md"

	cases := []struct {
		name    string
		prepare func()
		env     []string
		want    []string // lines of the preview that follow the names
		refused string
	}{
		{"off by default", func() {}, nil, []string{
			"telemetry: off, no collector is set (default)",
			"plan: off, the Telemetry line of PLAN.md is not a yes. " + form,
		}, ""},
		{"off by a recorded line", func() {
			f.answer(round.TelemetryLabel + " off")
			recorded(endpointLine(col.URL), `OTEL_SDK_DISABLED="true"`)
		}, nil, []string{"telemetry: off, OTEL_SDK_DISABLED is true (factory.env)", "plan: off"}, ""},
		{"off by a recorded empty endpoint", func() {
			f.answer(round.TelemetryLabel + " off")
			recorded(endpointLine(""))
		}, nil, []string{"telemetry: off, OTEL_EXPORTER_OTLP_ENDPOINT is empty (factory.env)", "plan: off"}, ""},
		{"an empty endpoint from the environment", func() {
			yesMetadata()
			recorded(endpointLine(col.URL))
		}, []string{endpointEnv("")}, []string{
			"telemetry: off, OTEL_EXPORTER_OTLP_ENDPOINT is empty (environment)",
			"plan: on, " + col.URL + ", metadata",
			"less than the plan: OTEL_EXPORTER_OTLP_ENDPOINT is empty (environment)",
		}, ""},
		{"a recorded collector with metadata", func() {
			yesMetadata()
			recorded(endpointLine(col.URL))
		}, nil, []string{
			"telemetry: on (factory.env), collector " + col.URL + " (factory.env), capture metadata (default)",
			"plan: on, " + col.URL + ", metadata",
		}, ""},
		{"a recorded collector with full capture", func() {
			yesFull()
			recorded(endpointLine(col.URL), captureLine("full"))
		}, nil, []string{
			"telemetry: on (factory.env), collector " + col.URL + " (factory.env), capture full (factory.env)",
			"plan: on, " + col.URL + ", full",
		}, ""},
		{"a yes without its line", yesMetadata, nil, []string{
			"telemetry: off, no collector is set (default)",
			"plan: on, " + col.URL + ", metadata",
			`less than the plan: factory.env has no line OTEL_EXPORTER_OTLP_ENDPOINT="` + col.URL + `"`,
		}, ""},
		{"a yes to full without the capture line", func() {
			yesFull()
			recorded(endpointLine(col.URL))
		}, nil, []string{
			"telemetry: on (factory.env), collector " + col.URL + " (factory.env), capture metadata (default)",
			"plan: on, " + col.URL + ", full",
			`less than the plan: factory.env has no line FACTORY_OTEL_CAPTURE="full"`,
		}, ""},
		{"full narrowed by the environment", func() {
			yesFull()
			recorded(endpointLine(col.URL), captureLine("full"))
		}, []string{"FACTORY_OTEL_CAPTURE=metadata"}, []string{
			"telemetry: on (factory.env), collector " + col.URL + " (factory.env), capture metadata (environment)",
			"plan: on, " + col.URL + ", full",
			"less than the plan: FACTORY_OTEL_CAPTURE is not full (environment)",
		}, ""},
		{"another choice stored", func() {
			f.store(round.StoredParts{Confirmed: chosen(col.URL, "metadata")})
		}, nil, []string{
			"telemetry: off, no collector is set (default)",
			"plan: off, the Telemetry line of PLAN.md is not a yes. " + form,
			"stored choice: on, " + col.URL + ", metadata; a live start is refused while a worker or the service runs",
		}, ""},
		{"a stored choice that cannot be read", func() {
			f.answer(round.TelemetryLabel + " off")
			f.write("state/telemetry-choice/active.json", "{")
		}, nil, []string{
			"telemetry: off, no collector is set (default)",
			"plan: off",
			"stored choice: state/telemetry-choice/active.json cannot be read, ",
		}, ""},
		{"a tentative choice takes full away", func() {
			yesFull()
			recorded(endpointLine(col.URL), captureLine("full"))
			f.store(round.StoredParts{Confirmed: chosen(col.URL, "full"),
				Tentative: &round.TentativeChoice{Choice: *chosen(col.URL, "metadata"), File: ".start-1-x"}})
		}, nil, []string{
			"telemetry: on (factory.env), collector " + col.URL + " (factory.env), capture full (factory.env)",
			"plan: on, " + col.URL + ", full",
			"a start that has not succeeded takes away: the full capture mode",
		}, ""},
		{"a limit takes telemetry away", func() {
			yesFull()
			recorded(endpointLine(col.URL), captureLine("full"))
			f.store(round.StoredParts{Confirmed: chosen(col.URL, "full"), Limit: &round.Choice{}})
		}, nil, []string{
			"telemetry: on (factory.env), collector " + col.URL + " (factory.env), capture full (factory.env)",
			"plan: on, " + col.URL + ", full",
			"a start that has not succeeded takes away: telemetry to " + col.URL,
		}, ""},
		{"on without a yes", func() {}, []string{endpointEnv(col.URL)}, nil, "telemetry not allowed: "},
	}

	for _, c := range cases {
		f.reset()
		c.prepare()
		for _, args := range [][]string{{"agents", "up", "--dry-run"}, {"agents", "add", tester, "--dry-run"}} {
			before := f.bytes()
			got := f.run(c.env, args...)
			what := fmt.Sprintf("%s, %v", c.name, args)
			if c.refused != "" {
				if got.code != 1 || got.out != "" || !strings.Contains(got.errOut, c.refused) {
					t.Fatalf("%s: exit %d, %q %q", what, got.code, got.out, got.errOut)
				}
			} else {
				if got.code != 0 || got.errOut != "" {
					t.Fatalf("%s: exit %d, %q %q", what, got.code, got.out, got.errOut)
				}
				_, after, found := strings.Cut(got.out, "names: not checked (offline preview)\n")
				lines := strings.Split(strings.TrimSuffix(after, "\n"), "\n")
				if !found || len(lines) != len(c.want) {
					t.Fatalf("%s: preview\n%s\nwant %d lines", what, got.out, len(c.want))
				}
				for i, want := range c.want {
					if !strings.HasPrefix(lines[i], want) {
						t.Fatalf("%s: line %d is %q, want %q", what, i, lines[i], want)
					}
				}
			}
			if f.bytes() != before {
				t.Fatalf("%s: the preview wrote", what)
			}
		}
		if len(col.Requests()) != 0 || f.calls("") != 0 {
			t.Fatalf("%s: %d requests, %d calls", c.name, len(col.Requests()), f.calls(""))
		}
	}
}
