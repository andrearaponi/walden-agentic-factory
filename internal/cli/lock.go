package cli

import (
	"flag"
	"fmt"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/lock"
)

func init() {
	register(Command{
		Path:      []string{"lock"},
		Usage:     "lock <resource> [--timeout <sec>] [--run-timeout <sec>] [--poll <sec>] -- <command...> | lock <resource> (--recover | --clear) [--factory <folder>]",
		Help:      "Run a command while holding an exclusive resource lock, or recover or clear a dirty lock.",
		SplitDash: true,
		Args:      [2]int{1, 1},
		Roles:     []string{anyone},
		Example:   `factory lock wf-suite -- tests/run.sh`,
		Order:     320,
		Flags: func(fs *flag.FlagSet) {
			fs.String("timeout", "0", "maximum whole seconds to wait for the lock (0 = unlimited)")
			fs.String("run-timeout", "0", "maximum whole seconds to let the command run (0 = unlimited)")
			fs.String("poll", "30", "fallback polling and status interval in whole seconds (at least 1)")
			fs.Bool("recover", false, "run the dead holder's post hook from its factory and free a dirty lock")
			fs.Bool("clear", false, "free a dirty or stale lock without running any hook")
		},
		Run: runLock,
	})
}

func runLock(c *Context) error {
	res := c.Args[0]
	if !lock.ValidResource(res) {
		fmt.Fprintln(c.Env.Stderr, "with-lock: the first argument is the resource name")
		return exitStatus(exitWrong)
	}

	recoverMode := c.option("recover") == "true"
	clearMode := c.option("clear") == "true"
	visited := make(map[string]bool)
	c.Flags.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})

	if recoverMode && clearMode {
		return Wrong("cannot combine --recover and --clear")
	}

	var mode lock.Mode
	switch {
	case recoverMode:
		mode = lock.ModeRecover
	case clearMode:
		mode = lock.ModeClear
	default:
		mode = lock.ModeRun
	}

	if mode != lock.ModeRun {
		if c.HasDash {
			return Wrong("--recover and --clear take no command")
		}
		if visited["timeout"] || visited["run-timeout"] || visited["poll"] {
			return Wrong("--recover and --clear cannot be combined with --timeout, --run-timeout, or --poll")
		}
	} else {
		if !c.HasDash {
			return Wrong("put -- before the command")
		}
		if len(c.DashArgs) == 0 {
			return Wrong("no command given")
		}
	}

	var timeoutSec, runTimeoutSec, pollSec int
	if mode == lock.ModeRun {
		var err error
		timeoutSec, err = lock.ParseSeconds("--timeout", c.option("timeout"), 0)
		if err != nil {
			fmt.Fprintln(c.Env.Stderr, err)
			return exitStatus(exitWrong)
		}
		runTimeoutSec, err = lock.ParseSeconds("--run-timeout", c.option("run-timeout"), 0)
		if err != nil {
			fmt.Fprintln(c.Env.Stderr, err)
			return exitStatus(exitWrong)
		}
		pollSec, err = lock.ParseSeconds("--poll", c.option("poll"), 1)
		if err != nil {
			fmt.Fprintln(c.Env.Stderr, err)
			return exitStatus(exitWrong)
		}
	}

	code := lock.Execute(lock.Options{
		Factory:    c.Factory,
		Resource:   res,
		Mode:       mode,
		Timeout:    time.Duration(timeoutSec) * time.Second,
		RunTimeout: time.Duration(runTimeoutSec) * time.Second,
		Poll:       time.Duration(pollSec) * time.Second,
		Command:    c.DashArgs,
		Stdin:      c.Env.Stdin,
		Stdout:     c.Env.Stdout,
		Stderr:     c.Env.Stderr,
		Now:        c.Env.Now,
		After:      c.Env.After,
		Signals:    c.Env.Signals,
		Notify:     c.Env.Notify,
	})
	if code != 0 {
		return exitStatus(code)
	}
	return nil
}
