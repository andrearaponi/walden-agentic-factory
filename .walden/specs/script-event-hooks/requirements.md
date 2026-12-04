---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-04T10:37:49Z
last_modified: 2026-12-04T10:37:49Z
approved_fingerprint: sha256:e6422a4bbffacc44f3a8f5e904903852d72f0622d7c388d3338fc0c4ffe6e5fa
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->

## Introduction

The feature `otel-core-and-exporter` adds `bin/telemetry.py`, which exports the records of a spool file, `state/telemetry/events.jsonl`, to an OpenTelemetry collector. Nothing writes that spool yet. This feature makes six scripts of the factory write to it: each one appends a record when something the operator wants to see in a backend happens.

| Script | What it records | Record |
| --- | --- | --- |
| `bin/with-lock.sh` | one run under an exclusive resource: waiting, holding, outcome | span `lock.run` |
| `bin/with-lock.sh` | each line it writes to `incidents.log` | log |
| `bin/approve.sh` | one approval of a Walden phase, given or refused | span `walden.approve` |
| `bin/preflight-delivery.sh` | one check of a head before delivery | span `delivery.preflight` |
| `bin/notify.sh` | one notification to the operator | log `operator.notify` |
| `bin/agents.py` | an agent started, failed to start, or removed | log `agent.lifecycle` |
| `bin/close.py` | the round closed; then the last export and the end of the exporter | log `round.closed` |

A script that writes a record only appends one line to a local file. It never talks to the collector and never changes its own exit status or output for telemetry. `bin/close.py` is the one script that runs the exporter: it sends what is left in the spool when the round closes, and stops the exporter's daemon.

In this document:

- *telemetry is enabled* and *telemetry is disabled*, *a setting*, *the spool*, *a record*, *the content* of a record, *the mock collector* and *spool record version 1* have the meanings that the requirements and the design of `otel-core-and-exporter` give them. In short: telemetry is enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is set and not empty and `OTEL_SDK_DISABLED` is not `true`; a setting is read from the environment, or else from `factory.env`, and the environment wins; the content is exported only when `FACTORY_OTEL_CAPTURE` is `full`;
- *a hooked script* is one of `bin/with-lock.sh`, `bin/approve.sh`, `bin/preflight-delivery.sh`, `bin/notify.sh`, `bin/agents.py` and `bin/close.py` of a factory folder;
- *the exported span* or *the exported log* of a record is what the mock collector receives for it after `bin/telemetry.py --once`;
- *the worktree of a call* is the top folder of the git worktree that a call of `bin/with-lock.sh` was started in, or that `bin/approve.sh` or `bin/preflight-delivery.sh` was given;
- *the item of a worktree* `wt/<repo>/<name>` of the factory folder is the item of the row of `board/STATUS.md`, "## Items", whose Feature cell starts with `<name>`, as `bin/approve.sh` finds it today.

<!-- assumed: the "<1 ms" of PLAN.md, Queue row B, is the cost of the append itself: one write of one line to a local file, with no network, no lock and no fsync. Bash 3.2 has no clock finer than a second without starting a process, so building a record with times finer than a second can start one process while telemetry is enabled. While it is disabled a hook adds no process. The requirements state these properties (NFR2, NFR4) and prove that a hook sends nothing to a collector that does not answer (R2.AC6); they state no measured time for the append. -->
<!-- assumed: the attribute names `wait_ms`, `hold_ms`, `exit_code`, `timed_out`, `dirty`, `worktree`, `commit_sha` and `command` are those of PLAN.md, Queue row B; `exit_code`, `worktree` and `commit_sha` mean the same on every span of this feature. Names this feature adds take a prefix of their own area: `lock.`, `walden.`, `approve.`, `delivery.`, `notify.`, `agent.`, `close.`. -->
<!-- assumed: the text of an incident and the body of a notification can hold a command line or a message written by an agent, so they are content, exported only in `full` capture. -->

## Requirements

### R1 Nothing changes while telemetry is disabled

**User Story:** As an operator who does not use telemetry, I want the scripts of the factory to behave as they do today, so that this feature costs me nothing.

#### Acceptance Criteria

1. `R1.AC1` WHILE telemetry is disabled, WHEN a hooked script runs, the system SHALL leave `state/telemetry/` of the factory folder as it was, creating, changing and removing no file there.
   - Acceptance check: for each hooked script, run with the endpoint unset, with it set in `factory.env` and empty in the environment, and with `OTEL_SDK_DISABLED=true`, a listing of `state/telemetry/` with sizes is the same before and after the run; in a factory with no `state/telemetry/`, the folder still does not exist after it.
