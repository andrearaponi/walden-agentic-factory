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

// succeeds runs the control of a refusal: agents up starts the team and its
// service, which the test then stops.
func (f *factory) succeeds(what string, extra []string) {
	f.t.Helper()
	launches := f.launches()
	got := f.run(extra, "agents", "up")
	if got.code != 0 || f.launches() != launches+2 || !f.exists("state/serve.lock") {
		f.t.Fatalf("%s: exit %d, %d launches, %q %q", what, got.code, f.launches()-launches, got.out, got.errOut)
	}
	f.stop()
}

// TestLaunchSafetyR3AC1: a choice that widens the recorded settings starts
// nothing, and every setting in conflict is named.
func TestLaunchSafetyR3AC1(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	const other = "http://127.0.0.1:1"
	cases := []struct {
		name    string
		capture string // of the yes, which is for the choice of the start
		lines   []string
		env     []string
		named   string
		fixed   []string // the lines that let the same start through
	}{
		{"recorded disabled", "metadata", []string{endpointLine(col.URL), `OTEL_SDK_DISABLED="true"`},
			[]string{"OTEL_SDK_DISABLED=false"}, "factory.env records OTEL_SDK_DISABLED as true",
			[]string{endpointLine(col.URL), `OTEL_SDK_DISABLED="false"`}},
		{"recorded empty endpoint", "metadata", []string{endpointLine("")},
			[]string{endpointEnv(col.URL)}, "factory.env records an empty OTEL_EXPORTER_OTLP_ENDPOINT",
			[]string{endpointLine(col.URL)}},
		{"another recorded collector", "metadata", []string{endpointLine(other)},
			[]string{endpointEnv(col.URL)}, "factory.env records another collector than " + col.URL,
			[]string{endpointLine(col.URL)}},
		{"recorded metadata against full", "full", []string{endpointLine(col.URL), captureLine("metadata")},
			[]string{"FACTORY_OTEL_CAPTURE=full"}, "factory.env records metadata in FACTORY_OTEL_CAPTURE, not full",
			[]string{endpointLine(col.URL), captureLine("full")}},
		{"the empty line below the collector", "metadata", []string{endpointLine(col.URL), endpointLine("")},
			[]string{endpointEnv(col.URL)}, "factory.env records an empty OTEL_EXPORTER_OTLP_ENDPOINT",
			// The lower line is the recorded value.
			[]string{endpointLine(""), endpointLine(col.URL)}},
	}
	for _, c := range cases {
		f.reset()
		f.yes(col.URL, c.capture)
		f.write("factory.env", string(f.env))
		f.appendEnv(c.lines...)
		before := len(col.Requests())
		for _, args := range starts() {
			f.refused(c.name, c.env, args, "telemetry not allowed: ", c.named)
		}
		if len(col.Requests()) != before {
			t.Fatalf("%s: %d requests", c.name, len(col.Requests())-before)
		}
		f.write("factory.env", string(f.env))
		f.appendEnv(c.fixed...)
		f.succeeds(c.name+", control", c.env)
	}
}

// TestLaunchSafetyR3AC2: a start with telemetry on needs the line that records
// its collector, and with full capture the line of the capture mode.
func TestLaunchSafetyR3AC2(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	noEndpoint := `factory.env has no line OTEL_EXPORTER_OTLP_ENDPOINT="` + col.URL + `"`
	noCapture := `factory.env has no line FACTORY_OTEL_CAPTURE="full"`
	cases := []struct {
		name  string
		yes   string
		lines []string
		env   []string
		named string
	}{
		{"no line, metadata", "metadata", nil, []string{endpointEnv(col.URL)}, noEndpoint},
		{"no line, full", "full", nil, []string{endpointEnv(col.URL), "FACTORY_OTEL_CAPTURE=full"}, noEndpoint},
		{"only the capture mode", "full", []string{captureLine("full")}, []string{endpointEnv(col.URL)}, noEndpoint},
		{"only the disable setting", "metadata", []string{`OTEL_SDK_DISABLED="false"`}, []string{endpointEnv(col.URL)}, noEndpoint},
		{"only the service name", "metadata", []string{`OTEL_SERVICE_NAME="round"`}, []string{endpointEnv(col.URL)}, noEndpoint},
		{"only the endpoint, full from the environment", "full", []string{endpointLine(col.URL)}, []string{"FACTORY_OTEL_CAPTURE=full"}, noCapture},
	}
	for _, c := range cases {
		f.reset()
		f.answer(yesLine(col.URL, c.yes))
		f.appendEnv(c.lines...)
		before := len(col.Requests())
		for _, args := range starts() {
			f.refused(c.name, c.env, args, "telemetry not allowed: ", c.named)
		}
		if len(col.Requests()) != before {
			t.Fatalf("%s: %d requests", c.name, len(col.Requests())-before)
		}
		f.write("factory.env", string(f.env))
		f.yes(col.URL, c.yes)
		f.succeeds(c.name+", control", c.env)
	}
}

