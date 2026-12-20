package eventlog

import (
	"errors"
	"io"
	"os"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// Snapshot and its contents are read-only.
type Snapshot struct {
	Events []board.Event
	State  *board.State
}

// Poller follows one round in one goroutine. Keeping the file open pins
// its identity even across unlink and recreation between two checks.
type Poller struct {
	Dir      string
	file     *os.File
	stamp    os.FileInfo
	snapshot *Snapshot
}

func (p *Poller) Close() {
	if p.file != nil {
		p.file.Close()
	}
	p.file, p.stamp, p.snapshot = nil, nil, nil
}

// Poll reports a change on every successful reload. Force a reload before
// deciding delivery under the cursor lock, even on a metadata match.
func (p *Poller) Poll(force bool) (*Snapshot, bool, error) {
	return p.poll(force, os.Open)
}

func (p *Poller) poll(force bool, open func(string) (*os.File, error)) (*Snapshot, bool, error) {
	name := path(p.Dir)
	if !force && p.snapshot != nil {
		info, err := os.Stat(name)
		switch {
		case errors.Is(err, os.ErrNotExist):
			if p.stamp == nil {
				return p.snapshot, false, nil
			}
		case err != nil:
			p.Close()
			return nil, false, err
		case p.stamp != nil && os.SameFile(info, p.stamp) && info.Size() == p.stamp.Size() && info.ModTime().Equal(p.stamp.ModTime()):
			return p.snapshot, false, nil
		}
	}
	p.Close()
	var content []byte
	f, err := open(name)
	if err == nil {
		// Stamp the opened file before reading: an append or replacement
		// racing this read must still be visible at the next check.
		p.file = f
		p.stamp, err = f.Stat()
		if err == nil {
			content, err = io.ReadAll(f)
		}
		if err != nil {
			p.Close()
			return nil, false, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, false, err
	}
	events, state, _, err := parse(content)
	if err != nil {
		p.Close()
		return nil, false, err
	}
	p.snapshot = &Snapshot{Events: events, State: state}
	return p.snapshot, true, nil
}
