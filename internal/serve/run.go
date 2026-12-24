package serve

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/notify"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

const (
	defaultInterval       = 5 * time.Second
	defaultSampleInterval = 60 * time.Second
	defaultStall          = 45 * time.Minute
	defaultQuestionAge    = 30 * time.Minute
	defaultMergeAge       = 30 * time.Minute
	defaultLogInterval    = 200 * time.Millisecond
)

// Config configures one factory serve run.
type Config struct {
	Factory        string
	Interval       time.Duration // <= 0: 5s
	SampleInterval time.Duration // <= 0: 60s
	Stall          time.Duration // <= 0: 45m
	QuestionAge    time.Duration // <= 0: 30m
	MergeAge       time.Duration // <= 0: 30m
	LogInterval    time.Duration // <= 0: 200ms

}

// Deps holds injectable seams for testing serve.Run deterministically.
type Deps struct {
	Now          func() time.Time
	After        func(time.Duration) <-chan time.Time
	LookupEnv    func(string) (string, bool)
	Zone         *time.Location
	Herdr        herdr.Client
	Desktop      notify.DesktopNotifier
	Notify       func(title, body string)
	Stdout       io.Writer
	Stderr       io.Writer
	Signals      <-chan os.Signal
	RunTelemetry func(ctx context.Context, factoryDir string, opts lifecycle.LoopOptions) error
	OnReady      func()
	OnLoop       func()

	// Start is the last step of this start, as the command configures it. A
	// caller without it starts with no start lock and no stored choice.
	Start *round.LastStep
	// Child is set in the child of serve --detach, which has Parent as the
	// process ID of its parent and records no success.
	Child  bool
	Parent int
	// Settings, when set, is asked before each export pass, and Pause gets the
	// line of each pause and resume.
	Settings func() (telemetry.Settings, error)
	Pause    func(line string)
}

