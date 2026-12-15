package serve

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"sync"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/notify"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

const (
	defaultInterval         = 5 * time.Second
	defaultSampleInterval   = 60 * time.Second
	defaultStall            = 45 * time.Minute
	defaultQuestionAge      = 30 * time.Minute
	defaultMergeAge         = 30 * time.Minute
	defaultLogInterval      = 200 * time.Millisecond
	defaultAgentWaitTimeout = 24 * time.Hour
	defaultStartupGrace     = 3 * time.Minute
	defaultStartupRetryBase = 250 * time.Millisecond
	defaultStartupRetryMax  = 5 * time.Second
)

// Config configures one factory serve run.
type Config struct {
	Factory          string
	Interval         time.Duration // <= 0: 5s
	SampleInterval   time.Duration // <= 0: 60s
	Stall            time.Duration // <= 0: 45m
	QuestionAge      time.Duration // <= 0: 30m
	MergeAge         time.Duration // <= 0: 30m
	LogInterval      time.Duration // <= 0: 200ms
	AgentWaitTimeout time.Duration // <= 0: 24h
	StartupGrace     time.Duration // <= 0: 3m
	StartupRetryBase time.Duration // <= 0: 250ms
	StartupRetryMax  time.Duration // <= 0: 5s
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
}

type agentAnswer struct {
	name    string
	pane    string
	gen     uint64
	initial bool
	agent   herdr.Agent
	err     error
	at      time.Time
}

type agentRunner struct {
	pane   string
	gen    uint64
	cancel context.CancelFunc
	done   chan struct{}
}

type startupRetry struct {
	pane     string
	deadline time.Time
	nextAt   time.Time
	backoff  time.Duration
}

func notInstalled(err error) bool {
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist)
}

func untilExcluding(st string) []string {
	all := []string{"idle", "working", "blocked", "done", "unknown"}
	out := make([]string, 0, len(all))
	for _, s := range all {
		if s != st {
			out = append(out, s)
		}
	}
	return out
}

