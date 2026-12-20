package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

func toolsIsolateEnv(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, k := range []string{
		"CLAUDE_CONFIG_DIR",
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_SDK_DISABLED",
		"FACTORY_OTEL_CAPTURE",
		"HTTP_PROXY",
		"HTTPS_PROXY",
		"ALL_PROXY",
		"http_proxy",
		"https_proxy",
		"all_proxy",
		"HERDR_PANE_ID",
	} {
		t.Setenv(k, "")
	}
	return home
}

func toolsEncodePi(p string) string {
	return "--" + strings.ReplaceAll(strings.Trim(p, "/"), "/", "-") + "--"
}

func toolsEncodeClaude(p string) string {
	var b strings.Builder
	for _, r := range p {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func toolsWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

type toolsFileSnap struct {
	data  []byte
	mtime time.Time
	isDir bool
}

func toolsSnapshot(t *testing.T, root string) map[string]toolsFileSnap {
	t.Helper()
	out := make(map[string]toolsFileSnap)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		snap := toolsFileSnap{mtime: info.ModTime(), isDir: d.IsDir()}
		if !d.IsDir() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			snap.data = data
		}
		out[rel] = snap
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return out
}

func runToolsCLI(exe string, zone *time.Location, fakeHerdr *herdrtest.Core, argv ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	env := Env{
		Args:   argv,
		Stdout: &out,
		Stderr: &errOut,
		Exe:    exe,
		Zone:   zone,
	}
	if fakeHerdr != nil {
		env.Herdr = fakeHerdr
	}
	code := Main(env)
	return code, out.String(), errOut.String()
}

func samplePiSession(agent, ts, cmd string, durMs int) string {
	return strings.Join([]string{
		fmt.Sprintf(`{"type":"session_info","name":%q}`, agent),
		fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"assistant","content":[{"type":"toolCall","id":"p1","name":"bash","arguments":{"command":%q}}]}}`, ts, cmd),
		fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"toolResult","toolCallId":"p1","durationMs":%d,"isError":false,"content":[{"type":"text","text":"ok"}]}}`, ts, durMs),
	}, "\n") + "\n"
}

