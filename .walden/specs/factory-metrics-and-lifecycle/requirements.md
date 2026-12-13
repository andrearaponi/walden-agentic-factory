---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-13T14:58:46Z
last_modified: 2026-12-13T14:58:46Z
approved_fingerprint: sha256:0882b10a6b57b8880dfc351786a7884e699ae37512f11a4ff1bb15fad24a053f
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-05 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision go-lifecycle-and-daemon -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-13, for the revision cost-attribution -->

## Introduction

The feature `otel-core-and-exporter` provides the Go `internal/telemetry` package and export command in `bin/factory`, and `agent-session-tracing` exports the spans of agent sessions. Neither exports the lifecycle of the round itself: how many items are in each phase, how long an item stayed in a phase, which questions waited on the operator and how long they waited, what reviews found, what retrospective signals were noted, what live machine state (`factory.agents`, held locks, disk space, and Attention lines) shows, or the response metrics (`gen_ai.client.token.usage`, `gen_ai.client.operation.duration`, `factory.cost.usd`), nor do they provide the long-running telemetry daemon command of `bin/factory`.

This feature adds those lifecycle signals, response metrics, and the telemetry daemon command to `internal/telemetry` and `bin/factory`:

| Source | Records |
| --- | --- |
| `board/events.jsonl` (read with a cursor, at exact event times) | `factory.items`, `factory.questions.blocking`, `factory.questions.non_blocking`; `item.phase` spans; `operator.question`, `operator.decision`, `review.finding.opened`, `review.finding.closed`, `retro.signal` logs; and the phase timeline for `factory.item.phase` on session spans and board logs |
| in-process live status reading (`internal/status`) | `factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`; and `factory.attention` logs for new Attention lines |
| `gen_ai.chat` spans exported by `agent-session-tracing` | delta histograms `gen_ai.client.token.usage` and `gen_ai.client.operation.duration`, and monotonic delta sum `factory.cost.usd` |
| ended Claude Code session files (`cost-state` lines) | monotonic delta sum `factory.cost.usd`, with the recorded session total |

**Revision `go-lifecycle-and-daemon` (stage 4, 2026-12-11).** Stage 4 moves the telemetry lifecycle exporter and daemon into `bin/factory` (`internal/telemetry`, Go standard library only), replacing `scripts/telemetry_sampler.py`, `scripts/telemetry_board.py`, `scripts/telemetry_phases.py`, and `scripts/telemetry_daemon.py`. The Markdown-parsing code that rebuilt events from `board/STATUS.md`, item boards, and `RETRO.md` is not ported: `board/events.jsonl` is read directly with a cursor through the state function of `event-log`, so event-derived gauges (`factory.items`, `factory.questions.blocking`, `factory.questions.non_blocking`), `item.phase` spans, and board logs (`operator.question`, `operator.decision`, `review.finding.opened`, `review.finding.closed`, `retro.signal`) carry the exact timestamps of their events in `board/events.jsonl` rather than a once-a-minute sample time, and `board/events.jsonl` itself provides the append-only phase timeline without a separate `phases.jsonl` file. Live machine gauges (`factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`) and `factory.attention` logs come from calling `internal/status` in-process at each live sample. The telemetry daemon becomes a command of `bin/factory` (`R20`) whose export-and-sample loop lives in `internal/telemetry` so `factory serve` can reuse it directly. Everything else a collector receives (all metric names, units, bounds, temporality, attribute names and types, span and log names, redaction, and size limits) stays unchanged from 0.6.0. Cross-command hooks already owned by other specifications (R1 AC2 and R10 in `factory-agents`, R1 AC3 and R11 in `factory-status`, and R19 in `factory-close`), along with the Markdown-only missing-question synthesis (R5 AC13 to R5 AC15), are retired and reserved without renumbering; `bin/factory agents up` and `bin/factory close` keep invoking the Python telemetry script until the telemetry-removal maintenance work switches them.

**Revision `cost-attribution` (2026-12-13).** Claude Code records a session total (`cost-state`), not a cost per response (`agent-session-tracing` R2 AC6). In 0.8.0, this feature charged that session total to the item of the session's last response, misattributing sessions that worked across more than one item or mixed item work with round work. This revision redefines *the item of a session* across all responses of its session file and introduces *a mixed session*. On `factory.cost.usd`, an ended Claude Code session whose responses all belong to one item keeps `factory.item.id` with no extra attribute, and a session whose responses are all in the trace of the round (or that has no responses) keeps neither `factory.item.id` nor `factory.cost.attribution`, preserving 0.6.0 and 0.8.0 parity on every unambiguous session. A mixed Claude Code session omits `factory.item.id` and sets `factory.cost.attribution` = `mixed`, keeping a separate mixed share distinct from pure round work and never charging a mixed session to its last item. The delta and restart rules (`R17.AC7`) hold across incremental export cycles, session reopenings, and restarts. Pi's native per-response costs and `agent-session-tracing` R2 AC6 stay unchanged. This revision also adds `R21`, defining the shared read-only session attribution rules (in `internal/telemetry/sessions`, offline and without touching telemetry cursors) so `factory-costs` and the OTLP collector reconcile identically on the same closed set of sessions.

In this document:

