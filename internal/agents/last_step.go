package agents

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// startStep is the last step of a team start and what has come of it.
type startStep struct {
	step    *round.LastStep // nil until the first launch is about to be registered
	present []string        // the registered workers not confirmed absent before it
	last    bool            // the launch in hand is the last one
	ready   bool            // the first worker was ready
	// succeeded is true when the success of this start is recorded.
	succeeded bool
}

// notAdmitted is the refusal of the last step.
type notAdmitted struct{ error }

// present names the registered workers that are not confirmed absent, from the
// view that the command already has.
func (b *batch) present(context.Context) ([]string, error) {
	if b.reg == nil {
		return nil, nil
	}
	var names []string
	for name := range b.reg.Members {
		switch b.view.Member(name).Presence {
		case herdr.Absent, herdr.Finished:
		default:
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// Present names the registered workers that are not confirmed absent, for a
// service start, which has no team command of its own. When Core cannot be
// asked, none of them is confirmed absent.
func Present(ctx context.Context, o Options) ([]string, error) {
	folder, err := round.Open(o.Factory)
	if err != nil {
		return nil, err
	}
	register, err := folder.Terminals()
	if err != nil || register == nil {
		return nil, err
	}
	o.Herdr = herdr.Default(o.Herdr)
	b := &batch{opts: o, folder: folder, reg: register}
	defer b.close()
	// A view that is not there confirms nobody absent.
	_ = b.connect(ctx, []string{"terminal.list"}, false)
	return b.present(ctx)
}

// lastStep admits the start and stores its choice, once for all its launches.
func (b *batch) lastStep(ctx context.Context) error {
	if b.start.step != nil {
		return nil
	}
	step := &round.LastStep{
		Folder:  b.folder,
		Ungated: b.opts.Gate == nil,
		Now:     b.opts.Now,
		After:   b.opts.After,
		Hook:    b.opts.StartHook,
		Live:    func(context.Context) ([]string, error) { return b.start.present, nil },
	}
	if b.opts.Gate != nil {
		step.Choice = b.opts.Gate.Choice()
	} else {
		step.Choice = b.folder.StartChoice(os.LookupEnv).Choice
	}
	if err := step.Take(ctx); err != nil {
		return err
	}
	b.start.step = step
	if step.EarlierUnknown() {
		fmt.Fprintln(b.opts.stderr(), "agents: warning: workers of this round are live and no telemetry choice is stored, as an earlier version leaves it: their commands follow the choice of this start from now on")
	}
	return nil
}

// succeed records the success of the start when its first worker is ready.
func (b *batch) succeed() {
	if b.start.ready {
		return
	}
	b.start.ready = true
	err := b.start.step.Succeed()
	var overtaken *round.Overtaken
	switch {
	case err == nil:
		b.start.succeeded = true
	case errors.As(err, &overtaken):
		fmt.Fprintf(b.opts.stderr(), "agents: %v. In an open round, bin/factory serve --detach with the same settings starts the service and records the choice\n", err)
	default:
		fmt.Fprintf(b.opts.stderr(), "agents: warning: %v. Once the file can be written, bin/factory serve --detach with the same settings records it\n", err)
	}
}

// takeOut takes back what a failed start stored.
func (b *batch) takeOut(ctx context.Context) {
	if b.start.step == nil {
		return
	}
	if err := b.start.step.TakeOut(context.WithoutCancel(ctx)); err != nil {
		fmt.Fprintf(b.opts.stderr(), "agents: warning: the choice of this start stays restricted: %v\n", err)
	}
}
