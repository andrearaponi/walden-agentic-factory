package board

import (
	"encoding/json"
	"strings"
	"testing"
)

const at0 = "2026-12-07T08:00:00.000Z"

// opened is the first line of a log, written by hand.
func opened(seq int64) Event {
	return Event{Seq: seq, At: at0, Actor: "factory", Type: "log.opened",
		Data: json.RawMessage(`{"format":1,"round":"wf-test","version":"0.4.0"}`)}
}

// journal is a log in memory with its state.
type journal struct {
	t  *testing.T
	s  *State
	at string // the time of the next event; at0 when empty
}

func newJournal(t *testing.T) *journal {
	t.Helper()
	j := &journal{t: t, s: &State{}}
	if err := Apply(j.s, opened(1)); err != nil {
		t.Fatal(err)
	}
	return j
}

// add appends what a caller asks for, and returns the refusal.
func (j *journal) add(e Event) error {
	out, err := Prepare(j.s, e)
	if err != nil {
		return err
	}
	out.Seq, out.At = j.s.LastSeq+1, at0
	if j.at != "" {
		out.At = j.at
	}
	return Apply(j.s, out)
}

// must appends events that have to be accepted, and returns the seq of the last.
func (j *journal) must(events ...Event) int64 {
	j.t.Helper()
	for _, e := range events {
		if err := j.add(e); err != nil {
			j.t.Fatalf("%s: %v", e.Type, err)
		}
	}
	return j.s.LastSeq
}

func by(actor string, e Event) Event {
	e.Actor = actor
	return e
}

func ref(seq int64, e Event) Event {
	e.Ref = &seq
	return e
}

func added(item string) Event {
	return in("item.added", item,
		`{"title":"Title of `+item+`","kind":"feature","source":"design","worktrees":[{"repo":"r","path":"wt/r/`+item+`","branch":"`+item+`","base":"main"}]}`)
}

func assigned(item, step string) Event {
	return in("item.assigned", item, `{"to":"wf-agent","step":"`+step+`"}`)
}

func done(item, step string) Event {
	return in("step.done", item, `{"step":"`+step+`"}`)
}

// findingsOf writes one finding per severity.
func findingsOf(severity ...string) string {
	list := make([]string, len(severity))
	for i, s := range severity {
		list[i] = `{"severity":"` + s + `","owner":"wf-spec","place":"a.go:1","title":"t"}`
	}
	return "[" + strings.Join(list, ",") + "]"
}

func reviewed(item string, round, on, findings, extra string) Event {
	return in("review.round", item,
		`{"round":`+round+`,"on":"`+on+`","commits":{"r":"0123abc"},"findings":`+findings+extra+`}`)
}

func asked(item string) Event {
	return in("question.asked", item, `{"audience":"operator","blocking":true,"question":"q?"}`)
}

func answered(number string) Event {
	return in("question.answered", "", `{"number":`+number+`,"answer":"yes","by":"operator"}`)
}

func decided() Event {
	return in("decision", "", `{"decision":"drop it","by":"operator"}`)
}

func approval(item, phase string) Event {
	return in("approval", item, `{"feature":"f","phase":"`+phase+`","commits":{"r":"0123abc"},"walden":"approved"}`)
}

func mergeRequested(item string) Event {
	return in("merge.requested", item, `{"repo":"r","branch":"b","commit":"0123abc","against":"4567def"}`)
}

func mergeDone(item string) Event {
	return in("merge.done", item,
		`{"repo":"r","commit":"0123abc","tree":"0123456789012345678901234567890123456789","as_predicted":true}`)
}

func bare(typ string) Event { return in(typ, "", "") }

func noted(item string) Event { return in("note", item, "") }

func signalled() Event { return in("signal", "", `{"fact":"f","source":"s"}`) }
