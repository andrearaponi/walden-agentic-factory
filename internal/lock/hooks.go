package lock

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const hookShellScript = `
_wl_keep=""
for _wl_n in $_WL_OTEL_NAMES; do
  if [ -n "${!_wl_n+set}" ]; then
    eval "_wl_kept_$_wl_n=\${$_wl_n}"
    _wl_keep="$_wl_keep $_wl_n"
  fi
done
if [ -f "$_WL_ROOT/factory.env" ]; then
  . "$_WL_ROOT/factory.env"
fi
for _wl_n in $_wl_keep; do
  eval "export $_wl_n=\"\$_wl_kept_$_wl_n\""
  unset "_wl_kept_$_wl_n"
done
unset _wl_keep _wl_n

ROOT=$_WL_ROOT
LOCKS=$_WL_LOCKS
RES=$_WL_RES
LOCK=$_WL_LOCK
DIRTY=$_WL_DIRTY
PRE=$_WL_PRE
POST=$_WL_POST
LOCK_STATE=$_WL_LOCK_STATE
_wl_rt=$_WL_RUN_TIMEOUT
export LOCK_STATE
readonly ROOT LOCKS RES LOCK DIRTY PRE POST LOCK_STATE
unset _WL_ROOT _WL_LOCKS _WL_RES _WL_LOCK _WL_DIRTY _WL_PRE _WL_POST _WL_LOCK_STATE _WL_RUN_TIMEOUT _WL_OTEL_NAMES

_wl_sig=""
trap '_wl_sig=129' HUP
trap '_wl_sig=143' INT TERM

_wl_read_ctrl() {
  _wl_ctrl=""
  while :; do
    _wl_sig=""
    if IFS= read -r _wl_ctrl <&4; then
      return 0
    fi
    if [ -n "$_wl_sig" ]; then
      continue
    fi
    return 1
  done
}

_wl_phase=run
if [ -f "$PRE" ]; then
  _wl_pre_rc=0
  . "$PRE" || _wl_pre_rc=$?
  if [ "$_wl_pre_rc" -ne 0 ]; then
    echo "with-lock: the pre hook of $RES failed" >&2
    printf 'pre_failed 70\n' >&3
    _wl_phase=post_wait
  fi
fi

if [ "$_wl_phase" = run ]; then
  printf 'pre_ok\n' >&3
  if ! _wl_read_ctrl; then
    exit 1
  fi
  case "$_wl_ctrl" in
    run)
      if [ "$_wl_rt" = 1 ]; then
        set -m
        sh -c 'echo "$$" > "$1" && shift && exec "$@"' with-lock "$LOCK/group" "$@" < /dev/null 3>&- 4<&- &
        _wl_cmd_pid=$!
        set +m
        printf 'pgid %s\n' "$_wl_cmd_pid" >&3
      else
        exec 5<&0
        "$@" 0<&5 3>&- 4<&- 5<&- &
        _wl_cmd_pid=$!
        exec 5<&-
        printf 'cmd_pid %s\n' "$_wl_cmd_pid" >&3
      fi
      _wl_prev_rc=""
      while :; do
        _wl_sig=""
        _wl_rc=0
        wait "$_wl_cmd_pid" 2>/dev/null || _wl_rc=$?
        if [ -z "$_wl_sig" ]; then
          if [ "$_wl_rc" -eq 127 ] && [ -n "$_wl_prev_rc" ]; then
            _wl_rc=$_wl_prev_rc
          fi
          break
        fi
        if [ "$_wl_rc" -ne 127 ] || [ -z "$_wl_prev_rc" ]; then
          _wl_prev_rc=$_wl_rc
        fi
      done
      printf 'done %s\n' "$_wl_rc" >&3
      _wl_phase=post_wait
      ;;
    skip)
      _wl_phase=post_now
      ;;
    *)
      exit 1
      ;;
  esac
fi

trap '' HUP INT TERM
if [ "$_wl_phase" = post_wait ]; then
  _wl_ctrl=""
  if ! IFS= read -r _wl_ctrl <&4 || [ "$_wl_ctrl" != "go" ]; then
    exit 1
  fi
fi
_wl_post=0
if [ -f "$POST" ]; then
  . "$POST" || _wl_post=$?
fi
printf 'post %s\n' "$_wl_post" >&3
exit 0
`

