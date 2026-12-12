package setup

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

var otelSettingEnvKeys = []string{
	"OTEL_EXPORTER_OTLP_ENDPOINT",
	"OTEL_EXPORTER_OTLP_HEADERS",
	"OTEL_EXPORTER_OTLP_COMPRESSION",
	"OTEL_EXPORTER_OTLP_TIMEOUT",
	"OTEL_SERVICE_NAME",
	"OTEL_RESOURCE_ATTRIBUTES",
	"OTEL_SDK_DISABLED",
	"FACTORY_OTEL_CAPTURE",
}

func buildFactoryForOtelDocs(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "factory")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/factory")
	cmd.Dir = repoRoot(t)
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/factory: %v\n%s", err, out)
	}
	return bin
}

func scrubbedOtelEnv() []string {
	drop := make(map[string]bool, len(otelSettingEnvKeys))
	for _, k := range otelSettingEnvKeys {
		drop[k] = true
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if ok && drop[k] {
			continue
		}
		env = append(env, kv)
	}
	return env
}

func TestOtelDocs_R1_AC1_DefaultDisabled(t *testing.T) {
	unsetEnvForTest(t, otelSettingEnvKeys...)

	skill := repoRoot(t)
	bin := buildFactoryForOtelDocs(t)
	dir := filepath.Join(t.TempDir(), "r-disabled")

	var out, errBuf bytes.Buffer
	if err := Run(Options{
		Mode:       ModeRound,
		Dir:        dir,
		Name:       "r-disabled",
		Prefix:     "t",
		Skill:      skill,
		Executable: bin,
		Stdout:     &out,
		Stderr:     &errBuf,
	}); err != nil {
		t.Fatalf("setup.Run: %v\nstderr=%s", err, errBuf.String())
	}

	cmd := exec.Command(filepath.Join(dir, "bin", "factory"), "telemetry", "status")
	cmd.Dir = dir
	cmd.Env = scrubbedOtelEnv()
	statusOut, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bin/factory telemetry status: %v\n%s", err, statusOut)
	}
	got := string(statusOut)
	if !strings.Contains(got, "disabled") || !strings.Contains(got, "OTEL_EXPORTER_OTLP_ENDPOINT") {
		t.Fatalf("telemetry status did not report disabled + OTEL_EXPORTER_OTLP_ENDPOINT:\n%s", got)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "state", "telemetry")); !os.IsNotExist(statErr) {
		t.Fatalf("state/telemetry should not exist when telemetry is disabled (stat err=%v)", statErr)
	}
}

func TestOtelDocs_R1_AC3_TemplateUncommentEnables(t *testing.T) {
	unsetEnvForTest(t, otelSettingEnvKeys...)

	skill := repoRoot(t)
	bin := buildFactoryForOtelDocs(t)
	col := telemetrytest.NewCollector(t)
	dir := filepath.Join(t.TempDir(), "r-enabled")

	var out, errBuf bytes.Buffer
	if err := Run(Options{
		Mode:       ModeRound,
		Dir:        dir,
		Name:       "r-enabled",
		Prefix:     "t",
		Skill:      skill,
		Executable: bin,
		Stdout:     &out,
		Stderr:     &errBuf,
	}); err != nil {
		t.Fatalf("setup.Run: %v\nstderr=%s", err, errBuf.String())
	}

	tplBytes, err := os.ReadFile(filepath.Join(skill, "assets", "factory", "factory.env"))
	if err != nil {
		t.Fatalf("read template factory.env: %v", err)
	}
	var endpointLine string
	for _, line := range strings.Split(string(tplBytes), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") && strings.Contains(trimmed, "OTEL_EXPORTER_OTLP_ENDPOINT=") {
			uncommented := strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			key, _, ok := strings.Cut(uncommented, "=")
			if ok && key == "OTEL_EXPORTER_OTLP_ENDPOINT" {
				endpointLine = key + `="` + col.URL + `"`
				break
			}
		}
	}
	if endpointLine == "" {
		t.Fatal("template assets/factory/factory.env did not contain commented OTEL_EXPORTER_OTLP_ENDPOINT= line")
	}

	envPath := filepath.Join(dir, "factory.env")
	f, err := os.OpenFile(envPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open factory.env: %v", err)
	}
	if _, err := f.WriteString("\n" + endpointLine + "\n"); err != nil {
		_ = f.Close()
		t.Fatalf("append factory.env: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close factory.env: %v", err)
	}

	cmd := exec.Command(filepath.Join(dir, "bin", "factory"), "telemetry", "status")
	cmd.Dir = dir
	cmd.Env = scrubbedOtelEnv()
	statusOut, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bin/factory telemetry status: %v\n%s", err, statusOut)
	}
	got := string(statusOut)
	if !strings.Contains(got, "enabled") || !strings.Contains(got, col.URL) {
		t.Fatalf("telemetry status did not report enabled + %s:\n%s", col.URL, got)
	}
}

