package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

func specifyFeature(f *fixture, dir, feat string) {
	f.t.Helper()
	for _, name := range []string{"requirements.md", "design.md", "tasks.md"} {
		p := filepath.Join(dir, ".walden", "specs", feat, name)
		f.write(p, document("The "+feat+" "+name+"."))
		f.gitIn(dir, "add", p)
	}
	f.gitIn(dir, "commit", "-q", "-m", "specify "+feat)
}

func TestChecks_R1_AC1_SpecHolderApproves(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, dir := approvable(t)
	r0 := f.readRound("design", at(f.head(dir)))
	f.assigned("A", "wf-spec", "tasks", "")
	headBefore := f.head(dir)

	f.ok(pSpec, "approve", "A", "design")

	if got := approvalsIn(f); !reflect.DeepEqual(got, []string{dir}) {
		t.Fatalf("Approvals = %v, want [%s]", got, dir)
	}
	last := f.last()
	if last.Type != "approval" || last.Actor != "wf-spec" || last.Ref == nil || *last.Ref != r0 {
		t.Fatalf("last event = %+v, want approval by wf-spec ref %d", last, r0)
	}
	if f.head(dir) != headBefore {
		t.Fatalf("HEAD changed during approve: got %s want %s", f.head(dir), headBefore)
	}
}

func TestChecks_R1_AC2_SpecNotHolderRefused(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))

	// 1. No open step.
	before := f.logBytes()
	f.refused(pSpec, args("approve A design"), "no open step", "next: factory show A")
	noWalden(t, f)
	if f.logBytes() != before {
		t.Fatal("log changed when A had no open step")
	}

	// 2. Held by wf-reviewer.
	f.assigned("A", "wf-reviewer", "round0", "design")
	before = f.logBytes()
	f.refused(pSpec, args("approve A design"), "wf-reviewer", "next: factory show A")
	noWalden(t, f)
	if f.logBytes() != before {
		t.Fatal("log changed when wf-reviewer held A")
	}

	// 3. Held by a second spec agent wf-spec2.
	teamPath := f.at("team.tsv")
	rawTeam, _ := os.ReadFile(teamPath)
	f.write(teamPath, string(rawTeam)+"wf-spec2\tspec\tpi\n")
	panesPath := f.at("state", "panes.tsv")
	rawPanes, _ := os.ReadFile(panesPath)
	f.write(panesPath, string(rawPanes)+"wf-spec2\tw1:p99\n")
	f.assigned("A", "wf-spec2", "tasks", "")
	before = f.logBytes()
	f.refused(pSpec, args("approve A design"), "wf-spec2", "next: factory show A")
	noWalden(t, f)
	if f.logBytes() != before {
		t.Fatal("log changed when wf-spec2 held A")
	}
}

func TestChecks_R1_AC3_OtherRolesRefused(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	// Add an agent pane in state/panes.tsv with no row in team.tsv.
	panesPath := f.at("state", "panes.tsv")
	rawPanes, _ := os.ReadFile(panesPath)
	f.write(panesPath, string(rawPanes)+"wf-ghost\tw1:p88\n")

	before := f.logBytes()
	for _, pane := range []string{pOrch, pImpl, pRev, pTester, "w1:p88"} {
		f.refused(pane, args("approve A design"))
	}
	noWalden(t, f)
	if f.logBytes() != before {
		t.Fatal("log changed on disallowed role calls")
	}
}

func TestChecks_R1_AC4_ForeignPaneRefused(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	f.herdr.List = []herdr.Agent{{Name: "wf4-spec", PaneID: "w9:p9"}}
	before := f.logBytes()

	f.refused("w9:p9", args("approve A design"), "wf4-spec", "state/panes.tsv")
	noWalden(t, f)
	if f.logBytes() != before {
		t.Fatal("log changed on foreign pane refusal")
	}
}

func TestChecks_R1_AC5_ByFlagAssistantOnly(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	f.assigned("A", "wf-spec", "tasks", "")
	f.asked("A", "assistant", true, "Approve the design of A: factory approve A design")

	before := f.logBytes()
	f.refused(pSpec, args("approve A design --by operator"), "--by")
	noWalden(t, f)
	if f.logBytes() != before {
		t.Fatal("log changed when spec passed --by")
	}

	f.ok(noPane, "approve", "A", "design", "--by", "operator")
	wantEvent(t, f.last(), "question.answered", "assistant", "", `{"number":1,"answer":"approved","by":"operator"}`)
}

