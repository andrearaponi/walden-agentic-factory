package round

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

const eventTimeLayout = "2006-01-02T15:04:05.000Z"

// IsClosed reports whether phase is a closed phase
// (ready, integrated, delivered, merged, done, or dropped).
func IsClosed(phase string) bool {
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "ready", "integrated", "delivered", "merged", "done", "dropped":
		return true
	}
	return false
}

// IsOpen reports whether phase is not closed.
func IsOpen(phase string) bool {
	return !IsClosed(phase)
}

// IsOver reports whether phase is an over phase
// (delivered, merged, done, or dropped).
func IsOver(phase string) bool {
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "delivered", "merged", "done", "dropped":
		return true
	}
	return false
}

// IsReviewed reports whether phase is ready or integrated.
func IsReviewed(phase string) bool {
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "ready", "integrated":
		return true
	}
	return false
}

// WorktreeName returns the last path component of the first worktree of it.
func WorktreeName(it *board.Item) string {
	if it == nil || len(it.Worktrees) == 0 {
		return ""
	}
	p := strings.TrimRight(it.Worktrees[0].Path, "/")
	if p == "" {
		return ""
	}
	return path.Base(p)
}

// FeatureLabel returns <worktree>, or <worktree> (Walden: <feature>) when the
// item has a Walden feature distinct from its worktree name.
func FeatureLabel(it *board.Item) string {
	if it == nil {
		return ""
	}
	wt := WorktreeName(it)
	if it.Feature != "" && it.Feature != wt {
		return wt + " (Walden: " + it.Feature + ")"
	}
	return wt
}

// PhaseLabel returns the item's phase word with open-step detail when a step is open.
func PhaseLabel(it *board.Item) string {
	if it == nil {
		return ""
	}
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

// WaitingFor returns the blocked reason (if the open step is blocked) and open
// question numbers for it, joined by "; ", or "" when nothing is waited on.
func WaitingFor(events []board.Event, state *board.State, it *board.Item) string {
	if it == nil {
		return ""
	}
	var out []string
	if it.Step != nil && it.Step.Status == "blocked" {
		for i := len(events) - 1; i >= 0; i-- {
			e := events[i]
			if e.Item != nil && *e.Item == it.ID && e.Type == "step.blocked" {
				data := decodeData(e.Data)
				if reason := cleanInline(strVal(data, "reason")); reason != "" {
					out = append(out, reason)
				}
				break
			}
		}
	}
	if state != nil {
		for _, q := range state.Questions {
			if q.Item == it.ID && q.Answered == "" {
				out = append(out, fmt.Sprintf("question %d", q.Number))
			}
		}
	}
	return strings.Join(out, "; ")
}

// LastVerdict returns the last code-review verdict (review.round with round != 0)
// of it, or nil if none exists.
func LastVerdict(it *board.Item) *board.Round {
	if it == nil {
		return nil
	}
	for i := len(it.Rounds) - 1; i >= 0; i-- {
		if it.Rounds[i].Round != 0 {
			r := it.Rounds[i]
			return &r
		}
	}
	return nil
}

// FailingStreak returns the number of consecutive review rounds ending at the
// last round (including round 0 and code reviews) that each had blocker + major > 0.
func FailingStreak(it *board.Item) int {
	if it == nil {
		return 0
	}
	streak := 0
	for _, r := range it.Rounds {
		if r.Counts.Blocker+r.Counts.Major > 0 {
			streak++
		} else {
			streak = 0
		}
	}
	return streak
}

// LastItemEventTime returns the timestamp of the latest event belonging to itemID
// (any event whose item equals itemID, or a question.answered for a question of itemID).
func LastItemEventTime(events []board.Event, state *board.State, itemID string) (time.Time, bool) {
	if itemID == "" {
		return time.Time{}, false
	}
	qItem := make(map[int64]string)
	if state != nil {
		for _, q := range state.Questions {
			if q.Item != "" {
				qItem[int64(q.Number)] = q.Item
			}
		}
	}
	var latest time.Time
	found := false
	for _, e := range events {
		match := e.Item != nil && *e.Item == itemID
		if !match && e.Type == "question.answered" {
			data := decodeData(e.Data)
			if qItem[numVal(data, "number")] == itemID {
				match = true
			}
		}
		if !match {
			continue
		}
		t, ok := ParseTime(e.At)
		if !ok {
			continue
		}
		if !found || t.After(latest) {
			latest = t
			found = true
		}
	}
	return latest, found
}

// PausedSince returns the timestamp of the last round.hold event when the round
// is currently held (state.Status == "held").
func PausedSince(events []board.Event, state *board.State) (time.Time, bool) {
	if state == nil || state.Status != "held" {
		return time.Time{}, false
	}
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Type == "round.hold" {
			return ParseTime(events[i].At)
		}
	}
	return time.Time{}, false
}

