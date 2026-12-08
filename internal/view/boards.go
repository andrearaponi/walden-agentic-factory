package view

import (
	"fmt"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// The sections of a board that take carried text.
const (
	secReproduction   = "reproduction"
	secSpec           = "spec"
	secImplementation = "implementation"
	secReview         = "review"
	secQuestions      = "questions"
	secHandover       = "handover"
	secLog            = "log"
)

// sectionOf is the section of the text of an event. It depends on the event and
// those before it alone, so that a text never moves.
func sectionOf(e *entry) string {
	switch e.Type {
	case "step.done", "step.blocked":
		switch e.text("step") {
		case "reproduction":
			return secReproduction
		case "requirements", "design", "tasks", "spec":
			return secSpec
		case "implementation":
			return secImplementation
		case "fixes": // by the phase that the item had then
			if e.phase == "spec" {
				return secSpec
			}
			return secImplementation
		}
	case "approval":
		return secSpec
	case "review.round", "finding.closed", "finding.left":
		return secReview
	case "question.asked", "question.answered":
		return secQuestions
	case "step.paused":
		return secHandover
	case "note":
		if section := e.text("section"); section != "" {
			return section
		}
	}
	return secLog
}

// sections holds the lines of a board by section.
type sections map[string][]string

// block adds lines to a section, apart from those before them. The log is one
// list, with no empty lines.
func (s sections) block(section string, lines ...string) {
	if len(lines) == 0 {
		return
	}
	if section != secLog && len(s[section]) > 0 {
		s[section] = append(s[section], "")
	}
	s[section] = append(s[section], lines...)
}

// sectionsOf places the events of a scope.
func (j *journal) sectionsOf(mine func(*entry) bool, zone *time.Location) sections {
	s := sections{}
	for _, e := range j.entries {
		if !mine(e) {
			continue
		}
		line := "- " + localTime(e.At, zone) + " " + e.Actor + ": " + j.boardSummary(e)
		s.block(secLog, line)
		if closing := closingLine(e); closing != "" {
			s.block(secLog, closing)
		}
		section := sectionOf(e)
		if e.Type == "review.round" {
			s.block(section, reviewBlock(e, zone)...)
			continue
		}
		if e.Type == "question.asked" {
			s.block(section, j.questionLine(e, zone))
		}
		text := quote(e.Text, inBoard)
		if len(text) > 0 && section != secLog {
			text = append([]string{localTime(e.At, zone) + " " + e.Actor + ", " + e.Type + ":"}, text...)
		}
		s.block(section, text...)
	}
	return s
}

// boardSummary is what the log of a board says of an event.
func (j *journal) boardSummary(e *entry) string {
	switch e.Type {
	case "note":
		return "note"
	case "finding.closed":
		return e.text("finding") + " closed" + e.atCommits(inBoard)
	case "finding.left":
		return e.text("finding") + " left: " + inline(e.text("reason"), inBoard)
	}
	return summary(e, inBoard)
}

// questionLine is the line of a question, with its answer once it has one.
func (j *journal) questionLine(e *entry, zone *time.Location) string {
	q := j.question(e.number("number"))
	line := fmt.Sprintf("- **%d** (%s) — %s", q.Number, localTime(q.Asked, zone), inline(q.Question, inBoard))
	if q.Answered != "" {
		line += " — " + inline(q.Answer, inBoard)
	}
	return line
}

// reviewBlock is a review round with its findings and its text.
func reviewBlock(e *entry, zone *time.Location) []string {
	delta := ""
	if e.flag("delta") {
		delta = " delta"
	}
	blocker, major, minor, nit := e.counts()
	out := []string{fmt.Sprintf("Round %d%s on %s%s, %s, %s: %d blocker, %d major, %d minor, %d nit",
		e.number("round"), delta, e.text("on"), e.atCommits(inBoard), e.Actor, localTime(e.At, zone),
		blocker, major, minor, nit)}
	findings := e.objects("findings")
	if len(findings) > 0 {
		out = append(out, "")
	}
	for _, f := range findings {
		out = append(out, fmt.Sprintf("- %s %s at %s, for %s: %s", str(f, "id"), str(f, "severity"),
			inline(str(f, "place"), inBoard), inline(str(f, "owner"), inBoard), inline(str(f, "title"), inBoard)))
		out = append(out, quote(str(f, "detail"), inBoard)...)
	}
	if text := quote(e.Text, inBoard); len(text) > 0 {
		out = append(append(out, ""), text...)
	}
	return out
}

// findingRows is the table of the findings of a scope, with their state now.
func (j *journal) findingRows(t *board.Track) []string {
	rows := []string{
		"| Finding | Severity | What | Owner | State |",
		"| --- | --- | --- | --- | --- |",
	}
	for _, f := range t.Findings {
		state := f.State
		switch f.State {
		case "closed":
			// the events of a log have the seq of their place in it
			commits := j.entries[f.ClosedBy-1].commits()
			switch {
			case len(commits) == 1:
				for _, hash := range commits {
					state += " @ " + short(hash)
				}
			case len(commits) > 1:
				state += " @ " + shortList(commits, inBoard)
			}
		case "left":
			state += ": " + cell(f.Reason, inBoard)
		}
		rows = append(rows, fmt.Sprintf("| %s | %s | %s | %s | %s |",
			f.ID, f.Severity, cell(f.Title, inBoard), cell(f.Owner, inBoard), state))
	}
	return rows
}

// name is the Walden feature of an item, or the name of its first worktree.
func name(it *board.Item) string {
	if it.Feature != "" {
		return it.Feature
	}
	return worktreeName(it)
}

func (j *journal) itemBoard(it *board.Item, zone *time.Location) []byte {
	s := j.sectionsOf(func(e *entry) bool { return e.item == it.ID }, zone)
	d := &document{}
	d.line(generated)
	d.line("# ", it.ID, " — ", inline(name(it), inBoard))
	d.line()
	d.line("- Title: ", inline(it.Title, inBoard))
	d.line("- Source: ", inline(it.Source, inBoard))
	d.line("- Kind: ", it.Kind)
	if it.Scope != "" {
		d.line("- Scope: ", inline(it.Scope, inBoard))
	}
	worktrees := ""
	for i, w := range it.Worktrees {
		if i > 0 {
			worktrees += "; "
		}
		worktrees += fmt.Sprintf("%s → `%s`, branch `%s` (from %s)", inline(w.Repo, inBoard), inline(w.Path, inBoard),
			inline(w.Branch, inBoard), inline(w.Base, inBoard))
	}
	d.line("- Repositories and worktrees: ", worktrees)
	d.line("- Holds the worktrees: ", inline(holder(&it.Track), inBoard))
	d.line("- Phase: ", phaseCell(it))

	d.section("## Reproduction", s[secReproduction])
	d.section("## Spec", s[secSpec])
	d.section("## Implementation", s[secImplementation])
	d.section("## Review", s[secReview])
	d.section("### Findings", j.findingRows(&it.Track))
	d.section("## Questions for the operator", s[secQuestions])
	d.section("## Handover", s[secHandover])
	d.section("## Log", s[secLog])
	return []byte(d.String())
}

func (j *journal) roundBoard(step string, t *board.Track, zone *time.Location) []byte {
	s := j.sectionsOf(func(e *entry) bool { return e.roundStep == step }, zone)
	d := &document{}
	d.line(generated)
	d.line("# ", step, " — ", j.state.Round)
	d.line()
	d.line("- Holds: ", inline(holder(t), inBoard))
	d.section("## Review", s[secReview])
	d.section("### Findings", j.findingRows(t))
	d.section("## Handover", s[secHandover])
	d.section("## Log", s[secLog])
	return []byte(d.String())
}
