package closing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func installStandinTelemetry(t *testing.T, dir, body string) {
	t.Helper()
	p := filepath.Join(dir, "bin", "factory")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func holdDaemonLock(t *testing.T, dir string) *os.File {
	t.Helper()
	lockPath := filepath.Join(dir, "state", "telemetry", "daemon.lock")
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		t.Fatalf("flock daemon.lock: %v", err)
	}
	t.Cleanup(func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	})
	return f
}

func TestClose_R6_AC1_EmitRoundClosedCounts(t *testing.T) {
	f := newTestFixture(t, "wf-r6-ac1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")
	telemetrytest.Yes(t, f.dir, "http://127.0.0.1:4318", "metadata")

	_, checkout := makeBareAndCheckout(t, "app")
	// 1 needed (dirty), 2 unneeded (clean merged).
	wtNeed := filepath.Join(f.dir, "wt", "app", "a-need")
	addWorktree(t, checkout, wtNeed, "a-need", "origin/main")
	writeTestFile(t, filepath.Join(wtNeed, "dirty.txt"), "x\n")
	wtUn1 := filepath.Join(f.dir, "wt", "app", "b-un1")
	addWorktree(t, checkout, wtUn1, "b-un1", "origin/main")
	wtUn2 := filepath.Join(f.dir, "wt", "app", "c-un2")
	addWorktree(t, checkout, wtUn2, "c-un2", "origin/main")

	eb := newEvBuilder(t, f.dir)
	eb.addItem("B1", "app", "b-un1")
	eb.markDelivered("B1", "app", "b-un1")

	callsFile := filepath.Join(t.TempDir(), "calls.log")
	installStandinTelemetry(t, f.dir, "printf '%s\\n' \"$*\" >> '"+callsFile+"'\n")

	// Run 1 (no --remove-merged): 1 needed, 2 unneeded, 0 removed.
	var stdout, stderr bytes.Buffer
	res1, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run 1: %v", err)
	}
	if res1.Needed != 1 || res1.Unneeded != 2 || res1.Removed != 0 {
		t.Fatalf("Run 1 counts = (%d,%d,%d), want (1,2,0)", res1.Needed, res1.Unneeded, res1.Removed)
	}
	calls1 := readTestFile(t, callsFile)
	if strings.Contains(calls1, "--emit") || strings.Contains(calls1, "--now") {
		t.Fatalf("Run 1 unexpectedly called emission subprocess:\n%s", calls1)
	}
	if !strings.Contains(calls1, "telemetry export --final") {
		t.Fatalf("Run 1 expected telemetry export --final call:\n%s", calls1)
	}
	spoolPath := filepath.Join(f.dir, "state", "telemetry", "events.jsonl")
	readSpoolLogs := func() []map[string]any {
		t.Helper()
		raw := readTestFile(t, spoolPath)
		var out []map[string]any
		for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			if _, ok := telemetry.ParseLine([]byte(line)); !ok {
				t.Fatalf("telemetry.ParseLine rejected spool line: %q", line)
			}
			var obj map[string]any
			if err := json.Unmarshal([]byte(line), &obj); err != nil {
				t.Fatalf("invalid spool JSON %q: %v", line, err)
			}
			out = append(out, obj)
		}
		return out
	}
	checkRoundClosed := func(label string, rec map[string]any, need, unneed, rem int) {
		t.Helper()
		if rec["kind"] != "log" || rec["body"] != "round closed" || rec["severity"] != "INFO" {
			t.Fatalf("%s unexpected record: %#v", label, rec)
		}
		if _, hasItem := rec["item"]; hasItem {
			t.Fatalf("%s round.closed must have no item: %#v", label, rec)
		}
		attrs := rec["attrs"].(map[string]any)
		if attrs["event.name"] != "round.closed" {
			t.Fatalf("%s event.name = %v, want round.closed", label, attrs["event.name"])
		}
		if int(attrs["close.worktrees.needed"].(float64)) != need ||
			int(attrs["close.worktrees.unneeded"].(float64)) != unneed ||
			int(attrs["close.worktrees.removed"].(float64)) != rem {
			t.Fatalf("%s attrs = %#v, want needed=%d unneeded=%d removed=%d", label, attrs, need, unneed, rem)
		}
	}
	logs1 := readSpoolLogs()
	if len(logs1) != 1 {
		t.Fatalf("Run 1 spool lines = %d, want 1", len(logs1))
	}
	checkRoundClosed("Run 1", logs1[0], 1, 2, 0)

	// Lock wtUn2 so --remove-merged removes only wtUn1: 1 needed, 1 unneeded (2-1), 1 removed!
	runGit(t, checkout, "worktree", "lock", wtUn2)
	writeTestFile(t, callsFile, "")
	stdout.Reset()
	stderr.Reset()
	opts2 := f.defaultOpts(&stdout, &stderr)
	opts2.RemoveMerged = true
	res2, err := Run(context.Background(), f.dir, opts2)
	if err != nil {
		t.Fatalf("Run 2: %v", err)
	}
	if res2.Needed != 1 || res2.Unneeded != 1 || res2.Removed != 1 {
		t.Fatalf("Run 2 counts = (%d,%d,%d), want (1,1,1)", res2.Needed, res2.Unneeded, res2.Removed)
	}
	calls2 := readTestFile(t, callsFile)
	if strings.Contains(calls2, "--emit") || strings.Contains(calls2, "--now") {
		t.Fatalf("Run 2 unexpectedly called emission subprocess:\n%s", calls2)
	}
	if !strings.Contains(calls2, "telemetry export --final") {
		t.Fatalf("Run 2 expected telemetry export --final call:\n%s", calls2)
	}
	logs2 := readSpoolLogs()
	if len(logs2) != 2 {
		t.Fatalf("Run 2 spool lines = %d, want 2", len(logs2))
	}
	checkRoundClosed("Run 2", logs2[1], 1, 1, 1)

	// Export the emitted spool via internal/telemetry.ExportPass against telemetrytest.Collector.
	col := telemetrytest.NewCollector(t)
	env := map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":    col.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION": "none",
		"OTEL_SDK_DISABLED":              "",
		"FACTORY_OTEL_CAPTURE":           "full",
	}
	if err := telemetry.ExportPass(context.Background(), f.dir, false, telemetry.Options{
		LookupEnv: func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		},
		Sources: []telemetry.Source{},
	}); err != nil {
		t.Fatalf("telemetry.ExportPass failed: %v", err)
	}
	var exportedBodies []string
	for _, req := range col.Requests() {
		if req.Path == "/v1/logs" {
			exportedBodies = append(exportedBodies, string(req.RawBody))
		}
	}
	if !strings.Contains(strings.Join(exportedBodies, "\n"), "round.closed") {
		t.Fatalf("exported logs missing round.closed: %v", exportedBodies)
	}

	// Unwritable state/telemetry (regular file) warns on stderr naming state/telemetry,
	// preserves exit 0, and keeps stdout identical to a telemetry-disabled run.
	t.Run("unwritable state/telemetry preserves stdout and exit 0", func(t *testing.T) {
		fErr := newTestFixture(t, "wf-r6-ac1-unwritable")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		t.Setenv("OTEL_SDK_DISABLED", "")
		var baseOut, baseErr bytes.Buffer
		if _, err := Run(context.Background(), fErr.dir, fErr.defaultOpts(&baseOut, &baseErr)); err != nil {
			t.Fatalf("baseline Run: %v", err)
		}

		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
		t.Setenv("OTEL_SDK_DISABLED", "")
		installStandinTelemetry(t, fErr.dir, "exit 0\n")
		telemetrytest.Yes(t, fErr.dir, "http://127.0.0.1:4318", "metadata")
		writeTestFile(t, filepath.Join(fErr.dir, "state", "telemetry"), "blocking regular file\n")
		var gotOut, gotErr bytes.Buffer
		if _, err := Run(context.Background(), fErr.dir, fErr.defaultOpts(&gotOut, &gotErr)); err != nil {
			t.Fatalf("unwritable state/telemetry Run must exit 0, got %v", err)
		}
		if gotOut.String() != baseOut.String() {
			t.Fatalf("unwritable state/telemetry changed stdout:\ngot:\n%s\nwant:\n%s", gotOut.String(), baseOut.String())
		}
		errLines := strings.Split(strings.TrimSuffix(gotErr.String(), "\n"), "\n")
		if len(errLines) != 1 || !strings.Contains(errLines[0], "state/telemetry") {
			t.Fatalf("stderr = %q, want 1 line naming state/telemetry", gotErr.String())
		}
	})
}

