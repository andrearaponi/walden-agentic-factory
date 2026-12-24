package round

// This file answers what a team start or a service start would use: the choice
// of its settings, where each part comes from and what turns it off.

import "strings"

// StartSettings is the telemetry choice of a start, with its sources.
type StartSettings struct {
	Choice
	// OffBy names the setting that turns a choice off. It is empty when the
	// choice is on.
	OffBy string
}

const (
	offDisabled      = envDisabled + " is true"
	offEmptyEndpoint = envEndpoint + " is empty"
	offNoCollector   = "no collector is set"
)

// StartChoice returns the choice of a start from the environment of lookup. A
// worker starts nothing: its preview answers as the assistant's does, so the
// confirmed choice of the round, narrowed by the worker's environment, stands
// in for the settings of the assistant.
func (f *Folder) StartChoice(lookup func(string) (string, bool)) StartSettings {
	recorded := f.recordedSettings()
	own := f.ownStart(lookup, recorded)
	if !IsWorker(lookup) {
		return own
	}
	active := ReadActiveChoice(f.Dir)
	if active.State != ChoiceStored || active.Parts.Confirmed == nil {
		return own
	}
	confirmed := *active.Parts.Confirmed
	if confirmed.Sources.On == "" {
		confirmed.Sources = ChoiceSources{On: SourceFile, Collector: SourceFile, Capture: SourceFile}
	}
	if confirmed.On {
		return narrowStart(lookup, confirmed)
	}
	// The stored choice does not say which setting turned it off: the settings
	// that are still off the same way do.
	clean := f.ownStart(func(string) (string, bool) { return "", false }, recorded)
	for _, start := range []StartSettings{own, clean} {
		if !start.On && start.Sources.On == confirmed.Sources.On {
			return start
		}
	}
	return StartSettings{Choice: Choice{Sources: confirmed.Sources}, OffBy: "the stored choice is off"}
}

func (f *Folder) ownStart(lookup func(string) (string, bool), recorded map[string]string) StartSettings {
	settings := f.ownSettings(lookup)
	source := func(name string) string {
		if _, ok := lookup(name); ok {
			return SourceEnvironment
		}
		if _, ok := recorded[name]; ok {
			return SourceFile
		}
		return SourceDefault
	}

	start := StartSettings{Choice: settings.Choice()}
	if start.On {
		start.Sources = ChoiceSources{On: source(envEndpoint), Collector: source(envEndpoint), Capture: source(envCapture)}
		return start
	}
	switch {
	case disabledText(settings.Values[envDisabled]):
		start.OffBy, start.Sources.On = offDisabled, source(envDisabled)
	case source(envEndpoint) == SourceDefault:
		start.OffBy, start.Sources.On = offNoCollector, SourceDefault
	default:
		start.OffBy, start.Sources.On = offEmptyEndpoint, source(envEndpoint)
	}
	return start
}

// narrowStart takes away from a choice that is on what an environment takes
// away from a worker's choice.
func narrowStart(lookup func(string) (string, bool), choice Choice) StartSettings {
	off := func(by string) StartSettings {
		return StartSettings{Choice: Choice{Sources: ChoiceSources{On: SourceEnvironment}}, OffBy: by}
	}
	if disabled, ok := lookup(envDisabled); ok && disabledText(disabled) {
		return off(offDisabled)
	}
	if endpoint, ok := lookup(envEndpoint); ok && strings.TrimSpace(endpoint) == "" {
		return off(offEmptyEndpoint)
	}
	if capture, ok := lookup(envCapture); ok && capture != CaptureFull && choice.Capture == CaptureFull {
		choice.Capture, choice.Sources.Capture = CaptureMetadata, SourceEnvironment
	}
	return StartSettings{Choice: choice}
}
