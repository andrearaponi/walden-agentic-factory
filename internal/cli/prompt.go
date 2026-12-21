package cli

// Prompts are sent after the append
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

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// cursorLimit is how long a prompt waits for the lock of its addressee.
const cursorLimit = 10 * time.Second

// deliver sends the prompt for the events of this call to an agent that they
// concern. The event is already durable.
func (c *Context) deliver(to, text string) {
	pending := c.written
	store := c.store()
	locked, err := store.Lock(to, cursorLimit, c.Env.After)
	if err == nil {
		defer locked.Unlock()
		if _, running, _ := locked.Running(); running {
			return
		}
		// A wait or inbox can print the event and finish between the
		// append and this lock. A failed read is not proof of delivery.
		if cursor, readErr := locked.Cursor(); readErr == nil {
			pending = c.pendingPromptEvents(cursor)
			if len(pending) == 0 {
				return
			}
		}
	}
	// Keep the original board message in the sender's local warning.
	// Core may have received it even when we have no confirmation.
	what := fmt.Sprintf("confirm prompt to %s with %q (check factory inbox before resending)", to, text)
	sent := c.send(what, func(ctx context.Context) error {
		return c.corePrompt(ctx, to, text, boardPrompt)
	})

	// Without the lock the prompt is sent all the same: an agent that gets an
	// event twice is better than one that never gets it.
	var record error
	if sent {
		for _, e := range pending {
			if record = store.AddPrompted(to, e.Seq); record != nil {
				break
			}
		}
	}
	switch {
	case err != nil && !sent:
		c.warn("could not lock %s for the prompt to %s: %v", store.LockFile(to), to, err)
	case err != nil && record != nil:
		c.warn("the prompt to %s went without the lock %s (%v), and %s could not be written: %v",
			to, store.LockFile(to), err, store.PromptedFile(to), record)
	case err != nil:
		c.warn("the prompt to %s went without the lock %s: %v", to, store.LockFile(to), err)
	case record != nil:
		c.warn("%s could not be written, so %s will be shown these events again: %v", store.PromptedFile(to), to, record)
	}
}

// An approval and its answers share a prompt. The recipient may have
// consumed only a prefix of those writes. Keep the rest in log order.
func (c *Context) pendingPromptEvents(cursor int64) []board.Event {
	pending := c.written
	if len(pending) > 0 && cursor > pending[len(pending)-1].Seq {
		// Only a later append can explain this cursor. Don't suppress a
		// prompt on the strength of a cursor past the end of the log.
		_, state, err := c.state()
		if err != nil || cursor > state.LastSeq {
			return pending
		}
	}
	for len(pending) > 0 && pending[0].Seq <= cursor {
		pending = pending[1:]
	}
	return pending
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
