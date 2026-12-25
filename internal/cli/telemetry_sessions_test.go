package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func isolateSessionCLIEnv(t *testing.T, home string) {
	t.Helper()
	clearTelemetryEnv(t)
	t.Setenv("HOME", home)
	for _, k := range []string{
		"CLAUDE_CONFIG_DIR",
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY",
		"http_proxy", "https_proxy", "all_proxy",
	} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	t.Setenv("NO_PROXY", "127.0.0.1")
}

func makeSessionCLIFactory(t *testing.T) (root, home, factory string) {
	t.Helper()
	root = t.TempDir()
	home = filepath.Join(root, "home")
	factory = filepath.Join(root, "factory")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(factory, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(factory, "team.tsv"), []byte("wf-orch\torchestrator\tpi\nwf-spec\tspec\tclaude\nwf-tester\ttester\tpi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(factory, "factory.env"), []byte("ROUND=cli-round\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	isolateSessionCLIEnv(t, home)
	return root, home, factory
}

func piSessionDir(t *testing.T, home, factory string) string {
	t.Helper()
	abs, _ := filepath.Abs(factory)
	dir := filepath.Join(home, ".pi", "agent", "sessions", "--"+strings.ReplaceAll(strings.Trim(abs, "/"), "/", "-")+"--")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func claudeSessionDir(t *testing.T, home, factory string) string {
	t.Helper()
	abs, _ := filepath.Abs(factory)
	var b strings.Builder
	for _, r := range abs {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	dir := filepath.Join(home, ".claude", "projects", b.String())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func cliSpansByName(spans []map[string]any, name string) []map[string]any {
	var out []map[string]any
	for _, sp := range spans {
		if sp["name"] == name {
			out = append(out, sp)
		}
	}
	return out
}

func cliSpanTimes(t *testing.T, sp map[string]any) (uint64, uint64) {
	t.Helper()
	s, err1 := strconv.ParseUint(sp["startTimeUnixNano"].(string), 10, 64)
	e, err2 := strconv.ParseUint(sp["endTimeUnixNano"].(string), 10, 64)
	if err1 != nil || err2 != nil {
		t.Fatalf("bad span times: %v %v", err1, err2)
	}
	return s, e
}

func cliAttrStr(sp map[string]any, key string) (string, bool) {
	am := telemetrytest.AttrMap(sp["attributes"])
	v, ok := am[key]
	if !ok {
		return "", false
	}
	s, ok := v["stringValue"].(string)
	return s, ok
}

func TestSessions_R11_AC1_FinalExportFlushesTurnAndSession(t *testing.T) {
	_, home, factory := makeSessionCLIFactory(t)
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, factory, col.URL, "metadata")
	t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")

	piFile := filepath.Join(piSessionDir(t, home, factory), "s1.jsonl")
	if err := os.WriteFile(piFile, []byte(
		`{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:00:00Z"}`+"\n"+
			`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":500,"usage":{"output":5}}}`+"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	now := func() time.Time { return time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC) }
	// Normal export leaves turn and session held.
	code, _, stderr := runCLI([]string{"telemetry", "export", "--factory", factory}, "", now, time.UTC, nil)
	if code != 0 {
		t.Fatalf("normal export exit=%d stderr=%s", code, stderr)
	}
	if len(cliSpansByName(col.Spans(), "agent.turn")) != 0 || len(cliSpansByName(col.Spans(), "agent.session")) != 0 {
		t.Fatalf("normal export must hold turn and session")
	}

	// Final export flushes held turn and session.
	col.Reset()
	code, _, stderr = runCLI([]string{"telemetry", "export", "--final", "--factory", factory}, "", now, time.UTC, nil)
	if code != 0 {
		t.Fatalf("final export exit=%d stderr=%s", code, stderr)
	}
	if len(cliSpansByName(col.Spans(), "agent.turn")) != 1 || len(cliSpansByName(col.Spans(), "agent.session")) != 1 {
		t.Fatalf("final export expected 1 turn and 1 session, got %+v", col.Spans())
	}
}

func TestSessions_R11_AC2_DisabledFinalNoOpWithEnabledSessionContrast(t *testing.T) {
	_, home, factory := makeSessionCLIFactory(t)
	col := telemetrytest.NewCollector(t)

	piFile := filepath.Join(piSessionDir(t, home, factory), "s1.jsonl")
	if err := os.WriteFile(piFile, []byte(
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":500,"usage":{"output":5}}}`+"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	// Pre-existing state/telemetry/other file must remain untouched while disabled.
	stateDir := filepath.Join(factory, "state", "telemetry")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	otherFile := filepath.Join(stateDir, "other")
	if err := os.WriteFile(otherFile, []byte("keep-me\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	now := func() time.Time { return time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC) }
	code, _, stderr := runCLI([]string{"telemetry", "export", "--final", "--factory", factory}, "", now, time.UTC, nil)
	if code != 0 {
		t.Fatalf("disabled --final exit=%d stderr=%s", code, stderr)
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("disabled --final sent %d requests, want 0", len(col.Requests()))
	}
	entries, err := os.ReadDir(stateDir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "other" {
		t.Fatalf("disabled --final modified state/telemetry/: %+v, err=%v", entries, err)
	}
	otherBytes, _ := os.ReadFile(otherFile)
	if string(otherBytes) != "keep-me\n" {
		t.Fatalf("state/telemetry/other changed: %q", string(otherBytes))
	}

	// Enabled contrast with the same files (finding 0.9: assert session spans arrived, not merely len(reqs)>0!).
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, factory, col.URL, "metadata")
	t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
	code, _, stderr = runCLI([]string{"telemetry", "export", "--final", "--factory", factory}, "", now, time.UTC, nil)
	if code != 0 {
		t.Fatalf("enabled contrast exit=%d stderr=%s", code, stderr)
	}
	spans := col.Spans()
	if len(cliSpansByName(spans, "gen_ai.chat")) != 1 || len(cliSpansByName(spans, "agent.turn")) != 1 || len(cliSpansByName(spans, "agent.session")) != 1 {
		t.Fatalf("enabled contrast missing session spans: %+v", spans)
	}
}

func TestSessions_R11_AC3_FailedFinalCarriesOverToNormalExport(t *testing.T) {
	_, home, factory := makeSessionCLIFactory(t)
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, factory, col.URL, "metadata")
	t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")

	eventsJSONL := strings.Join([]string{
		`{"seq":1,"at":"2026-01-01T00:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"cli-round","version":"0.6.0"},"text":""}`,
		`{"seq":2,"at":"2026-01-01T00:00:01.000Z","actor":"wf-orch","type":"item.added","item":"A","ref":null,"data":{"title":"A","kind":"feature","feature":"fa","source":"plan","worktrees":[{"repo":"r","path":"wt/r/a","branch":"fa","base":"main"}]},"text":""}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(factory, "board", "events.jsonl"), []byte(eventsJSONL), 0o644); err != nil {
		t.Fatal(err)
	}
	piFile := filepath.Join(piSessionDir(t, home, factory), "s1.jsonl")
	if err := os.WriteFile(piFile, []byte(
		`{"type":"message","id":"u1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"Item A: go"}}`+"\n"+
			`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":500,"usage":{"output":5}}}`+"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	now := func() time.Time { return time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC) }
	// First run: normal export succeeds (delivers gen_ai.chat), so closing pass is what hits 503 on --final.
	code, _, _ := runCLI([]string{"telemetry", "export", "--factory", factory}, "", now, time.UTC, nil)
	if code != 0 {
		t.Fatalf("initial normal export failed: %d", code)
	}
	col.Reset()

	// Second run: --final hits 503 on closing pass (turn + session).
	col.SetStatuses(503)
	code, _, _ = runCLI([]string{"telemetry", "export", "--final", "--factory", factory}, "", now, time.UTC, nil)
	if code == 0 {
		t.Fatalf("expected non-zero exit on 503")
	}
	attempt1 := col.Spans()
	attempt1IDs := map[string]string{}
	for _, sp := range attempt1 {
		attempt1IDs[sp["name"].(string)] = sp["spanId"].(string)
	}
	if attempt1IDs["agent.turn"] == "" || attempt1IDs["agent.session"] == "" {
		t.Fatalf("expected turn and session attempted on 503: %+v", attempt1IDs)
	}

	// Third run: normal export (no --final!) against 200 finishes carried-over final pass with same spanIds + roots!
	col.Reset()
	col.SetStatuses(200, 200, 200)
	code, _, stderr := runCLI([]string{"telemetry", "export", "--factory", factory}, "", now, time.UTC, nil)
	if code != 0 {
		t.Fatalf("carried-over normal export exit=%d stderr=%s", code, stderr)
	}
	spans2 := col.Spans()
	counts := map[string]int{}
	attempt2IDs := map[string]string{}
	for _, sp := range spans2 {
		name := sp["name"].(string)
		counts[name]++
		attempt2IDs[name] = sp["spanId"].(string)
	}
	for _, name := range []string{"agent.turn", "agent.session", "factory.item", "factory.round"} {
		if counts[name] != 1 {
			t.Fatalf("%s count = %d, want 1", name, counts[name])
		}
	}
	if attempt2IDs["agent.turn"] != attempt1IDs["agent.turn"] || attempt2IDs["agent.session"] != attempt1IDs["agent.session"] {
		t.Fatalf("retry spanIds differed: %+v vs %+v", attempt2IDs, attempt1IDs)
	}
}

func TestSessions_R11_AC4_IncompatibleModesExit2(t *testing.T) {
	_, _, factory := makeSessionCLIFactory(t)
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

	now := func() time.Time { return time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC) }
	for _, args := range [][]string{
		{"telemetry", "status", "--final", "--factory", factory},
		{"telemetry", "export", "--final", "status", "--factory", factory},
	} {
		code, _, stderr := runCLI(args, "", now, time.UTC, nil)
		if code != 2 {
			t.Fatalf("args %v exit=%d, want 2 (stderr=%q)", args, code, stderr)
		}
		if !strings.Contains(stderr, "usage:") {
			t.Fatalf("args %v expected usage on stderr, got %q", args, stderr)
		}
	}
	if len(col.Requests()) != 0 {
		t.Fatalf("incompatible modes sent %d requests, want 0", len(col.Requests()))
	}
}

func TestSessions_R11_AC6_FinalExportFailureExitsNonZero(t *testing.T) {
	_, home, factory := makeSessionCLIFactory(t)
	col := telemetrytest.NewCollector(t)
	col.SetStatuses(503)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	telemetrytest.Yes(t, factory, col.URL, "metadata")
	t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")

	piFile := filepath.Join(piSessionDir(t, home, factory), "s1.jsonl")
	if err := os.WriteFile(piFile, []byte(
		`{"type":"message","id":"r1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","model":"m1","timestamp":1767225601000,"durationMs":500,"usage":{"output":5}}}`+"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC) }
	code, _, stderr := runCLI([]string{"telemetry", "export", "--final", "--factory", factory}, "", now, time.UTC, nil)
	if code != 1 {
		t.Fatalf("failed --final exit=%d, want 1", code)
	}
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if len(lines) != 1 || lines[0] == "" {
		t.Fatalf("expected single sanitized line on stderr, got %q", stderr)
	}
	if strings.Contains(stderr, home) {
		t.Fatalf("stderr leaked home path: %q", stderr)
	}
}

func TestSessions_EndToEnd_Binary(t *testing.T) {
	_, home, factory := makeSessionCLIFactory(t)
	col := telemetrytest.NewCollector(t)
	telemetrytest.Yes(t, factory, col.URL, "metadata")

	// Compile real ./cmd/factory binary into t.TempDir().
	binPath := filepath.Join(t.TempDir(), "factory")
	build := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/factory: %v\n%s", err, string(out))
	}

	// Set up realistic multi-agent scratch round: board/events.jsonl, team.tsv, state/panes.tsv, spool, pi & Claude sessions.
	eventsJSONL := strings.Join([]string{
		`{"seq":1,"at":"2026-01-01T00:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"cli-round","version":"0.6.0"},"text":""}`,
		`{"seq":2,"at":"2026-01-01T00:00:01.000Z","actor":"wf-orch","type":"item.added","item":"A","ref":null,"data":{"title":"Item A","kind":"feature","feature":"feat-a","source":"plan","worktrees":[{"repo":"r","path":"wt/r/core","branch":"feat-a","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-01-01T00:00:02.000Z","actor":"wf-orch","type":"item.added","item":"C","ref":null,"data":{"title":"Item C","kind":"feature","feature":"feat-c","source":"plan","worktrees":[{"repo":"r","path":"wt/r/extra","branch":"feat-c","base":"main"}]},"text":""}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(factory, "board", "events.jsonl"), []byte(eventsJSONL), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(factory, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(factory, "state", "panes.tsv"), []byte("wf-orch\tp-1\t100\nwf-spec\tp-2\t101\nwf-tester\tp-3\t102\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeCLISpool(t, factory, `{"v":1,"kind":"span","name":"lock.run","item":"A","start":1767225590,"end":1767225595,"attrs":{"lock.resource":"suite"}}`+"\n")

	// Orchestrator pi session: dispatches to wf-spec (T=10..20), loads a skill, runs a failed tool call, compacts.
	orchFile := filepath.Join(piSessionDir(t, home, factory), "orch.jsonl")
	if err := os.WriteFile(orchFile, []byte(strings.Join([]string{
		`{"type":"session","id":"s-orch","cwd":"/f","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"message","id":"or1","timestamp":"2026-01-01T00:00:10Z","message":{"role":"assistant","model":"m1","provider":"p1","timestamp":1767225610000,"durationMs":500,"usage":{"input":10,"output":20,"cacheRead":0,"cacheWrite":0},"content":[{"type":"toolCall","id":"disp-c","name":"bash","arguments":{"command":"herdr agent prompt wf-spec \"Item C: queued work\""}},{"type":"toolCall","id":"fail-c","name":"bash","arguments":{"command":"false"}}]}}`,
		`{"type":"message","id":"otr1","timestamp":"2026-01-01T00:00:20Z","message":{"role":"toolResult","toolCallId":"disp-c","timestamp":1767225620000,"durationMs":10000,"content":"sent"}}`,
		`{"type":"message","id":"otr2","timestamp":"2026-01-01T00:00:22Z","message":{"role":"toolResult","toolCallId":"fail-c","timestamp":1767225622000,"durationMs":100,"isError":true,"content":"SECRET_MARKER_LEAK\nCommand exited with code 2"}}`,
		`{"type":"compaction","id":"ocmp","timestamp":"2026-01-01T00:00:25Z","tokensBefore":12000}`,
	}, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Tester pi session -> integration scope.
	testerFile := filepath.Join(piSessionDir(t, home, factory), "tester.jsonl")
	if err := os.WriteFile(testerFile, []byte(strings.Join([]string{
		`{"type":"session_info","name":"wf-tester","timestamp":"2026-01-01T00:00:05Z"}`,
		`{"type":"message","id":"tr1","timestamp":"2026-01-01T00:00:06Z","message":{"role":"assistant","model":"m1","timestamp":1767225606000,"durationMs":100,"usage":{"output":5}}}`,
	}, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Spec Claude Code session: item A, then queued prompt for item C at T=15s (linked to disp-c!), loads walden skill.
	specFile := filepath.Join(claudeSessionDir(t, home, factory), "spec.jsonl")
	if err := os.WriteFile(specFile, []byte(strings.Join([]string{
		`{"type":"user","sessionId":"sc-spec","agentName":"wf-spec","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":"Item A: start"}}`,
		`{"type":"assistant","sessionId":"sc-spec","agentName":"wf-spec","timestamp":"2026-01-01T00:00:05Z","message":{"id":"sm1","model":"cm","usage":{"output_tokens":10},"content":[{"type":"tool_use","id":"sk1","name":"Skill","input":{"skill":"walden"}}]}}`,
		`{"type":"user","sessionId":"sc-spec","agentName":"wf-spec","timestamp":"2026-01-01T00:00:25Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"sk1","content":"loaded"}]}}`,
		`{"type":"attachment","sessionId":"sc-spec","agentName":"wf-spec","timestamp":"2026-01-01T00:00:15Z","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"Item C: queued work"}}`,
		`{"type":"assistant","sessionId":"sc-spec","agentName":"wf-spec","timestamp":"2026-01-01T00:00:30Z","message":{"id":"sm2","model":"cm","usage":{"output_tokens":15},"content":[{"type":"text","text":"done"}]}}`,
	}, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	runBin := func(args ...string) {
		t.Helper()
		cmd := exec.Command(binPath, args...)
		cmd.Env = []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + home,
			"NO_PROXY=127.0.0.1",
			"OTEL_EXPORTER_OTLP_ENDPOINT=" + col.URL,
			"OTEL_EXPORTER_OTLP_COMPRESSION=none",
			"FACTORY_OTEL_CAPTURE=metadata",
		}
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s %v failed: %v\n%s", binPath, args, err, out.String())
		}
	}

	// Normal export, then final export.
	runBin("telemetry", "export", "--factory", factory)
	runBin("telemetry", "export", "--final", "--factory", factory)

	spans := col.Spans()
	if len(spans) < 12 {
		t.Fatalf("expected >= 12 spans in E2E round, got %d", len(spans))
	}

	// Verify tree containment: 0 spans outside parent.
	byID := map[string]map[string]any{}
	for _, sp := range spans {
		byID[sp["spanId"].(string)] = sp
	}
	for _, sp := range spans {
		pid, _ := sp["parentSpanId"].(string)
		if pid == "" {
			continue
		}
		parent, ok := byID[pid]
		if !ok {
			t.Fatalf("span %s missing parent %s", sp["name"], pid)
		}
		cs, ce := cliSpanTimes(t, sp)
		ps, pe := cliSpanTimes(t, parent)
		if cs < ps || ce > pe {
			t.Fatalf("span %s [%d,%d] outside parent %s [%d,%d]", sp["name"], cs, ce, parent["name"], ps, pe)
		}
	}

	// Verify 2 factory.item roots (A and C) and 1 factory.round root.
	if len(cliSpansByName(spans, "factory.item")) != 2 || len(cliSpansByName(spans, "factory.round")) != 1 {
		t.Fatalf("roots mismatch: items=%d round=%d", len(cliSpansByName(spans, "factory.item")), len(cliSpansByName(spans, "factory.round")))
	}

	// Verify dispatch link on wf-spec's item C session.
	linked := false
	for _, sp := range cliSpansByName(spans, "agent.session") {
		if an, _ := cliAttrStr(sp, "agent.name"); an == "wf-spec" {
			if iid, _ := cliAttrStr(sp, "factory.item.id"); iid == "C" {
				rawLinks, _ := sp["links"].([]any)
				if len(rawLinks) == 1 {
					linked = true
				}
			}
		}
	}
	if !linked {
		t.Fatalf("expected dispatch link on wf-spec item C agent.session")
	}

	// Verify scopes (item, integration, round all present).
	scopes := map[string]bool{}
	for _, sp := range spans {
		sc, _ := cliAttrStr(sp, "factory.scope")
		scopes[sc] = true
	}
	if !scopes["item"] || !scopes["integration"] || !scopes["round"] {
		t.Fatalf("expected all 3 scopes, got %+v", scopes)
	}

	// Verify zero leaks in metadata mode (SECRET_MARKER_LEAK must not appear).
	for _, req := range col.Requests() {
		raw, _ := json.Marshal(req.Body)
		if strings.Contains(string(raw), "SECRET_MARKER_LEAK") {
			t.Fatalf("metadata capture leaked SECRET_MARKER_LEAK")
		}
	}
	_ = cli.Main
}
