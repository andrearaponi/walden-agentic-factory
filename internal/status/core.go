package status

import (
	"context"
	"fmt"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// The same formatting and ownership rules apply to a one-shot list and the
// service's immutable snapshot. Even an unavailable snapshot is authoritative:
// sampling must not open another connection or fall back to stale data.
func (d *Data) coreAgents(ctx context.Context, f *round.Folder, team []round.TeamMember, opts Options, after func(time.Duration) <-chan time.Time) error {
	var p herdr.Projection
	r, err := f.Terminals()
	if err == nil {
		if opts.Projection != nil {
			p = *opts.Projection
		} else {
			p, err = herdr.ReadProjection(ctx, herdr.Default(opts.Herdr), r, herdrTimeout, after)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	d.Herdr = err == nil && p.Matches(r)
	for _, row := range team {
		a := Agent{Name: row.Name, Role: row.Role, Status: "?"}
		if d.Herdr {
			m := p.Member(row.Name)
			var l round.Launch
			if r != nil {
				l = r.Members[row.Name]
			}
			c := p.Condition(row.Name)
			cause := herdr.Cause(row.Name, m.Address, c)
			switch {
			case m.LaunchID != l.ID || m.Address != l.Address:
				// The sampler raced a registration change. Wait for the next join.
			case m.Presence == herdr.Pending || m.Presence == herdr.Unavailable:
				// A candidate for an unresolved launch is not a confirmed conflict.
			case p.Conflict(row.Name) != "":
				a.Status, a.TakenByPane = "not running", p.Conflict(row.Name)
				d.Attention = append(d.Attention, fmt.Sprintf("%s: another terminal has this name; it is not this factory's", a.Name))
			case cause != "":
				a.Cause, a.ShortCause, a.Word = cause, herdr.ShortCause(c), c.Word
				a.condition, a.ready = c, l.Phase == round.Ready
				if c.State != herdr.Kept && c.State != herdr.Unverified {
					a.Status = "not running"
				}
			case m.Presence == herdr.Live && r.ReadyMember(row):
				a.Status = m.Status
				switch m.Status {
				case "blocked":
					d.Attention = append(d.Attention, fmt.Sprintf("%s is blocked: inspect it with factory agents read %s", a.Name, a.Name))
				case "error":
					d.Attention = append(d.Attention, fmt.Sprintf("%s is in error: inspect it with factory agents read %s", a.Name, a.Name))
				}
			case m.Presence == herdr.Absent || m.Presence == herdr.Finished:
				a.Status = "not running"
			}
		}
		d.Agents = append(d.Agents, a)
	}
	return nil
}