func TestClose_R6_AC3_DaemonStopEnabledAndDisabled(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		name := "disabled"
		if enabled {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			f := newTestFixture(t, "wf-r6-ac3-"+name)
			holdDaemonLock(t, f.dir)
			callsFile := filepath.Join(t.TempDir(), "calls.log")
			installStandinTelemetry(t, f.dir, "printf '%s\\n' \"$*\" >> '"+callsFile+"'\n")

			if enabled {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
				telemetrytest.Yes(t, f.dir, "http://127.0.0.1:4318", "metadata")
			} else {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
			}
			t.Setenv("OTEL_SDK_DISABLED", "")
			t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "2000")

			clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
			var stdout, stderr bytes.Buffer
			opts := f.defaultOpts(&stdout, &stderr)
			opts.Now = clk.Now
			opts.After = clk.After

			if _, err := Run(context.Background(), f.dir, opts); err != nil {
				t.Fatalf("Run: %v", err)
			}
			calls := readTestFile(t, callsFile)
			if !strings.Contains(calls, "telemetry stop") {
				t.Fatalf("expected telemetry stop when daemon.lock held (%s):\n%s", name, calls)
			}
			asked := clk.Asked()
			foundStopBound := false
			for _, d := range asked {
				if d == 17*time.Second { // clock-bound
					foundStopBound = true
				}
			}
			if !foundStopBound {
				t.Fatalf("expected otlpTimeout+15s (17s) in After durations, got %v", asked)
			}
		})
	}
}

