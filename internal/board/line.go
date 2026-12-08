package board

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

var keys = [...]string{"seq", "at", "actor", "type", "item", "ref", "data", "text"}

// DecodeLine reads one line of the log, without its newline. It is stricter
// than encoding/json, which matches keys in any case, keeps the last of two
// equal keys, turns an invalid byte into U+FFFD and reads null as anything.
// Check does the rest.
func DecodeLine(line []byte) (Event, error) {
	var e Event
	if !utf8.Valid(line) {
		return e, refuse("", "not valid UTF-8")
	}
	text := string(line)
	dec := json.NewDecoder(strings.NewReader(text))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return e, refuse("", "not a JSON object")
	}
	var values [len(keys)]json.RawMessage
	for i, key := range keys {
		if !dec.More() {
			return e, refuse(key, "the key is missing")
		}
		token, err := dec.Token()
		if err != nil {
			return e, refuse("", "not a JSON object: %v", err)
		}
		if token != key {
			return e, refuse("", "key %q where %q is expected: the keys are %s, in this order", token, key, strings.Join(keys[:], ", "))
		}
		if err := dec.Decode(&values[i]); err != nil {
			return e, refuse(key, "not a JSON value: %v", err)
		}
	}
	if dec.More() {
		token, _ := dec.Token()
		return e, refuse("", "key %q after %q: the keys are %s, each once", token, keys[len(keys)-1], strings.Join(keys[:], ", "))
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') {
		return e, refuse("", "not a JSON object")
	}
	if strings.TrimSpace(text[dec.InputOffset():]) != "" {
		return e, refuse("", "more than one JSON object")
	}

	seq, ok := positive(values[0])
	if !ok {
		return e, refuse("seq", "not an integer of 1 or more")
	}
	e.Seq = seq
	for _, f := range []struct {
		value int
		to    *string
	}{{1, &e.At}, {2, &e.Actor}, {3, &e.Type}, {7, &e.Text}} {
		if !readString(values[f.value], f.to) {
			return e, refuse(keys[f.value], "not a string")
		}
	}
	if !timeForm.MatchString(e.At) {
		return e, refuse("at", "%q is not a time as YYYY-MM-DDTHH:MM:SS.mmmZ", e.At)
	}
	if string(values[4]) != "null" {
		e.Item = new(string)
		if !readString(values[4], e.Item) {
			return e, refuse("item", "not a string or null")
		}
	}
	if string(values[5]) != "null" {
		ref, ok := positive(values[5])
		if !ok {
			return e, refuse("ref", "not an integer of 1 or more, or null")
		}
		e.Ref = &ref
	}
	if !strings.HasPrefix(string(values[6]), "{") {
		return e, refuse("data", "not a JSON object")
	}
	e.Data = values[6]
	return e, nil
}

func readString(value json.RawMessage, to *string) bool {
	return strings.HasPrefix(string(value), `"`) && json.Unmarshal(value, to) == nil
}

func positive(value json.RawMessage) (int64, bool) {
	n, ok := integer(json.Number(value))
	return n, ok && n >= 1
}