2. `R1.AC2` WHILE telemetry is disabled, WHEN a hooked script runs in a factory folder that has no `state/telemetry/`, the system SHALL run no `bin/telemetry.py`.
   - Acceptance check: with `bin/telemetry.py` of the scratch factory replaced by a stand-in that records each call, runs of the six hooked scripts leave its record empty.
3. `R1.AC3` WHILE telemetry is disabled, each hooked script SHALL give the exit status and the output that it gives without this feature.
   - Acceptance check: the test files of the six scripts that exist before this feature pass with no change, with every `OTEL_*` variable unset.

### R2 One whole line in the spool, and nothing else

**User Story:** As an operator, I want each script to leave its events where the exporter finds them, without ever slowing it down or changing what it does, so that I can trust both the factory and its telemetry.

#### Acceptance Criteria

1. `R2.AC1` WHILE telemetry is enabled, WHEN a hooked script writes a record, the system SHALL append it to `state/telemetry/events.jsonl` of the factory folder as one line, ended by a newline, that is a valid record of spool record version 1.
   - Acceptance check: after the checks of this feature have run the six scripts, every line of the spool parses as a JSON object, and `bin/telemetry.py --once` exports as many spans and logs as the spool has lines.
2. `R2.AC2` WHILE telemetry is enabled, IF `state/telemetry/` does not exist, THEN the system SHALL create it before it appends a record.
   - Acceptance check: in a factory with no `state/telemetry/`, one call of `bin/with-lock.sh` leaves a spool with one `lock.run` record.
3. `R2.AC3` WHEN several hooked scripts append records at the same time, the system SHALL keep each record on a line of its own, whole.
   - Acceptance check: 8 calls of `bin/with-lock.sh` started together, on 8 resources, 25 times each, with a command line of 3000 bytes in `full` capture, leave 200 lines that each parse as a record, and 200 `lock.run` spans are exported.
4. `R2.AC4` WHILE telemetry is enabled, WHEN a hooked script other than `bin/close.py` runs, the system SHALL send no request to the endpoint.
   - Acceptance check: with the endpoint at a listening mock collector, runs of the five scripts each append their records, and the mock collector has received no request.
5. `R2.AC5` IF a hooked script cannot append to the spool, THEN it SHALL exit with the status that it gives with telemetry disabled.
   - Acceptance check: with `state/telemetry` made a regular file, `bin/with-lock.sh` with a command that exits 7 exits 7, and the other hooked scripts exit as in the same run with telemetry disabled.
6. `R2.AC6` IF a hooked script cannot append to the spool, THEN it SHALL give on standard output what it gives with telemetry disabled.
   - Acceptance check: in the run of `R2.AC5`, the standard output of `bin/with-lock.sh` is the command's alone, and that of each other hooked script is the same as with telemetry disabled.
7. `R2.AC7` IF a hooked script cannot append to the spool, THEN it SHALL print on standard error a line that names `state/telemetry`, with no Python traceback.
   - Acceptance check: in the run of `R2.AC5`, the error output of each hooked script has a line naming `state/telemetry`, and no line `Traceback`.
8. `R2.AC8` WHEN `OTEL_EXPORTER_OTLP_ENDPOINT` is absent from the environment and set in `factory.env`, the system SHALL write records.
   - Acceptance check: with the endpoint only in `factory.env`, a call of `bin/with-lock.sh` and one of `bin/notify.sh` each append a record.
9. `R2.AC9` WHEN a hooked script writes a record about a worktree of the factory folder that has an item, the system SHALL name that item in the record.
   - Acceptance check: a call of `bin/with-lock.sh` started in `wt/repo/feat` of the scratch factory, whose `board/STATUS.md` gives `feat` the item `B`, is exported with the `traceId` of item `B` that `otel-core-and-exporter` defines; so are a call of `bin/approve.sh` and one of `bin/preflight-delivery.sh` given that worktree.
10. `R2.AC10` WHEN a hooked script writes a record about no worktree, or about a worktree that has no item, the system SHALL name no item in the record.
    - Acceptance check: a call of `bin/with-lock.sh` started outside any git worktree, and one started in a worktree that no row of `board/STATUS.md` names, are exported with the `traceId` of the round.
