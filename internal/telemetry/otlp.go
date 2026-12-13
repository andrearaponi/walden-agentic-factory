package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
)

// Bucket bounds for derived lock histograms and OpenTelemetry gen_ai response histograms.
var (
	LockBounds     = []float64{0.1, 1, 5, 15, 30, 60, 120, 300, 600, 900, 1800, 3600}
	TokenBounds    = []float64{1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144, 1048576, 4194304, 16777216, 67108864}
	DurationBounds = []float64{0.01, 0.02, 0.04, 0.08, 0.16, 0.32, 0.64, 1.28, 2.56, 5.12, 10.24, 20.48, 40.96, 81.92}
)

// Observation is one data observation fed into HistogramMetric or SumMetric.
type Observation struct {
	Attrs     []OTLPAttr
	StartNano uint64
	EndNano   uint64
	Value     float64
	IntValue  int64
}

// OTLPAttr is one key/value attribute in OTLP JSON.
type OTLPAttr struct {
	Key   string    `json:"key"`
	Value OTLPValue `json:"value"`
}

// OTLPValue is an OTLP AnyValue in JSON. Pointer fields ensure zero values
// ("", false, 0) are never omitted by omitempty.
type OTLPValue struct {
	StringValue *string         `json:"stringValue,omitempty"`
	BoolValue   *bool           `json:"boolValue,omitempty"`
	IntValue    *string         `json:"intValue,omitempty"`
	DoubleValue *float64        `json:"doubleValue,omitempty"`
	ArrayValue  *OTLPArrayValue `json:"arrayValue,omitempty"`
}

// OTLPArrayValue holds an OTLP arrayValue list.
type OTLPArrayValue struct {
	Values []OTLPValue `json:"values"`
}

// OTLPResource wraps resource attributes.
type OTLPResource struct {
	Attributes []OTLPAttr `json:"attributes"`
}

// OTLPScope identifies the instrumentation scope.
type OTLPScope struct {
	Name string `json:"name"`
}

