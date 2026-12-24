package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

const (
	daemonLockFile        = "daemon.lock"
	daemonPIDFile         = "daemon.pid"
	daemonLogFile         = "daemon.log"
	defaultExportInterval = 5 * time.Second
	defaultSampleInterval = 60 * time.Second
	defaultStartTimeout   = 10 * time.Second // clock-bound
	defaultStopGrace      = 5 * time.Second
	defaultPollInterval   = 50 * time.Millisecond
)

// ErrDaemonAlreadyRunning is returned by TryLockDaemon and RunLoop when another
// process already holds state/telemetry/daemon.lock.
var ErrDaemonAlreadyRunning = errors.New("telemetry daemon already running")

// LoopOptions configures the reusable export-and-sample daemon loop shared by
// `factory telemetry daemon` and `factory serve`.
type LoopOptions struct {
	Interval       time.Duration                        // <= 0: 5s
	SampleInterval time.Duration                        // <= 0: 60s
	Now            func() time.Time                     // nil: time.Now
	After          func(time.Duration) <-chan time.Time // nil: time.After
	Zone           *time.Location                       // nil: view.MachineZone()
	Log            io.Writer                            // nil: open state/telemetry/daemon.log
	Export         func(ctx context.Context) error      // nil: telemetry.ExportPass(ctx, factoryDir, false, telOpts)
	Sample         func(ctx context.Context) error      // nil: RunSample(ctx, factoryDir, sampleOpts)
	TelemetryOpts  telemetry.Options
	SampleOpts     LiveSampleOptions
	OnTick         func() // optional hook invoked at the end of each loop iteration
	// Settings, when set, is asked before each export. On a refusal, or with
	// telemetry off, the loop does not export and logs the cause once.
	Settings func() (telemetry.Settings, error)
	// Pause, when set, gets the line of each pause and resume in place of the
	// log of the daemon. The service writes them into its own log.
	Pause func(line string)
	// BeforeExport, when set, is called once, before the first export pass. The
	// loop ends without a pass when it returns false.
	BeforeExport func(ctx context.Context) bool
}

// StartOptions configures StartDaemon.
type StartOptions struct {
	Interval       time.Duration                        // <= 0: 5s
	SampleInterval time.Duration                        // <= 0: 60s
	Executable     string                               // "": os.Executable()
	StartTimeout   time.Duration                        // <= 0: 10s
	PollInterval   time.Duration                        // <= 0: 50ms
	Now            func() time.Time                     // nil: time.Now
	After          func(time.Duration) <-chan time.Time // nil: time.After
	TelemetryOpts  telemetry.Options
}

// StopOptions configures StopDaemon.
type StopOptions struct {
	Grace         time.Duration                        // <= 0: 5s (added to TimeoutMS)
	KillGrace     time.Duration                        // <= 0: 5s (wait after SIGKILL)
	PollInterval  time.Duration                        // <= 0: 50ms
	Now           func() time.Time                     // nil: time.Now
	After         func(time.Duration) <-chan time.Time // nil: time.After
	TelemetryOpts telemetry.Options
}

func wrapDaemonStateErr(err error) error {
	if err == nil || errors.Is(err, ErrDaemonAlreadyRunning) || errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return fmt.Errorf("cannot write state/telemetry: %s", errno.Error())
	}
	return errors.New("cannot write state/telemetry: error")
}

// TryLockDaemon attempts a non-blocking exclusive flock on state/telemetry/daemon.lock.
// When create is false and the file does not exist, it returns fs.ErrNotExist without
// creating any file or directory. When another holder owns the lock, it returns
// ErrDaemonAlreadyRunning.
func TryLockDaemon(stateDir string, create bool) (*os.File, error) {
	flags := os.O_RDONLY
	if create {
		if err := telemetry.EnsureState(stateDir); err != nil {
			return nil, err
		}
		flags = os.O_RDWR | os.O_CREATE
	}
	f, err := os.OpenFile(filepath.Join(stateDir, daemonLockFile), flags, 0o644)
	if err != nil {
		if !create && errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, wrapDaemonStateErr(err)
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
				return nil, ErrDaemonAlreadyRunning
			}
			return nil, wrapDaemonStateErr(err)
		}
		return f, nil
	}
}

