package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

type parityRequest struct {
	Path string         `json:"path"`
	Body map[string]any `json:"body"`
}

type allowedDiffEntry struct {
	ID       string              `json:"id"`
	Decision string              `json:"decision"`
	Scope    map[string][]string `json:"scope"`
}

type parityAllowlist struct {
	entries               []allowedDiffEntry
	allowSDKLanguage      bool
	allowEventLogTimes    bool
	allowBoardLogText     bool
	itemPhaseWaivedFields map[string]bool
	rootSpanWaivedFields  map[string]bool
	eventGaugeNames       map[string]bool
	boardLogEvents        map[string]bool
	boardLogWaivedAttrs   map[string]bool
}

func loadParityAllowlist(t testing.TB, path string) *parityAllowlist {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read allowlist %s: %v", path, err)
	}
	var entries []allowedDiffEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("parse allowlist %s: %v", path, err)
	}
	al := &parityAllowlist{
		entries:               entries,
		itemPhaseWaivedFields: map[string]bool{},
		rootSpanWaivedFields:  map[string]bool{},
		eventGaugeNames:       map[string]bool{},
		boardLogEvents:        map[string]bool{},
		boardLogWaivedAttrs:   map[string]bool{},
	}
	for _, e := range entries {
		if e.ID == "sdk-language" {
			for _, k := range e.Scope["resource"] {
				if k == "telemetry.sdk.language" {
					al.allowSDKLanguage = true
				}
			}
		}
		if e.ID == "event-log-timestamps" {
			al.allowEventLogTimes = true
			for _, f := range e.Scope["item_phase_span"] {
				al.itemPhaseWaivedFields[f] = true
			}
			for _, f := range e.Scope["root_span"] {
				al.rootSpanWaivedFields[f] = true
			}
			for _, g := range e.Scope["event_derived_gauges"] {
				al.eventGaugeNames[g] = true
			}
			for _, b := range e.Scope["board_logs"] {
				al.boardLogEvents[b] = true
			}
		}
		if e.ID == "board-log-structured-text" {
			al.allowBoardLogText = true
			for _, attr := range e.Scope["board_log_attrs"] {
				al.boardLogWaivedAttrs[attr] = true
			}
		}
	}
	return al
}

func loadParityBaseline(t testing.TB, path string) []parityRequest {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read baseline %s: %v", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var reqs []parityRequest
	if err := dec.Decode(&reqs); err != nil {
		t.Fatalf("decode baseline %s: %v", path, err)
	}
	return reqs
}

func parityTestdataDir(t testing.TB) string {
	t.Helper()
	return filepath.Join(otelRepoRoot(t), "internal", "cli", "testdata", "telemetry-parity")
}

func parityRuntimeSecrets() (bearer, sk string) {
	body := "abcdefghijklmnopqrstuvwxyz0123456789"
	return "Bearer qa" + "zwsx" + body, "s" + "k-" + body
}

func expandParityTemplate(t testing.TB, src, factoryDir, homeDir string) string {
	t.Helper()
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read template %s: %v", src, err)
	}
	secBearer, secKey := parityRuntimeSecrets()
	return strings.NewReplacer(
		"{{FACTORY}}", factoryDir,
		"{{HOME}}", homeDir,
		"{{SECRET_BEARER}}", secBearer,
		"{{SECRET_KEY}}", secKey,
	).Replace(string(raw))
}

