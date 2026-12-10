package checks

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/walden/waldentest"
)

type fakeInstaller struct {
	calls []struct{ pkg, gobin, logPath string }
	err   error
}

func (f *fakeInstaller) Install(ctx context.Context, pkg, gobin, logPath string) error {
	f.calls = append(f.calls, struct{ pkg, gobin, logPath string }{pkg: pkg, gobin: gobin, logPath: logPath})
	if f.err != nil {
		return f.err
	}
	if err := os.MkdirAll(gobin, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(gobin, "walden"), []byte("#!/bin/sh\necho walden\n"), 0o755)
}

func TestChecks_R6_AC1_NoSpecsNothingToValidate(t *testing.T) {
	fac := makeFactoryDir(t)
	wt := t.TempDir()
	inst := &fakeInstaller{}
	fakeW := &waldentest.Fake{}
	var out, errBuf bytes.Buffer

	code := ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wt, Walden: fakeW, Installer: inst, Stdout: &out, Stderr: &errBuf,
	})
	if code != 0 || errBuf.Len() != 0 || !strings.Contains(out.String(), "no .walden/specs") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if len(inst.calls) != 0 || len(fakeW.Calls()) != 0 {
		t.Fatalf("expected 0 install/walden calls: inst=%+v walden=%+v", inst.calls, fakeW.Calls())
	}
}

