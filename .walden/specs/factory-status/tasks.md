---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-19T18:04:14Z
last_modified: 2026-12-19T18:04:14Z
approved_fingerprint: sha256:70f222435d884d3758362dd2048ab265136e4d69403f8dc13fe8c122daa6dce6
source_design_approved_at: 2026-12-14T17:42:55Z
source_design_fingerprint: sha256:edbb17a0a63393795f4d5bf4fb80059c45bdba183c468865821e3778c16deacc
---

# Implementation Plan

## Core regression checks

For Core rounds, the [migration requirements](../factory-herdr-core/requirements.md) and [implementation plan](../factory-herdr-core/tasks.md) replace the original TUI instructions for the transferred behavior. The original implementation notes below describe the earlier delivery. Keep the other regression checks.

Task 1 keeps the git head assertion and checks the Core client and its local projection. Task 3 replaces the five TUI status scenarios with a comparison of the terminal table, format 1 data, browser view, live samples, and unavailable-board behavior. Keep read-only and time limits. Task 8 still checks signals and test timing across the full runtime boundary.

The transferred statements are `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`. The new selectors check their successors. They do not claim proof of superseded behavior in this file. Check coverage with `walden trace factory-status`. The Core selectors require their corresponding migration tasks before re-verification.

## Original plan and current verification steps

Every new Go test file uses `// clock-bound` as the sole marker on any fail-safe deadline literal matching `time.(Second|Minute|Hour)`. All new CLI tests of Tasks 7 and 8 live in `internal/cli/status_test.go` and `internal/cli/view_test.go`; `TestStatus_CLI_WiringAndRefusals` verifies `--for`, `FACTORY_LOW_DISK_GB`, `HERDR_ENV`, and exit-1/empty-stdout refusals (`R1.AC4`, `R1.AC6`), and `TestView_CLI_EnvAndDefaultReader` verifies `FACTORY_VIEW_KEEP`/`FACTORY_VIEW_SECONDS`, exit-1 refusals on invalid `FACTORY_VIEW_*` and `FACTORY_*` limits, and default `web.Config.Read` forwarding (`Env.Herdr`, `HERDR_ENV`, `Now`, `After`, `Zone`, `ParseEnvLimits`). No task proof runs `tests/run.sh` (the whole suite runs once at integration).

**Revision `pending-handoffs` (Tasks 10–13) proof costs and sequencing:** Tasks 10 and 11 run fast inner-loop Go unit tests (< 1 s each, controlled time via `Options.Now`/`Options.Zone`, zero sleeps, `// clock-bound` on every non-waited `time.(Second|Minute|Hour)` literal). Task 12 runs the built-binary end-to-end proof `TestStatus_R4_AC12_PendingAssistant_EndToEnd` (~3–5 s, `timeout: 5m`), compatibility checks, and `tests/lint.sh`. Task 13 verifies proof sensitivity in a disposable temporary copy (~2–4 s, `timeout: 5m`) before the first code review. Shared package `internal/serve`: H edits only `internal/serve/watch.go` and `internal/serve/watch_test.go` (leaving `internal/serve/run.go` to item S; H merges first). `internal/cli/status.go` stays untouched so `0.6.0` CLI help parity (`TestCommandRegistration_060Contract`) holds byte-for-byte.

