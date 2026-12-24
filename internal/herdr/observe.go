package herdr

import (
	"maps"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Observation is the part that survives a watch restart. Occurrence is
// local to one launch. Core sequence numbers do not survive reconnection.
type Observation struct {
	LaunchID   string `json:"launch"`
	Status     string `json:"status"`
	Turn       uint64 `json:"turn"`
	StatusMS   uint64 `json:"status_ms,omitempty"`
	Occurrence uint64 `json:"occurrence"`
}

func (o Observation) Valid() bool {
	return o.LaunchID != "" && o.Occurrence != 0 && (o.Status == "gone" || rootWord(o.Status) == o.Status)
}

func (o Observation) Free() bool { return o.Status == "idle" || o.Status == "done" }

// SameOccurrence includes launch identity: a replacement starts counting at one again.
func (o Observation) SameOccurrence(old Observation) bool {
	return o.LaunchID == old.LaunchID && o.Occurrence == old.Occurrence
}

// Observe compares one new fact with the previous observation. False means
// suspend this member, not that its program ended. Keep the previous value
// for comparison when a later watch obtains a fresh snapshot.
func (m Member) Observe(previous Observation) (Observation, bool) {
	if m.LaunchID == "" {
		return previous, false
	}
	next := Observation{LaunchID: m.LaunchID, Turn: m.Turn, StatusMS: m.StatusMS, Occurrence: 1}
	switch m.Presence {
	case Live:
		next.Status = rootWord(m.Status)
	case Finished, Absent:
		next.Status = "gone"
	default:
		return previous, false
	}
	if previous.LaunchID != next.LaunchID || previous.Occurrence == 0 {
		return next, true
	}
	next.Occurrence = previous.Occurrence
	// Follow the actual sequence of root words. Two blocks can share both
	// the same millisecond and the same turn, with an idle report between.
	sameWord := previous.Status == next.Status
	sameTime := previous.StatusMS == 0 || next.StatusMS == 0 || previous.StatusMS == next.StatusMS
	seenDone := previous.Status == "done" && next.Status == "idle"
	if previous.Turn != next.Turn || (!seenDone && (!sameWord || !sameTime)) {
		next.Occurrence++
	}
	return next, true
}

// Reducer belongs to a single consumer and one subscription. It caches
// creation events even before the round has published the corresponding
// binding. The register, not an event, controls membership.
type Reducer struct {
	coreID  string
	filter  Filter
	seq     uint64
	records map[string]Terminal
	settled map[string]bool
	// A malformed member stays unavailable for this stream. Loss is final
	// for an address. Only a change of labels can be reversed by re-entry.
	stopped map[string]Presence
}

// NewReducer starts a fresh sequence. Pass the register as it was when the
// snapshot was requested. A later binding absent from it may still be starting.
func NewReducer(coreID string, filter Filter, initial Snapshot, known *round.Register) (*Reducer, error) {
	if _, err := filter.labels(); err != nil {
		return nil, err
	}
	r := &Reducer{coreID: coreID, filter: filter, stopped: make(map[string]Presence)}
	if err := r.replace(initial, known); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Reducer) matches(labels map[string]string) bool {
	if r.filter.LaunchID != "" {
		return labels[LaunchLabel] == r.filter.LaunchID
	}
	return labels[RoundLabel] == r.filter.RoundID
}

func (r *Reducer) stop(addr string, reason Presence) {
	delete(r.records, addr)
	r.stopped[addr] = reason
}

func (r *Reducer) put(t Terminal) {
	if state, ok := r.stopped[t.Address]; ok && state != Mismatch {
		return
	}
	if !r.matches(t.Labels) {
		r.stop(t.Address, Mismatch)
		return
	}
	delete(r.stopped, t.Address)
	t.Labels = maps.Clone(t.Labels)
	t.Status = rootWord(t.Status)
	r.records[t.Address] = t
}

func (r *Reducer) replace(snap Snapshot, known *round.Register) error {
	if _, err := Project(r.coreID, known, snap); err != nil {
		return err
	}
	r.seq = snap.Seq
	r.records = make(map[string]Terminal, len(snap.Terminals))
	r.settled = make(map[string]bool)
	if known != nil {
		for _, launch := range known.Members {
			if launch.Phase != round.Reserved {
				r.settled[launch.ID] = true
			}
		}
	}
	for _, t := range snap.Terminals {
		if !strings.Contains(t.Address, "/") {
			r.put(t)
		}
	}
	for _, addr := range snap.Invalid {
		r.stop(addr, Unavailable)
	}
	return nil
}

// Apply returns whether the consumer needs a fresh view. Only a replacement
// snapshot needs the current register. A heartbeat can overtake queued facts.
func (r *Reducer) Apply(e Event, known *round.Register) (bool, error) {
	if e.Kind == "heartbeat" || e.Seq <= r.seq {
		return false, nil
	}
	if e.Kind == "missed" {
		if e.Missed == nil || e.Missed.Seq != e.Seq {
			return false, ErrProtocol
		}
		if err := r.replace(*e.Missed, known); err != nil {
			return false, err
		}
		return true, nil
	}
	r.seq = e.Seq
	if e.Kind == "ignored" || strings.Contains(e.Address, "/") {
		return false, nil
	}
	if !round.AddressShaped(e.Address) {
		return false, ErrProtocol
	}
	if state, ok := r.stopped[e.Address]; ok && state != Mismatch {
		return false, nil
	}
	t, found := r.records[e.Address]
	switch e.Kind {
	case "invalid":
		r.stop(e.Address, Unavailable)
	case "finished", "removed", "lost", "restarted":
		// Even a restarted program with identical labels is a new root.
		r.stop(e.Address, Absent)
	case "created":
		if e.Record == nil || e.Record.Address != e.Address {
			r.stop(e.Address, Unavailable)
			break
		}
		r.put(*e.Record)
	case "labels":
		switch {
		case !r.matches(e.Labels):
			r.stop(e.Address, Mismatch)
		case e.Record != nil:
			if e.Record.Address != e.Address || !maps.Equal(e.Labels, e.Record.Labels) {
				r.stop(e.Address, Unavailable)
				break
			}
			r.put(*e.Record)
		case found:
			t.Labels = maps.Clone(e.Labels)
			r.records[e.Address] = t
		default:
			r.stop(e.Address, Unavailable)
		}
	default:
		if !found || t.State != "live" {
			return false, nil
		}
		switch e.Kind {
		case "keep":
			t.Keep = e.Keep
		case "status":
			word := rootWord(e.Status)
			if t.Status == "working" && word != "working" {
				// Core sends the matching turn separately. A wait may end
				// between those two messages and persist this observation.
				t.Turn++
			}
			t.Status = word
			if e.StatusMS != 0 {
				t.StatusMS = e.StatusMS
			}
		case "turn":
			if e.Turn <= t.Turn {
				return false, nil
			}
			t.Turn = e.Turn
		default:
			return false, nil
		}
		r.records[e.Address] = t
	}
	return true, nil
}

// View joins the current register to the stream without polling. The result
// can be handed to a sampler without sharing any mutable records.
func (r *Reducer) View(reg *round.Register) (Projection, error) {
	if reg == nil || reg.CoreID != r.coreID || (r.filter.RoundID != "" && r.filter.RoundID != reg.RoundID) {
		return Projection{}, ErrUnverified
	}
	snap := Snapshot{Terminals: make([]Terminal, 0, len(r.records))}
	for _, t := range r.records {
		snap.Terminals = append(snap.Terminals, t)
	}
	view, err := Project(r.coreID, reg, snap)
	if err != nil {
		return Projection{}, err
	}
	for name, l := range reg.Members {
		m := view.members[name]
		if r.filter.LaunchID != "" && l.ID != r.filter.LaunchID {
			m = Member{Presence: Unavailable}
			delete(view.conditions, name)
			delete(view.conflicts, name)
		}
		if m.Presence == Absent {
			if reason, ok := r.stopped[l.Address]; ok {
				m.Presence = reason
				if reason == Mismatch {
					// The terminal left the filter, so nothing says what it is.
					view.conditions[name] = Condition{State: Unverified, Word: "unknown"}
				}
				if reason != Absent {
					delete(view.conflicts, name)
				}
			} else if !r.settled[l.ID] {
				m.Presence = Pending
				delete(view.conflicts, name)
			}
		}
		view.members[name] = m
	}
	return view, nil
}