func TestChecks_R6_AC2_WorkflowPinCacheAndGoInstaller(t *testing.T) {
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{
		".walden/specs/alpha/requirements.md": "# R\n",
		".github/workflows/b-second.yml":      "run: go install example.com/second/cmd/walden@v0.99.0\n",
		".github/workflows/a-first.yml":       "run: go install example.com/w/cmd/walden@v0.16.1\n",
	})
	inst := &fakeInstaller{}
	fakeW := &waldentest.Fake{}
	var out, errBuf bytes.Buffer

	// First run installs pinned v0.16.1 (sorted workflow order picks a-first.yml).
	code := ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wt, Walden: fakeW, Installer: inst, Stdout: &out, Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("first run code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	wantGobin := filepath.Join(fac, "tools", "walden-v0.16.1")
	if len(inst.calls) != 1 || inst.calls[0].pkg != "example.com/w/cmd/walden@v0.16.1" || inst.calls[0].gobin != wantGobin {
		t.Fatalf("install calls = %+v", inst.calls)
	}

	// Second run reuses cached binary with zero new install calls.
	code = ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wt, Walden: fakeW, Installer: inst, Stdout: &out, Stderr: &errBuf,
	})
	if code != 0 || len(inst.calls) != 1 {
		t.Fatalf("cache hit failed: code=%d calls=%+v", code, inst.calls)
	}

	// Explicit Version override installs v0.17.0.
	code = ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wt, Version: "v0.17.0", Walden: fakeW, Installer: inst, Stdout: &out, Stderr: &errBuf,
	})
	if code != 0 || len(inst.calls) != 2 || inst.calls[1].pkg != "example.com/w/cmd/walden@v0.17.0" {
		t.Fatalf("override version: code=%d calls=%+v", code, inst.calls)
	}

	// Offline contract test of real GoInstaller with a stub `go` script.
	t.Run("GoInstaller offline contract", func(t *testing.T) {
		stubDir := t.TempDir()
		recFile := filepath.Join(stubDir, "go.rec")
		stubGo := filepath.Join(stubDir, "go")
		script := "#!/bin/sh\n" +
			"printf 'ARGS=%s\\nGOBIN=%s\\nGOFLAGS=%s\\n' \"$*\" \"$GOBIN\" \"$GOFLAGS\" > '" + recFile + "'\n" +
			"echo 'installer stderr note' >&2\n" +
			"mkdir -p \"$GOBIN\"\n" +
			"printf '#!/bin/sh\\necho walden v0.16.1\\n' > \"$GOBIN/walden\"\n" +
			"chmod +x \"$GOBIN/walden\"\n"
		if err := os.WriteFile(stubGo, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		toolsDir := filepath.Join(t.TempDir(), "tools")
		gobin := filepath.Join(toolsDir, "walden-v0.16.1")
		logPath := filepath.Join(toolsDir, "walden-v0.16.1.log")
		var notice bytes.Buffer
		gi := GoInstaller{GoPath: stubGo, Notice: &notice}
		if err := gi.Install(context.Background(), "example.com/w/cmd/walden@v0.16.1", gobin, logPath); err != nil {
			t.Fatalf("GoInstaller.Install: %v", err)
		}
		rec, _ := os.ReadFile(recFile)
		for _, want := range []string{"ARGS=install example.com/w/cmd/walden@v0.16.1", "GOBIN=" + gobin, "GOFLAGS=-mod=mod"} {
			if !strings.Contains(string(rec), want) {
				t.Errorf("go stub record missing %q:\n%s", want, rec)
			}
		}
		logBytes, _ := os.ReadFile(logPath)
		if !strings.Contains(string(logBytes), "installer stderr note") {
			t.Errorf("logPath missing stderr: %q", logBytes)
		}

		// Missing go returns ErrGoUnavailable before creating tools/.
		noTools := filepath.Join(t.TempDir(), "no-tools")
		if err := (GoInstaller{GoPath: filepath.Join(stubDir, "missing-go")}).Install(context.Background(), "m@v1", filepath.Join(noTools, "w"), filepath.Join(noTools, "w.log")); !errors.Is(err, ErrGoUnavailable) {
			t.Fatalf("missing go = %v, want ErrGoUnavailable", err)
		}
		if _, err := os.Stat(noTools); !os.IsNotExist(err) {
			t.Fatal("GoInstaller created tools/ even when go is unavailable")
		}
	})

	// Untrusted workflow pins (leading '-' module or invalid pinnedVer) must be rejected (0 install calls, PATH fallback).
	for _, pinLine := range []string{
		"go install -bad/cmd/walden@v0.16.1\n",
		"go install example.com/cmd/walden@../evil\n",
		"go install example.com/cmd/walden@-flag\n",
	} {
		wtUntrusted := initTestRepo(t, map[string]string{
			".walden/specs/alpha/requirements.md": "# R\n",
			".github/workflows/ci.yml":            pinLine,
		})
		instBad := &fakeInstaller{}
		var bOut, bErr bytes.Buffer
		c := ValidateCI(context.Background(), ValidateCIOptions{
			Factory: fac, Worktree: wtUntrusted, Walden: &waldentest.Fake{}, Installer: instBad, Stdout: &bOut, Stderr: &bErr,
		})
		if c != 0 || len(instBad.calls) != 0 || !strings.Contains(bErr.String(), "NOT the CI's version") {
			t.Errorf("untrusted pin %q: code=%d inst=%+v err=%q", pinLine, c, instBad.calls, bErr.String())
		}
	}
}

