---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-13T16:06:29Z
last_modified: 2026-12-13T16:06:29Z
approved_fingerprint: sha256:861e65236fabcc89cd2a698393d8777d5e308cd353da70e29bf2c3474232f555
source_design_approved_at: 2026-12-13T15:34:22Z
source_design_fingerprint: sha256:ba2b956bb6d6d0f72751bcdff76da5c7a5ef01f67c0c9c1e17a088b9b61be9e7
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation.** Tasks 1–7 (Stage 4, `go-lifecycle-and-daemon`, completed) added `internal/telemetry/lifecycle/` and `internal/cli/telemetry_daemon.go`. Tasks 8–11 (revision `cost-attribution`) modify ONLY `internal/telemetry/otlp.go` (+ `metrics_state_test.go`), `internal/telemetry/lifecycle/sample.go` (+ `response_test.go`), `internal/telemetry/sessions/{state,reader,export}.go`, `internal/cli/telemetry_bridge.go`, and add ONLY `internal/telemetry/sessions/attribution.go`, `internal/telemetry/sessions/attribution_test.go`, and `internal/cli/telemetry_cost_attribution_test.go`. Zero edits to `internal/telemetry/sessions/{discover,commands}.go` (file-disjoint from `tool-efficiency`), `internal/costs/*`, `internal/cli/costs*.go` (`factory-costs`), `internal/cli/telemetry_parity_test.go`, `internal/cli/testdata/telemetry-parity/*`, `references/running.md`, `SKILL.md`, or `CHANGELOG.md`. Standard library only (`go.mod` has no `require`).
- **Test naming and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestLifecycle_R<n>_AC<m>_<ShortName>` (in `./internal/telemetry/lifecycle`), `TestTelemetryDaemon_R<n>_AC<m>_<ShortName>` (in `./internal/cli`), or `TestSessionAttribution_R<n>_AC<m>_<ShortName>` (in `./internal/telemetry/sessions`, disjoint from `agent-session-tracing`'s `TestSessions_R17_AC*` in `diagnostics_test.go`), verified with `go test -count=1 -v -run '^Test...'` matching `--- PASS: Test...`. Expected values are independent hand-worked literals and independent `crypto/sha256` computations, never computed by the code under test.
- **Offline, isolated, zero sleeps.** Every test clears ambient `OTEL_*`/`FACTORY_OTEL_CAPTURE`/`HERDR_ENV`/proxy variables (`NO_PROXY=127.0.0.1`), writes only to `t.TempDir()`, binds only to `127.0.0.1` via `telemetrytest.Collector`, injects `Now`/`After`/`LookupEnv`/`StatusRead`/`StatusOpts` (`Herdr`/`DiskFree`), never calls `time.Sleep`, and marks any real deadline constant with `// clock-bound`.
- **Portable proofs; no whole suite in tasks.** Every `Verification:` command below is portable and read-only on re-verification, runs only the tests of its change (and the feature's CLI end-to-end scenario in Task 11), and omits the full `tests/run.sh` suite (which runs once at integration on the merged tree).

- [x] 1. Build lifecycle state (`state.go`), resilient event-log folding (`events.go`), event-derived gauges, `item.phase` spans, and phase timeline (`R3.AC1`, `R3.AC3`, `R3.AC4`, `R4`, `R12.AC1`–`R12.AC2`, `R12.AC4`–`R12.AC5`)
  - Requirements: `R3.AC1`, `R3.AC3`, `R3.AC4`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R12.AC1`, `R12.AC2`, `R12.AC4`, `R12.AC5`, `NFR5`, `NFR8`, `C1`, `C3`, `C8`
  - Design: Architecture ("Package layout", "Event-log source", "Lifecycle state"), Options Considered (1, 2), Verification Plan, Testability Matrix (`R3.AC1`, `R3.AC3`, `R3.AC4`, `R4.AC1`–`R4.AC9`, `R12.AC1`–`R12.AC2`, `R12.AC4`–`R12.AC5`)
  - Notes: Create `internal/telemetry/lifecycle/state.go`: (a) strict 4-key `LifecycleState` (`version`, `last_seq`, `live_points`, `attention` — NO unused `event_points`); (b) short-lived `state/telemetry/lifecycle.lock` held ONLY during microsecond `LoadLifecycle` and `UpdateLifecycle(stateDir, fn)` (re-loading `lifecycle.json` under `lifecycle.lock`, applying `fn`, writing via `telemetry.WriteWhole`), never across `status.Read` or HTTP `Post`; (c) strict `LoadLifecycle` validation using `json.NewDecoder` + `DisallowUnknownFields()` + EOF check + exact 4-key presence + `version == 1` + `last_seq >= 0` + non-null `live_points` of `[nonEmptyMetric, map[string]string]` + `attention` decoded via `[]*string` so JSON `[null]` is rejected and renamed to `lifecycle.json.bad` under `lifecycle.lock`; (d) `LockSample` (`state/telemetry/sample.lock`), `NormalizePhase` (matching 0.6.0 prefixes -> `round_0`, else `other`), `PhaseSpanID` using exact integer arithmetic `formatSec6(enterNano) = fmt.Sprintf("%d.%06d", enterNano/1_000_000_000, (enterNano%1_000_000_000)/1_000)` (never `float64` `%.6f`). Create `internal/telemetry/lifecycle/events.go` implementing `PhaseTimeline`, `PhaseTransition`, `FoldTimeline`, `PhaseAt`, `PhaseEntryAt`, and `eventSource` (`Name() == "lifecycle"`, `Order() == 10`, registered in `init()` via `telemetry.RegisterSource`): (1) read `board/events.jsonl` strictly read-only via `os.ReadFile` (any read error `ENOENT`/`EISDIR`/`EACCES` or empty file returns `nil` with zero HTTP requests and zero file writes); (2) scan complete `\n`-terminated lines (skipping trailing cut bytes) via `board.DecodeLine` and `board.Apply` saving `prevSeq := st.LastSeq` and setting `st.LastSeq = e.Seq - 1` whenever `e.Seq > st.LastSeq` (restoring `prevSeq` on `Apply` failure), tolerating both in-place sequence gaps and inserted corrupt lines without editing `internal/round/round.go`; (3) emit `item.phase` spans (`R4.AC1`–`R4.AC9`, `ParentSpanID = telemetry.ItemSpanID`, `factory.item.phase.entry_seen = true`, `factory.item.id`, `factory.scope = "item"`, exact `e.At` nanos), `factory.items` points (`R3.AC1`), and question gauges emitting ONLY `factory.questions.blocking` for blocking `question.asked`/`question.answered` and ONLY `factory.questions.non_blocking` for non-blocking ones (`log.opened` initializes both to `0`, `R3.AC3`, `R3.AC4`); (4) post spans/logs/metrics and ONLY after all 2xx call `pass.WidenTree(spans)`, `pass.SaveCursors()`, and `UpdateLifecycle(pass.StateDir, func(s *LifecycleState) { s.LastSeq = maxSeq })` (zero HTTP requests when `maxSeq <= state.LastSeq`). Add `internal/telemetry/lifecycle/events_test.go` asserting every criterion below against `telemetrytest.Collector` with independent literal and SHA-256 oracles (including `NormalizePhase("waiting") == "other"` in `R3.AC1`, exact `[0, 1, 2, 1, 0]` without spurious duplicate points in `R3.AC3` and `[0, 1]` in `R3.AC4`, `final=true` root `parentSpanId` match in `R4.AC7`, corrupt `lifecycle.json` reset producing identical deterministic `spanId` in `R4.AC8`, and inserted `not json` + trailing cut line in `R12.AC4`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC1_"
      covers: ["R3.AC1", "C1", "C3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R4_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R4_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R4_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R4_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R4_AC4_"
      covers: ["R4.AC4", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R4_AC5_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R4_AC6_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R4_AC6_"
      covers: ["R4.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R4_AC7_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R4_AC7_"
      covers: ["R4.AC7", "C8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R4_AC8_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R4_AC8_"
      covers: ["R4.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R4_AC9_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R4_AC9_"
      covers: ["R4.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R12_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R12_AC1_"
      covers: ["R12.AC1", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R12_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R12_AC2_"
      covers: ["R12.AC2", "NFR5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R12_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R12_AC4_"
      covers: ["R12.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R12_AC5_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R12_AC5_"
      covers: ["R12.AC5"]

- [x] 2. Complete `EventSource` board logs (`R5`–`R7`), `R14` enrichment, and cursor/corrupt-state resilience (`R9.AC1`–`R9.AC3`)
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R5.AC8`, `R5.AC9`, `R5.AC10`, `R5.AC11`, `R5.AC12`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R9.AC1`, `R9.AC2`, `R9.AC3`, `R14.AC1`, `R14.AC2`, `R14.AC3`, `R14.AC4`, `NFR4`
  - Design: Architecture ("Event-log source", "Lifecycle state"), Failure Modes And Tradeoffs, Testability Matrix (`R5.AC1`–`R7.AC4`, `R9.AC1`–`R9.AC3`, `R14.AC1`–`R14.AC4`)
  - Notes: Complete board-log emission in `internal/telemetry/lifecycle/events.go`: (a) `question.asked` (`operator.question`), `question.answered` (`operator.decision` inheriting `askedItem`, `operator.question.number`, non-underflowing `wait_seconds = nonNegWholeSec(eNano, askedNano)`, `operator.decision.outcome` = `changed` vs `as recommended`), and bare `decision` (`operator.decision` with `Item = ""` preserving `R5.AC11`, no `wait_seconds`, no `operator.decision.outcome`); (b) open findings keyed by `findingKey{item, id}` (avoiding cross-item and integration `item == ""` collisions), emitting `review.finding.opened` (`WARN` for `blocker`/`major`, `INFO` otherwise) and `review.finding.closed` (from `review.round` `closes`, `finding.closed`, or `finding.left`) with `body = "finding <id> closed"`, `Severity = "INFO"`, `review.finding.id`, `severity`, `owner`, `state` (`closed`/`left`), `review.round`, `review.finding.resolution_seconds = nonNegWholeSec(eNano, openedNano)`, and `Content = {"review.finding.text": title}`; (c) `signal` (`retro.signal`, round trace, `retro.who`, `retro.source`, `Content = {"retro.fact": fact}`); (d) exported or package-level `R14` enrichment helper `enrichBoardLog(rid string, timeline *PhaseTimeline, rec *telemetry.Record)` setting `factory.item.id`, `factory.item.phase`, and `SpanID = PhaseSpanID(...)` when `Item != ""` and a phase exists at `TimeNano`. Add tests in `internal/telemetry/lifecycle/events_test.go` proving every criterion below against `telemetrytest.Collector`: pin `R6.AC4` with ALL four cases (`blocker` open `WARN`, `major` open `WARN`, `major` close `INFO`, `minor` open `INFO`); pin `R9.AC3` with `not json`, legacy 0.6.0 `{"version":1,"items":[]}`, negative `last_seq`, `[null]` in `attention`, and trailing tokens after JSON object (asserting `.bad` rename + full re-export + valid 4-key rewrite); and pin `R14.AC4` (round 0 finding 0.8) by exercising `enrichBoardLog` directly on a board-log `telemetry.Record` whose `TimeNano` precedes item `A`'s first transition (and on an empty `PhaseTimeline`) and posting via `telemetry.ToLog`/`telemetry.Post` to `telemetrytest.Collector`, asserting neither `factory.item.phase` nor `spanId` is exported (since `board.Apply` rejects pre-`item.added` log events).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC4_"
      covers: ["R5.AC4", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC5_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC5_"
      covers: ["R5.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC6_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC6_"
      covers: ["R5.AC6", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC7_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC7_"
      covers: ["R5.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC8_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC8_"
      covers: ["R5.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC9_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC9_"
      covers: ["R5.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC10_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC10_"
      covers: ["R5.AC10", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC11_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC11_"
      covers: ["R5.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R5_AC12_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R5_AC12_"
      covers: ["R5.AC12", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R6_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R6_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R6_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R6_AC3_"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R6_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R6_AC4_"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R6_AC5_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R6_AC5_"
      covers: ["R6.AC5", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R6_AC6_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R6_AC6_"
      covers: ["R6.AC6", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R6_AC7_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R6_AC7_"
      covers: ["R6.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R6_AC8_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R6_AC8_"
      covers: ["R6.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R6_AC9_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R6_AC9_"
      covers: ["R6.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R7_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R7_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R7_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R7_AC3_"
      covers: ["R7.AC3", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R7_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R7_AC4_"
      covers: ["R7.AC4", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R9_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R9_AC1_"
      covers: ["R9.AC1", "NFR5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R9_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R9_AC2_"
      covers: ["R9.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R9_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R9_AC3_"
      covers: ["R9.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R14_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R14_AC1_"
      covers: ["R14.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R14_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R14_AC2_"
      covers: ["R14.AC2", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R14_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R14_AC3_"
      covers: ["R14.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R14_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R14_AC4_"
      covers: ["R14.AC4"]

- [x] 3. Implement in-process live status sampling (`sample.go`) for `R2`, live gauges (`R3`), `factory.attention` (`R8`), three-lock concurrency (`R9.AC4`), and cross-path log resilience (`R9.AC5`, `R12.AC3`)
  - Requirements: `R2.AC1`, `R2.AC3`, `R2.AC6`, `R2.AC7`, `R3.AC2`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R3.AC9`, `R3.AC10`, `R3.AC11`, `R3.AC12`, `R8.AC1`, `R8.AC2`, `R8.AC3`, `R9.AC4`, `R9.AC5`, `R12.AC3`, `NFR3`, `NFR5`, `NFR6`, `NFR7`, `NFR9`, `C4`, `C5`
  - Design: Architecture ("Live status sampling", "Lifecycle state"), Options Considered (2, 3), Failure Modes And Tradeoffs, Testability Matrix (`R2.AC1`, `R2.AC3`, `R2.AC6`, `R2.AC7`, `R3.AC2`, `R3.AC5`–`R3.AC12`, `R8.AC1`–`R8.AC3`, `R9.AC4`, `R9.AC5`, `R12.AC3`)
  - Notes: Create `internal/telemetry/lifecycle/sample.go` with `LiveSampleOptions` and `RunSample(ctx, factoryDir, opts) (count int, disabled bool, err error)`: (a) disabled early exit `(0, true, nil)` touching nothing under `state/telemetry/`; (b) `telemetry.EnsureState(stateDir)` + exclusive `flock` on `sample.lock` (never acquired by `EventSource`); (c) `LoadLifecycle(stateDir, true)` (microsecond `lifecycle.lock`, released before `status.Read`); (d) populate `statusOpts` from `status.DefaultOptions()` + `status.ParseEnvLimits(getenv)` (`CheckSeconds`, `LowDiskGB`, `LockStaleMin`; invalid value fails cleanly per `R2.AC6`) + `HerdrEnv = (getenv("HERDR_ENV") == "1")` + `WithTelemetry = false` + `Now`/`After`/`Zone` before overlaying `opts.StatusOpts` overrides; (e) run `statusRead(statusCtx, factoryDir, statusOpts)` bounded by `opts.Timeout` (default 60 s via `opts.After`, canceling `statusCtx` on expiry with zero leaked goroutines); (f) format spool record `time` as exact `json.Number` (`%d.%09d`) so `R3.AC10` never loses nanosecond precision via `float64`; format `factory.lock.held_seconds` (including whole `120.0` and zero-closed `0.0`) and `factory.disk.free_gb` (including `0.0`) with an explicit decimal point so X's `ToMetric` emits `asDouble`; (g) emit `factory.agents`, `factory.lock.held_seconds` (skipping unparsable owner timestamps `R3.AC6`), `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`, zero-closing points (`R3.AC11`), and deduplicated `factory.attention` logs (`WARN`, `Content: {"factory.attention.text": line}`, `R8`); (h) append lines atomically to `state/telemetry/events.jsonl` without sending HTTP (`R2.AC2`), then call `UpdateLifecycle(stateDir, func(s *LifecycleState) { s.LivePoints = currentLivePoints; s.Attention = currentHashes })` (microsecond `lifecycle.lock`, preserving `EventSource`'s `LastSeq`). Add `internal/telemetry/lifecycle/sample_test.go` proving every criterion below against `telemetrytest.Collector`: (1) pin `R2.AC3` to set `HERDR_ENV=1` and prepend a stub `herdr` script in `t.TempDir()` to `PATH` (recording any invocation to a sentinel file, matching `herdr.CLI{}` since `telemetry.Options` has no `Herdr` field), asserting 0 Herdr invocations, ALL 5 live gauges absent (`factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`), AND positive contrast that event-log records WERE exported; (2) pin `R3.AC5`/`R3.AC11` verifying `asDouble` on `120.0`/`0.0` AND `factory.items` zero-closing across TWO separate `ExportPass` cycles; (3) pin `R9.AC4` (`-race`) covering two concurrent `RunSample` calls on `sample.lock` (channel gate in `StatusRead`, 1 Attention log), two concurrent `ExportPass` calls on `export.lock` (configured via `collector.SetBlock(started, release)`, each board event once), AND concurrent `RunSample` + `ExportPass` proving zero lost updates on `lifecycle.json` (`last_seq`, `live_points`, `attention` all preserved) and zero stall of `ExportPass` behind a blocked `status.Read`; (4) pin `R9.AC5` exercising BOTH `RunSample` and `ExportPass` on missing, empty, in-place seq-gap, and inserted `not json` + trailing-cut `board/events.jsonl` (asserting valid events AND live gauges export cleanly without modifying `board/events.jsonl`), plus pre-written spool gauges + `ExportPass` on unreadable directory/`0o000` `board/events.jsonl`; (5) pin `R12.AC3` exercising BOTH `ExportPass` and `RunSample` on populated `board/events.jsonl` and asserting `board/events.jsonl` bytes and mtime stay identical and `state/telemetry/phases.jsonl` is never created.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R2_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R2_AC1_"
      covers: ["R2.AC1", "NFR6", "C4", "C5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R2_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R2_AC6_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R2_AC6_"
      covers: ["R2.AC6", "NFR3", "NFR7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R2_AC7_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R2_AC7_"
      covers: ["R2.AC7", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC2_"
      covers: ["R3.AC2", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC5_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC6_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC6_"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC7_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC7_"
      covers: ["R3.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC8_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC8_"
      covers: ["R3.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC9_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC9_"
      covers: ["R3.AC9", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC10_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC10_"
      covers: ["R3.AC10", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC11_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC11_"
      covers: ["R3.AC11", "NFR5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R3_AC12_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R3_AC12_"
      covers: ["R3.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R8_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R8_AC1_"
      covers: ["R8.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R8_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R8_AC2_"
      covers: ["R8.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R8_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R8_AC3_"
      covers: ["R8.AC3", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLifecycle_R9_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R9_AC4_"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R9_AC5_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R9_AC5_"
      covers: ["R9.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R12_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R12_AC3_"
      covers: ["R12.AC3", "NFR5"]

- [x] 4. Implement standalone session phase attachment (`R13`) and response metrics (`R15`–`R18`, `ClaudeCostSnapshot`) in `sample.go`
  - Requirements: `R13.AC1`, `R13.AC2`, `R13.AC3`, `R15.AC1`, `R15.AC2`, `R15.AC3`, `R15.AC4`, `R16.AC1`, `R16.AC2`, `R16.AC3`, `R17.AC1`, `R17.AC2`, `R17.AC3`, `R17.AC4`, `R17.AC5`, `R17.AC6`, `R17.AC7`, `R17.AC8`, `R18.AC1`, `R18.AC2`, `NFR6`, `NFR8`, `NFR9`, `C8`, `C10`
  - Design: Architecture ("Boundaries with H, S, V, and E", "Session phase attachment and response metrics"), Options Considered (4), Testability Matrix (`R13.AC1`–`R13.AC3`, `R15.AC1`–`R18.AC2`)
  - Notes: Complete `internal/telemetry/lifecycle/sample.go` with: (a) `ReadPhaseTimeline(factoryDir string) *PhaseTimeline`, `AttachSessionPhase(timeline *PhaseTimeline, rec *telemetry.Record)`, and `PhaseResolver(factoryDir string) func(item string, startNano uint64) string`; (b) `ClaudeCostSnapshot{Agent string; Item string; WhenNano uint64; Amount float64}` matching S's `sessions.ClaudeCostSnapshot` field-for-field so the integration bridge converts directly (`lifecycle.ClaudeCostSnapshot(*ended)`) with zero float-to-string-to-Rat round-trips; (c) `ClaudeCostDelta(cost, costAdded *string) (float64, bool)` defaulting `costAdded == nil` to `"0"` and validating strict finite decimal syntax (`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$` + finite `strconv.ParseFloat` before `(*big.Rat).SetString`, rejecting `"1/2"`, `"0x10"`, `"n/a"`, `"NaN"`, `"Inf"`), returning `(deltaFloat, true)` iff `delta > 0`; (d) `ClaudeCostSnapshotFromTotals(agent, item string, whenNano uint64, cost, costAdded *string) *ClaudeCostSnapshot` returning `nil` when `whenNano == 0` or `!ok`; (e) `EmitResponseMetrics(ctx, pass, records, endedClaude) (costAdded bool, err error)` calling X's `telemetry.CostRecord` (when `endedClaude != nil && endedClaude.WhenNano != 0 && finite && Amount > 0`) and `pass.PostResponseMetrics`. Add `internal/telemetry/lifecycle/response_test.go` proving all 20 criteria below against `telemetrytest.Collector`: assert `PhaseResolver(factoryDir)(item, startNano)` directly alongside `AttachSessionPhase` in `TestLifecycle_R13_AC1_` and `TestLifecycle_R13_AC2_` (verifying the exact callback S's bridge wires at integration); verify exact 14 `TokenBounds` (`R15.AC4`), unredacted `gen_ai.token.type` (`input`/`output`/`cache_read`/`cache_creation`, `R15.AC3`), exact 14 `DurationBounds` (`R16.AC3`), exact 6-decimal sums (`R17.AC1`, `R17.AC5`), OTLP delta series continuity (`b.startTimeUnixNano == a.timeUnixNano && b.timeUnixNano > b.startTimeUnixNano`, `R17.AC7`), rejection of `nil`/`"n/a"`/`"1/2"`/`"0x10"` and `WhenNano == 0` (`R17.AC8`), 503->200 retry dedup (`R18.AC1`), and zero `/v1/metrics` requests when empty (`R18.AC2`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R13_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R13_AC1_"
      covers: ["R13.AC1", "NFR8", "C8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R13_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R13_AC2_"
      covers: ["R13.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R13_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R13_AC3_"
      covers: ["R13.AC3", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R15_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R15_AC1_"
      covers: ["R15.AC1", "C10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R15_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R15_AC2_"
      covers: ["R15.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R15_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R15_AC3_"
      covers: ["R15.AC3", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R15_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R15_AC4_"
      covers: ["R15.AC4", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R16_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R16_AC1_"
      covers: ["R16.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R16_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R16_AC2_"
      covers: ["R16.AC2", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R16_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R16_AC3_"
      covers: ["R16.AC3", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R17_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R17_AC1_"
      covers: ["R17.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R17_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R17_AC2_"
      covers: ["R17.AC2", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R17_AC3_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R17_AC3_"
      covers: ["R17.AC3", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R17_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R17_AC4_"
      covers: ["R17.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R17_AC5_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R17_AC5_"
      covers: ["R17.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R17_AC6_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R17_AC6_"
      covers: ["R17.AC6", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R17_AC7_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R17_AC7_"
      covers: ["R17.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R17_AC8_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R17_AC8_"
      covers: ["R17.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R18_AC1_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R18_AC1_"
      covers: ["R18.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R18_AC2_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R18_AC2_"
      covers: ["R18.AC2"]

- [x] 5. Implement reusable export-and-sample loop (`RunLoop`), `StartDaemon`, and `StopDaemon` in `daemon.go`
  - Requirements: `R2.AC4`, `R2.AC9`, `R20.AC5`, `NFR3`, `NFR5`, `NFR10`, `C2`, `C12`
  - Design: Architecture ("Daemon and reusable export loop"), Options Considered (5, 6), Failure Modes And Tradeoffs, Testability Matrix (`R2.AC4`, `R2.AC9`, `R20.AC5`)
  - Notes: Create `internal/telemetry/lifecycle/daemon.go` with `ErrDaemonAlreadyRunning`, `LoopOptions`, `StartOptions`, `StopOptions`, `RunLoop`, `StartDaemon`, and `StopDaemon`: (a) `RunLoop` checks `DisabledReason != ""` before `EnsureState` when `opts.Export == nil && opts.Sample == nil` (returning `nil` with zero `state/telemetry/` writes); acquires non-blocking `flock` on `daemon.lock` (returning `ErrDaemonAlreadyRunning` if held), writes `<pid>\n` atomically to `daemon.pid`, defers PID-checked removal + unlock; checks `if ctx.Err() != nil { break }` immediately after `Sample(ctx)` (suppressing spurious `sample failed` logs and preventing a fresh `Export` after `SIGTERM`); wraps `Export` with `context.WithoutCancel(ctx)` + a `<-ctx.Done()` shutdown grace watcher (`timeoutMS + 2s` via `afterFn`, cleaned up via `done` channel + `defer cancelExport()` with zero goroutine leaks); logs state transitions (`sample ok`/`sample failed: <cleaned>` and `export ok`/`export failed: <cleaned>`) once per transition; (b) `StartDaemon` probes `daemon.lock`, spawns detached `--foreground` child with `Setsid: true` and `Stdout`/`Stderr` redirected to `daemon.log`, polls via `opts.After`/`opts.PollInterval` using non-blocking `syscall.Wait4(..., WNOHANG)` and calls `cmd.Process.Release()` on handoff so no background `cmd.Wait()` goroutine lingers; (c) `StopDaemon` probes `daemon.lock` read-only, removes stale `daemon.pid` when unlocked without creating dirs, sends `SIGTERM` (tolerating `syscall.ESRCH`), waits `timeoutMS + grace` (default 5 s), escalates to `SIGKILL` (tolerating `syscall.ESRCH`), waits `killGrace` (default 5 s), and returns `fmt.Errorf("daemon (pid %d) did not stop", pid)` WITHOUT removing `daemon.pid` if `daemon.lock` stays held after `killGrace` (round 0 finding 0.8). Add `internal/telemetry/lifecycle/daemon_test.go` with injected `Now`/`After` proving `R2.AC4` (`--sample-interval 1` across 3.5 s vs default 60 s across 3 s), `R2.AC9` (sample fails tick 1, succeeds tick 2, recovery logged), `R20.AC5` (collector 503 then 200, state transitions logged once in `daemon.log`), `TestLifecycle_RunLoopDisabledAndSigtermDuringSample` (disabled no-op + `errors.Is(RunLoop(...), ErrDaemonAlreadyRunning)` when `daemon.lock` is held, protecting `factory serve`'s contract distinct from `--foreground`'s exit 0 + `SIGTERM` during blocked `Sample` logs zero errors and runs zero `Export`), and `TestLifecycle_StopDaemonErrorIfLockStaysHeld` (sets `OTEL_EXPORTER_OTLP_TIMEOUT=1` or injects `StopOptions.Now`/`After` so `StopDaemon` does not wait the default 10 s `TimeoutMS`, writes a just-exited short-lived child PID — NEVER `os.Getpid()`, which would `SIGKILL` `go test` — into `daemon.pid` while holding `daemon.lock` in-process across `StopOptions{Grace: 5ms, KillGrace: 5ms}`, and asserts `"did not stop"` error and intact `daemon.pid`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R2_AC4_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R2_AC4_"
      covers: ["R2.AC4", "NFR5", "C2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R2_AC9_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R2_AC9_"
      covers: ["R2.AC9", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_R20_AC5_", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R20_AC5_"
      covers: ["R20.AC5", "NFR3", "NFR10"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLifecycle_RunLoopDisabledAndSigtermDuringSample$", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_RunLoopDisabledAndSigtermDuringSample"
      covers: ["C2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLifecycle_StopDaemonErrorIfLockStaysHeld$", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_StopDaemonErrorIfLockStaysHeld"
      covers: ["C12"]

- [x] 6. Register `factory telemetry daemon|stop|sample` in `internal/cli/telemetry_daemon.go` and prove CLI and real-process signal/lock lifecycle (`R1.AC1`, `R1.AC4`, `R2.AC2`, `R2.AC5`, `R2.AC8`, `R20`)
  - Requirements: `R1.AC1`, `R1.AC4`, `R2.AC2`, `R2.AC5`, `R2.AC8`, `R20.AC1`, `R20.AC2`, `R20.AC3`, `R20.AC4`, `R20.AC6`, `R20.AC7`, `R20.AC8`, `R20.AC9`, `NFR2`, `NFR7`, `NFR10`, `C12`
  - Design: Architecture ("Command line", "Daemon and reusable export loop"), Verification Plan, Testability Matrix (`R1.AC1`, `R1.AC4`, `R2.AC2`, `R2.AC5`, `R2.AC8`, `R20.AC1`–`R20.AC9`), Shared files
  - Notes: Create `internal/cli/telemetry_daemon.go` importing `internal/telemetry/lifecycle` (linking `EventSource` `Order=10` into `bin/factory`) and registering `telemetry daemon`, `telemetry stop`, and `telemetry sample` via M's `register(...)` (`Roles: []string{assistant}`, no `Order`/`HelpOrder`, modifying zero existing CLI or `internal/telemetry` files). Wire `c.Env.Now`, `c.Env.After`, `c.Env.Zone`, and `c.Env.Herdr` into `lifecycle` options. Parse `--interval` (default `5.0`) and `--sample-interval` (default `60.0`) requiring finite floats `> 0` (else `Wrong(...)` -> exit 2 with usage on stderr) and clamping `secs >= float64(math.MaxInt64)/float64(time.Second)` to `time.Duration(math.MaxInt64)` before `time.Duration` conversion. In `--foreground`: check `telemetry.DisabledReason` before calling `RunLoop` (exit 0, zero writes); pass `Log: c.Env.Stdout`; install `signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)`; translate `errors.Is(err, lifecycle.ErrDaemonAlreadyRunning)` to `nil` (exit 0) for concurrent `StartDaemon` lock races while keeping `ErrDaemonAlreadyRunning` returned to direct Go callers (`factory serve`). In `telemetry sample`: print nothing on stdout when `disabled == true`, `telemetry: sample taken (%d records)\n` on success, or `Refuse("telemetry: %s", cleaned)` naming `factory status` on stderr (exit 1). Add `internal/cli/telemetry_daemon_test.go`: (a) `R1.AC1` (`TestTelemetryDaemon_R1_AC1_`): unset + `OTEL_SDK_DISABLED=true`, absent and pre-existing `state/telemetry/`, proving `RunSample`, `StartDaemon`, `cli.Main("telemetry", "sample")`, `cli.Main("telemetry", "daemon")`, and `cli.Main("telemetry", "daemon", "--foreground")` leave `state/telemetry/` untouched with 0 collector requests, PLUS an enabled contrast where `cli.Main("telemetry", "sample")` creates and writes `state/telemetry/`; (b) `R1.AC4` (`TestTelemetryDaemon_R1_AC4_`): exit 0 and empty stdout across disabled `cli.Main("telemetry", "sample")`, `cli.Main("telemetry", "daemon")`, and `cli.Main("telemetry", "daemon", "--foreground")` (unset and `OTEL_SDK_DISABLED=true`); (c) `R2.AC2` (`TestTelemetryDaemon_R2_AC2_`): enabled standalone `cli.Main("telemetry", "sample")` against a listening `telemetrytest.Collector` exits 0, prints `telemetry: sample taken (<N> records)\n` on stdout, writes live-state records to `state/telemetry/events.jsonl`, sends 0 HTTP requests, and subsequent `cli.Main("telemetry", "export")` delivers those live records to the collector; (d) `R2.AC5` & `R20.AC9` (including `--interval 1e20` overflow-clamp safety and all invalid flags/modes exiting 2); (e) `R2.AC8` exercising all 3 failure cases (invalid `FACTORY_LOW_DISK_GB=abc`, missing `team.tsv`, and 60 s hanging `status.Read` via `HERDR_ENV=1` + blocking fake `Herdr` + injected `c.Env.After` that fires for `d >= 60*time.Second` WITHOUT firing for `queryHerdr`'s `10*time.Second` soft-degrade timer) directly through `cli.Main` without editing `internal/cli/cli.go`; (f) `R20.AC1` (unset + `OTEL_SDK_DISABLED=true` for both `telemetry daemon` and `telemetry daemon --foreground`); (g) compiled `./cmd/factory` real-process tests for `R20.AC2` (detached start, `daemon.lock`/`daemon.pid`, verifying `--sample-interval` forwarding alongside `--interval`, appended `board/events.jsonl` reaches collector), `R20.AC3` (second start + concurrent start lock race leaving 1 daemon and printing `telemetry: a daemon runs (pid N)`), `R20.AC4` (stale `daemon.pid` overwritten), `TestTelemetryDaemon_R20_AC6_RealProcessStopAndLock` (real `bin/factory telemetry daemon` blocked mid-export via `collector.SetBlock(started, release)` -> real `bin/factory telemetry stop` sends real `SIGTERM`, does NOT return while `release` is open, after closing `release` finishes in-flight batch, advances `cursors.json`/`lifecycle.json` `last_seq`, emits 0 `factory.round`/`factory.item` roots, releases `daemon.lock`, removes `daemon.pid`, exits 0; PLUS `SIGTERM`-ignoring holder escalated to `SIGKILL` with `OTEL_EXPORTER_OTLP_TIMEOUT=50` and fast injectable `StopOptions.Grace`/`KillGrace`, zero 5-second wall sleeps), `R20.AC7` (stop with no `state/telemetry/` enabled & disabled, and with stale `daemon.pid`), and `R20.AC8` (`telemetry status` `daemon: running (pid N)` then `daemon: not running`, read-only snapshot). Verify `TestCommandRegistration_060Contract` stays green.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R1_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R1_AC1_"
      covers: ["R1.AC1", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R1_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R1_AC4_"
      covers: ["R1.AC4", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R2_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R2_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R2_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R2_AC8_"
      covers: ["R2.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R20_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R20_AC1_"
      covers: ["R20.AC1", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R20_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R20_AC2_"
      covers: ["R20.AC2", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R20_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R20_AC3_"
      covers: ["R20.AC3", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R20_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R20_AC4_"
      covers: ["R20.AC4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R20_AC6_RealProcessStopAndLock$", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R20_AC6_RealProcessStopAndLock"
      covers: ["R20.AC6", "NFR7", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R20_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R20_AC7_"
      covers: ["R20.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R20_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R20_AC8_"
      covers: ["R20.AC8", "NFR10", "C12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetryDaemon_R20_AC9_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryDaemon_R20_AC9_"
      covers: ["R20.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommandRegistration_060Contract$", "./internal/cli"]
      expect_output: "--- PASS: TestCommandRegistration_060Contract"
      covers: ["C6"]

- [x] 7. Verify compiled-binary end-to-end lifecycle scenario and repository quality gates
  - Requirements: `NFR1`, `C6`, `C7`, `C9`, `C11`
  - Design: Verification Plan, Shared files
  - Notes: Add `TestLifecycle_EndToEnd_Binary` in `internal/cli/telemetry_daemon_test.go` compiling `./cmd/factory` into `t.TempDir()` and running a complete round scenario in an isolated scratch factory: (1) disabled no-op (`telemetry sample`, `telemetry daemon`, `telemetry daemon --foreground` leave `state/telemetry/` absent and print empty stdout); (2) enable via `factory.env`, run `telemetry daemon --interval 0.1 --sample-interval 60`, append `board/events.jsonl` phase transitions, questions, decisions, findings, and signals plus a dirty resource; (3) verify live gauges (`factory.agents`, `factory.disk.*`, `factory.attention.*`), event-derived gauges (`factory.items`, `factory.questions.*` at exact `e.At`), `item.phase` spans, board logs with `R14` enrichment, and `factory.attention` log arrive at `telemetrytest.Collector`, with zero `state/telemetry/phases.jsonl` created and `board/events.jsonl` byte-identical; (4) check `telemetry status` (`daemon: running (pid N)`), stop cleanly with `telemetry stop` (zero premature `factory.round`/`factory.item` roots), and check `telemetry status` (`daemon: not running`). Before closing `implementation`, also run `bash tests/lifecycle.test.sh` to confirm the legacy Python suite stays green until item E removes it (omitted from `Verification:` below so proofs survive item E's deletion of `tests/lifecycle.test.sh`; full `tests/run.sh` runs once at integration).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestLifecycle_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestLifecycle_EndToEnd_Binary"
      covers: ["NFR1", "C6", "C9", "C11"]
    - command: ["sh", "-c", "test -d internal/telemetry/lifecycle && test -f internal/cli/telemetry_daemon.go && test -f internal/cli/telemetry_daemon_test.go && out=$(gofmt -l internal/telemetry/lifecycle internal/cli/telemetry_daemon.go internal/cli/telemetry_daemon_test.go) && test -z \"$out\" && echo 'gofmt ok'"]
      expect_output: "gofmt ok"
      covers: ["NFR1", "C6"]
    - command: ["sh", "-c", "go vet ./internal/telemetry/lifecycle/... ./internal/cli/... ./cmd/factory && GOOS=darwin go build -o /dev/null ./cmd/factory && echo 'vet and darwin build ok'"]
      expect_output: "vet and darwin build ok"
      covers: ["NFR1", "C6"]
    - command: ["sh", "-c", "if grep -qE '^require([[:space:]]|\\()' go.mod; then exit 1; fi; echo 'stdlib only ok'"]
      expect_output: "stdlib only ok"
      covers: ["NFR1"]
    - command: ["sh", "-c", "test -d internal/telemetry/lifecycle && test -f internal/cli/telemetry_daemon.go && test -f internal/cli/telemetry_daemon_test.go && { grep -rn 'time\\.Sleep' internal/telemetry/lifecycle internal/cli/telemetry_daemon.go internal/cli/telemetry_daemon_test.go; rc=$?; test \"$rc\" -eq 1; } && echo 'no time.Sleep ok'"]
      expect_output: "no time.Sleep ok"
      covers: ["NFR1"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["NFR1", "C6", "C7"]

- [ ] 8. Add `MixedCostRecord` in `internal/telemetry/otlp.go` and mixed snapshot emission in `internal/telemetry/lifecycle/sample.go` (`R17.AC6`, `R17.AC9`, `NFR6`, `NFR9`, `C10`, `C13`)
  - Requirements: `R17.AC6`, `R17.AC9`, `NFR6`, `NFR9`, `C10`, `C13`
  - Design: Architecture ("Revision `cost-attribution`", "Session phase attachment (`R13`) and response metrics (`R15`–`R18`)"), Options Considered (7, 8), Verification Plan, Testability Matrix (`R17.AC6`, `R17.AC9`), Shared files
  - Notes: In `internal/telemetry/otlp.go`: keep `CostRecord(agent, item string, whenNano uint64, amount float64) Record` unchanged; add `MixedCostRecord(agent string, whenNano uint64, amount float64) Record` setting `Item: ""`, `Attrs: {"gen_ai.provider.name": "anthropic", "factory.cost.attribution": "mixed"}` (plus `"agent.name": agent` when non-empty); add `"factory.cost.attribution"` to the `pointAttributes` key list for `factory.cost.usd` in `ResponseMetrics` (omitted when absent so unambiguous single-item and pure-round points produce byte-identical OTLP JSON). In `internal/telemetry/lifecycle/sample.go`: add `Mixed bool` to `ClaudeCostSnapshot`; add `MixedClaudeCostSnapshotFromTotals(agent string, whenNano uint64, cost, costAdded *string) *ClaudeCostSnapshot` (setting `Item: ""`, `Mixed: true`); update `EmitResponseMetrics` to call `telemetry.MixedCostRecord(endedClaude.Agent, endedClaude.WhenNano, endedClaude.Amount)` when `endedClaude.Mixed` is true (always forcing `Item: ""`) and `telemetry.CostRecord(...)` otherwise. In `internal/telemetry/metrics_state_test.go`: add `TestTelemetry_MixedCostRecord_FactoryCostAttribution` asserting `MixedCostRecord` emits `factory.cost.usd` with `gen_ai.provider.name = "anthropic"`, `agent.name` (omitted when empty), `factory.cost.attribution = "mixed"`, neither `factory.item.id` nor `gen_ai.request.model`, monotonic delta continuity across two mixed deltas (`b.startTimeUnixNano == a.timeUnixNano`), while single-item `CostRecord`, pure-round `CostRecord`, and pi `gen_ai.chat` cost points omit `factory.cost.attribution`. In `internal/telemetry/lifecycle/response_test.go`: strengthen `TestLifecycle_R17_AC6_EndedClaudeCostAttributes` to also assert `factory.cost.attribution` is absent on single-item and pure-round points; add `TestLifecycle_R17_AC9_MixedClaudeCostSnapshot` proving `MixedClaudeCostSnapshotFromTotals` + `EmitResponseMetrics` (positive delta, non-growing/non-numeric rejection, empty agent omission, and forced empty `factory.item.id` even if `ClaudeCostSnapshot.Item` is populated when `Mixed == true`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestTelemetry_ResponseMetrics_TokenTypesUnredacted|TestTelemetry_MixedCostRecord_FactoryCostAttribution)$", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_MixedCostRecord_FactoryCostAttribution"
      covers: ["R17.AC6", "R17.AC9", "NFR6", "NFR9", "C13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestLifecycle_R17_AC6_EndedClaudeCostAttributes|TestLifecycle_R17_AC9_MixedClaudeCostSnapshot)$", "./internal/telemetry/lifecycle"]
      expect_output: "--- PASS: TestLifecycle_R17_AC9_MixedClaudeCostSnapshot"
      covers: ["R17.AC6", "R17.AC9", "NFR9", "C10"]

- [ ] 9. Persist lifetime `SessionState.CostItems`, classify Claude Code session cost attribution (`R17.AC6`, `R17.AC9`–`R17.AC12`), and bridge `Mixed` in `internal/cli/telemetry_bridge.go`
  - Requirements: `R17.AC6`, `R17.AC9`, `R17.AC10`, `R17.AC11`, `R17.AC12`, `NFR5`, `NFR9`, `C10`, `C12`, `C13`
  - Design: Architecture ("Revision `cost-attribution`", "Session attribution classification and cursor rules"), Options Considered (7, 8), Failure Modes And Tradeoffs, Verification Plan, Testability Matrix (`R17.AC6`, `R17.AC9`–`R17.AC12`), Shared files
  - Notes: In `internal/telemetry/sessions/state.go`: (a) add `const MaxCostItems = 256`, `AttributionClass` (`AttributionNone = "none"`, `AttributionValue = "value"`, `AttributionMixed = "mixed"`), `DimensionAttribution{Class AttributionClass; Value string}`, `ClassifyDimension(values []string) DimensionAttribution`, and `ClassifySessionItem(targets []string) (item string, mixed bool)`; (b) add `CostItems *[]string` (`json:"cost_items,omitempty"`) to `SessionState`, initialized to `&[]string{}` in `NewSessionState("claude")` (marshaling `"cost_items":[]` even after pre-response compaction) and `nil` in `NewSessionState("pi")` (omitted from pi JSON), deep-copied in `CopyState`, with `(*SessionState).RecordCostItem(item string)` deduplicating unique targets in sorted order up to `MaxCostItems`; (c) update `parseSessionShape` so `"cost_items"` is optional on `"current"` and `"hierarchy"` Claude Code shapes, strictly validates a non-null string array of length `<= MaxCostItems` when present (rejecting `null`, non-arrays, non-string elements, or oversized arrays so that file's cursor resets cleanly), and preserves `upgraded == false` on valid `"current"` shape (`TestSessions_StateLoadAndUpgrade`); (d) update `LoadState` so when `"cost_items"` is absent from JSON on any loaded Claude Code cursor (`"first"`, `"hierarchy"`, `"current"` 0.6.0/0.8.0 shapes), it initializes `CostItems = &[]string{}` and seeds from all keys of `Stretch`, all keys of `Traces`, `derefStr(Turn.Item)` whenever `Turn != nil` (explicitly seeding `""` when `Turn.Item == nil`), and `derefStr(Last.Item)` whenever `Last != nil` (explicitly seeding `""` when `Last.Item == nil`). In `internal/telemetry/sessions/reader.go`: add `Mixed bool` to `ClaudeCostSnapshot`; extract package-internal helpers `matchPromptItem` and `chooseItem` from `(*Reader).promptItem` and `(*Reader).choose` for reuse by Task 10; call `r.S.RecordCostItem(item)` inside `FinalizeHeld()` for every finalized Claude Code response (including responses without `message.id`, rolled back automatically via `CopyState`). In `internal/telemetry/sessions/export.go`: replace `s.Last.Item` in `buildClaudeCostSnapshot` with `ClassifySessionItem(s.costItemsSlice())` to populate `Item` and `Mixed`. In `internal/cli/telemetry_bridge.go`: copy `Mixed: endedClaude.Mixed` into `lifecycle.ClaudeCostSnapshot`, and add `TestTelemetryBridge_MixedClaudeCostSnapshot` in `internal/cli/telemetry_cost_attribution_test.go` running an ended mixed Claude Code session through `cli`'s `init()`-registered bridge hook against `telemetrytest.Collector` and asserting the `/v1/metrics` `factory.cost.usd` point carries `factory.cost.attribution = "mixed"` and omits `factory.item.id` (proving both `./internal/cli` compilation and the `Mixed: endedClaude.Mixed` copy). Create `internal/telemetry/sessions/attribution_test.go` with tests prefixed `TestSessionAttribution_R17_AC*` (disjoint from `diagnostics_test.go`'s `TestSessions_R17_AC*`), where all five tests wire `RegisterResponseMetricsHook` to build `telemetry.MixedCostRecord` (when `endedClaude.Mixed` is true) or `telemetry.CostRecord` (otherwise) and call `pass.PostResponseMetrics` against `telemetrytest.Collector` (mirroring `TestSessions_Hooks_PhaseAndResponseMetrics`), asserting the delivered `/v1/metrics` `factory.cost.usd` point attributes (`factory.item.id`, `factory.cost.attribution`, `gen_ai.provider.name`, `agent.name`, absent `gen_ai.request.model`), sums, and monotonic delta continuity (`b.startTimeUnixNano == a.timeUnixNano`) at the collector rather than inspecting `ClaudeCostSnapshot` alone: (1) `TestSessionAttribution_R17_AC6_SingleItemRoundCompactionAndUpgrade` (multi-phase single item `C` + pre-response `compact_boundary` keeping `"cost_items":[]` -> `["C"]`, pure-round and zero-response sessions, response without `message.id`, pi cursor omitting `cost_items`, `MaxCostItems = 256` cap, `parseSessionShape` strict validation + `upgraded == false` on `"current"`, and 0.6.0/0.8.0 legacy cursor upgrades including `Turn.Item == nil` and `Last.Item == nil`); (2) `TestSessionAttribution_R17_AC9_MixedMultiItemNeverChargesLastItem` (pi 0.25 `X` impl + 0.05 `X` fixes + 0.20 `Y`, ended Claude 1.25 across `X` and `Y` -> collector `factory.cost.usd` sums `X` 0.30, `Y` 0.20, mixed 1.25 with `factory.cost.attribution = "mixed"` and no `factory.item.id`, total 1.75, zero `factory.cost.estimated_usd` on Claude `gen_ai.chat` and all `agent.turn`/`agent.session` spans); (3) `TestSessionAttribution_R17_AC10_MixedItemAndRoundBothOrders` (round->`X` and `X`->round via path attribution then no-path response, both emitting `factory.cost.attribution = "mixed"` without `factory.item.id`, distinct from pure-round and single-item `X`); (4) `TestSessionAttribution_R17_AC11_CrossCycleRestartReopenAndDelta` (cycle 1 `X` -> restart -> cycle 2 `Y` + `cost-state` 1.25 mixed; reopen mixed at 2.00 across restart -> +0.75 mixed with `b.startTimeUnixNano == a.timeUnixNano`, then 0 after another restart; single-item `X` at 1.00 reopened on `Y` at 1.75 -> +0.75 mixed leaving prior 1.00 untouched); (5) `TestSessionAttribution_R17_AC12_AbsentOrEmptyEventsNoGuessing` (`board/events.jsonl` absent and empty with prompts `Item X: start`, `Item Y: start` and `cost-state` 1.25 -> pure-round `factory.cost.usd` with neither `factory.item.id` nor `factory.cost.attribution`).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessionAttribution_R17_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessionAttribution_R17_AC6_"
      covers: ["R17.AC6", "NFR5", "NFR9", "C12"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessionAttribution_R17_AC9_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessionAttribution_R17_AC9_"
      covers: ["R17.AC9", "NFR9", "C13"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessionAttribution_R17_AC10_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessionAttribution_R17_AC10_"
      covers: ["R17.AC10", "NFR9"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessionAttribution_R17_AC11_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessionAttribution_R17_AC11_"
      covers: ["R17.AC11", "NFR5", "C12"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessionAttribution_R17_AC12_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessionAttribution_R17_AC12_"
      covers: ["R17.AC12"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestTelemetryBridge_MixedClaudeCostSnapshot$", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryBridge_MixedClaudeCostSnapshot"
      covers: ["R17.AC9", "NFR9", "C10"]
    - command: ["sh", "-c", "test -f internal/telemetry/sessions/attribution_test.go && go test -count=1 -v -run '^TestSessions_(StateLoadAndUpgrade|Hooks_PhaseAndResponseMetrics)$' ./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_Hooks_PhaseAndResponseMetrics"
      covers: ["C12", "C13"]

- [ ] 10. Implement shared read-only offline attribution API `sessions.ReadAttributed` in `internal/telemetry/sessions/attribution.go` (`R21.AC1`–`R21.AC5`, `NFR11`, `C13`)
  - Requirements: `R21.AC1`, `R21.AC2`, `R21.AC3`, `R21.AC4`, `R21.AC5`, `NFR11`, `C13`
  - Design: Architecture ("Shared read-only offline attribution API", "Complete field-by-field ownership contract"), Options Considered (9), Simplicity And Elegance Review, Verification Plan, Testability Matrix (`R21.AC1`–`R21.AC5`), Shared files
  - Notes: Create `internal/telemetry/sessions/attribution.go` without editing `discover.go` or `commands.go` (keeping zero file overlap with `tool-efficiency`) and without importing `internal/telemetry/lifecycle` (zero import cycle). Implement `AttributedResponse`, `AttributedSession`, `ReadAttributedOptions`, `AttributedReport`, and `ReadAttributed(absFactory, realFactory string, opts ReadAttributedOptions) *AttributedReport` matching the exact 22-row field-by-field ownership contract in `design.md`: (a) `discover.go` (`DiscoverFolders`, `DiscoverFiles`, `forEachUsageEvent` for `\n` + EOF without `\n` + `strings.ToValidUTF8` + strict JSON `UseNumber()`, `parseUsageTime`, `usageInside`, `usageInt64`, `usageFloat64`) owns discovery, `--since` filtering, zero-response exclusion, `SearchedFolders`, `Kind`/`Path`/`File`, `Started` (`nil` on pi; earliest valid non-synthetic Claude assistant timestamp across main + folded sub-agents before `--since`), `First`/`Last`, `Compactions`, `HasCostState`, `Cost`, and per-response `Timestamp`, `Model` (`"-"` when missing), raw uncached `Input`, `Output`, `CacheWrite`, `CacheRead`, id-independent `Tools` summed across all in-window lines of a `message.id` via per-file `seenIdx` (keeping the first counted line's `Timestamp`/`Model`/`usage`), pi native `Cost` (always non-nil, `0.0` when omitted; always `nil` on Claude), and `Subagent`; (b) `reader.go` (`matchPromptItem`, `chooseItem`, `extractWorktreeNames`, `QueuedPromptText` flush order matching `TakeQueued`, `StartNano`) + `opts.PhaseAt` (`R13.AC1`) + `ReadRoles` own `Item`, `ItemSource`, `StartNano`, `Phase`, `Role`, `ItemAttr`, `PhaseAttr`, `ModelAttr` (normalizing `""`/`"-"` to `""`), and `RoleAttr`; (c) enforce the two explicit `R21` invariants beyond `ReadUsage`: skip `"isSidechain": true` in main Claude files (`index == 0`) while keeping `"isSidechain": true` inside `<stem>/subagents/*.jsonl` (`index > 0`), and force `Cost = nil` when `opts.Since != nil` and any non-synthetic Claude assistant response lacks a valid timestamp; (d) never open, stat, lock, create, or modify anything under `state/telemetry/`. Add `TestSessionAttribution_R21_AC1_` through `TestSessionAttribution_R21_AC5_` in `internal/telemetry/sessions/attribution_test.go`: (1) `TestSessionAttribution_R21_AC1_AttributionAndReadUsageDifferential`: verifies `R17.AC9` closed fixture (`X` 0.30, `Y` 0.20, mixed 1.25, total 1.75; after mixed reopen at 2.00 -> mixed 2.00, total 2.50), multi-model `ModelAttr = mixed`, missing model `"-"` -> `AttributionNone`, `RoleAttr` from `team.tsv`, main-file `isSidechain: true` skipping vs sub-agent `isSidechain: true` folding, `QueuedPromptText` flush order after held response, AND a **differential check comparing `ReadAttributed` against `ReadUsage`** across pi and Claude Code fixtures exercising raw uncached `Input`, id-less `toolCall`/`tool_use`, pi outer-vs-inner `Timestamp`, contiguous and non-contiguous multi-line Claude `message.id` where a later line omits `usage` and adds `tool_use` parts, invalid UTF-8 bytes, EOF `cost-state` without `\n`, sub-agents, zero-response exclusion, and `--since`, asserting exact equality on `Responses`, `Tools`, `Output`, `CacheWrite`, `CacheRead`, `Input`, `Models`, `Compactions`, `Started`, `First`, `Last`, and `Cost`; (2) `TestSessionAttribution_R21_AC2_ReadOnlyNoCursorOrNetworkTouch`: verifies zero file/mtime/network side effects with `OTEL_EXPORTER_OTLP_ENDPOINT` set + pre-existing `cursors.json`, and with `state/telemetry/` absent + telemetry disabled; (3) `TestSessionAttribution_R21_AC3_AbsentEmptyUnreadableContextNoGuessing`: absent, empty, and unreadable (`0o000`) `board/events.jsonl` and `team.tsv` on prompts/paths naming `Item X:` and `wt/repo/core/a.go`; (4) `TestSessionAttribution_R21_AC4_SingleItemMultiPhaseSession`: single item `X` across `spec` and `implementation` -> `ItemAttr = {Value, "X"}`, `PhaseAttr = {Mixed}`; (5) `TestSessionAttribution_R21_AC5_UnknownVsZeroVsMixedCosts`: open Claude (`HasCostState: false`, `Cost: nil`), pre-`--since` Claude (including pre-`--since` sub-agent: `HasCostState: true`, `Cost: nil`), untimestamped Claude under `--since` (`HasCostState: true`, `Cost: nil`), closed mixed Claude (`HasCostState: true`, `Cost: *1.25`, `ItemAttr: Mixed`), and pi omitted/`0.00` cost (`HasCostState: false`, `Cost: *0.0` non-nil; Claude per-response `Cost == nil`).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessionAttribution_R21_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessionAttribution_R21_AC1_"
      covers: ["R21.AC1", "NFR11", "C13"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessionAttribution_R21_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessionAttribution_R21_AC2_"
      covers: ["R21.AC2", "NFR11", "C13"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessionAttribution_R21_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessionAttribution_R21_AC3_"
      covers: ["R21.AC3", "NFR11"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessionAttribution_R21_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessionAttribution_R21_AC4_"
      covers: ["R21.AC4", "NFR11"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessionAttribution_R21_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessionAttribution_R21_AC5_"
      covers: ["R21.AC5", "NFR11"]

- [ ] 11. Prove CLI end-to-end cost attribution via `verify-factory.sh`, untouched 0.6.0 parity, and repository quality gates (`R17.AC9`, `R17.AC11`, `R21.AC1`, `NFR1`, `NFR11`, `C6`, `C7`, `C13`, `C14`)
  - Requirements: `R17.AC9`, `R17.AC11`, `R21.AC1`, `NFR1`, `NFR11`, `C6`, `C7`, `C13`, `C14`
  - Design: Verification Plan (Steps 1–5), Testability Matrix (`R17.AC9`, `R17.AC11`, `R21.AC1`), Shared files
  - Notes: Add `TestTelemetryCostAttribution_E2E_VerifyFactory` in `internal/cli/telemetry_cost_attribution_test.go` driving the real worktree CLI binary through `.agents/skills/verify-factory/scripts/verify-factory.sh` against a loopback `127.0.0.1:0` `telemetrytest.Collector` (`FACTORY_OTEL_CAPTURE=metadata`): (1) create fresh sibling `scratch := filepath.Join(tmp, "scratch")` and `evidence := filepath.Join(tmp, "evidence")` under `t.TempDir()`, run `verify-factory.sh launch --worktree <repoRoot> --scratch <scratch>` preserving host `GOCACHE`/`GOPATH` and `verify-factory.sh doctor --scratch <scratch>` asserting exit 0 and `doctor=OK`, and write valid synthetic `board/events.jsonl` steps directly under `<scratch>/round/board/` without starting `agents up` (item `X` transitioning `implementation` -> `review` round 1 -> `fixes`, and item `Y` in `implementation`, matching `internal/board/apply.go:155-161`); (2) place synthetic pi (USD 0.25 `X` first implementation, USD 0.05 `X` post-review `fixes`, USD 0.20 `Y` implementation) and Claude Code (USD 1.25 across `X` and `Y`) sessions under `<scratch>/home` and `<scratch>/claude`, run `verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry export` and `--final` with `HOME=<scratch>/home`, `CLAUDE_CONFIG_DIR=<scratch>/claude`, `OTEL_EXPORTER_OTLP_ENDPOINT=<col.URL>`, `FACTORY_OTEL_CAPTURE=metadata`, `NO_PROXY=127.0.0.1`, and ambient `OTEL_SDK_DISABLED`/`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY` cleared, asserting collector `factory.cost.usd` sums (`X = 0.30`, `Y = 0.20`, `mixed = 1.25` with `factory.cost.attribution = "mixed"` and no `factory.item.id`, `total = 1.75`), zero `factory.cost.estimated_usd` on every Claude Code `gen_ai.chat` span and on every `agent.turn`/`agent.session` span of both CLIs, and pi's `gen_ai.chat` span costs (0.50) already included in `factory.cost.usd` (no double-counting); (3) run offline `verify-factory.sh exec --scratch <scratch> -- bin/factory costs --cwd <scratch>/round --pi-sessions ... --claude-projects ...` (telemetry disabled) asserting the printed `Total` is `$1.75`, and run `sessions.ReadAttributed` wired with `PhaseAt: lifecycle.PhaseResolver(roundDir)` on the same scratch round asserting reconciliation with the collector (`total = 1.75`, `X = 0.30`, `Y = 0.20`, `mixed = 1.25`) and that both of `X`'s pi responses (first `implementation` and post-review `fixes`) resolve via `lifecycle.PhaseResolver` to phase `"implementation"` (matching `internal/board/apply.go:155-161`; never asserting a phase named `"fixes"`) while `state/telemetry/cursors.json` stays byte- and mtime-identical; (4) reopen the mixed Claude Code session at `cost-state` `2.00`, run a fresh CLI `telemetry export --final` (restart #1) asserting only `+0.75` on the `mixed` series with `startTimeUnixNano == previous timeUnixNano` (cumulative `total = 2.50`), run another fresh `telemetry export --final` (restart #2) asserting 0 new points (`total` stays `2.50`), and re-run offline `bin/factory costs` (asserting `Total` is `$2.50`) and `sessions.ReadAttributed` (asserting reconciliation with the collector at `X = 0.30`, `Y = 0.20`, `mixed = 2.00`, `total = 2.50`) while `state/telemetry/cursors.json` stays byte- and mtime-identical; (5) run `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>` and assert `<scratch>` is removed, zero processes survive, and `<evidence>` is preserved. All `*_test.go` deadlines carry `// clock-bound` and zero `time.Sleep` calls appear in the new files. Verify untouched 0.6.0 parity (`TestOtelDocs_R8_AC1..AC5`), `gofmt`, `go vet`, `GOOS=darwin go build`, stdlib-only `go.mod`, and `bash tests/lint.sh` (full `tests/run.sh` runs once at integration).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestTelemetryCostAttribution_E2E_VerifyFactory$", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetryCostAttribution_E2E_VerifyFactory"
      timeout: 5m
      covers: ["R17.AC9", "R17.AC11", "R21.AC1", "NFR11", "C14"]
    - command: ["sh", "-c", "test -f internal/cli/telemetry_cost_attribution_test.go && go test -count=1 -v -run '^TestOtelDocs_R8_AC' ./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R8_AC5_OfflineNoPython"
      covers: ["C13"]
    - command: ["sh", "-c", "test -f internal/telemetry/sessions/attribution.go && test -f internal/telemetry/sessions/attribution_test.go && test -f internal/cli/telemetry_cost_attribution_test.go && out=$(gofmt -l internal/telemetry/otlp.go internal/telemetry/metrics_state_test.go internal/telemetry/lifecycle/sample.go internal/telemetry/lifecycle/response_test.go internal/telemetry/sessions/state.go internal/telemetry/sessions/reader.go internal/telemetry/sessions/export.go internal/telemetry/sessions/attribution.go internal/telemetry/sessions/attribution_test.go internal/cli/telemetry_bridge.go internal/cli/telemetry_cost_attribution_test.go) && test -z \"$out\" && go vet ./internal/telemetry/... ./internal/cli/... ./cmd/factory && GOOS=darwin go build -o /dev/null ./cmd/factory && ! grep -qE '^require([[:space:]]|\\()' go.mod && { grep -rn 'time\\.Sleep' internal/telemetry/sessions/attribution.go internal/telemetry/sessions/attribution_test.go internal/cli/telemetry_cost_attribution_test.go; rc=$?; test \"$rc\" -eq 1; } && echo 'cost-attribution gates ok'"]
      expect_output: "cost-attribution gates ok"
      covers: ["NFR1", "C6"]
    - command: ["sh", "-c", "test -f internal/cli/telemetry_cost_attribution_test.go && bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["C6", "C7"]