func sampleClaudeSession(agent, tsStart, tsEnd, cmd string) string {
	return strings.Join([]string{
		fmt.Sprintf(`{"type":"assistant","agentName":%q,"timestamp":%q,"message":{"id":"m1","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"c1","name":"Bash","input":{"command":%q}}]}}`, agent, tsStart, cmd),
		fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"content":[{"type":"tool_result","tool_use_id":"c1","is_error":false,"content":"ok"}]}}`, tsEnd),
	}, "\n") + "\n"
}

func TestCLITools_R1_AC4_FlagOverridesAndTildeExpansion(t *testing.T) {
	home := toolsIsolateEnv(t)
	root := t.TempDir()

	exeFactory := filepath.Join(root, "exe-factory")
	flagFactory := filepath.Join(root, "flag-factory")
	plainCwd := filepath.Join(root, "plain-cwd-no-team")
	tildeCwd := filepath.Join(home, "tilde-cwd")
	tildePi := filepath.Join(home, "tilde-pi")
	tildeClaude := filepath.Join(home, "tilde-claude")
	for _, d := range []string{exeFactory, flagFactory, plainCwd, tildeCwd, tildePi, tildeClaude} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Default sessions for exeFactory and flagFactory (must NOT appear when --cwd overrides).
	toolsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(exeFactory), "exe.jsonl"),
		samplePiSession("exe-agent", "2026-12-13T10:00:00.000Z", "git status", 1000))
	toolsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(flagFactory), "flag.jsonl"),
		samplePiSession("flag-agent", "2026-12-13T10:00:00.000Z", "git status", 1000))
	// Default ~/.pi for plainCwd (must NOT appear when --pi-sessions overrides).
	toolsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(plainCwd), "def.jsonl"),
		samplePiSession("default-pi-agent", "2026-12-13T10:00:00.000Z", "git status", 1000))

	// Override sessions in ~/tilde-pi and ~/tilde-claude for plainCwd.
	toolsWriteFile(t, filepath.Join(tildePi, toolsEncodePi(plainCwd), "p.jsonl"),
		samplePiSession("override-pi", "2026-12-13T10:00:00.000Z", "go test ./...", 1200))
	toolsWriteFile(t, filepath.Join(tildeClaude, toolsEncodeClaude(plainCwd), "c.jsonl"),
		sampleClaudeSession("override-claude", "2026-12-13T10:00:00.000Z", "2026-12-13T10:00:02.000Z", "git diff"))

	exe := filepath.Join(exeFactory, "bin", "factory")
	code, out, errOut := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"tools",
		"--factory", flagFactory,
		"--cwd", plainCwd,
		"--pi-sessions", "~/tilde-pi",
		"--claude-projects", "~/tilde-claude",
	)
	if code != 0 || errOut != "" {
		t.Fatalf("override run: code=%d stderr=%q stdout=%q", code, errOut, out)
	}
	for _, want := range []string{"| override-pi | pi |", "| override-claude | claude |"} {
		if !strings.Contains(out, want) {
			t.Errorf("override run missing %q:\n%s", want, out)
		}
	}
	for _, forbid := range []string{"exe-agent", "flag-agent", "default-pi-agent"} {
		if strings.Contains(out, forbid) {
			t.Errorf("override run must not include %q:\n%s", forbid, out)
		}
	}

	// Verify leading ~/ expansion on --cwd ~/tilde-cwd as well (ResolvePaths ExpandTilde).
	toolsWriteFile(t, filepath.Join(tildePi, toolsEncodePi(tildeCwd), "tc.jsonl"),
		samplePiSession("tilde-cwd-agent", "2026-12-13T10:00:00.000Z", "walden status", 500))
	code2, out2, errOut2 := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"tools",
		"--cwd", "~/tilde-cwd",
		"--pi-sessions", "~/tilde-pi",
		"--claude-projects", "~/tilde-claude",
	)
	if code2 != 0 || errOut2 != "" {
		t.Fatalf("--cwd ~/tilde-cwd run: code=%d stderr=%q stdout=%q", code2, errOut2, out2)
	}
	if !strings.Contains(out2, "| tilde-cwd-agent | pi |") {
		t.Fatalf("--cwd ~/tilde-cwd missing tilde-cwd-agent:\n%s", out2)
	}

	// Verify bare "~" (without trailing "/") expands to HOME as well (R1.AC4).
	toolsWriteFile(t, filepath.Join(tildePi, toolsEncodePi(home), "bare-tilde.jsonl"),
		samplePiSession("bare-tilde-agent", "2026-12-13T10:00:00.000Z", "git status", 500))
	code3, out3, errOut3 := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"tools",
		"--cwd", "~",
		"--pi-sessions", "~/tilde-pi",
		"--claude-projects", "~/tilde-claude",
	)
	if code3 != 0 || errOut3 != "" {
		t.Fatalf("--cwd ~ run: code=%d stderr=%q stdout=%q", code3, errOut3, out3)
	}
	if !strings.Contains(out3, "| bare-tilde-agent | pi |") {
		t.Fatalf("--cwd ~ missing bare-tilde-agent:\n%s", out3)
	}
}

func TestCLITools_R1_AC5_NoSessionsRefusal(t *testing.T) {
	home := toolsIsolateEnv(t)
	factoryDir := filepath.Join(t.TempDir(), "empty-factory")
	if err := os.MkdirAll(factoryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(factoryDir, "bin", "factory")
	wantPiFolder := filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(factoryDir))
	wantClFolder := filepath.Join(home, ".claude", "projects", toolsEncodeClaude(factoryDir))

	// Case 1: empty session folders.
	code, out, errOut := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"), "tools")
	if code != 1 || out != "" {
		t.Fatalf("empty folders: code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "no session with a response in:") || strings.Contains(errOut, "since then") {
		t.Errorf("empty folders stderr mismatch: %q", errOut)
	}
	if !strings.Contains(errOut, wantPiFolder) || !strings.Contains(errOut, wantClFolder) {
		t.Errorf("empty folders stderr missing searched folders (%s, %s): %q", wantPiFolder, wantClFolder, errOut)
	}

	// Case 2: session file holding zero assistant responses.
	toolsWriteFile(t, filepath.Join(wantPiFolder, "zero-resp.jsonl"),
		`{"type":"session_info","name":"silent"}`+"\n"+
			`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"user","content":"hello"}}`+"\n")
	code2, out2, errOut2 := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"), "tools")
	if code2 != 1 || out2 != "" || !strings.Contains(errOut2, "no session with a response in:") {
		t.Fatalf("zero-response file: code=%d stdout=%q stderr=%q", code2, out2, errOut2)
	}

	// Case 3: --since after every response -> stderr adds "since then".
	toolsWriteFile(t, filepath.Join(wantPiFolder, "older.jsonl"),
		samplePiSession("old-agent", "2026-12-13T10:00:00.000Z", "git status", 100))
	code3, out3, errOut3 := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"), "tools", "--since", "2026-12-13 11:00")
	if code3 != 1 || out3 != "" {
		t.Fatalf("--since after all: code=%d stdout=%q stderr=%q", code3, out3, errOut3)
	}
	if !strings.Contains(errOut3, "no session with a response since then in:") {
		t.Errorf("--since after all stderr missing 'since then': %q", errOut3)
	}
	if !strings.Contains(errOut3, wantPiFolder) || !strings.Contains(errOut3, wantClFolder) {
		t.Errorf("--since after all stderr missing searched folders: %q", errOut3)
	}
}

func TestCLITools_R1_AC7_ReadOnlyOfflineNoCursorReadOrNetwork(t *testing.T) {
	home := toolsIsolateEnv(t)
	factoryDir := filepath.Join(t.TempDir(), "ro-factory")
	if err := os.MkdirAll(factoryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(factoryDir, "bin", "factory")

	// Seed pre-existing INVALID JSON in state/telemetry/cursors.json (proving it is never parsed or touched).
	cursorsPath := filepath.Join(factoryDir, "state", "telemetry", "cursors.json")
	toolsWriteFile(t, cursorsPath, `{invalid json cursor content`)

	// Seed synthetic session files.
	piFile := filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(factoryDir), "s1.jsonl")
	toolsWriteFile(t, piFile, samplePiSession("ro-agent", "2026-12-13T10:00:00.000Z", "git status", 1000))

	// Listening loopback mock collector set in OTEL_EXPORTER_OTLP_ENDPOINT.
	var reqCount atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCount.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)

	beforeFactory := toolsSnapshot(t, factoryDir)
	beforeHome := toolsSnapshot(t, home)

	fakeHerdr := herdrtest.NewCore("one")
	code, out, errOut := runToolsCLI(exe, time.UTC, fakeHerdr, "tools")
	if code != 0 || errOut != "" {
		t.Fatalf("read-only run: code=%d stderr=%q stdout=%q", code, errOut, out)
	}
	if !strings.Contains(out, "| ro-agent | pi |") {
		t.Fatalf("expected full Markdown report on stdout:\n%s", out)
	}
	if got := reqCount.Load(); got != 0 {
		t.Fatalf("collector received %d requests, want 0", got)
	}
	if calls := fakeHerdr.Calls(); len(calls) != 0 {
		t.Fatalf("fake Herdr received %d calls, want 0: %+v", len(calls), calls)
	}
	if !reflect.DeepEqual(beforeFactory, toolsSnapshot(t, factoryDir)) {
		t.Fatalf("factory folder or cursors.json changed during factory tools")
	}
	if !reflect.DeepEqual(beforeHome, toolsSnapshot(t, home)) {
		t.Fatalf("session folders changed during factory tools")
	}

	// Second run: when state/telemetry/ is absent, it stays absent.
	if err := os.RemoveAll(filepath.Join(factoryDir, "state")); err != nil {
		t.Fatal(err)
	}
	code2, out2, errOut2 := runToolsCLI(exe, time.UTC, fakeHerdr, "tools")
	if code2 != 0 || errOut2 != "" || out2 != out {
		t.Fatalf("second run: code=%d stderr=%q", code2, errOut2)
	}
	if _, err := os.Stat(filepath.Join(factoryDir, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry should remain absent, stat err=%v", err)
	}
}

func TestCLITools_R2_AC7_SinceTimezoneIndependenceAndZoneSeam(t *testing.T) {
	home := toolsIsolateEnv(t)
	root := t.TempDir()
	factoryDir := filepath.Join(root, "tz-factory")
	if err := os.MkdirAll(factoryDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Build real worktree binary for TZ=UTC vs TZ=Asia/Tokyo subprocess check.
	binPath := filepath.Join(factoryDir, "bin", "factory")
	if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
		t.Fatal(err)
	}
	buildCmd := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if bOut, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build cmd/factory: %v\n%s", err, bOut)
	}

	// Choose a --since boundary formatted in view.MachineZone() (winter date: no DST ambiguity).
	machineZone := view.MachineZone()
	cutoff := time.Date(2026, 1, 15, 12, 0, 0, 0, machineZone)
	sinceText := cutoff.Format("2006-01-02 15:04")

	// utcCutoff is what sinceText would mean in TZ=UTC; tokyoCutoff is utcCutoff - 9h.
	// A response at mid = utcCutoff - 3h sits strictly between the Asia/Tokyo and UTC interpretations:
	// if factory tools used time.Local instead of view.MachineZone(), TZ=UTC and TZ=Asia/Tokyo would disagree!
	utcCutoff, err := time.ParseInLocation("2006-01-02 15:04", sinceText, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	mid := utcCutoff.Add(-3 * time.Hour)   // clock-bound
	before := cutoff.Add(-1 * time.Minute) // clock-bound
	atBoundary := cutoff
	after := cutoff.Add(1 * time.Minute) // clock-bound

	// Expected response/call count based purely on view.MachineZone() cutoff.
	wantCount := 2 // atBoundary + after
	if !mid.Before(cutoff) {
		wantCount++
	}

	piDir := filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(factoryDir))
	lines := []string{
		`{"type":"session_info","name":"tz-agent"}`,
		// Before cutoff -> excluded.
		fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"assistant","content":[{"type":"toolCall","id":"b1","name":"bash","arguments":{"command":"git status"}}]}}`, before.UTC().Format(time.RFC3339)),
		fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"toolResult","toolCallId":"b1","durationMs":1000,"isError":false,"content":"ok"}}`, before.UTC().Format(time.RFC3339)),
		// Between Asia/Tokyo and UTC interpretations.
		fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"assistant","content":[{"type":"toolCall","id":"m1","name":"bash","arguments":{"command":"git status"}}]}}`, mid.UTC().Format(time.RFC3339)),
		fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"toolResult","toolCallId":"m1","durationMs":1000,"isError":false,"content":"ok"}}`, mid.UTC().Format(time.RFC3339)),
		// Exact boundary -> included.
		fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"assistant","content":[{"type":"toolCall","id":"a1","name":"bash","arguments":{"command":"git status"}}]}}`, atBoundary.UTC().Format(time.RFC3339)),
		fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"toolResult","toolCallId":"a1","durationMs":1000,"isError":false,"content":"ok"}}`, atBoundary.UTC().Format(time.RFC3339)),
		// After boundary -> included.
		fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"assistant","content":[{"type":"toolCall","id":"a2","name":"bash","arguments":{"command":"git status"}}]}}`, after.UTC().Format(time.RFC3339)),
		fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"toolResult","toolCallId":"a2","durationMs":1000,"isError":false,"content":"ok"}}`, after.UTC().Format(time.RFC3339)),
		// Invalid timestamp -> excluded when --since is active.
		`{"type":"message","timestamp":"not-a-timestamp","message":{"role":"assistant","content":[{"type":"toolCall","id":"bad1","name":"bash","arguments":{"command":"git status"}}]}}`,
		`{"type":"message","timestamp":"not-a-timestamp","message":{"role":"toolResult","toolCallId":"bad1","durationMs":1000,"isError":false,"content":"ok"}}`,
	}
	toolsWriteFile(t, filepath.Join(piDir, "tz.jsonl"), strings.Join(lines, "\n")+"\n")

	runSub := func(tz string) string {
		cmd := exec.Command(binPath, "tools", "--since", sinceText)
		cmd.Env = []string{"HOME=" + home, "TZ=" + tz, "PATH=" + os.Getenv("PATH")}
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("TZ=%s failed: %v\nstderr=%s", tz, err, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("TZ=%s unexpected stderr: %q", tz, stderr.String())
		}
		return stdout.String()
	}

	outUTC := runSub("UTC")
	outTokyo := runSub("Asia/Tokyo")
	if outUTC != outTokyo {
		t.Fatalf("TZ=UTC and TZ=Asia/Tokyo outputs differed:\n--- UTC ---\n%s\n--- Tokyo ---\n%s", outUTC, outTokyo)
	}
	wantRow := fmt.Sprintf("| tz-agent | pi | 1 | %d | %d | %d | 0 | 0 |", wantCount, wantCount, wantCount)
	if !strings.Contains(outUTC, wantRow) {
		t.Fatalf("expected machine-zone count %q in stdout:\n%s", wantRow, outUTC)
	}

	// In-process Env.Zone seam: Europe/Rome (UTC+1 in Jan) vs UTC shifts the cutoff by 1 hour.
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		rome = time.FixedZone("Europe/Rome", 3600)
	}
	zoneFactory := filepath.Join(root, "zone-seam")
	if err := os.MkdirAll(zoneFactory, 0o755); err != nil {
		t.Fatal(err)
	}
	zonePiDir := filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(zoneFactory))
	// Response 1 at 09:30 UTC (after 10:00 Rome = 09:00 UTC, BEFORE 10:00 UTC).
	// Response 2 at 10:30 UTC (after both).
	toolsWriteFile(t, filepath.Join(zonePiDir, "z.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"zone-agent"}`,
		`{"type":"message","timestamp":"2026-01-15T09:30:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"z1","name":"read"}]}}`,
		`{"type":"message","timestamp":"2026-01-15T09:30:01.000Z","message":{"role":"toolResult","toolCallId":"z1","durationMs":1000,"isError":false,"content":"ok"}}`,
		`{"type":"message","timestamp":"2026-01-15T10:30:00.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"z2","name":"read"}]}}`,
		`{"type":"message","timestamp":"2026-01-15T10:30:01.000Z","message":{"role":"toolResult","toolCallId":"z2","durationMs":1000,"isError":false,"content":"ok"}}`,
	}, "\n")+"\n")

	zoneExe := filepath.Join(zoneFactory, "bin", "factory")
	cRome, outRome, errRome := runToolsCLI(zoneExe, rome, herdrtest.NewCore("one"), "tools", "--since", "2026-01-15 10:00")
	cUTC, outZoneUTC, errZoneUTC := runToolsCLI(zoneExe, time.UTC, herdrtest.NewCore("one"), "tools", "--since", "2026-01-15 10:00")
	if cRome != 0 || errRome != "" || cUTC != 0 || errZoneUTC != "" {
		t.Fatalf("zone seam failed: rome=(%d,%q) utc=(%d,%q)", cRome, errRome, cUTC, errZoneUTC)
	}
	if !strings.Contains(outRome, "| zone-agent | pi | 1 | 2 | 2 |") {
		t.Fatalf("Europe/Rome should include 2 responses/calls:\n%s", outRome)
	}
	if !strings.Contains(outZoneUTC, "| zone-agent | pi | 1 | 1 | 1 |") {
		t.Fatalf("UTC should include 1 response/call:\n%s", outZoneUTC)
	}

	// Claude Code --since filtering: multiline msgCounted reuse (first line before cutoff keeps later
	// line after cutoff excluded), exact boundary, missing/null message.id before and after cutoff,
	// invalid timestamp excluded, and multiline response after cutoff counted once.
	t.Run("ClaudeSinceFiltering", func(t *testing.T) {
		clFactory := filepath.Join(root, "claude-since-factory")
		if err := os.MkdirAll(clFactory, 0o755); err != nil {
			t.Fatal(err)
		}
		clDir := filepath.Join(home, ".claude", "projects", toolsEncodeClaude(clFactory))
		clLines := []string{
			// Multiline response "m-before": line 1 before cutoff (11:59), line 2 after cutoff (12:01) -> stays excluded via cached false in msgCounted.
			`{"type":"assistant","agentName":"claude-since","timestamp":"2026-01-15T11:59:00.000Z","message":{"id":"m-before","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u_b1","name":"Bash","input":{"command":"git status"}}]}}`,
			`{"type":"assistant","timestamp":"2026-01-15T12:01:00.000Z","message":{"id":"m-before","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u_b2","name":"Read","input":{"file_path":"a.go"}}]}}`,
			`{"type":"user","timestamp":"2026-01-15T12:02:00.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"u_b1","is_error":false,"content":"ok"},{"type":"tool_result","tool_use_id":"u_b2","is_error":false,"content":"ok"}]}}`,
			// Exact boundary (12:00) -> included (1 response, 1 call, 2s).
			`{"type":"assistant","timestamp":"2026-01-15T12:00:00.000Z","message":{"id":"m-exact","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u_ex","name":"Bash","input":{"command":"go test ./..."}}]}}`,
			`{"type":"user","timestamp":"2026-01-15T12:00:02.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"u_ex","is_error":false,"content":"ok"}]}}`,
			// Missing message.id before cutoff -> excluded.
			`{"type":"assistant","timestamp":"2026-01-15T11:58:00.000Z","message":{"model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u_nomid_b","name":"Read","input":{}}]}}`,
			`{"type":"user","timestamp":"2026-01-15T11:58:01.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"u_nomid_b","is_error":false,"content":"ok"}]}}`,
			// Null message.id before cutoff -> excluded.
			`{"type":"assistant","timestamp":"2026-01-15T11:58:30.000Z","message":{"id":null,"model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u_nullmid_b","name":"Edit","input":{}}]}}`,
			`{"type":"user","timestamp":"2026-01-15T11:58:31.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"u_nullmid_b","is_error":false,"content":"ok"}]}}`,
			// Missing message.id after cutoff -> included (1 response, 1 call, 1s).
			`{"type":"assistant","timestamp":"2026-01-15T12:05:00.000Z","message":{"model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u_nomid_a","name":"Read","input":{}}]}}`,
			`{"type":"user","timestamp":"2026-01-15T12:05:01.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"u_nomid_a","is_error":false,"content":"ok"}]}}`,
			// Null message.id after cutoff -> included (1 response, 1 call, 1s).
			`{"type":"assistant","timestamp":"2026-01-15T12:06:00.000Z","message":{"id":null,"model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u_nullmid_a","name":"Edit","input":{}}]}}`,
			`{"type":"user","timestamp":"2026-01-15T12:06:01.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"u_nullmid_a","is_error":false,"content":"ok"}]}}`,
			// Invalid timestamp -> excluded under --since.
			`{"type":"assistant","timestamp":"not-a-timestamp","message":{"id":"m-bad-ts","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u_bad","name":"Read","input":{}}]}}`,
			`{"type":"user","timestamp":"2026-01-15T12:07:00.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"u_bad","is_error":false,"content":"ok"}]}}`,
			// Multiline response after cutoff -> 1 response, 2 calls (3s + 2s summed, 3s merged).
			`{"type":"assistant","timestamp":"2026-01-15T12:10:00.000Z","message":{"id":"m-after","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u_am1","name":"Bash","input":{"command":"git status"}}]}}`,
			`{"type":"assistant","timestamp":"2026-01-15T12:10:01.000Z","message":{"id":"m-after","model":"claude-sonnet-4","content":[{"type":"tool_use","id":"u_am2","name":"Read","input":{}}]}}`,
			`{"type":"user","timestamp":"2026-01-15T12:10:03.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"u_am1","is_error":false,"content":"ok"},{"type":"tool_result","tool_use_id":"u_am2","is_error":false,"content":"ok"}]}}`,
		}
		toolsWriteFile(t, filepath.Join(clDir, "claude-since.jsonl"), strings.Join(clLines, "\n")+"\n")

		clExe := filepath.Join(clFactory, "bin", "factory")
		code, out, errOut := runToolsCLI(clExe, time.UTC, herdrtest.NewCore("one"), "tools", "--since", "2026-01-15 12:00")
		if code != 0 || errOut != "" {
			t.Fatalf("Claude --since failed: code=%d stderr=%q stdout=%q", code, errOut, out)
		}
		wantRow := "| claude-since | claude | 1 | 4 | 5 | 5 | 0 | 0 | 0 | 9.0s | 7.0s |"
		if !strings.Contains(out, wantRow) {
			t.Fatalf("Claude --since row mismatch, want %q:\n%s", wantRow, out)
		}
	})
}