func TestChecks_R6_AC3_FallbackToPathWalden(t *testing.T) {
	fac := makeFactoryDir(t)

	// 1. No workflow pin -> warns NOT the CI's version and uses PATH walden.
	wtNoPin := initTestRepo(t, map[string]string{".walden/specs/alpha/requirements.md": "# R\n"})
	fakeW := &waldentest.Fake{PathBinary: "/usr/bin/walden"}
	var out, errBuf bytes.Buffer
	code := ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wtNoPin, Walden: fakeW, Installer: &fakeInstaller{}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(errBuf.String(), "NOT the CI's version") {
		t.Fatalf("no pin: code=%d err=%q", code, errBuf.String())
	}

	// 2. Pin present, go unavailable -> warns and falls back to PATH.
	wtPin := initTestRepo(t, map[string]string{
		".walden/specs/alpha/requirements.md": "# R\n",
		".github/workflows/ci.yml":            "go install example.com/w/cmd/walden@v0.16.1\n",
	})
	out.Reset()
	errBuf.Reset()
	code = ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wtPin, Walden: fakeW, Installer: &fakeInstaller{err: ErrGoUnavailable}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(errBuf.String(), "go is not installed") || !strings.Contains(errBuf.String(), "NOT the CI's version") {
		t.Fatalf("go unavailable: code=%d err=%q", code, errBuf.String())
	}

	// 3. Pin present, go install fails -> names tools/walden-<ver>.log and falls back.
	out.Reset()
	errBuf.Reset()
	code = ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wtPin, Walden: fakeW, Installer: &fakeInstaller{err: errors.New("network off")}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(errBuf.String(), "tools/walden-v0.16.1.log") || !strings.Contains(errBuf.String(), "NOT the CI's version") {
		t.Fatalf("install failed: code=%d err=%q", code, errBuf.String())
	}
}

func TestChecks_R6_AC4_NoWaldenAvailableExit2(t *testing.T) {
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{".walden/specs/alpha/requirements.md": "# R\n"})
	var errBuf bytes.Buffer
	code := ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wt, Walden: &waldentest.Fake{Unavailable: true}, Installer: &fakeInstaller{}, Stderr: &errBuf,
	})
	if code != 2 || !strings.Contains(errBuf.String(), "no walden binary available") {
		t.Fatalf("code=%d err=%q", code, errBuf.String())
	}
}

