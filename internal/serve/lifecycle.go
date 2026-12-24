package serve

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

const (
	serveLogFile        = "serve.log"
	defaultStartTimeout = 10 * time.Second
	defaultReapGrace    = 2 * time.Second
	defaultStopGrace    = 5 * time.Second
	defaultPollInterval = 25 * time.Millisecond
)

// StartOptions configures StartDetached.
type StartOptions struct {
	Config       Config
	Now          func() time.Time                     // nil: time.Now
	After        func(time.Duration) <-chan time.Time // nil: time.After
	LookupEnv    func(string) (string, bool)          // nil: os.LookupEnv
	Executable   string                               // empty: os.Executable()
	StartTimeout time.Duration                        // <= 0: 10s
	ReapGrace    time.Duration                        // <= 0: 2s
	PollInterval time.Duration                        // <= 0: 25ms

	// Start is the last step of this start, as the command configures it, and
	// Warn gets its warnings. A caller without Start starts with no start lock
	// and no stored choice.
	Start *round.LastStep
	Warn  func(line string)
}

// StopOptions configures Stop.
type StopOptions struct {
	Now          func() time.Time                     // nil: time.Now
	After        func(time.Duration) <-chan time.Time // nil: time.After
	LookupEnv    func(string) (string, bool)          // nil: os.LookupEnv
	Grace        time.Duration                        // <= 0: 5s (added to OTEL_EXPORTER_OTLP_TIMEOUT)
	KillGrace    time.Duration                        // <= 0: 5s
	PollInterval time.Duration                        // <= 0: 25ms
	signal       func(int, syscall.Signal)            // nil: signalPID; set by tests
}

func formatServePIDOrUnknown(stateDir string) string {
	if pid := ReadServePID(stateDir); pid > 0 {
		return strconv.Itoa(pid)
	}
	return "unknown"
}

func buildDetachedArgs(absFactory string, cfg Config) []string {
	args := []string{"serve", "--factory", absFactory}
	if cfg.Interval > 0 {
		args = append(args, "--interval", strconv.FormatFloat(cfg.Interval.Seconds(), 'g', -1, 64))
	}
	if cfg.SampleInterval > 0 {
		args = append(args, "--sample-interval", strconv.FormatFloat(cfg.SampleInterval.Seconds(), 'g', -1, 64))
	}
	if cfg.Stall >= time.Minute {
		args = append(args, "--stall", strconv.FormatInt(int64(cfg.Stall/time.Minute), 10))
	}
	if cfg.QuestionAge >= time.Minute {
		args = append(args, "--question-age", strconv.FormatInt(int64(cfg.QuestionAge/time.Minute), 10))
	}
	if cfg.MergeAge >= time.Minute {
		args = append(args, "--merge-age", strconv.FormatInt(int64(cfg.MergeAge/time.Minute), 10))
	}
	return args
}

