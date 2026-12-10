package board

// What the commands ask of the lists of this package, so that no other package
// writes one of them again.

// Sections are the sections that a note may name.
func Sections() []string { return append([]string(nil), sections...) }

// Phases are the phases of a specification that an approval may name.
func Phases() []string { return append([]string(nil), phases...) }

// ReviewStep says whether a step is an item review step (round0, review or
// delta) closed only by a review round.
func ReviewStep(name string) bool { return stepNamed(name).review }

// RoundStep says whether a step belongs to the round, with no item.
func RoundStep(name string) bool { return stepNamed(name).round }

// RoundStepNames are the steps of the round.
func RoundStepNames() []string {
	var names []string
	for _, s := range steps {
		if s.round {
			names = append(names, s.name)
		}
	}
	return names
}

// DuplicateKey returns the first key that some object of a valid JSON text
// holds twice.
func DuplicateKey(text string) (string, bool) { return duplicateKey(text) }