func TestCLITools_R2_AC8_InvalidSinceExit2(t *testing.T) {
	toolsIsolateEnv(t)
	exe := filepath.Join(t.TempDir(), "bin", "factory")
	badValues := []string{"yesterday", "2026-12-13", "2026-02-30 10:00", "2026-12-13  10:00", ""}
	for _, val := range badValues {
		code, out, errOut := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"), "tools", "--since", val)
		if code != 2 || out != "" {
			t.Errorf("--since %q: code=%d stdout=%q stderr=%q, want code=2 empty stdout", val, code, out, errOut)
		}
		for _, want := range []string{"--since", "YYYY-MM-DD HH:MM", "usage: factory tools"} {
			if !strings.Contains(errOut, want) {
				t.Errorf("--since %q stderr missing %q: %q", val, want, errOut)
			}
		}
	}
}

func TestCLITools_R5_AC1_FactoryFlagOverridesBinaryParent(t *testing.T) {
	home := toolsIsolateEnv(t)
	root := t.TempDir()
	binFactory := filepath.Join(root, "bin-parent-factory")
	otherFactory := filepath.Join(root, "other-factory")
	for _, d := range []string{binFactory, otherFactory} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	toolsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(binFactory), "b.jsonl"),
		samplePiSession("bin-agent", "2026-12-13T10:00:00.000Z", "git status", 1000))
	toolsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(otherFactory), "o.jsonl"),
		samplePiSession("other-agent", "2026-12-13T10:00:00.000Z", "go test ./...", 2000))

	exe := filepath.Join(binFactory, "bin", "factory")
	code, out, errOut := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"), "tools", "--factory", otherFactory)
	if code != 0 || errOut != "" {
		t.Fatalf("--factory override: code=%d stderr=%q stdout=%q", code, errOut, out)
	}
	if !strings.Contains(out, "| other-agent | pi |") || strings.Contains(out, "bin-agent") {
		t.Fatalf("--factory override unexpected output:\n%s", out)
	}
}

