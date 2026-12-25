package telemetry_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

const (
	twinLaunch    = "0123456789abcdef0123456789abcdef"
	twinCollector = "http://127.0.0.1:4318"
	otherTwin     = "http://127.0.0.1:4319"
	beyondTwin    = "beyond its twin"
)

func twinChoice(collector, capture string) *round.Choice {
	if collector == "" {
		return &round.Choice{}
	}
	return &round.Choice{On: true, Collector: collector, Capture: capture}
}

type twinRound struct {
	t   *testing.T
	dir string
}

func newTwinRound(t *testing.T) *twinRound {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &twinRound{t: t, dir: dir}
	folder := &round.Folder{Dir: dir, RealDir: dir}
	lock, err := folder.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	register, err := lock.Load("core-twin")
	if err != nil {
		t.Fatal(err)
	}
	register.Members["wf-impl"] = round.Launch{ID: twinLaunch, Role: "implementer", Kind: "pi", Program: "/bin/sh", Phase: round.Reserved}
	if err := lock.Save(register); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *twinRound) write(name, content string) {
	r.t.Helper()
	path := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *twinRound) store(parts round.StoredParts) {
	r.t.Helper()
	content, err := parts.Encode()
	if err != nil {
		r.t.Fatal(err)
	}
	r.write(filepath.Join("state", round.ChoiceDir, round.ChoiceFile), string(content))
}

// maySend is what a command may send with: off for a refusal and for settings
// that are off.
func (r *twinRound) maySend(env map[string]string) round.Choice {
	options := telemetry.Options{LookupEnv: func(name string) (string, bool) {
		value, ok := env[name]
		return value, ok
	}}
	settings, err := telemetry.SendSettings(r.dir, options, telemetry.SendCommand)
	if err != nil || telemetry.DisabledReason(settings) != "" {
		return round.Choice{}
	}
	capture := round.CaptureMetadata
	if settings.Capture == round.CaptureFull {
		capture = round.CaptureFull
	}
	return round.Choice{On: true, Collector: round.CollectorOf(settings.Endpoint), Capture: capture}
}

// TestLaunchSafetyTwins runs the same records and the same command twice: with
// the confirmed choice alone, and with a tentative choice or a limit beside it.
// What the second may send never goes beyond the first.
func TestLaunchSafetyTwins(t *testing.T) {
	r := newTwinRound(t)
	endpoint := `OTEL_EXPORTER_OTLP_ENDPOINT="` + twinCollector + "\"\n"
	full := "FACTORY_OTEL_CAPTURE=\"full\"\n"
	plans := []string{
		"off",
		"on, " + twinCollector + ", metadata",
		"on, " + twinCollector + ", full",
	}
	lines := []string{"", endpoint, endpoint + full, endpoint + full + "OTEL_SDK_DISABLED=\"true\"\n"}
	earlier := []*round.Choice{
		nil,
		twinChoice("", ""),
		twinChoice(twinCollector, round.CaptureMetadata),
		twinChoice(twinCollector, round.CaptureFull),
		twinChoice(otherTwin, round.CaptureMetadata),
	}
	takeAway := []*round.Choice{
		twinChoice("", ""),
		twinChoice(twinCollector, round.CaptureMetadata),
		twinChoice(twinCollector, round.CaptureFull),
		twinChoice(otherTwin, round.CaptureFull),
	}
	environments := []map[string]string{
		{},
		{"FACTORY_OTEL_CAPTURE": "full"},
		{"OTEL_EXPORTER_OTLP_ENDPOINT": twinCollector},
		{"OTEL_EXPORTER_OTLP_ENDPOINT": twinCollector, "FACTORY_OTEL_CAPTURE": "full"},
		{"OTEL_EXPORTER_OTLP_ENDPOINT": otherTwin},
		{"OTEL_EXPORTER_OTLP_ENDPOINT": twinCollector, "OTEL_SDK_DISABLED": "true"},
	}

	cases, sending, takenAway := 0, 0, 0
	for _, plan := range plans {
		r.write("PLAN.md", "# Plan\n\n## Goal\n\n- **Telemetry:** "+plan+"\n")
		for _, set := range lines {
			r.write("factory.env", "ROUND=twins\n"+set)
			for _, confirmed := range earlier {
				for _, less := range takeAway {
					for _, asLimit := range []bool{false, true} {
						beside := round.StoredParts{Confirmed: confirmed}
						if asLimit {
							beside.Limit = less
						} else {
							beside.Tentative = &round.TentativeChoice{Choice: *less, File: ".start-1-twin"}
						}
						for _, environment := range environments {
							for _, worker := range []bool{true, false} {
								env := map[string]string{}
								for name, value := range environment {
									env[name] = value
								}
								if worker {
									env[round.LaunchEnv] = twinLaunch
								}
								r.store(round.StoredParts{Confirmed: confirmed})
								twin := r.maySend(env)
								r.store(beside)
								got := r.maySend(env)

								cases++
								if twin.On {
									sending++
									if !got.Same(twin) {
										takenAway++
									}
								}
								if got.Widens(twin) {
									t.Fatalf("%s: plan %q, lines %q, confirmed %+v, beside %+v (limit %v), env %v: may send %+v, the twin %+v",
										beyondTwin, plan, set, confirmed, *less, asLimit, env, got, twin)
								}
							}
						}
					}
				}
			}
		}
	}
	t.Logf("%d pairs, %d twins that send, %d of them with less beside", cases, sending, takenAway)
	if sending == 0 || takenAway == 0 {
		t.Fatalf("the check is empty: %d twins send, %d with less beside", sending, takenAway)
	}
}

// TestLaunchSafetyTwinCopy gives the twin check a source that takes the lesser
// of two choices before it asks whether the active one is supported. The check
// must catch it.
func TestLaunchSafetyTwinCopy(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "internal", "round", "settings.go")
	content, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	asked := "choice = supportedOrOff(*parts.Confirmed)"
	if strings.Count(string(content), asked) != 1 {
		t.Fatalf("%s does not hold %q once", source, asked)
	}
	dir := t.TempDir()
	mutated := filepath.Join(dir, "settings.go")
	if err := os.WriteFile(mutated, []byte(strings.Replace(string(content), asked, "choice = *parts.Confirmed", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]any{"Replace": map[string]string{source: mutated}})
	if err != nil {
		t.Fatal(err)
	}
	overlayFile := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlayFile, overlay, 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute) // clock-bound
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-timeout", "2m", "-overlay", overlayFile,
		"-run", "^TestLaunchSafetyTwins$", "./internal/telemetry/")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("the check passed on the copy:\n%s", out)
	}
	if !strings.Contains(string(out), beyondTwin) {
		t.Fatalf("the check failed on the copy for another reason: %v\n%s", err, out)
	}
}
