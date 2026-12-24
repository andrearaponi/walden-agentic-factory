package wait

// The watch of the agents and the questions. It is a value that is driven with
// observations and times: it reads no clock and calls nothing.

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/watch"
)

// Config is what the rules of a wait depend on.
type Config struct {
	Actor, Role  string
	Watched      []string // other registered workers at entry, in team order
	Orchestrator string
	Limit        time.Duration
	Stall        time.Duration
	QuestionAge  time.Duration
}

// Watch is the watch state of an actor, kept from one wait to the next.
type Watch struct {
	Version   int                    `json:"version,omitempty"`
	Agents    map[string]*AgentWatch `json:"agents"`
	Questions map[int]bool           `json:"questions"` // reported
	// Kept is the launch of each worker whose keep this actor has reported.
	// It goes with the first verified observation after the release.
	Kept map[string]string `json:"kept,omitempty"`
	watch.Resume

	held map[string]held // the workers that keep holds, as this wait saw them
}

// held is a worker that keep holds, with what a report says about it.
type held struct{ launch, detail string }

// AgentWatch is what is kept about one agent.
type AgentWatch struct {
	Observation *herdr.Observation `json:"observation,omitempty"`
	Reported    uint64             `json:"reported,omitempty"` // last block, error or loss
	Spell       *Spell             `json:"spell"`              // the free spell, nil when not free

	// What this wait saw. A report is made only about an agent that it saw.
	seen bool
}

// Spell is a free spell.
type Spell struct {
	watch.Stalls
	NoWait         time.Time `json:"no_wait"` // the orchestrator: since when free with no wait
	NoWaitReported bool      `json:"no_wait_reported"`
}

// The kinds of report.
const (
	ReportBlocked  = "blocked"
	ReportError    = "error"
	ReportGone     = "gone"
	ReportStall    = "stall"
	ReportNoWait   = "no-wait"
	ReportQuestion = "question"
	ReportKept     = "kept"
)

// Report is one thing that a wait tells about an agent or a question.
type Report struct {
	Kind        string
	Agent       string
	Minutes     int
	Scope, Step string
	Assigned    time.Time // of the step of a stall
	Question    int
	Audience    string
	Detail      string // the cause and next step of a kept worker

	seq int64
}

// ReportLine is the line of a report, with its time in loc.
func ReportLine(r Report, loc *time.Location) string {
	switch r.Kind {
	case ReportStall:
		return fmt.Sprintf("agent %s: free for %d min, holds %s %s since %s", r.Agent, r.Minutes, r.Scope, r.Step, clock(r.Assigned, loc))
	case ReportNoWait:
		return fmt.Sprintf("agent %s: free for %d min with no wait running", r.Agent, r.Minutes)
	case ReportQuestion:
		return fmt.Sprintf("question %d: open for %d min, for %s", r.Question, r.Minutes, r.Audience)
	case ReportKept:
		return fmt.Sprintf("agent %s: kept: %s", r.Agent, r.Detail)
	}
	return fmt.Sprintf("agent %s: %s", r.Agent, r.Kind)
}

// NewWatch returns an empty watch state.
func NewWatch() *Watch {
	return &Watch{Version: 1, Agents: map[string]*AgentWatch{}, Questions: map[int]bool{}}
}

// ReadWatch decodes a watch state. No content is an empty one.
func ReadWatch(content []byte) (*Watch, error) {
	w := NewWatch()
	if content == nil {
		return w, nil
	}
	w.Version = 0
	if err := json.Unmarshal(content, w); err != nil {
		return NewWatch(), err
	}
	if w.Agents == nil {
		w.Agents = map[string]*AgentWatch{}
	}
	if w.Questions == nil {
		w.Questions = map[int]bool{}
	}
	for name, a := range w.Agents {
		if a == nil {
			delete(w.Agents, name)
		} else if a.Spell != nil {
			a.Spell.Init()
		}
	}
	// Retain question and resume history but discard old pane change numbers.
	switch w.Version {
	case 0:
		w.Agents = map[string]*AgentWatch{}
		w.Version = 1
	case 1:
		for name, a := range w.Agents {
			if a.Observation == nil || !a.Observation.Valid() || a.Reported > a.Observation.Occurrence ||
				(a.Spell != nil && !a.Observation.Free()) {
				return nil, fmt.Errorf("invalid observation for %s", name)
			}
		}
	default:
		return nil, fmt.Errorf("unsupported watch version %d", w.Version)
	}
	return w, nil
}

func (w *Watch) agent(name string) *AgentWatch {
	a := w.Agents[name]
	if a == nil {
		a = &AgentWatch{}
		w.Agents[name] = a
	}
	return a
}

// ObserveMember consumes the same launch transitions as the service.
// The timers, reports and actor cursor remain private to this wait.
func (w *Watch) ObserveMember(name string, m herdr.Member) (string, bool) {
	var old herdr.Observation
	if a := w.Agents[name]; a != nil && a.Observation != nil {
		old = *a.Observation
	}
	next, ok := m.Observe(old)
	if !ok {
		w.Lose(name)
		return "", false
	}
	// A launch ends once, whatever Core does with its address afterwards.
	if old.LaunchID == next.LaunchID && old.Status == ReportGone && next.Status == ReportGone {
		next = old
	}
	delete(w.held, name)
	delete(w.Kept, name)
	a := w.agent(name)
	if old.LaunchID != next.LaunchID {
		a.Reported = 0
	}
	a.Spell = watch.FreeSpell(a.Spell, old, next)
	if a.Spell != nil {
		a.Spell.Init()
	}
	a.Observation, a.seen = &next, true
	return next.Status, true
}

