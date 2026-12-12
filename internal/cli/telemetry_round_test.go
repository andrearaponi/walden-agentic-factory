package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

const (
	mkCommand   = "zqcommand71"
	mkNotify    = "zqnotify72"
	mkQuestion  = "zqquestion73"
	mkDecision  = "zqdecision74"
	mkFinding   = "zqfinding75"
	mkSignal    = "zqsignal76"
	mkPiPrompt  = "zqpiprompt77"
	mkArguments = "zqarguments78"
	mkResult    = "zqresult79"
)

var allRoundMarkers = []string{
	mkCommand, mkNotify, mkQuestion, mkDecision, mkFinding,
	mkSignal, mkPiPrompt, mkArguments, mkResult,
}

func roundRuntimeSecrets() (bearer, ghp, sk string) {
	body := "abcdefghijklmnopqrstuvwxyz0123456789"
	return "Bearer qa" + "zwsx" + body, "gh" + "p_" + body, "s" + "k-" + body
}

type otelRoundResult struct {
	mode       string
	roundID    string
	factoryDir string
	homeDir    string
	requests   []telemetrytest.RecordedRequest
	spans      []map[string]any
	logs       []map[string]any
	metrics    []map[string]any

	// R6.AC8 snapshot captured before cleanup.
	daemonPID      int
	daemonAliveErr error
	probeAlive     bool
	statusOut      string

	// R6.AC10 snapshot (metadata mode).
	n503 int

	// R7.AC5 / R7.AC6 snapshot (off mode).
	offReqCount         int
	offStateExists      bool
	offDaemonFilesExist bool
	contrastReqCount    int
	contrastSpoolExists bool

	err error
}

var (
	otelRoundMu    sync.Mutex
	otelRoundCache = map[string]*otelRoundResult{}
)

func getOtelRound(t *testing.T, mode string) *otelRoundResult {
	t.Helper()
	otelRoundMu.Lock()
	res, ok := otelRoundCache[mode]
	if !ok {
		res = executeOtelRound(t, mode)
		otelRoundCache[mode] = res
	}
	otelRoundMu.Unlock()
	if res.err != nil {
		t.Fatalf("round %q setup/execution failed: %v", mode, res.err)
	}
	return res
}