- [x] 1. Preserve `Agent.Status` in `internal/herdr` and add `git.HeadCommit` in `internal/git`
  - Requirements: `R2.AC1`, `R6.AC4`, `C1`
  - Design: Architecture ("Package layout and boundaries", "CLI integration (`internal/cli`)"), Options Considered (1)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreWireGenerationOne$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreWireGenerationOne ("
      covers: ["C1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreLocalTerminalProjection$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreLocalTerminalProjection ("
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_GitHeadCommit$", "./internal/git"]
      expect_output: "--- PASS: TestStatus_GitHeadCommit"
- [x] 2. Implement shared read-only factory reader package `internal/round`
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC8`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `NFR3`, `C3`
  - Design: Architecture ("Shared reader API (`internal/round`)"), Options Considered (2), Simplicity And Elegance Review
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestRound_OpenAndReadLog$", "./internal/round"]
      expect_output: "--- PASS: TestRound_OpenAndReadLog"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestRound_SettingsAndLockDir$", "./internal/round"]
      expect_output: "--- PASS: TestRound_SettingsAndLockDir"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestRound_HelpersAndLocks$", "./internal/round"]
      expect_output: "--- PASS: TestRound_HelpersAndLocks"
- [x] 3. Implement `internal/status` core reader, Herdr state, format 1 JSON, and locks and disk checks
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC8`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R4.AC7`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `NFR3`, `NFR4`, `C2`
  - Design: Architecture ("Status computation, checks, and formatting (`internal/status`)")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC1_FoldFromLog$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R1_AC1_FoldFromLog"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC2_MissingOrEmptyLog$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R1_AC2_MissingOrEmptyLog"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC3_RoundFallback$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R1_AC3_RoundFallback"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC4_MissingTeam$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R1_AC4_MissingTeam"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC5_CorruptAndCutLog$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R1_AC5_CorruptAndCutLog"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC6_UnreadableLog$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R1_AC6_UnreadableLog"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC8_ReadOnlyNoLock$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R1_AC8_ReadOnlyNoLock"
      covers: ["R1.AC8"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreStatusViewAndSamples$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreStatusViewAndSamples ("
      covers: ["NFR3", "C2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreUnavailableBoardStillReadable$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreUnavailableBoardStillReadable ("
      covers: ["NFR3", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreSampleFromSnapshot$", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestCoreSampleFromSnapshot ("
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R3_AC1_JSONFormat1Keys$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R3_AC1_JSONFormat1Keys"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R3_AC2_JSONItems$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R3_AC2_JSONItems"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R3_AC3_JSONWaiting$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R3_AC3_JSONWaiting"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R3_AC4_PausedSinceHeld$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R3_AC4_PausedSinceHeld"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R3_AC5_JSONLastEvents$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R3_AC5_JSONLastEvents"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R3_AC6_EmptyArraysNotNull$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R3_AC6_EmptyArraysNotNull"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R3_AC7_AtAndDiskFreeGB$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R3_AC7_AtAndDiskFreeGB"
      covers: ["R3.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R3_AC8_PausedSinceNull$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R3_AC8_PausedSinceNull"
      covers: ["R3.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC7_JSONNoTelemetryKey$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC7_JSONNoTelemetryKey"
      covers: ["R4.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R5_AC1_LockDirPrecedence$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R5_AC1_LockDirPrecedence"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R5_AC2_HeldLocks$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R5_AC2_HeldLocks"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R5_AC3_DirtyLocks$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R5_AC3_DirtyLocks"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R5_AC4_MovedUnderLock$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R5_AC4_MovedUnderLock"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R5_AC5_StaleLock$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R5_AC5_StaleLock"
      covers: ["R5.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R5_AC6_LowDisk$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R5_AC6_LowDisk"
      covers: ["R5.AC6"]
- [x] 4. Implement `internal/status` text output, `--for` filtering, read-only telemetry lag, and item and round Attention checks
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `NFR3`
  - Design: Architecture ("Reading pipeline inside `status.Read`"), Failure Modes And Tradeoffs
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC1_TextParityWithJSON$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC1_TextParityWithJSON"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC2_AudienceFilter$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC2_AudienceFilter"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC4_TelemetryLagLine$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC4_TelemetryLagLine"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC5_TelemetryDisabled$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC5_TelemetryDisabled"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC6_TelemetryMalformedReadOnly$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC6_TelemetryMalformedReadOnly"
      covers: ["R4.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R6_AC1_MovedAfterReview$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R6_AC1_MovedAfterReview"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R6_AC2_NoPostReviewMismatch$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R6_AC2_NoPostReviewMismatch"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R6_AC3_FailingReviewStreak$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R6_AC3_FailingReviewStreak"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R6_AC4_QuietCommit$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R6_AC4_QuietCommit"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R6_AC5_PausedSuppressesQuietAndStall$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R6_AC5_PausedSuppressesQuietAndStall"
      covers: ["R6.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R6_AC6_StalledFactory$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R6_AC6_StalledFactory"
      covers: ["R6.AC6"]
- [x] 5. Implement `internal/status` bounded `checks/*.status.sh` runner
  - Requirements: `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `R7.AC8`, `R7.AC9`, `NFR4`
  - Design: Architecture ("Safe execution of `checks/*.status.sh`"), Failure Modes And Tradeoffs
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R7_AC1_CheckOrderAndEnv$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R7_AC1_CheckOrderAndEnv"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R7_AC2_CheckSanitizeAndCap$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R7_AC2_CheckSanitizeAndCap"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R7_AC3_CheckTimeoutAndByteLimit$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R7_AC3_CheckTimeoutAndByteLimit"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R7_AC4_CheckNonZeroExit$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R7_AC4_CheckNonZeroExit"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R7_AC5_CheckLeakedBackgroundChild$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R7_AC5_CheckLeakedBackgroundChild"
      covers: ["R7.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R7_AC6_CheckNonFile$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R7_AC6_CheckNonFile"
      covers: ["R7.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R7_AC8_CheckZeroIgnoresStderr$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R7_AC8_CheckZeroIgnoresStderr"
      covers: ["R7.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R7_AC9_CheckSkipsHiddenAndDelivery$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R7_AC9_CheckSkipsHiddenAndDelivery"
      covers: ["R7.AC9"]
- [x] 6. Implement `internal/web` browser view server, caching, HTTP security, and HTML/JSON rendering
  - Requirements: `R8.AC7`, `R8.AC8`, `R8.AC10`, `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `R9.AC6`, `R9.AC7`, `R10.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC4`, `R10.AC5`, `NFR3`, `NFR4`, `NFR5`, `C5`
  - Design: Architecture ("Browser view server (`internal/web`)"), Options Considered (3, 4)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R8_AC7_CacheReuse$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R8_AC7_CacheReuse"
      covers: ["R8.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R8_AC8_BrokenAndTimeoutFolder$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R8_AC8_BrokenAndTimeoutFolder"
      covers: ["R8.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R8_AC10_CacheExpiryAndDisabled$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R8_AC10_CacheExpiryAndDisabled"
      covers: ["R8.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R9_AC1_HostHeaderGuard$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R9_AC1_HostHeaderGuard"
      covers: ["R9.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R9_AC2_MethodGuard$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R9_AC2_MethodGuard"
      covers: ["R9.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R9_AC3_HeadZeroBodyBytes$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R9_AC3_HeadZeroBodyBytes"
      covers: ["R9.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R9_AC4_ClosedRoutes$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R9_AC4_ClosedRoutes"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R9_AC5_SecurityHeadersAndCSP$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R9_AC5_SecurityHeadersAndCSP"
      covers: ["R9.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R9_AC6_HTMLEscaping$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R9_AC6_HTMLEscaping"
      covers: ["R9.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R9_AC7_ReadOnlyServing$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R9_AC7_ReadOnlyServing"
      covers: ["R9.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R10_AC1_StatusJSONArray$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R10_AC1_StatusJSONArray"
      covers: ["R10.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R10_AC2_PageShellAndTitle$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R10_AC2_PageShellAndTitle"
      covers: ["R10.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R10_AC3_PanelStatesAndSections$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R10_AC3_PanelStatesAndSections"
      covers: ["R10.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R10_AC4_AgeFormatter$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R10_AC4_AgeFormatter"
      covers: ["R10.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWeb_R10_AC5_ItemSortingAndDetails$", "./internal/web"]
      expect_output: "--- PASS: TestWeb_R10_AC5_ItemSortingAndDetails"
      covers: ["R10.AC5"]
- [x] 7. Wire `factory status` and `factory view` into `internal/cli` and update `factory help`
  - Requirements: `R1.AC4`, `R1.AC6`, `R1.AC7`, `R4.AC2`, `R4.AC3`, `R5.AC6`, `R5.AC7`, `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R8.AC6`, `R8.AC7`, `R8.AC8`, `R8.AC9`, `R8.AC10`, `R11.AC1`, `R11.AC2`, `C1`, `C4`
  - Design: Architecture ("CLI integration (`internal/cli`)", "Shared files and merge order")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC7_FactoryFlag$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_R1_AC7_FactoryFlag"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_CLI_WiringAndRefusals$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_CLI_WiringAndRefusals"
      covers: ["R1.AC4", "R1.AC6", "R4.AC2", "R5.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC3_InvalidForFlag$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_R4_AC3_InvalidForFlag"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R5_AC7_InvalidEnvLimits$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_R5_AC7_InvalidEnvLimits"
      covers: ["R5.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestView_R8_AC1_DedupeAndListen$", "./internal/cli"]
      expect_output: "--- PASS: TestView_R8_AC1_DedupeAndListen"
      covers: ["R8.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestView_R8_AC2_InvalidArguments$", "./internal/cli"]
      expect_output: "--- PASS: TestView_R8_AC2_InvalidArguments"
      covers: ["R8.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestView_R8_AC3_EveryClamp$", "./internal/cli"]
      expect_output: "--- PASS: TestView_R8_AC3_EveryClamp"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestView_R8_AC4_PortInUse$", "./internal/cli"]
      expect_output: "--- PASS: TestView_R8_AC4_PortInUse"
      covers: ["R8.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestView_R8_AC6_OpenFlag$", "./internal/cli"]
      expect_output: "--- PASS: TestView_R8_AC6_OpenFlag"
      covers: ["R8.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestView_R8_AC9_NoOpenFlag$", "./internal/cli"]
      expect_output: "--- PASS: TestView_R8_AC9_NoOpenFlag"
      covers: ["R8.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestView_CLI_EnvAndDefaultReader$", "./internal/cli"]
      expect_output: "--- PASS: TestView_CLI_EnvAndDefaultReader"
      covers: ["R8.AC7", "R8.AC8", "R8.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R11_AC1_HelpFlags$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_R11_AC1_HelpFlags"
      covers: ["R11.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestStatus_R11_AC2_HelpAndAccess|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun)$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_R11_AC2_HelpAndAccess"
      covers: ["R11.AC2"]
- [x] 8. Prove signal handling and end-to-end binary behavior, and verify Go tree hygiene
  - Requirements: `R7.AC7`, `R8.AC5`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C1`, `C4`, `C5`
  - Design: Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R7_AC7_SignalKillsCheckGroup$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_R7_AC7_SignalKillsCheckGroup"
      covers: ["R7.AC7"]
      timeout: 5m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestView_R8_AC5_SignalShutdown$", "./internal/cli"]
      expect_output: "--- PASS: TestView_R8_AC5_SignalShutdown"
      covers: ["R8.AC5"]
      timeout: 5m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_EndToEnd_Binary"
      timeout: 5m
    - command: ["sh", "-c", "for d in internal/round internal/status internal/web; do [ -d \"$d\" ] || { echo \"missing $d\"; exit 1; }; done; out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && echo 'gofmt and go vet: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "gofmt and go vet: clean"
    - command: ["sh", "-c", "! grep -qE '^[[:space:]]*require([[:space:]]|$)' go.mod || { echo 'go.mod has require'; exit 1; }; out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; for pkg in internal/round internal/status internal/web; do printf '%s\\n' \"$out\" | grep -qx \"github.com/andrearaponi/walden-agentic-factory/$pkg\" || { echo \"factory does not build $pkg\"; exit 1; }; done; echo 'factory: standard library only'"]
      expect_output: "factory: standard library only"
    - command: ["sh", "-c", "files='internal/round internal/status internal/web internal/git/git_test.go internal/herdr internal/cli/status_test.go internal/cli/view_test.go'; for f in $files; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"
    - command: ["sh", "-c", "all='internal/round internal/status internal/web internal/cli/status.go internal/cli/view.go internal/cli/status_test.go internal/cli/view_test.go'; for f in $all; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; hits=$(grep -rnE 'status[.]py|view[.]py' --include='*.go' internal/round internal/status internal/web internal/cli/status.go internal/cli/view.go); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '_test\\.go:' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; binhits=$(grep -rnE 'bin/(status|view)[.]py' --include='*.go' $all); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$binhits\" ]; then printf '%s\\n' \"$binhits\"; exit 1; fi; files=$(git ls-files) || exit 1; if printf '%s\\n' \"$files\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; echo 'hygiene: clean'"]
      expect_output: "hygiene: clean"
    - command: ["sh", "-c", "for d in internal/round internal/status internal/web; do [ -d \"$d\" ] || { echo \"missing $d\"; exit 1; }; done; bash tests/lint.sh"]
      expect_output: "0 failed"
- [x] 9. Report `serve:` status read-only in `factory status` text output while keeping format 1 `--json` unchanged (revision `agents-up-serve`)
  - Requirements: `R4.AC7`, `R4.AC8`, `NFR1`, `NFR3`, `C2`, `C5`
  - Design: Architecture (revision `agents-up-serve`), Testability Matrix (`R4.AC7`, `R4.AC8`)
  - Notes: Create `internal/status/serve.go` defining `readServeLine(factoryDir string) string` (never importing `internal/serve` so no Go import cycle forms with `internal/serve/run.go`): open `filepath.Join(factoryDir, "state", "serve.lock")` strictly `syscall.O_RDONLY` (never creating `state/` or `state/serve.lock`), return `"serve: not running"` on `ENOENT`/`ENOTDIR`, retry `syscall.EINTR` on `syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)`, return `"serve: not running"` after unlocking on `nil`, return `"serve: running (pid <pid|unknown>)"` on `EWOULDBLOCK`/`EAGAIN` (parsing `state/serve.pid` as a strictly positive decimal integer `> 0`, else `"unknown"`), and return `"serve: state cannot be read"` on any other open/flock error. Update `internal/status/status.go`: add `Serve string` field to `Result` (leaving format 1 `Data` byte-identical with its 13 JSON keys), and populate `res.Serve = readServeLine(f.Dir)` whenever `opts.WithTelemetry` is true (whether telemetry is enabled or disabled). Update `internal/status/format.go`: print `res.Serve` only when `res.Serve != ""`, right after `== Last events` and before `res.Telemetry` / `== Attention`. Add tests:
    - `TestStatus_R4_AC8_ServeLineReadOnlyBothTelemetryModes` in `internal/status/attention_test.go`: tests both telemetry disabled and telemetry enabled across missing `state/`, unlocked `state/serve.lock`, held `state/serve.lock` + valid `state/serve.pid`, held `state/serve.lock` + missing/malformed (`""`, `"0"`, `"abc"`) `state/serve.pid`, unreadable `state/serve.lock` (`chmod 000`), and `WithTelemetry: false` (no `serve:` line and no blank line), asserting exact output and identical recursive folder snapshot before/after.
    - `TestStatus_R4_AC7_JSONFormat1UnchangedWithServe` in `internal/cli/status_test.go`: runs `factory status --json` with telemetry enabled/disabled and with `state/serve.lock` held/unlocked, asserting exact 13 sorted top-level keys, `format == 1`, and zero `serve` or `telemetry` keys.
    - Mark every `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC8_ServeLineReadOnlyBothTelemetryModes$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC8_ServeLineReadOnlyBothTelemetryModes"
      covers: ["R4.AC8", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC7_JSONFormat1UnchangedWithServe$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_R4_AC7_JSONFormat1UnchangedWithServe"
      covers: ["R4.AC7", "C2"]
    - command: ["sh", "-c", "test -f internal/status/serve.go || exit 1; ! go list -f '{{range .Imports}}{{.}}{{\"\\n\"}}{{end}}' ./internal/status | grep -q 'internal/serve' || exit 1; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' internal/status/attention_test.go internal/cli/status_test.go); rc=$?; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; test -z \"$(gofmt -l internal/status internal/cli/status_test.go)\" && go vet ./internal/status ./internal/cli && echo 'factory-status agents-up-serve proofs: pass'"]
      expect_output: "factory-status agents-up-serve proofs: pass"
      covers: ["NFR1", "C5"]
- [x] 10. Extract shared pure `OpenMerge`/`OpenMerges` to `internal/round`, add `round.LastResumeTime`, and delegate `internal/serve/watch.go#OpenMerges` (revision `pending-handoffs`)
  - Requirements: `R4.AC9`, `R4.AC10`, `R4.AC14`, `NFR1`, `NFR3`, `C6`
  - Design: Architecture (Revision `pending-handoffs`, item 1; Shared files and merge order), Options Considered (5)
  - Notes: Create `internal/round/merges.go` exporting `OpenMerge{Item, Repo string; FirstRequestSeq int64; At time.Time; Commit, Against string}` and `OpenMerges(events []board.Event, state *board.State) []OpenMerge`. Never gate on `round.IsOpen(item.Phase)` (merge-requested items have phase `ready` and partially merged multi-repo items have phase `integrated`); skip `item == nil || item.Dropped`; compute per-item `cutoff` from item-scoped `item.assigned` (`e.Item != nil`, ignoring round-step assignments where `e.Item == nil`); walk `item.Merges` skipping `m.Seq <= cutoff`, deleting `m.Repo` on `if m.Done {`, inserting first open request (`FirstRequestSeq`, `At` via `ParseTime`, `Commit`, `Against`), and updating only `Commit` and `Against` on subsequent `merge.requested` refreshes; sort each item's open merges by `FirstRequestSeq` ascending then `Repo` ascending while preserving `state.Items` order. Add `LastResumeTime(events []board.Event, state *board.State) (time.Time, bool)` in `internal/round/helpers.go` returning the last `round.resume` timestamp only when `state != nil && state.Status == "open"`. In `internal/serve/watch.go`, keep `serve.OpenMerge`, `MergeKey`, `OpenMerge.Key()`, `serve.OpenMerges`, and `WatchState.Due` signatures unchanged and delegate `serve.OpenMerges` to `round.OpenMerges` (leaving `internal/serve/run.go` and `internal/board/*` untouched). Add `TestRound_OpenMergesAndLastResumeTime` in `internal/round/round_test.go` and `TestStatus_C6_ServeOpenMergesDelegation` in `internal/serve/watch_test.go` verifying refresh, multi-repo `merge.done`, item vs round-step `item.assigned`, re-request after completion or reassignment, `item.dropped`, ordering, `LastResumeTime` across hold/resume/multi-resume, and parity with `serve.OpenMerges`. Mark every non-waited `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRound_OpenMergesAndLastResumeTime$", "./internal/round"]
      expect_output: "--- PASS: TestRound_OpenMergesAndLastResumeTime"
      covers: ["R4.AC9", "R4.AC10", "R4.AC14", "C6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "./internal/serve", "./internal/board"]
      expect_output: "--- PASS: TestStatus_C6_ServeOpenMergesDelegation"
      covers: ["R4.AC10", "C6"]
    - command: ["sh", "-c", "set -eu; test -f internal/round/merges.go || { echo 'missing internal/round/merges.go'; exit 1; }; grep -Eq '^[[:space:]]*[^/*[:space:]].*round\\.OpenMerges\\(' internal/serve/watch.go || { echo 'watch.go does not delegate to round.OpenMerges'; exit 1; }; bimp=$(go list -f '{{range .Imports}}{{.}}{{\"\\n\"}}{{end}}' ./internal/board); if printf '%s\\n' \"$bimp\" | grep -qx 'time'; then echo 'internal/board imports time'; exit 1; fi; simp=$(go list -f '{{range .Imports}}{{.}}{{\"\\n\"}}{{end}}' ./internal/status); if printf '%s\\n' \"$simp\" | grep -q 'internal/serve'; then echo 'internal/status imports internal/serve'; exit 1; fi; echo 'C6 shared projection boundary: ok'"]
      expect_output: "C6 shared projection boundary: ok"
      covers: ["C6", "NFR1"]
- [x] 11. Implement `== Pending for assistant` model and 80-column text renderer in `internal/status` (revision `pending-handoffs`)
  - Requirements: `R4.AC9`, `R4.AC10`, `R4.AC11`, `R4.AC13`, `R4.AC14`, `R4.AC15`, `R4.AC16`, `R4.AC17`, `NFR1`, `NFR2`, `NFR3`
  - Design: Architecture (Revision `pending-handoffs`, item 2), Options Considered (6), Testability Matrix (`R4.AC9`–`R4.AC11`, `R4.AC13`–`R4.AC17`)
  - Notes: Create `internal/status/pending.go` implementing `PendingAssistant`, `PendingMerge`, `PendingQuestion`, `buildPendingAssistant`, `isRoundClosed` (`state.Status == "closed"` or read-only `os.Stat` regular file `state/closed`, taking precedence over `state.Status == "held"`), `waitingMinutes` (`max(0, floor((now - since) / 1 minute))`), and `formatPendingAssistant` (heading `"== Pending for assistant"`, closed line `"  round closed: no action needed"`, held line `"  round paused: no action needed while held"`, empty open line `"  none"`, 80-rune ceiling via `utf8.RuneCountInString`, splitting `  merge <cutRunes(item, 72)>` and `    repo <cutRunes(repo, 71)>` before cutting an overlong single name with `…`, keeping `#seq`, local timestamp, waiting age, post-resume age, both 7-character commits, and question number untruncated, and never repeating question bodies). Add `Pending *PendingAssistant` to `Result` in `internal/status/status.go` populated only when `opts.Audience == "assistant"` (leaving `Data` and its 13 JSON keys untouched), and render `formatPendingAssistant(w, res.Pending)` in `internal/status/format.go` right after `== Waiting on the operator` when `res.Pending != nil`. Add unit tests in `internal/status/pending_test.go` using injected `Options.Now`/`Options.Zone`:
    - `TestStatus_R4_AC9_PendingMergesAndRefresh`: non-dropped `ready` item with `app` (requested earlier, refreshed with newer `commit` and `against`) and `api` (requested at `now` -> immediate `0 min`), plus a second item verifying ordering (item order, then first `#seq` asc putting `app` before `api`, then repo asc) and placement right after `== Waiting on the operator`.
    - `TestStatus_R4_AC10_PendingMergeEndAndCancel`: `merge.done` on `app` removes `app` while keeping `api` even though `item.Phase` moves to `integrated`; item `item.assigned` cancels old occurrence and next `merge.requested` shows new `#seq`/time; round-step `item.assigned` (`item: nil`) preserves item merges; `item.dropped` removes all merges for that item.
    - `TestStatus_R4_AC11_PendingBlockingAssistantQuestions`: earlier item-scoped blocking assistant Q, immediate `0 min` round-level (`item: null`) blocking assistant Q, answered blocking assistant Q, non-blocking assistant Q, and blocking operator Q; asserts ascending number order, item shown only when present, full question bodies omitted from `== Pending for assistant`, `== Waiting on the operator` lists each once (no duplicate), and `question.answered` removes it from both sections.
    - `TestStatus_R4_AC13_PendingHeldAndClosedPrecedence`: with an open merge and blocking assistant Q, checks all 4 states (`round.hold` -> paused line only; `round.closed`, open log + regular file `state/closed`, and `round.hold` + regular file `state/closed` -> closed line only, never paused line), zero action entries, never `  none`, and unchanged folder snapshot (and verifies directory `state/closed` is not treated as closed).
    - `TestStatus_R4_AC14_PendingPostResumeAges`: 4 minutes after `round.resume` following a 90-minute `round.hold`, checks pre-resume merge and pre-resume blocking assistant Q show both original age (`>= 94 min`) and `4 min since resume`, while a post-resume merge (`resume + 1 min`) and post-resume blocking assistant Qs (opened at exact `resume` and at `resume + 1 min`) print only their single waiting age with no `since resume`.
    - `TestStatus_R4_AC15_PendingOmittedDefaultAndOperator`: with open merge and blocking assistant Q, `Audience: ""` and `Audience: "operator"` produce zero `== Pending for assistant` heading or lines.
    - `TestStatus_R4_AC16_Pending80ColumnsLongNames`: (a) 20-character item ID + 60-character repository name (combined 89 > 80; separate lines 28 and 69 <= 80) asserts both appear in full on separate lines with zero `…`; (b) 64-character item ID + 90-character repository name + pre-resume age + item-scoped question asserts every line in `== Pending for assistant` has `utf8.RuneCountInString(line) <= 80`, the 90-char repo is cut with `…`, and `#seq`, local timestamp, ages, both 7-character commits, and question number appear in full.
    - `TestStatus_R4_AC17_PendingEmptyOpenState`: empty open round (no log) and open round with all merges done and blocking assistant Qs answered (while non-blocking and operator Qs remain open) print `== Pending for assistant` followed by `  none`.
    - Mark every non-waited `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC9_PendingMergesAndRefresh$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC9_PendingMergesAndRefresh"
      covers: ["R4.AC9"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC10_PendingMergeEndAndCancel$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC10_PendingMergeEndAndCancel"
      covers: ["R4.AC10"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC11_PendingBlockingAssistantQuestions$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC11_PendingBlockingAssistantQuestions"
      covers: ["R4.AC11"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC13_PendingHeldAndClosedPrecedence$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC13_PendingHeldAndClosedPrecedence"
      covers: ["R4.AC13", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC14_PendingPostResumeAges$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC14_PendingPostResumeAges"
      covers: ["R4.AC14"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC15_PendingOmittedDefaultAndOperator$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC15_PendingOmittedDefaultAndOperator"
      covers: ["R4.AC15"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC16_Pending80ColumnsLongNames$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC16_Pending80ColumnsLongNames"
      covers: ["R4.AC16"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC17_PendingEmptyOpenState$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC17_PendingEmptyOpenState"
      covers: ["R4.AC17"]
- [x] 12. Prove format 1 `--json` stability, built-binary end-to-end `wait` + `status --for assistant` read-only persistence, compatibility, and tree hygiene (revision `pending-handoffs`)
  - Requirements: `R4.AC7`, `R4.AC12`, `NFR1`, `NFR2`, `NFR3`, `C2`, `C5`
  - Design: Verification Plan (unit, built-binary end-to-end, static hygiene), Testability Matrix (`R4.AC7`, `R4.AC12`)
  - Notes: Leave `internal/cli/status.go` untouched so `internal/cli/testdata/0.6.0/command-help.txt` (`TestCommandRegistration_060Contract`) stays unchanged. Add two tests in `internal/cli/status_test.go`:
    - `TestStatus_R4_AC7_JSONFormat1UnchangedWithPending`: runs `factory status --json` across `--for` omitted, `--for operator`, and `--for assistant`, with telemetry enabled and disabled, and with `state/serve.lock` held and unlocked, on a factory having open merge requests and open blocking assistant questions, asserting exact 13 sorted top-level keys, `format == 1`, and zero `telemetry`, `serve`, or pending-assistant keys.
    - `TestStatus_R4_AC12_PendingAssistant_EndToEnd` (end-to-end proof): builds `./cmd/factory` into `t.TempDir()`, sets up a synthetic factory with `OTEL_SDK_DISABLED=true`, `FACTORY_NOTIFY_SILENT=1`, `HERDR_ENV=1`, `HERDR_PANE_ID=` (cleared in subprocess env so an outer Herdr pane never causes `factory wait` actor refusal), and a fake `herdr` executable on `PATH` logging every invocation to a file outside the factory folder. Anchors synthetic event timestamps ~30 seconds away from the current wall-clock second (for example `time.Now().UTC().Add(-15*time.Minute - 30*time.Second)`) so consecutive subprocess runs never straddle a minute rollover. Exercises: two repositories (`app` refreshed with newer head and base, `api` open), blocking assistant question, non-blocking assistant question, and blocking operator question; runs `factory wait --limit 1` (consuming events and advancing `state/cursors/assistant`), runs `factory inbox` (confirming `nothing new`), appends a `note`; snapshots the entire factory tree (every path, SHA-256 content digest, and mtime in nanoseconds, explicitly including `board/events.jsonl` and `state/cursors/`); runs `factory status --for assistant` twice and in a fresh subprocess, first without `checks/` and then with a `checks/prod.status.sh` product check (verifying `prod:` appears under `== Attention` while `== Pending for assistant` matches identically across all runs); asserts the entire factory tree snapshot (bytes and mtimes) is identical before and after status reads, `state/notifications.log` and `state/serve-watch.json` stay absent, and fake `herdr` received only `agent list` calls with zero `agent prompt` or `notification show` calls; then exercises `merge.done` (one repo), reassignment + re-request, `item.dropped`, `question.answered`, `round.hold` + `round.resume` (original vs post-resume age), closed states (`round.closed`, `state/closed`, `round.hold` + `state/closed`), and 80-column long-name rendering on the built binary. Mark every non-waited `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC7_JSONFormat1UnchangedWithPending$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_R4_AC7_JSONFormat1UnchangedWithPending"
      covers: ["R4.AC7", "C2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestStatus_R4_AC12_PendingAssistant_EndToEnd$", "./internal/cli"]
      expect_output: "--- PASS: TestStatus_R4_AC12_PendingAssistant_EndToEnd"
      covers: ["R4.AC12", "NFR3"]
      timeout: 5m
    - command: ["sh", "-c", "set -eu; test -f internal/status/pending.go && test -f internal/status/pending_test.go || { echo 'missing pending files'; exit 1; }; out=$(go test -race -count=1 -v -run '^TestCommandRegistration_060Contract$' ./internal/cli 2>&1) || { printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- '--- PASS: TestCommandRegistration_060Contract' || { printf '%s\\n' \"$out\"; exit 1; }; out=$(go test -race -count=1 -v -run '^(TestStatus_R4_AC1_TextParityWithJSON|TestStatus_R4_AC2_AudienceFilter)$' ./internal/status 2>&1) || { printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- '--- PASS: TestStatus_R4_AC1_TextParityWithJSON' || { printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- '--- PASS: TestStatus_R4_AC2_AudienceFilter' || { printf '%s\\n' \"$out\"; exit 1; }; go test -race -count=1 ./internal/web >/dev/null; out=$(gofmt -l internal/round internal/serve internal/status internal/cli/status_test.go); [ -z \"$out\" ] || { printf '%s\\n' \"$out\"; exit 1; }; go vet ./internal/round ./internal/serve ./internal/status ./internal/cli; [ -f go.mod ] || { echo 'missing go.mod'; exit 1; }; if grep -qE '^[[:space:]]*require([[:space:]]|$)' go.mod; then echo 'go.mod has require'; exit 1; fi; set +e; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' internal/round internal/serve internal/status internal/cli/status_test.go); rc=$?; set -e; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$' || true); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; bash tests/lint.sh"]
      expect_output: "0 failed"
      covers: ["R4.AC1", "R4.AC2", "NFR1", "NFR2", "C2", "C5"]
      timeout: 5m
- [x] 13. Verify proof sensitivity of `OpenMerges` and `== Pending for assistant` tests in a disposable copy (revision `pending-handoffs`)
  - Requirements: `R4.AC9`, `R4.AC10`, `R4.AC13`, `NFR2`
  - Design: Verification Plan, Testability Matrix (`R4.AC9`, `R4.AC10`, `R4.AC13`)
  - Notes: Portable read-only negative-control check before the first code review: copies `go.mod`, `skill.go`, `SKILL.md`, `cmd`, and `internal` into a temporary directory outside the worktree (leaving the worktree byte-identical), runs with `GOWORK=off`, confirms baseline `--- PASS: <Test>` and that baseline output does not already contain the expected diagnostic string for each named test, and applies three single-literal UTF-8 mutations verifying each named test fails at its expected behavioral assertion rather than compiling out or passing vacuously: (1) `internal/round/merges.go` (`if m.Done {` -> `if false && m.Done {`) fails `TestRound_OpenMergesAndLastResumeTime` (asserting the failure message mentions `merge.done`); (2) `internal/status/pending.go` (`"== Pending for assistant"` -> `"== Pending"`) fails `TestStatus_R4_AC9_PendingMergesAndRefresh` (asserting the failure message mentions `== Pending for assistant`); (3) `internal/status/pending.go` (`"  round closed: no action needed"` -> `"  round paused: no action needed while held"`) fails `TestStatus_R4_AC13_PendingHeldAndClosedPrecedence` (asserting the failure message mentions `round closed: no action needed`).
  - Verification:
    - command: ["sh", "-c", "set -eu; [ -f internal/round/merges.go ] || { echo 'missing internal/round/merges.go'; exit 1; }; [ -f internal/status/pending.go ] || { echo 'missing internal/status/pending.go'; exit 1; }; tmp=$(mktemp -d); trap 'rm -rf \"$tmp\"' EXIT; cp -R go.mod skill.go SKILL.md cmd internal \"$tmp/\"; run_mut() { pkg=\"$1\"; tst=\"$2\"; file=\"$3\"; orig=\"$4\"; mut=\"$5\"; want=\"$6\"; base=$(cd \"$tmp\" && GOWORK=off go test -count=1 -v -run \"^${tst}$\" \"$pkg\" 2>&1) || { echo \"baseline failed: $tst\"; printf '%s\\n' \"$base\"; exit 1; }; printf '%s\\n' \"$base\" | grep -Fq -- \"--- PASS: $tst\" || { echo \"baseline did not run $tst\"; exit 1; }; if printf '%s\\n' \"$base\" | grep -Fq -- \"$want\"; then echo \"baseline already contains diagnostic $want: $tst\"; printf '%s\\n' \"$base\"; exit 1; fi; python3 -c 'import pathlib, sys; p = pathlib.Path(sys.argv[1]); s = p.read_text(encoding=\"utf-8\"); assert s.count(sys.argv[2]) == 1, f\"expected 1 match for {sys.argv[2]!r} in {p}\"; p.write_text(s.replace(sys.argv[2], sys.argv[3], 1), encoding=\"utf-8\")' \"$tmp/$file\" \"$orig\" \"$mut\"; set +e; out=$(cd \"$tmp\" && GOWORK=off go test -count=1 -v -run \"^${tst}$\" \"$pkg\" 2>&1); mrc=$?; set -e; [ \"$mrc\" -ne 0 ] || { echo \"mutation survived: $tst\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- \"--- FAIL: $tst\" || { echo \"did not reach FAIL in $tst:\"; printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- \"$want\" || { echo \"missing expected diagnostic $want in $tst:\"; printf '%s\\n' \"$out\"; exit 1; }; cp \"$file\" \"$tmp/$file\"; }; run_mut ./internal/round TestRound_OpenMergesAndLastResumeTime internal/round/merges.go 'if m.Done {' 'if false && m.Done {' 'merge.done'; run_mut ./internal/status TestStatus_R4_AC9_PendingMergesAndRefresh internal/status/pending.go '\"== Pending for assistant\"' '\"== Pending\"' '== Pending for assistant'; run_mut ./internal/status TestStatus_R4_AC13_PendingHeldAndClosedPrecedence internal/status/pending.go '\"  round closed: no action needed\"' '\"  round paused: no action needed while held\"' 'round closed: no action needed'; echo 'proof sensitivity: 3/3 mutations caught'"]
      expect_output: "proof sensitivity: 3/3 mutations caught"
      covers: ["R4.AC9", "R4.AC10", "R4.AC13"]
      timeout: 5m
