package round

// The estimate that the supervisor gives for the whole project: a note of the
// round, which the page shows and never computes.

import (
	"regexp"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// What the last estimate note says.
const (
	EstimateNone       = "none"       // the supervisor gives none
	EstimateUnreadable = "unreadable" // it has none of the forms, or its times cannot hold
	EstimateGiven      = "given"
)

// estimatePrefix is how the first line of an estimate note begins.
const estimatePrefix = "PROJECT ESTIMATE:"

// estimateLine is the whole first line, in capitals.
var estimateLine = regexp.MustCompile(`^` + estimatePrefix + ` (?:NONE|(\S+)(?: TO (\S+))?, VALID UNTIL (\S+))$`)

// ProjectEstimate is the last estimate note of the round. It holds no text of
// the note, so nothing later can show it.
type ProjectEstimate struct {
	Kind  string    // EstimateNone, EstimateUnreadable or EstimateGiven
	Noted time.Time // zero when the time of the note cannot be read

	// Set when an estimate is given. To is the later end of a range, or zero.
	From, To, Until time.Time
}

// LastProjectEstimate is the last note of the round, written by the supervisor,
// that begins as an estimate. It is false when there is none.
func LastProjectEstimate(events []board.Event) (ProjectEstimate, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Type != "note" || e.Item != nil || e.Actor != "assistant" {
			continue
		}
		line, _, _ := strings.Cut(e.Text, "\n")
		line = strings.ToUpper(strings.TrimRight(line, " \t\r"))
		if !strings.HasPrefix(line, estimatePrefix) {
			continue
		}
		return readEstimate(line, e.At), true
	}
	return ProjectEstimate{}, false
}

// readEstimate reads the line of a note of that time. A time of the estimate has
// to be later than the note, and a range ends after it begins.
func readEstimate(line, at string) ProjectEstimate {
	out := ProjectEstimate{Kind: EstimateUnreadable}
	noted, ok := ParseTime(at)
	if !ok {
		return out // nothing can be shown to be later than it
	}
	out.Noted = noted
	m := estimateLine.FindStringSubmatch(line)
	switch {
	case m == nil:
		return out
	case m[1] == "":
		out.Kind = EstimateNone
		return out
	}
	var times [3]time.Time // the end or the start of the range, its end, the validity
	for i, text := range m[1:] {
		if text == "" {
			continue
		}
		t, err := time.Parse("2006-01-02T15:04Z07:00", text)
		if err != nil || !t.After(noted) {
			return out
		}
		times[i] = t
	}
	if m[2] != "" && !times[1].After(times[0]) {
		return out
	}
	out.Kind = EstimateGiven
	out.From, out.To, out.Until = times[0], times[1], times[2]
	return out
}

// End is the end that a given estimate gives: the later one of a range.
func (p ProjectEstimate) End() time.Time {
	if !p.To.IsZero() {
		return p.To
	}
	return p.From
}
