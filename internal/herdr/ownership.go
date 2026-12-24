package herdr

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Presence describes the recorded program, not the current owner of its
// name. Only Absent and Finished establish that this launch is no longer live.
type Presence uint8

const (
	Unavailable Presence = iota
	Absent
	Pending
	Mismatch
	Live
	Finished
)

type Member struct {
	Presence Presence
	LaunchID string
	Address  string // recorded address, never a control capability
	Status   string // OSC root word for a live member
	StatusMS uint64
	Turn     uint64
	TakenBy  string // the other live local owner of the name, if any
}

// State says what the record at a registered address is for its worker.
type State uint8

const (
	NoState State = iota // no record to judge: unavailable, reserved or absent
	Matching
	Kept
	Ended
	Lost
	Replaced
	Unverified
)

// Condition is the one reading of a registered worker's own terminal. A
// consumer never compares a PID, a label or a reason itself.
type Condition struct {
	State    State
	Word     string // OSC root word of the program that the record describes
	Finished bool
	Keep     bool
}

// Projection contains no mutable terminal records. Its zero value means
// unavailable, not an empty team. Publish it by value to other readers.
type Projection struct {
	members         map[string]Member
	conditions      map[string]Condition
	conflicts       map[string]string
	coreID, roundID string
}

// Condition is the zero value for a name without a record to judge.
func (p Projection) Condition(name string) Condition { return p.conditions[name] }

// Conflict is the address of another live terminal that holds the name. It is
// empty while the worker's own terminal is live, for a reserved launch and for
// an own record that cannot be read. A finished record does not hold the name.
func (p Projection) Conflict(name string) string { return p.conflicts[name] }

// Matches verifies the source of a snapshot. Its per-member launch IDs
// must still be checked against the current register by a delayed reader.
func (p Projection) Matches(r *round.Register) bool {
	if !p.Available() {
		return false
	}
	if r == nil {
		return p.roundID == ""
	}
	return p.coreID == r.CoreID && p.roundID == r.RoundID
}

func (p Projection) Available() bool { return p.members != nil }

// Without returns a view that a later subscription may publish without
// reviving any launch suspended by a previous failure.
func (p Projection) Without(suspended map[string]bool) Projection {
	if len(suspended) == 0 || !p.Available() {
		return p
	}
	members := make(map[string]Member, len(p.members))
	conditions, conflicts := maps.Clone(p.conditions), maps.Clone(p.conflicts)
	for name, m := range p.members {
		if suspended[m.LaunchID] {
			m = Member{Presence: Unavailable, LaunchID: m.LaunchID, Address: m.Address}
			delete(conditions, name)
			delete(conflicts, name)
		}
		members[name] = m
	}
	p.members, p.conditions, p.conflicts = members, conditions, conflicts
	return p
}

func (p Projection) Member(name string) Member {
	if m, ok := p.members[name]; ok {
		return m
	}
	if p.Available() {
		return Member{Presence: Absent}
	}
	return Member{}
}

// matches compares every field of the registration except keep and the reason.
func matches(root, roundID, name string, l round.Launch, t Terminal) bool {
	return (l.Phase == round.Bound || l.Phase == round.Ready) &&
		t.Name == name && t.Address == l.Address && t.PID != 0 &&
		t.CWD == root && t.Program == l.Program && t.CreatedMS == l.CreatedMS && t.PID == l.PID &&
		t.Labels[RoundLabel] == roundID && t.Labels[LaunchLabel] == l.ID &&
		(t.State == "finished" || t.State == "live")
}

// classify reads the record at a registered address. The first case decides.
func classify(root, roundID, name string, l round.Launch, t Terminal) Condition {
	c := Condition{Word: rootWord(t.Status), Finished: t.State == "finished", Keep: t.Keep}
	same := matches(root, roundID, name, l, t)
	switch {
	case same && c.Finished:
		c.State = Ended
	case same && t.Reason == "" && !t.Keep:
		c.State = Matching
	case same && t.Reason == "":
		c.State = Kept
	case same && t.Reason != "spawn_pending":
		c.State = Lost
	case t.Labels[RoundLabel] == roundID && t.Labels[LaunchLabel] == l.ID && t.PID != 0 && t.PID != l.PID:
		c.State = Replaced
	default:
		c.State = Unverified
	}
	return c
}

// binding matches the original program, including after a normal exit. A kept
// terminal can acquire a new root without changing its address, so keep is
// accepted only on the finished record of a registered launch.
func binding(root, roundID, name string, l round.Launch, t Terminal) bool {
	s := classify(root, roundID, name, l, t).State
	return s == Matching || s == Ended
}

