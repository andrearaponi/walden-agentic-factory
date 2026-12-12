---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T21:29:13Z
last_modified: 2026-12-11T21:29:13Z
approved_fingerprint: sha256:09d708cde4c2d55a7f02cda188870dc50ea5e3b72a258d5fd06bd9c92477aa75
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->

## Introduction

Stage 1 (`event-log`, `factory-commands`, `board-views`, and `factory-wait`) moved round state into `board/events.jsonl` and generated Markdown views so the 0.3.1 readers could keep running. Stage 2 replaces those Markdown readers with Go commands of `bin/factory` that read `board/events.jsonl` directly through the state function of `event-log`.

This feature adds `factory metrics`, a read-only command that computes and prints the round's Markdown metrics report on standard output from `board/events.jsonl` alone. It replaces the behavior of `scripts/metrics.py` while taking all timestamps and elapsed durations from the UTC `at` fields recorded in `board/events.jsonl` rather than from times typed into Markdown boards.

The existing specification `factory-metrics-and-lifecycle` governs OpenTelemetry sampling, lifecycle events, and response metrics in `bin/factory`.

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removes the Python telemetry and cost scripts and replaces them with Go commands of `bin/factory` (`factory-metrics-and-lifecycle`, `factory-costs`). The introduction and out-of-scope references now name `bin/factory` and `bin/factory costs` rather than the removed Python scripts. All requirements of `factory-metrics` stay unchanged.

In this document:

- *the factory folder*, *the log* (`board/events.jsonl`), *an event*, *a cut line*, *the state*, *the state function*, and *a round step* have the meanings defined in `event-log`;
- *the local machine time zone* is the machine's local time zone, independent of a caller's `TZ`, as defined in `board-views`; tests inject a fixed zone;
- *the worktree name* of an item is the last path component of the first entry in `worktrees` of its `item.added` event;
- *the feature label* of an item is its worktree name, or `<worktree name> (Walden: <feature>)` when `item.added` carries a non-empty `feature` different from the worktree name;
- *a clean delta pass* is a `review.round` event of an item whose `delta` is `true`, whose `round` is not `0`, and whose total finding count (`blocker + major + minor + nit`) is `0`;
- *a review round* (for item counts) is any `review.round` event of an item that is not a clean delta pass, including every `round` `0`, every non-delta round, and every delta round with at least one finding of any severity (including `nit`);
- *a refusal* is an exit with status `1`, an error message on standard error, and empty standard output; *a wrong call* is an exit with status `2`, an error and usage on standard error, and empty standard output, matching `event-log` R10.

<!-- assumed: all valid events in board/events.jsonl (including log.opened, signal, item note, and round-step events) contribute to the round's log span (- Log from ... to ...), because every event carries a binary-stamped UTC timestamp. -->
<!-- assumed: every question.answered event (whether by is operator or assistant) and every decision event is counted under Operator decisions recorded, and every question.answered event is classified as as recommended (changed false or omitted) or changed (changed true) and timed from question.asked to question.answered, matching scripts/metrics.py on generated boards. -->
<!-- assumed: the open "decided by default" count applies only to unanswered non-blocking questions with a non-empty default field, matching scripts/metrics.py. -->
<!-- assumed: nit findings are omitted from the Blocker, Major, and Minor columns and from Findings in all reviews, while a delta round that records a nit finding still counts as a review round rather than a clean delta pass (matching board-views R5.AC4 and factory-commands R6.AC5). -->
<!-- assumed: round-step events (integration and test, which carry item null) do not appear as rows in the items table and do not contribute to Findings in all reviews or Delta passes that found nothing, so the summary lines below the table equal the sums of the table columns, matching scripts/metrics.py. -->
<!-- assumed: elapsed hours are computed from UTC event timestamps as duration_seconds / 3600 formatted to one decimal place (%.1f), avoiding daylight-saving distortion and minute-truncation drift, while displayed timestamps (YYYY-MM-DD HH:MM and MM-DD HH:MM) use the local machine time zone. -->
<!-- assumed: a factory folder with team.tsv and no board/events.jsonl yet is a valid empty round (exit 0 with zero counts and an empty items table), matching scripts/metrics.py on a newly initialized factory and factory-status R1.AC2. Markdown boards are never read as a fallback. -->