// LastResumeTime returns the timestamp of the last round.resume event while
// the round is open (state.Status == "open").
func LastResumeTime(events []board.Event, state *board.State) (time.Time, bool) {
	if state == nil || state.Status != "open" {
		return time.Time{}, false
	}
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Type == "round.resume" {
			return ParseTime(events[i].At)
		}
	}
	return time.Time{}, false
}

// QuestionText formats an open question with its "for <audience>: " prefix and
// optional fields on one line, with no HTML entity escaping.
func QuestionText(q *board.Question) string {
	if q == nil {
		return ""
	}
	line := fmt.Sprintf("for %s: %s", q.Audience, cleanInline(q.Question))
	if len(q.Options) > 0 {
		opts := make([]string, len(q.Options))
		for i, opt := range q.Options {
			opts[i] = cleanInline(opt)
		}
		line += " Options: " + strings.Join(opts, "; ") + "."
	}
	if q.Recommended != "" {
		line += " Recommended: " + cleanInline(q.Recommended)
		if q.Reason != "" {
			line += ", because " + cleanInline(q.Reason)
		}
		line += "."
	}
	for _, field := range []struct{ label, value string }{
		{"Decided by default", q.Default},
		{"Risk", q.Risk},
		{"Waiting behind it", q.Waiting},
	} {
		if field.value != "" {
			line += " " + field.label + ": " + cleanInline(field.value) + "."
		}
	}
	return line
}

