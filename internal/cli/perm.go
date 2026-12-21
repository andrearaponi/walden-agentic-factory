package cli

// Who may run what. Each command declares its own Roles when it registers;
// those Roles drive both the refusals of the commands and `factory help`.

import (
	"os"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const (
	orchestrator = "orchestrator"
	specRole     = "spec"
	implementer  = "implementer"
	reviewer     = "reviewer"
	tester       = "tester"

	holder = "the holder" // the agent that holds the open step of the scope
	anyone = "anyone"
)

// roles are the roles that `factory help` knows.
var roles = []string{orchestrator, specRole, implementer, reviewer, tester, assistant}

func rolesOf(command string) []string {
	if c := findCommand(command); c != nil {
		return c.Roles
	}
	return nil
}

// admitsRoles says whether some actor of a role may run a command with these
// admitted roles. Any agent of the factory can be given a step, and the
// assistant none.
func admitsRoles(admitted []string, role string) bool {
	for _, a := range admitted {
		switch {
		case a == anyone, a == role, a == holder && role != assistant:
			return true
		}
	}
	return false
}

// caller resolves who runs a command and refuses an actor whose role may not
// run it. The commands of a holder check the holder against the state.
func (c *Context) caller(command string) error {
	if err := c.resolveActor(command); err != nil {
		return err
	}
	admitted := rolesOf(command)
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
	who := "the " + strings.Join(admitted, " or ")
	return RefuseNext(c.help(), "factory %s: only %s runs it, and you are %s", command, who, c.actor.name)
}

// localHelp suggests a role without making an identity RPC or granting authority.
func (c *Context) localHelp() string {
	if !herdr.InTerminal() {
		return "factory help assistant"
	}
	f, err := roundpkg.Open(c.Factory)
	if err != nil {
		return "factory --help"
	}
	r, err := f.Terminals()
	if err != nil {
		return "factory --help"
	}
	worker, ok := r.Worker(os.Getenv("HC_TERMINAL_ID"), os.Getenv(herdr.LaunchEnv))
	if !ok || worker == assistant {
		return "factory --help"
	}
	name := worker
	role, err := c.roleOf(name)
	if err != nil || !contains(roles, role) {
		return "factory --help"
	}
	return "factory help " + role
}

// help is the command that lists what the caller may run.
func (c *Context) help() string {
	if c.actor == nil && c.resolveActor("") != nil {
		return "factory --help"
	}
	for _, role := range roles {
		if c.actor.role == role {
			return "factory help " + role
		}
	}
	return "factory --help"
}
