// Package serve implements the foreground factory serve process:
// single-instance locking, read-only watch state, stalled-agent and event-log
// watches, and in-process telemetry export loop coordination.
package serve

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	serveLockFile  = "serve.lock"
	servePIDFile   = "serve.pid"
	watchStateFile = "serve-watch.json"
)

// ErrServeAlreadyRunning indicates another process already holds state/serve.lock.
var ErrServeAlreadyRunning = errors.New("factory serve already running")

// AlreadyRunningError indicates another factory serve process holds state/serve.lock.
type AlreadyRunningError struct {
	PID int
}

func (e *AlreadyRunningError) Error() string {
	if e.PID > 0 {
		return fmt.Sprintf("factory serve: already running (pid %d); stop it with: kill %d", e.PID, e.PID)
	}
	return "factory serve: already running (pid unknown); stop it with: kill <pid>"
}

// DaemonRunningError indicates a standalone telemetry daemon holds state/telemetry/daemon.lock.
type DaemonRunningError struct {
	PID int
}

func (e *DaemonRunningError) Error() string {
	if e.PID > 0 {
		return fmt.Sprintf("factory serve: telemetry daemon already running (pid %d); stop it first with: factory telemetry stop", e.PID)
	}
	return "factory serve: telemetry daemon already running (pid unknown); stop it first with: factory telemetry stop"
}

// ServeLock holds the exclusive flock on state/serve.lock and owns state/serve.pid.
type ServeLock struct {
	file     *os.File
	stateDir string
	pid      int
	released bool
}

// AcquireLock validates state/ exists, takes a non-blocking exclusive flock on
// state/serve.lock, and atomically writes the current PID to state/serve.pid.
func AcquireLock(factoryDir string) (*ServeLock, error) {
	stateDir := filepath.Join(factoryDir, "state")
	info, err := os.Stat(stateDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("%s has no folder state/", factoryDir)
	}

	f, err := tryLockServe(stateDir, true)
	if err != nil {
		if errors.Is(err, ErrServeAlreadyRunning) {
			return nil, &AlreadyRunningError{PID: ReadServePID(stateDir)}
		}
		return nil, err
	}

	pid := os.Getpid()
	if err := WriteAtomic(stateDir, servePIDFile, []byte(fmt.Sprintf("%d\n", pid))); err != nil {
		releaseFlock(f)
		return nil, err
	}

	return &ServeLock{
		file:     f,
		stateDir: stateDir,
		pid:      pid,
	}, nil
}

// tryLockServe attempts a non-blocking exclusive flock on state/serve.lock.
// When create is false and the file does not exist, it returns fs.ErrNotExist
// without creating any file or directory. When another holder owns the lock,
// it returns ErrServeAlreadyRunning.
func tryLockServe(stateDir string, create bool) (*os.File, error) {
	lockPath := filepath.Join(stateDir, serveLockFile)
	flags := os.O_RDONLY
	if create {
		flags = os.O_RDWR | os.O_CREATE
	}
	f, err := os.OpenFile(lockPath, flags, 0o644)
	if err != nil {
		if !create && errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, fmt.Errorf("open %s: %w", lockPath, err)
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
				return nil, ErrServeAlreadyRunning
			}
			return nil, fmt.Errorf("lock %s: %w", lockPath, err)
		}
		return f, nil
	}
}

func releaseFlock(f *os.File) {
	if f == nil {
		return
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	_ = f.Close()
}

// ProbeServe checks strictly read-only whether a live process holds state/serve.lock.
// It never creates state/ or state/serve.lock, and returns false when missing or unreadable.
func ProbeServe(stateDir string) bool {
	f, err := tryLockServe(stateDir, false)
	if errors.Is(err, ErrServeAlreadyRunning) {
		return true
	}
	if err == nil {
		releaseFlock(f)
	}
	return false
}

// RemoveServePID deletes state/serve.pid. When expectedPID > 0, it removes the
// file only if its recorded PID still equals expectedPID.
func RemoveServePID(stateDir string, expectedPID int) {
	if expectedPID > 0 && ReadServePID(stateDir) != expectedPID {
		return
	}
	_ = os.Remove(filepath.Join(stateDir, servePIDFile))
}

// Release removes state/serve.pid when it still holds this process's PID,
// unlocks state/serve.lock, and closes the file descriptor.
func (l *ServeLock) Release() {
	if l == nil || l.released {
		return
	}
	l.released = true
	RemoveServePID(l.stateDir, l.pid)
	if l.file != nil {
		releaseFlock(l.file)
		l.file = nil
	}
}

// ReadServePID parses state/serve.pid as a strictly positive decimal integer,
// returning 0 when missing, unreadable, or malformed.
func ReadServePID(stateDir string) int {
	raw, err := os.ReadFile(filepath.Join(stateDir, servePIDFile))
	if err != nil {
		return 0
	}
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return 0
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0
		}
	}
	pid, err := strconv.Atoi(s)
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

// WriteAtomic writes data to dir/name via a unique temporary file, Sync, Close,
// and Rename, leaving no partial file on error.
func WriteAtomic(dir, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, "."+name+".tmp.*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, filepath.Join(dir, name)); err != nil {
		return err
	}
	cleanup = false
	return nil
}
