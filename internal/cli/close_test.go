package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

func runCloseTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_TERMINAL_PROMPT=0",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func makeCloseFactory(t *testing.T, roundName string, logLines ...string) (dir, product string) {
	t.Helper()
	dir = makeStatusFactory(t, roundName, "wf-orchestrator\torchestrator\tpi\nwf-impl\timplementer\tclaude\n")
	product = filepath.Join(t.TempDir(), "product")
	if err := os.MkdirAll(filepath.Join(product, "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state", "origin"), []byte("product: "+product+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "PLAN.md"), []byte("# Plan\n\nFactory folder: `"+dir+"`\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "RETRO.md"), []byte("# Retro\n\n## Actions\n\n| Action |\n| --- |\n| Keep clean |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(logLines) > 0 {
		content := strings.Join(logLines, "\n") + "\n"
		if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, product
}

func TestClose_CLI_WiringAndRefusals(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// R1.AC1: invalid factory (missing team.tsv and missing board/) -> exit 1, empty stdout, stderr names folder.
	prod := filepath.Join(t.TempDir(), "prod")
	if err := os.MkdirAll(filepath.Join(prod, "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	noTeam := t.TempDir()
	_ = os.MkdirAll(filepath.Join(noTeam, "board"), 0o755)
	absNoTeam, _ := filepath.Abs(noTeam)
	code, stdout, stderr := runCLI(t, Env{Args: []string{"close", "--factory", noTeam, "--product", prod}})
	if code != 1 || stdout != "" || !strings.Contains(stderr, absNoTeam) {
		t.Fatalf("missing team.tsv: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	noBoard := t.TempDir()
	_ = os.WriteFile(filepath.Join(noBoard, "team.tsv"), []byte("wf-orch\torchestrator\tpi\n"), 0o644)
	absNoBoard, _ := filepath.Abs(noBoard)
	code, stdout, stderr = runCLI(t, Env{Args: []string{"close", "--factory", noBoard, "--product", prod}})
	if code != 1 || stdout != "" || !strings.Contains(stderr, absNoBoard) {
		t.Fatalf("missing board/: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// R2.AC6 + finding 0.5 (b) + finding 1.2: valid log + fixed c.Env.Now and synthetic c.Env.Zone
	// (+05:45, matching no real host MachineZone) under TZ=UTC formats BOTH state/closed AND
	// in-process numbers.txt in c.Env.Zone, scrubbing local paths.
	t.Setenv("TZ", "UTC")
	customZone := time.FixedZone("TEST+0545", 5*3600+45*60)
	const sha1 = "66fed9d0000000000000000000000000000000a1"
	const sha2 = "8e20abf0000000000000000000000000000000b2"
	const tree = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"

	dir, product := makeCloseFactory(t, "wf-cli-wire")
	// Add a real git worktree + bare remote so we also prove finding 0.5 (a) HERDR_ENV + c.Env.Herdr forwarding.
	gitRoot := t.TempDir()
	bare := filepath.Join(gitRoot, "app.git")
	checkout := filepath.Join(gitRoot, "app")
	_ = os.MkdirAll(bare, 0o755)
	runCloseTestGit(t, bare, "init", "--bare", "-b", "main")
	runCloseTestGit(t, gitRoot, "clone", bare, checkout)
	_ = os.WriteFile(filepath.Join(checkout, "f.txt"), []byte("init\n"), 0o644)
	runCloseTestGit(t, checkout, "add", "f.txt")
	runCloseTestGit(t, checkout, "commit", "-m", "init")
	runCloseTestGit(t, checkout, "push", "-u", "origin", "main")
	runCloseTestGit(t, checkout, "remote", "set-head", "origin", "main")
	wtPath := filepath.Join(dir, "wt", "app", "feat-a")
	_ = os.MkdirAll(filepath.Dir(wtPath), 0o755)
	runCloseTestGit(t, checkout, "worktree", "add", "-b", "feat-a", wtPath, "origin/main")

	validLog := strings.Join([]string{
		marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{"format": 1, "round": "wf-cli-wire", "version": "0.5.0"}),
		marshalEvent(t, 2, "2026-12-09T09:30:00.000Z", "wf-orchestrator", "item.added", strPtrCLI("A"), map[string]any{
			"title": "From " + dir, "kind": "feature", "feature": "feat-a", "source": "PLAN.md",
			"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/feat-a", "branch": "feat-a", "base": "origin/main"}},
		}),
		marshalEvent(t, 3, "2026-12-09T11:30:00.000Z", "wf-orchestrator", "merge.requested", strPtrCLI("A"), map[string]any{
			"repo": "app", "branch": "feat-a", "commit": sha1, "against": sha2, "tree": tree,
		}),
		marshalEvent(t, 4, "2026-12-09T11:35:00.000Z", "assistant", "merge.done", strPtrCLI("A"), map[string]any{
			"repo": "app", "commit": sha2, "tree": tree, "as_predicted": true,
		}),
		marshalEvent(t, 5, "2026-12-09T11:40:00.000Z", "assistant", "delivery.merged", nil, map[string]any{"head": sha2}),
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(validLog), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("wf-impl\tw1:p2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	fixedNow := func() time.Time { return time.Date(2026, 12, 9, 12, 15, 0, 0, time.UTC) }
	t.Setenv("HERDR_ENV", "1")
	runningHerdr := &herdrtest.Fake{List: []herdr.Agent{{Name: "wf-impl", PaneID: "w1:p2"}}}

	// Run 1: lists wt/app/feat-a, writes numbers.txt and state/closed in customZone (+05:45).
	code, stdout, stderr = runCLI(t, Env{
		Args:  []string{"close", "--factory", dir},
		Now:   fixedNow,
		Zone:  customZone,
		Herdr: runningHerdr,
	})
	if code != 0 || stderr != "" {
		t.Fatalf("Run 1: code=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	keptDir := filepath.Join(product, "rounds", "wf-cli-wire")
	numbersBytes, err := os.ReadFile(filepath.Join(keptDir, "numbers.txt"))
	if err != nil {
		t.Fatalf("read numbers.txt: %v", err)
	}
	numbersText := string(numbersBytes)
	// 09:00Z -> 14:45 (+05:45), 11:40Z -> 17:25 (+05:45)!
	if !strings.Contains(numbersText, "- Log from 2026-12-09 14:45 to 2026-12-09 17:25:") {
		t.Fatalf("in-process numbers.txt did not format timestamps in c.Env.Zone (+05:45):\n%s", numbersText)
	}
	if strings.Contains(numbersText, dir) {
		t.Fatalf("numbers.txt was not scrubbed:\n%s", numbersText)
	}
	closedBytes, err := os.ReadFile(filepath.Join(dir, "state", "closed"))
	if err != nil {
		t.Fatalf("read state/closed: %v", err)
	}
	// 12:15Z -> 18:00 (+05:45)!
	if !strings.Contains(string(closedBytes), "closed: 2026-12-09 18:00\n") {
		t.Fatalf("state/closed did not format c.Env.Now in c.Env.Zone (+05:45):\n%s", string(closedBytes))
	}

	// Finding 0.5 (a): with recorded pane, HERDR_ENV=1, and herdrtest.Fake listing wf-impl in w1:p2,
	// --remove-merged blocks removal naming the running agent (NOT Herdr-unreachable).
	code, stdout, stderr = runCLI(t, Env{
		Args:  []string{"close", "--factory", dir, "--remove-merged"},
		Now:   fixedNow,
		Zone:  customZone,
		Herdr: runningHerdr,
	})
	if code != 0 || stderr != "" {
		t.Fatalf("Run 2 (running agent): code=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "agents of this factory are running (wf-impl)") || strings.Contains(stdout, "Herdr could not be asked") {
		t.Fatalf("Run 2 did not forward HERDR_ENV + c.Env.Herdr cleanly:\n%s", stdout)
	}
	if _, err := os.Stat(wtPath); err != nil {
		t.Fatalf("worktree removed while wf-impl was running: %v", err)
	}

	// Once herdrtest.Fake omits wf-impl's pane, --remove-merged removes wt/app/feat-a!
	stoppedHerdr := &herdrtest.Fake{}
	code, stdout, stderr = runCLI(t, Env{
		Args:  []string{"close", "--factory", dir, "--remove-merged"},
		Now:   fixedNow,
		Zone:  customZone,
		Herdr: stoppedHerdr,
	})
	if code != 0 || stderr != "" {
		t.Fatalf("Run 3 (stopped agent): code=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Fatalf("worktree not removed once agent stopped: %v\nstdout:\n%s", err, stdout)
	}

	// R2.AC7: corrupt board/events.jsonl -> exit 0, removes prior numbers.txt, prints failure notice.
	if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(validLog+"{bad json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI(t, Env{
		Args:  []string{"close", "--factory", dir},
		Now:   fixedNow,
		Zone:  customZone,
		Herdr: stoppedHerdr,
	})
	if code != 0 || stderr != "" {
		t.Fatalf("Run 4 (corrupt log): code=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	if _, err := os.Stat(filepath.Join(keptDir, "numbers.txt")); !os.IsNotExist(err) {
		t.Fatal("prior numbers.txt was not removed when factory metrics failed")
	}
	if !strings.Contains(stdout, "numbers.txt was not kept:") || !strings.Contains(stdout, "factory log verify") {
		t.Fatalf("corrupt log stdout missing metrics failure notice:\n%s", stdout)
	}
}

func TestClose_R6_AC2_ZeroTelemetryCallsOnExit1AndExit2(t *testing.T) {
	dir, _ := makeCloseFactory(t, "wf-r6-ac2")
	_ = os.Remove(filepath.Join(dir, "state", "origin")) // causes exit 1 (no --product)
	callsFile := filepath.Join(t.TempDir(), "tel.calls")
	_ = os.WriteFile(filepath.Join(dir, "bin", "factory"), []byte("#!/bin/sh\necho \"$*\" >> '"+callsFile+"'\n"), 0o755)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// Exit 1: no product.
	code, stdout, stderr := runCLI(t, Env{Args: []string{"close", "--factory", dir}})
	if code != 1 || stdout != "" || stderr == "" {
		t.Fatalf("exit 1 case: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Exit 2: unknown flag.
	code, stdout, stderr = runCLI(t, Env{Args: []string{"close", "--everything", "--factory", dir}})
	if code != 2 || stdout != "" || !strings.Contains(stderr, "usage: factory close") {
		t.Fatalf("exit 2 case: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	if _, err := os.Stat(callsFile); !os.IsNotExist(err) {
		b, _ := os.ReadFile(callsFile)
		t.Fatalf("bin/factory was invoked on exit 1/2: %q", string(b))
	}
	if _, err := os.Stat(filepath.Join(dir, "state", "telemetry")); !os.IsNotExist(err) {
		t.Fatalf("state/telemetry created on exit 1/2: err=%v", err)
	}
}

func TestClose_R7_AC1_HelpAndOpenSessionNote(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	for _, argv := range [][]string{
		{"close", "--help"},
		{"close", "-h"},
		{"close", "--factory", missing, "--help"},
		{"close", "--factory", missing, "-h"},
	} {
		code, stdout, stderr := runCLI(t, Env{Args: argv})
		if code != 0 || stderr != "" {
			t.Fatalf("%v: code=%d stderr=%q", argv, code, stderr)
		}
		if !strings.HasPrefix(stdout, "usage: factory close") {
			t.Fatalf("%v: stdout does not start with usage: %q", argv, stdout)
		}
		if !strings.Contains(stdout, "Claude Code") || !strings.Contains(stdout, "second run") {
			t.Fatalf("%v: stdout missing open-session note:\n%s", argv, stdout)
		}
		if _, err := os.Stat(missing); !os.IsNotExist(err) {
			t.Fatalf("%v created missing directory %s", argv, missing)
		}
	}
}

func TestClose_R7_AC2_WrongCallsExit2(t *testing.T) {
	dir, _ := makeCloseFactory(t, "wf-r7-ac2")
	callsFile := filepath.Join(t.TempDir(), "tel.calls")
	_ = os.WriteFile(filepath.Join(dir, "bin", "factory"), []byte("#!/bin/sh\necho \"$*\" >> '"+callsFile+"'\n"), 0o755)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	for _, argv := range [][]string{
		{"close", "--everything", "--factory", dir},
		{"close", "--factory", dir, "--product"},
		{"close", "extra", "--factory", dir},
	} {
		code, stdout, stderr := runCLI(t, Env{Args: argv})
		if code != 2 || stdout != "" || !strings.Contains(stderr, "usage: factory close") {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", argv, code, stdout, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "state", "closed")); !os.IsNotExist(err) {
		t.Fatal("wrong call wrote state/closed")
	}
	if _, err := os.Stat(callsFile); !os.IsNotExist(err) {
		t.Fatal("wrong call invoked bin/factory")
	}
}

func TestClose_R7_AC3_FactoryFlagOverridesExeParent(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	exeFactory, _ := makeCloseFactory(t, "exe-round")
	otherFactory, otherProd := makeCloseFactory(t, "other-round")
	_ = os.Remove(filepath.Join(otherFactory, "state", "origin"))

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, Env{
		Args: []string{"close", "--factory", otherFactory, "--product", otherProd},
		Exe:  filepath.Join(exeFactory, "bin", "factory"),
	})
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	if _, err := os.Stat(filepath.Join(otherFactory, "state", "closed")); err != nil {
		t.Fatalf("otherFactory was not closed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(exeFactory, "state", "closed")); !os.IsNotExist(err) {
		t.Fatal("exeFactory should stay untouched")
	}
}

func TestClose_R7_AC4_HelpRolesAndAnyPaneAccess(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	dir, _ := makeCloseFactory(t, "wf-r7-ac4")

	// factory --help lists close.
	code, stdout, stderr := runCLI(t, Env{Args: []string{"--help"}, Exe: filepath.Join(dir, "bin", "factory")})
	if code != 0 || stderr != "" || !strings.Contains(stdout, "close") {
		t.Fatalf("factory --help: code=%d stderr=%q stdout=%q", code, stderr, stdout)
	}

	// factory help assistant lists close with a valid example; other 5 roles omit close.
	code, stdout, stderr = runCLI(t, Env{Args: []string{"help", "assistant", "--factory", dir}})
	if code != 0 || stderr != "" || !strings.Contains(stdout, "factory close ") || !strings.Contains(stdout, "  example: factory close\n") {
		t.Fatalf("help assistant missing close:\n%s", stdout)
	}
	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester"} {
		code, stdout, stderr := runCLI(t, Env{Args: []string{"help", role, "--factory", dir}})
		if code != 0 || stderr != "" {
			t.Fatalf("help %s: code=%d stderr=%q", role, code, stderr)
		}
		if strings.Contains(stdout, "factory close") {
			t.Fatalf("help %s unexpectedly lists close:\n%s", role, stdout)
		}
	}

	// Any caller pane (agent pane, foreign pane, unset HERDR_PANE_ID) runs factory close cleanly.
	for _, pane := range []string{"w1:p1", "w9:p9", ""} {
		t.Setenv("HERDR_PANE_ID", pane)
		code, stdout, stderr := runCLI(t, Env{
			Args: []string{"close", "--factory", dir},
		})
		if code != 0 || stderr != "" || !strings.Contains(stdout, "close: wf-r7-ac4") {
			t.Fatalf("pane %q: code=%d stderr=%q stdout=%q", pane, code, stderr, stdout)
		}
	}
}

func TestClose_EndToEnd_Binary(t *testing.T) {
	binPath := filepath.Join(t.TempDir(), "factory")
	build := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ../../cmd/factory: %v\n%s", err, out)
	}

	const sha1 = "66fed9d0000000000000000000000000000000a1"
	const sha2 = "8e20abf0000000000000000000000000000000b2"
	const tree = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"

	dir, product := makeCloseFactory(t, "wf-e2e-close")
	gitRoot := t.TempDir()
	bare := filepath.Join(gitRoot, "app.git")
	checkout := filepath.Join(gitRoot, "app")
	_ = os.MkdirAll(bare, 0o755)
	runCloseTestGit(t, bare, "init", "--bare", "-b", "main")
	runCloseTestGit(t, gitRoot, "clone", bare, checkout)
	_ = os.WriteFile(filepath.Join(checkout, "f.txt"), []byte("init\n"), 0o644)
	runCloseTestGit(t, checkout, "add", "f.txt")
	runCloseTestGit(t, checkout, "commit", "-m", "init")
	runCloseTestGit(t, checkout, "push", "-u", "origin", "main")
	runCloseTestGit(t, checkout, "remote", "set-head", "origin", "main")
	runCloseTestGit(t, checkout, "checkout", "-b", "operator-work")

	wtDone := filepath.Join(dir, "wt", "app", "feat-done")
	wtOpen := filepath.Join(dir, "wt", "app", "feat-open")
	_ = os.MkdirAll(filepath.Dir(wtDone), 0o755)
	runCloseTestGit(t, checkout, "worktree", "add", "-b", "feat-done", wtDone, "origin/main")
	runCloseTestGit(t, checkout, "worktree", "add", "-b", "feat-open", wtOpen, "origin/main")

	realCheckout, _ := filepath.EvalSymlinks(checkout)
	_ = os.WriteFile(filepath.Join(dir, "PLAN.md"), []byte("# Plan\n\nFactory folder: `"+dir+"`\nCheckout: "+realCheckout+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "RETRO.md"), []byte("# Retro\n\nPath: "+dir+"\n\n## Actions\n\n| Action |\n| --- |\n| Ship it |\n"), 0o644)

	// Conflicting STATUS.md falsely claims both A and B are delivered.
	_ = os.WriteFile(filepath.Join(dir, "board", "STATUS.md"), []byte(
		"# Status\n\n## Items\n\n| # | Item | Feature | Phase |\n| --- | --- | --- | --- |\n| 1 | A | feat-done | delivered |\n| 2 | B | feat-open | delivered |\n"), 0o644)

	// board/events.jsonl: A is delivered, B is at implementation.
	logLines := strings.Join([]string{
		marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{"format": 1, "round": "wf-e2e-close", "version": "0.5.0"}),
		marshalEvent(t, 2, "2026-12-09T09:10:00.000Z", "wf-orchestrator", "item.added", strPtrCLI("A"), map[string]any{
			"title": "Done item", "kind": "feature", "feature": "feat-done", "source": "PLAN.md",
			"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/feat-done", "branch": "feat-done", "base": "origin/main"}},
		}),
		marshalEvent(t, 3, "2026-12-09T09:20:00.000Z", "wf-orchestrator", "merge.requested", strPtrCLI("A"), map[string]any{
			"repo": "app", "branch": "feat-done", "commit": sha1, "against": sha2, "tree": tree,
		}),
		marshalEvent(t, 4, "2026-12-09T09:25:00.000Z", "assistant", "merge.done", strPtrCLI("A"), map[string]any{
			"repo": "app", "commit": sha2, "tree": tree, "as_predicted": true,
		}),
		marshalEvent(t, 5, "2026-12-09T09:30:00.000Z", "assistant", "delivery.merged", nil, map[string]any{"head": sha2}),
		marshalEvent(t, 6, "2026-12-09T09:35:00.000Z", "wf-orchestrator", "item.added", strPtrCLI("B"), map[string]any{
			"title": "Open item", "kind": "feature", "feature": "feat-open", "source": "PLAN.md",
			"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/feat-open", "branch": "feat-open", "base": "origin/main"}},
		}),
		marshalEvent(t, 7, "2026-12-09T09:40:00.000Z", "wf-orchestrator", "item.assigned", strPtrCLI("B"), map[string]any{
			"to": "wf-impl", "step": "implementation",
		}),
	}, "\n") + "\n"
	_ = os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(logLines), 0o644)

	otherRound := filepath.Join(t.TempDir(), "other-round")
	_ = os.WriteFile(filepath.Join(product, ".open-rounds"), []byte(dir+"\twf-e2e-close\n"+otherRound+"\twf-other\n"), 0o644)

	telLog := filepath.Join(t.TempDir(), "tel.log")
	_ = os.WriteFile(filepath.Join(dir, "bin", "factory"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> '"+telLog+"'\n"), 0o755)

	boardBefore := snapshotTree(t, filepath.Join(dir, "board"))
	otherCWD := t.TempDir()

	runBin := func(extraArgs ...string) (string, string) {
		t.Helper()
		argv := append([]string{"close", "--factory", dir}, extraArgs...)
		cmd := exec.Command(binPath, argv...)
		cmd.Dir = otherCWD
		env := make([]string, 0, len(os.Environ())+3)
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(kv, "TZ=") && !strings.HasPrefix(kv, "OTEL_") {
				env = append(env, kv)
			}
		}
		env = append(env, "TZ=Asia/Tokyo", "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318")
		cmd.Env = env
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
		if err := cmd.Run(); err != nil {
			t.Fatalf("factory %v failed: %v\nstdout:\n%s\nstderr:\n%s", argv, err, outBuf.String(), errBuf.String())
		}
		return outBuf.String(), errBuf.String()
	}

	// Run 1: list only.
	tBefore := time.Now().In(view.MachineZone())
	out1, err1 := runBin()
	tAfter := time.Now().In(view.MachineZone())
	if err1 != "" {
		t.Fatalf("Run 1 stderr = %q", err1)
	}
	if !strings.Contains(out1, "wt/app/feat-done: not needed any more") ||
		!strings.Contains(out1, "wt/app/feat-open: stays. In the log its item, B at implementation, is not over") ||
		!strings.Contains(out1, "worktrees of wt/: 1 still needed, 1 not needed and still there, 0 removed") {
		t.Fatalf("Run 1 unexpected stdout:\n%s", out1)
	}

	// Verify kept files scrubbed and numbers.txt came from real factory metrics.
	keptDir := filepath.Join(product, "rounds", "wf-e2e-close")
	for _, name := range []string{"RETRO.md", "PLAN.md", "numbers.txt"} {
		raw, err := os.ReadFile(filepath.Join(keptDir, name))
		if err != nil {
			t.Fatalf("missing kept %s: %v", name, err)
		}
		text := string(raw)
		if strings.Contains(text, dir) || strings.Contains(text, realCheckout) {
			t.Fatalf("kept %s leaked raw paths:\n%s", name, text)
		}
	}
	numBytes, _ := os.ReadFile(filepath.Join(keptDir, "numbers.txt"))
	if !strings.Contains(string(numBytes), "## Numbers of the round") || !strings.Contains(string(numBytes), "| A | feat-done |") || !strings.Contains(string(numBytes), "| B | feat-open |") {
		t.Fatalf("numbers.txt did not come from real factory metrics:\n%s", string(numBytes))
	}

	// Verify state/closed timestamp matches view.MachineZone() (even though child ran with TZ=Asia/Tokyo).
	closedBytes, err := os.ReadFile(filepath.Join(dir, "state", "closed"))
	if err != nil {
		t.Fatal(err)
	}
	wantT1 := "closed: " + tBefore.Format("2006-01-02 15:04") + "\n"
	wantT2 := "closed: " + tAfter.Format("2006-01-02 15:04") + "\n"
	if !strings.Contains(string(closedBytes), wantT1) && !strings.Contains(string(closedBytes), wantT2) {
		t.Fatalf("state/closed did not use view.MachineZone():\n%s\nwant %q or %q", string(closedBytes), wantT1, wantT2)
	}

	// Verify .open-rounds removed this round and kept otherRound.
	openBytes, err := os.ReadFile(filepath.Join(product, ".open-rounds"))
	if err != nil {
		t.Fatal(err)
	}
	if string(openBytes) != otherRound+"\twf-other\n" {
		t.Fatalf(".open-rounds = %q, want %q", string(openBytes), otherRound+"\twf-other\n")
	}

	tel1Bytes, _ := os.ReadFile(telLog)
	if strings.Contains(string(tel1Bytes), "--emit") || strings.Contains(string(tel1Bytes), "--now") ||
		!strings.Contains(string(tel1Bytes), "telemetry export --final") {
		t.Fatalf("Run 1 telemetry calls:\n%s", string(tel1Bytes))
	}
	checkCloseSpool := func(label string, wantIdx, need, unneed, rem int) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, "state", "telemetry", "events.jsonl"))
		if err != nil {
			t.Fatalf("%s read spool: %v", label, err)
		}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(lines) != wantIdx+1 {
			t.Fatalf("%s spool lines = %d, want %d", label, len(lines), wantIdx+1)
		}
		if _, ok := telemetry.ParseLine([]byte(lines[wantIdx])); !ok {
			t.Fatalf("%s telemetry.ParseLine rejected spool line: %q", label, lines[wantIdx])
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(lines[wantIdx]), &rec); err != nil {
			t.Fatalf("%s invalid spool JSON: %v", label, err)
		}
		attrs := rec["attrs"].(map[string]any)
		if rec["kind"] != "log" || rec["body"] != "round closed" || rec["severity"] != "INFO" ||
			attrs["event.name"] != "round.closed" ||
			int(attrs["close.worktrees.needed"].(float64)) != need ||
			int(attrs["close.worktrees.unneeded"].(float64)) != unneed ||
			int(attrs["close.worktrees.removed"].(float64)) != rem {
			t.Fatalf("%s unexpected round.closed record: %#v", label, rec)
		}
		if _, hasItem := rec["item"]; hasItem {
			t.Fatalf("%s round.closed unexpectedly has item: %#v", label, rec)
		}
	}
	checkCloseSpool("Run 1", 0, 1, 1, 0)

	// Run 2: --remove-merged removes feat-done and its branch, keeps feat-open and operator-work.
	_ = os.WriteFile(telLog, nil, 0o644)
	out2, err2 := runBin("--remove-merged")
	if err2 != "" {
		t.Fatalf("Run 2 stderr = %q", err2)
	}
	if !strings.Contains(out2, "wt/app/feat-done: removed, with its branch feat-done") ||
		!strings.Contains(out2, "worktrees of wt/: 1 still needed, 0 not needed and still there, 1 removed") {
		t.Fatalf("Run 2 unexpected stdout:\n%s", out2)
	}
	if _, err := os.Stat(wtDone); !os.IsNotExist(err) {
		t.Fatal("wt/app/feat-done was not removed")
	}
	if _, err := os.Stat(wtOpen); err != nil {
		t.Fatal("wt/app/feat-open should stay")
	}
	if _, err := git.Resolve(checkout, "refs/heads/feat-done"); err == nil {
		t.Fatal("branch feat-done was not deleted")
	}
	if cur, err := git.SymbolicRefShort(checkout, "HEAD"); err != nil || cur != "operator-work" {
		t.Fatalf("checkout branch = (%q, %v), want operator-work", cur, err)
	}
	tel2Bytes, _ := os.ReadFile(telLog)
	if strings.Contains(string(tel2Bytes), "--emit") || strings.Contains(string(tel2Bytes), "--now") ||
		!strings.Contains(string(tel2Bytes), "telemetry export --final") {
		t.Fatalf("Run 2 telemetry calls:\n%s", string(tel2Bytes))
	}
	checkCloseSpool("Run 2", 1, 1, 0, 1)

	// board/ untouched across both runs.
	if !reflect.DeepEqual(boardBefore, snapshotTree(t, filepath.Join(dir, "board"))) {
		t.Fatal("board/ files changed during factory close E2E")
	}
}

func TestClose_R6_AC2_Exit1And2LeaveServeRunning(t *testing.T) {
	serveScrubEnv(t)
	bin := buildServeBinary(t)
	dir := newServeCLIFactory(t)
	stateDir := filepath.Join(dir, "state")
	fakeBin := writeFakeHerdrForDetach(t, "", "")
	env := isolatedServeChildEnv(t, fakeBin, "FACTORY_NOTIFY_SILENT=1")

	startCmd := exec.Command(bin, "serve", "--detach", "--factory", dir)
	startCmd.Env = env
	if out, err := startCmd.CombinedOutput(); err != nil {
		t.Fatalf("serve --detach failed: %v\n%s", err, out)
	}
	pid := serve.ReadServePID(stateDir)
	if pid <= 0 || !serve.ProbeServe(stateDir) {
		t.Fatalf("serve not running after detach: pid=%d held=%v", pid, serve.ProbeServe(stateDir))
	}
	t.Cleanup(func() {
		stopCmd := exec.Command(bin, "serve", "--stop", "--factory", dir)
		stopCmd.Env = env
		_, _ = stopCmd.CombinedOutput()
		_ = syscall.Kill(pid, syscall.SIGKILL)
	})

	// Exit 1: factory close with no product configured.
	c1 := exec.Command(bin, "close", "--factory", dir)
	c1.Env = env
	err1 := c1.Run()
	var exitErr *exec.ExitError
	if !errors.As(err1, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("close without product: expected exit 1, got %v", err1)
	}
	if err := syscall.Kill(pid, 0); err != nil || !serve.ProbeServe(stateDir) {
		t.Fatalf("close exit 1 stopped serve: kill=%v held=%v", err, serve.ProbeServe(stateDir))
	}

	// Exit 2: factory close with unknown flag --everything.
	c2 := exec.Command(bin, "close", "--everything", "--factory", dir)
	c2.Env = env
	err2 := c2.Run()
	if !errors.As(err2, &exitErr) || exitErr.ExitCode() != 2 {
		t.Fatalf("close --everything: expected exit 2, got %v", err2)
	}
	if err := syscall.Kill(pid, 0); err != nil || !serve.ProbeServe(stateDir) {
		t.Fatalf("close exit 2 stopped serve: kill=%v held=%v", err, serve.ProbeServe(stateDir))
	}
}
