package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

func reworkIsolateEnv(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, k := range []string{
		"CLAUDE_CONFIG_DIR",
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"FACTORY_OTEL_CAPTURE",
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY",
		"http_proxy", "https_proxy", "all_proxy",
	} {
		t.Setenv(k, "")
	}
	t.Setenv("NO_PROXY", "127.0.0.1")
	return home
}

func runReworkCLI(exe string, zone *time.Location, fake *herdrtest.Core, argv ...string) (int, string, string) {
	var outBuf, errBuf bytes.Buffer
	code := Main(Env{
		Args:   argv,
		Exe:    exe,
		Stdout: &outBuf,
		Stderr: &errBuf,
		Herdr:  fake,
		Zone:   zone,
	})
	return code, outBuf.String(), errBuf.String()
}

func reworkEventsFixture() string {
	return strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"test-r10","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"feat-x","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:03:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"repo":"111aaaa"}},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:03:10.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:03:30.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"repo":"111aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"fix bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:05:10.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"fixes","commits":{"repo":"111bbbb"}},"text":""}`,
	}, "\n") + "\n"
}

type reworkFileSnap struct {
	data  []byte
	mtime time.Time
}

func reworkSnapshotTree(t *testing.T, root string) map[string]reworkFileSnap {
	t.Helper()
	snaps := make(map[string]reworkFileSnap)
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
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		snaps[rel] = reworkFileSnap{data: b, mtime: info.ModTime()}
		return nil
	})
	if err != nil {
		t.Fatalf("reworkSnapshotTree(%s): %v", root, err)
	}
	return snaps
}

func reworkAssertSnapshotUnchanged(t *testing.T, label string, before, after map[string]reworkFileSnap) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("%s file count changed: before=%d after=%d", label, len(before), len(after))
	}
	for rel, b := range before {
		a, ok := after[rel]
		if !ok {
			t.Fatalf("%s file vanished: %s", label, rel)
		}
		if !bytes.Equal(b.data, a.data) {
			t.Fatalf("%s file bytes changed: %s", label, rel)
		}
		if !b.mtime.Equal(a.mtime) {
			t.Fatalf("%s file mtime changed: %s (%v -> %v)", label, rel, b.mtime, a.mtime)
		}
	}
}

func TestRework_R1_AC2_ReadOnlyOfflineAndCursorImmutable(t *testing.T) {
	reworkIsolateEnv(t)
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)

	// Run 1: pre-existing state/telemetry/cursors.json stays byte- and mtime-identical.
	root1 := t.TempDir()
	factory1 := filepath.Join(root1, "round")
	piBase1 := filepath.Join(root1, "pi")
	clBase1 := filepath.Join(root1, "claude")
	costsWriteFile(t, filepath.Join(factory1, "board", "events.jsonl"), reworkEventsFixture())
	costsWriteFile(t, filepath.Join(factory1, "state", "telemetry", "cursors.json"), `{"version":1,"files":{"a.jsonl":{"offset":42}}}`+"\n")
	costsWriteFile(t, filepath.Join(piBase1, costsEncodePi(factory1), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:40Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":1000,"cost":{"total":0.25}},"content":[]}}`,
	}, "\n")+"\n")

	before1 := reworkSnapshotTree(t, root1)
	fake1 := herdrtest.NewCore("one")
	code, out, errOut := runReworkCLI(filepath.Join(factory1, "bin", "factory"), time.UTC, fake1,
		"rework", "--pi-sessions", piBase1, "--claude-projects", clBase1)
	if code != 0 || errOut != "" {
		t.Fatalf("run 1: code=%d stderr=%q stdout=%q", code, errOut, out)
	}
	reworkAssertSnapshotUnchanged(t, "run 1", before1, reworkSnapshotTree(t, root1))
	if len(col.Requests()) != 0 {
		t.Fatalf("collector received %d requests, want 0", len(col.Requests()))
	}
	if len(fake1.Calls()) != 0 {
		t.Fatalf("Herdr received %d calls, want 0: %+v", len(fake1.Calls()), fake1.Calls())
	}

	// Run 2: absent state/telemetry/ stays absent.
	root2 := t.TempDir()
	factory2 := filepath.Join(root2, "round")
	piBase2 := filepath.Join(root2, "pi")
	clBase2 := filepath.Join(root2, "claude")
	costsWriteFile(t, filepath.Join(factory2, "board", "events.jsonl"), reworkEventsFixture())
	costsWriteFile(t, filepath.Join(piBase2, costsEncodePi(factory2), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:40Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":1000,"cost":{"total":0.25}},"content":[]}}`,
	}, "\n")+"\n")

	before2 := reworkSnapshotTree(t, root2)
	fake2 := herdrtest.NewCore("one")
	code, _, errOut = runReworkCLI(filepath.Join(factory2, "bin", "factory"), time.UTC, fake2,
		"rework", "--pi-sessions", piBase2, "--claude-projects", clBase2)
	if code != 0 || errOut != "" {
		t.Fatalf("run 2: code=%d stderr=%q", code, errOut)
	}
	reworkAssertSnapshotUnchanged(t, "run 2", before2, reworkSnapshotTree(t, root2))
	if _, err := os.Stat(filepath.Join(factory2, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry must remain absent, stat err=%v", err)
	}
	if len(col.Requests()) != 0 || len(fake2.Calls()) != 0 {
		t.Fatalf("unexpected collector (%d) or Herdr (%d) calls", len(col.Requests()), len(fake2.Calls()))
	}
}

