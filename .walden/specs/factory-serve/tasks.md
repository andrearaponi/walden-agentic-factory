---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-14T19:38:26Z
last_modified: 2026-12-14T19:38:26Z
approved_fingerprint: sha256:15771f9e36f6b4c66642620ef0f0c7cbbc11db9c77a23672898e035447c76dcb
source_design_approved_at: 2026-12-14T18:34:43Z
source_design_fingerprint: sha256:a938eb06d55859ffaa0ed629b894e28678de25cb1aa3d4997331c2dc47ed27af
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation.** Core code lives in `internal/serve/` (`lock.go`, `lifecycle.go`, `watch.go`, `run.go`, `watch_test.go`, `run_test.go`, `lifecycle_test.go`) and `internal/cli/` (`serve.go`, `serve_test.go`), plus `R6` skill documentation updates in `SKILL.md`, `references/running.md`, `README.md`, and `assets/factory/PLAN.md`. Standalone commands (`factory telemetry daemon`, `factory telemetry stop`, `factory wait`, `factory notify`), `tests/lint.sh`, and `CHANGELOG.md` stay untouched (`NFR7`, `C2`, `C6`). Standard library only (`go.mod` keeps zero `require` directives, `NFR1`).
- **Dependency prerequisite.** `factory-metrics-and-lifecycle` (item L) implementation is merged into this worktree, supplying `internal/telemetry/lifecycle` (`RunLoop`, `LoopOptions`, `LiveSampleOptions`, `ErrDaemonAlreadyRunning`) (`C1`).
- **Round-0 findings (`0.1`–`0.13`) and reviewer notes carried forward.**
  - `R1.AC4` (`0.1`, `0.9`, reviewer ordering note): fake `herdr` writes its PID file atomically (`printf '%d\n' "$$" > "$pid.tmp" && mv "$pid.tmp" "$pid"`) before executing `exec sleep 60` so `exec.CommandContext`'s kill reaps the recorded PID directly. Order A waits for BOTH `<-Started` on `telemetrytest.Collector` AND the fake `herdr` PID file to appear before sending `SIGTERM`/`SIGINT`, then waits for `kill(pid, 0) == ESRCH` before closing `Release` (proving `factory serve` entered shutdown while the HTTP batch was still blocked), then asserts committed `state/telemetry/cursors.json` offset and/or `state/telemetry/lifecycle.json` `last_seq`, `tree.roots_sent == false`, `tree.final == false`, `state/telemetry/last.json` `ok == true`, and zero `factory.round`/`factory.item` roots at the collector. Order B runs with `telemetrytest.Collector` unblocked (no held `Release` barrier) and sends `SIGTERM`/`SIGINT` immediately after reading the startup stdout line.
  - `R5.AC5` (`0.2`): two separate runs with real `notify.Send` (`Deps.Notify == nil`): Run 1 non-silent (`FACTORY_NOTIFY_SILENT` unset, `HERDR_ENV=1`, failing `Herdr` + failing `Desktop`) verifying `NotifySound`, `OSAScript`, and `NotifySend` each called and failed; Run 2 silent (`FACTORY_NOTIFY_SILENT=1`) verifying zero external calls.
  - `R2.AC3` (`0.3`): control OTel env via `t.Setenv`/`os.Unsetenv` with real `notify.Send` (`Deps.Notify == nil`) so neither `serve.Run` nor `notify.Send` -> `spool.EmitLog` creates `state/telemetry/`.
  - Signal arming (`0.4`): both `internal/cli/serve.go` and `serve.Run` install buffered `signal.Notify(own, syscall.SIGTERM, syscall.SIGINT)` + `defer signal.Stop(own)` when `Signals == nil` before `AcquireLock` and printing stdout, with a dedicated signal-watcher goroutine immediately calling `cancelRun()`.
  - `telDone` & `RunLoop` errors (`0.5`): clear `telDone = nil` on receive, guard shutdown with `if telDone != nil { <-telDone }`, skip `serve-watch.json` on `ErrDaemonAlreadyRunning` refusal, and warn-and-keep-watches-running on unexpected `RunLoop` errors.
  - Herdr goroutine cleanup (`0.6`, `0.13`, reviewer note): `defer agentCancel()` inside `watchAgent`; exit `watchAgent` immediately on moved pane (`agent.PaneID != pane`) so no busy-spin occurs; `reconcilePanes` cleans both `runners` and `agentStopped` on removal or pane change; `R3.AC10` asserts zero stall notifications for failed agents (`watch.Lose`) and zero further Herdr calls on subsequent ticks.
  - Coverage & CLI wiring (`0.7`, `0.8`, `0.10`, `0.11`, `0.12`): `R2.AC4` covers both collector 503 and failing live sample (`FACTORY_LOW_DISK_GB=abc` -> `1`); `R3.AC3` covers all 6 resets (`working`, `unknown`, `step.done`, `step.blocked`, `step.paused`, `item.assigned` reassignment); `R3.AC12` and `R4.AC10` are proven end-to-end through `serve.Run` calling `watch.Log(state, LastResumeSeq(events), now)` as well as pure `WatchState`; `R2.AC2` has a dedicated CLI proof (`TestServeCLI_R2_AC2_`) against a standalone daemon; `internal/cli/serve.go` clamps positive sub-nanosecond (`1e-12` -> `1ns`) and huge (`1e30` -> `math.MaxInt64`) floats for BOTH `--interval` and `--sample-interval`, and Task 4 proves custom CLI flags and `Env` seams reach `serve.Run`.
