package telemetry

import (
	"errors"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Sender names who is about to send.
type Sender int

const (
	// SendCommand is an export or a daemon command, typed or run by close.
	SendCommand Sender = iota
	// SendDaemonPass is one export pass of a running telemetry daemon.
	SendDaemonPass
	// SendServicePass is one export pass of the service of the round.
	SendServicePass
)

// SendSettings answers for what may send: it returns the settings to send
// with, or the refusal. Settings that have telemetry off send nothing and are
// no refusal.
//
// A worker's command follows the worker's choice. A command of the assistant
// has its own settings, and sends only when its choice is allowed to send.
func SendSettings(factoryDir string, opts Options, sender Sender) (Settings, error) {
	lookup, folder := settingsSource(factoryDir, opts)
	if sender == SendServicePass {
		return serviceSettings(factoryDir, folder, opts)
	}
	opts.sending = true
	// One reading: the choice that is checked is the choice that is sent.
	settings := ReadSettings(factoryDir, opts)
	if round.IsWorker(lookup) || DisabledReason(settings) != "" {
		return settings, nil
	}
	records := folder.Records(false)
	if refusal := records.MaySend(ChoiceOf(settings)); refusal != nil {
		return Settings{}, refusal
	}
	return settings, nil
}

// serviceSettings returns what a pass of the service sends with: the choice of
// the round while it is confirmed and supported. The settings of the service's
// environment stay only when they name the same collector, so that no
// credential goes to another one.
func serviceSettings(factoryDir string, folder *round.Folder, opts Options) (Settings, error) {
	choice, cause := folder.Records(false).ServiceChoice()
	if !choice.On {
		return Settings{}, errors.New(cause)
	}
	settings := ReadSettings(factoryDir, opts)
	if round.CollectorOf(settings.Endpoint) != choice.Collector {
		opts.LookupEnv = func(string) (string, bool) { return "", false }
		settings = ReadSettings(factoryDir, opts)
		if round.CollectorOf(settings.Endpoint) != choice.Collector {
			return Settings{}, errors.New("factory.env records another collector than " + choice.Collector + " in OTEL_EXPORTER_OTLP_ENDPOINT")
		}
	}
	settings.Capture, settings.SDKDisabled, settings.Off = choice.Capture, "", ""
	return settings, nil
}

// ChoiceOf is the telemetry choice that settings give.
func ChoiceOf(s Settings) round.Choice {
	values := map[string]string{
		"OTEL_SDK_DISABLED":           s.SDKDisabled,
		"OTEL_EXPORTER_OTLP_ENDPOINT": s.Endpoint,
		"FACTORY_OTEL_CAPTURE":        s.Capture,
	}
	return round.TelemetrySettings{Values: values, Off: s.Off}.Choice()
}