func TestRework_R1_AC3_NoIncludedSessionsRefusal(t *testing.T) {
	reworkIsolateEnv(t)

	root := t.TempDir()
	factory := filepath.Join(root, "round")
	piBase := filepath.Join(root, "pi")
	clBase := filepath.Join(root, "claude")
	if err := os.MkdirAll(factory, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(factory, "bin", "factory")

	// 1. Empty session folders
	code, out, errOut := runReworkCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"rework", "--pi-sessions", piBase, "--claude-projects", clBase)
	if code != 1 || out != "" {
		t.Fatalf("empty folders: code=%d stdout=%q stderr=%q, want exit 1 empty stdout", code, out, errOut)
	}
	if !strings.Contains(errOut, "no session with a response in:") || strings.Contains(errOut, "since then") {
		t.Fatalf("empty folders stderr mismatch: %q", errOut)
	}
	if !strings.Contains(errOut, piBase) || !strings.Contains(errOut, clBase) {
		t.Fatalf("empty folders stderr must list searched pi and claude folders: %q", errOut)
	}

	// 2. Session file with zero assistant responses
	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(factory), "no-resp.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:00:00Z","message":{"role":"user","content":"hi"}}`,
	}, "\n")+"\n")
	code, out, errOut = runReworkCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"rework", "--pi-sessions", piBase, "--claude-projects", clBase)
	if code != 1 || out != "" || !strings.Contains(errOut, "no session with a response in:") {
		t.Fatalf("zero-response file: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// 3. --since after every response -> includes "since then"
	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(factory), "early.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1"}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:00:00Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":100,"cost":{"total":0.01}},"content":[]}}`,
	}, "\n")+"\n")
	code, out, errOut = runReworkCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"rework", "--pi-sessions", piBase, "--claude-projects", clBase, "--since", "2026-12-13 12:00")
	if code != 1 || out != "" {
		t.Fatalf("since after all: code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "no session with a response since then in:") ||
		!strings.Contains(errOut, piBase) || !strings.Contains(errOut, clBase) {
		t.Fatalf("since after all stderr mismatch: %q", errOut)
	}
}

func TestRework_R1_AC5_CLIMachineZoneAndTZ(t *testing.T) {
	home := reworkIsolateEnv(t)

	root := t.TempDir()
	factory := filepath.Join(root, "round")
	piBase := filepath.Join(root, "pi")
	clBase := filepath.Join(root, "claude")
	costsWriteFile(t, filepath.Join(factory, "board", "events.jsonl"), reworkEventsFixture())

	t2 := time.Date(2026, 12, 13, 10, 5, 0, 0, time.UTC)
	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(factory), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:40Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":100,"output":2000,"cost":{"total":0.25}},"content":[]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:04:50Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:05:00Z","message":{"role":"assistant","model":"m1","usage":{"input":50,"output":1000,"cost":{"total":0.05}},"content":[]}}`,
	}, "\n")+"\n")

	// Part 1: Fresh compiled-binary subprocesses with TZ=UTC vs TZ=Asia/Tokyo (Env.Zone == nil),
	// defeating Go's time.Local sync.Once and verifying against view.MachineZone().
	binPath := filepath.Join(t.TempDir(), "factory")
	build := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if buildOut, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build cmd/factory failed: %v\n%s", err, buildOut)
	}

	machine := view.MachineZone()
	sinceMachine := t2.In(machine).Format("2006-01-02 15:04")

	wantSinceMachine := strings.Join([]string{
		"## By category",
		"",
		"| Category | Responses | Tool calls | Output | Cache written | Cache read | Input | Unknown sessions | Known cost (est.) |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		"| first pass | 0 | 0 | 0.0K | 0.0K | 0.0K | 0.0K | 0 | 0.00 |",
		"| fixes (round 0) | 0 | 0 | 0.0K | 0.0K | 0.0K | 0.0K | 0 | 0.00 |",
		"| fixes (code review) | 1 | 0 | 1.0K | 0.0K | 0.0K | 0.1K | 0 | 0.05 |",
		"| follow-up review | 0 | 0 | 0.0K | 0.0K | 0.0K | 0.0K | 0 | 0.00 |",
		"| Total | 1 | 0 | 1.0K | 0.0K | 0.0K | 0.1K | 0 | 0.05 |",
		"",
		"## By item",
		"",
		"| Item | First pass | Fixes (round 0) | Fixes (code review) | Follow-up review | Round | Unclassified | Mixed | Unknown sessions | Known cost (est.) |",
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |",
		"| X | 0.00 | 0.00 | 0.05 | 0.00 | 0.00 | 0.00 | 0.00 | 0 | 0.05 |",
		"| Total | 0.00 | 0.00 | 0.05 | 0.00 | 0.00 | 0.00 | 0.00 | 0 | 0.05 |",
		"",
		"Coverage: 1/1 included sessions costed (0 unknown: 0 open without cost-state, 0 started before --since).",
		"",
		"Tokens in thousands. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.",
	}, "\n") + "\n"

	runBinary := func(tz string, extra ...string) string {
		t.Helper()
		argv := append([]string{"rework", "--factory", factory, "--pi-sessions", piBase, "--claude-projects", clBase}, extra...)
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

	outAllUTC := runBinary("UTC")
	outAllTokyo := runBinary("Asia/Tokyo")
	if outAllUTC != outAllTokyo {
		t.Fatalf("without --since: TZ=UTC and TZ=Asia/Tokyo differ:\n--- UTC ---\n%s--- Tokyo ---\n%s", outAllUTC, outAllTokyo)
	}

	outSinceUTC := runBinary("UTC", "--since", sinceMachine)
	outSinceTokyo := runBinary("Asia/Tokyo", "--since", sinceMachine)
	if outSinceUTC != outSinceTokyo {
		t.Fatalf("with --since: TZ=UTC and TZ=Asia/Tokyo differ:\n--- UTC ---\n%s--- Tokyo ---\n%s", outSinceUTC, outSinceTokyo)
	}
	if outSinceUTC != wantSinceMachine {
		t.Fatalf("with --since did not match view.MachineZone():\n--- got ---\n%s--- want ---\n%s", outSinceUTC, wantSinceMachine)
	}

	// Part 2: In-process Env.Zone shift (Europe/Rome winter UTC+1 vs UTC).
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		rome = time.FixedZone("CET", 3600)
	}
	exe := filepath.Join(factory, "bin", "factory")

	// "2026-12-13 10:05" in UTC = 10:05Z -> only fixes (0.05) included; fixes opened at 10:04Z before cutoff still classifies a2!
	code, outInUTC, errOut := runReworkCLI(exe, time.UTC, herdrtest.NewCore("one"),
		"rework", "--pi-sessions", piBase, "--claude-projects", clBase, "--since", "2026-12-13 10:05")
	if code != 0 || errOut != "" || outInUTC != wantSinceMachine {
		t.Fatalf("in-process UTC --since 10:05: code=%d stderr=%q\n%s", code, errOut, outInUTC)
	}

	// "2026-12-13 10:05" in Europe/Rome = 09:05Z -> includes BOTH responses (0.30).
	code, outInRome, errOut := runReworkCLI(exe, rome, herdrtest.NewCore("one"),
		"rework", "--pi-sessions", piBase, "--claude-projects", clBase, "--since", "2026-12-13 10:05")
	if code != 0 || errOut != "" {
		t.Fatalf("in-process Rome --since 10:05: code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(outInRome, "| X | 0.25 | 0.00 | 0.05 | 0.00 | 0.00 | 0.00 | 0.00 | 0 | 0.30 |") {
		t.Fatalf("in-process Rome --since 10:05 should include both responses (0.30):\n%s", outInRome)
	}

	// "2026-12-13 11:05" in Europe/Rome = 10:05Z -> matches UTC 10:05 (only fixes 0.05).
	code, outInRome1105, errOut := runReworkCLI(exe, rome, herdrtest.NewCore("one"),
		"rework", "--pi-sessions", piBase, "--claude-projects", clBase, "--since", "2026-12-13 11:05")
	if code != 0 || errOut != "" || outInRome1105 != wantSinceMachine {
		t.Fatalf("in-process Rome --since 11:05 mismatch: code=%d stderr=%q\n%s", code, errOut, outInRome1105)
	}
}

func TestRework_R1_AC6_InvalidSinceExits2(t *testing.T) {
	reworkIsolateEnv(t)
	exe := filepath.Join(t.TempDir(), "bin", "factory")

	for _, bad := range []string{"yesterday", "2026-12-13", "2026-02-30 10:00", ""} {
		code, out, errOut := runReworkCLI(exe, time.UTC, herdrtest.NewCore("one"), "rework", "--since", bad)
		if code != 2 || out != "" {
			t.Errorf("--since %q: code=%d stdout=%q stderr=%q, want exit 2 empty stdout", bad, code, out, errOut)
			continue
		}
		for _, want := range []string{"--since", "YYYY-MM-DD HH:MM", "usage: factory rework"} {
			if !strings.Contains(errOut, want) {
				t.Errorf("--since %q: stderr missing %q: %q", bad, want, errOut)
			}
		}
	}
}

func TestRework_R5_AC1_FactoryFlagOverridesBinaryParent(t *testing.T) {
	reworkIsolateEnv(t)
	root := t.TempDir()
	exeFactory := filepath.Join(root, "exe-factory")
	otherFactory := filepath.Join(root, "other-factory")
	piBase := filepath.Join(root, "pi")
	clBase := filepath.Join(root, "claude")
	for _, d := range []string{exeFactory, otherFactory} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	costsWriteFile(t, filepath.Join(otherFactory, "board", "events.jsonl"), reworkEventsFixture())
	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(otherFactory), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:04:05Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:04:20Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":500,"cost":{"total":0.05}},"content":[]}}`,
	}, "\n")+"\n")
	// Put a decoy session under exeFactory that must NOT be read.
	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(exeFactory), "decoy.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:04:05Z"}`,
		`{"type":"message","id":"a9","timestamp":"2026-12-13T10:04:20Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":500,"cost":{"total":9.99}},"content":[]}}`,
	}, "\n")+"\n")

	code, out, errOut := runReworkCLI(filepath.Join(exeFactory, "bin", "factory"), time.UTC, herdrtest.NewCore("one"),
		"rework", "--factory", otherFactory, "--pi-sessions", piBase, "--claude-projects", clBase)
	if code != 0 || errOut != "" {
		t.Fatalf("code=%d stderr=%q stdout=%q", code, errOut, out)
	}
	if !strings.Contains(out, "| X | 0.00 | 0.00 | 0.05 | 0.00 | 0.00 | 0.00 | 0.00 | 0 | 0.05 |") {
		t.Fatalf("expected otherFactory X fixes 0.05:\n%s", out)
	}
	if strings.Contains(out, "9.99") {
		t.Fatalf("unexpectedly read exeFactory session:\n%s", out)
	}

	// Also verify --cwd overrides --factory and reads cwdTarget's sessions and board/events.jsonl (R1.AC1).
	cwdTarget := filepath.Join(root, "cwd-target")
	costsWriteFile(t, filepath.Join(cwdTarget, "board", "events.jsonl"), reworkEventsFixture())
	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(cwdTarget), "p-cwd.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:40Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":700,"cost":{"total":0.17}},"content":[]}}`,
	}, "\n")+"\n")

	code, outCwd, errOut := runReworkCLI(filepath.Join(exeFactory, "bin", "factory"), time.UTC, herdrtest.NewCore("one"),
		"rework", "--factory", otherFactory, "--cwd", cwdTarget, "--pi-sessions", piBase, "--claude-projects", clBase)
	if code != 0 || errOut != "" {
		t.Fatalf("--cwd run: code=%d stderr=%q stdout=%q", code, errOut, outCwd)
	}
	if !strings.Contains(outCwd, "| X | 0.17 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0 | 0.17 |") {
		t.Fatalf("--cwd did not override --factory (expected X first pass 0.17):\n%s", outCwd)
	}
	if strings.Contains(outCwd, "0.05") || strings.Contains(outCwd, "9.99") {
		t.Fatalf("--cwd unexpectedly read --factory or exeFactory sessions:\n%s", outCwd)
	}
}

func TestRework_R5_AC2_HelpFlagsWithoutReadingDisk(t *testing.T) {
	reworkIsolateEnv(t)
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	exe := filepath.Join(missing, "bin", "factory")

	for _, flagArg := range []string{"--help", "-h"} {
		code, out, errOut := runReworkCLI(exe, time.UTC, herdrtest.NewCore("one"), "rework", flagArg)
		if code != 0 || errOut != "" {
			t.Fatalf("rework %s: code=%d stderr=%q stdout=%q", flagArg, code, errOut, out)
		}
		if !strings.HasPrefix(out, "usage: factory rework") {
			t.Fatalf("rework %s: stdout does not start with 'usage: factory rework':\n%s", flagArg, out)
		}
		for _, opt := range []string{"--since", "--cwd", "--pi-sessions", "--claude-projects", "--factory"} {
			if !strings.Contains(out, opt) {
				t.Fatalf("rework %s: help missing option %q:\n%s", flagArg, opt, out)
			}
		}
	}
}

func TestRework_R5_AC3_WrongCallsExit2(t *testing.T) {
	reworkIsolateEnv(t)
	exe := filepath.Join(t.TempDir(), "bin", "factory")

	cases := []struct {
		name    string
		argv    []string
		wantErr string
	}{
		{name: "unknown_option", argv: []string{"rework", "--json"}, wantErr: "-json"},
		{name: "missing_since_value", argv: []string{"rework", "--since"}, wantErr: "-since"},
		{name: "empty_cwd", argv: []string{"rework", "--cwd", ""}, wantErr: "--cwd"},
		{name: "empty_pi_sessions", argv: []string{"rework", "--pi-sessions", ""}, wantErr: "--pi-sessions"},
		{name: "empty_claude_projects", argv: []string{"rework", "--claude-projects", ""}, wantErr: "--claude-projects"},
		{name: "positional_arg", argv: []string{"rework", "extra"}, wantErr: "extra"},
	}

	for _, tc := range cases {
		code, out, errOut := runReworkCLI(exe, time.UTC, herdrtest.NewCore("one"), tc.argv...)
		if code != 2 || out != "" {
			t.Errorf("%s: code=%d stdout=%q stderr=%q, want exit 2 empty stdout", tc.name, code, out, errOut)
			continue
		}
		if !strings.Contains(errOut, "usage: factory rework") {
			t.Errorf("%s: stderr missing usage: %q", tc.name, errOut)
		}
		firstLine, _, _ := strings.Cut(errOut, "\n")
		if !strings.Contains(firstLine, tc.wantErr) {
			t.Errorf("%s: error line %q missing %q (full stderr: %q)", tc.name, firstLine, tc.wantErr, errOut)
		}
	}
}

