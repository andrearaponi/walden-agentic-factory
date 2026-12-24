package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/costs"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

func costsIsolateEnv(t *testing.T) string {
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

func costsEncodePi(p string) string {
	return "--" + strings.ReplaceAll(strings.Trim(p, "/"), "/", "-") + "--"
}

func costsEncodeClaude(p string) string {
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

func costsWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

type costsFileSnap struct {
	data  []byte
	mtime time.Time
	isDir bool
}

func costsSnapshot(t *testing.T, root string) map[string]costsFileSnap {
	t.Helper()
	out := make(map[string]costsFileSnap)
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
		snap := costsFileSnap{mtime: info.ModTime(), isDir: d.IsDir()}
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

func runCostsCLI(exe string, zone *time.Location, fakeHerdr *herdrtest.Core, argv ...string) (int, string, string) {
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

func TestCosts_R1_AC4_FlagOverridesAndTildeExpansion(t *testing.T) {
	home := costsIsolateEnv(t)
	root := t.TempDir()

	exeFactory := filepath.Join(root, "exe-factory")
	flagFactory := filepath.Join(root, "flag-factory")
	cwdTarget := filepath.Join(root, "plain-cwd-no-team")
	tildeCwd := filepath.Join(home, "tilde-cwd")
	tildePi := filepath.Join(home, "tilde-pi")
	tildeClaude := filepath.Join(home, "tilde-claude")

	for _, d := range []string{exeFactory, flagFactory, cwdTarget, tildeCwd} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Default sessions for exeFactory and flagFactory (must NOT appear when overridden).
	costsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", costsEncodePi(exeFactory), "exe.jsonl"),
		`{"type":"session_info","name":"exe-agent"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":9000,"cost":{"total":1.0}},"content":[]}}`+"\n")
	costsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", costsEncodePi(flagFactory), "flag.jsonl"),
		`{"type":"session_info","name":"flag-agent"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":8000,"cost":{"total":1.0}},"content":[]}}`+"\n")
	// Default ~/.pi for cwdTarget (must NOT appear when --pi-sessions overrides it).
	costsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", costsEncodePi(cwdTarget), "def.jsonl"),
		`{"type":"session_info","name":"default-pi-ignored"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":7000,"cost":{"total":1.0}},"content":[]}}`+"\n")

	// Custom tilde-pi and tilde-claude for cwdTarget.
	costsWriteFile(t, filepath.Join(tildePi, costsEncodePi(cwdTarget), "p.jsonl"),
		`{"type":"session_info","name":"cwd-pi"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":0.5}},"content":[]}}`+"\n")
	costsWriteFile(t, filepath.Join(tildeClaude, costsEncodeClaude(cwdTarget), "c.jsonl"),
		`{"type":"agent-name","agentName":"cwd-claude"}`+"\n"+
			`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":2000},"content":[]}}`+"\n"+
			`{"type":"cost-state","totalCostUSD":1.25}`+"\n")

	// Custom tilde-pi for ~/tilde-cwd.
	costsWriteFile(t, filepath.Join(tildePi, costsEncodePi(tildeCwd), "p2.jsonl"),
		`{"type":"session_info","name":"tilde-cwd-agent"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T12:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":3000,"cost":{"total":0.75}},"content":[]}}`+"\n")

	exe := filepath.Join(exeFactory, "bin", "factory")

	// 1. --cwd overrides --factory and Exe parent; --pi-sessions and --claude-projects expand ~/.
	code, out, errOut := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"costs", "--factory", flagFactory, "--cwd", cwdTarget,
		"--pi-sessions", "~/tilde-pi", "--claude-projects", "~/tilde-claude")
	if code != 0 || errOut != "" {
		t.Fatalf("run 1: code=%d stderr=%q stdout=%q", code, errOut, out)
	}
	for _, want := range []string{"| cwd-pi |", "| cwd-claude |"} {
		if !strings.Contains(out, want) {
			t.Fatalf("run 1 missing %q:\n%s", want, out)
		}
	}
	for _, forbid := range []string{"exe-agent", "flag-agent", "default-pi-ignored"} {
		if strings.Contains(out, forbid) {
			t.Fatalf("run 1 should not contain %q:\n%s", forbid, out)
		}
	}

	// 2. --cwd also expands leading ~/ and bare ~.
	code, out, errOut = runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"costs", "--cwd", "~/tilde-cwd",
		"--pi-sessions", "~/tilde-pi", "--claude-projects", "~/tilde-claude")
	if code != 0 || errOut != "" {
		t.Fatalf("run 2: code=%d stderr=%q stdout=%q", code, errOut, out)
	}
	if !strings.Contains(out, "| tilde-cwd-agent |") {
		t.Fatalf("run 2 missing tilde-cwd-agent:\n%s", out)
	}

	// 3. Bare --cwd ~ expands to HOME.
	costsWriteFile(t, filepath.Join(tildePi, costsEncodePi(home), "p3.jsonl"),
		`{"type":"session_info","name":"bare-tilde-agent"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T13:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1500,"cost":{"total":0.5}},"content":[]}}`+"\n")
	code, out, errOut = runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"costs", "--cwd", "~",
		"--pi-sessions", "~/tilde-pi", "--claude-projects", "~/tilde-claude")
	if code != 0 || errOut != "" {
		t.Fatalf("run 3 (bare ~): code=%d stderr=%q stdout=%q", code, errOut, out)
	}
	if !strings.Contains(out, "| bare-tilde-agent |") {
		t.Fatalf("run 3 missing bare-tilde-agent:\n%s", out)
	}

	// 4. ExpandTilde and costs.Read honor injected Options.LookupEnv("HOME") over process HOME.
	altHome := filepath.Join(root, "alt-home")
	altPi := filepath.Join(altHome, "alt-pi")
	costsWriteFile(t, filepath.Join(altPi, costsEncodePi(altHome), "p4.jsonl"),
		`{"type":"session_info","name":"lookup-home-agent"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T14:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":2500,"cost":{"total":0.5}},"content":[]}}`+"\n")
	lookupAlt := func(k string) (string, bool) {
		if k == "HOME" {
			return altHome, true
		}
		return "", false
	}
	if got := costs.ExpandTilde("~", lookupAlt); got != altHome {
		t.Fatalf("ExpandTilde(\"~\", lookupAlt) = %q, want %q", got, altHome)
	}
	if got := costs.ExpandTilde("~/alt-pi", lookupAlt); got != altPi {
		t.Fatalf("ExpandTilde(\"~/alt-pi\", lookupAlt) = %q, want %q", got, altPi)
	}
	repAlt, err := costs.Read(costs.Options{
		TargetDir:         "~",
		PiSessionsDir:     "~/alt-pi",
		ClaudeProjectsDir: "~/alt-claude",
		LookupEnv:         lookupAlt,
	})
	if err != nil {
		t.Fatalf("costs.Read with alt HOME LookupEnv failed: %v", err)
	}
	if len(repAlt.Rows) != 1 || repAlt.Rows[0].Agent != "lookup-home-agent" {
		t.Fatalf("unexpected rows from alt HOME LookupEnv: %+v", repAlt.Rows)
	}
}

func TestCosts_R1_AC5_NoSessionsRefusal(t *testing.T) {
	costsIsolateEnv(t)

	t.Run("empty_folders", func(t *testing.T) {
		root := t.TempDir()
		factory := filepath.Join(root, "factory")
		piBase := filepath.Join(root, "pi")
		claudeBase := filepath.Join(root, "claude")
		if err := os.MkdirAll(factory, 0o755); err != nil {
			t.Fatal(err)
		}

		code, out, errOut := runCostsCLI(filepath.Join(factory, "bin", "factory"), time.UTC, herdrtest.NewCore("one"),
			"costs", "--pi-sessions", piBase, "--claude-projects", claudeBase)
		if code != 1 || out != "" {
			t.Fatalf("code=%d stdout=%q stderr=%q, want code=1 empty stdout", code, out, errOut)
		}
		if !strings.Contains(errOut, "factory costs: no session with a response in:") {
			t.Fatalf("stderr missing message: %q", errOut)
		}
		if strings.Contains(errOut, "since then") {
			t.Fatalf("stderr must not mention 'since then' when --since omitted: %q", errOut)
		}
		wantPi := filepath.Join(piBase, costsEncodePi(factory))
		wantClaude := filepath.Join(claudeBase, costsEncodeClaude(factory))
		if !strings.Contains(errOut, wantPi) || !strings.Contains(errOut, wantClaude) {
			t.Fatalf("stderr missing searched folders (%q, %q): %q", wantPi, wantClaude, errOut)
		}
	})

	t.Run("zero_response_files", func(t *testing.T) {
		root := t.TempDir()
		factory := filepath.Join(root, "factory")
		piBase := filepath.Join(root, "pi")
		claudeBase := filepath.Join(root, "claude")
		if err := os.MkdirAll(factory, 0o755); err != nil {
			t.Fatal(err)
		}

		costsWriteFile(t, filepath.Join(piBase, costsEncodePi(factory), "empty.jsonl"),
			`{"type":"session_info","name":"empty-pi"}`+"\n"+
				`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"user","content":[]}}`+"\n")
		costsWriteFile(t, filepath.Join(claudeBase, costsEncodeClaude(factory), "empty.jsonl"),
			`{"type":"agent-name","agentName":"empty-claude"}`+"\n"+
				`{"type":"cost-state","totalCostUSD":1.0}`+"\n")

		code, out, errOut := runCostsCLI(filepath.Join(factory, "bin", "factory"), time.UTC, herdrtest.NewCore("one"),
			"costs", "--pi-sessions", piBase, "--claude-projects", claudeBase)
		if code != 1 || out != "" {
			t.Fatalf("code=%d stdout=%q stderr=%q, want code=1 empty stdout", code, out, errOut)
		}
		if strings.Contains(errOut, "since then") {
			t.Fatalf("stderr must not mention 'since then' when --since omitted: %q", errOut)
		}
		if !strings.Contains(errOut, filepath.Join(piBase, costsEncodePi(factory))) ||
			!strings.Contains(errOut, filepath.Join(claudeBase, costsEncodeClaude(factory))) {
			t.Fatalf("stderr missing searched folders: %q", errOut)
		}
	})

	t.Run("since_after_all_and_long_claude_prefix", func(t *testing.T) {
		root := t.TempDir()
		// 222 chars: > 200 so Claude uses the 200-char prefix fallback, yet < 255 so the pi folder name fits NAME_MAX.
		target := "/virtual-round/" + strings.Repeat("seg-", 50) + "factory"
		piBase := filepath.Join(root, "pi")
		claudeBase := filepath.Join(root, "claude")

		costsWriteFile(t, filepath.Join(piBase, costsEncodePi(target), "old.jsonl"),
			`{"type":"session_info","name":"old-pi"}`+"\n"+
				`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":1.0}},"content":[]}}`+"\n")

		code, out, errOut := runCostsCLI(filepath.Join(root, "bin", "factory"), time.UTC, herdrtest.NewCore("one"),
			"costs", "--cwd", target, "--pi-sessions", piBase, "--claude-projects", claudeBase,
			"--since", "2026-11-20 12:00")
		if code != 1 || out != "" {
			t.Fatalf("code=%d stdout=%q stderr=%q, want code=1 empty stdout", code, out, errOut)
		}
		if !strings.Contains(errOut, "factory costs: no session with a response since then in:") {
			t.Fatalf("stderr missing 'since then': %q", errOut)
		}
		wantPi := filepath.Join(piBase, costsEncodePi(target))
		wantClaudePrefix := filepath.Join(claudeBase, costsEncodeClaude(target)[:200])
		if !strings.Contains(errOut, wantPi) || !strings.Contains(errOut, wantClaudePrefix) {
			t.Fatalf("stderr missing folders (%q, %q): %q", wantPi, wantClaudePrefix, errOut)
		}
	})
}

