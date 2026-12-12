package cli_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// Independent oracle formulas for NFR3 (never calling internal/telemetry ID helpers).

func otelOracleSHA(text string, size int) string {
	sum := sha256.Sum256([]byte(text))
	h := hex.EncodeToString(sum[:])
	if size < len(h) {
		h = h[:size]
	}
	allZero := true
	for i := 0; i < len(h); i++ {
		if h[i] != '0' {
			allZero = false
			break
		}
	}
	if allZero && len(h) > 0 {
		return h[:len(h)-1] + "1"
	}
	return h
}

func otelOracleRoundID(t testing.TB, factoryDir, roundName string) string {
	t.Helper()
	abs, err := filepath.Abs(factoryDir)
	if err != nil {
		t.Fatal(err)
	}
	realDir, err := filepath.EvalSymlinks(abs)
	if err != nil {
		realDir = abs
	}
	return otelOracleSHA("walden-agentic-factory/round\x00"+realDir+"\x00"+roundName, 16)
}

func otelOracleTraceID(roundID, item string) string {
	if item != "" {
		return otelOracleSHA("trace\x00"+roundID+"\x00"+item, 32)
	}
	return otelOracleSHA("trace\x00"+roundID, 32)
}

func otelOracleRoundSpanID(roundID string) string {
	return otelOracleSHA("round.span\x00"+roundID, 16)
}

func otelOracleItemSpanID(roundID, item string) string {
	return otelOracleSHA("factory.item\x00"+roundID+"\x00"+item, 16)
}

func otelOraclePhaseSpanID(roundID, item string, enterNano uint64, phase string) string {
	sec := enterNano / 1_000_000_000
	usec := (enterNano % 1_000_000_000) / 1_000
	return otelOracleSHA(fmt.Sprintf("item.phase\x00%s\x00%s\x00%d.%06d\x00%s", roundID, item, sec, usec, phase), 16)
}

func otelRepoRoot(t testing.TB) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func otelCompiledFactory(t testing.TB) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "factory")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/factory")
	cmd.Dir = otelRepoRoot(t)
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/factory: %v\n%s", err, out)
	}
	return bin
}

func otelInitGitRepo(t testing.TB, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Otel Test",
			"GIT_AUTHOR_EMAIL=otel@example.invalid",
			"GIT_COMMITTER_NAME=Otel Test",
			"GIT_COMMITTER_EMAIL=otel@example.invalid",
			"GIT_AUTHOR_DATE=2026-11-20T09:00:00Z",
			"GIT_COMMITTER_DATE=2026-11-20T09:00:00Z",
			"GIT_CONFIG_NOSYSTEM=1",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-q", "-m", "initial")
	return runGit("rev-parse", "--short=7", "HEAD")
}

func otelAttrStr(attrs map[string]map[string]any, key string) string {
	if v, ok := attrs[key]; ok {
		if s, ok := v["stringValue"].(string); ok {
			return s
		}
	}
	return ""
}

func otelAttrBool(attrs map[string]map[string]any, key string) (bool, bool) {
	if v, ok := attrs[key]; ok {
		if b, ok := v["boolValue"].(bool); ok {
			return b, true
		}
	}
	return false, false
}

func otelAttrInt(attrs map[string]map[string]any, key string) (string, bool) {
	if v, ok := attrs[key]; ok {
		if s, ok := v["intValue"].(string); ok {
			return s, true
		}
	}
	return "", false
}

type r5Env struct {
	root    string
	home    string
	factory string
	exe     string
	lockDir string
	wt      string
	sha     string
	roundID string
	herdr   *herdrtest.Fake
	col     *telemetrytest.Collector
}