// Bind checks a launch reply or a unique recovery candidate against the
// previously persisted intent. It never grants worker rights by itself.
func Bind(coreID string, r *round.Register, name string, t Terminal, nowMS uint64) (round.Launch, error) {
	if r == nil || coreID == "" || coreID != r.CoreID {
		return round.Launch{}, ErrWrongCore
	}
	l, ok := r.Members[name]
	if !ok || l.Phase != round.Reserved || !round.AddressShaped(t.Address) || t.CreatedMS == 0 {
		return round.Launch{}, ErrUnverified
	}
	l.Phase = round.Bound
	l.Address, l.CreatedMS, l.PID = t.Address, t.CreatedMS, t.PID
	l.VerifiedMS = max(nowMS, t.CreatedMS)
	// A launch that is not registered yet gets no exception for keep.
	if t.Keep || !binding(r.Root, r.RoundID, name, l, t) {
		return round.Launch{}, ErrUnverified
	}
	return l, nil
}

// Project consumes one complete list or snapshot. It deliberately indexes
// all local names: a terminal without a round label can still block a launch.
func Project(coreID string, r *round.Register, snap Snapshot) (Projection, error) {
	if coreID == "" || r != nil && r.CoreID != coreID {
		return Projection{}, ErrWrongCore
	}
	if snap.Terminals == nil {
		return Projection{}, ErrProtocol
	}
	byAddress := make(map[string]Terminal, len(snap.Terminals))
	byName := make(map[string]string)
	for _, t := range snap.Terminals {
		if strings.Contains(t.Address, "/") {
			continue
		}
		if !round.AddressShaped(t.Address) || byAddress[t.Address].Address != "" ||
			(t.State != "finished" && t.State != "live") {
			return Projection{}, ErrProtocol
		}
		byAddress[t.Address] = t
		if t.Name != "" && t.State == "live" {
			if byName[t.Name] != "" {
				return Projection{}, ErrProtocol
			}
			byName[t.Name] = t.Address
		}
	}
	invalid := make(map[string]bool, len(snap.Invalid))
	for _, addr := range snap.Invalid {
		invalid[addr] = true
	}
	// The names of live terminals become conflicts, less the ones that the
	// worker's own record explains.
	p := Projection{members: make(map[string]Member), conditions: make(map[string]Condition), conflicts: maps.Clone(byName), coreID: coreID}
	if r != nil {
		p.roundID = r.RoundID
	}
	for name, addr := range byName {
		p.members[name] = Member{Presence: Absent, TakenBy: addr}
	}
	if r == nil {
		return p, nil
	}
	for name, l := range r.Members {
		m := Member{LaunchID: l.ID, Address: l.Address, TakenBy: byName[name]}
		t, found := byAddress[l.Address]
		switch {
		case l.Phase == round.Reserved:
			m.Presence = Pending
		case invalid[l.Address]:
			m.Presence = Unavailable
		case !found:
			m.Presence = Absent
		default:
			c := classify(r.Root, r.RoundID, name, l, t)
			p.conditions[name] = c
			switch c.State {
			case Matching:
				m.Presence, m.Status, m.TakenBy = Live, rootWord(t.Status), ""
				m.Turn, m.StatusMS = t.Turn, t.StatusMS
			case Ended:
				m.Presence = Finished
			default:
				m.Presence = Mismatch
			}
		}
		if l.Phase == round.Reserved || invalid[l.Address] || byName[name] == l.Address || found && t.State == "live" {
			delete(p.conflicts, name)
		}
		p.members[name] = m
	}
	return p, nil
}

var (
	ErrUnverified = errors.New("hc: unverified terminal ownership")
	ErrNotReady   = errors.New("hc: worker not ready for input")
	ErrWorking    = errors.New("hc: worker is working")
)

// Target pins a full name to one launch and one checked connection. It
// never follows the name to a successor. The caller owns the session.
type Target struct {
	session       Session
	folder        round.Folder
	name, roundID string
	launch        round.Launch
}

func PinTarget(s Session, f *round.Folder, name string) (*Target, error) {
	r, err := f.Terminals()
	if err != nil {
		return nil, err
	}
	return PinRegistration(s, f, r, name)
}