func TestCLITools_R5_AC2_HelpFlagsNoSessionRead(t *testing.T) {
	toolsIsolateEnv(t)
	exe := filepath.Join(t.TempDir(), "bin", "factory")
	for _, flagArg := range []string{"--help", "-h"} {
		code, out, errOut := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"), "tools", flagArg)
		if code != 0 || errOut != "" {
			t.Fatalf("tools %s: code=%d stderr=%q", flagArg, code, errOut)
		}
		if !strings.HasPrefix(out, "usage: factory tools") {
			t.Errorf("tools %s stdout must start with 'usage: factory tools': %q", flagArg, out)
		}
		for _, opt := range []string{"--since", "--cwd", "--pi-sessions", "--claude-projects", "--factory"} {
			if !strings.Contains(out, opt) {
				t.Errorf("tools %s stdout missing %q:\n%s", flagArg, opt, out)
			}
		}
	}
}

func TestCLITools_R5_AC3_WrongCallsExit2(t *testing.T) {
	toolsIsolateEnv(t)
	exe := filepath.Join(t.TempDir(), "bin", "factory")
	cases := [][]string{
		{"tools", "--json"},
		{"tools", "--since"},
		{"tools", "--cwd", ""},
		{"tools", "--pi-sessions", ""},
		{"tools", "--claude-projects", ""},
		{"tools", "extra"},
	}
	for _, argv := range cases {
		code, out, errOut := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"), argv...)
		if code != 2 || out != "" {
			t.Errorf("argv %v: code=%d stdout=%q stderr=%q, want code=2 empty stdout", argv, code, out, errOut)
		}
		if !strings.Contains(errOut, "usage: factory tools") {
			t.Errorf("argv %v stderr missing usage: %q", argv, errOut)
		}
	}
}