// WritePID atomically writes pid to state/telemetry/daemon.pid.
func WritePID(stateDir string, pid int) error {
	return telemetry.WriteWhole(stateDir, daemonPIDFile, []byte(fmt.Sprintf("%d\n", pid)))
}

// RemovePID deletes state/telemetry/daemon.pid. When onlyPID > 0, it deletes the
// file only if its recorded PID still equals onlyPID.
func RemovePID(stateDir string, onlyPID int) {
	if onlyPID > 0 && telemetry.ReadPID(stateDir) != onlyPID {
		return
	}
	_ = os.Remove(filepath.Join(stateDir, daemonPIDFile))
}

// RunLoop acquires daemon.lock, writes daemon.pid, and runs the periodic live
// sample and telemetry export loop until ctx is canceled. On cancellation it
// allows an in-flight export pass up to TimeoutMS + 2s to finish cleanly without
// emitting final trace roots, then removes daemon.pid and releases daemon.lock.
func RunLoop(ctx context.Context, factoryDir string, opts LoopOptions) error {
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
	zone := opts.Zone
	if zone == nil {
		zone = view.MachineZone()
	}
	interval := opts.Interval
	if interval <= 0 {
		interval = defaultExportInterval
	}
	sampleInterval := opts.SampleInterval
	if sampleInterval <= 0 {
		sampleInterval = defaultSampleInterval
	}

	telOpts := opts.TelemetryOpts
	if telOpts.Now == nil {
		telOpts.Now = nowFn
	}
	if telOpts.Zone == nil {
		telOpts.Zone = zone
	}

	settings := telemetry.ReadSettings(factoryDir, telOpts)
	if opts.Export == nil && opts.Sample == nil && telemetry.DisabledReason(settings) != "" {
		return nil
	}

	cfg := telemetry.NewConfig(factoryDir, settings, telOpts)
	stateDir := filepath.Join(cfg.Factory, "state", "telemetry")

	lockFile, err := TryLockDaemon(stateDir, true)
	if err != nil {
		return err
	}
	me := os.Getpid()
	if err := WritePID(stateDir, me); err != nil {
		releaseFlock(lockFile)
		return err
	}
	defer func() {
		RemovePID(stateDir, me)
		releaseFlock(lockFile)
	}()

	logW := opts.Log
	var openedLog *os.File
	if logW == nil {
		f, err := os.OpenFile(filepath.Join(stateDir, daemonLogFile), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
		if err != nil {
			return wrapDaemonStateErr(err)
		}
		openedLog = f
		logW = f
		defer func() { _ = openedLog.Close() }()
	}

	logLine := func(msg string) {
		ts := nowFn().In(zone).Format("2006-01-02 15:04:05")
		_, _ = fmt.Fprintf(logW, "%s %s\n", ts, cfg.Cleaner.Basic(msg))
	}

	sampleFn := opts.Sample
	if sampleFn == nil {
		sOpts := opts.SampleOpts
		if sOpts.LookupEnv == nil {
			sOpts.LookupEnv = telOpts.LookupEnv
		}
		if sOpts.Now == nil {
			sOpts.Now = nowFn
		}
		if sOpts.After == nil {
			sOpts.After = afterFn
		}
		if sOpts.Zone == nil {
			sOpts.Zone = zone
		}
		sampleFn = func(sctx context.Context) error {
			_, _, err := RunSample(sctx, cfg.Factory, sOpts)
			return err
		}
	}
	// passOpts carries the settings that the rule allowed for this pass.
	passOpts := telOpts
	exportFn := opts.Export
	if exportFn == nil {
		exportFn = func(ectx context.Context) error {
			return telemetry.ExportPass(ectx, cfg.Factory, false, passOpts)
		}
	}

	pauseLine := logLine
	if opts.Pause != nil {
		pauseLine = func(msg string) { opts.Pause(cfg.Cleaner.Basic(msg)) }
	}
	paused := ""
	// mayExport asks Settings and logs when the export pauses or resumes.
	mayExport := func() bool {
		if opts.Settings == nil {
			return true
		}
		allowed, refusal := opts.Settings()
		cause := telemetry.DisabledReason(allowed)
		if refusal != nil {
			cause = refusal.Error()
		}
		if cause != "" {
			if cause != paused {
				pauseLine("export paused: " + cause)
				paused = cause
			}
			return false
		}
		if paused != "" {
			pauseLine("export resumed")
			paused = ""
		}
		passOpts.Resolved = &allowed
		return true
	}

	shutdownGrace := time.Duration(cfg.TimeoutMS)*time.Millisecond + 2*time.Second
	runExport := func() error {
		exportCtx, cancelExport := context.WithCancel(context.WithoutCancel(ctx))
		done := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case <-done:
				return
			case <-ctx.Done():
				select {
				case <-done:
					return
				case <-afterFn(shutdownGrace):
					cancelExport()
				}
			}
		}()
		err := exportFn(exportCtx)
		close(done)
		cancelExport()
		wg.Wait()
		return err
	}

	var lastSampleOK, lastExportOK *bool
	nextSample := nowFn()

	for {
		if ctx.Err() != nil {
			return nil
		}
		if !nowFn().Before(nextSample) {
			began := nowFn()
			err := sampleFn(ctx)
			if ctx.Err() != nil {
				return nil
			}
			ok := err == nil
			if lastSampleOK == nil || *lastSampleOK != ok {
				if ok {
					logLine("sample ok")
				} else {
					logLine("sample failed: " + err.Error())
				}
				v := ok
				lastSampleOK = &v
			}
			nextSample = began.Add(sampleInterval)
		}

		if before := opts.BeforeExport; before != nil {
			opts.BeforeExport = nil
			if !before(ctx) {
				return nil
			}
		}

		if mayExport() {
			err := runExport()
			ok := err == nil
			if lastExportOK == nil || *lastExportOK != ok {
				if ok {
					logLine("export ok")
				} else {
					logLine("export failed: " + err.Error())
				}
				v := ok
				lastExportOK = &v
			}
		}

		if opts.OnTick != nil {
			opts.OnTick()
		}
		if ctx.Err() != nil {
			return nil
		}

		wait := nextSample.Sub(nowFn())
		if wait < 0 {
			wait = 0
		}
		if interval < wait {
			wait = interval
		}
		select {
		case <-ctx.Done():
			return nil
		case <-afterFn(wait):
		}
	}
}