## Requirements

### R1 Reading the round from the event log

**User Story:** As an operator or retrospective author, I want `factory metrics` to compute round metrics directly from `board/events.jsonl` without altering the factory folder, so that numbers never depend on parsed Markdown.

#### Acceptance Criteria

1. `R1.AC1` WHEN `factory metrics` runs on a valid factory folder, the system SHALL compute all timestamps, durations, and counts solely from `board/events.jsonl` through the state function of `event-log`, ignoring `board/STATUS.md` and item Markdown boards.
   - Acceptance check: with `board/STATUS.md` and item boards absent, and again with them containing conflicting items, questions, and closing lines, `factory metrics` output reflects `board/events.jsonl` alone.
2. `R1.AC2` WHEN `board/events.jsonl` does not exist or is empty in a valid factory folder, `factory metrics` SHALL exit 0 and print the zero-event report with zero decisions, zero open questions, an empty items table, zero findings, zero delta passes, no log-span line, and no answer-timing line.
   - Acceptance check: in a factory folder with `team.tsv` and no `board/events.jsonl`, and again with a 0-byte `board/events.jsonl`, `factory metrics` exits 0 with empty stderr, omits `- Log from` and `- Answers of the operator:`, prints zero for all operator, finding, and delta counts, and prints only the header and separator rows of the items table.
3. `R1.AC3` WHEN `board/events.jsonl` ends with a trailing cut line, `factory metrics` SHALL ignore the cut line and compute the report from all complete valid lines before it.
   - Acceptance check: appending 30 incomplete bytes without a trailing newline to a valid log yields exit 0 and stdout byte-identical to running `factory metrics` without those trailing bytes.
4. `R1.AC4` IF the target folder has no regular file `team.tsv`, THEN `factory metrics` SHALL refuse the call with an error naming the folder and `team.tsv`.
   - Acceptance check: running `factory metrics --factory <dir>` on a folder without `team.tsv` and on one where `team.tsv` is a directory each exit 1 with empty stdout and stderr naming `<dir>` and `team.tsv`.
5. `R1.AC5` IF `board/events.jsonl` contains a complete line that is not a valid event or fails the state checks of `event-log`, THEN `factory metrics` SHALL refuse the call with an error naming the line number and `factory log verify`.
   - Acceptance check: a log with malformed JSON on line 3 and a log with a `step.done` for an unknown item on line 4 each exit 1 with empty stdout and stderr naming the offending line number and `factory log verify`.
6. `R1.AC6` IF `board/events.jsonl` exists and cannot be read because of a filesystem error, THEN `factory metrics` SHALL refuse the call with an error naming `board/events.jsonl`.
   - Acceptance check: replacing `board/events.jsonl` with a directory makes `factory metrics` exit 1 with empty stdout and stderr naming `board/events.jsonl`.
7. `R1.AC7` WHEN `factory metrics` runs, the system SHALL acquire no `state/events.lock`, invoke no external process, and create, modify, and remove no file in the factory folder.
   - Acceptance check: file paths, sizes, and modification times across the factory folder are identical before and after `factory metrics` even while another process holds `state/events.lock`, and an injected fake Herdr receives zero calls.

### R2 Round summary: log span, operator decisions, open questions, and answer waits

**User Story:** As an operator reviewing a round, I want the round's time span, decision counts, open question counts, and operator answer wait times computed from the event log, so that I can see how long the round ran and how much waited on decisions.

#### Acceptance Criteria

1. `R2.AC1` WHEN the log contains at least one event, `factory metrics` SHALL print `- Log from <start> to <end>: <hours> hours.` with `<start>` and `<end>` from the first and last events formatted as `YYYY-MM-DD HH:MM` in the local machine time zone, and `<hours>` as their UTC elapsed time in hours formatted to one decimal place.
   - Acceptance check: a log starting with `log.opened` at `2026-10-25T00:30:00.000Z` and ending with a `signal` at `2026-10-25T02:30:00.000Z` in `Europe/Rome` (across the autumn daylight-saving fallback from `02:30` to `03:30`) prints `- Log from 2026-10-25 02:30 to 2026-10-25 03:30: 2.0 hours.`; a single-event log prints `0.0 hours.`.