func TestCosts_R1_AC7_ReadOnlyOfflineZeroSideEffects(t *testing.T) {
	costsIsolateEnv(t)

	root := t.TempDir()
	factory := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")

	costsWriteFile(t, filepath.Join(factory, "PLAN.md"), "# plan\n")
	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(factory), "p1.jsonl"),
		`{"type":"session_info","name":"pi-ro"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":0.5}},"content":[]}}`+"\n")
	costsWriteFile(t, filepath.Join(claudeBase, costsEncodeClaude(factory), "s1.jsonl"),
		`{"type":"agent-name","agentName":"claude-ro"}`+"\n"+
			`{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"output_tokens":2000},"content":[]}}`+"\n"+
			`{"type":"cost-state","totalCostUSD":1.0}`+"\n")
	costsWriteFile(t, filepath.Join(claudeBase, costsEncodeClaude(factory), "s1", "subagents", "a1.jsonl"),
		`{"type":"assistant","timestamp":"2026-11-20T11:05:00.000Z","isSidechain":true,"message":{"id":"m2","model":"claude-small","usage":{"output_tokens":500},"content":[]}}`+"\n")

	collector := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	fakeHerdr := herdrtest.NewCore("one")

	beforeFactory := costsSnapshot(t, factory)
	beforePi := costsSnapshot(t, piBase)
	beforeClaude := costsSnapshot(t, claudeBase)

	code, out, errOut := runCostsCLI(filepath.Join(factory, "bin", "factory"), time.UTC, fakeHerdr,
		"costs", "--factory", factory, "--pi-sessions", piBase, "--claude-projects", claudeBase)
	if code != 0 || errOut != "" || !strings.Contains(out, "| pi-ro |") || !strings.Contains(out, "| claude-ro |") {
		t.Fatalf("unexpected result: code=%d stderr=%q stdout=%q", code, errOut, out)
	}

	if _, err := os.Stat(filepath.Join(factory, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry must not exist, stat err=%v", err)
	}
	if !reflect.DeepEqual(beforeFactory, costsSnapshot(t, factory)) {
		t.Fatalf("factory folder mutated during factory costs")
	}
	if !reflect.DeepEqual(beforePi, costsSnapshot(t, piBase)) {
		t.Fatalf("pi sessions folder mutated during factory costs")
	}
	if !reflect.DeepEqual(beforeClaude, costsSnapshot(t, claudeBase)) {
		t.Fatalf("claude projects folder mutated during factory costs")
	}
	if reqs := collector.Requests(); len(reqs) != 0 {
		t.Fatalf("expected 0 HTTP requests to OTLP collector, got %d", len(reqs))
	}
	if calls := fakeHerdr.Calls(); len(calls) != 0 {
		t.Fatalf("expected 0 Herdr calls, got %+v", calls)
	}
}

func TestCosts_R3_AC5_InvalidSinceExits2(t *testing.T) {
	costsIsolateEnv(t)
	root := t.TempDir()
	exe := filepath.Join(root, "bin", "factory")

	badValues := []string{
		"yesterday",
		"2026-11-20",
		"2026-02-30 10:00",
		"",
		"2026-1-01 10:00",
		" 2026-11-20 10:00",
		"2026-11-20 24:00",
		"2026-11-20  2:30",
		"2026-11-20 2:30",
		"2026-11-20  12:30",
	}
	for _, val := range badValues {
		code, out, errOut := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"), "costs", "--since", val)
		if code != 2 || out != "" {
			t.Errorf("--since %q: code=%d stdout=%q stderr=%q, want exit 2 and empty stdout", val, code, out, errOut)
			continue
		}
		for _, want := range []string{"--since", "YYYY-MM-DD HH:MM", "usage: factory costs"} {
			if !strings.Contains(errOut, want) {
				t.Errorf("--since %q: stderr missing %q: %q", val, want, errOut)
			}
		}
	}
}

func TestCosts_R4_AC7_MachineZoneAndTZIndependence(t *testing.T) {
	home := costsIsolateEnv(t)
	root := t.TempDir()
	factory := filepath.Join(root, "factory")
	piBase := filepath.Join(root, "pi")
	claudeBase := filepath.Join(root, "claude")
	if err := os.MkdirAll(factory, 0o755); err != nil {
		t.Fatal(err)
	}

	// Winter date 2026-11-20 (standard CET UTC+1 in Europe/Rome).
	t1 := time.Date(2026, 11, 20, 10, 5, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(factory), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"tz-pi"}`,
		`{"type":"message","timestamp":"2026-11-20T10:05:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":100000,"cost":{"total":1.0}},"content":[]}}`,
		`{"type":"message","timestamp":"2026-11-20T12:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":200000,"cost":{"total":2.0}},"content":[]}}`,
	}, "\n")+"\n")

	// Part 1: compiled binary subprocess test under TZ=UTC and TZ=Asia/Tokyo, checked against view.MachineZone().
	binPath := filepath.Join(t.TempDir(), "factory")
	build := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if buildOut, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build cmd/factory failed: %v\n%s", err, buildOut)
	}

	machine := view.MachineZone()
	wantAllMachine := strings.Join([]string{
		"| Agent | CLI | Models | Sessions | From | To | Responses | Tool calls | Output | Cache written | Cache read | Input | Compactions | Cost (est.) |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		fmt.Sprintf("| tz-pi | pi | big | 1 | %s | %s | 2 | 0 | 300.0K | 0.0K | 0.0K | 0.0K | 0 | 3.00 |",
			t1.In(machine).Format("2006-01-02 15:04"), t2.In(machine).Format("2006-01-02 15:04")),
		fmt.Sprintf("| Total | | | 1 | %s | %s | 2 | 0 | 300.0K | 0.0K | 0.0K | 0.0K | 0 | 3.00 |",
			t1.In(machine).Format("2006-01-02 15:04"), t2.In(machine).Format("2006-01-02 15:04")),
		"",
		"Tokens in thousands. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.",
	}, "\n") + "\n"

	sinceMachine := t2.In(machine).Format("2006-01-02 15:04")
	wantSinceMachine := strings.Join([]string{
		"| Agent | CLI | Models | Sessions | From | To | Responses | Tool calls | Output | Cache written | Cache read | Input | Compactions | Cost (est.) |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		fmt.Sprintf("| tz-pi | pi | big | 1 | %s | %s | 1 | 0 | 200.0K | 0.0K | 0.0K | 0.0K | 0 | 2.00 |",
			t2.In(machine).Format("2006-01-02 15:04"), t2.In(machine).Format("2006-01-02 15:04")),
		fmt.Sprintf("| Total | | | 1 | %s | %s | 1 | 0 | 200.0K | 0.0K | 0.0K | 0.0K | 0 | 2.00 |",
			t2.In(machine).Format("2006-01-02 15:04"), t2.In(machine).Format("2006-01-02 15:04")),
		"",
		"Tokens in thousands. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.",
	}, "\n") + "\n"

	runBinary := func(tz string, extra ...string) string {
		t.Helper()
		argv := append([]string{"costs", "--factory", factory, "--pi-sessions", piBase, "--claude-projects", claudeBase}, extra...)
		cmd := exec.Command(binPath, argv...)
		env := make([]string, 0, len(os.Environ())+2)
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(kv, "TZ=") && !strings.HasPrefix(kv, "HOME=") {
				env = append(env, kv)
			}
		}
		cmd.Env = append(env, "HOME="+home, "TZ="+tz)
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
		if err := cmd.Run(); err != nil {
			t.Fatalf("binary TZ=%s %v failed: %v\nstderr=%q", tz, extra, err, errBuf.String())
		}
		if errBuf.Len() != 0 {
			t.Fatalf("binary TZ=%s %v wrote stderr: %q", tz, extra, errBuf.String())
		}
		return outBuf.String()
	}

	outUTC := runBinary("UTC")
	outTokyo := runBinary("Asia/Tokyo")
	if outUTC != outTokyo {
		t.Fatalf("TZ=UTC and TZ=Asia/Tokyo differ:\n--- UTC ---\n%s--- Asia/Tokyo ---\n%s", outUTC, outTokyo)
	}
	if outUTC != wantAllMachine {
		t.Fatalf("binary output did not match view.MachineZone():\n--- got ---\n%s--- want ---\n%s", outUTC, wantAllMachine)
	}

	outSinceUTC := runBinary("UTC", "--since", sinceMachine)
	outSinceTokyo := runBinary("Asia/Tokyo", "--since", sinceMachine)
	if outSinceUTC != outSinceTokyo {
		t.Fatalf("--since outputs under TZ=UTC and TZ=Asia/Tokyo differ:\n--- UTC ---\n%s--- Asia/Tokyo ---\n%s", outSinceUTC, outSinceTokyo)
	}
	if outSinceUTC != wantSinceMachine {
		t.Fatalf("--since output did not match view.MachineZone():\n--- got ---\n%s--- want ---\n%s", outSinceUTC, wantSinceMachine)
	}

	// Part 2: in-process Env.Zone shift (Europe/Rome winter UTC+1 vs UTC) shifts From/To/--since by +1h
	// without changing token or cost sums.
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		rome = time.FixedZone("CET", 3600)
	}
	exe := filepath.Join(factory, "bin", "factory")
	code, outInUTC, errOut := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"costs", "--pi-sessions", piBase, "--claude-projects", claudeBase)
	if code != 0 || errOut != "" {
		t.Fatalf("in-process UTC: code=%d stderr=%q", code, errOut)
	}
	code, outInRome, errOut := runCostsCLI(exe, rome, herdrtest.NewCore("one"),
		"costs", "--pi-sessions", piBase, "--claude-projects", claudeBase)
	if code != 0 || errOut != "" {
		t.Fatalf("in-process Rome: code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(outInUTC, "| tz-pi | pi | big | 1 | 2026-11-20 10:05 | 2026-11-20 12:00 | 2 | 0 | 300.0K | 0.0K | 0.0K | 0.0K | 0 | 3.00 |") {
		t.Fatalf("UTC row mismatch:\n%s", outInUTC)
	}
	if !strings.Contains(outInRome, "| tz-pi | pi | big | 1 | 2026-11-20 11:05 | 2026-11-20 13:00 | 2 | 0 | 300.0K | 0.0K | 0.0K | 0.0K | 0 | 3.00 |") {
		t.Fatalf("Rome +1h row mismatch:\n%s", outInRome)
	}

	// --since "2026-11-20 13:00" in Rome matches 12:00Z (same as "2026-11-20 12:00" in UTC).
	code, outSinceRome, errOut := runCostsCLI(exe, rome, herdrtest.NewCore("one"),
		"costs", "--pi-sessions", piBase, "--claude-projects", claudeBase, "--since", "2026-11-20 13:00")
	if code != 0 || errOut != "" {
		t.Fatalf("in-process Rome --since: code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(outSinceRome, "| tz-pi | pi | big | 1 | 2026-11-20 13:00 | 2026-11-20 13:00 | 1 | 0 | 200.0K | 0.0K | 0.0K | 0.0K | 0 | 2.00 |") {
		t.Fatalf("Rome --since row mismatch:\n%s", outSinceRome)
	}

	// Part 3: row with no valid response timestamp leaves From and To empty.
	noTSFactory := filepath.Join(root, "no-ts-factory")
	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(noTSFactory), "nots.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"no-ts"}`,
		`{"type":"message","message":{"role":"assistant","model":"big","usage":{"output":50000,"cost":{"total":0.1}},"content":[]}}`,
	}, "\n")+"\n")
	code, outNoTS, errOut := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"costs", "--cwd", noTSFactory, "--pi-sessions", piBase, "--claude-projects", claudeBase)
	if code != 0 || errOut != "" {
		t.Fatalf("no-ts run: code=%d stderr=%q", code, errOut)
	}
	wantNoTS := "| no-ts | pi | big | 1 | | | 1 | 0 | 50.0K | 0.0K | 0.0K | 0.0K | 0 | 0.10 |"
	if !strings.Contains(outNoTS, wantNoTS) {
		t.Fatalf("no-ts row mismatch:\nwant: %s\ngot:\n%s", wantNoTS, outNoTS)
	}
}

