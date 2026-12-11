package telemetry

import (
	"context"
	"reflect"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

type stubSource struct {
	name  string
	order int
	fn    func(ctx context.Context, pass *ExportContext, final bool) error
}

func (s stubSource) Name() string { return s.name }
func (s stubSource) Order() int   { return s.order }
func (s stubSource) Export(ctx context.Context, pass *ExportContext, final bool) error {
	if s.fn != nil {
		return s.fn(ctx, pass, final)
	}
	return nil
}

func TestTelemetry_SourceRegistry(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")

	// Save and restore global registry so this test leaves zero side effects.
	sourcesMu.Lock()
	saved := append([]Source(nil), registeredSources...)
	registeredSources = nil
	sourcesMu.Unlock()
	t.Cleanup(func() {
		sourcesMu.Lock()
		registeredSources = saved
		sourcesMu.Unlock()
	})

	// Empty name must panic.
	assertPanics := func(label string, fn func()) {
		t.Helper()
		defer func() {
			if r := recover(); r == nil {
				t.Fatalf("%s: expected panic, did not panic", label)
			}
		}()
		fn()
	}
	assertPanics("empty name", func() { RegisterSource(stubSource{name: "", order: 10}) })
	assertPanics("nil source", func() { RegisterSource(nil) })

	var calls []string
	record := func(name string) func(context.Context, *ExportContext, bool) error {
		return func(ctx context.Context, pass *ExportContext, final bool) error {
			calls = append(calls, name)
			return nil
		}
	}

	// Register out of order including equal Order() tie-break on Name().
	RegisterSource(stubSource{name: "sessions", order: 20, fn: record("sessions")})
	RegisterSource(stubSource{name: "hooks-b", order: 15, fn: record("hooks-b")})
	RegisterSource(stubSource{name: "lifecycle", order: 10, fn: record("lifecycle")})
	RegisterSource(stubSource{name: "hooks-a", order: 15, fn: record("hooks-a")})

	// Duplicate name must panic.
	assertPanics("duplicate name", func() { RegisterSource(stubSource{name: "sessions", order: 99}) })

	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	opts := Options{
		LookupEnv: func(k string) (string, bool) {
			if k == "OTEL_EXPORTER_OTLP_ENDPOINT" {
				return col.URL, true
			}
			return "", false
		},
	}
	if err := ExportPass(context.Background(), dir, false, opts); err != nil {
		t.Fatalf("ExportPass failed: %v", err)
	}

	wantOrder := []string{"lifecycle", "hooks-a", "hooks-b", "sessions"}
	if !reflect.DeepEqual(calls, wantOrder) {
		t.Fatalf("source order = %v, want %v", calls, wantOrder)
	}
	// Idle registered sources must emit zero HTTP requests.
	if len(col.Requests()) != 0 {
		t.Fatalf("idle sources emitted %d requests, want 0", len(col.Requests()))
	}
}
