---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-20T18:27:01Z
approved_fingerprint: 
source_requirements_approved_at: 
source_requirements_fingerprint: 
---

# Feature Design

## Architecture

Change the instructions that a new round gets. The CLI already records who holds a step, the commits, the review, and the findings. It does not judge whether a review was thorough. The pilot compared different reviews. It gives no basis for skipping checks or estimating savings.

### Review and readiness

In `assets/factory/roles/reviewer.md`, shorten the report, not the review. Keep the round JSON example, closing lines, and the existing rules for round 0, shared scripts, and integration. Replace overlapping prose within the role limits.

- Before each pass, read the current board, including the handover. Check the assignment, holder, previous verdict, findings, and each worktree against it. Pin the commits before reading. Check them again before submitting. Stop on an unresolved mismatch, a dirty tree that affects the review, or a moving head. Never attribute a check to a later commit.
- An independent reviewer reads the first change commit by commit against the base in every repository. For maintenance use the stated contract and repository rules. Keep failure paths, cross-repository effects, test robustness, mutations in disposable copies, resource locks, and end-to-end evidence for both kinds of item. For a feature also check every criterion, task completion, release check, and verification in check mode. Incomplete evidence never counts as a pass.
- Keep the scope, commands or checks, outcomes, and limits in `text`. No retelling of commits or repeated logs. Put the actual discrepancy, expected result, command and relevant output, location, severity, owner, and smallest fix in the finding. Keep the existing severity rules. A clean report needs no finding. Cite unchanged evidence by reference only where no fresh check is due.
- Check each prior finding and affected paths again. Close only open IDs. For a surviving blocker or major, close the old ID and include it by reference in a fresh finding so that the new counts include it. Keep agreed `finding leave` decisions distinct. A corrected design or task plan always returns to round 0. Keep the existing approval and repeated-failure rules.
- For a code delta, compare **all** commits and the full diff since the latest code verdict in every repository, including unchanged heads in the new map. Check regressions and unrelated changes, not just named fixes. Either is a finding. A verified fix alone can be clean. If a prior commit is missing, ambiguous, or not an ancestor, require full code review instead. Resolve an assignment mismatch with the orchestrator before proceeding.

In `assets/factory/roles/orchestrator.md` and `assets/factory/PLAN.md`, require the latest independent code review or delta, not the most recent passing one. Before a merge request, compare its full commit map with every current head. Use the event when a displayed abbreviation is insufficient. No verdict, round 0 alone, any missing or changed head, or an unresolved blocker or major means not ready. Retain all other gates. `status` checks for moved heads only after readiness or integration. It cannot replace this check.

### Context

Put the reviewer rule in the shared part of the plan, outside either optional CLI section. Align both sections and the orchestrator's hand-off rule. Only a free reviewer in the same known conversation on the same item skips the reset. A fix by another worker does not change the reviewer's last item. A switch, return after another item, or unknown prior context requires a fresh conversation. Check registration, no step in progress, and `idle` or `done` before each control and the single assignment. On pi send `/new` then `/name <full-name>` with the registered name. On Claude Code send `/clear`. Stop on uncertainty about readiness or control delivery. Do not interrupt, reset the orchestrator, change implementer policy, or send another work prompt. The board check still applies on every follow-up.

### Diagnostics and takeover

Use the existing `reproduction` step for an authorized, read-only investigation at a named revision. In the plan and orchestrator role require a free registered reviewer first, otherwise a free eligible implementer. If neither is available, leave the work pending. Never replace an active assignment. Do not turn a required tester check into a diagnostic or allow self-review.

In `assets/factory/roles/implementer.md` and the reviewer role, require the holder to verify the revision and record the check, evidence, outcome or cause, confidence, and limits. A failed launch is not a result. If unable to run the check, report the obstacle through the existing blocked path. Use `done` with `--step reproduction`, `--commit` per repository, and the record. This closes the step, not the item. Keep the existing permissions, verify skill, and lock rules.

The orchestrator's current resume paragraph says to assign every open step again. `assign` replaces the holder's assignment. Distinguish these cases in the role, plan, and `references/running.md`:

- After a formal hold, keep the resume and handover procedure for interrupted work. Never repeat a completed diagnostic merely because its item is open.
- When only the orchestrator changes, inspect the current assignments and recorded results before waiting. Leave surviving diagnostic workers alone. Use `wait` for changes and recheck changed boards. Match each `step.done` to its item, assignment, holder, and checked revision. Report each distinct outcome and hash once, including a completion before takeover. A missing or mismatched result stays outstanding. Investigate uncertain workers through the existing recovery path, not automatic redispatch. No cursor change or new acknowledgement protocol.

### Offline exercise

Add a separate, synthetic review exercise in `tests/slim-review.test.sh` and test-only helpers under `tests/`. Use Bash 3.2 and Python 3.9 standard libraries. Do not edit the benchmark, browser cases, verification helper, or `tests/core-sensitivity.sh`. The pilot observed two issues. Neither was a planned mutation. Freeze the following worked example, fixture sources, driver, and expected outcomes **before** comparing versions. Identify the input files by digest. Run the same driver outside the target via the helper's `--worktree` and `--drive` arguments. Resolve the probe files relative to the driver, not the target. Record each build identity and the input digest with its observed results. Compare discrepancy sets and finding histories, not Git IDs between runs. The check for new wording runs on the candidate only.

