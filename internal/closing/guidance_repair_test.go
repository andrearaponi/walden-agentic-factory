package closing

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// The warning of close proposes a yes, and a command after it, only for an
// address that the lines of consent can hold: an address can be printable and
// not fit in them. All in memory: nothing is sent and no words of the warning
// are run.
func TestCloseWarningAddressThatNoYesNames(t *testing.T) {
	const (
		fits   = "http://127.0.0.1:4318"
		blank  = "http://my host:4318"
		asks   = "only when the operator says yes"
		quoted = `"http://127.0.0.1:4318"`
		noLine = "does not fit in a Telemetry line or in a line of factory.env"
	)
	warn := func(t *testing.T, answer, address string, recorded map[string]string, active round.Active) string {
		t.Helper()
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "PLAN.md"), "## Goal\n\n"+answer+"\n")
		records := round.Records{Plan: round.ReadPlanAnswer(dir), Recorded: recorded, Active: active}
		c := round.Choice{On: true, Collector: address, Capture: round.CaptureMetadata}
		refusal := records.MaySend(c)
		if refusal == nil {
			t.Fatalf("%s is allowed", address)
		}
		return exportWarning(dir, records, c, refusal, func(string) (string, bool) { return "", false })
	}
	off := round.TelemetryLabel + " off"
	yes := func(address string) string {
		return round.TelemetryLabel + " on, " + address + ", " + round.CaptureMetadata
	}
	// nothing is what a warning may not hold where no yes can name the address.
	nothing := func(t *testing.T, address, warning string) {
		t.Helper()
		if !strings.Contains(warning, noLine) {
			t.Errorf("the warning does not say why: %q", warning)
		}
		for _, words := range []string{asks, "write in factory.env", yes(address), exportCommand, "opened again"} {
			if strings.Contains(warning, words) {
				t.Errorf("the warning holds %q: %q", words, warning)
			}
		}
	}

	t.Run("a blank in the address", func(t *testing.T) {
		nothing(t, blank, warn(t, off, blank, map[string]string{}, round.Active{}))
	})

	// The parser of a yes takes the quotes, and factory.env would not.
	t.Run("an address in quotes", func(t *testing.T) {
		if _, _, ok := round.ReadsAsYes(yes(quoted)); !ok {
			t.Fatal("the line of a yes does not take the address")
		}
		nothing(t, quoted, warn(t, off, quoted, map[string]string{}, round.Active{}))
	})

	t.Run("a blank, and a round that was started off", func(t *testing.T) {
		stored := round.Active{State: round.ChoiceStored, Parts: round.StoredParts{Confirmed: &round.Choice{}}}
		nothing(t, blank, warn(t, off, blank, map[string]string{}, stored))
	})

	t.Run("an address that fits", func(t *testing.T) {
		warning := warn(t, off, fits, map[string]string{}, round.Active{})
		for _, words := range []string{asks, "`" + yes(fits) + "`", exportCommand} {
			if !strings.Contains(warning, words) {
				t.Fatalf("the warning does not hold %q: %q", words, warning)
			}
		}
		// The line and the setting that it asks for are what the rule takes.
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "PLAN.md"), "## Goal\n\n"+yes(fits)+"\n")
		records := round.Records{Plan: round.ReadPlanAnswer(dir), Recorded: map[string]string{settingEndpoint: fits}}
		if refusal := records.MaySend(round.Choice{On: true, Collector: fits, Capture: round.CaptureMetadata}); refusal != nil {
			t.Fatalf("after what the warning asks for: %v", refusal)
		}
	})

	t.Run("a choice that the records allow comes first", func(t *testing.T) {
		warning := warn(t, yes(fits), blank, map[string]string{settingEndpoint: fits}, round.Active{})
		if !strings.Contains(warning, "The records of the round allow "+fits) || !strings.Contains(warning, exportCommand) {
			t.Fatalf("the allowed choice is not offered: %q", warning)
		}
		if strings.Contains(warning, noLine) || strings.Contains(warning, asks) {
			t.Fatalf("the warning goes on after the allowed choice: %q", warning)
		}
	})
}
