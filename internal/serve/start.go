package serve

// This file is the start of a service around its last step: what the child of
// serve --detach gets from its parent, and the order in which a service takes
// its lock, makes its last look and publishes its process ID.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

// parentFD is the descriptor on which serve --detach hands state/ to its child.
const parentFD = 3

// parentWait and parentLook bound the wait of the first pass of a child for the
// success of its parent.
const (
	parentWait = time.Second
	parentLook = 20 * time.Millisecond
)

// AdoptParent reports whether this process is the child of serve --detach: its
// descriptor 3 is the open state/ folder of the round. It closes the descriptor
// then, which shares the start lock of the parent. It is called before the
// process opens any file, because later its own state/ could get that number.
func AdoptParent(factoryDir string) bool {
	var passed, state syscall.Stat_t
	if syscall.Fstat(parentFD, &passed) != nil || syscall.Stat(filepath.Join(factoryDir, "state"), &state) != nil {
		return false
	}
	if passed.Mode&syscall.S_IFMT != syscall.S_IFDIR || passed.Dev != state.Dev || passed.Ino != state.Ino {
		return false
	}
	_ = syscall.Close(parentFD)
	return true
}

// startService takes the lock of the service and publishes its process ID, with
// the last look of the start in between: a published process ID means a service
// that has made it.
func startService(ctx context.Context, factoryDir string, deps Deps, after func(time.Duration) <-chan time.Time, telEnabled bool) (*ServeLock, error) {
	step := deps.Start
	if step == nil {
		return AcquireLock(factoryDir)
	}
	pause := func() {
		select {
		case <-ctx.Done():
		case <-after(ownLook):
		}
	}
	var lock *ServeLock
	own := func(context.Context) (err error) {
		lock, err = takeLock(factoryDir, pause)
		return err
	}
	fail := func(err error) (*ServeLock, error) {
		lock.Release()
		if !deps.Child {
			_ = step.TakeOut(context.WithoutCancel(ctx))
		}
		step.Close()
		return nil, err
	}

	if deps.Child {
		if err := step.Join(ctx); err != nil {
			return fail(err)
		}
		if err := own(ctx); err != nil {
			return fail(err)
		}
		if err := step.LastLook(deps.Parent); err != nil {
			return fail(err)
		}
	} else {
		// In the foreground the lock of the service and the telemetry daemon
		// are the last refusals, under the start lock and before the store.
		step.OwnService = func(ctx context.Context) error {
			if err := own(ctx); err != nil {
				return err
			}
			if !telEnabled {
				return nil
			}
			runs, err := step.DaemonNow(ctx)
			if err != nil || !runs {
				return err
			}
			return &DaemonRunningError{PID: telemetry.ReadPID(filepath.Join(factoryDir, "state", "telemetry"))}
		}
		if err := step.Take(ctx); err != nil {
			lock.Release()
			return nil, err
		}
	}
	if err := lock.publish(); err != nil {
		return fail(err)
	}
	if round.Closed(factoryDir, nil) {
		return fail(errors.New("the round is closed: state/closed exists"))
	}
	return lock, nil
}

// afterParent makes the first pass of a child wait, for one second at most, for
// its parent to record its success.
func afterParent(ctx context.Context, factoryDir string, now func() time.Time, after func(time.Duration) <-chan time.Time, ask func() (telemetry.Settings, error)) func() (telemetry.Settings, error) {
	first := true
	return func() (telemetry.Settings, error) {
		if first {
			first = false
			deadline := now().Add(parentWait)
			for ctx.Err() == nil && now().Before(deadline) {
				if round.ReadActiveChoice(factoryDir).Parts.Tentative == nil {
					break
				}
				select {
				case <-ctx.Done():
				case <-after(parentLook):
				}
			}
		}
		return ask()
	}
}

// overtakenAgain adds what to do to the error of a service start that was
// overtaken.
func overtakenAgain(err error) error {
	return fmt.Errorf("%w; run it again if the round is open", err)
}
