package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/agents"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

func init() {
	register(Command{
		Path:    []string{"serve"},
		Usage:   "serve [--detach | --stop] [--interval <seconds>] [--sample-interval <seconds>] [--stall <minutes>] [--question-age <minutes>] [--merge-age <minutes>] [--factory <folder>]",
		Help:    "Run the telemetry export loop and operator watches (foreground by default, --detach for background, --stop to stop).",
		Roles:   []string{assistant},
		Example: `factory serve`,
		Args:    [2]int{0, 0},
		Flags: func(fs *flag.FlagSet) {
			fs.Bool("detach", false, "start factory serve detached in the background")
			fs.Bool("stop", false, "stop the running factory serve process")
			options(fs,
				"interval", "seconds between telemetry export cycles (default 5)",
				"sample-interval", "seconds between live telemetry samples (default 60)",
				"stall", "minutes an agent that holds a step may be free, 1 to 1440 (default 45)",
				"question-age", "minutes a blocking question may be open, 1 to 1440 (default 30)",
				"merge-age", "minutes an open merge request may wait, 1 to 1440 (default 30)",
			)
		},
		Run: runServe,
	})
}

func parseServeSeconds(name string, def time.Duration, c *Context) (time.Duration, error) {
	if !c.given(name) {
		return def, nil
	}
	raw := c.option(name)
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0, Wrong("--%s must be a finite number greater than 0, not %q", name, raw)
	}
	const maxSeconds = float64(math.MaxInt64) / float64(time.Second)
	if v >= maxSeconds {
		return time.Duration(math.MaxInt64), nil
	}
	d := time.Duration(v * float64(time.Second))
	if d <= 0 {
		return time.Nanosecond, nil
	}
	return d, nil
}

func parseServeConfig(c *Context) (serve.Config, error) {
	interval, err := parseServeSeconds("interval", 5*time.Second, c)
	if err != nil {
		return serve.Config{}, err
	}
	sampleInterval, err := parseServeSeconds("sample-interval", 60*time.Second, c)
	if err != nil {
		return serve.Config{}, err
	}
	stall, err := c.number("stall", 45, 1440)
	if err != nil {
		return serve.Config{}, err
	}
	questionAge, err := c.number("question-age", 30, 1440)
	if err != nil {
		return serve.Config{}, err
	}
	mergeAge, err := c.number("merge-age", 30, 1440)
	if err != nil {
		return serve.Config{}, err
	}
	return serve.Config{
		Factory:        c.Factory,
		Interval:       interval,
		SampleInterval: sampleInterval,
		Stall:          time.Duration(stall) * time.Minute,
		QuestionAge:    time.Duration(questionAge) * time.Minute,
		MergeAge:       time.Duration(mergeAge) * time.Minute,
	}, nil
}

func runServe(c *Context) error {
	// Before any file is opened: the child of serve --detach has the folder of
	// its parent as descriptor 3.
	stop := flagBoolVal(c.Flags, "stop")
	child := !stop && serve.AdoptParent(c.Factory)
	detach := flagBoolVal(c.Flags, "detach")
	if stop {
		if detach {
			return Wrong("--stop cannot be combined with --detach")
		}
		for _, opt := range []string{"interval", "sample-interval", "stall", "question-age", "merge-age"} {
			if c.given(opt) {
				return Wrong("--stop cannot be combined with --%s", opt)
			}
		}
	}

	var cfg serve.Config
	if !stop {
		var err error
		cfg, err = parseServeConfig(c)
		if err != nil {
			return err
		}
	}

	if err := c.caller("serve"); err != nil {
		return err
	}

	if stop {
		out, err := serve.Stop(context.Background(), c.Factory, serve.StopOptions{
			Now:   c.Env.Now,
			After: c.Env.After,
		})
		if err != nil {
			return Refuse("factory serve: %v", err)
		}
		if out != "" {
			_, _ = fmt.Fprint(c.Env.Stdout, out)
		}
		return nil
	}

	// A round without state/ is refused first, by the name of what is missing,
	// and nothing is written.
	if info, err := os.Stat(filepath.Join(c.Factory, "state")); err != nil || !info.IsDir() {
		return Refuse("factory serve: %s has no folder state/", c.Factory)
	}

	gate := newStartGate(c)
	if err := gate.Open(); err != nil {
		return Refuse("factory serve: %v", err)
	}
	if err := gate.supported(); err != nil {
		return Refuse("factory serve: %v", err)
	}
	folder, err := roundpkg.Open(c.Factory)
	if err != nil {
		return Refuse("factory serve: %v", err)
	}
	lastStep := func() *roundpkg.LastStep {
		return &roundpkg.LastStep{
			Folder: folder, Service: true, Choice: gate.Choice(),
			Now: c.Env.Now, After: c.Env.After, Hook: c.Env.StartHook,
			Live: func(ctx context.Context) ([]string, error) { return agents.Present(ctx, agentsOptions(c)) },
		}
	}
	// The child is the service of a start that its parent has admitted.
	if !child {
		if err := lastStep().Look(context.Background()); err != nil {
			return Refuse("factory serve: %v", err)
		}
	}
	warn := func(line string) { fmt.Fprintf(c.Env.Stderr, "factory serve: warning: %s\n", line) }

	if detach {
		exe := ""
		if c.Env.Exe != "" {
			if info, statErr := os.Stat(c.Env.Exe); statErr == nil && !info.IsDir() {
				exe = c.Env.Exe
			}
		}
		out, err := serve.StartDetached(context.Background(), serve.StartOptions{
			Config:     cfg,
			Now:        c.Env.Now,
			After:      c.Env.After,
			Executable: exe,
			Start:      lastStep(),
			Warn:       warn,
		})
		if err != nil {
			var daemon *serve.DaemonRunningError
			if errors.As(err, &daemon) {
				return Refuse("%v", err)
			}
			return Refuse("factory serve: %v", err)
		}
		if out != "" {
			_, _ = fmt.Fprint(c.Env.Stdout, out)
		}
		return nil
	}

	signals := c.Env.Signals
	if signals == nil {
		own := make(chan os.Signal, 1)
		signal.Notify(own, syscall.SIGTERM, syscall.SIGINT)
		defer signal.Stop(own)
		signals = own
	}

	telOpts := telemetry.Options{Now: c.Env.Now}
	err = serve.Run(context.Background(), cfg, serve.Deps{
		Now:   c.Env.Now,
		After: c.Env.After,
		Zone:  c.zone(),
		Herdr: c.Env.Herdr,

		Desktop: c.Env.Desktop,
		Notify:  c.Env.Notify,
		Stdout:  c.Env.Stdout,
		Stderr:  c.Env.Stderr,
		Signals: signals,

		Start:  lastStep(),
		Child:  child,
		Parent: os.Getppid(),
		Settings: func() (telemetry.Settings, error) {
			return telemetry.SendSettings(c.Factory, telOpts, telemetry.SendServicePass)
		},
		Pause: func(line string) { fmt.Fprintf(c.Env.Stderr, "factory serve: %s\n", line) },
	})
	if err != nil {
		var (
			already *serve.AlreadyRunningError
			daemon  *serve.DaemonRunningError
		)
		if errors.As(err, &already) || errors.As(err, &daemon) {
			return Refuse("%v", err)
		}
		return Refuse("factory serve: %v", err)
	}
	return nil
}
