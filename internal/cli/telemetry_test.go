package cli_test

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func clearTelemetryEnv(t *testing.T) {
	t.Helper()
	t.Setenv("NO_PROXY", "127.0.0.1")
	for _, k := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_EXPORTER_OTLP_COMPRESSION",
		"OTEL_EXPORTER_OTLP_TIMEOUT",
		"OTEL_SERVICE_NAME",
		"OTEL_RESOURCE_ATTRIBUTES",
		"OTEL_SDK_DISABLED",
		"FACTORY_OTEL_CAPTURE",
	} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
}

func runCLI(args []string, exe string, now func() time.Time, zone *time.Location, h *herdrtest.Core) (int, string, string) {
	var stdout, stderr bytes.Buffer
	env := cli.Env{
		Args:   args,
		Stdout: &stdout,
		Stderr: &stderr,
		Stdin:  strings.NewReader(""),
		Exe:    exe,
		Now:    now,
		Zone:   zone,
	}
	if h != nil {
		env.Herdr = h
	}
	code := cli.Main(env)
	return code, stdout.String(), stderr.String()
}

func writeCLISpool(t *testing.T, factoryDir, content string) string {
	t.Helper()
	stateDir := filepath.Join(factoryDir, "state", "telemetry")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(stateDir, "events.jsonl")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func readRepoSkillVersion(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	front, _, ok := strings.Cut(strings.TrimPrefix(string(raw), "---\n"), "\n---")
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

func buildFactoryBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "factory")
	cmd := exec.Command("go", "build", "-o", bin, "../../cmd/factory")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build ./cmd/factory failed: %v\n%s", err, out)
	}
	return bin
}

func TestTelemetry_R2_AC12_CompiledBinaryVersion(t *testing.T) {
	clearTelemetryEnv(t)
	wantVer := readRepoSkillVersion(t)
	bin := buildFactoryBinary(t)

	// Isolated factory folder with NO SKILL.md anywhere inside it.
	factoryDir := t.TempDir()
	writeCLISpool(t, factoryDir, `{"v":1,"kind":"span","name":"bin-span","start":100,"end":101}`+"\n")
	col := telemetrytest.NewCollector(t)
	telemetrytest.Yes(t, factoryDir, col.URL, "metadata")

	cmd := exec.Command(bin, "telemetry", "export", "--factory", factoryDir)
	cmd.Dir = factoryDir
	cmd.Env = append(os.Environ(),
		"NO_PROXY=127.0.0.1",
		"OTEL_EXPORTER_OTLP_ENDPOINT="+col.URL,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compiled bin/factory telemetry export failed: %v\n%s", err, out)
	}
	reqs := col.Requests()
	if len(reqs) != 1 {
		t.Fatalf("got %d requests, want 1", len(reqs))
	}
	attrs := telemetrytest.ResourceAttrs(reqs[0])
	if attrs["service.version"] != wantVer {
		t.Fatalf("service.version = %q, want %q", attrs["service.version"], wantVer)
	}
	if attrs["telemetry.sdk.version"] != wantVer {
		t.Fatalf("telemetry.sdk.version = %q, want %q", attrs["telemetry.sdk.version"], wantVer)
	}
	if attrs["telemetry.sdk.language"] != "go" {
		t.Fatalf("telemetry.sdk.language = %q, want go", attrs["telemetry.sdk.language"])
	}
}

