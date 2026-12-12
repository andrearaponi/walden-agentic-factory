package cli

import (
	"context"
	"errors"
	"flag"
	"math"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
)

func init() {
	register(Command{
		Path:    []string{"serve"},
		Usage:   "serve [--interval <seconds>] [--sample-interval <seconds>] [--stall <minutes>] [--question-age <minutes>] [--merge-age <minutes>] [--factory <folder>]",
		Help:    "Run the telemetry export loop and operator watches in the foreground.",
		Roles:   []string{assistant},
		Example: `factory serve`,
		Args:    [2]int{0, 0},
		Flags: func(fs *flag.FlagSet) {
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
	cfg, err := parseServeConfig(c)
	if err != nil {
		return err
	}
	if err := c.caller("serve"); err != nil {
		return err
	}

	signals := c.Env.Signals
	if signals == nil {
		own := make(chan os.Signal, 1)
		signal.Notify(own, syscall.SIGTERM, syscall.SIGINT)
		defer signal.Stop(own)
		signals = own
	}

	err = serve.Run(context.Background(), cfg, serve.Deps{
		Now:     c.Env.Now,
		After:   c.Env.After,
		Zone:    c.zone(),
		Herdr:   c.Env.Herdr,
		Desktop: c.Env.Desktop,
		Notify:  c.Env.Notify,
		Stdout:  c.Env.Stdout,
		Stderr:  c.Env.Stderr,
		Signals: signals,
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
