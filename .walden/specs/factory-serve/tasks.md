---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T21:58:20Z
last_modified: 2026-12-11T22:19:45Z
approved_fingerprint: sha256:11f7bc5a626715409162e72e6aa892e9c9956f38ad55b57182d9a0991104ec93
source_design_approved_at: 2026-12-11T21:08:30Z
source_design_fingerprint: sha256:dd1609ac762031a21f964e1f391344a95a9f9558cbdd5e4570f2066a46f37b95
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation.** All new code lives in `internal/serve/` (`lock.go`, `watch.go`, `run.go`, `watch_test.go`, `run_test.go`) and `internal/cli/` (`serve.go`, `serve_test.go`). Zero existing files of `command-registration`, `otel-core-and-exporter`, `factory-metrics-and-lifecycle`, `internal/wait`, `internal/notify`, `internal/board`, `internal/status`, legacy Python scripts, docs, or `CHANGELOG.md` are edited (`NFR7`, `C2`, `C6`). Standard library only (`go.mod` keeps zero `require` directives, `NFR1`).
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