func writeRoundStandins(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Pure POSIX sh stand-in for herdr (zero python3 execution).
	herdrScript := `#!/bin/sh
set -eu
STATE="${FAKE_HERDR_DIR:?}"
mkdir -p "$STATE"
[ -f "$STATE/next" ] || echo 1 > "$STATE/next"
[ -f "$STATE/panes" ] || : > "$STATE/panes"
[ -f "$STATE/agents" ] || : > "$STATE/agents"

next_id() {
  n=$(cat "$STATE/next")
  echo $((n + 1)) > "$STATE/next"
  echo "$n"
}

opt_val() {
  want="$1"
  shift
  while [ "$#" -gt 0 ]; do
    if [ "$1" = "$want" ] && [ "$#" -ge 2 ]; then
      printf '%s\n' "$2"
      return 0
    fi
    shift
  done
  return 1
}

cmd="${1:-} ${2:-}"
case "$cmd" in
  "agent list")
    printf '{"result":{"agents":['
    first=1
    while IFS='	' read -r name pane st; do
      [ -n "$name" ] || continue
      if [ "$first" -eq 0 ]; then printf ','; fi
      first=0
      printf '{"name":"%s","pane_id":"%s","agent_status":"%s"}' "$name" "$pane" "$st"
    done < "$STATE/agents"
    printf ']}}\n'
    exit 0
    ;;
  "tab create")
    tid="t$(next_id)"
    pid="p$(next_id)"
    printf '%s\t%s\t240\t60\n' "$pid" "$tid" >> "$STATE/panes"
    printf '{"result":{"tab":{"tab_id":"%s"},"root_pane":{"pane_id":"%s"}}}\n' "$tid" "$pid"
    exit 0
    ;;
  "pane layout")
    target=$(opt_val --pane "$@")
    tab=$(awk -F '\t' -v p="$target" '$1 == p { print $2; exit }' "$STATE/panes")
    [ -n "$tab" ] || exit 1
    printf '{"result":{"layout":{"panes":['
    first=1
    while IFS='	' read -r pid tid w h; do
      [ "$tid" = "$tab" ] || continue
      if [ "$first" -eq 0 ]; then printf ','; fi
      first=0
      printf '{"pane_id":"%s","rect":{"width":%s,"height":%s}}' "$pid" "$w" "$h"
    done < "$STATE/panes"
    printf ']}}}\n'
    exit 0
    ;;
  "pane split")
    target=$(opt_val --pane "$@")
    tab=$(awk -F '\t' -v p="$target" '$1 == p { print $2; exit }' "$STATE/panes")
    [ -n "$tab" ] || exit 1
    pid="p$(next_id)"
    printf '%s\t%s\t120\t60\n' "$pid" "$tab" >> "$STATE/panes"
    printf '{"result":{"pane":{"pane_id":"%s"}}}\n' "$pid"
    exit 0
    ;;
  "agent start")
    name="$3"
    pane=$(opt_val --pane "$@")
    printf '%s\t%s\tidle\n' "$name" "$pane" >> "$STATE/agents"
    printf '{}\n'
    exit 0
    ;;
  "pane close")
    pane="$3"
    awk -F '\t' -v p="$pane" '$1 != p' "$STATE/panes" > "$STATE/panes.tmp" && mv "$STATE/panes.tmp" "$STATE/panes"
    awk -F '\t' -v p="$pane" '$2 != p' "$STATE/agents" > "$STATE/agents.tmp" && mv "$STATE/agents.tmp" "$STATE/agents"
    printf '{}\n'
    exit 0
    ;;
  "agent prompt"|"notification show")
    printf '{}\n'
    exit 0
    ;;
  *)
    exit 1
    ;;
esac
`
	waldenScript := `#!/bin/sh
case "${1:-}" in
  status)
    printf '{"ok":true,"result":{"documents":[{"name":"requirements.md","status":"in-review","fresh":true},{"name":"design.md","status":"in-review","fresh":true},{"name":"tasks.md","status":"in-review","fresh":true}]}}\n'
    exit 0
    ;;
  review)
    echo "Summary: review gate approved"
    exit 0
    ;;
  release)
    echo "RELEASABLE"
    exit 0
    ;;
  *)
    echo "Summary: ok"
    exit 0
    ;;
esac
`
	noopScript := "#!/bin/sh\nexit 0\n"
	files := map[string]string{
		"herdr":       herdrScript,
		"walden":      waldenScript,
		"osascript":   noopScript,
		"notify-send": noopScript,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func scrubRoundEnv(base []string, overrides map[string]string) []string {
	drop := map[string]bool{
		"OTEL_EXPORTER_OTLP_ENDPOINT":    true,
		"OTEL_EXPORTER_OTLP_HEADERS":     true,
		"OTEL_EXPORTER_OTLP_COMPRESSION": true,
		"OTEL_EXPORTER_OTLP_TIMEOUT":     true,
		"OTEL_SERVICE_NAME":              true,
		"OTEL_RESOURCE_ATTRIBUTES":       true,
		"OTEL_SDK_DISABLED":              true,
		"FACTORY_OTEL_CAPTURE":           true,
		"CLAUDE_CONFIG_DIR":              true,
		"HERDR_ENV":                      true,
		"HERDR_PANE_ID":                  true,
		"FACTORY_NOTIFY_SILENT":          true,
		"HTTP_PROXY":                     true,
		"HTTPS_PROXY":                    true,
		"ALL_PROXY":                      true,
		"http_proxy":                     true,
		"https_proxy":                    true,
		"all_proxy":                      true,
	}
	for k := range overrides {
		drop[k] = true
	}
	var env []string
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok && drop[k] {
			continue
		}
		env = append(env, kv)
	}
	for k, v := range overrides {
		if v == "\x00UNSET" {
			continue
		}
		env = append(env, k+"="+v)
	}
	return env
}

func executeOtelRound(t *testing.T, mode string) (res *otelRoundResult) {
	t.Helper()
	res = &otelRoundResult{mode: mode}

	root, err := os.MkdirTemp("", "wf-otel-round-"+mode+"-*")
	if err != nil {
		res.err = err
		return res
	}
	defer func() { _ = os.RemoveAll(root) }()

	// Build factory binary directly into root so everything cleans up with root.
	repoRoot := otelRepoRoot(t)
	builtBin := filepath.Join(root, "built-factory")
	buildCmd := exec.Command("go", "build", "-o", builtBin, "./cmd/factory")
	buildCmd.Dir = repoRoot
	buildCmd.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "GOWORK=off", "CGO_ENABLED=0")
	if out, berr := buildCmd.CombinedOutput(); berr != nil {
		res.err = fmt.Errorf("go build ./cmd/factory: %v\n%s", berr, out)
		return res
	}

	col := telemetrytest.NewCollector(t)
	defer func() {
		col.Server.CloseClientConnections()
		col.Server.Close()
	}()

	homeDir := filepath.Join(root, "home")
	claudeDir := filepath.Join(homeDir, "claude")
	locksDir := filepath.Join(root, "locks")
	standinDir := filepath.Join(root, "standin")
	herdrStateDir := filepath.Join(root, "herdr-state")
	productDir := filepath.Join(root, "product")
	factoryDir := filepath.Join(root, "factory")

	for _, d := range []string{homeDir, claudeDir, locksDir, herdrStateDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			res.err = err
			return res
		}
	}
	if err := writeRoundStandins(standinDir); err != nil {
		res.err = err
		return res
	}

	res.homeDir = homeDir
	res.factoryDir = factoryDir

	baseOverrides := map[string]string{
		"HOME":               homeDir,
		"CLAUDE_CONFIG_DIR":  claudeDir,
		"LOCK_DIR":           locksDir,
		"TZ":                 "UTC",
		"NO_PROXY":           "127.0.0.1",
		"no_proxy":           "127.0.0.1",
		"PATH":               standinDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"FAKE_HERDR_DIR":     herdrStateDir,
		"HERDR_WORKSPACE_ID": "w1",
	}

	runCmd := func(dir string, extra map[string]string, name string, args ...string) (string, int) {
		ov := make(map[string]string, len(baseOverrides)+len(extra))
		for k, v := range baseOverrides {
			ov[k] = v
		}
		for k, v := range extra {
			ov[k] = v
		}
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = scrubRoundEnv(os.Environ(), ov)
		out, cerr := cmd.CombinedOutput()
		if cerr != nil {
			if ee, ok := cerr.(*exec.ExitError); ok {
				return string(out), ee.ExitCode()
			}
			return string(out) + "\n" + cerr.Error(), -1
		}
		return string(out), 0
	}

	// Step 0: initialize factory and product.
	if out, rc := runCmd(root, nil, builtBin, "init", factoryDir, "--skill", repoRoot, "--name", "e2e round", "--prefix", "t"); rc != 0 {
		res.err = fmt.Errorf("factory init rc=%d: %s", rc, out)
		return res
	}
	if out, rc := runCmd(root, nil, builtBin, "init", "--new-product", productDir, "--skill", repoRoot); rc != 0 {
		res.err = fmt.Errorf("factory init --new-product rc=%d: %s", rc, out)
		return res
	}

	// Pre-E / post-E compatibility: strip telemetry*.py inside scratch factory/bin/ so
	// bin/factory agents up and bin/factory close never spawn Python.
	if matches, gerr := filepath.Glob(filepath.Join(factoryDir, "bin", "telemetry*.py")); gerr == nil {
		for _, m := range matches {
			_ = os.Remove(m)
		}
	}

	// Configure factory.env.
	envPath := filepath.Join(factoryDir, "factory.env")
	rawEnv, err := os.ReadFile(envPath)
	if err != nil {
		res.err = err
		return res
	}
	var envLines []string
	for _, line := range strings.Split(string(rawEnv), "\n") {
		if strings.HasPrefix(line, "LOCK_DIR=") {
			continue
		}
		envLines = append(envLines, line)
	}
	envLines = append(envLines, fmt.Sprintf("LOCK_DIR=%q", locksDir))
	switch mode {
	case "full":
		envLines = append(envLines,
			fmt.Sprintf("OTEL_EXPORTER_OTLP_ENDPOINT=%q", col.URL),
			`FACTORY_OTEL_CAPTURE="full"`,
		)
	case "metadata":
		envLines = append(envLines, fmt.Sprintf("OTEL_EXPORTER_OTLP_ENDPOINT=%q", col.URL))
		codes := make([]int, 500)
		for i := range codes {
			codes[i] = http.StatusServiceUnavailable
		}
		col.SetStatuses(codes...)
	case "off":
		// Leave endpoint unset.
	default:
		res.err = fmt.Errorf("unknown round mode %q", mode)
		return res
	}
	if err := os.WriteFile(envPath, []byte(strings.Join(envLines, "\n")+"\n"), 0o644); err != nil {
		res.err = err
		return res
	}

	res.roundID = otelOracleRoundID(t, factoryDir, "e2e round")

	// Write team.tsv.
	piArgs := "--name {name} --model test/model --append-system-prompt {role_file}"
	claudeArgs := "--name {name} --model test-model --permission-mode auto --append-system-prompt-file {role_file}"
	teamContent := strings.Join([]string{
		"t-orch\torchestrator\tpi\t" + piArgs,
		"t-spec\tspec\tpi\t" + piArgs,
		"t-reviewer\treviewer\tclaude\t" + claudeArgs,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(factoryDir, "team.tsv"), []byte(teamContent), 0o644); err != nil {
		res.err = err
		return res
	}

	// Create bare origin + worktree wt/app/feat for item A.
	bareRepo := filepath.Join(root, "repos", "app.git")
	wtDir := filepath.Join(factoryDir, "wt", "app", "feat")
	if err := os.MkdirAll(filepath.Dir(bareRepo), 0o755); err != nil {
		res.err = err
		return res
	}
	gitEnv := map[string]string{
		"GIT_AUTHOR_NAME":     "Round Test",
		"GIT_AUTHOR_EMAIL":    "round@example.invalid",
		"GIT_COMMITTER_NAME":  "Round Test",
		"GIT_COMMITTER_EMAIL": "round@example.invalid",
		"GIT_CONFIG_NOSYSTEM": "1",
	}
	if out, rc := runCmd(root, gitEnv, "git", "init", "--bare", "-q", "-b", "main", bareRepo); rc != 0 {
		res.err = fmt.Errorf("git init bare: %s", out)
		return res
	}
	if err := os.MkdirAll(filepath.Dir(wtDir), 0o755); err != nil {
		res.err = err
		return res
	}
	if out, rc := runCmd(root, gitEnv, "git", "clone", "-q", bareRepo, wtDir); rc != 0 {
		res.err = fmt.Errorf("git clone: %s", out)
		return res
	}
	if err := os.MkdirAll(filepath.Join(wtDir, ".walden", "specs", "feat"), 0o755); err != nil {
		res.err = err
		return res
	}
	if err := os.WriteFile(filepath.Join(wtDir, "README"), []byte("hello\n"), 0o644); err != nil {
		res.err = err
		return res
	}
	reqDoc := "---\nstatus: in-review\napproved_at:\n---\n\n# The requirements\n\nOne sentence.\n"
	if err := os.WriteFile(filepath.Join(wtDir, ".walden", "specs", "feat", "requirements.md"), []byte(reqDoc), 0o644); err != nil {
		res.err = err
		return res
	}
	if out, rc := runCmd(wtDir, gitEnv, "git", "checkout", "-q", "-b", "main"); rc != 0 {
		res.err = fmt.Errorf("git checkout -b main: %s", out)
		return res
	}
	if out, rc := runCmd(wtDir, gitEnv, "git", "add", "README"); rc != 0 {
		res.err = fmt.Errorf("git add README: %s", out)
		return res
	}
	if out, rc := runCmd(wtDir, gitEnv, "git", "commit", "-q", "-m", "initial"); rc != 0 {
		res.err = fmt.Errorf("git commit initial: %s", out)
		return res
	}
	if out, rc := runCmd(wtDir, gitEnv, "git", "push", "-q", "origin", "main"); rc != 0 {
		res.err = fmt.Errorf("git push origin main: %s", out)
		return res
	}
	if out, rc := runCmd(wtDir, gitEnv, "git", "checkout", "-q", "-b", "feat"); rc != 0 {
		res.err = fmt.Errorf("git checkout -b feat: %s", out)
		return res
	}
	if out, rc := runCmd(wtDir, gitEnv, "git", "add", ".walden"); rc != 0 {
		res.err = fmt.Errorf("git add .walden: %s", out)
		return res
	}
	if out, rc := runCmd(wtDir, gitEnv, "git", "commit", "-q", "-m", "requirements of feat"); rc != 0 {
		res.err = fmt.Errorf("git commit feat: %s", out)
		return res
	}

	// Failing post hook for r-dirty.
	if err := os.WriteFile(filepath.Join(factoryDir, "hooks", "r-dirty.post.sh"), []byte("false\n"), 0o755); err != nil {
		res.err = err
		return res
	}

	factoryBin := filepath.Join(factoryDir, "bin", "factory")

	// Seed items A and B via temporary panes.tsv.
	if err := os.MkdirAll(filepath.Join(factoryDir, "state"), 0o755); err != nil {
		res.err = err
		return res
	}
	if err := os.WriteFile(filepath.Join(factoryDir, "state", "panes.tsv"), []byte("t-orch\tw0:orch\tw0:t1\n"), 0o644); err != nil {
		res.err = err
		return res
	}
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_PANE_ID": "w0:orch"}, factoryBin,
		"item", "add", "A", "--title", "Item A", "--kind", "feature", "--source", "test", "--worktree", "app=wt/app/feat", "--feature", "feat"); rc != 0 {
		res.err = fmt.Errorf("item add A rc=%d: %s", rc, out)
		return res
	}
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_PANE_ID": "w0:orch"}, factoryBin,
		"assign", "A", "--to", "t-spec", "--step", "spec"); rc != 0 {
		res.err = fmt.Errorf("assign A spec rc=%d: %s", rc, out)
		return res
	}
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_PANE_ID": "w0:orch"}, factoryBin,
		"item", "add", "B", "--title", "Item B", "--kind", "feature", "--source", "test", "--worktree", "app=wt/app/other", "--feature", "other"); rc != 0 {
		res.err = fmt.Errorf("item add B rc=%d: %s", rc, out)
		return res
	}
	_ = os.Remove(filepath.Join(factoryDir, "state", "panes.tsv"))

	// Step 1: agents up and Go telemetry daemon.
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_ENV": "1"}, factoryBin, "agents", "up"); rc != 0 {
		res.err = fmt.Errorf("agents up rc=%d: %s", rc, out)
		return res
	}

	var daemonPID int
	defer func() {
		if daemonPID > 0 {
			_ = syscall.Kill(daemonPID, syscall.SIGKILL)
		}
	}()

	if mode != "off" {
		interval := "0.2"
		if mode == "metadata" {
			interval = "5"
		}
		out, rc := runCmd(factoryDir, map[string]string{"HERDR_ENV": "1"}, factoryBin,
			"telemetry", "daemon", "--interval", interval, "--sample-interval", "60")
		if rc != 0 {
			res.err = fmt.Errorf("telemetry daemon rc=%d: %s", rc, out)
			return res
		}
		if m := regexp.MustCompile(`pid (\d+)`).FindStringSubmatch(out); len(m) == 2 {
			daemonPID, _ = strconv.Atoi(m[1])
		}
		if daemonPID == 0 {
			if raw, rerr := os.ReadFile(filepath.Join(factoryDir, "state", "telemetry", "daemon.pid")); rerr == nil {
				daemonPID, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
			}
		}
		res.daemonPID = daemonPID
	}

	// Read agent pane IDs.
	panesBytes, err := os.ReadFile(filepath.Join(factoryDir, "state", "panes.tsv"))
	if err != nil {
		res.err = fmt.Errorf("read panes.tsv: %v", err)
		return res
	}
	panes := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(panesBytes)), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) >= 2 {
			panes[cols[0]] = cols[1]
		}
	}
	orchPane, specPane, revPane := panes["t-orch"], panes["t-spec"], panes["t-reviewer"]
	if orchPane == "" || specPane == "" || revPane == "" {
		res.err = fmt.Errorf("missing panes from panes.tsv: %v", panes)
		return res
	}

	secBearer, secGHP, secSK := roundRuntimeSecrets()

	// Step 2: three lock runs in wt/app/feat.
	if out, rc := runCmd(wtDir, nil, factoryBin, "lock", "r-ok", "--", "true", mkCommand, secBearer); rc != 0 {
		res.err = fmt.Errorf("lock r-ok rc=%d: %s", rc, out)
		return res
	}
	{
		// Redirect stdout/stderr to /dev/null so no pipe stays open while sleep ends.
		cmd := exec.Command(factoryBin, "lock", "r-timeout", "--run-timeout", "1", "--", "sleep", "30")
		cmd.Dir = wtDir
		cmd.Env = scrubRoundEnv(os.Environ(), baseOverrides)
		cmd.Stdout = nil
		cmd.Stderr = nil
		err := cmd.Run()
		rc := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				rc = ee.ExitCode()
			} else {
				rc = -1
			}
		}
		if rc != 124 {
			res.err = fmt.Errorf("lock r-timeout rc=%d, want 124", rc)
			return res
		}
	}
	if out, rc := runCmd(wtDir, nil, factoryBin, "lock", "r-dirty", "--", "true"); rc != 0 {
		res.err = fmt.Errorf("lock r-dirty rc=%d: %s", rc, out)
		return res
	}

	// Step 3: approve A requirements + preflight.
	if out, rc := runCmd(wtDir, map[string]string{"HERDR_PANE_ID": "\x00UNSET"}, factoryBin, "approve", "A", "requirements"); rc != 0 {
		res.err = fmt.Errorf("approve A requirements rc=%d: %s", rc, out)
		return res
	}
	if out, rc := runCmd(factoryDir, nil, factoryBin, "preflight", wtDir, "feat"); rc != 0 && rc != 1 {
		res.err = fmt.Errorf("preflight rc=%d: %s", rc, out)
		return res
	}

	// Step 4: notify.
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_ENV": "1", "FACTORY_NOTIFY_SILENT": "\x00UNSET"}, factoryBin,
		"notify", "a decision waits", mkNotify); rc != 0 {
		res.err = fmt.Errorf("notify rc=%d: %s", rc, out)
		return res
	}

	// Step 5: ask Q1 (blocking, A) and Q2 (non-blocking, B), then telemetry sample.
	q1Bytes, _ := json.Marshal(map[string]any{
		"audience":    "operator",
		"blocking":    true,
		"question":    fmt.Sprintf("Which contract? %s %s", mkQuestion, secGHP),
		"options":     []string{"A", "B"},
		"recommended": "A",
	})
	q2Bytes, _ := json.Marshal(map[string]any{
		"audience": "operator",
		"blocking": false,
		"question": "Which name?",
		"default":  "A",
	})
	q1Path := filepath.Join(root, "q1.json")
	q2Path := filepath.Join(root, "q2.json")
	if err := os.WriteFile(q1Path, q1Bytes, 0o644); err != nil {
		res.err = err
		return res
	}
	if err := os.WriteFile(q2Path, q2Bytes, 0o644); err != nil {
		res.err = err
		return res
	}
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_PANE_ID": orchPane}, factoryBin, "ask", "--item", "A", "--file", q1Path); rc != 0 {
		res.err = fmt.Errorf("ask q1 rc=%d: %s", rc, out)
		return res
	}
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_PANE_ID": orchPane}, factoryBin, "ask", "--item", "B", "--file", q2Path); rc != 0 {
		res.err = fmt.Errorf("ask q2 rc=%d: %s", rc, out)
		return res
	}
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_ENV": "1"}, factoryBin, "telemetry", "sample"); rc != 0 {
		res.err = fmt.Errorf("telemetry sample1 rc=%d: %s", rc, out)
		return res
	}

	// Step 6: assign A to round0, answer Q1, review submit A, signal.
	headOut, rc := runCmd(wtDir, gitEnv, "git", "rev-parse", "HEAD")
	if rc != 0 {
		res.err = fmt.Errorf("git rev-parse HEAD: %s", headOut)
		return res
	}
	headA := strings.TrimSpace(headOut)
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_PANE_ID": orchPane}, factoryBin,
		"assign", "A", "--to", "t-reviewer", "--step", "round0", "--on", "design", "--commit", "app="+headA); rc != 0 {
		res.err = fmt.Errorf("assign A round0 rc=%d: %s", rc, out)
		return res
	}
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_PANE_ID": "\x00UNSET"}, factoryBin,
		"answer", "1", "--by", "operator", "--text", "A "+mkDecision); rc != 0 {
		res.err = fmt.Errorf("answer 1 rc=%d: %s", rc, out)
		return res
	}
	roundJSON, _ := json.Marshal(map[string]any{
		"round":   0,
		"on":      "design",
		"commits": map[string]string{"app": headA},
		"findings": []map[string]any{
			{"severity": "major", "owner": "t-spec", "place": "design.md:1", "title": mkFinding},
		},
	})
	roundPath := filepath.Join(root, "round.json")
	if err := os.WriteFile(roundPath, roundJSON, 0o644); err != nil {
		res.err = err
		return res
	}
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_PANE_ID": revPane}, factoryBin, "review", "submit", "A", "--file", roundPath); rc != 0 {
		res.err = fmt.Errorf("review submit A rc=%d: %s", rc, out)
		return res
	}
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_PANE_ID": specPane}, factoryBin,
		"signal", "the round was told "+mkSignal, "--source", "board/A"); rc != 0 {
		res.err = fmt.Errorf("signal rc=%d: %s", rc, out)
		return res
	}

	// Step 7: write pi and Claude Code sessions atomically with timestamps strictly after step 6's item.assigned.
	sessionBase := time.Now().UTC().Add(2 * time.Second).Truncate(time.Second) // clock-bound
	iso := func(sec int) string {
		return sessionBase.Add(time.Duration(sec) * time.Second).Format("2006-01-02T15:04:05.000Z") // clock-bound
	}
	ms := func(sec int) int64 {
		return sessionBase.Add(time.Duration(sec) * time.Second).UnixMilli() // clock-bound
	}

	piDir := piSessionDir(t, homeDir, factoryDir)
	ccDir := filepath.Join(claudeDir, "projects", claudeSlug(factoryDir))
	if err := os.MkdirAll(ccDir, 0o755); err != nil {
		res.err = err
		return res
	}
	usagePi := map[string]any{
		"input": 10, "output": 20, "cacheRead": 5, "cacheWrite": 1,
		"cost": map[string]any{"total": 0.01},
	}
	piLines := []map[string]any{
		{"type": "session", "id": "rnd-pi", "timestamp": iso(0), "cwd": factoryDir},
		{"type": "session_info", "id": "si-1", "timestamp": iso(0), "name": "t-spec"},
		{
			"type": "message", "id": "pu-1", "timestamp": iso(1),
			"message": map[string]any{
				"role": "user", "timestamp": ms(1),
				"content": []any{map[string]any{"type": "text", "text": "Item A: " + mkPiPrompt + " read the board"}},
			},
		},
		{
			"type": "message", "id": "pa-1", "timestamp": iso(3),
			"message": map[string]any{
				"role": "assistant", "timestamp": ms(3), "model": "m-one", "provider": "p-one",
				"durationMs": 2000, "usage": usagePi,
				"content": []any{
					map[string]any{"type": "text", "text": "reading"},
					map[string]any{"type": "toolCall", "id": "tc-1", "name": "bash", "arguments": map[string]any{"command": "ls"}},
				},
			},
		},
		{
			"type": "message", "id": "pr-1", "timestamp": iso(4),
			"message": map[string]any{
				"role": "toolResult", "toolCallId": "tc-1", "toolName": "bash",
				"timestamp": ms(4), "durationMs": 500, "isError": false,
				"content": []any{map[string]any{"type": "text", "text": "ok"}},
			},
		},
		{"type": "compaction", "id": "cp-1", "timestamp": iso(5), "summary": "s", "usage": usagePi},
		{
			"type": "message", "id": "pu-2", "timestamp": iso(6),
			"message": map[string]any{
				"role": "user", "timestamp": ms(6),
				"content": []any{map[string]any{"type": "text", "text": "thanks"}},
			},
		},
	}
	ccPath := filepath.Join(factoryDir, "wt", "app", "feat", "README")
	ccLines := []map[string]any{
		{
			"type": "user", "sessionId": "rnd-cc", "agentName": "t-reviewer", "uuid": "u-100",
			"isSidechain": false, "timestamp": iso(10),
			"message": map[string]any{"role": "user", "content": "look at the readme"},
		},
		{
			"type": "assistant", "sessionId": "rnd-cc", "agentName": "t-reviewer", "uuid": "u-120",
			"isSidechain": false, "timestamp": iso(12),
			"message": map[string]any{
				"role": "assistant", "model": "c-model", "id": "cm-1",
				"content": []any{
					map[string]any{"type": "text", "text": "reading"},
					map[string]any{
						"type": "tool_use", "id": "cu-1", "name": "Read",
						"input": map[string]any{"file_path": ccPath, "note": mkArguments},
					},
				},
				"usage": map[string]any{
					"input_tokens": 11, "output_tokens": 22,
					"cache_read_input_tokens": 3, "cache_creation_input_tokens": 1,
				},
			},
		},
		{
			"type": "user", "sessionId": "rnd-cc", "agentName": "t-reviewer", "uuid": "u-130",
			"isSidechain": false, "timestamp": iso(13),
			"message": map[string]any{
				"role": "user",
				"content": []any{map[string]any{
					"type":        "tool_result",
					"tool_use_id": "cu-1",
					"content":     mkResult + " " + secSK,
				}},
			},
		},
		{
			"type": "user", "sessionId": "rnd-cc", "agentName": "t-reviewer", "uuid": "u-140",
			"isSidechain": false, "timestamp": iso(14),
			"message": map[string]any{"role": "user", "content": "thanks"},
		},
		{
			"type": "cost-state", "totalCostUSD": 0.05,
		},
	}
	if err := writeJSONLAtomic(filepath.Join(piDir, "rnd-pi.jsonl"), piLines); err != nil {
		res.err = err
		return res
	}
	if err := writeJSONLAtomic(filepath.Join(ccDir, "rnd-cc.jsonl"), ccLines); err != nil {
		res.err = err
		return res
	}

	// Step 8: hold r-held via file synchronization while running telemetry sample.
	heldFile := filepath.Join(root, "held")
	releaseFile := filepath.Join(root, "release")
	holderCmd := exec.Command(factoryBin, "lock", "r-held", "--",
		"sh", "-c", `touch "$1"; n=0; while [ ! -e "$2" ] && [ "$n" -lt 1200 ]; do n=$((n + 1)); sleep 0.05; done`,
		"sh", heldFile, releaseFile)
	holderCmd.Dir = factoryDir
	holderCmd.Env = scrubRoundEnv(os.Environ(), baseOverrides)
	if err := holderCmd.Start(); err != nil {
		res.err = fmt.Errorf("start r-held: %v", err)
		return res
	}
	defer func() {
		_ = os.WriteFile(releaseFile, nil, 0o644)
		_ = holderCmd.Wait()
	}()
	deadline := time.Now().Add(10 * time.Second) // clock-bound
	for {
		if _, err := os.Stat(heldFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			res.err = fmt.Errorf("r-held did not signal held within 10s")
			return res
		}
		time.Sleep(20 * time.Millisecond)
	}
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_ENV": "1"}, factoryBin, "telemetry", "sample"); rc != 0 {
		res.err = fmt.Errorf("telemetry sample2 rc=%d: %s", rc, out)
		return res
	}
	if err := os.WriteFile(releaseFile, nil, 0o644); err != nil {
		res.err = err
		return res
	}
	if err := holderCmd.Wait(); err != nil {
		res.err = fmt.Errorf("r-held wait: %v", err)
		return res
	}

	// Step 9: agents remove t-reviewer.
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_ENV": "1"}, factoryBin, "agents", "remove", "t-reviewer"); rc != 0 {
		res.err = fmt.Errorf("agents remove rc=%d: %s", rc, out)
		return res
	}

	// Step 10: close, telemetry stop, telemetry export --final.
	if out, rc := runCmd(factoryDir, map[string]string{"HERDR_ENV": "\x00UNSET"}, factoryBin, "close", "--product", productDir); rc != 0 {
		res.err = fmt.Errorf("close rc=%d: %s", rc, out)
		return res
	}
	if out, rc := runCmd(factoryDir, nil, factoryBin, "telemetry", "stop"); rc != 0 {
		res.err = fmt.Errorf("telemetry stop rc=%d: %s", rc, out)
		return res
	}
	finalOut, finalRC := runCmd(factoryDir, nil, factoryBin, "telemetry", "export", "--final")
	switch mode {
	case "full", "off":
		if finalRC != 0 {
			res.err = fmt.Errorf("telemetry export --final rc=%d: %s", finalRC, finalOut)
			return res
		}
	case "metadata":
		if finalRC != 1 {
			res.err = fmt.Errorf("metadata telemetry export --final against 503 rc=%d, want 1: %s", finalRC, finalOut)
			return res
		}
		res.n503 = len(col.Requests())
		col.SetStatuses() // flip to 200 OK
		if out, rc := runCmd(factoryDir, nil, factoryBin, "telemetry", "export"); rc != 0 {
			res.err = fmt.Errorf("metadata post-flip telemetry export rc=%d: %s", rc, out)
			return res
		}
	}

	// Post-round observations before cleanup.
	if mode == "full" {
		if daemonPID > 0 {
			res.daemonAliveErr = syscall.Kill(daemonPID, 0)
			if res.daemonAliveErr == syscall.ESRCH {
				daemonPID = 0 // already dead; skip SIGKILL in defer
			}
		}
		res.probeAlive = telemetry.ProbeDaemon(filepath.Join(factoryDir, "state", "telemetry"))
		stOut, stRC := runCmd(factoryDir, nil, factoryBin, "telemetry", "status")
		if stRC != 0 {
			res.err = fmt.Errorf("telemetry status rc=%d: %s", stRC, stOut)
			return res
		}
		res.statusOut = stOut
	}

	if mode == "off" {
		res.offReqCount = len(col.Requests())
		if _, err := os.Stat(filepath.Join(factoryDir, "state", "telemetry")); err == nil {
			res.offStateExists = true
		}
		for _, fn := range []string{"daemon.pid", "daemon.lock"} {
			if _, err := os.Stat(filepath.Join(factoryDir, "state", "telemetry", fn)); err == nil {
				res.offDaemonFilesExist = true
			}
		}
		// Contrast call with endpoint set.
		contrastEnv := map[string]string{
			"HERDR_ENV":                   "1",
			"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		}
		_, _ = runCmd(factoryDir, contrastEnv, factoryBin, "notify", "contrast", "a notification")
		if _, err := os.Stat(filepath.Join(factoryDir, "state", "telemetry", "events.jsonl")); err == nil {
			res.contrastSpoolExists = true
		}
		_, _ = runCmd(factoryDir, contrastEnv, factoryBin, "telemetry", "export")
		res.contrastReqCount = len(col.Requests())
	}

	res.requests = col.Requests()
	res.spans = col.Spans()
	res.logs = col.Logs()
	res.metrics = col.Metrics()
	return res
}

