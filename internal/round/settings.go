package round

// This file is the one place that turns the environment and factory.env into
// telemetry settings. A command without a launch ID reads them as before. A
// worker's command follows the active choice of its round.

import (
	"path/filepath"
	"strings"
)

// LaunchEnv marks a worker's command: a factory command that has a launch ID
// in its environment, whether or not the round registered it.
const LaunchEnv = "FACTORY_LAUNCH_ID"

const (
	envEndpoint = "OTEL_EXPORTER_OTLP_ENDPOINT"
	envDisabled = "OTEL_SDK_DISABLED"
	envCapture  = "FACTORY_OTEL_CAPTURE"
)

// TelemetrySettings are the telemetry settings that a command has.
type TelemetrySettings struct {
	// Values holds a value for each name of OTelSettingNames.
	Values map[string]string
	// Off says why the records of the round turned telemetry off. It is empty
	// when they did not.
	Off string
}

// Enabled reports whether these settings have telemetry on.
func (s TelemetrySettings) Enabled() bool {
	return s.Off == "" && !disabledText(s.Values[envDisabled]) && strings.TrimSpace(s.Values[envEndpoint]) != ""
}

// Choice returns the telemetry choice that these settings give. It does not
// name the sources of its parts.
func (s TelemetrySettings) Choice() Choice {
	if !s.Enabled() {
		return Choice{}
	}
	capture := CaptureMetadata
	if s.Values[envCapture] == CaptureFull {
		capture = CaptureFull
	}
	return Choice{On: true, Collector: CollectorOf(s.Values[envEndpoint]), Capture: capture}
}

func disabledText(value string) bool {
	return strings.EqualFold(strings.TrimSpace(value), "true")
}

// IsWorker reports whether an environment is that of a worker's command.
func IsWorker(lookup func(string) (string, bool)) bool {
	id, _ := lookup(LaunchEnv)
	return id != ""
}

// TelemetrySettings returns the settings of the command that has the
// environment of lookup. forSend says that the command is one that sends.
func (f *Folder) TelemetrySettings(lookup func(string) (string, bool), forSend bool) TelemetrySettings {
	folder := f.withRealDir()
	if !IsWorker(lookup) {
		return folder.ownSettings(lookup)
	}
	id, _ := lookup(LaunchEnv)
	return folder.workerSettings(lookup, id, forSend)
}

func (f *Folder) withRealDir() *Folder {
	folder := *f
	if folder.RealDir == "" {
		folder.RealDir = folder.Dir
		if real, err := filepath.EvalSymlinks(folder.Dir); err == nil {
			folder.RealDir = real
		}
	}
	return &folder
}

// ownSettings reads the settings of one process: its environment wins whenever
// a name is set, even when empty, and factory.env gives the others.
func (f *Folder) ownSettings(lookup func(string) (string, bool)) TelemetrySettings {
	values := make(map[string]string, len(OTelSettingNames()))
	for _, name := range OTelSettingNames() {
		if value, ok := lookup(name); ok {
			values[name] = value
		} else {
			values[name] = f.Setting(name)
		}
	}
	return TelemetrySettings{Values: values}
}

// off returns settings that have telemetry off because of the records.
func (f *Folder) off(cause string) TelemetrySettings {
	values := f.fileSettings()
	values[envEndpoint] = ""
	return TelemetrySettings{Values: values, Off: cause}
}

// fileSettings returns what factory.env and the defaults give.
func (f *Folder) fileSettings() map[string]string {
	values := make(map[string]string, len(OTelSettingNames()))
	for _, name := range OTelSettingNames() {
		values[name] = f.Setting(name)
	}
	return values
}

