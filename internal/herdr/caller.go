package herdr

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Caller has no worker name outside Core or in a confirmed ordinary terminal.
// A failed check must not be interpreted as an ordinary terminal.
type Caller struct {
	Name, Role, CoreID string
}

// InTerminal includes incomplete identities. Only a caller with none of the
// three markers is eligible for the offline path. HC_SESSION just selects Core.
func InTerminal() bool {
	return os.Getenv("HC_TERMINAL_ID") != "" || os.Getenv("HC_TERMINAL_SOCKET") != "" || os.Getenv(LaunchEnv) != ""
}

// Identify checks the originating terminal, not a namesake selected by a
// different socket. The caller supplies one deadline for the full operation.
func Identify(ctx context.Context, client Client, dir string) (Caller, error) {
	var control ControlLink
	defer control.Close()
	return control.Identify(ctx, client, dir)
}

// ControlLink keeps the selected connection from one caller check for a later
// action in the same command. Always defer Close before Identify: the action
// can be skipped, refused or cancelled. Never use it for a subscription.
type ControlLink struct{ selected Session }

func (c *ControlLink) Close() {
	if c.selected != nil {
		c.selected.Close()
		c.selected = nil
	}
}

// Open transfers ownership to the action. Check its own requirements now,
// not during identity lookup: a missing send method must not block an append.
func (c *ControlLink) Open(ctx context.Context, client Client, coreID string, methods []string) (Session, error) {
	s := c.selected
	if s == nil {
		return client.Open(ctx, OpenOptions{CoreID: coreID, Required: methods})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.Require(coreID, methods); err != nil {
		return nil, err
	}
	c.selected = nil
	return s, nil
}

func (c *ControlLink) Identify(ctx context.Context, client Client, dir string) (Caller, error) {
	if !InTerminal() {
		return Caller{}, nil
	}
	address, origin := os.Getenv("HC_TERMINAL_ID"), os.Getenv("HC_TERMINAL_SOCKET")
	selected, marker := os.Getenv("HC_SOCKET"), os.Getenv(LaunchEnv)
	if !round.AddressShaped(address) || origin == "" {
		return Caller{}, errors.New("incomplete or non-local Core terminal identity")
	}
	if selected != "" && selected != origin {
		return Caller{}, errors.New("HC_SOCKET differs from the originating Core socket")
	}
	folder, err := round.Open(dir)
	if err != nil {
		return Caller{}, err
	}
	reg, err := folder.Terminals()
	if err != nil {
		return Caller{}, err
	}
	opts := OpenOptions{Socket: origin, Required: []string{"terminal.get"}}
	if reg != nil {
		opts.CoreID = reg.CoreID
	}
	s, err := client.Open(ctx, opts)
	if err != nil {
		return Caller{}, err
	}
	control := s // An explicit selection already matched the origin above.
	if selected == "" {
		// Only the origin check may override HC_SOCKET. Let hc resolve the
		// selected endpoint independently and pin it to the same Core.
		defer s.Close()
		control, err = client.Open(ctx, OpenOptions{CoreID: s.CoreID()})
		if err != nil {
			return Caller{}, err
		}
	}
	who, err := verifyCaller(ctx, s, folder, reg, address, marker)
	if err != nil {
		control.Close()
		return Caller{}, err
	}
	c.selected = control
	return who, nil
}

func verifyCaller(ctx context.Context, s Session, folder *round.Folder, reg *round.Register, address, marker string) (Caller, error) {
	if marker == "" {
		return ordinaryCaller(ctx, s, folder, address)
	}
	name, ok := reg.Worker(address, marker)
	if !ok || name == "assistant" || reg.Members[name].Role == "assistant" {
		return Caller{}, fmt.Errorf("%s has no ready worker in state/terminals.json", address)
	}
	p, err := PinRegistration(s, folder, reg, name)
	if err != nil {
		return Caller{}, err
	}
	t, err := p.Inspect(ctx)
	if err != nil {
		var refused *OwnershipError
		if errors.As(err, &refused) {
			refused.Caller = true
		}
		return Caller{}, err
	}
	if t.State != "live" {
		return Caller{}, ErrUnverified
	}
	if err := p.enabled(); err != nil {
		return Caller{}, err
	}
	return Caller{Name: name, Role: p.launch.Role, CoreID: s.CoreID()}, nil
}

func ordinaryCaller(ctx context.Context, s Session, folder *round.Folder, address string) (Caller, error) {
	t, err := s.Get(ctx, address)
	if err != nil {
		return Caller{}, err
	}
	_, markedRound := t.Labels[RoundLabel]
	_, markedLaunch := t.Labels[LaunchLabel]
	if t.Address != address || t.State != "live" || t.PID == 0 || t.Reason != "" || markedRound || markedLaunch {
		return Caller{}, fmt.Errorf("%s is not a confirmed ordinary terminal%s", address, ownCause(s.CoreID(), folder, t, address))
	}
	r, err := folder.Terminals()
	if err != nil {
		return Caller{}, err
	}
	if r != nil {
		if r.CoreID != s.CoreID() {
			return Caller{}, ErrWrongCore
		}
		for name, l := range r.Members {
			if l.Address == address || t.Name == name {
				return Caller{}, fmt.Errorf("%s is missing its factory launch marker%s", address, ownCause(s.CoreID(), folder, t, address))
			}
		}
	}
	return Caller{CoreID: s.CoreID()}, nil
}

// ownCause is what a refusal of a caller adds when its address belongs to a
// registered launch and its terminal does not match, so that an agent resumed
// without its launch variable reads the same instruction. It grants nothing:
// any doubt leaves the refusal with its own words.
func ownCause(coreID string, folder *round.Folder, t Terminal, address string) string {
	r, err := folder.Terminals()
	if err != nil || r == nil || r.CoreID != coreID || r.Root != folder.RealDir || t.Address != address {
		return ""
	}
	for name, l := range r.Members {
		if l.Address == address && l.Phase != round.Reserved {
			c := classify(r.Root, r.RoundID, name, l, t)
			return ownText(name, address, c, l.Phase == round.Ready)
		}
	}
	return ""
}
