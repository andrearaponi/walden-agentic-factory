package telemetry_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func readSkillVersionIndependent(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "SKILL.md"))
	if err != nil {
		t.Fatalf("read SKILL.md: %v", err)
	}
	content := string(raw)
	front, _, ok := strings.Cut(strings.TrimPrefix(content, "---\n"), "\n---")
	if !ok {
		t.Fatal("SKILL.md missing front matter")
	}
	inMeta := false
	for _, line := range strings.Split(front, "\n") {
		if !strings.HasPrefix(line, " ") {
			inMeta = strings.TrimSpace(line) == "metadata:"
			continue
		}
		if inMeta {
			if val, found := strings.CutPrefix(strings.TrimSpace(line), "version:"); found {
				v := strings.Trim(strings.TrimSpace(val), `"'`)
				if v != "" {
					return v
				}
			}
		}
	}
	t.Fatal("metadata.version not found in SKILL.md")
	return ""
}

func postEmptyTraces(t *testing.T, dir string, env map[string]string, opts telemetry.Options) (*telemetry.Config, string) {
	t.Helper()
	opts.LookupEnv = makeEnvLookup(env)
	cfg := telemetry.NewConfig(dir, telemetry.ReadSettings(dir, opts), opts)
	detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []any{}, cfg), cfg)
	return cfg, detail
}

func TestTelemetry_R2_AC4_EndpointTrailingSlashAndPath(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL + "/",
	}, telemetry.Options{}); detail != "" {
		t.Fatalf("trailing slash post failed: %s", detail)
	}
	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL + "/otlp",
	}, telemetry.Options{}); detail != "" {
		t.Fatalf("subpath post failed: %s", detail)
	}

	reqs := col.Requests()
	if len(reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(reqs))
	}
	if reqs[0].Path != "/v1/traces" {
		t.Fatalf("req[0].Path = %q, want /v1/traces", reqs[0].Path)
	}
	if reqs[1].Path != "/otlp/v1/traces" {
		t.Fatalf("req[1].Path = %q, want /otlp/v1/traces", reqs[1].Path)
	}
}

func TestTelemetry_R2_AC5_GzipDefaultAndExplicit(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	for _, comp := range []string{"", "gzip"} {
		env := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL}
		if comp != "" {
			env["OTEL_EXPORTER_OTLP_COMPRESSION"] = comp
		}
		if _, detail := postEmptyTraces(t, dir, env, telemetry.Options{}); detail != "" {
			t.Fatalf("compression=%q failed: %s", comp, detail)
		}
	}

	reqs := col.Requests()
	if len(reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(reqs))
	}
	for i, req := range reqs {
		if ce := req.Headers.Get("Content-Encoding"); ce != "gzip" {
			t.Fatalf("req[%d] Content-Encoding = %q, want gzip", i, ce)
		}
		var rawCheck map[string]any
		if err := json.Unmarshal(req.RawBody, &rawCheck); err == nil {
			t.Fatalf("req[%d] raw body parsed as JSON; expected gzip-compressed bytes", i)
		}
		if req.Body == nil || req.Body["resourceSpans"] == nil {
			t.Fatalf("req[%d] decoded body missing resourceSpans: %v", i, req.Body)
		}
	}
}

func TestTelemetry_R2_AC6_CompressionNone(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":    col.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION": "none",
	}, telemetry.Options{}); detail != "" {
		t.Fatalf("compression=none failed: %s", detail)
	}

	reqs := col.Requests()
	if len(reqs) != 1 {
		t.Fatalf("got %d requests, want 1", len(reqs))
	}
	if ce := reqs[0].Headers.Get("Content-Encoding"); ce != "" {
		t.Fatalf("Content-Encoding = %q, want empty", ce)
	}
	var parsed map[string]any
	if err := json.Unmarshal(reqs[0].RawBody, &parsed); err != nil {
		t.Fatalf("raw body failed JSON parse: %v", err)
	}
	if parsed["resourceSpans"] == nil {
		t.Fatalf("raw JSON missing resourceSpans: %v", parsed)
	}
}