func TestRework_R5_AC4_RegistrationAndRoleHelp(t *testing.T) {
	top := runHelpArgs(t, "--help")
	if !strings.Contains(top, "  rework ") {
		t.Fatalf("factory --help missing rework:\n%s", top)
	}

	f := newFixture(t)
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester", "assistant"} {
		names, _, example := listed(t, f, role)
		if !contains(names, "rework") {
			t.Fatalf("factory help %s missing rework: %v", role, names)
		}
		ex := example["rework"]
		if !strings.HasPrefix(ex, "factory rework") {
			t.Fatalf("factory help %s has bad rework example %q", role, ex)
		}
		toks := append(words(ex)[1:], "--help")
		_ = runHelpArgs(t, toks...)
	}

	check060Contract(t)
}

func TestRework_R5_AC5_AnyoneAccessNoHerdrCalls(t *testing.T) {
	reworkIsolateEnv(t)

	f := newFixture(t)
	piBase := filepath.Join(t.TempDir(), "pi")
	clBase := filepath.Join(t.TempDir(), "claude")
	costsWriteFile(t, filepath.Join(f.dir, "board", "events.jsonl"), reworkEventsFixture())
	costsWriteFile(t, filepath.Join(piBase, costsEncodePi(f.dir), "p1.jsonl"), strings.Join([]string{
		`{"type":"session_info","name":"impl1","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:40Z","message":{"role":"user","content":"Item X: impl"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"m1","usage":{"input":10,"output":1000,"cost":{"total":0.25}},"content":[]}}`,
	}, "\n")+"\n")

	panes := []struct {
		label string
		pane  string
		unset bool
	}{
		{label: "agent-pane", pane: pImpl},
		{label: "foreign-pane", pane: "w9:p9"},
		{label: "unset-pane", unset: true},
	}

	var firstOut string
	for _, tc := range panes {
		f.callerAt(tc.pane)
		if tc.unset {
			if err := os.Unsetenv("HC_TERMINAL_ID"); err != nil {
				t.Fatal(err)
			}
		}
		fake := herdrtest.NewCore("one")
		code, out, errOut := runReworkCLI(filepath.Join(f.dir, "bin", "factory"), time.UTC, fake,
			"rework", "--pi-sessions", piBase, "--claude-projects", clBase)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: code=%d stderr=%q stdout=%q", tc.label, code, errOut, out)
		}
		if len(fake.Calls()) != 0 {
			t.Fatalf("%s: expected 0 Herdr calls, got %d: %+v", tc.label, len(fake.Calls()), fake.Calls())
		}
		if firstOut == "" {
			firstOut = out
		} else if out != firstOut {
			t.Fatalf("%s output differed from first caller:\n--- first ---\n%s--- %s ---\n%s", tc.label, firstOut, tc.label, out)
		}
	}
}

func parseReworkSectionRows(t *testing.T, out, heading string) map[string][]string {
	t.Helper()
	idx := strings.Index(out, heading+"\n")
	if idx < 0 {
		t.Fatalf("heading %q not found in:\n%s", heading, out)
	}
	section := out[idx+len(heading)+1:]
	if next := strings.Index(section, "\n## "); next >= 0 {
		section = section[:next]
	}
	rows := make(map[string][]string)
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		parts := strings.Split(strings.Trim(line, "|"), "|")
		if len(parts) < 3 {
			continue
		}
		cells := make([]string, len(parts))
		for i, p := range parts {
			cells[i] = strings.TrimSpace(p)
		}
		if cells[0] == "Category" || cells[0] == "Item" || cells[0] == "---" {
			continue
		}
		rows[cells[0]] = cells
	}
	return rows
}

