package board

import (
	"encoding/json"
	"strings"
	"testing"
)

// preparedData returns the data of what Prepare would write.
func preparedData(t *testing.T, s *State, e Event) string {
	t.Helper()
	out, err := Prepare(s, e)
	if err != nil {
		t.Fatal(err)
	}
	return string(out.Data)
}

// ids returns the ids of the findings of a round's data, in order.
func ids(t *testing.T, data string) string {
	t.Helper()
	var round struct {
		Findings []struct {
			ID string `json:"id"`
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(data), &round); err != nil {
		t.Fatal(err)
	}
	list := make([]string, len(round.Findings))
	for i, f := range round.Findings {
		list[i] = f.ID
	}
	return strings.Join(list, " ")
}

// handWritten is a complete event as a line of the log would give it.
func handWritten(s *State, typ, item, data string) Event {
	e := in(typ, item, data)
	e.Seq, e.At = s.LastSeq+1, at0
	return e
}

func TestEventLog_R6_AC1_FindingIds(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), added("B"), assigned("A", "round0"))

	first := reviewed("A", "0", "design", findingsOf("major", "minor", "minor", "nit", "nit"), "")
	if got := ids(t, preparedData(t, j.s, first)); got != "0.1 0.2 0.3 0.4 0.5" {
		t.Fatalf("ids = %q", got)
	}
	j.must(first, assigned("A", "round0"))

	second := reviewed("A", "0", "design", findingsOf("minor", "nit"), "")
	if got := ids(t, preparedData(t, j.s, second)); got != "0.6 0.7" {
		t.Fatalf("ids = %q", got)
	}
	j.must(second, assigned("B", "round0"))

	if got := ids(t, preparedData(t, j.s, reviewed("B", "0", "design", findingsOf("nit"), ""))); got != "0.1" {
		t.Fatalf("ids of B = %q", got)
	}

	// Another round number of A starts at 1; the integration is its own scope.
	j.must(assigned("A", "review"))
	if got := ids(t, preparedData(t, j.s, reviewed("A", "1", "code", findingsOf("nit"), ""))); got != "1.1" {
		t.Fatalf("ids of round 1 = %q", got)
	}
	j.must(assigned("", "integration"))
	if got := ids(t, preparedData(t, j.s, reviewed("", "1", "code", findingsOf("nit"), ""))); got != "1.1" {
		t.Fatalf("ids of the integration = %q", got)
	}

	// A line that gives another id is refused.
	err := Apply(j.s, handWritten(j.s, "review.round", "A",
		`{"commits":{"r":"0123abc"},"counts":{"blocker":0,"major":0,"minor":0,"nit":1},"findings":[{"id":"1.2","owner":"wf-spec","place":"p","severity":"nit","title":"t"}],"on":"code","round":1}`))
	refused(t, err, "data.findings[0].id")
}

func TestEventLog_R6_AC2_Counts(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), assigned("A", "round0"))
	data := preparedData(t, j.s, reviewed("A", "0", "design", findingsOf("major", "minor", "minor", "nit"), ""))
	if want := `"counts":{"blocker":0,"major":1,"minor":2,"nit":1}`; !strings.Contains(data, want) {
		t.Fatalf("data = %s, want %s", data, want)
	}
	empty := preparedData(t, j.s, reviewed("A", "0", "design", "[]", ""))
	if want := `"counts":{"blocker":0,"major":0,"minor":0,"nit":0}`; !strings.Contains(empty, want) {
		t.Fatalf("data = %s, want %s", empty, want)
	}
	// A line whose counts disagree with its findings is refused.
	err := Apply(j.s, handWritten(j.s, "review.round", "A",
		`{"commits":{"r":"0123abc"},"counts":{"blocker":0,"major":1,"minor":0,"nit":0},"findings":[],"on":"design","round":0}`))
	refused(t, err, "data.counts")
}

func TestEventLog_R6_AC3_QuestionNumbers(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), added("B"))
	for _, step := range []struct{ item, number string }{{"B", "1"}, {"", "2"}, {"A", "3"}} {
		data := preparedData(t, j.s, asked(step.item))
		if want := `"number":` + step.number; !strings.Contains(data, want) {
			t.Fatalf("data = %s, want %s", data, want)
		}
		j.must(asked(step.item))
	}
	err := Apply(j.s, handWritten(j.s, "question.asked", "",
		`{"audience":"operator","blocking":true,"number":7,"question":"q"}`))
	refused(t, err, "data.number")
}
