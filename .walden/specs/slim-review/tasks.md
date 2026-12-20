---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-20T20:16:35Z
approved_fingerprint: 
source_design_approved_at: 
source_design_fingerprint: 
---

# Implementation Plan

Use the approved design's examples and matrix. No runtime change. Keep the existing hand-off assertions, command examples, closing lines, round JSON and line limits (reviewer 68, orchestrator 80, implementer 53). Line numbers below refer to the starting templates. Replace sentences rather than adding a second policy. Record UTF-8 byte counts of the plan plus each of the reviewer and orchestrator templates before and after, not token or timing estimates.

For tasks 1 and 2, add the named top-level Go tests to `internal/setup/review_policy_test.go`. Generate a fresh default round through `Run` in `t.TempDir()` as in `instructions_test.go`. Read each generated file and relevant section separately. Check complete conditions tied to their actions against independent literal clauses, not word lists or copies read from the template. Require each expected section, reject contradictory old directions, and fail on missing files, empty cases or skipped checks. Run the assertions directly in the named tests. Never simulate a model's choices. At review, mutate disposable copies and confirm the specific assertion fails, not just the build.

- [ ] 1. Publish the review, readiness and context rules
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `NFR1`
  - Design: Review and readiness, Context, Published instructions, Testability Matrix
  - In `assets/factory/roles/reviewer.md` replace repeated introductory advice (3–9), round explanation (17), review and follow-up rules (37–49) and delta rule (53). Keep the read-only boundary, resource locks, shared-state and integration reviews, severity rules and all round 0 checks. In the orchestrator role replace the hand-off and verdict rules (18, 35, 37). Align `assets/factory/PLAN.md` readiness (21), shared team policy and CLI instructions (97, 106). Leave implementer resets unchanged.
  - `TestSlimReviewDepth`: check the whole first-pass contract for both maintenance and features, including independent base and all commits in each repository, failure paths, mutations, test sensitivity and end-to-end evidence. Features also require each criterion, tasks, release and verification checks. Check short clean and finding reports against every field in the design, evidence limits, no repeated narrative, rechecking affected paths, closure of open IDs only, carry-forward and agreed exceptions. Require round 0 again on corrected specs. Check all delta commits and diffs, unrelated changes and regressions, and same-step full review without a delta flag and with a reason for every unsafe base. In both readiness clauses require the latest independent code verdict, exact current map including unchanged repositories and no outstanding blocker or major. Reject an earlier clean verdict, round 0 alone, or even one omitted or moved head.
  - `TestSlimReviewContext`: check the shared plan and orchestrator for consecutive known same-item work across a fix, switches including returns, and unknown history. Isolate each CLI section from the other. Require registration, no open step, readiness before each control and one assignment, pi reset then registered name, Claude clear, no interruption, no orchestrator reset and no retry on uncertain delivery. In the reviewer role check the current board, handover, holder, assignment, previous verdict and findings over memory, pinning before reading, rechecking before submission and stopping on unresolved conflicts, relevant dirt or drift.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestSlimReviewDepth$' ./internal/setup | awk '{print} /^--- PASS: TestSlimReviewDepth [(]/{n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestSlimReviewDepth ("
      covers: ["R1.AC1", "R1.AC2", "R1.AC3", "R1.AC4", "R1.AC5"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestSlimReviewContext$' ./internal/setup | awk '{print} /^--- PASS: TestSlimReviewContext [(]/{n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestSlimReviewContext ("
      covers: ["R2.AC1", "R2.AC2", "R2.AC3"]

- [ ] 2. Separate product reproduction from standalone diagnostics at startup, hand-off and recovery
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `NFR1`
  - Design: Diagnostics and takeover, Published instructions, Testability Matrix
  - Replace the orchestrator's wait, preparation, reproduction, Start and Resume instructions (20, 28, 31, 62, 68), the plan's round goal, kind, hold, item cycle and integration language (11, 36, 82, 111–112, 225), and section 10's blanket reassignment and holder check in `references/running.md` (219–220). Replace the reviewer reproduction paragraph (57) and implementer reproduction instructions (23–25). Keep the resume prompt and verification rules.
  - `TestSlimReviewDiagnostics`: check the generated plan and orchestrator role for a separate pinned worktree, actual branch and base, source, kind and scope, no feature for standalone work, and the cost of assigning on an existing item (phase change, void request, recheck before requesting again, never reopen integrated work). Require a free registered reviewer first or free eligible implementer, otherwise pending, no displacement, self-review or tester substitution. Check both holder roles separately for read-only revision verification, evidence, confidence, limits, outcome, failed launch and blocked path, and closure of reproduction only with commits.
  - Bind each action to its condition in the plan and role. Ordinary reproduce-first goes to specification. Only plan authorization **and** matching `diagnostic-only` scope **and** verified result lead to reporting once and ending dispatch, not readiness, integration or delivery. Unresolved conflicts or missing results stay outstanding. For the design's D/P swap, exchange the two **action phrases** in a disposable template, regenerate, and require this test to fail. Also remove each guard separately. Do not swap IDs in unchanged text or implement a test-only router.
  - At reporting, have the orchestrator check for an existing disposition and otherwise ask once per standalone result whether to keep or drop (nonblocking, default keep). Require explicit authorization for a drop via the corresponding decision or answered question. Silence never permits it. Check these clauses and the guide's warning that an open diagnostic protects its own and underscore worktrees, including main and integration, at close. Deleting the disposition rule must fail the check. No automatic cleanup or new permission.
  - Check the wait exit condition and the routes from Start and Resume, shared plan and guide independently. Require product readiness and separate diagnostic accounting, no holder needed for a reported diagnostic, no reopening on an idle warning, no restart after close, resume only on a board hold, no duplicate setup. Require board and roster checks, preservation of all active assignments including after a usage limit, blocked and paused handovers, investigation of uncertainty, and recovery only after confirming loss or a free interrupted holder without pending delivery or completion. Check collection before waiting and after wake against item, assignment, holder and revision, including earlier results.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestSlimReviewDiagnostics$' ./internal/setup | awk '{print} /^--- PASS: TestSlimReviewDiagnostics [(]/{n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestSlimReviewDiagnostics ("
      covers: ["R3.AC1", "R3.AC2", "R3.AC3", "R3.AC4"]

- [ ] 3. Freeze the offline inputs and prove the two probes independently
  - Requirements: `R4.AC1`, `NFR2`
  - Design: Offline exercise, Scratch workflow, Failure Modes And Tradeoffs
  - Create a self-contained input directory under `tests/` with the four application cases, local probes, managed session driver for task 4, helpers and fixed expected observations and histories. Commit that entire set and its literal SHA-256 pin outside the set before evaluating either version. Check sorted length-prefixed relative paths and raw contents before every run. Never refresh a pin during a proof. Keep benchmark inputs, browser cases, Core mutation checks and verification helper untouched.
  - Add `tests/slim-probes.test.sh` for the local exercise. In disposable storage run the committed Python fixtures with `python3 -B`, fresh stores, injected rejection before mutation, and a second process for reload. Check all eight observations against the design table, including the current list. Derive discrepancies from actual acknowledgement versus reload and warning versus rejected write, never from a case label or expected verdict. Require both faults, durability only after warning repair, neither, and missing warning alone. All accepted writes must persist without discrepancies. An absent probe, failed process or unreadable result must fail, not count as clean.
  - Exercise refusal on disposable input copies with one byte changed, one missing file and one extra file. Compare matching records, then require refusal of missing, unequal and equal-but-unpinned digests, changed discrepancy identities and wrong finding histories. Ignore differences in Git IDs across builds, not within a run. Print the exact pass line once only after all assertions. Use Bash 3.2 and Python 3.9 standard library, no cached bytecode or writes to the source tree.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "tests/run.sh slim-probes | awk '{print} $0==\"PASS (slim-review R4.AC1) frozen probes\"{n++} END{exit n!=1}'"]
      expect_output: "PASS (slim-review R4.AC1) frozen probes"
      covers: ["R4.AC1"]

- [ ] 4. Exercise takeover and follow-up verdicts through the scratch CLI
  - Requirements: `R3.AC3`, `R3.AC4`, `R4.AC1`, `R4.AC2`, `NFR1`, `NFR2`
  - Design: Diagnostics and takeover, Offline exercise, Scratch workflow, Testability Matrix
  - Add `tests/slim-review.test.sh` to run the pinned driver against the current worktree. Follow verify-factory's item-workflow recipe: `session` with `--worktree`, `--with-repo`, absolute `--drive`, unique prefix and fresh external scratch and evidence directories. Use the candidate harness for either target, resolve inputs beside the driver and expose a documented optional target and evidence path for comparison runs. Keep the default proof independent of checkout history or another checkout. Use only fake Core, isolated identities through helper `exec`, local Git fixtures, no tester, models or telemetry export. Keep status stable for doctor. Always clean up, even on failure.
  - Use both ordered takeover cases in the design with fresh diagnostic pairs, two revisions, two distinct read-only checks, registered reviewer and implementer, and no sleeps. Capture actual Git IDs before dispatch. Inspect `show` for registration, assignments, evidence, results and bare reproduction phase without a holder. A fresh reader gets only IDs and board access. Compare before, between and after, including repeated reads, with the fixed outcomes. Check invocation records, unchanged trees and events for exactly one assignment, invocation and completion per item, matching actor and revision, no drop, merge or delivery. No model behavior is inferred.
  - On a separate disposable product item commit each case and run the pinned probes at the actual head. Compare all observations and discrepancy sets independently. Fill the generated reviewer JSON example with observed findings and evidence, not expected answers. Check refusal of a non-reviewer with unchanged log, then submit as holding reviewer after the initial implementation and each of two fixes. Check `show` and `review.round` events for each full Git map, finding identities, severity, evidence, counts and closures: two majors, both closed with durability carried as one major, then that ID closed and none left. Check the fourth warning-only head separately. Never pass on totals alone.
  - Save commands, exits, doctor output, build metadata, calls, board and events outside scratch. Require `log verify`, successful cleanup, no surviving service and retained evidence. Record digest, build identity, observations and verdict history for the task 3 comparator. Print the exact pass line only after the complete session and evidence checks. For a two-version comparison run the identical committed driver on both clean targets and require the comparator to accept their records. Do not claim reviewer equivalence or live savings.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "tests/run.sh slim-review | awk '{print} $0==\"PASS (slim-review R3.AC3 R3.AC4 R4.AC1 R4.AC2) scratch verdicts\"{n++} END{exit n!=1}'"]
      expect_output: "PASS (slim-review R3.AC3 R3.AC4 R4.AC1 R4.AC2) scratch verdicts"
      timeout: 10m
      covers: ["R3.AC3", "R3.AC4", "R4.AC1", "R4.AC2"]
