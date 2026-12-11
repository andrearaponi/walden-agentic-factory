package telemetry_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func testConfigForCollector(t *testing.T, col *telemetrytest.Collector, extraEnv map[string]string) *telemetry.Config {
	t.Helper()
	t.Setenv("NO_PROXY", "127.0.0.1")
	env := map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
	}
	for k, v := range extraEnv {
		env[k] = v
	}
	dir := t.TempDir()
	opts := telemetry.Options{LookupEnv: makeEnvLookup(env)}
	return telemetry.NewConfig(dir, telemetry.ReadSettings(dir, opts), opts)
}

func TestTelemetry_R2_AC1_TracesPostAndSchema(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	cfg := testConfigForCollector(t, col, nil)

	raw := `{"v":1,"kind":"span","name":"work.step","item":"A","start":1764843000,"end":1764843005}`
	rec, ok := telemetry.ParseLine([]byte(raw))
	if !ok {
		t.Fatal("ParseLine failed for valid span")
	}
	span := telemetry.ToSpan(*rec, 0, 0, cfg)
	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []telemetry.OTLPSpan{span}, cfg), cfg); detail != "" {
		t.Fatalf("Post traces failed: %s", detail)
	}

	reqs := col.Requests()
	if len(reqs) != 1 {
		t.Fatalf("got %d requests, want 1", len(reqs))
	}
	if reqs[0].Method != "POST" || reqs[0].Path != "/v1/traces" {
		t.Fatalf("got %s %s, want POST /v1/traces", reqs[0].Method, reqs[0].Path)
	}
	if ct := reqs[0].Headers.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if reqs[0].Body["resourceSpans"] == nil {
		t.Fatalf("missing resourceSpans: %v", reqs[0].Body)
	}
	spans := col.Spans()
	if len(spans) != 1 || spans[0]["name"] != "work.step" {
		t.Fatalf("spans = %v, want single work.step span", spans)
	}
}

func TestTelemetry_R2_AC2_LogsPostAndSchema(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	cfg := testConfigForCollector(t, col, nil)

	raw := `{"v":1,"kind":"log","item":"A","time":1764843000,"severity":"INFO","body":"hello"}`
	rec, ok := telemetry.ParseLine([]byte(raw))
	if !ok {
		t.Fatal("ParseLine failed for valid log")
	}
	logRec := telemetry.ToLog(*rec, cfg)
	if detail := telemetry.Post(context.Background(), "logs", telemetry.Payload("logs", []telemetry.OTLPLogRecord{logRec}, cfg), cfg); detail != "" {
		t.Fatalf("Post logs failed: %s", detail)
	}

	reqs := col.Requests()
	if len(reqs) != 1 || reqs[0].Method != "POST" || reqs[0].Path != "/v1/logs" {
		t.Fatalf("got %v, want 1 POST /v1/logs", reqs)
	}
	if reqs[0].Body["resourceLogs"] == nil {
		t.Fatalf("missing resourceLogs: %v", reqs[0].Body)
	}
	logs := col.Logs()
	if len(logs) != 1 {
		t.Fatalf("got %d logs, want 1", len(logs))
	}
	bodyObj := logs[0]["body"].(map[string]any)
	if bodyObj["stringValue"] != "hello" {
		t.Fatalf("body = %v, want hello", bodyObj)
	}
}

func TestTelemetry_R2_AC3_MetricsPostAndSchema(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	cfg := testConfigForCollector(t, col, nil)

	raw := `{"v":1,"kind":"metric","name":"factory.items","time":1764843000,"value":3,"unit":"{item}"}`
	rec, ok := telemetry.ParseLine([]byte(raw))
	if !ok {
		t.Fatal("ParseLine failed for valid metric")
	}
	m := telemetry.ToMetric(*rec, cfg)
	if detail := telemetry.Post(context.Background(), "metrics", telemetry.Payload("metrics", []telemetry.OTLPMetric{m}, cfg), cfg); detail != "" {
		t.Fatalf("Post metrics failed: %s", detail)
	}

	reqs := col.Requests()
	if len(reqs) != 1 || reqs[0].Method != "POST" || reqs[0].Path != "/v1/metrics" {
		t.Fatalf("got %v, want 1 POST /v1/metrics", reqs)
	}
	if reqs[0].Body["resourceMetrics"] == nil {
		t.Fatalf("missing resourceMetrics: %v", reqs[0].Body)
	}
	metrics := col.Metrics()
	if len(metrics) != 1 || metrics[0]["name"] != "factory.items" {
		t.Fatalf("metrics = %v, want factory.items", metrics)
	}
}