func (f *Folder) workerSettings(lookup func(string) (string, bool), launchID string, forSend bool) TelemetrySettings {
	active := ReadActiveChoice(f.Dir)
	// A command that only records reads a file that holds no choice as a round
	// without one. What may send is asked of the file as it is.
	if !forSend && active.State == ChoiceStored && active.Parts.empty() {
		active.State = ChoiceNeverStored
	}
	switch active.State {
	case ChoiceNeverStored:
		own := f.ownSettings(lookup)
		if !forSend {
			return own
		}
		records := f.Records(false)
		if refusal := records.MaySend(own.Choice()); refusal != nil {
			return f.off(refusal.Error())
		}
		return own
	case ChoiceUnreadable:
		return f.off("the stored choice cannot be read: " + RecordChoiceFile + ": " + active.Cause)
	}

	register, err := f.Terminals()
	switch {
	case err != nil:
		return f.off("the registrations cannot be read: " + err.Error())
	case register == nil:
		return f.off("the round has no registrations, state/terminals.json")
	case !register.holds(launchID):
		return f.off("the launch ID of this command is not registered")
	}

	records := f.Records(false)
	// The records were read again: the choice can have changed since.
	switch records.Active.State {
	case ChoiceUnreadable:
		return f.off("the stored choice cannot be read: " + RecordChoiceFile + ": " + records.Active.Cause)
	case ChoiceNeverStored:
		return f.off("the stored choice cannot be read: " + RecordChoiceFile)
	}
	choice, cause := records.countedChoice(f.ownSettings(lookup).Choice(), forSend)
	if !choice.On {
		return f.off(cause)
	}
	return f.narrowed(lookup, records, choice)
}

// holds reports whether a launch ID is the one of a registered launch. The
// launch of a removed worker is history, not a registration.
func (r *Register) holds(launchID string) bool {
	for _, launch := range r.Members {
		if launch.ID == launchID {
			return true
		}
	}
	return false
}

// countedChoice returns the choice that counts for a worker's command before
// its environment narrows it, or off with its cause. own is the choice that
// the settings of the command give by themselves.
//
// The order matters: metadata can be supported where full is not, so each
// choice is asked before a lesser one takes its place.
func (r Records) countedChoice(own Choice, forSend bool) (Choice, string) {
	parts := r.Active.Parts
	var choice Choice
	cause := "the active choice of the round is off"
	// supportedOrOff keeps a supported choice and remembers why it did not.
	supportedOrOff := func(c Choice) Choice {
		if refusal := r.Unsupported(c); refusal != nil {
			cause = refusal.Error()
			return Choice{}
		}
		return c
	}
	switch {
	case parts.Confirmed != nil:
		choice = supportedOrOff(*parts.Confirmed)
	case forSend:
		choice = supportedOrOff(own)
	default:
		choice = own
	}

	lower := func(bounds ...*Choice) {
		for _, bound := range bounds {
			if bound != nil {
				choice = Lesser(choice, *bound)
			}
		}
	}
	lower(parts.Limit)
	if parts.Tentative != nil {
		lower(&parts.Tentative.Choice)
	}
	if r.LogDoubt && parts.Before != nil {
		on := choice.On
		lower(parts.Before.Confirmed, parts.Before.Limit)
		if parts.Before.Confirmed == nil {
			kept := cause
			limit := supportedOrOff(own)
			cause = kept
			lower(&limit)
		}
		if on && !choice.On {
			cause = "nothing that stood before the last start allows it, and that counts because " + logDoubted
		}
	}
	choice = supportedOrOff(choice)
	return choice, cause
}

// Unsupported returns nil for a supported choice, and otherwise why it is not.
func (r Records) Unsupported(c Choice) *Refusal {
	refusal := &Refusal{}
	r.support(c, refusal)
	if len(refusal.Records) == 0 {
		return nil
	}
	return refusal
}

// narrowed gives the settings of a choice that counts, after the environment of
// the worker's command took away what it takes away. Only the choice comes
// from there: headers, credentials and every other setting come from
// factory.env or the defaults.
func (f *Folder) narrowed(lookup func(string) (string, bool), records Records, choice Choice) TelemetrySettings {
	values := f.fileSettings()
	if CollectorOf(records.Recorded[envEndpoint]) != choice.Collector {
		values[envEndpoint] = choice.Collector
	} else {
		values[envEndpoint] = records.Recorded[envEndpoint]
	}
	values[envDisabled] = ""
	values[envCapture] = choice.Capture
	if disabled, ok := lookup(envDisabled); ok && disabledText(disabled) {
		values[envDisabled] = "true"
	}
	if endpoint, ok := lookup(envEndpoint); ok && strings.TrimSpace(endpoint) == "" {
		values[envEndpoint] = ""
	}
	if capture, ok := lookup(envCapture); ok && capture != CaptureFull {
		values[envCapture] = CaptureMetadata
	}
	return TelemetrySettings{Values: values}
}
