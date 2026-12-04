---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-04T11:57:20Z
last_modified: 2026-12-04T11:57:20Z
approved_fingerprint: sha256:c9ce07fcd84b366f29e9268d05549f5a668420d7a3e495b8f6d75aa9b17162b2
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->

## Introduction

The feature `otel-core-and-exporter` adds `bin/telemetry.py`, which exports the records of the spool `state/telemetry/events.jsonl` to an OpenTelemetry collector, by hand (`--once`) or from a daemon (`--daemon`). The feature `script-event-hooks` makes six scripts of the factory write records there when they run. Neither of them records the state of the round itself: how many items are in each phase, how long an item stayed in a phase, which questions wait on the operator and how long the operator took to answer, what the reviews found, what the retrospective noted, and what `bin/status.py` shows under Attention. That state lives in the boards and in the answer of `bin/status.py --json`, which change when an agent or the operator edits a file, not when a script runs.

This feature makes `bin/telemetry.py` read that state at intervals, a *sample*, and turn each sample into records of the spool:

| Source | Records |
| --- | --- |
| `bin/status.py --json` | the gauges of the factory (`factory.items`, `factory.agents`, `factory.questions.blocking`, `factory.questions.non_blocking`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.attention.count`), and a log for each new line under Attention |
| the Items table of `board/STATUS.md` | a span `item.phase` for each phase an item leaves |
| the questions and decisions of `board/STATUS.md` | a log `operator.question` for each question, a log `operator.decision` for each answer, with the time it waited |
| the Findings table of each item's board | a log `review.finding` for each finding, and for each change of its state |
| the Signals of `RETRO.md` | a log `retro.signal` for each signal |

The daemon samples by itself. `bin/agents.py up` starts the daemon when telemetry is enabled, so a round that starts its team exports without another command. `bin/status.py` says, in its text, how far the export is behind.

In this document:

- *telemetry is enabled* and *telemetry is disabled*, *a setting*, *the spool*, *a record*, *the content* of a record, *the daemon*, *the mock collector* and *spool record version 1* have the meanings that the requirements and the design of `otel-core-and-exporter` give them. In short: telemetry is enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is set and not empty and `OTEL_SDK_DISABLED` is not `true`; a setting is read from the environment, or else from `factory.env`, and the environment wins; the content is exported only when `FACTORY_OTEL_CAPTURE` is `full`; the daemon is the background process that `bin/telemetry.py --daemon` starts;
- *a sample* is one reading of the factory folder by `bin/telemetry.py`: one run of `bin/status.py --json`, and one reading of `board/STATUS.md`, of the boards of the items and of `RETRO.md`. Its records are appended to the spool; the export sends them as it sends any record;
- *the time of a sample* is the time at which it began;
- *an item* is a row of the table under `## Items` of `board/STATUS.md`, named by its Item cell;
- *the board of an item* is the file `board/<item>-<feature>.md` that `bin/status.py` reads for that item;
- *the phase of an item* is read from its Phase cell, without the marks of Markdown and ignoring case: the first of `queued`, `preparation`, `reproduction`, `spec`, `round 0`, `implementation`, `review`, `delta`, `ready`, `integrated`, `delivered`, `merged`, `done` and `dropped` that the cell starts with, or `other` when it starts with none of them; it is written with `_` in place of a space, so `round 0` is `round_0`;
- *a question line* is a line under `### Blocking` or `### Non-blocking` of `## Waiting on the operator` that starts with `- **<n>**`, as `bin/status.py` counts them; its *number* is `<n>`, and when it is written as the template of `board/STATUS.md` writes it, `- **<n>** (YYYY-MM-DD HH:MM, <item>) — <text>`, its *asked time* and its *item* are the time and the item in the brackets;
- *a decision line* is a line under `## Decisions` that starts with `- YYYY-MM-DD HH:MM`; its *decided time* is that time, its *question* is the number after `question`, its *asked time* the time after `asked`, and its *mark* `(as recommended)` or `(changed)` at its end, when it has them;
- *a finding row* is a row of the table under `### Findings` of the board of an item, with the columns `Finding`, `Severity`, `What`, `Owner` and `State`; a row whose Finding cell holds `<` is the template's and is not a finding. Its *state* is the first word of its State cell, in lowercase;
- *a signal line* is a line under `## Signals` of `RETRO.md` written as `- YYYY-MM-DD HH:MM · <who> · <fact> · <source>`;
- *an Attention line* is one text of the list `attention` of `bin/status.py --json`;
- *the sampler state* is what samples remember between runs, in `state/telemetry/lifecycle.json`.

<!-- assumed: the times of the boards (YYYY-MM-DD HH:MM) are local times of the machine, as `date "+%Y-%m-%d %H:%M"` writes them for every agent of the factory (source: references/running.md and the Rules of a factory's PLAN.md). -->
<!-- assumed: `delta` is a phase of this feature although the template of STATUS.md does not list it: PLAN.md, Queue row D, names it among the phases of an item, and an orchestrator that writes a delta pass in the Phase cell starts the cell with that word. Any other text is `other`. -->
<!-- assumed: the texts that agents and the operator write in the boards (a question, a decision, the What of a finding, the fact of a signal) and the texts of Attention, which quote owners, paths and the output of a factory's own checks, are content: exported only in `full` capture, as the command lines and notification bodies of `script-event-hooks` are (source: constitution, hard invariant 5). -->
<!-- assumed: `incidents.log` is not read by this feature. It is the lock folder's file, shared by every factory of the machine, and its lines do not name the factory that wrote them; each line that this factory's `bin/with-lock.sh` writes is already a log of `script-event-hooks` (R4 there), and a resource that another factory left dirty is a line under Attention, which R8 records. -->
<!-- assumed: `bin/status.py --json` keeps its keys and its format 1 unchanged, enabled or disabled; the lag of the export is a line of the text only. A new key is allowed by the format's own rule, but the format is a contract that PLAN.md reserves to the operator, and nothing here needs one. -->

## Requirements

### R1 Nothing changes while telemetry is disabled

**User Story:** As an operator who does not use telemetry, I want the scripts of the factory to behave as they do today, so that this feature costs me nothing.

#### Acceptance Criteria

1. `R1.AC1` WHILE telemetry is disabled, WHEN `bin/telemetry.py --sample` runs, the system SHALL leave `state/telemetry/` as it was, creating, changing and removing no file there.
   - Acceptance check: with the endpoint unset, a board with items, questions, decisions, findings and signals, and the mock collector listening, a listing of `state/telemetry/` with sizes is the same before and after the run (a missing folder stays missing), and the mock collector has received no request.
2. `R1.AC2` WHILE telemetry is disabled, WHEN `bin/agents.py up` runs, the system SHALL run no `bin/telemetry.py`.
   - Acceptance check: with `bin/telemetry.py` of the scratch factory replaced by a stand-in that records each call, `up` with a stand-in Herdr leaves the stand-in's record empty, with the endpoint unset and with `OTEL_SDK_DISABLED=true`.
3. `R1.AC3` WHILE telemetry is disabled, WHEN `bin/status.py` runs, the system SHALL print the text that it prints without this feature.
   - Acceptance check: the output of `bin/status.py` has no line that starts with `telemetry`, with the endpoint unset and with `OTEL_SDK_DISABLED=true`; the test file of `bin/status.py` that exists before this feature passes with no change.
4. `R1.AC4` WHILE telemetry is disabled, WHEN `bin/telemetry.py --sample` runs, the system SHALL exit with status 0.
   - Acceptance check: the runs of `R1.AC1` exit 0, with the endpoint unset and with `OTEL_SDK_DISABLED=true`.

### R2 Taking samples

**User Story:** As an operator, I want the state of the round read at regular intervals while the round runs, and on demand, so that the backend follows the round without anyone running a command for it.

#### Acceptance Criteria

1. `R2.AC1` WHILE telemetry is enabled, WHEN `bin/telemetry.py --sample` runs, the system SHALL take one sample and append its records to the spool.
   - Acceptance check: in a scratch factory with two items, one question and one Attention line, after `--sample` the spool holds the metric records of R3 with the time of that sample, and `bin/telemetry.py --once` exports them to the mock collector.
2. `R2.AC2` WHEN `bin/telemetry.py --sample` runs, the system SHALL send no request to the endpoint.
   - Acceptance check: with the endpoint at a listening mock collector, `--sample` appends records and the mock collector has received no request.
3. `R2.AC3` WHEN `bin/telemetry.py --once` runs, the system SHALL take no sample.
   - Acceptance check: in a scratch factory with items and questions and no spool, `--once` exits 0, sends no request, and leaves no `events.jsonl` and no `lifecycle.json`.
4. `R2.AC4` WHILE the daemon runs, the system SHALL take a sample when the daemon starts, and another each time the sample interval has passed since the last one began: 60 seconds, or the seconds that the option `--sample-interval` of `--daemon` gives.
   - Acceptance check: with `--daemon --interval 0.2 --sample-interval 1`, after 3.5 seconds the mock collector has received `factory.items` points with 3 or 4 distinct times, each at least 0.9 seconds after the one before; with `--daemon --interval 0.2` alone, after 3 seconds it has received them with one time.
5. `R2.AC5` IF `--sample-interval` is given without `--daemon`, or with a value that is not a finite number greater than 0, THEN the system SHALL exit with status 2 and print its usage on standard error.
   - Acceptance check: `--once --sample-interval 1`, `--daemon --sample-interval 0` and `--daemon --sample-interval nan` each exit 2, with the usage on standard error and no daemon running after them.
6. `R2.AC6` IF `bin/status.py --json` exits with a status other than 0, prints no JSON object, or has not ended after 60 seconds, THEN the system SHALL write no record of R3 and R8 for that sample.
   - Acceptance check: with `bin/status.py` replaced by a stand-in that exits 1, then by one that prints `not json`, then by one that sleeps past the limit, each `--sample` appends no metric record and no `factory.attention` log, and the stand-in that sleeps is no longer running when `--sample` returns.
7. `R2.AC7` IF `bin/status.py --json` fails as in `R2.AC6`, THEN the system SHALL still write the records of R4 to R7 for that sample.
   - Acceptance check: with the stand-in that exits 1 and a board with a new question, a new decision, a new finding and a new signal, `--sample` appends one `operator.question`, one `operator.decision`, one `review.finding` and one `retro.signal` record.
8. `R2.AC8` IF `bin/status.py --json` fails as in `R2.AC6`, THEN `bin/telemetry.py --sample` SHALL exit with status 1 and print on standard error one line that names `bin/status.py`, with no Python traceback.
   - Acceptance check: the three runs of `R2.AC6` each exit 1 with one error line naming `bin/status.py` and no line `Traceback`.
9. `R2.AC9` WHILE the daemon runs, IF a sample fails, THEN the daemon SHALL keep running and take the next sample at its interval.
   - Acceptance check: with the stand-in that exits 1, `--daemon --interval 0.2 --sample-interval 1` is still running after 2.5 seconds; once the stand-in is replaced by the real `bin/status.py`, `factory.items` points reach the mock collector with no other command.

### R3 Gauges of the factory

**User Story:** As an operator, I want the numbers of the round as time series in my backend, so that I can see at a glance where items wait, how busy the team is, and what holds the round.

Each metric is a gauge of spool record version 1, named and measured as this table says. Its values come from the answer of `bin/status.py --json` of that sample.

| Metric | Unit | One point for each | Attributes of a point | Value |
| --- | --- | --- | --- | --- |
| `factory.items` | `{item}` | phase that has at least one item | `factory.item.phase` | the number of items in that phase |
| `factory.agents` | `{agent}` | status that at least one agent has | `agent.status` | the number of agents with that status |
| `factory.questions.blocking` | `{question}` | sample | none | the number of blocking questions |
| `factory.questions.non_blocking` | `{question}` | sample | none | the number of non-blocking questions |
| `factory.lock.held_seconds` | `s` | resource held | `lock.resource`, `lock.held_by` | the seconds since the holder took the resource |
| `factory.disk.free_gb` | `GBy` | sample | none | the free space of the disk of the factory folder, in gigabytes |
| `factory.attention.count` | `{line}` | sample | none | the number of Attention lines |

#### Acceptance Criteria

1. `R3.AC1` WHEN a sample has the answer of `bin/status.py --json`, the system SHALL write one `factory.items` point for each phase that at least one item is in, with that phase as `factory.item.phase` and the number of items in it as value.
   - Acceptance check: with the Phase cells `spec (requirements)`, `Spec`, `round 0 (design)` and `waiting`, the exported points are `spec` 2, `round_0` 1 and `other` 1, and no other.
2. `R3.AC2` WHEN a sample has the answer of `bin/status.py --json`, the system SHALL write one `factory.agents` point for each status that at least one agent of `team.tsv` has, with that status as `agent.status` and the number of agents with it as value.
   - Acceptance check: with a team of three agents and a stand-in Herdr that reports one `working` and one `idle`, the points are `working` 1, `idle` 1 and `not running` 1.
3. `R3.AC3` WHEN a sample has the answer of `bin/status.py --json`, the system SHALL write one `factory.questions.blocking` point whose value is the number of question lines under `### Blocking`.
   - Acceptance check: with two lines under Blocking and one under Non-blocking, the point is 2; with none, it is 0.
4. `R3.AC4` WHEN a sample has the answer of `bin/status.py --json`, the system SHALL write one `factory.questions.non_blocking` point whose value is the number of question lines under `### Non-blocking`.
   - Acceptance check: in the board of `R3.AC3`, the point is 1; with none, it is 0.
5. `R3.AC5` WHEN a sample has the answer of `bin/status.py --json`, the system SHALL write one `factory.lock.held_seconds` point for each resource held in the lock folder of the factory, with `lock.resource`, `lock.held_by` (`this factory` or `another factory`, as `bin/status.py` says it), and the seconds since the time of its holder's owner line as value.
   - Acceptance check: with a lock folder of the scratch factory where the test wrote a held lock whose owner line says it was taken 120 seconds before the sample, the point has its resource name, `this factory`, and a value of at least 120 and at most 120 plus the seconds the test measured around the sample.
6. `R3.AC6` IF the owner line of a held resource has no time that can be read, THEN the system SHALL write no `factory.lock.held_seconds` point for that resource.
   - Acceptance check: a held lock whose owner file holds `unsigned` gives no point, and the points of the other metrics are written.
7. `R3.AC7` WHEN a sample has the answer of `bin/status.py --json`, the system SHALL write one `factory.disk.free_gb` point whose value is the free space that the answer gives.
   - Acceptance check: the value is within 1 of the free gigabytes that the test reads for the scratch factory's disk just before and after the sample.
8. `R3.AC8` WHEN a sample has the answer of `bin/status.py --json`, the system SHALL write one `factory.attention.count` point whose value is the number of Attention lines of the answer.
   - Acceptance check: with a dirty resource and a disk below its limit (`FACTORY_LOW_DISK_GB` above the free space), the value is 2; without them, 0.
9. `R3.AC9` The system SHALL give each metric of R3 the unit that the table of R3 gives it.
   - Acceptance check: each exported metric of a sample has the `unit` of the table.
10. `R3.AC10` The system SHALL give every metric point of a sample the time of that sample.
    - Acceptance check: all points of one `--sample` have one `timeUnixNano`, not before the test's clock reading just before the run and not after the one just after it.
11. `R3.AC11` WHEN a point that the previous sample wrote for a metric and its attributes has no counterpart in the sample that follows, the system SHALL write that point once with the value 0.
    - Acceptance check: after a sample with one item in `spec` and a lock held, the item moved to `review` and the lock removed, the next sample writes `factory.items` `spec` 0 and `factory.lock.held_seconds` 0 for that resource; the sample after it writes neither.

### R4 How long each item stayed in each phase

**User Story:** As an operator, I want each phase of each item as a span in the item's trace, so that I can see where the time of an item went.

#### Acceptance Criteria

1. `R4.AC1` WHEN a sample finds an item in a phase other than the one the sampler state holds for it, the system SHALL write one span named `item.phase` for the phase the item left.
   - Acceptance check: after a sample with item `A` in `spec`, a second sample with the Phase cell of `A` changed to `round 0 (design)` appends exactly one `item.phase` record; a third sample with nothing changed appends none.
2. `R4.AC2` The system SHALL give each `item.phase` span the attribute `factory.item.phase`, the phase that the item left.
   - Acceptance check: the span of `R4.AC1` has `factory.item.phase` = `spec`; after the cell becomes `implementation`, the next span has `round_0`.
3. `R4.AC3` The system SHALL give each `item.phase` span the attribute `factory.item.next_phase`, the phase that the item entered.
   - Acceptance check: the span of `R4.AC1` has `factory.item.next_phase` = `round_0`.
4. `R4.AC4` The system SHALL give each `item.phase` span as start the time of the first sample that found the item in that phase, and as end the time of the sample that found it in another.
   - Acceptance check: the test reads the clock just before and after each `--sample`, each a separate run; the exported start lies between the readings around the first sample, and the end between those around the sample that found the change.
5. `R4.AC5` The system SHALL name in each `item.phase` record the item it is about.
   - Acceptance check: the span of `R4.AC1` is exported with the `traceId` of item `A` that `otel-core-and-exporter` defines.
6. `R4.AC6` The system SHALL give each `item.phase` span the boolean attribute `factory.item.phase.entry_seen`: true for a phase whose entry a sample saw, false for the phase in which the first sample that found the item found it.
   - Acceptance check: in `R4.AC2`, the `spec` span has `false` and the `round_0` span has `true`.

### R5 Questions to the operator and their answers

**User Story:** As an operator, I want each question that the factory asked me, and each of my answers with the time it waited, in the backend, so that I can see how much of the round waited on me.

#### Acceptance Criteria

1. `R5.AC1` WHEN a sample finds a question line whose number no earlier sample recorded, the system SHALL write one log with the attribute `event.name` = `operator.question`.
   - Acceptance check: a board with one question under Blocking and one under Non-blocking gives two `operator.question` logs after one sample, and none after a second sample.
2. `R5.AC2` The system SHALL give each `operator.question` log the attributes `operator.question.number`, the number of its line, and the boolean `operator.question.blocking`, true for a line under `### Blocking`.
   - Acceptance check: the logs of `R5.AC1` carry their numbers, and `true` and `false`.
3. `R5.AC3` The system SHALL give each `operator.question` log the boolean attribute `operator.question.by_default`, true for a line that says `Decided by default:` and false for any other.
   - Acceptance check: a non-blocking line with `Decided by default: A` has `true`; the blocking line of `R5.AC1` has `false`.
4. `R5.AC4` The system SHALL give each `operator.question` log the asked time of its line as its time, or the time of the sample for a line that has no asked time.
   - Acceptance check: a question asked `2026-12-04 09:30` is exported with the `timeUnixNano` of that local time; a line `- **7** — text` is exported with the time of its sample.
5. `R5.AC5` The system SHALL name in each `operator.question` log the item of its line that is an item of `## Items`, and no item for any other line.
   - Acceptance check: a question of item `A` is exported with the `traceId` of item `A`; one of `all` with the `traceId` of the round.
6. `R5.AC6` The system SHALL put the text of a question line in the content of its log, under the name `operator.question.text`.
   - Acceptance check: a question whose text holds a marker is exported in `full` capture with `operator.question.text` holding the marker; in `metadata` capture no received body holds the marker.
7. `R5.AC7` WHEN a sample finds a decision line that no earlier sample recorded, the system SHALL write one log with `event.name` = `operator.decision` and, when the line names its question, `operator.question.number`.
   - Acceptance check: a decision line `- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)` gives one `operator.decision` log with `operator.question.number` = `3` after one sample, and none after a second sample.
8. `R5.AC8` WHEN a decision line has an asked time, the system SHALL give its log the integer attribute `wait_seconds`, the seconds from the asked time to the decided time.
   - Acceptance check: the log of `R5.AC7` has `wait_seconds` = 2700; a decision line without `(asked …)` has no `wait_seconds`.
9. `R5.AC9` WHEN a decision line has a mark, the system SHALL give its log the attribute `operator.decision.outcome`: `as recommended` or `changed`.
   - Acceptance check: the log of `R5.AC7` has `as recommended`; a line ending `(changed)` has `changed`; a line without a mark has no such attribute.
10. `R5.AC10` The system SHALL give each `operator.decision` log the decided time of its line as its time.
    - Acceptance check: the log of `R5.AC7` is exported with the `timeUnixNano` of `2026-12-04 10:15`, local time.
11. `R5.AC11` The system SHALL name in each `operator.decision` log the item with which an earlier sample recorded the question it names, and no item for a decision whose question no sample recorded with an item of `## Items`.
    - Acceptance check: after a sample that recorded question 3 of item `A`, a decision of question 3 is exported with the `traceId` of item `A`; a decision of a question that no sample recorded has the `traceId` of the round.
12. `R5.AC12` The system SHALL put the text of a decision line in the content of its log, under the name `operator.decision.text`.
    - Acceptance check: a decision whose text holds a marker is exported in `full` capture with `operator.decision.text` holding the marker; in `metadata` capture no received body holds the marker.

### R6 Findings of the reviews

**User Story:** As an operator, I want each finding of a review in the trace of its item, and each change of its state, so that I can see what the reviews found and how long a finding stayed open.

#### Acceptance Criteria

1. `R6.AC1` WHEN a sample finds a finding row that no earlier sample recorded for that item, the system SHALL write one log with `event.name` = `review.finding`, naming the item of the board.
   - Acceptance check: the board of item `A` with the template's row and two findings, `0.1` and `0.2`, gives two `review.finding` logs with the `traceId` of item `A` after one sample, and none after a second sample.
2. `R6.AC2` The system SHALL give each `review.finding` log the attributes `review.finding.id`, `review.finding.severity`, `review.finding.owner` and `review.finding.state`, from the cells Finding, Severity and Owner and the state of its row.
   - Acceptance check: a row `| 1.2 | major | … | wf-impl | open |` is exported with `1.2`, `major`, `wf-impl` and `open`.
3. `R6.AC3` WHEN a sample finds a finding row whose state differs from the state that the sampler state holds for it, the system SHALL write one more `review.finding` log, with the new state.
   - Acceptance check: after the State cell of `0.1` changes from `open` to `closed @ abc1234`, the next sample writes one log for `0.1` with `review.finding.state` = `closed`, and none for `0.2`.
4. `R6.AC4` The system SHALL give each `review.finding` log the severity `WARN` for an open finding that is a `blocker` or a `major`, and `INFO` for any other.
   - Acceptance check: the logs of an open major, of the same major once closed, and of an open minor arrive with `severityText` `WARN`, `INFO` and `INFO`.
5. `R6.AC5` The system SHALL put the What cell of a finding row in the content of its log, under the name `review.finding.text`.
   - Acceptance check: a finding whose What holds a marker is exported in `full` capture with `review.finding.text` holding the marker; in `metadata` capture no received body holds the marker.

### R7 Signals of the retrospective

**User Story:** As an operator, I want the signals that the agents note for the retrospective next to the rest of the round, so that I can read each one against what was happening when it was noted.

#### Acceptance Criteria

1. `R7.AC1` WHEN a sample finds a signal line that no earlier sample recorded, the system SHALL write one log with `event.name` = `retro.signal`, naming no item.
   - Acceptance check: `RETRO.md` with two signal lines and, under Signals, the template's explanation line, gives two `retro.signal` logs with the `traceId` of the round after one sample, and none after a second sample.
2. `R7.AC2` The system SHALL give each `retro.signal` log the attributes `retro.who` and `retro.source`, the second and the last field of its line.
   - Acceptance check: `- 2026-12-04 11:00 · wf-spec · proof ran twice · board/D` is exported with `retro.who` = `wf-spec` and `retro.source` = `board/D`.
3. `R7.AC3` The system SHALL give each `retro.signal` log the time of its line as its time.
   - Acceptance check: the log of `R7.AC2` has the `timeUnixNano` of `2026-12-04 11:00`, local time.
4. `R7.AC4` The system SHALL put the fact of a signal line, its third field, in the content of its log, under the name `retro.fact`.
   - Acceptance check: a fact that holds a marker is exported in `full` capture with `retro.fact` holding the marker; in `metadata` capture no received body holds the marker.

### R8 What needs attention

**User Story:** As an operator, I want each new line that `bin/status.py` shows under Attention as an event of the round, so that I can see when something started to need me and what the factory was doing then.

#### Acceptance Criteria

1. `R8.AC1` WHEN a sample finds an Attention line that the sample before it did not have, the system SHALL write one log with `event.name` = `factory.attention` and the severity `WARN`, naming no item.
   - Acceptance check: a sample with a dirty resource gives one `factory.attention` log with `severityText` `WARN` and the `traceId` of the round.
2. `R8.AC2` WHEN an Attention line that the sample before had is still there, the system SHALL write no log for it.
   - Acceptance check: a second sample with the resource still dirty appends no `factory.attention` log; a third sample after the resource was cleared and a fourth after it was made dirty again append none and one.
3. `R8.AC3` The system SHALL put the text of an Attention line in the content of its log, under the name `factory.attention.text`.
   - Acceptance check: the log of `R8.AC1` is exported in `full` capture with `factory.attention.text` naming the resource; in `metadata` capture no received body holds the resource's name.

### R9 Each line once, across runs

**User Story:** As an operator, I want each event of the board exported once, also when the daemon restarts or a sample runs by hand, so that the backend counts what happened and not how often it was read.

#### Acceptance Criteria

1. `R9.AC1` WHEN a sample runs after an earlier sample of the same factory ended, the system SHALL write no record of R4 to R7 for a line or a state that an earlier sample recorded.
   - Acceptance check: two `--sample` runs, each a separate process, on a board with questions, decisions, findings and signals that does not change between them: the second appends metric records only.
2. `R9.AC2` WHEN a sample runs in a factory whose sampler state has recorded nothing, the system SHALL write a record for every question line, decision line, finding row and signal line present.
   - Acceptance check: a board made before the first sample, with two questions, two decisions, three findings and two signals, gives two, two, three and two records of the four kinds after it.
3. `R9.AC3` IF `state/telemetry/lifecycle.json` cannot be parsed, THEN the system SHALL rename it to `lifecycle.json.bad` and take the sample as one whose sampler state has recorded nothing.
   - Acceptance check: with `lifecycle.json` holding `not json`, `--sample` exits 0, `lifecycle.json.bad` holds `not json`, the records of `R9.AC2` are written, and a valid `lifecycle.json` is left.
4. `R9.AC4` WHEN a sample starts while another sample of the same factory runs, the system SHALL wait until that sample ends before it reads the sampler state.
   - Acceptance check: with a stand-in `bin/status.py` that takes 1 second, two `--sample` runs started together leave each question, decision, finding and signal of the board recorded exactly once in the spool.
5. `R9.AC5` IF `board/STATUS.md`, the board of an item or `RETRO.md` is missing or cannot be read, THEN the system SHALL write no record from that file and the records of the others.
   - Acceptance check: a factory with no `RETRO.md` and one with an unreadable board of item `A` each exit 0 from `--sample`, and write the records of the other files.

### R10 The daemon starts with the team

**User Story:** As an operator who turned telemetry on, I want the exporter running as soon as the team is started, so that I do not have to remember a command at the start of every round.

#### Acceptance Criteria

1. `R10.AC1` WHILE telemetry is enabled, WHEN `bin/agents.py up` has started the agents of the team, the system SHALL run `bin/telemetry.py --daemon`.
   - Acceptance check: with a stand-in Herdr and the endpoint at a mock collector, after `up` returns `bin/telemetry.py --status` says that a daemon runs, and records appended later reach the mock collector with no other command.
2. `R10.AC2` WHEN `bin/agents.py up` runs `bin/telemetry.py --daemon`, the system SHALL print on standard output the line that it printed.
   - Acceptance check: the output of `up` has a line `telemetry: daemon started (pid N)`, or `telemetry: a daemon runs (pid N)` when a daemon already ran, with the pid that `--status` shows.
3. `R10.AC3` IF `bin/telemetry.py --daemon` exits with a status other than 0 or cannot be run, THEN `bin/agents.py up` SHALL exit with the status it gives with telemetry disabled.
   - Acceptance check: with `bin/telemetry.py` replaced by a stand-in that exits 1, and with it removed, `up` exits 0 and the agents are started.
4. `R10.AC4` IF `bin/telemetry.py --daemon` exits with a status other than 0 or cannot be run, THEN `bin/agents.py up` SHALL print on standard error one line that says the telemetry daemon did not start, with no Python traceback.
   - Acceptance check: in the two runs of `R10.AC3`, the error output has one such line and no line `Traceback`.
5. `R10.AC5` WHEN `bin/agents.py` runs `up --dry-run`, `add`, `remove` or `list`, or `up` stops before it starts an agent, the system SHALL run no `bin/telemetry.py --daemon`.
   - Acceptance check: with telemetry enabled and a stand-in `bin/telemetry.py` that records each call, those runs, and an `up` refused because an agent already runs, leave no call with `--daemon`.

### R11 The lag of the export in `bin/status.py`

**User Story:** As an operator, I want `bin/status.py` to tell me whether the telemetry is behind, so that I can trust what the backend shows or know that it is late.

#### Acceptance Criteria

1. `R11.AC1` WHILE telemetry is enabled, WHEN `bin/status.py` runs without `--json`, the system SHALL print one line that starts with `telemetry:` and gives the bytes of the spool not yet exported, whether the daemon runs, and the time and result of the last export cycle, or that none ran.
   - Acceptance check: with a spool of 300 bytes that a failed `--once` left unexported, the line names 300 bytes, no daemon, and a failure with its time; after a successful `--once` and `--daemon`, it names 0 bytes, a running daemon, and a success; before any export cycle, it says that none ran.
2. `R11.AC2` The system SHALL keep the keys and the `format` of the output of `bin/status.py --json` as they are without this feature, with telemetry enabled or disabled.
   - Acceptance check: the set of keys of the JSON object, and of each of its entries, is the same with the endpoint set as with it unset, and `format` is 1.
3. `R11.AC3` WHEN `bin/status.py` runs, the system SHALL create, change and remove no file under `state/telemetry/`.
   - Acceptance check: a listing of `state/telemetry/` with sizes is the same before and after `bin/status.py` and `bin/status.py --json`, with a daemon running and without, and a missing folder stays missing.
4. `R11.AC4` IF the files of `state/telemetry/` that the line of `R11.AC1` reads are missing or cannot be parsed, THEN `bin/status.py` SHALL print that line with what it could read, and exit with status 0, with no Python traceback.
   - Acceptance check: with no `state/telemetry/`, and with its cursor and result files holding `not json`, `bin/status.py` exits 0, prints a `telemetry:` line, and has no line `Traceback`.

## Non-Functional Requirements

- `NFR1` Zero dependencies and portability: Bash 3.2 and the standard library of Python 3.9 or later, no GNU-only option, and no `__pycache__` or `.pyc` left in `scripts/` or `bin/`. Bridged by every criterion: the checks run under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin`.
- `NFR2` No cost when off: while telemetry is disabled no sample is taken, no daemon is started and no file of `state/telemetry/` is written. Bridged by `R1.AC1`, `R1.AC2`, `R1.AC3` and `R1.AC4`.
- `NFR3` Never break a factory command: `bin/agents.py up` and `bin/status.py` keep their exit status, and `bin/status.py --json` its output format, whatever the state of the telemetry. Bridged by `R10.AC3`, `R10.AC4`, `R11.AC2` and `R11.AC4`.
- `NFR4` Privacy: every text written by an agent or the operator in a board, and every Attention line, is content, exported only in `full` capture; everything else is cleaned by the exporter of `otel-core-and-exporter`. Bridged by `R5.AC6`, `R5.AC12`, `R6.AC5`, `R7.AC4` and `R8.AC3`.
- `NFR5` Bounded growth of the spool: a sample writes at most one point per metric and attribute set, plus a record per line or state that changed since the last sample, and the daemon samples once per sample interval. Bridged by `R2.AC4`, `R3.AC11` and `R9.AC1`.
- `NFR6` One format: every record that a sample writes is a valid record of spool record version 1, exported by `bin/telemetry.py` with no change to its reading of the spool. Bridged by `R2.AC1`.
- `NFR7` Bounded waiting: a sample waits at most 60 seconds for `bin/status.py --json`. Bridged by `R2.AC6`.

## Constraints And Dependencies

- `C1` This feature depends on `otel-core-and-exporter`: its spool record version 1, its settings rule, its identifiers of items and of the round, `bin/telemetry.py --once`, `--daemon` and `--status`, its files of `state/telemetry/`, and its mock collector `tests/mock-collector.py`. It depends on `script-event-hooks` for the changes it makes to `scripts/agents.py` and `scripts/telemetry.py`. Both are merged into this worktree before the design of this feature is written.
- `C2` No environment variable is added. The sample interval is an option of `--daemon`, as its export interval is.
- `C3` The scripts changed are `scripts/telemetry.py`, `scripts/agents.py` and `scripts/status.py`. The formats read are those of the templates of `board/STATUS.md`, `board/_ITEM.md` and `RETRO.md`, as `bin/status.py` and `bin/metrics.py` read them.
- `C4` The checks run against scratch factories made by `tests/lib.sh#new_factory`, with stand-ins for Herdr and for `bin/status.py` where a criterion needs them, a lock folder of the scratch factory (`LOCK_DIR` in its `factory.env`), and a mock collector on `127.0.0.1`. No check touches the lock folder of the machine, a real Herdr, or any address but `127.0.0.1`.
- `C5` `bin/status.py --json` keeps format 1 and its keys: changing it is a decision of the operator.
- `C6` `tests/lint.sh`, `tests/run.sh`, and `PATH=/usr/bin:/bin:/usr/sbin:/sbin tests/run.sh` pass.
- `C7` No observability vendor, host name, LAN address, user path or private name appears in any tracked file.

## Out Of Scope

- Reading `incidents.log`: see the note in the Introduction.
- A key for the telemetry in `bin/status.py --json`, and a line under Attention when the export is behind.
- A span for the phase an item is still in, for an item removed from `## Items`, or for the item as a whole; links between an `item.phase` span and the spans of `script-event-hooks` or of agent sessions.
- A record for a change of the Owner or the What of a finding, for an edit of a question, decision or signal line already recorded (an edited line is a new line), or for an Attention line that went away.
- Starting the daemon from `bin/agents.py add`, and stopping it from `remove`; `bin/close.py` stops it, in `script-event-hooks`.
- Metric kinds other than a gauge; metrics of agent sessions, tokens or costs (`agent-session-tracing`).
- Rotating or compacting the spool and the sampler state.
- Documentation in `SKILL.md`, `README.md`, `references/`, the templates of a factory and `CHANGELOG.md`: the feature `otel-docs-and-integration-tests`.