func materializeParityGitCommit(t testing.TB, roundDir, factoryDir, rootDir string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(roundDir, "git-commit.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Repo          string            `json:"repo"`
		Branch        string            `json:"branch"`
		Worktree      string            `json:"worktree"`
		AuthorName    string            `json:"author_name"`
		AuthorEmail   string            `json:"author_email"`
		BaseDate      string            `json:"base_date"`
		BaseFiles     map[string]string `json:"base_files"`
		CommitDate    string            `json:"commit_date"`
		CommitMessage string            `json:"commit_message"`
		CommitFiles   map[string]string `json:"commit_files"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(rootDir, "repos", spec.Repo+".git")
	wt := filepath.Join(factoryDir, spec.Worktree)
	if err := os.MkdirAll(filepath.Dir(bare), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit := func(cwd, dateStr string, args ...string) {
		cmd := exec.Command("git", append([]string{"-C", cwd}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME="+spec.AuthorName,
			"GIT_AUTHOR_EMAIL="+spec.AuthorEmail,
			"GIT_COMMITTER_NAME="+spec.AuthorName,
			"GIT_COMMITTER_EMAIL="+spec.AuthorEmail,
			"GIT_AUTHOR_DATE="+dateStr,
			"GIT_COMMITTER_DATE="+dateStr,
			"GIT_CONFIG_NOSYSTEM=1",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v in %s: %v\n%s", args, cwd, err, out)
		}
	}
	runGit(rootDir, spec.BaseDate, "init", "--bare", "-q", "-b", "main", bare)
	runGit(rootDir, spec.BaseDate, "clone", "-q", bare, wt)
	runGit(wt, spec.BaseDate, "checkout", "-q", "-b", "main")
	for rel, content := range spec.BaseFiles {
		p := filepath.Join(wt, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(wt, spec.BaseDate, "add", ".")
	runGit(wt, spec.BaseDate, "commit", "-q", "-m", "initial")
	runGit(wt, spec.BaseDate, "push", "-q", "origin", "main")
	runGit(wt, spec.CommitDate, "checkout", "-q", "-b", spec.Branch)
	for rel, content := range spec.CommitFiles {
		p := filepath.Join(wt, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(wt, spec.CommitDate, "add", ".")
	runGit(wt, spec.CommitDate, "commit", "-q", "-m", spec.CommitMessage)
}

func runGoParityRound(t *testing.T, captureMode string) ([]parityRequest, string) {
	t.Helper()
	tdDir := parityTestdataDir(t)
	roundDir := filepath.Join(tdDir, "round")

	root := t.TempDir()
	home := filepath.Join(root, "home")
	claudeDir := filepath.Join(root, "claude")
	factory := filepath.Join(root, "factory")
	for _, d := range []string{
		home, claudeDir,
		filepath.Join(factory, "bin"),
		filepath.Join(factory, "board"),
		filepath.Join(factory, "state", "telemetry"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	clearTelemetryEnv(t)
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", claudeDir)
	t.Setenv("TZ", "UTC")
	t.Setenv("NO_PROXY", "127.0.0.1")
	for _, k := range []string{
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY",
		"http_proxy", "https_proxy", "all_proxy",
		"HERDR_PANE_ID", "HERDR_ENV",
	} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}

	col := telemetrytest.NewCollector(t)

	// Copy static round files.
	for _, rel := range []string{"team.tsv", "state/origin", "state/panes.tsv", "board/events.jsonl"} {
		data, err := os.ReadFile(filepath.Join(roundDir, rel))
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(factory, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Write factory.env with collector endpoint and capture mode.
	envRaw, err := os.ReadFile(filepath.Join(roundDir, "factory.env"))
	if err != nil {
		t.Fatal(err)
	}
	var envLines []string
	envLines = append(envLines, strings.TrimSpace(string(envRaw)))
	envLines = append(envLines, fmt.Sprintf("OTEL_EXPORTER_OTLP_ENDPOINT=%q", col.URL))
	if captureMode == "full" {
		envLines = append(envLines, `FACTORY_OTEL_CAPTURE="full"`)
	}
	if err := os.WriteFile(filepath.Join(factory, "factory.env"), []byte(strings.Join(envLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	telemetrytest.Yes(t, factory, col.URL, captureMode)

	// Materialize git commit worktree.
	materializeParityGitCommit(t, roundDir, factory, root)

	// Materialize spool and session templates.
	spoolData := expandParityTemplate(t, filepath.Join(roundDir, "state", "telemetry", "events.jsonl.tmpl"), factory, home)
	if err := os.WriteFile(filepath.Join(factory, "state", "telemetry", "events.jsonl"), []byte(spoolData), 0o644); err != nil {
		t.Fatal(err)
	}

	piDir := piSessionDir(t, home, factory)
	piData := expandParityTemplate(t, filepath.Join(roundDir, "sessions", "pi", "s1.jsonl.tmpl"), factory, home)
	if err := os.WriteFile(filepath.Join(piDir, "s1.jsonl"), []byte(piData), 0o644); err != nil {
		t.Fatal(err)
	}

	ccDir := filepath.Join(claudeDir, "projects", claudeSlug(factory))
	if err := os.MkdirAll(ccDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ccData := expandParityTemplate(t, filepath.Join(roundDir, "sessions", "claude", "c1.jsonl.tmpl"), factory, home)
	if err := os.WriteFile(filepath.Join(ccDir, "c1.jsonl"), []byte(ccData), 0o644); err != nil {
		t.Fatal(err)
	}

	// Run Go exporter: export then export --final.
	fixedNow := func() time.Time { return time.Unix(1795170200, 0).UTC() }
	exe := filepath.Join(factory, "bin", "factory")
	for _, args := range [][]string{
		{"telemetry", "export", "--factory", factory},
		{"telemetry", "export", "--final", "--factory", factory},
	} {
		var stdout, stderr bytes.Buffer
		rc := cli.Main(cli.Env{
			Args:   args,
			Stdout: &stdout,
			Stderr: &stderr,
			Stdin:  strings.NewReader(""),
			Exe:    exe,
			Now:    fixedNow,
			Zone:   time.UTC,
		})
		if rc != 0 {
			t.Fatalf("go %v rc=%d\nstdout=%s\nstderr=%s", args, rc, stdout.String(), stderr.String())
		}
	}

	var out []parityRequest
	for _, r := range col.Requests() {
		out = append(out, parityRequest{Path: r.Path, Body: r.Body})
	}
	return out, otelOracleRoundID(t, factory, "parity-round")
}

// Independent board/events.jsonl oracle for Go-side invariants under event-log-timestamps.

type parityPhaseExpect struct {
	Item      string
	Phase     string
	NextPhase string
	StartNano uint64
	EndNano   uint64
	SpanID    string
}

type parityBoardLogExpect struct {
	Key               string
	TimeNano          uint64
	Phase             string
	SpanID            string
	WaitSeconds       *int64
	ResolutionSeconds *int64
	ExpectedText      *string
}

type parityBoardOracle struct {
	Phases          map[string]parityPhaseExpect // key: item + ":" + phase
	Logs            map[string]parityBoardLogExpect
	EventGaugeTimes map[string]map[uint64]bool // metric -> set of valid board/events.jsonl event timestamps
}

func buildParityBoardOracle(t testing.TB, eventsPath, goRoundID string) *parityBoardOracle {
	t.Helper()
	raw, err := os.ReadFile(eventsPath)
	if err != nil {
		t.Fatalf("read %s: %v", eventsPath, err)
	}
	type evRow struct {
		Seq   int            `json:"seq"`
		At    string         `json:"at"`
		Actor string         `json:"actor"`
		Type  string         `json:"type"`
		Item  *string        `json:"item"`
		Ref   *int           `json:"ref"`
		Data  map[string]any `json:"data"`
	}
	var events []evRow
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		var e evRow
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		if err := dec.Decode(&e); err != nil {
			t.Fatalf("decode event %q: %v", line, err)
		}
		events = append(events, e)
	}

	parseNano := func(at string) uint64 {
		ts, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			t.Fatalf("parse timestamp %q: %v", at, err)
		}
		return uint64(ts.UnixNano())
	}
	stepToPhase := func(step string) string {
		switch step {
		case "round0":
			return "round_0"
		default:
			return strings.ReplaceAll(step, " ", "_")
		}
	}

	oracle := &parityBoardOracle{
		Phases: map[string]parityPhaseExpect{},
		Logs:   map[string]parityBoardLogExpect{},
		EventGaugeTimes: map[string]map[uint64]bool{
			"factory.items":                  {},
			"factory.questions.blocking":     {},
			"factory.questions.non_blocking": {},
		},
	}

	curPhase := map[string]string{}
	curEnter := map[string]uint64{}
	qAskedNano := map[string]uint64{}
	qItem := map[string]string{}
	findingOpenNano := map[string]uint64{}

	for _, ev := range events {
		ns := parseNano(ev.At)
		item := ""
		if ev.Item != nil {
			item = *ev.Item
		}
		switch ev.Type {
		case "log.opened":
			oracle.EventGaugeTimes["factory.questions.blocking"][ns] = true
			oracle.EventGaugeTimes["factory.questions.non_blocking"][ns] = true
		case "item.added":
			curPhase[item] = "queued"
			curEnter[item] = ns
			oracle.EventGaugeTimes["factory.items"][ns] = true
		case "item.assigned":
			step, _ := ev.Data["step"].(string)
			next := stepToPhase(step)
			if prev, ok := curPhase[item]; ok && prev != next {
				enter := curEnter[item]
				oracle.Phases[item+":"+prev] = parityPhaseExpect{
					Item:      item,
					Phase:     prev,
					NextPhase: next,
					StartNano: enter,
					EndNano:   ns,
					SpanID:    otelOraclePhaseSpanID(goRoundID, item, enter, prev),
				}
				curPhase[item] = next
				curEnter[item] = ns
				oracle.EventGaugeTimes["factory.items"][ns] = true
			}
		case "question.asked":
			num := fmt.Sprint(ev.Data["number"])
			qAskedNano[num] = ns
			qItem[num] = item
			blocking, _ := ev.Data["blocking"].(bool)
			if blocking {
				oracle.EventGaugeTimes["factory.questions.blocking"][ns] = true
			} else {
				oracle.EventGaugeTimes["factory.questions.non_blocking"][ns] = true
			}
			ph := curPhase[item]
			sid := ""
			if item != "" && ph != "" {
				sid = otelOraclePhaseSpanID(goRoundID, item, curEnter[item], ph)
			}
			qText, _ := ev.Data["question"].(string)
			oracle.Logs["operator.question#"+num] = parityBoardLogExpect{
				Key:          "operator.question#" + num,
				TimeNano:     ns,
				Phase:        ph,
				SpanID:       sid,
				ExpectedText: &qText,
			}
		case "question.answered":
			num := fmt.Sprint(ev.Data["number"])
			qIt := qItem[num]
			oracle.EventGaugeTimes["factory.questions.blocking"][ns] = true
			oracle.EventGaugeTimes["factory.questions.non_blocking"][ns] = true
			ph := curPhase[qIt]
			sid := ""
			if qIt != "" && ph != "" {
				sid = otelOraclePhaseSpanID(goRoundID, qIt, curEnter[qIt], ph)
			}
			ws := int64((ns - qAskedNano[num]) / 1_000_000_000)
			aText, _ := ev.Data["answer"].(string)
			oracle.Logs["operator.decision#"+num] = parityBoardLogExpect{
				Key:          "operator.decision#" + num,
				TimeNano:     ns,
				Phase:        ph,
				SpanID:       sid,
				WaitSeconds:  &ws,
				ExpectedText: &aText,
			}
		case "decision":
			dText, _ := ev.Data["decision"].(string)
			oracle.Logs["operator.decision#bare"] = parityBoardLogExpect{
				Key:          "operator.decision#bare",
				TimeNano:     ns,
				Phase:        "",
				SpanID:       "",
				ExpectedText: &dText,
			}
		case "review.round":
			ph := curPhase[item]
			sid := ""
			if item != "" && ph != "" {
				sid = otelOraclePhaseSpanID(goRoundID, item, curEnter[item], ph)
			}
			if findings, ok := ev.Data["findings"].([]any); ok {
				for _, rawF := range findings {
					fm, _ := rawF.(map[string]any)
					fid, _ := fm["id"].(string)
					if fid != "" {
						findingOpenNano[item+":"+fid] = ns
						oracle.Logs["review.finding.opened#"+fid] = parityBoardLogExpect{
							Key:      "review.finding.opened#" + fid,
							TimeNano: ns,
							Phase:    ph,
							SpanID:   sid,
						}
					}
				}
			}
			if closes, ok := ev.Data["closes"].([]any); ok {
				for _, rawC := range closes {
					fid, _ := rawC.(string)
					if fid != "" {
						rs := int64((ns - findingOpenNano[item+":"+fid]) / 1_000_000_000)
						oracle.Logs["review.finding.closed#"+fid] = parityBoardLogExpect{
							Key:               "review.finding.closed#" + fid,
							TimeNano:          ns,
							Phase:             ph,
							SpanID:            sid,
							ResolutionSeconds: &rs,
						}
					}
				}
			}
		case "signal":
			oracle.Logs["retro.signal"] = parityBoardLogExpect{
				Key:      "retro.signal",
				TimeNano: ns,
				Phase:    "",
				SpanID:   "",
			}
		}
	}
	return oracle
}

func expectedHostArchForOracle() string {
	switch strings.ToLower(runtime.GOARCH) {
	case "x86_64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	case "386", "i386", "i686":
		return "x86"
	case "arm", "armv7l":
		return "arm32"
	case "ppc64le":
		return "ppc64"
	default:
		return strings.ToLower(runtime.GOARCH)
	}
}

type parityOpts struct {
	GoRoundID    string
	SkillVersion string
	CaptureMode  string // "metadata" or "full"
	Allow        *parityAllowlist
	BoardOracle  *parityBoardOracle
	CheckSection string // "", "resources", "topology", "all"
}

type extractedSignal struct {
	resources []map[string]map[string]any
	scopes    []string
	spans     []map[string]any
	logs      []map[string]any
	metrics   []map[string]any
}

func extractParitySignals(reqs []parityRequest) extractedSignal {
	var out extractedSignal
	for _, r := range reqs {
		if r.Body == nil {
			continue
		}
		for _, pair := range []struct{ top, scope, inner string }{
			{"resourceSpans", "scopeSpans", "spans"},
			{"resourceLogs", "scopeLogs", "logRecords"},
			{"resourceMetrics", "scopeMetrics", "metrics"},
		} {
			tops, _ := r.Body[pair.top].([]any)
			for _, tRaw := range tops {
				tObj, _ := tRaw.(map[string]any)
				if res, ok := tObj["resource"].(map[string]any); ok {
					out.resources = append(out.resources, telemetrytest.AttrMap(res["attributes"]))
				}
				scopes, _ := tObj[pair.scope].([]any)
				for _, sRaw := range scopes {
					sObj, _ := sRaw.(map[string]any)
					if sc, ok := sObj["scope"].(map[string]any); ok {
						name, _ := sc["name"].(string)
						out.scopes = append(out.scopes, name)
					} else {
						out.scopes = append(out.scopes, "")
					}
					inners, _ := sObj[pair.inner].([]any)
					for _, iRaw := range inners {
						item, _ := iRaw.(map[string]any)
						switch pair.inner {
						case "spans":
							out.spans = append(out.spans, item)
						case "logRecords":
							out.logs = append(out.logs, item)
						case "metrics":
							out.metrics = append(out.metrics, item)
						}
					}
				}
			}
		}
	}
	return out
}

func otlpValueEqual(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok {
			return false
		}
		switch k {
		case "stringValue", "intValue":
			if fmt.Sprint(va) != fmt.Sprint(vb) {
				return false
			}
		case "boolValue":
			ba, ok1 := va.(bool)
			bb, ok2 := vb.(bool)
			if !ok1 || !ok2 || ba != bb {
				return false
			}
		case "doubleValue":
			fa, ok1 := toFloat64(va)
			fb, ok2 := toFloat64(vb)
			if !ok1 || !ok2 || math.Abs(fa-fb) > 1e-12 {
				return false
			}
		case "arrayValue":
			ma, _ := va.(map[string]any)
			mb, _ := vb.(map[string]any)
			la, _ := ma["values"].([]any)
			lb, _ := mb["values"].([]any)
			if len(la) != len(lb) {
				return false
			}
			for i := range la {
				ea, _ := la[i].(map[string]any)
				eb, _ := lb[i].(map[string]any)
				if !otlpValueEqual(ea, eb) {
					return false
				}
			}
		default:
			ja, _ := json.Marshal(va)
			jb, _ := json.Marshal(vb)
			if !bytes.Equal(ja, jb) {
				return false
			}
		}
	}
	return true
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	default:
		return 0, false
	}
}

func toInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	case float64:
		return int64(x), float64(int64(x)) == x
	case int:
		return int64(x), true
	case int64:
		return x, true
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func parseUint64Str(v any) (uint64, bool) {
	s, ok := v.(string)
	if !ok {
		return 0, false
	}
	u, err := strconv.ParseUint(s, 10, 64)
	return u, err == nil
}

func sortedKeys(m map[string]map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func canonicalAttrSig(raw any) string {
	am := telemetrytest.AttrMap(raw)
	keys := sortedKeys(am)
	var parts []string
	for _, k := range keys {
		b, _ := json.Marshal(am[k])
		parts = append(parts, k+"="+string(b))
	}
	return strings.Join(parts, "|")
}

func spanLogicalKey(sp map[string]any) string {
	name, _ := sp["name"].(string)
	am := telemetrytest.AttrMap(sp["attributes"])
	switch name {
	case "factory.round", "factory.item", "walden.approve", "delivery.preflight", "agent.compaction":
		return name
	case "lock.run":
		return name + "#" + otelAttrStr(am, "lock.resource")
	case "item.phase":
		return name + "#" + otelAttrStr(am, "factory.item.id") + ":" + otelAttrStr(am, "factory.item.phase")
	case "agent.session", "agent.turn", "gen_ai.chat", "agent.tool_call":
		// Deterministic session spanId uniquely identifies each session span across both exporters.
		sid, _ := sp["spanId"].(string)
		return name + "#" + sid
	default:
		return name + "#" + canonicalAttrSig(sp["attributes"])
	}
}

func logLogicalKey(lr map[string]any) string {
	am := telemetrytest.AttrMap(lr["attributes"])
	ev := otelAttrStr(am, "event.name")
	switch ev {
	case "operator.question":
		return ev + "#" + otelAttrStr(am, "operator.question.number")
	case "operator.decision":
		if num := otelAttrStr(am, "operator.question.number"); num != "" {
			return ev + "#" + num
		}
		return ev + "#bare"
	case "review.finding.opened", "review.finding.closed":
		return ev + "#" + otelAttrStr(am, "review.finding.id")
	case "lock.incident":
		return ev + "#" + otelAttrStr(am, "lock.resource")
	default:
		return ev
	}
}

func compareAttrMaps(label string, pyAttrs, goAttrs map[string]map[string]any, waived map[string]bool) []string {
	var diffs []string
	allKeys := map[string]bool{}
	for k := range pyAttrs {
		allKeys[k] = true
	}
	for k := range goAttrs {
		allKeys[k] = true
	}
	var keys []string
	for k := range allKeys {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if waived != nil && waived[k] {
			continue
		}
		pv, hasP := pyAttrs[k]
		gv, hasG := goAttrs[k]
		if hasP && !hasG {
			diffs = append(diffs, fmt.Sprintf("%s: missing Go attribute %q (python=%v)", label, k, pv))
			continue
		}
		if !hasP && hasG {
			diffs = append(diffs, fmt.Sprintf("%s: unexpected Go attribute %q (go=%v)", label, k, gv))
			continue
		}
		if !otlpValueEqual(pv, gv) {
			diffs = append(diffs, fmt.Sprintf("%s: attribute %q differs: python=%v go=%v", label, k, pv, gv))
		}
	}
	return diffs
}

func compareParity(pyReqs, goReqs []parityRequest, opts parityOpts) []string {
	var diffs []string
	py := extractParitySignals(pyReqs)
	goSig := extractParitySignals(goReqs)

	if len(py.resources) == 0 {
		return []string{"python baseline has zero resources"}
	}
	if len(goSig.resources) == 0 {
		return []string{"go output has zero resources"}
	}

	section := opts.CheckSection
	if section == "" {
		section = "all"
	}

	// ---- Step 1: Resource & Scope parity (R8.AC1) ----
	if section == "resources" || section == "all" {
		for i, sc := range goSig.scopes {
			if sc != "walden-agentic-factory" {
				diffs = append(diffs, fmt.Sprintf("go scope[%d].name = %q, want walden-agentic-factory", i, sc))
			}
		}
		for i, sc := range py.scopes {
			if sc != "walden-agentic-factory" {
				diffs = append(diffs, fmt.Sprintf("python scope[%d].name = %q, want walden-agentic-factory", i, sc))
			}
		}

		pyRes := py.resources[0]
		pyKeys := sortedKeys(pyRes)
		wantOS := strings.ToLower(runtime.GOOS)
		wantArch := expectedHostArchForOracle()

		runBound := map[string]string{
			"factory.round.id":      opts.GoRoundID,
			"os.type":               wantOS,
			"host.arch":             wantArch,
			"service.version":       opts.SkillVersion,
			"telemetry.sdk.version": opts.SkillVersion,
		}

		for idx, gRes := range goSig.resources {
			goKeys := sortedKeys(gRes)
			if strings.Join(pyKeys, ",") != strings.Join(goKeys, ",") {
				diffs = append(diffs, fmt.Sprintf("resource[%d]: key set differs: python=%v go=%v", idx, pyKeys, goKeys))
			}
			for _, k := range pyKeys {
				gv, hasG := gRes[k]
				if !hasG {
					continue
				}
				if wantVal, isRB := runBound[k]; isRB {
					gotVal := otelAttrStr(gRes, k)
					if gotVal != wantVal {
						diffs = append(diffs, fmt.Sprintf("resource[%d]: run-bound %q = %q, want %q", idx, k, gotVal, wantVal))
					}
					continue
				}
				if k == "telemetry.sdk.language" && opts.Allow != nil && opts.Allow.allowSDKLanguage {
					pyLang := otelAttrStr(pyRes, k)
					goLang := otelAttrStr(gRes, k)
					if pyLang != "python" || goLang != "go" {
						diffs = append(diffs, fmt.Sprintf("resource[%d]: telemetry.sdk.language py=%q go=%q, want python/go", idx, pyLang, goLang))
					}
					continue
				}
				if !otlpValueEqual(pyRes[k], gv) {
					diffs = append(diffs, fmt.Sprintf("resource[%d]: attribute %q differs: python=%v go=%v", idx, k, pyRes[k], gv))
				}
			}
		}
	}

	if section == "resources" {
		return diffs
	}

	// Trace ID maps for logical trace resolution.
	pyRoundID := otelAttrStr(py.resources[0], "factory.round.id")
	pyTraceRound := otelOracleTraceID(pyRoundID, "")
	pyTraceA := otelOracleTraceID(pyRoundID, "A")
	goTraceRound := otelOracleTraceID(opts.GoRoundID, "")
	goTraceA := otelOracleTraceID(opts.GoRoundID, "A")

	logicalTrace := func(tid, rTrace, aTrace string) string {
		switch tid {
		case rTrace:
			return "round"
		case aTrace:
			return "item:A"
		default:
			return "unknown:" + tid
		}
	}

	// ---- Step 2: Names, trace/parent/link topology, and spanIds (R8.AC2) ----
	pySpanNames := multisetOf(py.spans, func(m map[string]any) string { s, _ := m["name"].(string); return s })
	goSpanNames := multisetOf(goSig.spans, func(m map[string]any) string { s, _ := m["name"].(string); return s })
	diffs = append(diffs, compareMultisets("span names", pySpanNames, goSpanNames)...)

	pyLogNames := multisetOf(py.logs, func(m map[string]any) string {
		return otelAttrStr(telemetrytest.AttrMap(m["attributes"]), "event.name")
	})
	goLogNames := multisetOf(goSig.logs, func(m map[string]any) string {
		return otelAttrStr(telemetrytest.AttrMap(m["attributes"]), "event.name")
	})
	diffs = append(diffs, compareMultisets("log event.name", pyLogNames, goLogNames)...)

	pyMetricSet := map[string]bool{}
	goMetricSet := map[string]bool{}
	for _, m := range py.metrics {
		if n, _ := m["name"].(string); n != "" {
			pyMetricSet[n] = true
		}
	}
	for _, m := range goSig.metrics {
		if n, _ := m["name"].(string); n != "" {
			goMetricSet[n] = true
		}
	}
	for n := range pyMetricSet {
		if !goMetricSet[n] {
			diffs = append(diffs, fmt.Sprintf("metric missing in Go: %s", n))
		}
	}
	for n := range goMetricSet {
		if !pyMetricSet[n] {
			diffs = append(diffs, fmt.Sprintf("unexpected extra metric in Go: %s", n))
		}
	}

	// Index spans by spanId and logical key.
	pySpanByID := map[string]map[string]any{}
	goSpanByID := map[string]map[string]any{}
	pySpanByKey := map[string]map[string]any{}
	goSpanByKey := map[string]map[string]any{}
	for _, sp := range py.spans {
		if sid, _ := sp["spanId"].(string); sid != "" {
			pySpanByID[sid] = sp
		}
		pySpanByKey[spanLogicalKey(sp)] = sp
	}
	for _, sp := range goSig.spans {
		if sid, _ := sp["spanId"].(string); sid != "" {
			goSpanByID[sid] = sp
		}
		goSpanByKey[spanLogicalKey(sp)] = sp
	}

	// Verify Go root spanIds against independent RoundSpanID / ItemSpanID formulas.
	if rSp, ok := goSpanByKey["factory.round"]; ok {
		want := otelOracleRoundSpanID(opts.GoRoundID)
		if got, _ := rSp["spanId"].(string); got != want {
			diffs = append(diffs, fmt.Sprintf("go factory.round spanId = %q, want RoundSpanID %q", got, want))
		}
	}
	if iSp, ok := goSpanByKey["factory.item"]; ok {
		want := otelOracleItemSpanID(opts.GoRoundID, "A")
		if got, _ := iSp["spanId"].(string); got != want {
			diffs = append(diffs, fmt.Sprintf("go factory.item spanId = %q, want ItemSpanID %q", got, want))
		}
	}

	logicalParent := func(sp map[string]any, byID map[string]map[string]any) string {
		pid, _ := sp["parentSpanId"].(string)
		if pid == "" {
			return ""
		}
		if p, ok := byID[pid]; ok {
			return spanLogicalKey(p)
		}
		return "missing-parent:" + pid
	}
	logicalLinks := func(sp map[string]any, byID map[string]map[string]any, rTrace, aTrace string) []string {
		raw, _ := sp["links"].([]any)
		var out []string
		for _, item := range raw {
			lm, _ := item.(map[string]any)
			tid, _ := lm["traceId"].(string)
			sid, _ := lm["spanId"].(string)
			target := "unknown-span:" + sid
			if tgt, ok := byID[sid]; ok {
				target = spanLogicalKey(tgt)
			}
			out = append(out, logicalTrace(tid, rTrace, aTrace)+"/"+target)
		}
		sort.Strings(out)
		return out
	}

	// Compare span keys, logical traces, logical parents, links, and deterministic session spanIds.
	allSpanKeys := unionKeys(pySpanByKey, goSpanByKey)
	sessionSpanNames := map[string]bool{
		"agent.session": true, "agent.turn": true, "gen_ai.chat": true,
		"agent.tool_call": true, "agent.compaction": true,
	}
	for _, k := range allSpanKeys {
		ps, hasP := pySpanByKey[k]
		gs, hasG := goSpanByKey[k]
		if hasP && !hasG {
			diffs = append(diffs, fmt.Sprintf("span %q missing in Go", k))
			continue
		}
		if !hasP && hasG {
			diffs = append(diffs, fmt.Sprintf("span %q unexpected in Go", k))
			continue
		}
		pt := logicalTrace(strField(ps, "traceId"), pyTraceRound, pyTraceA)
		gt := logicalTrace(strField(gs, "traceId"), goTraceRound, goTraceA)
		if pt != gt {
			diffs = append(diffs, fmt.Sprintf("span %q trace differs: python=%s go=%s", k, pt, gt))
		}
		pp := logicalParent(ps, pySpanByID)
		gp := logicalParent(gs, goSpanByID)
		if pp != gp {
			diffs = append(diffs, fmt.Sprintf("span %q parent differs: python=%s go=%s", k, pp, gp))
		}
		pl := logicalLinks(ps, pySpanByID, pyTraceRound, pyTraceA)
		gl := logicalLinks(gs, goSpanByID, goTraceRound, goTraceA)
		if strings.Join(pl, ",") != strings.Join(gl, ",") {
			diffs = append(diffs, fmt.Sprintf("span %q links differ: python=%v go=%v", k, pl, gl))
		}
		if sessionSpanNames[strField(gs, "name")] {
			if strField(ps, "spanId") != strField(gs, "spanId") {
				diffs = append(diffs, fmt.Sprintf("session span %q spanId differs: python=%s go=%s", k, strField(ps, "spanId"), strField(gs, "spanId")))
			}
		}
	}

	// Verify log logical trace and spanId binding (lock.incident, board logs, non-span-bound logs).
	pyLogByKey := map[string]map[string]any{}
	goLogByKey := map[string]map[string]any{}
	for _, lr := range py.logs {
		pyLogByKey[logLogicalKey(lr)] = lr
	}
	for _, lr := range goSig.logs {
		goLogByKey[logLogicalKey(lr)] = lr
	}

	goLockRunSpanID := ""
	if lrSp, ok := goSpanByKey["lock.run#suite"]; ok {
		goLockRunSpanID = strField(lrSp, "spanId")
	}
	nonSpanBoundLogs := map[string]bool{
		"operator.notify":        true,
		"agent.lifecycle":        true,
		"round.closed":           true,
		"factory.attention":      true,
		"factory.git.commit":     true,
		"retro.signal":           true,
		"operator.decision#bare": true,
	}

	allLogKeys := unionKeys(pyLogByKey, goLogByKey)
	for _, k := range allLogKeys {
		pl, hasP := pyLogByKey[k]
		gl, hasG := goLogByKey[k]
		if hasP && !hasG {
			diffs = append(diffs, fmt.Sprintf("log %q missing in Go", k))
			continue
		}
		if !hasP && hasG {
			diffs = append(diffs, fmt.Sprintf("log %q unexpected in Go", k))
			continue
		}
		pt := logicalTrace(strField(pl, "traceId"), pyTraceRound, pyTraceA)
		gt := logicalTrace(strField(gl, "traceId"), goTraceRound, goTraceA)
		if pt != gt {
			diffs = append(diffs, fmt.Sprintf("log %q trace differs: python=%s go=%s", k, pt, gt))
		}
		goSID := strField(gl, "spanId")
		if strings.HasPrefix(k, "lock.incident#") {
			if goSID == "" || goSID != goLockRunSpanID {
				diffs = append(diffs, fmt.Sprintf("log %q spanId = %q, want lock.run spanId %q", k, goSID, goLockRunSpanID))
			}
		} else if nonSpanBoundLogs[k] {
			if goSID != "" {
				diffs = append(diffs, fmt.Sprintf("non-span-bound log %q has non-empty spanId %q", k, goSID))
			}
		} else if opts.BoardOracle != nil {
			if exp, ok := opts.BoardOracle.Logs[k]; ok {
				if goSID != exp.SpanID {
					diffs = append(diffs, fmt.Sprintf("board log %q spanId = %q, want Go item.phase spanId %q", k, goSID, exp.SpanID))
				}
			}
		}
	}

	if section == "topology" {
		return diffs
	}

	// ---- Step 3: Deep record parity (R8.AC3) + Go-side board/events.jsonl invariants ----

	// Compute Go non-root extents for root span invariant checks.
	var itemMinStart, itemMaxEnd uint64
	var roundMinStart, roundMaxEnd uint64
	for _, gs := range goSig.spans {
		name := strField(gs, "name")
		if name == "factory.item" || name == "factory.round" {
			continue
		}
		s, okS := parseUint64Str(gs["startTimeUnixNano"])
		e, okE := parseUint64Str(gs["endTimeUnixNano"])
		if !okS || !okE {
			continue
		}
		if roundMinStart == 0 || s < roundMinStart {
			roundMinStart = s
		}
		if e > roundMaxEnd {
			roundMaxEnd = e
		}
		if strField(gs, "traceId") == goTraceA {
			if itemMinStart == 0 || s < itemMinStart {
				itemMinStart = s
			}
			if e > itemMaxEnd {
				itemMaxEnd = e
			}
		}
	}

	// Compare every span in detail.
	for _, k := range allSpanKeys {
		ps, hasP := pySpanByKey[k]
		gs, hasG := goSpanByKey[k]
		if !hasP || !hasG {
			continue
		}
		name := strField(gs, "name")

		// Kind must be 1 and match Python.
		pk, _ := toInt64(ps["kind"])
		gk, _ := toInt64(gs["kind"])
		if gk != 1 || pk != gk {
			diffs = append(diffs, fmt.Sprintf("span %q kind differs: python=%v go=%v (want 1)", k, ps["kind"], gs["kind"]))
		}

		// Status code and message.
		pSt, _ := ps["status"].(map[string]any)
		gSt, _ := gs["status"].(map[string]any)
		pCode, _ := toInt64(pSt["code"])
		gCode, _ := toInt64(gSt["code"])
		if pCode != gCode {
			diffs = append(diffs, fmt.Sprintf("span %q status.code differs: python=%d go=%d", k, pCode, gCode))
		}
		if strField(pSt, "message") != strField(gSt, "message") {
			diffs = append(diffs, fmt.Sprintf("span %q status.message differs: python=%q go=%q", k, strField(pSt, "message"), strField(gSt, "message")))
		}

		// Timestamps and waived Go-side invariants.
		switch name {
		case "item.phase":
			waived := opts.Allow != nil && opts.Allow.allowEventLogTimes
			if !waived {
				if strField(ps, "startTimeUnixNano") != strField(gs, "startTimeUnixNano") {
					diffs = append(diffs, fmt.Sprintf("span %q startTimeUnixNano differs: python=%s go=%s", k, strField(ps, "startTimeUnixNano"), strField(gs, "startTimeUnixNano")))
				}
				if strField(ps, "endTimeUnixNano") != strField(gs, "endTimeUnixNano") {
					diffs = append(diffs, fmt.Sprintf("span %q endTimeUnixNano differs: python=%s go=%s", k, strField(ps, "endTimeUnixNano"), strField(gs, "endTimeUnixNano")))
				}
			} else if opts.BoardOracle != nil {
				am := telemetrytest.AttrMap(gs["attributes"])
				pKey := otelAttrStr(am, "factory.item.id") + ":" + otelAttrStr(am, "factory.item.phase")
				exp, ok := opts.BoardOracle.Phases[pKey]
				if !ok {
					diffs = append(diffs, fmt.Sprintf("go item.phase %q not in board/events.jsonl oracle", pKey))
				} else {
					gsStart, _ := parseUint64Str(gs["startTimeUnixNano"])
					gsEnd, _ := parseUint64Str(gs["endTimeUnixNano"])
					if gsStart != exp.StartNano {
						diffs = append(diffs, fmt.Sprintf("go item.phase %q startTimeUnixNano = %d, want board/events.jsonl %d", pKey, gsStart, exp.StartNano))
					}
					if gsEnd != exp.EndNano {
						diffs = append(diffs, fmt.Sprintf("go item.phase %q endTimeUnixNano = %d, want board/events.jsonl %d", pKey, gsEnd, exp.EndNano))
					}
					if strField(gs, "spanId") != exp.SpanID {
						diffs = append(diffs, fmt.Sprintf("go item.phase %q spanId = %q, want PhaseSpanID %q", pKey, strField(gs, "spanId"), exp.SpanID))
					}
					if seen, ok := otelAttrBool(am, "factory.item.phase.entry_seen"); !ok || !seen {
						diffs = append(diffs, fmt.Sprintf("go item.phase %q factory.item.phase.entry_seen = (%v,%v), want true", pKey, seen, ok))
					}
				}
			}
			var waiveAttrs map[string]bool
			if opts.Allow != nil && opts.Allow.itemPhaseWaivedFields["factory.item.phase.entry_seen"] {
				waiveAttrs = map[string]bool{"factory.item.phase.entry_seen": true}
			}
			diffs = append(diffs, compareAttrMaps("span "+k, telemetrytest.AttrMap(ps["attributes"]), telemetrytest.AttrMap(gs["attributes"]), waiveAttrs)...)

		case "factory.item", "factory.round":
			waived := opts.Allow != nil && opts.Allow.allowEventLogTimes && opts.Allow.rootSpanWaivedFields["startTimeUnixNano"]
			if !waived {
				if strField(ps, "startTimeUnixNano") != strField(gs, "startTimeUnixNano") {
					diffs = append(diffs, fmt.Sprintf("span %q startTimeUnixNano differs: python=%s go=%s", k, strField(ps, "startTimeUnixNano"), strField(gs, "startTimeUnixNano")))
				}
				if strField(ps, "endTimeUnixNano") != strField(gs, "endTimeUnixNano") {
					diffs = append(diffs, fmt.Sprintf("span %q endTimeUnixNano differs: python=%s go=%s", k, strField(ps, "endTimeUnixNano"), strField(gs, "endTimeUnixNano")))
				}
			} else {
				gsStart, _ := parseUint64Str(gs["startTimeUnixNano"])
				gsEnd, _ := parseUint64Str(gs["endTimeUnixNano"])
				wantS, wantE := roundMinStart, roundMaxEnd
				if name == "factory.item" {
					wantS, wantE = itemMinStart, itemMaxEnd
				}
				if gsStart != wantS || gsEnd != wantE {
					diffs = append(diffs, fmt.Sprintf("go root span %q extents [%d,%d] != [%d,%d]", k, gsStart, gsEnd, wantS, wantE))
				}
			}
			diffs = append(diffs, compareAttrMaps("span "+k, telemetrytest.AttrMap(ps["attributes"]), telemetrytest.AttrMap(gs["attributes"]), nil)...)

		default:
			if strField(ps, "startTimeUnixNano") != strField(gs, "startTimeUnixNano") {
				diffs = append(diffs, fmt.Sprintf("span %q startTimeUnixNano differs: python=%s go=%s", k, strField(ps, "startTimeUnixNano"), strField(gs, "startTimeUnixNano")))
			}
			if strField(ps, "endTimeUnixNano") != strField(gs, "endTimeUnixNano") {
				diffs = append(diffs, fmt.Sprintf("span %q endTimeUnixNano differs: python=%s go=%s", k, strField(ps, "endTimeUnixNano"), strField(gs, "endTimeUnixNano")))
			}
			diffs = append(diffs, compareAttrMaps("span "+k, telemetrytest.AttrMap(ps["attributes"]), telemetrytest.AttrMap(gs["attributes"]), nil)...)
		}
	}

	// Compare every log in detail.
	for _, k := range allLogKeys {
		pl, hasP := pyLogByKey[k]
		gl, hasG := goLogByKey[k]
		if !hasP || !hasG {
			continue
		}
		pAttrs := telemetrytest.AttrMap(pl["attributes"])
		gAttrs := telemetrytest.AttrMap(gl["attributes"])
		evName := otelAttrStr(gAttrs, "event.name")

		if strField(pl, "severityText") != strField(gl, "severityText") {
			diffs = append(diffs, fmt.Sprintf("log %q severityText differs: python=%q go=%q", k, strField(pl, "severityText"), strField(gl, "severityText")))
		}
		pSev, _ := toInt64(pl["severityNumber"])
		gSev, _ := toInt64(gl["severityNumber"])
		if pSev != gSev {
			diffs = append(diffs, fmt.Sprintf("log %q severityNumber differs: python=%d go=%d", k, pSev, gSev))
		}
		pBody, _ := pl["body"].(map[string]any)
		gBody, _ := gl["body"].(map[string]any)
		if !otlpValueEqual(pBody, gBody) {
			diffs = append(diffs, fmt.Sprintf("log %q body differs: python=%v go=%v", k, pBody, gBody))
		}

		isBoardLog := opts.Allow != nil && opts.Allow.allowEventLogTimes && opts.Allow.boardLogEvents[evName]
		if isBoardLog {
			if opts.BoardOracle != nil {
				if exp, ok := opts.BoardOracle.Logs[k]; ok {
					gt, _ := parseUint64Str(gl["timeUnixNano"])
					goObs, _ := parseUint64Str(gl["observedTimeUnixNano"])
					if gt != exp.TimeNano || goObs != exp.TimeNano {
						diffs = append(diffs, fmt.Sprintf("go board log %q timestamps (time=%d, observed=%d) != board/events.jsonl %d", k, gt, goObs, exp.TimeNano))
					}
					if exp.WaitSeconds != nil {
						wsStr, ok := otelAttrInt(gAttrs, "wait_seconds")
						wantWS := strconv.FormatInt(*exp.WaitSeconds, 10)
						if !ok || wsStr != wantWS {
							diffs = append(diffs, fmt.Sprintf("go board log %q wait_seconds = (%q,%v), want %s", k, wsStr, ok, wantWS))
						}
					}
					if exp.ResolutionSeconds != nil {
						rsStr, ok := otelAttrInt(gAttrs, "review.finding.resolution_seconds")
						wantRS := strconv.FormatInt(*exp.ResolutionSeconds, 10)
						if !ok || rsStr != wantRS {
							diffs = append(diffs, fmt.Sprintf("go board log %q review.finding.resolution_seconds = (%q,%v), want %s", k, rsStr, ok, wantRS))
						}
					}
				}
			}
		} else {
			if strField(pl, "timeUnixNano") != strField(gl, "timeUnixNano") {
				diffs = append(diffs, fmt.Sprintf("log %q timeUnixNano differs: python=%s go=%s", k, strField(pl, "timeUnixNano"), strField(gl, "timeUnixNano")))
			}
			if strField(pl, "observedTimeUnixNano") != strField(gl, "observedTimeUnixNano") {
				diffs = append(diffs, fmt.Sprintf("log %q observedTimeUnixNano differs: python=%s go=%s", k, strField(pl, "observedTimeUnixNano"), strField(gl, "observedTimeUnixNano")))
			}
		}

		var waiveLogAttrs map[string]bool
		if opts.CaptureMode == "full" && opts.Allow != nil && opts.Allow.allowBoardLogText {
			if evName == "operator.question" && opts.Allow.boardLogWaivedAttrs["operator.question.text"] {
				waiveLogAttrs = map[string]bool{"operator.question.text": true}
				if opts.BoardOracle != nil {
					if exp, ok := opts.BoardOracle.Logs[k]; ok && exp.ExpectedText != nil {
						gotText := otelAttrStr(gAttrs, "operator.question.text")
						if _, hasAttr := gAttrs["operator.question.text"]; !hasAttr || gotText != *exp.ExpectedText {
							diffs = append(diffs, fmt.Sprintf("go board log %q operator.question.text = %q (present=%v), want board/events.jsonl data.question %q", k, gotText, hasAttr, *exp.ExpectedText))
						}
					}
				}
			} else if evName == "operator.decision" && k != "operator.decision#bare" && opts.Allow.boardLogWaivedAttrs["operator.decision.text"] {
				waiveLogAttrs = map[string]bool{"operator.decision.text": true}
				if opts.BoardOracle != nil {
					if exp, ok := opts.BoardOracle.Logs[k]; ok && exp.ExpectedText != nil {
						gotText := otelAttrStr(gAttrs, "operator.decision.text")
						if _, hasAttr := gAttrs["operator.decision.text"]; !hasAttr || gotText != *exp.ExpectedText {
							diffs = append(diffs, fmt.Sprintf("go board log %q operator.decision.text = %q (present=%v), want board/events.jsonl data.answer %q", k, gotText, hasAttr, *exp.ExpectedText))
						}
					}
				}
			} else if k == "operator.decision#bare" && opts.BoardOracle != nil {
				// Bare decision logs are never waived: verify against both 0.6.0 Python (via compareAttrMaps below) and data.decision.
				if exp, ok := opts.BoardOracle.Logs[k]; ok && exp.ExpectedText != nil {
					gotText := otelAttrStr(gAttrs, "operator.decision.text")
					if _, hasAttr := gAttrs["operator.decision.text"]; !hasAttr || gotText != *exp.ExpectedText {
						diffs = append(diffs, fmt.Sprintf("go bare decision log %q operator.decision.text = %q (present=%v), want board/events.jsonl data.decision %q", k, gotText, hasAttr, *exp.ExpectedText))
					}
				}
			}
		} else if opts.CaptureMode != "full" {
			// In metadata capture, neither text attribute is ever waived and both must stay absent.
			for _, attrKey := range []string{"operator.question.text", "operator.decision.text"} {
				if v, leaked := gAttrs[attrKey]; leaked {
					diffs = append(diffs, fmt.Sprintf("metadata capture leaked %s on log %q: %v", attrKey, k, v))
				}
			}
		}
		diffs = append(diffs, compareAttrMaps("log "+k, pAttrs, gAttrs, waiveLogAttrs)...)
	}

	// Compare every metric in detail.
	diffs = append(diffs, compareMetricsParity(py.metrics, goSig.metrics, opts)...)

	return diffs
}

type metricBucket struct {
	name                   string
	unit                   string
	kind                   string // "gauge", "sum", "histogram"
	aggregationTemporality int64
	hasTemp                bool
	isMonotonic            bool
	hasMono                bool
	points                 []map[string]any
}

func groupMetricsByName(metrics []map[string]any) (map[string]*metricBucket, []string) {
	out := map[string]*metricBucket{}
	var errs []string
	for _, m := range metrics {
		name := strField(m, "name")
		unit := strField(m, "unit")
		var kind string
		var body map[string]any
		for _, k := range []string{"gauge", "sum", "histogram"} {
			if b, ok := m[k].(map[string]any); ok {
				kind = k
				body = b
				break
			}
		}
		if kind == "" {
			errs = append(errs, fmt.Sprintf("metric %q has no gauge/sum/histogram body", name))
			continue
		}
		b, exists := out[name]
		if !exists {
			b = &metricBucket{name: name, unit: unit, kind: kind}
			if t, ok := toInt64(body["aggregationTemporality"]); ok {
				b.aggregationTemporality = t
				b.hasTemp = true
			}
			if mono, ok := body["isMonotonic"].(bool); ok {
				b.isMonotonic = mono
				b.hasMono = true
			}
			out[name] = b
		} else {
			if b.unit != unit || b.kind != kind {
				errs = append(errs, fmt.Sprintf("metric %q inconsistent unit/kind across batches", name))
			}
		}
		pts, _ := body["dataPoints"].([]any)
		for _, pRaw := range pts {
			if p, ok := pRaw.(map[string]any); ok {
				b.points = append(b.points, p)
			}
		}
	}
	return out, errs
}

func compareMetricsParity(pyMetrics, goMetrics []map[string]any, opts parityOpts) []string {
	var diffs []string
	pyG, pyErrs := groupMetricsByName(pyMetrics)
	goG, goErrs := groupMetricsByName(goMetrics)
	diffs = append(diffs, pyErrs...)
	diffs = append(diffs, goErrs...)

	var names []string
	seen := map[string]bool{}
	for n := range pyG {
		seen[n] = true
		names = append(names, n)
	}
	for n := range goG {
		if !seen[n] {
			names = append(names, n)
		}
	}
	sort.Strings(names)

	for _, name := range names {
		pm, hasP := pyG[name]
		gm, hasG := goG[name]
		if !hasP || !hasG {
			continue // already reported in metric name set check
		}
		if pm.unit != gm.unit {
			diffs = append(diffs, fmt.Sprintf("metric %q unit differs: python=%q go=%q", name, pm.unit, gm.unit))
		}
		if pm.kind != gm.kind {
			diffs = append(diffs, fmt.Sprintf("metric %q kind differs: python=%q go=%q", name, pm.kind, gm.kind))
			continue
		}
		if pm.hasTemp != gm.hasTemp || pm.aggregationTemporality != gm.aggregationTemporality {
			diffs = append(diffs, fmt.Sprintf("metric %q aggregationTemporality differs: python=(%v,%d) go=(%v,%d)", name, pm.hasTemp, pm.aggregationTemporality, gm.hasTemp, gm.aggregationTemporality))
		}
		if pm.hasMono != gm.hasMono || pm.isMonotonic != gm.isMonotonic {
			diffs = append(diffs, fmt.Sprintf("metric %q isMonotonic differs: python=(%v,%v) go=(%v,%v)", name, pm.hasMono, pm.isMonotonic, gm.hasMono, gm.isMonotonic))
		}

		isEventGauge := opts.Allow != nil && opts.Allow.allowEventLogTimes && opts.Allow.eventGaugeNames[name]
		if isEventGauge {
			diffs = append(diffs, compareEventGaugeParity(name, pm.points, gm.points, opts.BoardOracle)...)
			continue
		}

		// Exact deterministic point comparison.
		diffs = append(diffs, compareExactMetricPoints(name, pm.kind, pm.points, gm.points)...)
	}
	return diffs
}

func pointValueKeyAndVal(pt map[string]any) (valKey string, valStr string, ok bool) {
	_, hasInt := pt["asInt"]
	_, hasDbl := pt["asDouble"]
	if hasInt && hasDbl {
		return "both", "", false
	}
	if hasInt {
		s, isStr := pt["asInt"].(string)
		if !isStr {
			return "asInt-nonstring", fmt.Sprint(pt["asInt"]), false
		}
		return "asInt", s, true
	}
	if hasDbl {
		f, isNum := toFloat64(pt["asDouble"])
		if !isNum {
			return "asDouble-nonnum", fmt.Sprint(pt["asDouble"]), false
		}
		return "asDouble", strconv.FormatFloat(f, 'g', 15, 64), true
	}
	return "none", "", false
}

func compareEventGaugeParity(name string, pyPts, goPts []map[string]any, oracle *parityBoardOracle) []string {
	var diffs []string

	// Check Go-side invariants: every point uses asInt and carries an exact board/events.jsonl timestamp.
	for i, pt := range goPts {
		vk, _, ok := pointValueKeyAndVal(pt)
		if !ok || vk != "asInt" {
			diffs = append(diffs, fmt.Sprintf("event gauge %q go point[%d] value key = %q, want asInt", name, i, vk))
		}
		if oracle != nil {
			ts, okTS := parseUint64Str(pt["timeUnixNano"])
			if !okTS || !oracle.EventGaugeTimes[name][ts] {
				diffs = append(diffs, fmt.Sprintf("event gauge %q go point[%d] timeUnixNano=%v not in board/events.jsonl event timestamps", name, i, pt["timeUnixNano"]))
			}
		}
	}

	// Compare consecutive-deduplicated value sequences per attribute series.
	buildSeries := func(pts []map[string]any) map[string][]string {
		bySeries := map[string][]map[string]any{}
		for _, pt := range pts {
			sig := canonicalAttrSig(pt["attributes"])
			bySeries[sig] = append(bySeries[sig], pt)
		}
		out := map[string][]string{}
		for sig, list := range bySeries {
			sort.SliceStable(list, func(i, j int) bool {
				ti, _ := parseUint64Str(list[i]["timeUnixNano"])
				tj, _ := parseUint64Str(list[j]["timeUnixNano"])
				return ti < tj
			})
			var seq []string
			for _, pt := range list {
				vk, vs, _ := pointValueKeyAndVal(pt)
				tok := vk + ":" + vs
				if len(seq) == 0 || seq[len(seq)-1] != tok {
					seq = append(seq, tok)
				}
			}
			out[sig] = seq
		}
		return out
	}

	pySer := buildSeries(pyPts)
	goSer := buildSeries(goPts)
	allSigs := map[string]bool{}
	for s := range pySer {
		allSigs[s] = true
	}
	for s := range goSer {
		allSigs[s] = true
	}
	var sigs []string
	for s := range allSigs {
		sigs = append(sigs, s)
	}
	sort.Strings(sigs)
	for _, sig := range sigs {
		ps, hasP := pySer[sig]
		gs, hasG := goSer[sig]
		if hasP && !hasG {
			diffs = append(diffs, fmt.Sprintf("event gauge %q series %q missing in Go (python=%v)", name, sig, ps))
			continue
		}
		if !hasP && hasG {
			diffs = append(diffs, fmt.Sprintf("event gauge %q series %q unexpected in Go (go=%v)", name, sig, gs))
			continue
		}
		if strings.Join(ps, ",") != strings.Join(gs, ",") {
			diffs = append(diffs, fmt.Sprintf("event gauge %q series %q sequence differs: python=%v go=%v", name, sig, ps, gs))
		}
	}
	return diffs
}

func compareExactMetricPoints(name, kind string, pyPts, goPts []map[string]any) []string {
	var diffs []string
	keyOf := func(pt map[string]any) string {
		return canonicalAttrSig(pt["attributes"]) + "@" + strField(pt, "startTimeUnixNano") + "->" + strField(pt, "timeUnixNano")
	}
	indexPoints := func(pts []map[string]any) map[string][]map[string]any {
		m := map[string][]map[string]any{}
		for _, pt := range pts {
			k := keyOf(pt)
			m[k] = append(m[k], pt)
		}
		return m
	}
	pyMap := indexPoints(pyPts)
	goMap := indexPoints(goPts)
	allKeys := map[string]bool{}
	for k := range pyMap {
		allKeys[k] = true
	}
	for k := range goMap {
		allKeys[k] = true
	}
	var keys []string
	for k := range allKeys {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		pl := pyMap[k]
		gl := goMap[k]
		if len(pl) != len(gl) {
			diffs = append(diffs, fmt.Sprintf("metric %q point %q count differs: python=%d go=%d", name, k, len(pl), len(gl)))
			continue
		}
		for i := range pl {
			pp, gp := pl[i], gl[i]
			if kind == "histogram" {
				diffs = append(diffs, compareHistogramPoint(name+"["+k+"]", pp, gp)...)
			} else {
				pvk, pvs, pok := pointValueKeyAndVal(pp)
				gvk, gvs, gok := pointValueKeyAndVal(gp)
				if !pok || !gok || pvk != gvk || pvs != gvs {
					diffs = append(diffs, fmt.Sprintf("metric %q point %q value differs: python=(%s:%s) go=(%s:%s)", name, k, pvk, pvs, gvk, gvs))
				}
			}
		}
	}
	return diffs
}

func compareHistogramPoint(label string, pp, gp map[string]any) []string {
	var diffs []string
	if fmt.Sprint(pp["count"]) != fmt.Sprint(gp["count"]) {
		diffs = append(diffs, fmt.Sprintf("histogram %s count differs: python=%v go=%v", label, pp["count"], gp["count"]))
	}
	for _, fKey := range []string{"sum", "min", "max"} {
		pf, pOk := toFloat64(pp[fKey])
		gf, gOk := toFloat64(gp[fKey])
		if pOk != gOk || (pOk && math.Abs(pf-gf) > 1e-12) {
			diffs = append(diffs, fmt.Sprintf("histogram %s %s differs: python=%v go=%v", label, fKey, pp[fKey], gp[fKey]))
		}
	}
	pBounds, _ := pp["explicitBounds"].([]any)
	gBounds, _ := gp["explicitBounds"].([]any)
	if len(pBounds) != len(gBounds) {
		diffs = append(diffs, fmt.Sprintf("histogram %s explicitBounds len differs: python=%d go=%d", label, len(pBounds), len(gBounds)))
	} else {
		for i := range pBounds {
			pf, _ := toFloat64(pBounds[i])
			gf, _ := toFloat64(gBounds[i])
			if math.Abs(pf-gf) > 1e-12 {
				diffs = append(diffs, fmt.Sprintf("histogram %s explicitBounds[%d] differs: python=%v go=%v", label, i, pBounds[i], gBounds[i]))
			}
		}
	}
	pBuckets, _ := pp["bucketCounts"].([]any)
	gBuckets, _ := gp["bucketCounts"].([]any)
	if len(pBuckets) != len(gBuckets) {
		diffs = append(diffs, fmt.Sprintf("histogram %s bucketCounts len differs: python=%d go=%d", label, len(pBuckets), len(gBuckets)))
	} else {
		for i := range pBuckets {
			if fmt.Sprint(pBuckets[i]) != fmt.Sprint(gBuckets[i]) {
				diffs = append(diffs, fmt.Sprintf("histogram %s bucketCounts[%d] differs: python=%v go=%v", label, i, pBuckets[i], gBuckets[i]))
			}
		}
	}
	return diffs
}

func strField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

func multisetOf(items []map[string]any, fn func(map[string]any) string) map[string]int {
	out := map[string]int{}
	for _, it := range items {
		out[fn(it)]++
	}
	return out
}

func compareMultisets(label string, pyM, goM map[string]int) []string {
	var diffs []string
	all := map[string]bool{}
	for k := range pyM {
		all[k] = true
	}
	for k := range goM {
		all[k] = true
	}
	var keys []string
	for k := range all {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if pyM[k] != goM[k] {
			diffs = append(diffs, fmt.Sprintf("%s %q count differs: python=%d go=%d", label, k, pyM[k], goM[k]))
		}
	}
	return diffs
}

func unionKeys(a, b map[string]map[string]any) []string {
	seen := map[string]bool{}
	for k := range a {
		seen[k] = true
	}
	for k := range b {
		seen[k] = true
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func deepCloneRequests(t testing.TB, src []parityRequest) []parityRequest {
	t.Helper()
	b, err := json.Marshal(src)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var dst []parityRequest
	if err := dec.Decode(&dst); err != nil {
		t.Fatal(err)
	}
	return dst
}

// ---- R8 Tests ----

func TestOtelDocs_R8_AC1_ResourceAndScopeParity(t *testing.T) {
	tdDir := parityTestdataDir(t)
	allow := loadParityAllowlist(t, filepath.Join(tdDir, "allowed-diffs.json"))
	skillVer := readRepoSkillVersion(t)
	eventsPath := filepath.Join(tdDir, "round", "board", "events.jsonl")

	for _, mode := range []string{"metadata", "full"} {
		t.Run(mode, func(t *testing.T) {
			pyReqs := loadParityBaseline(t, filepath.Join(tdDir, "python-0.6.0", mode+".json"))
			goReqs, goRID := runGoParityRound(t, mode)
			diffs := compareParity(pyReqs, goReqs, parityOpts{
				GoRoundID:    goRID,
				SkillVersion: skillVer,
				CaptureMode:  mode,
				Allow:        allow,
				BoardOracle:  buildParityBoardOracle(t, eventsPath, goRID),
				CheckSection: "resources",
			})
			if len(diffs) > 0 {
				t.Errorf("%s resource/scope parity diffs (%d):\n%s", mode, len(diffs), strings.Join(diffs, "\n"))
			}
		})
	}
}

func TestOtelDocs_R8_AC2_NamesTopologyAndSpanIDs(t *testing.T) {
	tdDir := parityTestdataDir(t)
	allow := loadParityAllowlist(t, filepath.Join(tdDir, "allowed-diffs.json"))
	skillVer := readRepoSkillVersion(t)
	eventsPath := filepath.Join(tdDir, "round", "board", "events.jsonl")

	for _, mode := range []string{"metadata", "full"} {
		t.Run(mode, func(t *testing.T) {
			pyReqs := loadParityBaseline(t, filepath.Join(tdDir, "python-0.6.0", mode+".json"))
			goReqs, goRID := runGoParityRound(t, mode)
			diffs := compareParity(pyReqs, goReqs, parityOpts{
				GoRoundID:    goRID,
				SkillVersion: skillVer,
				CaptureMode:  mode,
				Allow:        allow,
				BoardOracle:  buildParityBoardOracle(t, eventsPath, goRID),
				CheckSection: "topology",
			})
			if len(diffs) > 0 {
				t.Errorf("%s topology/spanId parity diffs (%d):\n%s", mode, len(diffs), strings.Join(diffs, "\n"))
			}
		})
	}
}

func TestOtelDocs_R8_AC3_RecordParity(t *testing.T) {
	tdDir := parityTestdataDir(t)
	allow := loadParityAllowlist(t, filepath.Join(tdDir, "allowed-diffs.json"))
	skillVer := readRepoSkillVersion(t)
	eventsPath := filepath.Join(tdDir, "round", "board", "events.jsonl")

	for _, mode := range []string{"metadata", "full"} {
		t.Run(mode, func(t *testing.T) {
			pyReqs := loadParityBaseline(t, filepath.Join(tdDir, "python-0.6.0", mode+".json"))
			goReqs, goRID := runGoParityRound(t, mode)
			diffs := compareParity(pyReqs, goReqs, parityOpts{
				GoRoundID:    goRID,
				SkillVersion: skillVer,
				CaptureMode:  mode,
				Allow:        allow,
				BoardOracle:  buildParityBoardOracle(t, eventsPath, goRID),
				CheckSection: "all",
			})
			if len(diffs) > 0 {
				t.Errorf("%s record parity diffs (%d):\n%s", mode, len(diffs), strings.Join(diffs, "\n"))
			}
		})
	}
}

func TestOtelDocs_R8_AC4_UnlistedDifferenceFails(t *testing.T) {
	tdDir := parityTestdataDir(t)
	allow := loadParityAllowlist(t, filepath.Join(tdDir, "allowed-diffs.json"))
	skillVer := readRepoSkillVersion(t)
	eventsPath := filepath.Join(tdDir, "round", "board", "events.jsonl")

	pyMetaReqs := loadParityBaseline(t, filepath.Join(tdDir, "python-0.6.0", "metadata.json"))
	goMetaReqs, goMetaRID := runGoParityRound(t, "metadata")
	metaOpts := parityOpts{
		GoRoundID:    goMetaRID,
		SkillVersion: skillVer,
		CaptureMode:  "metadata",
		Allow:        allow,
		BoardOracle:  buildParityBoardOracle(t, eventsPath, goMetaRID),
		CheckSection: "all",
	}
	if baseDiffs := compareParity(pyMetaReqs, goMetaReqs, metaOpts); len(baseDiffs) > 0 {
		t.Fatalf("clean metadata baseline must pass before mutation checks, got:\n%s", strings.Join(baseDiffs, "\n"))
	}

	pyFullReqs := loadParityBaseline(t, filepath.Join(tdDir, "python-0.6.0", "full.json"))
	goFullReqs, goFullRID := runGoParityRound(t, "full")
	fullOpts := parityOpts{
		GoRoundID:    goFullRID,
		SkillVersion: skillVer,
		CaptureMode:  "full",
		Allow:        allow,
		BoardOracle:  buildParityBoardOracle(t, eventsPath, goFullRID),
		CheckSection: "all",
	}
	if baseDiffs := compareParity(pyFullReqs, goFullReqs, fullOpts); len(baseDiffs) > 0 {
		t.Fatalf("clean full baseline must pass before mutation checks, got:\n%s", strings.Join(baseDiffs, "\n"))
	}

	setAttr := func(obj map[string]any, key string, val map[string]any) bool {
		list, _ := obj["attributes"].([]any)
		for _, item := range list {
			m, _ := item.(map[string]any)
			if m["key"] == key {
				m["value"] = val
				return true
			}
		}
		return false
	}
	appendAttr := func(obj map[string]any, key string, val map[string]any) bool {
		list, _ := obj["attributes"].([]any)
		obj["attributes"] = append(list, map[string]any{"key": key, "value": val})
		return true
	}

	cases := []struct {
		name       string
		mode       string // "metadata" or "full"
		mutate     func([]parityRequest) bool
		wantNeedle string
	}{
		{
			name: "span-attr-lock-outcome",
			mode: "metadata",
			mutate: func(reqs []parityRequest) bool {
				for _, sp := range extractParitySignals(reqs).spans {
					if strField(sp, "name") == "lock.run" {
						return setAttr(sp, "lock.outcome", map[string]any{"stringValue": "mutated"})
					}
				}
				return false
			},
			wantNeedle: "lock.outcome",
		},
		{
			name: "drop-agent-compaction",
			mode: "metadata",
			mutate: func(reqs []parityRequest) bool {
				for _, r := range reqs {
					rss, _ := r.Body["resourceSpans"].([]any)
					for _, rsRaw := range rss {
						rs, _ := rsRaw.(map[string]any)
						sss, _ := rs["scopeSpans"].([]any)
						for _, ssRaw := range sss {
							ss, _ := ssRaw.(map[string]any)
							sps, _ := ss["spans"].([]any)
							var kept []any
							removed := false
							for _, spRaw := range sps {
								sp, _ := spRaw.(map[string]any)
								if strField(sp, "name") == "agent.compaction" {
									removed = true
									continue
								}
								kept = append(kept, spRaw)
							}
							if removed {
								ss["spans"] = kept
								return true
							}
						}
					}
				}
				return false
			},
			wantNeedle: "agent.compaction",
		},
		{
			name: "resource-sdk-name",
			mode: "metadata",
			mutate: func(reqs []parityRequest) bool {
				for _, r := range reqs {
					for _, top := range []string{"resourceSpans", "resourceLogs", "resourceMetrics"} {
						tops, _ := r.Body[top].([]any)
						for _, tRaw := range tops {
							tObj, _ := tRaw.(map[string]any)
							res, _ := tObj["resource"].(map[string]any)
							if setAttr(res, "telemetry.sdk.name", map[string]any{"stringValue": "other-sdk"}) {
								return true
							}
						}
					}
				}
				return false
			},
			wantNeedle: "telemetry.sdk.name",
		},
		{
			name: "lock-run-start-timestamp",
			mode: "metadata",
			mutate: func(reqs []parityRequest) bool {
				for _, sp := range extractParitySignals(reqs).spans {
					if strField(sp, "name") == "lock.run" {
						sp["startTimeUnixNano"] = "1795170060000000001"
						return true
					}
				}
				return false
			},
			wantNeedle: "startTimeUnixNano",
		},
		{
			name: "asInt-to-asDouble",
			mode: "metadata",
			mutate: func(reqs []parityRequest) bool {
				for _, m := range extractParitySignals(reqs).metrics {
					if strField(m, "name") == "factory.agents" {
						gauge, _ := m["gauge"].(map[string]any)
						pts, _ := gauge["dataPoints"].([]any)
						if len(pts) > 0 {
							pt, _ := pts[0].(map[string]any)
							delete(pt, "asInt")
							pt["asDouble"] = json.Number("1.0")
							return true
						}
					}
				}
				return false
			},
			wantNeedle: "factory.agents",
		},
		{
			name: "item-phase-time-and-entry-seen",
			mode: "metadata",
			mutate: func(reqs []parityRequest) bool {
				for _, sp := range extractParitySignals(reqs).spans {
					if strField(sp, "name") == "item.phase" {
						sp["startTimeUnixNano"] = "1"
						setAttr(sp, "factory.item.phase.entry_seen", map[string]any{"boolValue": false})
						return true
					}
				}
				return false
			},
			wantNeedle: "entry_seen",
		},
		{
			name: "operator-decision-wait-seconds",
			mode: "metadata",
			mutate: func(reqs []parityRequest) bool {
				for _, lr := range extractParitySignals(reqs).logs {
					am := telemetrytest.AttrMap(lr["attributes"])
					if otelAttrStr(am, "event.name") == "operator.decision" && otelAttrStr(am, "operator.question.number") == "1" {
						return setAttr(lr, "wait_seconds", map[string]any{"intValue": "0"})
					}
				}
				return false
			},
			wantNeedle: "wait_seconds",
		},
		{
			name: "review-finding-resolution-seconds",
			mode: "metadata",
			mutate: func(reqs []parityRequest) bool {
				for _, lr := range extractParitySignals(reqs).logs {
					am := telemetrytest.AttrMap(lr["attributes"])
					if otelAttrStr(am, "event.name") == "review.finding.closed" {
						return setAttr(lr, "review.finding.resolution_seconds", map[string]any{"intValue": "999999"})
					}
				}
				return false
			},
			wantNeedle: "review.finding.resolution_seconds",
		},
		{
			name: "full-operator-question-text",
			mode: "full",
			mutate: func(reqs []parityRequest) bool {
				for _, lr := range extractParitySignals(reqs).logs {
					am := telemetrytest.AttrMap(lr["attributes"])
					if otelAttrStr(am, "event.name") == "operator.question" && otelAttrStr(am, "operator.question.number") == "1" {
						return setAttr(lr, "operator.question.text", map[string]any{"stringValue": "corrupted question"})
					}
				}
				return false
			},
			wantNeedle: "operator.question.text",
		},
		{
			name: "full-answered-operator-decision-text",
			mode: "full",
			mutate: func(reqs []parityRequest) bool {
				for _, lr := range extractParitySignals(reqs).logs {
					am := telemetrytest.AttrMap(lr["attributes"])
					if otelAttrStr(am, "event.name") == "operator.decision" && otelAttrStr(am, "operator.question.number") == "1" {
						return setAttr(lr, "operator.decision.text", map[string]any{"stringValue": "corrupted answer"})
					}
				}
				return false
			},
			wantNeedle: "operator.decision.text",
		},
		{
			name: "full-bare-decision-text",
			mode: "full",
			mutate: func(reqs []parityRequest) bool {
				for _, lr := range extractParitySignals(reqs).logs {
					am := telemetrytest.AttrMap(lr["attributes"])
					if otelAttrStr(am, "event.name") == "operator.decision" && otelAttrStr(am, "operator.question.number") == "" {
						return setAttr(lr, "operator.decision.text", map[string]any{"stringValue": "corrupted bare decision"})
					}
				}
				return false
			},
			wantNeedle: "operator.decision.text",
		},
		{
			name: "metadata-leak-operator-question-text",
			mode: "metadata",
			mutate: func(reqs []parityRequest) bool {
				for _, lr := range extractParitySignals(reqs).logs {
					am := telemetrytest.AttrMap(lr["attributes"])
					if otelAttrStr(am, "event.name") == "operator.question" && otelAttrStr(am, "operator.question.number") == "1" {
						return appendAttr(lr, "operator.question.text", map[string]any{"stringValue": "Which format?"})
					}
				}
				return false
			},
			wantNeedle: "operator.question.text",
		},
		{
			name: "metadata-leak-operator-decision-text",
			mode: "metadata",
			mutate: func(reqs []parityRequest) bool {
				for _, lr := range extractParitySignals(reqs).logs {
					am := telemetrytest.AttrMap(lr["attributes"])
					if otelAttrStr(am, "event.name") == "operator.decision" && otelAttrStr(am, "operator.question.number") == "1" {
						return appendAttr(lr, "operator.decision.text", map[string]any{"stringValue": "A"})
					}
				}
				return false
			},
			wantNeedle: "operator.decision.text",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pyBase, goBase, opts := pyMetaReqs, goMetaReqs, metaOpts
			if tc.mode == "full" {
				pyBase, goBase, opts = pyFullReqs, goFullReqs, fullOpts
			}
			cloned := deepCloneRequests(t, goBase)
			if !tc.mutate(cloned) {
				t.Fatalf("mutation %s did not apply", tc.name)
			}
			diffs := compareParity(pyBase, cloned, opts)
			if len(diffs) == 0 {
				t.Fatalf("mutation %s passed compareParity unexpectedly", tc.name)
			}
			joined := strings.Join(diffs, "\n")
			if !strings.Contains(joined, tc.wantNeedle) {
				t.Errorf("mutation %s diffs did not mention %q:\n%s", tc.name, tc.wantNeedle, joined)
			}
		})
	}
}

func TestOtelDocs_R8_AC5_OfflineNoPython(t *testing.T) {
	// Static check: this test file must never invoke the legacy runtime or read its scripts.
	_, selfPath, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	f, err := os.Open(selfPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, forbidden := range []string{"pyth" + "on3", "scripts/" + "telemetry"} {
		if strings.Contains(src, forbidden) {
			t.Errorf("telemetry_parity_test.go contains forbidden dependency %q", forbidden)
		}
	}

	// Offline parity run across both metadata and full captures completely in Go.
	tdDir := parityTestdataDir(t)
	allow := loadParityAllowlist(t, filepath.Join(tdDir, "allowed-diffs.json"))
	skillVer := readRepoSkillVersion(t)
	eventsPath := filepath.Join(tdDir, "round", "board", "events.jsonl")
	for _, mode := range []string{"metadata", "full"} {
		t.Run(mode, func(t *testing.T) {
			pyReqs := loadParityBaseline(t, filepath.Join(tdDir, "python-0.6.0", mode+".json"))
			goReqs, goRID := runGoParityRound(t, mode)
			diffs := compareParity(pyReqs, goReqs, parityOpts{
				GoRoundID:    goRID,
				SkillVersion: skillVer,
				CaptureMode:  mode,
				Allow:        allow,
				BoardOracle:  buildParityBoardOracle(t, eventsPath, goRID),
				CheckSection: "all",
			})
			if len(diffs) > 0 {
				t.Errorf("offline %s parity diffs (%d):\n%s", mode, len(diffs), strings.Join(diffs, "\n"))
			}
		})
	}
}
