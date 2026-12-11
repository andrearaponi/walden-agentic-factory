package board

// The checks of a complete event against the state of the events before it.

import (
	"errors"
	"regexp"
	"strings"
)

var timeForm = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$`)

// The types that a closed round still takes.
var afterClose = []string{"note", "signal", "agent.stopped", "lock.run", "lock.incident", "log.repaired"}

// Check says whether a complete event can follow the state. It changes nothing.
func Check(s *State, e Event) error {
	_, err := check(s, e)
	return err
}

func check(s *State, e Event) (map[string]any, error) {
	data, err := checkEvent(s, e)
	var refusal *Error
	if errors.As(err, &refusal) {
		refusal.Seq = e.Seq
	}
	return data, err
}

func checkEvent(s *State, e Event) (map[string]any, error) {
	rule, ok := types[e.Type]
	if !ok {
		return nil, refuse("type", "unknown type %q", e.Type)
	}
	data, err := decodeData(e.Data)
	if err != nil {
		return nil, err
	}
	if err := checkShape(e, data, rule, true); err != nil {
		return nil, err
	}
	if err := checkSize(e.Data); err != nil {
		return nil, err
	}
	if err := checkOrder(s, e); err != nil {
		return nil, err
	}
	if err := checkScope(s, e, rule); err != nil {
		return nil, err
	}
	if err := checkType(s, e, data); err != nil {
		return nil, err
	}
	if err := checkValues(s, e, data); err != nil {
		return nil, err
	}
	return data, nil
}

// checkOrder checks the place of the event in the log.
func checkOrder(s *State, e Event) error {
	if e.Seq != s.LastSeq+1 {
		return refuse("seq", "%d where %d follows", e.Seq, s.LastSeq+1)
	}
	if !timeForm.MatchString(e.At) {
		return refuse("at", "%q is not a time as YYYY-MM-DDTHH:MM:SS.mmmZ", e.At)
	}
	if e.At < s.LastAt { // the form is fixed, so the order of the text is the order of time
		return refuse("at", "%s is earlier than %s of the event before it", e.At, s.LastAt)
	}
	if e.Ref != nil {
		if _, ok := s.events[*e.Ref]; !ok {
			return refuse("ref", "%d is not the seq of an earlier event", *e.Ref)
		}
	}
	if e.Seq == 1 && e.Type != "log.opened" {
		return refuse("type", "the first event of a log is a log.opened")
	}
	if e.Seq != 1 && e.Type == "log.opened" {
		return refuse("type", "a log.opened is only the first event of a log")
	}
	if s.Status == statusClosed && !oneOf(e.Type, afterClose) {
		return refuse("type", "the round is closed: it takes only %s", strings.Join(afterClose, ", "))
	}
	return nil
}

// checkScope checks the item of the event against the items of the state.
func checkScope(s *State, e Event, rule typeRule) error {
	if e.Item == nil {
		return nil
	}
	item := s.items[*e.Item]
	switch {
	case rule.item == itemNew:
		if item != nil {
			return refuse("item", "item %q was added already", *e.Item)
		}
	case item == nil:
		return refuse("item", "no item.added added item %q", *e.Item)
	case item.Dropped && e.Type != "note" && e.Type != "signal":
		return refuse("item", "item %q was dropped: it takes only note and signal", *e.Item)
	}
	return nil
}

// checkType checks what the rules of each type ask of the state.
func checkType(s *State, e Event, data map[string]any) error {
	switch e.Type {
	case "item.dropped":
		if e.Ref == nil || (s.events[*e.Ref].typ != "decision" && s.events[*e.Ref].typ != "question.answered") {
			return refuse("ref", "an item.dropped names the decision or question.answered that it follows")
		}
	case "step.done", "step.blocked", "step.paused":
		step := text(data, "step")
		if e.Type == "step.done" && stepNamed(step).review {
			return refuse("data.step", "%q is a review step: it closes with a review.round", step)
		}
		if t := s.track(e.Item, step); t == nil || t.Step == nil || t.Step.Step != step {
			return refuse("data.step", "%q is not the open step of %s", step, scopeName(e.Item, step))
		}
	case "review.round":
		t := s.track(e.Item, reviewScope)
		if t == nil || t.Step == nil || !acceptsReviewRound(t.Step.Step) {
			return refuse("item", "%s has no open review step", scopeName(e.Item, reviewScope))
		}
		if (number(data, "round") == 0) != (t.Step.Step == "round0") {
			return refuse("data.round", "round 0 is the round of the step round0, and the open step is %q", t.Step.Step)
		}
		seen := map[string]bool{}
		for _, id := range list(data, "closes") {
			if f := t.finding(id); f == nil || f.State != findingOpen || seen[id] {
				return refuse("data.closes", "%q is not an open finding of %s", id, scopeName(e.Item, reviewScope))
			}
			seen[id] = true
		}
	case "finding.closed", "finding.left":
		id := text(data, "finding")
		if f := s.track(e.Item, reviewScope).finding(id); f == nil || f.State != findingOpen {
			return refuse("data.finding", "%q is not an open finding of %s", id, scopeName(e.Item, reviewScope))
		}
	case "question.answered":
		n := number(data, "number")
		if q := s.question(n); q == nil || q.Answered != "" {
			return refuse("data.number", "question %d is not open", n)
		}
	case "approval":
		return checkApproval(s, e, text(data, "phase"))
	case "merge.done":
		if !s.items[*e.Item].mergeRequested {
			return refuse("type", "item %q has no merge.requested after its last item.assigned", *e.Item)
		}
	case "delivery.merged":
		if !hasIntegrated(s) {
			return refuse("type", "no item has phase %s", phaseIntegrated)
		}
	case "round.hold":
		if s.Status == statusHeld {
			return refuse("type", "the round is held already")
		}
	case "round.resume":
		if s.Status != statusHeld {
			return refuse("type", "the round is not held")
		}
	}
	return nil
}

func checkApproval(s *State, e Event, phase string) error {
	if e.Ref == nil {
		if phase == "requirements" {
			return nil
		}
		return refuse("ref", "an approval of %s names the review.round that it rests on", phase)
	}
	r := s.events[*e.Ref]
	if r.typ != "review.round" || r.item != *e.Item || r.round != 0 || r.on != phase {
		return refuse("ref", "%d is not a round 0 of item %q on %s", *e.Ref, *e.Item, phase)
	}
	return nil
}

func acceptsReviewRound(step string) bool {
	return stepNamed(step).review || step == reviewScope
}

func hasIntegrated(s *State) bool {
	for _, item := range s.Items {
		if item.Phase == phaseIntegrated {
			return true
		}
	}
	return false
}

func scopeName(item *string, roundStep string) string {
	if item == nil {
		return "the round step " + roundStep
	}
	return "item " + *item
}
