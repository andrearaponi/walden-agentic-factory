package cli

// The prompts and notifications through Herdr. They are sent after the append
// has returned, so after the lock of the log is released. The event stands
// whatever happens to them: a Herdr that cannot send gives a warning.

import (
	"context"
	"fmt"
)

// prompt sends a text to an agent. The text starts with a fixed word, so Herdr
// cannot read it as an option.
func (c *Context) prompt(agent, text string) {
	c.send(fmt.Sprintf("prompt %s with %q", agent, text), func(ctx context.Context) error {
		return c.Env.Herdr.Prompt(ctx, agent, text)
	})
}

// notify shows a notification for someone who has no pane to prompt.
func (c *Context) notify(who, title, body string) {
	c.send(fmt.Sprintf("notify %s of %q", who, body), func(ctx context.Context) error {
		return c.Env.Herdr.Notify(ctx, title, body)
	})
}

func (c *Context) send(what string, call func(context.Context) error) {
	_, err := within(c, herdrLimit, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, call(ctx)
	})
	if err != nil {
		c.warnings = append(c.warnings, fmt.Sprintf("factory: warning: could not %s: %v", what, err))
	}
}