Start with an empty store. Add `tea`. Test an accepted write and a rejected write in fresh stores at every revision. On success require a saved acknowledgement, no warning, and `tea` after reload. On rejection the in-memory list contains `tea`, but a new reader sees an empty store. The exercise requires an honest acknowledgement and a visible warning, not recovery of a rejected write.

| Committed change in the disposable application | Rejected write acknowledgement | Warning | Discrepancies |
| --- | --- | --- | --- |
| Both faults | saved | absent | false durability and missing warning |
| Repair warning only | saved | visible | false durability |
| Repair acknowledgement too | memory only | visible | none |
| Independently break warning only | memory only | absent | missing warning |

Use a test-only file store with a writer that raises `OSError` on demand before modifying the file. Do not rely on file permissions. Run the committed application with `python3 -B` in a fresh process and reload through a second process. Capture the acknowledgement, warning, current list, and reloaded list separately. The storage adapter catches the write error and returns failure. One fault ignores that return value when claiming success. The other puts the warning only in an exception handler that the adapter prevents the caller from reaching. Replace the dead handler with feedback on failure for the partial fix. Neither detector uses a case name, source text, or supplied finding. This is a test of the offline exercise and the board, not a claim about a live reviewer.

### Merge order

Merge the hand-off guidance change `slim-instructions` first. Both changes touch `assets/factory/PLAN.md`, `assets/factory/roles/orchestrator.md`, and `references/running.md`. Preserve its single assignment, board refresh, roster, and private temporary file instructions. Put the new setup checks in a separate file. Leave the combined changelog to the documentation owner.

## Options Considered

A new review mode or automatic context tracker would duplicate the board and change runtime policy. A word limit would encourage omission of evidence. Keep the existing round file and vary what the reviewer repeats. Never reuse a conversation across items. The earlier multi-item experience in `references/lessons.md`, section 9, argues against it.

## Simplicity And Elegance Review

Deleting the repeated reset instruction alone leaves the takeover rule wrong and gives no guidance when context is unknown. State each decision where the agent makes it. Reuse the existing `init`, `review submit`, `done`, and `show` paths. No production code, new flag, board field, session store, or dependency.

## Failure Modes And Tradeoffs

Generated wording is observable. Whether a model follows it is not part of this offline proof. A board can record a wrong verdict. Compare recorded findings to independent observations, not just command success. A missing probe, unexpected process failure, or unreadable result fails the exercise, never a clean review. Product overrides and existing rounds keep their current files. Retain the existing template update process.

## Verification Plan

### Published instructions

Use Go 1.22 setup tests in a new `internal/setup/review_policy_test.go`. Generate fresh default rounds with `Run` in `t.TempDir()` as in `internal/setup/instructions_test.go`. Read the resulting plan and role files, not just their sources. Check the resumption advice in `references/running.md` too. Use independent, complete condition and action clauses in the relevant sections. Reject obsolete blanket instructions, not just missing words. Check each optional CLI section with only the common rules and its own controls in scope. Test the reviewer, implementer, and orchestrator copies separately. Do not concatenate the files or implement a test-only routing policy. Keep `tests/formats.test.sh` examples and the existing hand-off checks intact. The reviewer should try deleting a guard and reversing a decision in disposable copies to check test sensitivity.

### Scratch workflow

Provide a local probe check without Core and reuse the same probes in the CLI exercise. Register the latter through the existing `tests/run.sh slim-review` selector. Run a managed `verify-factory.sh session` with `--with-repo` and a custom `--drive` script. Follow the item-workflow recipe. Use fresh private scratch and evidence directories outside the target, a unique prefix, no telemetry export, and fake Core only. Keep Git status stable. Require doctor success, start the scratch team without a tester, and use helper `exec` with the registered caller for every CLI action. Capture exit status, output, build metadata, doctor, fake calls, board and log evidence. Check `log verify`, cleanup, and retained evidence before reporting success.

1. Drive two distinct diagnostic items through real assignments to reviewer and implementer. Use separate revisions and checks. In one run of the scenario read both open assignments at takeover, then finish reviewer first. In the other finish implementer before takeover, then reviewer. Use fresh item pairs. Order the `done` calls explicitly, without sleeps. Have each worker run a distinct read-only check once and record its invocation outside the disposable repository. A fresh reader uses only item IDs and board access, not driver variables or worker output. Read `show` before, between, and after completions. Compare the recovered records with fixed expected outcomes and the Git commits captured before assignment. Repeated reads must yield the same two distinct records, not four. Check invocation counts and the event log for one check, assignment, and completion per diagnostic, no tester, no delivery, and unchanged diagnostic trees. This models loss of conversational context, not a Core restart.
2. Commit the synthetic application in a scratch worktree. Run both write paths at each revision. Bind raw observations to `git rev-parse HEAD` before advancing. Build findings from the observed acknowledgement versus reload and the warning versus rejection. The detector receives only these observations, never the table of expected results. Fill the round JSON example from the generated reviewer role with the actual commits, findings, and evidence. Do not copy a second schema into the driver. As the holding reviewer submit the first review, then reviews after each `fixes` step. Exercise a refused non-reviewer submit with no appended event. Check `show` and the full `review.round` events against the worked example and Git, independently of the submitted JSON. Require the actual discrepancies and evidence, not just counts. Expect two majors, then both IDs closed with one carried major, then its ID closed and a clean verdict. Commit and check the warning-only fault separately. Do not treat passing scratch commands as evidence that an agent chose the policy.

