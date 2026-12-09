package cli

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type probed struct {
	ran  int
	args []string
	f    string
}

// withProbe adds, for one test, a command with one argument and one flag: the
// commands of this package take no argument, and the rule that other features
// extend has to hold for those that do.
func withProbe(t *testing.T) *probed {
	t.Helper()
	p := &probed{}
	before := commands
	commands = append(commands[:len(commands):len(commands)], Command{
		Path: []string{"probe"}, Usage: "probe <item> [--f <value>]", Help: "A command of the test.",
		Flags: func(fs *flag.FlagSet) { fs.String("f", "", "a value") },
		Args:  [2]int{1, 1},
		Run: func(c *Context) error {
			p.ran++
			p.args, p.f = c.Args, c.Flags.Lookup("f").Value.String()
			return nil
		},
	})
	t.Cleanup(func() { commands = before })
	return p
}

func TestEventLog_R10_AC1_Help(t *testing.T) {
	p := withProbe(t)
	dir := factoryWith(t, "not a log\n")
	age(t, dir)
	before := snapshot(t, dir)
	for _, args := range [][]string{
		{}, {"log"}, {"log", "verify"}, {"version"}, {"probe", "A"},
	} {
		for _, help := range []string{"--help", "-h"} {
			call := call(dir, append(append([]string{}, args...), help)...)
			name := strings.Join(args, " ") + " " + help
			if call.code != 0 || call.stderr != "" || !strings.HasPrefix(call.stdout, "usage: factory") {
				t.Fatalf("%s: exit %d, stdout %q, stderr %q", name, call.code, call.stdout, call.stderr)
			}
		}
	}
	for args, usage := range map[string]string{
		"--help":            "usage: factory <command> [options]",
		"log --help":        "usage: factory log <command> [options]",
		"log verify --help": "usage: factory log verify [--factory <folder>]",
		"version --help":    "usage: factory version [--factory <folder>]",
		"probe A --help":    "usage: factory probe <item> [--f <value>]",
	} {
		out := call(dir, strings.Fields(args)...).stdout
		if first, _, _ := strings.Cut(out, "\n"); first != usage {
			t.Errorf("%s: first line %q, want %q", args, first, usage)
		}
	}
	if out := call(dir, "--help").stdout; !strings.Contains(out, "log verify") || !strings.Contains(out, "version") {
		t.Errorf("the help of factory does not list its commands: %q", out)
	}
	if p.ran != 0 {
		t.Fatal("asking for help ran the command")
	}
	if after := snapshot(t, dir); after != before {
		t.Fatalf("help changed the folder:\n%s\n%s", before, after)
	}
}

func TestEventLog_R10_AC2_WrongCall(t *testing.T) {
	p := withProbe(t)
	dir := factoryWith(t, validLog(2))
	age(t, dir)
	before := snapshot(t, dir)
	for args, problem := range map[string]string{
		"nope":                "nope",
		"log verify --dryrun": "dryrun",
		"log verify extra":    "extra",
		"":                    "no command",
		"log":                 "no command",
		"log nope":            "nope",
		"--dryrun":            "dryrun",
		"probe":               "missing argument",
		"probe A B":           `"B"`,
		"probe A --f":         "needs an argument",
		"version --factory":   "needs an argument",
	} {
		r := call(dir, strings.Fields(args)...)
		lines := strings.Split(strings.TrimSuffix(r.stderr, "\n"), "\n")
		if r.code != 2 || r.stdout != "" || len(lines) != 2 || !strings.Contains(lines[0], problem) ||
			!strings.HasPrefix(lines[1], "usage: factory") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, r.code, r.stdout, r.stderr)
		}
	}
	if p.ran != 0 {
		t.Fatal("a wrong call ran the command")
	}
	if after := snapshot(t, dir); after != before {
		t.Fatalf("a wrong call changed the folder:\n%s\n%s", before, after)
	}

	// An option stands before, between or after the arguments; "--" ends them.
	for _, c := range []struct {
		args []string
		pos  []string
		f    string
	}{
		{[]string{"probe", "A", "--f", "v"}, []string{"A"}, "v"},
		{[]string{"probe", "--f", "v", "A"}, []string{"A"}, "v"},
		{[]string{"probe", "A", "--f=v"}, []string{"A"}, "v"},
		{[]string{"probe", "--", "--f"}, []string{"--f"}, ""},
		{[]string{"probe", "--f", "--", "A"}, []string{"A"}, "--"},
		{[]string{"probe", "--f", "-", "A"}, []string{"A"}, "-"},
	} {
		*p = probed{}
		call(dir, c.args...).want(t, 0, "", "")
		if p.ran != 1 || !reflect.DeepEqual(p.args, c.pos) || p.f != c.f {
			t.Errorf("%q: ran %d with %q and f=%q", c.args, p.ran, p.args, p.f)
		}
	}
	// After "--" an option is an argument: two of them are one too many.
	for _, args := range [][]string{{"probe", "A", "--", "--f"}, {"probe", "--", "A", "--f=v"}} {
		*p = probed{}
		if r := call(dir, args...); r.code != 2 || p.ran != 0 {
			t.Errorf("%q: exit %d, ran %d with f=%q", args, r.code, p.ran, p.f)
		}
	}
}

