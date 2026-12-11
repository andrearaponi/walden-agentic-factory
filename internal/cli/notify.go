package cli

import (
	"github.com/andrearaponi/walden-agentic-factory/internal/notify"
)

var notifyCommand = Command{
	Path:  []string{"notify"},
	Usage: "notify <title> [<body>] [--factory <folder>]",
	Help:  "Notify the operator through Herdr, desktop notification, or bell.",
	Args:  [2]int{1, 2},
	Run: func(c *Context) error {
		title := c.Args[0]
		if title == "" {
			return Wrong("title must not be empty")
		}
		body := ""
		if len(c.Args) > 1 {
			body = c.Args[1]
		}
		err := notify.Send(notify.Options{
			Factory: c.Factory,
			Title:   title,
			Body:    body,
			Stdout:  c.Env.Stdout,
			Stderr:  c.Env.Stderr,
			Now:     c.Env.Now,
			Zone:    c.Env.Zone,
			After:   c.Env.After,
			Herdr:   c.Env.Herdr,
			Desktop: c.Env.Desktop,
		})
		if err != nil {
			return Refuse("%v", err)
		}
		return nil
	},
}
