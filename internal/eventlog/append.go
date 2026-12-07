package eventlog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

const timeLayout = "2006-01-02T15:04:05.000Z"

// Append adds one event to the log, under the lock of the factory folder, and
// returns it as written. When the log has no line it is opened first, and a cut
// line is removed and recorded.
//
// followUp, when given, runs with the event and the state after it while the
// lock is still held. When it fails, Append returns its error together with the
// event: the event stays in the log. Any other error leaves the returned event
// empty, and a refused request leaves the log as it was.
func (l *Log) Append(in board.Event, followUp func(board.Event, *board.State) error) (board.Event, error) {
	for _, folder := range []string{"board", "state"} {
		if info, err := os.Stat(filepath.Join(l.Dir, folder)); err != nil || !info.IsDir() {
			return board.Event{}, fmt.Errorf("%s has no folder %s/", l.Dir, folder)
		}
	}
	files := l.fs
	if files == nil {
		files = osFiles{}
	}
	unlock, err := l.lock(files)
	if err != nil {
		return board.Event{}, err
	}
	// Nothing releases the lock earlier: it is held from before the last seq is
	// read until the line is synced and the follow-up has run.
	defer unlock()

	content, err := os.ReadFile(path(l.Dir))
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return board.Event{}, err
	}
	events, state, cut, err := parse(content)
	if err != nil {
		return board.Event{}, err
	}
	written, lines, err := l.next(state, len(events) == 0, cut, in)
	if err != nil {
		return board.Event{}, err
	}
	if err := writeLines(files, path(l.Dir), len(content)-cut, cut > 0, lines); err != nil {
		return board.Event{}, err
	}
	if missing { // the name of a new file is in its folder
		if err := syncFolder(files, filepath.Dir(path(l.Dir))); err != nil {
			return board.Event{}, err
		}
	}
	if followUp != nil {
		return written, followUp(written, state)
	}
	return written, nil
}

// lock takes the exclusive lock of the writers, and returns what releases it.
func (l *Log) lock(files fileSystem) (unlock func(), err error) {
	f, err := files.open(filepath.Join(l.Dir, "state", "events.lock"), os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	call(l.hooks.beforeLock)
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot lock the log: %w", err)
	}
	call(l.hooks.afterLock)
	return func() { f.Close() }, nil
}

// next makes the lines that an append writes, and applies them to the state: the
// opening of a log that has no line, the record of a repair, and the event that
// was asked for, all at one time. A time never goes back in the log.
func (l *Log) next(state *board.State, empty bool, cut int, in board.Event) (board.Event, []byte, error) {
	at := l.Now().UTC().Format(timeLayout)
	if at < state.LastAt {
		at = state.LastAt
	}
	var lines []byte
	add := func(e board.Event) (board.Event, error) {
		e.Seq, e.At = state.LastSeq+1, at
		if err := board.Apply(state, e); err != nil {
			return e, err
		}
		line, err := json.Marshal(e)
		if err != nil {
			return e, err
		}
		lines = append(append(lines, line...), '\n')
		return e, nil
	}
	own := func(typ string, data map[string]any) error {
		raw, err := json.Marshal(data)
		if err != nil {
			return err
		}
		_, err = add(board.Event{Actor: "factory", Type: typ, Data: raw})
		return err
	}
	if empty {
		if err := own("log.opened", map[string]any{"format": 1, "round": l.Round, "version": l.Version}); err != nil {
			return board.Event{}, nil, err
		}
	}
	if cut > 0 {
		if err := own("log.repaired", map[string]any{"removed_bytes": cut}); err != nil {
			return board.Event{}, nil, err
		}
	}
	e, err := board.Prepare(state, in)
	if err != nil {
		return board.Event{}, nil, err
	}
	if e, err = add(e); err != nil {
		return board.Event{}, nil, err
	}
	return e, lines, nil
}

// writeLines removes the cut line, if there is one, and adds the new lines with a
// single write, synced.
func writeLines(files fileSystem, name string, complete int, cut bool, lines []byte) (err error) {
	f, err := files.open(name, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if closing := f.Close(); err == nil {
			err = closing
		}
	}()
	if cut {
		if err := f.Truncate(int64(complete)); err != nil {
			return err
		}
		if err := f.Sync(); err != nil {
			return err
		}
	}
	if _, err := f.Write(lines); err != nil {
		return err
	}
	return f.Sync()
}

func syncFolder(files fileSystem, name string) error {
	f, err := files.open(name, os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