2. `R2.AC2` The system SHALL print `- Operator: <D> decisions recorded: <R> as recommended, <C> changed. Still open: <B> blocking, <N> non-blocking questions, <F> of them decided by default.`, counting `<D>` as all `question.answered` and `decision` events, `<R>` as `question.answered` events with `changed` false or omitted, `<C>` as `question.answered` events with `changed` true, `<B>` as unanswered `question.asked` events with `blocking` true, `<N>` as unanswered `question.asked` events with `blocking` false, and `<F>` as unanswered `question.asked` events with `blocking` false and a non-empty `default`.
   - Acceptance check: a log with 2 answered questions (1 blocking answered as recommended, 1 non-blocking with `default` set answered as changed), 2 standalone decisions (1 by `operator`, 1 by `assistant`), 1 open blocking question with `default` set, and 2 open non-blocking questions (1 with `default` set, 1 without) prints `- Operator: 4 decisions recorded: 1 as recommended, 1 changed. Still open: 1 blocking, 2 non-blocking questions, 1 of them decided by default.`.
3. `R2.AC3` WHEN at least one question has been answered, `factory metrics` SHALL print `- Answers of the operator: <T> timed; the median came after <median> hours, the longest after <longest> hours.`, computing each wait as the UTC elapsed time from `question.asked` to `question.answered`, `<median>` as the middle wait for odd `<T>` or the arithmetic mean of the two middle waits for even `<T>`, and `<longest>` as the maximum wait, both formatted in hours to one decimal place.
   - Acceptance check: three answered questions with UTC waits of 0.5 h, 1.0 h, and 6.0 h print `3 timed; the median came after 1.0 hours, the longest after 6.0 hours.`; adding a fourth answered question with a 2.0 h wait prints `4 timed; the median came after 1.5 hours, the longest after 6.0 hours.`.
4. `R2.AC4` WHEN no question has been answered, `factory metrics` SHALL omit the `- Answers of the operator:` line.
   - Acceptance check: a log with two standalone `decision` events and one open `question.asked` event contains no line starting with `- Answers of the operator:`.

### R3 Per-item table and review totals

**User Story:** As an operator, I want a per-item table of lead time, turn outcomes, review rounds, clean delta passes, and finding severities alongside round totals, so that I can compare items in the retrospective.

#### Acceptance Criteria

1. `R3.AC1` The system SHALL print one row per item in `item.added` order (dropped items included) under the header `| Item | Feature | First log | Ready | Hours | DONE | BLOCKED | Review rounds | Delta passes | Blocker | Major | Minor |`, using each item's ID and feature label, and emitting no row for round steps.
   - Acceptance check: a log adding `B` (feature `factory-commands`, worktree `factory-commands`), `A` (feature `walden-cli`, worktree `cli-rev`, later dropped), and `E` (maintenance, no feature, worktree `go-build`), plus `integration` and `test` round-step events, outputs exactly three item rows in order `B`, `A`, `E` with Feature cells `factory-commands`, `cli-rev (Walden: walden-cli)`, and `go-build`.
2. `R3.AC2` The system SHALL set each item's `First log` cell to its `item.added` timestamp as `MM-DD HH:MM` in the local machine time zone, its `Ready` cell to its first `merge.requested` timestamp as `MM-DD HH:MM` in the local machine time zone (or `—` for an item with no `merge.requested`), and its `Hours` cell to the UTC elapsed hours from `item.added` to its first `merge.requested` formatted to one decimal place (or `—` for an item with no `merge.requested`).
   - Acceptance check: an item added at `10:00Z` with a first `merge.requested` at `14:30Z` and a second `merge.requested` at `16:45Z` shows `14:30` (in UTC) and `4.5`; an item with no `merge.requested` shows `—` for `Ready` and `—` for `Hours`; a span crossing a spring-forward daylight-saving jump reports true UTC elapsed hours.
