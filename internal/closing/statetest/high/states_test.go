// Package high_test has the first closes with full, another collector and a
// damaged choice.
package high_test

import (
	"os"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing/statetest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func TestMain(m *testing.M) {
	code := herdrtest.RunIsolated(m)
	telemetrytest.RemoveProgram()
	os.Exit(code)
}

// The first closes with full, another collector and a damaged choice: 648
// combinations.
func TestLaunchSafetyStatesHigh(t *testing.T) {
	rounds := statetest.NewRounds(t, telemetrytest.BuildProgram(t), "../../../..", statetest.PerProcessor())
	rounds.Check(t, statetest.Firsts(3, 4, 5))
}
