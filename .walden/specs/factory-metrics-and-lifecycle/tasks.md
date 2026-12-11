---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T20:45:51Z
last_modified: 2026-12-11T21:13:26Z
approved_fingerprint: sha256:4b75be836a7e03586bdc8ba29c492e77b65c76d35030500db68e4127d6134a48
source_design_approved_at: 2026-12-11T20:01:50Z
source_design_fingerprint: sha256:356cded0bdf280daabc7de8160cd76ea6fccd6a2f1920b7bfc746a757c6f1529
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation.** Stage 4 (`go-lifecycle-and-daemon`) adds ONLY a new stdlib-only subpackage `internal/telemetry/lifecycle/` (`state.go`, `events.go`, `sample.go`, `daemon.go`, and `*_test.go`) and one new CLI registration file `internal/cli/telemetry_daemon.go` (+ `internal/cli/telemetry_daemon_test.go`). Zero existing files of `command-registration` (M), `otel-core-and-exporter` (X), `internal/board`, `internal/round`, `internal/status`, `internal/agents/telemetry.go`, `internal/closing/telemetry.go`, `scripts/telemetry*.py`, `tests/lifecycle.test.sh`, `references/running.md`, `SKILL.md`, or `CHANGELOG.md` are modified. Standard library only (`go.mod` has no `require`).
- **Test naming and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestLifecycle_R<n>_AC<m>_<ShortName>` (in `./internal/telemetry/lifecycle`) or `TestTelemetryDaemon_R<n>_AC<m>_<ShortName>` (in `./internal/cli`), verified with `go test -count=1 -v -run '^Test..._R<n>_AC<m>_'` matching `--- PASS: Test..._R<n>_AC<m>_`. Expected values are independent hand-worked literals and independent `crypto/sha256` computations (using integer `formatSec6`), never computed by the code under test.
- **Offline, isolated, zero sleeps.** Every test clears ambient `OTEL_*`/`FACTORY_OTEL_CAPTURE`/`HERDR_ENV`/proxy variables (`NO_PROXY=127.0.0.1`), writes only to `t.TempDir()`, binds only to `127.0.0.1` via `telemetrytest.Collector`, injects `Now`/`After`/`LookupEnv`/`StatusRead`/`StatusOpts` (`Herdr`/`DiskFree`), never calls `time.Sleep`, and marks any real deadline constant with `// clock-bound`.
- **Post-item-E survival.** Every `Verification:` command below is portable and survives item E's deletion of `scripts/telemetry*.py` and `tests/lifecycle.test.sh` (no proof runs `tests/lifecycle.test.sh` or `scripts/telemetry.py`). Before closing `implementation`, the implementer also runs `bash tests/lifecycle.test.sh` to confirm the legacy Bash suite stays green while Python remains; full `tests/run.sh` runs once at integration.
- **Standalone without S.** L builds and passes all 103 criteria without importing `internal/telemetry/sessions`. Once S and L meet at integration, the 12-line bridge `internal/cli/telemetry_lifecycle_sessions.go` wires `sessions.RegisterPhaseResolver(lifecycle.PhaseResolver)` and `sessions.RegisterResponseMetricsHook(...)` via direct struct conversion `lifecycle.ClaudeCostSnapshot(*ended)`.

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