// Keep notes that keep holds a worker: it is not measured, and nothing else is
// told of it, until it is verified again. It says whether this actor has still
// to be told of the keep of this launch.
func (w *Watch) Keep(name, launch, detail string) bool {
	if a := w.Agents[name]; a != nil {
		a.Spell, a.seen = nil, false
	}
	if w.held == nil {
		w.held = map[string]held{}
	}
	w.held[name] = held{launch, detail}
	return w.Kept[name] != launch
}

// Told records that the actor was told of a keep.
func (w *Watch) Told(name string) {
	k, ok := w.held[name]
	if !ok {
		return
	}
	if w.Kept == nil {
		w.Kept = map[string]string{}
	}
	w.Kept[name] = k.launch
}

// Lose forgets what this wait saw of an agent that it can no longer ask about.
func (w *Watch) Lose(name string) {
	delete(w.held, name)
	if a := w.Agents[name]; a != nil {
		a.seen = false
	}
}

// Log takes the state of the round after a read of the log, and the seq of its
// last round.resume. A resume that is new restarts every measure.
func (w *Watch) Log(s *board.State, lastResume int64, now time.Time) {
	if !w.Advance(s, lastResume, now) {
		return
	}
	for _, a := range w.Agents {
		if a.Spell == nil {
			continue
		}
		a.Spell.Restart(now)
		if !a.Spell.NoWait.IsZero() {
			a.Spell.NoWait = now
		}
	}
}

func (w *Watch) floor(t time.Time) time.Time {
	if t.Before(w.Floor) {
		return w.Floor
	}
	return t
}

// Due returns the reports that are due at now, and the earliest later time at
// which one will be. orchestratorWaits is what the last probe of the wait of the
// orchestrator found, nil before there is one.
func (w *Watch) Due(s *board.State, c Config, orchestratorWaits *bool, now time.Time) (due []Report, next time.Time) {
	deadlines := watch.Deadlines{Now: now}
	minutes := func(since time.Time) int { return int(now.Sub(since) / time.Minute) }
	open := s.Status != "held"

	for _, name := range c.Watched {
		// A keep is told in a held round too: a resume could not be delivered.
		if k, kept := w.held[name]; kept {
			if w.Kept[name] != k.launch && (c.Role == Orchestrator || name == c.Orchestrator) {
				due = append(due, Report{Kind: ReportKept, Agent: name, Detail: k.detail})
			}
			continue
		}
		a := w.Agents[name]
		if a == nil || !a.seen {
			continue
		}
		if o := a.Observation; c.Role == Orchestrator && o != nil {
			if a.Reported != o.Occurrence && (o.Status == ReportBlocked || o.Status == ReportError || o.Status == ReportGone) {
				due = append(due, Report{Kind: o.Status, Agent: name})
			}
		}
		if a.Spell == nil || !open {
			continue
		}
		for _, h := range watch.Working(s, name) {
			start, ok := a.Spell.Steps[h.Seq]
			if !ok {
				start = w.floor(now)
				a.Spell.Steps[h.Seq] = start
			}
			if !a.Spell.Reported[h.Seq] && deadlines.Reached(start, c.Stall) {
				due = append(due, Report{Kind: ReportStall, Agent: name, Minutes: minutes(start), Scope: h.Scope,
					Step: h.Step.Step, Assigned: timeOf(h.At), seq: h.Seq})
			}
		}
		if c.Role != Assistant || name != c.Orchestrator || orchestratorWaits == nil {
			continue
		}
		if *orchestratorWaits {
			a.Spell.NoWait = time.Time{}
			continue
		}
		if a.Spell.NoWait.IsZero() {
			a.Spell.NoWait = w.floor(now)
		}
		if !a.Spell.NoWaitReported && deadlines.Reached(a.Spell.NoWait, c.Stall) {
			due = append(due, Report{Kind: ReportNoWait, Agent: name, Minutes: minutes(a.Spell.NoWait)})
		}
	}

	if c.Role != Assistant || !open {
		return due, deadlines.Next
	}
	for _, q := range s.Questions {
		if q.Answered != "" || !q.Blocking || w.Questions[q.Number] {
			continue
		}
		asked := timeOf(q.Asked)
		if deadlines.Reached(w.floor(asked), c.QuestionAge) {
			due = append(due, Report{Kind: ReportQuestion, Question: q.Number, Minutes: minutes(asked), Audience: q.Audience})
		}
	}
	return due, deadlines.Next
}

// Made records the reports that a wait has printed, so that none is made twice.
func (w *Watch) Made(reports []Report) {
	for _, r := range reports {
		if r.Kind == ReportQuestion {
			w.Questions[r.Question] = true
			continue
		}
		if r.Kind == ReportKept {
			w.Told(r.Agent)
			continue
		}
		a := w.agent(r.Agent)
		if a.Observation != nil && (r.Kind == ReportBlocked || r.Kind == ReportError || r.Kind == ReportGone) {
			a.Reported = a.Observation.Occurrence
			continue
		}
		switch r.Kind {
		case ReportStall:
			if a.Spell != nil {
				a.Spell.Reported[r.seq] = true
			}
		case ReportNoWait:
			if a.Spell != nil {
				a.Spell.NoWaitReported = true
			}
		}
	}
}