func TestTelemetry_R4_AC7_HeaderSecretsAndEndpointPasswordNeverLeak(t *testing.T) {
	clearTelemetryEnv(t)
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	const hdrMarker = "hdr_secret_marker_9988"
	const userHdrMarker = "u_zqxuser_hdr_secret_77"
	const epPassword = "ep_pass_secret_6655"

	authEndpoint := strings.Replace(col.URL, "http://", "http://alice:"+epPassword+"@", 1) + "/" + hdrMarker
	t.Setenv("USER", "zqxuser")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", authEndpoint)
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "x-one="+hdrMarker+",x-two="+userHdrMarker)
	t.Setenv("FACTORY_OTEL_CAPTURE", "full")
	telemetrytest.Yes(t, dir, col.URL+"/"+hdrMarker, "full")

	writeCLISpool(t, dir, `{"v":1,"kind":"span","name":"leak-check","start":100,"end":101,"attrs":{"a":"`+hdrMarker+`","b":"`+userHdrMarker+`","c":"`+epPassword+`"}}`+"\n")

	// 1. Failing export (503)
	col.SetStatuses(503, 200)
	code1, out1, err1 := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if code1 != 1 {
		t.Fatalf("503 export code = %d, want 1 (stderr=%q)", code1, err1)
	}

	// 2. Status after failed export
	codeS1, outS1, errS1 := runCLI([]string{"telemetry", "status", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if codeS1 != 0 || errS1 != "" {
		t.Fatalf("status after 503 failed: code=%d stderr=%q", codeS1, errS1)
	}

	// 3. Succeeding export (200)
	code2, out2, err2 := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if code2 != 0 || err2 != "" {
		t.Fatalf("200 export failed: code=%d stderr=%q", code2, err2)
	}

	// 4. Status after ok export
	codeS2, outS2, errS2 := runCLI([]string{"telemetry", "status", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if codeS2 != 0 || errS2 != "" {
		t.Fatalf("status after 200 failed: code=%d stderr=%q", codeS2, errS2)
	}

	// Verify headers DID carry the markers on the wire.
	reqs := col.Requests()
	if len(reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(reqs))
	}
	if reqs[0].Headers.Get("X-One") != hdrMarker || reqs[0].Headers.Get("X-Two") != userHdrMarker {
		t.Fatalf("headers missing expected markers: %#v", reqs[0].Headers)
	}

	secrets := []string{hdrMarker, userHdrMarker, epPassword}
	// Check all received bodies (both decoded JSON and raw bytes).
	for i, req := range reqs {
		decodedJSON, err := telemetry.MarshalJSONNoEscape(req.Body)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range secrets {
			if strings.Contains(string(decodedJSON), s) || strings.Contains(string(req.RawBody), s) {
				t.Fatalf("req[%d] body leaked %q", i, s)
			}
		}
	}
	for _, sp := range col.Spans() {
		attrs := telemetrytest.AttrMap(sp["attributes"])
		for _, k := range []string{"a", "b", "c"} {
			if v := attrs[k]["stringValue"]; v != "[REDACTED]" {
				t.Fatalf("span attr %s = %q, want [REDACTED]", k, v)
			}
		}
	}

	// Check stdout and stderr across all runs.
	allOutput := out1 + err1 + outS1 + errS1 + out2 + err2 + outS2 + errS2
	for _, s := range secrets {
		if strings.Contains(allOutput, s) {
			t.Fatalf("CLI output leaked %q:\n%s", s, allOutput)
		}
	}

	// Check every file under state/telemetry/ except events.jsonl.
	stateDir := filepath.Join(dir, "state", "telemetry")
	entries, err := os.ReadDir(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() == "events.jsonl" || entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(stateDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range secrets {
			if strings.Contains(string(raw), s) {
				t.Fatalf("state/telemetry/%s leaked %q", entry.Name(), s)
			}
		}
	}
}

func TestTelemetry_R7_AC1_ExportExitsZeroOnSuccessAndEmpty(t *testing.T) {
	clearTelemetryEnv(t)
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, dir, col.URL, "metadata")

	// Empty / missing spool exits 0.
	code, _, stderr := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if code != 0 || stderr != "" {
		t.Fatalf("empty spool: code=%d stderr=%q, want 0 and empty", code, stderr)
	}

	// Spool accepted with 200 exits 0.
	writeCLISpool(t, dir, `{"kind":"span","name":"ok","start":10,"end":11}`+"\n")
	code, _, stderr = runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if code != 0 || stderr != "" {
		t.Fatalf("200 export: code=%d stderr=%q, want 0 and empty", code, stderr)
	}
}

func TestTelemetry_R7_AC2_ExportExitsOneOnFailure(t *testing.T) {
	clearTelemetryEnv(t)
	dir := t.TempDir()
	writeCLISpool(t, dir, `{"kind":"span","name":"fail","start":10,"end":11}`+"\n")

	// 1. HTTP 503
	col := telemetrytest.NewCollector(t)
	col.SetStatuses(503)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, dir, col.URL, "metadata")
	if code, _, _ := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil); code != 1 {
		t.Fatalf("503 code = %d, want 1", code)
	}

	// 2. HTTP 302 redirect (must NOT follow redirect -> 0 GET requests, exit 1, stderr mentions 302)
	col.Reset()
	col.SetStatuses(302)
	col.SetRedirect(col.URL + "/redirected")
	code302, _, stderr302 := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if code302 != 1 || !strings.Contains(stderr302, "302") {
		t.Fatalf("302: code=%d stderr=%q, want 1 and 302", code302, stderr302)
	}
	for _, r := range col.Requests() {
		if r.Method == "GET" {
			t.Fatalf("302 redirect was followed with GET %s", r.Path)
		}
	}

	// 3. Short timeout via Release channel
	colTimeout := telemetrytest.NewCollector(t)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	colTimeout.SetBlock(started, release)
	const shortTimeout = 50 * time.Millisecond // clock-bound
	_ = shortTimeout
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", colTimeout.URL)
	telemetrytest.Yes(t, dir, colTimeout.URL, "metadata")
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "50")
	codeTO, _, stderrTO := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if codeTO != 1 || !strings.Contains(stderrTO, "timed out") {
		t.Fatalf("timeout: code=%d stderr=%q, want 1 and timed out", codeTO, stderrTO)
	}
	_ = os.Unsetenv("OTEL_EXPORTER_OTLP_TIMEOUT")

	// 4. Closed port
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://"+closedAddr)
	telemetrytest.Yes(t, dir, "http://"+closedAddr, "metadata")
	if code, _, _ := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil); code != 1 {
		t.Fatalf("closed port code = %d, want 1", code)
	}

	// 5. Invalid scheme file:///etc/passwd
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "file:///etc/passwd")
	telemetrytest.Yes(t, dir, "file:///etc/passwd", "metadata")
	if code, _, _ := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil); code != 1 {
		t.Fatalf("file:// code = %d, want 1", code)
	}
}

