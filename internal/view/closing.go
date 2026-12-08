package view

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

const timeLayout = "2006-01-02T15:04:05.000Z"

// localTime writes the time of an event in the zone of the views.
func localTime(at string, zone *time.Location) string {
	t, err := time.Parse(timeLayout, at)
	if err != nil {
		return at // the checks of the event log refuse such a time
	}
	return t.In(zone).Format("2006-01-02 15:04")
}

func short(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

// shortList writes a commit map as <repo>=<sha> in the order of the names.
func shortList(commits map[string]string, p place) string {
	repos := make([]string, 0, len(commits))
	for repo := range commits {
		repos = append(repos, repo)
	}
	sort.Strings(repos)
	for i, repo := range repos {
		repos[i] = inline(repo, p) + "=" + short(commits[repo])
	}
	return strings.Join(repos, " ")
}

// atCommits is " @ <short commit list>" for an event that has commits.
func (e *entry) atCommits(p place) string {
	if commits := e.commits(); commits != nil {
		return " @ " + shortList(commits, p)
	}
	return ""
}

func (e *entry) counts() (blocker, major, minor, nit int64) {
	counts, _ := e.data["counts"].(map[string]any)
	return num(counts, "blocker"), num(counts, "major"), num(counts, "minor"), num(counts, "nit")
}

// ClosingLine is the line with which a closing event ends a turn, and "" for
// any other event.
func ClosingLine(e board.Event) string {
	en, err := newEntry(e)
	if err != nil {
		return ""
	}
	return closingLine(en)
}

func closingLine(e *entry) string {
	switch e.Type {
	case "step.done":
		return "DONE " + e.scope() + " " + e.text("step") + e.atCommits(inBoard)
	case "step.blocked":
		return "BLOCKED " + e.scope() + " " + inline(e.text("reason"), inBoard)
	case "step.paused":
		return "PAUSED " + e.scope() + " " + e.text("step") + e.atCommits(inBoard)
	case "review.round":
		if e.flag("delta") && e.number("round") != 0 && len(e.objects("findings")) == 0 {
			return "DONE " + e.scope() + " delta" + e.atCommits(inBoard) + ": clean"
		}
		label := "review"
		if e.number("round") == 0 {
			label = "round 0"
		}
		blocker, major, minor, _ := e.counts()
		return fmt.Sprintf("DONE %s %s%s: %d blocker, %d major, %d minor",
			e.scope(), label, e.atCommits(inBoard), blocker, major, minor)
	}
	return ""
}

// summary is what a log line says of an event.
func summary(e *entry, p place) string {
	on := ""
	if e.text("on") != "" {
		on = " on " + e.text("on")
	}
	switch e.Type {
	case "log.opened":
		return fmt.Sprintf("log opened: round %s, factory %s", e.text("round"), e.text("version"))
	case "log.repaired":
		return fmt.Sprintf("log repaired: %d cut bytes removed", e.number("removed_bytes"))
	case "item.added":
		return e.item + " added: " + inline(e.text("title"), p)
	case "item.assigned":
		return e.scope() + " " + e.text("step") + on + " to " + inline(e.text("to"), p) + e.atCommits(p)
	case "item.dropped":
		return e.item + " dropped"
	case "step.done":
		return e.scope() + " " + e.text("step") + " done" + e.atCommits(p)
	case "step.blocked":
		return e.scope() + " " + e.text("step") + " blocked: " + inline(e.text("reason"), p)
	case "step.paused":
		return e.scope() + " " + e.text("step") + " paused" + e.atCommits(p)
	case "review.round":
		delta := ""
		if e.flag("delta") {
			delta = " delta"
		}
		blocker, major, minor, nit := e.counts()
		return fmt.Sprintf("%s round %d%s%s%s: %d blocker, %d major, %d minor, %d nit",
			e.scope(), e.number("round"), delta, on, e.atCommits(p), blocker, major, minor, nit)
	case "question.asked":
		item := ""
		if e.item != "" {
			item = " (" + e.item + ")"
		}
		return fmt.Sprintf("question %d%s for %s", e.number("number"), item, e.text("audience"))
	case "question.answered":
		by := ""
		if e.text("by") == "operator" {
			by = ", decided by operator"
		}
		return fmt.Sprintf("question %d answered%s", e.number("number"), by)
	case "decision":
		out := "decision"
		if e.item != "" {
			out += " on " + e.item
		}
		if e.text("by") == "operator" {
			out += ", by operator"
		}
		return out
	case "approval":
		return e.item + " " + e.text("phase") + " approved" + e.atCommits(p)
	case "merge.requested":
		return fmt.Sprintf("%s ready: merge request of %s @ %s against %s",
			e.item, inline(e.text("repo"), p), short(e.text("commit")), short(e.text("against")))
	case "merge.done":
		predicted := "as predicted"
		if !e.flag("as_predicted") {
			predicted = "not as predicted"
		}
		return fmt.Sprintf("%s merged in %s as %s, tree %s, %s",
			e.item, inline(e.text("repo"), p), short(e.text("commit")), short(e.text("tree")), predicted)
	case "round.hold":
		return "factory paused"
	case "round.resume":
		return "factory resumed"
	case "round.closed":
		return "round closed"
	case "delivery.preflight", "delivery.pushed", "delivery.opened", "delivery.ci", "delivery.merged":
		out := strings.TrimPrefix(e.Type, "delivery.") + " @ " + short(e.text("head"))
		if outcome := e.text("outcome"); outcome != "" {
			out += ": " + inline(outcome, p)
		}
		if link := e.text("link"); link != "" {
			out += " " + inline(link, p)
		}
		return out
	case "agent.started":
		return fmt.Sprintf("agent %s started: %s, %s, %s", inline(e.text("name"), p), inline(e.text("role"), p),
			inline(e.text("cli"), p), inline(e.text("model"), p))
	case "agent.stopped":
		return "agent " + inline(e.text("name"), p) + " stopped"
	case "lock.incident":
		return "lock " + inline(e.text("resource"), p) + ": " + inline(e.text("incident"), p)
	}
	return e.Type // note, and the types that only the board of an item lists
}
