package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func encodeClaudeProjectName(p string) string {
	var b strings.Builder
	for _, r := range p {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func TestTelemetryBridge_MixedClaudeCostSnapshot(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	factory := filepath.Join(tmp, "factory")
	if err := os.MkdirAll(filepath.Join(factory, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(factory, "factory.env"), []byte("ROUND=bridge-mixed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eventsJSONL := strings.Join([]string{
		`{"seq":1,"at":"2026-01-01T00:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"bridge-mixed","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-01-01T00:00:01.000Z","actor":"wf-orch","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"feat-x","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-01-01T00:00:02.000Z","actor":"wf-orch","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"feat-y","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/y","branch":"y","base":"main"}]},"text":""}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(factory, "board", "events.jsonl"), []byte(eventsJSONL), 0o644); err != nil {
		t.Fatal(err)
	}

	realFactory, err := filepath.EvalSymlinks(factory)
	if err != nil {
		realFactory = factory
	}
	claudeDir := filepath.Join(home, ".claude", "projects", encodeClaudeProjectName(realFactory))
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sessionLines := strings.Join([]string{
		`{"type":"user","sessionId":"s-bridge","agentName":"wf10-impl","timestamp":"2026-01-01T00:00:05Z","message":{"role":"user","content":"Item X: work"}}`,
		`{"type":"assistant","sessionId":"s-bridge","agentName":"wf10-impl","timestamp":"2026-01-01T00:00:06Z","message":{"id":"m1","model":"claude-opus","usage":{"input_tokens":10,"output_tokens":20},"content":[{"type":"text","text":"done X"}]}}`,
		`{"type":"user","sessionId":"s-bridge","agentName":"wf10-impl","timestamp":"2026-01-01T00:00:07Z","message":{"role":"user","content":"Item Y: work"}}`,
		`{"type":"assistant","sessionId":"s-bridge","agentName":"wf10-impl","timestamp":"2026-01-01T00:00:08Z","message":{"id":"m2","model":"claude-opus","usage":{"input_tokens":10,"output_tokens":20},"content":[{"type":"text","text":"done Y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(claudeDir, "mixed.jsonl"), []byte(sessionLines), 0o644); err != nil {
		t.Fatal(err)
	}

	col := telemetrytest.NewCollector(t)
	env := map[string]string{
		"HOME":                           home,
		"OTEL_EXPORTER_OTLP_ENDPOINT":    col.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION": "none",
	}
	opts := telemetry.Options{
		LookupEnv: func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		},
		Now: func() time.Time {
			return time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC)
		},
	}
	if err := telemetry.ExportPass(context.Background(), factory, true, opts); err != nil {
		t.Fatalf("ExportPass: %v", err)
	}

	var found int
	for _, m := range col.Metrics() {
		if m["name"] != "factory.cost.usd" {
			continue
		}
		sumObj, _ := m["sum"].(map[string]any)
		dps, _ := sumObj["dataPoints"].([]any)
		for _, raw := range dps {
			dp, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			attrs := map[string]string{}
			if list, ok := dp["attributes"].([]any); ok {
				for k, v := range telemetrytest.AttrMap(list) {
					if s, ok := v["stringValue"].(string); ok {
						attrs[k] = s
					}
				}
			}
			var val float64
			switch v := dp["asDouble"].(type) {
			case float64:
				val = v
			case json.Number:
				f, err := v.Float64()
				if err != nil {
					t.Fatalf("invalid asDouble %q: %v", v, err)
				}
				val = f
			default:
				t.Fatalf("bridge cost dataPoint missing asDouble: %+v", dp)
			}
			if math.Abs(val-1.25) > 1e-6 {
				t.Fatalf("bridge cost = %v, want 1.25", val)
			}
			if attrs["gen_ai.provider.name"] != "anthropic" ||
				attrs["agent.name"] != "wf10-impl" ||
				attrs["factory.cost.attribution"] != "mixed" {
				t.Fatalf("bridge attrs = %+v", attrs)
			}
			if _, has := attrs["factory.item.id"]; has {
				t.Fatalf("bridge mixed point must omit factory.item.id: %+v", attrs)
			}
			if _, has := attrs["gen_ai.request.model"]; has {
				t.Fatalf("bridge mixed point must omit gen_ai.request.model: %+v", attrs)
			}
			found++
		}
	}
	if found != 1 {
		t.Fatalf("found %d factory.cost.usd points, want 1", found)
	}
}

type e2eCostPoint struct {
	StartNano uint64
	TimeNano  uint64
	Value     float64
	Attrs     map[string]string
}

func extractCollectorCostPoints(t *testing.T, col *telemetrytest.Collector) []e2eCostPoint {
	t.Helper()
	var out []e2eCostPoint
	for _, m := range col.Metrics() {
		if m["name"] != "factory.cost.usd" {
			continue
		}
		sumObj, _ := m["sum"].(map[string]any)
		dps, _ := sumObj["dataPoints"].([]any)
		for _, raw := range dps {
			dp, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			attrs := map[string]string{}
			if list, ok := dp["attributes"].([]any); ok {
				for k, v := range telemetrytest.AttrMap(list) {
					if s, ok := v["stringValue"].(string); ok {
						attrs[k] = s
					}
				}
			}
			var val float64
			switch v := dp["asDouble"].(type) {
			case float64:
				val = v
			case json.Number:
				f, err := v.Float64()
				if err != nil {
					t.Fatalf("invalid asDouble %q: %v", v, err)
				}
				val = f
			default:
				t.Fatalf("factory.cost.usd dataPoint missing asDouble: %+v", dp)
			}
			var startNS, timeNS uint64
			if s, ok := dp["startTimeUnixNano"].(string); ok && s != "" {
				startNS, _ = strconv.ParseUint(s, 10, 64)
			}
			if s, ok := dp["timeUnixNano"].(string); ok && s != "" {
				timeNS, _ = strconv.ParseUint(s, 10, 64)
			}
			out = append(out, e2eCostPoint{
				StartNano: startNS,
				TimeNano:  timeNS,
				Value:     val,
				Attrs:     attrs,
			})
		}
	}
	return out
}

func filterEnv(base []string, overrides map[string]string, drop []string) []string {
	dropSet := make(map[string]bool, len(drop))
	for _, k := range drop {
		dropSet[k] = true
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if dropSet[k] {
			continue
		}
		if _, replaced := overrides[k]; replaced {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

func parseCostsTotalCell(t *testing.T, md string) string {
	t.Helper()
	for _, line := range strings.Split(md, "\n") {
		if !strings.HasPrefix(line, "| Total |") {
			continue
		}
		parts := strings.Split(strings.Trim(line, "| "), "|")
		if len(parts) == 0 {
			continue
		}
		return strings.TrimSpace(parts[len(parts)-1])
	}
	t.Fatalf("Total row not found in costs output:\n%s", md)
	return ""
}

func TestTelemetryCostAttribution_E2E_VerifyFactory(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Clean(filepath.Join(wd, "..", ".."))
	verifyScript := filepath.Join(repoRoot, ".agents", "skills", "verify-factory", "scripts", "verify-factory.sh")
	if _, err := os.Stat(verifyScript); err != nil {
		t.Fatalf("verify-factory.sh not found at %s: %v", verifyScript, err)
	}

	tmp := t.TempDir()
	scratch := filepath.Join(tmp, "scratch")
	evidence := filepath.Join(tmp, "evidence")
	if err := os.MkdirAll(evidence, 0o755); err != nil {
		t.Fatal(err)
	}

	cleaned := false
	runVerify := func(env []string, args ...string) (string, error) {
		cmd := exec.Command("bash", append([]string{verifyScript}, args...)...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	baseEnv := filterEnv(os.Environ(), nil, []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_EXPORTER_OTLP_TIMEOUT",
		"OTEL_EXPORTER_OTLP_COMPRESSION",
		"OTEL_SDK_DISABLED",
		"FACTORY_OTEL_CAPTURE",
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY",
		"http_proxy", "https_proxy", "all_proxy",
	})
	t.Cleanup(func() {
		if !cleaned {
			_, _ = runVerify(baseEnv, "cleanup", "--scratch", scratch, "--evidence", evidence)
		}
	})

	// Step 1: launch & doctor via verify-factory.sh (preserving host GOCACHE/GOPATH in baseEnv).
	if out, err := runVerify(baseEnv, "launch", "--worktree", repoRoot, "--scratch", scratch, "--prefix", "vfca"); err != nil {
		t.Fatalf("verify-factory launch failed: %v\n%s", err, out)
	}
	docOut, err := runVerify(baseEnv, "doctor", "--scratch", scratch)
	if err != nil || !strings.Contains(docOut, "doctor=OK") {
		t.Fatalf("verify-factory doctor failed: err=%v\n%s", err, docOut)
	}

	roundDir := filepath.Join(scratch, "round")
	realRound, err := filepath.EvalSymlinks(roundDir)
	if err != nil {
		realRound = roundDir
	}

	// Write valid synthetic board/events.jsonl directly under <scratch>/round/board/ (no agents up):
	// X: implementation -> review round 1 -> fixes (board.Apply maps post-review fixes to phase "implementation");
	// Y: implementation.
	eventsLines := []string{
		`{"seq":1,"at":"2026-12-13T10:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"vf-ca","version":"0.8.0"},"text":""}`,
		`{"seq":2,"at":"2026-12-13T10:00:01.000Z","actor":"vfca-orchestrator","type":"item.added","item":"X","ref":null,"data":{"title":"Item X","kind":"feature","feature":"feat-x","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/x","branch":"x","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-12-13T10:00:02.000Z","actor":"vfca-orchestrator","type":"item.added","item":"Y","ref":null,"data":{"title":"Item Y","kind":"feature","feature":"feat-y","source":"plan","worktrees":[{"repo":"repo","path":"wt/repo/y","branch":"y","base":"main"}]},"text":""}`,
		`{"seq":4,"at":"2026-12-13T10:01:00.000Z","actor":"vfca-orchestrator","type":"item.assigned","item":"X","ref":null,"data":{"to":"vfca-implementer","step":"implementation"},"text":""}`,
		`{"seq":5,"at":"2026-12-13T10:03:00.000Z","actor":"vfca-implementer","type":"step.done","item":"X","ref":null,"data":{"step":"implementation","commits":{"repo":"0123abc"}},"text":"impl done"}`,
		`{"seq":6,"at":"2026-12-13T10:03:10.000Z","actor":"vfca-orchestrator","type":"item.assigned","item":"X","ref":null,"data":{"to":"vfca-reviewer","step":"review"},"text":""}`,
		`{"seq":7,"at":"2026-12-13T10:03:30.000Z","actor":"vfca-reviewer","type":"review.round","item":"X","ref":null,"data":{"round":1,"on":"code","commits":{"repo":"0123abc"},"findings":[{"id":"1.1","severity":"major","owner":"vfca-implementer","place":"a.go:1","title":"fix bug"}],"counts":{"blocker":0,"major":1,"minor":0,"nit":0}},"text":"round 1"}`,
		`{"seq":8,"at":"2026-12-13T10:04:00.000Z","actor":"vfca-orchestrator","type":"item.assigned","item":"X","ref":null,"data":{"to":"vfca-implementer","step":"fixes"},"text":""}`,
		`{"seq":9,"at":"2026-12-13T10:05:30.000Z","actor":"vfca-orchestrator","type":"item.assigned","item":"Y","ref":null,"data":{"to":"vfca-implementer","step":"implementation"},"text":""}`,
	}
	// Sanity-check every synthetic board event through board.DecodeLine and board.Fold.
	decoded := make([]board.Event, 0, len(eventsLines))
	for i, line := range eventsLines {
		ev, err := board.DecodeLine([]byte(line))
		if err != nil {
			t.Fatalf("board.DecodeLine(%d): %v", i+1, err)
		}
		decoded = append(decoded, ev)
	}
	if _, err := board.Fold(decoded); err != nil {
		t.Fatalf("board.Fold: %v", err)
	}
	if err := os.WriteFile(filepath.Join(roundDir, "board", "events.jsonl"), []byte(strings.Join(eventsLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Step 2: Place synthetic pi (0.25 X impl, 0.05 X fixes, 0.20 Y) and Claude Code (1.25 across X and Y) sessions.
	synthHome := filepath.Join(scratch, "home")
	synthClaude := filepath.Join(scratch, "claude")
	piSessionsBase := filepath.Join(synthHome, ".pi", "agent", "sessions")
	claudeProjectsBase := filepath.Join(synthClaude, "projects")

	discOpts := sessions.DiscoverOptions{
		PiSessionsDir:     piSessionsBase,
		ClaudeProjectsDir: claudeProjectsBase,
	}
	var piDir, claudeDir string
	for _, fref := range sessions.DiscoverFolders(realRound, realRound, discOpts) {
		if fref.Kind == "pi" && piDir == "" {
			piDir = fref.Path
		}
		if fref.Kind == "claude" && claudeDir == "" {
			claudeDir = fref.Path
		}
	}
	if piDir == "" || claudeDir == "" {
		t.Fatalf("failed to resolve session dirs: pi=%q claude=%q", piDir, claudeDir)
	}
	if err := os.MkdirAll(piDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}

	piSession := strings.Join([]string{
		`{"type":"session","id":"pi-e2e","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"session_info","name":"vfca-implementer","timestamp":"2026-12-13T10:01:30Z"}`,
		`{"type":"model_change","provider":"pi","modelId":"pi-m1","timestamp":"2026-12-13T10:01:31Z"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-13T10:01:50Z","message":{"role":"user","content":"Item X: implement"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-13T10:02:00Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156120000,"durationMs":200,"usage":{"input":10,"output":20,"cost":{"total":0.25}}}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-13T10:04:50Z","message":{"role":"user","content":"Item X: fixes"}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-13T10:05:00Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156300000,"durationMs":150,"usage":{"input":5,"output":10,"cost":{"total":0.05}}}}`,
		`{"type":"message","id":"u3","timestamp":"2026-12-13T10:05:50Z","message":{"role":"user","content":"Item Y: implement"}}`,
		`{"type":"message","id":"a3","timestamp":"2026-12-13T10:06:00Z","message":{"role":"assistant","model":"pi-m1","timestamp":1797156360000,"durationMs":150,"usage":{"input":8,"output":12,"cost":{"total":0.20}}}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(piDir, "pi-e2e.jsonl"), []byte(piSession), 0o644); err != nil {
		t.Fatal(err)
	}

	claudePath := filepath.Join(claudeDir, "claude-e2e.jsonl")
	claudeSession := strings.Join([]string{
		`{"type":"user","sessionId":"cl-e2e","agentName":"vfca-reviewer","timestamp":"2026-12-13T10:03:15Z","message":{"role":"user","content":"Item X: review"}}`,
		`{"type":"assistant","sessionId":"cl-e2e","agentName":"vfca-reviewer","timestamp":"2026-12-13T10:03:20Z","message":{"id":"cm1","model":"claude-opus","usage":{"input_tokens":10,"output_tokens":20},"content":[{"type":"text","text":"reviewed X"}]}}`,
		`{"type":"user","sessionId":"cl-e2e","agentName":"vfca-reviewer","timestamp":"2026-12-13T10:06:10Z","message":{"role":"user","content":"Item Y: review"}}`,
		`{"type":"assistant","sessionId":"cl-e2e","agentName":"vfca-reviewer","timestamp":"2026-12-13T10:06:15Z","message":{"id":"cm2","model":"claude-opus","usage":{"input_tokens":12,"output_tokens":22},"content":[{"type":"text","text":"reviewed Y"}]}}`,
		`{"type":"cost-state","totalCostUSD":1.25}`,
	}, "\n") + "\n"
	if err := os.WriteFile(claudePath, []byte(claudeSession), 0o644); err != nil {
		t.Fatal(err)
	}

	col := telemetrytest.NewCollector(t)
	otelExecEnv := filterEnv(baseEnv, map[string]string{
		"HOME":                        synthHome,
		"CLAUDE_CONFIG_DIR":           synthClaude,
		"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		"FACTORY_OTEL_CAPTURE":        "metadata",
		"NO_PROXY":                    "127.0.0.1",
	}, nil)

	telemetrytest.Yes(t, roundDir, col.URL, "metadata")
	if out, err := runVerify(otelExecEnv, "exec", "--scratch", scratch, "--allow-loopback-otel", "--", "bin/factory", "telemetry", "export"); err != nil {
		t.Fatalf("telemetry export failed: %v\n%s", err, out)
	}
	if out, err := runVerify(otelExecEnv, "exec", "--scratch", scratch, "--allow-loopback-otel", "--", "bin/factory", "telemetry", "export", "--final"); err != nil {
		t.Fatalf("telemetry export --final failed: %v\n%s", err, out)
	}

	sumPoints := func(pts []e2eCostPoint) (x, y, mixed, total float64, lastMixed e2eCostPoint, mixedCount int) {
		for _, pt := range pts {
			total += pt.Value
			if item, ok := pt.Attrs["factory.item.id"]; ok {
				if _, has := pt.Attrs["factory.cost.attribution"]; has {
					t.Fatalf("item point must omit factory.cost.attribution: %+v", pt)
				}
				switch item {
				case "X":
					x += pt.Value
				case "Y":
					y += pt.Value
				default:
					t.Fatalf("unexpected item %q in %+v", item, pt)
				}
			} else if pt.Attrs["factory.cost.attribution"] == "mixed" {
				if pt.Attrs["gen_ai.provider.name"] != "anthropic" {
					t.Fatalf("mixed point provider = %q, want anthropic", pt.Attrs["gen_ai.provider.name"])
				}
				if _, has := pt.Attrs["gen_ai.request.model"]; has {
					t.Fatalf("mixed point must omit gen_ai.request.model: %+v", pt)
				}
				mixed += pt.Value
				lastMixed = pt
				mixedCount++
			} else {
				t.Fatalf("unexpected unattributed cost point: %+v", pt)
			}
		}
		return
	}

	pts1 := extractCollectorCostPoints(t, col)
	cx1, cy1, cm1, ct1, mixedPt1, mixedCount1 := sumPoints(pts1)
	if mixedCount1 != 1 || math.Abs(cx1-0.30) > 1e-6 || math.Abs(cy1-0.20) > 1e-6 || math.Abs(cm1-1.25) > 1e-6 || math.Abs(ct1-1.75) > 1e-6 {
		t.Fatalf("collector phase 1 sums: X=%.4f Y=%.4f mixed=%.4f (n=%d) total=%.4f, want 0.30/0.20/1.25(n=1)/1.75",
			cx1, cy1, cm1, mixedCount1, ct1)
	}

	// Verify zero factory.cost.estimated_usd on every Claude gen_ai.chat and every agent.turn/agent.session span,
	// and confirm pi gen_ai.chat span costs (0.50) are already included in factory.cost.usd (no double-counting).
	var piSpanCost float64
	for _, sp := range col.Spans() {
		name, _ := sp["name"].(string)
		attrs, _ := sp["attributes"].([]any)
		amap := telemetrytest.AttrMap(attrs)
		_, hasCost := amap["factory.cost.estimated_usd"]
		switch name {
		case "gen_ai.chat":
			kind := ""
			if v, ok := amap["agent.kind"]; ok {
				kind, _ = v["stringValue"].(string)
			}
			if kind == "claude" && hasCost {
				t.Fatalf("Claude gen_ai.chat span must omit factory.cost.estimated_usd")
			}
			if kind == "pi" && hasCost {
				switch dv := amap["factory.cost.estimated_usd"]["doubleValue"].(type) {
				case float64:
					piSpanCost += dv
				case json.Number:
					f, _ := dv.Float64()
					piSpanCost += f
				}
			}
		case "agent.turn", "agent.session":
			if hasCost {
				t.Fatalf("%s span must not carry factory.cost.estimated_usd", name)
			}
		}
	}
	if math.Abs(piSpanCost-0.50) > 1e-6 || math.Abs((cx1+cy1)-piSpanCost) > 1e-6 {
		t.Fatalf("pi span cost=%.4f vs metric pi cost=%.4f, want both 0.50 (no double-counting)", piSpanCost, cx1+cy1)
	}

	// Step 3: Offline bin/factory costs and sessions.ReadAttributed reconciliation at 1.75 with cursors.json untouched.
	cursorsPath := filepath.Join(roundDir, "state", "telemetry", "cursors.json")
	cursorsBefore1, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatalf("read cursors.json: %v", err)
	}
	cursorsStatBefore1, err := os.Stat(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}

	offlineOut1, err := runVerify(baseEnv, "exec", "--scratch", scratch, "--",
		"bin/factory", "costs", "--cwd", roundDir,
		"--pi-sessions", piSessionsBase, "--claude-projects", claudeProjectsBase)
	if err != nil {
		t.Fatalf("offline bin/factory costs (1.75) failed: %v\n%s", err, offlineOut1)
	}
	if gotTotal := parseCostsTotalCell(t, offlineOut1); gotTotal != "1.75" {
		t.Fatalf("offline costs Total = %q, want \"1.75\"\n%s", gotTotal, offlineOut1)
	}

	checkReadAttributed := func(wantX, wantY, wantMixed, wantTotal float64) {
		t.Helper()
		rep := sessions.ReadAttributed(roundDir, realRound, sessions.ReadAttributedOptions{
			Discover:         discOpts,
			IncludeSubagents: true,
			PhaseAt:          lifecycle.PhaseResolver(roundDir),
		})
		var ax, ay, am, at float64
		var xPhases []string
		for _, s := range rep.Sessions {
			if s.Kind == "pi" {
				for _, r := range s.Responses {
					if r.Cost != nil {
						at += *r.Cost
						switch r.Item {
						case "X":
							ax += *r.Cost
							xPhases = append(xPhases, r.Phase)
						case "Y":
							ay += *r.Cost
						}
					}
				}
			} else if s.Cost != nil {
				at += *s.Cost
				if s.ItemAttr.Class == sessions.AttributionMixed {
					am += *s.Cost
				}
			}
		}
		if math.Abs(ax-wantX) > 1e-6 || math.Abs(ay-wantY) > 1e-6 || math.Abs(am-wantMixed) > 1e-6 || math.Abs(at-wantTotal) > 1e-6 {
			t.Fatalf("ReadAttributed = (X=%.4f Y=%.4f mixed=%.4f total=%.4f), want %.2f/%.2f/%.2f/%.2f",
				ax, ay, am, at, wantX, wantY, wantMixed, wantTotal)
		}
		if len(xPhases) != 2 || xPhases[0] != "implementation" || xPhases[1] != "implementation" {
			t.Fatalf("X pi phases via lifecycle.PhaseResolver = %v, want [implementation implementation]", xPhases)
		}
	}
	checkReadAttributed(0.30, 0.20, 1.25, 1.75)

	cursorsAfter1, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	cursorsStatAfter1, err := os.Stat(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cursorsBefore1, cursorsAfter1) || !cursorsStatBefore1.ModTime().Equal(cursorsStatAfter1.ModTime()) {
		t.Fatalf("cursors.json modified by offline costs / ReadAttributed (step 3)")
	}

	// Step 4: Reopen mixed Claude session at 2.00, restart #1 -> +0.75 delta with continuity,
	// restart #2 -> 0 new points, re-run offline costs & ReadAttributed -> 2.50 with cursors.json untouched.
	reopenAppend := strings.Join([]string{
		`{"type":"user","sessionId":"cl-e2e","agentName":"vfca-reviewer","timestamp":"2026-12-13T10:07:00Z","message":{"role":"user","content":"Item Y: delta review"}}`,
		`{"type":"assistant","sessionId":"cl-e2e","agentName":"vfca-reviewer","timestamp":"2026-12-13T10:07:10Z","message":{"id":"cm3","model":"claude-opus","usage":{"input_tokens":8,"output_tokens":14},"content":[{"type":"text","text":"delta ok"}]}}`,
		`{"type":"cost-state","totalCostUSD":2.00}`,
	}, "\n") + "\n"
	f, err := os.OpenFile(claudePath, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(reopenAppend); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if out, err := runVerify(otelExecEnv, "exec", "--scratch", scratch, "--allow-loopback-otel", "--", "bin/factory", "telemetry", "export", "--final"); err != nil {
		t.Fatalf("restart #1 telemetry export --final failed: %v\n%s", err, out)
	}
	pts2 := extractCollectorCostPoints(t, col)
	if len(pts2) != len(pts1)+1 {
		t.Fatalf("expected exactly 1 new cost point after reopen, got %d -> %d", len(pts1), len(pts2))
	}
	deltaPt := pts2[len(pts2)-1]
	if math.Abs(deltaPt.Value-0.75) > 1e-6 || deltaPt.Attrs["factory.cost.attribution"] != "mixed" {
		t.Fatalf("reopen delta point = %+v, want 0.75 mixed", deltaPt)
	}
	if _, has := deltaPt.Attrs["factory.item.id"]; has {
		t.Fatalf("reopen delta mixed point must omit factory.item.id: %+v", deltaPt)
	}
	if deltaPt.StartNano != mixedPt1.TimeNano || deltaPt.TimeNano <= deltaPt.StartNano {
		t.Fatalf("mixed delta continuity broken across restart: prev=(%d..%d) next=(%d..%d)",
			mixedPt1.StartNano, mixedPt1.TimeNano, deltaPt.StartNano, deltaPt.TimeNano)
	}
	cx2, cy2, cm2, ct2, _, mixedCount2 := sumPoints(pts2)
	if mixedCount2 != 2 || math.Abs(cx2-0.30) > 1e-6 || math.Abs(cy2-0.20) > 1e-6 || math.Abs(cm2-2.00) > 1e-6 || math.Abs(ct2-2.50) > 1e-6 {
		t.Fatalf("collector phase 2 sums: X=%.4f Y=%.4f mixed=%.4f total=%.4f, want 0.30/0.20/2.00/2.50", cx2, cy2, cm2, ct2)
	}

	// Restart #2: must emit 0 new points; total stays 2.50.
	if out, err := runVerify(otelExecEnv, "exec", "--scratch", scratch, "--allow-loopback-otel", "--", "bin/factory", "telemetry", "export", "--final"); err != nil {
		t.Fatalf("restart #2 telemetry export --final failed: %v\n%s", err, out)
	}
	pts3 := extractCollectorCostPoints(t, col)
	if len(pts3) != len(pts2) {
		t.Fatalf("restart #2 emitted %d new cost points, want 0", len(pts3)-len(pts2))
	}

	cursorsBefore2, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	cursorsStatBefore2, err := os.Stat(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}

	offlineOut2, err := runVerify(baseEnv, "exec", "--scratch", scratch, "--",
		"bin/factory", "costs", "--cwd", roundDir,
		"--pi-sessions", piSessionsBase, "--claude-projects", claudeProjectsBase)
	if err != nil {
		t.Fatalf("offline bin/factory costs (2.50) failed: %v\n%s", err, offlineOut2)
	}
	if gotTotal := parseCostsTotalCell(t, offlineOut2); gotTotal != "2.50" {
		t.Fatalf("offline costs Total after reopen = %q, want \"2.50\"\n%s", gotTotal, offlineOut2)
	}
	checkReadAttributed(0.30, 0.20, 2.00, 2.50)

	cursorsAfter2, err := os.ReadFile(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	cursorsStatAfter2, err := os.Stat(cursorsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cursorsBefore2, cursorsAfter2) || !cursorsStatBefore2.ModTime().Equal(cursorsStatAfter2.ModTime()) {
		t.Fatalf("cursors.json modified by offline costs / ReadAttributed (step 4)")
	}

	// Step 5: Save evidence, run verify-factory.sh cleanup, verify scratch removed and evidence preserved.
	evidenceFile := filepath.Join(evidence, "e2e-costs-2.50.md")
	if err := os.WriteFile(evidenceFile, []byte(offlineOut2), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runVerify(baseEnv, "cleanup", "--scratch", scratch, "--evidence", evidence); err != nil {
		t.Fatalf("verify-factory cleanup failed: %v\n%s", err, out)
	}
	cleaned = true
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Fatalf("scratch directory still exists after cleanup: %v", err)
	}
	if got, err := os.ReadFile(evidenceFile); err != nil || !strings.Contains(string(got), "| Total |") {
		t.Fatalf("evidence file not preserved after cleanup: err=%v", err)
	}
}
