package web

// The words and the markup of Progress. What they say is decided in
// internal/status.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

// checkMark repeats a word for the eye alone.
const checkMark = ` <span aria-hidden="true">✓</span>`

// progressRow is one fact about the round. Its words are escaped already.
type progressRow struct{ name, words string }

func renderProgress(panel string, p *status.Progress) string {
	var b strings.Builder
	b.WriteString(`<section class="block wide progress"><h3>Progress</h3><dl class="facts">`)
	for _, row := range progressRows(p) {
		if row.name == "Round steps" && len(p.RoundSums) > 0 {
			row.words += renderDetails(panel+"-steps", "details of the round steps", sumLines(p.RoundSums))
		}
		fmt.Fprintf(&b, `<div><dt>%s</dt><dd>%s</dd></div>`, row.name, row.words)
	}
	b.WriteString(`</dl>`)
	if !p.Damaged {
		b.WriteString(renderOpenSteps(p.OpenSteps))
	}
	b.WriteString(`</section>`)
	return b.String()
}

// renderOpenSteps is the table of the open steps.
func renderOpenSteps(steps []status.OpenStep) string {
	if len(steps) == 0 {
		return `<p class="none">No step is open.</p>`
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<table><caption>Open steps</caption><thead><tr><th scope="col">Step and item</th>`+
		`<th scope="col">Holder and state</th><th scope="col">Elapsed</th><th scope="col">%s</th></tr></thead><tbody>`, leftHead)
	for _, s := range steps {
		of := "round"
		if s.Item != "" {
			of = s.Item
		}
		fmt.Fprintf(&b, `<tr><td data-label="Step"><b>%s</b>: %s, %s</td><td data-label="Holder">%s, %s</td>`+
			`<td data-label="Elapsed">%s</td><td data-label="%s">%s</td></tr>`,
			esc(of), esc(stepName(s.StepRef)), esc(s.State), esc(s.Holder), esc(s.Holding),
			elapsedWords(s), leftHead, esc(leftWords(s)))
	}
	b.WriteString(`</tbody></table>`)
	return b.String()
}

// leftHead says on what condition an estimate of the time left holds.
const leftHead = "Time left, if it goes on like the earlier ones"

func elapsedWords(s status.OpenStep) string {
	switch {
	case !s.Timed:
		return "unknown"
	case s.Wait > 0:
		return spanWords(s.Elapsed) + ", of which " + spanWords(s.Wait) + " recorded wait"
	}
	return spanWords(s.Elapsed)
}

// leftWords is the estimate with its whole range and the number of cases, or
// why there is none.
func leftWords(s status.OpenStep) string {
	l := s.Left
	switch l.Why {
	case status.LeftRoundClosed:
		return "no estimate: the round is closed"
	case status.LeftRoundPaused:
		return "no estimate: the round is paused"
	case status.LeftStopped:
		return "no estimate: the step is " + s.State
	case status.LeftNoTime:
		return "no estimate: a time in the log cannot be read"
	case status.LeftTooFew:
		return fmt.Sprintf("no estimate: too few earlier ones, %d closed", l.Closed)
	case status.LeftLongest:
		return fmt.Sprintf("no estimate: it has taken longer than all of %d earlier ones", l.Closed)
	case status.LeftFewLonger:
		return fmt.Sprintf("no estimate: only %d of %d earlier ones took longer than this", l.Longer, l.Closed)
	}
	low, high := spanWords(l.Low), spanWords(l.High)
	if l.High < 60 {
		low, high = strconv.Itoa(l.Low), strconv.Itoa(l.High)
	}
	return fmt.Sprintf("about %s left, %s to %s (estimate from %d)", spanWords(l.Mid), low, high, l.Longer)
}

// sumLines is one line for each kind of step, with its number, elapsed time and
// recorded wait.
func sumLines(sums []status.KindSum) []string {
	out := make([]string, len(sums))
	for i, s := range sums {
		kind := stepName(status.StepRef{Step: s.Kind, On: s.On})
		times := "1 time"
		if s.Times > 1 {
			times = fmt.Sprintf("%d times", s.Times)
		}
		took := "time unknown"
		if s.Timed {
			took = spanWords(s.Elapsed)
			if s.Wait > 0 {
				took += ", of which " + spanWords(s.Wait) + " of recorded wait"
			}
		}
		if s.Open {
			took += " so far, one still open"
		}
		out[i] = esc(kind + ": " + times + ", " + took)
	}
	return out
}

// renderDetails is a detail that is closed when the page arrives. The script of
// the page opens again, by id, the ones that were open before a refresh. The
// summary and the lines are escaped already.
func renderDetails(id, summary string, lines []string) string {
	return `<details id="` + id + `"><summary class="sum">` + summary + `</summary><p>` +
		strings.Join(lines, `</p><p>`) + `</p></details>`
}

func stepName(s status.StepRef) string {
	if s.On != "" {
		return s.Step + " of " + s.On
	}
	return s.Step
}

func progressRows(p *status.Progress) []progressRow {
	if p.Damaged {
		return []progressRow{
			{"Log", "a line of the event log is not valid, so everything that Progress takes from the log is unknown; " +
				"<code>factory log verify</code> names the line"},
			{"Working now", workingWords(p)},
			{"Background", commandWords(p)},
		}
	}
	rounds := make([]string, len(p.Rounds))
	for i, r := range p.Rounds {
		rounds[i] = esc(r.Step + " " + r.State)
	}
	rows := []progressRow{
		{"Items", itemCountWords(p.Items)},
		{"Round steps", strings.Join(rounds, "; ")},
		{"To answer", answerWords(p.Answers)},
		{"Working now", workingWords(p)},
		{"Background", commandWords(p)},
	}
	if p.InTheWay != nil {
		rows = append(rows, progressRow{"In the way", obstacleWords(p)})
	}
	rows = append(rows, progressRow{"Project", projectWords(p)})
	return rows
}

func answerWords(a status.Answers) string {
	numbers := func(found []int) string {
		out := make([]string, len(found))
		for i, n := range found {
			out[i] = strconv.Itoa(n)
		}
		return strings.Join(out, ", ")
	}
	switch {
	case len(a.Operator)+len(a.Assistant) == 0:
		return "nobody has a blocking question to answer"
	case len(a.Operator) == 0:
		return "the operator has nothing to answer; for the assistant: " + numbers(a.Assistant) +
			" (the title and the lamp count these too)"
	case len(a.Assistant) == 0:
		return "for the operator: " + numbers(a.Operator)
	}
	return "for the operator: " + numbers(a.Operator) + "; for the assistant: " + numbers(a.Assistant)
}

func workingWords(p *status.Progress) string {
	if !p.Core {
		return "who works is unknown: Core cannot be reached"
	}
	var out []string
	for _, a := range p.Working {
		steps := make([]string, len(a.Steps))
		for i, s := range a.Steps {
			steps[i] = "round step " + stepName(s)
			if s.Item != "" {
				steps[i] = s.Item + " " + stepName(s)
			}
			if s.State != "open" {
				steps[i] += " (" + s.State + ")"
			}
		}
		said := a.Name
		switch {
		case p.Damaged: // which steps it holds is not known
		case len(steps) == 0:
			said += ": no open step"
		default:
			said += ": " + strings.Join(steps, ", ")
		}
		out = append(out, esc(said))
	}
	switch {
	case p.NotKnown == 1:
		out = append(out, "the state of 1 agent is unknown")
	case p.NotKnown > 1:
		out = append(out, fmt.Sprintf("the state of %d agents is unknown", p.NotKnown))
	case len(out) == 0:
		return "nobody is working"
	}
	return strings.Join(out, "; ")
}

// processWords says what is known about the processes of a command. None of
// them says that the command has ended.
var processWords = map[string]string{
	status.ProcessThere:   "the process that holds the lock is there",
	status.ProcessGroup:   "the process that holds the lock is gone, and something that the command started still runs",
	status.ProcessUnknown: "whether the command still runs is unknown",
}

func commandWords(p *status.Progress) string {
	if p.CommandsUnknown {
		return "unknown: the lock folder cannot be listed"
	}
	if len(p.Commands) == 0 {
		return "none"
	}
	out := make([]string, len(p.Commands))
	for i, c := range p.Commands {
		age := "an unknown time"
		if c.Aged {
			age = spanWords(c.Minutes)
		}
		words := fmt.Sprintf("a command holds %s for %s", c.Resource, age)
		if c.Item != "" {
			words += ", in the worktree of " + c.Item
		}
		out[i] = esc(words + ": " + processWords[c.Process])
	}
	return strings.Join(out, "; ")
}

// projectWords is the estimate that the assistant gave, or why the total cannot
// be estimated. Nothing in it is computed, and nothing counts down.
func projectWords(p *status.Progress) string {
	pr := p.Project
	if pr.Over != "" {
		return "the round is " + pr.Over
	}
	at := func(t time.Time) string {
		if t.IsZero() {
			return "a time that cannot be read"
		}
		return t.Format("2006-01-02 15:04")
	}
	end := "the end of the project is at " + at(pr.From)
	if !pr.To.IsZero() {
		end = "the end of the project is between " + at(pr.From) + " and " + at(pr.To)
	}
	const cannot = "the total cannot be estimated: "
	switch pr.Why {
	case status.EstimateNoNote:
		return cannot + "there is no estimate note"
	case status.EstimateGivesNone:
		return cannot + "the last estimate note, of " + at(pr.Noted) + ", gives none"
	case status.EstimateNotReadable:
		return cannot + "the last estimate note, of " + at(pr.Noted) + ", is not readable"
	case status.EstimateEndPassed, status.EstimateValidityPassed:
		passed := "the end that the last estimate gave has passed"
		if pr.Why == status.EstimateValidityPassed {
			passed = "the validity of the last estimate has passed"
		}
		return cannot + passed + ". No longer valid: the assistant wrote at " + at(pr.Noted) +
			", valid until " + at(pr.Until) + ", that " + end
	}
	words := "estimate of the assistant, given " + at(pr.Noted) + " and valid until " + at(pr.Until) + ": " + end +
		". It is an estimate and not a measure. The end of the project is when no item is left and the integration, " +
		"the test and the final verification have passed; the delivery comes after it"
	if open := len(p.Answers.Operator) + len(p.Answers.Assistant); open > 0 {
		words += ". It may depend on an open question"
	}
	if p.Paused {
		words += ". The round is paused"
	}
	return words
}

// spanWords is a number of minutes as hours and minutes.
func spanWords(minutes int) string {
	switch hours, rest := minutes/60, minutes%60; {
	case hours == 0:
		return fmt.Sprintf("%d min", rest)
	case rest == 0:
		return fmt.Sprintf("%d h", hours)
	default:
		return fmt.Sprintf("%d h %d min", hours, rest)
	}
}

func obstacleWords(p *status.Progress) string {
	in := p.InTheWay
	words := "nothing is known to hold it up"
	switch o := in.First; {
	case o == nil && in.RoundStepsClosed:
		words = "the three steps of the round are closed; the log does not know whether they passed or have to run again, " +
			"and the delivery is still to come"
	case o == nil:
	case o.Question > 0:
		words = fmt.Sprintf("question %d for the %s is open", o.Question, o.Audience)
		if o.Item != "" {
			words += " (" + o.Item + ")"
		}
	case o.NotStarted:
		words = o.Item + " has not started"
	default:
		words = "the round step " + o.Step + " is " + o.State
		if o.Item != "" {
			words = o.Step + " of " + o.Item + " is " + o.State
		}
		if o.Mover != "" {
			words += "; the " + o.Mover + " can move it on"
		}
	}
	if in.Others > 0 {
		words += fmt.Sprintf("; and %d more", in.Others)
	}
	if p.Paused {
		words += "; the round is paused"
	}
	return esc(words)
}

func itemCountWords(c status.ProgressCounts) string {
	if c.Total+c.Dropped+c.Reported == 0 {
		return "the board has no item"
	}
	out := fmt.Sprintf("%d of %d integrated", c.Integrated, c.Total)
	if c.PartMerged > 0 {
		out += fmt.Sprintf(" (%d more with a merge still open)", c.PartMerged)
	}
	out += fmt.Sprintf(", %d of those delivered; %d left, %d with a merge requested", c.Delivered, c.Left, c.MergeRequested)
	if c.Left == 0 && c.Delivered < c.Total {
		out += "; the delivery is still to come"
	}
	var apart []string
	if c.Dropped > 0 {
		apart = append(apart, fmt.Sprintf("dropped: %d", c.Dropped))
	}
	if c.Reported > 0 {
		apart = append(apart, fmt.Sprintf("reported diagnostics: %d", c.Reported))
	}
	if len(apart) > 0 {
		out += "; counted apart, " + strings.Join(apart, ", ")
	}
	return out
}

// renderItemState is the state of an item, which stands under its step.
func renderItemState(p *status.ItemProgress) string {
	if p == nil {
		return ""
	}
	words := esc(p.State)
	if p.Done {
		words += checkMark
	}
	return `<small class="now">` + words + `</small>`
}

// renderItemMore is the second row of an item, or nothing when it has no fact.
func renderItemMore(kind, id string, it status.Item) string {
	p := it.Progress
	if p == nil {
		return ""
	}
	var lines []string
	if p.Review != nil {
		lines = append(lines, reviewWords(*p.Review))
	}
	for _, t := range p.Tasks {
		lines = append(lines, taskWords(t))
	}
	if p.LastResult != "" {
		lines = append(lines, "last result: "+esc(p.LastResult))
	}
	if len(p.Movers) > 0 {
		names := make([]string, len(p.Movers))
		for i, m := range p.Movers {
			names[i] = m.Name
			if m.Holding != "" {
				names[i] += " (" + m.Holding + ")"
			}
		}
		lines = append(lines, "can move it on: "+esc(strings.Join(names, ", ")))
	}
	if p.Rest != "" {
		lines = append(lines, "nobody is named: the round is "+esc(p.Rest))
	}
	var body string
	if len(lines) > 0 {
		body = `<p>` + strings.Join(lines, `</p><p>`) + `</p>`
	}
	if detail := itemDetail(p); len(detail) > 0 {
		body += renderDetails(id, "details of "+esc(it.Item), detail)
	}
	if body == "" {
		return ""
	}
	class := "more"
	if kind == "over" {
		class += " over"
	}
	return `<tr class="` + class + `"><td colspan="5">` + body + `</td></tr>`
}

// itemDetail is the sums of an item, its last result and its task titles.
func itemDetail(p *status.ItemProgress) []string {
	out := sumLines(p.Sums)
	if p.Result != "" {
		out = append(out, "last result: "+esc(p.Result))
	}
	for _, doc := range p.Tasks {
		for _, t := range doc.Tasks {
			box := "not checked"
			if t.Checked {
				box = "checked"
			}
			out = append(out, esc("task in "+doc.Repo+": "+t.Title+" ("+box+")"))
		}
	}
	return out
}

func taskWords(t status.TaskCount) string {
	if !t.Known {
		return fmt.Sprintf("tasks in %s: unknown", esc(t.Repo))
	}
	return fmt.Sprintf("tasks in %s: %d of %d checked off, not verified", esc(t.Repo), t.Done, t.Total)
}

// reviewWords says what the last code review left. It has a mark when it left
// no blocker and no major open and no closed step has followed it.
func reviewWords(r status.CodeReview) string {
	if !r.Reviewed {
		return "code not reviewed"
	}
	var found []string
	for _, s := range []struct {
		count int
		name  string
	}{{r.Open.Blocker, "blocker"}, {r.Open.Major, "major"}, {r.Open.Minor, "minor"}, {r.Open.Nit, "nit"}} {
		if s.count > 0 {
			found = append(found, fmt.Sprintf("%d %s", s.count, s.name))
		}
	}
	words := "last code review: "
	switch {
	case len(found) == 0:
		words += "no blocker and no major open"
	case r.Clean():
		words += strings.Join(found, ", ") + " open, no blocker and no major"
	default:
		words += strings.Join(found, ", ") + " open"
	}
	later := esc(strings.Join(r.Later, ", "))
	switch {
	case later == "" && r.Clean():
		words += checkMark
	case later != "" && r.Clean():
		words += "; " + later + " closed since: nothing was reviewed since"
	case later != "":
		words += "; found before " + later + " closed since"
	}
	return words
}
