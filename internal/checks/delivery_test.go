package checks

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/walden/waldentest"
)

func writeDeliveryCheck(t *testing.T, factoryDir, file, body string) {
	t.Helper()
	dir := filepath.Join(factoryDir, "checks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestChecks_R5_AC1_DeliveryOrderEnvStdin(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "ok\n"})
	realWT, _ := filepath.EvalSymlinks(wt)
	traceFile := filepath.Join(t.TempDir(), "order.log")

	// Beta sorts before alpha in ASCII byte order (C locale).
	writeDeliveryCheck(t, fac, "Beta.delivery.sh", "cat >/dev/null\necho \"Beta|$ROOT|$(pwd -P)|$*\" >> \""+traceFile+"\"\n")
	writeDeliveryCheck(t, fac, "alpha.delivery.sh", "echo \"alpha|$*\" >> \""+traceFile+"\"\n")
	writeDeliveryCheck(t, fac, "gamma.delivery.sh", "echo \"gamma|$*\" >> \""+traceFile+"\"\n")
	writeDeliveryCheck(t, fac, ".hidden.delivery.sh", "echo 'hidden' >> \""+traceFile+"\"\nexit 1\n")
	writeDeliveryCheck(t, fac, "other.status.sh", "echo 'status' >> \""+traceFile+"\"\nexit 1\n")

	var out, errBuf bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Features: []string{"feat-a"}, Home: "/h/u", User: "u",
		Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 0 || errBuf.Len() != 0 {
		t.Fatalf("code=%d err=%q out=%s", code, errBuf.String(), out.String())
	}
	if !strings.Contains(out.String(), "checks of this factory: Beta alpha gamma") {
		t.Fatalf("missing passed checks clause:\n%s", out.String())
	}
	gotTrace, err := os.ReadFile(traceFile)
	if err != nil {
		t.Fatal(err)
	}
	wantLines := []string{
		"Beta|" + fac + "|" + realWT + "|feat-a",
		"alpha|feat-a",
		"gamma|feat-a",
	}
	if strings.TrimSpace(string(gotTrace)) != strings.Join(wantLines, "\n") {
		t.Fatalf("trace =\n%s\nwant:\n%s", gotTrace, strings.Join(wantLines, "\n"))
	}
}

func TestChecks_R5_AC2_DeliveryRefusalAndSanitizer(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "ok\n"})

	// 15-line refusal: line 1 reason, lines 2..12 detail, 3 more lines omitted.
	writeDeliveryCheck(t, fac, "01-many.delivery.sh", "n=1; while [ $n -le 15 ]; do echo \"line $n\"; n=$((n+1)); done; exit 1\n")
	// Stderr-only refusal.
	writeDeliveryCheck(t, fac, "02-stderr.delivery.sh", "echo 'only on stderr' >&2; exit 1\n")
	// Silent exit 1 uses default reason.
	writeDeliveryCheck(t, fac, "03-silent.delivery.sh", "exit 1\n")
	// 400-byte line 1 cut at 300 bytes; NUL, BEL, ESC, CR, DEL stripped; tab and non-UTF-8 byte preserved.
	writeDeliveryCheck(t, fac, "04-raw.delivery.sh", "printf '\\000\\033[31m%0400d\\007\\177\\r\\nsecond\\tcaf\\351\\000\\177 line\\n' 7; exit 1\n")
	// 250 lines x 100 bytes = 25,000 bytes -> capped at 20,000 bytes (200 lines: 1 reason + 11 detail + 188 more).
	writeDeliveryCheck(t, fac, "05-cap.delivery.sh", "n=1; while [ $n -le 250 ]; do printf 'line %03d %090d\\n' $n 0; n=$((n+1)); done; exit 1\n")

	var out, errBuf bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Home: "/h/u", User: "u",
		Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("code=%d, want 1; err=%q", code, errBuf.String())
	}
	s := out.String()
	for _, want := range []string{
		"REFUSED 01-many: line 1",
		"  line 2",
		"  line 12",
		"  and 3 more line(s), which are not shown",
		"REFUSED 02-stderr: only on stderr\nREFUSED 03-silent:",
		"REFUSED 03-silent: this check of the factory refused the head, and printed no reason",
		"  second\tcaf\xe9 line",
		"REFUSED 05-cap: line 001 ",
		"  and 188 more line(s), which are not shown",
		"REFUSED, 5 finding(s)",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "and 238 more line(s)") {
		t.Errorf("20,000-byte cap did not take effect:\n%s", s)
	}
	for _, badByte := range []byte{0x00, 0x07, 0x0d, 0x1b, 0x7f} {
		if bytes.IndexByte(out.Bytes(), badByte) >= 0 {
			t.Errorf("control byte 0x%02x leaked into stdout", badByte)
		}
	}
	for _, line := range strings.Split(s, "\n") {
		if rest, ok := strings.CutPrefix(line, "REFUSED 04-raw: "); ok {
			if len(rest) != 300 {
				t.Errorf("04-raw reason len = %d, want 300", len(rest))
			}
		}
	}
}

