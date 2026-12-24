package round

// This file is the rule for a telemetry choice. It opens no file and reads no
// environment: it judges a choice against the records that it receives.

import (
	"net/url"
	"strings"
)

// The capture modes of a choice that is on.
const (
	CaptureMetadata = "metadata"
	CaptureFull     = "full"
)

// The sources of a part of a choice.
const (
	SourceEnvironment = "environment"
	SourceFile        = "factory.env"
	SourceDefault     = "default"
)

const unreadableAddress = "(an address that cannot be read)"

// Choice says whether telemetry is on, the collector that it goes to and the
// capture mode. A choice that is off has no collector and no capture mode.
type Choice struct {
	On        bool          `json:"on"`
	Collector string        `json:"collector,omitempty"`
	Capture   string        `json:"capture,omitempty"`
	Sources   ChoiceSources `json:"sources"`
}

// ChoiceSources names where each part of a choice comes from. It is for the
// preview: two choices that differ only in it are the same.
type ChoiceSources struct {
	On        string `json:"on,omitempty"`
	Collector string `json:"collector,omitempty"`
	Capture   string `json:"capture,omitempty"`
}

// Same reports whether two choices are the same choice.
func (c Choice) Same(other Choice) bool {
	if !c.On || !other.On {
		return c.On == other.On
	}
	return c.Collector == other.Collector && (c.Capture == CaptureFull) == (other.Capture == CaptureFull)
}

// Widens reports whether c turns telemetry on, names another collector or
// raises the capture mode, compared with other.
func (c Choice) Widens(other Choice) bool {
	if !c.On {
		return false
	}
	return !other.On || c.Collector != other.Collector || (c.Capture == CaptureFull && other.Capture != CaptureFull)
}

// Lesser returns off when one of the two is off or they name two collectors,
// and otherwise the one with the lower capture mode.
func Lesser(a, b Choice) Choice {
	switch {
	case !a.On:
		return a
	case !b.On:
		return b
	case a.Collector != b.Collector:
		return Choice{}
	case a.Capture == CaptureFull:
		return b
	}
	return a
}