11. `R2.AC11` WHEN a hooked script writes a span, the system SHALL give it the time at which the call began as its start and the time at which it ended as its end, to the millisecond.
    - Acceptance check: for a call of each script that writes a span, the test reads the clock to the microsecond just before and just after the call; the exported start is not before the first reading and the end not after the second, with 10 ms allowed for rounding, and the start is not after the end.

### R3 A span for each run under a lock

**User Story:** As an operator, I want to see every run of a command under an exclusive resource, how long it waited and held the resource, and how it ended, so that I can tell where the round spends its time and why a resource was left dirty.

#### Acceptance Criteria

1. `R3.AC1` WHEN a call of `bin/with-lock.sh` that took the lock of its resource ends, the system SHALL write one span named `lock.run`.
   - Acceptance check: one call of `bin/with-lock.sh plain -- true` is exported as exactly one span named `lock.run`.
2. `R3.AC2` The system SHALL give each `lock.run` span the attribute `lock.resource`, whose value is the name of the resource.
   - Acceptance check: the span of a call on the resource `plain` has `lock.resource` = `plain`.
3. `R3.AC3` The system SHALL give each `lock.run` span the integer attribute `exit_code`, whose value is the exit status of that call of `bin/with-lock.sh`.
   - Acceptance check: calls whose command exits 0 and 7, and one stopped by `--run-timeout`, are exported with `exit_code` 0, 7 and 124.
4. `R3.AC4` The system SHALL give a `lock.run` span the status `error` when its `exit_code` is not 0, and the status `ok` when it is 0.
   - Acceptance check: the spans of the calls of `R3.AC3` have `status.code` 1, 2 and 2.
5. `R3.AC5` The system SHALL give each `lock.run` span the integer attribute `wait_ms`, the milliseconds from the start of the call to the moment it took the lock.
   - Acceptance check: a call that waits behind a holder that keeps the resource for 2 seconds after the call started has `wait_ms` of at least 1500 and at most the call's own duration measured by the test; a call on a free resource has `wait_ms` lower than its duration.
6. `R3.AC6` The system SHALL give each `lock.run` span the integer attribute `hold_ms`, the milliseconds from the moment the call took the lock to the moment it released it.
   - Acceptance check: a call whose command sleeps 0.5 seconds has `hold_ms` of at least 500 and at most the call's own duration measured by the test.
7. `R3.AC7` The system SHALL give each `lock.run` span the boolean attribute `timed_out`, true when `--run-timeout` stopped the command and false otherwise.
   - Acceptance check: the call stopped by `--run-timeout` has `timed_out` = `true`; the others of `R3.AC3` have `false`.
8. `R3.AC8` The system SHALL give each `lock.run` span the boolean attribute `dirty`, true when the resource is marked dirty at the end of the call and false otherwise.
   - Acceptance check: a call on a resource whose post hook fails has `dirty` = `true`, and the resource's `.dirty` file exists; a call whose post hook succeeds has `dirty` = `false`.
9. `R3.AC9` WHEN a call of `bin/with-lock.sh` is started in a git worktree, the system SHALL give its `lock.run` span the attribute `worktree`, whose value is the top folder of that worktree.
   - Acceptance check: a call started in a subfolder of `wt/repo/feat` of the scratch factory is exported with `worktree` = `<factory>/wt/repo/feat`; a call started outside any git worktree has no `worktree` attribute.
10. `R3.AC10` WHEN a call of `bin/with-lock.sh` is started in a git worktree, the system SHALL give its `lock.run` span the attribute `commit_sha`, the full identifier of the commit that the worktree's `HEAD` named when the call took the lock.
    - Acceptance check: the exported `commit_sha` equals `git rev-parse HEAD` of that worktree, read by the test before the call.
11. `R3.AC11` The system SHALL put the command line of a call of `bin/with-lock.sh` in the content of its `lock.run` span, under the name `command`.
    - Acceptance check: a call whose command holds a marker text is exported in `full` capture with an attribute `command` that holds the marker; in `metadata` capture no received body holds the marker.
12. `R3.AC12` WHEN a call of `bin/with-lock.sh` in run mode ends without taking the lock, the system SHALL write one `lock.run` span with its `exit_code` and without `hold_ms`.
    - Acceptance check: a call that gives up after `--timeout` behind a holder, and a call on a dirty resource, are exported as `lock.run` spans with `exit_code` 75 and 76 and no `hold_ms` attribute.
