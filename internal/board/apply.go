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

// apply changes the state with an event that passed the checks.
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
		s.add(*e.Item, data)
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
			item.enter(step)
		}
	case "item.dropped":
		item.Dropped = true
		item.Step = nil
		item.Phase = phaseDropped
	case "step.done", "step.blocked", "step.paused":
		step := text(data, "step")
		t := s.track(e.Item, step)
		switch e.Type {
		case "step.done":
			t.close(e, data)
		case "step.blocked":
			t.Step.Status = stepBlocked
		case "step.paused":
			t.Step.Status = stepPaused
		}
		if item != nil {
			item.enter(step)
		}
	case "review.round":
		s.review(e, data)
	case "finding.closed":
		f := s.track(e.Item, reviewScope).finding(text(data, "finding"))
		f.State, f.ClosedBy = findingClosed, e.Seq
	case "finding.left":
		f := s.track(e.Item, reviewScope).finding(text(data, "finding"))
		f.State, f.Reason = findingLeft, text(data, "reason")
	case "question.asked":
		s.ask(e, data)
	case "question.answered":
		q := s.question(number(data, "number"))
		q.Answer, q.By, q.Carrier, q.Answered = text(data, "answer"), text(data, "by"), e.Actor, e.At
		q.Changed = flag(data, "changed")
		s.Decisions = append(s.Decisions, Decision{At: e.At, By: q.By, Question: q.Number, Text: q.Answer})
	case "decision":
		s.Decisions = append(s.Decisions, Decision{At: e.At, By: text(data, "by"), Text: text(data, "decision")})
	case "approval":
		a := Approval{Seq: e.Seq, At: e.At, Feature: text(data, "feature"), Phase: text(data, "phase"),
			Commits: commits(data, "commits"), Walden: text(data, "walden")}
		if e.Ref != nil {
			a.Ref = *e.Ref
		}
		item.Approvals = append(item.Approvals, a)
	case "merge.requested", "merge.done":
		item.Merges = append(item.Merges, Merge{Seq: e.Seq, At: e.At, Done: e.Type == "merge.done",
			Repo: text(data, "repo"), Branch: text(data, "branch"), Commit: text(data, "commit"),
			Against: text(data, "against"), Tree: text(data, "tree"), Conflicts: list(data, "conflicts"),
			AsPredicted: flag(data, "as_predicted")})
		if e.Type == "merge.requested" {
			item.mergeRequested = true
			item.Phase = phaseReady
		} else {
			item.Phase = phaseIntegrated
		}
	case "delivery.merged":
		for _, it := range s.Items {
			if it.Phase == phaseIntegrated {
				it.Phase = phaseDelivered
			}
		}
	case "round.hold":
		s.Status = statusHeld
	case "round.resume":
		s.Status = statusOpen
	case "round.closed":
		s.Status = statusClosed
	}
}

func (s *State) add(id string, data map[string]any) {
	it := &Item{ID: id, Title: text(data, "title"), Kind: text(data, "kind"), Feature: text(data, "feature"),
		Source: text(data, "source"), Scope: text(data, "scope"), Phase: phaseQueued}
	worktrees, _ := data["worktrees"].([]any)
	for _, element := range worktrees {
		w, _ := element.(map[string]any)
		it.Worktrees = append(it.Worktrees,
			Worktree{Repo: text(w, "repo"), Path: text(w, "path"), Branch: text(w, "branch"), Base: text(w, "base")})
	}
	s.items[id] = it
	s.Items = append(s.Items, it)
}

// enter gives an item the phase of a step. The fixes are the spec writer's
// after a round 0, the reading of a specification, and the implementer's
// otherwise.
func (it *Item) enter(step string) {
	if step != "fixes" {
		it.Phase = stepNamed(step).phase
		return
	}
	it.Phase = phaseImplementation
	if n := len(it.Rounds); n > 0 && it.Rounds[n-1].Round == 0 {
		it.Phase = phaseSpec
	}
}

// close ends the open step, with the event that closed it.
func (t *Track) close(e Event, data map[string]any) {
	t.LastDone = &Done{Step: t.Step.Step, Actor: e.Actor, Commits: commits(data, "commits"), Seq: e.Seq, At: e.At}
	t.Step = nil
}

func (s *State) review(e Event, data map[string]any) {
	t := s.track(e.Item, reviewScope)
	for _, id := range list(data, "closes") {
		f := t.finding(id)
		f.State, f.ClosedBy = findingClosed, e.Seq
	}
	round := int(number(data, "round"))
	t.Rounds = append(t.Rounds, Round{Seq: e.Seq, Round: round, Delta: flag(data, "delta"), On: text(data, "on"),
		Commits: commits(data, "commits"), At: e.At,
		Counts: Counts{Blocker: count(data, "blocker"), Major: count(data, "major"),
			Minor: count(data, "minor"), Nit: count(data, "nit")}})
	findings, _ := data["findings"].([]any)
	for _, element := range findings {
		f, _ := element.(map[string]any)
		t.Findings = append(t.Findings, &Finding{ID: text(f, "id"), Round: round, Severity: text(f, "severity"),
			Owner: text(f, "owner"), Place: text(f, "place"), Title: text(f, "title"), Detail: text(f, "detail"),
			State: findingOpen})
	}
	t.close(e, data)
}

func (s *State) ask(e Event, data map[string]any) {
	q := &Question{Number: int(number(data, "number")), Audience: text(data, "audience"), Blocking: flag(data, "blocking"),
		Question: text(data, "question"), Options: list(data, "options"), Recommended: text(data, "recommended"),
		Reason: text(data, "reason"), Risk: text(data, "risk"), Waiting: text(data, "waiting"),
		Default: text(data, "default"), Asked: e.At}
	if e.Item != nil {
		q.Item = *e.Item
	}
	s.Questions = append(s.Questions, q)
}
