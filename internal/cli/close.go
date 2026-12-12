package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing"
)

func init() {
	register(Command{
		Path:    []string{"close"},
		Usage:   "close [--product <product-dir>] [--remove-merged] [--factory <folder>]",
		Help:    "Close a round: keep RETRO.md, PLAN.md, and numbers.txt, inspect wt/, and remove confirmed worktrees.",
		Roles:   []string{assistant},
		Example: `factory close`,
		Order:   330,
		Flags: func(fs *flag.FlagSet) {
			fs.String("product", "", "product folder to receive kept round files (default: state/origin)")
			fs.Bool("remove-merged", false, "remove unneeded worktrees listed by the previous run (while telemetry is enabled, open Claude Code sessions are named on stderr so their cost reaches the export of the second run after stopping the agents)")
		},
		Args: [2]int{0, 0},
		Run:  runClose,
	})
}

func runClose(c *Context) error {
	opts := closing.Options{
		Product:      c.option("product"),
		RemoveMerged: c.option("remove-merged") == "true",
		Now:          c.Env.Now,
		After:        c.Env.After,
		Zone:         c.Env.Zone,
		Herdr:        c.Env.Herdr,
		HerdrEnv:     os.Getenv("HERDR_ENV") == "1",
		Metrics:      runMetricsInProcess(c.Env),
		Stdout:       c.Env.Stdout,
		Stderr:       c.Env.Stderr,
	}
	if _, err := closing.Run(context.Background(), c.Factory, opts); err != nil {
		return Refuse("close: %v", err)
	}
	return nil
}

func runMetricsInProcess(env Env) func(context.Context, string) (string, error) {
	return func(_ context.Context, dir string) (string, error) {
		var outBuf, errBuf bytes.Buffer
		subEnv := Env{
			Args:   []string{"metrics", "--factory", dir},
			Stdout: &outBuf,
			Stderr: &errBuf,
			Stdin:  strings.NewReader(""),
			Exe:    env.Exe,
			Now:    env.Now,
			Herdr:  env.Herdr,
			Zone:   env.Zone,
		}
		if code := Main(subEnv); code != 0 {
			msg := strings.TrimSpace(errBuf.String())
			if msg == "" {
				msg = fmt.Sprintf("status %d", code)
			}
			return "", errors.New(msg)
		}
		return outBuf.String(), nil
	}
}