func watchAgent(
	ctx context.Context,
	client herdr.Client,
	name, pane string,
	gen uint64,
	waitTimeout time.Duration,
	nowFn func() time.Time,
	answers chan<- agentAnswer,
) {
	send := func(ans agentAnswer) bool {
		select {
		case answers <- ans:
			return true
		case <-ctx.Done():
			return false
		}
	}

	agent, err := client.AgentGet(ctx, name)
	if ctx.Err() != nil {
		return
	}
	if !send(agentAnswer{
		name:    name,
		pane:    pane,
		gen:     gen,
		initial: true,
		agent:   agent,
		err:     err,
		at:      nowFn(),
	}) {
		return
	}
	if err != nil || agent.PaneID != pane {
		return
	}

	last := agent.Status
	for {
		next, err := client.AgentWait(ctx, name, untilExcluding(last), waitTimeout)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, herdr.ErrTimeout) {
			continue
		}
		if err != nil && !errors.Is(err, herdr.ErrNotFound) && !notInstalled(err) {
			got, getErr := client.AgentGet(ctx, name)
			if ctx.Err() != nil {
				return
			}
			if errors.Is(getErr, herdr.ErrNotFound) {
				err = getErr
			} else if getErr == nil && got.PaneID != pane {
				next, err = got, nil
			}
		}
		if !send(agentAnswer{
			name:    name,
			pane:    pane,
			gen:     gen,
			initial: false,
			agent:   next,
			err:     err,
			at:      nowFn(),
		}) {
			return
		}
		if err != nil || next.PaneID != pane {
			return
		}
		last = next.Status
	}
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
	if cfg.AgentWaitTimeout <= 0 {
		cfg.AgentWaitTimeout = defaultAgentWaitTimeout
	}
	if cfg.StartupGrace <= 0 {
		cfg.StartupGrace = defaultStartupGrace
	}
	if cfg.StartupRetryBase <= 0 {
		cfg.StartupRetryBase = defaultStartupRetryBase
	}
	if cfg.StartupRetryMax <= 0 {
		cfg.StartupRetryMax = defaultStartupRetryMax
	}
	if cfg.StartupRetryMax < cfg.StartupRetryBase {
		cfg.StartupRetryMax = cfg.StartupRetryBase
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
	herdrClient := deps.Herdr
	if herdrClient == nil {
		path, _ := exec.LookPath("herdr")
		herdrClient = herdr.CLI{Path: path}
	}
	notifyFn := deps.Notify
	if notifyFn == nil {
		notifyFn = func(title, body string) {
			_ = notify.Send(notify.Options{
				Factory: cfg.Factory,
				Title:   title,
				Body:    body,
				Stdout:  io.Discard,
				Stderr:  stderr,
				Now:     nowFn,
				Zone:    zone,
				After:   afterFn,
				Herdr:   herdrClient,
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

	lock, err := AcquireLock(cfg.Factory)
	if err != nil {
		return err
	}
	defer lock.Release()

	stateDir := filepath.Join(cfg.Factory, "state")
	telStateDir := filepath.Join(stateDir, "telemetry")
	telOpts := telemetry.Options{
		LookupEnv: lookupEnv,
		Now:       nowFn,
		Zone:      zone,
	}
	settings := telemetry.ReadSettings(cfg.Factory, telOpts)
	telEnabled := telemetry.DisabledReason(settings) == ""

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
		if deps.Herdr != nil {
			sampleOpts.StatusOpts = &status.Options{Herdr: deps.Herdr}
		}
		loopOpts := lifecycle.LoopOptions{
			Interval:       cfg.Interval,
			SampleInterval: cfg.SampleInterval,
			Now:            nowFn,
			After:          afterFn,
			Zone:           zone,
			TelemetryOpts:  telOpts,
			SampleOpts:     sampleOpts,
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

	_, _ = fmt.Fprintf(stdout, "serve: running (pid %d)\n", os.Getpid())
	if deps.OnReady != nil {
		deps.OnReady()
	}

	thresholds := WatchThresholds{
		Stall:       cfg.Stall,
		QuestionAge: cfg.QuestionAge,
		MergeAge:    cfg.MergeAge,
	}
	answers := make(chan agentAnswer)
	runners := make(map[string]*agentRunner)
	pendingStartup := make(map[string]*startupRetry)
	agentStopped := make(map[string]string)
	herdrDisabled := false
	var (
		calls         sync.WaitGroup
		nextGen       uint64
		daemonRefusal error
	)

	stopRunner := func(name string) {
		r, ok := runners[name]
		if !ok {
			return
		}
		r.cancel()
		<-r.done
		delete(runners, name)
	}

	handleAnswer := func(ans agentAnswer) {
		r, ok := runners[ans.name]
		if !ok || r.gen != ans.gen {
			return
		}
		switch {
		case notInstalled(ans.err):
			if !herdrDisabled {
				herdrDisabled = true
				fmt.Fprintf(stderr, "factory serve: warning: herdr not available: %v\n", ans.err)
				for n := range runners {
					stopRunner(n)
				}
				clear(pendingStartup)
				for n := range watch.Agents {
					watch.Lose(n)
				}
			}
		case errors.Is(ans.err, herdr.ErrNotFound):
			stopRunner(ans.name)
			if ans.initial {
				ps := pendingStartup[ans.name]
				if ps == nil || ps.pane != ans.pane {
					ps = &startupRetry{
						pane:     ans.pane,
						deadline: ans.at.Add(cfg.StartupGrace),
						backoff:  cfg.StartupRetryBase,
					}
					pendingStartup[ans.name] = ps
				} else {
					ps.backoff *= 2
					if ps.backoff > cfg.StartupRetryMax {
						ps.backoff = cfg.StartupRetryMax
					}
				}
				if !ans.at.Before(ps.deadline) {
					delete(pendingStartup, ans.name)
					agentStopped[ans.name] = ans.pane
					watch.Observe(Obs{Agent: ans.name, Status: "gone"}, false, ans.at)
					persistWatchState(watch, stateDir, stderr)
				} else {
					nextAt := ans.at.Add(ps.backoff)
					if nextAt.After(ps.deadline) {
						nextAt = ps.deadline
					}
					ps.nextAt = nextAt
				}
			} else {
				delete(pendingStartup, ans.name)
				agentStopped[ans.name] = ans.pane
				watch.Observe(Obs{Agent: ans.name, Status: "gone"}, true, ans.at)
				persistWatchState(watch, stateDir, stderr)
			}
		case ans.err != nil:
			fmt.Fprintf(stderr, "factory serve: warning: herdr failed for %s: %v\n", ans.name, ans.err)
			stopRunner(ans.name)
			delete(pendingStartup, ans.name)
			agentStopped[ans.name] = ans.pane
			watch.Lose(ans.name)
		case ans.agent.PaneID != ans.pane:
			stopRunner(ans.name)
			delete(pendingStartup, ans.name)
			agentStopped[ans.name] = ans.pane
			watch.Observe(Obs{Agent: ans.name, Status: "gone"}, !ans.initial, ans.at)
			persistWatchState(watch, stateDir, stderr)
		default:
			delete(pendingStartup, ans.name)
			watch.Observe(Obs{
				Agent:  ans.name,
				Status: ans.agent.Status,
				Change: ans.agent.Change,
			}, !ans.initial, ans.at)
		}
	}

	logReader := &eventlog.Log{Dir: cfg.Factory}
	folder := &round.Folder{Dir: cfg.Factory}
	var (
		logInfo   os.FileInfo
		logLoaded bool
		logFault  bool
		events    []board.Event
		state     *board.State
	)

	pollLog := func() {
		logPath := filepath.Join(cfg.Factory, "board", "events.jsonl")
		info, statErr := os.Stat(logPath)
		exists := statErr == nil
		if !logFault && logLoaded {
			if !exists && logInfo == nil {
				return
			}
			if exists && logInfo != nil && info.Size() == logInfo.Size() && info.ModTime().Equal(logInfo.ModTime()) {
				return
			}
		}
		evs, _, readErr := logReader.Read()
		if readErr != nil {
			if !logFault {
				fmt.Fprintf(stderr, "factory serve: warning: cannot read board/events.jsonl: %v\n", readErr)
				logFault = true
			}
			return
		}
		st, foldErr := board.Fold(evs)
		if foldErr != nil {
			if !logFault {
				fmt.Fprintf(stderr, "factory serve: warning: cannot fold board/events.jsonl: %v\n", foldErr)
				logFault = true
			}
			return
		}
		events = evs
		state = st
		if exists {
			logInfo = info
		} else {
			logInfo = nil
		}
		logLoaded = true
		logFault = false
	}

	reconcilePanes := func() bool {
		panes, err := folder.Panes()
		if err != nil {
			return false
		}
		stateDirty := false
		for name, r := range runners {
			newPane, exists := panes[name]
			if !exists || newPane != r.pane {
				stopRunner(name)
				watch.Lose(name)
				if exists && newPane != r.pane {
					if a := watch.Agents[name]; a != nil && a.Spell != nil {
						a.Spell = nil
						stateDirty = true
					}
				}
			}
		}
		for name, ps := range pendingStartup {
			newPane, exists := panes[name]
			if !exists || newPane != ps.pane {
				delete(pendingStartup, name)
				if exists && newPane != ps.pane {
					if a := watch.Agents[name]; a != nil && a.Spell != nil {
						a.Spell = nil
						stateDirty = true
					}
				}
			}
		}
		for name, stoppedPane := range agentStopped {
			newPane, exists := panes[name]
			if !exists || newPane != stoppedPane {
				delete(agentStopped, name)
				if exists && newPane != stoppedPane {
					if a := watch.Agents[name]; a != nil && a.Spell != nil {
						a.Spell = nil
						stateDirty = true
					}
				}
			}
		}
		for name, a := range watch.Agents {
			if _, exists := panes[name]; !exists {
				a.seen = false
				if a.Spell != nil {
					a.Spell = nil
					stateDirty = true
				}
			}
		}
		if !herdrDisabled {
			names := make([]string, 0, len(panes))
			for name := range panes {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				pane := panes[name]
				if _, running := runners[name]; running {
					continue
				}
				if _, stopped := agentStopped[name]; stopped {
					continue
				}
				if ps, waiting := pendingStartup[name]; waiting {
					now := nowFn()
					if !now.Before(ps.deadline) {
						delete(pendingStartup, name)
						agentStopped[name] = pane
						watch.Observe(Obs{Agent: name, Status: "gone"}, false, now)
						stateDirty = true
						continue
					}
					if now.Before(ps.nextAt) {
						continue
					}
				}
				nextGen++
				gen := nextGen
				agentCtx, agentCancel := context.WithCancel(runCtx)
				done := make(chan struct{})
				runners[name] = &agentRunner{
					pane:   pane,
					gen:    gen,
					cancel: agentCancel,
					done:   done,
				}
				calls.Add(1)
				go func(agentName, agentPane string, g uint64, aCtx context.Context, aCancel context.CancelFunc, doneCh chan struct{}) {
					defer calls.Done()
					defer close(doneCh)
					defer aCancel()
					watchAgent(aCtx, herdrClient, agentName, agentPane, g, cfg.AgentWaitTimeout, nowFn, answers)
				}(name, pane, gen, agentCtx, agentCancel, done)
			}
		}
		if stateDirty {
			persistWatchState(watch, stateDir, stderr)
		}
		return true
	}

loop:
	for {
		if runCtx.Err() != nil {
			break loop
		}

		// Drain any pending Herdr answers before evaluating due alerts.
	drain:
		for {
			select {
			case ans := <-answers:
				handleAnswer(ans)
			default:
				break drain
			}
		}

		pollLog()
		panesOK := reconcilePanes()

		var nextDue time.Time
		if !logFault && state != nil {
			now := nowFn()
			watch.Log(state, LastResumeSeq(events), now)
			openMerges := OpenMerges(events, state)
			var due []Alert
			due, nextDue = watch.Due(state, openMerges, thresholds, now)
			if len(due) > 0 {
				for _, a := range due {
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
		if panesOK {
			now := nowFn()
			for name, ps := range pendingStartup {
				if _, running := runners[name]; running {
					continue
				}
				rem := ps.nextAt.Sub(now)
				if rem < 0 {
					rem = 0
				}
				if rem < waitDur {
					waitDur = rem
				}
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
		case ans := <-answers:
			handleAnswer(ans)
		case <-timerCh:
		}
	}

	cancelRun()
	calls.Wait()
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