13. `R3.AC13` WHEN a call of `bin/with-lock.sh` that holds the lock is ended by `SIGTERM`, `SIGINT` or `SIGHUP`, the system SHALL write its `lock.run` span with the exit status the call ends with.
    - Acceptance check: a call whose wrapper and command are both sent `SIGTERM` while the command sleeps is exported as a `lock.run` span with `exit_code` 143.
14. `R3.AC14` WHEN `bin/with-lock.sh` runs with `--recover`, with `--clear`, or with arguments it refuses, the system SHALL write no `lock.run` span.
    - Acceptance check: after one call of each, the spool has no `lock.run` record.

### R4 A log for each incident of a lock

**User Story:** As an operator, I want each incident of a resource (dirty, timed out, recovered, cleared) in the same backend as the runs, so that I can see it next to the run that caused it.

#### Acceptance Criteria

1. `R4.AC1` WHEN `bin/with-lock.sh` appends a line to `incidents.log`, the system SHALL write one log record for that line.
   - Acceptance check: after a run stopped by `--run-timeout`, a run whose post hook fails, a `--recover` that fails, a `--recover` that succeeds and a `--clear`, the number of exported incident logs equals the number of lines those calls added to `incidents.log`.
2. `R4.AC2` The system SHALL give each incident log the attributes `lock.resource`, the name of the resource, and `lock.incident`, the kind of the incident as `incidents.log` names it.
   - Acceptance check: the logs of `R4.AC1` carry `lock.incident` = `timed-out`, `dirty`, `recover-failed`, `recovered` and `cleared`, each with its resource.
3. `R4.AC3` The system SHALL give an incident log the severity `WARN` when its kind is `dirty`, `timed-out` or `recover-failed`, and `INFO` otherwise.
   - Acceptance check: the logs of `R4.AC1` arrive with `severityText` `WARN` for the first three kinds and `INFO` for `recovered` and `cleared`.
4. `R4.AC4` The system SHALL put the text of the incident line in the content of its log, under the name `lock.incident.detail`.
   - Acceptance check: the log of a run stopped by `--run-timeout`, whose command holds a marker text, has `lock.incident.detail` with the marker in `full` capture; in `metadata` capture no received body holds the marker.
5. `R4.AC5` WHEN a call of `bin/with-lock.sh` in run mode writes an incident, the system SHALL give its log the span identifier of that call's `lock.run` span.
   - Acceptance check: the log of the run stopped by `--run-timeout` has the `spanId` and `traceId` of that run's `lock.run` span.

### R5 A span for each approval

**User Story:** As an operator, I want to see each approval of a Walden phase that was given or refused, and why it was refused, so that I can follow how a specification moved.

#### Acceptance Criteria

1. `R5.AC1` WHEN a call of `bin/approve.sh` that accepted its arguments ends, the system SHALL write one span named `walden.approve`.
   - Acceptance check: an approved call, a refused call, and a call that could not check are each exported as one span named `walden.approve`.
2. `R5.AC2` The system SHALL give each `walden.approve` span the attributes `walden.feature` and `walden.phase`, whose values are the feature and the phase of the call.
   - Acceptance check: a call with `feat design` is exported with `walden.feature` = `feat` and `walden.phase` = `design`.
3. `R5.AC3` The system SHALL give each `walden.approve` span the integer attribute `exit_code`, the exit status of the call, and the status `ok` when it is 0 and `error` otherwise.
   - Acceptance check: the three calls of `R5.AC1` are exported with `exit_code` 0, 1 and 2, and `status.code` 1, 2 and 2.
4. `R5.AC4` The system SHALL give each `walden.approve` span the attribute `approve.outcome`: `approved` for exit status 0, `refused` for 1, and `unchecked` for 2.
   - Acceptance check: the three calls of `R5.AC1` carry those three values.
5. `R5.AC5` WHEN `bin/approve.sh` refuses an approval, the system SHALL give its span the attribute `approve.reason`, the text of the first line of its output that starts with `REFUSED`, without that word.
   - Acceptance check: a call refused because the last round 0 found a major has `approve.reason` equal to the text after `REFUSED ` on the first such line of its output.