func claudeSlug(factoryDir string) string {
	abs, err := filepath.Abs(factoryDir)
	if err != nil {
		abs = factoryDir
	}
	var b strings.Builder
	for _, r := range abs {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func writeJSONLAtomic(dst string, lines []map[string]any) error {
	var buf bytes.Buffer
	for _, obj := range lines {
		b, err := json.Marshal(obj)
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func roundDecodedPayloads(reqs []telemetrytest.RecordedRequest) string {
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	enc.SetEscapeHTML(false)
	for _, req := range reqs {
		if req.Body == nil {
			continue
		}
		_ = enc.Encode(req.Body)
	}
	return sb.String()
}

func roundEventsByName(logs []map[string]any, name string) []map[string]any {
	var out []map[string]any
	for _, lr := range logs {
		if otelAttrStr(telemetrytest.AttrMap(lr["attributes"]), "event.name") == name {
			out = append(out, lr)
		}
	}
	return out
}

func TestOtelDocs_R6_AC1_ItemATraceAndPhase(t *testing.T) {
	r := getOtelRound(t, "full")
	wantTraceA := otelOracleTraceID(r.roundID, "A")

	wantSpans := []string{
		"lock.run", "walden.approve", "delivery.preflight", "item.phase",
		"agent.session", "agent.turn", "gen_ai.chat", "agent.tool_call",
		"agent.compaction", "factory.item",
	}
	for _, name := range wantSpans {
		got := cliSpansByName(r.spans, name)
		if len(got) == 0 {
			t.Errorf("missing span %q", name)
			continue
		}
		for _, sp := range got {
			attrs := telemetrytest.AttrMap(sp["attributes"])
			if name == "lock.run" && otelAttrStr(attrs, "lock.resource") == "r-held" {
				continue
			}
			if sp["traceId"] != wantTraceA {
				t.Errorf("span %q traceId = %v, want %s", name, sp["traceId"], wantTraceA)
			}
		}
	}

	// Session spans belonging to item A must carry factory.item.phase (via S+L bridge).
	for _, name := range []string{"agent.session", "agent.turn", "gen_ai.chat", "agent.tool_call", "agent.compaction"} {
		for _, sp := range cliSpansByName(r.spans, name) {
			if sp["traceId"] != wantTraceA {
				continue
			}
			attrs := telemetrytest.AttrMap(sp["attributes"])
			if phase := otelAttrStr(attrs, "factory.item.phase"); phase == "" {
				t.Errorf("item A session span %q missing factory.item.phase", name)
			}
		}
	}

	wantLogs := []string{"lock.incident", "operator.question", "operator.decision", "review.finding.opened"}
	for _, name := range wantLogs {
		got := roundEventsByName(r.logs, name)
		if len(got) == 0 {
			t.Errorf("missing log %q", name)
			continue
		}
		for _, lr := range got {
			attrs := telemetrytest.AttrMap(lr["attributes"])
			if name == "operator.question" && otelAttrStr(attrs, "operator.question.number") == "2" {
				continue
			}
			if lr["traceId"] != wantTraceA {
				t.Errorf("log %q traceId = %v, want %s", name, lr["traceId"], wantTraceA)
			}
		}
	}
}

func TestOtelDocs_R6_AC2_ClaudePathAttribution(t *testing.T) {
	r := getOtelRound(t, "full")
	wantTraceA := otelOracleTraceID(r.roundID, "A")

	for _, name := range []string{"agent.turn", "gen_ai.chat"} {
		var matched []map[string]any
		for _, sp := range cliSpansByName(r.spans, name) {
			attrs := telemetrytest.AttrMap(sp["attributes"])
			if otelAttrStr(attrs, "agent.kind") == "claude" {
				matched = append(matched, sp)
			}
		}
		if len(matched) == 0 {
			t.Fatalf("expected at least one claude %s span", name)
		}
		for _, sp := range matched {
			if sp["traceId"] != wantTraceA {
				t.Errorf("claude %s traceId = %v, want %s", name, sp["traceId"], wantTraceA)
			}
			attrs := telemetrytest.AttrMap(sp["attributes"])
			if got := otelAttrStr(attrs, "factory.item.source"); got != "path" {
				t.Errorf("claude %s factory.item.source = %q, want path", name, got)
			}
		}
	}
}

func TestOtelDocs_R6_AC3_ItemBQuestionTrace(t *testing.T) {
	r := getOtelRound(t, "full")
	traceA := otelOracleTraceID(r.roundID, "A")
	traceB := otelOracleTraceID(r.roundID, "B")
	if traceA == traceB {
		t.Fatalf("expected distinct trace IDs for A and B")
	}

	var matched []map[string]any
	for _, lr := range roundEventsByName(r.logs, "operator.question") {
		attrs := telemetrytest.AttrMap(lr["attributes"])
		if otelAttrStr(attrs, "operator.question.number") == "2" {
			matched = append(matched, lr)
		}
	}
	if len(matched) == 0 {
		t.Fatal("missing operator.question log for question 2 (item B)")
	}
	for _, lr := range matched {
		if lr["traceId"] != traceB {
			t.Errorf("question 2 traceId = %v, want %s", lr["traceId"], traceB)
		}
	}
}

func TestOtelDocs_R6_AC4_RoundLogsTrace(t *testing.T) {
	r := getOtelRound(t, "full")
	traceRound := otelOracleTraceID(r.roundID, "")

	for _, name := range []string{"operator.notify", "agent.lifecycle", "retro.signal", "factory.attention", "round.closed"} {
		got := roundEventsByName(r.logs, name)
		if len(got) == 0 {
			t.Errorf("missing round log %q", name)
			continue
		}
		for _, lr := range got {
			if lr["traceId"] != traceRound {
				t.Errorf("round log %q traceId = %v, want %s", name, lr["traceId"], traceRound)
			}
		}
	}
}

func TestOtelDocs_R6_AC5_AgentTurnLinksToRound(t *testing.T) {
	r := getOtelRound(t, "full")
	traceA := otelOracleTraceID(r.roundID, "A")
	traceRound := otelOracleTraceID(r.roundID, "")

	var turnsA []map[string]any
	for _, sp := range cliSpansByName(r.spans, "agent.turn") {
		if sp["traceId"] == traceA {
			turnsA = append(turnsA, sp)
		}
	}
	if len(turnsA) == 0 {
		t.Fatal("expected at least one agent.turn span for item A")
	}
	for _, sp := range turnsA {
		links, _ := sp["links"].([]any)
		if len(links) != 1 {
			t.Errorf("agent.turn %v has %d links, want 1", sp["spanId"], len(links))
			continue
		}
		link, _ := links[0].(map[string]any)
		if link["traceId"] != traceRound {
			t.Errorf("agent.turn %v link traceId = %v, want %s", sp["spanId"], link["traceId"], traceRound)
		}
	}
}

func TestOtelDocs_R6_AC6_ResourceRoundIDAndGoSDK(t *testing.T) {
	r := getOtelRound(t, "full")
	if len(r.requests) == 0 {
		t.Fatal("expected at least one OTLP request")
	}
	for i, req := range r.requests {
		attrs := telemetrytest.ResourceAttrs(req)
		if attrs["factory.round.id"] != r.roundID {
			t.Errorf("request %d (%s) factory.round.id = %q, want %q", i, req.Path, attrs["factory.round.id"], r.roundID)
		}
		if attrs["telemetry.sdk.language"] != "go" {
			t.Errorf("request %d (%s) telemetry.sdk.language = %q, want go", i, req.Path, attrs["telemetry.sdk.language"])
		}
	}
}

func TestOtelDocs_R6_AC7_TenMetricsReceived(t *testing.T) {
	r := getOtelRound(t, "full")
	have := map[string]bool{}
	for _, m := range r.metrics {
		name, _ := m["name"].(string)
		for _, k := range []string{"gauge", "sum", "histogram"} {
			if body, ok := m[k].(map[string]any); ok {
				if pts, ok := body["dataPoints"].([]any); ok && len(pts) > 0 {
					have[name] = true
				}
			}
		}
	}
	want := []string{
		"factory.items",
		"factory.agents",
		"factory.questions.blocking",
		"factory.questions.non_blocking",
		"factory.lock.held_seconds",
		"factory.disk.free_gb",
		"factory.attention.count",
		"gen_ai.client.token.usage",
		"gen_ai.client.operation.duration",
		"factory.cost.usd",
	}
	for _, name := range want {
		if !have[name] {
			t.Errorf("missing metric with data points: %s", name)
		}
	}
}

func TestOtelDocs_R6_AC8_CloseStopFinalNoDaemonNoPending(t *testing.T) {
	r := getOtelRound(t, "full")
	if r.daemonPID <= 0 {
		t.Fatal("expected non-zero daemon pid from step 1")
	}
	if r.daemonAliveErr != syscall.ESRCH {
		t.Errorf("daemon pid %d still alive or unexpected kill error: %v", r.daemonPID, r.daemonAliveErr)
	}
	if r.probeAlive {
		t.Error("telemetry.ProbeDaemon reported daemon still running after stop")
	}
	if !strings.Contains(r.statusOut, "daemon: not running") {
		t.Errorf("telemetry status missing 'daemon: not running':\n%s", r.statusOut)
	}
	if !strings.Contains(r.statusOut, "pending: events.jsonl 0 bytes") {
		t.Errorf("telemetry status missing 'pending: events.jsonl 0 bytes':\n%s", r.statusOut)
	}
}

func parseCatalogNames(runningMD string) map[string]bool {
	_, after, ok := strings.Cut(runningMD, "## 11. Telemetry")
	if !ok {
		return nil
	}
	if next := strings.Index(after, "\n## "); next >= 0 {
		after = after[:next]
	}
	names := map[string]bool{}
	inTable := false
	for _, line := range strings.Split(after, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inTable {
			if trimmed == "| Name | Kind | Written by | Trace |" {
				inTable = true
			}
			continue
		}
		if !strings.HasPrefix(trimmed, "|") {
			break
		}
		cols := strings.Split(strings.Trim(trimmed, "|"), "|")
		if len(cols) < 4 {
			continue
		}
		first := strings.TrimSpace(cols[0])
		if strings.HasPrefix(first, "`") && strings.HasSuffix(first, "`") && len(first) > 2 {
			names[first[1:len(first)-1]] = true
		}
	}
	return names
}

func missingCatalogNames(received, catalog map[string]bool) []string {
	var missing []string
	for name := range received {
		if !catalog[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	return missing
}

func TestOtelDocs_R6_AC9_CatalogCoversAllReceivedNames(t *testing.T) {
	r := getOtelRound(t, "full")
	received := map[string]bool{}
	for _, sp := range r.spans {
		if name, ok := sp["name"].(string); ok && name != "" {
			received[name] = true
		}
	}
	for _, lr := range r.logs {
		if name := otelAttrStr(telemetrytest.AttrMap(lr["attributes"]), "event.name"); name != "" {
			received[name] = true
		}
	}
	for _, m := range r.metrics {
		if name, ok := m["name"].(string); ok && name != "" {
			received[name] = true
		}
	}
	if len(received) == 0 {
		t.Fatal("no received names in full round")
	}

	rawDoc, err := os.ReadFile(filepath.Join(otelRepoRoot(t), "references", "running.md"))
	if err != nil {
		t.Fatal(err)
	}
	docStr := string(rawDoc)
	catalog := parseCatalogNames(docStr)
	if missing := missingCatalogNames(received, catalog); len(missing) > 0 {
		t.Errorf("received names missing from references/running.md catalog: %v", missing)
	}

	// Negative contrast: removing the agent.compaction row from an in-memory copy must fail and name agent.compaction.
	var stripped []string
	for _, line := range strings.Split(docStr, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "| `agent.compaction` |") {
			continue
		}
		stripped = append(stripped, line)
	}
	badCatalog := parseCatalogNames(strings.Join(stripped, "\n"))
	badMissing := missingCatalogNames(received, badCatalog)
	foundCompaction := false
	for _, m := range badMissing {
		if m == "agent.compaction" {
			foundCompaction = true
		}
	}
	if !foundCompaction {
		t.Fatalf("negative contrast failed: removing agent.compaction row yielded missing=%v, expected agent.compaction", badMissing)
	}
}

func TestOtelDocs_R7_AC2_FullExportsAllMarkers(t *testing.T) {
	r := getOtelRound(t, "full")
	decoded := roundDecodedPayloads(r.requests)
	for _, mk := range allRoundMarkers {
		if !strings.Contains(decoded, mk) {
			t.Errorf("full capture missing marker %q in decoded OTLP payloads", mk)
		}
	}
}

func TestOtelDocs_R7_AC3_FullRedactsSecrets(t *testing.T) {
	r := getOtelRound(t, "full")
	decoded := roundDecodedPayloads(r.requests)
	secBearer, secGHP, secSK := roundRuntimeSecrets()

	for label, sec := range map[string]string{"Bearer": secBearer, "ghp_": secGHP, "sk-": secSK} {
		if strings.Contains(decoded, sec) {
			t.Errorf("full capture leaked raw %s secret in decoded OTLP payloads", label)
		}
	}

	// Verify [REDACTED] appears in the cleaned attributes for all three sources.
	var lockRedacted, questionRedacted, toolRedacted bool
	for _, sp := range cliSpansByName(r.spans, "lock.run") {
		attrs := telemetrytest.AttrMap(sp["attributes"])
		if strings.Contains(otelAttrStr(attrs, "command"), "[REDACTED]") {
			lockRedacted = true
		}
	}
	for _, lr := range roundEventsByName(r.logs, "operator.question") {
		attrs := telemetrytest.AttrMap(lr["attributes"])
		if strings.Contains(otelAttrStr(attrs, "operator.question.text"), "[REDACTED]") {
			questionRedacted = true
		}
	}
	for _, sp := range cliSpansByName(r.spans, "agent.tool_call") {
		attrs := telemetrytest.AttrMap(sp["attributes"])
		if strings.Contains(otelAttrStr(attrs, "gen_ai.tool.call.result"), "[REDACTED]") {
			toolRedacted = true
		}
	}
	if !lockRedacted {
		t.Error("expected [REDACTED] in lock.run lock.command attribute")
	}
	if !questionRedacted {
		t.Error("expected [REDACTED] in operator.question operator.question.text attribute")
	}
	if !toolRedacted {
		t.Error("expected [REDACTED] in agent.tool_call gen_ai.tool.call.result attribute")
	}
}

func TestOtelDocs_R7_AC4_NoFactoryOrHomePaths(t *testing.T) {
	r := getOtelRound(t, "full")
	decoded := roundDecodedPayloads(r.requests)

	realFactory, err := filepath.EvalSymlinks(r.factoryDir)
	if err != nil {
		realFactory = r.factoryDir
	}
	realHome, err := filepath.EvalSymlinks(r.homeDir)
	if err != nil {
		realHome = r.homeDir
	}

	for label, p := range map[string]string{
		"factoryDir":  r.factoryDir,
		"realFactory": realFactory,
		"homeDir":     r.homeDir,
		"realHome":    realHome,
	} {
		if p != "" && strings.Contains(decoded, p) {
			t.Errorf("full capture leaked %s (%q) in decoded OTLP payloads", label, p)
		}
	}
	if !strings.Contains(decoded, "<factory>") {
		t.Error("expected <factory> placeholder in decoded OTLP payloads")
	}
}

func spansFromRequests(reqs []telemetrytest.RecordedRequest) []map[string]any {
	var out []map[string]any
	for _, req := range reqs {
		if req.Body == nil {
			continue
		}
		rss, _ := req.Body["resourceSpans"].([]any)
		for _, rsRaw := range rss {
			rs, _ := rsRaw.(map[string]any)
			sss, _ := rs["scopeSpans"].([]any)
			for _, ssRaw := range sss {
				ss, _ := ssRaw.(map[string]any)
				sps, _ := ss["spans"].([]any)
				for _, spRaw := range sps {
					if sp, ok := spRaw.(map[string]any); ok {
						out = append(out, sp)
					}
				}
			}
		}
	}
	return out
}

func TestOtelDocs_R6_AC10_Retry503ExactOnce(t *testing.T) {
	r := getOtelRound(t, "metadata")
	if r.n503 <= 0 || r.n503 >= 500 {
		t.Fatalf("expected 0 < n503 < 500, got n503=%d (total requests=%d)", r.n503, len(r.requests))
	}
	if len(r.requests) <= r.n503 {
		t.Fatalf("expected 200-answered requests after flip, got total=%d n503=%d", len(r.requests), r.n503)
	}

	allSpans := spansFromRequests(r.requests)
	okSpans := spansFromRequests(r.requests[r.n503:])

	allIDs := map[string]bool{}
	for _, sp := range allSpans {
		if sid, ok := sp["spanId"].(string); ok && sid != "" {
			allIDs[sid] = true
		}
	}
	okCounts := map[string]int{}
	okNames := map[string]bool{}
	for _, sp := range okSpans {
		if sid, ok := sp["spanId"].(string); ok && sid != "" {
			okCounts[sid]++
		}
		if name, ok := sp["name"].(string); ok && name != "" {
			okNames[name] = true
		}
	}
	if len(allIDs) == 0 {
		t.Fatal("no spanIds received in metadata+503 round")
	}
	for sid := range allIDs {
		if okCounts[sid] != 1 {
			t.Errorf("spanId %s delivered %d times in 200-answered requests, want 1", sid, okCounts[sid])
		}
	}

	wantNames := []string{
		"lock.run", "walden.approve", "delivery.preflight", "item.phase",
		"agent.session", "agent.turn", "gen_ai.chat", "agent.tool_call",
		"agent.compaction", "factory.item", "factory.round",
	}
	for _, name := range wantNames {
		if !okNames[name] {
			t.Errorf("200-answered spans missing %q", name)
		}
	}
}

func TestOtelDocs_R7_AC1_MetadataOmitsMarkers(t *testing.T) {
	r := getOtelRound(t, "metadata")
	decoded := roundDecodedPayloads(r.requests)
	if decoded == "" {
		t.Fatal("expected non-empty decoded OTLP payloads in metadata mode")
	}
	for _, mk := range allRoundMarkers {
		if strings.Contains(decoded, mk) {
			t.Errorf("metadata capture leaked marker %q in decoded OTLP payloads", mk)
		}
	}
}

func TestOtelDocs_R7_AC5_OffSendsZeroRequests(t *testing.T) {
	r := getOtelRound(t, "off")
	if r.offReqCount != 0 {
		t.Errorf("disabled round sent %d requests, want 0", r.offReqCount)
	}
	if r.contrastReqCount <= 0 {
		t.Errorf("contrast call with endpoint set sent %d requests, want > 0", r.contrastReqCount)
	}
}

func TestOtelDocs_R7_AC6_OffCreatesNoStateOrDaemon(t *testing.T) {
	r := getOtelRound(t, "off")
	if r.offStateExists {
		t.Error("disabled round created state/telemetry directory")
	}
	if r.offDaemonFilesExist {
		t.Error("disabled round created daemon pid or lock file")
	}
	if !r.contrastSpoolExists {
		t.Error("contrast call with endpoint set did not create state/telemetry/events.jsonl")
	}
}
