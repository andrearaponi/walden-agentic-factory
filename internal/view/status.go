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

// heading writes a heading with an empty line before and after it.
func (d *document) heading(heading string) {
	d.line()
	d.line(heading)
	d.line()
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// statusLog says whether an event has a line in the log of STATUS.md.
func statusLog(e *entry) bool {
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

func holder(t *board.Track, p place) string {
	if t.Step == nil {
		return "—"
	}
	return cell(t.Step.Holder, p)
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

	d.heading("## Items")
	d.line("| # | Item | Feature | Phase | Holder | Waiting for |")
	d.line("| --- | --- | --- | --- | --- | --- |")
	for i, it := range j.state.Items {
		name := worktreeName(it)
		feature := cell(name, noMarks)
		if it.Feature != "" && it.Feature != name {
			feature += " (Walden: " + cell(it.Feature, noMarks) + ")"
		}
		d.line(fmt.Sprintf("| %d | %s | %s | %s | %s | %s |",
			i+1, it.ID, feature, phaseCell(it), holder(&it.Track, noMarks), j.waiting(it)))
	}

	d.heading("## Decisions")
	for i := len(j.entries) - 1; i >= 0; i-- {
		e := j.entries[i]
		switch e.Type {
		case "question.answered":
			mark := "(as recommended)"
			if e.flag("changed") {
				mark = "(changed)"
			}
			asked := j.question(e.number("number")).Asked
			d.line(fmt.Sprintf("- %s — question %d (asked %s): %s %s", localTime(e.At, zone), e.number("number"),
				localTime(asked, zone), inline(e.text("answer"), noMarks), mark))
		case "decision":
			text := inline(e.text("decision"), noMarks)
			if e.item != "" {
				text = e.item + ": " + text
			}
			d.line("- ", localTime(e.At, zone), " — ", text)
		}
	}

	d.heading("## Waiting on the operator")
	d.line("### Blocking")
	d.line()
	j.openQuestions(d, true, zone)
	d.heading("### Non-blocking")
	j.openQuestions(d, false, zone)

	d.heading("## Log")
	for _, e := range j.entries {
		if !statusLog(e) {
			continue
		}
		d.line("- ", localTime(e.At, zone), " — ", e.Actor, ": ", summary(e, noMarks))
		for _, line := range quote(e.Text, noMarks) {
			d.line(line)
		}
	}
	return []byte(d.String())
}

// openQuestions writes the open questions that block, or those that do not, the
// highest number first.
func (j *journal) openQuestions(d *document, blocking bool, zone *time.Location) {
	for i := len(j.state.Questions) - 1; i >= 0; i-- {
		q := j.state.Questions[i]
		if q.Answered != "" || q.Blocking != blocking {
			continue
		}
		p := noMarks
		item := ""
		if q.Item != "" {
			item = ", " + q.Item
		}
		out := fmt.Sprintf("- **%d** (%s%s) — for %s: %s",
			q.Number, localTime(q.Asked, zone), item, q.Audience, inline(q.Question, p))
		if len(q.Options) > 0 {
			options := make([]string, len(q.Options))
			for n, option := range q.Options {
				options[n] = inline(option, p)
			}
			out += " Options: " + strings.Join(options, "; ") + "."
		}
		if q.Recommended != "" {
			out += " Recommended: " + inline(q.Recommended, p)
			if q.Reason != "" {
				out += ", because " + inline(q.Reason, p)
			}
			out += "."
		}
		for _, field := range []struct{ label, value string }{
			{"Decided by default", q.Default}, {"Risk", q.Risk}, {"Waiting behind it", q.Waiting},
		} {
			if field.value != "" {
				out += " " + field.label + ": " + inline(field.value, p) + "."
			}
		}
		d.line(out)
	}
}
