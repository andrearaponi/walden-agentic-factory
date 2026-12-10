package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/walden/waldentest"
)

type stubGoInstaller struct {
	calls []string
}

func (s *stubGoInstaller) Install(ctx context.Context, pkg, gobin, logPath string) error {
	s.calls = append(s.calls, pkg)
	if err := os.MkdirAll(gobin, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(gobin, "walden"), []byte("#!/bin/sh\necho walden v0.16.1\n"), 0o755)
}

func TestChecks_R4_AC5_CLIPreflightWrongArgs(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f := newFixture(t)
	wt := f.itemA()
	marker := filepath.Join(t.TempDir(), "delivery-ran")
	if err := os.MkdirAll(f.at("checks"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.write(f.at("checks", "guard.delivery.sh"), "touch \""+marker+"\"\n")

	for _, call := range [][]string{
		{"preflight", wt, "feat-a", "--all", "--factory", f.dir},
		{"preflight", wt, "--factory", f.dir, "--", "-bad"},
		{"preflight", wt, "a/b", "--factory", f.dir},
		{"preflight", "", "--factory", f.dir},
	} {
		code, stdout, stderr := runCLI(t, Env{
			Args:   call,
			Exe:    f.at("bin", "factory"),
			Walden: f.walden,
		})
		if code != 2 || stdout != "" || !strings.Contains(stderr, "usage: factory preflight") {
			t.Errorf("%v: code=%d stdout=%q stderr=%q, want exit 2 with usage", call, code, stdout, stderr)
		}
	}
	if len(f.walden.Calls()) != 0 {
		t.Fatalf("wrong args must make 0 Walden calls: %+v", f.walden.Calls())
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("delivery check ran on wrong preflight args")
	}
}

func TestChecks_R6_AC6_CLIValidateCIInvalidArgs(t *testing.T) {
	f := newFixture(t)
	wt := f.itemA()
	f.write(filepath.Join(wt, ".walden", "specs", "alpha", "requirements.md"), "# R\n")
	regFile := filepath.Join(t.TempDir(), "file.txt")
	_ = os.WriteFile(regFile, []byte("x"), 0o644)
	inst := &stubGoInstaller{}

	for _, call := range [][]string{
		{"validate-ci", wt, "", "--factory", f.dir},
		{"validate-ci", wt, "../evil", "--factory", f.dir},
		{"validate-ci", wt, ".", "--factory", f.dir},
		{"validate-ci", wt, "..", "--factory", f.dir},
		{"validate-ci", wt, "a/b", "--factory", f.dir},
		{"validate-ci", wt, "--factory", f.dir, "--", "-flag"},
		{"validate-ci", filepath.Join(t.TempDir(), "missing"), "--factory", f.dir},
		{"validate-ci", regFile, "--factory", f.dir},
	} {
		code, stdout, stderr := runCLI(t, Env{
			Args:        call,
			Exe:         f.at("bin", "factory"),
			Walden:      f.walden,
			GoInstaller: inst,
		})
		if code != 2 || stdout != "" || stderr == "" {
			t.Errorf("%v: code=%d stdout=%q stderr=%q, want exit 2 with stderr", call, code, stdout, stderr)
		}
	}
	if len(inst.calls) != 0 || len(f.walden.Calls()) != 0 {
		t.Fatalf("invalid validate-ci args made calls: inst=%+v walden=%+v", inst.calls, f.walden.Calls())
	}
}

func TestChecks_R7_AC1_HelpFlags(t *testing.T) {
	f := newFixture(t)
	before := treeChecksums(t, f.dir)
	for _, cmd := range []string{"approve", "preflight", "validate-ci"} {
		for _, flag := range []string{"--help", "-h"} {
			code, stdout, stderr := runCLI(t, Env{
				Args: []string{cmd, flag},
				Exe:  f.at("bin", "factory"),
			})
			if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "usage: factory "+cmd) {
				t.Errorf("%s %s: code=%d stdout=%q stderr=%q", cmd, flag, code, stdout, stderr)
			}
		}
	}
	after := treeChecksums(t, f.dir)
	if len(before) != len(after) {
		t.Fatal("help modified factory folder")
	}
	for k, v := range before {
		if after[k] != v {
			t.Fatalf("help modified %s", k)
		}
	}
}

func TestChecks_R7_AC2_HelpRoleListsAndExamples(t *testing.T) {
	f := newFixture(t)

	// factory --help lists approve, preflight, and validate-ci.
	code, stdout, stderr := runCLI(t, Env{Args: []string{"--help"}, Exe: f.at("bin", "factory")})
	if code != 0 || stderr != "" {
		t.Fatalf("--help: code=%d stderr=%q", code, stderr)
	}
	for _, want := range []string{"approve", "preflight", "validate-ci"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("factory --help missing %q", want)
		}
	}

	// spec lists approve without --by; assistant lists approve with --by; other 4 omit approve.
	// All 6 roles list preflight and validate-ci with valid examples.
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester", "assistant"} {
		names, usage, ex := listed(t, f, role)
		if !contains(names, "preflight") || !contains(names, "validate-ci") {
			t.Errorf("role %s missing preflight/validate-ci: %v", role, names)
		}
		hasApprove := contains(names, "approve")
		wantApprove := role == "spec" || role == "assistant"
		if hasApprove != wantApprove {
			t.Errorf("role %s hasApprove=%v want %v", role, hasApprove, wantApprove)
		}
		if role == "spec" && strings.Contains(usage["approve"], "--by") {
			t.Errorf("factory help spec must omit --by from approve usage: %q", usage["approve"])
		}
		if role == "assistant" && !strings.Contains(usage["approve"], "--by") {
			t.Errorf("factory help assistant must include --by in approve usage: %q", usage["approve"])
		}
		for _, name := range []string{"preflight", "validate-ci"} {
			if !strings.HasPrefix(ex[name], "factory "+name) {
				t.Errorf("role %s %s example = %q", role, name, ex[name])
			}
			f.ok(noPane, append(words(ex[name])[1:], "--help")...)
		}
	}
}

