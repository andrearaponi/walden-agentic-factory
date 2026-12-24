package round

// The activities of the items and of the round, folded once from the events: a
// step from its first assignment until it ends, with the time in which it
// waited. These functions know nothing of Core or of the close marker.

import (
	"slices"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// Activity is a step of an item or of the round, from its first assignment
// until it is closed, replaced by another step or dropped with its item. Giving
// the same step to somebody again before that continues it.
type Activity struct {
	Item    string // empty for a step of the round
	Step    string
	On      string // what a review step reads
	Open    bool
	Closed  bool   // closed, and neither replaced nor dropped
	Stopped string // "blocked" or "paused" while its open step is stopped
	End     int64  // the seq of the event that ended it, 0 while open

	from, to moment
	waits    []waitSpan // the stops and the holds inside it
}

// moment is the time of an event, which the form of the log lets be a time that
// cannot be read.
type moment struct {
	at    time.Time
	known bool
}

// waitSpan is a stop or a hold. An open one goes on until the reading.
type waitSpan struct {
	from, to moment
	open     bool
}

// ActivityTimes is how long an activity took so far.
type ActivityTimes struct {
	Elapsed time.Duration // from its first assignment to its end, or the reading
	Wait    time.Duration // the part of it in a stop or a hold
	Net     time.Duration // the rest
}

// ReviewStep says that step is closed by a review, and that what it reads is
// part of the step.
func ReviewStep(step string) bool {
	return step == "round0" || step == "review" || step == "delta"
}

func momentOf(at string) moment {
	t, ok := ParseTime(at)
	return moment{at: t, known: ok}
}

// foldedActivity is an activity while the events are read.
type foldedActivity struct {
	Activity
	start int64   // the seq of the first assignment
	stop  *moment // since when it is stopped, or nil
}

func (a *foldedActivity) endStop(at moment) {
	if a.stop != nil {
		a.waits = append(a.waits, waitSpan{from: *a.stop, to: at})
		a.stop = nil
	}
}

func (a *foldedActivity) end(e board.Event, closed bool) {
	a.to, a.End, a.Open, a.Closed = momentOf(e.At), e.Seq, false, closed
	a.endStop(a.to)
}

// activityScope is what has at most one open step: an item, or a step of the
// round.
func activityScope(item, step string) string {
	if item != "" {
		return item
	}
	return "\x00" + step
}

// Activities is the activities of the events, in the order of their first
// assignment. The state says whether an open step is blocked or paused.
func Activities(events []board.Event, state *board.State) []Activity {
	type holdSpan struct {
		waitSpan
		first, last int64
	}
	var all []*foldedActivity
	var holds []holdSpan
	open := map[string]*foldedActivity{}
	held := false
	end := func(key string, e board.Event, closed bool) {
		if a := open[key]; a != nil {
			a.end(e, closed)
			delete(open, key)
		}
	}
	for _, e := range events {
		item := scopeOf(e)
		switch e.Type {
		case "item.assigned":
			data := decodeData(e.Data)
			step, on := strVal(data, "step"), ""
			if ReviewStep(step) {
				on = strVal(data, "on")
			}
			key := activityScope(item, step)
			if a := open[key]; a != nil && a.Step == step && a.On == on {
				a.endStop(momentOf(e.At))
				continue
			}
			end(key, e, false)
			a := &foldedActivity{start: e.Seq,
				Activity: Activity{Item: item, Step: step, On: on, Open: true, from: momentOf(e.At)}}
			all = append(all, a)
			open[key] = a
		case "step.blocked", "step.paused":
			if a := open[activityScope(item, strVal(decodeData(e.Data), "step"))]; a != nil && a.stop == nil {
				at := momentOf(e.At)
				a.stop = &at
			}
		case "step.done":
			end(activityScope(item, strVal(decodeData(e.Data), "step")), e, true)
		case "review.round":
			// Without an item it closes the integration: the event names no step.
			end(activityScope(item, "integration"), e, true)
		case "item.dropped":
			end(item, e, false)
		case "round.hold":
			if !held {
				holds = append(holds, holdSpan{waitSpan: waitSpan{from: momentOf(e.At), open: true}, first: e.Seq})
				held = true
			}
		case "round.resume", "round.closed":
			if held {
				h := &holds[len(holds)-1]
				h.to, h.open, h.last = momentOf(e.At), false, e.Seq
				held = false
			}
		}
	}

	stopped := stoppedSteps(state)
	out := make([]Activity, 0, len(all))
	for _, a := range all {
		if a.stop != nil {
			a.waits = append(a.waits, waitSpan{from: *a.stop, open: true})
		}
		for _, h := range holds {
			if (a.Open || h.first < a.End) && (h.open || h.last > a.start) {
				a.waits = append(a.waits, h.waitSpan)
			}
		}
		if a.Open {
			a.Stopped = stopped[activityScope(a.Item, a.Step)]
		}
		out = append(out, a.Activity)
	}
	return out
}

// stoppedSteps is the open steps of the state that are blocked or paused.
func stoppedSteps(state *board.State) map[string]string {
	out := map[string]string{}
	add := func(item string, s *board.Step) {
		if s != nil && (s.Status == "blocked" || s.Status == "paused") {
			out[activityScope(item, s.Step)] = s.Status
		}
	}
	for _, it := range state.Items {
		add(it.ID, it.Step)
	}
	for _, name := range board.RoundStepNames() {
		if t := state.RoundSteps[name]; t != nil {
			add("", t.Step)
		}
	}
	return out
}

// Times is how long the activity took at now. A time after now counts as zero.
// It is false when a time that the activity needs cannot be read.
func (a Activity) Times(now time.Time) (ActivityTimes, bool) {
	upTo := func(m moment) time.Time {
		if m.at.After(now) {
			return now
		}
		return m.at
	}
	if !a.from.known || !a.Open && !a.to.known {
		return ActivityTimes{}, false
	}
	from, to := upTo(a.from), now
	if !a.Open {
		to = upTo(a.to)
	}
	if to.Before(from) {
		to = from
	}

	var spans [][2]time.Time
	for _, w := range a.waits {
		if !w.from.known || !w.open && !w.to.known {
			return ActivityTimes{}, false
		}
		first, last := upTo(w.from), now
		if !w.open {
			last = upTo(w.to)
		}
		if first.Before(from) {
			first = from
		}
		if last.After(to) {
			last = to
		}
		if last.After(first) {
			spans = append(spans, [2]time.Time{first, last})
		}
	}
	slices.SortFunc(spans, func(a, b [2]time.Time) int { return a[0].Compare(b[0]) })

	out := ActivityTimes{Elapsed: to.Sub(from)}
	var counted time.Time // the end of the waits that are counted
	for _, s := range spans {
		if s[0].Before(counted) {
			s[0] = counted
		}
		if s[1].After(s[0]) {
			out.Wait += s[1].Sub(s[0])
			counted = s[1]
		}
	}
	out.Net = out.Elapsed - out.Wait
	return out, true
}

// Estimate is what the closed activities of a kind say about the time that an
// open one of that kind has left. There is one when at least three of them took
// longer than it has so far.
type Estimate struct {
	Closed         int // the closed activities of the kind
	Longer         int // those that took longer than the open one so far
	Low, Mid, High int // the minutes by which they took longer
}

// Remaining compares whole minutes, rounded down, so an estimate is never less
// than a minute. net is the net time of the open activity and earlier those of
// the closed ones of its kind.
func Remaining(net time.Duration, earlier []time.Duration) Estimate {
	soFar := int(net / time.Minute)
	var left []int
	for _, d := range earlier {
		if minutes := int(d / time.Minute); minutes > soFar {
			left = append(left, minutes-soFar)
		}
	}
	out := Estimate{Closed: len(earlier), Longer: len(left)}
	if len(left) < 3 {
		return out
	}
	slices.Sort(left)
	out.Low, out.High = left[0], left[len(left)-1]
	out.Mid = (left[(len(left)-1)/2] + left[len(left)/2]) / 2
	return out
}
