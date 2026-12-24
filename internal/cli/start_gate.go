package cli

// This file is the check of agents up, agents add and serve. A refusal stores
// nothing and touches no file.

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

type startGate struct {
	factory string
	// The choice and the records that supported read, for Report.
	start   roundpkg.StartSettings
	records roundpkg.Records
}

func newStartGate(c *Context) *startGate { return &startGate{factory: c.Factory} }

// Open refuses a closed round and names what says that it is closed.
func (g *startGate) Open() error {
	folder, err := roundpkg.Open(g.factory)
	if err != nil {
		return err
	}
	if roundpkg.Closed(folder.Dir, nil) {
		return errors.New("the round is closed: state/closed exists")
	}
	if snapshot, err := folder.ReadLog(); err == nil && roundpkg.Closed("", snapshot.State) {
		return errors.New("the round is closed: its event log has round.closed")
	}
	return nil
}

// Admit refuses a live start by a worker, and then a choice that is not
// supported.
func (g *startGate) Admit(caller herdr.Caller, preview bool) error {
	if !preview && caller.Name != "" {
		return fmt.Errorf("only the assistant starts workers, and you are %s", caller.Name)
	}
	return g.supported()
}

// supported refuses a choice that the records of the operator do not allow. A
// choice that is off is never refused.
func (g *startGate) supported() error {
	folder, err := roundpkg.Open(g.factory)
	if err != nil {
		return err
	}
	g.start = folder.StartChoice(os.LookupEnv)
	g.records = folder.Records(false)
	if refusal := g.records.Unsupported(g.start.Choice); refusal != nil {
		return refusal
	}
	return nil
}

// Report writes the choice that a start would use, the answer of the plan and
// what the operator has to know before the OK.
func (g *startGate) Report(w io.Writer) {
	start, plan := g.start, g.records.Plan
	if start.On {
		fmt.Fprintf(w, "telemetry: on (%s), collector %s (%s), capture %s (%s)\n",
			start.Sources.On, start.Collector, start.Sources.Collector, start.Capture, start.Sources.Capture)
	} else {
		fmt.Fprintf(w, "telemetry: off, %s (%s)\n", start.OffBy, start.Sources.On)
	}

	switch {
	case plan.Yes:
		fmt.Fprintf(w, "plan: on, %s, %s\n", plan.Collector, plan.Capture)
	case plan.SaysOff:
		fmt.Fprintln(w, "plan: off")
	default:
		fmt.Fprintf(w, "plan: off, %s. A yes is the line `%s` under `## Goal` of PLAN.md\n", plan.Cause, roundpkg.YesForm)
	}

	if reason := lessThanPlan(start, plan); reason != "" {
		fmt.Fprintf(w, "less than the plan: %s\n", reason)
	}
	g.reportStored(w)
}

// lessThanPlan says why a start would send less than the plan's yes allows.
func lessThanPlan(start roundpkg.StartSettings, plan roundpkg.PlanAnswer) string {
	switch {
	case !plan.Yes:
		return ""
	case !start.On && start.Sources.On == roundpkg.SourceDefault:
		return fmt.Sprintf("factory.env has no line OTEL_EXPORTER_OTLP_ENDPOINT=%q", plan.Collector)
	case !start.On:
		return start.OffBy + " (" + start.Sources.On + ")"
	case plan.Capture != roundpkg.CaptureFull || start.Capture == roundpkg.CaptureFull:
		return ""
	case start.Sources.Capture == roundpkg.SourceDefault:
		return fmt.Sprintf("factory.env has no line FACTORY_OTEL_CAPTURE=%q", roundpkg.CaptureFull)
	}
	return "FACTORY_OTEL_CAPTURE is not full (" + start.Sources.Capture + ")"
}

// reportStored writes what the stored choice of the round means for a start.
func (g *startGate) reportStored(w io.Writer) {
	active := g.records.Active
	switch active.State {
	case roundpkg.ChoiceNeverStored:
		return
	case roundpkg.ChoiceUnreadable:
		fmt.Fprintf(w, "stored choice: %s cannot be read, %s; a live start is refused while it stays unreadable\n",
			roundpkg.RecordChoiceFile, active.Cause)
		return
	}

	parts := active.Parts
	if parts.Confirmed != nil && !parts.Confirmed.Same(g.start.Choice) {
		fmt.Fprintf(w, "stored choice: %s; a live start is refused while a worker or the service runs\n", parts.Confirmed.Text())
	}

	// What a start that has not succeeded takes away.
	base := g.start.Choice
	if parts.Confirmed != nil {
		base = *parts.Confirmed
	}
	lowered := base
	if parts.Limit != nil {
		lowered = roundpkg.Lesser(lowered, *parts.Limit)
	}
	if parts.Tentative != nil {
		lowered = roundpkg.Lesser(lowered, parts.Tentative.Choice)
	}
	switch {
	case lowered.Same(base):
	case !lowered.On:
		fmt.Fprintf(w, "a start that has not succeeded takes away: telemetry to %s\n", base.Collector)
	default:
		fmt.Fprintln(w, "a start that has not succeeded takes away: the full capture mode")
	}
}
