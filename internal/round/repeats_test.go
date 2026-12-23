package round

import (
	"slices"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

func TestRepeatsR1AC1Reading(t *testing.T) {
	for _, c := range []struct {
		title    string
		relation Relation
		id       string
		ok       bool
	}{
		// The five findings of the criterion.
		{"still open: 1.1 the total is still wrong", "still open", "1.1", true},
		{"still open: 1.2 the table lacks the row for refunds", "still open", "1.2", true},
		{"returned: 0.3 the date is wrong again", "returned", "0.3", true},
		{"made by its correction: 1.1 an empty list crashes", "made by its correction", "1.1", true},
		{"not corrected yet: 1.4 the major waits for its answer", "not corrected yet", "1.4", true},
		// A new defect in the same file names nothing.
		{"the total has the wrong currency sign", "", "", false},
		// Several earlier ones: the latest is in the form.
		{"returned: 1.4 the total, and before that 0.3", "returned", "1.4", true},
		// As a reviewer may write the form.
		{"`still open: 1.1` the total", "still open", "1.1", true},
		{"**still open:** 1.1 the total", "still open", "1.1", true},
		{"**returned: 1.4**", "returned", "1.4", true},
		{"Still open: 1.1 the total", "still open", "1.1", true},
		{"MADE BY ITS CORRECTION: 1.1", "made by its correction", "1.1", true},
		{"  still open: 1.1 x", "still open", "1.1", true},
		{"still open: 0.18: a table", "still open", "0.18", true},
		{"still open: 0.18:a table", "still open", "0.18", true},
		{"returned: 0.3, the date", "returned", "0.3", true},
		{"still open:1.1 x", "still open", "1.1", true},
		{"still open: 1.1.", "still open", "1.1", true},
		// No id, and words where the id goes.
		{"still open:", "still open", "", true},
		{"returned:   ", "returned", "", true},
		{"still open: the total", "still open", "the", true},
		// No form.
		{"still open 1.1 the total", "", "", false},
		{"the total is still open: 1.1", "", "", false},
		{"reopened: 1.1", "", "", false},
		{"", "", "", false},
	} {
		relation, id, ok := GoesBack(c.title)
		if relation != c.relation || id != c.id || ok != c.ok {
			t.Errorf("GoesBack(%q) = %q, %q, %t, want %q, %q, %t", c.title, relation, id, ok, c.relation, c.id, c.ok)
		}
	}
}

// found is a finding with its title and state.
func found(id, state, title string) *board.Finding {
	return &board.Finding{ID: id, State: state, Title: title}
}

func TestRepeatsR2AC1Open(t *testing.T) {
	for name, c := range map[string]struct {
		findings []*board.Finding
		want     []Repeat
	}{
		"each relation, in the order of the log": {
			[]*board.Finding{found("1.1", "closed", "the total"),
				found("2.1", "open", "still open: 1.1"), found("2.2", "open", "returned: 1.1"),
				found("2.3", "open", "made by its correction: 1.1")},
			[]Repeat{{"2.1", "still open", "1.1"}, {"2.2", "returned", "1.1"}, {"2.3", "made by its correction", "1.1"}}},
		"a repeat carried on through two findings": {
			[]*board.Finding{found("1.1", "closed", "the total"), found("2.1", "closed", "still open: 1.1"),
				found("3.1", "closed", "not corrected yet: 2.1"), found("4.1", "open", "not corrected yet: 3.1")},
			[]Repeat{{"4.1", "still open", "1.1"}}},
		"a first finding carried on": {
			[]*board.Finding{found("1.1", "closed", "the total"), found("2.1", "open", "not corrected yet: 1.1")},
			nil},
		"an unknown id, its own and a later one": {
			[]*board.Finding{found("1.1", "open", "still open: 9.9"), found("2.1", "open", "returned: 2.1"),
				found("2.2", "open", "returned: 3.1"), found("3.1", "open", "a new defect")},
			nil},
		"a closed and a left repeat": {
			[]*board.Finding{found("1.1", "closed", "the total"), found("2.1", "closed", "still open: 1.1"),
				found("2.2", "left", "returned: 1.1")},
			nil},
	} {
		got := OpenRepeats(&board.Item{Track: board.Track{Findings: c.findings}})
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if got := OpenRepeats(nil); got != nil {
		t.Errorf("no item: %v", got)
	}
}
