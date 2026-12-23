package herdrtest

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Runtime is a scratch process boundary shared by the compiled CLI tests.
// It never executes the programs requested over terminal.run.
type Runtime struct{ Root, Bin, State string }

func Install(t *testing.T) *Runtime {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rt := &Runtime{root, filepath.Join(root, "fake-bin"), filepath.Join(root, "fake-core")}
	for _, d := range []string{rt.Bin, rt.State, filepath.Join(root, "guard")} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range guarded {
		for _, dir := range []string{rt.Bin, filepath.Join(root, "guard")} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 97\n"), 0700); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir := repository(t)
	data, err := os.ReadFile(filepath.Join(dir, ".agents", "skills", "verify-factory", "scripts", "fake-hc.py"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rt.Bin, "hc"), data, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", rt.Bin+":"+filepath.Join(root, "guard")+":"+os.Getenv("PATH"))
	t.Setenv("HC_SOCKET", filepath.Join(rt.State, "endpoint"))
	t.Setenv("HC_SESSION", filepath.Base(root))
	for _, k := range []string{"HC_TERMINAL_ID", "HC_TERMINAL_SOCKET", herdr.LaunchEnv} {
		t.Setenv(k, "")
	}
	if p, err := exec.LookPath("hc"); err != nil || p != filepath.Join(rt.Bin, "hc") {
		t.Fatal("scratch hc not selected")
	}
	return rt
}

// Seed publishes the test programs before a command opens a connector.
func (rt *Runtime) Seed(t *testing.T, records ...herdr.Terminal) {
	t.Helper()
	terms := map[string]any{}
	for _, r := range records {
		labels := r.Labels
		if labels == nil {
			labels = map[string]string{}
		}
		terms[r.Address] = map[string]any{"name": r.Name, "address": r.Address, "argv": []string{r.Program}, "labels": labels, "cwd": r.CWD, "pid": r.PID, "created_ms": r.CreatedMS, "state": r.State, "keep": r.Keep, "status": map[string]string{"state": r.Status}, "status_ms": r.StatusMS, "turn": r.Turn, "reason": r.Reason, "records": map[string]any{}}
	}
	data, err := json.Marshal(map[string]any{"terminals": terms, "id": "one", "seq": 0, "next": len(records)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rt.State, "state.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func (rt *Runtime) SeedTeam(t *testing.T, team *Team, status string) {
	t.Helper()
	var records []herdr.Terminal
	for _, r := range team.Records {
		if status != "" {
			r.Status = status
		}
		records = append(records, r)
	}
	rt.Seed(t, records...)
}

// Caller returns environment entries, suitable for appending to Cmd.Env.
func (rt *Runtime) Caller(l round.Launch) []string {
	origin := ""
	if l.Address != "" {
		origin = filepath.Join(rt.State, "endpoint")
	}
	return []string{"HC_SOCKET=" + filepath.Join(rt.State, "endpoint"), "HC_SESSION=" + filepath.Base(rt.Root), "HC_TERMINAL_SOCKET=" + origin, "HC_TERMINAL_ID=" + l.Address, herdr.LaunchEnv + "=" + l.ID}
}

type ClientCall struct {
	PID                                  int
	Method, Address, Digest, Conditional string
	Team, Identity, Literal              bool
}

func (rt *Runtime) Calls(t *testing.T) []ClientCall {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(rt.State, "calls.jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []ClientCall
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if !strings.HasSuffix(line, "\n") {
			continue
		}
		var call ClientCall
		if err := json.Unmarshal([]byte(line), &call); err != nil {
			t.Fatal(fmt.Errorf("fake hc log: %w", err))
		}
		out = append(out, call)
	}
	return out
}

// repository is the folder of go.mod above the working folder of the test.
func repository(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		if dir == filepath.Dir(dir) {
			t.Fatal("no repository for fake hc")
		}
		dir = filepath.Dir(dir)
	}
}
