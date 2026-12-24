package closing

// This file writes state/closed so that a start and a close cannot both go
// through: each makes its own file first and then takes away the file that the
// other one needs for its last rename.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// closeRounds is how often a close begins again when a start is admitted while
// it runs. It takes far less than a start does, so one round for each start is
// enough.
const closeRounds = 100

// MarkClosed writes state/closed with a rename, after it has taken away the own
// file of every start that runs. When a start is admitted meanwhile, the
// temporary file is gone and it begins again. hook is set by tests only.
func MarkClosed(state, text string, hook func(round.StartPoint)) error {
	return markClosed(state, text, hook, os.ReadDir)
}

func markClosed(state, text string, hook func(round.StartPoint), list func(string) ([]os.DirEntry, error)) error {
	at := func(point round.StartPoint) {
		if hook != nil {
			hook(point)
		}
	}
	path := filepath.Join(state, "closed")
	// A close that cannot close takes no file of a start.
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return errors.New("state/closed is a folder")
	}
	for range closeRounds {
		temp, err := writeClosedTemp(state, text)
		if err != nil {
			return err
		}
		at(round.PointCloseTemp)
		if err := removeStarts(state, list); err != nil {
			_ = os.Remove(temp)
			return err
		}
		at(round.PointCloseFiles)
		err = os.Rename(temp, path)
		if err == nil {
			at(round.PointCloseWritten)
			return nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			_ = os.Remove(temp)
			return err
		}
	}
	return errors.New("a start was admitted each time that close tried to write it")
}

func writeClosedTemp(state, text string) (string, error) {
	file, err := os.CreateTemp(state, round.ClosedTempPrefix+"*")
	if err != nil {
		return "", err
	}
	name := file.Name()
	_, err = file.WriteString(text)
	if err == nil {
		err = file.Chmod(0o644)
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

// removeStarts takes away the own file of every start. A listing that fails is
// never taken for an empty one, and a file that is gone already is no failure.
func removeStarts(state string, list func(string) ([]os.DirEntry, error)) error {
	entries, err := list(state)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), round.StartFilePrefix) {
			continue
		}
		if err := os.Remove(filepath.Join(state, entry.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
