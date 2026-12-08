package view

import (
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// document collects the lines of a view.
type document struct{ strings.Builder }

func (d *document) line(parts ...string) {
	for _, part := range parts {
		d.WriteString(part)
	}
	d.WriteByte('\n')
}

// section writes an empty line, a heading and, when there is content, an empty
// line and the content.
func (d *document) section(heading string, content []string) {
	d.line()
	d.line(heading)
	if len(content) > 0 {
		d.line()
	}
	for _, line := range content {
		d.line(line)
	}
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// hasStatusLine says whether an event has a line in the log of STATUS.md.
func hasStatusLine(e *entry) bool {
	switch e.Type {
	case "signal", "finding.closed", "finding.left", "lock.run":
		return false
	case "note":
		return e.Item == nil
	}
	return true
}

// phaseCell is the phase of an item, with its open step.
func phaseCell(it *board.Item) string {
	if it.Step == nil {
		return it.Phase
	}
	out := it.Phase + " (" + it.Step.Step
	if it.Step.On != "" {
		out += " on " + it.Step.On
	}
	if it.Step.Status == "blocked" || it.Step.Status == "paused" {
		out += ", " + it.Step.Status
	}
	return out + ")"
}

// holder is the holder of the open step, or a dash.
func holder(t *board.Track) string {
	if t.Step == nil {
		return "—"
	}
	return t.Step.Holder
}

// worktreeName is the last folder of the path of the first worktree.
func worktreeName(it *board.Item) string {
	return path.Base(it.Worktrees[0].Path)
}

// waiting is the reason of a blocked step, and the open questions of the item.
func (j *journal) waiting(it *board.Item) string {
	var out []string
	if it.Step != nil && it.Step.Status == "blocked" {
		for i := len(j.entries) - 1; i >= 0; i-- {
			if e := j.entries[i]; e.item == it.ID && e.Type == "step.blocked" {
				out = append(out, cell(e.text("reason"), noMarks))
				break
			}
		}
	}
	for _, q := range j.state.Questions {
		if q.Item == it.ID && q.Answered == "" {
			out = append(out, fmt.Sprintf("question %d", q.Number))
		}
	}
	return orDash(strings.Join(out, "; "))
}

func (j *journal) status(zone *time.Location) []byte {
	d := &document{}
	d.line(generated)
	d.line("# Status — ", j.state.Round)
	d.section("## Items", j.itemRows())
	d.section("## Decisions", j.decisions(zone))
	d.section("## Waiting on the operator", nil)
	d.section("### Blocking", j.openQuestions(true, zone))
	d.section("### Non-blocking", j.openQuestions(false, zone))
	d.section("## Log", j.statusLog(zone))
	return []byte(d.String())
}

func (j *journal) itemRows() []string {
	rows := []string{
		"| # | Item | Feature | Phase | Holder | Waiting for |",
		"| --- | --- | --- | --- | --- | --- |",
	}
	for i, it := range j.state.Items {
		name := worktreeName(it)
		feature := cell(name, noMarks)
		if it.Feature != "" && it.Feature != name {
			feature += " (Walden: " + cell(it.Feature, noMarks) + ")"
		}
		rows = append(rows, fmt.Sprintf("| %d | %s | %s | %s | %s | %s |",
			i+1, it.ID, feature, phaseCell(it), cell(holder(&it.Track), noMarks), j.waiting(it)))
	}
	return rows
}

// decisions lists the answered questions and the decisions, the newest first.
func (j *journal) decisions(zone *time.Location) []string {
	var out []string
	for i := len(j.entries) - 1; i >= 0; i-- {
		e := j.entries[i]
		switch e.Type {
		case "question.answered":
			mark := "(as recommended)"
			if e.flag("changed") {
				mark = "(changed)"
			}
			asked := j.question(e.number("number")).Asked
			out = append(out, fmt.Sprintf("- %s — question %d (asked %s): %s %s", localTime(e.At, zone),
				e.number("number"), localTime(asked, zone), inline(e.text("answer"), inDecision), mark))
		case "decision":
			var text string
			if e.item != "" {
				text = e.item + ": " + inline(e.text("decision"), inDecision)
			} else {
				text = inline(e.text("decision"), inBareDecision)
			}
			out = append(out, "- "+localTime(e.At, zone)+" — "+text)
		}
	}
	return out
}

// openQuestions lists the open questions that block, or those that do not, the
// highest number first.
func (j *journal) openQuestions(blocking bool, zone *time.Location) []string {
	p := noMarks
	if !blocking {
		p = inNonBlocking
	}
	var out []string
	for i := len(j.state.Questions) - 1; i >= 0; i-- {
		q := j.state.Questions[i]
		if q.Answered != "" || q.Blocking != blocking {
			continue
		}
		item := ""
		if q.Item != "" {
			item = ", " + q.Item
		}
		out = append(out, fmt.Sprintf("- **%d** (%s%s) — for %s: %s",
			q.Number, localTime(q.Asked, zone), item, q.Audience, questionFields(q, p)))
	}
	return out
}

// questionFields is a question and the fields it has, on one line.
func questionFields(q *board.Question, p place) string {
	line := inline(q.Question, p)
	if len(q.Options) > 0 {
		options := make([]string, len(q.Options))
		for n, option := range q.Options {
			options[n] = inline(option, p)
		}
		line += " Options: " + strings.Join(options, "; ") + "."
	}
	if q.Recommended != "" {
		line += " Recommended: " + inline(q.Recommended, p)
		if q.Reason != "" {
			line += ", because " + inline(q.Reason, p)
		}
		line += "."
	}
	for _, field := range []struct{ label, value string }{
		{"Decided by default", q.Default}, {"Risk", q.Risk}, {"Waiting behind it", q.Waiting},
	} {
		if field.value != "" {
			line += " " + field.label + ": " + inline(field.value, p) + "."
		}
	}
	return line
}

func (j *journal) statusLog(zone *time.Location) []string {
	var out []string
	for _, e := range j.entries {
		if !hasStatusLine(e) {
			continue
		}
		out = append(out, "- "+localTime(e.At, zone)+" — "+e.Actor+": "+summary(e, inStatusLog))
		if e.Type == "question.asked" { // its fields stay once it is answered
			out = append(out, "> "+questionFields(j.question(e.number("number")), inStatusQuote))
		}
		out = append(out, quote(e.Text, inStatusQuote)...)
	}
	return out
}
