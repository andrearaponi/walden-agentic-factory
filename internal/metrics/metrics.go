// Package metrics computes and formats the Markdown numbers report of a round
// directly from board/events.jsonl through internal/round.
package metrics

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

// Options controls how a Report is formatted.
type Options struct {
	Zone *time.Location // nil: view.MachineZone()
}

// Report holds the computed metrics of a round.
type Report struct {
	HasEvents bool
	LogStart  time.Time // UTC timestamp of first event (valid when HasEvents)
	LogEnd    time.Time // UTC timestamp of last event (valid when HasEvents)

	Decisions       int // count of all question.answered and decision events
	AsRecommended   int // question.answered with Changed == false
	Changed         int // question.answered with Changed == true
	OpenBlocking    int // unanswered questions with Blocking == true
	OpenNonBlocking int // unanswered questions with Blocking == false
	OpenDefaults    int // unanswered questions with Blocking == false and Default != ""

	AnswerWaits []time.Duration // sorted ascending UTC waits from question.asked to question.answered
	Items       []ItemRow       // in item.added order; round steps excluded

	TotalBlocker int // sum of ItemRow.Blocker
	TotalMajor   int // sum of ItemRow.Major
	TotalMinor   int // sum of ItemRow.Minor
	TotalDeltas  int // sum of ItemRow.DeltaPasses
}

// ItemRow holds the computed metrics for one item in the items table.
type ItemRow struct {
	ID           string
	Feature      string
	AddedAt      time.Time // UTC timestamp of item.added
	HasAddedAt   bool
	ReadyAt      time.Time // UTC timestamp of first merge.requested
	HasReadyAt   bool
	Done         int // step.done + review.round events for this item
	Blocked      int // step.blocked events for this item
	ReviewRounds int // review.round events that are not clean delta passes
	DeltaPasses  int // clean delta passes (delta && round != 0 && blocker+major+minor+nit == 0)
	Blocker      int
	Major        int
	Minor        int
}

// Read opens the factory folder at dir, reads board/events.jsonl without taking
// state/events.lock, verifies there are no corrupt complete lines, and returns
// the computed Report.
func Read(dir string) (*Report, error) {
	f, err := round.Open(dir)
	if err != nil {
		return nil, err
	}
	snap, err := f.ReadLog()
	if err != nil {
		return nil, err
	}
	if err := snap.RequireClean(); err != nil {
		return nil, err
	}
	return Compute(snap)
}

func parseTimestamp(at string) (time.Time, error) {
	t, ok := round.ParseTime(at)
	if !ok {
		return time.Time{}, fmt.Errorf("invalid timestamp %q (run factory log verify)", at)
	}
	return t, nil
}

// Compute computes round metrics from a folded Snapshot.
func Compute(snap *round.Snapshot) (*Report, error) {
	rep := &Report{Items: []ItemRow{}}
	if snap == nil || snap.State == nil || len(snap.Events) == 0 {
		return rep, nil
	}

	logStart, err := parseTimestamp(snap.Events[0].At)
	if err != nil {
		return nil, err
	}
	logEnd, err := parseTimestamp(snap.Events[len(snap.Events)-1].At)
	if err != nil {
		return nil, err
	}
	rep.HasEvents = true
	rep.LogStart = logStart
	rep.LogEnd = logEnd

	rep.Decisions = len(snap.State.Decisions)
	for _, q := range snap.State.Questions {
		if q.Asked != "" {
			if _, err := parseTimestamp(q.Asked); err != nil {
				return nil, err
			}
		}
		if q.Answered != "" {
			askedAt, err := parseTimestamp(q.Asked)
			if err != nil {
				return nil, err
			}
			answeredAt, err := parseTimestamp(q.Answered)
			if err != nil {
				return nil, err
			}
			if q.Changed {
				rep.Changed++
			} else {
				rep.AsRecommended++
			}
			rep.AnswerWaits = append(rep.AnswerWaits, answeredAt.Sub(askedAt))
			continue
		}
		if q.Blocking {
			rep.OpenBlocking++
		} else {
			rep.OpenNonBlocking++
			if q.Default != "" {
				rep.OpenDefaults++
			}
		}
	}
	slices.Sort(rep.AnswerWaits)

	addedAt := make(map[string]time.Time, len(snap.State.Items))
	stepDone := make(map[string]int, len(snap.State.Items))
	stepBlocked := make(map[string]int, len(snap.State.Items))
	for _, e := range snap.Events {
		et, err := parseTimestamp(e.At)
		if err != nil {
			return nil, err
		}
		if e.Item == nil {
			continue
		}
		id := *e.Item
		switch e.Type {
		case "item.added":
			if _, seen := addedAt[id]; !seen {
				addedAt[id] = et
			}
		case "step.done":
			stepDone[id]++
		case "step.blocked":
			stepBlocked[id]++
		}
	}

	rep.Items = make([]ItemRow, 0, len(snap.State.Items))
	for _, it := range snap.State.Items {
		row := ItemRow{
			ID:      it.ID,
			Feature: round.FeatureLabel(it),
			Done:    stepDone[it.ID] + len(it.Rounds),
			Blocked: stepBlocked[it.ID],
		}
		if t, ok := addedAt[it.ID]; ok {
			row.AddedAt = t
			row.HasAddedAt = true
		}
		for _, m := range it.Merges {
			mt, err := parseTimestamp(m.At)
			if err != nil {
				return nil, err
			}
			if !m.Done && !row.HasReadyAt {
				row.ReadyAt = mt
				row.HasReadyAt = true
			}
		}
		for _, r := range it.Rounds {
			totalFindings := r.Counts.Blocker + r.Counts.Major + r.Counts.Minor + r.Counts.Nit
			if r.Delta && r.Round != 0 && totalFindings == 0 {
				row.DeltaPasses++
			} else {
				row.ReviewRounds++
			}
			row.Blocker += r.Counts.Blocker
			row.Major += r.Counts.Major
			row.Minor += r.Counts.Minor
		}
		rep.TotalBlocker += row.Blocker
		rep.TotalMajor += row.Major
		rep.TotalMinor += row.Minor
		rep.TotalDeltas += row.DeltaPasses
		rep.Items = append(rep.Items, row)
	}

	return rep, nil
}

