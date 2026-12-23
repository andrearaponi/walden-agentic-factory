package closing

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Inspect every current launch, not just enabled team rows. A failed add can
// leave a live worker with no row. History is for attribution, not protection.
func checkCoreAgents(ctx context.Context, f *round.Folder, opts Options, lockErr error) agentsState {
	s := agentsState{claude: []string{}}
	r, err := f.Terminals()
	if err != nil {
		s.reason = fmt.Sprintf("cannot verify terminal registrations: %v", err)
		return s
	}
	if r != nil {
		for name := range r.Members {
			s.recorded = append(s.recorded, name)
		}
		sort.Strings(s.recorded)
		for _, name := range s.recorded {
			if r.Members[name].Kind == "claude" {
				s.claude = append(s.claude, name)
			}
		}
	}
	if lockErr != nil {
		s.reason = fmt.Sprintf("%v; retry after the team change", lockErr)
		return s
	}
	if len(s.recorded) == 0 {
		s.known = true
		return s
	}
	view, err := herdr.ReadProjection(ctx, herdr.Default(opts.Herdr), r, herdrTimeout, opts.After)
	if err != nil {
		cause := err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			cause = "no answer in 20 s"
		}
		s.reason = fmt.Sprintf("Herdr could not be asked whether the registered agents (%s) run: %s", strings.Join(s.recorded, ", "), cause)
		return s
	}
	var causes strings.Builder
	for _, name := range s.recorded {
		before := len(s.unresolved)
		switch view.Member(name).Presence {
		case herdr.Absent, herdr.Finished:
			// A foreign owner of the name is not this launch. An ended record
			// that keep holds is still in Core, so it stays unresolved.
			if view.Condition(name).Keep {
				s.unresolved = append(s.unresolved, name)
			}
		case herdr.Live:
			s.running = append(s.running, name)
		default:
			s.unresolved = append(s.unresolved, name)
		}
		if len(s.unresolved) == before {
			continue
		}
		c := view.Condition(name)
		if cause := herdr.Cause(name, view.Member(name).Address, c); cause != "" {
			fmt.Fprintf(&causes, ". %s", cause)
			if step := herdr.RemoveStep(name, c); step != "" {
				fmt.Fprintf(&causes, ". %s", strings.TrimSuffix(step, "."))
			}
		}
	}
	s.known = len(s.unresolved) == 0
	if !s.known {
		s.reason = fmt.Sprintf("unresolved Core registrations (%s); inspect them with bin/factory agents list", strings.Join(s.unresolved, ", ")) + causes.String()
	}
	return s
}
