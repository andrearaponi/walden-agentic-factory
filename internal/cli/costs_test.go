package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/costs"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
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

func runCostsCLI(exe string, zone *time.Location, fakeHerdr *herdrtest.Fake, argv ...string) (int, string, string) {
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
	code, out, errOut := runCostsCLI(exe, time.UTC, &herdrtest.Fake{},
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
	code, out, errOut = runCostsCLI(exe, time.UTC, &herdrtest.Fake{},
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
	code, out, errOut = runCostsCLI(exe, time.UTC, &herdrtest.Fake{},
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

		code, out, errOut := runCostsCLI(filepath.Join(factory, "bin", "factory"), time.UTC, &herdrtest.Fake{},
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

		code, out, errOut := runCostsCLI(filepath.Join(factory, "bin", "factory"), time.UTC, &herdrtest.Fake{},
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

		code, out, errOut := runCostsCLI(filepath.Join(root, "bin", "factory"), time.UTC, &herdrtest.Fake{},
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
	fakeHerdr := &herdrtest.Fake{}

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
		code, out, errOut := runCostsCLI(exe, time.UTC, &herdrtest.Fake{}, "costs", "--since", val)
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
	code, outInUTC, errOut := runCostsCLI(exe, time.UTC, &herdrtest.Fake{},
		"costs", "--pi-sessions", piBase, "--claude-projects", claudeBase)
	if code != 0 || errOut != "" {
		t.Fatalf("in-process UTC: code=%d stderr=%q", code, errOut)
	}
	code, outInRome, errOut := runCostsCLI(exe, rome, &herdrtest.Fake{},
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
	code, outSinceRome, errOut := runCostsCLI(exe, rome, &herdrtest.Fake{},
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
	code, outNoTS, errOut := runCostsCLI(exe, time.UTC, &herdrtest.Fake{},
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

	code, out, errOut := runCostsCLI(filepath.Join(exeFactory, "bin", "factory"), time.UTC, &herdrtest.Fake{},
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
		code, out, errOut := runCostsCLI(exe, time.UTC, &herdrtest.Fake{}, "costs", flagArg)
		if code != 0 || errOut != "" {
			t.Fatalf("costs %s: code=%d stderr=%q stdout=%q", flagArg, code, errOut, out)
		}
		if !strings.HasPrefix(out, "usage: factory costs") {
			t.Fatalf("costs %s: stdout does not start with 'usage: factory costs':\n%s", flagArg, out)
		}
		for _, opt := range []string{"--since", "--cwd", "--pi-sessions", "--claude-projects", "--factory"} {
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
		{name: "positional_arg", argv: []string{"costs", "extra"}, wantErr: "extra"},
		{name: "empty_cwd", argv: []string{"costs", "--cwd", ""}, wantErr: "--cwd"},
		{name: "empty_pi_sessions", argv: []string{"costs", "--pi-sessions", ""}, wantErr: "--pi-sessions"},
		{name: "empty_claude_projects", argv: []string{"costs", "--claude-projects", ""}, wantErr: "--claude-projects"},
	}
	for _, tc := range cases {
		code, out, errOut := runCostsCLI(exe, time.UTC, &herdrtest.Fake{}, tc.argv...)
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
		t.Setenv("HERDR_PANE_ID", pane)
		fakeHerdr := &herdrtest.Fake{}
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