func loadWatchState(stateDir string, stderr io.Writer) *WatchState {
	raw, err := os.ReadFile(filepath.Join(stateDir, watchStateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return NewWatchState()
	}
	if err != nil {
		fmt.Fprintf(stderr, "factory serve: warning: cannot read state/%s: %v\n", watchStateFile, err)
		return NewWatchState()
	}
	w, err := ReadWatchState(raw)
	if err != nil {
		fmt.Fprintf(stderr, "factory serve: warning: invalid state/%s: %v\n", watchStateFile, err)
		return NewWatchState()
	}
	return w
}

func persistWatchState(w *WatchState, stateDir string, stderr io.Writer) {
	data, err := MarshalWatchState(w)
	if err != nil {
		fmt.Fprintf(stderr, "factory serve: warning: cannot marshal state/%s: %v\n", watchStateFile, err)
		return
	}
	if err := WriteAtomic(stateDir, watchStateFile, data); err != nil {
		fmt.Fprintf(stderr, "factory serve: warning: cannot write state/%s: %v\n", watchStateFile, err)
	}
}

// Run executes the foreground factory serve loop until ctx is canceled or a
// SIGTERM/SIGINT signal is received.
func Run(ctx context.Context, cfg Config, deps Deps) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if cfg.Interval <= 0 {
		cfg.Interval = defaultInterval
	}
	if cfg.SampleInterval <= 0 {
		cfg.SampleInterval = defaultSampleInterval
	}
	if cfg.Stall <= 0 {
		cfg.Stall = defaultStall
	}
	if cfg.QuestionAge <= 0 {
		cfg.QuestionAge = defaultQuestionAge
	}
	if cfg.MergeAge <= 0 {
		cfg.MergeAge = defaultMergeAge
	}
	if cfg.LogInterval <= 0 {
		cfg.LogInterval = defaultLogInterval
	}
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	afterFn := deps.After
	if afterFn == nil {
		afterFn = time.After
	}
	lookupEnv := deps.LookupEnv
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}
	zone := deps.Zone
	if zone == nil {
		zone = view.MachineZone()
	}
	stdout := deps.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	stderr := deps.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	notifyFn := deps.Notify
	if notifyFn == nil {
		notifyFn = func(title, body string) {
			_ = notify.Send(notify.Options{
				Factory: cfg.Factory,
				Title:   title,
				Body:    body,
				Stderr:  stderr,
				Now:     nowFn,
				Zone:    zone,
				After:   afterFn,
				Desktop: deps.Desktop,
			})
		}
	}

	// Arm OS signals BEFORE acquiring state/serve.lock or printing stdout (R1.AC4).
	signals := deps.Signals
	if signals == nil {
		own := make(chan os.Signal, 1)
		signal.Notify(own, syscall.SIGTERM, syscall.SIGINT)
		defer signal.Stop(own)
		signals = own
	}

	stateDir := filepath.Join(cfg.Factory, "state")
	telStateDir := filepath.Join(stateDir, "telemetry")
	telOpts := telemetry.Options{
		LookupEnv: lookupEnv,
		Now:       nowFn,
		Zone:      zone,
	}
	settings := telemetry.ReadSettings(cfg.Factory, telOpts)
	telEnabled := telemetry.DisabledReason(settings) == ""

	lock, err := startService(ctx, cfg.Factory, deps, afterFn, telEnabled)
	if err != nil {
		return err
	}
	defer lock.Release()
	// A start that does not come to be ready takes out what it stored.
	ready := false
	if step := deps.Start; step != nil {
		defer step.Close()
		if step.EarlierUnknown() {
			fmt.Fprintln(stderr, "factory serve: warning: "+earlierUnknown)
		}
		defer func() {
			if !ready && !deps.Child {
				_ = step.TakeOut(context.WithoutCancel(ctx))
			}
		}()
	}

	watch := loadWatchState(stateDir, stderr)

	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	sigDone := make(chan struct{})
	sigWatcherDone := make(chan struct{})
	go func() {
		defer close(sigWatcherDone)
		for {
			select {
			case sig, ok := <-signals:
				if !ok {
					return
				}
				if sig != nil {
					cancelRun()
					return
				}
			case <-sigDone:
				return
			case <-runCtx.Done():
				return
			}
		}
	}()
	defer func() {
		close(sigDone)
		<-sigWatcherDone
	}()

	live := &teamWatch{ctx: runCtx, dir: cfg.Factory, client: herdr.Default(deps.Herdr), now: nowFn, after: afterFn, stderr: stderr,
		state: watch, save: func() { persistWatchState(watch, stateDir, stderr) },
		suspended: make(map[string]bool), warned: make(map[string]bool)}
	defer live.close()

	// succeeded is closed when a start in the foreground has recorded its
	// success, or has said why it cannot.
	succeeded := make(chan struct{})
	var telDone chan error
	if telEnabled {
		runTel := deps.RunTelemetry
		waitForDaemonPID := runTel == nil
		if runTel == nil {
			runTel = lifecycle.RunLoop
		}
		sampleOpts := lifecycle.LiveSampleOptions{
			LookupEnv: lookupEnv,
			Now:       nowFn,
			After:     afterFn,
			Zone:      zone,
		}
		sampleOpts.Snapshot = live.snapshot
		loopOpts := lifecycle.LoopOptions{
			Interval:       cfg.Interval,
			SampleInterval: cfg.SampleInterval,
			Now:            nowFn,
			After:          afterFn,
			Zone:           zone,
			TelemetryOpts:  telOpts,
			SampleOpts:     sampleOpts,
			Settings:       deps.Settings,
			Pause:          deps.Pause,
		}
		if deps.Child && deps.Settings != nil {
			loopOpts.Settings = afterParent(runCtx, cfg.Factory, nowFn, afterFn, deps.Settings)
		}
		if deps.Start != nil && !deps.Child {
			// Until then the choice of this start is tentative: no export pass
			// is made before, and none at all when the start fails.
			loopOpts.BeforeExport = func(ctx context.Context) bool {
				select {
				case <-succeeded:
					return true
				case <-ctx.Done():
					return false
				}
			}
		}

		startTel := func() chan error {
			ch := make(chan error, 1)
			go func() {
				ch <- runTel(runCtx, cfg.Factory, loopOpts)
			}()
			return ch
		}

		telDone = startTel()
		if waitForDaemonPID {
			me := os.Getpid()
			const maxStartRetries = 5
			retries := 0
			ticker := time.NewTicker(time.Millisecond)
			defer ticker.Stop()

		waitDaemon:
			for telemetry.ReadPID(telStateDir) != me {
				select {
				case <-runCtx.Done():
					if telDone != nil {
						<-telDone
						telDone = nil
					}
					persistWatchState(watch, stateDir, stderr)
					return nil
				case err := <-telDone:
					telDone = nil
					if errors.Is(err, lifecycle.ErrDaemonAlreadyRunning) {
						if retries < maxStartRetries {
							retries++
							backoff := time.NewTimer(5 * time.Millisecond)
							select {
							case <-runCtx.Done():
								backoff.Stop()
								persistWatchState(watch, stateDir, stderr)
								return nil
							case <-backoff.C:
							}
							telDone = startTel()
							continue waitDaemon
						}
						return &DaemonRunningError{PID: telemetry.ReadPID(telStateDir)}
					}
					if err != nil {
						fmt.Fprintf(stderr, "factory serve: warning: telemetry loop stopped: %v\n", err)
					}
					break waitDaemon
				case <-ticker.C:
				}
			}
		}
	}

	if step := deps.Start; step != nil {
		if !deps.Child {
			err := step.Succeed()
			var overtaken *round.Overtaken
			switch {
			case errors.As(err, &overtaken):
				cancelRun()
				if telDone != nil {
					<-telDone
				}
				return overtakenAgain(err)
			case err != nil:
				fmt.Fprintf(stderr, "factory serve: warning: %v\n", err)
			}
		}
		ready = true
		step.Release()
		close(succeeded)
	}

	_, _ = fmt.Fprintf(stdout, "serve: running (pid %d)\n", os.Getpid())
	if deps.OnReady != nil {
		deps.OnReady()
	}

	thresholds := WatchThresholds{
		Stall:       cfg.Stall,
		QuestionAge: cfg.QuestionAge,
		MergeAge:    cfg.MergeAge,
	}
	var daemonRefusal error
	logReader := eventlog.Poller{Dir: cfg.Factory}
	defer logReader.Close()
	var logFault bool
	var resumed int64
	var openMerges []OpenMerge