func TestCLITools_R5_AC4_RegistrationAndHelpContracts(t *testing.T) {
	toolsIsolateEnv(t)
	exe := filepath.Join(t.TempDir(), "bin", "factory")

	// factory --help lists tools.
	code, out, errOut := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"), "--help")
	if code != 0 || errOut != "" {
		t.Fatalf("factory --help: code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(out, "tools") {
		t.Fatalf("factory --help missing tools:\n%s", out)
	}

	// factory help <role> lists tools with a valid example for all 6 roles.
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester", "assistant"} {
		rc, hout, herr := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"), "help", role)
		if rc != 0 || herr != "" {
			t.Fatalf("factory help %s: code=%d stderr=%q", role, rc, herr)
		}
		if !strings.Contains(hout, "tools") || !strings.Contains(hout, "factory tools") {
			t.Errorf("factory help %s missing tools or its example:\n%s", role, hout)
		}
	}

	// Verify the registered example is accepted by --help.
	cmd := findCommand("tools")
	if cmd == nil {
		t.Fatal("command 'tools' not registered")
	}
	fields := strings.Fields(cmd.Example)
	if len(fields) < 2 || fields[0] != "factory" {
		t.Fatalf("unexpected tools example %q", cmd.Example)
	}
	helpArgs := append(fields[1:], "--help")
	rc, _, herr := runToolsCLI(exe, time.UTC, herdrtest.NewCore("one"), helpArgs...)
	if rc != 0 || herr != "" {
		t.Fatalf("example %q --help failed: code=%d stderr=%q", cmd.Example, rc, herr)
	}
}

