// Package telemetrytest provides an offline loopback OTLP/HTTP test collector
// for testing internal/telemetry, internal/cli, and downstream stage-4 packages.
package telemetrytest

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// RecordedRequest holds one HTTP request received by Collector.
type RecordedRequest struct {
	Method  string
	Path    string
	Query   string
	Headers http.Header
	RawBody []byte
	Body    map[string]any
}

// Collector is a loopback httptest.Server that records OTLP/HTTP requests
// before optionally blocking or replying with queued status codes.
type Collector struct {
	Server *httptest.Server
	URL    string

	mu         sync.Mutex
	requests   []RecordedRequest
	statuses   []int
	redirectTo string
	started    chan struct{}
	release    <-chan struct{}
	onRequest  func(RecordedRequest)
}

// NewCollector starts a loopback OTLP/HTTP server on 127.0.0.1 and registers
// cleanup with t.Cleanup.
func NewCollector(t testing.TB) *Collector {
	t.Helper()
	c := &Collector{}
	c.Server = httptest.NewServer(http.HandlerFunc(c.handle))
	c.URL = c.Server.URL
	t.Cleanup(func() {
		c.Server.CloseClientConnections()
		c.Server.Close()
	})
	return c
}

func (c *Collector) handle(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()

	decoded := raw
	if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
		if zr, err := gzip.NewReader(bytes.NewReader(raw)); err == nil {
			if gunzipped, err := io.ReadAll(zr); err == nil {
				decoded = gunzipped
			}
			_ = zr.Close()
		}
	}

	var parsed map[string]any
	if len(decoded) > 0 {
		dec := json.NewDecoder(bytes.NewReader(decoded))
		dec.UseNumber()
		var obj map[string]any
		if err := dec.Decode(&obj); err == nil {
			parsed = obj
		}
	}

	rec := RecordedRequest{
		Method:  r.Method,
		Path:    r.URL.Path,
		Query:   r.URL.RawQuery,
		Headers: r.Header.Clone(),
		RawBody: raw,
		Body:    parsed,
	}

	c.mu.Lock()
	c.requests = append(c.requests, rec)
	status := http.StatusOK
	if len(c.statuses) > 0 {
		status = c.statuses[0]
		c.statuses = c.statuses[1:]
	}
	redirectTo := c.redirectTo
	started := c.started
	release := c.release
	onReq := c.onRequest
	c.mu.Unlock()

	if onReq != nil {
		onReq(rec)
	}
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if release != nil {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
	}

	if status >= 300 && status < 400 {
		loc := redirectTo
		if loc == "" {
			loc = "/redirected"
		}
		w.Header().Set("Location", loc)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte("{}"))
}

// SetStatuses replaces the queued response status codes. Once exhausted, the
// collector replies 200 OK.
func (c *Collector) SetStatuses(codes ...int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.statuses = append([]int(nil), codes...)
}

// QueueStatus appends status codes to the response queue.
func (c *Collector) QueueStatus(codes ...int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.statuses = append(c.statuses, codes...)
}

// SetRedirect sets the Location header returned for 3xx responses.
func (c *Collector) SetRedirect(location string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.redirectTo = location
}

// SetBlock configures synchronization channels signaled after a request is
// recorded and waited on before answering. Pass nil, nil to disable blocking.
func (c *Collector) SetBlock(started chan struct{}, release <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.started = started
	c.release = release
}

// SetOnRequest registers a callback invoked right after each request is recorded.
func (c *Collector) SetOnRequest(fn func(RecordedRequest)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onRequest = fn
}

// Reset clears all recorded requests.
func (c *Collector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests = nil
}

// Requests returns a snapshot copy of all recorded requests.
func (c *Collector) Requests() []RecordedRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]RecordedRequest, len(c.requests))
	copy(out, c.requests)
	return out
}

// Spans returns every span object received across all /v1/traces requests.
func (c *Collector) Spans() []map[string]any {
	var out []map[string]any
	for _, req := range c.Requests() {
		for _, rs := range sliceAt(req.Body, "resourceSpans") {
			for _, ss := range sliceAt(rs, "scopeSpans") {
				out = append(out, sliceAt(ss, "spans")...)
			}
		}
	}
	return out
}

// Logs returns every log record object received across all /v1/logs requests.
func (c *Collector) Logs() []map[string]any {
	var out []map[string]any
	for _, req := range c.Requests() {
		for _, rl := range sliceAt(req.Body, "resourceLogs") {
			for _, sl := range sliceAt(rl, "scopeLogs") {
				out = append(out, sliceAt(sl, "logRecords")...)
			}
		}
	}
	return out
}

// Metrics returns every metric object received across all /v1/metrics requests.
func (c *Collector) Metrics() []map[string]any {
	var out []map[string]any
	for _, req := range c.Requests() {
		for _, rm := range sliceAt(req.Body, "resourceMetrics") {
			for _, sm := range sliceAt(rm, "scopeMetrics") {
				out = append(out, sliceAt(sm, "metrics")...)
			}
		}
	}
	return out
}

// ResourceAttrs extracts the first resource's string attributes from a recorded request.
func ResourceAttrs(req RecordedRequest) map[string]string {
	out := map[string]string{}
	for _, top := range []string{"resourceSpans", "resourceLogs", "resourceMetrics"} {
		items := sliceAt(req.Body, top)
		if len(items) == 0 {
			continue
		}
		res, _ := items[0]["resource"].(map[string]any)
		for k, v := range AttrMap(res["attributes"]) {
			if sv, ok := v["stringValue"].(string); ok {
				out[k] = sv
			}
		}
		break
	}
	return out
}

// AttrMap converts an OTLP attributes slice ([]any of {"key", "value"}) into a
// map of key -> value object.
func AttrMap(raw any) map[string]map[string]any {
	out := map[string]map[string]any{}
	list, _ := raw.([]any)
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		key, _ := m["key"].(string)
		val, _ := m["value"].(map[string]any)
		if key != "" && val != nil {
			out[key] = val
		}
	}
	return out
}

func sliceAt(m map[string]any, key string) []map[string]any {
	if m == nil {
		return nil
	}
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if obj, ok := item.(map[string]any); ok {
			out = append(out, obj)
		}
	}
	return out
}