func assertFactoryWithTelemetryHelp(t *testing.T, dir string) {
	t.Helper()
	binPath := filepath.Join(dir, "bin", "factory")
	info, err := os.Stat(binPath)
	if err != nil {
		t.Fatalf("stat %s: %v", binPath, err)
	}
	if info.Mode()&0o111 == 0 {
		t.Fatalf("%s is not executable (mode=%o)", binPath, info.Mode())
	}
	cmd := exec.Command(binPath, "telemetry", "--help")
	cmd.Dir = dir
	cmd.Env = scrubbedOtelEnv()
	helpOut, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bin/factory telemetry --help: %v\n%s", err, helpOut)
	}
	got := string(helpOut)
	for _, sub := range []string{"export", "status", "daemon", "stop", "sample"} {
		if !strings.Contains(got, sub) {
			t.Errorf("bin/factory telemetry --help missing subcommand %q:\n%s", sub, got)
		}
	}
}

func TestOtelDocs_R2_AC1_InitCopiesExecutableFactoryWithTelemetry(t *testing.T) {
	skill := repoRoot(t)
	bin := buildFactoryForOtelDocs(t)
	dir := filepath.Join(t.TempDir(), "r-init-bin")

	var out, errBuf bytes.Buffer
	if err := Run(Options{
		Mode:       ModeRound,
		Dir:        dir,
		Name:       "r-init-bin",
		Prefix:     "t",
		Skill:      skill,
		Executable: bin,
		Stdout:     &out,
		Stderr:     &errBuf,
	}); err != nil {
		t.Fatalf("setup.Run: %v\nstderr=%s", err, errBuf.String())
	}
	assertFactoryWithTelemetryHelp(t, dir)
}

func TestOtelDocs_R2_AC2_UpdateScriptsRestoresFactory(t *testing.T) {
	skill := repoRoot(t)
	bin := buildFactoryForOtelDocs(t)
	dir := filepath.Join(t.TempDir(), "r-update-bin")

	var out, errBuf bytes.Buffer
	if err := Run(Options{
		Mode:       ModeRound,
		Dir:        dir,
		Name:       "r-update-bin",
		Prefix:     "t",
		Skill:      skill,
		Executable: bin,
		Stdout:     &out,
		Stderr:     &errBuf,
	}); err != nil {
		t.Fatalf("setup.Run: %v\nstderr=%s", err, errBuf.String())
	}

	binPath := filepath.Join(dir, "bin", "factory")
	if err := os.Remove(binPath); err != nil {
		t.Fatalf("remove bin/factory: %v", err)
	}
	if _, err := os.Stat(binPath); !os.IsNotExist(err) {
		t.Fatalf("expected bin/factory removed")
	}

	out.Reset()
	errBuf.Reset()
	if err := Run(Options{
		Mode:          ModeRound,
		Dir:           dir,
		UpdateScripts: true,
		Skill:         skill,
		Executable:    bin,
		Stdout:        &out,
		Stderr:        &errBuf,
	}); err != nil {
		t.Fatalf("setup.Run --update-scripts: %v\nstderr=%s", err, errBuf.String())
	}
	assertFactoryWithTelemetryHelp(t, dir)
}