func stripEnvVar(environ []string, name string) []string {
	prefix := name + "="
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		if strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// StartDetached starts a detached foreground `factory serve` process in its own
// session (`Setsid`), redirecting stdout/stderr to state/serve.log, and waits
// until the child holds state/serve.lock (and state/telemetry/daemon.lock when
// telemetry is enabled). If another instance already holds state/serve.lock,
// it returns an idempotent "serve: already running" line with nil error.
func StartDetached(ctx context.Context, opts StartOptions) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	afterFn := opts.After
	if afterFn == nil {
		afterFn = time.After
	}
	startTimeout := opts.StartTimeout
	if startTimeout <= 0 {
		startTimeout = defaultStartTimeout
	}
	reapGrace := opts.ReapGrace
	if reapGrace <= 0 {
		reapGrace = defaultReapGrace
	}
	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = defaultPollInterval
	}

	absFactory, err := filepath.Abs(opts.Config.Factory)
	if err != nil {
		absFactory = filepath.Clean(opts.Config.Factory)
	}
	stateDir := filepath.Join(absFactory, "state")
	info, err := os.Stat(stateDir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s has no folder state/", opts.Config.Factory)
	}

	step := opts.Start
	warn := func(line string) {
		if opts.Warn != nil {
			opts.Warn(line)
		}
	}
	if step == nil {
		probeLk, err := tryLockServe(stateDir, false)
		if errors.Is(err, ErrServeAlreadyRunning) {
			return fmt.Sprintf("serve: already running (pid %s)\n", formatServePIDOrUnknown(stateDir)), nil
		}
		if err == nil {
			releaseFlock(probeLk)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}

	telOpts := telemetry.Options{
		LookupEnv: opts.LookupEnv,
		Now:       nowFn,
	}
	settings := telemetry.ReadSettings(absFactory, telOpts)
	telEnabled := telemetry.DisabledReason(settings) == ""
	telStateDir := filepath.Join(stateDir, "telemetry")

	var logFile *os.File
	defer func() {
		if logFile != nil {
			_ = logFile.Close()
		}
	}()
	exe := opts.Executable
	// prepare finds what can still refuse before a process is made.
	prepare := func() (err error) {
		if logFile == nil {
			logFile, err = os.OpenFile(filepath.Join(stateDir, serveLogFile), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
			if err != nil {
				return err
			}
		}
		if exe == "" {
			exe, err = os.Executable()
		}
		if err == nil {
			_, err = exec.LookPath(exe)
		}
		if err != nil {
			return errors.New("did not start (see state/serve.log)")
		}
		return nil
	}

	// record records the success of a start whose service is ready.
	record := func() error {
		if step == nil {
			return nil
		}
		err := step.Succeed()
		var overtaken *round.Overtaken
		if errors.As(err, &overtaken) {
			return overtakenAgain(err)
		}
		if err != nil {
			warn(err.Error())
		}
		return nil
	}
	// alreadyRunning answers for a service that the start found. It succeeds
	// when that service is ready, and otherwise leaves its choice tentative.
	alreadyRunning := func() (string, error) {
		line := fmt.Sprintf("serve: already running (pid %s)\n", formatServePIDOrUnknown(stateDir))
		pid := ReadServePID(stateDir)
		if step == nil || pid <= 0 || !ProbeServe(stateDir) || telEnabled && !(telemetry.ReadPID(telStateDir) == pid && telemetry.ProbeDaemon(telStateDir)) {
			return line, nil
		}
		if err := record(); err != nil {
			return "", err
		}
		return line, nil
	}

	if step == nil {
		if telEnabled && telemetry.ProbeDaemon(telStateDir) {
			return "", &DaemonRunningError{PID: telemetry.ReadPID(telStateDir)}
		}
		if err := prepare(); err != nil {
			return "", err
		}
	} else {
		found := false
		step.Service = true
		step.Refusals = func(ctx context.Context) error {
			if found = step.ServiceRuns(); found {
				return nil
			}
			if telEnabled {
				daemon, err := step.DaemonNow(ctx)
				if err != nil {
					return err
				}
				if daemon {
					// A service that got ready at this moment holds the lock of
					// the daemon too.
					if found, err = step.ServiceNow(ctx); err != nil || found {
						return err
					}
					return &DaemonRunningError{PID: telemetry.ReadPID(telStateDir)}
				}
			}
			return prepare()
		}
		if err := step.Take(ctx); err != nil {
			return "", err
		}
		defer step.Close()
		if step.EarlierUnknown() {
			warn(earlierUnknown)
		}
		if found {
			return alreadyRunning()
		}
	}
	// fail takes out what a start that fails has stored, once its child is gone.
	fail := func(err error) (string, error) {
		if step == nil {
			return "", err
		}
		if lost := step.Lost(); lost != nil {
			err = overtakenAgain(lost)
		}
		if out := step.TakeOut(context.WithoutCancel(ctx)); out != nil {
			warn("the choice of this start stays restricted: " + out.Error())
		}
		return "", err
	}

	args := buildDetachedArgs(absFactory, opts.Config)
	cmd := exec.Command(exe, args...)
	cmd.Stdin = nil
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	// The CLI verified the caller before detaching. The service is not
	// that worker; keep only the selection (HC_SOCKET/HC_SESSION) intact.
	cmd.Env = os.Environ()
	for _, key := range []string{"HC_TERMINAL_ID", "HC_TERMINAL_SOCKET", "FACTORY_LAUNCH_ID"} {
		cmd.Env = stripEnvVar(cmd.Env, key)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if step != nil {
		cmd.ExtraFiles = []*os.File{step.LockFile()}
	}

	if err := cmd.Start(); err != nil {
		return fail(errors.New("did not start (see state/serve.log)"))
	}
	childPID := cmd.Process.Pid

	deadline := nowFn().Add(startTimeout)
	reaped := false
	// stopChild ends the child that this start made, and no other process.
	stopChild := func() {
		if !reaped {
			_ = syscall.Kill(-childPID, syscall.SIGTERM)
			reapDeadline := nowFn().Add(reapGrace)
			for nowFn().Before(reapDeadline) {
				var ws syscall.WaitStatus
				wpid, werr := syscall.Wait4(childPID, &ws, syscall.WNOHANG, nil)
				if wpid == childPID || (werr != nil && !errors.Is(werr, syscall.EINTR)) {
					reaped = true
					break
				}
				<-afterFn(pollInterval)
			}
			if !reaped {
				_ = syscall.Kill(-childPID, syscall.SIGKILL)
				for {
					var ws syscall.WaitStatus
					_, werr := syscall.Wait4(childPID, &ws, 0, nil)
					if !errors.Is(werr, syscall.EINTR) {
						break
					}
				}
			}
		}

		RemoveServePID(stateDir, childPID)
	}
	for {
		serveReady := ReadServePID(stateDir) == childPID && ProbeServe(stateDir)
		telReady := !telEnabled || (telemetry.ReadPID(telStateDir) == childPID && telemetry.ProbeDaemon(telStateDir))
		if serveReady && telReady {
			if err := record(); err != nil {
				stopChild()
				return fail(err)
			}
			_ = cmd.Process.Release()
			return fmt.Sprintf("serve: started (pid %d)\n", childPID), nil
		}

		var ws syscall.WaitStatus
		wpid, werr := syscall.Wait4(childPID, &ws, syscall.WNOHANG, nil)
		if wpid == childPID {
			reaped = true
			runs := ProbeServe(stateDir)
			if step != nil {
				// A look of another command holds the lock for a moment.
				runs, _ = step.ServiceNow(ctx)
			}
			if runs && (step == nil || step.Lost() == nil) {
				return alreadyRunning()
			}
			if telEnabled && telemetry.ProbeDaemon(telStateDir) {
				return fail(&DaemonRunningError{PID: telemetry.ReadPID(telStateDir)})
			}
			break
		}
		if werr != nil && !errors.Is(werr, syscall.EINTR) {
			break
		}
		if !nowFn().Before(deadline) {
			break
		}
		select {
		case <-ctx.Done():
		case <-afterFn(pollInterval):
		}
		if ctx.Err() != nil {
			break
		}
	}

	stopChild()
	return fail(errors.New("did not start (see state/serve.log)"))
}

func signalPID(pid int, sig syscall.Signal) {
	err := syscall.Kill(pid, sig)
	if err != nil && !errors.Is(err, syscall.ESRCH) {
		_ = err
	}
}

func waitForServeUnlock(ctx context.Context, stateDir string, limit, poll time.Duration, nowFn func() time.Time, afterFn func(time.Duration) <-chan time.Time) (*os.File, bool) {
	deadline := nowFn().Add(limit)
	for {
		lk, err := tryLockServe(stateDir, false)
		if err == nil {
			return lk, true
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil, true
		}
		if !nowFn().Before(deadline) {
			return nil, false
		}
		step := poll
		if rem := deadline.Sub(nowFn()); rem < step {
			step = rem
		}
		if step < 0 {
			step = 0
		}
		select {
		case <-ctx.Done():
			return nil, false
		case <-afterFn(step):
		}
	}
}

// Stop stops a running factory serve process holding state/serve.lock by sending
// SIGTERM, waiting up to OTEL_EXPORTER_OTLP_TIMEOUT + Grace, and escalating to
// SIGKILL + KillGrace if still held. When no process holds state/serve.lock, it
// removes any stale state/serve.pid without creating state/ or state/telemetry/
// and returns "serve: not running\n".
func Stop(ctx context.Context, factoryDir string, opts StopOptions) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	afterFn := opts.After
	if afterFn == nil {
		afterFn = time.After
	}
	grace := opts.Grace
	if grace <= 0 {
		grace = defaultStopGrace
	}
	killGrace := opts.KillGrace
	if killGrace <= 0 {
		killGrace = defaultStopGrace
	}
	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = defaultPollInterval
	}

	absDir, err := filepath.Abs(factoryDir)
	if err != nil {
		absDir = filepath.Clean(factoryDir)
	}
	stateDir := filepath.Join(absDir, "state")

	// A service takes the lock before it publishes its process ID, and a look
	// holds the lock for a moment. So a lock that is found taken with no ID is
	// tried and read again, as a start does at a lock that is taken. Only an ID
	// that was read after the lock was found taken is signalled.
	pid := 0
	for look := 1; ; look++ {
		probeLk, err := tryLockServe(stateDir, false)
		if errors.Is(err, fs.ErrNotExist) {
			RemoveServePID(stateDir, 0)
			return "serve: not running\n", nil
		}
		if err == nil {
			RemoveServePID(stateDir, 0)
			releaseFlock(probeLk)
			return "serve: not running\n", nil
		}
		if !errors.Is(err, ErrServeAlreadyRunning) {
			return "", err
		}
		if pid = ReadServePID(stateDir); pid > 0 {
			break
		}
		if look == ownLooks {
			return "", errors.New("factory serve holds state/serve.lock but its pid is unknown")
		}
		select {
		case <-ctx.Done():
		case <-afterFn(ownLook):
		}
	}

	send := opts.signal
	if send == nil {
		send = signalPID
	}
	telOpts := telemetry.Options{
		LookupEnv: opts.LookupEnv,
		Now:       nowFn,
	}
	settings := telemetry.ReadSettings(absDir, telOpts)
	cfg := telemetry.NewConfig(absDir, settings, telOpts)
	termWait := time.Duration(cfg.TimeoutMS)*time.Millisecond + grace

	send(pid, syscall.SIGTERM)
	lk, unlocked := waitForServeUnlock(ctx, stateDir, termWait, pollInterval, nowFn, afterFn)
	if !unlocked {
		send(pid, syscall.SIGKILL)
		lk, unlocked = waitForServeUnlock(ctx, stateDir, killGrace, pollInterval, nowFn, afterFn)
	}
	if !unlocked {
		return "", fmt.Errorf("serve (pid %d) did not stop", pid)
	}
	RemoveServePID(stateDir, 0)
	releaseFlock(lk)
	return fmt.Sprintf("serve: stopped (pid %d)\n", pid), nil
}
