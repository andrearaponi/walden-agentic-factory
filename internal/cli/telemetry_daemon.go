package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/status"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
)

func init() {
	register(telemetryDaemonCommand, telemetryStopCommand, telemetrySampleCommand)
}

var telemetryDaemonCommand = Command{
	Path:    []string{"telemetry", "daemon"},
	Usage:   "telemetry daemon [--interval <seconds>] [--sample-interval <seconds>] [--foreground] [--factory <folder>]",
	Help:    "Start the background telemetry export and live sampling daemon.",
	Roles:   []string{assistant},
	Example: "factory telemetry daemon",
	Flags: func(fs *flag.FlagSet) {
		fs.String("interval", "5", "seconds between export cycles (default 5)")
		fs.String("sample-interval", "60", "seconds between live status samples (default 60)")
		fs.Bool("foreground", false, "run the daemon loop in the foreground")
	},
	Args: [2]int{0, 0},
	Run:  runTelemetryDaemon,
}

var telemetryStopCommand = Command{
	Path:    []string{"telemetry", "stop"},
	Usage:   "telemetry stop [--factory <folder>]",
	Help:    "Stop the running telemetry daemon for this factory.",
	Roles:   []string{assistant},
	Example: "factory telemetry stop",
	Args:    [2]int{0, 0},
	Run:     runTelemetryStop,
}

var telemetrySampleCommand = Command{
	Path:    []string{"telemetry", "sample"},
	Usage:   "telemetry sample [--factory <folder>]",
	Help:    "Take one live machine status sample and append it to the telemetry spool.",
	Roles:   []string{assistant},
	Example: "factory telemetry sample",
	Args:    [2]int{0, 0},
	Run:     runTelemetrySample,
}

func parsePositiveSeconds(name, raw string) (time.Duration, error) {
	trimmed := strings.TrimSpace(raw)
	secs, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || math.IsNaN(secs) || math.IsInf(secs, 0) || secs <= 0 {
		return 0, Wrong("--%s must be a positive finite number, got %q", name, raw)
	}
	const maxSecs = float64(math.MaxInt64) / float64(time.Second)
	if secs >= maxSecs {
		return time.Duration(math.MaxInt64), nil
	}
	d := time.Duration(secs * float64(time.Second))
	if d <= 0 {
		d = time.Nanosecond
	}
	return d, nil
}

func cleanTelemetryErr(c *Context, err error) string {
	telOpts := telemetry.Options{Now: c.Env.Now, Zone: c.Env.Zone}
	settings := telemetry.ReadSettings(c.Factory, telOpts)
	cfg := telemetry.NewConfig(c.Factory, settings, telOpts)
	return cfg.Cleaner.Basic(err.Error())
}

func runTelemetryDaemon(c *Context) error {
	interval, err := parsePositiveSeconds("interval", flagStringVal(c.Flags, "interval"))
	if err != nil {
		return err
	}
	sampleInterval, err := parsePositiveSeconds("sample-interval", flagStringVal(c.Flags, "sample-interval"))
	if err != nil {
		return err
	}
	telOpts := telemetry.Options{
		Now:  c.Env.Now,
		Zone: c.Env.Zone,
	}

	// The rule is asked before a daemon is started or reported.
	settings, refusal := telemetry.SendSettings(c.Factory, telOpts, telemetry.SendCommand)
	if refusal != nil {
		return Refuse("%s", refusal.Error())
	}
	if telemetry.DisabledReason(settings) != "" {
		return nil
	}

	if flagBoolVal(c.Flags, "foreground") {
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
		defer stop()
		loopErr := lifecycle.RunLoop(ctx, c.Factory, lifecycle.LoopOptions{
			Interval:       interval,
			SampleInterval: sampleInterval,
			Now:            c.Env.Now,
			After:          c.Env.After,
			Zone:           c.Env.Zone,
			Log:            c.Env.Stdout,
			TelemetryOpts:  telOpts,
			Settings: func() (telemetry.Settings, error) {
				return telemetry.SendSettings(c.Factory, telOpts, telemetry.SendDaemonPass)
			},
			SampleOpts: lifecycle.LiveSampleOptions{
				Now:        c.Env.Now,
				After:      c.Env.After,
				Zone:       c.Env.Zone,
				StatusOpts: &status.Options{Herdr: c.Env.Herdr},
			},
		})
		if errors.Is(loopErr, lifecycle.ErrDaemonAlreadyRunning) {
			return nil
		}
		if loopErr != nil {
			return Refuse("telemetry: %s", cleanTelemetryErr(c, loopErr))
		}
		return nil
	}

	exe := ""
	if c.Env.Exe != "" {
		if info, statErr := os.Stat(c.Env.Exe); statErr == nil && !info.IsDir() {
			exe = c.Env.Exe
		}
	}
	out, startErr := lifecycle.StartDaemon(context.Background(), c.Factory, lifecycle.StartOptions{
		Interval:       interval,
		SampleInterval: sampleInterval,
		Executable:     exe,
		Now:            c.Env.Now,
		After:          c.Env.After,
		TelemetryOpts:  telOpts,
	})
	if startErr != nil {
		return Refuse("telemetry: %s", cleanTelemetryErr(c, startErr))
	}
	if out != "" {
		_, _ = fmt.Fprint(c.Env.Stdout, out)
	}
	return nil
}

func runTelemetryStop(c *Context) error {
	out, err := lifecycle.StopDaemon(context.Background(), c.Factory, lifecycle.StopOptions{
		Now:   c.Env.Now,
		After: c.Env.After,
		TelemetryOpts: telemetry.Options{
			Now:  c.Env.Now,
			Zone: c.Env.Zone,
		},
	})
	if err != nil {
		return Refuse("telemetry: %s", cleanTelemetryErr(c, err))
	}
	if out != "" {
		_, _ = fmt.Fprint(c.Env.Stdout, out)
	}
	return nil
}

func runTelemetrySample(c *Context) error {
	count, disabled, err := lifecycle.RunSample(context.Background(), c.Factory, lifecycle.LiveSampleOptions{
		Now:        c.Env.Now,
		After:      c.Env.After,
		Zone:       c.Env.Zone,
		StatusOpts: &status.Options{Herdr: c.Env.Herdr},
	})
	if err != nil {
		return Refuse("telemetry: %s", cleanTelemetryErr(c, err))
	}
	if disabled {
		return nil
	}
	_, _ = fmt.Fprintf(c.Env.Stdout, "telemetry: sample taken (%d records)\n", count)
	return nil
}
