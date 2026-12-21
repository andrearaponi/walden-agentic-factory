---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-20T18:36:41Z
last_modified: 2026-12-20T18:36:41Z
approved_fingerprint: sha256:5bbe448f2a3146b97b0dc83c8cf39c20561ec9a734a27a9bdff2b2d7f5316184
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-20 -->

`wait` and `serve` already skip reading and folding an unchanged event log. They still search the history on each check. `wait` selects events for the caller and looks for the last resume. `serve` finds that resume and rebuilds the open merge requests. A clock tick changes none of these facts. It can still make a report due.

The Todo recovery trial left diagnostic items open after their steps ended. It does not identify a source of stall alerts. In a separate scratch round on 0.9.0, four idle agents and one queued item reproduced contradictory advice. After `close`, `status --for assistant` printed both `round closed: no action needed` and `the orchestrator may have stopped, prompt it`. JSON carried the same advice. `serve` was not running. Pending checked the regular file `state/closed`. Attention checked for a hold but not for closure. `close` leaves the board unchanged. If the last round state was held, the pause timestamp survives the close marker. Attention then points to the resume instructions even though Pending says no action is needed.

A board revision is the complete event history accepted by one running command. An idle check is a routine check after the first successful read, with no log change or fault. It includes checks after heartbeats but excludes the final read under the actor's cursor lock. A closed round for status has a folded `round.closed` event or a regular file `state/closed`, as in Pending.

<!-- assumed: retain the required Attention facts and qualify the advice only. No change to which conditions cause reports or notifications (source: factory-status R4.AC13, R6.AC5 and R6.AC6). -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-status#R6.AC6` | `R3` keeps the Attention line and its facts. In a closed round it describes remaining work without inferring a stall or asking for action. |
| Preserve | `factory-status#R6.AC5`, `factory-status#R3.AC4`, `factory-status#R3.AC8` | A close marker does not change the held state, pause timestamp or suppression of quiet and stalled lines. Only the resume advice changes. A folded close still clears the timestamp. |
| Preserve | `factory-status#R4.AC13`, `factory-close#R5.AC1`, `factory-close#R5.AC5` | The same closure evidence governs Pending and the advice. Closing does not append an event or complete an item. |
| Preserve | `event-log#R3.AC1`, `event-log#R7.AC9`, `factory-wait#R1`, `factory-wait#R2`, `factory-wait#R3`, `factory-wait#R7`, `factory-wait#R8` | Reuse changes neither the authority of the log nor the delivery rules. |
| Preserve | `factory-wait#R4`, `factory-wait#R5`, `factory-serve#R3`, `factory-serve#R4`, `factory-serve#R5`, `factory-herdr-core#R5` | Keep the current Core observations, independent deadlines, recovery, and deduplication. |

## Requirements

### R1 Reuse facts from the board

**User Story:** As an operator, I want idle checks to cost less work without delaying a handoff.

#### Acceptance Criteria

1. `R1.AC1` WHILE a wait has the same board revision, actor, role, cursor, and delivered prompts, the system SHALL skip repeated searches for new events on idle checks.
   - Acceptance check: After the first selection, ticks and heartbeats visit no historical events for routing or freshness, even with a long list of consumed events.
2. `R1.AC2` WHILE the board revision stays the same, the system SHALL reuse the last resume sequence on idle checks by each watcher.
   - Acceptance check: Neither loop searches the history again after finding the last resume or establishing that none exists.
3. `R1.AC3` WHILE the board revision stays the same, the system SHALL reuse the open merge requests on idle checks by `serve`.
   - Acceptance check: Repeated checks do not rebuild the request list, whether empty or populated. A recheck of a request on a new revision retains its original opening time.
4. `R1.AC4` WHEN the log changes by append, truncation, removal, or file replacement, the system SHALL use the new valid history at the next check.
   - Acceptance check: A completed cut line becomes visible, a resume resets the age floor, and a cancelled request disappears. A different file of equal length and modification time invalidates the old decisions, whether renamed over the log or created after unlinking it between checks with no observed absence.
5. `R1.AC5` WHEN an appended event becomes complete and remains new for the actor, the system SHALL return it from the running wait within 200 milliseconds of the wait's clock.
   - Acceptance check: After idle checks and an unrelated append, a complete eligible event appears on stdout with exit 0 by the next 200 ms advance, even without a Core update.