- **Ambient environment scrubbing (`0.13`).** Every test in `internal/serve/run_test.go` and `internal/cli/serve_test.go` (including child processes spawned for compiled `factory serve`) scrubs ambient `HERDR_PANE_ID`, `HERDR_ENV`, `OTEL_*`, `FACTORY_OTEL_CAPTURE`, `FACTORY_NOTIFY_SILENT`, and `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY` (setting `NO_PROXY=127.0.0.1` where needed) so tests pass identically inside an agent Herdr pane.
- **Test naming, injected clocks, and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated test (`TestServeLock_R<n>_AC<m>_`, `TestServeWatch_R<n>_AC<m>_`, `TestServe_R<n>_AC<m>_`, or `TestServeCLI_R<n>_AC<m>_`) verified with `-count=1 -v` matching `--- PASS: <prefix>`. All time-dependent tests inject `Now`/`After` with zero whole-second sleeps (`NFR1`). Full `tests/run.sh` runs once at integration (`C5`).
- **Revision `startup-race` (2026-12-14) — shared files, test-harness notes, and proof costs.**
  - *Shared files & merge order (`C6`):* **H (`factory-status`, Queue #1) merges first before S (Queue #3).** S edits ONLY `internal/serve/run.go`, `internal/serve/run_test.go`, and `internal/cli/serve_test.go`, and NEVER edits `internal/serve/watch.go`, `internal/serve/watch_test.go` (owned by H), `internal/serve/lock.go`, `internal/serve/lifecycle.go`, `internal/cli/serve.go`, `internal/agents/*` (write-before-start pane registration order preserved), `SKILL.md`, `references/*`, `assets/*`, `README.md`, or `CHANGELOG.md`.
  - *Test-harness watchpoints from design round 0:* (1) `startHarness` (`internal/serve/run_test.go:158-163`) leaves `h.herdr == nil` when `deps.Herdr` is a custom `herdr.Client` wrapper rather than `*herdrtest.Fake`, so `TestServe_R3_AC13_AgentsUpAndAddStartupRace` waits on the underlying `fk.Waiting(name)` / `fk.Blocked(name)` ONLY when a retry `AgentGet` actually occurred (`len(serveClient.about(name)) > 1`, recording a missing retry with non-fatal `t.Errorf` rather than `t.Fatalf` so disabling `if ans.initial {` still advances `--stall` and fails at the `state/notifications.log` assertion naming `stall alert` without a 5-second timeout); (2) `internal/agents/agents.go:298-308` prunes `state/panes.tsv` rows absent from `client.Agents(ctx)` during `agents.Up`, so include the unaffected agent (e.g. `wf-rev`) in `fk.List` when verifying unaffected-agent alerts during retries; (3) `herdrtest.Fake.NotFound` (`internal/herdr/herdrtest/fake.go:151`) sets `missing = true` without clearing `failing = true`, so `R3.AC17` subcase (c) drives `EmptyResponse` through a `scriptedHerdr` wrapper (or calls `Set` before `NotFound`) so the delayed re-add genuinely returns `herdr.ErrNotFound`. Never touch the live service or real Herdr; mark every non-waited `time.(Second|Minute|Hour)` literal in `*_test.go` with `// clock-bound`.
  - *Proof costs and end-to-end proof:* Task 9 runs fast inner-loop controlled-clock `-race` Go tests (`< 1 s` each, zero whole-second sleeps). Task 10 is the end-to-end real-process proof (`TestServeCLI_R3_AC13_StartupRaceRealProcess` driving compiled `./cmd/factory serve`, `agents up`, and `agents add tester` with a deterministic fake `herdr` barrier and `SIGTERM`, ~3–5 s, `timeout: 5m`, plus real-process regression, `./internal/agents`, `./internal/closing`, hygiene, and `tests/lint.sh`, `timeout: 5m`). Task 11 runs the portable disposable-copy proof-sensitivity check (~3–5 s, `timeout: 5m`). Both `TestServe_R3_AC13_AgentsUpAndAddStartupRace` and `TestServeCLI_R3_AC13_StartupRaceRealProcess` are directly runnable under repeated stress runs at code review.

- [x] 1. Implement single-instance locking (`internal/serve/lock.go`) and pure watch state machine (`internal/serve/watch.go`, `internal/serve/watch_test.go`)
  - Requirements: `R1.AC3`, `R3.AC2`, `R3.AC3`, `R3.AC6`, `R3.AC11`, `R3.AC12`, `R4.AC2`, `R4.AC5`, `R4.AC7`, `R4.AC9`, `R4.AC10`, `NFR1`, `NFR5`, `C2`, `C3`
  - Design: Architecture ("Package layout", "Single-instance locking and startup", "Watch state, open merge requests, and persistence"), Verification Plan
  - Notes: Create `internal/serve/lock.go` (`AlreadyRunningError`, `DaemonRunningError`, `ServeLock`, `AcquireLock` checking `state/` directory first then non-blocking `LOCK_EX|LOCK_NB` on `state/serve.lock` and atomic `state/serve.pid` write, `ServeLock.Release` with PID-checked removal, `ReadServePID`, `WriteAtomic` via unique temp + `Sync` + `Close` + `Rename`). Create `internal/serve/watch.go` (`WatchState` schema `version: 1`, `AgentWatch`, `Spell`, `MergeKey`, `OpenMerge`, `Alert`, `AlertMessage(a, zone)`, `OpenMerges(events, state)` computing `lastAssigned[item]` from `events`, `LastResumeSeq(events)`, `NewWatchState`, strict `ReadWatchState` with `DisallowUnknownFields` + EOF + field validation, `MarshalWatchState`, `Observe`, `Lose`, `Log`, `Due` enforcing `open := state.Status == "open"` and pruning `a.Spell.Steps` for steps no longer `working`, and `MarkNotified`). Add `internal/serve/watch_test.go` covering:
    - `R1.AC3`: stale PID in `state/serve.pid` with unlocked `state/serve.lock` overwritten with current PID and cleaned up on `Release()`.
    - `R3.AC2`: free without open step, free holding `blocked`/`paused` steps, and `working`/`blocked`/`unknown`/`gone` holding working step each produce 0 alerts.
    - `R3.AC3` (finding `0.7`): all 6 mid-spell reset paths before `--stall` (`working` 1 m -> `idle`, `unknown` -> `idle`, `step.done`, `step.blocked`, `step.paused`, and `item.assigned` reassignment to another agent then back), asserting 0 alerts at minute 45 and fresh alert `--stall` after re-entering stalled state.
    - `R3.AC6`: one free agent holding `B design` (20:30) and `C requirements` (20:40) produces 2 independent `AlertStall` items naming each scope and step.
    - `R3.AC11`, `R4.AC9`: both `round.hold` and `round.closed` suppress stall, blocking-question, and merge-request alerts.
    - `R3.AC12`, `R4.AC10`: after 90 m `round.hold` followed by `round.resume`, stall/question/merge alerts are suppressed at resume and `+limit-1m` and fire at `+limit` after observing resume; persisted `Resumed`/`Floor` does not shift on restart.
    - `R4.AC2`: non-blocking question open 90 m and blocking question answered at 20 m produce 0 alerts.
    - `R4.AC5`: three open merge requests closed before `--merge-age` by `merge.done`, `item.assigned`, and `item.dropped` respectively produce 0 alerts.
    - `R4.AC7`: after notifying `(B, walden-factory, seq1)`, appending `item.assigned` for `B` and new `merge.requested` (`seq2`) creates a distinct open merge request that notifies after `--merge-age`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeLock_R1_AC3_", "./internal/serve"]
      expect_output: "--- PASS: TestServeLock_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeWatch_R3_AC2_", "./internal/serve"]
      expect_output: "--- PASS: TestServeWatch_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeWatch_R3_AC3_", "./internal/serve"]
      expect_output: "--- PASS: TestServeWatch_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeWatch_R3_AC6_", "./internal/serve"]
      expect_output: "--- PASS: TestServeWatch_R3_AC6_"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeWatch_R3_AC11_", "./internal/serve"]
      expect_output: "--- PASS: TestServeWatch_R3_AC11_"
      covers: ["R3.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeWatch_R3_AC12_", "./internal/serve"]
      expect_output: "--- PASS: TestServeWatch_R3_AC12_"
      covers: ["R3.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeWatch_R4_AC2_", "./internal/serve"]
      expect_output: "--- PASS: TestServeWatch_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeWatch_R4_AC5_", "./internal/serve"]
      expect_output: "--- PASS: TestServeWatch_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeWatch_R4_AC7_", "./internal/serve"]
      expect_output: "--- PASS: TestServeWatch_R4_AC7_"
      covers: ["R4.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeWatch_R4_AC9_", "./internal/serve"]
      expect_output: "--- PASS: TestServeWatch_R4_AC9_"
      covers: ["R4.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeWatch_R4_AC10_", "./internal/serve"]
      expect_output: "--- PASS: TestServeWatch_R4_AC10_"
      covers: ["R4.AC10"]

