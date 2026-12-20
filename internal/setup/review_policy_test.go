package setup

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func reviewRound(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "review round with spaces")
	var out bytes.Buffer
	if err := Run(Options{Mode: ModeRound, Dir: dir, Name: "review", Prefix: "test", Skill: repoRoot(t), Executable: fakeExe(t, "#!/bin/sh\n"), Stdout: &out, Stderr: &out}); err != nil {
		t.Fatalf("init: %v\n%s", err, &out)
	}
	return dir
}
func reviewText(t *testing.T, dir, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("empty policy", path)
	}
	return string(raw)
}
func reviewSection(t *testing.T, text, start, end string) string {
	t.Helper()
	_, tail, ok := strings.Cut(text, start)
	if !ok {
		t.Fatal("missing section", start)
	}
	if end == "" {
		return tail
	}
	section, _, ok := strings.Cut(tail, end)
	if !ok {
		t.Fatal("missing end", end)
	}
	return section
}
func reviewClauses(t *testing.T, text string, clauses ...string) {
	t.Helper()
	if len(clauses) == 0 {
		t.Fatal("empty oracle")
	}
	for _, c := range clauses {
		if !strings.Contains(text, c) {
			t.Errorf("missing complete clause %q", c)
		}
	}
}
func reviewReject(t *testing.T, text string, clauses ...string) {
	t.Helper()
	for _, c := range clauses {
		if strings.Contains(text, c) {
			t.Errorf("obsolete direction %q", c)
		}
	}
}

func TestSlimReviewDepth(t *testing.T) {
	dir := reviewRound(t)
	r := reviewText(t, dir, "roles/reviewer.md")
	reviewClauses(t, r,
		"Independently review the entire first change against each repository's base, all commits and full diff",
		"Maintenance needs its stated contract and rules; features also need the approved specification",
		"for features, every acceptance criterion is implemented, and proven by a test that fails without the change",
		"for features, the Walden state: tasks complete", "walden release check <feature>", "walden verify <feature> --check",
		"for both maintenance and features: failure paths, errors, empty states, concurrency, data loss, test sensitivity and mutations in disposable copies",
		"the end-to-end evidence in the board: the command, the result", "never counts as a pass",
		"contracts between repositories and the order of rollout", "Anything that uses an exclusive resource goes through",
		"Keep reports short, not checks: scope, commands or checks, outcomes and limits", "no praise, commit narrative or repeated logs",
		"Cite unchanged evidence by reference only when no fresh check is due",
		"observed discrepancy, expected result, command and relevant output, severity", "file and line, and smallest fix", "Its `owner` is the agent who should act",
		"A round without findings is a valid round", "A follow-up rechecks every prior finding and its affected paths",
		"Close only open IDs in `closes` (State becomes `closed @ <sha>`); carry surviving blockers or majors into fresh findings by reference so new counts include them",
		"Corrected design or tasks return to round 0, never delta", "One that its owner and you agree to leave",
		"Compare all commits and the full", "since the latest code verdict in every repository",
		"Check unrelated changes and regressions: either is a finding; a verified fix alone can be clean",
		"If the prior verdict is absent or any commit is missing, ambiguous or not an ancestor, perform full base review in the same assigned step, omit `delta` and explain why in `text`",
		"including unchanged repositories", "You never edit product code, specifications or evidence")
	for _, path := range []string{"PLAN.md", "roles/orchestrator.md"} {
		text := reviewText(t, dir, path)
		reviewClauses(t, text, "latest independent code `review` or `delta` has no outstanding blocker or major and its full commit map equals every current head, including unchanged repositories", "An earlier clean verdict, round 0 alone, or any missing or moved head means not ready")
	}
	reviewReject(t, r, "read only `git", "The `<sha>` is `git -C <worktree> rev-parse --short HEAD`")
}

func TestSlimReviewContext(t *testing.T) {
	dir := reviewRound(t)
	p := reviewText(t, dir, "PLAN.md")
	common := reviewSection(t, p, "## Team", "### On Claude Code")
	reviewClauses(t, common, "omit reset only for consecutive steps on the same item in a known current conversation, even across its owner's fix", "A switch, return after another item, or unknown history requires fresh context", "Before each control and the single assignment check registration, no open step, and `idle` or `done`", "Stop on uncertain readiness or delivery; never interrupt, reset the orchestrator or retry an uncertain prompt")
	claude := reviewSection(t, p, "### On Claude Code", "### On pi")
	reviewClauses(t, claude, "`/clear` on switches, returns or unknown history, no reset for consecutive known same-item steps", "Never clear the orchestrator or interrupt a step")
	pi := reviewSection(t, p, "### On pi", "## Item cycle")
	reviewClauses(t, pi, "`/new` then `/name <full-name>` with the registered name on switches, returns or unknown history", "Check for `idle` or `done` before each command and before the single assignment", "Never reset the orchestrator or interrupt a step")
	o := reviewText(t, dir, "roles/orchestrator.md")
	reviewClauses(t, o, "For the reviewer omit reset only on consecutive known same-item steps, even across an owner's fix; switches, returns or unknown history need fresh context", "Check registration, no open step and readiness before each control and assignment; stop on uncertain delivery, never retry or reset the orchestrator", "Never follow an assignment with another prompt")
	r := reviewText(t, dir, "roles/reviewer.md")
	reviewClauses(t, r, "Before each pass read the current board and Handover; check holder, assignment, previous verdict and findings against every worktree, not memory", "Pin each head before reading and recheck before submission", "Stop on unresolved conflicts, relevant dirt or head drift; never attribute evidence to later commits")
}

