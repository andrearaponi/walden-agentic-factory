package board

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// in is what a caller gives to an append: no seq, no time.
func in(typ, item, data string) Event {
	e := Event{Actor: "wf-test", Type: typ}
	if data != "" {
		e.Data = json.RawMessage(data)
	}
	if item != "" {
		e.Item = &item
	}
	return e
}

// refused fails the test unless err is a refusal of the named field.
func refused(t *testing.T, err error, field string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error = %v, want a refusal of %s", err, field)
	}
	if e.Field != field {
		t.Fatalf("field = %q (%v), want %q", e.Field, err, field)
	}
	if !strings.Contains(err.Error(), field) {
		t.Fatalf("error %q does not name %q", err, field)
	}
}

func accepted(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
}

func prepare(e Event) error {
	_, err := Prepare(&State{}, e)
	return err
}
