package cli

import (
	"github.com/andrearaponi/walden-agentic-factory/internal/metrics"
)

func init() {
	register(Command{
		Path:    []string{"metrics"},
		Usage:   "metrics [--factory <folder>]",
		Help:    "Print the numbers of the round as Markdown.",
		Args:    [2]int{0, 0},
		Roles:   []string{anyone},
		Example: `factory metrics`,
		Order:   290,
		Run:     runMetrics,
	})
}

func runMetrics(c *Context) error {
	rep, err := metrics.Read(c.Factory)
	if err != nil {
		return Refuse("factory metrics: %v", err)
	}
	if err := metrics.Format(c.Env.Stdout, rep, metrics.Options{Zone: c.Env.Zone}); err != nil {
		return Refuse("factory metrics: %v", err)
	}
	return nil
}