func TestChecks_R1_AC6_SpecNoAnswerNoPrompt(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	// Spec holding A appends only approval, leaves question open, sends 0 Herdr prompts.
	f1, dir1 := approvable(t)
	f1.readRound("design", at(f1.head(dir1)))
	f1.assigned("A", "wf-spec", "tasks", "")
	f1.asked("A", "assistant", true, "Approve the design of A: factory approve A design")
	f1.ok(pSpec, "approve", "A", "design")
	if last := f1.last(); last.Type != "approval" {
		t.Fatalf("spec approve last event = %q, want approval (no question.answered)", last.Type)
	}
	if sent := f1.herdr.Sent(); len(sent) != 0 {
		t.Fatalf("spec approve sent prompts: %+v", sent)
	}

	// Assistant appends approval + question.answered and prompts orchestrator.
	f2, dir2 := approvable(t)
	f2.readRound("design", at(f2.head(dir2)))
	f2.asked("A", "assistant", true, "Approve the design of A: factory approve A design")
	f2.ok(noPane, "approve", "A", "design")
	if last := f2.last(); last.Type != "question.answered" {
		t.Fatalf("assistant approve last event = %q, want question.answered", last.Type)
	}
	if sent := f2.herdr.Sent(); len(sent) != 1 || sent[0].Args[0] != "wf-orchestrator" {
		t.Fatalf("assistant approve prompts = %+v", sent)
	}
}