func TestCosts_R5_AC1_FactoryFlagOverridesBinaryParent(t *testing.T) {
	home := costsIsolateEnv(t)
	root := t.TempDir()
	exeFactory := filepath.Join(root, "exe-factory")
	otherFactory := filepath.Join(root, "other-factory")
	for _, d := range []string{exeFactory, otherFactory} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	costsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", costsEncodePi(exeFactory), "p1.jsonl"),
		`{"type":"session_info","name":"from-exe"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":0.5}},"content":[]}}`+"\n")
	costsWriteFile(t, filepath.Join(home, ".pi", "agent", "sessions", costsEncodePi(otherFactory), "p2.jsonl"),
		`{"type":"session_info","name":"from-factory-flag"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":2000,"cost":{"total":1.0}},"content":[]}}`+"\n")

	code, out, errOut := runCostsCLI(filepath.Join(exeFactory, "bin", "factory"), time.UTC, herdrtest.NewCore("one"),
		"costs", "--factory", otherFactory)
	if code != 0 || errOut != "" {
		t.Fatalf("code=%d stderr=%q stdout=%q", code, errOut, out)
	}
	if !strings.Contains(out, "| from-factory-flag |") || strings.Contains(out, "from-exe") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestCosts_R5_AC2_HelpFlags(t *testing.T) {
	costsIsolateEnv(t)
	exe := filepath.Join(t.TempDir(), "nonexistent", "bin", "factory")

	for _, flagArg := range []string{"--help", "-h"} {
		code, out, errOut := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"), "costs", flagArg)
		if code != 0 || errOut != "" {
			t.Fatalf("costs %s: code=%d stderr=%q stdout=%q", flagArg, code, errOut, out)
		}
		usageLine := strings.SplitN(out, "\n", 2)[0]
		if !strings.HasPrefix(usageLine, "usage: factory costs") || !strings.Contains(usageLine, "[--by <dimensions>]") {
			t.Fatalf("costs %s: usage line %q must start with 'usage: factory costs' and include '[--by <dimensions>]'", flagArg, usageLine)
		}
		for _, opt := range []string{"--by", "--since", "--cwd", "--pi-sessions", "--claude-projects", "--factory"} {
			if !strings.Contains(out, opt) {
				t.Fatalf("costs %s: help missing option %q:\n%s", flagArg, opt, out)
			}
		}
	}
}

func TestCosts_R5_AC3_WrongCallsExit2(t *testing.T) {
	costsIsolateEnv(t)
	exe := filepath.Join(t.TempDir(), "bin", "factory")

	cases := []struct {
		name    string
		argv    []string
		wantErr string
	}{
		{name: "unknown_option", argv: []string{"costs", "--json"}, wantErr: "-json"},
		{name: "missing_option_value", argv: []string{"costs", "--since"}, wantErr: "-since"},
		{name: "missing_by_value", argv: []string{"costs", "--by"}, wantErr: "-by"},
		{name: "positional_arg", argv: []string{"costs", "extra"}, wantErr: "extra"},
		{name: "empty_cwd", argv: []string{"costs", "--cwd", ""}, wantErr: "--cwd"},
		{name: "empty_pi_sessions", argv: []string{"costs", "--pi-sessions", ""}, wantErr: "--pi-sessions"},
		{name: "empty_claude_projects", argv: []string{"costs", "--claude-projects", ""}, wantErr: "--claude-projects"},
	}
	for _, tc := range cases {
		code, out, errOut := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"), tc.argv...)
		if code != 2 || out != "" {
			t.Errorf("%s: code=%d stdout=%q stderr=%q, want exit 2 and empty stdout", tc.name, code, out, errOut)
			continue
		}
		if !strings.Contains(errOut, "usage: factory costs") {
			t.Errorf("%s: stderr missing usage: %q", tc.name, errOut)
		}
		firstLine, _, _ := strings.Cut(errOut, "\n")
		if !strings.Contains(firstLine, tc.wantErr) {
			t.Errorf("%s: error line %q missing %q (full stderr: %q)", tc.name, firstLine, tc.wantErr, errOut)
		}
	}
}

func TestCosts_R5_AC4_RegistrationAndRoleHelp(t *testing.T) {
	top := runHelpArgs(t, "--help")
	if !strings.Contains(top, "  costs ") {
		t.Fatalf("factory --help missing costs:\n%s", top)
	}

	f := newFixture(t)
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester", "assistant"} {
		names, _, example := listed(t, f, role)
		if !contains(names, "costs") {
			t.Fatalf("factory help %s missing costs: %v", role, names)
		}
		ex := example["costs"]
		if !strings.HasPrefix(ex, "factory costs") {
			t.Fatalf("factory help %s has bad costs example %q", role, ex)
		}
		toks := append(words(ex)[1:], "--help")
		_ = runHelpArgs(t, toks...)
	}

	check060Contract(t)
}

func TestCosts_R5_AC5_AnyCallerZeroHerdrCalls(t *testing.T) {
	costsIsolateEnv(t)

	f := newFixture(t)
	piBase := filepath.Join(t.TempDir(), "pi")
	claudeBase := filepath.Join(t.TempDir(), "claude")
	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(f.dir), "p1.jsonl"),
		`{"type":"session_info","name":"any-caller-agent"}`+"\n"+
			`{"type":"message","timestamp":"2026-11-20T10:00:00.000Z","message":{"role":"assistant","model":"big","usage":{"output":1000,"cost":{"total":0.5}},"content":[]}}`+"\n")

	panes := []string{pImpl, "w9:p9", ""}
	var firstOut string
	for i, pane := range panes {
		f.callerAt(pane)
		fakeHerdr := herdrtest.NewCore("one")
		code, out, errOut := runCostsCLI(filepath.Join(f.dir, "bin", "factory"), time.UTC, fakeHerdr,
			"costs", "--factory", f.dir, "--pi-sessions", piBase, "--claude-projects", claudeBase)
		if code != 0 || errOut != "" {
			t.Fatalf("pane %q: code=%d stderr=%q stdout=%q", pane, code, errOut, out)
		}
		if len(fakeHerdr.Calls()) != 0 {
			t.Fatalf("pane %q: expected 0 Herdr calls, got %+v", pane, fakeHerdr.Calls())
		}
		if i == 0 {
			firstOut = out
		} else if out != firstOut {
			t.Fatalf("pane %q output differed from %q:\ngot:\n%s\nwant:\n%s", pane, panes[0], out, firstOut)
		}
	}
}

func TestCosts_R5_AC2_HelpIncludesBy(t *testing.T) {
	costsIsolateEnv(t)
	exe := filepath.Join(t.TempDir(), "nonexistent", "bin", "factory")

	for _, flagArg := range []string{"--help", "-h"} {
		code, out, errOut := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"), "costs", flagArg)
		if code != 0 || errOut != "" {
			t.Fatalf("costs %s: code=%d stderr=%q stdout=%q", flagArg, code, errOut, out)
		}
		usageLine := strings.SplitN(out, "\n", 2)[0]
		if !strings.HasPrefix(usageLine, "usage: factory costs") || !strings.Contains(usageLine, "[--by <dimensions>]") {
			t.Fatalf("costs %s: usage line %q must start with 'usage: factory costs' and include '[--by <dimensions>]'", flagArg, usageLine)
		}
		for _, opt := range []string{"--by", "--since", "--cwd", "--pi-sessions", "--claude-projects", "--factory"} {
			if !strings.Contains(out, opt) {
				t.Fatalf("costs %s: help missing option %q:\n%s", flagArg, opt, out)
			}
		}
	}

	// Missing --by value exits 2 with empty stdout and usage on stderr (R5.AC3).
	code, out, errOut := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"), "costs", "--by")
	if code != 2 || out != "" {
		t.Fatalf("costs --by: code=%d stdout=%q stderr=%q, want exit 2 and empty stdout", code, out, errOut)
	}
	if !strings.Contains(errOut, "usage: factory costs") {
		t.Fatalf("costs --by: stderr missing usage: %q", errOut)
	}
}