// StatusEvents filters events to the status-log event types (every event type
// except signal, finding.closed, finding.left, lock.run, and note with an item).
func StatusEvents(events []board.Event) []board.Event {
	out := make([]board.Event, 0, len(events))
	for _, e := range events {
		switch e.Type {
		case "signal", "finding.closed", "finding.left", "lock.run":
			continue
		case "note":
			if e.Item != nil {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// EventSummary returns the plain, unescaped summary string for an event.
func EventSummary(e board.Event) string {
	data := decodeData(e.Data)
	item := ""
	if e.Item != nil {
		item = *e.Item
	}
	scope := item
	if scope == "" {
		switch e.Type {
		case "item.assigned", "step.done", "step.blocked", "step.paused":
			scope = strVal(data, "step")
		case "review.round", "finding.closed", "finding.left":
			scope = "integration"
		}
	}
	on := ""
	if v := strVal(data, "on"); v != "" {
		on = " on " + v
	}
	atCommits := formatAtCommits(data)

	switch e.Type {
	case "log.opened":
		return fmt.Sprintf("log opened: round %s, factory %s", strVal(data, "round"), strVal(data, "version"))
	case "log.repaired":
		return fmt.Sprintf("log repaired: %d cut bytes removed", numVal(data, "removed_bytes"))
	case "item.added":
		return item + " added: " + cleanInline(strVal(data, "title"))
	case "item.assigned":
		return scope + " " + strVal(data, "step") + on + " to " + cleanInline(strVal(data, "to")) + atCommits
	case "item.dropped":
		return item + " dropped"
	case "step.done":
		return scope + " " + strVal(data, "step") + " done" + atCommits
	case "step.blocked":
		return scope + " " + strVal(data, "step") + " blocked: " + cleanInline(strVal(data, "reason"))
	case "step.paused":
		return scope + " " + strVal(data, "step") + " paused" + atCommits
	case "review.round":
		delta := ""
		if boolVal(data, "delta") {
			delta = " delta"
		}
		counts, _ := data["counts"].(map[string]any)
		return fmt.Sprintf("%s round %d%s%s%s: %d blocker, %d major, %d minor, %d nit",
			scope, numVal(data, "round"), delta, on, atCommits,
			numVal(counts, "blocker"), numVal(counts, "major"), numVal(counts, "minor"), numVal(counts, "nit"))
	case "question.asked":
		itemParen := ""
		if item != "" {
			itemParen = " (" + item + ")"
		}
		return fmt.Sprintf("question %d%s for %s", numVal(data, "number"), itemParen, strVal(data, "audience"))
	case "question.answered":
		by := ""
		if strVal(data, "by") == "operator" {
			by = ", decided by operator"
		}
		return fmt.Sprintf("question %d answered%s", numVal(data, "number"), by)
	case "decision":
		out := "decision"
		if item != "" {
			out += " on " + item
		}
		if strVal(data, "by") == "operator" {
			out += ", by operator"
		}
		return out
	case "approval":
		return item + " " + strVal(data, "phase") + " approved" + atCommits
	case "merge.requested":
		return fmt.Sprintf("%s ready: merge request of %s @ %s against %s",
			item, cleanInline(strVal(data, "repo")), shortHash(strVal(data, "commit")), shortHash(strVal(data, "against")))
	case "merge.done":
		predicted := "as predicted"
		if !boolVal(data, "as_predicted") {
			predicted = "not as predicted"
		}
		return fmt.Sprintf("%s merged in %s as %s, tree %s, %s",
			item, cleanInline(strVal(data, "repo")), shortHash(strVal(data, "commit")), shortHash(strVal(data, "tree")), predicted)
	case "round.hold":
		return "factory paused"
	case "round.resume":
		return "factory resumed"
	case "round.closed":
		return "round closed"
	case "delivery.preflight", "delivery.pushed", "delivery.opened", "delivery.ci", "delivery.merged":
		out := strings.TrimPrefix(e.Type, "delivery.") + " @ " + shortHash(strVal(data, "head"))
		if outcome := strVal(data, "outcome"); outcome != "" {
			out += ": " + cleanInline(outcome)
		}
		if link := strVal(data, "link"); link != "" {
			out += " " + cleanInline(link)
		}
		return out
	case "agent.started":
		return fmt.Sprintf("agent %s started: %s, %s, %s",
			cleanInline(strVal(data, "name")), cleanInline(strVal(data, "role")),
			cleanInline(strVal(data, "cli")), cleanInline(strVal(data, "model")))
	case "agent.stopped":
		return "agent " + cleanInline(strVal(data, "name")) + " stopped"
	case "lock.incident":
		return "lock " + cleanInline(strVal(data, "resource")) + ": " + cleanInline(strVal(data, "incident"))
	}
	return e.Type
}

// ParseTime parses an event timestamp (RFC3339 UTC with milliseconds).
func ParseTime(at string) (time.Time, bool) {
	if t, err := time.Parse(eventTimeLayout, at); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func decodeData(raw json.RawMessage) map[string]any {
	out := map[string]any{}
	if len(raw) == 0 {
		return out
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	_ = dec.Decode(&out)
	return out
}

func strVal(data map[string]any, key string) string {
	s, _ := data[key].(string)
	return s
}

func boolVal(data map[string]any, key string) bool {
	b, _ := data[key].(bool)
	return b
}

func numVal(data map[string]any, key string) int64 {
	if data == nil {
		return 0
	}
	n, _ := data[key].(json.Number)
	i, _ := n.Int64()
	return i
}

func shortHash(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

func formatAtCommits(data map[string]any) string {
	obj, _ := data["commits"].(map[string]any)
	if len(obj) == 0 {
		return ""
	}
	repos := make([]string, 0, len(obj))
	for repo := range obj {
		repos = append(repos, repo)
	}
	sort.Strings(repos)
	parts := make([]string, len(repos))
	for i, repo := range repos {
		parts[i] = cleanInline(repo) + "=" + shortHash(strVal(obj, repo))
	}
	return " @ " + strings.Join(parts, " ")
}

func isLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

func cleanInline(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var parts []string
	start := 0
	for i, r := range s {
		if isLineBreak(r) {
			parts = append(parts, s[start:i])
			start = i + utf8.RuneLen(r)
		}
	}
	if start < len(s) {
		parts = append(parts, s[start:])
	}
	joined := strings.Join(parts, " ")
	if end, _ := utf8.DecodeLastRuneInString(s); isLineBreak(end) {
		joined += " "
	}
	return joined
}
