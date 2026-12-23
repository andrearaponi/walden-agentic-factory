// Package cursors holds the files of state/cursors/ of one actor: the lock that
// serializes everything that touches them, the cursor, the records of delivered
// prompts, the mark of a running wait and the watch state.
package cursors

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Store is the folder state/cursors/ of a factory folder.
type Store struct {
	Dir string
	// BeforeLock runs when a lock was found busy, just before the call that
	// waits for it, and AfterLock once a lock is held. Both are nil outside the
	// tests, which use them to see a call wait.
	BeforeLock, AfterLock func(actor string)
}

var (
	// ErrBusy is the answer to a try of a lock that another holds.
	ErrBusy = errors.New("cursors: lock busy")
	// ErrUnlocked is the answer of a Locked that no longer holds its lock.
	ErrUnlocked = errors.New("cursors: used after Unlock")
)

// Locked is the files of one actor while its lock is held.
type Locked struct {
	s     *Store
	actor string
	lock  *os.File // nil after Unlock
}

// Mark says that a wait of an actor runs. The kernel drops it at any death of
// the process, SIGKILL included.
type Mark struct{ f *os.File }

func (s *Store) path(actor, suffix string) string { return filepath.Join(s.Dir, actor+suffix) }

// LockFile and PromptedFile name the files that a warning has to name.
func (s *Store) LockFile(actor string) string     { return s.path(actor, ".lock") }
func (s *Store) PromptedFile(actor string) string { return s.path(actor, ".prompted") }

