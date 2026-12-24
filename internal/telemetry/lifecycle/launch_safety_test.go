package lifecycle

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

// TestLaunchSafetyFirstPassWaits: the loop asks nothing and exports nothing
// while what BeforeExport waits for is not there, then makes its first pass at
// once, on the same tick, or ends without one.
func TestLaunchSafetyFirstPassWaits(t *testing.T) {
	for _, goes := range []bool{true, false} {
		t.Run(fmt.Sprintf("goes on %v", goes), func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "state", "telemetry"), 0o700); err != nil {
				t.Fatal(err)
			}
			// Nothing listens there and the pass is not made by the loop.
			options := telemetry.Options{LookupEnv: func(name string) (string, bool) {
				return "http://127.0.0.1:9", name == "OTEL_EXPORTER_OTLP_ENDPOINT"
			}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			clk := clocktest.New(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
			var asked, passes atomic.Int32
			waiting, answer := make(chan struct{}), make(chan bool, 1)
			ticked, done := make(chan struct{}, 1), make(chan error, 1)
			go func() {
				done <- RunLoop(ctx, dir, LoopOptions{
					Interval: 7 * time.Second, // clock-bound
					Now:      clk.Now, After: clk.After, TelemetryOpts: options,
					Sample: func(context.Context) error { return nil },
					Export: func(context.Context) error { passes.Add(1); return nil },
					Settings: func() (telemetry.Settings, error) {
						asked.Add(1)
						return telemetry.ReadSettings(dir, options), nil
					},
					BeforeExport: func(context.Context) bool { close(waiting); return <-answer },
					OnTick:       func() { ticked <- struct{}{} },
				})
			}()
			limit := time.After(20 * time.Second) // clock-bound
			select {
			case <-waiting:
			case <-ticked:
				t.Fatal("the loop made its first pass without waiting")
			case <-limit:
				t.Fatal("the loop did not reach its first pass")
			}
			if asked.Load() != 0 || passes.Load() != 0 {
				t.Fatalf("while it waits: asked %d, passes %d", asked.Load(), passes.Load())
			}
			answer <- goes
			if !goes {
				select {
				case err := <-done:
					if err != nil {
						t.Fatal(err)
					}
				case <-limit:
					t.Fatal("the loop did not end")
				}
				if asked.Load() != 0 || passes.Load() != 0 {
					t.Fatalf("after a no: asked %d, passes %d", asked.Load(), passes.Load())
				}
				return
			}
			// The clock has not moved.
			select {
			case <-ticked:
			case <-limit:
				t.Fatal("no first pass")
			}
			if asked.Load() != 1 || passes.Load() != 1 {
				t.Fatalf("after a yes: asked %d, passes %d", asked.Load(), passes.Load())
			}
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-limit:
				t.Fatal("the loop did not end")
			}
		})
	}
}
