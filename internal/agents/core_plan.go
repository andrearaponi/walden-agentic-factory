package agents

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const coreCheckLimit = 10 * time.Second

type launchPlan struct {
	row        Row
	argv       []string
	unresolved bool
	fallback   string
	settings   settingsFile
	claudeDir  string

	// What the preview says about the skills of the row.
	skills        []skillEntry
	overrides     map[string]any // the row's own skillOverrides
	overridesFrom string
}

// A batch owns the lifecycle lock and the checked control connection. No
// live operation may discard the pinned core or look a target up by name.
type batch struct {
	opts    Options
	folder  *round.Folder
	team    *Team
	lock    *round.LaunchLock
	reg     *round.Register
	session herdr.Session
	records []herdr.Terminal
	view    herdr.Projection
	plans   []launchPlan
	edit    []string
	caller  herdr.Caller // who selected this Core, when connect checked it
	start   startStep
}

func (b *batch) close() {
	if b.start.step != nil {
		b.start.step.Close()
	}
	if b.session != nil {
		b.session.Close()
	}
	if b.lock != nil {
		_ = b.lock.Close()
	}
}

func openTeam(o Options, change bool) (*batch, error) {
	f, err := round.Open(o.Factory)
	if err != nil {
		return nil, err
	}
	o.Herdr = herdr.Default(o.Herdr)
	b := &batch{opts: o, folder: f}
	if change {
		b.lock, err = f.LockLaunches()
		if err != nil {
			return nil, err
		}
	}
	b.team, err = LoadTeam(f.Dir)
	if err == nil {
		b.reg, err = f.Terminals()
	}
	if err != nil {
		b.close()
		return nil, err
	}
	return b, nil
}

// A single deadline covers a sequence of calls, not a fresh budget per RPC.
// Always join the operation before releasing its session or directory lock.
func (o Options) within(parent context.Context, limit time.Duration, call func(context.Context) error) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	timer := o.after()(limit)
	done := make(chan error, 1)
	go func() { done <- call(ctx) }()
	select {
	case err := <-done:
		return err
	case <-timer:
		cancel(context.DeadlineExceeded)
	case <-parent.Done():
		cancel(parent.Err())
	}
	<-done
	return context.Cause(ctx)
}

// connect runs after static checks. A read-only roster does not check the
// caller. Changes and online dry runs must establish who selected this Core.
func (b *batch) connect(parent context.Context, methods []string, checkCaller bool) error {
	return b.opts.within(parent, coreCheckLimit, func(ctx context.Context) error {
		var pin string
		if b.reg != nil {
			pin = b.reg.CoreID
		}
		var control herdr.ControlLink
		defer control.Close()
		if checkCaller {
			who, err := control.Identify(ctx, b.opts.Herdr, b.folder.Dir)
			if err != nil {
				return fmt.Errorf("cannot verify Core caller identity: %w", err)
			}
			b.caller = who
		}
		s, err := control.Open(ctx, b.opts.Herdr, pin, methods)
		if err != nil {
			return fmt.Errorf("hc connect: %w", err)
		}
		b.session = s
		return b.refresh(ctx)
	})
}

func planRow(dir string, row Row, dry bool) (launchPlan, error) {
	p := launchPlan{row: row}
	if round.AddressShaped(row.Name) || row.Name == "assistant" {
		return p, fmt.Errorf("team.tsv: reserved agent name %s", row.Name)
	}
	if row.Role == "" || row.Role == "assistant" || row.Kind == "" {
		return p, fmt.Errorf("team.tsv: invalid role or program for %s", row.Name)
	}
	args, roleFile, hasRole, err := rowArguments(dir, row, &p)
	if err != nil {
		return p, err
	}
	if !hasRole {
		p.fallback = fmt.Sprintf("Read %s now: it is your role in this factory. Then wait for work.", roleFile)
	}
	program, err := exec.LookPath(row.Kind)
	if err != nil || !filepath.IsAbs(program) {
		if !dry {
			return p, fmt.Errorf("team.tsv: %s: executable %s not found on an absolute path", row.Name, row.Kind)
		}
		program, p.unresolved = row.Kind, true
	}
	p.argv = append([]string{program}, args...)
	if row.Kind == "claude" && os.Getenv("CLAUDE_CONFIG_DIR") != "" {
		p.claudeDir, err = filepath.Abs(claudeConfigDir())
		if err != nil {
			return p, err
		}
	}
	return p, nil
}

