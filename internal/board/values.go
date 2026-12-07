package board

// The values that the binary sets: finding ids, the counts of a round and the
// number of a question. Prepare writes them and Check compares them.

import "fmt"

// reviewScope is the round step of a review round or a finding with no item.
const reviewScope = "integration"

// nextFindings returns the ids that the findings of a round get: they go on
// after those of the same scope and round number.
func nextFindings(s *State, e Event, round int64, n int) []string {
	before := 0
	if t := s.track(e.Item, reviewScope); t != nil {
		for _, f := range t.Findings {
			if int64(f.Round) == round {
				before++
			}
		}
	}
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("%d.%d", round, before+i+1)
	}
	return ids
}

func countsOf(findings []any) map[string]int {
	counts := map[string]int{}
	for _, severity := range severities {
		counts[severity] = 0
	}
	for _, element := range findings {
		finding, _ := element.(map[string]any)
		counts[text(finding, "severity")]++
	}
	return counts
}

func nextQuestion(s *State) int64 {
	highest := 0
	for _, q := range s.Questions {
		if q.Number > highest {
			highest = q.Number
		}
	}
	return int64(highest) + 1
}

func setValues(s *State, e Event, data map[string]any) {
	switch e.Type {
	case "review.round":
		findings, _ := data["findings"].([]any)
		for i, id := range nextFindings(s, e, number(data, "round"), len(findings)) {
			findings[i].(map[string]any)["id"] = id
		}
		data["counts"] = countsOf(findings)
	case "question.asked":
		data["number"] = nextQuestion(s)
	}
}

func checkValues(s *State, e Event, data map[string]any) error {
	switch e.Type {
	case "review.round":
		findings, _ := data["findings"].([]any)
		for i, id := range nextFindings(s, e, number(data, "round"), len(findings)) {
			if given := text(findings[i].(map[string]any), "id"); given != id {
				return refuse(fmt.Sprintf("data.findings[%d].id", i), "%q where %q follows", given, id)
			}
		}
		counts, _ := data["counts"].(map[string]any)
		for severity, n := range countsOf(findings) {
			if number(counts, severity) != int64(n) {
				return refuse("data.counts", "they are not the counts of the findings")
			}
		}
	case "question.asked":
		if given, next := number(data, "number"), nextQuestion(s); given != next {
			return refuse("data.number", "%d where %d follows", given, next)
		}
	}
	return nil
}

// The readers of data that passed the checks of its type: a field that is not
// there reads as its zero value.

func text(data map[string]any, key string) string {
	s, _ := data[key].(string)
	return s
}

func number(data map[string]any, key string) int64 {
	n, _ := integer(data[key])
	return n
}

func flag(data map[string]any, key string) bool {
	b, _ := data[key].(bool)
	return b
}

func list(data map[string]any, key string) []string {
	elements, _ := data[key].([]any)
	var out []string
	for _, element := range elements {
		s, _ := element.(string)
		out = append(out, s)
	}
	return out
}

func commits(data map[string]any, key string) map[string]string {
	object, _ := data[key].(map[string]any)
	if object == nil {
		return nil
	}
	out := make(map[string]string, len(object))
	for repo, hash := range object {
		out[repo], _ = hash.(string)
	}
	return out
}

func count(data map[string]any, severity string) int {
	counts, _ := data["counts"].(map[string]any)
	return int(number(counts, severity))
}
