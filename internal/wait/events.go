// Package wait holds what a wait and an inbox of one actor do: which events are
// for it, how they are printed, what a wait watches, and the loop of a wait.
package wait

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// The roles that change what concerns an actor. Every other role of team.tsv
// gets the events that any actor gets.
const (
	Orchestrator = "orchestrator"
	Assistant    = "assistant"
)

// data is what this package reads of the data of an event.
type data struct {
	To          string            `json:"to"`
	Step        string            `json:"step"`
	On          string            `json:"on"`
	Commits     map[string]string `json:"commits"`
	Reason      string            `json:"reason"`
	Number      int               `json:"number"`
	Audience    string            `json:"audience"`
	Blocking    bool              `json:"blocking"`
	Question    string            `json:"question"`
	Answer      string            `json:"answer"`
	By          string            `json:"by"`
	Decision    string            `json:"decision"`
	Feature     string            `json:"feature"`
	Phase       string            `json:"phase"`
	Repo        string            `json:"repo"`
	Commit      string            `json:"commit"`
	AsPredicted bool              `json:"as_predicted"`
	Findings    []finding         `json:"findings"` // those that a review opens
}

type finding struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
}

// dataOf reads the data of an event of the log, which the log has checked.
func dataOf(e board.Event) data {
	var d data
	_ = json.Unmarshal(e.Data, &d)
	return d
}

// For returns the events for an actor with a role, in the order of the log.
func For(events []board.Event, actor, role string) []board.Event {
	asker := map[int]string{} // who asked each question: the state does not keep it
	var out []board.Event
	for _, e := range events {
		if e.Type == "question.asked" {
			asker[dataOf(e).Number] = e.Actor
		}
		if e.Actor != actor && concerns(e, actor, role, asker) {
			out = append(out, e)
		}
	}
	return out
}

func concerns(e board.Event, actor, role string, asker map[int]string) bool {
	switch e.Type {
	case "item.assigned":
		return dataOf(e).To == actor
	case "question.answered":
		return role == Orchestrator || asker[dataOf(e).Number] == actor
	case "step.done":
		if role == Orchestrator {
			return true
		}
		return role == Assistant && e.Item == nil && dataOf(e).Step == "verify"
	case "step.blocked", "step.paused", "review.round",
		"decision", "approval", "merge.done", "round.hold", "round.resume", "round.closed":
		return role == Orchestrator
	case "question.asked", "merge.requested":
		return role == Assistant
	}
	return false
}

// Scope is the item of an event, or its round step, or "-".
func Scope(e board.Event) string {
	if e.Item != nil {
		return *e.Item
	}
	switch e.Type {
	case "item.assigned", "step.done", "step.blocked", "step.paused":
		return dataOf(e).Step
	case "review.round", "finding.closed", "finding.left":
		return "integration"
	}
	return "-"
}

// ShowLine names how to read each scope of the events, in the order of its
// first event. It is empty when no event has a scope.
func ShowLine(events []board.Event) string {
	var commands []string
	seen := map[string]bool{}
	for _, e := range events {
		scope := Scope(e)
		if scope == "-" || seen[scope] {
			continue
		}
		seen[scope] = true
		if e.Item == nil {
			commands = append(commands, "factory show --step "+scope)
		} else {
			commands = append(commands, "factory show "+scope)
		}
	}
	return strings.Join(commands, "; ")
}

// underLimit is the most characters of the line under an event.
const underLimit = 200

// Lines returns the line of an event and, when its type gives it a text, the
// line under it. The time is that of the event in loc, and closing gives the
// closing line of a review round.
func Lines(e board.Event, loc *time.Location, closing func(board.Event) string) []string {
	d := dataOf(e)
	var rest []string
	under := e.Text
	switch e.Type {
	case "item.assigned":
		rest = []string{d.Step, "to " + d.To}
		if d.On != "" {
			rest = append(rest, "on "+d.On)
		}
	case "step.done":
		rest = []string{d.Step}
		repos := make([]string, 0, len(d.Commits))
		for repo := range d.Commits {
			repos = append(repos, repo)
		}
		sort.Strings(repos)
		for _, repo := range repos {
			rest = append(rest, repo+"="+short(d.Commits[repo]))
		}
	case "step.blocked":
		rest, under = []string{d.Step}, d.Reason
	case "step.paused":
		rest = []string{d.Step}
	case "review.round":
		rest = []string{closing(e)}
	case "question.asked":
		rest, under = []string{fmt.Sprintf("question %d", d.Number), "for " + d.Audience}, d.Question
		if d.Blocking {
			rest = append(rest, "blocking")
		}
	case "question.answered":
		rest, under = []string{fmt.Sprintf("question %d", d.Number), "by " + d.By}, d.Answer
	case "decision":
		rest, under = []string{"by " + d.By}, d.Decision
	case "approval":
		rest = []string{d.Feature, d.Phase}
	case "merge.requested":
		rest = []string{d.Repo, short(d.Commit)}
	case "merge.done":
		rest = []string{d.Repo, "as predicted"}
		if !d.AsPredicted {
			rest[1] = "not as predicted"
		}
	}
	line := fmt.Sprintf("#%d %s %s %s %s", e.Seq, clock(timeOf(e.At), loc), e.Actor, e.Type, Scope(e))
	for _, part := range rest {
		if part != "" {
			line += " " + part
		}
	}
	lines := []string{line}
	if first := firstLine(under); first != "" {
		lines = append(lines, "    "+first)
	}
	return lines
}

// firstLine is the first line of a text that is not empty, cut to underLimit
// characters.
func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		line = strings.TrimRight(line, "\r")
		if runes := []rune(line); len(runes) > underLimit {
			return string(runes[:underLimit])
		}
		return line
	}
	return ""
}

func short(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

// timeOf reads the time of an event of the log.
func timeOf(at string) time.Time {
	t, _ := time.Parse(time.RFC3339, at)
	return t
}

func clock(t time.Time, loc *time.Location) string { return t.In(loc).Format("15:04") }
