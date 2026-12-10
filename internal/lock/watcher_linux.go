//go:build linux

package lock

import (
	"os"
	"sync"
	"syscall"
)

type linuxDirWatcher struct {
	file   *os.File
	events chan struct{}
	done   chan struct{}
	once   sync.Once
}

func newOSWatcher(dirs ...string) (DirWatcher, error) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	const mask = syscall.IN_DELETE | syscall.IN_MOVED_FROM | syscall.IN_CREATE | syscall.IN_MOVED_TO
	watched := 0
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if _, err := syscall.InotifyAddWatch(fd, d, mask); err == nil {
			watched++
		}
	}
	if watched == 0 {
		_ = syscall.Close(fd)
		return nil, os.ErrNotExist
	}
	f := os.NewFile(uintptr(fd), "inotify")
	w := &linuxDirWatcher{
		file:   f,
		events: make(chan struct{}, 1),
		done:   make(chan struct{}),
	}
	go w.loop()
	return w, nil
}

func (w *linuxDirWatcher) loop() {
	defer close(w.done)
	buf := make([]byte, 4096)
	for {
		n, err := w.file.Read(buf)
		if n > 0 {
			select {
			case w.events <- struct{}{}:
			default:
			}
		}
		if err != nil {
			return
		}
	}
}

func (w *linuxDirWatcher) Events() <-chan struct{} {
	return w.events
}

func (w *linuxDirWatcher) Close() error {
	var err error
	w.once.Do(func() {
		err = w.file.Close()
		<-w.done
	})
	return err
}