func TestCosts_R6_AC1_CLIByFlagOfflineAndCursorImmutable(t *testing.T) {
	costsIsolateEnv(t)

	eventsJSONL := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"cli-by","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"t-orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"feat-x","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"t-orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"feat-y","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/y","branch":"y","base":"main"}]},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:01:00.000Z","actor":"t-orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"t-impl","step":"implementation"},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:05:00.000Z","actor":"t-orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"t-impl","step":"implementation"},"text":""}`,
	}, "\n") + "\n"
	teamTSV := strings.Join([]string{
		"# name\trole\tcli\tmodel",
		"t-impl\timplementer\tpi\tpi-m1",
		"t-rev\treviewer\tclaude\tclaude-opus",
	}, "\n") + "\n"

	seedRound := func(t *testing.T, root, name string, withCursors bool) (factory, piBase, claudeBase string) {
		t.Helper()
		factory = filepath.Join(root, name)
		piBase = filepath.Join(root, name+"-pi")
		claudeBase = filepath.Join(root, name+"-claude")
		costsWriteFile(t, filepath.Join(factory, "board", "events.jsonl"), eventsJSONL)
		costsWriteFile(t, filepath.Join(factory, "team.tsv"), teamTSV)
		if withCursors {
			costsWriteFile(t, filepath.Join(factory, "state", "telemetry", "cursors.json"), `{"v":1,"files":{"sentinel":"keep"}}`+"\n")
		}
		costsWriteFile(t, filepath.Join(piBase, costsEncodePi(factory), "p1.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl"}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: impl"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":10000,"cost":{"total":0.30}},"content":[]}}`,
			`{"type":"message","timestamp":"2026-12-13T10:05:10.000Z","message":{"role":"user","content":"Item Y: impl"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:05:20.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156320000,"usage":{"output":10000,"cost":{"total":0.20}},"content":[]}}`,
		}, "\n")+"\n")
		costsWriteFile(t, filepath.Join(claudeBase, costsEncodeClaude(factory), "c1.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"s1","agentName":"t-rev","timestamp":"2026-12-13T10:03:00Z","message":{"role":"user","content":"Item X: rev"}}`,
			`{"type":"assistant","sessionId":"s1","agentName":"t-rev","timestamp":"2026-12-13T10:03:10Z","message":{"id":"m1","model":"claude-opus","usage":{"output_tokens":20000},"content":[{"type":"text","text":"ok X"}]}}`,
			`{"type":"user","sessionId":"s1","agentName":"t-rev","timestamp":"2026-12-13T10:05:30Z","message":{"role":"user","content":"Item Y: rev"}}`,
			`{"type":"assistant","sessionId":"s1","agentName":"t-rev","timestamp":"2026-12-13T10:05:40Z","message":{"id":"m2","model":"claude-opus","usage":{"output_tokens":20000},"content":[{"type":"text","text":"ok Y"}]}}`,
			`{"type":"cost-state","totalCostUSD":1.25}`,
		}, "\n")+"\n")
		return factory, piBase, claudeBase
	}

	collector := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	fakeHerdr := herdrtest.NewCore("one")

	// 1. Pre-existing state/telemetry/cursors.json stays byte- and mtime-identical.
	root := t.TempDir()
	factory, piBase, claudeBase := seedRound(t, root, "with-cursors", true)
	beforeFactory := costsSnapshot(t, factory)
	beforePi := costsSnapshot(t, piBase)
	beforeClaude := costsSnapshot(t, claudeBase)

	exe := filepath.Join(factory, "bin", "factory")
	common := []string{"costs", "--factory", factory, "--pi-sessions", piBase, "--claude-projects", claudeBase}

	cases := []struct {
		name     string
		by       string
		headings []string
	}{
		{"item", "item", []string{"## By item"}},
		{"item_phase", "item,phase", []string{"## By item", "## By phase"}},
		{"dedup_item_item", "item,item", []string{"## By item"}},
		{"all", "all", []string{"## By item", "## By phase", "## By role", "## By model"}},
	}
	for _, tc := range cases {
		argv := append(append([]string(nil), common...), "--by", tc.by)
		code, out, errOut := runCostsCLI(exe, time.UTC, fakeHerdr, argv...)
		if code != 0 || errOut != "" {
			t.Fatalf("--by %s: code=%d stderr=%q stdout=%q", tc.by, code, errOut, out)
		}
		if strings.Contains(out, "| Agent | CLI |") {
			t.Fatalf("--by %s must not repeat default 14-col agent table:\n%s", tc.by, out)
		}
		if !strings.Contains(out, "Coverage: 2/2 included sessions costed (0 unknown: 0 open without cost-state, 0 started before --since).") {
			t.Fatalf("--by %s missing Coverage line:\n%s", tc.by, out)
		}
		if !strings.Contains(out, "Tokens in thousands.") {
			t.Fatalf("--by %s missing token footer:\n%s", tc.by, out)
		}
		// Check exact heading list in order.
		var gotHeadings []string
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, "## By ") {
				gotHeadings = append(gotHeadings, line)
			}
		}
		if !reflect.DeepEqual(gotHeadings, tc.headings) {
			t.Fatalf("--by %s headings = %v, want %v\n%s", tc.by, gotHeadings, tc.headings, out)
		}
	}

	// Default (omitting --by) still prints the exact 14-column agent table (R4.AC1).
	code, defOut, defErr := runCostsCLI(exe, time.UTC, fakeHerdr, common...)
	if code != 0 || defErr != "" {
		t.Fatalf("default costs: code=%d stderr=%q stdout=%q", code, defErr, defOut)
	}
	wantDefHeader := "| Agent | CLI | Models | Sessions | From | To | Responses | Tool calls | Output | Cache written | Cache read | Input | Compactions | Cost (est.) |"
	if !strings.HasPrefix(defOut, wantDefHeader+"\n") || strings.Contains(defOut, "## By ") {
		t.Fatalf("default costs did not preserve 14-column agent table:\n%s", defOut)
	}

	if !reflect.DeepEqual(beforeFactory, costsSnapshot(t, factory)) {
		t.Fatalf("factory folder (including cursors.json) mutated during costs --by")
	}
	if !reflect.DeepEqual(beforePi, costsSnapshot(t, piBase)) {
		t.Fatalf("pi folder mutated during costs --by")
	}
	if !reflect.DeepEqual(beforeClaude, costsSnapshot(t, claudeBase)) {
		t.Fatalf("claude folder mutated during costs --by")
	}

	// 2. Absent state/telemetry/ stays absent.
	factoryNoTel, piNoTel, claudeNoTel := seedRound(t, root, "no-telemetry", false)
	code, outNoTel, errNoTel := runCostsCLI(filepath.Join(factoryNoTel, "bin", "factory"), time.UTC, fakeHerdr,
		"costs", "--factory", factoryNoTel, "--pi-sessions", piNoTel, "--claude-projects", claudeNoTel, "--by", "all")
	if code != 0 || errNoTel != "" || !strings.Contains(outNoTel, "## By item") {
		t.Fatalf("no-telemetry --by all: code=%d stderr=%q stdout=%q", code, errNoTel, outNoTel)
	}
	if _, err := os.Stat(filepath.Join(factoryNoTel, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry must remain absent, stat err=%v", err)
	}

	// 3. --by item with zero included sessions exits 1 with empty stdout and searched folders on stderr (R1.AC5).
	emptyFactory := filepath.Join(root, "empty-factory")
	emptyPi := filepath.Join(root, "empty-pi")
	emptyClaude := filepath.Join(root, "empty-claude")
	if err := os.MkdirAll(emptyFactory, 0o755); err != nil {
		t.Fatal(err)
	}
	code, outEmpty, errEmpty := runCostsCLI(filepath.Join(emptyFactory, "bin", "factory"), time.UTC, fakeHerdr,
		"costs", "--factory", emptyFactory, "--pi-sessions", emptyPi, "--claude-projects", emptyClaude, "--by", "item")
	if code != 1 || outEmpty != "" {
		t.Fatalf("empty --by item: code=%d stdout=%q stderr=%q, want exit 1 empty stdout", code, outEmpty, errEmpty)
	}
	if !strings.Contains(errEmpty, "factory costs: no session with a response in:") ||
		!strings.Contains(errEmpty, filepath.Join(emptyPi, costsEncodePi(emptyFactory))) ||
		!strings.Contains(errEmpty, filepath.Join(emptyClaude, costsEncodeClaude(emptyFactory))) {
		t.Fatalf("empty --by item stderr missing expected searched folders: %q", errEmpty)
	}

	// 4. --by forwards both --cwd (overriding --factory) and --since (filtering responses and
	// reporting "since then" when --since excludes every response).
	otherCwd := filepath.Join(root, "other-cwd")
	otherPi := filepath.Join(root, "other-pi")
	otherClaude := filepath.Join(root, "other-claude")
	costsWriteFile(t, filepath.Join(otherCwd, "board", "events.jsonl"), eventsJSONL)
	costsWriteFile(t, filepath.Join(otherCwd, "team.tsv"), teamTSV)
	costsWriteFile(t, filepath.Join(otherPi, costsEncodePi(otherCwd), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"t-impl"}`,
		`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":10000,"cost":{"total":0.30}},"content":[]}}`,
		`{"type":"message","timestamp":"2026-12-13T10:05:10.000Z","message":{"role":"user","content":"Item Y: impl"}}`,
		`{"type":"message","timestamp":"2026-12-13T10:05:20.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156320000,"usage":{"output":10000,"cost":{"total":0.20}},"content":[]}}`,
	}, "\n")+"\n")

	code, outCwdSince, errCwdSince := runCostsCLI(filepath.Join(emptyFactory, "bin", "factory"), time.UTC, fakeHerdr,
		"costs", "--factory", emptyFactory, "--cwd", otherCwd, "--pi-sessions", otherPi, "--claude-projects", otherClaude,
		"--by", "item", "--since", "2026-12-13 10:04")
	if code != 0 || errCwdSince != "" {
		t.Fatalf("--by item --cwd --since (matching): code=%d stderr=%q stdout=%q", code, errCwdSince, outCwdSince)
	}
	wantCwdSince := map[string]string{"Y": "0.20", "Total": "0.20"}
	if got := parseBreakdownSectionCosts(t, outCwdSince, "## By item"); !reflect.DeepEqual(got, wantCwdSince) {
		t.Fatalf("--by item --cwd --since By item = %v, want %v\n%s", got, wantCwdSince, outCwdSince)
	}

	code, outAfterSince, errAfterSince := runCostsCLI(filepath.Join(emptyFactory, "bin", "factory"), time.UTC, fakeHerdr,
		"costs", "--factory", emptyFactory, "--cwd", otherCwd, "--pi-sessions", otherPi, "--claude-projects", otherClaude,
		"--by", "item", "--since", "2026-12-13 10:09")
	if code != 1 || outAfterSince != "" {
		t.Fatalf("--by item --cwd --since (post-all): code=%d stdout=%q stderr=%q, want exit 1 empty stdout", code, outAfterSince, errAfterSince)
	}
	if !strings.Contains(errAfterSince, "factory costs: no session with a response since then in:") ||
		!strings.Contains(errAfterSince, filepath.Join(otherPi, costsEncodePi(otherCwd))) ||
		!strings.Contains(errAfterSince, filepath.Join(otherClaude, costsEncodeClaude(otherCwd))) {
		t.Fatalf("--by item --cwd --since (post-all) stderr missing 'since then' or searched folders: %q", errAfterSince)
	}

	if reqs := collector.Requests(); len(reqs) != 0 {
		t.Fatalf("expected 0 HTTP requests to OTLP collector, got %d", len(reqs))
	}
	if calls := fakeHerdr.Calls(); len(calls) != 0 {
		t.Fatalf("expected 0 Herdr calls, got %+v", calls)
	}
}

func TestCosts_R6_AC2_CLIByInvalidExits2(t *testing.T) {
	costsIsolateEnv(t)
	exe := filepath.Join(t.TempDir(), "bin", "factory")

	for _, bad := range []string{"", "agent", "item,unknown", ",", "item,"} {
		code, out, errOut := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"), "costs", "--by", bad)
		if code != 2 || out != "" {
			t.Errorf("--by %q: code=%d stdout=%q stderr=%q, want exit 2 and empty stdout", bad, code, out, errOut)
			continue
		}
		for _, want := range []string{"--by", "item", "phase", "role", "model", "all", "usage: factory costs"} {
			if !strings.Contains(errOut, want) {
				t.Errorf("--by %q: stderr missing %q: %q", bad, want, errOut)
			}
		}
	}
}

func TestCosts_R6_AC6_CLIAbsentAndUnreadableContext(t *testing.T) {
	costsIsolateEnv(t)

	writeSessions := func(t *testing.T, piBase, claudeBase, factory string) {
		t.Helper()
		costsWriteFile(t, filepath.Join(piBase, costsEncodePi(factory), "p1.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl"}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: edit wt/repo/core/a.go"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":10000,"cost":{"total":0.40}},"content":[{"type":"toolCall","id":"c1","name":"read","arguments":{"path":"wt/repo/core/a.go"}}]}}`,
		}, "\n")+"\n")
		costsWriteFile(t, filepath.Join(claudeBase, costsEncodeClaude(factory), "c1.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"s1","agentName":"t-rev","timestamp":"2026-12-13T10:03:00Z","message":{"role":"user","content":"Item X: review wt/repo/core/a.go"}}`,
			`{"type":"assistant","sessionId":"s1","agentName":"t-rev","timestamp":"2026-12-13T10:03:10Z","message":{"id":"m1","model":"claude-opus","usage":{"output_tokens":20000},"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{"file_path":"wt/repo/core/a.go"}}]}}`,
			`{"type":"cost-state","totalCostUSD":0.60}`,
		}, "\n")+"\n")
	}

	verifyRun := func(t *testing.T, factory, piBase, claudeBase, wantStatus string) {
		t.Helper()
		exe := filepath.Join(factory, "bin", "factory")
		code, outAll, errAll := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"),
			"costs", "--factory", factory, "--pi-sessions", piBase, "--claude-projects", claudeBase, "--by", "all")
		if code != 0 || errAll != "" {
			t.Fatalf("status=%s --by all: code=%d stderr=%q stdout=%q", wantStatus, code, errAll, outAll)
		}
		for _, want := range []string{
			"| (round) | 2 | 2 | 30.0K | 0.0K | 0.0K | 0.0K | 0 | 1.00 |",
			"| (none) | 2 | 2 | 30.0K | 0.0K | 0.0K | 0.0K | 0 | 1.00 |",
			"| (unassigned) | 2 | 2 | 30.0K | 0.0K | 0.0K | 0.0K | 0 | 1.00 |",
			"Note: board/events.jsonl is " + wantStatus + "; item and phase attribution are unavailable (shown under (round) and (none)).",
			"Note: team.tsv is " + wantStatus + "; role attribution is unavailable (shown under (unassigned)).",
		} {
			if !strings.Contains(outAll, want) {
				t.Fatalf("status=%s --by all missing %q:\n%s", wantStatus, want, outAll)
			}
		}
		if strings.Contains(outAll, "| X |") {
			t.Fatalf("status=%s --by all must not guess item X:\n%s", wantStatus, outAll)
		}

		// --by model must not print spurious context notes.
		code, outModel, errModel := runCostsCLI(exe, time.UTC, herdrtest.NewCore("one"),
			"costs", "--factory", factory, "--pi-sessions", piBase, "--claude-projects", claudeBase, "--by", "model")
		if code != 0 || errModel != "" {
			t.Fatalf("status=%s --by model: code=%d stderr=%q", wantStatus, code, errModel)
		}
		if strings.Contains(outModel, "Note:") {
			t.Fatalf("status=%s --by model must not print Note lines:\n%s", wantStatus, outModel)
		}
	}

	// 1. Absent board/events.jsonl and team.tsv.
	root := t.TempDir()
	absFactory := filepath.Join(root, "absent-factory")
	absPi := filepath.Join(root, "absent-pi")
	absClaude := filepath.Join(root, "absent-claude")
	if err := os.MkdirAll(absFactory, 0o755); err != nil {
		t.Fatal(err)
	}
	writeSessions(t, absPi, absClaude, absFactory)
	verifyRun(t, absFactory, absPi, absClaude, "absent")

	// 2. Unreadable directories in place of board/events.jsonl and team.tsv (works for every UID).
	dirFactory := filepath.Join(root, "dir-factory")
	dirPi := filepath.Join(root, "dir-pi")
	dirClaude := filepath.Join(root, "dir-claude")
	if err := os.MkdirAll(filepath.Join(dirFactory, "board", "events.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dirFactory, "team.tsv"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSessions(t, dirPi, dirClaude, dirFactory)
	verifyRun(t, dirFactory, dirPi, dirClaude, "unreadable")

	// 3. Unreadable 0o000 files when non-root.
	if os.Geteuid() != 0 {
		permFactory := filepath.Join(root, "perm-factory")
		permPi := filepath.Join(root, "perm-pi")
		permClaude := filepath.Join(root, "perm-claude")
		evPath := filepath.Join(permFactory, "board", "events.jsonl")
		tmPath := filepath.Join(permFactory, "team.tsv")
		costsWriteFile(t, evPath, `{"seq":1,"type":"log.opened"}`+"\n")
		costsWriteFile(t, tmPath, "t-impl\timplementer\tpi\tpi-m1\n")
		if err := os.Chmod(evPath, 0o000); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(tmPath, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = os.Chmod(evPath, 0o644)
			_ = os.Chmod(tmPath, 0o644)
		})
		writeSessions(t, permPi, permClaude, permFactory)
		verifyRun(t, permFactory, permPi, permClaude, "unreadable")
	}
}