6. `R5.AC6` The system SHALL give each `walden.approve` span the attributes `worktree` and `commit_sha` of the worktree it was given, when that folder is a git worktree with a commit.
   - Acceptance check: the approved call is exported with `worktree` = `<factory>/wt/repo/feat` and `commit_sha` equal to that worktree's `git rev-parse HEAD`.
7. `R5.AC7` WHEN `bin/approve.sh` refuses its arguments, the system SHALL write no `walden.approve` span.
   - Acceptance check: calls with no argument, with the phase `bogus`, and with four arguments leave the spool with no `walden.approve` record.

### R6 A span for each preflight of a delivery

**User Story:** As an operator, I want to see each check of a head before delivery and how many findings it had, so that I can tell how often a head was refused before it was ready.

#### Acceptance Criteria

1. `R6.AC1` WHEN a call of `bin/preflight-delivery.sh` that accepted its arguments ends, the system SHALL write one span named `delivery.preflight`.
   - Acceptance check: a clean call and a refused call are each exported as one span named `delivery.preflight`.
2. `R6.AC2` The system SHALL give each `delivery.preflight` span the integer attribute `exit_code`, the exit status of the call, and the status `ok` when it is 0 and `error` otherwise.
   - Acceptance check: the clean call is exported with `exit_code` 0 and `status.code` 1; the refused call with `exit_code` 1 and `status.code` 2.
3. `R6.AC3` The system SHALL give each `delivery.preflight` span the attribute `delivery.outcome`: `passed` for exit status 0, `refused` for 1, and `unchecked` for 2.
   - Acceptance check: the clean call carries `passed`, the refused call `refused`, and a call whose factory check exits 3 `unchecked`.
4. `R6.AC4` The system SHALL give each `delivery.preflight` span the integer attribute `delivery.findings`, the number of lines of its output that start with `REFUSED`.
   - Acceptance check: a call refused for an uncommitted file and a local path in a tracked file has `delivery.findings` = 2; the clean call has 0.
5. `R6.AC5` The system SHALL give each `delivery.preflight` span the attribute `delivery.features`: the features it was given, separated by a space, or `--all`.
   - Acceptance check: calls with `feat-a feat-b` and with `--all` carry `feat-a feat-b` and `--all`; a call with no feature has no `delivery.features` attribute.
6. `R6.AC6` The system SHALL give each `delivery.preflight` span the attributes `worktree` and `commit_sha` of the worktree it was given.
   - Acceptance check: the clean call is exported with `worktree` = `<factory>/wt/repo/feat` and `commit_sha` equal to that worktree's `git rev-parse HEAD`.
7. `R6.AC7` WHEN `bin/preflight-delivery.sh` refuses its arguments, the system SHALL write no `delivery.preflight` span.
   - Acceptance check: calls with no argument and with an unknown option leave the spool with no `delivery.preflight` record.

### R7 A log for each notification

**User Story:** As an operator, I want each notification the factory sent me in the backend, so that I can see when and how often the factory waited on me.

#### Acceptance Criteria

1. `R7.AC1` WHEN `bin/notify.sh` notifies the operator, the system SHALL write one log record with the attribute `event.name` = `operator.notify`.
   - Acceptance check: one call of `bin/notify.sh "title" "body"` is exported as exactly one log with `event.name` = `operator.notify`.
2. `R7.AC2` The system SHALL give each `operator.notify` log the body of the title that the notification showed, with the name of the round in front of it as `bin/notify.sh` writes it.
   - Acceptance check: with `ROUND=r1` in `factory.env`, the call of `R7.AC1` is exported with the body `[r1] title`.
3. `R7.AC3` The system SHALL put the body of a notification in the content of its log, under the name `notify.body`.
   - Acceptance check: a call whose body is a marker text is exported in `full` capture with `notify.body` holding the marker; in `metadata` capture no received body holds the marker.
4. `R7.AC4` The system SHALL give each `operator.notify` log the attribute `notify.channel`: `herdr`, `desktop` or `bell`, the way the notification was shown.
   - Acceptance check: inside a stand-in Herdr the log carries `herdr`; with stand-ins for `herdr`, `osascript` and `notify-send` that all fail first on the path, it carries `bell`.
5. `R7.AC5` WHEN `bin/notify.sh` runs without a title, the system SHALL write no `operator.notify` record.
   - Acceptance check: a call with no argument and one with `--help` leave the spool with no record.

### R8 A log for each change of the team

**User Story:** As an operator, I want to see when each agent was started and removed, so that I can read the backend against the team that was working.

