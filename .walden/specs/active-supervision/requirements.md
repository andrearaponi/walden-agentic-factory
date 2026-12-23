---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-23T00:02:04Z
approved_fingerprint: 
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals are given by the operator's assistant after an independent round 0 of each phase, requirements included (decision of the operator, 2026-12-22) -->

A round goes on when the chat that supervises it does not. The assistant's chat can be closed, the orchestrator's session can end at a usage limit, and a machine can restart. The event log keeps everything. The commands that tell an agent what concerns it are about what is new, and each event is new once. A session that comes back cannot ask them what is still open for it.

This feature adds one read-only command, `factory pending`. It tells its caller which moves are still open, which requests were settled before the caller saw them, which hand-offs have no sign of arrival, and whether a wait is running. The documentation says how to come back to a round with it, whether or not the CLI can wake the chat.

What was run on version 0.10.0, in a scratch round with the fake Core and telemetry off:

| Case | What the commands show |
| --- | --- |
| The orchestrator's wait printed that a step was closed, and its session ended before the next assignment | A new session gets `nothing new` from `inbox`. A new `wait` waits until its limit. |
| The assistant's wait printed two questions, and the chat was lost | `inbox` says `nothing new`, and so does a new `wait` that ends at a limit of 3 seconds. |
| The second question is answered, and the assistant reads again with `inbox --since 0` | Both questions are there in the same form. Nothing says that one is answered. |
| Core refused the prompt for an assignment | `assign` warned on its own standard error. `status` shows the step as open, and nothing about the prompt. |
| That step was given to another agent, who closed it. Then the first agent reads its inbox | The old assignment, as if the step were still its own. |
| A wait of the orchestrator went on without a reader and printed a closed step | The new session does not get that event. While the wait ran, `status` had no line about it. |

`factory status --for assistant` already lists open merge requests and the blocking questions for the assistant, whatever the cursor says. Nothing does the same for the orchestrator or for a worker, and nothing shows a hand-off without a sign of arrival.

In this document:

- *event*, *scope*, *round step*, *open step* and its *holder*, and *held round* are those of `event-log`. *Actor*, *cursor*, *new event*, *delivered prompt* and *running wait* are those of `factory-wait`, and *open merge request* is that of `factory-status`. A round is *closed* by an event or by the regular file `state/closed`, as in `slim-board#R3.AC1`;
- a *result* is a `step.done`, `step.blocked`, `step.paused` or `review.round`;
- a *move* is something that an actor has to do next. An event asks for it and a later event settles it, whoever wrote them. The table gives every kind. A move that is not settled is *open*;
- an event was *shown* to an agent when it is not new for that agent: a wait or an inbox of that agent printed it, or a prompt for it was delivered. That does not prove that anyone read it.

| Move | Who has it | Asked by | Settled by the first later |
| --- | --- | --- | --- |
| Work on a step | the holder | `item.assigned` | result of that step, or `item.assigned` or `item.dropped` of the same scope |
| Decide what follows for an item | the orchestrator | a result of the item | result, `item.assigned`, `merge.requested`, `merge.done` or `item.dropped` of the item. For an item with the scope `diagnostic-only`, also a question or a decision about it |
| Decide what follows for the round | the orchestrator, and also the assistant after a `step.done` of `verify` | a result of a round step | result or `item.assigned` of any round step, or `delivery.merged` |
| Answer, or bring the answer of the operator | the assistant | `question.asked` | `question.answered` with its number |
| Merge | the assistant | the first `merge.requested` of an item for a repository | `merge.done` for that repository, or `item.assigned` or `item.dropped` of the item |

An open move is a fact and not a fault. The orchestrator can hold back a step on purpose, and the log does not say so.

