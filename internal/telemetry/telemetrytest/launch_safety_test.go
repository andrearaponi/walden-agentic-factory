package telemetrytest

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	code := m.Run()
	RemoveProgram()
	os.Exit(code)
}

func TestLaunchSafetyInstall(t *testing.T) {
	program := BuildProgram(t)

	round := t.TempDir()
	bin := program.Install(t, round)
	if err := program.Check(bin); err != nil {
		t.Fatalf("the installed program is refused: %v", err)
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other")
	content, err := os.ReadFile(program.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, append(content, 'x'), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, path, reason string }{
		{"the test binary", self, "is the running test binary"},
		{"a missing file", filepath.Join(round, "missing"), "no such file"},
		{"another build", other, "is not the build just made"},
	} {
		if err := program.Check(c.path); err == nil || !strings.Contains(err.Error(), c.reason) {
			t.Errorf("%s: %v, want %q", c.name, err, c.reason)
		}
	}

	const yes = "- **Telemetry:** on, http://127.0.0.1:4318, metadata"
	for _, c := range []struct{ name, plan, want string }{
		{"no plan", "", "## Goal\n\n" + yes + "\n"},
		{"the line of the template", "## Goal\n- **Telemetry:** <off, or a collector>. They are written.\n", "## Goal\n" + yes + "\n"},
		{"a line that it wrote", "## Goal\n\n- **Telemetry:** on, http://127.0.0.1:1, full\n", "## Goal\n\n" + yes + "\n"},
		{"no line", "# R\n## Goal\n- x\n", "# R\n## Goal\n\n" + yes + "\n- x\n"},
	} {
		if got, err := planWithYes(c.plan, yes); err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	for _, plan := range []string{
		"## Goal\n- **Telemetry:** off\n",
		"## Goal\n" + yes + "\n" + yes + "\n",
	} {
		if got, err := planWithYes(plan, yes); err == nil {
			t.Errorf("another line: %q accepted as %q", plan, got)
		}
	}
	dir := t.TempDir()
	Yes(t, dir, "http://127.0.0.1:4318", "full")
	env, err := os.ReadFile(filepath.Join(dir, "factory.env"))
	if err != nil || string(env) != "OTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\nFACTORY_OTEL_CAPTURE=\"full\"\n" {
		t.Errorf("factory.env = %q, %v", env, err)
	}
}

// fakeTest is the part of a test that Register needs, for a set-up that fails.
type fakeTest struct {
	cleanups []func()
	errors   []string
	logs     []string
	failed   bool
	deadline time.Time
}

func (f *fakeTest) Cleanup(fn func()) { f.cleanups = append(f.cleanups, fn) }
func (f *fakeTest) Errorf(format string, args ...any) {
	f.failed = true
	f.errors = append(f.errors, fmt.Sprintf(format, args...))
}
func (f *fakeTest) Failed() bool { return f.failed }
func (f *fakeTest) Logf(format string, args ...any) {
	f.logs = append(f.logs, fmt.Sprintf(format, args...))
}
func (f *fakeTest) Deadline() (time.Time, bool) { return f.deadline, !f.deadline.IsZero() }
func (f *fakeTest) end() {
	for i := len(f.cleanups) - 1; i >= 0; i-- {
		f.cleanups[i]()
	}
}

// stoppingTest is a test that Register can stop, as a *testing.T.
type stoppingTest struct {
	*fakeTest
	fatal    []string
	cleanups int // registered when the test was stopped
}

func (f *stoppingTest) Fatalf(format string, args ...any) {
	f.failed, f.cleanups = true, len(f.fakeTest.cleanups)
	f.fatal = append(f.fatal, fmt.Sprintf(format, args...))
}

// waiting is one waiter process as the test sees it: it holds a pipe of the
// test open, and the end of the pipe is the end of the program.
type waiting struct {
	out   *os.File
	lines *bufio.Reader
	write *os.File
}

func newWaiting(t *testing.T) *waiting {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = read.Close(); _ = write.Close() })
	return &waiting{out: read, lines: bufio.NewReader(read), write: write}
}

