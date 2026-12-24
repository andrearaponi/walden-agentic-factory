package closing

// What close says when its final export is not allowed to send: why, and what
// would let the export command send, only where that command will then send.

import (
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const (
	settingEndpoint = "OTEL_EXPORTER_OTLP_ENDPOINT"
	settingCapture  = "FACTORY_OTEL_CAPTURE"
	settingDisabled = "OTEL_SDK_DISABLED"

	exportCommand = "bin/factory telemetry export --final"
)

// exportWarning is the one line of a close whose choice c the rule refuses.
// records are what the round records now, and lookup reads the environment of
// this close. The warning is of the first of three kinds that applies.
func exportWarning(dir string, records round.Records, c round.Choice, refusal error, lookup func(string) (string, bool)) string {
	warning := "close: the telemetry of the round was not exported: " + refusal.Error() + ". "

	// 1. The records as they stand allow another choice, in an environment
	// without telemetry settings.
	if other, setting, ok := allowed(records, records.Recorded); ok {
		return warning + "The records of the round allow " + other.Collector + " at " + other.Capture +
			": " + typed(lookup, setting)
	}

	// An address that cannot be read is in no line that would count: nothing is
	// asked for, and no command is named.
	if c.AddressUnreadable() {
		return warning + "The collector's address that this close was given cannot be read, " +
			"so no Telemetry line and no line of factory.env can name it"
	}
	// Nor is one that the two lines of consent cannot hold. The parser of a yes
	// has to read back the choice of this close, and in a line of factory.env a
	// double quote would end the value before the address does.
	if collector, capture, ok := round.ReadsAsYes(yesLine(c)); !ok || collector != c.Collector || capture != c.Capture ||
		strings.Contains(c.Collector, `"`) {
		return warning + "The collector's address that this close was given does not fit in a Telemetry line " +
			"or in a line of factory.env, so no yes would let the export send"
	}

	// 2. A yes or a line is missing or in conflict, and writing it is enough.
	fixed, lines := records, maps.Clone(records.Recorded)
	// The rule reads the lines of the records it is asked about.
	fixed.Recorded = lines
	var missing []string
	if plan := records.Plan; !plan.Yes || plan.Collector != c.Collector || c.Capture == round.CaptureFull && plan.Capture != round.CaptureFull {
		fixed.Plan = round.PlanAnswer{Yes: true, Collector: c.Collector, Capture: c.Capture}
		missing = append(missing, yesToWrite(dir, c))
	}
	var env []string
	add := func(name, value string) {
		lines[name] = value
		env = append(env, "`"+name+`="`+value+"\"`")
	}
	if round.CollectorOf(lines[settingEndpoint]) != c.Collector {
		add(settingEndpoint, c.Collector)
	}
	if c.Capture == round.CaptureFull && lines[settingCapture] != round.CaptureFull {
		add(settingCapture, round.CaptureFull)
	}
	if strings.EqualFold(strings.TrimSpace(lines[settingDisabled]), "true") {
		add(settingDisabled, "false")
	}
	if len(env) > 0 {
		missing = append(missing, "write in factory.env "+strings.Join(env, " and "))
	}
	if _, setting, ok := allowed(fixed, lines); ok {
		return warning + "The answer is the operator's: only when the operator says yes, " + strings.Join(missing, ", and ") +
			"; then " + typed(lookup, setting)
	}

	// 3. The active choice holds the export back.
	return warning + heldBack(records, c) + ". A yes in the plan does not change this, whenever it was written: " +
		"sending more takes a round that is opened again and started with that choice, as the running guide " +
		"(references/running.md) describes"
}

// allowed returns the choice that the lines of factory.env give by themselves
// when the rule accepts it, at their capture mode or else at metadata, with
// the setting that the command then needs.
func allowed(records round.Records, lines map[string]string) (round.Choice, string, bool) {
	accepted := func(values map[string]string) (round.Choice, bool) {
		choice := round.TelemetrySettings{Values: values}.Choice()
		return choice, choice.On && records.MaySend(choice) == nil
	}
	if choice, ok := accepted(lines); ok {
		return choice, "", true
	}
	narrowed := maps.Clone(lines)
	narrowed[settingCapture] = round.CaptureMetadata
	choice, ok := accepted(narrowed)
	return choice, settingCapture + "=" + round.CaptureMetadata, ok
}

// typed is the command to type in the shell of this close: it takes every
// telemetry setting of that shell away, so no header of another collector goes
// to the one of the round.
func typed(lookup func(string) (string, bool), setting string) string {
	var words []string
	for _, name := range round.OTelSettingNames() {
		if _, ok := lookup(name); ok {
			words = append(words, "-u", name)
		}
	}
	if len(words) > 0 {
		words = append([]string{"env"}, words...)
	}
	if setting != "" {
		words = append(words, setting)
	}
	return "run " + strings.Join(append(words, exportCommand), " ")
}

// yesLine is the line of a plan that says yes to the choice.
func yesLine(c round.Choice) string {
	return round.TelemetryLabel + " on, " + c.Collector + ", " + c.Capture
}

// yesToWrite asks for the line with the yes to the choice. Two lines with the
// label do not count, so another one has to go.
func yesToWrite(dir string, c round.Choice) string {
	line := "`" + yesLine(c) + "`"
	plan, err := os.ReadFile(filepath.Join(dir, "PLAN.md"))
	if err == nil {
		for _, text := range strings.Split(string(plan), "\n") {
			if strings.HasPrefix(text, round.TelemetryLabel) {
				return "make " + line + " under `## Goal` the only `" + round.TelemetryLabel + "` line of PLAN.md"
			}
		}
	}
	return "write the line " + line + " under `## Goal` of PLAN.md"
}

// heldBack says what the round ran with, and what a start that has not
// succeeded or the event log takes away from it.
func heldBack(records round.Records, c round.Choice) string {
	if records.Active.State == round.ChoiceUnreadable {
		return "The round ran under a telemetry choice that cannot be read"
	}
	with := func(a round.Choice) string {
		switch {
		case !a.On:
			return "with telemetry off"
		case c.Collector != a.Collector:
			return "with another collector, " + a.Collector
		}
		return "at " + a.Capture
	}
	widens := func(choices ...*round.Choice) *round.Choice {
		for _, a := range choices {
			if a != nil && c.Widens(*a) {
				return a
			}
		}
		return nil
	}
	parts := records.Active.Parts
	var said []string
	if a := widens(parts.Confirmed); a != nil {
		said = append(said, "The round ran "+with(*a))
	}
	var tentative *round.Choice
	if parts.Tentative != nil {
		tentative = &parts.Tentative.Choice
	}
	if a := widens(tentative, parts.Limit); a != nil {
		said = append(said, "A start that has not succeeded leaves the round "+with(*a))
	}
	if len(said) == 0 && records.LogDoubt && parts.Before != nil {
		if a := widens(parts.Before.Confirmed, parts.Before.Limit); a != nil {
			said = append(said, "The event log takes the round back "+with(*a))
		}
	}
	if len(said) == 0 {
		return "The records of the round do not allow it"
	}
	return strings.Join(said, ". ")
}