func TestRework_E2E_VerifyFactory(t *testing.T) {
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	verifyScript := filepath.Join(repoRoot, ".agents", "skills", "verify-factory", "scripts", "verify-factory.sh")
	if _, err := os.Stat(verifyScript); err != nil {
		t.Fatalf("verify-factory.sh missing at %s: %v", verifyScript, err)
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

	runVerify := func(env []string, args ...string) (string, string, error) {
		cmd := exec.Command("bash", append([]string{verifyScript}, args...)...)
		cmd.Env = env
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		err := cmd.Run()
		return outBuf.String(), errBuf.String(), err
	}

	baseEnv := filterEnv(os.Environ(), map[string]string{
		"NO_PROXY": "127.0.0.1",
	}, []string{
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

	cleaned := false
	t.Cleanup(func() {
		if !cleaned {
			_, _, _ = runVerify(baseEnv, "cleanup", "--scratch", scratch, "--evidence", evidence)
		}
	})

	// Step 1: launch & doctor via verify-factory.sh preserving host GOCACHE/GOPATH.
	if out, errOut, err := runVerify(baseEnv, "launch", "--worktree", repoRoot, "--scratch", scratch, "--prefix", "vfr10"); err != nil {
		t.Fatalf("verify-factory launch failed: %v\nstdout=%s\nstderr=%s", err, out, errOut)
	}
	docOut, docErr, err := runVerify(baseEnv, "doctor", "--scratch", scratch)
	if err != nil || !strings.Contains(docOut, "doctor=OK") {
		t.Fatalf("verify-factory doctor failed: err=%v\nstdout=%s\nstderr=%s", err, docOut, docErr)
	}

	roundDir := filepath.Join(scratch, "round")
	realRound, err := filepath.EvalSymlinks(roundDir)
	if err != nil {
		realRound = roundDir
	}

	// Step 2: Seed valid synthetic board/events.jsonl and pre-existing cursors.json.
	eventsJSONL := strings.Join([]string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"vfr10","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"vfr10-orchestrator","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"feat-x","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"vfr10-orchestrator","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"feat-y","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/y","branch":"y","base":"main"}]},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:00:03.000Z","actor":"vfr10-orchestrator","type":"item.added","item":"Z","ref":null,"data":{"title":"Item Z","kind":"feature","feature":"feat-z","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/z","branch":"z","base":"main"}]},"text":""}`,
		// X: implementation -> step.done -> review round 1 (finding 1.1) -> fixes (phase collapses to implementation) -> step.done
		`{"seq":5,"at":"2026-12-13T10:01:00.000Z","actor":"vfr10-orchestrator","type":"item.assigned","item":"X","ref":null,"data":{"to":"vfr10-implementer","step":"implementation"},"text":""}`,
		`{"seq":6,"at":"2026-12-13T10:03:00.000Z","actor":"vfr10-implementer","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"repo":"111aaaa"}},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:03:10.000Z","actor":"vfr10-orchestrator","type":"item.assigned","item":"X","ref":null,"data":{"to":"vfr10-reviewer","step":"review","on":"code"},"text":""}`,
		`{"seq":8,"at":"2026-12-13T10:03:30.000Z","actor":"vfr10-reviewer","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"repo":"111aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"vfr10-implementer","place":"a.go:1","title":"fix bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":9,"at":"2026-12-13T10:04:00.000Z","actor":"vfr10-orchestrator","type":"item.assigned","item":"X","ref":null,"data":{"to":"vfr10-implementer","step":"fixes"},"text":""}`,
		`{"seq":10,"at":"2026-12-13T10:05:10.000Z","actor":"vfr10-implementer","type":"step.done","item":"X","ref":null,"data":{"step":"fixes","commits":{"repo":"111bbbb"}},"text":""}`,
		// Y: implementation -> step.done -> clean review round 1 -> clean delta (round 2, delta: true, no preceding fixes)
		`{"seq":11,"at":"2026-12-13T10:05:30.000Z","actor":"vfr10-orchestrator","type":"item.assigned","item":"Y","ref":null,"data":{"to":"vfr10-implementer","step":"implementation"},"text":""}`,
		`{"seq":12,"at":"2026-12-13T10:06:30.000Z","actor":"vfr10-implementer","type":"step.done","item":"Y","ref":null,"data":{"step":"implementation","commits":{"repo":"222aaaa"}},"text":""}`,
		`{"seq":13,"at":"2026-12-13T10:06:40.000Z","actor":"vfr10-orchestrator","type":"item.assigned","item":"Y","ref":null,"data":{"to":"vfr10-reviewer","step":"review","on":"code"},"text":""}`,
		`{"seq":14,"at":"2026-12-13T10:07:00.000Z","actor":"vfr10-reviewer","type":"review.round","item":"Y","ref":null,"data":{"round":1,"on":"code","commits":{"repo":"222aaaa"},"findings":[],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
		`{"seq":15,"at":"2026-12-13T10:07:10.000Z","actor":"vfr10-orchestrator","type":"item.assigned","item":"Y","ref":null,"data":{"to":"vfr10-reviewer","step":"delta","on":"code"},"text":""}`,
		`{"seq":16,"at":"2026-12-13T10:07:40.000Z","actor":"vfr10-reviewer","type":"review.round","item":"Y","ref":null,"data":{"round":2,"delta":true,"on":"code","commits":{"repo":"222bbbb"},"findings":[],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
		// Z: design -> step.done -> round0 (finding 0.1) -> fixes (phase collapses to spec) -> step.done -> follow-up round0 closing 0.1
		`{"seq":17,"at":"2026-12-13T10:08:00.000Z","actor":"vfr10-orchestrator","type":"item.assigned","item":"Z","ref":null,"data":{"to":"vfr10-spec","step":"design"},"text":""}`,
		`{"seq":18,"at":"2026-12-13T10:09:00.000Z","actor":"vfr10-spec","type":"step.done","item":"Z","ref":null,"data":{"step":"design"},"text":""}`,
		`{"seq":19,"at":"2026-12-13T10:09:10.000Z","actor":"vfr10-orchestrator","type":"item.assigned","item":"Z","ref":null,"data":{"to":"vfr10-reviewer","step":"round0","on":"design"},"text":""}`,
		`{"seq":20,"at":"2026-12-13T10:09:30.000Z","actor":"vfr10-reviewer","type":"review.round","item":"Z","ref":null,"data":{"round":0,"on":"design","commits":{"repo":"333aaaa"},"findings":[{"id":"0.1","severity":"major","owner":"vfr10-spec","place":"design.md:1","title":"gap"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
		`{"seq":21,"at":"2026-12-13T10:10:00.000Z","actor":"vfr10-orchestrator","type":"item.assigned","item":"Z","ref":null,"data":{"to":"vfr10-spec","step":"fixes"},"text":""}`,
		`{"seq":22,"at":"2026-12-13T10:11:00.000Z","actor":"vfr10-spec","type":"step.done","item":"Z","ref":null,"data":{"step":"fixes"},"text":""}`,
		`{"seq":23,"at":"2026-12-13T10:11:10.000Z","actor":"vfr10-orchestrator","type":"item.assigned","item":"Z","ref":null,"data":{"to":"vfr10-reviewer","step":"round0","on":"design"},"text":""}`,
		`{"seq":24,"at":"2026-12-13T10:11:40.000Z","actor":"vfr10-reviewer","type":"review.round","item":"Z","ref":null,"data":{"round":0,"on":"design","commits":{"repo":"333bbbb"},"findings":[],"closes":["0.1"],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}},"text":""}`,
	}, "\n") + "\n"
	costsWriteFile(t, filepath.Join(roundDir, "board", "events.jsonl"), eventsJSONL)
	costsWriteFile(t, filepath.Join(roundDir, "state", "telemetry", "cursors.json"), `{"version":1,"files":{"seed.jsonl":{"offset":128}}}`+"\n")

	if out, errOut, err := runVerify(baseEnv, "exec", "--scratch", scratch, "--", "bin/factory", "log", "verify"); err != nil {
		t.Fatalf("bin/factory log verify failed: %v\nstdout=%s\nstderr=%s", err, out, errOut)
	}

	// Step 3: Place synthetic pi and Claude Code sessions under resolved round paths (macOS /var -> /private/var safe).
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

	// pi (vfr10-implementer): 0.25 X first implementation, 0.05 X fixes (code review), 0.16 Y implementation.
	costsWriteFile(t, filepath.Join(piDir, "pi-impl.jsonl"), strings.Join([]string{
		`{"type":"session","id":"pi-impl","timestamp":"2026-12-13T10:01:10Z"}`,
		`{"type":"session_info","name":"vfr10-implementer","timestamp":"2026-12-13T10:01:10Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:30Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"pi-m1","usage":{"input":100,"output":2000,"cost":{"total":0.25}},"content":[{"type":"toolCall","id":"t1","name":"bash"}]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:04:30Z","message":{"role":"assistant","model":"pi-m1","usage":{"input":50,"output":1000,"cost":{"total":0.05}},"content":[]}}`,
		`{"type":"message","id":"u3","timestamp":"2026-12-13T10:05:40Z","message":{"role":"user","content":"Item Y: implement"}}`,
		`{"type":"message","id":"a3","timestamp":"2026-12-13T10:06:00Z","message":{"role":"assistant","model":"pi-m1","usage":{"input":80,"output":1200,"cost":{"total":0.16}},"content":[]}}`,
	}, "\n")+"\n")

	// pi (vfr10-reviewer): 0.04 Y clean delta (first pass), 0.02 Z follow-up round0.
	costsWriteFile(t, filepath.Join(piDir, "pi-rev.jsonl"), strings.Join([]string{
		`{"type":"session","id":"pi-rev","timestamp":"2026-12-13T10:07:12Z"}`,
		`{"type":"session_info","name":"vfr10-reviewer","timestamp":"2026-12-13T10:07:12Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:07:15Z","message":{"role":"user","content":"Item Y: delta review"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:07:25Z","message":{"role":"assistant","model":"pi-m1","usage":{"input":40,"output":600,"cost":{"total":0.04}},"content":[]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:11:15Z","message":{"role":"user","content":"Item Z: follow-up round0"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:11:25Z","message":{"role":"assistant","model":"pi-m1","usage":{"input":30,"output":400,"cost":{"total":0.02}},"content":[]}}`,
	}, "\n")+"\n")

	// pi (vfr10-spec): 0.10 Z design (first pass), 0.03 Z fixes (round 0).
	costsWriteFile(t, filepath.Join(piDir, "pi-spec.jsonl"), strings.Join([]string{
		`{"type":"session","id":"pi-spec","timestamp":"2026-12-13T10:08:10Z"}`,
		`{"type":"session_info","name":"vfr10-spec","timestamp":"2026-12-13T10:08:10Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:08:20Z","message":{"role":"user","content":"Item Z: design"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:08:30Z","message":{"role":"assistant","model":"pi-m1","usage":{"input":60,"output":1000,"cost":{"total":0.10}},"content":[]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:10:10Z","message":{"role":"user","content":"Item Z: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:10:30Z","message":{"role":"assistant","model":"pi-m1","usage":{"input":20,"output":500,"cost":{"total":0.03}},"content":[]}}`,
	}, "\n")+"\n")

	// pi (vfr10-orchestrator): 0.04 pure round during X fixes window (before any Item Z: prompt) + 0.01 Z wrong-holder during Z fixes -> (unclassified).
	costsWriteFile(t, filepath.Join(piDir, "pi-orch.jsonl"), strings.Join([]string{
		`{"type":"session","id":"pi-orch","timestamp":"2026-12-13T10:04:15Z"}`,
		`{"type":"session_info","name":"vfr10-orchestrator","timestamp":"2026-12-13T10:04:15Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:04:18Z","message":{"role":"user","content":"check round queue"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:04:20Z","message":{"role":"assistant","model":"pi-m1","usage":{"input":20,"output":300,"cost":{"total":0.04}},"content":[]}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:10:20Z","message":{"role":"user","content":"Item Z: check status"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:10:25Z","message":{"role":"assistant","model":"pi-m1","usage":{"input":10,"output":200,"cost":{"total":0.01}},"content":[]}}`,
	}, "\n")+"\n")

	// Closed mixed Claude Code session (vfr10-implementer): 1.25 across X (implementation) and Y (implementation).
	costsWriteFile(t, filepath.Join(claudeDir, "cl-mixed.jsonl"), strings.Join([]string{
		`{"type":"user","sessionId":"cl-mixed","agentName":"vfr10-implementer","timestamp":"2026-12-13T10:02:10Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"assistant","sessionId":"cl-mixed","agentName":"vfr10-implementer","timestamp":"2026-12-13T10:02:20Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":3000},"content":[{"type":"text","text":"x"}]}}`,
		`{"type":"user","sessionId":"cl-mixed","agentName":"vfr10-implementer","timestamp":"2026-12-13T10:06:05Z","message":{"role":"user","content":"Item Y: implement"}}`,
		`{"type":"assistant","sessionId":"cl-mixed","agentName":"vfr10-implementer","timestamp":"2026-12-13T10:06:10Z","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":100,"output_tokens":3000},"content":[{"type":"text","text":"y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n")+"\n")

	// Snapshot round, session files, and fake Core calls log before running offline commands.
	roundSnapBefore := reworkSnapshotTree(t, roundDir)
	homeSnapBefore := reworkSnapshotTree(t, synthHome)
	claudeSnapBefore := reworkSnapshotTree(t, synthClaude)
	herdrLogPath := filepath.Join(scratch, "fake-core", "calls.jsonl")
	herdrLogBefore, _ := os.ReadFile(herdrLogPath)

	offlineEnv := filterEnv(baseEnv, map[string]string{
		"HOME":              synthHome,
		"CLAUDE_CONFIG_DIR": synthClaude,
	}, nil)

	// Step 4: Run offline rework, costs --by item, and costs; save evidence; assert exact reconciliation.
	reworkOut, reworkErr, err := runVerify(offlineEnv, "exec", "--scratch", scratch, "--", "bin/factory", "rework")
	if err != nil || reworkErr != "" {
		t.Fatalf("bin/factory rework failed: err=%v\nstderr=%q\nstdout=%s", err, reworkErr, reworkOut)
	}
	costsByItemOut, costsByItemErr, err := runVerify(offlineEnv, "exec", "--scratch", scratch, "--", "bin/factory", "costs", "--by", "item")
	if err != nil || costsByItemErr != "" {
		t.Fatalf("bin/factory costs --by item failed: err=%v\nstderr=%q\nstdout=%s", err, costsByItemErr, costsByItemOut)
	}
	costsDefaultOut, costsDefaultErr, err := runVerify(offlineEnv, "exec", "--scratch", scratch, "--", "bin/factory", "costs")
	if err != nil || costsDefaultErr != "" {
		t.Fatalf("bin/factory costs failed: err=%v\nstderr=%q\nstdout=%s", err, costsDefaultErr, costsDefaultOut)
	}

	// Verify ## By item exact cells (X: 0.25 first pass + 0.05 fixes = 0.30, never 0.35; Y: 0.20; Z: 0.16; (round): 0.04; (mixed): 1.25; Total: 1.95).
	itemRows := parseReworkSectionRows(t, reworkOut, "## By item")
	wantItems := map[string][]string{
		"X":       {"X", "0.25", "0.00", "0.05", "0.00", "0.00", "0.00", "0.00", "0", "0.30"},
		"Y":       {"Y", "0.20", "0.00", "0.00", "0.00", "0.00", "0.00", "0.00", "0", "0.20"},
		"Z":       {"Z", "0.10", "0.03", "0.00", "0.02", "0.00", "0.01", "0.00", "0", "0.16"},
		"(round)": {"(round)", "0.00", "0.00", "0.00", "0.00", "0.04", "0.00", "0.00", "0", "0.04"},
		"(mixed)": {"(mixed)", "1.25", "0.00", "0.00", "0.00", "0.00", "0.00", "0.00", "0", "1.25"},
		"Total":   {"Total", "1.80", "0.03", "0.05", "0.02", "0.04", "0.01", "0.00", "0", "1.95"},
	}
	if !reflect.DeepEqual(itemRows, wantItems) {
		t.Fatalf("## By item mismatch:\ngot:  %v\nwant: %v\nfull output:\n%s", itemRows, wantItems, reworkOut)
	}

	// Verify ## By category exact costs.
	catRows := parseReworkSectionRows(t, reworkOut, "## By category")
	wantCatCosts := map[string]string{
		"first pass":          "1.80",
		"fixes (round 0)":     "0.03",
		"fixes (code review)": "0.05",
		"follow-up review":    "0.02",
		"(round)":             "0.04",
		"(unclassified)":      "0.01",
		"Total":               "1.95",
	}
	if len(catRows) != len(wantCatCosts) {
		t.Fatalf("## By category row count = %d, want %d:\n%s", len(catRows), len(wantCatCosts), reworkOut)
	}
	for label, wantCost := range wantCatCosts {
		cells, ok := catRows[label]
		if !ok || len(cells) != 9 || cells[8] != wantCost {
			t.Fatalf("## By category row %q = %v, want cost %q\n%s", label, cells, wantCost, reworkOut)
		}
	}

	// Reconcile every item row's Unknown sessions and Known cost (est.) verbatim with bin/factory costs --by item.
	costsItemRows := parseReworkSectionRows(t, costsByItemOut, "## By item")
	if len(costsItemRows) != len(itemRows) {
		t.Fatalf("costs --by item row count %d != rework %d", len(costsItemRows), len(itemRows))
	}
	for label, rCells := range itemRows {
		cCells, ok := costsItemRows[label]
		if !ok || len(cCells) != 9 {
			t.Fatalf("costs --by item missing row %q: %v", label, costsItemRows)
		}
		if cCells[7] != rCells[8] || cCells[8] != rCells[9] {
			t.Fatalf("row %q diverges between rework (%s/%s) and costs --by item (%s/%s)",
				label, rCells[8], rCells[9], cCells[7], cCells[8])
		}
	}

	// Reconcile Total verbatim with default bin/factory costs, and verify reworkOut with the math/big.Rat oracle.
	if got := parseCostsTotalCell(t, costsDefaultOut); got != "1.95" {
		t.Fatalf("default bin/factory costs Total = %q, want \"1.95\"\n%s", got, costsDefaultOut)
	}
	assertReworkCLIRoundingOracle(t, "e2e-verify-factory", reworkOut)
	if strings.Contains(reworkOut, "Rounding difference") {
		t.Fatalf("e2e-verify-factory reworkOut expected zero rounding notes:\n%s", reworkOut)
	}

	// Verify cursors.json, board/events.jsonl, round dir, and session files stayed byte- and mtime-identical, and 0 Herdr calls.
	reworkAssertSnapshotUnchanged(t, "roundDir", roundSnapBefore, reworkSnapshotTree(t, roundDir))
	reworkAssertSnapshotUnchanged(t, "synthHome", homeSnapBefore, reworkSnapshotTree(t, synthHome))
	reworkAssertSnapshotUnchanged(t, "synthClaude", claudeSnapBefore, reworkSnapshotTree(t, synthClaude))
	herdrLogAfter, _ := os.ReadFile(herdrLogPath)
	if !bytes.Equal(herdrLogBefore, herdrLogAfter) {
		t.Fatalf("fake Core/calls.log changed during offline rework/costs:\nbefore=%q\nafter=%q", herdrLogBefore, herdrLogAfter)
	}

	// Save outputs to <evidence> and run Step 5 cleanup.
	evRework := filepath.Join(evidence, "rework.md")
	evCostsByItem := filepath.Join(evidence, "costs-by-item.md")
	evCostsDefault := filepath.Join(evidence, "costs-default.md")
	if err := os.WriteFile(evRework, []byte(reworkOut), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(evCostsByItem, []byte(costsByItemOut), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(evCostsDefault, []byte(costsDefaultOut), 0o644); err != nil {
		t.Fatal(err)
	}

	if cleanOut, cleanErr, err := runVerify(baseEnv, "cleanup", "--scratch", scratch, "--evidence", evidence); err != nil {
		t.Fatalf("verify-factory cleanup failed: %v\nstdout=%s\nstderr=%s", err, cleanOut, cleanErr)
	}
	cleaned = true

	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Fatalf("scratch directory still exists after cleanup: %v", err)
	}
	for _, ev := range []string{evRework, evCostsByItem, evCostsDefault} {
		data, err := os.ReadFile(ev)
		if err != nil || !strings.Contains(string(data), "1.95") {
			t.Fatalf("evidence %s not preserved after cleanup: err=%v", ev, err)
		}
	}
}

// reworkOracleParseCell parses one rendered Markdown cell with math/big.Rat,
// completely independent of internal/costs/rounding.go.
func reworkOracleParseCell(raw string) (val *big.Rat, prec int, suffix string, ok bool) {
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

func reworkOracleSplitRow(line string) []string {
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

func reworkOracleDiff(totalCell string, compCells []string) (string, bool) {
	totRat, prec, suffix, totOK := reworkOracleParseCell(totalCell)
	if !totOK {
		return "", false
	}
	sum := new(big.Rat)
	known := 0
	for _, c := range compCells {
		r, _, rSuffix, ok := reworkOracleParseCell(c)
		if !ok {
			continue
		}
		if rSuffix != suffix {
			return "", false
		}
		sum.Add(sum, r)
		known++
	}
	if known == 0 {
		return "", false
	}
	diff := new(big.Rat).Sub(totRat, sum)
	if diff.Sign() == 0 {
		return "", false
	}
	sign := "+"
	absDiff := new(big.Rat).Set(diff)
	if diff.Sign() < 0 {
		sign = "-"
		absDiff.Neg(absDiff)
	}
	return fmt.Sprintf("%s%s%s", sign, absDiff.FloatString(prec), suffix), true
}

// assertReworkCLIRoundingOracle parses rendered `factory rework` stdout directly,
// independently computes every non-zero rounding difference via math/big.Rat on
// ## By category (vertical cols {3,4,5,6,8}) and ## By item (horizontal rows {1..7}
// vs col 9 including Total, plus vertical cols {1..7,9}), and verifies every printed
// outside-the-table rounding note verbatim (or its absence when all diffs are zero).
func assertReworkCLIRoundingOracle(t *testing.T, label, stdout string) {
	t.Helper()

	type sec struct {
		heading string
		lines   []string
	}
	var sections []sec
	var cur *sec
	for _, line := range strings.Split(stdout, "\n") {
		if line == "## By category" || line == "## By item" {
			sections = append(sections, sec{heading: line})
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
	if len(sections) != 2 || sections[0].heading != "## By category" || sections[1].heading != "## By item" {
		t.Fatalf("%s: expected ## By category and ## By item sections, got %d:\n%s", label, len(sections), stdout)
	}

	formatAxis := func(singular, plural string, entries []string) string {
		if len(entries) == 0 {
			return ""
		}
		if len(entries) == 1 {
			return singular + " " + entries[0]
		}
		return plural + " " + strings.Join(entries, ", ")
	}

	for _, s := range sections {
		var headers []string
		var dataRows [][]string
		var totalRow []string
		var notes []string

		tableIdx := 0
		for _, line := range s.lines {
			if strings.HasPrefix(line, "| ") {
				cells := reworkOracleSplitRow(line)
				switch tableIdx {
				case 0:
					headers = cells
				case 1:
				default:
					if len(cells) > 0 && cells[0] == "Total" {
						totalRow = cells
					} else {
						if strings.Contains(strings.ToLower(line), "rounding") {
							t.Fatalf("%s %s: unexpected rounding row inside table: %q", label, s.heading, line)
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
			if strings.HasPrefix(trimmed, "Note:") && strings.Contains(strings.ToLower(trimmed), "rounding") {
				t.Fatalf("%s %s: rounding note must not start with Note:: %q", label, s.heading, trimmed)
			}
		}

		var wantRows, wantCols []string
		if s.heading == "## By category" {
			if len(headers) != 9 || len(totalRow) != 9 {
				t.Fatalf("%s %s: malformed 9-col table\n%s", label, s.heading, stdout)
			}
			for _, col := range []int{3, 4, 5, 6, 8} {
				comps := make([]string, 0, len(dataRows))
				for _, r := range dataRows {
					comps = append(comps, r[col])
				}
				if diff, ok := reworkOracleDiff(totalRow[col], comps); ok {
					wantCols = append(wantCols, headers[col]+" "+diff)
				}
			}
		} else {
			if len(headers) != 10 || len(totalRow) != 10 {
				t.Fatalf("%s %s: malformed 10-col table\n%s", label, s.heading, stdout)
			}
			checkRow := func(r []string) {
				comps := make([]string, 0, 7)
				for _, col := range []int{1, 2, 3, 4, 5, 6, 7} {
					comps = append(comps, r[col])
				}
				if diff, ok := reworkOracleDiff(r[9], comps); ok {
					wantRows = append(wantRows, r[0]+" "+diff)
				}
			}
			for _, r := range dataRows {
				checkRow(r)
			}
			checkRow(totalRow)
			for _, col := range []int{1, 2, 3, 4, 5, 6, 7, 9} {
				comps := make([]string, 0, len(dataRows))
				for _, r := range dataRows {
					comps = append(comps, r[col])
				}
				if diff, ok := reworkOracleDiff(totalRow[col], comps); ok {
					wantCols = append(wantCols, headers[col]+" "+diff)
				}
			}
		}

		var axes []string
		if a := formatAxis("row", "rows", wantRows); a != "" {
			axes = append(axes, a)
		}
		if a := formatAxis("column", "columns", wantCols); a != "" {
			axes = append(axes, a)
		}

		if len(axes) == 0 {
			if len(notes) != 0 {
				t.Fatalf("%s %s: expected zero rounding notes, got %v\n%s", label, s.heading, notes, stdout)
			}
			continue
		}
		wantNote := fmt.Sprintf(
			"Rounding difference in %s (displayed total minus sum of displayed known values): %s.",
			s.heading, strings.Join(axes, "; "),
		)
		if len(notes) != 1 || notes[0] != wantNote {
			t.Fatalf("%s %s: rounding note mismatch:\ngot:  %v\nwant: [%s]\nfull stdout:\n%s",
				label, s.heading, notes, wantNote, stdout)
		}
		if !strings.Contains(stdout, "|\n\n"+wantNote+"\n\n") {
			t.Fatalf("%s %s: rounding note missing blank-line separation:\nwant: %q\nfull stdout:\n%s",
				label, s.heading, wantNote, stdout)
		}
	}
}

func assertReworkMatchesCostsByItem(t *testing.T, label, reworkOut, costsByItemOut string) {
	t.Helper()
	rRows := parseReworkSectionRows(t, reworkOut, "## By item")
	cRows := parseReworkSectionRows(t, costsByItemOut, "## By item")
	if len(rRows) != len(cRows) {
		t.Fatalf("%s: item row count mismatch: rework=%d costs=%d\nrework:\n%s\ncosts:\n%s",
			label, len(rRows), len(cRows), reworkOut, costsByItemOut)
	}
	for k, rCells := range rRows {
		cCells, ok := cRows[k]
		if !ok || len(cCells) != 9 || len(rCells) != 10 {
			t.Fatalf("%s: missing or malformed row %q: rework=%v costs=%v", label, k, rCells, cCells)
		}
		if rCells[8] != cCells[7] || rCells[9] != cCells[8] {
			t.Fatalf("%s: row %q diverges between rework (%s/%s) and costs --by item (%s/%s)",
				label, k, rCells[8], rCells[9], cCells[7], cCells[8])
		}
	}
}

type reworkSHAMtimeSnap struct {
	sum   [32]byte
	mtime time.Time
}

func reworkSnapshotSHAMtime(t *testing.T, root string) map[string]reworkSHAMtimeSnap {
	t.Helper()
	out := map[string]reworkSHAMtimeSnap{}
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
		out[rel] = reworkSHAMtimeSnap{sum: sha256.Sum256(data), mtime: info.ModTime()}
		return nil
	})
	if err != nil {
		t.Fatalf("reworkSnapshotSHAMtime(%s): %v", root, err)
	}
	return out
}

func TestRework_R4_AC5_CLIRoundingOracleAndReconciliation(t *testing.T) {
	binPath := filepath.Join(t.TempDir(), "factory")
	buildCmd := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/factory failed: %v\n%s", err, out)
	}

	col := telemetrytest.NewCollector(t)

	// Recording fake herdr on PATH to verify zero external Herdr calls from compiled binary.
	fakeBinDir := t.TempDir()
	herdrLog := filepath.Join(fakeBinDir, "herdr-calls.log")
	fakeHerdr := filepath.Join(fakeBinDir, "hc")
	costsWriteFile(t, fakeHerdr, "#!/bin/sh\necho \"$@\" >> \""+herdrLog+"\"\nexit 0\n")
	if err := os.Chmod(fakeHerdr, 0o755); err != nil {
		t.Fatal(err)
	}

	runBin := func(t *testing.T, home, factory string, args ...string) string {
		t.Helper()
		pathEnv := fakeBinDir + string(os.PathListSeparator) + os.Getenv("PATH")
		env := filterEnv(os.Environ(), map[string]string{
			"HOME":                        home,
			"PATH":                        pathEnv,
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
		cmd := exec.Command(binPath, args...)
		cmd.Env = env
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("bin/factory %v failed: %v\nstderr:\n%s\nstdout:\n%s", args, err, stderr.String(), stdout.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("bin/factory %v unexpected stderr: %q", args, stderr.String())
		}
		return stdout.String()
	}

	teamTSV := strings.Join([]string{
		"# name\trole\tcli\tmodel",
		"orch\torchestrator\tpi\tpi-m1",
		"impl1\timplementer\tpi\tpi-m1",
		"rev1\treviewer\tclaude\tclaude-opus",
	}, "\n") + "\n"

	makeWS := func(t *testing.T, events string) (root, home, factory, piDir, claudeDir string) {
		t.Helper()
		root = t.TempDir()
		home = filepath.Join(root, "home")
		factory = filepath.Join(root, "factory")
		costsWriteFile(t, filepath.Join(factory, "board", "events.jsonl"), events)
		costsWriteFile(t, filepath.Join(factory, "team.tsv"), teamTSV)
		piDir = filepath.Join(home, ".pi", "agent", "sessions", costsEncodePi(factory))
		claudeDir = filepath.Join(home, ".claude", "projects", costsEncodeClaude(factory))
		return root, home, factory, piDir, claudeDir
	}

	t.Run("pos_and_neg_all_token_cols_and_readonly", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			costEach float64
			wantDiff string
			checkRO  bool
		}{
			{"pos_014", 0.014, "+0.01", true},
			{"neg_016", 0.016, "-0.01", false},
		} {
			root, home, factory, piDir, _ := makeWS(t, reworkEventsFixture())
			if tc.checkRO {
				costsWriteFile(t, filepath.Join(factory, "state", "telemetry", "cursors.json"), `{"version":1,"sources":{"keep":{"offset":7}}}`+"\n")
			}
			costsWriteFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"impl1"}`,
				`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: impl"}}`,
				fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":499940,"cacheWrite":140,"cacheRead":160,"input":140,"cost":{"total":%.3f}},"content":[]}}`, tc.costEach),
				`{"type":"message","timestamp":"2026-12-13T10:04:15.000Z","message":{"role":"user","content":"Item X: fixes"}}`,
				fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:04:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156270000,"usage":{"output":499940,"cacheWrite":140,"cacheRead":160,"input":140,"cost":{"total":%.3f}},"content":[]}}`, tc.costEach),
			}, "\n")+"\n")

			var before map[string]reworkSHAMtimeSnap
			if tc.checkRO {
				before = reworkSnapshotSHAMtime(t, root)
			}

			reworkOut := runBin(t, home, factory, "rework", "--factory", factory)
			costsOut := runBin(t, home, factory, "costs", "--by", "item", "--factory", factory)
			assertReworkCLIRoundingOracle(t, tc.name, reworkOut)
			assertReworkMatchesCostsByItem(t, tc.name, reworkOut, costsOut)

			wantCat := fmt.Sprintf(
				"Rounding difference in ## By category (displayed total minus sum of displayed known values): columns Output +0.1K, Cache written +0.1K, Cache read -0.1K, Input +0.1K, Known cost (est.) %s.",
				tc.wantDiff,
			)
			wantItem := fmt.Sprintf(
				"Rounding difference in ## By item (displayed total minus sum of displayed known values): rows X %s, Total %s.",
				tc.wantDiff, tc.wantDiff,
			)
			if !strings.Contains(reworkOut, wantCat) || !strings.Contains(reworkOut, wantItem) {
				t.Fatalf("%s missing expected notes:\n%s", tc.name, reworkOut)
			}

			if tc.checkRO {
				// Also verify in-process cli.Main makes zero calls to the simulated Core.
				t.Setenv("HOME", home)
				t.Setenv("CLAUDE_CONFIG_DIR", "")
				fake := herdrtest.NewCore("one")
				code, _, stderr := runReworkCLI(filepath.Join(factory, "bin", "factory"), time.UTC, fake, "rework")
				if code != 0 || stderr != "" || len(fake.Calls()) != 0 {
					t.Fatalf("%s cli.Main code=%d stderr=%q herdrCalls=%d", tc.name, code, stderr, len(fake.Calls()))
				}

				after := reworkSnapshotSHAMtime(t, root)
				if !reflect.DeepEqual(before, after) {
					t.Fatalf("%s modified files or cursors.json", tc.name)
				}
				if _, err := os.Stat(herdrLog); !os.IsNotExist(err) {
					t.Fatalf("%s invoked external herdr", tc.name)
				}
				if reqs := col.Requests(); len(reqs) != 0 {
					t.Fatalf("%s sent %d HTTP requests, want 0", tc.name, len(reqs))
				}
			}
		}
	})

	t.Run("dual_axis_header_collision_and_reconcile", func(t *testing.T) {
		eventsRound := strings.Join([]string{
			`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"cli-r","version":"0.8.0"},"text":""}`,
			`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"Round","ref":null,"data":{"title":"Item Round","kind":"feature","feature":"fr","source":"p","worktrees":[{"repo":"r","path":"wt/r/round","branch":"round","base":"main"}]},"text":""}`,
			`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"fy","source":"p","worktrees":[{"repo":"r","path":"wt/r/y","branch":"y","base":"main"}]},"text":""}`,
			`{"seq":4,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"Round","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
			`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"impl1","type":"step.done","item":"Round","ref":null,"data":{"step":"implementation","commits":{"r":"111aaaa"}},"text":""}`,
			`{"seq":6,"at":"2026-12-13T10:03:10.000Z","actor":"orch","type":"item.assigned","item":"Round","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
			`{"seq":7,"at":"2026-12-13T10:03:30.000Z","actor":"rev1","type":"review.round","item":"Round","ref":null,"data":{"round":1,"on":"code","commits":{"r":"111aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"fix"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
			`{"seq":8,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"Round","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
			`{"seq":9,"at":"2026-12-13T10:05:10.000Z","actor":"impl1","type":"step.done","item":"Round","ref":null,"data":{"step":"fixes","commits":{"r":"222aaaa"}},"text":""}`,
			`{"seq":10,"at":"2026-12-13T10:05:30.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
			`{"seq":11,"at":"2026-12-13T10:06:30.000Z","actor":"impl1","type":"step.done","item":"Y","ref":null,"data":{"step":"implementation","commits":{"r":"333aaaa"}},"text":""}`,
		}, "\n") + "\n"
		_, home, factory, piDir, _ := makeWS(t, eventsRound)
		costsWriteFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"impl1"}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:05.000Z","message":{"role":"user","content":"Check round"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:00:08.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156008000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item Round: impl"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
			`{"type":"message","timestamp":"2026-12-13T10:04:15.000Z","message":{"role":"user","content":"Item Round: fixes"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:04:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156270000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
			`{"type":"message","timestamp":"2026-12-13T10:05:45.000Z","message":{"role":"user","content":"Item Y: impl"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:06:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156360000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
		}, "\n")+"\n")

		reworkOut := runBin(t, home, factory, "rework", "--factory", factory)
		costsOut := runBin(t, home, factory, "costs", "--by", "item", "--factory", factory)
		assertReworkCLIRoundingOracle(t, "dual_axis", reworkOut)
		assertReworkMatchesCostsByItem(t, "dual_axis", reworkOut, costsOut)

		want := "Rounding difference in ## By item (displayed total minus sum of displayed known values): rows Round +0.01, Total +0.01; columns First pass +0.01, Known cost (est.) +0.01."
		if !strings.Contains(reworkOut, want) {
			t.Fatalf("dual_axis missing expected note:\nwant: %s\ngot:\n%s", want, reworkOut)
		}
	})

	t.Run("total_row_and_known_cost_col", func(t *testing.T) {
		eventsXY := strings.Join([]string{
			`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"cli-xy","version":"0.8.0"},"text":""}`,
			`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"X","kind":"feature","feature":"fx","source":"p","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
			`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Y","kind":"feature","feature":"fy","source":"p","worktrees":[{"repo":"r","path":"wt/r/y","branch":"y","base":"main"}]},"text":""}`,
			`{"seq":4,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
			`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"r":"111aaaa"}},"text":""}`,
			`{"seq":6,"at":"2026-12-13T10:03:10.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
			`{"seq":7,"at":"2026-12-13T10:03:30.000Z","actor":"rev1","type":"review.round","item":"Y","ref":null,"data":{"round":1,"on":"code","commits":{"r":"222aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"b.go:1","title":"fix"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
			`{"seq":8,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
			`{"seq":9,"at":"2026-12-13T10:05:10.000Z","actor":"impl1","type":"step.done","item":"Y","ref":null,"data":{"step":"fixes","commits":{"r":"333aaaa"}},"text":""}`,
		}, "\n") + "\n"
		_, home, factory, piDir, _ := makeWS(t, eventsXY)
		costsWriteFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
			`{"type":"session_info","name":"impl1"}`,
			`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: impl"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
			`{"type":"message","timestamp":"2026-12-13T10:04:15.000Z","message":{"role":"user","content":"Item Y: fixes"}}`,
			`{"type":"message","timestamp":"2026-12-13T10:04:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156270000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
		}, "\n")+"\n")

		reworkOut := runBin(t, home, factory, "rework", "--factory", factory)
		costsOut := runBin(t, home, factory, "costs", "--by", "item", "--factory", factory)
		assertReworkCLIRoundingOracle(t, "total_row_col", reworkOut)
		assertReworkMatchesCostsByItem(t, "total_row_col", reworkOut, costsOut)

		want := "Rounding difference in ## By item (displayed total minus sum of displayed known values): row Total +0.01; column Known cost (est.) +0.01."
		if !strings.Contains(reworkOut, want) {
			t.Fatalf("total_row_col missing expected note:\nwant: %s\ngot:\n%s", want, reworkOut)
		}
	})

	t.Run("exact_and_all_zero", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			c1, c2 float64
			tok    int
		}{
			{"exact_025_005", 0.25, 0.05, 1000},
			{"all_zero", 0.00, 0.00, 0},
		} {
			_, home, factory, piDir, _ := makeWS(t, reworkEventsFixture())
			costsWriteFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"impl1"}`,
				`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: impl"}}`,
				fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":%d,"cost":{"total":%.2f}},"content":[]}}`, tc.tok, tc.c1),
				`{"type":"message","timestamp":"2026-12-13T10:04:15.000Z","message":{"role":"user","content":"Item X: fixes"}}`,
				fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:04:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156270000,"usage":{"output":%d,"cost":{"total":%.2f}},"content":[]}}`, tc.tok, tc.c2),
			}, "\n")+"\n")
			out := runBin(t, home, factory, "rework", "--factory", factory)
			assertReworkCLIRoundingOracle(t, tc.name, out)
			if strings.Contains(out, "Rounding difference") {
				t.Fatalf("%s expected zero rounding notes:\n%s", tc.name, out)
			}
		}
	})

	t.Run("unknown_partial_since_and_special_buckets", func(t *testing.T) {
		// 1. Unknown-only ? (no cost rounding notes, By category Output +0.1K reconciled).
		{
			_, home, factory, _, claudeDir := makeWS(t, reworkEventsFixture())
			costsWriteFile(t, filepath.Join(claudeDir, "ox1.jsonl"), strings.Join([]string{
				`{"type":"user","sessionId":"ox1","agentName":"impl1","timestamp":"2026-12-13T10:01:30Z","message":{"role":"user","content":"Item X: impl"}}`,
				`{"type":"assistant","sessionId":"ox1","agentName":"impl1","timestamp":"2026-12-13T10:02:00Z","message":{"id":"m1","model":"claude-opus","usage":{"output_tokens":140},"content":[]}}`,
			}, "\n")+"\n")
			costsWriteFile(t, filepath.Join(claudeDir, "ox2.jsonl"), strings.Join([]string{
				`{"type":"user","sessionId":"ox2","agentName":"impl1","timestamp":"2026-12-13T10:04:15Z","message":{"role":"user","content":"Item X: fixes"}}`,
				`{"type":"assistant","sessionId":"ox2","agentName":"impl1","timestamp":"2026-12-13T10:04:30Z","message":{"id":"m2","model":"claude-opus","usage":{"output_tokens":140},"content":[]}}`,
			}, "\n")+"\n")
			out := runBin(t, home, factory, "rework", "--factory", factory)
			assertReworkCLIRoundingOracle(t, "unknown_only", out)
			if !strings.Contains(out, "column Output +0.1K.") || !strings.Contains(out, "| 2 | ? |") {
				t.Fatalf("unknown_only unexpected output:\n%s", out)
			}
		}

		// 2. --since partial: 0.01 + / 0.01 / ? (started before --since) vs Total 0.03 +.
		{
			eventsSince := strings.Join([]string{
				`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"cli-s","version":"0.8.0"},"text":""}`,
				`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"X","kind":"feature","feature":"fx","source":"p","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
				`{"seq":3,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
				`{"seq":4,"at":"2026-12-13T10:03:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"r":"111aaaa"}},"text":""}`,
				`{"seq":5,"at":"2026-12-13T10:03:10.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
				`{"seq":6,"at":"2026-12-13T10:03:30.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"r":"111aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"fix"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
				`{"seq":7,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
				`{"seq":8,"at":"2026-12-13T10:05:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"fixes","commits":{"r":"222aaaa"}},"text":""}`,
				`{"seq":9,"at":"2026-12-13T10:05:10.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"delta","on":"code"},"text":""}`,
			}, "\n") + "\n"
			_, home, factory, piDir, claudeDir := makeWS(t, eventsSince)
			costsWriteFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"impl1"}`,
				`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: impl"}}`,
				`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
				`{"type":"message","timestamp":"2026-12-13T10:04:15.000Z","message":{"role":"user","content":"Item X: fixes"}}`,
				`{"type":"message","timestamp":"2026-12-13T10:04:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156270000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
			}, "\n")+"\n")
			costsWriteFile(t, filepath.Join(claudeDir, "open.jsonl"), strings.Join([]string{
				`{"type":"user","sessionId":"op","agentName":"impl1","timestamp":"2026-12-13T10:02:10Z","message":{"role":"user","content":"Item X: impl open"}}`,
				`{"type":"assistant","sessionId":"op","agentName":"impl1","timestamp":"2026-12-13T10:02:20Z","message":{"id":"op1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			}, "\n")+"\n")
			costsWriteFile(t, filepath.Join(claudeDir, "before.jsonl"), strings.Join([]string{
				`{"type":"user","sessionId":"bf","agentName":"rev1","timestamp":"2026-12-13T10:00:20Z","message":{"role":"user","content":"Item X: pre-since"}}`,
				`{"type":"assistant","sessionId":"bf","agentName":"rev1","timestamp":"2026-12-13T10:00:30Z","message":{"id":"bf0","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
				`{"type":"user","sessionId":"bf","agentName":"rev1","timestamp":"2026-12-13T10:05:15Z","message":{"role":"user","content":"Item X: follow-up"}}`,
				`{"type":"assistant","sessionId":"bf","agentName":"rev1","timestamp":"2026-12-13T10:05:20Z","message":{"id":"bf1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
				`{"type":"cost-state","totalCostUSD":1.00}`,
			}, "\n")+"\n")

			sinceLocal := time.Date(2026, 12, 13, 10, 1, 0, 0, time.UTC).In(view.MachineZone()).Format("2006-01-02 15:04")
			reworkOut := runBin(t, home, factory, "rework", "--factory", factory, "--since", sinceLocal)
			costsOut := runBin(t, home, factory, "costs", "--by", "item", "--factory", factory, "--since", sinceLocal)
			assertReworkCLIRoundingOracle(t, "since_partial", reworkOut)
			assertReworkMatchesCostsByItem(t, "since_partial", reworkOut, costsOut)
			for _, want := range []string{
				"| X | 0.01 + | 0.00 | 0.01 | ? | 0.00 | 0.00 | 0.00 | 2 | 0.03 + |",
				"Coverage: 1/3 included sessions costed (2 unknown: 1 open without cost-state, 1 started before --since).",
				"+ 2 session(s) are not in the cost:",
			} {
				if !strings.Contains(reworkOut, want) {
					t.Fatalf("since_partial missing %q:\n%s", want, reworkOut)
				}
			}
		}

		// 3. Partial zero-diff: 0.30 + and ? vs Total 0.30 + -> omitted.
		{
			_, home, factory, piDir, claudeDir := makeWS(t, reworkEventsFixture())
			costsWriteFile(t, filepath.Join(piDir, "p1.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"impl1"}`,
				`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: impl"}}`,
				`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":1000,"cost":{"total":0.30}},"content":[]}}`,
			}, "\n")+"\n")
			costsWriteFile(t, filepath.Join(claudeDir, "ox1.jsonl"), strings.Join([]string{
				`{"type":"user","sessionId":"ox1","agentName":"impl1","timestamp":"2026-12-13T10:02:10Z","message":{"role":"user","content":"Item X: open1"}}`,
				`{"type":"assistant","sessionId":"ox1","agentName":"impl1","timestamp":"2026-12-13T10:02:20Z","message":{"id":"m1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			}, "\n")+"\n")
			costsWriteFile(t, filepath.Join(claudeDir, "ox2.jsonl"), strings.Join([]string{
				`{"type":"user","sessionId":"ox2","agentName":"impl1","timestamp":"2026-12-13T10:04:15Z","message":{"role":"user","content":"Item X: open2"}}`,
				`{"type":"assistant","sessionId":"ox2","agentName":"impl1","timestamp":"2026-12-13T10:04:30Z","message":{"id":"m2","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
			}, "\n")+"\n")
			out := runBin(t, home, factory, "rework", "--factory", factory)
			assertReworkCLIRoundingOracle(t, "partial_zero", out)
			if strings.Contains(out, "Rounding difference") {
				t.Fatalf("partial_zero expected zero rounding notes:\n%s", out)
			}
		}

		// 4. (round) 0.014 + (unclassified) 0.014 + (mixed) 0.014 vs Total 0.04 -> +0.01.
		{
			eventsXY := strings.Join([]string{
				`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"cli-rum","version":"0.8.0"},"text":""}`,
				`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"orch","type":"item.added","item":"X","ref":null,"data":{"title":"X","kind":"feature","feature":"fx","source":"p","worktrees":[{"repo":"r","path":"wt/r/x","branch":"x","base":"main"}]},"text":""}`,
				`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Y","kind":"feature","feature":"fy","source":"p","worktrees":[{"repo":"r","path":"wt/r/y","branch":"y","base":"main"}]},"text":""}`,
				`{"seq":4,"at":"2026-12-13T10:01:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
				`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"r":"111aaaa"}},"text":""}`,
				`{"seq":6,"at":"2026-12-13T10:03:10.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"rev1","step":"review","on":"code"},"text":""}`,
				`{"seq":7,"at":"2026-12-13T10:03:30.000Z","actor":"rev1","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"r":"111aaaa"},"findings":[{"id":"1.1","severity":"major","owner":"impl1","place":"a.go:1","title":"fix"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":""}`,
				`{"seq":8,"at":"2026-12-13T10:04:00.000Z","actor":"orch","type":"item.assigned","item":"X","ref":null,"data":{"to":"impl1","step":"fixes"},"text":""}`,
				`{"seq":9,"at":"2026-12-13T10:05:10.000Z","actor":"impl1","type":"step.done","item":"X","ref":null,"data":{"step":"fixes","commits":{"r":"222aaaa"}},"text":""}`,
				`{"seq":10,"at":"2026-12-13T10:05:30.000Z","actor":"orch","type":"item.assigned","item":"Y","ref":null,"data":{"to":"impl1","step":"implementation"},"text":""}`,
			}, "\n") + "\n"
			_, home, factory, piDir, claudeDir := makeWS(t, eventsXY)
			costsWriteFile(t, filepath.Join(piDir, "orch.jsonl"), strings.Join([]string{
				`{"type":"session_info","name":"orch"}`,
				`{"type":"message","timestamp":"2026-12-13T10:00:05.000Z","message":{"role":"user","content":"Check round"}}`,
				`{"type":"message","timestamp":"2026-12-13T10:00:08.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156008000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
				`{"type":"message","timestamp":"2026-12-13T10:04:15.000Z","message":{"role":"user","content":"Item X: wrong holder"}}`,
				`{"type":"message","timestamp":"2026-12-13T10:04:20.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156260000,"usage":{"output":1000,"cost":{"total":0.014}},"content":[]}}`,
			}, "\n")+"\n")
			costsWriteFile(t, filepath.Join(claudeDir, "mixed.jsonl"), strings.Join([]string{
				`{"type":"user","sessionId":"sm","agentName":"impl1","timestamp":"2026-12-13T10:01:30Z","message":{"role":"user","content":"Item X: impl"}}`,
				`{"type":"assistant","sessionId":"sm","agentName":"impl1","timestamp":"2026-12-13T10:02:00Z","message":{"id":"m1","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
				`{"type":"user","sessionId":"sm","agentName":"impl1","timestamp":"2026-12-13T10:04:10Z","message":{"role":"user","content":"Item X: fixes"}}`,
				`{"type":"assistant","sessionId":"sm","agentName":"impl1","timestamp":"2026-12-13T10:04:25Z","message":{"id":"m2","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
				`{"type":"user","sessionId":"sm","agentName":"impl1","timestamp":"2026-12-13T10:05:35Z","message":{"role":"user","content":"Item Y: impl"}}`,
				`{"type":"assistant","sessionId":"sm","agentName":"impl1","timestamp":"2026-12-13T10:05:40Z","message":{"id":"m3","model":"claude-opus","usage":{"output_tokens":1000},"content":[]}}`,
				`{"type":"cost-state","totalCostUSD":0.014}`,
			}, "\n")+"\n")
			reworkOut := runBin(t, home, factory, "rework", "--factory", factory)
			costsOut := runBin(t, home, factory, "costs", "--by", "item", "--factory", factory)
			assertReworkCLIRoundingOracle(t, "special_buckets", reworkOut)
			assertReworkMatchesCostsByItem(t, "special_buckets", reworkOut, costsOut)
			if !strings.Contains(reworkOut, "| (unclassified) |") || !strings.Contains(reworkOut, "| (round) |") || !strings.Contains(reworkOut, "| (mixed) |") || !strings.Contains(reworkOut, "| 0.04 |") {
				t.Fatalf("special_buckets unexpected output:\n%s", reworkOut)
			}
		}
	})

	t.Run("km_boundaries", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			outputs  []int64
			wantPart string
		}{
			{"999880", []int64{499940, 499940}, "column Output +0.1K."},
			{"999999_zero", []int64{499940, 500059}, ""},
			{"1002000", []int64{334000, 334000, 334000}, "column Output +0.01M."},
		} {
			_, home, factory, piDir, _ := makeWS(t, reworkEventsFixture())
			lines := []string{`{"type":"session_info","name":"impl1"}`}
			if len(tc.outputs) == 3 {
				lines = append(lines,
					`{"type":"message","timestamp":"2026-12-13T10:00:05.000Z","message":{"role":"user","content":"Round check"}}`,
					fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:00:08.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156008000,"usage":{"output":%d,"cost":{"total":0.10}},"content":[]}}`, tc.outputs[2]),
				)
			}
			lines = append(lines,
				`{"type":"message","timestamp":"2026-12-13T10:01:30.000Z","message":{"role":"user","content":"Item X: impl"}}`,
				fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:02:00.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"usage":{"output":%d,"cost":{"total":0.10}},"content":[]}}`, tc.outputs[0]),
				`{"type":"message","timestamp":"2026-12-13T10:04:15.000Z","message":{"role":"user","content":"Item X: fixes"}}`,
				fmt.Sprintf(`{"type":"message","timestamp":"2026-12-13T10:04:30.000Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156270000,"usage":{"output":%d,"cost":{"total":0.10}},"content":[]}}`, tc.outputs[1]),
			)
			costsWriteFile(t, filepath.Join(piDir, "p.jsonl"), strings.Join(lines, "\n")+"\n")
			out := runBin(t, home, factory, "rework", "--factory", factory)
			assertReworkCLIRoundingOracle(t, tc.name, out)
			if tc.wantPart == "" {
				if strings.Contains(out, "Rounding difference") {
					t.Fatalf("%s expected no rounding note:\n%s", tc.name, out)
				}
			} else if !strings.Contains(out, tc.wantPart) {
				t.Fatalf("%s missing %q:\n%s", tc.name, tc.wantPart, out)
			}
		}
	})

	if reqs := col.Requests(); len(reqs) != 0 {
		t.Fatalf("CLI rework rounding checks sent %d unexpected HTTP requests, want 0", len(reqs))
	}
}
