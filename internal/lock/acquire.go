package lock

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func (r *runner) acquire() (exitCode int, acquired bool) {
	if fileExists(r.dirtyPath) {
		return r.refuseDirty(), false
	}

	waitStart := r.now()
	var deadline time.Time
	if r.opts.Timeout > 0 {
		deadline = waitStart.Add(r.opts.Timeout)
	}

	var watcher DirWatcher
	var watchCh <-chan struct{}
	defer func() {
		if watcher != nil {
			_ = watcher.Close()
		}
	}()

	var lastStateKey string
	var lastPrintedAt time.Time
	printedOnce := false
	firstFailure := true

	for {
		if fileExists(r.dirtyPath) {
			return r.refuseDirty(), false
		}

		ahead, firstFile, firstLine := r.queueAhead()
		if ahead == 0 {
			if err := os.Mkdir(r.lockPath, 0o755); err == nil {
				return 0, true
			}
		}

		if firstFailure {
			firstFailure = false
			r.queueJoin()
			watchFn := r.opts.Watch
			if watchFn == nil {
				watchFn = newOSWatcher
			}
			if w, err := watchFn(r.locksDir, r.queueDir); err == nil && w != nil {
				watcher = w
				watchCh = w.Events()
			}
			// Re-check immediately after queue join and watch registration so
			// a lock release or dirty mark between failed Mkdir and watch setup
			// is never missed.
			if fileExists(r.dirtyPath) {
				return r.refuseDirty(), false
			}
			ahead, firstFile, firstLine = r.queueAhead()
			if ahead == 0 {
				if err := os.Mkdir(r.lockPath, 0o755); err == nil {
					return 0, true
				}
			}
		}

		var owner string
		var pid int
		lockIsDir := dirExists(r.lockPath)
		if lockIsDir {
			owner, pid = r.readOwner()
			if pid > 0 && !r.pidAlive(pid) && !r.groupRuns() {
				if fileExists(filepath.Join(r.lockPath, "post-owed")) {
					r.markDirty("its holder stopped before the post hook finished")
					return r.refuseDirty(), false
				}
				if fileExists(filepath.Join(r.lockPath, "root")) {
					fmt.Fprintf(r.stderr, "with-lock: removing the stale lock of a dead process (%s)\n", owner)
				} else {
					fmt.Fprintf(r.stderr, "with-lock: removing the stale lock of a dead process, left by an older with-lock.sh that kept no journal: it cannot tell whether a post hook was owed (%s)\n", owner)
				}
				_ = os.RemoveAll(r.lockPath)
				continue
			}
			if pid == 0 {
				if info, err := os.Stat(r.lockPath); err == nil {
					if r.now().Sub(info.ModTime()) > 60*time.Second {
						fmt.Fprintln(r.stderr, "with-lock: removing an unsigned lock older than a minute")
						_ = os.RemoveAll(r.lockPath)
						continue
					}
				}
			}
			// Wait behind a live or unsigned (<= 60s) holder: record first holder once for telemetry.
			if !r.contended {
				r.contended = true
				r.holderRoot = readFirstLine(filepath.Join(r.lockPath, "root"))
				r.holderHead = readFirstLine(filepath.Join(r.lockPath, "head"))
				r.holderPane = readFirstLine(filepath.Join(r.lockPath, "pane"))
			}
		}

		behind := ""
		if ahead == 1 {
			behind = "1 call waits before this one"
		} else if ahead > 1 {
			behind = fmt.Sprintf("%d calls wait before this one", ahead)
		}

		freeFor := ""
		if behind != "" && !lockIsDir {
			freeFor = fmt.Sprintf("%s; the first is %s (%s)", behind, firstLine, firstFile)
		}

		now := r.now()
		if r.opts.Timeout > 0 && !now.Before(deadline) {
			waitedSec := int(now.Sub(waitStart) / time.Second)
			if waitedSec < int(r.opts.Timeout/time.Second) {
				waitedSec = int(r.opts.Timeout / time.Second)
			}
			info := freeFor
			if info == "" {
				info = owner
			}
			fmt.Fprintf(r.stderr, "with-lock: %s is still held after %ds (%s)\n", r.opts.Resource, waitedSec, info)
			return 75, false
		}

		nap := r.opts.Poll
		if r.opts.Timeout > 0 {
			rem := deadline.Sub(now)
			if rem < nap {
				nap = rem
			}
		}
		napSec := int((nap + time.Second - 1) / time.Second)
		if napSec < 1 {
			napSec = 1
		}

		stateKey, waitMsg := r.formatWaitMessage(lockIsDir, pid, owner, behind, freeFor, napSec)
		if !printedOnce || stateKey != lastStateKey || now.Sub(lastPrintedAt) >= r.opts.Poll {
			fmt.Fprintln(r.stderr, waitMsg)
			printedOnce = true
			lastStateKey = stateKey
			lastPrintedAt = now
		}

		select {
		case sig := <-r.sigCh:
			r.interrupted = true
			return waitSignalExitCode(sig), false
		case <-watchCh:
			continue
		case <-r.after(nap):
			continue
		}
	}
}

func (r *runner) formatWaitMessage(lockIsDir bool, pid int, owner, behind, freeFor string, napSec int) (stateKey, msg string) {
	if freeFor != "" {
		return "free|" + freeFor, fmt.Sprintf("with-lock: %s is free; %s; waiting %ds", r.opts.Resource, freeFor, napSec)
	}
	suffix := ""
	if behind != "" {
		suffix = "; " + behind
	}
	if lockIsDir && pid > 0 && !r.pidAlive(pid) {
		g := r.readGroup()
		return fmt.Sprintf("group|%d|%s|%s", g, owner, behind),
			fmt.Sprintf("with-lock: %s is held by process group %d of a holder that is gone (%s)%s; waiting %ds", r.opts.Resource, g, owner, suffix, napSec)
	}
	return fmt.Sprintf("held|%s|%s", owner, behind),
		fmt.Sprintf("with-lock: %s is held (%s)%s; waiting %ds", r.opts.Resource, owner, suffix, napSec)
}

func waitSignalExitCode(sig os.Signal) int {
	switch sig {
	case syscall.SIGHUP:
		return 129
	case syscall.SIGINT:
		return 130
	default:
		return 143
	}
}