- [x] 2. Implement `serve.Run` watch loop, dynamic Herdr goroutines, log resilience, and notifier delivery (`internal/serve/run.go`, `internal/serve/run_test.go`)
  - Requirements: `R3.AC1`, `R3.AC4`, `R3.AC5`, `R3.AC7`, `R3.AC8`, `R3.AC9`, `R3.AC10`, `R3.AC12`, `R4.AC1`, `R4.AC3`, `R4.AC4`, `R4.AC6`, `R4.AC8`, `R4.AC10`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `NFR4`, `NFR5`, `NFR6`, `C3`, `C5`
  - Design: Architecture ("Telemetry export loop and signal coordination", "Event-log reading, dynamic Herdr watches, and non-interference", "Testability seams"), Failure Modes And Tradeoffs, Verification Plan
  - Notes: Create `internal/serve/run.go` implementing `Config`, `Deps`, and `Run(ctx, cfg, deps)`: arm buffered `signal.Notify(SIGTERM, SIGINT)` when `deps.Signals == nil` before `AcquireLock` and start dedicated signal-watcher goroutine calling `cancelRun()` (`0.4`); check telemetry settings and launch `deps.RunTelemetry` (default `lifecycle.RunLoop`) goroutine with safe `telDone = nil` draining (`0.5`); read `board/events.jsonl` strictly read-only via `eventlog.Log.Read()` with once-per-fault warning and instant repair detection (`R5.AC3`), and call `watch.Log(state, LastResumeSeq(events), now)` on every healthy log iteration before `watch.Due(...)` (`0.10`); reconcile `state/panes.tsv` via `round.Folder.Panes()` cleaning both `runners` and `agentStopped` on removal or pane change (`0.6`); run per-agent `watchAgent` goroutines with `defer agentCancel()`, single `AgentGet` + `24h` `AgentWait` loop (`ErrTimeout` silent retry, immediate exit on moved pane `agent.PaneID != pane` to avoid busy-spin per `0.6`, global `notInstalled` vs per-agent failure isolation); deliver alerts via `deps.Notify` (default `notify.Send` with `Stdout: io.Discard`, `Stderr: deps.Stderr`) and persist `state/serve-watch.json` atomically on every notification and clean shutdown. Add `internal/serve/run_test.go` (scrubbing ambient `HERDR_PANE_ID`, `HERDR_ENV`, `OTEL_*`, `FACTORY_NOTIFY_SILENT`, and proxy env vars per `0.13`) with injectable manual clock (`Now` + fake `After`), `herdrtest.Fake`, and `t.TempDir()`:
    - `R3.AC1`, `R3.AC4`, `R3.AC5`: item `A design` at 20:41 local (`--stall 45` and `--stall 2`) and round step `test`; `done` (300) -> notify -> +90 m -> `done->idle` (301) -> clean shutdown & restart -> 0 extra notifications; `idle->done` (302) and reassignment to `A tasks` each re-notify after `--stall`.
    - `R3.AC7`–`R3.AC10`: 3 working agents across 60 m injected clock -> exact 6 calls (1 `agent get` + 1 `agent wait` each), 0 `agent list`; dynamic `panes.tsv` append -> watched & notifies; dynamic `panes.tsv` remove -> `AgentWait` canceled (`Blocked == false`) & 0 notifications (plus pane A -> pane B update clears `agentStopped` and re-watches per `0.6`); `R3.AC10` (`0.6`, `0.13`): `exec.ErrNotFound` global warning and per-agent `Fail("wf-spec")` warning keep `wf-rev` (per-agent) and `R4` (both) running, explicitly assert `wf-spec` produces 0 stall notifications even while holding an open working step past `--stall` (killing a missing `watch.Lose` call) and receives 0 further Herdr calls on subsequent ticks, plus moved-pane exit without hot loop.
    - `R3.AC12`, `R4.AC10` (finding `0.10`): drive `serve.Run` directly against real `board/events.jsonl` across `item.assigned` / `question.asked` / `merge.requested` -> `round.hold` (90 m) -> `round.resume`, asserting 0 notifications at resume and `+limit-1m`, notifications delivered at `+limit` after `serve.Run` observes `round.resume` (killing any mutation omitting `watch.Log(state, LastResumeSeq(events), now)` from `serve.Run`), and clean restart preserving persisted `Resumed`/`Floor`.
    - `R4.AC1`, `R4.AC3`, `R4.AC4`, `R4.AC6`, `R4.AC8`: blocking question #4 (item `A`, `operator`) and round-level blocking question (omits item) at `--question-age 30` and `--question-age 5`; at-most-once across +90 m and restart; open merge request `B` (`walden-factory`) at `--merge-age 30`/`10` and independent two-repo item `M`; re-checked `merge.requested` + restart produces 0 extra notifications; direct log evaluation with missing `state/panes.tsv` and `state/cursors/` makes 0 Herdr calls.
    - `R5.AC1`–`R5.AC5`: valid atomic `state/serve-watch.json` with 0 `.tmp.*` files; corrupt `{{` and schema-invalid `{"version":99}` warn once naming `state/serve-watch.json`, recover, overwrite validly, and restart warning-free; missing/empty/cut/corrupt/repaired `board/events.jsonl` stays alive, warns once per fault naming `board/events.jsonl`, and delivers alerts once valid; bytes & `ModTime` of `board/events.jsonl`, `board/STATUS.md`, and `state/cursors/` unchanged across both telemetry-enabled and disabled runs; `R5.AC5` split into two separate runs (`0.2`) with real `notify.Send` (`Deps.Notify == nil`): Run 1 non-silent (`FACTORY_NOTIFY_SILENT` unset, `t.Setenv("HERDR_ENV", "1")`, failing `Herdr` + failing `Desktop`) asserting `NotifySound`, `OSAScript`, and `NotifySend` each called once and failed, 1 log line, liveness, and 0 repeats; Run 2 silent (`t.Setenv("FACTORY_NOTIFY_SILENT", "1")`) asserting 0 external calls, 1 log line, liveness, and 0 repeats.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R3_AC1_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R3_AC4_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC4_"
      covers: ["R3.AC4", "NFR5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R3_AC5_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R3_AC7_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC7_"
      covers: ["R3.AC7", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R3_AC8_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC8_"
      covers: ["R3.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R3_AC9_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC9_"
      covers: ["R3.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R3_AC10_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC10_"
      covers: ["R3.AC10", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R3_AC12_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC12_"
      covers: ["R3.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R4_AC1_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R4_AC3_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R4_AC4_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R4_AC6_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R4_AC6_"
      covers: ["R4.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R4_AC8_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R4_AC8_"
      covers: ["R4.AC8", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R4_AC10_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R4_AC10_"
      covers: ["R4.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R5_AC1_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R5_AC2_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R5_AC3_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R5_AC4_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R5_AC5_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R5_AC5_"
      covers: ["R5.AC5"]

- [x] 3. Prove telemetry export loop integration, daemon exclusion, disabled no-touch, and failure resilience (`internal/serve/run_test.go`)
  - Requirements: `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `NFR3`, `C1`, `C4`
  - Design: Architecture ("Telemetry export loop and signal coordination"), Failure Modes And Tradeoffs, Verification Plan
  - Notes: Add telemetry integration tests in `internal/serve/run_test.go` using `telemetrytest.NewCollector(t)` on `127.0.0.1`, clearing ambient `OTEL_*`/proxy vars, and wiring L's real `lifecycle.RunLoop`:
    - `R2.AC1`: telemetry enabled -> `state/telemetry/daemon.lock` held, `state/telemetry/daemon.pid` equals current PID, `telemetry.FormatStatus` prints `daemon: running (pid <N>)`, live sample runs at startup and every `--sample-interval`, and export runs every `--interval` on injected clock delivering appended event-log records and live samples to collector.
    - `R2.AC2`: (1) external `flock` holder on `state/telemetry/daemon.lock` with readable PID and with unreadable/missing `daemon.pid` -> returns `*DaemonRunningError` naming PID/`unknown` and `factory telemetry stop`, removes `state/serve.pid`, releases `state/serve.lock`, leaves holder undisturbed; (2) `Deps.RunTelemetry` returning `lifecycle.ErrDaemonAlreadyRunning` (simultaneous race) -> cleans up `serve.pid`/`serve.lock`, skips `serve-watch.json`, returns `*DaemonRunningError` without deadlocking `telDone` (`0.5`); (3) `Deps.RunTelemetry` returning an unexpected non-`ErrDaemonAlreadyRunning` error -> warns on stderr, keeps watches running, and shuts down cleanly without deadlocking `telDone` (`0.5`).
    - `R2.AC3` (finding `0.3`): Run 1 with OTel env vars cleared (`t.Setenv`/`os.Unsetenv`) and no endpoint in `factory.env`; Run 2 with endpoint in `factory.env` + `t.Setenv("OTEL_SDK_DISABLED", "true")`; both with `t.Setenv("FACTORY_NOTIFY_SILENT", "1")`, real `notify.Send` (`Deps.Notify == nil`), listening `telemetrytest.Collector`, and due watch alert -> `state/telemetry/` stays absent in both runs (neither `serve.Run` nor `notify.Send` -> `spool.EmitLog` creates it), 0 HTTP requests at collector, and `state/notifications.log` records the alert.
    - `R2.AC4` (finding `0.7`): Run 1 with collector returning 503 during startup and watch threshold then switching to 200 -> failure logged in `state/telemetry/daemon.log`, watch alert fires on time during 503, pending records delivered after 200; Run 2 with `Deps.LookupEnv` returning `FACTORY_LOW_DISK_GB=abc` on tick 1 then `1` on tick 2 -> sample failure logged in `daemon.log`, watch alert fires on time during failure, recovered sample delivered on tick 2.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R2_AC1_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R2_AC2_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R2_AC3_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R2_AC3_"
      covers: ["R2.AC3", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServe_R2_AC4_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R2_AC4_"
      covers: ["R2.AC4"]

- [x] 4. Wire self-registering `factory serve` CLI command and real-process lock/signal proofs (`internal/cli/serve.go`, `internal/cli/serve_test.go`)
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R2.AC2`, `NFR2`, `NFR7`, `C1`, `C2`, `C5`
  - Design: Architecture ("Command line", "Boundaries and shared files with other Queue items", "Telemetry export loop and signal coordination"), Verification Plan
  - Notes: Create `internal/cli/serve.go` registering `serve` via `register(...)` (`Roles: []string{assistant}`, `Example: "factory serve"`, `Args: [2]int{0, 0}`, unset `Order`/`HelpOrder`), validating `--interval`/`--sample-interval` (finite float `> 0`, clamping huge floats `>= math.MaxInt64/time.Second` to `math.MaxInt64` and sub-nanosecond positive floats to `time.Nanosecond` per `0.8`, `0.12`) and `--stall`/`--question-age`/`--merge-age` via `c.number(..., 1440)`, enforcing `c.caller("serve")`, arming buffered `signal.Notify(own, syscall.SIGTERM, syscall.SIGINT)` + `defer signal.Stop(own)` when `c.Env.Signals == nil` before calling `serve.Run` (`0.4`), and translating refusal errors (`*serve.AlreadyRunningError`, `*serve.DaemonRunningError`, missing `state/`) to `Refuse(...)` (exit 1). Add `internal/cli/serve_test.go` compiling `./cmd/factory` into `t.TempDir()` (scrubbing `HERDR_PANE_ID`, `HERDR_ENV`, `OTEL_*`, `FACTORY_NOTIFY_SILENT`, and proxy vars in all child and `cli.Main` envs per `0.13`):
    - `R1.AC1`: compiled `factory serve` prints `serve: running (pid <N>)`, holds `state/serve.lock`, writes PID to `state/serve.pid`, stays running until `SIGTERM`, and with telemetry enabled makes `factory telemetry status` print `daemon: running (pid <N>)`.
    - `R1.AC2`: second compiled `factory serve` while first holds `state/serve.lock` (both with readable `serve.pid` and with missing/unreadable `serve.pid`, and also when first holds both `serve.lock` and `daemon.lock`) exits 1, names first PID/`unknown` and `kill <pid>` on stderr, leaves `serve.pid` unchanged, and leaves first process alive.
    - `R2.AC2` (finding `0.11`): compiled `factory serve` (and `cli.Main("serve")`) started while a standalone `factory telemetry daemon` (and a second check with unreadable/missing `daemon.pid`) holds `state/telemetry/daemon.lock` exits 1 (not 0 or 2), names the daemon PID (or `unknown`) and `factory telemetry stop` on stderr, leaves `state/serve.pid` absent and `state/serve.lock` unlocked, and leaves the standalone daemon running undisturbed.
    - `R1.AC4` (`0.1`, `0.4`, `0.9`, reviewer ordering note, stress-testable under load): compiled `factory serve` with watched agents using a portable POSIX fake `herdr` on `PATH` that writes its PID file atomically (`printf '%d\n' "$$" > "$pid.tmp" && mv "$pid.tmp" "$pid"`) before running `exec sleep 60`, and `telemetrytest.Collector`. Provoke both `SIGTERM` and `SIGINT`, and provoke both independent event orders: (order A) with `Collector` holding an in-flight export batch (`Started`/`Release`), wait for BOTH `<-Started` AND the fake `herdr` PID file to appear, THEN send signal, wait for fake `herdr` child PID to exit (`ESRCH`), THEN close `Release`; (order B) with `Collector` unblocked (no held `Release` barrier), send signal immediately after reading the startup line from stdout. Assert exit 0, all fake `herdr` children `ESRCH`, in-flight export committed in order A (`state/telemetry/cursors.json` offset and/or `state/telemetry/lifecycle.json` `last_seq` advanced, `tree.roots_sent == false`, `tree.final == false`, `state/telemetry/last.json` `ok == true`, zero `factory.round`/`factory.item` roots at collector), valid `state/serve-watch.json`, `serve.pid` and `daemon.pid` absent, and both `serve.lock` and `daemon.lock` unlocked.
    - `R1.AC5`: `cli.Main("serve")` from `wf-spec`'s pane, from a foreign pane (fake Herdr), and as assistant in a folder without `state/` each exit 1 naming `wf-spec`, `state/panes.tsv`, or `state/` with zero files created or modified.
    - `R1.AC6`: `cli.Main("serve", "--help")` exits 0 with `usage: factory serve` on stdout and zero files touched.
    - `R1.AC7` (`0.8`, `0.12`): `--interval 0`, `--interval nan`, `--interval inf`, `--sample-interval -1`, `--stall 0`, `--question-age 1441`, `--merge-age 0`, `--unknown`, and extra positional argument each exit 2 with usage on stderr and zero files touched; assert parsed `serve.Config` durations for ALL four float clamps (`--interval 1e-12` == `1ns`, `--sample-interval 1e-12` == `1ns`, `--interval 1e30` == `math.MaxInt64`, `--sample-interval 1e30` == `math.MaxInt64`); and run `cli.Main("serve", "--stall", "2", "--question-age", "5", "--merge-age", "10", "--interval", "3", "--sample-interval", "12", ...)` with injected `Env.Now`, `Env.After`, `Env.Zone`, `Env.Herdr`, `Env.Notify`, and `Env.Signals` proving custom thresholds and `Env` seams reach `serve.Run` (firing stall at 2 m, blocking question at 5 m, and merge request at 10 m with local time formatted in `Env.Zone`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R2_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC4_"
      covers: ["R1.AC4", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC7_"
      covers: ["R1.AC7"]

- [x] 5. Run end-to-end feature scenario, race checks, registration contract, cross-platform build, and repository gates
  - Requirements: `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `NFR6`, `NFR7`, `C1`, `C2`, `C3`, `C4`, `C5`, `C6`
  - Design: Verification Plan, Requirement Coverage
  - Notes: Verify all `internal/serve` and `TestServeCLI_*` tests plus M's 0.6.0 registration contract under `-race`, confirm clean `gofmt`, `go vet`, macOS cross-build, zero `require` in `go.mod`, and `tests/lint.sh`, and confirm zero edits to other commands, legacy Python scripts, docs, or `CHANGELOG.md` (`C2`, `C6`). Full `tests/run.sh` runs once at integration on the merged tree (`C5`).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "./internal/serve/..."]
      expect_output: "--- PASS: TestServe_R5_AC5_"
      covers: ["NFR1", "NFR3", "NFR4", "NFR5", "NFR6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^(TestServeCLI_.*|TestCommandRegistration_060Contract|TestCommands_R11_AC4_HelpWithExamples|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun)$", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC4_"
      covers: ["NFR2", "NFR7"]
    - command: ["sh", "-c", "test -f internal/serve/run.go && test -f internal/cli/serve.go && test -f internal/cli/serve_test.go && test -z \"$(gofmt -l ./internal/serve ./internal/cli)\" && go vet ./internal/serve/... ./internal/cli/... && GOOS=darwin go build -o /dev/null ./cmd/factory && ! grep -q '^require' go.mod && bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["NFR1", "NFR7"]

- [x] 6. Implement detached startup (`StartDetached`) and bounded stop (`Stop`) in `internal/serve` (`revision agents-up-serve`)
  - Requirements: `R1.AC8`, `R1.AC9`, `R1.AC10`, `R1.AC11`, `R1.AC12`, `R1.AC13`, `NFR1`, `NFR2`, `NFR3`, `NFR7`, `C2`, `C4`
  - Design: Architecture ("Package layout", "Detached startup and clean stop", "Testability seams"), Options Considered (5), Verification Plan
  - Notes: Extend `internal/serve/lock.go` with `ErrServeAlreadyRunning`, strictly read-only `ProbeServe(stateDir string) bool` (`os.O_RDONLY` + `Flock(LOCK_EX|LOCK_NB)` retrying `EINTR`, never creating `state/` or `state/serve.lock`), `RemoveServePID(stateDir string, expectedPID int)`, and `tryLockServe(stateDir string, create bool)`. Create `internal/serve/lifecycle.go` defining `StartOptions` (with `ReapGrace`, default `2s`), `StartDetached`, `StopOptions`, and `Stop`:
    - `StartDetached`: validate `state/` exists as a directory without creating it (`R1.AC5`); probe `tryLockServe(stateDir, false)` — on `ErrServeAlreadyRunning` return `serve: already running (pid <N|unknown>)\n`, `nil` (`R1.AC9`); on `err == nil` immediately unlock (`LOCK_UN`) and close the fd BEFORE spawning; ignore `fs.ErrNotExist`; return any other error (e.g. `EACCES`). When telemetry is enabled, probe `telemetry.ProbeDaemon` read-only and return `*DaemonRunningError` if held; when disabled, never touch `state/telemetry/`. Open `state/serve.log` (`O_WRONLY|O_APPEND|O_CREATE`, `0o644`), build foreground child argv (`serve --factory <absFactory>` plus valid positive `--interval`/`--sample-interval` and `>= time.Minute` `--stall`/`--question-age`/`--merge-age`, omitting `<= 0` or sub-minute values), set `cmd.Stdin = nil`, `cmd.Stdout = logFile`, `cmd.Stderr = logFile`, `cmd.Env` = `os.Environ()` with `HERDR_PANE_ID` stripped (preserving `HERDR_ENV` and all other vars), `cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}`, and close parent's `logFile`. Poll checking `ReadServePID(stateDir) == childPID && ProbeServe(stateDir)` (and `telemetry.ReadPID == childPID && telemetry.ProbeDaemon` when enabled) so parent never contends with child lock acquisition; check `Wait4(childPID, &ws, syscall.WNOHANG, nil)` for early exit; on timeout/cancel send `SIGTERM` to `-childPID`, wait up to `ReapGrace`, escalate to `SIGKILL` on `-childPID` + blocking `Wait4`, call `RemoveServePID(stateDir, childPID)`, and return error naming `state/serve.log`.
    - `Stop`: probe `tryLockServe(stateDir, false)` read-only (never creating `state/` or `state/telemetry/`); on `ENOENT` or unlocked call `RemoveServePID(stateDir, 0)` and return `serve: not running\n`, `nil` (`R1.AC12`). When locked, read `pid := ReadServePID(stateDir)` (error without removing `serve.pid` if `pid <= 0`, `R1.AC13`), send `SIGTERM` to `pid`, wait up to `OTEL_EXPORTER_OTLP_TIMEOUT + Grace` then escalate to `SIGKILL` + `KillGrace` (error without removing `serve.pid` if still held, `R1.AC13`), then `RemoveServePID(stateDir, 0)` and return `serve: stopped (pid <pid>)\n`, `nil` (`R1.AC11`).
    - Create `internal/serve/lifecycle_test.go` proving `R1.AC10` (failing script + hanging child spawning a sleeping grandchild killed via `-childPID` with short real-clock `StartTimeout: 100ms`, `ReapGrace: 50ms`, `PollInterval: 5ms`; both child and grandchild `ESRCH`; plus `EACCES`, missing `state/`, and an explicit argv assertion that zero / sub-minute `StartOptions.Config` fields are omitted so `--stall 0` is never passed to the child), `R1.AC11` (`SIGTERM`-ignoring child killed via `SIGKILL` with `OTEL_EXPORTER_OTLP_TIMEOUT=50`, `Grace: 50ms`, `KillGrace: 500ms`, `PollInterval: 5ms`), `R1.AC12` (missing `state/`, unlocked lock, stale `serve.pid`, telemetry enabled & disabled), and `R1.AC13` (missing/malformed `serve.pid`; reaped dead PID with held lock driven past `termWait + killGrace` on `clocktest.Clock`). Mark every `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R1_AC10_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R1_AC10_"
      covers: ["R1.AC10"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R1_AC11_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R1_AC11_"
      covers: ["R1.AC11"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R1_AC12_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R1_AC12_"
      covers: ["R1.AC12", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R1_AC13_", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R1_AC13_"
      covers: ["R1.AC13"]

- [x] 7. Wire `--detach` and `--stop` in `internal/cli/serve.go` and prove real-process detached lifecycle (`internal/cli/serve_test.go`, `revision agents-up-serve`)
  - Requirements: `R1.AC5`, `R1.AC7`, `R1.AC8`, `R1.AC9`, `R1.AC10`, `R1.AC11`, `R1.AC12`, `R1.AC13`, `NFR1`, `NFR2`, `NFR3`, `NFR7`, `C5`
  - Design: Architecture ("Command line", "Detached startup and clean stop"), Verification Plan, Testability Matrix (`R1.AC5`, `R1.AC7`–`R1.AC13`)
  - Notes: Update `internal/cli/serve.go` adding `--detach` and `--stop` flags, updating `Usage` and `Help`, rejecting `--stop` combined with `--detach` or any given loop/watch option (`--interval`, `--sample-interval`, `--stall`, `--question-age`, `--merge-age`) with exit 2 (`R1.AC7`), enforcing `c.caller("serve")` across foreground, `--detach`, and `--stop` (`R1.AC5`), passing `c.Env.Exe` only when it is an existing non-directory file (matching `internal/cli/telemetry_daemon.go`), and dispatching to `serve.StartDetached` / `serve.Stop` / `serve.Run`. Extend `internal/cli/serve_test.go` (scrubbing ambient env, with fake `herdr` on `PATH` and isolated `HOME`/`XDG_STATE_HOME`/`LOCK_DIR`/`NO_PROXY=127.0.0.1`) with:
    - `TestServeCLI_R1_AC5_CallerAndStateRefusalsAllModes` (agent pane & foreign pane refused for foreground, `--detach`, and `--stop`; missing `state/` refused for foreground and `--detach`).
    - `TestServeCLI_R1_AC7_StopFlagConflicts` (all 6 incompatible flag combinations with `--stop` exit 2 with usage and 0 files touched).
    - `TestServeCLI_R1_AC8_DetachAndStopRealProcess` (compiled `./cmd/factory`: (a) telemetry disabled -> `serve --detach` exits 0 printing `serve: started (pid <N>)`, child alive in own session `syscall.Getpgid(pid) == pid`, `serve.lock` held, `serve.pid == <N>`, `serve.log` written, `state/telemetry/` absent, `serve --stop` exits 0 printing `serve: stopped (pid <N>)`, second `serve --detach` restarts cleanly proving `tryLockServe` unlocks before spawn; (b) telemetry enabled against `telemetrytest.Collector` `Started`/`Release` -> `serve --detach` holds `serve.lock` + `daemon.lock` with `daemon.pid == <N>`, `serve --stop` waits until `Release` closed, exits 0 with `serve: stopped (pid <N>)`, 0 final roots, both PIDs absent and locks unlocked; (c) assistant pane `HERDR_PANE_ID` stripped from child env so child makes 0 `herdr agent list` calls).
    - `TestServeCLI_R1_AC9_DetachIdempotent` (compiled `serve --detach` twice -> second exits 0 printing `serve: already running (pid <N>)` leaving `serve.pid` unchanged; third with `serve.pid` removed -> exits 0 printing `serve: already running (pid unknown)`).
    - `TestServeCLI_R1_AC10_DetachDaemonConflict` (standalone `telemetry daemon` holds `daemon.lock` -> `serve --detach` exits 1, empty stdout, stderr names daemon PID and `factory telemetry stop`, `serve.pid` absent, `serve.lock` unlocked, daemon undisturbed).
    - `TestServeCLI_R1_AC12_StopNotRunningCLI` (compiled `serve --stop` with no `state/` and with stale `serve.pid` -> exit 0, `serve: not running`, stale PID removed, zero dirs/files created).
    - `TestServeCLI_R1_AC13_StopUnreadablePIDCLI` (`cli.Main("serve", "--stop")` with held `serve.lock` and missing `serve.pid` -> exit 1, empty stdout, stderr names cause).
    - Mark every `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC5_CallerAndStateRefusalsAllModes$", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC5_CallerAndStateRefusalsAllModes"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC7_StopFlagConflicts$", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC7_StopFlagConflicts"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC8_DetachAndStopRealProcess$", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC8_DetachAndStopRealProcess"
      covers: ["R1.AC8", "R1.AC11", "NFR2", "NFR3"]
      timeout: 5m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC9_DetachIdempotent$", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC9_DetachIdempotent"
      covers: ["R1.AC9"]
      timeout: 5m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC10_DetachDaemonConflict$", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC10_DetachDaemonConflict"
      covers: ["R1.AC10"]
      timeout: 5m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC12_StopNotRunningCLI$", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC12_StopNotRunningCLI"
      covers: ["R1.AC12"]
      timeout: 5m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestServeCLI_R1_AC13_StopUnreadablePIDCLI$", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R1_AC13_StopUnreadablePIDCLI"
      covers: ["R1.AC13"]

- [x] 8. Update skill documents for `bin/factory serve` lifecycle and verify lint, formats, and Go gates (`R6`, `revision agents-up-serve`)
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `NFR1`, `C5`, `C6`
  - Design: Architecture ("Skill documentation updates", "Boundaries and shared files with other Queue items"), Verification Plan
  - Notes: Update `SKILL.md` (Steps 3, 4, 7; leave front matter `version` and "What holds a factory together" untouched), `references/running.md` (section 10 "Stopping and resuming" and section 11 "Telemetry" with separate backticked spans `` `bin/factory serve --detach` `` and `` `bin/factory serve --stop` ``, keeping all `tests/lint.sh` tokens and leaving section 3 untouched for item T), `README.md` (Telemetry section), and `assets/factory/PLAN.md` (one concise paragraph under `## Team`, leaving `## Goal` telemetry line, `## Decisions reserved to the operator`, and `## Integration and delivery` Final verify line untouched for item T). Do not edit `CHANGELOG.md` or `tests/lint.sh`. Follow `assets/factory/skills/technical-writing/SKILL.md` and `unslop/SKILL.md` (zero em/en dashes, curly quotes, or unslop words in telemetry sections).
  - Verification:
    - command: ["sh", "-c", "python3 -c 'import re, sys; t = open(\"SKILL.md\", encoding=\"utf-8\").read(); sec = lambda h: re.search(r\"(?m)^\" + re.escape(h) + r\".*?(?=^### |^## |\\Z)\", t, re.S); s3, s4, s7 = (sec(\"### 3.\"), sec(\"### 4.\"), sec(\"### 7.\")); assert s3 and \"bin/factory serve\" in s3.group(0) and \"bin/factory agents up\" in s3.group(0), \"SKILL.md ### 3. missing serve/agents up\"; assert s4 and \"bin/factory serve --detach\" in s4.group(0) and \"bin/factory status\" in s4.group(0), \"SKILL.md ### 4. missing serve --detach/status\"; assert s7 and \"bin/factory serve\" in s7.group(0) and \"bin/factory close\" in s7.group(0), \"SKILL.md ### 7. missing serve/close\"' && bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["R6.AC1"]
    - command: ["sh", "-c", "python3 -c 'import re, sys; r = open(\"references/running.md\", encoding=\"utf-8\").read(); sec = lambda txt, h: re.search(r\"(?m)^\" + re.escape(h) + r\".*?(?=^## |\\Z)\", txt, re.S); s10, s11 = sec(r, \"## 10.\"), sec(r, \"## 11.\"); assert s10 and \"`bin/factory serve --detach`\" in s10.group(0), \"running.md ## 10. missing backticked serve --detach\"; assert s11 and \"`bin/factory serve --detach`\" in s11.group(0) and \"`bin/factory serve --stop`\" in s11.group(0), \"running.md ## 11. missing separate backticked serve --detach / --stop\"; rm = open(\"README.md\", encoding=\"utf-8\").read(); st = sec(rm, \"## Telemetry\"); assert st and \"bin/factory serve\" in st.group(0), \"README.md ## Telemetry missing bin/factory serve\"' && bash tests/lint.sh && bash tests/formats.test.sh"]
      expect_output: ", 0 failed"
      covers: ["R6.AC2"]
    - command: ["sh", "-c", "python3 -c 'import re, sys; p = open(\"assets/factory/PLAN.md\", encoding=\"utf-8\").read(); st = re.search(r\"(?m)^## Team.*?(?=^## |\\Z)\", p, re.S); assert st, \"PLAN.md missing ## Team\"; body = st.group(0); [(_ for _ in ()).throw(AssertionError(f\"PLAN.md ## Team missing {tok}\")) for tok in (\"bin/factory serve --detach\", \"bin/factory agents up\", \"bin/factory status\", \"bin/factory close\") if tok not in body]' && bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["R6.AC3"]
    - command: ["sh", "-c", "test -f internal/serve/lifecycle.go || exit 1; test -f internal/serve/lifecycle_test.go || exit 1; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' internal/serve/lifecycle_test.go internal/cli/serve_test.go); rc=$?; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; test -z \"$(gofmt -l ./internal/serve ./internal/cli)\" && go vet ./internal/serve/... ./internal/cli/... && GOOS=darwin go build -o /dev/null ./cmd/factory && ! grep -q '^require' go.mod && echo 'factory-serve agents-up-serve gates: clean'"]
      expect_output: "factory-serve agents-up-serve gates: clean"
      covers: ["NFR1", "NFR7"]

- [ ] 9. Implement bounded main-loop initial `ErrNotFound` retries, unbuffered `answers`, `reconcilePanes() bool`, and absence/pane-change spell clearing (`internal/serve/run.go`, `internal/serve/run_test.go`) (revision `startup-race`)
  - Requirements: `R3.AC7`, `R3.AC8`, `R3.AC10`, `R3.AC13`, `R3.AC14`, `R3.AC15`, `R3.AC16`, `R3.AC17`, `R3.AC18`, `NFR1`, `NFR2`, `NFR4`, `NFR5`, `NFR6`, `C3`, `C6`
  - Design: Architecture ("Revision `startup-race` (2026-12-14)", "Event-log reading, dynamic Herdr watches, and non-interference", "Testability seams"), Options Considered (7, 8), Failure Modes And Tradeoffs, Verification Plan, Testability Matrix (`R3.AC7`, `R3.AC8`, `R3.AC10`, `R3.AC13`–`R3.AC18`)
  - Notes: Edit ONLY `internal/serve/run.go` and `internal/serve/run_test.go` (never edit `internal/serve/watch.go`, `watch_test.go`, `lock.go`, `lifecycle.go`, `internal/cli/serve.go`, or `internal/agents/*`; H merges first). In `internal/serve/run.go`:
    - Add constants `defaultStartupGrace = 3 * time.Minute`, `defaultStartupRetryBase = 250 * time.Millisecond`, `defaultStartupRetryMax = 5 * time.Second`, and `Config` fields `StartupGrace`, `StartupRetryBase`, `StartupRetryMax` (`<= 0` selects defaults; clamp `StartupRetryMax < StartupRetryBase` to `StartupRetryBase`; zero new CLI flags).
    - Define `type startupRetry struct { pane string; deadline, nextAt time.Time; backoff time.Duration }` and `pendingStartup := make(map[string]*startupRetry)` inside `Run`.
    - Change `answers := make(chan agentAnswer, 64)` to unbuffered `answers := make(chan agentAnswer)` (finding `0.5`: `watchAgent` stays untouched and selects on `<-ctx.Done()`, while synchronous sends guarantee `handleAnswer`/`watch.Observe` finishes before `watchAgent` invokes `AgentWait` and before any `SIGTERM` shutdown exit).
    - Update `handleAnswer`:
      - `notInstalled(ans.err)`: clear `pendingStartup` alongside global Herdr disable.
      - `errors.Is(ans.err, herdr.ErrNotFound)`: `stopRunner(ans.name)`; using the exact branch literal `if ans.initial {` (kept unique for Task 11), create or double-backoff `pendingStartup[ans.name]` up to `cfg.StartupRetryMax` (zero warning), expiring immediately when `!ans.at.Before(ps.deadline)` (`delete(pendingStartup, ans.name)`, `agentStopped[ans.name] = ans.pane`, `watch.Observe(Obs{Agent: ans.name, Status: "gone"}, false, ans.at)`, `persistWatchState`), or clamping `ps.nextAt` to `ps.deadline`; in the `else` branch (`!ans.initial`, post-availability `AgentWait` or clarifying `AgentGet` `ErrNotFound`), `delete(pendingStartup, ans.name)`, `agentStopped[ans.name] = ans.pane`, `watch.Observe(Obs{Agent: ans.name, Status: "gone"}, true, ans.at)`, `persistWatchState` (zero retries, zero warning).
      - Other `ans.err != nil` (including `EmptyResponse`, `R3.AC10`): 1 warning on `stderr` naming Herdr and `ans.name`, `stopRunner`, `delete(pendingStartup, ans.name)`, `agentStopped[ans.name] = ans.pane`, `watch.Lose(ans.name)` (zero retries, zero auto-reconnect).
      - `ans.agent.PaneID != ans.pane` (`R3.AC16`): `stopRunner`, `delete(pendingStartup, ans.name)`, `agentStopped[ans.name] = ans.pane`, `watch.Observe(Obs{Agent: ans.name, Status: "gone"}, !ans.initial, ans.at)`, `persistWatchState` (zero retries, zero warning).
      - Default (live matching pane): `delete(pendingStartup, ans.name)` and `watch.Observe(...)`.
    - Update `reconcilePanes` to return `bool` (`false` early on `folder.Panes()` error without mutating state, `true` on success; finding `0.6`):
      - On `exists && newPane != oldPane`, clear `a.Spell = nil` (`stateDirty = true`) across ALL THREE maps (`runners`, `pendingStartup` [finding `0.7`], and `agentStopped`).
      - Delete `pendingStartup[name]` on absence or pane change (`R3.AC15`); keep `agentStopped[name]` unchanged when `exists && newPane == stoppedPane` (`R3.AC18`).
      - Sweep `watch.Agents` directly inside `internal/serve/run.go` (preserving exact literal `if _, exists := panes[name]; !exists {` for Task 11, zero edits to `watch.go`): set `a.seen = false`, and when `a.Spell != nil`, set `a.Spell = nil` and `stateDirty = true` (finding `0.4`, `R3.AC17`; rows remaining in `panes` keep `Spell` for `R3.AC4`).
      - For sorted `name` in `panes` not in `runners`/`agentStopped`: if `ps, waiting := pendingStartup[name]; waiting`, expire when `!now.Before(ps.deadline)` (`delete`, `agentStopped[name] = pane`, `watch.Observe(gone)`, `stateDirty = true`) or skip when `now.Before(ps.nextAt)`; otherwise spawn `go watchAgent(...)`.
      - Call `persistWatchState` when `stateDirty`.
    - In the main loop: capture `panesOK := reconcilePanes()`; gate shrinking `waitDur` for `pendingStartup` entries not in `runners` strictly inside `if panesOK {` (preserving exact literal `if panesOK {` for Task 11; finding `0.6`).
    - Update/add controlled-clock `-race` tests in `internal/serve/run_test.go` (scrubbing ambient env, zero whole-second sleeps, `// clock-bound` on every non-waited `time.(Second|Minute|Hour)` literal; never print Task 11 expected diagnostic phrases in passing logs):
      - Update `TestServe_R3_AC8_DynamicPanesAddStartsWatching` to explicitly assert exact 1 `AgentGet` + 1 `AgentWait` (zero startup retries, zero `AgentList`) when the appended agent is already live.
      - `TestServe_R3_AC10_EmptyResponseDuringStartup`: tests `EmptyResponse` both on first `AgentGet` and on a retry after an earlier initial `ErrNotFound`, asserting 1 stderr warning naming Herdr and the agent, 0 further calls (no auto-reconnect), `h.loopCount()` stays idle after `EmptyResponse` following an earlier `ErrNotFound` retry (verifying `pendingStartup[name]` was deleted so no hot spin occurs), unaffected `wf-rev` stall alert, and due `R4` alerts.
      - `TestServe_R3_AC13_AgentsUpAndAddStartupRace`: drives real `agents.Up` (sequential rows) and `agents.Add("tester")` against running `serve.Run` on shared `clocktest.Clock` with separate `serve` vs `agents` `herdr.Client` wrappers (asserting 0 `agent list` calls from `serve`; include the unaffected agent in `fk.List` so `agents.Up` preserves its pane row) and a deterministic Go channel barrier holding `AgentStart` until `serve`'s `AgentGet` gets `ErrNotFound` (including a 2-minute late start inside default 3-minute window), plus due `R4` & unaffected-agent alerts during retries; gates waiting on underlying `fk.Waiting(name)`/`fk.Blocked(name)` on a retry `AgentGet` having occurred (recording a missing retry with non-fatal `t.Errorf`, never `t.Fatalf`, so Mutation 1 still advances `--stall` cleanly without waiting 5 seconds), asserts 0 stderr warnings, transition to `AgentWait` with 0 further `AgentGet` polling, 0 stall alerts before `--stall`, exact 1 stall alert delivered through real `notify.Send` (`FACTORY_NOTIFY_SILENT=1`) to `state/notifications.log` at `--stall` (failing with diagnostic naming `stall alert`), and 0 duplicate alerts afterward or across restart.
      - `TestServe_R3_AC14_StartupWindowExpiry`: seeds a pre-existing persisted `Spell` in `state/serve-watch.json`, exercises the full default 3-minute `StartupGrace` (retries continue at `2m55s`, stop at `3m`, exponential backoff verified via bounded `AgentGet` count `<= 60` over 3 minutes and `250ms -> 500ms` delay progression, 0 `AgentList`, 0 stderr warnings, reading `state/serve-watch.json` **before `h.stop()`** to verify `last: "gone"` with seeded prior `spell` cleared to `nil` is persisted immediately on expiry, and 0 further calls/alerts over `+60m` even when fake Herdr exposes the agent as `idle` after expiry), plus a subtest making `state/panes.tsv` transiently unreadable (`state/panes.tsv/` dir or non-root `chmod 000`) while a `pendingStartup` retry is due and asserting loop count stays bounded (no `waitDur == 0` hot spin; failing with diagnostic naming `hot spin`).
      - `TestServe_R3_AC15_RemovalAndPaneChangeDuringStartup`: (a) removal during startup cancels retries with 0 further calls/alerts even when fake Herdr later exposes the agent as `idle` on `w1:p5`; (b) with a seeded prior persisted `Spell{Changes:[1], Reported:{seq:true}}`, direct pane change `w1:p5 -> w1:p6` during `pendingStartup` clears the stale `Spell`, cancels `w1:p5` retries, and watches `w1:p6` at `state_change_seq: 1` delivering 1 stall alert at `--stall`.
      - `TestServe_R3_AC16_PostLiveNotFoundAndPaneMismatch`: covers (a) direct live `AgentWait` `ErrNotFound`, (b) post-`R3.AC13`-retry `AgentWait` `ErrNotFound`, (c) clarifying `AgentGet` `ErrNotFound` after non-not-found `AgentWait` error, and (d) initial `AgentGet` and active `AgentWait` pane mismatch (`w1:p2` vs `w1:p9`), asserting 0 startup retries, 0 warnings, 0 further calls, 0 alerts, and reading `state/serve-watch.json` **before `h.stop()`** in each subcase to verify `last: "gone"` with `spell: nil` is persisted immediately in `handleAnswer`.
      - `TestServe_R3_AC17_PaneIDReuseAfterObservedRemoval`: structures all 5 subcases as separate `t.Run` subtests (avoiding `stale spell` in subtest names or passing logs) testing observed absence + re-add on same pane `w1:p5` reusing `state_change_seq: 1` with delayed start — (a) watched row with prior free time `< --stall`, (b) watched row after prior stall notification, (c) `R3.AC10`-stopped row (`EmptyResponse` via `scriptedHerdr` so delayed re-add returns `ErrNotFound`), (d) `R3.AC14` expiry, and (e) different agent `wf-impl2` reusing `w1:p5` — including `stale spell` in the spell-leak failure diagnostics for subcases (a), (b), and (c), plus a subtest confirming `R3.AC4` still preserves `Spell` for rows retained across restarts.
      - `TestServe_R3_AC18_StoppedRowPersistsAcrossPanesRewrite`: stops `wf-spec\tw1:p1` via `R3.AC10` (`EmptyResponse`) and in a second run via `R3.AC14` (startup expiry), rewrites `state/panes.tsv` keeping `wf-spec\tw1:p1` and appending `wf-tester\tw1:p5`, and asserts `wf-tester` is watched and alerts while `wf-spec` receives 0 additional Herdr calls.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R3_AC10_EmptyResponseDuringStartup$", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC10_EmptyResponseDuringStartup"
      covers: ["R3.AC10"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R3_AC13_AgentsUpAndAddStartupRace$", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC13_AgentsUpAndAddStartupRace"
      covers: ["R3.AC13", "NFR4", "NFR5", "NFR6", "C3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R3_AC14_StartupWindowExpiry$", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC14_StartupWindowExpiry"
      covers: ["R3.AC14", "NFR6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R3_AC15_RemovalAndPaneChangeDuringStartup$", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC15_RemovalAndPaneChangeDuringStartup"
      covers: ["R3.AC15", "NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R3_AC16_PostLiveNotFoundAndPaneMismatch$", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC16_PostLiveNotFoundAndPaneMismatch"
      covers: ["R3.AC16"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R3_AC17_PaneIDReuseAfterObservedRemoval$", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC17_PaneIDReuseAfterObservedRemoval"
      covers: ["R3.AC17"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServe_R3_AC18_StoppedRowPersistsAcrossPanesRewrite$", "./internal/serve"]
      expect_output: "--- PASS: TestServe_R3_AC18_StoppedRowPersistsAcrossPanesRewrite"
      covers: ["R3.AC18"]
    - command: ["sh", "-c", "set -eu; grep -Fq 'pendingStartup' internal/serve/run.go || { echo 'missing pendingStartup in internal/serve/run.go'; exit 1; }; if grep -Eq 'pendingStartup|StartupGrace' internal/serve/watch.go; then echo 'watch.go must remain untouched by S'; exit 1; fi; out=$(go test -race -count=1 -v ./internal/serve/... 2>&1) || { printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- '--- PASS: TestServe_R3_AC7_' || { printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- '--- PASS: TestServe_R3_AC8_' || { printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- '--- PASS: TestServe_R3_AC10_' || { printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- '--- PASS: TestServe_R3_AC13_AgentsUpAndAddStartupRace' || { printf '%s\\n' \"$out\"; exit 1; }; echo 'internal/serve startup-race regression: pass'"]
      expect_output: "internal/serve startup-race regression: pass"
      covers: ["R3.AC7", "R3.AC8", "R3.AC10", "NFR1", "C6"]

- [ ] 10. Prove real-process compiled-binary `serve` + `agents up` + `agents add tester` startup-race recovery, clean `SIGTERM` shutdown, compatibility, and tree hygiene (`internal/cli/serve_test.go`) (revision `startup-race`)
  - Requirements: `R3.AC13`, `R1.AC4`, `NFR1`, `NFR2`, `NFR4`, `NFR6`, `C3`, `C5`, `C6`
  - Design: Architecture ("Revision `startup-race` (2026-12-14)"), Failure Modes And Tradeoffs, Verification Plan (`TestServeCLI_R3_AC13_StartupRaceRealProcess`), Testability Matrix (`R3.AC13`)
  - Notes: Leave `internal/cli/serve.go` and `internal/cli/testdata/0.6.0/*` untouched (`C6`). Add `TestServeCLI_R3_AC13_StartupRaceRealProcess` (end-to-end built-binary proof) in `internal/cli/serve_test.go`:
    - Compiles `./cmd/factory` into `t.TempDir()`, scrubs ambient `HERDR_PANE_ID`, `HERDR_ENV`, `OTEL_*`, `FACTORY_OTEL_CAPTURE`, `FACTORY_NOTIFY_SILENT`, and proxy vars (`NO_PROXY=127.0.0.1`), and sets `OTEL_SDK_DISABLED=true` and `FACTORY_NOTIFY_SILENT=1` (never touching the live service or real Herdr).
    - Installs a disposable POSIX fake `herdr` on `PATH` that logs `<FAKE_HERDR_CALLER> <args...>` to a call log, responds to `agent get <name>` with `agent_not_found` (atomically creating `<state>/<name>.notfound`) while `<state>/<name>.live` is absent and with live `idle` (`state_change_seq: 1`, matching pane) once `.live` exists, blocks `agent start` on a deterministic barrier until `<state>/<name>.notfound` appears (short sub-second `sleep 0.02` in shell with bounded safety cap — zero Go `time.Sleep`) before creating `<state>/<name>.live` and exiting 0, and records `<state>/<name>.waitpid` atomically before `exec sleep 60` on `agent wait`.
    - Starts real `bin/factory serve` with `FAKE_HERDR_CALLER=serve`, waits for `serve: running (pid <N>)`, then runs real `bin/factory agents up` and `bin/factory agents add tester` with `FAKE_HERDR_CALLER=agents`.
    - Waits for every started agent (including `wf-tester`) to reach `agent wait` (`.waitpid` present), sends `SIGTERM` to `bin/factory serve`, and asserts: exit 0, zero surviving fake `herdr` child processes (`kill(pid, 0) == ESRCH`), every started agent received `>= 1` `agent_not_found` followed by live `agent get` and `agent wait`, zero `serve agent list` lines in the call log, zero Herdr warnings on `serve` stderr, and valid `state/serve-watch.json` recording `last: "idle"` and non-nil `spell` for every started agent including `wf-tester`. Mark every non-waited `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestServeCLI_R3_AC13_StartupRaceRealProcess$", "./internal/cli"]
      expect_output: "--- PASS: TestServeCLI_R3_AC13_StartupRaceRealProcess"
      covers: ["R3.AC13", "R1.AC4", "NFR2", "NFR6", "C3"]
      timeout: 5m
    - command: ["sh", "-c", "set -eu; grep -Eq '^[[:space:]]*answers := make\\(chan agentAnswer\\)' internal/serve/run.go || { echo 'answers channel must be unbuffered in internal/serve/run.go'; exit 1; }; cli_out=$(go test -race -count=1 -v -run '^(TestServeCLI_R1_AC4_RealProcessShutdown|TestServeCLI_R1_AC8_DetachAndStopRealProcess|TestCommandRegistration_060Contract)$' ./internal/cli 2>&1) || { printf '%s\\n' \"$cli_out\"; exit 1; }; printf '%s\\n' \"$cli_out\" | grep -Fq -- '--- PASS: TestServeCLI_R1_AC4_RealProcessShutdown' || { printf '%s\\n' \"$cli_out\"; exit 1; }; printf '%s\\n' \"$cli_out\" | grep -Fq -- '--- PASS: TestServeCLI_R1_AC8_DetachAndStopRealProcess' || { printf '%s\\n' \"$cli_out\"; exit 1; }; printf '%s\\n' \"$cli_out\" | grep -Fq -- '--- PASS: TestCommandRegistration_060Contract' || { printf '%s\\n' \"$cli_out\"; exit 1; }; dep_out=$(go test -race -count=1 -v ./internal/agents ./internal/closing 2>&1) || { printf '%s\\n' \"$dep_out\"; exit 1; }; printf '%s\\n' \"$dep_out\" | grep -Fq -- '--- PASS: Test' || { printf '%s\\n' \"$dep_out\"; exit 1; }; out=$(gofmt -l .); [ -z \"$out\" ] || { printf '%s\\n' \"$out\"; exit 1; }; go vet ./internal/serve/... ./internal/agents/... ./internal/closing/... ./internal/cli/... ./cmd/factory; GOOS=darwin go build -o /dev/null ./cmd/factory; [ -f go.mod ] || { echo 'missing go.mod'; exit 1; }; if grep -qE '^[[:space:]]*require([[:space:]]|\\()' go.mod; then echo 'go.mod has require'; exit 1; fi; set +e; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' internal/serve internal/cli/serve_test.go); rc=$?; set -e; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$' || true); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["NFR1", "NFR2", "C5", "C6"]
      timeout: 5m

- [ ] 11. Verify proof sensitivity of startup retries, `panesOK` non-spin gate, and absence spell clearing in a disposable copy (revision `startup-race`)
  - Requirements: `R3.AC13`, `R3.AC14`, `R3.AC17`, `NFR2`
  - Design: Verification Plan, Testability Matrix (`R3.AC13`, `R3.AC14`, `R3.AC17`)
  - Notes: Portable read-only negative-control check before the first code review: copies `go.mod`, `skill.go`, `SKILL.md`, `cmd`, and `internal` into a temporary directory outside the worktree (leaving the worktree byte-identical), runs with `GOWORK=off`, confirms baseline `--- PASS: <Test>` and that baseline output does not already contain the expected diagnostic string for each named test, and applies three single-literal UTF-8 mutations to `internal/serve/run.go` verifying each named test fails at its expected behavioral assertion: (1) `if ans.initial {` -> `if false && ans.initial {` fails `TestServe_R3_AC13_AgentsUpAndAddStartupRace` (startup retries disabled, reproducing the original miss with diagnostic naming `stall alert`); (2) `if panesOK {` -> `if true || panesOK {` fails `TestServe_R3_AC14_StartupWindowExpiry` (unreadable `panes.tsv` hot-spin guard disabled, diagnostic naming `hot spin`); (3) `if _, exists := panes[name]; !exists {` -> `if _, exists := panes[name]; false && !exists {` fails `TestServe_R3_AC17_PaneIDReuseAfterObservedRemoval` (universal absence spell-clear disabled, diagnostic naming `stale spell`).
  - Verification:
    - command: ["sh", "-c", "set -eu; grep -Fq 'if ans.initial {' internal/serve/run.go || { echo 'missing initial retry branch in internal/serve/run.go'; exit 1; }; grep -Fq 'if panesOK {' internal/serve/run.go || { echo 'missing panesOK gate in internal/serve/run.go'; exit 1; }; grep -Fq 'if _, exists := panes[name]; !exists {' internal/serve/run.go || { echo 'missing absence spell-clear sweep in internal/serve/run.go'; exit 1; }; tmp=$(mktemp -d); trap 'rm -rf \"$tmp\"' EXIT; cp -R go.mod skill.go SKILL.md cmd internal \"$tmp/\"; run_mut() { pkg=\"$1\"; tst=\"$2\"; file=\"$3\"; orig=\"$4\"; mut=\"$5\"; want=\"$6\"; base=$(cd \"$tmp\" && GOWORK=off go test -race -count=1 -v -run \"^${tst}$\" \"$pkg\" 2>&1) || { echo \"baseline failed: $tst\"; printf '%s\\n' \"$base\"; exit 1; }; printf '%s\\n' \"$base\" | grep -Fq -- \"--- PASS: $tst\" || { echo \"baseline did not run $tst\"; exit 1; }; if printf '%s\\n' \"$base\" | grep -Fq -- \"$want\"; then echo \"baseline already contains diagnostic $want: $tst\"; printf '%s\\n' \"$base\"; exit 1; fi; python3 -c 'import pathlib, sys; p = pathlib.Path(sys.argv[1]); s = p.read_text(encoding=\"utf-8\"); assert s.count(sys.argv[2]) == 1, f\"expected 1 match for {sys.argv[2]!r} in {p}\"; p.write_text(s.replace(sys.argv[2], sys.argv[3], 1), encoding=\"utf-8\")' \"$tmp/$file\" \"$orig\" \"$mut\"; set +e; out=$(cd \"$tmp\" && GOWORK=off go test -race -count=1 -v -run \"^${tst}$\" \"$pkg\" 2>&1); mrc=$?; set -e; [ \"$mrc\" -ne 0 ] || { echo \"mutation survived: $tst\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- \"--- FAIL: $tst\" || { echo \"did not reach FAIL in $tst:\"; printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- \"$want\" || { echo \"missing expected diagnostic $want in $tst:\"; printf '%s\\n' \"$out\"; exit 1; }; cp \"$file\" \"$tmp/$file\"; }; run_mut ./internal/serve TestServe_R3_AC13_AgentsUpAndAddStartupRace internal/serve/run.go 'if ans.initial {' 'if false && ans.initial {' 'stall alert'; run_mut ./internal/serve TestServe_R3_AC14_StartupWindowExpiry internal/serve/run.go 'if panesOK {' 'if true || panesOK {' 'hot spin'; run_mut ./internal/serve TestServe_R3_AC17_PaneIDReuseAfterObservedRemoval internal/serve/run.go 'if _, exists := panes[name]; !exists {' 'if _, exists := panes[name]; false && !exists {' 'stale spell'; echo 'proof sensitivity: 3/3 mutations caught'"]
      expect_output: "proof sensitivity: 3/3 mutations caught"
      covers: ["R3.AC13", "R3.AC14", "R3.AC17"]
      timeout: 5m