func TestTelemetry_R2_AC7_HeadersAndBasicAuth(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	authURL := strings.Replace(col.URL, "http://", "http://alice:s3cr3t%20pw@", 1)
	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": authURL,
		"OTEL_EXPORTER_OTLP_HEADERS":  "x-one=a%20b,x-two=a%20b+c",
	}, telemetry.Options{}); detail != "" {
		t.Fatalf("headers/basic post failed: %s", detail)
	}
	// Explicit Authorization header must win over URL Basic auth userinfo.
	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": authURL,
		"OTEL_EXPORTER_OTLP_HEADERS":  "Authorization=Bearer%20custom-tok,x-one=ok",
	}, telemetry.Options{}); detail != "" {
		t.Fatalf("explicit authorization post failed: %s", detail)
	}

	reqs := col.Requests()
	if len(reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(reqs))
	}
	if got := reqs[0].Headers.Get("X-One"); got != "a b" {
		t.Fatalf("x-one = %q, want \"a b\"", got)
	}
	if got := reqs[0].Headers.Get("X-Two"); got != "a b+c" {
		t.Fatalf("x-two = %q, want \"a b+c\" (+ kept literal even alongside %%20)", got)
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:s3cr3t pw"))
	if got := reqs[0].Headers.Get("Authorization"); got != wantAuth {
		t.Fatalf("Authorization = %q, want %q", got, wantAuth)
	}
	if svc := telemetrytest.ResourceAttrs(reqs[0])["service.name"]; svc != "walden-agentic-factory" {
		t.Fatalf("service.name = %q, want walden-agentic-factory", svc)
	}
	if got := reqs[1].Headers.Get("Authorization"); got != "Bearer custom-tok" {
		t.Fatalf("explicit Authorization = %q, want \"Bearer custom-tok\" (must not be overwritten by URL Basic auth)", got)
	}
}

func TestTelemetry_R2_AC8_TimeoutDefaultAndEnforcement(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	dir := t.TempDir()

	// Verify default 10000 ms for unset, 0, negative, and non-numeric values.
	for _, raw := range []string{"", "0", "-5", "abc", "12.5"} {
		opts := telemetry.Options{
			LookupEnv: makeEnvLookup(map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT": "http://127.0.0.1:4318",
				"OTEL_EXPORTER_OTLP_TIMEOUT":  raw,
			}),
		}
		cfg := telemetry.NewConfig(dir, telemetry.ReadSettings(dir, opts), opts)
		if cfg.TimeoutMS != 10000 {
			t.Fatalf("timeout %q -> TimeoutMS=%d, want 10000", raw, cfg.TimeoutMS)
		}
	}

	// Verify active timeout against a blocked collector using Release channel.
	col := telemetrytest.NewCollector(t)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	col.SetBlock(started, release)

	const shortTimeout = 50 * time.Millisecond // clock-bound
	opts := telemetry.Options{
		LookupEnv: makeEnvLookup(map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
			"OTEL_EXPORTER_OTLP_TIMEOUT":  "50",
		}),
	}
	cfg := telemetry.NewConfig(dir, telemetry.ReadSettings(dir, opts), opts)
	if cfg.TimeoutMS != int(shortTimeout/time.Millisecond) {
		t.Fatalf("TimeoutMS = %d, want 50", cfg.TimeoutMS)
	}
	detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []any{}, cfg), cfg)
	if !strings.Contains(detail, "traces") || !strings.Contains(detail, "timed out") {
		t.Fatalf("detail = %q, want traces + timed out", detail)
	}
	if len(col.Requests()) != 1 {
		t.Fatalf("collector saw %d requests, want 1", len(col.Requests()))
	}
}

func TestTelemetry_R2_AC9_ServiceNameDefaultAndCustom(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}
	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		"OTEL_SERVICE_NAME":           "custom-factory",
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}

	reqs := col.Requests()
	if got := telemetrytest.ResourceAttrs(reqs[0])["service.name"]; got != "walden-agentic-factory" {
		t.Fatalf("default service.name = %q, want walden-agentic-factory", got)
	}
	if got := telemetrytest.ResourceAttrs(reqs[1])["service.name"]; got != "custom-factory" {
		t.Fatalf("custom service.name = %q, want custom-factory", got)
	}
}

func TestTelemetry_R2_AC10_ResourceAttributesAndServiceNamePrecedence(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		"OTEL_RESOURCE_ATTRIBUTES":    "deployment.environment=test,team=a%2Cb,service.name=ignored",
		"OTEL_SERVICE_NAME":           "chosen",
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}

	req := col.Requests()[0]
	attrs := telemetrytest.ResourceAttrs(req)
	if attrs["deployment.environment"] != "test" {
		t.Fatalf("deployment.environment = %q, want test", attrs["deployment.environment"])
	}
	if attrs["team"] != "a,b" {
		t.Fatalf("team = %q, want a,b", attrs["team"])
	}
	if attrs["service.name"] != "chosen" {
		t.Fatalf("service.name = %q, want chosen", attrs["service.name"])
	}

	// Ensure service.name appears exactly once in the resource attribute slice.
	rs := req.Body["resourceSpans"].([]any)[0].(map[string]any)
	rawAttrs := rs["resource"].(map[string]any)["attributes"].([]any)
	count := 0
	for _, a := range rawAttrs {
		if a.(map[string]any)["key"] == "service.name" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("service.name appeared %d times, want 1", count)
	}
}

