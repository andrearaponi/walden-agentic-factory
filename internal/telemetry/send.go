package telemetry

import "github.com/andrearaponi/walden-agentic-factory/internal/round"

// Sender names who is about to send.
type Sender int

const (
	// SendCommand is an export or a daemon command, typed or run by close.
	SendCommand Sender = iota
	// SendDaemonPass is one export pass of a running telemetry daemon.
	SendDaemonPass
)

// SendSettings answers for what may send: it returns the settings to send
// with, or the refusal. Settings that have telemetry off send nothing and are
// no refusal.
//
// A worker's command follows the worker's choice. A command of the assistant
// has its own settings, and sends only when its choice is allowed to send.
func SendSettings(factoryDir string, opts Options, sender Sender) (Settings, error) {
	lookup, folder := settingsSource(factoryDir, opts)
	opts.sending = true
	// One reading: the choice that is checked is the choice that is sent.
	settings := ReadSettings(factoryDir, opts)
	if round.IsWorker(lookup) || DisabledReason(settings) != "" {
		return settings, nil
	}
	records := folder.Records(false)
	if refusal := records.MaySend(choiceOf(settings)); refusal != nil {
		return Settings{}, refusal
	}
	return settings, nil
}

func choiceOf(s Settings) round.Choice {
	values := map[string]string{
		"OTEL_SDK_DISABLED":           s.SDKDisabled,
		"OTEL_EXPORTER_OTLP_ENDPOINT": s.Endpoint,
		"FACTORY_OTEL_CAPTURE":        s.Capture,
	}
	return round.TelemetrySettings{Values: values, Off: s.Off}.Choice()
}
