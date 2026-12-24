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

// Progress is what the part Progress says about one round.
type Progress struct {
	// Damaged says that a complete line of the log is not valid. Nothing that
	// this part takes from the log is known then.
	Damaged bool

	Items  ProgressCounts
	Rounds []RoundStep // integration, test and verify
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
	snap  *round.Snapshot
	files progressFiles
	now   time.Time
}

// progressFacts decides what Progress says: about the round, and about each
// item in the order of the log.
func progressFacts(in progressInput) (*Progress, []*ItemProgress) {
	if len(in.snap.Report.Problems) > 0 {
		return &Progress{Damaged: true}, nil
	}
	state := in.snap.State
	p := &Progress{}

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
		items[i] = ip
		p.Items.count(it, ip.State)
	}

	for _, name := range board.RoundStepNames() {
		p.Rounds = append(p.Rounds, RoundStep{Step: name, State: roundStepState(state.RoundSteps[name], in.now)})
	}
	return p, items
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
