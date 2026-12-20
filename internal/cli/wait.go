package cli

// factory wait: block until something concerns the caller, print it and end.
// It reads the log, appends nothing and writes no file outside state/cursors/.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
	"github.com/andrearaponi/walden-agentic-factory/internal/wait"
)

func init() {
	register(Command{
		Path:      []string{"wait"},
		Usage:     "wait [--limit <seconds>] [--stall <minutes>] [--question-age <minutes>] [--factory <folder>]",
		Help:      "Wait until something concerns you, print it and end.",
		Roles:     []string{anyone},
		Example:   `factory wait --limit 3600`,
		Order:     450,
		HelpOrder: 250,
		Flags: func(fs *flag.FlagSet) {
			options(fs, "limit", "the most seconds to wait, 1 to 86400 (default 3600)",
				"stall", "minutes an agent that holds a step may be free, 1 to 1440 (orchestrator 20, assistant 45)",
				"question-age", "minutes a blocking question may be open, 1 to 1440 (the assistant only, default 30)")
		},
		Run: command(waitFor),
	})
}

// number is the value of an option that is a whole number in a range, or def
// when the call does not give it.
func (c *Context) number(name string, def, most int) (int, error) {
	if !c.given(name) {
		return def, nil
	}
	n, err := strconv.Atoi(c.option(name))
	if err != nil || n < 1 || n > most {
		return 0, Wrong("--%s is a whole number from 1 to %d, not %q", name, most, c.option(name))
	}
	return n, nil
}

func waitFor(c *Context) error {
	limit, err := c.number("limit", 3600, 86400)
	if err != nil {
		return err
	}
	if _, err := c.number("stall", 0, 1440); err != nil {
		return err
	}
	if _, err := c.number("question-age", 0, 1440); err != nil {
		return err
	}
	if err := c.reader(); err != nil {
		return err
	}
	config := wait.Config{Actor: c.actor.name, Role: c.actor.role, Limit: time.Duration(limit) * time.Second}

	watches := config.Role == wait.Orchestrator || config.Role == wait.Assistant
	if c.given("stall") && !watches {
		return Wrong("--stall is for the wait of the orchestrator and of the assistant, not of %s", config.Actor)
	}
	if c.given("question-age") && config.Role != wait.Assistant {
		return Wrong("--question-age is for the wait of the assistant, not of %s", config.Actor)
	}
	stall := 20
	if config.Role == wait.Assistant {
		stall = 45
	}
	stall, _ = c.number("stall", stall, 1440)
	age, _ := c.number("question-age", 30, 1440)
	config.Stall, config.QuestionAge = time.Duration(stall)*time.Minute, time.Duration(age)*time.Minute

	var reg *roundpkg.Register
	if watches {
		reg, err = c.waitTeam(&config)
		if err != nil {
			fmt.Fprintf(c.Env.Stderr, "factory: warning: cannot watch Core workers: %v\n", err)
		}
	}

	signals := c.Env.Signals
	if signals == nil {
		// Before the wait marks itself running: from then on a signal is its own.
		own := make(chan os.Signal, 1)
		signal.Notify(own, syscall.SIGTERM, syscall.SIGINT)
		defer signal.Stop(own)
		signals = own
	}
	err = wait.Run(context.Background(), config, wait.Deps{
		Now: c.Env.Now, After: c.Env.After, Herdr: c.Env.Herdr, Store: c.store(),
		Register: reg,
		Log:      &eventlog.Log{Dir: c.Factory}, Closing: view.ClosingLine,
		Stdout: c.Env.Stdout, Stderr: c.Env.Stderr, Signals: signals, Zone: c.zone(),
	})

	var (
		stopped wait.Stopped
		second  *wait.RunningError
		bad     *wait.LogError
		cursor  *wait.CursorError
	)
	switch {
	case errors.As(err, &stopped):
		return exitStatus(stopped)
	case errors.As(err, &second):
		return RefuseNext(fmt.Sprintf("kill %d", second.PID), "%v", second)
	case errors.As(err, &bad):
		return readError(bad.Err)
	case errors.As(err, &cursor):
		return cursorError(cursor)
	}
	return err
}

// A wait follows the other ready launches at entry. Unlike serve it never
// starts following a replacement just because the new worker has the same name.
func (c *Context) waitTeam(config *wait.Config) (*roundpkg.Register, error) {
	f, err := roundpkg.Open(c.Factory)
	if err != nil {
		return nil, err
	}
	r, err := f.Terminals()
	if err != nil || r == nil {
		return nil, err
	}
	if c.coreID != "" && r.CoreID != c.coreID {
		return nil, errors.New("round belongs to a different Core")
	}
	team, err := f.Team()
	if err != nil {
		return nil, err
	}
	for _, m := range team {
		if m.Name == config.Actor || !r.ReadyMember(m) {
			continue
		}
		config.Watched = append(config.Watched, m.Name)
		if m.Role == wait.Orchestrator && config.Orchestrator == "" {
			config.Orchestrator = m.Name
		}
	}
	return r, nil
}