func formatPIDOrUnknown(stateDir string) string {
	if pid := telemetry.ReadPID(stateDir); pid > 0 {
		return strconv.Itoa(pid)
	}
	return "unknown"
}

// StartDaemon starts a detached background `telemetry daemon --foreground` process
// if telemetry is enabled and no daemon currently holds state/telemetry/daemon.lock.
func StartDaemon(ctx context.Context, factoryDir string, opts StartOptions) (string, error) {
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
	interval := opts.Interval
	if interval <= 0 {
		interval = defaultExportInterval
	}
	sampleInterval := opts.SampleInterval
	if sampleInterval <= 0 {
		sampleInterval = defaultSampleInterval
	}
	startTimeout := opts.StartTimeout
	if startTimeout <= 0 {
		startTimeout = defaultStartTimeout
	}
	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = defaultPollInterval
	}

	settings := telemetry.ReadSettings(factoryDir, opts.TelemetryOpts)
	if telemetry.DisabledReason(settings) != "" {
		return "", nil
	}

	cfg := telemetry.NewConfig(factoryDir, settings, opts.TelemetryOpts)
	stateDir := filepath.Join(cfg.Factory, "state", "telemetry")

	probeLk, err := TryLockDaemon(stateDir, true)
	if errors.Is(err, ErrDaemonAlreadyRunning) {
		return fmt.Sprintf("telemetry: a daemon runs (pid %s)\n", formatPIDOrUnknown(stateDir)), nil
	}
	if err != nil {
		return "", err
	}
	releaseFlock(probeLk)

	logFile, err := os.OpenFile(filepath.Join(stateDir, daemonLogFile), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return "", wrapDaemonStateErr(err)
	}

	exe := opts.Executable
	if exe == "" {
		exe, err = os.Executable()
		if err != nil {
			_ = logFile.Close()
			return "", errors.New("daemon did not start (see state/telemetry/daemon.log)")
		}
	}

	args := []string{
		"telemetry", "daemon", "--foreground",
		"--interval", strconv.FormatFloat(interval.Seconds(), 'g', -1, 64),
		"--sample-interval", strconv.FormatFloat(sampleInterval.Seconds(), 'g', -1, 64),
		"--factory", cfg.Factory,
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdin = nil
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return "", errors.New("daemon did not start (see state/telemetry/daemon.log)")
	}
	_ = logFile.Close()
	childPID := cmd.Process.Pid

	deadline := nowFn().Add(startTimeout)
	reaped := false
	for {
		if telemetry.ReadPID(stateDir) == childPID && telemetry.ProbeDaemon(stateDir) {
			_ = cmd.Process.Release()
			return fmt.Sprintf("telemetry: daemon started (pid %d)\n", childPID), nil
		}
		var ws syscall.WaitStatus
		wpid, werr := syscall.Wait4(childPID, &ws, syscall.WNOHANG, nil)
		if wpid == childPID {
			reaped = true
			if ws.Exited() && ws.ExitStatus() == 0 && telemetry.ProbeDaemon(stateDir) {
				return fmt.Sprintf("telemetry: a daemon runs (pid %s)\n", formatPIDOrUnknown(stateDir)), nil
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
			break
		case <-afterFn(pollInterval):
		}
		if ctx.Err() != nil {
			break
		}
	}

	if !reaped {
		_ = syscall.Kill(childPID, syscall.SIGTERM)
		reapDeadline := nowFn().Add(2 * time.Second)
		for nowFn().Before(reapDeadline) {
			var ws syscall.WaitStatus
			wpid, _ := syscall.Wait4(childPID, &ws, syscall.WNOHANG, nil)
			if wpid == childPID {
				reaped = true
				break
			}
			<-afterFn(pollInterval)
		}
		if !reaped {
			_ = syscall.Kill(childPID, syscall.SIGKILL)
			var ws syscall.WaitStatus
			_, _ = syscall.Wait4(childPID, &ws, 0, nil)
		}
	}
	return "", errors.New("daemon did not start (see state/telemetry/daemon.log)")
}

