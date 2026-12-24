package wait

// What each actor still has to do: the table of the moves. An event of the log
// asks for a move and a later event settles it, whatever any cursor holds.

import (
	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// MoveKind says what has to be done.
type MoveKind int

// The kinds of move.
const (
	Work          MoveKind = iota // the holder: work on a step
	FollowItem                    // the orchestrator: what follows a result of an item
	FollowStopped                 // the orchestrator: a stopped integration or verify
	FollowRound                   // the assistant: what follows another result of a round step
	Answer                        // the assistant: a question
	Merge                         // the assistant: a merge request
)

// Move is something that an actor has to do, or had to until an event settled
// it.
type Move struct {
	Kind   MoveKind
	Owner  string // the holder by name for Work, and otherwise a role
	Item   string // empty for a move of the round
	Step   string // the step of a Work move and of a round step
	Repo   string // of a merge
	Commit string // the last requested commit of a merge
	Number int    // of a question
	Asked  board.Event
	// Settled is the event that settled the move, and nil while it is open.
	Settled *board.Event

	// otherAssigned says that another round step was assigned after the result
	// that asked for a FollowRound move.
	otherAssigned bool
}

// For says whether the move is one of an actor with a role. Work belongs to the
// holder by name, and every other move to a role.
func (m Move) For(actor, role string) bool {
	if m.Kind == Work {
		return m.Owner == actor
	}
	return m.Owner == role
}

// Moves returns every move that the events ask for, in the order of the events
// that asked, open and settled. It knows nothing of hold and close. The meaning
// of an open step, an unanswered question and an open merge request is that of
// the board and of round.OpenMerges: only what settles a result is decided here.
func Moves(events []board.Event) ([]Move, error) {
	state := &board.State{}
	var moves []Move
	for i := range events {
		e := events[i]
		if err := board.Apply(state, e); err != nil {
			return nil, err
		}
		d := dataOf(e)
		var merges []round.OpenMerge
		if e.Item != nil {
			merges = round.OpenMerges(events[:i+1], state)
		}
		for n := range moves {
			if m := &moves[n]; m.Settled == nil && m.settledBy(e, state, merges) {
				m.Settled = &events[i]
			}
		}
		item := ""
		if e.Item != nil {
			item = *e.Item
		}
		switch e.Type {
		case "item.assigned":
			moves = append(moves, Move{Kind: Work, Owner: d.To, Item: item, Step: d.Step, Asked: e})
		case "step.done", "step.blocked", "step.paused", "review.round":
			moves = append(moves, followUp(e, item))
		case "question.asked":
			moves = append(moves, Move{Kind: Answer, Owner: Assistant, Item: item, Number: d.Number, Asked: e})
		case "merge.requested":
			// A request that repeats an open one is not the first: it asks for
			// nothing new.
			for _, om := range merges {
				if om.FirstRequestSeq == e.Seq {
					moves = append(moves, Move{Kind: Merge, Owner: Assistant, Item: om.Item, Repo: om.Repo,
						Commit: om.Commit, Asked: e})
				}
			}
		}
	}
	return moves, nil
}

// followUp is the move that a result asks for.
func followUp(e board.Event, item string) Move {
	if item != "" {
		return Move{Kind: FollowItem, Owner: Orchestrator, Item: item, Asked: e}
	}
	step := Scope(e)
	stopped := e.Type == "step.blocked" || e.Type == "step.paused"
	if stopped && (step == "integration" || step == "verify") {
		return Move{Kind: FollowStopped, Owner: Orchestrator, Step: step, Asked: e}
	}
	return Move{Kind: FollowRound, Owner: Assistant, Step: step, Asked: e}
}

func isResult(typ string) bool {
	switch typ {
	case "step.done", "step.blocked", "step.paused", "review.round":
		return true
	}
	return false
}

// settledBy says whether an event, already applied to the state, settles an
// open move. merges are the open merge requests after an event of an item.
func (m *Move) settledBy(e board.Event, state *board.State, merges []round.OpenMerge) bool {
	sameItem := e.Item != nil && *e.Item == m.Item
	switch m.Kind {
	case Work:
		step := openStep(state, m.Item, m.Step)
		return step == nil || step.Seq != m.Asked.Seq || step.Status != "working"
	case FollowItem:
		if !sameItem {
			return false
		}
		switch e.Type {
		case "item.assigned", "merge.requested", "merge.done", "item.dropped":
			return true
		case "question.asked", "decision":
			// A diagnostic reports once: asking about it, or deciding, follows.
			return m.Asked.Type == "step.done" && diagnostic(state, m.Item)
		}
		return isResult(e.Type)
	case FollowStopped, FollowRound:
		if e.Type == "delivery.merged" {
			return true
		}
		ofRound := e.Item == nil && (isResult(e.Type) || e.Type == "item.assigned")
		if ofRound && Scope(e) == m.Step {
			return true
		}
		if m.Kind == FollowStopped {
			return false
		}
		if ofRound && e.Type == "item.assigned" {
			m.otherAssigned = true
		}
		// Another round step answers a step that is done and a review with no
		// open blocker or major. A review can become one after that step was
		// assigned: then the event that closes or leaves the last one settles.
		return m.otherAssigned && (m.Asked.Type == "step.done" ||
			m.Asked.Type == "review.round" && !blocking(state, m.Asked))
	case Answer:
		for _, q := range state.Questions {
			if q.Number == m.Number {
				return q.Answered != ""
			}
		}
	case Merge:
		if !sameItem {
			return false
		}
		for _, om := range merges {
			if om.Item == m.Item && om.Repo == m.Repo && om.FirstRequestSeq == m.Asked.Seq {
				m.Commit = om.Commit
				return false
			}
		}
		return true
	}
	return false
}

// openStep is the open step of an item, or of a round step when item is empty.
func openStep(state *board.State, item, step string) *board.Step {
	if item == "" {
		if t := state.RoundSteps[step]; t != nil {
			return t.Step
		}
		return nil
	}
	if it := itemOf(state, item); it != nil {
		return it.Step
	}
	return nil
}

func itemOf(state *board.State, id string) *board.Item {
	for _, it := range state.Items {
		if it.ID == id {
			return it
		}
	}
	return nil
}

func diagnostic(state *board.State, item string) bool {
	it := itemOf(state, item)
	return it != nil && it.Scope == "diagnostic-only"
}

// blocking says whether a blocker or a major that a review of the round opened
// is still open.
func blocking(state *board.State, review board.Event) bool {
	track := state.RoundSteps[Scope(review)]
	if track == nil {
		return false
	}
	for _, opened := range dataOf(review).Findings {
		if opened.Severity != "blocker" && opened.Severity != "major" {
			continue
		}
		for _, f := range track.Findings {
			if f.ID == opened.ID && f.State == "open" {
				return true
			}
		}
	}
	return false
}