func TestClose_R6_AC4_DaemonStopFailureTimeoutMissingWarnsAndExitsZero(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "1000")

	// Case 1: failing telemetry stop (exit 1)
	f1 := newTestFixture(t, "wf-r6-ac4-fail")
	holdDaemonLock(t, f1.dir)
	installStandinTelemetry(t, f1.dir, "echo 'cannot stop daemon' >&2; exit 1\n")
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f1.dir, f1.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("failing telemetry stop must exit 0, got %v", err)
	}
	if !strings.Contains(stderr.String(), "daemon did not stop") || !strings.Contains(stderr.String(), "cannot stop daemon") {
		t.Fatalf("failing telemetry stop stderr:\n%s", stderr.String())
	}

	// Case 2: hanging telemetry stop timed out at otlpTimeout + 15s (16s) via clocktest.Clock
	f2 := newTestFixture(t, "wf-r6-ac4-hang")
	holdDaemonLock(t, f2.dir)
	installStandinTelemetry(t, f2.dir, "sleep 60\n")
	clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	stdout.Reset()
	stderr.Reset()
	opts2 := f2.defaultOpts(&stdout, &stderr)
	opts2.Now = clk.Now
	opts2.After = clk.After
	doneCh := make(chan error, 1)
	go func() {
		_, err := Run(context.Background(), f2.dir, opts2)
		doneCh <- err
	}()
	clk.BlockUntil(1)
	clk.Advance(16 * time.Second) // clock-bound
	select {
	case err := <-doneCh:
		if err != nil {
			t.Fatalf("hanging telemetry stop must exit 0, got %v", err)
		}
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("Run did not return promptly after telemetry stop timeout (process group not killed)")
	}
	if !strings.Contains(stderr.String(), "daemon did not stop") || !strings.Contains(stderr.String(), "no answer") {
		t.Fatalf("hanging telemetry stop stderr:\n%s", stderr.String())
	}

	// Case 3: missing bin/factory
	f3 := newTestFixture(t, "wf-r6-ac4-missing")
	holdDaemonLock(t, f3.dir)
	stdout.Reset()
	stderr.Reset()
	if _, err := Run(context.Background(), f3.dir, f3.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("missing bin/factory must exit 0, got %v", err)
	}
	if !strings.Contains(stderr.String(), "daemon did not stop") || !strings.Contains(stderr.String(), "no bin/factory") {
		t.Fatalf("missing bin/factory stderr:\n%s", stderr.String())
	}
}

func TestClose_R6_AC5_DisabledAndUnlockedMakesZeroTelemetryCalls(t *testing.T) {
	for _, tc := range []struct {
		name     string
		endpoint string
		disabled string
	}{
		{"unset endpoint", "", ""},
		{"sdk disabled", "http://127.0.0.1:4318", "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTestFixture(t, "wf-r6-ac5")
			callsFile := filepath.Join(t.TempDir(), "calls.log")
			installStandinTelemetry(t, f.dir, "printf '%s\\n' \"$*\" >> '"+callsFile+"'\n")
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tc.endpoint)
			t.Setenv("OTEL_SDK_DISABLED", tc.disabled)

			var stdout, stderr bytes.Buffer
			if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if _, err := os.Stat(callsFile); !os.IsNotExist(err) {
				t.Fatalf("bin/factory invoked when disabled: %q", readTestFile(t, callsFile))
			}
			if _, err := os.Stat(filepath.Join(f.dir, "state", "telemetry")); !os.IsNotExist(err) {
				t.Fatal("state/telemetry/ should stay missing")
			}
		})
	}
}

