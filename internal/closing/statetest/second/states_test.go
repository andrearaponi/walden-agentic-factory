// Package second_test has the second closes.
package second_test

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

// The 36 second closes, and each again with a yes and with no PLAN.md at the
// first close.
func TestLaunchSafetyStatesSecond(t *testing.T) {
	rounds := statetest.NewRounds(t, telemetrytest.BuildProgram(t), "../../../..", statetest.PerProcessor())
	rounds.Check(t, statetest.Seconds())
}
