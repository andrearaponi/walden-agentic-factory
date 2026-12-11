package telemetry_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readTelemetrySection(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "references", "running.md"))
	if err != nil {
		t.Fatalf("read references/running.md: %v", err)
	}
	content := string(raw)
	_, after, ok := strings.Cut(content, "## 11. Telemetry")
	if !ok {
		t.Fatal("references/running.md missing section ## 11. Telemetry")
	}
	if next := strings.Index(after, "\n## "); next >= 0 {
		return after[:next]
	}
	return after
}

func TestTelemetry_R8_AC1_DocsInputTokenAccounting(t *testing.T) {
	sec := readTelemetrySection(t)
	for _, want := range []string{
		"gen_ai.usage.input_tokens",
		"gen_ai.usage.cache_read.input_tokens",
		"gen_ai.usage.cache_creation.input_tokens",
	} {
		if !strings.Contains(sec, want) {
			t.Fatalf("section 11 missing %q", want)
		}
	}
	lower := strings.ToLower(sec)
	if !strings.Contains(lower, "parts of `gen_ai.usage.input_tokens`") &&
		!strings.Contains(lower, "included in `gen_ai.usage.input_tokens`") {
		t.Fatal("section 11 does not state that cache token counts are part of gen_ai.usage.input_tokens")
	}
}

func TestTelemetry_R8_AC2_DocsAgentNameAlias(t *testing.T) {
	sec := readTelemetrySection(t)
	for _, want := range []string{"agent.name", "gen_ai.agent.name", "alias"} {
		if !strings.Contains(strings.ToLower(sec), want) {
			t.Fatalf("section 11 missing %q", want)
		}
	}
}

func TestTelemetry_R8_AC3_DocsResourceAttributes(t *testing.T) {
	sec := readTelemetrySection(t)
	for _, want := range []string{
		"service.version",
		"telemetry.sdk.name",
		"telemetry.sdk.language",
		"telemetry.sdk.version",
		"deployment.environment.name",
		"os.type",
		"host.arch",
		"factory.base_commit",
	} {
		if !strings.Contains(sec, want) {
			t.Fatalf("section 11 missing resource attribute %q", want)
		}
	}
}

func TestTelemetry_R8_AC4_DocsUserAndHomeRedaction(t *testing.T) {
	sec := readTelemetrySection(t)
	for _, want := range []string{"<user>", "/home/", "/Users/"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("section 11 missing %q", want)
		}
	}
	if !strings.Contains(strings.ToLower(sec), "session") {
		t.Fatal("section 11 does not mention session folder names")
	}
}

func TestTelemetry_R8_AC5_DocsAttributeCapsAndTruncation(t *testing.T) {
	sec := readTelemetrySection(t)
	for _, want := range []string{
		"gen_ai.tool.call.arguments",
		"gen_ai.tool.call.result",
		"4 KB",
		"factory.thinking",
		"2 KB",
		"64 KB",
		"truncated",
		"factory.attr.truncated_fields",
		"original_bytes",
	} {
		if !strings.Contains(sec, want) {
			t.Fatalf("section 11 missing %q", want)
		}
	}
}