func TestTelemetry_R3_AC8_ValidSpanAndParentIDs(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	cfg := testConfigForCollector(t, col, nil)

	validRaw := `{"kind":"span","name":"with-ids","start":100,"end":101,"span_id":"0123456789abcdef","parent_span_id":"fedcba9876543210"}`
	badParentRaw := `{"kind":"span","name":"bad-parent","start":100,"end":101,"span_id":"1111111111111111","parent_span_id":"xyz"}`

	r1, ok1 := telemetry.ParseLine([]byte(validRaw))
	r2, ok2 := telemetry.ParseLine([]byte(badParentRaw))
	if !ok1 || !ok2 {
		t.Fatalf("ParseLine failed: ok1=%v ok2=%v", ok1, ok2)
	}
	if !r2.NamesParent {
		t.Fatal("bad parent_span_id should set NamesParent=true so PlaceSpoolSpan does not inject root")
	}
	telemetry.PlaceSpoolSpan(r2, cfg.RoundID)

	spans := []telemetry.OTLPSpan{
		telemetry.ToSpan(*r1, 0, 0, cfg),
		telemetry.ToSpan(*r2, 10, 0, cfg),
	}
	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", spans, cfg), cfg); detail != "" {
		t.Fatal(detail)
	}

	got := col.Spans()
	if len(got) != 2 {
		t.Fatalf("got %d spans, want 2", len(got))
	}
	if got[0]["spanId"] != "0123456789abcdef" || got[0]["parentSpanId"] != "fedcba9876543210" {
		t.Fatalf("span[0] ids = (%v, %v), want exact provided IDs", got[0]["spanId"], got[0]["parentSpanId"])
	}
	if got[1]["spanId"] != "1111111111111111" {
		t.Fatalf("span[1] spanId = %v, want 1111111111111111", got[1]["spanId"])
	}
	if _, hasParent := got[1]["parentSpanId"]; hasParent {
		t.Fatalf("span[1] unexpectedly has parentSpanId = %v", got[1]["parentSpanId"])
	}
}

func TestTelemetry_R3_AC10_SpanLinksFiltered(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	cfg := testConfigForCollector(t, col, nil)

	validTrace := "0123456789abcdef0123456789abcdef"
	validSpan := "0123456789abcdef"
	raw := `{"kind":"span","name":"linked","start":100,"end":101,"links":[` +
		`{"trace_id":"` + validTrace + `","span_id":"` + validSpan + `"},` +
		`{"trace_id":"00000000000000000000000000000000","span_id":"` + validSpan + `"},` +
		`{"trace_id":"short","span_id":"` + validSpan + `"},` +
		`"not-an-object"]}`

	rec, ok := telemetry.ParseLine([]byte(raw))
	if !ok {
		t.Fatal("ParseLine failed")
	}
	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []telemetry.OTLPSpan{telemetry.ToSpan(*rec, 0, 0, cfg)}, cfg), cfg); detail != "" {
		t.Fatal(detail)
	}

	got := col.Spans()[0]
	links, ok := got["links"].([]any)
	if !ok || len(links) != 1 {
		t.Fatalf("links = %#v, want 1 valid link", got["links"])
	}
	link := links[0].(map[string]any)
	if link["traceId"] != validTrace || link["spanId"] != validSpan {
		t.Fatalf("link = %#v, want (%s, %s)", link, validTrace, validSpan)
	}
}

