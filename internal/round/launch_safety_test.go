package round

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	collectorA = "http://127.0.0.1:4318"
	collectorB = "http://127.0.0.1:4319"
)

var (
	choiceOff   = Choice{}
	choiceMetaA = Choice{On: true, Collector: collectorA, Capture: "metadata"}
	choiceFullA = Choice{On: true, Collector: collectorA, Capture: "full"}
	choiceMetaB = Choice{On: true, Collector: collectorB, Capture: "metadata"}
)

func TestLaunchSafetyRule(t *testing.T) {
	yesMeta := PlanAnswer{Yes: true, Collector: collectorA, Capture: "metadata"}
	yesFull := PlanAnswer{Yes: true, Collector: collectorA, Capture: "full"}
	noAnswer := PlanAnswer{Cause: "PLAN.md has no Telemetry line"}
	lineA := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": collectorA}
	linesFullA := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": collectorA, "FACTORY_OTEL_CAPTURE": "full"}

	never := Active{}
	damaged := Active{State: ChoiceUnreadable, Cause: "it is damaged"}
	stored := func(p StoredParts) Active { return Active{State: ChoiceStored, Parts: p} }
	ptr := func(c Choice) *Choice { return &c }
	confirmed := func(c Choice) Active { return stored(StoredParts{Confirmed: ptr(c)}) }
	tentative := func(c Choice) *TentativeChoice { return &TentativeChoice{Choice: c, File: ".start-1-a"} }

	const (
		plan    = RecordPlanLine
		endLine = RecordEndpointLine
		capLine = RecordCaptureLine
		offLine = RecordDisabledLine
		active  = RecordActiveChoice
		file    = RecordChoiceFile
	)

	tests := []struct {
		name      string
		choice    Choice
		plan      PlanAnswer
		recorded  map[string]string
		active    Active
		doubt     bool
		supported bool
		exceeds   bool
		refusal   []string
	}{
		{"off needs nothing", choiceOff, noAnswer, nil, never, false, true, false, nil},
		{"off beside any stored choice", choiceOff, noAnswer, nil, confirmed(choiceFullA), true, true, false, nil},
		{"off beside a damaged choice", choiceOff, noAnswer, nil, damaged, false, true, true, []string{file}},

		{"yes and line", choiceMetaA, yesMeta, lineA, never, false, true, false, nil},
		{"full with both lines", choiceFullA, yesFull, linesFullA, never, false, true, false, nil},
		{"metadata under a yes to full", choiceMetaA, yesFull, linesFullA, never, false, true, false, nil},
		{"no answer", choiceMetaA, noAnswer, lineA, never, false, false, false, []string{plan}},
		{"yes to another collector", choiceMetaB, yesMeta, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": collectorB}, never, false, false, false, []string{plan}},
		{"yes to metadata, full asked", choiceFullA, yesMeta, linesFullA, never, false, false, false, []string{plan}},
		{"no line", choiceMetaA, yesMeta, nil, never, false, false, false, []string{endLine}},
		{"empty line", choiceMetaA, yesMeta, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": ""}, never, false, false, false, []string{endLine}},
		{"another line", choiceMetaA, yesMeta, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": collectorB}, never, false, false, false, []string{endLine}},
		{"line with credentials and query", choiceMetaA, yesMeta, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://u:p@127.0.0.1:4318?k=v"}, never, false, true, false, nil},
		{"full without its line", choiceFullA, yesFull, lineA, never, false, false, false, []string{capLine}},
		{"full against recorded metadata", choiceFullA, yesFull, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": collectorA, "FACTORY_OTEL_CAPTURE": "metadata"}, never, false, false, false, []string{capLine}},
		{"disabled line", choiceMetaA, yesMeta, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": collectorA, "OTEL_SDK_DISABLED": " TRUE "}, never, false, false, false, []string{offLine}},
		{"nothing recorded at all", choiceFullA, noAnswer, nil, never, false, false, false, []string{plan, endLine, capLine}},

		{"confirmed same", choiceMetaA, yesMeta, lineA, confirmed(choiceMetaA), false, true, false, nil},
		{"confirmed wider", choiceMetaA, yesFull, linesFullA, confirmed(choiceFullA), false, true, false, nil},
		{"confirmed narrower", choiceFullA, yesFull, linesFullA, confirmed(choiceMetaA), false, true, true, []string{active}},
		{"confirmed off", choiceMetaA, yesMeta, lineA, confirmed(choiceOff), false, true, true, []string{active}},
		{"confirmed another collector", choiceMetaA, yesMeta, lineA, confirmed(choiceMetaB), false, true, true, []string{active}},
		{"nothing confirmed", choiceFullA, yesFull, linesFullA, stored(StoredParts{}), false, true, false, nil},
		{"limit narrower", choiceFullA, yesFull, linesFullA, stored(StoredParts{Confirmed: ptr(choiceFullA), Limit: ptr(choiceMetaA)}), false, true, true, []string{active}},
		{"limit with nothing confirmed", choiceMetaA, yesMeta, lineA, stored(StoredParts{Limit: ptr(choiceOff)}), false, true, true, []string{active}},
		{"tentative narrower", choiceFullA, yesFull, linesFullA, stored(StoredParts{Confirmed: ptr(choiceFullA), Tentative: tentative(choiceMetaA)}), false, true, true, []string{active}},
		{"tentative wider adds nothing", choiceFullA, yesFull, linesFullA, stored(StoredParts{Confirmed: ptr(choiceMetaA), Tentative: tentative(choiceFullA)}), false, true, true, []string{active}},
		{"tentative alone, same", choiceMetaA, yesMeta, lineA, stored(StoredParts{Tentative: tentative(choiceMetaA)}), false, true, false, nil},

		{"before without doubt", choiceFullA, yesFull, linesFullA, stored(StoredParts{Confirmed: ptr(choiceFullA), Before: &BeforeParts{Confirmed: ptr(choiceMetaA)}}), false, true, false, nil},
		{"before with doubt", choiceFullA, yesFull, linesFullA, stored(StoredParts{Confirmed: ptr(choiceFullA), Before: &BeforeParts{Confirmed: ptr(choiceMetaA)}}), true, true, true, []string{active}},
		{"limit that stood before, with doubt", choiceFullA, yesFull, linesFullA, stored(StoredParts{Confirmed: ptr(choiceFullA), Before: &BeforeParts{Confirmed: ptr(choiceFullA), Limit: ptr(choiceMetaA)}}), true, true, true, []string{active}},
		{"doubt with nothing before", choiceFullA, yesFull, linesFullA, stored(StoredParts{Confirmed: ptr(choiceFullA), Before: &BeforeParts{}}), true, true, false, nil},
		{"all parts, within the least", choiceMetaA, yesFull, linesFullA, stored(StoredParts{Confirmed: ptr(choiceFullA), Before: &BeforeParts{Confirmed: ptr(choiceFullA), Limit: ptr(choiceFullA)}, Limit: ptr(choiceMetaA), Tentative: tentative(choiceFullA)}), true, true, false, nil},
		{"all parts, beyond one", choiceFullA, yesFull, linesFullA, stored(StoredParts{Confirmed: ptr(choiceFullA), Before: &BeforeParts{Confirmed: ptr(choiceFullA), Limit: ptr(choiceFullA)}, Limit: ptr(choiceMetaA), Tentative: tentative(choiceFullA)}), false, true, true, []string{active}},

		{"damaged choice", choiceMetaA, yesMeta, lineA, damaged, false, true, true, []string{file}},
		{"damaged choice and no answer", choiceMetaA, noAnswer, lineA, damaged, false, false, true, []string{plan, file}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			records := Records{Plan: tt.plan, Recorded: tt.recorded, Active: tt.active, LogDoubt: tt.doubt}
			if got := records.Supported(tt.choice); got != tt.supported {
				t.Errorf("Supported = %v, want %v", got, tt.supported)
			}
			if got := records.Exceeds(tt.choice); got != tt.exceeds {
				t.Errorf("Exceeds = %v, want %v", got, tt.exceeds)
			}
			refusal := records.MaySend(tt.choice)
			if refusal == nil {
				if tt.refusal != nil {
					t.Fatalf("MaySend = nil, want records %v", tt.refusal)
				}
				return
			}
			if !reflect.DeepEqual(refusal.Records, tt.refusal) {
				t.Errorf("MaySend records = %v, want %v", refusal.Records, tt.refusal)
			}
			text := refusal.Error()
			if strings.Contains(text, "\n") || !strings.Contains(text, "- **Telemetry:** on, <collector>, <capture mode>") || !strings.Contains(text, "## Goal") {
				t.Errorf("refusal text is not one line with the form of a yes and its section: %q", text)
			}
		})
	}

	fromShell := Choice{On: true, Collector: collectorA, Capture: "full", Sources: ChoiceSources{On: SourceEnvironment, Collector: SourceEnvironment, Capture: SourceEnvironment}}
	fromFile := Choice{On: true, Collector: collectorA, Capture: "full", Sources: ChoiceSources{On: SourceFile, Collector: SourceFile, Capture: SourceFile}}
	if !fromShell.Same(fromFile) || fromShell.Widens(fromFile) || fromFile.Widens(fromShell) {
		t.Error("two choices that differ only in the source of their settings must be the same")
	}
	if choiceFullA.Same(choiceMetaA) || choiceMetaA.Same(choiceMetaB) || choiceMetaA.Same(choiceOff) {
		t.Error("different choices are reported as the same")
	}
	for _, pair := range []struct{ a, b, want Choice }{
		{choiceFullA, choiceMetaA, choiceMetaA},
		{choiceMetaA, choiceFullA, choiceMetaA},
		{choiceMetaA, choiceOff, choiceOff},
		{choiceFullA, choiceMetaB, choiceOff},
		{choiceFullA, choiceFullA, choiceFullA},
	} {
		if got := Lesser(pair.a, pair.b); !got.Same(pair.want) {
			t.Errorf("Lesser(%s, %s) = %s, want %s", pair.a.Text(), pair.b.Text(), got.Text(), pair.want.Text())
		}
	}
	for endpoint, want := range map[string]string{
		"http://user:SECRET@127.0.0.1:4318/v?token=SECRET#f": "http://127.0.0.1:4318/v",
		" http://127.0.0.1:4318 ":                            "http://127.0.0.1:4318",
		"user:SECRET@127.0.0.1:4318":                         "(an address that cannot be read)",
		"http://user:SE?CRET@host":                           "(an address that cannot be read)",
		"not an address":                                     "not an address",
	} {
		if got := CollectorOf(endpoint); got != want {
			t.Errorf("CollectorOf(%q) = %q, want %q", endpoint, got, want)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLaunchSafetyRecords(t *testing.T) {
	ptr := func(c Choice) *Choice { return &c }
	parts := StoredParts{
		Confirmed: ptr(choiceFullA),
		Before:    &BeforeParts{Confirmed: ptr(choiceMetaA), Limit: ptr(choiceOff)},
		Limit:     ptr(choiceMetaA),
		Tentative: &TentativeChoice{Choice: choiceMetaB, File: ".start-7-x", Launches: []string{"l1"}, ServicePID: 7},
	}
	valid, err := parts.Encode()
	if err != nil {
		t.Fatal(err)
	}
	activePath := func(dir string) string { return filepath.Join(dir, "state", "telemetry-choice", "active.json") }
	newRound := func(t *testing.T) string {
		return makeFolder(t, "wf-orch\torchestrator\n")
	}

	t.Run("states on disk", func(t *testing.T) {
		dir := newRound(t)
		if got := ReadActiveChoice(dir); got.State != ChoiceNeverStored {
			t.Fatalf("no folder: %+v", got)
		}
		if err := os.RemoveAll(filepath.Join(dir, "state")); err != nil {
			t.Fatal(err)
		}
		if got := ReadActiveChoice(dir); got.State != ChoiceNeverStored {
			t.Fatalf("no state folder: %+v", got)
		}

		writeFile(t, activePath(dir), string(valid))
		got := ReadActiveChoice(dir)
		if got.State != ChoiceStored || !reflect.DeepEqual(got.Parts, parts) {
			t.Fatalf("valid file: %+v", got)
		}
		writeFile(t, activePath(dir), `{"version":1}`)
		if got := ReadActiveChoice(dir); got.State != ChoiceStored || got.Parts.Confirmed != nil {
			t.Fatalf("nothing confirmed: %+v", got)
		}

		unreadable := func(name string, make func(dir string)) {
			t.Helper()
			dir := newRound(t)
			make(dir)
			if got := ReadActiveChoice(dir); got.State != ChoiceUnreadable || got.Cause == "" || strings.Contains(got.Cause, dir) {
				t.Errorf("%s: %+v, want unreadable with a cause without the folder", name, got)
			}
		}
		content := func(text string) func(string) {
			return func(dir string) { writeFile(t, activePath(dir), text) }
		}
		for n := 0; n < len(valid); n++ {
			unreadable("shorter piece "+string(valid[:n]), content(string(valid[:n])))
		}
		for name, text := range map[string]string{
			"damaged":                 `{"version":1,}`,
			"not an object":           `[1]`,
			"null":                    `null`,
			"unknown version":         `{"version":2}`,
			"no version":              `{}`,
			"unknown field":           `{"version":1,"wider":true}`,
			"unknown field in choice": `{"version":1,"confirmed":{"on":false,"sources":{},"x":1}}`,
			"text after the object":   string(valid) + "x",
			"second object":           string(valid) + `{"version":1}`,
			"on without collector":    `{"version":1,"confirmed":{"on":true,"capture":"full","sources":{}}}`,
			"unknown capture":         `{"version":1,"confirmed":{"on":true,"collector":"http://h","capture":"all","sources":{}}}`,
			"collector with a secret": `{"version":1,"confirmed":{"on":true,"collector":"http://u:p@h","capture":"full","sources":{}}}`,
			"off with a collector":    `{"version":1,"limit":{"on":false,"collector":"http://h","sources":{}}}`,
			"unknown source":          `{"version":1,"confirmed":{"on":false,"sources":{"on":"guess"}}}`,
			"tentative without start": `{"version":1,"tentative":{"choice":{"on":false,"sources":{}},"file":""}}`,
		} {
			unreadable(name, content(text))
		}
		unreadable("folder without file", func(dir string) {
			if err := os.MkdirAll(filepath.Dir(activePath(dir)), 0o755); err != nil {
				t.Fatal(err)
			}
		})
		unreadable("file is a folder", func(dir string) {
			if err := os.MkdirAll(activePath(dir), 0o755); err != nil {
				t.Fatal(err)
			}
		})
		unreadable("folder is a file", func(dir string) {
			writeFile(t, filepath.Join(dir, "state", "telemetry-choice"), string(valid))
		})
		unreadable("state is a file", func(dir string) {
			if err := os.RemoveAll(filepath.Join(dir, "state")); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(dir, "state"), "x")
		})
		unreadable("dangling folder link", func(dir string) {
			if err := os.Symlink(filepath.Join(dir, "gone"), filepath.Join(dir, "state", "telemetry-choice")); err != nil {
				t.Fatal(err)
			}
		})
		if os.Geteuid() == 0 {
			t.Log("not run as root: a file without permission to read it")
		} else {
			unreadable("no permission", func(dir string) {
				writeFile(t, activePath(dir), string(valid))
				if err := os.Chmod(activePath(dir), 0); err != nil {
					t.Fatal(err)
				}
			})
		}
	})

	t.Run("plan and recorded lines", func(t *testing.T) {
		dir := newRound(t)
		writeFile(t, filepath.Join(dir, "PLAN.md"), "# R\n\n## Goal\n\n- **Telemetry:** on, "+collectorA+", full\n")
		writeFile(t, filepath.Join(dir, "factory.env"), strings.Join([]string{
			`# OTEL_EXPORTER_OTLP_HEADERS="x=1"`,
			`OTEL_EXPORTER_OTLP_ENDPOINT="` + collectorB + `"`,
			`  OTEL_EXPORTER_OTLP_ENDPOINT="` + collectorA + `"`,
			`OTEL_SDK_DISABLED=`,
			`ROUND="r"`,
		}, "\n"))
		folder, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		got := folder.Records(false)
		want := PlanAnswer{Yes: true, Collector: collectorA, Capture: "full"}
		if got.Plan != want {
			t.Errorf("plan = %+v, want %+v", got.Plan, want)
		}
		lines := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": collectorA, "OTEL_SDK_DISABLED": ""}
		if !reflect.DeepEqual(got.Recorded, lines) {
			t.Errorf("recorded = %v, want %v", got.Recorded, lines)
		}
		if err := os.Remove(filepath.Join(dir, "PLAN.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(dir, "PLAN.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := folder.Records(false); got.Plan.Yes {
			t.Errorf("a folder at PLAN.md reads as a yes")
		}
	})

	t.Run("the log", func(t *testing.T) {
		closedLog := makeEventLine(t, 1, "2026-12-09T10:00:00.000Z", "factory", "log.opened", nil,
			map[string]any{"format": 1, "round": "r", "version": "0.5.0"}, "") + "\n" +
			makeEventLine(t, 2, "2026-12-09T10:01:00.000Z", "assistant", "round.closed", nil, map[string]any{}, "") + "\n"
		openLog := makeEventLine(t, 1, "2026-12-09T10:00:00.000Z", "factory", "log.opened", nil,
			map[string]any{"format": 1, "round": "r", "version": "0.5.0"}, "") + "\n"
		logPath := func(dir string) string { return filepath.Join(dir, "board", "events.jsonl") }
		doubt := func(t *testing.T, p *StoredParts, forStart bool, setLog func(dir string)) bool {
			t.Helper()
			dir := newRound(t)
			if p != nil {
				content, err := p.Encode()
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, activePath(dir), string(content))
			}
			setLog(dir)
			folder, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			return folder.Records(forStart).LogDoubt
		}
		unreadableLog := func(dir string) {
			if err := os.MkdirAll(logPath(dir), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		text := func(content string) func(string) {
			return func(dir string) { writeFile(t, logPath(dir), content) }
		}

		matters := &StoredParts{Confirmed: ptr(choiceFullA), Before: &BeforeParts{Confirmed: ptr(choiceMetaA)}}
		for name, log := range map[string]func(string){"closed": text(closedLog), "unreadable": unreadableLog, "damaged": text("{x\n")} {
			if !doubt(t, matters, false, log) {
				t.Errorf("%s log: no doubt", name)
			}
		}
		if doubt(t, matters, false, text(openLog)) {
			t.Error("an open log leaves a doubt")
		}

		// The log is made unreadable in each case: a doubt then shows that it
		// was opened.
		for name, p := range map[string]*StoredParts{
			"no stored choice":          nil,
			"nothing stood before":      {Confirmed: ptr(choiceFullA)},
			"before as confirmed":       {Confirmed: ptr(choiceFullA), Before: &BeforeParts{Confirmed: ptr(choiceFullA)}},
			"before wider":              {Confirmed: ptr(choiceMetaA), Before: &BeforeParts{Confirmed: ptr(choiceFullA)}},
			"confirmed off":             {Confirmed: ptr(choiceOff), Before: &BeforeParts{}},
			"nothing confirmed, stored": {},
		} {
			if doubt(t, p, false, unreadableLog) {
				t.Errorf("%s: the log was opened although it changes nothing", name)
			}
			if !doubt(t, p, true, unreadableLog) {
				t.Errorf("%s: a start did not open the log", name)
			}
		}
		for name, p := range map[string]*StoredParts{
			"first success":         {Confirmed: ptr(choiceMetaA), Before: &BeforeParts{}},
			"limit stood before":    {Confirmed: ptr(choiceFullA), Before: &BeforeParts{Confirmed: ptr(choiceFullA), Limit: ptr(choiceMetaA)}},
			"another before":        {Confirmed: ptr(choiceMetaA), Before: &BeforeParts{Confirmed: ptr(choiceMetaB)}},
			"before and no confirm": {Before: &BeforeParts{Confirmed: ptr(choiceMetaA)}},
		} {
			if !doubt(t, p, false, unreadableLog) {
				t.Errorf("%s: the log was not opened", name)
			}
		}
	})
}

func TestLaunchSafetyPlanYes(t *testing.T) {
	const yes = "- **Telemetry:** on, http://127.0.0.1:4318, metadata"
	goal := func(lines ...string) string {
		return "# Round\n\n## Goal\n\n" + strings.Join(lines, "\n") + "\n\n## Queue\n"
	}
	counted := map[string]string{
		"in the section":               goal(yes),
		"with a final period":          goal(yes + "."),
		"with trailing spaces":         goal(yes + "   "),
		"with a period and spaces":     goal(yes + ".  "),
		"with CRLF line ends":          strings.ReplaceAll(goal(yes), "\n", "\r\n"),
		"under a lower heading":        goal("### Consent", yes),
		"after a closed comment":       goal("<!-- a note", "-->", yes),
		"after a comment on one line":  goal("<!-- a note -->", yes),
		"after a closed fence":         goal("```bash", "<!--", "## Other", "```", yes),
		"after a closed tilde fence":   goal("~~~~", "~~~", "~~~~", yes),
		"after two comments on a line": goal("<!-- a --> text <!-- b -->", yes),
		"heading with trailing spaces": strings.Replace(goal(yes), "## Goal", "## Goal  ", 1),
		"last line without a line end": "## Goal\n" + yes,
	}
	for name, text := range counted {
		got := PlanAnswerOf(text)
		want := PlanAnswer{Yes: true, Collector: "http://127.0.0.1:4318", Capture: "metadata"}
		if got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
	if got := PlanAnswerOf(goal("- **Telemetry:** on, https://otel.example:4318/base, full.")); got != (PlanAnswer{Yes: true, Collector: "https://otel.example:4318/base", Capture: "full"}) {
		t.Errorf("yes to full: %+v", got)
	}

	// Damages to the line itself. None of them reads as a yes.
	for _, line := range []string{
		"- **Telemetry**: off.",
		"- Telemetry: off.",
		"* **Telemetry:** off.",
		"- **Telemetria:** spenta.",
		"- **Telemetry:** <off, or the collector of OTEL_EXPORTER_OTLP_ENDPOINT and the FACTORY_OTEL_CAPTURE, metadata or full, that the operator chose>. They are written in factory.env.",
		"- **Telemetry:** <off, or the collector of OTEL_EXPORTER_OTLP_ENDPOINT>",
		"- **Telemetry:** off.",
		"- **Telemetry:** none.",
		"- **Telemetry:** no.",
		"- **Telemetry:** spenta.",
		"- **Telemetry:** to be asked.",
		"- **Telemetry:** on hold.",
		"- **Telemetry:** on",
		"- **Telemetry:** on, http://127.0.0.1:4318",
		"- **Telemetry:** on, http://127.0.0.1:4318, all",
		"- **Telemetry:** On, http://127.0.0.1:4318, metadata",
		"- **Telemetry:** on, http://127.0.0.1:4318, metadata, for this round",
		"- **Telemetry:** on, http://127.0.0.1:4318, metadata..",
		"- **Telemetry:** on, http://127.0.0.1:4318, metadata .",
		"- **Telemetry:** on, http://127.0.0.1:4318, metadata\t",
		"- **Telemetry:** on, http://user@127.0.0.1:4318, metadata",
		"- **Telemetry:** on, http://127.0.0.1:4318?k=v, metadata",
		"- **Telemetry:** on, http://127.0.0.1:4318?, metadata",
		"- **Telemetry:** on, user:pw@127.0.0.1:4318, metadata",
		"  " + yes,
	} {
		if _, _, ok := ReadsAsYes(line); ok {
			t.Errorf("%q reads as a yes", line)
		}
		if got := PlanAnswerOf(goal(line)); got.Yes || got.Cause == "" {
			t.Errorf("%q: %+v, want off with a cause", line, got)
		}
	}

	// The intact yes where it does not count.
	for name, text := range map[string]string{
		"no plan":                          "",
		"no line":                          goal("- nothing"),
		"the heading translated":           strings.Replace(goal(yes), "## Goal", "## Obiettivo", 1),
		"the heading removed":              strings.Replace(goal(yes), "## Goal\n", "", 1),
		"the heading with more words":      strings.Replace(goal(yes), "## Goal", "## Goal of the round", 1),
		"under a heading of its own":       goal("## Telemetry", yes),
		"under a first level heading":      goal("# Appendix", yes),
		"before the section":               "# Round\n" + yes + "\n## Goal\n",
		"inside a comment":                 goal("<!--", yes, "-->"),
		"inside an open comment":           goal("<!--", yes),
		"inside a fence":                   goal("```", yes, "```"),
		"inside a fence with info":         goal("```text", yes, "```"),
		"inside an indented fence":         goal("  ```", yes, "  ```"),
		"inside a long fence":              goal("````", "```", yes, "````"),
		"inside a tilde fence":             goal("~~~", "```", yes, "~~~"),
		"after a comment opened before":    "<!--\n" + goal(yes),
		"after a fence opened before":      "```\n" + goal(yes),
		"a heading only inside a comment":  "<!--\n## Goal\n-->\n" + yes + "\n",
		"twice":                            goal(yes, yes),
		"a yes and an off":                 goal(yes, "- **Telemetry:** off."),
		"a second line in another section": goal(yes) + "- **Telemetry:** off\n",
		"a second line in a comment":       goal(yes, "<!--", yes, "-->"),
		"a second line in a fence":         goal(yes, "```", yes, "```"),
	} {
		if got := PlanAnswerOf(text); got.Yes || got.Cause == "" {
			t.Errorf("%s: %+v, want off with a cause", name, got)
		}
	}
}
