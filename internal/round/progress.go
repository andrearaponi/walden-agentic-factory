package round

// What each item and the round last produced, read from the events and from the
// state that they give. These functions know nothing of the clock, of Core or
// of the close marker.

import (
	"sort"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// ItemResult is the last thing that an item produced.
type ItemResult struct {
	Step  string // the step that was closed
	Phase string // the phase that was approved
	Repo  string // the repository of a merge that was done
	Seq   int64
	At    string
}

// LastResult is the last closed step, approval or done merge of it, or nil
// when the item has produced nothing yet.
func LastResult(it *board.Item) *ItemResult {
	var out *ItemResult
	later := func(r ItemResult) {
		if out == nil || r.Seq > out.Seq {
			out = &r
		}
	}
	if d := it.LastDone; d != nil {
		later(ItemResult{Step: d.Step, Seq: d.Seq, At: d.At})
	}
	if n := len(it.Approvals); n > 0 {
		a := it.Approvals[n-1]
		later(ItemResult{Phase: a.Phase, Seq: a.Seq, At: a.At})
	}
	for _, m := range it.Merges {
		if m.Done {
			later(ItemResult{Repo: m.Repo, Seq: m.Seq, At: m.At})
		}
	}
	return out
}

// Corrections are the fixes steps of an item, by the last review before the
// first assignment of each.
type Corrections struct {
	AfterRound0     int
	AfterCodeReview int
	BeforeReview    int
	// LastClosed is the seq of the last fixes step that was closed, or 0.
	LastClosed int64
}

// CorrectionsByItem counts the corrections of every item. A correction is a
// fixes step, from its assignment until it is closed, replaced by another step
// or dropped with its item.
func CorrectionsByItem(events []board.Event) map[string]Corrections {
	out := map[string]Corrections{}
	open := map[string]bool{}
	reviewed := map[string]int64{} // the round number of the last review
	for _, e := range events {
		if e.Item == nil {
			continue
		}
		id := *e.Item
		switch e.Type {
		case "review.round":
			reviewed[id] = numVal(decodeData(e.Data), "round")
		case "item.dropped":
			open[id] = false
		case "step.done":
			if strVal(decodeData(e.Data), "step") == "fixes" {
				open[id] = false
				c := out[id]
				c.LastClosed = e.Seq
				out[id] = c
			}
		case "item.assigned":
			if strVal(decodeData(e.Data), "step") != "fixes" {
				open[id] = false
				continue
			}
			if open[id] {
				continue
			}
			open[id] = true
			c := out[id]
			switch round, ok := reviewed[id]; {
			case !ok:
				c.BeforeReview++
			case round == 0:
				c.AfterRound0++
			default:
				c.AfterCodeReview++
			}
			out[id] = c
		}
	}
	return out
}

// OpenFindings are the findings of a track that are still open, by severity.
func OpenFindings(t *board.Track) board.Counts {
	var c board.Counts
	for _, f := range t.Findings {
		if f.State != "open" {
			continue
		}
		switch f.Severity {
		case "blocker":
			c.Blocker++
		case "major":
			c.Major++
		case "minor":
			c.Minor++
		case "nit":
			c.Nit++
		}
	}
	return c
}

// StoppedAt is the last block or pause of the open step of a scope. An empty
// item is a round step.
func StoppedAt(events []board.Event, item string, step *board.Step) (seq int64, at string) {
	for i := len(events) - 1; i >= 0 && events[i].Seq > step.Seq; i-- {
		e := events[i]
		if e.Type != "step.blocked" && e.Type != "step.paused" || scopeOf(e) != item {
			continue
		}
		if strVal(decodeData(e.Data), "step") == step.Step {
			return e.Seq, e.At
		}
	}
	return 0, ""
}

// scopeOf is the item of an event, or empty for an event without one.
func scopeOf(e board.Event) string {
	if e.Item == nil {
		return ""
	}
	return *e.Item
}

// LastRoundStep is the round step that was closed last: its name, the closing,
// and whether a review closed it. It returns a nil closing when none was.
func LastRoundStep(state *board.State) (name string, done *board.Done, byReview bool) {
	var rounds []board.Round
	for _, step := range board.RoundStepNames() {
		t := state.RoundSteps[step]
		if t == nil || t.LastDone == nil || done != nil && t.LastDone.Seq < done.Seq {
			continue
		}
		name, done, rounds = step, t.LastDone, t.Rounds
	}
	for _, r := range rounds {
		if r.Seq == done.Seq {
			byReview = true
		}
	}
	return name, done, byReview
}

// MoveKind says what kind of next move somebody owes.
type MoveKind int

// The moves that a log can show as owed.
const (
	MoveNextStep       MoveKind = iota // an item with no open step
	MoveStoppedStep                    // a blocked or paused step of an item or of the round
	MoveQuestion                       // an unanswered blocking question
	MoveMerge                          // an open merge request
	MoveAfterRoundStep                 // what comes after the round step closed last
)

// Move is a next move that somebody owes, and the event that made it due.
type Move struct {
	Kind     MoveKind
	Owner    string // orchestrator, assistant, or the audience of a question
	Item     string // empty for a move of the round
	Step     string // the step that stopped, or the round step that was closed
	State    string // blocked or paused
	Repo     string
	Question int
	Seq      int64
	At       string
}

// Reported says that it is a standalone diagnostic that has reported its
// result.
func Reported(it *board.Item) bool {
	return it.Scope == "diagnostic-only" && it.Step == nil && it.LastDone != nil && it.LastDone.Step == "reproduction"
}

// Moves returns who owes what and since when, the oldest first. It knows nothing
// of hold and close: the caller drops the list then.
func Moves(events []board.Event, state *board.State) []Move {
	out := owed(state, OpenMerges(events, state))
	dueSince(out, events, state)
	if name, done, ok := afterRoundStep(state, out, deliveredSeq(events)); ok {
		m := Move{Kind: MoveAfterRoundStep, Owner: "assistant", Step: name}
		m.Seq, m.At = becameDue(events, done.Seq)
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// owed is the moves that the state and the open merges show: the next step of an
// item, a stopped step, a blocking question and a merge. They decide whether an
// item is settled for the move after a round step, which is never its own input.
func owed(state *board.State, merges []OpenMerge) []Move {
	asked := map[string]bool{} // items with an unanswered blocking question
	for _, q := range state.Questions {
		if q.Blocking && q.Answered == "" && q.Item != "" {
			asked[q.Item] = true
		}
	}

	var out []Move
	stopped := func(item string, step *board.Step) {
		if step.Status != "blocked" && step.Status != "paused" {
			return
		}
		owner := "orchestrator"
		if step.Step == "test" {
			owner = "assistant"
		}
		out = append(out, Move{Kind: MoveStoppedStep, Owner: owner, Item: item, Step: step.Step, State: step.Status})
	}
	for _, it := range state.Items {
		switch {
		case asked[it.ID]:
		case it.Step != nil:
			stopped(it.ID, it.Step)
		case IsOpen(it.Phase) && it.Phase != "queued" && !Reported(it) && LastResult(it) != nil:
			out = append(out, Move{Kind: MoveNextStep, Owner: "orchestrator", Item: it.ID})
		}
	}
	for _, name := range board.RoundStepNames() {
		if t := state.RoundSteps[name]; t != nil && t.Step != nil {
			stopped("", t.Step)
		}
	}
	for _, q := range state.Questions {
		if q.Blocking && q.Answered == "" {
			out = append(out, Move{Kind: MoveQuestion, Owner: q.Audience, Item: q.Item, Question: q.Number})
		}
	}
	for _, m := range merges {
		out = append(out, Move{Kind: MoveMerge, Owner: "assistant", Item: m.Item, Repo: m.Repo, Seq: m.FirstRequestSeq})
	}
	return out
}

// dueSince writes into each move the event that made it due.
func dueSince(moves []Move, events []board.Event, state *board.State) {
	items := map[string]*board.Item{}
	for _, it := range state.Items {
		items[it.ID] = it
	}
	questions := map[int]*board.Question{}
	for _, q := range state.Questions {
		questions[q.Number] = q
	}
	at := map[int64]string{}
	asked := map[int]int64{}       // question number to the seq that asked it
	answered := map[string]int64{} // item to the last answer to a blocking question of it
	for _, e := range events {
		at[e.Seq] = e.At
		switch e.Type {
		case "question.asked":
			asked[int(numVal(decodeData(e.Data), "number"))] = e.Seq
		case "question.answered":
			if q := questions[int(numVal(decodeData(e.Data), "number"))]; q != nil && q.Blocking && q.Item != "" {
				answered[q.Item] = e.Seq
			}
		}
	}

	for i := range moves {
		m := &moves[i]
		switch m.Kind {
		case MoveNextStep:
			m.Seq = max(LastResult(items[m.Item]).Seq, answered[m.Item])
		case MoveStoppedStep:
			var step *board.Step
			if it := items[m.Item]; it != nil {
				step = it.Step
			} else {
				step = state.RoundSteps[m.Step].Step
			}
			m.Seq, _ = StoppedAt(events, m.Item, step)
			m.Seq = max(m.Seq, answered[m.Item])
		case MoveQuestion:
			m.Seq = asked[m.Question]
		}
		m.At = at[m.Seq]
	}
}

// deliveredSeq is the seq of the last delivery.merged, or 0.
func deliveredSeq(events []board.Event) int64 {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Type == "delivery.merged" {
			return events[i].Seq
		}
	}
	return 0
}

// afterRoundStep is the condition of the move after a round step: a round step
// was closed, none is open, no delivery followed the closing and every item is
// settled.
func afterRoundStep(state *board.State, moves []Move, delivered int64) (string, *board.Done, bool) {
	name, done, _ := LastRoundStep(state)
	if done == nil || delivered > done.Seq {
		return "", nil, false
	}
	for _, t := range state.RoundSteps {
		if t.Step != nil {
			return "", nil, false
		}
	}
	named := map[string]bool{}
	for _, m := range moves {
		named[m.Item] = true
	}
	for _, it := range state.Items {
		switch {
		case it.Dropped:
		case it.Phase != "integrated" && it.Phase != "delivered" && !Reported(it):
			return "", nil, false
		case it.Step != nil || named[it.ID]:
			return "", nil, false
		}
	}
	return name, done, true
}

// becameDue is the event after which the condition of the move after a round
// step last became true. The state keeps neither the time of a drop nor that of
// a delivery, so the events are folded once more and the condition is asked
// after each one from the closing of the step on; before it the step was open.
func becameDue(events []board.Event, closing int64) (int64, string) {
	state := &board.State{}
	var delivered int64
	var assigned []board.Event // the last assignment of each item, for the merges
	place := map[string]int{}
	var due board.Event
	holds := false
	for _, e := range events {
		if board.Apply(state, e) != nil {
			continue
		}
		switch {
		case e.Type == "delivery.merged":
			delivered = e.Seq
		case e.Type == "item.assigned" && e.Item != nil:
			if i, ok := place[*e.Item]; ok {
				assigned[i] = e
			} else {
				place[*e.Item] = len(assigned)
				assigned = append(assigned, e)
			}
		}
		if e.Seq < closing {
			continue
		}
		_, _, now := afterRoundStep(state, owed(state, OpenMerges(assigned, state)), delivered)
		if now && !holds {
			due = e
		}
		holds = now
	}
	return due.Seq, due.At
}