func TestTelemetry_R2_AC11_RoundIDAndRoundNameNotOverridden(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)

	dirWith := t.TempDir()
	if err := os.WriteFile(filepath.Join(dirWith, "factory.env"), []byte("ROUND=r-eleven\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirWithout := t.TempDir()

	realWith, _ := filepath.EvalSymlinks(dirWith)
	realWithout, _ := filepath.EvalSymlinks(dirWithout)
	wantWith := independentSHA("walden-agentic-factory/round\x00"+realWith+"\x00r-eleven", 16)
	wantWithout := independentSHA("walden-agentic-factory/round\x00"+realWithout+"\x00", 16)

	if _, detail := postEmptyTraces(t, dirWith, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		"OTEL_RESOURCE_ATTRIBUTES":    "factory.round.id=forged",
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}
	if _, detail := postEmptyTraces(t, dirWithout, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		"OTEL_RESOURCE_ATTRIBUTES":    "factory.round.id=forged",
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}

	reqs := col.Requests()
	attrsWith := telemetrytest.ResourceAttrs(reqs[0])
	if attrsWith["factory.round.id"] != wantWith {
		t.Fatalf("with ROUND: factory.round.id = %q, want %q", attrsWith["factory.round.id"], wantWith)
	}
	if attrsWith["factory.round.name"] != "r-eleven" {
		t.Fatalf("with ROUND: factory.round.name = %q, want r-eleven", attrsWith["factory.round.name"])
	}

	attrsWithout := telemetrytest.ResourceAttrs(reqs[1])
	if attrsWithout["factory.round.id"] != wantWithout {
		t.Fatalf("without ROUND: factory.round.id = %q, want %q", attrsWithout["factory.round.id"], wantWithout)
	}
	if _, present := attrsWithout["factory.round.name"]; present {
		t.Fatalf("without ROUND: unexpected factory.round.name = %q", attrsWithout["factory.round.name"])
	}
}

func TestTelemetry_R2_AC13_SDKAttributesGoAndVersion(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	wantVer := readSkillVersionIndependent(t)

	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}

	attrs := telemetrytest.ResourceAttrs(col.Requests()[0])
	if attrs["telemetry.sdk.name"] != "walden-agentic-factory" {
		t.Fatalf("telemetry.sdk.name = %q, want walden-agentic-factory", attrs["telemetry.sdk.name"])
	}
	if attrs["telemetry.sdk.language"] != "go" {
		t.Fatalf("telemetry.sdk.language = %q, want go", attrs["telemetry.sdk.language"])
	}
	if attrs["telemetry.sdk.version"] != wantVer {
		t.Fatalf("telemetry.sdk.version = %q, want %q", attrs["telemetry.sdk.version"], wantVer)
	}
}

func TestTelemetry_R2_AC14_DeploymentEnvironmentDefault(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	// 1. Default
	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}
	// 2. deployment.environment.name=staging
	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		"OTEL_RESOURCE_ATTRIBUTES":    "deployment.environment.name=staging",
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}
	// 3. deployment.environment=test (no deployment.environment.name)
	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		"OTEL_RESOURCE_ATTRIBUTES":    "deployment.environment=test",
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}

	reqs := col.Requests()
	a0 := telemetrytest.ResourceAttrs(reqs[0])
	if a0["deployment.environment.name"] != "local" {
		t.Fatalf("default deployment.environment.name = %q, want local", a0["deployment.environment.name"])
	}
	a1 := telemetrytest.ResourceAttrs(reqs[1])
	if a1["deployment.environment.name"] != "staging" {
		t.Fatalf("staging deployment.environment.name = %q, want staging", a1["deployment.environment.name"])
	}
	a2 := telemetrytest.ResourceAttrs(reqs[2])
	if a2["deployment.environment"] != "test" {
		t.Fatalf("deployment.environment = %q, want test", a2["deployment.environment"])
	}
	if _, ok := a2["deployment.environment.name"]; ok {
		t.Fatalf("deployment.environment.name should be omitted when deployment.environment is set")
	}
}

