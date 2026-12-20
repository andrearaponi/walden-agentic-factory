// Package watch shares timing rules between wait and serve. Each consumer
// owns its observations, persisted state and delivery decisions.
package watch

import (
	"sort"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

// LastResumeSeq is zero until the first resume in this history.
func LastResumeSeq(events []board.Event) int64 {
	var last int64
	for _, e := range events {
		if e.Type == "round.resume" && e.Seq > last {
			last = e.Seq
		}
	}
	return last
}

// FreeSpell preserves the consumer's spell (including its identity) only
// across observations of the same free occurrence on the same launch.
func FreeSpell[T any](spell *T, previous, next herdr.Observation) *T {
	if !next.Free() {
		return nil
	}
	if spell == nil || !next.SameOccurrence(previous) {
		return new(T)
	}
	return spell
}

// Stalls tracks assignments by sequence number within one free spell.
type Stalls struct {
	Steps    map[int64]time.Time `json:"steps"`
	Reported map[int64]bool      `json:"reported"`
}

// Init fills in missing maps without losing any measures or reports.
func (s *Stalls) Init() {
	if s.Steps == nil {
		s.Steps = make(map[int64]time.Time)
	}
	if s.Reported == nil {
		s.Reported = make(map[int64]bool)
	}
}

// Restart resets the measures but does not repeat a delivered report.
func (s *Stalls) Restart(now time.Time) {
	for seq := range s.Steps {
		s.Steps[seq] = now
	}
}

// Resume records when this consumer first saw the round reopen.
type Resume struct {
	Resumed int64     `json:"resumed"`
	Floor   time.Time `json:"floor"`
}

// Advance moves the floor only on a new resume observed in an open round.
// Only a consumer's Log should call it: a true result requires restarting
// that consumer's measures at now.
func (r *Resume) Advance(state *board.State, lastResume int64, now time.Time) bool {
	if state == nil || state.Status != "open" || lastResume <= r.Resumed {
		return false
	}
	r.Resumed, r.Floor = lastResume, now
	return true
}

// Assignment is an item or round step with its reporting scope.
type Assignment struct {
	Scope string
	*board.Step
}

// Working returns the holder's working steps in assignment order.
func Working(state *board.State, holder string) []Assignment {
	var out []Assignment
	add := func(scope string, step *board.Step) {
		if step != nil && step.Holder == holder && step.Status == "working" {
			out = append(out, Assignment{Scope: scope, Step: step})
		}
	}
	for _, item := range state.Items {
		if item != nil && !item.Dropped {
			add(item.ID, item.Step)
		}
	}
	for name, track := range state.RoundSteps {
		if track != nil {
			add(name, track.Step)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// Deadlines accumulates the earliest future wake-up during one evaluation.
type Deadlines struct {
	Now, Next time.Time
}

// Reached reports whether the deadline is at or before Now. A later
// deadline becomes Next if it is the earliest one seen so far.
func (d *Deadlines) Reached(start time.Time, limit time.Duration) bool {
	at := start.Add(limit)
	if !d.Now.Before(at) {
		return true
	}
	if d.Next.IsZero() || at.Before(d.Next) {
		d.Next = at
	}
	return false
}
