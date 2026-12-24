package round

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

func TestProgressEstimateNote(t *testing.T) {
	const noted = "2026-12-24T10:00:00.000Z"
	note := func(at, actor, typ, item, text string) board.Event {
		e := board.Event{At: at, Actor: actor, Type: typ, Text: text}
		if item != "" {
			e.Item = &item
		}
		return e
	}
	own := func(text string) board.Event { return note(noted, "assistant", "note", "", text) }
	utc := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC) }
	// written is an estimate as text, with its times in UTC.
	written := func(p ProjectEstimate) string {
		at := func(t time.Time) string {
			if t.IsZero() {
				return "-"
			}
			return t.UTC().Format("02 15:04")
		}
		return fmt.Sprintf("%s noted %s from %s to %s until %s end %s", p.Kind, at(p.Noted), at(p.From), at(p.To),
			at(p.Until), at(p.End()))
	}
	read := func(events ...board.Event) (string, ProjectEstimate) {
		t.Helper()
		got, found := LastProjectEstimate(events)
		if !found {
			return "no note", got
		}
		return written(got), got
	}

	given := ProjectEstimate{Kind: EstimateGiven, Noted: utc(24, 10, 0), From: utc(26, 18, 0), Until: utc(25, 12, 0)}
	ranged := given
	ranged.To = utc(27, 12, 0)
	none := ProjectEstimate{Kind: EstimateNone, Noted: utc(24, 10, 0)}
	unreadable := ProjectEstimate{Kind: EstimateUnreadable, Noted: utc(24, 10, 0)}

	const (
		single = "project estimate: 2026-12-26T18:00Z, valid until 2026-12-25T12:00Z"
		spread = "project estimate: 2026-12-26T19:00+01:00 to 2026-12-27T12:00Z, valid until 2026-12-25T13:00+01:00"
	)
	for _, c := range []struct {
		text string
		want ProjectEstimate
	}{
		{single, given},
		{spread, ranged},
		{"project estimate: none", none},
		{strings.ToUpper(single), given},
		{strings.ToLower(spread) + "  \t", ranged},
		{"Project Estimate: None \r\nbecause SECRET", none},
		{single + "\nSECRET free text\nproject estimate: none", given},

		{"project estimate:", unreadable},
		{"project estimate: tomorrow", unreadable},
		{"project estimate: tomorrow, valid until 2026-12-25T12:00Z", unreadable},
		{"project estimate: 2027-02-30T18:00Z, valid until 2026-12-25T12:00Z", unreadable},
		{"project estimate: 2026-12-26T18:00, valid until 2026-12-25T12:00Z", unreadable},
		{"project estimate: 2026-12-26T18:00Z, valid until 2026-12-25T12:00", unreadable},
		{"project estimate: 2026-12-27T12:00Z to 2026-12-26T18:00Z, valid until 2026-12-25T12:00Z", unreadable},
		{"project estimate: 2026-12-27T12:00Z to 2026-12-27T13:00+01:00, valid until 2026-12-25T12:00Z", unreadable},
		{"project estimate: 2026-12-26T18:00Z, valid until 2026-12-23T12:00Z", unreadable},
		{"project estimate: 2026-12-23T18:00Z, valid until 2026-12-25T12:00Z", unreadable},
		{"project estimate: 2026-12-24T10:00Z, valid until 2026-12-25T12:00Z", unreadable},
		{"project estimate: 2026-12-26T18:00Z, valid until 2026-12-24T10:00Z", unreadable},
		{"project estimate: 2026-12-26T18:00Z", unreadable},
		{single + " or so", unreadable},
		{"project estimate: none yet", unreadable},
		{"project estimate:  none", unreadable},
	} {
		want := written(c.want)
		got, value := read(own(c.text))
		if got != want {
			t.Errorf("%q: %s, want %s", c.text, got, want)
		}
		if shown := fmt.Sprintf("%+v", value); strings.Contains(shown, "SECRET") || strings.Contains(shown, "tomorrow") {
			t.Errorf("the result holds text of the note: %s", shown)
		}
	}

	// A note whose own time cannot be read shows nothing to be later than it.
	if got, _ := read(note("2026-13-01T10:00:00.000Z", "assistant", "note", "", single)); got != written(ProjectEstimate{Kind: EstimateUnreadable}) {
		t.Errorf("month 13: %s", got)
	}

	for name, e := range map[string]board.Event{
		"another writer":          note(noted, "wf-orch", "note", "", single),
		"the operator":            note(noted, "operator", "note", "", single),
		"a note on an item":       note(noted, "assistant", "note", "a", single),
		"a signal":                note(noted, "assistant", "signal", "", single),
		"the second line":         own("status\n" + single),
		"a space before the line": own(" " + single),
		"another beginning":       own("estimate: none"),
	} {
		if got, _ := read(e); got != "no note" {
			t.Errorf("%s: %s", name, got)
		}
		if got, _ := read(own("project estimate: none"), e); got != written(none) {
			t.Errorf("%s after a note: %s", name, got)
		}
	}

	// The last note counts, also when it is not readable.
	if got, _ := read(own("project estimate: none"), own(single)); got != written(given) {
		t.Errorf("the later note: %s", got)
	}
	if got, _ := read(own(single), own("project estimate: tomorrow")); got != written(unreadable) {
		t.Errorf("a later note that is not readable: %s", got)
	}
	if got, _ := read(); got != "no note" {
		t.Errorf("no event: %s", got)
	}
}