6. `R1.AC6` WHEN a wait decides what to print, the system SHALL use the current log, cursor, and prompt records under the actor's lock.
   - Acceptance check: An inbox or delivered prompt that wins the race prevents duplicate output. An undelivered event remains visible. The cursor never moves backwards, and replay with `inbox --since` still shows delivered events without moving it.

### R2 Keep live checks independent of board changes

**User Story:** As an assistant, I want quiet rounds to report real delays without acting on stale facts.

#### Acceptance Criteria

1. `R2.AC1` WHILE the board stays unchanged, the system SHALL deliver each due report or notification on its consumer's own schedule.
   - Acceptance check: With no appends, a holder, an orchestrator without a wait, a blocking question, and a merge request reach their respective limits. Each eligible consumer reports once, never early. A wait with nothing due ends at its limit.
2. `R2.AC2` WHEN a live observation changes without a board append, the system SHALL apply the existing watch rules to the new observation.
   - Acceptance check: Work resuming before the deadline prevents the old stall. A replacement launch in `serve` starts its own measure. A failed stream cannot sustain a stale free observation or prevent an independent question alert.
3. `R2.AC3` IF a wait reads a malformed complete event, THEN the system SHALL refuse that wait without consuming events.
   - Acceptance check: After a valid read, a bad line causes exit 1 naming the line and `factory log verify`. The cursor bytes stay unchanged, including when the fault first appears at the locked read.
4. `R2.AC4` IF `serve` encounters a log read error or an invalid complete line, THEN the system SHALL suspend board alerts for the duration of that fault.
   - Acceptance check: One warning names the log during repeated failures. No alert uses the previous valid board. A missing or empty log counts as empty, not as the previous board.
5. `R2.AC5` WHEN a faulty log becomes valid again, the system SHALL resume `serve` watch decisions on the first successful check.
   - Acceptance check: Even a repair of the same size and timestamp restores delivery for a due question without reviving a cancelled merge request or repeating an earlier notification.

### R3 Describe remaining work after close

**User Story:** As an operator reading an archived round, I want to see unfinished work and holds without being told to prompt the orchestrator or resume the round.

#### Acceptance Criteria

1. `R3.AC1` WHILE a round is closed, WHEN the idle team meets the existing stalled-factory Attention conditions, the system SHALL present the required facts as a closed-round summary without a stall diagnosis or call to act.
   - Acceptance check: With either closure source, text and format 1 JSON identify the closed round. The line reports that nobody is working with open items and no blockers, or gives the blocking-question count. Neither suggests that the orchestrator stopped or needs a prompt. Pending still says `round closed: no action needed`.
2. `R3.AC2` WHILE a round is not closed, the system SHALL retain the existing paused and stalled-factory Attention behavior.
   - Acceptance check: The same idle team with an open item still gets the prompt advice or blocking count. A directory at `state/closed` does not silence the advice. A hold still shows the pause time and resume pointer. A hold, working agent, or unavailable Core yields no stall line.
3. `R3.AC3` WHILE the board is held and a regular `state/closed` file exists, the system SHALL present the pause as a closed-round fact without resume advice.
   - Acceptance check: Text and format 1 JSON Attention show `round closed: the factory is paused since <time>` with the last hold's local time, even without open items. Neither includes the resume pointer, a quiet-commit line or a stall line. JSON keeps `paused_since` and assistant Pending says `round closed: no action needed`.

## Non-Functional Requirements

- `NFR1` Idle checks do no repeated history work for the selections in `R1.AC1` through `R1.AC3`. This is a work bound, not a claim about wall time, tokens, or cost.
- `NFR2` Board responsiveness and single delivery do not depend on Core traffic or telemetry. See `R1.AC5`, `R1.AC6`, and `R2`.

## Constraints And Dependencies

- `C1` Keep the existing board check intervals, actor locks, final locked reread, read-only replay, and separate watch files. No new persistent state or writer lock for readers.
- `C2` Keep Core identity checks, registration order, stream handling, notification paths, and opt-in telemetry. Use only the Go standard library on Linux and macOS.
- `C3` Keep status read-only. Preserve item phases, all Attention checks other than the advice in `R3`, audience filters, and the format 1 schema.
- `C4` In `references/running.md` section 5, distinguish the open-round stall from `round closed:` summaries. The latter describe remaining work or a hold and require no prompt or resume.

## Out Of Scope

- Changes to `close`, board formats, event routing, watch thresholds, or alert eligibility in `wait` and `serve`. The reproduced conflict concerns `status`, not a notification from either watch.
- Replacing board checks with terminal waits, caching live agent status across launches, or changing telemetry export and offline reports.