func TestChecks_R7_AC3_AnyCallerNoHerdrAndForwarding(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	f := newFixture(t)
	wt := f.itemA()
	f.write(filepath.Join(wt, ".walden", "specs", "alpha", "requirements.md"), "# R\n")
	f.write(filepath.Join(wt, ".github", "workflows", "ci.yml"), "go install example.com/w/cmd/walden@v0.16.1\n")
	f.gitIn(wt, "add", ".")
	f.gitIn(wt, "commit", "-q", "-m", "add spec and workflow")

	fixedNow := time.Date(2026, 12, 9, 15, 30, 0, 123456000, time.UTC)

	for _, pane := range []string{pSpec, "w9:p9", ""} {
		t.Setenv("HERDR_PANE_ID", pane)
		fakeH := &herdrtest.Fake{}
		fakeW := &waldentest.Fake{}
		inst := &stubGoInstaller{}

		// preflight: forwards Now, Walden, zero Herdr calls.
		code, stdout, stderr := runCLI(t, Env{
			Args:   []string{"preflight", wt, "--all", "--factory", f.dir},
			Exe:    f.at("bin", "factory"),
			Herdr:  fakeH,
			Walden: fakeW,
			Now:    func() time.Time { return fixedNow },
		})
		if code != 0 || stderr != "" || !strings.Contains(stdout, "RELEASABLE") {
			t.Fatalf("pane %q preflight: code=%d stdout=%q stderr=%q", pane, code, stdout, stderr)
		}
		if len(fakeH.Calls()) != 0 {
			t.Fatalf("pane %q preflight called Herdr: %+v", pane, fakeH.Calls())
		}

		// validate-ci: forwards GoInstaller, Walden, zero Herdr calls.
		code, stdout, stderr = runCLI(t, Env{
			Args:        []string{"validate-ci", wt, "--factory", f.dir},
			Exe:         f.at("bin", "factory"),
			Herdr:       fakeH,
			Walden:      fakeW,
			GoInstaller: inst,
		})
		if code != 0 || stderr != "" || !strings.Contains(stdout, "1 valid, 0 invalid") {
			t.Fatalf("pane %q validate-ci: code=%d stdout=%q stderr=%q", pane, code, stdout, stderr)
		}
		if len(fakeH.Calls()) != 0 {
			t.Fatalf("pane %q validate-ci called Herdr: %+v", pane, fakeH.Calls())
		}
	}

	// Verify Env.Now was forwarded into delivery.preflight spool timestamps.
	raw, err := os.ReadFile(f.at("state", "telemetry", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	firstLine, _, _ := strings.Cut(string(raw), "\n")
	var rec map[string]any
	dec := json.NewDecoder(strings.NewReader(firstLine))
	dec.UseNumber()
	if err := dec.Decode(&rec); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(rec["start"].(json.Number)), ".123456") {
		t.Fatalf("Env.Now not forwarded into delivery.preflight start: %v", rec["start"])
	}
}

func TestChecks_R7_AC4_WrongCallsExit2(t *testing.T) {
	f := newFixture(t)
	wt := f.itemA()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"preflight"}, "usage: factory preflight"},
		{[]string{"preflight", wt, "--unknown"}, "usage: factory preflight"},
		{[]string{"validate-ci"}, "usage: factory validate-ci"},
		{[]string{"validate-ci", wt, "v0.16.1", "extra"}, "usage: factory validate-ci"},
		{[]string{"approve", "A"}, "usage: factory approve"},
		{[]string{"approve", "A", "design", "--unknown"}, "usage: factory approve"},
	} {
		code, stdout, stderr := runCLI(t, Env{Args: tc.args, Exe: f.at("bin", "factory")})
		if code != 2 || stdout != "" || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: code=%d stdout=%q stderr=%q, want exit 2 with %q", tc.args, code, stdout, stderr, tc.want)
		}
	}
}