### Testability Matrix

Review of the drafted design. The first three requirements specify instructions. Generating a round publishes all branches of the policy. Inspect the applicable clauses in those files for each case below. The scratch checks also demonstrate that the prescribed records survive hand-off. Only the last requirement needs the exercise itself to produce a verdict.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | Generate first-pass guidance for maintenance and features | Review and readiness: reviewer and orchestrator roles | Invariant: independent full diff, rules, failure, mutation and end-to-end checks for both, Walden for features | contract | inner loop | None |
| `R1.AC2` | Generate clean, finding, and follow-up instructions | Review and readiness: report and round fields | Required evidence and limits, no repeated narrative or skipped checks | contract | inner loop | None |
| `R1.AC3` | Generate fix and corrected-spec branches | Review and readiness: findings and round 0 clauses | Open major counted again, affected paths checked, corrected plan read again | contract | inner loop | None |
| `R1.AC4` | Generate delta guidance for valid and unusable bases | Review and readiness: delta paragraph | Every repository since last code verdict, unrelated change or regression reported, unsafe base gets full review | contract | inner loop | None |
| `R1.AC5` | Generate readiness gate for two heads | Review and readiness: plan and orchestrator gate | No missing, moved, round-0-only, or superseded clean map suffices | contract | inner loop | None |
| `R2.AC1` | Generate same-item hand-off rule | Context: shared plan and orchestrator | A, fix by owner, A: no reset, one assignment | contract | inner loop | None |
| `R2.AC2` | Inspect each CLI variant for A, B, A and unknown history | Context: plan and control order in role | Both switches and unknown reset, pi restores name, Claude clears, no busy control | contract | inner loop | Scope |
| `R2.AC3` | Generate follow-up rule for conflicting memory | Context: reviewer start and stop clauses | Current assignment, findings, verdict, and heads prevail or stop | contract | inner loop | None |
| `R3.AC1` | Generate routing with no tester | Diagnostics and takeover: plan and roles | Reviewer first, free implementer next, read-only, neither test nor self-review | contract | inner loop | None |
| `R3.AC2` | Generate no-free-worker branch | Diagnostics and takeover: orchestrator | Pending, no replacement or reclassification | contract | inner loop | None |
| `R3.AC3` | Generate successful and failed check instructions | Diagnostics and takeover: both holder roles | Revision, evidence, outcome, confidence, limits, reproduction only, failed launch not success | contract | inner loop | None |
| `R3.AC4` | Generate live takeover and formal resume guidance | Diagnostics and takeover: role, plan, running guide | Active assignments survive, earlier results included once, missing outstanding, hold distinct | contract | inner loop | Replay |
| `R4.AC1` | Run both faults, each alone, and neither. Accept and reject writes | Offline exercise: feedback, new reader, and discrepancies | Worked example, including successful reload and no false findings | example | inner loop | Rejection |
| `R4.AC2` | Review three successive heads through the CLI | Scratch workflow: board and events after each fix | Two defects, durability only, then none at distinct Git heads | end-to-end | checkpoint | Verdict |

- `R2.AC2` Observability: one CLI's instructions could mask the other's absence. Published instructions: check each with the other optional section excluded. Accepted.
- `R3.AC4` Controllability: a real takeover has unpredictable completion order. Scratch workflow: sequence the two orders and use fresh board readers at each boundary. Accepted as an additional checkpoint, not a simulation of model behavior.
- `R4.AC1` Controllability: a writable host can defeat a permissions test. Offline exercise: reject explicitly in the disposable writer and use fresh readers. Accepted. The local example runs without Core. Reuse it at the checkpoint.
- `R4.AC2` Oracle: replaying the submitted findings as expectations could hide a false clean verdict. Scratch workflow: use the fixed discrepancy table and independent Git identities. Accepted. Only the CLI checkpoint sees the final recorded verdict, closures, and commits together.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Review and readiness. Generated instructions and scratch verdict history. |
| `R2` | Context. Shared rule and both CLI sections, checked against the roles. |
| `R3` | Diagnostics and takeover. Published routing rules and both completion orders. |
| `R4` | Offline exercise. Independent discrepancies and follow-up records at real commits. |
| `NFR1` | Current board, findings, commit maps, and takeover readback. |
| `NFR2` | Disposable local stores, Git worktrees, and fake Core under the managed session. |
