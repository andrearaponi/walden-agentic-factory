package serve

import (
	"bytes"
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
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
)

// Nothing listens here and nothing in these tests sends.
const lookCollector = "http://127.0.0.1:9"

var (
	lookStored = round.Choice{On: true, Collector: lookCollector, Capture: "metadata"}
	lookOther  = round.Choice{On: true, Collector: lookCollector, Capture: "full"}
)

// lookRound is a round with a confirmed choice and nothing that runs.
func lookRound(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content, err := round.StoredParts{Confirmed: &lookStored}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string][]byte{"state/" + round.ChoiceDir + "/" + round.ChoiceFile: content, "factory.env": nil, "team.tsv": nil} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// held is a lock that the test holds and lets go of at one pause of a command.
type held struct {
	t    *testing.T
	path string
	file *os.File
	// at is the pause that lets go, or 0 for none of them.
	at, pauses int
}

func hold(t *testing.T, path string, at int) *held {
	t.Helper()
	h := &held{t: t, path: path, at: at}
	h.take()
	t.Cleanup(h.release)
	return h
}

func (h *held) take() {
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		h.t.Error(err)
		return
	}
	file, err := os.OpenFile(h.path, os.O_RDWR|os.O_CREATE, 0o600)
	if err == nil {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	}
	if err != nil {
		h.t.Error(err)
	}
	h.file = file
}

func (h *held) release() {
	if h.file != nil {
		_ = h.file.Close()
		h.file = nil
	}
}

func (h *held) pause() {
	h.pauses++
	if h.pauses == h.at {
		h.release()
	}
}

// after is the clock of a command: a pause of a look ends at once, after what
// the test does at it. Every other wait takes its time.
func after(pause func()) func(time.Duration) <-chan time.Time {
	return func(d time.Duration) <-chan time.Time {
		if d != ownLook {
			return time.After(d)
		}
		pause()
		now := make(chan time.Time, 1)
		now <- time.Time{}
		return now
	}
}

// TestLaunchSafetyStopLooksAgain: a lock that is taken with no process ID is
// looked at five times. It may be let go at any pause, and a service may
// publish its ID at one. No signal leaves the test.
func TestLaunchSafetyStopLooksAgain(t *testing.T) {
	// No process has this number.
	const published = 1 << 30
	stop := func(dir string, pause func(), signal func(int, syscall.Signal)) (string, error) {
		return Stop(context.Background(), dir, StopOptions{After: after(pause), signal: signal,
			LookupEnv: func(string) (string, bool) { return "", false }})
	}
	noSignal := func(pid int, sig syscall.Signal) { t.Errorf("signal %v to %d", sig, pid) }

	for at := 0; at <= 4; at++ {
		t.Run("let go at pause "+strconv.Itoa(at), func(t *testing.T) {
			dir := lookRound(t)
			service := hold(t, filepath.Join(dir, "state", serveLockFile), at)
			out, err := stop(dir, service.pause, noSignal)
			if at == 0 {
				if service.pauses != 4 || err == nil || !strings.Contains(err.Error(), "its pid is unknown") {
					t.Fatalf("%d pauses, %q, %v", service.pauses, out, err)
				}
				return
			}
			if service.pauses != at || err != nil || out != "serve: not running\n" {
				t.Fatalf("%d pauses, %q, %v", service.pauses, out, err)
			}
		})
	}

	for at := 1; at <= 4; at++ {
		t.Run("published at pause "+strconv.Itoa(at), func(t *testing.T) {
			dir := lookRound(t)
			service := hold(t, filepath.Join(dir, "state", serveLockFile), 0)
			publish := func() {
				service.pause()
				if service.pauses == at {
					path := filepath.Join(dir, "state", servePIDFile)
					if err := os.WriteFile(path, []byte(strconv.Itoa(published)), 0o600); err != nil {
						t.Error(err)
					}
				}
			}
			var signals []string
			out, err := stop(dir, publish, func(pid int, sig syscall.Signal) {
				signals = append(signals, fmt.Sprintf("%v to %d", sig, pid))
				service.release()
			})
			want := fmt.Sprintf("%v to %d", syscall.SIGTERM, published)
			if service.pauses != at || err != nil || len(signals) != 1 || signals[0] != want ||
				out != fmt.Sprintf("serve: stopped (pid %d)\n", published) {
				t.Fatalf("%d pauses, signals %q, %q, %v", service.pauses, signals, out, err)
			}
		})
	}
}

