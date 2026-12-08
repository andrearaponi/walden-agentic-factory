package view

import (
	"bytes"
	"encoding/json"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// The steps of the round, which have a board of their own, in the order of
// their boards.
var roundSteps = []string{"integration", "test"}

// entry is an event of the log, with what the views need to know of it.
type entry struct {
	board.Event
	data      map[string]any
	item      string // the item of its scope, or ""
	roundStep string // the round step of its scope, or ""
	phase     string // the phase of the item after this event
}

// scope is the name of the item or of the round step of the event, or "".
func (e *entry) scope() string {
	if e.item != "" {
		return e.item
	}
	return e.roundStep
}

// journal is the log as the views read it: its events, and the state that the
// state function of the event log gives for them.
type journal struct {
	entries []*entry
	state   *board.State
	items   map[string]*board.Item
}

// walk applies the events one by one, so that a view can take a fact of the
// time of an event, such as the phase that an item had then. It computes no
// state of its own.
func walk(events []board.Event) (*journal, error) {
	state, err := board.Fold(nil)
	if err != nil {
		return nil, err
	}
	j := &journal{state: state, items: map[string]*board.Item{}}
	for _, e := range events {
		if err := board.Apply(state, e); err != nil {
			return nil, err
		}
		if e.Type == "item.added" {
			added := state.Items[len(state.Items)-1]
			j.items[added.ID] = added
		}
		en, err := newEntry(e)
		if err != nil {
			return nil, err
		}
		if e.Type == "question.answered" { // it has no item: its question has
			en.item = j.question(en.number("number")).Item
		}
		if it := j.items[en.item]; it != nil {
			en.phase = it.Phase
		}
		j.entries = append(j.entries, en)
	}
	return j, nil
}

// newEntry reads the data of an event and the scope that the event itself says.
func newEntry(e board.Event) (*entry, error) {
	en := &entry{Event: e, data: map[string]any{}}
	if len(e.Data) > 0 {
		dec := json.NewDecoder(bytes.NewReader(e.Data))
		dec.UseNumber()
		if err := dec.Decode(&en.data); err != nil {
			return nil, err
		}
	}
	if e.Item != nil {
		en.item = *e.Item
		return en, nil
	}
	switch e.Type {
	case "item.assigned", "step.done", "step.blocked", "step.paused":
		en.roundStep = en.text("step")
	case "review.round", "finding.closed", "finding.left":
		en.roundStep = roundSteps[0] // the review of the integration
	}
	return en, nil
}

func (j *journal) question(n int64) *board.Question {
	for _, q := range j.state.Questions {
		if int64(q.Number) == n {
			return q
		}
	}
	return &board.Question{}
}

func (e *entry) text(key string) string { return str(e.data, key) }

func (e *entry) flag(key string) bool {
	b, _ := e.data[key].(bool)
	return b
}

func (e *entry) number(key string) int64 { return num(e.data, key) }

func (e *entry) strings(key string) []string {
	elements, _ := e.data[key].([]any)
	out := make([]string, len(elements))
	for i, element := range elements {
		out[i], _ = element.(string)
	}
	return out
}

// objects returns a list of objects of the data, such as the findings.
func (e *entry) objects(key string) []map[string]any {
	elements, _ := e.data[key].([]any)
	out := make([]map[string]any, len(elements))
	for i, element := range elements {
		out[i], _ = element.(map[string]any)
	}
	return out
}

// commits returns the commit map of the data, or nil.
func (e *entry) commits() map[string]string {
	object, _ := e.data["commits"].(map[string]any)
	if len(object) == 0 {
		return nil
	}
	out := map[string]string{}
	for repo := range object {
		out[repo] = str(object, repo)
	}
	return out
}

func str(data map[string]any, key string) string {
	s, _ := data[key].(string)
	return s
}

func num(data map[string]any, key string) int64 {
	n, _ := data[key].(json.Number)
	i, _ := n.Int64()
	return i
}
