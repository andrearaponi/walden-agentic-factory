package telemetrytest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const telemetryLabel = "- **Telemetry:**"

var replaceableAnswer = regexp.MustCompile(`^- \*\*Telemetry:\*\* (<.*|on, \S+, (metadata|full))$`)

// Yes does in the set-up of a test what an operator does before a round sends:
// it writes the yes to a collector and a capture mode in PLAN.md, and the
// lines that record them in factory.env. The test gives a loopback collector.
func Yes(t testing.TB, factoryDir, collector, capture string) {
	t.Helper()
	if err := SayYes(factoryDir, collector, capture); err != nil {
		t.Fatal(err)
	}
}

// SayYes is Yes for a set-up that returns its errors.
func SayYes(factoryDir, collector, capture string) error {
	planPath := filepath.Join(factoryDir, "PLAN.md")
	plan, err := os.ReadFile(planPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	answered, err := planWithYes(string(plan), telemetryLabel+" on, "+collector+", "+capture)
	if err != nil {
		return err
	}
	if err := os.WriteFile(planPath, []byte(answered), 0o644); err != nil {
		return err
	}

	lines := `OTEL_EXPORTER_OTLP_ENDPOINT="` + collector + "\"\n"
	if capture == "full" {
		lines += "FACTORY_OTEL_CAPTURE=\"full\"\n"
	}
	envPath := filepath.Join(factoryDir, "factory.env")
	env, err := os.ReadFile(envPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(env) > 0 && env[len(env)-1] != '\n' {
		env = append(env, '\n')
	}
	return os.WriteFile(envPath, append(env, lines...), 0o644)
}

// planWithYes fills in the untouched line of the template, replaces a yes, or
// adds the line under ## Goal when the plan has no Telemetry line. Beside any
// other Telemetry line it fails, because two lines are no yes.
func planWithYes(plan, yes string) (string, error) {
	var lines []string
	if plan != "" {
		lines = strings.Split(strings.TrimSuffix(plan, "\n"), "\n")
	}
	found := -1
	for i, line := range lines {
		if !strings.HasPrefix(line, telemetryLabel) {
			continue
		}
		if found >= 0 {
			return "", errors.New("the plan has more than one Telemetry line")
		}
		if strings.HasPrefix(line, telemetryLabel+" <") {
			// The line of the template ends with a sentence after its brackets.
			found = i
			continue
		}
		if !replaceableAnswer.MatchString(line) {
			return "", errors.New("the plan has a Telemetry line with another answer: " + line)
		}
		found = i
	}
	if found >= 0 {
		lines[found] = yes
		return strings.Join(lines, "\n") + "\n", nil
	}
	for i, line := range lines {
		if strings.TrimSpace(line) == "## Goal" {
			lines = append(lines[:i+1], append([]string{"", yes}, lines[i+1:]...)...)
			return strings.Join(lines, "\n") + "\n", nil
		}
	}
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	return strings.Join(append(lines, "## Goal", "", yes), "\n") + "\n", nil
}
