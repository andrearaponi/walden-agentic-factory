package board

// Apply adds an event to the state. An event that Check refuses leaves the
// state as it was.
func Apply(s *State, e Event) error {
	data, err := check(s, e)
	if err != nil {
		return err
	}
	s.apply(e, data)
	return nil
}

// Fold turns events into the state of the round. The first event that cannot
// follow the ones before it ends it, with no state.
func Fold(events []Event) (*State, error) {
	s := &State{Status: statusOpen}
	for _, e := range events {
		if err := Apply(s, e); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *State) question(n int64) *Question {
	for _, q := range s.Questions {
		if int64(q.Number) == n {
			return q
		}
	}
	return nil
}

func (s *State) apply(e Event, data map[string]any) {
	if s.events == nil {
		s.events, s.items = map[int64]referable{}, map[string]*Item{}
		s.RoundSteps = map[string]*Track{}
	}
	if s.Status == "" {
		s.Status = statusOpen
	}
	s.LastSeq, s.LastAt = e.Seq, e.At
	r := referable{typ: e.Type, on: text(data, "on"), round: int(number(data, "round"))}
	var item *Item
	if e.Item != nil {
		r.item = *e.Item
		item = s.items[*e.Item]
	}
	s.events[e.Seq] = r

	switch e.Type {
	case "log.opened":
		s.Format, s.Round, s.Version = int(number(data, "format")), text(data, "round"), text(data, "version")
	case "item.added":
		it := &Item{ID: *e.Item}
		s.items[it.ID] = it
		s.Items = append(s.Items, it)
	case "item.assigned":
		step := text(data, "step")
		t := s.track(e.Item, step)
		if t == nil {
			t = &Track{}
			s.RoundSteps[step] = t
		}
		t.Step = &Step{Step: step, On: text(data, "on"), Holder: text(data, "to"), Seq: e.Seq, At: e.At, Status: stepWorking}
		if item != nil {
			item.mergeRequested = false
		}
	case "item.dropped":
		item.Dropped = true
		item.Step = nil
	case "step.done":
		s.track(e.Item, text(data, "step")).Step = nil
	case "step.blocked":
		s.track(e.Item, text(data, "step")).Step.Status = stepBlocked
	case "step.paused":
		s.track(e.Item, text(data, "step")).Step.Status = stepPaused
	case "review.round":
		s.review(e, data)
	case "finding.closed":
		f := s.track(e.Item, reviewScope).finding(text(data, "finding"))
		f.State, f.ClosedBy = findingClosed, e.Seq
	case "finding.left":
		f := s.track(e.Item, reviewScope).finding(text(data, "finding"))
		f.State, f.Reason = findingLeft, text(data, "reason")
	case "question.asked":
		s.Questions = append(s.Questions, &Question{Number: int(number(data, "number"))})
	case "question.answered":
		s.question(number(data, "number")).Answered = e.At
	case "merge.requested":
		item.mergeRequested = true
	case "round.hold":
		s.Status = statusHeld
	case "round.resume":
		s.Status = statusOpen
	case "round.closed":
		s.Status = statusClosed
	}
}

func (s *State) review(e Event, data map[string]any) {
	t := s.track(e.Item, reviewScope)
	for _, id := range list(data, "closes") {
		f := t.finding(id)
		f.State, f.ClosedBy = findingClosed, e.Seq
	}
	findings, _ := data["findings"].([]any)
	for _, element := range findings {
		finding, _ := element.(map[string]any)
		t.Findings = append(t.Findings, &Finding{ID: text(finding, "id"), Round: int(number(data, "round")), State: findingOpen})
	}
	t.Step = nil
}