<!-- assumed: a new command, and no option or mark in `inbox` and `wait`. A trial that marked settled events in their output failed 4 approved tests of factory-wait, which fix that output, and an option of `inbox` failed 2 that fix its help. A new command failed none of the tests of `internal/cli` (source: trials on a scratch clone, 2026-12-23) -->
<!-- assumed: a command for its caller, and no section of `status`. The answer depends on who asks and on the cursors, while `status` is the same for everyone who reads the round -->
<!-- assumed: the name `pending`, after the section `== Pending for assistant` (source: factory-status R4.AC9) -->
<!-- assumed: a diagnostic's result is settled by a question or a decision about it, because the orchestrator reports it once and asks whether to keep it (source: assets/factory/PLAN.md, "Item cycle", step 2) -->
<!-- assumed: no watcher that prompts an agent, although `references/lessons.md` proposes one in its seventh proposal. The operator's direction for this item excludes new live automation -->

### Impact On Existing Contracts

The contracts were looked up by output: who learns of an event and when, what an inbox prints, what a delivered prompt records, what `status` lists as pending, and what the documents say about resuming. No approved criterion changes.

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Add | `factory-wait#R8` | A second reading beside the inbox. The inbox gives what is new, `pending` gives what is open. |
| Preserve | `factory-wait#R1`, `factory-wait#R7`, `factory-wait#R8`, `factory-wait#R9`, `slim-board#R1.AC5`, `slim-board#R1.AC6` | Cursors, prompt records, the one wait per actor, and the output of `wait` and `inbox` stay as they are, byte for byte. |
| Preserve | `factory-wait#R4.AC6`, `factory-wait#R5.AC2`, `factory-wait#R5.AC4`, `factory-serve#R3.AC4`, `factory-serve#R4.AC3` | Reports and alerts keep their limits and still come once. `pending` is how a new session sees what an earlier one was told. |
| Preserve | `factory-status#R4.AC1`, `factory-status#R4.AC7`, `factory-status#R4.AC9`, `factory-status#R4.AC11`, `factory-status#R4.AC13` | `status`, its section `== Pending for assistant` and format 1 stay. For merge requests and blocking questions to the assistant, both commands name the same ones. |
| Preserve | `factory-commands#R10.AC6`, `factory-commands#R10.AC7`, `factory-herdr-core#R4.AC2`, `factory-herdr-core#R4.AC3` | No new prompt or notification. A prompt without confirmation is not sent again. |
| Preserve | `factory-commands#R11.AC4`, `factory-commands#R11.AC5` | The help of every role lists the new command by the present rule. |

## Requirements

### R1 Show what is still open for the caller

**User Story:** As an agent or an assistant who comes back to a round, I want to see what still needs a move from me, so that I neither miss it nor do it twice.

#### Acceptance Criteria

1. `R1.AC1` WHEN an actor runs `factory pending`, the system SHALL list every open move of that actor, whatever its cursor holds.
   - Acceptance check: after the first two cases of the table above, the orchestrator sees the closed step and the assistant sees both questions, although `inbox` says `nothing new`. A worker sees the step that it holds. With no open move the command says so. Each kind of move appears for its actor and for no other.
2. `R1.AC2` WHEN the event that settles a move is recorded, the system SHALL no longer list that move as open.
   - Acceptance check: each settling event of the table removes the move that it settles at the next reading, and no other. An assignment of an item cancels its merge requests in both of its repositories. A merge in one repository leaves the request in the other. A note, a read inbox and an answer to another question settle nothing.
3. `R1.AC3` The system SHALL give for each open move its scope, the number and the local time of the event that asked for it, and its age.
   - Acceptance check: the step, the question number with its audience and whether it blocks, and the repository with the last requested commit are there where they apply. A repeated merge request keeps the first number and age. The text names `factory show` for reading more.
4. `R1.AC4` WHILE an item has an unanswered blocking question, the system SHALL name that question next to the orchestrator's open move for that item.
   - Acceptance check: a blocked step with a question to the operator is listed with the number of the question and `operator`. After the answer the move is still open and the question is no longer named. A question about another item is not named there.