func (r *runner) executeWithHooks() int {
	// NFR4 / R3.AC1: post-owed MUST exist before sourcing the pre hook.
	if err := os.WriteFile(filepath.Join(r.lockPath, "post-owed"), nil, 0o644); err != nil {
		fmt.Fprintf(r.stderr, "with-lock: cannot create post-owed: %v\n", err)
		return 70
	}

	statusR, statusW, err := os.Pipe()
	if err != nil {
		fmt.Fprintf(r.stderr, "with-lock: cannot create status pipe: %v\n", err)
		return 70
	}
	ctrlR, ctrlW, err := os.Pipe()
	if err != nil {
		_ = statusR.Close()
		_ = statusW.Close()
		fmt.Fprintf(r.stderr, "with-lock: cannot create control pipe: %v\n", err)
		return 70
	}

	args := append([]string{"-uo", "pipefail", "-c", hookShellScript, "with-lock"}, r.opts.Command...)
	cmd := exec.Command("bash", args...)
	cmd.Dir = r.cwd
	cmd.Stdin = r.stdin
	cmd.Stdout = r.stdout
	cmd.Stderr = r.stderr
	cmd.ExtraFiles = []*os.File{statusW, ctrlR} // fd 3, fd 4
	cmd.Env = r.hookEnv()

	if err := cmd.Start(); err != nil {
		_ = statusR.Close()
		_ = statusW.Close()
		_ = ctrlR.Close()
		_ = ctrlW.Close()
		fmt.Fprintf(r.stderr, "with-lock: cannot start bash for hooks: %v\n", err)
		r.markDirty("could not start hook shell")
		if b, rErr := os.ReadFile(r.dirtyPath); rErr == nil {
			_, _ = r.stderr.Write(b)
		}
		return 70
	}
	// Close child ends in parent.
	_ = statusW.Close()
	_ = ctrlR.Close()

	lineCh := make(chan string, 8)
	go func() {
		defer close(lineCh)
		sc := bufio.NewScanner(statusR)
		for sc.Scan() {
			lineCh <- sc.Text()
		}
	}()

	exitCode := 70
	postRC := -1
	pgid := 0
	cmdPID := 0
	inCmd := false
	sentPostGo := false
	var lastSig os.Signal
	sigCh := r.sigCh
	var timeoutCh <-chan time.Time

loop:
	for {
		select {
		case line, ok := <-lineCh:
			if !ok {
				break loop
			}
			switch {
			case line == "pre_ok":
				if !r.interrupted {
					if sig, ok := r.checkPendingSignal(false); ok {
						r.interrupted = true
						lastSig = sig
						exitCode = holdSignalExitCode(sig)
					}
				}
				if r.interrupted {
					r.ignoreSignals()
					sigCh = nil
					sentPostGo = true
					_, _ = io.WriteString(ctrlW, "skip\n")
				} else {
					_, _ = io.WriteString(ctrlW, "run\n")
				}
			case strings.HasPrefix(line, "pre_failed "):
				if !r.interrupted {
					if sig, ok := r.checkPendingSignal(false); ok {
						r.interrupted = true
						lastSig = sig
						exitCode = holdSignalExitCode(sig)
					} else {
						exitCode = 70
					}
				}
				r.ignoreSignals()
				sigCh = nil
				sentPostGo = true
				_, _ = io.WriteString(ctrlW, "go\n")
			case strings.HasPrefix(line, "pgid "):
				p, _ := strconv.Atoi(strings.TrimPrefix(line, "pgid "))
				pgid = p
				inCmd = true
				if r.interrupted {
					r.endGroup(pgid, nil, nil)
				} else if r.opts.RunTimeout > 0 {
					timeoutCh = r.after(r.opts.RunTimeout)
				}
			case strings.HasPrefix(line, "cmd_pid "):
				p, _ := strconv.Atoi(strings.TrimPrefix(line, "cmd_pid "))
				cmdPID = p
				inCmd = true
				if r.interrupted && cmdPID > 0 {
					signalCmdPID(cmdPID, lastSig)
				}
			case strings.HasPrefix(line, "done "):
				rc, _ := strconv.Atoi(strings.TrimPrefix(line, "done "))
				inCmd = false
				timeoutCh = nil
				if !r.interrupted && !r.timedOut {
					if sig, ok := r.checkPendingSignal(isHandledSignalCode(rc)); ok {
						r.interrupted = true
						lastSig = sig
						exitCode = holdSignalExitCode(sig)
						r.ignoreSignals()
						sigCh = nil
						if pgid > 0 {
							r.endGroup(pgid, nil, nil)
						}
					} else {
						exitCode = rc
					}
				}
				if pgid > 0 {
					_ = os.Remove(filepath.Join(r.lockPath, "group"))
					pgid = 0
				}
				r.ignoreSignals()
				sigCh = nil
				if !sentPostGo {
					sentPostGo = true
					_, _ = io.WriteString(ctrlW, "go\n")
				}
			case strings.HasPrefix(line, "post "):
				if rc, err := strconv.Atoi(strings.TrimPrefix(line, "post ")); err == nil {
					postRC = rc
				}
				break loop
			}

		case <-timeoutCh:
			timeoutCh = nil
			if pgid > 0 {
				_ = os.WriteFile(filepath.Join(r.lockPath, "timed-out"), []byte("1\n"), 0o644)
				sec := int(r.opts.RunTimeout / time.Second)
				fmt.Fprintf(r.stderr, "with-lock: %s command exceeded --run-timeout %ds; stopping its processes (group %d)\n",
					r.opts.Resource, sec, pgid)
				r.endGroup(pgid, sigCh, func(sig os.Signal) {
					r.interrupted = true
					lastSig = sig
					exitCode = holdSignalExitCode(sig)
					r.ignoreSignals()
					sigCh = nil
				})
				for inCmd {
					select {
					case line, ok := <-lineCh:
						if !ok || strings.HasPrefix(line, "done ") {
							inCmd = false
						}
					case sig := <-sigCh:
						r.interrupted = true
						lastSig = sig
						exitCode = holdSignalExitCode(sig)
						r.ignoreSignals()
						sigCh = nil
					}
				}
				if !r.interrupted {
					if sig, ok := r.checkPendingSignal(false); ok {
						r.interrupted = true
						lastSig = sig
						exitCode = holdSignalExitCode(sig)
					}
				}
				_ = os.Remove(filepath.Join(r.lockPath, "group"))
				pgid = 0
				if !r.interrupted {
					r.timedOut = true
					exitCode = 124
					r.appendIncident("timed-out", fmt.Sprintf("command exceeded --run-timeout %ds (%s)", sec, strings.Join(r.opts.Command, " ")))
				}
				r.ignoreSignals()
				sigCh = nil
				if !sentPostGo {
					sentPostGo = true
					_, _ = io.WriteString(ctrlW, "go\n")
				}
			}

		case sig := <-sigCh:
			r.interrupted = true
			lastSig = sig
			exitCode = holdSignalExitCode(sig)
			r.ignoreSignals()
			sigCh = nil
			timeoutCh = nil
			if inCmd {
				if pgid > 0 {
					r.endGroup(pgid, nil, nil)
				} else if cmdPID > 0 {
					signalCmdPID(cmdPID, sig)
				}
				for inCmd {
					line, ok := <-lineCh
					if !ok || strings.HasPrefix(line, "done ") {
						inCmd = false
					}
				}
				if pgid > 0 {
					_ = os.Remove(filepath.Join(r.lockPath, "group"))
					pgid = 0
				}
				if !sentPostGo {
					sentPostGo = true
					_, _ = io.WriteString(ctrlW, "go\n")
				}
			}
		}
	}

	_ = ctrlW.Close()
	waitErr := cmd.Wait()
	_ = statusR.Close()

	if postRC != 0 {
		if postRC < 0 {
			cmdRC := exitCodeFromWait(cmd.ProcessState, waitErr)
			if cmdRC > 0 {
				postRC = cmdRC
			} else {
				postRC = 1
			}
		}
		fmt.Fprintf(r.stderr, "with-lock: the post hook of %s failed\n", r.opts.Resource)
		r.markDirty(fmt.Sprintf("its post hook failed with status %d", postRC))
		if b, err := os.ReadFile(r.dirtyPath); err == nil {
			_, _ = r.stderr.Write(b)
		}
		return exitCode
	}

	_ = os.Remove(filepath.Join(r.lockPath, "post-owed"))
	_ = os.RemoveAll(r.lockPath)
	fmt.Fprintf(r.stderr, "with-lock: %s released\n", r.opts.Resource)
	return exitCode
}

func (r *runner) hookEnv() []string {
	base := os.Environ()
	out := make([]string, 0, len(base)+10)
	for _, kv := range base {
		if strings.HasPrefix(kv, "_WL_") {
			continue
		}
		out = append(out, kv)
	}
	rt := "0"
	if r.opts.RunTimeout > 0 {
		rt = "1"
	}
	return append(out,
		"_WL_ROOT="+r.absFactory,
		"_WL_LOCKS="+r.locksDir,
		"_WL_RES="+r.opts.Resource,
		"_WL_LOCK="+r.lockPath,
		"_WL_DIRTY="+r.dirtyPath,
		"_WL_PRE="+r.prePath,
		"_WL_POST="+r.postPath,
		"_WL_LOCK_STATE="+filepath.Join(r.lockPath, "state"),
		"_WL_RUN_TIMEOUT="+rt,
		"_WL_OTEL_NAMES="+strings.Join(round.OTelSettingNames(), " "),
	)
}

func signalCmdPID(pid int, sig os.Signal) {
	if pid <= 0 {
		return
	}
	if sig == syscall.SIGHUP {
		_ = syscall.Kill(pid, syscall.SIGHUP)
		return
	}
	_ = syscall.Kill(pid, syscall.SIGTERM)
}
