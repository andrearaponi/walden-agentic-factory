package wait

// The watch of the agents and the questions. It is a value that is driven with
// observations and times: it reads no clock and calls nothing.

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// Config is what the rules of a wait depend on.
type Config struct {
	Actor, Role  string
	Watched      []string // the other agents of state/panes.tsv, in the order of its rows
	Orchestrator string
	Limit        time.Duration
	Stall        time.Duration
	QuestionAge  time.Duration
}

// The statuses of an agent: those of Herdr, and gone.
const (
	statusIdle    = "idle"
	statusDone    = "done"
	statusBlocked = "blocked"
	statusGone    = "gone"
)

// Obs is one answer of Herdr about an agent.
type Obs struct {
	Agent  string
	Status string // as Herdr says it, or "gone"
	Change int64  // its change number
	Place  string // of a gone agent: the other pane, or "" for nowhere
}

// Watch is the watch state of an actor, kept from one wait to the next.
type Watch struct {
	Agents    map[string]*AgentWatch `json:"agents"`
	Questions map[int]bool           `json:"questions"` // reported
	Resumed   int64                  `json:"resumed"`   // seq of the last round.resume acted on
	Floor     time.Time              `json:"floor"`     // no measure starts earlier
}

// AgentWatch is what is kept about one agent.
type AgentWatch struct {
	Blocked int64           `json:"blocked"` // the change number of the last blocked report
	Gone    map[string]bool `json:"gone"`    // the places reported since it was last in its pane
	Spell   *Spell          `json:"spell"`   // the free spell, nil when not free
	Last    string          `json:"last"`    // the last status seen

	// What this wait saw. A report is made only about an agent that it saw.
	seen   bool
	change int64
	place  string
}

// Spell is a free spell.
type Spell struct {
	Changes        []int64             `json:"changes"`
	Steps          map[int64]time.Time `json:"steps"` // seq of an assignment -> start of its stall measure
	Reported       map[int64]bool      `json:"reported"`
	NoWait         time.Time           `json:"no_wait"` // the orchestrator: since when free with no wait
	NoWaitReported bool                `json:"no_wait_reported"`
}

// The kinds of report.
const (
	ReportBlocked  = "blocked"
	ReportGone     = "gone"
	ReportStall    = "stall"
	ReportNoWait   = "no-wait"
	ReportQuestion = "question"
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

	change, seq int64
	place       string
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
	}
	return fmt.Sprintf("agent %s: %s", r.Agent, r.Kind)
}

// NewWatch returns an empty watch state.
func NewWatch() *Watch {
	return &Watch{Agents: map[string]*AgentWatch{}, Questions: map[int]bool{}}
}

// ReadWatch decodes a watch state. No content is an empty one.
func ReadWatch(content []byte) (*Watch, error) {
	w := NewWatch()
	if content == nil {
		return w, nil
	}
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
			a.Spell.init()
		}
	}
	return w, nil
}

func (s *Spell) init() {
	if s.Steps == nil {
		s.Steps = map[int64]time.Time{}
	}
	if s.Reported == nil {
		s.Reported = map[int64]bool{}
	}
}

func (s *Spell) took(change int64) bool {
	for _, c := range s.Changes {
		if c == change {
			return true
		}
	}
	return false
}

func (w *Watch) agent(name string) *AgentWatch {
	a := w.Agents[name]
	if a == nil {
		a = &AgentWatch{}
		w.Agents[name] = a
	}
	return a
}

// Observe takes one answer of Herdr. inWait says that this wait already had an
// answer about the agent, so it saw the change.
func (w *Watch) Observe(o Obs, inWait bool, now time.Time) {
	a := w.agent(o.Agent)
	if o.Status != statusGone {
		a.Gone = nil // found in its own pane
	}
	switch {
	case o.Status != statusIdle && o.Status != statusDone:
		a.Spell = nil
	case a.Spell != nil && a.Spell.took(o.Change):
	case a.Spell != nil && inWait && a.Last == statusDone && o.Status == statusIdle:
		// Herdr marks a completion as seen: no turn happened.
		a.Spell.Changes = append(a.Spell.Changes, o.Change)
	default:
		a.Spell = &Spell{Changes: []int64{o.Change}}
		a.Spell.init()
	}
	a.Last, a.seen, a.change, a.place = o.Status, true, o.Change, o.Place
}

