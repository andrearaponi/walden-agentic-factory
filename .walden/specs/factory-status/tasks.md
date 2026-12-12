---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T12:09:02Z
last_modified: 2026-12-12T12:09:02Z
approved_fingerprint: sha256:386fb65c2cefc382b8f057b325d9d29228e23e90dd2db59d2ca6971fb434a533
source_design_approved_at: 2026-12-12T11:39:31Z
source_design_fingerprint: sha256:f44a8ad16dc5a9f087e2b17ecda7404b269e0908f8d777bf37687f54b73baf18
---

# Implementation Plan

Every new Go test file uses `// clock-bound` as the sole marker on any fail-safe deadline literal matching `time.(Second|Minute|Hour)`. All new CLI tests of Tasks 7 and 8 live in `internal/cli/status_test.go` and `internal/cli/view_test.go`; `TestStatus_CLI_WiringAndRefusals` verifies `--for`, `FACTORY_LOW_DISK_GB`, `HERDR_ENV`, and exit-1/empty-stdout refusals (`R1.AC4`, `R1.AC6`), and `TestView_CLI_EnvAndDefaultReader` verifies `FACTORY_VIEW_KEEP`/`FACTORY_VIEW_SECONDS`, exit-1 refusals on invalid `FACTORY_VIEW_*` and `FACTORY_*` limits, and default `web.Config.Read` forwarding (`Env.Herdr`, `HERDR_ENV`, `Now`, `After`, `Zone`, `ParseEnvLimits`). No task proof runs `tests/run.sh` (the whole suite runs once at integration).

- [x] 1. Preserve `Agent.Status` in `internal/herdr` and add `git.HeadCommit` in `internal/git`
  - Requirements: `R2.AC1`, `R6.AC4`, `C1`
  - Design: Architecture ("Package layout and boundaries", "CLI integration (`internal/cli`)"), Options Considered (1)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestStatus_R2_HerdrCLIStatus|TestCommands_C3_HerdrCLI)$", "./internal/herdr"]
      expect_output: "--- PASS: TestStatus_R2_HerdrCLIStatus"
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
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R2_AC1_HerdrAgents$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R2_AC1_HerdrAgents"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R2_AC2_TakenByPane$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R2_AC2_TakenByPane"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R2_AC3_AgentNotRunning$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R2_AC3_AgentNotRunning"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R2_AC4_HerdrUnreachable$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R2_AC4_HerdrUnreachable"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R2_AC5_AgentBlocked$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R2_AC5_AgentBlocked"
      covers: ["R2.AC5"]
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
    - command: ["sh", "-c", "files='internal/round internal/status internal/web internal/git/git_test.go internal/herdr/herdr_test.go internal/cli/status_test.go internal/cli/view_test.go'; for f in $files; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"
    - command: ["sh", "-c", "all='internal/round internal/status internal/web internal/cli/status.go internal/cli/view.go internal/cli/status_test.go internal/cli/view_test.go'; for f in $all; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; hits=$(grep -rnE 'status[.]py|view[.]py' --include='*.go' internal/round internal/status internal/web internal/cli/status.go internal/cli/view.go); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '_test\\.go:' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; binhits=$(grep -rnE 'bin/(status|view)[.]py' --include='*.go' $all); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$binhits\" ]; then printf '%s\\n' \"$binhits\"; exit 1; fi; files=$(git ls-files) || exit 1; if printf '%s\\n' \"$files\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; echo 'hygiene: clean'"]
      expect_output: "hygiene: clean"
    - command: ["sh", "-c", "for d in internal/round internal/status internal/web; do [ -d \"$d\" ] || { echo \"missing $d\"; exit 1; }; done; bash tests/lint.sh"]
      expect_output: "0 failed"
- [ ] 9. Report `serve:` status read-only in `factory status` text output while keeping format 1 `--json` unchanged (revision `agents-up-serve`)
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
