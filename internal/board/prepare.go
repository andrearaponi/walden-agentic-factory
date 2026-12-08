package board

import (
	"encoding/json"
	"fmt"
)

// Prepare turns what a caller asks for into the event that will be written: it
// refuses what only the binary writes and what the checks of one event refuse,
// sets the values that the binary owns, and writes the data with its keys
// sorted. The seq and the time are set by whoever appends.
func Prepare(s *State, in Event) (Event, error) {
	rule, ok := types[in.Type]
	if !ok {
		return Event{}, refuse("type", "unknown type %q", in.Type)
	}
	if !rule.caller {
		return Event{}, refuse("type", "only the binary writes %q", in.Type)
	}
	if in.Seq != 0 {
		return Event{}, refuse("seq", "set by the binary")
	}
	if in.At != "" {
		return Event{}, refuse("at", "set by the binary")
	}
	data, err := decodeData(in.Data)
	if err != nil {
		return Event{}, err
	}
	if err := checkSetByBinary(data, rule); err != nil {
		return Event{}, err
	}
	if err := checkShape(in, data, rule, false); err != nil {
		return Event{}, err
	}
	setValues(s, in, data)
	out := in
	if out.Data, err = json.Marshal(data); err != nil {
		return Event{}, refuse("data", "%v", err)
	}
	if err := checkSize(out.Data); err != nil {
		return Event{}, err
	}
	return out, nil
}

// checkSetByBinary refuses data in which a caller gives a value that the binary
// sets.
func checkSetByBinary(data map[string]any, rule typeRule) error {
	for _, f := range rule.fields {
		if _, given := data[f.name]; given && f.bySystem {
			return refuse("data."+f.name, "set by the binary")
		}
		if f.kind != kindFindings {
			continue
		}
		list, _ := data[f.name].([]any)
		for i, element := range list {
			finding, _ := element.(map[string]any)
			if _, given := finding["id"]; given {
				return refuse(fmt.Sprintf("data.%s[%d].id", f.name, i), "set by the binary")
			}
		}
	}
	return nil
}