func (p *waiting) ready(t *testing.T) {
	t.Helper()
	_ = p.write.Close()
	_ = p.out.SetReadDeadline(time.Now().Add(20 * time.Second)) // clock-bound
	if line, err := p.lines.ReadString('\n'); line != "ready\n" {
		t.Fatalf("the program did not get ready: %q, %v", line, err)
	}
}

// ended reports whether the program has ended, waiting a moment for the end of
// its pipe.
func (p *waiting) ended() bool {
	_ = p.out.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	_, err := p.lines.ReadByte()
	return errors.Is(err, io.EOF)
}

func TestLaunchSafetyTeardown(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	waiter := filepath.Join(root, "waiter")
	build := exec.Command("go", "build", "-o", waiter, "./testdata/waiter")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./testdata/waiter: %v\n%s", err, out)
	}

	folder := func(t *testing.T, name string) string {
		t.Helper()
		dir := filepath.Join(root, strings.ReplaceAll(t.Name(), "/", "-"), name)
		if err := os.MkdirAll(filepath.Join(dir, "state", "telemetry"), 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	// run starts a program in the foreground of the test, which ends it by its
	// handle when the case is over.
	run := func(t *testing.T, name string, args ...string) (*waiting, *exec.Cmd) {
		t.Helper()
		p := newWaiting(t)
		cmd := exec.Command(name, args...)
		cmd.ExtraFiles = []*os.File{p.write}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
		p.ready(t)
		return p, cmd
	}
	// detach starts a program as a detached service: a start command starts it
	// in a session of its own and ends.
	detach := func(t *testing.T, args ...string) *waiting {
		t.Helper()
		p := newWaiting(t)
		cmd := exec.Command(waiter, append([]string{"start"}, args...)...)
		cmd.ExtraFiles = []*os.File{p.write}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("start: %v\n%s", err, out)
		}
		p.ready(t)
		return p
	}
	children := func(dir string) *Children {
		c := NewChildren(waiter, dir, "")
		c.grace = 3 * time.Second // clock-bound
		return c
	}
	// setUp runs a set-up with the function registered, and checks that the
	// children are gone when the folder would be removed.
	setUp := func(t *testing.T, c *Children, fails bool, started ...**waiting) *fakeTest {
		t.Helper()
		ft := &fakeTest{failed: fails}
		ft.Cleanup(func() { // registered first, so it runs after the teardown
			for _, p := range started {
				if *p != nil && !(*p).ended() {
					t.Error("a child was still running when the folder would go")
				}
			}
		})
		c.Register(ft)
		return ft
	}
	serveArgs := func(dir string, more ...string) []string {
		return append([]string{"serve", "--factory", dir}, more...)
	}
	noError := func(t *testing.T, ft *fakeTest) {
		t.Helper()
		if len(ft.errors) > 0 {
			t.Errorf("errors: %v", ft.errors)
		}
	}

	t.Run("a set-up that fails before the start", func(t *testing.T) {
		ft := setUp(t, children(folder(t, "round")), true)
		ft.end()
		noError(t, ft)
	})

	t.Run("after the start and at a barrier, with a service and a daemon", func(t *testing.T) {
		dir := folder(t, "round")
		var service, daemon *waiting
		c := children(dir)
		ft := setUp(t, c, true, &service, &daemon)
		service = detach(t, serveArgs(dir)...)
		daemon = detach(t, "telemetry", "daemon", "--foreground", "--factory", dir)
		if err := os.WriteFile(filepath.Join(dir, "state", "serve.log"), []byte("serve-log-line\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "state", "telemetry", "daemon.log"), []byte("daemon-log-line\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		ft.end()
		noError(t, ft)
		if logs := strings.Join(ft.logs, ""); !strings.Contains(logs, "serve-log-line") || !strings.Contains(logs, "daemon-log-line") {
			t.Errorf("after a failure the logs are not in the output: %q", logs)
		}
	})

	t.Run("a test that passes shows no log", func(t *testing.T) {
		dir := folder(t, "round")
		var service *waiting
		ft := setUp(t, children(dir), false, &service)
		service = detach(t, serveArgs(dir)...) // it never publishes
		if err := os.WriteFile(filepath.Join(dir, "state", "serve.log"), []byte("serve-log-line\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		ft.end()
		noError(t, ft)
		if len(ft.logs) > 0 {
			t.Errorf("logs without a failure: %q", ft.logs)
		}
	})

	for _, stay := range []bool{false, true} {
		t.Run(fmt.Sprintf("a child whose start was killed or still runs, %v", stay), func(t *testing.T) {
			dir := folder(t, "round")
			c := children(dir)
			var service *waiting
			ft := setUp(t, c, true, &service)
			p := newWaiting(t)
			cmd := exec.Command(waiter, append([]string{"start", "--stay"}, serveArgs(dir)...)...)
			cmd.ExtraFiles = []*os.File{p.write}
			done, err := c.Start(cmd)
			if err != nil {
				t.Fatal(err)
			}
			p.ready(t)
			service = p
			if !stay {
				_ = cmd.Process.Kill()
				<-done
			}
			ft.end()
			noError(t, ft)
			select {
			case <-done:
			default:
				t.Error("the start command still runs")
			}
		})
	}

	t.Run("a child that ignores the interrupt", func(t *testing.T) {
		dir := folder(t, "round")
		var service *waiting
		ft := setUp(t, children(dir), false, &service)
		service = detach(t, serveArgs(dir, "--ignore-interrupt")...)
		ft.end()
		noError(t, ft)
	})

	t.Run("a child that ends between pgrep and ps", func(t *testing.T) {
		dir := folder(t, "round")
		c := children(dir)
		var service *waiting
		ft := setUp(t, c, false, &service)
		p, cmd := run(t, waiter, serveArgs(dir)...)
		service = p
		c.ps = func(ctx context.Context, pid int) (string, error) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return c.runPs(ctx, pid)
		}
		ft.end()
		noError(t, ft)
	})

	t.Run("a folder behind a link", func(t *testing.T) {
		dir := folder(t, "round")
		link := filepath.Join(filepath.Dir(dir), "link")
		if err := os.Symlink(dir, link); err != nil {
			t.Fatal(err)
		}
		var passed, resolved *waiting
		ft := setUp(t, children(link), false, &passed, &resolved)
		passed = detach(t, serveArgs(link)...)
		resolved = detach(t, "telemetry", "daemon", "--foreground", "--factory", dir)
		ft.end()
		noError(t, ft)
	})

	t.Run("a folder made and removed by the set-up, with an error in place of a failed test", func(t *testing.T) {
		var service *waiting
		var dir string
		setUp := func() (result error) {
			dir = folder(t, "round")
			defer func() { _ = os.RemoveAll(dir) }()
			c := children(dir)
			defer func() {
				result = errors.Join(result, c.End())
				if !service.ended() {
					t.Error("the child was still running when the folder went")
				}
			}()
			service = detach(t, serveArgs(dir)...)
			return errors.New("the set-up failed")
		}
		if err := setUp(); err == nil || err.Error() != "the set-up failed" {
			t.Errorf("result = %v, want only the error of the set-up", err)
		}
	})

	t.Run("a connector that ends with its service and one that does not", func(t *testing.T) {
		content, err := os.ReadFile(waiter)
		if err != nil {
			t.Fatal(err)
		}
		for _, stays := range []bool{false, true} {
			dir := folder(t, fmt.Sprintf("round-%v", stays))
			fake := filepath.Join(filepath.Dir(dir), fmt.Sprintf("bin-%v", stays), "hc")
			if err := os.MkdirAll(filepath.Dir(fake), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(fake, content, 0o755); err != nil {
				t.Fatal(err)
			}
			c := children(dir)
			c.Connector = fake
			var service, connector *waiting
			ft := setUp(t, c, false, &service, &connector)

			// The input of the connector ends when the service has ended.
			input, held, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			connector = newWaiting(t)
			args := []string{"connect"}
			if stays {
				args = append(args, "--stay")
			}
			cmd := exec.Command(fake, args...)
			cmd.Stdin = input
			cmd.ExtraFiles = []*os.File{connector.write}
			done, err := c.Start(cmd)
			if err != nil {
				t.Fatal(err)
			}
			_ = input.Close()
			connector.ready(t)
			c.starts = nil // the service starts it, not the test

			service = newWaiting(t)
			server := exec.Command(waiter, serveArgs(dir)...)
			server.ExtraFiles = []*os.File{service.write, held}
			if err := server.Start(); err != nil {
				t.Fatal(err)
			}
			_ = held.Close()
			go func() { _ = server.Wait() }()
			t.Cleanup(func() { _ = server.Process.Kill(); _ = cmd.Process.Kill(); <-done })
			service.ready(t)

			ft.end()
			if stays {
				if len(ft.errors) != 1 || !strings.Contains(ft.errors[0], "did not end with its service") {
					t.Errorf("a connector that stays: errors = %v", ft.errors)
				}
			} else {
				noError(t, ft)
			}
		}
	})

	t.Run("the deadline of the test", func(t *testing.T) {
		dir := folder(t, "round")
		c := children(dir)
		c.margin = 10 * time.Second                                         // clock-bound
		ft := &fakeTest{deadline: time.Now().Add(c.margin + 2*time.Second)} // clock-bound
		service := detach(t, serveArgs(dir)...)
		c.Register(ft)
		_ = service.out.SetReadDeadline(time.Now().Add(8 * time.Second)) // clock-bound
		if _, err := service.lines.ReadByte(); !errors.Is(err, io.EOF) {
			t.Fatalf("the child was not ended before the deadline of the test: %v", err)
		}
		// The deadline has ended the round: nothing starts after it.
		late := exec.Command(waiter, serveArgs(dir)...)
		if done, err := c.Start(late); err == nil || done != nil || late.Process != nil {
			t.Error("a command started after the children were ended for the deadline")
			if late.Process != nil {
				_ = late.Process.Kill()
			}
		}
		ft.end()
		noError(t, ft)
	})

	t.Run("a test that could not be torn down in time starts nothing", func(t *testing.T) {
		for _, stops := range []bool{false, true} {
			dir := folder(t, fmt.Sprintf("round-%v", stops))
			c := children(dir)
			c.margin = 10 * time.Second                                       // clock-bound
			ft := &fakeTest{deadline: time.Now().Add(c.margin - time.Second)} // clock-bound
			stopping := &stoppingTest{fakeTest: ft}
			if stops {
				c.Register(stopping)
			} else {
				c.Register(ft)
			}
			said := ft.errors
			if stops {
				said = stopping.fatal
				if stopping.cleanups == 0 {
					t.Error("the test was stopped before the teardown was registered")
				}
			}
			if len(said) != 1 || !strings.Contains(said[0], "nothing is started") {
				t.Errorf("stops %v: the refusal = %q", stops, said)
			}
			cmd := exec.Command(waiter, serveArgs(dir)...)
			if done, err := c.Start(cmd); err == nil || done != nil || cmd.Process != nil {
				t.Errorf("stops %v: a command started", stops)
				if cmd.Process != nil {
					_ = cmd.Process.Kill()
				}
			}
			before := len(ft.errors)
			ft.end()
			if len(ft.errors) != before {
				t.Errorf("stops %v: errors = %v", stops, ft.errors)
			}
		}
	})

	t.Run("a pgrep or a ps that does not answer", func(t *testing.T) {
		dir := folder(t, "round")
		service, _ := run(t, waiter, serveArgs(dir)...)
		stalled := filepath.Join(filepath.Dir(dir), "stalled")
		if err := os.WriteFile(stalled, []byte("#!/bin/sh\nexec sleep 60\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, program := range []string{"pgrep", "ps"} {
			c := children(dir)
			c.margin, c.inspect = 6*time.Second, 2*time.Second // clock-bound
			if program == "pgrep" {
				c.pgrepPath = stalled
			} else {
				c.psPath = stalled
			}
			// Two teardowns at once, as the deadline and the end of a test
			// make them: both come back.
			results := make(chan error, 2)
			for range 2 {
				go func() { results <- c.End() }()
			}
			for range 2 {
				select {
				case err := <-results:
					if err == nil || !strings.Contains(err.Error(), "in time") && !strings.Contains(err.Error(), "within the limit") {
						t.Errorf("a %s that does not answer: %v", program, err)
					}
				case <-time.After(2 * c.margin): // clock-bound
					t.Fatalf("a %s that does not answer: the teardown did not come back", program)
				}
			}
		}
		if service.ended() {
			t.Error("a signal was sent without a check of the process")
		}
	})

	t.Run("a teardown that the waits would make longer than its limit", func(t *testing.T) {
		dir := folder(t, "round")
		service, _ := run(t, waiter, serveArgs(dir, "--ignore-interrupt")...)
		c := children(dir)
		c.margin, c.grace = 3*time.Second, time.Minute // clock-bound
		result := make(chan error, 1)
		go func() { result <- c.End() }()
		select {
		case err := <-result:
			if err == nil || !strings.Contains(err.Error(), "limit of the teardown") && !strings.Contains(err.Error(), "in time") {
				t.Errorf("End = %v, want the limit of the teardown", err)
			}
		case <-time.After(c.margin): // clock-bound
			t.Fatal("the teardown did not end at its limit")
		}
		if service.ended() {
			t.Error("a process was killed after the limit of the teardown")
		}
	})

	t.Run("processes that are not children of the round", func(t *testing.T) {
		dir := folder(t, "round")
		beginning := folder(t, "round-more") // another folder with the same beginning
		old := folder(t, "old")
		c := children(dir)
		sameBeginning, _ := run(t, waiter, serveArgs(beginning)...)
		otherOperation, other := run(t, waiter, "telemetry", "export", "--factory", dir)
		inFile, numbered := run(t, waiter, serveArgs(old)...)
		if err := os.WriteFile(filepath.Join(dir, "state", "serve.pid"), []byte(fmt.Sprintf("%d\n", numbered.Process.Pid)), 0o644); err != nil {
			t.Fatal(err)
		}
		err := c.End()
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("still running after the limit: processes [%d]", other.Process.Pid)) {
			t.Errorf("End = %v, want only the other operation named", err)
		}
		for name, p := range map[string]*waiting{"another folder": sameBeginning, "another operation": otherOperation, "a number in an old file": inFile} {
			if p.ended() {
				t.Errorf("%s was ended", name)
			}
		}
	})

	t.Run("a pgrep or a ps that cannot answer", func(t *testing.T) {
		dir := folder(t, "round")
		service, _ := run(t, waiter, serveArgs(dir)...)

		missing := children(dir)
		missing.pgrepPath = filepath.Join(root, "no-pgrep")
		if err := missing.End(); err == nil || !strings.Contains(err.Error(), "pgrep cannot answer") {
			t.Errorf("a missing pgrep: %v", err)
		}
		silent := filepath.Join(filepath.Dir(dir), "ps")
		if err := os.WriteFile(silent, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		mute := children(dir)
		mute.psPath = silent
		if err := mute.End(); err == nil || !strings.Contains(err.Error(), "ps gave no answer") {
			t.Errorf("a ps without an answer: %v", err)
		}
		if service.ended() {
			t.Error("a signal was sent without a check of the process")
		}
	})
}
