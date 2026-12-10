package cli

import (
	"bytes"
	"flag"
	"reflect"
	"strings"
	"testing"
)

func TestCLI_SplitDashAndNotifySeam(t *testing.T) {
	// Register a temporary SplitDash command for this test and restore commands after.
	orig := append([]Command(nil), commands...)
	t.Cleanup(func() { commands = orig })

	var (
		gotFactory  string
		gotArgs     []string
		gotHasDash  bool
		gotDashArgs []string
		gotTitle    string
		gotBody     string
		ran         bool
	)
	reset := func() {
		gotFactory = ""
		gotArgs = nil
		gotHasDash = false
		gotDashArgs = nil
		gotTitle = ""
		gotBody = ""
		ran = false
	}

	commands = append(commands, Command{
		Path:      []string{"_splitprobe"},
		Usage:     "_splitprobe <res> [--opt <v>] -- <cmd...>",
		Help:      "Probe SplitDash and Env.Notify.",
		SplitDash: true,
		Args:      [2]int{1, 1},
		Flags: func(fs *flag.FlagSet) {
			fs.String("opt", "", "sample value option")
		},
		Run: func(c *Context) error {
			ran = true
			gotFactory = c.Factory
			gotArgs = append([]string(nil), c.Args...)
			gotHasDash = c.HasDash
			gotDashArgs = append([]string(nil), c.DashArgs...)
			if c.Env.Notify != nil {
				c.Env.Notify("t", "b")
			}
			return nil
		},
	})

	run := func(argv ...string) (int, string, string) {
		reset()
		var out, errOut bytes.Buffer
		code := Main(Env{
			Args:   argv,
			Stdout: &out,
			Stderr: &errOut,
			Exe:    "/default/bin/factory",
			Notify: func(title, body string) {
				gotTitle, gotBody = title, body
			},
		})
		return code, out.String(), errOut.String()
	}

	// 1. --help and --factory after "--" stay verbatim in DashArgs; Notify seam reaches Run.
	code, stdout, stderr := run("_splitprobe", "--factory", "/my/fac", "plain", "--", "sh", "--help", "--factory", "/other")
	if code != 0 || stderr != "" || !ran {
		t.Fatalf("after-dash run: code=%d ran=%v stdout=%q stderr=%q", code, ran, stdout, stderr)
	}
	if gotFactory != "/my/fac" {
		t.Errorf("Factory = %q, want /my/fac", gotFactory)
	}
	if !reflect.DeepEqual(gotArgs, []string{"plain"}) {
		t.Errorf("Args = %v, want [plain]", gotArgs)
	}
	if !gotHasDash || !reflect.DeepEqual(gotDashArgs, []string{"sh", "--help", "--factory", "/other"}) {
		t.Errorf("HasDash=%v DashArgs=%v", gotHasDash, gotDashArgs)
	}
	if gotTitle != "t" || gotBody != "b" {
		t.Errorf("Env.Notify got (%q, %q), want (t, b)", gotTitle, gotBody)
	}

	// 2. --help and -h before "--" print usage on stdout and exit 0 without running.
	for _, helpFlag := range []string{"--help", "-h"} {
		code, stdout, stderr = run("_splitprobe", "plain", helpFlag, "--", "true")
		if code != 0 || ran || stderr != "" || !strings.Contains(stdout, "usage: factory _splitprobe") {
			t.Errorf("%s before --: code=%d ran=%v stdout=%q stderr=%q", helpFlag, code, ran, stdout, stderr)
		}
	}

	// 3. "--factory --" passes "--" as the value of --factory, not as the separator.
	code, _, stderr = run("_splitprobe", "--factory", "--", "plain", "--", "cmd", "arg")
	if code != 0 || stderr != "" || !ran {
		t.Fatalf("--factory --: code=%d ran=%v stderr=%q", code, ran, stderr)
	}
	if gotFactory != "--" || !gotHasDash || !reflect.DeepEqual(gotDashArgs, []string{"cmd", "arg"}) {
		t.Errorf("--factory --: factory=%q hasDash=%v dashArgs=%v", gotFactory, gotHasDash, gotDashArgs)
	}

	// 4. Bare "--" with no following tokens sets HasDash=true and empty DashArgs.
	code, _, stderr = run("_splitprobe", "plain", "--")
	if code != 0 || stderr != "" || !ran {
		t.Fatalf("bare --: code=%d ran=%v stderr=%q", code, ran, stderr)
	}
	if !gotHasDash || len(gotDashArgs) != 0 {
		t.Errorf("bare --: hasDash=%v dashArgs=%v", gotHasDash, gotDashArgs)
	}

	// 5. Missing "--" sets HasDash=false and DashArgs=nil.
	code, _, stderr = run("_splitprobe", "plain")
	if code != 0 || stderr != "" || !ran {
		t.Fatalf("no --: code=%d ran=%v stderr=%q", code, ran, stderr)
	}
	if gotHasDash || gotDashArgs != nil {
		t.Errorf("no --: hasDash=%v dashArgs=%v", gotHasDash, gotDashArgs)
	}

	// 6. Commands with SplitDash=false keep existing behavior (HasDash=false, DashArgs=nil).
	var nonSplitRan, nonSplitHasDash bool
	var nonSplitArgs, nonSplitDash []string
	commands = append(commands, Command{
		Path:  []string{"_nosplitprobe"},
		Usage: "_nosplitprobe <args...>",
		Help:  "Probe non-SplitDash command.",
		Args:  [2]int{0, 10},
		Run: func(c *Context) error {
			nonSplitRan = true
			nonSplitHasDash = c.HasDash
			nonSplitArgs = append([]string(nil), c.Args...)
			nonSplitDash = append([]string(nil), c.DashArgs...)
			return nil
		},
	})
	var out, errOut bytes.Buffer
	code = Main(Env{
		Args:   []string{"_nosplitprobe", "a", "--", "--not-a-flag"},
		Stdout: &out,
		Stderr: &errOut,
		Exe:    "/default/bin/factory",
	})
	if code != 0 || !nonSplitRan || nonSplitHasDash || nonSplitDash != nil || !reflect.DeepEqual(nonSplitArgs, []string{"a", "--not-a-flag"}) {
		t.Errorf("non-SplitDash: code=%d ran=%v hasDash=%v args=%v dash=%v stderr=%q",
			code, nonSplitRan, nonSplitHasDash, nonSplitArgs, nonSplitDash, errOut.String())
	}
}
