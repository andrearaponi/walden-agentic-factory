package cursors

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

// holdFile takes the flock of a file as another process would.
func holdFile(t *testing.T, path string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
}

// Every row of the table of the look: the mark is missing, free or held, with a
// content, and the lock is free, held by another, removed or closed to us.
func TestPendingLook(t *testing.T) {
	const actor = "wf-orchestrator"
	type answer struct {
		pid     int
		running bool
		is      error // the error that errors.Is finds, or nil
		word    bool  // the content of a held mark is no number
	}
	rows := []struct {
		name    string
		mark    string // the content of the mark, or "-" for none
		held    bool
		closed  bool // the mark cannot be read
		lock    string
		want    answer
		hooked  int // the calls of AfterLock
		refused bool
	}{
		{name: "no mark", mark: "-", lock: "free"},
		{name: "no mark, lock held", mark: "-", lock: "held"},
		{name: "no mark, lock removed", mark: "-", lock: "removed"},
		{name: "no mark, lock closed", mark: "-", lock: "closed"},
		{name: "free mark", mark: "4242\n", lock: "free", hooked: 1},
		{name: "held mark", mark: "4242\n", held: true, lock: "free", want: answer{pid: 4242, running: true}, hooked: 1},
		{name: "held 0", mark: "0\n", held: true, lock: "free", want: answer{running: true}, hooked: 1},
		{name: "held -1", mark: "-1\n", held: true, lock: "free", want: answer{pid: -1, running: true}, hooked: 1},
		{name: "held 1", mark: "1\n", held: true, lock: "free", want: answer{pid: 1, running: true}, hooked: 1},
		{name: "held word", mark: "word\n", held: true, lock: "free", want: answer{running: true, word: true}, hooked: 1},
		{name: "held nothing", mark: "", held: true, lock: "free", want: answer{running: true, word: true}, hooked: 1},
		{name: "mark closed", mark: "4242\n", closed: true, lock: "free", want: answer{is: fs.ErrPermission}, hooked: 1},
		{name: "lock held", mark: "4242\n", held: true, lock: "held", want: answer{is: ErrBusy}},
		{name: "lock removed", mark: "4242\n", held: true, lock: "removed", want: answer{is: fs.ErrNotExist}},
		{name: "lock closed", mark: "4242\n", held: true, lock: "closed", want: answer{is: fs.ErrPermission}},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			if (r.closed || r.lock == "closed") && os.Geteuid() == 0 {
				t.Log("not run as root: a file without permission is still read")
				return
			}
			s := newStore(t)
			hooked := 0
			s.AfterLock = func(got string) {
				if got != actor {
					t.Errorf("the hook got %q", got)
				}
				hooked++
			}
			write(t, s, actor+".lock", "")
			mark := filepath.Join(s.Dir, actor+".wait")
			if r.mark != "-" {
				write(t, s, actor+".wait", r.mark)
			}
			if r.held {
				holdFile(t, mark)
			}
			if r.closed {
				if err := os.Chmod(mark, 0); err != nil {
					t.Fatal(err)
				}
			}
			switch r.lock {
			case "held":
				holdFile(t, s.LockFile(actor))
			case "removed":
				if err := os.Remove(s.LockFile(actor)); err != nil {
					t.Fatal(err)
				}
			case "closed":
				if err := os.Chmod(s.LockFile(actor), 0); err != nil {
					t.Fatal(err)
				}
			}

			pid, running, err := s.Look(actor)
			var word *strconv.NumError
			switch {
			case r.want.word:
				if !running || !errors.As(err, &word) {
					t.Errorf("%d %v %v, want a held mark with no number", pid, running, err)
				}
			case r.want.is != nil:
				if running || !errors.Is(err, r.want.is) {
					t.Errorf("%d %v %v, want %v", pid, running, err, r.want.is)
				}
			case err != nil || pid != r.want.pid || running != r.want.running:
				t.Errorf("%d %v %v, want %d %v", pid, running, err, r.want.pid, r.want.running)
			}
			if hooked != r.hooked {
				t.Errorf("AfterLock ran %d times, want %d", hooked, r.hooked)
			}
			if _, err := os.Stat(s.LockFile(actor)); r.lock == "removed" && !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the lock file was made again: %v", err)
			}
		})
	}

	t.Run("no folder", func(t *testing.T) {
		s := newStore(t)
		if pid, running, err := s.Look(actor); pid != 0 || running || err != nil {
			t.Errorf("%d %v %v", pid, running, err)
		}
		if _, err := os.Stat(s.Dir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the folder was made: %v", err)
		}
	})
	t.Run("Lock still makes its file and calls the hook", func(t *testing.T) {
		s := newStore(t)
		hooked := 0
		s.AfterLock = func(string) { hooked++ }
		lock(t, s, actor)
		if _, err := os.Stat(s.LockFile(actor)); err != nil || hooked != 1 {
			t.Errorf("file %v, hook %d", err, hooked)
		}
	})
}