func TestTelemetry_R2_AC15_OSAndHostArch(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	// Real host check
	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}
	hostAttrs := telemetrytest.ResourceAttrs(col.Requests()[0])
	if hostAttrs["os.type"] != strings.ToLower(runtime.GOOS) {
		t.Fatalf("host os.type = %q, want %q", hostAttrs["os.type"], strings.ToLower(runtime.GOOS))
	}
	if hostAttrs["host.arch"] == "" {
		t.Fatal("host host.arch is empty")
	}

	// Table check via Options.OS / Options.Arch seams
	cases := []struct {
		osIn, archIn     string
		wantOS, wantArch string
	}{
		{"Linux", "x86_64", "linux", "amd64"},
		{"linux", "amd64", "linux", "amd64"},
		{"Darwin", "arm64", "darwin", "arm64"},
		{"linux", "aarch64", "linux", "arm64"},
		{"linux", "386", "linux", "x86"},
		{"linux", "i686", "linux", "x86"},
		{"linux", "arm", "linux", "arm32"},
		{"linux", "armv7l", "linux", "arm32"},
		{"linux", "ppc64le", "linux", "ppc64"},
		{"linux", "s390x", "linux", "s390x"},
	}
	for _, tc := range cases {
		col.Reset()
		if _, detail := postEmptyTraces(t, dir, map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		}, telemetry.Options{OS: tc.osIn, Arch: tc.archIn}); detail != "" {
			t.Fatal(detail)
		}
		attrs := telemetrytest.ResourceAttrs(col.Requests()[0])
		if attrs["os.type"] != tc.wantOS || attrs["host.arch"] != tc.wantArch {
			t.Fatalf("(%s, %s) -> os.type=%q host.arch=%q, want (%q, %q)",
				tc.osIn, tc.archIn, attrs["os.type"], attrs["host.arch"], tc.wantOS, tc.wantArch)
		}
	}
}

func TestTelemetry_R2_AC16_BaseCommitFromOrigin(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)

	// 1. Valid commit with trailing note
	dirValid := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirValid, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirValid, "state", "origin"),
		[]byte("product-commit: e2e6cd9, with changes that are not committed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Non-hex commit text
	dirInvalid := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirInvalid, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirInvalid, "state", "origin"),
		[]byte("product-commit: not a repository\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Missing state/origin
	dirMissing := t.TempDir()

	for _, d := range []string{dirValid, dirInvalid, dirMissing} {
		if _, detail := postEmptyTraces(t, d, map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		}, telemetry.Options{}); detail != "" {
			t.Fatalf("dir=%s post failed: %s", d, detail)
		}
	}

	reqs := col.Requests()
	if got := telemetrytest.ResourceAttrs(reqs[0])["factory.base_commit"]; got != "e2e6cd9" {
		t.Fatalf("valid origin factory.base_commit = %q, want e2e6cd9", got)
	}
	if _, ok := telemetrytest.ResourceAttrs(reqs[1])["factory.base_commit"]; ok {
		t.Fatal("invalid origin should not set factory.base_commit")
	}
	if _, ok := telemetrytest.ResourceAttrs(reqs[2])["factory.base_commit"]; ok {
		t.Fatal("missing origin should not set factory.base_commit")
	}
}

func TestTelemetry_R2_AC17_ResourceAttributesOverrideDetected(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	if _, detail := postEmptyTraces(t, dir, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		"OTEL_RESOURCE_ATTRIBUTES":    "service.version=9.9.9,os.type=plan9",
	}, telemetry.Options{}); detail != "" {
		t.Fatal(detail)
	}

	attrs := telemetrytest.ResourceAttrs(col.Requests()[0])
	if attrs["service.version"] != "9.9.9" {
		t.Fatalf("service.version = %q, want 9.9.9", attrs["service.version"])
	}
	if attrs["os.type"] != "plan9" {
		t.Fatalf("os.type = %q, want plan9", attrs["os.type"])
	}
	if attrs["telemetry.sdk.name"] != "walden-agentic-factory" {
		t.Fatalf("telemetry.sdk.name = %q, want walden-agentic-factory", attrs["telemetry.sdk.name"])
	}
	if attrs["telemetry.sdk.language"] != "go" {
		t.Fatalf("telemetry.sdk.language = %q, want go", attrs["telemetry.sdk.language"])
	}
	if attrs["deployment.environment.name"] != "local" {
		t.Fatalf("deployment.environment.name = %q, want local", attrs["deployment.environment.name"])
	}
	if attrs["host.arch"] == "" {
		t.Fatal("host.arch should remain populated")
	}
}