// Format writes the Markdown metrics report of rep to w using opts.Zone
// (defaulting to view.MachineZone() when nil).
func Format(w io.Writer, rep *Report, opts Options) error {
	if rep == nil {
		rep = &Report{}
	}
	zone := opts.Zone
	if zone == nil {
		zone = view.MachineZone()
	}

	var buf bytes.Buffer
	buf.WriteString("## Numbers of the round\n\n")
	if rep.HasEvents {
		fmt.Fprintf(&buf, "- Log from %s to %s: %.1f hours.\n",
			rep.LogStart.In(zone).Format("2006-01-02 15:04"),
			rep.LogEnd.In(zone).Format("2006-01-02 15:04"),
			rep.LogEnd.Sub(rep.LogStart).Seconds()/3600)
	}
	fmt.Fprintf(&buf, "- Operator: %d decisions recorded: %d as recommended, %d changed. "+
		"Still open: %d blocking, %d non-blocking questions, %d of them decided by default.\n",
		rep.Decisions, rep.AsRecommended, rep.Changed,
		rep.OpenBlocking, rep.OpenNonBlocking, rep.OpenDefaults)

	if len(rep.AnswerWaits) > 0 {
		waits := rep.AnswerWaits
		if !slices.IsSorted(waits) {
			waits = slices.Clone(waits)
			slices.Sort(waits)
		}
		mid := len(waits) / 2
		var medianSec float64
		if len(waits)%2 == 1 {
			medianSec = waits[mid].Seconds()
		} else {
			medianSec = (waits[mid-1].Seconds() + waits[mid].Seconds()) / 2
		}
		longestSec := waits[len(waits)-1].Seconds()
		fmt.Fprintf(&buf, "- Answers of the operator: %d timed; the median came after %.1f hours, the longest after %.1f hours.\n",
			len(waits), medianSec/3600, longestSec/3600)
	}

	buf.WriteString("\n| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |\n")
	buf.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, row := range rep.Items {
		firstLog := "—"
		if row.HasAddedAt {
			firstLog = row.AddedAt.In(zone).Format("01-02 15:04")
		}
		ready := "—"
		if row.HasReadyAt {
			ready = row.ReadyAt.In(zone).Format("01-02 15:04")
		}
		hrs := "—"
		if row.HasAddedAt && row.HasReadyAt {
			hrs = fmt.Sprintf("%.1f", row.ReadyAt.Sub(row.AddedAt).Seconds()/3600)
		}
		fmt.Fprintf(&buf, "| %s | %s | %s | %s | %s | %d | %d | %d | %d | %d | %d | %d |\n",
			row.ID, row.Feature, firstLog, ready, hrs,
			row.Done, row.Blocked, row.ReviewRounds, row.DeltaPasses,
			row.Blocker, row.Major, row.Minor)
	}

	fmt.Fprintf(&buf, "\nFindings in all reviews: %d blocker, %d major, %d minor.\n",
		rep.TotalBlocker, rep.TotalMajor, rep.TotalMinor)
	fmt.Fprintf(&buf, "Delta passes that found nothing: %d. One that finds something ends as a review round.\n",
		rep.TotalDeltas)
	buf.WriteString("\nHours include every wait: for the operator, for a free implementer, for a night. " +
		"Read them next to the log before drawing conclusions.\n")

	_, err := w.Write(buf.Bytes())
	return err
}