// folder makes state/cursors/ when it is missing. It never makes state/.
func (s *Store) folder() error {
	if err := os.Mkdir(s.Dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

func flock(f *os.File, how int) error {
	for {
		err := syscall.Flock(int(f.Fd()), how)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

// Lock takes the lock of an actor. A free lock is taken at once, and the clock
// is asked nothing. For a busy one: with a limit of 0 the call waits as long as
// it takes, with a positive limit at most that long on after, and with a
// negative limit it returns ErrBusy at once.
func (s *Store) Lock(actor string, limit time.Duration, after func(time.Duration) <-chan time.Time) (*Locked, error) {
	if err := s.folder(); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.LockFile(actor), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	err = flock(f, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		if limit < 0 {
			f.Close()
			return nil, ErrBusy
		}
		if s.BeforeLock != nil {
			s.BeforeLock(actor)
		}
		if limit == 0 {
			err = flock(f, syscall.LOCK_EX)
		} else {
			err = lockWithin(f, after(limit))
			if errors.Is(err, errLate) { // the goroutine that waits owns the file now
				return nil, fmt.Errorf("%s: still locked after %s", s.LockFile(actor), limit)
			}
		}
	}
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot lock %s: %w", s.LockFile(actor), err)
	}
	return s.locked(actor, f), nil
}

// locked is the files of an actor once its open lock file is locked.
func (s *Store) locked(actor string, f *os.File) *Locked {
	if s.AfterLock != nil {
		s.AfterLock(actor)
	}
	return &Locked{s: s, actor: actor, lock: f}
}

// Look says whether a wait of the actor runs, as Running does, and makes no
// file. Without a mark nothing else is opened. It never waits: a lock that
// another holds is ErrBusy. A lock file that is gone is an error.
func (s *Store) Look(actor string) (pid int, running bool, err error) {
	if _, err := os.Stat(s.path(actor, ".wait")); errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	} else if err != nil {
		return 0, false, err
	}
	f, err := os.OpenFile(s.LockFile(actor), os.O_RDWR, 0)
	if err != nil {
		return 0, false, err
	}
	if err := flock(f, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return 0, false, ErrBusy
		}
		return 0, false, fmt.Errorf("cannot lock %s: %w", s.LockFile(actor), err)
	}
	l := s.locked(actor, f)
	defer l.Unlock()
	return l.Running()
}

var errLate = errors.New("cursors: the limit passed")

// lockWithin waits for the lock until late fires. A call that gave up leaves the
// file to the goroutine, which closes it once it gets the lock.
func lockWithin(f *os.File, late <-chan time.Time) error {
	result := make(chan error)
	gaveUp := make(chan struct{})
	go func() {
		err := flock(f, syscall.LOCK_EX)
		select {
		case result <- err:
		case <-gaveUp:
			f.Close()
		}
	}()
	select {
	case err := <-result:
		return err
	case <-late:
		close(gaveUp)
		return errLate
	}
}

// Unlock releases the lock. A second call does nothing.
func (l *Locked) Unlock() {
	if l.lock != nil {
		l.lock.Close()
		l.lock = nil
	}
}

// Cursor returns the cursor of the actor, 0 without a file.
func (l *Locked) Cursor() (int64, error) {
	if l.lock == nil {
		return 0, ErrUnlocked
	}
	return l.s.PeekCursor(l.actor)
}

// PeekCursor reads a cursor without the lock: a hint, never a decision.
func (s *Store) PeekCursor(actor string) (int64, error) {
	content, err := os.ReadFile(s.path(actor, ""))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	digits, ok := strings.CutSuffix(string(content), "\n")
	n, err := strconv.ParseUint(digits, 10, 63)
	if !ok || err != nil {
		return 0, fmt.Errorf("state/cursors/%s does not hold a number and a newline", actor)
	}
	return int64(n), nil
}

// SetCursor writes the greater of the cursor and seq, and drops the records of
// the prompts that the cursor passed.
func (l *Locked) SetCursor(seq int64) error {
	cursor, err := l.Cursor()
	if err != nil {
		return err
	}
	if cursor > seq {
		seq = cursor
	}
	if err := replace(l.s.path(l.actor, ""), []byte(strconv.FormatInt(seq, 10)+"\n")); err != nil {
		return err
	}
	return l.prune(seq)
}

func (l *Locked) prune(cursor int64) error {
	prompted, order, err := l.s.prompted(l.actor)
	if err != nil {
		return err
	}
	var kept bytes.Buffer
	dropped := false
	for _, seq := range order {
		if seq > cursor && prompted[seq] {
			fmt.Fprintf(&kept, "%d\n", seq)
		} else {
			dropped = true
		}
	}
	if !dropped {
		return nil
	}
	return replace(l.s.PromptedFile(l.actor), kept.Bytes())
}

// prompted reads the records. A line that is not a number is skipped: at worst
// an event is shown again.
func (s *Store) prompted(actor string) (map[int64]bool, []int64, error) {
	content, err := os.ReadFile(s.PromptedFile(actor))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	set := map[int64]bool{}
	var order []int64
	for _, line := range strings.Split(string(content), "\n") {
		if seq, err := strconv.ParseInt(line, 10, 64); err == nil {
			set[seq] = true
			order = append(order, seq)
		}
	}
	return set, order, nil
}

// PeekPrompted reads the records of delivered prompts without the lock: what
// was shown, never a decision.
func (s *Store) PeekPrompted(actor string) (map[int64]bool, error) {
	set, _, err := s.prompted(actor)
	return set, err
}

// Prompted returns the events for which a prompt to the actor was delivered.
func (l *Locked) Prompted() (map[int64]bool, error) {
	if l.lock == nil {
		return nil, ErrUnlocked
	}
	set, _, err := l.s.prompted(l.actor)
	return set, err
}

// AddPrompted records a delivered prompt.
func (l *Locked) AddPrompted(seq int64) error {
	if l.lock == nil {
		return ErrUnlocked
	}
	return l.s.AddPrompted(l.actor, seq)
}

// AddPrompted records a delivered prompt without the lock: only for a prompt
// whose sender could not take it.
func (s *Store) AddPrompted(actor string, seq int64) (err error) {
	f, err := os.OpenFile(s.PromptedFile(actor), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if closing := f.Close(); err == nil {
			err = closing
		}
	}()
	_, err = fmt.Fprintf(f, "%d\n", seq)
	return err
}

// Running says whether a wait of the actor runs, and its process id.
func (l *Locked) Running() (pid int, running bool, err error) {
	if l.lock == nil {
		return 0, false, ErrUnlocked
	}
	f, err := os.Open(l.s.path(l.actor, ".wait"))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	defer f.Close() // and so releases the lock that the try below may take
	err = flock(f, syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		return 0, false, nil
	}
	if !errors.Is(err, syscall.EWOULDBLOCK) {
		return 0, false, err
	}
	content, err := os.ReadFile(f.Name())
	if err != nil {
		return 0, false, err
	}
	pid, err = strconv.Atoi(strings.TrimSpace(string(content)))
	return pid, true, err
}

// MarkRunning marks this process as the running wait of the actor.
func (l *Locked) MarkRunning() (*Mark, error) {
	if l.lock == nil {
		return nil, ErrUnlocked
	}
	f, err := os.OpenFile(l.s.path(l.actor, ".wait"), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err := flock(f, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot mark %s: %w", f.Name(), err)
	}
	if err := f.Truncate(0); err != nil {
		f.Close()
		return nil, err
	}
	if _, err := fmt.Fprintf(f, "%d\n", os.Getpid()); err != nil {
		f.Close()
		return nil, err
	}
	return &Mark{f: f}, nil
}

// Release takes the mark away. A second call does nothing.
func (m *Mark) Release() {
	if m.f != nil {
		m.f.Close()
		m.f = nil
	}
}

// ReadWatch returns the watch state of the actor, nil without a file.
func (s *Store) ReadWatch(actor string) ([]byte, error) {
	content, err := os.ReadFile(s.WatchFile(actor))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return content, err
}

// WriteWatch replaces the watch state of the actor.
func (s *Store) WriteWatch(actor string, content []byte) error {
	if err := s.folder(); err != nil {
		return err
	}
	return replace(s.WatchFile(actor), content)
}

// WatchFile names the watch state of the actor.
func (s *Store) WatchFile(actor string) string { return s.path(actor, ".watch") }

// replace writes a new file that takes the place of the old one.
func replace(name string, content []byte) error {
	if err := os.WriteFile(name+".tmp", content, 0o644); err != nil {
		return err
	}
	return os.Rename(name+".tmp", name)
}
