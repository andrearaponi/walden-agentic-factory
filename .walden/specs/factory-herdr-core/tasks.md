---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-19T16:43:47Z
last_modified: 2026-12-19T20:03:13Z
approved_fingerprint: sha256:2d813aeeca4ce85bb653af2800162f1fa4bd0b2b28d2842a7460ea32378ccef5
source_design_approved_at: 2026-12-19T16:18:40Z
source_design_fingerprint: sha256:0864a0cd9efced774b26e70e29dfc7657ec1d210dff450b9669845ef3316c007
---

# Implementation Plan

Follow the [approved design](design.md) in order. Each task includes the named tests. Each implementation task adds new checks. The 0.6.0 help check is an additional regression test. The [Core observations](api-notes.md) supply protocol examples, not passes for this plan.

## Order and approval boundaries

| Tasks | What can be checked at this point |
| --- | --- |
| 1 to 5 | Isolation, durable launch records, and the Core protocol. No production command may select a partially ported client. |
| 6 to 10 | Callers, startup, recovery, removal, and messages against the injected Core. |
| 11 to 15 | Waits, views, alerts, the detached watcher, and safe closing. |
| 16 and 17 | Attribution, privacy, and reading historical sessions. |
| 18 to 20 | Switch the production default once. Exercise the compiled CLI, the published workflow, and races. |
| 21 | Check the integrated tree. This is not a release or publication step. |

Work in numerical order. Each note lists the code dependencies. Keep the binary buildable. Do not install, distribute, or use intermediate builds on real rounds. Stage the typed Core entry points behind the existing Go injection points. Until the last consumer moves, keep any old interface needed for compilation separate from the new connection. Do not route a failed Core request to the TUI. Do not add a backend flag, a test mode to the binary, or an alternate implementation just for tests. A proof of a component before the switch must call the production component that the CLI will use. Repeat the public behavior through the compiled CLI at the switch.

### Earlier proof reviews

Before replacing a test, file, or branch named by an active earlier proof, obtain approval of any necessary task-only revision in that feature. This plan does not authorize edits to those plans, retirement, or approval. The additive work can start independently. Stop at the first affected change if the old proof still requires obsolete behavior.

The baseline is `8ccae637e734` plus the approved requirements of this feature. Walden 0.21 reported 43 supersessions and 59 qualifications across 13 features. No entire task transferred. Use `walden trace <feature> --json` and the task's actual commands together. Some checks name no criterion in `covers`. The following are review targets, not a request to discard every test of each task.

| Earlier feature | Tasks to check before replacement | What to retain and where to test the change |
| --- | --- | --- |
| `factory-agents` | 1, 2, 3, 4, 6, 8 | Replace pane files, split geometry, and TUI launch selectors. Keep argument, skill, timing, build, and watcher guarantees. See 2, 3, 7 to 9, 14, and 18. |
| `factory-commands` | 1, 2, 5 | Replace the TUI client, pane lookup, and notification expectations. Keep role refusals, attribution, and the append boundary. See 3, 6, 10, and 13. |
| `factory-wait` | 4, 6, 7, 10, 11, 12 | Replace agent-get and two-call waits, obsolete file lists, and the per-answer handshake assumption. Keep cursor, timer order, cancellation, and repeated cold-process checks. See 5, 6, 10, 11, and 20. |
| `factory-serve` | 2, 5, 9, 10, 11 | Replace startup retries, the literal `pendingStartup` and `agentAnswer` checks, and three old mutations. Keep service isolation, real shutdown, load, and proof sensitivity. See 14 and 20. |
| `factory-status` | 1, 3, 8 | Replace TUI status fixtures and obsolete file checks. Keep the git check, format 1, signal handling, and timing checks. See 4 and 12. |
| `factory-worktree` | 4, 5, 7 | Replace `NotifySound` and the TUI notification channel. Keep notifier limits, safe arguments, failure isolation, and worktree checks. See 13 and 15. |

The remaining seven linked features only have qualifications: `factory-setup`, `factory-checks`, `factory-close`, `factory-lock`, `script-event-hooks`, `agent-session-tracing`, and `tool-efficiency`. Preserve their valid selectors and change fixtures at the corresponding implementation task. If a selector itself no longer proves the promised behavior, obtain a reviewed replacement first. Never fake a historical pass with an empty test, a disabled assertion, a dummy file, or matching source text.

### Rules for every task