func TestTelemetry_R5_AC2_SpanFieldsAndNanosecondPrecision(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	cfg := testConfigForCollector(t, col, nil)

	// Invalid UTF-8 and trailing JSON must be rejected by ParseLine.
	if _, ok := telemetry.ParseLine([]byte("{\"kind\":\"span\",\"name\":\"\xff\",\"start\":1,\"end\":2}")); ok {
		t.Fatal("ParseLine accepted invalid UTF-8")
	}
	if _, ok := telemetry.ParseLine([]byte(`{"kind":"span","name":"a","start":1,"end":2} {"extra":1}`)); ok {
		t.Fatal("ParseLine accepted trailing JSON token")
	}

	errRaw := `{"v":1,"kind":"span","name":"build","start":1764843000.123456789,"end":1764843001.987654321,"status":"error","status_message":"boom","attrs":{"n":42}}`
	okRaw := `{"v":1,"kind":"span","name":"okstep","start":10,"end":11,"status":"ok"}`
	unsetRaw := `{"v":1,"kind":"span","name":"plain","start":10,"end":11}`

	rErr, ok1 := telemetry.ParseLine([]byte(errRaw))
	rOK, ok2 := telemetry.ParseLine([]byte(okRaw))
	rPlain, ok3 := telemetry.ParseLine([]byte(unsetRaw))
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("ParseLine failed: %v %v %v", ok1, ok2, ok3)
	}

	spans := []telemetry.OTLPSpan{
		telemetry.ToSpan(*rErr, 0, 0, cfg),
		telemetry.ToSpan(*rOK, 1, 0, cfg),
		telemetry.ToSpan(*rPlain, 2, 0, cfg),
	}
	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", spans, cfg), cfg); detail != "" {
		t.Fatal(detail)
	}

	got := col.Spans()
	if got[0]["name"] != "build" {
		t.Fatalf("name = %v, want build", got[0]["name"])
	}
	if got[0]["startTimeUnixNano"] != "1764843000123456789" {
		t.Fatalf("startTimeUnixNano = %v, want 1764843000123456789", got[0]["startTimeUnixNano"])
	}
	if got[0]["endTimeUnixNano"] != "1764843001987654321" {
		t.Fatalf("endTimeUnixNano = %v, want 1764843001987654321", got[0]["endTimeUnixNano"])
	}
	stErr := got[0]["status"].(map[string]any)
	if stErr["code"].(json.Number).String() != "2" || stErr["message"] != "boom" {
		t.Fatalf("error status = %#v, want code=2 message=boom", stErr)
	}
	stOK := got[1]["status"].(map[string]any)
	if stOK["code"].(json.Number).String() != "1" {
		t.Fatalf("ok status = %#v, want code=1", stOK)
	}
	// Unset status must be present as {} (not omitted) and attributes must be [] (not null).
	stPlain, hasStatus := got[2]["status"].(map[string]any)
	if !hasStatus || len(stPlain) != 0 {
		t.Fatalf("unset status = %#v, want empty object {}", got[2]["status"])
	}
	attrsPlain, hasAttrs := got[2]["attributes"].([]any)
	if !hasAttrs || len(attrsPlain) != 0 {
		t.Fatalf("empty attributes = %#v, want []", got[2]["attributes"])
	}
}

func TestTelemetry_R5_AC3_LogFieldsAndSeverities(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	cfg := testConfigForCollector(t, col, nil)

	lines := []string{
		`{"kind":"log","item":"A","time":1764843000.5,"severity":"WARN","body":"watch out","attrs":{"k":"v"}}`,
		`{"kind":"log","item":"A","time":1764843001,"severity":"WARNING","body":"alias warn"}`,
		`{"kind":"log","time":1764843002,"body":"default info"}`,
	}
	var out []telemetry.OTLPLogRecord
	for _, line := range lines {
		rec, ok := telemetry.ParseLine([]byte(line))
		if !ok {
			t.Fatalf("ParseLine failed on %s", line)
		}
		out = append(out, telemetry.ToLog(*rec, cfg))
	}
	if detail := telemetry.Post(context.Background(), "logs", telemetry.Payload("logs", out, cfg), cfg); detail != "" {
		t.Fatal(detail)
	}

	logs := col.Logs()
	if len(logs) != 3 {
		t.Fatalf("got %d logs, want 3", len(logs))
	}
	wantTraceA := independentSHA("trace\x00"+cfg.RoundID+"\x00A", 32)
	wantTraceRound := independentSHA("trace\x00"+cfg.RoundID, 32)

	if logs[0]["timeUnixNano"] != "1764843000500000000" ||
		logs[0]["observedTimeUnixNano"] != "1764843000500000000" ||
		logs[0]["severityText"] != "WARN" ||
		logs[0]["severityNumber"].(json.Number).String() != "13" ||
		logs[0]["traceId"] != wantTraceA {
		t.Fatalf("log[0] = %#v", logs[0])
	}
	if logs[1]["severityText"] != "WARN" || logs[1]["severityNumber"].(json.Number).String() != "13" || logs[1]["traceId"] != wantTraceA {
		t.Fatalf("log[1] WARNING alias = %#v", logs[1])
	}
	if logs[2]["severityText"] != "INFO" || logs[2]["severityNumber"].(json.Number).String() != "9" || logs[2]["traceId"] != wantTraceRound {
		t.Fatalf("log[2] default INFO = %#v", logs[2])
	}
}

