package eventlog

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// roundOf reads the round of a factory folder from the last ROUND line of its
// factory.env, written as the template writes it, KEY="value", with no
// expansion. Without one, the round is the name of the folder, as for
// scripts/status.py.
func roundOf(dir string) (string, error) {
	content, err := os.ReadFile(filepath.Join(dir, "factory.env"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	round := ""
	for _, line := range strings.Split(string(content), "\n") {
		if value, found := strings.CutPrefix(strings.TrimLeft(line, " \t"), "ROUND="); found {
			round = unquote(value)
		}
	}
	if round != "" {
		return round, nil
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.Base(absolute), nil
}

// unquote takes the text between the quotes that open a value, or, with none,
// the text up to the first space or #.
func unquote(value string) string {
	if value != "" && (value[0] == '"' || value[0] == '\'') {
		inside, _, closed := strings.Cut(value[1:], value[:1])
		if !closed {
			return ""
		}
		return inside
	}
	if end := strings.IndexAny(value, " \t\r#"); end >= 0 {
		return value[:end]
	}
	return value
}