func TestClose_R6_AC6_OpenClaudeSessionsSingleHerdrReadOnly(t *testing.T) {
	f := newTestFixture(t, "wf-r6-ac6")
	writeTestFile(t, filepath.Join(f.dir, "team.tsv"),
		"t-impl\timplementer\tclaude\n"+
			"t-spec\tspec\tclaude\n"+
			"t-rev\treviewer\tclaude\n"+
			"t-stopped\timplementer\tclaude\n"+
			"t-pi\torchestrator\tpi\n")
	team := herdrtest.RegisterTeam(t, f.dir, nil)
	installStandinTelemetry(t, f.dir, "exit 0\n")

	// Set HOME and CLAUDE_CONFIG_DIR with leading ~/ to verify tilde expansion.
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "~/.claude-custom")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")
	telemetrytest.Yes(t, f.dir, "http://127.0.0.1:4318", "metadata")

	encoded := reClaudeEncode.ReplaceAllString(f.dir, "-")
	sessDir := filepath.Join(fakeHome, ".claude-custom", "projects", encoded)
	if err := os.MkdirAll(sessDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// t-impl: open session with a >70 KB line (exceeds bufio.Scanner 64KB limit!) before agentName.
	longLine := `{"type":"tool_result","payload":"` + strings.Repeat("x", 70*1024) + `"}` + "\n"
	implFile := filepath.Join(sessDir, "impl.jsonl")
	writeTestFile(t, implFile, longLine+`{"agentName":"t-impl","type":"assistant"}`+"\n")

	// t-spec: open session.
	specFile := filepath.Join(sessDir, "spec.jsonl")
	writeTestFile(t, specFile, `{"agentName":"t-spec","type":"assistant"}`+"\n")

	// t-rev: older open file + newer closed file ending with EOF-terminated cost-state (no trailing \n!).
	revOld := filepath.Join(sessDir, "rev-old.jsonl")
	writeTestFile(t, revOld, `{"agentName":"t-rev","type":"assistant"}`+"\n")
	oldTime := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	if err := os.Chtimes(revOld, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	revNew := filepath.Join(sessDir, "rev-new.jsonl")
	writeTestFile(t, revNew, `{"agentName":"t-rev","type":"assistant"}`+"\n"+`{"type":"cost-state","cost":0.42}`) // intentionally no trailing newline
	newTime := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	if err := os.Chtimes(revNew, newTime, newTime); err != nil {
		t.Fatal(err)
	}

	// t-stopped: open session, but agent not running in Herdr.
	writeTestFile(t, filepath.Join(sessDir, "stopped.jsonl"), `{"agentName":"t-stopped","type":"assistant"}`+"\n")

	beforeSess := snapshotDir(t, sessDir)

	fakeHerdr := herdrtest.NewCore("one", team.Records["t-impl"], team.Records["t-spec"], team.Records["t-rev"], team.Records["t-pi"])

	var stdout, stderr bytes.Buffer
	opts := f.defaultOpts(&stdout, &stderr)

	opts.Herdr = fakeHerdr
	if _, err := Run(context.Background(), f.dir, opts); err != nil {
		t.Fatalf("Run: %v", err)
	}

	errText := stderr.String()
	if !strings.Contains(errText, "close: t-impl has a Claude Code session still open") ||
		!strings.Contains(errText, "bin/factory agents remove t-impl") ||
		!strings.Contains(errText, "factory close runs again with --remove-merged") {
		t.Fatalf("missing t-impl open-session line:\n%s", errText)
	}
	if !strings.Contains(errText, "close: t-spec has a Claude Code session still open") {
		t.Fatalf("missing t-spec open-session line:\n%s", errText)
	}
	for _, excluded := range []string{"t-rev", "t-stopped", "t-pi"} {
		if strings.Contains(errText, excluded) {
			t.Fatalf("unexpected open-session line for %s:\n%s", excluded, errText)
		}
	}

	// Single Herdr check (<= 1 terminal list call) and zero prompts.
	listCalls, promptCalls := 0, 0
	for _, c := range fakeHerdr.Calls() {
		if c.Method == "terminal.list" {
			listCalls++
		}
		if c.Method == "terminal.send" {
			promptCalls++
		}
	}
	if listCalls != 1 || promptCalls != 0 {
		t.Fatalf("Herdr calls: list=%d prompt=%d, want list=1 prompt=0 (%v)", listCalls, promptCalls, fakeHerdr.Calls())
	}

	// Session files untouched (read-only).
	if !reflect.DeepEqual(beforeSess, snapshotDir(t, sessDir)) {
		t.Fatal("session files were modified during close")
	}

	// Disabling telemetry suppresses all open-session lines.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	stdout.Reset()
	stderr.Reset()
	if _, err := Run(context.Background(), f.dir, opts); err != nil {
		t.Fatalf("Run disabled: %v", err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr when telemetry disabled, got:\n%s", stderr.String())
	}
}

func TestClose_R6_AC7_HerdrUnreachableClaudeWarningStillRunsFinal(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// Case 1: claude agent registered in Core, outside Herdr -> warning printed AND --final still runs.
	f1 := newTestFixture(t, "wf-r6-ac7-claude")
	telemetrytest.Yes(t, f1.dir, "http://127.0.0.1:4318", "metadata")
	writeTestFile(t, filepath.Join(f1.dir, "team.tsv"), "t-impl\timplementer\tclaude\n")
	herdrtest.RegisterTeam(t, f1.dir, nil)
	calls1 := filepath.Join(t.TempDir(), "calls1.log")
	installStandinTelemetry(t, f1.dir, "printf '%s\\n' \"$*\" >> '"+calls1+"'\n")

	var stdout, stderr bytes.Buffer
	opts1 := f1.defaultOpts(&stdout, &stderr)

	if _, err := Run(context.Background(), f1.dir, opts1); err != nil {
		t.Fatalf("outside Herdr claude Run: %v", err)
	}
	if !strings.Contains(stderr.String(), "Herdr could not be asked which agents run") {
		t.Fatalf("expected Herdr-unreachable cost warning:\n%s", stderr.String())
	}
	if strings.Contains(stderr.String(), "has a Claude Code session still open") {
		t.Fatalf("must not print per-agent session line when Herdr unreachable:\n%s", stderr.String())
	}
	if !strings.Contains(readTestFile(t, calls1), "telemetry export --final") {
		t.Fatalf("telemetry export --final did not run after !agentsKnown warning:\n%s", readTestFile(t, calls1))
	}

	// Case 2: failing fake Herdr with claude agent -> warning printed once AND telemetry export --final still runs.
	stderr.Reset()
	writeTestFile(t, calls1, "")

	failed := herdrtest.NewCore("one")
	failed.Before = func(context.Context, herdrtest.Request) error { return herdr.ErrDisconnected }
	opts1.Herdr = failed
	if _, err := Run(context.Background(), f1.dir, opts1); err != nil {
		t.Fatalf("failing Herdr claude Run: %v", err)
	}
	if count := strings.Count(stderr.String(), "Herdr could not be asked which agents run"); count != 1 {
		t.Fatalf("expected 1 Herdr-unreachable warning, got %d:\n%s", count, stderr.String())
	}
	if !strings.Contains(readTestFile(t, calls1), "telemetry export --final") {
		t.Fatal("telemetry export --final did not run after failing Herdr")
	}

	// Case 3: only pi agent registered in Core -> NO Herdr-unreachable cost warning, telemetry export --final runs.
	f2 := newTestFixture(t, "wf-r6-ac7-pi")
	telemetrytest.Yes(t, f2.dir, "http://127.0.0.1:4318", "metadata")
	writeTestFile(t, filepath.Join(f2.dir, "team.tsv"), "t-pi\torchestrator\tpi\n")
	herdrtest.RegisterTeam(t, f2.dir, nil)
	calls2 := filepath.Join(t.TempDir(), "calls2.log")
	installStandinTelemetry(t, f2.dir, "printf '%s\\n' \"$*\" >> '"+calls2+"'\n")
	stdout.Reset()
	stderr.Reset()
	opts2 := f2.defaultOpts(&stdout, &stderr)

	if _, err := Run(context.Background(), f2.dir, opts2); err != nil {
		t.Fatalf("pi-only Run: %v", err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("pi-only factory should print no cost warning, got:\n%s", stderr.String())
	}
	if !strings.Contains(readTestFile(t, calls2), "telemetry export --final") {
		t.Fatal("telemetry export --final did not run for pi-only factory")
	}
}

func TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup(t *testing.T) {
	f := newTestFixture(t, "wf-r6-ac8")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")
	telemetrytest.Yes(t, f.dir, "http://127.0.0.1:4318", "metadata")
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "500") // 500ms -> final export bound = 5.5s

	pidFile := filepath.Join(t.TempDir(), "final.pid")
	readyFile := filepath.Join(t.TempDir(), "final.ready")
	installStandinTelemetry(t, f.dir,
		"if [ \"$1 $2 $3\" = \"telemetry export --final\" ]; then\n"+
			"  sleep 60 &\n"+
			"  echo $! > '"+pidFile+"'\n"+
			"  : > '"+readyFile+"'\n"+
			"  wait\n"+
			"fi\n")

	clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	var stdout, stderr bytes.Buffer
	opts := f.defaultOpts(&stdout, &stderr)
	opts.Now = clk.Now
	opts.After = clk.After

	doneCh := make(chan error, 1)
	go func() {
		_, err := Run(context.Background(), f.dir, opts)
		doneCh <- err
	}()

	// Wait until stand-in --final has spawned its background child and After(5.5s) is registered.
	deadline := time.After(5 * time.Second) // clock-bound
	for {
		if _, err := os.Stat(readyFile); err == nil {
			break
		}
		select {
		case <-deadline:
			t.Fatal("timed out waiting for --final stand-in to start")
		case <-time.After(10 * time.Millisecond):
		}
	}
	clk.BlockUntil(1)
	asked := clk.Asked()
	if len(asked) != 1 || asked[0] != 5500*time.Millisecond {
		t.Fatalf("After durations = %v, want [5.5s]", asked)
	}
	childPID, err := strconv.Atoi(strings.TrimSpace(readTestFile(t, pidFile)))
	if err != nil || childPID <= 0 {
		t.Fatalf("bad child pid: %v", err)
	}

	clk.Advance(5500 * time.Millisecond)
	select {
	case err := <-doneCh:
		if err != nil {
			t.Fatalf("Run after --final timeout must exit 0, got %v", err)
		}
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("Run did not return promptly after --final timeout (process group not killed)")
	}
	if !strings.Contains(stderr.String(), "not all exported") {
		t.Fatalf("expected not all exported warning on stderr:\n%s", stderr.String())
	}

	// Verify background child process was killed with the process group.
	killDeadline := time.After(2 * time.Second) // clock-bound
	for {
		if err := syscall.Kill(childPID, 0); errors.Is(err, syscall.ESRCH) {
			break
		}
		select {
		case <-killDeadline:
			t.Fatalf("background child pid %d still alive after --final timeout", childPID)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestClose_R6_AC9_FinalExportFailuresIsolateStdoutAndExitZero(t *testing.T) {
	f := newTestFixture(t, "wf-r6-ac9")

	// Baseline stdout with telemetry disabled.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	var baseOut, baseErr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&baseOut, &baseErr)); err != nil {
		t.Fatalf("baseline Run: %v", err)
	}
	if baseErr.Len() != 0 {
		t.Fatalf("baseline stderr not empty: %q", baseErr.String())
	}

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	telemetrytest.Yes(t, f.dir, "http://127.0.0.1:4318", "metadata")
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "500")

	// Case 1: telemetry export --final exits 1
	installStandinTelemetry(t, f.dir, "if [ \"$1 $2 $3\" = \"telemetry export --final\" ]; then echo 'collector down' >&2; exit 1; fi\n")
	var out1, err1 bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&out1, &err1)); err != nil {
		t.Fatalf("failing final export must exit 0, got %v", err)
	}
	if out1.String() != baseOut.String() {
		t.Fatalf("failing final export changed stdout:\ngot:\n%s\nwant:\n%s", out1.String(), baseOut.String())
	}
	if !strings.Contains(err1.String(), "not all exported") || !strings.Contains(err1.String(), "bin/factory telemetry export") || strings.Contains(err1.String(), "Traceback") {
		t.Fatalf("failing final export stderr:\n%s", err1.String())
	}

	// Case 2: telemetry export --final times out on clocktest.Clock
	installStandinTelemetry(t, f.dir, "if [ \"$1 $2 $3\" = \"telemetry export --final\" ]; then sleep 60; fi\n")
	clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	var out2, err2 bytes.Buffer
	opts2 := f.defaultOpts(&out2, &err2)
	opts2.Now = clk.Now
	opts2.After = clk.After
	doneCh := make(chan error, 1)
	go func() {
		_, err := Run(context.Background(), f.dir, opts2)
		doneCh <- err
	}()
	clk.BlockUntil(1)
	clk.Advance(5500 * time.Millisecond)
	if err := <-doneCh; err != nil {
		t.Fatalf("timeout final export must exit 0, got %v", err)
	}
	if out2.String() != baseOut.String() {
		t.Fatalf("timeout final export changed stdout:\ngot:\n%s\nwant:\n%s", out2.String(), baseOut.String())
	}
	if !strings.Contains(err2.String(), "not all exported") || !strings.Contains(err2.String(), "bin/factory telemetry export") || strings.Contains(err2.String(), "Traceback") {
		t.Fatalf("timeout final export stderr:\n%s", err2.String())
	}

	// Case 3: missing bin/factory
	if err := os.Remove(filepath.Join(f.dir, "bin", "factory")); err != nil {
		t.Fatal(err)
	}
	var out3, err3 bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&out3, &err3)); err != nil {
		t.Fatalf("missing bin/factory must exit 0, got %v", err)
	}
	if out3.String() != baseOut.String() {
		t.Fatalf("missing bin/factory changed stdout:\ngot:\n%s\nwant:\n%s", out3.String(), baseOut.String())
	}
	if !strings.Contains(err3.String(), "not all exported") || !strings.Contains(err3.String(), "no bin/factory") || !strings.Contains(err3.String(), "bin/factory telemetry export") || strings.Contains(err3.String(), "Traceback") {
		t.Fatalf("missing bin/factory stderr:\n%s", err3.String())
	}
}

