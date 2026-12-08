package cli

// Who runs a command: the agent of the pane of the caller, or the assistant.
// The two files are read at each call. The guard is against mistakes, not
// against an agent that sets HERDR_PANE_ID to another pane.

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
	done := make(chan answer, 1)
	go func() {
		value, err := call(ctx)
		done <- answer{value, err}
	}()
	select {
	case a := <-done:
		return a.value, a.err
	case <-c.Env.After(limit):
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
func (c *Context) resolveActor() error {
	name, err := c.paneAgent()
	if err != nil {
		return err
	}
	role, err := c.roleOf(name)
	if err != nil {
		return err
	}
	c.actor = &actor{name: name, role: role}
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

// rowOfPane is the agent that state/panes.tsv names for a pane, or nothing.
func (c *Context) rowOfPane(pane string) (string, error) {
	rows, err := c.rows("state", "panes.tsv")
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		if len(row) >= 2 && row[1] == pane && row[0] != "" {
			return row[0], nil
		}
	}
	return "", nil
}

// paneAgent is the name of the agent of the pane of the caller. A pane that no
// row of state/panes.tsv names is the assistant's, unless Herdr names an agent
// in it: another factory's, or one whose row is stale.
func (c *Context) paneAgent() (string, error) {
	pane := os.Getenv("HERDR_PANE_ID")
	if pane == "" {
		return assistant, nil
	}
	if name, err := c.rowOfPane(pane); err != nil || name != "" {
		return name, err
	}
	agents, err := within(c, herdrLimit, func(ctx context.Context) ([]herdr.Agent, error) {
		return c.Env.Herdr.Agents(ctx)
	})
	if err != nil {
		return assistant, nil
	}
	for _, a := range agents {
		if a.PaneID == pane && a.Name != "" {
			return "", RefuseNext("factory --help",
				"factory: this pane runs %s, which state/panes.tsv does not name: it is not an agent of this factory", a.Name)
		}
	}
	return assistant, nil
}
