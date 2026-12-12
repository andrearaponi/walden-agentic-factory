---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T19:27:40Z
last_modified: 2026-12-11T19:27:40Z
approved_fingerprint: sha256:4860e12f51cd00ac9d4d6b1b60ba1618bc0066d22615f454c344b493e70069c3
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11 -->

## Introduction

A running factory needs one long-lived process for three jobs: exporting OpenTelemetry signals continuously, noticing an agent that stopped with an open step, and noticing a blocking question or open merge request that has waited longer than a limit. Before this feature, the telemetry daemon handles only export, and `factory wait` handles stall and question checks only while the assistant actively runs a wait. In round `wf-r7`, three merge requests waited up to 3 hours 51 minutes while a dialog held the assistant, showing that these watches must not depend on any agent's turn.

This feature adds the `factory serve` command to `bin/factory`:

- When telemetry is enabled, `factory serve` runs the export-and-sample loop of `factory-metrics-and-lifecycle` in-process, sharing `state/telemetry/daemon.lock` and `state/telemetry/daemon.pid`.
- Whether telemetry is enabled or disabled, `factory serve` runs two independent watches that reach the operator through `internal/notify` (the same delivery path as `bin/factory notify`):
  1. a stalled-holder watch for any watched agent that stays free while holding an open working step;
  2. an event-log watch for any open blocking question or open merge request whose waiting time passes its limit.

`factory telemetry daemon` and `factory telemetry stop` remain standalone commands so this feature stays separable from the rest of the runtime.

In this document:

- *the factory folder*, *the log* (`board/events.jsonl`), *the state*, *an item*, *a round step*, *a scope*, *the open step* (with its holder, assignment `seq`, assignment timestamp, and status `working`, `blocked`, or `paused`), *a blocking question*, and whether the round is `open`, `held`, or `closed` have the meanings that `event-log` gives them;
- *the assistant*, *an agent of the factory*, and *a foreign pane* have the meanings that `factory-commands` gives them;
- *telemetry is enabled*, *telemetry is disabled*, *an export cycle*, *a live sample*, and *the telemetry export loop* have the meanings that `otel-core-and-exporter` and `factory-metrics-and-lifecycle` give them;
- *a watched agent* is an agent named in the first column of a row of `state/panes.tsv`;
- an agent is *free* (`idle` or `done`), *working*, *blocked*, *unknown*, or *gone*, with its *change number* (`state_change_seq`), *free spell* (a `done` to `idle` change keeps the spell; an `idle` to `done` change starts a new spell), and *stalled holder* status (free while holding an open step whose status is `working`, measured per step from when the watch first saw it in its current free spell with that step open) as `factory-wait` defines them;
- *an open merge request* of an item and repository is the earliest `merge.requested` event for that item and repository whose `seq` is greater than the item's last `item.assigned` event and greater than the last `merge.done` event for that repository, while the item is not dropped and no `merge.done` event for that repository follows it; its identity is the triple `(item, repo, firstRequestSeq)`, and its waiting time is measured from that earliest event's `at` timestamp;
- *an operator notification* is a notification delivered in-process through `internal/notify`, which appends to `state/notifications.log`, attempts Herdr, desktop, or terminal-bell delivery unless `FACTORY_NOTIFY_SILENT=1`, and emits the `operator.notify` telemetry record when telemetry is enabled;
- *the serve watch state* is the persisted deduplication and spell state stored in `state/serve-watch.json`, separate from `state/cursors/`.

<!-- assumed: `factory serve` runs in the foreground until it receives `SIGTERM` or `SIGINT` (matching `factory view` and `factory telemetry daemon --foreground`) and exits 0 after clean shutdown. Operators or assistants can run it in a dedicated Herdr pane or in the background; no separate `serve stop` subcommand is needed. -->
<!-- assumed: default watch limits are `--stall 45` minutes (matching the assistant's default in `factory-wait`, giving the orchestrator's 20-minute wait time to act first), `--question-age 30` minutes (matching `factory-wait`), and `--merge-age 30` minutes; telemetry loop defaults are `--interval 5` seconds and `--sample-interval 60` seconds (matching `factory-metrics-and-lifecycle`). -->
<!-- assumed: `factory serve` is an assistant-level command (`assistant` role only, matching `factory agents up`, `factory close`, and `factory telemetry daemon`) and does not alter existing agent role help outputs. -->

