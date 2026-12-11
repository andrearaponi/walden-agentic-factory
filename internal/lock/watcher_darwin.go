//go:build darwin

package lock

import (
	"errors"
	"os"
	"sync"
	"syscall"
)

type darwinDirWatcher struct {
	kq     int
	dirFDs []int
	pr     *os.File
	pw     *os.File
	events chan struct{}
	done   chan struct{}
	once   sync.Once
}

func newOSWatcher(dirs ...string) (DirWatcher, error) {
	kq, err := syscall.Kqueue()
	if err != nil {
		return nil, err
	}
	syscall.CloseOnExec(kq)

	pr, pw, err := os.Pipe()
	if err != nil {
		_ = syscall.Close(kq)
		return nil, err
	}

	var dirFDs []int
	changes := []syscall.Kevent_t{
		{
			Ident:  uint64(pr.Fd()),
			Filter: syscall.EVFILT_READ,
			Flags:  syscall.EV_ADD | syscall.EV_CLEAR,
		},
	}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		fd, openErr := syscall.Open(d, syscall.O_EVTONLY|syscall.O_CLOEXEC, 0)
		if openErr != nil {
			continue
		}
		dirFDs = append(dirFDs, fd)
		changes = append(changes, syscall.Kevent_t{
			Ident:  uint64(fd),
			Filter: syscall.EVFILT_VNODE,
			Flags:  syscall.EV_ADD | syscall.EV_CLEAR,
			Fflags: syscall.NOTE_WRITE | syscall.NOTE_DELETE | syscall.NOTE_RENAME,
		})
	}
	if len(dirFDs) == 0 {
		_ = pr.Close()
		_ = pw.Close()
		_ = syscall.Close(kq)
		return nil, os.ErrNotExist
	}
	if _, err := syscall.Kevent(kq, changes, nil, nil); err != nil {
		for _, fd := range dirFDs {
			_ = syscall.Close(fd)
		}
		_ = pr.Close()
		_ = pw.Close()
		_ = syscall.Close(kq)
		return nil, err
	}

	w := &darwinDirWatcher{
		kq:     kq,
		dirFDs: dirFDs,
		pr:     pr,
		pw:     pw,
		events: make(chan struct{}, 1),
		done:   make(chan struct{}),
	}
	go w.loop()
	return w, nil
}

func (w *darwinDirWatcher) loop() {
	defer close(w.done)
	evs := make([]syscall.Kevent_t, 8)
	wakeIdent := uint64(w.pr.Fd())
	for {
		n, err := syscall.Kevent(w.kq, nil, evs, nil)
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return
		}
		for i := 0; i < n; i++ {
			if evs[i].Ident == wakeIdent && evs[i].Filter == syscall.EVFILT_READ {
				return
			}
		}
		if n > 0 {
			select {
			case w.events <- struct{}{}:
			default:
			}
		}
	}
}

func (w *darwinDirWatcher) Events() <-chan struct{} {
	return w.events
}

func (w *darwinDirWatcher) Close() error {
	var err error
	w.once.Do(func() {
		_ = w.pw.Close()
		<-w.done
		_ = w.pr.Close()
		for _, fd := range w.dirFDs {
			_ = syscall.Close(fd)
		}
		err = syscall.Close(w.kq)
	})
	return err
}