func TestChecks_R5_AC3_DeliveryUncheckedExit2(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "ok\n"})

	checksDir := filepath.Join(fac, "checks")
	if err := os.MkdirAll(filepath.Join(checksDir, "dir.delivery.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(checksDir, "missing-target"), filepath.Join(checksDir, "gone.delivery.sh")); err != nil {
		t.Fatal(err)
	}
	writeDeliveryCheck(t, fac, "e2.delivery.sh", "echo 'bad config'; exit 2\n")
	writeDeliveryCheck(t, fac, "e7.delivery.sh", "printf 'err 1\\nerr 2\\nerr 3\\nerr 4\\nerr 5\\nerr 6\\n'; exit 7\n")
	writeDeliveryCheck(t, fac, "e126.delivery.sh", "exit 126\n")
	writeDeliveryCheck(t, fac, "e127.delivery.sh", "exit 127\n")

	var out, errBuf bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Home: "/h/u", User: "u",
		Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 2 {
		t.Fatalf("code=%d, want 2; out=%s err=%s", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "not checked. Fix in checks/ of the factory: dir e126 e127 e2 e7 gone") {
		t.Fatalf("unexpected unchecked summary:\n%s", out.String())
	}
	errStr := errBuf.String()
	for _, want := range []string{"ended with status 7", "not a file", "  err 1", "  err 4"} {
		if !strings.Contains(errStr, want) {
			t.Errorf("stderr missing %q:\n%s", want, errStr)
		}
	}
	if strings.Contains(errStr, "err 5") || strings.Contains(errStr, "err 6") {
		t.Errorf("stderr exceeded 4 lines on unchecked exit:\n%s", errStr)
	}
}

func TestChecks_R5_AC4_FindingPrecedenceOverUnchecked(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "ok\n"})
	writeDeliveryCheck(t, fac, "01-crash.delivery.sh", "exit 7\n")
	writeDeliveryCheck(t, fac, "02-refuse.delivery.sh", "echo 'nope'; exit 1\n")

	var out, errBuf bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Home: "/h/u", User: "u",
		Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 1 || !strings.Contains(out.String(), "REFUSED, 1 finding(s)") || !strings.Contains(errBuf.String(), "ended with status 7") {
		t.Fatalf("code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
}

func TestChecks_R5_AC5_BackgroundChildNoBlockAndNoTempLeak(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	scratchTmp := t.TempDir()
	t.Setenv("TMPDIR", scratchTmp)
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "ok\n"})
	pidFile := filepath.Join(t.TempDir(), "bg.pid")

	writeDeliveryCheck(t, fac, "bg.delivery.sh", "sleep 60 &\necho $! > \""+pidFile+"\"\necho 'fast exit'\nexit 0\n")
	t.Cleanup(func() {
		if raw, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && pid > 0 {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})

	start := time.Now()
	var out, errBuf bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Home: "/h/u", User: "u",
		Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &errBuf,
	})
	elapsed := time.Since(start)
	if code != 0 || errBuf.Len() != 0 {
		t.Fatalf("code=%d err=%q out=%s", code, errBuf.String(), out.String())
	}
	if elapsed >= 5*time.Second { // clock-bound
		t.Fatalf("Preflight blocked %v on orphaned background child", elapsed)
	}
	entries, err := os.ReadDir(scratchTmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("leftover temp files in TMPDIR: %v", entries)
	}
}

