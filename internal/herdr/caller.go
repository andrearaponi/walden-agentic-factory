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
	defer s.Close()
	if selected == "" {
		// The default endpoint depends on the session, configuration, and
		// XDG directories. Let hc resolve it rather than guessing its path.
		check, err := client.Open(ctx, OpenOptions{CoreID: s.CoreID()})
		if err != nil {
			return Caller{}, err
		}
		check.Close()
	}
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
		return Caller{}, fmt.Errorf("%s is not a confirmed ordinary terminal", address)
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
				return Caller{}, fmt.Errorf("%s is missing its factory launch marker", address)
			}
		}
	}
	return Caller{CoreID: s.CoreID()}, nil
}