// CollectorOf returns an endpoint without its user information and query. An
// address from which these cannot be taken with certainty is not repeated.
func CollectorOf(endpoint string) string {
	text := strings.TrimSpace(endpoint)
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || u.Opaque != "" {
		if strings.ContainsAny(text, "@?") {
			return unreadableAddress
		}
		return text
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	return u.String()
}

// hasPrivatePart reports whether an address is written with user information
// or a query.
func hasPrivatePart(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Opaque != "" {
		return strings.ContainsAny(address, "@?")
	}
	return u.User != nil || u.RawQuery != "" || u.ForceQuery
}

// Refusal says why a choice may not be used.
type Refusal struct {
	// Records names each record that caused the refusal.
	Records []string
	reasons []string
}

func (r *Refusal) add(record, reason string) {
	r.Records = append(r.Records, record)
	r.reasons = append(r.reasons, reason)
}

// Error is the one line that a start, a command, a log and a warning print.
func (r *Refusal) Error() string {
	return "telemetry not allowed: " + strings.Join(r.reasons, "; ") +
		". A yes is the line `" + YesForm + "` under `## Goal` of PLAN.md"
}

// The names of the records in a refusal.
const (
	RecordPlanLine     = "Telemetry line"
	RecordEndpointLine = "factory.env OTEL_EXPORTER_OTLP_ENDPOINT"
	RecordCaptureLine  = "factory.env FACTORY_OTEL_CAPTURE"
	RecordDisabledLine = "factory.env OTEL_SDK_DISABLED"
	RecordActiveChoice = "active choice"
	RecordChoiceFile   = "state/telemetry-choice/active.json"
	RecordEventLog     = "board/events.jsonl"
)

// logDoubted is why what stood before the last start counts too.
const logDoubted = RecordEventLog + " says that the round is closed, or cannot be read"

// Supported reports whether the operator's records allow a choice now.
func (r Records) Supported(c Choice) bool {
	refusal := &Refusal{}
	r.support(c, refusal)
	return len(refusal.Records) == 0
}

// Exceeds reports whether a choice widens the active one, or the stored choice
// cannot be read.
func (r Records) Exceeds(c Choice) bool {
	refusal := &Refusal{}
	r.excess(c, refusal)
	return len(refusal.Records) > 0
}

// ServiceChoice returns the choice that an export pass of the service of the
// round sends with, or off with its cause. A start stored a choice before the
// service was made, so a round without one has lost it.
func (r Records) ServiceChoice() (Choice, string) {
	switch r.Active.State {
	case ChoiceNeverStored:
		return Choice{}, "the stored choice is lost: " + RecordChoiceFile + " is not there"
	case ChoiceUnreadable:
		return Choice{}, "the stored choice cannot be read: " + RecordChoiceFile + ": " + r.Active.Cause
	}
	switch parts := r.Active.Parts; {
	case parts.Tentative != nil:
		return Choice{}, "the choice of a start that has not succeeded is in " + RecordChoiceFile
	case parts.Confirmed == nil:
		return Choice{}, "no choice is confirmed in " + RecordChoiceFile
	}
	return r.countedChoice(Choice{}, false)
}

// MaySend returns nil when a choice is allowed to send: it is supported and
// does not exceed the active choice.
func (r Records) MaySend(c Choice) *Refusal {
	refusal := &Refusal{}
	r.support(c, refusal)
	r.excess(c, refusal)
	if len(refusal.Records) == 0 {
		return nil
	}
	return refusal
}

func (r Records) support(c Choice, out *Refusal) {
	if !c.On {
		return
	}
	switch {
	case !r.Plan.Yes:
		out.add(RecordPlanLine, r.Plan.Cause)
	case r.Plan.Collector != c.Collector:
		out.add(RecordPlanLine, "the Telemetry line of PLAN.md names another collector than "+c.Collector)
	case c.Capture == CaptureFull && r.Plan.Capture != CaptureFull:
		out.add(RecordPlanLine, "the Telemetry line of PLAN.md allows metadata, not full")
	}

	if disabled, ok := r.Recorded["OTEL_SDK_DISABLED"]; ok && strings.EqualFold(strings.TrimSpace(disabled), "true") {
		out.add(RecordDisabledLine, "factory.env records OTEL_SDK_DISABLED as true")
	}

	endpoint, recorded := r.Recorded["OTEL_EXPORTER_OTLP_ENDPOINT"]
	switch {
	case !recorded:
		out.add(RecordEndpointLine, `factory.env has no line OTEL_EXPORTER_OTLP_ENDPOINT="`+c.Collector+`"`)
	case strings.TrimSpace(endpoint) == "":
		out.add(RecordEndpointLine, "factory.env records an empty OTEL_EXPORTER_OTLP_ENDPOINT")
	case CollectorOf(endpoint) != c.Collector:
		out.add(RecordEndpointLine, "factory.env records another collector than "+c.Collector+" in OTEL_EXPORTER_OTLP_ENDPOINT")
	}

	capture, recorded := r.Recorded["FACTORY_OTEL_CAPTURE"]
	switch {
	case c.Capture != CaptureFull:
	case !recorded:
		out.add(RecordCaptureLine, `factory.env has no line FACTORY_OTEL_CAPTURE="full"`)
	case capture != CaptureFull:
		out.add(RecordCaptureLine, "factory.env records metadata in FACTORY_OTEL_CAPTURE, not full")
	}
}

func (r Records) excess(c Choice, out *Refusal) {
	switch r.Active.State {
	case ChoiceNeverStored:
		return
	case ChoiceUnreadable:
		out.add(RecordChoiceFile, "the stored choice cannot be read: "+RecordChoiceFile+": "+r.Active.Cause)
		return
	}
	for _, bound := range r.Active.bounds(false) {
		if c.Widens(bound) {
			out.add(RecordActiveChoice, "it is more than the active choice of the round, "+bound.Text())
			return
		}
	}
	// Only what the doubt brings is left: the log is what refuses then.
	for _, bound := range r.Active.bounds(r.LogDoubt) {
		if c.Widens(bound) {
			out.add(RecordEventLog, "it is more than what stood before the last start, "+bound.Text()+
				", which counts because "+logDoubted)
			return
		}
	}
}

// AddressUnreadable reports that the address of the collector could not be
// taken apart, so it is not repeated and no line can name it.
func (c Choice) AddressUnreadable() bool { return c.Collector == unreadableAddress }

// empty reports that nothing is confirmed, limited or pending, now or before:
// what a start leaves that took its choice out of a file that held no other.
func (p StoredParts) empty() bool {
	return p.Confirmed == nil && p.Limit == nil && p.Tentative == nil &&
		(p.Before == nil || p.Before.Confirmed == nil && p.Before.Limit == nil)
}

// bounds returns the stored choices that a send must not widen. With a doubt
// about the event log, what stood before counts too.
func (a Active) bounds(logDoubt bool) []Choice {
	var bounds []Choice
	add := func(c *Choice) {
		if c != nil {
			bounds = append(bounds, *c)
		}
	}
	add(a.Parts.Confirmed)
	add(a.Parts.Limit)
	if a.Parts.Tentative != nil {
		add(&a.Parts.Tentative.Choice)
	}
	if logDoubt && a.Parts.Before != nil {
		add(a.Parts.Before.Confirmed)
		add(a.Parts.Before.Limit)
	}
	return bounds
}

// Text names a choice in one line, without the sources of its parts.
func (c Choice) Text() string {
	if !c.On {
		return "off"
	}
	return "on, " + c.Collector + ", " + c.Capture
}