// PinRegistration pins the exact snapshot used to resolve a short name
// before opening the connection. Inspect checks it again after the get.
func PinRegistration(s Session, f *round.Folder, r *round.Register, name string) (*Target, error) {
	if r == nil || r.Root != f.RealDir {
		return nil, ErrUnverified
	}
	if s.CoreID() != r.CoreID {
		return nil, ErrWrongCore
	}
	l, ok := r.Members[name]
	if !ok || l.Phase == round.Reserved {
		return nil, ErrUnverified
	}
	return &Target{session: s, folder: *f, name: name, roundID: r.RoundID, launch: l}, nil
}

// Inspect checks the local registration again after the RPC. An absent
// address is meaningful only if the original binding is still current.
func (p *Target) Inspect(ctx context.Context) (Terminal, error) {
	t, err := p.session.Get(ctx, p.launch.Address)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Terminal{}, err
	}
	r, readErr := p.folder.Terminals()
	if readErr != nil {
		return Terminal{}, readErr
	}
	if r == nil || r.RoundID != p.roundID || r.CoreID != p.session.CoreID() || r.Members[p.name] != p.launch {
		return Terminal{}, ErrUnverified
	}
	if err != nil {
		return Terminal{}, err
	}
	if !binding(r.Root, r.RoundID, p.name, p.launch, t) {
		return Terminal{}, &OwnershipError{
			Name: p.name, Address: p.launch.Address, Ready: p.launch.Phase == round.Ready,
			Condition: classify(r.Root, r.RoundID, p.name, p.launch, t),
		}
	}
	return t, nil
}

func (p *Target) Read(ctx context.Context) (Screen, error) {
	t, err := p.Inspect(ctx)
	if err != nil {
		return Screen{}, err
	}
	if t.State != "live" {
		return Screen{}, ErrNotReady
	}
	return p.session.Read(ctx, t.Address)
}

func (p *Target) enabled() error {
	team, err := p.folder.Team()
	if err != nil {
		return err
	}
	found := false
	for _, row := range team {
		if row.Name == p.name {
			if found || row.Role != p.launch.Role || row.Kind != p.launch.Kind {
				return ErrUnverified
			}
			found = true
		}
	}
	if !found {
		return ErrUnverified
	}
	return nil
}

type Input uint8

const (
	Work Input = iota
	Control
	FallbackRole
)

// Send checks the program and the eligibility of the launch. Only startup
// may send the role before a new team row is published. The caller decides
// whether the reply confirms delivery, since a control need not start a turn.
func (p *Target) Send(ctx context.Context, text string, kind Input) (Submission, error) {
	t, err := p.Inspect(ctx)
	if err != nil {
		return Submission{}, err
	}
	if t.State != "live" {
		return Submission{}, ErrNotReady
	}
	switch kind {
	case Work, Control:
		if p.launch.Phase != round.Ready {
			return Submission{}, ErrNotReady
		}
		if err := p.enabled(); err != nil {
			return Submission{}, err
		}
	case FallbackRole:
		if p.launch.Phase != round.Bound {
			return Submission{}, ErrNotReady
		}
	default:
		return Submission{}, ErrInvalidRequest
	}
	condition := t.Status
	switch condition {
	case "idle":
	case "done":
		condition = "" // Core has no if: done.
	case "working":
		if kind != Work {
			return Submission{}, ErrNotReady
		}
	default:
		return Submission{}, ErrNotReady
	}
	return p.session.Send(ctx, t.Address, text, condition)
}

// Kill refuses an unconfirmed stop. A lost reply leaves the local launch in
// place for the caller to inspect. Force changes only the working check.
func (p *Target) Kill(ctx context.Context, force bool) (Terminal, error) {
	t, err := p.Inspect(ctx)
	if err != nil {
		return Terminal{}, err
	}
	if t.State == "finished" {
		return t, nil
	}
	if t.Status == "working" && !force {
		return Terminal{}, ErrWorking
	}
	ended, err := p.session.Kill(ctx, t.Address)
	if err != nil {
		return Terminal{}, err
	}
	if ended.State != "finished" {
		return Terminal{}, fmt.Errorf("hc: stop of %s not confirmed", p.name)
	}
	if !binding(p.folder.RealDir, p.roundID, p.name, p.launch, ended) {
		return Terminal{}, ErrUnverified
	}
	return ended, nil
}

func (p *Target) Remove(ctx context.Context) error {
	t, err := p.Inspect(ctx)
	if err != nil {
		return err
	}
	if t.State != "finished" {
		return errors.New("hc: cannot remove a live terminal")
	}
	return p.session.Remove(ctx, t.Address)
}
