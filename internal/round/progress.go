package round

// What each item and the round last produced, read from the events and from the
// state that they give. These functions know nothing of the clock, of Core or
// of the close marker.

import "github.com/andrearaponi/walden-agentic-factory/internal/board"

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