#### Acceptance Criteria

1. `R8.AC1` WHEN `bin/agents.py up` or `bin/agents.py add` starts an agent, the system SHALL write one log record with `event.name` = `agent.lifecycle` and `agent.action` = `start` for that agent.
   - Acceptance check: with a stand-in Herdr, `up` with a team of two agents and then `add` of a third are exported as three such logs.
2. `R8.AC2` The system SHALL give each `agent.lifecycle` log of a started agent the attributes `agent.name`, `agent.role`, `agent.kind` and `agent.pane`, from its row of `team.tsv` and the pane it was started in.
   - Acceptance check: the log of each agent of `R8.AC1` carries its name, role and kind as `team.tsv` gives them, and the pane that `state/panes.tsv` records for it.
3. `R8.AC3` WHEN `bin/agents.py remove` removes an agent, the system SHALL write one log record with `event.name` = `agent.lifecycle`, `agent.action` = `remove` and `agent.name` of that agent.
   - Acceptance check: `remove` of one agent is exported as one such log with its name.
4. `R8.AC4` IF `bin/agents.py` fails to start an agent, THEN the system SHALL write one log record with `event.name` = `agent.lifecycle`, `agent.action` = `start-failed`, severity `ERROR` and `agent.name` of that agent.
   - Acceptance check: with a stand-in Herdr whose `agent start` always fails, `add` exits 1 and is exported as one such log.
5. `R8.AC5` WHEN `bin/agents.py` runs `list`, or runs with `--dry-run`, the system SHALL write no record.
   - Acceptance check: after `list`, `up --dry-run` and `add <name> --dry-run`, the spool has no record.

### R9 Closing the round closes its telemetry

**User Story:** As an operator, I want the end of the round in the backend, with nothing left unsent and no exporter left running, so that a closed round leaves a complete trace and no process behind.

#### Acceptance Criteria

1. `R9.AC1` WHEN `bin/close.py` closes the round, the system SHALL write one log record with `event.name` = `round.closed`, naming no item.
   - Acceptance check: a run of `bin/close.py` that exits 0 is exported as one log with `event.name` = `round.closed` and the `traceId` of the round.
2. `R9.AC2` The system SHALL give the `round.closed` log the integer attributes `close.worktrees.needed`, `close.worktrees.unneeded` and `close.worktrees.removed`, the three numbers of the line "worktrees of wt/" that `bin/close.py` prints.
   - Acceptance check: a run that prints `worktrees of wt/: 1 still needed, 2 not needed and still there, 0 removed` is exported with the values 1, 2 and 0.
3. `R9.AC3` IF `bin/close.py` does not close the round, THEN the system SHALL write no `round.closed` record.
   - Acceptance check: a run that exits 1 because the folder has no product, and one that exits 2 for an unknown argument, leave the spool with no `round.closed` record.
4. `R9.AC4` WHEN `bin/close.py` closes the round while a daemon of `bin/telemetry.py` of the factory runs, the system SHALL stop that daemon before it returns, whether telemetry is enabled or disabled.
   - Acceptance check: with a daemon started by `bin/telemetry.py --daemon`, after `bin/close.py` returns, the daemon's pid is no longer a running process; the same holds when the endpoint was unset before `bin/close.py` ran.
5. `R9.AC5` WHILE telemetry is enabled, WHEN `bin/close.py` closes the round, the system SHALL export the records of the spool, `round.closed` included, before it returns.
   - Acceptance check: with records of other scripts in the spool, no daemon and a mock collector that answers 200, the mock collector has received those records and the `round.closed` log when `bin/close.py` returns, and `bin/telemetry.py --status` shows 0 bytes pending.
6. `R9.AC6` IF the export of `R9.AC5` fails or cannot run, THEN `bin/close.py` SHALL exit with the status it gives with telemetry disabled.
   - Acceptance check: with the endpoint at a port where nothing listens, with a collector that answers 503, and with `bin/telemetry.py` removed from the factory, `bin/close.py` exits 0.
7. `R9.AC7` IF the export of `R9.AC5` fails or cannot run, THEN `bin/close.py` SHALL print on standard error one line that says the telemetry of the round was not all exported.
   - Acceptance check: in the three runs of `R9.AC6`, the error output of `bin/close.py` has one such line, and no line `Traceback`; its standard output is the same as with telemetry disabled.
