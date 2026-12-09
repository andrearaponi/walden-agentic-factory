package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

func makeMetricsFactory(t *testing.T, logLines ...string) string {
	t.Helper()
	dir := makeStatusFactory(t, "wf-metrics", "wf-orchestrator\torchestrator\tpi\nwf-spec\tspec\tpi\n")
	if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("wf-orchestrator\tw1:p1\nwf-spec\tw1:p2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(logLines) > 0 {
		content := strings.Join(logLines, "\n") + "\n"
		if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

type fileStat struct {
	size  int64
	mtime time.Time
	isDir bool
}

func snapshotTree(t *testing.T, root string) map[string]fileStat {
	t.Helper()
	snap := make(map[string]fileStat)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		snap[rel] = fileStat{size: info.Size(), mtime: info.ModTime(), isDir: info.IsDir()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestMetrics_CLI_RefusalsAndEmpty(t *testing.T) {
	wantEmpty := "## Numbers of the round\n\n" +
		"- Operator: 0 decisions recorded: 0 as recommended, 0 changed. Still open: 0 blocking, 0 non-blocking questions, 0 of them decided by default.\n" +
		"\n| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"\nFindings in all reviews: 0 blocker, 0 major, 0 minor.\n" +
		"Delta passes that found nothing: 0. One that finds something ends as a review round.\n" +
		"\nHours include every wait: for the operator, for a free implementer, for a night. Read them next to the log before drawing conclusions.\n"

	// R1.AC2: missing board/events.jsonl -> exit 0, empty stderr, zero-event report.
	dirMissing := makeMetricsFactory(t)
	code, stdout, stderr := runCLI(t, Env{
		Args: []string{"metrics", "--factory", dirMissing},
		Zone: time.UTC,
	})
	if code != 0 || stderr != "" || stdout != wantEmpty {
		t.Fatalf("missing log: code=%d stderr=%q\nstdout:\n%s\nwant:\n%s", code, stderr, stdout, wantEmpty)
	}

	// R1.AC2: 0-byte board/events.jsonl -> exit 0, empty stderr, zero-event report.
	dirZero := makeMetricsFactory(t)
	if err := os.WriteFile(filepath.Join(dirZero, "board", "events.jsonl"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI(t, Env{
		Args: []string{"metrics", "--factory", dirZero},
		Zone: time.UTC,
	})
	if code != 0 || stderr != "" || stdout != wantEmpty {
		t.Fatalf("empty log: code=%d stderr=%q\nstdout:\n%s\nwant:\n%s", code, stderr, stdout, wantEmpty)
	}

	// R1.AC4: missing team.tsv -> exit 1, empty stdout, stderr names folder and team.tsv.
	noTeam := t.TempDir()
	absNoTeam, _ := filepath.Abs(noTeam)
	code, stdout, stderr = runCLI(t, Env{
		Args: []string{"metrics", "--factory", noTeam},
	})
	if code != 1 || stdout != "" || !strings.Contains(stderr, absNoTeam) || !strings.Contains(stderr, "team.tsv") {
		t.Fatalf("missing team.tsv: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// R1.AC4: team.tsv is a directory -> exit 1, empty stdout, stderr names folder and team.tsv.
	dirTeam := t.TempDir()
	absDirTeam, _ := filepath.Abs(dirTeam)
	if err := os.Mkdir(filepath.Join(dirTeam, "team.tsv"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI(t, Env{
		Args: []string{"metrics", "--factory", dirTeam},
	})
	if code != 1 || stdout != "" || !strings.Contains(stderr, absDirTeam) || !strings.Contains(stderr, "team.tsv") {
		t.Fatalf("dir team.tsv: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// R1.AC5: malformed JSON on line 3 -> exit 1, empty stdout, stderr names line 3 and factory log verify.
	dirCorrupt := makeMetricsFactory(t,
		marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{"format": 1, "round": "wf-metrics", "version": "0.5.0"}),
		marshalEvent(t, 2, "2026-12-09T09:01:00.000Z", "wf-orchestrator", "signal", nil, map[string]any{"fact": "ok", "source": "s"}),
		`{"seq":3, broken`,
	)
	code, stdout, stderr = runCLI(t, Env{
		Args: []string{"metrics", "--factory", dirCorrupt},
	})
	if code != 1 || stdout != "" || !strings.Contains(stderr, "line 3") || !strings.Contains(stderr, "factory log verify") {
		t.Fatalf("corrupt JSON: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// R1.AC5: invalid state transition on line 4 -> exit 1, empty stdout, stderr names line 4 and factory log verify.
	dirBadState := makeMetricsFactory(t,
		marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{"format": 1, "round": "wf-metrics", "version": "0.5.0"}),
		marshalEvent(t, 2, "2026-12-09T09:01:00.000Z", "wf-orchestrator", "signal", nil, map[string]any{"fact": "ok", "source": "s"}),
		marshalEvent(t, 3, "2026-12-09T09:02:00.000Z", "wf-orchestrator", "signal", nil, map[string]any{"fact": "ok2", "source": "s"}),
		marshalEvent(t, 4, "2026-12-09T09:03:00.000Z", "wf-spec", "step.done", strPtrCLI("Z"), map[string]any{"step": "design"}),
	)
	code, stdout, stderr = runCLI(t, Env{
		Args: []string{"metrics", "--factory", dirBadState},
	})
	if code != 1 || stdout != "" || !strings.Contains(stderr, "line 4") || !strings.Contains(stderr, "factory log verify") {
		t.Fatalf("bad state: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// R1.AC5 (finding 0.2): calendar-invalid timestamp -> exit 1, empty stdout, stderr names bad timestamp and factory log verify.
	badTS := "2026-99-99T00:00:00.000Z"
	dirBadTS := makeMetricsFactory(t,
		marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{"format": 1, "round": "wf-metrics", "version": "0.5.0"}),
		marshalEvent(t, 2, badTS, "wf-orchestrator", "signal", nil, map[string]any{"fact": "bad", "source": "s"}),
	)
	code, stdout, stderr = runCLI(t, Env{
		Args: []string{"metrics", "--factory", dirBadTS},
	})
	if code != 1 || stdout != "" || !strings.Contains(stderr, badTS) || !strings.Contains(stderr, "factory log verify") {
		t.Fatalf("bad timestamp: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// R1.AC6: board/events.jsonl is a directory -> exit 1, empty stdout, stderr names board/events.jsonl.
	dirUnreadable := makeMetricsFactory(t)
	if err := os.Mkdir(filepath.Join(dirUnreadable, "board", "events.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI(t, Env{
		Args: []string{"metrics", "--factory", dirUnreadable},
	})
	if code != 1 || stdout != "" || !strings.Contains(stderr, "board/events.jsonl") {
		t.Fatalf("unreadable log: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Verify runMetrics forwards c.Env.Zone into metrics.Format.
	dirZone := makeMetricsFactory(t,
		marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{"format": 1, "round": "wf-metrics", "version": "0.5.0"}),
		marshalEvent(t, 2, "2026-12-09T11:00:00.000Z", "wf-orchestrator", "signal", nil, map[string]any{"fact": "end", "source": "s"}),
	)
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	codeUTC, outUTC, errUTC := runCLI(t, Env{Args: []string{"metrics", "--factory", dirZone}, Zone: time.UTC})
	codeRome, outRome, errRome := runCLI(t, Env{Args: []string{"metrics", "--factory", dirZone}, Zone: rome})
	if codeUTC != 0 || errUTC != "" || codeRome != 0 || errRome != "" {
		t.Fatalf("zone forwarding failed: utc=(%d,%q) rome=(%d,%q)", codeUTC, errUTC, codeRome, errRome)
	}
	if !strings.Contains(outUTC, "- Log from 2026-12-09 09:00 to 2026-12-09 11:00: 2.0 hours.\n") {
		t.Fatalf("UTC output missing expected span:\n%s", outUTC)
	}
	if !strings.Contains(outRome, "- Log from 2026-12-09 10:00 to 2026-12-09 12:00: 2.0 hours.\n") {
		t.Fatalf("Rome output missing expected span:\n%s", outRome)
	}
}

func TestMetrics_R1_AC7_LockFreeReadOnlyAndNoHerdr(t *testing.T) {
	dir := makeMetricsFactory(t,
		marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{"format": 1, "round": "wf-metrics", "version": "0.5.0"}),
		marshalEvent(t, 2, "2026-12-09T10:00:00.000Z", "wf-orchestrator", "item.added", strPtrCLI("A"), map[string]any{
			"title": "A", "kind": "feature", "feature": "f-a", "source": "plan",
			"worktrees": []any{map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/f-a", "branch": "f-a", "base": "origin/main"}},
		}),
	)

	// Hold exclusive flock on state/events.lock.
	lockPath := filepath.Join(dir, "state", "events.lock")
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lockFile.Close()
		t.Fatalf("flock state/events.lock: %v", err)
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
	}()

	before := snapshotTree(t, dir)
	fakeHerdr := &herdrtest.Fake{}
	t.Setenv("HERDR_PANE_ID", "w9:p9")

	code, stdout, stderr := runCLI(t, Env{
		Args:  []string{"metrics", "--factory", dir},
		Herdr: fakeHerdr,
		Zone:  time.UTC,
	})
	if code != 0 || stderr != "" || !strings.Contains(stdout, "| A | f-a |") {
		t.Fatalf("metrics under held flock: code=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	after := snapshotTree(t, dir)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("factory folder changed during factory metrics:\nbefore=%v\nafter=%v", before, after)
	}
	if calls := fakeHerdr.Calls(); len(calls) != 0 {
		t.Fatalf("expected 0 Herdr calls on success, got %v", calls)
	}

	// Refusal in a foreign pane must also make 0 Herdr calls (not wrapped in command(...)).
	noTeam := t.TempDir()
	code, stdout, stderr = runCLI(t, Env{
		Args:  []string{"metrics", "--factory", noTeam},
		Herdr: fakeHerdr,
	})
	if code != 1 || stdout != "" || stderr == "" {
		t.Fatalf("refusal in foreign pane: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if calls := fakeHerdr.Calls(); len(calls) != 0 {
		t.Fatalf("expected 0 Herdr calls on foreign-pane refusal, got %v", calls)
	}
}

func TestMetrics_R4_AC3_FactoryFlagOverridesExeParent(t *testing.T) {
	exeFactory := makeMetricsFactory(t,
		marshalEvent(t, 1, "2026-12-09T08:00:00.000Z", "factory", "log.opened", nil, map[string]any{"format": 1, "round": "exe-round", "version": "0.5.0"}),
		marshalEvent(t, 2, "2026-12-09T08:30:00.000Z", "wf-orchestrator", "item.added", strPtrCLI("EXE"), map[string]any{
			"title": "FromExe", "kind": "feature", "feature": "from-exe", "source": "plan",
			"worktrees": []any{map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/from-exe", "branch": "from-exe", "base": "origin/main"}},
		}),
	)
	otherFactory := makeMetricsFactory(t,
		marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{"format": 1, "round": "other-round", "version": "0.5.0"}),
		marshalEvent(t, 2, "2026-12-09T09:30:00.000Z", "wf-orchestrator", "item.added", strPtrCLI("OTHER"), map[string]any{
			"title": "FromOther", "kind": "feature", "feature": "from-other", "source": "plan",
			"worktrees": []any{map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/from-other", "branch": "from-other", "base": "origin/main"}},
		}),
	)

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, Env{
		Args: []string{"metrics", "--factory", otherFactory},
		Exe:  filepath.Join(exeFactory, "bin", "factory"),
		Zone: time.UTC,
	})
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "| OTHER | from-other |") || strings.Contains(stdout, "from-exe") {
		t.Fatalf("did not read --factory target:\n%s", stdout)
	}
}

func TestMetrics_R4_AC4_HelpFlag(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	for _, argv := range [][]string{
		{"metrics", "--help"},
		{"metrics", "-h"},
		{"metrics", "--factory", missing, "--help"},
		{"metrics", "--factory", missing, "-h"},
	} {
		code, stdout, stderr := runCLI(t, Env{Args: argv})
		if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "usage: factory metrics") {
			t.Fatalf("%v: code=%d stderr=%q stdout=%q", argv, code, stderr, stdout)
		}
		if _, err := os.Stat(missing); !os.IsNotExist(err) {
			t.Fatalf("%v created missing folder %s", argv, missing)
		}
	}
}

func TestMetrics_R4_AC5_WrongCallExit2(t *testing.T) {
	dir := makeMetricsFactory(t)
	for _, tc := range []struct {
		argv []string
		want string
	}{
		{[]string{"metrics", "--json", "--factory", dir}, "json"},
		{[]string{"metrics", "--unknown", "--factory", dir}, "unknown"},
		{[]string{"metrics", "extra", "--factory", dir}, "extra"},
	} {
		code, stdout, stderr := runCLI(t, Env{Args: tc.argv})
		if code != 2 || stdout != "" {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", tc.argv, code, stdout, stderr)
		}
		if !strings.Contains(stderr, "usage: factory metrics") {
			t.Fatalf("%v: stderr missing usage: %q", tc.argv, stderr)
		}
		if !strings.Contains(strings.ToLower(stderr), tc.want) && !strings.Contains(stderr, "too many") && !strings.Contains(stderr, "no arguments") && !strings.Contains(stderr, "argument") {
			t.Fatalf("%v: stderr does not describe problem: %q", tc.argv, stderr)
		}
	}
}

func TestMetrics_R4_AC6_HelpListsMetricsForAllRoles(t *testing.T) {
	dir := makeMetricsFactory(t)
	code, stdout, stderr := runCLI(t, Env{Args: []string{"--help"}, Exe: filepath.Join(dir, "bin", "factory")})
	if code != 0 || stderr != "" || !strings.Contains(stdout, "metrics") {
		t.Fatalf("factory --help: code=%d stderr=%q stdout=%q", code, stderr, stdout)
	}

	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester", "assistant"} {
		code, stdout, stderr := runCLI(t, Env{Args: []string{"help", role, "--factory", dir}})
		if code != 0 || stderr != "" {
			t.Fatalf("help %s: code=%d stderr=%q", role, code, stderr)
		}
		if !strings.Contains(stdout, "factory metrics\n  example: factory metrics\n") {
			t.Fatalf("help %s missing metrics entry:\n%s", role, stdout)
		}
	}
	// Example command runs validly with --help.
	code, stdout, stderr = runCLI(t, Env{Args: []string{"metrics", "--help"}})
	if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "usage: factory metrics") {
		t.Fatalf("example --help: code=%d stderr=%q stdout=%q", code, stderr, stdout)
	}
}

func TestMetrics_R4_AC7_AnyCallerPaneAllowed(t *testing.T) {
	dir := makeMetricsFactory(t,
		marshalEvent(t, 1, "2026-12-09T09:00:00.000Z", "factory", "log.opened", nil, map[string]any{"format": 1, "round": "wf-metrics", "version": "0.5.0"}),
		marshalEvent(t, 2, "2026-12-09T09:30:00.000Z", "wf-orchestrator", "item.added", strPtrCLI("A"), map[string]any{
			"title": "Metrics", "kind": "feature", "feature": "factory-metrics", "source": "plan",
			"worktrees": []any{map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-metrics", "branch": "factory-metrics", "base": "origin/main"}},
		}),
	)

	var outs []string
	for _, pane := range []string{"w1:p1", "w9:p9", ""} {
		t.Setenv("HERDR_PANE_ID", pane)
		fakeHerdr := &herdrtest.Fake{}
		code, stdout, stderr := runCLI(t, Env{
			Args:  []string{"metrics", "--factory", dir},
			Herdr: fakeHerdr,
			Zone:  time.UTC,
		})
		if code != 0 || stderr != "" {
			t.Fatalf("pane %q: code=%d stderr=%q", pane, code, stderr)
		}
		if calls := fakeHerdr.Calls(); len(calls) != 0 {
			t.Fatalf("pane %q made Herdr calls: %v", pane, calls)
		}
		outs = append(outs, stdout)
	}
	if outs[0] != outs[1] || outs[1] != outs[2] {
		t.Fatalf("pane outputs differ:\n[0]:\n%s\n[1]:\n%s\n[2]:\n%s", outs[0], outs[1], outs[2])
	}
}

const metricsZoneProbe = "METRICS_ZONE_PROBE"

func TestMetrics_EndToEnd_Binary(t *testing.T) {
	tOpen := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	tAdd := time.Date(2026, 12, 9, 9, 30, 0, 0, time.UTC)
	tAsk := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	tAns := time.Date(2026, 12, 9, 11, 30, 0, 0, time.UTC)
	tReady := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

	if os.Getenv(metricsZoneProbe) != "" {
		fmt.Printf("offset=%d\n", zoneOffset(tOpen, time.Local))
		return
	}

	machine := view.MachineZone()
	var probeTZ string
	for _, candidate := range []string{"Asia/Tokyo", "UTC"} {
		loc, err := time.LoadLocation(candidate)
		if err != nil {
			t.Fatal(err)
		}
		if zoneOffset(tOpen, loc) != zoneOffset(tOpen, machine) {
			probeTZ = candidate
			break
		}
	}
	if probeTZ == "" {
		t.Fatal("neither Asia/Tokyo nor UTC differs from view.MachineZone()")
	}

	// Positive control: confirm that setting TZ changes Go's time.Local away from view.MachineZone().
	probeCmd := exec.Command(os.Args[0], "-test.run=^TestMetrics_EndToEnd_Binary$")
	probeCmd.Env = append(os.Environ(), "TZ="+probeTZ, metricsZoneProbe+"=1")
	probeOut, err := probeCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("positive control failed: %v\n%s", err, probeOut)
	}
	var probeOffset int
	if _, err := fmt.Sscanf(string(probeOut), "offset=%d", &probeOffset); err != nil || probeOffset == zoneOffset(tOpen, machine) {
		t.Fatalf("positive control with TZ=%s did not shift time.Local: %q (machine offset=%d)", probeTZ, probeOut, zoneOffset(tOpen, machine))
	}

	// Build ./cmd/factory into t.TempDir().
	binPath := filepath.Join(t.TempDir(), "factory")
	build := exec.Command("go", "build", "-o", binPath, "../../cmd/factory")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ../../cmd/factory: %v\n%s", err, out)
	}

	const sha1 = "66fed9d0000000000000000000000000000000a1"
	const sha2 = "8e20abf0000000000000000000000000000000b2"
	const tree = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"

	dir := makeMetricsFactory(t,
		marshalEvent(t, 1, tOpen.Format("2006-01-02T15:04:05.000Z"), "factory", "log.opened", nil, map[string]any{
			"format": 1, "round": "wf-e2e", "version": "0.5.0",
		}),
		marshalEvent(t, 2, tAdd.Format("2006-01-02T15:04:05.000Z"), "wf-orchestrator", "item.added", strPtrCLI("B"), map[string]any{
			"title": "Metrics", "kind": "feature", "feature": "factory-metrics", "source": "PLAN.md",
			"worktrees": []any{map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-metrics", "branch": "factory-metrics", "base": "origin/main"}},
		}),
		marshalEvent(t, 3, tAsk.Format("2006-01-02T15:04:05.000Z"), "wf-orchestrator", "question.asked", strPtrCLI("B"), map[string]any{
			"number": 1, "audience": "operator", "blocking": true, "question": "Proceed?",
		}),
		marshalEvent(t, 4, tAns.Format("2006-01-02T15:04:05.000Z"), "assistant", "question.answered", nil, map[string]any{
			"number": 1, "answer": "yes", "by": "operator",
		}),
		marshalEvent(t, 5, tAns.Format("2006-01-02T15:04:05.000Z"), "wf-orchestrator", "item.assigned", strPtrCLI("B"), map[string]any{
			"to": "wf-reviewer", "step": "delta", "on": "code", "commits": map[string]string{"walden-factory": sha1},
		}),
		marshalEvent(t, 6, tAns.Format("2006-01-02T15:04:05.000Z"), "wf-reviewer", "review.round", strPtrCLI("B"), map[string]any{
			"round": 1, "delta": true, "on": "code", "commits": map[string]string{"walden-factory": sha1},
			"findings": []any{}, "counts": map[string]int{"blocker": 0, "major": 0, "minor": 0, "nit": 0},
		}),
		marshalEvent(t, 7, tReady.Format("2006-01-02T15:04:05.000Z"), "wf-orchestrator", "merge.requested", strPtrCLI("B"), map[string]any{
			"repo": "walden-factory", "branch": "factory-metrics", "commit": sha1, "against": sha2, "tree": tree,
		}),
	)

	// Hold exclusive flock on state/events.lock during child-process execution.
	lockPath := filepath.Join(dir, "state", "events.lock")
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lockFile.Close()
		t.Fatalf("flock state/events.lock: %v", err)
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
	}()

	before := snapshotTree(t, dir)

	// Hand-written expected report using view.MachineZone() (finding 0.1).
	want := fmt.Sprintf(
		"## Numbers of the round\n\n"+
			"- Log from %s to %s: 3.0 hours.\n"+
			"- Operator: 1 decisions recorded: 1 as recommended, 0 changed. Still open: 0 blocking, 0 non-blocking questions, 0 of them decided by default.\n"+
			"- Answers of the operator: 1 timed; the median came after 1.5 hours, the longest after 1.5 hours.\n"+
			"\n| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |\n"+
			"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n"+
			"| B | factory-metrics | %s | %s | 2.5 | 1 | 0 | 0 | 1 | 0 | 0 | 0 |\n"+
			"\nFindings in all reviews: 0 blocker, 0 major, 0 minor.\n"+
			"Delta passes that found nothing: 1. One that finds something ends as a review round.\n"+
			"\nHours include every wait: for the operator, for a free implementer, for a night. Read them next to the log before drawing conclusions.\n",
		tOpen.In(machine).Format("2006-01-02 15:04"),
		tReady.In(machine).Format("2006-01-02 15:04"),
		tAdd.In(machine).Format("01-02 15:04"),
		tReady.In(machine).Format("01-02 15:04"),
	)

	otherCWD := t.TempDir()
	runWithTZ := func(tz string) string {
		t.Helper()
		cmd := exec.Command(binPath, "metrics", "--factory", dir)
		cmd.Dir = otherCWD
		env := make([]string, 0, len(os.Environ())+1)
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(kv, "TZ=") {
				env = append(env, kv)
			}
		}
		cmd.Env = append(env, "TZ="+tz)
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
		if err := cmd.Run(); err != nil {
			t.Fatalf("TZ=%s failed: %v\nstderr=%q", tz, err, errBuf.String())
		}
		if errBuf.Len() != 0 {
			t.Fatalf("TZ=%s wrote stderr: %q", tz, errBuf.String())
		}
		return outBuf.String()
	}

	outUTC := runWithTZ("UTC")
	outTokyo := runWithTZ("Asia/Tokyo")
	if outUTC != outTokyo {
		t.Fatalf("TZ=UTC and TZ=Asia/Tokyo outputs differ:\n--- UTC ---\n%s\n--- Asia/Tokyo ---\n%s", outUTC, outTokyo)
	}
	if outUTC != want {
		t.Fatalf("binary output did not match view.MachineZone() expected report:\ngot:\n%s\nwant:\n%s", outUTC, want)
	}

	after := snapshotTree(t, dir)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("factory folder changed during binary execution:\nbefore=%v\nafter=%v", before, after)
	}
}