## Requirements

### R1 Starting, single-instance locking, and clean shutdown

**User Story:** As an operator, I want `factory serve` to enforce a single instance per factory folder and shut down cleanly on `SIGTERM` or `SIGINT`, so that I never run duplicate watchers or leave orphaned processes or stale locks behind.

#### Acceptance Criteria

1. `R1.AC1` WHEN the assistant starts `factory serve` in a factory folder where no process holds `state/serve.lock`, the system SHALL acquire an exclusive lock on `state/serve.lock`, write its process ID to `state/serve.pid`, print one startup line on standard output naming its process ID, and remain running until stopped by `SIGTERM` or `SIGINT`.
   - Acceptance check: starting `factory serve` in a scratch factory prints a line containing its PID on standard output, holds `state/serve.lock`, writes that PID to `state/serve.pid`, and keeps running until signaled.
2. `R1.AC2` IF another process already holds `state/serve.lock` when `factory serve` starts, THEN the system SHALL refuse to start with exit status 1 and print on standard error a message naming the running process ID (or `unknown` if `state/serve.pid` cannot be read) and `kill <pid>`, without modifying `state/serve.pid` or disturbing the running instance.
   - Acceptance check: with one `factory serve` running, a second `factory serve` exits 1, names the first process's PID and `kill <pid>` on standard error, leaves `state/serve.pid` unchanged, and leaves the first instance running.
3. `R1.AC3` IF `state/serve.pid` exists while no process holds `state/serve.lock`, THEN starting `factory serve` SHALL acquire `state/serve.lock`, overwrite `state/serve.pid` with its own process ID, and run normally.
   - Acceptance check: with a stale PID written to `state/serve.pid` and no holder on `state/serve.lock`, starting `factory serve` succeeds and replaces `state/serve.pid` with the new PID.
4. `R1.AC4` WHEN a running `factory serve` receives `SIGTERM` or `SIGINT`, the system SHALL stop its watches, end every Herdr child process it started, allow any in-flight telemetry export cycle to finish cleanly without emitting premature final roots (`factory.round`, `factory.item`), persist `state/serve-watch.json`, remove `state/serve.pid` (and `state/telemetry/daemon.pid` when it held `state/telemetry/daemon.lock`), release `state/serve.lock` (and `state/telemetry/daemon.lock` when held), and exit with status 0.
   - Acceptance check: sending `SIGTERM` (and in a second run `SIGINT`) to a running `factory serve` with watched agents and an in-flight export batch ends the process with exit 0, leaves zero child Herdr processes running, completes the in-flight export without final roots, removes `state/serve.pid` and `state/telemetry/daemon.pid`, and unlocks both lock files.
5. `R1.AC5` IF `factory serve` is invoked from an agent's pane, from a foreign pane, or in a factory folder whose `state/` directory does not exist, THEN the system SHALL refuse the call with exit status 1, print on standard error a message naming the cause (the caller's actor, `state/panes.tsv`, or `state/`), and create or modify no file.
   - Acceptance check: calling `factory serve` from `wf-spec`'s pane, from a foreign pane, and in a folder without `state/` each exit 1 with the expected stderr message and leave the folder unchanged.
6. `R1.AC6` WHEN `factory serve` is called with `--help`, the system SHALL print its usage on standard output and exit with status 0 without creating or modifying any file.
   - Acceptance check: `factory serve --help` exits 0 with a line starting with `usage: factory` on standard output and touches no file in the factory folder.
7. `R1.AC7` IF `factory serve` is called with an unknown option, an extra positional argument, or an invalid value for `--interval` (finite number greater than 0), `--sample-interval` (finite number greater than 0), `--stall` (whole number 1 to 1440), `--question-age` (whole number 1 to 1440), or `--merge-age` (whole number 1 to 1440), THEN the system SHALL exit with status 2 and print its usage on standard error without creating or modifying any file.
   - Acceptance check: `--interval 0`, `--interval nan`, `--sample-interval -1`, `--stall 0`, `--question-age 1441`, `--merge-age 0`, `--unknown`, and an extra positional argument each exit 2 with usage on standard error and touch no file.