8. `R9.AC8` IF the collector does not answer the export of `R9.AC5`, THEN `bin/close.py` SHALL end that export within the time of `OTEL_EXPORTER_OTLP_TIMEOUT` and 5 seconds more.
   - Acceptance check: with `OTEL_EXPORTER_OTLP_TIMEOUT=500` and a mock collector that holds every answer for 20 seconds, `bin/close.py` returns before 6 seconds have passed, in a scratch factory where the same run with telemetry disabled takes under 1 second.

## Non-Functional Requirements

- `NFR1` Zero dependencies and portability: the hooks use Bash 3.2 and the standard library of Python 3.9 or later and nothing else, no GNU-only option, and leave no `__pycache__` or `.pyc` in `scripts/` or `bin/`. Bridged by every criterion: the checks run under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin`.
- `NFR2` No cost when off: while telemetry is disabled a hook writes no file, starts no process for telemetry and sends nothing. Bridged by `R1.AC1`, `R1.AC2` and `R1.AC3`.
- `NFR3` Never break a factory command: telemetry never changes the exit status of a hooked script or its standard output, also when the spool cannot be written or the collector is down. Bridged by `R1.AC3`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R9.AC6` and `R9.AC7`.
- `NFR4` Non-blocking: a hook appends one line to a local file. It opens no network connection, takes no lock and does not wait for the exporter; only `bin/close.py` runs the exporter, and waits at most the bound of `R9.AC8`. Bridged by `R2.AC3`, `R2.AC4` and `R9.AC8`.
- `NFR5` One format: every record that a hook writes is a valid record of spool record version 1, exported by `bin/telemetry.py` with no change to that script's reading of the spool. Bridged by `R2.AC1`.
- `NFR6` Privacy: a command line, the text of an incident and the body of a notification are content, exported only in `full` capture; everything else is cleaned by the exporter of `otel-core-and-exporter`. Bridged by `R3.AC11`, `R4.AC4` and `R7.AC3`.

## Constraints And Dependencies

- `C1` This feature depends on `otel-core-and-exporter`: on its spool record version 1, its settings rule, its identifiers of items and of the round, `bin/telemetry.py --once`, `--stop` and `--status`, and its mock collector `tests/mock-collector.py`. That feature is merged into this worktree before the design of this one is written.
- `C2` The scripts changed are the six hooked scripts. A helper that more than one of them uses lives in `scripts/` and is copied to `bin/` as the other scripts are, or is written in each script.
- `C3` No environment variable is added. The hooks read the settings of `otel-core-and-exporter`, and only to know whether telemetry is enabled.
- `C4` The checks run against a scratch factory made by `tests/lib.sh#new_factory`, with stand-ins for Herdr and Walden as the existing tests use them, and a mock collector on `127.0.0.1`. No check touches the lock folder of the machine, a real Herdr, or any address but `127.0.0.1`, and no check notifies the person who runs it: the checks of `bin/notify.sh` run the real script with stand-ins for `herdr`, `osascript` and `notify-send`.
- `C5` `tests/lint.sh`, `tests/run.sh`, and `PATH=/usr/bin:/bin:/usr/sbin:/sbin tests/run.sh` pass.
- `C6` No observability vendor, host name, LAN address, user path or private name appears in any tracked file.

## Out Of Scope

- Starting the daemon of `bin/telemetry.py` from `bin/agents.py up`, spans of item phases, metrics of the factory, and logs read from the board: the feature `factory-metrics-and-lifecycle`.
- Spans of agent turns and tool calls, and linking a `lock.run` span to the tool call that started it: the feature `agent-session-tracing`.
- Documentation in `SKILL.md`, `README.md`, `references/`, the templates of a factory and `CHANGELOG.md`: the feature `otel-docs-and-integration-tests`.
- Passing trace context to the command that `bin/with-lock.sh` runs, such as a `TRACEPARENT` variable.
- Records from the other scripts of the factory (`bin/status.py`, `bin/worktree.sh`, `bin/wait.py`, `bin/metrics.py`, `bin/view.py`, `bin/session-costs.py`, `bin/factory-adopt.py`, `bin/factory-init.sh`).
- A span for a call of `bin/with-lock.sh` that is killed with `SIGKILL`, or for `--recover` and `--clear`: their incidents are logged (`R4`), not timed.
- A measured time for the append of a record; see the note on "<1 ms" in the Introduction.