func TestChecks_R6_AC5_ValidateAllFeaturesSortedAndSummary(t *testing.T) {
	fac := makeFactoryDir(t)
	wt := t.TempDir() // non-git dir to also verify '?' short HEAD fallback
	for _, feat := range []string{"gamma", "alpha", "beta", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(wt, ".walden", "specs", feat), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Plain file in .walden/specs/ must be ignored.
	if err := os.WriteFile(filepath.Join(wt, ".walden", "specs", "notes.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var longErr strings.Builder
	for i := 1; i <= 15; i++ {
		longErr.WriteString("err line " + strconv.Itoa(i) + "\n")
	}
	fakeW := &waldentest.Fake{
		Validations: map[string]waldentest.Result{
			"alpha": {Out: `{"ok":true}`, OK: true},
			"beta":  {Out: longErr.String(), OK: false},
			"gamma": {Out: "gamma failed\n", OK: false},
		},
	}

	var out, errBuf bytes.Buffer
	code := ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wt, Walden: fakeW, Installer: &fakeInstaller{}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("code=%d, want 1; out=%s", code, out.String())
	}

	// Verify sorted order alpha, beta, gamma and CI=true (skipping .hidden and notes.txt).
	var validated []string
	for _, c := range fakeW.Calls() {
		if c.Method == "validate" {
			if !c.CI {
				t.Errorf("validate call for %s missing CI=true", c.Feature)
			}
			validated = append(validated, c.Feature)
		}
	}
	if !reflect.DeepEqual(validated, []string{"alpha", "beta", "gamma"}) {
		t.Fatalf("validated = %v, want [alpha beta gamma]", validated)
	}
	s := out.String()
	for _, want := range []string{"--- beta:\n", "err line 12", "--- gamma:\n", "@ ? with walden v0.16.1: 1 valid, 2 invalid (beta gamma)"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "err line 13") {
		t.Errorf("failure output exceeded 12 lines:\n%s", s)
	}

	// When all pass, exit 0 with 3 valid, 0 invalid.
	fakeAllOK := &waldentest.Fake{}
	out.Reset()
	code = ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wt, Walden: fakeAllOK, Installer: &fakeInstaller{}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(out.String(), "3 valid, 0 invalid") {
		t.Fatalf("all valid: code=%d out=%s", code, out.String())
	}

	// Leading '-' spec directory fails closed without calling Walden, and Validate err != nil fails closed.
	wtGuard := initTestRepo(t, map[string]string{
		".walden/specs/alpha/requirements.md":  "# R\n",
		".walden/specs/-evil/requirements.md":  "# R\n",
		".walden/specs/broken/requirements.md": "# R\n",
	})
	shortSHA := gitRun(t, wtGuard, "rev-parse", "--short", "HEAD")
	fakeGuard := &waldentest.Fake{
		Validations: map[string]waldentest.Result{
			"alpha":  {Out: `{"ok":true}`, OK: true},
			"broken": {Err: errors.New("walden exec boom")},
		},
	}
	out.Reset()
	errBuf.Reset()
	code = ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wtGuard, Walden: fakeGuard, Installer: &fakeInstaller{}, Stdout: &out, Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("guard test code=%d, want 1; out=%s", code, out.String())
	}
	for _, c := range fakeGuard.Calls() {
		if c.Method == "validate" && c.Feature == "-evil" {
			t.Fatalf("Walden.Validate must not be called for leading-dash spec dir -evil")
		}
	}
	gs := out.String()
	for _, want := range []string{
		"--- -evil:\n",
		"--- broken:\nwalden exec boom",
		"@ " + shortSHA + " with walden v0.16.1: 1 valid, 2 invalid (-evil broken)",
	} {
		if !strings.Contains(gs, want) {
			t.Errorf("git/guard summary missing %q:\n%s", want, gs)
		}
	}
}

func TestChecks_R6_AC6_InvalidWorktreeOrVersionExit2(t *testing.T) {
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{".walden/specs/alpha/requirements.md": "# R\n"})
	regFile := filepath.Join(t.TempDir(), "file.txt")
	_ = os.WriteFile(regFile, []byte("x"), 0o644)

	fakeW := &waldentest.Fake{}
	inst := &fakeInstaller{}
	for _, tc := range []ValidateCIOptions{
		{Factory: fac, Worktree: filepath.Join(t.TempDir(), "missing"), Walden: fakeW, Installer: inst},
		{Factory: fac, Worktree: regFile, Walden: fakeW, Installer: inst},
		{Factory: fac, Worktree: wt, Version: "../evil", Walden: fakeW, Installer: inst},
		{Factory: fac, Worktree: wt, Version: "a/b", Walden: fakeW, Installer: inst},
		{Factory: fac, Worktree: wt, Version: "-flag", Walden: fakeW, Installer: inst},
		{Factory: fac, Worktree: t.TempDir(), Version: "../evil", Walden: fakeW, Installer: inst}, // even without .walden/specs
	} {
		var errBuf bytes.Buffer
		tc.Stderr = &errBuf
		if code := ValidateCI(context.Background(), tc); code != 2 || errBuf.Len() == 0 {
			t.Errorf("%+v: code=%d err=%q, want 2 with stderr", tc, code, errBuf.String())
		}
	}
	if len(fakeW.Calls()) != 0 || len(inst.calls) != 0 {
		t.Fatalf("invalid args must make 0 calls: walden=%+v inst=%+v", fakeW.Calls(), inst.calls)
	}
}

func TestChecks_R6_AC7_ReadOnlyWorktreeAndLockFree(t *testing.T) {
	fac := makeFactoryDir(t)
	wt := initTestRepo(t, map[string]string{".walden/specs/alpha/requirements.md": "# R\n"})

	lf, err := os.OpenFile(filepath.Join(fac, "state", "events.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lf.Close()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)

	before := snapshotDirTree(t, wt)
	code := ValidateCI(context.Background(), ValidateCIOptions{
		Factory: fac, Worktree: wt, Walden: &waldentest.Fake{}, Installer: &fakeInstaller{},
	})
	if code != 0 {
		t.Fatalf("code=%d, want 0", code)
	}
	if !reflect.DeepEqual(before, snapshotDirTree(t, wt)) {
		t.Fatal("worktree modified during ValidateCI")
	}
}