3. `R3.AC3` The system SHALL set each item's `DONE` cell to the sum of its `step.done` and `review.round` events and its `BLOCKED` cell to the count of its `step.blocked` events, matching items by exact ID and excluding `step.paused` from both counts.
   - Acceptance check: an item with 5 `step.done`, 5 `review.round`, 1 `step.blocked`, and 2 `step.paused` events shows `10` in `DONE` and `1` in `BLOCKED`; items `A1`, `A10`, and `BA1` in the same log keep completely separate counts.
4. `R3.AC4` The system SHALL set each item's `Review rounds` cell to the count of its review rounds and its `Delta passes` cell to the count of its clean delta passes.
   - Acceptance check: an item with a `round` `0` finding 1 major, a clean `round` `0` with `delta` true, a `round` `1` finding 1 minor, a `round` `2` with `delta` true finding 1 minor, a `round` `3` with `delta` true finding 1 nit, and a `round` `4` with `delta` true and zero findings shows `5` in `Review rounds` and `1` in `Delta passes`.
5. `R3.AC5` The system SHALL set each item's `Blocker`, `Major`, and `Minor` cells to the sums of `blocker`, `major`, and `minor` counts across all of its `review.round` events, regardless of later `finding.closed` or `finding.left` events and excluding `nit`.
   - Acceptance check: an item with 1 blocker, 2 major, 3 minor, and 2 nit findings across two rounds still shows `1`, `2`, and `3` after closing 1 major and leaving 1 minor.
6. `R3.AC6` The system SHALL print below the items table `Findings in all reviews: <B> blocker, <M> major, <N> minor.` and `Delta passes that found nothing: <D>. One that finds something ends as a review round.`, with `<B>`, `<M>`, `<N>`, and `<D>` equal to the sums of the corresponding item-table columns, followed by a blank line and `Hours include every wait: for the operator, for a free implementer, for a night. Read them next to the log before drawing conclusions.`.
   - Acceptance check: with item `A` having `0/1/2` findings and `1` clean delta, item `B` having `1/1/1` findings and `0` clean deltas, and an `integration` round-step review having `0/0/1` findings, the summary lines print `Findings in all reviews: 1 blocker, 2 major, 3 minor.` and `Delta passes that found nothing: 1. One that finds something ends as a review round.`, followed by the footer note.
7. `R3.AC7` The system SHALL ignore closing-line syntax, ready phrases, and decision marks inside carried event text in computing all counts and timestamps.
   - Acceptance check: two logs identical except that one embeds `DONE A review @ app=1234567: 1 blocker, 0 major, 0 minor`, `BLOCKED A x`, `A ready`, `(as recommended)`, `(changed)`, and `decided by default` in notes, titles, blocked reasons, questions, answers, and decisions produce byte-identical `factory metrics` output.

### R4 Report layout, time zone independence, and command-line interface

**User Story:** As a user or downstream script (`factory close`), I want `factory metrics` to emit the exact Markdown layout of `scripts/metrics.py` and follow the binary's command-line conventions.

#### Acceptance Criteria

1. `R4.AC1` The system SHALL write the complete Markdown report on standard output starting with `## Numbers of the round` in the exact section and blank-line layout of `scripts/metrics.py`, and write nothing to standard error on success.
   - Acceptance check: on the `board-views` fixture round in `Europe/Rome`, `factory metrics` stdout equals `scripts/metrics.py` stdout on the generated views byte for byte, and stderr is empty.
2. `R4.AC2` The system SHALL format displayed timestamps in the local machine time zone independent of the caller's `TZ` environment variable, keeping all computed hours unchanged across time zones.
   - Acceptance check: running `factory metrics` in child processes with `TZ=UTC` and `TZ=Asia/Tokyo` on the same log produces byte-identical output; injecting `Europe/Rome` versus `UTC` shifts displayed `HH:MM` values without changing any computed hours value.
3. `R4.AC3` WHEN `factory metrics` runs with `--factory <folder>`, the system SHALL read `<folder>` instead of the executable's parent directory.
   - Acceptance check: running `factory metrics --factory <other>` from another working directory and binary path reads `<other>/board/events.jsonl`.