### R2 Running the telemetry export loop

**User Story:** As an operator, I want `factory serve` to run the telemetry export loop in-process when telemetry is enabled and stay silent about telemetry when disabled, so that one process handles export and watches without breaking disabled rounds or colliding with a standalone telemetry daemon.

#### Acceptance Criteria

1. `R2.AC1` WHILE telemetry is enabled, WHEN `factory serve` runs, the system SHALL run the telemetry export-and-sample loop of `factory-metrics-and-lifecycle` in-process, holding `state/telemetry/daemon.lock`, writing its process ID to `state/telemetry/daemon.pid`, taking a live sample at startup and every `--sample-interval` seconds (default 60), and running an export cycle every `--interval` seconds (default 5).
   - Acceptance check: with telemetry enabled against a mock collector, `factory serve` holds `state/telemetry/daemon.lock`, writes its PID to `state/telemetry/daemon.pid`, makes `factory telemetry status` report `daemon: running (pid <N>)`, and delivers appended event-log records and live samples to the mock collector.
2. `R2.AC2` WHILE telemetry is enabled, IF another process already holds `state/telemetry/daemon.lock` when `factory serve` starts, THEN the system SHALL refuse to start with exit status 1, print on standard error a message naming the running daemon PID (or `unknown`) and `factory telemetry stop`, remove `state/serve.pid` and release `state/serve.lock`, and leave the running telemetry daemon undisturbed.
   - Acceptance check: with a standalone telemetry daemon holding `state/telemetry/daemon.lock`, starting `factory serve` exits 1, names the daemon PID and `factory telemetry stop` on standard error, leaves `state/serve.pid` absent and `state/serve.lock` unlocked, and leaves the standalone daemon running.
3. `R2.AC3` WHILE telemetry is disabled (endpoint unset or empty, or `OTEL_SDK_DISABLED=true`), WHEN `factory serve` runs, the system SHALL run both watches without starting the telemetry export loop and without creating, modifying, or removing any file under `state/telemetry/`.
   - Acceptance check: with `OTEL_EXPORTER_OTLP_ENDPOINT` unset (and in a second run with `OTEL_SDK_DISABLED=true`) and a listening mock collector, `factory serve` leaves `state/telemetry/` untouched (missing stays missing), sends zero HTTP requests to the collector, and delivers a watch notification when a threshold is reached.
4. `R2.AC4` WHILE `factory serve` runs with telemetry enabled, IF an export cycle or a live sample fails, THEN `factory serve` SHALL log the failure transition as `factory-metrics-and-lifecycle` specifies, keep both the export loop and the watches running, retry at the next interval, and still deliver watch notifications on time.
   - Acceptance check: with the mock collector answering 503, `factory serve` stays running, still sends the operator notification when a question or merge request reaches its age limit, and delivers the pending telemetry records once the collector switches to 200.

### R3 Watching for a stalled agent holding an open step

**User Story:** As an operator, I want `factory serve` to notify me when an agent stops while holding an open working step, so that stalled work does not sit unnoticed when nobody is actively polling the board.

#### Acceptance Criteria

1. `R3.AC1` WHILE the round is `open`, WHEN a watched agent has been a stalled holder of an open working step (of an item or a round step) for `--stall` minutes (default 45), the system SHALL deliver one operator notification through `internal/notify` whose title and body name the agent, the scope, the step, the assignment local time (`HH:MM`), and the minutes free.
   - Acceptance check: with `wf-spec` holding item `A` step `design` (assigned at 20:41 local time) and reported `idle` by the fake Herdr, advancing the injected clock to 44 minutes produces zero notifications, and advancing to 45 minutes delivers one notification naming `wf-spec`, `A`, `design`, `20:41`, and `45 min`; the same holds with `--stall 2` at 2 minutes and for a round step such as `test`.
2. `R3.AC2` WHILE a watched agent is free without holding an open step, holds only `blocked` or `paused` steps, or has status `working`, `blocked`, `unknown`, or `gone`, the system SHALL send no stall notification for it.
   - Acceptance check: with `wf-impl` free with no step, `wf-spec` free with a `blocked` step and a `paused` step, and `wf-rev` `working`, `blocked`, `unknown`, or `gone` while holding a step, advancing the clock past `--stall` produces zero notifications.
