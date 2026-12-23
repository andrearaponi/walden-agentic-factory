package herdrtest

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

// pair is a stand-in whose two Cores both have a terminal in t1.
func pair(t *testing.T) *StandIn {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := InstallStandIn(t, root)
	record := herdr.Terminal{Address: "t1", Name: "wf-spec", Program: "/tools/pi", CWD: root, State: "live", Status: "idle", PID: 123, CreatedMS: 10}
	s.Round.Seed(t, record)
	s.Other.Seed(t, record)
	s.Other.SetCoreID(t, "two")
	return s
}

// factory is the environment of a factory that has some selecting variables and
// lacks the others.
func factory(s *StandIn) map[string]string {
	return map[string]string{
		"HC_SOCKET": filepath.Join(s.Round.State, "endpoint"), "HC_SESSION": "round-session",
		"HOME": filepath.Join(s.Round.Root, "home"), "XDG_CONFIG_HOME": filepath.Join(s.Round.Root, "config"),
	}
}

func words(t *testing.T, s *StandIn, args ...string) []string {
	t.Helper()
	env := factory(s)
	selection, err := herdr.Select(func(k string) (string, bool) { v, ok := env[k]; return v, ok }, filepath.Join(s.Bin, "hc"))
	if err != nil {
		t.Fatal(err)
	}
	return selection.Command(args...)
}

// connect runs words from a shell that selects the other Core and sends the
// lines. It returns the replies.
func connect(t *testing.T, s *StandIn, command []string, lines ...string) []string {
	t.Helper()
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Env = s.Elsewhere()
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %v", command, err)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

func request(id int, method, address string) string {
	params := map[string]any{}
	if address != "" {
		params["terminal"] = address
	}
	data, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	return string(data)
}

func TestObserversStandIn(t *testing.T) {
	s := pair(t)
	replies := connect(t, s, words(t, s, "connect"), request(1, "hello", ""), request(2, "terminal.get", "t1"))
	if len(replies) != 2 || !strings.Contains(replies[0], `"id": "one"`) || !strings.Contains(replies[1], `"address": "t1"`) {
		t.Fatalf("replies: %v", replies)
	}
	log := s.Log(t)
	if len(log) != 2 || log[0].Method != "hello" || log[1].Method != "terminal.get" || log[1].Address != "t1" {
		t.Fatalf("log: %+v", log)
	}
	for _, c := range log {
		if c.Core != "round" || len(c.Markers) != 0 || !slices.Equal(c.Args, []string{"connect"}) {
			t.Fatalf("log: %+v", c)
		}
	}
	// Without the words the shell reaches its own Core.
	replies = connect(t, s, []string{filepath.Join(s.Bin, "hc"), "connect"}, request(1, "hello", ""))
	if !strings.Contains(replies[0], `"id": "two"`) || s.Log(t)[2].Core != "other" || len(s.Log(t)[2].Markers) != 3 {
		t.Fatalf("elsewhere: %v %+v", replies, s.Log(t)[2])
	}
	// The steps of a person act on the Core that the words select.
	record := s.Round.Terminal(t, "t1")
	record["keep"] = true
	rewrite(t, s.Round, "t1", record)
	before := len(s.Log(t))
	for _, args := range [][]string{{"attach", "--observe", "t1"}, {"keep", "t1", "--off"}, {"kill", "t1"}} {
		command := words(t, s, args...)
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Env = s.Elsewhere()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	if got := s.Round.Terminal(t, "t1"); got["keep"] != false || got["state"] != "finished" {
		t.Fatalf("round terminal: %v", got)
	}
	command := words(t, s, "rm", "t1")
	if out, err := exec.Command(command[0], command[1:]...).CombinedOutput(); err != nil {
		t.Fatalf("rm: %v %s", err, out)
	}
	if s.Round.Terminal(t, "t1") != nil || s.Other.Terminal(t, "t1")["state"] != "live" {
		t.Fatal("the other Core was touched, or the record stayed")
	}
	log = s.Log(t)[before:]
	var got []string
	for _, c := range log {
		if c.Core != "round" || len(c.Markers) != 0 || c.Method != "" {
			t.Fatalf("log: %+v", c)
		}
		got = append(got, strings.Join(c.Args, " "))
	}
	if want := []string{"attach --observe t1", "keep t1 --off", "kill t1", "rm t1"}; !slices.Equal(got, want) {
		t.Fatalf("commands %v", got)
	}
}

func rewrite(t *testing.T, rt *Runtime, address string, record map[string]any) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"terminals": map[string]any{address: record}, "id": "one", "seq": 0, "next": 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rt.State, "state.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

// without drops one name from the words of a command: its removal or its
// assignment.
func without(t *testing.T, command []string, name string) []string {
	t.Helper()
	for i, word := range command {
		if word == "-u" && command[i+1] == name {
			return slices.Concat(command[:i], command[i+2:])
		}
		if strings.HasPrefix(word, name+"=") {
			return slices.Concat(command[:i], command[i+1:])
		}
	}
	t.Fatalf("the words do not name %s: %v", name, command)
	return nil
}

func TestObserversStandInControls(t *testing.T) {
	s := pair(t)
	full := words(t, s, "connect")
	connect(t, s, full, request(1, "hello", ""))
	if first := s.Log(t)[0]; first.Core != "round" || len(first.Markers) != 0 {
		t.Fatalf("the complete words: %+v", first)
	}
	selecting := []string{"HC_SOCKET", "HC_SESSION", "HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR"}
	markers := []string{"HC_TERMINAL_ID", "HC_TERMINAL_SOCKET", "FACTORY_LAUNCH_ID"}
	cases := 0
	for _, name := range slices.Concat(selecting, markers) {
		t.Run(name, func(t *testing.T) {
			before := len(s.Log(t))
			connect(t, s, without(t, full, name), request(1, "hello", ""))
			got := s.Log(t)[before]
			if slices.Contains(selecting, name) {
				if got.Core != "other" {
					t.Fatalf("without %s the round's Core is still reached: %+v", name, got)
				}
			} else if got.Core != "round" || !slices.Equal(got.Markers, []string{name}) {
				t.Fatalf("without %s the marker goes unnoticed: %+v", name, got)
			}
			cases++
		})
	}
	if cases != 11 {
		t.Fatalf("%d cases, want 11", cases)
	}
	// A request that the fake refuses is in the log all the same.
	before := len(s.Log(t))
	methods := []string{"terminal.kill", "terminal.keep", "terminal.resize", "terminal.label"}
	var lines []string
	for i, method := range methods {
		lines = append(lines, request(i+1, method, "t1"))
	}
	replies := connect(t, s, full, lines...)
	for i, reply := range replies {
		if refused := strings.Contains(reply, `"error"`); refused == (i == 0) {
			t.Fatalf("%s: %s", methods[i], reply)
		}
	}
	var seen []string
	for _, c := range s.Log(t)[before:] {
		seen = append(seen, fmt.Sprintf("%s %s", c.Method, c.Address))
	}
	if want := []string{"terminal.kill t1", "terminal.keep t1", "terminal.resize t1", "terminal.label t1"}; !slices.Equal(seen, want) {
		t.Fatalf("log: %v", seen)
	}
}
