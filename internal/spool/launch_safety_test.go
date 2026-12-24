package spool

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A worker's command is held back by a damaged record of a round, and says
// nothing. A file given as the factory, or a path below one, is no round: the
// command says that it cannot write, unless its own environment has telemetry
// off.
func TestLaunchSafetySpoolRoot(t *testing.T) {
	write := func(t *testing.T, path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	emit := func(dir string) (string, string) {
		now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
		var span, log bytes.Buffer
		EmitSpan(dir, Span{Name: "lock.run", Start: now, End: now, Status: "ok"}, &span)
		EmitLog(dir, Log{EventName: "lock.incident", Time: now}, &log)
		return span.String(), log.String()
	}

	cases := []struct {
		name     string
		launchID string
		endpoint string
		disabled string
		below    string
		warns    bool
	}{
		{name: "worker", launchID: "synthetic-launch", endpoint: "http://127.0.0.1:4318", warns: true},
		{name: "no launch ID", endpoint: "http://127.0.0.1:4318", warns: true},
		{name: "worker, empty endpoint", launchID: "synthetic-launch"},
		{name: "worker, SDK disabled", launchID: "synthetic-launch", endpoint: "http://127.0.0.1:4318", disabled: "true"},
		{name: "worker, below a file", launchID: "synthetic-launch", endpoint: "http://127.0.0.1:4318", below: "x", warns: true},
		{name: "worker, below a file, empty endpoint", launchID: "synthetic-launch", below: "x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("FACTORY_LAUNCH_ID", c.launchID)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", c.endpoint)
			t.Setenv("OTEL_SDK_DISABLED", c.disabled)
			file := filepath.Join(t.TempDir(), "not-a-folder")
			write(t, file, "x")

			span, log := emit(filepath.Join(file, c.below))
			for _, warning := range []string{span, log} {
				if c.warns && (strings.Count(warning, "state/telemetry") != 1 || !strings.Contains(warning, "is not a directory")) {
					t.Errorf("warning for a factory that is no folder = %q", warning)
				}
				if !c.warns && warning != "" {
					t.Errorf("telemetry off, yet: %q", warning)
				}
			}
			if content, err := os.ReadFile(file); err != nil || string(content) != "x" {
				t.Errorf("the file given as factory changed: %q, %v", content, err)
			}
		})
	}

	damaged := map[string]string{
		"damaged choice":        filepath.Join("state", "telemetry-choice", "active.json"),
		"state is not a folder": "state",
	}
	for name, path := range damaged {
		t.Run(name, func(t *testing.T) {
			t.Setenv("FACTORY_LAUNCH_ID", "synthetic-launch")
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
			t.Setenv("OTEL_SDK_DISABLED", "")
			dir := t.TempDir()
			write(t, filepath.Join(dir, path), "{")

			span, log := emit(dir)
			if span != "" || log != "" {
				t.Errorf("a worker held back by the records warned: %q, %q", span, log)
			}
			if _, err := os.Stat(filepath.Join(dir, "state", "telemetry", "events.jsonl")); err == nil {
				t.Errorf("a worker held back by the records wrote the spool")
			}
		})
	}
}