// TestLaunchSafetyLooks: a lock that is found taken is tried five times before
// it counts, so a lock that is let go at any of the four pauses counts for
// nothing.
func TestLaunchSafetyLooks(t *testing.T) {
	for at := 0; at <= 4; at++ {
		name := "let go at pause " + strconv.Itoa(at)
		wantPauses, taken := at, false
		if at == 0 {
			name, wantPauses, taken = "held through every look", 4, true
		}
		for _, look := range []struct {
			name string
			run  func(t *testing.T, step *round.LastStep) error
		}{
			{"check 4", func(t *testing.T, step *round.LastStep) error { return step.Look(context.Background()) }},
			{"the last step", func(t *testing.T, step *round.LastStep) error {
				err := step.Take(context.Background())
				step.Close()
				return err
			}},
		} {
			t.Run(look.name+", "+name, func(t *testing.T) {
				dir := lookRound(t)
				service := hold(t, filepath.Join(dir, "state", serveLockFile), at)
				folder, err := round.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				// Another choice is refused exactly when a service runs.
				err = look.run(t, &round.LastStep{Folder: folder, Choice: lookOther, Service: true, After: after(service.pause)})
				if service.pauses != wantPauses || (err != nil) != taken {
					t.Fatalf("%d pauses, %v", service.pauses, err)
				}
				if taken && !strings.Contains(err.Error(), "the service runs") {
					t.Fatal(err)
				}
			})
		}

		t.Run("the lock of the service, "+name, func(t *testing.T) {
			dir := lookRound(t)
			service := hold(t, filepath.Join(dir, "state", serveLockFile), at)
			lock, err := takeLock(dir, service.pause)
			lock.Release()
			var already *AlreadyRunningError
			if service.pauses != wantPauses || errors.As(err, &already) != taken || !taken && err != nil {
				t.Fatalf("%d pauses, %v", service.pauses, err)
			}
		})

		t.Run("after the child has ended, "+name, func(t *testing.T) {
			dir := lookRound(t)
			folder, err := round.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			// The child is a program that ends at once. The lock is taken
			// after check 4 saw no service, and before the child is made.
			child := filepath.Join(dir, "child")
			if err := os.WriteFile(child, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			var service *held
			step := &round.LastStep{Folder: folder, Choice: lookStored, After: after(func() {
				if service != nil {
					service.pause()
				}
			})}
			step.Hook = func(p round.StartPoint) {
				if p == round.PointRefusals {
					service = hold(t, filepath.Join(dir, "state", serveLockFile), at)
				}
			}
			out, err := StartDetached(context.Background(), StartOptions{
				Config: Config{Factory: dir}, Executable: child, Start: step,
				LookupEnv: func(string) (string, bool) { return "", false }, After: step.After,
			})
			if service == nil {
				t.Fatalf("the start did not come to its refusals: %q %v", out, err)
			}
			switch {
			case service.pauses != wantPauses:
				t.Fatalf("%d pauses, %q %v", service.pauses, out, err)
			case taken && (err != nil || out != "serve: already running (pid unknown)\n"):
				t.Fatalf("beside a service: %q %v", out, err)
			case !taken && (err == nil || !strings.Contains(err.Error(), "did not start")):
				t.Fatalf("with no service: %q %v", out, err)
			}
		})
	}
}

// TestLaunchSafetyDaemonLook: a service that gets ready holds the lock of the
// daemon, so a daemon counts only when a second look at the service still finds
// none.
func TestLaunchSafetyDaemonLook(t *testing.T) {
	for _, gets := range []bool{true, false} {
		name := "a service gets ready during the look"
		if !gets {
			name = "a daemon and no service"
		}
		t.Run(name, func(t *testing.T) {
			dir := lookRound(t)
			folder, err := round.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			hold(t, filepath.Join(dir, "state", "telemetry", "daemon.lock"), 0)
			service := &held{t: t, path: filepath.Join(dir, "state", serveLockFile)}
			t.Cleanup(service.release)
			pauses := 0
			clock := after(func() {
				pauses++
				if gets && service.file == nil {
					service.take()
				}
			})
			// The program is never run: both starts end before their child.
			program := filepath.Join(dir, "child")
			if err := os.WriteFile(program, []byte("#!/bin/sh\nexit 97\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			out, err := StartDetached(context.Background(), StartOptions{
				Config: Config{Factory: dir}, Executable: program,
				Start: &round.LastStep{Folder: folder, Choice: lookStored, After: clock},
				LookupEnv: func(name string) (string, bool) {
					if name == "OTEL_EXPORTER_OTLP_ENDPOINT" {
						return lookCollector, true
					}
					return "", false
				},
			})
			if pauses == 0 {
				t.Fatalf("the look at the daemon did not pause: %q %v", out, err)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "state", serveLogFile)); !errors.Is(statErr, fs.ErrNotExist) {
				t.Fatalf("the start went on to its child: %v", statErr)
			}
			if gets {
				if err != nil || out != "serve: already running (pid unknown)\n" {
					t.Fatalf("%q %v", out, err)
				}
				return
			}
			var daemon *DaemonRunningError
			if !errors.As(err, &daemon) || !strings.Contains(err.Error(), "telemetry daemon already running") {
				t.Fatalf("%q %v", out, err)
			}
		})
	}
}