loop:
	for {
		if runCtx.Err() != nil {
			break loop
		}

		// Limit the burst so even a continuously readable connector cannot
		// starve the board, telemetry shutdown or signal handling.
	drain:
		for i := 0; i < 32 && runCtx.Err() == nil; i++ {
			select {
			case update, ok := <-live.updates():
				live.take(update, ok)
			default:
				break drain
			}
		}

		snap, changed, readErr := logReader.Poll(false)
		if readErr != nil && !logFault {
			fmt.Fprintf(stderr, "factory serve: warning: cannot read board/events.jsonl: %v\n", readErr)
		}
		logFault = readErr != nil
		live.reconcile()

		var nextDue time.Time
		if !logFault {
			state := snap.State
			if changed {
				resumed = LastResumeSeq(snap.Events)
				openMerges = OpenMerges(snap.Events, state)
			}
			now := nowFn()
			watch.Log(state, resumed, now)
			var due []Alert
			due, nextDue = watch.Due(state, openMerges, thresholds, now)
			if len(due) > 0 {
				for _, a := range due {
					if runCtx.Err() != nil {
						break loop
					}
					if a.Kind == AlertStall && !live.stillDue(a) {
						continue
					}
					title, body := AlertMessage(a, zone)
					notifyFn(title, body)
					watch.MarkNotified(a)
				}
				persistWatchState(watch, stateDir, stderr)
				_, nextDue = watch.Due(state, openMerges, thresholds, nowFn())
			}
		}

		if deps.OnLoop != nil {
			deps.OnLoop()
		}

		waitDur := cfg.LogInterval
		if !nextDue.IsZero() {
			rem := nextDue.Sub(nowFn())
			if rem < 0 {
				rem = 0
			}
			if rem < waitDur {
				waitDur = rem
			}
		}
		timerCh := afterFn(waitDur)

		select {
		case <-runCtx.Done():
			break loop
		case err := <-telDone:
			telDone = nil
			if errors.Is(err, lifecycle.ErrDaemonAlreadyRunning) {
				daemonRefusal = &DaemonRunningError{PID: telemetry.ReadPID(telStateDir)}
				cancelRun()
				break loop
			}
			if err != nil {
				fmt.Fprintf(stderr, "factory serve: warning: telemetry loop stopped: %v\n", err)
			}
		case update, ok := <-live.updates():
			live.take(update, ok)
		case <-timerCh:
		}
	}

	cancelRun()
	if telDone != nil {
		err := <-telDone
		telDone = nil
		if daemonRefusal == nil && errors.Is(err, lifecycle.ErrDaemonAlreadyRunning) {
			daemonRefusal = &DaemonRunningError{PID: telemetry.ReadPID(telStateDir)}
		}
	}
	if daemonRefusal != nil {
		return daemonRefusal
	}
	persistWatchState(watch, stateDir, stderr)
	return nil
}