// The damages to a yes of one plan, each a way to lose it.
func damages(f *factory, collector string) map[string]func() {
	yes := yesLine(collector, "full")
	answer := func(line string) func() { return func() { f.answer(line) } }
	plan := func(edit func(string) string) func() {
		return func() { f.write("PLAN.md", edit(f.planWith(yes))) }
	}
	without := func() string { return f.planWith("") }
	template := ""
	for _, line := range strings.Split(string(f.plan), "\n") {
		if strings.HasPrefix(line, round.TelemetryLabel) {
			template = line
		}
	}
	translated := func(text string) string { return strings.Replace(text, "\n## Goal\n", "\n## Obiettivo\n", 1) }
	removed := func(text string) string { return strings.Replace(text, "\n## Goal\n", "\n", 1) }

	all := map[string]func(){
		"the line deleted":                  answer(""),
		"the label misspelt":                answer("- **Telemetery:** on, " + collector + ", full"),
		"colon after the bold":              answer("- **Telemetry**: off."),
		"no bold":                           answer("- Telemetry: off."),
		"an asterisk for the item":          answer("* **Telemetry:** off."),
		"the label translated":              answer("- **Telemetria:** spenta."),
		"the untouched line":                func() {},
		"a yes without its mode":            answer(round.TelemetryLabel + " on, " + collector),
		"a yes to another port":             answer(yesLine("http://127.0.0.1:1", "full")),
		"a yes to metadata":                 answer(yesLine(collector, "metadata")),
		"a yes followed by other words":     answer(yes + ", if it can"),
		"two yes lines":                     answer(yes + "\n" + yes),
		"a yes and an off":                  answer(yes + "\n" + round.TelemetryLabel + " off"),
		"the placeholder with one word new": answer(strings.Replace(template, "operator", "person", 1)),
		"the plan deleted": func() {
			if err := os.Remove(filepath.Join(f.dir, "PLAN.md")); err != nil {
				f.t.Fatal(err)
			}
		},
		"the plan emptied": func() { f.write("PLAN.md", "") },
		"the plan a folder": func() {
			if err := os.Remove(filepath.Join(f.dir, "PLAN.md")); err != nil {
				f.t.Fatal(err)
			}
			f.write("PLAN.md/inside", "")
		},
		"no line, Goal translated": func() { f.write("PLAN.md", translated(without())) },
		"no line, no Goal":         func() { f.write("PLAN.md", removed(without())) },
		"Goal translated":          plan(translated),
		"no Goal":                  plan(removed),
		"under a heading of its own": plan(func(text string) string {
			return strings.Replace(text, yes, "\n## Telemetry\n\n"+yes, 1)
		}),
		"inside a comment": plan(func(text string) string { return strings.Replace(text, yes, "<!--\n"+yes+"\n-->", 1) }),
		"inside a fence":   plan(func(text string) string { return strings.Replace(text, yes, "```\n"+yes+"\n```", 1) }),
		"below an open comment": plan(func(text string) string {
			return strings.Replace(text, "\n## Goal\n", "\n<!--\n## Goal\n", 1)
		}),
		"below an open fence": plan(func(text string) string {
			return strings.Replace(text, "\n## Goal\n", "\n```\n## Goal\n", 1)
		}),
		"a second line elsewhere": plan(func(text string) string { return text + "\n## Notes\n\n" + round.TelemetryLabel + " off\n" }),
	}
	if template == "" || strings.Replace(template, "operator", "person", 1) == template {
		f.t.Fatal("the template line is not as the damages expect")
	}
	for _, word := range []string{"off.", "none.", "no.", "spenta.", "to be asked.", "on hold.", "on"} {
		all["the answer "+word] = answer(round.TelemetryLabel + " " + word)
	}
	return all
}