// TestLaunchSafetyDaemonLookCopy: without the second look the start beside a
// service that gets ready names the daemon, and the test of the look says so.
func TestLaunchSafetyDaemonLookCopy(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	copied := t.TempDir()
	for _, name := range []string{"go.mod", "skill.go", "SKILL.md", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, name), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" {
					return fs.SkipDir
				}
				return os.MkdirAll(filepath.Join(copied, rel), 0o755)
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(copied, rel), content, 0o644)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	source := filepath.Join(copied, "internal", "serve", "lifecycle.go")
	content, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	const second = "if found, err = step.ServiceNow(ctx); err != nil || found {\n						return err\n					}\n"
	if n := strings.Count(string(content), second); n != 1 {
		t.Fatalf("the second look is there %d times", n)
	}
	if err := os.WriteFile(source, []byte(strings.Replace(string(content), second, "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := filepath.Join(copied, "serve.test")
	build := exec.Command("go", "test", "-c", "-o", binary, "./internal/serve")
	build.Dir = copied
	build.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "GOPROXY=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the copy does not build: %v\n%s", err, output)
	}
	check := exec.Command(binary, "-test.v", "-test.run", "^TestLaunchSafetyDaemonLook$", "-test.timeout", "100s")
	check.Dir = filepath.Join(copied, "internal", "serve")
	output, err := check.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "telemetry daemon already running") ||
		!strings.Contains(string(output), "--- FAIL: TestLaunchSafetyDaemonLook/a_service_gets_ready_during_the_look") ||
		strings.Contains(string(output), "--- FAIL: TestLaunchSafetyDaemonLook/a_daemon_and_no_service") {
		t.Fatalf("the copy was not caught: %v\n%s", err, output)
	}
}

// TestLaunchSafetyForegroundExport: a start in the foreground lets the export
// loop begin only once its success is recorded, and not at all when it is
// overtaken.
func TestLaunchSafetyForegroundExport(t *testing.T) {
	for _, overtaken := range []bool{false, true} {
		t.Run(fmt.Sprintf("overtaken %v", overtaken), func(t *testing.T) {
			dir := lookRound(t)
			// With no stored choice, what this start stores is tentative.
			if err := os.RemoveAll(filepath.Join(dir, "state", round.ChoiceDir)); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(dir, "state", "telemetry"), 0o700); err != nil {
				t.Fatal(err)
			}
			folder, err := round.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			tentative := func() bool { return round.ReadActiveChoice(dir).Parts.Tentative != nil }
			calling, answered := make(chan struct{}), make(chan bool, 1)
			step := &round.LastStep{Folder: folder, Service: true, Choice: lookStored, Now: time.Now, After: time.After,
				Live: func(context.Context) ([]string, error) { return nil, nil },
				Hook: func(point round.StartPoint) {
					// The success is about to be recorded.
					if point != round.PointMarkers {
						return
					}
					select {
					case <-calling:
					case <-time.After(20 * time.Second): // clock-bound
						t.Error("the export loop did not come to its first pass")
						return
					}
					if !tentative() {
						t.Error("the choice is not tentative before the success")
					}
					select {
					case <-answered:
						t.Error("the first pass was let go before the success")
					default:
					}
					if !overtaken {
						return
					}
					own, err := filepath.Glob(filepath.Join(dir, "state", ".start-*"))
					if err != nil || len(own) == 0 {
						t.Errorf("no file of the start: %v", err)
					}
					for _, path := range own {
						if err := os.Remove(path); err != nil {
							t.Error(err)
						}
					}
				},
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var out, errOut bytes.Buffer
			err = Run(ctx, Config{Factory: dir}, Deps{
				LookupEnv: func(name string) (string, bool) { return lookCollector, name == "OTEL_EXPORTER_OTLP_ENDPOINT" },
				Herdr:     herdrtest.NewCore("one"),
				Notify:    func(string, string) {},
				Stdout:    &out, Stderr: &errOut,
				Signals: make(chan os.Signal, 1),
				Start:   step,
				RunTelemetry: func(ctx context.Context, _ string, opts lifecycle.LoopOptions) error {
					close(calling)
					goes := true
					if opts.BeforeExport == nil {
						t.Error("nothing is waited for before the first pass")
					} else {
						goes = opts.BeforeExport(ctx)
					}
					if goes && tentative() {
						t.Error("a first pass may begin on a tentative choice")
					}
					answered <- goes
					<-ctx.Done()
					return nil
				},
				OnReady: func() {
					select {
					case goes := <-answered:
						if !goes {
							t.Error("no first pass after the success")
						}
					case <-time.After(20 * time.Second): // clock-bound
						t.Error("the first pass still waits after the success")
					}
					cancel()
				},
			})
			var late *round.Overtaken
			if !overtaken {
				if err != nil || tentative() {
					t.Fatalf("Run = %v, tentative %v, %s", err, tentative(), errOut.String())
				}
				return
			}
			if !errors.As(err, &late) || out.Len() != 0 {
				t.Fatalf("Run = %v, %q", err, out.String())
			}
			select {
			case goes := <-answered:
				if goes {
					t.Error("an overtaken start let a first pass go")
				}
			default:
				t.Error("the export loop was not waited for")
			}
		})
	}
}