func TestTelemetry_R7_AC3_FailurePrintsSingleLineNoStackTrace(t *testing.T) {
	clearTelemetryEnv(t)
	dir := t.TempDir()
	writeCLISpool(t, dir, `{"kind":"span","name":"fail","start":10,"end":11}`+"\n")

	assertSingleLine := func(label, stderr string, wantParts ...string) {
		t.Helper()
		lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
		if len(lines) != 1 {
			t.Fatalf("%s: expected 1 stderr line, got %d:\n%s", label, len(lines), stderr)
		}
		if strings.Contains(stderr, "goroutine") || strings.Contains(stderr, "panic:") {
			t.Fatalf("%s: stderr contains stack trace:\n%s", label, stderr)
		}
		for _, part := range wantParts {
			if !strings.Contains(stderr, part) {
				t.Fatalf("%s: stderr %q missing %q", label, stderr, part)
			}
		}
	}

	// 1. 503
	col := telemetrytest.NewCollector(t)
	col.SetStatuses(503)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, dir, col.URL, "metadata")
	code, _, stderr := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if code != 1 {
		t.Fatalf("503 code = %d, want 1", code)
	}
	assertSingleLine("503", stderr, "traces", "503")

	// 2. Timeout
	colTO := telemetrytest.NewCollector(t)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	colTO.SetBlock(started, release)
	const shortTimeout = 50 * time.Millisecond // clock-bound
	_ = shortTimeout
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", colTO.URL)
	telemetrytest.Yes(t, dir, colTO.URL, "metadata")
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "50")
	code, _, stderr = runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if code != 1 {
		t.Fatalf("timeout code = %d, want 1", code)
	}
	assertSingleLine("timeout", stderr, "traces", "timed out")
	_ = os.Unsetenv("OTEL_EXPORTER_OTLP_TIMEOUT")

	// 3. Invalid scheme
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "file:///etc/passwd")
	telemetrytest.Yes(t, dir, "file:///etc/passwd", "metadata")
	code, _, stderr = runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if code != 1 {
		t.Fatalf("file:// code = %d, want 1", code)
	}
	assertSingleLine("invalid-url", stderr, "endpoint")
}

