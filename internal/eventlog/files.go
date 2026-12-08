package eventlog

import "os"

// fileSystem is how an append reaches the log and its lock. A test wraps it: a
// sync leaves no trace in a file, and neither does the release of a lock.
type fileSystem interface {
	open(name string, flag int, perm os.FileMode) (file, error)
}

type file interface {
	Fd() uintptr
	Write([]byte) (int, error)
	Truncate(size int64) error
	Sync() error
	Close() error
}

type osFiles struct{}

func (osFiles) open(name string, flag int, perm os.FileMode) (file, error) {
	f, err := os.OpenFile(name, flag, perm)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// hooks let a test see an append around its wait for the lock.
type hooks struct {
	beforeLock, afterLock func()
}

func call(hook func()) {
	if hook != nil {
		hook()
	}
}
