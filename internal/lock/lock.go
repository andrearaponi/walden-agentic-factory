// Package lock implements exclusive-resource locking compatible with the
// on-disk protocol of scripts/with-lock.sh (0.5.0) and the OpenTelemetry
// spool records of script-event-hooks.
package lock

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/spool"
)

// Mode selects the action of Execute.
type Mode int

const (
	ModeRun Mode = iota
	ModeRecover
	ModeClear
)

// DirWatcher signals when any watched lock or queue directory changes.
type DirWatcher interface {
	Events() <-chan struct{}
	Close() error
}

// Options configures one Execute call. Optional seams default to OS/production
// implementations when zero or nil.
type Options struct {
	Factory    string
	Resource   string
	Mode       Mode
	Timeout    time.Duration // 0 = unlimited
	RunTimeout time.Duration // 0 = unlimited
	Poll       time.Duration // >= 1s, default 30s
	Command    []string      // verbatim argv for ModeRun

	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer

	// Optional seams (nil defaults to OS/production implementations).
	Now        func() time.Time
	After      func(time.Duration) <-chan time.Time
	Signals    <-chan os.Signal
	Notify     func(title, body string)
	Watch      func(dirs ...string) (DirWatcher, error)
	PID        int
	PIDAlive   func(int) bool
	PGIDAlive  func(int) bool
	Cwd        string
	PaneID     string // empty: read os.Getenv("HERDR_PANE_ID")
	BeforeEmit func() // test seam called after masking signals, before writing lock.run
}

type runner struct {
	opts        Options
	absFactory  string
	realFactory string
	locksDir    string
	lockPath    string
	dirtyPath   string
	queueDir    string
	minePath    string
	prePath     string
	postPath    string

	pid       int
	cwd       string
	paneID    string
	now       func() time.Time
	after     func(time.Duration) <-chan time.Time
	pidAlive  func(int) bool
	pgidAlive func(int) bool
	stdin     io.Reader
	stdout    io.Writer
	stderr    io.Writer

	sigCh          <-chan os.Signal
	ownSigCh       chan os.Signal
	ignoredSignals bool

	turn int

	// Telemetry state for run mode (used by telemetry.go).
	telOn       bool
	spanID      string
	t0          time.Time
	t1          time.Time
	acquired    bool
	worktree    string
	commitSHA   string
	contended   bool
	holderRoot  string
	holderHead  string
	holderPane  string
	timedOut    bool
	interrupted bool
	emitOnce    sync.Once
}

// Execute runs factory lock in the configured mode and returns the process exit code.
func Execute(opts Options) int {
	r := newRunner(opts)

	if err := os.MkdirAll(r.locksDir, 0o755); err != nil {
		fmt.Fprintf(r.stderr, "with-lock: cannot create lock directory %s: %v\n", r.locksDir, err)
		return 1
	}

	switch r.opts.Mode {
	case ModeClear:
		return r.runClear()
	case ModeRecover:
		return r.runRecover()
	default:
		return r.runMode()
	}
}