func TestTelemetry_R7_AC10_StatusReadOnlyAndComplete(t *testing.T) {
	clearTelemetryEnv(t)
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "state", "telemetry")

	authURL := strings.Replace(col.URL, "http://", "http://user:superpw999@", 1) + "/?secret_q=val123"
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", authURL)
	telemetrytest.Yes(t, dir, col.URL+"/", "metadata")

	writeCLISpool(t, dir, `{"kind":"span","name":"s1","start":10,"end":11}`+"\n")
	fixedTime := time.Date(2026, 12, 11, 14, 30, 45, 0, time.UTC)
	nowFn := func() time.Time { return fixedTime }

	// Failed export then ok export.
	col.SetStatuses(503, 200)
	runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nowFn, time.UTC, nil)
	code, outFail, errFail := runCLI([]string{"telemetry", "status", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nowFn, time.UTC, nil)
	if code != 0 || errFail != "" {
		t.Fatalf("status after fail: code=%d stderr=%q", code, errFail)
	}
	if !strings.Contains(outFail, "2026-12-11 14:30:45 failed (traces: HTTP 503)") {
		t.Fatalf("status after fail missing formatted failure:\n%s", outFail)
	}

	codeExp, _, errExp := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nowFn, time.UTC, nil)
	if codeExp != 0 || errExp != "" {
		t.Fatalf("ok export failed: code=%d stderr=%q", codeExp, errExp)
	}

	// Test daemon running (held daemon.lock + daemon.pid).
	lockPath := filepath.Join(stateDir, "daemon.lock")
	lockF, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lockF.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "daemon.pid"), []byte("42424\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, outRunning, errOut := runCLI([]string{"telemetry", "status", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nowFn, time.UTC, nil)
	if code != 0 || errOut != "" {
		t.Fatalf("status running: code=%d stderr=%q", code, errOut)
	}
	for _, want := range []string{
		"telemetry: enabled",
		"endpoint: " + col.URL + "/",
		"capture: metadata",
		"daemon: running (pid 42424)",
		"pending: events.jsonl 0 bytes",
		"last export: 2026-12-11 14:30:45 ok",
	} {
		if !strings.Contains(outRunning, want) {
			t.Fatalf("status missing %q:\n%s", want, outRunning)
		}
	}
	if strings.Contains(outRunning, "superpw999") || strings.Contains(outRunning, "secret_q=val123") {
		t.Fatalf("status leaked password or query:\n%s", outRunning)
	}

	// Release daemon lock -> must report not running.
	_ = syscall.Flock(int(lockF.Fd()), syscall.LOCK_UN)
	_ = lockF.Close()
	code, outStopped, _ := runCLI([]string{"telemetry", "status", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nowFn, time.UTC, nil)
	if code != 0 || !strings.Contains(outStopped, "daemon: not running") {
		t.Fatalf("status stopped: code=%d out=\n%s", code, outStopped)
	}

	// Corrupt cursors.json and last.json: status must exit 0 and leave state/telemetry/ untouched!
	if err := os.WriteFile(filepath.Join(stateDir, "cursors.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "last.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	listState := func() map[string]string {
		entries, err := os.ReadDir(stateDir)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, e := range entries {
			raw, _ := os.ReadFile(filepath.Join(stateDir, e.Name()))
			m[e.Name()] = string(raw)
		}
		return m
	}
	before := listState()
	code, outCorrupt, errCorrupt := runCLI([]string{"telemetry", "status", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nowFn, time.UTC, nil)
	after := listState()
	if code != 0 || errCorrupt != "" {
		t.Fatalf("status corrupt: code=%d stderr=%q", code, errCorrupt)
	}
	if !strings.Contains(outCorrupt, "last export: never") {
		t.Fatalf("status corrupt expected last export: never, got:\n%s", outCorrupt)
	}
	if len(before) != len(after) {
		t.Fatalf("status modified state/telemetry/ files: before=%v after=%v", before, after)
	}
	for k, v := range before {
		if after[k] != v {
			t.Fatalf("status modified %s", k)
		}
	}
}

func TestTelemetry_R7_AC11_UnwritableStateTelemetry(t *testing.T) {
	clearTelemetryEnv(t)
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, dir, col.URL, "metadata")

	// Make state/telemetry a regular file so MkdirAll fails with ENOTDIR even as root.
	if err := os.MkdirAll(filepath.Join(dir, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state", "telemetry"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	if stdout != "" {
		t.Fatalf("expected empty stdout, got %q", stdout)
	}
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	if len(lines) != 1 || !strings.Contains(stderr, "state/telemetry") {
		t.Fatalf("stderr = %q, want single line naming state/telemetry", stderr)
	}
	if strings.Contains(stderr, dir) || strings.Contains(stderr, "goroutine") {
		t.Fatalf("stderr leaked scratch abs path or stack trace: %q", stderr)
	}
}

func TestTelemetry_R7_AC12_WrongSubcommandOrArgsExitsTwo(t *testing.T) {
	clearTelemetryEnv(t)
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

	cases := [][]string{
		{"telemetry"},
		{"telemetry", "bogus"},
		{"telemetry", "export", "--bogus"},
		{"telemetry", "export", "--factory", dir, "extra"},
		{"telemetry", "status", "--factory", dir, "extra"},
	}
	for _, args := range cases {
		code, stdout, stderr := runCLI(args, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
		if code != 2 {
			t.Fatalf("%v: code = %d, want 2 (stderr=%q)", args, code, stderr)
		}
		if stdout != "" {
			t.Fatalf("%v: stdout = %q, want empty", args, stdout)
		}
		if !strings.Contains(stderr, "usage: factory telemetry") {
			t.Fatalf("%v: stderr missing usage: %q", args, stderr)
		}
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("wrong calls sent %d requests, want 0", len(col.Requests()))
	}
	if _, err := os.Stat(filepath.Join(dir, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatal("wrong calls created state/telemetry/")
	}
}

func TestTelemetry_R7_AC15_HelpFlagsExitZeroAndTouchNothing(t *testing.T) {
	clearTelemetryEnv(t)
	dir := t.TempDir()

	cases := [][]string{
		{"telemetry", "--help"},
		{"telemetry", "-h"},
		{"telemetry", "export", "--help"},
		{"telemetry", "export", "-h"},
		{"telemetry", "status", "--help"},
		{"telemetry", "status", "-h"},
	}
	for _, args := range cases {
		code, stdout, stderr := runCLI(args, filepath.Join(dir, "bin", "factory"), nil, time.UTC, nil)
		if code != 0 {
			t.Fatalf("%v: code = %d, want 0 (stderr=%q)", args, code, stderr)
		}
		if stderr != "" {
			t.Fatalf("%v: stderr = %q, want empty", args, stderr)
		}
		if !strings.Contains(stdout, "usage: factory telemetry") {
			t.Fatalf("%v: stdout missing usage:\n%s", args, stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatal("help invocations created state/telemetry/")
	}
}

func TestTelemetry_R7_AC16_FactoryFlagAndNoHerdrOrTeamTSV(t *testing.T) {
	clearTelemetryEnv(t)
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir() // Deliberately NO team.tsv!
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, dir, col.URL, "metadata")
	writeCLISpool(t, dir, `{"kind":"span","name":"no-team","start":10,"end":11}`+"\n")

	fake := herdrtest.NewCore("one")
	for _, pane := range []string{"%42", "%999", ""} {
		t.Setenv("HERDR_PANE_ID", pane)
		code, _, stderr := runCLI([]string{"telemetry", "export", "--factory", dir}, filepath.Join("/other", "bin", "factory"), nil, time.UTC, fake)
		if code != 0 || stderr != "" {
			t.Fatalf("pane=%q export failed: code=%d stderr=%q", pane, code, stderr)
		}
		code, out, stderr := runCLI([]string{"telemetry", "status", "--factory", dir}, filepath.Join("/other", "bin", "factory"), nil, time.UTC, fake)
		if code != 0 || stderr != "" || !strings.Contains(out, "telemetry: enabled") {
			t.Fatalf("pane=%q status failed: code=%d out=%q stderr=%q", pane, code, out, stderr)
		}
	}
	// Also test default factory resolution from Env.Exe without --factory.
	code, out, stderr := runCLI([]string{"telemetry", "status"}, filepath.Join(dir, "bin", "factory"), nil, time.UTC, fake)
	if code != 0 || stderr != "" || !strings.Contains(out, "telemetry: enabled") {
		t.Fatalf("default factory status failed: code=%d out=%q stderr=%q", code, out, stderr)
	}
	if len(fake.Calls()) != 0 {
		t.Fatalf("telemetry commands called Herdr: %v", fake.Calls())
	}
}

func TestTelemetry_R7_AC17_HelpListingAndRoleIsolation(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "bin", "factory")

	for _, args := range [][]string{
		{"--help"},
		{"telemetry", "--help"},
		{"help", "assistant"},
	} {
		code, stdout, stderr := runCLI(args, exe, nil, time.UTC, nil)
		if code != 0 || stderr != "" {
			t.Fatalf("%v: code=%d stderr=%q", args, code, stderr)
		}
		if !strings.Contains(stdout, "telemetry export") || !strings.Contains(stdout, "telemetry status") {
			t.Fatalf("%v: missing telemetry export/status:\n%s", args, stdout)
		}
	}

	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester"} {
		code, stdout, stderr := runCLI([]string{"help", role}, exe, nil, time.UTC, nil)
		if code != 0 || stderr != "" {
			t.Fatalf("help %s: code=%d stderr=%q", role, code, stderr)
		}
		if strings.Contains(stdout, "telemetry export") || strings.Contains(stdout, "telemetry status") {
			t.Fatalf("help %s unexpectedly listed telemetry commands:\n%s", role, stdout)
		}
	}
}

func TestTelemetry_EndToEnd_Binary(t *testing.T) {
	clearTelemetryEnv(t)
	wantVer := readRepoSkillVersion(t)
	bin := buildFactoryBinary(t)
	col := telemetrytest.NewCollector(t)

	base := t.TempDir()
	homeDir := filepath.Join(base, "e2e-home")
	factoryDir := filepath.Join(base, "e2e-factory")
	for _, d := range []string{homeDir, filepath.Join(factoryDir, "state")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(factoryDir, "state", "origin"),
		[]byte("product-commit: abc1234, with local edits\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	runBin := func(args ...string) (string, string, error) {
		cmd := exec.Command(bin, args...)
		cmd.Dir = factoryDir
		cmd.Env = []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + homeDir,
			"USER=zqxuser",
			"LOGNAME=zqxuser",
			"NO_PROXY=127.0.0.1",
		}
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		err := cmd.Run()
		return outBuf.String(), errBuf.String(), err
	}

	// 1. Disabled: export is a no-op, status reports disabled, state/telemetry/ stays absent.
	if _, stderr, err := runBin("telemetry", "export", "--factory", factoryDir); err != nil || stderr != "" {
		t.Fatalf("disabled export failed: err=%v stderr=%q", err, stderr)
	}
	if stdout, stderr, err := runBin("telemetry", "status", "--factory", factoryDir); err != nil || stderr != "" || !strings.Contains(stdout, "disabled") {
		t.Fatalf("disabled status: err=%v out=%q stderr=%q", err, stdout, stderr)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("disabled sent %d requests, want 0", len(col.Requests()))
	}
	if _, err := os.Stat(filepath.Join(factoryDir, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatal("disabled run created state/telemetry/")
	}

	// 2. Enable via factory.env (full capture) and populate spool with span, log, metric, lock.run, and git commit.
	envFile := "ROUND=wf-e2e\n" +
		"OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL + "\n" +
		"FACTORY_OTEL_CAPTURE=full\n"
	if err := os.WriteFile(filepath.Join(factoryDir, "factory.env"), []byte(envFile), 0o644); err != nil {
		t.Fatal(err)
	}
	telemetrytest.Yes(t, factoryDir, col.URL, "full")

	tokSample := "gh" + "p_" + strings.Repeat("Ab12", 6)
	longResult := strings.Repeat("r", 5000)
	spool := `{"v":1,"kind":"span","name":"work.step","item":"A","start":1764843000.123456789,"end":1764843002,"attrs":{"path":"` + factoryDir + `/wt/a","home":"` + homeDir + `/.cfg","who":"zqxuser ran","tok":"` + tokSample + `"},"content":{"gen_ai.tool.call.result":"` + longResult + `"}}` + "\n" +
		`{"v":1,"kind":"span","name":"lock.run","item":"A","start":1764843002,"end":1764843005,"attrs":{"lock.resource":"wf-suite","lock.outcome":"ok","agent.name":"impl","wait_ms":250,"hold_ms":2750}}` + "\n" +
		`{"v":1,"kind":"log","item":"A","time":1764843006,"severity":"INFO","body":"committed","attrs":{"event.name":"factory.git.commit","agent.name":"impl","factory.git.lines_added":12,"factory.git.lines_deleted":4,"factory.git.files_changed":3}}` + "\n" +
		`{"v":1,"kind":"metric","name":"factory.items","time":1764843007,"value":1,"unit":"{item}"}` + "\n"
	writeCLISpool(t, factoryDir, spool)

	// 3. Export pass.
	if _, stderr, err := runBin("telemetry", "export", "--factory", factoryDir); err != nil || stderr != "" {
		t.Fatalf("enabled export failed: err=%v stderr=%q", err, stderr)
	}

	// Verify resource attributes, redaction, caps, and derived metrics.
	reqs := col.Requests()
	if len(reqs) != 3 {
		t.Fatalf("expected 3 requests (traces, logs, metrics), got %d", len(reqs))
	}
	resAttrs := telemetrytest.ResourceAttrs(reqs[0])
	if resAttrs["service.version"] != wantVer ||
		resAttrs["telemetry.sdk.language"] != "go" ||
		resAttrs["factory.base_commit"] != "abc1234" ||
		resAttrs["factory.round.name"] != "wf-e2e" {
		t.Fatalf("resource attrs = %#v", resAttrs)
	}
	for _, r := range reqs {
		decoded, _ := telemetry.MarshalJSONNoEscape(r.Body)
		if strings.Contains(string(decoded), tokSample) || strings.Contains(string(decoded), factoryDir) || strings.Contains(string(decoded), homeDir) {
			t.Fatalf("leaked secret/path in %s payload", r.Path)
		}
	}
	workAttrs := telemetrytest.AttrMap(col.Spans()[0]["attributes"])
	if workAttrs["path"]["stringValue"] != "<factory>/wt/a" ||
		workAttrs["home"]["stringValue"] != "~/.cfg" ||
		workAttrs["who"]["stringValue"] != "<user> ran" ||
		workAttrs["tok"]["stringValue"] != "[REDACTED]" ||
		workAttrs["truncated"]["boolValue"] != true ||
		workAttrs["factory.attr.gen_ai.tool.call.result.original_bytes"]["intValue"] != "5000" {
		t.Fatalf("work span attrs = %#v", workAttrs)
	}
	metricNames := map[string]bool{}
	for _, m := range col.Metrics() {
		metricNames[m["name"].(string)] = true
	}
	for _, wantM := range []string{
		"factory.items",
		"factory.lock.wait.duration",
		"factory.lock.held.duration",
		"factory.code.lines_added",
		"factory.code.lines_deleted",
		"factory.code.files_changed",
	} {
		if !metricNames[wantM] {
			t.Fatalf("missing metric %s; got %v", wantM, metricNames)
		}
	}

	// 4. Status reflects enabled state, full capture, 0 pending bytes, ok last export.
	statusOut, statusErr, err := runBin("telemetry", "status", "--factory", factoryDir)
	if err != nil || statusErr != "" {
		t.Fatalf("enabled status failed: err=%v stderr=%q", err, statusErr)
	}
	for _, want := range []string{
		"telemetry: enabled",
		"endpoint: " + col.URL,
		"capture: full",
		"daemon: not running",
		"pending: events.jsonl 0 bytes",
		" ok",
	} {
		if !strings.Contains(statusOut, want) {
			t.Fatalf("status missing %q:\n%s", want, statusOut)
		}
	}

	// 5. Final export emits factory.item + factory.round once, and a second --final sends nothing.
	col.Reset()
	if _, stderr, err := runBin("telemetry", "export", "--final", "--factory", factoryDir); err != nil || stderr != "" {
		t.Fatalf("final export 1 failed: err=%v stderr=%q", err, stderr)
	}
	finalSpans := col.Spans()
	if len(finalSpans) != 2 || finalSpans[0]["name"] != "factory.item" || finalSpans[1]["name"] != "factory.round" {
		t.Fatalf("final spans = %v, want [factory.item, factory.round]", finalSpans)
	}

	col.Reset()
	if _, stderr, err := runBin("telemetry", "export", "--final", "--factory", factoryDir); err != nil || stderr != "" {
		t.Fatalf("final export 2 failed: err=%v stderr=%q", err, stderr)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("second --final sent %d requests, want 0", len(col.Requests()))
	}
}
