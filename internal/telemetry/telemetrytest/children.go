package telemetrytest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// A detached service or daemon has a session of its own and outlives its test.
// Children ends those of one round, and no other process. It takes numbers
// from pgrep only, for the private folder of the round, and before each signal
// it asks again and compares the command line of that one process: the program
// of the round, an operation that the test started, and the folder after
// --factory.

const (
	childGrace   = 20 * time.Second // clock-bound
	childMargin  = 30 * time.Second // clock-bound
	childInspect = 5 * time.Second  // clock-bound
	childDrain   = time.Second      // clock-bound
	childPoll    = 20 * time.Millisecond
	logTail      = 64 * 1024
)

// Reporter is the part of a test that Register needs.
type Reporter interface {
	Cleanup(func())
	Errorf(format string, args ...any)
	Failed() bool
	Logf(format string, args ...any)
}

// Children are the processes that one test starts for one round.
type Children struct {
	// Program is the program of the round, as the test starts it.
	Program string
	// Factory is the folder of the round, as the test passes it.
	Factory string
	// Connector is the fake hc of the fake Core, or "". It ends by itself
	// when its service has ended.
	Connector string

	// grace is one wait for a process to end, margin the time before the
	// deadline of a test that its teardown needs, and inspect one answer of
	// pgrep or ps.
	grace, margin, inspect time.Duration
	pgrepPath              string
	psPath                 string
	// Seams of the test of this file.
	pgrep func(ctx context.Context, pattern string) ([]int, error)
	ps    func(ctx context.Context, pid int) (string, error)

	// turn lets one teardown at a time run. mu guards the rest, and is never
	// held while a teardown waits.
	turn   chan struct{}
	mu     sync.Mutex
	closed bool
	starts []*startedCommand
}

type startedCommand struct {
	cmd  *exec.Cmd
	done chan struct{}
}

// NewChildren describes the children that a test is going to start.
func NewChildren(program, factory, connector string) *Children {
	c := &Children{
		Program: program, Factory: factory, Connector: connector,
		grace: childGrace, margin: childMargin, inspect: childInspect,
		pgrepPath: "pgrep", psPath: "ps", turn: make(chan struct{}, 1),
	}
	c.pgrep, c.ps = c.runPgrep, c.runPs
	return c
}

// limit bounds one teardown as a whole, its waits and its inspections: the
// margin less a sixth, which is left to reap and to report.
func (c *Children) limit() time.Duration { return c.margin - c.margin/6 }

// close refuses every later start.
func (c *Children) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
}

// Register ends the children when the test ends, on every way out, and before
// a deadline of the test. Call it before the first start, and after the folder
// of the round was made with t.TempDir, so that it runs before the folder goes.
// A test whose deadline leaves no time for a teardown starts nothing: it fails
// here, and Start refuses.
func (c *Children) Register(t Reporter) {
	var watch *time.Timer
	refused := ""
	if deadline, ok := t.(interface{ Deadline() (time.Time, bool) }); ok {
		if at, has := deadline.Deadline(); has {
			if left := time.Until(at) - c.margin; left > 0 {
				watch = time.AfterFunc(left, func() { _ = c.End() })
			} else {
				c.close()
				refused = fmt.Sprintf("teardown of %s: the test ends in %s and its processes need %s to be ended safely: nothing is started",
					c.Factory, time.Until(at).Round(time.Second), c.margin)
			}
		}
	}
	t.Cleanup(func() {
		if watch != nil {
			watch.Stop()
		}
		if err := c.End(); err != nil {
			t.Errorf("%v", err)
		}
		if t.Failed() {
			c.WriteLogs(t)
		}
	})
	if refused == "" {
		return
	}
	if fatal, ok := t.(interface{ Fatalf(string, ...any) }); ok {
		fatal.Fatalf("%s", refused)
		return
	}
	t.Errorf("%s", refused)
}

