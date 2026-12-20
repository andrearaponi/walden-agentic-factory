package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func setupLockFactory(t *testing.T) (facDir, lockDir string) {
	t.Helper()
	lockDir = filepath.Join(t.TempDir(), "locks")
	facDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(facDir, "factory.env"), []byte("LOCK_DIR=\""+lockDir+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return facDir, lockDir
}

func runLockCLI(t *testing.T, facDir string, env Env, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	env.Args = args
	env.Stdout = &out
	env.Stderr = &errOut
	if env.Exe == "" {
		env.Exe = filepath.Join(facDir, "bin", "factory")
	}
	code := Main(env)
	return code, out.String(), errOut.String()
}

func TestLock_R1_AC1_VerbatimArgsAfterDash(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	fac, _ := setupLockFactory(t)
	code, stdout, stderr := runLockCLI(t, fac, Env{},
		"lock", "--factory", fac, "plain", "--",
		"sh", "-c", `printf "%s|%s\n" "$1" "$2"`, "sh", "--help", "--factory")
	if code != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if stdout != "--help|--factory\n" {
		t.Fatalf("stdout = %q, want %q", stdout, "--help|--factory\n")
	}
}

func TestLock_R1_AC2_InvalidResourceName(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	fac, lockDir := setupLockFactory(t)
	cases := [][]string{
		{"lock", "--factory", fac},
		{"lock", "--factory", fac, "", "--", "true"},
		{"lock", "--factory", fac, "-bad", "--", "true"},
		{"lock", "--factory", fac, "a/b", "--", "true"},
	}
	for _, argv := range cases {
		code, _, stderr := runLockCLI(t, fac, Env{}, argv...)
		if code != 2 {
			t.Errorf("%v: code=%d, want 2 (stderr=%q)", argv, code, stderr)
		}
		if strings.TrimSpace(stderr) == "" {
			t.Errorf("%v: expected stderr error message", argv)
		}
		if _, err := os.Stat(lockDir); !os.IsNotExist(err) {
			t.Errorf("%v: lock dir %s should remain untouched", argv, lockDir)
		}
	}
}

func TestLock_R1_AC3_WholeSecondsValidation(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	fac, lockDir := setupLockFactory(t)
	// Seed a held lock to confirm invalid options never touch it.
	lp := filepath.Join(lockDir, "held.lock")
	if err := os.MkdirAll(lp, 0o755); err != nil {
		t.Fatal(err)
	}
	ownerPath := filepath.Join(lp, "owner")
	ownerText := "999999 2026-12-10T12:00:00Z /tmp sleep\n"
	if err := os.WriteFile(ownerPath, []byte(ownerText), 0o644); err != nil {
		t.Fatal(err)
	}

	marker := filepath.Join(t.TempDir(), "should-not-run")
	badCases := []struct {
		opt string
		val string
	}{
		{"--timeout", "nope"},
		{"--timeout", "1.5"},
		{"--timeout", ""},
		{"--run-timeout", "nope"},
		{"--poll", "0.5"},
		{"--poll", "0"},
		{"--poll", "-1"},
	}
	for _, tc := range badCases {
		code, _, stderr := runLockCLI(t, fac, Env{},
			"lock", "--factory", fac, "held", tc.opt, tc.val, "--", "sh", "-c", `touch "$1"`, "sh", marker)
		if code != 2 {
			t.Errorf("%s %q: code=%d, want 2 (stderr=%q)", tc.opt, tc.val, code, stderr)
		}
		lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
		re := regexp.MustCompile(`^with-lock: .*` + regexp.QuoteMeta(tc.opt))
		if len(lines) != 1 || !re.MatchString(lines[0]) {
			t.Errorf("%s %q: want 1 stderr line matching %s, got %q", tc.opt, tc.val, re, stderr)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Errorf("%s %q: command ran!", tc.opt, tc.val)
		}
		gotOwner, err := os.ReadFile(ownerPath)
		if err != nil || string(gotOwner) != ownerText {
			t.Errorf("%s %q: holder lock modified: %q (err=%v)", tc.opt, tc.val, gotOwner, err)
		}
	}

	// Leading zero "08" parses as 8s and >9-digit poll clamps to 999999999 without overflow.
	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	// Use our own PID as a live holder on "clamp" so wait asks for 8s (capped by --timeout 08 under --poll 9223372036854775808).
	clampLP := filepath.Join(lockDir, "clamp.lock")
	if err := os.MkdirAll(clampLP, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clampLP, "owner"), []byte(strconv.Itoa(os.Getpid())+" 2026-12-10T12:00:00Z /tmp self\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doneCh := make(chan int, 1)
	go func() {
		code, _, _ := runLockCLI(t, fac, Env{Now: clk.Now, After: clk.After},
			"lock", "--factory", fac, "clamp", "--timeout", "08", "--poll", "9223372036854775808", "--", "true")
		doneCh <- code
	}()
	clk.BlockUntil(1)
	if asked := clk.Asked(); len(asked) != 1 || asked[0] != 8*time.Second { // clock-bound
		t.Fatalf("asked timers = %v, want [8s] (--timeout 08 with clamped --poll)", asked)
	}
	clk.Advance(8 * time.Second) // clock-bound
	if code := <-doneCh; code != 75 {
		t.Fatalf("clamp timeout code = %d, want 75", code)
	}
}

func TestLock_R1_AC4_ModeAndOptionRefusals(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	fac, lockDir := setupLockFactory(t)
	cases := [][]string{
		{"lock", "--factory", fac, "plain", "true"},
		{"lock", "--factory", fac, "plain", "--"},
		{"lock", "--factory", fac, "plain", "--unknown", "--", "true"},
		{"lock", "--factory", fac, "plain", "--recover", "--clear"},
		{"lock", "--factory", fac, "plain", "--recover", "--timeout", "5"},
		{"lock", "--factory", fac, "plain", "--clear", "--run-timeout", "5"},
		{"lock", "--factory", fac, "plain", "--recover", "--poll", "5"},
		{"lock", "--factory", fac, "plain", "--clear", "--", "true"},
		{"lock", "--factory", fac, "plain", "--recover", "extra"},
		{"lock", "--factory", fac, "plain", "extra", "--", "true"},
	}
	for _, argv := range cases {
		code, _, stderr := runLockCLI(t, fac, Env{}, argv...)
		if code != 2 {
			t.Errorf("%v: code=%d, want 2 (stderr=%q)", argv, code, stderr)
		}
		if strings.TrimSpace(stderr) == "" {
			t.Errorf("%v: expected error on stderr", argv)
		}
		if _, err := os.Stat(lockDir); !os.IsNotExist(err) {
			t.Errorf("%v: lock dir should remain untouched", argv)
		}
	}
}

func TestLock_R1_AC5_HelpBeforeDash(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	fac, lockDir := setupLockFactory(t)
	cases := [][]string{
		{"lock", "--help"},
		{"lock", "-h"},
		{"lock", "plain", "--help"},
		{"lock", "plain", "--help", "--", "true"},
	}
	for _, argv := range cases {
		code, stdout, stderr := runLockCLI(t, fac, Env{}, argv...)
		if code != 0 || stderr != "" || !strings.Contains(stdout, "usage: factory lock") {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", argv, code, stdout, stderr)
		}
		if _, err := os.Stat(lockDir); !os.IsNotExist(err) {
			t.Errorf("%v: lock dir touched on help", argv)
		}
	}
}

func TestLock_R1_AC6_HelpAndRoleLists(t *testing.T) {
	f := newFixture(t)
	r := f.ok(noPane, "--help")
	if !strings.Contains(r.stdout, "  lock ") {
		t.Fatalf("factory --help does not list lock:\n%s", r.stdout)
	}
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester", "assistant"} {
		names, usage, example := listed(t, f, role)
		if !contains(names, "lock") {
			t.Errorf("role %s missing lock in help: %v", role, names)
		}
		if !strings.HasPrefix(usage["lock"], "factory lock <resource>") {
			t.Errorf("role %s bad lock usage: %q", role, usage["lock"])
		}
		if !strings.HasPrefix(example["lock"], "factory lock ") || !strings.Contains(example["lock"], " -- ") {
			t.Errorf("role %s bad lock example: %q", role, example["lock"])
		}
	}
}

func TestLock_R1_AC7_NoRoleAndZeroHerdrCalls(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	fac, _ := setupLockFactory(t)
	// No team.tsv, no board/events.jsonl required.
	for _, pane := range []string{"t2", "foreign/t9", ""} {
		t.Setenv("HC_TERMINAL_ID", pane)
		fakeH := herdrtest.NewCore("one")
		code, _, stderr := runLockCLI(t, fac, Env{Herdr: fakeH}, "lock", "--factory", fac, "plain", "--", "true")
		if code != 0 {
			t.Fatalf("pane %q: code=%d stderr=%q", pane, code, stderr)
		}
		if calls := fakeH.Calls(); len(calls) != 0 {
			t.Fatalf("pane %q: factory lock called Herdr: %v", pane, calls)
		}
	}
}

func TestLock_R7_AC5_CLINoSpan(t *testing.T) {
	fac, _ := setupLockFactory(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	cases := []struct {
		argv []string
		want int
	}{
		{[]string{"lock", "--factory", fac, "--help"}, 0},
		{[]string{"lock", "--factory", fac, "-h"}, 0},
		{[]string{"lock", "--factory", fac, "plain", "--timeout", "nope", "--", "true"}, 2},
		{[]string{"lock", "--factory", fac, "plain", "--recover", "--clear"}, 2},
		{[]string{"lock", "--factory", fac, "plain", "true"}, 2},
		{[]string{"lock", "--factory", fac, "a/b", "--", "true"}, 2},
	}
	for _, tc := range cases {
		code, _, _ := runLockCLI(t, fac, Env{}, tc.argv...)
		if code != tc.want {
			t.Errorf("%v: code=%d, want %d", tc.argv, code, tc.want)
		}
	}

	spoolPath := filepath.Join(fac, "state", "telemetry", "events.jsonl")
	if raw, err := os.ReadFile(spoolPath); err == nil && strings.Contains(string(raw), `"lock.run"`) {
		t.Fatalf("CLI help/invalid calls emitted lock.run span:\n%s", raw)
	}
}
