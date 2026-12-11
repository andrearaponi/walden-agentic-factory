package sessions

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

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

type testItemSpec struct {
	ID        string
	Worktrees []string // e.g. "wt/repo/core"
	Holder    string
}

type testEnv struct {
	t           *testing.T
	root        string
	home        string
	factory     string
	realFactory string
	collector   *telemetrytest.Collector
	env         map[string]string
	now         time.Time
	roundName   string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	factory := filepath.Join(root, "factory")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(factory, 0o755); err != nil {
		t.Fatal(err)
	}
	realFactory, err := filepath.EvalSymlinks(factory)
	if err != nil {
		realFactory = factory
	}
	col := telemetrytest.NewCollector(t)
	e := &testEnv{
		t:           t,
		root:        root,
		home:        home,
		factory:     factory,
		realFactory: realFactory,
		collector:   col,
		env: map[string]string{
			"HOME":                           home,
			"OTEL_EXPORTER_OTLP_ENDPOINT":    col.URL,
			"OTEL_EXPORTER_OTLP_COMPRESSION": "none",
		},
		now:       time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC),
		roundName: "test-round",
	}
	if err := os.WriteFile(filepath.Join(factory, "factory.env"), []byte("ROUND="+e.roundName+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *testEnv) opts() telemetry.Options {
	return telemetry.Options{
		LookupEnv: func(k string) (string, bool) {
			v, ok := e.env[k]
			return v, ok
		},
		Now: func() time.Time { return e.now },
	}
}

func (e *testEnv) export(final bool) error {
	return telemetry.ExportPass(context.Background(), e.factory, final, e.opts())
}

func (e *testEnv) piDirFor(factoryPath string) string {
	dir := filepath.Join(e.home, ".pi", "agent", "sessions", encodePiFolder(factoryPath))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	return dir
}

func (e *testEnv) claudeDirFor(factoryPath string) string {
	cfgDir := filepath.Join(e.home, ".claude")
	if v, ok := e.env["CLAUDE_CONFIG_DIR"]; ok && v != "" {
		cfgDir = expandTilde(v, e.home)
	}
	dir := filepath.Join(cfgDir, "projects", encodeClaudeFolder(factoryPath))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	return dir
}

func (e *testEnv) writePi(name, content string) string {
	e.t.Helper()
	p := filepath.Join(e.piDirFor(e.factory), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *testEnv) writeClaude(name, content string) string {
	e.t.Helper()
	p := filepath.Join(e.claudeDirFor(e.factory), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *testEnv) appendFile(p, content string) {
	e.t.Helper()
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		e.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) writeTeam(content string) {
	e.t.Helper()
	if err := os.WriteFile(filepath.Join(e.factory, "team.tsv"), []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) writePanes(content string) {
	e.t.Helper()
	if err := os.MkdirAll(filepath.Join(e.factory, "state"), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.factory, "state", "panes.tsv"), []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) writeItems(specs ...testItemSpec) {
	e.t.Helper()
	if err := os.MkdirAll(filepath.Join(e.factory, "board"), 0o755); err != nil {
		e.t.Fatal(err)
	}
	var lines []string
	seq := 1
	lines = append(lines, fmt.Sprintf(
		`{"seq":%d,"at":"2026-01-01T00:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":%q,"version":"0.6.0"},"text":""}`,
		seq, e.roundName,
	))
	seq++
	for _, sp := range specs {
		wts := make([]map[string]string, 0, len(sp.Worktrees))
		if len(sp.Worktrees) == 0 {
			wts = append(wts, map[string]string{
				"repo": "repo", "path": "wt/repo/default-" + sp.ID, "branch": "br-" + sp.ID, "base": "main",
			})
		} else {
			for idx, wp := range sp.Worktrees {
				wts = append(wts, map[string]string{
					"repo": fmt.Sprintf("repo%d", idx), "path": wp, "branch": "br-" + sp.ID, "base": "main",
				})
			}
		}
		wtJSON, _ := json.Marshal(wts)
		lines = append(lines, fmt.Sprintf(
			`{"seq":%d,"at":"2026-01-01T00:00:%02d.000Z","actor":"wf-orch","type":"item.added","item":%q,"ref":null,"data":{"title":"Item %s","kind":"feature","feature":"feat-%s","source":"plan","worktrees":%s},"text":""}`,
			seq, seq, sp.ID, sp.ID, sp.ID, string(wtJSON),
		))
		seq++
		if sp.Holder != "" {
			lines = append(lines, fmt.Sprintf(
				`{"seq":%d,"at":"2026-01-01T00:00:%02d.000Z","actor":"wf-orch","type":"item.assigned","item":%q,"ref":null,"data":{"to":%q,"step":"implementation"},"text":""}`,
				seq, seq, sp.ID, sp.Holder,
			))
			seq++
		}
	}
	if err := os.WriteFile(filepath.Join(e.factory, "board", "events.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) writeSpool(lines ...string) {
	e.t.Helper()
	dir := filepath.Join(e.factory, "state", "telemetry")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "events.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		e.t.Fatal(err)
	}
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

func (e *testEnv) roundID() string {
	return indepSHA("walden-agentic-factory/round\x00"+e.realFactory+"\x00"+e.roundName, 16)
}

func (e *testEnv) traceID(item string) string {
	rid := e.roundID()
	if item != "" {
		return indepSHA("trace\x00"+rid+"\x00"+item, 32)
	}
	return indepSHA("trace\x00"+rid, 32)
}

func (e *testEnv) roundSpanID() string {
	return indepSHA("round.span\x00"+e.roundID(), 16)
}

func (e *testEnv) itemSpanID(item string) string {
	return indepSHA("factory.item\x00"+e.roundID()+"\x00"+item, 16)
}

func indepSpanID(spanName, kind, stem, key string) string {
	return indepSHA(spanName+"\x00"+kind+"/"+stem+"\x00"+key, 16)
}

func indepSessionSpanID(kind, stem, key string, stretch int) string {
	return indepSHA(fmt.Sprintf("agent.session\x00%s/%s\x00%s\x00%d", kind, stem, key, stretch), 16)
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

func attrStr(sp map[string]any, key string) (string, bool) {
	am := telemetrytest.AttrMap(sp["attributes"])
	v, ok := am[key]
	if !ok {
		return "", false
	}
	s, ok := v["stringValue"].(string)
	return s, ok
}

func attrInt(sp map[string]any, key string) (string, bool) {
	am := telemetrytest.AttrMap(sp["attributes"])
	v, ok := am[key]
	if !ok {
		return "", false
	}
	s, ok := v["intValue"].(string)
	return s, ok
}

func attrDouble(sp map[string]any, key string) (float64, bool) {
	am := telemetrytest.AttrMap(sp["attributes"])
	v, ok := am[key]
	if !ok {
		return 0, false
	}
	switch n := v["doubleValue"].(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	}
	return 0, false
}

func attrBool(sp map[string]any, key string) (bool, bool) {
	am := telemetrytest.AttrMap(sp["attributes"])
	v, ok := am[key]
	if !ok {
		return false, false
	}
	b, ok := v["boolValue"].(bool)
	return b, ok
}

func hasAttr(sp map[string]any, key string) bool {
	am := telemetrytest.AttrMap(sp["attributes"])
	_, ok := am[key]
	return ok
}

func spanTimes(t *testing.T, sp map[string]any) (uint64, uint64) {
	t.Helper()
	sStr, _ := sp["startTimeUnixNano"].(string)
	eStr, _ := sp["endTimeUnixNano"].(string)
	s, err1 := strconv.ParseUint(sStr, 10, 64)
	e, err2 := strconv.ParseUint(eStr, 10, 64)
	if err1 != nil || err2 != nil {
		t.Fatalf("invalid span times start=%q end=%q", sStr, eStr)
	}
	return s, e
}

func spanStatus(sp map[string]any) (int, string) {
	st, _ := sp["status"].(map[string]any)
	if st == nil {
		return 0, ""
	}
	var code int
	switch c := st["code"].(type) {
	case json.Number:
		n, _ := c.Int64()
		code = int(n)
	case float64:
		code = int(c)
	}
	msg, _ := st["message"].(string)
	return code, msg
}

func spanLinks(sp map[string]any) []telemetry.Link {
	raw, _ := sp["links"].([]any)
	var out []telemetry.Link
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tid, _ := m["traceId"].(string)
		sid, _ := m["spanId"].(string)
		out = append(out, telemetry.Link{TraceID: tid, SpanID: sid})
	}
	return out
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
