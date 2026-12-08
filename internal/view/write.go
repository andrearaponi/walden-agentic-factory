package view

// The files of the views.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// Views writes the views of the log of a factory folder.
type Views struct {
	Dir    string         // the factory folder
	Zone   *time.Location // the zone of the machine; a test sets another
	Stderr io.Writer      // where it is said which file was kept
}

// New returns the views of a factory folder, in the zone of the machine.
func New(dir string, stderr io.Writer) *Views {
	return &Views{Dir: dir, Zone: MachineZone(), Stderr: stderr}
}

// Error says which files could not be written after an event. The event is in
// the log: unlike every other error of an append, this one must not be answered
// by writing the event again.
type Error struct {
	Seq   int64
	Files []FileError
}

func (e *Error) Error() string {
	causes := make([]string, len(e.Files))
	for i := range e.Files {
		causes[i] = e.Files[i].Error()
	}
	return fmt.Sprintf("the event of seq %d is in the log and must not be written again; "+
		"these files could not be written: %s", e.Seq, strings.Join(causes, "; "))
}

// FileError is a file of the views and why it could not be written.
type FileError struct {
	Path string
	Err  error
}

func (e *FileError) Error() string { return e.Path + ": " + e.Err.Error() }

func (e *FileError) Unwrap() error { return e.Err }

// FollowUp is the follow-up of eventlog.Log.Append: it runs under the lock of
// the log, and writes every view whose bytes the event changed. Its error is an
// *Error: whatever happened, the event is written.
func (v *Views) FollowUp(e board.Event, _ *board.State) error {
	set, err := v.render(e.Seq)
	if err != nil {
		return &Error{Seq: e.Seq, Files: []FileError{{Path: "board/events.jsonl", Err: err}}}
	}
	failed := append([]FileError(nil), set.PathErrors...)
	for _, file := range set.Files {
		if err := v.writeView(file, e.Seq); err != nil {
			failed = append(failed, FileError{Path: file.Path, Err: err})
		}
	}
	if err := v.writeSignals(set.Signals); err != nil {
		failed = append(failed, FileError{Path: "RETRO.md", Err: err})
	}
	if len(failed) > 0 {
		return &Error{Seq: e.Seq, Files: failed}
	}
	return nil
}

// render reads the log again, because the texts are in the events and not in
// the state. Under the lock its last event is the one that was just written.
func (v *Views) render(seq int64) (*Set, error) {
	events, _, err := (&eventlog.Log{Dir: v.Dir}).Read()
	if err != nil {
		return nil, err
	}
	if len(events) == 0 || events[len(events)-1].Seq != seq {
		return nil, fmt.Errorf("the log does not end with the event of seq %d", seq)
	}
	return Render(events, v.zone())
}

func (v *Views) zone() *time.Location {
	if v.Zone != nil {
		return v.Zone
	}
	return MachineZone()
}

// writeView puts a view in its place, and leaves alone a file that already
// holds it and whatever is not a regular file.
func (v *Views) writeView(file File, seq int64) error {
	full := filepath.Join(v.Dir, filepath.FromSlash(file.Path))
	info, err := os.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return errors.New("it is not a regular file, and is left as it is")
	default:
		content, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		if bytes.HasPrefix(content, []byte(generated+"\n")) {
			if bytes.Equal(content, file.Bytes) && info.Mode().Perm() == viewMode {
				return nil
			}
		}
	}
	return replace(full, file.Bytes, viewMode, false)
}

const viewMode fs.FileMode = 0o444

// writeSignals writes the Signals block of RETRO.md, which is no view: it
// keeps its mode, and every byte outside the block.
func (v *Views) writeSignals(signals []string) error {
	full := filepath.Join(v.Dir, "RETRO.md")
	var content []byte
	mode := fs.FileMode(0o644)
	info, err := os.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return errors.New("it is not a regular file, and is left as it is")
	default:
		mode = info.Mode().Perm()
		if content, err = os.ReadFile(full); err != nil {
			return err
		}
	}
	next, err := splice(content, signals)
	if err != nil {
		return err
	}
	if info != nil && bytes.Equal(content, next) {
		return nil
	}
	// synced: unlike a view, it holds what no log can give again
	return replace(full, next, mode, true)
}

// replace writes a complete new file and renames it over the old one, so that a
// reader sees one or the other. The new file has a name that no script of the
// round reads.
func replace(full string, content []byte, mode fs.FileMode, sync bool) (err error) {
	temporary := filepath.Join(filepath.Dir(full), "."+filepath.Base(full)+".new")
	// one that a crash left: nobody else writes it while the lock is held
	if err := os.Remove(temporary); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(temporary)
		}
	}()
	if _, err := f.Write(content); err != nil {
		return err
	}
	if err := f.Chmod(mode); err != nil { // against the umask
		return err
	}
	if sync {
		if err := f.Sync(); err != nil {
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, full)
}