func TestTelemetry_R5_AC4_MetricGaugeIntAndDouble(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	cfg := testConfigForCollector(t, col, nil)

	lines := []string{
		`{"kind":"metric","name":"factory.items","time":1764843000,"value":3,"unit":"{item}","attrs":{"state":"open"}}`,
		`{"kind":"metric","name":"factory.ratio","time":1764843001,"value":0.0,"unit":"1"}`,
		`{"kind":"metric","name":"factory.temp","time":1764843002,"value":1.5}`,
	}
	var out []telemetry.OTLPMetric
	for _, line := range lines {
		rec, ok := telemetry.ParseLine([]byte(line))
		if !ok {
			t.Fatalf("ParseLine failed on %s", line)
		}
		out = append(out, telemetry.ToMetric(*rec, cfg))
	}
	if detail := telemetry.Post(context.Background(), "metrics", telemetry.Payload("metrics", out, cfg), cfg); detail != "" {
		t.Fatal(detail)
	}

	metrics := col.Metrics()
	if len(metrics) != 3 {
		t.Fatalf("got %d metrics, want 3", len(metrics))
	}
	// Gauge 0: int 3
	dp0 := metrics[0]["gauge"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
	if metrics[0]["unit"] != "{item}" || dp0["asInt"] != "3" || dp0["timeUnixNano"] != "1764843000000000000" {
		t.Fatalf("metric[0] = %#v", metrics[0])
	}
	if telemetrytest.AttrMap(dp0["attributes"])["state"]["stringValue"] != "open" {
		t.Fatalf("metric[0] attrs = %#v", dp0["attributes"])
	}
	// Gauge 1: double 0.0 must NOT be dropped by omitempty
	dp1 := metrics[1]["gauge"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
	if v, ok := dp1["asDouble"]; !ok || v.(json.Number).String() != "0" {
		t.Fatalf("metric[1] asDouble = %#v (ok=%v), want 0", v, ok)
	}
	// Gauge 2: double 1.5
	dp2 := metrics[2]["gauge"].(map[string]any)["dataPoints"].([]any)[0].(map[string]any)
	if dp2["asDouble"].(json.Number).String() != "1.5" {
		t.Fatalf("metric[2] asDouble = %#v, want 1.5", dp2["asDouble"])
	}
}

func TestTelemetry_R5_AC5_AttributeTypesAndZeroValues(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	cfg := testConfigForCollector(t, col, nil)

	raw := `{"kind":"span","name":"typed","start":10,"end":11,"attrs":{` +
		`"s":"hello <factory>",` +
		`"s_empty":"",` +
		`"i":42,` +
		`"i_zero":0,` +
		`"i_huge":99999999999999999999,` +
		`"f":3.5,` +
		`"f_zero":0.0,` +
		`"b_true":true,` +
		`"b_false":false,` +
		`"n":null,` +
		`"arr":[1,2]}}`

	rec, ok := telemetry.ParseLine([]byte(raw))
	if !ok {
		t.Fatal("ParseLine failed")
	}
	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []telemetry.OTLPSpan{telemetry.ToSpan(*rec, 0, 0, cfg)}, cfg), cfg); detail != "" {
		t.Fatal(detail)
	}

	// Ensure HTML characters like <factory> were not escaped to \u003c on the wire.
	rawWire := string(col.Requests()[0].RawBody)
	if strings.Contains(rawWire, `\u003c`) {
		t.Fatalf("wire JSON HTML-escaped '<': %s", rawWire)
	}

	attrs := telemetrytest.AttrMap(col.Spans()[0]["attributes"])
	if attrs["s"]["stringValue"] != "hello <factory>" {
		t.Fatalf("s = %#v", attrs["s"])
	}
	if v, ok := attrs["s_empty"]["stringValue"]; !ok || v != "" {
		t.Fatalf("s_empty = %#v, want empty stringValue preserved", attrs["s_empty"])
	}
	if attrs["i"]["intValue"] != "42" {
		t.Fatalf("i = %#v, want intValue \"42\"", attrs["i"])
	}
	if attrs["i_zero"]["intValue"] != "0" {
		t.Fatalf("i_zero = %#v, want intValue \"0\"", attrs["i_zero"])
	}
	if attrs["i_huge"]["stringValue"] != "99999999999999999999" {
		t.Fatalf("i_huge = %#v, want stringValue overflow", attrs["i_huge"])
	}
	if attrs["f"]["doubleValue"].(json.Number).String() != "3.5" {
		t.Fatalf("f = %#v, want doubleValue 3.5", attrs["f"])
	}
	if v, ok := attrs["f_zero"]["doubleValue"]; !ok || v.(json.Number).String() != "0" {
		t.Fatalf("f_zero = %#v, want doubleValue 0 preserved", attrs["f_zero"])
	}
	if attrs["b_true"]["boolValue"] != true {
		t.Fatalf("b_true = %#v, want true", attrs["b_true"])
	}
	if v, ok := attrs["b_false"]["boolValue"]; !ok || v != false {
		t.Fatalf("b_false = %#v, want boolValue false preserved", attrs["b_false"])
	}
	if _, exists := attrs["n"]; exists {
		t.Fatalf("null attribute should be dropped, got %#v", attrs["n"])
	}
	if attrs["arr"]["stringValue"] != "[1,2]" {
		t.Fatalf("arr = %#v, want stringValue \"[1,2]\"", attrs["arr"])
	}
}
