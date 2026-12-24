package agents

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func (b *batch) save() error {
	if hook := b.opts.BeforeWrite; hook != nil {
		if err := hook(filepath.Join(b.folder.RealDir, "state", "terminals.json")); err != nil {
			return err
		}
	}
	return b.lock.Save(b.reg)
}

// A manual team edit can race a slow interactive startup, even though the
// round lock excludes other lifecycle commands. Do not overwrite that edit.
func (b *batch) writeTeam(lines []string) error {
	path := filepath.Join(b.folder.RealDir, "team.tsv")
	if hook := b.opts.BeforeWrite; hook != nil {
		if err := hook(path); err != nil {
			return err
		}
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if string(current) != strings.Join(b.team.Lines, "\n") {
		return errors.New("team.tsv changed during the operation")
	}
	return WriteTeam(b.folder.RealDir, lines)
}

func startCore(ctx context.Context, o Options, name, like string) error {
	b, err := preflight(ctx, o, name, like, false)
	if err != nil {
		return err
	}
	err = b.startAll(ctx)
	if err != nil {
		b.takeOut(ctx)
	}
	if err == nil && name == "" {
		b.roster(o.within(ctx, coreCheckLimit, b.refresh))
	}
	b.close()
	if err != nil {
		return err
	}
	// The service is a start of its own, and would record the choice of this
	// one: it is made only after this start has recorded its success.
	if name == "" && (b.start.step == nil || b.start.succeeded) {
		launchServe(ctx, b.folder.Dir, o)
	}
	return nil
}

func (b *batch) startAll(ctx context.Context) error {
	if b.reg == nil {
		r, err := b.lock.Load(b.session.CoreID())
		if err != nil {
			return err
		}
		b.reg = r
	}
	// Who is present is read before the first reservation changes the register.
	b.start.present, _ = b.present(ctx)
	for i, p := range b.plans {
		b.start.last = i == len(b.plans)-1
		name := p.row.Name
		if err := ctx.Err(); err != nil {
			return err
		}
		previous := b.reg.Members[name].ID
		if err := b.startOne(ctx, p); err != nil {
			// A start that is not admitted has launched nothing.
			var refused notAdmitted
			if errors.As(err, &refused) {
				return refused.error
			}
			l := b.reg.Members[name]
			if l.ID == previous {
				// Failure before reservation must not name the old launch.
				l = round.Launch{}
			}
			detail := ""
			if l.Address != "" {
				detail = " in " + l.Address
			} else if l.ID != "" {
				detail = " (launch " + l.ID + ")"
			}
			emitLifecycle(b.folder.Dir, b.opts, "start-failed", "ERROR", name, &p.row, l.Address)
			return fmt.Errorf("could not start %s%s: %w; inspect with factory agents list", name, detail, unstopped{err})
		}
		address := b.reg.Members[name].Address
		fmt.Fprintf(b.opts.stdout(), "started  %-26s %-13s %s\n", name, p.row.Role, address)
		emitLifecycle(b.folder.Dir, b.opts, "start", "INFO", name, &p.row, address)
	}
	return nil
}

// unstopped is an error whose text goes on in the sentence that wraps it, so it
// ends without its full stop.
type unstopped struct{ error }

func (u unstopped) Error() string { return strings.TrimSuffix(u.error.Error(), ".") }
func (u unstopped) Unwrap() error { return u.error }

func (b *batch) startOne(ctx context.Context, p launchPlan) error {
	name := p.row.Name
	// Preflight only allows a new attempt after confirmed absence. Archive
	// the prior interval in the same write as the replacement reservation.
	if old, ok := b.reg.Members[name]; ok {
		var end uint64
		for _, t := range b.records {
			if t.Address == old.Address {
				end = t.FinishedMS
				break
			}
		}
		if err := b.reg.Retire(name, end); err != nil {
			return err
		}
	}
	l, err := b.reg.Reserve(name, p.row.Role, p.row.Kind, p.argv[0])
	if err != nil {
		return err
	}
	if err := p.settings.write(); err != nil {
		return err
	}
	filter := herdr.Filter{LaunchID: l.ID}
	stream, err := herdr.OpenStream(ctx, b.opts.Herdr, herdr.StreamOptions{
		CoreID: b.reg.CoreID, Filter: filter, Now: b.opts.now(), After: b.opts.after(),
	})
	if err != nil {
		return err
	}
	defer stream.Close()
	if len(stream.Initial.Terminals) != 0 || len(stream.Initial.Invalid) != 0 {
		return errors.New("launch label already in use")
	}
	reducer, err := herdr.NewReducer(b.reg.CoreID, filter, stream.Initial, b.reg)
	if err != nil {
		return err
	}
	// The last step comes after every refusal and just before the first launch
	// is registered; the start lock is free again when the last one is.
	if err := b.lastStep(ctx); err != nil {
		return notAdmitted{err}
	}
	if err := b.save(); err != nil {
		return err
	}
	if b.start.last {
		b.start.step.Release()
	}
	request := herdr.RunRequest{Name: name, CWD: b.folder.RealDir, Argv: p.argv, RoundID: b.reg.RoundID, LaunchID: l.ID, ClaudeConfigDir: p.claudeDir}
	deadline := b.opts.now()().Add(StartTimeout)
	err = b.opts.within(ctx, StartTimeout, func(call context.Context) error {
		record, err := b.session.Run(call, request)
		if err != nil {
			// Only an explicit rejection before creation permits another
			// attempt. A lost reply or a spawn timeout is not such evidence.
			var rpc *herdr.RPCError
			if errors.As(err, &rpc) && (rpc.Kind == "name_taken" || rpc.Kind == "invalid_params" || rpc.Kind == "invalid_template") {
				delete(b.reg.Members, name)
				return errors.Join(err, b.save())
			}
			return err
		}
		if err := b.bind(name, record); err != nil {
			return err
		}
		if record.State != "live" || record.Status == "blocked" || record.Status == "error" {
			return fmt.Errorf("program %s (%s) before readiness", record.State, record.Status)
		}
		return b.awaitReady(call, name, stream, reducer)
	})
	if errors.Is(err, context.DeadlineExceeded) || !b.opts.now()().Before(deadline) {
		return fmt.Errorf("not ready in 180 seconds: %w", context.DeadlineExceeded)
	}
	if err != nil {
		return err
	}
	if p.fallback != "" {
		err = b.opts.within(ctx, coreCheckLimit, func(call context.Context) error {
			target, err := herdr.PinTarget(b.session, b.folder, name)
			if err != nil {
				return err
			}
			sent, err := target.Send(call, p.fallback, herdr.FallbackRole)
			if err != nil {
				return err
			}
			if !sent.Confirmed() {
				return errors.New("role prompt unconfirmed; do not resend automatically")
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	l = b.reg.Members[name]
	l.Phase = round.Ready
	l.VerifiedMS = max(l.VerifiedMS, b.verifiedMS())
	b.reg.Members[name] = l
	if err := b.save(); err != nil {
		return err
	}
	b.succeed()
	if b.edit != nil {
		return b.writeTeam(b.edit)
	}
	return nil
}

func (b *batch) verifiedMS() uint64 { return uint64(max(int64(0), b.opts.now()().UnixMilli())) }

func (b *batch) bind(name string, t herdr.Terminal) error {
	l, err := herdr.Bind(b.session.CoreID(), b.reg, name, t, b.verifiedMS())
	if err != nil {
		return err
	}
	b.reg.Members[name] = l
	return b.save()
}

// Use the ordered stream, not the latest screen or a single get: a block
// followed by idle may already have happened before terminal.run replied.
func (b *batch) awaitReady(ctx context.Context, name string, stream *herdr.Stream, reducer *herdr.Reducer) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case event, ok := <-stream.Events:
			if !ok {
				return stream.Err()
			}
			changed, err := reducer.Apply(event, b.reg)
			if err != nil {
				return err
			}
			if !changed {
				continue
			}
			view, err := reducer.View(b.reg)
			if err != nil {
				return err
			}
			m := view.Member(name)
			switch m.Presence {
			case herdr.Pending:
				continue
			case herdr.Live:
			case herdr.Finished, herdr.Absent:
				return errors.New("program exited before readiness")
			default:
				return view.Refusal(name, false)
			}
			switch m.Status {
			case "error", "blocked":
				return fmt.Errorf("agent %s before readiness", m.Status)
			case "idle", "done":
				target, err := herdr.PinTarget(b.session, b.folder, name)
				if err != nil {
					return err
				}
				fresh, err := target.Inspect(ctx)
				if err != nil {
					return err
				}
				if fresh.State != "live" {
					return errors.New("program exited before readiness")
				}
				switch fresh.Status {
				case "idle", "done":
					return stream.Err()
				case "blocked", "error":
					return fmt.Errorf("agent %s before readiness", fresh.Status)
				}
			}
		}
	}
}