func TestCLITools_R5_AC5_AnyoneAccessZeroHerdrCalls(t *testing.T) {
	home := toolsIsolateEnv(t)
	factoryDir := filepath.Join(t.TempDir(), "anyone-factory")
	if err := os.MkdirAll(factoryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	toolsWriteFile(t, filepath.Join(factoryDir, "team.tsv"), "wf-impl\timplementer\tpi\n")
	team := herdrtest.RegisterTeam(t, factoryDir, nil)
	toolsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(factoryDir), "a.jsonl"),
		samplePiSession("wf-impl", "2026-12-13T10:00:00.000Z", "git status", 1000))

	exe := filepath.Join(factoryDir, "bin", "factory")
	fakeHerdr := herdrtest.NewCore("one")

	var outputs []string
	for _, pane := range []string{"wf-impl", "foreign", ""} {
		team.As(t, "")
		if pane == "foreign" {
			t.Setenv("HC_TERMINAL_ID", "t5")
			t.Setenv("FACTORY_LAUNCH_ID", "foreign")
		} else {
			team.As(t, pane)
		}
		code, out, errOut := runToolsCLI(exe, time.UTC, fakeHerdr, "tools")
		if code != 0 || errOut != "" {
			t.Fatalf("caller=%q: code=%d stderr=%q stdout=%q", pane, code, errOut, out)
		}
		outputs = append(outputs, out)
	}
	if outputs[0] != outputs[1] || outputs[1] != outputs[2] {
		t.Fatalf("outputs differed across pane contexts")
	}
	if calls := fakeHerdr.Calls(); len(calls) != 0 {
		t.Fatalf("expected 0 Herdr calls, got %d: %+v", len(calls), calls)
	}
}

