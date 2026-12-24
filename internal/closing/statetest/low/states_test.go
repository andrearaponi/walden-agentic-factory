// Package low_test has the first closes with no stored choice, off and
// metadata.
package low_test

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

// The first closes with no stored choice, off and metadata: 648 combinations.
func TestLaunchSafetyStatesLow(t *testing.T) {
	rounds := statetest.NewRounds(t, telemetrytest.BuildProgram(t), "../../../..", statetest.PerProcessor())
	rounds.Check(t, statetest.Firsts(0, 1, 2))
}
