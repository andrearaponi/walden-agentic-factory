// Package board holds the events of a round, their checks, and the function
// that turns them into the state of the round. It reads no file, no clock and
// no environment: the same events always give the same state.
package board

import (
	"encoding/json"
	"fmt"
)

// Event is one line of the log. The order of the fields is the order of the
// keys in the line.
type Event struct {
	Seq   int64           `json:"seq"`
	At    string          `json:"at"`
	Actor string          `json:"actor"`
	Type  string          `json:"type"`
	Item  *string         `json:"item"`
	Ref   *int64          `json:"ref"`
	Data  json.RawMessage `json:"data"`
	Text  string          `json:"text"`
}

// Error is a refusal of an event. It names the field that is wrong, and the
// seq of the event when it has one.
type Error struct {
	Seq   int64
	Field string
	Msg   string
}

func (e *Error) Error() string {
	msg := e.Msg
	if e.Field != "" {
		msg = e.Field + ": " + msg
	}
	if e.Seq != 0 && e.Field != "seq" { // a wrong seq names itself
		msg = fmt.Sprintf("seq %d: %s", e.Seq, msg)
	}
	return msg
}

func refuse(field, format string, a ...any) *Error {
	return &Error{Field: field, Msg: fmt.Sprintf(format, a...)}
}
