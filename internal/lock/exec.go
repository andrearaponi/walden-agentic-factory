package lock

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func (r *runner) executeHeld() int {
	if regularFileExists(r.prePath) || regularFileExists(r.postPath) {
		return r.executeWithHooks()
	}
	return r.executeNoHooks()
}

func (r *runner) executeNoHooks() int {
	stateDir := filepath.Join(r.lockPath, "state")
	cmd := exec.Command(r.opts.Command[0], r.opts.Command[1:]...)
	cmd.Dir = r.cwd
	cmd.Stdin = r.stdin
	cmd.Stdout = r.stdout
	cmd.Stderr = r.stderr
	cmd.Env = envWithLockState(stateDir)

	var code int
	if err := cmd.Start(); err != nil {
		code = exitCodeFromStartErr(err, r.stderr)
	} else {
		waitCh := make(chan error, 1)
		go func() {
			waitCh <- cmd.Wait()
		}()
		select {
		case err := <-waitCh:
			code = exitCodeFromWait(cmd.ProcessState, err)
		case sig := <-r.sigCh:
			r.interrupted = true
			r.ignoreSignals()
			_ = cmd.Process.Signal(sig)
			<-waitCh
			code = holdSignalExitCode(sig)
		}
	}

	_ = os.RemoveAll(r.lockPath)
	fmt.Fprintf(r.stderr, "with-lock: %s released\n", r.opts.Resource)
	return code
}

func envWithLockState(stateDir string) []string {
	base := os.Environ()
	out := make([]string, 0, len(base)+1)
	for _, kv := range base {
		if strings.HasPrefix(kv, "LOCK_STATE=") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "LOCK_STATE="+stateDir)
}

func exitCodeFromStartErr(err error, stderr io.Writer) int {
	fmt.Fprintf(stderr, "with-lock: %v\n", err)
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return 127
	}
	return 126
}

func exitCodeFromWait(ps *os.ProcessState, err error) int {
	if ps != nil {
		if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		return ps.ExitCode()
	}
	if err == nil {
		return 0
	}
	return 1
}

func holdSignalExitCode(sig os.Signal) int {
	if sig == syscall.SIGHUP {
		return 129
	}
	return 143
}

// endGroup terminates every process in pgid: SIGTERM + SIGCONT, up to 5 x 1s
// grace polls via r.after, then SIGKILL and up to 5 x 1s polls, warning on
// stderr if any process still remains.
func (r *runner) endGroup(pgid int, sigCh <-chan os.Signal, onSig func(os.Signal)) {
	if pgid <= 0 {
		return
	}
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	_ = syscall.Kill(-pgid, syscall.SIGCONT)
	for n := 0; n < 5 && r.pgidAlive(pgid); n++ {
		sigCh = r.waitEndGroupStep(sigCh, onSig)
	}
	if r.pgidAlive(pgid) {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		for n := 0; n < 5 && r.pgidAlive(pgid); n++ {
			sigCh = r.waitEndGroupStep(sigCh, onSig)
		}
		if r.pgidAlive(pgid) {
			fmt.Fprintf(r.stderr, "with-lock: processes of the command still run after SIGKILL (group %d)\n", pgid)
		}
	}
}

func (r *runner) waitEndGroupStep(sigCh <-chan os.Signal, onSig func(os.Signal)) <-chan os.Signal {
	tick := r.after(time.Second)
	for {
		select {
		case <-tick:
			return sigCh
		case sig := <-sigCh:
			if onSig != nil {
				onSig(sig)
			}
			sigCh = nil
		}
	}
}