func TestChecks_R8_AC1_PreflightDisabled(t *testing.T) {
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "ok\n"})
	_ = os.WriteFile(filepath.Join(fac, "factory.env"), []byte("OTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n"), 0o644)

	// Empty env var overrides factory.env.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Home: "/h/u", User: "u", Walden: &waldentest.Fake{},
	}); code != 0 {
		t.Fatalf("code=%d", code)
	}
	if _, err := os.Stat(filepath.Join(fac, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatal("state/telemetry should not be created when disabled via empty env")
	}

	// OTEL_SDK_DISABLED=true also disables.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "true")
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Home: "/h/u", User: "u", Walden: &waldentest.Fake{},
	}); code != 0 {
		t.Fatalf("code=%d", code)
	}
	if _, err := os.Stat(filepath.Join(fac, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatal("state/telemetry should not be created when OTEL_SDK_DISABLED=true")
	}
}

func TestChecks_R8_AC4_PreflightTelemetrySpans(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	fac := makeFactoryDir(t)
	realFac, _ := filepath.EvalSymlinks(fac)
	wtItem := filepath.Join(realFac, "wt", "app", "feat-c")
	wtInteg := filepath.Join(realFac, "wt", "app", "_integration")
	for _, p := range []string{wtItem, wtInteg} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		cfg := filepath.Join(t.TempDir(), "gitconfig")
		_ = os.WriteFile(cfg, []byte("[user]\n\tname = t\n\temail = t@example.invalid\n"), 0o644)
		t.Setenv("GIT_CONFIG_GLOBAL", cfg)
		t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
		gitRun(t, p, "init", "-q", "-b", "main")
		commitFiles(t, p, map[string]string{".walden/specs/feat-a/requirements.md": "# R\n"}, "init")
	}
	writeSpoolLog(t, fac, struct{ id, repo, relPath string }{"C", "app", "wt/app/feat-c"})
	// Conflicting STATUS.md must be ignored.
	_ = os.WriteFile(filepath.Join(fac, "board", "STATUS.md"), []byte("| 1 | Z | feat-c | ready | - | - |\n"), 0o644)

	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return now }

	// 1. Passing (exit 0) on item worktree -> item=C, outcome=passed.
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtItem, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Now: nowFn,
	}); code != 0 {
		t.Fatalf("passing run code=%d", code)
	}

	// 2. Refused (exit 1) with 2 findings (uncommitted + failing feature) and "feat-a feat-b".
	_ = os.WriteFile(filepath.Join(wtItem, "dirty.txt"), []byte("x\n"), 0o644)
	fakeRefuse := &waldentest.Fake{
		ReleaseChecks: map[string]waldentest.Result{
			"feat-a": {Out: "Summary: NOT RELEASABLE\n", OK: false},
			"feat-b": {Out: "Summary: RELEASABLE\n", OK: true},
		},
	}
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtItem, Features: []string{"feat-a", "feat-b"}, Home: "/h/u", User: "u",
		Walden: fakeRefuse, Now: nowFn,
	}); code != 1 {
		t.Fatalf("refused run code=%d", code)
	}
	_ = os.Remove(filepath.Join(wtItem, "dirty.txt"))

	// 3. Unchecked (exit 2) with --all and delivery check exiting 3 on _integration -> item omitted.
	writeDeliveryCheck(t, fac, "crash.delivery.sh", "exit 3\n")
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wtInteg, All: true, Home: "/h/u", User: "u",
		Walden: &waldentest.Fake{}, Now: nowFn,
	}); code != 2 {
		t.Fatalf("unchecked run code=%d", code)
	}

	raw, err := os.ReadFile(filepath.Join(fac, "state", "telemetry", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d spool lines, want 3:\n%s", len(lines), raw)
	}

	var r0, r1, r2 map[string]any
	_ = json.Unmarshal([]byte(lines[0]), &r0)
	_ = json.Unmarshal([]byte(lines[1]), &r1)
	_ = json.Unmarshal([]byte(lines[2]), &r2)

	a0 := r0["attrs"].(map[string]any)
	if r0["item"] != "C" || a0["factory.item.id"] != "C" || r0["status"] != "ok" || a0["delivery.outcome"] != "passed" || a0["exit_code"] != float64(0) || a0["delivery.findings"] != float64(0) {
		t.Errorf("span 0 mismatch: %+v", r0)
	}
	if _, hasFeat := a0["delivery.features"]; hasFeat {
		t.Errorf("span 0 should omit delivery.features when none given: %+v", a0)
	}

	a1 := r1["attrs"].(map[string]any)
	if r1["item"] != "C" || r1["status"] != "error" || a1["delivery.outcome"] != "refused" || a1["exit_code"] != float64(1) || a1["delivery.findings"] != float64(2) || a1["delivery.features"] != "feat-a feat-b" {
		t.Errorf("span 1 mismatch: %+v", r1)
	}

	a2 := r2["attrs"].(map[string]any)
	if _, hasItem := r2["item"]; hasItem {
		t.Errorf("span 2 (_integration) must omit item: %+v", r2)
	}
	if _, hasItemAttr := a2["factory.item.id"]; hasItemAttr {
		t.Errorf("span 2 (_integration) must omit factory.item.id: %+v", a2)
	}
	if r2["status"] != "error" || a2["delivery.outcome"] != "unchecked" || a2["exit_code"] != float64(2) || a2["delivery.features"] != "--all" {
		t.Errorf("span 2 mismatch: %+v", r2)
	}

	// 4. Enabled solely via factory.env (OTEL_* unset in process environment).
	facEnv := makeFactoryDir(t)
	_ = os.WriteFile(filepath.Join(facEnv, "factory.env"), []byte("OTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n"), 0o644)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	_ = os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	t.Setenv("OTEL_SDK_DISABLED", "")
	_ = os.Unsetenv("OTEL_SDK_DISABLED")
	if code := Preflight(context.Background(), PreflightOptions{
		Factory: facEnv, Worktree: wtItem, Home: "/h/u", User: "u", Walden: &waldentest.Fake{}, Now: nowFn,
	}); code != 0 {
		t.Fatalf("factory.env-only preflight code=%d", code)
	}
	envSpool, err := os.ReadFile(filepath.Join(facEnv, "state", "telemetry", "events.jsonl"))
	if err != nil || !strings.Contains(string(envSpool), `"name":"delivery.preflight"`) {
		t.Fatalf("factory.env-only preflight did not emit delivery.preflight span: err=%v raw=%q", err, envSpool)
	}
}