func TestChecks_R8_AC5_CLIPreflightRejected(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")
	f := newFixture(t)
	wt := f.itemA()

	for _, call := range [][]string{
		{"preflight", "--factory", f.dir},
		{"preflight", "--help", "--factory", f.dir},
		{"preflight", "-h", "--factory", f.dir},
		{"preflight", wt, "--unknown", "--factory", f.dir},
		{"preflight", wt, "feat-a", "--all", "--factory", f.dir},
		{"preflight", wt, "a/b", "--factory", f.dir},
	} {
		_, _, _ = runCLI(t, Env{Args: call, Exe: f.at("bin", "factory"), Walden: f.walden})
	}
	if _, err := os.Stat(f.at("state", "telemetry", "events.jsonl")); !os.IsNotExist(err) {
		t.Fatal("rejected CLI preflight calls must emit zero telemetry spans")
	}
}

func TestChecks_EndToEnd_Binary(t *testing.T) {
	f := newFixture(t)
	bin := buildFactoryBinary(t, filepath.Join(t.TempDir(), "factory"))
	wt := f.itemA()
	specifyFeature(f, wt, "feat-rev")
	f.write(filepath.Join(wt, ".walden", "evidence", "feat-rev.json"), "{}\n")
	f.write(filepath.Join(wt, ".github", "workflows", "ci.yml"), "go install example.com/w/cmd/walden@v0.16.1\n")
	f.gitIn(wt, "add", ".")
	f.gitIn(wt, "commit", "-q", "-m", "add evidence and workflow")

	f.readRound("design", at(f.head(wt)))
	f.assigned("A", "wf-spec", "design", "")

	// Stub walden on PATH (plus cached CI walden in tools/walden-v0.16.1/walden).
	stubBinDir := t.TempDir()
	staleFlag := filepath.Join(t.TempDir(), "stale.flag")
	ciRecFile := filepath.Join(t.TempDir(), "ci.rec")
	waldenStub := "#!/bin/sh\n" +
		"case \"$1\" in\n" +
		"  version) echo 'walden v0.16.1'; exit 0 ;;\n" +
		"  status)\n" +
		"    echo '{\"ok\":true,\"result\":{\"documents\":[{\"name\":\"requirements.md\",\"status\":\"approved\",\"fresh\":true},{\"name\":\"design.md\",\"status\":\"in-review\",\"fresh\":false}]}}'\n" +
		"    exit 0 ;;\n" +
		"  review)\n" +
		"    echo 'Summary: approved'\n" +
		"    exit 0 ;;\n" +
		"  release)\n" +
		"    if [ -f '" + staleFlag + "' ]; then\n" +
		"      echo 'Summary: NOT RELEASABLE — 1 blocker(s)'\n" +
		"      echo '- feat-rev: chain=pass evidence=FAIL'\n" +
		"      exit 1\n" +
		"    fi\n" +
		"    echo 'Summary: RELEASABLE'\n" +
		"    exit 0 ;;\n" +
		"  validate)\n" +
		"    printf 'CI=%s ARGS=%s\\n' \"$CI\" \"$*\" >> '" + ciRecFile + "'\n" +
		"    echo '{\"ok\":true}'\n" +
		"    exit 0 ;;\n" +
		"esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(stubBinDir, "walden"), []byte(waldenStub), 0o755); err != nil {
		t.Fatal(err)
	}
	cachedDir := f.at("tools", "walden-v0.16.1")
	if err := os.MkdirAll(cachedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cachedDir, "walden"), []byte(waldenStub), 0o755); err != nil {
		t.Fatal(err)
	}

	// Real delivery check that passes cleanly.
	if err := os.MkdirAll(f.at("checks"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.write(f.at("checks", "gate.delivery.sh"), "exit 0\n")

	baseEnv := func(extra ...string) []string {
		env := append([]string{}, os.Environ()...)
		filtered := make([]string, 0, len(env)+len(extra)+4)
		for _, kv := range env {
			if strings.HasPrefix(kv, "PATH=") || strings.HasPrefix(kv, "HERDR_PANE_ID=") ||
				strings.HasPrefix(kv, "OTEL_EXPORTER_OTLP_ENDPOINT=") || strings.HasPrefix(kv, "OTEL_SDK_DISABLED=") {
				continue
			}
			filtered = append(filtered, kv)
		}
		filtered = append(filtered, "PATH="+stubBinDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		return append(filtered, extra...)
	}

	runBin := func(env []string, args ...string) (int, string, string) {
		cmd := exec.Command(bin, args...)
		cmd.Env = env
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		err := cmd.Run()
		code := 0
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				code = exitErr.ExitCode()
			} else {
				t.Fatalf("exec %v: %v", args, err)
			}
		}
		return code, outBuf.String(), errBuf.String()
	}

	// 1. factory approve as holding spec with --feature (telemetry enabled).
	code, out, errOut := runBin(baseEnv("HERDR_PANE_ID="+pSpec, "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318", "OTEL_SDK_DISABLED="),
		"approve", "A", "design", "--feature", "feat-rev", "--factory", f.dir)
	if code != 0 || errOut != "" || !strings.Contains(out, "approved A (feat-rev, design); nothing was committed") {
		t.Fatalf("binary approve: code=%d out=%q err=%q", code, out, errOut)
	}

	// 2. factory preflight clean with telemetry disabled -> exit 0 and read-only tree snapshots.
	beforeWT := treeChecksums(t, wt)
	beforeFac := treeChecksums(t, f.dir)
	code, out, errOut = runBin(baseEnv("OTEL_EXPORTER_OTLP_ENDPOINT=", "OTEL_SDK_DISABLED="),
		"preflight", wt, "feat-rev", "--factory", f.dir)
	if code != 0 || errOut != "" || !strings.Contains(out, "RELEASABLE for feat-rev") || !strings.Contains(out, "checks of this factory: gate") {
		t.Fatalf("binary preflight clean: code=%d out=%q err=%q", code, out, errOut)
	}
	if !reflect.DeepEqual(beforeWT, treeChecksums(t, wt)) || !reflect.DeepEqual(beforeFac, treeChecksums(t, f.dir)) {
		t.Fatal("preflight modified worktree or factory while telemetry was disabled")
	}

	// 3. factory preflight with telemetry enabled -> appends delivery.preflight span.
	code, out, errOut = runBin(baseEnv("OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318", "OTEL_SDK_DISABLED="),
		"preflight", wt, "feat-rev", "--factory", f.dir)
	if code != 0 || errOut != "" {
		t.Fatalf("binary preflight telemetry: code=%d out=%q err=%q", code, out, errOut)
	}

	// 4. factory validate-ci with cached binary verifying CI=true.
	code, out, errOut = runBin(baseEnv("OTEL_EXPORTER_OTLP_ENDPOINT="),
		"validate-ci", wt, "--factory", f.dir)
	if code != 0 || errOut != "" || !strings.Contains(out, "1 valid, 0 invalid") {
		t.Fatalf("binary validate-ci: code=%d out=%q err=%q", code, out, errOut)
	}
	ciRec, _ := os.ReadFile(ciRecFile)
	if !strings.Contains(string(ciRec), "CI=true ARGS=validate feat-rev --all --json") {
		t.Fatalf("validate-ci did not pass CI=true: %q", ciRec)
	}

	// 5. Dirty + local-path leak + stale evidence -> exit 1; invalid args -> exit 2.
	f.write(filepath.Join(wt, "leak.txt"), f.dir+"/secret\n")
	f.gitIn(wt, "add", "leak.txt")
	f.gitIn(wt, "commit", "-q", "-m", "leak after evidence")
	f.write(filepath.Join(wt, "dirty.txt"), "uncommitted\n")
	_ = os.WriteFile(staleFlag, []byte("1"), 0o644)
	code, out, _ = runBin(baseEnv("OTEL_EXPORTER_OTLP_ENDPOINT="),
		"preflight", wt, "feat-rev", "--factory", f.dir)
	if code != 1 || !strings.Contains(out, "REFUSED uncommitted:") || !strings.Contains(out, "REFUSED local paths:") ||
		!strings.Contains(out, "REFUSED evidence:") || !strings.Contains(out, "its evidence is of") {
		t.Fatalf("binary preflight refused: code=%d out=%s", code, out)
	}
	code, _, errOut = runBin(baseEnv("OTEL_EXPORTER_OTLP_ENDPOINT="), "preflight", wt, "a/b", "--factory", f.dir)
	if code != 2 || !strings.Contains(errOut, "usage: factory preflight") {
		t.Fatalf("binary preflight wrong args: code=%d err=%q", code, errOut)
	}
	code, _, _ = runBin(baseEnv("OTEL_EXPORTER_OTLP_ENDPOINT="), "validate-ci", filepath.Join(t.TempDir(), "missing"), "--factory", f.dir)
	if code != 2 {
		t.Fatalf("binary validate-ci missing dir: code=%d want 2", code)
	}

	// 6. Verify both spool spans via python3 -B scripts/telemetry_record.py#parse_line when present.
	spoolPath := f.at("state", "telemetry", "events.jsonl")
	spoolRaw, err := os.ReadFile(spoolPath)
	if err != nil {
		t.Fatal(err)
	}
	spoolLines := strings.Split(strings.TrimSuffix(string(spoolRaw), "\n"), "\n")
	if len(spoolLines) != 2 {
		t.Fatalf("got %d spool lines, want 2:\n%s", len(spoolLines), spoolRaw)
	}
	repoRoot := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(repoRoot, "scripts", "telemetry_record.py")); err == nil {
		pyCode := "import sys; sys.path.insert(0, sys.argv[1]); import telemetry_record\n" +
			"lines = [l for l in open(sys.argv[2], 'rb').read().splitlines() if l]\n" +
			"parsed = [telemetry_record.parse_line(l) for l in lines]\n" +
			"assert all(p is not None for p in parsed), parsed\n" +
			"names = [p['name'] for p in parsed]\n" +
			"assert names == ['walden.approve', 'delivery.preflight'], names\n"
		cmd := exec.Command("python3", "-B", "-c", pyCode, filepath.Join(repoRoot, "scripts"), spoolPath)
		if pyOut, pyErr := cmd.CombinedOutput(); pyErr != nil {
			t.Fatalf("telemetry_record.py rejected E2E spool: %v\n%s", pyErr, pyOut)
		}
	}
}
