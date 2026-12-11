package cli

// Who may run what. This one table gives both the refusals of the commands and
// the lists of `factory help`.

import (
	"os"
	"strings"
)

const (
	orchestrator = "orchestrator"
	specRole     = "spec"
	reviewer     = "reviewer"
	tester       = "tester"

	holder = "the holder" // the agent that holds the open step of the scope
	anyone = "anyone"
)

// roles are the roles that `factory help` knows.
var roles = []string{orchestrator, specRole, "implementer", reviewer, tester, assistant}

var permissions = map[string][]string{
	"item add":             {orchestrator},
	"assign":               {orchestrator},
	"done":                 {holder},
	"blocked":              {holder},
	"paused":               {holder},
	"note":                 {anyone},
	"signal":               {anyone},
	"review submit":        {reviewer},
	"finding leave":        {reviewer, orchestrator},
	"ask":                  {orchestrator},
	"answer":               {assistant},
	"decide":               {assistant},
	"drop":                 {orchestrator},
	"hold":                 {assistant, orchestrator},
	"resume":               {assistant, orchestrator},
	"approve":              {assistant, specRole},
	"merge request":        {orchestrator},
	"merge done":           {assistant},
	"delivery merged":      {assistant},
	"inbox":                {anyone},
	"wait":                 {anyone},
	"show":                 {anyone},
	"status":               {anyone},
	"view":                 {anyone},
	"metrics":              {anyone},
	"preflight":            {anyone},
	"validate-ci":          {anyone},
	"lock":                 {anyone},
	"close":                {assistant},
	"worktree main":        {orchestrator, assistant},
	"worktree add":         {orchestrator, assistant},
	"worktree integration": {orchestrator, assistant},
	"worktree list":        {orchestrator, assistant},
	"notify":               {orchestrator, assistant},
	"agents up":            {assistant},
	"agents add":           {assistant},
	"agents remove":        {assistant},
	"agents list":          {anyone},
	"agents kinds":         {assistant},
	"init":                 {assistant},
	"help":                 {anyone},
}

// admits says whether some actor of a role may run a command. Any agent of the
// factory can be given a step, and the assistant none.
func admits(command, role string) bool {
	for _, admitted := range permissions[command] {
		switch {
		case admitted == anyone, admitted == role, admitted == holder && role != assistant:
			return true
		}
	}
	return false
}

// caller resolves who runs a command and refuses an actor whose role may not
// run it. The commands of a holder check the holder against the state.
func (c *Context) caller(command string) error {
	if err := c.resolveActor(); err != nil {
		return err
	}
	admitted := permissions[command]
	for _, a := range admitted {
		switch {
		case a == anyone, a == holder:
			return nil
		case a == assistant && c.actor.name == assistant:
			return nil
		case a != assistant && c.actor.name != assistant && c.actor.role == a:
			return nil
		}
	}
	who := strings.Join(admitted, " or ")
	if who != assistant {
		who = "the " + who
	} else {
		who = "the " + assistant
	}
	return RefuseNext(c.help(), "factory %s: only %s runs it, and you are %s", command, who, c.actor.name)
}

// helpOfPane is help for a command that only reads, which does not resolve the
// actor and so never asks Herdr: the role comes from the two files, and a pane
// that no row names has none.
func (c *Context) helpOfPane() string {
	name := assistant
	if pane := os.Getenv("HERDR_PANE_ID"); pane != "" {
		found, err := c.rowOfPane(pane)
		if err != nil || found == "" {
			return "factory --help"
		}
		name = found
	}
	role, err := c.roleOf(name)
	if err != nil || !contains(roles, role) {
		return "factory --help"
	}
	return "factory help " + role
}

// help is the command that lists what the caller may run.
func (c *Context) help() string {
	if c.actor == nil && c.resolveActor() != nil {
		return "factory --help"
	}
	for _, role := range roles {
		if c.actor.role == role {
			return "factory help " + role
		}
	}
	return "factory --help"
}
