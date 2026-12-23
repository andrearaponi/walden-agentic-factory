package herdr

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// selecting are the variables by which hc finds its Core. All but the session,
// which is a name, hold a path.
var selecting = []string{
	"HC_SOCKET", "HC_SESSION", "HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME",
	"XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR",
}

// Selection is the start of a command that a person runs. It runs hc with
// exactly the Core that the factory selects, whatever their shell selects. Its
// words hold local paths and never belong in an output.
type Selection struct{ words []string }

// Select builds the words from the factory's own environment and the absolute
// path of hc. A variable that the factory has is set, and one that it lacks is
// removed. An error names a variable, never its value.
func Select(lookup func(string) (string, bool), program string) (Selection, error) {
	if !filepath.IsAbs(program) || strings.ContainsFunc(program, unicode.IsControl) {
		return Selection{}, fmt.Errorf("the path of hc cannot be written in a command")
	}
	// env reads no option after an assignment: every removal comes first. The
	// markers of a Core terminal never reach the command.
	words := []string{"/usr/bin/env", "-u", "HC_TERMINAL_ID", "-u", "HC_TERMINAL_SOCKET", "-u", LaunchEnv}
	var assignments []string
	terminal, _ := lookup("HC_TERMINAL_SOCKET")
	for _, name := range selecting {
		value, has := lookup(name)
		// In a terminal of Core the identity check already uses this socket.
		if name == "HC_SOCKET" && terminal != "" {
			value, has = terminal, true
		}
		switch {
		case !has:
			words = append(words, "-u", name)
			continue
		case strings.ContainsFunc(value, unicode.IsControl):
			return Selection{}, fmt.Errorf("%s holds a control character", name)
		case name != "HC_SESSION" && value != "" && !filepath.IsAbs(value):
			return Selection{}, fmt.Errorf("%s holds a relative path", name)
		}
		assignments = append(assignments, name+"="+value)
	}
	return Selection{append(append(words, assignments...), program)}, nil
}

// SelectOwn builds the words for this process: its environment and the hc that
// it runs.
func SelectOwn() (Selection, error) {
	program, err := exec.LookPath("hc")
	if err != nil {
		return Selection{}, fmt.Errorf("hc is not on an absolute path")
	}
	return Select(os.LookupEnv, program)
}

// Command returns the words of one hc command on the selected Core.
func (s Selection) Command(args ...string) []string {
	return append(slices.Clone(s.words), args...)
}

// Open reaches Core with the same words as a command, so that its identity can
// be compared before a command is given to anyone.
func (s Selection) Open(ctx context.Context, opts OpenOptions) (Session, error) {
	words := s.Command("connect")
	return openSession(ctx, exec.Command(words[0], words[1:]...), opts)
}
