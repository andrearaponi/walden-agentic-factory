package cli

import (
	"bytes"
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

type cliFakeDesktop struct {
	osaCalls  int
	sendCalls int
	osaErr    error
	sendErr   error
}

func (d *cliFakeDesktop) OSAScript(context.Context, string, string) error {
	d.osaCalls++
	return d.osaErr
}

func (d *cliFakeDesktop) NotifySend(context.Context, string, string) error {
	d.sendCalls++
	return d.sendErr
}

func cliUnsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}

func cliIsolateNotifyEnv(t *testing.T) {
	t.Helper()
	cliUnsetEnv(t, "FACTORY_NOTIFY_SILENT")
	cliUnsetEnv(t, "HERDR_ENV")
	cliUnsetEnv(t, "HERDR_PANE_ID")
	cliUnsetEnv(t, "OTEL_EXPORTER_OTLP_ENDPOINT")
	cliUnsetEnv(t, "OTEL_SDK_DISABLED")
	cliUnsetEnv(t, "FACTORY_OTEL_CAPTURE")
}

func cliGitSentinel(t *testing.T) string {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "git-called")
	script := "#!" + sh + "\ntouch '" + marker + "'\nexit 99\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+filepath.Dir(sh))
	return marker
}

func cliMakeBareAndClone(t *testing.T) (bare, checkout string) {
	t.Helper()
	run := func(dir string, argv ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir}, argv...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", argv, err, out)
		}
	}
	root := t.TempDir()
	bare = filepath.Join(root, "remote.git")
	run(root, "init", "--bare", "-b", "main", bare)
	seed := filepath.Join(root, "seed")
	run(root, "clone", bare, seed)
	if err := os.WriteFile(filepath.Join(seed, "a.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "add", "a.txt")
	run(seed, "commit", "-m", "initial")
	run(seed, "push", "-u", "origin", "main")
	checkout = filepath.Join(root, "checkout")
	run(root, "clone", bare, checkout)
	return bare, checkout
}

func TestWorktreeNotify_CLI_MissingFactory(t *testing.T) {
	cliIsolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	base := t.TempDir()
	missing := filepath.Join(base, "no-such-factory")
	regFile := filepath.Join(base, "file-factory")
	if err := os.WriteFile(regFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitMarker := cliGitSentinel(t)

	for _, target := range []string{missing, regFile} {
		calls := [][]string{
			{"worktree", "main", "--factory", target, "app", base},
			{"worktree", "add", "--factory", target, "app", base, "feat-a"},
			{"worktree", "integration", "--factory", target, "app", base},
			{"worktree", "list", "--factory", target},
			{"notify", "--factory", target, "Title", "Body"},
		}
		for _, argv := range calls {
			var out, errOut bytes.Buffer
			hf := &herdrtest.Fake{}
			df := &cliFakeDesktop{}
			code := Main(Env{
				Args:    argv,
				Stdout:  &out,
				Stderr:  &errOut,
				Exe:     filepath.Join(base, "bin", "factory"),
				Herdr:   hf,
				Desktop: df,
			})
			if code != 1 {
				t.Errorf("%v: exit=%d, want 1 (stderr=%q)", argv, code, errOut.String())
			}
			if out.Len() != 0 {
				t.Errorf("%v: stdout=%q, want empty", argv, out.String())
			}
			if !strings.Contains(errOut.String(), target) {
				t.Errorf("%v: stderr=%q, want target path %q", argv, errOut.String(), target)
			}
			if len(hf.Calls()) != 0 || df.osaCalls != 0 || df.sendCalls != 0 {
				t.Errorf("%v: invoked notifiers despite missing factory", argv)
			}
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("missing factory directory was created")
	}
	if _, err := os.Stat(gitMarker); !os.IsNotExist(err) {
		t.Fatalf("git was invoked despite missing factory directory")
	}
}

func TestWorktreeNotify_R2_AC5_InvalidSegmentsAndOptions(t *testing.T) {
	fac := t.TempDir()
	checkout := t.TempDir()
	gitMarker := cliGitSentinel(t)

	cases := [][]string{
		{"worktree", "main", "--factory", fac, "../escape", checkout},
		{"worktree", "main", "--factory", fac, "a/b", checkout},
		{"worktree", "main", "--factory", fac, ".", checkout},
		{"worktree", "main", "--factory", fac, "..", checkout},
		{"worktree", "main", "--factory", fac, "-bad", checkout},
		{"worktree", "main", "--factory", fac, "--", "-bad", checkout},
		{"worktree", "main", "--factory", fac, "app", checkout, "--base", ""},
		{"worktree", "main", "--factory", fac, "app", checkout, "--base", "-x"},
		{"worktree", "add", "--factory", fac, "app", checkout, "../escape"},
		{"worktree", "add", "--factory", fac, "app", checkout, "a/b"},
		{"worktree", "add", "--factory", fac, "app", checkout, "."},
		{"worktree", "add", "--factory", fac, "app", checkout, ".."},
		{"worktree", "add", "--factory", fac, "--", "app", checkout, "-bad"},
		{"worktree", "add", "--factory", fac, "app", checkout, "feat", "--base", ""},
		{"worktree", "add", "--factory", fac, "app", checkout, "feat", "--base", "-x"},
		{"worktree", "add", "--factory", fac, "app", checkout, "feat", "--branch", ""},
		{"worktree", "add", "--factory", fac, "app", checkout, "feat", "--branch", "-x"},
		{"worktree", "integration", "--factory", fac, "../escape", checkout},
		{"worktree", "integration", "--factory", fac, "app", checkout, "--base", ""},
		{"worktree", "integration", "--factory", fac, "app", checkout, "--base", "-x"},
		{"worktree", "integration", "--factory", fac, "app", checkout, "--branch", ""},
		{"worktree", "integration", "--factory", fac, "app", checkout, "--branch", "-x"},
	}

	for _, argv := range cases {
		var out, errOut bytes.Buffer
		code := Main(Env{
			Args:   argv,
			Stdout: &out,
			Stderr: &errOut,
			Exe:    filepath.Join(fac, "bin", "factory"),
		})
		if code != 2 {
			t.Errorf("%v: exit=%d, want 2 (stderr=%q)", argv, code, errOut.String())
		}
		if out.Len() != 0 {
			t.Errorf("%v: stdout=%q, want empty", argv, out.String())
		}
		if !strings.Contains(errOut.String(), "usage: factory worktree") {
			t.Errorf("%v: stderr=%q, want usage", argv, errOut.String())
		}
	}
	if _, err := os.Stat(gitMarker); !os.IsNotExist(err) {
		t.Fatalf("git was invoked on invalid argument/option")
	}
	if _, err := os.Stat(filepath.Join(fac, "wt")); !os.IsNotExist(err) {
		t.Fatalf("wt/ was created on invalid argument/option")
	}
}

func TestWorktreeNotify_R6_AC6_NoLogOrSpoolOnErrorOrHelp(t *testing.T) {
	cliIsolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	fac := t.TempDir()
	missing := filepath.Join(t.TempDir(), "missing")
	cases := []struct {
		argv     []string
		wantExit int
	}{
		{[]string{"notify", "--factory", fac}, 2},
		{[]string{"notify", "--factory", fac, ""}, 2},
		{[]string{"notify", "--factory", fac, "--unknown", "title"}, 2},
		{[]string{"notify", "--factory", missing, "title", "body"}, 1},
		{[]string{"notify", "--factory", fac, "--help"}, 0},
		{[]string{"notify", "--factory", fac, "-h"}, 0},
	}

	for _, tc := range cases {
		var out, errOut bytes.Buffer
		hf := &herdrtest.Fake{}
		df := &cliFakeDesktop{}
		code := Main(Env{
			Args:    tc.argv,
			Stdout:  &out,
			Stderr:  &errOut,
			Exe:     filepath.Join(fac, "bin", "factory"),
			Herdr:   hf,
			Desktop: df,
		})
		if code != tc.wantExit {
			t.Errorf("%v: exit=%d, want %d (stderr=%q)", tc.argv, code, tc.wantExit, errOut.String())
		}
		if len(hf.Calls()) != 0 || df.osaCalls != 0 || df.sendCalls != 0 {
			t.Errorf("%v: invoked notifiers", tc.argv)
		}
	}
	if _, err := os.Stat(filepath.Join(fac, "state", "notifications.log")); !os.IsNotExist(err) {
		t.Fatalf("state/notifications.log should not exist")
	}
	if _, err := os.Stat(filepath.Join(fac, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry should not exist")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("missing factory dir should not exist")
	}
}

func TestWorktreeNotify_R7_AC1_HelpFormsAndMissingFactory(t *testing.T) {
	cliIsolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	gitMarker := cliGitSentinel(t)

	missing := filepath.Join(t.TempDir(), "does-not-exist")
	helpCases := []struct {
		argv      []string
		wantUsage string
	}{
		{[]string{"worktree", "--help"}, "usage: factory worktree <command> [options]"},
		{[]string{"worktree", "-h"}, "usage: factory worktree <command> [options]"},
		{[]string{"worktree", "--factory", missing, "--help"}, "usage: factory worktree <command> [options]"},
		{[]string{"worktree", "--factory", missing, "-h"}, "usage: factory worktree <command> [options]"},
		{[]string{"worktree", "--factory=" + missing, "--help"}, "usage: factory worktree <command> [options]"},
		{[]string{"worktree", "--help", "--factory", missing}, "usage: factory worktree <command> [options]"},
		{[]string{"worktree", "main", "--help"}, "usage: factory worktree main "},
		{[]string{"worktree", "main", "-h"}, "usage: factory worktree main "},
		{[]string{"worktree", "main", "--factory", missing, "--help"}, "usage: factory worktree main "},
		{[]string{"worktree", "add", "--help"}, "usage: factory worktree add "},
		{[]string{"worktree", "add", "-h"}, "usage: factory worktree add "},
		{[]string{"worktree", "add", "--factory", missing, "--help"}, "usage: factory worktree add "},
		{[]string{"worktree", "integration", "--help"}, "usage: factory worktree integration "},
		{[]string{"worktree", "integration", "-h"}, "usage: factory worktree integration "},
		{[]string{"worktree", "integration", "--factory", missing, "--help"}, "usage: factory worktree integration "},
		{[]string{"worktree", "list", "--help"}, "usage: factory worktree list"},
		{[]string{"worktree", "list", "-h"}, "usage: factory worktree list"},
		{[]string{"worktree", "list", "--factory", missing, "--help"}, "usage: factory worktree list"},
		{[]string{"notify", "--help"}, "usage: factory notify "},
		{[]string{"notify", "-h"}, "usage: factory notify "},
		{[]string{"notify", "--factory", missing, "--help"}, "usage: factory notify "},
		{[]string{"notify", "--factory", missing, "-h"}, "usage: factory notify "},
	}

	for _, tc := range helpCases {
		var out, errOut bytes.Buffer
		hf := &herdrtest.Fake{}
		df := &cliFakeDesktop{}
		code := Main(Env{
			Args:    tc.argv,
			Stdout:  &out,
			Stderr:  &errOut,
			Exe:     filepath.Join(missing, "bin", "factory"),
			Herdr:   hf,
			Desktop: df,
		})
		if code != 0 {
			t.Errorf("%v: exit=%d, want 0 (stderr=%q)", tc.argv, code, errOut.String())
		}
		if errOut.Len() != 0 {
			t.Errorf("%v: stderr=%q, want empty", tc.argv, errOut.String())
		}
		if !strings.Contains(out.String(), tc.wantUsage) {
			t.Errorf("%v: stdout=%q, want %q", tc.argv, out.String(), tc.wantUsage)
		}
		if len(hf.Calls()) != 0 || df.osaCalls != 0 || df.sendCalls != 0 {
			t.Errorf("%v: help invoked notifiers", tc.argv)
		}
	}

	// Negative checks: non-help group calls with --factory and unknown flags before --help stay exit 2.
	negCases := [][]string{
		{"worktree", "--factory", missing, "add"},
		{"worktree", "--bogus", "--help"},
		{"worktree", "--factory", "--help"},
	}
	for _, argv := range negCases {
		var out, errOut bytes.Buffer
		code := Main(Env{
			Args:   argv,
			Stdout: &out,
			Stderr: &errOut,
			Exe:    filepath.Join(missing, "bin", "factory"),
		})
		if code != 2 || out.Len() != 0 || !strings.Contains(errOut.String(), "usage: factory worktree") {
			t.Errorf("negative %v: code=%d stdout=%q stderr=%q", argv, code, out.String(), errOut.String())
		}
	}

	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("missing factory dir was created by help")
	}
	if _, err := os.Stat(gitMarker); !os.IsNotExist(err) {
		t.Fatalf("git was invoked by help")
	}
}

func TestWorktreeNotify_R7_AC2_WrongCalls(t *testing.T) {
	cliIsolateNotifyEnv(t)
	fac := t.TempDir()
	gitMarker := cliGitSentinel(t)

	cases := []struct {
		argv      []string
		wantUsage string
	}{
		{[]string{"worktree"}, "usage: factory worktree"},
		{[]string{"worktree", "bogus"}, "usage: factory worktree"},
		{[]string{"worktree", "main", "--factory", fac, "app"}, "usage: factory worktree main"},
		{[]string{"worktree", "main", "--factory", fac, "app", "/tmp", "--branch", "x"}, "usage: factory worktree main"},
		{[]string{"worktree", "add", "--factory", fac, "app", "/tmp"}, "usage: factory worktree add"},
		{[]string{"worktree", "add", "--factory", fac, "app", "/tmp", "f", "extra"}, "usage: factory worktree add"},
		{[]string{"worktree", "integration", "--factory", fac, "app"}, "usage: factory worktree integration"},
		{[]string{"worktree", "integration", "--factory", fac, "app", "/tmp", "extra"}, "usage: factory worktree integration"},
		{[]string{"worktree", "list", "--factory", fac, "extra"}, "usage: factory worktree list"},
		{[]string{"worktree", "list", "--factory", fac, "--base", "origin/main"}, "usage: factory worktree list"},
		{[]string{"worktree", "list", "--factory", fac, "--branch", "x"}, "usage: factory worktree list"},
		{[]string{"notify", "--factory", fac}, "usage: factory notify"},
		{[]string{"notify", "--factory", fac, ""}, "usage: factory notify"},
		{[]string{"notify", "--factory", fac, "a", "b", "c"}, "usage: factory notify"},
		{[]string{"notify", "--factory", fac, "--unknown", "a"}, "usage: factory notify"},
	}

	for _, tc := range cases {
		var out, errOut bytes.Buffer
		hf := &herdrtest.Fake{}
		df := &cliFakeDesktop{}
		code := Main(Env{
			Args:    tc.argv,
			Stdout:  &out,
			Stderr:  &errOut,
			Exe:     filepath.Join(fac, "bin", "factory"),
			Herdr:   hf,
			Desktop: df,
		})
		if code != 2 {
			t.Errorf("%v: exit=%d, want 2 (stderr=%q)", tc.argv, code, errOut.String())
		}
		if out.Len() != 0 {
			t.Errorf("%v: stdout=%q, want empty", tc.argv, out.String())
		}
		if !strings.Contains(errOut.String(), tc.wantUsage) {
			t.Errorf("%v: stderr=%q, want %q", tc.argv, errOut.String(), tc.wantUsage)
		}
		if len(hf.Calls()) != 0 || df.osaCalls != 0 || df.sendCalls != 0 {
			t.Errorf("%v: wrong call invoked notifiers", tc.argv)
		}
	}
	if _, err := os.Stat(gitMarker); !os.IsNotExist(err) {
		t.Fatalf("git was invoked on wrong call")
	}
	if _, err := os.Stat(filepath.Join(fac, "wt")); !os.IsNotExist(err) {
		t.Fatalf("wt/ created on wrong call")
	}
	if _, err := os.Stat(filepath.Join(fac, "state")); !os.IsNotExist(err) {
		t.Fatalf("state/ created on wrong call")
	}
}

func TestWorktreeNotify_R7_AC3_FactoryFlagFromOtherCwd(t *testing.T) {
	cliIsolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")

	_, checkout := cliMakeBareAndClone(t)
	exeFactory := t.TempDir()
	otherFactory := t.TempDir()
	unrelatedCwd := t.TempDir()

	if err := os.WriteFile(filepath.Join(otherFactory, "factory.env"), []byte("ROUND=other-r7\nBRANCH_PREFIX=pfx\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(unrelatedCwd); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	run := func(argv ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := Main(Env{
			Args:    argv,
			Stdout:  &out,
			Stderr:  &errOut,
			Exe:     filepath.Join(exeFactory, "bin", "factory"),
			Now:     func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) },
			Zone:    time.UTC,
			Herdr:   &herdrtest.Fake{},
			Desktop: &cliFakeDesktop{},
		})
		return code, out.String(), errOut.String()
	}

	if code, out, errOut := run("worktree", "main", "--factory", otherFactory, "app", checkout); code != 0 || !strings.Contains(out, filepath.Join(otherFactory, "wt", "app", "_main")) {
		t.Fatalf("worktree main: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := run("worktree", "add", "--factory", otherFactory, "app", checkout, "feat-1"); code != 0 || !strings.Contains(out, "pfx/feat-1") {
		t.Fatalf("worktree add: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := run("worktree", "integration", "--factory", otherFactory, "app", checkout); code != 0 || !strings.Contains(out, "pfx/integration-other-r7") {
		t.Fatalf("worktree integration: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := run("worktree", "list", "--factory", otherFactory); code != 0 || !strings.Contains(out, "wt/app/feat-1") || !strings.Contains(out, "wt/app/_main") || !strings.Contains(out, "wt/app/_integration") {
		t.Fatalf("worktree list: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := run("notify", "--factory", otherFactory, "Hello", "World"); code != 0 || out != "notify: [other-r7] Hello — World\n" {
		t.Fatalf("notify: code=%d out=%q err=%q", code, out, errOut)
	}

	// Verify nothing was written to exeFactory or unrelatedCwd.
	for _, dir := range []string{exeFactory, unrelatedCwd} {
		if _, err := os.Stat(filepath.Join(dir, "wt")); !os.IsNotExist(err) {
			t.Errorf("wt/ unexpectedly created in %s", dir)
		}
		if _, err := os.Stat(filepath.Join(dir, "state")); !os.IsNotExist(err) {
			t.Errorf("state/ unexpectedly created in %s", dir)
		}
	}
}

func TestWorktreeNotify_R7_AC4_HelpRolesAndCallerAccess(t *testing.T) {
	cliIsolateNotifyEnv(t)
	f := newFixture(t)

	// 1. factory --help lists all five commands.
	var topOut, topErr bytes.Buffer
	if code := Main(Env{Args: []string{"--help"}, Stdout: &topOut, Stderr: &topErr, Exe: f.at("bin", "factory")}); code != 0 {
		t.Fatalf("factory --help: code=%d err=%q", code, topErr.String())
	}
	for _, cmd := range []string{"worktree main", "worktree add", "worktree integration", "worktree list", "notify"} {
		if !strings.Contains(topOut.String(), cmd) {
			t.Errorf("factory --help missing %q", cmd)
		}
	}

	// 2. Role help visibility: orchestrator and assistant include all five; other 4 omit all five.
	five := []string{"worktree main", "worktree add", "worktree integration", "worktree list", "notify"}
	for _, role := range []string{"orchestrator", "assistant"} {
		names, _, _ := listed(t, f, role)
		for _, cmd := range five {
			if !contains(names, cmd) {
				t.Errorf("help %s missing %q", role, cmd)
			}
		}
	}
	for _, role := range []string{"spec", "implementer", "reviewer", "tester"} {
		names, _, _ := listed(t, f, role)
		for _, cmd := range five {
			if contains(names, cmd) {
				t.Errorf("help %s unexpectedly includes %q", role, cmd)
			}
		}
	}

	// 3. Running worktree list and notify from implementer pane, foreign pane, and unset HERDR_PANE_ID
	// succeeds without calling `herdr agent list`.
	t.Setenv("HERDR_ENV", "1")
	for _, pane := range []string{pImpl, "w9:p9", noPane} {
		t.Setenv("HERDR_PANE_ID", pane)
		hf := &herdrtest.Fake{}
		df := &cliFakeDesktop{}

		var out1, err1 bytes.Buffer
		code1 := Main(Env{
			Args:    []string{"worktree", "list", "--factory", f.dir},
			Stdout:  &out1,
			Stderr:  &err1,
			Exe:     f.at("bin", "factory"),
			Herdr:   hf,
			Desktop: df,
		})
		if code1 != 0 {
			t.Errorf("pane=%q worktree list: code=%d err=%q", pane, code1, err1.String())
		}

		var out2, err2 bytes.Buffer
		code2 := Main(Env{
			Args:    []string{"notify", "--factory", f.dir, "FromPane", "ok"},
			Stdout:  &out2,
			Stderr:  &err2,
			Exe:     f.at("bin", "factory"),
			Herdr:   hf,
			Desktop: df,
		})
		if code2 != 0 {
			t.Errorf("pane=%q notify: code=%d err=%q", pane, code2, err2.String())
		}

		for _, call := range hf.Calls() {
			if call.Method == "agent list" {
				t.Errorf("pane=%q queried herdr agent list: %+v", pane, hf.Calls())
			}
		}
	}
}

func TestWorktreeNotify_DefaultEnvNotify(t *testing.T) {
	cliIsolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	// Register a temporary probe command that invokes c.Env.Notify.
	orig := append([]Command(nil), commands...)
	t.Cleanup(func() { commands = orig })
	commands = append(commands, Command{
		Path:  []string{"_notifyprobe"},
		Usage: "_notifyprobe [--factory <folder>]",
		Help:  "Probe default Env.Notify.",
		Flags: func(fs *flag.FlagSet) {},
		Args:  [2]int{0, 0},
		Run: func(c *Context) error {
			if c.Env.Notify == nil {
				return Refuse("c.Env.Notify is nil")
			}
			c.Env.Notify("res is dirty", "post hook failed")
			return nil
		},
	})

	// 1. Default Env.Notify (when Env.Notify is nil) routes to in-process notify.Send
	// with stdout/stderr discarded, ROUND prefix applied, notifications.log written,
	// Herdr notified with --sound request, and operator.notify spooled.
	fac := t.TempDir()
	if err := os.WriteFile(filepath.Join(fac, "factory.env"), []byte("ROUND=wf-r7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	hf := &herdrtest.Fake{}
	df := &cliFakeDesktop{}
	code := Main(Env{
		Args:    []string{"_notifyprobe", "--factory", fac},
		Stdout:  &out,
		Stderr:  &errOut,
		Exe:     filepath.Join(fac, "bin", "factory"),
		Now:     func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) },
		Zone:    time.UTC,
		Herdr:   hf,
		Desktop: df,
	})
	if code != 0 || out.Len() != 0 || errOut.Len() != 0 {
		t.Fatalf("default Env.Notify: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if calls := hf.Calls(); len(calls) != 1 || calls[0].Method != "notification show" || calls[0].Args[0] != "[wf-r7] res is dirty" {
		t.Fatalf("default Env.Notify Herdr calls = %+v", calls)
	}
	logBytes, err := os.ReadFile(filepath.Join(fac, "state", "notifications.log"))
	if err != nil || !strings.Contains(string(logBytes), "\t[wf-r7] res is dirty\tpost hook failed\n") {
		t.Fatalf("notifications.log = %q, %v", string(logBytes), err)
	}
	spoolBytes, err := os.ReadFile(filepath.Join(fac, "state", "telemetry", "events.jsonl"))
	if err != nil || !strings.Contains(string(spoolBytes), `"event.name":"operator.notify"`) {
		t.Fatalf("spool = %q, %v", string(spoolBytes), err)
	}

	// 2. Explicit Env.Notify override is preserved.
	var customTitle, customBody string
	hf2 := &herdrtest.Fake{}
	code2 := Main(Env{
		Args:    []string{"_notifyprobe", "--factory", fac},
		Stdout:  &out,
		Stderr:  &errOut,
		Exe:     filepath.Join(fac, "bin", "factory"),
		Herdr:   hf2,
		Desktop: &cliFakeDesktop{},
		Notify: func(title, body string) {
			customTitle, customBody = title, body
		},
	})
	if code2 != 0 || customTitle != "res is dirty" || customBody != "post hook failed" || len(hf2.Calls()) != 0 {
		t.Fatalf("override Env.Notify: code=%d got=(%q,%q) herdr=%+v", code2, customTitle, customBody, hf2.Calls())
	}
}

func TestWorktreeNotify_EndToEnd_Binary(t *testing.T) {
	binDir := t.TempDir()
	bin := filepath.Join(binDir, "factory")
	build := exec.Command("go", "build", "-o", bin, "../../cmd/factory")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/factory: %v\n%s", err, out)
	}

	_, checkout := cliMakeBareAndClone(t)
	fac := t.TempDir()
	envContent := "ROUND=\"E2E Round 7\"\nBRANCH_PREFIX=e2e\nOTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318\n"
	if err := os.WriteFile(filepath.Join(fac, "factory.env"), []byte(envContent), 0o644); err != nil {
		t.Fatal(err)
	}

	cleanEnv := func() []string {
		base := os.Environ()
		out := make([]string, 0, len(base)+1)
		for _, kv := range base {
			if strings.HasPrefix(kv, "OTEL_") || strings.HasPrefix(kv, "FACTORY_OTEL_") || strings.HasPrefix(kv, "FACTORY_NOTIFY_SILENT=") {
				continue
			}
			out = append(out, kv)
		}
		return append(out, "FACTORY_NOTIFY_SILENT=1")
	}

	runBin := func(argv ...string) (string, string) {
		t.Helper()
		cmd := exec.Command(bin, argv...)
		cmd.Env = cleanEnv()
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("factory %v failed: %v\nstdout: %s\nstderr: %s", argv, err, stdout.String(), stderr.String())
		}
		return stdout.String(), stderr.String()
	}

	// 1. worktree main
	out, errOut := runBin("worktree", "main", "--factory", fac, "app", checkout)
	if errOut != "" || !strings.Contains(out, "detached; nobody works here") {
		t.Fatalf("worktree main: out=%q err=%q", out, errOut)
	}
	if _, err := os.Stat(filepath.Join(fac, "wt", "app", "_main")); err != nil {
		t.Fatalf("_main missing: %v", err)
	}

	// 2. worktree add
	out, errOut = runBin("worktree", "add", "--factory", fac, "app", checkout, "feat-e2e")
	if errOut != "" || !strings.Contains(out, "on e2e/feat-e2e from ") {
		t.Fatalf("worktree add: out=%q err=%q", out, errOut)
	}

	// 3. worktree integration
	out, errOut = runBin("worktree", "integration", "--factory", fac, "app", checkout)
	if errOut != "" || !strings.Contains(out, "on e2e/integration-e2e-round-7 from ") || !strings.Contains(out, "local only, never push it") {
		t.Fatalf("worktree integration: out=%q err=%q", out, errOut)
	}

	// 4. worktree list
	out, errOut = runBin("worktree", "list", "--factory", fac)
	if errOut != "" {
		t.Fatalf("worktree list stderr=%q", errOut)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 3 ||
		!strings.HasPrefix(lines[0], "wt/app/_integration ") ||
		!strings.HasPrefix(lines[1], "wt/app/_main ") || !strings.Contains(lines[1], "(detached)") ||
		!strings.HasPrefix(lines[2], "wt/app/feat-e2e ") {
		t.Fatalf("worktree list output:\n%s", out)
	}

	// 5. notify (silent external delivery, real notifications.log + operator.notify spool)
	out, errOut = runBin("notify", "--factory", fac, "Decision waits", "Pick A or B")
	if errOut != "" || out != "notify: [E2E Round 7] Decision waits — Pick A or B\n" {
		t.Fatalf("notify: out=%q err=%q", out, errOut)
	}
	logBytes, err := os.ReadFile(filepath.Join(fac, "state", "notifications.log"))
	if err != nil || !strings.Contains(string(logBytes), "\t[E2E Round 7] Decision waits\tPick A or B\n") {
		t.Fatalf("notifications.log = %q, %v", string(logBytes), err)
	}
	spoolPath := filepath.Join(fac, "state", "telemetry", "events.jsonl")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	scriptsDir := filepath.Clean(filepath.Join(wd, "..", "..", "scripts"))
	pyCode := "import sys; sys.path.insert(0, sys.argv[1]); import telemetry_record\n" +
		"lines = [l for l in open(sys.argv[2], 'rb').read().splitlines() if l.strip()]\n" +
		"assert len(lines) == 1, lines\n" +
		"r = telemetry_record.parse_line(lines[0])\n" +
		"assert r['kind'] == 'log' and r['body'] == '[E2E Round 7] Decision waits', r\n" +
		"assert r['attrs']['event.name'] == 'operator.notify' and r['attrs']['notify.channel'] == 'bell', r\n" +
		"assert r['content'] == {'notify.body': 'Pick A or B'}, r\n"
	pyCmd := exec.Command("python3", "-B", "-c", pyCode, scriptsDir, spoolPath)
	if pyOut, err := pyCmd.CombinedOutput(); err != nil {
		t.Fatalf("telemetry_record.py#parse_line failed: %v\n%s", err, pyOut)
	}

	// 6. Group help with missing --factory exits 0 cleanly.
	out, errOut = runBin("worktree", "--factory", filepath.Join(t.TempDir(), "missing"), "--help")
	if errOut != "" || !strings.Contains(out, "usage: factory worktree <command> [options]") {
		t.Fatalf("group help: out=%q err=%q", out, errOut)
	}
}