func TestSlimReviewDiagnostics(t *testing.T) {
	dir := reviewRound(t)
	for _, path := range []string{"PLAN.md", "roles/orchestrator.md"} {
		text := reviewText(t, dir, path)
		reviewClauses(t, text,
			"assign a free registered reviewer first, otherwise a free eligible implementer; if neither is free leave pending",
			"Read-only, no displacement, self-review or tester substitution",
			"Ordinary reproduce-first product items go to specification",
			"Only plan authorization AND matching `diagnostic-only` scope AND a verified result permit reporting once and ending dispatch, not readiness, integration or delivery",
			"At report check existing disposition, otherwise ask once per result: keep or drop, nonblocking, default keep",
			"Drop needs an authorizing decision or answered question; silence never permits it",
			"separate worktree and actual branch with `worktree add ... --base <sha>`",
			"`--kind reproduce-first --scope diagnostic-only`", "source pointing to authorization, actual worktree and branch, the same `--base <sha>` and no feature",
			"Verify HEAD before dispatch", "Never reopen integrated work",
			"Collect results before waiting and after wake", "match item, assignment, holder and full revision, including earlier completions",
			"Report each distinct outcome and hash once; missing or mismatched evidence stays outstanding",
			"Idle warnings alone never reopen diagnostics")
		reviewReject(t, text, "assigns each open step again", "`assign` its step again to its holder", "until every item is ready")
	}
	for _, path := range []string{"roles/reviewer.md", "roles/implementer.md"} {
		text := reviewText(t, dir, path)
		reviewClauses(t, text, "Verify the pinned revision before the read-only check", "Record check, evidence, outcome or cause, confidence and limits against each full revision", "A failed launch is not success; inability to check uses `bin/factory blocked`", "--step reproduction --commit <sha> --file <record>", "commits per repository", "closes reproduction only, not the item")
	}
	o := reviewText(t, dir, "roles/orchestrator.md")
	recovery := reviewSection(t, o, "## Hold and resume", "")
	reviewClauses(t, recovery,
		"only `paused_since` non-null with outstanding `round.hold` calls for `resume` and interrupted-work handover",
		"On an open unheld round do not resume; never restart a closed round",
		"A Resume prompt or worker PAUSED is not a round hold",
		"Check boards, Handover, last assignment and closing line against roster for each item and active round step",
		"Respect BLOCKED until resolved; resume authorized PAUSED work from handover",
		"For every registered working holder preserve its active assignment and wait, including implementers after usage limits: no reset or prompt",
		"Investigate uncertain status or delivery through board and inbox",
		"Recover only confirmed loss or a confirmed free interrupted holder with no closing line or pending delivery; check surviving writers and refresh board before assigning once")
	wait := reviewSection(t, o, "## Talking to the agents", "## Pipeline")
	reviewClauses(t, wait, "until every product item is ready and standalone diagnostics are reported, or all remaining work waits on the operator")
	plan := reviewText(t, dir, "PLAN.md")
	planRecovery := reviewSection(t, plan, "**Hold and resume.**", "### On Claude Code")
	reviewClauses(t, planRecovery,
		"Recovery follows the orchestrator role's \"Hold and resume\", not blanket reassignment",
		"In `status --json`, resume requires non-null `paused_since` and outstanding `round.hold`; a prompt or worker PAUSED is insufficient",
		"Never resume an unheld round or restart a closed one",
		"Compare each item and active round step's board, Handover, assignment and closing line with the roster",
		"Preserve registered working holders, including after usage limits: wait without reset or prompt",
		"Completed work is not redispatched; products continue, reported diagnostics need no holder",
		"Keep BLOCKED pending; authorized PAUSED work uses its handover",
		"Investigate uncertain status/delivery via board and inbox",
		"Recovery requires confirmed loss or a free interrupted holder without a closing line or pending delivery; check surviving writers and refresh the board before one assignment",
		"On loss record board, Walden and Git progress before replacement")
	goal := reviewSection(t, plan, "## Goal", "An item is **ready**")
	reviewClauses(t, goal, "product items ready or delivered as agreed; standalone diagnostic results accounted for separately", "Pending diagnostics stay outstanding or wait on the operator; their reports are not product readiness")
	integration := reviewSection(t, plan, "## Integration and delivery", "")
	reviewClauses(t, integration, "count readiness for product items only, and account for standalone diagnostics separately; never merge or deliver them from a report")
	reviewClauses(t, o, "When it already lists items, add nothing again: check recovery", "not queue setup", "Continue from boards, not Start step 4", "Completed steps need no redispatch; product work continues its pipeline, reported standalone diagnostics need no holder")
	guide := reviewSection(t, reviewText(t, repoRoot(t), "references/running.md"), "## 10. Stopping and resuming", "## 11. Telemetry")
	reviewReject(t, guide, "assigns each open step again", "`assign` its step again to its holder", "until every item is ready", "Assign each open step again to its holder", "Reassign every open step", "Always run resume")
	reviewClauses(t, guide,
		"Preserve every registered working holder's active assignment, including implementers after usage limits; no reset or prompt",
		"On an open unheld round do not resume; never restart a closed round",
		"Recover only confirmed loss or a confirmed free interrupted holder with no closing line or pending delivery; check surviving writers and refresh board before assigning once",
		"Report each distinct outcome and hash once; missing or mismatched evidence stays outstanding",
		"not assigning every open step again", "only `paused_since` non-null with outstanding `round.hold` calls for `resume`", "including implementers after usage limits; no reset or prompt", "it needs no holder and no redispatch", "Only plan authorization AND matching `diagnostic-only` scope AND a verified result permit reporting once and ending dispatch, not readiness, integration or delivery", "Ordinary reproduce-first product items go to specification", "close retains its own worktree and underscore worktrees, including `_main` and `_integration`", "Drop needs an authorizing decision or answered question; silence never permits it")
}