func TestChecks_R1_AC7_FeatureFlagAndIdempotency(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f := newFixture(t)
	dir := f.worktree("walden-factory", "multi-rev")
	f.put("wf-orchestrator", "item.added", "M", map[string]any{
		"title": "Multi feature revision", "kind": "revision", "source": "plan",
		"worktrees": []any{map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/multi-rev", "branch": "multi-rev", "base": "origin/main"}},
	}, "")
	specifyFeature(f, dir, "feat-one")
	specifyFeature(f, dir, "feat-two")
	f.assigned("M", "wf-reviewer", "round0", "tasks")
	f.put("wf-reviewer", "review.round", "M", map[string]any{
		"round": 0, "on": "tasks", "commits": at(f.head(dir)), "findings": []any{},
	}, "")
	f.assigned("M", "wf-spec", "tasks", "")

	// Approve feat-one.
	f.ok(pSpec, "approve", "M", "tasks", "--feature", "feat-one")
	if len(f.walden.Approvals()) != 1 || f.walden.Approvals()[0].Feature != "feat-one" {
		t.Fatalf("approvals after feat-one = %+v", f.walden.Approvals())
	}

	// Approve feat-two at the exact same HEAD.
	f.ok(pSpec, "approve", "M", "tasks", "--feature", "feat-two")
	if len(f.walden.Approvals()) != 2 || f.walden.Approvals()[1].Feature != "feat-two" {
		t.Fatalf("approvals after feat-two = %+v", f.walden.Approvals())
	}

	// Repeating feat-one at same HEAD is idempotent: 0 new Walden calls, 0 new events.
	beforeLog := f.logBytes()
	beforeCalls := len(f.walden.Calls())
	f.ok(pSpec, "approve", "M", "tasks", "--feature", "feat-one")
	if f.logBytes() != beforeLog || len(f.walden.Calls()) != beforeCalls {
		t.Fatalf("repeat feat-one was not idempotent: logChanged=%v calls=%d->%d",
			f.logBytes() != beforeLog, beforeCalls, len(f.walden.Calls()))
	}

	// Assistant approving --feature other-feat must NOT close an open approval question for the item's default feature.
	f2, dir2 := approvable(t)
	specifyFeature(f2, dir2, "other-feat")
	f2.readRound("design", at(f2.head(dir2)))
	f2.asked("A", "assistant", true, "Approve the design of A: factory approve A design")
	f2.ok(noPane, "approve", "A", "design", "--feature", "other-feat")
	if last := f2.last(); last.Type != "approval" {
		t.Fatalf("approving --feature other-feat should not close default-feature approval question; last=%+v", last)
	}
}

func TestChecks_R1_AC8_InvalidFeatureFlagExit2(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	before := f.logBytes()
	for _, bad := range []string{"", "-bad", "a/b", "bad-", "a--b"} {
		f.wrong(noPane, []string{"approve", "A", "design", "--feature", bad}, "usage: factory approve")
	}
	noWalden(t, f)
	if f.logBytes() != before {
		t.Fatal("log changed on invalid --feature")
	}
}

func TestChecks_R1_AC9_NoFeatureWithoutFlagRefused(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f := newFixture(t)
	f.worktree("walden-factory", "multi-rev")
	f.put("wf-orchestrator", "item.added", "M", map[string]any{
		"title": "No default feature", "kind": "revision", "source": "plan",
		"worktrees": []any{map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/multi-rev", "branch": "multi-rev", "base": "origin/main"}},
	}, "")
	f.assigned("M", "wf-spec", "tasks", "")
	before := f.logBytes()

	f.refused(pSpec, args("approve M tasks"), "M", "--feature")
	noWalden(t, f)
	if f.logBytes() != before {
		t.Fatal("log changed on missing feature refusal")
	}
}

func TestChecks_R1_AC10_ConfirmationStdout(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f1, dir1 := approvable(t)
	f1.readRound("design", at(f1.head(dir1)))
	f1.assigned("A", "wf-spec", "tasks", "")
	r1 := f1.ok(pSpec, "approve", "A", "design")
	for _, want := range []string{"A", feature, "design", "nothing was committed"} {
		if !strings.Contains(r1.stdout, want) {
			t.Errorf("spec stdout missing %q: %q", want, r1.stdout)
		}
	}

	f2, dir2 := approvable(t)
	f2.readRound("design", at(f2.head(dir2)))
	r2 := f2.ok(noPane, "approve", "A", "design")
	for _, want := range []string{"A", feature, "design", "nothing was committed"} {
		if !strings.Contains(r2.stdout, want) {
			t.Errorf("assistant stdout missing %q: %q", want, r2.stdout)
		}
	}
}

func TestChecks_R2_AC1_ReadsOnlyEventLog(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	f.assigned("A", "wf-spec", "tasks", "")
	// Remove board/STATUS.md and write conflicting item board Markdown.
	_ = os.Remove(f.at("board", "STATUS.md"))
	f.write(f.at("board", "A-event-log.md"), "DONE A round 0 @ walden-factory=deadbeef: 3 blocker, 2 major, 0 minor\n")

	f.ok(pSpec, "approve", "A", "design")
	if last := f.last(); last.Type != "approval" {
		t.Fatalf("last = %+v", last)
	}

	// Corrupt board/events.jsonl must be refused pointing to factory log verify (RequireClean).
	fBad, dirBad := approvable(t)
	fBad.readRound("design", at(fBad.head(dirBad)))
	fBad.assigned("A", "wf-spec", "design", "")
	logPath := fBad.at("board", "events.jsonl")
	raw, _ := os.ReadFile(logPath)
	fBad.write(logPath, string(raw)+"{corrupt-json-line\n")
	fBad.refused(pSpec, args("approve A design"), "next: factory log verify")
	noWalden(t, fBad)
}

func TestChecks_R2_AC2_UnderscoreAndOutsideWorktreeRefused(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	for _, wtPath := range []string{"wt/walden-factory/_main", "wt/walden-factory/_integration", "../outside-wt"} {
		f := newFixture(t)
		if strings.HasPrefix(wtPath, "wt/") {
			f.worktree("walden-factory", filepath.Base(wtPath))
		}
		f.put("wf-orchestrator", "item.added", "A", map[string]any{
			"title": "Bad WT", "kind": "feature", "feature": feature, "source": "plan",
			"worktrees": []any{map[string]any{"repo": "walden-factory", "path": wtPath, "branch": "main", "base": "origin/main"}},
		}, "")
		f.assigned("A", "wf-spec", "requirements", "")
		for _, phase := range []string{"requirements", "design", "tasks"} {
			f.refused(pSpec, []string{"approve", "A", phase})
			f.refused(noPane, []string{"approve", "A", phase})
		}
		noWalden(t, f)
	}

	// Factory folder reached through a symlink is accepted.
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	f.assigned("A", "wf-spec", "tasks", "")
	symFac := filepath.Join(t.TempDir(), "sym-factory")
	if err := os.Symlink(f.dir, symFac); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_PANE_ID", pSpec)
	code, stdout, stderr := runCLI(t, Env{
		Args:   []string{"approve", "A", "design", "--factory", symFac},
		Exe:    filepath.Join(symFac, "bin", "factory"),
		Walden: f.walden,
		Herdr:  f.herdr,
		Now:    func() time.Time { return fixtureNow },
	})
	if code != 0 || stderr != "" || !strings.Contains(stdout, "nothing was committed") {
		t.Fatalf("symlink factory approve: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestChecks_R2_AC3_RequirementsWithoutRound0(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f := newFixture(t)
	dir := f.itemA()
	// Uncommitted requirements.md on disk (no round 0) is allowed for requirements!
	f.write(spec(dir, "requirements.md"), document("The requirements."))
	f.assigned("A", "wf-spec", "requirements", "")

	f.ok(pSpec, "approve", "A", "requirements")
	last := f.last()
	if last.Type != "approval" || last.Actor != "wf-spec" || last.Ref != nil {
		t.Fatalf("last event = %+v, want approval with nil Ref", last)
	}
}

func TestChecks_R2_AC4_RequirementsWithRound0Guards(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, dir := approvable(t)
	f.readRound("requirements", at(f.head(dir)), "major")
	f.assigned("A", "wf-spec", "requirements", "")
	before := f.logBytes()

	f.refused(pSpec, args("approve A requirements"), "1 major")
	noWalden(t, f)
	if f.logBytes() != before {
		t.Fatal("log changed after major refusal on requirements")
	}

	// Clean round 0 unblocks approval.
	f.readRound("requirements", at(f.head(dir)))
	f.assigned("A", "wf-spec", "requirements", "")
	f.ok(pSpec, "approve", "A", "requirements")
}

func TestChecks_R2_AC5_DesignAndTasksRound0Guards(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	// Missing round 0 / round 1 review only / blocker / major / missing repo / absent SHA.
	f, dir := approvable(t)
	f.assigned("A", "wf-spec", "design", "")
	f.refused(pSpec, args("approve A design"), "no round 0")

	// Code review round 1 only does not satisfy round 0.
	f.assigned("A", "wf-reviewer", "review", "design")
	f.put("wf-reviewer", "review.round", "A", map[string]any{
		"round": 1, "on": "design", "commits": at(f.head(dir)), "findings": []any{},
	}, "")
	f.assigned("A", "wf-spec", "design", "")
	f.refused(pSpec, args("approve A design"), "no round 0")

	// Blocker and major refused.
	f.readRound("design", at(f.head(dir)), "blocker")
	f.assigned("A", "wf-spec", "design", "")
	f.refused(pSpec, args("approve A design"), "1 blocker")

	f.readRound("design", at(f.head(dir)), "major")
	f.assigned("A", "wf-spec", "design", "")
	f.refused(pSpec, args("approve A design"), "1 major")

	// Absent SHA refused.
	f.readRound("design", at("deadbeef"))
	f.assigned("A", "wf-spec", "design", "")
	f.refused(pSpec, args("approve A design"), "deadbeef")
	noWalden(t, f)

	// Two-repo item with round 0 omitting one repo refused.
	f2 := newFixture(t)
	d1 := f2.worktree("walden-factory", "event-log")
	d2 := f2.worktree("walden", "event-log")
	f2.addItem("A", feature, "event-log", "walden-factory", "walden")
	f2.specify(d1)
	f2.specify(d2)
	f2.readRound("design", map[string]any{"walden-factory": f2.head(d1)})
	f2.assigned("A", "wf-spec", "design", "")
	f2.refused(pSpec, args("approve A design"), "walden")
	noWalden(t, f2)
}

func TestChecks_R2_AC6_MissingOrModifiedSpecDocuments(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	// Missing requirements.md on disk (even without round 0) refused across every worktree.
	f0 := newFixture(t)
	f0.itemA()
	f0.assigned("A", "wf-spec", "requirements", "")
	f0.refused(pSpec, args("approve A requirements"), "requirements.md")
	noWalden(t, f0)

	// Two-worktree item without round 0: requirements.md present in 1st worktree, missing in 2nd -> refused.
	f0b := newFixture(t)
	w1 := f0b.worktree("walden-factory", "event-log")
	_ = f0b.worktree("walden", "event-log")
	f0b.addItem("A", feature, "event-log", "walden-factory", "walden")
	f0b.write(spec(w1, "requirements.md"), document("Only in first."))
	f0b.assigned("A", "wf-spec", "requirements", "")
	f0b.refused(pSpec, args("approve A requirements"), "requirements.md")
	noWalden(t, f0b)

	// Uncommitted body edit in design.md refused.
	f1, dir1 := approvable(t)
	f1.readRound("design", at(f1.head(dir1)))
	f1.assigned("A", "wf-spec", "design", "")
	replaceIn(f1, spec(dir1, "design.md"), "The design.md.", "Edited design.")
	f1.refused(pSpec, args("approve A design"), "design.md", "not committed")
	noWalden(t, f1)

	// Committed body edit in requirements.md after round 0 of design refused.
	f2, dir2 := approvable(t)
	f2.readRound("design", at(f2.head(dir2)))
	f2.assigned("A", "wf-spec", "design", "")
	replaceIn(f2, spec(dir2, "requirements.md"), "The requirements.md.", "Changed requirements.")
	f2.gitIn(dir2, "commit", "-q", "-a", "-m", "edit req")
	f2.refused(pSpec, args("approve A design"), "requirements.md", "changed after round 0")
	noWalden(t, f2)

	// tasks.md absent from round 0 commit refused.
	f3 := newFixture(t)
	dir3 := f3.itemA()
	for _, name := range []string{"requirements.md", "design.md"} {
		f3.write(spec(dir3, name), document("The "+name+"."))
		f3.gitIn(dir3, "add", spec(dir3, name))
	}
	f3.gitIn(dir3, "commit", "-q", "-m", "no tasks yet")
	f3.readRound("tasks", at(f3.head(dir3)))
	f3.write(spec(dir3, "tasks.md"), document("Late tasks."))
	f3.gitIn(dir3, "add", spec(dir3, "tasks.md"))
	f3.gitIn(dir3, "commit", "-q", "-m", "add tasks after round0")
	f3.assigned("A", "wf-spec", "tasks", "")
	f3.refused(pSpec, args("approve A tasks"), "tasks.md", "changed after round 0")
	noWalden(t, f3)
}

func TestChecks_R2_AC7_FrontMatterAndOutsideFilesAllowed(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	f.assigned("A", "wf-spec", "design", "")

	// Committed change to README.md + committed front-matter change in requirements.md + uncommitted front-matter change in design.md.
	f.commit(dir, "README.md", "# outside\n")
	replaceIn(f, spec(dir, "requirements.md"), "status: in-review", "status: approved")
	f.gitIn(dir, "commit", "-q", "-a", "-m", "front matter only")
	replaceIn(f, spec(dir, "design.md"), "status: in-review", "status: draft")

	f.ok(pSpec, "approve", "A", "design")

	// Unclosed front matter is treated as body and therefore refused when edited.
	f2 := newFixture(t)
	dir2 := f2.itemA()
	f2.write(spec(dir2, "requirements.md"), document("The requirements."))
	f2.write(spec(dir2, "design.md"), "---\nunclosed: true\nThe design.\n")
	f2.gitIn(dir2, "add", spec(dir2, "requirements.md"), spec(dir2, "design.md"))
	f2.gitIn(dir2, "commit", "-q", "-m", "unclosed")
	f2.readRound("design", at(f2.head(dir2)))
	replaceIn(f2, spec(dir2, "design.md"), "unclosed: true", "unclosed: false")
	f2.assigned("A", "wf-spec", "design", "")
	f2.refused(pSpec, args("approve A design"), "design.md", "not committed")
	noWalden(t, f2)
}

func TestChecks_R2_AC8_WaldenStatusTimeoutAndErrors(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	// Failing status -> exit 2.
	f1, dir1 := approvable(t)
	f1.readRound("design", at(f1.head(dir1)))
	f1.assigned("A", "wf-spec", "design", "")
	f1.walden.StatusFails = map[string]error{dir1: errors.New("status boom")}
	r := f1.run(pSpec, "approve", "A", "design")
	if r.code != 2 || !strings.Contains(r.stderr, "wt/walden-factory/event-log") || len(f1.walden.Approvals()) != 0 {
		t.Fatalf("status fail: code=%d stderr=%q approvals=%+v", r.code, r.stderr, f1.walden.Approvals())
	}

	// Missing phase doc -> exit 2.
	f2, dir2 := approvable(t)
	f2.readRound("design", at(f2.head(dir2)))
	f2.assigned("A", "wf-spec", "design", "")
	f2.walden.Omit = map[string]string{dir2: "design.md"}
	r = f2.run(pSpec, "approve", "A", "design")
	if r.code != 2 || !strings.Contains(r.stderr, "design.md") || len(f2.walden.Approvals()) != 0 {
		t.Fatalf("missing doc: code=%d stderr=%q", r.code, r.stderr)
	}

	// 30-second timeout on injected clock -> exit 2.
	f3, dir3 := approvable(t)
	f3.clock = clocktest.New(fixtureNow)
	f3.readRound("design", at(f3.head(dir3)))
	f3.assigned("A", "wf-spec", "design", "")
	f3.walden.Silent = map[string]bool{dir3: true}
	t.Setenv("HERDR_PANE_ID", pSpec)
	t.Setenv("PATH", f3.path)
	done := make(chan result, 1)
	go func() {
		var outBuf, errBuf bytes.Buffer
		code := Main(f3.env([]string{"approve", "A", "design"}, &outBuf, &errBuf))
		done <- result{code, outBuf.String(), errBuf.String()}
	}()
	f3.clock.BlockUntil(1)
	f3.clock.Advance(30 * time.Second) // clock-bound
	select {
	case r = <-done:
		if r.code != 2 || len(f3.walden.Approvals()) != 0 {
			t.Fatalf("timeout: code=%d stderr=%q approvals=%+v", r.code, r.stderr, f3.walden.Approvals())
		}
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("approve did not time out after 30s on injected clock")
	}
}

func TestChecks_R2_AC9_PartialMultiWorktreeRefusal(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, first, second := both(t)
	specifyFeature(f, first, "feat-one")
	specifyFeature(f, second, "feat-one")
	f.readRound("design", map[string]any{"walden-factory": f.head(first), "walden": f.head(second)})
	f.assigned("A", "wf-spec", "design", "")
	f.walden.Refuses = map[string]error{second: errors.New("broken design")}
	before := f.logBytes()

	f.refused(pSpec, args("approve A design --feature feat-one"),
		"wt/walden-factory/event-log", "factory approve A design --feature feat-one")
	if f.logBytes() != before {
		t.Fatal("log changed after partial refusal")
	}

	// Assistant partial refusal with --by operator preserves --by in rerun command.
	f2, _, second2 := both(t)
	f2.walden.Refuses = map[string]error{second2: errors.New("broken design")}
	before2 := f2.logBytes()
	f2.refused(noPane, args("approve A design --by operator"),
		"wt/walden-factory/event-log", "factory approve A design --by operator")
	if f2.logBytes() != before2 {
		t.Fatal("log changed after assistant partial refusal")
	}
}

func TestChecks_R2_AC10_RerunSkipsAlreadyApprovedWorktree(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	f, first, second := both(t)
	specifyFeature(f, first, "feat-one")
	specifyFeature(f, second, "feat-one")
	f.readRound("design", map[string]any{"walden-factory": f.head(first), "walden": f.head(second)})
	f.assigned("A", "wf-spec", "design", "")

	// First run approves first and fails on second.
	f.walden.Refuses = map[string]error{second: errors.New("fix me")}
	f.refused(pSpec, args("approve A design --feature feat-one"))

	// Clear refusal and rerun: only second receives Approve.
	f.walden.Refuses = nil
	beforeApprovals := len(f.walden.Approvals())
	f.ok(pSpec, "approve", "A", "design", "--feature", "feat-one")
	newApprovals := f.walden.Approvals()[beforeApprovals:]
	if len(newApprovals) != 1 || newApprovals[0].Dir != second || newApprovals[0].Feature != "feat-one" {
		t.Fatalf("rerun approvals = %+v, want only [%s]", newApprovals, second)
	}
	if last := f.last(); last.Type != "approval" || !strings.Contains(string(last.Data), "walden-factory") || !strings.Contains(string(last.Data), `"walden"`) {
		t.Fatalf("approval event = %+v", last)
	}
}

func TestChecks_R8_AC1_ApproveDisabled(t *testing.T) {
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	f.assigned("A", "wf-spec", "design", "")
	f.write(f.at("factory.env"), "ROUND=\"r6\"\nOTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n")

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	f.ok(pSpec, "approve", "A", "design")
	if _, err := os.Stat(f.at("state", "telemetry")); !os.IsNotExist(err) {
		t.Fatal("state/telemetry created when disabled")
	}
}

func TestChecks_R8_AC2_ApproveTelemetrySpans(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")

	f, dir := approvable(t)
	realDir, _ := filepath.EvalSymlinks(dir)
	headSHA := f.head(dir)
	f.readRound("design", at(headSHA), "major")
	f.assigned("A", "wf-spec", "design", "")

	// 1. Refused (exit 1) -> approve.outcome=refused, approve.reason populated.
	f.refused(pSpec, args("approve A design"), "1 major")

	// 2. Unchecked (exit 2) -> approve.outcome=unchecked.
	f.readRound("design", at(headSHA))
	f.assigned("A", "wf-spec", "design", "")
	f.walden.StatusFails = map[string]error{dir: errors.New("walden crashed")}
	if r := f.run(pSpec, "approve", "A", "design"); r.code != 2 {
		t.Fatalf("want exit 2, got %d", r.code)
	}

	// 3. Approved (exit 0) -> approve.outcome=approved, status=ok.
	f.walden.StatusFails = nil
	f.ok(pSpec, "approve", "A", "design")

	// 4. Non-holder spec refusal -> carries walden.feature from s.item.Feature right after step 7.
	f.assigned("A", "wf-reviewer", "review", "code")
	f.refused(pSpec, args("approve A design"), "wf-reviewer")

	// 5. Unknown item -> omits item and factory.item.id, strips "factory: " / "factory approve: " prefix in approve.reason.
	f.refused(noPane, args("approve Z design"))

	raw, err := os.ReadFile(f.at("state", "telemetry", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d spool lines, want 5:\n%s", len(lines), raw)
	}

	parse := func(line string) map[string]any {
		rec, ok := telemetry.ParseLine([]byte(line))
		if !ok || rec.Kind != "span" || rec.Name != "walden.approve" {
			t.Fatalf("telemetry.ParseLine rejected walden.approve spool line: ok=%v rec=%+v\n%s", ok, rec, line)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("bad JSON: %v\n%s", err, line)
		}
		return m
	}

	r0, r1, r2, r3, r4 := parse(lines[0]), parse(lines[1]), parse(lines[2]), parse(lines[3]), parse(lines[4])
	a0, a1, a2, a3, a4 := r0["attrs"].(map[string]any), r1["attrs"].(map[string]any), r2["attrs"].(map[string]any), r3["attrs"].(map[string]any), r4["attrs"].(map[string]any)

	if r0["name"] != "walden.approve" || r0["status"] != "error" || r0["item"] != "A" || a0["factory.item.id"] != "A" ||
		a0["approve.outcome"] != "refused" || a0["exit_code"] != float64(1) || a0["walden.feature"] != feature ||
		a0["walden.phase"] != "design" || a0["worktree"] != realDir || a0["commit_sha"] != headSHA ||
		!strings.Contains(a0["approve.reason"].(string), "1 major") || strings.HasPrefix(a0["approve.reason"].(string), "factory approve:") {
		t.Errorf("span 0 (refused) mismatch: %+v", r0)
	}
	if r1["status"] != "error" || a1["approve.outcome"] != "unchecked" || a1["exit_code"] != float64(2) {
		t.Errorf("span 1 (unchecked) mismatch: %+v", r1)
	}
	if r2["status"] != "ok" || a2["approve.outcome"] != "approved" || a2["exit_code"] != float64(0) ||
		a2["worktree"] != realDir || a2["commit_sha"] != headSHA {
		t.Errorf("span 2 (approved) mismatch: %+v", r2)
	}
	if r3["item"] != "A" || a3["walden.feature"] != feature || a3["approve.outcome"] != "refused" {
		t.Errorf("span 3 (non-holder spec refusal) must carry walden.feature: %+v", r3)
	}
	if _, hasItem := r4["item"]; hasItem {
		t.Errorf("span 4 (unknown item) must omit item: %+v", r4)
	}
	if _, hasItemAttr := a4["factory.item.id"]; hasItemAttr {
		t.Errorf("span 4 (unknown item) must omit factory.item.id: %+v", a4)
	}
	if reason4, _ := a4["approve.reason"].(string); reason4 == "" || strings.HasPrefix(reason4, "factory:") || strings.HasPrefix(reason4, "factory approve:") {
		t.Errorf("span 4 approve.reason did not strip prefix: %q", reason4)
	}

	// 6. Multi-repo item (walden-factory added first, walden added second) selects lowest sorted repo (walden) on success.
	fMulti, _, second := both(t)
	realSecond, _ := filepath.EvalSymlinks(second)
	secondHead := fMulti.head(second)
	fMulti.ok(noPane, "approve", "A", "design")
	rawMulti, err := os.ReadFile(fMulti.at("state", "telemetry", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	mSpan := parse(strings.TrimSpace(string(rawMulti)))
	mAttrs := mSpan["attrs"].(map[string]any)
	if mAttrs["worktree"] != realSecond || mAttrs["commit_sha"] != secondHead {
		t.Errorf("multi-repo span worktree=%v commit=%v, want lowest sorted repo walden (%s, %s)",
			mAttrs["worktree"], mAttrs["commit_sha"], realSecond, secondHead)
	}

	// 7. Enabled solely via factory.env (OTEL_* unset in process environment).
	fEnv, dirEnv := approvable(t)
	fEnv.readRound("design", at(fEnv.head(dirEnv)))
	fEnv.assigned("A", "wf-spec", "design", "")
	fEnv.write(fEnv.at("factory.env"), "ROUND=\"r6\"\nOTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	_ = os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	t.Setenv("OTEL_SDK_DISABLED", "")
	_ = os.Unsetenv("OTEL_SDK_DISABLED")
	fEnv.ok(pSpec, "approve", "A", "design")
	rawEnv, err := os.ReadFile(fEnv.at("state", "telemetry", "events.jsonl"))
	if err != nil || !strings.Contains(string(rawEnv), `"name":"walden.approve"`) {
		t.Fatalf("factory.env-only approve did not emit walden.approve span: err=%v raw=%q", err, rawEnv)
	}
	_ = parse(strings.TrimSpace(string(rawEnv)))
}

func TestChecks_R8_AC3_ApproveRejectedNoSpan(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))

	for _, call := range [][]string{
		{"approve"},
		{"approve", "A"},
		{"approve", "A", "design", "extra"},
		{"approve", "--help"},
		{"approve", "-h"},
		{"approve", "A", "design", "--unknown"},
		{"approve", "A", "bogus"},
		{"approve", "A", "design", "--feature", "-bad"},
		{"approve", "A", "design", "--by", "nope"},
	} {
		_ = f.run(noPane, call...)
	}
	if _, err := os.Stat(f.at("state", "telemetry", "events.jsonl")); !os.IsNotExist(err) {
		t.Fatal("rejected approve args must not emit any telemetry span")
	}
}

func TestChecks_R8_AC6_ApproveUnwritable(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "")
	f, dir := approvable(t)
	f.readRound("design", at(f.head(dir)))
	f.assigned("A", "wf-spec", "design", "")
	// Replace state/telemetry with a regular file so spool write fails.
	f.write(f.at("state", "telemetry"), "blocker")

	r := f.run(pSpec, "approve", "A", "design")
	if r.code != 0 || !strings.Contains(r.stdout, "nothing was committed") || !strings.Contains(r.stderr, "state/telemetry") {
		t.Fatalf("unwritable passing approve: code=%d stdout=%q stderr=%q", r.code, r.stdout, r.stderr)
	}

	// Refused approve (exit 1) also keeps exit 1 and refusal message while warning about state/telemetry.
	f2, dir2 := approvable(t)
	f2.readRound("design", at(f2.head(dir2)), "major")
	f2.assigned("A", "wf-spec", "design", "")
	f2.write(f2.at("state", "telemetry"), "blocker")
	r2 := f2.run(pSpec, "approve", "A", "design")
	if r2.code != 1 || r2.stdout != "" || !strings.Contains(r2.stderr, "1 major") || !strings.Contains(r2.stderr, "state/telemetry") {
		t.Fatalf("unwritable refused approve: code=%d stdout=%q stderr=%q", r2.code, r2.stdout, r2.stderr)
	}
}
