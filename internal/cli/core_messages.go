package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/agents"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

var agentsSendCommand = Command{
	Path:    []string{"agents", "send"},
	Usage:   "agents send <name> (--text <message> | --control <command>) [--factory <folder>]",
	Help:    "Submit work or one literal CLI control to a registered Core worker.",
	Roles:   []string{assistant, orchestrator},
	Example: `factory agents send spec --text "Read the board."`,
	Args:    [2]int{1, 1},
	Flags: func(fs *flag.FlagSet) {
		fs.Var(new(list), "text", "a work instruction, not a slash command")
		fs.Var(new(list), "control", "pi: /new or /name <full name>. Claude Code: /clear or /usage")
	},
	Run: func(c *Context) error {
		work, controls := c.repeated("text"), c.repeated("control")
		if len(work)+len(controls) != 1 {
			return Wrong("give exactly one --text or --control")
		}
		mode := directWork
		text := ""
		if len(controls) == 1 {
			mode = directControl
			text = controls[0]
		} else {
			text = work[0]
		}
		if strings.TrimSpace(text) == "" {
			return Wrong("give a nonempty message or control")
		}
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return Refuse("agents send: invalid message text")
		}
		if mode == directWork && strings.HasPrefix(strings.TrimSpace(text), "/") {
			return Refuse("agents send: use --control for a slash command")
		}
		return c.directAgent("agents send", func(ctx context.Context) error {
			return c.corePrompt(ctx, c.arg(0), text, mode)
		})
	},
}

var agentsReadCommand = Command{
	Path:    []string{"agents", "read"},
	Usage:   "agents read <name> [--factory <folder>]",
	Help:    "Print a registered worker's visible Core screen without typing or scrolling.",
	Roles:   []string{assistant, orchestrator},
	Example: `factory agents read reviewer`,
	Args:    [2]int{1, 1},
	Run: func(c *Context) error {
		var screen herdr.Screen
		err := c.directAgent("agents read", func(ctx context.Context) error {
			r, err := c.openRecipient(ctx, c.arg(0), "terminal.read", true)
			if err != nil {
				return err
			}
			defer r.close()
			screen, err = r.target.Read(ctx)
			return err
		})
		if err != nil {
			return err
		}
		if !screen.Complete {
			c.warn("screen of %s is incomplete", c.arg(0))
		}
		_, err = fmt.Fprintln(c.Env.Stdout, strings.TrimSuffix(screen.Text, "\n"))
		return err
	},
}

// Direct commands share one budget for the caller, target, and action. They
// never append or mark a board event. Board prompts use the cursor path.
func (c *Context) directAgent(command string, action func(context.Context) error) error {
	_, err := within(c, herdrLimit, func(ctx context.Context) (struct{}, error) {
		if err := c.useCoreActor(herdr.Identify(ctx, c.Env.Herdr, c.Factory)); err != nil {
			return struct{}{}, err
		}
		if err := c.caller(command); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, action(ctx)
	})
	var next *refusalNext
	if err == nil || errors.As(err, &next) {
		return err
	}
	return RefuseNext("factory agents list", "factory %s %s: %v", command, c.arg(0), err)
}

type recipient struct {
	name, kind string
	target     *herdr.Target
	close      func()
}

func (c *Context) openRecipient(ctx context.Context, name, method string, short bool) (recipient, error) {
	f, err := roundpkg.Open(c.Factory)
	if err != nil {
		return recipient{}, err
	}
	r, err := f.Terminals()
	if err != nil {
		return recipient{}, err
	}
	if r == nil {
		return recipient{}, herdr.ErrUnverified
	}
	if c.coreID != "" && r.CoreID != c.coreID {
		return recipient{}, herdr.ErrWrongCore
	}
	if short {
		name, err = agents.RegisteredName(f, r, name)
		if err != nil {
			return recipient{}, err
		}
	}
	l, ok := r.Members[name]
	if !ok || l.Phase == roundpkg.Reserved {
		return recipient{}, herdr.ErrUnverified
	}
	s, err := c.Env.Herdr.Open(ctx, herdr.OpenOptions{CoreID: r.CoreID, Required: []string{"terminal.get", method}})
	if err != nil {
		return recipient{}, err
	}
	p, err := herdr.PinRegistration(s, f, r, name)
	if err != nil {
		s.Close()
		return recipient{}, err
	}
	return recipient{name: name, kind: l.Kind, target: p, close: s.Close}, nil
}

type promptMode int

const (
	boardPrompt promptMode = iota
	directWork
	directControl
)

func (r recipient) allows(text string) bool {
	switch r.kind {
	case "pi":
		return text == "/new" || text == "/name "+r.name
	case "claude":
		return text == "/clear" || text == "/usage"
	}
	return false
}

func (c *Context) corePrompt(ctx context.Context, name, text string, mode promptMode) error {
	// The addressee on a board event is already a full name. Never expand
	// it into a different member if its original registration disappeared.
	r, err := c.openRecipient(ctx, name, "terminal.send", mode != boardPrompt)
	if err != nil {
		return err
	}
	defer r.close()
	kind := herdr.Work
	if mode == directControl {
		if !r.allows(text) {
			return fmt.Errorf("unsupported control for %s", r.name)
		}
		kind = herdr.Control
	}
	reply, err := r.target.Send(ctx, text, kind)
	if err != nil {
		return err
	}
	if kind == herdr.Work && !reply.Confirmed() {
		return errors.New("activity not confirmed; inspect before resending")
	}
	return nil
}
