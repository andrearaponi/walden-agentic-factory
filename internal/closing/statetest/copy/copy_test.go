// Package copy_test is the negative control of the states around the close.
package copy_test

import (
	"os"
	"path/filepath"
	"strings"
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

// A close with one more condition of its own, which skips the export of full
// in silence, is caught: by the first closes and by the second ones.
func TestLaunchSafetyStatesCopy(t *testing.T) {
	const file = "internal/closing/telemetry.go"
	content, err := os.ReadFile(filepath.Join("..", "..", "..", "..", file))
	if err != nil {
		t.Fatal(err)
	}
	const before = "\tif _, refusal := telemetry.SendSettings("
	const condition = "\tif telemetry.ChoiceOf(telemetry.ReadSettings(f.Dir, telemetry.Options{})).Capture == round.CaptureFull {\n\t\treturn\n\t}\n"
	const imported = "\t\"github.com/andrearaponi/walden-agentic-factory/internal/round\"\n"
	changed := string(content)
	if strings.Count(changed, before) != 1 || strings.Count(changed, imported) != 1 {
		t.Fatalf("%s no longer has the place of the condition once", file)
	}
	changed = strings.Replace(changed, before, condition+before, 1)

	program := telemetrytest.BuildCopy(t, "./cmd/factory", map[string]string{file: changed})
	rounds := statetest.NewRounds(t, program, "../../../..", 1)
	for kind, cases := range map[string][]statetest.Case{
		"first closes":  statetest.Firsts(0, 1, 2, 3, 4, 5),
		"second closes": statetest.Seconds(),
	} {
		difference := rounds.Difference(cases)
		if difference == "" {
			t.Errorf("the %s do not see the condition that the copy adds", kind)
		}
		t.Logf("%s: %s", kind, difference)
	}
}
