package agents

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func (b *batch) refresh(ctx context.Context) error {
	records, err := b.session.List(ctx, true)
	if err != nil {
		return fmt.Errorf("hc terminal.list: %w", err)
	}
	view, err := herdr.Project(b.session.CoreID(), b.reg, herdr.Snapshot{Terminals: records})
	if err != nil {
		return err
	}
	b.records, b.view = records, view
	return nil
}

// List reports the team and any unresolved launches without changing either.
func List(ctx context.Context, o Options) error {
	b, err := openTeam(o, false)
	if err != nil {
		return err
	}
	defer b.close()
	err = b.connect(ctx, []string{"terminal.list"}, false)
	b.roster(err)
	return nil
}

// candidate never changes a reservation. Both listing and cleanup use the
// same test. A stale name or a missing result cannot settle a lost reply.
func (b *batch) candidate(name string) (herdr.Terminal, error) {
	l := b.reg.Members[name]
	var found herdr.Terminal
	for _, t := range b.records {
		if !round.AddressShaped(t.Address) || t.Labels[herdr.LaunchLabel] != l.ID {
			continue
		}
		if found.Address != "" {
			return herdr.Terminal{}, errors.New("multiple local candidates")
		}
		if _, err := herdr.Bind(b.session.CoreID(), b.reg, name, t, b.verifiedMS()); err != nil {
			return herdr.Terminal{}, err
		}
		found = t
	}
	if found.Address == "" {
		return herdr.Terminal{}, errors.New("no matching local terminal")
	}
	return found, nil
}