3. `R3.AC3` WHEN a watched agent works again, becomes `unknown`, or has its open step closed, blocked, paused, or reassigned before `--stall` minutes pass, the system SHALL send no stall notification for that spell or step and restart its measure if the agent later becomes free with an open working step.
   - Acceptance check: `wf-spec` free for 40 minutes while holding `A design`, then `working` for 1 minute, then `idle` again produces zero notifications at minute 45 and notifies 45 minutes after it became `idle` the second time; closing `A design` at minute 40 produces zero notifications.
4. `R3.AC4` The system SHALL send at most one stall notification for each open step (identified by assignment `seq`) in each free spell, keeping the free spell across `done` to `idle` transitions and across restarts of `factory serve`.
   - Acceptance check: after `factory serve` notifies for `wf-spec` holding `A design` while `done` at change number 300, advancing the clock another 90 minutes, transitioning `done` to `idle` at change number 301, and restarting `factory serve` with `wf-spec` still `idle` at 301 all produce zero additional notifications.
5. `R3.AC5` WHEN a previously notified stalled holder enters a new free spell (by becoming `working`, becoming `unknown`, or transitioning `idle` to `done`) or is assigned a new open step, and remains a stalled holder for `--stall` minutes again, the system SHALL deliver a new stall notification.
   - Acceptance check: after `R3.AC4`, transitioning `wf-spec` from `idle` (301) to `done` (302) and advancing the clock by `--stall` minutes delivers a second notification; in another run, closing `A design`, assigning `A tasks` to `wf-spec`, and advancing by `--stall` minutes delivers a notification naming `A tasks`.
6. `R3.AC6` WHEN one free watched agent holds more than one open working step, the system SHALL track each open step independently by its assignment `seq` and deliver one stall notification for each step whose measure reaches `--stall` minutes.
   - Acceptance check: with `wf-spec2` holding `B design` (assigned at 20:30) and `C requirements` (assigned at 20:40) and idle for `--stall` minutes, `factory serve` delivers two notifications, one naming `B design` and one naming `C requirements`.
7. `R3.AC7` WHILE `factory serve` runs with no status change of a watched agent, the system SHALL make two Herdr calls for that agent, one `herdr agent get` for its initial status and one `herdr agent wait` for status changes, with no polling loop and no `herdr agent list` call.
   - Acceptance check: with three working agents over 60 minutes of injected clock time, the fake Herdr records exactly six calls (one `get` and one `wait` per agent) and zero `agent list` calls.
8. `R3.AC8` WHILE `factory serve` runs, WHEN a row is added to `state/panes.tsv`, the system SHALL begin watching that agent for stalls.
   - Acceptance check: appending `wf-impl2` to `state/panes.tsv` after `factory serve` starts causes `factory serve` to watch `wf-impl2` and deliver a stall notification if it holds an open step while free for `--stall` minutes.
9. `R3.AC9` WHILE `factory serve` runs, WHEN a row is removed from `state/panes.tsv`, the system SHALL stop watching that agent and end its Herdr child process.
   - Acceptance check: removing `wf-impl2` from `state/panes.tsv` cancels its `herdr agent wait` call cleanly and sends no stall notification for it afterward.
10. `R3.AC10` IF Herdr is not installed, or a Herdr call fails for a watched agent (for a reason other than timeout or agent not found), THEN `factory serve` SHALL print a warning on standard error naming Herdr (and the agent when per-agent), stop asking Herdr about the affected agent or agents, and keep running the telemetry loop and the event-log watch (`R4`) without exiting.
    - Acceptance check: with Herdr missing (and in a second run failing for `wf-spec` only), `factory serve` prints a warning naming Herdr on stderr, stays running, still notifies for `wf-rev` stalling in the per-agent case, and still notifies for a waiting blocking question and merge request in both cases.
11. `R3.AC11` WHILE the round is `held` or `closed`, the system SHALL send no stall notification.
    - Acceptance check: after `round.hold` (and in a second run after `round.closed`), keeping `wf-spec` idle with an open step for 90 minutes produces zero notifications.