func signalPID(pid int, sig syscall.Signal) {
	err := syscall.Kill(pid, sig)
	if err != nil && !errors.Is(err, syscall.ESRCH) {
		_ = err
	}
}

func waitForDaemonUnlock(ctx context.Context, stateDir string, limit, poll time.Duration, nowFn func() time.Time, afterFn func(time.Duration) <-chan time.Time) (*os.File, bool) {
	deadline := nowFn().Add(limit)
	for {
		lk, err := TryLockDaemon(stateDir, false)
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

// StopDaemon stops a running daemon holding state/telemetry/daemon.lock by sending
// SIGTERM, waiting up to TimeoutMS + Grace, escalating to SIGKILL + KillGrace if
// still held, and returning an error without removing daemon.pid if the lock
// remains held after KillGrace.
func StopDaemon(ctx context.Context, factoryDir string, opts StopOptions) (string, error) {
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
	stateDir := filepath.Join(absDir, "state", "telemetry")

	probeLk, err := TryLockDaemon(stateDir, false)
	if errors.Is(err, fs.ErrNotExist) {
		RemovePID(stateDir, 0)
		return "telemetry: no daemon runs\n", nil
	}
	if err == nil {
		RemovePID(stateDir, 0)
		releaseFlock(probeLk)
		return "telemetry: no daemon runs\n", nil
	}
	if !errors.Is(err, ErrDaemonAlreadyRunning) {
		return "", err
	}

	pid := telemetry.ReadPID(stateDir)
	if pid <= 0 {
		return "", errors.New("a daemon holds state/telemetry/daemon.lock but its pid is unknown")
	}

	settings := telemetry.ReadSettings(factoryDir, opts.TelemetryOpts)
	cfg := telemetry.NewConfig(factoryDir, settings, opts.TelemetryOpts)
	termWait := time.Duration(cfg.TimeoutMS)*time.Millisecond + grace

	signalPID(pid, syscall.SIGTERM)
	lk, unlocked := waitForDaemonUnlock(ctx, stateDir, termWait, pollInterval, nowFn, afterFn)
	if !unlocked {
		signalPID(pid, syscall.SIGKILL)
		lk, unlocked = waitForDaemonUnlock(ctx, stateDir, killGrace, pollInterval, nowFn, afterFn)
	}
	if !unlocked {
		return "", fmt.Errorf("daemon (pid %d) did not stop", pid)
	}
	RemovePID(stateDir, 0)
	releaseFlock(lk)
	return fmt.Sprintf("telemetry: daemon stopped (pid %d)\n", pid), nil
}