- Write the new assertion with the behavior. Use literal protocol replies and independent expected outputs. A selected test must run without a skip. Every task repeats the repository's clock guard. Mark only genuine fail-safe bounds with `// clock-bound`. Use `internal/clocktest.Clock`, channels, and process barriers to control order, never a sleep as proof.
- Use temporary directories outside the worktree and the isolated setup in task 1. No real Core, TUI, agent, desktop notification, shared lock, or remote collector is part of a proof. Only a controlled loopback collector may listen. No checked-in binary, generated evidence dump, or global skill or config change.
- Keep the existing exit codes, role checks, and board semantics unless the approved requirements change them. Run the surviving regression checks of each affected package as well as the named proofs. Inspect failures rather than disabling them.
- The long timeouts below bound process builds, repeated race tests, and the integrated suite, not application timers. Finish with the two shell environments in task 21. The restricted path requires Go for this repository's test builds. It lacks Go on the planning machine. Resolve that prerequisite in the verification environment or report that checkpoint blocked. Do not widen the restricted path or skip a check.
- After integration, use the Walden CLI outside the proof steps to verify this feature and the affected earlier features on the same code identity. Inspect the evidence and remaining holes. No proof invokes another proof workflow.

## Tasks

- [x] 1. Protect every test entry point from the host runtime
  - Requirements: `R7.AC5`, `NFR3`
  - Design: Verification Plan (Test isolation and previous proof contracts), Architecture (Package boundaries)
  - Notes: First. Add fail-closed isolation helpers to `internal/herdr/herdrtest` and the Go process fixtures. Prepare `tests/lib.sh`, `tests/formats.test.sh`, `tests/verify-factory.test.sh`, and the `verify-factory` helper before any production lookup changes. Provide a stateful fake `hc connect` with private per-run files, separate control and event streams, barriers, safe call logs, and inert `pi` and `claude` executables. Clear inherited Core, worker, TUI, and OTLP settings. Set private home, XDG, endpoint, session, and lock paths. Keep the existing fake TUI only for tests not yet ported. Verify the new helper path with a synthetic launch, send, and subscription failure against the fake protocol, without starting a coding agent. Make `doctor` and `exec` reject a missing or substituted fake, even with a second executable later on the path. Exercise two scratch directories and a failing cleanup path. Check that only the recorded scratch children exit and that evidence survives outside scratch.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreIsolatedProcessEnvironment$", "./internal/herdr/herdrtest"]
      expect_output: "--- PASS: TestCoreIsolatedProcessEnvironment ("
      covers: ["R7.AC5", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreFixtureDoctorAndCleanup$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreFixtureDoctorAndCleanup ("
      covers: ["R7.AC5"]
      timeout: 15m
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 2. Persist launch identity and guard legacy folders
  - Requirements: `R1.AC6`, `R2.AC4`, `R2.AC7`, `NFR1`, `NFR3`
  - Design: Architecture (Launch identity and local state), Failure Modes And Tradeoffs
  - Notes: Needs 1. Add the versioned register, local lookups, and round-directory flock in `internal/round`. Round-trip `reserved`, `bound`, `ready`, and non-authoritative `past` records. Test malformed, duplicated, copied, truncated, and unreadable state separately from absence. Check mode 0600, sync and rename failure handling, and a second process excluded across file replacement. Inject failure before publishing the next record. Preserve other members, board, and archive ID. In `internal/setup/round.go`, check legacy rows and unreadable legacy files before the first write by `init --update-scripts`. Compare the old binary, board, and registration bytes, and cover a normal refresh too.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreRegisterPersistence$", "./internal/round"]
      expect_output: "--- PASS: TestCoreRegisterPersistence ("
      covers: ["R2.AC4", "R2.AC7", "NFR1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreRoundMutationLock$", "./internal/round"]
      expect_output: "--- PASS: TestCoreRoundMutationLock ("
      covers: ["R2.AC7", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreLegacyRefreshGuard$", "./internal/setup"]
      expect_output: "--- PASS: TestCoreLegacyRefreshGuard ("
      covers: ["R1.AC6"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 3. Implement and test the generation 1 connection
  - Requirements: `R1.AC2`, `R1.AC5`, `R7.AC5`, `NFR2`, `NFR3`, `NFR4`, `C1`, `C2`
  - Design: Architecture (The Core connection), Verification Plan (Controls and independent checks)
  - Notes: Needs 1. Implement the typed `Open` and session operations in `internal/herdr`. Resolve only `hc` for this path. Exercise `terminal.run` from a shell and an ordinary terminal with misleading TUI variables. Use plain `connect`, an explicit handshake, required method checks, unique IDs, and bounded JSON lines. Use the released 0.1.23 field names, not the TUI envelopes. Check list, get, run, send, read, kill, remove, and the transition to notifications. Feed literal wire fixtures through a local executable. Cover split writes, extra fields, wrong IDs, malformed and oversized replies, missing arrays, duplicate addresses, stable error kinds, timeouts, and EOF. Exercise cancellation during a blocked read, write, and hand-off. Join the child, not its process group. Add the independent in-process session fake with controllable replies, acceptance of input, and event barriers. Keep raw replies and stderr out of errors.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreWireGenerationOne$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreWireGenerationOne ("
      covers: ["R1.AC2", "R1.AC5", "C1", "C2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreProtocolRefusals$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreProtocolRefusals ("
      covers: ["R1.AC5", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreConnectorCancellation$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreConnectorCancellation ("
      covers: ["NFR2", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreFakeIndependentSessions$", "./internal/herdr/herdrtest"]
      expect_output: "--- PASS: TestCoreFakeIndependentSessions ("
      covers: ["R7.AC5", "C1"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 4. Verify control targets and classify live records once
  - Requirements: `R3.AC4`, `NFR1`, `C1`
  - Design: Architecture (Callers and control targets), Architecture (#views-alerts-and-closing), Failure Modes And Tradeoffs
  - Notes: Needs 2 and 3. Build one projection in `internal/herdr` for batch preflight, status, and closing. Index only local records. Distinguish confirmed absence, finished, conflicting, live with a null root, and unavailable. Keep a finished namesake separate from a live record of the same name. Validate the core, address, labels, name, canonical launch folder, executable, creation time, and root PID before each target operation on that same connection. Re-read the registration before submission. Vary one fact at a time. A changed foreground PID must not break ownership. A copied register, changed root PID, kept terminal, recovered shell, or another core's `t1` must produce zero read, send, kill, and remove requests. A disappeared address never redirects to a name.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreControlTargetFence$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreControlTargetFence ("
      covers: ["R3.AC4", "NFR1", "C1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreLocalTerminalProjection$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreLocalTerminalProjection ("
      covers: ["R3.AC4", "NFR1"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 5. Reduce snapshots and ordered facts into launch observations
  - Requirements: `R5.AC1`, `R5.AC5`, `NFR2`, `NFR3`, `C1`
  - Design: Architecture (A shared observation model for wait and serve), Verification Plan (Controls and independent checks)
  - Notes: Needs 3 and 4. Add the shared reducer and subscription reader in `internal/herdr`. Check both launch and round filters. Distinguish root reports from child reports. Replay creation, label removal and re-entry with `data.record`, keep, loss, restart, finish, and removal. Exercise status before turn, two blocks in one millisecond at turn zero, heartbeat ahead of queued changes, sequence gaps, `missed` with stale follow-ups, and a new stream with a lower sequence. Compare observations to a hand-written timeline. Isolate an invalid member. Invalidate a broken stream or 45 seconds of silence, not its peer sessions. Exercise the consumer that stops reading. Do not infer a turn or completion from the display.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreSubscriptionTranscript$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreSubscriptionTranscript ("
      covers: ["R5.AC1", "R5.AC5", "C1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreObservationOccurrences$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreObservationOccurrences ("
      covers: ["R5.AC5", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreStreamFailureAndRelease$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreStreamFailureAndRelease ("
      covers: ["NFR2", "NFR3"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 6. Resolve callers before any role-checked action
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `NFR1`, `NFR2`, `C3`
  - Design: Architecture (Callers and control targets), Verification Plan (Test isolation and previous proof contracts)
  - Notes: Needs 2 to 4 and the relevant earlier proof reviews. In `internal/cli/actor.go` and `perm.go`, resolve the caller once. Verify the origin via the connector child's `HC_SOCKET` and compare the selected core. Require the live registration, launch marker, and matching enabled role for a worker. Exercise actual `cli.Main` calls for append, approval, operator attribution, `inbox`, `wait`, and `serve`. Assert the recorded actor, matching cursor, allowed role, and refusal help. Check a shell, an ordinary Core terminal, an unmarked factory worker, a caller before publication, a removed or foreign worker, conflicting endpoints, and a timeout across the whole check. For failures assert no append, cursor consumption, Walden call, or service action. Keep help and offline commands independent of Core. Migrate the role fixtures, not the operator policy.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreWorkerAndAssistantActors$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreWorkerAndAssistantActors ("
      covers: ["R3.AC1", "R3.AC2", "C3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreRefuseUncertainActor$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreRefuseUncertainActor ("
      covers: ["R3.AC3", "NFR1", "NFR2"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 7. Preflight the full team and preview exact arguments
  - Requirements: `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R2.AC1`, `R3.AC3`, `NFR1`, `C3`
  - Design: Architecture (Preflight and startup), Architecture (What the operator and agents run)
  - Notes: Needs 2, 4, and 6. Refactor `internal/agents/team.go` and `kinds.go` to produce a validated launch plan, with Claude settings prepared in memory. Preserve five-column and legacy row parsing, role options, per-CLI filtering, quoting, and prefix expansion. Reject reserved address shapes without rejecting unrelated names starting with `t`. Validate all selected rows before identity or other Core calls. Exercise `up` and `add` previews in a shell and in Core. Include missing executables, settings, and skills. Compare file bytes and modification times. Check no telemetry and no service or terminal startup in either preview. For live preflight, validate the caller, resolve absolute executables, and check the entire batch against one unfiltered list under the lifecycle lock. A conflict in the last row or an unknown live set must cause zero launches or settings writes. Include legacy registrations in the refusal cases.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreStaticPlanAndSkills$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreStaticPlanAndSkills ("
      covers: ["R1.AC3", "C3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreDryRunBoundaries$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreDryRunBoundaries ("
      covers: ["R1.AC4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreBatchPreflight$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreBatchPreflight ("
      covers: ["R1.AC2", "R1.AC5", "R1.AC6", "R2.AC1", "R3.AC3", "NFR1"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 8. Start, bind, and publish one launch at a time
  - Requirements: `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R4.AC2`, `NFR1`, `NFR3`, `C1`, `C3`
  - Design: Architecture (Preflight and startup), Architecture (Launch identity and local state), Architecture (Delivery and screen reads), Failure Modes And Tradeoffs
  - Notes: Needs 5 and 7. Implement the shared live `up` and `add` path in `internal/agents`. Subscribe by launch label before the single run. Persist `reserved` before submission and `bound` before input. Check literal argv, cwd, launch labels, caller-independent lifetime, and the narrow environment. Use a reporting stub. Deliver the first status before the run reply and after it. Exercise no status, early block then idle, exit, error, and launches with and without the role argument. Require the first prompt to follow both binding and readiness. Test just before and at the 180-second bound. On readiness failure, assert exit 1, a safe name and address diagnostic where known, and no input to an approval dialog. Confirm the fallback only on `started: true`. Simulate the launcher exiting and assert that the same worker stays available without any parent note. Publish `ready` before a new or enabled team row. Do not authorize the worker on a failed team write. Race two starts and a conflicting name claim after preflight. Force failures before reservation, after Core creates the terminal, and at bind publication. Inspect the persistent register from another process before the first prompt. Keep the existing members, prevent duplicates, and never start `serve` on a partial failure.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreOrderedLaunchAndBinding$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreOrderedLaunchAndBinding ("
      covers: ["R2.AC2", "R2.AC3", "R2.AC4", "C1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreReadinessAndFallback$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreReadinessAndFallback ("
      covers: ["R2.AC5", "R2.AC6", "R4.AC2", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreUncertainLaunchRecovery$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreUncertainLaunchRecovery ("
      covers: ["R2.AC4", "R2.AC7", "NFR1", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreAddPublication$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreAddPublication ("
      covers: ["R2.AC8", "C3"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 9. List, reconcile, and remove the verified launch
  - Requirements: `R1.AC5`, `R1.AC6`, `R2.AC7`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R6.AC1`, `NFR1`
  - Design: Architecture (Callers and control targets), Architecture (Preflight and startup), Architecture (#views-alerts-and-closing)
  - Notes: Needs 4 and 8. In `internal/agents`, render the ordered terminal table with disabled, unknown, absent, conflicting, and unavailable states. Surface reservations and bound failures, including a clone with no published row. Listing changes nothing. Permit one matching candidate to be bound for cleanup only. An ambiguous candidate stays unresolved. Test missing and malformed teams, short names, a changed name owner, a kept shell, and missing Core. Refuse a working target unless forced. Require confirmed end before `terminal.rm`, verify its address, disable the matching row, then retire the registration. Interrupt the kill reply and the final local write separately. Retry the local retirement without killing a namesake. No action may stop a server.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreRosterAndUnresolvedRows$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreRosterAndUnresolvedRows ("
      covers: ["R6.AC1", "R2.AC7"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreRemoveOwnershipAndForce$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreRemoveOwnershipAndForce ("
      covers: ["R1.AC5", "R1.AC6", "R3.AC4", "R3.AC5", "R3.AC6", "NFR1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreConfirmedRetirement$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreConfirmedRetirement ("
      covers: ["R2.AC7", "R3.AC7"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 10. Deliver board prompts and support direct send and read
  - Requirements: `R3.AC4`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `NFR2`, `NFR3`, `C3`
  - Design: Architecture (Delivery and screen reads), Architecture (What the operator and agents run), Failure Modes And Tradeoffs
  - Notes: Needs 6 to 9. Register `agents send` and `agents read` for the assistant and orchestrator in `internal/cli`. Implement the reviewed help, argument errors, and direct exit codes. Check prefix handling, unsupported slash commands, arbitrary addresses, and mixed options. The read path uses zero history and marks incomplete results. Submit literal pi and Claude controls without `caller` or `force`. Check the allowed `if` values and omit `if` for `done`. Test start, hold during work, and resume after replacement. In `prompt.go`, exercise assignments, answers, approvals, and the self-prompt exceptions. Prove log unlock before submission, the recipient cursor lock, and both orders of prompt versus running wait. Confirm only positive activity. Test refusal, lost reply, false or absent `started`, and a single 10-second budget across all calls. Check the next inbox and wait independently. Preserve the existing cursor-lock and record-write warnings.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreDirectCommandContract$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreDirectCommandContract ("
      covers: ["R3.AC4", "R4.AC4", "R4.AC5", "R4.AC6", "C3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreRecipientCursorOrdering$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreRecipientCursorOrdering ("
      covers: ["R4.AC1", "C3", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreUnconfirmedPrompt$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreUnconfirmedPrompt ("
      covers: ["R4.AC2", "R4.AC3", "NFR2"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 11. Drive wait from one stream without blocking the board
  - Requirements: `R4.AC1`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `NFR2`, `NFR3`, `C3`
  - Design: Architecture (A shared observation model for wait and serve), Verification Plan (Controls and independent checks)
  - Notes: Needs 5, 6, and 10. Replace per-agent get and wait loops in `internal/wait` and the pane list in `internal/cli/wait.go`. Watch the other registered workers selected at entry. Start asynchronously and keep the mark, cursor lock, final re-read, output order, limit, and signal behavior. Test that actor lookup is not a watch and that `inbox` and non-watching roles subscribe zero times. Persist per-launch observations in the actor watch file. Retain valid old question and resume data, not old pane facts. Use controlled time for stalls, no-wait, hold, resume, and fresh spells. Provoke duplicate snapshots, two blocks without a turn increment, error, finish then removal, and a normal turn end. While the stream is silent, busy, or cut, append an event for this actor. Require its delivery within the existing 200 ms clock bound and no hot loop or reconnection.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreWaitOccurrencesAndSpells$", "./internal/wait"]
      expect_output: "--- PASS: TestCoreWaitOccurrencesAndSpells ("
      covers: ["R5.AC2", "R5.AC3", "R5.AC5", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreWaitAndInboxSubscriptions$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreWaitAndInboxSubscriptions ("
      covers: ["R4.AC1", "R5.AC1", "C3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreWaitBoardProgressAndCancellation$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreWaitBoardProgressAndCancellation ("
      covers: ["R5.AC6", "R5.AC7", "NFR2", "NFR3"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 12. Use one projection in status, view, and live sampling
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `NFR2`, `NFR4`
  - Design: Architecture (#views-alerts-and-closing), Architecture (Package boundaries)
  - Notes: Needs 4, 5, and 9. Replace TUI environment gates in `internal/status`, `internal/web`, the CLI status and view handlers, and `internal/telemetry/lifecycle/sample.go`. Permit an immutable watch snapshot as a live sample input. Keep standalone live reads bounded, read-only, and independent of the watcher. For one mixed fixture compare CLI text, the exact 13 top-level format 1 keys, `taken_by_pane`, browser output, and the points recorded by a loopback collector. Assert `blocked` and `error` draw attention without status payload text. For malformed state or replies, a wrong Core, disconnect, and 10-second timeout, retain pending hand-offs and board data with `herdr: false` and `?`. Check the absence of false idle warnings and writes. Verify a sample from a supplied snapshot makes no Core request.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreStatusViewAndSamples$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreStatusViewAndSamples ("
      covers: ["R6.AC1", "R6.AC2", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreUnavailableBoardStillReadable$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreUnavailableBoardStillReadable ("
      covers: ["R6.AC3", "NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreSampleFromSnapshot$", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestCoreSampleFromSnapshot ("
      covers: ["R6.AC2"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 13. Deliver operator notifications locally
  - Requirements: `R6.AC4`, `NFR2`, `C3`
  - Design: Architecture (#views-alerts-and-closing), Architecture (Attribution and privacy)
  - Notes: Needs 1 and 6. Remove the TUI notifier dependency from `internal/notify` and all callers. Route blocking operator questions after the append through the same local delivery path as `notify`, lock alerts, and `serve`. Check the round prefix and question number once, the explicit-only summary, safe literal notifier arguments, time limits, desktop fallback, bell, silent mode, and the log even on delivery failure. A nonblocking or assistant question causes no immediate operator alert. Preserve successful exit after append. Use fake notifiers only. Capture enabled and disabled telemetry and assert the channel. Update old notifier fixtures and test the absence of terminal input.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreLocalNotificationCascade$", "./internal/notify"]
      expect_output: "--- PASS: TestCoreLocalNotificationCascade ("
      covers: ["R6.AC4", "NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreBlockingQuestionAlert$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreBlockingQuestionAlert ("
      covers: ["R6.AC4", "C3"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 14. Follow a changing team in serve and detach after startup
  - Requirements: `R2.AC9`, `R5.AC1`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R6.AC2`, `R6.AC4`, `NFR2`, `NFR3`
  - Design: Architecture (A shared observation model for wait and serve), Architecture (Preflight and startup), Failure Modes And Tradeoffs
  - Notes: Needs 5, 8, 9, 11 to 13. Replace the pane runners and startup retry map in `internal/serve` with the shared reducer. Reconcile the register on the log tick and before stall alerts. Test the two creation orders, including a watcher started before the team, superseded launches, label changes, late facts, and corrupt registration. Retain free-spell, question, merge, and resume semantics on restart. Invalidate stale snapshots for alerts and samples. Fail a member and then a whole connection. Verify no retries for the same launch and continued question and merge alerts, deadlines, and enabled exports. Include the immediate question notification followed by the distinct age alert. Bind the immutable sample source from 12. Launch or reuse `serve --detach` after successful `up` only, with telemetry on and off. Release the directory lock first. Strip caller identity only after the service access check. Preserve Core selection and the 30-second nonfatal launch failure behavior.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreServeRegistrationOrders$", "./internal/serve"]
      expect_output: "--- PASS: TestCoreServeRegistrationOrders ("
      covers: ["R5.AC1", "R5.AC4", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreServeSnapshotReplacement$", "./internal/serve"]
      expect_output: "--- PASS: TestCoreServeSnapshotReplacement ("
      covers: ["R5.AC3", "R5.AC5", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreServeReplacementSpells$", "./internal/serve"]
      expect_output: "--- PASS: TestCoreServeReplacementSpells ("
      covers: ["R5.AC3", "R5.AC4", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreServeIndependentAlertsAndExport$", "./internal/serve"]
      expect_output: "--- PASS: TestCoreServeIndependentAlertsAndExport ("
      covers: ["R5.AC6", "R6.AC2", "R6.AC4", "NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreUpServeHandoff$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreUpServeHandoff ("
      covers: ["R2.AC9"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 15. Guard worktree removal with the same registration check
  - Requirements: `R6.AC5`, `R6.AC6`, `NFR1`, `NFR2`, `NFR3`
  - Design: Architecture (#views-alerts-and-closing), Architecture (Launch identity and local state), Failure Modes And Tradeoffs
  - Notes: Needs 2, 4, 9, and 14. In `internal/closing`, fail closed on unreadable registration. Use one bounded live check for both deletion decisions and Claude cost warnings. Take the lifecycle lock through deletion. Drive `close --remove-merged` against disposable local git repositories after the existing first confirmation run. Race closing and a team edit in both orders. Live, incomplete, legacy, mismatched, or uncertain records protect the worktree. So do lock contention and an expired 20-second check. An empty current set costs no RPC, even with historical entries. Check the positive removal path, branch and lock guards, and a foreign namesake. Closing stops the round watcher without a kill, remove, or server action on Core.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreCloseWorktreeFence$", "./internal/closing"]
      expect_output: "--- PASS: TestCoreCloseWorktreeFence ("
      covers: ["R6.AC5", "NFR1", "NFR2", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreCloseOnlyStopsWatcher$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreCloseOnlyStopsWatcher ("
      covers: ["R6.AC5", "R6.AC6"]
      timeout: 15m
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 16. Keep lifecycle and lock attribution private and local
  - Requirements: `R7.AC1`, `R7.AC6`, `R7.AC7`, `NFR1`, `NFR4`
  - Design: Architecture (Attribution and privacy), Architecture (Launch identity and local state), Failure Modes And Tradeoffs
  - Notes: Needs 8, 9, 13, and 14. Thread the bound address into start, failure, and removal records. Omit an unavailable address. In `internal/lock` and `internal/spool`, resolve the caller from the launch marker and address without Core, keep the existing journal order, and retain the first contended holder before it can change. Assert that foreign roots and incomplete identities never acquire local attribution. Exercise real scratch lock paths without using the machine lock folder. Run disabled actions with no telemetry files or export requests. Seed separate markers in synthetic screen, draft, environment, stderr, and RPC errors. Check spooled and loopback diagnostic output under both capture settings, including the failure paths. Keep the existing opt-in tool content policy separate.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreLockAttributionAtContention$", "./internal/lock"]
      expect_output: "--- PASS: TestCoreLockAttributionAtContention ("
      covers: ["R7.AC1", "R7.AC6", "NFR1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreLifecycleSpoolAndDisabledRound$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreLifecycleSpoolAndDisabledRound ("
      covers: ["R7.AC1", "R7.AC6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreDiagnosticPrivacy$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreDiagnosticPrivacy ("
      covers: ["R7.AC7", "NFR4"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 17. Link dispatches by launch and preserve offline reports
  - Requirements: `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `NFR1`
  - Design: Architecture (Attribution and privacy), Verification Plan (Controls and independent checks)
  - Notes: Needs 2, 10, and 16. In `internal/telemetry/sessions`, read local current and retired launch intervals once per pass. Keep the historical TUI-only lookup. Classify real executable positions with the existing precedence. Parse the supported send forms, literal addresses, prefixes, and options without interpreting arbitrary shell text. Preserve pending-call and dispatch tuple shapes across export passes. Resolve the launch at call completion and compare it with the receiving session, prompt time, and existing digest tie-break. Include queued Claude prompts and pi sessions. Reject ambiguous reuse, out-of-window prompts, remote targets, controls, reads, failed calls, quoted mentions, and compactions. Compare specific span links and attributes against hand-built fixtures and run all three reports with both runtimes absent. Assert no writes or connections and no changes to legacy totals.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreCommandKindAndDispatchParsing$", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestCoreCommandKindAndDispatchParsing ("
      covers: ["R7.AC2", "R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreLateExportAndReusedName$", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestCoreLateExportAndReusedName ("
      covers: ["R7.AC1", "R7.AC3", "NFR1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreHistoricalAndCurrentReports$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreHistoricalAndCurrentReports ("
      covers: ["R7.AC2", "R7.AC3", "R7.AC4"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 18. Complete the test migration, then switch the compiled CLI to Core
  - Requirements: `R1.AC2`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC8`, `R2.AC9`, `R3.AC1`, `R4.AC1`, `R5.AC6`, `R5.AC7`, `R6.AC6`, `R7.AC5`, `R7.AC6`, `NFR3`, `C1`, `C2`, `C3`
  - Design: Architecture (Package boundaries), Architecture (Preflight and startup), Verification Plan (Test isolation and previous proof contracts)
  - Notes: Needs 1 to 17 and all applicable earlier proof reviews. First finish the process fixtures, `tests/formats.test.sh`, and `verify-factory` drives, `exec --as`, `doctor`, and cleanup against the register. Prove that a missing fake never selects the host client. Then select the checked Core client by default in `internal/cli` and all package defaults. Remove obsolete TUI calls, pane geometry, old waits, and old live fakes, not historical report data. Check production dependencies and all help surfaces. Compare the unchanged 0.6.0 help reference with a narrow, explicit wording delta. Do not rewrite the baseline. Build the real CLI in scratch. Run the same workflow from a shell and from a simulated ordinary terminal with misleading TUI variables. Exercise a launcher exit, second-process inspection before the first input, both telemetry modes, a watcher already running, and failed detached startup. Verify selection, cleared caller identity, lock ownership, PID count, output order, a failed clone, and absence of telemetry effects in disabled mode. Close one round with live workers and check their records before cleanup. Extend the helper regression script with an assertion-backed success line for both built-in sessions, one hand-off, a failed stream, and cleanup after failure.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreCompiledTeamLifecycle$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreCompiledTeamLifecycle ("
      covers: ["R1.AC2", "R2.AC2", "R2.AC3", "R2.AC4", "R2.AC8", "R2.AC9", "R6.AC6", "R7.AC5", "R7.AC6", "C1", "C2"]
      timeout: 20m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreHelpAndRuntimeBoundary$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreHelpAndRuntimeBoundary ("
      covers: ["R1.AC2", "R7.AC5", "C2", "C3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommandRegistration_060Contract$", "./internal/cli"]
      expect_output: "--- PASS: TestCommandRegistration_060Contract ("
    - command: ["bash", "tests/verify-factory.test.sh"]
      expect_output: "ok    Core sessions use only scratch terminals and leave no children"
      covers: ["R1.AC2", "R3.AC1", "R4.AC1", "R5.AC6", "R5.AC7", "R7.AC5", "NFR3"]
      timeout: 20m
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 19. Update and exercise the Core-only workflow
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC4`, `R1.AC6`, `R3.AC4`, `R4.AC1`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R6.AC4`, `C3`
  - Design: Architecture (What the operator and agents run), Architecture (#views-alerts-and-closing), Verification Plan (Test isolation and previous proof contracts)
  - Notes: Needs 18. Update `README.md`, `SKILL.md`, `references/`, the plan, roles, team and environment templates, setup output, contributing and issue guidance, the verification skill and its feature recipes, and the unreleased change note. Keep operator consent, default per-role skills, existing product-update review, offline reports, and the historical record. Replace operational tab instructions, integration installation, and unverified direct sends. Explain the shell preview, possible Core wakeup, OSC 7501, address verification, human attachment, safe failed-start recovery, and the separate age alert. No duplicate manual alert for a blocking operator question. Generate a new product and both a product round and a template-only round. Check their actual instructions and drive the examples against the fake, including start, all four controls, read, hold, resume, remove, and the legacy refusal. Extend `tests/formats.test.sh` to assert actual role commands, the single prompt on assignment, and refusal of a foreign control target before it prints the expected success line. Keep review and role line limits intact.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCorePublishedWorkflow$", "./internal/cli"]
      expect_output: "--- PASS: TestCorePublishedWorkflow ("
      covers: ["R1.AC1", "R1.AC2", "R1.AC4", "R1.AC6", "R4.AC4", "R4.AC5", "R4.AC6", "R6.AC4", "C3"]
      timeout: 15m
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    Core role examples address only registered workers"
      covers: ["R1.AC1", "R3.AC4", "R4.AC1", "C3"]
      timeout: 15m
    - command: ["bash", "tests/lint.sh"]
      expect_output: ", 0 failed"
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 20. Prove shutdown under load and detect broken observation rules
  - Requirements: `R2.AC4`, `R2.AC9`, `R5.AC1`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R7.AC5`, `NFR2`, `NFR3`
  - Design: Verification Plan (Controls and independent checks), Verification Plan (Test isolation and previous proof contracts), Failure Modes And Tradeoffs
  - Notes: Needs 11, 14, and 18. Exercise the compiled `wait` and `serve` with recorded connector PIDs and explicit barriers during handshake, an unread reply, a blocked reader hand-off, and an idle stream. Trigger normal end, limit, SIGINT, and SIGTERM. Provoke child exit before and after cancellation. Check wait exit codes, service shutdown, released marks and locks, surviving terminal records, and no stray processes. Exercise new member publication in both orders during live `up` and `add`. Add `tests/core-sensitivity.sh` as a checkpoint, not a fixture generator. Run three independent negative controls in disposable copies. For each, first require the exact named test pass, then replace exactly one code site and require that same test to fail at its designated assertion. Remove early creation retention, accept a stale post-snapshot event, and inherit a retired launch's spell, respectively. Require `TestCoreServeRegistrationOrders`, `TestCoreServeSnapshotReplacement`, and `TestCoreServeReplacementSpells` from task 14 to detect those three mutations in order. Reject missing matches, compile failures, skips, and unrelated failures. Remove the copies on exit. Print the marker only after all three checks.
  - Verification:
    - command: ["go", "test", "-race", "-count=5", "-v", "-run", "^TestCoreProcessShutdownOrders$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreProcessShutdownOrders ("
      covers: ["R5.AC6", "R5.AC7", "R7.AC5", "NFR2", "NFR3"]
      timeout: 25m
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreLiveMembershipOrders$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreLiveMembershipOrders ("
      covers: ["R2.AC4", "R2.AC9", "R5.AC1", "R5.AC4", "R5.AC7", "NFR3"]
      timeout: 15m
    - command: ["bash", "tests/core-sensitivity.sh"]
      expect_output: "Core sensitivity: 3/3 mutations detected"
      covers: ["R5.AC3", "R5.AC4", "R5.AC5", "NFR3"]
      timeout: 20m
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

- [x] 21. Check the integrated tree and both shell environments
  - Requirements: `R5.AC7`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `NFR3`, `C2`
  - Design: Verification Plan (Test isolation and previous proof contracts), Requirement Coverage
  - Notes: Needs 19 and 20. Add a compiled-CLI negative control for commands that must stay offline. Run help, kinds, init, lock, reports, and export-only paths with a tripwire Core executable and simulated stale caller identity. Check their ordinary results and zero connector calls. Run formatting, vet, the standard library and dependency checks, and the full race suite. Require named passes in the captured output, including the process safety tests. Run the shell suite on the default path and on the exact restricted path. Each full suite has the CI budget of 60 minutes. No fallback path, downloaded tools, or waived proof. Inspect CI on Linux and macOS separately before claiming both platforms. Do not mark this task complete if a required environment is unavailable.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreOfflineCommandIsolation$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreOfflineCommandIsolation ("
      covers: ["R7.AC4", "R7.AC5", "R7.AC6", "C2"]
    - command: ["sh", "-c", "set -eu; out=$(gofmt -l .); [ -z \"$out\" ] || { printf '%s\\n' \"$out\"; exit 1; }; go vet ./...; deps=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./cmd/factory); printf '%s\\n' \"$deps\" | awk 'NF && $0 !~ /^github[.]com\\/andrearaponi\\/walden-agentic-factory(\\/|$)/ {bad=1} /\\/internal\\/herdr$/ {seen=1} /\\/herdrtest(\\/|$)/ {bad=1} END {exit (bad || !seen)}'; grep -qx 'go 1.22' go.mod; awk '$1==\"require\" {exit 1}' go.mod; echo 'Core integration: format, vet and dependencies clean'"]
      expect_output: "Core integration: format, vet and dependencies clean"
      covers: ["C2"]
      timeout: 15m
    - command: ["sh", "-c", "set -eu; d=$(mktemp -d); trap 'rm -rf \"$d\"' EXIT; go test -race -v -count=1 ./... >\"$d/results\" 2>&1 || { tail -n 160 \"$d/results\"; exit 1; }; for name in TestCoreCompiledTeamLifecycle TestCoreProcessShutdownOrders TestCoreOfflineCommandIsolation; do grep -Fq -- \"--- PASS: $name (\" \"$d/results\" || { echo \"missing pass for $name\"; exit 1; }; done; echo 'Core integration: race suite and process checks passed'"]
      expect_output: "Core integration: race suite and process checks passed"
      covers: ["R5.AC7", "R7.AC5", "NFR3"]
      timeout: 60m
    - command: ["tests/run.sh"]
      expect_output: "tests: all green"
      covers: ["R7.AC5", "NFR3"]
      timeout: 60m
    - command: ["env", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "sh", "-c", "for t in bash python3 git go; do command -v \"$t\" >/dev/null || { echo \"restricted PATH lacks $t\" >&2; exit 1; }; done; exec tests/run.sh"]
      expect_output: "tests: all green"
      covers: ["R7.AC5", "NFR3"]
      timeout: 60m
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"
