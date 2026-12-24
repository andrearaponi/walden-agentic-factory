package web

// The words and the markup of Progress. What they say is decided in
// internal/status.

import (
	"fmt"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

// checkMark repeats a word for the eye alone.
const checkMark = ` <span aria-hidden="true">✓</span>`

// progressRow is one fact about the round. Its words are escaped already.
type progressRow struct{ name, words string }

func renderProgress(p *status.Progress) string {
	var b strings.Builder
	b.WriteString(`<section class="block wide progress"><h3>Progress</h3><dl class="facts">`)
	for _, row := range progressRows(p) {
		fmt.Fprintf(&b, `<div><dt>%s</dt><dd>%s</dd></div>`, row.name, row.words)
	}
	b.WriteString(`</dl></section>`)
	return b.String()
}

func progressRows(p *status.Progress) []progressRow {
	if p.Damaged {
		return []progressRow{{"Log", "a line of the event log is not valid"}}
	}
	rounds := make([]string, len(p.Rounds))
	for i, r := range p.Rounds {
		rounds[i] = esc(r.Step + " " + r.State)
	}
	return []progressRow{
		{"Items", itemCountWords(p.Items)},
		{"Round steps", strings.Join(rounds, "; ")},
	}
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
func renderItemMore(kind string, it status.Item) string {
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
	if len(lines) == 0 {
		return ""
	}
	class := "more"
	if kind == "over" {
		class += " over"
	}
	return `<tr class="` + class + `"><td colspan="5"><p>` + strings.Join(lines, `</p><p>`) + `</p></td></tr>`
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