12. `R3.AC12` WHEN `round.resume` moves the round back to `open`, the system SHALL restart stall measures from the time `factory serve` observes the resumed round.
    - Acceptance check: after `round.hold` of 90 minutes with `wf-spec` idle holding an open step, followed by `round.resume`, the stall notification arrives `--stall` minutes after `factory serve` observes the resume, not immediately.

### R4 Watching for a waiting blocking question or open merge request

**User Story:** As an operator, I want `factory serve` to notify me when a blocking question or an open merge request has waited longer than a limit, independent of any agent's turn, so that ready work never sits unmerged for hours while an agent is busy or blocked on a dialog.

#### Acceptance Criteria

1. `R4.AC1` WHILE the round is `open`, WHEN an open blocking question in `board/events.jsonl` has waited for `--question-age` minutes (default 30), the system SHALL deliver one operator notification through `internal/notify` whose title and body name the question number, its audience (`operator` or `assistant`), its item when present, and the minutes open.
   - Acceptance check: a blocking `question.asked` for item `A` (`number` 4, `audience` `operator`) produces zero notifications at 29 minutes and delivers one notification at 30 minutes naming question `4`, `operator`, `A`, and `30 min`; a round-level blocking question omits the item; `--question-age 5` fires at 5 minutes.
2. `R4.AC2` WHILE a question is non-blocking, or is answered (`question.answered`) before `--question-age` minutes pass, the system SHALL send no notification for it.
   - Acceptance check: a non-blocking question open for 90 minutes and a blocking question answered at minute 20 both produce zero notifications.
3. `R4.AC3` The system SHALL send at most one notification for each open blocking question, including across restarts of `factory serve`.
   - Acceptance check: after `factory serve` notifies for question 4, advancing the clock another 90 minutes and restarting `factory serve` with question 4 still open both produce zero additional notifications.
4. `R4.AC4` WHILE the round is `open`, WHEN an open merge request `(item, repo)` in `board/events.jsonl` has waited for `--merge-age` minutes (default 30), the system SHALL deliver one operator notification through `internal/notify` whose title and body name the item, the repository, and the minutes waiting.
   - Acceptance check: an item `B` with `merge.requested` for `walden-factory` produces zero notifications at 29 minutes and delivers one notification at 30 minutes naming `B`, `walden-factory`, and `30 min`; `--merge-age 10` fires at 10 minutes; an item with two repositories notifies independently for each repository whose merge request remains open.
5. `R4.AC5` IF `merge.done` for `(item, repo)`, `item.assigned` for `item`, or `item.dropped` for `item` is appended before `--merge-age` minutes pass, THEN the system SHALL send no notification for that merge request.
   - Acceptance check: three open merge requests closed before `--merge-age` by `merge.done`, `item.assigned`, and `item.dropped` respectively each produce zero notifications.
6. `R4.AC6` The system SHALL send at most one notification per open merge request `(item, repo, firstRequestSeq)`, including after a later `merge.requested` re-checks that open request against a newer integration head and across restarts of `factory serve`.
   - Acceptance check: after notifying for `B` (`walden-factory`), appending a second `merge.requested` for `B` (`walden-factory`) against a newer `against` commit and restarting `factory serve` produce zero additional notifications.
7. `R4.AC7` WHEN an item with a previously notified merge request is reassigned (`item.assigned`) and later receives a new `merge.requested`, the system SHALL treat that request as a new open merge request and deliver a notification if it waits `--merge-age` minutes.
   - Acceptance check: after `R4.AC6`, appending `item.assigned` for `B`, then a new `merge.requested` for `B`, and advancing the clock by `--merge-age` delivers one new notification naming `B` and `walden-factory`.
8. `R4.AC8` The system SHALL evaluate blocking questions and open merge requests directly from `board/events.jsonl` on `factory serve`'s own clock without calling Herdr, without reading or modifying `state/cursors/`, and without depending on any agent's turn or running `factory wait`.
   - Acceptance check: in a factory with no `state/panes.tsv`, no `state/cursors/`, and zero running waits or agents, `factory serve` invokes zero Herdr watch calls and still delivers both a blocking-question notification and a merge-request notification once their limits pass.