- *the telemetry exporter*, *telemetry is enabled*, *telemetry is disabled*, *a setting*, *an export cycle*, *the final export*, *a record*, *the content* of a record, *the mock collector*, *the trace of an item*, and *the trace of the round* have the meanings that `otel-core-and-exporter` gives them. In short: telemetry is enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is set and not empty and `OTEL_SDK_DISABLED` is not `true`; a setting is read from the environment, or else from `factory.env`, and the environment wins; the content is exported only when `FACTORY_OTEL_CAPTURE` is `full`;
- *the daemon* is the background export-and-sample process started by the telemetry daemon command of `bin/factory` (`R20`), holding `state/telemetry/daemon.lock`;
- *a live sample* is one in-process reading of live machine state via `internal/status` (yielding `factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`, and `factory.attention` logs); *the time of a live sample* is the time at which it began;
- *the event log* is `board/events.jsonl`, folded through the state function of `event-log`; *an event time* is the UTC timestamp `at` of an event in `board/events.jsonl`;
- *the phase of an item* is its phase from `event-log`, normalized to lowercase with `_` in place of a space (so `round 0` is `round_0`), or `other` if an unrecognized phase string is encountered;
- *the phase timeline* is the append-only sequence of phase transitions derived by folding `board/events.jsonl` in order: each time an event puts an item into a phase different from its previous phase (starting with `item.added` entering `queued`), recording the event time, the item, the phase left (none for `item.added`), and the phase entered;
- *the phase of an item at a time* `t` is the phase entered by the last transition of that item in the phase timeline whose event time is not after `t`; an item has no phase at `t` when no such transition exists;
- *the root span of an item* is the `factory.item` span that `agent-session-tracing` makes the one root of the item's trace;
- *a span of a session* is a span that `agent-session-tracing` makes from the session file of an agent; *a board log of an item* is an `operator.question`, `operator.decision`, `review.finding.opened`, or `review.finding.closed` log that names an item;
- *the lifecycle state* is what live sampling and event-log export remember between runs under `state/telemetry/` (the event-log cursor, the previous live gauge series for zero-closing, and the previous Attention lines);
- *a response* is a `gen_ai.chat` span that `agent-session-tracing` makes from a session file; *the metrics of the responses* are `gen_ai.client.token.usage`, `gen_ai.client.operation.duration`, and `factory.cost.usd`;
- *the recorded cost of a Claude Code session* is the number in the field `totalCostUSD` of the last line of type `cost-state` of its session file;
- *the attribution targets of a session* are the distinct traces into which `agent-session-tracing` put the responses (`gen_ai.chat` spans) of its session file across its lifetime: each item identifier for responses in an item's trace, and the round for responses in the trace of the round;
- *the item of a session* is that single item when every response of its session file is in the trace of one item (with no response in another item's trace and no response in the trace of the round); a session whose responses are all in the trace of the round, or that has no responses, has no item and is pure round work;
- *a mixed session* is a session whose responses span two or more distinct attribution targets (two or more distinct items, or at least one item and the trace of the round); a mixed session has no single item;
- *the disk limit* is the free gigabytes threshold from `FACTORY_LOW_DISK_GB` in the process environment, or `20` when unset or empty.

<!-- assumed: the texts written by agents and the operator (question text, decision text, finding title, signal fact) and Attention lines are content, exported only in `full` capture (source: constitution, hard invariant 5). -->
<!-- assumed: `incidents.log` is not read by this feature; `bin/factory lock` writes its own incident records (`script-event-hooks` R4), and a dirty resource appears under Attention (`R8`). -->
<!-- assumed: `bin/factory status --json` keeps format 1 and its 13 keys unchanged. -->
<!-- assumed (revision go-lifecycle-and-daemon): `board/events.jsonl` replaces `state/telemetry/phases.jsonl` as the append-only phase timeline. Because `item.added` and every subsequent phase transition carry exact event timestamps in `board/events.jsonl`, every `item.phase` span emitted from `board/events.jsonl` has `factory.item.phase.entry_seen` = `true`, preserving the attribute name and boolean type while eliminating Markdown sampling blind spots. -->
<!-- assumed (revision go-lifecycle-and-daemon): bare `decision` events (with no `question.asked`) carry no item on `operator.decision` (round trace), preserving `R5.AC11` parity with 0.6.0; `question.answered` events inherit the item of their `question.asked` event. -->
<!-- assumed (revision go-lifecycle-and-daemon): R1 AC2 and R10 (`bin/factory agents up` starting the daemon), R1 AC3 and R11 (`bin/factory status` telemetry lag line), and R19 (`bin/factory close` open-session warnings) are already governed by `factory-agents`, `factory-status`, and `factory-close` respectively; they are retired here and reserved without renumbering. R5 AC13 to R5 AC15 (synthesizing a missed question from a Markdown decision line) are retired and reserved because `event-log` enforces that every `question.answered` has a prior `question.asked` event in `board/events.jsonl`. -->
<!-- assumed (revision go-lifecycle-and-daemon): whether event-log and live-sample records pass through a spool file or are exported directly in memory is left open for `otel-core-and-exporter` and `script-event-hooks` to decide in design; every criterion here states what the collector receives and what state files persist. -->
<!-- assumed (revision of item F): `factory.agents` emits one point per agent of `team.tsv` with value 1, `agent.name`, `agent.role`, and `agent.status`, plus a zero-closing point when a series disappears (`R3.AC11`). -->
<!-- assumed (revision of item F): `gen_ai.client.token.usage` observes all four token counts (`input`, `output`, `cache_read`, `cache_creation`), where `input` already includes cached tokens. `factory.cost.usd` is a monotonic delta sum (negative costs clamped to 0) adding pi per-response costs and ended Claude Code `cost-state` deltas (item attribution revised for mixed Claude Code sessions by revision cost-attribution, with no `gen_ai.request.model`). -->
<!-- assumed (revision cost-attribution): on `factory.cost.usd`, a mixed Claude Code session omits `factory.item.id` and adds `factory.cost.attribution` = `mixed` rather than adding an attribution attribute to unambiguous single-item or pure-round points, preserving 0.6.0 and 0.8.0 parity on every unambiguous session while keeping mixed work distinct from pure round work. -->
<!-- assumed (revision cost-attribution): when a Claude Code session that already exported a monotonic `factory.cost.usd` point as single-item or pure-round is reopened with a response in a different trace target, previously exported monotonic points are never subtracted and any new positive cost delta is emitted on the mixed series (`factory.cost.attribution` = `mixed`, no `factory.item.id`). Because cursor-free offline `R21` reads the full session file without consulting `state/telemetry/cursors.json`, both views always agree on total known cost and agree per bucket on every closed session that did not change attribution class after an earlier export (including reopening an already-mixed session and any cursor-deleted replay); for that single-item-turned-mixed reopening edge case, monotonic OTLP keeps the prior point on the original item/round and puts the new delta on `mixed`, whereas cursor-free `R21` attributes the full closed session to `mixed` (operator question 6). -->
<!-- assumed (revision cost-attribution): when read-only session attribution (`R21`) folds Claude Code sub-agent files under `<stem>/subagents/*.jsonl` (for `factory-costs` R2 AC3), sub-agent responses contribute to token, tool-call, and model totals while `agentName` and `cost-state` come only from the main session file; a session whose main and folded sub-agent responses span multiple models is classified as mixed on model attribution. -->

## Requirements

### R1 Nothing changes while telemetry is disabled

**User Story:** As an operator who does not use telemetry, I want the telemetry lifecycle and daemon commands to be a no-op when telemetry is disabled, so that this feature costs me nothing.

#### Acceptance Criteria

1. `R1.AC1` WHILE telemetry is disabled, WHEN a live sample or the telemetry daemon start command runs, the system SHALL leave `state/telemetry/` as it was, creating, changing and removing no file there.
   - Acceptance check: with the endpoint unset (or `OTEL_SDK_DISABLED=true`), an event log with items, questions, decisions, findings and signals, and the mock collector listening, a listing of `state/telemetry/` with sizes is the same before and after the run (a missing folder stays missing), and the mock collector has received no request.
<!-- reserved: R1.AC2 (bin/factory agents up disabled) is governed by factory-agents R6.AC1. -->
<!-- reserved: R1.AC3 (bin/factory status disabled) is governed by factory-status R4.AC5. -->
2. `R1.AC4` WHILE telemetry is disabled, WHEN a live sample or the telemetry daemon start command runs, the system SHALL exit with status 0.
   - Acceptance check: the runs of `R1.AC1` exit 0, with the endpoint unset and with `OTEL_SDK_DISABLED=true`.

### R2 Live status sampling and event-log reading

**User Story:** As an operator, I want live machine metrics sampled at regular intervals while event-log records export with exact event times, so that the backend follows both the log and live machine state reliably.

#### Acceptance Criteria

1. `R2.AC1` WHILE telemetry is enabled, WHEN a live sample runs, the system SHALL read live machine state in-process through `internal/status` and produce the live-state gauges (`factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`) and any new `factory.attention` logs.
   - Acceptance check: in a scratch factory with agents, a held lock, and an Attention line, a live sample produces those live-state gauges and `factory.attention` log and delivers them to the mock collector.
2. `R2.AC2` WHEN a live sample runs standalone (outside an export cycle), the system SHALL send no request to the endpoint.
   - Acceptance check: running a standalone live sample against a listening mock collector produces the live-state records while the mock collector receives no request until an export cycle runs.
3. `R2.AC3` WHEN a single export cycle runs (outside the daemon), the system SHALL run no live status reading (`internal/status`) and make no Herdr call.
   - Acceptance check: running an export cycle on a scratch factory with a fake Herdr exports event-log records and session spans while invoking zero Herdr calls and producing no live-state gauges (`factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.attention.count`).
4. `R2.AC4` WHILE the daemon runs, the system SHALL take a live sample when the daemon starts, and another each time the sample interval has passed since the last one began: 60 seconds, or the seconds that `--sample-interval` gives.
   - Acceptance check: with an injected clock and `--sample-interval 1`, advancing the clock across 3.5 seconds yields live-state gauge points at 3 or 4 distinct times spaced by at least 1 second; with the default sample interval over 3 seconds, only the initial live sample runs.
5. `R2.AC5` IF `--sample-interval` is given without starting the daemon, or with a value that is not a finite number greater than 0, THEN the system SHALL exit with status 2 and print its usage on standard error.
   - Acceptance check: passing `--sample-interval 1` to a non-daemon mode, or passing `--sample-interval 0` or `--sample-interval nan` to the daemon command, exits 2 with usage on standard error and starts no daemon.
6. `R2.AC6` IF the in-process `internal/status` reading fails or has not ended after 60 seconds, THEN the system SHALL produce no live-state gauges (`factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`) and no `factory.attention` log for that sample.
   - Acceptance check: with an injected failing status reader (error, invalid `FACTORY_LOW_DISK_GB`, or hanging past 60 seconds on the injected clock), the live sample produces no live-state gauges and no `factory.attention` log and cancels the hanging call cleanly.
7. `R2.AC7` IF the live status reading fails as in `R2.AC6`, THEN the system SHALL still export the event-log records of `R3` (`factory.items`, `factory.questions.blocking`, `factory.questions.non_blocking`) and `R4` to `R7`.
   - Acceptance check: with the failing status reader and a `board/events.jsonl` holding phase transitions, a question, a decision, a finding, and a signal, the system still exports those `item.phase`, `operator.question`, `operator.decision`, `review.finding.opened`, `retro.signal`, and event-log gauge records.
8. `R2.AC8` IF the live status reading fails as in `R2.AC6` during a standalone sample command, THEN the command SHALL exit with status 1 and print on standard error one line that names `factory status`, with no stack trace.
   - Acceptance check: each failure case of `R2.AC6` exits 1 with one stderr line naming `factory status` and no `goroutine` stack trace.
9. `R2.AC9` WHILE the daemon runs, IF a live sample fails, THEN the daemon SHALL keep running and take the next live sample at its next sample interval.
   - Acceptance check: with a status reader that fails on the first tick and succeeds on the second tick on the injected clock, the daemon stays running and exports `factory.agents` and `factory.disk.free_gb` on the second tick.

### R3 Gauges of the factory

**User Story:** As an operator, I want the numbers of the round as time series in my backend, so that I can see at a glance where items wait, how busy the team is, and what holds the round.

Each metric is a gauge named and measured as this table says. `factory.items`, `factory.questions.blocking`, and `factory.questions.non_blocking` come from `board/events.jsonl` at exact event times; `factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, and `factory.attention.count` come from each live sample (`internal/status`).

| Metric | Unit | Source | One point for each | Attributes of a point | Value |
| --- | --- | --- | --- | --- | --- |
| `factory.items` | `{item}` | `board/events.jsonl` | phase that has at least one item | `factory.item.phase` | the number of items in that phase |
| `factory.agents` | `{agent}` | live sample | agent of `team.tsv` | `agent.name`, `agent.role` (when its row has a role), `agent.status` | 1 |
| `factory.questions.blocking` | `{question}` | `board/events.jsonl` | question count change (and log start) | none | the number of open blocking questions |
| `factory.questions.non_blocking` | `{question}` | `board/events.jsonl` | question count change (and log start) | none | the number of open non-blocking questions |
| `factory.lock.held_seconds` | `s` | live sample | resource held | `lock.resource`, `lock.held_by` | the seconds since the holder took the resource |
| `factory.disk.free_gb` | `GBy` | live sample | live sample | none | the free space of the disk of the factory folder, in gigabytes |
| `factory.disk.min_free_gb` | `GBy` | live sample | live sample | none | the disk limit |
| `factory.attention.count` | `{line}` | live sample | live sample | none | the number of Attention lines |

#### Acceptance Criteria

1. `R3.AC1` WHEN an export cycle reads an event of `board/events.jsonl` that adds an item or changes an item's phase, the system SHALL export one `factory.items` point for each phase that at least one item is in, with that phase as `factory.item.phase` and the number of items in it as value, timestamped at that event's time.
   - Acceptance check: after `board/events.jsonl` puts two items in `spec` and one in `round 0`, the exported `factory.items` points at the last transition time are `spec` = 2 and `round_0` = 1, with `timeUnixNano` equal to that event's `at`.
2. `R3.AC2` WHEN a live sample has the `internal/status` reading, the system SHALL export one `factory.agents` point for each agent of that reading, with its name as `agent.name`, its role as `agent.role` when it has one, its status as `agent.status`, and the value 1.
   - Acceptance check: with a team `t-spec` (role `spec`), `t-impl` (role `implementer`), and `t-rev` (role `reviewer`), and a fake Herdr reporting `t-spec` `working` and `t-impl` `idle`, the points are (`t-spec`, `spec`, `working`, 1), (`t-impl`, `implementer`, `idle`, 1), and (`t-rev`, `reviewer`, `not running`, 1); after `t-spec` turns `idle`, the next sample writes (`t-spec`, `spec`, `working`, 0) once, by `R3.AC11`, and (`t-spec`, `spec`, `idle`, 1).
3. `R3.AC3` WHEN an export cycle reads `board/events.jsonl` (at log start or on a `question.asked` or `question.answered` event), the system SHALL export one `factory.questions.blocking` point whose value is the number of open blocking questions after that event, timestamped at that event's time.
   - Acceptance check: after `log.opened` and two blocking `question.asked` events and one non-blocking `question.asked` event, the points for `factory.questions.blocking` are 0, 1, and 2 at those exact event times; after answering both blocking questions, the count returns to 0 at the answer event times.
4. `R3.AC4` WHEN an export cycle reads `board/events.jsonl` (at log start or on a `question.asked` or `question.answered` event), the system SHALL export one `factory.questions.non_blocking` point whose value is the number of open non-blocking questions after that event, timestamped at that event's time.
   - Acceptance check: with the events of `R3.AC3`, the points for `factory.questions.non_blocking` are 0 at `log.opened` and 1 at the non-blocking `question.asked` event time.
5. `R3.AC5` WHEN a live sample has the `internal/status` reading, the system SHALL export one `factory.lock.held_seconds` point for each resource held in the lock folder of the factory, with `lock.resource`, `lock.held_by` (`this factory` or `another factory`, as `internal/status` reports it), and the seconds since the time of its holder's owner line as value.
   - Acceptance check: with a lock folder where a held lock's owner line is 120 seconds before the injected clock, the point carries the resource name, `this factory`, and value 120.
6. `R3.AC6` IF the owner line of a held resource has no time that can be read, THEN the system SHALL export no `factory.lock.held_seconds` point for that resource.
   - Acceptance check: a held lock whose owner file holds `unsigned` gives no `factory.lock.held_seconds` point, while the other live gauges are exported.
7. `R3.AC7` WHEN a live sample has the `internal/status` reading, the system SHALL export one `factory.disk.free_gb` point whose value is the free space that the reading gives.
   - Acceptance check: with an injected disk probe returning `42.5`, the exported `factory.disk.free_gb` point equals `42.5`.
8. `R3.AC8` WHEN a live sample has the `internal/status` reading, the system SHALL export one `factory.attention.count` point whose value is the number of Attention lines of the reading.
   - Acceptance check: with a dirty resource and a disk below its limit (`FACTORY_LOW_DISK_GB` above the free space), the value is 2; without them, 0.
9. `R3.AC9` The system SHALL give each metric of `R3` the unit that the table of `R3` gives it.
   - Acceptance check: each exported metric of `R3` carries the `unit` listed in the table.
10. `R3.AC10` The system SHALL give each event-derived gauge point (`factory.items`, `factory.questions.blocking`, `factory.questions.non_blocking`) the timestamp of its `board/events.jsonl` event, and each live-sample gauge point (`factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`) the time of its live sample.
    - Acceptance check: event-derived gauge points arrive with the exact `timeUnixNano` of their `board/events.jsonl` events, and all live-sample gauge points of one live sample arrive with one `timeUnixNano` equal to the injected clock time when that live sample began.
11. `R3.AC11` WHEN a gauge series that previously had a non-zero point has no counterpart at the next transition (for `factory.items`) or the next live sample (for `factory.agents` and `factory.lock.held_seconds`), the system SHALL emit that point once with the value 0.
    - Acceptance check: when the only item in `spec` moves to `review` at `t1`, `factory.items` emits `spec` = 0 at `t1` and not again at `t2`; when a held lock is released before the next live sample, `factory.lock.held_seconds` emits 0 once for that resource and not on the sample after it.
12. `R3.AC12` WHEN a live sample has the `internal/status` reading, the system SHALL export one `factory.disk.min_free_gb` point whose value is the disk limit.
    - Acceptance check: with `FACTORY_LOW_DISK_GB=35`, the point is 35; with it unset or empty, 20.

### R4 How long each item stayed in each phase

**User Story:** As an operator, I want each phase of each item as a span in the item's trace, so that I can see where the time of an item went.

#### Acceptance Criteria

1. `R4.AC1` WHEN an export cycle reads an event in `board/events.jsonl` that moves an item to a phase different from its previous phase in the phase timeline, the system SHALL export one span named `item.phase` for the phase the item left.
   - Acceptance check: after `board/events.jsonl` adds item `A` (`queued`), assigns `requirements` (`spec`), assigns `design` (still `spec`), and assigns `round0` (`round_0`), the export cycle emits one `item.phase` span for `queued` and one for `spec`, and none for the intra-phase `design` assignment; a second export cycle with nothing appended emits none.
2. `R4.AC2` The system SHALL give each `item.phase` span the attribute `factory.item.phase`, the phase that the item left.
   - Acceptance check: the spans of `R4.AC1` carry `factory.item.phase` = `queued` and `spec`; after `A` enters `implementation`, the next span carries `round_0`.
3. `R4.AC3` The system SHALL give each `item.phase` span the attribute `factory.item.next_phase`, the phase that the item entered.
   - Acceptance check: the `spec` span of `R4.AC1` carries `factory.item.next_phase` = `round_0`.
4. `R4.AC4` The system SHALL give each `item.phase` span as start the timestamp of the `board/events.jsonl` event by which the item entered that phase, and as end the timestamp of the event by which it left it.
   - Acceptance check: with `A` entering `spec` at `t1` and entering `round_0` at `t2` in `board/events.jsonl`, the exported `item.phase` span for `spec` has `startTimeUnixNano` equal to `t1` and `endTimeUnixNano` equal to `t2`.
5. `R4.AC5` The system SHALL name in each `item.phase` record the item it is about.
   - Acceptance check: the span of `R4.AC1` is exported with the `traceId` of item `A` that `otel-core-and-exporter` defines.
6. `R4.AC6` The system SHALL give each `item.phase` span the boolean attribute `factory.item.phase.entry_seen`, set to `true` for every phase whose entry event is recorded in `board/events.jsonl`.
   - Acceptance check: every `item.phase` span exported from `board/events.jsonl` carries `factory.item.phase.entry_seen` = `true`.
7. `R4.AC7` The system SHALL make each `item.phase` span a child of the root span of its item.
   - Acceptance check: after the export of the spans of `R4.AC1` and of the root span of item `A`, the `parentSpanId` of each `item.phase` span equals the `spanId` of that root span.
8. `R4.AC8` IF the lifecycle state is reset (as `R9.AC3` says) and `board/events.jsonl` is re-read, THEN the system SHALL derive the same deterministic `spanId` for each `item.phase` span from the round identifier, item, entry timestamp, and phase.
   - Acceptance check: exporting `board/events.jsonl`, corrupting the lifecycle state file so it is renamed to `.bad`, and exporting again produces the exact same `spanId`, `startTimeUnixNano`, and `endTimeUnixNano` for each `item.phase` span.
9. `R4.AC9` The system SHALL give each `item.phase` span the attribute `factory.item.id`, the item it is about.
   - Acceptance check: the `item.phase` span of `R4.AC1` carries `factory.item.id` = `A`, the item whose `traceId` it has.

### R5 Questions to the operator and their answers

**User Story:** As an operator, I want each question that the factory asked me, and each of my answers with the time it waited, in the backend, so that I can see how much of the round waited on me.

#### Acceptance Criteria

1. `R5.AC1` WHEN an export cycle reads a `question.asked` event from `board/events.jsonl` that no earlier cycle exported, the system SHALL export one log with the attribute `event.name` = `operator.question`.
   - Acceptance check: a `board/events.jsonl` with one blocking `question.asked` and one non-blocking `question.asked` exports two `operator.question` logs in the first cycle and none in a second cycle.
2. `R5.AC2` The system SHALL give each `operator.question` log the attributes `operator.question.number` (the question number as a string) and the boolean `operator.question.blocking`.
   - Acceptance check: the logs of `R5.AC1` carry their string numbers (`"1"`, `"2"`), and `true` and `false`.
3. `R5.AC3` The system SHALL give each `operator.question` log the boolean attribute `operator.question.by_default`, `true` when `question.asked` has a non-empty `default` field and `false` otherwise.
   - Acceptance check: a non-blocking `question.asked` with `"default": "A"` has `true`; the blocking `question.asked` without `default` has `false`.
4. `R5.AC4` The system SHALL give each `operator.question` log the timestamp `at` of its `question.asked` event as its time.
   - Acceptance check: a `question.asked` event at `2026-12-04T09:30:12.345Z` is exported with `timeUnixNano` equal to that exact UTC timestamp.
5. `R5.AC5` The system SHALL name in each `operator.question` log the `item` of its `question.asked` event when present, and no item when absent.
   - Acceptance check: a `question.asked` event for item `A` arrives with the `traceId` of item `A`; one with no item arrives with the `traceId` of the round.
6. `R5.AC6` The system SHALL put the question text of `question.asked` in the content of its log, under the name `operator.question.text`.
   - Acceptance check: a `question.asked` event whose question holds a marker arrives in `full` capture with `operator.question.text` holding the marker; in `metadata` capture no received body holds the marker.
7. `R5.AC7` WHEN an export cycle reads a `question.answered` or `decision` event from `board/events.jsonl` that no earlier cycle exported, the system SHALL export one log with `event.name` = `operator.decision` and, for `question.answered`, `operator.question.number`.
   - Acceptance check: a `question.answered` event for question 3 and a bare `decision` event export two `operator.decision` logs in the first cycle (the first with `operator.question.number` = `"3"`, the second without it) and none in a second cycle.
8. `R5.AC8` WHEN exporting a `question.answered` event, the system SHALL give its `operator.decision` log the integer attribute `wait_seconds`, the whole seconds from the timestamp of its `question.asked` event to the timestamp of the `question.answered` event.
   - Acceptance check: question 3 asked at `09:30:00Z` and answered at `10:15:00Z` yields `wait_seconds` = `2700`; a bare `decision` event carries no `wait_seconds`.
9. `R5.AC9` WHEN exporting a `question.answered` event, the system SHALL give its `operator.decision` log the attribute `operator.decision.outcome`: `changed` when `changed` is `true`, and `as recommended` otherwise.
   - Acceptance check: an answer with `changed` false or absent carries `as recommended`; an answer with `changed` true carries `changed`; a bare `decision` carries no `operator.decision.outcome`.
10. `R5.AC10` The system SHALL give each `operator.decision` log the timestamp `at` of its `question.answered` or `decision` event as its time.
    - Acceptance check: the answer at `2026-12-04T10:15:05.500Z` arrives with `timeUnixNano` equal to that exact UTC timestamp.
11. `R5.AC11` The system SHALL name in each `operator.decision` log of a `question.answered` event the `item` of its `question.asked` event when present, and no item for a `question.answered` event whose question had no item or for a bare `decision` event.
    - Acceptance check: answering question 3 of item `A` arrives with the `traceId` of item `A`; answering a round-level question or recording a bare `decision` arrives with the `traceId` of the round.
12. `R5.AC12` The system SHALL put the answer text (for `question.answered`) or decision text (for `decision`) in the content of its log, under the name `operator.decision.text`.
    - Acceptance check: an answer or decision holding a marker arrives in `full` capture with `operator.decision.text` holding the marker; in `metadata` capture no received body holds the marker.
<!-- reserved: R5.AC13, R5.AC14, and R5.AC15 (synthesizing a missed operator.question from a Markdown decision line) are retired because event-log enforces that every question.answered in board/events.jsonl has a prior question.asked event. -->

### R6 Findings of the reviews

**User Story:** As an operator, I want each finding of a review in the trace of its item, with the time it opened and the time it closed, so that I can see what the reviews found and how long each finding stayed open.

#### Acceptance Criteria

1. `R6.AC1` WHEN an export cycle reads a `review.round` event in `board/events.jsonl` with one or more entries in `findings`, the system SHALL export one log with `event.name` = `review.finding.opened` per finding, naming the event's item when present.
   - Acceptance check: a `review.round` on item `A` with two findings `0.1` and `0.2` exports two `review.finding.opened` logs with the `traceId` of item `A` in the first cycle, and none in a second cycle.
2. `R6.AC2` The system SHALL give each `review.finding.opened` and `review.finding.closed` log the attributes `review.finding.id`, `review.finding.severity`, `review.finding.owner`, and `review.finding.state` (`open` when opened, `closed` when closed by `review.round` `closes` or `finding.closed`, and `left` when left by `finding.left`).
   - Acceptance check: finding `1.2` (`major`, owner `wf-impl`) exports with `1.2`, `major`, `wf-impl`, and `open`; when closed by `finding.closed`, its closing log carries `closed`; when left by `finding.left`, its closing log carries `left`.
3. `R6.AC3` WHEN an export cycle reads a finding closure (`review.round` `closes`, `finding.closed`, or `finding.left`) in `board/events.jsonl`, the system SHALL export one log with `event.name` = `review.finding.closed`, naming the event's item when present.
   - Acceptance check: closing `0.1` in a subsequent `review.round` (leaving `0.2` open) exports one `review.finding.closed` log for `0.1` and none for `0.2`; leaving `0.2` with `finding.left` exports one `review.finding.closed` log with state `left`.
4. `R6.AC4` The system SHALL give the severity `WARN` to a `review.finding.opened` log of a `blocker` or a `major`, and `INFO` to any other log of a finding.
   - Acceptance check: the opening log of a `major`, the closing log of that `major`, and the opening log of a `minor` arrive with `severityText` `WARN`, `INFO`, and `INFO`.
5. `R6.AC5` The system SHALL put the finding's `title` in the content of its logs, under the name `review.finding.text`.
   - Acceptance check: a finding whose `title` holds a marker arrives in `full` capture with `review.finding.text` holding the marker; in `metadata` capture no received body holds the marker.
6. `R6.AC6` The system SHALL give each log of a finding the timestamp `at` of the `board/events.jsonl` event that opened or closed it.
   - Acceptance check: the opening log of `0.1` carries the exact `timeUnixNano` of its `review.round` event, and its closing log carries the exact `timeUnixNano` of the event that closed or left it.
7. `R6.AC7` WHEN exporting a `review.finding.closed` log, the system SHALL give it the integer attribute `review.finding.resolution_seconds`, the whole seconds from the timestamp of the `review.round` event that opened that finding to the timestamp of the event that closed or left it.
   - Acceptance check: finding `0.1` opened at `10:00:00Z` and closed at `10:05:30Z` arrives with `review.finding.resolution_seconds` = `330`.
8. `R6.AC8` The system SHALL give each log of a finding the integer attribute `review.round`, the round number of the `review.round` event that opened it.
   - Acceptance check: the logs of `0.1` carry `review.round` = `0` and those of `1.2` carry `review.round` = `1`.
9. `R6.AC9` IF `board/events.jsonl` contains an invalid finding event (such as a `finding.closed` or `finding.left` naming a finding that is not open), THEN the system SHALL skip it and emit no log for it.
   - Acceptance check: an invalid `finding.left` after `0.1` was already closed produces zero `review.finding.closed` logs while valid events around it still export.

### R7 Signals of the retrospective

**User Story:** As an operator, I want the signals that the agents note for the retrospective next to the rest of the round, so that I can read each one against what was happening when it was noted.

#### Acceptance Criteria

1. `R7.AC1` WHEN an export cycle reads a `signal` event from `board/events.jsonl` that no earlier cycle exported, the system SHALL export one log with `event.name` = `retro.signal`, naming no item.
   - Acceptance check: `board/events.jsonl` with two `signal` events exports two `retro.signal` logs with the `traceId` of the round in the first cycle, and none in a second cycle.
2. `R7.AC2` The system SHALL give each `retro.signal` log the attributes `retro.who` (`actor` of the event) and `retro.source` (`source` of the event).
   - Acceptance check: a `signal` by `wf-spec` with source `board/D` arrives with `retro.who` = `wf-spec` and `retro.source` = `board/D`.
3. `R7.AC3` The system SHALL give each `retro.signal` log the timestamp `at` of its `signal` event as its time.
   - Acceptance check: the `signal` event at `2026-12-04T11:00:00.500Z` arrives with `timeUnixNano` equal to that exact UTC timestamp.
4. `R7.AC4` The system SHALL put the `fact` of a `signal` event in the content of its log, under the name `retro.fact`.
   - Acceptance check: a `signal` whose `fact` holds a marker arrives in `full` capture with `retro.fact` holding the marker; in `metadata` capture no received body holds the marker.

### R8 What needs attention

**User Story:** As an operator, I want each new line that `internal/status` shows under Attention as an event of the round, so that I can see when something started to need me and what the factory was doing then.

#### Acceptance Criteria

1. `R8.AC1` WHEN a live sample finds an Attention line that the live sample before it did not have, the system SHALL export one log with `event.name` = `factory.attention` and the severity `WARN`, naming no item.
   - Acceptance check: a live sample with a dirty resource exports one `factory.attention` log with `severityText` `WARN` and the `traceId` of the round.
2. `R8.AC2` WHEN an Attention line that the live sample before had is still there, the system SHALL emit no log for it.
   - Acceptance check: a second live sample with the resource still dirty emits no `factory.attention` log; a third after the resource is cleared and a fourth after it becomes dirty again emit none and one.
3. `R8.AC3` The system SHALL put the text of an Attention line in the content of its log, under the name `factory.attention.text`.
   - Acceptance check: the log of `R8.AC1` arrives in `full` capture with `factory.attention.text` naming the resource; in `metadata` capture no received body holds the resource's name.

### R9 Each event once, across runs

**User Story:** As an operator, I want each event of `board/events.jsonl` exported once, also when the daemon restarts or an export runs by hand, so that the backend counts what happened and not how often it was read.

#### Acceptance Criteria

1. `R9.AC1` WHEN an export cycle runs after an earlier cycle exported events of `board/events.jsonl`, the system SHALL export no `item.phase` span, board log (`R5` to `R7`), or event-derived gauge point (`factory.items`, `factory.questions.blocking`, `factory.questions.non_blocking`) for any event at or before the saved event-log cursor.
   - Acceptance check: two export cycles on an unchanged `board/events.jsonl` containing phase transitions, questions, decisions, findings, and signals send those records in the first cycle and send zero of them in the second cycle; appending one new event exports only that event's records.
2. `R9.AC2` WHEN an export cycle runs in a factory whose event-log cursor has recorded nothing, the system SHALL export the qualifying records for every valid event present in `board/events.jsonl` in log order.
   - Acceptance check: a `board/events.jsonl` written before the first export cycle, holding two questions, two decisions, three findings, and two signals, yields two, two, three, and two logs of those kinds after one cycle.
3. `R9.AC3` IF the persisted lifecycle state file under `state/telemetry/` cannot be parsed or fails validation, THEN the system SHALL rename it to `<file>.bad` and proceed as from an empty lifecycle state without failing the run.
   - Acceptance check: with the lifecycle state file holding `not json`, the run exits 0, leaves `<file>.bad` holding `not json`, exports the events of `board/events.jsonl`, and writes a valid state file.
4. `R9.AC4` WHEN two live samples or export cycles of the same factory start concurrently, the system SHALL serialize them via a lock under `state/telemetry/` so no event or Attention line is exported twice.
   - Acceptance check: two concurrent runs against a slow collector or status reader leave each question, decision, finding, signal, and Attention line exported once.
5. `R9.AC5` IF `board/events.jsonl` is missing, empty, cannot be read, or contains corrupt lines or a trailing cut line, THEN the system SHALL skip unreadable or invalid lines, still export all valid events and any live-sample or session records, and count the cycle as successful.
   - Acceptance check: a factory with no `board/events.jsonl`, one with an empty file, and one with a corrupt line and trailing cut line beside valid events each exit 0 and export the valid events and live-sample gauges without modifying `board/events.jsonl`.

<!-- reserved: R10 (R10.AC1–R10.AC5, bin/factory agents up starting the telemetry daemon) is governed by factory-agents R6.AC7–R6.AC9; telemetry removal switches internal/agents/telemetry.go from Python to bin/factory. -->
<!-- reserved: R11 (R11.AC1–R11.AC4, bin/factory status telemetry lag line) is governed by factory-status R4.AC4–R4.AC7. -->

### R12 The phase timeline from `board/events.jsonl`

**User Story:** As an operator, I want every phase change of every item derived directly from the append-only event log, so that the phase of anything that happened in the round can be read accurately at any later time without a separate sampler file.

#### Acceptance Criteria

1. `R12.AC1` WHEN folding `board/events.jsonl` into the phase timeline, the system SHALL record one transition for each event that enters an item into a phase different from its previous phase (`item.added` entering `queued`, and each subsequent phase-changing event), carrying that event's exact UTC timestamp, the item, the phase left (none for `item.added`), and the phase entered.
   - Acceptance check: folding `board/events.jsonl` with `item.added` (`queued` at `t0`), `item.assigned` (`requirements` -> `spec` at `t1`), `item.assigned` (`design` -> still `spec` at `t2`), and `item.assigned` (`round0` -> `round_0` at `t3`) yields three transitions: none to `queued` at `t0`, `queued` to `spec` at `t1`, and `spec` to `round_0` at `t3`.
2. `R12.AC2` WHEN consecutive events in `board/events.jsonl` leave an item in the same normalized phase, the system SHALL record no transition and emit no `item.phase` span for those events.
   - Acceptance check: assigning `design` and `tasks` while `A` is already in `spec` yields zero transitions and zero `item.phase` spans between `t1` and `t3`.
3. `R12.AC3` The system SHALL never create, modify, or delete `board/events.jsonl` or `state/telemetry/phases.jsonl` in any export cycle or live sample.
   - Acceptance check: `board/events.jsonl` has identical bytes and modification time before and after export cycles and live samples, and no `state/telemetry/phases.jsonl` file is created.
4. `R12.AC4` IF `board/events.jsonl` contains a corrupt line or a trailing cut line, THEN the system SHALL skip that line, derive the phase timeline from the valid lines, and leave `board/events.jsonl` unchanged.
   - Acceptance check: with a `not json` line between two valid phase transitions of `A` and a trailing cut line, the export succeeds, resolves `R13.AC1` from the valid transitions, and leaves `board/events.jsonl` untouched.
5. `R12.AC5` WHEN an export cycle runs, the system SHALL derive phase lookups purely from `board/events.jsonl` (ignoring `board/STATUS.md`).
   - Acceptance check: editing `board/STATUS.md` to show a different phase while `board/events.jsonl` is unchanged has no effect on exported `item.phase` spans or `factory.item.phase` attributes.

### R13 The phase of a span of a session, at the time of the span

**User Story:** As an operator, I want each span of an agent's session to carry the phase its item was in when the span happened, so that I can measure the cost and the time of each phase, also from an export run after the round.

#### Acceptance Criteria

1. `R13.AC1` WHEN the system exports a span of a session in the trace of an item, it SHALL give it the attribute `factory.item.phase`, the phase of that item at the start of the span from the phase timeline of `board/events.jsonl`.
   - Acceptance check: with `board/events.jsonl` moving `A` to `spec` at `t0`, to `implementation` at `t1`, and to `integrated` at `t2`, and a session of item `A` with one turn starting at `t0` + 10 seconds and one at `t1` + 10 seconds, an export cycle exports the first turn's spans with `spec`, the second turn's spans with `implementation`, and none with `integrated`.
2. `R13.AC2` IF the item of a span of a session has no phase at the start of the span, THEN the system SHALL export the span without `factory.item.phase`.
   - Acceptance check: with no `board/events.jsonl`, and in a second run with a turn starting before `t0` (when `A` was added), the spans arrive without `factory.item.phase`.
3. `R13.AC3` The system SHALL give a span of a session the same `factory.item.phase` in a replay export after the round as in the first export cycle that sent it.
   - Acceptance check: exporting the spans of `R13.AC1` while `A` is in `implementation`, advancing `board/events.jsonl` to `integrated`, deleting `state/telemetry/cursors.json`, and exporting again yields the exact same `factory.item.phase` values both times.

### R14 The board logs in the trace of their item

**User Story:** As an operator, I want each question, decision and finding of an item placed in the item's trace, in the phase it happened in, so that I can query them by item and by phase and see them next to the work of that phase.

#### Acceptance Criteria

1. `R14.AC1` The system SHALL give each board log of an item the attribute `factory.item.id`, its item.
   - Acceptance check: the `review.finding.opened` log of `0.1` on item `A`, an `operator.question` of item `A`, and the `operator.decision` answering it each carry `factory.item.id` = `A`; a round-level question carries no `factory.item.id`.
2. `R14.AC2` WHEN the item of a board log has a phase at the time of the log, the system SHALL give the log the attribute `factory.item.phase`, that phase.
   - Acceptance check: a finding opened while `board/events.jsonl` has `A` in `round_0` carries `factory.item.phase` = `round_0`, and its closing log after `A` moved to `implementation` carries `implementation`.
3. `R14.AC3` WHEN the item of a board log has a phase at the time of the log, the system SHALL give the log the `spanId` of the `item.phase` span of that phase of that item.
   - Acceptance check: after `A` moves from `round_0` to `implementation`, the `spanId` of the opening log of `R14.AC2` equals the `spanId` of the exported `round_0` `item.phase` span of `A`, and differs from that of `A`'s `spec` span.
4. `R14.AC4` IF the item of a board log has no phase at the time of the log, THEN the system SHALL export the log without `factory.item.phase` and without a `spanId`.
   - Acceptance check: a board log of item `A` whose timestamp precedes `A`'s first transition in the phase timeline arrives without `factory.item.phase` and without `spanId`.

### R15 The tokens of the responses

**User Story:** As an operator, I want the tokens that the models read and wrote as a metric per agent, model and item, so that I can chart them over the round without reading every span.

#### Acceptance Criteria

1. `R15.AC1` WHEN an export cycle exports a response, the system SHALL export, in the same cycle, the histogram `gen_ai.client.token.usage` with one observation of `gen_ai.usage.input_tokens` of the response, with `gen_ai.token.type` = `input`, and one of its `gen_ai.usage.output_tokens`, with `gen_ai.token.type` = `output`.
   - Acceptance check: a pi session with one response of `input` 4, `output` 196, `cacheRead` 1305 and `cacheWrite` 5824 gives a point of type `input` with `count` 1 and `sum` 7133, and a point of type `output` with `count` 1 and `sum` 196.
2. `R15.AC2` WHEN an export cycle exports a response, the system SHALL also count in `gen_ai.client.token.usage` one observation of its `gen_ai.usage.cache_read.input_tokens`, with `gen_ai.token.type` = `cache_read`, and one of its `gen_ai.usage.cache_creation.input_tokens`, with `gen_ai.token.type` = `cache_creation`.
   - Acceptance check: the response of `R15.AC1` gives a point of type `cache_read` with `sum` 1305 and one of type `cache_creation` with `sum` 5824, each with `count` 1.
3. `R15.AC3` The system SHALL give each point of `gen_ai.client.token.usage` the attributes `gen_ai.operation.name`, `gen_ai.provider.name` and `gen_ai.token.type`, and `gen_ai.request.model`, `agent.name` and `factory.item.id` when its responses carry them.
   - Acceptance check: the response of `R15.AC1`, of an agent `t-spec` started with a prompt that names item `A`, gives points with `chat`, `pi`, its model, `t-spec` and `A`; a response that names no item gives points without `factory.item.id`.
4. `R15.AC4` The system SHALL export `gen_ai.client.token.usage` with the unit `{token}`, delta temporality and the explicit bucket bounds 1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144, 1048576, 4194304, 16777216 and 67108864.
   - Acceptance check: each received point has the metric's `unit` `{token}`, `aggregationTemporality` 1 and `explicitBounds` equal to that list, and the observation 196 of `R15.AC1` is counted in the bucket above 64 and up to 256.

### R16 The duration of the responses

**User Story:** As an operator, I want the time each model took to answer as a histogram, so that I can see which models and agents wait longest for their answers.

#### Acceptance Criteria

1. `R16.AC1` WHEN an export cycle exports a response, the system SHALL export, in the same cycle, the histogram `gen_ai.client.operation.duration` with one observation equal to the seconds from the start to the end of that response.
   - Acceptance check: a pi response with `durationMs` 2500 gives a point with `count` 1 and `sum` 2.5; two responses of the same agent, model and item in one cycle, of 2500 and 500 milliseconds, give one point with `count` 2 and `sum` 3.0.
2. `R16.AC2` The system SHALL give each point of `gen_ai.client.operation.duration` the attributes `gen_ai.operation.name` and `gen_ai.provider.name`, and `gen_ai.request.model`, `agent.name` and `factory.item.id` when its responses carry them.
   - Acceptance check: the response of `R16.AC1` of `t-spec` on item `A` gives a point with `chat`, `pi`, its model, `t-spec` and `A`.
3. `R16.AC3` The system SHALL export `gen_ai.client.operation.duration` with the unit `s`, delta temporality and the explicit bucket bounds 0.01, 0.02, 0.04, 0.08, 0.16, 0.32, 0.64, 1.28, 2.56, 5.12, 10.24, 20.48, 40.96 and 81.92.
   - Acceptance check: each received point has the `unit` `s`, `aggregationTemporality` 1 and `explicitBounds` equal to that list, and the observation 2.5 is counted in the bucket above 1.28 and up to 2.56.

### R17 The cost of the responses and of the sessions

**User Story:** As an operator, I want the cost that the CLIs estimated as a sum per agent, model and item, with mixed Claude Code sessions kept in a separate mixed share rather than charged to the last item, so that I can follow what the round spends while it runs, for pi as each response arrives and for Claude Code as each session ends.

#### Acceptance Criteria

1. `R17.AC1` WHEN an export cycle exports responses that carry `factory.cost.estimated_usd`, the system SHALL export, in the same cycle, the sum `factory.cost.usd` whose points add the `factory.cost.estimated_usd` of those responses.
   - Acceptance check: two pi responses of the same agent, model and item with `usage.cost.total` 0.033317 and 0.010000 give one point of value 0.043317 (to 6 decimal places).
2. `R17.AC2` The system SHALL give each point of `factory.cost.usd` the attributes `gen_ai.provider.name`, and `gen_ai.request.model`, `agent.name` and `factory.item.id` when its responses carry them.
   - Acceptance check: the responses of `R17.AC1`, of `t-spec` on item `A`, give a point with `pi`, their model, `t-spec` and `A`.
3. `R17.AC3` The system SHALL export `factory.cost.usd` as a monotonic sum with delta temporality and the unit `{USD}`.
   - Acceptance check: each received point is in a `sum` with `isMonotonic` true and `aggregationTemporality` 1, and the metric has the `unit` `{USD}`.
4. `R17.AC4` IF the responses that an export cycle exports carry no `factory.cost.estimated_usd`, THEN the system SHALL export no point of `factory.cost.usd` for them.
   - Acceptance check: a Claude Code session file with two responses and no `cost-state` line, which has not ended, gives in an export cycle points of `gen_ai.client.token.usage` and none of `factory.cost.usd`.
5. `R17.AC5` WHEN an export cycle finds that a Claude Code session file whose recorded cost is a number has ended, the system SHALL add that recorded cost to `factory.cost.usd` in that cycle.
   - Acceptance check: a Claude Code session file of `t-impl` with two responses and two `cost-state` lines, `totalCostUSD` 0.5 then 1.25: an export cycle while it has not ended gives no point of `factory.cost.usd`; after a second session file of `t-impl` starts later than its last line, the next export cycle gives one point of value 1.25 (to 6 decimal places), and a pi session file that has ended adds no point beyond those of its responses.
6. `R17.AC6` WHEN an ended Claude Code session is not a mixed session, the system SHALL give its `factory.cost.usd` point the attributes `gen_ai.provider.name` = `anthropic`, `agent.name` when the session names an agent, and `factory.item.id` with the item of the session when it has one, omitting `gen_ai.request.model` and `factory.cost.attribution`.
   - Acceptance check: an ended session of `t-impl` whose responses all follow `Item C: start` (including a session spanning two phases of `C`, such as `spec` and `implementation`) gives a point with `anthropic`, `t-impl`, and `factory.item.id` = `C`, and neither `gen_ai.request.model` nor `factory.cost.attribution`; an ended session whose responses are all in the trace of the round (or that has no responses) gives a point with `anthropic` and `t-impl`, and neither `factory.item.id` nor `factory.cost.attribution`.
7. `R17.AC7` IF a Claude Code session file whose recorded cost was added grows and ends again, THEN the system SHALL add only the amount by which its new recorded cost exceeds the cost added before, and nothing when it does not.
   - Acceptance check: after the point of 1.25 of `R17.AC5`, a prompt, a response and a `cost-state` line with 2.0 are appended and a third session file of `t-impl` starts later: the next export cycle gives one point of 0.75; a further export cycle, and a final export, give no point for that session; across a daemon stop and restart between the two exports the result is the same.
8. `R17.AC8` IF a Claude Code session file that has ended has no `cost-state` line, or its last one has no number in `totalCostUSD`, THEN the system SHALL add nothing to `factory.cost.usd` for that session, whose other records are exported as without it.
   - Acceptance check: two ended session files, one with no `cost-state` line and one whose last `cost-state` line has `"totalCostUSD": "n/a"`: an export cycle exits 0, sends their spans and points of `gen_ai.client.token.usage`, and sends no point of `factory.cost.usd`.
9. `R17.AC9` WHEN an ended Claude Code session has responses in the traces of two or more distinct items, the system SHALL emit its `factory.cost.usd` point with `gen_ai.provider.name` = `anthropic`, `agent.name` when the session names an agent, and `factory.cost.attribution` = `mixed`, omitting `factory.item.id` and `gen_ai.request.model`.
   - Acceptance check: with a pi session spending USD 0.25 on `X` (first implementation), USD 0.05 on `X` (`fixes`), and USD 0.20 on `Y`, and a Claude Code session spending USD 1.25 with responses on `X` and then `Y`, exporting through a final export yields `factory.cost.usd` totals of 0.30 for `factory.item.id` = `X`, 0.20 for `factory.item.id` = `Y`, 1.25 with `factory.cost.attribution` = `mixed` and no `factory.item.id` (never charging 1.25 to `Y`), and 1.75 overall, while every Claude Code `gen_ai.chat` span carries no `factory.cost.estimated_usd`.
10. `R17.AC10` WHEN an ended Claude Code session has at least one response in the trace of an item and at least one response in the trace of the round, the system SHALL emit its `factory.cost.usd` point with `gen_ai.provider.name` = `anthropic`, `agent.name` when the session names an agent, and `factory.cost.attribution` = `mixed`, omitting `factory.item.id` and `gen_ai.request.model`.
    - Acceptance check: an ended Claude Code session with one response in the trace of the round and a second response in the trace of item `X`, and a second ended session in the reverse order (`X` then round), each emit `factory.cost.usd` with `factory.cost.attribution` = `mixed` and no `factory.item.id`, distinct from a pure-round session (neither `factory.item.id` nor `factory.cost.attribution`) and from a single-item session on `X`.
11. `R17.AC11` WHEN a Claude Code session spans multiple export cycles or exporter restarts, or grows and ends again after an earlier `factory.cost.usd` point was exported, the system SHALL determine its attribution from all responses seen across the session's lifetime and emit only the positive cost delta on that attribution series without altering previously exported monotonic points.
    - Acceptance check: (a) a Claude Code session whose response on `X` exports in cycle 1, followed by an exporter restart, a response on `Y`, and `cost-state` 1.25 in cycle 2 emits 1.25 with `factory.cost.attribution` = `mixed` and no `factory.item.id`; (b) reopening that mixed session after a restart with a new response and `cost-state` 2.00 emits only 0.75 on the same `factory.cost.attribution` = `mixed` series with delta series continuity (`startTimeUnixNano` equal to the previous point's `timeUnixNano`), yielding 2.50 total alongside the 0.50 pi spend, and a further export after another restart emits nothing; (c) reopening a session that ended on item `X` at 1.00 with a new response on `Y` and `cost-state` 1.75 emits only the 0.75 delta with `factory.cost.attribution` = `mixed` and no `factory.item.id`.
12. `R17.AC12` IF `board/events.jsonl` is absent, cannot be read, or has no items, THEN the system SHALL emit any ended Claude Code session's `factory.cost.usd` point with no `factory.item.id` and no `factory.cost.attribution`, without guessing an item from prompt text or worktree paths.
    - Acceptance check: with `board/events.jsonl` absent, and in a second run empty, a Claude Code session containing prompts `Item X: start` and `Item Y: start` and `cost-state` 1.25 exits 0 and emits `factory.cost.usd` = 1.25 with `anthropic` and `agent.name` (when named), and neither `factory.item.id` nor `factory.cost.attribution`.

### R18 Each response counted once

**User Story:** As an operator, I want each response counted once in the metrics of the responses, so that the totals of a dashboard are the totals of the round.

#### Acceptance Criteria

1. `R18.AC1` The system SHALL count each response in the metrics of the responses in one export cycle only, except when that cycle failed and its spans are sent again.
   - Acceptance check: a session with two responses and two export cycles give `count` 2 for type `output` in the first export and no point in the second; with the collector answering 503 to the first cycle and 200 to the second, the second cycle's point of type `output` has `count` 2 and the `sum` of the two responses.
2. `R18.AC2` WHEN an export cycle exports no response and finds no Claude Code session file ended, the system SHALL export no point of the metrics of the responses.
   - Acceptance check: an export cycle that sends only non-session records, with no session file, sends no point of the three metrics.

<!-- reserved: R19 (R19.AC1–R19.AC8, bin/factory close open Claude Code session warnings and SKILL.md step 6) is governed by factory-close R6.AC6–R6.AC7, R17 here, and otel-docs-and-integration-tests. -->

### R20 The telemetry daemon command of `bin/factory`

**User Story:** As an operator running a round, I want a standalone telemetry daemon command in `bin/factory` with single-instance locking, clean stop, status reporting, and a reusable export loop, so that telemetry exports continuously on Go alone and `factory serve` can run the same loop in-process.

#### Acceptance Criteria

1. `R20.AC1` WHILE telemetry is disabled, WHEN the daemon start command runs, the system SHALL exit with status 0 without starting a background process and without creating, changing, or removing any file under `state/telemetry/`.
   - Acceptance check: with the endpoint unset (and in a second run with `OTEL_SDK_DISABLED=true`), starting the daemon exits 0, leaves `state/telemetry/` untouched (missing stays missing), and leaves no daemon process running.
2. `R20.AC2` WHILE telemetry is enabled, WHEN the daemon start command runs while no daemon holds `state/telemetry/daemon.lock`, the system SHALL start a detached background process that holds an exclusive lock on `state/telemetry/daemon.lock`, writes its PID to `state/telemetry/daemon.pid`, runs an export cycle every export interval (default 5 seconds, or `--interval`), runs a live sample at start and every sample interval (default 60 seconds, or `--sample-interval`), prints `telemetry: daemon started (pid <N>)` on standard output, and exits 0 while the daemon keeps running.
   - Acceptance check: starting the daemon exits 0 with `telemetry: daemon started (pid <N>)`, `state/telemetry/daemon.lock` is held, `state/telemetry/daemon.pid` holds `<N>`, and new events appended after the command returns reach the mock collector without running another command.
3. `R20.AC3` WHILE a daemon already holds `state/telemetry/daemon.lock`, WHEN the daemon start command runs, the system SHALL start no second daemon, print `telemetry: a daemon runs (pid <N>)` (or `unknown` if `daemon.pid` cannot be read), and exit 0.
   - Acceptance check: running the daemon start command twice leaves one daemon process running, and the second call prints the PID of the first and exits 0.
4. `R20.AC4` IF `state/telemetry/daemon.pid` exists but no process holds `state/telemetry/daemon.lock`, THEN starting the daemon SHALL start a new daemon and overwrite `state/telemetry/daemon.pid` with the new PID.
   - Acceptance check: with a stale PID in `state/telemetry/daemon.pid` and no lock holder, starting the daemon starts a new daemon and updates `daemon.pid` to its PID.
5. `R20.AC5` WHILE the daemon runs, IF an export cycle or a live sample fails, THEN the daemon SHALL log the state transition in `state/telemetry/daemon.log`, keep running, and retry at the next interval.
   - Acceptance check: a daemon started while the collector answers 503 stays running, logs the failure transition, and delivers the pending records once the collector switches to 200.
6. `R20.AC6` WHEN the daemon stop command runs while a daemon holds `state/telemetry/daemon.lock`, the system SHALL send `SIGTERM` to the daemon, allow it to finish any in-flight export pass cleanly and release `daemon.lock` within `OTEL_EXPORTER_OTLP_TIMEOUT` plus 5 seconds (escalating to `SIGKILL` if still held after that limit), remove `state/telemetry/daemon.pid`, print `telemetry: daemon stopped (pid <N>)`, and exit 0.
   - Acceptance check: stopping a running daemon returns only after the daemon process has exited and released `daemon.lock`, removes `daemon.pid`, prints `telemetry: daemon stopped (pid <N>)`, and does not emit premature final roots (`factory.round`, `factory.item`).
7. `R20.AC7` WHEN the daemon stop command runs while no process holds `state/telemetry/daemon.lock` (whether telemetry is enabled or disabled), the system SHALL remove any stale `daemon.pid` without creating `state/telemetry/`, print `telemetry: no daemon runs`, and exit 0.
   - Acceptance check: stopping in a factory with no `state/telemetry/` leaves `state/telemetry/` absent and exits 0 printing `telemetry: no daemon runs`; stopping with a stale `daemon.pid` removes it and exits 0.
8. `R20.AC8` WHILE telemetry is enabled, WHEN the telemetry status command runs, the system SHALL report `daemon: running (pid <N>)` when a process holds `state/telemetry/daemon.lock` and `daemon: not running` otherwise, without creating, changing, or removing any file under `state/telemetry/`.
   - Acceptance check: telemetry status reports `daemon: running (pid <N>)` while the daemon runs and `daemon: not running` after stop, leaving `state/telemetry/` unmodified in both cases.
9. `R20.AC9` IF `--interval` or `--sample-interval` is given without starting the daemon, or is given a value that is not a finite number greater than 0, or daemon modes are combined incompatibly, THEN the system SHALL exit with status 2 and print its usage on standard error without starting or stopping a daemon.
   - Acceptance check: passing `--interval 0`, `--interval -1`, `--interval nan`, `--sample-interval 0`, or combining start and stop modes exits 2 with usage on standard error and leaves any running daemon state unchanged.

### R21 Read-only session attribution for offline reports

**User Story:** As an operator running local reports offline, I want one shared read-only session attribution reader that applies the same item and phase rules as telemetry export without touching cursors, so that local cost breakdowns and the OTLP collector reconcile identically.

#### Acceptance Criteria

1. `R21.AC1` WHEN read-only session attribution reads a factory's pi and Claude Code session files against `board/events.jsonl` and `team.tsv`, the system SHALL attribute each response to its item by the `agent-session-tracing` R4 rules and to its item's phase at response start by `R13.AC1`, keeping pi's native per-response costs and classifying each Claude Code session independently per dimension (item, phase, model, role) as single-value, pure-round/unassigned, or mixed, so closed-session total known cost always matches `R17` and per-bucket item totals match `R17` on every closed session that did not change attribution class after an earlier export (and on any cursor-deleted replay).
   - Acceptance check: on the closed fixture of `R17.AC9` (pi spending USD 0.25 on `X` implementation, USD 0.05 on `X` fixes, and USD 0.20 on `Y`; Claude spending USD 1.25 across `X` and `Y`), read-only session attribution produces item totals `X` = 0.30, `Y` = 0.20, mixed = 1.25, and total = 1.75, matching the mock collector's `factory.cost.usd` sums; after reopening that mixed session at `2.00`, both report `X` = 0.30, `Y` = 0.20, mixed = 2.00, and total = 2.50.
2. `R21.AC2` WHEN read-only session attribution runs (whether telemetry is disabled or `OTEL_EXPORTER_OTLP_ENDPOINT` is set), the system SHALL leave `state/telemetry/` and every session folder untouched, creating, modifying, locking, and removing no file and neither reading nor advancing `state/telemetry/cursors.json`.
   - Acceptance check: with `OTEL_EXPORTER_OTLP_ENDPOINT` set and a pre-existing `state/telemetry/cursors.json`, bytes and modification times of every file in `state/telemetry/` and every session folder are identical before and after running read-only session attribution; when `state/telemetry/` is absent it stays absent.
3. `R21.AC3` IF `board/events.jsonl` or `team.tsv` is absent, empty, or cannot be read, THEN read-only session attribution SHALL classify responses without guessing an item, phase, or role (leaving item and phase empty and role unassigned) and return the readable sessions without failing.
   - Acceptance check: with `board/events.jsonl` and `team.tsv` absent, and in a second run unreadable, read-only session attribution returns every readable session's responses and costs with empty item, empty phase, and empty role, without guessing from prompt text or worktree paths.
4. `R21.AC4` WHEN a Claude Code session has responses across two or more distinct phases of one single item, read-only session attribution SHALL attribute the session to that single item on item attribution while classifying its phase attribution as mixed rather than attributing the session solely to its final phase.
   - Acceptance check: a closed Claude Code session spending USD 1.00 with one response in item `X` during `spec` and a second response in item `X` during `implementation` is classified as item `X` (not mixed) on item attribution and as mixed (not `implementation`) on phase attribution.
5. `R21.AC5` WHEN a Claude Code session has no numeric `cost-state` line, or has an earliest response earlier than a supplied `--since` cutoff (or with no valid timestamp under `--since`), read-only session attribution SHALL report its cost as unknown rather than zero, distinct from a known mixed cost and from a zero-cost pi session.
   - Acceptance check: an open Claude Code session with no `cost-state` line and a closed Claude Code session whose earliest response precedes `--since` each report unknown cost rather than `0.00`, while a closed mixed Claude Code session reports its known numeric cost (`1.25`) with mixed attribution and a pi session with `0.00` native cost reports known cost `0.00`.

## Non-Functional Requirements

- `NFR1` Standard library only and portability: the Go implementation uses only the Go standard library (`go.mod` stays without `require` directives), uses no GNU-only CLI flags, and passes `gofmt -l .`, `go vet ./...`, and `go test ./...` on Linux and macOS. Tests inject the clock and Herdr fakes and never sleep for whole seconds; any deadline constant in `*_test.go` carries the `// clock-bound` marker. Bridged by every criterion (including `R2.AC4`, `R2.AC6`, `R20.AC2`, `R20.AC6`).
- `NFR2` No cost when off: while telemetry is disabled no live sample is taken, no daemon is started, and no file of `state/telemetry/` is written. Bridged by `R1.AC1`, `R1.AC4`, and `R20.AC1`.
- `NFR3` Never break a factory command: live status sampling and daemon errors never alter the exit status of `bin/factory agents`, `bin/factory status`, or `bin/factory close`, and `bin/factory status --json` keeps format 1 unchanged. Bridged by `R2.AC6`, `R2.AC7`, `R2.AC9`, and `R20.AC5`.
- `NFR4` Privacy: every text written by an agent or the operator (question text, decision text, finding title, signal fact) and every Attention line is content, exported only in `full` capture; everything else is cleaned by the exporter of `otel-core-and-exporter`. Bridged by `R5.AC6`, `R5.AC12`, `R6.AC5`, `R7.AC4`, and `R8.AC3`.
- `NFR5` Bounded growth and exact deduplication: each event in `board/events.jsonl` is exported once; live samples run once per sample interval and write at most one point per metric and attribute set (plus one zero-closing point when a series disappears); no redundant `phases.jsonl` file is created because `board/events.jsonl` provides the phase timeline directly. Bridged by `R2.AC4`, `R3.AC11`, `R9.AC1`, `R12.AC2`, and `R12.AC3`.
- `NFR6` One OTLP pipeline: every span, log, and metric produced by this feature uses the OTLP mapping, redaction, and transport of `internal/telemetry` (`otel-core-and-exporter`). Bridged by `R2.AC1`, `R3.AC9`, `R15.AC4`, `R16.AC3`, and `R17.AC3`.
- `NFR7` Bounded waiting: a live sample waits at most 60 seconds for `internal/status` (on the injected clock), and stopping the daemon waits at most `OTEL_EXPORTER_OTLP_TIMEOUT` plus 5 seconds before escalating to `SIGKILL`. Bridged by `R2.AC6` and `R20.AC6`.
- `NFR8` History over current state: what a record says about the past of an item (`item.phase` spans, `factory.item.phase` on session spans and board logs, event-derived gauge points, and the times of findings, questions, decisions, and signals) comes from the exact timestamps in `board/events.jsonl` and never depends on when the record is exported or what the item's current phase is. Bridged by `R3.AC10`, `R4.AC4`, `R5.AC4`, `R5.AC10`, `R6.AC6`, `R7.AC3`, `R12.AC1`, `R13.AC1`, `R13.AC3`, and `R14.AC2`.
- `NFR9` Low cardinality: the attributes of the metrics of the responses and of `factory.agents` are names of agents, roles, statuses, models, providers, token types, items, and the fixed `mixed` attribution label, never a path, a conversation, a response identifier, or free text. Bridged by `R3.AC2`, `R15.AC3`, `R16.AC2`, `R17.AC2`, `R17.AC6`, `R17.AC9`, and `R17.AC10`.
- `NFR10` Clean daemon lifecycle and reuse: daemon start, stop, and status serialize cleanly on `state/telemetry/daemon.lock`, stopping allows an in-flight export cycle to finish cleanly without emitting final roots, and the export-and-sample loop is reusable in-process by `factory serve`. Bridged by `R20.AC2`, `R20.AC3`, `R20.AC6`, and `R20.AC8`.
- `NFR11` Offline read-only attribution parity: read-only session attribution runs offline with telemetry disabled, touches no cursor or state file, never fabricates per-response Claude Code prices, always reconciles total known cost with `factory.cost.usd`, and reconciles per-bucket item totals with `factory.cost.usd` on every closed session that did not change attribution class after an earlier export (and on any cursor-deleted replay). Bridged by `R17.AC4`, `R17.AC6`, `R17.AC9` to `R17.AC12`, and `R21.AC1` to `R21.AC5`.

## Constraints And Dependencies

- `C1` This feature depends on `otel-core-and-exporter`: its `internal/telemetry` package, settings rule, identifiers of items and of the round, export cycle and CLI command, cursor persistence, text cleaning, and OTLP transport. Its design waits until `otel-core-and-exporter`'s design is approved and its branch is merged into this worktree.
- `C2` No environment variable is added. `--interval` and `--sample-interval` are options of the daemon command. The daemon's export-and-sample loop lives in `internal/telemetry` as an exported reusable loop so `factory serve` can run it in-process while the daemon remains a standalone command of `bin/factory`.
- `C3` The code lives in `internal/telemetry` (with CLI command registration in `internal/cli`), reading `board/events.jsonl` via `internal/round` and `internal/board` and live machine state via `internal/status` in-process (never reading Markdown boards `board/STATUS.md`, item boards, or `RETRO.md`, and never spawning `bin/factory status --json`). Tests live in Go (`internal/telemetry` and `internal/cli`) against an in-process `httptest` OTLP collector on `127.0.0.1` with injected clock and Herdr fakes.
- `C4` No test touches the machine's shared lock directory, a real Herdr, or any address other than `127.0.0.1`.
- `C5` `bin/factory status --json` keeps format 1 and its 13 keys unchanged.
- `C6` `gofmt -l .` prints nothing, `go vet ./...` and the Go tests of this feature pass, and `tests/lint.sh` passes; the full `tests/run.sh` suite runs at integration on the merged tree, not by a task of this revision.
- `C7` No observability vendor, host name, LAN address, user path, or private name appears in any tracked file, and no compiled binary is committed.
- `C8` `factory.item.phase` on spans of sessions (`R13`) and `item.phase` spans as children of `factory.item` (`R4.AC7`) coordinate with `agent-session-tracing`.
- `C9` `bin/factory agents up` (`factory-agents`) and `bin/factory close` (`factory-close`) keep their own specifications for daemon startup and open-session warnings.
- `C10` The metrics of the responses (`R15` to `R18`) coordinate with `agent-session-tracing` (for `gen_ai.chat` spans and ended Claude Code sessions) and `otel-core-and-exporter` (for delta histograms and monotonic sums).
- `C11` Documentation updates (`references/running.md` section 11, `SKILL.md`, `README.md`) and the Python-vs-Go parity proof belong to `otel-docs-and-integration-tests`; this revision does not edit `CHANGELOG.md`.
- `C12` `bin/factory status` telemetry lag display (`factory-status` R4 AC4 to R4 AC7) and `bin/factory close` open-session warnings (`factory-close` R6 AC6 to R6 AC7) remain governed by those specifications; this feature preserves the `state/telemetry/daemon.lock`, `daemon.pid`, `cursors.json`, and `last.json` contracts that `internal/status/telemetry.go` reads.
- `C13` Parity and public OTel contract boundary: unambiguous single-item and pure-round `factory.cost.usd` points keep their exact 0.8.0 and 0.6.0 attribute sets without weakening `internal/cli/telemetry_parity_test.go` or regenerating its reference captures; `agent-session-tracing` R2 AC6 (no `factory.cost.estimated_usd` on Claude Code spans) and pi's native per-response prices stay unchanged; read-only session attribution (`R21`) never reads or advances `state/telemetry/cursors.json` and works offline with telemetry disabled.
- `C14` CLI end-to-end proofs for the `cost-attribution` revision depend on the repository verify skill (`.agents/skills/verify-factory/SKILL.md`), so design verification details and proofs wait until that branch is merged into this worktree.

## Out Of Scope

- Reading Markdown boards (`board/STATUS.md`, `board/<item>-*.md`, `RETRO.md`) or maintaining a separate `state/telemetry/phases.jsonl` file.
- Reading `incidents.log`: `bin/factory lock` writes its own incident records (`script-event-hooks` R4), and a dirty resource appears under Attention (`R8`).
- A key for the telemetry in `bin/factory status --json`, and a line under Attention when the export is behind.
- A span for the phase an item is still in; the span of the item as a whole is the `factory.item` root span of `agent-session-tracing`. A board log written in the phase an item is still in at the end of the round carries the `spanId` of an `item.phase` span that is never exported.
- Spans of sessions as children of `item.phase` spans, and links between them.
- `factory.item.phase` on non-session spans and logs written by `script-event-hooks`.
- The span id of the agent turn that wrote an event of the board.
- Switching `internal/agents/telemetry.go` (`bin/factory agents up`, governed by `factory-agents` R6 AC7 to R6 AC9) or `internal/closing/telemetry.go` (`bin/factory close`, governed by `factory-close` R6 AC6 to R6 AC8) from the Python telemetry script to `bin/factory`, and removing `scripts/telemetry*.py`, `scripts/session-costs.py`, and `tests/lifecycle.test.sh`: the telemetry-removal maintenance work.
- `factory serve` and its stalled-agent and waiting-question/merge-request watches: `factory-serve`, which reuses the export loop of this feature.
- Metric kinds other than a gauge, a histogram, and a monotonic sum; metrics of tool calls, of compactions, and of the tokens before and after a compaction.
- The gauge `factory.ai.credits_remaining_pct`: the CLIs give no machine-readable usage.
- A cost computed from a table of prices or from tokens; a fabricated per-response or per-turn cost for Claude Code (`agent-session-tracing` R2 AC6), splitting a mixed Claude Code session's cost across items or phases, or adding `gen_ai.request.model` to Claude Code `factory.cost.usd` points; a cost from the subagent files of a Claude Code session: only the `cost-state` lines of the session's own file are read.
- CLI flags, Markdown breakdown tables, and formatting of `bin/factory costs` (`factory-costs`).
- Rework classification of `fixes` after round 0 and code review (`review-rework`), and tool efficiency reporting (`tool-efficiency`).
- Changing any public OTel signal, attribute, or setting beyond `factory.cost.attribution` = `mixed` on mixed Claude Code `factory.cost.usd` points.
- An agent status `waiting_lock`, and a status other than those of `internal/status`; a sample interval other than 60 seconds by default.
- Dashboards and alerts in a backend.
- Rotating or compacting `board/events.jsonl` or `state/telemetry/` files.
- Documentation updates (`references/running.md`, `SKILL.md`, `README.md`) and the 0.6.0-Python-vs-Go parity proof (`otel-docs-and-integration-tests`), and `CHANGELOG.md` (the release step).