// Lose forgets what this wait saw of an agent that it can no longer ask about.
func (w *Watch) Lose(name string) { w.agent(name).seen = false }

// Log takes the state of the round after a read of the log, and the seq of its
// last round.resume. A resume that is new restarts every measure.
func (w *Watch) Log(s *board.State, lastResume int64, now time.Time) {
	if lastResume <= w.Resumed || s.Status != "open" {
		return
	}
	w.Resumed, w.Floor = lastResume, now
	for _, a := range w.Agents {
		if a.Spell == nil {
			continue
		}
		for seq := range a.Spell.Steps {
			a.Spell.Steps[seq] = now
		}
		if !a.Spell.NoWait.IsZero() {
			a.Spell.NoWait = now
		}
	}
}

type held struct {
	scope string
	step  *board.Step
}

// working returns the open steps that an agent holds and is working on, in the
// order of their assignment.
func working(s *board.State, agent string) []held {
	var out []held
	add := func(scope string, step *board.Step) {
		if step != nil && step.Holder == agent && step.Status == "working" {
			out = append(out, held{scope, step})
		}
	}
	for _, item := range s.Items {
		add(item.ID, item.Step)
	}
	for name, track := range s.RoundSteps {
		add(name, track.Step)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].step.Seq < out[j].step.Seq })
	return out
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
	// reached says whether a measure is complete, and keeps the earliest that is not.
	reached := func(start time.Time, limit time.Duration) bool {
		at := start.Add(limit)
		if !now.Before(at) {
			return true
		}
		if next.IsZero() || at.Before(next) {
			next = at
		}
		return false
	}
	minutes := func(since time.Time) int { return int(now.Sub(since) / time.Minute) }
	open := s.Status != "held"

	for _, name := range c.Watched {
		a := w.Agents[name]
		if a == nil || !a.seen {
			continue
		}
		if c.Role == Orchestrator {
			if a.Last == statusBlocked && a.change != a.Blocked {
				due = append(due, Report{Kind: ReportBlocked, Agent: name, change: a.change})
			}
			if a.Last == statusGone && !a.Gone[a.place] {
				due = append(due, Report{Kind: ReportGone, Agent: name, place: a.place})
			}
		}
		if a.Spell == nil || !open {
			continue
		}
		for _, h := range working(s, name) {
			start, ok := a.Spell.Steps[h.step.Seq]
			if !ok {
				start = w.floor(now)
				a.Spell.Steps[h.step.Seq] = start
			}
			if !a.Spell.Reported[h.step.Seq] && reached(start, c.Stall) {
				due = append(due, Report{Kind: ReportStall, Agent: name, Minutes: minutes(start), Scope: h.scope,
					Step: h.step.Step, Assigned: timeOf(h.step.At), seq: h.step.Seq})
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
		if !a.Spell.NoWaitReported && reached(a.Spell.NoWait, c.Stall) {
			due = append(due, Report{Kind: ReportNoWait, Agent: name, Minutes: minutes(a.Spell.NoWait)})
		}
	}

	if c.Role != Assistant || !open {
		return due, next
	}
	for _, q := range s.Questions {
		if q.Answered != "" || !q.Blocking || w.Questions[q.Number] {
			continue
		}
		asked := timeOf(q.Asked)
		if reached(w.floor(asked), c.QuestionAge) {
			due = append(due, Report{Kind: ReportQuestion, Question: q.Number, Minutes: minutes(asked), Audience: q.Audience})
		}
	}
	return due, next
}

// Made records the reports that a wait has printed, so that none is made twice.
func (w *Watch) Made(reports []Report) {
	for _, r := range reports {
		if r.Kind == ReportQuestion {
			w.Questions[r.Question] = true
			continue
		}
		a := w.agent(r.Agent)
		switch r.Kind {
		case ReportBlocked:
			a.Blocked = r.change
		case ReportGone:
			if a.Gone == nil {
				a.Gone = map[string]bool{}
			}
			a.Gone[r.place] = true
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