9. `R4.AC9` WHILE the round is `held` or `closed`, the system SHALL send no notification for open blocking questions or open merge requests.
   - Acceptance check: with a blocking question and an open merge request open before `round.hold` (and in a second run after `round.closed`), keeping the round held or closed for 90 minutes produces zero notifications.
10. `R4.AC10` WHEN `round.resume` moves the round back to `open`, the system SHALL restart the waiting-age measurement of open blocking questions and open merge requests from the time `factory serve` observes the resumed round.
    - Acceptance check: with a blocking question and an open merge request open before a 90-minute `round.hold`, after `round.resume` the notifications arrive `--question-age` and `--merge-age` minutes after `factory serve` observes the resume, not immediately.

### R5 Watch state persistence, log resilience, and non-interference

**User Story:** As an operator, I want `factory serve` to survive restarts, corrupt watch state, transient log issues, and notification-channel failures without crashing or disturbing any board or agent cursor.

#### Acceptance Criteria

1. `R5.AC1` WHEN `factory serve` delivers a notification or shuts down cleanly, the system SHALL persist its watch state atomically to `state/serve-watch.json`.
   - Acceptance check: after a notification fires, `state/serve-watch.json` exists and contains valid JSON recording that notification, and no temporary partial file remains in `state/`.
2. `R5.AC2` IF `state/serve-watch.json` cannot be parsed or fails schema validation when `factory serve` starts, THEN the system SHALL print a warning on standard error naming `state/serve-watch.json`, continue from an empty watch state without exiting, and overwrite `state/serve-watch.json` with a valid file on the next write.
   - Acceptance check: with `state/serve-watch.json` holding `{{`, starting `factory serve` prints a warning naming `state/serve-watch.json`, stays running, delivers due notifications, and leaves a valid `state/serve-watch.json` that a subsequent restart reads without warning.
3. `R5.AC3` IF `board/events.jsonl` does not exist yet, is empty, has a trailing cut line, or contains a malformed line, THEN `factory serve` SHALL keep running: treating a missing or empty log as empty state, ignoring a trailing cut line until completed, and on a malformed line printing a warning once on standard error naming `board/events.jsonl` and resuming `R4` as soon as the log is valid again.
   - Acceptance check: starting `factory serve` before `board/events.jsonl` exists, appending a cut partial line, appending a valid `merge.requested`, and in another run placing a corrupt line in `board/events.jsonl` then repairing it all keep `factory serve` running, emit the malformed-line warning once per fault, and deliver the notification once valid events reach their age limit.
4. `R5.AC4` WHILE `factory serve` runs (with telemetry enabled or disabled), the system SHALL never modify `board/events.jsonl`, any Markdown board view, or any file under `state/cursors/`.
   - Acceptance check: bytes and modification times of `board/events.jsonl`, `board/STATUS.md`, and `state/cursors/` are identical before and after running `factory serve` through startup, watch notifications, and shutdown.
5. `R5.AC5` IF `internal/notify` cannot deliver through Herdr or desktop notifiers (or `FACTORY_NOTIFY_SILENT=1` is set), THEN `factory serve` SHALL keep running, still record the notification in `state/notifications.log` through `internal/notify`, and still mark the condition as notified so it does not repeat on the next tick.
   - Acceptance check: with `FACTORY_NOTIFY_SILENT=1` and failing Herdr/desktop notifiers, when a merge request passes `--merge-age`, `state/notifications.log` gains one line naming the item and repository, `factory serve` stays running, and advancing the clock another `--merge-age` adds no second line.

## Non-Functional Requirements