func (b *batch) roster(failure error) {
	if failure != nil {
		// A failed refresh must not reuse the earlier preflight result.
		b.view = herdr.Projection{}
		b.records = nil
	}
	const format = "%-26s %-13s %-9s %-10s %s\n"
	out := b.opts.stdout()
	fmt.Fprintf(out, format, "NAME", "ROLE", "KIND", "TERMINAL", "STATE")
	var members map[string]round.Launch
	if b.reg != nil {
		members = b.reg.Members
	}
	listed := make(map[string]bool, len(b.team.Rows))
	// The cause and the next step of a worker that the round does not use
	// follow the table, so that its columns stay as they are.
	var explained []string
	explain := func(name string) {
		if text := b.explanation(name); text != "" {
			explained = append(explained, text)
		}
	}
	for _, row := range b.team.Rows {
		listed[row.Name] = true
		addr, state := b.describe(row, members[row.Name])
		fmt.Fprintf(out, format, row.Name, row.Role, row.Kind, addr, state)
		explain(row.Name)
	}
	// An interrupted add --like can leave a program but no team row.
	var extra []string
	for name := range members {
		if !listed[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	for _, name := range extra {
		l := members[name]
		addr, state := b.describe(Row{Name: name, Off: true}, l)
		fmt.Fprintf(out, format, name, l.Role, l.Kind, addr, state+" (no team row)")
		explain(name)
	}
	for _, text := range explained {
		fmt.Fprintln(out, text)
	}
	if failure != nil {
		fmt.Fprintf(b.opts.stderr(), "agents: Core unavailable: %v\n", failure)
	}
}

func (b *batch) describe(row Row, l round.Launch) (string, string) {
	m := b.view.Member(row.Name)
	addr := l.Address
	if addr == "" {
		addr = "-"
	}
	if l.Phase == round.Reserved {
		state := "unresolved launch " + l.ID
		if b.view.Available() {
			if t, err := b.candidate(row.Name); err == nil {
				state += "; cleanup candidate " + t.Address
			} else {
				state += "; " + err.Error()
			}
		} else {
			state += "; Core unavailable"
		}
		return "-", state
	}
	switch {
	case m.Presence == herdr.Unavailable:
		return addr, "?"
	case b.view.Conflict(row.Name) != "":
		return "-", "NAME TAKEN by another terminal: " + b.view.Conflict(row.Name)
	case m.Presence == herdr.Mismatch:
		return addr, shortState(b.view.Condition(row.Name).State)
	case m.Presence == herdr.Live:
		if l.Phase != round.Ready || row.Off || l.Role != row.Role || l.Kind != row.Kind {
			return addr, "incomplete launch: " + m.Status + " (inspect or remove)"
		}
		return addr, m.Status
	case row.Off:
		return addr, "off"
	default:
		return addr, "not running"
	}
}

func shortState(s herdr.State) string {
	switch s {
	case herdr.Kept:
		return "kept"
	case herdr.Lost:
		return "lost"
	case herdr.Replaced:
		return "replaced"
	}
	return "unverified"
}

// explanation is the cause and the next step of one registered worker, and
// empty for a worker that needs none.
func (b *batch) explanation(name string) string {
	c := b.view.Condition(name)
	cause := herdr.Cause(name, b.view.Member(name).Address, c)
	if cause == "" {
		return ""
	}
	return cause + ". " + herdr.NextStep(name, c, b.ready(name))
}

func (b *batch) ready(name string) bool {
	return b.reg != nil && b.reg.Members[name].Phase == round.Ready
}

// RegisteredName resolves a command argument, not a board recipient. An
// exact match wins. Never expand an address into a name or use a past launch.
func RegisteredName(f *round.Folder, r *round.Register, name string) (string, error) {
	if r != nil && name != "" && !round.AddressShaped(name) {
		full := fullName(name, r.Members, f.Setting("AGENT_PREFIX"))
		if _, ok := r.Members[full]; ok {
			return full, nil
		}
	}
	return "", fmt.Errorf("%s: no registered worker in state/terminals.json", name)
}

// Remove acts on the pinned address only and retires it after confirmed absence.
func Remove(ctx context.Context, o Options, name string, force bool) error {
	b, err := openTeam(o, true)
	if err != nil {
		return err
	}
	defer b.close()
	name, err = RegisteredName(b.folder, b.reg, name)
	if err != nil {
		return err
	}
	if err := b.connect(ctx, []string{"terminal.list", "terminal.get", "terminal.kill", "terminal.rm"}, true); err != nil {
		return err
	}
	m := b.view.Member(name)
	if m.Presence == herdr.Mismatch || m.Presence == herdr.Unavailable {
		return fmt.Errorf("%s: %w", name, b.view.Refusal(name, b.ready(name)))
	}
	if m.Presence == herdr.Pending {
		candidate, err := b.candidate(name)
		if err != nil {
			return fmt.Errorf("%s: unresolved launch %s: %w", name, m.LaunchID, err)
		}
		if candidate.State == "live" && candidate.Status == "working" && !force {
			return workingError(name)
		}
		// Bind only for inspection and removal. Never promote to ready.
		if err := b.bind(name, candidate); err != nil {
			return err
		}
	}
	address := b.reg.Members[name].Address
	condition := b.view.Condition(name)
	keptRecord := condition.State == herdr.Ended && condition.Keep
	if m.TakenBy != "" && m.TakenBy != address {
		fmt.Fprintf(o.stderr(), "agents: %s now belongs to terminal %s; leaving that terminal alone\n", name, m.TakenBy)
	}
	var finished uint64
	err = o.within(ctx, coreCheckLimit, func(call context.Context) error {
		target, err := herdr.PinRegistration(b.session, b.folder, b.reg, name)
		if err != nil {
			return err
		}
		ended, err := target.Kill(call, force)
		if errors.Is(err, herdr.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		finished = ended.FinishedMS
		// The record that goes now decides the note: keep can be set after the list was read.
		keptRecord = ended.Keep
		if err := target.Remove(call); !errors.Is(err, herdr.ErrNotFound) {
			return err
		}
		return nil
	})
	if errors.Is(err, herdr.ErrWorking) {
		return workingError(name)
	}
	if err != nil {
		return fmt.Errorf("%s: removal not confirmed: %w", name, err)
	}
	if err := b.reg.Retire(name, finished); err != nil {
		return err
	}
	for _, row := range b.team.Rows {
		if row.Name == name && !row.Off {
			lines := append([]string(nil), b.team.Lines...)
			lines[row.Line] = offPrefix + lines[row.Line]
			if err := b.writeTeam(lines); err != nil {
				return err
			}
			break
		}
	}
	if err := b.save(); err != nil {
		return err
	}
	fmt.Fprintf(o.stdout(), "removed  %s (terminal %s)\n", name, address)
	if keptRecord {
		fmt.Fprintln(o.stdout(), herdr.Removed(name, address))
	}
	emitLifecycle(b.folder.Dir, o, "remove", "INFO", name, nil, address)
	return nil
}

func workingError(name string) error {
	return fmt.Errorf("%s is working: wait until it is free, or use --force", name)
}
