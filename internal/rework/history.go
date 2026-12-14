// Package rework reads board/events.jsonl step intervals and attributed agent
// sessions strictly read-only to separate review rework from first-pass spend.
package rework

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// Category names one of the seven disjoint rework partitions of round work.
type Category string

const (
	CatFirstPass       Category = "first pass"
	CatFixesRound0     Category = "fixes (round 0)"
	CatFixesCodeReview Category = "fixes (code review)"
	CatFollowUpReview  Category = "follow-up review"
	CatRound           Category = "(round)"
	CatUnclassified    Category = "(unclassified)"
	CatMixed           Category = "(mixed)"
)

// StepInterval records the active time window, holder, and derived rework
// category of one item.assigned step in board/events.jsonl.
type StepInterval struct {
	Item         string
	Step         string
	Holder       string // item.assigned data.to (exact agent name)
	Category     Category
	Start        time.Time
	End          *time.Time // nil when still open at EOF of board/events.jsonl
	EndExclusive bool       // true on superseding item.assigned ([Start, End)); false on inclusive close ([Start, End])
}

// Contains reports whether at lies within the active boundaries of iv.
func (iv StepInterval) Contains(at time.Time) bool {
	if at.Before(iv.Start) {
		return false
	}
	if iv.End == nil {
		return true
	}
	if iv.EndExclusive {
		return at.Before(*iv.End)
	}
	return !at.After(*iv.End)
}

// History holds per-item ordered step intervals folded from board/events.jsonl.
type History struct {
	intervals map[string][]StepInterval
}

// ReadHistory reads <factoryDir>/board/events.jsonl strictly read-only (never
// acquiring a lock or writing files) and folds its step intervals from seq 1.
// Missing, empty, or unreadable files return an empty History.
func ReadHistory(factoryDir string) *History {
	raw, err := os.ReadFile(filepath.Join(factoryDir, "board", "events.jsonl"))
	if err != nil || len(raw) == 0 {
		return &History{}
	}
	return FoldHistory(raw)
}

type itemTrack struct {
	openIdx               int
	hasLastReviewRound    bool
	lastReviewRound       int
	pendingFollowUpReview bool
}

// FoldHistory scans complete newline-terminated lines from raw (ignoring
// trailing cut bytes and corrupt or invalid event lines) via board.DecodeLine
// and board.Apply starting from seq 1, building ordered per-item StepIntervals.
func FoldHistory(raw []byte) *History {
	h := &History{intervals: make(map[string][]StepInterval)}
	lines := splitCompleteLines(raw)
	if len(lines) == 0 {
		return h
	}

	st, err := board.Fold(nil)
	if err != nil {
		return h
	}

	tracks := make(map[string]*itemTrack)
	trackFor := func(itemID string) *itemTrack {
		tr, ok := tracks[itemID]
		if !ok {
			tr = &itemTrack{openIdx: -1}
			tracks[itemID] = tr
		}
		return tr
	}

	for _, line := range lines {
		e, decErr := board.DecodeLine(line)
		if decErr != nil {
			continue
		}
		prevSeq := st.LastSeq
		if e.Seq > st.LastSeq {
			st.LastSeq = e.Seq - 1
		}
		if applyErr := board.Apply(st, e); applyErr != nil {
			st.LastSeq = prevSeq
			continue
		}
		if e.Item == nil || *e.Item == "" {
			continue
		}
		at, timeErr := time.Parse(time.RFC3339Nano, e.At)
		if timeErr != nil {
			continue
		}
		at = at.UTC()

		itemID := *e.Item
		data := decodeEventData(e.Data)
		tr := trackFor(itemID)

		switch e.Type {
		case "item.assigned":
			if tr.openIdx >= 0 {
				list := h.intervals[itemID]
				end := at
				list[tr.openIdx].End = &end
				list[tr.openIdx].EndExclusive = true
			}
			step := dataString(data, "step")
			holder := dataString(data, "to")
			cat := classifyAssignedStep(step, tr)
			h.intervals[itemID] = append(h.intervals[itemID], StepInterval{
				Item:     itemID,
				Step:     step,
				Holder:   holder,
				Category: cat,
				Start:    at,
			})
			tr.openIdx = len(h.intervals[itemID]) - 1

		case "step.done":
			if tr.openIdx >= 0 {
				list := h.intervals[itemID]
				end := at
				list[tr.openIdx].End = &end
				list[tr.openIdx].EndExclusive = false
				tr.openIdx = -1
			}

		case "step.paused", "step.blocked":
			// Pause and block keep the step interval open.

		case "review.round":
			if tr.openIdx >= 0 {
				list := h.intervals[itemID]
				end := at
				list[tr.openIdx].End = &end
				list[tr.openIdx].EndExclusive = false
				tr.openIdx = -1
			}
			if round, ok := dataInt(data, "round"); ok {
				tr.hasLastReviewRound = true
				tr.lastReviewRound = round
			}
			tr.pendingFollowUpReview = false

		case "item.dropped":
			if tr.openIdx >= 0 {
				list := h.intervals[itemID]
				end := at
				list[tr.openIdx].End = &end
				list[tr.openIdx].EndExclusive = false
				tr.openIdx = -1
			}
			tr.pendingFollowUpReview = false
		}
	}

	return h
}

func classifyAssignedStep(step string, tr *itemTrack) Category {
	switch step {
	case "preparation", "reproduction", "requirements", "design", "tasks", "spec", "implementation":
		tr.pendingFollowUpReview = false
		return CatFirstPass
	case "round0", "review", "delta":
		if tr.pendingFollowUpReview {
			return CatFollowUpReview
		}
		return CatFirstPass
	case "fixes":
		if !tr.hasLastReviewRound {
			return CatUnclassified
		}
		tr.pendingFollowUpReview = true
		if tr.lastReviewRound == 0 {
			return CatFixesRound0
		}
		return CatFixesCodeReview
	default:
		return CatUnclassified
	}
}

// Intervals returns a copy of all step intervals folded for item in
// chronological board/events.jsonl order.
func (h *History) Intervals(item string) []StepInterval {
	if h == nil || item == "" {
		return nil
	}
	list := h.intervals[item]
	if len(list) == 0 {
		return nil
	}
	out := make([]StepInterval, len(list))
	for i, iv := range list {
		if iv.End != nil {
			endCopy := *iv.End
			iv.End = &endCopy
		}
		out[i] = iv
	}
	return out
}

// Classify maps one response's attributed item, recorded session agent name,
// and valid response timestamp to a rework Category.
//
// Responses with no item attribution always classify as (round) without
// matching any item interval by time. Item-attributed responses require an
// exact agent == interval.Holder match and a valid timestamp within the
// interval's active boundaries, otherwise returning (unclassified).
func (h *History) Classify(item, agent string, at *time.Time) Category {
	if item == "" {
		return CatRound
	}
	if agent == "" || at == nil || h == nil {
		return CatUnclassified
	}
	for _, iv := range h.intervals[item] {
		if iv.Holder == agent && iv.Contains(*at) {
			return iv.Category
		}
	}
	return CatUnclassified
}

func splitCompleteLines(content []byte) [][]byte {
	var lines [][]byte
	for {
		end := bytes.IndexByte(content, '\n')
		if end < 0 {
			return lines
		}
		lines = append(lines, content[:end])
		content = content[end+1:]
	}
}

func decodeEventData(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil || m == nil {
		return map[string]any{}
	}
	return m
}

func dataString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func dataInt(m map[string]any, key string) (int, bool) {
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case json.Number:
		i, err := strconv.Atoi(n.String())
		return i, err == nil
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}
