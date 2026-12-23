package herdr_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

func environment(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) { value, has := vars[name]; return value, has }
}

func TestObserversSelectionWords(t *testing.T) {
	const hc = "/opt/core tools/hc"
	all := map[string]string{
		"HC_SOCKET": "/round/core.sock", "HC_SESSION": "work", "HOME": "/home/a b", "XDG_CONFIG_HOME": "/x/config",
		"XDG_DATA_HOME": "/x/data", "XDG_STATE_HOME": "/x/state", "XDG_CACHE_HOME": "/x/cache", "XDG_RUNTIME_DIR": "/x/run",
		// Markers and other variables of the factory never travel.
		"HC_TERMINAL_ID": "t3", "FACTORY_LAUNCH_ID": "launch", "PATH": "/bin",
	}
	cases := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"every variable", all, "/usr/bin/env -u HC_TERMINAL_ID -u HC_TERMINAL_SOCKET -u FACTORY_LAUNCH_ID HC_SOCKET=/round/core.sock HC_SESSION=work HOME=/home/a b XDG_CONFIG_HOME=/x/config XDG_DATA_HOME=/x/data XDG_STATE_HOME=/x/state XDG_CACHE_HOME=/x/cache XDG_RUNTIME_DIR=/x/run /opt/core tools/hc"},
		{"an ordinary shell", map[string]string{"HOME": "/home/a"}, "/usr/bin/env -u HC_TERMINAL_ID -u HC_TERMINAL_SOCKET -u FACTORY_LAUNCH_ID -u HC_SOCKET -u HC_SESSION -u XDG_CONFIG_HOME -u XDG_DATA_HOME -u XDG_STATE_HOME -u XDG_CACHE_HOME -u XDG_RUNTIME_DIR HOME=/home/a /opt/core tools/hc"},
		{"a terminal of Core", map[string]string{"HC_TERMINAL_ID": "t2", "HC_TERMINAL_SOCKET": "/round/origin.sock", "HOME": "/home/a"}, "/usr/bin/env -u HC_TERMINAL_ID -u HC_TERMINAL_SOCKET -u FACTORY_LAUNCH_ID -u HC_SESSION -u XDG_CONFIG_HOME -u XDG_DATA_HOME -u XDG_STATE_HOME -u XDG_CACHE_HOME -u XDG_RUNTIME_DIR HC_SOCKET=/round/origin.sock HOME=/home/a /opt/core tools/hc"},
	}
	for _, c := range cases {
		s, err := herdr.Select(environment(c.vars), hc)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		words := s.Command()
		if got := strings.Join(words, " "); got != c.want || words[len(words)-1] != hc {
			t.Fatalf("%s:\n%s\nwant\n%s", c.name, got, c.want)
		}
		if got := s.Command("kill", "t4"); !slices.Equal(got[len(got)-3:], []string{hc, "kill", "t4"}) || !slices.Equal(s.Command(), words) {
			t.Fatalf("%s: command %v", c.name, got)
		}
	}
	refused := []struct{ name, variable, value string }{
		{"control character", "HC_SOCKET", "/round/private\ncore.sock"},
		{"control character in a name", "HC_SESSION", "private\tsession"},
		{"relative socket", "HC_SOCKET", "private.sock"},
		{"relative home", "HOME", "private-home"},
		{"relative runtime folder", "XDG_RUNTIME_DIR", "private-run"},
	}
	for _, c := range refused {
		s, err := herdr.Select(environment(map[string]string{c.variable: c.value}), hc)
		if err == nil || !strings.Contains(err.Error(), c.variable) || strings.Contains(err.Error(), "private") || len(s.Command()) != 0 {
			t.Fatalf("%s: %v %v", c.name, err, s.Command())
		}
	}
	if _, err := herdr.Select(environment(map[string]string{"HC_SESSION": "plain-name"}), hc); err != nil {
		t.Fatalf("a session is a name: %v", err)
	}
	if _, err := herdr.Select(environment(nil), "hc"); err == nil {
		t.Fatal("a relative program")
	}
}
