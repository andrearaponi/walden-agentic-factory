package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func TestCoreHistoricalAndCurrentReports(t *testing.T) {
	home := toolsIsolateEnv(t)
	dir := makeStatusFactory(t, "test-r10", "impl1\timplementer\tpi\n")
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HC_TERMINAL_ID", "t7")
	t.Setenv("FACTORY_LAUNCH_ID", "stale")
	toolsWriteFile(t, filepath.Join(dir, "board", "events.jsonl"), reworkEventsFixture())
	toolsWriteFile(t, filepath.Join(dir, "state", "telemetry", "cursors.json"), "not used by reports\n")
	panes := filepath.Join(dir, "state", "panes.tsv")
	exe := filepath.Join(dir, "bin", "factory")
	client := herdrtest.NewCore("offline")
	history := map[string]string{}
	for _, cmd := range []string{"herdr agent prompt impl1 work", "/usr/bin/hc send t1 work", "bin/factory agents send impl1 --text work"} {
		switch cmd {
		case "herdr agent prompt impl1 work":
			toolsWriteFile(t, panes, "impl1\tp1\twindow\n")
		case "/usr/bin/hc send t1 work":
			if err := os.Remove(panes); err != nil {
				t.Fatal(err)
			}
			herdrtest.RegisterTeam(t, dir, nil)
		}
		writeCoreReportSession(t, home, dir, cmd)
		before := snapshot(t, dir) + snapshot(t, home)
		for _, report := range []string{"costs", "tools", "rework"} {
			code, out, se := runCLI(t, Env{Args: []string{report}, Exe: exe, Zone: time.UTC, Herdr: client})
			if code != 0 || se != "" {
				t.Fatalf("%s: %d %s %s", report, code, out, se)
			}
			expected := map[string]string{"costs": "| 0.25 |", "tools": "| herdr | 1 | 1 | 0 |", "rework": "| X | 0.25 | 0.00 |"}
			if !strings.Contains(out, expected[report]) {
				t.Fatalf("wrong %s total:\n%s", report, out)
			}
			if old := history[report]; old != "" && old != out {
				t.Fatalf("%s changed historical totals:\n%s\n%s", cmd, old, out)
			}
			history[report] = out
		}
		if before != snapshot(t, dir)+snapshot(t, home) || len(client.Calls()) != 0 || len(col.Requests()) != 0 {
			t.Fatal("offline read changed files, queried Core or exported telemetry")
		}
	}
}

func writeCoreReportSession(t *testing.T, home, dir, cmd string) {
	t.Helper()
	toolsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", toolsEncodePi(dir), "example.jsonl"), fmt.Sprintf(`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:30Z"}
{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:40Z","message":{"role":"user","content":"Item X: work"}}
{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":1000,"cost":{"total":0.25}},"content":[{"type":"toolCall","id":"p1","name":"bash","arguments":{"command":%q}}]}}
{"type":"message","timestamp":"2026-12-13T10:02:01Z","message":{"role":"toolResult","toolCallId":"p1","durationMs":1000,"isError":false,"content":"ok"}}
`, cmd))
}

func TestCoreOfflineCommandIsolation(t *testing.T) {
	home := toolsIsolateEnv(t)
	c := compiledRound(t, buildServeBinary(t))
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(c.dir, "team.tsv"), "impl1\timplementer\tpi\n")
	write(t, filepath.Join(c.dir, "board", "events.jsonl"), reworkEventsFixture())
	writeCoreReportSession(t, home, c.dir, "hc send t1 work")
	herdrtest.RegisterTeam(t, c.dir, nil)
	t.Setenv("HC_TERMINAL_ID", "t1")
	t.Setenv("HC_TERMINAL_SOCKET", os.Getenv("HC_SOCKET"))
	t.Setenv("FACTORY_LAUNCH_ID", "retired")
	trip := filepath.Join(c.rt.Root, "consulted")
	t.Setenv("FACTORY_TRIPWIRE", trip)
	for _, tool := range []string{"hc", "herdr", "herdr-core", "herdr-app"} {
		write(t, filepath.Join(c.rt.Bin, tool), "#!/bin/sh\necho \"$0 $*\" >> \"$FACTORY_TRIPWIRE\"\nexit 97\n")
	}
	check := func(want string, args ...string) {
		t.Helper()
		cmd := c.command("", args...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		wantErr := ""
		if args[0] == "lock" {
			wantErr = "with-lock: scratch released\n"
		}
		if err != nil || stderr.String() != wantErr || !strings.Contains(string(out), want) {
			t.Fatalf("%v: want %q, got %q %q %v", args, want, out, stderr.String(), err)
		}
		if _, err := os.Stat(trip); !os.IsNotExist(err) {
			t.Fatalf("%v tried a runtime: %s", args, readFile(t, trip))
		}
	}
	check("agents send", "--help")
	check("agents read", "help", "orchestrator")
	check("--control", "agents", "send", "--help")
	check(`"claude"`, "agents", "kinds", "--json")
	check("agents up --dry-run", "init", filepath.Join(c.rt.Root, "next"), "--skill", root)
	check("offline child", "lock", "scratch", "--", "sh", "-c", "echo offline child")
	check("disabled", "telemetry", "status")
	check("", "telemetry", "export")
	state := filepath.Join(c.dir, "state", "telemetry")
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("disabled commands created telemetry")
	}

	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
	telemetrytest.Yes(t, c.dir, col.URL, "metadata")
	check("| 0.25 |", "costs")
	check("| herdr | 1 | 1 | 0 |", "tools")
	check("| X | 0.25 | 0.00 |", "rework")
	if len(col.Requests()) != 0 {
		t.Fatal("report exported telemetry")
	}
	check("recorded", "lock", "scratch", "--", "sh", "-c", "echo recorded")
	check("", "telemetry", "export")
	check("", "telemetry", "export", "--final")
	check(" ok", "telemetry", "status")
	found := false
	for _, span := range col.Spans() {
		if span["name"] == "factory.round" {
			found = true
		}
	}
	if !found {
		t.Fatal("no round root reached loopback")
	}

	// Positive control: the same binary, PATH and registration must trip
	// the sentinel on a command that actually needs live information.
	out, err := c.command("", "agents", "list").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Core unavailable") || !strings.Contains(readFile(t, trip), "/hc connect") {
		t.Fatalf("tripwire not active: %s %v", out, err)
	}
}
