package cli

// Identify the caller once per command. This prevents mistakes, not forgery
// by another process with the same account.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

const assistant = "assistant"

// actor is who runs a command that writes. The role is empty for an agent that
// has no row in team.tsv.
type actor struct{ name, role string }

// member is a row of team.tsv.
type member struct{ name, role string }

// The time limits of the calls to Herdr and of the status of Walden.
const (
	herdrLimit  = 10 * time.Second
	waldenLimit = 30 * time.Second
)

var errTooLate = errors.New("no answer in time")

// within makes a call to an outside program with a time limit on the clock of
// Env.After. A call that is late is cancelled, which ends its process.
func within[T any](c *Context, limit time.Duration, call func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type answer struct {
		value T
		err   error
	}
	// Arm the budget before the first RPC, even on a controlled clock.
	late := c.Env.After(limit)
	done := make(chan answer, 1)
	go func() {
		value, err := call(ctx)
		done <- answer{value, err}
	}()
	select {
	case a := <-done:
		return a.value, a.err
	case <-late:
		cancel()
		<-done
		var none T
		return none, errTooLate
	}
}

// rows reads the lines of a file of TAB-separated columns. A line that starts
// with # is not a row, and a file that does not exist has none.
func (c *Context) rows(name ...string) ([][]string, error) {
	content, err := os.ReadFile(filepath.Join(append([]string{c.Factory}, name...)...))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, line := range strings.Split(string(content), "\n") {
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		columns := strings.Split(line, "\t")
		for i := range columns {
			columns[i] = strings.TrimSpace(columns[i])
		}
		rows = append(rows, columns)
	}
	return rows, nil
}

// team is the agents of the factory, in the order of team.tsv.
func (c *Context) team() ([]member, error) {
	rows, err := c.rows("team.tsv")
	var team []member
	for _, row := range rows {
		if len(row) >= 2 && row[0] != "" {
			team = append(team, member{name: row[0], role: row[1]})
		}
	}
	return team, err
}

// resolveActor finds who runs the command, and keeps it.
func (c *Context) resolveActor(command string) error {
	if c.actor != nil || c.actorErr != nil {
		return c.actorErr
	}

	if !herdr.InTerminal() {
		return c.useCoreActor(herdr.Caller{}, nil)
	}
	return c.useCoreActor(within(c, herdrLimit, func(ctx context.Context) (herdr.Caller, error) {
		return c.identify(ctx, command)
	}))
}

// Only senders keep a control connection across the permission check.
// In particular, a wait or service must not hold an idle connector.
func (c *Context) identify(ctx context.Context, command string) (herdr.Caller, error) {
	switch command {
	case "assign", "answer", "approve", "agents send":
		return c.control.Identify(ctx, c.Env.Herdr, c.Factory)
	default:
		return herdr.Identify(ctx, c.Env.Herdr, c.Factory)
	}
}

func (c *Context) useCoreActor(who herdr.Caller, err error) error {
	if err != nil {
		c.actorErr = RefuseNext("factory --help", "factory: cannot verify Core caller identity: %v", err)
		return c.actorErr
	}
	c.coreID = who.CoreID
	if who.Name == "" {
		who.Name, who.Role = assistant, assistant
	}
	c.actor = &actor{name: who.Name, role: who.Role}
	return nil
}

// roleOf is the role of an actor: the assistant's own, or the one of its row of
// team.tsv, or none.
func (c *Context) roleOf(name string) (string, error) {
	if name == assistant {
		return assistant, nil
	}
	team, err := c.team()
	if err != nil {
		return "", err
	}
	for _, m := range team {
		if m.name == name {
			return m.role, nil
		}
	}
	return "", nil
}