5. `R1.AC5` WHEN the caller has events that were not shown to it and whose moves are already settled, the system SHALL list them apart from the open moves, each with the event that settled it.
   - Acceptance check: in the fifth case of the table above, the first agent has no open move, and its old assignment is listed as settled by the later one. With more than five such events, the last five and the number of the others are there. After an `inbox` of the caller this list is empty.

### R2 Show hand-offs without a sign of arrival

**User Story:** As an orchestrator or an assistant, I want to know which hand-offs may not have arrived, so that I check them and do not send them again.

#### Acceptance Criteria

1. `R2.AC1` WHILE an open step is working, its assignment was not shown to its holder, and its holder has recorded nothing in that scope since, WHEN the assistant or the orchestrator runs `factory pending`, the system SHALL list that step as a hand-off with no confirmed arrival.
   - Acceptance check: the fourth case of the table above is listed with the holder, the step, the number of the assignment and its age. It leaves the list after an `inbox` of the holder, and when the holder records any event in that scope. A delivered prompt was never on it. Neither is a step that its holder assigned to itself. A worker who runs the command does not get this list.
2. `R2.AC2` WHEN the system lists a hand-off with no confirmed arrival, the system SHALL say that the text may have arrived and how to check.
   - Acceptance check: the text names `factory agents read` for the holder and the holder's own `factory inbox`. It contains no command that sends the text or assigns the step again, and it does not say that the hand-off failed or was lost.
3. `R2.AC3` WHEN the assistant runs `factory pending`, the system SHALL give the number of events that are new for the orchestrator, with the number and the age of the oldest.
   - Acceptance check: with two steps closed since the orchestrator's last inbox, the assistant sees 2 and the first of them. After an `inbox` of the orchestrator it sees none. An answer whose prompt was delivered does not count.
4. `R2.AC4` IF the cursor or the prompt record of an agent cannot be read, or its cursor is past the end of the log, THEN the system SHALL say that it is unknown what was shown to that agent.
   - Acceptance check: with a cursor that is no number, one past the last event, and a prompt record without read permission, the text names the file, and neither a confirmed nor an unconfirmed arrival is claimed for that agent. This holds for the caller's own files in `R1.AC5` too. The open moves are still listed. A file that does not exist means that nothing was shown by it.

### R3 Come back with or without being woken

**User Story:** As an operator, I want supervision to recover also where nothing can wake the chat, so that a quiet chat is not taken for a quiet round.

#### Acceptance Criteria

1. `R3.AC1` WHEN the assistant or the orchestrator runs `factory pending`, the system SHALL say whether a wait of the caller is running, with its process ID.
   - Acceptance check: the answer changes when a wait starts, when it ends, and when it is killed with `SIGKILL`. The mark file of a wait that has ended does not count as a running wait. When the state cannot be found out, the text says unknown.
2. `R3.AC2` WHEN the assistant runs `factory pending`, the system SHALL say also whether a wait of the orchestrator is running, with its process ID.
   - Acceptance check: with only the orchestrator waiting, the assistant sees one running and none of its own. The orchestrator is not told about the assistant's wait.
3. `R3.AC3` WHEN the system reports a running wait, the system SHALL say that this does not show that a chat will be woken.
   - Acceptance check: the sixth case of the table above gives that text while the wait without a reader runs. No text of the command says that somebody is watching, or that the chat will be called.
4. `R3.AC4` The system SHALL document how a supervisor finds out whether its CLI wakes the chat at the end of a background command, and what to do if not.
   - Acceptance check: the documentation has a trial with a wait of a few seconds that needs no agent and no model beyond the chat itself, and says to read what that wait printed. For a CLI that did not wake the chat, it says to tell the operator so, and to run `factory pending` at the start of each turn. It presents no CLI as able to wake a chat without that trial or a source.