// TestLaunchSafetyR3AC6: a start with telemetry on needs a yes of the plan, and
// every damage to the yes takes it away.
func TestLaunchSafetyR3AC6(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	both := []string{endpointLine(col.URL), captureLine("full")}
	shell := []string{endpointEnv(col.URL), "FACTORY_OTEL_CAPTURE=full"}
	named := []string{"telemetry not allowed: ", "PLAN.md",
		"A yes is the line `- **Telemetry:** on, <collector>, <capture mode>` under `## Goal` of PLAN.md"}

	serves := func(what string, extra []string) {
		t.Helper()
		before := len(col.Requests())
		f.ok(extra, detached...)
		if !waitFor(func() bool { return len(col.Requests()) > before }) {
			t.Fatalf("%s: no request", what)
		}
		f.stop()
	}

	f.yes(col.URL, "full")
	serves("control", nil)
	// The yes counts under a third heading of Goal, and below a comment and a
	// fence that are closed.
	for name, above := range map[string]string{"under a third heading": "### Answers", "below closed marks": "<!-- a note -->\n```\ncode\n```"} {
		f.reset()
		f.appendEnv(both...)
		f.answer(above + "\n" + yesLine(col.URL, "full"))
		serves(name, nil)
	}

	for name, damage := range damages(f, col.URL) {
		for _, attempt := range []struct {
			lines []string
			env   []string
		}{{both, nil}, {nil, shell}} {
			f.reset()
			f.appendEnv(attempt.lines...)
			damage()
			before := len(col.Requests())
			f.refused(name, attempt.env, detached, named...)
			if len(col.Requests()) != before {
				t.Fatalf("%s: %d requests", name, len(col.Requests())-before)
			}
		}
	}

	// The same in the start of a team and in the previews.
	all := damages(f, col.URL)
	for _, name := range []string{"the untouched line", "the line deleted", "the answer off.", "the answer on hold."} {
		f.reset()
		f.appendEnv(both...)
		all[name]()
		for _, args := range starts() {
			f.refused(name, nil, args, named...)
		}
	}
	f.reset()
	f.appendEnv(endpointLine(col.URL))
	f.refused("the untouched line, metadata from the shell", []string{"FACTORY_OTEL_CAPTURE=metadata"}, detached, named...)

	// A folder built by hand, whose plan is only a title.
	for _, lines := range [][]string{both, nil} {
		f.reset()
		f.appendEnv(lines...)
		f.write("PLAN.md", "# Plan\n")
		f.refused("a plan of a title", shell, detached, named...)
	}

	// With telemetry off, a plan without a yes refuses nothing.
	for _, name := range []string{"the untouched line", "the answer off.", "the line deleted"} {
		f.reset()
		damages(f, col.URL)[name]()
		f.succeeds(name+", telemetry off", nil)
	}
}

// TestLaunchSafetyR3AC7: init copies no yes into another round, and the lines
// that it copies are not enough.
func TestLaunchSafetyR3AC7(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	first := f.dir
	f.yes(col.URL, "full")
	firstPlan := string(f.read("PLAN.md"))

	headings := []struct{ name, heading string }{
		{"as in the template", "## Goal"},
		{"translated", "## Obiettivo"},
		{"removed", ""},
		{"Goal of the round", "## Goal of the round"},
		{"translated and taken", "## Obiettivo"},
	}
	for i, h := range headings {
		f.back(first)
		plan := strings.Replace(firstPlan, "\n## Goal\n", "\n"+h.heading+"\n", 1)
		f.write("PLAN.md", plan)
		product := filepath.Join(f.root, fmt.Sprintf("product%d", i))
		f.initCommand("--new-product", product, "--from", first, "--skill", f.repo)
		if h.name == "translated and taken" {
			f.initCommand("--take", "PLAN.md", "--update", "--from", first, "--product", product, "--skill", f.repo)
		}

		f.at(f.newRound(fmt.Sprintf("next%d", i), "--product", product, "--skill", f.repo))
		for _, line := range []string{endpointLine(col.URL), captureLine("full")} {
			if !strings.Contains(string(f.read("factory.env")), line+"\n") {
				t.Fatalf("%s: factory.env of the new round has no line %s", h.name, line)
			}
		}
		before := len(col.Requests())
		for _, args := range [][]string{{"agents", "up"}, detached} {
			f.refused(h.name, nil, args, "telemetry not allowed: ", "Telemetry line", "`## Goal`")
		}
		if len(col.Requests()) != before {
			t.Fatalf("%s: %d requests", h.name, len(col.Requests())-before)
		}

		// With the yes of this round the same starts succeed.
		f.write("PLAN.md", "# Plan\n\n## Goal\n\n"+yesLine(col.URL, "full")+"\n")
		f.ok(nil, "agents", "up")
		f.stop()
		f.ok(nil, detached...)
		if !waitFor(func() bool { return len(col.Requests()) > before }) {
			t.Fatalf("%s: no request after the yes", h.name)
		}
		f.stop()
		f.seed()
	}
}
