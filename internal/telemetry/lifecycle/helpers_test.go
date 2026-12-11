package lifecycle

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

type lcTestEnv struct {
	t           *testing.T
	root        string
	factory     string
	realFactory string
	collector   *telemetrytest.Collector
	env         map[string]string
	now         time.Time
	roundName   string
	seq         int64
}

func newLCTestEnv(t *testing.T) *lcTestEnv {
	t.Helper()
	root := t.TempDir()
	factory := filepath.Join(root, "factory")
	if err := os.MkdirAll(filepath.Join(factory, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	realFactory, err := filepath.EvalSymlinks(factory)
	if err != nil {
		realFactory = factory
	}
	col := telemetrytest.NewCollector(t)
	e := &lcTestEnv{
		t:           t,
		root:        root,
		factory:     factory,
		realFactory: realFactory,
		collector:   col,
		env: map[string]string{
			"HOME":                           filepath.Join(root, "home"),
			"OTEL_EXPORTER_OTLP_ENDPOINT":    col.URL,
			"OTEL_EXPORTER_OTLP_COMPRESSION": "none",
		},
		now:       time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC),
		roundName: "lc-round",
	}
	if err := os.WriteFile(filepath.Join(factory, "factory.env"), []byte("ROUND="+e.roundName+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(factory, "team.tsv"), []byte("t-spec\tspec\tpi\nt-impl\timplementer\tpi\nt-rev\treviewer\tpi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *lcTestEnv) opts() telemetry.Options {
	return telemetry.Options{
		LookupEnv: func(k string) (string, bool) {
			v, ok := e.env[k]
			return v, ok
		},
		Now:  func() time.Time { return e.now },
		Zone: time.UTC,
	}
}

func (e *lcTestEnv) export(final bool) error {
	return telemetry.ExportPass(context.Background(), e.factory, final, e.opts())
}

func (e *lcTestEnv) eventsPath() string {
	return filepath.Join(e.factory, "board", "events.jsonl")
}

func (e *lcTestEnv) appendRawLine(line string) {
	e.t.Helper()
	f, err := os.OpenFile(e.eventsPath(), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := f.WriteString(line); err != nil {
		_ = f.Close()
		e.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		e.t.Fatal(err)
	}
}

func (e *lcTestEnv) appendEvent(at, actor, evType string, item *string, ref *int64, data map[string]any, text string) int64 {
	e.t.Helper()
	e.seq++
	rawData, err := json.Marshal(data)
	if err != nil {
		e.t.Fatal(err)
	}
	ev := board.Event{
		Seq:   e.seq,
		At:    at,
		Actor: actor,
		Type:  evType,
		Item:  item,
		Ref:   ref,
		Data:  rawData,
		Text:  text,
	}
	b, err := json.Marshal(ev)
	if err != nil {
		e.t.Fatal(err)
	}
	e.appendRawLine(string(b) + "\n")
	return e.seq
}

func strPtr(s string) *string { return &s }

func (e *lcTestEnv) openLog(at string) int64 {
	return e.appendEvent(at, "factory", "log.opened", nil, nil, map[string]any{
		"format": 1, "round": e.roundName, "version": "0.6.0",
	}, "")
}

func (e *lcTestEnv) addItem(at, id string) int64 {
	return e.appendEvent(at, "wf-orch", "item.added", strPtr(id), nil, map[string]any{
		"title":   "Item " + id,
		"kind":    "feature",
		"feature": "feat-" + strings.ToLower(id),
		"source":  "plan",
		"worktrees": []map[string]any{
			{"repo": "repo", "path": "wt/repo/" + strings.ToLower(id), "branch": "br-" + strings.ToLower(id), "base": "main"},
		},
	}, "")
}

func (e *lcTestEnv) assignItem(at, id, to, step string) int64 {
	return e.appendEvent(at, "wf-orch", "item.assigned", strPtr(id), nil, map[string]any{
		"to": to, "step": step,
	}, "")
}

func indepSHA(text string, size int) string {
	sum := sha256.Sum256([]byte(text))
	h := hex.EncodeToString(sum[:])[:size]
	allZero := true
	for i := 0; i < len(h); i++ {
		if h[i] != '0' {
			allZero = false
			break
		}
	}
	if allZero {
		return h[:len(h)-1] + "1"
	}
	return h
}

func (e *lcTestEnv) roundID() string {
	return indepSHA("walden-agentic-factory/round\x00"+e.realFactory+"\x00"+e.roundName, 16)
}

func (e *lcTestEnv) traceID(item string) string {
	rid := e.roundID()
	if item != "" {
		return indepSHA("trace\x00"+rid+"\x00"+item, 32)
	}
	return indepSHA("trace\x00"+rid, 32)
}

func (e *lcTestEnv) itemSpanID(item string) string {
	return indepSHA("factory.item\x00"+e.roundID()+"\x00"+item, 16)
}

func (e *lcTestEnv) phaseSpanID(item string, enterNano uint64, phase string) string {
	sec6 := fmt.Sprintf("%d.%06d", enterNano/1_000_000_000, (enterNano%1_000_000_000)/1_000)
	return indepSHA("item.phase\x00"+e.roundID()+"\x00"+item+"\x00"+sec6+"\x00"+phase, 16)
}

func mustNano(t *testing.T, rfc3339 string) uint64 {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, rfc3339)
	if err != nil {
		t.Fatal(err)
	}
	return uint64(parsed.UTC().UnixNano())
}

func spansByName(spans []map[string]any, name string) []map[string]any {
	var out []map[string]any
	for _, sp := range spans {
		if sp["name"] == name {
			out = append(out, sp)
		}
	}
	return out
}

func logsByEvent(logs []map[string]any, eventName string) []map[string]any {
	var out []map[string]any
	for _, lg := range logs {
		if ev, _ := attrStr(lg, "event.name"); ev == eventName {
			out = append(out, lg)
		}
	}
	return out
}

type gaugePoint struct {
	TimeNano uint64
	AsInt    *int64
	AsDouble *float64
	Attrs    map[string]string
	Unit     string
}

func gaugePoints(t *testing.T, metrics []map[string]any, metricName string) []gaugePoint {
	t.Helper()
	var out []gaugePoint
	for _, m := range metrics {
		if m["name"] != metricName {
			continue
		}
		unit, _ := m["unit"].(string)
		g, _ := m["gauge"].(map[string]any)
		if g == nil {
			continue
		}
		dps, _ := g["dataPoints"].([]any)
		for _, rawDP := range dps {
			dp, ok := rawDP.(map[string]any)
			if !ok {
				continue
			}
			tsStr, _ := dp["timeUnixNano"].(string)
			ts, err := strconv.ParseUint(tsStr, 10, 64)
			if err != nil {
				t.Fatalf("invalid metric timeUnixNano %q", tsStr)
			}
			pt := gaugePoint{
				TimeNano: ts,
				Attrs:    map[string]string{},
				Unit:     unit,
			}
			if rawInt, ok := dp["asInt"].(string); ok {
				n, err := strconv.ParseInt(rawInt, 10, 64)
				if err != nil {
					t.Fatalf("invalid asInt %q", rawInt)
				}
				pt.AsInt = &n
			}
			if rawDbl, ok := dp["asDouble"]; ok {
				switch v := rawDbl.(type) {
				case json.Number:
					f, err := v.Float64()
					if err == nil {
						pt.AsDouble = &f
					}
				case float64:
					cp := v
					pt.AsDouble = &cp
				}
			}
			for k, v := range telemetrytest.AttrMap(dp["attributes"]) {
				if sv, ok := v["stringValue"].(string); ok {
					pt.Attrs[k] = sv
				}
			}
			out = append(out, pt)
		}
	}
	return out
}

func attrStr(obj map[string]any, key string) (string, bool) {
	am := telemetrytest.AttrMap(obj["attributes"])
	v, ok := am[key]
	if !ok {
		return "", false
	}
	s, ok := v["stringValue"].(string)
	return s, ok
}

func attrInt(obj map[string]any, key string) (string, bool) {
	am := telemetrytest.AttrMap(obj["attributes"])
	v, ok := am[key]
	if !ok {
		return "", false
	}
	s, ok := v["intValue"].(string)
	return s, ok
}

func attrBool(obj map[string]any, key string) (bool, bool) {
	am := telemetrytest.AttrMap(obj["attributes"])
	v, ok := am[key]
	if !ok {
		return false, false
	}
	b, ok := v["boolValue"].(bool)
	return b, ok
}

func hasAttr(obj map[string]any, key string) bool {
	am := telemetrytest.AttrMap(obj["attributes"])
	_, ok := am[key]
	return ok
}

func spanTimes(t *testing.T, sp map[string]any) (uint64, uint64) {
	t.Helper()
	s, err1 := strconv.ParseUint(sp["startTimeUnixNano"].(string), 10, 64)
	e, err2 := strconv.ParseUint(sp["endTimeUnixNano"].(string), 10, 64)
	if err1 != nil || err2 != nil {
		t.Fatalf("invalid span times")
	}
	return s, e
}

func allDecodedBodies(col *telemetrytest.Collector) string {
	var b strings.Builder
	for _, req := range col.Requests() {
		raw := req.RawBody
		if strings.EqualFold(req.Headers.Get("Content-Encoding"), "gzip") {
			if zr, err := gzip.NewReader(bytes.NewReader(raw)); err == nil {
				if dec, err := io.ReadAll(zr); err == nil {
					raw = dec
				}
				_ = zr.Close()
			}
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	return b.String()
}