- `NFR1` **Standard library only and portability:** the implementation uses only the Go standard library (`go.mod` keeps zero `require` directives), passes `gofmt -l .`, `go vet ./...`, and `go test -race ./...` on Linux and macOS, and never commits a binary. Every time-dependent test uses an injected clock and fake Herdr/notifier seams with zero whole-second sleeps. Bridged by `R1` to `R5`.
- `NFR2` **Clean concurrent shutdown under load:** signal handling (`SIGTERM`, `SIGINT`), timers, Herdr child processes, the telemetry loop goroutine, and the watch loop goroutine coordinate without races, deadlocks, or leaked goroutines or processes, proven with `-race` and real-process signal stress runs. Bridged by `R1.AC4`, `R2.AC1`, `R3.AC7`, and `R3.AC9`.
- `NFR3` **Zero telemetry cost when disabled:** when telemetry is disabled, `factory serve` performs no telemetry sampling or export and leaves `state/telemetry/` completely untouched. Bridged by `R2.AC3`.
- `NFR4` **Independent of any agent turn:** the event-log watch (`R4`) never blocks on Herdr or on any agent's turn or `factory wait`. Bridged by `R4.AC8` and `R3.AC10`.
- `NFR5` **Bounded notifications:** each stalled step per free spell, each open blocking question, and each open merge request notifies at most once, even across restarts and re-checked merge requests. Bridged by `R3.AC4`, `R4.AC3`, `R4.AC6`, `R5.AC1`, and `R5.AC5`.
- `NFR6` **No polling of agent statuses:** Herdr is called once per watched agent to read initial status and then only via `herdr agent wait` on status changes, never polled in a loop. Bridged by `R3.AC7`.
- `NFR7` **Separability:** `factory serve` lives in its own package and command registration file, modifying no file required by `factory telemetry daemon`, `factory wait`, `factory notify`, or any other command, so it can be omitted without affecting the rest of the runtime. Bridged by `R2.AC1`, `R2.AC3`, `R5.AC4`, and `C2`.

## Constraints And Dependencies

- `C1` **Depends on `command-registration` and `factory-metrics-and-lifecycle`:** `factory serve` registers itself in its own CLI file via `command-registration` (`register(...)` in `init()`) and reuses `factory-metrics-and-lifecycle`'s exported `lifecycle.RunLoop` in-process (sharing `state/telemetry/daemon.lock` and `state/telemetry/daemon.pid`). Its design waits until `factory-metrics-and-lifecycle`'s design is approved and merged into this worktree.
- `C2` **Separable footprint:** `factory serve` adds only its own package (`internal/serve/`) and its own CLI registration file (`internal/cli/serve.go`) plus tests, editing zero files of other features or legacy Python scripts. `factory telemetry daemon` remains a standalone command.
- `C3` **Existing internal contracts:** `factory serve` reads `board/events.jsonl` via `internal/eventlog` and `internal/board`, reads `state/panes.tsv` as `internal/agents` writes it, talks to Herdr only through `internal/herdr`, and delivers notifications only through `internal/notify`.
- `C4` **Public OTel contract unchanged:** `factory serve` introduces no new OpenTelemetry settings, no new OTel signals beyond `factory-metrics-and-lifecycle` and `internal/notify`'s existing `operator.notify` log, and no vendor or machine-specific references.
- `C5` **Test hygiene:** no test touches the machine's shared lock directory, a real Herdr session, real desktop notifiers, or any address other than `127.0.0.1`. `tests/lint.sh` passes; the full `tests/run.sh` suite runs at integration on the merged tree.
- `C6` **Documentation and changelog:** `CHANGELOG.md` is updated only by the release item; skill documentation updates for `factory serve` stay separate from this feature's core code unless explicitly included.

## Out Of Scope

- Detaching or daemonizing `factory serve` in the background, or adding `factory serve stop` / `factory serve status` subcommands: `factory serve` runs in the foreground and stops cleanly on `SIGTERM` or `SIGINT` (and `factory telemetry stop` / `factory status` already interact with it when telemetry is enabled via `state/telemetry/daemon.lock` and `daemon.pid`).
- Replacing or modifying `factory telemetry daemon`, `factory wait`, `factory agents up`, or `factory close`: `factory telemetry daemon` stays standalone, and switching `factory agents up` to launch a background process belongs to telemetry removal or a later round.
- Watching whether the orchestrator has a running `factory wait`, or reporting `blocked` or `gone` agents: those remain in `factory wait`.
- Routing of the next step, prompting agents through Herdr, or writing events to `board/events.jsonl`: `factory serve` only observes and notifies the operator.
- Re-notifying repeatedly on a reminder cadence (for example every N minutes after the first notification): each condition notifies once per spell, question, or open merge request.
- Changing `CHANGELOG.md` or removing legacy Python telemetry scripts.
