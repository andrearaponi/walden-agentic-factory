package cli

// The prompts and notifications through Herdr. They are sent after the append
// has returned, so after the lock of the log is released. The event stands
// whatever happens to them: a Herdr that cannot send gives a warning.
//
// A prompt goes under the cursor lock of its addressee. A running wait of that
// agent will print the events, so it gets no prompt; a delivered prompt is
// recorded, so that no later wait or inbox shows its events again.

import (
	"context"
	"fmt"
	"time"
)

// cursorLimit is how long a prompt waits for the lock of its addressee.
const cursorLimit = 10 * time.Second

// deliver sends the prompt for the events of this call to an agent that they
// concern. The text starts with a fixed word, so Herdr cannot read it as an
// option.
func (c *Context) deliver(to, text string) {
	store := c.store()
	locked, err := store.Lock(to, cursorLimit, c.Env.After)
	if err == nil {
		defer locked.Unlock()
		if _, running, _ := locked.Running(); running {
			return
		}
	}
	sent := c.send(fmt.Sprintf("prompt %s with %q", to, text), func(ctx context.Context) error {
		return c.Env.Herdr.Prompt(ctx, to, text)
	})

	// Without the lock the prompt is sent all the same: an agent that gets an
	// event twice is better than one that never gets it.
	var record error
	if sent {
		for _, e := range c.written {
			if record = store.AddPrompted(to, e.Seq); record != nil {
				break
			}
		}
	}
	switch {
	case err != nil && record != nil:
		c.warn("the prompt to %s went without the lock %s (%v), and %s could not be written: %v",
			to, store.LockFile(to), err, store.PromptedFile(to), record)
	case err != nil:
		c.warn("the prompt to %s went without the lock %s: %v", to, store.LockFile(to), err)
	case record != nil:
		c.warn("%s could not be written, so %s will be shown these events again: %v", store.PromptedFile(to), to, record)
	}
}

// notify shows a notification for someone who has no pane to prompt.
func (c *Context) notify(who, title, body string) {
	c.send(fmt.Sprintf("notify %s of %q", who, body), func(ctx context.Context) error {
		return c.Env.Herdr.Notify(ctx, title, body)
	})
}

// send makes a call to Herdr and says whether Herdr took it.
func (c *Context) send(what string, call func(context.Context) error) bool {
	_, err := within(c, herdrLimit, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, call(ctx)
	})
	if err != nil {
		c.warn("could not %s: %v", what, err)
	}
	return err == nil
}

func (c *Context) warn(format string, a ...any) {
	c.warnings = append(c.warnings, fmt.Sprintf("factory: warning: "+format, a...))
}
