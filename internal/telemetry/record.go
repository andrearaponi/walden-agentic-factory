package telemetry

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"math/big"
	"strings"
	"unicode/utf8"
)

// Link is one OTLP span link target.
type Link struct {
	TraceID string
	SpanID  string
}

// Record is one validated spool record (version 1) or in-memory session record.
type Record struct {
	Kind          string
	Name          string
	Item          string
	StartNano     uint64
	EndNano       uint64
	TimeNano      uint64
	SpanID        string
	ParentSpanID  string
	NamesParent   bool
	Status        string
	StatusMessage string
	Severity      string
	Body          string
	Value         json.Number
	Unit          string
	Attrs         map[string]any
	Content       map[string]any
	Links         []Link
	Dispatches    []Dispatch
}

var severityNumbers = map[string]int{
	"TRACE":   1,
	"DEBUG":   5,
	"INFO":    9,
	"WARN":    13,
	"WARNING": 13,
	"ERROR":   17,
	"FATAL":   21,
}

// SeverityNumber returns the OpenTelemetry severity number for a log severity text.
func SeverityNumber(sev string) int {
	if n, ok := severityNumbers[sev]; ok {
		return n
	}
	return 9
}

// ParseTimeNano converts a non-negative JSON number of Unix seconds to exact
// nanoseconds using math/big.Rat, rejecting booleans, strings, negatives,
// non-finite values, and values >= 2^64.
func ParseTimeNano(v any) (uint64, bool) {
	num, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := num.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	r, ok := new(big.Rat).SetString(string(num))
	if !ok || r.Sign() < 0 {
		return 0, false
	}
	r.Mul(r, big.NewRat(1_000_000_000, 1))
	q := new(big.Int).Quo(r.Num(), r.Denom())
	if !q.IsUint64() {
		return 0, false
	}
	return q.Uint64(), true
}

func validateNumber(v any) (json.Number, bool) {
	num, ok := v.(json.Number)
	if !ok {
		return "", false
	}
	f, err := num.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return "", false
	}
	return num, true
}

func isJSONIntLiteral(num json.Number) bool {
	s := string(num)
	return s != "" && !strings.ContainsAny(s, ".eE")
}

func optText(obj map[string]any, key string) (string, bool) {
	v, exists := obj[key]
	if !exists || v == nil {
		return "", true
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return s, true
}

func filterHex16(v any) string {
	s, ok := v.(string)
	if ok && ValidHex16(s) {
		return s
	}
	return ""
}

func filterLinks(v any) []Link {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []Link
	for _, elem := range list {
		m, ok := elem.(map[string]any)
		if !ok {
			continue
		}
		tid, _ := m["trace_id"].(string)
		sid, _ := m["span_id"].(string)
		if ValidHex32(tid) && ValidHex16(sid) {
			out = append(out, Link{TraceID: tid, SpanID: sid})
		}
	}
	return out
}

// ParseLine validates one spool record line (version 1). It rejects invalid
// UTF-8, invalid JSON, trailing tokens, unknown versions/kinds, and invalid fields.
func ParseLine(raw []byte) (*Record, bool) {
	if !utf8.Valid(raw) {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, false
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, false
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, false
	}

	if ver, exists := obj["v"]; exists && ver != nil {
		num, ok := ver.(json.Number)
		if !ok || !isJSONIntLiteral(num) || string(num) != "1" {
			return nil, false
		}
	}

	kind, _ := obj["kind"].(string)
	if kind != "span" && kind != "log" && kind != "metric" {
		return nil, false
	}

	rec := &Record{
		Kind:    kind,
		Attrs:   map[string]any{},
		Content: map[string]any{},
	}

	for _, key := range []string{"attrs", "content"} {
		if rawMap, exists := obj[key]; exists && rawMap != nil {
			m, ok := rawMap.(map[string]any)
			if !ok {
				return nil, false
			}
			if key == "attrs" {
				rec.Attrs = m
			} else {
				rec.Content = m
			}
		}
	}

	if kind == "span" || kind == "log" {
		item, ok := optText(obj, "item")
		if !ok {
			return nil, false
		}
		rec.Item = item
	}

	if kind == "span" || kind == "metric" {
		name, ok := obj["name"].(string)
		if !ok || name == "" {
			return nil, false
		}
		rec.Name = name
	}

	switch kind {
	case "span":
		start, ok1 := ParseTimeNano(obj["start"])
		end, ok2 := ParseTimeNano(obj["end"])
		if !ok1 || !ok2 || end < start {
			return nil, false
		}
		rec.StartNano = start
		rec.EndNano = end
		rec.SpanID = filterHex16(obj["span_id"])
		rec.ParentSpanID = filterHex16(obj["parent_span_id"])
		rec.NamesParent = obj["parent_span_id"] != nil
		if st, ok := obj["status"].(string); ok && (st == "ok" || st == "error") {
			rec.Status = st
		}
		if msg, ok := optText(obj, "status_message"); ok {
			rec.StatusMessage = msg
		}
		rec.Links = filterLinks(obj["links"])

	case "log":
		ts, ok := ParseTimeNano(obj["time"])
		if !ok {
			return nil, false
		}
		body, ok := obj["body"].(string)
		if !ok {
			return nil, false
		}
		rec.TimeNano = ts
		rec.Body = body
		rec.SpanID = filterHex16(obj["span_id"])
		sev, _ := obj["severity"].(string)
		if _, valid := severityNumbers[sev]; valid {
			rec.Severity = sev
		} else {
			rec.Severity = "INFO"
		}

	case "metric":
		ts, ok := ParseTimeNano(obj["time"])
		if !ok {
			return nil, false
		}
		val, ok := validateNumber(obj["value"])
		if !ok {
			return nil, false
		}
		unit, ok := optText(obj, "unit")
		if !ok {
			return nil, false
		}
		rec.TimeNano = ts
		rec.Value = val
		rec.Unit = unit
	}

	return rec, true
}