func newRunner(opts Options) *runner {
	absFactory, err := filepath.Abs(opts.Factory)
	if err != nil {
		absFactory = opts.Factory
	}
	realFactory, err := filepath.EvalSymlinks(absFactory)
	if err != nil {
		realFactory = absFactory
	}
	folder := &round.Folder{Dir: absFactory, RealDir: realFactory}
	locksDir := folder.LockDir()

	pid := opts.PID
	if pid <= 0 {
		pid = os.Getpid()
	}
	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	paneID := opts.PaneID
	if paneID == "" {
		paneID = os.Getenv("HERDR_PANE_ID")
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	afterFn := opts.After
	if afterFn == nil {
		afterFn = time.After
	}
	pidAlive := opts.PIDAlive
	if pidAlive == nil {
		pidAlive = round.ProcessAlive
	}
	pgidAlive := opts.PGIDAlive
	if pgidAlive == nil {
		pgidAlive = round.ProcessGroupAlive
	}
	if opts.Poll <= 0 {
		opts.Poll = 30 * time.Second
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = io.Discard
	}

	r := &runner{
		opts:        opts,
		absFactory:  absFactory,
		realFactory: realFactory,
		locksDir:    locksDir,
		lockPath:    filepath.Join(locksDir, opts.Resource+".lock"),
		dirtyPath:   filepath.Join(locksDir, opts.Resource+".dirty"),
		queueDir:    filepath.Join(locksDir, opts.Resource+".queue"),
		minePath:    filepath.Join(locksDir, fmt.Sprintf(".%s.queue.%d", opts.Resource, pid)),
		prePath:     filepath.Join(absFactory, "hooks", opts.Resource+".pre.sh"),
		postPath:    filepath.Join(absFactory, "hooks", opts.Resource+".post.sh"),
		pid:         pid,
		cwd:         cwd,
		paneID:      paneID,
		now:         nowFn,
		after:       afterFn,
		pidAlive:    pidAlive,
		pgidAlive:   pgidAlive,
		stdin:       opts.Stdin,
		stdout:      stdout,
		stderr:      stderr,
		telOn:       spool.TelemetryEnabled(absFactory),
	}
	return r
}

func (r *runner) setupSignals() {
	if r.opts.Signals != nil {
		r.sigCh = r.opts.Signals
		return
	}
	ch := make(chan os.Signal, 4)
	signal.Notify(ch, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
	r.ownSigCh = ch
	r.sigCh = ch
}

// ignoreSignals masks SIGHUP, SIGINT, and SIGTERM atomically when using real OS
// signals (never calling signal.Stop first, avoiding any SIG_DFL kill window).
func (r *runner) ignoreSignals() {
	if r.opts.Signals == nil {
		signal.Ignore(syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
		r.ignoredSignals = true
	}
}

func (r *runner) cleanupSignals() {
	if r.ownSigCh != nil {
		signal.Stop(r.ownSigCh)
		r.ownSigCh = nil
	}
	if r.ignoredSignals {
		// Go's signal.Reset alone does not undo signal.Ignore (SIG_IGN); re-registering
		// briefly before Reset restores SIG_DFL so subsequent child processes in the same
		// Go process (e.g. tests calling Execute repeatedly) do not inherit SIG_IGN.
		tmp := make(chan os.Signal, 1)
		signal.Notify(tmp, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
		signal.Reset(syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
		r.ignoredSignals = false
	}
}

func (r *runner) runMode() int {
	r.setupSignals()
	defer r.cleanupSignals()

	r.t0 = r.now()
	if r.telOn {
		r.spanID = spool.NewSpanID()
		if top, err := git.TopLevel(r.cwd); err == nil && top != "" {
			r.worktree = top
			if head, err := git.Head(r.cwd); err == nil {
				r.commitSHA = head
			}
		}
	}

	if code, acquired := r.acquire(); !acquired {
		r.queueLeave()
		r.emitRunSpan(code)
		return code
	}

	r.queueLeave()
	r.acquired = true
	r.t1 = r.now()
	r.writeJournal()

	code := r.executeHeld()
	r.emitRunSpan(code)
	return code
}

func (r *runner) writeJournal() {
	if r.telOn && r.paneID != "" {
		_ = os.WriteFile(filepath.Join(r.lockPath, "pane"), []byte(r.paneID+"\n"), 0o644)
	}
	ownerLine := fmt.Sprintf("%d %s %s %s\n", r.pid, r.utcNow(), r.cwd, strings.Join(r.opts.Command, " "))
	_ = os.WriteFile(filepath.Join(r.lockPath, "owner"), []byte(ownerLine), 0o644)
	_ = os.WriteFile(filepath.Join(r.lockPath, "root"), []byte(r.absFactory+"\n"), 0o644)
	_ = os.Mkdir(filepath.Join(r.lockPath, "state"), 0o755)

	if top, err := git.TopLevel(r.cwd); err == nil && top != "" {
		if head, err := git.Head(r.cwd); err == nil && head != "" {
			_ = os.WriteFile(filepath.Join(r.lockPath, "head"), []byte(top+"\n"+head+"\n"), 0o644)
			if r.telOn {
				r.worktree = top
				r.commitSHA = head
			}
		}
	}
}

func (r *runner) utcNow() string {
	return r.now().UTC().Format("2006-01-02T15:04:05Z")
}

func (r *runner) freeLock() {
	_ = os.Remove(filepath.Join(r.lockPath, "post-owed"))
	_ = os.Remove(r.dirtyPath)
	_ = os.RemoveAll(r.lockPath)
}

func (r *runner) readOwner() (owner string, pid int) {
	b, err := os.ReadFile(filepath.Join(r.lockPath, "owner"))
	if err != nil {
		return "", 0
	}
	owner = strings.TrimSpace(string(b))
	fields := strings.Fields(owner)
	if len(fields) == 0 {
		return owner, 0
	}
	p, err := strconv.Atoi(fields[0])
	if err != nil || p <= 0 {
		return owner, 0
	}
	return owner, p
}

func (r *runner) readGroup() int {
	b, err := os.ReadFile(filepath.Join(r.lockPath, "group"))
	if err != nil {
		return 0
	}
	raw := strings.TrimSpace(string(b))
	if raw == "" {
		return 0
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0
		}
	}
	g, err := strconv.Atoi(raw)
	if err != nil || g <= 0 {
		return 0
	}
	return g
}

func (r *runner) holderPIDRuns() bool {
	_, pid := r.readOwner()
	return pid > 0 && r.pidAlive(pid)
}

func (r *runner) groupRuns() bool {
	g := r.readGroup()
	return g > 0 && r.pgidAlive(g)
}

func (r *runner) holderRuns() bool {
	return r.holderPIDRuns() || r.groupRuns()
}

func readFirstLine(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	first, _, _ := strings.Cut(string(b), "\n")
	return strings.TrimSuffix(first, "\r")
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func regularFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