func newR5Env(t *testing.T) *r5Env {
	t.Helper()
	col := telemetrytest.NewCollector(t)
	root := t.TempDir()
	home := filepath.Join(root, "home")
	claudeDir := filepath.Join(root, "claude")
	lockDir := filepath.Join(root, "locks")
	factory := filepath.Join(root, "factory")
	for _, d := range []string{home, claudeDir, lockDir, filepath.Join(factory, "bin"), filepath.Join(factory, "board"), filepath.Join(factory, "state")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	clearTelemetryEnv(t)
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", claudeDir)
	t.Setenv("LOCK_DIR", lockDir)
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

	envContent := fmt.Sprintf("ROUND=\"r5-round\"\nAGENT_PREFIX=\"t-\"\nLOCK_DIR=\"%s\"\nOTEL_EXPORTER_OTLP_ENDPOINT=\"%s\"\n", lockDir, col.URL)
	if err := os.WriteFile(filepath.Join(factory, "factory.env"), []byte(envContent), 0o644); err != nil {
		t.Fatal(err)
	}
	team := "# name\trole\tkind\tskills\targuments\n" +
		"t-orchestrator\torchestrator\tpi\tnone\t-\n" +
		"t-spec\tspec\tpi\tnone\t-\n" +
		"t-implementer\timplementer\tpi\tnone\t-\n" +
		"t-reviewer\treviewer\tclaude\tnone\t-\n" +
		"t-tester\ttester\tpi\tnone\t-\n"
	if err := os.WriteFile(filepath.Join(factory, "team.tsv"), []byte(team), 0o644); err != nil {
		t.Fatal(err)
	}
	panes := "t-orchestrator\tw1:p1\tw1:t1\n" +
		"t-spec\tw1:p2\tw1:t1\n" +
		"t-implementer\tw1:p3\tw1:t1\n" +
		"t-reviewer\tw1:p4\tw1:t1\n" +
		"t-tester\tw1:p5\tw1:t1\n"
	if err := os.WriteFile(filepath.Join(factory, "state", "panes.tsv"), []byte(panes), 0o644); err != nil {
		t.Fatal(err)
	}

	wt := filepath.Join(factory, "wt", "app", "feat-a")
	sha := otelInitGitRepo(t, wt)

	exe := filepath.Join(factory, "bin", "factory")
	h := &herdrtest.Fake{}
	e := &r5Env{
		root:    root,
		home:    home,
		factory: factory,
		exe:     exe,
		lockDir: lockDir,
		wt:      wt,
		sha:     sha,
		roundID: otelOracleRoundID(t, factory, "r5-round"),
		herdr:   h,
		col:     col,
	}
	tInit := time.Date(2026, 11, 20, 9, 50, 0, 0, time.UTC)
	e.mustRun(t, "w1:p1", func() time.Time { return tInit }, "item", "add", "A1",
		"--title", "Feature A1",
		"--kind", "feature",
		"--source", "plan",
		"--worktree", "app=wt/app/feat-a",
		"--feature", "feat-a",
	)
	return e
}

func (e *r5Env) mustRun(t *testing.T, pane string, now func() time.Time, args ...string) string {
	t.Helper()
	if now == nil {
		now = time.Now
	}
	if pane != "" {
		t.Setenv("HERDR_PANE_ID", pane)
	} else {
		_ = os.Unsetenv("HERDR_PANE_ID")
	}
	var stdout, stderr bytes.Buffer
	code := cli.Main(cli.Env{
		Args:   args,
		Stdout: &stdout,
		Stderr: &stderr,
		Stdin:  strings.NewReader(""),
		Exe:    e.exe,
		Now:    now,
		Zone:   time.UTC,
		Herdr:  e.herdr,
		Notify: func(string, string) {},
	})
	if code != 0 {
		t.Fatalf("cli %v (pane=%q) exit=%d\nstdout=%s\nstderr=%s", args, pane, code, stdout.String(), stderr.String())
	}
	return stdout.String()
}

func (e *r5Env) export(t *testing.T) {
	t.Helper()
	e.mustRun(t, "", nil, "telemetry", "export")
}

func TestOtelDocs_R5_AC1_RolePromptAttribution(t *testing.T) {
	e := newR5Env(t)

	roleBytes, err := os.ReadFile(filepath.Join(otelRepoRoot(t), "assets", "factory", "roles", "orchestrator.md"))
	if err != nil {
		t.Fatal(err)
	}
	var promptTpl string
	for _, line := range strings.Split(string(roleBytes), "\n") {
		if strings.Contains(line, "herdr agent prompt {{PREFIX}}spec") {
			if first := strings.Index(line, `"`); first >= 0 {
				if last := strings.LastIndex(line, `"`); last > first {
					promptTpl = line[first+1 : last]
					break
				}
			}
		}
	}
	if promptTpl == "" {
		t.Fatal("could not extract spec prompt from assets/factory/roles/orchestrator.md")
	}
	prompt := strings.NewReplacer(
		"{{FACTORY}}", e.factory,
		"<id>", "A1",
		"<feature>", "feat-a",
	).Replace(promptTpl)

	sDir := piSessionDir(t, e.home, e.factory)
	lines := []map[string]any{
		{"type": "session", "id": "sess-r5-1", "timestamp": "2026-11-20T10:00:00.000Z"},
		{"type": "session_info", "id": "info-1", "timestamp": "2026-11-20T10:00:00.100Z", "name": "t-spec"},
		{
			"type": "message", "id": "u1", "timestamp": "2026-11-20T10:00:01.000Z",
			"message": map[string]any{
				"role":      "user",
				"content":   []any{map[string]any{"type": "text", "text": prompt}},
				"timestamp": 1795168801000,
			},
		},
		{
			"type": "message", "id": "a1", "timestamp": "2026-11-20T10:00:05.000Z",
			"message": map[string]any{
				"role":       "assistant",
				"model":      "test-model",
				"provider":   "test-provider",
				"stopReason": "stop",
				"content":    []any{map[string]any{"type": "text", "text": "Done reading."}},
				"usage": map[string]any{
					"input": 100, "output": 20, "cacheRead": 0, "cacheWrite": 0,
					"cost": map[string]any{"total": 0.001},
				},
				"timestamp": 1795168805000,
			},
		},
		{
			"type": "message", "id": "u2", "timestamp": "2026-11-20T10:00:10.000Z",
			"message": map[string]any{
				"role":      "user",
				"content":   []any{map[string]any{"type": "text", "text": "Thanks."}},
				"timestamp": 1795168810000,
			},
		},
	}
	var buf strings.Builder
	for _, obj := range lines {
		b, err := json.Marshal(obj)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(sDir, "r5-ac1.jsonl"), []byte(buf.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	e.export(t)

	wantTrace := otelOracleTraceID(e.roundID, "A1")
	spans := e.col.Spans()
	for _, spanName := range []string{"agent.turn", "gen_ai.chat"} {
		found := cliSpansByName(spans, spanName)
		if len(found) == 0 {
			t.Fatalf("expected at least one %s span", spanName)
		}
		for _, sp := range found {
			if got := sp["traceId"]; got != wantTrace {
				t.Errorf("%s traceId = %v, want %s", spanName, got, wantTrace)
			}
			attrs := telemetrytest.AttrMap(sp["attributes"])
			if got := otelAttrStr(attrs, "factory.item.source"); got != "prompt" {
				t.Errorf("%s factory.item.source = %q, want prompt", spanName, got)
			}
		}
	}
}

func TestOtelDocs_R5_AC2_AskQuestionLog(t *testing.T) {
	e := newR5Env(t)
	qFile := filepath.Join(e.root, "q1.json")
	q := `{"audience":"operator","blocking":true,"question":"Which format?","options":["A json","B yaml"],"recommended":"A","reason":"simpler","risk":"low","waiting":"A1"}`
	if err := os.WriteFile(qFile, []byte(q), 0o644); err != nil {
		t.Fatal(err)
	}
	e.mustRun(t, "w1:p1", nil, "ask", "--file", qFile, "--item", "A1")
	e.export(t)

	wantTrace := otelOracleTraceID(e.roundID, "A1")
	var matched []map[string]any
	for _, lr := range e.col.Logs() {
		attrs := telemetrytest.AttrMap(lr["attributes"])
		if otelAttrStr(attrs, "event.name") == "operator.question" {
			matched = append(matched, lr)
		}
	}
	if len(matched) != 1 {
		t.Fatalf("expected 1 operator.question log, got %d", len(matched))
	}
	attrs := telemetrytest.AttrMap(matched[0]["attributes"])
	if got := otelAttrStr(attrs, "operator.question.number"); got != "1" {
		t.Errorf("operator.question.number = %q, want 1", got)
	}
	if got := matched[0]["traceId"]; got != wantTrace {
		t.Errorf("operator.question traceId = %v, want %s", got, wantTrace)
	}
}

func TestOtelDocs_R5_AC3_DefaultQuestionLog(t *testing.T) {
	e := newR5Env(t)
	qFile := filepath.Join(e.root, "q-def.json")
	q := `{"audience":"operator","blocking":false,"question":"Default naming?","options":["A short","B long"],"recommended":"A","default":"A","reason":"easy to rename","risk":"low"}`
	if err := os.WriteFile(qFile, []byte(q), 0o644); err != nil {
		t.Fatal(err)
	}
	e.mustRun(t, "w1:p1", nil, "ask", "--file", qFile, "--item", "A1")
	e.export(t)

	found := false
	for _, lr := range e.col.Logs() {
		attrs := telemetrytest.AttrMap(lr["attributes"])
		if otelAttrStr(attrs, "event.name") == "operator.question" {
			found = true
			if byDef, ok := otelAttrBool(attrs, "operator.question.by_default"); !ok || !byDef {
				t.Errorf("operator.question.by_default = (%v, %v), want (true, true)", byDef, ok)
			}
		}
	}
	if !found {
		t.Fatal("expected operator.question log")
	}
}

func TestOtelDocs_R5_AC4_DecisionWaitSeconds(t *testing.T) {
	e := newR5Env(t)
	qFile := filepath.Join(e.root, "q-wait.json")
	q := `{"audience":"operator","blocking":true,"question":"Approve layout?","options":["A yes","B no"],"recommended":"A","reason":"clean","risk":"low","waiting":"A1"}`
	if err := os.WriteFile(qFile, []byte(q), 0o644); err != nil {
		t.Fatal(err)
	}
	tAsk := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	tAns := time.Date(2026, 11, 20, 16, 0, 0, 0, time.UTC)
	e.mustRun(t, "w1:p1", func() time.Time { return tAsk }, "ask", "--file", qFile, "--item", "A1")
	e.mustRun(t, "", func() time.Time { return tAns }, "answer", "1", "--text", "A", "--by", "operator")
	e.export(t)

	found := false
	for _, lr := range e.col.Logs() {
		attrs := telemetrytest.AttrMap(lr["attributes"])
		if otelAttrStr(attrs, "event.name") == "operator.decision" {
			found = true
			if ws, ok := otelAttrInt(attrs, "wait_seconds"); !ok || ws != "21600" {
				t.Errorf("wait_seconds = (%q, %v), want (21600, true)", ws, ok)
			}
			if outcome := otelAttrStr(attrs, "operator.decision.outcome"); outcome != "as recommended" {
				t.Errorf("operator.decision.outcome = %q, want 'as recommended'", outcome)
			}
		}
	}
	if !found {
		t.Fatal("expected operator.decision log")
	}
}

func TestOtelDocs_R5_AC5_ReviewFindingLog(t *testing.T) {
	e := newR5Env(t)
	e.mustRun(t, "w1:p1", nil, "assign", "A1", "--to", "t-reviewer", "--step", "round0", "--on", "design")
	rFile := filepath.Join(e.root, "round0.json")
	r := fmt.Sprintf(`{"round":0,"on":"design","commits":{"app":%q},"findings":[{"severity":"minor","owner":"t-implementer","place":"a.go:1","title":"minor check","detail":"check detail"}],"closes":[],"text":"Round 0 reading."}`, e.sha)
	if err := os.WriteFile(rFile, []byte(r), 0o644); err != nil {
		t.Fatal(err)
	}
	e.mustRun(t, "w1:p4", nil, "review", "submit", "A1", "--file", rFile)
	e.export(t)

	found := false
	for _, lr := range e.col.Logs() {
		attrs := telemetrytest.AttrMap(lr["attributes"])
		if otelAttrStr(attrs, "event.name") == "review.finding.opened" {
			found = true
			if got := otelAttrStr(attrs, "review.finding.id"); got != "0.1" {
				t.Errorf("review.finding.id = %q, want 0.1", got)
			}
			if got := otelAttrStr(attrs, "review.finding.severity"); got != "minor" {
				t.Errorf("review.finding.severity = %q, want minor", got)
			}
			if got := otelAttrStr(attrs, "review.finding.owner"); got != "t-implementer" {
				t.Errorf("review.finding.owner = %q, want t-implementer", got)
			}
			if got := otelAttrStr(attrs, "review.finding.state"); got != "open" {
				t.Errorf("review.finding.state = %q, want open", got)
			}
		}
	}
	if !found {
		t.Fatal("expected review.finding.opened log")
	}
}

func TestOtelDocs_R5_AC6_SignalLog(t *testing.T) {
	e := newR5Env(t)
	e.mustRun(t, "w1:p2", nil, "signal", "slow proof", "--source", "board/A1")
	e.export(t)

	found := false
	for _, lr := range e.col.Logs() {
		attrs := telemetrytest.AttrMap(lr["attributes"])
		if otelAttrStr(attrs, "event.name") == "retro.signal" {
			found = true
			if got := otelAttrStr(attrs, "retro.who"); got != "t-spec" {
				t.Errorf("retro.who = %q, want t-spec", got)
			}
			if got := otelAttrStr(attrs, "retro.source"); got != "board/A1" {
				t.Errorf("retro.source = %q, want board/A1", got)
			}
		}
	}
	if !found {
		t.Fatal("expected retro.signal log")
	}
}

func TestOtelDocs_R5_AC7_AllStatusTemplatePhases(t *testing.T) {
	e := newR5Env(t)

	tplBytes, err := os.ReadFile(filepath.Join(otelRepoRoot(t), "assets", "factory", "board", "STATUS.md"))
	if err != nil {
		t.Fatal(err)
	}
	var phases []string
	for _, line := range strings.Split(string(tplBytes), "\n") {
		if strings.HasPrefix(line, "Phases:") {
			raw := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "Phases:"), "."))
			for _, p := range strings.Split(raw, ",") {
				p = strings.TrimSpace(p)
				if p != "" {
					phases = append(phases, p)
				}
			}
			break
		}
	}
	if len(phases) == 0 {
		t.Fatal("no Phases: line found in assets/factory/board/STATUS.md")
	}

	// Build a canonical board/events.jsonl placing one item in every listed phase.
	type logEvent struct {
		Seq   int            `json:"seq"`
		At    string         `json:"at"`
		Actor string         `json:"actor"`
		Type  string         `json:"type"`
		Item  *string        `json:"item"`
		Ref   *int           `json:"ref"`
		Data  map[string]any `json:"data"`
		Text  string         `json:"text"`
	}
	var events []logEvent
	seq := 0
	emit := func(typ, item, actor string, data map[string]any) {
		seq++
		var itemPtr *string
		if item != "" {
			s := item
			itemPtr = &s
		}
		events = append(events, logEvent{
			Seq:   seq,
			At:    fmt.Sprintf("2026-11-20T10:%02d:00.000Z", seq%60),
			Actor: actor,
			Type:  typ,
			Item:  itemPtr,
			Ref:   nil,
			Data:  data,
			Text:  "",
		})
	}
	emit("log.opened", "", "factory", map[string]any{"format": 1, "round": "r5-round", "version": "0.6.0"})
	addItem := func(id, feat string) {
		emit("item.added", id, "t-orchestrator", map[string]any{
			"title":   "Item " + id,
			"kind":    "feature",
			"source":  "plan",
			"feature": feat,
			"worktrees": []any{
				map[string]any{"repo": "app", "path": "wt/app/" + feat, "branch": feat, "base": "origin/main"},
			},
		})
	}
	tree40 := "0123456789abcdef0123456789abcdef01234567"
	type itemPhase struct {
		id, feat, word string
	}
	var list []itemPhase
	for i, w := range phases {
		list = append(list, itemPhase{
			id:   fmt.Sprintf("P%d", i+1),
			feat: fmt.Sprintf("feat-p%d", i+1),
			word: w,
		})
	}
	// Delivered item reaches merge.done before delivery.merged.
	for _, it := range list {
		if it.word == "delivered" {
			addItem(it.id, it.feat)
			emit("item.assigned", it.id, "t-orchestrator", map[string]any{"to": "t-implementer", "step": "implementation"})
			emit("merge.requested", it.id, "t-orchestrator", map[string]any{"repo": "app", "branch": it.feat, "commit": "0123abc", "against": "0123abc", "tree": tree40})
			emit("merge.done", it.id, "assistant", map[string]any{"repo": "app", "commit": "0123abc", "tree": tree40, "as_predicted": true})
		}
	}
	emit("delivery.merged", "", "assistant", map[string]any{"head": "0123abc"})
	for _, it := range list {
		if it.word == "delivered" {
			continue
		}
		addItem(it.id, it.feat)
		switch it.word {
		case "queued":
		case "preparation":
			emit("item.assigned", it.id, "t-orchestrator", map[string]any{"to": "t-implementer", "step": "preparation"})
		case "reproduction":
			emit("item.assigned", it.id, "t-orchestrator", map[string]any{"to": "t-implementer", "step": "reproduction"})
		case "spec":
			emit("item.assigned", it.id, "t-orchestrator", map[string]any{"to": "t-spec", "step": "spec"})
		case "round 0":
			emit("item.assigned", it.id, "t-orchestrator", map[string]any{"to": "t-reviewer", "step": "round0", "on": "design"})
		case "implementation":
			emit("item.assigned", it.id, "t-orchestrator", map[string]any{"to": "t-implementer", "step": "implementation"})
		case "review":
			emit("item.assigned", it.id, "t-orchestrator", map[string]any{"to": "t-reviewer", "step": "review"})
		case "ready":
			emit("item.assigned", it.id, "t-orchestrator", map[string]any{"to": "t-implementer", "step": "implementation"})
			emit("merge.requested", it.id, "t-orchestrator", map[string]any{"repo": "app", "branch": it.feat, "commit": "0123abc", "against": "0123abc", "tree": tree40})
		case "integrated":
			emit("item.assigned", it.id, "t-orchestrator", map[string]any{"to": "t-implementer", "step": "implementation"})
			emit("merge.requested", it.id, "t-orchestrator", map[string]any{"repo": "app", "branch": it.feat, "commit": "0123abc", "against": "0123abc", "tree": tree40})
			emit("merge.done", it.id, "assistant", map[string]any{"repo": "app", "commit": "0123abc", "tree": tree40, "as_predicted": true})
		default:
			t.Fatalf("unhandled phase in STATUS.md template: %q", it.word)
		}
	}

	var buf strings.Builder
	for _, ev := range events {
		b, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(e.factory, "board", "events.jsonl"), []byte(buf.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	e.mustRun(t, "", nil, "log", "verify")
	e.export(t)

	seenPhases := map[string]bool{}
	for _, m := range e.col.Metrics() {
		if m["name"] != "factory.items" {
			continue
		}
		gauge, _ := m["gauge"].(map[string]any)
		pts, _ := gauge["dataPoints"].([]any)
		for _, raw := range pts {
			pt, _ := raw.(map[string]any)
			attrs := telemetrytest.AttrMap(pt["attributes"])
			p := otelAttrStr(attrs, "factory.item.phase")
			if p != "" {
				seenPhases[p] = true
			}
		}
	}
	if seenPhases["other"] {
		t.Errorf("unexpected phase 'other' in factory.items points: %v", seenPhases)
	}
	for _, w := range phases {
		want := strings.ReplaceAll(w, " ", "_")
		if !seenPhases[want] {
			t.Errorf("factory.items missing normalized phase %q (seen=%v)", want, seenPhases)
		}
	}
}

func TestOtelDocs_R5_AC8_LockWorktreeTrace(t *testing.T) {
	e := newR5Env(t)
	bin := otelCompiledFactory(t)
	// Copy compiled factory binary into e.factory/bin/factory so bin/factory lock discovers e.factory.
	raw, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.exe, raw, 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(e.exe, "lock", "fmt", "--", "true")
	cmd.Dir = e.wt
	cmd.Env = append(os.Environ(), "HERDR_PANE_ID=w1:p3", "LOCK_DIR="+e.lockDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bin/factory lock fmt -- true: %v\n%s", err, out)
	}

	e.export(t)

	wantTrace := otelOracleTraceID(e.roundID, "A1")
	spans := cliSpansByName(e.col.Spans(), "lock.run")
	if len(spans) == 0 {
		t.Fatal("expected at least one lock.run span")
	}
	if got := spans[0]["traceId"]; got != wantTrace {
		t.Errorf("lock.run traceId = %v, want %s", got, wantTrace)
	}
}
