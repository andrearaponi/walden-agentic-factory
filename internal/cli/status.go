package cli

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

func init() {
	register(Command{
		Path:    []string{"status"},
		Usage:   "status [--json] [--for operator|assistant] [--factory <folder>]",
		Help:    "Show agents, items, waiting questions, locks, events, and what needs attention.",
		Roles:   []string{anyone},
		Example: `factory status`,
		Order:   270,
		Flags: func(fs *flag.FlagSet) {
			fs.Bool("json", false, "print the reading as format 1 JSON")
			fs.String("for", "", "show only questions for operator or assistant")
		},
		Args: [2]int{0, 0},
		Run:  runStatus,
	})
}

func runStatus(c *Context) error {
	asJSON := c.option("json") == "true"
	audience := ""
	if c.given("for") {
		audience = c.option("for")
		if audience != "operator" && audience != "assistant" {
			return Wrong("--for must be operator or assistant, not %q", audience)
		}
	}

	checkSec, lowDiskGB, lockStaleMin, err := status.ParseEnvLimits(os.Getenv)
	if err != nil {
		return Refuse("status: %v", err)
	}

	signals := c.Env.Signals
	if signals == nil {
		own := make(chan os.Signal, 1)
		signal.Notify(own, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
		defer signal.Stop(own)
		signals = own
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		sigMu  sync.Mutex
		gotSig os.Signal
	)
	doneWatch := make(chan struct{})
	go func() {
		select {
		case sig := <-signals:
			if sig != nil {
				sigMu.Lock()
				gotSig = sig
				sigMu.Unlock()
				cancel()
			}
		case <-doneWatch:
		}
	}()

	opts := status.DefaultOptions()
	opts.Audience = audience
	opts.Now = c.Env.Now
	opts.After = c.Env.After
	opts.Zone = c.Env.Zone
	opts.Herdr = c.Env.Herdr
	opts.HerdrEnv = os.Getenv("HERDR_ENV") == "1"
	opts.CheckSeconds = checkSec
	opts.LowDiskGB = lowDiskGB
	opts.LockStaleMin = lockStaleMin
	opts.WithTelemetry = !asJSON

	res, err := status.Read(ctx, c.Factory, opts)
	close(doneWatch)

	if err != nil {
		sigMu.Lock()
		sig := gotSig
		sigMu.Unlock()
		if sig != nil {
			if sysSig, ok := sig.(syscall.Signal); ok {
				return exitStatus(128 + int(sysSig))
			}
			return exitStatus(143)
		}
		return Refuse("status: %v", err)
	}

	if asJSON {
		if err := status.FormatJSON(c.Env.Stdout, res.Data); err != nil {
			return Refuse("status: %v", err)
		}
		return nil
	}
	if err := status.FormatText(c.Env.Stdout, res); err != nil {
		return Refuse("status: %v", err)
	}
	return nil
}
