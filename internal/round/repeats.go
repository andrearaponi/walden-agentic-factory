package round

// The findings that go back to an earlier one of their item: the forms that
// start such a title, and the repeats that are still open. The reviewer role
// shows the same forms, and a test of the setup holds the two together.

import (
	"strings"
	"unicode"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// Relation is how a finding goes back to an earlier one, in the words that
// start its title.
type Relation string

const (
	StillOpen        Relation = "still open"
	Returned         Relation = "returned"
	MadeByCorrection Relation = "made by its correction"
	// NotCorrected carries an earlier finding on: it is a repeat only when
	// that one is.
	NotCorrected Relation = "not corrected yet"
)

var relations = []Relation{StillOpen, Returned, MadeByCorrection, NotCorrected}

// GoesBack reads the form at the start of a title. The id is what stands where
// the form needs one, whatever it is, and "" when nothing does.
func GoesBack(title string) (relation Relation, id string, ok bool) {
	// The role shows the forms between backticks, and a reviewer can make one
	// bold: neither must hide a repeat.
	text := strings.NewReplacer("`", "", "*", "").Replace(title)
	text = strings.TrimLeftFunc(text, unicode.IsSpace)
	for _, relation := range relations {
		form := string(relation) + ":"
		if len(text) < len(form) || !strings.EqualFold(text[:len(form)], form) {
			continue
		}
		id = strings.TrimLeftFunc(text[len(form):], unicode.IsSpace)
		if end := strings.IndexFunc(id, func(r rune) bool { return r == ':' || unicode.IsSpace(r) }); end >= 0 {
			id = id[:end]
		}
		return relation, strings.TrimRightFunc(id, unicode.IsPunct), true
	}
	return "", "", false
}

// Repeat is a finding that goes back to an earlier one of its item.
type Repeat struct {
	ID       string
	Relation Relation
	Of       string
}

// OpenRepeats gives the open repeats of an item, in the order of the log. A
// finding that was not corrected yet keeps the relation and the earlier finding
// of the one that it carries on.
func OpenRepeats(it *board.Item) []Repeat {
	if it == nil {
		return nil
	}
	// What each finding so far goes back to, and the zero value for one that is
	// no repeat. An id counts only when an earlier finding has it.
	seen := map[string]Repeat{}
	var open []Repeat
	for _, f := range it.Findings {
		var repeat Repeat
		if relation, id, ok := GoesBack(f.Title); ok {
			if earlier, found := seen[id]; found {
				switch {
				case relation != NotCorrected:
					repeat = Repeat{ID: f.ID, Relation: relation, Of: id}
				case earlier.Relation != "":
					repeat = Repeat{ID: f.ID, Relation: earlier.Relation, Of: earlier.Of}
				}
			}
		}
		seen[f.ID] = repeat
		if repeat.Relation != "" && f.State == "open" {
			open = append(open, repeat)
		}
	}
	return open
}
