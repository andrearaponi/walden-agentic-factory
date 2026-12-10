package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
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

func cliGit(t *testing.T, dir string, argv ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, argv...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", argv, err, out)
	}
	return strings.TrimSpace(string(out))
}

func cliPushCommit(t *testing.T, bare, branch, filename, content string) string {
	t.Helper()
	root := t.TempDir()
	pusher := filepath.Join(root, "pusher")
	cliGit(t, root, "clone", "-b", branch, bare, pusher)
	if err := os.WriteFile(filepath.Join(pusher, filename), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cliGit(t, pusher, "add", filename)
	cliGit(t, pusher, "commit", "-m", "update "+filename)
	cliGit(t, pusher, "push", "origin", branch)
	return cliGit(t, pusher, "rev-parse", "HEAD")
}

func cliMakeBareAndClone(t *testing.T) (bare, checkout string) {
	t.Helper()
	root := t.TempDir()
	bare = filepath.Join(root, "remote.git")
	cliGit(t, root, "init", "--bare", "-b", "main", bare)
	seed := filepath.Join(root, "seed")
	cliGit(t, root, "clone", bare, seed)
	if err := os.WriteFile(filepath.Join(seed, "a.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cliGit(t, seed, "add", "a.txt")
	cliGit(t, seed, "commit", "-m", "initial")
	cliGit(t, seed, "push", "-u", "origin", "main")
	checkout = filepath.Join(root, "checkout")
	cliGit(t, root, "clone", bare, checkout)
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

	bare, checkout := cliMakeBareAndClone(t)
	firstCommit := cliGit(t, checkout, "rev-parse", "HEAD")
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

	npt := time.FixedZone("NPT", 5*3600+45*60)
	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	afterCalled := false
	wrappedAfter := func(d time.Duration) <-chan time.Time {
		afterCalled = true
		return clk.After(d)
	}

	run := func(argv ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := Main(Env{
			Args:    argv,
			Stdout:  &out,
			Stderr:  &errOut,
			Exe:     filepath.Join(exeFactory, "bin", "factory"),
			Now:     clk.Now,
			Zone:    npt,
			After:   wrappedAfter,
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

	// Verify CLI forwarding of --base and --branch on worktree main|add|integration.
	secondCommit := cliPushCommit(t, bare, "main", "b.txt", "v2\n")
	if secondCommit == firstCommit {
		t.Fatalf("expected second commit to advance HEAD")
	}
	if code, out, errOut := run("worktree", "main", "--factory", otherFactory, "--base", firstCommit, "app2", checkout); code != 0 {
		t.Fatalf("worktree main --base: code=%d out=%q err=%q", code, out, errOut)
	}
	if got := cliGit(t, filepath.Join(otherFactory, "wt", "app2", "_main"), "rev-parse", "HEAD"); got != firstCommit {
		t.Fatalf("worktree main --base HEAD = %s, want %s", got, firstCommit)
	}
	if code, out, errOut := run("worktree", "add", "--factory", otherFactory, "--base", firstCommit, "--branch", "custom/add", "app2", checkout, "feat-custom"); code != 0 {
		t.Fatalf("worktree add --base --branch: code=%d out=%q err=%q", code, out, errOut)
	}
	wtCustomAdd := filepath.Join(otherFactory, "wt", "app2", "feat-custom")
	if got := cliGit(t, wtCustomAdd, "rev-parse", "HEAD"); got != firstCommit {
		t.Fatalf("worktree add --base HEAD = %s, want %s", got, firstCommit)
	}
	if got := cliGit(t, wtCustomAdd, "branch", "--show-current"); got != "custom/add" {
		t.Fatalf("worktree add --branch = %q, want custom/add", got)
	}
	if code, out, errOut := run("worktree", "integration", "--factory", otherFactory, "--base", firstCommit, "--branch", "custom/int", "app2", checkout); code != 0 {
		t.Fatalf("worktree integration --base --branch: code=%d out=%q err=%q", code, out, errOut)
	}
	wtCustomInt := filepath.Join(otherFactory, "wt", "app2", "_integration")
	if got := cliGit(t, wtCustomInt, "rev-parse", "HEAD"); got != firstCommit {
		t.Fatalf("worktree integration --base HEAD = %s, want %s", got, firstCommit)
	}
	if got := cliGit(t, wtCustomInt, "branch", "--show-current"); got != "custom/int" {
		t.Fatalf("worktree integration --branch = %q, want custom/int", got)
	}

	// Verify notify seam forwarding (Now, Zone, After, Herdr) via CLI.
	if code, out, errOut := run("notify", "--factory", otherFactory, "Hello", "World"); code != 0 || out != "notify: [other-r7] Hello — World\n" {
		t.Fatalf("notify: code=%d out=%q err=%q", code, out, errOut)
	}
	if !afterCalled {
		t.Fatalf("Env.After was not forwarded by cli notify")
	}
	logBytes, err := os.ReadFile(filepath.Join(otherFactory, "state", "notifications.log"))
	if err != nil {
		t.Fatalf("read notifications.log: %v", err)
	}
	if !strings.Contains(string(logBytes), "2026-12-10 17:45\t[other-r7] Hello\tWorld\n") {
		t.Fatalf("notifications.log = %q, want NPT (+05:45) timestamp from Env.Now/Env.Zone", string(logBytes))
	}

	// Verify Env.Desktop forwarding when HERDR_ENV is unset.
	cliUnsetEnv(t, "HERDR_ENV")
	dfDesktop := &cliFakeDesktop{}
	var deskOut, deskErr bytes.Buffer
	deskCode := Main(Env{
		Args:    []string{"notify", "--factory", otherFactory, "DesktopPing", "Body"},
		Stdout:  &deskOut,
		Stderr:  &deskErr,
		Exe:     filepath.Join(exeFactory, "bin", "factory"),
		Now:     clk.Now,
		Zone:    npt,
		After:   wrappedAfter,
		Herdr:   &herdrtest.Fake{},
		Desktop: dfDesktop,
	})
	if deskCode != 0 || dfDesktop.osaCalls != 1 {
		t.Fatalf("desktop forwarding: code=%d osaCalls=%d err=%q", deskCode, dfDesktop.osaCalls, deskErr.String())
	}

	// Verify 1-argument `factory notify <title>` and explicit-empty `factory notify <title> ""`
	// through internal/cli (stdout without em-dash, log ending \t\n, Herdr omitting --body, spool omitting content).
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	notifyFac := t.TempDir()
	if err := os.WriteFile(filepath.Join(notifyFac, "factory.env"), []byte("ROUND=one-arg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{
		{"notify", "--factory", notifyFac, "Ping"},
		{"notify", "--factory", notifyFac, "Ping", ""},
	} {
		var nOut, nErr bytes.Buffer
		hf := &herdrtest.Fake{}
		nCode := Main(Env{
			Args:    argv,
			Stdout:  &nOut,
			Stderr:  &nErr,
			Exe:     filepath.Join(exeFactory, "bin", "factory"),
			Now:     clk.Now,
			Zone:    npt,
			After:   wrappedAfter,
			Herdr:   hf,
			Desktop: &cliFakeDesktop{},
		})
		if nCode != 0 || nErr.Len() != 0 || nOut.String() != "notify: [one-arg] Ping\n" {
			t.Fatalf("%v: code=%d out=%q err=%q", argv, nCode, nOut.String(), nErr.String())
		}
		calls := hf.Calls()
		if len(calls) != 1 || calls[0].Method != "notification show" || len(calls[0].Args) != 3 ||
			calls[0].Args[0] != "[one-arg] Ping" || calls[0].Args[1] != "--sound" || calls[0].Args[2] != "request" {
			t.Fatalf("%v: herdr calls = %+v, want title + --sound request without --body", argv, calls)
		}
	}
	oneArgLog, err := os.ReadFile(filepath.Join(notifyFac, "state", "notifications.log"))
	if err != nil {
		t.Fatalf("read one-arg notifications.log: %v", err)
	}
	wantLog := "2026-12-10 17:45\t[one-arg] Ping\t\n2026-12-10 17:45\t[one-arg] Ping\t\n"
	if string(oneArgLog) != wantLog {
		t.Fatalf("one-arg notifications.log = %q, want %q", string(oneArgLog), wantLog)
	}
	oneArgSpool, err := os.ReadFile(filepath.Join(notifyFac, "state", "telemetry", "events.jsonl"))
	if err != nil {
		t.Fatalf("read one-arg spool: %v", err)
	}
	spoolLines := strings.Split(strings.TrimSuffix(string(oneArgSpool), "\n"), "\n")
	if len(spoolLines) != 2 {
		t.Fatalf("expected 2 spool lines, got %d:\n%s", len(spoolLines), string(oneArgSpool))
	}
	for i, line := range spoolLines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("spool line %d invalid JSON: %v", i, err)
		}
		if _, hasContent := obj["content"]; hasContent {
			t.Fatalf("spool line %d unexpectedly includes content: %s", i, line)
		}
		if obj["body"] != "[one-arg] Ping" {
			t.Fatalf("spool line %d body = %v, want [one-arg] Ping", i, obj["body"])
		}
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

	// 3. No --factory flag: default Env.Notify must initialize AFTER *factory is defaulted from Env.Exe.
	facNoFlag := t.TempDir()
	if err := os.WriteFile(filepath.Join(facNoFlag, "factory.env"), []byte("ROUND=no-flag\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	npt := time.FixedZone("NPT", 5*3600+45*60)
	var out3, errOut3 bytes.Buffer
	hf3 := &herdrtest.Fake{}
	df3 := &cliFakeDesktop{}
	code3 := Main(Env{
		Args:    []string{"_notifyprobe"},
		Stdout:  &out3,
		Stderr:  &errOut3,
		Exe:     filepath.Join(facNoFlag, "bin", "factory"),
		Now:     func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) },
		Zone:    npt,
		Herdr:   hf3,
		Desktop: df3,
	})
	if code3 != 0 || out3.Len() != 0 || errOut3.Len() != 0 {
		t.Fatalf("no---factory default Env.Notify: code=%d stdout=%q stderr=%q", code3, out3.String(), errOut3.String())
	}
	if calls := hf3.Calls(); len(calls) != 1 || calls[0].Method != "notification show" || calls[0].Args[0] != "[no-flag] res is dirty" {
		t.Fatalf("no---factory Herdr calls = %+v", calls)
	}
	logBytes3, err := os.ReadFile(filepath.Join(facNoFlag, "state", "notifications.log"))
	if err != nil || !strings.Contains(string(logBytes3), "2026-12-10 17:45\t[no-flag] res is dirty\tpost hook failed\n") {
		t.Fatalf("no---factory notifications.log = %q, %v", string(logBytes3), err)
	}
	spoolBytes3, err := os.ReadFile(filepath.Join(facNoFlag, "state", "telemetry", "events.jsonl"))
	if err != nil || !strings.Contains(string(spoolBytes3), `"event.name":"operator.notify"`) {
		t.Fatalf("no---factory spool = %q, %v", string(spoolBytes3), err)
	}

	// 4. Default Env.Notify forwards Env.After timeout seam (hanging Herdr times out at 10s and falls back to Desktop).
	facTimeout := t.TempDir()
	if err := os.WriteFile(filepath.Join(facTimeout, "factory.env"), []byte("ROUND=timeout-r7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clk := clocktest.New(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	afterCalled := false
	entered := make(chan struct{}, 1)
	hfHang := &herdrtest.Fake{
		Silent: true,
		OnCall: func(herdrtest.Call) { entered <- struct{}{} },
	}
	dfHang := &cliFakeDesktop{}
	var out4, errOut4 bytes.Buffer
	done4 := make(chan int, 1)
	go func() {
		done4 <- Main(Env{
			Args:   []string{"_notifyprobe"},
			Stdout: &out4,
			Stderr: &errOut4,
			Exe:    filepath.Join(facTimeout, "bin", "factory"),
			Now:    clk.Now,
			Zone:   npt,
			After: func(d time.Duration) <-chan time.Time {
				afterCalled = true
				return clk.After(d)
			},
			Herdr:   hfHang,
			Desktop: dfHang,
		})
	}()
	<-entered
	clk.Advance(10 * time.Second) // clock-bound
	code4 := <-done4
	if code4 != 0 || out4.Len() != 0 || errOut4.Len() != 0 {
		t.Fatalf("default Env.Notify timeout: code=%d stdout=%q stderr=%q", code4, out4.String(), errOut4.String())
	}
	if !afterCalled {
		t.Fatalf("default Env.Notify did not forward Env.After")
	}
	if dfHang.osaCalls != 1 {
		t.Fatalf("expected fallback to Desktop after Herdr timeout, got osaCalls=%d", dfHang.osaCalls)
	}
	spoolBytes4, err := os.ReadFile(filepath.Join(facTimeout, "state", "telemetry", "events.jsonl"))
	if err != nil || !strings.Contains(string(spoolBytes4), `"notify.channel":"desktop"`) {
		t.Fatalf("timeout spool = %q, %v", string(spoolBytes4), err)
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

	// 5. notify (2-arg and 1-arg: silent external delivery, real notifications.log + operator.notify spool)
	out, errOut = runBin("notify", "--factory", fac, "Decision waits", "Pick A or B")
	if errOut != "" || out != "notify: [E2E Round 7] Decision waits — Pick A or B\n" {
		t.Fatalf("notify: out=%q err=%q", out, errOut)
	}
	out, errOut = runBin("notify", "--factory", fac, "Ping only")
	if errOut != "" || out != "notify: [E2E Round 7] Ping only\n" {
		t.Fatalf("notify 1-arg: out=%q err=%q", out, errOut)
	}
	logBytes, err := os.ReadFile(filepath.Join(fac, "state", "notifications.log"))
	if err != nil ||
		!strings.Contains(string(logBytes), "\t[E2E Round 7] Decision waits\tPick A or B\n") ||
		!strings.Contains(string(logBytes), "\t[E2E Round 7] Ping only\t\n") {
		t.Fatalf("notifications.log = %q, %v", string(logBytes), err)
	}
	spoolPath := filepath.Join(fac, "state", "telemetry", "events.jsonl")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	scriptsDir := filepath.Clean(filepath.Join(wd, "..", "..", "scripts"))
	pyCode := "import json, sys; sys.path.insert(0, sys.argv[1]); import telemetry_record\n" +
		"lines = [l for l in open(sys.argv[2], 'rb').read().splitlines() if l.strip()]\n" +
		"assert len(lines) == 2, lines\n" +
		"r0 = telemetry_record.parse_line(lines[0])\n" +
		"assert r0['kind'] == 'log' and r0['body'] == '[E2E Round 7] Decision waits', r0\n" +
		"assert r0['attrs']['event.name'] == 'operator.notify' and r0['attrs']['notify.channel'] == 'bell', r0\n" +
		"assert r0['content'] == {'notify.body': 'Pick A or B'}, r0\n" +
		"raw1 = json.loads(lines[1])\n" +
		"assert 'content' not in raw1, raw1\n" +
		"r1 = telemetry_record.parse_line(lines[1])\n" +
		"assert r1['kind'] == 'log' and r1['body'] == '[E2E Round 7] Ping only', r1\n" +
		"assert r1['attrs']['event.name'] == 'operator.notify' and r1['attrs']['notify.channel'] == 'bell', r1\n" +
		"assert r1['content'] == {}, r1\n"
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
