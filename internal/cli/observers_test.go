package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// observerRound is a registered team over the process fake: an orchestrator in
// t1, an implementer in t2 and a reviewer in t3.
type observerRound struct {
	dir     string
	team    *herdrtest.Team
	runtime *herdrtest.Runtime
}

func newObserverRound(t *testing.T) *observerRound {
	t.Helper()
	rt := herdrtest.Install(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rows := "wf-orch\torchestrator\tpi\tnone\nwf-impl\timplementer\tpi\tnone\nwf-rev\treviewer\tpi\tnone\n"
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(rows), 0600); err != nil {
		t.Fatal(err)
	}
	team := herdrtest.RegisterTeam(t, dir, nil)
	rt.SeedTeam(t, team, "idle")
	return &observerRound{dir, team, rt}
}

// run is one command of the factory against the round, as the caller that the
// environment names.
func (r *observerRound) run(argv ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Main(Env{Args: argv, Stdout: &out, Stderr: &errOut, Exe: filepath.Join(r.dir, "bin", "factory")})
	return code, out.String(), errOut.String()
}

func TestObserversCommandAccess(t *testing.T) {
	r := newObserverRound(t)
	const path = "state/commands/wf-impl-t2-watch.txt\n"
	for _, caller := range []string{"", "wf-orch"} {
		r.team.As(t, caller)
		if err := os.RemoveAll(filepath.Join(r.dir, "state", "commands")); err != nil {
			t.Fatal(err)
		}
		code, out, errOut := r.run("agents", "commands", "wf-impl")
		if code != 0 || out != path {
			t.Fatalf("%q: code %d, %q, %s", caller, code, out, errOut)
		}
		if _, err := os.Stat(filepath.Join(r.dir, strings.TrimSpace(out))); err != nil {
			t.Fatalf("%q: %v", caller, err)
		}
	}
	if err := os.RemoveAll(filepath.Join(r.dir, "state", "commands")); err != nil {
		t.Fatal(err)
	}
	for _, caller := range []string{"wf-impl", "wf-rev"} {
		r.team.As(t, caller)
		code, out, errOut := r.run("agents", "commands", "wf-impl")
		if code == 0 || out != "" || !strings.Contains(errOut, "agents commands") {
			t.Fatalf("%s: code %d, %q, %q", caller, code, out, errOut)
		}
		if _, err := os.Stat(filepath.Join(r.dir, "state", "commands")); !os.IsNotExist(err) {
			t.Fatalf("%s wrote a file: %v", caller, err)
		}
	}
	r.team.As(t, "")
	if code, _, _ := r.run("agents", "commands", "wf-impl", "--old", ""); code == 0 {
		t.Fatal("an empty address")
	}
	help := runHelpArgs(t, "agents", "commands", "--help")
	for _, want := range []string{"factory agents commands <name> [--old <address>]", "private file", "that a person runs"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help lacks %q: %s", want, help)
		}
	}
	for _, role := range []string{"assistant", "orchestrator", "spec", "implementer", "reviewer", "tester"} {
		listed := strings.Contains(runHelpArgs(t, "help", role), "agents commands")
		if admitted := role == "assistant" || role == "orchestrator"; listed != admitted {
			t.Fatalf("%s: listed %v", role, listed)
		}
	}
	for _, argv := range [][]string{{"agents", "commands", "--help"}, {"agents", "--help"}, {"help", "assistant"}, {"help", "orchestrator"}} {
		if out := runHelpArgs(t, argv...); strings.Contains(out, "pane") {
			t.Fatalf("%v: %s", argv, out)
		}
	}
}