func parseBreakdownSectionCosts(t *testing.T, md, heading string) map[string]string {
	t.Helper()
	lines := strings.Split(md, "\n")
	inSection := false
	rows := map[string]string{}
	for _, line := range lines {
		if strings.HasPrefix(line, "## By ") {
			if inSection {
				break
			}
			if line == heading {
				inSection = true
			}
			continue
		}
		if !inSection {
			continue
		}
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		parts := strings.Split(strings.Trim(line, "| "), "|")
		if len(parts) < 9 {
			continue
		}
		label := strings.TrimSpace(parts[0])
		if label == "---" || label == "Item" || label == "Phase" || label == "Role" || label == "Model" {
			continue
		}
		rows[label] = strings.TrimSpace(parts[len(parts)-1])
	}
	if len(rows) == 0 {
		t.Fatalf("section %q not found or empty in output:\n%s", heading, md)
	}
	return rows
}

func TestCosts_E2E_VerifyFactory(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Clean(filepath.Join(wd, "..", ".."))
	verifyScript := filepath.Join(repoRoot, ".agents", "skills", "verify-factory", "scripts", "verify-factory.sh")
	if _, err := os.Stat(verifyScript); err != nil {
		t.Fatalf("verify-factory.sh not found at %s: %v", verifyScript, err)
	}

	tmp := t.TempDir()
	scratch := filepath.Join(tmp, "scratch")
	evidence := filepath.Join(tmp, "evidence")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(evidence, 0o755); err != nil {
		t.Fatal(err)
	}

	cleaned := false
	runVerify := func(env []string, args ...string) (string, error) {
		cmd := exec.Command("bash", append([]string{verifyScript}, args...)...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	baseEnv := filterEnv(os.Environ(), nil, []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_EXPORTER_OTLP_TIMEOUT",
		"OTEL_EXPORTER_OTLP_COMPRESSION",
		"OTEL_SDK_DISABLED",
		"FACTORY_OTEL_CAPTURE",
		"CLAUDE_CONFIG_DIR",
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY",
		"http_proxy", "https_proxy", "all_proxy",
	})
	t.Cleanup(func() {
		if !cleaned {
			_, _ = runVerify(baseEnv, "cleanup", "--scratch", scratch, "--evidence", evidence)
		}
	})

	// Step 1: Launch & doctor via verify-factory.sh preserving host GOCACHE/GOPATH.
	if out, err := runVerify(baseEnv, "launch", "--worktree", repoRoot, "--scratch", scratch, "--prefix", "vfcb"); err != nil {
		t.Fatalf("verify-factory launch failed: %v\n%s", err, out)
	}
	docOut, err := runVerify(baseEnv, "doctor", "--scratch", scratch)
	if err != nil || !strings.Contains(docOut, "doctor=OK") {
		t.Fatalf("verify-factory doctor failed: err=%v\n%s", err, docOut)
	}

	roundDir := filepath.Join(scratch, "round")
	realRound, err := filepath.EvalSymlinks(roundDir)
	if err != nil {
		realRound = roundDir
	}

	// Seed valid synthetic board/events.jsonl directly without agents up:
	// X: spec -> implementation -> review round 1 -> fixes (phase stays "implementation" per internal/board/apply.go);
	// Y: implementation.
	eventsJSONL := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"vf-cb","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"vfcb-orchestrator","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"feat-x","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"vfcb-orchestrator","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"feat-y","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/y","branch":"y","base":"main"}]},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:00:10.000Z","actor":"vfcb-orchestrator","type":"item.assigned","item":"X","ref":null,"data":{"to":"vfcb-spec","step":"design"},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:01:00.000Z","actor":"vfcb-orchestrator","type":"item.assigned","item":"X","ref":null,"data":{"to":"vfcb-implementer","step":"implementation"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:03:00.000Z","actor":"vfcb-implementer","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"repo":"0123abc"}},"text":"impl done"}`,
		`{"seq":7,"at":"2026-12-13T10:03:10.000Z","actor":"vfcb-orchestrator","type":"item.assigned","item":"X","ref":null,"data":{"to":"vfcb-reviewer","step":"review"},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:03:30.000Z","actor":"vfcb-reviewer","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"repo":"0123abc"},"findings":[{"id":"1.1","severity":"major","owner":"vfcb-implementer","place":"a.go:1","title":"fix bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":"round 1"}`,
		`{"seq":9,"at":"2026-12-13T10:04:00.000Z","actor":"vfcb-orchestrator","type":"item.assigned","item":"X","ref":null,"data":{"to":"vfcb-implementer","step":"fixes"},"text":""}`,
		`{"seq":10,"at":"2026-12-13T10:05:30.000Z","actor":"vfcb-orchestrator","type":"item.assigned","item":"Y","ref":null,"data":{"to":"vfcb-implementer","step":"implementation"},"text":""}`,
	}, "\n") + "\n"
	costsWriteFile(t, filepath.Join(roundDir, "board", "events.jsonl"), eventsJSONL)

	teamTSV := strings.Join([]string{
		"# name\trole\tcli\tmodel\teffort\tskills",
		"vfcb-orchestrator\torchestrator\tpi\tpi-m1\tmedium\tnone",
		"vfcb-spec\tspec\tpi\tpi-m1\tmedium\tnone",
		"vfcb-implementer\timplementer\tpi\tpi-m1\tmedium\tnone",
		"vfcb-reviewer\treviewer\tclaude\tclaude-opus\tmedium\tnone",
	}, "\n") + "\n"
	costsWriteFile(t, filepath.Join(roundDir, "team.tsv"), teamTSV)

	// Confirm seeded board/events.jsonl passes bin/factory log verify.
	if out, err := runVerify(baseEnv, "exec", "--scratch", scratch, "--", "bin/factory", "log", "verify"); err != nil {
		t.Fatalf("bin/factory log verify failed: %v\n%s", err, out)
	}

	// Place synthetic sessions under <scratch>/home and <scratch>/claude so both offline costs
	// and telemetry export discover identical files via HOME and CLAUDE_CONFIG_DIR.
	synthHome := filepath.Join(scratch, "home")
	synthClaude := filepath.Join(scratch, "claude")
	discOpts := sessions.DiscoverOptions{
		PiSessionsDir:     filepath.Join(synthHome, ".pi", "agent", "sessions"),
		ClaudeProjectsDir: filepath.Join(synthClaude, "projects"),
	}
	var piDir, claudeDir string
	for _, fref := range sessions.DiscoverFolders(realRound, realRound, discOpts) {
		if fref.Kind == "pi" && piDir == "" {
			piDir = fref.Path
		}
		if fref.Kind == "claude" && claudeDir == "" {
			claudeDir = fref.Path
		}
	}
	if piDir == "" || claudeDir == "" {
		t.Fatalf("failed to resolve session dirs: pi=%q claude=%q", piDir, claudeDir)
	}

	// pi: 0.25 X first implementation, 0.05 X post-review fixes (phase "implementation"), 0.20 Y implementation.
	piSession := strings.Join([]string{
		`{"type":"session","id":"pi-cb-e2e","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"session_info","name":"vfcb-implementer","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"model_change","provider":"pi","modelId":"pi-m1","timestamp":"2026-12-13T10:01:31Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:50Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"durationMs":200,"usage":{"input":100,"output":2000,"cost":{"total":0.25}}}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:04:50Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:05:00Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156300000,"durationMs":150,"usage":{"input":50,"output":1000,"cost":{"total":0.05}}}}`,
		`{"type":"message","id":"u3","timestamp":"2026-12-13T10:05:50Z","message":{"role":"user","content":"Item Y: implement"}}`,
		`{"type":"message","id":"a3","timestamp":"2026-12-13T10:06:00Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156360000,"durationMs":150,"usage":{"input":80,"output":1500,"cost":{"total":0.20}}}}`,
	}, "\n") + "\n"
	costsWriteFile(t, filepath.Join(piDir, "pi-cb-e2e.jsonl"), piSession)

	// Claude Code: 1.25 mixed across X (phase review) and Y (phase implementation).
	claudePath := filepath.Join(claudeDir, "claude-cb-e2e.jsonl")
	claudeSession := strings.Join([]string{
		`{"type":"user","sessionId":"cl-cb-e2e","agentName":"vfcb-reviewer","timestamp":"2026-12-13T10:03:15Z","message":{"role":"user","content":"Item X: review"}}`,
		`{"type":"assistant","sessionId":"cl-cb-e2e","agentName":"vfcb-reviewer","timestamp":"2026-12-13T10:03:20Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":3000},"content":[{"type":"text","text":"reviewed X"}]}}`,
		`{"type":"user","sessionId":"cl-cb-e2e","agentName":"vfcb-reviewer","timestamp":"2026-12-13T10:06:10Z","message":{"role":"user","content":"Item Y: review"}}`,
		`{"type":"assistant","sessionId":"cl-cb-e2e","agentName":"vfcb-reviewer","timestamp":"2026-12-13T10:06:15Z","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":120,"output_tokens":3000},"content":[{"type":"text","text":"reviewed Y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n") + "\n"
	costsWriteFile(t, claudePath, claudeSession)

	col := telemetrytest.NewCollector(t)

	offlineEnv := filterEnv(baseEnv, map[string]string{
		"HOME":              synthHome,
		"CLAUDE_CONFIG_DIR": synthClaude,
	}, nil)

	// Step 2: Offline bin/factory costs --by all and default bin/factory costs (telemetry disabled).
	offlineByAll1, err := runVerify(offlineEnv, "exec", "--scratch", scratch, "--", "bin/factory", "costs", "--by", "all")
	if err != nil {
		t.Fatalf("offline costs --by all (1.75) failed: %v\n%s", err, offlineByAll1)
	}
	offlineDefault1, err := runVerify(offlineEnv, "exec", "--scratch", scratch, "--", "bin/factory", "costs")
	if err != nil {
		t.Fatalf("offline default costs (1.75) failed: %v\n%s", err, offlineDefault1)
	}
	if _, err := os.Stat(filepath.Join(roundDir, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry must not exist after offline costs, stat err=%v", err)
	}
	if reqs := col.Requests(); len(reqs) != 0 {
		t.Fatalf("collector received %d requests during offline costs, want 0", len(reqs))
	}

	assertBreakdowns175 := func(label, out string) {
		t.Helper()
		wantItem := map[string]string{"X": "0.30", "Y": "0.20", "(mixed)": "1.25", "Total": "1.75"}
		wantPhase := map[string]string{"implementation": "0.50", "(mixed)": "1.25", "Total": "1.75"}
		wantRole := map[string]string{"reviewer": "1.25", "implementer": "0.50", "Total": "1.75"}
		wantModel := map[string]string{"claude-opus": "1.25", "pi-m1": "0.50", "Total": "1.75"}
		if got := parseBreakdownSectionCosts(t, out, "## By item"); !reflect.DeepEqual(got, wantItem) {
			t.Fatalf("%s By item = %v, want %v\n%s", label, got, wantItem, out)
		}
		if got := parseBreakdownSectionCosts(t, out, "## By phase"); !reflect.DeepEqual(got, wantPhase) {
			t.Fatalf("%s By phase = %v, want %v\n%s", label, got, wantPhase, out)
		}
		if got := parseBreakdownSectionCosts(t, out, "## By role"); !reflect.DeepEqual(got, wantRole) {
			t.Fatalf("%s By role = %v, want %v\n%s", label, got, wantRole, out)
		}
		if got := parseBreakdownSectionCosts(t, out, "## By model"); !reflect.DeepEqual(got, wantModel) {
			t.Fatalf("%s By model = %v, want %v\n%s", label, got, wantModel, out)
		}
		if !strings.Contains(out, "Coverage: 2/2 included sessions costed (0 unknown: 0 open without cost-state, 0 started before --since).") {
			t.Fatalf("%s missing exact Coverage line:\n%s", label, out)
		}
	}
	assertBreakdowns175("step2", offlineByAll1)
	assertCLIRoundingOracle(t, "e2e-step2-1.75", offlineByAll1)
	if got := parseCostsTotalCell(t, offlineDefault1); got != "1.75" {
		t.Fatalf("step2 default costs Total = %q, want \"1.75\"\n%s", got, offlineDefault1)
	}

	// Step 3: Telemetry export + --final against loopback mock OTLP collector.
	otelExecEnv := filterEnv(baseEnv, map[string]string{
		"HOME":                        synthHome,
		"CLAUDE_CONFIG_DIR":           synthClaude,
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		"FACTORY_OTEL_CAPTURE":        "metadata",
		"NO_PROXY":                    "127.0.0.1",
	}, nil)

	telemetrytest.Yes(t, roundDir, col.URL, "metadata")
	if out, err := runVerify(otelExecEnv, "exec", "--scratch", scratch, "--allow-loopback-otel", "--", "bin/factory", "telemetry", "export"); err != nil {
		t.Fatalf("telemetry export failed: %v\n%s", err, out)
	}
	if out, err := runVerify(otelExecEnv, "exec", "--scratch", scratch, "--allow-loopback-otel", "--", "bin/factory", "telemetry", "export", "--final"); err != nil {
		t.Fatalf("telemetry export --final failed: %v\n%s", err, out)
	}

	sumPoints := func(pts []e2eCostPoint) (x, y, mixed, total float64, lastMixed e2eCostPoint, mixedCount int) {
		for _, pt := range pts {
			total += pt.Value
			if item, ok := pt.Attrs["factory.item.id"]; ok {
				if _, has := pt.Attrs["factory.cost.attribution"]; has {
					t.Fatalf("item point must omit factory.cost.attribution: %+v", pt)
				}
				switch item {
				case "X":
					x += pt.Value
				case "Y":
					y += pt.Value
				default:
					t.Fatalf("unexpected item %q in %+v", item, pt)
				}
			} else if pt.Attrs["factory.cost.attribution"] == "mixed" {
				if pt.Attrs["gen_ai.provider.name"] != "anthropic" {
					t.Fatalf("mixed point provider = %q, want anthropic", pt.Attrs["gen_ai.provider.name"])
				}
				if _, has := pt.Attrs["gen_ai.request.model"]; has {
					t.Fatalf("mixed point must omit gen_ai.request.model: %+v", pt)
				}
				mixed += pt.Value
				lastMixed = pt
				mixedCount++
			} else {
				t.Fatalf("unexpected unattributed cost point: %+v", pt)
			}
		}
		return
	}

	pts1 := extractCollectorCostPoints(t, col)
	cx1, cy1, cm1, ct1, mixedPt1, mixedCount1 := sumPoints(pts1)
	if mixedCount1 != 1 || math.Abs(cx1-0.30) > 1e-6 || math.Abs(cy1-0.20) > 1e-6 || math.Abs(cm1-1.25) > 1e-6 || math.Abs(ct1-1.75) > 1e-6 {
		t.Fatalf("step3 collector sums: X=%.4f Y=%.4f mixed=%.4f (n=%d) total=%.4f, want 0.30/0.20/1.25(n=1)/1.75",
			cx1, cy1, cm1, mixedCount1, ct1)
	}

	// Assert zero factory.cost.estimated_usd on every Claude gen_ai.chat span and all agent.turn/agent.session spans,
	// and confirm pi gen_ai.chat span costs (0.50) match pi's factory.cost.usd subtotal (no double-counting).
	var piSpanCost float64
	var claudeChatSpans int
	for _, sp := range col.Spans() {
		name, _ := sp["name"].(string)
		attrs, _ := sp["attributes"].([]any)
		amap := telemetrytest.AttrMap(attrs)
		_, hasCost := amap["factory.cost.estimated_usd"]
		switch name {
		case "gen_ai.chat":
			kind := ""
			if v, ok := amap["agent.kind"]; ok {
				kind, _ = v["stringValue"].(string)
			}
			if kind == "claude" {
				claudeChatSpans++
				if hasCost {
					t.Fatalf("Claude gen_ai.chat span must omit factory.cost.estimated_usd")
				}
			}
			if kind == "pi" && hasCost {
				switch dv := amap["factory.cost.estimated_usd"]["doubleValue"].(type) {
				case float64:
					piSpanCost += dv
				case json.Number:
					f, _ := dv.Float64()
					piSpanCost += f
				}
			}
		case "agent.turn", "agent.session":
			if hasCost {
				t.Fatalf("%s span must not carry factory.cost.estimated_usd", name)
			}
		}
	}
	if claudeChatSpans < 2 {
		t.Fatalf("expected at least 2 Claude gen_ai.chat spans, got %d", claudeChatSpans)
	}
	if math.Abs(piSpanCost-0.50) > 1e-6 || math.Abs((cx1+cy1)-piSpanCost) > 1e-6 {
		t.Fatalf("pi span cost=%.4f vs metric pi cost=%.4f, want both 0.50 (no double-counting)", piSpanCost, cx1+cy1)
	}

	// Snapshot cursors.json, re-run offline costs --by all, verify byte- and mtime-identical.
	cursorsPath := filepath.Join(roundDir, "state", "telemetry", "cursors.json")
	cursorsBefore1, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatalf("read cursors.json: %v", err)
	}
	cursorsStatBefore1, err := os.Stat(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	reqsAfterExport1 := len(col.Requests())

	offlineByAllAfterExport1, err := runVerify(offlineEnv, "exec", "--scratch", scratch, "--", "bin/factory", "costs", "--by", "all")
	if err != nil {
		t.Fatalf("step3 offline costs --by all failed: %v\n%s", err, offlineByAllAfterExport1)
	}
	assertBreakdowns175("step3-after-export", offlineByAllAfterExport1)
	cursorsAfter1, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	cursorsStatAfter1, err := os.Stat(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cursorsBefore1, cursorsAfter1) || !cursorsStatBefore1.ModTime().Equal(cursorsStatAfter1.ModTime()) {
		t.Fatalf("cursors.json modified by offline costs --by all (step 3)")
	}
	if len(col.Requests()) != reqsAfterExport1 {
		t.Fatalf("offline costs --by all triggered unexpected collector request")
	}

	// Step 4: Reopen mixed Claude session at 2.00 -> fresh telemetry export --final emits only +0.75
	// with startTimeUnixNano == previous timeUnixNano; second fresh --final emits 0; offline costs --by all
	// reconciles at 2.50 without touching cursors.json; cleanup removes scratch and preserves evidence.
	reopenAppend := strings.Join([]string{
		`{"type":"user","sessionId":"cl-cb-e2e","agentName":"vfcb-reviewer","timestamp":"2026-12-13T10:07:00Z","message":{"role":"user","content":"Item Y: delta review"}}`,
		`{"type":"assistant","sessionId":"cl-cb-e2e","agentName":"vfcb-reviewer","timestamp":"2026-12-13T10:07:10Z","message":{"id":"cm3","model":"claude-opus","usage":{"input_tokens":80,"output_tokens":1400},"content":[{"type":"text","text":"delta ok"}]}}`,
		`{"type":"cost-state","totalCostUSD":2.00}`,
	}, "\n") + "\n"
	f, err := os.OpenFile(claudePath, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(reopenAppend); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if out, err := runVerify(otelExecEnv, "exec", "--scratch", scratch, "--allow-loopback-otel", "--", "bin/factory", "telemetry", "export", "--final"); err != nil {
		t.Fatalf("step4 restart #1 telemetry export --final failed: %v\n%s", err, out)
	}
	pts2 := extractCollectorCostPoints(t, col)
	if len(pts2) != len(pts1)+1 {
		t.Fatalf("expected exactly 1 new cost point after reopen, got %d -> %d", len(pts1), len(pts2))
	}
	deltaPt := pts2[len(pts2)-1]
	if math.Abs(deltaPt.Value-0.75) > 1e-6 || deltaPt.Attrs["factory.cost.attribution"] != "mixed" {
		t.Fatalf("reopen delta point = %+v, want 0.75 mixed", deltaPt)
	}
	if _, has := deltaPt.Attrs["factory.item.id"]; has {
		t.Fatalf("reopen delta mixed point must omit factory.item.id: %+v", deltaPt)
	}
	if deltaPt.StartNano != mixedPt1.TimeNano || deltaPt.TimeNano <= deltaPt.StartNano {
		t.Fatalf("mixed delta continuity broken across restart: prev=(%d..%d) next=(%d..%d)",
			mixedPt1.StartNano, mixedPt1.TimeNano, deltaPt.StartNano, deltaPt.TimeNano)
	}
	cx2, cy2, cm2, ct2, _, mixedCount2 := sumPoints(pts2)
	if mixedCount2 != 2 || math.Abs(cx2-0.30) > 1e-6 || math.Abs(cy2-0.20) > 1e-6 || math.Abs(cm2-2.00) > 1e-6 || math.Abs(ct2-2.50) > 1e-6 {
		t.Fatalf("step4 collector sums: X=%.4f Y=%.4f mixed=%.4f total=%.4f, want 0.30/0.20/2.00/2.50", cx2, cy2, cm2, ct2)
	}

	// Second fresh telemetry export --final must emit 0 new points; cumulative stays 2.50.
	if out, err := runVerify(otelExecEnv, "exec", "--scratch", scratch, "--allow-loopback-otel", "--", "bin/factory", "telemetry", "export", "--final"); err != nil {
		t.Fatalf("step4 restart #2 telemetry export --final failed: %v\n%s", err, out)
	}
	pts3 := extractCollectorCostPoints(t, col)
	if len(pts3) != len(pts2) {
		t.Fatalf("step4 restart #2 emitted %d new cost points, want 0", len(pts3)-len(pts2))
	}

	cursorsBefore2, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	cursorsStatBefore2, err := os.Stat(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}

	offlineByAll2, err := runVerify(offlineEnv, "exec", "--scratch", scratch, "--", "bin/factory", "costs", "--by", "all")
	if err != nil {
		t.Fatalf("step4 offline costs --by all (2.50) failed: %v\n%s", err, offlineByAll2)
	}
	wantItem2 := map[string]string{"X": "0.30", "Y": "0.20", "(mixed)": "2.00", "Total": "2.50"}
	wantPhase2 := map[string]string{"implementation": "0.50", "(mixed)": "2.00", "Total": "2.50"}
	wantRole2 := map[string]string{"reviewer": "2.00", "implementer": "0.50", "Total": "2.50"}
	wantModel2 := map[string]string{"claude-opus": "2.00", "pi-m1": "0.50", "Total": "2.50"}
	if got := parseBreakdownSectionCosts(t, offlineByAll2, "## By item"); !reflect.DeepEqual(got, wantItem2) {
		t.Fatalf("step4 By item = %v, want %v\n%s", got, wantItem2, offlineByAll2)
	}
	if got := parseBreakdownSectionCosts(t, offlineByAll2, "## By phase"); !reflect.DeepEqual(got, wantPhase2) {
		t.Fatalf("step4 By phase = %v, want %v\n%s", got, wantPhase2, offlineByAll2)
	}
	if got := parseBreakdownSectionCosts(t, offlineByAll2, "## By role"); !reflect.DeepEqual(got, wantRole2) {
		t.Fatalf("step4 By role = %v, want %v\n%s", got, wantRole2, offlineByAll2)
	}
	if got := parseBreakdownSectionCosts(t, offlineByAll2, "## By model"); !reflect.DeepEqual(got, wantModel2) {
		t.Fatalf("step4 By model = %v, want %v\n%s", got, wantModel2, offlineByAll2)
	}
	assertCLIRoundingOracle(t, "e2e-step4-2.50", offlineByAll2)

	cursorsAfter2, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	cursorsStatAfter2, err := os.Stat(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cursorsBefore2, cursorsAfter2) || !cursorsStatBefore2.ModTime().Equal(cursorsStatAfter2.ModTime()) {
		t.Fatalf("cursors.json modified by offline costs --by all (step 4)")
	}

	// Save captured outputs to <evidence> and run cleanup; verify scratch removed and evidence preserved.
	ev175 := filepath.Join(evidence, "costs-by-all-1.75.md")
	ev250 := filepath.Join(evidence, "costs-by-all-2.50.md")
	if err := os.WriteFile(ev175, []byte(offlineByAll1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ev250, []byte(offlineByAll2), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runVerify(baseEnv, "cleanup", "--scratch", scratch, "--evidence", evidence); err != nil {
		t.Fatalf("verify-factory cleanup failed: %v\n%s", err, out)
	}
	cleaned = true
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Fatalf("scratch directory still exists after cleanup: %v", err)
	}
	if got, err := os.ReadFile(ev175); err != nil || !strings.Contains(string(got), "| (mixed) |") {
		t.Fatalf("evidence 1.75 not preserved after cleanup: err=%v", err)
	}
	if got, err := os.ReadFile(ev250); err != nil || !strings.Contains(string(got), "| Total |") {
		t.Fatalf("evidence 2.50 not preserved after cleanup: err=%v", err)
	}
}

// oracleParseCell parses one rendered Markdown table cell into an exact rational using
// math/big.Rat, completely independent of internal/costs/rounding.go.
func oracleParseCell(raw string) (val *big.Rat, prec int, suffix string, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "?" {
		return nil, 0, "", false
	}
	switch {
	case strings.HasSuffix(s, " +"):
		s = strings.TrimSpace(strings.TrimSuffix(s, " +"))
		prec, suffix = 2, ""
	case strings.HasSuffix(s, "K"):
		s = strings.TrimSuffix(s, "K")
		prec, suffix = 1, "K"
	case strings.HasSuffix(s, "M"):
		s = strings.TrimSuffix(s, "M")
		prec, suffix = 2, "M"
	default:
		prec, suffix = 2, ""
	}
	r, valid := new(big.Rat).SetString(s)
	if !valid {
		return nil, 0, "", false
	}
	return r, prec, suffix, true
}

func oracleSplitRow(line string) []string {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	parts := strings.Split(trimmed, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

// assertCLIRoundingOracle parses rendered `factory costs --by ...` stdout directly,
// computes every rounded column's exact difference (displayed total - sum of displayed
// known components) via math/big.Rat, and asserts that each section's outside-the-table
// rounding note matches the oracle verbatim (or is absent when all differences are zero).
func assertCLIRoundingOracle(t *testing.T, label, stdout string) {
	t.Helper()

	type section struct {
		heading string
		lines   []string
	}
	var sections []section
	var cur *section
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "## By ") {
			sections = append(sections, section{heading: strings.TrimSpace(line)})
			cur = &sections[len(sections)-1]
			continue
		}
		if strings.HasPrefix(line, "Coverage: ") {
			cur = nil
			continue
		}
		if cur != nil {
			cur.lines = append(cur.lines, line)
		}
	}
	if len(sections) == 0 {
		t.Fatalf("%s: no ## By <dimension> section found in stdout:\n%s", label, stdout)
	}

	roundedCols := []int{3, 4, 5, 6, 8}

	for _, sec := range sections {
		var headers []string
		var dataRows [][]string
		var totalRow []string
		var notes []string

		tableIdx := 0
		for _, line := range sec.lines {
			if strings.HasPrefix(line, "| ") {
				cells := oracleSplitRow(line)
				switch tableIdx {
				case 0:
					headers = cells
				case 1:
					// separator row
				default:
					if len(cells) > 0 && cells[0] == "Total" {
						totalRow = cells
					} else {
						if strings.Contains(strings.ToLower(line), "rounding") {
							t.Fatalf("%s %s: unexpected rounding row inside table: %q", label, sec.heading, line)
						}
						dataRows = append(dataRows, cells)
					}
				}
				tableIdx++
				continue
			}
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "Rounding difference ") {
				notes = append(notes, trimmed)
			}
		}

		if len(headers) != 9 || len(totalRow) != 9 {
			t.Fatalf("%s %s: malformed table (headers=%d totalRow=%d)\n%s",
				label, sec.heading, len(headers), len(totalRow), stdout)
		}

		var wantEntries []string
		for _, col := range roundedCols {
			totRat, prec, suffix, totOK := oracleParseCell(totalRow[col])
			if !totOK {
				continue
			}
			sum := new(big.Rat)
			known := 0
			for _, row := range dataRows {
				if col >= len(row) {
					continue
				}
				r, _, rSuffix, ok := oracleParseCell(row[col])
				if !ok {
					continue
				}
				if rSuffix != suffix {
					t.Fatalf("%s %s col %q: unit mismatch %q vs %q", label, sec.heading, headers[col], rSuffix, suffix)
				}
				sum.Add(sum, r)
				known++
			}
			if known == 0 {
				continue
			}
			diff := new(big.Rat).Sub(totRat, sum)
			if diff.Sign() == 0 {
				continue
			}
			sign := "+"
			absDiff := new(big.Rat).Set(diff)
			if diff.Sign() < 0 {
				sign = "-"
				absDiff.Neg(absDiff)
			}
			wantEntries = append(wantEntries, fmt.Sprintf("%s %s%s%s", headers[col], sign, absDiff.FloatString(prec), suffix))
		}

		if len(wantEntries) == 0 {
			if len(notes) != 0 {
				t.Fatalf("%s %s: expected no rounding note, got %v\n%s", label, sec.heading, notes, stdout)
			}
			continue
		}

		prefix := "columns "
		if len(wantEntries) == 1 {
			prefix = "column "
		}
		wantNote := fmt.Sprintf(
			"Rounding difference in %s (displayed total minus sum of displayed known values): %s%s.",
			sec.heading, prefix, strings.Join(wantEntries, ", "),
		)
		if len(notes) != 1 || notes[0] != wantNote {
			t.Fatalf("%s %s: rounding note mismatch:\ngot:  %v\nwant: [%s]\nfull stdout:\n%s",
				label, sec.heading, notes, wantNote, stdout)
		}
	}
}

type shaMtimeSnap struct {
	sum   [32]byte
	mtime time.Time
}

func snapshotDirSHAMtime(t *testing.T, root string) map[string]shaMtimeSnap {
	t.Helper()
	out := map[string]shaMtimeSnap{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out[rel] = shaMtimeSnap{sum: sha256.Sum256(data), mtime: info.ModTime()}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshotDirSHAMtime(%s): %v", root, err)
	}
	return out
}

func TestCosts_R6_AC8_CLIRoundingOracleAndReadOnly(t *testing.T) {
	binPath := filepath.Join(t.TempDir(), "factory")
	buildCmd := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/factory failed: %v\n%s", err, out)
	}

	col := telemetrytest.NewCollector(t)

	runBin := func(t *testing.T, home, factory string, extraEnv map[string]string, args ...string) string {
		t.Helper()
		base := filterEnv(os.Environ(), map[string]string{
			"HOME":                        home,
			"NO_PROXY":                    "127.0.0.1",
			"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		}, []string{
			"CLAUDE_CONFIG_DIR",
			"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
			"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
			"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
			"OTEL_EXPORTER_OTLP_HEADERS",
			"OTEL_SDK_DISABLED",
			"FACTORY_OTEL_CAPTURE",
			"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY",
			"http_proxy", "https_proxy", "all_proxy",
			"HERDR_PANE_ID",
		})
		for k, v := range extraEnv {
			base = append(base, k+"="+v)
		}
		fullArgs := append([]string{"costs", "--factory", factory}, args...)
		cmd := exec.Command(binPath, fullArgs...)
		cmd.Env = base
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("bin/factory %v failed: %v\nstderr:\n%s\nstdout:\n%s", fullArgs, err, stderr.String(), stdout.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("bin/factory %v unexpected stderr: %q", fullArgs, stderr.String())
		}
		return stdout.String()
	}

	eventsJSONL := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"cli-round","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"t-orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"feat-x","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"t-orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"feat-y","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/y","branch":"y","base":"main"}]},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:00:03.000Z","actor":"t-orch","type":"item.added","item":"Z","ref":null,"data":{"title":"Item Z","kind":"feature","feature":"feat-z","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/z","branch":"z","base":"main"}]},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:00:10.000Z","actor":"t-orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"t-impl1","step":"design"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:01:00.000Z","actor":"t-orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"t-impl2","step":"implementation"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:05:30.000Z","actor":"t-orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"t-impl1","step":"implementation"},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:06:00.000Z","actor":"t-orch","type":"item.assigned","item":"Z","ref":null,"data":{"to":"t-rev","step":"implementation"},"text":""}`,
	}, "\n") + "\n"

	teamTSV := strings.Join([]string{
		"# name\trole\tcli\tmodel",
		"t-orch\torchestrator\tpi\tpi-m1",
		"t-impl1\timplementer\tpi\tpi-m1",
		"t-impl2\timplementer\tpi\tpi-m2",
		"t-rev\treviewer\tclaude\tclaude-opus",
	}, "\n") + "\n"

	makeWorkspace := func(t *testing.T) (root, home, factory, piDir, claudeDir string) {
		t.Helper()
		root = t.TempDir()
		home = filepath.Join(root, "home")
		factory = filepath.Join(root, "factory")
		costsWriteFile(t, filepath.Join(factory, "board", "events.jsonl"), eventsJSONL)
		costsWriteFile(t, filepath.Join(factory, "team.tsv"), teamTSV)
		piDir = filepath.Join(home, ".pi", "agent", "sessions", costsEncodePi(factory))
		claudeDir = filepath.Join(home, ".claude", "projects", costsEncodeClaude(factory))
		return root, home, factory, piDir, claudeDir
	}

	// 1. Two distinct pi agents sharing implementer role on 0.014 + 0.014 (and 0.016 + 0.016)
	// with rounding token counts across all four token columns, plus read-only/cursor/network verification.
	for _, tc := range []struct {
		name      string
		costEach  float64
		wantDiff  string
		checkRO   bool
		wantRow01 bool
	}{
		{"two_agent_0.014", 0.014, "+0.01", true, true},
		{"two_agent_0.016", 0.016, "-0.01", false, false},
	} {
		root, home, factory, piDir, _ := makeWorkspace(t)
		if tc.checkRO {
			costsWriteFile(t, filepath.Join(factory, "state", "telemetry", "cursors.json"), `{"version":1,"sources":{"keep":{"offset":42}}}`+"\n")
		}
		costsWriteFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl1"}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:20.000Z","message":{"role":"user","content":"Item X: design"}}`,
			fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:00:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156030000,"usage":{"output":499940,"cacheWrite":140,"cacheRead":160,"input":140,"cost":{"total":%.3f}},"content":[]}}`, tc.costEach),
		}, "\n")+"\n")
		costsWriteFile(t, filepath.Join(piDir, "p2.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl2"}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:20.000Z","message":{"role":"user","content":"Item X: implement"}}`,
			fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"assistant","model":"pi-m2","timestamp":1797156090000,"usage":{"output":499940,"cacheWrite":140,"cacheRead":160,"input":140,"cost":{"total":%.3f}},"content":[]}}`, tc.costEach),
		}, "\n")+"\n")

		var beforeSnap map[string]shaMtimeSnap
		if tc.checkRO {
			beforeSnap = snapshotDirSHAMtime(t, root)
		}

		byAll := runBin(t, home, factory, nil, "--by", "all")
		assertCLIRoundingOracle(t, tc.name, byAll)

		for _, heading := range []string{"## By phase", "## By model"} {
			want := fmt.Sprintf(
				"Rounding difference in %s (displayed total minus sum of displayed known values): columns Output +0.1K, Cache written +0.1K, Cache read -0.1K, Input +0.1K, Known cost (est.) %s.",
				heading, tc.wantDiff,
			)
			if !strings.Contains(byAll, want) {
				t.Fatalf("%s missing note %q:\n%s", tc.name, want, byAll)
			}
		}
		if strings.Contains(byAll, "Rounding difference in ## By item") || strings.Contains(byAll, "Rounding difference in ## By role") {
			t.Fatalf("%s unexpected rounding note on single-row item/role tables:\n%s", tc.name, byAll)
		}

		if tc.wantRow01 {
			defOut := runBin(t, home, factory, nil)
			if strings.Contains(defOut, "Rounding difference") {
				t.Fatalf("%s default costs without --by must emit no rounding note:\n%s", tc.name, defOut)
			}
			if !strings.Contains(defOut, "| t-impl1 | pi | pi-m1 | 1 |") ||
				!strings.Contains(defOut, "| t-impl2 | pi | pi-m2 | 1 |") ||
				!strings.Contains(defOut, "| 0 | 0.01 |") ||
				!strings.Contains(defOut, "| 0 | 0.03 |") {
				t.Fatalf("%s default costs unexpected rows:\n%s", tc.name, defOut)
			}
		}

		if tc.checkRO {
			afterSnap := snapshotDirSHAMtime(t, root)
			if !reflect.DeepEqual(beforeSnap, afterSnap) {
				t.Fatalf("%s modified files or cursors.json:\nbefore: %+v\nafter:  %+v", tc.name, beforeSnap, afterSnap)
			}
			if reqs := col.Requests(); len(reqs) != 0 {
				t.Fatalf("%s sent %d HTTP requests, want 0", tc.name, len(reqs))
			}
		}
	}

	// 2. Exact sum (0.25 + 0.05) and all-zero (0.00 + 0.00) -> zero rounding notes.
	for _, tc := range []struct {
		name   string
		c1, c2 float64
		tok    int
	}{
		{"exact_0.25_0.05", 0.25, 0.05, 1000},
		{"all_zero", 0.00, 0.00, 0},
	} {
		_, home, factory, piDir, _ := makeWorkspace(t)
		costsWriteFile(t, filepath.Join(piDir, "p.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl1"}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:20.000Z","message":{"role":"user","content":"Item X: design"}}`,
			fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:00:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156030000,"usage":{"output":%d,"cacheWrite":%d,"cacheRead":%d,"input":%d,"cost":{"total":%.2f}},"content":[]}}`, tc.tok, tc.tok, tc.tok, tc.tok, tc.c1),
			`{"type":"message","timestamp":"2026-12-13T10:05:35.000Z","message":{"role":"user","content":"Item Y: implement"}}`,
			fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:05:40.000Z","message":{"role":"assistant","model":"pi-m2","timestamp":1797156340000,"usage":{"output":%d,"cacheWrite":%d,"cacheRead":%d,"input":%d,"cost":{"total":%.2f}},"content":[]}}`, tc.tok, tc.tok, tc.tok, tc.tok, tc.c2),
		}, "\n")+"\n")
		out := runBin(t, home, factory, nil, "--by", "all")
		assertCLIRoundingOracle(t, tc.name, out)
		if strings.Contains(out, "Rounding difference") {
			t.Fatalf("%s expected no rounding note:\n%s", tc.name, out)
		}
	}

	// 3. Unknown-only ? (no cost rounding note, token columns reconciled).
	{
		_, home, factory, _, claudeDir := makeWorkspace(t)
		costsWriteFile(t, filepath.Join(claudeDir, "ox.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"ox","agentName":"t-rev","timestamp":"2026-12-13T10:01:10Z","message":{"role":"user","content":"Item X: open"}}`,
			`{"type":"assistant","sessionId":"ox","agentName":"t-rev","timestamp":"2026-12-13T10:01:20Z","message":{"id":"ox1","model":"claude-opus","usage":{"output_tokens":140},"content":[]}}`,
		}, "\n")+"\n")
		costsWriteFile(t, filepath.Join(claudeDir, "oy.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"oy","agentName":"t-rev","timestamp":"2026-12-13T10:05:35Z","message":{"role":"user","content":"Item Y: open"}}`,
			`{"type":"assistant","sessionId":"oy","agentName":"t-rev","timestamp":"2026-12-13T10:05:40Z","message":{"id":"oy1","model":"claude-opus","usage":{"output_tokens":140},"content":[]}}`,
		}, "\n")+"\n")
		out := runBin(t, home, factory, nil, "--by", "item")
		assertCLIRoundingOracle(t, "unknown_only", out)
		if !strings.Contains(out, "column Output +0.1K.") || !strings.Contains(out, "| 2 | ? |") {
			t.Fatalf("unknown_only unexpected output:\n%s", out)
		}
	}

	// 4. --since partial: 0.01 + / 0.01 / ? (started before --since) vs Total 0.03 +.
	{
		_, home, factory, piDir, claudeDir := makeWorkspace(t)
		costsWriteFile(t, filepath.Join(piDir, "px.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl1"}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:20.000Z","message":{"role":"user","content":"Item X: work"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156090000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
		}, "\n")+"\n")
		costsWriteFile(t, filepath.Join(piDir, "py.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl2"}`,
			`{"type":"message","timestamp":"2026-12-13T10:05:35.000Z","message":{"role":"user","content":"Item Y: work"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:05:40.000Z","message":{"role":"assistant","model":"pi-m2","timestamp":1797156340000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
		}, "\n")+"\n")
		costsWriteFile(t, filepath.Join(claudeDir, "open-x.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"ox","agentName":"t-rev","timestamp":"2026-12-13T10:02:00Z","message":{"role":"user","content":"Item X: open"}}`,
			`{"type":"assistant","sessionId":"ox","agentName":"t-rev","timestamp":"2026-12-13T10:02:10Z","message":{"id":"ox1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
		}, "\n")+"\n")
		costsWriteFile(t, filepath.Join(claudeDir, "before-z.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"bz","agentName":"t-rev","timestamp":"2026-12-13T10:00:20Z","message":{"role":"user","content":"Item Z: early"}}`,
			`{"type":"assistant","sessionId":"bz","agentName":"t-rev","timestamp":"2026-12-13T10:00:30Z","message":{"id":"bz0","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			`{"type":"user","sessionId":"bz","agentName":"t-rev","timestamp":"2026-12-13T10:06:05Z","message":{"role":"user","content":"Item Z: late"}}`,
			`{"type":"assistant","sessionId":"bz","agentName":"t-rev","timestamp":"2026-12-13T10:06:10Z","message":{"id":"bz1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			`{"type":"cost-state","totalCostUSD":1.00}`,
		}, "\n")+"\n")

		sinceLocal := time.Date(2026, 12, 13, 10, 1, 0, 0, time.UTC).In(view.MachineZone()).Format("2006-01-02 15:04")
		out := runBin(t, home, factory, nil, "--by", "item", "--since", sinceLocal)
		assertCLIRoundingOracle(t, "since_partial", out)
		for _, want := range []string{
			"| 1 | 0.01 + |",
			"| 0 | 0.01 |",
			"| 1 | ? |",
			"| 2 | 0.03 + |",
			"Coverage: 2/4 included sessions costed (2 unknown: 1 open without cost-state, 1 started before --since).",
			"+ 2 session(s) are not in the cost:",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("since_partial missing %q:\n%s", want, out)
			}
		}
	}

	// 5. Partial zero-diff: 0.30 + and ? vs Total 0.30 + -> no rounding note.
	{
		_, home, factory, piDir, claudeDir := makeWorkspace(t)
		costsWriteFile(t, filepath.Join(piDir, "px.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-impl1"}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:20.000Z","message":{"role":"user","content":"Item X: work"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156090000,"usage":{"output":1000,"cost":{"total":0.30}},"content":[]}}`,
		}, "\n")+"\n")
		costsWriteFile(t, filepath.Join(claudeDir, "ox.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"ox","agentName":"t-rev","timestamp":"2026-12-13T10:02:00Z","message":{"role":"user","content":"Item X: open"}}`,
			`{"type":"assistant","sessionId":"ox","agentName":"t-rev","timestamp":"2026-12-13T10:02:10Z","message":{"id":"ox1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
		}, "\n")+"\n")
		costsWriteFile(t, filepath.Join(claudeDir, "oy.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"oy","agentName":"t-rev","timestamp":"2026-12-13T10:05:35Z","message":{"role":"user","content":"Item Y: open"}}`,
			`{"type":"assistant","sessionId":"oy","agentName":"t-rev","timestamp":"2026-12-13T10:05:40Z","message":{"id":"oy1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
		}, "\n")+"\n")
		out := runBin(t, home, factory, nil, "--by", "item")
		assertCLIRoundingOracle(t, "partial_zero", out)
		if strings.Contains(out, "Rounding difference") {
			t.Fatalf("partial_zero expected no rounding note:\n%s", out)
		}
	}

	// 6. (round) 0.014 + (mixed) 0.014 vs Total 0.03 -> +0.01.
	{
		_, home, factory, piDir, claudeDir := makeWorkspace(t)
		costsWriteFile(t, filepath.Join(piDir, "round.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"t-orch"}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:05.000Z","message":{"role":"user","content":"Round check"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:08.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156008000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
		}, "\n")+"\n")
		costsWriteFile(t, filepath.Join(claudeDir, "mixed.jsonl"), strings.Join([]string{
			`{"type":"user","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:01:20Z","message":{"role":"user","content":"Item X: rev"}}`,
			`{"type":"assistant","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:01:30Z","message":{"id":"m1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			`{"type":"user","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:05:35Z","message":{"role":"user","content":"Item Y: rev"}}`,
			`{"type":"assistant","sessionId":"sm","agentName":"t-rev","timestamp":"2026-12-13T10:05:40Z","message":{"id":"m2","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			`{"type":"cost-state","totalCostUSD":0.014}`,
		}, "\n")+"\n")
		out := runBin(t, home, factory, nil, "--by", "item")
		assertCLIRoundingOracle(t, "round_and_mixed", out)
		if !strings.Contains(out, "| (round) |") || !strings.Contains(out, "| (mixed) |") || !strings.Contains(out, "+0.01.") {
			t.Fatalf("round_and_mixed unexpected output:\n%s", out)
		}
	}

	// 7. K/M boundaries: 999,880 (+0.1K), 999,999 (omitted), 1,002,000 (+0.01M).
	for _, tc := range []struct {
		name     string
		outputs  []int64
		wantPart string
	}{
		{"km_999880", []int64{499940, 499940}, "column Output +0.1K."},
		{"km_999999_zero", []int64{499940, 500059}, ""},
		{"km_1002000", []int64{334000, 334000, 334000}, "column Output +0.01M."},
	} {
		_, home, factory, piDir, _ := makeWorkspace(t)
		items := []string{"X", "Y", "Z"}
		times := []struct {
			u, a string
			ms   int64
		}{
			{"2026-12-13T10:01:20.000Z", "2026-12-13T10:01:30.000Z", 1797156090000},
			{"2026-12-13T10:05:35.000Z", "2026-12-13T10:05:40.000Z", 1797156340000},
			{"2026-12-13T10:06:05.000Z", "2026-12-13T10:06:10.000Z", 1797156370000},
		}
		lines := []string{`{"type":"session_info","name":"t-impl1"}`}
		for i, tok := range tc.outputs {
			lines = append(lines,
				fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"user","content":"Item %s: work"}}`, times[i].u, items[i]),
				fmt.Sprintf(`{"type":"message","timestamp":%q,"message":{"role":"assistant","model":"pi-m1","timestamp":%d,"usage":{"output":%d,"cost":{"total":0.10}},"content":[]}}`, times[i].a, times[i].ms, tok),
			)
		}
		costsWriteFile(t, filepath.Join(piDir, "p.jsonl"), strings.Join(lines, "\n")+"\n")
		out := runBin(t, home, factory, nil, "--by", "item")
		assertCLIRoundingOracle(t, tc.name, out)
		if tc.wantPart == "" {
			if strings.Contains(out, "Rounding difference") {
				t.Fatalf("%s expected no rounding note:\n%s", tc.name, out)
			}
		} else if !strings.Contains(out, tc.wantPart) {
			t.Fatalf("%s missing %q:\n%s", tc.name, tc.wantPart, out)
		}
	}

	if reqs := col.Requests(); len(reqs) != 0 {
		t.Fatalf("CLI rounding checks sent %d unexpected HTTP requests, want 0", len(reqs))
	}
}
