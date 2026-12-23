package herdrtest

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//go:embed standin.py
var standInScript []byte

// StandIn is an hc over two process fakes, the round's Core and another one,
// for the commands that a person runs. See standin.py.
type StandIn struct {
	Bin          string // the folder that holds the stand-in hc
	Round, Other *Runtime
	log          string
}

// StandInCall is one command, or one request of a connect, as it reached the
// stand-in: before a fake could refuse it.
type StandInCall struct {
	Core            string
	Args, Markers   []string
	Method, Address string
}

// InstallStandIn builds the stand-in and both fakes under root. It changes no
// environment: the caller decides what reaches it.
func InstallStandIn(t *testing.T, root string) *StandIn {
	t.Helper()
	fake, err := os.ReadFile(filepath.Join(repository(t), ".agents", "skills", "verify-factory", "scripts", "fake-hc.py"))
	if err != nil {
		t.Fatal(err)
	}
	s := &StandIn{Bin: filepath.Join(root, "stand in"), log: filepath.Join(root, "standin.jsonl")}
	write := func(path string, data []byte) {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	runtime := func(name string) *Runtime {
		rt := &Runtime{Root: filepath.Join(root, name)}
		rt.Bin, rt.State = filepath.Join(rt.Root, "fake-bin"), filepath.Join(rt.Root, "fake-core")
		if err := os.MkdirAll(rt.State, 0700); err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(rt.Bin, "hc"), fake)
		return rt
	}
	s.Round, s.Other = runtime("round"), runtime("other")
	config, err := json.Marshal(map[string]any{
		"fakes": map[string]string{"round": filepath.Join(s.Round.Bin, "hc"), "other": filepath.Join(s.Other.Bin, "hc")},
		"other": s.OtherSelection(), "log": s.log,
	})
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(s.Bin, "standin.json"), config)
	write(filepath.Join(s.Bin, "hc"), standInScript)
	return s
}

// OtherSelection is a value for each selecting variable that leads to the other
// Core.
func (s *StandIn) OtherSelection() map[string]string {
	root := s.Other.Root
	return map[string]string{
		"HC_SOCKET": filepath.Join(s.Other.State, "endpoint"), "HC_SESSION": "other-session",
		"HOME": filepath.Join(root, "home"), "XDG_CONFIG_HOME": filepath.Join(root, "config"),
		"XDG_DATA_HOME": filepath.Join(root, "data"), "XDG_STATE_HOME": filepath.Join(root, "state"),
		"XDG_CACHE_HOME": filepath.Join(root, "cache"), "XDG_RUNTIME_DIR": filepath.Join(root, "run"),
	}
}

// Elsewhere is a shell that selects the other Core in every way and carries the
// markers of one of its terminals.
func (s *StandIn) Elsewhere() []string {
	var env []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if s.OtherSelection()[key] == "" {
			env = append(env, kv)
		}
	}
	for key, value := range s.OtherSelection() {
		env = append(env, key+"="+value)
	}
	return append(env, "HC_TERMINAL_ID=t1", "HC_TERMINAL_SOCKET="+filepath.Join(s.Other.State, "endpoint"), "FACTORY_LAUNCH_ID=other-launch")
}

// Log reads every command and request so far.
func (s *StandIn) Log(t *testing.T) []StandInCall {
	t.Helper()
	data, err := os.ReadFile(s.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var calls []StandInCall
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if !strings.HasSuffix(line, "\n") {
			continue
		}
		var call StandInCall
		if err := json.Unmarshal([]byte(line), &call); err != nil {
			t.Fatal(err)
		}
		calls = append(calls, call)
	}
	return calls
}

// SetCoreID gives a seeded fake the identity of another Core.
func (rt *Runtime) SetCoreID(t *testing.T, id string) {
	t.Helper()
	path := filepath.Join(rt.State, "state.json")
	var state map[string]any
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	state["id"] = id
	if data, err = json.Marshal(state); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

// Terminal reads one record of a fake as it keeps it, and nil when it has none.
func (rt *Runtime) Terminal(t *testing.T, address string) map[string]any {
	t.Helper()
	var state struct{ Terminals map[string]map[string]any }
	data, err := os.ReadFile(filepath.Join(rt.State, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	return state.Terminals[address]
}