// Start starts a command of the test whose end the test does not wait for
// right away. End ends it by its handle. The channel is closed when it has
// ended; cmd.ProcessState then says how. After End nothing starts.
func (c *Children) Start(cmd *exec.Cmd) (<-chan struct{}, error) {
	// The lock is held over the start: a teardown either finds the command or
	// has refused it.
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, errors.New("the processes of this round are being ended: nothing more is started")
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	started := &startedCommand{cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(started.done)
	}()
	c.starts = append(c.starts, started)
	return started.done, nil
}

// WriteLogs writes the last part of the logs of the service and of the daemon
// into the output of the test.
func (c *Children) WriteLogs(t Reporter) {
	for _, name := range []string{"state/serve.log", "state/telemetry/daemon.log"} {
		text, err := tail(filepath.Join(c.Factory, name), logTail)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Logf("%s: %v", name, err)
			continue
		}
		t.Logf("%s:\n%s", name, text)
	}
}

func tail(path string, limit int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() > limit {
		if _, err := file.Seek(-limit, io.SeekEnd); err != nil {
			return "", err
		}
	}
	text, err := io.ReadAll(io.LimitReader(file, limit))
	return string(text), err
}

// End ends the start commands that still run, then the services and daemons of
// the round, and waits for the connector. It reports what it could not end.
// The whole of it, also the wait for a teardown that runs, has one limit.
// When that is over it signals nothing more and says so.
func (c *Children) End() error {
	ctx, cancel := context.WithTimeout(context.Background(), c.limit())
	defer cancel()
	c.close()
	select {
	case c.turn <- struct{}{}:
		defer func() { <-c.turn }()
	case <-ctx.Done():
		return fmt.Errorf("teardown of %s: another teardown is not over within the limit", c.Factory)
	}
	c.mu.Lock()
	starts := c.starts
	c.starts = nil
	c.mu.Unlock()
	var failures []error

	for _, started := range starts {
		select {
		case <-started.done:
			continue
		default:
		}
		_ = started.cmd.Process.Kill()
		select {
		case <-started.done:
			continue
		case <-time.After(c.grace):
		case <-ctx.Done():
		}
		failures = append(failures, fmt.Errorf("the start command %d did not end", started.cmd.Process.Pid))
	}

	folders := spellings(c.Factory)
	round := target{
		pattern:    "(" + alternatives(folders) + ")($| |/)",
		programs:   spellings(c.Program),
		operations: []string{"serve", "telemetry daemon"},
		folders:    folders,
	}
	if err := c.end(ctx, round); err != nil {
		failures = append(failures, err)
	}

	if c.Connector != "" {
		programs := spellings(c.Connector)
		connector := target{
			pattern:    "(" + alternatives(programs) + ") connect($| )",
			programs:   programs,
			operations: []string{"connect"},
		}
		left, err := c.await(ctx, connector.pattern, nil)
		switch {
		case err != nil:
			failures = append(failures, err)
		case len(left) > 0:
			failures = append(failures, fmt.Errorf("the connector %s did not end with its service", c.Connector))
			if err := c.end(ctx, connector); err != nil {
				failures = append(failures, err)
			}
		}
	}
	if err := errors.Join(failures...); err != nil {
		return fmt.Errorf("teardown of %s: %w", c.Factory, err)
	}
	return nil
}

type target struct {
	pattern    string
	programs   []string
	operations []string
	folders    []string
}

// agrees compares a command line, each part as a whole word.
func (t target) agrees(command string) bool {
	var runs []string
	for _, program := range t.programs {
		for _, operation := range t.operations {
			runs = append(runs, regexp.QuoteMeta(program+" "+operation))
		}
	}
	if !regexp.MustCompile("(^| )(" + strings.Join(runs, "|") + ")($| )").MatchString(command) {
		return false
	}
	if t.folders == nil {
		return true
	}
	return regexp.MustCompile(" --factory[ =](" + alternatives(t.folders) + ")($| )").MatchString(command)
}

