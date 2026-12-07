// Package eventlog holds the files of the log of a round: reading, verifying
// and appending to board/events.jsonl.
package eventlog

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// Remedy is what to do with a line that is not a valid event. It is the one
// edit of the log by hand: which event a broken line meant is a judgement that
// no program can make.
const Remedy = "remedy: the assistant corrects each named line, or replaces it with a note by assistant that keeps its seq, " +
	"takes the at of the line before it and says in its text what the line held, and never removes a line; " +
	"line 1 is always corrected into a log.opened with format 1, the round and the version, never replaced by a note; " +
	"then run factory log verify again"

// Log is the log of the round of a factory folder.
type Log struct {
	Dir     string
	Round   string           // the ROUND of factory.env, for log.opened
	Version string           // the version of the binary, for log.opened
	Now     func() time.Time // the clock

	fs    fileSystem // nil: the files of the system
	hooks hooks
}

// Open returns the log of a factory folder. It creates nothing.
func Open(dir string, now func() time.Time, version string) (*Log, error) {
	round, err := roundOf(dir)
	if err != nil {
		return nil, err
	}
	return &Log{Dir: dir, Round: round, Now: now, Version: version}, nil
}

func path(dir string) string { return filepath.Join(dir, "board", "events.jsonl") }

// Read returns the events of the log. It takes no lock: a writer leaves at worst
// a cut line, the bytes after the last newline, which is not read; cut is their
// number. A log that does not exist has no events.
func (l *Log) Read() (events []board.Event, cut int, err error) {
	content, err := os.ReadFile(path(l.Dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	events, _, cut, err = parse(content)
	if err != nil {
		return nil, 0, err
	}
	return events, cut, nil
}

// split returns the complete lines of the log, without their newline, and the
// number of bytes of the cut line.
func split(content []byte) (lines [][]byte, cut int) {
	for {
		end := bytes.IndexByte(content, '\n')
		if end < 0 {
			return lines, len(content)
		}
		lines = append(lines, content[:end])
		content = content[end+1:]
	}
}

// parse decodes and folds the complete lines of the log. The first line that is
// not a valid event ends it.
func parse(content []byte) ([]board.Event, *board.State, int, error) {
	lines, cut := split(content)
	state, err := board.Fold(nil)
	if err != nil {
		return nil, nil, 0, err
	}
	events := make([]board.Event, 0, len(lines))
	for i, line := range lines {
		e, err := board.DecodeLine(line)
		if err == nil {
			err = board.Apply(state, e)
		}
		if err != nil {
			return nil, nil, 0, fmt.Errorf("board/events.jsonl: line %d: %w\nfactory log verify names every line that is wrong\n%s",
				i+1, err, Remedy)
		}
		events = append(events, e)
	}
	return events, state, cut, nil
}