func (b *batch) selectRows(name, like string, dry bool) error {
	var rows []Row
	if name == "" {
		for _, r := range b.team.Rows {
			if !r.Off {
				rows = append(rows, r)
			}
		}
		if len(rows) == 0 {
			return errors.New("team.tsv has no enabled agent")
		}
	} else {
		if round.AddressShaped(name) {
			return fmt.Errorf("reserved agent name %s", name)
		}
		row, edit, err := b.team.addRow(name, like, b.folder.Setting("AGENT_PREFIX"))
		if err != nil {
			return err
		}
		rows, b.edit = []Row{row}, edit
	}
	for _, r := range rows {
		p, err := planRow(b.folder.RealDir, r, dry)
		if err != nil {
			return err
		}
		b.plans = append(b.plans, p)
	}
	return nil
}

func (b *batch) checkNames() error {
	var conflicts []string
	for _, p := range b.plans {
		name := p.row.Name
		m := b.view.Member(name)
		switch {
		case m.Presence == herdr.Pending:
			conflicts = append(conflicts, fmt.Sprintf("%s has unresolved launch %s; inspect with factory agents list", name, m.LaunchID))
		// An ended record that keep holds is still in Core, so the name is not free.
		case m.Presence == herdr.Mismatch || m.Presence == herdr.Unavailable || m.Presence == herdr.Finished && b.view.Condition(name).Keep:
			refusal := fmt.Sprintf("%s: cannot verify terminal %s", name, m.Address)
			if explained := b.explanation(name); explained != "" {
				refusal += ": " + explained
			}
			conflicts = append(conflicts, refusal)
		case b.view.Conflict(name) != "":
			conflicts = append(conflicts, fmt.Sprintf("%s is in use by another terminal %s; choose another AGENT_PREFIX in factory.env and team.tsv", name, b.view.Conflict(name)))
		case m.Presence == herdr.Live:
			conflicts = append(conflicts, fmt.Sprintf("%s is already running in %s; use factory agents add NAME for missing workers", name, m.Address))
		}
	}
	if len(conflicts) > 0 {
		return errors.New(strings.Join(conflicts, "; "))
	}
	return nil
}

// admit runs the checks of the gate that need the caller.
func (b *batch) admit(ctx context.Context, dry bool) error {
	if b.opts.Gate == nil {
		return nil
	}
	return b.opts.Gate.Admit(ctx, b.caller, dry, b.present)
}

func preflight(ctx context.Context, o Options, name, like string, dry bool) (*batch, error) {
	if o.Gate != nil {
		if err := o.Gate.Open(); err != nil {
			return nil, err
		}
	}
	b, err := openTeam(o, !dry)
	if err != nil {
		return nil, err
	}
	if err = b.selectRows(name, like, dry); err != nil {
		b.close()
		return nil, err
	}
	if dry && !herdr.InTerminal() {
		if err = b.admit(ctx, dry); err != nil {
			b.close()
			return nil, err
		}
		return b, nil
	}
	methods := herdr.StartupMethods()
	if dry {
		methods = []string{"terminal.list"}
	}
	if err = b.connect(ctx, methods, true); err == nil {
		err = b.admit(ctx, dry)
	}
	if err == nil {
		err = b.checkNames()
	}
	if err != nil {
		b.close()
		return nil, err
	}
	return b, nil
}

func preview(ctx context.Context, o Options, name, like string) error {
	b, err := preflight(ctx, o, name, like, true)
	if err != nil {
		return err
	}
	defer b.close()
	for _, p := range b.plans {
		note := ""
		if p.unresolved {
			note = " (executable not found)"
		}
		fmt.Fprintf(o.stdout(), "would start %s in %s%s:\n%s\n", p.row.Name, ShellQuote(b.folder.RealDir), note, formatQuotedCommand(p.argv))
		previewSkills(o.stdout(), p)
	}
	if b.view.Available() {
		fmt.Fprintln(o.stdout(), "names: checked and free on this Core")
	} else {
		fmt.Fprintln(o.stdout(), "names: not checked (offline preview)")
	}
	if o.Gate != nil {
		o.Gate.Report(o.stdout())
	}
	return nil
}