func TestChecks_R8_AC5_PreflightRejectedNoSpan(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "ok\n"})

	for _, tc := range []PreflightOptions{
		{Factory: fac, Worktree: ""},
		{Factory: fac, Worktree: wt, All: true, Features: []string{"feat-a"}},
		{Factory: fac, Worktree: wt, Features: []string{"a/b"}},
	} {
		if code := Preflight(context.Background(), tc); code != 2 {
			t.Errorf("expected exit 2, got %d", code)
		}
	}
	if _, err := os.Stat(filepath.Join(fac, "state", "telemetry", "events.jsonl")); !os.IsNotExist(err) {
		t.Fatal("rejected preflight args must not emit any telemetry span")
	}
}

func TestChecks_R8_AC6_PreflightUnwritable(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{"a.txt": "ok\n"})
	// Replace state/telemetry with a regular file so MkdirAll fails.
	if err := os.WriteFile(filepath.Join(fac, "state", "telemetry"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Home: "/h/u", User: "u",
		Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(out.String(), "no local path") || !strings.Contains(errBuf.String(), "state/telemetry") {
		t.Fatalf("passing unwritable: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Refused run also keeps exit 1 and stdout intact while warning on stderr.
	_ = os.WriteFile(filepath.Join(wt, "dirty.txt"), []byte("x\n"), 0o644)
	out.Reset()
	errBuf.Reset()
	code = Preflight(context.Background(), PreflightOptions{
		Factory: fac, Worktree: wt, Home: "/h/u", User: "u",
		Walden: &waldentest.Fake{}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 1 || !strings.Contains(out.String(), "REFUSED, 1 finding(s)") || !strings.Contains(errBuf.String(), "state/telemetry") {
		t.Fatalf("refused unwritable: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}