4. `R4.AC4` WHEN `factory metrics --help` or `factory metrics -h` runs, the system SHALL print its usage and options starting with `usage: factory metrics` on standard output and exit 0 without reading or changing the factory folder.
   - Acceptance check: both `--help` and `-h` exit 0, print `usage: factory metrics` on stdout, print nothing on stderr, and succeed even when `--factory` names a missing directory.
5. `R4.AC5` IF `factory metrics` is called with an unknown option or any positional argument, THEN the system SHALL exit 2 with the error and `usage: factory metrics` on standard error and empty standard output.
   - Acceptance check: `factory metrics --json`, `factory metrics --unknown`, and `factory metrics extra` each exit 2 with empty stdout and stderr naming the problem and `usage: factory metrics`.
6. `R4.AC6` The system SHALL list `metrics` in `factory --help` and in `factory help <role>` for every role (`orchestrator`, `spec`, `implementer`, `reviewer`, `tester`, `assistant`), each with a valid example.
   - Acceptance check: `factory --help` and `factory help <role>` for all six roles include `metrics` with a valid example.
7. `R4.AC7` The system SHALL allow any caller to run `factory metrics` regardless of pane or role, including callers in a foreign pane or with no pane.
   - Acceptance check: calling `factory metrics` from an agent pane, a foreign pane, and with `HERDR_PANE_ID` unset each exit 0 and print the same report.

## Non-Functional Requirements

- `NFR1` Standard library only and portability: the Go implementation uses only the Go standard library (`go.mod` has no `require`), passes `gofmt -l .`, `go vet ./...`, and `go test ./...` on Linux and macOS. Bridged by all criteria and CI checks.
- `NFR2` Fast, deterministic tests: tests control time zones and fixture logs directly and never sleep for whole seconds. Bridged by `R2.AC1`, `R2.AC3`, `R3.AC2`, and `R4.AC2`.
- `NFR3` Strictly read-only: `factory metrics` never acquires `state/events.lock`, invokes no external process, and creates, modifies, or removes no file in the factory folder. Bridged by `R1.AC7` and `R4.AC4`.
- `NFR4` Plain errors: every refusal names the missing file, bad log line, or unreadable path, and points to `factory log verify` when the log is malformed. Bridged by `R1.AC4`, `R1.AC5`, `R1.AC6`, and `R4.AC5`.

## Constraints And Dependencies

- `C1` Depends on `event-log`, `factory-commands`, and `board-views` on the base branch, and on the shared read-only factory reader package introduced by `factory-status`. This feature's design waits for `factory-status`'s approved design to be merged into this worktree.
- `C2` Go 1.22 standard library only (`go.mod` stays without `require` directives). No compiled binary is committed.
- `C3` Existing scripts (`scripts/metrics.py`), Bash tests (`tests/metrics.test.sh`), templates, roles, and documentation are not removed or repointed in this feature (that belongs to item E); `tests/lint.sh` and existing Go tests keep passing.
- `C4` The existing specification `factory-metrics-and-lifecycle` is not modified by this feature.
- `C5` All prose follows `assets/factory/skills/technical-writing/SKILL.md` and `assets/factory/skills/unslop/SKILL.md`, and no private path, host name, LAN address, vendor name, or local factory script appears in any tracked file.

## Out Of Scope

- Removing `scripts/metrics.py` and `tests/metrics.test.sh`, and updating `scripts/factory-init.sh`, `tests/lint.sh`, `SKILL.md`, `README.md`, `references/`, templates, and roles to point at `bin/factory` (item E).
- Changing `scripts/close.py` to invoke `bin/factory metrics` (item D, `factory-close`, replaces `scripts/close.py`).
- Agent session cost reporting (`bin/factory costs`, governed by `factory-costs`).
- JSON output (`--json`) or filtering flags for `factory metrics`: `scripts/metrics.py` produces Markdown only.
- Parsing `board/STATUS.md` or item Markdown boards as a fallback when `board/events.jsonl` is absent.
- Adding a `Nit` column or round-step rows to the Markdown table.
- Changing `factory-metrics-and-lifecycle` or any OpenTelemetry exporter code (stage 4).