func TestEventLog_R10_AC3_Refusal(t *testing.T) {
	dir := factoryWith(t, opened(1)+note(5))
	r := call(dir, "log", "verify")
	if r.code != 1 || r.stdout != "" || len(problems(r.stderr)) != 1 {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

// skillVersion reads metadata.version from SKILL.md with a reader of its own.
func skillVersion(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile("../../SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	front := strings.Split(string(content), "---\n")[1]
	_, metadata, found := strings.Cut(front, "\nmetadata:\n")
	if !found {
		t.Fatal("no metadata in SKILL.md")
	}
	_, value, found := strings.Cut(metadata, "  version: \"")
	if !found {
		t.Fatal("no version in the metadata of SKILL.md")
	}
	version, _, _ := strings.Cut(value, "\"")
	return version
}

// build compiles the binary of this tree to a path.
func build(t *testing.T, to string) {
	t.Helper()
	cmd := exec.Command("go", "build", "-o", to, "./cmd/factory")
	cmd.Dir = "../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
}

// runIn runs a built binary from a folder.
func runIn(t *testing.T, folder, binary string, args ...string) result {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Dir = folder
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil {
		t.Fatalf("%s: %v", binary, err)
	}
	return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
}

func TestEventLog_R10_AC4_Version(t *testing.T) {
	version := skillVersion(t)
	if version == "" {
		t.Fatal("empty version")
	}
	dir := t.TempDir()
	call(dir, "version").want(t, 0, "factory "+version+"\n", "")

	binary := filepath.Join(dir, "bin", "factory")
	build(t, binary)
	runIn(t, dir, binary, "version").want(t, 0, "factory "+version+"\n", "")
}

func TestEventLog_R10_AC5_FactoryFolder(t *testing.T) {
	own, other := factoryWith(t, validLog(2)), factoryWith(t, validLog(3))
	elsewhere := t.TempDir()
	binary := filepath.Join(own, "bin", "factory")
	build(t, binary)

	runIn(t, elsewhere, binary, "log", "verify").want(t, 0, "log: 2 events, last seq 2\n", "")
	runIn(t, elsewhere, binary, "log", "verify", "--factory", other).want(t, 0, "log: 3 events, last seq 3\n", "")
	relative, err := filepath.Rel(elsewhere, binary)
	if err != nil {
		t.Fatal(err)
	}
	runIn(t, elsewhere, relative, "log", "verify").want(t, 0, "log: 2 events, last seq 2\n", "")

	// A link in another round names the round it was called from.
	link := filepath.Join(other, "bin", "factory")
	if err := os.Symlink(binary, link); err != nil {
		t.Fatal(err)
	}
	runIn(t, elsewhere, link, "log", "verify").want(t, 0, "log: 3 events, last seq 3\n", "")

	// Found on PATH, the binary asks the system where it is.
	t.Setenv("PATH", filepath.Join(own, "bin"))
	runIn(t, elsewhere, "factory", "log", "verify").want(t, 0, "log: 2 events, last seq 2\n", "")
}