func envWithout(base []string, drop map[string]bool, set map[string]string) []string {
	out := make([]string, 0, len(base)+len(set))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if drop[k] {
			continue
		}
		if _, override := set[k]; override {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range set {
		out = append(out, k+"="+v)
	}
	return out
}

func TestCLITools_E2E_VerifyFactory(t *testing.T) {
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	scriptPath := filepath.Join(repoRoot, ".agents", "skills", "verify-factory", "scripts", "verify-factory.sh")
	if _, err := os.Stat(scriptPath); err != nil {
		t.Fatalf("verify-factory.sh missing at %s: %v", scriptPath, err)
	}

	tmp := t.TempDir()
	scratch := filepath.Join(tmp, "scratch")
	evidence := filepath.Join(tmp, "evidence")
	if err := os.MkdirAll(evidence, 0o755); err != nil {
		t.Fatalf("mkdir evidence: %v", err)
	}

	runVF := func(env []string, args ...string) (string, string, error) {
		cmd := exec.Command("bash", append([]string{scriptPath}, args...)...)
		cmd.Env = env
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}

	// Fallback cleanup if any assertion fails before explicit cleanup.
	cleanedUp := false
	t.Cleanup(func() {
		if cleanedUp {
			return
		}
		if _, err := os.Stat(scratch); err == nil {
			_, _, _ = runVF(os.Environ(), "cleanup", "--scratch", scratch, "--evidence", evidence)
		}
	})

	// 1. Launch isolated scratch round preserving host GOCACHE/GOPATH for fast go build.
	launchEnv := envWithout(os.Environ(), map[string]bool{
		"OTEL_EXPORTER_OTLP_ENDPOINT": true,
		"OTEL_SDK_DISABLED":           true,
		"HERDR_PANE_ID":               true,
	}, nil)
	if lOut, lErr, err := runVF(launchEnv, "launch", "--worktree", repoRoot, "--scratch", scratch, "--prefix", "vftools"); err != nil {
		t.Fatalf("verify-factory launch failed: %v\nstdout=%s\nstderr=%s", err, lOut, lErr)
	}

	// 2. Doctor verifies actual build identity, source SHA, and isolation.
	docOut, docErr, err := runVF(launchEnv, "doctor", "--scratch", scratch)
	if err != nil {
		t.Fatalf("verify-factory doctor failed: %v\nstdout=%s\nstderr=%s", err, docOut, docErr)
	}
	if !strings.Contains(docOut, "doctor=OK") {
		t.Fatalf("doctor output missing doctor=OK:\n%s", docOut)
	}
	toolsWriteFile(t, filepath.Join(evidence, "doctor.txt"), docOut)

	// 3. Create synthetic fixtures after launch under separate pi and Claude encodings of resolved <scratch>/round.
	roundDir := filepath.Join(scratch, "round")
	realRound, err := filepath.EvalSymlinks(roundDir)
	if err != nil {
		t.Fatalf("EvalSymlinks(%s): %v", roundDir, err)
	}
	piBase := filepath.Join(tmp, "pi-sessions")
	claudeBase := filepath.Join(tmp, "claude-projects")

	piFile := filepath.Join(piBase, toolsEncodePi(realRound), "pi-e2e.jsonl")
	claudeFile := filepath.Join(claudeBase, toolsEncodeClaude(realRound), "claude-e2e.jsonl")

	secretMarkers := []string{
		"E2E_PROMPT_MARKER",
		"Bearer_E2E_SECRET_111",
		"E2E_CMD_MARKER",
		"ghp_E2ESECRET222",
		"E2E_ERR_MARKER",
		"E2E_PATH_MARKER",
		"E2E_OK_MARKER",
		"E2E_ARG_MARKER",
		"E2E_FILE_MARKER",
		"E2E_READ_MARKER",
		"sidechain-e2e-ignore",
	}

	// Claude fixture: 1 multiline response sharing message.id across 3 lines with 3 distinct tool_use
	// + 1 duplicate tool_use id + 3 tool_result (success, lock_busy, command_timeout) + isSidechain + cost-state.
	// Summed = 10 + 10 + 20 = 40.0s; Merged = union([0,10],[2,12],[5,25]) = 25.0s.
	toolsWriteFile(t, claudeFile, strings.Join([]string{
		`{"type":"assistant","agentName":"e2e-claude","timestamp":"2026-12-13T10:00:00.000Z","message":{"id":"e2e_msg_1","model":"claude-opus-4","content":[{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"bin/factory wait --limit 30"}}]}}`,
		`{"type":"assistant","timestamp":"2026-12-13T10:00:02.000Z","message":{"id":"e2e_msg_1","model":"claude-opus-4","content":[{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"bin/factory wait --limit 30"}},{"type":"tool_use","id":"tu2","name":"Bash","input":{"command":"bin/factory lock suite -- tests/run.sh"}}]}}`,
		`{"type":"assistant","timestamp":"2026-12-13T10:00:05.000Z","message":{"id":"e2e_msg_1","model":"claude-opus-4","content":[{"type":"tool_use","id":"tu3","name":"Bash","input":{"command":"go test ./..."}}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:00:10.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"tu1","is_error":false,"content":"ok"}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:00:12.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"tu2","is_error":true,"content":"Exit code 75\nwith-lock: suite is still held after 60s"}]}}`,
		`{"type":"user","timestamp":"2026-12-13T10:00:25.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"tu3","is_error":true,"content":"Command timed out after 20s"}]}}`,
		`{"type":"assistant","isSidechain":true,"agentName":"sidechain-e2e-ignore","timestamp":"2026-12-13T10:01:00.000Z","message":{"id":"side1","model":"claude-opus-4","content":[{"type":"tool_use","id":"tu_side","name":"Bash","input":{"command":"ls"}}]}}`,
		`{"type":"user","isSidechain":true,"timestamp":"2026-12-13T10:01:02.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"tu_side","is_error":false,"content":"ok"}]}}`,
		`{"type":"cost-state","timestamp":"2026-12-13T10:01:05.000Z","totalCostUSD":4.25}`,
	}, "\n")+"\n")

	// Pi fixture: bash calls (arguments.command) with overlapping/nested intervals [0,20] & [5,10],
	// array-form toolResult content (command_timeout, edit_mismatch), non-shell read, 1 unresolved bash call,
	// usage.cost.total, and secret/raw-content markers.
	// Summed = 20 + 5 + 2 + 3 = 30.0s; Merged = 20 + 2 + 3 = 25.0s.
	toolsWriteFile(t, piFile, strings.Join([]string{
		`{"type":"session_info","name":"e2e-pi"}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"user","content":"E2E_PROMPT_MARKER Bearer_E2E_SECRET_111"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:00.000Z","message":{"role":"assistant","usage":{"output":500,"cost":{"total":1.75}},"content":[` +
			`{"type":"toolCall","id":"p1","name":"bash","arguments":{"command":"bin/factory wait --limit 60 # E2E_CMD_MARKER ghp_E2ESECRET222"}},` +
			`{"type":"toolCall","id":"p2","name":"bash","arguments":{"command":"ls -la /secret/E2E_PATH_MARKER"}},` +
			`{"type":"toolCall","id":"p3","name":"edit","arguments":{"path":"/secret/E2E_ARG_MARKER"}},` +
			`{"type":"toolCall","id":"p4","name":"read","arguments":{"path":"/secret/E2E_READ_MARKER"}},` +
			`{"type":"toolCall","id":"p5","name":"bash","arguments":{"command":"sleep 999"}}` +
			`]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:20.000Z","message":{"role":"toolResult","toolCallId":"p1","durationMs":20000,"isError":true,"content":[{"type":"text","text":"E2E_ERR_MARKER"},{"type":"text","text":"Command timed out after 20s"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:10.000Z","message":{"role":"toolResult","toolCallId":"p2","durationMs":5000,"isError":false,"content":[{"type":"text","text":"E2E_OK_MARKER"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:30.000Z","message":{"role":"toolResult","toolCallId":"p3","durationMs":2000,"isError":true,"content":[{"type":"text","text":"Could not find the exact text in E2E_FILE_MARKER"}]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:00:35.000Z","message":{"role":"toolResult","toolCallId":"p4","durationMs":3000,"isError":false,"content":[{"type":"text","text":"ok"}]}}`,
	}, "\n")+"\n")

	// 4. Sub-run (a): --allow-loopback-otel with loopback 127.0.0.1:0 collector + past-EOF cursors.json.
	var reqCount atomic.Int64
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCount.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer collector.Close()

	cursorsPath := filepath.Join(roundDir, "state", "telemetry", "cursors.json")
	toolsWriteFile(t, cursorsPath, fmt.Sprintf(`{"version":1,"files":{%q:{"offset":999999999},%q:{"offset":999999999}}}`, piFile, claudeFile))

	beforeCursors := toolsSnapshot(t, filepath.Join(roundDir, "state", "telemetry"))
	beforePi := toolsSnapshot(t, piBase)
	beforeClaude := toolsSnapshot(t, claudeBase)

	subRunAEnv := envWithout(os.Environ(), map[string]bool{
		"OTEL_SDK_DISABLED": true,
		"HTTP_PROXY":        true,
		"HTTPS_PROXY":       true,
		"ALL_PROXY":         true,
		"http_proxy":        true,
		"https_proxy":       true,
		"all_proxy":         true,
		"HERDR_PANE_ID":     true,
	}, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": collector.URL,
	})

	outA, errA, err := runVF(subRunAEnv,
		"exec", "--scratch", scratch, "--allow-loopback-otel", "--",
		"bin/factory", "tools",
		"--cwd", roundDir,
		"--pi-sessions", piBase,
		"--claude-projects", claudeBase,
	)
	if err != nil || errA != "" {
		t.Fatalf("Sub-run (a) failed: err=%v stderr=%q\nstdout=%s", err, errA, outA)
	}
	toolsWriteFile(t, filepath.Join(evidence, "subrun-a.out"), outA)

	// Verify exact hand-worked Markdown tables and footer.
	wantSubstrings := []string{
		"## By agent",
		"| e2e-pi | pi | 1 | 1 | 4 | 2 | 2 | 1 | 0 | 30.0s | 25.0s |",
		"| e2e-claude | claude | 1 | 1 | 3 | 1 | 2 | 1 | 0 | 40.0s | 25.0s |",
		"| Total | | 2 | 2 | 7 | 3 | 4 | 2 | 0 | 70.0s | 30.0s |",
		"## By command kind",
		"| wait | 2 | 1 | 1 | 1 | 0 | 30.0s | 20.0s |",
		"| lock | 1 | 0 | 1 | 0 | 0 | 10.0s | 10.0s |",
		"| other | 1 | 1 | 0 | 0 | 0 | 5.0s | 5.0s |",
		"| test | 1 | 0 | 1 | 1 | 0 | 20.0s | 20.0s |",
		"| Total | 5 | 2 | 3 | 2 | 0 | 65.0s | 25.0s |",
		"## By tool",
		"| Total | 7 | 3 | 4 | 2 | 0 | 70.0s | 30.0s |",
		"## Failures",
		"| command_timeout | 2 |",
		"| edit_mismatch | 1 |",
		"| lock_busy | 1 |",
		"| Total | 4 |",
		"+ 1 tool call(s) without a result yet are not included in the counts or durations.",
		"Summed duration adds individual call durations across concurrent calls and agents; it is not elapsed round time.",
		"No cost per tool is estimated",
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(outA, want) {
			t.Errorf("Sub-run (a) missing %q:\n%s", want, outA)
		}
	}

	// Verify zero cost/waste wording and zero secret/raw-content markers in stdout or stderr.
	combinedLower := strings.ToLower(outA + errA)
	for _, forbid := range []string{"$", "usd", "1.75", "4.25", "waste", "redundant", "inefficient"} {
		if strings.Contains(combinedLower, forbid) {
			t.Errorf("Sub-run (a) must not contain %q:\n%s", forbid, outA)
		}
	}
	for _, marker := range secretMarkers {
		if strings.Contains(outA, marker) || strings.Contains(errA, marker) {
			t.Errorf("Sub-run (a) leaked marker %q", marker)
		}
	}

	// Verify 0 HTTP requests, byte+mtime immutability of cursors & fixtures, and 0 fake-Herdr calls.
	if got := reqCount.Load(); got != 0 {
		t.Fatalf("loopback collector received %d requests, want 0", got)
	}
	if !reflect.DeepEqual(beforeCursors, toolsSnapshot(t, filepath.Join(roundDir, "state", "telemetry"))) {
		t.Fatalf("cursors.json or state/telemetry changed during Sub-run (a)")
	}
	if !reflect.DeepEqual(beforePi, toolsSnapshot(t, piBase)) {
		t.Fatalf("pi fixtures changed during Sub-run (a)")
	}
	if !reflect.DeepEqual(beforeClaude, toolsSnapshot(t, claudeBase)) {
		t.Fatalf("claude fixtures changed during Sub-run (a)")
	}
	herdrLog := filepath.Join(scratch, "fake-core", "calls.jsonl")
	if data, err := os.ReadFile(herdrLog); err == nil && len(bytes.TrimSpace(data)) > 0 {
		t.Fatalf("expected zero fake-Herdr calls, got:\n%s", string(data))
	}

	// Also exercise --factory <scratch>/round via <scratch>/bin/factory from <scratch> (R5.AC1).
	factoryCmd := exec.Command(filepath.Join(scratch, "bin", "factory"),
		"tools",
		"--factory", roundDir,
		"--pi-sessions", piBase,
		"--claude-projects", claudeBase,
	)
	factoryCmd.Dir = scratch
	factoryCmd.Env = launchEnv
	var fOut, fErr bytes.Buffer
	factoryCmd.Stdout = &fOut
	factoryCmd.Stderr = &fErr
	if err := factoryCmd.Run(); err != nil || fErr.Len() != 0 {
		t.Fatalf("--factory direct run failed: err=%v stderr=%q", err, fErr.String())
	}
	if fOut.String() != outA {
		t.Fatalf("--factory run stdout differed from Sub-run (a):\n--- --factory ---\n%s\n--- subrun-a ---\n%s", fOut.String(), outA)
	}

	// 5. Sub-run (b): offline exec with state/telemetry/ absent -> identical stdout, state/telemetry/ stays absent.
	if err := os.RemoveAll(filepath.Join(roundDir, "state", "telemetry")); err != nil {
		t.Fatalf("remove state/telemetry: %v", err)
	}
	outB, errB, err := runVF(launchEnv,
		"exec", "--scratch", scratch, "--",
		"bin/factory", "tools",
		"--cwd", roundDir,
		"--pi-sessions", piBase,
		"--claude-projects", claudeBase,
	)
	if err != nil || errB != "" {
		t.Fatalf("Sub-run (b) failed: err=%v stderr=%q\nstdout=%s", err, errB, outB)
	}
	toolsWriteFile(t, filepath.Join(evidence, "subrun-b.out"), outB)
	if outB != outA {
		t.Fatalf("Sub-run (b) stdout differed from Sub-run (a)")
	}
	if _, err := os.Stat(filepath.Join(roundDir, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry should remain absent after Sub-run (b), stat err=%v", err)
	}

	// 6. Cleanup: scratch removed, zero processes survive, evidence preserved.
	cleanOut, cleanErr, err := runVF(launchEnv, "cleanup", "--scratch", scratch, "--evidence", evidence)
	if err != nil {
		t.Fatalf("verify-factory cleanup failed: %v\nstdout=%s\nstderr=%s", err, cleanOut, cleanErr)
	}
	cleanedUp = true
	if !strings.Contains(cleanOut, "cleanup: ok") {
		t.Fatalf("cleanup output missing 'cleanup: ok':\n%s", cleanOut)
	}
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Fatalf("scratch should be removed after cleanup, stat err=%v", err)
	}
	for _, artifact := range []string{"doctor.txt", "subrun-a.out", "subrun-b.out"} {
		info, err := os.Stat(filepath.Join(evidence, artifact))
		if err != nil || info.Size() == 0 {
			t.Fatalf("evidence artifact %s missing or empty after cleanup: err=%v", artifact, err)
		}
	}
}
