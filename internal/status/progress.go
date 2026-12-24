package status

// The part Progress of the page: what is done, what runs and what is left. It
// is decided here, from the reading that status makes anyway, and
// internal/web writes its words. factory status, its JSON and factory serve do
// not ask for it.

import (
	"slices"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// The states of an item. The first that applies is its state.
const (
	stateDropped        = "dropped"
	stateMergeRequested = "merge requested"
	stateDelivered      = "delivered"
	stateIntegrated     = "integrated"
	stateReported       = "reported"
	stateQuestion       = "question open"
	stateNotStarted     = "not started"
	stateNextStep       = "next step not given"
)

// What is known about the processes of a background command.
const (
	ProcessThere   = "there"   // the process that holds the lock is there
	ProcessGroup   = "group"   // it is gone, and the group of the command is there
	ProcessUnknown = "unknown" // neither is found
)

// Progress is what the part Progress says about one round.
type Progress struct {
	// Damaged says that a complete line of the log is not valid. Nothing that
	// this part takes from the log is known then.
	Damaged bool

	Items  ProgressCounts
	Rounds []RoundStep // integration, test and verify
	Paused bool        // the round is held

	Answers Answers

	Core     bool        // Core answered for this reading
	Working  []AgentWork // the agents that work, by the order of the team
	NotKnown int         // agents whose state Core does not know

	CommandsUnknown bool // the lock folder cannot be listed
	Commands        []Command

	InTheWay  *InTheWay // nil: the round is closed or delivered
	OpenSteps []OpenStep
}

// Answers is the numbers of the unanswered blocking questions, by who answers.
type Answers struct{ Operator, Assistant []int }

// StepRef names an open step.
type StepRef struct {
	Item  string // empty for a step of the round
	Step  string
	On    string // what a review step reads
	State string // open, blocked or paused
}

// AgentWork is an agent that works at the reading, with its open steps.
type AgentWork struct {
	Name  string
	Steps []StepRef
}

// OpenStep is an open step with its holder and the state of the holder.
type OpenStep struct {
	StepRef
	Holder, Holding string
}

// Command is a command of this factory that holds an exclusive resource.
type Command struct {
	Resource string
	Item     string // the item in whose worktree it was started, or empty
	Aged     bool   // the start time could be read
	Minutes  int
	Process  string // ProcessThere, ProcessGroup or ProcessUnknown
}

// InTheWay is what is known to hold up the end of the project.
type InTheWay struct {
	First  *Obstacle
	Others int
	// RoundStepsClosed says that no item is left and the three steps of the
	// round are closed. Whether they passed, the log does not say.
	RoundStepsClosed bool
}

// Obstacle is an open question, a stopped step or an item not started.
type Obstacle struct {
	Item       string
	Question   int    // the number of a question, or 0
	Audience   string // of the question
	Step       string // the stopped step, or empty
	State      string // blocked or paused
	Mover      string // who can move the step on; empty in a held round
	NotStarted bool
}

// Mover is who can move an item on.
type Mover struct {
	Name    string
	Holding string // the state of the holder of the step, empty for another
}

// ProgressCounts counts the items by their state.
type ProgressCounts struct {
	Total          int // items that are neither dropped nor a reported diagnostic
	Integrated     int // the delivered ones included
	Delivered      int
	Left           int
	MergeRequested int // of those left
	PartMerged     int // integrated or delivered by phase, with a merge still open
	Dropped        int
	Reported       int
}

// RoundStep is a step of the round and where it stands.
type RoundStep struct {
	Step  string
	State string // closed, open, blocked, paused, not started
}

// ItemProgress is what Progress adds to the row of an item.
type ItemProgress struct {
	State string
	Done  bool // delivered, integrated or reported

	Review     *CodeReview // nil: no implementation and no code review yet
	Tasks      []TaskCount // one for each repository whose task document is read
	LastResult string      // when the next step is not given

	// Movers is who can move an item on that does not move by itself, and Rest
	// says why nobody is named: paused or closed.
	Movers []Mover
	Rest   string
}

// TaskCount is the tasks that are checked off in the task document of an item
// in one repository. A checked box is not evidence that still holds.
type TaskCount struct {
	Repo        string
	Known       bool // the document could be read as one
	Done, Total int  // a task with subtasks counts by them
	Tasks       []Task
}

// Task is one box of a task document.
type Task struct {
	Title   string // with its number
	Checked bool
}

// CodeReview is what the last code review of an item left.
type CodeReview struct {
	Reviewed bool
	Open     board.Counts // its findings and the earlier ones that are still open
	Later    []string     // the steps closed after it
}

// Clean says that no blocker and no major is open.
func (c CodeReview) Clean() bool { return c.Open.Blocker == 0 && c.Open.Major == 0 }

// progressInput is one reading of the round, as progressFacts needs it.
type progressInput struct {
	data   *Data // the answer of status: agents, Core and the lock folder
	snap   *round.Snapshot
	files  progressFiles
	closed bool
	now    time.Time
}

// progressFacts decides what Progress says: about the round, and about each
// item in the order of the log.
func progressFacts(in progressInput) (*Progress, []*ItemProgress) {
	if len(in.snap.Report.Problems) > 0 {
		return &Progress{Damaged: true}, nil
	}
	state := in.snap.State
	p := &Progress{Paused: state.Status == "held", Core: in.data.Herdr, CommandsUnknown: in.data.ResourcesUnknown}
	rest := ""
	switch {
	case in.closed:
		rest = "closed"
	case p.Paused:
		rest = "paused"
	}
	moves := round.Moves(in.snap.Events, state)

	requested := map[string]bool{}
	for _, m := range round.OpenMerges(in.snap.Events, state) {
		requested[m.Item] = true
	}
	asked := map[string]bool{}
	for _, q := range state.Questions {
		if q.Blocking && q.Answered == "" && q.Item != "" {
			asked[q.Item] = true
		}
	}
	history := map[string][]round.Activity{}
	for _, a := range round.Activities(in.snap.Events, state) {
		history[a.Item] = append(history[a.Item], a)
	}

	items := make([]*ItemProgress, len(state.Items))
	for i, it := range state.Items {
		ip := &ItemProgress{State: itemState(it, requested[it.ID], asked[it.ID], in.now)}
		ip.Done = ip.State == stateDelivered || ip.State == stateIntegrated || ip.State == stateReported
		ip.Review = codeReview(it, history[it.ID])
		for _, doc := range in.files.tasks[it.ID] {
			ip.Tasks = append(ip.Tasks, taskCount(doc))
		}
		if ip.State == stateNextStep {
			ip.LastResult = resultWords(it, in.now)
		}
		if !ip.Done && !it.Dropped && !moving(in.data, it, asked[it.ID]) {
			if rest != "" {
				ip.Rest = rest
			} else {
				ip.Movers = movers(in.data, it, moves)
			}
		}
		items[i] = ip
		p.Items.count(it, ip.State)
	}

	for _, name := range board.RoundStepNames() {
		p.Rounds = append(p.Rounds, RoundStep{Step: name, State: roundStepState(state.RoundSteps[name], in.now)})
	}
	p.Answers = answers(state)
	p.OpenSteps = openSteps(in.data, state, in.now)
	p.Working, p.NotKnown = working(in.data, p.OpenSteps)
	p.Commands = commands(in.files.commands, in.now)
	if !in.closed && !delivered(p.Items) {
		p.InTheWay = inTheWay(state, moves, items, p)
	}
	return p, items
}

func answers(state *board.State) Answers {
	var out Answers
	for _, q := range state.Questions {
		switch {
		case !q.Blocking || q.Answered != "":
		case q.Audience == "operator":
			out.Operator = append(out.Operator, q.Number)
		default:
			out.Assistant = append(out.Assistant, q.Number)
		}
	}
	slices.Sort(out.Operator)
	slices.Sort(out.Assistant)
	return out
}

// openSteps is the open steps of the items in the order of the log, then those
// of the round.
func openSteps(d *Data, state *board.State, now time.Time) []OpenStep {
	var out []OpenStep
	add := func(item string, step *board.Step) {
		out = append(out, OpenStep{
			StepRef: StepRef{Item: item, Step: step.Step, On: step.On, State: healthStep(step, now).State},
			Holder:  step.Holder, Holding: holding(d, step.Holder),
		})
	}
	for _, it := range state.Items {
		if !it.Dropped && it.Step != nil {
			add(it.ID, it.Step)
		}
	}
	for _, name := range board.RoundStepNames() {
		if t := state.RoundSteps[name]; t != nil && t.Step != nil {
			add("", t.Step)
		}
	}
	return out
}

// holding is the state that Core gives for the holder of a step. A refused
// worker has the words of the Agents section, without its address.
func holding(d *Data, name string) string {
	i := slices.IndexFunc(d.Agents, func(a Agent) bool { return a.Name == name })
	if !d.Herdr || i < 0 {
		return "unknown"
	}
	switch a := d.Agents[i]; {
	case a.TakenByPane != "":
		return "not running: another agent has its name"
	case a.Cause != "":
		return a.Status + ": " + a.ShortCause
	case a.Status == "idle" || a.Status == "done":
		return "free"
	case a.Status == "working" || a.Status == "blocked" || a.Status == "error" || a.Status == "not running":
		return a.Status
	}
	return "unknown"
}

// working is the agents that work, each with its open steps, and the number of
// those whose state is not known. It counts as the head of the panel does.
func working(d *Data, steps []OpenStep) ([]AgentWork, int) {
	if !d.Herdr {
		return nil, 0
	}
	var out []AgentWork
	unknown := 0
	for _, a := range d.Agents {
		switch a.Status {
		case "working":
			work := AgentWork{Name: a.Name}
			for _, s := range steps {
				if s.Holder == a.Name {
					work.Steps = append(work.Steps, s.StepRef)
				}
			}
			out = append(out, work)
		case "unknown", "?":
			unknown++
		}
	}
	return out, unknown
}

func commands(held []command, now time.Time) []Command {
	var out []Command
	for _, c := range held {
		shown := Command{Resource: c.resource, Item: c.item, Process: c.process}
		if !c.since.IsZero() {
			shown.Aged, shown.Minutes = true, ageAt(c.since.Format(time.RFC3339), now).Minutes
		}
		out = append(out, shown)
	}
	return out
}

// moving says that the holder of the open step of it works and that nothing
// waits for an answer.
func moving(d *Data, it *board.Item, asked bool) bool {
	return !asked && it.Step != nil && it.Step.Status != "blocked" && it.Step.Status != "paused" &&
		holding(d, it.Step.Holder) == "working"
}

// movers is the owners of the moves of Health for it, and the holder of a step
// that is neither blocked nor paused.
func movers(d *Data, it *board.Item, moves []round.Move) []Mover {
	var out []Mover
	add := func(m Mover) {
		if !slices.ContainsFunc(out, func(have Mover) bool { return have.Name == m.Name }) {
			out = append(out, m)
		}
	}
	for _, m := range moves {
		if m.Item == it.ID {
			add(Mover{Name: m.Owner})
		}
	}
	if s := it.Step; s != nil && s.Status != "blocked" && s.Status != "paused" {
		add(Mover{Name: s.Holder, Holding: holding(d, s.Holder)})
	}
	return out
}

// delivered says that the round has a delivered item and no item that is not
// delivered, a reported diagnostic or dropped.
func delivered(c ProgressCounts) bool { return c.Delivered > 0 && c.Delivered == c.Total }

// inTheWay is what is known to hold up the end: first the open questions, then
// the stopped steps, each in the order of Health, then the items not started.
func inTheWay(state *board.State, moves []round.Move, items []*ItemProgress, p *Progress) *InTheWay {
	var found []Obstacle
	for _, m := range moves {
		if m.Kind == round.MoveQuestion {
			found = append(found, Obstacle{Item: m.Item, Question: m.Question, Audience: m.Owner})
		}
	}
	for _, m := range moves {
		if m.Kind != round.MoveStoppedStep {
			continue
		}
		o := Obstacle{Item: m.Item, Step: m.Step, State: m.State, Mover: m.Owner}
		if p.Paused {
			o.Mover = ""
		}
		found = append(found, o)
	}
	for i, it := range state.Items {
		if items[i].State == stateNotStarted {
			found = append(found, Obstacle{Item: it.ID, NotStarted: true})
		}
	}
	out := &InTheWay{}
	if len(found) > 0 {
		out.First, out.Others = &found[0], len(found)-1
	}
	out.RoundStepsClosed = p.Items.Left == 0 &&
		!slices.ContainsFunc(p.Rounds, func(r RoundStep) bool { return r.State != "closed" })
	return out
}

func itemState(it *board.Item, requested, asked bool, now time.Time) string {
	switch {
	case it.Dropped:
		return stateDropped
	case requested:
		return stateMergeRequested
	case it.Phase == "delivered":
		return stateDelivered
	case it.Phase == "integrated":
		return stateIntegrated
	case round.Reported(it):
		return stateReported
	case it.Step != nil:
		return healthStep(it.Step, now).State
	case asked:
		return stateQuestion
	case it.Phase == "queued":
		return stateNotStarted
	}
	return stateNextStep
}

func (c *ProgressCounts) count(it *board.Item, state string) {
	switch state {
	case stateDropped:
		c.Dropped++
		return
	case stateReported:
		c.Reported++
		return
	}
	c.Total++
	switch state {
	case stateDelivered:
		c.Integrated++
		c.Delivered++
	case stateIntegrated:
		c.Integrated++
	default:
		c.Left++
	}
	if state == stateMergeRequested {
		c.MergeRequested++
		if it.Phase == "integrated" || it.Phase == "delivered" {
			c.PartMerged++
		}
	}
}

// codeReview is what the last code review of it left, or nil when it has had
// neither an implementation nor a code review. A later round 0 is no code
// review, and its findings are not among those that stay open here.
func codeReview(it *board.Item, history []round.Activity) *CodeReview {
	verdict := round.LastVerdict(it)
	if verdict == nil {
		if slices.ContainsFunc(history, func(a round.Activity) bool { return a.Step == "implementation" }) {
			return &CodeReview{}
		}
		return nil
	}
	// The findings are in the order of the rounds, so the counts of the rounds
	// up to the verdict say how many the track had then.
	had := 0
	for _, r := range it.Rounds {
		had += r.Counts.Blocker + r.Counts.Major + r.Counts.Minor + r.Counts.Nit
		if r.Seq == verdict.Seq {
			break
		}
	}
	out := &CodeReview{Reviewed: true,
		Open: round.OpenFindings(&board.Track{Findings: it.Findings[:min(had, len(it.Findings))]})}
	for _, a := range history {
		if a.Closed && !round.ReviewStep(a.Step) && a.End > verdict.Seq && !slices.Contains(out.Later, a.Step) {
			out.Later = append(out.Later, a.Step)
		}
	}
	return out
}

// taskCount counts the tasks of a document. A task that has subtasks counts by
// them.
func taskCount(doc taskDoc) TaskCount {
	out := TaskCount{Repo: doc.repo, Known: doc.known}
	if !doc.known {
		return out
	}
	parents := map[string]bool{}
	for _, t := range doc.tasks {
		if parent, _, sub := strings.Cut(t.number, "."); sub {
			parents[parent] = true
		}
	}
	for _, t := range doc.tasks {
		out.Tasks = append(out.Tasks, Task{Title: t.number + " " + t.title, Checked: t.checked})
		if parents[t.number] {
			continue
		}
		out.Total++
		if t.checked {
			out.Done++
		}
	}
	return out
}

// resultWords is the last result of it in the words of Health, without the id.
func resultWords(it *board.Item, now time.Time) string {
	var b strings.Builder
	for _, part := range healthItem(it, round.Corrections{}, now).resultParts()[2:] {
		b.WriteString(part.Text)
	}
	return b.String()
}

func roundStepState(t *board.Track, now time.Time) string {
	switch {
	case t != nil && t.Step != nil:
		return healthStep(t.Step, now).State
	case t != nil && t.LastDone != nil:
		return "closed"
	}
	return "not started"
}