// spellings returns a path as it was passed and as resolved.
func spellings(path string) []string {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		parent, parentErr := filepath.EvalSymlinks(filepath.Dir(path))
		if parentErr != nil {
			return []string{path}
		}
		resolved = filepath.Join(parent, filepath.Base(path))
	}
	if resolved == path {
		return []string{path}
	}
	return []string{path, resolved}
}

func alternatives(paths []string) string {
	quoted := make([]string, len(paths))
	for i, path := range paths {
		quoted[i] = regexp.QuoteMeta(path)
	}
	return strings.Join(quoted, "|")
}

// end interrupts the processes that agree with the target, kills those that
// stay, and waits until pgrep names none with the folder of the target.
func (c *Children) end(ctx context.Context, t target) error {
	for _, signal := range []syscall.Signal{syscall.SIGINT, syscall.SIGKILL} {
		pids, err := c.pgrep(ctx, t.pattern)
		if err != nil {
			return err
		}
		var signalled []int
		for _, pid := range pids {
			command, err := c.ps(ctx, pid)
			if err != nil {
				return err
			}
			again, err := c.pgrep(ctx, t.pattern)
			if err != nil {
				return err
			}
			if !slices.Contains(again, pid) {
				continue // it has ended meanwhile
			}
			if command == "" {
				return fmt.Errorf("ps gave no answer for process %d, which pgrep still names", pid)
			}
			if !t.agrees(command) {
				continue
			}
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("the limit of the teardown is over before process %d was signalled: %w", pid, err)
			}
			if err := syscall.Kill(pid, signal); err != nil && !errors.Is(err, syscall.ESRCH) {
				return fmt.Errorf("signal process %d: %w", pid, err)
			}
			signalled = append(signalled, pid)
		}
		if len(signalled) == 0 {
			break
		}
		left, err := c.await(ctx, t.pattern, signalled)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil && len(left) > 0 {
			return fmt.Errorf("the limit of the teardown is over and processes %v still run: %w", left, err)
		}
	}
	left, err := c.await(ctx, t.pattern, nil)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		return fmt.Errorf("still running after the limit: processes %v", left)
	}
	return nil
}

// await waits, with a limit, until pgrep names none of the processes in only,
// or none at all when only is nil, and returns those that are left.
func (c *Children) await(ctx context.Context, pattern string, only []int) ([]int, error) {
	limit := time.After(c.grace)
	for {
		pids, err := c.pgrep(ctx, pattern)
		if err != nil {
			return nil, err
		}
		if only != nil {
			pids = slices.DeleteFunc(pids, func(pid int) bool { return !slices.Contains(only, pid) })
		}
		if len(pids) == 0 {
			return nil, nil
		}
		select {
		case <-limit:
			return pids, nil
		case <-ctx.Done():
			return pids, nil
		case <-time.After(childPoll):
		}
	}
}

// answer runs one inspection, with a limit of its own inside that of the
// teardown. A program that leaves its output to another one is not waited for.
func (c *Children) answer(ctx context.Context, path string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.inspect)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = childDrain
	out, err := cmd.Output()
	if late := ctx.Err(); late != nil {
		return nil, fmt.Errorf("%s did not answer in time: %w", filepath.Base(path), late)
	}
	return out, err
}

func (c *Children) runPgrep(ctx context.Context, pattern string) ([]int, error) {
	out, err := c.answer(ctx, c.pgrepPath, "-f", pattern)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return nil, nil // no process matches
	}
	if err != nil {
		return nil, fmt.Errorf("pgrep cannot answer: %w", err)
	}
	var pids []int
	for _, field := range strings.Fields(string(out)) {
		pid, err := strconv.Atoi(field)
		if err != nil || pid <= 1 {
			return nil, errors.New("pgrep gave an answer that is not a list of processes")
		}
		pids = append(pids, pid)
	}
	return pids, nil
}

// runPs returns the command line of one process, or "" when ps names none.
func (c *Children) runPs(ctx context.Context, pid int) (string, error) {
	out, err := c.answer(ctx, c.psPath, "-ww", "-o", "command=", "-p", strconv.Itoa(pid))
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("ps cannot answer: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
