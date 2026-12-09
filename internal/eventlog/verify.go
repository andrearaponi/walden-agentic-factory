package eventlog

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// Problem is a line of the log that is not a valid event.
type Problem struct {
	Line int
	Err  error
}

// Report is what Verify found.
type Report struct {
	Events   int   // the complete lines
	LastSeq  int64 // of the last line that passed
	Problems []Problem
	Cut      int   // the bytes of a cut line
	Err      error // the log could not be read
}

// Verify checks every line of the log of a factory folder, against the lines
// before it that passed. It takes no lock and writes nothing.
func Verify(dir string) Report {
	content, err := os.ReadFile(path(dir))
	if errors.Is(err, fs.ErrNotExist) {
		if info, err := os.Stat(filepath.Join(dir, "board")); err != nil || !info.IsDir() {
			return Report{Err: fmt.Errorf("%s has no folder board/: it is not a factory folder", dir)}
		}
		return Report{}
	}
	if err != nil {
		return Report{Err: err}
	}
	lines, cut := split(content)
	report := Report{Events: len(lines), Cut: cut}
	state := &board.State{}
	for i, line := range lines {
		e, err := board.DecodeLine(line)
		if err == nil {
			// The seq of a line is its number, whatever happened to the lines
			// before it: one wrong seq is reported once.
			state.LastSeq = int64(i)
			err = board.Apply(state, e)
		}
		if err != nil {
			report.Problems = append(report.Problems, Problem{Line: i + 1, Err: err})
			continue
		}
		report.LastSeq = e.Seq
	}
	return report
}