// OTLPStatus is an OTLP span status object; marshals as {} when unset.
type OTLPStatus struct {
	Code    int    `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// OTLPLink is an OTLP span link.
type OTLPLink struct {
	TraceID string `json:"traceId"`
	SpanID  string `json:"spanId"`
}

// OTLPSpan is an OTLP trace span in JSON.
type OTLPSpan struct {
	TraceID           string     `json:"traceId"`
	SpanID            string     `json:"spanId"`
	ParentSpanID      string     `json:"parentSpanId,omitempty"`
	Name              string     `json:"name"`
	Kind              int        `json:"kind"`
	StartTimeUnixNano string     `json:"startTimeUnixNano"`
	EndTimeUnixNano   string     `json:"endTimeUnixNano"`
	Status            OTLPStatus `json:"status"`
	Attributes        []OTLPAttr `json:"attributes"`
	Links             []OTLPLink `json:"links,omitempty"`
}

// OTLPLogRecord is an OTLP log record in JSON.
type OTLPLogRecord struct {
	TimeUnixNano         string     `json:"timeUnixNano"`
	ObservedTimeUnixNano string     `json:"observedTimeUnixNano"`
	SeverityText         string     `json:"severityText"`
	SeverityNumber       int        `json:"severityNumber"`
	Body                 OTLPValue  `json:"body"`
	Attributes           []OTLPAttr `json:"attributes"`
	TraceID              string     `json:"traceId"`
	SpanID               string     `json:"spanId,omitempty"`
}

// OTLPNumberDataPoint is an OTLP gauge or sum data point in JSON.
type OTLPNumberDataPoint struct {
	StartTimeUnixNano string     `json:"startTimeUnixNano,omitempty"`
	TimeUnixNano      string     `json:"timeUnixNano"`
	AsInt             *string    `json:"asInt,omitempty"`
	AsDouble          *float64   `json:"asDouble,omitempty"`
	Attributes        []OTLPAttr `json:"attributes"`
}

// OTLPGauge is an OTLP gauge metric body.
type OTLPGauge struct {
	DataPoints []OTLPNumberDataPoint `json:"dataPoints"`
}

// OTLPSum is an OTLP sum metric body.
type OTLPSum struct {
	AggregationTemporality int                   `json:"aggregationTemporality"`
	IsMonotonic            bool                  `json:"isMonotonic"`
	DataPoints             []OTLPNumberDataPoint `json:"dataPoints"`
}

// OTLPHistogramDataPoint is an OTLP histogram data point in JSON.
// Sum, Min, and Max omit omitempty so zero values are preserved.
type OTLPHistogramDataPoint struct {
	StartTimeUnixNano string     `json:"startTimeUnixNano"`
	TimeUnixNano      string     `json:"timeUnixNano"`
	Count             string     `json:"count"`
	Sum               float64    `json:"sum"`
	Min               float64    `json:"min"`
	Max               float64    `json:"max"`
	BucketCounts      []string   `json:"bucketCounts"`
	ExplicitBounds    []float64  `json:"explicitBounds"`
	Attributes        []OTLPAttr `json:"attributes"`
}

// OTLPHistogram is an OTLP histogram metric body.
type OTLPHistogram struct {
	AggregationTemporality int                      `json:"aggregationTemporality"`
	DataPoints             []OTLPHistogramDataPoint `json:"dataPoints"`
}

// OTLPMetric is an OTLP metric in JSON.
type OTLPMetric struct {
	Name      string         `json:"name"`
	Unit      string         `json:"unit,omitempty"`
	Gauge     *OTLPGauge     `json:"gauge,omitempty"`
	Sum       *OTLPSum       `json:"sum,omitempty"`
	Histogram *OTLPHistogram `json:"histogram,omitempty"`
}

func strPtr(s string) *string     { return &s }
func boolPtr(b bool) *bool        { return &b }
func floatPtr(f float64) *float64 { return &f }

// MarshalJSONNoEscape encodes v as compact JSON without HTML-escaping '<', '>', or '&'.
func MarshalJSONNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	out := buf.Bytes()
	if len(out) > 0 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
	}
	return out, nil
}

// Payload wraps signal items with the configured resource and instrumentation scope.
func Payload(signal string, items any, cfg *Config) map[string]any {
	resAttrs := cfg.Resource
	if resAttrs == nil {
		resAttrs = []OTLPAttr{}
	}
	resource := OTLPResource{Attributes: resAttrs}
	scope := OTLPScope{Name: Name}
	switch signal {
	case "traces":
		return map[string]any{
			"resourceSpans": []map[string]any{{
				"resource":   resource,
				"scopeSpans": []map[string]any{{"scope": scope, "spans": items}},
			}},
		}
	case "logs":
		return map[string]any{
			"resourceLogs": []map[string]any{{
				"resource":  resource,
				"scopeLogs": []map[string]any{{"scope": scope, "logRecords": items}},
			}},
		}
	default:
		return map[string]any{
			"resourceMetrics": []map[string]any{{
				"resource":     resource,
				"scopeMetrics": []map[string]any{{"scope": scope, "metrics": items}},
			}},
		}
	}
}

// AnyValue converts an arbitrary attribute value into an OTLPValue, returning
// (value, origBytesBeforeCut, wasCut, keep).
func AnyValue(name string, value any, cleaner *Cleaner) (OTLPValue, int, bool, bool) {
	if value == nil {
		return OTLPValue{}, 0, false, false
	}
	switch v := value.(type) {
	case bool:
		return OTLPValue{BoolValue: boolPtr(v)}, 0, false, true
	case int:
		return OTLPValue{IntValue: strPtr(strconv.FormatInt(int64(v), 10))}, 0, false, true
	case int8:
		return OTLPValue{IntValue: strPtr(strconv.FormatInt(int64(v), 10))}, 0, false, true
	case int16:
		return OTLPValue{IntValue: strPtr(strconv.FormatInt(int64(v), 10))}, 0, false, true
	case int32:
		return OTLPValue{IntValue: strPtr(strconv.FormatInt(int64(v), 10))}, 0, false, true
	case int64:
		return OTLPValue{IntValue: strPtr(strconv.FormatInt(v, 10))}, 0, false, true
	case uint:
		if uint64(v) <= math.MaxInt64 {
			return OTLPValue{IntValue: strPtr(strconv.FormatUint(uint64(v), 10))}, 0, false, true
		}
		return OTLPValue{StringValue: strPtr(strconv.FormatUint(uint64(v), 10))}, 0, false, true
	case uint8:
		return OTLPValue{IntValue: strPtr(strconv.FormatUint(uint64(v), 10))}, 0, false, true
	case uint16:
		return OTLPValue{IntValue: strPtr(strconv.FormatUint(uint64(v), 10))}, 0, false, true
	case uint32:
		return OTLPValue{IntValue: strPtr(strconv.FormatUint(uint64(v), 10))}, 0, false, true
	case uint64:
		if v <= math.MaxInt64 {
			return OTLPValue{IntValue: strPtr(strconv.FormatUint(v, 10))}, 0, false, true
		}
		return OTLPValue{StringValue: strPtr(strconv.FormatUint(v, 10))}, 0, false, true
	case float32:
		f := float64(v)
		if !math.IsNaN(f) && !math.IsInf(f, 0) {
			return OTLPValue{DoubleValue: floatPtr(f)}, 0, false, true
		}
		return OTLPValue{StringValue: strPtr(strconv.FormatFloat(f, 'g', -1, 32))}, 0, false, true
	case float64:
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			return OTLPValue{DoubleValue: floatPtr(v)}, 0, false, true
		}
		return OTLPValue{StringValue: strPtr(strconv.FormatFloat(v, 'g', -1, 64))}, 0, false, true
	case json.Number:
		if isJSONIntLiteral(v) {
			if n, err := strconv.ParseInt(string(v), 10, 64); err == nil {
				return OTLPValue{IntValue: strPtr(strconv.FormatInt(n, 10))}, 0, false, true
			}
			return OTLPValue{StringValue: strPtr(string(v))}, 0, false, true
		}
		if f, err := strconv.ParseFloat(string(v), 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return OTLPValue{DoubleValue: floatPtr(f)}, 0, false, true
		}
		return OTLPValue{StringValue: strPtr(string(v))}, 0, false, true
	case string:
		return cleanStringAttr(name, v, cleaner)
	default:
		raw, err := MarshalJSONNoEscape(v)
		if err != nil {
			return cleanStringAttr(name, fmt.Sprint(v), cleaner)
		}
		return cleanStringAttr(name, string(raw), cleaner)
	}
}

func cleanStringAttr(name, text string, cleaner *Cleaner) (OTLPValue, int, bool, bool) {
	if cleaner.IsSecretName(name) {
		return OTLPValue{StringValue: strPtr(Redacted)}, 0, false, true
	}
	limit := MaxText
	if capVal, ok := Caps[name]; ok {
		limit = capVal
	}
	cleaned, cut, orig := cleaner.Clean(text, limit)
	return OTLPValue{StringValue: strPtr(cleaned)}, orig, cut, true
}

// AttributeList converts a map of attributes into a deterministically key-sorted
// non-nil slice of OTLPAttr and a map of truncated attribute names to their
// original UTF-8 byte lengths before truncation.
func AttributeList(mapping map[string]any, cleaner *Cleaner) ([]OTLPAttr, map[string]int) {
	if len(mapping) == 0 {
		return []OTLPAttr{}, map[string]int{}
	}
	keys := make([]string, 0, len(mapping))
	for k := range mapping {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	attrs := make([]OTLPAttr, 0, len(keys))
	sizes := map[string]int{}
	for _, k := range keys {
		val, orig, cut, ok := AnyValue(k, mapping[k], cleaner)
		if !ok {
			continue
		}
		attrs = append(attrs, OTLPAttr{Key: k, Value: val})
		if cut {
			sizes[k] = orig
		}
	}
	return attrs, sizes
}

func recordAttributes(rec Record, cfg *Config) ([]OTLPAttr, map[string]int) {
	merged := make(map[string]any, len(rec.Attrs)+len(rec.Content))
	for k, v := range rec.Attrs {
		merged[k] = v
	}
	if cfg.CaptureFull && rec.Kind != "metric" {
		for k, v := range rec.Content {
			merged[k] = v
		}
	}
	return AttributeList(merged, cfg.Cleaner)
}

// TruncatedAttributes appends truncated=true, factory.attr.truncated_fields,
// and factory.attr.<name>.original_bytes when any text on the span or log was
// truncated, replacing any pre-existing attributes with those keys.
func TruncatedAttributes(attrs []OTLPAttr, cut bool, sizes map[string]int) []OTLPAttr {
	if attrs == nil {
		attrs = []OTLPAttr{}
	}
	if !cut && len(sizes) == 0 {
		return attrs
	}
	report := []OTLPAttr{
		{Key: "truncated", Value: OTLPValue{BoolValue: boolPtr(true)}},
	}
	if len(sizes) > 0 {
		names := make([]string, 0, len(sizes))
		for k := range sizes {
			names = append(names, k)
		}
		sort.Strings(names)

		vals := make([]OTLPValue, len(names))
		for i, n := range names {
			vals[i] = OTLPValue{StringValue: strPtr(n)}
		}
		report = append(report, OTLPAttr{
			Key:   "factory.attr.truncated_fields",
			Value: OTLPValue{ArrayValue: &OTLPArrayValue{Values: vals}},
		})
		for _, n := range names {
			report = append(report, OTLPAttr{
				Key:   fmt.Sprintf("factory.attr.%s.original_bytes", n),
				Value: OTLPValue{IntValue: strPtr(strconv.Itoa(sizes[n]))},
			})
		}
	}

	drop := make(map[string]bool, len(report))
	for _, a := range report {
		drop[a.Key] = true
	}
	out := make([]OTLPAttr, 0, len(attrs)+len(report))
	for _, a := range attrs {
		if !drop[a.Key] {
			out = append(out, a)
		}
	}
	return append(out, report...)
}

// PlaceSpoolSpan sets factory.scope on a spool span record and defaults its
// ParentSpanID to the deterministic root span when the record omitted parent_span_id.
func PlaceSpoolSpan(rec *Record, roundID string) {
	attrs := make(map[string]any, len(rec.Attrs)+1)
	for k, v := range rec.Attrs {
		attrs[k] = v
	}
	if rec.Item != "" {
		attrs["factory.scope"] = "item"
	} else {
		attrs["factory.scope"] = "round"
	}
	rec.Attrs = attrs
	if !rec.NamesParent {
		if rec.Item != "" {
			rec.ParentSpanID = ItemSpanID(roundID, rec.Item)
		} else {
			rec.ParentSpanID = RoundSpanID(roundID)
		}
	}
}

// ToSpan converts a span Record into an OTLPSpan.
func ToSpan(rec Record, offset int64, generation int, cfg *Config) OTLPSpan {
	attrs, sizes := recordAttributes(rec, cfg)
	name, cut, _ := cfg.Cleaner.Clean(rec.Name, MaxText)
	spanID := rec.SpanID
	if spanID == "" {
		spanID = DerivedSpanID(SourceEvents, generation, offset)
	}
	var status OTLPStatus
	switch rec.Status {
	case "ok":
		status = OTLPStatus{Code: 1}
	case "error":
		status = OTLPStatus{Code: 2}
		if rec.StatusMessage != "" {
			msg, msgCut, _ := cfg.Cleaner.Clean(rec.StatusMessage, MaxText)
			status.Message = msg
			cut = cut || msgCut
		}
	}

	var links []OTLPLink
	for _, l := range rec.Links {
		if ValidHex32(l.TraceID) && ValidHex16(l.SpanID) {
			links = append(links, OTLPLink{TraceID: l.TraceID, SpanID: l.SpanID})
		}
	}

	return OTLPSpan{
		TraceID:           TraceID(cfg.RoundID, rec.Item),
		SpanID:            spanID,
		ParentSpanID:      rec.ParentSpanID,
		Name:              name,
		Kind:              1,
		StartTimeUnixNano: strconv.FormatUint(rec.StartNano, 10),
		EndTimeUnixNano:   strconv.FormatUint(rec.EndNano, 10),
		Status:            status,
		Attributes:        TruncatedAttributes(attrs, cut, sizes),
		Links:             links,
	}
}

// ToLog converts a log Record into an OTLPLogRecord.
func ToLog(rec Record, cfg *Config) OTLPLogRecord {
	attrs, sizes := recordAttributes(rec, cfg)
	body, bodyCut, _ := cfg.Cleaner.Clean(rec.Body, MaxText)
	sev := rec.Severity
	if sev == "" {
		sev = "INFO"
	} else if sev == "WARNING" {
		sev = "WARN"
	}
	ts := strconv.FormatUint(rec.TimeNano, 10)
	return OTLPLogRecord{
		TimeUnixNano:         ts,
		ObservedTimeUnixNano: ts,
		SeverityText:         sev,
		SeverityNumber:       SeverityNumber(sev),
		Body:                 OTLPValue{StringValue: strPtr(body)},
		Attributes:           TruncatedAttributes(attrs, bodyCut, sizes),
		TraceID:              TraceID(cfg.RoundID, rec.Item),
		SpanID:               rec.SpanID,
	}
}

// ToMetric converts a metric Record into a single-point OTLP gauge metric.
func ToMetric(rec Record, cfg *Config) OTLPMetric {
	attrs, _ := recordAttributes(rec, cfg)
	point := OTLPNumberDataPoint{
		TimeUnixNano: strconv.FormatUint(rec.TimeNano, 10),
		Attributes:   attrs,
	}
	if isJSONIntLiteral(rec.Value) {
		if n, err := strconv.ParseInt(string(rec.Value), 10, 64); err == nil {
			point.AsInt = strPtr(strconv.FormatInt(n, 10))
		} else {
			f, _ := rec.Value.Float64()
			point.AsDouble = floatPtr(f)
		}
	} else {
		f, _ := rec.Value.Float64()
		point.AsDouble = floatPtr(f)
	}
	name, _, _ := cfg.Cleaner.Clean(rec.Name, MaxText)
	unit := ""
	if rec.Unit != "" {
		unit, _, _ = cfg.Cleaner.Clean(rec.Unit, MaxText)
	}
	return OTLPMetric{
		Name:  name,
		Unit:  unit,
		Gauge: &OTLPGauge{DataPoints: []OTLPNumberDataPoint{point}},
	}
}

// PostRecords splits span records into chunks respecting BatchRecords and
// BatchBytes (UTF-8 content weight) and posts each chunk to /v1/traces.
// It returns "" when every chunk succeeds, or the first error detail.
func PostRecords(ctx context.Context, cfg *Config, records []Record, generation int) string {
	var chunks [][]OTLPSpan
	size := 0
	for _, rec := range records {
		weight := 0
		for _, v := range rec.Content {
			if s, ok := v.(string); ok {
				n := len(s)
				if n > MaxText {
					n = MaxText
				}
				weight += n
			}
		}
		if len(chunks) == 0 || len(chunks[len(chunks)-1]) >= BatchRecords || size+weight > BatchBytes {
			chunks = append(chunks, []OTLPSpan{})
			size = 0
		}
		chunks[len(chunks)-1] = append(chunks[len(chunks)-1], ToSpan(rec, 0, generation, cfg))
		size += weight
	}
	for _, spans := range chunks {
		if detail := Post(ctx, "traces", Payload("traces", spans, cfg), cfg); detail != "" {
			return detail
		}
	}
	return ""
}

type attrGroup struct {
	attrs []OTLPAttr
	obs   []Observation
}

func byAttributes(observations []Observation) []attrGroup {
	groups := map[string]*attrGroup{}
	for _, o := range observations {
		attrs := o.Attrs
		if attrs == nil {
			attrs = []OTLPAttr{}
		}
		raw, _ := MarshalJSONNoEscape(attrs)
		key := string(raw)
		g, exists := groups[key]
		if !exists {
			g = &attrGroup{attrs: attrs}
			groups[key] = g
		}
		g.obs = append(g.obs, o)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]attrGroup, 0, len(keys))
	for _, k := range keys {
		out = append(out, *groups[k])
	}
	return out
}

func pointTimes(series map[string]uint64, name string, attrs []OTLPAttr, group []Observation) (startNano, endNano uint64) {
	attrMap := make(map[string]OTLPValue, len(attrs))
	for _, a := range attrs {
		attrMap[a.Key] = a.Value
	}
	raw, _ := MarshalJSONNoEscape(attrMap)
	key := name + " " + string(raw)

	if prev, ok := series[key]; ok {
		startNano = prev
	} else {
		startNano = group[0].StartNano
		for _, o := range group[1:] {
			if o.StartNano < startNano {
				startNano = o.StartNano
			}
		}
	}
	maxEnd := group[0].EndNano
	for _, o := range group[1:] {
		if o.EndNano > maxEnd {
			maxEnd = o.EndNano
		}
	}
	endNano = maxEnd
	if endNano < startNano+1_000_000 {
		endNano = startNano + 1_000_000
	}
	if series != nil {
		series[key] = endNano
	}
	return startNano, endNano
}

// HistogramMetric aggregates observations into a delta OTLP histogram metric
// (aggregationTemporality=1), updating series with each point's end timestamp.
// It returns nil when observations is empty.
func HistogramMetric(name, unit string, bounds []float64, observations []Observation, series map[string]uint64) *OTLPMetric {
	if len(observations) == 0 {
		return nil
	}
	groups := byAttributes(observations)
	points := make([]OTLPHistogramDataPoint, 0, len(groups))
	for _, g := range groups {
		counts := make([]int, len(bounds)+1)
		sum := 0.0
		minVal := g.obs[0].Value
		maxVal := g.obs[0].Value
		for _, o := range g.obs {
			idx := sort.SearchFloat64s(bounds, o.Value)
			counts[idx]++
			sum += o.Value
			if o.Value < minVal {
				minVal = o.Value
			}
			if o.Value > maxVal {
				maxVal = o.Value
			}
		}
		bucketCounts := make([]string, len(counts))
		for i, c := range counts {
			bucketCounts[i] = strconv.Itoa(c)
		}
		explicitBounds := make([]float64, len(bounds))
		copy(explicitBounds, bounds)
		startNano, endNano := pointTimes(series, name, g.attrs, g.obs)
		points = append(points, OTLPHistogramDataPoint{
			StartTimeUnixNano: strconv.FormatUint(startNano, 10),
			TimeUnixNano:      strconv.FormatUint(endNano, 10),
			Count:             strconv.Itoa(len(g.obs)),
			Sum:               sum,
			Min:               minVal,
			Max:               maxVal,
			BucketCounts:      bucketCounts,
			ExplicitBounds:    explicitBounds,
			Attributes:        g.attrs,
		})
	}
	return &OTLPMetric{
		Name: name,
		Unit: unit,
		Histogram: &OTLPHistogram{
			AggregationTemporality: 1,
			DataPoints:             points,
		},
	}
}

// SumMetric aggregates observations into a monotonic delta OTLP sum metric
// (aggregationTemporality=1, isMonotonic=true), updating series with each
// point's end timestamp. valueKey is "asInt" (default) or "asDouble".
func SumMetric(name, unit string, observations []Observation, series map[string]uint64, valueKey string) *OTLPMetric {
	if len(observations) == 0 {
		return nil
	}
	if valueKey == "" {
		valueKey = "asInt"
	}
	groups := byAttributes(observations)
	points := make([]OTLPNumberDataPoint, 0, len(groups))
	for _, g := range groups {
		startNano, endNano := pointTimes(series, name, g.attrs, g.obs)
		pt := OTLPNumberDataPoint{
			StartTimeUnixNano: strconv.FormatUint(startNano, 10),
			TimeUnixNano:      strconv.FormatUint(endNano, 10),
			Attributes:        g.attrs,
		}
		if valueKey == "asInt" {
			var total int64
			for _, o := range g.obs {
				if o.IntValue != 0 {
					total += o.IntValue
				} else {
					total += int64(o.Value)
				}
			}
			pt.AsInt = strPtr(strconv.FormatInt(total, 10))
		} else {
			total := 0.0
			for _, o := range g.obs {
				total += o.Value
			}
			pt.AsDouble = floatPtr(total)
		}
		points = append(points, pt)
	}
	return &OTLPMetric{
		Name: name,
		Unit: unit,
		Sum: &OTLPSum{
			AggregationTemporality: 1,
			IsMonotonic:            true,
			DataPoints:             points,
		},
	}
}

func amountInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		if n < 0 {
			return 0, true
		}
		return int64(n), true
	case int64:
		if n < 0 {
			return 0, true
		}
		return n, true
	case uint64:
		if n > math.MaxInt64 {
			return 0, false
		}
		return int64(n), true
	case json.Number:
		if !isJSONIntLiteral(n) {
			return 0, false
		}
		parsed, err := strconv.ParseInt(string(n), 10, 64)
		if err != nil {
			return 0, false
		}
		if parsed < 0 {
			return 0, true
		}
		return parsed, true
	default:
		return 0, false
	}
}

func amountFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		if n < 0 {
			return 0, true
		}
		return float64(n), true
	case int64:
		if n < 0 {
			return 0, true
		}
		return float64(n), true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		if n < 0 {
			return 0, true
		}
		return n, true
	case json.Number:
		f, err := n.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		if f < 0 {
			return 0, true
		}
		return f, true
	default:
		return 0, false
	}
}

func pointAttributes(rec Record, cfg *Config, names []string) []OTLPAttr {
	values := make(map[string]any, len(names)+2)
	for _, name := range names {
		if v, ok := rec.Attrs[name]; ok && v != nil && v != "" {
			values[name] = v
		}
	}
	if rec.Item != "" {
		values["factory.item.id"] = rec.Item
	}
	if v, ok := rec.Attrs["agent.name"]; ok && v != nil && v != "" {
		values["agent.name"] = v
	}
	attrs, _ := AttributeList(values, cfg.Cleaner)
	return attrs
}

// DerivedMetrics computes delta lock histograms (from lock.run spans) and
// monotonic delta code counters (from factory.git.commit logs) for a batch.
func DerivedMetrics(records []Record, cfg *Config, series map[string]uint64) []OTLPMetric {
	var waitObs, heldObs []Observation
	var addObs, delObs, filesObs []Observation

	for _, rec := range records {
		if rec.Kind == "span" && rec.Name == "lock.run" {
			attrs := pointAttributes(rec, cfg, []string{"lock.resource", "lock.outcome"})
			if ms, ok := amountInt(rec.Attrs["wait_ms"]); ok {
				waitObs = append(waitObs, Observation{
					Attrs:     attrs,
					StartNano: rec.StartNano,
					EndNano:   rec.EndNano,
					Value:     float64(ms) / 1000.0,
				})
			}
			if ms, ok := amountInt(rec.Attrs["hold_ms"]); ok {
				heldObs = append(heldObs, Observation{
					Attrs:     attrs,
					StartNano: rec.StartNano,
					EndNano:   rec.EndNano,
					Value:     float64(ms) / 1000.0,
				})
			}
		} else if rec.Kind == "log" && rec.Attrs["event.name"] == "factory.git.commit" {
			attrs := pointAttributes(rec, cfg, nil)
			if n, ok := amountInt(rec.Attrs["factory.git.lines_added"]); ok {
				addObs = append(addObs, Observation{
					Attrs:     attrs,
					StartNano: rec.TimeNano,
					EndNano:   rec.TimeNano,
					Value:     float64(n),
					IntValue:  n,
				})
			}
			if n, ok := amountInt(rec.Attrs["factory.git.lines_deleted"]); ok {
				delObs = append(delObs, Observation{
					Attrs:     attrs,
					StartNano: rec.TimeNano,
					EndNano:   rec.TimeNano,
					Value:     float64(n),
					IntValue:  n,
				})
			}
			if n, ok := amountInt(rec.Attrs["factory.git.files_changed"]); ok {
				filesObs = append(filesObs, Observation{
					Attrs:     attrs,
					StartNano: rec.TimeNano,
					EndNano:   rec.TimeNano,
					Value:     float64(n),
					IntValue:  n,
				})
			}
		}
	}

	var metrics []OTLPMetric
	for _, m := range []*OTLPMetric{
		HistogramMetric("factory.lock.wait.duration", "s", LockBounds, waitObs, series),
		HistogramMetric("factory.lock.held.duration", "s", LockBounds, heldObs, series),
		SumMetric("factory.code.lines_added", "{line}", addObs, series, "asInt"),
		SumMetric("factory.code.lines_deleted", "{line}", delObs, series, "asInt"),
		SumMetric("factory.code.files_changed", "{file}", filesObs, series, "asInt"),
	} {
		if m != nil {
			metrics = append(metrics, *m)
		}
	}
	return metrics
}

// CostRecord builds the synthetic cost-state Record used by ResponseMetrics to
// record the delta cost of an ended Claude Code session.
func CostRecord(agent, item string, whenNano uint64, amount float64) Record {
	return Record{
		Kind:      "span",
		Name:      "cost-state",
		Item:      item,
		StartNano: whenNano,
		EndNano:   whenNano,
		Attrs: map[string]any{
			"gen_ai.provider.name":       "anthropic",
			"agent.name":                 agent,
			"factory.cost.estimated_usd": amount,
		},
	}
}

// MixedCostRecord builds the synthetic cost-state Record for an ended Claude Code
// session whose responses spanned two or more attribution targets. It omits
// factory.item.id and sets factory.cost.attribution = "mixed".
func MixedCostRecord(agent string, whenNano uint64, amount float64) Record {
	attrs := map[string]any{
		"gen_ai.provider.name":       "anthropic",
		"factory.cost.attribution":   "mixed",
		"factory.cost.estimated_usd": amount,
	}
	if agent != "" {
		attrs["agent.name"] = agent
	}
	return Record{
		Kind:      "span",
		Name:      "cost-state",
		Item:      "",
		StartNano: whenNano,
		EndNano:   whenNano,
		Attrs:     attrs,
	}
}

var tokenTypes = []struct {
	kind  string
	field string
}{
	{"input", "gen_ai.usage.input_tokens"},
	{"output", "gen_ai.usage.output_tokens"},
	{"cache_read", "gen_ai.usage.cache_read.input_tokens"},
	{"cache_creation", "gen_ai.usage.cache_creation.input_tokens"},
}

// ResponseMetrics derives gen_ai.client.token.usage, gen_ai.client.operation.duration,
// and factory.cost.usd from gen_ai.chat session records and an optional CostRecord.
// gen_ai.token.type is appended uncleaned after AttributeList so secret-name redaction
// never collapses the four token types into one series.
func ResponseMetrics(records []Record, cost *Record, cfg *Config, series map[string]uint64) []OTLPMetric {
	var tokens, durations, costs []Observation

	for _, rec := range records {
		if rec.Name != "gen_ai.chat" {
			continue
		}
		attrs := pointAttributes(rec, cfg, []string{
			"gen_ai.operation.name",
			"gen_ai.provider.name",
			"gen_ai.request.model",
		})
		for _, tt := range tokenTypes {
			if amt, ok := amountInt(rec.Attrs[tt.field]); ok {
				typed := make([]OTLPAttr, len(attrs)+1)
				copy(typed, attrs)
				typed[len(attrs)] = OTLPAttr{
					Key:   "gen_ai.token.type",
					Value: OTLPValue{StringValue: strPtr(tt.kind)},
				}
				tokens = append(tokens, Observation{
					Attrs:     typed,
					StartNano: rec.StartNano,
					EndNano:   rec.EndNano,
					Value:     float64(amt),
					IntValue:  amt,
				})
			}
		}
		dur := 0.0
		if rec.EndNano > rec.StartNano {
			dur = float64(rec.EndNano-rec.StartNano) / 1e9
		}
		durations = append(durations, Observation{
			Attrs:     attrs,
			StartNano: rec.StartNano,
			EndNano:   rec.EndNano,
			Value:     dur,
		})
	}

	costRecs := make([]Record, 0, len(records)+1)
	for _, rec := range records {
		if rec.Name == "gen_ai.chat" {
			costRecs = append(costRecs, rec)
		}
	}
	if cost != nil {
		costRecs = append(costRecs, *cost)
	}
	for _, rec := range costRecs {
		if amt, ok := amountFloat(rec.Attrs["factory.cost.estimated_usd"]); ok {
			attrs := pointAttributes(rec, cfg, []string{
				"gen_ai.provider.name",
				"gen_ai.request.model",
				"factory.cost.attribution",
			})
			costs = append(costs, Observation{
				Attrs:     attrs,
				StartNano: rec.StartNano,
				EndNano:   rec.EndNano,
				Value:     amt,
			})
		}
	}

	var metrics []OTLPMetric
	for _, m := range []*OTLPMetric{
		HistogramMetric("gen_ai.client.token.usage", "{token}", TokenBounds, tokens, series),
		HistogramMetric("gen_ai.client.operation.duration", "s", DurationBounds, durations, series),
		SumMetric("factory.cost.usd", "{USD}", costs, series, "asDouble"),
	} {
		if m != nil {
			metrics = append(metrics, *m)
		}
	}
	return metrics
}