5. `R3.AC5` The system SHALL document the order for coming back to a round after a lost session or a restart: agents and watcher first, then `factory pending`, then one new wait.
   - Acceptance check: the skill, the running guide and the orchestrator's role give the same order and keep the present rules on held and closed rounds and on confirmed loss. They say that an old event in the inbox is news and not an order, that a move waiting for a person's answer stays with that person, and that a prompt without confirmation is not sent again. They say what to do when a wait of a lost session is still running: the refusal of the new wait names the command that ends it.

### R4 Fail without a false "nothing to do"

**User Story:** As an assistant, I want a reading that failed or does not apply to look different from an empty one, so that I do not leave a round that waits for me.

#### Acceptance Criteria

1. `R4.AC1` IF a complete line of the event log is not valid, or the log cannot be read, THEN the system SHALL refuse `factory pending` and list no move.
   - Acceptance check: the exit status is 1. For an invalid line the message names `factory log verify`, as `inbox` does. A cut last line is skipped. A round without events has no open move and exits 0.
2. `R4.AC2` WHILE the round is held or closed, the system SHALL say so in `factory pending` and list no move, hand-off or number of new events.
   - Acceptance check: with one move of each kind, a hold, `round.closed` and a regular file `state/closed` each give that answer, with exit 0 and without the words for an empty list. A round that is both held and closed reads as closed. After `resume` the moves are back, each with its age since it was asked and its age since the resume.
3. `R4.AC3` IF the caller is one that `factory inbox` refuses, THEN the system SHALL refuse `factory pending` for the same cause.
   - Acceptance check: a worker of another round, a worker with a stale registration, and a folder without `state/` get exit 1 and a message that names the cause. None of them gets the assistant's moves.
4. `R4.AC4` WHEN `factory pending` runs, the system SHALL change nothing in the round.
   - Acceptance check: after two runs for every role, all files of the round have the same content and modification times and none was added. The fake Core received no input. The next `inbox` prints what it would have printed.
5. `R4.AC5` WHILE `factory pending` runs, the system SHALL leave a wait of any actor free to start, run and end.
   - Acceptance check: with a reading stopped at the point where it looks for a running wait, a wait of the same actor starts, returns an event and ends as without it. The same holds in the other order.

## Non-Functional Requirements

- `NFR1` **Offline and immediate.** The command reads files of the round only. It starts no process, calls neither Core nor the network, and waits for nothing. Bridges: `R1.AC1`, `R4.AC4`, `R4.AC5`.
- `NFR2` **Safe to copy.** Text from the log is printed as `inbox` prints it: one line for each event, cut to 200 characters. Bridges: `R1.AC3`.

## Constraints And Dependencies

- `C1` No new event type, event field, stored file, background process, prompt, notification or dependency. Go standard library, on Linux and macOS.
- `C2` The meaning of an open step, an unanswered question, an open merge request, a new event and a running wait comes from the code that decides it today. This feature adds no second rule for any of them.
- `C3` `factory-health` (in review) also shows who has the next move, for the whole round and from the log alone. These requirements do not rest on its text. The design starts after its merge, uses its rule where both answer the same question, and says where the answers differ and why.
- `C4` Existing tests and proofs keep their assertions, expected results and commands. The roles stay within the limits of `tests/lint.sh`.
- `C5` `CHANGELOG.md` has an entry under Unreleased, and the row on waking in section 11 of `references/lessons.md` names the new command.

## Out Of Scope

- Waking a chat, prompting an agent, assigning a step, answering a question or restarting an agent or the watcher. The command shows, and its caller acts.
- A mark on settled events in `wait` and `inbox`, and any change to their output, limits or cursors.
- Sections, lines or keys in `status`, the page and `status --json`, and a JSON form of `pending`.
- A record in the log that a prompt was not confirmed.
- Whether a wait that is running still has a reader. The factory cannot see it.
- Items that are still `queued`. The orchestrator takes them from the Queue of the plan.
- Kept, lost and replaced workers, their warnings and their recovery, which belong to `herdr-observers`.