func isolateCloseServeEnv(t *testing.T) {
	t.Helper()
	scratch := t.TempDir()
	home := filepath.Join(scratch, "home")
	claude := filepath.Join(scratch, "claude")
	xdg := filepath.Join(scratch, "xdg")
	lockDir := filepath.Join(scratch, "locks")
	for _, d := range []string{home, claude, xdg, lockDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("XDG_STATE_HOME", xdg)
	t.Setenv("LOCK_DIR", lockDir)
	t.Setenv("HERDR_ENV", "")
	t.Setenv("HERDR_PANE_ID", "")
	t.Setenv("FACTORY_NOTIFY_SILENT", "1")
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	t.Setenv("no_proxy", "127.0.0.1,localhost")
}

func waitForServeDead(t *testing.T, pid int) {
	t.Helper()
	deadline := time.After(5 * time.Second) // clock-bound
	for {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		select {
		case <-deadline:
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("serve pid %d still alive", pid)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestClose_R6_AC10_StopsServeBothTelemetryModes(t *testing.T) {
	builtBin := filepath.Join(t.TempDir(), "factory")
	build := exec.Command("go", "build", "-o", builtBin, "../../cmd/factory")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/factory: %v\n%s", err, out)
	}
	binBytes, err := os.ReadFile(builtBin)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("no_running_serve_leaves_lock_absent", func(t *testing.T) {
		isolateCloseServeEnv(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		t.Setenv("OTEL_SDK_DISABLED", "")

		f := newTestFixture(t, "wf-r6-ac10-absent")
		stateDir := filepath.Join(f.dir, "state")
		if _, err := os.Stat(stateDir); err != nil {
			t.Fatalf("expected state/ directory: %v", err)
		}
		if _, err := os.Stat(filepath.Join(stateDir, "serve.lock")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected state/serve.lock absent before Run: %v", err)
		}

		var stdout, stderr bytes.Buffer
		if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
			t.Fatalf("Run: %v (stderr=%q)", err, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
		if _, err := os.Stat(filepath.Join(stateDir, "serve.lock")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("closing.Run must not create state/serve.lock when serve is not running: %v", err)
		}
	})

	t.Run("telemetry_disabled", func(t *testing.T) {
		isolateCloseServeEnv(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		t.Setenv("OTEL_SDK_DISABLED", "")

		f := newTestFixture(t, "wf-r6-ac10-off")
		binPath := filepath.Join(f.dir, "bin", "factory")
		if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(binPath, binBytes, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = exec.Command(binPath, "serve", "--stop", "--factory", f.dir).CombinedOutput()
		})

		startCmd := exec.Command(binPath, "serve", "--detach", "--factory", f.dir)
		if out, err := startCmd.CombinedOutput(); err != nil {
			t.Fatalf("serve --detach failed: %v\n%s", err, out)
		}
		stateDir := filepath.Join(f.dir, "state")
		pid := serve.ReadServePID(stateDir)
		if pid <= 0 || !serve.ProbeServe(stateDir) {
			t.Fatalf("serve not running after detach: pid=%d held=%v", pid, serve.ProbeServe(stateDir))
		}
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })

		var stdout, stderr bytes.Buffer
		opts := f.defaultOpts(&stdout, &stderr)
		opts.Now = nil // real-process serve.Stop uses real wall clock
		if _, err := Run(context.Background(), f.dir, opts); err != nil {
			t.Fatalf("Run: %v (stderr=%q)", err, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
		waitForServeDead(t, pid)
		if serve.ProbeServe(stateDir) {
			t.Fatal("state/serve.lock still held after close")
		}
		if _, err := os.Stat(filepath.Join(stateDir, "serve.pid")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("state/serve.pid still exists: %v", err)
		}
		if _, err := os.Stat(filepath.Join(stateDir, "telemetry")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("state/telemetry must stay absent when disabled: %v", err)
		}
	})

	t.Run("telemetry_enabled", func(t *testing.T) {
		isolateCloseServeEnv(t)
		col := telemetrytest.NewCollector(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
		t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
		t.Setenv("OTEL_SDK_DISABLED", "")

		f := newTestFixture(t, "wf-r6-ac10-on")
		telemetrytest.Yes(t, f.dir, col.URL, "metadata")
		binPath := filepath.Join(f.dir, "bin", "factory")
		realBin := filepath.Join(f.dir, "bin", "factory-real")
		if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(realBin, binBytes, 0o755); err != nil {
			t.Fatal(err)
		}
		callLog := filepath.Join(t.TempDir(), "factory.calls")
		wrapper := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\nexec %q \"$@\"\n", callLog, realBin)
		if err := os.WriteFile(binPath, []byte(wrapper), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = exec.Command(realBin, "serve", "--stop", "--factory", f.dir).CombinedOutput()
		})

		startCmd := exec.Command(realBin, "serve", "--detach", "--factory", f.dir)
		if out, err := startCmd.CombinedOutput(); err != nil {
			t.Fatalf("serve --detach (enabled) failed: %v\n%s", err, out)
		}
		stateDir := filepath.Join(f.dir, "state")
		telDir := filepath.Join(stateDir, "telemetry")
		pid := serve.ReadServePID(stateDir)
		if pid <= 0 || !serve.ProbeServe(stateDir) || !telemetry.ProbeDaemon(telDir) {
			t.Fatalf("serve/daemon not running after detach: pid=%d serve=%v daemon=%v", pid, serve.ProbeServe(stateDir), telemetry.ProbeDaemon(telDir))
		}
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })

		var stdout, stderr bytes.Buffer
		opts := f.defaultOpts(&stdout, &stderr)
		opts.Now = nil // real-process serve.Stop uses real wall clock
		if _, err := Run(context.Background(), f.dir, opts); err != nil {
			t.Fatalf("Run (enabled): %v (stderr=%q)", err, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
		waitForServeDead(t, pid)
		if serve.ProbeServe(stateDir) || telemetry.ProbeDaemon(telDir) {
			t.Fatalf("locks still held after close: serve=%v daemon=%v", serve.ProbeServe(stateDir), telemetry.ProbeDaemon(telDir))
		}
		if _, err := os.Stat(filepath.Join(stateDir, "serve.pid")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("serve.pid still exists: %v", err)
		}
		if _, err := os.Stat(filepath.Join(telDir, "daemon.pid")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("daemon.pid still exists: %v", err)
		}
		callsRaw, cerr := os.ReadFile(callLog)
		if cerr != nil {
			t.Fatalf("read factory call log: %v", cerr)
		}
		calls := strings.Split(strings.TrimSpace(string(callsRaw)), "\n")
		sawFinalExport := false
		for _, line := range calls {
			if line == "telemetry export --final" {
				sawFinalExport = true
			}
			if strings.HasPrefix(line, "telemetry stop") {
				t.Fatalf("closeTelemetry must stop serve before checking standalone daemon; unexpected call %q (all calls: %q)", line, calls)
			}
		}
		if !sawFinalExport {
			t.Fatalf("expected telemetry export --final in call log, got %q", calls)
		}
		foundRoundClosed := false
		for _, lg := range col.Logs() {
			if body, _ := lg["body"].(map[string]any); body != nil {
				if sv, _ := body["stringValue"].(string); sv == "round closed" {
					foundRoundClosed = true
				}
			}
		}
		if !foundRoundClosed {
			t.Fatalf("collector did not receive round.closed log from telemetry export --final")
		}
		foundRoot := false
		for _, sp := range col.Spans() {
			if name, _ := sp["name"].(string); name == "factory.round" {
				foundRoot = true
			}
		}
		if !foundRoot {
			t.Fatalf("collector did not receive factory.round root span from telemetry export --final")
		}
	})
}

func TestClose_R6_AC11_ServeStopFailureWarningAndExitZero(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")

	t.Run("missing_serve_pid", func(t *testing.T) {
		f := newTestFixture(t, "wf-r6-ac11")
		var baseOut, baseErr bytes.Buffer
		if _, err := Run(context.Background(), f.dir, f.defaultOpts(&baseOut, &baseErr)); err != nil {
			t.Fatalf("baseline Run: %v", err)
		}
		if baseErr.Len() != 0 {
			t.Fatalf("baseline stderr not empty: %q", baseErr.String())
		}

		lk, err := serve.AcquireLock(f.dir)
		if err != nil {
			t.Fatalf("AcquireLock: %v", err)
		}
		defer lk.Release()
		if err := os.Remove(filepath.Join(f.dir, "state", "serve.pid")); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		if _, err := Run(context.Background(), f.dir, f.defaultOpts(&out, &errBuf)); err != nil {
			t.Fatalf("Run must exit 0 on serve stop failure: %v", err)
		}
		if out.String() != baseOut.String() {
			t.Fatalf("stdout changed:\ngot:\n%s\nwant:\n%s", out.String(), baseOut.String())
		}
		lines := strings.Split(strings.TrimSuffix(errBuf.String(), "\n"), "\n")
		if len(lines) != 1 || !strings.Contains(lines[0], "factory serve") {
			t.Fatalf("expected 1 warning line naming factory serve, got %q", errBuf.String())
		}
	})

	t.Run("stuck_lock_timeout_on_injected_clock", func(t *testing.T) {
		t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "500")
		f := newTestFixture(t, "wf-r6-ac11")
		var baseOut, baseErr bytes.Buffer
		if _, err := Run(context.Background(), f.dir, f.defaultOpts(&baseOut, &baseErr)); err != nil {
			t.Fatalf("baseline Run: %v", err)
		}
		if baseErr.Len() != 0 {
			t.Fatalf("baseline stderr not empty: %q", baseErr.String())
		}

		lk, err := serve.AcquireLock(f.dir)
		if err != nil {
			t.Fatalf("AcquireLock: %v", err)
		}
		defer lk.Release()

		deadCmd := exec.Command("sh", "-c", "exit 0")
		if err := deadCmd.Run(); err != nil {
			t.Fatal(err)
		}
		deadPID := deadCmd.Process.Pid
		if err := os.WriteFile(filepath.Join(f.dir, "state", "serve.pid"), []byte(fmt.Sprintf("%d\n", deadPID)), 0o644); err != nil {
			t.Fatal(err)
		}

		clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
		var out, errBuf bytes.Buffer
		opts := f.defaultOpts(&out, &errBuf)
		opts.Now = clk.Now
		opts.After = clk.After

		done := make(chan error, 1)
		go func() {
			_, err := Run(context.Background(), f.dir, opts)
			done <- err
		}()

		// Advance past termWait (500ms + 5s = 5.5s) then killGrace (5s).
		clk.BlockUntil(1)
		clk.Advance(6 * time.Second) // clock-bound
		clk.BlockUntil(1)
		clk.Advance(6 * time.Second) // clock-bound

		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Run must exit 0 on stuck serve lock: %v", err)
			}
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("Run did not finish after injected clock advance")
		}
		if out.String() != baseOut.String() {
			t.Fatalf("stdout changed:\ngot:\n%s\nwant:\n%s", out.String(), baseOut.String())
		}
		lines := strings.Split(strings.TrimSuffix(errBuf.String(), "\n"), "\n")
		if len(lines) != 1 || !strings.Contains(lines[0], "factory serve") {
			t.Fatalf("expected 1 warning line naming factory serve, got %q", errBuf.String())
		}
	})
}
